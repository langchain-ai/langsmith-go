package mda

// Port of crates/mda/src/deploy/github_channel/mod.rs: GitHub channel setup on
// the Channel Service during `mda deploy`.
//
// The deployment owns a GitHub App in Agent Auth with no connection: each
// installation keeps its own token. The App's webhook points at the Channel
// Service's ingress for the App, which checks GitHub's signature and delivers
// each event to the deployment through a subscription per installation.
//
// Setup runs once the deployment is live, because the subscriptions point at
// the Agent Server URL:
//
//  1. Without an App, create one from a manifest (Agent Auth stores it
//     pending, deploy sets its webhook to the ingress URL, and Agent Auth's
//     page has GitHub create and install it), or bring one by its ID, key and
//     webhook secret.
//  2. Say what the App or its installations lack on GitHub, record every
//     active installation with a token limited to the channel's permissions
//     it grants, then subscribe each one.
//  3. Point the App's webhook at the ingress URL, asking first when it points
//     somewhere other than this deployment.
//
// `mda delete` removes the App from Agent Auth through the shared teardown.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	githubServiceDisplayName         = "GitHub App"
	githubServiceInstallPollInterval = 3 * time.Second
	githubServiceInstallWaitLimit    = 30 * time.Minute

	githubServiceNoHandlers = "The GitHub channel handles no events yet, so no GitHub App is set up. Add handlers with `channels.github({ onEvent: { ... } })` and deploy again."

	githubServiceSkippedSetup = "Continuing without the GitHub channel. The Agent Server is live, but it receives no GitHub events until you run `mda deploy` again and finish setting up the GitHub App."

	githubServiceOwnerRequired = "This agent's GitHub channel needs a GitHub App, and without a terminal deploy cannot ask for it. Set MDA_GITHUB_APP_OWNER in the shell or .env to the GitHub organization that should own a new App, or to @me for the personal account of whoever creates it. To use an existing App, set MDA_GITHUB_APP_ID, MDA_GITHUB_APP_PRIVATE_KEY_FILE and MDA_GITHUB_WEBHOOK_SECRET instead. Then run `mda deploy` again."

	// githubServiceNewOrCurrentSecret: deploy sets the secret on GitHub when
	// it points the webhook at ingress.
	githubServiceNewOrCurrentSecret = "The App's webhook secret: its current one or a new one. Deploy sets it on GitHub with the webhook."

	githubServiceMoveNeedsDeploy = "This Agent Server's GitHub App was set up for the webhook transport, which its running revision uses, so moving the App to the Channel Service now would stop its events. Run `mda deploy`: it moves the App once the revision that uses the Channel Service is live."

	githubServiceMoveNeedsApp = "This Agent Server's GitHub App was set up for the webhook transport. Deploy moves it to the Channel Service by storing it again, and without a terminal it needs the App's ID, private key and webhook secret: set MDA_GITHUB_APP_ID, MDA_GITHUB_APP_PRIVATE_KEY_FILE and MDA_GITHUB_WEBHOOK_SECRET in the shell or .env, then run `mda deploy` again."
)

// githubServiceChannel is the Channel Service transport's channel: the App's
// webhook calls the Channel Service's ingress.
type githubServiceChannel struct{ channel *githubChannel }

var _ providerChannel = (*githubServiceChannel)(nil)

// newGitHubServiceChannel is the provider channel of a GitHub channel whose
// transport is the Channel Service.
func newGitHubServiceChannel(channel *githubChannel) *githubServiceChannel {
	return &githubServiceChannel{channel: channel}
}

