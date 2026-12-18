package mda

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	githubServiceTestApp     = "app-1"
	githubServiceTestWebhook = "https://agent.example/channels/github/events"
	githubServiceTestIngress = "https://ls.example/v2/channels/ingress/tenant-1/github/app-1"
	githubServiceTestEvents  = "https://ls.example/v2/channels/ingress/tenant-1/github/app-1/events"
)

func githubServiceTestChannel() *githubChannel {
	return &githubChannel{
		name:       "github",
		eventsPath: "/channels/github/events",
		handled:    []string{"issues.opened"},
		events:     []string{"issues"},
		// Every channel's App has metadata.
		permissions: map[string]githubPermissionLevel{
			"issues":   githubPermissionWrite,
			"metadata": githubPermissionRead,
		},
		appName:   "acme-triage",
		transport: githubTransportChannelService,
	}
}

// githubServiceTestAgentApp is the deployment's App, brought and active,
// changed by each of changes.
func githubServiceTestAgentApp(changes ...func(*AgentAuthApp)) *AgentAuthApp {
	app := &AgentAuthApp{
		ID: githubServiceTestApp, Provider: "github", Source: "existing", Slug: "mda/github-app/dep",
		AppID: "42", Status: "active", OAuthProviderID: "provider-1",
	}
	for _, change := range changes {
		change(app)
	}
	return app
}

func githubServicePendingApp(app *AgentAuthApp) {
	app.Source, app.AppID, app.Status = "manifest", "", "pending"
}

func githubServiceOnConnection(app *AgentAuthApp) { app.ConnectionID = "conn-1" }

func githubServiceTestSession(status string) OAuthAuthorizationSession {
	return OAuthAuthorizationSession{ID: "session-1", Status: status, VerificationURL: "https://ls.example/setup"}
}

// githubServiceTestInstallation is an installation of the App in a report.
type githubServiceTestInstallation struct {
	id        uint64
	suspended bool
}

// githubServiceTestReport is GitHub's report: the App's webhook ("" for none)
// and its installations. The App and every installation have what
// githubServiceTestChannel needs.
func githubServiceTestReport(webhook string, installations ...githubServiceTestInstallation) GitHubSyncOutcome {
	status := &GitHubChannelStatus{
		App: GitHubApp{
			ID: 42, Slug: "acme-triage",
			Owner:       GitHubAccount{Login: "acme", Kind: "Organization"},
			Permissions: map[string]string{"issues": "write", "metadata": "read"},
			Events:      []string{"issues"},
		},
	}
	if webhook != "" {
		status.App.WebhookURL = &webhook
	}
	for _, installation := range installations {
		reported := GitHubInstallation{
			ID:          installation.id,
			Account:     GitHubAccount{Login: "acme", Kind: "Organization"},
			Permissions: map[string]string{"issues": "write", "metadata": "read"},
		}
		if installation.suspended {
			suspendedAt := "2026-12-01T00:00:00Z"
			reported.SuspendedAt = &suspendedAt
		}
		status.Installations = append(status.Installations, reported)
	}
	return GitHubSyncOutcome{Kind: GitHubSynced, Status: status}
}

// githubServiceTestTokenScopes is the scopes a recorded installation's token
// was limited to.
type githubServiceTestTokenScopes struct {
	installation uint64
	scopes       []string
}

type githubServiceFake struct {
	isTerminal bool
	current    *AgentAuthApp
	// source is what the env vars say about the App's source, if anything.
	source  *githubAppSource
	replace bool
	reports []GitHubSyncOutcome
	// recorded are the installations Agent Auth has recorded.
	recorded []string
	// broughtAppID is the App ID the user enters when bringing an App.
	broughtAppID string
	revisionLive bool
	// tokenScoped is the scopes each recorded installation's token was limited
	// to.
	tokenScoped []githubServiceTestTokenScopes
	// providerScopes is what the App's provider allows; the channel's unless
	// a test says.
	providerScopes []string
	// failing are the installations whose recording fails.
	failing []uint64
	// accounts are the App's installations GitHub has, by account.
	accounts map[string]uint64
	// tokenless are the recorded installations without a token.
	tokenless []string
	// reportedRepositories is whether each report listed repositories.
	reportedRepositories []bool
	log                  []string
}

