package mda

// Port of crates/mda/src/deploy/linear_channel/channel_service.rs: Linear
// channel setup for the Channel Service transport, where Linear sends the
// app's webhooks to LangSmith's Channel Service, which delivers them to the
// Agent Server.
//
// The deployment owns a Linear app in Agent Auth. Deploy first stores it
// pending, with no credentials, so the app's ingress URL on the Channel
// Service exists before a workspace admin creates the app in Linear from a
// page deploy fills in, or points an app the workspace has at it. Linear has
// no API to change an app, so for an app the workspace has, deploy shows the
// URL to replace its webhook with, opens its settings page and waits until the
// admin has. The admin pastes back the app's client ID, client secret and
// webhook signing secret, which complete the app in Agent Auth. Agent Auth
// gets the app's first token with Linear's client-credentials grant, so no one
// approves an install, and records the Linear workspace the token belongs to
// as the app's installation. Deploy then subscribes the installation to the
// deployment's events path.
//
// An app set up for the webhook transport, on an OAuth connection or as an
// earlier mda's plain workspace connections, moves to the Channel Service once
// the revision that uses it is live. Setup first collects the Linear app's
// client ID, client secret and webhook signing secret, and checks the client
// ID and secret with Linear. Only then does it delete the earlier app and set
// the same Linear app up again as above.

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// linearEventsEndpoint is the Channel Service endpoint Linear sends the app's
// webhooks to, after the app's ingress URL.
const linearEventsEndpoint = "/events"

// linearCredentialNames is how Linear's verdict on a client ID and secret
// names them: as the env vars they came from, or as what was entered.
type linearCredentialNames struct{ id, secret string }

var (
	linearEnvCredentialNames     = linearCredentialNames{linearClientIDEnv, linearClientSecretEnv}
	linearEnteredCredentialNames = linearCredentialNames{"the client ID", "the client secret"}
)

const linearEarlierApp = "Moving this agent's Linear app to the Channel Service: deploy removes it from Agent Auth and stores it again, once its client ID and secret check out with Linear. The app itself stays in Linear, but Linear has no API to change an app's webhook: a Linear workspace admin points it at the app's new URL, which deploy shows next. The agent receives no Linear events until then."

const linearEarlierAppStatus = "The Linear app was set up for the webhook transport; the next deploy moves it to the Channel Service."

const linearEarlierAppNeedsDeploy = "This Agent Server's Linear app was set up for the webhook transport, which its running revision uses, so moving the app to the Channel Service now would stop its events. Run `mda deploy`: it moves the app once the revision that uses the Channel Service is live."

// What an admin copies from the settings page of an app the workspace has. A
// move takes every value before the earlier app goes, so nothing is asked
// after that.
const (
	linearExistingAppValues = "client ID and client secret"
	linearMovedAppValues    = "client ID, client secret and webhook signing secret"
)

func linearMoveNeedsAppMessage() string {
	return fmt.Sprintf("This Agent Server's Linear app was set up for the webhook transport. Deploy moves it to the Channel Service by storing it again, which needs its client ID, client secret and webhook signing secret, and without a terminal deploy cannot ask for them: run `mda deploy` in a terminal, or set %s, %s and %s in the shell or .env and run `mda deploy` again.", linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv)
}

const linearUnsetApp = "Until the Linear app sends its webhooks to the URL above, with client credentials on, this agent gets no Linear events and Agent Auth gets no token. Set them and save, then answer Yes, or press Esc to stop setting up the Linear channel."

func linearServiceUnattendedMessage() string {
	return fmt.Sprintf("This agent's Linear channel needs a Linear app, and without a terminal deploy cannot ask for it. Run `mda deploy` in a terminal once to create one from the page deploy fills in, or set %s, %s and %s in the shell or .env to the client ID, client secret and webhook signing secret of an app the Linear workspace has, and run `mda deploy` again.", linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv)
}

// linearServiceApp is the deployment's Linear app, as setup finds it.
type linearServiceApp struct {
	// earlier is whether the app sends its events straight to the Agent
	// Server: an Agent Auth app on an OAuth connection, or an earlier mda's
	// plain workspace connections. Setup replaces it. Otherwise it is the
	// deployment's Agent Auth app on the Channel Service.
	earlier bool
	// id and pending are the Agent Auth app on the Channel Service, pending
	// its credentials or active.
	id      string
	pending bool
	// clientID is an earlier app's Linear client ID, which only an Agent Auth
	// app knows; empty for an earlier mda's connections.
	clientID string
}

