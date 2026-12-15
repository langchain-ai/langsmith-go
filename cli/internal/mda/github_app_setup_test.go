package mda

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const testGitHubSessionID = "11111111-2222-3333-4444-555555555555"

func testGitHubAppManifest() GitHubAppManifest {
	return GitHubAppManifest{
		Name:        "acme-triage",
		URL:         "https://agent.example",
		WebhookURL:  "https://agent.example/channels/github/events",
		Permissions: map[string]string{"issues": "write"},
		Events:      []string{"issues"},
	}
}

// testGitHubAppJSON is an app as Agent Auth lists it: pending when appID is
// empty.
func testGitHubAppJSON(source, appID string) string {
	created := `"app_id": null, "connection_id": null, "app_metadata": null`
	if appID != "" {
		created = fmt.Sprintf(`"app_id": %q, "connection_id": "conn-1", "app_metadata": {
			"slug": "acme-triage", "html_url": "https://github.com/apps/acme-triage", "bot_id": "9"
		}`, appID)
	}
	return fmt.Sprintf(`{
		"id": "app-1", "provider": "github", "source": %q, "slug": "mda/github-app/x",
		"manifest": { "webhook_url": "https://agent.example/channels/github/events" },
		%s
	}`, source, created)
}

func testGitHubAgentApp(t *testing.T, source, appID string) AgentAuthApp {
	t.Helper()
	var app AgentAuthApp
	if err := json.Unmarshal([]byte(testGitHubAppJSON(source, appID)), &app); err != nil {
		t.Fatal(err)
	}
	return app
}