func newGitHubServiceFake(interactive bool, app *AgentAuthApp, reports ...GitHubSyncOutcome) *githubServiceFake {
	return &githubServiceFake{
		isTerminal:     interactive,
		current:        app,
		reports:        reports,
		broughtAppID:   "42",
		revisionLive:   true,
		providerScopes: githubServiceTestChannel().permissionScopes(),
	}
}

func (f *githubServiceFake) record(format string, args ...any) {
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *githubServiceFake) called(prefix string) []string {
	calls := []string{}
	for _, entry := range f.log {
		if strings.HasPrefix(entry, prefix) {
			calls = append(calls, entry)
		}
	}
	return calls
}

func (f *githubServiceFake) existingFromEnv() {
	source := githubAppSourceExisting
	f.source = &source
}

func (f *githubServiceFake) interactive() bool { return f.isTerminal }

func (f *githubServiceFake) retryOrSkip(error) (bool, error) { return false, nil }

func (f *githubServiceFake) success(message string) error {
	f.record("success %s", message)
	return nil
}

func (f *githubServiceFake) info(message string) error {
	f.record("info %s", message)
	return nil
}

func (f *githubServiceFake) warning(message string) error {
	f.record("warning %s", message)
	return nil
}

func (f *githubServiceFake) app() (*AgentAuthApp, error) {
	if f.current == nil {
		return nil, nil
	}
	app := *f.current
	return &app, nil
}

func (f *githubServiceFake) appSourceFromEnv() (githubAppSource, bool) {
	if f.source == nil {
		return 0, false
	}
	return *f.source, true
}

func (f *githubServiceFake) chooseAppSource() (githubAppSource, error) {
	f.record("choose source")
	return githubAppSourceNew, nil
}

func (f *githubServiceFake) chooseOwner() (githubAppOwner, error) {
	f.record("owner")
	return githubAppOwnerOrganization("acme"), nil
}

func (f *githubServiceFake) createApp(channel *githubChannel, _ githubAppOwner) (AgentAuthApp, OAuthAuthorizationSession, error) {
	manifest := channel.appManifest("https://agent.example", "")
	f.record("create webhook=%q", manifest.WebhookURL)
	f.current = githubServiceTestAgentApp(githubServicePendingApp)
	return *f.current, githubServiceTestSession("pending"), nil
}

func (f *githubServiceFake) resumeCreation(AgentAuthApp, githubAppOwner) (OAuthAuthorizationSession, error) {
	f.record("resume creation")
	return githubServiceTestSession("pending"), nil
}

func (f *githubServiceFake) appInputs() (githubExistingAppEnv, error) {
	f.record("inputs")
	privateKey, err := parseGitHubPrivateKeyPem(testGitHubPrivateKey)
	if err != nil {
		return githubExistingAppEnv{}, err
	}
	return githubExistingAppEnv{appID: f.broughtAppID, privateKey: privateKey, webhookSecret: "s3cret"}, nil
}

func (f *githubServiceFake) storeApp(githubExistingAppEnv) (AgentAuthApp, error) {
	f.record("bring")
	f.current = githubServiceTestAgentApp()
	return *f.current, nil
}

func (f *githubServiceFake) deleteApp(appID string) error {
	f.record("delete %s", appID)
	f.current = nil
	return nil
}

func (f *githubServiceFake) ingressURL(string) (string, error) {
	return githubServiceTestIngress, nil
}

func (f *githubServiceFake) setWebhook(appID, url string) error {
	f.record("webhook %s %s", appID, url)
	return nil
}

func (f *githubServiceFake) openSetupPage(url string) error {
	f.record("open %s", url)
	return nil
}

func (f *githubServiceFake) nextSession(string) (OAuthAuthorizationSession, error) {
	f.record("session completed")
	// GitHub created the App.
	f.current = githubServiceTestAgentApp(func(app *AgentAuthApp) { app.Source = "manifest" })
	return githubServiceTestSession("completed"), nil
}

func (f *githubServiceFake) report(_ string, repositories bool) GitHubSyncOutcome {
	f.reportedRepositories = append(f.reportedRepositories, repositories)
	if len(f.reports) == 0 {
		panic("a report for each call the test expects")
	}
	next := f.reports[0]
	f.reports = f.reports[1:]
	return next
}

func (f *githubServiceFake) confirmWebhookReplace(current, _ string) (bool, error) {
	f.record("confirm %s", current)
	return f.replace, nil
}

