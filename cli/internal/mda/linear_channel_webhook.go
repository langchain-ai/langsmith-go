package mda

// Port of crates/mda/src/deploy/linear_channel/webhook.rs: Linear channel
// setup for the webhook transport, where Linear sends the app's webhooks
// straight to the Agent Server. Deploy brings the app into Agent Auth as an
// app the deployment owns, which keeps:
//
//   - the app's OAuth connection, mda/linear-app/{deployment}, whose token the
//     runtime reads as mda/linear-token and Agent Auth renews;
//   - the signing secret next to it, at {slug}/webhook-secret, which the
//     runtime verifies deliveries with.
//
// Deleting the app takes both with it, and needs only the right to update the
// deployment. Deployments set up by an earlier mda hold the same two slugs as
// plain workspace connections, which only a workspace admin can delete: setup
// keeps using them, and says so when they have to go.
//
// Agent Auth gets the app's token with Linear's client-credentials grant, so
// no one approves an install. Apps an earlier mda set up keep the install a
// workspace admin approved.
//
// The CLI never reads the app's token. It goes by what Agent Auth records
// about the agent's grant: none, active, or lapsed and waiting for consent
// again. Agent Auth gets a lapsed grant back by itself with client
// credentials; an approved install needs the admin to approve it once more.
//
// An app without an OAuth connection, as the Channel Service transport sets
// up, has nothing this transport's runtime can read, so setup stops rather
// than set it up again.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

var linearConsentMessages = oauthWaitMessages{
	failed:     "Approving the Linear app again did not complete. Check that a Linear workspace admin approved it, then run `mda deploy` again. If the app was deleted in Linear, `mda delete` removes the Agent Server with its Linear app in Agent Auth; deploy again to set up a new app.",
	expired:    "The Linear app was not approved again in time; run `mda deploy` again.",
	unexpected: "Approving the Linear app again returned an unexpected status",
}

const linearLapsedGrant = "Linear stopped renewing this Agent Server's Linear app access, so deploy gets it again. The app and its connection stay as they are."

const linearRevokedGrant = "This Agent Server's access to the Linear app was revoked, so deploy gets it again. The app and its connection stay as they are."

// linearUnknownGrantWarning is for an Agent Auth grant status this CLI does
// not know: setup keeps the app as it is and says so, rather than treating the
// grant as healthy unremarked.
func linearUnknownGrantWarning(status string) string {
	return fmt.Sprintf("Agent Auth reports this Agent Server's Linear app access as `%s`, a status this version of mda does not know. Keeping the app as it is; if Linear events do not arrive, update mda.", status)
}

const linearMissingSecret = "The Linear app is installed, but its webhook signing secret is not stored. Set MDA_LINEAR_WEBHOOK_SECRET to the app's signing secret (lin_wh_…, on the app's settings page in Linear) and run `mda deploy` again."

// linearChannelServiceApp: the deployment's app has no OAuth connection. The
// Channel Service transport set it up, which can't be undone.
const linearChannelServiceApp = "Agent Auth holds this Agent Server's Linear app without an OAuth connection, as the Channel Service transport sets it up, so the webhook transport can't use it. Switching a Linear channel back to the webhook transport isn't supported: set its transport to `channel_service` and run `mda deploy` again."

// linearNoConnection: Agent Auth stored a new app without the OAuth connection
// this transport's runtime reads the app's token from.
const linearNoConnection = "Agent Auth stored the Linear app without the OAuth connection the webhook transport reads its token from, so this agent's Linear channel needs the Channel Service. Set its transport to `channel_service` and run `mda deploy` again; deploy then shows where the Linear app's webhook goes."

// linearAppConnection is the deployment's Linear app in Agent Auth.
type linearAppConnection struct {
	// connectionID is the app's OAuth connection, which the agent's grant is
	// on.
	connectionID string
	store        linearAppStore
	// grant is the agent's grant on it: whether the app is installed, and
	// whether it needs consent again.
	grant AgentGrant
}

// linearAppStore is how Agent Auth holds the deployment's Linear app: as an
// Agent Auth app the deployment owns, or as the plain workspace connections an
// earlier mda set up, which only a workspace admin can delete.
type linearAppStore struct {
	// appID is the Agent Auth app. It keeps the signing secret next to its
	// connection, and deleting it takes both. Empty for an earlier mda's
	// connections.
	appID string
	// webhookSecretID is the webhook secret's connection of an earlier mda's
	// connections, when stored.
	webhookSecretID string
}

// hasWebhookSecret reports whether Agent Auth has the app's webhook signing
// secret. An app always has it: deploy stores the app with it.
func (c linearAppConnection) hasWebhookSecret() bool {
	return c.store.appID != "" || c.store.webhookSecretID != ""
}

