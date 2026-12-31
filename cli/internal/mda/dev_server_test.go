package mda

// Port of the tests in crates/mda/src/dev/mod.rs that cover dev_server.go:
// the `langgraph dev` command line and environment, and the log of a server
// another command started.

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// devTestEnvValue is key's value in a process environment list.
func devTestEnvValue(env []string, key string) (string, bool) {
	for _, kv := range env {
		if name, value, _ := strings.Cut(kv, "="); name == key {
			return value, true
		}
	}
	return "", false
}

// devTestHasArgPair reports whether args holds flag followed by value.
func devTestHasArgPair(args []string, flag, value string) bool {
	for index := 0; index+1 < len(args); index++ {
		if args[index] == flag && args[index+1] == value {
			return true
		}
	}
	return false
}

func devTestCommand(t *testing.T, language Language, opts DevOptions) DevCommand {
	t.Helper()
	t.Setenv(LanggraphAPIVersionEnv, "")
	command, err := devCommand(language, opts)
	if err != nil {
		t.Fatal(err)
	}
	return command
}

func devTestPort(port uint16) *uint16 { return &port }

func devTestHostname(hostname string) *string { return &hostname }

// The whole log is too much for an error message, and the blank lines a
// server log is padded with would crowd out the part that explains it.
func TestDevLogTailKeepsTheLastLinesWithoutBlanks(t *testing.T) {
	log := filepath.Join(t.TempDir(), "dev-server.log")
	devTestWrite(t, log, "one\n\ntwo\nthree\n\n")

	if got := logTail(log, 2); got != "two\nthree" {
		t.Errorf("got %q", got)
	}
	if got := logTail(log, 10); got != "one\ntwo\nthree" {
		t.Errorf("got %q", got)
	}
}

// A server can fail before it writes anything. The path still has to reach
// the user, because nothing was on screen either.
func TestDevLogReferencePointsAtTheFileWhenItHasNoLines(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "dev-server.log")

	reference := logReference(missing)

	if !strings.Contains(reference, missing) || strings.Contains(reference, "Last lines") {
		t.Fatalf("got %q", reference)
	}
}

func TestDevAnOrdinaryLogPathIsCreated(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), ".mda", devServerLog)

	server := exec.Command("true")
	log, err := redirectToLog(server, logPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = log.Close() }()

	if !isRegularFile(logPath) {
		t.Fatalf("%s is not a file", logPath)
	}
	if server.Stdout != log || server.Stderr != log {
		t.Fatal("the server does not write to the log")
	}
}

func TestDevJobsPerWorkerResolvesShellBeforeStagedEnv(t *testing.T) {
	type value struct {
		text string
		set  bool
	}
	unset := value{}
	is := func(text string) value { return value{text, true} }
	for _, tc := range []struct {
		process, staged value
		want            uint64
		wantSet         bool
	}{
		{unset, unset, 0, false},
		{unset, is("  "), 0, false},
		{is(" "), unset, 0, false},
		{unset, is(" 20 "), 20, true},
		{is(" "), is("20"), 20, true},
		{is(" 12 "), unset, 12, true},
		{is("12"), is("20"), 12, true},
		{is("12"), is("abc"), 12, true},
		{is("0"), is("20"), 0, true},
	} {
		staged := map[string]string{}
		if tc.staged.set {
			staged["N_JOBS_PER_WORKER"] = tc.staged.text
		}
		jobs, ok, err := devJobsPerWorker(staged, tc.process.text, tc.process.set)
		if err != nil || ok != tc.wantSet || jobs != tc.want {
			t.Errorf("process=%+v staged=%+v: got %d, %v, %v", tc.process, tc.staged, jobs, ok, err)
		}
	}
}

func TestDevJobsPerWorkerRejectsInvalidValues(t *testing.T) {
	for _, value := range []string{"abc", "-1", "1.5", "999999999999999999999999999999"} {
		for _, process := range []bool{false, true} {
			staged := map[string]string{"N_JOBS_PER_WORKER": value}
			processValue := ""
			if process {
				processValue = value
			}
			_, _, err := devJobsPerWorker(staged, processValue, process)
			// The cause follows the message, as anyhow's `{:#}` prints it.
			if err == nil || !strings.HasPrefix(err.Error(), "N_JOBS_PER_WORKER must be a non-negative integer") {
				t.Errorf("%q process=%v: got %v", value, process, err)
			}
		}
	}
}

