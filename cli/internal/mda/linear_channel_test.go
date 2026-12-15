package mda

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// testLinearChannel is the channel channels.linear(...) emits with sessions on
// or off, on transport when it names one.
func testLinearChannel(t *testing.T, sessions bool, transport string) *linearChannel {
	t.Helper()
	config := linearTestProviderConfig(sessions)
	if transport != "" {
		config["transport"] = transport
	}
	return mustPrepareLinearChannel(t, map[string]any{
		"name":           "linear",
		"provider":       "linear",
		"autoReply":      true,
		"eventsPath":     "/channels/linear/events",
		"providerConfig": config,
	}, "triage-agent")
}

func testLinearCredentials() linearAppCredentials {
	return linearAppCredentials{clientID: "client-1", clientSecret: "secret-1", webhookSecret: "lin_wh_signing"}
}

// linearManifestOf is the app manifest a create-app URL carries.
func linearManifestOf(t *testing.T, createURL string) map[string]any {
	t.Helper()
	parsed, err := url.Parse(createURL)
	if err != nil {
		t.Fatal(err)
	}
	var manifest map[string]any
	if err := json.Unmarshal([]byte(parsed.Query().Get("manifest")), &manifest); err != nil {
		t.Fatalf("manifest of %s: %v", createURL, err)
	}
	return manifest
}

func linearManifestSection(manifest map[string]any, name string) map[string]any {
	section, _ := manifest[name].(map[string]any)
	return section
}

// linearCalls records what a fake setup environment was asked to do.
type linearCalls struct{ calls []string }

func (c *linearCalls) record(format string, args ...any) {
	c.calls = append(c.calls, fmt.Sprintf(format, args...))
}

// called is the calls that start with prefix, in order.
func (c *linearCalls) called(prefix string) []string {
	found := []string{}
	for _, call := range c.calls {
		if strings.HasPrefix(call, prefix) {
			found = append(found, call)
		}
	}
	return found
}

// position is the index of the first call that starts with prefix.
func (c *linearCalls) position(t *testing.T, prefix string) int {
	t.Helper()
	for index, call := range c.calls {
		if strings.HasPrefix(call, prefix) {
			return index
		}
	}
	t.Fatalf("no %s in %q", prefix, c.calls)
	return -1
}

// lastPosition is the index of the last call that starts with prefix.
func (c *linearCalls) lastPosition(t *testing.T, prefix string) int {
	t.Helper()
	for index := len(c.calls) - 1; index >= 0; index-- {
		if strings.HasPrefix(c.calls[index], prefix) {
			return index
		}
	}
	t.Fatalf("no %s in %q", prefix, c.calls)
	return -1
}

// expectCalls fails unless exactly count calls start with prefix.
func (c *linearCalls) expectCalls(t *testing.T, prefix string, count int) {
	t.Helper()
	if got := c.called(prefix); len(got) != count {
		t.Fatalf("%d calls of %q, want %d: %q", len(got), prefix, count, c.calls)
	}
}

// linearPop takes the next queued answer, or fallback once they run out.
func linearPop[T any](queue *[]T, fallback T) T {
	if len(*queue) == 0 {
		return fallback
	}
	next := (*queue)[0]
	*queue = (*queue)[1:]
	return next
}

func linearForbidden() error {
	return fmt.Errorf("failed to delete the connection: %w", &APIError{Status: http.StatusForbidden, Detail: "missing permission workspaces:manage"})
}

// linearOfflineClient is a client no request of which can succeed.
func linearOfflineClient(t *testing.T) *Client {
	t.Helper()
	return testClient(t, "http://127.0.0.1:9", "http://127.0.0.1:9", "")
}

func linearContains(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if !strings.Contains(text, part) {
			t.Fatalf("%q does not contain %q", text, part)
		}
	}
}

func linearLacks(t *testing.T, text string, parts ...string) {
	t.Helper()
	for _, part := range parts {
		if strings.Contains(text, part) {
			t.Fatalf("%q contains %q", text, part)
		}
	}
}

func TestLinearReadsTheWorkspaceKeyFromAURLOrTheKey(t *testing.T) {
	for input, want := range map[string]string{
		"Acme": "acme",
		"https://linear.app/acme-inc/team/ENG/active": "acme-inc",
	} {
		if got, err := linearWorkspaceKey(input); err != nil || got != want {
			t.Errorf("%q: got %q, %v", input, got, err)
		}
	}
	for _, invalid := range []string{"", "acme/../x", "https://linear.app/", "a b", strings.Repeat("a", 65)} {
		if _, err := linearWorkspaceKey(invalid); err == nil {
			t.Errorf("%q: no error", invalid)
		}
	}
}

func TestLinearCredentialsNeverPrintTheirSecrets(t *testing.T) {
	credentials := testLinearCredentials()
	for _, printed := range []string{
		fmt.Sprintf("%v", credentials), fmt.Sprintf("%+v", credentials), fmt.Sprintf("%#v", &credentials),
		fmt.Sprintf("%v", credentials.existingApp(&linearChannel{})),
	} {
		linearContains(t, printed, "client-1")
		linearLacks(t, printed, "secret-1", "lin_wh_signing")
	}
}

func TestLinearTokenEndpointIsAskedWithACodeThatCannotExist(t *testing.T) {
	stub := sequenceStub(t, cannedResponse{http.StatusBadRequest, `{"error":"invalid_client","error_description":"x"}`})
	original := linearTokenURL
	linearTokenURL = stub.URL + "/oauth/token"
	t.Cleanup(func() { linearTokenURL = original })

	status, body, answered := linearTokenAnswer(context.Background(), "client-1", "secret-1")
	if !answered || linearTokenError(status, body) != "invalid_client" {
		t.Fatalf("status %d, body %q, answered %v", status, body, answered)
	}
	sent := stub.recorded()[0]
	form, err := url.ParseQuery(sent.Body)
	if err != nil {
		t.Fatal(err)
	}
	if sent.Method != http.MethodPost || sent.Path != "/oauth/token" ||
		form.Get("grant_type") != "authorization_code" || form.Get("code") != "mda-deploy-credentials-check" ||
		form.Get("client_id") != "client-1" || form.Get("client_secret") != "secret-1" {
		t.Fatalf("sent %s %s %q", sent.Method, sent.Path, sent.Body)
	}
	// The request goes to Linear, so it carries no LangSmith credential.
	for _, header := range []string{"Authorization", "X-Api-Key", "X-Tenant-Id"} {
		if sent.Header.Get(header) != "" {
			t.Fatalf("%s sent to Linear", header)
		}
	}

	// No answer says nothing.
	linearTokenURL = "http://127.0.0.1:9/oauth/token"
	if _, _, answered := linearTokenAnswer(context.Background(), "client-1", "secret-1"); answered {
		t.Fatal("an unreachable Linear answered")
	}
}

func TestListsEventsURLOnlyForChannelsDeployDoesNotSetUp(t *testing.T) {
	for _, tc := range []struct {
		manifest map[string]any
		want     bool
	}{
		{map[string]any{"provider": "custom"}, true},
		{map[string]any{"provider": "custom", "transport": "webhook"}, true},
		{map[string]any{"provider": "slack", "transport": "trigger_server"}, false},
		{map[string]any{"provider": "custom", "transport": "trigger_server"}, false},
		{map[string]any{"provider": "github"}, false},
		{map[string]any{"provider": "linear"}, false},
		{map[string]any{"provider": "slack"}, false},
	} {
		if got := listsEventsURL(tc.manifest); got != tc.want {
			t.Errorf("%v: got %v", tc.manifest, got)
		}
	}
}
