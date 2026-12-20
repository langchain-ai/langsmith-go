package mda

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	slackTestDeployment = "dep-1"
	slackTestIngress    = "https://ls.example/v2/channels/ingress/tenant-1/slack/app-1"
	slackTestEventsURL  = "https://ls.example/v2/channels/ingress/tenant-1/slack/app-1/events"
	slackTestWebhook    = "https://agent.example/channels/slack/events"
)

func testSlackManifest(name, transport string) map[string]any {
	manifest := testChannelManifest(name)
	if transport != "" {
		manifest["transport"] = transport
	}
	return manifest
}

func testSlackChannel(t *testing.T) *slackChannel {
	t.Helper()
	channel, err := prepareSlackChannel(ChannelRequirements{"slack": testSlackManifest("slack", "")}, "agent")
	if err != nil || channel == nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
	return channel
}

func testSlackApp(status string) *AgentAuthApp {
	return &AgentAuthApp{ID: "app-1", Provider: "slack", Source: "existing", Slug: "mda/slack-app/dep-1", Status: status}
}

func testSlackCredentials() slackCredentials {
	return slackCredentials{botToken: "xoxb-secret", signingSecret: "sign-secret"}
}

func readSlackManifest(t *testing.T, file string) *OrderedObject {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := parseSerdeJSON(string(text))
	if err != nil {
		t.Fatal(err)
	}
	return manifest.(*OrderedObject)
}

func slackManifestValue(t *testing.T, manifest any, path ...string) any {
	t.Helper()
	value, ok := slackManifestAt(manifest, path...)
	if !ok {
		t.Fatalf("manifest has no %s", strings.Join(path, "."))
	}
	return value
}

func TestOnlyTheChannelWithoutATransportIsOnTheChannelService(t *testing.T) {
	trigger := ChannelRequirements{"slack": testSlackManifest("slack", "trigger_server")}
	if channel, err := prepareSlackChannel(trigger, "agent"); err != nil || channel != nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
	if got := testSlackChannel(t); *got != (slackChannel{eventsPath: "/channels/slack/events", appName: "agent"}) {
		t.Fatalf("channel = %+v", got)
	}
	long, err := prepareSlackChannel(ChannelRequirements{"slack": testSlackManifest("slack", "")}, strings.Repeat("é", 40))
	if err != nil || long.appName != strings.Repeat("é", 35) {
		t.Fatalf("channel = %+v, err = %v", long, err)
	}

	two := ChannelRequirements{"slack": testSlackManifest("slack", ""), "support": testSlackManifest("support", "")}
	if _, err := prepareSlackChannel(two, "agent"); err == nil || !strings.Contains(err.Error(), "only one Slack channel") {
		t.Fatalf("err = %v", err)
	}
}

func TestTheNewAppsManifestSendsEventsToTheIngress(t *testing.T) {
	manifest := slackNewAppManifest("agent", slackTestIngress)
	for _, tc := range []struct {
		want any
		path []string
	}{
		{slackTestEventsURL, []string{"settings", "event_subscriptions", "request_url"}},
		{slackBotEvents, []string{"settings", "event_subscriptions", "bot_events"}},
		{false, []string{"settings", "socket_mode_enabled"}},
		{false, []string{"settings", "token_rotation_enabled"}},
		{true, []string{"settings", "interactivity", "is_enabled"}},
		{slackTestIngress + "/interactivity", []string{"settings", "interactivity", "request_url"}},
		{true, []string{"features", "app_home", "messages_tab_enabled"}},
		{false, []string{"features", "app_home", "messages_tab_read_only_enabled"}},
		{slackBotScopes, []string{"oauth_config", "scopes", "bot"}},
		{"agent", []string{"display_information", "name"}},
	} {
		if got := slackManifestValue(t, manifest, tc.path...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s = %v, want %v", strings.Join(tc.path, "."), got, tc.want)
		}
	}
	if _, ok := slackManifestValue(t, manifest, "features", "assistant_view").(*OrderedObject); !ok {
		t.Fatal("assistant_view is not an object")
	}
	if len(slackBotEvents) != 20 || len(slackBotScopes) != 25 {
		t.Fatalf("%d events, %d scopes", len(slackBotEvents), len(slackBotScopes))
	}
	// The manifest is written as serde_json writes it, key order included.
	compact, err := serdeJSONCompact(slackNewAppManifest("a<b>&c", "https://i"))
	if err != nil {
		t.Fatal(err)
	}
	const start = `{"display_information":{"name":"a<b>&c"},"features":{"app_home":{"home_tab_enabled":false,"messages_tab_enabled":true,"messages_tab_read_only_enabled":false},"bot_user":{"display_name":"a<b>&c","always_online":true},"assistant_view":{"assistant_description":"a<b>&c"}},"oauth_config":{"scopes":{"bot":["app_mentions:read",`
	const end = `"settings":{"event_subscriptions":{"request_url":"https://i/events","bot_events":["app_mention","assistant_thread_started","assistant_thread_context_changed","agent_session_stopped","link_shared","message.channels","message.groups","message.im","message.mpim","reaction_added","reaction_removed","channel_created","channel_rename","channel_archive","channel_unarchive","channel_deleted","group_rename","group_archive","group_unarchive","group_deleted"]},"interactivity":{"is_enabled":true,"request_url":"https://i/interactivity"},"socket_mode_enabled":false,"org_deploy_enabled":false,"token_rotation_enabled":false}}`
	if !strings.HasPrefix(compact, start) || !strings.HasSuffix(compact, end) {
		t.Fatalf("manifest = %s", compact)
	}
}