// recordedInstallations names each row after its installation: row-9.
func (f *githubServiceFake) recordedInstallations(string) ([]AgentAuthAppInstallation, error) {
	rows := []AgentAuthAppInstallation{}
	for _, externalID := range f.recorded {
		rows = append(rows, AgentAuthAppInstallation{ID: "row-" + externalID, ExternalID: externalID})
	}
	return rows, nil
}

func (f *githubServiceFake) addInstallation(_, account string) (AgentAuthAppInstallation, GitHubInstallation, error) {
	f.record("add %s", account)
	id, ok := f.accounts[account]
	if !ok {
		return AgentAuthAppInstallation{}, GitHubInstallation{}, userInput("The GitHub App is not installed in %s.", account)
	}
	externalID := strconv.FormatUint(id, 10)
	if !slices.Contains(f.recorded, externalID) {
		f.recorded = append(f.recorded, externalID)
		f.tokenless = append(f.tokenless, externalID)
	}
	// The add route lists no repositories.
	return AgentAuthAppInstallation{ID: "row-" + externalID, ExternalID: externalID}, GitHubInstallation{
		ID:                  id,
		Account:             GitHubAccount{Login: account, Kind: "Organization"},
		RepositorySelection: "selected",
		Permissions:         map[string]string{"issues": "write", "metadata": "read"},
	}, nil
}

func (f *githubServiceFake) hasToken(_, installationID string) (bool, error) {
	externalID := strings.TrimPrefix(installationID, "row-")
	return slices.Contains(f.recorded, externalID) && !slices.Contains(f.tokenless, externalID), nil
}

func (f *githubServiceFake) deleteInstallation(_, installationID string) error {
	f.record("prune %s", installationID)
	f.recorded = slices.DeleteFunc(f.recorded, func(externalID string) bool { return "row-"+externalID == installationID })
	return nil
}

func (f *githubServiceFake) tokenScopes(string) ([]string, error) {
	return slices.Clone(f.providerScopes), nil
}

func (f *githubServiceFake) setTokenScopes(providerID string, scopes []string) error {
	f.record("scopes %s %s", providerID, strings.Join(scopes, ","))
	f.providerScopes = slices.Clone(scopes)
	return nil
}

func (f *githubServiceFake) recordInstallation(_ string, installationID uint64, scopes []string) (OAuthAuthorizationSession, error) {
	f.record("record %d", installationID)
	if slices.Contains(f.failing, installationID) {
		return OAuthAuthorizationSession{}, fmt.Errorf("GitHub refused installation %d", installationID)
	}
	id := strconv.FormatUint(installationID, 10)
	if !slices.Contains(f.recorded, id) {
		f.recorded = append(f.recorded, id)
	}
	f.tokenless = slices.DeleteFunc(f.tokenless, func(tokenless string) bool { return tokenless == id })
	f.tokenScoped = append(f.tokenScoped, githubServiceTestTokenScopes{installationID, slices.Clone(scopes)})
	return githubServiceTestSession("completed"), nil
}

func (f *githubServiceFake) subscribe(_, externalID string) error {
	f.record("subscribe %s", externalID)
	return nil
}

func (f *githubServiceFake) openInstallPage(url string) error {
	f.record("install page %s", url)
	return nil
}

func (f *githubServiceFake) wait(time.Duration) waitTick { return waitElapsed }

func (f *githubServiceFake) webhookURL() string { return githubServiceTestWebhook }

func (f *githubServiceFake) newRevisionLive() bool { return f.revisionLive }

// githubServiceRun runs setup, which the test expects to finish.
func githubServiceRun(t *testing.T, env *githubServiceFake, channel *githubChannel) {
	t.Helper()
	if err := runGitHubServiceSetup(env, channel); err != nil {
		t.Fatalf("setup failed: %v\n%s", err, strings.Join(env.log, "\n"))
	}
}

// githubServiceFail runs setup, which the test expects to fail.
func githubServiceFail(t *testing.T, env *githubServiceFake, channel *githubChannel) error {
	t.Helper()
	err := runGitHubServiceSetup(env, channel)
	if err == nil {
		t.Fatalf("setup finished:\n%s", strings.Join(env.log, "\n"))
	}
	return err
}

func githubServiceAssertCalls(t *testing.T, env *githubServiceFake, prefix string, want ...string) {
	t.Helper()
	if got := env.called(prefix); !slices.Equal(got, want) {
		t.Fatalf("%q calls = %q, want %q\nlog:\n%s", prefix, got, want, strings.Join(env.log, "\n"))
	}
}

