package cmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// mdaEvalsProject is a TypeScript Deep Agent project the test runs in, with
// no LangSmith credentials anywhere and a LangSmith endpoint that counts the
// requests it gets: the evals commands must make none.
func mdaEvalsProject(t *testing.T) (root string, requests *atomic.Int32) {
	t.Helper()
	requests = &atomic.Int32{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "the evals commands make no LangSmith request", http.StatusInternalServerError)
	}))
	t.Cleanup(server.Close)
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_url": "`+server.URL+`"`)
	t.Setenv("LANGSMITH_ENDPOINT", server.URL)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	t.Setenv(envMDABin, filepath.Join(t.TempDir(), "no-such-mda"))
	root = typeScriptBuildProject(t)
	t.Chdir(root)
	return root, requests
}

func TestMDAEvalsInitWritesTheWorkspaceWithoutCredentials(t *testing.T) {
	root, requests := mdaEvalsProject(t)
	writeMDABuildFile(t, root, ".env", "CUSTOM_TOOL_TOKEN=sentinel-secret-value\n")

	stdout, stderr, err := runMDAConnections(t, "", "mda", "evals", "init")
	if err != nil {
		t.Fatalf("mda evals init: %v\n%s", err, stderr)
	}

	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, want := range []string{
		"Eval workspace initialized",
		"config:    " + filepath.Join("evals", "harbor-job.json"),
		"Use a coding agent to create evals. Give it this prompt:",
		"Create Harbor eval tasks under evals/ using the eval-engineering skill:",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	config, err := os.ReadFile(filepath.Join(root, "evals", "harbor-job.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`"LANGSMITH_API_KEY": "${LANGSMITH_API_KEY:-}"`,
		`"CUSTOM_TOOL_TOKEN": "${CUSTOM_TOOL_TOKEN:-}"`,
	} {
		if !strings.Contains(string(config), want) {
			t.Errorf("job config lacks %s:\n%s", want, config)
		}
	}
	for _, rel := range []string{
		".mda/evals/runtime.json",
		".mda/evals/harbor-adapter/mda_harbor/__init__.py",
		".mda/evals/harbor-adapter/mda_harbor/agent.py",
		".mda/evals/harbor-adapter/mda_harbor/job_plugin.py",
		".mda/evals/harbor-adapter/mda_harbor/langsmith_plugin.py",
		".mda/evals/harbor-adapter/mda_harbor/runners/node_runner.mjs",
		".mda/evals/harbor-adapter/mda_harbor/runners/python_runner.py",
	} {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			t.Errorf("init did not write %s: %v", rel, err)
		}
	}
	// No value of the project's .env reaches anything init writes or prints.
	for _, dir := range []string{"evals", ".mda"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, entry os.DirEntry, err error) error {
			if err != nil || !entry.Type().IsRegular() {
				return err
			}
			contents, err := os.ReadFile(path)
			if err == nil && strings.Contains(string(contents), "sentinel") {
				t.Errorf("%s holds a .env value", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(stderr, "sentinel") {
		t.Errorf("stderr holds a .env value:\n%s", stderr)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("init made %d LangSmith requests", got)
	}
}

func TestMDAEvalIsAnAliasOfEvals(t *testing.T) {
	root, _ := mdaEvalsProject(t)

	if _, stderr, err := runMDAConnections(t, "", "mda", "eval", "init"); err != nil {
		t.Fatalf("mda eval init: %v\n%s", err, stderr)
	}

	if _, err := os.Stat(filepath.Join(root, "evals", "harbor-job.json")); err != nil {
		t.Error(err)
	}
	evals, _, err := NewRootCmd("test", "test").Find([]string{"mda", "eval"})
	if err != nil || evals.Name() != "evals" {
		t.Errorf("mda eval resolved to %q, err %v", evals.Name(), err)
	}
}

// --interactive needs a terminal, and says so before anything is written.
func TestMDAEvalsInitInteractiveNeedsATerminal(t *testing.T) {
	for _, flag := range []string{"--interactive", "-i"} {
		t.Run(flag, func(t *testing.T) {
			root, requests := mdaEvalsProject(t)

			_, _, err := runMDAConnections(t, "", "mda", "evals", "init", flag)

			if err == nil || !strings.Contains(err.Error(), "terminal") {
				t.Fatalf("err = %v", err)
			}
			if code := exitcode.For(err); code != exitcode.Input {
				t.Errorf("exit code = %d", code)
			}
			for _, dir := range []string{"evals", ".mda"} {
				if _, err := os.Stat(filepath.Join(root, dir)); !os.IsNotExist(err) {
					t.Errorf("%s was written: %v", dir, err)
				}
			}
			if got := requests.Load(); got != 0 {
				t.Errorf("init made %d LangSmith requests", got)
			}
		})
	}
}

// Init takes the project from the working directory and no task guidance.
func TestMDAEvalsInitTakesNoArgumentsOrTaskFlags(t *testing.T) {
	for _, args := range [][]string{
		{"smoke"},
		{"--codex"},
		{"--task", "smoke"},
		{"--model", "openai:gpt-5.2"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			root, _ := mdaEvalsProject(t)

			_, _, err := runMDAConnections(t, "", append([]string{"mda", "evals", "init"}, args...)...)

			if err == nil {
				t.Fatal("init accepted the arguments")
			}
			if _, err := os.Stat(filepath.Join(root, "evals")); !os.IsNotExist(err) {
				t.Errorf("evals was written: %v", err)
			}
		})
	}
}

func TestMDAEvalsHelpShowsInitAndHidesCompile(t *testing.T) {
	mdaEvalsProject(t)

	stdout, stderr, err := runMDAConnections(t, "", "mda", "evals", "--help")
	if err != nil {
		t.Fatal(err)
	}

	help := stdout + stderr
	if !regexp.MustCompile(`(?m)^  init\s`).MatchString(help) {
		t.Errorf("help does not list init:\n%s", help)
	}
	for _, hidden := range []string{"compile", "artifact-id"} {
		if strings.Contains(help, hidden) {
			t.Errorf("help mentions %s:\n%s", hidden, help)
		}
	}
	compile, _, err := NewRootCmd("test", "test").Find([]string{"mda", "evals", "compile"})
	if err != nil || compile.Name() != "compile" || !compile.Hidden {
		t.Fatalf("compile = %q hidden %v, err %v", compile.Name(), compile.Hidden, err)
	}
	if flag := compile.Flags().Lookup("artifact-id"); flag == nil || !flag.Hidden {
		t.Errorf("--artifact-id = %+v", flag)
	}
	if flag := compile.Flags().Lookup("model"); flag == nil || flag.Hidden {
		t.Errorf("--model = %+v", flag)
	}
}

// `evals run` is gone: Harbor runs the evals.
func TestMDAEvalsHasNoRunCommand(t *testing.T) {
	evals, _, err := NewRootCmd("test", "test").Find([]string{"mda", "evals"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, sub := range evals.Commands() {
		names = append(names, sub.Name())
	}
	if strings.Join(names, ",") != "compile,init" {
		t.Errorf("evals commands = %v", names)
	}
}

func TestMDAEvalsCompileWritesTheArtifactWithoutCredentials(t *testing.T) {
	root, requests := mdaEvalsProject(t)
	const artifactID = "5c0e7c1e-6f0c-4a55-9d4d-0b2a54a5f1aa"

	stdout, stderr, err := runMDAConnections(t, "", "mda", "evals", "compile", root, "--model", "openai:gpt-5.2", "--artifact-id", artifactID)
	if err != nil {
		t.Fatalf("mda evals compile: %v\n%s", err, stderr)
	}

	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	artifact := filepath.Join(root, ".mda", "evals", "artifacts", artifactID)
	manifest, err := os.ReadFile(filepath.Join(artifact, "mda-eval-manifest.json"))
	if err != nil {
		t.Fatalf("%v\n%s", err, stderr)
	}
	for _, want := range []string{`"model_name": "openai:gpt-5.2"`, `"model_override": "openai:gpt-5.2"`, `"schema_version": "mda.eval-artifact/v2"`} {
		if !strings.Contains(string(manifest), want) {
			t.Errorf("manifest lacks %s:\n%s", want, manifest)
		}
	}
	if !regexp.MustCompile(`"artifact_sha256": "[0-9a-f]{16}"`).Match(manifest) {
		t.Errorf("manifest has no artifact digest:\n%s", manifest)
	}
	if _, err := os.Stat(filepath.Join(artifact, "project.tar.gz")); err != nil {
		t.Error(err)
	}
	for _, want := range []string{"Eval artifact ready", filepath.Join(".mda", "evals", "artifacts", artifactID), "Model: openai:gpt-5.2"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("compile made %d LangSmith requests", got)
	}
}

func TestMDAEvalsCompileRejectsBadInput(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
		code int
	}{
		{"artifact id outside the artifacts directory", []string{"--artifact-id", "../outside"}, `invalid eval artifact ID "../outside"`, exitcode.Input},
		{"blank model", []string{"--model", "  "}, "model", exitcode.Input},
		{"repeated model", []string{"--model", "a:b", "--model", "c:d"}, "the argument '--model <MODEL>' cannot be used multiple times", 0},
		{"task flag", []string{"--task", "smoke"}, "unknown flag: --task", 0},
		{"two paths", []string{".", "other"}, "accepts at most 1 arg(s)", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root, _ := mdaEvalsProject(t)

			_, _, err := runMDAConnections(t, "", append([]string{"mda", "evals", "compile"}, tc.args...)...)

			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %s", err, tc.want)
			}
			if tc.code != 0 && exitcode.For(err) != tc.code {
				t.Errorf("exit code = %d, want %d", exitcode.For(err), tc.code)
			}
			if _, err := os.Stat(filepath.Join(root, ".mda")); !os.IsNotExist(err) {
				t.Errorf(".mda was written: %v", err)
			}
		})
	}
}
