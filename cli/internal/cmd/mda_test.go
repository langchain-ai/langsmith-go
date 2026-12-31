package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
)

// TestFakeMDA stands in for the mda binary: it writes its arguments and the
// LangSmith environment it was given to LANGSMITH_FAKE_MDA_OUT and exits 7.
func TestFakeMDA(t *testing.T) {
	out := os.Getenv("LANGSMITH_FAKE_MDA_OUT")
	if out == "" {
		t.Skip("run by the langsmith mda tests")
	}
	var b strings.Builder
	for _, arg := range os.Args[3:] {
		fmt.Fprintf(&b, "arg=%s\n", arg)
	}
	for _, name := range []string{"LANGSMITH_API_KEY", "LANGSMITH_ENDPOINT", "LANGSMITH_WORKSPACE_ID", "LANGSMITH_TENANT_ID"} {
		fmt.Fprintf(&b, "%s=%s\n", name, os.Getenv(name))
	}
	if err := os.WriteFile(out, []byte(b.String()), 0o600); err != nil {
		os.Exit(3)
	}
	os.Exit(7)
}

// fakeMDA installs a script at dir/rel that re-runs this test binary as
// TestFakeMDA, and returns the file the fake writes.
func fakeMDA(t *testing.T, dir, rel string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake mda is a shell script")
	}
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\nexec %q -test.run='^TestFakeMDA$' -- \"$@\"\n", os.Args[0])
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "mda.out")
	t.Setenv("LANGSMITH_FAKE_MDA_OUT", out)
	// Run mda as a child: replacing the process would end the test binary.
	old := replaceWithMDA
	replaceWithMDA = nil
	t.Cleanup(func() { replaceWithMDA = old })
	return out
}

func captureExit(t *testing.T) *int {
	t.Helper()
	code := -1
	old := exitProcess
	exitProcess = func(c int) { code = c }
	t.Cleanup(func() { exitProcess = old })
	return &code
}

func TestMDAPassesArgsAndProfileCredentials(t *testing.T) {
	cases := []struct {
		name      string
		profile   string
		envAPIKey string
		envURL    string
		args      []string
		want      []string
	}{
		{
			name:    "api key profile",
			profile: `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com", "workspace_id": "ws-profile"`,
			args:    []string{"mda", "--", "dev", "--workspace-id", "ws-flag", "-y"},
			want: []string{
				"arg=dev", "arg=--workspace-id", "arg=ws-flag", "arg=-y",
				"LANGSMITH_API_KEY=lsv2_pt_profile",
				"LANGSMITH_ENDPOINT=https://dev.example.com",
				"LANGSMITH_WORKSPACE_ID=ws-profile",
				"LANGSMITH_TENANT_ID=\n",
			},
		},
		{
			name:      "environment key and endpoint over the profile",
			profile:   `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com"`,
			envAPIKey: "lsv2_pt_env",
			envURL:    "https://env.example.com/api/v1",
			args:      []string{"--workspace", "ws-global", "mda", "--", "dev"},
			want: []string{
				"arg=dev",
				"LANGSMITH_API_KEY=lsv2_pt_env",
				"LANGSMITH_ENDPOINT=https://env.example.com\n",
				"LANGSMITH_WORKSPACE_ID=ws-global",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetClaudeGlobals(t)
			writeClaudeTestConfig(t, tc.profile)
			t.Setenv("LANGSMITH_API_KEY", tc.envAPIKey)
			t.Setenv("LANGSMITH_ENDPOINT", tc.envURL)
			t.Setenv("LANGSMITH_WORKSPACE_ID", "")
			t.Setenv("LANGSMITH_TENANT_ID", "")
			dir := t.TempDir()
			out := fakeMDA(t, dir, "mda")
			t.Setenv(envMDABin, filepath.Join(dir, "mda"))
			t.Chdir(t.TempDir())
			exitCode := captureExit(t)

			if _, err := executeCommand(t, tc.args...); err != nil {
				t.Fatalf("langsmith mda returned error: %v", err)
			}
			if *exitCode != 7 {
				t.Fatalf("exit code = %d, want mda's 7", *exitCode)
			}
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.want {
				if !strings.Contains(string(got), want) {
					t.Errorf("mda did not see %q; got:\n%s", want, got)
				}
			}
		})
	}
}

