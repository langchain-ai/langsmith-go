package mda

// Port of crates/mda/src/deploy/slack_app.rs: which Slack app a Slack channel
// on Trigger Server uses, asked when deploy registers the channel for the
// first time, as the GitHub and Linear channels ask for theirs:
//
//   - one LangSmith creates and manages, in the workspace the user authorized
//     LangSmith in (hosted LangSmith only);
//   - a new one the user creates from the manifest Trigger Server prepares;
//   - one the user already has, pointed at Trigger Server.
//
// The user's own app's bot token and signing secret go to Trigger Server,
// which keeps them in Agent Auth, so a redeploy asks nothing.
// MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET supply them instead of the
// prompts, with or without a terminal.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// slackAppUnattendedMessage is why a new Slack channel cannot get an app
// without a terminal: LangSmith cannot create one here (selfHosted, or not
// offered), or would first need the user to authorize it in Slack.
func slackAppUnattendedMessage(selfHosted bool) string {
	managed := ""
	if !selfHosted {
		managed = " To have LangSmith create and manage the app instead, run `mda deploy` in a terminal once."
	}
	return fmt.Sprintf("This agent's Slack channel needs a Slack app, and without a terminal deploy cannot ask for it. Create one, or use one you have, then set %s and %s in the shell or .env to its bot token and signing secret and run `mda deploy` again.%s", slackBotTokenEnv, slackSigningSecretEnv, managed)
}

// slackAppUnattendedProblem is why a new Slack channel cannot get an app
// without a terminal and without the env credentials, if it cannot: only one
// LangSmith creates in a workspace the user already authorized it in can. An
// unknown manager (nil) is tried.
func slackAppUnattendedProblem(selfHosted bool, manager *SlackManager) (string, bool) {
	switch {
	case manager != nil && manager.State == SlackManagerAuthorized:
		return "", false
	case selfHosted:
		return slackAppUnattendedMessage(true), true
	case manager == nil:
		return "", false
	case manager.State == SlackManagerUnavailable:
		return slackAppUnattendedMessage(true), true
	}
	return slackAppUnattendedMessage(false), true
}

// slackApp is the Slack app a channel is registered with: one LangSmith
// creates and manages, unless customer names one the user owns.
type slackApp struct {
	customer *SlackCustomerApp
}

// isManaged reports whether LangSmith creates and manages the app.
func (a slackApp) isManaged() bool { return a.customer == nil }

// Format prints the app without its credentials, whatever the verb.
func (a slackApp) Format(state fmt.State, _ rune) {
	if a.isManaged() {
		fmt.Fprint(state, "slackApp{managed}")
		return
	}
	fmt.Fprintf(state, "slackApp{%v}", *a.customer)
}

// slackAppSource is one way a Trigger Server channel gets its Slack app.
type slackAppSource int

const (
	slackAppSourceManaged slackAppSource = iota
	slackAppSourceManifest
	slackAppSourceExisting
)

// slackAppOption is one answer to "which Slack app?".
type slackAppOption struct {
	source slackAppSource
	label  string
	hint   string
}

// slackAppChoiceEnv is what choosing an app needs from LangSmith and the
// terminal.
type slackAppChoiceEnv interface {
	interactive() bool
	selfHosted() bool
	// credentialsFromEnv is the user's own app from the CLI-only env vars, or
	// nil.
	credentialsFromEnv() (*SlackCustomerApp, error)
	// manager is whether LangSmith can create the app, and where; nil when
	// unknown.
	manager() *SlackManager
	choose(options []slackAppOption) (slackAppSource, error)
	info(message string) error
	manifest() (any, error)
	showCreatePage(link string) error
	showExistingSettings(settings string) error
	askCredentials() (SlackCustomerApp, error)
}