// githubServiceSetupEnv is everything setup does that touches the terminal,
// the network or Agent Auth, so the flow itself is testable.
type githubServiceSetupEnv interface {
	setupUI
	// app is the deployment's GitHub App in Agent Auth, or nil.
	app() (*AgentAuthApp, error)
	// appSourceFromEnv is what the env vars say; false when nothing.
	appSourceFromEnv() (githubAppSource, bool)
	chooseAppSource() (githubAppSource, error)
	// chooseOwner is where a new App is created: the env var, else asked.
	chooseOwner() (githubAppOwner, error)
	// createApp stores a new App, pending, with the session that creates and
	// installs it.
	createApp(channel *githubChannel, owner githubAppOwner) (AgentAuthApp, OAuthAuthorizationSession, error)
	// resumeCreation starts a session that creates the pending App app.
	resumeCreation(app AgentAuthApp, owner githubAppOwner) (OAuthAuthorizationSession, error)
	// appInputs is the App the user brings: from the env vars, else asked.
	// Nothing is stored yet.
	appInputs() (githubExistingAppEnv, error)
	// storeApp stores the App the user brings.
	storeApp(app githubExistingAppEnv) (AgentAuthApp, error)
	// deleteApp deletes the App from Agent Auth. It stays installed on GitHub.
	deleteApp(appID string) error
	// ingressURL is the Channel Service's ingress URL for the App.
	ingressURL(appID string) (string, error)
	// setWebhook points the App's webhook at url. A pending App only records
	// it, for the manifest GitHub creates the App from.
	setWebhook(appID, url string) error
	openSetupPage(url string) error
	nextSession(sessionID string) (OAuthAuthorizationSession, error)
	// report is the App as GitHub reports it.
	report(appID string) GitHubSyncOutcome
	confirmWebhookReplace(current, ingress string) (bool, error)
	// recordedInstallations are the GitHub installation IDs Agent Auth has
	// recorded for the App.
	recordedInstallations(appID string) ([]string, error)
	// tokenScopes are the scopes the App's provider providerID lets tokens
	// have, sorted.
	tokenScopes(providerID string) ([]string, error)
	// setTokenScopes limits the tokens the App's provider providerID mints to
	// scopes.
	setTokenScopes(providerID string, scopes []string) error
	// recordInstallation records the App's installation installationID, with
	// a token limited to scopes.
	recordInstallation(appID string, installationID uint64, scopes []string) (OAuthAuthorizationSession, error)
	// subscribe sends the installation's events to webhookURL.
	subscribe(appID, externalID string) error
	openInstallPage(url string) error
	wait(duration time.Duration) waitTick
	// webhookURL is where this deployment receives the App's events: the
	// subscriptions' URL, and where the webhook transport pointed the App
	// itself.
	webhookURL() string
	// newRevisionLive is whether the running revision is the one deploy just
	// uploaded, the only one an App on a connection may be moved for.
	newRevisionLive() bool
	// installation is the GitHub installation MDA_GITHUB_APP_INSTALLATION_ID
	// names, "" when unset.
	installation() string
}

func (c *githubServiceChannel) kind() ChannelKind { return ChannelGitHub }

func (c *githubServiceChannel) status(ctx context.Context, client *Client, deploymentID string, env Env) (channelStatus, error) {
	if len(c.channel.handled) == 0 {
		return channelNoApp, nil
	}
	agentAuth, err := agentAuth(client, env)
	if err != nil {
		return channelStatus{}, err
	}
	app, err := deploymentApp(ctx, agentAuth, deploymentID, githubAppProvider)
	if err != nil {
		return channelStatus{}, err
	}
	switch {
	case app == nil:
		return channelNeedsSetup("No GitHub App is set up for this Agent Server yet."), nil
	case app.IsPending():
		return channelNeedsSetup("GitHub has not created this agent's App yet."), nil
	case app.ConnectionID != "":
		return channelNeedsSetup("The GitHub App was set up for the webhook transport; the next deploy moves it to the Channel Service."), nil
	}
	installed, err := installations(ctx, agentAuth, app.ID)
	if err != nil {
		return channelStatus{}, err
	}
	if len(installed) == 0 {
		return channelNeedsSetup("The GitHub App is not installed anywhere yet."), nil
	}
	for _, externalID := range installed {
		isSubscribed, err := subscribed(ctx, agentAuth, app.ID, externalID, c.channel.eventsPath)
		if err != nil {
			return channelStatus{}, err
		}
		if !isSubscribed {
			return channelNeedsSetup("The GitHub App's events are not sent to this Agent Server yet."), nil
		}
	}
	return channelReady, nil
}

func (c *githubServiceChannel) preflight(ctx context.Context, target *preflightTarget) error {
	// Malformed CLI-only env vars fail even when they aren't needed.
	env, err := readGitHubAppEnv(target.env)
	if err != nil {
		return err
	}
	if len(c.channel.handled) == 0 || (target.interactive && env.existing == nil) {
		return nil
	}
	var app *AgentAuthApp
	if target.deploymentID != "" {
		agentAuth, err := agentAuth(target.client, target.env)
		if err != nil {
			return err
		}
		if app, err = deploymentApp(ctx, agentAuth, target.deploymentID, githubAppProvider); err != nil {
			return fmt.Errorf("failed to check the GitHub App before deploying: %w", err)
		}
	}
	// Moving an App off its connection stores it again, which needs its key;
	// fail before the upload rather than after the new revision is live.
	switch {
	case app != nil && app.ConnectionID != "":
		if env.existing == nil {
			return userInput("%s", githubServiceMoveNeedsApp)
		}
		return githubServiceSameApp(*app, env.existing.appID)
	case env.existing != nil:
		return nil
	// An App GitHub created only needs its webhook and subscriptions.
	case app != nil && !app.IsPending():
		return nil
	case env.owner != nil:
		return nil
	}
	return userInput("%s", githubServiceOwnerRequired)
}

