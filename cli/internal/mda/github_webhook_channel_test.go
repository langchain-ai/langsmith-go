package mda

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	githubWebhookTestDeployment   = "0f7d5c42-f907-4b4f-b8ae-ff8801592265"
	githubWebhookTestSession      = "99999999-8888-7777-6666-555555555555"
	githubWebhookTestApp          = "33333333-4444-5555-6666-777777777777"
	githubWebhookTestConnection   = "11111111-2222-3333-4444-555555555555"
	githubWebhookTestURL          = "https://agent.example/channels/github/events"
	githubWebhookTestOtherURL     = "https://ci.example/hooks/github"
	githubWebhookTestProvider     = "22222222-3333-4444-5555-666666666666"
	githubWebhookTestSetupPage    = "https://aa.example/v1/agent-auth/github-app/start?state=s"
	githubWebhookTestReady        = "success: GitHub channel ready · App acme-triage (acme) · installed on acme/api"
	githubWebhookTestSetUp        = "success: The GitHub App is set up for this agent."
	githubWebhookTestScopesLine   = "scopes " + githubWebhookTestProvider + " issues:write,metadata:read"
	githubWebhookTestStartInstall = "start " + githubWebhookTestApp + " Install"
	// githubWebhookTestToken is the token summary once the agent's token has
	// what the channel needs.
	githubWebhookTestToken = "info: The agent's GitHub token has:\n  issues  write  from app.permissions"
)

func githubWebhookTestStartOn(installation string) string {
	return fmt.Sprintf("start %s Installation(%q)", githubWebhookTestApp, installation)
}

func githubWebhookTestChannel() *githubChannel {
	return &githubChannel{
		name:       "github",
		eventsPath: "/channels/github/events",
		handled:    []string{"issues.opened"},
		events:     []string{"issues"},
		permissions: map[string]githubPermissionLevel{
			"issues":   githubPermissionWrite,
			"metadata": githubPermissionRead,
		},
		appName:   "acme-triage",
		transport: githubTransportWebhook,
	}
}

func githubWebhookTestStatus(installed bool) *GitHubChannelStatus {
	webhook := githubWebhookTestURL
	status := &GitHubChannelStatus{
		App: GitHubApp{
			ID:          42,
			Slug:        "acme-triage",
			Owner:       GitHubAccount{Login: "acme", Kind: "Organization"},
			Permissions: map[string]string{"issues": "write", "metadata": "read"},
			Events:      []string{"issues"},
			WebhookURL:  &webhook,
		},
	}
	if installed {
		status.Installations = []GitHubInstallation{{
			ID:                  9,
			Account:             GitHubAccount{Login: "acme", Kind: "Organization"},
			RepositorySelection: "selected",
			Repositories:        []string{"acme/api"},
			Permissions:         map[string]string{"issues": "write", "metadata": "read"},
		}}
	}
	return status
}

func githubWebhookTestSynced(status *GitHubChannelStatus) GitHubSyncOutcome {
	return GitHubSyncOutcome{Kind: GitHubSynced, Status: status}
}

// githubWebhookTestCopy is installation with its own permissions map.
func githubWebhookTestCopy(installation GitHubInstallation) GitHubInstallation {
	permissions := map[string]string{}
	for name, level := range installation.Permissions {
		permissions[name] = level
	}
	installation.Permissions = permissions
	return installation
}

func githubWebhookTestInstalledTwice() *GitHubChannelStatus {
	twice := githubWebhookTestStatus(true)
	other := githubWebhookTestCopy(twice.Installations[0])
	other.ID = 10
	twice.Installations = append(twice.Installations, other)
	return twice
}

// githubWebhookTestPastTheReport: Agent Auth lists only the first 100
// installations.
func githubWebhookTestPastTheReport() *GitHubChannelStatus {
	many := githubWebhookTestInstalledTwice()
	many.InstallationsTruncated = true
	return many
}

// githubWebhookTestInstalledOnMany is the App installed on acme (9) and on
// others user accounts after it.
func githubWebhookTestInstalledOnMany(others int) *GitHubChannelStatus {
	many := githubWebhookTestStatus(true)
	for index := range others {
		other := githubWebhookTestCopy(many.Installations[len(many.Installations)-1])
		other.ID = 100 + uint64(index)
		other.Account = GitHubAccount{Login: fmt.Sprintf("user%d", index), Kind: "User"}
		// GitHub reports the agent's installation last.
		many.Installations = append([]GitHubInstallation{other}, many.Installations...)
	}
	return many
}

func githubWebhookTestSessionIn(status string) OAuthAuthorizationSession {
	return OAuthAuthorizationSession{ID: githubWebhookTestSession, Status: status, VerificationURL: githubWebhookTestSetupPage}
}

func githubWebhookTestFailed(code string) OAuthAuthorizationSession {
	session := githubWebhookTestSessionIn("failed")
	session.ErrorCode = &code
	return session
}

// githubWebhookTestAppIn is the agent's App in Agent Auth. A brought App's
// webhook starts out at whatever served it before; Agent Auth points an App it
// creates here.
func githubWebhookTestAppIn(state GitHubAppState) AgentAuthApp {
	app := AgentAuthApp{
		ID:       githubWebhookTestApp,
		Provider: "github",
		Source:   "manifest",
		Slug:     githubAppSlugs.connection(githubWebhookTestDeployment),
		Manifest: storedManifest{WebhookURL: githubWebhookTestURL},
	}
	if state == GitHubAppExternal {
		app.Source = "existing"
		app.Manifest.WebhookURL = githubWebhookTestOtherURL
	}
	if state != GitHubAppPending {
		app.AppID = "42"
		app.ConnectionID = githubWebhookTestConnection
		app.AppMetadata = &appMetadata{Slug: "acme-triage", HTMLURL: "https://github.com/apps/acme-triage"}
	}
	return app
}

func githubWebhookTestConn(state GitHubAppState, installed bool) *githubWebhookAppConnection {
	return &githubWebhookAppConnection{
		app:                 githubWebhookTestAppIn(state),
		providerID:          githubWebhookTestProvider,
		state:               state,
		scopes:              []string{"issues:write", "metadata:read"},
		installed:           installed,
		webhookSecretStored: true,
		botIDStored:         true,
		keptWebhooks:        map[string]bool{},
	}
}

// githubWebhookTestBrought is an App the user brought, before deploy stored
// its webhook secret and bot ID.
func githubWebhookTestBrought(installed bool) *githubWebhookAppConnection {
	connection := githubWebhookTestConn(GitHubAppExternal, installed)
	connection.webhookSecretStored = false
	connection.botIDStored = false
	return connection
}

func githubWebhookTestStartDebug(start GitHubAppSessionStart) string {
	switch start.kind {
	case githubAppSessionCreate:
		if start.organization == "" {
			return "Create { organization: None }"
		}
		return fmt.Sprintf("Create { organization: Some(%q) }", start.organization)
	case githubAppSessionInstall:
		return "Install"
	}
	return fmt.Sprintf("Installation(%q)", start.installationID)
}

func githubWebhookTestOwnerDebug(owner githubAppOwner) string {
	if owner.isPersonal() {
		return "Personal"
	}
	return fmt.Sprintf("Organization(%q)", owner.organization)
}

type githubWebhookTestIssued struct {
	session OAuthAuthorizationSession
	err     error
}

// githubWebhookFake records what setup did; answers come from the queues.
type githubWebhookFake struct {
	t          *testing.T
	isTerminal bool
	connection *githubWebhookAppConnection
	// afterFailure is what appConnection reports once a setup step has failed.
	afterFailure *githubWebhookAppConnection
	source       *githubAppSource
	// envSource is what the CLI-only env vars choose, so nobody is asked.
	envSource   *githubAppSource
	startErrors []error
	started     *OAuthAuthorizationSession
	polls       []OAuthAuthorizationSession
	// interruptPolls is Ctrl-C while waiting for the session.
	interruptPolls bool
	syncs          []GitHubSyncOutcome
	ticks          []waitTick
	retries        []bool
	scopeErrors    []error
	// issued is what the token check gets when it issues the agent's token,
	// in order; once empty, issuing succeeds without a log line.
	issued []githubWebhookTestIssued
	// secret is what webhookSecret returns; the fake never logs the value.
	secret     string
	ownerError error
	// replaceWebhook is the answer to replacing a webhook that points
	// elsewhere.
	replaceWebhook bool
	// cancelWebhookReplace is Escape or Ctrl-C at the webhook prompt.
	cancelWebhookReplace bool
	// webhookElsewhere is MDA_GITHUB_WEBHOOK_ELSEWHERE.
	webhookElsewhere *string
	// installationEnv is MDA_GITHUB_APP_INSTALLATION_ID.
	installationEnv string
	// recorded is the installation Agent Auth recorded for the agent's token.
	recorded *uint64
	log      []string
}

func githubWebhookInteractiveFake(t *testing.T) *githubWebhookFake {
	return &githubWebhookFake{t: t, isTerminal: true, secret: "whsec"}
}

func githubWebhookUnattendedFake(t *testing.T) *githubWebhookFake {
	return &githubWebhookFake{t: t}
}

func (f *githubWebhookFake) record(format string, args ...any) {
	f.log = append(f.log, fmt.Sprintf(format, args...))
}

func (f *githubWebhookFake) run(channel *githubChannel) {
	f.t.Helper()
	if err := runGitHubWebhookSetup(f, channel); err != nil {
		f.t.Fatalf("setup failed: %v\n%q", err, f.log)
	}
}

func (f *githubWebhookFake) logged(line string) bool { return slices.Contains(f.log, line) }

func (f *githubWebhookFake) anyLine(match func(string) bool) bool {
	return slices.ContainsFunc(f.log, match)
}

func (f *githubWebhookFake) anyPrefix(prefixes ...string) bool {
	return f.anyLine(func(line string) bool {
		return slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(line, prefix) })
	})
}

