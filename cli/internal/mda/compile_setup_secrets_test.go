package mda

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func setupSecretsTestConfig(t *testing.T, toml string, runtime AgentRuntime) ([]string, error) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return setupSecretsConfig(root, runtime)
}

const setupSecretsTestToml = "[tool.mda]\nruntime = \"sandbox\"\n\n[tool.mda.sandbox]\nsetup_secrets = [%s]\n"

func TestSetupSecretsAreReadSortedOnce(t *testing.T) {
	names, err := setupSecretsTestConfig(t,
		strings.Replace(setupSecretsTestToml, "%s", `"MDA_SETUP_GITHUB_TOKEN", "A_TOKEN", "A_TOKEN"`, 1), AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A_TOKEN", "MDA_SETUP_GITHUB_TOKEN"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v, want %v", names, want)
	}
	none, err := setupSecretsTestConfig(t, "[tool.mda]\nruntime = \"sandbox\"\n", AgentRuntimeSandbox)
	if err != nil || none != nil {
		t.Fatalf("no key: %v, %v", none, err)
	}
}

func TestSetupSecretsRefusals(t *testing.T) {
	cases := map[string]struct {
		list    string
		runtime AgentRuntime
		want    string
	}{
		"agent server": {`"A_TOKEN"`, AgentRuntimeAgentServer, "this build is for an Agent Server"},
		"not a name":   {`"not-a-name"`, AgentRuntimeSandbox, "isn't an environment variable's name"},
		"reserved":     {`"LANGSMITH_API_KEY"`, AgentRuntimeSandbox, "LangSmith or the CLI sets"},
		"not a string": {`1`, AgentRuntimeSandbox, "must be an array of secret names"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := setupSecretsTestConfig(t, strings.Replace(setupSecretsTestToml, "%s", c.list, 1), c.runtime)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestSetupSecretsAreSentForTheBuildAlone(t *testing.T) {
	secrets := []Secret{{Name: "A_TOKEN", Value: "a"}, {Name: "OPENAI_API_KEY", Value: "sk"}}
	marked, err := markSetupSecrets(secrets, []string{"A_TOKEN"}, AgentRuntimeSandbox, ".env")
	if err != nil {
		t.Fatal(err)
	}
	if marked[0].Build == nil || !*marked[0].Build || marked[0].Runtime == nil || *marked[0].Runtime {
		t.Errorf("A_TOKEN = %+v, want build only", marked[0])
	}
	if marked[1].Build == nil || *marked[1].Build || marked[1].Runtime == nil || !*marked[1].Runtime {
		t.Errorf("OPENAI_API_KEY = %+v, want runtime only (build: false, runtime: true)", marked[1])
	}
	if secrets[0].Build != nil {
		t.Error("the caller's secrets were changed")
	}
	// Removing every name from setup_secrets on a sandbox deployment still marks remaining secrets
	// runtime-only so a previously build-only secret is restored on redeploy.
	restored, err := markSetupSecrets(secrets, nil, AgentRuntimeSandbox, ".env")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range restored {
		if s.Build == nil || *s.Build || s.Runtime == nil || !*s.Runtime {
			t.Errorf("%s = %+v, want build: false, runtime: true", s.Name, s)
		}
	}
	// Agent Server deploys leave flags unset.
	agentServer, err := markSetupSecrets(secrets, nil, AgentRuntimeAgentServer, ".env")
	if err != nil {
		t.Fatal(err)
	}
	if agentServer[0].Build != nil || agentServer[0].Runtime != nil {
		t.Errorf("Agent Server secret = %+v, want flags left unset", agentServer[0])
	}
	_, err = markSetupSecrets(secrets, []string{"MISSING", "A_TOKEN", "GONE"}, AgentRuntimeSandbox, ".env")
	if err == nil || !strings.Contains(err.Error(), "names GONE and MISSING, which .env doesn't set") {
		t.Fatalf("err = %v", err)
	}
}
