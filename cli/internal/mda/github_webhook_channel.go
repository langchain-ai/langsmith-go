package mda

// Port of crates/mda/src/deploy/github_webhook_channel/mod.rs: GitHub channel
// setup during `mda deploy`, for the webhook transport.
//
// A GitHub channel needs a GitHub App, stored in Agent Auth as an app the
// deployment owns, with a `github_app` OAuth connection that mints its
// tokens. Agent Auth owns the App flow: it serves the page that sends the
// manifest to GitHub, exchanges GitHub's code for the App's credentials, and
// records the installation. The CLI never sees the private key of an App it
// creates.
//
// Setup runs once the deployment is live, because the App's webhook points at
// the Agent Server URL:
//
//  1. If the deployment has no installed App, start a hosted setup and wait
//     for the user to create and install the App in the browser, or store an
//     existing App's ID and key and record its installation.
//  2. Ask Agent Auth for the App's report, point its webhook at the
//     deployment, and report what is ready and what someone still has to fix
//     on GitHub.
//  3. When the channel needs other permissions than the agent's token has,
//     and the installation already grants them, renew the token with them.
//
// `mda delete` removes the App and its secrets (see channel_teardown.go). The
// setup as deploy runs it, githubWebhookLiveSetup, is in
// github_webhook_channel_setup.go.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	githubWebhookInstallPollInterval = 3 * time.Second
	githubWebhookInstallWaitLimit    = 30 * time.Minute
	// GitHub can briefly fail right after an App is created or installed.
	githubWebhookSyncAttempts   = 6
	githubWebhookSyncRetryDelay = 5 * time.Second

	// githubWebhookInstallationIDEnv is CLI-only: the installation a brought
	// App uses when GitHub reports none or several.
	githubWebhookInstallationIDEnv = "MDA_GITHUB_APP_INSTALLATION_ID"

	// githubWebhookElsewhereEnv keeps a brought App's webhook at this URL
	// without a terminal to ask. Deploy stores one marker per kept URL,
	// `…/webhook-elsewhere/<digest>` (githubWebhookElsewhereSuffix), next to
	// the App's connection, and only checks that it exists: it never reads a
	// stored value back.
	githubWebhookElsewhereEnv = "MDA_GITHUB_WEBHOOK_ELSEWHERE"
	// githubWebhookDigestLength is the hex characters of a kept URL's SHA-256
	// in its marker's slug.
	githubWebhookDigestLength = 16

	githubWebhookNoHandlers = "The GitHub channel handles no events yet, so no GitHub App is set up. Add handlers with `channels.github({ onEvent: { ... } })` and deploy again."

	githubWebhookSkippedSetup = "Continuing without the GitHub channel. The Agent Server is live, but it receives no GitHub events until you run `mda deploy` again and finish setting up the GitHub App."

	githubWebhookOwnerRequired = "This agent's GitHub channel needs a GitHub App, and without a terminal deploy cannot ask for it. Set MDA_GITHUB_APP_OWNER in the shell or .env to the GitHub organization that should own a new App, or to @me for the personal account of whoever creates it. To use an existing App, set MDA_GITHUB_APP_ID, MDA_GITHUB_APP_PRIVATE_KEY_FILE and MDA_GITHUB_WEBHOOK_SECRET instead. Then run `mda deploy` again."

	// githubWebhookNoConnection: the webhook transport reads the App's token
	// from its connection, which Agent Auth no longer creates for GitHub
	// Apps: the Channel Service setup stored this App, or Agent Auth stored it
	// after that change.
	githubWebhookNoConnection = "This Agent Server's GitHub App has no connection in Agent Auth, and the webhook transport needs one to read the App's token. Agent Auth stores new GitHub Apps without one, and the Channel Service setup does too. Set the GitHub channel's transport to `channel_service` and run `mda deploy` again."

	githubWebhookInstallationIDHint = "Enter the numeric installation ID from the end of the installation's settings URL."

	githubWebhookExistingAppNeedsTerminal = "This agent's GitHub App was brought in by its ID and key and is not installed in exactly one account yet. Install it on GitHub, or set MDA_GITHUB_APP_INSTALLATION_ID in the shell or .env to the installation this agent uses, then run `mda deploy` again. Or run `mda deploy` in a terminal once to choose or install it."

	githubWebhookMissingWebhookSecret = "Agent Auth has no webhook secret for this GitHub App, so the channel rejects its events unless the Agent Server sets GH_WEBHOOK_SECRET. Set MDA_GITHUB_WEBHOOK_SECRET in the shell or .env, or run `mda deploy` in a terminal, to add it."

	// githubWebhookPermissionsRejected is how Agent Auth reports that GitHub
	// refused the permissions a token asks for.
	githubWebhookPermissionsRejected = "GitHub rejected the requested permissions"

	// githubWebhookProviderRequestFailed is Agent Auth's answer when it cannot
	// issue a token because of GitHub, which also covers GitHub's own outages
	// and network errors.
	githubWebhookProviderRequestFailed = "OAuth provider request failed"
)

// githubWebhookInstallationIDFromEnv is githubWebhookInstallationIDEnv,
// checked; "" when unset.
func githubWebhookInstallationIDFromEnv(env Env) (string, error) {
	value, ok := overrideValue(githubWebhookInstallationIDEnv, env)
	if !ok {
		return "", nil
	}
	id, err := parseGitHubID(value, githubWebhookInstallationIDHint)
	if err != nil {
		return "", fmt.Errorf("%s is not valid: %w", githubWebhookInstallationIDEnv, err)
	}
	return strconv.FormatUint(id, 10), nil
}

// githubWebhookAppEnv is what the CLI-only env vars say about the App, plus
// the installation the agent's token is minted on.
type githubWebhookAppEnv struct {
	owner    *githubAppOwner
	existing *githubExistingAppEnv
	// installationID is "" when the env names none.
	installationID string
}

func githubWebhookReadAppEnv(env Env) (githubWebhookAppEnv, error) {
	app, err := readGitHubAppEnv(env)
	if err != nil {
		return githubWebhookAppEnv{}, err
	}
	installationID, err := githubWebhookInstallationIDFromEnv(env)
	if err != nil {
		return githubWebhookAppEnv{}, err
	}
	return githubWebhookAppEnv{owner: app.owner, existing: app.existing, installationID: installationID}, nil
}

// githubWebhookAppConnection is the deployment's App in Agent Auth, with its
// `github_app` connection.
type githubWebhookAppConnection struct {
	app AgentAuthApp
	// providerID is the connection's OAuth provider; empty while the App is
	// pending.
	providerID string
	state      GitHubAppState
	// scopes are the `permission:level` scopes the agent's token is minted
	// with, sorted.
	scopes []string
	// installed is whether the agent already holds a credential on it, i.e.
	// the App is installed and set up.
	installed bool
	// webhookSecretStored and botIDStored are whether the App's webhook
	// secret and bot ID are stored next to it.
	webhookSecretStored bool
	botIDStored         bool
	// keptWebhooks are the digests of the webhook URLs the App keeps on
	// purpose; see githubWebhookElsewhereSuffix.
	keptWebhooks map[string]bool
}

