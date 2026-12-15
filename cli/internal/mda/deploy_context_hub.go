package mda

// Port of crates/mda/src/deploy/context_hub.rs: deploy-time Context Hub
// reconciliation, with the glue around it from crates/mda/src/deploy/mod.rs
// (ContextStrategy, plan_context_hub_sync, sync_context_after_preflight,
// sync_context_hub, apply_context_hub_sync, resolve_context_conflicts).
//
// MDA deploys code, while Context Hub owns deployed context. Deploy syncs
// local developer-authored context (instructions.md, skills/**) into a Context
// Hub repo and deliberately preserves agent-authored memory under memories/**.

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/bits"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// deployManifestFile records, inside the repo, the hashes of the deploy-owned
// sections as deploy last wrote them.
const deployManifestFile = ".mda/deploy-manifest.json"

// ContextStrategy is how an unattended deploy resolves Context Hub files
// edited since MDA last synced them. "" means none was given.
type ContextStrategy string

const (
	// ContextStrategyOverwrite replaces Hub-edited instructions or skills with
	// their local versions.
	ContextStrategyOverwrite ContextStrategy = "overwrite"
	// ContextStrategyKeepHub preserves Hub-edited instructions or skills.
	ContextStrategyKeepHub ContextStrategy = "keep-hub"
)

// ContextStrategyNames are the values --context-strategy accepts.
var ContextStrategyNames = []string{
	string(ContextStrategyOverwrite),
	string(ContextStrategyKeepHub),
}

// ParseContextStrategy reads a --context-strategy value.
func ParseContextStrategy(value string) (ContextStrategy, error) {
	for _, name := range ContextStrategyNames {
		if value == name {
			return ContextStrategy(name), nil
		}
	}
	return "", fmt.Errorf("invalid value '%s' for '--context-strategy <CONTEXT_STRATEGY>' [possible values: %s]", value, strings.Join(ContextStrategyNames, ", "))
}

// contextSection is a deploy-owned part of a Context Hub repo.
type contextSection int

const (
	contextSectionInstructions contextSection = iota
	contextSectionSkills
)

func (s contextSection) label() string {
	if s == contextSectionSkills {
		return "skills/"
	}
	return "instructions.md"
}

// conflictResolution is what deploy does with sections edited in the Hub.
type conflictResolution int

const (
	conflictOverwrite conflictResolution = iota
	conflictKeepHub
)

// deployManifest holds one hash per deploy-owned section; nil when the section
// is absent.
type deployManifest struct {
	Instructions *string `json:"instructions"`
	Skills       *string `json:"skills"`
}

func sameHash(left, right *string) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}

func (m deployManifest) equal(other deployManifest) bool {
	return sameHash(m.Instructions, other.Instructions) && sameHash(m.Skills, other.Skills)
}

// content is the manifest as deploy commits it.
func (m deployManifest) content() (string, error) {
	encoded, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(encoded) + "\n", nil
}

type deployManifestSnapshot struct {
	rawContent string
	parsed     deployManifest
}

// hubContextState is what a Hub snapshot says about the deploy-owned sections.
type hubContextState struct {
	// manifest is nil when the repo has no deploy manifest yet.
	manifest          *deployManifestSnapshot
	deployOwnedHashes deployManifest
}

func readHubContextState(files map[string]any) (hubContextState, error) {
	manifest, err := readDeployManifest(files)
	if err != nil {
		return hubContextState{}, err
	}
	hashes, err := hashHubContext(files)
	if err != nil {
		return hubContextState{}, err
	}
	return hubContextState{manifest: manifest, deployOwnedHashes: hashes}, nil
}

func (s hubContextState) equal(other hubContextState) bool {
	if (s.manifest == nil) != (other.manifest == nil) {
		return false
	}
	if s.manifest != nil && (s.manifest.rawContent != other.manifest.rawContent || !s.manifest.parsed.equal(other.manifest.parsed)) {
		return false
	}
	return s.deployOwnedHashes.equal(other.deployOwnedHashes)
}

func (s hubContextState) conflictsWithLocal(localHashes deployManifest) []contextSection {
	if s.manifest == nil {
		return nil
	}
	return detectConflicts(s.manifest.parsed, s.deployOwnedHashes, localHashes)
}

// syncPlan is an inspected sync: what is local, what the Hub holds, and which
// sections were edited in the Hub since the last deploy.
type syncPlan struct {
	repo  string
	local localContext
	// parentCommit is "" for a repo with no directory yet.
	parentCommit string
	existing     map[string]any
	hubState     hubContextState
	localHashes  deployManifest
	conflicts    []contextSection
}

