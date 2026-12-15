package mda

// Port of crates/mda/src/dev/mod.rs: `mda dev` compiles a Managed Deep Agent
// project and runs it locally on the LangGraph in-memory dev server.
//
// The dev server is language-bound: a TypeScript graph must be hosted by the
// Node CLI (`@langchain/langgraph-cli`) and a Python graph by the Python CLI
// (`langgraph-cli[inmem]`). So `mda dev` mirrors `mda deploy`: it compiles the
// project into `.mda/dev` and then hands that build to the language-matching
// dev server.
//
// Authors only declare `managed-deepagents` (plus their own extras) in the
// project manifest. The managed LangGraph stack is injected into the build
// manifest at compile time. For TypeScript, `mda dev` installs that build
// into `.mda/dev/node_modules`. For Python, `uv run` resolves the compiled
// build's injected dependencies on startup, and watch rebuilds re-run
// `uv sync` into `.mda/dev/.venv` when `pyproject.toml` / `uv.lock` change.
//
// With reload enabled (the default), the project root is watched and edits
// are classified: source/manifest changes trigger an incremental recompile
// into `.mda/dev` (preserving `node_modules` / `.venv`); `instructions.md` /
// `skills/**` sync into the local Context Hub mock; `.env` is restaged.
// LangGraph's own watcher then picks up build/env changes. --no-reload
// disables both this watch loop and LangGraph reload.
//
// Credentials. The Rust CLI gives the dev server LANGSMITH_API_KEY three
// ways: it exports the key it resolved into its own environment, which the
// server inherits; it writes it into the staged `.mda/dev/.env`, which
// LangGraph loads; and it sets it on the server process from the staged file.
// Here the key is the one the langsmith CLI resolved (--api-key, the shell,
// the project env file, or an API key the profile stores), exported into this
// process the same way, with the endpoint and workspace that go with it. It is
// not written to a file. A profile signed in with `langsmith auth login` has
// no API key, and its access token is never handed over: the server is given
// the profile's name instead (devProfileHandoff), and a managed-deepagents
// runtime that supports it signs in from the profile itself. An older runtime
// runs without credentials, as the server does under the Rust CLI with no key
// and no terminal to sign in at. A notice covers both. There is no sign-in
// prompt.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// depsStamp records the last successful managed-deps install fingerprint
// (TypeScript `npm ci` or Python `uv sync` into `.mda/dev`).
const depsStamp = ".mda-deps-stamp"

// DevOptions are the user-facing options for `mda dev`.
type DevOptions struct {
	// Path is the Managed Deep Agent project.
	Path string
	// Port is the port the dev server binds to, nil for the LangGraph CLI
	// default.
	Port *uint16
	// Hostname is the hostname the dev server binds to, nil for the LangGraph
	// CLI default.
	Hostname *string
	// NoBrowser skips opening the browser when the server starts.
	NoBrowser bool
	// NoReload disables the dev server's hot reload.
	NoReload bool
	// Tunnel exposes the dev server through a public Cloudflare tunnel, for
	// browsers that block localhost requests from the HTTPS Studio origin.
	Tunnel bool
	// NoSchedules leaves `schedules/` off the local server.
	NoSchedules bool
	// EnvFile is the env file to stage instead of the project `.env` /
	// `.env.local` (--env-file), already resolved to an existing absolute
	// path; "" otherwise.
	EnvFile string
	// Auth is what the langsmith CLI resolved; its API key, endpoint and
	// workspace reach the dev server through the environment.
	Auth CLIAuth
	// Terminal receives the transcript.
	Terminal *Terminal
	// profileCredentials is set by applyDevCredentials when the credentials
	// it exported are a langsmith profile's.
	profileCredentials *profileCredentialsScope
}

// projectEnv is the env file this run stages.
func (o DevOptions) projectEnv(project *Project) string {
	return projectEnvPersistPath(project.Root, o.EnvFile)
}

// loadProject loads the project, leaving the --env-file out of the build.
func (o DevOptions) loadProject(installation *Installation) (*Project, error) {
	project, err := installation.LoadProject(o.Path)
	if err != nil {
		return nil, err
	}
	return project.WithoutEnvFile(o.EnvFile), nil
}

// envHintPath is the env file named in messages that ask the author to add a
// key.
func (o DevOptions) envHintPath(project *Project) string {
	return ProjectEnvPath(project.Root, o.EnvFile)
}

// loopbackWebhooks reports whether the dev server lets runs name plain-http
// `localhost` webhooks, so a backend on the same machine can take a run's
// completion webhook. Off under --tunnel: the same policy re-allows relative
// webhooks, which the server calls in-process with no auth check, and a tunnel
// exposes run creation to anyone with the URL.
func (o DevOptions) loopbackWebhooks() bool { return !o.Tunnel }

// devPrepared is what preparation produced that its caller still needs.
type devPrepared struct {
	summary                 *CompileSummary
	needsDeveloperPrincipal bool
}

// devEnvReloadPickup is how a reloading `mda dev` picks up a key added to
// `.env`, ending the sentence missingModelAPIKeyWarning starts.
const devEnvReloadPickup = "and `mda dev` reloads it on save. Runs fail until then."

// profileEnv and configFileEnv select the langsmith profile, and the config
// file it is read from, for every LangSmith SDK and for the CLI itself.
const (
	profileEnv    = "LANGSMITH_PROFILE"
	configFileEnv = "LANGSMITH_CONFIG_FILE"
)

// devProfileHandoff is what the dev server is given to sign in as an OAuth
// profile: the profile's name and where it lives, never its tokens. A
// managed-deepagents runtime that supports it reads the profile under
// MDA_LOCAL_DEV=1 when it has no API key and refreshes the token itself.
type devProfileHandoff struct {
	// Profile is LANGSMITH_PROFILE: the profile the CLI resolved.
	Profile string
	// ConfigFile is LANGSMITH_CONFIG_FILE as an absolute path, "" when the CLI
	// reads the default config file. The server runs in `.mda/dev`, where a
	// relative path would name another file.
	ConfigFile string
	// Endpoint is LANGSMITH_ENDPOINT to set; "" leaves it to the shell, the
	// env file or the runtime's default.
	Endpoint string
	// WorkspaceID is LANGSMITH_WORKSPACE_ID to set; "" leaves it to the shell
	// or the env file.
	WorkspaceID string
}