// linearWebhookSetupEnv is everything setup does that touches the terminal,
// the network or Agent Auth, so the flow itself is testable.
type linearWebhookSetupEnv interface {
	setupUI
	// appConnection is the deployment's app connection, or nil.
	appConnection() (*linearAppConnection, error)
	// credentialsFromEnv is the new app's credentials from the CLI-only env
	// vars, when all are set; else nil.
	credentialsFromEnv() (*linearAppCredentials, error)
	// webhookSecretFromEnv is the signing secret alone from
	// linearWebhookSecretEnv, for an installed app that is missing only that.
	webhookSecretFromEnv() (string, bool, error)
	// workspaceKey is the workspace's URL key, from linearWorkspaceEnv or
	// asked for in a terminal; without either, "".
	workspaceKey() (string, error)
	// configuredWorkspaceKey is the workspace's URL key from
	// linearWorkspaceEnv alone, never asked for; "" when unset.
	configuredWorkspaceKey() string
	// chooseAppSource asks whether to create a new app or use one the
	// workspace has.
	chooseAppSource() (linearAppSource, error)
	// showExistingAppSettings shows what an existing app must be set to.
	showExistingAppSettings(settings string) error
	// openCreatePage shows and opens the page that creates the app, filled in.
	openCreatePage(url string) error
	// askCredentials asks for what the new app's settings page shows.
	askCredentials() (linearAppCredentials, error)
	// askWebhookSecret asks for the app's webhook signing secret alone.
	askWebhookSecret() (string, error)
	// createApp brings the app into Agent Auth as one the deployment owns,
	// with its signing secret, and returns it with its connection.
	createApp(channel *linearChannel, credentials linearAppCredentials) (linearAppConnection, error)
	// storeWebhookSecret stores the signing secret next to an earlier mda's
	// app connection.
	storeWebhookSecret(secret string) error
	// startInstall starts getting the app's token: at once with client
	// credentials, or through the consent again that a workspace admin
	// approves.
	startInstall(connectionID string) (OAuthAuthorizationSession, error)
	// confirmRedirectURI asks whether the app lists the redirect URI Agent
	// Auth sends Linear for consent again.
	confirmRedirectURI(actual string) (bool, error)
	// confirmAppSettings asks whether an app from the env is set as deploy
	// listed.
	confirmAppSettings() (bool, error)
	// openInstallPage shows and opens the page where an admin approves the
	// app again.
	openInstallPage(url string) error
	// nextInstallStatus waits for the install to change and returns its
	// status.
	nextInstallStatus(sessionID string) (string, error)
	// deleteApp removes the deployment's Agent Auth app with everything it
	// holds.
	deleteApp(appID string) error
	// deleteConnection removes one of an earlier mda's workspace connections.
	deleteConnection(connectionID string) error
	// deploymentID is the deployment the app belongs to.
	deploymentID() string
	// webhookURL is where this deployment receives the app's events.
	webhookURL() string
	// redirectURI is Agent Auth's OAuth callback, which an app an admin
	// approves lists as its redirect URI.
	redirectURI() string
}

// linearWebhookSetup runs Linear app setup against a live deployment.
func linearWebhookSetup(ctx context.Context, target *setupTarget, channel *linearChannel) error {
	webhook, err := webhookURL(target.agentServerURL, channel.eventsPath)
	if err != nil {
		return err
	}
	agentAuth, err := agentAuth(target.client, target.env)
	if err != nil {
		return err
	}
	redirect, err := oauthCallbackURL(ctx, agentAuth, target.env)
	if err != nil {
		return err
	}
	return runLinearWebhookSetup(&linearWebhookLiveSetup{
		ctx:        ctx,
		term:       target.term,
		agentAuth:  agentAuth,
		deployment: target.deploymentID,
		webhook:    webhook,
		redirect:   redirect,
		isTerminal: isInteractive(target.term),
		env:        target.env,
	}, channel)
}

