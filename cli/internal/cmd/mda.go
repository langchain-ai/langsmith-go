package cmd

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

// envMDABin names the mda executable to run instead of the project's own.
const envMDABin = "LANGSMITH_MDA_BIN"

func newMDACmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "mda",
		Short: "Build, run and deploy Managed Deep Agents (experimental)",
		Long: `Build, run and deploy Managed Deep Agents (currently in experimental preview).

Every mda command runs in this CLI, with the LangSmith credentials it
resolved: --api-key, then LANGSMITH_API_KEY in the shell or the project's
.env, then the profile from 'langsmith auth login' (--profile). The commands
need no sign-in of their own.

  langsmith mda init my-agent
  langsmith mda dev
  langsmith --profile dev mda logs -n my-agent
  langsmith --profile dev mda deploy

build, dev, chat and deploy compile the project, which needs
managed-deepagents installed in it, since the build vendors that runtime.
build makes no LangSmith request.

dev runs the local dev server with an API key or with none: --api-key, a key
in the shell or the project's .env, or the profile's API key. A profile signed
in with 'langsmith auth login' has no API key, and its access token expires
within minutes, so the dev server is not given it. It is given the profile's
name instead, and a managed-deepagents runtime that supports it signs in from
the profile; with an older runtime, tracing, sandboxes, connections and user
memory need LANGSMITH_API_KEY in the project's .env.

A profile's stored credentials are only sent to the LangSmith you chose: the
profile's api_url, --api-url, or LANGSMITH_ENDPOINT in your shell. When the
project's .env names another LangSmith and has no LANGSMITH_API_KEY of its
own, the command stops before anything is sent.

The mda command line that ships with the project's managed-deepagents package
still runs with everything after --:

  langsmith mda -- --version
  langsmith mda -- deploy --no-wait

It is looked up in ` + envMDABin + `, then node_modules/.bin/mda or
.venv/bin/mda in this directory or a parent, then mda on PATH, and is given
this CLI's LangSmith settings in its environment, only the ones a flag, the
shell or the profile chose: LANGSMITH_API_KEY (--api-key or the profile's API
key), LANGSMITH_ENDPOINT and LANGSMITH_WORKSPACE_ID. build, help and --version
get none, and neither does a profile signed in with 'langsmith auth login'.`,
		Args: cobra.ArbitraryArgs,
		RunE: runMDA,
	}
	// Flags after -- belong to the packaged mda.
	cmd.Flags().SetInterspersed(false)
	cmd.Flags().BoolP("version", "v", false, "Print version")
	// mda also takes -V.
	cmd.Flags().BoolP("version-V", "V", false, "Print version")
	_ = cmd.Flags().MarkHidden("version-V")
	cmd.Annotations = map[string]string{passthroughArgsAnnotation: "true"}
	cmd.AddCommand(newMDAInitCmd())
	cmd.AddCommand(newMDABuildCmd())
	cmd.AddCommand(newMDADevCmd())
	cmd.AddCommand(newMDAChatCmd())
	cmd.AddCommand(newMDADeployCmd())
	cmd.AddCommand(newMDAPullCmd())
	cmd.AddCommand(newMDAMemoryCmd())
	cmd.AddCommand(newMDAPrepareCmd())
	cmd.AddCommand(newMDAConnectionsCmd())
	cmd.AddCommand(newMDAChannelsCmd())
	cmd.AddCommand(newMDALogsCmd())
	cmd.AddCommand(newMDADeleteCmd())
	cmd.AddCommand(newMDAEvalsCmd())
	return cmd
}

// runMDA is `langsmith mda` with no command of this CLI's: help, the
// version, or, after --, the packaged mda.
func runMDA(cmd *cobra.Command, args []string) error {
	if cmd.ArgsLenAtDash() != 0 {
		return runMDAOwn(cmd, args)
	}
	return runPackagedMDA(cmd, args)
}

// runMDAOwn answers what is left when no subcommand matched and nothing was
// handed over with --.
func runMDAOwn(cmd *cobra.Command, args []string) error {
	version, _ := cmd.Flags().GetBool("version")
	versionV, _ := cmd.Flags().GetBool("version-V")
	if version || versionV {
		out := cmd.OutOrStdout()
		fmt.Fprintf(out, "langsmith version %s\n", cmd.Root().Version)
		if runtime, ok := mda.PackageVersion(); ok {
			fmt.Fprintf(out, "managed-deepagents %s\n", runtime)
		}
		return nil
	}
	if len(args) == 0 {
		return cmd.Help()
	}
	if args[0] == "help" {
		target, rest, err := cmd.Find(args[1:])
		if err != nil || len(rest) > 0 {
			return exitcode.WithCode(fmt.Errorf("unknown help topic %q for %q", strings.Join(args[1:], " "), cmd.CommandPath()), exitcode.Input)
		}
		return target.Help()
	}
	return exitcode.WithCode(fmt.Errorf(
		"unknown command %q for %q; run `%s --help` for the commands, or `%s -- %s` to run the packaged mda",
		args[0], cmd.CommandPath(), cmd.CommandPath(), cmd.CommandPath(), strings.Join(args, " ")), exitcode.Input)
}