func TestGitHubServiceANewAppPointsAtIngressBeforeGitHubCreatesIt(t *testing.T) {
	env := newGitHubServiceFake(true, nil, githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, githubServiceTestChannel())
	// The manifest GitHub creates the App from already points at ingress.
	want := []string{
		"choose source",
		"owner",
		`create webhook=""`,
		fmt.Sprintf("webhook %s %s", githubServiceTestApp, githubServiceTestEvents),
		"open https://ls.example/setup",
	}
	if len(env.log) < 5 || !slices.Equal(env.log[:5], want) {
		t.Fatalf("log = %q, want it to start with %q", env.log, want)
	}
	githubServiceAssertCalls(t, env, "record", "record 9")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
	// Already at ingress, so it is set once, before creation.
	if got := env.called("webhook"); len(got) != 1 {
		t.Fatalf("webhook calls = %q", got)
	}
}

func TestGitHubServiceAPendingAppResumesItsCreation(t *testing.T) {
	env := newGitHubServiceFake(true, githubServiceTestAgentApp(githubServicePendingApp),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "resume", "resume creation")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
}

func TestGitHubServiceABroughtAppMovesFromThisDeploymentWithoutAskingAndSaysSo(t *testing.T) {
	env := newGitHubServiceFake(false, nil, githubServiceTestReport(githubServiceTestWebhook, githubServiceTestInstallation{id: 9}))
	env.existingFromEnv()
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "bring", "bring")
	githubServiceAssertCalls(t, env, "confirm")
	githubServiceAssertCalls(t, env, "webhook", fmt.Sprintf("webhook %s %s", githubServiceTestApp, githubServiceTestEvents))
	githubServiceAssertCalls(t, env, "info Pointed", fmt.Sprintf(
		"info Pointed GitHub App acme-triage's webhook from %s to %s, and set its webhook secret on GitHub to the one Agent Auth holds.",
		githubServiceTestWebhook, githubServiceTestEvents))
}

func TestGitHubServiceAWebhookPointingElsewhereIsMovedOnlyWithConsent(t *testing.T) {
	const elsewhere = "https://forwarder.example/hook"
	report := func() GitHubSyncOutcome {
		return githubServiceTestReport(elsewhere, githubServiceTestInstallation{id: 9})
	}

	asked := newGitHubServiceFake(true, githubServiceTestAgentApp(), report())
	asked.replace = true
	githubServiceRun(t, asked, githubServiceTestChannel())
	githubServiceAssertCalls(t, asked, "confirm", "confirm "+elsewhere)
	githubServiceAssertCalls(t, asked, "webhook", fmt.Sprintf("webhook %s %s", githubServiceTestApp, githubServiceTestEvents))

	declined := newGitHubServiceFake(true, githubServiceTestAgentApp(), report())
	githubServiceRun(t, declined, githubServiceTestChannel())
	githubServiceAssertCalls(t, declined, "webhook")
	// The webhook moves last, so a declined move leaves only unused
	// subscriptions.
	githubServiceAssertCalls(t, declined, "subscribe", "subscribe 9")

	unattended := newGitHubServiceFake(false, githubServiceTestAgentApp(), report())
	err := githubServiceFail(t, unattended, githubServiceTestChannel())
	if !strings.Contains(err.Error(), elsewhere) {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, unattended, "webhook")
}

func TestGitHubServiceARedeployChangesNothingButKeepsTheSubscriptions(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.recorded = []string{"9"}
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "webhook")
	// Recorded again, so its token follows the channel's permissions.
	githubServiceAssertCalls(t, env, "record", "record 9")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
}

func TestGitHubServiceEveryActiveInstallationIsRecordedAndSubscribed(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), githubServiceTestReport(githubServiceTestEvents,
		githubServiceTestInstallation{id: 9}, githubServiceTestInstallation{id: 11}, githubServiceTestInstallation{id: 12, suspended: true}))
	env.recorded = []string{"9"}
	githubServiceRun(t, env, githubServiceTestChannel())
	// Suspended installations are skipped.
	githubServiceAssertCalls(t, env, "record", "record 9", "record 11")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9", "subscribe 11")
}