// linearWebhookPreflight checks, before anything is deployed, that setup will
// be able to finish. Malformed or incomplete CLI-only env vars always fail
// here. Without a terminal, a new app's credentials must come from the env.
// interactive says whether setup can ask in a terminal; deploymentID is empty
// when there is no deployment yet.
func linearWebhookPreflight(ctx context.Context, client *Client, channel *linearChannel, deploymentID string, env Env, interactive bool) error {
	if !linearChannelNeedsApp(channel) {
		return nil
	}
	workspace, workspaceKnown := overrideValue(linearWorkspaceEnv, env)
	if workspaceKnown {
		if _, err := linearWorkspaceKey(workspace); err != nil {
			return fmt.Errorf("%s is not valid: %w", linearWorkspaceEnv, err)
		}
	}
	if _, _, err := linearSigningSecretEnv(env); err != nil {
		return err
	}
	// A wrong client ID or secret fails here, before anything is uploaded or
	// stored in Agent Auth.
	credentials, credentialsErr := linearWebhookCredentialsEnv(env)
	if credentialsErr == nil && credentials != nil {
		if err := linearWebhookCheckCredentials(ctx, *credentials); err != nil {
			return err
		}
	}
	if deploymentID != "" {
		agentAuth, err := agentAuth(client, env)
		if err != nil {
			return err
		}
		if err := linearRefuseChannelServiceApp(ctx, agentAuth, deploymentID); err != nil {
			return err
		}
	}
	// A new app's credentials cover every case. Without a terminal, a partial
	// set fails below only once it is known that a new app is needed: the
	// signing secret alone repairs an installed app.
	if interactive {
		return linearInteractiveCredentialsEnv(env)
	}
	if credentialsErr == nil && credentials != nil {
		return nil
	}
	if deploymentID != "" {
		agentAuth, err := agentAuth(client, env)
		if err != nil {
			return err
		}
		connection, err := linearLookupAppConnection(ctx, agentAuth, deploymentID)
		if err != nil {
			return fmt.Errorf("failed to check the Linear app before deploying: %w", err)
		}
		// An installed app is kept, also one waiting for consent again, which
		// deploy prints the link for. It may need its signing secret alone.
		if connection != nil && connection.grant.State != AgentGrantMissing {
			if !connection.hasWebhookSecret() {
				_, hasSecret, err := linearSigningSecretEnv(env)
				if err != nil {
					return err
				}
				if !hasSecret {
					return errors.New(linearMissingSecret)
				}
			}
			return nil
		}
	}
	if credentialsErr != nil {
		return credentialsErr
	}
	return errors.New(linearWebhookUnattendedMessage("", workspaceKnown))
}

// linearRefuseChannelServiceApp stops before anything is deployed when the
// deployment's app has no OAuth connection, in a terminal too: the runtime
// this transport deploys couldn't use it.
func linearRefuseChannelServiceApp(ctx context.Context, agentAuth *Client, deploymentID string) error {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, linearAppProvider)
	if err != nil {
		return fmt.Errorf("failed to check the Linear app before deploying: %w", err)
	}
	if app != nil && app.ConnectionID == "" {
		return userInput("%s", linearChannelServiceApp)
	}
	return nil
}

// linearWebhookStatus is where the channel's setup stands for the deployment,
// read without changing anything.
func linearWebhookStatus(ctx context.Context, client *Client, channel *linearChannel, deploymentID string, env Env) (channelStatus, error) {
	if !linearChannelNeedsApp(channel) {
		return channelNoApp, nil
	}
	agentAuth, err := agentAuth(client, env)
	if err != nil {
		return channelStatus{}, err
	}
	connection, err := linearLookupAppConnection(ctx, agentAuth, deploymentID)
	if err != nil {
		return channelStatus{}, err
	}
	return linearWebhookAppStatus(connection), nil
}

func linearWebhookAppStatus(connection *linearAppConnection) channelStatus {
	if connection == nil {
		return channelNeedsSetup("No Linear app is set up for this Agent Server yet.")
	}
	switch connection.grant.State {
	case AgentGrantMissing:
		return channelNeedsSetup("Agent Auth has no token for the Linear app yet.")
	case AgentGrantAuthorizationRequired:
		return channelNeedsSetup(linearLapsedGrant)
	case AgentGrantRevoked:
		return channelNeedsSetup(linearRevokedGrant)
	}
	if !connection.hasWebhookSecret() {
		return channelNeedsSetup("The Linear app is installed, but its webhook signing secret is not stored.")
	}
	if connection.grant.State == AgentGrantActive {
		return channelReady
	}
	return channelNeedsSetup(linearUnknownGrantWarning(connection.grant.Status))
}

// linearWebhookCheckCredentials reports whether Linear knows the app's client
// ID and secret. Linear has no API for that, but its token endpoint checks the
// client before the code, so a code that cannot exist gets an answer naming a
// wrong client or secret. Only such an answer fails: anything else, such as a
// network error or an answer Linear may change, says nothing, and deploy goes
// on.
func linearWebhookCheckCredentials(ctx context.Context, credentials linearAppCredentials) error {
	status, body, answered := linearTokenAnswer(ctx, credentials.clientID, credentials.clientSecret)
	if !answered {
		return nil
	}
	return linearWebhookCredentialsVerdict(status, body)
}

// linearWebhookCredentialsVerdict is what Linear's token endpoint says about a
// client ID and secret.
func linearWebhookCredentialsVerdict(status int, body string) error {
	switch linearTokenError(status, body) {
	case "invalid_secret":
		return fmt.Errorf("Linear refused %s: it is not the client secret of the app %s names. Copy it from the app's settings page and run `mda deploy` again.", linearClientSecretEnv, linearClientIDEnv)
	case "invalid_client":
		return fmt.Errorf("Linear knows no app with %s and %s. Copy both from the app's settings page and run `mda deploy` again.", linearClientIDEnv, linearClientSecretEnv)
	}
	return nil
}

