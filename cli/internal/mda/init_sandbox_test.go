package mda

// Port of the tests in crates/mda/src/init/sandbox.rs.

import (
	"strings"
	"testing"
)

const (
	initTestSandboxPY = "__MDA_SANDBOX_STDLIB__from managed_deepagents import __MDA_SANDBOX_IMPORTS__define_sandbox\n\nsandbox = define_sandbox(\n__MDA_SANDBOX_OPTIONS__)\n"
	initTestSandboxTS = "import { __MDA_SANDBOX_IMPORTS__defineSandbox } from \"managed-deepagents\";\n\nexport const sandbox = defineSandbox({\n__MDA_SANDBOX_OPTIONS__});\n"
)

func initTestSandboxOptions(t *testing.T) *SandboxOptions {
	t.Helper()
	snapshot := "snap-1"
	idle := uint64(1200)
	providerRule, err := parseSerdeJSON(`{"name": "aws", "type": "aws", "enabled": true}`)
	if err != nil {
		t.Fatal(err)
	}
	return &SandboxOptions{
		SnapshotID:     &snapshot,
		IdleTTLSeconds: &idle,
		EnvVars:        map[string]string{"LOG_LEVEL": "debug"},
		AccessControl:  &AccessControl{Kind: AccessControlAllowList, Hosts: []string{"api.acme.dev"}},
		Rules: []ProxyRule{{
			Name:       "api-acme-dev",
			MatchHosts: []string{"api.acme.dev"},
			Headers: []ProxyHeader{
				{Name: "X-Api-Key", Value: HeaderValue{Kind: HeaderValueWorkspaceSecret, WorkspaceSecret: "{ACME_KEY}"}},
				{Name: "Authorization", Value: HeaderValue{
					Kind:       HeaderValueConnection,
					Connection: Connection{Slug: "acme", Owner: ConnectionOwnerUser},
					Format:     ConnectionFormat{Kind: ConnectionFormatBearer},
				}},
			},
		}},
		ProviderRules: []any{providerRule},
	}
}

func TestInitSandboxNoOptionsKeepsTheStarterArguments(t *testing.T) {
	if got, want := sandboxModule(initTestSandboxPY, nil, Python), "from managed_deepagents import define_sandbox\n\nsandbox = define_sandbox(\n    # Reclaim idle sandboxes after 10 minutes.\n    idle_ttl_seconds=600,\n    # Default per-command timeout, in seconds.\n    default_timeout=600,\n)\n"; got != want {
		t.Errorf("python:\n%s", got)
	}
	if got, want := sandboxModule(initTestSandboxTS, nil, TypeScript), "import { defineSandbox } from \"managed-deepagents\";\n\nexport const sandbox = defineSandbox({\n  // Reclaim idle sandboxes after 10 minutes.\n  idleTtlSeconds: 600,\n  // Default per-command timeout, in seconds.\n  defaultTimeout: 600,\n});\n"; got != want {
		t.Errorf("typescript:\n%s", got)
	}
}