func (c *githubServiceChannel) setUp(ctx context.Context, target *setupTarget) error {
	appEnv, err := readGitHubAppEnv(target.env)
	if err != nil {
		return err
	}
	installation, err := githubWebhookInstallationIDFromEnv(target.env)
	if err != nil {
		return err
	}
	agentAuth, err := agentAuth(target.client, target.env)
	if err != nil {
		return err
	}
	delivery, err := webhookURL(target.agentServerURL, c.channel.eventsPath)
	if err != nil {
		return err
	}
	return runGitHubServiceSetup(&githubServiceLiveSetup{
		ctx:            ctx,
		term:           target.term,
		agentAuth:      agentAuth,
		deploymentID:   target.deploymentID,
		agentServerURL: target.agentServerURL,
		delivery:       delivery,
		projectRoot:    target.projectRoot,
		isTerminal:     isInteractive(target.term),
		env:            target.env,
		appEnv:         appEnv,
		revisionLive:   target.newRevisionLive,
		repositories:   len(c.channel.repositories) > 0,
		installationID: installation,
	}, c.channel)
}

func runGitHubServiceSetup(env githubServiceSetupEnv, channel *githubChannel) error {
	if len(channel.handled) == 0 {
		return env.info(githubServiceNoHandlers)
	}
	current, err := env.app()
	if err != nil {
		return err
	}
	// The running revision of `mda channels setup` may still read the App's
	// connection and webhook secret, which the move deletes.
	if current != nil && current.ConnectionID != "" && !env.newRevisionLive() {
		return userInput("%s", githubServiceMoveNeedsDeploy)
	}
	_, done, err := retryOrSkip(env, current, githubServiceSkippedSetup,
		func(env githubServiceSetupEnv, current *AgentAuthApp) (struct{}, error) {
			return struct{}{}, setUpGitHubServiceApp(env, channel, current)
		},
		func(env githubServiceSetupEnv) (*AgentAuthApp, error) { return env.app() },
	)
	if err != nil || !done {
		return err
	}
	return env.success(fmt.Sprintf("GitHub channel ready · the Channel Service sends the GitHub App's events to %s", env.webhookURL()))
}

// setUpGitHubServiceApp creates or brings the App if there is none, finishes
// creating it if it is pending, then subscribes every installation and points
// its webhook at ingress. Each step is skipped once done.
func setUpGitHubServiceApp(env githubServiceSetupEnv, channel *githubChannel, current *AgentAuthApp) error {
	var app AgentAuthApp
	var err error
	switch {
	case current != nil && current.ConnectionID != "":
		if app, err = githubServiceMoveOffConnection(env, *current); err != nil {
			return err
		}
	case current != nil && current.IsPending():
		owner, err := env.chooseOwner()
		if err != nil {
			return err
		}
		session, err := env.resumeCreation(*current, owner)
		if err != nil {
			return err
		}
		if app, err = githubServiceCreate(env, *current, session); err != nil {
			return err
		}
	case current != nil:
		app = *current
	default:
		source, err := githubServiceChooseAppSource(env)
		if err != nil {
			return err
		}
		if source == githubAppSourceNew {
			// The owner is chosen first, so a missing owner leaves no App.
			owner, err := env.chooseOwner()
			if err != nil {
				return err
			}
			pending, session, err := env.createApp(channel, owner)
			if err != nil {
				return err
			}
			if app, err = githubServiceCreate(env, pending, session); err != nil {
				return err
			}
		} else {
			inputs, err := env.appInputs()
			if err != nil {
				return err
			}
			if app, err = env.storeApp(inputs); err != nil {
				return err
			}
		}
	}
	status, err := githubServiceReport(env, app.ID)
	if err != nil {
		return err
	}
	only := env.installation()
	if only != "" {
		if status, err = githubServiceOnlyInstallation(status, only, channel); err != nil {
			return err
		}
	}
	if len(githubServiceActiveInstallations(status)) == 0 {
		if status, err = githubServiceWaitForInstallation(env, app.ID, status); err != nil {
			return err
		}
	}
	if err := githubServiceShowReport(env, channel, status); err != nil {
		return err
	}
	if err := githubServiceRecordInstallations(env, channel, app, status); err != nil {
		return err
	}
	recorded, err := env.recordedInstallations(app.ID)
	if err != nil {
		return err
	}
	if only != "" {
		// Agent Auth may still hold other installations from an earlier deploy;
		// only the named one is subscribed.
		if !slices.Contains(recorded, only) {
			return fmt.Errorf("Agent Auth has no record of GitHub App installation %s after recording it", only)
		}
		recorded = []string{only}
	}
	for _, externalID := range recorded {
		if err := env.subscribe(app.ID, externalID); err != nil {
			return err
		}
	}
	// Last, so events reach ingress only once every installation routes them
	// to this Agent Server.
	ingress, err := env.ingressURL(app.ID)
	if err != nil {
		return err
	}
	return githubServicePointWebhook(env, app.ID, status, githubServiceEventsURL(ingress))
}

