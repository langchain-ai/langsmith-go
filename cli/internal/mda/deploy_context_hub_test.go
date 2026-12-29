package mda

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type hubStubResponse struct {
	status int
	body   string
}

// hubSequenceStub answers requests with responses in order.
func hubSequenceStub(t *testing.T, responses ...hubStubResponse) *stubServer {
	t.Helper()
	served := 0
	return newStubServer(t, func(recordedRequest) (int, string) {
		if served >= len(responses) {
			t.Errorf("unexpected request %d", served+1)
			return 500, `{}`
		}
		response := responses[served]
		served++
		return response.status, response.body
	})
}

func contextTestProject(root, agentFile string) *Project {
	return &Project{Root: root, Language: TypeScript, AgentFile: agentFile, Files: []string{agentFile}}
}

func enabledLocalContext() localContext {
	return localContext{files: map[string]string{}, memoryEnabled: true}
}

func buildAllCommitFiles(t *testing.T, existing map[string]any, local localContext) map[string]any {
	t.Helper()
	baseline, err := readDeployManifest(existing)
	if err != nil {
		t.Fatal(err)
	}
	var parsed *deployManifest
	if baseline != nil {
		parsed = &baseline.parsed
	}
	files, err := buildCommitFiles(existing, local, false, false, parsed, hashLocalContext(local))
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func noOpSyncPlan(t *testing.T, existing map[string]any, localHashes deployManifest) *syncPlan {
	t.Helper()
	hubState, err := readHubContextState(existing)
	if err != nil {
		t.Fatal(err)
	}
	return &syncPlan{
		repo:         "my-agent",
		local:        localContext{files: map[string]string{}},
		parentCommit: "old",
		existing:     existing,
		hubState:     hubState,
		localHashes:  localHashes,
	}
}

func manifestContent(t *testing.T, manifest deployManifest) string {
	t.Helper()
	content, err := manifest.content()
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func hashOf(path, content string) *string {
	hash := hashFiles(map[string]string{path: content})
	return &hash
}

func quietTerminal() (*Terminal, *bytes.Buffer) {
	stderr := &bytes.Buffer{}
	return &Terminal{Stdin: strings.NewReader(""), Stderr: stderr}, stderr
}

func ok(body string) hubStubResponse { return hubStubResponse{200, body} }

// linkRepo runs the link against a server that lists the deployment repo and
// three memory repos (one of another agent), adds the missing type tags to the
// tags it reads back for each repo (one gained a tag after the list), returns
// one tagged agent, answers the deployment repo tagging with taggingStatus,
// and tags the one memory repo without the agent tag.
func linkRepo(t *testing.T, taggingStatus int) []recordedRequest {
	t.Helper()
	stub := hubSequenceStub(t,
		ok(`{"repos":[{"repo_handle":"repo-handle","tags":["managed-deepagents"]},{"repo_handle":"repo-handle--u--old","tags":["managed-deepagents","user"]},{"repo_handle":"repo-handle--a--new","tags":["mine"]},{"repo_handle":"repo-handle-staging--u--other","tags":[]}],"total":4}`),
		ok(`{"repo":{"tags":["managed-deepagents"]}}`),
		ok(`{}`),
		ok(`{"repo":{"tags":["mine","saved-later"]}}`),
		ok(`{}`),
		ok(`{"items":[{"id":"actual-agent","tag_value_id":"agent-tag"}],"next_cursor":null}`),
		ok(`{"repo":{"id":"repo-id"}}`),
		hubStubResponse{taggingStatus, `{}`},
		ok(`{"repos":[{"repo_handle":"repo-handle--u--old"}],"total":1}`),
		ok(`{"repo":{"id":"memory-repo-id"}}`),
		ok(`{}`),
	)
	client := testClient(t, stub.URL, stub.URL, "")
	hub, err := newContextHubClient(client, stub.URL, stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	linkContextRepoToAgent(context.Background(), &bytes.Buffer{}, client, hub, "deployment-id", "repo-handle")
	return stub.recorded()
}

func hubRequestLine(r recordedRequest) string { return r.Method + " " + r.Path }

func TestContextAgentLinkAddsMissingTypeTags(t *testing.T) {
	requests := linkRepo(t, 200)
	for index, want := range map[int]string{
		1: "GET /api/v1/repos/-/repo-handle",
		2: "PATCH /api/v1/repos/-/repo-handle",
		3: "GET /api/v1/repos/-/repo-handle--a--new",
		4: "PATCH /api/v1/repos/-/repo-handle--a--new",
	} {
		if got := hubRequestLine(requests[index]); got != want {
			t.Errorf("request %d = %s, want %s", index, got, want)
		}
	}
	if requests[2].Body != `{"tags":["managed-deepagents","agent"]}` {
		t.Errorf("agent repo tags = %s", requests[2].Body)
	}
	if requests[4].Body != `{"tags":["mine","saved-later","managed-deepagents","assistant"]}` {
		t.Errorf("memory repo tags = %s", requests[4].Body)
	}
}

func TestContextAgentLinkTagsTheRepoWithItsAgent(t *testing.T) {
	requests := linkRepo(t, 200)
	if got := hubRequestLine(requests[6]); got != "GET /api/v1/repos/-/repo-handle" {
		t.Errorf("request 6 = %s", got)
	}
	if got := hubRequestLine(requests[7]); got != "POST /api/v1/workspaces/current/taggings" {
		t.Errorf("request 7 = %s", got)
	}
	if requests[7].Body != `{"tag_value_id":"agent-tag","resource_type":"agent","resource_id":"repo-id"}` {
		t.Errorf("tagging = %s", requests[7].Body)
	}
}

func TestContextAgentLinkDoesNotFailDeployWhenTaggingIsDenied(t *testing.T) {
	if got := len(linkRepo(t, 403)); got != 11 {
		t.Errorf("requests = %d, want 11", got)
	}
}

func TestContextAgentLinkTagsOnlyUntaggedMemoryRepos(t *testing.T) {
	requests := linkRepo(t, 200)
	if requests[8].Method != "GET" || requests[8].Path != "/api/v1/repos" || !strings.Contains(requests[8].Query, "tag_value_id=agent-tag") {
		t.Errorf("request 8 = %s?%s", hubRequestLine(requests[8]), requests[8].Query)
	}
	if got := hubRequestLine(requests[9]); got != "GET /api/v1/repos/-/repo-handle--a--new" {
		t.Errorf("request 9 = %s", got)
	}
	var tagging map[string]any
	if err := json.Unmarshal([]byte(requests[10].Body), &tagging); err != nil || tagging["resource_id"] != "memory-repo-id" {
		t.Errorf("tagging = %s (%v)", requests[10].Body, err)
	}
	if len(requests) != 11 {
		t.Errorf("requests = %d, want 11", len(requests))
	}
}

func TestContextAgentLinkWarnsAndContinues(t *testing.T) {
	stub := hubSequenceStub(t,
		hubStubResponse{403, `{"detail":"missing permission"}`},
		ok(`{"items":[]}`),
	)
	client := testClient(t, stub.URL, stub.URL, "")
	hub, err := newContextHubClient(client, stub.URL, stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	out := &bytes.Buffer{}
	linkContextRepoToAgent(context.Background(), out, client, hub, "deployment-id", "repo-handle")
	if !strings.Contains(out.String(), "Could not link Context Hub repo 'repo-handle--*' to its LangSmith agent: ") ||
		!strings.Contains(out.String(), "missing permission (HTTP 403). Deploy will continue.") {
		t.Errorf("warning = %q", out.String())
	}
}

func TestCollectLocalContextReadsInstructionsAndSkillsNextToAgent(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "src/agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "src/instructions.md", "Be direct.\n")
	writeTestFile(t, root, "src/skills/research/SKILL.md", "Research.\n")
	writeTestFile(t, root, "instructions.md", "ignore root\n")

	local, err := collectLocalContext(contextTestProject(root, filepath.Join("src", "agent.ts")), true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"instructions.md": "Be direct.\n", "skills/research/SKILL.md": "Research.\n"}
	if !reflect.DeepEqual(local.files, want) || !local.hasSkills {
		t.Errorf("local = %+v", local)
	}
	if has, err := localContextHasSkills(contextTestProject(root, filepath.Join("src", "agent.ts"))); err != nil || !has {
		t.Errorf("localContextHasSkills = %v, %v", has, err)
	}
}

func TestCollectLocalContextMarksLocalMemoriesWithoutUploadingThem(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "memories/agent/AGENTS.md", "local memory\n")

	local, err := collectLocalContext(contextTestProject(root, "agent.ts"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !local.hasLocalMemories || len(local.files) != 0 {
		t.Errorf("local = %+v", local)
	}
}

func TestCollectLocalContextSkipsTheMemorySeedWhenMemoryIsOff(t *testing.T) {
	// A project that declares no memory must not have a hot file seeded for
	// it: deploy and the runtime read the same decision.
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")

	local, err := collectLocalContext(contextTestProject(root, "agent.ts"), false)
	if err != nil {
		t.Fatal(err)
	}
	if _, seeded := local.files[AgentMemoryFile]; local.memoryEnabled || seeded {
		t.Errorf("local = %+v", local)
	}
}

func TestCountHubMemoryFilesCountsMemoryFilesOnly(t *testing.T) {
	files := map[string]any{
		"instructions.md":          hubFile("prompt\n"),
		"memories/agent/AGENTS.md": hubFile("learned\n"),
		"memories/agent/notes.md":  hubFile("more\n"),
		"skills/x/SKILL.md":        hubFile("skill\n"),
	}
	// A count, never the paths: agent-chosen filenames are memory content.
	if got := countHubMemoryFiles(files); got != 2 {
		t.Errorf("count = %d, want 2", got)
	}
}

func TestCollectLocalContextErrorsOnNonUTF8Skills(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "skills/binary/SKILL.md", "\xff\xfe\xfd")

	_, err := collectLocalContext(contextTestProject(root, "agent.ts"), true)
	if err == nil || !strings.Contains(err.Error(), "Context Hub only accepts UTF-8") {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestCollectLocalContextSkipsOSJunkInSkills(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "skills/research/SKILL.md", "Research skill.\n")
	writeTestFile(t, root, "skills/research/.DS_Store", "\x00\x01\x02\xff")

	local, err := collectLocalContext(contextTestProject(root, "agent.ts"), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"skills/research/SKILL.md": "Research skill.\n"}; !reflect.DeepEqual(local.files, want) {
		t.Errorf("files = %v", local.files)
	}
}

func TestCollectLocalContextKeepsSkillSubtreesNamedLikeProjectDirs(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	want := map[string]string{
		"skills/release/build/steps.md":    "Build steps.\n",
		"skills/release/dist/notes.md":     "Dist notes.\n",
		"skills/release/evals/rubric.md":   "Rubric.\n",
		"skills/release/memories/hints.md": "Hints.\n",
	}
	for path, content := range want {
		writeTestFile(t, root, path, content)
	}

	local, err := collectLocalContext(contextTestProject(root, "agent.ts"), true)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(local.files, want) {
		t.Errorf("files = %v", local.files)
	}
}

func TestBuildCommitFilesUpdatesLocalContextAndPreservesMemories(t *testing.T) {
	existing := map[string]any{
		"instructions.md":       hubFile("old\n"),
		"skills/stale/SKILL.md": hubFile("stale\n"),
		AgentMemoryFile:         hubFile("remember\n"),
		"memories/notes.md":     hubFile("keep\n"),
	}
	local := enabledLocalContext()
	local.files["instructions.md"] = "new\n"
	local.files["skills/new/SKILL.md"] = "new skill\n"

	files := buildAllCommitFiles(t, existing, local)

	if !reflect.DeepEqual(files["instructions.md"], hubFile("new\n")) || !reflect.DeepEqual(files["skills/new/SKILL.md"], hubFile("new skill\n")) {
		t.Errorf("files = %v", files)
	}
	if deleted, present := files["skills/stale/SKILL.md"]; !present || deleted != nil {
		t.Errorf("stale skill = %v, %v", deleted, present)
	}
	for _, path := range []string{AgentMemoryFile, "memories/notes.md"} {
		if _, present := files[path]; present {
			t.Errorf("commit touches %s", path)
		}
	}
}

func TestBuildCommitFilesCreatesAnEmptyMemoryFileWhenAbsent(t *testing.T) {
	files := buildAllCommitFiles(t, map[string]any{}, enabledLocalContext())

	// The file exists so the Hub shows where memory lives and `edit_file`
	// works on the first save, but it holds no platform prose: the
	// instructions are injected by the runtime.
	if !reflect.DeepEqual(files[AgentMemoryFile], hubFile("")) || DefaultMemoryContent != "" {
		t.Errorf("seed = %v", files[AgentMemoryFile])
	}
}

func TestBuildCommitFilesMigratesFlatMemoryIntoAgentSlice(t *testing.T) {
	files := buildAllCommitFiles(t, map[string]any{FlatMemoryFile: hubFile("legacy\n")}, enabledLocalContext())

	if !reflect.DeepEqual(files[AgentMemoryFile], hubFile("legacy\n")) {
		t.Errorf("seed = %v", files[AgentMemoryFile])
	}
	// Copied, not moved: nothing here deletes memory.
	if _, present := files[FlatMemoryFile]; present {
		t.Error("commit touches the flat memory file")
	}
}

func TestBuildCommitFilesLeavesAgentWrittenMemoryUntouched(t *testing.T) {
	// A redeploy must not rewrite durable memory at all.
	files := buildAllCommitFiles(t, map[string]any{AgentMemoryFile: hubFile("- favorite color: blue\n")}, enabledLocalContext())

	if _, present := files[AgentMemoryFile]; present {
		t.Error("commit rewrites agent memory")
	}
}

func TestAssistantOnlyDeclarationNeverSeedsOrUpdatesSharedMemory(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "memory.ts", "export const memory = defineMemory({ assistant: memoryLayer() });\n")
	writeTestFile(t, root, "memories/assistant/AGENTS.md", "local memory\n")
	project := contextTestProject(root, "agent.ts")
	project.Files = append(project.Files, "memory.ts")
	memory, err := ResolveMemory(project)
	if err != nil {
		t.Fatal(err)
	}
	if !memory.AssistantEnabled() {
		t.Fatal("assistant memory is not enabled")
	}
	local, err := collectLocalContext(project, memory.AgentEnabled())
	if err != nil {
		t.Fatal(err)
	}
	if !local.hasLocalMemories {
		t.Error("local memories not detected")
	}
	for _, existing := range []map[string]any{
		{},
		{"memories/assistant/AGENTS.md": hubFile("existing\n"), AgentMemoryFile: hubFile("shared\n")},
	} {
		for path := range buildAllCommitFiles(t, existing, local) {
			if strings.HasPrefix(path, "memories/") {
				t.Errorf("commit touches %s", path)
			}
		}
	}
}

func TestBuildCommitFilesSkipsMemoryFileWhenMemoryIsDisabled(t *testing.T) {
	files := buildAllCommitFiles(t, map[string]any{}, localContext{files: map[string]string{}})

	if _, present := files[AgentMemoryFile]; present {
		t.Error("commit seeds memory")
	}
}

func TestBuildCommitFilesDeletesRemoteInstructionsWhenLocalIsAbsent(t *testing.T) {
	existing := map[string]any{"instructions.md": hubFile("old\n"), AgentMemoryFile: hubFile("")}

	files := buildAllCommitFiles(t, existing, enabledLocalContext())

	if deleted, present := files["instructions.md"]; !present || deleted != nil {
		t.Errorf("instructions = %v, %v", deleted, present)
	}
}

func TestBuildCommitFilesIsEmptyWhenContextIsCurrent(t *testing.T) {
	local := enabledLocalContext()
	local.files["instructions.md"] = "same\n"
	local.files["skills/research/SKILL.md"] = "same skill\n"
	existing := map[string]any{
		"instructions.md":          hubFile("same\n"),
		"skills/research/SKILL.md": hubFile("same skill\n"),
		AgentMemoryFile:            hubFile(""),
		deployManifestFile:         hubFile(manifestContent(t, hashLocalContext(local))),
	}

	if files := buildAllCommitFiles(t, existing, local); len(files) != 0 {
		t.Errorf("files = %v", files)
	}
}

func TestDetectsHubEditsButNotLocalOnlyChanges(t *testing.T) {
	old := hashOf(InstructionsFile, "old\n")
	edited := hashOf(InstructionsFile, "edited in Hub\n")
	local := hashOf(InstructionsFile, "new locally\n")
	baseline := deployManifest{Instructions: old}

	got := detectConflicts(baseline, deployManifest{Instructions: edited}, deployManifest{Instructions: local})
	if !reflect.DeepEqual(got, []contextSection{contextSectionInstructions}) {
		t.Errorf("conflicts = %v", got)
	}
	if got := detectConflicts(baseline, deployManifest{Instructions: old}, deployManifest{Instructions: local}); len(got) != 0 {
		t.Errorf("local-only change conflicts = %v", got)
	}
}

func TestSyncContextBootstrapsRepoWithoutManifest(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "instructions.md", "new\n")
	stub := hubSequenceStub(t,
		ok(`{"repo":{"repo_handle":"my-agent"}}`),
		ok(`{"commit_hash":"old","files":{"instructions.md":{"type":"file","content":"old\n"}}}`),
		ok(`{"commit":{"commit_hash":"new"}}`),
	)
	hub := testHubClient(t, stub.URL, stub.URL)

	plan, err := prepareContextSync(context.Background(), hub, contextTestProject(root, "agent.ts"), "my-agent", false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.conflictSections()) != 0 {
		t.Errorf("conflicts = %v", plan.conflictSections())
	}
	if _, err := applyContextSync(context.Background(), hub, plan, conflictOverwrite); err != nil {
		t.Fatal(err)
	}

	manifest := manifestContent(t, deployManifest{Instructions: hashOf(InstructionsFile, "new\n")})
	want := map[string]any{
		"files": map[string]any{
			deployManifestFile: hubFile(manifest),
			InstructionsFile:   hubFile("new\n"),
		},
		"parent_commit": "old",
	}
	if got := decodeTestJSON(t, stub.recorded()[2].Body); !reflect.DeepEqual(got, want) {
		t.Errorf("commit = %v, want %v", got, want)
	}
}

func TestContextCommitWaitsForPreflight(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "instructions.md", "new\n")
	project := contextTestProject(root, "agent.ts")
	refused := errors.New("channel requires a user key")

	for _, passes := range []bool{false, true} {
		stub := hubSequenceStub(t,
			ok(`{"repo":{"repo_handle":"my-agent"}}`),
			ok(`{"commit_hash":"old","files":{"instructions.md":{"type":"file","content":"old\n"}}}`),
			ok(`{"commit":{"commit_hash":"new"}}`),
		)
		hub := testHubClient(t, stub.URL, stub.URL)
		term, _ := quietTerminal()
		plan, resolution, err := planContextHubSync(context.Background(), term, hub, project, "my-agent", false, "")
		if err != nil {
			t.Fatal(err)
		}
		preflight := func() error {
			if passes {
				return nil
			}
			return refused
		}
		err = syncContextAfterPreflight(context.Background(), term, hub, project, "my-agent", plan, resolution, preflight)
		requests := stub.recorded()
		if !passes {
			if !errors.Is(err, refused) || len(requests) != 2 {
				t.Errorf("refused preflight: err = %v, requests = %d", err, len(requests))
			}
			for _, request := range requests {
				if request.Method != "GET" {
					t.Errorf("wrote before preflight passed: %s", hubRequestLine(request))
				}
			}
			continue
		}
		if err != nil || len(requests) != 3 {
			t.Fatalf("err = %v, requests = %d", err, len(requests))
		}
		if got := hubRequestLine(requests[2]); got != "POST /v1/platform/hub/repos/-/my-agent/directories/commits" {
			t.Errorf("commit request = %s", got)
		}
		body, _ := decodeTestJSON(t, requests[2].Body).(map[string]any)
		files, _ := body["files"].(map[string]any)
		if body["parent_commit"] != "old" || !reflect.DeepEqual(files[InstructionsFile], hubFile("new\n")) {
			t.Errorf("commit = %v", body)
		}
	}
}

func TestKeepingHubSkillsDoesNotUpdateOrDeleteThem(t *testing.T) {
	existing := map[string]any{
		"skills/hub/SKILL.md": hubFile("edited in Hub\n"),
		AgentMemoryFile:       hubFile("remember\n"),
	}
	baseline := deployManifest{Skills: hashOf("skills/hub/SKILL.md", "old\n")}
	local := enabledLocalContext()
	local.files["skills/local/SKILL.md"] = "local\n"

	files, err := buildCommitFiles(existing, local, false, true, &baseline, hashLocalContext(local))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"skills/hub/SKILL.md", "skills/local/SKILL.md", AgentMemoryFile} {
		if _, present := files[path]; present {
			t.Errorf("commit touches %s", path)
		}
	}
}

func TestPlannedSkillsFollowTheConflictResolution(t *testing.T) {
	plan := noOpSyncPlan(t, map[string]any{"skills/hub/SKILL.md": hubFile("Hub\n")}, deployManifest{})
	plan.conflicts = append(plan.conflicts, contextSectionSkills)
	if !plan.deployContext(conflictKeepHub).HasSkills {
		t.Error("keeping the Hub's skills reports no skills")
	}
	if got := plan.deployContext(conflictOverwrite); got.HasSkills || got.Repo != "my-agent" {
		t.Errorf("overwrite = %+v", got)
	}
}

func TestNoOpSync(t *testing.T) {
	manifest := manifestContent(t, deployManifest{})
	for _, tc := range []struct {
		name     string
		existing map[string]any
		current  string
		wantErr  bool
	}{
		{
			name:     "ignores memory-only changes",
			existing: map[string]any{deployManifestFile: hubFile(manifest), AgentMemoryFile: hubFile("old memory\n")},
			current:  `{"commit_hash":"new","files":{".mda/deploy-manifest.json":{"type":"file","content":"{\"instructions\":null,\"skills\":null}\n"},"memories/agent/AGENTS.md":{"type":"file","content":"new memory\n"}}}`,
		},
		{
			name:     "rejects deploy-owned changes",
			existing: map[string]any{deployManifestFile: hubFile(manifest)},
			current:  `{"commit_hash":"new","files":{".mda/deploy-manifest.json":{"type":"file","content":"{\"instructions\":null,\"skills\":null}\n"},"instructions.md":{"type":"file","content":"edited in Hub\n"}}}`,
			wantErr:  true,
		},
		{
			name:     "rejects manifest text changes",
			existing: map[string]any{deployManifestFile: hubFile(manifest)},
			current:  `{"commit_hash":"new","files":{".mda/deploy-manifest.json":{"type":"file","content":"{\"instructions\":null,\"skills\":null,\"note\":\"edited\"}\n"}}}`,
			wantErr:  true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan := noOpSyncPlan(t, tc.existing, deployManifest{})
			stub := hubSequenceStub(t, ok(tc.current))
			summary, err := applyContextSync(context.Background(), testHubClient(t, stub.URL, stub.URL), plan, conflictKeepHub)
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "changed during deploy") {
					t.Errorf("err = %v", err)
				}
				return
			}
			if err != nil || summary.changed {
				t.Errorf("summary = %+v, err = %v", summary, err)
			}
		})
	}
}