func TestDevChildForwardsJobsPerWorkerToBothLanguages(t *testing.T) {
	devTestIsolate(t)
	for _, language := range []Language{TypeScript, Python} {
		root := t.TempDir()
		devTestWrite(t, filepath.Join(root, ".env"), "N_JOBS_PER_WORKER=20\n")
		project := devTestProject(root, language, "agent")
		command := devTestCommand(t, language, devTestOpts())
		child, err := langgraphDevProcess(command, project, root, devTestOpts())
		if err != nil {
			t.Fatal(err)
		}
		if !devTestHasArgPair(child.Args[1:], "--n-jobs-per-worker", "20") {
			t.Errorf("%v: got %v", language, child.Args)
		}
	}
}

func TestDevChildForwardsTheShellJobsPerWorker(t *testing.T) {
	devTestIsolate(t)
	t.Setenv("N_JOBS_PER_WORKER", " 12 ")
	root := t.TempDir()
	devTestWrite(t, filepath.Join(root, ".env"), "N_JOBS_PER_WORKER=20\n")
	project := devTestProject(root, Python, "agent")
	child, err := langgraphDevProcess(devTestCommand(t, Python, devTestOpts()), project, root, devTestOpts())
	if err != nil {
		t.Fatal(err)
	}
	if !devTestHasArgPair(child.Args[1:], "--n-jobs-per-worker", "12") {
		t.Errorf("got %v", child.Args)
	}
}

func TestDevChildLoopbackUrlMatchesServerForBothLanguages(t *testing.T) {
	devTestIsolate(t)
	for _, language := range []Language{TypeScript, Python} {
		for _, tc := range []struct {
			port *uint16
			want string
		}{
			{nil, "http://localhost:2024"},
			{devTestPort(4567), "http://localhost:4567"},
		} {
			root := t.TempDir()
			project := devTestProject(root, language, "agent")
			opts := devTestOpts()
			opts.Port = tc.port
			opts.Tunnel = true
			devTestWrite(t, filepath.Join(root, ".env"),
				"MDA_PUBLIC_API_URL=https://tunnel.example.com\nMDA_CHANNEL_API_URL=   \nLANGGRAPH_API_URL=\n")
			command := devTestCommand(t, language, opts)
			child, err := langgraphDevProcess(command, project, root, opts)
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := devTestEnvValue(child.Env, mdaChannelAPIURLEnv); got != tc.want {
				t.Errorf("%v: child has %q, want %q", language, got, tc.want)
			}
			staged := ParseEnvFile(filepath.Join(root, ".env"))
			if staged[mdaChannelAPIURLEnv] != tc.want {
				t.Errorf("%v: staged %q, want %q", language, staged[mdaChannelAPIURLEnv], tc.want)
			}
			if staged[mdaPublicAPIURLEnv] != "https://tunnel.example.com" {
				t.Errorf("%v: staged public URL %q", language, staged[mdaPublicAPIURLEnv])
			}
		}
	}
}

func TestDevRestagingUpdatesChildLoopbackUrlAfterOverrideChangesAndRemoval(t *testing.T) {
	devTestIsolate(t)
	for _, language := range []Language{TypeScript, Python} {
		root := t.TempDir()
		outDir := filepath.Join(root, "build")
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			t.Fatal(err)
		}
		project := devTestProject(root, language, "agent")
		command := devTestCommand(t, language, devTestOpts())
		for _, tc := range []struct{ source, want string }{
			{"MDA_CHANNEL_API_URL=http://localhost:3001\n", "http://localhost:3001"},
			{"LANGGRAPH_API_URL=http://localhost:3002\n", "http://localhost:3002"},
			{"", "http://localhost:2024"},
		} {
			devTestWrite(t, filepath.Join(root, ".env"), tc.source)
			if err := stageDevEnvFile(devTestDefaultEnv(root), outDir, devTestAssistantID, "http://localhost:2024"); err != nil {
				t.Fatal(err)
			}
			child, err := langgraphDevProcess(command, project, outDir, devTestOpts())
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := devTestEnvValue(child.Env, mdaChannelAPIURLEnv); got != tc.want {
				t.Errorf("%v %q: child has %q, want %q", language, tc.source, got, tc.want)
			}
			if got := devTestRead(t, filepath.Join(root, ".env")); got != tc.source {
				t.Errorf("%v: the project env became %q", language, got)
			}
		}
	}
}

