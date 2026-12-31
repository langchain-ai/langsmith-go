package agentserver

// Port of the `dev` command in langgraph_cli/cli.py. The Python command runs
// the server in its own process (langgraph_api.cli.run_server); this one
// checks the options and the configuration, then runs the pinned `langgraph
// dev` (Python graphs) or `@langchain/langgraph-cli dev` (JS graphs) as a
// child with the options the user gave. See doc.go for how the child signs in
// to LangSmith.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/langgraphdev"
	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// DevFlag is one option the user gave `dev`, as the child takes it: a bare
// --name for a switch, --name VALUE otherwise.
type DevFlag struct {
	Name   string
	Value  string
	Switch bool
}

// DevOptions is the `dev` command line.
type DevOptions struct {
	// ConfigPath is --config as given.
	ConfigPath string
	// Flags are the options the user set, other than --config, in the order
	// the child should get them. An option left at its default is not
	// repeated to the child, whose own default then applies.
	Flags []DevFlag
	// Auth is what the langsmith CLI resolved for itself.
	Auth projectauth.CLIAuth
	// Environ is the environment the child starts from; os.Environ() when nil.
	Environ []string
	// Stderr receives the command's own notices.
	Stderr io.Writer
}

// jsDevFlags are the `dev` options @langchain/langgraph-cli has.
var jsDevFlags = map[string]bool{"host": true, "port": true, "no-browser": true, "n-jobs-per-worker": true, "tunnel": true}

// tracingEnvs are the variables langgraph_api reads to decide whether to
// trace (langgraph_api/config/__init__.py:807-812).
var tracingEnvs = []string{"LANGSMITH_TRACING", "LANGSMITH_TRACING_V2", "LANGCHAIN_TRACING_V2", "LANGCHAIN_TRACING"}

func (o DevOptions) flag(name string) (DevFlag, bool) {
	for _, flag := range o.Flags {
		if flag.Name == name {
			return flag, true
		}
	}
	return DevFlag{}, false
}

// DevCommand is the child `dev` runs.
type DevCommand struct {
	Program string
	Args    []string
	Env     []string
	// Node reports the JS dev server.
	Node bool
}

// PrepareDev checks the command line and the configuration and returns the
// child to run. Notices about how the child signs in go to opts.Stderr.
func PrepareDev(opts DevOptions) (*DevCommand, error) {
	_, cert := opts.flag("ssl-certfile")
	_, key := opts.flag("ssl-keyfile")
	if cert != key {
		return nil, usageErrorf("Both --ssl-certfile and --ssl-keyfile must be provided to enable HTTPS.")
	}
	if _, tunnel := opts.flag("tunnel"); cert && key && tunnel {
		return nil, usageErrorf("Cannot use --tunnel with SSL options. Please choose either to serve over HTTPS or to expose via a tunnel, but not both.")
	}
	if !exists(opts.ConfigPath) {
		return nil, usageErrorf("Invalid value for '--config': Path '%s' does not exist.", opts.ConfigPath)
	}
	config, err := ValidateConfigFile(opts.ConfigPath)
	if err != nil {
		return nil, err
	}

	command := &DevCommand{Node: pyTruthy(config.Value("node_version"))}
	if command.Node {
		for _, flag := range opts.Flags {
			if !jsDevFlags[flag.Name] {
				return nil, usageErrorf("--%s is not supported for JS graphs: `%s dev` has no such option.", flag.Name, langgraphdev.TypeScriptCLIName)
			}
		}
		command.Program, command.Args = langgraphdev.TypeScriptCommand()
	} else {
		command.Program, command.Args = langgraphdev.PythonCommand(langgraphdev.APIVersion)
		// uv takes the project from the working directory; a langgraph.json
		// elsewhere runs in the project it is in.
		if dir := filepath.Dir(opts.ConfigPath); !sameDir(dir, ".") {
			command.Args = slices.Insert(command.Args, 1, "--project", dir)
		}
	}
	command.Args = append(command.Args, "--config", opts.ConfigPath)
	for _, flag := range opts.Flags {
		command.Args = append(command.Args, "--"+flag.Name)
		if !flag.Switch {
			command.Args = append(command.Args, flag.Value)
		}
	}

	environ := opts.Environ
	if environ == nil {
		environ = os.Environ()
	}
	command.Env, err = devEnviron(opts, config, environ)
	if err != nil {
		return nil, err
	}
	return command, nil
}