// conflictSections are the sections edited in the Hub since the last sync.
func (p *syncPlan) conflictSections() []contextSection { return p.conflicts }

// deployContext is the Context Hub metadata the deploy entry is compiled with
// when the sync is applied with resolution.
func (p *syncPlan) deployContext(resolution conflictResolution) DeployContext {
	hasSkills := p.local.hasSkills
	if p.keepsHubSection(resolution, contextSectionSkills) {
		hasSkills = false
		for path := range p.existing {
			if strings.HasPrefix(path, "skills/") {
				hasSkills = true
				break
			}
		}
	}
	return DeployContext{Repo: p.repo, HasSkills: hasSkills}
}

func (p *syncPlan) keepsHubSection(resolution conflictResolution, section contextSection) bool {
	return resolution == conflictKeepHub && slices.Contains(p.conflicts, section)
}

// syncSummary is the result of syncing local context into Context Hub.
type syncSummary struct {
	changed          bool
	hadLocalMemories bool
	// orphanedHubMemoryCount is how many Hub memory files exist but will not
	// be mounted, because the project declares no memory. Zero when memory is
	// enabled.
	//
	// A count rather than the paths: an agent chooses its own filenames, so a
	// path like memories/agent/archive/2026-08-05-jane-doe-leave.md is memory
	// content. Keeping paths out of the struct means no caller can print them
	// by accident.
	orphanedHubMemoryCount int
}

// prepareContextSync inspects local and Hub context without changing directory
// contents. memoryEnabled enables only the deployment-shared agent seed.
func prepareContextSync(ctx context.Context, client *ContextHubClient, project *Project, repo string, memoryEnabled bool) (*syncPlan, error) {
	if err := client.EnsureRepo(ctx, repo); err != nil {
		return nil, err
	}
	local, err := collectLocalContext(project, memoryEnabled)
	if err != nil {
		return nil, err
	}
	snapshot, err := client.GetDirectory(ctx, repo)
	if err != nil {
		return nil, err
	}
	localHashes := hashLocalContext(local)
	hubState, err := readHubContextState(snapshot.Files)
	if err != nil {
		return nil, err
	}
	return &syncPlan{
		repo:         repo,
		local:        local,
		parentCommit: snapshot.CommitHash,
		existing:     snapshot.Files,
		hubState:     hubState,
		localHashes:  localHashes,
		conflicts:    hubState.conflictsWithLocal(localHashes),
	}, nil
}

// applyContextSync applies a prepared context sync while preserving all
// Hub-owned memory files.
func applyContextSync(ctx context.Context, client *ContextHubClient, plan *syncPlan, resolution conflictResolution) (syncSummary, error) {
	preserveInstructions := plan.keepsHubSection(resolution, contextSectionInstructions)
	preserveSkills := plan.keepsHubSection(resolution, contextSectionSkills)
	var baseline *deployManifest
	if plan.hubState.manifest != nil {
		baseline = &plan.hubState.manifest.parsed
	}
	files, err := buildCommitFiles(plan.existing, plan.local, preserveInstructions, preserveSkills, baseline, plan.localHashes)
	if err != nil {
		return syncSummary{}, err
	}

	changed := len(files) > 0
	if changed {
		if err := client.CreateDirectoryCommit(ctx, plan.repo, plan.parentCommit, files, "deploy", "mda deploy"); err != nil {
			return syncSummary{}, err
		}
	} else {
		current, err := client.GetDirectory(ctx, plan.repo)
		if err != nil {
			return syncSummary{}, err
		}
		state, err := readHubContextState(current.Files)
		if err != nil {
			return syncSummary{}, err
		}
		if !state.equal(plan.hubState) {
			return syncSummary{}, fmt.Errorf("Context Hub repo '%s' changed during deploy; rerun `mda deploy` to retry", plan.repo)
		}
	}

	orphaned := 0
	if !plan.local.memoryEnabled {
		orphaned = countHubMemoryFiles(plan.existing)
	}
	return syncSummary{changed: changed, hadLocalMemories: plan.local.hasLocalMemories, orphanedHubMemoryCount: orphaned}, nil
}

