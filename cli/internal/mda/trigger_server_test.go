package mda

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func testSlackChannelApp() SlackChannelApp {
	return SlackChannelApp{
		Name:            "Managed Deep Agent",
		Description:     "Managed Deep Agent channel",
		Image:           "data:image/png;base64,aW1hZ2U=",
		BackgroundColor: "#09090f",
	}
}

func TestSlackManifestRequestsTheServerManifestWithAuth(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"display_information":{"name":"Support Bot"}}`})
	manifest, err := testClient(t, "https://host.invalid", stub.URL, "tenant-id").SlackAppManifest(context.Background(),
		SlackChannelApp{Name: "Support Bot", Description: "Helpful & safe", BackgroundColor: "#09090f"},
		SlackChannelOptions{TriggerOnAllMessages: true})
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := slackManifestAt(manifest, "display_information", "name"); name != "Support Bot" {
		t.Fatalf("manifest = %#v", manifest)
	}
	sent := stub.recorded()[0]
	query, _ := url.ParseQuery(sent.Query)
	if sent.Method != "GET" || sent.Path != "/v1/triggers/slack-custom-app/manifest" {
		t.Fatalf("sent %s %s", sent.Method, sent.Path)
	}
	if query.Get("description") != "Helpful & safe" || query.Get("trigger_on_all_messages") != "true" {
		t.Fatalf("query = %s", sent.Query)
	}
	if sent.Header.Get("X-Api-Key") != "lsv2_pt_secret" || sent.Header.Get("X-Tenant-Id") != "tenant-id" {
		t.Fatalf("headers = %v", sent.Header)
	}
}

func TestSlackManifestDoesNotEchoAnErrorBody(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{500, "private response"})
	_, err := stubClient(t, stub).SlackAppManifest(context.Background(), testSlackChannelApp(), SlackChannelOptions{})
	if err == nil || err.Error() != "Slack manifest request failed (HTTP 500)." {
		t.Fatalf("err = %v", err)
	}
}

func TestSlackAppManifestAsksForTheChannelsApp(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"display_information":{"name":"Support"}}`})
	options := SlackChannelOptions{TriggerMode: SlackTriggerThread, ForwardedEvents: []string{"message_changed", "reaction_added"}}
	if _, err := stubClient(t, stub).SlackAppManifest(context.Background(), testSlackChannelApp(), options); err != nil {
		t.Fatal(err)
	}
	sent := stub.recorded()[0]
	if sent.Path != "/v1/triggers/slack-custom-app/manifest" {
		t.Fatalf("path = %s", sent.Path)
	}
	for _, want := range []string{
		"name=Managed+Deep+Agent",
		"trigger_on_all_messages=false",
		"trigger_mode=thread",
		"forwarded_events=message_changed&forwarded_events=reaction_added",
	} {
		if !strings.Contains(sent.Query, want) {
			t.Errorf("query %q lacks %q", sent.Query, want)
		}
	}
}

