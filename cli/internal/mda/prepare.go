package mda

// Port of crates/mda/src/deploy/prepare.rs: `mda prepare`, the headless,
// pre-build half of `mda deploy`, run inside a LangSmith build job against a
// cloned GitHub repository, and of put_managed_deep_agent_artifacts in
// crates/mda/src/langsmith/deployments.rs.
//
// Host-backend owns the deployment (it already exists, with a revision in
// BUILDING), so this command never creates, uploads, or waits. It does the
// steps that need the project source and the LangSmith platform before
// `langgraph build` can run:
//
//  1. Preflight (model key, ingress secret, sandbox entitlement) against the
//     deployment's secrets and the workspace's secrets.
//  2. Context Hub sync with the repository always winning.
//  3. Compile into `.mda/build`.
//  4. Bake the sandbox recipe snapshot.
//  5. Emit connector / channel requirements and verify their secrets.
//  6. Report build artifacts (snapshot reference, cron payloads, channel
//     manifest) to host-backend for the deploy and reconcile steps.
//
// Every decision `mda deploy` asks a human about is either fixed by policy
// (repository wins) or a hard failure.
//
// Compile and requirement emit run project code, so the build runner runs
// them as `--phase compile` in its credential-free BuildKit sandbox, then
// runs every other step as `--phase provision` with the platform key. The
// provision phase reads the compile output as data and runs no project code.
//
// Credentials are the build runner's own, never the langsmith profile's:
// LANGSMITH_API_KEY from the process environment authenticates every request,
// and the report of the build artifacts also carries the revision's build
// credential (MDA_BUILD_ARTIFACTS_TOKEN) in X-MDA-Build-Token. The compile
// phase makes no request.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// githubSourcedRepoTag is the Context Hub repo tag marking a deployment whose
// context is owned by a Git repository rather than edited in the Hub.
const githubSourcedRepoTag = "managed-deepagents:github"

// compiledBuildFile is written by the compile phase into the output directory
// and read back by the provision phase.
const compiledBuildFile = ".mda-prepare.json"

// BuildArtifactsTokenEnv holds the revision build credential the build runner
// hands `mda prepare`. Project code, package installers and compiler
// subprocesses must not inherit it, so the command takes it out of the process
// environment before anything else runs.
const BuildArtifactsTokenEnv = buildArtifactsTokenEnv

// buildTokenHeader carries the revision build credential on the artifact
// report.
const buildTokenHeader = "X-MDA-Build-Token"

// PreparePhase is which part of `mda prepare` to run.
type PreparePhase int

const (
	// PrepareAll compiles and provisions in one process.
	PrepareAll PreparePhase = iota
	// PrepareCompile compiles and emits requirements only. It needs no
	// credentials and makes no LangSmith calls; the deployment name is the
	// Context Hub repo to mount.
	PrepareCompile
	// PrepareProvision runs every step except compile, using an existing
	// compile output.
	PrepareProvision
)

// PreparePhaseNames are the values --phase accepts.
var PreparePhaseNames = []string{"all", "compile", "provision"}

// ParsePreparePhase reads a --phase value.
func ParsePreparePhase(value string) (PreparePhase, error) {
	switch value {
	case "all":
		return PrepareAll, nil
	case "compile":
		return PrepareCompile, nil
	case "provision":
		return PrepareProvision, nil
	}
	return 0, fmt.Errorf("invalid value '%s' for '--phase <PHASE>'\n  [possible values: %s]", value, strings.Join(PreparePhaseNames, ", "))
}

