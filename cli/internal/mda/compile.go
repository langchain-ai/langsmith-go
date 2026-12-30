package mda

// Port of the Rust CLI's compile/mod.rs: compile a loaded project into a
// deployable managed LangGraph app.
//
// The output directory is a self-contained build artifact. Every user file is
// carried over verbatim — the agent file is never rewritten (aside from
// TypeScript text-module inlining). Instead, the CLI generates a small managed
// entry module that consumes the user's `defineDeepAgent(...)` definition and
// plugs it into an `agent(...)` graph factory, with the platform-owned
// backend, store, and checkpointer injected by the managed runtime.
// `langgraph.json` points at that generated entry.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/langchain-ai/langsmith-go/cli/internal/langgraphdev"
	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

const (
	// nodeVersion is the LangGraph Node.js runtime version targeted by
	// compiled TypeScript apps. LangGraph's `langgraph.json` schema only
	// accepts "20" or "22".
	nodeVersion = "22"
	// defaultPythonVersion is the runtime built when a project declares no
	// `requires-python`. TypeScript builds pass it along unread.
	defaultPythonVersion = "3.14"

	// LanggraphAPIVersionEnv opts into a non-default langgraph-api image stem.
	// Value is a version stem only (e.g. `0.12.0rc9`); compile appends
	// `-node{N}` when writing `_INTERNAL_docker_tag`.
	LanggraphAPIVersionEnv = "MDA_LANGGRAPH_API_VERSION"
	// LanggraphAPIVersion is the default langgraph-api version stem forced
	// into compiled `langgraph.json` image pins.
	LanggraphAPIVersion = langgraphdev.APIVersion
	// LanggraphRuntimeInmemVersion is the in-memory runtime `mda dev` pairs
	// with LanggraphAPIVersion.
	LanggraphRuntimeInmemVersion = langgraphdev.RuntimeInmemVersion

	// entryStem is the basename (without extension) of the generated managed
	// entry module.
	entryStem     = "_mda_entry"
	evalEntryStem = "_mda_eval_entry"
	// connectorsStem and channelsStem name the generated aggregator modules.
	connectorsStem = "_mda_connectors"
	channelsStem   = "_mda_channels"
	// identityExport is the named export the root `identity.{ts,py}`
	// declaration exposes.
	identityExport = "identity"
	// memoryExport is the export name of the root memory declaration.
	memoryExport  = "memory"
	browserExport = "browser"
	// browserHandoffGraph is the graph key of the browser handoff watcher.
	browserHandoffGraph = "mda-browser-handoff"
	// browserHandoffExport is the generated entry's export of that graph.
	browserHandoffExport = "browser_handoff_watcher"
	// authStem and managedHTTPStem name the generated auth and HTTP modules.
	authStem        = "_mda_auth"
	managedHTTPStem = "_mda_http"
	// generatedPrefix is shared by every module the compiler generates.
	generatedPrefix = "_mda_"
	// buildMarker stamps a directory as build output this CLI owns and may
	// delete.
	buildMarker         = ".mda-build"
	buildMarkerContents = "# Written by `mda`. This directory is generated build output: everything in it\n" +
		"# is deleted and rewritten on the next build. Do not keep sources here.\n"
	// pythonEmitSiteDir is the connector/channel emit tree of Python builds.
	pythonEmitSiteDir = ".mda-emit-site"
	// runtimeDir is the subdirectory of the build that holds the vendored
	// runtime.
	runtimeDir = "__runtime__"
	// runtimePackage is the package name of the managed runtime dependency.
	runtimePackage = userRuntimePackage

	// unixFileModes says files carry Unix permission bits.
	unixFileModes = runtime.GOOS != "windows"
)

// refreshPreserve are top-level entries never deleted by a CompileRefresh
// prune, so `mda dev` can rebuild without reinstalling managed deps or
// dropping LangGraph/runtime state.
var refreshPreserve = []string{
	"node_modules", ".mda-deps-stamp", ".mda-lock-input", ".env", ".env.local", ".langgraph_api", ".venv",
	pythonEmitSiteDir,
}

// fullPreserve are the top-level dependency caches a CompileFull clear keeps,
// so a deploy does not reinstall the connector/channel emit tree from scratch.
// Never `.env` files: a full build must not carry staged secrets forward.
var fullPreserve = []string{"node_modules", pythonEmitSiteDir}

// CompileMode is how aggressively to clear the output directory before
// writing a build.
type CompileMode int

const (
	// CompileFull wipes the managed build directory, then rewrites everything.
	CompileFull CompileMode = iota
	// CompileRefresh overwrites sources/generated artifacts in place (no
	// pre-clear), then prunes stale paths. Preserves install/env/runtime state
	// and avoids briefly deleting modules a live LangGraph worker still has
	// open.
	CompileRefresh
)

// Runtime is the bundled managed-deepagents runtime a build vendors.
type Runtime struct {
	// Source is the runtime package's `dist` directory.
	Source string
	// Version is the runtime's package version.
	Version string
}

// resolveLanggraphAPIVersion resolves the langgraph-api version stem for
// `_INTERNAL_docker_tag`: a non-empty override, else the default.
func resolveLanggraphAPIVersion(override string) (string, error) {
	stem := strings.TrimSpace(override)
	if stem == "" {
		return LanggraphAPIVersion, nil
	}
	if strings.ContainsFunc(stem, unicode.IsSpace) {
		return "", fmt.Errorf("%s must not contain whitespace (got %s)", LanggraphAPIVersionEnv, rustDebugString(stem))
	}
	if strings.Contains(stem, "/") || strings.Contains(stem, "-node") || strings.Contains(stem, "-py") {
		return "", fmt.Errorf(
			"%s must be a version stem only (e.g. 0.12.0rc9), not a full docker tag (got %s)",
			LanggraphAPIVersionEnv, rustDebugString(stem),
		)
	}
	return stem, nil
}

// ResolvedLanggraphAPIVersion is the langgraph-api version stem for this
// build, honouring LanggraphAPIVersionEnv.
func ResolvedLanggraphAPIVersion() (string, error) {
	return resolveLanggraphAPIVersion(os.Getenv(LanggraphAPIVersionEnv))
}