// linkContextRepoToAgent gives repo and its user and assistant memory repos
// their type tag, and tags them with the agent bound to deploymentID, so they
// show in that agent's Context Hub list. Call after the deployment exists.
// Failures print a warning to out and do not stop the deploy.
//
// The runtimes do the same for memory repos they create, so this changes only
// the repos that miss a tag, such as repos created before the runtimes did.
func linkContextRepoToAgent(ctx context.Context, out io.Writer, client *Client, contextClient *ContextHubClient, deploymentID, repo string) {
	var repos []RepoSummary
	listed, err := contextClient.ListAgentRepos(ctx)
	if err != nil {
		warnLinkFailed(out, repo+"--*", err)
	}
	for _, summary := range listed {
		if summary.Handle == repo || isMemoryChildRepo(summary.Handle, repo) {
			repos = append(repos, summary)
		}
	}
	for _, summary := range repos {
		typeTag, ok := repoTypeTag(summary.Handle, repo)
		// The list may be stale or hold another workspace's public repo with
		// this handle, so AddTypeTag reads the repo again before it updates.
		if !ok || summary.HasTypeTag(typeTag) {
			continue
		}
		if err := contextClient.AddTypeTag(ctx, summary.Handle, typeTag); err != nil {
			warnLinkFailed(out, summary.Handle, err)
		}
	}

	tag, ok, err := client.DeploymentAgentTagValueID(ctx, deploymentID)
	if err != nil {
		warnLinkFailed(out, repo, err)
		return
	}
	if !ok {
		return
	}
	if err := contextClient.TagRepo(ctx, repo, tag); err != nil {
		warnLinkFailed(out, repo, err)
	}
	if err := linkMemoryRepos(ctx, out, contextClient, repo, tag, repos); err != nil {
		warnLinkFailed(out, repo+"--*", err)
	}
}

// linkMemoryRepos tags each memory repo of repo in repos that does not have
// tag yet.
func linkMemoryRepos(ctx context.Context, out io.Writer, contextClient *ContextHubClient, repo, tag string, repos []RepoSummary) error {
	tagged, err := contextClient.ListAgentRepoHandlesTagged(ctx, tag)
	if err != nil {
		return err
	}
	for _, summary := range repos {
		if summary.Handle == repo || slices.Contains(tagged, summary.Handle) {
			continue
		}
		if err := contextClient.TagRepo(ctx, summary.Handle, tag); err != nil {
			warnLinkFailed(out, summary.Handle, err)
		}
	}
	return nil
}

func warnLinkFailed(out io.Writer, repo string, err error) {
	logWarning(out, fmt.Sprintf("Could not link Context Hub repo '%s' to its LangSmith agent: %v. Deploy will continue.", repo, err))
}

// countHubMemoryFiles is how many memories/** files the Hub snapshot already
// has. Deliberately a count, not the paths: see
// syncSummary.orphanedHubMemoryCount.
func countHubMemoryFiles(files map[string]any) int {
	count := 0
	for path := range files {
		if strings.HasPrefix(path, MemoriesDir+"/") {
			count++
		}
	}
	return count
}

// localContext is the deploy-owned context a project ships.
type localContext struct {
	// files maps a /-separated repo path to its text.
	files            map[string]string
	hasSkills        bool
	hasLocalMemories bool
	memoryEnabled    bool
}

// localContextHasSkills reports whether the project ships deploy-owned skills,
// which is what a sync with the repository winning reports as HasSkills.
func localContextHasSkills(project *Project) (bool, error) {
	local, err := collectLocalContext(project, true)
	return local.hasSkills, err
}

func collectLocalContext(project *Project, memoryEnabled bool) (localContext, error) {
	root := projectContextRoot(project)
	files := map[string]string{}

	instructions := filepath.Join(root, InstructionsFile)
	if isRegularFile(instructions) {
		content, err := readUTF8ContextFile(instructions)
		if err != nil {
			return localContext{}, err
		}
		files[InstructionsFile] = content
	}

	skills := filepath.Join(root, SkillsDir)
	if isDirectory(skills) {
		if err := collectSkillFiles(skills, SkillsDir, files); err != nil {
			return localContext{}, err
		}
	}

	hasSkills := false
	for path := range files {
		if strings.HasPrefix(path, "skills/") {
			hasSkills = true
			break
		}
	}
	return localContext{
		files:            files,
		hasSkills:        hasSkills,
		hasLocalMemories: isDirectory(filepath.Join(root, MemoriesDir)),
		memoryEnabled:    memoryEnabled,
	}, nil
}

