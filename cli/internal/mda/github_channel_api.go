package mda

// Port of crates/mda/src/langsmith/github_channel.rs: an agent's GitHub App,
// as Agent Auth reports it.
//
// Agent Auth holds the App's private key, so it, not the CLI or the
// deployment, signs GitHub App requests. `GET /v1/agent-auth/apps/{id}`
// returns the App's state as GitHub reports it for the CLI to report on, and
// `PATCH` points its webhook at the deployment.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// GitHubAccount is a GitHub user or organization.
type GitHubAccount struct {
	Login string `json:"login"`
	// Kind is GitHub's account type, such as `Organization`.
	Kind string `json:"type"`
}

// IsOrganization reports whether the account is an organization.
func (a GitHubAccount) IsOrganization() bool { return a.Kind == "Organization" }

// GitHubApp is a GitHub App as GitHub reports it.
type GitHubApp struct {
	ID          uint64            `json:"id"`
	Slug        string            `json:"slug"`
	Name        string            `json:"name"`
	Owner       GitHubAccount     `json:"owner"`
	Permissions map[string]string `json:"permissions"`
	Events      []string          `json:"events"`
	// BotID is the App's bot account, once Agent Auth has recorded it.
	BotID *uint64 `json:"bot_id"`
	// WebhookURL is where the App's webhook points; nil when it has none.
	WebhookURL *string `json:"webhook_url"`
}

// GitHubInstallation is one installation of a GitHub App.
type GitHubInstallation struct {
	ID      uint64        `json:"id"`
	Account GitHubAccount `json:"account"`
	// RepositorySelection is `all` or `selected`.
	RepositorySelection   string   `json:"repository_selection"`
	Repositories          []string `json:"repositories"`
	RepositoriesTruncated bool     `json:"repositories_truncated"`
	// Permissions are the ones the installation has accepted.
	Permissions map[string]string `json:"permissions"`
	SuspendedAt *string           `json:"suspended_at"`
	SettingsURL *string           `json:"settings_url"`
}

// GitHubInstallationRequest is a request to install a GitHub App that an
// owner of the account has not approved yet.
type GitHubInstallationRequest struct {
	Account   GitHubAccount  `json:"account"`
	Requester *GitHubAccount `json:"requester"`
}

// GitHubChannelStatus is the App as GitHub reports it.
type GitHubChannelStatus struct {
	App           GitHubApp            `json:"app"`
	Installations []GitHubInstallation `json:"installations"`
	// InstallationsTruncated is whether the App has more installations than
	// Installations lists: Agent Auth reports only the first 100.
	InstallationsTruncated bool                        `json:"installations_truncated"`
	InstallationRequests   []GitHubInstallationRequest `json:"installation_requests"`
	// InstallationRequestsTruncated is whether more installation requests are
	// pending than InstallationRequests lists: Agent Auth reports only the
	// first 100.
	InstallationRequestsTruncated bool `json:"installation_requests_truncated"`
}

// GitHubSyncKind is how one report ended.
type GitHubSyncKind int

const (
	// GitHubSynced: GitHub reported the App; the outcome carries the report.
	GitHubSynced GitHubSyncKind = iota
	// GitHubMissingCredentials: Agent Auth has no GitHub App for this agent,
	// or the caller cannot see it (403/404).
	GitHubMissingCredentials
	// GitHubInvalidCredentials: GitHub rejected the stored credentials (422).
	GitHubInvalidCredentials
	// GitHubNotCreated: the App is still pending, so GitHub has nothing to
	// report.
	GitHubNotCreated
	// GitHubUnavailable: network, GitHub, or server trouble; the outcome
	// carries a short reason.
	GitHubUnavailable
)

// GitHubSyncOutcome is the result of one report. Only GitHubUnavailable is not
// the developer's to fix.
type GitHubSyncOutcome struct {
	Kind GitHubSyncKind
	// Status is the report, for GitHubSynced.
	Status *GitHubChannelStatus
	// Reason is why there is no report, for GitHubUnavailable.
	Reason string
}

func githubUnavailable(reason string) GitHubSyncOutcome {
	return GitHubSyncOutcome{Kind: GitHubUnavailable, Reason: reason}
}

// githubAppReportTimeout bounds the App report, which lists every installation's
// repositories and can take longer than requestTimeout.
const githubAppReportTimeout = 5 * time.Minute

// GitHubAppReport is the agent's App as GitHub reports it now. With
// repositories, each installation limited to selected repositories also lists
// them, which costs Agent Auth a GitHub token and listing per installation.
func (c *Client) GitHubAppReport(ctx context.Context, appID string, repositories bool) GitHubSyncOutcome {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return githubUnavailable(err.Error())
	}
	var params []Param
	if repositories {
		params = []Param{{Key: "include", Value: "repositories"}}
	}
	value, err := c.RequestWithTimeout(ctx, base, http.MethodGet, pathAgentAuthApp(appID), params, nil, githubAppReportTimeout)
	return classifyGitHubSyncResult(value, err)
}