// linearServiceSetupEnv is everything setup does that touches the terminal,
// the network or Agent Auth, so the flow itself is testable.
type linearServiceSetupEnv interface {
	setupUI
	// app is the deployment's Linear app, or nil.
	app() (*linearServiceApp, error)
	// deleteEarlierApp deletes the deployment's app that sends its events
	// straight to the Agent Server.
	deleteEarlierApp() error
	// createPendingApp stores the deployment's Linear app, pending its
	// credentials.
	createPendingApp() (AgentAuthApp, error)
	// ingressURL is where Linear sends the app's webhooks; endpoints such as
	// /events follow it.
	ingressURL(appID string) (string, error)
	// credentialsFromEnv is the app's credentials from the CLI-only env vars,
	// when all are set; else nil.
	credentialsFromEnv() (*linearAppCredentials, error)
	// workspaceKey is the workspace's URL key, from linearWorkspaceEnv,
	// entered earlier, or asked for in a terminal; without any, "".
	workspaceKey() (string, error)
	// configuredWorkspaceKey is the workspace's URL key from
	// linearWorkspaceEnv or entered earlier, never asked for; "" when unknown.
	configuredWorkspaceKey() string
	// chooseAppSource asks whether to create a new app or use one the
	// workspace has.
	chooseAppSource() (linearAppSource, error)
	// showAppStep shows a step an admin takes on an app the workspace has.
	showAppStep(step string) error
	// openPage opens a Linear page in the browser.
	openPage(url string) error
	// openCreatePage shows and opens the page that creates the app, filled in.
	openCreatePage(url string) error
	askClientID() (string, error)
	askClientSecret() (string, error)
	askWebhookSecret() (string, error)
	// confirmAppSettings asks whether the app is set as deploy listed.
	confirmAppSettings() (bool, error)
	// checkClient asks Linear whether an entered client ID and secret belong
	// together, before anything changes.
	checkClient(clientID, clientSecret string) error
	// newRevisionLive is whether the running revision is the one deploy just
	// uploaded, the only one an app that sends its events straight to the
	// Agent Server may be replaced for.
	newRevisionLive() bool
	// completeApp stores the pending app's credentials.
	completeApp(appID string, channel *linearChannel, credentials linearAppCredentials) (AgentAuthApp, error)
	// startTokenSession starts the session that gets the app's token.
	startTokenSession(appID string) (OAuthAuthorizationSession, error)
	// installation is the Linear workspace the app is installed in, if any.
	installation(appID string) (string, bool, error)
	// subscribe sends the installation's events to deliveryURL.
	subscribe(appID, externalID string) error
	// deploymentID is the deployment the app belongs to.
	deploymentID() string
	// deliveryURL is where the Channel Service delivers the app's events: the
	// Agent Server's events path.
	deliveryURL() string
}

// linearServiceSetup runs Linear app setup against a live deployment.
// target.newRevisionLive says whether the running revision is the one deploy
// just uploaded, the only one an app that sends its events straight to the
// Agent Server may be moved for.
func linearServiceSetup(ctx context.Context, target *setupTarget, channel *linearChannel) error {
	agentAuth, err := agentAuth(target.client, target.env)
	if err != nil {
		return err
	}
	delivery, err := webhookURL(target.agentServerURL, channel.eventsPath)
	if err != nil {
		return err
	}
	return runLinearServiceSetup(&linearServiceLiveSetup{
		ctx:          ctx,
		term:         target.term,
		client:       target.client,
		agentAuth:    agentAuth,
		deployment:   target.deploymentID,
		delivery:     delivery,
		isTerminal:   isInteractive(target.term),
		revisionLive: target.newRevisionLive,
		env:          target.env,
	}, channel)
}

// linearServicePreflight checks, before anything is deployed, that setup will
// be able to finish. Malformed or incomplete CLI-only env vars always fail
// here, and so do another Linear app's client ID than the one they replace,
// and a client ID and secret Linear refuses. Without a terminal, an app
// without its credentials must get them from the env. interactive says whether
// setup can ask in a terminal; deploymentID is empty when there is no
// deployment yet.
func linearServicePreflight(ctx context.Context, client *Client, channel *linearChannel, deploymentID string, env Env, interactive bool) error {
	if !linearChannelNeedsApp(channel) {
		return nil
	}
	if key, ok := overrideValue(linearWorkspaceEnv, env); ok {
		if _, err := linearWorkspaceKey(key); err != nil {
			return userInput("%s is not valid: %v", linearWorkspaceEnv, err)
		}
	}
	app := func() (*linearServiceApp, error) {
		agentAuth, err := agentAuth(client, env)
		if err != nil {
			return nil, fmt.Errorf("failed to check the Linear app before deploying: %w", err)
		}
		found, err := linearServiceLookup(ctx, agentAuth, deploymentID)
		if err != nil {
			return nil, fmt.Errorf("failed to check the Linear app before deploying: %w", err)
		}
		return found, nil
	}
	credentials, err := linearServiceCredentialsEnv(env)
	if err != nil {
		return err
	}
	if credentials != nil {
		if deploymentID != "" {
			found, err := app()
			if err != nil {
				return err
			}
			if found != nil && found.earlier && found.clientID != "" {
				if err := linearSameApp(found.clientID, credentials.clientID); err != nil {
					return err
				}
			}
		}
		return linearServiceCheckClient(ctx, credentials.clientID, credentials.clientSecret, linearEnvCredentialNames)
	}
	if interactive {
		return nil
	}
	message := linearServiceUnattendedMessage()
	if deploymentID != "" {
		found, err := app()
		if err != nil {
			return err
		}
		switch {
		case found == nil:
		case found.earlier:
			message = linearMoveNeedsAppMessage()
		case !found.pending:
			return nil
		}
	}
	return userInput("%s", message)
}

