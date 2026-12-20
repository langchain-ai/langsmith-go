package mda

// Port of crates/mda/src/deploy/slack_channel (mod.rs, manifest.rs): Slack
// channel setup on the Channel Service during deploy.
//
// The deployment owns a Slack app in Agent Auth. Deploy first stores it
// pending, with no credentials, so the app's ingress URL on the Channel
// Service exists before the user creates the app in Slack from a manifest
// deploy writes (or points an app they have at it). The user pastes the app's
// bot token and signing secret, which complete the app in Agent Auth, then has
// Slack verify the request URL. Deploy then subscribes the app's installation
// to the deployment's events path.
//
// Setup runs once the deployment is live, because the subscription points at
// the Agent Server URL. Delete removes the Agent Auth app (findSlackTeardown
// in channel_teardown.go); the app itself stays in Slack.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// CLI-only: a Slack app's bot token and signing secret when deploy cannot
// ask; never uploaded.
const (
	slackBotTokenEnv      = "MDA_SLACK_BOT_TOKEN"
	slackSigningSecretEnv = "MDA_SLACK_SIGNING_SECRET"
)

const slackBotTokenPrefix = "xoxb-"

// An app's slug is unique in the workspace, so the deployment ID keeps two
// agents' Slack apps apart.
var slackAppSlugs = appSlugs{"mda/slack-app/"}

const (
	slackAppDisplayName        = "Slack app"
	slackAppsURL               = "https://api.slack.com/apps"
	slackNewAppManifestFile    = "app-manifest.json"
	slackExistingAppUpdateFile = "app-manifest-update.json"
)

const slackSkippedSetup = "Continuing without the Slack channel. The Agent Server is live, but it receives no Slack events until you run `mda deploy` again and finish setting up the Slack app."

func slackChannelUnattendedMessage() string {
	return fmt.Sprintf("This agent's Slack channel needs a Slack app, and without a terminal deploy cannot ask for it. Run `mda deploy` in a terminal once to create one from the manifest deploy prepares, or set %s and %s in the shell or .env to the bot token and signing secret of an app you have, and run `mda deploy` again.", slackBotTokenEnv, slackSigningSecretEnv)
}

// What the Slack channel handles (messages, mentions, reactions, links,
// assistant threads, Stop, a channel's own changes) and the scopes it acts
// with, as tested end to end. Every app gets them all; the runtime drops the
// events no handler of the channel asks for.
var (
	slackBotEvents = []string{
		"app_mention",
		"assistant_thread_started",
		"assistant_thread_context_changed",
		"agent_session_stopped",
		"link_shared",
		"message.channels",
		"message.groups",
		"message.im",
		"message.mpim",
		"reaction_added",
		"reaction_removed",
		"channel_created",
		"channel_rename",
		"channel_archive",
		"channel_unarchive",
		"channel_deleted",
		"group_rename",
		"group_archive",
		"group_unarchive",
		"group_deleted",
	}
	slackBotScopes = []string{
		"app_mentions:read",
		"assistant:write",
		"channels:history",
		"channels:read",
		"channels:join",
		"chat:write",
		"chat:write.customize",
		"chat:write.public",
		"files:read",
		"files:write",
		"groups:history",
		"groups:read",
		"im:history",
		"im:read",
		"im:write",
		"links:read",
		"links:write",
		"mpim:history",
		"mpim:read",
		"mpim:write",
		"reactions:read",
		"reactions:write",
		"team:read",
		"users:read",
		"users:read.email",
	}
)

// slackMaxAppName is Slack's limit on an app's name.
const slackMaxAppName = 35

// slackChannel is a Slack channel whose events the Channel Service receives.
type slackChannel struct {
	eventsPath string
	appName    string
}

// prepareSlackChannel is the project's Slack channel on the Channel Service,
// if it has one: Trigger Server's always names its transport, and this one has
// none. It returns nil when the project has no such channel.
func prepareSlackChannel(requirements ChannelRequirements, assistantID string) (*slackChannel, error) {
	withoutTransport := ChannelRequirements{}
	for name, manifest := range requirements {
		fields, _ := manifest.(map[string]any)
		if _, hasTransport := fields["transport"]; !hasTransport {
			withoutTransport[name] = manifest
		}
	}
	manifest, err := appChannelManifest[any](withoutTransport, slackAppProvider, "Slack")
	if err != nil || manifest == nil {
		return nil, err
	}
	appName := []rune(assistantID)
	if len(appName) > slackMaxAppName {
		appName = appName[:slackMaxAppName]
	}
	return &slackChannel{eventsPath: manifest.eventsPath, appName: string(appName)}, nil
}

// Slack sends events to the app's ingress URL's /events, button clicks and
// modals to its /interactivity.
func slackEventsURL(ingress string) string { return ingress + "/events" }

func slackInteractivityURL(ingress string) string { return ingress + "/interactivity" }