// PrepareOptions are the options of `mda prepare`.
type PrepareOptions struct {
	Phase PreparePhase
	// DeploymentName is the deployment the compile phase compiles for; only
	// PrepareCompile reads it.
	DeploymentName string
	// BuildArtifactsToken is the value of BuildArtifactsTokenEnv, captured at
	// startup and removed from the inherited environment.
	BuildArtifactsToken string
	// Path is the Managed Deep Agent project inside the checkout.
	Path string
	// Out is the output directory for the compiled app; "" means
	// `<path>/.mda/build`.
	Out string
	// DeploymentID is the deployment the build belongs to.
	DeploymentID string
	// RevisionID is the revision the build belongs to; artifacts are stored
	// against it.
	RevisionID string
	// EnvJSON is a JSON object file holding the deployment's secrets (the
	// repository has no `.env`), "" when not given. JSON, not dotenv: values
	// pass through byte-for-byte with no quoting or `$VAR` interpolation rules
	// to get wrong.
	EnvJSON string
	// HostURL overrides the host backend URL.
	HostURL string
	// IsPreview marks a preview deployment, which prepares but never
	// reconciles schedules or channels.
	IsPreview bool
	// SnapshotOwner is the deployment name to bake sandbox snapshots under (a
	// preview reuses its parent's content-addressed snapshots this way), ""
	// for the deployment's own name.
	SnapshotOwner string

	// Terminal receives the report.
	Terminal *Terminal
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
}

// prepared is what a successful prepare leaves behind, for the closing
// summary.
type prepared struct {
	deployment    string
	outDir        string
	compiledFiles uint64
}

// compiledBuild is the compile phase's record of what it compiled. Project
// code produced the output directory it sits in, so provision treats it as
// untrusted data.
type compiledBuild struct {
	deploymentName string
	hasSkills      bool
	compiledFiles  uint64
	scheduleCrons  ScheduleCrons
}

var compiledBuildFields = []string{"deployment_name", "has_skills", "compiled_files", "schedule_crons"}

func (b *compiledBuild) write(outDir string) error {
	crons := NewOrderedObject()
	for _, name := range b.scheduleCrons.Names() {
		crons.Set(name, b.scheduleCrons[name])
	}
	encoded, err := marshalJSON(orderedObjectOf(
		"deployment_name", b.deploymentName,
		"has_skills", b.hasSkills,
		"compiled_files", b.compiledFiles,
		"schedule_crons", crons,
	))
	if err != nil {
		return err
	}
	path := filepath.Join(outDir, compiledBuildFile)
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %v", path, pathErrorCause(err))
	}
	return nil
}

func readCompiledBuild(outDir string) (*compiledBuild, error) {
	path := filepath.Join(outDir, compiledBuildFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s; run `mda prepare --phase compile` first: %v", path, pathErrorCause(err))
	}
	build, err := decodeCompiledBuild(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s is not a valid compile record: %w", path, err)
	}
	return build, nil
}

// decodeCompiledBuild reads the record strictly: every field present, with its
// type, and no others.
func decodeCompiledBuild(raw string) (*compiledBuild, error) {
	value, err := parseSerdeJSON(raw)
	if err != nil {
		return nil, err
	}
	object, ok := value.(*OrderedObject)
	if !ok {
		return nil, errors.New("invalid type: expected struct CompiledBuild")
	}
	build := &compiledBuild{}
	seen := map[string]bool{}
	for _, key := range object.Keys() {
		field, _ := object.Get(key)
		seen[key] = true
		switch key {
		case "deployment_name":
			text, ok := field.(string)
			if !ok {
				return nil, errors.New("invalid type for `deployment_name`: expected a string")
			}
			build.deploymentName = text
		case "has_skills":
			flag, ok := field.(bool)
			if !ok {
				return nil, errors.New("invalid type for `has_skills`: expected a boolean")
			}
			build.hasSkills = flag
		case "compiled_files":
			count, ok := prepareCount(field)
			if !ok {
				return nil, errors.New("invalid type for `compiled_files`: expected usize")
			}
			build.compiledFiles = count
		case "schedule_crons":
			crons, ok := field.(*OrderedObject)
			if !ok {
				return nil, errors.New("invalid type for `schedule_crons`: expected a map")
			}
			build.scheduleCrons = ScheduleCrons{}
			for _, name := range crons.Keys() {
				cron, _ := crons.Get(name)
				// A cron that is not an object stays nil: the artifact report
				// refuses it by name.
				entry, _ := cron.(*OrderedObject)
				build.scheduleCrons[name] = entry
			}
		default:
			return nil, fmt.Errorf("unknown field `%s`, expected one of `%s`", key, strings.Join(compiledBuildFields, "`, `"))
		}
	}
	for _, name := range compiledBuildFields {
		if !seen[name] {
			return nil, fmt.Errorf("missing field `%s`", name)
		}
	}
	return build, nil
}