// HasCurrentBuildMarker reports whether outDir carries this CLI's build stamp.
func HasCurrentBuildMarker(outDir string) (bool, error) {
	marker := filepath.Join(outDir, buildMarker)
	contents, err := os.ReadFile(marker)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("failed to read build marker %s: %w", marker, err)
	}
	return string(contents) == buildMarkerContents, nil
}

// EvalGraphExport is the graph export of an eval build's entry.
func EvalGraphExport(language Language) string {
	return "./" + evalEntryStem + "." + language.Extension() + ":agent"
}

// CompileSummary is the summary of a successful compilation.
type CompileSummary struct {
	OutDir string
	// Copied are the user files carried into the build verbatim, relative to
	// the root.
	Copied []string
	// AssistantID is the LangGraph `graphs` key / assistant id from the
	// authored name.
	AssistantID string
	// Connectors are the connector modules (the `tools/mcp.{ts,py}`
	// declaration), relative to the root.
	Connectors []string
	// Channels are the channel modules discovered under `channels/`, relative
	// to the root.
	Channels []string
	// ChannelProviders are the first-party ingress channel providers
	// (`slack`, `github`) those modules declare, sorted.
	ChannelProviders []string
	// Identity is the root `identity.{ts,py}` declaration, nil when absent.
	Identity *IdentitySummary
	// Memory is what durable memory this project declares. Reports scope and
	// file only — never memory contents.
	Memory MemoryDecision
	// Sandbox reports whether the project uses a managed sandbox: a
	// declaration, or a factory `setup.sh` recipe.
	Sandbox bool
	// ThreadBoxSetup reports whether the image build runs `sandbox/setup.sh`,
	// for a thread program's box.
	ThreadBoxSetup bool
	// HasSkills reports whether deploy-owned skills were synced into the
	// Context Hub mock / repo.
	HasSkills bool
	// ScheduleCrons are the managed schedules discovered under `schedules/`,
	// keyed by file-derived name.
	ScheduleCrons ScheduleCrons
	// Warnings are non-fatal advisories about the project's shape, for the
	// caller to render in its own idiom. Compile never prints them itself.
	Warnings []string
}

func buildResultItems(outDir, projectPath string, warnings []string) []SequenceItem {
	command := func(verb string) string {
		if projectPath == "." {
			return "mda " + verb
		}
		return "mda " + verb + " " + projectPath
	}
	items := []SequenceItem{Section("Managed app compiled", outDir)}
	if len(warnings) > 0 {
		items = append(items, Section("Build warnings", warnings...))
	}
	return append(items, Section("Run locally", command("dev")), Section("Deploy when ready", command("deploy")))
}

// ShowBuildSummary shows the compiled app and the same action headings used
// by `mda init`.
func ShowBuildSummary(out io.Writer, summary *CompileSummary, projectPath string) error {
	return ShowSequence(out, buildResultItems(summary.OutDir, projectPath, summary.Warnings))
}

// DeployContext is the Context Hub metadata the generated deploy entry passes
// to the managed runtime.
type DeployContext struct {
	// Repo is the Context Hub repo handle mounted by `ContextHubBackend`.
	Repo string
	// HasSkills reports whether the synced repo contains any deploy-owned
	// skills.
	HasSkills bool
	// BuildSecrets are the names of the deployment secrets the image build
	// gets as BuildKit secrets (`--secret id=NAME`): a thread program's
	// `sandbox/setup.sh` runs with those not reserved as env vars, as a
	// separate sandbox's setup runs with the deployment's secrets.
	BuildSecrets []string
}

// CompileOptions are the hooks a caller may replace.
type CompileOptions struct {
	// Stderr receives the diagnostic for an explicit langgraph-api override;
	// os.Stderr when nil.
	Stderr io.Writer
	// lockfile replaces `npm install --package-lock-only` in tests.
	lockfile lockfileGenerator
}

func (o CompileOptions) stderr() io.Writer {
	if o.Stderr != nil {
		return o.Stderr
	}
	return os.Stderr
}

// Compile compiles project into outDir, replacing any previous build output.
//
// Used by `mda build` and other local compiles that do not start the dev
// server; `mda dev` uses CompileDev.
func Compile(ctx context.Context, project *Project, outDir string, bundled Runtime, options CompileOptions) (*CompileSummary, error) {
	return compileLocal(ctx, project, outDir, bundled, CompileFull, false, options)
}

// CompileDev compiles project for the `mda dev` server.
//
// CompileRefresh keeps `node_modules`, staged env, and LangGraph state across
// the rebuild so watch loops stay fast. loopbackWebhooks lets runs name
// plain-http `localhost` webhooks.
func CompileDev(ctx context.Context, project *Project, outDir string, bundled Runtime, mode CompileMode, loopbackWebhooks bool, options CompileOptions) (*CompileSummary, error) {
	return compileLocal(ctx, project, outDir, bundled, mode, loopbackWebhooks, options)
}

func compileLocal(ctx context.Context, project *Project, outDir string, bundled Runtime, mode CompileMode, loopbackWebhooks bool, options CompileOptions) (*CompileSummary, error) {
	// One decision, read before the hub is touched: it gates the local
	// hot-file seed *and* what the generated entry mounts, so `mda dev` shows
	// exactly what a deploy would.
	memory, err := ResolveMemory(project)
	if err != nil {
		return nil, err
	}
	hub, err := EnsureLocalContextHub(project, memory.AgentEnabled())
	if err != nil {
		return nil, err
	}
	apiVersion, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return nil, err
	}
	return compileInner(ctx, project, outDir, runtimeContext{
		kind:             runtimeContextLocal,
		contextRoot:      hub.Root,
		hasSkills:        hub.HasSkills,
		loopbackWebhooks: loopbackWebhooks,
	}, bundled, memory, mode, apiVersion, options)
}

// CompileForDeploy compiles project for deployment, replacing local embedded
// context with Context Hub metadata consumed by the deployed runtime.
func CompileForDeploy(ctx context.Context, project *Project, outDir string, deploy DeployContext, bundled Runtime, options CompileOptions) (*CompileSummary, error) {
	memory, err := ResolveMemory(project)
	if err != nil {
		return nil, err
	}
	apiVersion, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return nil, err
	}
	return compileInner(ctx, project, outDir, runtimeContext{
		kind: runtimeContextHub, repo: deploy.Repo, hasSkills: deploy.HasSkills,
		buildSecrets: setupSecretNames(deploy.BuildSecrets),
	}, bundled, memory, CompileFull, apiVersion, options)
}