// githubWebhookSetupEnv is everything setup does that touches the terminal,
// the network or Agent Auth, so the flow itself is testable.
type githubWebhookSetupEnv interface {
	setupUI
	// appConnection is the deployment's GitHub App, or nil when it has none.
	appConnection() (*githubWebhookAppConnection, error)
	chooseAppSource() (githubAppSource, error)
	// createApp creates a pending App built from the channel under owner,
	// with the session that creates and installs it.
	createApp(channel *githubChannel, owner githubAppOwner) (githubWebhookAppConnection, OAuthAuthorizationSession, error)
	// storeExistingApp prompts for an existing App and its webhook secret and
	// stores it.
	storeExistingApp() (githubWebhookAppConnection, error)
	// chooseOwner asks where a new App should be created.
	chooseOwner() (githubAppOwner, error)
	// askInstallationID asks for the installation of an App the user brought.
	askInstallationID() (string, error)
	// installationFromEnv is the installation MDA_GITHUB_APP_INSTALLATION_ID
	// picks, so nobody is asked, with or without a terminal.
	installationFromEnv() (string, bool)
	// chooseInstallation picks one of several installations of an App the
	// user brought.
	chooseInstallation(installations []GitHubInstallation) (string, error)
	// recordedInstallation is the installation Agent Auth recorded for the
	// agent's token, if it can tell. It only names it in the output, so a
	// failed lookup is nil.
	recordedInstallation(connection *githubWebhookAppConnection) *uint64
	// appSourceFromEnv is whether the CLI-only env vars choose a new App (its
	// owner) or an existing one, so nobody is asked.
	appSourceFromEnv() (githubAppSource, bool)
	// webhookSecret is the webhook secret of an App the user brought:
	// MDA_GITHUB_WEBHOOK_SECRET when set, else asked for. False when neither
	// is possible.
	webhookSecret() (string, bool, error)
	// storeAppValue stores a value the runtime reads as the secret connection
	// next to the App's, e.g. webhookSecretSuffix.
	storeAppValue(suffix, value string) error
	startSession(connection *githubWebhookAppConnection, start GitHubAppSessionStart) (OAuthAuthorizationSession, error)
	// openSetupPage shows and opens the page that creates or installs the App.
	openSetupPage(url string, creating bool) error
	// nextSession waits for the session to change and returns it.
	nextSession(sessionID string) (OAuthAuthorizationSession, error)
	// sessionStatus is the session's status now, without waiting for it to
	// change.
	sessionStatus(sessionID string) (string, error)
	// updateTokenScopes mints the agent's token with scopes. Agent Auth drops
	// the current token, so a session has to renew it.
	updateTokenScopes(providerID string, scopes []string) error
	// issueToken issues the agent's token on installationID with the
	// provider's scopes, the same exchange Agent Auth's refresh runs, to
	// learn whether it still can.
	issueToken(connection *githubWebhookAppConnection, installationID uint64) (OAuthAuthorizationSession, error)
	// sync is the App as GitHub reports it now.
	sync() GitHubSyncOutcome
	// webhookURL is where this deployment receives the App's events.
	webhookURL() string
	// confirmWebhookReplace asks whether to point an App's webhook, which
	// goes to current, at this deployment.
	confirmWebhookReplace(current string) (bool, error)
	// pointWebhook points the App's webhook at this deployment.
	pointWebhook() error
	// webhookElsewhereOverride is MDA_GITHUB_WEBHOOK_ELSEWHERE: a webhook URL
	// the App keeps without a terminal to ask.
	webhookElsewhereOverride() (string, bool)
	// forgetKeptWebhooks deletes the markers of webhook URLs the App kept.
	forgetKeptWebhooks() error
	// openInstallPage shows and opens the install page while setup waits for
	// the install.
	openInstallPage(url string) error
	wait(duration time.Duration) waitTick
}

// githubWebhookChannel is the deprecated webhook transport's channel: the
// App's webhook calls the deployment.
type githubWebhookChannel struct {
	channel *githubChannel
}

// newGitHubWebhookChannel is the GitHub channel set up the webhook
// transport's way.
func newGitHubWebhookChannel(channel *githubChannel) *githubWebhookChannel {
	return &githubWebhookChannel{channel: channel}
}

func (c *githubWebhookChannel) kind() ChannelKind { return ChannelGitHub }

func (c *githubWebhookChannel) status(ctx context.Context, client *Client, deploymentID string, env Env) (channelStatus, error) {
	return githubWebhookStatus(ctx, client, c.channel, deploymentID, env)
}

func (c *githubWebhookChannel) preflight(ctx context.Context, target *preflightTarget) error {
	return githubWebhookPreflight(ctx, target.client, c.channel, target.deploymentID, target.agentServerURL, target.env, target.interactive)
}

func (c *githubWebhookChannel) setUp(ctx context.Context, target *setupTarget) error {
	return githubWebhookSetup(ctx, target.client, c.channel, target.agentServerURL, target.deploymentID, target.projectRoot, target.env, target.term)
}

// githubWebhookSetup runs GitHub App setup against a live deployment.
func githubWebhookSetup(ctx context.Context, client *Client, channel *githubChannel, agentServerURL, deploymentID, projectRoot string, env Env, term *Terminal) error {
	webhook, err := webhookURL(agentServerURL, channel.eventsPath)
	if err != nil {
		return err
	}
	agentAuthClient, err := agentAuth(client, env)
	if err != nil {
		return err
	}
	if url, ok := overrideValue(agentAuthURLEnv, env); ok {
		logInfo(term.Stderr, fmt.Sprintf("Using Agent Auth at %s", url))
	}
	appEnv, err := githubWebhookReadAppEnv(env)
	if err != nil {
		return err
	}
	live := &githubWebhookLiveSetup{
		ctx:                  ctx,
		term:                 term,
		agentAuth:            agentAuthClient,
		deploymentID:         deploymentID,
		agentServerURL:       agentServerURL,
		webhook:              webhook,
		projectRoot:          projectRoot,
		isTerminal:           isInteractive(term),
		ownerOverride:        appEnv.owner,
		existingOverride:     appEnv.existing,
		installationOverride: appEnv.installationID,
		repositories:         len(channel.repositories) > 0,
	}
	live.webhookSecretOverride, _ = githubWebhookSecretFromEnv(env)
	if kept, ok := overrideValue(githubWebhookElsewhereEnv, env); ok {
		live.webhookElsewhere = &kept
	}
	return runGitHubWebhookSetup(live, channel)
}