func slackManifestSettings(ingress string) *OrderedObject {
	return orderedObjectOf(
		"event_subscriptions", orderedObjectOf("request_url", slackEventsURL(ingress), "bot_events", slackBotEvents),
		"interactivity", orderedObjectOf("is_enabled", true, "request_url", slackInteractivityURL(ingress)),
		"socket_mode_enabled", false,
	)
}

// slackNewAppManifest is a new app's whole manifest.
func slackNewAppManifest(appName, ingress string) *OrderedObject {
	settings := slackManifestSettings(ingress)
	settings.Set("org_deploy_enabled", false)
	settings.Set("token_rotation_enabled", false)
	return orderedObjectOf(
		"display_information", orderedObjectOf("name", appName),
		"features", orderedObjectOf(
			"app_home", orderedObjectOf(
				"home_tab_enabled", false,
				"messages_tab_enabled", true,
				"messages_tab_read_only_enabled", false,
			),
			"bot_user", orderedObjectOf("display_name", appName, "always_online", true),
			"assistant_view", orderedObjectOf("assistant_description", appName),
		),
		"oauth_config", orderedObjectOf("scopes", orderedObjectOf("bot", slackBotScopes)),
		"settings", settings,
	)
}

// slackExistingAppUpdate is what to merge into an existing app's manifest, so
// its other settings stay. Slack sends nothing to a Socket Mode app's request
// URL.
func slackExistingAppUpdate(ingress string) *OrderedObject {
	return orderedObjectOf(
		"oauth_config", orderedObjectOf("scopes", orderedObjectOf("bot", slackBotScopes)),
		"settings", slackManifestSettings(ingress),
	)
}

func slackManagedAppManifest(appName string) *OrderedObject {
	manifest := slackNewAppManifest(appName, "")
	settings, _ := manifest.object("settings")
	for _, setting := range []string{"event_subscriptions", "interactivity"} {
		if object, ok := settings.object(setting); ok {
			object.SwapRemove("request_url")
		}
	}
	return manifest
}

// slackManifestLink is Slack's link that creates an app from manifest.
func slackManifestLink(manifest any) (string, error) {
	serialized, err := serdeJSONCompact(manifest)
	if err != nil {
		return "", fmt.Errorf("Failed to serialize the Slack manifest.: %w", err)
	}
	return slackAppsURL + "?new_app=1&manifest_json=" + formURLEncode(serialized), nil
}

// formURLEncode encodes a query value as application/x-www-form-urlencoded,
// the way the WHATWG URL serializer does: letters, digits and `*-._` stay, a
// space becomes `+`, and every other byte is percent-encoded.
func formURLEncode(value string) string {
	const hex = "0123456789ABCDEF"
	var out strings.Builder
	for index := 0; index < len(value); index++ {
		char := value[index]
		switch {
		case char >= 'a' && char <= 'z', char >= 'A' && char <= 'Z', char >= '0' && char <= '9',
			char == '*', char == '-', char == '.', char == '_':
			out.WriteByte(char)
		case char == ' ':
			out.WriteByte('+')
		default:
			out.WriteByte('%')
			out.WriteByte(hex[char>>4])
			out.WriteByte(hex[char&0x0f])
		}
	}
	return out.String()
}

// serdeJSONCompact renders value as serde_json::to_string does: no spaces,
// object keys in their own order, and only quotes, backslashes and control
// characters escaped.
func serdeJSONCompact(value any) (string, error) {
	var out bytes.Buffer
	if err := writeSerdeJSONCompact(&out, value); err != nil {
		return "", err
	}
	return out.String(), nil
}

func writeSerdeJSONCompact(out *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		out.WriteString(strconv.FormatBool(typed))
	case string:
		writeSerdeJSONString(out, typed)
	case json.Number:
		out.WriteString(serdeJSONNumber(typed))
	case float64:
		out.WriteString(serdeJSONFloat(typed))
	case int:
		out.WriteString(strconv.Itoa(typed))
	case []string:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			writeSerdeJSONString(out, item)
		}
		out.WriteByte(']')
	case []any:
		out.WriteByte('[')
		for index, item := range typed {
			if index > 0 {
				out.WriteByte(',')
			}
			if err := writeSerdeJSONCompact(out, item); err != nil {
				return err
			}
		}
		out.WriteByte(']')
	case *OrderedObject:
		out.WriteByte('{')
		for index, key := range typed.keys {
			if index > 0 {
				out.WriteByte(',')
			}
			writeSerdeJSONString(out, key)
			out.WriteByte(':')
			if err := writeSerdeJSONCompact(out, typed.values[key]); err != nil {
				return err
			}
		}
		out.WriteByte('}')
	default:
		return fmt.Errorf("cannot serialize %T as JSON", value)
	}
	return nil
}

// slackCredentials is a Slack app's bot token and signing secret.
type slackCredentials struct {
	botToken      string
	signingSecret string
}