// PointGitHubAppWebhook points the agent's App's webhook at webhookURL,
// replacing whatever it points at now. Callers ask first when that is someone
// else's.
func (c *Client) PointGitHubAppWebhook(ctx context.Context, appID, webhookURL string) error {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return err
	}
	payload := orderedObjectOf(
		"manifest", orderedObjectOf("webhook_url", webhookURL),
		"overwrite_external", true,
	)
	_, err = c.Request(ctx, base, http.MethodPatch, pathAgentAuthApp(appID), nil, payload)
	return err
}

func classifyGitHubSyncResult(value any, err error) GitHubSyncOutcome {
	if err != nil {
		var api *APIError
		switch {
		case !errors.As(err, &api):
			if githubRequestNotSent(err) {
				return githubUnavailable("Agent Auth could not be reached")
			}
			return githubUnavailable(err.Error())
		case api.Status == http.StatusNotFound || api.Status == http.StatusForbidden:
			return GitHubSyncOutcome{Kind: GitHubMissingCredentials}
		case api.Status == http.StatusUnprocessableEntity:
			return GitHubSyncOutcome{Kind: GitHubInvalidCredentials}
		}
		return githubUnavailable(fmt.Sprintf("HTTP %d", api.Status))
	}
	status, botID, err := decodeGitHubAppDetails(value)
	switch {
	case err != nil:
		return githubUnavailable("Agent Auth returned an unexpected GitHub App status")
	case status == nil:
		return GitHubSyncOutcome{Kind: GitHubNotCreated}
	}
	// The bot account is the one Agent Auth recorded with the app.
	status.App.BotID = botID
	return GitHubSyncOutcome{Kind: GitHubSynced, Status: status}
}

// githubRequestNotSent reports whether err is the request failing on the way,
// rather than an answer the CLI could not read.
func githubRequestNotSent(err error) bool {
	var transport *url.Error
	var network net.Error
	return errors.As(err, &transport) || errors.As(err, &network)
}

// decodeGitHubAppDetails reads an app as `GET /v1/agent-auth/apps/{id}`
// returns it: GitHub's report, nil while the App is pending, and the bot ID
// Agent Auth recorded.
func decodeGitHubAppDetails(value any) (*GitHubChannelStatus, *uint64, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, nil, errors.New("invalid type: expected an app")
	}
	var details struct {
		AppMetadata *struct {
			BotID *string `json:"bot_id"`
		} `json:"app_metadata"`
	}
	if err := decodeInto(value, &details); err != nil {
		return nil, nil, err
	}
	var botID *uint64
	if details.AppMetadata != nil && details.AppMetadata.BotID != nil {
		if id, err := strconv.ParseUint(*details.AppMetadata.BotID, 10, 64); err == nil {
			botID = &id
		}
	}
	if fields["github"] == nil {
		return nil, botID, nil
	}
	if err := checkGitHubChannelStatus(fields["github"]); err != nil {
		return nil, nil, err
	}
	status := &GitHubChannelStatus{}
	if err := decodeInto(fields["github"], status); err != nil {
		return nil, nil, err
	}
	return status, botID, nil
}

// checkGitHubChannelStatus fails when the report lacks a field the CLI cannot
// do without: decoding alone would read a missing one as empty.
func checkGitHubChannelStatus(value any) error {
	status, err := requireGitHubFields(value, "app")
	if err != nil {
		return err
	}
	app, err := requireGitHubFields(status["app"], "id", "slug", "owner")
	if err != nil {
		return err
	}
	if _, err := requireGitHubFields(app["owner"], "login"); err != nil {
		return err
	}
	installations, _ := status["installations"].([]any)
	for _, installation := range installations {
		fields, err := requireGitHubFields(installation, "id", "account")
		if err != nil {
			return err
		}
		if _, err := requireGitHubFields(fields["account"], "login"); err != nil {
			return err
		}
	}
	requests, _ := status["installation_requests"].([]any)
	for _, request := range requests {
		fields, err := requireGitHubFields(request, "account")
		if err != nil {
			return err
		}
		if _, err := requireGitHubFields(fields["account"], "login"); err != nil {
			return err
		}
		if fields["requester"] != nil {
			if _, err := requireGitHubFields(fields["requester"], "login"); err != nil {
				return err
			}
		}
	}
	return nil
}

func requireGitHubFields(value any, names ...string) (map[string]any, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("invalid type: expected an object")
	}
	for _, name := range names {
		if fields[name] == nil {
			return nil, errMissingField(name)
		}
	}
	return fields, nil
}