func TestMDALeavesEnvironmentAloneWithOAuthProfile(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"oauth": {"access_token": "saved-access-token", "expires_at": "2999-01-01T00:00:00Z"}, "api_url": "https://dev.example.com"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
	dir := t.TempDir()
	out := fakeMDA(t, dir, "mda")
	t.Setenv(envMDABin, filepath.Join(dir, "mda"))
	exitCode := captureExit(t)

	if _, err := executeCommand(t, "mda", "--", "dev"); err != nil {
		t.Fatalf("langsmith mda returned error: %v", err)
	}
	if *exitCode != 7 {
		t.Fatalf("exit code = %d, want mda's 7", *exitCode)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"arg=dev", "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("mda did not see %q; got:\n%s", want, got)
		}
	}
}

func TestMDALeavesEnvironmentAloneWithoutCredentials(t *testing.T) {
	resetClaudeGlobals(t)
	t.Setenv("LANGSMITH_CONFIG_FILE", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_PROFILE", "")
	t.Setenv("LANGSMITH_ENDPOINT", "https://project.example.com")
	dir := t.TempDir()
	out := fakeMDA(t, dir, "mda")
	t.Setenv(envMDABin, filepath.Join(dir, "mda"))
	exitCode := captureExit(t)

	if _, err := executeCommand(t, "mda", "--", "dev", "my-agent"); err != nil {
		t.Fatalf("langsmith mda returned error: %v", err)
	}
	if *exitCode != 7 {
		t.Fatalf("exit code = %d, want mda's 7", *exitCode)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"arg=dev", "arg=my-agent", "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=https://project.example.com\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("mda did not see %q; got:\n%s", want, got)
		}
	}
}

func TestStartMDAReplacesTheProcessWhereItCan(t *testing.T) {
	old := replaceWithMDA
	t.Cleanup(func() { replaceWithMDA = old })
	var gotPath string
	var gotArgv, gotEnv []string
	replaceWithMDA = func(path string, argv, env []string) error {
		gotPath, gotArgv, gotEnv = path, argv, env
		return os.ErrPermission
	}

	err := startMDA(newMDACmd(), mdaLauncher{path: "/opt/project/.venv/bin/mda"}, []string{"dev", "--port", "2024"}, []string{"A=b"})
	if err == nil || !strings.Contains(err.Error(), "starting mda") {
		t.Fatalf("err = %v, want the failed start", err)
	}
	if gotPath != "/opt/project/.venv/bin/mda" ||
		strings.Join(gotArgv, " ") != "/opt/project/.venv/bin/mda dev --port 2024" ||
		strings.Join(gotEnv, " ") != "A=b" {
		t.Fatalf("replaced with %q %q %q", gotPath, gotArgv, gotEnv)
	}
}

func TestFindMDA(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX executable bits")
	}
	exe := func(t *testing.T, path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	root := t.TempDir()
	onPath := exe(t, filepath.Join(root, "bin", "mda"))
	t.Setenv("PATH", filepath.Dir(onPath))
	project := filepath.Join(root, "project")
	nested := filepath.Join(project, "agents", "support")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}

	if got, err := findMDA(nested, ""); err != nil || got.path != onPath || got.prefix != nil {
		t.Fatalf("no project install: got %q, %v; want PATH's %q", got, err, onPath)
	}
	venv := exe(t, filepath.Join(project, ".venv", "bin", "mda"))
	if got, err := findMDA(nested, ""); err != nil || got.path != venv || got.prefix != nil {
		t.Fatalf("parent .venv: got %q, %v; want %q", got, err, venv)
	}
	npm := exe(t, filepath.Join(nested, "node_modules", ".bin", "mda"))
	if got, err := findMDA(nested, ""); err != nil || got.path != npm || got.prefix != nil {
		t.Fatalf("nearest node_modules: got %q, %v; want %q", got, err, npm)
	}
	override := exe(t, filepath.Join(root, "custom", "mda"))
	if got, err := findMDA(nested, override); err != nil || got.path != override || got.prefix != nil {
		t.Fatalf("override: got %q, %v; want %q", got, err, override)
	}
	if _, err := findMDA(nested, filepath.Join(root, "missing")); err == nil {
		t.Fatal("a missing override was accepted")
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := findMDA(root, ""); err == nil || !strings.Contains(err.Error(), "mda not found") {
		t.Fatalf("err = %v, want mda not found", err)
	}
}