// collectSkillFiles reads the regular files under dir into files, keyed by
// their repo path below repoPath. Junk directories and files are skipped, and
// so are symlinks below the skills directory.
func collectSkillFiles(dir, repoPath string, files map[string]string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		child := repoPath + "/" + entry.Name()
		switch {
		case entry.IsDir():
			if isJunkDir(path) {
				continue
			}
			if err := collectSkillFiles(path, child, files); err != nil {
				return err
			}
		case entry.Type().IsRegular() && !isJunkFile(path):
			content, err := readUTF8ContextFile(path)
			if err != nil {
				return err
			}
			files[child] = content
		}
	}
	return nil
}

func readUTF8ContextFile(path string) (string, error) {
	content, err := os.ReadFile(path)
	if err == nil && !utf8.Valid(content) {
		err = errors.New("stream did not contain valid UTF-8")
	}
	if err != nil {
		return "", fmt.Errorf("Context Hub only accepts UTF-8 text files; failed to read %s: %w", path, err)
	}
	return string(content), nil
}

func readDeployManifest(existing map[string]any) (*deployManifestSnapshot, error) {
	entry, ok := existing[deployManifestFile]
	if !ok {
		return nil, nil
	}
	content, ok := hubEntryContent(entry)
	if !ok {
		return nil, errors.New("Context Hub deploy manifest is not a text file")
	}
	var parsed deployManifest
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return nil, fmt.Errorf("Context Hub deploy manifest is invalid: %w", err)
	}
	// Unmarshal accepts a bare null for a struct; a manifest is an object.
	if bytes.Equal(bytes.TrimSpace([]byte(content)), []byte("null")) {
		return nil, errors.New("Context Hub deploy manifest is invalid: invalid type: null, expected struct DeployManifest")
	}
	return &deployManifestSnapshot{rawContent: content, parsed: parsed}, nil
}

func hashLocalContext(local localContext) deployManifest {
	var manifest deployManifest
	if content, ok := local.files[InstructionsFile]; ok {
		hash := hashFiles(map[string]string{InstructionsFile: content})
		manifest.Instructions = &hash
	}
	skills := map[string]string{}
	for path, content := range local.files {
		if strings.HasPrefix(path, "skills/") {
			skills[path] = content
		}
	}
	manifest.Skills = hashFilesIfAny(skills)
	return manifest
}

func hashHubContext(existing map[string]any) (deployManifest, error) {
	var manifest deployManifest
	if entry, ok := existing[InstructionsFile]; ok {
		content, ok := hubEntryContent(entry)
		if !ok {
			return deployManifest{}, errors.New("Context Hub instructions.md is not a text file")
		}
		hash := hashFiles(map[string]string{InstructionsFile: content})
		manifest.Instructions = &hash
	}
	skills := map[string]string{}
	for _, path := range slices.Sorted(maps.Keys(existing)) {
		if !strings.HasPrefix(path, "skills/") {
			continue
		}
		content, ok := hubEntryContent(existing[path])
		if !ok {
			return deployManifest{}, fmt.Errorf("Context Hub skill '%s' is not a text file", path)
		}
		skills[path] = content
	}
	manifest.Skills = hashFilesIfAny(skills)
	return manifest, nil
}

func hashFilesIfAny(files map[string]string) *string {
	if len(files) == 0 {
		return nil
	}
	hash := hashFiles(files)
	return &hash
}

// hashFiles is the 128-bit FNV-1a hash of the files in path order, each path
// and content prefixed with its length as 8 big-endian bytes.
func hashFiles(files map[string]string) string {
	// The offset basis 0x6c62272e07bb014262b821756295c58d and the prime
	// 2^88 + 0x13b, as high and low 64-bit halves.
	const (
		primeHigh = 1 << 24
		primeLow  = 0x13b
	)
	high, low := uint64(0x6c62272e07bb0142), uint64(0x62b821756295c58d)
	mix := func(data []byte) {
		for _, b := range data {
			low ^= uint64(b)
			carry, product := bits.Mul64(low, primeLow)
			high = high*primeLow + low*primeHigh + carry
			low = product
		}
	}
	var length [8]byte
	for _, path := range slices.Sorted(maps.Keys(files)) {
		for _, part := range []string{path, files[path]} {
			binary.BigEndian.PutUint64(length[:], uint64(len(part)))
			mix(length[:])
			mix([]byte(part))
		}
	}
	return fmt.Sprintf("fnv1a128:%016x%016x", high, low)
}