// linearWebhookUnattendedMessage is what a deploy without a terminal says when
// it needs a new app. createURL is the page that creates it, when known.
func linearWebhookUnattendedMessage(createURL string, workspaceKnown bool) string {
	page := ""
	if createURL != "" {
		page = " at " + createURL
	}
	// Linear opens an unscoped link in the workspace the person last used,
	// where they may not be an admin.
	workspace := ""
	if !workspaceKnown {
		workspace = fmt.Sprintf(" Set %s to the workspace's URL key, as in https://linear.app/<key>/, so the link opens in that workspace.", linearWorkspaceEnv)
	}
	return fmt.Sprintf("This agent's Linear channel needs a Linear app, and without a terminal deploy cannot ask for it. Have an admin of the Linear workspace create one%s, or use an app the workspace has, then set %s, %s and %s in the shell or .env and run `mda deploy` again.%s", page, linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv, workspace)
}

func runLinearWebhookSetup(env linearWebhookSetupEnv, channel *linearChannel) error {
	if !linearChannelNeedsApp(channel) {
		return env.info(linearNoEvents)
	}
	current, err := env.appConnection()
	if err != nil {
		return err
	}
	kept, done, err := retryOrSkip(env, current, linearSkippedSetup,
		func(env linearWebhookSetupEnv, current *linearAppConnection) (bool, error) {
			return setUpLinearWebhookApp(env, channel, current)
		},
		func(env linearWebhookSetupEnv) (*linearAppConnection, error) { return env.appConnection() },
	)
	if err != nil || !done {
		return err
	}
	if err := env.success(fmt.Sprintf("Linear channel ready · the Linear app sends its events to %s", env.webhookURL())); err != nil {
		return err
	}
	if kept {
		return nil
	}
	// Said once, when the app is installed, rather than on every deploy.
	return env.info(fmt.Sprintf("Linear has no API to change an app, so later deploys keep it as it is now. If the channel's app name, description or icon change, or this Agent Server moves to another URL, change them on the app's settings page (%s).", linearSettingsPage(env.configuredWorkspaceKey())))
}

// setUpLinearWebhookApp installs the app, or finishes what an earlier setup
// left undone. It returns whether an app created earlier is kept.
func setUpLinearWebhookApp(env linearWebhookSetupEnv, channel *linearChannel, current *linearAppConnection) (bool, error) {
	if current == nil {
		return false, installNewLinearApp(env, channel)
	}
	connection := *current
	switch connection.grant.State {
	case AgentGrantActive:
		if err := storeMissingLinearSecret(env, connection); err != nil {
			return false, err
		}
	// The grant lapsed or was revoked: the app and its secret stay, and Agent
	// Auth gets the token again.
	case AgentGrantAuthorizationRequired, AgentGrantRevoked:
		reason := linearLapsedGrant
		if connection.grant.State == AgentGrantRevoked {
			reason = linearRevokedGrant
		}
		if err := env.warning(reason); err != nil {
			return false, err
		}
		if err := storeMissingLinearSecret(env, connection); err != nil {
			return false, err
		}
		if err := renewLinearAccess(env, connection.connectionID); err != nil {
			return false, err
		}
	// An install that did not finish: start again with fresh credentials.
	case AgentGrantMissing:
		if err := env.info("A previous Linear app setup did not finish; starting it again."); err != nil {
			return false, err
		}
		if err := removeLinearApp(env, connection); err != nil {
			return false, err
		}
		return false, installNewLinearApp(env, channel)
	// A status Agent Auth added after this CLI: warn, naming it, and keep
	// going without consent, so a harmless new status does not break deploys.
	default:
		if err := env.warning(linearUnknownGrantWarning(connection.grant.Status)); err != nil {
			return false, err
		}
		if err := storeMissingLinearSecret(env, connection); err != nil {
			return false, err
		}
	}
	return true, nil
}

// storeMissingLinearSecret stores the signing secret of an installed app, when
// an earlier setup did not store it. Only an earlier mda's connections can
// lack it.
func storeMissingLinearSecret(env linearWebhookSetupEnv, connection linearAppConnection) error {
	if connection.hasWebhookSecret() {
		return nil
	}
	secret, ok, err := env.webhookSecretFromEnv()
	if err != nil {
		return err
	}
	if !ok {
		if !env.interactive() {
			return errors.New(linearMissingSecret)
		}
		if secret, err = env.askWebhookSecret(); err != nil {
			return err
		}
	}
	return env.storeWebhookSecret(secret)
}