// Format prints nothing of the credentials, whatever the verb.
func (slackCredentials) Format(state fmt.State, _ rune) {
	fmt.Fprint(state, "SlackCredentials { .. }")
}

// slackCredentialsEnv is the bot token and signing secret from the CLI-only
// env vars: both, or neither (nil).
func slackCredentialsEnv(env Env) (*slackCredentials, error) {
	botToken, hasToken := overrideValue(slackBotTokenEnv, env)
	signingSecret, hasSecret := overrideValue(slackSigningSecretEnv, env)
	switch {
	case hasToken && hasSecret:
		botToken, signingSecret = strings.TrimSpace(botToken), strings.TrimSpace(signingSecret)
		if problem := validateSlackBotToken(botToken); problem != "" {
			return nil, fmt.Errorf("%s is not valid: %s", slackBotTokenEnv, problem)
		}
		if problem := validateSlackSigningSecret(signingSecret); problem != "" {
			return nil, fmt.Errorf("%s is not valid: %s", slackSigningSecretEnv, problem)
		}
		return &slackCredentials{botToken: botToken, signingSecret: signingSecret}, nil
	case !hasToken && !hasSecret:
		return nil, nil
	}
	return nil, fmt.Errorf("Set both %s and %s, or neither.", slackBotTokenEnv, slackSigningSecretEnv)
}

// validateSlackBotToken is what is wrong with a bot token, or "".
func validateSlackBotToken(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "enter the app's Bot User OAuth Token, under OAuth & Permissions"
	}
	if !strings.HasPrefix(value, slackBotTokenPrefix) || strings.ContainsFunc(value, unicode.IsSpace) {
		return "a bot token starts with xoxb-"
	}
	return ""
}

// validateSlackSigningSecret is what is wrong with a signing secret, or "".
func validateSlackSigningSecret(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsFunc(value, unicode.IsSpace) {
		return "enter the app's Signing Secret, under Basic Information"
	}
	return ""
}

// askSlackSecret asks for one value without echoing it, again until validate
// finds nothing wrong with it.
func askSlackSecret(term *Terminal, prompt string, validate func(string) string) (string, error) {
	for {
		value, err := term.password(prompt)
		if err != nil {
			return "", err
		}
		problem := validate(value)
		if problem == "" {
			return strings.TrimSpace(value), nil
		}
		fmt.Fprintln(term.Stderr, problem)
	}
}

// askSlackCredentials asks for a Slack app's bot token and signing secret,
// without echoing them.
func askSlackCredentials(term *Terminal) (slackCredentials, error) {
	botToken, err := askSlackSecret(term, "Bot User OAuth Token (xoxb-…)", validateSlackBotToken)
	if err != nil {
		return slackCredentials{}, fmt.Errorf("failed to read the Slack bot token: %w", err)
	}
	signingSecret, err := askSlackSecret(term, "Signing Secret", validateSlackSigningSecret)
	if err != nil {
		return slackCredentials{}, fmt.Errorf("failed to read the Slack signing secret: %w", err)
	}
	return slackCredentials{botToken: botToken, signingSecret: signingSecret}, nil
}

// slackSetupEnv is everything setup does that touches the terminal, the
// network or Agent Auth, so the flow itself is testable.
type slackSetupEnv interface {
	setupUI
	// app is the deployment's Slack app in Agent Auth, or nil.
	app() (*AgentAuthApp, error)
	// createPendingApp stores the deployment's Slack app, pending its
	// credentials.
	createPendingApp() (AgentAuthApp, error)
	// ingressURL is where Slack sends the app's requests.
	ingressURL(appID string) (string, error)
	// credentialsFromEnv is the app's credentials from the CLI-only env vars,
	// or nil.
	credentialsFromEnv() (*slackCredentials, error)
	selfHosted() bool
	chooseAppSource(managed bool) (slackAppSource, error)
	createManagedApp(manifest any) (AgentAuthApp, error)
	installManaged(appID string, requestApproval bool) error
	signIn() error
	recreateStranded(appID, cleanup string) error
	confirmApprovalRequest() (bool, error)
	// showCreateSteps shows the steps that create the app, and opens open in
	// the browser.
	showCreateSteps(steps, open string) error
	// showUpdateSteps shows what to change in an existing app.
	showUpdateSteps(steps string) error
	askCredentials() (slackCredentials, error)
	// completeApp stores the pending app's credentials.
	completeApp(appID string, credentials slackCredentials) (AgentAuthApp, error)
	// confirmVerified waits until the user says Slack verified the request
	// URL.
	confirmVerified() error
	// installation is the Slack team the app is installed in, if any.
	installation(appID string) (string, bool, error)
	// subscribe sends the installation's events to webhookURL.
	subscribe(appID, externalID string) error
	// manifestDir is where the manifests are written, .mda/slack/ in the
	// project.
	manifestDir() string
	// webhookURL is where this deployment receives the app's events.
	webhookURL() string
}