// prepareCount reads a non-negative JSON integer.
func prepareCount(value any) (uint64, bool) {
	number, ok := value.(json.Number)
	if !ok {
		return 0, false
	}
	parsed, err := strconv.ParseUint(number.String(), 10, 64)
	return parsed, err == nil
}

// ensureCompiledFor refuses a build compiled for another deployment or skill
// layout. The compiled entry mounts the Context Hub repo it was compiled for,
// so provisioning a different one would ship a runtime that reads the wrong
// context.
func (b *compiledBuild) ensureCompiledFor(deploymentName string, hasSkills bool) error {
	if b.deploymentName != deploymentName {
		return fmt.Errorf("the build was compiled for deployment '%s', not '%s'", b.deploymentName, deploymentName)
	}
	if b.hasSkills != hasSkills {
		return errors.New("the compiled skills no longer match the synced Context Hub repo; rebuild")
	}
	return nil
}

// RunPrepare runs `mda prepare` end to end.
//
// Failures before the project is loaded are returned plainly. After that the
// command closes its own output with the failure and returns a reported error,
// so langsmith sets the exit code without printing it twice.
func RunPrepare(ctx context.Context, opts PrepareOptions) error {
	if opts.Phase == PrepareCompile {
		return runPrepareOnProject(opts, func(project *Project, installation *Installation) (prepared, error) {
			return runPrepareCompile(ctx, opts, project, installation)
		})
	}
	// Fail before compilation or Context Hub writes if the runner is
	// incompatible.
	buildToken, err := buildArtifactsToken(opts.BuildArtifactsToken)
	if err != nil {
		return err
	}
	return runPrepareOnProject(opts, func(project *Project, installation *Installation) (prepared, error) {
		return runPrepareProvision(ctx, opts, project, installation, buildToken)
	})
}

// runPrepareOnProject loads the project, runs phase on it, and shows the
// outcome.
func runPrepareOnProject(opts PrepareOptions, phase func(*Project, *Installation) (prepared, error)) error {
	if err := EnsureProjectDir(opts.Path); err != nil {
		return err
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return err
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return err
	}

	out := opts.Terminal.Stderr
	done, err := phase(project, installation)
	if err != nil {
		if showErr := ShowSequence(out, prepareFailedItems(project, err)); showErr != nil {
			return showErr
		}
		return reportedError{err}
	}
	return ShowSequence(out, preparedItems(project, done))
}

// buildArtifactsToken validates the revision build credential without putting
// it in a diagnostic.
func buildArtifactsToken(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.TrimSpace(raw) == "" {
		return "", exitcode.WithCode(fmt.Errorf(
			"%s is required; the build runner must provide the revision build credential", buildArtifactsTokenEnv), exitcode.Auth)
	}
	if !validHeaderValue(raw) {
		return "", exitcode.WithCode(fmt.Errorf("%s is not a valid HTTP header value", buildArtifactsTokenEnv), exitcode.Auth)
	}
	return raw, nil
}

// validHeaderValue reports whether text can be sent as a header value: visible
// ASCII, spaces, tabs and bytes above 0x7F, with no other control character.
func validHeaderValue(text string) bool {
	for i := 0; i < len(text); i++ {
		if b := text[i]; b != '\t' && (b < 0x20 || b == 0x7f) {
			return false
		}
	}
	return true
}

func preparedItems(project *Project, done prepared) []SequenceItem {
	return []SequenceItem{Section(
		fmt.Sprintf("Prepared '%s' for build", done.deployment),
		"Project: "+project.Root,
		fmt.Sprintf("Compiled %d file(s) into %s", done.compiledFiles, done.outDir),
	)}
}

func prepareFailedItems(project *Project, err error) []SequenceItem {
	return []SequenceItem{Section("Prepare failed", "Project: "+project.Root, err.Error())}
}

func prepareOutputDir(opts PrepareOptions, project *Project) string {
	if opts.Out != "" {
		return opts.Out
	}
	return filepath.Join(project.Root, ".mda", "build")
}