// CompileForEval compiles project for an eval trial artifact.
//
// Eval artifacts keep the authored definition intact but point
// `langgraph.json` at an eval-specific entry that suppresses nested sandbox
// provisioning and allows the runner to apply an explicit model override
// (modelOverride, "" for none).
func CompileForEval(ctx context.Context, project *Project, outDir string, bundled Runtime, apiVersion, modelOverride string, options CompileOptions) (*CompileSummary, error) {
	systemPrompt, hasSystemPrompt, err := readInstructions(project)
	if err != nil {
		return nil, err
	}
	// Resolved even though eval never mounts memory: the retired-knob checks
	// live there, and an eval build should fail on the same config a deploy
	// would.
	memory, err := ResolveMemory(project)
	if err != nil {
		return nil, err
	}
	return compileInner(ctx, project, outDir, runtimeContext{
		kind:            runtimeContextEval,
		systemPrompt:    systemPrompt,
		hasSystemPrompt: hasSystemPrompt,
		modelOverride:   modelOverride,
		hasSkills:       projectHasSkills(project),
	}, bundled, memory, CompileFull, apiVersion, options)
}

func isTypeScriptSource(rel string) bool {
	switch filepath.Ext(rel) {
	case ".ts", ".tsx", ".mts", ".cts":
		return filepath.Base(rel) != filepath.Ext(rel)
	}
	return false
}

const langgraphManifestFile = "langgraph.json"

func (p *Project) threadTTL() (*OrderedObject, error) {
	if !slices.Contains(p.Files, langgraphManifestFile) {
		return nil, nil
	}
	contents, err := readUTF8File(filepath.Join(p.Root, langgraphManifestFile))
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", langgraphManifestFile, err)
	}
	parsed, err := parseSerdeJSON(contents)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", langgraphManifestFile, err)
	}
	manifest, ok := parsed.(*OrderedObject)
	if !ok {
		return nil, fmt.Errorf("%s must be a JSON object", langgraphManifestFile)
	}
	section, present := manifest.Get("checkpointer")
	if !present || section == nil {
		return nil, nil
	}
	checkpointer, ok := section.(*OrderedObject)
	if !ok {
		return nil, errors.New("langgraph.json checkpointer must be a JSON object")
	}
	ttl, present := checkpointer.Get("ttl")
	if !present || ttl == nil {
		return nil, nil
	}
	policy, ok := ttl.(*OrderedObject)
	if !ok {
		return nil, errors.New("langgraph.json checkpointer.ttl must be a JSON object")
	}
	for _, field := range policy.keys {
		value := policy.values[field]
		if value == nil {
			continue
		}
		var want string
		switch field {
		case "strategy":
			if _, ok := value.(string); !ok {
				want = "a JSON string"
			}
		case "default_ttl", "sweep_interval_minutes":
			if number, ok := value.(json.Number); !ok {
				want = "a JSON number"
			} else if _, err := number.Float64(); err != nil {
				want = "a finite JSON number"
			}
		case "sweep_limit", "batch_size", "batch_sleep_ms":
			if number, ok := value.(json.Number); !ok {
				want = "a JSON integer"
			} else if _, err := number.Int64(); err != nil {
				want = "a JSON integer"
			}
		}
		if want != "" {
			return nil, fmt.Errorf("langgraph.json checkpointer.ttl.%s must be %s", field, want)
		}
	}
	return policy, nil
}