var _ providerChannel = (*slackChannel)(nil)

func (s *slackChannel) kind() ChannelKind { return ChannelSlack }

func (s *slackChannel) status(ctx context.Context, client *Client, deploymentID string, env Env) (channelStatus, error) {
	agentAuth, err := agentAuth(client, env)
	if err != nil {
		return channelStatus{}, err
	}
	app, err := deploymentApp(ctx, agentAuth, deploymentID, slackAppProvider)
	if err != nil {
		return channelStatus{}, err
	}
	isSubscribed := false
	if app != nil && !app.IsPending() {
		if isSubscribed, err = slackIsSubscribed(ctx, agentAuth, app.ID, s.eventsPath); err != nil {
			return channelStatus{}, err
		}
	}
	return slackAppStatus(app, isSubscribed), nil
}

func (s *slackChannel) preflight(ctx context.Context, target *preflightTarget) error {
	credentials, err := slackCredentialsEnv(target.env)
	if err != nil {
		return err
	}
	if target.interactive {
		return nil
	}
	if target.deploymentID != "" {
		agentAuth, err := agentAuth(target.client, target.env)
		if err != nil {
			return err
		}
		app, err := deploymentApp(ctx, agentAuth, target.deploymentID, slackAppProvider)
		if err != nil {
			return fmt.Errorf("failed to check the Slack app before deploying: %w", err)
		}
		if problem, ok := slackUnattendedAppProblem(app, time.Now()); ok {
			return userInput("%s", problem)
		}
		if app != nil && !app.IsPending() {
			return nil
		}
	}
	if credentials != nil {
		return nil
	}
	return userInput("%s", slackChannelUnattendedMessage())
}

func (s *slackChannel) setUp(ctx context.Context, target *setupTarget) error {
	agentAuth, err := agentAuth(target.client, target.env)
	if err != nil {
		return err
	}
	webhook, err := webhookURL(target.agentServerURL, s.eventsPath)
	if err != nil {
		return err
	}
	return runSlackSetup(&slackLiveSetup{
		ctx:          ctx,
		term:         target.term,
		agentAuth:    agentAuth,
		deploymentID: target.deploymentID,
		webhook:      webhook,
		manifests:    filepath.Join(target.projectRoot, ".mda", "slack"),
		isTerminal:   isInteractive(target.term),
		isSelfHosted: target.client.IsSelfHosted(),
		env:          target.env,
	}, s)
}

func slackAppStatus(app *AgentAuthApp, isSubscribed bool) channelStatus {
	switch {
	case app == nil:
		return channelNeedsSetup("No Slack app is set up for this Agent Server yet.")
	case app.IsPending():
		return channelNeedsSetup("The Slack app's bot token and signing secret are not stored yet.")
	case !isSubscribed:
		return channelNeedsSetup("The Slack app's events are not sent to this Agent Server yet.")
	}
	return channelReady
}

// slackIsSubscribed reports whether the app's installation sends its events
// to the Agent Server's eventsPath.
func slackIsSubscribed(ctx context.Context, agentAuth *Client, appID, eventsPath string) (bool, error) {
	externalID, ok, err := slackInstallation(ctx, agentAuth, appID)
	if err != nil || !ok {
		return false, err
	}
	return subscribed(ctx, agentAuth, appID, externalID, eventsPath)
}

// slackInstallation is the Slack team the app is installed in. Agent Auth
// records the bot token's team when the app is completed.
func slackInstallation(ctx context.Context, agentAuth *Client, appID string) (string, bool, error) {
	teams, err := installations(ctx, agentAuth, appID)
	if err != nil || len(teams) == 0 {
		return "", false, err
	}
	return teams[0], true, nil
}

func runSlackSetup(env slackSetupEnv, channel *slackChannel) error {
	current, err := env.app()
	if err != nil {
		return err
	}
	_, done, err := retryOrSkip(env, current, slackSkippedSetup,
		func(env slackSetupEnv, current *AgentAuthApp) (struct{}, error) {
			return struct{}{}, setUpSlackApp(env, channel, current)
		},
		func(env slackSetupEnv) (*AgentAuthApp, error) { return env.app() },
	)
	if err != nil || !done {
		return err
	}
	return env.success(fmt.Sprintf("Slack channel ready · the Channel Service sends the Slack app's events to %s", env.webhookURL()))
}

// setUpSlackApp creates the app if there is none, completes it if it is
// pending, then subscribes its installation. Each step is skipped once done.
func setUpSlackApp(env slackSetupEnv, channel *slackChannel, current *AgentAuthApp) error {
	app, err := slackAppToInstall(env, channel, current)
	if err != nil {
		return err
	}
	externalID, ok, err := env.installation(app.ID)
	if err != nil {
		return err
	}
	if !ok && app.Source == "manifest" {
		if err := installManagedSlackApp(env, app.ID); err != nil {
			return err
		}
		if externalID, ok, err = env.installation(app.ID); err != nil {
			return err
		}
		if !ok {
			return errors.New("Slack installed the app in no workspace")
		}
	}
	if !ok {
		return errors.New("Agent Auth has this Agent Server's Slack app but no Slack workspace it is installed in. Install the app to your workspace in Slack, then run `mda deploy` again.")
	}
	return env.subscribe(app.ID, externalID)
}