// chooseSlackApp is which Slack app to register the channel with.
func chooseSlackApp(env slackAppChoiceEnv) (slackApp, error) {
	credentials, err := env.credentialsFromEnv()
	if err != nil {
		return slackApp{}, err
	}
	if credentials != nil {
		return slackApp{customer: credentials}, nil
	}
	selfHosted := env.selfHosted()
	manager := env.manager()
	if !env.interactive() {
		if problem, ok := slackAppUnattendedProblem(selfHosted, manager); ok {
			return slackApp{}, errors.New(problem)
		}
		workspace := ""
		if manager != nil && manager.State == SlackManagerAuthorized {
			workspace = " in " + manager.TeamName
		}
		if err := env.info(fmt.Sprintf("Without a terminal, LangSmith creates and manages this agent's Slack app%s. To use your own app instead, set %s and %s.", workspace, slackBotTokenEnv, slackSigningSecretEnv)); err != nil {
			return slackApp{}, err
		}
		return slackApp{}, nil
	}
	source, err := env.choose(slackAppOptions(selfHosted, manager))
	if err != nil {
		return slackApp{}, err
	}
	if source == slackAppSourceManaged {
		return slackApp{}, nil
	}
	manifest, err := env.manifest()
	if err != nil {
		return slackApp{}, err
	}
	if source == slackAppSourceManifest {
		link, err := slackManifestLink(manifest)
		if err != nil {
			return slackApp{}, err
		}
		if err := env.showCreatePage(link); err != nil {
			return slackApp{}, err
		}
	} else {
		settings, err := slackExistingAppSettings(manifest)
		if err != nil {
			return slackApp{}, err
		}
		if err := env.showExistingSettings(settings); err != nil {
			return slackApp{}, err
		}
	}
	asked, err := env.askCredentials()
	if err != nil {
		return slackApp{}, err
	}
	return slackApp{customer: &asked}, nil
}

// slackAppOptions is the answers deploy offers: LangSmith creates apps on
// hosted LangSmith, and on a self-hosted one only when it already has a
// workspace authorized; it names that workspace.
func slackAppOptions(selfHosted bool, manager *SlackManager) []slackAppOption {
	existing := slackAppOption{slackAppSourceExisting, "Use an existing Slack app", "enter its bot token and signing secret"}
	authorized := manager != nil && manager.State == SlackManagerAuthorized
	if (selfHosted && !authorized) || (manager != nil && manager.State == SlackManagerUnavailable) {
		return []slackAppOption{
			{slackAppSourceManifest, "Create a new Slack app", "recommended: from a manifest LangSmith prepares"},
			existing,
		}
	}
	if authorized {
		return []slackAppOption{
			{slackAppSourceManaged, "Create a new Slack app in " + manager.TeamName, "recommended: LangSmith creates and manages it"},
			existing,
		}
	}
	return []slackAppOption{
		{slackAppSourceManaged, "Let LangSmith create and manage a new Slack app", "recommended: authorize LangSmith in Slack first"},
		{slackAppSourceManifest, "Create a new Slack app yourself", "from a manifest LangSmith prepares"},
		existing,
	}
}

// slackAppCredentialsEnv is the user's own app from the CLI-only env vars:
// both, or neither (nil).
func slackAppCredentialsEnv(env Env) (*SlackCustomerApp, error) {
	credentials, err := slackCredentialsEnv(env)
	if err != nil || credentials == nil {
		return nil, err
	}
	app := slackCustomerApp(*credentials)
	return &app, nil
}

func slackCustomerApp(credentials slackCredentials) SlackCustomerApp {
	return SlackCustomerApp{BotToken: credentials.botToken, SigningSecret: credentials.signingSecret}
}

const (
	// slackSettingsListWidth is the width a wrapped list of events or scopes
	// fits in, after its indent.
	slackSettingsListWidth = 72
	// slackSettingsPad is the indent of a step's detail lines, under the
	// step's text.
	slackSettingsPad = "     "
	// slackSettingsIndent is the indent of a URL or list inside a step.
	slackSettingsIndent = "       "
)

