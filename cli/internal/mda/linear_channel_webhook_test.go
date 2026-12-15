package mda

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

const (
	linearTestWebhook    = "https://agent.example/channels/linear/events"
	linearTestRedirect   = "https://api.smith.example/v1/agent-auth/oauth/callback"
	linearTestTunnel     = "https://tunnel.trycloudflare.com/v1/agent-auth/oauth/callback"
	linearTestConnection = "11111111-2222-3333-4444-555555555555"
	linearTestCreateApp  = "create_app client-1 lin_wh_signing read,write,app:mentionable,app:assignable"
)

func linearWebhookSessions(t *testing.T) *linearChannel {
	t.Helper()
	return testLinearChannel(t, true, "")
}

func linearTestSession(status, redirect string) OAuthAuthorizationSession {
	escaped := strings.NewReplacer(":", "%3A", "/", "%2F").Replace(redirect)
	return OAuthAuthorizationSession{
		ID:              "session-1",
		Status:          status,
		VerificationURL: "https://linear.app/oauth/authorize?actor=app&redirect_uri=" + escaped,
	}
}

var (
	linearGrantMissing = AgentGrant{State: AgentGrantMissing}
	linearGrantActive  = AgentGrant{State: AgentGrantActive}
	linearGrantLapsed  = AgentGrant{State: AgentGrantAuthorizationRequired}
	linearGrantRevoked = AgentGrant{State: AgentGrantRevoked}
)

func linearGrantUnknown(status string) AgentGrant {
	return AgentGrant{State: AgentGrantUnknown, Status: status}
}

// linearOwnedApp is the deployment's Agent Auth app.
func linearOwnedApp(id, connection string, grant AgentGrant) *linearAppConnection {
	return &linearAppConnection{connectionID: connection, store: linearAppStore{appID: id}, grant: grant}
}

// linearLegacyApp is the workspace connections an earlier mda set up.
func linearLegacyApp(id, secret string, grant AgentGrant) *linearAppConnection {
	return &linearAppConnection{connectionID: id, store: linearAppStore{webhookSecretID: secret}, grant: grant}
}

// linearWebhookFake records what setup did; answers come from the queues.
type linearWebhookFake struct {
	linearCalls
	isTerminal       bool
	connections      []*linearAppConnection
	envCredentials   *linearAppCredentials
	envWebhookSecret string
	workspace        string
	// install is what starting an install returns: a new app's completes at
	// once.
	install OAuthAuthorizationSession
	// failedInstalls is how many installs fail to start, as when the app's
	// client credentials are off.
	failedInstalls int
	statuses       []string
	retry          []bool
	failCreate     bool
	// forbidConnectionDelete is whether deleting a workspace connection is
	// refused, as for anyone but a workspace admin.
	forbidConnectionDelete bool
	appSource              linearAppSource
	askedAppSource         bool
	existingSettings       string
	// redirectAnswers answers "added the redirect URI?"; Yes once they run
	// out.
	redirectAnswers []bool
	// settingsAnswers answers "set the app's settings?"; Yes once they run
	// out.
	settingsAnswers []bool
}

func newLinearWebhookFake() *linearWebhookFake {
	return &linearWebhookFake{
		isTerminal: true,
		workspace:  "acme",
		install:    linearTestSession("completed", linearTestRedirect),
		statuses:   []string{"completed"},
		appSource:  linearAppSourceNew,
	}
}

// linearAwaitingConsent is an app an earlier mda set up, which a workspace
// admin approves again.
func linearAwaitingConsent(grant AgentGrant) *linearWebhookFake {
	env := newLinearWebhookFake()
	env.connections = []*linearAppConnection{linearOwnedApp("app-0", "conn-0", grant)}
	env.install = linearTestSession("pending", linearTestRedirect)
	return env
}

func (f *linearWebhookFake) interactive() bool { return f.isTerminal }

func (f *linearWebhookFake) retryOrSkip(error) (bool, error) {
	f.record("retry_or_skip")
	return linearPop(&f.retry, false), nil
}

func (f *linearWebhookFake) success(message string) error {
	f.record("success %s", message)
	return nil
}

func (f *linearWebhookFake) info(message string) error {
	f.record("info %s", message)
	return nil
}

func (f *linearWebhookFake) warning(message string) error {
	f.record("warning %s", message)
	return nil
}

func (f *linearWebhookFake) appConnection() (*linearAppConnection, error) {
	return linearPop(&f.connections, nil), nil
}

func (f *linearWebhookFake) credentialsFromEnv() (*linearAppCredentials, error) {
	return f.envCredentials, nil
}

func (f *linearWebhookFake) webhookSecretFromEnv() (string, bool, error) {
	return f.envWebhookSecret, f.envWebhookSecret != "", nil
}

func (f *linearWebhookFake) workspaceKey() (string, error) { return f.workspace, nil }

func (f *linearWebhookFake) configuredWorkspaceKey() string { return f.workspace }

func (f *linearWebhookFake) chooseAppSource() (linearAppSource, error) {
	f.askedAppSource = true
	return f.appSource, nil
}

func (f *linearWebhookFake) showExistingAppSettings(settings string) error {
	f.existingSettings = settings
	return nil
}

func (f *linearWebhookFake) openCreatePage(url string) error {
	f.record("open_create_page %s", url)
	return nil
}

func (f *linearWebhookFake) askCredentials() (linearAppCredentials, error) {
	f.record("ask_credentials")
	return testLinearCredentials(), nil
}

func (f *linearWebhookFake) askWebhookSecret() (string, error) {
	f.record("ask_webhook_secret")
	return "lin_wh_signing", nil
}

func (f *linearWebhookFake) createApp(channel *linearChannel, credentials linearAppCredentials) (linearAppConnection, error) {
	f.record("create_app %s %s %s", credentials.clientID, credentials.webhookSecret, strings.Join(channel.scopes, ","))
	if f.failCreate {
		return linearAppConnection{}, errors.New("Agent Auth is down")
	}
	return *linearOwnedApp("app-1", "conn-1", linearGrantMissing), nil
}