func installNewLinearApp(env linearWebhookSetupEnv, channel *linearChannel) error {
	credentials, err := newLinearAppCredentials(env, channel)
	if err != nil {
		return err
	}
	app, err := env.createApp(channel, credentials)
	if err != nil {
		return err
	}
	result := getFirstLinearToken(env, app.connectionID)
	if result != nil {
		// The next attempt asks for the credentials again, so leave nothing
		// behind that could hold wrong ones.
		if cleanup := removeLinearApp(env, app); cleanup != nil {
			if err := env.warning(fmt.Sprintf("Could not remove the Linear app's unfinished setup from Agent Auth (%v).", cleanup)); err != nil {
				return err
			}
		}
	}
	return result
}

// newLinearAppCredentials is a new app's credentials: from the env, or entered
// for an app the workspace has or one an admin creates from deploy's page.
func newLinearAppCredentials(env linearWebhookSetupEnv, channel *linearChannel) (linearAppCredentials, error) {
	fromEnv, err := env.credentialsFromEnv()
	if err != nil {
		return linearAppCredentials{}, err
	}
	if fromEnv != nil {
		return *fromEnv, confirmLinearWebhookAppSettings(env, channel)
	}
	if env.interactive() {
		source, err := env.chooseAppSource()
		if err != nil {
			return linearAppCredentials{}, err
		}
		if source == linearAppSourceExisting {
			settings := linearWebhookExistingAppSettings(channel, env.webhookURL(), env.configuredWorkspaceKey())
			if err := env.showExistingAppSettings(settings); err != nil {
				return linearAppCredentials{}, err
			}
			return env.askCredentials()
		}
	}
	workspace, err := env.workspaceKey()
	if err != nil {
		return linearAppCredentials{}, err
	}
	url, err := linearWebhookCreateAppURL(workspace, channel, env.webhookURL())
	if err != nil {
		return linearAppCredentials{}, err
	}
	if !env.interactive() {
		return linearAppCredentials{}, errors.New(linearWebhookUnattendedMessage(url, workspace != ""))
	}
	if err := env.openCreatePage(url); err != nil {
		return linearAppCredentials{}, err
	}
	return env.askCredentials()
}

// getFirstLinearToken has Agent Auth get a new app's first token with client
// credentials. The session completes as it starts: no one approves it.
func getFirstLinearToken(env linearWebhookSetupEnv, connectionID string) error {
	session, err := env.startInstall(connectionID)
	if err != nil {
		return fmt.Errorf("Agent Auth could not get the Linear app's token. Check that client credentials are turned on on the app's settings page in Linear: %w", err)
	}
	if session.Status != "completed" {
		return fmt.Errorf("Agent Auth did not get the Linear app's token: the install is `%s`, not `completed`.", session.Status)
	}
	return nil
}

// renewLinearAccess gets the agent's grant on the app back once it lapsed or
// was revoked. With client credentials Agent Auth gets a new token at once; an
// app an earlier mda set up needs a workspace admin to approve it again.
func renewLinearAccess(env linearWebhookSetupEnv, connectionID string) error {
	session, err := env.startInstall(connectionID)
	if err != nil {
		return err
	}
	if session.Status != "completed" {
		if actual, ok := linearRedirectURIOf(session.VerificationURL); ok && actual != env.redirectURI() {
			if err := confirmLinearRedirectURI(env, actual); err != nil {
				return err
			}
		}
		if err := env.openInstallPage(session.VerificationURL); err != nil {
			return err
		}
	}
	return pollOAuthSession(session.Status, func() (string, error) {
		return env.nextInstallStatus(session.ID)
	}, linearConsentMessages)
}

// confirmLinearWebhookAppSettings: an app from the env was made outside
// deploy, so it may not point at this deployment, and Linear has no API that
// says what it has set: list the settings, and in a terminal wait until they
// are set. "No" asks again, since Agent Auth gets no token without client
// credentials; closing the prompt stops setting up the channel.
func confirmLinearWebhookAppSettings(env linearWebhookSetupEnv, channel *linearChannel) error {
	settings := linearWebhookAppSettings(channel, env.webhookURL(), env.configuredWorkspaceKey())
	if err := env.warning(settings + " Linear can't tell deploy what the app has set, so check these before deploy installs the app."); err != nil {
		return err
	}
	if !env.interactive() {
		return nil
	}
	for {
		confirmed, err := env.confirmAppSettings()
		if err != nil || confirmed {
			return err
		}
		if err := env.info("Agent Auth can't get the app's token until client credentials are turned on. Turn them on, then answer Yes, or press Esc to stop setting up the Linear channel."); err != nil {
			return err
		}
	}
}