// githubWebhookPreflight checks, before anything is deployed, that GitHub App
// setup will be able to finish. Malformed or incomplete CLI-only env vars
// always fail here. Without a terminal, setup that would need an answer nobody
// can give fails here too, before anything is uploaded. deploymentID is the
// existing deployment, empty when there is none, and runtimeURL its Agent
// Server URL, empty until it has one. interactive says whether setup can ask
// in a terminal.
func githubWebhookPreflight(ctx context.Context, client *Client, channel *githubChannel, deploymentID, runtimeURL string, env Env, interactive bool) error {
	appEnv, err := githubWebhookReadAppEnv(env)
	if err != nil {
		return err
	}
	if len(channel.handled) == 0 {
		return nil
	}
	if deploymentID != "" {
		agentAuthClient, err := agentAuth(client, env)
		if err != nil {
			return err
		}
		app, err := deploymentApp(ctx, agentAuthClient, deploymentID, githubAppProvider)
		if err != nil {
			return fmt.Errorf("failed to check the GitHub App before deploying: %w", err)
		}
		if app != nil && githubWebhookLacksConnection(*app) {
			return userInput("%s", githubWebhookNoConnection)
		}
	}
	if interactive {
		return nil
	}
	if deploymentID == "" {
		if problem := githubWebhookUnattendedSetupProblem(nil, appEnv); problem != "" {
			return errors.New(problem)
		}
		return nil
	}
	agentAuthClient, err := agentAuth(client, env)
	if err != nil {
		return err
	}
	connection, err := githubWebhookLookupAppConnection(ctx, agentAuthClient, deploymentID)
	if err != nil {
		return fmt.Errorf("failed to check the GitHub App before deploying: %w", err)
	}
	if problem := githubWebhookUnattendedSetupProblem(connection, appEnv); problem != "" {
		return errors.New(problem)
	}
	// A brought App whose webhook points elsewhere would fail setup; say so
	// before anything is uploaded.
	if connection == nil || !connection.installed || runtimeURL == "" {
		return nil
	}
	expected, err := webhookURL(runtimeURL, channel.eventsPath)
	if err != nil {
		return nil
	}
	if !githubWebhookNeedsConsent(connection, expected) {
		return nil
	}
	// A failed check is left to setup, which reports it.
	report := agentAuthClient.GitHubAppReport(ctx, connection.app.ID, false)
	if report.Kind != GitHubSynced || report.Status.App.WebhookURL == nil {
		return nil
	}
	current := *report.Status.App.WebhookURL
	kept, hasKept := overrideValue(githubWebhookElsewhereEnv, env)
	if current != "" && current != expected && !githubWebhookKeeps(connection, current, kept, hasKept) {
		return errors.New(githubWebhookElsewhere(report.Status.App.Slug, current, expected))
	}
	return nil
}

// githubWebhookStatus is where the channel's setup stands for the deployment,
// read without changing anything.
func githubWebhookStatus(ctx context.Context, client *Client, channel *githubChannel, deploymentID string, env Env) (channelStatus, error) {
	if len(channel.handled) == 0 {
		return channelNoApp, nil
	}
	agentAuthClient, err := agentAuth(client, env)
	if err != nil {
		return channelStatus{}, err
	}
	connection, err := githubWebhookLookupAppConnection(ctx, agentAuthClient, deploymentID)
	if err != nil {
		return channelStatus{}, err
	}
	status := githubWebhookAppStatus(connection)
	if connection == nil || status != channelReady {
		return status, nil
	}
	// Agent Auth knows the App was installed; only GitHub knows whether an
	// installation still delivers events, e.g. after an admin suspended it.
	return githubWebhookInstallationStatus(agentAuthClient.GitHubAppReport(ctx, connection.app.ID, false))
}

// githubWebhookInstallationStatus is whether GitHub still delivers the App's
// events: an installation that is not suspended. A report GitHub could not
// give is an error, not ready.
func githubWebhookInstallationStatus(report GitHubSyncOutcome) (channelStatus, error) {
	switch report.Kind {
	case GitHubSynced:
	case GitHubUnavailable:
		return channelStatus{}, fmt.Errorf("could not ask GitHub about the App: %s", report.Reason)
	case GitHubMissingCredentials, GitHubNotCreated:
		return channelNeedsSetup("Agent Auth has no GitHub App for this Agent Server."), nil
	case GitHubInvalidCredentials:
		return channelNeedsSetup("GitHub rejected the GitHub App's stored credentials."), nil
	}
	status := report.Status
	if len(githubWebhookActiveInstallations(status)) > 0 {
		return channelReady, nil
	}
	suspended := make([]string, 0, len(status.Installations))
	for _, installation := range status.Installations {
		suspended = append(suspended, installation.Account.Login)
	}
	if len(suspended) == 0 {
		return channelNeedsSetup(fmt.Sprintf("GitHub App %s is not installed.", status.App.Slug)), nil
	}
	return channelNeedsSetup(fmt.Sprintf(
		"The installation of GitHub App %s on %s is suspended, so it receives no events. An owner unsuspends it in the installation's settings on GitHub.",
		status.App.Slug, joinNames(suspended),
	)), nil
}

func githubWebhookAppStatus(connection *githubWebhookAppConnection) channelStatus {
	if connection == nil {
		return channelNeedsSetup("No GitHub App is set up for this Agent Server yet.")
	}
	if !connection.installed {
		if connection.state == GitHubAppPending {
			return channelNeedsSetup("The GitHub App was not created on GitHub yet.")
		}
		return channelNeedsSetup("The GitHub App is not installed yet.")
	}
	if connection.state == GitHubAppExternal && !connection.webhookSecretStored {
		return channelNeedsSetup("The GitHub App is installed, but Agent Auth has no webhook secret for it.")
	}
	if !connection.botIDStored {
		return channelNeedsSetup("The GitHub App is installed, but its bot ID is not stored yet.")
	}
	return channelReady
}

// githubWebhookNeedsConsent is whether moving the App's webhook to expected
// takes it from a receiver someone else set up. Agent Auth points an App it
// created at the deployment from the start, and records where deploy last
// pointed it.
func githubWebhookNeedsConsent(connection *githubWebhookAppConnection, expected string) bool {
	return connection.app.Manifest.WebhookURL != expected
}

// githubWebhookClaim points the App's webhook at this deployment. An App has
// one webhook URL. An App Agent Auth points at this deployment follows it; one
// whose webhook serves something else only moves with consent, and without a
// terminal deploy fails instead. A "No" is remembered for that URL, so later
// deploys, with a terminal or without, keep it there and don't ask again.
func githubWebhookClaim(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, status *GitHubChannelStatus) error {
	current := ""
	if status.App.WebhookURL != nil {
		current = *status.App.WebhookURL
	}
	if current == env.webhookURL() {
		return githubWebhookForgetKept(env, connection)
	}
	if current != "" && githubWebhookNeedsConsent(connection, env.webhookURL()) {
		kept, hasKept := env.webhookElsewhereOverride()
		if githubWebhookKeeps(connection, current, kept, hasKept) {
			if !connection.keptWebhooks[githubWebhookDigest(current)] {
				if err := githubWebhookRememberKept(env, current); err != nil {
					return err
				}
			}
			return env.info(githubWebhookKept(status.App.Slug, current, env.webhookURL()))
		}
		if !env.interactive() {
			return errors.New(githubWebhookElsewhere(status.App.Slug, current, env.webhookURL()))
		}
		replace, err := env.confirmWebhookReplace(current)
		switch {
		case err == nil && replace:
		case err == nil:
			if err := githubWebhookRememberKept(env, current); err != nil {
				return err
			}
			return env.info(githubWebhookKept(status.App.Slug, current, env.webhookURL()))
		case IsCancellation(err):
			// The deployment is already live: Escape or Ctrl-C keeps the
			// webhook where it is for now, instead of failing the deploy, and
			// the next deploy asks again.
			return env.warning(fmt.Sprintf(
				"GitHub App %s keeps sending its events to %s, so this Agent Server receives none. Run `mda deploy` again to point it here.",
				status.App.Slug, current,
			))
		default:
			return err
		}
	}
	if err := env.pointWebhook(); err != nil {
		return env.warning(fmt.Sprintf(
			"Could not point GitHub App %s's webhook at this Agent Server (%v), so it receives no events. Run `mda deploy` again to retry.",
			status.App.Slug, err,
		))
	}
	here := env.webhookURL()
	status.App.WebhookURL = &here
	return githubWebhookForgetKept(env, connection)
}

// githubWebhookDigest is the SHA-256 of a webhook URL, shortened, for its
// marker's slug.
func githubWebhookDigest(url string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(url)))
	return hex.EncodeToString(sum[:])[:githubWebhookDigestLength]
}

