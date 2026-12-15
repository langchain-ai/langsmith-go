package mda

// Port of the server half of crates/mda/src/dev/mod.rs: the `langgraph dev`
// command line and environment, and the server `mda chat` starts for a
// session.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

const (
	// devServerLog is where an auto-started dev server's output goes,
	// relative to `.mda`.
	devServerLog = "dev-server.log"
	// devStartTimeout is how long an auto-started dev server gets to answer.
	// A project's first run also downloads the language's LangGraph CLI, so
	// this is a startup budget rather than a request timeout.
	devStartTimeout = 180 * time.Second
	// devProbeInterval is how often a starting dev server is probed.
	devProbeInterval = 250 * time.Millisecond
	// devLogTailLines is how much of the log an error quotes when the server
	// never came up.
	devLogTailLines = 20
	// defaultDevPort is the LangGraph CLI default bind port.
	defaultDevPort = 2024
	// devStderrTailBytes is how much of the server's stderr a crash reports.
	devStderrTailBytes = 32 << 10
)

// DevCommand is a resolved dev-server invocation: the program to launch and
// its arguments.
type DevCommand struct {
	Program string
	Args    []string
	// LocalAPIURL is the local origin derived from the same host and port as
	// the server arguments.
	LocalAPIURL string
}

// localDevPublicAPIURL is the local origin for channel/connector HTTP under
// `mda dev`.
//
// It uses `localhost` (not `127.0.0.1`) when the server binds a wildcard or
// the default host: on macOS the LangGraph Node CLI often listens on `[::1]`
// while another local stack already owns `127.0.0.1:2024`, so an IPv4 URL can
// hit the wrong process. Explicit --hostname values are kept as-is; bare IPv6
// literals are bracketed so `http://[::1]:2024` is a valid origin.
func localDevPublicAPIURL(opts DevOptions) string {
	port := uint16(defaultDevPort)
	if opts.Port != nil {
		port = *opts.Port
	}
	host := "localhost"
	if opts.Hostname != nil {
		switch trimmed := strings.TrimSpace(*opts.Hostname); trimmed {
		case "0.0.0.0", "::", "":
		default:
			host = trimmed
		}
	}
	return formatDevHTTPOrigin(host, port)
}

// formatDevHTTPOrigin builds `http://host:port`, bracketing bare IPv6
// literals.
func formatDevHTTPOrigin(host string, port uint16) string {
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		return fmt.Sprintf("http://[%s]:%d", host, port)
	}
	return fmt.Sprintf("http://%s:%d", host, port)
}

// devCommand builds the language-specific dev-server invocation, threading
// through --port / --hostname / --no-browser / --no-reload / --tunnel.
//
// TypeScript graphs run on `npx @langchain/langgraph-cli@<pin> dev`; Python
// graphs run on `uv run --with langgraph-cli[inmem] langgraph dev`, pinned to
// the same `langgraph-api` release deploy uses so crons and runs behave alike.
// Both read `langgraph.json` from the working directory (the compiled
// `.mda/dev`) and accept the same flag set.
func devCommand(language Language, opts DevOptions) (DevCommand, error) {
	program := "npx"
	args := []string{"--yes", typeScriptDevServerPackage(), "dev"}
	if language == Python {
		program = "uv"
		var err error
		if args, err = pythonDevServerArgs(); err != nil {
			return DevCommand{}, err
		}
	}
	if opts.Port != nil {
		args = append(args, "--port", strconv.Itoa(int(*opts.Port)))
	}
	if opts.Hostname != nil {
		args = append(args, "--host", *opts.Hostname)
	}
	if opts.NoBrowser {
		args = append(args, "--no-browser")
	}
	if opts.NoReload {
		args = append(args, "--no-reload")
	}
	if opts.Tunnel {
		args = append(args, "--tunnel")
	}
	return DevCommand{Program: program, Args: args, LocalAPIURL: localDevPublicAPIURL(opts)}, nil
}