// githubServiceChooseAppSource is where a deployment without an App gets one:
// what the env says, else asked in a terminal.
func githubServiceChooseAppSource(env githubServiceSetupEnv) (githubAppSource, error) {
	if source, ok := env.appSourceFromEnv(); ok {
		return source, nil
	}
	if env.interactive() {
		return env.chooseAppSource()
	}
	return 0, userInput("%s", githubServiceOwnerRequired)
}

// githubServiceMoveOffConnection moves an App set up for the webhook
// transport, which keeps its token on a connection. Deploy deletes it from
// Agent Auth, which leaves it installed on GitHub, and stores it again by its
// ID, key and webhook secret, so each installation keeps its own token.
func githubServiceMoveOffConnection(env githubServiceSetupEnv, app AgentAuthApp) (AgentAuthApp, error) {
	if source, ok := env.appSourceFromEnv(); !env.interactive() && (!ok || source != githubAppSourceExisting) {
		return AgentAuthApp{}, userInput("%s", githubServiceMoveNeedsApp)
	}
	if err := env.info("Moving this agent's GitHub App to the Channel Service: deploy removes it from Agent Auth and stores it again, with its token on each installation. The App stays installed on GitHub."); err != nil {
		return AgentAuthApp{}, err
	}
	// Everything the new app needs is collected before the old one is deleted.
	inputs, err := env.appInputs()
	if err != nil {
		return AgentAuthApp{}, err
	}
	if err := githubServiceSameApp(app, inputs.appID); err != nil {
		return AgentAuthApp{}, err
	}
	if err := env.deleteApp(app.ID); err != nil {
		return AgentAuthApp{}, err
	}
	return env.storeApp(inputs)
}

// githubServiceSameApp refuses another App than the one the agent has, before
// anything changes.
func githubServiceSameApp(app AgentAuthApp, entered string) error {
	if current := app.AppID; current != "" && current != entered {
		return userInput("This agent's GitHub App is %s, not %s. Enter the ID, private key and webhook secret of App %s.", current, entered, current)
	}
	return nil
}

// githubServiceEventsURL: GitHub sends the App's webhooks to its ingress URL's
// `/events`.
func githubServiceEventsURL(ingress string) string {
	return ingress + "/events"
}

// githubServiceCreate sets the pending App's webhook to its events URL, so the
// manifest GitHub creates it from points there, then has the user create and
// install it. It returns the App GitHub created.
func githubServiceCreate(env githubServiceSetupEnv, app AgentAuthApp, session OAuthAuthorizationSession) (AgentAuthApp, error) {
	ingress, err := env.ingressURL(app.ID)
	if err != nil {
		return AgentAuthApp{}, err
	}
	if err := env.setWebhook(app.ID, githubServiceEventsURL(ingress)); err != nil {
		return AgentAuthApp{}, err
	}
	if session.Status != "completed" {
		if err := env.openSetupPage(session.VerificationURL); err != nil {
			return AgentAuthApp{}, err
		}
		if err := githubServiceFollowSession(env, session); err != nil {
			return AgentAuthApp{}, err
		}
	}
	if err := env.success("GitHub created and installed the App for this agent."); err != nil {
		return AgentAuthApp{}, err
	}
	created, err := env.app()
	if err != nil {
		return AgentAuthApp{}, err
	}
	if created == nil || created.IsPending() {
		return AgentAuthApp{}, errors.New("Agent Auth does not have the GitHub App GitHub created. Run `mda deploy` again.")
	}
	return *created, nil
}