// confirmLinearRedirectURI: Agent Auth sends Linear a redirect URI the app may
// not list, for example after the Agent Auth URL changed: say so, and in a
// terminal wait until it is added. "No" asks again, since Linear refuses the
// approval until then; closing the prompt stops setting up the channel.
func confirmLinearRedirectURI(env linearWebhookSetupEnv, actual string) error {
	if err := env.warning(fmt.Sprintf("Agent Auth expects Linear to redirect to %s. Add it under Redirect URIs on the Linear app's settings page before approving the app again, or Linear answers \"Invalid redirect_uri\".", actual)); err != nil {
		return err
	}
	if !env.interactive() {
		return nil
	}
	for {
		confirmed, err := env.confirmRedirectURI(actual)
		if err != nil || confirmed {
			return err
		}
		if err := env.info(fmt.Sprintf("Linear refuses the approval until the app lists %s under Redirect URIs. Add it, then answer Yes, or press Esc to stop setting up the Linear channel.", actual)); err != nil {
			return err
		}
	}
}

// removeLinearApp deletes the deployment's app from Agent Auth. An earlier
// mda's connections need a workspace admin, so a refusal says who can delete
// them.
func removeLinearApp(env linearWebhookSetupEnv, connection linearAppConnection) error {
	if connection.store.appID != "" {
		return env.deleteApp(connection.store.appID)
	}
	var err error
	if connection.store.webhookSecretID != "" {
		err = env.deleteConnection(connection.store.webhookSecretID)
	}
	if err == nil {
		err = env.deleteConnection(connection.connectionID)
	}
	if err != nil && linearIsForbidden(err) {
		return errors.New(linearLegacyConnectionsMessage(env.deploymentID()))
	}
	return err
}

// linearRedirectURIOf is the redirect URI an authorize URL sends Linear's
// answer to.
func linearRedirectURIOf(verificationURL string) (string, bool) {
	parsed, err := url.Parse(verificationURL)
	if err != nil || parsed.Scheme == "" {
		return "", false
	}
	values, ok := parsed.Query()["redirect_uri"]
	if !ok || len(values) == 0 {
		return "", false
	}
	return values[0], true
}

// linearWebhookCreateAppURL is the page that creates the app, filled in from
// an app manifest so the admin only has to create it. The deployment serves
// the channel's icon next to its events route.
func linearWebhookCreateAppURL(workspace string, channel *linearChannel, webhookURL string) (string, error) {
	return linearCreateAppURL(workspace, channel, webhookURL, webhookURL,
		"the Linear webhook URL does not end in the channel's events path")
}

// linearWebhookExistingAppSettings is what an app the workspace already has
// must be set to, the same as a new app's page would fill in. Linear has no
// API to change an app, so an admin sets these on its settings page.
func linearWebhookExistingAppSettings(channel *linearChannel, webhookURL, workspace string) string {
	return linearWebhookAppSettings(channel, webhookURL, workspace) +
		" Then copy its client ID, client secret and webhook signing secret into the prompts below."
}

// linearWebhookAppSettings is the settings an app must have for this
// deployment, and what changing its webhook does.
func linearWebhookAppSettings(channel *linearChannel, webhookURL, workspace string) string {
	return fmt.Sprintf("Point your Linear app at this Agent Server on its settings page (%s):\n"+
		"\n  Client credentials: turn on\n"+
		"  Webhooks: turn on, URL %s\n"+
		"    events: %s\n"+
		"\nLinear sends an app's webhooks to one URL, so whatever received this app's "+
		"events stops receiving them.",
		linearSettingsPage(workspace), webhookURL, strings.Join(channel.resourceTypes, ", "))
}

// linearWebhookCredentialsEnv is the new app's credentials from the CLI-only
// env vars: all three, or none (nil).
func linearWebhookCredentialsEnv(env Env) (*linearAppCredentials, error) {
	clientID, hasID := overrideValue(linearClientIDEnv, env)
	clientSecret, hasSecret := overrideValue(linearClientSecretEnv, env)
	webhookSecret, hasWebhookSecret := overrideValue(linearWebhookSecretEnv, env)
	switch {
	case hasID && hasSecret && hasWebhookSecret:
		if problem := validateLinearSigningSecret(webhookSecret); problem != "" {
			return nil, errors.New(problem)
		}
		return &linearAppCredentials{clientID: clientID, clientSecret: clientSecret, webhookSecret: webhookSecret}, nil
	case !hasID && !hasSecret && !hasWebhookSecret:
		return nil, nil
	}
	return nil, fmt.Errorf("Set all of %s, %s and %s, or none of them.", linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv)
}

