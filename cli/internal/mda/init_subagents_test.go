package mda

// Port of the tests in crates/mda/src/init/subagents.rs.

import "testing"

func initTestSubagents() []Subagent {
	model := "anthropic:claude-sonnet-5-5"
	return []Subagent{
		{
			Name:         "web researcher",
			Description:  "Searches the web.",
			SystemPrompt: "You research.\nCite sources.",
			Model:        &model,
			Mcp:          []string{"web_researcher_subagent_mcp"},
			InterruptOn:  map[string]InterruptRule{"tavily_tavily_search": {}},
		},
		{
			Name:         "summarizer",
			Description:  "Summarizes.",
			SystemPrompt: "You summarize.",
		},
		{
			Name:         "notion helper",
			Description:  "Uses the agent's tools.",
			SystemPrompt: "You help.",
			Mcp:          []string{AgentMCP},
		},
	}
}

func TestInitSubagentExportNamesFollowEachLanguage(t *testing.T) {
	for _, tc := range []struct {
		name     string
		language Language
		want     string
	}{
		{"web_researcher_subagent_mcp", Python, "web_researcher_subagent_mcp"},
		{"web_researcher_subagent_mcp", TypeScript, "webResearcherSubagentMcp"},
		{"triage_bot_2_subagent_mcp", TypeScript, "triageBot2SubagentMcp"},
		{AgentMCP, TypeScript, "mcp"},
	} {
		if got := mcpExportName(tc.name, tc.language); got != tc.want {
			t.Errorf("mcpExportName(%q, %v) = %q, want %q", tc.name, tc.language, got, tc.want)
		}
	}
}

func TestInitPythonSubagentsAndImports(t *testing.T) {
	if got, want := subagentImports(initTestSubagents(), Python), "\nfrom tools.mcp import mcp, web_researcher_subagent_mcp\n"; got != want {
		t.Errorf("imports = %q", got)
	}
	want := "    subagents=[\n" +
		"        {\n" +
		"            \"name\": \"web researcher\",\n" +
		"            \"description\": \"Searches the web.\",\n" +
		"            \"system_prompt\": \"You research.\\nCite sources.\",\n" +
		"            \"model\": \"anthropic:claude-sonnet-5-5\",\n" +
		"            \"mcp\": [web_researcher_subagent_mcp],\n" +
		"            \"interrupt_on\": {\n" +
		"                \"tavily_tavily_search\": True,\n" +
		"            },\n" +
		"        },\n" +
		"        {\n" +
		"            \"name\": \"summarizer\",\n" +
		"            \"description\": \"Summarizes.\",\n" +
		"            \"system_prompt\": \"You summarize.\",\n" +
		"            \"mcp\": [],\n" +
		"        },\n" +
		"        {\n" +
		"            \"name\": \"notion helper\",\n" +
		"            \"description\": \"Uses the agent's tools.\",\n" +
		"            \"system_prompt\": \"You help.\",\n" +
		"            \"mcp\": [mcp],\n" +
		"        },\n" +
		"    ],\n"
	if got := subagentsOption(initTestSubagents(), Python); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestInitTypeScriptSubagentsAndImports(t *testing.T) {
	if got, want := subagentImports(initTestSubagents(), TypeScript), "import { mcp, webResearcherSubagentMcp } from \"./tools/mcp\";\n"; got != want {
		t.Errorf("imports = %q", got)
	}
	want := "  subagents: [\n" +
		"    {\n" +
		"      name: \"web researcher\",\n" +
		"      description: \"Searches the web.\",\n" +
		"      systemPrompt: \"You research.\\nCite sources.\",\n" +
		"      model: \"anthropic:claude-sonnet-5-5\",\n" +
		"      mcp: [webResearcherSubagentMcp],\n" +
		"      interruptOn: {\n" +
		"        \"tavily_tavily_search\": true,\n" +
		"      },\n" +
		"    },\n" +
		"    {\n" +
		"      name: \"summarizer\",\n" +
		"      description: \"Summarizes.\",\n" +
		"      systemPrompt: \"You summarize.\",\n" +
		"      mcp: [],\n" +
		"    },\n" +
		"    {\n" +
		"      name: \"notion helper\",\n" +
		"      description: \"Uses the agent's tools.\",\n" +
		"      systemPrompt: \"You help.\",\n" +
		"      mcp: [mcp],\n" +
		"    },\n" +
		"  ],\n"
	if got := subagentsOption(initTestSubagents(), TypeScript); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestInitNoSubagentsWritesNothing(t *testing.T) {
	if got := subagentsOption(nil, Python); got != "" {
		t.Errorf("option = %q", got)
	}
	if got := subagentImports(nil, TypeScript); got != "" {
		t.Errorf("imports = %q", got)
	}
}