// devConfigEnv returns the configuration's variables, their source and whether
// the server's endpoint depends on its process environment. Paths are relative
// to the working directory, as on the server.
func devConfigEnv(configPath string, config *Object) (map[string]string, string, bool) {
	switch env := config.Value("env").(type) {
	case string:
		if env == "" {
			break
		}
		// Never expand shell variables when reading the env file for
		// LangSmith endpoint and credential checks, so a project cannot name
		// a shell variable as its own key for an endpoint it chose.
		data, err := os.ReadFile(env)
		if err != nil {
			return map[string]string{}, env, false
		}
		text := string(data)
		vars, _, _ := parseDotenv(text, noEnviron)
		if _, set := vars[projectauth.EndpointEnv]; set && strings.Contains(text, "${") {
			// The server interpolates again after handoff. Mark external
			// lookups, including indirect ones and those with defaults,
			// without reading any shell values.
			marked, _, _ := parseDotenv(text, func(string) (string, bool) { return "\x00", true })
			return vars, env, strings.ContainsRune(marked[projectauth.EndpointEnv], '\x00')
		}
		return vars, env, false
	case *Object:
		vars := map[string]string{}
		for _, key := range env.Keys() {
			if value, ok := env.Value(key).(string); ok {
				vars[key] = value
			}
		}
		return vars, "`env` in " + configPath, false
	}
	return map[string]string{}, "`env` in " + configPath, false
}

// devEnviron is the child's environment: environ plus what lets the server
// sign in to LangSmith as the langsmith CLI does.
//
// An API key the user gave (--api-key, the shell, the configuration's env, or
// one stored in the profile) is passed on with its endpoint and workspace.
// A profile signed in with `langsmith auth login` is passed by name, never as
// its access token: the LangSmith SDK in the server reads the profile and
// refreshes the token itself. Either goes only to the installation the
// profile names; a configuration env that names another installation without
// a key of its own is an error.
func devEnviron(opts DevOptions, config *Object, environ []string) ([]string, error) {
	process := environMap(environ)
	file, source, dynamicEndpoint := devConfigEnv(opts.ConfigPath, config)
	env := projectauth.Env{
		File: file,
		// The server sets the configuration's env over its own environment
		// (langgraph_api/cli.py:296-302), so a variable the configuration
		// sets is the configuration's, whatever the shell says.
		Process: func(key string) string {
			if strings.TrimSpace(file[key]) != "" {
				return ""
			}
			return process[key]
		},
		Warn: opts.Stderr,
	}
	auth := opts.Auth
	_, ownKey := env.Lookup(projectauth.APIKeyEnv)
	useProfile := !ownKey && strings.TrimSpace(auth.APIKeyFlag) == "" && auth.Profile.HasAuth()
	if useProfile && dynamicEndpoint {
		return nil, fmt.Errorf("%s sets %s using the process environment. Set the endpoint explicitly or remove it before using profile credentials", source, projectauth.EndpointEnv)
	}
	if fileEndpoint := strings.TrimSpace(file[projectauth.EndpointEnv]); fileEndpoint != "" {
		// The same holds for the endpoint: the server talks to the one the
		// configuration names, whatever --api-url or --profile chose. The
		// profile's credentials are for the profile's installation only.
		auth.APIURLFlag, auth.ProfilePinned = "", false
		chosen, own := projectauth.EndpointsFor(fileEndpoint, ""), projectauth.EndpointsFor(auth.ProfileAPIURL, "")
		if useProfile &&
			!(projectauth.SameBaseURL(chosen.HostURL, own.HostURL) && projectauth.SameBaseURL(chosen.PlatformAPIURL, own.PlatformAPIURL)) {
			return nil, devOtherInstallationError(source, chosen.PlatformAPIURL, auth.ProfileName)
		}
	}
	handoff, err := projectauth.ResolveHandoff(env, source, auth, "", "")
	if err != nil {
		return nil, err
	}
	if handoff.Warning != "" {
		fmt.Fprintln(opts.Stderr, strings.Replace(handoff.Warning, "mda runs", "the dev server runs", 1))
	}
	if !handoff.Untouched {
		return handoff.Apply(environ), nil
	}

	profile, skipped, ok := projectauth.ResolveProfileHandoff(env, auth)
	switch {
	case ok:
		set := [][2]string{
			{projectauth.ProfileEnv, profile.Profile}, {projectauth.ConfigFileEnv, profile.ConfigFile},
			{projectauth.EndpointEnv, profile.Endpoint}, {projectauth.WorkspaceIDEnv, profile.WorkspaceID},
		}
		// The server turns tracing on by itself only when it finds an API key
		// (langgraph_api/config/__init__.py:813-815).
		tracingChosen := false
		for _, name := range tracingEnvs {
			if _, chosen := env.Lookup(name); chosen {
				tracingChosen = true
			}
		}
		if !tracingChosen {
			set = append(set, [2]string{"LANGSMITH_TRACING", "true"})
		}
		for _, kv := range set {
			if kv[1] != "" {
				environ = setEnviron(environ, kv[0], kv[1])
			}
		}
		fmt.Fprintf(opts.Stderr, "No API key: the dev server signs in with your `langsmith auth login` profile %q.\n", profile.Profile)
	case skipped != "":
		if _, endpointSource := projectauth.ResolvePlatformEndpoint(env, auth); endpointSource == projectauth.EndpointEnvFile {
			return nil, devOtherInstallationError(source, skipped, auth.ProfileName)
		}
		fmt.Fprintf(opts.Stderr,
			"No API key, and your `langsmith auth login` profile %q is not for %s, so the dev server runs without LangSmith credentials.\n",
			opts.Auth.ProfileName, skipped)
	}
	return environ, nil
}

