package mda

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// testGitHubManifest is what `channels.github(...)` emits for issue, comment
// and workflow handlers with `app: { permissions: { contents: "read" } }`.
func testGitHubManifest(t *testing.T, name string) map[string]any {
	t.Helper()
	var manifest map[string]any
	err := json.Unmarshal([]byte(`{
		"name": "`+name+`",
		"provider": "github",
		"autoReply": false,
		"eventsPath": "/channels/`+name+`/events",
		"requiredPermissions": [],
		"requiredEnv": [],
		"providerConfig": {
			"events": ["issue_comment.created", "issues.opened", "workflow_run.completed"],
			"webhookEvents": ["issue_comment", "issues", "workflow_run"],
			"permissions": [
				{ "name": "actions", "level": "read", "events": ["workflow_run.completed"] },
				{ "name": "contents", "level": "read", "events": [] },
				{ "name": "issues", "level": "write", "events": ["issue_comment.created", "issues.opened"] },
				{ "name": "metadata", "level": "read", "events": [] }
			]
		}
	}`), &manifest)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func testGitHubProviderConfig(manifest map[string]any) map[string]any {
	return manifest["providerConfig"].(map[string]any)
}

func testGitHubOtherChannelManifest() map[string]any {
	return map[string]any{"name": "slack", "provider": "slack", "transport": "trigger_server"}
}

func TestReturnsNoneWithoutAGitHubChannel(t *testing.T) {
	channel, err := prepareGitHubChannel(ChannelRequirements{"slack": testGitHubOtherChannelManifest()}, "agent")
	if err != nil || channel != nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
}

func TestAcceptsTheChannelServiceTransport(t *testing.T) {
	github := testGitHubManifest(t, "github")
	testGitHubProviderConfig(github)["transport"] = "channel_service"
	channel, err := prepareGitHubChannel(ChannelRequirements{"github": github}, "agent")
	if err != nil || channel == nil || channel.transport != githubTransportChannelService {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
}

func TestUsesTheAppSetupTheRuntimeEmits(t *testing.T) {
	github := testGitHubManifest(t, "github")
	testGitHubProviderConfig(github)["repositories"] = []any{"acme/api", "acme/web"}
	channel, err := prepareGitHubChannel(
		ChannelRequirements{"github": github, "slack": testGitHubOtherChannelManifest()},
		"a-very-long-assistant-name-that-exceeds-the-limit",
	)
	if err != nil || channel == nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
	want := githubChannel{
		name:       "github",
		eventsPath: "/channels/github/events",
		handled:    []string{"issue_comment.created", "issues.opened", "workflow_run.completed"},
		events:     []string{"issue_comment", "issues", "workflow_run"},
		permissions: map[string]githubPermissionLevel{
			"actions":  githubPermissionRead,
			"contents": githubPermissionRead,
			"issues":   githubPermissionWrite,
			"metadata": githubPermissionRead,
		},
		appName:      "a-very-long-assistant-name-that-ex",
		repositories: []string{"acme/api", "acme/web"},
		eventPermissions: []githubEventPermission{
			{name: "actions", level: githubPermissionRead, events: []string{"workflow_run.completed"}},
			{name: "issues", level: githubPermissionWrite, events: []string{"issue_comment.created", "issues.opened"}},
		},
		transport: githubTransportWebhook,
	}
	if !reflect.DeepEqual(*channel, want) {
		t.Fatalf("channel = %+v\nwant %+v", *channel, want)
	}

	if got, want := channel.permissionScopes(), []string{"actions:read", "contents:read", "issues:write", "metadata:read"}; !reflect.DeepEqual(got, want) {
		t.Errorf("scopes = %v", got)
	}
	manifest, err := json.Marshal(channel.appManifest("https://agent.example", ""))
	if err != nil {
		t.Fatal(err)
	}
	const wantManifest = `{"name":"a-very-long-assistant-name-that-ex","url":"https://agent.example","permissions":{"actions":"read","contents":"read","issues":"write","metadata":"read"},"events":["issue_comment","issues","workflow_run"]}`
	if string(manifest) != wantManifest {
		t.Errorf("manifest = %s", manifest)
	}
}

func TestANewAppIsNamedAfterTheAgentWithinGitHubsLimit(t *testing.T) {
	for assistant, want := range map[string]string{
		"agent":                           "agent",
		"triage-_ ":                       "triage",
		strings.Repeat("é", 40):           strings.Repeat("é", 34),
		strings.Repeat("a", 33) + "-tail": strings.Repeat("a", 33),
	} {
		if got := defaultGitHubAppName(assistant); got != want {
			t.Errorf("%q: name = %q", assistant, got)
		}
	}
}

func TestRejectsTwoGitHubChannels(t *testing.T) {
	_, err := prepareGitHubChannel(ChannelRequirements{
		"github": testGitHubManifest(t, "github"),
		"gh":     testGitHubManifest(t, "gh"),
	}, "agent")
	if err == nil || err.Error() != "An agent can have only one GitHub channel (found: gh, github)." {
		t.Fatalf("err = %v", err)
	}
}

func TestRejectsInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct {
		label  string
		mutate func(map[string]any)
		want   string
	}{
		{"unknown field", func(v map[string]any) { v["extra"] = 1 }, "configuration is invalid"},
		{"unknown provider config", func(v map[string]any) { testGitHubProviderConfig(v)["app"] = map[string]any{} }, "configuration is invalid"},
		{
			"permission level",
			func(v map[string]any) {
				testGitHubProviderConfig(v)["permissions"].([]any)[0].(map[string]any)["level"] = "admin"
			},
			"configuration is invalid",
		},
		{
			"unknown permission field",
			func(v map[string]any) {
				testGitHubProviderConfig(v)["permissions"].([]any)[0].(map[string]any)["reason"] = "x"
			},
			"configuration is invalid",
		},
		{"missing webhook events", func(v map[string]any) { delete(testGitHubProviderConfig(v), "webhookEvents") }, "configuration is invalid"},
		{"provider transport", func(v map[string]any) { testGitHubProviderConfig(v)["transport"] = "trigger_server" }, "configuration is invalid"},
		{"transport", func(v map[string]any) { v["transport"] = "trigger_server" }, "must not set a transport"},
		{"auto reply", func(v map[string]any) { v["autoReply"] = true }, "do not reply automatically"},
		{"env", func(v map[string]any) { v["requiredEnv"] = []any{"X"} }, "requiredEnv"},
		{"events path", func(v map[string]any) { v["eventsPath"] = "https://x/events" }, "absolute path"},
		{"name mismatch", func(v map[string]any) { v["name"] = "other" }, "must match its manifest key"},
	} {
		value := testGitHubManifest(t, "github")
		tc.mutate(value)
		_, err := prepareGitHubChannel(ChannelRequirements{"github": value}, "agent")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v", tc.label, err)
		}
	}
}

func TestGitHubPages(t *testing.T) {
	if got := githubInstallURL("acme-triage"); got != "https://github.com/apps/acme-triage/installations/new" {
		t.Errorf("install URL = %s", got)
	}
	if got := githubAppPermissionsURL("acme", true, "acme-triage"); got != "https://github.com/organizations/acme/settings/apps/acme-triage/permissions" {
		t.Errorf("organization App = %s", got)
	}
	if got := githubAppPermissionsURL("alice", false, "acme-triage"); got != "https://github.com/settings/apps/acme-triage/permissions" {
		t.Errorf("personal App = %s", got)
	}
}