// resolveDevProfileHandoff is the OAuth profile to hand the dev server, when
// that profile is the only credential the CLI resolved. skipped names the
// installation the server would talk to when the profile is withheld because
// it belongs to another one: an OAuth session is only good for, and only sent
// to, the installation that issued it, whoever named the other (the env file,
// the shell or --api-url).
//
// The endpoint and workspace follow ResolveHandoff: a value the shell or the
// env file already supplies is left where the server finds it, and the
// default endpoint is not exported for a profile without an api_url.
func resolveDevProfileHandoff(env Env, auth CLIAuth) (handoff devProfileHandoff, skipped string, ok bool) {
	name := strings.TrimSpace(auth.Profile.ProfileName)
	if name == "" || strings.TrimSpace(auth.Profile.APIKey) != "" || strings.TrimSpace(auth.APIKeyFlag) != "" {
		return devProfileHandoff{}, "", false
	}
	if _, hasKey := env.Lookup(APIKeyEnv); hasKey {
		return devProfileHandoff{}, "", false
	}
	endpoint, source := resolvePlatformEndpoint(env, auth)
	chosen, own := endpointsFor(endpoint, ""), endpointsFor(auth.ProfileAPIURL, "")
	if !sameBaseURL(chosen.HostURL, own.HostURL) || !sameBaseURL(chosen.PlatformAPIURL, own.PlatformAPIURL) {
		return devProfileHandoff{}, chosen.PlatformAPIURL, false
	}
	handoff = devProfileHandoff{Profile: name, WorkspaceID: handoffWorkspaceID(env, auth, "", true, "")}
	if source != endpointEnvFile && source != endpointDefault {
		handoff.Endpoint = normalizePlatformAPIURL(endpoint)
	}
	if path := env.process(configFileEnv); path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		handoff.ConfigFile = path
	}
	return handoff, "", true
}

// applyDevCredentials exports the LangSmith settings the langsmith CLI
// resolved into this process, where the staging below and the dev server read
// them: an API key with its endpoint and workspace, or, for a profile signed
// in with `langsmith auth login`, the profile to sign in from. It says which
// in one line when there is no key.
//
// The scope it returns is non-nil when what it exported is a langsmith
// profile's (its stored API key, or the profile itself): once exported they
// look like the shell's own, so ensureDevSandboxRecipe is given the scope to
// keep them from a LANGSMITH_SANDBOX_ENDPOINT only the env file chose.
func applyDevCredentials(out io.Writer, projectEnv string, auth CLIAuth) (*profileCredentialsScope, error) {
	env := Env{File: ParseEnvFile(projectEnv), Warn: out}
	handoff, err := ResolveHandoff(env, projectEnv, auth, "", "")
	if err != nil {
		return nil, err
	}
	if handoff.Warning != "" {
		fmt.Fprintln(out, handoff.Warning)
	}
	// Resolved before anything is exported, from the shell as it was.
	scope := newProfileCredentialsScope(env, projectEnv, auth, "")
	if !handoff.Untouched {
		if handoff.APIKey == "" || strings.TrimSpace(auth.APIKeyFlag) != "" {
			// The shell's, the env file's or --api-key's key, not the profile's.
			scope = nil
		}
		return scope, setProcessEnv([][2]string{{APIKeyEnv, handoff.APIKey}, {EndpointEnv, handoff.Endpoint}, {WorkspaceIDEnv, handoff.WorkspaceID}})
	}
	needsKey := fmt.Sprintf("tracing, sandboxes, connections and user memory need %s in %s", APIKeyEnv, projectEnv)
	profile, skipped, ok := resolveDevProfileHandoff(env, auth)
	switch {
	case ok:
		if err := setProcessEnv([][2]string{
			{profileEnv, profile.Profile}, {configFileEnv, profile.ConfigFile},
			{EndpointEnv, profile.Endpoint}, {WorkspaceIDEnv, profile.WorkspaceID},
		}); err != nil {
			return nil, err
		}
		logInfo(out, fmt.Sprintf(
			"No API key: the dev server signs in with your `langsmith auth login` profile %q when the installed "+
				"managed-deepagents runtime supports it; otherwise %s", profile.Profile, needsKey))
	case skipped != "":
		logInfo(out, fmt.Sprintf(
			"No API key, and your `langsmith auth login` profile %q is not for %s, so the dev server runs without credentials: %s",
			auth.ProfileName, skipped, needsKey))
	}
	if !ok {
		scope = nil
	}
	return scope, nil
}