func typeScriptDevServerPackage() string {
	dep := typescriptLocalDev[0]
	return dep.Name + "@" + dep.Version
}

func pythonDevServerRequirement() string {
	dep := pythonLocalDev[0]
	return dep.Name + dep.Version
}

// pythonDevServerArgs pins the Agent Server to the deploy release. Explicit
// pins keep the staged project resolution and `uv.lock` untouched, even for
// pre-releases. The `inmem` extra brings the Go core that `langgraph dev`
// runs on from 0.19. The core is pinned too, because uv rejects a pre-release
// of a transitive dependency.
func pythonDevServerArgs() ([]string, error) {
	version, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return nil, err
	}
	return []string{
		"run",
		"--with", pythonDevServerRequirement(),
		"--with", "langgraph-api[inmem]==" + version,
		"--with", "langgraph-api-core-bin==" + version,
		"--with", "langgraph-runtime-inmem==" + LanggraphRuntimeInmemVersion,
		"langgraph", "dev",
	}, nil
}

// nodeOptionsWithPreserveSymlinks appends `--preserve-symlinks` to any
// existing NODE_OPTIONS, deduping so the flag is never added twice.
func nodeOptionsWithPreserveSymlinks(existing string, set bool) string {
	const flag = "--preserve-symlinks"
	switch {
	case set && strings.Contains(" "+strings.Join(strings.Fields(existing), " ")+" ", " "+flag+" "):
		return existing
	case set && strings.TrimSpace(existing) != "":
		return existing + " " + flag
	}
	return flag
}

// devSpawnError turns a failure to spawn the dev server into an actionable
// error, pointing the developer at the install step for their language's
// LangGraph CLI.
func devSpawnError(language Language, program string, err error) error {
	if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		if language == Python {
			return errors.New("could not find `uv`. Install uv to let `mda dev` resolve the Python LangGraph dev server (`langgraph-cli[inmem]`) from the compiled build")
		}
		return errors.New("could not find `npx`. Install Node.js (which bundles npx) to run the LangGraph dev server")
	}
	return fmt.Errorf("failed to launch `%s`: %w", program, err)
}

func devJobsPerWorker(staged map[string]string, processValue string, processSet bool) (uint64, bool, error) {
	value := ""
	if processSet && strings.TrimSpace(processValue) != "" {
		value = processValue
	} else if fromStaged, ok := staged["N_JOBS_PER_WORKER"]; ok {
		value = fromStaged
	}
	if strings.TrimSpace(value) == "" {
		return 0, false, nil
	}
	jobs, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return 0, false, errors.New("N_JOBS_PER_WORKER must be a non-negative integer: invalid digit found in string")
	}
	return jobs, true, nil
}

// envList is a process environment under construction.
type envList []string

func (e *envList) set(key, value string) {
	e.remove(key)
	*e = append(*e, key+"="+value)
}

func (e *envList) remove(key string) {
	kept := (*e)[:0]
	for _, kv := range *e {
		if name, _, _ := strings.Cut(kv, "="); name != key {
			kept = append(kept, kv)
		}
	}
	*e = kept
}

// applyStagedLangsmithEnv injects the staged LangSmith API key and endpoint
// into `langgraph dev` when this process does not already define them.
//
// Project selection stays in staged `.env` so LangGraph can apply edits when
// it restarts workers without an immutable process value overriding them.
func applyStagedLangsmithEnv(env *envList, outDir string) {
	staged := ParseEnvFile(filepath.Join(outDir, ".env"))
	env.remove(agentEnvironmentEnv)
	if _, ok := envFileValue(staged, agentIDEnv); ok {
		env.set(agentEnvironmentEnv, "local")
		env.remove(langsmithProjectEnv)
		env.remove(langchainProjectEnv)
	}
	for _, key := range devLangsmithServerEnvKeys {
		if _, processSet := processEnvValue(key); processSet && key != mdaAgentAuthPrincipalIDEnv {
			continue
		}
		if value, ok := envFileValue(staged, key); ok {
			env.set(key, value)
		}
	}
}