// runPackagedMDA hands args to the mda command line that ships with the
// project's managed-deepagents package.
func runPackagedMDA(cmd *cobra.Command, args []string) error {
	cwd, err := os.Getwd()
	if err != nil {
		return err
	}
	launcher, err := findMDA(cwd, os.Getenv(envMDABin))
	if err != nil {
		return err
	}
	env := os.Environ()
	// A command that makes no LangSmith request gets the environment as it
	// is: no credentials are resolved for it, so none can fail to resolve and
	// none reach a launcher that has no use for them.
	if !mdaRunsWithoutCredentials(args) {
		envPath := mdaPassthroughEnvPath(cwd, args)
		env, err = mdaHandoffEnv(cmd, env, envPath, "", mdaPassthroughWorkspace(args))
		if err != nil {
			return err
		}
	}
	return startMDA(cmd, launcher, args, env)
}

// mdaRunsWithoutCredentials reports whether the packaged mda, given args,
// makes no LangSmith request: no command at all, help, the version, or one of
// the local commands.
func mdaRunsWithoutCredentials(args []string) bool {
	if len(args) == 0 {
		return true
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--help" || arg == "-h" {
			return true
		}
	}
	switch args[0] {
	case "build", "help", "--version", "-V":
		return true
	}
	return false
}

// Only packaged commands that take --workspace-id can override the file.
func mdaPassthroughWorkspace(args []string) string {
	if len(args) == 0 {
		return ""
	}
	switch args[0] {
	case "init", "deploy", "logs", "delete", "destroy", "connection", "connections":
	case "channel", "channels":
		if len(args) < 2 || args[1] != "setup" {
			return ""
		}
	default:
		return ""
	}
	for i, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--workspace-id" && i+1 < len(args) && args[i+1] != "--" {
			return args[i+1]
		}
		if value, ok := strings.CutPrefix(arg, "--workspace-id="); ok {
			return value
		}
	}
	return ""
}

// mdaPassthroughEnvPath is the env file the packaged mda will read for args:
// --env-file when given, else the .env of the project, which is the first
// argument that names a Deep Agent project directory, else dir. This CLI does
// not parse mda's arguments, so it is a best reading of them; the handoff
// stays safe when it is wrong (see mda.ResolveHandoff).
func mdaPassthroughEnvPath(dir string, args []string) string {
	project, envFile := dir, ""
	foundProject := false
	for i, arg := range args {
		if arg == "--" {
			break
		}
		switch {
		case arg == "--env-file" && i+1 < len(args):
			envFile = args[i+1]
		case strings.HasPrefix(arg, "--env-file="):
			envFile = strings.TrimPrefix(arg, "--env-file=")
		case !foundProject && !strings.HasPrefix(arg, "-") && mda.HasAgentEntry(arg):
			project, foundProject = arg, true
		}
	}
	if envFile != "" {
		if absolute, err := filepath.Abs(envFile); err == nil {
			envFile = absolute
		}
	}
	return mda.ProjectEnvPath(project, envFile)
}

// mdaHandoffEnv returns environ with the LangSmith settings the packaged mda
// is given for the project whose env file is envPath. hostURL and workspaceID
// are the command's own --host-url and --workspace-id, "" when it has none.
func mdaHandoffEnv(cmd *cobra.Command, environ []string, envPath, hostURL, workspaceID string) ([]string, error) {
	auth, err := mdaCLIAuth()
	if err != nil {
		return nil, err
	}
	env := mda.CredentialEnv(envPath, nil, cmd.ErrOrStderr())
	handoff, err := mda.ResolveHandoff(env, envPath, auth, hostURL, workspaceID)
	if err != nil {
		return nil, err
	}
	if handoff.Warning != "" {
		fmt.Fprintln(cmd.ErrOrStderr(), handoff.Warning)
	}
	return handoff.Apply(environ), nil
}

// mdaLauncher is how to start the packaged mda: an executable and the
// arguments that come before mda's own.
type mdaLauncher struct {
	path   string
	prefix []string
}

// startMDA runs mda with args and env and ends this process with its exit
// code: by becoming mda where the platform allows, else by running it as a
// child.
func startMDA(cmd *cobra.Command, launcher mdaLauncher, args, env []string) error {
	argv := append(append([]string{}, launcher.prefix...), args...)
	if replaceWithMDA != nil {
		err := replaceWithMDA(launcher.path, append([]string{launcher.path}, argv...), env)
		return fmt.Errorf("starting %s: %w", filepath.Base(launcher.path), err)
	}
	if err := checkBatchArgs(launcher.path, argv); err != nil {
		return err
	}
	child := exec.Command(launcher.path, argv...)
	child.Stdin = os.Stdin
	child.Stdout = cmd.OutOrStdout()
	child.Stderr = cmd.ErrOrStderr()
	child.Env = env
	return runPassthrough(child)
}

