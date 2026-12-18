package mda

import (
	"context"
	"testing"
)

const testGitHubAgentAuthApp = "11111111-2222-3333-4444-555555555555"

func TestTheReportReadsTheAppFromAgentAuth(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{
		"id": "` + testGitHubAgentAuthApp + `", "source": "manifest", "slug": "mda/github-app/dep",
		"app_metadata": { "slug": "acme-triage", "html_url": "https://github.com/apps/acme-triage", "bot_id": "4242" },
		"github": {
			"app": {
				"id": 42, "slug": "acme-triage", "name": "acme-triage",
				"owner": { "login": "acme", "type": "Organization" },
				"permissions": { "issues": "write", "metadata": "read" },
				"events": ["issues"],
				"webhook_url": "https://agent.example/channels/github/events"
			},
			"installations": [{
				"id": 7, "account": { "login": "acme", "type": "Organization" },
				"repository_selection": "selected", "repositories": ["acme/api"],
				"repositories_truncated": true,
				"permissions": { "issues": "write", "metadata": "read" },
				"settings_url": "https://github.com/organizations/acme/settings/installations/7"
			}],
			"installation_requests": [{ "account": { "login": "globex", "type": "Organization" } }],
			"installation_requests_truncated": true
		}
	}`})

	outcome := stubClient(t, stub).GitHubAppReport(context.Background(), testGitHubAgentAuthApp, true)

	request := stub.recorded()[0]
	if request.Method != "GET" || request.Path != "/v1/agent-auth/apps/"+testGitHubAgentAuthApp || request.Query != "include=repositories" {
		t.Errorf("request = %s %s?%s", request.Method, request.Path, request.Query)
	}
	if request.Header.Get("X-Api-Key") != "lsv2_pt_secret" {
		t.Errorf("headers = %v", request.Header)
	}
	if outcome.Kind != GitHubSynced || outcome.Status == nil {
		t.Fatalf("expected a report, got %+v", outcome)
	}
	status := outcome.Status
	if status.App.ID != 42 || status.App.Slug != "acme-triage" || !status.App.Owner.IsOrganization() {
		t.Errorf("app = %+v", status.App)
	}
	if status.App.BotID == nil || *status.App.BotID != 4242 {
		t.Errorf("bot ID = %v", status.App.BotID)
	}
	if status.App.WebhookURL == nil || *status.App.WebhookURL != "https://agent.example/channels/github/events" {
		t.Errorf("webhook = %v", status.App.WebhookURL)
	}
	installation := status.Installations[0]
	if installation.ID != 7 || len(installation.Repositories) != 1 || installation.Repositories[0] != "acme/api" || !installation.RepositoriesTruncated {
		t.Errorf("installation = %+v", installation)
	}
	if status.InstallationRequests[0].Account.Login != "globex" || status.InstallationRequests[0].Requester != nil || !status.InstallationRequestsTruncated {
		t.Errorf("requests = %+v", status.InstallationRequests)
	}
}

func TestAPendingAppHasNoReport(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{ "id": "` + testGitHubAgentAuthApp + `", "slug": "x" }`})
	if outcome := stubClient(t, stub).GitHubAppReport(context.Background(), testGitHubAgentAuthApp, true); outcome != (GitHubSyncOutcome{Kind: GitHubNotCreated}) {
		t.Errorf("outcome = %+v", outcome)
	}
}

func TestTheReportListsRepositoriesOnlyWhenAsked(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{ "id": "` + testGitHubAgentAuthApp + `", "slug": "x" }`})
	stubClient(t, stub).GitHubAppReport(context.Background(), testGitHubAgentAuthApp, false)
	if request := stub.recorded()[0]; request.Query != "" {
		t.Errorf("query = %q", request.Query)
	}
}

func TestTheWebhookIsPointedWithAPatch(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{}`})
	if err := stubClient(t, stub).PointGitHubAppWebhook(context.Background(), testGitHubAgentAuthApp, "https://agent.example/channels/github/events"); err != nil {
		t.Fatal(err)
	}
	request := stub.recorded()[0]
	if request.Method != "PATCH" || request.Path != "/v1/agent-auth/apps/"+testGitHubAgentAuthApp || request.Query != "" {
		t.Errorf("request = %s %s?%s", request.Method, request.Path, request.Query)
	}
	if want := `{"manifest":{"webhook_url":"https://agent.example/channels/github/events"},"overwrite_external":true}`; request.Body != want {
		t.Errorf("body = %s", request.Body)
	}
}

func TestTheReportMapsErrorStatuses(t *testing.T) {
	for status, want := range map[int]GitHubSyncOutcome{
		404: {Kind: GitHubMissingCredentials},
		403: {Kind: GitHubMissingCredentials},
		422: {Kind: GitHubInvalidCredentials},
		502: {Kind: GitHubUnavailable, Reason: "HTTP 502"},
	} {
		stub := sequenceStub(t, cannedResponse{status, `{"error":"x","message":"y"}`})
		if outcome := stubClient(t, stub).GitHubAppReport(context.Background(), testGitHubAgentAuthApp, true); outcome != want {
			t.Errorf("%d: outcome = %+v", status, outcome)
		}
	}
}

func TestTheReportRejectsAMalformedAnswer(t *testing.T) {
	const unexpected = "Agent Auth returned an unexpected GitHub App status"
	for _, body := range []string{
		`{"github":{"unexpected":true}}`,
		`{"github":{"app":{"id":42,"slug":"acme-triage"}}}`,
		`{"github":{"app":{"id":"42","slug":"acme-triage","owner":{"login":"acme"}}}}`,
		`{"github":{"app":{"id":42,"slug":"acme-triage","owner":{"login":"acme"}},"installations":[{"id":7}]}}`,
		`{"github":{"app":{"id":42,"slug":"acme-triage","owner":{"login":"acme"}},"installation_requests":[{"requester":{"login":"alice"}}]}}`,
		`[]`,
	} {
		stub := sequenceStub(t, cannedResponse{200, body})
		if outcome := stubClient(t, stub).GitHubAppReport(context.Background(), testGitHubAgentAuthApp, true); outcome != (GitHubSyncOutcome{Kind: GitHubUnavailable, Reason: unexpected}) {
			t.Errorf("%s: outcome = %+v", body, outcome)
		}
	}
}

func TestTheReportNamesAnUnreachableAgentAuth(t *testing.T) {
	client := testClient(t, "http://127.0.0.1:1", "http://127.0.0.1:1", "")
	want := GitHubSyncOutcome{Kind: GitHubUnavailable, Reason: "Agent Auth could not be reached"}
	if outcome := client.GitHubAppReport(context.Background(), testGitHubAgentAuthApp, true); outcome != want {
		t.Errorf("outcome = %+v", outcome)
	}
}

func TestAnInstallationWithoutRepositoriesListsNoneRatherThanZero(t *testing.T) {
	var unlisted, none GitHubInstallation
	if err := decodeInto(map[string]any{}, &unlisted); err != nil || unlisted.Repositories != nil {
		t.Fatalf("unlisted = %#v, %v", unlisted.Repositories, err)
	}
	if err := decodeInto(map[string]any{"repositories": []any{}}, &none); err != nil || none.Repositories == nil {
		t.Fatalf("none = %#v, %v", none.Repositories, err)
	}
}