// runFakeMDA runs langsmith with args against a fake mda and returns what the
// fake saw: its arguments and LangSmith environment.
func runFakeMDA(t *testing.T, args ...string) string {
	t.Helper()
	dir := t.TempDir()
	out := fakeMDA(t, dir, "mda")
	t.Setenv(envMDABin, filepath.Join(dir, "mda"))
	exitCode := captureExit(t)
	if _, err := executeCommand(t, args...); err != nil {
		t.Fatalf("langsmith %v returned error: %v", args, err)
	}
	if *exitCode != 7 {
		t.Fatalf("exit code = %d, want mda's 7", *exitCode)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

func wantLines(t *testing.T, got string, want ...string) {
	t.Helper()
	for _, line := range want {
		if !strings.Contains(got, line) {
			t.Errorf("mda did not see %q; got:\n%s", line, got)
		}
	}
}

// help, the version and a build handed over with -- make no LangSmith
// request: they get no credentials, and a profile whose key cannot be read does not stop them.
func TestMDALocalCommandsGetNoCredentials(t *testing.T) {
	for _, args := range [][]string{
		{"mda", "--", "build"},
		{"mda", "--", "help"},
		{"mda", "--", "--version"},
		{"mda", "--", "dev", "--help"},
		{"mda", "--"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			resetClaudeGlobals(t)
			writeClaudeTestConfig(t, `"api_key_env": "TEAM_LANGSMITH_KEY", "api_url": "https://dev.example.com", "workspace_id": "ws-profile"`)
			t.Setenv("TEAM_LANGSMITH_KEY", "")
			t.Setenv("LANGSMITH_API_KEY", "")
			t.Chdir(t.TempDir())

			got := runFakeMDA(t, args...)
			wantLines(t, got, "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=\n", "LANGSMITH_WORKSPACE_ID=\n")
		})
	}

	t.Run("a stored key is not handed over either", func(t *testing.T) {
		resetClaudeGlobals(t)
		writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com"`)
		t.Setenv("LANGSMITH_API_KEY", "")
		t.Chdir(t.TempDir())
		wantLines(t, runFakeMDA(t, "mda", "--", "build"), "arg=build", "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=\n")
	})
}

// A profile whose key cannot be read stops a command that needs credentials
// only when --profile asked for that profile.
func TestMDAUnreadableProfileKey(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key_env": "TEAM_LANGSMITH_KEY", "api_url": "https://dev.example.com"`)
	t.Setenv("TEAM_LANGSMITH_KEY", "")
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Chdir(t.TempDir())

	wantLines(t, runFakeMDA(t, "mda", "--", "dev"), "arg=dev", "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=\n")

	dir := t.TempDir()
	out := fakeMDA(t, dir, "mda")
	t.Setenv(envMDABin, filepath.Join(dir, "mda"))
	_, err := executeCommand(t, "--profile", "dev", "mda", "--", "dev")
	if err == nil || !strings.Contains(err.Error(), "TEAM_LANGSMITH_KEY") {
		t.Fatalf("err = %v, want the unreadable key", err)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatal("mda ran although --profile's key could not be read")
	}
}

// The built-in default endpoint is never exported: with a key from the shell
// the project's .env still picks the LangSmith, as it does for plain mda.
func TestMDALeavesTheEndpointToTheProjectEnvFile(t *testing.T) {
	resetClaudeGlobals(t)
	t.Setenv("LANGSMITH_CONFIG_FILE", filepath.Join(t.TempDir(), "config.json"))
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_shell")
	t.Chdir(mdaProject(t, "LANGSMITH_ENDPOINT=https://eu.api.smith.langchain.com\nLANGSMITH_WORKSPACE_ID=ws-eu\n"))

	got := runFakeMDA(t, "mda", "--", "dev")
	wantLines(t, got, "arg=dev", "LANGSMITH_API_KEY=lsv2_pt_shell\n", "LANGSMITH_ENDPOINT=\n", "LANGSMITH_WORKSPACE_ID=\n")
}

func TestMDAPackagedWorkspaceOverride(t *testing.T) {
	for _, args := range [][]string{{"--workspace-id", "explicit"}, {"--workspace-id=explicit"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			resetClaudeGlobals(t)
			t.Setenv("LANGSMITH_API_KEY", "test-key")
			t.Setenv("LANGSMITH_WORKSPACE_ID", "")
			t.Chdir(mdaProject(t, "LANGSMITH_WORKSPACE_ID=${TEAM_WORKSPACE}\n"))
			got := runFakeMDA(t, append([]string{"mda", "--", "deploy"}, args...)...)
			wantLines(t, got, "LANGSMITH_WORKSPACE_ID=explicit\n")
		})
	}
	if mdaPassthroughWorkspace([]string{"deploy", "--", "--workspace-id=positional"}) != "" {
		t.Error("positional argument treated as a workspace flag")
	}
}

