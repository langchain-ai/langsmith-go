package mda

import (
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"
)

type fakeSlackChoice struct {
	isInteractive    bool
	isSelfHosted     bool
	envCredentials   *SlackCustomerApp
	slackManager     *SlackManager
	answer           *slackAppSource
	offered          []slackAppOption
	createPage       string
	existingSettings string
	askedCredentials bool
	askedManager     bool
	notes            []string
}

func testSlackCustomerApp() SlackCustomerApp {
	return SlackCustomerApp{BotToken: "xoxb-test", SigningSecret: "signing-test"}
}

const testTriggerManifest = `{
	"display_information": {"name": "Support"},
	"oauth_config": {"scopes": {"bot": ["chat:write", "channels:history"]}},
	"settings": {
		"event_subscriptions": {
			"request_url": "https://triggers.example/v1/triggers/webhooks/template",
			"bot_events": ["app_mention", "message.im"]
		},
		"interactivity": {
			"is_enabled": true,
			"request_url": "https://triggers.example/v1/triggers/webhooks/slack-custom-app/interactivity"
		}
	}
}`

func testSlackTriggerManifest(t *testing.T) *OrderedObject {
	t.Helper()
	manifest, err := parseSerdeJSON(testTriggerManifest)
	if err != nil {
		t.Fatal(err)
	}
	return manifest.(*OrderedObject)
}

func (f *fakeSlackChoice) interactive() bool { return f.isInteractive }

func (f *fakeSlackChoice) selfHosted() bool { return f.isSelfHosted }

func (f *fakeSlackChoice) credentialsFromEnv() (*SlackCustomerApp, error) {
	return f.envCredentials, nil
}

func (f *fakeSlackChoice) manager() *SlackManager {
	f.askedManager = true
	return f.slackManager
}

func (f *fakeSlackChoice) choose(options []slackAppOption) (slackAppSource, error) {
	f.offered = options
	if f.answer == nil {
		return 0, errors.New("no answer")
	}
	return *f.answer, nil
}

func (f *fakeSlackChoice) info(message string) error {
	f.notes = append(f.notes, message)
	return nil
}

func (f *fakeSlackChoice) manifest() (any, error) {
	return parseSerdeJSON(testTriggerManifest)
}

func (f *fakeSlackChoice) showCreatePage(link string) error {
	f.createPage = link
	return nil
}

func (f *fakeSlackChoice) showExistingSettings(settings string) error {
	f.existingSettings = settings
	return nil
}

func (f *fakeSlackChoice) askCredentials() (SlackCustomerApp, error) {
	f.askedCredentials = true
	return testSlackCustomerApp(), nil
}

func slackOptionSources(options []slackAppOption) []slackAppSource {
	var sources []slackAppSource
	for _, option := range options {
		sources = append(sources, option.source)
	}
	return sources
}

func slackAnswer(source slackAppSource) *slackAppSource { return &source }

var (
	slackAuthorizedInAcme = &SlackManager{State: SlackManagerAuthorized, TeamName: "Acme"}
	slackNotAuthorized    = &SlackManager{State: SlackManagerNotAuthorized}
	slackUnavailable      = &SlackManager{State: SlackManagerUnavailable}
)

func TestSlackEnvCredentialsNeedNoQuestion(t *testing.T) {
	credentials := testSlackCustomerApp()
	env := &fakeSlackChoice{isInteractive: true, envCredentials: &credentials}
	app, err := chooseSlackApp(env)
	if err != nil || app.isManaged() || app.customer.BotToken != "xoxb-test" {
		t.Fatalf("app = %+v, err = %v", app, err)
	}
	if len(env.offered) != 0 || env.askedManager {
		t.Fatalf("offered = %v, askedManager = %v", env.offered, env.askedManager)
	}
}

