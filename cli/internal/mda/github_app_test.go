package mda

import (
	"errors"
	"fmt"
	"testing"
)

func TestOnlyARefusedScopeChangeNamesTheMissingPermission(t *testing.T) {
	forbidden := fmt.Errorf("PATCH failed: %w", &APIError{Status: 403, Detail: "not authorized"})
	explained := explainForbiddenGitHubScopes(forbidden)
	const want = "the LangSmith API key deploy runs with needs the workspace permission workspaces:integrations:manage (Integrations: manage) to change the agent's GitHub token: PATCH failed: not authorized (HTTP 403)"
	if explained.Error() != want {
		t.Errorf("explained = %v", explained)
	}
	var api *APIError
	if !errors.As(explained, &api) || api.Status != 403 {
		t.Errorf("the status is lost: %v", explained)
	}
	for _, other := range []error{&APIError{Status: 404, Detail: "gone"}, errors.New("no network")} {
		if got := explainForbiddenGitHubScopes(other); got != other {
			t.Errorf("%v became %v", other, got)
		}
	}
}

func TestSetupFailureMessages(t *testing.T) {
	code := func(value string) *string { return &value }
	const stored = "The App was created on GitHub, but Agent Auth could not store it. Delete it on GitHub before trying again."
	for _, tc := range []struct {
		code     *string
		stranded []string
		want     string
	}{
		{code("app_creation_denied"), nil, "GitHub did not create the App. Create it on the GitHub page, or choose another account."},
		{code("app_store_failed"), nil, stored},
		{code("app_store_failed"), []string{"https://github.com/apps/a"}, stored + "\nhttps://github.com/apps/a"},
		{code("app_store_failed"), []string{"https://github.com/apps/a", "https://github.com/apps/b"}, stored + " Earlier attempts left Apps on GitHub too; delete them all (newest last):\nhttps://github.com/apps/a\nhttps://github.com/apps/b"},
		{code("other"), nil, "GitHub App setup failed (other)."},
		{nil, nil, "GitHub App setup failed. If GitHub created the App, delete it on GitHub before trying again."},
	} {
		if got := githubSetupFailureMessage(tc.code, tc.stranded); got != tc.want {
			t.Errorf("message = %q, want %q", got, tc.want)
		}
	}
}