// detectConflicts names the sections whose Hub content differs from both the
// last deploy and the local version: edited in the Hub, and about to be lost.
func detectConflicts(baseline, hub, local deployManifest) []contextSection {
	var conflicts []contextSection
	if !sameHash(hub.Instructions, baseline.Instructions) && !sameHash(hub.Instructions, local.Instructions) {
		conflicts = append(conflicts, contextSectionInstructions)
	}
	if !sameHash(hub.Skills, baseline.Skills) && !sameHash(hub.Skills, local.Skills) {
		conflicts = append(conflicts, contextSectionSkills)
	}
	return conflicts
}

// buildCommitFiles is the commit that brings the Hub in line with local: a
// file entry to write a path, nil to delete it. Empty when nothing changes.
func buildCommitFiles(existing map[string]any, local localContext, preserveInstructions, preserveSkills bool, baseline *deployManifest, localHashes deployManifest) (map[string]any, error) {
	files := map[string]any{}

	if !preserveInstructions {
		upsertOrDeleteInstructions(existing, local, files)
	}
	if !preserveSkills {
		upsertLocalFiles(existing, local, files)
		deleteStaleSkills(existing, local, files)
	}
	if local.memoryEnabled {
		ensureMemorySeed(existing, files)
	}

	manifest := localHashes
	if preserveInstructions {
		manifest.Instructions = nil
		if baseline != nil {
			manifest.Instructions = baseline.Instructions
		}
	}
	if preserveSkills {
		manifest.Skills = nil
		if baseline != nil {
			manifest.Skills = baseline.Skills
		}
	}
	content, err := manifest.content()
	if err != nil {
		return nil, err
	}
	upsertFileIfChanged(existing, files, deployManifestFile, content)

	return files, nil
}

func upsertOrDeleteInstructions(existing map[string]any, local localContext, files map[string]any) {
	if content, ok := local.files[InstructionsFile]; ok {
		upsertFileIfChanged(existing, files, InstructionsFile, content)
	} else if _, ok := existing[InstructionsFile]; ok {
		files[InstructionsFile] = nil
	}
}

func upsertLocalFiles(existing map[string]any, local localContext, files map[string]any) {
	for path, content := range local.files {
		if path != InstructionsFile {
			upsertFileIfChanged(existing, files, path, content)
		}
	}
}

func deleteStaleSkills(existing map[string]any, local localContext, files map[string]any) {
	for path := range existing {
		if _, kept := local.files[path]; strings.HasPrefix(path, "skills/") && !kept {
			files[path] = nil
		}
	}
}

// ensureMemorySeed prefers the agent-scoped slice. When only a legacy flat
// memories/AGENTS.md exists, its contents are copied into
// memories/agent/AGENTS.md so identity scope `memory: "agent"` (and the local
// mock) still remount hot memory. An existing agent-scoped file is never
// rewritten.
func ensureMemorySeed(existing, files map[string]any) {
	content, write := ResolveAgentMemorySeed(hubEntryContentPointer(existing[AgentMemoryFile]), hubEntryContentPointer(existing[FlatMemoryFile]))
	if write {
		files[AgentMemoryFile] = hubFileEntry(content)
	}
}

func upsertFileIfChanged(existing, files map[string]any, path, content string) {
	if current, ok := hubEntryContent(existing[path]); !ok || current != content {
		files[path] = hubFileEntry(content)
	}
}

func hubFileEntry(content string) map[string]any {
	return map[string]any{"type": "file", "content": content}
}

// hubEntryContent is the text of a directory entry, when it has one.
func hubEntryContent(entry any) (string, bool) {
	object, _ := entry.(map[string]any)
	content, ok := object["content"].(string)
	return content, ok
}

func hubEntryContentPointer(entry any) *string {
	if content, ok := hubEntryContent(entry); ok {
		return &content
	}
	return nil
}

// contextHubStepFailed leaves the line a failed spinner step leaves behind. A
// cancelled step is closed by the command instead.
func contextHubStepFailed(out io.Writer, message string, err error) {
	if !IsCancellation(err) {
		logStepFailed(out, message)
	}
}

// planContextHubSync inspects the Hub and settles how conflicts are resolved,
// asking on term when no strategy was given.
func planContextHubSync(ctx context.Context, term *Terminal, contextClient *ContextHubClient, project *Project, name string, memoryEnabled bool, strategy ContextStrategy) (*syncPlan, conflictResolution, error) {
	plan, err := prepareContextSync(ctx, contextClient, project, name, memoryEnabled)
	if err != nil {
		contextHubStepFailed(term.Stderr, "Could not inspect Context Hub context", err)
		return nil, conflictOverwrite, err
	}
	logStep(term.Stderr, "Checked Context Hub context")

	resolution, err := resolveContextConflicts(term, plan.conflictSections(), strategy)
	if err != nil {
		return nil, conflictOverwrite, err
	}
	return plan, resolution, nil
}