func githubServiceFollowSession(env githubServiceSetupEnv, session OAuthAuthorizationSession) error {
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
			// Agent Auth lists the Apps GitHub created that it could not
			// store, so their pages can be named.
			var stranded []string
			if session.ErrorCode != nil && *session.ErrorCode == "app_store_failed" {
				if app, err := env.app(); err == nil && app != nil {
					stranded = app.strandedURLs()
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

func githubServiceReport(env githubServiceSetupEnv, appID string) (*GitHubChannelStatus, error) {
	outcome := env.report(appID)
	switch outcome.Kind {
	case GitHubSynced:
		return outcome.Status, nil
	case GitHubNotCreated:
		return nil, errors.New("GitHub has not created this agent's App yet.")
	case GitHubInvalidCredentials:
		return nil, errors.New("GitHub rejected the stored App credentials. Delete the Agent Server with `mda delete` to remove its App from Agent Auth, then deploy again to set up a new one.")
	case GitHubMissingCredentials:
		return nil, errors.New("Agent Auth has no GitHub App for this agent.")
	default:
		return nil, fmt.Errorf("The GitHub App could not be checked (%s).", outcome.Reason)
	}
}

// githubServicePointWebhook points the App's webhook at ingress. Its old URL
// is ours when it is unset or this deployment's own, as the webhook transport
// set it; any other is someone else's, so deploy asks first.
func githubServicePointWebhook(env githubServiceSetupEnv, appID string, status *GitHubChannelStatus, ingress string) error {
	current := ""
	if status.App.WebhookURL != nil {
		current = *status.App.WebhookURL
	}
	if current == ingress {
		return nil
	}
	slug := status.App.Slug
	if current != "" && current != env.webhookURL() {
		if !env.interactive() {
			return fmt.Errorf("GitHub App %s sends its events to %s. Run `mda deploy` in a terminal to point it at the Channel Service (%s) instead.", slug, current, ingress)
		}
		replace, err := env.confirmWebhookReplace(current, ingress)
		if err != nil {
			return err
		}
		if !replace {
			return fmt.Errorf("GitHub App %s keeps sending its events to %s, so this Agent Server receives none.", slug, current)
		}
	}
	if err := env.setWebhook(appID, ingress); err != nil {
		return err
	}
	from := current
	if from == "" {
		from = "nowhere"
	}
	return env.info(fmt.Sprintf("Pointed GitHub App %s's webhook from %s to %s, and set its webhook secret on GitHub to the one Agent Auth holds.", slug, from, ingress))
}

func githubServiceActiveInstallations(status *GitHubChannelStatus) []*GitHubInstallation {
	var active []*GitHubInstallation
	for index := range status.Installations {
		if status.Installations[index].SuspendedAt == nil {
			active = append(active, &status.Installations[index])
		}
	}
	return active
}

// githubServiceWaitForInstallation has the user install a brought App that
// GitHub reports no installation of, and waits for one.
func githubServiceWaitForInstallation(env githubServiceSetupEnv, appID string, status *GitHubChannelStatus) (*GitHubChannelStatus, error) {
	slug := status.App.Slug
	page := githubInstallURL(slug)
	notInstalled := fmt.Errorf("GitHub App %s is not installed anywhere. Install it at %s, then run `mda deploy` again.", slug, page)
	if !env.interactive() {
		return nil, notInstalled
	}
	if err := env.openInstallPage(page); err != nil {
		return nil, err
	}
	for waited := time.Duration(0); waited < githubServiceInstallWaitLimit; waited += githubServiceInstallPollInterval {
		if env.wait(githubServiceInstallPollInterval) == waitInterrupted {
			break
		}
		if next := env.report(appID); next.Kind == GitHubSynced && len(githubServiceActiveInstallations(next.Status)) > 0 {
			return next.Status, nil
		}
	}
	return nil, notInstalled
}

// githubServiceShowReport says what the channel needs that the App or its
// installations lack on GitHub, as the webhook transport's setup says it.
// Every installation may be the agent's, so none is singled out.
// githubServiceOnlyInstallation keeps only the active installation id, the one
// MDA_GITHUB_APP_INSTALLATION_ID names. A public App can be installed in
// thousands of accounts the agent never acts on, and each recorded one costs a
// GitHub token and a subscription on every deploy.
func githubServiceOnlyInstallation(status *GitHubChannelStatus, id string, channel *githubChannel) (*GitHubChannelStatus, error) {
	for _, installation := range githubServiceActiveInstallations(status) {
		if strconv.FormatUint(installation.ID, 10) == id {
			only := *status
			only.Installations = []GitHubInstallation{*installation}
			only.InstallationsTruncated = false
			return &only, nil
		}
	}
	if !status.InstallationsTruncated {
		return nil, userInput("%s is %s, but GitHub reports no active installation %s of App %s. Install the App there or unsuspend it, or correct %s.",
			githubWebhookInstallationIDEnv, id, id, status.App.Slug, githubWebhookInstallationIDEnv)
	}
	// The report lists only the newest 5,000 installations, so an older one is
	// recorded by its ID with the channel's permissions; GitHub refuses the
	// token if the installation doesn't exist or lacks one of them.
	installationID, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, userInput("%s is %s, which is not a GitHub installation ID.", githubWebhookInstallationIDEnv, id)
	}
	permissions := map[string]string{}
	for name, level := range channel.permissions {
		permissions[name] = level.String()
	}
	only := *status
	only.Installations = []GitHubInstallation{{
		ID:          installationID,
		Account:     GitHubAccount{Login: "installation " + id},
		Permissions: permissions,
	}}
	only.InstallationsTruncated = false
	return &only, nil
}

func githubServiceShowReport(env githubServiceSetupEnv, channel *githubChannel, status *GitHubChannelStatus) error {
	report := buildGitHubReport(channel, status, nil)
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
	return nil
}

// githubServiceRecordInstallations records every active installation, again on
// each deploy, with a token limited to the channel's permissions it grants.
// Agent Auth renews each token with those, so a permission the channel drops
// leaves every token now, and one an installation accepts later joins on the
// next deploy.
func githubServiceRecordInstallations(env githubServiceSetupEnv, channel *githubChannel, app AgentAuthApp, status *GitHubChannelStatus) error {
	providerID := app.OAuthProviderID
	if providerID == "" {
		return errors.New("Agent Auth returned the GitHub App without its token provider")
	}
	// The provider allows only these, and each installation asks for a part.
	// A name GitHub doesn't list is left out: the report already warned, and
	// Agent Auth would refuse every scope for it.
	scopes := []string{}
	for _, scope := range channel.permissionScopes() {
		if name, _, ok := strings.Cut(scope, ":"); ok && isKnownGitHubPermission(name) {
			scopes = append(scopes, scope)
		}
	}
	// Changing them needs a workspace permission deploy otherwise doesn't.
	current, err := env.tokenScopes(providerID)
	if err != nil {
		return err
	}
	// Narrowing expires every token, and Agent Auth refuses to renew one with
	// its old, broader scopes: only recording it again gives it a token.
	narrowed := githubNarrows(current, scopes)
	if !slices.Equal(current, scopes) {
		if err := env.setTokenScopes(providerID, scopes); err != nil {
			return err
		}
	}
	recorded, err := env.recordedInstallations(app.ID)
	if err != nil {
		return err
	}
	for _, installation := range githubServiceActiveInstallations(status) {
		// Agent Auth refuses a token scope its provider doesn't allow.
		granted := []string{}
		for _, scope := range githubGrantedScopes(channel.permissions, installation.Permissions) {
			if slices.Contains(scopes, scope) {
				granted = append(granted, scope)
			}
		}
		err := githubServiceRecordInstallation(env, app.ID, installation.ID, granted)
		if err == nil {
			continue
		}
		if !slices.Contains(recorded, strconv.FormatUint(installation.ID, 10)) {
			return err
		}
		// Recorded before, so a failed renewal only warns, as on the webhook
		// transport.
		left := "keeps its current token"
		if narrowed {
			left = "has no working token until a deploy renews it"
		}
		if err := env.warning(fmt.Sprintf("Could not renew the token of GitHub App installation %d (%v), so it %s. Run `mda deploy` again to retry.", installation.ID, err, left)); err != nil {
			return err
		}
	}
	return nil
}

// githubServiceRecordInstallation records the App's installation
// installationID with a token limited to scopes.
func githubServiceRecordInstallation(env githubServiceSetupEnv, appID string, installationID uint64, scopes []string) error {
	session, err := env.recordInstallation(appID, installationID, scopes)
	if err == nil {
		err = githubServiceFollowSession(env, session)
	}
	if err != nil {
		return fmt.Errorf("failed to record GitHub App installation %d: %w", installationID, err)
	}
	return nil
}

// githubServiceLiveSetup is setup as deploy runs it. It lives for one setUp
// call, so it carries that call's context.
type githubServiceLiveSetup struct {
	ctx            context.Context
	term           *Terminal
	agentAuth      *Client
	deploymentID   string
	agentServerURL string
	delivery       string
	projectRoot    string
	isTerminal     bool
	env            Env
	appEnv         githubAppEnv
	revisionLive   bool
	// repositories: the channel is limited to some, so reports list each
	// installation's to check them.
	repositories bool
	// installationID is MDA_GITHUB_APP_INSTALLATION_ID, "" when unset.
	installationID string
}

func (s *githubServiceLiveSetup) interactive() bool { return s.isTerminal }

func (s *githubServiceLiveSetup) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(s.term, "GitHub App setup", "GitHub", err)
}

func (s *githubServiceLiveSetup) success(message string) error { return showSuccess(s.term, message) }

func (s *githubServiceLiveSetup) info(message string) error { return showInfo(s.term, message) }

func (s *githubServiceLiveSetup) warning(message string) error { return showWarning(s.term, message) }

func (s *githubServiceLiveSetup) app() (*AgentAuthApp, error) {
	app, err := deploymentApp(s.ctx, s.agentAuth, s.deploymentID, githubAppProvider)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the GitHub App in Agent Auth: %w", err)
	}
	return app, nil
}