func TestAnExistingAppGetsOnlyWhatToMergeIn(t *testing.T) {
	update := slackExistingAppUpdate(slackTestIngress)
	if !reflect.DeepEqual(update.Keys(), []string{"oauth_config", "settings"}) {
		t.Fatalf("keys = %v", update.Keys())
	}
	for _, tc := range []struct {
		want any
		path []string
	}{
		{false, []string{"settings", "socket_mode_enabled"}},
		{slackTestEventsURL, []string{"settings", "event_subscriptions", "request_url"}},
		{slackTestIngress + "/interactivity", []string{"settings", "interactivity", "request_url"}},
		{slackBotScopes, []string{"oauth_config", "scopes", "bot"}},
	} {
		if got := slackManifestValue(t, update, tc.path...); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s = %v, want %v", strings.Join(tc.path, "."), got, tc.want)
		}
	}
}

func TestTheIngressURLNamesTheWorkspaceAndApp(t *testing.T) {
	if got := channelIngressURL("https://ls.example/", "tenant-1", slackAppProvider, "app-1"); got != slackTestIngress {
		t.Fatalf("ingress = %q", got)
	}
	c := testClient(t, "https://api.example", "https://api.example", "")
	if got, err := ingressBase(c, fileEnv()); err != nil || got != "https://api.example" {
		t.Fatalf("base = %q, err = %v", got, err)
	}
	if got, err := ingressBase(c, fileEnv(channelIngressURLEnv, "https://tunnel.example/")); err != nil || got != "https://tunnel.example" {
		t.Fatalf("base = %q, err = %v", got, err)
	}
}

