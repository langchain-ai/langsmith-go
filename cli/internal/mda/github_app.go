package mda

// Port of crates/mda/src/deploy/github_app/mod.rs and session.rs: what both
// GitHub channel setups use. The channel's requirements, as the runtime
// declares them, are in github_app_manifest.go; what the user says about the
// App in github_app_input.go; the report on the App in github_app_report.go.
//
// The slugs of a deployment's GitHub App in Agent Auth (githubAppSlugs) are in
// channel_teardown.go, which delete shares. An App set up for the webhook
// transport also names its connection, and the values stored next to it, with
// them.

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// githubIntegrationsManage is the workspace permission Agent Auth checks
// before it changes an OAuth provider, such as the scopes of the App's tokens.
const githubIntegrationsManage = "workspaces:integrations:manage"

// explainForbiddenGitHubScopes names the permission deploy's credentials are
// missing when Agent Auth refused to change the token's scopes, so whoever
// reads the log knows what to grant, instead of only "not authorized". Any
// other error is returned as it is.
func explainForbiddenGitHubScopes(err error) error {
	var api *APIError
	if !errors.As(err, &api) || api.Status != http.StatusForbidden {
		return err
	}
	return fmt.Errorf("the LangSmith API key deploy runs with needs the workspace permission %s (Integrations: manage) to change the agent's GitHub token: %w", githubIntegrationsManage, err)
}

// githubSetupExpired is what both setups say about an Agent Auth session that
// creates or installs a GitHub App and was not finished in time.
const githubSetupExpired = "The GitHub App setup was not finished in time. If an organization owner has to approve the installation, ask them to, then run `mda deploy` again."

// githubSetupFailureMessage is why a setup session failed, from its
// error_code (nil when it has none). stranded are the pages of the Apps GitHub
// created that Agent Auth could not store, newest last.
func githubSetupFailureMessage(code *string, stranded []string) string {
	if code == nil {
		return "GitHub App setup failed. If GitHub created the App, delete it on GitHub before trying again."
	}
	switch *code {
	case "app_creation_denied":
		return "GitHub did not create the App. Create it on the GitHub page, or choose another account."
	case "conversion_failed":
		return "GitHub could not hand over the new App; its one-time code may have expired. If GitHub shows the App, delete it there before trying again."
	case "connection_failed":
		return "Agent Auth could not look up the GitHub App it was setting up, so it did not finish creating it. If GitHub shows the App, delete it there before trying again."
	case "app_store_failed":
		const message = "The App was created on GitHub, but Agent Auth could not store it. Delete it on GitHub before trying again."
		switch len(stranded) {
		case 0:
			return message
		case 1:
			return message + "\n" + stranded[0]
		}
		return message + " Earlier attempts left Apps on GitHub too; delete them all (newest last):\n" + strings.Join(stranded, "\n")
	}
	return fmt.Sprintf("GitHub App setup failed (%s).", *code)
}