func TestGitHubServiceASuspendedInstallationKeepsItsRecord(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), githubServiceTestReport(githubServiceTestEvents,
		githubServiceTestInstallation{id: 9}, githubServiceTestInstallation{id: 12, suspended: true}))
	env.recorded = []string{"9", "12"}
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "prune")
	githubServiceAssertCalls(t, env, "record", "record 9")
}

func TestGitHubServiceAnInstallationGitHubNoLongerListsIsPruned(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.recorded = []string{"9", "11"}
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "prune", "prune row-11")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
}

func TestGitHubServiceACutShortReportPrunesOnlyATokenlessInstallationItDoesNotList(t *testing.T) {
	for _, tokenless := range []bool{true, false} {
		report := githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9})
		// 20 may be past the report.
		report.Status.InstallationsTruncated = true
		env := newGitHubServiceFake(false, githubServiceTestAgentApp(), report)
		env.recorded = []string{"9", "20"}
		if tokenless {
			// A failed accounts deploy left it.
			env.tokenless = []string{"20"}
		}
		githubServiceRun(t, env, githubServiceTestChannel())
		githubServiceAssertCalls(t, env, "record", "record 9")
		if tokenless {
			githubServiceAssertCalls(t, env, "prune", "prune row-20")
			githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
		} else {
			githubServiceAssertCalls(t, env, "prune")
			githubServiceAssertCalls(t, env, "subscribe", "subscribe 9", "subscribe 20")
		}
	}
}

func TestGitHubServiceAnAppUninstalledEverywhereLosesItsRecordsBeforeAskingForAnInstallation(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), githubServiceTestReport(githubServiceTestEvents))
	env.recorded = []string{"9"}
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if !strings.Contains(err.Error(), "not installed anywhere") {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, env, "prune", "prune row-9")
	githubServiceAssertCalls(t, env, "subscribe")
}

func TestGitHubServiceACutShortReportPrunesNothing(t *testing.T) {
	report := githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9})
	// The report lists only the newest installations; 11 may be older.
	report.Status.InstallationsTruncated = true
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), report)
	env.recorded = []string{"9", "11"}
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "prune")
	githubServiceAssertCalls(t, env, "record", "record 9")
	// Agent Auth's record of 11 still follows the channel's events path.
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9", "subscribe 11")
}

// githubServiceAccountsChannel names the accounts its App is recorded in.
func githubServiceAccountsChannel(accounts ...string) *githubChannel {
	channel := githubServiceTestChannel()
	channel.accounts = accounts
	return channel
}

func TestGitHubServiceOnlyTheNamedAccountsAreRecordedSubscribedAndKept(t *testing.T) {
	// The report lists other accounts' installations, which stay unrecorded.
	report := func() GitHubSyncOutcome {
		return githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}, githubServiceTestInstallation{id: 11})
	}
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), report(), report())
	env.accounts = map[string]uint64{"langchain-ai": 20, "acme": 9}
	// An earlier deploy recorded every installation.
	env.recorded = []string{"9", "11"}
	githubServiceRun(t, env, githubServiceAccountsChannel("langchain-ai"))
	githubServiceAssertCalls(t, env, "add", "add langchain-ai")
	githubServiceAssertCalls(t, env, "record", "record 20")
	githubServiceAssertCalls(t, env, "prune", "prune row-9", "prune row-11")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 20")
	if !slices.Equal(env.recorded, []string{"20"}) {
		t.Fatalf("recorded = %q", env.recorded)
	}

	// The next deploy records and subscribes it again, and prunes nothing.
	env.log = nil
	githubServiceRun(t, env, githubServiceAccountsChannel("langchain-ai"))
	githubServiceAssertCalls(t, env, "record", "record 20")
	githubServiceAssertCalls(t, env, "prune")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 20")
}

func TestGitHubServiceAnAccountTheAppIsNotInstalledInFailsBeforeAnythingChanges(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestWebhook, githubServiceTestInstallation{id: 9}))
	env.accounts = map[string]uint64{"acme": 9, "langsmith": 21}
	env.recorded = []string{"9", "11"}
	err := githubServiceFail(t, env, githubServiceAccountsChannel("acme", "langsmith", "langchain-ai"))
	if !strings.Contains(err.Error(), "not installed in langchain-ai") {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, env, "record")
	githubServiceAssertCalls(t, env, "prune")
	githubServiceAssertCalls(t, env, "subscribe")
	githubServiceAssertCalls(t, env, "webhook")
}