// syncContextAfterPreflight applies a planned sync only once preflight passes,
// so a deploy that cannot proceed commits nothing to the Hub.
func syncContextAfterPreflight(ctx context.Context, term *Terminal, contextClient *ContextHubClient, project *Project, name string, plan *syncPlan, resolution conflictResolution, preflight func() error) error {
	if err := preflight(); err != nil {
		return err
	}
	return applyContextHubSync(ctx, term, contextClient, project, name, plan, resolution)
}

// syncContextHub plans and applies a sync in one step, returning the Context
// Hub metadata to compile with.
func syncContextHub(ctx context.Context, term *Terminal, contextClient *ContextHubClient, project *Project, name string, memoryEnabled bool, strategy ContextStrategy) (DeployContext, error) {
	plan, resolution, err := planContextHubSync(ctx, term, contextClient, project, name, memoryEnabled, strategy)
	if err != nil {
		return DeployContext{}, err
	}
	deployContext := plan.deployContext(resolution)
	if err := applyContextHubSync(ctx, term, contextClient, project, name, plan, resolution); err != nil {
		return DeployContext{}, err
	}
	return deployContext, nil
}

// applyContextHubSync commits a planned sync and reports what it did.
func applyContextHubSync(ctx context.Context, term *Terminal, contextClient *ContextHubClient, project *Project, name string, plan *syncPlan, resolution conflictResolution) error {
	out := term.Stderr
	preserved := resolution == conflictKeepHub && len(plan.conflictSections()) > 0
	summary, err := applyContextSync(ctx, contextClient, plan, resolution)
	if err != nil {
		contextHubStepFailed(out, "Could not sync Context Hub context", err)
		return err
	}
	if summary.changed {
		logStep(out, fmt.Sprintf("Synced Context Hub context (%s)", name))
	} else {
		logStep(out, "Context Hub context already current")
	}
	if preserved {
		logWarning(out, "Preserved Context Hub edits; local context was not applied to those sections.")
	}
	if summary.hadLocalMemories {
		logWarning(out, "Local memories/ is not deploy-owned. Agent memory lives in Context Hub and will not be overwritten by deploy.")
	}
	// Memory is opt-in, so a project that stops declaring it keeps whatever
	// the Hub already holds: untouched, but unmounted. Say so rather than
	// letting durable knowledge go quiet. A count only; contents and paths are
	// never shown.
	if count := summary.orphanedHubMemoryCount; count > 0 {
		logWarning(out, fmt.Sprintf(
			"This project declares no memory, so %d existing Context Hub "+
				"memory file(s) will not be mounted (they are preserved, not deleted). "+
				"Add memory.%s with `%s` to mount them again.",
			count, project.Language.Extension(), declareMemorySnippet(project.Language)))
	}
	return nil
}

// resolveContextConflicts decides what happens to sections edited in the Hub:
// the given strategy, else the person's answer. Without a terminal there is
// nobody to ask, so a strategy is required.
func resolveContextConflicts(term *Terminal, conflicts []contextSection, strategy ContextStrategy) (conflictResolution, error) {
	if len(conflicts) == 0 {
		return conflictOverwrite, nil
	}
	switch strategy {
	case ContextStrategyOverwrite:
		return conflictOverwrite, nil
	case ContextStrategyKeepHub:
		return conflictKeepHub, nil
	}

	labels := make([]string, len(conflicts))
	for i, section := range conflicts {
		labels[i] = section.label()
	}
	changed := strings.Join(labels, " and ")
	if !term.StdinIsTerminal {
		return conflictOverwrite, fmt.Errorf(
			"Context Hub %s changed since the last MDA sync. Re-run with "+
				"--context-strategy overwrite or --context-strategy keep-hub.", changed)
	}

	logWarning(term.Stderr, fmt.Sprintf("Context Hub %s changed since the last MDA sync.", changed))
	overwrite, err := term.confirm(fmt.Sprintf("Overwrite Hub-edited %s with the local version?", changed))
	if err != nil {
		return conflictOverwrite, err
	}
	if overwrite {
		return conflictOverwrite, nil
	}
	return conflictKeepHub, nil
}