func runPrepareCompile(ctx context.Context, opts PrepareOptions, project *Project, installation *Installation) (prepared, error) {
	outDir := prepareOutputDir(opts, project)
	hasSkills, err := localContextHasSkills(project)
	if err != nil {
		return prepared{}, err
	}
	buildSecrets, err := prepareBuildSecrets(opts)
	if err != nil {
		return prepared{}, err
	}
	deployContext := DeployContext{Repo: opts.DeploymentName, HasSkills: hasSkills, BuildSecrets: buildSecrets}
	compiled, err := prepareCompileBuild(ctx, opts, project, outDir, deployContext, installation)
	if err != nil {
		return prepared{}, err
	}
	return prepared{deployment: compiled.deploymentName, outDir: outDir, compiledFiles: compiled.compiledFiles}, nil
}

// prepareBuildSecrets are the names of the deployment secrets in
// `--env-json` with a value: the builder passes each to the image build as a
// BuildKit secret of that id.
func prepareBuildSecrets(opts PrepareOptions) ([]string, error) {
	if opts.EnvJSON == "" {
		return nil, nil
	}
	envVars, err := readEnvJSON(opts.EnvJSON)
	if err != nil {
		return nil, err
	}
	return buildSecretNames(envVars), nil
}

// buildSecretNames are the names of envVars with a value, sorted.
func buildSecretNames(envVars map[string]string) []string {
	names := []string{}
	for name, value := range envVars {
		if value != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// prepareCompileBuild compiles, emits requirement manifests, and records the
// build in outDir.
func prepareCompileBuild(ctx context.Context, opts PrepareOptions, project *Project, outDir string, deployContext DeployContext, installation *Installation) (*compiledBuild, error) {
	out := opts.Terminal.Stderr
	summary, err := compileForDeployStep(ctx, out, project, outDir, deployContext, installation)
	if err != nil {
		return nil, err
	}
	if _, err := emitRequirementsStep(ctx, out, project, outDir, summary); err != nil {
		return nil, err
	}
	compiled := &compiledBuild{
		deploymentName: deployContext.Repo,
		hasSkills:      deployContext.HasSkills,
		compiledFiles:  uint64(len(summary.Copied)),
		scheduleCrons:  summary.ScheduleCrons,
	}
	if err := compiled.write(outDir); err != nil {
		return nil, err
	}
	return compiled, nil
}

// loadEmittedRequirements reads back the manifests emitRequirementsStep wrote
// to outDir.
func loadEmittedRequirements(outDir string) (emittedRequirements, error) {
	connectors, err := LoadConnectorRequirements(outDir)
	if err != nil {
		return emittedRequirements{}, err
	}
	mcpConnections, err := LoadMcpConnectionEntries(outDir)
	if err != nil {
		return emittedRequirements{}, err
	}
	channels, err := LoadChannelRequirements(outDir)
	if err != nil {
		return emittedRequirements{}, err
	}
	return emittedRequirements{Connectors: connectors, McpConnections: mcpConnections, Channels: channels}, nil
}

func runPrepareProvision(ctx context.Context, opts PrepareOptions, project *Project, installation *Installation, buildToken string) (prepared, error) {
	term := opts.Terminal
	out := term.Stderr

	// -- 1. Credentials + deployment secrets --------------------------------
	// A checkout has no `.env`; host-backend hands the deployment's secrets to
	// the build job and the runner writes them to `--env-json`. Reserved keys
	// are dropped on read, so `LANGSMITH_ENDPOINT` / `LANGSMITH_API_KEY` come
	// only from `--host-url` and the runner's own process environment.
	envVars := map[string]string{}
	if opts.EnvJSON != "" {
		var err error
		if envVars, err = readEnvJSON(opts.EnvJSON); err != nil {
			return prepared{}, err
		}
	}
	resolved, err := resolvePrepareContext(Env{File: envVars, Process: opts.Process, Warn: out}, opts.HostURL)
	if err != nil {
		return prepared{}, err
	}
	if resolved.WorkspaceID == "" {
		return prepared{}, fmt.Errorf("%s is required so platform calls are scoped to the Agent Server's workspace", WorkspaceIDEnv)
	}

	client, err := resolved.Client()
	if err != nil {
		return prepared{}, err
	}
	dashboardURL, err := client.DashboardURL(ctx)
	if err != nil {
		dashboardURL = ""
	}

	deployment, err := client.GetDeployment(ctx, opts.DeploymentID)
	if err != nil {
		return prepared{}, fmt.Errorf("failed to load the Agent Server this build belongs to: %w", err)
	}
	if !deploymentIsManagedDeepAgent(deployment) {
		return prepared{}, fmt.Errorf("Agent Server %s does not host a Managed Deep Agent", opts.DeploymentID)
	}
	name, err := requireStr(deployment, "name", "deployment")
	if err != nil {
		return prepared{}, err
	}

	agent, err := ReadAgentStaticConfig(project)
	if err != nil {
		return prepared{}, err
	}
	assistantID := agent.AssistantID
	// The deployment's secrets stand in for `.env` in every preflight; the
	// host-backend-owned MDA_* values are already excluded by the reserved
	// list.
	secrets := secretsFromEnv(envVars)
	// A checkout has no `.env`; preflight errors still name the conventional
	// one.
	envPath := filepath.Join(project.Root, ".env")

	// -- 2. Preflight -------------------------------------------------------
	workspaceKeys := &workspaceSecretKeys{}
	if err := ensureModelAPIKey(ctx, term, agent.Model, envPath, envVars, secrets, client, dashboardURL, workspaceKeys); err != nil {
		return prepared{}, err
	}
	if err := ensureIngressSecret(ctx, term, project, envPath, envVars, secrets, client, dashboardURL, workspaceKeys); err != nil {
		return prepared{}, err
	}
	usesSandbox, err := DeployUsesSandbox(project)
	if err != nil {
		return prepared{}, err
	}
	if usesSandbox {
		if err := client.EnsureSandboxAccess(ctx); err != nil {
			return prepared{}, fmt.Errorf("project declares a managed sandbox, but sandbox access is unavailable for this organization: %w", err)
		}
	}
	memory, err := ResolveMemory(project)
	if err != nil {
		return prepared{}, err
	}

	// -- 3. Context Hub sync: the repository wins ---------------------------
	// The Hub UI reads this tag to make GitHub-owned instructions and skills
	// read-only there (ADR 0001): the repository wins on every build.
	contextClient, err := resolved.ContextHubClient()
	if err != nil {
		return prepared{}, err
	}
	contextClient = contextClient.WithExtraRepoTags([]string{githubSourcedRepoTag})
	if err := ensureHubRepoIsOurs(ctx, contextClient, name); err != nil {
		return prepared{}, err
	}
	deployContext, err := syncContextHub(ctx, term, contextClient, project, name, memory.AgentEnabled(), ContextStrategyOverwrite)
	if err != nil {
		return prepared{}, err
	}
	linkContextRepoToAgent(ctx, out, client, contextClient, opts.DeploymentID, name)

	// -- 4. Compile, or check the compile phase's output -------------------
	outDir := prepareOutputDir(opts, project)
	var compiled *compiledBuild
	if opts.Phase == PrepareAll {
		deployContext.BuildSecrets = buildSecretNames(envVars)
		compiled, err = prepareCompileBuild(ctx, opts, project, outDir, deployContext, installation)
		if err != nil {
			return prepared{}, err
		}
	} else {
		compiled, err = readCompiledBuild(outDir)
		if err != nil {
			return prepared{}, err
		}
		if err := compiled.ensureCompiledFor(deployContext.Repo, deployContext.HasSkills); err != nil {
			return prepared{}, err
		}
	}

	// -- 5. Bake ------------------------------------------------------------
	snapshotOwner := opts.SnapshotOwner
	if snapshotOwner == "" {
		snapshotOwner = name
	}
	bakeOnlySecrets := []string{}
	var sandboxRecipeSnapshot *string
	recipeSpec, err := recipeSpecFromProject(project, outDir)
	if err != nil {
		return prepared{}, err
	}
	if recipeSpec != nil {
		outcome, registryPasswordEnv, err := bakeSandboxRecipeStep(ctx, out, client, snapshotOwner, envVars, recipeSpec)
		if err != nil {
			return prepared{}, err
		}
		if registryPasswordEnv != "" {
			bakeOnlySecrets = append(bakeOnlySecrets, registryPasswordEnv)
		}
		sandboxRecipeSnapshot = &outcome.RecipeReference
	}

	// -- 6. Connector / channel requirements --------------------------------
	requirements, err := loadEmittedRequirements(outDir)
	if err != nil {
		return prepared{}, err
	}
	if err := ensureWorkspaceConnections(ctx, term, client, resolved.WorkspaceID, requirements.Connectors, requirements.Channels, requirements.McpConnections); err != nil {
		return prepared{}, err
	}
	warnUnprovidedReservedConnections(term, requirements.Connectors, requirements.Channels)
	// Validation only: setup needs the live deployment.
	channels, err := prepareChannelSetup(requirements.Channels, project.Root, project.Files, project.Language, assistantID)
	if err != nil {
		return prepared{}, err
	}
	if err := ensureConnectorRequirementsSecrets(ctx, term, envPath, envVars, secrets, client, dashboardURL, requirements.Connectors, workspaceKeys); err != nil {
		return prepared{}, err
	}
	if err := ensureChannelRequirementsSecrets(ctx, term, envPath, envVars, secrets, client, dashboardURL, requirements.Channels, workspaceKeys); err != nil {
		return prepared{}, err
	}

	// -- 7. Report build artifacts -----------------------------------------
	artifacts, err := buildArtifacts(assistantID, sandboxRecipeSnapshot, bakeOnlySecrets, compiled.scheduleCrons, channels.trigger, !opts.IsPreview)
	if err != nil {
		return prepared{}, err
	}
	if _, err := client.PutManagedDeepAgentArtifacts(ctx, opts.DeploymentID, opts.RevisionID, artifacts, buildToken); err != nil {
		return prepared{}, fmt.Errorf("failed to report build artifacts to LangSmith: %w", err)
	}

	return prepared{deployment: name, outDir: outDir, compiledFiles: compiled.compiledFiles}, nil
}

// resolvePrepareContext resolves endpoints, then the API key, then the
// workspace, from the build runner's environment alone. The langsmith profile
// and global flags are deliberately not consulted: the command runs
// unattended, as the runner, and a profile on the machine is not its identity.
func resolvePrepareContext(env Env, hostOverride string) (*Context, error) {
	endpoints := ResolveEndpoints(env, CLIAuth{}, hostOverride)
	key, ok, err := env.ResolvePreferred(APIKeyEnv, projectauth.RemovedAPIKeyEnvs, "", " instead (same value, renamed)")
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, exitcode.WithCode(fmt.Errorf("%s is required; `mda prepare` never prompts", APIKeyEnv), exitcode.Auth)
	}
	workspaceID, err := projectauth.ResolveWorkspaceID(env, CLIAuth{}, "", false, "", "")
	if err != nil {
		return nil, err
	}
	return &Context{
		Endpoints:   endpoints,
		Credentials: Credentials{Options: client.Options{APIKey: key}, Source: CredentialSource{Kind: SourceProcessEnv}},
		WorkspaceID: workspaceID,
	}, nil
}

// readEnvJSON reads deployment secrets as a flat string map. Non-string JSON
// values are rejected rather than coerced: a secret is text or it is a
// mistake.
func readEnvJSON(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %v", path, pathErrorCause(err))
	}
	value, err := parseSerdeJSON(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s is not valid JSON: %w", path, err)
	}
	entries, ok := value.(*OrderedObject)
	if !ok {
		return nil, fmt.Errorf("%s must hold a JSON object of env var names to values", path)
	}
	envVars := map[string]string{}
	for _, key := range entries.Keys() {
		// Deployment owners set these secrets; never let them steer where the
		// runner's platform credential is sent.
		if isReservedEnvVar(key) {
			continue
		}
		entry, _ := entries.Get(key)
		text, ok := entry.(string)
		if !ok {
			return nil, fmt.Errorf("env var %s must be a string", key)
		}
		envVars[key] = text
	}
	return envVars, nil
}