func TestAppIngressURLNeedsTheWorkspaceOfTheCredentials(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"tenant_id":"tenant-1"}`})
	got, err := appIngressURL(context.Background(), stubClient(t, stub), fileEnv(channelIngressURLEnv, "https://ls.example"), slackAppProvider, slackAppDisplayName, "app-1")
	if err != nil || got != slackTestIngress {
		t.Fatalf("ingress = %q, err = %v", got, err)
	}
	for env, key := range map[string]string{"": "the LangSmith API key", agentAuthURLEnv: "the Agent Auth key in MDA_AGENT_AUTH_API_KEY"} {
		stub = sequenceStub(t, cannedResponse{500, `{}`})
		_, err = appIngressURL(context.Background(), stubClient(t, stub), fileEnv(env, "http://localhost:1980"), slackAppProvider, slackAppDisplayName, "app-1")
		want := "Could not look up which workspace " + key + " belongs to, which the Slack app's events URL needs. Run `mda deploy` again."
		if err == nil || err.Error() != want {
			t.Errorf("err = %v", err)
		}
	}
}

func TestStatusNeedsSetupUntilTheInstallationIsSubscribed(t *testing.T) {
	for _, tc := range []struct {
		app        *AgentAuthApp
		subscribed bool
		state      channelState
		needs      string
	}{
		{nil, false, channelStateNeedsSetup, "No Slack app"},
		{testSlackApp("pending"), false, channelStateNeedsSetup, "not stored"},
		{testSlackApp("active"), false, channelStateNeedsSetup, "not sent"},
		{testSlackApp("active"), true, channelStateReady, ""},
	} {
		status := slackAppStatus(tc.app, tc.subscribed)
		if status.state != tc.state || !strings.Contains(status.needs, tc.needs) {
			t.Errorf("status = %+v, want %+v", status, tc)
		}
	}
	if ready := slackAppStatus(testSlackApp("active"), true); ready != channelReady || ready == channelNoApp {
		t.Fatalf("a subscribed app is %+v", ready)
	}
}

func TestStatusReadsTheAppItsInstallationAndSubscriptions(t *testing.T) {
	apps := func(status string) cannedResponse {
		return cannedResponse{200, `[{"id":"app-2","provider":"github","slug":"g"},{"id":"app-1","provider":"slack","slug":"s","status":"` + status + `"}]`}
	}
	installed := cannedResponse{200, `{"items":[{"external_id":"T123"}]}`}
	one := cannedResponse{200, `{"items":[{"id":"sub-1","destination":{"url":"` + slackTestWebhook + `"}}]}`}
	none := cannedResponse{200, `{"items":[]}`}
	for name, tc := range map[string]struct {
		responses []cannedResponse
		state     channelState
		requests  int
	}{
		"subscribed":   {[]cannedResponse{apps("active"), installed, one}, channelStateReady, 3},
		"unsubscribed": {[]cannedResponse{apps("active"), installed, none}, channelStateNeedsSetup, 3},
		// A pending app is not asked for its installation.
		"pending": {[]cannedResponse{apps("pending")}, channelStateNeedsSetup, 1},
		"no app":  {[]cannedResponse{{200, `[]`}}, channelStateNeedsSetup, 1},
	} {
		stub := sequenceStub(t, tc.responses...)
		status, err := testSlackChannel(t).status(context.Background(), stubClient(t, stub), slackTestDeployment, fileEnv())
		if err != nil || status.state != tc.state || len(stub.recorded()) != tc.requests {
			t.Errorf("%s: status = %+v, err = %v, %d requests", name, status, err, len(stub.recorded()))
		}
	}
}

func slackPreflight(t *testing.T, env Env, interactive bool, deploymentID, base string) error {
	t.Helper()
	if base == "" {
		base = "http://unused.invalid"
	}
	return testSlackChannel(t).preflight(context.Background(), &preflightTarget{
		client:         testClient(t, base, base, ""),
		deploymentID:   deploymentID,
		agentServerURL: "",
		env:            env,
		interactive:    interactive,
	})
}

func TestPreflightNeedsCredentialsOnlyWithoutATerminalForAnAppWithoutThem(t *testing.T) {
	none := fileEnv()
	err := slackPreflight(t, none, false, "", "")
	if err == nil || !strings.Contains(err.Error(), slackBotTokenEnv) || !strings.Contains(err.Error(), slackSigningSecretEnv) {
		t.Fatalf("err = %v", err)
	}
	if err := slackPreflight(t, none, true, "", ""); err != nil {
		t.Fatal(err)
	}
	creds := fileEnv(slackBotTokenEnv, "xoxb-1", slackSigningSecretEnv, "sign")
	if err := slackPreflight(t, creds, false, "", ""); err != nil {
		t.Fatal(err)
	}

	stub := sequenceStub(t, cannedResponse{200, `[{"id":"app-1","provider":"slack","slug":"s","status":"active"}]`})
	if err := slackPreflight(t, none, false, slackTestDeployment, stub.URL); err != nil {
		t.Fatal(err)
	}
	stub = sequenceStub(t, cannedResponse{200, `[{"id":"app-1","provider":"slack","slug":"s","status":"pending"}]`})
	if err := slackPreflight(t, none, false, slackTestDeployment, stub.URL); err == nil {
		t.Fatal("a pending app passed preflight")
	}
	stub = sequenceStub(t, cannedResponse{500, `{"detail":"down"}`})
	if err := slackPreflight(t, none, false, slackTestDeployment, stub.URL); err == nil || !strings.HasPrefix(err.Error(), "failed to check the Slack app before deploying: ") {
		t.Fatalf("err = %v", err)
	}
}

func TestPreflightFailsOnBadCredentialsEvenInATerminal(t *testing.T) {
	userToken := fileEnv(slackBotTokenEnv, "xoxp-user-token", slackSigningSecretEnv, "sign")
	err := slackPreflight(t, userToken, true, "", "")
	if err == nil || !strings.Contains(err.Error(), "xoxb-") || strings.Contains(err.Error(), "xoxp-user-token") {
		t.Fatalf("err = %v", err)
	}
	onlyToken := fileEnv(slackBotTokenEnv, "xoxb-1")
	if err := slackPreflight(t, onlyToken, true, "", ""); err == nil || err.Error() != "Set both MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET, or neither." {
		t.Fatalf("err = %v", err)
	}
}

func TestEnvCredentialsAreTrimmedAndNeverPrint(t *testing.T) {
	read, err := slackCredentialsEnv(fileEnv(slackBotTokenEnv, " xoxb-token ", slackSigningSecretEnv, "signing"))
	if err != nil || read == nil || read.botToken != "xoxb-token" || read.signingSecret != "signing" {
		t.Fatalf("err = %v", err)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, printed := range []string{fmt.Sprintf(verb, read), fmt.Sprintf(verb, *read)} {
			if strings.Contains(printed, "xoxb-token") || strings.Contains(printed, "signing") {
				t.Errorf("%s printed %q", verb, printed)
			}
		}
	}
	for value, problem := range map[string]string{
		"":          "enter the app's Bot User OAuth Token, under OAuth & Permissions",
		"xoxp-1":    "a bot token starts with xoxb-",
		"xoxb-1 2":  "a bot token starts with xoxb-",
		" xoxb-1\n": "",
	} {
		if got := validateSlackBotToken(value); got != problem {
			t.Errorf("validateSlackBotToken(%q) = %q", value, got)
		}
	}
	if got := validateSlackSigningSecret("a b"); got != "enter the app's Signing Secret, under Basic Information" {
		t.Fatalf("problem = %q", got)
	}
}

type fakeSlackSetup struct {
	isInteractive  bool
	isSelfHosted   bool
	current        *AgentAuthApp
	envCredentials *slackCredentials
	source         *slackAppSource
	offeredManaged []bool
	completeError  error
	createErrors   []error
	installErrors  []error
	signInError    error
	approve        bool
	installedTeam  string
	team           string
	dir            string
	calls          []string
	shown          []string
}

func newFakeSlackSetup(t *testing.T, app *AgentAuthApp) *fakeSlackSetup {
	source := slackAppSourceManifest
	return &fakeSlackSetup{
		isInteractive: true,
		current:       app,
		source:        &source,
		team:          "T123",
		dir:           filepath.Join(t.TempDir(), ".mda", "slack"),
	}
}

func (f *fakeSlackSetup) interactive() bool { return f.isInteractive }

func (f *fakeSlackSetup) selfHosted() bool { return f.isSelfHosted }

func (f *fakeSlackSetup) retryOrSkip(error) (bool, error) { return false, nil }

func (f *fakeSlackSetup) success(message string) error {
	f.shown = append(f.shown, "success: "+message)
	return nil
}

func (f *fakeSlackSetup) info(message string) error {
	f.shown = append(f.shown, "info: "+message)
	return nil
}

func (f *fakeSlackSetup) warning(message string) error {
	f.shown = append(f.shown, "warning: "+message)
	return nil
}

func (f *fakeSlackSetup) app() (*AgentAuthApp, error) { return f.current, nil }

func (f *fakeSlackSetup) createPendingApp() (AgentAuthApp, error) {
	f.calls = append(f.calls, "create_pending")
	return *testSlackApp("pending"), nil
}

func (f *fakeSlackSetup) ingressURL(appID string) (string, error) {
	return channelIngressURL("https://ls.example", "tenant-1", slackAppProvider, appID), nil
}

func (f *fakeSlackSetup) credentialsFromEnv() (*slackCredentials, error) {
	return f.envCredentials, nil
}

func (f *fakeSlackSetup) chooseAppSource(managed bool) (slackAppSource, error) {
	f.calls = append(f.calls, "choose")
	f.offeredManaged = append(f.offeredManaged, managed)
	if f.source == nil {
		return 0, errors.New("no answer")
	}
	if *f.source == slackAppSourceManaged && !managed {
		return 0, errors.New("the managed app was not offered")
	}
	return *f.source, nil
}

func popError(errs *[]error) error {
	if len(*errs) == 0 {
		return nil
	}
	err := (*errs)[0]
	*errs = (*errs)[1:]
	return err
}

func (f *fakeSlackSetup) createManagedApp(manifest any) (AgentAuthApp, error) {
	f.calls = append(f.calls, "create_managed")
	if _, ok := slackManifestAt(manifest, "settings", "event_subscriptions", "request_url"); ok {
		return AgentAuthApp{}, errors.New("managed manifest carries a request URL")
	}
	if err := popError(&f.createErrors); err != nil {
		return AgentAuthApp{}, err
	}
	return AgentAuthApp{ID: "app-2", Provider: "slack", Source: "manifest", Status: "active"}, nil
}

func (f *fakeSlackSetup) installManaged(appID string, requestApproval bool) error {
	f.calls = append(f.calls, fmt.Sprintf("install_managed %s approval=%t", appID, requestApproval))
	if err := popError(&f.installErrors); err != nil {
		return err
	}
	f.team = f.installedTeam
	return nil
}

func (f *fakeSlackSetup) signIn() error {
	f.calls = append(f.calls, "sign_in")
	return f.signInError
}

func (f *fakeSlackSetup) recreateStranded(appID, cleanup string) error {
	f.calls = append(f.calls, "recreate "+appID)
	f.shown = append(f.shown, "stranded: "+cleanup)
	if !f.isInteractive {
		return errors.New(cleanup)
	}
	return nil
}

func (f *fakeSlackSetup) confirmApprovalRequest() (bool, error) {
	f.calls = append(f.calls, "confirm_approval")
	return f.approve || !f.isInteractive, nil
}

func (f *fakeSlackSetup) showCreateSteps(steps, open string) error {
	f.shown = append(f.shown, "create: "+steps+"\nopen: "+open)
	return nil
}

func (f *fakeSlackSetup) showUpdateSteps(steps string) error {
	f.shown = append(f.shown, "update: "+steps)
	return nil
}

func (f *fakeSlackSetup) askCredentials() (slackCredentials, error) {
	f.calls = append(f.calls, "ask")
	return testSlackCredentials(), nil
}

func (f *fakeSlackSetup) completeApp(appID string, credentials slackCredentials) (AgentAuthApp, error) {
	f.calls = append(f.calls, "complete "+appID+" "+credentials.botToken)
	if f.completeError != nil {
		return AgentAuthApp{}, f.completeError
	}
	completed := *testSlackApp("active")
	completed.AppID = "A123"
	return completed, nil
}

func (f *fakeSlackSetup) confirmVerified() error {
	f.calls = append(f.calls, "verified")
	return nil
}

func (f *fakeSlackSetup) installation(string) (string, bool, error) {
	return f.team, f.team != "", nil
}

func (f *fakeSlackSetup) subscribe(appID, externalID string) error {
	f.calls = append(f.calls, "subscribe "+appID+" "+externalID)
	return nil
}

func (f *fakeSlackSetup) manifestDir() string { return f.dir }

func (f *fakeSlackSetup) webhookURL() string { return slackTestWebhook }

func agentAuthProblem(problemType string) error {
	return &APIError{Status: 409, Detail: problemType, Type: problemType}
}

func managedSlackApp(status string, age time.Duration, stranded ...string) *AgentAuthApp {
	app := &AgentAuthApp{ID: "app-1", Provider: "slack", Source: "manifest", Status: status, CreatedAt: time.Now().Add(-age).Format(time.RFC3339)}
	for _, url := range stranded {
		app.StrandedApps = append(app.StrandedApps, appMetadata{HTMLURL: url})
	}
	return app
}

func TestManagedSlackAppSetup(t *testing.T) {
	managed := slackAppSourceManaged
	signIn := agentAuthProblem(problemManagerSignInRequired)
	required := agentAuthProblem(problemSlackApprovalRequired)
	pending := agentAuthProblem(problemSlackApprovalPending)
	denied := agentAuthProblem(problemSlackApprovalDenied)
	for _, tc := range []struct {
		name          string
		current       *AgentAuthApp
		unattended    bool
		selfHosted    bool
		approve       bool
		createErrors  []error
		installErrors []error
		wantCalls     []string
		wantErr       string
		wantOffered   []bool
	}{
		{
			name:        "a new app is created and installed by LangSmith",
			wantCalls:   []string{"choose", "create_managed", "install_managed app-2 approval=false", "subscribe app-2 T9"},
			wantOffered: []bool{true},
		},
		{
			name:        "self-hosted LangSmith is not offered the managed app",
			selfHosted:  true,
			wantCalls:   []string{"choose"},
			wantErr:     "the managed app was not offered",
			wantOffered: []bool{false},
		},
		{
			name:         "sign-in comes before creating",
			createErrors: []error{signIn},
			wantCalls:    []string{"choose", "create_managed", "sign_in", "create_managed", "install_managed app-2 approval=false", "subscribe app-2 T9"},
			wantOffered:  []bool{true},
		},
		{
			name:          "sign-in comes before installing",
			installErrors: []error{signIn},
			wantCalls:     []string{"choose", "create_managed", "install_managed app-2 approval=false", "sign_in", "install_managed app-2 approval=false", "subscribe app-2 T9"},
			wantOffered:   []bool{true},
		},
		{
			name:          "approval is requested once the user agrees",
			approve:       true,
			installErrors: []error{required, pending},
			wantCalls:     []string{"choose", "create_managed", "install_managed app-2 approval=false", "confirm_approval", "install_managed app-2 approval=true"},
			wantErr:       "Asked your Slack admins to approve the Slack app. Run `mda deploy` again once one does. " + slackAutoApprovalTip,
			wantOffered:   []bool{true},
		},
		{
			name:          "declining approval stops setup",
			installErrors: []error{required},
			wantCalls:     []string{"choose", "create_managed", "install_managed app-2 approval=false", "confirm_approval"},
			wantErr:       "Slack app not installed: your Slack workspace needs an admin to approve it.",
			wantOffered:   []bool{true},
		},
		{
			name:          "a workspace without approval requests says so",
			approve:       true,
			installErrors: []error{required, required},
			wantCalls:     []string{"choose", "create_managed", "install_managed app-2 approval=false", "confirm_approval", "install_managed app-2 approval=true"},
			wantErr:       "Your Slack workspace takes no approval requests.",
			wantOffered:   []bool{true},
		},
		{
			name:          "a pending approval waits for the admins",
			current:       managedSlackApp("active", time.Hour),
			installErrors: []error{pending},
			wantCalls:     []string{"install_managed app-1 approval=false"},
			wantErr:       "Your Slack admins haven't approved the Slack app yet.",
		},
		{
			name:          "a denied app says to ask an admin",
			current:       managedSlackApp("active", time.Hour),
			installErrors: []error{denied},
			wantCalls:     []string{"install_managed app-1 approval=false"},
			wantErr:       "Slack refused the app: an admin denied it",
		},
		{
			name:       "an app LangSmith created is installed without a terminal",
			current:    managedSlackApp("active", time.Hour),
			unattended: true,
			wantCalls:  []string{"install_managed app-1 approval=false", "subscribe app-1 T9"},
		},
		{
			name:          "unattended runs request approval without asking",
			current:       managedSlackApp("active", time.Hour),
			unattended:    true,
			installErrors: []error{required, pending},
			wantCalls:     []string{"install_managed app-1 approval=false", "confirm_approval", "install_managed app-1 approval=true"},
			wantErr:       "Asked your Slack admins",
		},
		{
			name:      "an old-style app is never installed by LangSmith",
			current:   testSlackApp("active"),
			wantCalls: nil,
			wantErr:   "Install the app to your workspace in Slack",
		},
		{
			name:        "a pending app of the user's own is not offered the managed path",
			current:     testSlackApp("pending"),
			wantCalls:   []string{"choose"},
			wantErr:     "the managed app was not offered",
			wantOffered: []bool{false},
		},
		{
			name:    "an app Agent Auth is still creating stops setup",
			current: managedSlackApp("pending", 30*time.Second),
			wantErr: "Agent Auth is still creating the Slack app; run `mda deploy` again shortly.",
		},
		{
			name:    "an app Agent Auth is deleting stops setup",
			current: managedSlackApp("deleting", time.Hour),
			wantErr: "Agent Auth is still deleting the Slack app",
		},
		{
			name:      "an unfinished app is deleted and created again",
			current:   managedSlackApp("pending", time.Hour, "https://api.slack.com/apps/A1"),
			wantCalls: []string{"recreate app-1", "create_managed", "install_managed app-2 approval=false", "subscribe app-2 T9"},
		},
		{
			name:       "an unfinished app without a terminal shows where to clean up",
			current:    managedSlackApp("pending", time.Hour, "https://api.slack.com/apps/A1"),
			unattended: true,
			wantCalls:  []string{"recreate app-1"},
			wantErr:    "Delete it at https://api.slack.com/apps/A1 if it's there.",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newFakeSlackSetup(t, tc.current)
			env.source = &managed
			env.team = ""
			env.installedTeam = "T9"
			env.isInteractive = !tc.unattended
			env.isSelfHosted = tc.selfHosted
			env.approve = tc.approve
			env.createErrors = tc.createErrors
			env.installErrors = tc.installErrors
			err := setUpSlackApp(env, testSlackChannel(t), tc.current)
			if tc.wantErr == "" && err != nil {
				t.Fatalf("err = %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err = %v, want %q", err, tc.wantErr)
			}
			if !reflect.DeepEqual(env.calls, tc.wantCalls) {
				t.Fatalf("calls = %q, want %q", env.calls, tc.wantCalls)
			}
			if !reflect.DeepEqual(env.offeredManaged, tc.wantOffered) {
				t.Fatalf("offered managed = %v, want %v", env.offeredManaged, tc.wantOffered)
			}
		})
	}
}

func TestPreflightWithoutATerminalStopsOnAnAppLangSmithIsNotDoneWith(t *testing.T) {
	for _, tc := range []struct {
		name    string
		app     *AgentAuthApp
		want    string
		wantNil bool
	}{
		{name: "no app", app: nil, wantNil: true},
		{name: "still creating", app: managedSlackApp("pending", 30*time.Second), want: "still creating"},
		{name: "unfinished", app: managedSlackApp("pending", time.Hour), want: "Delete it at https://api.slack.com/apps if it's there. Then run `mda deploy` in a terminal"},
		{name: "created, not installed", app: managedSlackApp("active", time.Hour), wantNil: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			problem, ok := slackUnattendedAppProblem(tc.app, time.Now())
			if tc.wantNil != !ok || !strings.Contains(problem, tc.want) {
				t.Fatalf("problem = %q, ok = %t", problem, ok)
			}
		})
	}
}

func TestTheManagedChoiceIsOfferedOnlyForANewApp(t *testing.T) {
	sources := func(options []slackAppOption) []slackAppSource {
		var got []slackAppSource
		for _, option := range options {
			got = append(got, option.source)
		}
		return got
	}
	withManaged := slackChannelAppOptions(true)
	if got := sources(withManaged); !reflect.DeepEqual(got, []slackAppSource{slackAppSourceManaged, slackAppSourceManifest, slackAppSourceExisting}) {
		t.Fatalf("sources = %v", got)
	}
	if withManaged[0].label != "Let LangSmith create and manage a new Slack app" {
		t.Fatalf("label = %q", withManaged[0].label)
	}
	if got := sources(slackChannelAppOptions(false)); !reflect.DeepEqual(got, []slackAppSource{slackAppSourceManifest, slackAppSourceExisting}) {
		t.Fatalf("sources = %v", got)
	}
}

func TestTheManagedManifestLeavesTheRequestURLsToAgentAuth(t *testing.T) {
	manifest := slackManagedAppManifest("agent")
	for _, setting := range []string{"event_subscriptions", "interactivity"} {
		if _, ok := slackManifestAt(manifest, "settings", setting, "request_url"); ok {
			t.Errorf("%s keeps its request_url", setting)
		}
	}
	if got, _ := slackManifestAt(manifest, "settings", "interactivity", "is_enabled"); got != true {
		t.Fatalf("interactivity.is_enabled = %v", got)
	}
}

func TestANewAppIsCreatedPendingThenCompletedVerifiedAndSubscribed(t *testing.T) {
	env := newFakeSlackSetup(t, nil)
	if err := runSlackSetup(env, testSlackChannel(t)); err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{"choose", "create_pending", "ask", "complete app-1 xoxb-secret", "verified", "subscribe app-1 T123"}
	if !reflect.DeepEqual(env.calls, wantCalls) {
		t.Fatalf("calls = %v", env.calls)
	}
	file := filepath.Join(env.dir, "app-manifest.json")
	manifest := readSlackManifest(t, file)
	if got := slackManifestValue(t, manifest, "settings", "event_subscriptions", "request_url"); got != slackTestEventsURL {
		t.Fatalf("request_url = %v", got)
	}
	written, _ := os.ReadFile(file)
	if !strings.HasPrefix(string(written), "{\n  \"display_information\": {\n    \"name\": \"agent\"\n  },\n") || !strings.HasSuffix(string(written), "\n}\n") {
		t.Fatalf("manifest file = %s", written)
	}
	create := env.shown[0]
	for _, want := range []string{"1. Slack opens in your browser", "manifest_json=", file} {
		if !strings.Contains(create, want) {
			t.Errorf("create steps lack %q:\n%s", want, create)
		}
	}
	verify := env.shown[1]
	for _, want := range []string{
		"https://api.slack.com/apps/A123/event-subscriptions",
		slackTestEventsURL,
		"https://api.slack.com/apps/A123/interactive-messages",
		slackTestIngress + "/interactivity",
	} {
		if !strings.Contains(verify, want) {
			t.Errorf("verify steps lack %q:\n%s", want, verify)
		}
	}
	const wantSuccess = "success: Slack channel ready · the Channel Service sends the Slack app's events to " + slackTestWebhook
	if last := env.shown[len(env.shown)-1]; last != wantSuccess {
		t.Fatalf("last = %q", last)
	}
}

func TestEnvCredentialsBringAnExistingAppWithoutATerminal(t *testing.T) {
	env := newFakeSlackSetup(t, testSlackApp("pending"))
	env.isInteractive = false
	credentials := testSlackCredentials()
	env.envCredentials = &credentials
	if err := runSlackSetup(env, testSlackChannel(t)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(env.calls, []string{"complete app-1 xoxb-secret", "subscribe app-1 T123"}) {
		t.Fatalf("calls = %v", env.calls)
	}
	update := readSlackManifest(t, filepath.Join(env.dir, "app-manifest-update.json"))
	if got := slackManifestValue(t, update, "settings", "socket_mode_enabled"); got != false {
		t.Fatalf("socket_mode_enabled = %v", got)
	}
	if !strings.HasPrefix(env.shown[0], "update:") || strings.Contains(env.shown[0], "prompts below") {
		t.Fatalf("shown = %q", env.shown)
	}
	// The verify step is printed instead of waited on.
	if !strings.HasPrefix(env.shown[1], "warning: Have Slack check") {
		t.Fatalf("shown = %q", env.shown)
	}
}

func TestACompletedAppIsOnlySubscribed(t *testing.T) {
	env := newFakeSlackSetup(t, testSlackApp("active"))
	if err := runSlackSetup(env, testSlackChannel(t)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(env.calls, []string{"subscribe app-1 T123"}) {
		t.Fatalf("calls = %v", env.calls)
	}
	if _, err := os.Stat(env.dir); !os.IsNotExist(err) {
		t.Fatalf("manifest dir: %v", err)
	}
}

func TestASlackAppAnotherAgentHasSaysWhatToDo(t *testing.T) {
	env := newFakeSlackSetup(t, testSlackApp("pending"))
	env.isInteractive = false
	credentials := testSlackCredentials()
	env.envCredentials = &credentials
	env.completeError = &APIError{Status: 409, Detail: "the Slack app is registered already"}
	err := runSlackSetup(env, testSlackChannel(t))
	const want = "failed to store the Slack app's credentials in Agent Auth: Agent Auth refused the Slack app: the Slack app is registered already. If another agent uses it, delete that agent's Slack channel with `mda delete`, or create a new Slack app."
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v", err)
	}
	for _, call := range env.calls {
		if strings.HasPrefix(call, "subscribe") {
			t.Fatalf("calls = %v", env.calls)
		}
	}
}

func TestWithoutATerminalOrCredentialsAPendingAppFailsWithTheEnvHint(t *testing.T) {
	env := newFakeSlackSetup(t, testSlackApp("pending"))
	env.isInteractive = false
	err := runSlackSetup(env, testSlackChannel(t))
	if err == nil || err.Error() != slackChannelUnattendedMessage() || !strings.Contains(err.Error(), slackBotTokenEnv) {
		t.Fatalf("err = %v", err)
	}
	if len(env.calls) != 0 {
		t.Fatalf("calls = %v", env.calls)
	}
}

func TestAFailedSlackSetupIsSkippedInATerminal(t *testing.T) {
	env := newFakeSlackSetup(t, testSlackApp("active"))
	env.team = ""
	if err := runSlackSetup(env, testSlackChannel(t)); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(env.shown, []string{"warning: " + slackSkippedSetup}) {
		t.Fatalf("shown = %q", env.shown)
	}
}

func TestTheCreateLinkGoesLastWithTheManifestFileAsAFallback(t *testing.T) {
	file := filepath.Join("p", ".mda", "slack", "app-manifest.json")
	link, err := slackManifestLink(orderedObjectOf("a", 1))
	if err != nil || link != "https://api.slack.com/apps?new_app=1&manifest_json=%7B%22a%22%3A1%7D" {
		t.Fatalf("link = %q, err = %v", link, err)
	}
	steps := slackCreateSteps(link, file)
	if !strings.Contains(steps, "paste "+file+".\n") || !strings.HasSuffix(steps, "\n\n"+link) {
		t.Fatalf("steps = %s", steps)
	}
	if got := formURLEncode("a b*-._~é/"); got != "a+b*-._%7E%C3%A9%2F" {
		t.Fatalf("encoded = %q", got)
	}
}

func TestUpdateStepsAskForCredentialsOnlyWhenDeployAsks(t *testing.T) {
	const tail = "\n  3. If Slack asks to reinstall the app for new scopes, reinstall it.\n\nSlack sends an app's events to one URL, so anything else that receives this app's events now stops receiving them."
	if steps := slackUpdateSteps("f.json", false); !strings.HasPrefix(steps, "Point your Slack app at this agent:\n\n  1. Open https://api.slack.com/apps, pick the app, then App Manifest in the sidebar.\n  2. Merge in") || !strings.HasSuffix(steps, tail) {
		t.Fatalf("steps = %s", steps)
	}
	if steps := slackUpdateSteps("f.json", true); !strings.Contains(steps, "reinstall it.\n  4. Copy its Bot User OAuth Token") {
		t.Fatalf("steps = %s", steps)
	}
}

func TestTheSlackTeardownNoteLinksTheAppWhenSlackNamedIt(t *testing.T) {
	for _, tc := range []struct {
		appID string
		want  string
	}{
		{appID: "A0123ABC", want: "delete it at https://api.slack.com/apps/A0123ABC."},
		{appID: "", want: "delete it at https://api.slack.com/apps."},
		{appID: "A1/../x", want: "delete it at https://api.slack.com/apps."},
	} {
		stub := sequenceStub(t, cannedResponse{200, `[{"id":"app-1","provider":"slack","source":"manifest","slug":"mda/slack-app/dep-1","app_id":"` + tc.appID + `"}]`})
		found, err := findSlackTeardown(context.Background(), stubClient(t, stub), slackTestDeployment)
		if err != nil || found == nil {
			t.Fatalf("found = %+v, err = %v", found, err)
		}
		if !strings.HasSuffix(found.notes[0].message, tc.want) {
			t.Errorf("app_id %q: note = %q", tc.appID, found.notes[0].message)
		}
	}
}

func TestTeardownFindsTheSlackApp(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `[{"id":"app-1","provider":"slack","slug":"mda/slack-app/dep-1"},{"id":"app-2","provider":"github","slug":"mda/github-app/dep-1"}]`})
	found, err := findSlackTeardown(context.Background(), stubClient(t, stub), slackTestDeployment)
	if err != nil || found == nil {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
	if !reflect.DeepEqual(found.apps, []teardownItem{{"app-1", "mda/slack-app/dep-1"}}) || !strings.Contains(found.notes[0].message, "Slack still has it") {
		t.Fatalf("found = %+v", found)
	}
	stub = sequenceStub(t, cannedResponse{200, `[]`})
	if found, err := findSlackTeardown(context.Background(), stubClient(t, stub), slackTestDeployment); err != nil || found != nil {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
}

func TestSubscribingDeletesTheTeamsSubscriptionsToOtherURLs(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{200, `{"id":"sub-1","destination":{"url":"` + slackTestWebhook + `"}}`},
		cannedResponse{200, `{"items":[{"id":"sub-1","destination":{"url":"` + slackTestWebhook + `"}},{"id":"sub-old","destination":{"url":"https://agent.example/channels/old/events"}}]}`},
		cannedResponse{204, ""},
	)
	if err := subscribe(context.Background(), stubClient(t, stub), "app-1", "T123", slackTestWebhook); err != nil {
		t.Fatal(err)
	}
	var sent []string
	for _, request := range stub.recorded() {
		sent = append(sent, request.Method+" "+request.Path+"?"+request.Query)
	}
	want := []string{
		"POST /v2/channels/subscriptions?",
		"GET /v2/channels/subscriptions?app_id=app-1&external_id=T123&page_size=100",
		"DELETE /v2/channels/subscriptions/sub-old?",
	}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %q", sent)
	}
}

func TestSlackLiveSetupStoresTheAppInAgentAuth(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Method == "GET" && r.Path == "/v1/agent-auth/apps":
			return 200, `[]`
		case r.Method == "POST" && r.Path == "/v1/agent-auth/apps":
			return 201, `{"app":{"id":"app-1","provider":"slack","slug":"mda/slack-app/dep-1","status":"pending"}}`
		case r.Path == "/v1/agent-auth/apps/app-1/existing":
			return 200, `{"id":"app-1","provider":"slack","slug":"mda/slack-app/dep-1","status":"active","app_id":"A123"}`
		case r.Path == "/v1/agent-auth/apps/app-1/installations":
			return 200, `{"items":[{"external_id":"T123"}]}`
		case r.Method == "POST" && r.Path == "/v2/channels/subscriptions":
			return 201, `{"id":"sub-1","destination":{"url":"` + slackTestWebhook + `"}}`
		case r.Path == "/v2/channels/subscriptions":
			return 200, `{"items":[{"id":"sub-1","destination":{"url":"` + slackTestWebhook + `"}}]}`
		case strings.HasSuffix(r.Path, "/auth/public"):
			return 200, `{"tenant_id":"tenant-1"}`
		}
		return 404, `{"detail":"Not Found"}`
	})
	var shown strings.Builder
	root := t.TempDir()
	target := &setupTarget{
		client:          stubClient(t, stub),
		agentServerURL:  "https://agent.example",
		deploymentID:    slackTestDeployment,
		assistantID:     "agent",
		projectRoot:     root,
		newRevisionLive: true,
		env:             fileEnv(slackBotTokenEnv, "xoxb-secret", slackSigningSecretEnv, "sign-secret", channelIngressURLEnv, "https://ls.example"),
		term:            &Terminal{Stdin: strings.NewReader(""), Stderr: &shown},
	}
	if err := testSlackChannel(t).setUp(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	var sent []string
	bodies := map[string]string{}
	for _, request := range stub.recorded() {
		sent = append(sent, request.Method+" "+request.Path)
		bodies[request.Method+" "+request.Path] = request.Body
	}
	want := []string{
		"GET /v1/agent-auth/apps",
		"POST /v1/agent-auth/apps",
		"GET /auth/public",
		"POST /v1/agent-auth/apps/app-1/existing",
		"GET /v1/agent-auth/apps/app-1/installations",
		"POST /v2/channels/subscriptions",
		"GET /v2/channels/subscriptions",
	}
	if !reflect.DeepEqual(sent, want) {
		t.Fatalf("sent = %q", sent)
	}
	if got := bodies["POST /v1/agent-auth/apps"]; got != `{"provider":"slack","source":"existing","owner_id":"dep-1","slug":"mda/slack-app/dep-1","pending":true}` {
		t.Fatalf("pending body = %s", got)
	}
	if got := bodies["POST /v1/agent-auth/apps/app-1/existing"]; got != `{"bot_token":"xoxb-secret","signing_secret":"sign-secret"}` {
		t.Fatalf("existing body = %s", got)
	}
	if got := bodies["POST /v2/channels/subscriptions"]; got != `{"app_id":"app-1","external_id":"T123","destination":{"type":"url","url":"`+slackTestWebhook+`"}}` {
		t.Fatalf("subscription body = %s", got)
	}
	update := readSlackManifest(t, filepath.Join(root, ".mda", "slack", "app-manifest-update.json"))
	if got := slackManifestValue(t, update, "settings", "event_subscriptions", "request_url"); got != slackTestEventsURL {
		t.Fatalf("request_url = %v", got)
	}
	for _, want := range []string{
		"Using the Slack app from MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET. Agent Auth keeps its credentials",
		"Point your Slack app at this agent:",
		"https://api.slack.com/apps/A123/event-subscriptions",
		"Slack channel ready · the Channel Service sends the Slack app's events to " + slackTestWebhook,
	} {
		if !strings.Contains(shown.String(), want) {
			t.Errorf("shown lacks %q:\n%s", want, shown.String())
		}
	}
	if strings.Contains(shown.String(), "xoxb-secret") || strings.Contains(shown.String(), "sign-secret") {
		t.Fatalf("shown = %s", shown.String())
	}
}

func TestAskSlackCredentialsAsksAgainUntilTheValuesAreValid(t *testing.T) {
	answers := []string{"xoxp-user", " xoxb-token ", "", "signing"}
	var shown strings.Builder
	term := &Terminal{Stderr: &shown, ReadPassword: func() (string, error) {
		answer := answers[0]
		answers = answers[1:]
		return answer, nil
	}}
	credentials, err := askSlackCredentials(term)
	if err != nil || credentials.botToken != "xoxb-token" || credentials.signingSecret != "signing" {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{"Bot User OAuth Token (xoxb-…): ", "a bot token starts with xoxb-", "Signing Secret: ", "enter the app's Signing Secret, under Basic Information"} {
		if !strings.Contains(shown.String(), want) {
			t.Errorf("shown lacks %q: %q", want, shown.String())
		}
	}
	cancelled := &Terminal{Stderr: &shown, ReadPassword: func() (string, error) { return "", errCancelled }}
	if _, err := askSlackCredentials(cancelled); !IsCancellation(err) || err.Error() != "failed to read the Slack bot token: cancelled" {
		t.Fatalf("err = %v", err)
	}
}