func compileInner(
	ctx context.Context, project *Project, outDir string, runCtx runtimeContext, bundled Runtime,
	memory MemoryDecision, mode CompileMode, apiVersion string, options CompileOptions,
) (*CompileSummary, error) {
	language := project.Language
	extension := language.Extension()
	isEval := runCtx.kind == runtimeContextEval
	isDeploy := runCtx.kind == runtimeContextHub

	// Validate first: prepareOutDir clears existing files during a full build.
	agent, err := ReadAgentStaticConfig(project)
	if err != nil {
		return nil, err
	}
	var asyncSubagents []AsyncSubagentGraph
	if !isEval || len(agent.AsyncSubagents) > 0 {
		asyncSubagents = agent.ServedAsyncSubagents()
	}
	localPackages, err := FindLocalPackages(project)
	if err != nil {
		return nil, err
	}
	// Only a deploy builds a thread program: `mda dev` and evals run on an
	// Agent Server.
	agentRuntime := AgentRuntimeAgentServer
	if isDeploy {
		agentRuntime, err = ProjectAgentRuntime(project)
		if err != nil {
			return nil, err
		}
	}
	threadTTL, err := project.threadTTL()
	if err != nil {
		return nil, err
	}
	if agentRuntime == AgentRuntimeSandbox {
		if threadTTL != nil {
			return nil, errors.New("langgraph.json checkpointer.ttl requires the Agent Server runtime")
		}
		if err := CheckSandboxDeployment(project, agent); err != nil {
			return nil, err
		}
	}
	if err := prepareOutDir(project.Root, outDir, mode); err != nil {
		return nil, err
	}

	// Where a text-module import may read from: the project and the local
	// packages the build carries anyway.
	textModuleRoots := []string{project.Root}
	for _, pkg := range localPackages {
		textModuleRoots = append(textModuleRoots, pkg.Source)
	}

	keep := map[string]bool{buildMarker: true}

	// A thread program's image copies the deployment runtime from the build
	// when one is named from source, for internal builds.
	vendoredDeploymentRuntime := false
	if agentRuntime == AgentRuntimeSandbox && language == Python {
		vendoredDeploymentRuntime, err = vendorConfiguredDeploymentRuntime(project, outDir, keep)
		if err != nil {
			return nil, err
		}
	}

	var copied, outsideImports []string
	for _, rel := range project.Files {
		if rel == langgraphManifestFile || isBuildOwnedLockfile(rel, project, mode, outDir) {
			continue
		}
		src := filepath.Join(project.Root, rel)
		dst := filepath.Join(outDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return nil, fmt.Errorf("failed to create %s: %w", filepath.Dir(dst), err)
		}
		if isTypeScriptSource(rel) {
			// Resolve `with { type: "text" }` imports into inline constants
			// so the build does not depend on runtime text-module support.
			source, err := readUTF8File(src)
			if err != nil {
				return nil, fmt.Errorf("failed to read %s: %w", src, err)
			}
			transformed, err := inlineTextModules(source, rel, filepath.Dir(src), textModuleRoots)
			if err != nil {
				return nil, err
			}
			for _, specifier := range typescriptImportsOutsideRoot(transformed, rel) {
				outsideImports = append(outsideImports, fmt.Sprintf(
					"%s imports \"%s\" from outside the project, so the build does not include it. "+
						"Make it a local package (`npm install <path>`) or move it into the project.",
					toUnixPath(rel), specifier,
				))
			}
			if _, err := writeIfChanged(dst, []byte(transformed)); err != nil {
				return nil, fmt.Errorf("failed to write %s: %w", dst, err)
			}
		} else {
			contents, err := os.ReadFile(src)
			if err != nil {
				return nil, fmt.Errorf("failed to read %s: %w", src, err)
			}
			if _, err := writeIfChanged(dst, contents); err != nil {
				return nil, fmt.Errorf("failed to write %s: %w", dst, err)
			}
		}
		// writeIfChanged does not carry mode bits — sync them after every
		// write (and when bytes were already unchanged) so executable helpers
		// under the project tree stay executable.
		if err := syncFilePermissions(src, dst); err != nil {
			return nil, err
		}
		copied = append(copied, rel)
		keep[rel] = true
	}

	if err := recordPythonLockInput(project, outDir); err != nil {
		return nil, err
	}

	stem := entryStem
	if isEval {
		stem = evalEntryStem
	}
	entryFile := stem + "." + extension
	agentImport := agentImportSpecifier(project.AgentFile, language)
	sandboxEntry, hasSandboxEntry := findSandboxEntry(project)
	sandboxImport := ""
	if hasSandboxEntry {
		sandboxImport = sandboxImportSpecifier(sandboxEntry, language)
	}
	pluginModules := func(entries []string) []pluginModule {
		modules := make([]pluginModule, 0, len(entries))
		for _, entry := range entries {
			modules = append(modules, pluginModule{source: toUnixPath(entry), importSpec: agentImportSpecifier(entry, language)})
		}
		return modules
	}

	// Discover connectors and, when any remain, generate an aggregator that
	// validates brands at runtime.
	connectorEntries, err := scanExportedConnectors(project)
	if err != nil {
		return nil, err
	}
	connectorsImport := ""
	if len(connectorEntries) > 0 {
		connectorsFile := connectorsStem + "." + extension
		source := generateConnectorsModule(language, pluginModules(connectorEntries))
		if _, err := writeIfChanged(filepath.Join(outDir, connectorsFile), []byte(source)); err != nil {
			return nil, fmt.Errorf("failed to write managed connectors module: %w", err)
		}
		keep[connectorsFile] = true
		connectorsImport = agentImportSpecifier(connectorsFile, language)
	}

	var warnings []string
	if warning, ok := misspelledChannelDirectoryWarning(project); ok {
		warnings = append(warnings, warning)
	}
	warnings = append(warnings, outsideImports...)
	diagnostics, err := projectWarnings(project, memory, runCtx, agent.IsFactory)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, diagnostics...)
	if agent.UnreadableSubagents > 0 {
		rule := language.ident(
			"An async subagent (`async: true`) must be an object literal, or a name bound to one, in `subagents: [...]`.",
			"An async subagent (`\"async\": True`) must be a dict literal, or a name bound to one, in `subagents=[...]`. "+
				"Annotate a name spread there that holds only sync subagents as `list[SubAgent]`.",
		)
		plural := "ies"
		if agent.UnreadableSubagents == 1 {
			plural = "y"
		}
		warnings = append(warnings, fmt.Sprintf(
			"%d subagent entr%s in %s could not be read without running it. %s",
			agent.UnreadableSubagents, plural, project.AgentFile, rule,
		))
	}
	if err := rejectRemovedSandboxScope(project); err != nil {
		return nil, err
	}

	channels, err := scanExportedChannels(project)
	if err != nil {
		return nil, err
	}
	warnings = append(warnings, experimentalChannelWarnings(channels.providers)...)
	channelsImport := ""
	if len(channels.entries) > 0 {
		channelsFile := channelsStem + "." + extension
		source := generateChannelsModule(language, pluginModules(channels.entries))
		if _, err := writeIfChanged(filepath.Join(outDir, channelsFile), []byte(source)); err != nil {
			return nil, fmt.Errorf("failed to write managed channels module: %w", err)
		}
		keep[channelsFile] = true
		channelsImport = agentImportSpecifier(channelsFile, language)
	}

	identityImport := ""
	if entry, ok := findIdentityEntry(project); ok {
		identityImport = agentImportSpecifier(entry, language)
	}
	identity, err := ReadIdentitySummary(project)
	if err != nil {
		return nil, err
	}
	if identity != nil && identity.AuthOmitted {
		return nil, fmt.Errorf(
			"%s must select authentication explicitly; use auth.langsmithApiKey() / auth.langsmith_api_key() for LangSmith workspace API keys",
			identity.Path,
		)
	}

	// Durable memory and browser use are opt-in. Eval trials get neither.
	memoryImport, browserImport := "", ""
	if !isEval {
		if entry, ok := findMemoryEntry(project); ok {
			memoryImport = agentImportSpecifier(entry, language)
		}
		if entry, ok := findBrowserEntry(project); ok {
			browserImport = agentImportSpecifier(entry, language)
		}
	}

	// Ingress channels cannot fall back to a deployment service principal:
	// require a root identity declaration.
	if identityImport == "" && channels.requiresIdentity {
		return nil, errors.New(
			"channels/ with an ingress trigger (e.g. Slack or GitHub channels) require a root identity.{ts,py} " +
				"declaration; ingress triggers cannot fall back to a deployment service principal")
	}

	assistantID := agent.AssistantID
	// A thread program's agent works in the thread's own box: no LangSmith
	// sandbox, so no recipe to bake. Its `setup.sh` runs in the image build
	// instead.
	threadBox := false
	if agentRuntime == AgentRuntimeSandbox {
		separate, err := sandboxIsSeparate(project)
		if err != nil {
			return nil, err
		}
		threadBox = !separate
	}
	var recipe *SandboxRecipeManifest
	if !threadBox {
		recipe, err = writeSandboxRecipeManifest(project, outDir, agent.IsFactory, agentRuntime)
		if err != nil {
			return nil, err
		}
	}
	if recipe != nil {
		keep[SandboxRecipeFile] = true
	}
	// A factory's selection, or any sandbox's `resolve`, can pick a base the
	// recipe was not baked on.
	sandboxSetup := !isEval && recipe != nil && recipe.HasSetupScript

	entrySource := generateEntry(language, entryInputs{
		agentImport:      agentImport,
		factory:          agent.IsFactory,
		context:          runCtx,
		sandboxImport:    sandboxImport,
		sandboxSetup:     sandboxSetup,
		connectorsImport: connectorsImport,
		channelsImport:   channelsImport,
		identityImport:   identityImport,
		memoryImport:     memoryImport,
		asyncSubagents:   asyncSubagents,
		browserImport:    browserImport,
		threadProgram:    agentRuntime == AgentRuntimeSandbox,
	})
	if _, err := writeIfChanged(filepath.Join(outDir, entryFile), []byte(entrySource)); err != nil {
		return nil, fmt.Errorf("failed to write managed entry module: %w", err)
	}
	keep[entryFile] = true

	// When the project declares identity, generate the thin custom-auth module
	// and point `langgraph.json` at it.
	authPath := ""
	if identityImport != "" {
		authFile := authStem + "." + extension
		source := generateAuthModule(language, identityImport, connectorsImport, channelsImport)
		if _, err := writeIfChanged(filepath.Join(outDir, authFile), []byte(source)); err != nil {
			return nil, fmt.Errorf("failed to write managed auth module: %w", err)
		}
		keep[authFile] = true
		authPath = "./" + authFile + ":auth"
	}

	// The single managed HTTP app mounted via `langgraph.json` `http.app`
	// serves connector routes and channel Events routes.
	// A Python sandbox declaration serves sandbox blobs from the same app.
	servesSandboxBlobs := language == Python && hasSandboxEntry
	managedHTTPPath := ""
	if identityImport != "" || connectorsImport != "" || channelsImport != "" || servesSandboxBlobs {
		httpFile := managedHTTPStem + "." + extension
		source := generateManagedHTTPModule(language, identityImport, connectorsImport, channelsImport)
		if _, err := writeIfChanged(filepath.Join(outDir, httpFile), []byte(source)); err != nil {
			return nil, fmt.Errorf("failed to write managed HTTP module: %w", err)
		}
		keep[httpFile] = true
		managedHTTPPath = "./" + httpFile + ":app"
	}

	graph := "./" + entryFile + ":agent"
	// A thread program runs every async subagent in its own program, on a
	// child thread: no graph of its own.
	graphSubagents := asyncSubagents
	if agentRuntime == AgentRuntimeSandbox {
		graphSubagents = nil
	}
	extraGraphs := make([]graphExport, 0, len(graphSubagents)+1)
	for _, subagent := range graphSubagents {
		extraGraphs = append(extraGraphs, graphExport{key: subagent.GraphID, export: "./" + entryFile + ":" + subagent.Export})
	}
	// `browser_handoff` starts a run of this graph to wait for the user to
	// hand the browser back, then wake the agent.
	if browserImport != "" {
		if assistantID == browserHandoffGraph {
			return nil, fmt.Errorf("agent name `%s` is reserved for browser use", browserHandoffGraph)
		}
		extraGraphs = append(extraGraphs, graphExport{key: browserHandoffGraph, export: "./" + entryFile + ":" + browserHandoffExport})
	}
	channelNames := make([]string, 0, len(channels.entries))
	for _, rel := range channels.entries {
		name, err := entryStemName(rel, "channel")
		if err != nil {
			return nil, err
		}
		channelNames = append(channelNames, name)
	}
	scheduleCrons, err := readScheduleCrons(project, scheduleReadContext{
		sourceRoot: outDir, assistantID: assistantID, channels: channelNames,
	})
	if err != nil {
		return nil, err
	}
	if agentRuntime == AgentRuntimeSandbox {
		if err := checkSandboxScheduleCrons(scheduleCrons); err != nil {
			return nil, err
		}
	}
	if identityImport == "" && len(scheduleCrons) > 0 {
		return nil, errors.New("schedules require a root identity.ts or identity.py declaration for managed execution")
	}
	if apiVersion != LanggraphAPIVersion {
		fmt.Fprintf(options.stderr(), "warning: using langgraph-api version `%s` from %s (default is `%s`)\n",
			apiVersion, LanggraphAPIVersionEnv, LanggraphAPIVersion)
	}
	pythonVersion := defaultPythonVersion
	if language == Python {
		python, err := resolvedPythonVersion(project.Root)
		if err != nil {
			return nil, err
		}
		if python.warning != "" {
			warnings = append(warnings, python.warning)
		}
		pythonVersion = python.version
	}
	var deployLocalPackages []string
	if isDeploy {
		for _, pkg := range localPackages {
			deployLocalPackages = append(deployLocalPackages, pkg.buildDir())
		}
	}
	threadBoxSetup := false
	if threadBox {
		setup, _, err := readSetupScript(project)
		if err != nil {
			return nil, err
		}
		threadBoxSetup = strings.TrimSpace(setup) != ""
	}
	// Read on every deploy, so an Agent Server's build refuses the section.
	sandboxProxyLine, sandboxBoxLine := "", ""
	setupSecretMounts := runCtx.buildSecrets
	if isDeploy && language == Python {
		sandboxProxyLine, err = sandboxProxyDockerfileLine(project.Root, agentRuntime)
		if err != nil {
			return nil, err
		}
		if sandboxBoxLine, err = sandboxBoxDockerfileLine(project.Root, agentRuntime); err != nil {
			return nil, err
		}
		declared, err := setupSecretsConfig(project.Root, agentRuntime)
		if err != nil {
			return nil, err
		}
		setupSecretMounts = setupSecretNames(append(slices.Clone(runCtx.buildSecrets), declared...))
	}
	langgraph, err := generateLanggraphJSON(langgraphManifestInputs{
		graph:                  graph,
		language:               language,
		apiVersion:             apiVersion,
		pythonVersion:          pythonVersion,
		authPath:               authPath,
		managedHTTPPath:        managedHTTPPath,
		assistantID:            assistantID,
		includeVendoredRuntime: isDeploy,
		localPackages:          deployLocalPackages,
		// Local/eval builds turn off the Studio auth scheme: the dev server
		// hands out Studio identity on `x-auth-scheme: langsmith` alone.
		disableStudioAuth:         !isDeploy,
		allowLoopbackWebhooks:     runCtx.kind == runtimeContextLocal && runCtx.loopbackWebhooks,
		extraGraphs:               extraGraphs,
		threadTTL:                 threadTTL,
		threadProgram:             agentRuntime == AgentRuntimeSandbox,
		vendoredDeploymentRuntime: vendoredDeploymentRuntime,
		threadBoxSetup:            threadBoxSetup,
		threadBoxSetupSecrets:     setupSecretMounts,
		sandboxProxyLine:          sandboxProxyLine,
		sandboxBoxLine:            sandboxBoxLine,
	})
	if err != nil {
		return nil, err
	}
	// Avoid bumping mtime when the manifest is unchanged so `mda dev` watch
	// does not restart LangGraph on every source-only refresh.
	if _, err := writeIfChanged(filepath.Join(outDir, langgraphManifestFile), []byte(langgraph)); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", langgraphManifestFile, err)
	}
	keep[langgraphManifestFile] = true

	if language == Python {
		if err := configurePythonPackaging(outDir); err != nil {
			return nil, err
		}
	}

	isDev := !isDeploy
	pathMode := runtimePathAbsoluteDev
	switch {
	case isEval:
		pathMode = runtimePathRelative
	case isDeploy:
		pathMode = runtimePathDeploy
	}
	// Inject the inferred dependency stack (the LangChain/LangGraph runtime
	// plus the chat-model provider implied by the agent's `model`) into the
	// build manifest.
	evalModelOverride := ""
	if isEval {
		evalModelOverride = runCtx.modelOverride
	}
	if err := injectManagedDependencies(project, outDir, isDev, agent.Model, evalModelOverride, browserImport != "", agentRuntime); err != nil {
		return nil, err
	}
	if err := vendorRuntime(language, bundled.Source, outDir, bundled.Version); err != nil {
		return nil, err
	}
	if err := rewriteRuntimeDependency(language, outDir, pathMode); err != nil {
		return nil, err
	}
	if err := vendorLocalPackages(language, localPackages, outDir, pathMode, keep); err != nil {
		return nil, err
	}
	if err := rewriteLocalPackageDependencies(language, outDir, localPackages, pathMode); err != nil {
		return nil, err
	}
	if language == TypeScript {
		// Deploy installs every lockfile entry (including author UI
		// tooling). Drop devDependencies before materializing the lockfile
		// so remote `npm ci` does not pull platform-skewed optional peers.
		if !isDev {
			if err := stripPackageJSONDevDependencies(outDir); err != nil {
				return nil, err
			}
			for _, pkg := range localPackages {
				if err := stripPackageJSONDevDependencies(filepath.Join(outDir, filepath.FromSlash(pkg.buildDir()))); err != nil {
					return nil, err
				}
			}
		}
		if err := generateLockfile(ctx, outDir, options.lockfile); err != nil {
			return nil, err
		}
	}

	// Manifest / runtime artifacts produced above.
	for _, name := range []string{"package.json", "package-lock.json", "pyproject.toml", "uv.lock", "README.md", runtimeDir} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err == nil {
			keep[name] = true
		}
	}
	if mode == CompileRefresh {
		if err := pruneStaleRefreshFiles(outDir, keep); err != nil {
			return nil, err
		}
	}

	return &CompileSummary{
		OutDir:           outDir,
		Copied:           copied,
		AssistantID:      assistantID,
		Connectors:       connectorEntries,
		Channels:         channels.entries,
		ChannelProviders: channels.providers,
		Identity:         identity,
		Memory:           memory,
		Sandbox:          hasSandboxEntry || recipe != nil,
		ThreadBoxSetup:   threadBoxSetup,
		HasSkills:        runCtx.hasSkills,
		ScheduleCrons:    scheduleCrons,
		Warnings:         warnings,
	}, nil
}

