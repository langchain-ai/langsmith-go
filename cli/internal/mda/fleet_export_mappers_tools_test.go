package mda

// Port of the tests in crates/mda/src/fleet_export/mappers/tools (mod.rs and
// approvals.rs).

import (
	"slices"
	"strings"
	"testing"
)

func TestManagedToolsURLsMatchTheFormsFleetWrites(t *testing.T) {
	check := func(url, want string) {
		t.Helper()
		if id, _ := managedToolsID(url); id != want {
			t.Errorf("%s: id = %q", url, id)
		}
	}
	check("https://api.smith.langchain.com/v1/managed-tools/servers/gmail/mcp", "gmail")
	check("https://ls.example.com/api/v1/managed-tools/servers/0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0/mcp", "0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0")
	for _, collection := range []string{"kits", "gateways"} {
		check("https://api.smith.langchain.com/v1/managed-tools/"+collection+"/k1/mcp", "k1")
	}
	for _, url := range []string{
		"https://api.smith.langchain.com/v1/managed-tools/other/k1/mcp",
		"https://mcp.notion.com/mcp",
		"https://api.smith.langchain.com/v1/managed-tools/servers/gmail/extra/mcp",
		"https://api.smith.langchain.com/v1/managed-tools/servers//mcp",
		"/v1/managed-tools/servers/gmail/mcp",
	} {
		if id, ok := managedToolsID(url); ok {
			t.Errorf("%s: id = %q", url, id)
		}
	}
}

func TestReadableIDsExcludeUUIDs(t *testing.T) {
	for id, readable := range map[string]bool{
		"gmail":                                         true,
		"google_calendar":                               true,
		"0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0":          false,
		"0F1E2D3C4B5A69788796A5B4C3D2E1F0":              false,
		"{0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0}":        false,
		"urn:uuid:0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1f0": false,
		"0f1e2d3c-4b5a-6978-8796-a5b4c3d2e1fz":          true,
	} {
		if isReadableManagedToolsID(id) != readable {
			t.Errorf("%s: readable = %v", id, !readable)
		}
	}
}

func TestFleetToolServerIsRecognized(t *testing.T) {
	if !isFleetToolServer("https://dev.tools.langchain.com") || !isFleetToolServer("https://tools.langchain.com/mcp") || isFleetToolServer("https://docs.langchain.com/mcp") {
		t.Fatal("Fleet's tool server was not told apart")
	}
}

func TestKeysAreSlugsAndUnique(t *testing.T) {
	if slug := fleetServerSlug("LangChain Docs!"); slug != "langchain-docs" {
		t.Errorf("slug = %q", slug)
	}
	if slug := fleetServerSlug("***"); slug != "mcp" {
		t.Errorf("slug = %q", slug)
	}
	used := map[string]bool{}
	if first, second := fleetUniqueKey(used, "notion", nil), fleetUniqueKey(used, "notion", nil); first != "notion" || second != "notion-2" {
		t.Errorf("keys = %q, %q", first, second)
	}
	if key := fleetUniqueKey(used, strings.Repeat("x", 100), nil); len(key) > fleetMaxKeyLen {
		t.Errorf("key = %q", key)
	}
	if key := fleetUniqueKey(used, "acme", func(slug string) bool { return slug == "acme" || slug == "acme-2" }); key != "acme-3" {
		t.Errorf("key = %q", key)
	}
}

func TestTokenEnvIsAValidShellName(t *testing.T) {
	for slug, want := range map[string]string{"acme": "ACME_TOKEN", "my-api": "MY_API_TOKEN", "1password": "MCP_1PASSWORD_TOKEN"} {
		if env := fleetTokenEnv(slug); env != want {
			t.Errorf("%s: env = %q", slug, env)
		}
	}
}

func TestDefinitionStemsAreUniqueSnakeCase(t *testing.T) {
	used := map[string]bool{}
	for _, tc := range [][2]string{
		{"Web Researcher", "web_researcher"},
		{"web-researcher", "web_researcher_2"},
		{"3d modeler", "subagent_3d_modeler"},
		{"--", "subagent"},
	} {
		if stem := fleetUniqueDefinitionStem(used, tc[0]); stem != tc[1] {
			t.Errorf("%s: stem = %q", tc[0], stem)
		}
	}
}

func normalizedApprovals(t *testing.T, text string) map[string]*InterruptRule {
	t.Helper()
	raw, err := serdeMap(mustParseSerdeJSON(t, text), serdeAny)
	if err != nil {
		t.Fatal(err)
	}
	return fleetNormalizeApprovals(raw)
}

func asksFirst(rule *InterruptRule) bool {
	return rule != nil && len(rule.AllowedDecisions) == 0 && rule.Description == nil
}

func TestFleetRulesApplyByToolName(t *testing.T) {
	rules := normalizedApprovals(t, `{
		"https://a.example/mcp::send": {"allowed_decisions": ["reject", "approve"], "description": "Check it"},
		"read": false,
		"draft": true
	}`)
	send := rules["send"]
	if send == nil || !slices.Equal(send.AllowedDecisions, []string{"approve", "reject"}) || send.Description == nil || *send.Description != "Check it" {
		t.Fatalf("send = %+v", send)
	}
	if rule, listed := rules["read"]; !listed || rule != nil {
		t.Errorf("read = %+v, %v", rule, listed)
	}
	if !asksFirst(rules["draft"]) {
		t.Errorf("draft = %+v", rules["draft"])
	}
}

func TestConflictingRulesForOneToolAskFirst(t *testing.T) {
	rules := normalizedApprovals(t, `{
		"a::send": false,
		"send": {"allowed_decisions": ["approve"]},
		"b::read": false,
		"read": false
	}`)
	if !asksFirst(rules["send"]) {
		t.Errorf("send = %+v", rules["send"])
	}
	if rule, listed := rules["read"]; !listed || rule != nil {
		t.Errorf("read = %+v, %v", rule, listed)
	}
}

func TestADescriptionAloneStillAsksWithEveryDecision(t *testing.T) {
	rules := normalizedApprovals(t, `{
		"send": {"description": "Check it"},
		"draft": {"allowed_decisions": [], "description": "Check it"}
	}`)
	for _, tool := range []string{"send", "draft"} {
		if rule := rules[tool]; rule == nil || !slices.Equal(rule.AllowedDecisions, fleetAllDecisions) {
			t.Errorf("%s = %+v", tool, rule)
		}
	}
}

func TestApprovalValuesThatAreNoRuleAreLeftOut(t *testing.T) {
	rules := normalizedApprovals(t, `{"send": "yes", "read": 1, "a::same": {"description": "", "x": 1.0}, "same": {"x": 1.0, "description": ""}}`)
	if len(rules) != 1 || !asksFirst(rules["same"]) {
		t.Fatalf("rules = %+v", rules)
	}
}