// githubWebhookKeeps is whether the App's webhook stays at url on purpose: a
// marker an earlier deploy stored for it, or MDA_GITHUB_WEBHOOK_ELSEWHERE
// (kept, when hasKept) naming it.
func githubWebhookKeeps(connection *githubWebhookAppConnection, url, kept string, hasKept bool) bool {
	return connection.keptWebhooks[githubWebhookDigest(url)] ||
		(hasKept && strings.TrimSpace(kept) == strings.TrimSpace(url))
}

// githubWebhookRememberKept remembers that the App's webhook stays at url. It
// never fails the deploy: without the marker, the next deploy just asks again.
func githubWebhookRememberKept(env githubWebhookSetupEnv, url string) error {
	suffix := githubWebhookElsewhereSuffix + githubWebhookDigest(url)
	if err := env.storeAppValue(suffix, strings.TrimSpace(url)); err != nil {
		return env.warning(fmt.Sprintf(
			"Could not remember to keep the GitHub App's webhook at %s (%v), so the next deploy asks again.", url, err,
		))
	}
	return nil
}

// githubWebhookForgetKept drops the markers once the webhook points at this
// deployment, since an earlier "keep it there" no longer applies. It never
// fails the deploy.
func githubWebhookForgetKept(env githubWebhookSetupEnv, connection *githubWebhookAppConnection) error {
	if len(connection.keptWebhooks) == 0 {
		return nil
	}
	if err := env.forgetKeptWebhooks(); err != nil {
		return env.warning(fmt.Sprintf(
			"Could not forget the webhook URL the GitHub App kept before (%v). Deploy ignores it while the webhook points here.", err,
		))
	}
	return nil
}

func githubWebhookKept(slug, current, expected string) string {
	return fmt.Sprintf(
		"GitHub App %s keeps sending its events to %s. Forward the ones this agent handles to %s, with the body and GitHub's headers unchanged. Deploy doesn't ask again while the webhook stays there; to receive the events here instead, set the App's webhook URL to %s.",
		slug, current, expected, expected,
	)
}

func githubWebhookElsewhere(slug, current, expected string) string {
	return fmt.Sprintf(
		"GitHub App %s sends its events to %s. An App has one webhook URL, so deploy does not move it without asking. Change it to %s on the App's settings page, or run `mda deploy` in a terminal to confirm the change, then deploy again. If it stays there on purpose, for example because that service forwards the events here, run `mda deploy` in a terminal once and keep it, or set %s=%s.",
		slug, current, expected, githubWebhookElsewhereEnv, current,
	)
}

// githubWebhookBadGateway is whether err is Agent Auth's 502 whose detail
// contains marker.
func githubWebhookBadGateway(err error, marker string) bool {
	var api *APIError
	return errors.As(err, &api) && api.Status == http.StatusBadGateway && strings.Contains(api.Detail, marker)
}

// githubWebhookExplainRefusedToken says how to fix it when GitHub refused the
// agent's first token because the installation lacks a permission the channel
// needs; the channel config is the other way out. Any other error is returned
// as it is.
func githubWebhookExplainRefusedToken(err error) error {
	if !githubWebhookBadGateway(err, githubWebhookPermissionsRejected) {
		return err
	}
	return fmt.Errorf("GitHub refused the agent's token. Grant what is missing to the App on GitHub and accept it on the installation, or remove the handlers or app.permissions that need it from the channel, then try again: %w", err)
}

// githubWebhookUnattendedSetupProblem is why setup without a terminal cannot
// finish; "" when it can.
func githubWebhookUnattendedSetupProblem(connection *githubWebhookAppConnection, appEnv githubWebhookAppEnv) string {
	switch {
	case connection == nil:
		if appEnv.owner != nil || appEnv.existing != nil {
			return ""
		}
		return githubWebhookOwnerRequired
	case connection.installed:
		return ""
	case connection.state == GitHubAppCreated:
		// The install page only needs a link.
		return ""
	case connection.state == GitHubAppExternal:
		if appEnv.installationID == "" {
			return githubWebhookExistingAppNeedsTerminal
		}
		return ""
	}
	// An App GitHub has not created yet needs its owner.
	if appEnv.owner == nil {
		return githubWebhookOwnerRequired
	}
	return ""
}

// githubWebhookLacksConnection is whether app is a created or brought App
// without the connection this transport reads its token from.
func githubWebhookLacksConnection(app AgentAuthApp) bool {
	return !app.IsPending() && app.ConnectionID == ""
}

// githubWebhookLookupAppConnection is the deployment's App and what is stored
// next to it; nil when the deployment has none.
func githubWebhookLookupAppConnection(ctx context.Context, agentAuth *Client, deploymentID string) (*githubWebhookAppConnection, error) {
	// Unlike teardown, setup fails where this LangSmith has no Agent Auth apps.
	apps, err := agentAuth.AgentApps(ctx, deploymentID)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the GitHub App: %w", err)
	}
	index := slices.IndexFunc(apps, func(app AgentAuthApp) bool { return app.Provider == githubAppProvider })
	if index < 0 {
		return nil, nil
	}
	app := apps[index]
	listed, err := agentAuth.ListConnectionsRaw(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the GitHub App connection: %w", err)
	}
	stored := func(suffix string) bool {
		_, found := findConnection(listed, app.Slug+suffix)
		return found
	}
	connection := &githubWebhookAppConnection{
		app:                 app,
		state:               app.state(),
		scopes:              []string{},
		webhookSecretStored: stored(webhookSecretSuffix),
		botIDStored:         stored(githubBotIDSuffix),
		keptWebhooks:        map[string]bool{},
	}
	keptPrefix := app.Slug + githubWebhookElsewhereSuffix
	for _, row := range listed {
		if digest, ok := strings.CutPrefix(row.Slug, keptPrefix); ok {
			connection.keptWebhooks[digest] = true
		}
	}
	if app.ConnectionID == "" {
		// Pending: GitHub has not created the App, so it has no connection.
		return connection, nil
	}
	for _, row := range listed {
		if row.ConnectionID == app.ConnectionID && row.OAuthProviderID != nil {
			connection.providerID = *row.OAuthProviderID
			break
		}
	}
	if connection.providerID == "" {
		return nil, errors.New("the GitHub App's connection has no OAuth provider")
	}
	if connection.scopes, err = agentAuth.GitHubAppScopes(ctx, connection.providerID); err != nil {
		return nil, err
	}
	if connection.installed, err = agentAuth.ConnectionHasAgentCredential(ctx, app.ConnectionID, deploymentID); err != nil {
		return nil, err
	}
	return connection, nil
}

// githubWebhookAppHolder is the deployment whose Agent Auth app holds the
// GitHub App appID, with that app: the deployment named by the connection on
// the provider Agent Auth registered for the App, once it is confirmed to own
// an app with that App ID. The app is nil when no deployment's GitHub channel
// holds it.
func githubWebhookAppHolder(ctx context.Context, agentAuth *Client, appID string) (string, *AgentAuthApp, error) {
	providers, err := agentAuth.GitHubAppProviderIDs(ctx, appID)
	if err != nil {
		return "", nil, err
	}
	if len(providers) == 0 {
		return "", nil, nil
	}
	connections, err := agentAuth.ListConnectionsRaw(ctx)
	if err != nil {
		return "", nil, err
	}
	for _, connection := range connections {
		if connection.OAuthProviderID == nil || !slices.Contains(providers, *connection.OAuthProviderID) {
			continue
		}
		deploymentID, ok := githubAppSlugs.deploymentOf(connection.Slug)
		if !ok {
			continue
		}
		apps, err := agentAuth.AgentApps(ctx, deploymentID)
		if err != nil {
			return "", nil, err
		}
		for _, app := range apps {
			if app.Provider == githubAppProvider && app.AppID == appID {
				return deploymentID, &app, nil
			}
		}
	}
	return "", nil, nil
}

