package mda

// Port of crates/mda/src/langsmith/agent_auth_apps.rs: Agent Auth apps, for
// any provider. Each provider builds the body its Agent Auth provider takes.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// AgentAuthApp is an Agent Auth app, as the CLI needs it.
type AgentAuthApp struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	// Source is `manifest` or `existing`.
	Source string `json:"source"`
	// Slug is the slug of the app's OAuth connection.
	Slug string `json:"slug"`
	// AppID is the provider's ID for the app: GitHub's App ID, or a Linear
	// app's client ID. Empty while the app is pending.
	AppID string `json:"app_id"`
	// Status is Agent Auth's state of the app; see IsPending.
	Status      string         `json:"status"`
	Manifest    storedManifest `json:"manifest"`
	AppMetadata *appMetadata   `json:"app_metadata"`
	// StrandedApps are apps GitHub created for this app that Agent Auth could
	// not store, oldest first. They stay on GitHub until someone deletes them
	// there.
	StrandedApps []appMetadata `json:"stranded_apps"`
	ConnectionID string        `json:"connection_id"`
	// OAuthProviderID is the OAuth provider that mints a GitHub App's
	// installation tokens.
	OAuthProviderID string `json:"oauth_provider_id"`
	CreatedAt       string `json:"created_at"`
}

// IsPending reports whether the provider's app doesn't exist yet, or its
// credentials aren't stored.
func (a AgentAuthApp) IsPending() bool { return a.Status == "pending" }

func (a AgentAuthApp) age(now time.Time) (time.Duration, bool) {
	created, err := time.Parse(time.RFC3339, a.CreatedAt)
	if err != nil {
		return 0, false
	}
	return max(now.Sub(created), 0), true
}

func (a AgentAuthApp) inProgress() (string, bool) {
	switch a.Status {
	case "creating", "deleting":
		return a.Status, true
	}
	return "", false
}

// storedManifest is what the CLI reads back from an app's manifest.
type storedManifest struct {
	// WebhookURL is where Agent Auth last pointed the App's webhook.
	WebhookURL string `json:"webhook_url"`
}

// appMetadata is what GitHub assigned an app, or an App it created that Agent
// Auth could not store.
type appMetadata struct {
	Slug    string `json:"slug"`
	HTMLURL string `json:"html_url"`
}

// AgentAuthAppInstallation is one provider account an app is installed in.
type AgentAuthAppInstallation struct {
	// ID is Agent Auth's ID for the installation.
	ID string `json:"id"`
	// ExternalID is the provider account, such as a Slack team ID.
	ExternalID string `json:"external_id"`
}

// AgentAuthInstallationToken is a token an installation keeps, without its
// value.
type AgentAuthInstallationToken struct {
	Name string `json:"name"`
	// Kind is secret or oauth2.
	Kind string `json:"kind"`
	// Status is an oauth2 token's: active when usable.
	Status string `json:"status"`
}

// Agent Auth's problem types for an account the GitHub App can't be recorded
// in.
const (
	githubInstallationNotFound  = "github-installation-not-found"
	githubInstallationSuspended = "github-installation-suspended"
)

// agentAppInstallationsPageSize is the installations route's largest page.
const agentAppInstallationsPageSize = "100"

// NewAgentApp is an app an agent brings, as its provider describes it.
type NewAgentApp struct {
	Provider string
	// DisplayName is how messages name the app, such as "GitHub App".
	DisplayName string
	OwnerID     string
	Slug        string
	// Existing is the provider's `existing` body.
	Existing any
	// Secrets are values in Existing that never show up in errors.
	Secrets []string
}

// PendingAgentApp is an app the agent will bring, stored before its
// credentials exist.
type PendingAgentApp struct {
	Provider string
	// DisplayName is how messages name the app, such as "Slack app".
	DisplayName string
	OwnerID     string
	Slug        string
}

func pathAgentAuthAppExisting(appID string) string {
	return pathAgentAuthApp(appID) + "/existing"
}

func pathAgentAuthAppInstallations(appID string) string {
	return pathAgentAuthApp(appID) + "/installations"
}

func pathAgentAuthAppInstallation(appID, installationID string) string {
	return pathAgentAuthAppInstallations(appID) + "/" + installationID
}

func githubPage(url string) (string, bool) {
	return url, strings.HasPrefix(url, "https://github.com/")
}

// htmlURL is the App's page on GitHub, once it exists.
func (a AgentAuthApp) htmlURL() (string, bool) {
	if a.AppMetadata == nil {
		return "", false
	}
	return githubPage(a.AppMetadata.HTMLURL)
}

// strandedURLs are the pages of the Apps GitHub created that Agent Auth could
// not store, oldest first.
func (a AgentAuthApp) strandedURLs() []string {
	var urls []string
	for _, stranded := range a.StrandedApps {
		if url, ok := githubPage(stranded.HTMLURL); ok {
			urls = append(urls, url)
		}
	}
	return urls
}