func (f *githubWebhookFake) last() string {
	f.t.Helper()
	if len(f.log) == 0 {
		f.t.Fatal("nothing was logged")
	}
	return f.log[len(f.log)-1]
}

func (f *githubWebhookFake) expectLog(want ...string) {
	f.t.Helper()
	githubWebhookExpectLines(f.t, f.log, want)
}

func githubWebhookExpectLines(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Fatalf("got\n%q\nwant\n%q", got, want)
	}
}

func githubWebhookPop[T any](t *testing.T, queue *[]T, what string) T {
	t.Helper()
	if len(*queue) == 0 {
		t.Fatalf("unexpected %s", what)
	}
	next := (*queue)[0]
	*queue = (*queue)[1:]
	return next
}

func (f *githubWebhookFake) interactive() bool { return f.isTerminal }

func (f *githubWebhookFake) retryOrSkip(err error) (bool, error) {
	f.record("retry? %v", err)
	if f.afterFailure != nil {
		f.connection, f.afterFailure = f.afterFailure, nil
	}
	return githubWebhookPop(f.t, &f.retries, "retry prompt"), nil
}

func (f *githubWebhookFake) success(message string) error {
	f.record("success: %s", message)
	return nil
}

func (f *githubWebhookFake) info(message string) error {
	f.record("info: %s", message)
	return nil
}

func (f *githubWebhookFake) warning(message string) error {
	f.record("warning: %s", message)
	return nil
}

func (f *githubWebhookFake) appConnection() (*githubWebhookAppConnection, error) {
	if f.connection == nil {
		return nil, nil
	}
	connection := *f.connection
	return &connection, nil
}

func (f *githubWebhookFake) chooseAppSource() (githubAppSource, error) {
	f.record("choose")
	if f.source == nil {
		f.t.Fatal("app source")
	}
	return *f.source, nil
}

func (f *githubWebhookFake) appSourceFromEnv() (githubAppSource, bool) {
	if f.envSource == nil {
		return 0, false
	}
	return *f.envSource, true
}

func (f *githubWebhookFake) createApp(channel *githubChannel, owner githubAppOwner) (githubWebhookAppConnection, OAuthAuthorizationSession, error) {
	f.record("create %s for %s", channel.appName, githubWebhookTestOwnerDebug(owner))
	f.connection = githubWebhookTestConn(GitHubAppPending, false)
	session := githubWebhookTestSessionIn("pending")
	if f.started != nil {
		session = *f.started
	}
	return *githubWebhookTestConn(GitHubAppPending, false), session, nil
}

func (f *githubWebhookFake) storeExistingApp() (githubWebhookAppConnection, error) {
	f.record("existing")
	return *githubWebhookTestBrought(false), nil
}

func (f *githubWebhookFake) chooseOwner() (githubAppOwner, error) {
	f.record("owner")
	if err := f.ownerError; err != nil {
		f.ownerError = nil
		return githubAppOwner{}, err
	}
	return githubAppOwnerOrganization("acme"), nil
}

func (f *githubWebhookFake) askInstallationID() (string, error) {
	f.record("installation")
	return "777", nil
}

func (f *githubWebhookFake) installationFromEnv() (string, bool) {
	return f.installationEnv, f.installationEnv != ""
}

func (f *githubWebhookFake) recordedInstallation(*githubWebhookAppConnection) *uint64 {
	return f.recorded
}

func (f *githubWebhookFake) chooseInstallation(installations []GitHubInstallation) (string, error) {
	ids := make([]string, 0, len(installations))
	for _, installation := range installations {
		ids = append(ids, fmt.Sprint(installation.ID))
	}
	f.record("choose installation %s", strings.Join(ids, ","))
	return ids[len(ids)-1], nil
}

func (f *githubWebhookFake) webhookSecret() (string, bool, error) {
	f.record("webhook secret")
	return f.secret, f.secret != "", nil
}

func (f *githubWebhookFake) storeAppValue(suffix, value string) error {
	if value == "" {
		f.t.Fatalf("stored an empty value at %s", suffix)
	}
	f.record("store %s", suffix)
	return nil
}

func (f *githubWebhookFake) startSession(connection *githubWebhookAppConnection, start GitHubAppSessionStart) (OAuthAuthorizationSession, error) {
	f.record("start %s %s", connection.app.ID, githubWebhookTestStartDebug(start))
	if len(f.startErrors) > 0 {
		return OAuthAuthorizationSession{}, githubWebhookPop(f.t, &f.startErrors, "start error")
	}
	if f.started != nil {
		return *f.started, nil
	}
	// Recording an installation completes at once, like Agent Auth's.
	if start.kind == githubAppSessionInstallation {
		return githubWebhookTestSessionIn("completed"), nil
	}
	return githubWebhookTestSessionIn("pending"), nil
}

func (f *githubWebhookFake) openSetupPage(url string, creating bool) error {
	f.record("open %s creating=%t", url, creating)
	return nil
}

func (f *githubWebhookFake) nextSession(sessionID string) (OAuthAuthorizationSession, error) {
	f.record("poll %s", sessionID)
	if f.interruptPolls {
		return OAuthAuthorizationSession{}, errCancelled
	}
	return githubWebhookPop(f.t, &f.polls, "poll"), nil
}

func (f *githubWebhookFake) sessionStatus(sessionID string) (string, error) {
	f.record("status %s", sessionID)
	return githubWebhookPop(f.t, &f.polls, "status").Status, nil
}

func (f *githubWebhookFake) updateTokenScopes(providerID string, scopes []string) error {
	f.record("scopes %s %s", providerID, strings.Join(scopes, ","))
	if len(f.scopeErrors) > 0 {
		return githubWebhookPop(f.t, &f.scopeErrors, "scope error")
	}
	return nil
}

func (f *githubWebhookFake) issueToken(_ *githubWebhookAppConnection, installationID uint64) (OAuthAuthorizationSession, error) {
	if len(f.issued) == 0 {
		return githubWebhookTestSessionIn("completed"), nil
	}
	f.record("issue %d", installationID)
	outcome := githubWebhookPop(f.t, &f.issued, "issue")
	return outcome.session, outcome.err
}

func (f *githubWebhookFake) sync() GitHubSyncOutcome {
	f.record("sync")
	return githubWebhookPop(f.t, &f.syncs, "sync")
}

func (f *githubWebhookFake) webhookURL() string { return githubWebhookTestURL }

func (f *githubWebhookFake) confirmWebhookReplace(current string) (bool, error) {
	f.record("replace webhook %s?", current)
	if f.cancelWebhookReplace {
		return false, fmt.Errorf("failed to confirm the GitHub App webhook: %w", errCancelled)
	}
	return f.replaceWebhook, nil
}

func (f *githubWebhookFake) pointWebhook() error {
	f.record("point webhook")
	return nil
}

func (f *githubWebhookFake) webhookElsewhereOverride() (string, bool) {
	if f.webhookElsewhere == nil {
		return "", false
	}
	return *f.webhookElsewhere, true
}

func (f *githubWebhookFake) forgetKeptWebhooks() error {
	f.record("forget kept webhooks")
	return nil
}

func (f *githubWebhookFake) openInstallPage(url string) error {
	f.record("open install %s", url)
	return nil
}

func (f *githubWebhookFake) wait(time.Duration) waitTick {
	if len(f.ticks) == 0 {
		return waitElapsed
	}
	return githubWebhookPop(f.t, &f.ticks, "tick")
}

func githubWebhookSourcePtr(source githubAppSource) *githubAppSource { return &source }

func githubWebhookSessionPtr(status string) *OAuthAuthorizationSession {
	session := githubWebhookTestSessionIn(status)
	return &session
}

func githubWebhookInstalledAndSetUp(t *testing.T) *githubWebhookFake {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	return env
}

func githubWebhookAgentAuthError(detail string) error {
	return &APIError{Status: http.StatusBadGateway, Detail: detail}
}

func TestGitHubWebhookAnInstalledAppSyncsAndReportsWithoutPrompting(t *testing.T) {
	env := githubWebhookInstalledAndSetUp(t)
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", githubWebhookTestReady, githubWebhookTestToken)
}

func TestGitHubWebhookATokenAgentAuthCanIssueIsOnlyChecked(t *testing.T) {
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{{session: githubWebhookTestSessionIn("completed")}}
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", githubWebhookTestReady, githubWebhookTestToken, "issue 9")
}

func TestGitHubWebhookATokenAgentAuthCannotIssueIsResetOnItsInstallation(t *testing.T) {
	// Agent Auth's refresh failed the same way: deploy resets the provider's
	// scopes and issues the token again, as a person would by hand.
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{{session: githubWebhookTestFailed("oauth-provider-request-failed")}}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[3:6], []string{"issue 9", githubWebhookTestScopesLine, githubWebhookTestStartOn("9")})
	last := env.last()
	if !strings.HasPrefix(last, "warning: Agent Auth could not issue the agent's GitHub token (oauth-provider-request-failed), so deploy reset it on installation 9.") {
		t.Fatal(last)
	}
	if !strings.Contains(last, "now has") {
		t.Fatal(last)
	}
}

func TestGitHubWebhookATokenCheckWithoutAnAnswerLeavesTheTokenAlone(t *testing.T) {
	// A network error, timeout, rate limit or other server error says nothing
	// about the token: resetting it during an outage could drop one that
	// works.
	for _, outcome := range []error{
		errors.New("connection reset by peer"),
		&APIError{Status: http.StatusTooManyRequests, Detail: "GitHub rate limit reached"},
		githubWebhookAgentAuthError("GitHub rejected the GitHub App credentials"),
	} {
		env := githubWebhookInstalledAndSetUp(t)
		env.issued = []githubWebhookTestIssued{{err: outcome}}
		env.run(githubWebhookTestChannel())

		if env.anyPrefix("scopes", "start ") {
			t.Fatalf("%q", env.log)
		}
		last := env.last()
		if !strings.HasPrefix(last, "warning: Could not check the agent's GitHub token (") ||
			!strings.HasSuffix(last, "so deploy leaves it as it is. Run `mda deploy` again to check it.") {
			t.Fatal(last)
		}
	}
}

