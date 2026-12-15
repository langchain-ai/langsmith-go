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

// slackChannelAppSource is where the Slack app comes from when the
// deployment's app is pending.
type slackChannelAppSource int

const (
	// slackChannelAppNew is one the user creates from the manifest deploy
	// writes.
	slackChannelAppNew slackChannelAppSource = iota
	// slackChannelAppExisting is one the user has, pointed at the Channel
	// Service.
	slackChannelAppExisting
)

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
	chooseAppSource() (slackChannelAppSource, error)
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
	if credentials != nil || target.interactive {
		return nil
	}
	// An app with its credentials stored only needs its subscription.
	if target.deploymentID != "" {
		agentAuth, err := agentAuth(target.client, target.env)
		if err != nil {
			return err
		}
		app, err := deploymentApp(ctx, agentAuth, target.deploymentID, slackAppProvider)
		if err != nil {
			return fmt.Errorf("failed to check the Slack app before deploying: %w", err)
		}
		if app != nil && !app.IsPending() {
			return nil
		}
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
	var app AgentAuthApp
	if current != nil {
		app = *current
	} else {
		created, err := env.createPendingApp()
		if err != nil {
			return err
		}
		app = created
	}
	if app.IsPending() {
		if err := installSlackApp(env, channel, app.ID); err != nil {
			return err
		}
	}
	externalID, ok, err := env.installation(app.ID)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("Agent Auth has this Agent Server's Slack app but no Slack workspace it is installed in. Install the app to your workspace in Slack, then run `mda deploy` again.")
	}
	return env.subscribe(app.ID, externalID)
}

// installSlackApp has the user create or update the Slack app, then completes
// the pending app with its credentials.
func installSlackApp(env slackSetupEnv, channel *slackChannel, appID string) error {
	ingress, err := env.ingressURL(appID)
	if err != nil {
		return err
	}
	envCredentials, err := env.credentialsFromEnv()
	if err != nil {
		return err
	}
	source := slackChannelAppExisting
	switch {
	case envCredentials != nil:
	case env.interactive():
		if source, err = env.chooseAppSource(); err != nil {
			return err
		}
	default:
		return errors.New(slackChannelUnattendedMessage())
	}
	ask := envCredentials == nil
	switch source {
	case slackChannelAppNew:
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
	case slackChannelAppExisting:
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
	env          Env
}

func (s *slackLiveSetup) interactive() bool { return s.isTerminal }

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

func (s *slackLiveSetup) chooseAppSource() (slackChannelAppSource, error) {
	choice, err := s.term.selectOne("This agent's Slack channel needs a Slack app", []selectOption{
		{label: "Create a new Slack app", hint: "recommended: deploy opens Slack's create page, filled in"},
		{label: "Use a Slack app you already have", hint: "enter its bot token and signing secret"},
	})
	if err != nil {
		return 0, fmt.Errorf("failed to choose a Slack app: %w", err)
	}
	return []slackChannelAppSource{slackChannelAppNew, slackChannelAppExisting}[choice], nil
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