func slackAppToInstall(env slackSetupEnv, channel *slackChannel, current *AgentAuthApp) (AgentAuthApp, error) {
	now := time.Now()
	switch {
	case current == nil:
		source, credentials, err := chooseSlackChannelAppSource(env, true)
		if err != nil {
			return AgentAuthApp{}, err
		}
		if source == slackAppSourceManaged {
			return createManagedSlackApp(env, channel)
		}
		app, err := env.createPendingApp()
		if err != nil {
			return AgentAuthApp{}, err
		}
		return app, installSlackApp(env, channel, app.ID, source, credentials)
	case slackAppBusy(*current, now) != "":
		return AgentAuthApp{}, errors.New(slackBusyMessage(*current, now))
	case slackAppStranded(*current, now):
		if err := env.recreateStranded(current.ID, slackStrandedCleanup(*current)); err != nil {
			return AgentAuthApp{}, err
		}
		return createManagedSlackApp(env, channel)
	case current.IsPending():
		source, credentials, err := chooseSlackChannelAppSource(env, false)
		if err != nil {
			return AgentAuthApp{}, err
		}
		return *current, installSlackApp(env, channel, current.ID, source, credentials)
	}
	return *current, nil
}

const slackManagedCreateWindow = 2 * time.Minute

func slackAppReserved(app AgentAuthApp, now time.Time) bool {
	if !app.IsPending() || app.Source != "manifest" || len(app.StrandedApps) > 0 {
		return false
	}
	age, ok := app.age(now)
	return ok && age < slackManagedCreateWindow
}

func slackAppStranded(app AgentAuthApp, now time.Time) bool {
	return app.IsPending() && app.Source == "manifest" && !slackAppReserved(app, now)
}

func slackAppBusy(app AgentAuthApp, now time.Time) string {
	if slackAppReserved(app, now) {
		return "creating"
	}
	work, _ := app.inProgress()
	return work
}

func slackBusyMessage(app AgentAuthApp, now time.Time) string {
	return fmt.Sprintf("Agent Auth is still %s the Slack app; run `mda deploy` again shortly.", slackAppBusy(app, now))
}

func slackUnattendedAppProblem(app *AgentAuthApp, now time.Time) (string, bool) {
	switch {
	case app == nil:
		return "", false
	case slackAppBusy(*app, now) != "":
		return slackBusyMessage(*app, now), true
	case slackAppStranded(*app, now):
		return slackStrandedCleanup(*app) + " Then run `mda deploy` in a terminal to create it again.", true
	}
	return "", false
}

func slackStrandedCleanup(app AgentAuthApp) string {
	var pages []string
	for _, stranded := range app.StrandedApps {
		if strings.HasPrefix(stranded.HTMLURL, "https://") {
			pages = append(pages, stranded.HTMLURL)
		}
	}
	where := slackAppsURL
	if len(pages) > 0 {
		where = strings.Join(pages, ", ")
	}
	return fmt.Sprintf("LangSmith couldn't finish creating the Slack app, and Slack may have kept a copy. Delete it at %s if it's there.", where)
}

func chooseSlackChannelAppSource(env slackSetupEnv, managed bool) (slackAppSource, *slackCredentials, error) {
	credentials, err := env.credentialsFromEnv()
	switch {
	case err != nil:
		return 0, nil, err
	case credentials != nil:
		return slackAppSourceExisting, credentials, nil
	case !env.interactive():
		return 0, nil, errors.New(slackChannelUnattendedMessage())
	}
	source, err := env.chooseAppSource(managed && !env.selfHosted())
	return source, nil, err
}

func slackChannelAppOptions(managed bool) []slackAppOption {
	return slackAppOptions(!managed, nil)
}

func createManagedSlackApp(env slackSetupEnv, channel *slackChannel) (AgentAuthApp, error) {
	manifest := slackManagedAppManifest(channel.appName)
	app, err := env.createManagedApp(manifest)
	if isProblem(err, problemManagerSignInRequired) {
		if err := env.signIn(); err != nil {
			return AgentAuthApp{}, err
		}
		app, err = env.createManagedApp(manifest)
	}
	if err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to have Agent Auth create the Slack app: %w", err)
	}
	return app, nil
}

const (
	slackAutoApprovalTip = "An admin who approves the LangSmith Slack app with \"Allow this app to install managed agent apps\" approves later agents' apps too."
	slackApprovalReason  = "A LangSmith agent deployed with mda needs this app to read and reply in Slack."
)