func TestGitHubWebhookAProviderRequestThatFailsTwiceResetsTheToken(t *testing.T) {
	// Agent Auth answers a GitHub hiccup the same way, so it asks twice.
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{
		{err: githubWebhookAgentAuthError("OAuth provider request failed")},
		{err: githubWebhookAgentAuthError("OAuth provider request failed")},
	}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[3:7], []string{"issue 9", "issue 9", githubWebhookTestScopesLine, githubWebhookTestStartOn("9")})
	if !strings.Contains(env.last(), "now has") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAProviderRequestThatFailsOnceLeavesTheTokenAlone(t *testing.T) {
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{
		{err: githubWebhookAgentAuthError("OAuth provider request failed")},
		{session: githubWebhookTestSessionIn("completed")},
	}
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[3:], []string{"issue 9", "issue 9"})
}

func TestGitHubWebhookRefusedPermissionsResetTheTokenAtOnce(t *testing.T) {
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{{err: githubWebhookAgentAuthError("GitHub rejected the requested permissions")}}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[3:6], []string{"issue 9", githubWebhookTestScopesLine, githubWebhookTestStartOn("9")})
}

func TestGitHubWebhookATokenThatCannotBeResetSaysSo(t *testing.T) {
	env := githubWebhookInstalledAndSetUp(t)
	env.issued = []githubWebhookTestIssued{{session: githubWebhookTestFailed("oauth-provider-request-failed")}}
	env.scopeErrors = []error{errors.New("the LangSmith API key deploy runs with needs the workspace permission workspaces:integrations:manage (Integrations: manage) to change the agent's GitHub token")}
	env.run(githubWebhookTestChannel())

	if env.anyPrefix("start ") {
		t.Fatalf("%q", env.log)
	}
	last := env.last()
	if !strings.HasPrefix(last, "warning: Agent Auth cannot issue the agent's GitHub token (oauth-provider-request-failed), so the agent has no working GitHub token, and resetting it failed (") {
		t.Fatal(last)
	}
	if !strings.Contains(last, "workspaces:integrations:manage") {
		t.Fatal(last)
	}
}

func TestGitHubWebhookARefusedScopeChangeNamesTheMissingPermission(t *testing.T) {
	refused := &APIError{Status: http.StatusForbidden, Detail: "This request is not authorized to access OAuth provider configuration."}
	explained := explainForbiddenGitHubScopes(refused).Error()
	if !strings.HasPrefix(explained, "the LangSmith API key deploy runs with needs the workspace permission workspaces:integrations:manage (Integrations: manage)") {
		t.Fatal(explained)
	}
	if !strings.Contains(explained, "(HTTP 403)") {
		t.Fatal(explained)
	}
	// Anything else passes through unchanged.
	other := githubWebhookAgentAuthError("OAuth provider request failed")
	if strings.Contains(explainForbiddenGitHubScopes(other).Error(), "workspaces:") {
		t.Fatal("another error was explained")
	}
}

func TestGitHubWebhookATokenOnOneOfSeveralUnpinnedInstallationsIsNotChecked(t *testing.T) {
	// Which installation holds it is unknown, so there is nothing to issue on.
	env := githubWebhookInstalledAndSetUp(t)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.issued = []githubWebhookTestIssued{{session: githubWebhookTestFailed("should-not-be-asked")}}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("issue ") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookATokenOnASuspendedInstallationIsNotCheckedOnAnother(t *testing.T) {
	// The token was minted on 10, since suspended; 9 is another account's.
	env := githubWebhookInstalledAndSetUp(t)
	suspended := githubWebhookTestInstalledTwice()
	suspended.Installations[1].SuspendedAt = strPtr("2026-11-01T00:00:00Z")
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(suspended)}
	recorded := uint64(10)
	env.recorded = &recorded
	env.issued = []githubWebhookTestIssued{{session: githubWebhookTestFailed("should-not-be-asked")}}
	env.run(githubWebhookTestChannel())

	if env.anyPrefix("issue ") {
		t.Fatalf("%q", env.log)
	}
	if want := "info: The agent's GitHub token is on GitHub App installation 10, which is not active, so deploy leaves it as it is. Set MDA_GITHUB_APP_INSTALLATION_ID to choose the installation it uses."; env.last() != want {
		t.Fatal(env.last())
	}
}

func TestGitHubWebhookATokenRecordedOnTheSingleInstallationIsChecked(t *testing.T) {
	nine := uint64(9)
	for _, recorded := range []*uint64{&nine, nil} {
		env := githubWebhookInstalledAndSetUp(t)
		env.recorded = recorded
		env.issued = []githubWebhookTestIssued{{session: githubWebhookTestSessionIn("completed")}}
		env.run(githubWebhookTestChannel())
		if env.last() != "issue 9" {
			t.Fatalf("%v: %q", recorded, env.log)
		}
	}
}

func TestGitHubWebhookWithoutATerminalSetupPrintsTheLinkAndWaits(t *testing.T) {
	// The fake's owner stands in for MDA_GITHUB_APP_OWNER.
	env := githubWebhookUnattendedFake(t)
	env.envSource = githubWebhookSourcePtr(githubAppSourceNew)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("completed")}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[:3], []string{
		"owner",
		`create acme-triage for Organization("acme")`,
		"open " + githubWebhookTestSetupPage + " creating=true",
	})
	if !env.logged(githubWebhookTestSetUp) {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookEnvCredentialsSkipTheAppPromptInATerminalToo(t *testing.T) {
	for _, tc := range []struct {
		source githubAppSource
		step   string
	}{
		{githubAppSourceNew, "owner"},
		{githubAppSourceExisting, "existing"},
	} {
		env := githubWebhookInteractiveFake(t)
		env.envSource = githubWebhookSourcePtr(tc.source)
		env.started = githubWebhookSessionPtr("completed")
		env.replaceWebhook = true
		env.syncs = []GitHubSyncOutcome{
			githubWebhookTestSynced(githubWebhookTestStatus(true)),
			githubWebhookTestSynced(githubWebhookTestStatus(true)),
		}
		env.run(githubWebhookTestChannel())

		if env.logged("choose") || env.log[0] != tc.step {
			t.Fatalf("%q", env.log)
		}
	}
}

func TestGitHubWebhookWithoutATerminalAMissingOwnerFailsBeforeAnythingIsCreated(t *testing.T) {
	env := githubWebhookUnattendedFake(t)
	env.ownerError = errors.New(githubWebhookOwnerRequired)

	err := runGitHubWebhookSetup(env, githubWebhookTestChannel())

	if err == nil || err.Error() != githubWebhookOwnerRequired {
		t.Fatalf("got %v", err)
	}
	// No question, no retry prompt and no pending connection left behind.
	env.expectLog("owner")
}

func TestGitHubWebhookANewAppIsCreatedAndInstalledThroughOneSession(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.source = githubWebhookSourcePtr(githubAppSourceNew)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("pending"), githubWebhookTestSessionIn("completed")}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())

	env.expectLog(
		"choose",
		"owner",
		`create acme-triage for Organization("acme")`,
		"open "+githubWebhookTestSetupPage+" creating=true",
		"poll "+githubWebhookTestSession,
		"poll "+githubWebhookTestSession,
		githubWebhookTestSetUp,
		"sync",
		githubWebhookTestReady,
		githubWebhookTestToken,
	)
}

func TestGitHubWebhookAnAbandonedSetupResumesOnItsConnection(t *testing.T) {
	for _, tc := range []struct {
		state    GitHubAppState
		start    string
		creating bool
	}{
		{GitHubAppPending, `Create { organization: Some("acme") }`, true},
		{GitHubAppCreated, "Install", false},
	} {
		env := githubWebhookInteractiveFake(t)
		env.connection = githubWebhookTestConn(tc.state, false)
		env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("completed")}
		env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
		env.run(githubWebhookTestChannel())

		creating := fmt.Sprintf("creating=%t", tc.creating)
		if env.logged("choose") ||
			!env.logged(fmt.Sprintf("start %s %s", githubWebhookTestApp, tc.start)) ||
			!env.anyLine(func(line string) bool { return strings.HasSuffix(line, creating) }) {
			t.Fatalf("%v: %q", tc.state, env.log)
		}
	}
}

func TestGitHubWebhookAnExistingAppCompletesWithTheInstallationGitHubReports(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.source = githubWebhookSourcePtr(githubAppSourceExisting)
	env.started = githubWebhookSessionPtr("completed")
	env.syncs = []GitHubSyncOutcome{
		githubWebhookTestSynced(githubWebhookTestStatus(true)),
		githubWebhookTestSynced(githubWebhookTestStatus(true)),
	}
	env.replaceWebhook = true
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[:5], []string{"choose", "existing", "sync", githubWebhookTestStartOn("9"), githubWebhookTestSetUp})
	// The status reported no bot ID, so deploy says why it could not store
	// one.
	if !env.anyPrefix("warning: Could not store the GitHub App's bot ID") {
		t.Fatalf("%q", env.log)
	}
	if env.anyLine(func(line string) bool { return strings.Contains(line, ".env") }) {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookABroughtAppGetsItsBotIDFromTheReport(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestBrought(true)
	env.connection.webhookSecretStored = true
	reported := githubWebhookTestStatus(true)
	botID := uint64(4242)
	reported.App.BotID = &botID
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(reported)}
	env.run(githubWebhookTestChannel())

	env.expectLog("sync", githubWebhookTestReady, "store "+githubBotIDSuffix, githubWebhookTestToken)
}