// applyStagedPublicAPIURL mirrors staged MDA_PUBLIC_API_URL into the child
// when the process omits it.
func applyStagedPublicAPIURL(env *envList, outDir string) {
	if _, processSet := processEnvValue(mdaPublicAPIURLEnv); processSet {
		return
	}
	if value, ok := envFileValue(ParseEnvFile(filepath.Join(outDir, ".env")), mdaPublicAPIURLEnv); ok {
		env.set(mdaPublicAPIURLEnv, value)
	}
}

// devProgram is the executable for a dev command's program. `npx` is npx.cmd
// on Windows, which a bare name does not find.
func devProgram(program string) string {
	if program == "npx" {
		return npxProgram()
	}
	return program
}

// langgraphDevProcess is the language-matching LangGraph CLI against
// `.mda/dev`, not yet started.
func langgraphDevProcess(command DevCommand, project *Project, outDir string, opts DevOptions) (*exec.Cmd, error) {
	// LangGraph also loads staged `.env` via `langgraph.json` `"env": ".env"`,
	// but TypeScript workers have been observed without those vars, so the
	// LangSmith API key and endpoint are mirrored as well.
	args := append([]string{}, command.Args...)
	staged := ParseEnvFile(filepath.Join(outDir, ".env"))
	processJobs, processSet := os.LookupEnv("N_JOBS_PER_WORKER")
	jobs, ok, err := devJobsPerWorker(staged, processJobs, processSet)
	if err != nil {
		return nil, err
	}
	if ok {
		args = append(args, "--n-jobs-per-worker", strconv.FormatUint(jobs, 10))
	}
	env := envList(os.Environ())
	applyStagedLangsmithEnv(&env, outDir)
	applyStagedPublicAPIURL(&env, outDir)
	loopback, err := ensureDevLoopbackAPIURL(outDir, command.LocalAPIURL)
	if err != nil {
		return nil, err
	}
	env.set(mdaChannelAPIURLEnv, loopback)
	// A legacy `--gateway` scaffold documents a blank LANGSMITH_GATEWAY_API_KEY
	// for its constructed model clients. The Rust CLI fills that line in the
	// env file; here the alias is given to the server process instead.
	if apiKey, hasKey := processEnvValue(APIKeyEnv); hasKey {
		source := ParseEnvFile(opts.projectEnv(project))
		if value, documented := source[legacyGatewayAPIKeyEnv]; documented && strings.TrimSpace(value) == "" {
			if _, set := processEnvValue(legacyGatewayAPIKeyEnv); !set {
				env.set(legacyGatewayAPIKeyEnv, apiKey)
			}
		}
	}

	// Opt the managed auth runtime into local-dev identity: Studio and bare
	// API clients can exercise `trusted_backend` without injecting ingress
	// headers. Deploy never sets this.
	env.set("MDA_LOCAL_DEV", "1")

	// For TypeScript projects, run Node with `--preserve-symlinks` so a
	// symlinked / `file:`-linked `managed-deepagents` (local SDK development
	// or `npm link`) resolves its `deepagents` peer from the project's
	// `node_modules`. Without it, Node canonicalizes the runtime to the SDK's
	// real path (outside the project) and fails to find `deepagents`. A
	// normally installed, hoisted `managed-deepagents` is unaffected.
	if project.Language == TypeScript {
		existing, set := os.LookupEnv("NODE_OPTIONS")
		env.set("NODE_OPTIONS", nodeOptionsWithPreserveSymlinks(existing, set))
	}

	server := exec.Command(devProgram(command.Program), args...)
	server.Dir = outDir
	server.Env = env
	return server, nil
}

// langGraphDev is the foreground LangGraph dev server and its stderr.
type langGraphDev struct {
	child  *ownedChild
	stderr *stderrTail
}

