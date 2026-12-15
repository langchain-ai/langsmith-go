package mda

// Port of the tests in crates/mda/src/fleet_export/snapshot.rs.

import (
	"slices"
	"strings"
	"testing"
)

func mustParseSerdeJSON(t *testing.T, text string) any {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func TestWorkspaceServersKeepHeaderNamesAndDropValues(t *testing.T) {
	server, err := decodeFleetWorkspaceMcpServer(mustParseSerdeJSON(t, `{
		"name": "Acme",
		"url": "https://mcp.acme.dev/mcp",
		"auth_type": "headers",
		"headers": [{ "key": "Authorization", "value": "Bearer secret" }]
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if server.AuthType != fleetMcpAuthHeaders || !slices.Equal(server.Headers, []string{"Authorization"}) {
		t.Fatalf("server = %+v", server)
	}
	snapshot := &fleetSnapshot{McpServers: []fleetWorkspaceMcpServer{server}, TriggersRead: true}
	saved, err := serdeJSONPretty(snapshot.json())
	if err != nil || strings.Contains(saved, "secret") {
		t.Fatalf("%s, %v", saved, err)
	}
}

func TestUnknownAuthTypesAndIdentitiesFallBack(t *testing.T) {
	server, err := decodeFleetWorkspaceMcpServer(mustParseSerdeJSON(t, `{ "auth_type": "magic", "headers": null }`))
	if err != nil || server.AuthType != fleetMcpAuthNone {
		t.Fatalf("server = %+v, err = %v", server, err)
	}
	permissions, err := decodeFleetPermissions(mustParseSerdeJSON(t, `{ "identity": "team" }`))
	if err != nil || permissions.Identity != fleetIdentityPersonal {
		t.Fatalf("permissions = %+v, err = %v", permissions, err)
	}
}

// The agents an export accepts are the ones the Rust CLI's serde types
// accept, refused in the same words.
func TestFleetSnapshotsAreReadAsSerdeReadsThem(t *testing.T) {
	for text, want := range map[string]string{
		`{"agent": {"name": 1}}`:                              "missing field `schedules`",
		`{"schedules": []}`:                                   "missing field `agent`",
		`{"agent": {}, "schedules": {}}`:                      "invalid type: map, expected a sequence",
		`{"agent": {}, "schedules": [], "mcp_servers": null}`: "invalid type: null, expected a sequence",
		`{"agent": {}, "schedules": [], "connections": [{}]}`: "missing field `slug`",
		`{"agent": {}, "schedules": [], "triggers": [{}]}`:    "missing field `template_id`",
		`{"agent": {}, "schedules": [], "triggers": [{"template_id": "t", "config": {"allow_bot_triggers": "yes"}}]}`: "invalid type: string \"yes\", expected a boolean",
		`[]`: "invalid type: sequence, expected struct Snapshot",
	} {
		if _, err := parseFleetSnapshot(text); err == nil || err.Error() != want {
			t.Errorf("%s: %v", text, err)
		}
	}
	for text, want := range map[string]string{
		`{"agent": {"nme": 1}, "schedules": []}`:                                                             "Fleet agent response is not in the expected shape: missing field `name`",
		`{"agent": {"name": 1}, "schedules": []}`:                                                            "Fleet agent response is not in the expected shape: invalid type: integer `1`, expected a string",
		`{"agent": {"name": "x", "tools": {"tools": [5]}}, "schedules": []}`:                                 "Fleet agent response is not in the expected shape: data did not match any variant of untagged enum ToolEntry",
		`{"agent": {"name": "x", "subagents": [{"name": "a", "description": null}]}, "schedules": []}`:       "Fleet agent response is not in the expected shape: invalid type: null, expected a string",
		`{"agent": {"name": "x", "model": 1.5}, "schedules": []}`:                                            "Fleet agent response is not in the expected shape: invalid type: floating point `1.5`, expected struct AgentModel",
		`{"agent": {"name": "x", "backend": {"sandbox_config": {"idle_ttl_seconds": -1}}}, "schedules": []}`: "Fleet agent response is not in the expected shape: invalid value: integer `-1`, expected u64",
		`{"agent": {"name": "x"}, "schedules": [], "access_profiles": [{"rules": [{"source": {}}]}]}`:        "Fleet access profile is not in the expected shape: missing field `type`",
		`{"agent": {"name": "x"}, "schedules": [{}]}`:                                                        "Fleet schedule is not in the expected shape: missing field `cron`",
	} {
		snapshot, err := parseFleetSnapshot(text)
		if err != nil {
			t.Errorf("%s: %v", text, err)
			continue
		}
		if _, err := fleetAgentFromSnapshot(snapshot); err == nil || err.Error() != want {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestFleetSnapshotDefaultsAndNulls(t *testing.T) {
	snapshot, err := parseFleetSnapshot(`{"agent": {
		"name": "x", "system_prompt": null, "model": null, "tools": {"tools": null, "interrupt_config": null},
		"permissions": {"shared_users": {"read": null, "run": ["u1"]}},
		"middleware": [{"id": "pii"}, {"id": "off", "is_enabled": false}],
		"backend": {"type": "sandbox", "sandbox_config": {"policy_ids": null}}
	}, "schedules": [], "triggers": null, "managed_tools_ask_first": {"https://a/mcp": null, "https://b/mcp": ["z", "a", "z"]}}`)
	if err != nil {
		t.Fatal(err)
	}
	if !snapshot.MiddlewareBetaConfirmed || snapshot.TriggersRead {
		t.Fatalf("snapshot = %+v", snapshot)
	}
	agent, err := fleetAgentFromSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if agent.SystemPrompt != nil || agent.Model != nil || len(agent.Tools.Tools) != 0 || !agent.Permissions.isShared() ||
		!agent.Middleware[0].IsEnabled || agent.Middleware[1].IsEnabled || agent.Backend.SandboxConfig.PolicyIDs != nil {
		t.Fatalf("agent = %+v", agent)
	}
	if first := agent.ManagedToolsAskFirst["https://a/mcp"]; first.Read {
		t.Fatalf("ask first = %+v", agent.ManagedToolsAskFirst)
	}
	if second := agent.ManagedToolsAskFirst["https://b/mcp"]; !second.Read || !slices.Equal(second.Names, []string{"a", "z"}) {
		t.Fatalf("ask first = %+v", agent.ManagedToolsAskFirst)
	}
	// A snapshot saved before `triggers` existed wasn't asked for channels.
	older, err := parseFleetSnapshot(`{"agent": {"name": "x"}, "schedules": []}`)
	if err != nil || !older.TriggersRead || len(older.Triggers) != 0 {
		t.Fatalf("older = %+v, err = %v", older, err)
	}
}

func TestFleetSnapshotIsSavedAsTheRustCLISavesIt(t *testing.T) {
	appName := "Yoda"
	allow := true
	snapshot := &fleetSnapshot{
		Agent:                mustParseSerdeJSON(t, `{"name":"A","id":"a1"}`),
		McpServers:           []fleetWorkspaceMcpServer{{Name: "Acme", URL: "https://mcp.acme.dev/mcp", AuthType: fleetMcpAuthHeaders, Headers: []string{"Authorization"}}},
		Connections:          []fleetWorkspaceConnection{{ID: "c1", Slug: "acme", Kind: "secret"}},
		ManagedToolsAskFirst: map[string]fleetAskFirst{"https://b/mcp": {Read: true, Names: []string{"send"}}, "https://a/mcp": {}},
		TriggersRead:         true,
		Triggers:             []fleetTriggerRegistration{{TemplateID: "t", Status: "active", Config: fleetTriggerConfig{AppName: &appName, AllowBotTriggers: &allow}}},
	}
	text, err := serdeJSONPretty(snapshot.json())
	if err != nil {
		t.Fatal(err)
	}
	want := `{
  "agent": {
    "name": "A",
    "id": "a1"
  },
  "schedules": [],
  "mcp_servers": [
    {
      "name": "Acme",
      "url": "https://mcp.acme.dev/mcp",
      "auth_type": "headers",
      "headers": [
        {
          "key": "Authorization"
        }
      ]
    }
  ],
  "connections": [
    {
      "id": "c1",
      "slug": "acme",
      "kind": "secret"
    }
  ],
  "managed_tools_ask_first": {
    "https://a/mcp": null,
    "https://b/mcp": [
      "send"
    ]
  },
  "access_profiles": [],
  "middleware_beta_confirmed": false,
  "triggers": [
    {
      "template_id": "t",
      "status": "active",
      "config": {
        "app_name": "Yoda",
        "allow_bot_triggers": true
      }
    }
  ]
}`
	if text != want {
		t.Fatalf("%s", text)
	}
	again, err := parseFleetSnapshot(text)
	if err != nil {
		t.Fatal(err)
	}
	if round, _ := serdeJSONPretty(again.json()); round != text {
		t.Fatalf("%s", round)
	}
}