func TestGitHubWebhookABroughtAppWithoutAStoredWebhookSecretGetsOne(t *testing.T) {
	// Set up before deploy stored brought Apps' secrets.
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestBrought(true)
	env.connection.botIDStored = true
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[len(env.log)-3:], []string{"webhook secret", "store " + webhookSecretSuffix, githubWebhookTestToken})

	// Nobody to ask: the deploy still succeeds and says what to do.
	env = githubWebhookUnattendedFake(t)
	env.connection = githubWebhookTestBrought(true)
	env.connection.botIDStored = true
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("store") {
		t.Fatalf("%q", env.log)
	}
	if !env.anyLine(func(line string) bool {
		return strings.Contains(line, "Agent Auth has no webhook secret for this GitHub App")
	}) {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAFailedOrExpiredSessionOffersRetry(t *testing.T) {
	for _, status := range []string{"failed", "expired"} {
		env := githubWebhookInteractiveFake(t)
		env.source = githubWebhookSourcePtr(githubAppSourceNew)
		env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn(status)}
		env.retries = []bool{false}
		env.run(githubWebhookTestChannel())

		if !env.anyPrefix("retry? ") || env.last() != "warning: "+githubWebhookSkippedSetup {
			t.Fatalf("%s: %q", status, env.log)
		}
	}
}

func TestGitHubWebhookAppsAgentAuthCouldNotStoreAreNamedForDeletion(t *testing.T) {
	// GitHub created Apps that Agent Auth could not store, on this attempt
	// and an earlier one: the pending app lists them, oldest first.
	pending := githubWebhookTestConn(GitHubAppPending, false)
	for _, slug := range []string{"acme-triage", "acme-triage-2"} {
		pending.app.StrandedApps = append(pending.app.StrandedApps, appMetadata{Slug: slug, HTMLURL: "https://github.com/apps/" + slug})
	}
	env := githubWebhookInteractiveFake(t)
	env.connection = pending
	env.polls = []OAuthAuthorizationSession{githubWebhookTestFailed("app_store_failed")}
	env.retries = []bool{false}
	env.run(githubWebhookTestChannel())

	index := slices.IndexFunc(env.log, func(line string) bool { return strings.HasPrefix(line, "retry? ") })
	if index < 0 {
		t.Fatalf("no retry prompt: %q", env.log)
	}
	retry := env.log[index]
	if !strings.Contains(retry, "Agent Auth could not store it. Delete it on GitHub") ||
		!strings.HasSuffix(retry, "\nhttps://github.com/apps/acme-triage\nhttps://github.com/apps/acme-triage-2") {
		t.Fatal(retry)
	}
}

func TestGitHubWebhookFailureMessagesForEachErrorCode(t *testing.T) {
	message := func(code string, stranded ...string) string {
		return githubSetupFailureMessage(&code, stranded)
	}
	for _, tc := range []struct {
		got   string
		check func(string) bool
	}{
		{message("app_creation_denied"), func(m string) bool { return strings.HasPrefix(m, "GitHub did not create") }},
		{message("conversion_failed"), func(m string) bool { return strings.Contains(m, "one-time code") }},
		{message("connection_failed"), func(m string) bool {
			return strings.HasPrefix(m, "Agent Auth could not look up the GitHub App")
		}},
		{message("app_store_failed"), func(m string) bool {
			return m == "The App was created on GitHub, but Agent Auth could not store it. Delete it on GitHub before trying again."
		}},
		{message("app_store_failed", "https://github.com/apps/acme-triage"), func(m string) bool {
			return strings.HasSuffix(m, "before trying again.\nhttps://github.com/apps/acme-triage")
		}},
		{message("new_code"), func(m string) bool { return m == "GitHub App setup failed (new_code)." }},
		{githubSetupFailureMessage(nil, nil), func(m string) bool { return strings.HasPrefix(m, "GitHub App setup failed.") }},
	} {
		if !tc.check(tc.got) {
			t.Errorf("unexpected message: %s", tc.got)
		}
	}
}

func TestGitHubWebhookARetryStartsANewSessionOnTheAppItCreated(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.source = githubWebhookSourcePtr(githubAppSourceNew)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("expired"), githubWebhookTestSessionIn("completed")}
	env.retries = []bool{true}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())

	created := 0
	for _, line := range env.log {
		if strings.HasPrefix(line, "create ") {
			created++
		}
	}
	if created != 1 || !env.logged(fmt.Sprintf(`start %s Create { organization: Some("acme") }`, githubWebhookTestApp)) {
		t.Fatalf("%q", env.log)
	}
	githubWebhookExpectLines(t, env.log[len(env.log)-2:], []string{githubWebhookTestReady, githubWebhookTestToken})
}

// githubWebhookUninstalledBroughtApp is a brought App that GitHub reports
// with no installation.
func githubWebhookUninstalledBroughtApp(t *testing.T) *githubWebhookFake {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestBrought(false)
	env.connection.webhookSecretStored = true
	return env
}

func githubWebhookBroughtAndStarted(t *testing.T) *githubWebhookFake {
	env := githubWebhookUninstalledBroughtApp(t)
	env.started = githubWebhookSessionPtr("completed")
	return env
}

func TestGitHubWebhookAnUninstalledBroughtAppInstallsThroughAnInstallSession(t *testing.T) {
	env := githubWebhookUninstalledBroughtApp(t)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("completed")}
	env.syncs = []GitHubSyncOutcome{
		githubWebhookTestSynced(githubWebhookTestStatus(false)),
		githubWebhookTestSynced(githubWebhookTestStatus(true)),
	}
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[:4], []string{
		"sync",
		githubWebhookTestStartInstall,
		"open install " + githubWebhookTestSetupPage,
		"status " + githubWebhookTestSession,
	})
	if env.anyLine(func(line string) bool { return strings.Contains(line, "Installation(") }) {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAnInstallGitHubReportsFirstIsRecordedWithoutTheSession(t *testing.T) {
	// An App whose setup URL does not lead back to Agent Auth never completes
	// the install session.
	env := githubWebhookUninstalledBroughtApp(t)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("pending")}
	env.syncs = []GitHubSyncOutcome{
		githubWebhookTestSynced(githubWebhookTestStatus(false)),
		githubWebhookTestSynced(githubWebhookTestStatus(true)),
		githubWebhookTestSynced(githubWebhookTestStatus(true)),
	}
	env.run(githubWebhookTestChannel())

	githubWebhookExpectLines(t, env.log[:6], []string{
		"sync",
		githubWebhookTestStartInstall,
		"open install " + githubWebhookTestSetupPage,
		"status " + githubWebhookTestSession,
		"sync",
		githubWebhookTestStartOn("9"),
	})
}

func TestGitHubWebhookCtrlCWhileABroughtAppInstallsSkipsTheChannel(t *testing.T) {
	env := githubWebhookUninstalledBroughtApp(t)
	env.ticks = []waitTick{waitInterrupted}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(false))}
	env.run(githubWebhookTestChannel())
	if env.last() != "warning: "+githubWebhookSkippedSetup {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAnExistingAppInSeveralAccountsLetsTheUserPickOne(t *testing.T) {
	env := githubWebhookBroughtAndStarted(t)
	several := func() *GitHubChannelStatus {
		status := githubWebhookTestInstalledTwice()
		status.Installations[1].Account.Login = "octo"
		return status
	}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(several()), githubWebhookTestSynced(several())}
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[:3], []string{"sync", "choose installation 9,10", githubWebhookTestStartOn("10")})
}

func TestGitHubWebhookAnExistingAppInSeveralAccountsTakesTheInstallationFromTheEnv(t *testing.T) {
	env := githubWebhookBroughtAndStarted(t)
	env.installationEnv = "10"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.run(githubWebhookTestChannel())

	// In a terminal too, MDA_GITHUB_APP_INSTALLATION_ID picks it: nobody is
	// asked.
	if env.log[0] != githubWebhookTestStartOn("10") || env.anyPrefix("choose installation") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAnExistingAppAsksForItsInstallationOnlyWhenGitHubCannotBeAsked(t *testing.T) {
	env := githubWebhookBroughtAndStarted(t)
	for range githubWebhookSyncAttempts {
		env.syncs = append(env.syncs, githubUnavailable("timed out"))
	}
	env.syncs = append(env.syncs, githubWebhookTestSynced(githubWebhookTestStatus(true)))
	env.run(githubWebhookTestChannel())

	asked := slices.Index(env.log, "installation")
	if asked < 0 {
		t.Fatalf("%q", env.log)
	}
	syncs := 0
	for _, line := range env.log[:asked] {
		if line == "sync" {
			syncs++
		}
	}
	if syncs != githubWebhookSyncAttempts || env.log[asked+1] != githubWebhookTestStartOn("777") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookCtrlCWhileWaitingSkipsWithoutAsking(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, false)
	env.interruptPolls = true
	env.run(githubWebhookTestChannel())
	if env.last() != "warning: "+githubWebhookSkippedSetup || env.anyPrefix("retry?") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookUninstalledAppWaitsForInstallationWhenAgentAuthReports(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(false))}
	env.ticks = []waitTick{waitInterrupted}
	env.run(githubWebhookTestChannel())

	env.expectLog(
		"sync",
		"open install https://github.com/apps/acme-triage/installations/new",
		"warning: Skipped waiting for the GitHub App to be installed.",
		"warning: GitHub App acme-triage is not installed yet. Install it on your repositories at https://github.com/apps/acme-triage/installations/new",
	)
}

func TestGitHubWebhookTheManifestComesFromTheChannel(t *testing.T) {
	manifest := githubWebhookTestChannel().appManifest("https://agent.example", githubWebhookTestURL)
	if manifest.Name != "acme-triage" || manifest.URL != "https://agent.example" || !slices.Equal(manifest.Events, []string{"issues"}) {
		t.Fatalf("%+v", manifest)
	}
	if len(manifest.Permissions) != 2 || manifest.Permissions["issues"] != "write" || manifest.Permissions["metadata"] != "read" {
		t.Fatalf("%v", manifest.Permissions)
	}
	if got := githubAppSlugs.connection(githubWebhookTestDeployment); got != "mda/github-app/"+githubWebhookTestDeployment {
		t.Fatal(got)
	}
	if got := githubWebhookTestChannel().permissionScopes(); !slices.Equal(got, []string{"issues:write", "metadata:read"}) {
		t.Fatal(got)
	}
}

