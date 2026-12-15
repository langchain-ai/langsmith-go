package mda

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func testExistingLinearApp(scopes []string) ExistingLinearApp {
	return ExistingLinearApp{
		ClientID:      "client-1",
		ClientSecret:  "linear-client-secret",
		WebhookSecret: "lin_wh_signing",
		Scopes:        scopes,
		AllowedScopes: scopes,
	}
}

func linearSentBody(t *testing.T, request recordedRequest) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(request.Body), &body); err != nil {
		t.Fatalf("body %q: %v", request.Body, err)
	}
	return body
}

func linearExistingBody() map[string]any {
	return map[string]any{
		"client_id":      "client-1",
		"client_secret":  "linear-client-secret",
		"webhook_secret": "lin_wh_signing",
		"scopes":         []any{"read", "write"},
		"allowed_scopes": []any{"read", "write"},
		"grant_type":     "client_credentials",
	}
}

func TestAnExistingLinearAppIsBroughtInWithItsCredentialsAndScopes(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{http.StatusCreated, `{"app":{
		"id":"app-1","provider":"linear","source":"existing",
		"slug":"mda/linear-app/dep-1","connection_id":"conn-1"}}`})
	created, err := stubClient(t, stub).BringLinearApp(context.Background(), "dep-1", "mda/linear-app/dep-1", testExistingLinearApp([]string{"read", "write"}))
	if err != nil {
		t.Fatal(err)
	}
	if created.ID != "app-1" || created.ConnectionID != "conn-1" {
		t.Fatalf("created = %+v", created)
	}

	sent := stub.recorded()[0]
	if sent.Method != http.MethodPost || sent.Path != "/v1/agent-auth/apps" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	want := map[string]any{
		"provider": "linear",
		"source":   "existing",
		"owner_id": "dep-1",
		"slug":     "mda/linear-app/dep-1",
		"existing": linearExistingBody(),
	}
	if got := linearSentBody(t, sent); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v, want %v", got, want)
	}
	// Agent Auth builds the OAuth provider itself.
	for _, field := range []string{"authorize_url", "token_url", "authorization_params"} {
		if strings.Contains(sent.Body, field) {
			t.Fatalf("%s sent: %s", field, sent.Body)
		}
	}
}

func TestAPendingLinearAppIsCompletedWithItsCredentialsAndScopes(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{http.StatusOK, `{
		"id":"app-1","provider":"linear","source":"existing",
		"slug":"mda/linear-app/dep-1","status":"active"}`})
	completed, err := stubClient(t, stub).CompleteLinearApp(context.Background(), "app-1", testExistingLinearApp([]string{"read", "write"}))
	if err != nil {
		t.Fatal(err)
	}
	if completed.IsPending() {
		t.Fatalf("completed = %+v", completed)
	}

	sent := stub.recorded()[0]
	if sent.Method != http.MethodPost || sent.Path != "/v1/agent-auth/apps/app-1/existing" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	if got := linearSentBody(t, sent); !reflect.DeepEqual(got, linearExistingBody()) {
		t.Fatalf("body = %v", got)
	}
}

func TestLinearAppErrorsNeverEchoTheSecrets(t *testing.T) {
	for _, tc := range []struct {
		status   int
		complete bool
	}{{http.StatusUnprocessableEntity, false}, {http.StatusConflict, true}} {
		stub := sequenceStub(t, cannedResponse{tc.status, `{"detail":"Linear refused linear-client-secret and lin_wh_signing"}`})
		client := stubClient(t, stub)
		var err error
		if tc.complete {
			_, err = client.CompleteLinearApp(context.Background(), "app-1", testExistingLinearApp(nil))
		} else {
			_, err = client.BringLinearApp(context.Background(), "dep-1", "mda/linear-app/dep-1", testExistingLinearApp(nil))
		}
		if err == nil {
			t.Fatalf("status %d: no error", tc.status)
		}
		for _, secret := range []string{"linear-client-secret", "lin_wh_signing"} {
			if strings.Contains(err.Error(), secret) {
				t.Fatalf("status %d: %v", tc.status, err)
			}
		}
	}
}

func TestTheLinearTokenSessionIsStartedOnTheAppForItsAgent(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{http.StatusCreated, `{
		"id":"session-1","kind":"authorization","agent_auth_app_id":"app-1",
		"owner_type":"agent","owner_id":"dep-1","status":"completed"}`})
	started, err := stubClient(t, stub).StartLinearAppSession(context.Background(), "app-1", "dep-1")
	if err != nil {
		t.Fatal(err)
	}
	if started.Status != "completed" {
		t.Fatalf("started = %+v", started)
	}

	sent := stub.recorded()[0]
	if sent.Method != http.MethodPost || sent.Path != "/v1/agent-auth/oauth-authorization-sessions" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	want := map[string]any{"agent_auth_app_id": "app-1", "owner_type": "agent", "owner_id": "dep-1"}
	if got := linearSentBody(t, sent); !reflect.DeepEqual(got, want) {
		t.Fatalf("body = %v", got)
	}
}