func TestSlackManagerNamesTheAuthorizedWorkspace(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"authorized":true,"team_id":"T1","team_name":"Acme"}`})
	manager, err := testClient(t, "https://host.invalid", stub.URL, "tenant-id").SlackManager(context.Background())
	if err != nil || !reflect.DeepEqual(manager, &SlackManager{State: SlackManagerAuthorized, TeamName: "Acme"}) {
		t.Fatalf("manager = %+v, err = %v", manager, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "GET" || sent.Path != "/v1/triggers/slack-custom-app/manager" || sent.Query != "" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
	if sent.Header.Get("X-Tenant-Id") != "tenant-id" {
		t.Fatalf("headers = %v", sent.Header)
	}
}

func TestSlackManagerReadsEveryAnswer(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		want   *SlackManager
	}{
		{200, `{"authorized":false}`, &SlackManager{State: SlackManagerNotAuthorized}},
		{200, `{"authorized":true,"team_id":"T1","team_name":"\u001b[31m"}`, &SlackManager{State: SlackManagerAuthorized, TeamName: "T1"}},
		{200, `{"authorized":true}`, &SlackManager{State: SlackManagerAuthorized, TeamName: "your Slack workspace"}},
		{503, `{"detail":"not configured"}`, &SlackManager{State: SlackManagerUnavailable}},
		{404, `{}`, nil},
	} {
		stub := sequenceStub(t, cannedResponse{tc.status, tc.body})
		manager, err := stubClient(t, stub).SlackManager(context.Background())
		if err != nil || !reflect.DeepEqual(manager, tc.want) {
			t.Errorf("%d %s: manager = %+v, err = %v", tc.status, tc.body, manager, err)
		}
	}
	stub := sequenceStub(t, cannedResponse{500, "private response"})
	if _, err := stubClient(t, stub).SlackManager(context.Background()); err == nil || err.Error() != "Slack app management lookup failed (HTTP 500)." {
		t.Fatalf("err = %v", err)
	}
}

func TestSlackTypesSerializeAsTriggerServerReadsThem(t *testing.T) {
	setup := SlackChannelSetup{App: testSlackChannelApp(), CustomerApp: &SlackCustomerApp{BotToken: "xoxb-secret", SigningSecret: "sign"}}
	encoded, err := marshalJSON(setup)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"app":{"name":"Managed Deep Agent","description":"Managed Deep Agent channel","image":"data:image/png;base64,aW1hZ2U=","background_color":"#09090f"},` +
		`"options":{"triggerOnAllMessages":false,"allowBotTriggers":false,"forwardedEvents":[]},` +
		`"customer_app":{"bot_token":"xoxb-secret","signing_secret":"sign"}}`
	if string(encoded) != want {
		t.Fatalf("encoded = %s", encoded)
	}
}

// testTriggerKey is the API key testCredentials sends.
const testTriggerKey = "lsv2_pt_secret"

const testActiveSetupResponse = `{"status":"active","channel_id":"a6190f67-865d-4705-8171-35c90e64c730","source_registration_id":"f4cde312-d221-44a7-8417-00f13d3b868a","authorization_url":null,"message":null}`

const testSetupRequestJSON = `{
	"provider": "slack",
	"target": {
		"deployment_id": "deployment-id",
		"endpoint_url": "https://agent.example/v1/channels/slack/events",
		"channel_name": "slack",
		"agent_id": "assistant-id"
	},
	"slack": {
		"app": {
			"name": "Managed Deep Agent",
			"description": "Managed Deep Agent channel",
			"image": "data:image/png;base64,aW1hZ2U=",
			"background_color": "#09090f"
		},
		"options": {
			"triggerOnAllMessages": false,
			"allowBotTriggers": false
		}
	}
}`

func testSetupRequest(t *testing.T) *ChannelSetupRequest {
	t.Helper()
	var request ChannelSetupRequest
	if err := decodeStrictJSON([]byte(testSetupRequestJSON), &request); err != nil {
		t.Fatal(err)
	}
	return &request
}

func testCustomerSetupRequest(t *testing.T, botToken, signingSecret string) *ChannelSetupRequest {
	t.Helper()
	request := testSetupRequest(t)
	request.Slack.CustomerApp = &SlackCustomerApp{BotToken: botToken, SigningSecret: signingSecret}
	return request
}

func decodedJSON(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("%v in %s", err, text)
	}
	return value
}

// setupError is the error of a setup request Trigger Server answers with
// status and body.
func setupError(t *testing.T, request *ChannelSetupRequest, status int, body string) error {
	t.Helper()
	stub := sequenceStub(t, cannedResponse{status, body})
	_, err := stubClient(t, stub).SetupTriggerChannel(context.Background(), request)
	if err == nil {
		t.Fatalf("HTTP %d: setup succeeded", status)
	}
	return err
}

func TestSetupRequestsRefuseUnknownFields(t *testing.T) {
	for _, body := range []string{
		`{"provider":"slack","extra":1}`,
		`{"target":{"deployment_id":"d","extra":1}}`,
		`{"slack":{"app":{"name":"n","extra":1}}}`,
		`{"slack":{"options":{"triggerOnAllMessages":false,"extra":1}}}`,
		`{"slack":{"customer_app":{"bot_token":"t","extra":1}}}`,
	} {
		var request ChannelSetupRequest
		if err := decodeStrictJSON([]byte(body), &request); err == nil {
			t.Errorf("%s decoded", body)
		}
	}
}