func TestGitHubWebhookInstallationIDParsingNamesTheInstallation(t *testing.T) {
	// Each prompt says which ID it wants.
	_, err := parseGitHubID("abc", githubWebhookInstallationIDHint)
	if err == nil || err.Error() != githubWebhookInstallationIDHint {
		t.Fatalf("got %v", err)
	}
}

func TestGitHubWebhookAChannelWithoutHandlersSkipsAppSetup(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	receiptOnly := githubWebhookTestChannel()
	receiptOnly.handled = nil
	receiptOnly.events = nil
	env.run(receiptOnly)
	env.expectLog("info: " + githubWebhookNoHandlers)
}

func TestGitHubWebhookSyncRetriesWhileAgentAuthIsUnavailable(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	env.syncs = []GitHubSyncOutcome{githubUnavailable("timeout"), githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", "info: Retrying the GitHub App check…", "sync", githubWebhookTestReady, githubWebhookTestToken)
}

func TestGitHubWebhookARetryPicksUpAnAppGitHubCreatedMeanwhile(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppPending, false)
	env.polls = []OAuthAuthorizationSession{githubWebhookTestSessionIn("expired"), githubWebhookTestSessionIn("completed")}
	env.retries = []bool{true}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	// Agent Auth filled the provider before the first session expired.
	env.afterFailure = githubWebhookTestConn(GitHubAppCreated, false)
	env.run(githubWebhookTestChannel())

	var starts []string
	for _, line := range env.log {
		if strings.HasPrefix(line, "start ") {
			starts = append(starts, line)
		}
	}
	if len(starts) != 2 || !strings.HasSuffix(starts[1], " Install") {
		t.Fatalf("%q", env.log)
	}
}

// githubWebhookDrifted is an installed App whose token was minted for fewer
// permissions than the channel now needs.
func githubWebhookDrifted(t *testing.T) *githubWebhookFake {
	env := githubWebhookInstalledAndSetUp(t)
	env.connection.scopes = []string{"issues:read", "metadata:read"}
	return env
}

// githubWebhookNarrowed is an installed App whose token was minted for more
// permissions than the channel now needs: contents:write is dropped.
func githubWebhookNarrowed(t *testing.T) *githubWebhookFake {
	env := githubWebhookInstalledAndSetUp(t)
	env.connection.scopes = []string{"contents:write", "issues:write", "metadata:read"}
	return env
}

func TestGitHubWebhookAGrantedPermissionChangeRenewsTheToken(t *testing.T) {
	env := githubWebhookDrifted(t)
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())
	env.expectLog(
		"sync",
		githubWebhookTestReady,
		githubWebhookTestScopesLine,
		githubWebhookTestStartOn("9"),
		"info: The agent's GitHub token now has:\n  issues  write  from app.permissions",
	)
}

func TestGitHubWebhookAnUngrantedPermissionChangeKeepsTheToken(t *testing.T) {
	env := githubWebhookDrifted(t)
	ungranted := githubWebhookTestStatus(true)
	ungranted.Installations[0].Permissions["issues"] = "read"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(ungranted)}
	env.run(githubWebhookTestChannel())

	if env.anyPrefix("scopes") {
		t.Fatalf("%q", env.log)
	}
	want := strings.Join([]string{
		"info: The agent's GitHub token has:",
		"  issues  read   from app.permissions",
		"",
		"Waiting for GitHub:",
		"  issues  write  from app.permissions",
		"",
		"1. An owner of acme accepts them at https://github.com/organizations/acme/settings/installations/9",
		"2. Run `mda deploy` again.",
	}, "\n")
	if env.last() != want {
		t.Fatalf("got\n%s\nwant\n%s", env.last(), want)
	}
}

func TestGitHubWebhookAFailedTokenRenewalOnlyWarns(t *testing.T) {
	// The scopes could not change, so the token is as it was.
	env := githubWebhookDrifted(t)
	env.scopeErrors = []error{errors.New("Agent Auth unavailable")}
	env.run(githubWebhookTestChannel())
	if want := "warning: Could not update the agent's GitHub token (Agent Auth unavailable), so it keeps its current permissions. Run `mda deploy` again to retry."; env.last() != want {
		t.Fatal(env.last())
	}
}

func TestGitHubWebhookAFailedTokenRenewalRestoresTheOldScopes(t *testing.T) {
	// Changing the scopes dropped the token: the old scopes go back and the
	// token is renewed with them, so the next deploy retries the change.
	env := githubWebhookDrifted(t)
	env.startErrors = []error{errors.New("session failed")}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[2:], []string{
		githubWebhookTestScopesLine,
		githubWebhookTestStartOn("9"),
		"scopes " + githubWebhookTestProvider + " issues:read,metadata:read",
		githubWebhookTestStartOn("9"),
		"warning: Could not update the agent's GitHub token (session failed), so it keeps its current permissions. Run `mda deploy` again to retry.",
	})

	// Restoring failed too: the warning says the agent has no token.
	env = githubWebhookDrifted(t)
	env.started = githubWebhookSessionPtr("pending")
	env.run(githubWebhookTestChannel())
	if want := "warning: Could not update the agent's GitHub token (Agent Auth did not renew the token), and the agent has no GitHub token until it is renewed. Run `mda deploy` again to set it up."; env.last() != want {
		t.Fatal(env.last())
	}
}

func TestGitHubWebhookANarrowingDoesNotWaitForUngrantedPermissions(t *testing.T) {
	// The channel drops contents:write and adds pull_requests:write, which
	// the installation has not granted: the token narrows to what it has.
	wider := githubWebhookTestChannel()
	wider.permissions["pull_requests"] = githubPermissionWrite
	env := githubWebhookNarrowed(t)
	env.started = githubWebhookSessionPtr("completed")
	env.run(wider)

	var token []string
	for _, line := range env.log {
		if strings.HasPrefix(line, "scopes ") || strings.HasPrefix(line, "start ") || strings.Contains(line, "agent's GitHub token") {
			token = append(token, line)
		}
	}
	githubWebhookExpectLines(t, token, []string{
		githubWebhookTestScopesLine,
		githubWebhookTestStartOn("9"),
		strings.Join([]string{
			"info: The agent's GitHub token now has:",
			"  issues         write  from app.permissions",
			"",
			"Waiting for GitHub:",
			"  pull_requests  write  from app.permissions",
			"",
			"1. The App owner grants pull_requests (write) at https://github.com/organizations/acme/settings/apps/acme-triage/permissions",
			"2. An owner of acme accepts them at https://github.com/organizations/acme/settings/installations/9",
			"3. Run `mda deploy` again.",
		}, "\n"),
	})
}

func TestGitHubWebhookAFailedNarrowingNeverRestoresTheBroaderToken(t *testing.T) {
	env := githubWebhookNarrowed(t)
	env.startErrors = []error{errors.New("session failed")}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[2:], []string{
		githubWebhookTestScopesLine,
		githubWebhookTestStartOn("9"),
		"warning: Could not update the agent's GitHub token (session failed), and the agent has no GitHub token until it is renewed. Run `mda deploy` again to set it up.",
	})

	// Agent Auth refused the narrower scopes, so the old token is still
	// there, and the warning says it is broader.
	env = githubWebhookNarrowed(t)
	env.scopeErrors = []error{errors.New("Agent Auth unavailable")}
	env.run(githubWebhookTestChannel())
	if want := "warning: Could not update the agent's GitHub token (Agent Auth unavailable), so it still has its previous, broader permissions. Run `mda deploy` again to retry."; env.last() != want {
		t.Fatal(env.last())
	}
}

func TestGitHubWebhookANarrowingDropsTheTokenItCannotRenew(t *testing.T) {
	// With two installations there is no one installation to mint for, so
	// the broader token goes and none replaces it.
	env := githubWebhookNarrowed(t)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[2:], []string{
		githubWebhookTestScopesLine,
		"warning: The GitHub App is installed more than once, so the agent's GitHub token cannot be renewed with fewer permissions, and it may not keep its broader ones, so the agent has no GitHub token for now. Run `mda deploy` again once that is fixed.",
	})

	// The installation grants none of the narrower permissions either.
	env = githubWebhookNarrowed(t)
	bare := githubWebhookTestStatus(true)
	bare.Installations[0].Permissions = map[string]string{}
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(bare)}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("start ") || !strings.Contains(env.last(), "the agent has no GitHub token") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookSeveralInstallationsKeepTheToken(t *testing.T) {
	env := githubWebhookDrifted(t)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("scopes") || !strings.Contains(env.last(), "installed more than once") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAPinnedInstallationRenewsTheTokenAmongSeveral(t *testing.T) {
	env := githubWebhookDrifted(t)
	env.installationEnv = "10"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())
	githubWebhookExpectLines(t, env.log[2:4], []string{githubWebhookTestScopesLine, githubWebhookTestStartOn("10")})
	if !strings.Contains(env.last(), "now has") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAPinnedInstallationPastTheReportNeverWidensTheToken(t *testing.T) {
	// What the unlisted installation grants beyond the current token is
	// unknown, and a failed widening would lose the working token.
	env := githubWebhookDrifted(t)
	env.installationEnv = "777"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestPastTheReport())}
	env.started = githubWebhookSessionPtr("completed")
	env.run(githubWebhookTestChannel())

	if env.anyPrefix("scopes", "start ") {
		t.Fatalf("%q", env.log)
	}
	if want := "info: GitHub App installation 777 (MDA_GITHUB_APP_INSTALLATION_ID) is not among the first 100 installations Agent Auth reports, so deploy cannot see what it grants and the agent's GitHub token keeps its current permissions."; env.last() != want {
		t.Fatal(env.last())
	}
}