func installManagedSlackApp(env slackSetupEnv, appID string) error {
	err := env.installManaged(appID, false)
	if isProblem(err, problemManagerSignInRequired) {
		if err := env.signIn(); err != nil {
			return err
		}
		err = env.installManaged(appID, false)
	}
	if isProblem(err, problemSlackApprovalRequired) {
		request, confirmErr := env.confirmApprovalRequest()
		if confirmErr != nil {
			return confirmErr
		}
		if !request {
			return userInput("Slack app not installed: your Slack workspace needs an admin to approve it. Run `mda deploy` again to ask for approval.")
		}
		err = env.installManaged(appID, true)
		switch {
		case isProblem(err, problemSlackApprovalPending):
			return userInput("Asked your Slack admins to approve the Slack app. Run `mda deploy` again once one does. %s", slackAutoApprovalTip)
		case isProblem(err, problemSlackApprovalRequired):
			return userInput("Your Slack workspace takes no approval requests. Ask a Slack admin to approve the Slack app in Slack, then run `mda deploy` again.")
		}
	}
	switch {
	case err == nil:
		return nil
	case isProblem(err, problemSlackApprovalPending):
		return userInput("Your Slack admins haven't approved the Slack app yet. Run `mda deploy` again once one does. %s", slackAutoApprovalTip)
	case isProblem(err, problemSlackApprovalDenied):
		return userInput("Slack refused the app: an admin denied it, or your Slack workspace takes no approval requests. Ask a Slack admin to approve it in Slack, then run `mda deploy` again.")
	}
	return fmt.Errorf("failed to have Agent Auth install the Slack app: %w", err)
}

func installSlackApp(env slackSetupEnv, channel *slackChannel, appID string, source slackAppSource, envCredentials *slackCredentials) error {
	ingress, err := env.ingressURL(appID)
	if err != nil {
		return err
	}
	ask := envCredentials == nil
	switch source {
	case slackAppSourceManaged:
		return errors.New("a pending Slack app takes its credentials from you")
	case slackAppSourceManifest:
		manifest := slackNewAppManifest(channel.appName, ingress)
		file, err := writeSlackManifest(env.manifestDir(), slackNewAppManifestFile, manifest)
		if err != nil {
			return err
		}
		link, err := slackManifestLink(manifest)
		if err != nil {
			return err
		}
		if err := env.showCreateSteps(slackCreateSteps(link, file), link); err != nil {
			return err
		}
	case slackAppSourceExisting:
		manifest := slackExistingAppUpdate(ingress)
		file, err := writeSlackManifest(env.manifestDir(), slackExistingAppUpdateFile, manifest)
		if err != nil {
			return err
		}
		if err := env.showUpdateSteps(slackUpdateSteps(file, ask)); err != nil {
			return err
		}
	}
	var credentials slackCredentials
	if envCredentials != nil {
		credentials = *envCredentials
	} else if credentials, err = env.askCredentials(); err != nil {
		return err
	}
	completed, err := env.completeApp(appID, credentials)
	if err != nil {
		return fmt.Errorf("failed to store the Slack app's credentials in Agent Auth: %w", slackRefused(err))
	}
	return verifySlackApp(env, completed.AppID, ingress)
}

// The link carries the whole manifest, so it goes last, on its own line.
func slackCreateSteps(link, file string) string {
	return "Create the Slack app for this agent:\n" +
		"\n  1. Slack opens in your browser with the app filled in. If it doesn't, open the link below, or Create New App → From a manifest at " + slackAppsURL + " and paste " + file + ".\n" +
		"  2. Create the app, then install it to your workspace. If Slack says the request URL is not verified, go on: deploy has you verify it once the app is set up.\n" +
		"  3. Copy its Bot User OAuth Token (OAuth & Permissions, starts with xoxb-) and Signing Secret (Basic Information, under App Credentials) into the prompts below.\n" +
		"\n" + link
}

func slackUpdateSteps(file string, ask bool) string {
	steps := "Point your Slack app at this agent:\n" +
		"\n  1. Open " + slackAppsURL + ", pick the app, then App Manifest in the sidebar.\n" +
		"  2. Merge in the request URLs, bot events, bot scopes, interactivity and Socket Mode setting from " + file + ", and save. If Slack says the request URL is not verified, go on: deploy has you verify it once the app is set up.\n" +
		"  3. If Slack asks to reinstall the app for new scopes, reinstall it."
	if ask {
		steps += "\n  4. Copy its Bot User OAuth Token (OAuth & Permissions, starts with xoxb-) and Signing Secret (Basic Information, under App Credentials) into the prompts below."
	}
	return steps + "\n\nSlack sends an app's events to one URL, so anything else that receives this app's events now stops receiving them."
}