func TestSetupChannelPostsExactPathBodyAndAuthHeaders(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, testActiveSetupResponse})
	response, err := testClient(t, "https://host.invalid", stub.URL, "tenant-id").SetupTriggerChannel(context.Background(), testSetupRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != ChannelSetupActive || response.ChannelID == nil || *response.ChannelID != "a6190f67-865d-4705-8171-35c90e64c730" || response.Message != nil {
		t.Fatalf("response = %+v", response)
	}
	sent := stub.recorded()[0]
	if sent.Method != "POST" || sent.Path != "/v1/channels" || sent.Query != "" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
	if sent.Header.Get("X-Api-Key") != testTriggerKey || sent.Header.Get("X-Tenant-Id") != "tenant-id" {
		t.Fatalf("headers = %v", sent.Header)
	}
	const want = `{"provider":"slack","target":{"deployment_id":"deployment-id","endpoint_url":"https://agent.example/v1/channels/slack/events","channel_name":"slack","agent_id":"assistant-id"},` +
		`"slack":{"app":{"name":"Managed Deep Agent","description":"Managed Deep Agent channel","image":"data:image/png;base64,aW1hZ2U=","background_color":"#09090f"},` +
		`"options":{"triggerOnAllMessages":false,"allowBotTriggers":false,"forwardedEvents":[]}}}`
	if sent.Body != want {
		t.Fatalf("body = %s", sent.Body)
	}
}

func TestSetupChannelUsesTheClientPlatformBase(t *testing.T) {
	for _, tc := range []struct {
		name, hostSuffix, platformSuffix, want string
	}{
		{"platform base", "", "", "/v1/channels"},
		{"self-hosted public API prefix", "/api-host", "", "/api/v1/channels"},
		{"self-hosted frontend base path", "/langsmith/api-host", "/langsmith", "/langsmith/api/v1/channels"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := sequenceStub(t, cannedResponse{200, testActiveSetupResponse})
			host := "https://host.invalid"
			if tc.hostSuffix != "" {
				host = stub.URL + tc.hostSuffix
			}
			if _, err := testClient(t, host, stub.URL+tc.platformSuffix, "").SetupTriggerChannel(context.Background(), testSetupRequest(t)); err != nil {
				t.Fatal(err)
			}
			if sent := stub.recorded()[0]; sent.Method != "POST" || sent.Path != tc.want {
				t.Fatalf("sent %s %s", sent.Method, sent.Path)
			}
		})
	}
}

func TestSetupChannelRefusesAnInvalidResponse(t *testing.T) {
	for _, body := range []string{
		``,
		`not json`,
		`{}`,
		`{"status":"unknown"}`,
		`{"status":null}`,
		`{"status":"active","extra":true}`,
		`{"status":"active","channel_id":7}`,
		`{"status":"active"} trailing`,
	} {
		stub := sequenceStub(t, cannedResponse{200, body})
		_, err := stubClient(t, stub).SetupTriggerChannel(context.Background(), testSetupRequest(t))
		if err == nil || err.Error() != "Channel setup returned an invalid response." {
			t.Errorf("%q: err = %v", body, err)
		}
	}
}