// CreateAgentApp stores an app the agent brings as the agent's.
func (c *Client) CreateAgentApp(ctx context.Context, app NewAgentApp) (AgentAuthApp, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AgentAuthApp{}, err
	}
	payload := orderedObjectOf(
		"provider", app.Provider,
		"source", "existing",
		"owner_id", app.OwnerID,
		"slug", app.Slug,
		"existing", app.Existing,
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthApps, nil, payload)
	if err != nil {
		return AgentAuthApp{}, redactSecrets(err, app.Secrets)
	}
	return decodeAgentApp(value, app.DisplayName)
}

// CreatePendingAgentApp stores an app the agent will bring, before its
// credentials exist, so its ID can go into the provider's settings first.
func (c *Client) CreatePendingAgentApp(ctx context.Context, app PendingAgentApp) (AgentAuthApp, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AgentAuthApp{}, err
	}
	payload := orderedObjectOf(
		"provider", app.Provider,
		"source", "existing",
		"owner_id", app.OwnerID,
		"slug", app.Slug,
		"pending", true,
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthApps, nil, payload)
	if err != nil {
		return AgentAuthApp{}, err
	}
	return decodeAgentApp(value, app.DisplayName)
}

// CompleteAgentApp stores a pending app's credentials, the provider's
// `existing` body. secrets never show up in errors.
func (c *Client) CompleteAgentApp(ctx context.Context, appID, displayName string, existing any, secrets []string) (AgentAuthApp, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AgentAuthApp{}, err
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthAppExisting(appID), nil, existing)
	if err != nil {
		return AgentAuthApp{}, redactSecrets(err, secrets)
	}
	// Unlike create, completing answers with the bare app.
	var app AgentAuthApp
	if err := decodeInto(value, &app); err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to decode the %s: %w", displayName, err)
	}
	return app, nil
}

// AgentAppInstallations lists the accounts the app is installed in, every
// page of them: a GitHub App can be installed in many.
func (c *Client) AgentAppInstallations(ctx context.Context, appID string) ([]AgentAuthAppInstallation, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	path := pathAgentAuthAppInstallations(appID)
	var cursor *string
	installations := []AgentAuthAppInstallation{}
	for {
		params := []Param{{Key: "page_size", Value: agentAppInstallationsPageSize}}
		if cursor != nil {
			params = append(params, Param{Key: "cursor", Value: *cursor})
		}
		value, err := c.Request(ctx, base, http.MethodGet, path, params, nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items      *[]AgentAuthAppInstallation `json:"items"`
			NextCursor *string                     `json:"next_cursor"`
		}
		if err := decodeInto(value, &page); err != nil {
			return nil, fmt.Errorf("failed to decode the app's installations: %w", err)
		}
		if page.Items == nil {
			return nil, fmt.Errorf("failed to decode the app's installations: %w", errMissingField("items"))
		}
		installations = append(installations, *page.Items...)
		switch {
		case page.NextCursor == nil:
			return installations, nil
		case cursor != nil && *cursor == *page.NextCursor:
			return nil, errors.New("the app's installation list returned a repeated cursor")
		}
		cursor = page.NextCursor
	}
}

// AddGitHubInstallation records the App's installation in account, an
// organization or user login, without a token, and returns it with GitHub's
// report of it. Recording one already recorded returns it unchanged.
func (c *Client) AddGitHubInstallation(ctx context.Context, appID, account string) (AgentAuthAppInstallation, GitHubInstallation, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AgentAuthAppInstallation{}, GitHubInstallation{}, err
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthAppInstallations(appID), nil, orderedObjectOf("account", account))
	if err != nil {
		var api *APIError
		if errors.As(err, &api) {
			switch api.Type {
			case githubInstallationNotFound:
				return AgentAuthAppInstallation{}, GitHubInstallation{}, userInput("The GitHub App is not installed in %s. Install it in that account on GitHub, then run `mda deploy` again.", account)
			case githubInstallationSuspended:
				return AgentAuthAppInstallation{}, GitHubInstallation{}, userInput("The GitHub App's installation in %s is suspended. Unsuspend it in the account's settings on GitHub, then run `mda deploy` again.", account)
			}
		}
		return AgentAuthAppInstallation{}, GitHubInstallation{}, fmt.Errorf("failed to record the GitHub App's installation in %s: %w", account, err)
	}
	var added struct {
		AgentAuthAppInstallation
		Details *GitHubInstallation `json:"details"`
	}
	if err := decodeInto(value, &added); err != nil {
		return AgentAuthAppInstallation{}, GitHubInstallation{}, fmt.Errorf("failed to decode the GitHub App's installation in %s: %w", account, err)
	}
	if added.Details == nil {
		return AgentAuthAppInstallation{}, GitHubInstallation{}, fmt.Errorf("failed to decode the GitHub App's installation in %s: %w", account, errMissingField("details"))
	}
	return added.AgentAuthAppInstallation, *added.Details, nil
}