// spawnLangGraphDev starts the dev server in the foreground. Its stderr still
// reaches the terminal, and its end is kept in case it crashes. Its own
// process group also isolates the supervisors and workers a reloading server
// spawns, so a restart cannot leave one serving stale env.
func spawnLangGraphDev(command DevCommand, project *Project, outDir string, opts DevOptions) (*langGraphDev, error) {
	server, err := langgraphDevProcess(command, project, outDir, opts)
	if err != nil {
		return nil, err
	}
	server.Stdin = os.Stdin
	server.Stdout = os.Stdout
	child, stderr, err := spawnOwnedChildTeeingStderr(server, os.Stderr, devStderrTailBytes)
	if err != nil {
		return nil, devSpawnError(project.Language, command.Program, err)
	}
	return &langGraphDev{child: child, stderr: stderr}, nil
}

// DevServer is a dev server another command started and owns. Its output goes
// to a log file instead of the terminal, so the owning command keeps its
// transcript and a failure is still readable afterwards.
type DevServer struct {
	child *ownedChild
	// APIURL is the origin the server listens on.
	APIURL string
	// LogPath is the file its stdout and stderr were redirected to.
	LogPath string
}

// Stop takes the server down.
func (s *DevServer) Stop() {
	_, _ = s.child.stop()
}

// PendingDevServer is a compiled project whose dev server has not started
// yet. Preparing and launching are separate so a caller can report the wait
// for the launch on its own.
type PendingDevServer struct {
	project *Project
	outDir  string
	command DevCommand
	opts    DevOptions
	logPath string
}

// APIURL is where the server will listen once it is launched.
func (p *PendingDevServer) APIURL() string { return p.command.LocalAPIURL }

// PrepareBackgroundDevServer compiles the project at path and stages
// everything its dev server needs.
func PrepareBackgroundDevServer(ctx context.Context, path, envFile string, auth CLIAuth, term *Terminal) (*PendingDevServer, error) {
	installation, err := InstallationFromEnv()
	if err != nil {
		return nil, err
	}
	project, err := installation.LoadProject(path)
	if err != nil {
		return nil, err
	}
	project = project.WithoutEnvFile(envFile)
	outDir := devOutDir(project.Root)
	opts := DevOptions{
		Path:      project.Root,
		NoBrowser: true,
		// The server lives as long as one chat; its schedules would not run.
		NoSchedules: true,
		EnvFile:     envFile,
		Auth:        auth,
		Terminal:    term,
	}
	if opts.profileCredentials, err = applyDevCredentials(term.Stderr, opts.projectEnv(project), auth); err != nil {
		return nil, err
	}
	// Chat starts a server per invocation, and a full compile wipes
	// `node_modules` / `.venv` and `.langgraph_api`: the deps would reinstall
	// every run, and the thread the closing resume command names would
	// already be gone by the time it is pasted.
	if _, err := prepareDev(ctx, installation, project, outDir, opts, false, false); err != nil {
		return nil, err
	}
	command, err := devCommand(project.Language, opts)
	if err != nil {
		return nil, err
	}
	return &PendingDevServer{
		project: project,
		outDir:  outDir,
		command: command,
		opts:    opts,
		logPath: filepath.Join(project.Root, ".mda", devServerLog),
	}, nil
}

// LaunchBackgroundDevServer starts the prepared dev server and returns once it
// answers. A nil server with a nil error means the user interrupted the
// startup.
//
// The watch loop is not part of this: the command that started the server is
// holding the terminal, and reporting rebuilds into its transcript would
// compete with it. Authors who want that run `mda dev` themselves.
func LaunchBackgroundDevServer(ctx context.Context, pending *PendingDevServer, interrupt *Interrupt) (*DevServer, error) {
	server, err := langgraphDevProcess(pending.command, pending.project, pending.outDir, pending.opts)
	if err != nil {
		return nil, err
	}
	log, err := redirectToLog(server, pending.logPath)
	if err != nil {
		return nil, err
	}
	child, err := spawnOwnedChild(server)
	// The child holds its own copy of the log.
	_ = log.Close()
	if err != nil {
		return nil, devSpawnError(pending.project.Language, pending.command.Program, err)
	}
	if err := waitUntilServing(ctx, child, pending.command.LocalAPIURL, pending.logPath, interrupt); err != nil {
		if errors.Is(err, errDevStartInterrupted) {
			return nil, nil
		}
		return nil, err
	}
	return &DevServer{child: child, APIURL: pending.command.LocalAPIURL, LogPath: pending.logPath}, nil
}