func TestANewAppCarriesTheManifestAndReturnsItsSession(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, `{
		"app": { "id": "app-1", "source": "manifest", "slug": "mda/github-app/x" },
		"session": {
			"id": "` + testGitHubSessionID + `", "status": "pending",
			"verification_url": "https://aa.example/v1/agent-auth/github-app/start?state=s"
		}
	}`})
	created, err := testClient(t, stub.URL, stub.URL, "tenant-1").
		CreateGitHubApp(context.Background(), "agent-1", "mda/github-app/x", testGitHubAppManifest(), "acme")
	if err != nil {
		t.Fatal(err)
	}
	if created.App.ID != "app-1" || created.App.state() != GitHubAppPending || created.Session.Status != "pending" {
		t.Fatalf("created = %+v", created)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v1/agent-auth/apps" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	const want = `{"provider":"github","source":"manifest","owner_id":"agent-1","slug":"mda/github-app/x","manifest":{"name":"acme-triage","url":"https://agent.example","webhook_url":"https://agent.example/channels/github/events","permissions":{"issues":"write"},"events":["issues"]},"organization":"acme"}`
	if sent.Body != want {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestANewAppWithoutASetupLinkIsAnError(t *testing.T) {
	for body, want := range map[string]string{
		`{"app":{"id":"app-1"},"session":{"id":"` + testGitHubSessionID + `","status":"pending","verification_url":" "}}`: "Agent Auth returned the GitHub App without a setup link",
		`{"app":{"id":"app-1"}}`: "failed to decode the GitHub App: missing field `session`",
	} {
		stub := sequenceStub(t, cannedResponse{201, body})
		// A personal App names no organization.
		_, err := stubClient(t, stub).CreateGitHubApp(context.Background(), "agent-1", "mda/github-app/x", GitHubAppManifest{Name: "a", URL: "https://agent.example"}, "")
		if err == nil || err.Error() != want {
			t.Errorf("err = %v", err)
		}
		const sent = `{"provider":"github","source":"manifest","owner_id":"agent-1","slug":"mda/github-app/x","manifest":{"name":"a","url":"https://agent.example","permissions":{},"events":[]}}`
		if body := stub.recorded()[0].Body; body != sent {
			t.Errorf("body = %s", body)
		}
	}
}

func TestAnExistingAppNeverLeaksItsKeyOrSecretInErrors(t *testing.T) {
	const key = "-----BEGIN RSA " + "PRIVATE KEY-----\nSECRETKEY\n-----END RSA PRIVATE KEY-----\n"
	stub := sequenceStub(t, cannedResponse{422, `{"detail":"GitHub rejected the App's credentials SECRETKEY whsec-123"}`})
	existing := ExistingGitHubApp{AppID: "42", PrivateKey: key, WebhookSecret: "whsec-123"}
	_, err := testClient(t, stub.URL, stub.URL, "tenant-1").BringGitHubApp(context.Background(), "agent-1", "mda/github-app/x", existing)
	if err == nil || strings.Contains(err.Error(), "SECRETKEY") || strings.Contains(err.Error(), "whsec-123") {
		t.Fatalf("err = %v", err)
	}
	if printed := fmt.Sprintf("%v %+v %#v", existing, existing, &existing); strings.Contains(printed, "SECRETKEY") || strings.Contains(printed, "whsec-123") {
		t.Errorf("printed a secret: %s", printed)
	}
	sent := stub.recorded()[0]
	want, err := json.Marshal(map[string]any{"app_id": "42", "private_key": key, "webhook_secret": "whsec-123"})
	if err != nil {
		t.Fatal(err)
	}
	// Nothing of the App is sent outside `existing`: no manifest, organization
	// or scopes.
	if body := `{"provider":"github","source":"existing","owner_id":"agent-1","slug":"mda/github-app/x","existing":` + string(want) + `}`; sent.Body != body {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestAppsAreListedByOwnerAndReadTheirState(t *testing.T) {
	stranded := strings.Replace(testGitHubAppJSON("manifest", ""), `"id": "app-1",`, `"id": "app-1", "stranded_apps": [
		{ "slug": "acme-triage", "html_url": "https://github.com/apps/acme-triage" },
		{ "slug": "evil", "html_url": "https://evil.example/apps/evil" }
	],`, 1)
	stub := sequenceStub(t, cannedResponse{200, "[" + strings.Join([]string{
		testGitHubAppJSON("manifest", "42"),
		testGitHubAppJSON("existing", "43"),
		testGitHubAppJSON("manifest", ""),
		stranded,
	}, ",") + "]"})
	apps, err := testClient(t, stub.URL, stub.URL, "tenant-1").AgentApps(context.Background(), "agent-1")
	if err != nil || len(apps) != 4 {
		t.Fatalf("apps = %+v, err = %v", apps, err)
	}
	var states []GitHubAppState
	for _, app := range apps {
		states = append(states, app.state())
	}
	if want := []GitHubAppState{GitHubAppCreated, GitHubAppExternal, GitHubAppPending, GitHubAppPending}; !reflect.DeepEqual(states, want) {
		t.Errorf("states = %v", states)
	}
	if url, ok := apps[0].htmlURL(); !ok || url != "https://github.com/apps/acme-triage" {
		t.Errorf("page = %q, %v", url, ok)
	}
	for _, pending := range apps[2:] {
		if _, ok := pending.htmlURL(); ok {
			t.Errorf("a pending App has a page: %+v", pending)
		}
	}
	if urls := apps[2].strandedURLs(); len(urls) != 0 {
		t.Errorf("stranded = %v", urls)
	}
	if urls := apps[3].strandedURLs(); !reflect.DeepEqual(urls, []string{"https://github.com/apps/acme-triage"}) {
		t.Errorf("stranded = %v", urls)
	}
	if sent := stub.recorded()[0]; sent.Method != "GET" || sent.Path != "/v1/agent-auth/apps" || sent.Query != "owner_id=agent-1" {
		t.Errorf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
}

func TestAppsNeedAgentAuthToSupportThem(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{404, `{"detail":"Not Found"}`})
	_, err := stubClient(t, stub).AgentApps(context.Background(), "agent-1")
	if err == nil || err.Error() != "this LangSmith does not support GitHub Apps through Agent Auth yet" {
		t.Fatalf("err = %v", err)
	}
}

func TestSessionsCreateThePendingAppOrInstallTheCreatedOne(t *testing.T) {
	const pending = `{"id":"` + testGitHubSessionID + `","status":"pending","verification_url":"https://aa.example/start?state=s"}`
	for _, tc := range []struct {
		app   AgentAuthApp
		start GitHubAppSessionStart
		want  string
	}{
		{
			testGitHubAgentApp(t, "manifest", ""),
			GitHubAppSessionCreate("acme"),
			`{"agent_auth_app_id":"app-1","owner_type":"agent","owner_id":"agent-1","organization":"acme"}`,
		},
		{
			testGitHubAgentApp(t, "manifest", ""),
			GitHubAppSessionCreate(""),
			`{"agent_auth_app_id":"app-1","owner_type":"agent","owner_id":"agent-1"}`,
		},
		{
			testGitHubAgentApp(t, "manifest", "42"),
			GitHubAppSessionInstall,
			`{"connection_id":"conn-1","owner_type":"agent","owner_id":"agent-1"}`,
		},
		{
			testGitHubAgentApp(t, "existing", "42"),
			GitHubAppSessionInstallation("777"),
			`{"installation_id":"777","connection_id":"conn-1","owner_type":"agent","owner_id":"agent-1"}`,
		},
	} {
		stub := sequenceStub(t, cannedResponse{201, pending})
		session, err := testClient(t, stub.URL, stub.URL, "tenant-1").StartGitHubAppSession(context.Background(), tc.app, "agent-1", tc.start)
		if err != nil || session.Status != "pending" {
			t.Fatalf("session = %+v, err = %v", session, err)
		}
		sent := stub.recorded()[0]
		if sent.Method != "POST" || sent.Path != "/v1/agent-auth/oauth-authorization-sessions" || sent.Body != tc.want {
			t.Errorf("sent %s %s %s", sent.Method, sent.Path, sent.Body)
		}
	}

	stub := sequenceStub(t)
	_, err := stubClient(t, stub).StartGitHubAppSession(context.Background(), testGitHubAgentApp(t, "manifest", ""), "agent-1", GitHubAppSessionInstall)
	if err == nil || err.Error() != "the GitHub App has no connection yet" || len(stub.recorded()) != 0 {
		t.Errorf("err = %v after %d requests", err, len(stub.recorded()))
	}
}

func TestAnInstallationIsRecordedWithItsScopes(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, `{"id":"` + testGitHubSessionID + `","status":"completed"}`})
	session, err := stubClient(t, stub).RecordGitHubInstallation(context.Background(), "app-1", 777, []string{"issues:write", "metadata:read"})
	if err != nil || session.Status != "completed" {
		t.Fatalf("session = %+v, err = %v", session, err)
	}
	sent := stub.recorded()[0]
	const want = `{"agent_auth_app_id":"app-1","installation_id":"777","scopes":["issues:write","metadata:read"]}`
	if sent.Method != "POST" || sent.Path != "/v1/agent-auth/oauth-authorization-sessions" || sent.Body != want {
		t.Errorf("sent %s %s %s", sent.Method, sent.Path, sent.Body)
	}
}

func TestScopesAreReadAndChangedOnTheProvider(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{200, `{ "allowed_scopes": ["metadata:read", "issues:write"] }`},
		cannedResponse{200, `{}`},
	)
	client := testClient(t, stub.URL, stub.URL, "tenant-1")
	scopes, err := client.GitHubAppScopes(context.Background(), testGitHubSessionID)
	if err != nil || !reflect.DeepEqual(scopes, []string{"issues:write", "metadata:read"}) {
		t.Fatalf("scopes = %v, err = %v", scopes, err)
	}
	if err := client.UpdateGitHubAppScopes(context.Background(), testGitHubSessionID, []string{"issues:read"}); err != nil {
		t.Fatal(err)
	}
	read, changed := stub.recorded()[0], stub.recorded()[1]
	const path = "/v1/agent-auth/oauth-providers/" + testGitHubSessionID
	if read.Method != "GET" || read.Path != path {
		t.Errorf("read with %s %s", read.Method, read.Path)
	}
	if changed.Method != "PATCH" || changed.Path != path || changed.Body != `{"allowed_scopes":["issues:read"],"default_scopes":["issues:read"]}` {
		t.Errorf("changed with %s %s %s", changed.Method, changed.Path, changed.Body)
	}
}