func TestDevChildOptsIntoLocalDevIdentity(t *testing.T) {
	devTestIsolate(t)
	for _, tc := range []struct {
		language    Language
		nodeOptions bool
	}{{TypeScript, true}, {Python, false}} {
		root := t.TempDir()
		project := devTestProject(root, tc.language, "agent")
		child, err := langgraphDevProcess(devTestCommand(t, tc.language, devTestOpts()), project, root, devTestOpts())
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := devTestEnvValue(child.Env, "MDA_LOCAL_DEV"); got != "1" {
			t.Errorf("%v: MDA_LOCAL_DEV = %q", tc.language, got)
		}
		got, set := devTestEnvValue(child.Env, "NODE_OPTIONS")
		if set != tc.nodeOptions || (set && got != "--preserve-symlinks") {
			t.Errorf("%v: NODE_OPTIONS = %q, %v", tc.language, got, set)
		}
		if child.Dir != root {
			t.Errorf("%v: runs in %q", tc.language, child.Dir)
		}
	}
}

func TestDevApplyStagedLangsmithEnvNormalizesAgentEnvironment(t *testing.T) {
	devTestIsolate(t)
	for _, agentID := range []string{"", "research"} {
		root := t.TempDir()
		path := filepath.Join(root, ".env")
		devTestWrite(t, path, "")
		if agentID != "" {
			if err := setEnvKey(path, agentIDEnv, agentID); err != nil {
				t.Fatal(err)
			}
		}
		env := envList{
			agentEnvironmentEnv + "=staging",
			langsmithProjectEnv + "=shell-project",
			langchainProjectEnv + "=shell-legacy",
		}

		applyStagedLangsmithEnv(&env, root)

		environment, hasEnvironment := devTestEnvValue(env, agentEnvironmentEnv)
		if agentID == "" && hasEnvironment {
			t.Errorf("no agent: %s = %q", agentEnvironmentEnv, environment)
		}
		if agentID != "" && environment != "local" {
			t.Errorf("agent: %s = %q", agentEnvironmentEnv, environment)
		}
		for key, want := range map[string]string{
			langsmithProjectEnv: "shell-project",
			langchainProjectEnv: "shell-legacy",
		} {
			got, set := devTestEnvValue(env, key)
			if agentID == "" && got != want {
				t.Errorf("no agent: %s = %q", key, got)
			}
			if agentID != "" && set {
				t.Errorf("agent: %s = %q", key, got)
			}
		}
	}
}

func TestDevApplyStagedLangsmithEnvIgnoresShellReferences(t *testing.T) {
	devTestIsolate(t)
	t.Setenv("OPENAI_API_KEY", "shell-value")
	_, outDir := devTestOutDir(t)
	devTestWrite(t, filepath.Join(outDir, ".env"),
		"LANGSMITH_API_KEY=${OPENAI_API_KEY}\nLANGSMITH_ENDPOINT=https://example.test\n")

	var env envList
	applyStagedLangsmithEnv(&env, outDir)
	if _, set := devTestEnvValue(env, APIKeyEnv); set {
		t.Error("child received a shell-derived API key")
	}
}