func TestUnattendedHostedDeployCreatesAManagedAppInAnAuthorizedWorkspace(t *testing.T) {
	for _, manager := range []*SlackManager{slackAuthorizedInAcme, nil} {
		env := &fakeSlackChoice{slackManager: manager}
		app, err := chooseSlackApp(env)
		if err != nil || !app.isManaged() || !env.askedManager {
			t.Fatalf("app = %+v, err = %v", app, err)
		}
		// Not silently: it says so, and how to use your own app.
		if len(env.notes) != 1 || !strings.Contains(env.notes[0], slackBotTokenEnv) {
			t.Fatalf("notes = %v", env.notes)
		}
		if named := strings.Contains(env.notes[0], "Slack app in Acme."); named != (manager != nil) {
			t.Fatalf("notes = %v", env.notes)
		}
	}
}

func TestUnattendedHostedDeployThatNeedsAuthorizationFailsWithTheEnvHint(t *testing.T) {
	for _, manager := range []*SlackManager{slackNotAuthorized, slackUnavailable} {
		_, err := chooseSlackApp(&fakeSlackChoice{slackManager: manager})
		if err == nil {
			t.Fatal("no error")
		}
		for _, want := range []string{slackBotTokenEnv, "in the shell or .env", "run `mda deploy` again"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q lacks %q", err, want)
			}
		}
	}
	if problem, ok := slackAppUnattendedProblem(false, slackNotAuthorized); !ok || !strings.Contains(problem, "in a terminal once") {
		t.Fatalf("problem = %q", problem)
	}
	if problem, ok := slackAppUnattendedProblem(false, slackUnavailable); !ok || strings.Contains(problem, "in a terminal once") {
		t.Fatalf("problem = %q", problem)
	}
}

func TestUnattendedSelfHostedDeployNeedsTheEnvCredentials(t *testing.T) {
	_, err := chooseSlackApp(&fakeSlackChoice{isSelfHosted: true})
	if err == nil || !strings.Contains(err.Error(), slackBotTokenEnv) || !strings.Contains(err.Error(), slackSigningSecretEnv) {
		t.Fatalf("err = %v", err)
	}
}

func TestHostedWithAnAuthorizedWorkspaceOffersIt(t *testing.T) {
	env := &fakeSlackChoice{isInteractive: true, slackManager: slackAuthorizedInAcme, answer: slackAnswer(slackAppSourceManaged)}
	app, err := chooseSlackApp(env)
	if err != nil || !app.isManaged() {
		t.Fatalf("app = %+v, err = %v", app, err)
	}
	if !reflect.DeepEqual(slackOptionSources(env.offered), []slackAppSource{slackAppSourceManaged, slackAppSourceExisting}) {
		t.Fatalf("offered = %+v", env.offered)
	}
	if env.offered[0].label != "Create a new Slack app in Acme" || env.askedCredentials {
		t.Fatalf("offered = %+v", env.offered)
	}
}

func TestHostedWithoutAuthorizationOffersAllThree(t *testing.T) {
	for _, manager := range []*SlackManager{slackNotAuthorized, nil} {
		options := slackAppOptions(false, manager)
		if !reflect.DeepEqual(slackOptionSources(options), []slackAppSource{slackAppSourceManaged, slackAppSourceManifest, slackAppSourceExisting}) {
			t.Fatalf("options = %+v", options)
		}
		if options[0].label != "Let LangSmith create and manage a new Slack app" {
			t.Fatalf("options = %+v", options)
		}
	}
}

func TestWithoutAppManagementOnlyTheUsersOwnAppIsOffered(t *testing.T) {
	for _, tc := range []struct {
		selfHosted bool
		manager    *SlackManager
	}{{true, nil}, {false, slackUnavailable}} {
		options := slackAppOptions(tc.selfHosted, tc.manager)
		if !reflect.DeepEqual(slackOptionSources(options), []slackAppSource{slackAppSourceManifest, slackAppSourceExisting}) {
			t.Fatalf("options = %+v", options)
		}
	}
}

func TestSelfHostedOffersAManagedAppOnlyInAnAuthorizedWorkspace(t *testing.T) {
	options := slackAppOptions(true, slackNotAuthorized)
	if !reflect.DeepEqual(slackOptionSources(options), []slackAppSource{slackAppSourceManifest, slackAppSourceExisting}) {
		t.Fatalf("options = %+v", options)
	}
	env := &fakeSlackChoice{isSelfHosted: true, slackManager: slackAuthorizedInAcme}
	app, err := chooseSlackApp(env)
	if err != nil || !app.isManaged() || !env.askedManager {
		t.Fatalf("app = %+v, err = %v", app, err)
	}
}