func TestSetupChannelRedactsTheSentAPIKeyFromResponseFields(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"status":"authorization_required","channel_id":null,"source_registration_id":null,` +
		`"authorization_url":"https://trigger.example/authorize?state=` + testTriggerKey + `","message":"Trigger echoed ` + testTriggerKey + ` in its response"}`})
	response, err := stubClient(t, stub).SetupTriggerChannel(context.Background(), testSetupRequest(t))
	if err != nil {
		t.Fatal(err)
	}
	if response.Message == nil || *response.Message != "Trigger echoed [REDACTED] in its response" {
		t.Fatalf("message = %v", response.Message)
	}
	if response.AuthorizationURL != nil {
		t.Fatalf("authorization URL = %s", *response.AuthorizationURL)
	}
}

func TestRedactCredentialCoversWhatTheClientWasBuiltWith(t *testing.T) {
	isolateLangSmith(t)
	build := func(options client.Options) *Client {
		c, err := NewClient("https://host.invalid", "https://platform.invalid", Credentials{Options: options}, "")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	for _, tc := range []struct {
		name    string
		options client.Options
		want    string
	}{
		{"API key", client.Options{APIKey: "key-value"}, "[REDACTED] token-value"},
		{"OAuth access token", client.Options{OAuthAccessToken: "token-value"}, "key-value [REDACTED]"},
		{"profile with both", client.Options{ProfileName: "default", APIKey: "key-value", OAuthAccessToken: "token-value"}, "[REDACTED] [REDACTED]"},
		// The SDK holds and refreshes this profile's token; none is known here.
		{"profile alone", client.Options{ProfileName: "default"}, "key-value token-value"},
	} {
		if got := build(tc.options).redactCredential("key-value token-value"); got != tc.want {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestTriggerRequestsDoNotFollowRedirects(t *testing.T) {
	destination := sequenceStub(t)
	redirect := func(t *testing.T) *Client {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", destination.URL+"/captured")
			w.WriteHeader(http.StatusFound)
			_, _ = io.WriteString(w, "redirect-body-secret")
		}))
		t.Cleanup(server.Close)
		return testClient(t, server.URL, server.URL, "")
	}

	_, err := redirect(t).SetupTriggerChannel(context.Background(), testSetupRequest(t))
	if err == nil || err.Error() != "Channel setup failed (HTTP 302)." {
		t.Fatalf("setup err = %v", err)
	}
	_, err = redirect(t).TriggerChannels(context.Background(), "deployment-id")
	if err == nil || err.Error() != "Channel listing failed (HTTP 302)." {
		t.Fatalf("listing err = %v", err)
	}
	if contacted := destination.recorded(); len(contacted) != 0 {
		t.Fatalf("redirect destination was contacted: %+v", contacted)
	}
}

func TestSetupChannelNonSuccessErrorIsolatedFromCredentialsAndResponse(t *testing.T) {
	err := setupError(t, testSetupRequest(t), 401, "remote-response-secret")
	if err.Error() != "Channel setup failed (HTTP 401)." {
		t.Fatalf("err = %v", err)
	}
}

func TestCustomerSetupNeverEchoesResponseTextOrCredentials(t *testing.T) {
	const secrets = `{"detail":"test-bot-token signing-private"}`
	for _, tc := range []struct {
		status int
		body   string
		want   string
	}{
		{400, secrets, "Channel setup failed (HTTP 400). Check the Slack app's bot token and signing secret."},
		{422, secrets, "Channel setup failed (HTTP 422). Check the Slack app's bot token and signing secret."},
		{400, `{"detail":"endpoint_url is not allowed"}`, "Channel setup failed (HTTP 400): endpoint_url is not allowed. LangSmith refused this Agent Server's URL as the Slack events endpoint before checking the Slack app's credentials."},
		// An outage does not blame the credentials.
		{503, secrets, "Channel setup failed (HTTP 503)."},
		{409, secrets, "Slack channel setup conflicts with the existing registration. Check the app setup, or delete and recreate the channel."},
		{401, secrets, "Channel setup failed (HTTP 401)."},
	} {
		err := setupError(t, testCustomerSetupRequest(t, "test-bot-token", "signing-private"), tc.status, tc.body)
		if err.Error() != tc.want {
			t.Errorf("HTTP %d %s: err = %v", tc.status, tc.body, err)
		}
	}
}

func TestAFailedSetupIsCategorizedByItsStatus(t *testing.T) {
	for _, tc := range []struct {
		status   int
		customer bool
		want     int
	}{
		{401, false, exitcode.Auth},
		{403, false, exitcode.Auth},
		{409, false, exitcode.Conflict},
		// The user's app, not a platform failure.
		{422, true, exitcode.Input},
		{409, true, exitcode.Input},
		{401, true, exitcode.Auth},
		{503, false, exitcode.Unavailable},
		{503, true, exitcode.Unavailable},
		{429, false, exitcode.RateLimited},
	} {
		request := testSetupRequest(t)
		if tc.customer {
			request = testCustomerSetupRequest(t, "test-bot-token", "signing-private")
		}
		err := setupError(t, request, tc.status, "{}")
		if got := exitcode.For(err); got != tc.want {
			t.Errorf("HTTP %d customer=%v: exit code %d, want %d", tc.status, tc.customer, got, tc.want)
		}
		// Only a busy server is left for the caller to ask again.
		if got, want := isTransientSetupError(err), tc.status == 503 || tc.status == 429; got != want {
			t.Errorf("HTTP %d customer=%v: transient = %v", tc.status, tc.customer, got)
		}
	}
	refused := setupError(t, testCustomerSetupRequest(t, "test-bot-token", "signing-private"), 400, `{"detail":"endpoint_url is not allowed"}`)
	if exitcode.For(refused) != exitcode.Unavailable || isTransientSetupError(refused) {
		t.Errorf("refused endpoint URL: exit code %d, transient %v", exitcode.For(refused), isTransientSetupError(refused))
	}
}

func TestASetupRequestThatGetsNoAnswerIsTransient(t *testing.T) {
	stub := sequenceStub(t)
	c := stubClient(t, stub)
	stub.Close()
	_, err := c.SetupTriggerChannel(context.Background(), testSetupRequest(t))
	if err == nil || !isTransientSetupError(err) || !strings.HasPrefix(err.Error(), "Channel setup request failed.: ") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), testTriggerKey) {
		t.Fatalf("err names the key: %v", err)
	}
	if exitcode.For(err) != exitcode.Unavailable {
		t.Fatalf("exit code = %d", exitcode.For(err))
	}
}

func TestAFailedChannelListingIsCategorizedByItsStatus(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{401, "{}"})
	_, err := stubClient(t, stub).TriggerChannels(context.Background(), "deployment-id")
	if err == nil || err.Error() != "Channel listing failed (HTTP 401)." {
		t.Fatalf("err = %v", err)
	}
	if exitcode.For(err) != exitcode.Auth {
		t.Fatalf("exit code = %d", exitcode.For(err))
	}
}

func TestSetupChannelErrorShowsOnlySafeDetailAndRemedy(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"detail", 502, `{"detail":"Unable to update the existing Slack app"}`,
			"Channel setup failed (HTTP 502): Unable to update the existing Slack app."},
		{"remedy", 403, `{"type":"https://docs.langchain.com/errors/channel-setup","title":"Forbidden","status":403,"detail":"Slack did not allow this user to update the app.","remedy":"Ask a Slack admin to add you as an app collaborator."}`,
			"Channel setup failed (HTTP 403): Slack did not allow this user to update the app. Ask a Slack admin to add you as an app collaborator."},
		{"validation details", 422, `{"detail":[{"type":"string_too_long","loc":["body","slack","app","description"],"msg":"String should have at most 139 characters","input":"` + testTriggerKey + `"}]}`,
			"Channel setup failed (HTTP 422): Invalid value for 'slack.app.description': String should have at most 139 characters."},
		{"redacted key", 409, `{"detail":"Key ` + testTriggerKey + ` cannot own this channel.","remedy":"Rotate ` + testTriggerKey + `."}`,
			"Channel setup failed (HTTP 409): Key [REDACTED] cannot own this channel. Rotate [REDACTED]."},
		{"unsafe detail", 502, `{"detail":"Slack failed\u001b[2J","remedy":"Retry."}`,
			"Channel setup failed (HTTP 502)."},
		{"oversized remedy", 502, `{"detail":"Slack failed.","remedy":"` + strings.Repeat("x", 513) + `"}`,
			"Channel setup failed (HTTP 502): Slack failed."},
	} {
		err := setupError(t, testSetupRequest(t), tc.status, tc.body)
		if err.Error() != tc.want {
			t.Errorf("%s: err = %v", tc.name, err)
		}
		if strings.Contains(err.Error(), testTriggerKey) {
			t.Errorf("%s: err names the key", tc.name)
		}
	}
}

func TestCustomerAppCredentialsAreSentButNeverPrinted(t *testing.T) {
	payload := testCustomerSetupRequest(t, "xoxb-secret", "signing-secret")
	encoded, err := marshalJSON(payload)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"customer_app":{"bot_token":"xoxb-secret","signing_secret":"signing-secret"}`) {
		t.Fatalf("encoded = %s", encoded)
	}
	for _, printed := range []string{fmt.Sprintf("%v", payload), fmt.Sprintf("%+v", *payload), fmt.Sprintf("%#v", payload.Slack)} {
		if strings.Contains(printed, "xoxb-secret") || strings.Contains(printed, "signing-secret") {
			t.Fatalf("printed = %s", printed)
		}
	}
	managed, err := marshalJSON(testSetupRequest(t))
	if err != nil || strings.Contains(string(managed), "customer_app") {
		t.Fatalf("managed = %s, err = %v", managed, err)
	}
}