// prepareOutDir empties outDir so it can receive a fresh build.
//
// outDir comes from `mda build --out`, so the wipe is gated: the target has to
// be missing, empty, or a directory a previous build wrote, and it may never
// be the project directory or an ancestor of it. Without those checks
// `--out .` deletes the user's sources, `.env` included.
//
// CompileFull keeps only the dependency caches in fullPreserve. CompileRefresh
// leaves existing artifacts in place so a live LangGraph worker is not racing
// a wiped directory; stale paths are pruned after the rewrite.
func prepareOutDir(projectRoot, outDir string, mode CompileMode) error {
	if info, err := os.Stat(outDir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("build output path %s exists and is not a directory", outDir)
		}
		if err := rejectProjectAncestor(projectRoot, outDir); err != nil {
			return err
		}
		entries, err := readDirEntries(outDir)
		if err != nil {
			return err
		}
		if len(entries) > 0 {
			if !isManagedBuildDir(outDir, entries) {
				return fmt.Errorf(
					"refusing to clean build directory %s: it is not empty and was not written by `mda`. "+
						"Point --out at an empty or previously built directory, or remove this one yourself.",
					outDir,
				)
			}
			// Clear the contents rather than the directory itself: removing
			// outDir fails when it is the working directory.
			if mode == CompileFull {
				if err := clearDirPreserving(outDir, entries, fullPreserve); err != nil {
					return err
				}
			}
		}
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return fmt.Errorf("failed to create build directory %s: %w", outDir, err)
	}
	// Written before any artifact so a build that fails partway still leaves
	// a directory the next build recognizes as its own.
	if err := os.WriteFile(filepath.Join(outDir, buildMarker), []byte(buildMarkerContents), 0o644); err != nil {
		return fmt.Errorf("failed to stamp build directory %s: %w", outDir, err)
	}
	return nil
}