// slackManifestAt is the value at path in a manifest, whose objects are
// *OrderedObject (as SlackAppManifest returns them) or map[string]any.
func slackManifestAt(manifest any, path ...string) (any, bool) {
	current := manifest
	for _, key := range path {
		var next any
		var ok bool
		switch object := current.(type) {
		case *OrderedObject:
			next, ok = object.Get(key)
		case map[string]any:
			next, ok = object[key]
		}
		if !ok {
			return nil, false
		}
		current = next
	}
	return current, true
}

func hasControl(value string) bool { return strings.ContainsFunc(value, unicode.IsControl) }

// slackExistingAppSettings is what an existing app must be set to for Trigger
// Server to receive its events, from the manifest Trigger Server would create
// the app with, as numbered steps in the order of the app's settings sidebar.
// Trigger Server cannot change an app it doesn't manage, so the user sets
// these in Slack.
func slackExistingAppSettings(manifest any) (string, error) {
	text := func(path ...string) (string, bool) {
		value, _ := slackManifestAt(manifest, path...)
		found, ok := value.(string)
		return found, ok && !hasControl(found)
	}
	list := func(path ...string) ([]string, bool) {
		value, _ := slackManifestAt(manifest, path...)
		var found []string
		switch items := value.(type) {
		case []any:
			for _, item := range items {
				if entry, ok := item.(string); ok && !hasControl(entry) {
					found = append(found, entry)
				}
			}
		case []string:
			for _, entry := range items {
				if !hasControl(entry) {
					found = append(found, entry)
				}
			}
		}
		return found, len(found) > 0
	}
	eventsURL, hasEventsURL := text("settings", "event_subscriptions", "request_url")
	events, hasEvents := list("settings", "event_subscriptions", "bot_events")
	interactivityURL, hasInteractivityURL := text("settings", "interactivity", "request_url")
	scopes, hasScopes := list("oauth_config", "scopes", "bot")
	if !hasEventsURL || !hasEvents || !hasInteractivityURL || !hasScopes {
		return "", errors.New("Trigger Server returned an incomplete Slack app manifest.")
	}

	steps := []string{
		"Socket Mode: turn it off if it is on. Slack sends events to a URL only without it.",
		"Event Subscriptions: turn on Enable Events and set the Request URL to\n" +
			slackSettingsIndent + eventsURL + "\n" +
			slackSettingsPad + "Under Subscribe to bot events, add\n" + wrapList(events, slackSettingsIndent),
		"Interactivity & Shortcuts: turn on Interactivity and set the Request URL to\n" +
			slackSettingsIndent + interactivityURL,
	}
	if enabled, _ := slackManifestAt(manifest, "features", "app_home", "messages_tab_enabled"); enabled == true {
		steps = append(steps, "App Home: turn on the Messages Tab and allow users to send messages from it, so people can DM the agent.")
	}
	if _, ok := slackManifestAt(manifest, "features", "agent_view"); ok {
		steps = append(steps, "Agents & AI Apps: turn it on, so Slack shows the agent's progress and a Stop button.")
	}
	steps = append(steps, "OAuth & Permissions: under Bot Token Scopes, add\n"+wrapList(scopes, slackSettingsIndent)+"\n"+
		slackSettingsPad+"Then click Reinstall to Workspace at the top of the page.")

	var message strings.Builder
	message.WriteString("Set up your Slack app at " + slackAppsURL + ": pick the app, then open each page below from its sidebar.\n")
	for index, step := range steps {
		fmt.Fprintf(&message, "\n  %d. %s", index+1, step)
	}
	message.WriteString("\n\nThen copy the app's Bot User OAuth Token (OAuth & Permissions, starts with xoxb-) " +
		"and its Signing Secret (Basic Information, under App Credentials) into the prompts " +
		"below. Slack sends an app's events to one URL, so anything else that receives this " +
		"app's events now stops receiving them.")
	return message.String(), nil
}