// linearServiceStatus is where the channel's setup stands for the deployment,
// read without changing anything.
func linearServiceStatus(ctx context.Context, client *Client, channel *linearChannel, deploymentID string, env Env) (channelStatus, error) {
	if !linearChannelNeedsApp(channel) {
		return channelNoApp, nil
	}
	agentAuth, err := agentAuth(client, env)
	if err != nil {
		return channelStatus{}, err
	}
	return linearServiceAppStatus(ctx, agentAuth, channel, deploymentID)
}

// linearServiceAppStatus: only the app on the Channel Service, with its
// installation subscribed to the channel's events path, is ready. A
// subscription to another path, as after the channel is renamed, waits for the
// revision that serves the new one.
func linearServiceAppStatus(ctx context.Context, agentAuth *Client, channel *linearChannel, deploymentID string) (channelStatus, error) {
	app, err := linearServiceLookup(ctx, agentAuth, deploymentID)
	if err != nil {
		return channelStatus{}, err
	}
	switch {
	case app == nil:
		return channelNeedsSetup("No Linear app is set up for this Agent Server yet."), nil
	case app.earlier:
		return channelNeedsSetup(linearEarlierAppStatus), nil
	case app.pending:
		return channelNeedsSetup("The Linear app's client ID, client secret and webhook signing secret are not stored yet."), nil
	}
	externalID, ok, err := linearInstallation(ctx, agentAuth, app.id)
	if err != nil {
		return channelStatus{}, err
	}
	if !ok {
		return channelNeedsSetup("Agent Auth has no token for the Linear app yet."), nil
	}
	isSubscribed, err := subscribed(ctx, agentAuth, app.id, externalID, channel.eventsPath)
	if err != nil {
		return channelStatus{}, err
	}
	if !isSubscribed {
		return channelNeedsSetup(fmt.Sprintf("The Linear app's events are not sent to this Agent Server's %s yet.", channel.eventsPath)), nil
	}
	return channelReady, nil
}

// linearServiceCheckClient reports whether Linear knows the app's client ID
// and secret, which names name in errors. Linear has no API for that, but its
// token endpoint checks the client before the code, so a code that cannot
// exist gets an answer naming a wrong client or secret. Only such an answer
// fails: anything else, such as a network error or an answer Linear may
// change, says nothing, and deploy goes on.
func linearServiceCheckClient(ctx context.Context, clientID, clientSecret string, names linearCredentialNames) error {
	status, body, answered := linearTokenAnswer(ctx, clientID, clientSecret)
	if !answered {
		return nil
	}
	return linearServiceCredentialsVerdict(status, body, names)
}

// linearServiceCredentialsVerdict is what Linear's token endpoint says about a
// client ID and secret.
func linearServiceCredentialsVerdict(status int, body string, names linearCredentialNames) error {
	switch linearTokenError(status, body) {
	case "invalid_secret":
		return userInput("Linear refused %s: it is not the client secret of the app %s names. Copy it from the app's settings page.", names.secret, names.id)
	case "invalid_client":
		return userInput("Linear knows no app with %s and %s. Copy both from the app's settings page.", names.id, names.secret)
	}
	return nil
}

func runLinearServiceSetup(env linearServiceSetupEnv, channel *linearChannel) error {
	if !linearChannelNeedsApp(channel) {
		return env.info(linearNoEvents)
	}
	current, err := env.app()
	if err != nil {
		return err
	}
	// An earlier app is replaced only for the revision that uses the Channel
	// Service: the running revision of `mda channels setup` may still need it.
	if current != nil && current.earlier && !env.newRevisionLive() {
		return userInput("%s", linearEarlierAppNeedsDeploy)
	}
	hadCredentials := current != nil && !current.earlier && !current.pending
	// The values of the Linear app that replaces an earlier one, so that a
	// retry finding the new app pending sets up that same Linear app without
	// asking again.
	var replacedBy *linearAppCredentials
	webhook, done, err := retryOrSkip(env, current, linearSkippedSetup,
		func(env linearServiceSetupEnv, current *linearServiceApp) (linearWebhookOutcome, error) {
			return setUpLinearServiceApp(env, channel, current, &replacedBy)
		},
		func(env linearServiceSetupEnv) (*linearServiceApp, error) { return env.app() },
	)
	if err != nil || !done {
		return err
	}
	if webhook.confirmed {
		err = env.success(fmt.Sprintf("Linear channel ready · the Channel Service sends the Linear app's events to %s", env.deliveryURL()))
	} else {
		err = env.warning(fmt.Sprintf("The Linear app is set up, but no one confirmed where it sends its events: until a Linear workspace admin points its webhook at %s, they don't reach this Agent Server.", webhook.url))
	}
	if err != nil || hadCredentials {
		return err
	}
	// Said once, when the app gets its credentials, rather than on every
	// deploy.
	return env.info(fmt.Sprintf("Linear has no API to change an app, so later deploys keep it as it is now. If the channel's app name, description or icon change, change them on the app's settings page (%s).", linearSettingsPage(env.configuredWorkspaceKey())))
}