func readDirEntries(dir string) ([]fs.DirEntry, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", dir, err)
	}
	return entries, nil
}

// refreshPruned walks the files and directories of outDir outside the
// preserved names.
func walkOutsidePreserved(outDir string, visit func(path string, entry fs.DirEntry)) {
	_ = filepath.WalkDir(outDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if path != outDir && slices.Contains(refreshPreserve, entry.Name()) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		visit(path, entry)
		return nil
	})
}

// pruneStaleRefreshFiles deletes, after an in-place refresh, build files that
// are no longer produced (e.g. a removed tool module) while keeping
// install/env/runtime state.
func pruneStaleRefreshFiles(outDir string, keep map[string]bool) error {
	var files, dirs []string
	walkOutsidePreserved(outDir, func(path string, entry fs.DirEntry) {
		if entry.Type().IsRegular() {
			files = append(files, path)
		}
	})
	for _, path := range files {
		rel, err := filepath.Rel(outDir, path)
		if err != nil {
			continue
		}
		if keep[rel] {
			continue
		}
		// Also keep files under a kept directory (e.g. `__runtime__/…` when
		// only the directory name was inserted).
		top, _, _ := strings.Cut(rel, string(filepath.Separator))
		if keep[top] && isDirectory(filepath.Join(outDir, top)) {
			continue
		}
		if err := os.Remove(path); err != nil {
			return fmt.Errorf("failed to prune stale build file %s: %w", path, err)
		}
	}
	// Drop empty directories left behind (but never preserved top-level
	// dirs).
	walkOutsidePreserved(outDir, func(path string, entry fs.DirEntry) {
		if entry.IsDir() && path != outDir {
			dirs = append(dirs, path)
		}
	})
	slices.SortStableFunc(dirs, func(a, b string) int {
		return strings.Count(b, string(filepath.Separator)) - strings.Count(a, string(filepath.Separator))
	})
	for _, dir := range dirs {
		_ = os.Remove(dir)
	}
	return nil
}

