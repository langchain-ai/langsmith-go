package mda

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	linearServiceDeployment = "dep-1"
	linearServiceWebhook    = "https://ls.example/v2/channels/ingress/tenant-1/linear/app-1/events"
	linearServiceDelivery   = "https://agent.example/channels/linear/events"
	linearServiceComplete   = "complete_app app-1 client-1 lin_wh_signing read,write,app:mentionable,app:assignable"
)

func linearServiceChannel(t *testing.T, sessions bool) *linearChannel {
	t.Helper()
	return testLinearChannel(t, sessions, "channel_service")
}

func linearServiceSessions(t *testing.T) *linearChannel {
	t.Helper()
	return linearServiceChannel(t, true)
}

func linearCurrentApp(id string, pending bool) *linearServiceApp {
	return &linearServiceApp{id: id, pending: pending}
}

// linearEarlierServiceApp is an app that sends its events straight to the
// Agent Server, on the Linear app testLinearCredentials names.
func linearEarlierServiceApp() *linearServiceApp {
	return &linearServiceApp{earlier: true, clientID: "client-1"}
}

func linearTestAgentAuthApp(status string) AgentAuthApp {
	return AgentAuthApp{ID: "app-1", Provider: "linear", Source: "existing", Slug: "mda/linear-app/dep-1", Status: status}
}

// linearServiceFake is Agent Auth and the user as setup meets them: the app's
// state changes as setup creates, completes, deletes and installs it. It
// records what setup did.
type linearServiceFake struct {
	linearCalls
	isTerminal bool
	// revisionLive is whether the running revision is the one deploy just
	// uploaded.
	revisionLive   bool
	current        *linearServiceApp
	installed      string
	envCredentials *linearAppCredentials
	workspace      string
	appSource      linearAppSource
	// clientIDs answers the client ID prompt; client-1 once they run out.
	clientIDs []string
	// settingsAnswers answers "saved these settings?"; Yes once they run out.
	settingsAnswers []bool
	// refusedChecks is how many checks of entered credentials Linear refuses.
	refusedChecks int
	// completeError is how Agent Auth refuses the next completion, once.
	completeError *APIError
	// failedSessions is how many token sessions fail to start, as when the
	// app's client credentials are off.
	failedSessions int
	sessionStatus  string
	// forbidDelete is whether deleting an earlier mda's app is refused, as
	// deleting its workspace connections is for anyone but a workspace admin.
	forbidDelete bool
	retry        []bool
}

func newLinearServiceFake(app *linearServiceApp) *linearServiceFake {
	return &linearServiceFake{
		isTerminal:    true,
		revisionLive:  true,
		current:       app,
		workspace:     "acme",
		appSource:     linearAppSourceNew,
		sessionStatus: "completed",
	}
}

// unattendedLinearServiceFake is without a terminal, with the app's
// credentials in the env.
func unattendedLinearServiceFake(app *linearServiceApp) *linearServiceFake {
	env := newLinearServiceFake(app)
	credentials := testLinearCredentials()
	env.isTerminal = false
	env.envCredentials = &credentials
	return env
}

// steps is the steps shown for an app the workspace has, in order.
func (f *linearServiceFake) steps() []string {
	steps := []string{}
	for _, call := range f.called("show_app_step ") {
		steps = append(steps, strings.TrimPrefix(call, "show_app_step "))
	}
	return steps
}

func (f *linearServiceFake) interactive() bool { return f.isTerminal }

func (f *linearServiceFake) retryOrSkip(error) (bool, error) {
	f.record("retry_or_skip")
	return linearPop(&f.retry, false), nil
}

func (f *linearServiceFake) success(message string) error {
	f.record("success %s", message)
	return nil
}

func (f *linearServiceFake) info(message string) error {
	f.record("info %s", message)
	return nil
}

func (f *linearServiceFake) warning(message string) error {
	f.record("warning %s", message)
	return nil
}

func (f *linearServiceFake) app() (*linearServiceApp, error) {
	if f.current == nil {
		return nil, nil
	}
	app := *f.current
	return &app, nil
}

func (f *linearServiceFake) deleteEarlierApp() error {
	f.record("delete_earlier_app")
	if f.forbidDelete {
		return linearForbidden()
	}
	f.current = nil
	return nil
}

func (f *linearServiceFake) createPendingApp() (AgentAuthApp, error) {
	f.record("create_pending_app")
	f.current = linearCurrentApp("app-1", true)
	return linearTestAgentAuthApp("pending"), nil
}

func (f *linearServiceFake) ingressURL(appID string) (string, error) {
	return channelIngressURL("https://ls.example", "tenant-1", linearAppProvider, appID), nil
}

func (f *linearServiceFake) credentialsFromEnv() (*linearAppCredentials, error) {
	return f.envCredentials, nil
}

func (f *linearServiceFake) workspaceKey() (string, error) { return f.workspace, nil }

func (f *linearServiceFake) configuredWorkspaceKey() string { return f.workspace }

func (f *linearServiceFake) chooseAppSource() (linearAppSource, error) {
	f.record("choose_app_source")
	return f.appSource, nil
}

func (f *linearServiceFake) showAppStep(step string) error {
	f.record("show_app_step %s", step)
	return nil
}

func (f *linearServiceFake) openPage(url string) error {
	f.record("open_page %s", url)
	return nil
}

func (f *linearServiceFake) openCreatePage(url string) error {
	f.record("open_create_page %s", url)
	return nil
}