// wrapList is items joined by commas, wrapped to lines that start with indent.
func wrapList(items []string, indent string) string {
	lines := []string{""}
	for index, item := range items {
		if index+1 < len(items) {
			item += ","
		}
		last := len(lines) - 1
		switch {
		case lines[last] != "" && len(lines[last])+1+len(item) > slackSettingsListWidth:
			lines = append(lines, item)
		case lines[last] != "":
			lines[last] += " " + item
		default:
			lines[last] = item
		}
	}
	for index, line := range lines {
		lines[index] = indent + line
	}
	return strings.Join(lines, "\n")
}

// slackLiveChoice is the choice as deploy asks it. It lives for one choice,
// so it carries that call's context.
type slackLiveChoice struct {
	ctx        context.Context
	term       *Terminal
	client     *Client
	slack      *SlackChannelSetup
	env        Env
	isTerminal bool
}

func newSlackLiveChoice(ctx context.Context, term *Terminal, client *Client, slack *SlackChannelSetup, env Env, interactive bool) *slackLiveChoice {
	return &slackLiveChoice{ctx: ctx, term: term, client: client, slack: slack, env: env, isTerminal: interactive}
}

func (c *slackLiveChoice) interactive() bool { return c.isTerminal }

func (c *slackLiveChoice) selfHosted() bool { return c.client.IsSelfHosted() }

func (c *slackLiveChoice) credentialsFromEnv() (*SlackCustomerApp, error) {
	credentials, err := slackAppCredentialsEnv(c.env)
	if err != nil {
		return nil, err
	}
	if credentials != nil {
		logInfo(c.term.Stderr, envAppNotice("Slack app", "LangSmith", []string{slackBotTokenEnv, slackSigningSecretEnv}))
	}
	return credentials, nil
}

func (c *slackLiveChoice) manager() *SlackManager {
	// Not knowing only drops the workspace's name from the choice.
	manager, err := c.client.SlackManager(c.ctx)
	if err != nil {
		logWarning(c.term.Stderr, fmt.Sprintf("Could not check whether LangSmith can create Slack apps for you: %v", err))
		return nil
	}
	return manager
}

func (c *slackLiveChoice) choose(options []slackAppOption) (slackAppSource, error) {
	offered := make([]selectOption, 0, len(options))
	for _, option := range options {
		offered = append(offered, selectOption{label: option.label, hint: option.hint})
	}
	choice, err := c.term.selectOne("This agent's Slack channel needs a Slack app", offered)
	if err != nil {
		return 0, fmt.Errorf("failed to choose a Slack app: %w", err)
	}
	return options[choice].source, nil
}

func (c *slackLiveChoice) info(message string) error {
	logInfo(c.term.Stderr, message)
	return nil
}

func (c *slackLiveChoice) manifest() (any, error) {
	return c.client.SlackAppManifest(c.ctx, c.slack.App, c.slack.Options)
}

func (c *slackLiveChoice) showCreatePage(link string) error {
	logStepText(c.term.Stderr, fmt.Sprintf("Create the Slack app for this agent in your browser: Slack opens with the app filled in. If your browser does not open, visit:\n%s\nInstall the app to your workspace, then copy its Bot User OAuth Token (OAuth & Permissions) and Signing Secret (Basic Information) into the prompts below.", link))
	c.term.openBrowser(link)
	return nil
}

func (c *slackLiveChoice) showExistingSettings(settings string) error {
	logStepText(c.term.Stderr, settings)
	c.term.openBrowser(slackAppsURL)
	return nil
}

func (c *slackLiveChoice) askCredentials() (SlackCustomerApp, error) {
	credentials, err := askSlackCredentials(c.term)
	if err != nil {
		return SlackCustomerApp{}, err
	}
	return slackCustomerApp(credentials), nil
}
