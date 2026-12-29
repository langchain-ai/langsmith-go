package mda

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sandboxProxyTestCallbacks = `[tool.mda]
runtime = "sandbox"

[[tool.mda.sandbox.proxy.callbacks]]
match_hosts = ["api.github.com", "github.com"]
url = "https://robin.example/proxy"
ttl_seconds = 300
full_request = true
attribution_headers = ["x-run"]
`

func sandboxProxyTestConfig(t *testing.T, toml string, runtime AgentRuntime) (string, error) {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "pyproject.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	return sandboxProxyDockerfileLine(root, runtime)
}

func TestSandboxProxyCallbacksBecomeTheImageLabel(t *testing.T) {
	line, err := sandboxProxyTestConfig(t, sandboxProxyTestCallbacks, AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	prefix := "LABEL " + sandboxProxyLabel + "='"
	if !strings.HasPrefix(line, prefix) || !strings.HasSuffix(line, "'") {
		t.Fatalf("line = %q", line)
	}
	got := strings.TrimSuffix(strings.TrimPrefix(line, prefix), "'")
	want := `{"callbacks":[{"match_hosts":["api.github.com","github.com"],"url":"https://robin.example/proxy","ttl_seconds":300,"full_request":true,"attribution_headers":["x-run"]}]}`
	if got != want {
		t.Fatalf("label = %s\nwant    %s", got, want)
	}
	if !json.Valid([]byte(got)) {
		t.Fatal("not JSON")
	}
	// Any form of TOML integer, as the Rust CLI's toml_edit reads them.
	underscored := strings.Replace(sandboxProxyTestCallbacks, "ttl_seconds = 300", "ttl_seconds = 3_00", 1)
	if again, err := sandboxProxyTestConfig(t, underscored, AgentRuntimeSandbox); err != nil || again != line {
		t.Fatalf("ttl_seconds = 3_00: line = %q, err = %v", again, err)
	}
}

func TestSandboxProxyNoSectionNoLabel(t *testing.T) {
	line, err := sandboxProxyTestConfig(t, "[tool.mda]\nruntime = \"sandbox\"\n", AgentRuntimeSandbox)
	if err != nil || line != "" {
		t.Fatalf("line = %q, err = %v", line, err)
	}
}

func TestSandboxProxyRefusals(t *testing.T) {
	cases := map[string]struct {
		toml    string
		runtime AgentRuntime
		want    string
	}{
		"agent server": {sandboxProxyTestCallbacks, AgentRuntimeAgentServer, "this build is for an Agent Server"},
		"headers":      {strings.Replace(sandboxProxyTestCallbacks, "ttl_seconds = 300\n", "ttl_seconds = 300\nrequest_headers = { a = \"b\" }\n", 1), AgentRuntimeSandbox, "sets request_headers"},
		"http":         {strings.Replace(sandboxProxyTestCallbacks, "https://robin.example", "http://robin.example", 1), AgentRuntimeSandbox, "https://"},
		"no ttl":       {strings.Replace(sandboxProxyTestCallbacks, "ttl_seconds = 300\n", "", 1), AgentRuntimeSandbox, "needs `ttl_seconds`"},
		"short ttl":    {strings.Replace(sandboxProxyTestCallbacks, "ttl_seconds = 300\n", "ttl_seconds = 59\n", 1), AgentRuntimeSandbox, "ttl_seconds must be an integer from 60 to 3600"},
		"long ttl":     {strings.Replace(sandboxProxyTestCallbacks, "ttl_seconds = 300\n", "ttl_seconds = 3601\n", 1), AgentRuntimeSandbox, "ttl_seconds must be an integer from 60 to 3600"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := sandboxProxyTestConfig(t, c.toml, c.runtime)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestASandboxDeclarationTakesTheBranchOfTheBuildsTarget(t *testing.T) {
	source := "from managed_deepagents import define_sandbox, deployment_runtime\n" +
		"if deployment_runtime() == \"sandbox\":\n" +
		"    sandbox = define_sandbox(default_timeout=60)\n" +
		"else:\n" +
		"    sandbox = define_sandbox(default_timeout=60, resolve=pick, vcpus=2)\n"
	config, err := ExtractPythonSandboxConfig(source, "sandbox/__init__.py", "sandbox", nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(config); string(got) != `{"default_timeout":60}` {
		t.Fatalf("sandbox branch = %s", got)
	}
	selected, err := ExtractPythonSandboxConfig(source, "sandbox/__init__.py", "agent-server", []string{"vcpus"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(selected); string(got) != `{"vcpus":2}` {
		t.Fatalf("agent-server branch = %s", got)
	}
}

const sandboxProxyTestOutbound = `[tool.mda]
runtime = "sandbox"

[tool.mda.sandbox.proxy.outbound]
url = "https://robin.example/outbound"
intercept_https = true
ttl_seconds = 60
timeout_seconds = 5
`

func TestSandboxProxyOutboundBecomesTheImageLabel(t *testing.T) {
	line, err := sandboxProxyTestConfig(t, sandboxProxyTestOutbound, AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	got := strings.TrimSuffix(strings.TrimPrefix(line, "LABEL "+sandboxProxyLabel+"='"), "'")
	want := `{"outbound":{"url":"https://robin.example/outbound","intercept_https":true,"ttl_seconds":60,"timeout_seconds":5}}`
	if got != want {
		t.Fatalf("label = %s\nwant    %s", got, want)
	}

	both := sandboxProxyTestCallbacks + "\n[tool.mda.sandbox.proxy.outbound]\nurl = \"https://h.example\"\n"
	line, err = sandboxProxyTestConfig(t, both, AgentRuntimeSandbox)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(line, `"callbacks":[{`) || !strings.Contains(line, `"outbound":{"url":"https://h.example"}`) {
		t.Fatalf("line = %s", line)
	}
}

func TestSandboxProxyOutboundRefusals(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"headers":     {"intercept_https = true\n", "request_headers = { a = \"b\" }\n", "sets request_headers"},
		"timeout":     {"timeout_seconds = 5\n", "timeout_seconds = 31\n", "timeout_seconds must be an integer from 1 to 30"},
		"ttl":         {"ttl_seconds = 60\n", "ttl_seconds = -1\n", "ttl_seconds must be an integer from 0 to 3600"},
		"http":        {"https://robin.example", "http://robin.example", "https://"},
		"unknown key": {"intercept_https = true\n", "full_request = true\n", "sets `full_request`"},
		"no url":      {"url = \"https://robin.example/outbound\"\n", "", "needs `url`"},
		"intercept":   {"intercept_https = true\n", "intercept_https = \"yes\"\n", "intercept_https must be true or false"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := sandboxProxyTestConfig(t, strings.Replace(sandboxProxyTestOutbound, c.from, c.to, 1), AgentRuntimeSandbox)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}