// githubWebhookAppHeldElsewhere is why a deploy without a terminal leaves an
// App with the deployment that holds it: moving it is only offered in a
// terminal.
func githubWebhookAppHeldElsewhere(appID, deploymentID string) string {
	return fmt.Sprintf(
		"GitHub App %s is connected to Agent Server %s and stays there. Run `mda channels setup github` or `mda deploy` in a terminal to move it to this Agent Server, or use another GitHub App.",
		appID, deploymentID,
	)
}

// githubWebhookAppTaken is whether Agent Auth refused the App because another
// of its apps holds it.
func githubWebhookAppTaken(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.Status == http.StatusConflict
}

// runGitHubWebhookSetup is the setup flow, over env.
func runGitHubWebhookSetup(env githubWebhookSetupEnv, channel *githubChannel) error {
	if len(channel.handled) == 0 {
		return env.info(githubWebhookNoHandlers)
	}
	current, err := env.appConnection()
	if err != nil {
		return err
	}
	var connection *githubWebhookAppConnection
	if current != nil && current.installed {
		connection = current
	} else {
		// The deployment is already live: a failed step offers to try again
		// or to continue without GitHub. Without a terminal nobody can
		// choose, so the error ends the deploy.
		setUp, done, err := retryOrSkip(env, current, githubWebhookSkippedSetup,
			func(env githubWebhookSetupEnv, current *githubWebhookAppConnection) (*githubWebhookAppConnection, error) {
				return githubWebhookSetUpApp(env, channel, current)
			},
			// GitHub may have created the App before the step failed.
			func(env githubWebhookSetupEnv) (*githubWebhookAppConnection, error) { return env.appConnection() },
		)
		if err != nil || !done {
			return err
		}
		connection = setUp
	}

	status, err := githubWebhookSyncOnce(env)
	if err != nil || status == nil {
		return err
	}
	if err := githubWebhookClaim(env, connection, status); err != nil {
		return err
	}
	if len(status.Installations) == 0 && env.interactive() {
		if status, err = githubWebhookWaitForInstallation(env, status); err != nil {
			return err
		}
	}

	recorded := env.recordedInstallation(connection)
	report := buildGitHubReport(channel, status, githubWebhookAgentInstallation(env, recorded))
	if report.ready != "" {
		if err := env.success(report.ready); err != nil {
			return err
		}
	}
	for _, warning := range report.warnings {
		if err := env.warning(warning); err != nil {
			return err
		}
	}
	for _, note := range report.notes {
		if err := env.info(note); err != nil {
			return err
		}
	}
	if err := githubWebhookStoreAppValues(env, connection, status); err != nil {
		return err
	}
	return githubWebhookSyncTokenScopes(env, channel, connection, status, recorded)
}

// githubWebhookAgentInstallation is the installation the agent's token is
// minted on: the one Agent Auth recorded, else the one
// MDA_GITHUB_APP_INSTALLATION_ID names.
func githubWebhookAgentInstallation(env githubWebhookSetupEnv, recorded *uint64) *uint64 {
	if recorded != nil {
		return recorded
	}
	value, ok := env.installationFromEnv()
	if !ok {
		return nil
	}
	id, err := strconv.ParseUint(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return nil
	}
	return &id
}

// githubWebhookStoreAppValues stores what the runtime reads from Agent Auth,
// so nobody puts it in `.env`: the App's webhook secret and bot ID. Agent Auth
// stores the webhook secret with the App and records its bot ID; deploy stores
// the bot ID where the runtime reads it. It never fails the deploy.
func githubWebhookStoreAppValues(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, status *GitHubChannelStatus) error {
	if !connection.webhookSecretStored && connection.state == GitHubAppExternal {
		stored, err := githubWebhookStoreSecret(env)
		var warning string
		switch {
		case err == nil && stored:
		case err == nil:
			warning = githubWebhookMissingWebhookSecret
		case IsCancellation(err):
			warning = "Skipped adding the GitHub App's webhook secret. The channel rejects its events until you run `mda deploy` again and add it."
		default:
			warning = fmt.Sprintf("Could not store the GitHub App's webhook secret (%v). Run `mda deploy` again to add it.", err)
		}
		if warning != "" {
			if err := env.warning(warning); err != nil {
				return err
			}
		}
	}
	if !connection.botIDStored {
		err := errors.New("GitHub did not report the App's bot account")
		if status.App.BotID != nil {
			err = env.storeAppValue(githubBotIDSuffix, strconv.FormatUint(*status.App.BotID, 10))
		}
		if err != nil {
			return env.warning(fmt.Sprintf(
				"Could not store the GitHub App's bot ID (%v), so the channel cannot handle its events yet. Run `mda deploy` again.", err,
			))
		}
	}
	return nil
}

// githubWebhookStoreSecret asks for a brought App's webhook secret and stores
// it. False when it cannot be asked for.
func githubWebhookStoreSecret(env githubWebhookSetupEnv) (bool, error) {
	secret, ok, err := env.webhookSecret()
	if err != nil || !ok {
		return false, err
	}
	if err := env.storeAppValue(webhookSecretSuffix, secret); err != nil {
		return false, err
	}
	return true, nil
}

