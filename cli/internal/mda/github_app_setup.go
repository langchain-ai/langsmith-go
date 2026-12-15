package mda

// Port of crates/mda/src/langsmith/github_app_setup.rs: GitHub Apps as Agent
// Auth apps.
//
// The CLI creates the deployment's app from an App manifest and gets back the
// session that creates and installs it: Agent Auth's page sends the manifest
// to GitHub, stores the created App with its connection, and sends the user on
// to install it; the session completes with the agent's credential on the
// app's connection. The CLI never sees the private key of an App Agent Auth
// creates; an App the user brings sends its key straight to Agent Auth, which
// reads the App from GitHub with it.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// GitHubAppManifest is the part of the GitHub App manifest the caller
// controls.
type GitHubAppManifest struct {
	Name string
	URL  string
	// WebhookURL is left out of the request when empty.
	WebhookURL  string
	Permissions map[string]string
	Events      []string
}

// MarshalJSON writes the manifest as Agent Auth reads it: permissions sorted
// by name, and both collections present even when empty.
func (m GitHubAppManifest) MarshalJSON() ([]byte, error) {
	object := orderedObjectOf("name", m.Name, "url", m.URL)
	if m.WebhookURL != "" {
		object.Set("webhook_url", m.WebhookURL)
	}
	permissions := m.Permissions
	if permissions == nil {
		permissions = map[string]string{}
	}
	object.Set("permissions", permissions)
	object.Set("events", nonNil(m.Events))
	return object.MarshalJSON()
}

// GitHubAppState is where an agent's App stands.
type GitHubAppState int

const (
	// GitHubAppPending: GitHub has not created the App from its manifest yet.
	GitHubAppPending GitHubAppState = iota
	// GitHubAppCreated: Agent Auth had GitHub create the App, so GitHub's
	// install redirect comes back to Agent Auth.
	GitHubAppCreated
	// GitHubAppExternal: the App was brought in by its ID and key; GitHub's
	// redirects go wherever its owner set them.
	GitHubAppExternal
)

// state is where the agent's GitHub App stands.
func (a AgentAuthApp) state() GitHubAppState {
	switch {
	case a.AppID == "":
		return GitHubAppPending
	case a.Source == "existing":
		return GitHubAppExternal
	}
	return GitHubAppCreated
}

// NewGitHubApp is a new app and the session that creates and installs it.
type NewGitHubApp struct {
	App     AgentAuthApp
	Session OAuthAuthorizationSession
}

type githubAppSessionStartKind int

const (
	githubAppSessionCreate githubAppSessionStartKind = iota
	githubAppSessionInstall
	githubAppSessionInstallation
)

// GitHubAppSessionStart is how a session on an agent's App should start; build
// one with GitHubAppSessionCreate, GitHubAppSessionInstall or
// GitHubAppSessionInstallation.
type GitHubAppSessionStart struct {
	kind githubAppSessionStartKind
	// organization is where a pending App is created; empty for the personal
	// account.
	organization string
	// installationID is the installation to record.
	installationID string
}

// GitHubAppSessionCreate creates the pending App, under organization or, when
// that is empty, the personal account.
func GitHubAppSessionCreate(organization string) GitHubAppSessionStart {
	return GitHubAppSessionStart{kind: githubAppSessionCreate, organization: organization}
}

// GitHubAppSessionInstall installs the App Agent Auth created.
var GitHubAppSessionInstall = GitHubAppSessionStart{kind: githubAppSessionInstall}

// GitHubAppSessionInstallation records an installation that already exists.
func GitHubAppSessionInstallation(installationID string) GitHubAppSessionStart {
	return GitHubAppSessionStart{kind: githubAppSessionInstallation, installationID: installationID}
}

// ExistingGitHubApp is an App the user brings in by its ID and key. Agent Auth
// mints its tokens with the App's own permissions until deploy narrows them to
// the channel's.
type ExistingGitHubApp struct {
	AppID         string
	PrivateKey    string
	WebhookSecret string
}

// Format prints nothing of the key or the secret, whatever the verb.
func (a ExistingGitHubApp) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "ExistingGitHubApp { app_id: %q, .. }", a.AppID)
}

// AgentApps lists the apps the agent owns.
func (c *Client) AgentApps(ctx context.Context, ownerID string) ([]AgentAuthApp, error) {
	apps, supported, err := c.AgentAppsIfSupported(ctx, ownerID)
	if err != nil {
		return nil, err
	}
	if !supported {
		return nil, errors.New("this LangSmith does not support GitHub Apps through Agent Auth yet")
	}
	return apps, nil
}

// CreateGitHubApp creates the agent's App from manifest, with the session
// that creates and installs it. organization is where GitHub creates it; empty
// for the personal account.
func (c *Client) CreateGitHubApp(ctx context.Context, ownerID, slug string, manifest GitHubAppManifest, organization string) (NewGitHubApp, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return NewGitHubApp{}, err
	}
	payload := orderedObjectOf(
		"provider", githubAppProvider,
		"source", "manifest",
		"owner_id", ownerID,
		"slug", slug,
		"manifest", manifest,
	)
	if organization != "" {
		payload.Set("organization", organization)
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthApps, nil, payload)
	if err != nil {
		return NewGitHubApp{}, err
	}
	var created struct {
		App     *AgentAuthApp              `json:"app"`
		Session *OAuthAuthorizationSession `json:"session"`
	}
	if err := decodeInto(value, &created); err != nil {
		return NewGitHubApp{}, fmt.Errorf("failed to decode the GitHub App: %w", err)
	}
	switch {
	case created.App == nil:
		return NewGitHubApp{}, fmt.Errorf("failed to decode the GitHub App: %w", errMissingField("app"))
	case created.Session == nil:
		return NewGitHubApp{}, fmt.Errorf("failed to decode the GitHub App: %w", errMissingField("session"))
	}
	if strings.TrimSpace(created.Session.VerificationURL) == "" {
		return NewGitHubApp{}, errors.New("Agent Auth returned the GitHub App without a setup link")
	}
	return NewGitHubApp{App: *created.App, Session: *created.Session}, nil
}