func TestFailedCustomerSetupNeverEchoesTheCredentials(t *testing.T) {
	err := setupError(t, testCustomerSetupRequest(t, "xoxb-secret", "signing-secret"), 400, `{"detail":"Token xoxb-secret is invalid"}`)
	if strings.Contains(err.Error(), "xoxb-secret") || strings.Contains(err.Error(), "is invalid") {
		t.Fatalf("err = %v", err)
	}
}

const testSlackAppHolder = "b809e66e-0000-4000-8000-000000000002"

func TestASlackAppAnotherDeploymentUsesIsATypedError(t *testing.T) {
	err := setupError(t, testCustomerSetupRequest(t, "xoxb-secret", "signing-secret"), 409,
		`{"detail":{"message":"This Slack app is connected to deployment `+testSlackAppHolder+`","code":"slack_app_in_use","deployment_id":"`+testSlackAppHolder+`","channel_name":"slack"}}`)
	var inUse *SlackAppInUse
	if !errors.As(err, &inUse) || inUse.DeploymentID != testSlackAppHolder {
		t.Fatalf("err = %#v", err)
	}
	if err.Error() != "Slack app is connected to Agent Server "+testSlackAppHolder+"." {
		t.Fatalf("err = %v", err)
	}
}

func TestSlackAppInUseNeedsAConflictWithADeploymentID(t *testing.T) {
	body := func(deploymentID string) string {
		encoded, _ := json.Marshal(map[string]any{"detail": map[string]any{"code": "slack_app_in_use", "deployment_id": deploymentID}})
		return string(encoded)
	}
	if inUse, ok := slackAppInUse(409, body(testSlackAppHolder)); !ok || inUse.DeploymentID != testSlackAppHolder {
		t.Errorf("conflict = %+v, %v", inUse, ok)
	}
	for name, got := range map[string]func() (*SlackAppInUse, bool){
		"bad request": func() (*SlackAppInUse, bool) { return slackAppInUse(400, body(testSlackAppHolder)) },
		"unsafe ID":   func() (*SlackAppInUse, bool) { return slackAppInUse(409, body("\x1b[2J")) },
		"string detail": func() (*SlackAppInUse, bool) {
			return slackAppInUse(409, `{"detail":"This Slack app is already in use"}`)
		},
		"other code": func() (*SlackAppInUse, bool) {
			return slackAppInUse(409, `{"detail":{"code":"other","deployment_id":"`+testSlackAppHolder+`"}}`)
		},
	} {
		if inUse, ok := got(); ok {
			t.Errorf("%s: %+v", name, inUse)
		}
	}
}