func (f *linearServiceFake) askClientID() (string, error) {
	f.record("ask_client_id")
	return linearPop(&f.clientIDs, "client-1"), nil
}

func (f *linearServiceFake) askClientSecret() (string, error) {
	f.record("ask_client_secret")
	return testLinearCredentials().clientSecret, nil
}

func (f *linearServiceFake) askWebhookSecret() (string, error) {
	f.record("ask_webhook_secret")
	return testLinearCredentials().webhookSecret, nil
}

func (f *linearServiceFake) confirmAppSettings() (bool, error) {
	f.record("confirm_app_settings")
	return linearPop(&f.settingsAnswers, true), nil
}

func (f *linearServiceFake) checkClient(clientID, _ string) error {
	f.record("check_client %s", clientID)
	if f.refusedChecks > 0 {
		f.refusedChecks--
		return errors.New("Linear knows no app with the client ID and the client secret.")
	}
	return nil
}

func (f *linearServiceFake) newRevisionLive() bool { return f.revisionLive }

func (f *linearServiceFake) completeApp(appID string, channel *linearChannel, credentials linearAppCredentials) (AgentAuthApp, error) {
	f.record("complete_app %s %s %s %s", appID, credentials.clientID, credentials.webhookSecret, strings.Join(channel.scopes, ","))
	if refusal := f.completeError; refusal != nil {
		f.completeError = nil
		return AgentAuthApp{}, refusal
	}
	f.current = linearCurrentApp(appID, false)
	return linearTestAgentAuthApp("active"), nil
}

func (f *linearServiceFake) startTokenSession(appID string) (OAuthAuthorizationSession, error) {
	f.record("start_token_session %s", appID)
	if f.failedSessions > 0 {
		f.failedSessions--
		return OAuthAuthorizationSession{}, errors.New("Linear refused the client credentials")
	}
	if f.sessionStatus == "completed" {
		f.installed = "org-1"
	}
	return OAuthAuthorizationSession{ID: "session-1", Status: f.sessionStatus}, nil
}

func (f *linearServiceFake) installation(string) (string, bool, error) {
	return f.installed, f.installed != "", nil
}

func (f *linearServiceFake) subscribe(appID, externalID string) error {
	f.record("subscribe %s %s", appID, externalID)
	return nil
}

func (f *linearServiceFake) deploymentID() string { return linearServiceDeployment }

func (f *linearServiceFake) deliveryURL() string { return linearServiceDelivery }

func linearServiceReady() string {
	return "success Linear channel ready · the Channel Service sends the Linear app's events to " + linearServiceDelivery
}

func runLinearServiceFake(t *testing.T, env *linearServiceFake) {
	t.Helper()
	if err := runLinearServiceSetup(env, linearServiceSessions(t)); err != nil {
		t.Fatalf("setup failed: %v (calls %q)", err, env.calls)
	}
}

func failLinearServiceFake(t *testing.T, env *linearServiceFake) string {
	t.Helper()
	err := runLinearServiceSetup(env, linearServiceSessions(t))
	if err == nil {
		t.Fatalf("setup succeeded (calls %q)", env.calls)
	}
	return err.Error()
}

func linearExpectCalled(t *testing.T, env *linearServiceFake, prefix string, want ...string) {
	t.Helper()
	if got := env.called(prefix); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s calls = %q, want %q (all %q)", prefix, got, want, env.calls)
	}
}