func TestSyncContextCreatesRepoWhenGetRepoReturns404(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "instructions.md", "Use local.\n")
	stub := hubSequenceStub(t,
		hubStubResponse{404, `{"detail":"missing"}`},
		ok(`{"repo":{"repo_handle":"my-agent"}}`),
		hubStubResponse{404, `{"detail":"missing"}`},
		ok(`{"commit":{"commit_hash":"new-commit"}}`),
	)
	hub := testHubClient(t, stub.URL, stub.URL+"/api-host")

	plan, err := prepareContextSync(context.Background(), hub, contextTestProject(root, "agent.ts"), "my-agent", true)
	if err != nil {
		t.Fatal(err)
	}
	summary, err := applyContextSync(context.Background(), hub, plan, conflictOverwrite)
	if err != nil || !summary.changed {
		t.Fatalf("summary = %+v, err = %v", summary, err)
	}

	requests := stub.recorded()
	for index, want := range []string{
		"GET /api/v1/repos/-/my-agent",
		"POST /api/v1/repos",
		"GET /api/v1/platform/hub/repos/-/my-agent/directories",
		"POST /api/v1/platform/hub/repos/-/my-agent/directories/commits",
	} {
		if got := hubRequestLine(requests[index]); got != want {
			t.Errorf("request %d = %s, want %s", index, got, want)
		}
	}
	if want := `{"repo_handle":"my-agent","repo_type":"agent","is_public":false,"description":"Managed Deep Agents deployed context","tags":["managed-deepagents","agent"]}`; requests[1].Body != want {
		t.Errorf("create repo = %s", requests[1].Body)
	}
	if strings.Contains(requests[3].Body, "parent_commit") {
		t.Errorf("first commit names a parent: %s", requests[3].Body)
	}
}

