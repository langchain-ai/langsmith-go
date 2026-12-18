package mda

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

func TestWebhookURLRequiresHTTPS(t *testing.T) {
	got, err := webhookURL("https://agent.example/", "/channels/github/events")
	if err != nil || got != "https://agent.example/channels/github/events" {
		t.Fatalf("url = %q, err = %v", got, err)
	}
	for _, invalid := range []string{
		"http://agent.example",
		"https://user:pass@agent.example",
		"https://agent.example?x=1",
		"not a url",
	} {
		if _, err := webhookURL(invalid, "/channels/github/events"); err == nil {
			t.Errorf("%s: accepted", invalid)
		}
	}
}

func TestAgentAuthOverridesComeFromDotenvAndNeverBecomeSecrets(t *testing.T) {
	env := fileEnv(
		"MDA_AGENT_AUTH_URL", " http://localhost:1980 ",
		"MDA_AGENT_AUTH_API_KEY", "lsv2_local",
		"MDA_AGENT_AUTH_TENANT_ID", "",
		oauthCallbackEnv, "http://localhost:21980/api/v1/agent-auth/oauth/callback",
		"OPENAI_API_KEY", "sk-test",
	)
	if value, ok := overrideValue("MDA_AGENT_AUTH_URL", env); !ok || value != "http://localhost:1980" {
		t.Fatalf("url = %q, %v", value, ok)
	}
	if value, ok := overrideValue("MDA_AGENT_AUTH_TENANT_ID", env); ok {
		t.Fatalf("tenant = %q", value)
	}

	var names []string
	for _, secret := range secretsFromEnv(env.File) {
		names = append(names, secret.Name)
	}
	if !reflect.DeepEqual(names, []string{"OPENAI_API_KEY"}) {
		t.Fatalf("secrets = %v", names)
	}

	deploy := testClient(t, "http://localhost:1", "http://localhost:1", "")
	_, err := agentAuth(deploy, fileEnv("MDA_AGENT_AUTH_URL", "http://localhost:1980"))
	if err == nil || !strings.Contains(err.Error(), "MDA_AGENT_AUTH_API_KEY") {
		t.Fatalf("err = %v", err)
	}
}

func TestAConfiguredOAuthCallbackIsChecked(t *testing.T) {
	const configured = "http://localhost:21980/api/v1/agent-auth/oauth/callback"
	if got, ok, err := configuredOAuthCallback(configured, true); err != nil || !ok || got != configured {
		t.Fatalf("callback = %q, %v, %v", got, ok, err)
	}
	if _, ok, err := configuredOAuthCallback("", false); err != nil || ok {
		t.Fatalf("unset: %v, %v", ok, err)
	}
	for _, invalid := range []string{"not a url", "ftp://localhost/callback"} {
		if _, _, err := configuredOAuthCallback(invalid, true); err == nil || !strings.Contains(err.Error(), oauthCallbackEnv) {
			t.Errorf("%s: err = %v", invalid, err)
		}
	}
}