// ensureHubRepoIsOurs refuses a same-name Context Hub repo that `mda` did not
// create: it is someone else's data. Overwriting it is the one thing the
// repository-wins policy must not do, so fail instead of adopting it.
func ensureHubRepoIsOurs(ctx context.Context, contextClient *ContextHubClient, name string) error {
	ownership, err := contextClient.RepoOwnership(ctx, name)
	if err != nil {
		return err
	}
	if ownership == RepoForeign {
		return fmt.Errorf("Context Hub repo '%s' already exists and was not created by Managed Deep Agents. "+
			"Rename the Agent Server or remove that repo, then rebuild.", name)
	}
	return nil
}

// buildArtifacts is everything host-backend needs from the build after
// `mda prepare` exits.
//
// Cron payloads are emitted in the exact shape the Agent Server accepts so the
// reconcile step is HTTP only.
func buildArtifacts(assistantID string, sandboxRecipeSnapshot *string, bakeOnlySecrets []string, scheduleCrons ScheduleCrons, triggerChannel *preparedTriggerChannel, reconcile bool) (*OrderedObject, error) {
	schedules := []any{}
	for _, name := range scheduleCrons.Names() {
		threadID, onThread, payload, err := scheduleCronRequest(name, scheduleCrons[name])
		if err != nil {
			return nil, err
		}
		var thread any
		if onThread {
			thread = threadID
		}
		schedules = append(schedules, orderedObjectOf("name", name, "thread_id", thread, "payload", payload))
	}
	var snapshot any
	if sandboxRecipeSnapshot != nil {
		snapshot = *sandboxRecipeSnapshot
	}
	secrets := make([]any, 0, len(bakeOnlySecrets))
	for _, secret := range bakeOnlySecrets {
		secrets = append(secrets, secret)
	}
	var trigger any
	if triggerChannel != nil {
		artifact, err := triggerChannelArtifact(triggerChannel)
		if err != nil {
			return nil, err
		}
		trigger = artifact
	}
	return orderedObjectOf(
		"version", 1,
		"assistant_id", assistantID,
		"sandbox_recipe_snapshot", snapshot,
		"bake_only_secrets", secrets,
		"schedules", schedules,
		"trigger_channel", trigger,
		"reconcile", reconcile,
	), nil
}