// setUpLinearServiceApp replaces an app that sends its events straight to the
// Agent Server, creates the app if there is none, completes it if it is
// pending, then subscribes its installation. Each step is skipped once done.
// replacedBy keeps the replacing Linear app's values for the attempts after
// the replacement.
func setUpLinearServiceApp(env linearServiceSetupEnv, channel *linearChannel, current *linearServiceApp, replacedBy **linearAppCredentials) (linearWebhookOutcome, error) {
	pendingID := ""
	earlier := current != nil && current.earlier
	switch {
	case current == nil, earlier:
	case current.pending:
		pendingID = current.id
	default:
		return linearWebhookOutcome{confirmed: true}, subscribeLinearInstallation(env, current.id)
	}
	// The rest needs the Linear app's credentials, so nothing is deleted or
	// created until it is known that they can be had.
	envCredentials, err := env.credentialsFromEnv()
	if err != nil {
		return linearWebhookOutcome{}, err
	}
	if envCredentials == nil && !env.interactive() {
		if earlier {
			return linearWebhookOutcome{}, userInput("%s", linearMoveNeedsAppMessage())
		}
		return linearWebhookOutcome{}, userInput("%s", linearServiceUnattendedMessage())
	}
	var known linearKnownApp
	switch {
	case earlier:
		// current.clientID is the replaced app's Linear client ID, when it
		// knows it.
		if known, err = replaceEarlierLinearApp(env, current.clientID, envCredentials, replacedBy); err != nil {
			return linearWebhookOutcome{}, err
		}
	case envCredentials != nil:
		known = linearKnownApp{kind: linearKnownFromEnv, credentials: *envCredentials}
	case *replacedBy != nil:
		known = linearKnownApp{kind: linearKnownReplacing, credentials: **replacedBy}
	}
	appID := pendingID
	if appID == "" {
		created, err := env.createPendingApp()
		if err != nil {
			return linearWebhookOutcome{}, err
		}
		appID = created.ID
	}
	webhook, err := installLinearServiceApp(env, channel, appID, known)
	if err != nil {
		return linearWebhookOutcome{}, err
	}
	return webhook, subscribeLinearInstallation(env, appID)
}

// linearWebhookOutcome is whether someone confirmed that the Linear app sends
// its webhooks where setup showed.
type linearWebhookOutcome struct {
	confirmed bool
	// url is the URL the Linear app must point at, when nobody confirmed it.
	url string
}

type linearKnownKind int

const (
	// linearKnownUnknown: nothing yet. An admin creates the app, or picks one
	// the workspace has.
	linearKnownUnknown linearKnownKind = iota
	// linearKnownReplacing: the Linear app that replaces an earlier one, every
	// value entered, and its client ID and secret checked, before the earlier
	// app went.
	linearKnownReplacing
	// linearKnownFromEnv: all of its values, from the env, which preflight
	// checked.
	linearKnownFromEnv
)

// linearKnownApp is what setup knows of the Linear app before it completes the
// pending app.
type linearKnownApp struct {
	kind        linearKnownKind
	credentials linearAppCredentials
}