// githubWebhookSyncTokenScopes reconciles the agent's token with the channel's
// permissions. A change that drops a permission or lowers its level never
// leaves the agent with the broader token: it is narrowed now, or the agent
// has no token until a later deploy can mint the narrower one. recorded is the
// installation Agent Auth recorded for the token, when known.
func githubWebhookSyncTokenScopes(env githubWebhookSetupEnv, channel *githubChannel, connection *githubWebhookAppConnection, status *GitHubChannelStatus, recorded *uint64) error {
	listed := githubWebhookActiveInstallations(status)
	// Without an installation there is no token to describe or renew.
	if len(listed) == 0 {
		return nil
	}
	active := make([]*GitHubInstallation, len(listed))
	for index := range listed {
		active[index] = &listed[index]
	}
	scopes := channel.permissionScopes()
	narrowing := githubNarrows(connection.scopes, scopes)
	// MDA_GITHUB_APP_INSTALLATION_ID names the installation the token is
	// minted on, however many the App has.
	var pinned *GitHubInstallation
	pinnedListed := false
	if id, ok := env.installationFromEnv(); ok {
		found, inReport, problem := githubWebhookPinnedInstallation(status, connection, id)
		switch {
		case problem == "":
			pinned, pinnedListed = found, inReport
		case narrowing:
			// No installation to mint on: a narrowing still drops the
			// broader token, anything else leaves the token as it is.
			return githubWebhookDropToken(env, connection, scopes, problem)
		default:
			return env.warning(fmt.Sprintf("%s, so the agent's GitHub token keeps its current permissions.", problem))
		}
	}
	if slices.Equal(connection.scopes, scopes) {
		described := active[0]
		if pinned != nil {
			described = pinned
		}
		if err := env.info(githubTokenSummary(channel, status, described, scopes, false)); err != nil {
			return err
		}
		// Only a pinned or single installation is the one the token is on,
		// and a single one only when Agent Auth did not record another.
		switch {
		case pinned != nil:
			return githubWebhookCheckToken(env, channel, status, connection, pinned)
		case len(active) == 1:
			if recorded != nil && *recorded != active[0].ID {
				return env.info(fmt.Sprintf(
					"The agent's GitHub token is on GitHub App installation %d, which is not active, so deploy leaves it as it is. Set %s to choose the installation it uses.",
					*recorded, githubWebhookInstallationIDEnv,
				))
			}
			return githubWebhookCheckToken(env, channel, status, connection, active[0])
		}
		return nil
	}
	if pinned != nil && !pinnedListed && !narrowing {
		// Past the report, what the installation grants beyond the current
		// token is unknown, and a failed widening would lose a token that
		// works: only a narrowing goes ahead.
		if err := env.info(fmt.Sprintf(
			"GitHub App installation %d (%s) is not among the first 100 installations Agent Auth reports, so deploy cannot see what it grants and the agent's GitHub token keeps its current permissions.",
			pinned.ID, githubWebhookInstallationIDEnv,
		)); err != nil {
			return err
		}
		return githubWebhookCheckToken(env, channel, status, connection, pinned)
	}
	var installation *GitHubInstallation
	switch {
	case pinned != nil:
		installation = pinned
	case len(active) == 1:
		installation = active[0]
	case narrowing:
		return githubWebhookDropToken(env, connection, scopes,
			"The GitHub App is installed more than once, so the agent's GitHub token cannot be renewed with fewer permissions")
	default:
		return env.info("The GitHub App is installed more than once, so the agent's GitHub token keeps its current permissions.")
	}
	target := slices.Clone(scopes)
	if !githubGrants(channel.permissions, installation.Permissions) {
		if !narrowing {
			if err := env.info(githubTokenSummary(channel, status, installation, connection.scopes, false)); err != nil {
				return err
			}
			return githubWebhookCheckToken(env, channel, status, connection, installation)
		}
		// Narrow now to what the installation grants; the rest follows once
		// it grants them.
		target = githubGrantedScopes(channel.permissions, installation.Permissions)
		if len(target) == 0 {
			return githubWebhookDropToken(env, connection, scopes, "The installation grants none of the permissions above")
		}
	}
	failure := githubWebhookRenewToken(env, connection, target, installation.ID)
	switch {
	case failure == nil:
		return env.info(githubTokenSummary(channel, status, installation, target, true))
	case failure.tokenKept && narrowing:
		return env.warning(fmt.Sprintf(
			"Could not update the agent's GitHub token (%v), so it still has its previous, broader permissions. Run `mda deploy` again to retry.", failure.err,
		))
	case failure.tokenKept:
		return env.warning(fmt.Sprintf(
			"Could not update the agent's GitHub token (%v), so it keeps its current permissions. Run `mda deploy` again to retry.", failure.err,
		))
	}
	return env.warning(fmt.Sprintf(
		"Could not update the agent's GitHub token (%v), and the agent has no GitHub token until it is renewed. Run `mda deploy` again to set it up.", failure.err,
	))
}

// githubWebhookCheckToken checks that Agent Auth can still issue the agent's
// token on installation when deploy left its scopes alone, and repairs it when
// it cannot.
//
// Issuing goes through the same exchange as Agent Auth's own refresh, so a
// token that can no longer be refreshed fails here too, instead of only when
// the agent next needs it. The repair is what a person would do by hand: reset
// the provider's scopes to what the installation grants, then issue again.
// Neither step touches the App or its installations. Only a definite answer
// that the token cannot be issued leads to the reset, which can narrow it to
// what the installation grants; when the check gets no such answer, the token
// stays as it is.
func githubWebhookCheckToken(env githubWebhookSetupEnv, channel *githubChannel, status *GitHubChannelStatus, connection *githubWebhookAppConnection, installation *GitHubInstallation) error {
	check, problem := githubWebhookCheckIssued(env.issueToken(connection, installation.ID))
	if check == githubWebhookTokenRefused {
		// Agent Auth also answers this way for a GitHub hiccup, so only a
		// second refusal counts as a token it cannot issue.
		check, problem = githubWebhookCheckIssued(env.issueToken(connection, installation.ID))
		if check == githubWebhookTokenRefused {
			check = githubWebhookTokenBroken
		}
	}
	switch check {
	case githubWebhookTokenIssued:
		return nil
	case githubWebhookTokenUnknown:
		return githubWebhookKeepUncheckedToken(env, problem)
	}
	target := githubGrantedScopes(channel.permissions, installation.Permissions)
	if len(target) == 0 {
		target = slices.Clone(connection.scopes)
	}
	if failure := githubWebhookRenewToken(env, connection, target, installation.ID); failure != nil {
		return env.warning(fmt.Sprintf(
			"Agent Auth cannot issue the agent's GitHub token (%s), so the agent has no working GitHub token, and resetting it failed (%v). Fix that, then run `mda deploy` again.",
			problem, failure.err,
		))
	}
	return env.warning(fmt.Sprintf(
		"Agent Auth could not issue the agent's GitHub token (%s), so deploy reset it on installation %d.\n%s",
		problem, installation.ID, githubTokenSummary(channel, status, installation, target, true),
	))
}

// githubWebhookTokenCheck is what issuing the agent's token says about it.
type githubWebhookTokenCheck int

const (
	githubWebhookTokenIssued githubWebhookTokenCheck = iota
	// githubWebhookTokenBroken: Agent Auth says for certain that it cannot
	// issue the token: its session failed with an error code, or GitHub
	// refused the permissions it holds.
	githubWebhookTokenBroken
	// githubWebhookTokenRefused: Agent Auth's provider request failed, which
	// a GitHub hiccup causes too.
	githubWebhookTokenRefused
	// githubWebhookTokenUnknown: the check itself did not get an answer
	// (network, timeout, rate limit, another server error), or a reset would
	// not help.
	githubWebhookTokenUnknown
)

// githubWebhookCheckIssued reads the outcome of issuing the agent's token,
// with the problem it found for anything but an issued token.
func githubWebhookCheckIssued(session OAuthAuthorizationSession, err error) (githubWebhookTokenCheck, string) {
	switch {
	case err == nil && session.Status == "completed":
		return githubWebhookTokenIssued, ""
	case err == nil && session.ErrorCode != nil:
		return githubWebhookTokenBroken, *session.ErrorCode
	case err == nil:
		return githubWebhookTokenUnknown, fmt.Sprintf("the session ended %s", session.Status)
	case githubWebhookBadGateway(err, githubWebhookPermissionsRejected):
		return githubWebhookTokenBroken, err.Error()
	case githubWebhookBadGateway(err, githubWebhookProviderRequestFailed):
		return githubWebhookTokenRefused, err.Error()
	}
	return githubWebhookTokenUnknown, err.Error()
}

// githubWebhookKeepUncheckedToken leaves the token alone after a check that
// got no definite answer: a reset during an outage could drop a token that
// works.
func githubWebhookKeepUncheckedToken(env githubWebhookSetupEnv, problem string) error {
	return env.warning(fmt.Sprintf(
		"Could not check the agent's GitHub token (%s), so deploy leaves it as it is. Run `mda deploy` again to check it.", problem,
	))
}

