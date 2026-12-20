package mda

// Port of crates/mda/src/deploy/github_webhook_channel/mod.rs (LiveSetup):
// the webhook transport's GitHub App setup as deploy runs it, against the
// terminal and Agent Auth. The flow it serves is in github_webhook_channel.go.
//
// The Agent Auth reads at the end of the file are the parts of
// crates/mda/src/langsmith/agent_auth.rs that only this transport uses.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// githubWebhookLiveSetup is setup as deploy runs it. It lives for one setUp
// call, so it carries that call's context.
type githubWebhookLiveSetup struct {
	ctx  context.Context
	term *Terminal
	// agentAuth is the client for Agent Auth calls; see agentAuth.
	agentAuth      *Client
	deploymentID   string
	agentServerURL string
	webhook        string
	projectRoot    string
	isTerminal     bool
	// appID is the App's ID in Agent Auth once known, so reports need no
	// lookup.
	appID string
	// repositories: the channel is limited to some, so reports list each
	// installation's to check them.
	repositories bool
	// webhookSecretOverride is MDA_GITHUB_WEBHOOK_SECRET from the shell or
	// `.env`, for a brought App; "" when unset.
	webhookSecretOverride string
	// ownerOverride is MDA_GITHUB_APP_OWNER from the shell or `.env`.
	ownerOverride *githubAppOwner
	// existingOverride is MDA_GITHUB_APP_ID and
	// MDA_GITHUB_APP_PRIVATE_KEY_FILE, with the webhook secret, from the shell
	// or `.env`.
	existingOverride *githubExistingAppEnv
	// installationOverride is MDA_GITHUB_APP_INSTALLATION_ID from the shell or
	// `.env`; "" when unset.
	installationOverride string
	// webhookElsewhere is MDA_GITHUB_WEBHOOK_ELSEWHERE from the shell or
	// `.env`.
	webhookElsewhere *string
}

// track is the App Agent Auth just stored, as setup tracks it. Its connection
// and provider are looked up once setup needs them.
func (s *githubWebhookLiveSetup) track(app AgentAuthApp, webhookSecretStored bool) githubWebhookAppConnection {
	s.appID = app.ID
	return githubWebhookAppConnection{
		app:                 app,
		state:               app.state(),
		scopes:              []string{},
		webhookSecretStored: webhookSecretStored,
		keptWebhooks:        map[string]bool{},
	}
}

// releaseApp moves an App another deployment holds to this one. GitHub sends
// an App's events to one webhook, so the App serves one deployment at a time.
// When another deployment holds it, offer to move it here by deleting only
// that deployment's Agent Auth app for it: its link to the App, with the key,
// token and webhook secret stored for it.
func (s *githubWebhookLiveSetup) releaseApp(appID string) error {
	holder, app, err := githubWebhookAppHolder(s.ctx, s.agentAuth, appID)
	if err != nil {
		return fmt.Errorf("failed to look up which Agent Server holds the GitHub App: %w", err)
	}
	if app == nil || holder == s.deploymentID {
		return fmt.Errorf("GitHub App %s is already connected to another Agent Auth app in this workspace. Use another App, or remove that app's connection first.", appID)
	}
	if !s.isTerminal {
		return errors.New(githubWebhookAppHeldElsewhere(appID, holder))
	}
	// Agent Auth uninstalls the App when it lets go of it, so the
	// installation is made again once the App is here.
	moved, err := s.term.confirmWithDefault(fmt.Sprintf(
		"GitHub App %s is connected to Agent Server %s. Move it to this Agent Server? That Agent Server's GitHub channel stops receiving events, and the App is uninstalled on GitHub, so you install it again next.",
		appID, holder,
	), true)
	if err != nil {
		return fmt.Errorf("failed to confirm moving the GitHub App: %w", err)
	}
	if !moved {
		return fmt.Errorf("GitHub App %s stays connected to Agent Server %s. Use another App for this Agent Server.", appID, holder)
	}
	if _, err := s.agentAuth.DeleteAgentApp(s.ctx, app.ID, false); err != nil {
		return fmt.Errorf("failed to release GitHub App %s from Agent Server %s: %w", appID, holder, err)
	}
	logInfo(s.term.Stderr, fmt.Sprintf("Released GitHub App %s from Agent Server %s.", appID, holder))
	return nil
}

// askExistingApp asks for an existing App's ID, private key and webhook
// secret.
func (s *githubWebhookLiveSetup) askExistingApp() (string, githubPrivateKeyPem, string, error) {
	appID, key, err := askGitHubAppIDAndKey(s.term)
	if err != nil {
		return "", githubPrivateKeyPem{}, "", err
	}
	webhookSecret, ok, err := s.webhookSecret()
	if err != nil {
		return "", githubPrivateKeyPem{}, "", err
	}
	if !ok {
		return "", githubPrivateKeyPem{}, "", errors.New("The GitHub App's webhook secret is required.")
	}
	return appID, key, webhookSecret, nil
}