func TestGitHubServiceATokenlessAccountFromAnEarlierRunFailsTheNextDeploy(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.accounts = map[string]uint64{"langchain-ai": 20}
	// An earlier run recorded it and stopped before its token.
	env.recorded, env.tokenless = []string{"20"}, []string{"20"}
	env.failing = []uint64{20}
	err := githubServiceFail(t, env, githubServiceAccountsChannel("langchain-ai"))
	if !strings.Contains(err.Error(), "failed to record GitHub App installation 20") {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, env, "warning Could not renew")
	githubServiceAssertCalls(t, env, "subscribe")
}

func TestGitHubServiceAnAccountWithATokenOnlyWarnsWhenItFailsToRenew(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.accounts = map[string]uint64{"langchain-ai": 20}
	env.recorded = []string{"20"}
	env.failing = []uint64{20}
	githubServiceRun(t, env, githubServiceAccountsChannel("langchain-ai"))
	if got := env.called("warning Could not renew the token of GitHub App installation 20"); len(got) != 1 {
		t.Fatalf("log = %q", env.log)
	}
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 20")
}

func TestGitHubServiceAccountsWithRepositoriesSkipTheReportsRepositories(t *testing.T) {
	channel := githubServiceAccountsChannel("langchain-ai")
	channel.repositories = []string{"langchain-ai/api"}
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.accounts = map[string]uint64{"langchain-ai": 20}
	githubServiceRun(t, env, channel)
	if !slices.Equal(env.reportedRepositories, []bool{false}) {
		t.Fatalf("reported repositories = %v", env.reportedRepositories)
	}
	// The add route lists no repositories, so none is called missing.
	githubServiceAssertCalls(t, env, "warning")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 20")

	// Without accounts, the report lists them.
	channel.accounts = nil
	env = newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, channel)
	if !slices.Equal(env.reportedRepositories, []bool{true}) {
		t.Fatalf("reported repositories = %v", env.reportedRepositories)
	}
}

func TestGitHubServiceMovingOffAConnectionChecksTheAccountsBeforeDeletingTheOldApp(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(githubServiceOnConnection))
	env.existingFromEnv()
	env.accounts = map[string]uint64{"acme": 9}
	err := githubServiceFail(t, env, githubServiceAccountsChannel("acme", "langchain-ai"))
	if !strings.Contains(err.Error(), "not installed in langchain-ai") {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, env, "add", "add acme", "add langchain-ai")
	githubServiceAssertCalls(t, env, "delete")
	githubServiceAssertCalls(t, env, "bring")
}

func TestGitHubServiceStatusWithAccountsOnlyReadsAgentAuth(t *testing.T) {
	app := cannedResponse{http.StatusOK, `[{"id":"app-1","provider":"github","source":"existing","slug":"mda/github-app/dep-1","status":"active","app_id":"42"}]`}
	recorded := cannedResponse{http.StatusOK, `{"items":[{"id":"row-20","app_id":"app-1","external_id":"20"}],"next_cursor":null}`}
	subscriptions := func(items string) cannedResponse {
		return cannedResponse{http.StatusOK, `{"items":` + items + `}`}
	}
	channel := githubServiceAccountsChannel("langchain-ai")
	status := func(responses ...cannedResponse) (channelStatus, []recordedRequest) {
		t.Helper()
		stub := sequenceStub(t, responses...)
		status, err := newGitHubServiceChannel(channel).status(context.Background(), stubClient(t, stub), "dep-1", fileEnv())
		if err != nil {
			t.Fatal(err)
		}
		return status, stub.recorded()
	}

	ready, requests := status(app, recorded, subscriptions(`[{"id":"sub-1","destination":{"url":"`+githubServiceTestWebhook+`"}}]`))
	if ready != channelReady {
		t.Fatalf("status = %+v", ready)
	}
	for _, request := range requests {
		if request.Method != http.MethodGet {
			t.Fatalf("status sent %s %s", request.Method, request.Path)
		}
	}

	if unsubscribed, _ := status(app, recorded, subscriptions(`[]`)); unsubscribed.state != channelStateNeedsSetup {
		t.Fatalf("status = %+v", unsubscribed)
	}
}

