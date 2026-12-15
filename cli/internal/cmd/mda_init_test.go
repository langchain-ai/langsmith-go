package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// mdaInitSetup moves to an empty directory with no launcher, no credentials
// and a profile whose key cannot be read: init needs none of them.
func mdaInitSetup(t *testing.T) string {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key_env": "TEAM_LANGSMITH_KEY", "api_url": "https://dev.example.com"`)
	t.Setenv("TEAM_LANGSMITH_KEY", "")
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_shell")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("MDA_RUNTIME_VERSION", "1.2.3")
	t.Setenv("MDA_INSTALL_CHANNEL", "")
	os.Unsetenv("MDA_INSTALL_CHANNEL")
	noPackagedMDA(t)
	dir := t.TempDir()
	t.Chdir(dir)
	return dir
}

func readMDAInitFile(t *testing.T, parts ...string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

// init runs here, needs no credentials, and copies none into the project.
func TestMDAInitScaffoldsAStarterProjectWithoutCredentials(t *testing.T) {
	dir := mdaInitSetup(t)
	stdout, stderr, err := runMDAConnections(t, "", "mda", "init", "my-agent", "--language", "typescript")
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, want := range []string{"│  Created my-agent/\n", "◇  Run locally\n│  cd my-agent\n│  npm install\n│  mda dev\n", "└  mda deploy\n"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr does not contain %q:\n%s", want, stderr)
		}
	}
	for _, file := range []string{"agent.ts", "instructions.md", "package.json", "tsconfig.json", "identity.ts", "sandbox/index.ts", "README.md", "AGENTS.md", ".env", ".gitignore"} {
		if _, err := os.Stat(filepath.Join(dir, "my-agent", filepath.FromSlash(file))); err != nil {
			t.Errorf("missing %s", file)
		}
	}
	env := readMDAInitFile(t, dir, "my-agent", ".env")
	if !strings.Contains(env, "\nLANGSMITH_API_KEY=\n") || strings.Contains(env, "lsv2_pt_shell") {
		t.Errorf(".env holds a credential:\n%s", env)
	}
	if strings.Contains(stderr, "seeding .env") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

func TestMDAInitFlagsShapeTheProject(t *testing.T) {
	dir := mdaInitSetup(t)
	if err := os.WriteFile(filepath.Join(dir, "prompt.md"), []byte("You answer questions about our docs.\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := runMDAConnections(t, "", "mda", "init", "-c", "github", "my-agent", "--language", "py", "--no-sandbox",
		"--memory", "agent", "--model", "anthropic:claude-sonnet-5-5", "--channels", "slack", "-c", "github", "--instructions-file", "prompt.md")
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	project := filepath.Join(dir, "my-agent")
	if got := readMDAInitFile(t, project, "instructions.md"); got != "You answer questions about our docs.\n" {
		t.Errorf("instructions.md = %q", got)
	}
	if agent := readMDAInitFile(t, project, "agent.py"); !strings.Contains(agent, `model="anthropic:claude-sonnet-5-5"`) {
		t.Errorf("agent.py:\n%s", agent)
	}
	if memory := readMDAInitFile(t, project, "memory.py"); !strings.Contains(memory, "define_memory(agent=MemoryLayer())") {
		t.Errorf("memory.py:\n%s", memory)
	}
	if env := readMDAInitFile(t, project, ".env"); !strings.Contains(env, "\nANTHROPIC_API_KEY=\n") {
		t.Errorf(".env:\n%s", env)
	}
	for _, file := range []string{"channels/github.py", "channels/slack.py"} {
		if _, err := os.Stat(filepath.Join(project, filepath.FromSlash(file))); err != nil {
			t.Errorf("missing %s", file)
		}
	}
	if _, err := os.Stat(filepath.Join(project, "sandbox")); err == nil {
		t.Error("sandbox/ was written")
	}
	if !strings.Contains(stderr, "The GitHub channel is experimental") {
		t.Errorf("stderr:\n%s", stderr)
	}
}

func TestMDAInitReadsInstructionsFromStdin(t *testing.T) {
	dir := mdaInitSetup(t)
	if _, stderr, err := runMDAConnections(t, "Piped in.", "mda", "init", "my-agent", "--language", "ts", "--instructions-file", "-"); err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if got := readMDAInitFile(t, dir, "my-agent", "instructions.md"); got != "Piped in.\n" {
		t.Errorf("instructions.md = %q", got)
	}
}

func TestMDAInitTakesTheLanguageFromTheLauncher(t *testing.T) {
	dir := mdaInitSetup(t)
	runtime := t.TempDir()
	if err := os.WriteFile(filepath.Join(runtime, "runtime.py"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MDA_INSTALL_CHANNEL", "pypi")
	t.Setenv("MDA_BUNDLED_RUNTIME_PATH", runtime)
	if _, stderr, err := runMDAConnections(t, "", "mda", "init", "my-agent"); err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if manifest := readMDAInitFile(t, dir, "my-agent", "pyproject.toml"); !strings.Contains(manifest, `"managed-deepagents==1.2.3"`) {
		t.Errorf("pyproject.toml:\n%s", manifest)
	}
}

func TestMDAInitRejectsWhatItCannotCreate(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		want  string
		input bool
	}{
		{"no name without a terminal", []string{"--language", "python"}, "project name is required without a terminal; run `mda init <name>` instead", true},
		{"no language without a terminal", []string{"demo"}, "choose a language with --language typescript or --language python", true},
		{"unknown language", []string{"demo", "--language", "rust"}, "invalid value 'rust' for '--language <LANGUAGE>' [possible values: typescript, python]", true},
		{"-i without a terminal", []string{"demo", "--language", "python", "-i"}, "coding-agent handoff requires a terminal; omit `-i` to disable it", false},
		{"--interactive without a terminal", []string{"demo", "--language", "python", "--interactive"}, "coding-agent handoff requires a terminal", false},
		{"empty name", []string{"", "--language", "python"}, "project name must not be empty", false},
		{"invalid name", []string{"1bad", "--language", "python"}, `project name "1bad" is not a valid agent name; use [a-zA-Z][a-zA-Z0-9_-]* (e.g. my-agent)`, false},
		{"existing destination", []string{"taken", "--language", "python"}, "already exists; remove it or run `mda init` with another name", false},
		{"unknown channel", []string{"demo", "--language", "python", "--channel", "discord"}, "invalid value 'discord' for '--channel <CHANNEL>' [possible values: slack, github, linear]", true},
		{"unknown memory", []string{"demo", "--language", "python", "--memory", "user"}, "invalid value 'user' for '--memory <SCOPE>' [possible values: agent, none]", true},
		{"a model that cannot be written", []string{"demo", "--language", "python", "--model", `openai:gpt", tools: []`}, "contains characters that cannot be written into an agent file", false},
		{"missing instructions file", []string{"demo", "--language", "python", "--instructions-file", "absent.md"}, "failed to read instructions from absent.md: ", true},
		{"instructions twice", []string{"demo", "--instructions", "x", "--instructions-file", "f"}, "the argument '--instructions <TEXT>' cannot be used with '--instructions-file <PATH>'", true},
		{"--from with -i", []string{"demo", "--from", "agent-1", "-i"}, "the argument '--from <AGENT_ID>' cannot be used with '--interactive'", true},
		{"--from with --instructions", []string{"demo", "--from", "agent-1", "--instructions", "x"}, "the argument '--from <AGENT_ID>' cannot be used with '--instructions <TEXT>'", true},
		{"--from with --instructions-file", []string{"demo", "--from", "agent-1", "--instructions-file", "f"}, "the argument '--from <AGENT_ID>' cannot be used with '--instructions-file <PATH>'", true},
		{"--from with --memory", []string{"demo", "--from", "agent-1", "--memory", "agent"}, "the argument '--from <AGENT_ID>' cannot be used with '--memory <SCOPE>'", true},
		{"--from with --model", []string{"demo", "--from", "agent-1", "--model", "openai:gpt-5.5"}, "the argument '--from <AGENT_ID>' cannot be used with '--model <SPEC>'", true},
		{"--from with --no-sandbox", []string{"demo", "--from", "agent-1", "--no-sandbox"}, "the argument '--from <AGENT_ID>' cannot be used with '--no-sandbox'", true},
		{"--from with --channel", []string{"demo", "--from", "agent-1", "-c", "slack"}, "the argument '--from <AGENT_ID>' cannot be used with '--channel <CHANNEL>'", true},
		{"--from with --channels", []string{"demo", "--from", "agent-1", "--channels", "slack"}, "the argument '--from <AGENT_ID>' cannot be used with '--channel <CHANNEL>'", true},
		{"--from-snapshot with --model", []string{"demo", "--from-snapshot", "snap", "--model", "openai:gpt-5.5"}, "the argument '--from-snapshot <DIR>' cannot be used with '--model <SPEC>'", true},
		{"--from with --from-snapshot", []string{"demo", "--from", "agent-1", "--from-snapshot", "snap"}, "the argument '--from <AGENT_ID>' cannot be used with '--from-snapshot <DIR>'", true},
		{"--workspace-id without --from", []string{"demo", "--workspace-id", "ws"}, "the following required arguments were not provided:\n  --from <AGENT_ID>", true},
		{"--host-url without --from", []string{"demo", "--host-url", "http://127.0.0.1:9"}, "the following required arguments were not provided:\n  --from <AGENT_ID>", true},
		{"--env-file without --from", []string{"demo", "--env-file", ".env"}, "the following required arguments were not provided:\n  --from <AGENT_ID>", true},
		{"--from-snapshot with --workspace-id", []string{"demo", "--from-snapshot", "snap", "--workspace-id", "ws"}, "the argument '--from-snapshot <DIR>' cannot be used with '--workspace-id <WORKSPACE_ID>'", true},
		{"the removed --identity", []string{"acme", "--identity"}, "identity", false},
		{"the removed --scope", []string{"acme", "--scope", "user"}, "scope", false},
		{"two names", []string{"a", "b"}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := mdaInitSetup(t)
			if err := os.Mkdir(filepath.Join(dir, "taken"), 0o755); err != nil {
				t.Fatal(err)
			}
			_, stderr, err := runMDAConnections(t, "", append([]string{"mda", "init"}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q\nstderr:\n%s", err, tc.want, stderr)
			}
			if tc.input && exitcode.For(err) != exitcode.Input {
				t.Errorf("exit code = %d, want %d", exitcode.For(err), exitcode.Input)
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != 1 {
				t.Errorf("something was written: %v", entries)
			}
			// A model is only checked once the files are written, as in the Rust CLI.
			if tc.name != "a model that cannot be written" && strings.Contains(stderr, "┌") {
				t.Errorf("the session opened before the failure:\n%s", stderr)
			}
		})
	}
}

func TestMDAInitHelpDocumentsItsFlags(t *testing.T) {
	mdaInitSetup(t)
	stdout, stderr, err := runMDAConnections(t, "", "mda", "init", "--help")
	if err != nil {
		t.Fatal(err)
	}
	help := stdout + stderr
	for _, want := range []string{
		"-i, --interactive", "Offer a coding-agent handoff after scaffolding", "asked for when omitted",
		"-c, --channel", "--channels", "slack, github, linear", "--language", "--instructions-file", "--memory", "--model", "--no-sandbox",
		"--from ", "--workspace-id", "--env-file",
	} {
		if !strings.Contains(help, want) {
			t.Errorf("help does not contain %q:\n%s", want, help)
		}
	}
	for _, hidden := range []string{"--from-snapshot", "--host-url"} {
		if strings.Contains(help, hidden) {
			t.Errorf("help shows %s", hidden)
		}
	}
}