// linearInteractiveCredentialsEnv: in a terminal, a partial set of a new app's
// credentials fails, but the signing secret alone doesn't: it repairs an
// installed app, and a new app's other credentials are asked for.
func linearInteractiveCredentialsEnv(env Env) error {
	_, hasID := overrideValue(linearClientIDEnv, env)
	_, hasSecret := overrideValue(linearClientSecretEnv, env)
	if hasID || hasSecret {
		_, err := linearWebhookCredentialsEnv(env)
		return err
	}
	return nil
}

// linearSigningSecretEnv is the signing secret alone, for an installed app
// that is missing only that.
func linearSigningSecretEnv(env Env) (string, bool, error) {
	secret, ok := overrideValue(linearWebhookSecretEnv, env)
	if !ok {
		return "", false, nil
	}
	if problem := validateLinearSigningSecret(secret); problem != "" {
		return "", false, fmt.Errorf("%s is not valid: %s", linearWebhookSecretEnv, problem)
	}
	return secret, true, nil
}

// linearLookupAppConnection is the deployment's Linear app and the agent's
// grant on it: its Agent Auth app, or else the workspace connections an
// earlier mda set up. It returns nil when there is neither.
func linearLookupAppConnection(ctx context.Context, agentAuth *Client, deploymentID string) (*linearAppConnection, error) {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, linearAppProvider)
	if err != nil {
		return nil, err
	}
	found := linearAppConnection{}
	if app != nil {
		if app.ConnectionID == "" {
			return nil, userInput("%s", linearChannelServiceApp)
		}
		found.connectionID = app.ConnectionID
		found.store = linearAppStore{appID: app.ID}
	} else {
		listed, err := agentAuth.ListConnectionsRaw(ctx)
		if err != nil {
			return nil, err
		}
		connection, ok := findConnection(listed, linearAppSlugs.connection(deploymentID))
		if !ok {
			return nil, nil
		}
		found.connectionID = connection.ConnectionID
		if secret, ok := findConnection(listed, linearAppSlugs.secret(deploymentID, webhookSecretSuffix)); ok {
			found.store.webhookSecretID = secret.ConnectionID
		}
	}
	if found.grant, err = agentAuth.AgentOAuthGrant(ctx, found.connectionID, deploymentID); err != nil {
		return nil, err
	}
	return &found, nil
}

// linearWebhookLiveSetup is setup as deploy runs it. It lives for one setUp
// call, so it carries that call's context.
type linearWebhookLiveSetup struct {
	ctx        context.Context
	term       *Terminal
	agentAuth  *Client
	deployment string
	webhook    string
	redirect   string
	isTerminal bool
	env        Env
}

func (s *linearWebhookLiveSetup) interactive() bool { return s.isTerminal }

func (s *linearWebhookLiveSetup) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(s.term, "Linear app setup", "Linear", err)
}

func (s *linearWebhookLiveSetup) success(message string) error { return showSuccess(s.term, message) }

func (s *linearWebhookLiveSetup) info(message string) error { return showInfo(s.term, message) }

func (s *linearWebhookLiveSetup) warning(message string) error { return showWarning(s.term, message) }

func (s *linearWebhookLiveSetup) appConnection() (*linearAppConnection, error) {
	connection, err := linearLookupAppConnection(s.ctx, s.agentAuth, s.deployment)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the Linear app in Agent Auth: %w", err)
	}
	return connection, nil
}

func (s *linearWebhookLiveSetup) credentialsFromEnv() (*linearAppCredentials, error) {
	credentials, err := linearWebhookCredentialsEnv(s.env)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		logInfo(s.term.Stderr, linearEnvAppNotice())
	}
	return credentials, nil
}

func (s *linearWebhookLiveSetup) webhookSecretFromEnv() (string, bool, error) {
	secret, ok, err := linearSigningSecretEnv(s.env)
	if err != nil {
		return "", false, err
	}
	if ok {
		logInfo(s.term.Stderr, fmt.Sprintf("Using the Linear app's webhook signing secret from %s. Agent Auth keeps it, so you can remove %s afterwards.", linearWebhookSecretEnv, linearWebhookSecretEnv))
	}
	return secret, ok, nil
}

func (s *linearWebhookLiveSetup) workspaceKey() (string, error) {
	if key, ok := overrideValue(linearWorkspaceEnv, s.env); ok {
		return linearWorkspaceKey(key)
	}
	if !s.isTerminal {
		return "", nil
	}
	return askLinearWorkspace(s.term)
}

func (s *linearWebhookLiveSetup) configuredWorkspaceKey() string {
	return linearConfiguredWorkspaceKey(s.env)
}

func (s *linearWebhookLiveSetup) chooseAppSource() (linearAppSource, error) {
	return chooseLinearAppSource(s.term)
}

func (s *linearWebhookLiveSetup) showExistingAppSettings(settings string) error {
	logStepText(s.term.Stderr, settings)
	return nil
}