func (f *linearWebhookFake) storeWebhookSecret(secret string) error {
	f.record("store_webhook_secret %s", secret)
	return nil
}

func (f *linearWebhookFake) startInstall(connectionID string) (OAuthAuthorizationSession, error) {
	f.record("start_install %s", connectionID)
	if f.failedInstalls > 0 {
		f.failedInstalls--
		return OAuthAuthorizationSession{}, errors.New("Linear refused the client credentials")
	}
	return f.install, nil
}

func (f *linearWebhookFake) confirmRedirectURI(actual string) (bool, error) {
	f.record("confirm_redirect_uri %s", actual)
	return linearPop(&f.redirectAnswers, true), nil
}

func (f *linearWebhookFake) confirmAppSettings() (bool, error) {
	f.record("confirm_app_settings")
	return linearPop(&f.settingsAnswers, true), nil
}

func (f *linearWebhookFake) openInstallPage(string) error {
	f.record("open_install_page")
	return nil
}

func (f *linearWebhookFake) nextInstallStatus(string) (string, error) {
	return linearPop(&f.statuses, "failed"), nil
}

func (f *linearWebhookFake) deleteApp(appID string) error {
	f.record("delete_app %s", appID)
	return nil
}

func (f *linearWebhookFake) deleteConnection(connectionID string) error {
	f.record("delete_connection %s", connectionID)
	if f.forbidConnectionDelete {
		return linearForbidden()
	}
	return nil
}

func (f *linearWebhookFake) deploymentID() string { return "dep-1" }

func (f *linearWebhookFake) webhookURL() string { return linearTestWebhook }

func (f *linearWebhookFake) redirectURI() string { return linearTestRedirect }

func runLinearWebhookFake(t *testing.T, env *linearWebhookFake) {
	t.Helper()
	if err := runLinearWebhookSetup(env, linearWebhookSessions(t)); err != nil {
		t.Fatalf("setup failed: %v (calls %q)", err, env.calls)
	}
}

func failLinearWebhookFake(t *testing.T, env *linearWebhookFake) string {
	t.Helper()
	err := runLinearWebhookSetup(env, linearWebhookSessions(t))
	if err == nil {
		t.Fatalf("setup succeeded (calls %q)", env.calls)
	}
	return err.Error()
}