// githubWebhookPinnedInstallation is the installation
// MDA_GITHUB_APP_INSTALLATION_ID pins, with what it grants, and whether the
// report lists it. Agent Auth reports only the App's first 100 installations,
// so for a pinned one past them only what the agent's current token holds is
// known to be granted: that token was minted on it. An unrestricted token held
// everything the installation accepted, bounded by the App's permissions. The
// problem, when not empty, says why the token cannot be minted there: a
// suspended installation, or one the App does not have.
func githubWebhookPinnedInstallation(status *GitHubChannelStatus, connection *githubWebhookAppConnection, value string) (*GitHubInstallation, bool, string) {
	id, err := strconv.ParseUint(value, 10, 64)
	if err != nil {
		return nil, false, fmt.Sprintf("%s is not a GitHub App installation ID", githubWebhookInstallationIDEnv)
	}
	for _, installation := range status.Installations {
		if installation.ID != id {
			continue
		}
		if installation.SuspendedAt != nil {
			return nil, false, fmt.Sprintf("GitHub App installation %d (%s) is suspended", id, githubWebhookInstallationIDEnv)
		}
		return &installation, true, ""
	}
	if !status.InstallationsTruncated {
		return nil, false, fmt.Sprintf("The GitHub App is not installed as installation %d (%s)", id, githubWebhookInstallationIDEnv)
	}
	// An unrestricted token (no scopes) holds whatever the installation
	// accepted, which the App's own permissions bound; moving from it only
	// ever narrows.
	held := map[string]string{}
	if len(connection.scopes) == 0 {
		for name, level := range status.App.Permissions {
			held[name] = level
		}
	}
	for _, scope := range connection.scopes {
		if name, level, ok := strings.Cut(scope, ":"); ok {
			held[name] = level
		}
	}
	return &GitHubInstallation{
		ID:          id,
		Account:     GitHubAccount{Login: fmt.Sprintf("the account with installation %d", id)},
		Permissions: held,
	}, false, ""
}

// githubWebhookDropToken sets the narrower scopes without minting a token,
// which drops the agent's current one: no token beats a broader one.
func githubWebhookDropToken(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, scopes []string, reason string) error {
	if err := env.updateTokenScopes(connection.providerID, scopes); err != nil {
		return env.warning(fmt.Sprintf(
			"Could not update the agent's GitHub token (%v), so it still has its previous, broader permissions. Run `mda deploy` again to retry.", err,
		))
	}
	return env.warning(fmt.Sprintf(
		"%s, and it may not keep its broader ones, so the agent has no GitHub token for now. Run `mda deploy` again once that is fixed.", reason,
	))
}

// githubWebhookRenewalFailure is a token renewal that failed.
type githubWebhookRenewalFailure struct {
	err error
	// tokenKept is whether the agent still has a working token.
	tokenKept bool
}

// githubWebhookRenewToken changes the token's scopes and mints it again; nil
// when both worked. When minting fails, the old scopes come back only if they
// are not broader than the new ones; a narrowing leaves the agent without a
// token instead.
func githubWebhookRenewToken(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, scopes []string, installationID uint64) *githubWebhookRenewalFailure {
	if err := env.updateTokenScopes(connection.providerID, scopes); err != nil {
		return &githubWebhookRenewalFailure{err: err, tokenKept: true}
	}
	err := githubWebhookMintAgentToken(env, connection, installationID)
	if err == nil {
		return nil
	}
	if githubNarrows(connection.scopes, scopes) {
		return &githubWebhookRenewalFailure{err: err, tokenKept: false}
	}
	restored := env.updateTokenScopes(connection.providerID, connection.scopes)
	if restored == nil {
		restored = githubWebhookMintAgentToken(env, connection, installationID)
	}
	return &githubWebhookRenewalFailure{err: err, tokenKept: restored == nil}
}

// githubWebhookMintAgentToken gives the agent a token on the installation
// with the provider's scopes.
func githubWebhookMintAgentToken(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, installationID uint64) error {
	start := GitHubAppSessionInstallation(strconv.FormatUint(installationID, 10))
	session, err := env.startSession(connection, start)
	if err != nil {
		return err
	}
	if session.Status != "completed" {
		return errors.New("Agent Auth did not renew the token")
	}
	return nil
}

// githubWebhookSetUpApp gets the agent a credential on the App's connection,
// creating the connection first when there is none. An abandoned setup resumes
// on the connection it left behind.
func githubWebhookSetUpApp(env githubWebhookSetupEnv, channel *githubChannel, connection *githubWebhookAppConnection) (*githubWebhookAppConnection, error) {
	// The owner is chosen before anything is created, so a missing owner
	// leaves no App behind.
	current := connection
	var created *OAuthAuthorizationSession
	if current == nil {
		source, err := githubWebhookChooseAppSource(env)
		if err != nil {
			return nil, err
		}
		if source == githubAppSourceNew {
			owner, err := env.chooseOwner()
			if err != nil {
				return nil, err
			}
			app, session, err := env.createApp(channel, owner)
			if err != nil {
				return nil, err
			}
			current, created = &app, &session
		} else {
			// Asked with the App's ID, key and webhook secret.
			app, err := env.storeExistingApp()
			if err != nil {
				return nil, err
			}
			current = &app
		}
	}
	var session OAuthAuthorizationSession
	var err error
	switch {
	case created != nil:
		session = *created
	case current.state == GitHubAppPending:
		var owner githubAppOwner
		if owner, err = env.chooseOwner(); err == nil {
			session, err = githubWebhookStartSession(env, current, GitHubAppSessionCreate(owner.organization))
		}
	case current.state == GitHubAppCreated:
		session, err = githubWebhookStartSession(env, current, GitHubAppSessionInstall)
	default:
		session, err = githubWebhookBroughtAppSession(env, current)
	}
	if err != nil {
		return nil, err
	}
	if session.Status != "completed" {
		if err := env.openSetupPage(session.VerificationURL, current.state == GitHubAppPending); err != nil {
			return nil, err
		}
		if err := githubWebhookFollowSetupSession(env, session); err != nil {
			return nil, err
		}
	}
	if err := env.success("The GitHub App is set up for this agent."); err != nil {
		return nil, err
	}
	// GitHub created the App, or the agent now holds its credential.
	refreshed, err := env.appConnection()
	if err != nil {
		return nil, err
	}
	if refreshed != nil {
		return refreshed, nil
	}
	return current, nil
}

// githubWebhookChooseAppSource is where a deployment without an App gets one:
// what the env says, else asked in a terminal. An existing App needs its key,
// which only a prompt or the env gives, so without either deploy creates a new
// one.
func githubWebhookChooseAppSource(env githubWebhookSetupEnv) (githubAppSource, error) {
	if source, ok := env.appSourceFromEnv(); ok {
		return source, nil
	}
	if !env.interactive() {
		return githubAppSourceNew, nil
	}
	return env.chooseAppSource()
}

// githubWebhookFollowSetupSession follows a setup session until GitHub has
// created (when needed) and installed the App.
func githubWebhookFollowSetupSession(env githubWebhookSetupEnv, session OAuthAuthorizationSession) error {
	for {
		switch session.Status {
		case "pending":
			next, err := env.nextSession(session.ID)
			if err != nil {
				return err
			}
			session = next
		case "completed":
			return nil
		case "failed":
			// Agent Auth lists every App it could not store on the app, so
			// their pages can be named.
			var stranded []string
			if session.ErrorCode != nil && *session.ErrorCode == "app_store_failed" {
				if connection, err := env.appConnection(); err == nil && connection != nil {
					stranded = connection.app.strandedURLs()
				}
			}
			return errors.New(githubSetupFailureMessage(session.ErrorCode, stranded))
		case "expired":
			return errors.New(githubSetupExpired)
		default:
			return fmt.Errorf("GitHub App setup returned an unexpected status: %s.", session.Status)
		}
	}
}