func TestDevApplyStagedLangsmithEnvInjectsRuntimeAuthContext(t *testing.T) {
	devTestIsolate(t)
	_, outDir := devTestOutDir(t)
	devTestWrite(t, filepath.Join(outDir, ".env"),
		"LANGSMITH_API_KEY=test-key\nLANGSMITH_ENDPOINT=https://example.test\nLANGSMITH_WORKSPACE_ID=workspace-1\nMDA_AGENT_AUTH_PRINCIPAL_ID=principal-1\nLANGSMITH_PROJECT=research-agent\nLANGCHAIN_PROJECT=legacy-agent\n")

	var env envList
	applyStagedLangsmithEnv(&env, outDir)

	for key, want := range map[string]string{
		APIKeyEnv:                  "test-key",
		EndpointEnv:                "https://example.test",
		WorkspaceIDEnv:             "workspace-1",
		mdaAgentAuthPrincipalIDEnv: "principal-1",
	} {
		if got, _ := devTestEnvValue(env, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for _, key := range []string{langsmithProjectEnv, langchainProjectEnv} {
		if got, set := devTestEnvValue(env, key); set {
			t.Errorf("%s = %q", key, got)
		}
	}
}

// What the shell exports reaches the server by inheritance, so the staged
// copy does not replace it. The staged principal always does: it is the one
// this run resolved.
func TestDevApplyStagedLangsmithEnvKeepsShellValues(t *testing.T) {
	devTestIsolate(t)
	t.Setenv(APIKeyEnv, "shell-key")
	t.Setenv(mdaAgentAuthPrincipalIDEnv, "shell-principal")
	_, outDir := devTestOutDir(t)
	devTestWrite(t, filepath.Join(outDir, ".env"),
		"LANGSMITH_API_KEY=test-key\nLANGSMITH_ENDPOINT=https://example.test\nMDA_AGENT_AUTH_PRINCIPAL_ID=principal-1\n")

	var env envList
	applyStagedLangsmithEnv(&env, outDir)

	if got, set := devTestEnvValue(env, APIKeyEnv); set {
		t.Errorf("%s = %q", APIKeyEnv, got)
	}
	if got, _ := devTestEnvValue(env, EndpointEnv); got != "https://example.test" {
		t.Errorf("%s = %q", EndpointEnv, got)
	}
	if got, _ := devTestEnvValue(env, mdaAgentAuthPrincipalIDEnv); got != "principal-1" {
		t.Errorf("%s = %q", mdaAgentAuthPrincipalIDEnv, got)
	}
}

func TestLocalDevPublicApiUrlDefaultsToLocalhost2024(t *testing.T) {
	if got := localDevPublicAPIURL(devTestOpts()); got != "http://localhost:2024" {
		t.Fatalf("got %q", got)
	}
}

func TestLocalDevPublicApiUrlHonorsPortAndRewritesWildcardBind(t *testing.T) {
	custom := devTestOpts()
	custom.Port = devTestPort(4000)
	custom.Hostname = devTestHostname("0.0.0.0")
	if got := localDevPublicAPIURL(custom); got != "http://localhost:4000" {
		t.Errorf("got %q", got)
	}

	custom.Hostname = devTestHostname("127.0.0.1")
	if got := localDevPublicAPIURL(custom); got != "http://127.0.0.1:4000" {
		t.Errorf("got %q", got)
	}
}

func TestLocalDevPublicApiUrlBracketsIpv6Literals(t *testing.T) {
	custom := devTestOpts()
	custom.Port = devTestPort(2024)
	custom.Hostname = devTestHostname("::1")
	if got := localDevPublicAPIURL(custom); got != "http://[::1]:2024" {
		t.Errorf("got %q", got)
	}

	custom.Hostname = devTestHostname("[::1]")
	if got := localDevPublicAPIURL(custom); got != "http://[::1]:2024" {
		t.Errorf("got %q", got)
	}
}

func TestDevTypescriptUsesTheNodeLanggraphCli(t *testing.T) {
	command := devTestCommand(t, TypeScript, devTestOpts())
	if command.Program != "npx" {
		t.Errorf("program = %q", command.Program)
	}
	if want := []string{"--yes", "@langchain/langgraph-cli@^1.7.0", "dev"}; !slices.Equal(command.Args, want) {
		t.Errorf("args = %v", command.Args)
	}
	if command.LocalAPIURL != "http://localhost:2024" {
		t.Errorf("local API URL = %q", command.LocalAPIURL)
	}
}

func TestDevPythonUsesThePythonLanggraphCli(t *testing.T) {
	command := devTestCommand(t, Python, devTestOpts())
	version, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		t.Fatal(err)
	}
	if command.Program != "uv" {
		t.Errorf("program = %q", command.Program)
	}
	want := []string{
		"run",
		"--with", "langgraph-cli[inmem]>=0.4.36",
		"--with", "langgraph-api[inmem]==" + version,
		"--with", "langgraph-api-core-bin==" + version,
		"--with", "langgraph-runtime-inmem==" + LanggraphRuntimeInmemVersion,
		"langgraph", "dev",
	}
	if !slices.Equal(command.Args, want) {
		t.Errorf("args = %v", command.Args)
	}
}

func TestDevForwardsPortAndHostnameAsLanggraphFlags(t *testing.T) {
	opts := devTestOpts()
	opts.Port = devTestPort(4000)
	opts.Hostname = devTestHostname("0.0.0.0")
	command := devTestCommand(t, TypeScript, opts)
	if !devTestHasArgPair(command.Args, "--port", "4000") || !devTestHasArgPair(command.Args, "--host", "0.0.0.0") {
		t.Fatalf("args = %v", command.Args)
	}
}

func TestDevForwardsBooleanFlagsWhenSet(t *testing.T) {
	opts := devTestOpts()
	opts.NoBrowser, opts.NoReload, opts.Tunnel = true, true, true
	command := devTestCommand(t, Python, opts)
	for _, flag := range []string{"--no-browser", "--no-reload", "--tunnel"} {
		if !slices.Contains(command.Args, flag) {
			t.Errorf("no %s in %v", flag, command.Args)
		}
	}
}

func TestDevForwardsTunnelToBothLanguageClis(t *testing.T) {
	for _, language := range []Language{TypeScript, Python} {
		opts := devTestOpts()
		opts.Tunnel = true
		if command := devTestCommand(t, language, opts); !slices.Contains(command.Args, "--tunnel") {
			t.Errorf("%v dropped --tunnel: %v", language, command.Args)
		}
	}
}

func TestDevOmitsOptionalFlagsByDefault(t *testing.T) {
	command := devTestCommand(t, TypeScript, devTestOpts())
	for _, flag := range []string{"--port", "--host", "--no-browser", "--no-reload", "--tunnel"} {
		if slices.Contains(command.Args, flag) {
			t.Errorf("unexpected %s in %v", flag, command.Args)
		}
	}
}

func TestDevSpawnErrorPointsPythonUsersAtTheInmemExtra(t *testing.T) {
	for _, cause := range []error{fs.ErrNotExist, &exec.Error{Name: "uv", Err: exec.ErrNotFound}} {
		err := devSpawnError(Python, "uv", cause)
		if want := "could not find `uv`. Install uv to let `mda dev` resolve the Python LangGraph dev server (`langgraph-cli[inmem]`) from the compiled build"; err.Error() != want {
			t.Errorf("got %q", err)
		}
	}
}

func TestDevSpawnErrorPointsTypescriptUsersAtNode(t *testing.T) {
	for _, cause := range []error{fs.ErrNotExist, &exec.Error{Name: "npx", Err: exec.ErrNotFound}} {
		err := devSpawnError(TypeScript, "npx", cause)
		if want := "could not find `npx`. Install Node.js (which bundles npx) to run the LangGraph dev server"; err.Error() != want {
			t.Errorf("got %q", err)
		}
	}
}

func TestDevSpawnErrorNamesTheProgramForOtherFailures(t *testing.T) {
	cause := errors.New("permission denied")
	err := devSpawnError(TypeScript, "npx", cause)
	if err.Error() != "failed to launch `npx`: permission denied" || !errors.Is(err, cause) {
		t.Fatalf("got %q", err)
	}
}

func TestDevPreserveSymlinksIsSetWhenNodeOptionsIsUnset(t *testing.T) {
	if got := nodeOptionsWithPreserveSymlinks("", false); got != "--preserve-symlinks" {
		t.Fatalf("got %q", got)
	}
}

func TestDevPreserveSymlinksIsSetWhenNodeOptionsIsEmpty(t *testing.T) {
	if got := nodeOptionsWithPreserveSymlinks("   ", true); got != "--preserve-symlinks" {
		t.Fatalf("got %q", got)
	}
}

func TestDevPreserveSymlinksIsAppendedToExistingNodeOptions(t *testing.T) {
	if got := nodeOptionsWithPreserveSymlinks("--max-old-space-size=4096", true); got != "--max-old-space-size=4096 --preserve-symlinks" {
		t.Fatalf("got %q", got)
	}
}

func TestDevPreserveSymlinksIsNotDuplicated(t *testing.T) {
	if got := nodeOptionsWithPreserveSymlinks("--preserve-symlinks --enable-source-maps", true); got != "--preserve-symlinks --enable-source-maps" {
		t.Fatalf("got %q", got)
	}
}