// verifySlackApp has the user get the request URLs verified: Slack refused
// them while the app had no signing secret to check its requests with.
// slackAppID is Slack's ID for the app, when Agent Auth returned it.
func verifySlackApp(env slackSetupEnv, slackAppID, ingress string) error {
	page := func(path, title string) string {
		if slackAppID == "" {
			return fmt.Sprintf("%s, pick the app, then %s", slackAppsURL, title)
		}
		return fmt.Sprintf("%s/%s/%s", slackAppsURL, slackAppID, path)
	}
	steps := "Have Slack check the app's request URLs:\n" +
		"\n  1. Event Subscriptions, " + page("event-subscriptions", "Event Subscriptions") + ": click Verify (or Retry) next to the Request URL,\n       " + slackEventsURL(ingress) + "\n     Slack sends no events until it is verified.\n" +
		"  2. Interactivity & Shortcuts, " + page("interactive-messages", "Interactivity & Shortcuts") + ": check Interactivity is on with the Request URL\n       " + slackInteractivityURL(ingress) + "\n     and click Verify if Slack shows it.\n" +
		"\nIf verification fails, check the URLs match the ones above and retry. If it keeps failing, check that the signing secret came from this Slack app."
	if !env.interactive() {
		return env.warning(steps)
	}
	if err := env.info(steps); err != nil {
		return err
	}
	return env.confirmVerified()
}

// slackRefused words Agent Auth's refusal of a Slack app another agent in the
// workspace has. Until apps are off connection slugs, delete removes the whole
// other agent.
func slackRefused(err error) error {
	return refused(err, func(detail string) string {
		return fmt.Sprintf("Agent Auth refused the Slack app: %s. If another agent uses it, delete that agent's Slack channel with `mda delete`, or create a new Slack app.", detail)
	})
}

func writeSlackManifest(dir, name string, manifest any) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", dir, pathErrorCause(err))
	}
	text, err := serdeJSONPretty(manifest)
	if err != nil {
		return "", err
	}
	file := filepath.Join(dir, name)
	if err := os.WriteFile(file, []byte(text+"\n"), 0o644); err != nil {
		return "", fmt.Errorf("failed to write %s: %w", file, pathErrorCause(err))
	}
	return file, nil
}

// slackLiveSetup is setup as deploy runs it. It lives for one setUp call, so
// it carries that call's context.
type slackLiveSetup struct {
	ctx          context.Context
	term         *Terminal
	agentAuth    *Client
	deploymentID string
	webhook      string
	manifests    string
	isTerminal   bool
	isSelfHosted bool
	env          Env
}

func (s *slackLiveSetup) interactive() bool { return s.isTerminal }

func (s *slackLiveSetup) selfHosted() bool { return s.isSelfHosted }

func (s *slackLiveSetup) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(s.term, "Slack app setup", "Slack", err)
}

func (s *slackLiveSetup) success(message string) error { return showSuccess(s.term, message) }

func (s *slackLiveSetup) info(message string) error { return showInfo(s.term, message) }

func (s *slackLiveSetup) warning(message string) error { return showWarning(s.term, message) }

func (s *slackLiveSetup) app() (*AgentAuthApp, error) {
	app, err := deploymentApp(s.ctx, s.agentAuth, s.deploymentID, slackAppProvider)
	if err != nil {
		return nil, fmt.Errorf("failed to look up the Slack app in Agent Auth: %w", err)
	}
	return app, nil
}

func (s *slackLiveSetup) createPendingApp() (AgentAuthApp, error) {
	app, err := s.agentAuth.CreatePendingAgentApp(s.ctx, PendingAgentApp{
		Provider:    slackAppProvider,
		DisplayName: slackAppDisplayName,
		OwnerID:     s.deploymentID,
		Slug:        slackAppSlugs.connection(s.deploymentID),
	})
	if err != nil {
		return AgentAuthApp{}, fmt.Errorf("failed to register the Slack app with Agent Auth: %w", err)
	}
	return app, nil
}

func (s *slackLiveSetup) ingressURL(appID string) (string, error) {
	return appIngressURL(s.ctx, s.agentAuth, s.env, slackAppProvider, slackAppDisplayName, appID)
}

func (s *slackLiveSetup) credentialsFromEnv() (*slackCredentials, error) {
	credentials, err := slackCredentialsEnv(s.env)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		logInfo(s.term.Stderr, envAppNotice("Slack app", "Agent Auth", []string{slackBotTokenEnv, slackSigningSecretEnv}))
	}
	return credentials, nil
}

func (s *slackLiveSetup) chooseAppSource(managed bool) (slackAppSource, error) {
	options := slackChannelAppOptions(managed)
	offered := make([]selectOption, 0, len(options))
	for _, option := range options {
		offered = append(offered, selectOption{label: option.label, hint: option.hint})
	}
	choice, err := s.term.selectOne("This agent's Slack channel needs a Slack app", offered)
	if err != nil {
		return 0, fmt.Errorf("failed to choose a Slack app: %w", err)
	}
	return options[choice].source, nil
}