func githubWebhookStartSession(env githubWebhookSetupEnv, connection *githubWebhookAppConnection, start GitHubAppSessionStart) (OAuthAuthorizationSession, error) {
	session, err := env.startSession(connection, start)
	if err != nil {
		return OAuthAuthorizationSession{}, githubWebhookExplainRefusedToken(err)
	}
	return session, nil
}

// githubWebhookBroughtAppSession is the session that gives the agent a
// credential on an App the user brought. GitHub does not tell Agent Auth about
// installs made outside its sessions, so it records the one active
// installation GitHub reports, or one the user picks. With none, the user
// installs the App through an install session. The user names the installation
// only when GitHub cannot be asked.
func githubWebhookBroughtAppSession(env githubWebhookSetupEnv, connection *githubWebhookAppConnection) (OAuthAuthorizationSession, error) {
	if installation, ok := env.installationFromEnv(); ok {
		return githubWebhookStartSession(env, connection, GitHubAppSessionInstallation(installation))
	}
	outcome, err := githubWebhookSyncWithRetry(env)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var installation string
	var active []GitHubInstallation
	if outcome.Kind == GitHubSynced {
		active = githubWebhookActiveInstallations(outcome.Status)
	}
	switch {
	case outcome.Kind == GitHubSynced && len(active) == 1:
		installation = strconv.FormatUint(active[0].ID, 10)
	case outcome.Kind == GitHubSynced && len(active) == 0 && env.interactive():
		return githubWebhookInstallBroughtApp(env, connection)
	case outcome.Kind == GitHubSynced && len(active) > 1 && env.interactive():
		installation, err = env.chooseInstallation(active)
	default:
		installation, err = env.askInstallationID()
	}
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	return githubWebhookStartSession(env, connection, GitHubAppSessionInstallation(installation))
}

// githubWebhookInstallBroughtApp installs a brought App through an install
// session, so GitHub's redirect completes it in Agent Auth. An App whose setup
// URL does not lead back to Agent Auth installs without completing the
// session, so GitHub's report is watched too, and whichever shows the
// installation first wins.
func githubWebhookInstallBroughtApp(env githubWebhookSetupEnv, connection *githubWebhookAppConnection) (OAuthAuthorizationSession, error) {
	none := OAuthAuthorizationSession{}
	session, err := githubWebhookStartSession(env, connection, GitHubAppSessionInstall)
	if err != nil {
		return none, err
	}
	if session.Status == "completed" {
		return session, nil
	}
	if err := env.openInstallPage(session.VerificationURL); err != nil {
		return none, err
	}
	reportedRequest := false
	for {
		// Short polls, so setup goes on soon after the click even when
		// GitHub's redirect never reaches Agent Auth.
		if env.wait(githubWebhookInstallPollInterval) == waitInterrupted {
			return none, errCancelled
		}
		status, err := env.sessionStatus(session.ID)
		if err != nil {
			return none, err
		}
		switch status {
		case "pending":
		case "completed":
			session.Status = "completed"
			return session, nil
		case "failed":
			return none, errors.New(githubSetupFailureMessage(nil, nil))
		case "expired":
			return none, errors.New(githubSetupExpired)
		default:
			return none, fmt.Errorf("GitHub App setup returned an unexpected status: %s.", status)
		}
		outcome := env.sync()
		if outcome.Kind != GitHubSynced {
			continue
		}
		active := githubWebhookActiveInstallations(outcome.Status)
		var installation string
		switch len(active) {
		case 0:
			if requests := outcome.Status.InstallationRequests; !reportedRequest && len(requests) > 0 {
				if err := env.info(githubWebhookWaitingForApproval(requests[0])); err != nil {
					return none, err
				}
				reportedRequest = true
			}
			continue
		case 1:
			installation = strconv.FormatUint(active[0].ID, 10)
		default:
			if installation, err = env.chooseInstallation(active); err != nil {
				return none, err
			}
		}
		return githubWebhookStartSession(env, connection, GitHubAppSessionInstallation(installation))
	}
}

func githubWebhookWaitingForApproval(request GitHubInstallationRequest) string {
	return fmt.Sprintf("Waiting for an owner of %s to approve the installation. Press Ctrl-C to stop waiting.", request.Account.Login)
}

// githubWebhookActiveInstallations is the App's installations that are not
// suspended.
func githubWebhookActiveInstallations(status *GitHubChannelStatus) []GitHubInstallation {
	var active []GitHubInstallation
	for _, installation := range status.Installations {
		if installation.SuspendedAt == nil {
			active = append(active, installation)
		}
	}
	return active
}

// githubWebhookSyncWithRetry syncs, retrying while a freshly deployed Agent
// Server warms up.
func githubWebhookSyncWithRetry(env githubWebhookSetupEnv) (GitHubSyncOutcome, error) {
	outcome := env.sync()
	for attempt := 1; attempt < githubWebhookSyncAttempts; attempt++ {
		if outcome.Kind != GitHubUnavailable {
			break
		}
		if attempt == 1 {
			if err := env.info("Retrying the GitHub App check…"); err != nil {
				return GitHubSyncOutcome{}, err
			}
		}
		if env.wait(githubWebhookSyncRetryDelay) == waitInterrupted {
			break
		}
		outcome = env.sync()
	}
	return outcome, nil
}

// githubWebhookSyncOnce is one sync (with retries). A nil status means the
// deploy should finish without a GitHub report.
func githubWebhookSyncOnce(env githubWebhookSetupEnv) (*GitHubChannelStatus, error) {
	outcome, err := githubWebhookSyncWithRetry(env)
	if err != nil {
		return nil, err
	}
	switch outcome.Kind {
	case GitHubSynced:
		return outcome.Status, nil
	case GitHubMissingCredentials:
		return nil, env.warning("Agent Auth has no GitHub App for this agent. Check its connection with `mda connections list`, then run `mda deploy` again.")
	case GitHubInvalidCredentials:
		return nil, env.warning("GitHub rejected the stored App credentials. Delete the Agent Server with `mda delete` to remove its App from Agent Auth, then deploy again to set up a new one.")
	case GitHubNotCreated:
		return nil, env.warning("GitHub has not created this agent's App yet. Run `mda deploy` again to finish setting it up.")
	}
	return nil, env.warning(fmt.Sprintf(
		"The Agent Server is live, but the GitHub App could not be checked (%s). Run `mda deploy` again to retry.", outcome.Reason,
	))
}

func githubWebhookWaitForInstallation(env githubWebhookSetupEnv, status *GitHubChannelStatus) (*GitHubChannelStatus, error) {
	if err := env.openInstallPage(githubInstallURL(status.App.Slug)); err != nil {
		return nil, err
	}
	reportedRequest := false
	for waited := time.Duration(0); waited < githubWebhookInstallWaitLimit; {
		if env.wait(githubWebhookInstallPollInterval) == waitInterrupted {
			return status, env.warning("Skipped waiting for the GitHub App to be installed.")
		}
		waited += githubWebhookInstallPollInterval
		outcome := env.sync()
		if outcome.Kind != GitHubSynced {
			continue
		}
		next := outcome.Status
		if len(next.Installations) > 0 {
			return next, nil
		}
		if !reportedRequest && len(next.InstallationRequests) > 0 {
			if err := env.info(githubWebhookWaitingForApproval(next.InstallationRequests[0])); err != nil {
				return nil, err
			}
			reportedRequest = true
		}
		status = next
	}
	return status, env.warning("Stopped waiting for the GitHub App to be installed.")
}