// replaceEarlierLinearApp says what moving the app means, takes every value of
// the Linear app that replaces it, from the env or entered with its client ID
// and secret checked with Linear, checks that it is the same Linear app, then
// deletes the earlier one. A mistyped client ID or secret, or a stop at any
// prompt, leaves the earlier app in place. Only a workspace admin can delete
// an earlier mda's plain workspace connections, so a refusal says who can.
// replacedBy keeps the values for the attempts after the deletion.
func replaceEarlierLinearApp(env linearServiceSetupEnv, earlierClientID string, envCredentials *linearAppCredentials, replacedBy **linearAppCredentials) (linearKnownApp, error) {
	if err := env.warning(linearEarlierApp); err != nil {
		return linearKnownApp{}, err
	}
	// Only an Agent Auth app knows its Linear app's client ID.
	known := linearKnownApp{kind: linearKnownFromEnv}
	if envCredentials != nil {
		if earlierClientID != "" {
			if err := linearSameApp(earlierClientID, envCredentials.clientID); err != nil {
				return linearKnownApp{}, err
			}
		}
		known.credentials = *envCredentials
	} else {
		known.kind = linearKnownReplacing
		if err := openLinearSettingsPage(env, linearMovedAppValues); err != nil {
			return linearKnownApp{}, err
		}
		clientID, err := env.askClientID()
		if err != nil {
			return linearKnownApp{}, err
		}
		if earlierClientID != "" {
			if err := linearSameApp(earlierClientID, clientID); err != nil {
				return linearKnownApp{}, err
			}
		}
		clientSecret, err := env.askClientSecret()
		if err != nil {
			return linearKnownApp{}, err
		}
		if err := env.checkClient(clientID, clientSecret); err != nil {
			return linearKnownApp{}, err
		}
		webhookSecret, err := env.askWebhookSecret()
		if err != nil {
			return linearKnownApp{}, err
		}
		known.credentials = linearAppCredentials{clientID: clientID, clientSecret: clientSecret, webhookSecret: webhookSecret}
	}
	if err := env.deleteEarlierApp(); err != nil {
		if linearIsForbidden(err) {
			return linearKnownApp{}, errors.New(linearLegacyConnectionsMessage(env.deploymentID()))
		}
		return linearKnownApp{}, err
	}
	kept := known.credentials
	*replacedBy = &kept
	return known, nil
}

// linearSameApp refuses another Linear app's client ID than earlier, the
// replaced app's.
func linearSameApp(earlier, clientID string) error {
	if clientID == earlier {
		return nil
	}
	return userInput("This Agent Server's Linear app has the client ID %s, not %s. Moving it to the Channel Service keeps the same Linear app: use that app's client ID, client secret and webhook signing secret.", earlier, clientID)
}

// installLinearServiceApp has an admin create the Linear app, or point an app
// the workspace has at the app's ingress, then completes the pending app with
// its credentials. Entered credentials are checked with Linear before anything
// else.
func installLinearServiceApp(env linearServiceSetupEnv, channel *linearChannel, appID string, known linearKnownApp) (linearWebhookOutcome, error) {
	ingress, err := env.ingressURL(appID)
	if err != nil {
		return linearWebhookOutcome{}, err
	}
	webhookURL := ingress + linearEventsEndpoint
	credentials := known.credentials
	// Whoever entered the values set the app up from what deploy showed.
	confirmed := true
	switch known.kind {
	case linearKnownFromEnv:
		if confirmed, err = confirmLinearServiceAppSettings(env, channel, webhookURL); err != nil {
			return linearWebhookOutcome{}, err
		}
	case linearKnownReplacing:
		if err := pointLinearAppAtIngress(env, channel, webhookURL); err != nil {
			return linearWebhookOutcome{}, err
		}
	case linearKnownUnknown:
		if credentials, err = enterLinearServiceApp(env, channel, webhookURL); err != nil {
			return linearWebhookOutcome{}, err
		}
	}
	if _, err := env.completeApp(appID, channel, credentials); err != nil {
		return linearWebhookOutcome{}, fmt.Errorf("failed to store the Linear app's credentials in Agent Auth: %w", linearRefused(err))
	}
	if confirmed {
		return linearWebhookOutcome{confirmed: true}, nil
	}
	return linearWebhookOutcome{url: webhookURL}, nil
}

// enterLinearServiceApp has an admin create the app from the page deploy fills
// in, or pick one the workspace has and point it at webhookURL, and takes its
// values.
func enterLinearServiceApp(env linearServiceSetupEnv, channel *linearChannel, webhookURL string) (linearAppCredentials, error) {
	source, err := env.chooseAppSource()
	if err != nil {
		return linearAppCredentials{}, err
	}
	var credentials linearAppCredentials
	if source == linearAppSourceNew {
		workspace, err := env.workspaceKey()
		if err != nil {
			return linearAppCredentials{}, err
		}
		url, err := linearServiceCreateAppURL(workspace, channel, webhookURL, env.deliveryURL())
		if err != nil {
			return linearAppCredentials{}, err
		}
		if err := env.openCreatePage(url); err != nil {
			return linearAppCredentials{}, err
		}
		if credentials.clientID, credentials.clientSecret, err = askLinearClient(env); err != nil {
			return linearAppCredentials{}, err
		}
	} else {
		if err := openLinearSettingsPage(env, linearExistingAppValues); err != nil {
			return linearAppCredentials{}, err
		}
		if credentials.clientID, credentials.clientSecret, err = askLinearClient(env); err != nil {
			return linearAppCredentials{}, err
		}
		// The step turns the app's webhooks on, and Linear shows their
		// signing secret with them.
		if err := pointLinearAppAtIngress(env, channel, webhookURL); err != nil {
			return linearAppCredentials{}, err
		}
	}
	if credentials.webhookSecret, err = env.askWebhookSecret(); err != nil {
		return linearAppCredentials{}, err
	}
	return credentials, nil
}