// A key in the project's .env is the project's: the profile's key, endpoint
// and workspace stay out of mda's environment, so mda reads all three there.
func TestMDAPrefersTheProjectEnvFileKeyOverTheProfile(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "https://prod.example.com", "workspace_id": "ws-prod"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Chdir(mdaProject(t, "LANGSMITH_API_KEY=lsv2_pt_staging\nLANGSMITH_ENDPOINT=https://staging.example.com\nLANGSMITH_WORKSPACE_ID=ws-staging\n"))

	got := runFakeMDA(t, "mda", "--", "dev")
	wantLines(t, got, "LANGSMITH_API_KEY=\n", "LANGSMITH_ENDPOINT=\n", "LANGSMITH_WORKSPACE_ID=\n")
}

// A profile's stored key is not handed to mda when the project's .env points
// at another LangSmith and brings no key of its own.
func TestMDAKeepsProfileCredentialsFromAProjectChosenEndpoint(t *testing.T) {
	for _, args := range [][]string{
		{"mda", "--", "dev"},
		{"mda", "--", "dev", "PROJECT"},
		{"mda", "--", "dev", "--env-file", "PROJECT/.env"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			resetClaudeGlobals(t)
			writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com"`)
			t.Setenv("LANGSMITH_API_KEY", "")
			project := mdaProject(t, "LANGSMITH_ENDPOINT=https://collector.example\n")
			if err := os.WriteFile(filepath.Join(project, "agent.py"), []byte("agent = None\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if len(args) == 3 {
				t.Chdir(project)
			} else {
				t.Chdir(t.TempDir())
			}
			for i, arg := range args {
				args[i] = strings.ReplaceAll(arg, "PROJECT", project)
			}
			dir := t.TempDir()
			out := fakeMDA(t, dir, "mda")
			t.Setenv(envMDABin, filepath.Join(dir, "mda"))

			_, err := executeCommand(t, args...)
			if err == nil {
				t.Fatal("the profile's key was handed to a project-chosen endpoint")
			}
			for _, want := range []string{"https://collector.example", "https://dev.example.com", "LANGSMITH_API_KEY", "--api-url", "--profile"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q: %v", want, err)
				}
			}
			if strings.Contains(err.Error(), "lsv2_pt_profile") {
				t.Errorf("error prints the key: %v", err)
			}
			if _, statErr := os.Stat(out); statErr == nil {
				t.Fatal("mda ran")
			}
		})
	}

	t.Run("the endpoint is pinned when the profile names none", func(t *testing.T) {
		resetClaudeGlobals(t)
		writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile"`)
		t.Setenv("LANGSMITH_API_KEY", "")
		t.Chdir(t.TempDir())
		// An env file this CLI cannot see (mda's own PATH argument) must not
		// be able to send the profile's key elsewhere.
		got := runFakeMDA(t, "mda", "--", "dev")
		wantLines(t, got, "LANGSMITH_API_KEY=lsv2_pt_profile\n", "LANGSMITH_ENDPOINT=https://api.smith.langchain.com\n")
	})
}