func TestLinearServiceANewAppIsCreatedPendingThenCompletedInstalledAndSubscribed(t *testing.T) {
	env := newLinearServiceFake(nil)
	runLinearServiceFake(t, env)

	if got := env.calls[:2]; !reflect.DeepEqual(got, []string{"create_pending_app", "choose_app_source"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	url := strings.TrimPrefix(env.calls[2], "open_create_page ")
	if !strings.HasPrefix(url, "https://linear.app/acme/settings/api/applications/new?manifest=") {
		t.Fatalf("url = %s", url)
	}
	manifest := linearManifestOf(t, url)
	oauth, display, webhook := linearManifestSection(manifest, "oauth"), linearManifestSection(manifest, "display"), linearManifestSection(manifest, "webhook")
	// Linear sends the app's webhooks to the Channel Service, not to the Agent
	// Server.
	if webhook["url"] != linearServiceWebhook ||
		!reflect.DeepEqual(webhook["resourceTypes"], []any{"AgentSessionEvent", "OAuthAuthorization", "PermissionChange"}) {
		t.Fatalf("webhook = %v", webhook)
	}
	if oauth["client_name"] != "triage-agent" ||
		!reflect.DeepEqual(oauth["grant_types"], []any{"authorization_code", "client_credentials"}) {
		t.Fatalf("oauth = %v", oauth)
	}
	if _, has := oauth["redirect_uris"]; has {
		t.Fatalf("oauth = %v", oauth)
	}
	if description, _ := display["description"].(string); !strings.HasPrefix(description, "A Managed Deep Agent") {
		t.Fatalf("display = %v", display)
	}
	if _, has := display["iconUrl"]; has {
		t.Fatalf("display = %v", display)
	}
	// Linear checks the client ID and secret before the signing secret is
	// asked for. The pending app is completed, its first token records the
	// workspace it is installed in, and that installation is subscribed; no
	// one approves an install.
	want := []string{
		"ask_client_id",
		"ask_client_secret",
		"check_client client-1",
		"ask_webhook_secret",
		linearServiceComplete,
		"start_token_session app-1",
		"subscribe app-1 org-1",
		linearServiceReady(),
	}
	if got := env.calls[3:11]; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", env.calls)
	}
	// Said once, on the deploy that sets the app up.
	env.expectCalls(t, "info Linear has no API to change an app", 1)
	linearContains(t, env.called("info Linear has no API to change an app")[0], "https://linear.app/acme/settings/api")
	if len(env.calls) != 12 {
		t.Fatalf("calls = %q", env.calls)
	}
}

func TestLinearServiceFillsInTheConfiguredNameAndDescription(t *testing.T) {
	channel := linearServiceSessions(t)
	channel.appName = "Triage Bot"
	channel.appDescription = "Triages new issues."
	url, err := linearServiceCreateAppURL("acme", channel, linearServiceWebhook, linearServiceDelivery)
	if err != nil {
		t.Fatal(err)
	}
	manifest := linearManifestOf(t, url)
	if linearManifestSection(manifest, "oauth")["client_name"] != "Triage Bot" ||
		!reflect.DeepEqual(manifest["display"], map[string]any{"description": "Triages new issues."}) {
		t.Fatalf("manifest = %v", manifest)
	}
}

func TestLinearServicePointsTheIconAtTheOneTheDeploymentServes(t *testing.T) {
	channel := linearServiceSessions(t)
	channel.appIcon = "assets/icon.png"
	url, err := linearServiceCreateAppURL("acme", channel, linearServiceWebhook, linearServiceDelivery)
	if err != nil {
		t.Fatal(err)
	}
	manifest := linearManifestOf(t, url)
	if got := linearManifestSection(manifest, "display")["iconUrl"]; got != "https://agent.example/channels/linear/icon" {
		t.Fatalf("iconUrl = %v", got)
	}
	if got := linearManifestSection(manifest, "webhook")["url"]; got != linearServiceWebhook {
		t.Fatalf("webhook url = %v", got)
	}
}

func TestLinearServiceUsesAnExistingAppPointedAtTheIngress(t *testing.T) {
	env := newLinearServiceFake(nil)
	env.appSource = linearAppSourceExisting
	runLinearServiceFake(t, env)

	env.expectCalls(t, "open_create_page", 0)
	// The app's page opens to copy its client ID and secret, which Linear
	// checks first.
	steps := env.steps()
	if !strings.HasPrefix(steps[0], "Copy the Linear app's client ID and client secret from its settings page (https://linear.app/acme/settings/api)") {
		t.Fatalf("step = %s", steps[0])
	}
	linearExpectCalled(t, env, "open_page", "open_page https://linear.app/acme/settings/api")
	if env.position(t, "check_client client-1") >= env.position(t, "show_app_step Point the Linear app") {
		t.Fatalf("calls = %q", env.calls)
	}
	// Then the webhook URL to replace, on its own line so it can be copied,
	// and setup waits until someone has before it asks for the signing
	// secret.
	linearContains(t, steps[1],
		"replace the URL with\n    "+linearServiceWebhook+"\n",
		"Client credentials: turn on",
		"Webhook events: AgentSessionEvent, OAuthAuthorization, PermissionChange")
	if env.position(t, "confirm_app_settings") >= env.position(t, "ask_webhook_secret") ||
		env.position(t, "ask_webhook_secret") >= env.position(t, "complete_app") {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "complete_app", 1)
	linearExpectCalled(t, env, "subscribe", "subscribe app-1 org-1")
	linearExpectCalled(t, env, "success", linearServiceReady())
}

func TestLinearServiceEnvCredentialsCompleteTheAppWithoutATerminal(t *testing.T) {
	env := unattendedLinearServiceFake(nil)
	runLinearServiceFake(t, env)

	if env.calls[0] != "create_pending_app" {
		t.Fatalf("calls = %q", env.calls)
	}
	// Linear can't say what an app made outside deploy has set, so its
	// settings are listed, the ingress among them.
	settings := env.calls[1]
	if !strings.HasPrefix(settings, "warning Point the Linear app at this agent") {
		t.Fatalf("settings = %s", settings)
	}
	linearContains(t, settings, linearServiceWebhook, "Client credentials: turn on")
	linearLacks(t, settings, "prompts below")
	if got := env.calls[2:5]; !reflect.DeepEqual(got, []string{linearServiceComplete, "start_token_session app-1", "subscribe app-1 org-1"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	// The ingress is new, so no one has pointed the Linear app at it yet:
	// setup ends saying so rather than that the channel is ready.
	unconfirmed := env.calls[5]
	if !strings.HasPrefix(unconfirmed, "warning The Linear app is set up, but no one confirmed") {
		t.Fatalf("unconfirmed = %s", unconfirmed)
	}
	linearContains(t, unconfirmed, linearServiceWebhook)
	env.expectCalls(t, "success", 0)
	// Preflight checked the env's credentials already; nobody is asked, and
	// no page opens.
	for _, asked := range []string{
		"choose_app_source", "ask_client_id", "ask_client_secret", "ask_webhook_secret",
		"check_client", "confirm_app_settings", "open_page",
	} {
		env.expectCalls(t, asked, 0)
	}
}

func TestLinearServiceListsAnEnvAppsSettingsAndWaitsForThemInATerminal(t *testing.T) {
	env := unattendedLinearServiceFake(nil)
	env.isTerminal = true
	env.settingsAnswers = []bool{false}
	runLinearServiceFake(t, env)
	// "No" asks again; the app is completed only after "Yes".
	env.expectCalls(t, "confirm_app_settings", 2)
	env.expectCalls(t, "info Until the Linear app sends its webhooks to the URL above", 1)
	if env.lastPosition(t, "confirm_app_settings") >= env.position(t, "complete_app") {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "choose_app_source", 0)
	linearExpectCalled(t, env, "success", linearServiceReady())
}

func TestLinearServiceWithoutATerminalOrCredentialsNothingIsCreatedOrDeleted(t *testing.T) {
	for name, app := range map[string]*linearServiceApp{
		"none":    nil,
		"pending": linearCurrentApp("app-1", true),
		"earlier": linearEarlierServiceApp(),
	} {
		env := newLinearServiceFake(app)
		env.isTerminal = false
		message := failLinearServiceFake(t, env)
		linearContains(t, message, linearClientIDEnv, linearWebhookSecretEnv, "in a terminal")
		// An app on the webhook transport is moved, not created.
		if strings.Contains(message, "set up for the webhook transport") != (name == "earlier") {
			t.Fatalf("%s: %s", name, message)
		}
		if len(env.calls) != 0 {
			t.Fatalf("%s: calls = %q", name, env.calls)
		}
	}
}

func TestLinearServiceAPendingAppIsCompletedWhereAnEarlierRunStopped(t *testing.T) {
	env := newLinearServiceFake(linearCurrentApp("app-1", true))
	runLinearServiceFake(t, env)
	env.expectCalls(t, "create_pending_app", 0)
	if env.calls[0] != "choose_app_source" {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "complete_app", 1)
	linearExpectCalled(t, env, "subscribe", "subscribe app-1 org-1")
}

func TestLinearServiceAnAppWithItsCredentialsGetsItsTokenAndIsSubscribed(t *testing.T) {
	env := newLinearServiceFake(linearCurrentApp("app-1", false))
	runLinearServiceFake(t, env)
	if !reflect.DeepEqual(env.calls, []string{"start_token_session app-1", "subscribe app-1 org-1", linearServiceReady()}) {
		t.Fatalf("calls = %q", env.calls)
	}

	// A redeploy finds it installed and subscribes it again, asking nothing.
	ready := newLinearServiceFake(linearCurrentApp("app-1", false))
	ready.installed = "org-1"
	runLinearServiceFake(t, ready)
	if !reflect.DeepEqual(ready.calls, []string{"subscribe app-1 org-1", linearServiceReady()}) {
		t.Fatalf("calls = %q", ready.calls)
	}
}

func TestLinearServiceAFailedFirstTokenKeepsTheAppAndARetryResumesIt(t *testing.T) {
	env := newLinearServiceFake(nil)
	env.failedSessions = 1
	env.retry = []bool{true}
	runLinearServiceFake(t, env)
	// The app keeps its ingress URL, which the Linear app already sends to:
	// the retry asks for nothing again and only gets the token.
	env.expectCalls(t, "create_pending_app", 1)
	env.expectCalls(t, "ask_client_id", 1)
	env.expectCalls(t, "ask_webhook_secret", 1)
	env.expectCalls(t, "complete_app", 1)
	env.expectCalls(t, "retry_or_skip", 1)
	env.expectCalls(t, "start_token_session", 2)
	linearExpectCalled(t, env, "subscribe", "subscribe app-1 org-1")
	env.expectCalls(t, "success", 1)
	env.expectCalls(t, "info Linear has no API to change an app", 1)

	// Without a terminal the failure ends setup, naming the likely cause,
	// and the app stays for the next deploy.
	unattended := unattendedLinearServiceFake(nil)
	unattended.failedSessions = 1
	linearContains(t, failLinearServiceFake(t, unattended), "client credentials are turned on")
	if unattended.current == nil || *unattended.current != *linearCurrentApp("app-1", false) {
		t.Fatalf("app = %+v", unattended.current)
	}

	// A session that does not complete at once got no token either.
	pending := unattendedLinearServiceFake(nil)
	pending.sessionStatus = "pending"
	linearContains(t, failLinearServiceFake(t, pending), "the session is `pending`")
	pending.expectCalls(t, "subscribe", 0)
}

func TestLinearServiceEnteredCredentialsLinearRefusesAreAskedForAgain(t *testing.T) {
	env := newLinearServiceFake(nil)
	env.refusedChecks = 1
	env.retry = []bool{true}
	runLinearServiceFake(t, env)
	// Nothing is stored before Linear accepts them, so the retry asks again
	// for the same pending app, and the signing secret only once they pass.
	env.expectCalls(t, "create_pending_app", 1)
	env.expectCalls(t, "ask_client_id", 2)
	env.expectCalls(t, "check_client", 2)
	env.expectCalls(t, "ask_webhook_secret", 1)
	env.expectCalls(t, "complete_app", 1)
	if env.position(t, "retry_or_skip") >= env.position(t, "ask_webhook_secret") {
		t.Fatalf("calls = %q", env.calls)
	}
}

func TestLinearServiceAnAppOnTheWebhookTransportIsReplacedByTheSameLinearApp(t *testing.T) {
	env := newLinearServiceFake(linearEarlierServiceApp())
	runLinearServiceFake(t, env)
	warning := env.calls[0]
	if !strings.HasPrefix(warning, "warning Moving this agent's Linear app to the Channel Service: deploy removes it from Agent Auth and stores it again") {
		t.Fatalf("warning = %s", warning)
	}
	linearContains(t, warning, "once its client ID and secret check out with Linear", "points it at the app's new URL")
	// Every value is asked for, and the client ID and secret checked, before
	// the earlier app goes; it is the same Linear app, so nobody chooses one.
	linearContains(t, env.steps()[0], "client ID, client secret and webhook signing secret")
	asked := env.position(t, "ask_client_id")
	want := []string{
		"ask_client_id", "ask_client_secret", "check_client client-1", "ask_webhook_secret",
		"delete_earlier_app", "create_pending_app",
	}
	if got := env.calls[asked : asked+6]; !reflect.DeepEqual(got, want) {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "choose_app_source", 0)
	// Only then is there a new URL to point the app at; setup waits until
	// someone has, and asks for nothing more.
	linearContains(t, env.steps()[1], linearServiceWebhook)
	if env.position(t, "create_pending_app") >= env.position(t, "show_app_step Point the Linear app") ||
		env.position(t, "confirm_app_settings") >= env.position(t, "complete_app") {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "ask_webhook_secret", 1)
	linearExpectCalled(t, env, "complete_app", linearServiceComplete)
	linearExpectCalled(t, env, "subscribe", "subscribe app-1 org-1")
	env.expectCalls(t, "success", 1)

	// From the env, without a terminal, too.
	unattended := unattendedLinearServiceFake(linearEarlierServiceApp())
	runLinearServiceFake(t, unattended)
	unattended.expectCalls(t, "ask_client_id", 0)
	if unattended.position(t, "delete_earlier_app") >= unattended.position(t, "create_pending_app") {
		t.Fatalf("calls = %q", unattended.calls)
	}
	linearExpectCalled(t, unattended, "subscribe", "subscribe app-1 org-1")
}

func TestLinearServiceARefusedSecretLeavesTheEarlierAppInPlace(t *testing.T) {
	env := newLinearServiceFake(linearEarlierServiceApp())
	env.refusedChecks = 1
	env.retry = []bool{true}
	runLinearServiceFake(t, env)
	// Linear refused the first secret before anything was deleted, so the
	// retry finds the earlier app and checks the same Linear app again. The
	// signing secret is asked for only once the check passes.
	if env.position(t, "retry_or_skip") >= env.position(t, "delete_earlier_app") {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "delete_earlier_app", 1)
	linearExpectCalled(t, env, "check_client", "check_client client-1", "check_client client-1")
	env.expectCalls(t, "ask_webhook_secret", 1)
	if env.position(t, "retry_or_skip") >= env.position(t, "ask_webhook_secret") {
		t.Fatalf("calls = %q", env.calls)
	}
	linearExpectCalled(t, env, "complete_app", linearServiceComplete)
	linearExpectCalled(t, env, "success", linearServiceReady())
}

func TestLinearServiceARetryAfterTheEarlierAppIsGoneSetsUpTheSameLinearApp(t *testing.T) {
	// Agent Auth fails to store the credentials after the earlier app was
	// deleted.
	env := newLinearServiceFake(linearEarlierServiceApp())
	env.completeError = &APIError{Status: http.StatusInternalServerError, Detail: "Agent Auth is down"}
	env.retry = []bool{true}
	runLinearServiceFake(t, env)
	// The retry finds only the pending app and sets up the same Linear app
	// with the values entered before the earlier app went, asking nothing
	// again. It shows where to point the app once more.
	env.expectCalls(t, "delete_earlier_app", 1)
	env.expectCalls(t, "choose_app_source", 0)
	env.expectCalls(t, "ask_client_id", 1)
	env.expectCalls(t, "ask_client_secret", 1)
	env.expectCalls(t, "check_client", 1)
	env.expectCalls(t, "ask_webhook_secret", 1)
	env.expectCalls(t, "show_app_step Point the Linear app", 2)
	if got := env.called("complete_app"); len(got) != 2 || got[1] != linearServiceComplete {
		t.Fatalf("complete_app calls = %q", got)
	}
	linearExpectCalled(t, env, "success", linearServiceReady())
}

func TestLinearServiceOnlyTheRevisionThatUsesTheChannelServiceReplacesAnEarlierApp(t *testing.T) {
	// `mda channels setup` runs against the revision that is live, which may
	// still take Linear's webhooks straight from Linear.
	for _, env := range []*linearServiceFake{
		newLinearServiceFake(linearEarlierServiceApp()),
		unattendedLinearServiceFake(linearEarlierServiceApp()),
	} {
		env.revisionLive = false
		linearContains(t, failLinearServiceFake(t, env), "Run `mda deploy`")
		if len(env.calls) != 0 {
			t.Fatalf("calls = %q", env.calls)
		}
	}
	// An app already on the Channel Service is set up as usual.
	current := newLinearServiceFake(linearCurrentApp("app-1", false))
	current.revisionLive = false
	current.installed = "org-1"
	runLinearServiceFake(t, current)
	if !reflect.DeepEqual(current.calls, []string{"subscribe app-1 org-1", linearServiceReady()}) {
		t.Fatalf("calls = %q", current.calls)
	}
}

func TestLinearServiceAnotherLinearAppNeverReplacesTheEarlierOne(t *testing.T) {
	// Without a terminal, the env's app is refused before anything changes.
	unattended := unattendedLinearServiceFake(&linearServiceApp{earlier: true, clientID: "client-0"})
	linearContains(t, failLinearServiceFake(t, unattended), "has the client ID client-0, not client-1")
	unattended.expectCalls(t, "delete_earlier_app", 0)
	unattended.expectCalls(t, "create_pending_app", 0)

	// In a terminal, so is an entered one, before its secret is asked for, and
	// a retry asks for it again.
	env := newLinearServiceFake(linearEarlierServiceApp())
	env.clientIDs = []string{"client-0"}
	env.retry = []bool{true}
	runLinearServiceFake(t, env)
	env.expectCalls(t, "ask_client_id", 2)
	env.expectCalls(t, "ask_client_secret", 1)
	env.expectCalls(t, "retry_or_skip", 1)
	if env.position(t, "retry_or_skip") >= env.position(t, "delete_earlier_app") {
		t.Fatalf("calls = %q", env.calls)
	}
	linearExpectCalled(t, env, "complete_app", linearServiceComplete)

	// Only an Agent Auth app knows its client ID: an earlier mda's plain
	// workspace connections are replaced by whatever app is entered.
	connections := unattendedLinearServiceFake(&linearServiceApp{earlier: true})
	runLinearServiceFake(t, connections)
	connections.expectCalls(t, "delete_earlier_app", 1)
}

func TestLinearServiceSaysWhoCanDeleteAnEarlierMdasConnections(t *testing.T) {
	// Only a workspace admin can delete an earlier mda's connections, so
	// anyone else learns who can, rather than a bare 403.
	env := unattendedLinearServiceFake(&linearServiceApp{earlier: true})
	env.forbidDelete = true
	message := failLinearServiceFake(t, env)
	linearContains(t, message,
		"LangSmith workspace admin",
		"mda connections delete mda/linear-app/dep-1/webhook-secret",
		"mda connections delete mda/linear-app/dep-1`")
	linearLacks(t, message, "HTTP 403")
	// Nothing new is created over the old connections.
	env.expectCalls(t, "create_pending_app", 0)
}

func TestLinearServiceALinearAppAnotherAgentHasSaysWhatToDo(t *testing.T) {
	env := unattendedLinearServiceFake(linearCurrentApp("app-1", true))
	env.completeError = &APIError{Status: http.StatusConflict, Detail: "the provider's app already belongs to another Agent Auth app"}
	linearContains(t, failLinearServiceFake(t, env), "If another agent uses it", "already belongs to another")
	env.expectCalls(t, "start_token_session", 0)
	env.expectCalls(t, "subscribe", 0)
}

func TestLinearServiceSkippingContinuesTheDeployWithoutTheChannel(t *testing.T) {
	env := newLinearServiceFake(nil)
	env.completeError = &APIError{Status: http.StatusInternalServerError, Detail: "Agent Auth is down"}
	runLinearServiceFake(t, env)
	env.expectCalls(t, "retry_or_skip", 1)
	linearContains(t, env.called("warning")[0], "Continuing without the Linear channel")
	env.expectCalls(t, "success", 0)
	// The pending app stays for the next deploy.
	if env.current == nil || *env.current != *linearCurrentApp("app-1", true) {
		t.Fatalf("app = %+v", env.current)
	}
}

func TestLinearServiceSaysWhereToChangeTheAppWithoutAWorkspace(t *testing.T) {
	unscoped := newLinearServiceFake(nil)
	unscoped.workspace = ""
	runLinearServiceFake(t, unscoped)
	notes := unscoped.called("info Linear has no API to change an app")
	if len(notes) == 0 {
		t.Fatalf("calls = %q", unscoped.calls)
	}
	linearContains(t, notes[0], "app name, description or icon", "Settings → Administration → API")
}

func TestLinearServiceSetsUpNothingWithoutHandledEvents(t *testing.T) {
	env := newLinearServiceFake(nil)
	if err := runLinearServiceSetup(env, linearServiceChannel(t, false)); err != nil {
		t.Fatal(err)
	}
	if len(env.calls) != 1 || !strings.HasPrefix(env.calls[0], "info The Linear channel handles no events") {
		t.Fatalf("calls = %q", env.calls)
	}
}

func TestLinearServiceCreatesTheAppWithoutAWorkspaceOnLinearsUnscopedPage(t *testing.T) {
	url, err := linearServiceCreateAppURL("", linearServiceSessions(t), linearServiceWebhook, linearServiceDelivery)
	if err != nil || !strings.HasPrefix(url, "https://linear.app/settings/api/applications/new?manifest=") {
		t.Fatalf("url = %s, err = %v", url, err)
	}
}

func TestLinearServiceTellsAWrongClientIDOrSecretFromAnAnswerThatSaysNothing(t *testing.T) {
	invalid := func(name string) string { return `{"error":"` + name + `","error_description":"x"}` }
	if err := linearServiceCredentialsVerdict(400, invalid("invalid_secret"), linearEnvCredentialNames); err == nil || !strings.Contains(err.Error(), linearClientSecretEnv) {
		t.Fatalf("err = %v", err)
	}
	if err := linearServiceCredentialsVerdict(400, invalid("invalid_client"), linearEnvCredentialNames); err == nil || !strings.Contains(err.Error(), linearClientIDEnv) {
		t.Fatalf("err = %v", err)
	}
	// Entered ones are named as such.
	entered := linearServiceCredentialsVerdict(401, invalid("invalid_client"), linearEnteredCredentialNames)
	if entered == nil {
		t.Fatal("no error")
	}
	linearContains(t, entered.Error(), "the client ID")
	linearLacks(t, entered.Error(), "MDA_")
	for _, silent := range []struct {
		status int
		body   string
	}{
		// Right credentials: Linear only refuses the made-up code.
		{400, invalid("invalid_grant")},
		// Anything else can't tell, so deploy goes on.
		{500, invalid("invalid_client")},
		{400, "not json"},
		{200, "{}"},
	} {
		if err := linearServiceCredentialsVerdict(silent.status, silent.body, linearEnvCredentialNames); err != nil {
			t.Errorf("%d %s: %v", silent.status, silent.body, err)
		}
	}
}

func TestLinearServiceEnvCredentialsAreAllOrNothingAndNeverPrint(t *testing.T) {
	all := []string{linearClientIDEnv, "client-1", linearClientSecretEnv, "secret-1", linearWebhookSecretEnv, "lin_wh_abc"}
	read, err := linearServiceCredentialsEnv(fileEnv(all...))
	if err != nil || read == nil || read.clientID != "client-1" {
		t.Fatalf("read = %v, err = %v", read, err)
	}
	linearLacks(t, fmt.Sprintf("%v %+v %#v", read, *read, read), "secret-1", "lin_wh_abc")
	if none, err := linearServiceCredentialsEnv(fileEnv()); err != nil || none != nil {
		t.Fatalf("none = %v, err = %v", none, err)
	}
	// The signing secret alone repairs nothing: it is one of three.
	if _, err := linearServiceCredentialsEnv(fileEnv(linearWebhookSecretEnv, "lin_wh_abc")); err == nil || !strings.Contains(err.Error(), linearClientIDEnv) {
		t.Fatalf("err = %v", err)
	}
	// Checked like an entered one, and never echoed.
	wrong := append(append([]string{}, all[:5]...), "not-a-secret")
	_, err = linearServiceCredentialsEnv(fileEnv(wrong...))
	if err == nil {
		t.Fatal("no error")
	}
	linearContains(t, err.Error(), linearWebhookSecretEnv)
	linearLacks(t, err.Error(), "not-a-secret")
}

func linearServiceApps(linear string) cannedResponse {
	return cannedResponse{http.StatusOK, `[{"id":"app-gh","provider":"github","slug":"mda/github-app/dep-1"},` + linear + `]`}
}

func linearServiceListedApp(status string) string {
	return `{"id":"app-1","provider":"linear","source":"existing","slug":"mda/linear-app/dep-1","status":"` + status + `"}`
}

// linearServiceConnectionApp is an app the webhook transport set up, on an
// OAuth connection, for the Linear app clientID.
func linearServiceConnectionApp(clientID string) string {
	return `{"id":"app-0","provider":"linear","source":"existing","slug":"mda/linear-app/dep-1","status":"active",
		"connection_id":"conn-0","app_id":"` + clientID + `"}`
}

func linearServiceConnections(slugs ...string) cannedResponse {
	items := []string{}
	for _, slug := range slugs {
		items = append(items, `{"connection_id":"id-`+slug+`","slug":"`+slug+`","kind":"secret"}`)
	}
	return cannedResponse{http.StatusOK, `{"items":[` + strings.Join(items, ",") + `]}`}
}

func linearServiceLookupWith(t *testing.T, responses ...cannedResponse) (*linearServiceApp, *stubServer) {
	t.Helper()
	stub := sequenceStub(t, responses...)
	found, err := linearServiceLookup(context.Background(), stubClient(t, stub), linearServiceDeployment)
	if err != nil {
		t.Fatal(err)
	}
	return found, stub
}

func TestLinearServiceLooksUpTheDeploymentsLinearApp(t *testing.T) {
	found, stub := linearServiceLookupWith(t, linearServiceApps(linearServiceListedApp("pending")))
	if found == nil || *found != *linearCurrentApp("app-1", true) {
		t.Fatalf("found = %+v", found)
	}
	if request := stub.recorded()[0]; request.Method != http.MethodGet || request.Path != "/v1/agent-auth/apps" || request.Query != "owner_id=dep-1" {
		t.Fatalf("request = %+v", request)
	}

	found, _ = linearServiceLookupWith(t, linearServiceApps(linearServiceConnectionApp("client-1")))
	if found == nil || *found != *linearEarlierServiceApp() {
		t.Fatalf("found = %+v", found)
	}

	// Without an app, an earlier mda's plain workspace connections.
	for _, slug := range []string{"mda/linear-app/dep-1", "mda/linear-app/dep-1/webhook-secret"} {
		found, _ = linearServiceLookupWith(t,
			cannedResponse{http.StatusOK, `[]`},
			linearServiceConnections(slug, "mda/linear-app/dep-10"))
		if found == nil || *found != (linearServiceApp{earlier: true}) {
			t.Fatalf("%s: found = %+v", slug, found)
		}
	}

	// Neither, on a LangSmith without Agent Auth apps.
	found, _ = linearServiceLookupWith(t,
		cannedResponse{http.StatusNotFound, `{}`},
		linearServiceConnections("mda/linear-app/dep-10"))
	if found != nil {
		t.Fatalf("found = %+v", found)
	}
}

func linearServiceStatusWith(t *testing.T, responses ...cannedResponse) channelStatus {
	t.Helper()
	stub := sequenceStub(t, responses...)
	status, err := linearServiceSessions(t).status(context.Background(), stubClient(t, stub), linearServiceDeployment, fileEnv())
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func TestLinearServiceStatusIsReadyOnlyOnceTheInstallationIsSubscribed(t *testing.T) {
	active := linearServiceApps(linearServiceListedApp("active"))
	installed := cannedResponse{http.StatusOK, `{"items":[{"external_id":"org-1"}]}`}
	subscriptions := func(items string) cannedResponse {
		return cannedResponse{http.StatusOK, `{"items":` + items + `}`}
	}
	one := `[{"id":"sub-1","destination":{"url":"` + linearServiceDelivery + `"}}]`
	if status := linearServiceStatusWith(t, active, installed, subscriptions(one)); status != channelReady {
		t.Fatalf("status = %+v", status)
	}
	needs := func(part string, responses ...cannedResponse) {
		t.Helper()
		status := linearServiceStatusWith(t, responses...)
		if status == channelReady || status == channelNoApp || !strings.Contains(fmt.Sprintf("%+v", status), part) {
			t.Fatalf("status = %+v, want needs setup with %q", status, part)
		}
	}
	needs("not sent", active, installed, subscriptions(`[]`))
	// Events that go to another of the Agent Server's paths, as before the
	// channel was renamed, wait for the revision that serves its path now.
	renamed := `[{"id":"sub-0","destination":{"url":"https://agent.example/channels/triage/events"}}]`
	needs("not sent to this Agent Server's /channels/linear/events", active, installed, subscriptions(renamed))
	needs("no token", active, cannedResponse{http.StatusOK, `{"items":[]}`})
	needs("not stored", linearServiceApps(linearServiceListedApp("pending")))
	// An app that sends its events straight to the Agent Server never counts
	// as ready, whatever its grant.
	needs(linearEarlierAppStatus, linearServiceApps(linearServiceConnectionApp("client-1")))
	needs(linearEarlierAppStatus, cannedResponse{http.StatusOK, `[]`}, linearServiceConnections("mda/linear-app/dep-1"))
	needs("No Linear app", cannedResponse{http.StatusOK, `[]`}, linearServiceConnections())
	// A channel without events needs no app, and nothing is asked.
	status, err := linearServiceChannel(t, false).status(context.Background(), linearOfflineClient(t), linearServiceDeployment, fileEnv())
	if err != nil || status != channelNoApp {
		t.Fatalf("status = %+v, err = %v", status, err)
	}
}

func TestLinearServicePreflightNeedsCredentialsOnlyWithoutATerminalForAnAppWithoutThem(t *testing.T) {
	ctx := context.Background()
	channel := linearServiceSessions(t)
	// Unroutable: neither check needs the network before a deployment exists.
	offline := linearOfflineClient(t)
	if err := linearServicePreflight(ctx, offline, channel, "", fileEnv(), false); err == nil ||
		!strings.Contains(err.Error(), "without a terminal deploy cannot ask for it") {
		t.Fatalf("err = %v", err)
	}
	if err := linearServicePreflight(ctx, offline, channel, "", fileEnv(), true); err != nil {
		t.Fatal(err)
	}

	// An app with its credentials stored needs nobody.
	stub := sequenceStub(t, linearServiceApps(linearServiceListedApp("active")))
	if err := linearServicePreflight(ctx, stubClient(t, stub), channel, linearServiceDeployment, fileEnv(), false); err != nil {
		t.Fatal(err)
	}
	// A pending one, or one on the webhook transport, needs the credentials;
	// the error says which.
	for _, tc := range []struct {
		app   string
		moved bool
	}{
		{linearServiceListedApp("pending"), false},
		{linearServiceConnectionApp("client-1"), true},
	} {
		stub := sequenceStub(t, linearServiceApps(tc.app))
		err := linearServicePreflight(ctx, stubClient(t, stub), channel, linearServiceDeployment, fileEnv(), false)
		if err == nil || !strings.Contains(err.Error(), linearClientSecretEnv) ||
			strings.Contains(err.Error(), "set up for the webhook transport") != tc.moved {
			t.Fatalf("moved %v: err = %v", tc.moved, err)
		}
	}
}

func TestLinearServicePreflightRefusesAnotherLinearAppThanTheOneItReplaces(t *testing.T) {
	env := fileEnv(linearClientIDEnv, "client-1", linearClientSecretEnv, "secret-1", linearWebhookSecretEnv, "lin_wh_signing")
	// Refused before the credentials go to Linear, in a terminal too.
	for _, interactive := range []bool{false, true} {
		stub := sequenceStub(t, linearServiceApps(linearServiceConnectionApp("client-0")))
		err := linearServicePreflight(context.Background(), stubClient(t, stub), linearServiceSessions(t), linearServiceDeployment, env, interactive)
		if err == nil || !strings.Contains(err.Error(), "has the client ID client-0, not client-1") {
			t.Fatalf("interactive %v: err = %v", interactive, err)
		}
	}
}

func TestLinearServicePreflightFailsOnPartialOrMalformedEnvEvenInATerminal(t *testing.T) {
	ctx := context.Background()
	offline := linearOfflineClient(t)
	onlyID := fileEnv(linearClientIDEnv, "client-1")
	if err := linearServicePreflight(ctx, offline, linearServiceSessions(t), "", onlyID, true); err == nil ||
		!strings.Contains(err.Error(), linearWebhookSecretEnv) {
		t.Fatalf("err = %v", err)
	}
	if err := linearServicePreflight(ctx, offline, linearServiceSessions(t), "", fileEnv(linearWorkspaceEnv, "a b"), true); err == nil ||
		!strings.Contains(err.Error(), linearWorkspaceEnv) {
		t.Fatalf("err = %v", err)
	}
	// A channel without events needs nothing at all.
	if err := linearServicePreflight(ctx, offline, linearServiceChannel(t, false), "", onlyID, false); err != nil {
		t.Fatal(err)
	}
}