// askLinearClient asks for the app's client ID and secret, and checks them
// with Linear.
func askLinearClient(env linearServiceSetupEnv) (clientID, clientSecret string, err error) {
	if clientID, err = env.askClientID(); err != nil {
		return "", "", err
	}
	if clientSecret, err = env.askClientSecret(); err != nil {
		return "", "", err
	}
	if err := env.checkClient(clientID, clientSecret); err != nil {
		return "", "", err
	}
	return clientID, clientSecret, nil
}

// openLinearSettingsPage opens the settings page of the app the workspace has,
// where an admin copies the app's values for the prompts that follow.
func openLinearSettingsPage(env linearServiceSetupEnv, values string) error {
	workspace, err := env.workspaceKey()
	if err != nil {
		return err
	}
	if err := env.showAppStep(fmt.Sprintf("Copy the Linear app's %s from its settings page (%s) into the prompts below. Deploy checks the client ID and secret with Linear, then shows where to point the app.", values, linearSettingsPage(workspace))); err != nil {
		return err
	}
	if workspace == "" {
		return nil
	}
	return env.openPage(linearAppsPage(workspace))
}

// pointLinearAppAtIngress has an admin point the app the workspace has at the
// app's ingress, and waits until they have.
func pointLinearAppAtIngress(env linearServiceSetupEnv, channel *linearChannel, webhookURL string) error {
	workspace, err := env.workspaceKey()
	if err != nil {
		return err
	}
	if err := env.showAppStep(linearServiceAppSettings(channel, webhookURL, workspace)); err != nil {
		return err
	}
	return waitForLinearAppSettings(env)
}

// waitForLinearAppSettings waits until someone confirms the app is set as
// deploy listed. "No" asks again, since the agent gets no events until it is;
// closing the prompt stops setting up the channel.
func waitForLinearAppSettings(env linearServiceSetupEnv) error {
	for {
		confirmed, err := env.confirmAppSettings()
		if err != nil || confirmed {
			return err
		}
		if err := env.info(linearUnsetApp); err != nil {
			return err
		}
	}
}

// subscribeLinearInstallation subscribes the app's installation, getting the
// app's first token when Agent Auth has none yet.
func subscribeLinearInstallation(env linearServiceSetupEnv, appID string) error {
	externalID, ok, err := env.installation(appID)
	if err != nil {
		return err
	}
	if !ok {
		if externalID, err = firstLinearInstallation(env, appID); err != nil {
			return err
		}
	}
	return env.subscribe(appID, externalID)
}

// firstLinearInstallation has Agent Auth get the app's first token, then reads
// the installation it records: the Linear workspace the token belongs to. With
// client credentials the session completes as it starts.
func firstLinearInstallation(env linearServiceSetupEnv, appID string) (string, error) {
	session, err := env.startTokenSession(appID)
	if err != nil {
		return "", fmt.Errorf("Agent Auth could not get the Linear app's token. Check that client credentials are turned on on the app's settings page in Linear: %w", err)
	}
	if session.Status != "completed" {
		return "", fmt.Errorf("Agent Auth did not get the Linear app's token: the session is `%s`, not `completed`.", session.Status)
	}
	externalID, ok, err := env.installation(appID)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", errors.New("Agent Auth got the Linear app's token but recorded no Linear workspace for it. Run `mda deploy` again.")
	}
	return externalID, nil
}

// confirmLinearServiceAppSettings: an app from the env was made outside
// deploy, so it may not point at the app's ingress, and Linear has no API that
// says what it has set: list the settings, and in a terminal wait until they
// are set. It returns whether someone confirmed them.
func confirmLinearServiceAppSettings(env linearServiceSetupEnv, channel *linearChannel, webhookURL string) (bool, error) {
	settings := linearServiceAppSettings(channel, webhookURL, env.configuredWorkspaceKey())
	if err := env.warning(settings + " Linear can't tell deploy what the app has set, so check these before deploy installs the app."); err != nil {
		return false, err
	}
	if !env.interactive() {
		return false, nil
	}
	if err := waitForLinearAppSettings(env); err != nil {
		return false, err
	}
	return true, nil
}

// linearRefused words Agent Auth's refusal of a Linear app another agent in
// the workspace has.
func linearRefused(err error) error {
	return refused(err, func(detail string) string {
		return fmt.Sprintf("Agent Auth refused the Linear app: %s. If another agent uses it, delete that agent's Linear channel with `mda delete`, or create a new Linear app.", detail)
	})
}