func TestGitHubWebhookAPinnedInstallationPastTheReportNarrows(t *testing.T) {
	for _, tc := range []struct {
		name string
		// scopes are the token's; nil leaves the narrowed fixture's.
		scopes     []string
		wantScopes string
		wantLast   string
	}{
		// The current token was minted there, so a subset of it is granted.
		{name: "to what its token held", wantScopes: "issues:write,metadata:read"},
		// No scopes means the token held everything the installation
		// accepted, bounded by the App's permissions, not nothing: it is
		// renewed with the channel's scopes, not dropped.
		{name: "an unrestricted token", scopes: []string{}, wantScopes: "issues:write,metadata:read"},
		// The channel drops contents but raises issues to a level the token
		// never had: only the part the token held is requested, never the
		// unaccepted rest. Its account's type is unknown past the report, so
		// no settings URL is guessed.
		{
			name:       "only to what its token held",
			scopes:     []string{"contents:write", "issues:read", "metadata:read"},
			wantScopes: "metadata:read",
			wantLast:   "An owner of the account with installation 777 accepts them in that installation's settings on GitHub",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := githubWebhookNarrowed(t)
			if tc.scopes != nil {
				env.connection.scopes = tc.scopes
			}
			env.installationEnv = "777"
			env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestPastTheReport())}
			env.started = githubWebhookSessionPtr("completed")
			env.run(githubWebhookTestChannel())

			githubWebhookExpectLines(t, env.log[2:4], []string{
				"scopes " + githubWebhookTestProvider + " " + tc.wantScopes,
				githubWebhookTestStartOn("777"),
			})
			if !strings.Contains(env.last(), tc.wantLast) {
				t.Fatal(env.last())
			}
		})
	}
}

func TestGitHubWebhookAPinnedInstallationTheTokenCannotUseKeepsTheToken(t *testing.T) {
	// Not installed there, and the report lists every installation.
	env := githubWebhookDrifted(t)
	env.installationEnv = "777"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("scopes") {
		t.Fatalf("%q", env.log)
	}
	if want := "warning: The GitHub App is not installed as installation 777 (MDA_GITHUB_APP_INSTALLATION_ID), so the agent's GitHub token keeps its current permissions."; env.last() != want {
		t.Fatal(env.last())
	}

	// Suspended.
	env = githubWebhookDrifted(t)
	env.installationEnv = "10"
	suspended := githubWebhookTestInstalledTwice()
	suspended.Installations[1].SuspendedAt = strPtr("2026-11-01T00:00:00Z")
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(suspended)}
	env.run(githubWebhookTestChannel())
	if env.anyPrefix("scopes") || !strings.Contains(env.last(), "is suspended") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAPinnedInstallationTheTokenCannotUseStillDropsANarrowedToken(t *testing.T) {
	// A narrowing never leaves the broader token, pin or not.
	env := githubWebhookNarrowed(t)
	env.installationEnv = "777"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledTwice())}
	env.run(githubWebhookTestChannel())

	if !env.logged(githubWebhookTestScopesLine) || env.anyPrefix("start ") {
		t.Fatalf("%q", env.log)
	}
	last := env.last()
	if !strings.Contains(last, "not installed as installation 777") || !strings.Contains(last, "the agent has no GitHub token") {
		t.Fatal(last)
	}
}

func TestGitHubWebhookTheAgentsInstallationIsNamedAmongMany(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	nine := uint64(9)
	env.recorded = &nine
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledOnMany(112))}
	env.run(githubWebhookTestChannel())
	env.expectLog(
		"sync",
		"success: GitHub channel ready · App acme-triage (acme) · this agent uses acme/api · also installed on 112 other accounts (user111, user110, user109 and 109 more)",
		githubWebhookTestToken,
	)
}

func TestGitHubWebhookTheInstallationEnvNamesTheAgentsInstallationWhenNoneIsRecorded(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	env.installationEnv = "9"
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestInstalledOnMany(2))}
	env.run(githubWebhookTestChannel())
	if want := "success: GitHub channel ready · App acme-triage (acme) · this agent uses acme/api · also installed on acme/api; acme/api"; env.log[1] != want {
		t.Fatal(env.log[1])
	}
}

func TestGitHubWebhookUnattendedSetupNeedsAnOwnerOrAnExistingAppOnlyForANewApp(t *testing.T) {
	key, err := parseGitHubPrivateKeyPem(testGitHubPrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	none := githubWebhookAppEnv{}
	owner := githubWebhookAppEnv{owner: &githubAppOwnerPersonal}
	existing := githubWebhookAppEnv{existing: &githubExistingAppEnv{appID: "42", privateKey: key, webhookSecret: "whsec"}}
	installation := githubWebhookAppEnv{installationID: "777"}
	pending := githubWebhookTestConn(GitHubAppPending, false)
	created := githubWebhookTestConn(GitHubAppCreated, false)
	brought := githubWebhookTestConn(GitHubAppExternal, false)

	cases := []struct {
		name       string
		connection *githubWebhookAppConnection
		env        githubWebhookAppEnv
		want       string
	}{
		// No deployment or connection yet: a new App needs an owner, or the
		// env brings an existing one.
		{"nothing", nil, none, githubWebhookOwnerRequired},
		{"owner", nil, owner, ""},
		{"existing", nil, existing, ""},
		{"pending", pending, none, githubWebhookOwnerRequired},
		{"pending with owner", pending, owner, ""},
		// A created App only needs its install link.
		{"created", created, none, ""},
		// A brought App needs its installation, from a prompt or the env.
		{"brought", brought, owner, githubWebhookExistingAppNeedsTerminal},
		{"brought with installation", brought, installation, ""},
	}
	for _, state := range []GitHubAppState{GitHubAppPending, GitHubAppCreated, GitHubAppExternal} {
		cases = append(cases, struct {
			name       string
			connection *githubWebhookAppConnection
			env        githubWebhookAppEnv
			want       string
		}{fmt.Sprintf("installed %d", state), githubWebhookTestConn(state, true), none, ""})
	}
	for _, tc := range cases {
		if got := githubWebhookUnattendedSetupProblem(tc.connection, tc.env); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestGitHubWebhookTheAppEnvVarsAreCheckedAsAGroupAndNeverEchoValues(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "app.pem")
	if err := os.WriteFile(keyPath, []byte(testGitHubPrivateKey), 0o600); err != nil {
		t.Fatal(err)
	}
	notAKey := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notAKey, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}

	empty, err := githubWebhookReadAppEnv(fileEnv())
	if err != nil || empty.existing != nil {
		t.Fatalf("got %v, %v", empty, err)
	}
	brought, err := githubWebhookReadAppEnv(fileEnv(
		githubAppIDEnv, "42",
		githubPrivateKeyFileEnv, keyPath,
		githubWebhookSecretEnv, "whsec-value",
		githubWebhookInstallationIDEnv, "777",
	))
	if err != nil {
		t.Fatal(err)
	}
	if brought.existing == nil || brought.existing.appID != "42" || brought.existing.webhookSecret != "whsec-value" || brought.installationID != "777" {
		t.Fatalf("unexpected env: %v", brought)
	}
	for _, printed := range []string{fmt.Sprintf("%v", *brought.existing), fmt.Sprintf("%+v", brought)} {
		if strings.Contains(printed, "whsec-value") {
			t.Fatal(printed)
		}
	}

	for _, tc := range []struct {
		pairs []string
		names string
	}{
		{[]string{githubAppIDEnv, "42"}, githubPrivateKeyFileEnv},
		{[]string{githubAppIDEnv, "42", githubPrivateKeyFileEnv, keyPath}, githubWebhookSecretEnv},
		{[]string{githubAppIDEnv, "app", githubPrivateKeyFileEnv, keyPath, githubWebhookSecretEnv, "whsec-value"}, githubAppIDEnv},
		{[]string{githubAppIDEnv, "42", githubPrivateKeyFileEnv, notAKey, githubWebhookSecretEnv, "whsec-value"}, githubPrivateKeyFileEnv},
		{[]string{githubWebhookInstallationIDEnv, "x9"}, githubWebhookInstallationIDEnv},
		{[]string{githubAppOwnerEnv, "acme", githubAppIDEnv, "42", githubPrivateKeyFileEnv, keyPath, githubWebhookSecretEnv, "whsec-value"}, githubAppOwnerEnv},
	} {
		_, err := githubWebhookReadAppEnv(fileEnv(tc.pairs...))
		if err == nil {
			t.Fatalf("%s: no error", tc.names)
		}
		message := err.Error()
		if !strings.Contains(message, tc.names) || strings.Contains(message, "whsec-value") || strings.Contains(message, "hello") {
			t.Fatalf("%s: %s", tc.names, message)
		}
	}
}

func TestGitHubWebhookTheCLIWebhookSecretIsNeverUploadedButTheRuntimeOverrideIs(t *testing.T) {
	secrets := secretsFromEnv(map[string]string{
		githubWebhookSecretEnv:         "cli",
		githubAppIDEnv:                 "42",
		githubPrivateKeyFileEnv:        "app.pem",
		githubWebhookInstallationIDEnv: "7",
		"GH_WEBHOOK_SECRET":            "runtime",
	})
	if len(secrets) != 1 || secrets[0].Name != "GH_WEBHOOK_SECRET" {
		t.Fatalf("%d secrets uploaded", len(secrets))
	}
}

// githubWebhookAt is a brought App, installed, whose webhook the report says
// points at url.
func githubWebhookAt(t *testing.T, url string) *githubWebhookFake {
	env := githubWebhookInteractiveFake(t)
	env.connection = githubWebhookTestBrought(true)
	env.connection.webhookSecretStored = true
	env.connection.botIDStored = true
	reported := githubWebhookTestStatus(true)
	reported.App.WebhookURL = &url
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(reported)}
	return env
}

// githubWebhookKeptAt is githubWebhookAt for an App an earlier deploy kept at
// kept.
func githubWebhookKeptAt(t *testing.T, url, kept string) *githubWebhookFake {
	env := githubWebhookAt(t, url)
	env.connection.keptWebhooks = map[string]bool{githubWebhookDigest(kept): true}
	return env
}