func (s *githubWebhookLiveSetup) interactive() bool { return s.isTerminal }

func (s *githubWebhookLiveSetup) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(s.term, "GitHub App setup", "GitHub", err)
}

func (s *githubWebhookLiveSetup) success(message string) error {
	return showSuccess(s.term, message)
}

func (s *githubWebhookLiveSetup) info(message string) error { return showInfo(s.term, message) }

func (s *githubWebhookLiveSetup) warning(message string) error {
	return showWarning(s.term, message)
}

func (s *githubWebhookLiveSetup) appConnection() (*githubWebhookAppConnection, error) {
	connection, err := githubWebhookLookupAppConnection(s.ctx, s.agentAuth, s.deploymentID)
	if err != nil {
		return nil, err
	}
	s.appID = ""
	if connection != nil {
		s.appID = connection.app.ID
	}
	return connection, nil
}

func (s *githubWebhookLiveSetup) chooseAppSource() (githubAppSource, error) {
	choice, err := s.term.selectOne("This agent's GitHub channel needs a GitHub App", []selectOption{
		{label: "Create a new GitHub App", hint: "recommended"},
		{label: "Use an existing GitHub App", hint: "enter its App ID and private key file"},
	})
	if err != nil {
		return 0, fmt.Errorf("failed to choose a GitHub App: %w", err)
	}
	if choice == 1 {
		return githubAppSourceExisting, nil
	}
	return githubAppSourceNew, nil
}

func (s *githubWebhookLiveSetup) createApp(channel *githubChannel, owner githubAppOwner) (githubWebhookAppConnection, OAuthAuthorizationSession, error) {
	manifest := channel.appManifest(s.agentServerURL, s.webhook)
	created, err := s.agentAuth.CreateGitHubApp(s.ctx, s.deploymentID, githubAppSlugs.connection(s.deploymentID), manifest, owner.organization)
	if err != nil {
		return githubWebhookAppConnection{}, OAuthAuthorizationSession{}, err
	}
	// Agent Auth stores the webhook secret once GitHub creates the App.
	return s.track(created.App, true), created.Session, nil
}

func (s *githubWebhookLiveSetup) storeExistingApp() (githubWebhookAppConnection, error) {
	var existing ExistingGitHubApp
	switch {
	case s.existingOverride != nil:
		logInfo(s.term.Stderr, envAppNotice("GitHub App", "Agent Auth", []string{githubAppIDEnv, githubPrivateKeyFileEnv, githubWebhookSecretEnv}))
		existing = ExistingGitHubApp{
			AppID:         s.existingOverride.appID,
			PrivateKey:    s.existingOverride.privateKey.expose(),
			WebhookSecret: s.existingOverride.webhookSecret,
		}
	case !s.isTerminal:
		return githubWebhookAppConnection{}, errors.New(githubWebhookOwnerRequired)
	default:
		appID, key, webhookSecret, err := s.askExistingApp()
		if err != nil {
			return githubWebhookAppConnection{}, err
		}
		existing = ExistingGitHubApp{AppID: appID, PrivateKey: key.expose(), WebhookSecret: webhookSecret}
	}
	// The token starts with the App's permissions; the scope sync after setup
	// narrows it to the channel's once the installation grants them.
	slug := githubAppSlugs.connection(s.deploymentID)
	app, err := s.agentAuth.BringGitHubApp(s.ctx, s.deploymentID, slug, existing)
	if err != nil && githubWebhookAppTaken(err) {
		if err := s.releaseApp(existing.AppID); err != nil {
			return githubWebhookAppConnection{}, err
		}
		app, err = s.agentAuth.BringGitHubApp(s.ctx, s.deploymentID, slug, existing)
	}
	if err != nil {
		return githubWebhookAppConnection{}, err
	}
	return s.track(app, true), nil
}

func (s *githubWebhookLiveSetup) appSourceFromEnv() (githubAppSource, bool) {
	return githubAppEnv{owner: s.ownerOverride, existing: s.existingOverride}.source()
}

func (s *githubWebhookLiveSetup) webhookSecret() (string, bool, error) {
	if s.webhookSecretOverride != "" {
		logInfo(s.term.Stderr, fmt.Sprintf(
			"Using the GitHub App's webhook secret from %s. Agent Auth keeps it, so you can remove %s afterwards.",
			githubWebhookSecretEnv, githubWebhookSecretEnv,
		))
		return s.webhookSecretOverride, true, nil
	}
	if !s.isTerminal {
		return "", false, nil
	}
	secret, err := askGitHubWebhookSecret(s.term, "The App's webhook secret (under Webhook on its settings page)")
	if err != nil {
		return "", false, err
	}
	return secret, true, nil
}