func (s *slackLiveSetup) createManagedApp(manifest any) (AgentAuthApp, error) {
	return s.agentAuth.CreateManagedSlackApp(s.ctx, s.deploymentID, slackAppSlugs.connection(s.deploymentID), manifest)
}

func (s *slackLiveSetup) installManaged(appID string, requestApproval bool) error {
	reason := ""
	if requestApproval {
		reason = slackApprovalReason
	}
	_, err := s.agentAuth.InstallManagedSlackApp(s.ctx, appID, reason)
	return err
}

var slackSignInMessages = oauthWaitMessages{
	failed:     "The Slack sign-in failed; run `mda deploy` again.",
	expired:    "The Slack sign-in expired; run `mda deploy` again.",
	unexpected: "The Slack sign-in ended",
}

func (s *slackLiveSetup) signIn() error {
	if !s.isTerminal {
		return userInput("Sign in to Slack for LangSmith first: run `mda deploy` in a terminal.")
	}
	session, err := s.agentAuth.StartSlackManagerSignIn(s.ctx)
	if err != nil {
		return fmt.Errorf("failed to start the Slack sign-in: %w", err)
	}
	if session.Status != "completed" {
		logStepText(s.term.Stderr, "Sign in to Slack so LangSmith can create and install the app:\n"+session.VerificationURL)
		s.term.openBrowser(session.VerificationURL)
	}
	return pollOAuthSession(session.Status, func() (string, error) {
		interrupt := InstallInterrupt(s.ctx)
		defer interrupt.Stop()
		next, err := waitForOAuthSession(s.ctx, s.agentAuth, session.ID, interrupt)
		return next.Status, err
	}, slackSignInMessages)
}

func (s *slackLiveSetup) recreateStranded(appID, cleanup string) error {
	if !s.isTerminal {
		return userInput("%s Then run `mda deploy` in a terminal to create it again.", cleanup)
	}
	if err := showWarning(s.term, cleanup); err != nil {
		return err
	}
	recreate, err := s.term.confirmWithDefault("Delete the unfinished Slack app from LangSmith and create it again?", true)
	if err != nil {
		return fmt.Errorf("failed to confirm creating the Slack app again: %w", err)
	}
	if !recreate {
		return errors.New("the Slack app is still unfinished; run `mda deploy` again to create it")
	}
	if _, err := s.agentAuth.DeleteAgentApp(s.ctx, appID, false); err != nil {
		return fmt.Errorf("failed to delete the unfinished Slack app from Agent Auth: %w", err)
	}
	return nil
}

func (s *slackLiveSetup) confirmApprovalRequest() (bool, error) {
	if !s.isTerminal {
		return true, nil
	}
	request, err := s.term.confirmWithDefault("Your Slack workspace needs an admin to approve the Slack app. Ask your Slack admins to approve it?", true)
	if err != nil {
		return false, fmt.Errorf("failed to confirm the approval request: %w", err)
	}
	return request, nil
}

func (s *slackLiveSetup) showCreateSteps(steps, open string) error {
	logStepText(s.term.Stderr, steps)
	s.term.openBrowser(open)
	return nil
}

func (s *slackLiveSetup) showUpdateSteps(steps string) error {
	if !s.isTerminal {
		logWarning(s.term.Stderr, steps)
		return nil
	}
	logStepText(s.term.Stderr, steps)
	s.term.openBrowser(slackAppsURL)
	return nil
}

func (s *slackLiveSetup) askCredentials() (slackCredentials, error) {
	return askSlackCredentials(s.term)
}

func (s *slackLiveSetup) completeApp(appID string, credentials slackCredentials) (AgentAuthApp, error) {
	return s.agentAuth.CompleteAgentApp(s.ctx, appID, slackAppDisplayName,
		orderedObjectOf("bot_token", credentials.botToken, "signing_secret", credentials.signingSecret),
		[]string{credentials.botToken, credentials.signingSecret})
}

func (s *slackLiveSetup) confirmVerified() error {
	if _, err := s.term.confirmWithDefault("Verified it in Slack? Deploy continues either way.", true); err != nil {
		return fmt.Errorf("failed to confirm the Slack request URL: %w", err)
	}
	return nil
}

func (s *slackLiveSetup) installation(appID string) (string, bool, error) {
	externalID, ok, err := slackInstallation(s.ctx, s.agentAuth, appID)
	if err != nil {
		return "", false, fmt.Errorf("failed to read the Slack app's workspace from Agent Auth: %w", err)
	}
	return externalID, ok, nil
}

func (s *slackLiveSetup) subscribe(appID, externalID string) error {
	if err := subscribe(s.ctx, s.agentAuth, appID, externalID, s.webhook); err != nil {
		return fmt.Errorf("failed to send the Slack app's events to this Agent Server: %w", err)
	}
	return nil
}

func (s *slackLiveSetup) manifestDir() string { return s.manifests }

func (s *slackLiveSetup) webhookURL() string { return s.webhook }