func githubWebhookKeepsSendingTo(prefix, url string) func(string) bool {
	return func(line string) bool {
		return strings.HasPrefix(line, prefix) && strings.Contains(line, "keeps sending its events to "+url)
	}
}

func TestGitHubWebhookABroughtAppsWebhookMovesOnlyWithConsent(t *testing.T) {
	env := githubWebhookAt(t, githubWebhookTestOtherURL)
	env.replaceWebhook = true
	env.run(githubWebhookTestChannel())
	env.expectLog(
		"sync",
		"replace webhook "+githubWebhookTestOtherURL+"?",
		"point webhook",
		githubWebhookTestReady,
		githubWebhookTestToken,
	)

	// Declined: deploy remembers to keep it there, and the report still runs.
	env = githubWebhookAt(t, githubWebhookTestOtherURL)
	env.run(githubWebhookTestChannel())
	if env.logged("point webhook") ||
		!env.logged("store "+githubWebhookElsewhereSuffix+githubWebhookDigest(githubWebhookTestOtherURL)) ||
		!env.anyLine(githubWebhookKeepsSendingTo("info:", githubWebhookTestOtherURL)) ||
		env.anyPrefix("warning:") {
		t.Fatalf("%q", env.log)
	}

	// Escape or Ctrl-C at the prompt keeps it there for now, without
	// remembering, rather than failing the live deploy.
	env = githubWebhookAt(t, githubWebhookTestOtherURL)
	env.cancelWebhookReplace = true
	env.run(githubWebhookTestChannel())
	if env.logged("point webhook") || env.anyPrefix("store") ||
		!env.anyLine(githubWebhookKeepsSendingTo("warning:", githubWebhookTestOtherURL)) {
		t.Fatalf("%q", env.log)
	}

	// Already pointing here: nothing to do. Unset: nobody to take it from.
	env = githubWebhookAt(t, githubWebhookTestURL)
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", githubWebhookTestReady, githubWebhookTestToken)
	env = githubWebhookAt(t, "")
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", "point webhook", githubWebhookTestReady, githubWebhookTestToken)
}

func TestGitHubWebhookAnAppAgentAuthPointsHereFollowsWithoutAsking(t *testing.T) {
	// Someone moved the webhook of an App Agent Auth created for this
	// deployment; deploy points it back, also without a terminal.
	env := githubWebhookUnattendedFake(t)
	env.connection = githubWebhookTestConn(GitHubAppCreated, true)
	moved := githubWebhookTestStatus(true)
	moved.App.WebhookURL = strPtr(githubWebhookTestOtherURL)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(moved)}
	env.run(githubWebhookTestChannel())
	env.expectLog("sync", "point webhook", githubWebhookTestReady, githubWebhookTestToken)
}

func TestGitHubWebhookWithoutATerminalABroughtAppsOtherWebhookFailsTheDeploy(t *testing.T) {
	env := githubWebhookAt(t, githubWebhookTestOtherURL)
	env.isTerminal = false

	err := runGitHubWebhookSetup(env, githubWebhookTestChannel())

	if want := githubWebhookElsewhere("acme-triage", githubWebhookTestOtherURL, githubWebhookTestURL); err == nil || err.Error() != want {
		t.Fatalf("got %v", err)
	}
	if env.anyPrefix("replace webhook") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAKeptWebhookIsNotAskedAboutAgain(t *testing.T) {
	// With a terminal and without: no question, no failure, one line saying
	// where to forward the events.
	for _, interactive := range []bool{true, false} {
		env := githubWebhookKeptAt(t, githubWebhookTestOtherURL, githubWebhookTestOtherURL)
		env.isTerminal = interactive
		env.run(githubWebhookTestChannel())
		if env.anyPrefix("replace webhook", "store") || env.logged("point webhook") {
			t.Fatalf("%q", env.log)
		}
		if !env.anyLine(func(line string) bool {
			return strings.HasPrefix(line, "info:") && strings.Contains(line, "Forward the ones this agent handles to "+githubWebhookTestURL)
		}) {
			t.Fatalf("%q", env.log)
		}
	}

	// The webhook moved to yet another receiver: that one wasn't agreed to.
	env := githubWebhookKeptAt(t, "https://new.example/hook", githubWebhookTestOtherURL)
	env.run(githubWebhookTestChannel())
	if !env.logged("replace webhook https://new.example/hook?") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookAKeptWebhookIsForgottenOnceItPointsHere(t *testing.T) {
	// Someone pointed it here on GitHub.
	env := githubWebhookKeptAt(t, githubWebhookTestURL, githubWebhookTestOtherURL)
	env.run(githubWebhookTestChannel())
	if !env.logged("forget kept webhooks") {
		t.Fatalf("%q", env.log)
	}

	// Deploy moves it here with consent.
	env = githubWebhookKeptAt(t, "https://new.example/hook", githubWebhookTestOtherURL)
	env.replaceWebhook = true
	env.run(githubWebhookTestChannel())
	point := slices.Index(env.log, "point webhook")
	forget := slices.Index(env.log, "forget kept webhooks")
	if point < 0 || forget <= point {
		t.Fatalf("%q", env.log)
	}

	// Nothing kept: nothing to forget.
	env = githubWebhookAt(t, githubWebhookTestURL)
	env.run(githubWebhookTestChannel())
	if env.logged("forget kept webhooks") {
		t.Fatalf("%q", env.log)
	}
}

func TestGitHubWebhookTheEnvKeepsAWebhookWithoutATerminal(t *testing.T) {
	env := githubWebhookAt(t, githubWebhookTestOtherURL)
	env.isTerminal = false
	env.webhookElsewhere = strPtr(" " + githubWebhookTestOtherURL + " ")
	env.run(githubWebhookTestChannel())
	// Remembered, so later deploys need no env.
	if !env.logged("store "+githubWebhookElsewhereSuffix+githubWebhookDigest(githubWebhookTestOtherURL)) || env.logged("point webhook") {
		t.Fatalf("%q", env.log)
	}

	// It names one URL; another one still fails without a terminal.
	env = githubWebhookAt(t, "https://new.example/hook")
	env.isTerminal = false
	env.webhookElsewhere = strPtr(githubWebhookTestOtherURL)
	if err := runGitHubWebhookSetup(env, githubWebhookTestChannel()); err == nil {
		t.Fatal("another webhook URL was kept")
	}
}

func TestGitHubWebhookAWebhookDigestIsShortAndStable(t *testing.T) {
	digest := githubWebhookDigest(githubWebhookTestOtherURL)
	if len(digest) != githubWebhookDigestLength || strings.Trim(digest, "0123456789abcdef") != "" {
		t.Fatal(digest)
	}
	if githubWebhookDigest(" "+githubWebhookTestOtherURL+"\n") != digest {
		t.Fatal("whitespace changed the digest")
	}
	if githubWebhookDigest(githubWebhookTestURL) == digest {
		t.Fatal("two URLs share a digest")
	}
}

func TestGitHubWebhookARefusedFirstTokenSaysHowToFixIt(t *testing.T) {
	env := githubWebhookInteractiveFake(t)
	env.source = githubWebhookSourcePtr(githubAppSourceExisting)
	env.syncs = []GitHubSyncOutcome{githubWebhookTestSynced(githubWebhookTestStatus(true))}
	env.startErrors = []error{githubWebhookAgentAuthError(
		"Request only permissions the GitHub App installation grants: " + githubWebhookPermissionsRejected,
	)}
	env.retries = []bool{false}
	env.run(githubWebhookTestChannel())

	index := slices.IndexFunc(env.log, func(line string) bool { return strings.HasPrefix(line, "retry? ") })
	if index < 0 {
		t.Fatalf("no retry prompt: %q", env.log)
	}
	prompt := env.log[index]
	if !strings.HasPrefix(prompt, "retry? GitHub refused the agent's token. Grant what is missing") ||
		!strings.Contains(prompt, "remove the handlers or app.permissions") {
		t.Fatal(prompt)
	}

	// Other failures, including other GitHub errors, keep their own message.
	if other := githubWebhookExplainRefusedToken(errors.New("Agent Auth unavailable")); other.Error() != "Agent Auth unavailable" {
		t.Fatal(other)
	}
	upstream := githubWebhookExplainRefusedToken(githubWebhookAgentAuthError("OAuth provider request failed"))
	if strings.Contains(upstream.Error(), "GitHub refused") {
		t.Fatal(upstream)
	}
}

func TestGitHubWebhookRepositoriesTheInstallationLacksAreReportedAndLeaveTheToken(t *testing.T) {
	// Tokens reach what the installation does, so repositories never change
	// the token; deploy only says which ones to add.
	limited := githubWebhookTestChannel()
	limited.repositories = []string{"acme/api", "acme/web"}
	env := githubWebhookInstalledAndSetUp(t)
	env.run(limited)
	if env.anyPrefix("scopes") {
		t.Fatalf("%q", env.log)
	}
	if !env.logged("warning: The installation on acme does not include acme/web, which this channel is limited to. Add them at https://github.com/organizations/acme/settings/installations/9") {
		t.Fatalf("%q", env.log)
	}
}

const githubWebhookTestProviders = `{"items":[
	{"id":"p-1","slug":"mda-github-app-dep-1","client_id":"42","grant_type":"github_app"},
	{"id":"p-2","slug":"mda-github-app-dep-2","client_id":"43","grant_type":"github_app"},
	{"id":"p-3","slug":"notion","client_id":"42","grant_type":"authorization_code"}
],"next_cursor":null}`

func githubWebhookTestConnections(slugAndProvider ...string) string {
	var items []string
	for index := 0; index+1 < len(slugAndProvider); index += 2 {
		items = append(items, fmt.Sprintf(
			`{"id":"c-%s","slug":%q,"credential":{"kind":"oauth2","oauth_provider_id":%q}}`,
			slugAndProvider[index], slugAndProvider[index], slugAndProvider[index+1],
		))
	}
	return `{"items":[` + strings.Join(items, ",") + `],"next_cursor":null}`
}

func TestGitHubWebhookAppHolder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		appID     string
		responses []cannedResponse
		// wantDeployment and wantApp are empty when no deployment holds it.
		wantDeployment, wantApp string
		wantRequests            int
		// wantLast is the last request's path and query.
		wantLast string
	}{
		{
			name:  "finds the deployment that owns the app",
			appID: "42",
			responses: []cannedResponse{
				{200, githubWebhookTestProviders},
				{200, githubWebhookTestConnections("mda/github-app/dep-2", "p-2", "mda/github-app/dep-1", "p-1")},
				{200, `[{"id":"app-1","provider":"github","source":"manifest","slug":"mda/github-app/dep-1","app_id":"42"}]`},
			},
			wantDeployment: "dep-1",
			wantApp:        "app-1",
			wantRequests:   3,
			wantLast:       "/v1/agent-auth/apps?owner_id=dep-1",
		},
		{
			name:  "needs the deployment to own an app with the App ID",
			appID: "42",
			responses: []cannedResponse{
				{200, githubWebhookTestProviders},
				{200, githubWebhookTestConnections("mda/github-app/dep-1", "p-1")},
				{200, `[{"id":"app-1","provider":"github","source":"existing","slug":"mda/github-app/dep-1","app_id":"7"}]`},
			},
			wantRequests: 3,
		},
		{
			name:  "ignores connections deploy did not create",
			appID: "42",
			responses: []cannedResponse{
				{200, githubWebhookTestProviders},
				{200, githubWebhookTestConnections("someone-else/github", "p-1", "mda/github-app/dep-1/bot-id", "p-1")},
			},
			wantRequests: 2,
		},
		{
			name:         "stops when no provider mints for the app",
			appID:        "99",
			responses:    []cannedResponse{{200, githubWebhookTestProviders}},
			wantRequests: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := sequenceStub(t, tc.responses...)
			deployment, app, err := githubWebhookAppHolder(context.Background(), stubClient(t, stub), tc.appID)
			if err != nil {
				t.Fatal(err)
			}
			gotApp := ""
			if app != nil {
				gotApp = app.ID
			}
			if deployment != tc.wantDeployment || gotApp != tc.wantApp {
				t.Fatalf("got %q, %q", deployment, gotApp)
			}
			requests := stub.recorded()
			if len(requests) != tc.wantRequests {
				t.Fatalf("%d requests", len(requests))
			}
			if last := requests[len(requests)-1]; tc.wantLast != "" && (last.Method != http.MethodGet || last.Path+"?"+last.Query != tc.wantLast) {
				t.Fatalf("got %s %s?%s", last.Method, last.Path, last.Query)
			}
		})
	}
}