func TestGitHubServiceAnUninstalledAppIsInstalledFirstInATerminal(t *testing.T) {
	env := newGitHubServiceFake(true, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "install page", "install page https://github.com/apps/acme-triage/installations/new")
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")

	unattended := newGitHubServiceFake(false, githubServiceTestAgentApp(), githubServiceTestReport(githubServiceTestEvents))
	err := githubServiceFail(t, unattended, githubServiceTestChannel())
	if !strings.Contains(err.Error(), "not installed anywhere") {
		t.Fatal(err)
	}
}

func TestGitHubServiceAnAppOnAConnectionIsStoredAgainWithItsInstallations(t *testing.T) {
	// Set up for the webhook transport: its webhook points at this deployment.
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(githubServiceOnConnection),
		githubServiceTestReport(githubServiceTestWebhook, githubServiceTestInstallation{id: 9}))
	env.existingFromEnv()
	githubServiceRun(t, env, githubServiceTestChannel())
	var steps []string
	for _, entry := range env.log {
		if !strings.HasPrefix(entry, "info") && !strings.HasPrefix(entry, "success") {
			steps = append(steps, entry)
		}
	}
	want := []string{
		"inputs",
		"delete " + githubServiceTestApp,
		"bring",
		"record 9",
		"subscribe 9",
		fmt.Sprintf("webhook %s %s", githubServiceTestApp, githubServiceTestEvents),
	}
	if !slices.Equal(steps, want) {
		t.Fatalf("steps = %q, want %q", steps, want)
	}
	if got := env.called("info Moving"); len(got) != 1 {
		t.Fatalf("info Moving = %q", got)
	}
}

func TestGitHubServiceAnAppOnAConnectionNeedsItsKeyWithoutATerminal(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(githubServiceOnConnection))
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if err.Error() != githubServiceMoveNeedsApp {
		t.Fatal(err)
	}
	// Nothing is removed.
	githubServiceAssertCalls(t, env, "delete")
}

func TestGitHubServiceWithoutATerminalOrTheEnvVarsNoAppIsCreated(t *testing.T) {
	env := newGitHubServiceFake(false, nil)
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if err.Error() != githubServiceOwnerRequired {
		t.Fatal(err)
	}
	if len(env.log) != 0 {
		t.Fatalf("nothing created: %q", env.log)
	}
}

func TestGitHubServiceAChannelWithoutHandlersSetsUpNoApp(t *testing.T) {
	env := newGitHubServiceFake(true, nil)
	receiptOnly := githubServiceTestChannel()
	receiptOnly.handled = nil
	githubServiceRun(t, env, receiptOnly)
	if want := []string{"info " + githubServiceNoHandlers}; !slices.Equal(env.log, want) {
		t.Fatalf("log = %q, want %q", env.log, want)
	}
}

func TestGitHubServiceMovingAConnectionAppRefusesAnotherAppBeforeDeletingAnything(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(githubServiceOnConnection))
	env.existingFromEnv()
	env.broughtAppID = "7"
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if !strings.Contains(err.Error(), "is 42, not 7") {
		t.Fatal(err)
	}
	// The old app is kept.
	githubServiceAssertCalls(t, env, "delete")
}

func TestGitHubServiceAnAppOnAConnectionMovesOnlyOnceTheNewRevisionIsLive(t *testing.T) {
	env := newGitHubServiceFake(true, githubServiceTestAgentApp(githubServiceOnConnection))
	env.revisionLive = false
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if err.Error() != githubServiceMoveNeedsDeploy {
		t.Fatal(err)
	}
	if len(env.log) != 0 {
		t.Fatalf("nothing asked or removed: %q", env.log)
	}
}

func TestGitHubServiceEachInstallationTokenIsLimitedToWhatTheChannelNeedsAndItGrants(t *testing.T) {
	channel := githubServiceTestChannel()
	channel.permissions["contents"] = githubPermissionRead
	// Installation 9 grants contents; 11 has not accepted it yet.
	report := githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}, githubServiceTestInstallation{id: 11})
	report.Status.App.Permissions["contents"] = "read"
	report.Status.Installations[0].Permissions["contents"] = "read"
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), report)
	githubServiceRun(t, env, channel)
	// The provider allows the channel's permissions.
	githubServiceAssertCalls(t, env, "scopes", "scopes provider-1 contents:read,issues:write,metadata:read")
	want := []githubServiceTestTokenScopes{
		{9, []string{"contents:read", "issues:write", "metadata:read"}},
		{11, []string{"issues:write", "metadata:read"}},
	}
	if !reflect.DeepEqual(env.tokenScoped, want) {
		t.Fatalf("token scopes = %v, want %v", env.tokenScoped, want)
	}
}

