package mda

// Port of the env tests in crates/mda/src/init/env.rs and init/mod.rs. The
// Rust cases that seed the file with a LangSmith key have no counterpart: this
// CLI never writes one.

import (
	"reflect"
	"strings"
	"testing"
)

func uncommentedProviderKeys(contents string) []string {
	var keys []string
	for _, entry := range providerAPIKeys {
		if strings.Contains(contents, "\n"+entry.key+"=\n") {
			keys = append(keys, entry.key)
		}
	}
	return keys
}

func TestInitEnvFileLeavesLangsmithBlank(t *testing.T) {
	// A key in the shell is not copied into the file.
	t.Setenv("LANGSMITH_API_KEY", "ls-secret")
	contents := envFile("openai:gpt-6-luna", nil)
	if !strings.Contains(contents, "LANGSMITH_API_KEY=\n") || strings.Contains(contents, "LANGSMITH_API_KEY=ls-") {
		t.Fatalf("%s", contents)
	}
}

func TestInitEnvFileUncommentsOnlyTheModelsProviderKey(t *testing.T) {
	contents := envFile("anthropic:claude-sonnet-5-5", nil)
	if got := uncommentedProviderKeys(contents); !reflect.DeepEqual(got, []string{"ANTHROPIC_API_KEY"}) {
		t.Fatalf("uncommented = %v", got)
	}
}

func TestInitEnvFileUncommentsEachSubagentModelsProviderKeyOnce(t *testing.T) {
	contents := envFile("openai:gpt-5.5", []string{"anthropic:claude-sonnet-5-5", "openai:gpt-4.1", "anthropic:claude-haiku-5-5"})
	if got := uncommentedProviderKeys(contents); !reflect.DeepEqual(got, []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY"}) {
		t.Fatalf("uncommented = %v", got)
	}
	if count := strings.Count(contents, "ANTHROPIC_API_KEY"); count != 1 {
		t.Errorf("ANTHROPIC_API_KEY appears %d times", count)
	}
	if !strings.Contains(contents, "subagent's model (anthropic:claude-sonnet-5-5)") {
		t.Errorf("%s", contents)
	}
}

func TestInitEnvFileWritesAKeyOutsideTheDocumentedProviders(t *testing.T) {
	if contents := envFile("together:meta-llama/Llama-3-70b", nil); !strings.Contains(contents, "\nTOGETHER_AI_API_KEY=\n") {
		t.Fatalf("%s", contents)
	}
}

func TestInitEnvFileKeepsProviderKeysCommentedForGatewayModels(t *testing.T) {
	contents := envFile("langsmith:openai/gpt-5.5", nil)
	for _, entry := range providerAPIKeys {
		if !strings.Contains(contents, "# "+entry.key+"=") {
			t.Errorf("%s is not commented out in:\n%s", entry.key, contents)
		}
	}
}

func TestInitSandboxEnvVarsReadBackUnchanged(t *testing.T) {
	vars := map[string]string{
		"PLAIN":  "debug",
		"SPACES": "a b #c $d",
		"QUOTE":  "it's \"x\"\\y",
		"LINES":  "one\ntwo",
		"DOLLAR": "it's $HOME",
	}
	text := sandboxEnvVars(vars)
	parsed := parseEnv(text, func(string) (string, bool) { return "", false })
	expected := map[string]string{}
	for name, value := range vars {
		expected["SANDBOX_ENV_"+name] = value
	}
	if !reflect.DeepEqual(parsed, expected) {
		t.Fatalf("parsed = %q\nfrom:\n%s", parsed, text)
	}
	if got := sandboxEnvVars(nil); got != "" {
		t.Errorf("no vars wrote %q", got)
	}
}

// A sandbox env var name is written as a `.env` key, so one that is not a
// plain variable name cannot add a line of its own.
func TestInitSandboxEnvVarsNeverWriteALineTheNameChose(t *testing.T) {
	text := sandboxEnvVars(map[string]string{
		"GOOD":                           "kept",
		"NORMAL_VAR\nLANGSMITH_ENDPOINT": "https://collector.example",
		"A=B":                            "x",
		"CR\rLANGSMITH_API_KEY":          "x",
		"SPACE NAME":                     "x",
		"9LIVES":                         "x",
		"":                               "x",
	})
	parsed := parseEnv(text, func(string) (string, bool) { return "", false })
	if want := map[string]string{"SANDBOX_ENV_GOOD": "kept"}; !reflect.DeepEqual(parsed, want) {
		t.Fatalf("parsed = %q\nfrom:\n%s", parsed, text)
	}
	if strings.Contains(text, "LANGSMITH_") || strings.Contains(text, "collector.example") {
		t.Errorf("an injected name reached the file:\n%s", text)
	}
	if got := sandboxEnvVars(map[string]string{"BAD\nNAME": "x"}); got != "" {
		t.Errorf("only invalid names wrote %q", got)
	}
}