func TestPublishedOAuthRedirectURIReadsAgentAuthsClientMetadata(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"client_id":"https://api.smith.example/v1/agent-auth/oauth/client-metadata.json","redirect_uris":["https://api.smith.example/v1/agent-auth/oauth/callback"]}`})
	uri, ok, err := stubClient(t, stub).PublishedOAuthRedirectURI(context.Background())
	if err != nil || !ok || uri != "https://api.smith.example/v1/agent-auth/oauth/callback" {
		t.Fatalf("uri = %q, %v, %v", uri, ok, err)
	}
	if sent := stub.recorded()[0]; sent.Method != "GET" || sent.Path != "/v1/agent-auth/oauth/client-metadata.json" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	// Not published, e.g. for an http:// callback.
	stub = sequenceStub(t, cannedResponse{404, `{}`})
	if _, ok, err := stubClient(t, stub).PublishedOAuthRedirectURI(context.Background()); err != nil || ok {
		t.Fatalf("unpublished: %v, %v", ok, err)
	}
}

func TestOnlyUnpublishedClientMetadataFallsBackToTheDefaultCallback(t *testing.T) {
	deploy := testClient(t, "http://localhost:1", "http://localhost:1", "")
	agentAuthAt := func(url string) *Client {
		override, err := agentAuth(deploy, fileEnv(agentAuthURLEnv, url, agentAuthAPIKeyEnv, "lsv2_local"))
		if err != nil {
			t.Fatal(err)
		}
		return override
	}
	none := fileEnv()

	// Published: used as is.
	stub := sequenceStub(t, cannedResponse{200, `{"redirect_uris":["https://api.smith.example/v1/agent-auth/oauth/callback"]}`})
	if got, err := oauthCallbackURL(context.Background(), agentAuthAt(stub.URL), none); err != nil || got != "https://api.smith.example/v1/agent-auth/oauth/callback" {
		t.Fatalf("published: %q, %v", got, err)
	}

	// Not published (an older Agent Auth): the callback on its API.
	stub = sequenceStub(t, cannedResponse{404, `{}`})
	if got, err := oauthCallbackURL(context.Background(), agentAuthAt(stub.URL), none); err != nil || got != stub.URL+"/v1/agent-auth/oauth/callback" {
		t.Fatalf("unpublished: %q, %v", got, err)
	}

	// Any other failure says nothing about the callback, so it fails.
	for _, status := range []int{500, 401} {
		stub = sequenceStub(t, cannedResponse{status, `{}`})
		if _, err := oauthCallbackURL(context.Background(), agentAuthAt(stub.URL), none); err == nil || !strings.Contains(err.Error(), "OAuth callback") {
			t.Errorf("%d: err = %v", status, err)
		}
	}

	// The override wins without asking Agent Auth.
	const configured = "http://localhost:21980/api/v1/agent-auth/oauth/callback"
	if got, err := oauthCallbackURL(context.Background(), deploy, fileEnv(oauthCallbackEnv, configured)); err != nil || got != configured {
		t.Fatalf("configured: %q, %v", got, err)
	}
}

func TestEnvNoticesNameEveryVariableTheyUsed(t *testing.T) {
	for names, want := range map[string]string{"": "", "A": "A", "A B": "A and B", "A B C": "A, B and C"} {
		if got := joinNames(strings.Fields(names)); got != want {
			t.Errorf("joinNames(%q) = %q", names, got)
		}
	}
	const want = "Using the Slack app from X and Y. LangSmith keeps its credentials, so you can remove X and Y afterwards."
	if got := envAppNotice("Slack app", "LangSmith", []string{"X", "Y"}); got != want {
		t.Fatalf("notice = %q", got)
	}
}

func TestSlugsNameTheDeploymentsAppAndItsSecrets(t *testing.T) {
	slugs := appSlugs{"mda/linear-app/"}
	if got := slugs.connection("d-1"); got != "mda/linear-app/d-1" {
		t.Fatalf("connection = %q", got)
	}
	if got := slugs.secret("d-1", webhookSecretSuffix); got != "mda/linear-app/d-1/webhook-secret" {
		t.Fatalf("secret = %q", got)
	}
	if got, ok := slugs.deploymentOf("mda/linear-app/d-1"); !ok || got != "d-1" {
		t.Fatalf("deploymentOf = %q, %v", got, ok)
	}
	for _, other := range []string{"mda/linear-app/", "mda/linear-app/d-1/webhook-secret", "mda/github-app/d-1"} {
		if got, ok := slugs.deploymentOf(other); ok {
			t.Errorf("deploymentOf(%q) = %q", other, got)
		}
	}
}

// fakeSetupUI records what a setup flow shows and answers its retry question
// from retries.
type fakeSetupUI struct {
	isInteractive bool
	retries       []bool
	log           []string
}

func (u *fakeSetupUI) interactive() bool { return u.isInteractive }

func (u *fakeSetupUI) retryOrSkip(err error) (bool, error) {
	u.log = append(u.log, "retry? "+err.Error())
	retry := u.retries[0]
	u.retries = u.retries[1:]
	return retry, nil
}

func (u *fakeSetupUI) success(message string) error {
	u.log = append(u.log, "success "+message)
	return nil
}

func (u *fakeSetupUI) info(message string) error {
	u.log = append(u.log, "info "+message)
	return nil
}

func (u *fakeSetupUI) warning(message string) error {
	u.log = append(u.log, "warning "+message)
	return nil
}

func TestAFailedStepIsRetriedFromWhatIsFoundThenOrSkipped(t *testing.T) {
	ui := &fakeSetupUI{isInteractive: true, retries: []bool{true}}
	done, ok, err := retryOrSkip(ui, 0, "skipped",
		func(_ *fakeSetupUI, attempt int) (int, error) {
			if attempt == 0 {
				return 0, errors.New("first")
			}
			return attempt, nil
		},
		func(*fakeSetupUI) (int, error) { return 1, nil },
	)
	if err != nil || !ok || done != 1 {
		t.Fatalf("done = %d, %v, %v", done, ok, err)
	}
	if !reflect.DeepEqual(ui.log, []string{"retry? first"}) {
		t.Fatalf("log = %v", ui.log)
	}

	failing := func(*fakeSetupUI, struct{}) (struct{}, error) { return struct{}{}, errors.New("no") }
	same := func(*fakeSetupUI) (struct{}, error) { return struct{}{}, nil }
	skip := &fakeSetupUI{isInteractive: true, retries: []bool{false}}
	if _, ok, err := retryOrSkip(skip, struct{}{}, "skipped", failing, same); err != nil || ok {
		t.Fatalf("skip: %v, %v", ok, err)
	}
	if !reflect.DeepEqual(skip.log, []string{"retry? no", "warning skipped"}) {
		t.Fatalf("log = %v", skip.log)
	}

	// Cancelling a step skips the channel without asking.
	cancelled := &fakeSetupUI{isInteractive: true}
	_, ok, err = retryOrSkip(cancelled, struct{}{}, "skipped",
		func(*fakeSetupUI, struct{}) (struct{}, error) { return struct{}{}, errCancelled }, same)
	if err != nil || ok || !reflect.DeepEqual(cancelled.log, []string{"warning skipped"}) {
		t.Fatalf("cancelled: %v, %v, %v", ok, err, cancelled.log)
	}

	// Without a terminal, the error ends the deploy.
	unattended := &fakeSetupUI{}
	if _, _, err := retryOrSkip(unattended, struct{}{}, "skipped", failing, same); err == nil || err.Error() != "no" {
		t.Fatalf("unattended: %v", err)
	}
	if len(unattended.log) != 0 {
		t.Fatalf("log = %v", unattended.log)
	}
}

func testChannelManifest(name string) map[string]any {
	return map[string]any{
		"name":           name,
		"provider":       "slack",
		"eventsPath":     "/channels/" + name + "/events",
		"providerConfig": map[string]any{},
	}
}

func TestAppChannelManifestChecksWhatEveryAppChannelShares(t *testing.T) {
	type config struct {
		Mode string `json:"mode"`
	}
	with := func(change func(map[string]any)) ChannelRequirements {
		manifest := testChannelManifest("slack")
		change(manifest)
		return ChannelRequirements{"slack": manifest, "other": map[string]any{"provider": "github"}}
	}
	manifest, err := appChannelManifest[config](with(func(m map[string]any) {
		m["autoReply"] = true
		m["providerConfig"] = map[string]any{"mode": "all"}
		m["userConnections"] = []any{"a"}
	}), "slack", "Slack")
	if err != nil || manifest == nil || manifest.name != "slack" || !manifest.autoReply ||
		manifest.eventsPath != "/channels/slack/events" || manifest.providerConfig.Mode != "all" {
		t.Fatalf("manifest = %+v, err = %v", manifest, err)
	}
	if none, err := appChannelManifest[config](ChannelRequirements{}, "slack", "Slack"); err != nil || none != nil {
		t.Fatalf("none = %+v, err = %v", none, err)
	}
	for want, change := range map[string]func(map[string]any){
		"Slack channel configuration is invalid.: unknown field `extra`":                        func(m map[string]any) { m["extra"] = 1 },
		"Slack channel configuration is invalid.: missing field `eventsPath`":                   func(m map[string]any) { delete(m, "eventsPath") },
		"Channel name must match its manifest key.":                                             func(m map[string]any) { m["name"] = "support" },
		"Slack channels receive events directly and must not set a transport.":                  func(m map[string]any) { m["transport"] = "trigger_server" },
		"Slack channel configuration must not declare requiredPermissions or requiredEnv.":      func(m map[string]any) { m["requiredEnv"] = []any{"X"} },
		"Slack channel events path must be an absolute path on the Agent Server.":               func(m map[string]any) { m["eventsPath"] = "https://x.example/events" },
		"Slack channel configuration is invalid.: providerConfig: json: unknown field \"more\"": func(m map[string]any) { m["providerConfig"] = map[string]any{"more": 1} },
	} {
		if _, err := appChannelManifest[config](with(change), "slack", "Slack"); err == nil || err.Error() != want {
			t.Errorf("err = %v, want %s", err, want)
		}
	}
	two := ChannelRequirements{"support": testChannelManifest("support"), "slack": testChannelManifest("slack")}
	if _, err := appChannelManifest[any](two, "slack", "Slack"); err == nil || err.Error() != "An agent can have only one Slack channel (found: slack, support)." {
		t.Fatalf("err = %v", err)
	}
}

func TestRefusedWordsOnlyAgentAuthsConflict(t *testing.T) {
	word := func(detail string) string { return "refused: " + detail }
	conflict := refused(hostbackend.NewAPIError(409, []byte(`{"detail":"taken"}`)), word)
	if conflict.Error() != "refused: taken" {
		t.Fatalf("conflict = %v", conflict)
	}
	other := hostbackend.NewAPIError(500, []byte(`{"detail":"down"}`))
	if got := refused(other, word); got != other {
		t.Fatalf("other = %v", got)
	}
}

func TestWaitEndsWhenTheTimeElapses(t *testing.T) {
	if tick := wait(context.Background(), time.Millisecond); tick != waitElapsed {
		t.Fatalf("tick = %v", tick)
	}
	stopped, cancel := context.WithCancel(context.Background())
	cancel()
	if tick := wait(stopped, time.Minute); tick != waitInterrupted {
		t.Fatalf("tick = %v", tick)
	}
}

func TestAskRetryOrSkipTreatsAClosedPromptAsSkip(t *testing.T) {
	for answer, want := range map[string]bool{"\n": true, "1\n": true, "2\n": false, "": false} {
		var shown strings.Builder
		term := &Terminal{Stdin: strings.NewReader(answer), Stderr: &shown}
		retry, err := askRetryOrSkip(term, "Slack app setup", "Slack", errors.New("boom"))
		if err != nil || retry != want {
			t.Errorf("%q: retry = %v, err = %v", answer, retry, err)
		}
		if !strings.Contains(shown.String(), "Slack app setup did not finish: boom") ||
			!strings.Contains(shown.String(), "2. Continue without the Slack channel (set it up on the next deploy)") {
			t.Errorf("shown = %q", shown.String())
		}
	}
}