func TestInitSandboxPythonModuleWritesEveryOption(t *testing.T) {
	want := "import os\n" +
		"\n" +
		"from managed_deepagents import bearer, connections, define_sandbox\n" +
		"\n" +
		"sandbox = define_sandbox(\n" +
		"    snapshot_id=\"snap-1\",\n" +
		"    idle_ttl_seconds=1200,\n" +
		"    # Default per-command timeout, in seconds.\n" +
		"    default_timeout=600,\n" +
		"    run_config={\"env_vars\": {\"LOG_LEVEL\": os.environ.get(\"SANDBOX_ENV_LOG_LEVEL\", \"\")}},\n" +
		"    proxy_config={\n" +
		"        \"access_control\": {\"allow_list\": [\"api.acme.dev\"]},\n" +
		"        \"rules\": [\n" +
		"            {\n" +
		"                \"name\": \"api-acme-dev\",\n" +
		"                \"match_hosts\": [\"api.acme.dev\"],\n" +
		"                \"headers\": [\n" +
		"                    {\"name\": \"X-Api-Key\", \"type\": \"workspace_secret\", \"value\": \"{ACME_KEY}\"},\n" +
		"                    {\"name\": \"Authorization\", \"value\": bearer(connections.get(\"acme\", {\"type\": \"user\"}))},\n" +
		"                ],\n" +
		"            },\n" +
		"            {\"name\": \"aws\", \"type\": \"aws\", \"enabled\": True},\n" +
		"        ],\n" +
		"    },\n" +
		")\n"
	if got := sandboxModule(initTestSandboxPY, initTestSandboxOptions(t), Python); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestInitSandboxTypeScriptModuleWritesEveryOption(t *testing.T) {
	want := "import { bearer, connections, defineSandbox } from \"managed-deepagents\";\n" +
		"\n" +
		"export const sandbox = defineSandbox({\n" +
		"  snapshotId: \"snap-1\",\n" +
		"  idleTtlSeconds: 1200,\n" +
		"  // Default per-command timeout, in seconds.\n" +
		"  defaultTimeout: 600,\n" +
		"  runConfig: { \"env_vars\": { \"LOG_LEVEL\": process.env[\"SANDBOX_ENV_LOG_LEVEL\"] ?? \"\" } },\n" +
		"  proxyConfig: {\n" +
		"    \"access_control\": { \"allow_list\": [\"api.acme.dev\"] },\n" +
		"    \"rules\": [\n" +
		"      {\n" +
		"        \"name\": \"api-acme-dev\",\n" +
		"        \"match_hosts\": [\"api.acme.dev\"],\n" +
		"        \"headers\": [\n" +
		"          { \"name\": \"X-Api-Key\", \"type\": \"workspace_secret\", \"value\": \"{ACME_KEY}\" },\n" +
		"          { \"name\": \"Authorization\", \"value\": bearer(connections.get(\"acme\", { type: \"user\" })) },\n" +
		"        ],\n" +
		"      },\n" +
		"      { \"name\": \"aws\", \"type\": \"aws\", \"enabled\": true },\n" +
		"    ],\n" +
		"  },\n" +
		"});\n"
	if got := sandboxModule(initTestSandboxTS, initTestSandboxOptions(t), TypeScript); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestInitSandboxBasicAndRawConnectionsImportWhatTheyUse(t *testing.T) {
	options := initTestSandboxOptions(t)
	git := Connection{Slug: "git", Owner: ConnectionOwnerAgent}
	options.Rules[0].Headers = []ProxyHeader{
		{Name: "Authorization", Value: HeaderValue{
			Kind: HeaderValueConnection, Connection: git,
			Format: ConnectionFormat{Kind: ConnectionFormatBasic, Username: "x-access-token"},
		}},
		{Name: "X-Token", Value: HeaderValue{Kind: HeaderValueConnection, Connection: git, Format: ConnectionFormat{Kind: ConnectionFormatRaw}}},
	}
	options.EnvVars = nil
	module := sandboxModule(initTestSandboxPY, options, Python)
	if !strings.HasPrefix(module, "from managed_deepagents import basic, connections, define_sandbox\n") {
		t.Errorf("%s", module)
	}
	for _, want := range []string{
		"{\"name\": \"Authorization\", \"value\": basic(\"x-access-token\", connections.get(\"git\", {\"type\": \"agent\"}))},",
		"{\"name\": \"X-Token\", \"value\": connections.get(\"git\", {\"type\": \"agent\"})},",
	} {
		if !strings.Contains(module, want) {
			t.Errorf("missing %s in:\n%s", want, module)
		}
	}
}

func TestInitSandboxTemplateHeadersAndCommentedOutRules(t *testing.T) {
	options := initTestSandboxOptions(t)
	options.EnvVars = nil
	options.Rules[0].Headers = []ProxyHeader{{Name: "Authorization", Value: HeaderValue{
		Kind:       HeaderValueConnection,
		Connection: Connection{Slug: "github", Owner: ConnectionOwnerAgent},
		Format:     ConnectionFormat{Kind: ConnectionFormatTemplate, Template: "token {token}"},
	}}}
	note := "Create `github` first."
	options.Rules[0].CommentedOut = &note
	python := sandboxModule(initTestSandboxPY, options, Python)
	if !strings.HasPrefix(python, "from managed_deepagents import connections, credential_template, define_sandbox\n") {
		t.Errorf("%s", python)
	}
	for _, want := range []string{
		"            # Create `github` first.\n            # {\n                # \"name\": \"api-acme-dev\",\n",
		"# {\"name\": \"Authorization\", \"value\": credential_template(\"token {token}\", connections.get(\"github\", {\"type\": \"agent\"}))},",
	} {
		if !strings.Contains(python, want) {
			t.Errorf("missing %s in:\n%s", want, python)
		}
	}
	typescript := sandboxModule(initTestSandboxTS, options, TypeScript)
	for _, want := range []string{
		"credentialTemplate(\"token {token}\", connections.get(\"github\", { type: \"agent\" }))",
		"      // Create `github` first.\n      // {\n",
	} {
		if !strings.Contains(typescript, want) {
			t.Errorf("missing %s in:\n%s", want, typescript)
		}
	}
}
