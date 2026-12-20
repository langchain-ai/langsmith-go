package mda

import (
	"context"
	"reflect"
	"strings"
	"testing"
)

func testNewAgentApp(secrets ...string) NewAgentApp {
	return NewAgentApp{
		Provider:    "slack",
		DisplayName: "Slack app",
		OwnerID:     "agent-1",
		Slug:        "mda/slack-app/agent-1",
		Existing:    orderedObjectOf("bot_token", "xoxb-secret", "signing_secret", "sign-secret"),
		Secrets:     secrets,
	}
}

func TestAnAppIsCreatedWithTheBodyItsProviderBuilt(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, `{"app":{"id":"app-1","slug":"mda/slack-app/agent-1"}}`})
	created, err := testClient(t, stub.URL, stub.URL, "tenant-1").CreateAgentApp(context.Background(), testNewAgentApp())
	if err != nil || created.ID != "app-1" {
		t.Fatalf("created = %+v, err = %v", created, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v1/agent-auth/apps" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	const want = `{"provider":"slack","source":"existing","owner_id":"agent-1","slug":"mda/slack-app/agent-1","existing":{"bot_token":"xoxb-secret","signing_secret":"sign-secret"}}`
	if sent.Body != want {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestManagedSlackCallsSendTheBodyAgentAuthTakes(t *testing.T) {
	const session = `{"id":"s-1","status":"completed"}`
	for _, tc := range []struct {
		name     string
		response cannedResponse
		call     func(*Client) error
		wantPath string
		wantBody string
	}{
		{
			name:     "create",
			response: cannedResponse{201, `{"app":{"id":"app-1","source":"manifest","status":"active"}}`},
			call: func(c *Client) error {
				app, err := c.CreateManagedSlackApp(context.Background(), "dep-1", "mda/slack-app/dep-1", orderedObjectOf("display_information", orderedObjectOf("name", "agent")))
				if err == nil && app.ID != "app-1" {
					t.Errorf("app = %+v", app)
				}
				return err
			},
			wantPath: "/v1/agent-auth/apps",
			wantBody: `{"provider":"slack","source":"manifest","owner_id":"dep-1","slug":"mda/slack-app/dep-1","slack":{"manifest":{"display_information":{"name":"agent"}}}}`,
		},
		{
			name:     "install without approval",
			response: cannedResponse{201, session},
			call: func(c *Client) error {
				_, err := c.InstallManagedSlackApp(context.Background(), "app-1", "")
				return err
			},
			wantPath: "/v1/agent-auth/oauth-authorization-sessions",
			wantBody: `{"agent_auth_app_id":"app-1","slack":{"install":"managed"}}`,
		},
		{
			name:     "install asking for approval",
			response: cannedResponse{201, session},
			call: func(c *Client) error {
				_, err := c.InstallManagedSlackApp(context.Background(), "app-1", "why")
				return err
			},
			wantPath: "/v1/agent-auth/oauth-authorization-sessions",
			wantBody: `{"agent_auth_app_id":"app-1","slack":{"install":"managed","request_approval":true,"approval_request_reason":"why"}}`,
		},
		{
			name:     "slack manager sign-in",
			response: cannedResponse{201, `{"id":"s-1","status":"pending","verification_url":"https://ls.example/auth"}`},
			call: func(c *Client) error {
				_, err := c.StartSlackManagerSignIn(context.Background())
				return err
			},
			wantPath: "/v1/agent-auth/oauth-authorization-sessions",
			wantBody: `{"managed":"slack-manager"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := sequenceStub(t, tc.response)
			if err := tc.call(stubClient(t, stub)); err != nil {
				t.Fatal(err)
			}
			sent := stub.recorded()[0]
			if sent.Method != "POST" || sent.Path != tc.wantPath || sent.Body != tc.wantBody {
				t.Fatalf("sent %s %s %s", sent.Method, sent.Path, sent.Body)
			}
		})
	}
}

func TestAgentAuthProblemTypesAreRecognized(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{409, `{"type":"https://langsmith.com/problems/agent-auth-manager-sign-in-required","title":"Sign in","detail":"sign in to Slack"}`})
	_, err := stubClient(t, stub).CreateManagedSlackApp(context.Background(), "dep-1", "slug", orderedObjectOf())
	if !isProblem(err, problemManagerSignInRequired) || isProblem(err, problemSlackApprovalRequired) {
		t.Fatalf("err = %v", err)
	}
}

func TestCreatingAnAppNeverLeaksItsSecretsInErrors(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{422, `{"detail":"Slack rejected xoxb-secret and sign-secret"}`})
	_, err := stubClient(t, stub).CreateAgentApp(context.Background(), testNewAgentApp("xoxb-secret", "sign-secret"))
	if err == nil || strings.Contains(err.Error(), "xoxb-secret") || strings.Contains(err.Error(), "sign-secret") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnAppResponseWithoutTheAppIsAnError(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, `{}`})
	_, err := stubClient(t, stub).CreateAgentApp(context.Background(), testNewAgentApp())
	if err == nil || err.Error() != "Agent Auth did not return the Slack app" {
		t.Fatalf("err = %v", err)
	}
}

func TestAPendingAppIsCreatedWithoutCredentials(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{201, `{"app":{"id":"app-1","slug":"mda/slack-app/dep-1","status":"pending"}}`})
	created, err := stubClient(t, stub).CreatePendingAgentApp(context.Background(), PendingAgentApp{
		Provider: "slack", DisplayName: "Slack app", OwnerID: "dep-1", Slug: "mda/slack-app/dep-1",
	})
	if err != nil || !created.IsPending() {
		t.Fatalf("created = %+v, err = %v", created, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v1/agent-auth/apps" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	const want = `{"provider":"slack","source":"existing","owner_id":"dep-1","slug":"mda/slack-app/dep-1","pending":true}`
	if sent.Body != want {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestAPendingAppIsCompletedWithItsCredentialsKeptOutOfErrors(t *testing.T) {
	existing := orderedObjectOf("bot_token", "xoxb-secret", "signing_secret", "sign-secret")
	stub := sequenceStub(t, cannedResponse{200, `{"id":"app-1","slug":"s","status":"active"}`})
	completed, err := stubClient(t, stub).CompleteAgentApp(context.Background(), "app-1", "Slack app", existing, nil)
	if err != nil || completed.IsPending() {
		t.Fatalf("completed = %+v, err = %v", completed, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v1/agent-auth/apps/app-1/existing" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	if sent.Body != `{"bot_token":"xoxb-secret","signing_secret":"sign-secret"}` {
		t.Fatalf("body = %s", sent.Body)
	}

	stub = sequenceStub(t, cannedResponse{409, `{"detail":"xoxb-secret is registered already"}`})
	_, err = stubClient(t, stub).CompleteAgentApp(context.Background(), "app-1", "Slack app", existing, []string{"xoxb-secret", "sign-secret"})
	if err == nil || strings.Contains(err.Error(), "xoxb-secret") {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallationsAreReadFromTheApp(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"items":[{"id":"inst-1","app_id":"app-1","external_id":"T123"}]}`})
	installed, err := stubClient(t, stub).AgentAppInstallations(context.Background(), "app-1")
	if err != nil || !reflect.DeepEqual(installed, []AgentAuthAppInstallation{{ID: "inst-1", ExternalID: "T123"}}) {
		t.Fatalf("installations = %+v, err = %v", installed, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "GET" || sent.Path != "/v1/agent-auth/apps/app-1/installations" || sent.Query != "page_size=100" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
}

func TestInstallationsAreReadFromEveryPage(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{200, `{"items":[{"external_id":"1"}],"next_cursor":"c2"}`},
		cannedResponse{200, `{"items":[{"external_id":"2"}],"next_cursor":null}`},
	)
	installed, err := stubClient(t, stub).AgentAppInstallations(context.Background(), "app-1")
	if err != nil || !reflect.DeepEqual(installed, []AgentAuthAppInstallation{{ExternalID: "1"}, {ExternalID: "2"}}) {
		t.Fatalf("installations = %+v, err = %v", installed, err)
	}
	if second := stub.recorded()[1]; !strings.Contains(second.Query, "cursor=c2") {
		t.Fatalf("second query = %s", second.Query)
	}

	stub = sequenceStub(t,
		cannedResponse{200, `{"items":[],"next_cursor":"c2"}`},
		cannedResponse{200, `{"items":[],"next_cursor":"c2"}`},
	)
	_, err = stubClient(t, stub).AgentAppInstallations(context.Background(), "app-1")
	if err == nil || err.Error() != "the app's installation list returned a repeated cursor" {
		t.Fatalf("err = %v", err)
	}
}

func TestAppsAreListedByOwner(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `[{"id":"app-1","slug":"mda/slack-app/agent-1"}]`})
	apps, supported, err := stubClient(t, stub).AgentAppsIfSupported(context.Background(), "agent-1")
	if err != nil || !supported || len(apps) != 1 || apps[0].ID != "app-1" {
		t.Fatalf("apps = %+v, supported = %v, err = %v", apps, supported, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "GET" || sent.Path != "/v1/agent-auth/apps" || sent.Query != "owner_id=agent-1" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}

	stub = sequenceStub(t, cannedResponse{404, `{}`})
	if _, supported, err := stubClient(t, stub).AgentAppsIfSupported(context.Background(), "agent-1"); err != nil || supported {
		t.Fatalf("supported = %v, err = %v", supported, err)
	}
}

func TestDeletingAGoneAppIsNotAnError(t *testing.T) {
	for _, tc := range []struct {
		local     bool
		wantQuery string
	}{
		{local: false, wantQuery: ""},
		{local: true, wantQuery: "local=true"},
	} {
		stub := sequenceStub(t, cannedResponse{404, `{}`})
		existed, err := stubClient(t, stub).DeleteAgentApp(context.Background(), "app-1", tc.local)
		if err != nil || existed {
			t.Fatalf("existed = %v, err = %v", existed, err)
		}
		sent := stub.recorded()[0]
		if sent.Method != "DELETE" || sent.Path != "/v1/agent-auth/apps/app-1" || sent.Query != tc.wantQuery {
			t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
		}
	}
}

func TestAnInstallationsTokensAreListed(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"items":[{"name":"bot","kind":"oauth2","status":"active","created_at":"2026-12-01T00:00:00Z","updated_at":"2026-12-01T00:00:00Z"}]}`})
	tokens, err := stubClient(t, stub).AgentAppInstallationTokens(context.Background(), "app-1", "inst-1")
	if err != nil || !reflect.DeepEqual(tokens, []AgentAuthInstallationToken{{Name: "bot", Kind: "oauth2", Status: "active"}}) {
		t.Fatalf("tokens = %+v, err = %v", tokens, err)
	}
	if sent := stub.recorded()[0]; sent.Method != "GET" || sent.Path != "/v1/agent-auth/apps/app-1/installations/inst-1/tokens" {
		t.Fatalf("request = %s %s", sent.Method, sent.Path)
	}
}