func TestAMoveNamesTheDeploymentItReleases(t *testing.T) {
	app := SlackCustomerApp{BotToken: "xoxb-secret", SigningSecret: "signing-secret", MoveFromDeployment: "holder-id"}
	encoded, err := marshalJSON(app)
	if err != nil || !strings.Contains(string(encoded), `"move_from_deployment":"holder-id"`) {
		t.Fatalf("encoded = %s, err = %v", encoded, err)
	}
	if printed := fmt.Sprintf("%v", app); strings.Contains(printed, "xoxb-secret") {
		t.Fatalf("printed = %s", printed)
	}
}

func TestAgentTriggersListsTheAgentsRegistrations(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"items":[{"template_id":"t"}],"next_cursor":null}`})
	triggers, ok, err := stubClient(t, stub).AgentTriggers(context.Background(), "a1")
	if err != nil || !ok || !reflect.DeepEqual(triggers, []any{map[string]any{"template_id": "t"}}) {
		t.Fatalf("triggers = %#v, ok = %v, err = %v", triggers, ok, err)
	}
	sent := stub.recorded()
	if len(sent) != 1 || sent[0].Method != "GET" || sent[0].Path != "/v1/triggers/list" || sent[0].Query != "agent_id=a1&page_size=100" {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestAgentTriggersFollowsCursorsUntilOneRepeats(t *testing.T) {
	stub := sequenceStub(t,
		cannedResponse{200, `{"items":[{"id":"1"}],"next_cursor":"c1"}`},
		cannedResponse{200, `{"items":[{"id":"2"}],"next_cursor":"c1"}`},
	)
	triggers, ok, err := stubClient(t, stub).AgentTriggers(context.Background(), "a1")
	if err != nil || !ok || len(triggers) != 2 {
		t.Fatalf("triggers = %#v, ok = %v, err = %v", triggers, ok, err)
	}
	sent := stub.recorded()
	// Client writes a query's parameters sorted by name.
	if len(sent) != 2 || sent[1].Query != "agent_id=a1&cursor=c1&page_size=100" {
		t.Fatalf("sent = %+v", sent)
	}
}

func TestAgentTriggersIsNoneWithoutTriggerServer(t *testing.T) {
	for _, status := range []int{404, 403} {
		stub := sequenceStub(t, cannedResponse{status, ""})
		triggers, ok, err := stubClient(t, stub).AgentTriggers(context.Background(), "a1")
		if err != nil || ok || triggers != nil {
			t.Errorf("HTTP %d: triggers = %#v, ok = %v, err = %v", status, triggers, ok, err)
		}
	}
	for body, want := range map[string]string{
		`not json`:     "Trigger listing returned invalid JSON.",
		`{"items":{}}`: "Trigger listing response has no items array",
	} {
		stub := sequenceStub(t, cannedResponse{200, body})
		if _, _, err := stubClient(t, stub).AgentTriggers(context.Background(), "a1"); err == nil || err.Error() != want {
			t.Errorf("%s: err = %v", body, err)
		}
	}
	stub := sequenceStub(t, cannedResponse{500, "private response"})
	if _, _, err := stubClient(t, stub).AgentTriggers(context.Background(), "a1"); err == nil || err.Error() != "Trigger listing failed (HTTP 500)." {
		t.Fatalf("err = %v", err)
	}
}

func TestTriggerChannelsListsTheDeploymentsChannels(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{200, `{"channels":[{
		"channel_id":"a6190f67-865d-4705-8171-35c90e64c730",
		"deployment_id":"deployment-id",
		"provider":"slack",
		"channel_name":"support",
		"assistant_id":"agent",
		"endpoint_url":"https://agent.example/v1/channels/support/events",
		"status":"active",
		"created_at":"2026-10-21T00:00:00Z",
		"updated_at":"2026-10-21T00:00:00Z"
	},{"provider":"slack","channel_name":"older"}]}`})
	channels, err := stubClient(t, stub).TriggerChannels(context.Background(), "deployment-id")
	if err != nil || len(channels) != 2 {
		t.Fatalf("channels = %+v, err = %v", channels, err)
	}
	sent := stub.recorded()[0]
	if sent.Method != "GET" || sent.Path != "/v1/channels" || sent.Query != "deployment_id=deployment-id" {
		t.Fatalf("sent %s %s?%s", sent.Method, sent.Path, sent.Query)
	}
	first := channels[0]
	if first.Provider != "slack" || first.ChannelName != "support" || first.Status == nil || *first.Status != "active" {
		t.Fatalf("channel = %+v", first)
	}
	if channels[1].Status != nil {
		t.Fatalf("older channel status = %s", *channels[1].Status)
	}
	for _, body := range []string{`not json`, `{}`, `{"channels":[{"provider":"slack"}]}`} {
		stub := sequenceStub(t, cannedResponse{200, body})
		if _, err := stubClient(t, stub).TriggerChannels(context.Background(), "d"); err == nil || err.Error() != "Channel listing returned an invalid response." {
			t.Errorf("%s: err = %v", body, err)
		}
	}
}