// redirectToLog sends a dev server's stdout and stderr to logPath, truncating
// what a previous run left there.
//
// The log lives inside the project, so the repo controls that path: a clone
// can ship `.mda/dev-server.log`, or `.mda` itself, as a symlink. Creating the
// file would follow it and truncate whatever it points at (a shell rc file,
// an authorized_keys) and fill it with server output the project can
// influence. A symlink at either level is refused instead of written through.
func redirectToLog(server *exec.Cmd, logPath string) (*os.File, error) {
	parent := filepath.Dir(logPath)
	// Before the create: a symlinked directory already exists, so MkdirAll
	// would accept it and say nothing.
	if err := rejectSymlink(parent); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", parent, err)
	}
	if err := rejectSymlink(logPath); err != nil {
		return nil, err
	}
	log, err := os.Create(logPath)
	if err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", logPath, err)
	}
	server.Stdout = log
	server.Stderr = log
	return log, nil
}

// rejectSymlink refuses a path the project supplied as a symlink. A path that
// does not exist yet is fine: it is about to be created, and nothing is being
// written through.
func rejectSymlink(path string) error {
	info, err := os.Lstat(path)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	return exitcode.WithCode(fmt.Errorf(
		"refusing to write the dev server log through the symlink at %s. "+
			"Writing it would truncate whatever the link points at. Remove the "+
			"link, then run `mda chat` again.", path), exitcode.Input)
}

// waitUntilServing polls a starting dev server until it answers, it dies, or
// the budget runs out. The log is quoted in either failure, because nothing
// was on screen.
//
// Every exit leaves the child stopped or owned by the caller: poll takes the
// tree down on an interrupt or an exit, and the timeout does so here.
// Otherwise a server that never came up would keep holding the port.
func waitUntilServing(ctx context.Context, child *ownedChild, apiURL, logPath string, interrupt *Interrupt) error {
	deadline := time.Now().Add(devStartTimeout)
	for {
		outcome, err := child.poll(interrupt)
		if err != nil {
			return fmt.Errorf("failed to poll the dev server: %w", err)
		}
		if outcome != nil {
			if outcome.stopped {
				return errDevStartInterrupted
			}
			return fmt.Errorf("The local dev server exited during startup (%s).\n%s",
				exitStatusText(outcome.state), logReference(logPath))
		}
		if devServerIsUp(ctx, apiURL) {
			return nil
		}
		if !time.Now().Before(deadline) {
			_, _ = child.stop()
			return fmt.Errorf("The local dev server did not answer at %s within %ds.\n%s",
				apiURL, int(devStartTimeout.Seconds()), logReference(logPath))
		}
		interrupt.Sleep(devProbeInterval)
	}
}

// logReference points at the log and quotes its tail, so the failure is
// actionable without a second run.
func logReference(logPath string) string {
	tail := logTail(logPath, devLogTailLines)
	if tail == "" {
		return fmt.Sprintf("Its output is in %s.", logPath)
	}
	return fmt.Sprintf("Last lines of %s:\n%s", logPath, tail)
}

// logTail is the last non-blank lines of a log file, or "" when it cannot be
// read.
func logTail(logPath string, lines int) string {
	raw, err := os.ReadFile(logPath)
	if err != nil {
		return ""
	}
	var kept []string
	for _, line := range rustLines(string(raw)) {
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	if len(kept) > lines {
		kept = kept[len(kept)-lines:]
	}
	return strings.Join(kept, "\n")
}
