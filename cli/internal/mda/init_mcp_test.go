package mda

// Port of the tests in crates/mda/src/init/mcp.rs.

import (
	"strings"
	"testing"
)

func initTestAgentMCP(servers []McpServer) []McpDefinition {
	return []McpDefinition{{Name: AgentMCP, Servers: servers}}
}

func initTestServers() []McpServer {
	return []McpServer{
		{
			Key:           "gmail",
			URL:           "https://example.com/v1/managed-tools/servers/gmail/mcp",
			LangsmithAuth: true,
			IncludeTools:  []string{"gmail_send_email"},
		},
		{
			Key:          "notion",
			URL:          "https://mcp.notion.com/mcp",
			Connection:   &Connection{Slug: "notion", Owner: ConnectionOwnerUser},
			IncludeTools: []string{"search"},
		},
	}
}

func mustMCPModule(t *testing.T, definitions []McpDefinition, language Language) string {
	t.Helper()
	module, ok := mcpModule(definitions, language)
	if !ok {
		t.Fatal("no module")
	}
	return module
}

func TestInitMCPPythonModuleDeclaresEachServer(t *testing.T) {
	want := "from managed_deepagents import connections, define_mcp\n" +
		"\n" +
		"mcp = define_mcp(\n" +
		"    servers={\n" +
		"        \"gmail\": {\n" +
		"            \"transport\": \"http\",\n" +
		"            \"url\": \"https://example.com/v1/managed-tools/servers/gmail/mcp\",\n" +
		"            \"auth\": \"langsmith\",\n" +
		"            \"include_tools\": [\n" +
		"                \"gmail_send_email\",\n" +
		"            ],\n" +
		"        },\n" +
		"        \"notion\": {\n" +
		"            \"transport\": \"http\",\n" +
		"            \"url\": \"https://mcp.notion.com/mcp\",\n" +
		"            \"connection\": connections.get(\"notion\", {\"type\": \"user\"}),\n" +
		"            \"include_tools\": [\n" +
		"                \"search\",\n" +
		"            ],\n" +
		"        },\n" +
		"    },\n" +
		")\n"
	if got := mustMCPModule(t, initTestAgentMCP(initTestServers()), Python); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestInitMCPTypeScriptModuleDeclaresEachServer(t *testing.T) {
	want := "import { connections, defineMcp } from \"managed-deepagents\";\n" +
		"\n" +
		"export const mcp = defineMcp({\n" +
		"  servers: {\n" +
		"    \"gmail\": {\n" +
		"      transport: \"http\",\n" +
		"      url: \"https://example.com/v1/managed-tools/servers/gmail/mcp\",\n" +
		"      auth: \"langsmith\",\n" +
		"      includeTools: [\n" +
		"        \"gmail_send_email\",\n" +
		"      ],\n" +
		"    },\n" +
		"    \"notion\": {\n" +
		"      transport: \"http\",\n" +
		"      url: \"https://mcp.notion.com/mcp\",\n" +
		"      connection: connections.get(\"notion\", { type: \"user\" }),\n" +
		"      includeTools: [\n" +
		"        \"search\",\n" +
		"      ],\n" +
		"    },\n" +
		"  },\n" +
		"});\n"
	if got := mustMCPModule(t, initTestAgentMCP(initTestServers()), TypeScript); got != want {
		t.Fatalf("got:\n%s", got)
	}
}

func TestInitMCPConnectionsIsImportedOnlyWhenUsed(t *testing.T) {
	plain := initTestServers()[:1]
	if got := mustMCPModule(t, initTestAgentMCP(plain), Python); !strings.HasPrefix(got, "from managed_deepagents import define_mcp\n") {
		t.Errorf("python:\n%s", got)
	}
	if got := mustMCPModule(t, initTestAgentMCP(plain), TypeScript); !strings.HasPrefix(got, "import { defineMcp } from") {
		t.Errorf("typescript:\n%s", got)
	}
}

func TestInitMCPCommentedOutServersKeepTheirNoteAndBlock(t *testing.T) {
	servers := initTestServers()
	note := "Deploy first, then uncomment."
	servers[1].CommentedOut = &note
	python := mustMCPModule(t, initTestAgentMCP(servers), Python)
	if !strings.HasPrefix(python, "from managed_deepagents import connections, define_mcp\n") {
		t.Errorf("python:\n%s", python)
	}
	if !strings.Contains(python, "        # Deploy first, then uncomment.\n        # \"notion\": {\n            # \"transport\": \"http\",\n") {
		t.Errorf("python:\n%s", python)
	}
	typescript := mustMCPModule(t, initTestAgentMCP(servers), TypeScript)
	if !strings.Contains(typescript, "    // Deploy first, then uncomment.\n    // \"notion\": {\n") {
		t.Errorf("typescript:\n%s", typescript)
	}

	later := "Later."
	servers[0].CommentedOut = &later
	python = mustMCPModule(t, initTestAgentMCP(servers), Python)
	if !strings.Contains(python, "    servers={\n        # Later.\n        # \"gmail\": {\n") {
		t.Errorf("python:\n%s", python)
	}
	if _, ok := mcpModule(nil, Python); ok {
		t.Error("no definitions wrote a module")
	}
}

func TestInitMCPCommentedOutServersKeepFleetTextInsideTheComment(t *testing.T) {
	servers := initTestServers()
	servers[1].URL = "https://x.dev/mcp?a=\u2028[run()]:{},\u2029\r//"
	note := "Server " + servers[1].URL + "."
	servers[1].CommentedOut = &note
	for _, language := range []Language{Python, TypeScript} {
		module := mustMCPModule(t, initTestAgentMCP(servers), language)
		if strings.ContainsAny(module, "\r\u2028\u2029") {
			t.Errorf("%s", module)
		}
		if !strings.Contains(module, `a=\u2028[run()]:{},\u2029\r//`) {
			t.Errorf("%s", module)
		}
	}
}

func TestInitMCPInterruptOptionsEscapeFleetText(t *testing.T) {
	description := "Say \"yes\"\nfirst"
	rules := map[string]InterruptRule{
		"gmail_gmail_send_email": {},
		"notion_search":          {AllowedDecisions: []string{"approve", "reject"}, Description: &description},
	}
	if got, want := mcpAgentOptions(rules, Python), "    interrupt_on={\n        \"gmail_gmail_send_email\": True,\n        \"notion_search\": {\"allowed_decisions\": [\"approve\", \"reject\"], \"description\": \"Say \\\"yes\\\"\\nfirst\"},\n    },\n"; got != want {
		t.Errorf("python: %q", got)
	}
	if got, want := mcpAgentOptions(rules, TypeScript), "  interruptOn: {\n    \"gmail_gmail_send_email\": true,\n    \"notion_search\": { allowedDecisions: [\"approve\", \"reject\"], description: \"Say \\\"yes\\\"\\nfirst\" },\n  },\n"; got != want {
		t.Errorf("typescript: %q", got)
	}
	if got := mcpAgentOptions(nil, Python); got != "" {
		t.Errorf("empty: %q", got)
	}
}

func TestInitMCPSubagentDefinitionsFollowMCPEvenWhenTheAgentHasNone(t *testing.T) {
	definitions := []McpDefinition{{Name: "web_researcher_subagent_mcp", Servers: initTestServers()}}
	typescript := mustMCPModule(t, definitions, TypeScript)
	if !strings.HasPrefix(typescript, "import { connections, defineMcp } from \"managed-deepagents\";\n\nexport const mcp = defineMcp({\n  servers: {\n  },\n});\n\nexport const webResearcherSubagentMcp = defineMcp({\n") {
		t.Errorf("typescript:\n%s", typescript)
	}
	python := mustMCPModule(t, definitions, Python)
	if !strings.Contains(python, ")\n\nweb_researcher_subagent_mcp = define_mcp(\n    servers={\n") {
		t.Errorf("python:\n%s", python)
	}
	if !strings.Contains(python, "connections.get(\"notion\"") {
		t.Errorf("python:\n%s", python)
	}
}