// linearServiceCreateAppURL is the page that creates the app, filled in from
// an app manifest so the admin only has to create it. Its webhook goes to
// webhookURL, the app's ingress. The deployment serves the channel's icon next
// to the events route the Channel Service delivers to, deliveryURL.
func linearServiceCreateAppURL(workspace string, channel *linearChannel, webhookURL, deliveryURL string) (string, error) {
	return linearCreateAppURL(workspace, channel, webhookURL, deliveryURL,
		"the Linear channel's events URL does not end in its events path")
}

// linearServiceAppSettings is what an app the workspace already has must be
// set to, the same as a new app's page would fill in, with the webhook URL to
// replace on its own line, and what changing it does. Linear has no API to
// change an app, so an admin sets these on its settings page.
func linearServiceAppSettings(channel *linearChannel, webhookURL, workspace string) string {
	return fmt.Sprintf("Point the Linear app at this agent on its settings page (%s):\n"+
		"\n  Webhooks: turn on (or enable delivery again, if Linear disabled it), and replace the URL with\n"+
		"    %s\n"+
		"  Webhook events: %s\n"+
		"  Client credentials: turn on\n"+
		"\nLinear sends an app's webhooks to one URL, so whatever received this app's "+
		"events stops receiving them.",
		linearSettingsPage(workspace), webhookURL, strings.Join(channel.resourceTypes, ", "))
}

// linearServiceCredentialsEnv is the app's credentials from the CLI-only env
// vars: all three, or none (nil).
func linearServiceCredentialsEnv(env Env) (*linearAppCredentials, error) {
	clientID, hasID := overrideValue(linearClientIDEnv, env)
	clientSecret, hasSecret := overrideValue(linearClientSecretEnv, env)
	webhookSecret, hasWebhookSecret := overrideValue(linearWebhookSecretEnv, env)
	switch {
	case hasID && hasSecret && hasWebhookSecret:
		if problem := validateLinearSigningSecret(webhookSecret); problem != "" {
			return nil, userInput("%s is not valid: %s", linearWebhookSecretEnv, problem)
		}
		return &linearAppCredentials{clientID: clientID, clientSecret: clientSecret, webhookSecret: webhookSecret}, nil
	case !hasID && !hasSecret && !hasWebhookSecret:
		return nil, nil
	}
	return nil, userInput("Set all of %s, %s and %s, or none of them.", linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv)
}

// linearServiceLookup is the deployment's Linear app: its Agent Auth app, or
// the plain workspace connections an earlier mda set up for it. It returns nil
// when there is neither.
func linearServiceLookup(ctx context.Context, agentAuth *Client, deploymentID string) (*linearServiceApp, error) {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, linearAppProvider)
	if err != nil {
		return nil, err
	}
	if app != nil {
		// An app that sends its events straight to the Agent Server holds the
		// agent's token on an OAuth connection; on the Channel Service, the
		// app's installation holds it.
		if app.ConnectionID != "" {
			return &linearServiceApp{earlier: true, clientID: app.AppID}, nil
		}
		return &linearServiceApp{id: app.ID, pending: app.IsPending()}, nil
	}
	listed, err := agentAuth.ListConnectionsRaw(ctx)
	if err != nil {
		return nil, err
	}
	for _, slug := range []string{
		linearAppSlugs.connection(deploymentID),
		linearAppSlugs.secret(deploymentID, webhookSecretSuffix),
	} {
		if _, ok := findConnection(listed, slug); ok {
			return &linearServiceApp{earlier: true}, nil
		}
	}
	return nil, nil
}

// linearInstallation is the Linear workspace the app is installed in.
func linearInstallation(ctx context.Context, agentAuth *Client, appID string) (string, bool, error) {
	workspaces, err := installations(ctx, agentAuth, appID)
	if err != nil || len(workspaces) == 0 {
		return "", false, err
	}
	return workspaces[0], true, nil
}

// linearServiceLiveSetup is setup as deploy runs it. It lives for one setUp
// call, so it carries that call's context.
type linearServiceLiveSetup struct {
	ctx          context.Context
	term         *Terminal
	client       *Client
	agentAuth    *Client
	deployment   string
	delivery     string
	isTerminal   bool
	revisionLive bool
	// workspace is the workspace key entered in this setup, so it is asked
	// for once.
	workspace string
	env       Env
}

func (s *linearServiceLiveSetup) interactive() bool { return s.isTerminal }

func (s *linearServiceLiveSetup) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(s.term, "Linear app setup", "Linear", err)
}

func (s *linearServiceLiveSetup) success(message string) error { return showSuccess(s.term, message) }

func (s *linearServiceLiveSetup) info(message string) error { return showInfo(s.term, message) }

func (s *linearServiceLiveSetup) warning(message string) error { return showWarning(s.term, message) }

func (s *linearServiceLiveSetup) app() (*linearServiceApp, error) {
	app, err := linearServiceLookup(s.ctx, s.agentAuth, s.deployment)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the Linear app in Agent Auth: %w", err)
	}
	return app, nil
}