func TestSyncContextReportsDirectoryCommitConflicts(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "instructions.md", "new\n")
	stub := hubSequenceStub(t,
		ok(`{"repo":{"repo_handle":"my-agent"}}`),
		ok(`{"commit_hash":"old","files":{"instructions.md":{"type":"file","content":"old\n"},"memories/agent/AGENTS.md":{"type":"file","content":""}}}`),
		hubStubResponse{409, `{"detail":"stale parent"}`},
	)
	hub := testHubClient(t, stub.URL, stub.URL)

	plan, err := prepareContextSync(context.Background(), hub, contextTestProject(root, "agent.ts"), "my-agent", true)
	if err != nil {
		t.Fatal(err)
	}
	_, err = applyContextSync(context.Background(), hub, plan, conflictOverwrite)
	if want := "Context Hub repo 'my-agent' changed during deploy; rerun `mda deploy` to retry"; err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

func TestSyncContextHubReportsWhatItPreserved(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "instructions.md", "local\n")
	writeTestFile(t, root, "memories/agent/AGENTS.md", "local memory\n")
	manifest, err := json.Marshal(manifestContent(t, deployManifest{
		Instructions: hashOf(InstructionsFile, "old\n"),
		Skills:       hashOf("skills/hub/SKILL.md", "Hub\n"),
	}))
	if err != nil {
		t.Fatal(err)
	}
	directory := fmt.Sprintf(`{"commit_hash":"old","files":{".mda/deploy-manifest.json":{"type":"file","content":%s},"instructions.md":{"type":"file","content":"edited in Hub\n"},"skills/hub/SKILL.md":{"type":"file","content":"Hub\n"},"memories/agent/AGENTS.md":{"type":"file","content":"learned\n"}}}`, manifest)
	stub := hubSequenceStub(t,
		ok(`{"repo":{"repo_handle":"my-agent","tags":["managed-deepagents"]}}`),
		ok(directory),
		ok(`{"commit":{"commit_hash":"new"}}`),
	)
	term, stderr := quietTerminal()

	deployContext, err := syncContextHub(context.Background(), term, testHubClient(t, stub.URL, stub.URL), contextTestProject(root, "agent.ts"), "my-agent", false, ContextStrategyKeepHub)
	if err != nil {
		t.Fatal(err)
	}
	// Skills were not edited in the Hub since the last sync, so local (none)
	// wins there even though instructions are kept.
	if !reflect.DeepEqual(deployContext, DeployContext{Repo: "my-agent"}) {
		t.Errorf("deploy context = %+v", deployContext)
	}
	body, _ := decodeTestJSON(t, stub.recorded()[2].Body).(map[string]any)
	files, _ := body["files"].(map[string]any)
	if _, touched := files[InstructionsFile]; touched {
		t.Errorf("commit overwrote Hub-edited instructions: %v", files)
	}
	if deleted, present := files["skills/hub/SKILL.md"]; !present || deleted != nil {
		t.Errorf("stale skill = %v, %v", deleted, present)
	}
	for _, want := range []string{
		"Preserved Context Hub edits; local context was not applied to those sections.",
		"Local memories/ is not deploy-owned. Agent memory lives in Context Hub and will not be overwritten by deploy.",
		"This project declares no memory, so 1 existing Context Hub memory file(s) will not be mounted (they are preserved, not deleted). Add memory.ts with `defineMemory({ agent: memoryLayer() })` to mount them again.",
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr.String())
		}
	}
}