func (s *githubWebhookLiveSetup) storeAppValue(suffix, value string) error {
	_, err := s.agentAuth.CreateWorkspaceConnection(s.ctx, githubAppSlugs.secret(s.deploymentID, suffix), OwnerAgent, &s.deploymentID, &value)
	return err
}

func (s *githubWebhookLiveSetup) chooseOwner() (githubAppOwner, error) {
	if s.ownerOverride != nil {
		return *s.ownerOverride, nil
	}
	if !s.isTerminal {
		return githubAppOwner{}, errors.New(githubWebhookOwnerRequired)
	}
	return askGitHubAppOwner(s.term, s.projectRoot)
}

func (s *githubWebhookLiveSetup) installationFromEnv() (string, bool) {
	return s.installationOverride, s.installationOverride != ""
}

func (s *githubWebhookLiveSetup) recordedInstallation(connection *githubWebhookAppConnection) *uint64 {
	if connection.app.ConnectionID == "" {
		return nil
	}
	id, found, err := s.agentAuth.AgentGitHubInstallation(s.ctx, connection.app.ConnectionID, s.deploymentID)
	if err != nil || !found {
		return nil
	}
	return &id
}

func (s *githubWebhookLiveSetup) askInstallationID() (string, error) {
	if s.installationOverride != "" {
		return s.installationOverride, nil
	}
	if !s.isTerminal {
		return "", errors.New(githubWebhookExistingAppNeedsTerminal)
	}
	value, err := githubAskLine(s.term, "GitHub App installation ID", "the number at the end of the installation's settings URL", func(value string) error {
		_, err := parseGitHubID(value, githubWebhookInstallationIDHint)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("failed to read the installation ID: %w", err)
	}
	id, err := parseGitHubID(value, githubWebhookInstallationIDHint)
	if err != nil {
		return "", err
	}
	return strconv.FormatUint(id, 10), nil
}

func (s *githubWebhookLiveSetup) chooseInstallation(installations []GitHubInstallation) (string, error) {
	options := make([]selectOption, 0, len(installations))
	for _, installation := range installations {
		kind := "personal account"
		if installation.Account.IsOrganization() {
			kind = "organization"
		}
		options = append(options, selectOption{label: installation.Account.Login, hint: kind})
	}
	choice, err := s.term.selectOne("The GitHub App is installed in several accounts. Which one should this agent use?", options)
	if err != nil {
		return "", fmt.Errorf("failed to choose the GitHub App installation: %w", err)
	}
	return strconv.FormatUint(installations[choice].ID, 10), nil
}

func (s *githubWebhookLiveSetup) startSession(connection *githubWebhookAppConnection, start GitHubAppSessionStart) (OAuthAuthorizationSession, error) {
	return s.agentAuth.StartGitHubAppSession(s.ctx, connection.app, s.deploymentID, start)
}

func (s *githubWebhookLiveSetup) openSetupPage(url string, creating bool) error {
	action := "Install the GitHub App"
	if creating {
		action = "Create and install the GitHub App"
	}
	if !s.isTerminal {
		// Whoever runs deploy, e.g. a coding agent, hands this link to the
		// person who can create the App on GitHub.
		logStepText(s.term.Stderr, fmt.Sprintf(
			"%s for this agent: open this link in a browser signed in to GitHub. Deploy waits up to an hour for it to finish.\n%s", action, url,
		))
		return nil
	}
	logStepText(s.term.Stderr, fmt.Sprintf("%s in your browser. If it does not open, visit:\n%s\nPress Ctrl-C to skip.", action, url))
	s.term.openBrowser(url)
	return nil
}

func (s *githubWebhookLiveSetup) nextSession(sessionID string) (OAuthAuthorizationSession, error) {
	interrupt := InstallInterrupt(s.ctx)
	defer interrupt.Stop()
	return waitForOAuthSession(s.ctx, s.agentAuth, sessionID, interrupt)
}

func (s *githubWebhookLiveSetup) sessionStatus(sessionID string) (string, error) {
	session, err := s.agentAuth.GetOAuthAuthorizationSession(s.ctx, sessionID, 0)
	if err != nil {
		return "", fmt.Errorf("failed to check the GitHub App installation: %w", err)
	}
	return session.Status, nil
}

func (s *githubWebhookLiveSetup) updateTokenScopes(providerID string, scopes []string) error {
	return explainForbiddenGitHubScopes(s.agentAuth.UpdateGitHubAppScopes(s.ctx, providerID, scopes))
}

func (s *githubWebhookLiveSetup) issueToken(connection *githubWebhookAppConnection, installationID uint64) (OAuthAuthorizationSession, error) {
	start := GitHubAppSessionInstallation(strconv.FormatUint(installationID, 10))
	return s.agentAuth.StartGitHubAppSession(s.ctx, connection.app, s.deploymentID, start)
}

func (s *githubWebhookLiveSetup) sync() GitHubSyncOutcome {
	if s.appID == "" {
		return GitHubSyncOutcome{Kind: GitHubMissingCredentials}
	}
	return s.agentAuth.GitHubAppReport(s.ctx, s.appID, s.repositories)
}

func (s *githubWebhookLiveSetup) webhookURL() string { return s.webhook }

func (s *githubWebhookLiveSetup) confirmWebhookReplace(current string) (bool, error) {
	replace, err := s.term.confirmWithDefault(fmt.Sprintf(
		"This GitHub App sends its events to %s. Point its webhook at this Agent Server instead? Whatever receives them now stops getting them.", current,
	), false)
	if err != nil {
		return false, fmt.Errorf("failed to confirm the GitHub App webhook: %w", err)
	}
	return replace, nil
}

func (s *githubWebhookLiveSetup) pointWebhook() error {
	if s.appID == "" {
		return errors.New("the GitHub App is not set up yet")
	}
	return s.agentAuth.PointGitHubAppWebhook(s.ctx, s.appID, s.webhook)
}

func (s *githubWebhookLiveSetup) webhookElsewhereOverride() (string, bool) {
	if s.webhookElsewhere == nil {
		return "", false
	}
	return *s.webhookElsewhere, true
}

func (s *githubWebhookLiveSetup) forgetKeptWebhooks() error {
	prefix := githubAppSlugs.secret(s.deploymentID, githubWebhookElsewhereSuffix)
	connections, err := s.agentAuth.ListConnectionsRaw(s.ctx)
	if err != nil {
		return err
	}
	for _, connection := range connections {
		if !strings.HasPrefix(connection.Slug, prefix) {
			continue
		}
		if _, err := s.agentAuth.DeleteConnection(s.ctx, connection.ConnectionID); err != nil {
			return err
		}
	}
	return nil
}

func (s *githubWebhookLiveSetup) openInstallPage(url string) error {
	logStepText(s.term.Stderr, fmt.Sprintf(
		"Install the GitHub App on your repositories. If your browser does not open, visit:\n%s\nSetup continues here once GitHub reports the installation, so you can close the page GitHub opens after it. Press Ctrl-C to skip.", url,
	))
	s.term.openBrowser(url)
	return nil
}

func (s *githubWebhookLiveSetup) wait(duration time.Duration) waitTick {
	return wait(s.ctx, duration)
}

// ConnectionHasAgentCredential reports whether a connection carries a
// credential owned by agentOwnerID.
//
// The connections list is workspace-wide and takes no owner filter, so
// ownership is read one row at a time. A connection with no credential for the
// owner answers 200 without `credential.credential_id` rather than 404.
func (c *Client) ConnectionHasAgentCredential(ctx context.Context, connectionID, agentOwnerID string) (bool, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return false, err
	}
	params := []Param{
		{Key: "credential_owner_type", Value: string(OwnerAgent)},
		{Key: "credential_owner_id", Value: agentOwnerID},
	}
	connection, found, err := c.RequestOptional(ctx, base, http.MethodGet, pathAgentAuthConnection(connectionID), params, nil)
	if err != nil || !found {
		return false, err
	}
	_, owned := linkedCredentialID(connection)
	return owned, nil
}