// AgentAppInstallationTokens are the tokens the app's installation
// installationID, Agent Auth's ID for it, keeps.
func (c *Client) AgentAppInstallationTokens(ctx context.Context, appID, installationID string) ([]AgentAuthInstallationToken, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	value, err := c.Request(ctx, base, http.MethodGet, pathAgentAuthAppInstallation(appID, installationID)+"/tokens", nil, nil)
	if err != nil {
		return nil, err
	}
	var listed struct {
		Items *[]AgentAuthInstallationToken `json:"items"`
	}
	if err := decodeInto(value, &listed); err != nil {
		return nil, fmt.Errorf("failed to decode the installation's tokens: %w", err)
	}
	if listed.Items == nil {
		return nil, fmt.Errorf("failed to decode the installation's tokens: %w", errMissingField("items"))
	}
	return *listed.Items, nil
}

// DeleteAgentAppInstallation deletes the app's installation installationID,
// Agent Auth's ID for it, with its token and Channel Service subscriptions.
// Already gone counts as deleted.
func (c *Client) DeleteAgentAppInstallation(ctx context.Context, appID, installationID string) error {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return err
	}
	_, _, err = c.RequestOptional(ctx, base, http.MethodDelete, pathAgentAuthAppInstallation(appID, installationID), nil, nil)
	return err
}

// AgentAppsIfSupported lists the apps ownerID owns. supported is false when
// this LangSmith has no Agent Auth apps, so no channel could have set one up.
func (c *Client) AgentAppsIfSupported(ctx context.Context, ownerID string) (apps []AgentAuthApp, supported bool, err error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, false, err
	}
	value, found, err := c.RequestOptional(ctx, base, http.MethodGet, pathAgentAuthApps, []Param{{Key: "owner_id", Value: ownerID}}, nil)
	if err != nil || !found {
		return nil, false, err
	}
	if err := decodeInto(value, &apps); err != nil {
		return nil, false, fmt.Errorf("failed to decode the agent's apps: %w", err)
	}
	return apps, true, nil
}

// DeleteAgentApp deletes an app with everything Agent Auth stored for it,
// reporting false when it was already gone.
func (c *Client) DeleteAgentApp(ctx context.Context, appID string, local bool) (bool, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return false, err
	}
	var params []Param
	if local {
		params = []Param{{Key: "local", Value: "true"}}
	}
	_, found, err := c.RequestOptional(ctx, base, http.MethodDelete, pathAgentAuthApp(appID), params, nil)
	return found, err
}

const (
	problemManagerSignInRequired = "agent-auth-manager-sign-in-required"
	problemSlackApprovalRequired = "slack-app-approval-required"
	problemSlackApprovalPending  = "slack-app-approval-pending"
	problemSlackApprovalDenied   = "slack-app-approval-denied"
)

func isProblem(err error, problemType string) bool {
	var api *APIError
	return errors.As(err, &api) && api.Type == problemType
}

func (c *Client) CreateManagedSlackApp(ctx context.Context, ownerID, slug string, manifest any) (AgentAuthApp, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AgentAuthApp{}, err
	}
	payload := orderedObjectOf(
		"provider", slackAppProvider,
		"source", "manifest",
		"owner_id", ownerID,
		"slug", slug,
		"slack", orderedObjectOf("manifest", manifest),
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthApps, nil, payload)
	if err != nil {
		return AgentAuthApp{}, err
	}
	return decodeAgentApp(value, slackAppDisplayName)
}

func (c *Client) InstallManagedSlackApp(ctx context.Context, appID, approvalReason string) (OAuthAuthorizationSession, error) {
	slack := orderedObjectOf("install", "managed")
	if approvalReason != "" {
		slack.Set("request_approval", true)
		slack.Set("approval_request_reason", approvalReason)
	}
	return c.startAuthorizationSession(ctx, orderedObjectOf("agent_auth_app_id", appID, "slack", slack))
}

func (c *Client) StartSlackManagerSignIn(ctx context.Context) (OAuthAuthorizationSession, error) {
	return c.startAuthorizationSession(ctx, orderedObjectOf("managed", "slack-manager"))
}

// decodeAgentApp reads the `app` Agent Auth answers with.
func decodeAgentApp(value any, displayName string) (AgentAuthApp, error) {
	fields, _ := value.(map[string]any)
	inner, ok := fields["app"]
	if !ok {
		return AgentAuthApp{}, fmt.Errorf("Agent Auth did not return the %s", displayName)
	}
	var app AgentAuthApp
	if err := decodeInto(inner, &app); err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to decode the %s: %w", displayName, err)
	}
	return app, nil
}

// redactSecrets withholds an error response that echoed any of secrets.
func redactSecrets(err error, secrets []string) error {
	for _, secret := range secrets {
		err = redactSecret(err, secret)
	}
	return err
}
