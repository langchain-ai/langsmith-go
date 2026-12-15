package mda

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

func TestGrantStatusesMapToWhatSetupDoesWithThem(t *testing.T) {
	for _, tc := range []struct {
		status  string
		present bool
		want    AgentGrant
	}{
		{"", false, AgentGrant{State: AgentGrantActive}},
		{"active", true, AgentGrant{State: AgentGrantActive}},
		{"authorization_required", true, AgentGrant{State: AgentGrantAuthorizationRequired}},
		// A revoke keeps the app and asks for consent again; it is not missing.
		{"revocation_pending", true, AgentGrant{State: AgentGrantRevoked}},
		{"something_new", true, AgentGrant{State: AgentGrantUnknown, Status: "something_new"}},
	} {
		if got := agentGrantFromStatus(tc.status, tc.present); got != tc.want {
			t.Errorf("%q: got %+v, want %+v", tc.status, got, tc.want)
		}
	}
}

func TestAgentOAuthGrantReadsTheCredentialsStatusNeverItsToken(t *testing.T) {
	const (
		connectionID = "99999999-9999-4999-8999-999999999999"
		credential   = "88888888-8888-4888-8888-888888888888"
		agent        = "11111111-1111-4111-8111-111111111111"
	)
	connection := func(credentialID string) string {
		linked := ""
		if credentialID != "" {
			linked = `,"credential_id":"` + credentialID + `"`
		}
		return `{"id":"` + connectionID + `","slug":"mda/linear-app/x","display_name":"mda/linear-app/x",
			"credential":{"kind":"secret"` + linked + `},
			"created_at":"2026-08-27T00:00:00Z","updated_at":"2026-08-27T00:00:00Z"}`
	}
	metadata := func(status string) string {
		return `{"credential_id":"` + credential + `","kind":"oauth2",
			"oauth2":{"status":"` + status + `","token_type":"Bearer","scopes":["read"]}}`
	}
	grant := func(t *testing.T, responses ...cannedResponse) (AgentGrant, *stubServer) {
		t.Helper()
		stub := sequenceStub(t, responses...)
		got, err := stubClient(t, stub).AgentOAuthGrant(context.Background(), connectionID, agent)
		if err != nil {
			t.Fatal(err)
		}
		return got, stub
	}

	got, stub := grant(t, cannedResponse{http.StatusOK, connection(credential)}, cannedResponse{http.StatusOK, metadata("active")})
	if got != (AgentGrant{State: AgentGrantActive}) {
		t.Fatalf("grant = %+v", got)
	}
	requests := stub.recorded()
	if owner := requests[0]; owner.Path != "/v1/agent-auth/connections/"+connectionID ||
		!strings.Contains(owner.Query, "credential_owner_type=agent") || !strings.Contains(owner.Query, "credential_owner_id=11111111") {
		t.Fatalf("owner request = %s?%s", owner.Path, owner.Query)
	}
	if read := requests[1]; read.Method != http.MethodGet || read.Path != "/v1/agent-auth/credentials/"+credential {
		t.Fatalf("credential request = %s %s", read.Method, read.Path)
	}

	for _, tc := range []struct {
		status string
		want   AgentGrant
	}{
		// A lapsed grant keeps its credential, marked for consent.
		{"authorization_required", AgentGrant{State: AgentGrantAuthorizationRequired}},
		{"revocation_pending", AgentGrant{State: AgentGrantRevoked}},
		// A status this CLI does not know is named, not taken as active.
		{"suspended", AgentGrant{State: AgentGrantUnknown, Status: "suspended"}},
	} {
		got, _ := grant(t, cannedResponse{http.StatusOK, connection(credential)}, cannedResponse{http.StatusOK, metadata(tc.status)})
		if got != tc.want {
			t.Errorf("%s: grant = %+v", tc.status, got)
		}
	}
	// No credential for the agent at all.
	if got, _ := grant(t, cannedResponse{http.StatusOK, connection("")}); got != (AgentGrant{State: AgentGrantMissing}) {
		t.Fatalf("grant = %+v", got)
	}
}