func TestANewAppOpensSlackWithTheManifestThenAsksItsCredentials(t *testing.T) {
	env := &fakeSlackChoice{isInteractive: true, isSelfHosted: true, answer: slackAnswer(slackAppSourceManifest)}
	app, err := chooseSlackApp(env)
	if err != nil || app.isManaged() {
		t.Fatalf("app = %+v, err = %v", app, err)
	}
	link, err := url.Parse(env.createPage)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := parseSerdeJSON(link.Query().Get("manifest_json"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sent, any(testSlackTriggerManifest(t))) {
		t.Fatalf("manifest_json = %s", link.Query().Get("manifest_json"))
	}
	if !strings.HasPrefix(env.createPage, "https://api.slack.com/apps?new_app=1&manifest_json=%7B%22display_information%22%3A%7B%22name%22%3A%22Support%22%7D%2C") {
		t.Fatalf("link = %s", env.createPage)
	}
	if !env.askedCredentials {
		t.Fatal("credentials were not asked")
	}
}

func TestAnExistingAppIsToldWhereToPointThenAskedItsCredentials(t *testing.T) {
	env := &fakeSlackChoice{isInteractive: true, answer: slackAnswer(slackAppSourceExisting)}
	app, err := chooseSlackApp(env)
	if err != nil || app.isManaged() {
		t.Fatalf("app = %+v, err = %v", app, err)
	}
	settings := env.existingSettings
	for _, want := range []string{
		"Request URL to\n       https://triggers.example/v1/triggers/webhooks/template\n",
		"bot events, add\n       app_mention, message.im\n",
		"Request URL to\n       https://triggers.example/v1/triggers/webhooks/slack-custom-app/interactivity\n",
		"Bot Token Scopes, add\n       chat:write, channels:history\n",
		"  1. Socket Mode",
	} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings lack %q:\n%s", want, settings)
		}
	}
	if strings.Contains(settings, "App Home") || strings.Contains(settings, "Agents & AI Apps") {
		t.Fatalf("settings = %s", settings)
	}
	if !env.askedCredentials {
		t.Fatal("credentials were not asked")
	}
}

func TestExistingAppSettingsReadAsTheSteps(t *testing.T) {
	settings, err := slackExistingAppSettings(testSlackTriggerManifest(t))
	if err != nil {
		t.Fatal(err)
	}
	const want = "Set up your Slack app at https://api.slack.com/apps: pick the app, then open each page below from its sidebar.\n" +
		"\n  1. Socket Mode: turn it off if it is on. Slack sends events to a URL only without it." +
		"\n  2. Event Subscriptions: turn on Enable Events and set the Request URL to\n" +
		"       https://triggers.example/v1/triggers/webhooks/template\n" +
		"     Under Subscribe to bot events, add\n" +
		"       app_mention, message.im" +
		"\n  3. Interactivity & Shortcuts: turn on Interactivity and set the Request URL to\n" +
		"       https://triggers.example/v1/triggers/webhooks/slack-custom-app/interactivity" +
		"\n  4. OAuth & Permissions: under Bot Token Scopes, add\n" +
		"       chat:write, channels:history\n" +
		"     Then click Reinstall to Workspace at the top of the page." +
		"\n\nThen copy the app's Bot User OAuth Token (OAuth & Permissions, starts with xoxb-) and its Signing Secret (Basic Information, under App Credentials) into the prompts below. Slack sends an app's events to one URL, so anything else that receives this app's events now stops receiving them."
	if settings != want {
		t.Fatalf("settings =\n%s", settings)
	}
}

func TestExistingAppSettingsCoverDMsAndAgentViewWhenTheManifestAsks(t *testing.T) {
	manifest := testSlackTriggerManifest(t)
	manifest.Set("features", orderedObjectOf(
		"app_home", orderedObjectOf("messages_tab_enabled", true),
		"agent_view", orderedObjectOf("agent_description", "Support"),
	))
	settings, err := slackExistingAppSettings(manifest)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"  4. App Home: turn on the Messages Tab", "  5. Agents & AI Apps: turn it on", "  6. OAuth & Permissions"} {
		if !strings.Contains(settings, want) {
			t.Errorf("settings lack %q:\n%s", want, settings)
		}
	}
}