func TestGitHubWebhookAppTakenReadsTheConflictStatus(t *testing.T) {
	conflict := fmt.Errorf("failed to store the GitHub App: %w", &APIError{
		Status: http.StatusConflict, Detail: "the GitHub App already belongs to another Agent Auth app",
	})
	invalid := &APIError{Status: http.StatusUnprocessableEntity, Detail: "invalid private key"}
	if !githubWebhookAppTaken(conflict) || githubWebhookAppTaken(invalid) {
		t.Fatal("only a 409 means another app holds the App")
	}
}

func TestGitHubWebhookAppStatusIsReadyOnlyOnceTheAppIsInstalledWithItsValues(t *testing.T) {
	withoutBotID := githubWebhookTestConn(GitHubAppCreated, true)
	withoutBotID.botIDStored = false
	// Agent Auth keeps the webhook secret of an App it created.
	withoutSecret := githubWebhookTestConn(GitHubAppCreated, true)
	withoutSecret.webhookSecretStored = false
	for _, tc := range []struct {
		name       string
		connection *githubWebhookAppConnection
		ready      bool
	}{
		{"no app", nil, false},
		{"pending", githubWebhookTestConn(GitHubAppPending, false), false},
		{"created", githubWebhookTestConn(GitHubAppCreated, false), false},
		{"brought without its values", githubWebhookTestBrought(true), false},
		{"without a bot ID", withoutBotID, false},
		{"installed", githubWebhookTestConn(GitHubAppCreated, true), true},
		{"created without a stored secret", withoutSecret, true},
	} {
		status := githubWebhookAppStatus(tc.connection)
		if tc.ready != (status == channelReady) || (!tc.ready && status.state != channelStateNeedsSetup) {
			t.Errorf("%s: got %+v", tc.name, status)
		}
	}
}

func TestGitHubWebhookInstallationStatusNeedsAnInstallationThatIsNotSuspended(t *testing.T) {
	suspended := githubWebhookTestStatus(true)
	suspended.Installations[0].SuspendedAt = strPtr("2026-10-01T00:00:00Z")
	for _, tc := range []struct {
		name   string
		report GitHubSyncOutcome
		want   channelStatus
	}{
		{"installed", githubWebhookTestSynced(githubWebhookTestStatus(true)), channelReady},
		{"suspended", githubWebhookTestSynced(suspended), channelNeedsSetup("The installation of GitHub App acme-triage on acme is suspended, so it receives no events. An owner unsuspends it in the installation's settings on GitHub.")},
		{"not installed", githubWebhookTestSynced(githubWebhookTestStatus(false)), channelNeedsSetup("GitHub App acme-triage is not installed.")},
		{"invalid credentials", GitHubSyncOutcome{Kind: GitHubInvalidCredentials}, channelNeedsSetup("GitHub rejected the GitHub App's stored credentials.")},
	} {
		got, err := githubWebhookInstallationStatus(tc.report)
		if err != nil || got != tc.want {
			t.Errorf("%s: got %+v, %v", tc.name, got, err)
		}
	}
	if _, err := githubWebhookInstallationStatus(githubUnavailable("timeout")); err == nil {
		t.Fatal("a report GitHub could not give is an error")
	}
}

func TestGitHubWebhookAppHeldElsewhereNamesTheAppTheHolderAndHowToMoveIt(t *testing.T) {
	message := githubWebhookAppHeldElsewhere("123456", githubWebhookTestDeployment)
	for _, part := range []string{
		"GitHub App 123456",
		githubWebhookTestDeployment,
		"`mda channels setup github` or `mda deploy` in a terminal",
		"use another GitHub App",
	} {
		if !strings.Contains(message, part) {
			t.Fatalf("missing %q: %s", part, message)
		}
	}
}

func TestGitHubWebhookAnAppWithoutAConnectionCannotUseTheWebhookTransport(t *testing.T) {
	created := githubWebhookTestAppIn(GitHubAppCreated)
	if githubWebhookLacksConnection(created) {
		t.Fatal("the webhook transport's own App")
	}
	moved := created
	moved.ConnectionID = ""
	if !githubWebhookLacksConnection(moved) {
		t.Fatal("an App without a connection")
	}
	pending := AgentAuthApp{
		ID: githubWebhookTestApp, Provider: "github", Source: "manifest", Status: "pending",
		Slug: githubAppSlugs.connection(githubWebhookTestDeployment),
	}
	if githubWebhookLacksConnection(pending) {
		t.Fatal("not created yet")
	}
}

func TestConnectionHasAgentCredentialReadsTheOwnerFilteredConnection(t *testing.T) {
	const agent = "11111111-1111-4111-8111-111111111111"
	stub := sequenceStub(t, cannedResponse{200, fmt.Sprintf(
		`{"id":%q,"slug":"my-tavily-key","credential":{"kind":"secret","credential_id":%q}}`,
		githubWebhookTestConnection, githubWebhookTestConnection,
	)})

	owned, err := stubClient(t, stub).ConnectionHasAgentCredential(context.Background(), githubWebhookTestConnection, agent)

	if err != nil || !owned {
		t.Fatalf("got %t, %v", owned, err)
	}
	query := stub.recorded()[0].Query
	if !strings.Contains(query, "credential_owner_type=agent") || !strings.Contains(query, "credential_owner_id="+agent) {
		t.Fatal(query)
	}
}

func TestAgentGitHubInstallationReadsTheRecordedInstallation(t *testing.T) {
	const credential = "88888888-8888-4888-8888-888888888888"
	const agent = "11111111-1111-4111-8111-111111111111"
	connection := fmt.Sprintf(`{"id":%q,"slug":"mda/github-app/x","credential":{"kind":"oauth2","credential_id":%q}}`, githubWebhookTestConnection, credential)
	for _, tc := range []struct {
		installation string
		want         uint64
		found        bool
	}{
		{`"70905168"`, 70905168, true},
		// The installation recorded as a JSON number.
		{`70905168`, 70905168, true},
		{`null`, 0, false},
		{`"soon"`, 0, false},
	} {
		stub := sequenceStub(t,
			cannedResponse{200, connection},
			cannedResponse{200, fmt.Sprintf(
				`{"credential_id":%q,"kind":"oauth2","installation_id":%s,"oauth2":{"status":"active","token_type":"Bearer","scopes":[]}}`,
				credential, tc.installation,
			)},
		)
		id, found, err := stubClient(t, stub).AgentGitHubInstallation(context.Background(), githubWebhookTestConnection, agent)
		if err != nil || id != tc.want || found != tc.found {
			t.Fatalf("%s: got %d, %t, %v", tc.installation, id, found, err)
		}
		requests := stub.recorded()
		if !strings.Contains(requests[0].Query, "credential_owner_id=11111111") || requests[1].Path != "/v1/agent-auth/credentials/"+credential {
			t.Fatalf("%+v", requests)
		}
	}
}

func TestGitHubAppProviderIDsMatchTheAppID(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, githubWebhookTestProviders})
	ids, err := stubClient(t, stub).GitHubAppProviderIDs(context.Background(), "42")
	if err != nil || !slices.Equal(ids, []string{"p-1"}) {
		t.Fatalf("got %v, %v", ids, err)
	}
}