func (s *githubServiceLiveSetup) appSourceFromEnv() (githubAppSource, bool) {
	return s.appEnv.source()
}

func (s *githubServiceLiveSetup) chooseAppSource() (githubAppSource, error) {
	choice, err := s.term.selectOne("This agent's GitHub channel needs a GitHub App", []selectOption{
		{label: "Create a new GitHub App", hint: "recommended"},
		{label: "Use an existing GitHub App", hint: "enter its App ID, private key file and webhook secret"},
	})
	if err != nil {
		return 0, fmt.Errorf("failed to choose a GitHub App: %w", err)
	}
	if choice == 0 {
		return githubAppSourceNew, nil
	}
	return githubAppSourceExisting, nil
}

func (s *githubServiceLiveSetup) chooseOwner() (githubAppOwner, error) {
	if s.appEnv.owner != nil {
		return *s.appEnv.owner, nil
	}
	if !s.isTerminal {
		return githubAppOwner{}, userInput("%s", githubServiceOwnerRequired)
	}
	return askGitHubAppOwner(s.term, s.projectRoot)
}

func (s *githubServiceLiveSetup) createApp(channel *githubChannel, owner githubAppOwner) (AgentAuthApp, OAuthAuthorizationSession, error) {
	// No webhook URL yet: it names the App's ID, which Agent Auth assigns.
	manifest := channel.appManifest(s.agentServerURL, "")
	created, err := s.agentAuth.CreateGitHubApp(s.ctx, s.deploymentID, githubAppSlugs.connection(s.deploymentID), manifest, owner.organization)
	if err != nil {
		return AgentAuthApp{}, OAuthAuthorizationSession{}, err
	}
	return created.App, created.Session, nil
}