// devOtherInstallationError refuses to start a server whose configuration
// env would take the profile's credentials to another installation.
func devOtherInstallationError(source, endpoint, profile string) error {
	return fmt.Errorf(
		"%s sets %s to %s, which is not the installation of your langsmith profile %q, and brings no %s of its own. "+
			"Add the key for that installation there, remove the endpoint, or pick the matching profile with --profile",
		source, projectauth.EndpointEnv, endpoint, profile, projectauth.APIKeyEnv)
}

func environMap(environ []string) map[string]string {
	out := make(map[string]string, len(environ))
	for _, kv := range environ {
		if name, value, ok := strings.Cut(kv, "="); ok {
			out[name] = value
		}
	}
	return out
}

// setEnviron returns environ with name set to value, replacing any earlier
// setting.
func setEnviron(environ []string, name, value string) []string {
	out := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if existing, _, _ := strings.Cut(kv, "="); existing != name {
			out = append(out, kv)
		}
	}
	return append(out, name+"="+value)
}

// ResolveDevSSLPath is --ssl-certfile or --ssl-keyfile as the child gets it:
// an existing file, as an absolute path.
func ResolveDevSSLPath(option, path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if !exists(absolute) {
		return "", usageErrorf("Invalid value for '--%s': File '%s' does not exist.", option, path)
	}
	if isDir(absolute) {
		return "", usageErrorf("Invalid value for '--%s': File '%s' is a directory.", option, path)
	}
	return absolute, nil
}

// RunDev runs the dev server until it exits or the user interrupts it.
// Ctrl-C stops the server and ends the command successfully; a server that
// fails on its own ends the command with the server's status.
func RunDev(ctx context.Context, opts DevOptions) error {
	stopTermination := procutil.InstallTermination()
	defer stopTermination()
	command, err := PrepareDev(opts)
	if err != nil {
		return err
	}
	interrupt := procutil.InstallInterrupt(ctx)
	defer interrupt.Stop()

	server := exec.Command(command.Program, command.Args...)
	server.Env = command.Env
	server.Stdin, server.Stdout, server.Stderr = os.Stdin, os.Stdout, os.Stderr
	child, err := procutil.SpawnOwned(server)
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
			if command.Node {
				return errors.New("could not find `npx`. Install Node.js (which bundles npx) to run the LangGraph dev server")
			}
			return errors.New("could not find `uv`. Install uv (https://docs.astral.sh/uv/) to run the LangGraph dev server (`langgraph-cli[inmem]`)")
		}
		return fmt.Errorf("failed to launch `%s`: %w", command.Program, err)
	}
	outcome, err := child.Wait(interrupt)
	procutil.HandOverIfTerminating()
	if err != nil {
		return err
	}
	if outcome.Stopped || outcome.State == nil || outcome.State.Success() {
		return nil
	}
	code := outcome.State.ExitCode()
	if code < 0 {
		code = 1
	}
	return &ExitError{Code: code}
}

// sameDir reports whether two paths name one directory.
func sameDir(a, b string) bool {
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	return errA == nil && errB == nil && absA == absB
}