func TestSettingsListsWrapOnWholeItems(t *testing.T) {
	scopes := make([]string, 8)
	for index := range scopes {
		scopes[index] = "channels:history"
	}
	lines := strings.Split(wrapList(scopes, "  "), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %q", lines)
	}
	for _, line := range lines {
		if !strings.HasPrefix(line, "  channels:history") || len(line) > 2+slackSettingsListWidth {
			t.Errorf("line = %q", line)
		}
	}
	if !strings.HasSuffix(lines[1], "channels:history") {
		t.Fatalf("lines = %q", lines)
	}
}

func TestExistingAppSettingsNeedACompleteManifest(t *testing.T) {
	incomplete := testSlackTriggerManifest(t)
	settings, _ := incomplete.object("settings")
	settings.SwapRemove("interactivity")
	if _, err := slackExistingAppSettings(incomplete); err == nil || err.Error() != "Trigger Server returned an incomplete Slack app manifest." {
		t.Fatalf("err = %v", err)
	}
}

func TestSlackCustomerAppCredentialsNeverPrint(t *testing.T) {
	app := testSlackCustomerApp()
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, printed := range []string{fmt.Sprintf(verb, app), fmt.Sprintf(verb, &app), fmt.Sprintf(verb, slackApp{customer: &app}), fmt.Sprintf(verb, &SlackChannelSetup{CustomerApp: &app})} {
			if strings.Contains(printed, "xoxb-test") || strings.Contains(printed, "signing-test") {
				t.Errorf("%s printed %q", verb, printed)
			}
		}
	}
}

func TestSlackLiveChoiceAsksLangSmithAndTheTerminal(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Path == pathTriggerSlackAppManager {
			return 200, `{"authorized":true,"team_name":"Acme"}`
		}
		return 200, testTriggerManifest
	})
	var shown strings.Builder
	opened := ""
	term := &Terminal{Stdin: strings.NewReader("2\n"), Stderr: &shown, OpenBrowser: func(url string) { opened = url }}
	setup := &SlackChannelSetup{App: testSlackChannelApp()}
	choice := newSlackLiveChoice(t.Context(), term, stubClient(t, stub), setup, fileEnv(), true)

	if manager := choice.manager(); !reflect.DeepEqual(manager, slackAuthorizedInAcme) {
		t.Fatalf("manager = %+v", manager)
	}
	source, err := choice.choose(slackAppOptions(choice.selfHosted(), slackAuthorizedInAcme))
	if err != nil || source != slackAppSourceExisting {
		t.Fatalf("source = %v, err = %v", source, err)
	}
	if !strings.Contains(shown.String(), "1. Create a new Slack app in Acme (recommended: LangSmith creates and manages it)") {
		t.Fatalf("shown = %q", shown.String())
	}
	manifest, err := choice.manifest()
	if err != nil || !reflect.DeepEqual(manifest, any(testSlackTriggerManifest(t))) {
		t.Fatalf("manifest = %#v, err = %v", manifest, err)
	}
	if err := choice.showExistingSettings("steps"); err != nil || opened != slackAppsURL {
		t.Fatalf("opened = %q, err = %v", opened, err)
	}

	fromEnv := newSlackLiveChoice(t.Context(), term, stubClient(t, stub), setup,
		fileEnv(slackBotTokenEnv, "xoxb-1", slackSigningSecretEnv, "sign"), false)
	credentials, err := fromEnv.credentialsFromEnv()
	if err != nil || credentials == nil || credentials.BotToken != "xoxb-1" || credentials.SigningSecret != "sign" {
		t.Fatalf("credentials = %v, err = %v", credentials, err)
	}
	if !strings.Contains(shown.String(), "Using the Slack app from MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET. LangSmith keeps its credentials") {
		t.Fatalf("shown = %q", shown.String())
	}
}