func (s *githubServiceLiveSetup) resumeCreation(app AgentAuthApp, owner githubAppOwner) (OAuthAuthorizationSession, error) {
	return s.agentAuth.StartGitHubAppSession(s.ctx, app, s.deploymentID, GitHubAppSessionCreate(owner.organization))
}

func (s *githubServiceLiveSetup) appInputs() (githubExistingAppEnv, error) {
	if s.appEnv.existing != nil {
		logInfo(s.term.Stderr, envAppNotice(githubServiceDisplayName, "Agent Auth", []string{githubAppIDEnv, githubPrivateKeyFileEnv, githubWebhookSecretEnv}))
		return *s.appEnv.existing, nil
	}
	if !s.isTerminal {
		return githubExistingAppEnv{}, userInput("%s", githubServiceOwnerRequired)
	}
	appID, privateKey, err := askGitHubAppIDAndKey(s.term)
	if err != nil {
		return githubExistingAppEnv{}, err
	}
	webhookSecret, err := askGitHubWebhookSecret(s.term, githubServiceNewOrCurrentSecret)
	if err != nil {
		return githubExistingAppEnv{}, err
	}
	return githubExistingAppEnv{appID: appID, privateKey: privateKey, webhookSecret: webhookSecret}, nil
}

func (s *githubServiceLiveSetup) storeApp(app githubExistingAppEnv) (AgentAuthApp, error) {
	stored, err := s.agentAuth.BringGitHubApp(s.ctx, s.deploymentID, githubAppSlugs.connection(s.deploymentID), ExistingGitHubApp{
		AppID:         app.appID,
		PrivateKey:    app.privateKey.expose(),
		WebhookSecret: app.webhookSecret,
	})
	if err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to store the GitHub App in Agent Auth: %w", githubServiceRefused(err))
	}
	return stored, nil
}

func (s *githubServiceLiveSetup) deleteApp(appID string) error {
	if _, err := s.agentAuth.DeleteAgentApp(s.ctx, appID); err != nil {
		return fmt.Errorf("failed to remove the GitHub App from Agent Auth: %w", err)
	}
	return nil
}

