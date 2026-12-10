package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// enableSetupHint turns the hint on for a run under the given coding agent
// ("" for none), with an empty home, cache and working directory.
func enableSetupHint(t *testing.T, agent string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, env := range []string{"CLAUDECODE", "CODEX_SANDBOX", "CODEX_SANDBOX_NETWORK_DISABLED", "CURSOR_AGENT", "DCODE",
		"CLAUDE_CONFIG_DIR", "CODEX_HOME", "LANGSMITH_SKILL", "CI", setupHintOffEnv} {
		t.Setenv(env, "")
	}
	switch agent {
	case "claude-code":
		t.Setenv("CLAUDECODE", "1")
	case "codex":
		t.Setenv("CODEX_SANDBOX", "seatbelt")
	}
	t.Chdir(t.TempDir())
	setupHintEnabled = true
	t.Cleanup(func() { setupHintEnabled = false })
	return home
}

func TestSetupHint(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	})
	list := []string{"--api-url", server.URL, "--api-key", "test-key", "projects", "list"}
	const hint = "LangSmith skills aren't installed for"

	tests := []struct {
		name    string
		agent   string
		args    []string
		env     map[string]string
		install func(t *testing.T, home string)
		want    string
	}{
		{name: "Claude Code without skills", agent: "claude-code", args: list, want: "Tip: LangSmith skills aren't installed for Claude Code. Run 'langsmith setup' to add them."},
		{name: "Codex without skills", agent: "codex", args: list, want: "installed for Codex"},
		{name: "JSON output", agent: "claude-code", args: append([]string{"--format", "json"}, list...), want: `"notice":"setup"`},
		{name: "not under an agent", args: list},
		{name: "--skill passed", agent: "claude-code", args: append([]string{"--skill", "langchain-agent-tracing"}, list...)},
		{name: "--skill on a generated command", agent: "claude-code", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--skill", "x", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}},
		{name: "LANGSMITH_SKILL set", agent: "claude-code", args: list, env: map[string]string{"LANGSMITH_SKILL": "x"}},
		{name: "CI", agent: "claude-code", args: list, env: map[string]string{"CI": "true"}},
		{name: "turned off", agent: "claude-code", args: list, env: map[string]string{setupHintOffEnv: "1"}},
		{name: "setup itself", agent: "claude-code", args: []string{"setup", "--help"}},
		{name: "Claude Code plugin installed for the user", agent: "claude-code", args: list, install: func(t *testing.T, home string) {
			writeTestFile(t, filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), `{"plugins":{"`+skillsClaudePluginRef+`":[{"scope":"user"}]}}`)
		}},
		{name: "Claude Code plugin installed for this project", agent: "claude-code", args: list, install: func(t *testing.T, home string) {
			cwd, err := os.Getwd()
			if err != nil {
				t.Fatal(err)
			}
			registry, err := json.Marshal(map[string]any{"plugins": map[string]any{skillsClaudePluginRef: []map[string]string{{"scope": "project", "projectPath": cwd}}}})
			if err != nil {
				t.Fatal(err)
			}
			writeTestFile(t, filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), string(registry))
		}},
		{name: "Claude Code plugin installed only for another project", agent: "claude-code", args: list, want: "installed for Claude Code", install: func(t *testing.T, home string) {
			writeTestFile(t, filepath.Join(home, ".claude", "plugins", "installed_plugins.json"), `{"plugins":{"`+skillsClaudePluginRef+`":[{"scope":"project","projectPath":"/somewhere/else"}]}}`)
		}},
		{name: "Codex skills in the user directory", agent: "codex", args: list, install: func(t *testing.T, home string) {
			writeTestFile(t, filepath.Join(home, ".codex", "skills", "langchain-agent-tracing", "SKILL.md"), "---\nname: x\n---\n")
		}},
		{name: "Claude Code skills in the project", agent: "claude-code", args: list, install: func(t *testing.T, _ string) {
			writeTestFile(t, filepath.Join(".claude", "skills", "langsmith-trace", "SKILL.md"), "---\nname: x\n---\n")
		}},
		{name: "Claude Code skills at the repository root, run from a subdirectory", agent: "claude-code", args: list, install: func(t *testing.T, _ string) {
			writeTestFile(t, filepath.Join(".git", "HEAD"), "ref: refs/heads/main\n")
			writeTestFile(t, filepath.Join(".claude", "skills", "langsmith-trace", "SKILL.md"), "---\nname: x\n---\n")
			if err := os.MkdirAll(filepath.Join("sub", "dir"), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Chdir(filepath.Join("sub", "dir"))
		}},
		{name: "Codex skills in the shared user directory", agent: "codex", args: list, install: func(t *testing.T, home string) {
			writeTestFile(t, filepath.Join(home, ".agents", "skills", "langchain-agent-tracing", "SKILL.md"), "---\nname: x\n---\n")
		}},
		{name: "generated command defaults to JSON", agent: "claude-code", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: `"notice":"setup"`},
		{name: "generated command with --format pretty", agent: "claude-code", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--format", "pretty", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: "Tip: LangSmith skills"},
		{name: "--yes on a generated delete", agent: "claude-code", args: []string{"--api-url", server.URL, "--api-key", "test-key", "annotation-queues", "delete", "--queue-id", "11111111-1111-1111-1111-111111111111", "--yes"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := enableSetupHint(t, test.agent)
			for k, v := range test.env {
				t.Setenv(k, v)
			}
			if test.install != nil {
				test.install(t, home)
			}
			stderr := runFailingCommand(t, test.args...)
			if test.want == "" {
				if strings.Contains(stderr, hint) || strings.Contains(stderr, `"notice":"setup"`) {
					t.Fatalf("stderr = %q, want no setup hint", stderr)
				}
				return
			}
			if !strings.Contains(stderr, test.want) {
				t.Fatalf("stderr = %q, want it to contain %q", stderr, test.want)
			}
		})
	}

	// The hint shows once a day per agent.
	t.Run("once a day", func(t *testing.T) {
		enableSetupHint(t, "claude-code")
		if stderr := runFailingCommand(t, list...); !strings.Contains(stderr, hint) {
			t.Fatalf("first run stderr = %q, want the hint", stderr)
		}
		if stderr := runFailingCommand(t, list...); strings.Contains(stderr, hint) {
			t.Fatalf("second run stderr = %q, want no hint", stderr)
		}
		t.Setenv("CLAUDECODE", "")
		t.Setenv("CODEX_SANDBOX", "seatbelt")
		if stderr := runFailingCommand(t, list...); !strings.Contains(stderr, "installed for Codex") {
			t.Fatalf("other agent stderr = %q, want its own hint", stderr)
		}
	})
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSkillsInstalledHeader(t *testing.T) {
	var got []string
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Values("X-LangSmith-CLI-Skills-Installed")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	})
	list := []string{"--api-url", server.URL, "--api-key", "test-key", "projects", "list"}

	tests := []struct {
		name    string
		agent   string
		install func(t *testing.T, home string)
		want    []string
	}{
		{name: "agent without skills", agent: "claude-code", want: []string{"false"}},
		{name: "agent with skills", agent: "codex", install: func(t *testing.T, home string) {
			writeTestFile(t, filepath.Join(home, ".codex", "skills", "langchain-agent-tracing", "SKILL.md"), "---\nname: x\n---\n")
		}, want: []string{"true"}},
		{name: "not under an agent"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := enableSetupHint(t, test.agent)
			if test.install != nil {
				test.install(t, home)
			}
			got = nil
			runFailingCommand(t, list...)
			if strings.Join(got, ",") != strings.Join(test.want, ",") {
				t.Fatalf("X-LangSmith-CLI-Skills-Installed = %q, want %q", got, test.want)
			}
		})
	}
}