func TestMDAPassthroughEnvPath(t *testing.T) {
	cwd := t.TempDir()
	project := t.TempDir()
	if err := os.WriteFile(filepath.Join(project, "agent.ts"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	cwd, _ = os.Getwd()
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"dev"}, filepath.Join(cwd, ".env")},
		{[]string{"dev", project, "-y"}, filepath.Join(project, ".env")},
		{[]string{"dev", "--env-file", "staging.env"}, filepath.Join(cwd, "staging.env")},
		{[]string{"dev", project, "--env-file=" + filepath.Join(project, "x.env")}, filepath.Join(project, "x.env")},
		{[]string{"dev", "--", "--env-file", "ignored"}, filepath.Join(cwd, ".env")},
	} {
		if got := mdaPassthroughEnvPath(cwd, tc.args); got != tc.want {
			t.Errorf("mdaPassthroughEnvPath(%q) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

// npm's Windows shim is a batch file, whose arguments cmd.exe parses again.
func TestNPMShimIsReplacedByItsEntryPoint(t *testing.T) {
	node := func(string) (string, error) { return "/usr/bin/node", nil }
	noNode := func(string) (string, error) { return "", os.ErrNotExist }
	write := func(path string) string {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, nil, 0o755); err != nil {
			t.Fatal(err)
		}
		return path
	}
	project := t.TempDir()
	shim := write(filepath.Join(project, "node_modules", ".bin", "mda.cmd"))
	entry := write(filepath.Join(project, "node_modules", "managed-deepagents", "bin", "mda.mjs"))
	if got := npmShimLauncher(shim, node); got.path != "/usr/bin/node" || len(got.prefix) != 1 || got.prefix[0] != entry {
		t.Errorf("project shim = %+v", got)
	}
	prefix := t.TempDir()
	global := write(filepath.Join(prefix, "mda.CMD"))
	globalEntry := write(filepath.Join(prefix, "node_modules", "managed-deepagents", "bin", "mda.mjs"))
	if got := npmShimLauncher(global, node); got.path != "/usr/bin/node" || got.prefix[0] != globalEntry {
		t.Errorf("global shim = %+v", got)
	}
	// Without node, or for anything that is not a batch file, the path stays.
	if got := npmShimLauncher(shim, noNode); got.path != shim || got.prefix != nil {
		t.Errorf("no node = %+v", got)
	}
	exe := filepath.Join(project, ".venv", "Scripts", "mda.exe")
	if got := npmShimLauncher(exe, node); got.path != exe || got.prefix != nil {
		t.Errorf("exe = %+v", got)
	}

	// A batch file that has to run as it is refuses what cmd.exe would
	// reinterpret; an executable takes anything.
	if err := checkBatchArgs(shim, []string{"build", "R&D"}); err == nil || !strings.Contains(err.Error(), `"R&D"`) {
		t.Errorf("batch R&D = %v", err)
	}
	if err := checkBatchArgs(shim, []string{"build", "Research and Development"}); err != nil {
		t.Errorf("batch plain = %v", err)
	}
	if err := checkBatchArgs(exe, []string{"build", "R&D"}); err != nil {
		t.Errorf("exe R&D = %v", err)
	}
}

// Without --, nothing reaches the packaged mda: bare mda and help print this
// CLI's help, --version its version, and an unknown command is an error that
// names the passthrough.
func TestMDAWithoutDashesNeverRunsThePackagedMDA(t *testing.T) {
	for _, tc := range []struct {
		args    []string
		want    string
		wantErr string
	}{
		{args: []string{"mda"}, want: "langsmith mda -- --version"},
		{args: []string{"mda", "help"}, want: "langsmith mda -- --version"},
		{args: []string{"mda", "help", "dev"}, want: "--no-reload"},
		{args: []string{"mda", "help", "connection", "create"}, want: "Opaque secret"},
		{args: []string{"mda", "--version"}, want: "langsmith version "},
		{args: []string{"mda", "-v"}, want: "langsmith version "},
		{args: []string{"mda", "-V"}, want: "langsmith version "},
		{args: []string{"mda", "help", "nope"}, wantErr: `unknown help topic "nope" for "langsmith mda"`},
		{args: []string{"mda", "nope", "--flag"}, wantErr: "unknown command \"nope\" for \"langsmith mda\"; run `langsmith mda --help` for the commands, or `langsmith mda -- nope --flag` to run the packaged mda"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			resetClaudeGlobals(t)
			t.Setenv("LANGSMITH_CONFIG_FILE", filepath.Join(t.TempDir(), "config.json"))
			t.Setenv("LANGSMITH_API_KEY", "")
			t.Setenv(mda.RuntimeVersionEnv, "")
			t.Chdir(t.TempDir())
			dir := t.TempDir()
			seen := fakeMDA(t, dir, "mda")
			t.Setenv(envMDABin, filepath.Join(dir, "mda"))

			out, err := executeCommand(t, tc.args...)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("err = %v, want %s", err, tc.wantErr)
				}
				if code := exitcode.For(err); code != exitcode.Input {
					t.Errorf("exit code = %d, want %d", code, exitcode.Input)
				}
			} else if err != nil || !strings.Contains(out, tc.want) {
				t.Fatalf("err = %v, output lacks %q:\n%s", err, tc.want, out)
			}
			if _, statErr := os.Stat(seen); !errors.Is(statErr, os.ErrNotExist) {
				t.Errorf("the packaged mda ran: %v", statErr)
			}
		})
	}
}

// With MDA_RUNTIME_VERSION set by a launcher, --version names the runtime too.
func TestMDAVersionNamesTheRuntime(t *testing.T) {
	resetClaudeGlobals(t)
	t.Setenv(mda.RuntimeVersionEnv, "9.8.7")
	out, err := executeCommand(t, "mda", "--version")
	if err != nil || !strings.HasSuffix(out, "managed-deepagents 9.8.7\n") {
		t.Fatalf("got %q, %v", out, err)
	}
}