// BringGitHubApp stores an existing App as the agent's. Agent Auth reads the
// App from GitHub with its key, which never shows up in errors.
func (c *Client) BringGitHubApp(ctx context.Context, ownerID, slug string, app ExistingGitHubApp) (AgentAuthApp, error) {
	return c.CreateAgentApp(ctx, NewAgentApp{
		Provider:    githubAppProvider,
		DisplayName: "GitHub App",
		OwnerID:     ownerID,
		Slug:        slug,
		Existing: orderedObjectOf(
			"app_id", app.AppID,
			"private_key", app.PrivateKey,
			"webhook_secret", app.WebhookSecret,
		),
		Secrets: []string{app.PrivateKey, app.WebhookSecret},
	})
}

// GitHubAppScopes is the `permission:level` scopes the provider providerID
// mints tokens with, sorted.
func (c *Client) GitHubAppScopes(ctx context.Context, providerID string) ([]string, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	provider, err := c.Request(ctx, base, http.MethodGet, pathAgentAuthOAuthProvider(providerID), nil, nil)
	if err != nil {
		return nil, err
	}
	scopes := []string{}
	fields, _ := provider.(map[string]any)
	allowed, _ := fields["allowed_scopes"].([]any)
	for _, scope := range allowed {
		if text, ok := scope.(string); ok {
			scopes = append(scopes, text)
		}
	}
	slices.Sort(scopes)
	return scopes, nil
}

// UpdateGitHubAppScopes mints the provider's tokens with scopes from now on.
// Agent Auth invalidates existing credentials, so callers renew them right
// after.
func (c *Client) UpdateGitHubAppScopes(ctx context.Context, providerID string, scopes []string) error {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return err
	}
	payload := orderedObjectOf("allowed_scopes", nonNil(scopes), "default_scopes", nonNil(scopes))
	_, err = c.Request(ctx, base, http.MethodPatch, pathAgentAuthOAuthProvider(providerID), nil, payload)
	return err
}

// RecordGitHubInstallation records the App's installation installationID in
// Agent Auth, with a token limited to scopes. The installation keeps its own
// token, minted with the App's provider, so the session needs no connection.
// Recording it again replaces the token, and Agent Auth renews it with scopes.
func (c *Client) RecordGitHubInstallation(ctx context.Context, appID string, installationID uint64, scopes []string) (OAuthAuthorizationSession, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	payload := orderedObjectOf(
		"agent_auth_app_id", appID,
		"installation_id", strconv.FormatUint(installationID, 10),
		"scopes", nonNil(scopes),
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthOAuthAuthorizationSessions, nil, payload)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var session OAuthAuthorizationSession
	if err := decodeInto(value, &session); err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the GitHub installation session: %w", err)
	}
	return session, nil
}

// StartGitHubAppSession starts a session that gives the agent ownerID a
// credential on its App: creating a pending App first, or installing a created
// one.
func (c *Client) StartGitHubAppSession(ctx context.Context, app AgentAuthApp, ownerID string, start GitHubAppSessionStart) (OAuthAuthorizationSession, error) {
	fields := NewOrderedObject()
	switch start.kind {
	case githubAppSessionCreate:
		base, err := c.PublicPlatformBase()
		if err != nil {
			return OAuthAuthorizationSession{}, err
		}
		payload := orderedObjectOf(
			"agent_auth_app_id", app.ID,
			"owner_type", "agent",
			"owner_id", ownerID,
		)
		if start.organization != "" {
			payload.Set("organization", start.organization)
		}
		value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthOAuthAuthorizationSessions, nil, payload)
		if err != nil {
			return OAuthAuthorizationSession{}, err
		}
		var session OAuthAuthorizationSession
		if err := decodeInto(value, &session); err != nil {
			return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the GitHub App setup session: %w", err)
		}
		return session, nil
	case githubAppSessionInstallation:
		fields.Set("installation_id", start.installationID)
	case githubAppSessionInstall:
	}
	if app.ConnectionID == "" {
		return OAuthAuthorizationSession{}, errors.New("the GitHub App has no connection yet")
	}
	return c.StartAgentOAuthAuthorizationSession(ctx, app.ConnectionID, ownerID, fields)
}

// StartAgentOAuthAuthorizationSession is CreateAgentOAuthAuthorizationSession
// with fields a grant adds, such as a GitHub App's `installation_id`.
func (c *Client) StartAgentOAuthAuthorizationSession(ctx context.Context, connectionID, ownerID string, fields *OrderedObject) (OAuthAuthorizationSession, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	payload := NewOrderedObject()
	if fields != nil {
		for _, key := range fields.Keys() {
			value, _ := fields.Get(key)
			payload.Set(key, value)
		}
	}
	payload.Set("connection_id", connectionID)
	payload.Set("owner_type", "agent")
	payload.Set("owner_id", ownerID)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthOAuthAuthorizationSessions, nil, payload)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var session OAuthAuthorizationSession
	if err := decodeInto(value, &session); err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the OAuth authorization session: %w", err)
	}
	if strings.TrimSpace(session.ID) == "" {
		return OAuthAuthorizationSession{}, errors.New("OAuth authorization session response missing id")
	}
	if session.Status != "completed" && strings.TrimSpace(session.VerificationURL) == "" {
		return OAuthAuthorizationSession{}, errors.New("OAuth authorization session response missing verification_url")
	}
	return session, nil
}