func (s *githubServiceLiveSetup) ingressURL(appID string) (string, error) {
	return appIngressURL(s.ctx, s.agentAuth, s.env, githubAppProvider, githubServiceDisplayName, appID)
}

func (s *githubServiceLiveSetup) setWebhook(appID, url string) error {
	if err := s.agentAuth.PointGitHubAppWebhook(s.ctx, appID, url); err != nil {
		return fmt.Errorf("failed to point the GitHub App's webhook at the Channel Service: %w", err)
	}
	return nil
}

func (s *githubServiceLiveSetup) openSetupPage(url string) error {
	if !s.isTerminal {
		// Whoever runs deploy, e.g. a coding agent, hands this link to the
		// person who can create the App on GitHub.
		logStepText(s.term.Stderr, fmt.Sprintf("Create and install the GitHub App for this agent: open this link in a browser signed in to GitHub. Deploy waits up to an hour for it to finish.\n%s", url))
		return nil
	}
	logStepText(s.term.Stderr, fmt.Sprintf("Create and install the GitHub App in your browser. If it does not open, visit:\n%s\nPress Ctrl-C to skip.", url))
	s.term.openBrowser(url)
	return nil
}

func (s *githubServiceLiveSetup) nextSession(sessionID string) (OAuthAuthorizationSession, error) {
	interrupt := InstallInterrupt(s.ctx)
	defer interrupt.Stop()
	return waitForOAuthSession(s.ctx, s.agentAuth, sessionID, interrupt)
}

func (s *githubServiceLiveSetup) report(appID string) GitHubSyncOutcome {
	return s.agentAuth.GitHubAppReport(s.ctx, appID, s.repositories)
}

func (s *githubServiceLiveSetup) confirmWebhookReplace(current, ingress string) (bool, error) {
	replace, err := s.term.confirmWithDefault(fmt.Sprintf("This GitHub App sends its events to %s. Point its webhook at the Channel Service (%s) instead? Whatever receives them now stops getting them.", current, ingress), false)
	if err != nil {
		return false, fmt.Errorf("failed to confirm the GitHub App webhook: %w", err)
	}
	return replace, nil
}

func (s *githubServiceLiveSetup) recordedInstallations(appID string) ([]string, error) {
	recorded, err := installations(s.ctx, s.agentAuth, appID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the GitHub App's installations from Agent Auth: %w", err)
	}
	return recorded, nil
}

func (s *githubServiceLiveSetup) tokenScopes(providerID string) ([]string, error) {
	scopes, err := s.agentAuth.GitHubAppScopes(s.ctx, providerID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the GitHub App's token permissions: %w", err)
	}
	return scopes, nil
}

func (s *githubServiceLiveSetup) setTokenScopes(providerID string, scopes []string) error {
	if err := s.agentAuth.UpdateGitHubAppScopes(s.ctx, providerID, scopes); err != nil {
		return fmt.Errorf("failed to limit the GitHub App's tokens to the channel's permissions: %w", explainForbiddenGitHubScopes(err))
	}
	return nil
}

func (s *githubServiceLiveSetup) installation() string { return s.installationID }

func (s *githubServiceLiveSetup) recordInstallation(appID string, installationID uint64, scopes []string) (OAuthAuthorizationSession, error) {
	return s.agentAuth.RecordGitHubInstallation(s.ctx, appID, installationID, scopes)
}

func (s *githubServiceLiveSetup) subscribe(appID, externalID string) error {
	if err := subscribe(s.ctx, s.agentAuth, appID, externalID, s.delivery); err != nil {
		return fmt.Errorf("failed to send the GitHub App's events to this Agent Server: %w", err)
	}
	return nil
}

func (s *githubServiceLiveSetup) openInstallPage(url string) error {
	logStepText(s.term.Stderr, fmt.Sprintf("Install the GitHub App in your browser. If it does not open, visit:\n%s\nPress Ctrl-C to stop waiting.", url))
	s.term.openBrowser(url)
	return nil
}

func (s *githubServiceLiveSetup) wait(duration time.Duration) waitTick {
	return wait(s.ctx, duration)
}

func (s *githubServiceLiveSetup) webhookURL() string { return s.delivery }

func (s *githubServiceLiveSetup) newRevisionLive() bool { return s.revisionLive }

// githubServiceRefused words Agent Auth's refusal of a GitHub App another
// agent in the workspace holds.
func githubServiceRefused(err error) error {
	return refused(err, func(detail string) string {
		return fmt.Sprintf("Agent Auth refused the GitHub App: %s. If another agent uses it, use another GitHub App for this one.", detail)
	})
}