func TestResolveContextConflicts(t *testing.T) {
	both := []contextSection{contextSectionInstructions, contextSectionSkills}
	answering := func(answer string) *Terminal {
		return &Terminal{Stdin: strings.NewReader(answer), Stderr: &bytes.Buffer{}, StdinIsTerminal: true}
	}
	unattended, _ := quietTerminal()

	for _, tc := range []struct {
		name      string
		term      *Terminal
		conflicts []contextSection
		strategy  ContextStrategy
		want      conflictResolution
	}{
		{"no conflicts overwrite", unattended, nil, "", conflictOverwrite},
		{"no conflicts ignore the strategy", unattended, nil, ContextStrategyKeepHub, conflictOverwrite},
		{"overwrite strategy", unattended, both, ContextStrategyOverwrite, conflictOverwrite},
		{"keep-hub strategy", unattended, both, ContextStrategyKeepHub, conflictKeepHub},
		{"yes overwrites", answering("y\n"), both, "", conflictOverwrite},
		{"default keeps the Hub", answering("\n"), both, "", conflictKeepHub},
	} {
		if got, err := resolveContextConflicts(tc.term, tc.conflicts, tc.strategy); err != nil || got != tc.want {
			t.Errorf("%s: got %v, %v", tc.name, got, err)
		}
	}

	_, err := resolveContextConflicts(unattended, both, "")
	want := "Context Hub instructions.md and skills/ changed since the last MDA sync. Re-run with --context-strategy overwrite or --context-strategy keep-hub."
	if err == nil || err.Error() != want {
		t.Errorf("unattended err = %v", err)
	}

	asking := answering("n\n")
	if _, err := resolveContextConflicts(asking, []contextSection{contextSectionSkills}, ""); err != nil {
		t.Fatal(err)
	}
	prompt := asking.Stderr.(*bytes.Buffer).String()
	for _, want := range []string{"Context Hub skills/ changed since the last MDA sync.", "Overwrite Hub-edited skills/ with the local version?"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
}

func TestParseContextStrategy(t *testing.T) {
	for value, want := range map[string]ContextStrategy{"overwrite": ContextStrategyOverwrite, "keep-hub": ContextStrategyKeepHub} {
		if got, err := ParseContextStrategy(value); err != nil || got != want {
			t.Errorf("ParseContextStrategy(%q) = %q, %v", value, got, err)
		}
	}
	_, err := ParseContextStrategy("merge")
	if want := "invalid value 'merge' for '--context-strategy <CONTEXT_STRATEGY>' [possible values: overwrite, keep-hub]"; err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

// TestHashFilesIsFNV1a128 checks the two-word arithmetic against the same hash
// computed with arbitrary-precision integers.
func TestHashFilesIsFNV1a128(t *testing.T) {
	reference := func(files [][2]string) string {
		hash, _ := new(big.Int).SetString("144066263297769815596495629667062367629", 10)
		prime, _ := new(big.Int).SetString("309485009821345068724781371", 10)
		modulus := new(big.Int).Lsh(big.NewInt(1), 128)
		mix := func(b byte) {
			hash.Xor(hash, big.NewInt(int64(b)))
			hash.Mul(hash, prime).Mod(hash, modulus)
		}
		for _, file := range files {
			for _, part := range file {
				for shift := 56; shift >= 0; shift -= 8 {
					mix(byte(uint64(len(part)) >> shift))
				}
				for _, b := range []byte(part) {
					mix(b)
				}
			}
		}
		return fmt.Sprintf("fnv1a128:%032x", hash)
	}

	if got, want := hashFiles(map[string]string{}), "fnv1a128:6c62272e07bb014262b821756295c58d"; got != want {
		t.Errorf("empty hash = %s, want %s", got, want)
	}
	long := strings.Repeat("Skill body with ünïcode.\n", 500)
	got := hashFiles(map[string]string{"skills/b/SKILL.md": long, "instructions.md": "Be direct.\n", "skills/a/SKILL.md": ""})
	// Files hash in path order, whatever order they were collected in.
	want := reference([][2]string{{"instructions.md", "Be direct.\n"}, {"skills/a/SKILL.md", ""}, {"skills/b/SKILL.md", long}})
	if got != want {
		t.Errorf("hash = %s, want %s", got, want)
	}
}

func TestCollectLocalContextSkipsSymlinkedSkillFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, root, "agent.ts", "export const agent = {};\n")
	writeTestFile(t, root, "skills/research/SKILL.md", "Research.\n")
	writeTestFile(t, root, "outside.md", "outside\n")
	if err := os.Symlink(filepath.Join(root, "outside.md"), filepath.Join(root, "skills", "research", "link.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	local, err := collectLocalContext(contextTestProject(root, "agent.ts"), true)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"skills/research/SKILL.md": "Research.\n"}; !reflect.DeepEqual(local.files, want) {
		t.Errorf("files = %v", local.files)
	}
}
