package mda

// Port of crates/mda/src/langsmith/linear_app.rs: Linear apps as Agent Auth
// apps.
//
// Linear has no API to create an app, so a workspace admin creates it and
// deploy brings it in by its client ID and secret: at once for the webhook
// transport, or by completing an app stored pending for the Channel Service.
// Agent Auth builds the Linear OAuth provider for it, keeps its webhook
// signing secret, and deletes all of it with the app.

import (
	"context"
	"fmt"
	"net/http"
)

// linearAppGrantType is how Agent Auth gets the app's token. With Linear's
// client-credentials grant, no admin approves an install, and Agent Auth gets
// a new token before the old one expires.
const linearAppGrantType = "client_credentials"

// linearAppDisplayName is how messages name the app.
const linearAppDisplayName = "Linear app"

// ExistingLinearApp is a Linear app the workspace has, as its settings page
// shows it.
type ExistingLinearApp struct {
	ClientID      string
	ClientSecret  string
	WebhookSecret string
	// Scopes is what the install asks for.
	Scopes []string
	// AllowedScopes is what the agent's tokens may be narrowed to.
	AllowedScopes []string
}

// Format prints the app without its secrets, whatever the verb.
func (a ExistingLinearApp) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "ExistingLinearApp { client_id: %q, .. }", a.ClientID)
}

// existing is Agent Auth's `existing` body for the app.
func (a ExistingLinearApp) existing() *OrderedObject {
	return orderedObjectOf(
		"client_id", a.ClientID,
		"client_secret", a.ClientSecret,
		"webhook_secret", a.WebhookSecret,
		"scopes", nonNil(a.Scopes),
		"allowed_scopes", nonNil(a.AllowedScopes),
		"grant_type", linearAppGrantType,
	)
}

func (a ExistingLinearApp) secrets() []string {
	return []string{a.ClientSecret, a.WebhookSecret}
}

// BringLinearApp stores an existing Linear app as the agent's. Neither secret
// ever shows up in errors.
func (c *Client) BringLinearApp(ctx context.Context, ownerID, slug string, app ExistingLinearApp) (AgentAuthApp, error) {
	return c.CreateAgentApp(ctx, NewAgentApp{
		Provider:    linearAppProvider,
		DisplayName: linearAppDisplayName,
		OwnerID:     ownerID,
		Slug:        slug,
		Existing:    app.existing(),
		Secrets:     app.secrets(),
	})
}

// CompleteLinearApp stores a pending app's Linear app. Neither secret ever
// shows up in errors.
func (c *Client) CompleteLinearApp(ctx context.Context, appID string, app ExistingLinearApp) (AgentAuthApp, error) {
	return c.CompleteAgentApp(ctx, appID, linearAppDisplayName, app.existing(), app.secrets())
}

// StartLinearAppSession has Agent Auth get the app's token for the agent
// ownerID that owns it. With client credentials the session completes as it
// starts, and Agent Auth records the Linear organization the token belongs to
// as the app's installation.
func (c *Client) StartLinearAppSession(ctx context.Context, appID, ownerID string) (OAuthAuthorizationSession, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	payload := orderedObjectOf(
		"agent_auth_app_id", appID,
		"owner_type", "agent",
		"owner_id", ownerID,
	)
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthOAuthAuthorizationSessions, nil, payload)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var session OAuthAuthorizationSession
	if err := decodeInto(value, &session); err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the Linear app's token session: %w", err)
	}
	return session, nil
}