// pathMdaBuildArtifacts is the host backend route a revision's build artifacts
// are stored at.
func pathMdaBuildArtifacts(deploymentID, revisionID string) string {
	return "/v2/managed-deep-agents/" + deploymentID + "/revisions/" + revisionID + "/build-artifacts"
}

// PutManagedDeepAgentArtifacts stores the build artifacts `mda prepare`
// produced for a revision.
//
// Host-backend accepts this only while the revision is building; the deploy
// step reads the snapshot reference and the reconcile step reads the cron and
// channel payloads.
//
// buildToken is sent on this request alone, beside the client's own
// credentials, and a redirect is returned as it is: following one would resend
// the credential to wherever the answer points.
func (c *Client) PutManagedDeepAgentArtifacts(ctx context.Context, deploymentID, revisionID string, artifacts any, buildToken string) (any, error) {
	encoded, err := marshalJSON(artifacts)
	if err != nil {
		return nil, err
	}
	path := pathMdaBuildArtifacts(deploymentID, revisionID)
	ctx = client.WithoutRedirects(ctx)
	status, body, err := c.SendBody(ctx, c.hostBackendURL, http.MethodPut, path, nil, bytes.NewReader(encoded), requestTimeout, http.Header{buildTokenHeader: {buildToken}})
	if err != nil {
		// sendBody names the request; the cause is what went wrong with it.
		if cause := errors.Unwrap(err); cause != nil {
			err = cause
		}
		return nil, fmt.Errorf("build artifact report request failed: %s", redactBuildToken(err.Error(), buildToken))
	}
	if status < 200 || status > 299 {
		return nil, hostbackend.NewAPIError(status, body)
	}
	return hostbackend.DecodeJSONBody(body, path)
}

// redactBuildToken keeps the build credential out of a transport error, which
// is not written by this package.
func redactBuildToken(text, buildToken string) string {
	if buildToken == "" {
		return text
	}
	return strings.ReplaceAll(text, buildToken, "[REDACTED]")
}