// AgentGitHubInstallation is the GitHub App installation Agent Auth recorded
// for the agent's credential on a `github_app` connection, which its tokens
// are minted on. False when the agent has no credential or none was recorded.
// The ID is read whether Agent Auth returns it as a JSON number or as a
// string; anything else counts as not recorded.
func (c *Client) AgentGitHubInstallation(ctx context.Context, connectionID, agentOwnerID string) (uint64, bool, error) {
	credential, found, err := c.agentCredential(ctx, connectionID, agentOwnerID)
	if err != nil || !found {
		return 0, false, err
	}
	var text string
	switch id := credential["installation_id"].(type) {
	case json.Number:
		text = id.String()
	case string:
		text = strings.TrimSpace(id)
	default:
		return 0, false, nil
	}
	id, err := strconv.ParseUint(text, 10, 64)
	return id, err == nil, nil
}

// GitHubAppProviderIDs is the OAuth providers that mint tokens for the GitHub
// App appID, sorted. Agent Auth registers an App's provider with the App ID as
// its `client_id`.
func (c *Client) GitHubAppProviderIDs(ctx context.Context, appID string) ([]string, error) {
	providers, err := c.oauthProviderIndex(ctx)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, provider := range providers {
		if provider.GrantType == "github_app" && provider.ClientID == appID {
			ids = append(ids, provider.ID)
		}
	}
	slices.Sort(ids)
	return ids, nil
}