func (s *linearWebhookLiveSetup) openCreatePage(url string) error {
	showLinearCreatePage(s.term, url)
	return nil
}

func (s *linearWebhookLiveSetup) askCredentials() (linearAppCredentials, error) {
	clientID, err := askLinearClientID(s.term)
	if err != nil {
		return linearAppCredentials{}, err
	}
	clientSecret, err := askLinearClientSecret(s.term)
	if err != nil {
		return linearAppCredentials{}, err
	}
	webhookSecret, err := s.askWebhookSecret()
	if err != nil {
		return linearAppCredentials{}, err
	}
	return linearAppCredentials{clientID: clientID, clientSecret: clientSecret, webhookSecret: webhookSecret}, nil
}

func (s *linearWebhookLiveSetup) askWebhookSecret() (string, error) {
	return askLinearWebhookSecret(s.term)
}

func (s *linearWebhookLiveSetup) createApp(channel *linearChannel, credentials linearAppCredentials) (linearAppConnection, error) {
	app, err := s.agentAuth.BringLinearApp(s.ctx, s.deployment, linearAppSlugs.connection(s.deployment), credentials.existingApp(channel))
	if err != nil {
		return linearAppConnection{}, fmt.Errorf("failed to register the Linear app with Agent Auth: %w", err)
	}
	if app.ConnectionID == "" {
		// Left in Agent Auth, the app would hold the Linear app's client ID,
		// which the Channel Service transport sets up again.
		if cleanup := s.deleteApp(app.ID); cleanup != nil {
			if err := s.warning(fmt.Sprintf("Could not remove the Linear app Agent Auth stored without a connection (%v).", cleanup)); err != nil {
				return linearAppConnection{}, err
			}
		}
		return linearAppConnection{}, userInput("%s", linearNoConnection)
	}
	return linearAppConnection{
		connectionID: app.ConnectionID,
		store:        linearAppStore{appID: app.ID},
		grant:        AgentGrant{State: AgentGrantMissing},
	}, nil
}

func (s *linearWebhookLiveSetup) storeWebhookSecret(secret string) error {
	slug := linearAppSlugs.secret(s.deployment, webhookSecretSuffix)
	if _, err := s.agentAuth.CreateWorkspaceConnection(s.ctx, slug, OwnerAgent, &s.deployment, &secret); err != nil {
		return fmt.Errorf("failed to store the Linear webhook signing secret: %w", err)
	}
	return nil
}

func (s *linearWebhookLiveSetup) startInstall(connectionID string) (OAuthAuthorizationSession, error) {
	session, err := s.agentAuth.CreateAgentOAuthAuthorizationSession(s.ctx, connectionID, s.deployment)
	if err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to start the Linear app install: %w", err)
	}
	return session, nil
}

func (s *linearWebhookLiveSetup) confirmRedirectURI(string) (bool, error) {
	return confirmLinear(s.term, "Added it? Deploy opens the approval page next.", "redirect URI")
}

func (s *linearWebhookLiveSetup) confirmAppSettings() (bool, error) {
	return confirmLinear(s.term, "Set them? Deploy installs the app next.", "settings")
}

func (s *linearWebhookLiveSetup) openInstallPage(url string) error {
	if !s.isTerminal {
		// Whoever runs deploy, e.g. a coding agent, hands this link to a
		// Linear workspace admin.
		logStepText(s.term.Stderr, fmt.Sprintf("Approve the Linear app again: a Linear workspace admin opens this link and approves it. Deploy waits for it.\n%s", url))
		return nil
	}
	logStepText(s.term.Stderr, fmt.Sprintf("Approve the Linear app again in your browser: a Linear workspace admin approves it. If it does not open, visit:\n%s\nPress Ctrl-C to skip.", url))
	s.term.openBrowser(url)
	return nil
}

func (s *linearWebhookLiveSetup) nextInstallStatus(sessionID string) (string, error) {
	interrupt := InstallInterrupt(s.ctx)
	defer interrupt.Stop()
	session, err := waitForOAuthSession(s.ctx, s.agentAuth, sessionID, interrupt)
	return session.Status, err
}

func (s *linearWebhookLiveSetup) deleteApp(appID string) error {
	if _, err := s.agentAuth.DeleteAgentApp(s.ctx, appID, false); err != nil {
		return fmt.Errorf("failed to delete the Agent Server's Linear app from Agent Auth: %w", err)
	}
	return nil
}

func (s *linearWebhookLiveSetup) deleteConnection(connectionID string) error {
	_, err := s.agentAuth.DeleteConnection(s.ctx, connectionID)
	return err
}

func (s *linearWebhookLiveSetup) deploymentID() string { return s.deployment }

func (s *linearWebhookLiveSetup) webhookURL() string { return s.webhook }

func (s *linearWebhookLiveSetup) redirectURI() string { return s.redirect }