// rejectProjectAncestor rejects an outDir that is the project directory or
// contains it.
func rejectProjectAncestor(projectRoot, outDir string) error {
	out, ok := canonicalize(outDir)
	if !ok {
		return fmt.Errorf("failed to resolve %s", outDir)
	}
	root, ok := canonicalize(projectRoot)
	if !ok {
		return fmt.Errorf("failed to resolve %s", projectRoot)
	}
	if root == out {
		return fmt.Errorf(
			"refusing to build into the project directory %s: the build directory is emptied first, "+
				"which would delete the project. Pass --out a separate directory.",
			outDir,
		)
	}
	if pathStartsWith(root, out) {
		return fmt.Errorf(
			"refusing to build into %s: it contains the project at %s, and the build directory is emptied first. "+
				"Pass --out a separate directory.",
			outDir, projectRoot,
		)
	}
	return nil
}

// isManagedBuildDir reports whether dir holds build output this CLI wrote.
//
// Current builds are stamped with buildMarker. Builds from CLI versions that
// predate the stamp are recognized by their generated artifacts, so upgrading
// does not force users to delete an existing build directory.
func isManagedBuildDir(dir string, entries []fs.DirEntry) bool {
	if _, err := os.Lstat(filepath.Join(dir, buildMarker)); err == nil {
		return true
	}
	if !isRegularFile(filepath.Join(dir, "langgraph.json")) {
		return false
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), generatedPrefix) {
			return true
		}
	}
	return false
}

// clearDirPreserving removes everything inside dir except the top-level names
// in preserve, leaving dir itself in place.
func clearDirPreserving(dir string, entries []fs.DirEntry, preserve []string) error {
	for _, entry := range entries {
		if slices.Contains(preserve, entry.Name()) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		var err error
		if entry.IsDir() {
			err = os.RemoveAll(path)
		} else {
			err = os.Remove(path)
		}
		if err != nil {
			return fmt.Errorf("failed to clean build directory %s: %w", path, err)
		}
	}
	return nil
}