// findMDA returns the mda launcher for the project in dir: override when
// set, else the one installed in the nearest node_modules or .venv, else the
// one on PATH. The project's own copy comes first because mda must match the
// managed-deepagents package it compiles against.
func findMDA(dir, override string) (mdaLauncher, error) {
	path, err := findMDAPath(dir, override)
	if err != nil {
		return mdaLauncher{}, err
	}
	return npmShimLauncher(path, exec.LookPath), nil
}

func findMDAPath(dir, override string) (string, error) {
	if override = strings.TrimSpace(override); override != "" {
		path, err := exec.LookPath(override)
		if err != nil {
			return "", fmt.Errorf("%s=%s: %w", envMDABin, override, err)
		}
		return path, nil
	}
	for {
		for _, candidate := range mdaProjectCandidates(dir) {
			if isExecutableFile(candidate) {
				return candidate, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if path, err := exec.LookPath("mda"); err == nil {
		return path, nil
	}
	return "", exitcode.WithCode(errors.New(
		"mda not found; install the managed-deepagents package in this project "+
			"(npm install managed-deepagents, or uv add managed-deepagents) or set "+envMDABin),
		exitcode.Input)
}

// isBatchFile reports a Windows batch file, which CreateProcess runs through
// cmd.exe.
func isBatchFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return true
	}
	return false
}

// npmShimLauncher replaces npm's Windows shim (mda.cmd) with node running the
// package's own entry point. A batch file's arguments are parsed a second time
// by cmd.exe, which treats &, |, %, ^ and friends in a path such as "R&D" as
// syntax; node receives them as they are. Any other path is returned as is,
// and so is the shim when the entry point or node cannot be found.
func npmShimLauncher(path string, lookPath func(string) (string, error)) mdaLauncher {
	if !isBatchFile(path) {
		return mdaLauncher{path: path}
	}
	bin := filepath.Dir(path)
	for _, modules := range []string{
		filepath.Dir(bin),                  // <project>/node_modules/.bin/mda.cmd
		filepath.Join(bin, "node_modules"), // <npm prefix>/mda.cmd, a global install
	} {
		entry := filepath.Join(modules, "managed-deepagents", "bin", "mda.mjs")
		if info, err := os.Stat(entry); err != nil || info.IsDir() {
			continue
		}
		if node, err := lookPath("node"); err == nil {
			return mdaLauncher{path: node, prefix: []string{entry}}
		}
	}
	return mdaLauncher{path: path}
}

// checkBatchArgs refuses arguments cmd.exe would reinterpret when path is a
// batch file that could not be replaced by its entry point.
func checkBatchArgs(path string, args []string) error {
	if !isBatchFile(path) {
		return nil
	}
	for _, arg := range args {
		if strings.ContainsAny(arg, "&|<>^%!\"\r\n") {
			return exitcode.WithCode(fmt.Errorf(
				"cannot pass %q through %s: the Windows command interpreter would reinterpret it. "+
					"Install node on PATH, or set %s to the mda executable", arg, filepath.Base(path), envMDABin),
				exitcode.Input)
		}
	}
	return nil
}

func mdaProjectCandidates(dir string) []string {
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(dir, "node_modules", ".bin", "mda.cmd"),
			filepath.Join(dir, ".venv", "Scripts", "mda.exe"),
		}
	}
	return []string{
		filepath.Join(dir, "node_modules", ".bin", "mda"),
		filepath.Join(dir, ".venv", "bin", "mda"),
	}
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return runtime.GOOS == "windows" || info.Mode()&0o111 != 0
}

// runPassthrough runs child to completion and exits this process with its
// exit code. Signals sent to this process are forwarded so the child stops
// with it, except a terminal Ctrl-C, which reaches the child through the
// foreground process group already and would otherwise arrive twice.
func runPassthrough(child *exec.Cmd) error {
	if err := child.Start(); err != nil {
		return fmt.Errorf("starting %s: %w", filepath.Base(child.Path), err)
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(sigs)
	done := make(chan error, 1)
	go func() { done <- child.Wait() }()
	for {
		select {
		case sig := <-sigs:
			if sig == os.Interrupt && terminalDeliversInterrupt() {
				continue
			}
			_ = child.Process.Signal(sig)
		case err := <-done:
			var exitErr *exec.ExitError
			if errors.As(err, &exitErr) {
				code := exitErr.ExitCode()
				if code < 0 {
					code = 1
				}
				exitProcess(code)
				return nil
			}
			return err
		}
	}
}