// setProcessEnv sets each non-empty value in this process's environment.
func setProcessEnv(vars [][2]string) error {
	for _, kv := range vars {
		if kv[1] == "" {
			continue
		}
		if err := os.Setenv(kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

// prepareDev is everything that has to happen before the dev server can
// start: compile the project into `.mda/dev`, stage its `.env`, and install
// the managed dependencies the local server resolves imports from. `mda dev`
// narrates every step and clears an existing `.mda/dev`; chat drops the
// summary and keeps the build, so dependencies and the threads of an earlier
// session survive.
func prepareDev(ctx context.Context, installation *Installation, project *Project, outDir string, opts DevOptions, narrate, clear bool) (devPrepared, error) {
	term := opts.Terminal
	out := term.Stderr
	mode := CompileRefresh
	if clear {
		mode = CompileFull
	}
	runtime, err := ResolveRuntime(installation, project)
	if err != nil {
		return devPrepared{}, err
	}
	summary, err := CompileDev(ctx, project, outDir, runtime, mode, opts.loopbackWebhooks(), CompileOptions{Stderr: out})
	if err != nil {
		if narrate {
			logStepFailed(out, "Could not compile the project")
		}
		return devPrepared{}, err
	}
	if narrate {
		logStep(out, fmt.Sprintf("Compiled %d file(s) → .mda/dev", len(summary.Copied)))
		reportCompileWarnings(out, summary)
	}

	projectEnv := opts.projectEnv(project)
	if err := stageDevEnvFile(projectEnv, outDir, summary.AssistantID, localDevPublicAPIURL(opts)); err != nil {
		return devPrepared{}, err
	}
	connectorRequirements, err := EmitConnectorRequirementsForEntries(ctx, project, outDir, summary.Connectors)
	if err != nil {
		return devPrepared{}, err
	}
	needsDeveloperPrincipal := connectorsNeedDeveloperPrincipal(connectorRequirements) || summary.Memory.UserEnabled()
	needsAPIKey := summary.Sandbox || needsDeveloperPrincipal
	if err := ensureDevLangsmithEnv(out, projectEnv, outDir); err != nil {
		return devPrepared{}, err
	}
	// Once at startup, not on watch rebuilds: a refused key would otherwise
	// only surface as sandbox or identity failures inside the running server.
	if needsAPIKey {
		if err := verifyStagedLangsmithAPIKey(ctx, projectEnv, outDir); err != nil {
			return devPrepared{}, err
		}
	}
	if err := ensureDevDeveloperPrincipal(ctx, outDir, needsDeveloperPrincipal); err != nil {
		return devPrepared{}, err
	}
	if err := ensureDevWorkspaceConnections(ctx, term, outDir, connectorRequirements); err != nil {
		return devPrepared{}, err
	}
	if err := ensureDevTracingProject(ctx, outDir, summary.AssistantID, true); err != nil {
		return devPrepared{}, err
	}
	if err := ensureDevSandboxRecipe(ctx, out, project, outDir, summary.AssistantID, opts.profileCredentials); err != nil {
		return devPrepared{}, err
	}
	// There is no sign-in prompt to fall back on, so say it at startup too.
	warnIfDevLangsmithAPIKeyMissing(out, outDir, needsAPIKey)
	if err := ensureDevHandoffSecret(outDir); err != nil {
		return devPrepared{}, err
	}
	injectedIngress, err := ensureDevIngressSecret(outDir)
	if err != nil {
		return devPrepared{}, err
	}
	injectedPublicAPI, err := ensureDevPublicAPIURL(outDir, opts)
	if err != nil {
		return devPrepared{}, err
	}
	if err := ensureDevAssistantID(project, outDir); err != nil {
		return devPrepared{}, err
	}

	if narrate {
		if err := reportProjectFeatures(out, project, opts.EnvFile, summary, !opts.NoSchedules); err != nil {
			return devPrepared{}, err
		}
		if injectedIngress {
			logInfo(out, fmt.Sprintf("Injected local %s (override in .env)", IngressSecretEnv))
		}
		if injectedPublicAPI {
			url := ParseEnvFile(filepath.Join(outDir, ".env"))[mdaPublicAPIURLEnv]
			logInfo(out, fmt.Sprintf("Injected local %s=%s (override in .env)", mdaPublicAPIURLEnv, url))
		}
	}

	// Init scaffolds only declare `managed-deepagents` at the project root.
	// Managed LangGraph deps live in the compiled build manifest (same as
	// deploy). Install/sync them into `.mda/dev` so the local server can
	// resolve imports without requiring authors to mirror the managed stack.
	// Python also stamps here so the first watch rebuild can skip a no-op
	// `uv sync` (startup `uv run` would sync again, but without a stamp).
	var installed depsInstall
	if project.Language == TypeScript {
		installed, err = installDevTypeScriptDeps(ctx, out, outDir)
	} else {
		installed, err = installDevPythonDeps(ctx, out, outDir)
	}
	if err != nil {
		return devPrepared{}, err
	}
	if installed == depsUpToDate && narrate {
		logInfo(out, "Managed dependencies in .mda/dev are up to date")
	}
	return devPrepared{summary: summary, needsDeveloperPrincipal: needsDeveloperPrincipal}, nil
}

// RunDev runs the dev command end to end: compile, then launch the dev
// server. Ctrl-C stops the server and ends the command successfully.
func RunDev(ctx context.Context, opts DevOptions) error {
	stopTermination := installTermination()
	defer stopTermination()
	installation, err := InstallationFromEnv()
	if err != nil {
		return err
	}
	project, err := opts.loadProject(installation)
	if err != nil {
		return err
	}
	outDir := devOutDir(project.Root)
	out := opts.Terminal.Stderr

	showWordmarkIntro(out)
	logInfo(out, fmt.Sprintf("Project: %s (%s)", project.Root, project.Language.Label()))
	if opts.EnvFile != "" {
		logInfo(out, "Env file: "+opts.EnvFile)
	}
	if opts.profileCredentials, err = applyDevCredentials(out, opts.projectEnv(project), opts.Auth); err != nil {
		return err
	}

	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	ctx = interrupt.ctx

	prepared, err := prepareDev(ctx, installation, project, outDir, opts, true, true)
	if err != nil {
		if interrupt.Requested() {
			return errCancelled
		}
		return err
	}
	summary := prepared.summary

	pickup := devEnvReloadPickup
	if opts.NoReload {
		pickup = "then restart `mda dev`. Runs fail until then."
	}
	staged := ParseEnvFile(filepath.Join(outDir, ".env"))
	if warning, missing := missingModelAPIKeyWarning(project, staged, opts.envHintPath(project), pickup); missing {
		logWarning(out, warning)
	}

	command, err := devCommand(project.Language, opts)
	if err != nil {
		return err
	}
	if opts.NoReload {
		outro(out, fmt.Sprintf("Starting LangGraph dev server (reload disabled)…\n  %s %s",
			command.Program, strings.Join(command.Args, " ")))
	} else {
		outro(out, fmt.Sprintf("Starting LangGraph dev server…\n  %s %s\n"+
			"Watching project root — code rebuilds on save; skills/instructions sync live.",
			command.Program, strings.Join(command.Args, " ")))
	}

	server, err := spawnLangGraphDev(command, project, outDir, opts)
	if err != nil {
		return err
	}
	// Whatever ends the command, the server does not outlive it.
	defer func() { _, _ = server.child.stop() }()
	var schedules *scheduleSync
	if !opts.NoSchedules {
		schedules = newScheduleSync(out, command.LocalAPIURL, outDir, summary.ScheduleCrons)
	}
	// Probes of the local server end with the command, not with Ctrl-C alone:
	// the loop below sees the interrupt through the child.
	finish := func(outcome childOutcome) error {
		handOverIfTerminating()
		return classifyLangGraphOutcome(outcome, server.stderr)
	}

	if opts.NoReload {
		// Nothing rebuilds, so schedules only need provisioning once.
		for schedules != nil && schedules.isPending() {
			outcome, err := server.child.poll(interrupt)
			if err != nil {
				return fmt.Errorf("failed to poll langgraph dev process: %w", err)
			}
			if outcome != nil {
				return finish(*outcome)
			}
			if err := schedules.tick(ctx); err != nil {
				return err
			}
			interrupt.Sleep(devProbeInterval)
		}
		outcome, err := server.child.wait(interrupt)
		if err != nil {
			return fmt.Errorf("failed while waiting for langgraph dev: %w", err)
		}
		return finish(outcome)
	}

	packageRoots, err := localPackageRoots(project)
	if err != nil {
		return err
	}
	watcher, err := startProjectWatcher(project.Root, packageRoots, opts.EnvFile)
	if err != nil {
		return err
	}
	defer watcher.close()
	session := &devWatchSession{
		ctx:          ctx,
		out:          out,
		opts:         opts,
		installation: installation,
		outDir:       outDir,
		features: devWatchFeatures{
			hasSkills:               summary.HasSkills,
			needsDeveloperPrincipal: prepared.needsDeveloperPrincipal,
			scheduleCrons:           summary.ScheduleCrons,
		},
		classify: watchClassifyContextFromAgentFile(project.AgentFile).withEnvFile(project.Root, opts.EnvFile),
	}
	session.hubFingerprint = hubInputsFingerprint(project.Root, session.classify)

	for {
		outcome, err := server.child.poll(interrupt)
		if err != nil {
			return fmt.Errorf("failed to poll langgraph dev process: %w", err)
		}
		if outcome != nil {
			return finish(*outcome)
		}
		if schedules != nil {
			if err := schedules.tick(ctx); err != nil {
				return err
			}
		}

		poll := watcher.recvTimeout(250 * time.Millisecond)
		if poll.kind == watchPollTimeout {
			continue
		}
		if poll.kind == watchPollDisconnected {
			break
		}
		action := classifyWatchPaths(poll.paths, session.classify)
		alsoEnv := batchIncludesEnvPath(poll.paths, session.classify)
		if action == watchIgnore && !alsoEnv {
			continue
		}
		restagedEnv := false
		neededDeveloperPrincipal := session.features.needsDeveloperPrincipal
		if action != watchIgnore {
			if err := session.apply(action); err != nil {
				// Keep serving the previous successful build.
				logError(out, fmt.Sprintf("%v\nCompile/sync failed — server still running previous build", err))
			} else {
				restagedEnv = action == watchEnvRestage
				if schedules != nil {
					schedules.rebuilt(session.features.scheduleCrons)
				}
				// A manifest edit can add or remove a local package.
				if roots, err := localPackageRoots(project); err == nil {
					if err := watcher.updateLocalPackages(roots); err != nil {
						logWarning(out, err.Error())
					}
				}
			}
		}
		// Env restage is orthogonal to hub/code actions; apply it even when a
		// stronger action won the coalesce (or when it is alone).
		if alsoEnv && action != watchEnvRestage {
			if err := session.apply(watchEnvRestage); err != nil {
				logError(out, fmt.Sprintf("%v\nEnv restage failed — server still running previous build", err))
			} else {
				restagedEnv = true
			}
		}
		// The running server needs the newly staged developer principal.
		gainedDeveloperPrincipal := !neededDeveloperPrincipal && session.features.needsDeveloperPrincipal
		graphsChanged := session.features.graphsChanged
		session.features.graphsChanged = false
		reason := ""
		switch {
		case gainedDeveloperPrincipal || restagedEnv:
			// Both CLIs inherit the loopback URL from the parent process.
			// Node's dotenv loader preserves that value across worker reloads,
			// so an env restage must replace the parent too.
			reason = "Restarting LangGraph server for updated .env"
		case graphsChanged:
			reason = "Restarting LangGraph server for updated graphs"
		}
		if reason != "" {
			logInfo(out, reason)
			// The respawn is the response either way, so its parting status is
			// moot.
			if _, err := server.child.stop(); err != nil {
				return fmt.Errorf("failed to stop langgraph dev: %w", err)
			}
			if server, err = spawnLangGraphDev(command, project, outDir, opts); err != nil {
				return err
			}
			if schedules != nil {
				schedules.restarted()
			}
		}
	}
	// Watcher disconnect: stop the child tree if it is still running.
	_, _ = server.child.stop()
	return nil
}

// classifyLangGraphOutcome reads how the server ended. A stop we sent is the
// user's Ctrl-C. Any status that arrives instead is the server's own verdict,
// reported as it stands, caused by the end of its stderr.
func classifyLangGraphOutcome(outcome childOutcome, stderr *stderrTail) error {
	if outcome.stopped || outcome.state == nil || outcome.state.Success() {
		return nil
	}
	reason := "langgraph dev was terminated by a signal"
	if code := outcome.state.ExitCode(); code >= 0 {
		reason = fmt.Sprintf("langgraph dev exited with status %d", code)
	}
	return childFailed(stderr.finish(), reason)
}

// devWatchFeatures is what the last successful build produced that decides
// how the next change is applied.
type devWatchFeatures struct {
	hasSkills               bool
	needsDeveloperPrincipal bool
	// scheduleCrons is what the last successful compile produced from
	// `schedules/`.
	scheduleCrons ScheduleCrons
	// graphsChanged is set when a rebuild added or removed a graph, which
	// `langgraph dev` only reads at startup.
	graphsChanged bool
}

// devWatchSession is the state the watch loop carries between changes.
type devWatchSession struct {
	ctx            context.Context
	out            io.Writer
	opts           DevOptions
	installation   *Installation
	outDir         string
	features       devWatchFeatures
	classify       watchClassifyContext
	hubFingerprint string
}

// langgraphGraphKeys is the graph keys in a `langgraph.json` manifest.
func langgraphGraphKeys(manifest []byte) []string {
	var parsed struct {
		Graphs map[string]json.RawMessage `json:"graphs"`
	}
	if len(manifest) == 0 || json.Unmarshal(manifest, &parsed) != nil {
		return nil
	}
	keys := make([]string, 0, len(parsed.Graphs))
	for key := range parsed.Graphs {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// apply applies a classified watch action. Compile failures propagate so the
// caller can keep the previous build running.
func (s *devWatchSession) apply(action watchAction) error {
	switch action {
	case watchEnvRestage:
		return s.restageEnv()
	case watchHubSync, watchHubSyncReload:
		return s.syncHub(action)
	case watchRecompile:
		return s.recompile()
	}
	return nil
}

func (s *devWatchSession) restageEnv() error {
	out, opts, outDir := s.out, s.opts, s.outDir
	project, err := opts.loadProject(s.installation)
	if err != nil {
		return err
	}
	assistantID, err := AgentAssistantID(project)
	if err != nil {
		return err
	}
	projectEnv := opts.projectEnv(project)
	if err := stageDevEnvFile(projectEnv, outDir, assistantID, localDevPublicAPIURL(opts)); err != nil {
		return err
	}
	usesSandbox, err := ProjectUsesSandbox(project)
	if err != nil {
		return err
	}
	needsAPIKey := usesSandbox || s.features.needsDeveloperPrincipal
	if err := ensureDevLangsmithEnv(out, projectEnv, outDir); err != nil {
		return err
	}
	warnIfDevLangsmithAPIKeyMissing(out, outDir, needsAPIKey)
	staged := ParseEnvFile(filepath.Join(outDir, ".env"))
	if warning, missing := missingModelAPIKeyWarning(project, staged, opts.envHintPath(project), devEnvReloadPickup); missing {
		logWarning(out, warning)
	}
	if err := ensureDevDeveloperPrincipal(s.ctx, outDir, s.features.needsDeveloperPrincipal); err != nil {
		return err
	}
	if err := ensureDevTracingProject(s.ctx, outDir, assistantID, false); err != nil {
		return err
	}
	if err := ensureDevSandboxRecipe(s.ctx, out, project, outDir, assistantID, opts.profileCredentials); err != nil {
		return err
	}
	shown := projectEnv
	if rel, err := filepath.Rel(project.Root, projectEnv); err == nil && filepath.IsLocal(rel) {
		shown = rel
	}
	logInfo(out, fmt.Sprintf("Restaged %s → .mda/dev", shown))
	return nil
}

func (s *devWatchSession) syncHub(action watchAction) error {
	project, err := s.opts.loadProject(s.installation)
	if err != nil {
		return err
	}
	s.classify = watchClassifyContextFromAgentFile(project.AgentFile).withEnvFile(project.Root, s.opts.EnvFile)
	next := hubInputsFingerprint(project.Root, s.classify)
	if next == s.hubFingerprint {
		// Spurious watcher noise with unchanged hub inputs — do nothing.
		return nil
	}
	memory, err := ResolveMemory(project)
	if err != nil {
		return err
	}
	hub, err := EnsureLocalContextHub(project, memory.AgentEnabled())
	if err != nil {
		return err
	}
	if hub.HasSkills != s.features.hasSkills {
		// `hasSkills` is baked into the generated entry — escalate.
		s.features.hasSkills = hub.HasSkills
		return s.recompile()
	}
	s.hubFingerprint = next
	logInfo(s.out, "Synced instructions/skills → .mda/__contexthub__")
	if action == watchHubSyncReload {
		return PokeDevReloadSignal(s.outDir, project.Language)
	}
	return nil
}

func (s *devWatchSession) recompile() error {
	ctx, out, opts, outDir := s.ctx, s.out, s.opts, s.outDir
	logInfo(out, "Rebuilding…")
	project, err := opts.loadProject(s.installation)
	if err != nil {
		return err
	}
	s.classify = watchClassifyContextFromAgentFile(project.AgentFile).withEnvFile(project.Root, opts.EnvFile)
	// Capture pre-refresh langgraph.json so TypeScript can suppress a chokidar
	// restart while npm install mutates node_modules.
	langgraphPath := filepath.Join(outDir, "langgraph.json")
	priorLanggraph, priorErr := os.ReadFile(langgraphPath)
	hasPrior := priorErr == nil
	var priorMtime time.Time
	if info, err := os.Stat(langgraphPath); err == nil {
		priorMtime = info.ModTime()
	}
	runtime, err := ResolveRuntime(s.installation, project)
	if err != nil {
		return err
	}
	summary, err := CompileDev(ctx, project, outDir, runtime, CompileRefresh, opts.loopbackWebhooks(), CompileOptions{Stderr: out})
	if err != nil {
		return err
	}
	reportCompileWarnings(out, summary)
	s.features.hasSkills = summary.HasSkills
	s.features.scheduleCrons = summary.ScheduleCrons
	s.hubFingerprint = hubInputsFingerprint(project.Root, s.classify)
	// `langgraph dev` reads its graphs only at startup, so a new or removed
	// async subagent graph needs a restart.
	current, _ := os.ReadFile(langgraphPath)
	s.features.graphsChanged = !slices.Equal(langgraphGraphKeys(priorLanggraph), langgraphGraphKeys(current))

	// TypeScript: if deps are stale, stash the freshly written langgraph.json
	// and restore the previous one immediately so chokidar does not restart
	// into a mutating node_modules tree.
	var pendingLanggraph []byte
	hasPending := false
	if project.Language == TypeScript {
		stale, err := typeScriptDepsStale(outDir)
		if err != nil {
			return err
		}
		if stale {
			pendingLanggraph, err = os.ReadFile(langgraphPath)
			hasPending = err == nil
			if hasPrior {
				if err := restoreLanggraphJSON(langgraphPath, priorLanggraph, priorMtime); err != nil {
					return err
				}
			}
		}
	}

	projectEnv := opts.projectEnv(project)
	if err := stageDevEnvFile(projectEnv, outDir, summary.AssistantID, localDevPublicAPIURL(opts)); err != nil {
		return err
	}
	connectorRequirements, err := EmitConnectorRequirementsForEntries(ctx, project, outDir, summary.Connectors)
	if err != nil {
		return err
	}
	s.features.needsDeveloperPrincipal = summary.Memory.UserEnabled() || connectorsNeedDeveloperPrincipal(connectorRequirements)
	needsAPIKey := summary.Sandbox || s.features.needsDeveloperPrincipal
	if err := ensureDevLangsmithEnv(out, projectEnv, outDir); err != nil {
		return err
	}
	warnIfDevLangsmithAPIKeyMissing(out, outDir, needsAPIKey)
	if err := ensureDevDeveloperPrincipal(ctx, outDir, s.features.needsDeveloperPrincipal); err != nil {
		return err
	}
	if err := ensureDevWorkspaceConnections(ctx, opts.Terminal, outDir, connectorRequirements); err != nil {
		return err
	}
	if err := ensureDevTracingProject(ctx, outDir, summary.AssistantID, false); err != nil {
		return err
	}
	if err := ensureDevSandboxRecipe(ctx, out, project, outDir, summary.AssistantID, opts.profileCredentials); err != nil {
		return err
	}
	if err := ensureDevHandoffSecret(outDir); err != nil {
		return err
	}
	if _, err := ensureDevIngressSecret(outDir); err != nil {
		return err
	}
	if _, err := ensureDevPublicAPIURL(outDir, opts); err != nil {
		return err
	}
	if err := ensureDevAssistantID(project, outDir); err != nil {
		return err
	}
	if project.Language == TypeScript {
		installed, err := installDevTypeScriptDeps(ctx, out, outDir)
		if err != nil {
			return err
		}
		if hasPending {
			if err := os.WriteFile(langgraphPath, pendingLanggraph, 0o644); err != nil {
				return fmt.Errorf("failed to write %s: %w", langgraphPath, err)
			}
		}
		// Poke after install so a premature tsx restart (from source copies)
		// re-imports once deps are ready.
		if installed == depsInstalled || hasPending {
			if err := PokeDevReloadSignal(outDir, TypeScript); err != nil {
				return err
			}
		}
	} else {
		// Sync before poke: watchfiles may reload during refresh while
		// site-packages is still stale.
		installed, err := installDevPythonDeps(ctx, out, outDir)
		if err != nil {
			return err
		}
		if installed == depsInstalled {
			if err := PokeDevReloadSignal(outDir, Python); err != nil {
				return err
			}
		}
	}
	logInfo(out, fmt.Sprintf("Rebuilt %d file(s) → .mda/dev", len(summary.Copied)))
	return nil
}

// depsInstall is the outcome of installing managed deps into `.mda/dev`.
type depsInstall int

const (
	depsSkippedNoPackage depsInstall = iota
	depsUpToDate
	depsInstalled
)

// reportCompileWarnings surfaces compile advisories.
func reportCompileWarnings(out io.Writer, summary *CompileSummary) {
	for _, warning := range summary.Warnings {
		logWarning(out, warning)
	}
}

// reportProjectFeatures prints the omit-when-absent feature summary for a
// compiled project.
func reportProjectFeatures(out io.Writer, project *Project, envFile string, summary *CompileSummary, provisionSchedules bool) error {
	needsPublicURL, err := ProjectNeedsEventsPublicURL(project)
	if err != nil {
		return err
	}
	publicURL := readDevPublicAPIURL(project, envFile)
	for _, line := range featureSummaryLines(project, summary, connectorSummaryLabels(summary.Connectors), &publicURL, needsPublicURL, provisionSchedules) {
		logInfo(out, line)
	}
	return nil
}

// featureSummaryLines formats the feature lines shown after a successful
// compile.
func featureSummaryLines(project *Project, summary *CompileSummary, connectorLabels []string, publicURL *publicAPIURL, needsPublicURL, provisionSchedules bool) []string {
	lines := []string{fmt.Sprintf("Agent          %s (%s)", summary.AssistantID, project.AgentFile)}
	lines = append(lines, formatIdentityLines(summary.Identity)...)
	lines = append(lines, formatMemoryLine(summary.Memory))
	if connectors, ok := formatConnectorsLine(connectorLabels); ok {
		lines = append(lines, connectors)
	}
	if schedules, ok := formatSchedulesLine(summary.ScheduleCrons, provisionSchedules); ok {
		lines = append(lines, schedules)
	}
	if summary.Sandbox {
		lines = append(lines, "Sandbox        LangSmith (provisioned on first use)")
	}
	if summary.HasSkills {
		lines = append(lines, "Skills         synced from skills/")
	}
	lines = append(lines, channelDevNotes(summary.ChannelProviders)...)
	if line, ok := formatPublicURLLine(publicURL, needsPublicURL); ok {
		lines = append(lines, line)
	}
	return append(lines, "Context        .mda/__contexthub__ (local mock)")
}

// channelDevNotes is what `mda dev` says about channels that only work once
// deployed, one summary line each (deploy/channel_setup.rs dev_notes).
func channelDevNotes(providers []string) []string {
	var notes []string
	if slices.Contains(providers, githubAppProvider) {
		notes = append(notes, "GitHub         not available in dev · deploy to receive GitHub events")
	}
	if slices.Contains(providers, linearAppProvider) {
		notes = append(notes, "Linear         not available in dev · deploy to receive Linear events")
	}
	return notes
}

// formatMemoryLine names the declared memory scope and file. Never memory
// contents: hot memory is model-visible customer content and has no place in
// CLI output.
func formatMemoryLine(memory MemoryDecision) string {
	if memory.Declared == nil {
		return "Memory         off — no memory declaration"
	}
	var layers []string
	for _, layer := range []struct {
		name    string
		enabled bool
	}{
		{"agent", memory.Declared.Scope.Agent},
		{"assistant", memory.AssistantEnabled()},
		{"user", memory.Declared.Scope.User},
	} {
		if layer.enabled {
			layers = append(layers, layer.name)
		}
	}
	scope := "none"
	if len(layers) > 0 {
		scope = strings.Join(layers, ", ")
	}
	return fmt.Sprintf("Memory         %s\n│                 %s", scope, memory.Declared.Path)
}

func formatIdentityLines(identity *IdentitySummary) []string {
	if identity == nil {
		return []string{"Identity       none — no managed auth"}
	}
	lines := []string{"Identity       " + identity.Path}
	if identity.Auth != IdentityAuthUnknown {
		lines = append(lines, "│                 auth="+identity.Auth.Label())
	}
	if identity.Scope != nil {
		lines = append(lines, "│                 credentials="+identity.Scope.Credentials)
	}
	// One log entry so the Studio hint does not get its own bullet.
	lines = append(lines, "│                 local Studio uses MDA_LOCAL_DEV")
	return []string{strings.Join(lines, "\n")}
}

// connectorSummaryLabels labels each connector by its file stem
// (`tools/mcp.ts` → `mcp`).
func connectorSummaryLabels(connectors []string) []string {
	labels := make([]string, 0, len(connectors))
	for _, path := range connectors {
		base := filepath.Base(filepath.FromSlash(path))
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem == "" || stem == "." {
			stem = "connector"
		}
		labels = append(labels, stem)
	}
	slices.Sort(labels)
	return labels
}

func formatConnectorsLine(labels []string) (string, bool) {
	if len(labels) == 0 {
		return "", false
	}
	return "Connectors     " + strings.Join(labels, ", "), true
}

func formatPublicURLLine(url *publicAPIURL, needsPublicURL bool) (string, bool) {
	switch {
	case url != nil && url.Kind == publicAPIURLHTTPS:
		return "Public URL     " + url.URL, true
	case url != nil && url.Kind == publicAPIURLNotHTTPS && needsPublicURL:
		return fmt.Sprintf("Public URL     %s (must be https:// for Slack/GitHub Events)", url.URL), true
	case (url == nil || url.Kind == publicAPIURLMissing) && needsPublicURL:
		return fmt.Sprintf("Public URL     not set — Events connectors need %s=https://…", mdaPublicAPIURLEnv), true
	}
	return "", false
}

// readDevPublicAPIURL resolves MDA_PUBLIC_API_URL from the project env the
// same way Slack soft-skip does.
func readDevPublicAPIURL(project *Project, envFile string) publicAPIURL {
	var envVars map[string]string
	if envFile != "" {
		envVars = ParseEnvFile(envFile)
	} else {
		envVars = ParseEnvFile(filepath.Join(project.Root, ".env"))
		if len(envVars) == 0 {
			envVars = ParseEnvFile(filepath.Join(project.Root, ".env.local"))
		}
	}
	if value, ok := processEnvValue(mdaPublicAPIURLEnv); ok {
		envVars[mdaPublicAPIURLEnv] = value
	}
	return resolveHTTPSPublicAPIURL(envVars)
}

// formatSchedulesLine names each compiled schedule with its cron expression,
// and says when they will not run locally.
func formatSchedulesLine(crons ScheduleCrons, provisioned bool) (string, bool) {
	if len(crons) == 0 {
		return "", false
	}
	var parts []string
	for _, name := range crons.Names() {
		cron, ok := crons[name].str("schedule")
		if !ok {
			cron = "?"
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", name, cron))
	}
	state := ""
	if !provisioned {
		state = "\n│                 not provisioned locally (--no-schedules)"
	}
	return "Schedules      " + strings.Join(parts, ", ") + state, true
}

func depsStampMatches(outDir, fingerprint string) bool {
	stamp, err := os.ReadFile(filepath.Join(outDir, depsStamp))
	return err == nil && strings.TrimSpace(string(stamp)) == fingerprint
}

// typeScriptDepsStale reports whether the TypeScript build's install stamp is
// behind the current manifests.
func typeScriptDepsStale(outDir string) (bool, error) {
	if !isRegularFile(filepath.Join(outDir, "package.json")) {
		return false, nil
	}
	fingerprint, err := typeScriptDepsFingerprint(outDir)
	if err != nil {
		return false, err
	}
	return !(isDirectory(filepath.Join(outDir, "node_modules")) && depsStampMatches(outDir, fingerprint)), nil
}

func restoreLanggraphJSON(path string, prior []byte, priorMtime time.Time) error {
	if err := os.WriteFile(path, prior, 0o644); err != nil {
		return fmt.Errorf("failed to restore %s: %w", path, err)
	}
	if !priorMtime.IsZero() {
		if err := os.Chtimes(path, priorMtime, priorMtime); err != nil {
			return fmt.Errorf("failed to restore mtime for %s: %w", path, err)
		}
	}
	return nil
}

// stampInstalledDeps records the post-install fingerprint and reports the
// install. The log line is durable where a spinner frame is easy to miss
// (piped output, tests).
func stampInstalledDeps(out io.Writer, outDir, message string, fingerprint func(string) (string, error)) (depsInstall, error) {
	stamp, err := fingerprint(outDir)
	if err != nil {
		return depsSkippedNoPackage, err
	}
	if err := writeDepsStamp(outDir, stamp); err != nil {
		return depsSkippedNoPackage, err
	}
	logStep(out, message)
	logInfo(out, message)
	return depsInstalled, nil
}

// installDevTypeScriptDeps installs the compiled TypeScript build's
// dependency stack into `.mda/dev`.
//
// Cold start (no `node_modules`) uses `npm ci` to match deploy. Watch
// rebuilds with an existing tree use `npm install` so a live LangGraph worker
// is not racing an emptied `node_modules` (`npm ci` deletes the tree first).
// It skips the install when `node_modules` already matches the current
// `package.json` + `package-lock.json` fingerprint.
func installDevTypeScriptDeps(ctx context.Context, out io.Writer, outDir string) (depsInstall, error) {
	if !isRegularFile(filepath.Join(outDir, "package.json")) {
		return depsSkippedNoPackage, nil
	}
	fingerprint, err := typeScriptDepsFingerprint(outDir)
	if err != nil {
		return depsSkippedNoPackage, err
	}
	hasModules := isDirectory(filepath.Join(outDir, "node_modules"))
	if hasModules && depsStampMatches(outDir, fingerprint) {
		return depsUpToDate, nil
	}
	const installed = "Installed managed dependencies into .mda/dev"
	failed := func() { logStepFailed(out, "Could not install managed dependencies") }
	install := func() (childOutput, error) {
		output, err := childOutputOf(ctx, outDir, nil, npmProgram(), "install", "--omit=dev")
		if err != nil {
			return output, fmt.Errorf("failed to run npm install in .mda/dev: %w", err)
		}
		return output, nil
	}

	// Prefer non-destructive install when a tree already exists (watch reload).
	if hasModules {
		output, err := install()
		if err != nil {
			return depsSkippedNoPackage, err
		}
		if output.success() {
			return stampInstalledDeps(out, outDir, installed, typeScriptDepsFingerprint)
		}
		failed()
		return depsSkippedNoPackage, fmt.Errorf("failed to install managed dependencies in .mda/dev\nnpm install:\n%s", lossyUTF8(output.stderr))
	}

	ci, err := childOutputOf(ctx, outDir, nil, npmProgram(), "ci", "--omit=dev")
	if err != nil {
		return depsSkippedNoPackage, fmt.Errorf("failed to run npm ci in .mda/dev: %w", err)
	}
	if ci.success() {
		return stampInstalledDeps(out, outDir, installed, func(string) (string, error) { return fingerprint, nil })
	}
	// Fall back when the lockfile is unusable (rare locally after a partial
	// compile). `npm ci` comes first so cold start matches the deploy path.
	fallback, err := install()
	if err != nil {
		return depsSkippedNoPackage, err
	}
	if fallback.success() {
		// Regenerated lockfile — stamp the post-install fingerprint.
		return stampInstalledDeps(out, outDir, installed, typeScriptDepsFingerprint)
	}
	failed()
	return depsSkippedNoPackage, fmt.Errorf("failed to install managed dependencies in .mda/dev\nnpm ci:\n%s\nnpm install:\n%s",
		lossyUTF8(ci.stderr), lossyUTF8(fallback.stderr))
}

// installDevPythonDeps syncs the compiled Python build's dependency stack
// into `.mda/dev/.venv`.
//
// Startup uses `uv run`, which syncs once before launching LangGraph. Watch
// rebuilds must sync explicitly: the long-lived `uv run` process does not
// re-resolve when `pyproject.toml` changes under it. It skips the sync when
// `.venv` already matches the current `pyproject.toml` + `uv.lock`
// fingerprint.
func installDevPythonDeps(ctx context.Context, out io.Writer, outDir string) (depsInstall, error) {
	if !isRegularFile(filepath.Join(outDir, "pyproject.toml")) {
		return depsSkippedNoPackage, nil
	}
	fingerprint, err := pythonDepsFingerprint(outDir)
	if err != nil {
		return depsSkippedNoPackage, err
	}
	if isDirectory(filepath.Join(outDir, ".venv")) && depsStampMatches(outDir, fingerprint) {
		return depsUpToDate, nil
	}
	output, err := childOutputOf(ctx, outDir, nil, "uv", "sync")
	if err != nil {
		return depsSkippedNoPackage, fmt.Errorf("failed to run uv sync in .mda/dev: %w", err)
	}
	if output.success() {
		// The lockfile may be created or updated by the sync — stamp the
		// post-sync state.
		return stampInstalledDeps(out, outDir, "Synced Python dependencies into .mda/dev", pythonDepsFingerprint)
	}
	logStepFailed(out, "Could not sync Python dependencies")
	return depsSkippedNoPackage, fmt.Errorf("failed to sync Python dependencies in .mda/dev\n%s", lossyUTF8(output.stderr))
}

func lossyUTF8(raw []byte) string {
	return string(bytes.ToValidUTF8(raw, []byte("�")))
}

// typeScriptDepsFingerprint is the fingerprint of the TypeScript build
// manifests that drive `npm ci`.
func typeScriptDepsFingerprint(outDir string) (string, error) {
	return hashDepManifests(outDir, []string{"package.json", "package-lock.json"})
}

// localPackageRoots is the source directories of the local packages `mda dev`
// watches besides the root.
func localPackageRoots(project *Project) ([]string, error) {
	packages, err := FindLocalPackages(project)
	if err != nil {
		return nil, err
	}
	roots := make([]string, 0, len(packages))
	for _, pkg := range packages {
		roots = append(roots, pkg.Source)
	}
	return roots, nil
}

// pythonDepsFingerprint is the fingerprint of the Python build manifests that
// drive `uv sync`.
func pythonDepsFingerprint(outDir string) (string, error) {
	names := append([]string{"pyproject.toml", "uv.lock"}, vendoredManifests(outDir, "pyproject.toml")...)
	return hashDepManifests(outDir, names)
}

// hashDepManifests hashes the named manifests under outDir, a missing one as
// empty. The value is only compared with an earlier one of its own, so it
// need not match the Rust CLI's.
func hashDepManifests(outDir string, names []string) (string, error) {
	hasher := sha256.New()
	for _, name := range names {
		path := filepath.Join(outDir, filepath.FromSlash(name))
		var contents []byte
		if isRegularFile(path) {
			var err error
			if contents, err = os.ReadFile(path); err != nil {
				return "", fmt.Errorf("failed to read %s: %w", path, err)
			}
		}
		fmt.Fprintf(hasher, "%d:%s\x00%d:", len(name), filepath.ToSlash(name), len(contents))
		hasher.Write(contents)
	}
	return hex.EncodeToString(hasher.Sum(nil))[:16], nil
}

func writeDepsStamp(outDir, fingerprint string) error {
	if err := os.WriteFile(filepath.Join(outDir, depsStamp), []byte(fingerprint+"\n"), 0o644); err != nil {
		return fmt.Errorf("failed to write %s in %s: %w", depsStamp, outDir, err)
	}
	return nil
}

// devDeploymentName is a stable, private namespace for one LangSmith
// credential and local deployment.
//
// The credential belongs in the hash because Host scopes snapshot listing to
// the workspace while cleanup deletes every other snapshot under this prefix:
// two developers sharing a workspace and a project path would otherwise
// delete each other's baked recipe on every `mda dev`. The trade-off is that
// rotating the key (or renaming the assistant) leaves the previous
// namespace's one snapshot behind.
func devDeploymentName(apiKey string, project *Project, assistantID string) string {
	hasher := sha256.New()
	hasher.Write([]byte(apiKey))
	hasher.Write([]byte{0})
	hasher.Write([]byte(project.Root))
	hasher.Write([]byte{0})
	hasher.Write([]byte(assistantID))
	return "dev-" + hex.EncodeToString(hasher.Sum(nil)[:8])
}

// errDevStartInterrupted is a dev server start the user stopped.
var errDevStartInterrupted = errors.New("interrupted")