// writeIfChanged writes contents to path only when the on-disk bytes differ,
// and reports whether a write occurred. Used for watch-sensitive artifacts
// (`langgraph.json`, manifests) so identical refreshes do not bump mtime.
func writeIfChanged(path string, contents []byte) (bool, error) {
	if isRegularFile(path) {
		if existing, err := os.ReadFile(path); err == nil && string(existing) == string(contents) {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return false, fmt.Errorf("failed to create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, contents, 0o644); err != nil {
		return false, fmt.Errorf("failed to write %s: %w", path, err)
	}
	return true, nil
}

// syncFilePermissions copies permission bits from src onto dst, including when
// content was left unchanged by writeIfChanged (mode-only source edits).
func syncFilePermissions(src, dst string) error {
	const bits = os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky
	srcInfo, err := os.Stat(src)
	if err != nil {
		return fmt.Errorf("failed to read permissions for %s: %w", src, err)
	}
	dstInfo, err := os.Stat(dst)
	if err != nil {
		return fmt.Errorf("failed to read permissions for %s: %w", dst, err)
	}
	if srcInfo.Mode()&bits == dstInfo.Mode()&bits {
		return nil
	}
	if err := os.Chmod(dst, srcInfo.Mode()&bits); err != nil {
		return fmt.Errorf("failed to set permissions on %s: %w", dst, err)
	}
	return nil
}

// PokeDevReloadSignal touches the managed entry module so LangGraph's file
// watcher reloads workers after a hub-only update (e.g. `instructions.md`)
// that does not rewrite the entry contents.
func PokeDevReloadSignal(outDir string, language Language) error {
	entry := filepath.Join(outDir, entryStem+"."+language.Extension())
	if !isRegularFile(entry) {
		return fmt.Errorf("cannot poke reload signal: missing managed entry %s", entry)
	}
	now := time.Now()
	if err := os.Chtimes(entry, time.Time{}, now); err != nil {
		return fmt.Errorf("failed to touch %s: %w", entry, err)
	}
	return nil
}

// ResolveRuntime finds the managed-deepagents runtime a build vendors.
//
// Under a launcher (MDA_INSTALL_CHANNEL / MDA_BUNDLED_RUNTIME_PATH /
// MDA_RUNTIME_VERSION) it is the launcher's. Without one it is the package the
// launcher would have come from, the project's installed managed-deepagents:
// `node_modules/managed-deepagents/dist` in the project or a parent directory
// for TypeScript, and the `managed_deepagents` package in the project's
// virtualenv for Python, each at the version its own metadata declares.
func ResolveRuntime(installation *Installation, project *Project) (Runtime, error) {
	if source, ok := installation.RuntimeSource(); ok {
		if version, known := PackageVersion(); known {
			return Runtime{Source: source, Version: version}, nil
		}
		var version string
		var err error
		if installation.Channel() == ChannelPyPI {
			version, err = pythonDistributionVersion(filepath.Dir(filepath.Clean(source)))
		} else {
			version, err = runtimePackageVersion(filepath.Dir(filepath.Clean(source)))
		}
		if err != nil {
			return Runtime{}, fmt.Errorf("%s is not set, and the runtime at %s has no readable version: %w", RuntimeVersionEnv, source, err)
		}
		return Runtime{Source: source, Version: version}, nil
	}
	if project.Language == Python {
		return resolvePythonRuntime(project)
	}
	for dir := project.Root; ; dir = filepath.Dir(dir) {
		pkg := filepath.Join(dir, "node_modules", runtimePackage)
		source := filepath.Join(pkg, "dist")
		if isRegularFile(filepath.Join(source, "runtime", "index.js")) {
			version, err := runtimePackageVersion(pkg)
			if err != nil {
				return Runtime{}, fmt.Errorf("the managed-deepagents installation at %s is incomplete: %w", pkg, err)
			}
			return Runtime{Source: source, Version: version}, nil
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return Runtime{}, fmt.Errorf(
		"managed-deepagents is not installed for %s: expected %s. Run `npm install` in the project first.",
		project.Root, filepath.Join(project.Root, "node_modules", runtimePackage, "dist", "runtime", "index.js"),
	)
}

// pythonRuntimeModule is the import package of the managed-deepagents
// distribution.
const pythonRuntimeModule = "managed_deepagents"

// resolvePythonRuntime finds the `managed_deepagents` package installed in
// the project's virtualenv: `.venv` in the project or a parent directory,
// then `$VIRTUAL_ENV`. That is where the PyPI launcher (`mda` from the same
// package) points the build.
func resolvePythonRuntime(project *Project) (Runtime, error) {
	var venvs []string
	for dir := project.Root; ; dir = filepath.Dir(dir) {
		venvs = append(venvs, filepath.Join(dir, ".venv"))
		if filepath.Dir(dir) == dir {
			break
		}
	}
	if active := os.Getenv("VIRTUAL_ENV"); active != "" {
		venvs = append(venvs, active)
	}
	for _, venv := range venvs {
		if !isDirectory(venv) {
			continue
		}
		for _, site := range venvSitePackages(venv) {
			source := filepath.Join(site, pythonRuntimeModule)
			if !isRegularFile(filepath.Join(source, "runtime.py")) {
				continue
			}
			version, err := pythonDistributionVersion(site)
			if err != nil {
				return Runtime{}, fmt.Errorf("the managed-deepagents installation at %s is incomplete: %w", source, err)
			}
			return Runtime{Source: source, Version: version}, nil
		}
		// An editable or path install leaves no package directory in
		// site-packages; the environment's interpreter knows where it is.
		if runtime, ok := pythonRuntimeFromInterpreter(venv); ok {
			return runtime, nil
		}
	}
	return Runtime{}, fmt.Errorf(
		"managed-deepagents is not installed for %s: no `%s` package in %s or $VIRTUAL_ENV. "+
			"Run `uv sync` (or `pip install managed-deepagents` in the project's virtualenv) first.",
		project.Root, pythonRuntimeModule, filepath.Join(project.Root, ".venv"),
	)
}

// venvSitePackages is the site-packages directories of a virtualenv.
func venvSitePackages(venv string) []string {
	sites, _ := filepath.Glob(filepath.Join(venv, "lib", "python*", "site-packages"))
	if windows := filepath.Join(venv, "Lib", "site-packages"); isDirectory(windows) && !slices.Contains(sites, windows) {
		sites = append(sites, windows)
	}
	return sites
}

// pythonDistributionVersion reads the managed-deepagents version from the
// `.dist-info` metadata in site.
func pythonDistributionVersion(site string) (string, error) {
	matches, _ := filepath.Glob(filepath.Join(site, "managed_deepagents-*.dist-info", "METADATA"))
	for _, path := range matches {
		contents, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(contents), "\n") {
			line = strings.TrimRight(line, "\r")
			if line == "" {
				break
			}
			if version, ok := strings.CutPrefix(line, "Version:"); ok && strings.TrimSpace(version) != "" {
				return strings.TrimSpace(version), nil
			}
		}
	}
	return "", fmt.Errorf("no managed_deepagents-*.dist-info with a version in %s", site)
}

// pythonRuntimeLocator prints the package directory and version of the
// installed managed-deepagents, one per line.
const pythonRuntimeLocator = `import importlib.metadata, importlib.util, os
spec = importlib.util.find_spec("managed_deepagents")
print(os.path.dirname(spec.origin))
print(importlib.metadata.version("managed-deepagents"))
`

func pythonRuntimeFromInterpreter(venv string) (Runtime, bool) {
	python, ok := venvPython(venv)
	if !ok {
		return Runtime{}, false
	}
	output, err := procutil.OutputWithTimeout(context.Background(), toolProbeTimeout, "", python, "-c", pythonRuntimeLocator)
	if err != nil || !output.Success() {
		return Runtime{}, false
	}
	lines := strings.Split(strings.TrimSpace(string(output.Stdout)), "\n")
	if len(lines) != 2 {
		return Runtime{}, false
	}
	source, version := strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
	if version == "" || !isRegularFile(filepath.Join(source, "runtime.py")) {
		return Runtime{}, false
	}
	return Runtime{Source: source, Version: version}, true
}

// runtimePackageVersion reads the version from the package.json in pkg.
func runtimePackageVersion(pkg string) (string, error) {
	path := filepath.Join(pkg, "package.json")
	manifest, found, err := readPackageJSON(path)
	if err != nil {
		return "", err
	}
	if object, ok := manifest.(*OrderedObject); found && ok {
		if version, ok := object.str("version"); ok && strings.TrimSpace(version) != "" {
			return version, nil
		}
	}
	return "", fmt.Errorf("%s declares no version", path)
}