func (s *linearServiceLiveSetup) deleteEarlierApp() error {
	earlier, err := findLinearTeardown(s.ctx, s.agentAuth, s.deployment)
	if err != nil || earlier == nil {
		return err
	}
	if _, err := tearDownChannels(s.ctx, s.client, s.env, earlier); err != nil {
		return fmt.Errorf("failed to delete the Agent Server's Linear app from Agent Auth: %w", err)
	}
	return nil
}

func (s *linearServiceLiveSetup) createPendingApp() (AgentAuthApp, error) {
	app, err := s.agentAuth.CreatePendingAgentApp(s.ctx, PendingAgentApp{
		Provider:    linearAppProvider,
		DisplayName: linearAppDisplayName,
		OwnerID:     s.deployment,
		Slug:        linearAppSlugs.connection(s.deployment),
	})
	if err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to register the Linear app with Agent Auth: %w", err)
	}
	return app, nil
}

func (s *linearServiceLiveSetup) ingressURL(appID string) (string, error) {
	return appIngressURL(s.ctx, s.agentAuth, s.env, linearAppProvider, linearAppDisplayName, appID)
}

func (s *linearServiceLiveSetup) credentialsFromEnv() (*linearAppCredentials, error) {
	credentials, err := linearServiceCredentialsEnv(s.env)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		logInfo(s.term.Stderr, linearEnvAppNotice())
	}
	return credentials, nil
}

func (s *linearServiceLiveSetup) workspaceKey() (string, error) {
	if s.workspace != "" {
		return s.workspace, nil
	}
	if key, ok := overrideValue(linearWorkspaceEnv, s.env); ok {
		return linearWorkspaceKey(key)
	}
	if !s.isTerminal {
		return "", nil
	}
	key, err := askLinearWorkspace(s.term)
	if err != nil {
		return "", err
	}
	s.workspace = key
	return key, nil
}

func (s *linearServiceLiveSetup) configuredWorkspaceKey() string {
	if key := linearConfiguredWorkspaceKey(s.env); key != "" {
		return key
	}
	return s.workspace
}

func (s *linearServiceLiveSetup) chooseAppSource() (linearAppSource, error) {
	return chooseLinearAppSource(s.term)
}

func (s *linearServiceLiveSetup) showAppStep(step string) error {
	logStepText(s.term.Stderr, step)
	return nil
}

func (s *linearServiceLiveSetup) openPage(url string) error {
	s.term.openBrowser(url)
	return nil
}

func (s *linearServiceLiveSetup) openCreatePage(url string) error {
	showLinearCreatePage(s.term, url)
	return nil
}

func (s *linearServiceLiveSetup) askClientID() (string, error) { return askLinearClientID(s.term) }

func (s *linearServiceLiveSetup) askClientSecret() (string, error) {
	return askLinearClientSecret(s.term)
}

func (s *linearServiceLiveSetup) askWebhookSecret() (string, error) {
	return askLinearWebhookSecret(s.term)
}

func (s *linearServiceLiveSetup) confirmAppSettings() (bool, error) {
	return confirmLinear(s.term, "Saved these settings on the app's page? Deploy installs the app next.", "settings")
}

func (s *linearServiceLiveSetup) checkClient(clientID, clientSecret string) error {
	return linearServiceCheckClient(s.ctx, clientID, clientSecret, linearEnteredCredentialNames)
}

func (s *linearServiceLiveSetup) newRevisionLive() bool { return s.revisionLive }

func (s *linearServiceLiveSetup) completeApp(appID string, channel *linearChannel, credentials linearAppCredentials) (AgentAuthApp, error) {
	return s.agentAuth.CompleteLinearApp(s.ctx, appID, credentials.existingApp(channel))
}

func (s *linearServiceLiveSetup) startTokenSession(appID string) (OAuthAuthorizationSession, error) {
	return s.agentAuth.StartLinearAppSession(s.ctx, appID, s.deployment)
}

func (s *linearServiceLiveSetup) installation(appID string) (string, bool, error) {
	externalID, ok, err := linearInstallation(s.ctx, s.agentAuth, appID)
	if err != nil {
		return "", false, fmt.Errorf("failed to read the Linear app's workspace from Agent Auth: %w", err)
	}
	return externalID, ok, nil
}

func (s *linearServiceLiveSetup) subscribe(appID, externalID string) error {
	if err := subscribe(s.ctx, s.agentAuth, appID, externalID, s.delivery); err != nil {
		return fmt.Errorf("failed to send the Linear app's events to this Agent Server: %w", err)
	}
	return nil
}

func (s *linearServiceLiveSetup) deploymentID() string { return s.deployment }

func (s *linearServiceLiveSetup) deliveryURL() string { return s.delivery }