func TestLinearWebhookCreatesAndInstallsANewAppFromAFilledInPage(t *testing.T) {
	env := newLinearWebhookFake()
	runLinearWebhookFake(t, env)

	url := strings.TrimPrefix(env.called("open_create_page")[0], "open_create_page ")
	if !strings.HasPrefix(url, "https://linear.app/acme/settings/api/applications/new?manifest=") {
		t.Fatalf("url = %s", url)
	}
	manifest := linearManifestOf(t, url)
	oauth, display, webhook := linearManifestSection(manifest, "oauth"), linearManifestSection(manifest, "display"), linearManifestSection(manifest, "webhook")
	if oauth["client_name"] != "triage-agent" {
		t.Fatalf("oauth = %v", oauth)
	}
	if description, _ := display["description"].(string); !strings.HasPrefix(description, "A Managed Deep Agent") {
		t.Fatalf("display = %v", display)
	}
	if _, has := display["iconUrl"]; has {
		t.Fatalf("display = %v", display)
	}
	if !reflect.DeepEqual(oauth["grant_types"], []any{"authorization_code", "client_credentials"}) {
		t.Fatalf("oauth = %v", oauth)
	}
	if _, has := oauth["redirect_uris"]; has {
		t.Fatalf("oauth = %v", oauth)
	}
	if webhook["url"] != linearTestWebhook ||
		!reflect.DeepEqual(webhook["resourceTypes"], []any{"AgentSessionEvent", "OAuthAuthorization", "PermissionChange"}) {
		t.Fatalf("webhook = %v", webhook)
	}
	// One app holds the credentials and the signing secret, and its token
	// comes with no install page.
	if got := env.calls[1:4]; !reflect.DeepEqual(got, []string{"ask_credentials", linearTestCreateApp, "start_install conn-1"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	if env.calls[4] != "success Linear channel ready · the Linear app sends its events to "+linearTestWebhook {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "store_webhook_secret", 0)
	env.expectCalls(t, "delete_", 0)
	if !env.askedAppSource {
		t.Fatal("the app's source was not asked for")
	}
	// Said once, on the deploy that installs the app.
	env.expectCalls(t, "info Linear has no API to change an app", 1)
}

func TestLinearWebhookFillsInTheConfiguredNameAndDescription(t *testing.T) {
	config := linearTestProviderConfig(true)
	config["app"] = map[string]any{"name": "Triage Bot", "description": "Triages new issues."}
	channel := mustPrepareLinearChannel(t, map[string]any{
		"name":           "linear",
		"provider":       "linear",
		"eventsPath":     "/channels/linear/events",
		"providerConfig": config,
	}, "triage-agent")
	url, err := linearWebhookCreateAppURL("acme", channel, linearTestWebhook)
	if err != nil {
		t.Fatal(err)
	}
	manifest := linearManifestOf(t, url)
	if linearManifestSection(manifest, "oauth")["client_name"] != "Triage Bot" ||
		!reflect.DeepEqual(manifest["display"], map[string]any{"description": "Triages new issues."}) {
		t.Fatalf("manifest = %v", manifest)
	}
}

func TestLinearWebhookPointsTheIconAtTheOneTheDeploymentServes(t *testing.T) {
	channel := linearWebhookSessions(t)
	channel.appIcon = "assets/icon.png"
	url, err := linearWebhookCreateAppURL("acme", channel, linearTestWebhook)
	if err != nil {
		t.Fatal(err)
	}
	if got := linearManifestSection(linearManifestOf(t, url), "display")["iconUrl"]; got != "https://agent.example/channels/linear/icon" {
		t.Fatalf("iconUrl = %v", got)
	}
	// The icon is served next to the events route, so the URL must end in it.
	if _, err := linearWebhookCreateAppURL("acme", channel, "https://agent.example/elsewhere"); err == nil ||
		err.Error() != "the Linear webhook URL does not end in the channel's events path" {
		t.Fatalf("err = %v", err)
	}
}

func TestLinearWebhookWritesTheManifestAsLinearReadsIt(t *testing.T) {
	url, err := linearWebhookCreateAppURL("", linearWebhookSessions(t), linearTestWebhook)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://linear.app/settings/api/applications/new?manifest=" +
		"%7B%22%24schema%22%3A%22https%3A%2F%2Flinear.app%2F.well-known%2Foauth-app-manifest.schema.json%22%2C" +
		"%22schemaVersion%22%3A%221.0.0%22%2C%22distribution%22%3A%22private%22%2C" +
		"%22display%22%3A%7B%22description%22%3A%22A+Managed+Deep+Agent+that+works+on+issues+in+this+workspace.%22%7D%2C" +
		"%22developer%22%3A%7B%22name%22%3A%22LangSmith%22%7D%2C" +
		"%22oauth%22%3A%7B%22client_name%22%3A%22triage-agent%22%2C%22client_uri%22%3A%22https%3A%2F%2Fwww.langchain.com%2Flangsmith%22%2C" +
		"%22grant_types%22%3A%5B%22authorization_code%22%2C%22client_credentials%22%5D%7D%2C" +
		"%22webhook%22%3A%7B%22url%22%3A%22https%3A%2F%2Fagent.example%2Fchannels%2Flinear%2Fevents%22%2C%22enabled%22%3Atrue%2C" +
		"%22resourceTypes%22%3A%5B%22AgentSessionEvent%22%2C%22OAuthAuthorization%22%2C%22PermissionChange%22%5D%7D%7D"
	if url != want {
		t.Fatalf("url = %s\nwant  %s", url, want)
	}
}

func TestLinearWebhookUsesCredentialsFromTheEnvWithoutAPage(t *testing.T) {
	credentials := testLinearCredentials()
	env := newLinearWebhookFake()
	env.isTerminal = false
	env.envCredentials = &credentials
	runLinearWebhookFake(t, env)
	env.expectCalls(t, "open_create_page", 0)
	env.expectCalls(t, "ask_credentials", 0)
	env.expectCalls(t, "create_app", 1)
	env.expectCalls(t, "store_webhook_secret", 0)

	// Without a terminal and without them, setup says what to set.
	unattended := newLinearWebhookFake()
	unattended.isTerminal = false
	unattended.workspace = ""
	// Without the workspace, the link opens wherever the person last was.
	linearContains(t, failLinearWebhookFake(t, unattended), linearClientIDEnv, "settings/api/applications/new", linearWorkspaceEnv)
	scoped := newLinearWebhookFake()
	scoped.isTerminal = false
	message := failLinearWebhookFake(t, scoped)
	linearContains(t, message, "linear.app/acme/settings/api")
	linearLacks(t, message, linearWorkspaceEnv)
}

func TestLinearWebhookListsAnEnvAppsSettingsAndWaitsForThemInATerminal(t *testing.T) {
	credentials := testLinearCredentials()
	env := newLinearWebhookFake()
	env.envCredentials = &credentials
	env.settingsAnswers = []bool{false}
	runLinearWebhookFake(t, env)

	warning := env.called("warning Point your Linear app")[0]
	linearContains(t, warning, "Client credentials: turn on", "URL "+linearTestWebhook, "Linear can't tell deploy what the app has set")
	linearLacks(t, warning, "Redirect URIs", "prompts below")
	// "No" asks again; the install starts only after "Yes".
	env.expectCalls(t, "confirm_app_settings", 2)
	env.expectCalls(t, "info Agent Auth can't get the app's token", 1)
	if env.lastPosition(t, "confirm_app_settings") >= env.position(t, "start_install") {
		t.Fatalf("calls = %q", env.calls)
	}

	// Without a terminal the settings come before the install, unasked.
	unattended := newLinearWebhookFake()
	unattended.isTerminal = false
	unattended.envCredentials = &credentials
	runLinearWebhookFake(t, unattended)
	unattended.expectCalls(t, "confirm_app_settings", 0)
	if unattended.position(t, "warning Point your Linear app") >= unattended.position(t, "start_install") {
		t.Fatalf("calls = %q", unattended.calls)
	}

	// A new app from deploy's page is filled in, so nothing is listed.
	created := newLinearWebhookFake()
	runLinearWebhookFake(t, created)
	created.expectCalls(t, "warning Point your Linear app", 0)
	created.expectCalls(t, "confirm_app_settings", 0)
}

func TestLinearWebhookTellsAWrongClientIDOrSecretFromAnAnswerThatSaysNothing(t *testing.T) {
	invalid := func(name string) string { return `{"error":"` + name + `","error_description":"x"}` }
	if err := linearWebhookCredentialsVerdict(400, invalid("invalid_secret")); err == nil || !strings.Contains(err.Error(), linearClientSecretEnv) {
		t.Fatalf("err = %v", err)
	}
	if err := linearWebhookCredentialsVerdict(400, invalid("invalid_client")); err == nil || !strings.Contains(err.Error(), linearClientIDEnv) {
		t.Fatalf("err = %v", err)
	}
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
		if err := linearWebhookCredentialsVerdict(silent.status, silent.body); err != nil {
			t.Errorf("%d %s: %v", silent.status, silent.body, err)
		}
	}
}

func TestLinearWebhookSaysWhenAgentAuthRedirectsElsewhere(t *testing.T) {
	env := linearAwaitingConsent(linearGrantLapsed)
	env.install = linearTestSession("pending", linearTestTunnel)
	runLinearWebhookFake(t, env)
	// Asked about before the install page opens, not after.
	if env.position(t, "confirm_redirect_uri "+linearTestTunnel) >= env.position(t, "open_install_page") {
		t.Fatalf("calls = %q", env.calls)
	}

	// A redirect URI the app already lists needs nothing.
	listed := linearAwaitingConsent(linearGrantLapsed)
	runLinearWebhookFake(t, listed)
	listed.expectCalls(t, "confirm_redirect_uri", 0)
}

func TestLinearWebhookANoToTheRedirectURIAsksAgainBeforeTheInstallPageOpens(t *testing.T) {
	env := linearAwaitingConsent(linearGrantLapsed)
	env.install = linearTestSession("pending", linearTestTunnel)
	env.redirectAnswers = []bool{false, false}
	runLinearWebhookFake(t, env)
	env.expectCalls(t, "confirm_redirect_uri", 3)
	env.expectCalls(t, "info Linear refuses the approval", 2)
	if env.lastPosition(t, "confirm_redirect_uri") >= env.position(t, "open_install_page") {
		t.Fatalf("calls = %q", env.calls)
	}

	// Without a terminal nobody is asked: deploy prints the URI and goes on.
	unattended := linearAwaitingConsent(linearGrantLapsed)
	unattended.isTerminal = false
	unattended.install = linearTestSession("pending", linearTestTunnel)
	runLinearWebhookFake(t, unattended)
	unattended.expectCalls(t, "confirm_redirect_uri", 0)
	unattended.expectCalls(t, "warning Agent Auth expects Linear to redirect", 1)
}

func TestLinearWebhookRemovesAnUnfinishedInstallAndOffersToTryAgain(t *testing.T) {
	credentials := testLinearCredentials()
	env := newLinearWebhookFake()
	env.failedInstalls = 1
	env.retry = []bool{true}
	runLinearWebhookFake(t, env)
	// The failed attempt's app goes, with its connection and secret.
	if got := env.called("delete_"); !reflect.DeepEqual(got, []string{"delete_app app-1"}) {
		t.Fatalf("deleted %q", got)
	}
	env.expectCalls(t, "create_app", 2)
	env.expectCalls(t, "retry_or_skip", 1)
	env.expectCalls(t, "start_install", 2)
	env.expectCalls(t, "success", 1)

	// Without a terminal the failure ends setup, naming the likely cause.
	unattended := newLinearWebhookFake()
	unattended.isTerminal = false
	unattended.envCredentials = &credentials
	unattended.failedInstalls = 1
	linearContains(t, failLinearWebhookFake(t, unattended), "client credentials are turned on", "Linear refused the client credentials")
	if got := unattended.called("delete_"); !reflect.DeepEqual(got, []string{"delete_app app-1"}) {
		t.Fatalf("deleted %q", got)
	}

	// An install that does not complete at once is no token either.
	pending := newLinearWebhookFake()
	pending.isTerminal = false
	pending.envCredentials = &credentials
	pending.install = linearTestSession("pending", linearTestRedirect)
	linearContains(t, failLinearWebhookFake(t, pending), "the install is `pending`")
	pending.expectCalls(t, "open_install_page", 0)
	if got := pending.called("delete_"); !reflect.DeepEqual(got, []string{"delete_app app-1"}) {
		t.Fatalf("deleted %q", got)
	}

	// Skipping continues the deploy without the channel.
	skip := newLinearWebhookFake()
	skip.failCreate = true
	runLinearWebhookFake(t, skip)
	linearContains(t, skip.called("warning")[0], "Continuing without the Linear channel")
}

func TestLinearWebhookFinishesWhatAnEarlierSetupLeft(t *testing.T) {
	// An earlier mda's install, missing the signing secret.
	env := newLinearWebhookFake()
	env.connections = []*linearAppConnection{linearLegacyApp("conn-1", "", linearGrantActive)}
	runLinearWebhookFake(t, env)
	if got := env.calls[:2]; !reflect.DeepEqual(got, []string{"ask_webhook_secret", "store_webhook_secret lin_wh_signing"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	env.expectCalls(t, "start_install", 0)

	// An install that never finished starts over with new credentials.
	stale := newLinearWebhookFake()
	stale.connections = []*linearAppConnection{linearOwnedApp("app-0", "conn-0", linearGrantMissing)}
	runLinearWebhookFake(t, stale)
	if got := stale.called("delete_"); !reflect.DeepEqual(got, []string{"delete_app app-0"}) {
		t.Fatalf("deleted %q", got)
	}
	stale.expectCalls(t, "ask_credentials", 1)
	stale.expectCalls(t, "create_app", 1)

	// So does an earlier mda's, whose connections go one by one.
	stale = newLinearWebhookFake()
	stale.connections = []*linearAppConnection{linearLegacyApp("conn-0", "secret-0", linearGrantMissing)}
	runLinearWebhookFake(t, stale)
	if got := stale.called("delete_"); !reflect.DeepEqual(got, []string{"delete_connection secret-0", "delete_connection conn-0"}) {
		t.Fatalf("deleted %q", got)
	}
	stale.expectCalls(t, "create_app", 1)

	// A ready app needs nothing, and setup never asks Linear about it.
	ready := newLinearWebhookFake()
	ready.connections = []*linearAppConnection{linearOwnedApp("app-1", "conn-1", linearGrantActive)}
	runLinearWebhookFake(t, ready)
	if !strings.HasPrefix(ready.calls[0], "success Linear channel ready · ") {
		t.Fatalf("calls = %q", ready.calls)
	}
	ready.expectCalls(t, "start_install", 0)
	ready.expectCalls(t, "delete_", 0)

	// An earlier mda's ready connections are kept as they are.
	kept := newLinearWebhookFake()
	kept.connections = []*linearAppConnection{linearLegacyApp("conn-1", "secret-1", linearGrantActive)}
	runLinearWebhookFake(t, kept)
	if len(kept.calls) != 1 || !strings.HasPrefix(kept.calls[0], "success Linear channel ready · ") {
		t.Fatalf("calls = %q", kept.calls)
	}
}

func TestLinearWebhookSaysWhereTheAppChangesOnceWhenItIsInstalled(t *testing.T) {
	env := newLinearWebhookFake()
	runLinearWebhookFake(t, env)
	env.expectCalls(t, "info Linear has no API to change an app", 1)
	linearContains(t, env.called("info Linear has no API to change an app")[0],
		"app name, description or icon", "https://linear.app/acme/settings/api")

	// Without a workspace key, it names where the page is.
	unscoped := newLinearWebhookFake()
	unscoped.workspace = ""
	runLinearWebhookFake(t, unscoped)
	linearContains(t, unscoped.called("info Linear has no API to change an app")[0], "Settings → Administration → API")

	// A redeploy that keeps the app only says it is ready.
	kept := newLinearWebhookFake()
	kept.connections = []*linearAppConnection{linearOwnedApp("app-1", "conn-1", linearGrantActive)}
	runLinearWebhookFake(t, kept)
	if !reflect.DeepEqual(kept.calls, []string{"success Linear channel ready · the Linear app sends its events to " + linearTestWebhook}) {
		t.Fatalf("calls = %q", kept.calls)
	}
}

func TestLinearWebhookAsksForConsentAgainWhenTheGrantLapsed(t *testing.T) {
	// The app and its secret stay: only the admin's approval is needed.
	env := linearAwaitingConsent(linearGrantLapsed)
	runLinearWebhookFake(t, env)
	if !strings.HasPrefix(env.calls[0], "warning Linear stopped renewing") ||
		!reflect.DeepEqual(env.calls[1:3], []string{"start_install conn-0", "open_install_page"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	for _, untouched := range []string{"delete_", "ask_credentials", "open_create_page", "create_app"} {
		env.expectCalls(t, untouched, 0)
	}
	env.expectCalls(t, "success", 1)

	// A missing signing secret of an earlier mda's install is stored along
	// the way.
	unsigned := newLinearWebhookFake()
	unsigned.install = linearTestSession("pending", linearTestRedirect)
	unsigned.connections = []*linearAppConnection{linearLegacyApp("conn-0", "", linearGrantLapsed)}
	runLinearWebhookFake(t, unsigned)
	if got := unsigned.called("store_webhook_secret"); !reflect.DeepEqual(got, []string{"store_webhook_secret lin_wh_signing"}) {
		t.Fatalf("stored %q", got)
	}
	if got := unsigned.called("start_install"); !reflect.DeepEqual(got, []string{"start_install conn-0"}) {
		t.Fatalf("installs %q", got)
	}

	// Without a terminal, deploy prints the link and waits for it.
	unattended := linearAwaitingConsent(linearGrantLapsed)
	unattended.isTerminal = false
	runLinearWebhookFake(t, unattended)
	unattended.expectCalls(t, "open_install_page", 1)
	unattended.expectCalls(t, "success", 1)

	// A consent that fails keeps the app, to approve again next time.
	refusedConsent := linearAwaitingConsent(linearGrantLapsed)
	refusedConsent.statuses = []string{"failed"}
	runLinearWebhookFake(t, refusedConsent)
	refusedConsent.expectCalls(t, "delete_", 0)
	refusedConsent.expectCalls(t, "retry_or_skip", 1)
	warnings := refusedConsent.called("warning")
	linearContains(t, warnings[len(warnings)-1], "Continuing without the Linear channel")

	// With client credentials, Agent Auth gets the token back at once.
	renewed := newLinearWebhookFake()
	renewed.connections = []*linearAppConnection{linearOwnedApp("app-0", "conn-0", linearGrantLapsed)}
	runLinearWebhookFake(t, renewed)
	if got := renewed.called("start_install"); !reflect.DeepEqual(got, []string{"start_install conn-0"}) {
		t.Fatalf("installs %q", got)
	}
	renewed.expectCalls(t, "open_install_page", 0)
	renewed.expectCalls(t, "success", 1)
}

func TestLinearWebhookAsksForConsentAgainWhenTheGrantWasRevoked(t *testing.T) {
	// A revoke keeps the app and its secret, like a lapsed grant: it does not
	// delete the connection or ask for a new app.
	env := linearAwaitingConsent(linearGrantRevoked)
	runLinearWebhookFake(t, env)
	if !strings.HasPrefix(env.calls[0], "warning This Agent Server's access to the Linear app was revoked") ||
		!reflect.DeepEqual(env.calls[1:3], []string{"start_install conn-0", "open_install_page"}) {
		t.Fatalf("calls = %q", env.calls)
	}
	for _, untouched := range []string{"delete_", "ask_credentials", "create_app"} {
		env.expectCalls(t, untouched, 0)
	}
	env.expectCalls(t, "success", 1)
}

func TestLinearWebhookWarnsAboutAGrantStatusItDoesNotKnowAndKeepsTheApp(t *testing.T) {
	env := newLinearWebhookFake()
	env.connections = []*linearAppConnection{linearOwnedApp("app-1", "conn-1", linearGrantUnknown("suspended"))}
	runLinearWebhookFake(t, env)
	env.expectCalls(t, "warning", 1)
	linearContains(t, env.called("warning")[0], "`suspended`")
	// Neither healthy without a word nor a reason to fail or re-consent.
	for _, untouched := range []string{"start_install", "delete_", "create_app"} {
		env.expectCalls(t, untouched, 0)
	}
	env.expectCalls(t, "success", 1)

	// A missing signing secret is still stored, also without a terminal.
	unsigned := newLinearWebhookFake()
	unsigned.isTerminal = false
	unsigned.envWebhookSecret = "lin_wh_from_env"
	unsigned.connections = []*linearAppConnection{linearLegacyApp("conn-1", "", linearGrantUnknown("suspended"))}
	runLinearWebhookFake(t, unsigned)
	if got := unsigned.called("store_webhook_secret"); !reflect.DeepEqual(got, []string{"store_webhook_secret lin_wh_from_env"}) {
		t.Fatalf("stored %q", got)
	}
}

func TestLinearWebhookSetsUpNothingWithoutHandledEvents(t *testing.T) {
	env := newLinearWebhookFake()
	if err := runLinearWebhookSetup(env, testLinearChannel(t, false, "")); err != nil {
		t.Fatal(err)
	}
	if len(env.calls) != 1 || !strings.HasPrefix(env.calls[0], "info The Linear channel handles no events") {
		t.Fatalf("calls = %q", env.calls)
	}
}

func TestLinearWebhookCreatesTheAppWithoutAWorkspaceOnLinearsUnscopedPage(t *testing.T) {
	url, err := linearWebhookCreateAppURL("", linearWebhookSessions(t), linearTestWebhook)
	if err != nil || !strings.HasPrefix(url, "https://linear.app/settings/api/applications/new?manifest=") {
		t.Fatalf("url = %s, err = %v", url, err)
	}
}

func TestLinearWebhookStoresAMissingSigningSecretFromTheEnvAlone(t *testing.T) {
	installed := func() []*linearAppConnection {
		return []*linearAppConnection{linearLegacyApp("conn-1", "", linearGrantActive)}
	}
	// Without a terminal, the signing secret alone repairs the install.
	env := newLinearWebhookFake()
	env.isTerminal = false
	env.connections = installed()
	env.envWebhookSecret = "lin_wh_from_env"
	runLinearWebhookFake(t, env)
	if got := env.called("store_webhook_secret"); !reflect.DeepEqual(got, []string{"store_webhook_secret lin_wh_from_env"}) {
		t.Fatalf("stored %q", got)
	}
	env.expectCalls(t, "ask_", 0)
	env.expectCalls(t, "start_install", 0)

	// Without it, deploy names just that variable.
	missing := newLinearWebhookFake()
	missing.isTerminal = false
	missing.connections = installed()
	message := failLinearWebhookFake(t, missing)
	linearContains(t, message, "Set MDA_LINEAR_WEBHOOK_SECRET")
	linearLacks(t, message, "MDA_LINEAR_CLIENT_ID")
}

func TestLinearWebhookReadsTheSigningSecretAloneFromTheEnv(t *testing.T) {
	if secret, ok, err := linearSigningSecretEnv(fileEnv(linearWebhookSecretEnv, "lin_wh_abc")); err != nil || !ok || secret != "lin_wh_abc" {
		t.Fatalf("secret = %q, %v, %v", secret, ok, err)
	}
	if _, ok, err := linearSigningSecretEnv(fileEnv()); err != nil || ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
	// Checked like a pasted one, and never echoed.
	_, _, err := linearSigningSecretEnv(fileEnv(linearWebhookSecretEnv, "not-a-secret"))
	if err == nil {
		t.Fatal("no error")
	}
	linearContains(t, err.Error(), linearWebhookSecretEnv)
	linearLacks(t, err.Error(), "not-a-secret")
	// The other two are not needed for it, while a new app still needs all
	// three.
	if _, err := linearWebhookCredentialsEnv(fileEnv(linearWebhookSecretEnv, "lin_wh_abc")); err == nil {
		t.Fatal("a signing secret alone made a new app's credentials")
	}
	all, err := linearWebhookCredentialsEnv(fileEnv(linearClientIDEnv, "id", linearClientSecretEnv, "secret", linearWebhookSecretEnv, "lin_wh_abc"))
	if err != nil || all == nil || *all != (linearAppCredentials{clientID: "id", clientSecret: "secret", webhookSecret: "lin_wh_abc"}) {
		t.Fatalf("credentials = %v, err = %v", all, err)
	}
	// In a terminal, the signing secret alone repairs an installed app.
	if err := linearInteractiveCredentialsEnv(fileEnv(linearWebhookSecretEnv, "lin_wh_abc")); err != nil {
		t.Fatal(err)
	}
	if err := linearInteractiveCredentialsEnv(fileEnv()); err != nil {
		t.Fatal(err)
	}
	if err := linearInteractiveCredentialsEnv(fileEnv(linearClientIDEnv, "id")); err == nil {
		t.Fatal("a client ID alone passed")
	}
}

func TestLinearWebhookUsesAnExistingAppPointedAtTheDeployment(t *testing.T) {
	env := newLinearWebhookFake()
	env.appSource = linearAppSourceExisting
	runLinearWebhookFake(t, env)

	env.expectCalls(t, "open_create_page", 0)
	linearContains(t, env.existingSettings,
		"https://linear.app/acme/settings/api",
		"Client credentials: turn on",
		"URL "+linearTestWebhook,
		"events: AgentSessionEvent, OAuthAuthorization, PermissionChange",
		"prompts below")
	if got := env.calls[:3]; !reflect.DeepEqual(got, []string{"ask_credentials", linearTestCreateApp, "start_install conn-1"}) {
		t.Fatalf("calls = %q", env.calls)
	}
}

func TestLinearWebhookEnvCredentialsOrNoTerminalNeverAskWhereTheAppComesFrom(t *testing.T) {
	credentials := testLinearCredentials()
	withEnv := newLinearWebhookFake()
	withEnv.envCredentials = &credentials
	runLinearWebhookFake(t, withEnv)
	if withEnv.askedAppSource {
		t.Fatal("asked with credentials in the env")
	}

	unattended := newLinearWebhookFake()
	unattended.isTerminal = false
	failLinearWebhookFake(t, unattended)
	if unattended.askedAppSource {
		t.Fatal("asked without a terminal")
	}
}

func TestLinearWebhookSaysWhoCanDeleteAnEarlierMdasUnfinishedSetup(t *testing.T) {
	// Only a workspace admin can delete an earlier mda's connections, so
	// anyone else learns who can, rather than a bare 403.
	credentials := testLinearCredentials()
	env := newLinearWebhookFake()
	env.isTerminal = false
	env.envCredentials = &credentials
	env.forbidConnectionDelete = true
	env.connections = []*linearAppConnection{linearLegacyApp("conn-0", "secret-0", linearGrantMissing)}
	message := failLinearWebhookFake(t, env)
	linearContains(t, message,
		"LangSmith workspace admin",
		"mda connections delete mda/linear-app/dep-1/webhook-secret",
		"mda connections delete mda/linear-app/dep-1`")
	linearLacks(t, message, "HTTP 403")
	// Nothing new is created over the old connections.
	env.expectCalls(t, "create_app", 0)
}

func TestLinearWebhookLooksUpTheDeploymentsLinearApp(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{http.StatusOK, `[
			{"id":"app-gh","provider":"github","slug":"mda/github-app/dep-1","connection_id":"conn-gh"},
			{"id":"app-1","provider":"linear","source":"existing","slug":"mda/linear-app/dep-1","connection_id":"` + linearTestConnection + `"}]`},
		// The app's connection, with no grant yet.
		cannedResponse{http.StatusOK, `{"connection_id":"` + linearTestConnection + `"}`},
	)
	found, err := linearLookupAppConnection(context.Background(), stubClient(t, stub), "dep-1")
	if err != nil || found == nil {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if *found != *linearOwnedApp("app-1", linearTestConnection, linearGrantMissing) {
		t.Fatalf("found = %+v", *found)
	}
	requests := stub.recorded()
	if requests[0].Method != http.MethodGet || requests[0].Path != "/v1/agent-auth/apps" || requests[0].Query != "owner_id=dep-1" {
		t.Fatalf("apps request = %+v", requests[0])
	}
	if requests[1].Path != "/v1/agent-auth/connections/"+linearTestConnection || requests[1].Query == "" {
		t.Fatalf("grant request = %+v", requests[1])
	}
}

func TestLinearWebhookFindsAnEarlierMdasConnectionsWithoutAnApp(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{http.StatusOK, `[]`},
		cannedResponse{http.StatusOK, `{"items":[
			{"connection_id":"conn-0","slug":"mda/linear-app/dep-1","kind":"oauth"},
			{"connection_id":"secret-0","slug":"mda/linear-app/dep-1/webhook-secret","kind":"secret"},
			{"connection_id":"other","slug":"mda/linear-app/dep-10","kind":"oauth"}]}`},
		cannedResponse{http.StatusOK, `{"connection_id":"conn-0"}`},
	)
	found, err := linearLookupAppConnection(context.Background(), stubClient(t, stub), "dep-1")
	if err != nil || found == nil {
		t.Fatalf("found = %v, err = %v", found, err)
	}
	if *found != *linearLegacyApp("conn-0", "secret-0", linearGrantMissing) {
		t.Fatalf("found = %+v", *found)
	}

	// Neither: no app yet.
	stub = sequenceStub(t,
		// A LangSmith without Agent Auth apps.
		cannedResponse{http.StatusNotFound, `{}`},
		cannedResponse{http.StatusOK, `{"items":[]}`},
	)
	if found, err := linearLookupAppConnection(context.Background(), stubClient(t, stub), "dep-1"); err != nil || found != nil {
		t.Fatalf("found = %v, err = %v", found, err)
	}
}

func TestLinearWebhookAppStatusIsReadyOnlyWithAnActiveGrantAndItsSecret(t *testing.T) {
	for name, tc := range map[string]struct {
		connection *linearAppConnection
		want       channelStatus
	}{
		"no app":            {nil, channelNeedsSetup("No Linear app is set up for this Agent Server yet.")},
		"no token":          {linearOwnedApp("app", "conn", linearGrantMissing), channelNeedsSetup("Agent Auth has no token for the Linear app yet.")},
		"revoked":           {linearOwnedApp("app", "conn", linearGrantRevoked), channelNeedsSetup(linearRevokedGrant)},
		"lapsed":            {linearOwnedApp("app", "conn", linearGrantLapsed), channelNeedsSetup(linearLapsedGrant)},
		"no signing secret": {linearLegacyApp("conn", "", linearGrantActive), channelNeedsSetup("The Linear app is installed, but its webhook signing secret is not stored.")},
		"unknown grant":     {linearOwnedApp("app", "conn", linearGrantUnknown("paused")), channelNeedsSetup(linearUnknownGrantWarning("paused"))},
		"app":               {linearOwnedApp("app", "conn", linearGrantActive), channelReady},
		"connections":       {linearLegacyApp("conn", "secret", linearGrantActive), channelReady},
	} {
		if got := linearWebhookAppStatus(tc.connection); got != tc.want {
			t.Errorf("%s: status = %+v", name, got)
		}
	}
}

// What a deploy without a terminal would hit is checked as such even when a
// terminal is attached, so `mda channels setup` in one reports what CI hits.
func TestLinearWebhookPreflightFollowsTheTerminalItIsGiven(t *testing.T) {
	// Unroutable: neither check needs the network before a deployment exists.
	client := linearOfflineClient(t)
	channel := linearWebhookSessions(t)

	err := linearWebhookPreflight(context.Background(), client, channel, "", fileEnv(), false)
	if err == nil || !strings.Contains(err.Error(), "without a terminal deploy cannot ask for it") {
		t.Fatalf("err = %v", err)
	}
	if err := linearWebhookPreflight(context.Background(), client, channel, "", fileEnv(), true); err != nil {
		t.Fatal(err)
	}
	// Through the channel, as deploy runs it.
	if err := channel.preflight(context.Background(), &preflightTarget{client: client, env: fileEnv(), interactive: true}); err != nil {
		t.Fatal(err)
	}
	// Malformed CLI-only settings fail in a terminal too, before the network.
	for _, env := range []Env{
		fileEnv(linearWorkspaceEnv, "a b"),
		fileEnv(linearWebhookSecretEnv, "not-a-secret"),
		fileEnv(linearClientIDEnv, "client-1"),
	} {
		if err := linearWebhookPreflight(context.Background(), client, channel, "", env, true); err == nil {
			t.Errorf("%v: no error", env.File)
		}
	}
	// A channel without events needs nothing at all.
	if err := linearWebhookPreflight(context.Background(), client, testLinearChannel(t, false, ""), "", fileEnv(linearClientIDEnv, "client-1"), false); err != nil {
		t.Fatal(err)
	}
}

// linearListedApp is the deployment's app as Agent Auth lists it, with or
// without an OAuth connection.
func linearListedApp(connectionID string) cannedResponse {
	connection := ""
	if connectionID != "" {
		connection = `,"connection_id":"` + connectionID + `"`
	}
	return cannedResponse{http.StatusOK, `[{"id":"app-1","provider":"linear","source":"existing",
		"slug":"mda/linear-app/dep-1","status":"active"` + connection + `}]`}
}

func TestLinearWebhookAnAppOnTheChannelServiceStopsTheDeployBeforeAnythingIsUploaded(t *testing.T) {
	channel := linearWebhookSessions(t)
	for _, interactive := range []bool{true, false} {
		stub := sequenceStub(t, linearListedApp(""))
		err := linearWebhookPreflight(context.Background(), stubClient(t, stub), channel, "dep-1", fileEnv(), interactive)
		if err == nil || !strings.Contains(err.Error(), "back to the webhook transport isn't supported") {
			t.Fatalf("interactive %v: err = %v", interactive, err)
		}
	}
	// Setup and status read the app the same way.
	stub := sequenceStub(t, linearListedApp(""))
	if _, err := linearLookupAppConnection(context.Background(), stubClient(t, stub), "dep-1"); err == nil || !strings.Contains(err.Error(), "isn't supported") {
		t.Fatalf("err = %v", err)
	}
	stub = sequenceStub(t, linearListedApp(""))
	if _, err := channel.status(context.Background(), stubClient(t, stub), "dep-1", fileEnv()); err == nil || !strings.Contains(err.Error(), "isn't supported") {
		t.Fatalf("err = %v", err)
	}

	// An app on its connection goes on to the usual checks.
	stub = sequenceStub(t, linearListedApp(linearTestConnection))
	if err := linearWebhookPreflight(context.Background(), stubClient(t, stub), channel, "dep-1", fileEnv(), true); err != nil {
		t.Fatal(err)
	}
}

func TestLinearWebhookPreflightWithoutATerminalKeepsAnInstalledApp(t *testing.T) {
	channel := linearWebhookSessions(t)
	connection := cannedResponse{http.StatusOK, `{"connection_id":"` + linearTestConnection + `","credential":{"credential_id":"88888888-8888-4888-8888-888888888888"}}`}
	credential := cannedResponse{http.StatusOK, `{"oauth2":{"status":"authorization_required"}}`}
	// The app is listed for the transport check, then for its grant.
	stub := sequenceStub(t, linearListedApp(linearTestConnection), linearListedApp(linearTestConnection), connection, credential)
	if err := linearWebhookPreflight(context.Background(), stubClient(t, stub), channel, "dep-1", fileEnv(), false); err != nil {
		t.Fatal(err)
	}
	// One whose install never finished needs a new app's credentials.
	stub = sequenceStub(t, linearListedApp(linearTestConnection), linearListedApp(linearTestConnection),
		cannedResponse{http.StatusOK, `{"connection_id":"` + linearTestConnection + `"}`})
	err := linearWebhookPreflight(context.Background(), stubClient(t, stub), channel, "dep-1", fileEnv(linearWorkspaceEnv, "acme"), false)
	if err == nil {
		t.Fatal("no error")
	}
	linearContains(t, err.Error(), "without a terminal deploy cannot ask for it", linearClientSecretEnv)
	linearLacks(t, err.Error(), linearWorkspaceEnv)
}

func TestLinearWebhookANewAppStoredWithoutAConnectionIsRemovedForTheChannelService(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{http.StatusCreated, `{"app":{"id":"app-1","provider":"linear","source":"existing",
			"slug":"mda/linear-app/dep-1","status":"active"}}`},
		cannedResponse{http.StatusNoContent, ""},
	)
	env := &linearWebhookLiveSetup{
		ctx:        context.Background(),
		term:       &Terminal{Stderr: &bytes.Buffer{}},
		agentAuth:  stubClient(t, stub),
		deployment: "dep-1",
		webhook:    linearTestWebhook,
		redirect:   linearTestRedirect,
		env:        fileEnv(),
	}
	_, err := env.createApp(linearWebhookSessions(t), testLinearCredentials())
	if err == nil || !strings.Contains(err.Error(), "needs the Channel Service") {
		t.Fatalf("err = %v", err)
	}
	requests := stub.recorded()
	if len(requests) != 2 ||
		requests[0].Method != http.MethodPost || requests[0].Path != "/v1/agent-auth/apps" ||
		requests[1].Method != http.MethodDelete || requests[1].Path != "/v1/agent-auth/apps/app-1" {
		t.Fatalf("requests = %+v", requests)
	}
}

func TestLinearRedirectURIOfAnAuthorizeURL(t *testing.T) {
	if got, ok := linearRedirectURIOf(linearTestSession("pending", linearTestRedirect).VerificationURL); !ok || got != linearTestRedirect {
		t.Fatalf("redirect = %q, %v", got, ok)
	}
	for _, none := range []string{"", "not a url", "https://linear.app/oauth/authorize?actor=app"} {
		if got, ok := linearRedirectURIOf(none); ok {
			t.Errorf("%q: redirect = %q", none, got)
		}
	}
}