func TestGitHubServiceWhatTheAppLacksOnGitHubIsSaid(t *testing.T) {
	channel := githubServiceTestChannel()
	channel.handled = append(channel.handled, "pull_request.opened")
	channel.events = append(channel.events, "pull_request")
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, channel)
	warnings := env.called("warning")
	if !slices.ContainsFunc(warnings, func(warning string) bool { return strings.Contains(warning, "pull_request") }) {
		t.Fatalf("warnings = %q", warnings)
	}
	// A warning, not a failure: the installation is still set up.
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
}

func TestGitHubServiceUnchangedScopesLeaveTheProviderAlone(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.recorded = []string{"9"}
	githubServiceRun(t, env, githubServiceTestChannel())
	githubServiceAssertCalls(t, env, "scopes")
	githubServiceAssertCalls(t, env, "record", "record 9")
}

func TestGitHubServiceAPermissionGitHubDoesNotListStaysOutOfTheTokens(t *testing.T) {
	channel := githubServiceTestChannel()
	channel.permissions["content"] = githubPermissionRead
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	githubServiceRun(t, env, channel)
	githubServiceAssertCalls(t, env, "scopes")
	if !slices.ContainsFunc(env.called("warning"), func(warning string) bool {
		return strings.Contains(warning, "app.permissions names content")
	}) {
		t.Fatalf("log = %q", env.log)
	}
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9")
}

func TestGitHubServiceARecordedInstallationWhoseTokenFailsToRenewOnlyWarns(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), githubServiceTestReport(githubServiceTestEvents,
		githubServiceTestInstallation{id: 9}, githubServiceTestInstallation{id: 11}))
	env.recorded = []string{"9", "11"}
	env.failing = []uint64{9}
	githubServiceRun(t, env, githubServiceTestChannel())
	if got := env.called("warning Could not renew the token of GitHub App installation 9"); len(got) != 1 {
		t.Fatalf("log = %q", env.log)
	}
	githubServiceAssertCalls(t, env, "subscribe", "subscribe 9", "subscribe 11")
}

func TestGitHubServiceANewInstallationThatCannotBeRecordedFailsSetup(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.failing = []uint64{9}
	err := githubServiceFail(t, env, githubServiceTestChannel())
	if !strings.Contains(err.Error(), "failed to record GitHub App installation 9") {
		t.Fatal(err)
	}
	githubServiceAssertCalls(t, env, "subscribe")
}

func TestGitHubServiceATokenAsksOnlyForScopesTheProviderAllows(t *testing.T) {
	channel := githubServiceTestChannel()
	channel.permissions["discussions"] = githubPermissionRead
	channel.permissions["content"] = githubPermissionRead
	report := githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9})
	report.Status.App.Permissions["discussions"] = "read"
	// The installation grants a name GitHub doesn't list too, which stays out.
	for _, name := range []string{"discussions", "content"} {
		report.Status.Installations[0].Permissions[name] = "read"
	}
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(), report)
	githubServiceRun(t, env, channel)
	githubServiceAssertCalls(t, env, "scopes", "scopes provider-1 discussions:read,issues:write,metadata:read")
	want := []githubServiceTestTokenScopes{{9, []string{"discussions:read", "issues:write", "metadata:read"}}}
	if !reflect.DeepEqual(env.tokenScoped, want) {
		t.Fatalf("token scopes = %v, want %v", env.tokenScoped, want)
	}
}

func TestGitHubServiceAFailedRenewalAfterNarrowingSaysTheInstallationHasNoToken(t *testing.T) {
	env := newGitHubServiceFake(false, githubServiceTestAgentApp(),
		githubServiceTestReport(githubServiceTestEvents, githubServiceTestInstallation{id: 9}))
	env.recorded = []string{"9"}
	env.failing = []uint64{9}
	// The channel dropped contents, so the provider narrows.
	env.providerScopes = []string{"contents:read", "issues:write", "metadata:read"}
	githubServiceRun(t, env, githubServiceTestChannel())
	count := 0
	for _, warning := range env.called("warning Could not renew") {
		if strings.Contains(warning, "has no working token") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("log = %q", env.log)
	}
}
