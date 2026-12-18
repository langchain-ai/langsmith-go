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
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// isolateLangSmith keeps the SDK away from the developer's own profile and
// LangSmith environment.
func isolateLangSmith(t *testing.T) {
	t.Helper()
	t.Setenv("LANGSMITH_CONFIG_FILE", filepath.Join(t.TempDir(), "config.json"))
	for _, name := range []string{"LANGSMITH_API_KEY", "LANGSMITH_ENDPOINT", "LANGSMITH_WORKSPACE_ID", "LANGSMITH_TENANT_ID", "LANGSMITH_PROFILE", "LANGCHAIN_API_KEY", "LANGCHAIN_ENDPOINT"} {
		t.Setenv(name, "")
	}
}

// recordedRequest is one request a stub server received.
type recordedRequest struct {
	Method, Path, Query string
	Header              http.Header
	Body                string
	// ContentLength is -1 when the request was sent chunked.
	ContentLength int64
}

// stubServer answers every request with handle's status and body, and records
// what it received.
type stubServer struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recordedRequest
}

func newStubServer(t *testing.T, handle func(recordedRequest) (int, string)) *stubServer {
	t.Helper()
	stub := &stubServer{}
	stub.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: string(body), ContentLength: r.ContentLength}
		stub.mu.Lock()
		stub.requests = append(stub.requests, request)
		stub.mu.Unlock()
		status, response := handle(request)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(stub.Close)
	return stub
}

func (s *stubServer) recorded() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recordedRequest(nil), s.requests...)
}

func testCredentials() Credentials {
	return Credentials{Options: client.Options{APIKey: "lsv2_pt_secret"}, Source: CredentialSource{Kind: SourceProcessEnv}}
}

func testClient(t *testing.T, host, platform, tenant string) *Client {
	t.Helper()
	isolateLangSmith(t)
	c, err := NewClient(host, platform, testCredentials(), tenant)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRequestSendsCredentialsTenantAndQuery(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{"resources":[]}` })
	c := testClient(t, stub.URL, stub.URL, "tenant-1")

	if _, err := c.ListDeployments(context.Background(), "my agent"); err != nil {
		t.Fatal(err)
	}
	got := stub.recorded()[0]
	if got.Method != "GET" || got.Path != "/v2/deployments" || got.Query != "name=my+agent&name_contains=my+agent" {
		t.Errorf("request = %s %s?%s", got.Method, got.Path, got.Query)
	}
	if got.Header.Get("X-Api-Key") != "lsv2_pt_secret" || got.Header.Get("X-Tenant-Id") != "tenant-1" || got.Header.Get("Accept") != "application/json" {
		t.Errorf("headers = %v", got.Header)
	}
}

func TestRequestKeepsASelfHostedBasePath(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })
	c := testClient(t, stub.URL+"/base/api-host/", stub.URL+"/base", "")

	if _, err := c.ListDeployments(context.Background(), "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RequestWithTimeout(context.Background(), mustPublicBase(t, c), http.MethodGet, pathAuthPublic(c.IsSelfHosted()), nil, nil, lookupTimeout); err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	if requests[0].Path != "/base/api-host/v2/deployments" || requests[1].Path != "/base/api/v1/auth/public" {
		t.Errorf("paths = %q, %q", requests[0].Path, requests[1].Path)
	}
}

func mustPublicBase(t *testing.T, c *Client) string {
	t.Helper()
	base, err := c.PublicPlatformBase()
	if err != nil {
		t.Fatal(err)
	}
	return base
}

func TestRequestErrors(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/forbidden":
			return 403, `{"detail":"Managed Deep Agents is not enabled for this organization"}`
		case "/missing":
			return 404, `{"detail":"Deployment not found"}`
		case "/empty":
			return 200, ``
		default:
			return 200, `not json`
		}
	})
	c := testClient(t, stub.URL, stub.URL, "")
	ctx := context.Background()

	_, err := c.Request(ctx, stub.URL, http.MethodPost, "/forbidden", nil, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 403 || err.Error() != "Managed Deep Agents is not enabled for this organization (HTTP 403)" {
		t.Errorf("forbidden error = %v", err)
	}
	if !IsRefusal(err) || !IsRefusal(fmt.Errorf("outer: %w", err)) || exitcode.For(err) != exitcode.Auth {
		t.Errorf("a 403 should be a refusal with the auth exit code, got %d", exitcode.For(err))
	}
	// A bodyless POST is still framed as having a body (the SDK sends it
	// chunked), so gateways that demand a length do not answer 411.
	if got := stub.recorded()[0]; got.ContentLength > 0 || got.Body != "" {
		t.Errorf("bodyless POST sent a body: length %d, %q", got.ContentLength, got.Body)
	}

	if value, found, err := c.RequestOptional(ctx, stub.URL, http.MethodDelete, "/missing", nil, nil); value != nil || found || err != nil {
		t.Errorf("optional 404 = %v, %v, %v", value, found, err)
	}
	if value, err := c.Request(ctx, stub.URL, http.MethodGet, "/empty", nil, nil); value != nil || err != nil {
		t.Errorf("empty body = %v, %v", value, err)
	}
	if _, err := c.Request(ctx, stub.URL, http.MethodGet, "/garbage", nil, nil); err == nil || !strings.HasPrefix(err.Error(), "failed to decode response from /garbage") {
		t.Errorf("garbage body error = %v", err)
	}
	if IsRefusal(errors.New("connection reset")) || IsRefusal(hostbackend.NewAPIError(502, nil)) {
		t.Error("only a 401 or 403 is a refusal")
	}

	stub.Close()
	_, err = c.Request(ctx, stub.URL, http.MethodGet, "/v2/deployments", nil, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "GET /v2/deployments request failed: ") {
		t.Errorf("transport error = %v", err)
	}
}

func TestNewClientDerivesThePlatformAPI(t *testing.T) {
	for _, tc := range []struct{ host, platform, want string }{
		{"https://api.host.langchain.com", "", "https://api.smith.langchain.com"},
		{"http://localhost:1980", "", "http://localhost:1980"},
		{"http://localhost:8300/", " http://localhost:1980/ ", "http://localhost:1980"},
	} {
		c, err := NewClient(tc.host, tc.platform, testCredentials(), "")
		if err != nil || c.PlatformBase() != tc.want {
			t.Errorf("NewClient(%q, %q) platform = %q, %v; want %q", tc.host, tc.platform, c.PlatformBase(), err, tc.want)
		}
	}
	if _, err := NewClient("", "", testCredentials(), ""); err == nil {
		t.Error("an empty host backend URL should be refused")
	}
}

func TestSendsKeySecurely(t *testing.T) {
	for platform, want := range map[string]bool{
		"https://api.smith.langchain.com": true,
		"http://localhost:1980":           true,
		"http://127.0.0.1:1980":           true,
		"http://[::1]:1980":               true,
		"http://langsmith.internal":       false,
		"ftp://example.com":               false,
	} {
		c, err := NewClient("https://api.host.langchain.com", platform, testCredentials(), "")
		if err != nil || c.SendsKeySecurely() != want {
			t.Errorf("SendsKeySecurely(%q) = %v, %v; want %v", platform, c.SendsKeySecurely(), err, want)
		}
	}
}

func TestHumanizeErrorBody(t *testing.T) {
	cases := []struct{ body, want string }{
		{`{"detail":[{"type":"missing","loc":["body","secrets"],"msg":"Field required"}]}`, "Missing required field 'secrets'"},
		{`{"detail":[{"type":"string_type","loc":["body","source_config","deployment_type"],"msg":"Input should be a valid string"}]}`,
			"Invalid value for 'source_config.deployment_type': Input should be a valid string"},
		{`{"detail":[{"type":"missing","loc":["body","name"],"msg":"Field required"},{"type":"missing","loc":["body","secrets"],"msg":"Field required"}]}`,
			"Missing required field 'name'; Missing required field 'secrets'"},
		{`{"detail":[{"type":"greater_than","loc":["query","items",2,"limit"],"msg":"too small"}]}`, "Invalid value for 'items.2.limit': too small"},
		{`{"detail":"Deployment not found"}`, "Deployment not found"},
		{`{"detail":{"error":"FeatureDisabled","message":"Sandbox feature is not enabled for this organization"}}`, "Sandbox feature is not enabled for this organization"},
		{`{"detail": {"error": "Nope"}}`, `{"error":"Nope"}`},
		{`{"detail":42}`, "42"},
	}
	for _, tc := range cases {
		if got, ok := hostbackend.HumanizeErrorBody(tc.body); !ok || got != tc.want {
			t.Errorf("hostbackend.HumanizeErrorBody(%s) = %q, %v; want %q", tc.body, got, ok, tc.want)
		}
	}
	for _, body := range []string{"not json", "{}"} {
		if got, ok := hostbackend.HumanizeErrorBody(body); ok {
			t.Errorf("hostbackend.HumanizeErrorBody(%q) = %q, want no detail", body, got)
		}
	}
}

func TestAPIErrorMessages(t *testing.T) {
	if got := hostbackend.NewAPIError(502, []byte("upstream exploded")).Error(); got != "upstream exploded (HTTP 502)" {
		t.Errorf("unrecognized body = %q", got)
	}
	// The status is stated once when there is no detail.
	if got := hostbackend.NewAPIError(403, nil).Error(); got != "the server sent no detail (HTTP 403)" {
		t.Errorf("empty body = %q", got)
	}
}

func TestVerifyAPIKey(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   KeyCheck
		reject bool
	}{
		{"accepted", 200, KeyAccepted, false},
		{"forbidden", 403, KeyRejected, true},
		{"unauthorized", 401, KeyRejected, true},
		// An unanswered check lets the command continue unverified.
		{"unavailable", 503, KeyUnverified, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubServer(t, func(recordedRequest) (int, string) { return tc.status, `{"error":"Forbidden"}` })
			c := testClient(t, stub.URL, stub.URL, "")
			check, err := VerifyAPIKey(context.Background(), c, CredentialSource{Kind: SourceEnvFile, EnvPath: "/project/.env"}, "")
			if check != tc.want || (err != nil) != tc.reject {
				t.Fatalf("VerifyAPIKey = %v, %v", check, err)
			}
			if got := stub.recorded()[0]; got.Method != "GET" || got.Path != "/auth/public" {
				t.Errorf("request = %s %s", got.Method, got.Path)
			}
			if !tc.reject {
				return
			}
			if exitcode.For(err) != exitcode.Auth {
				t.Errorf("exit code = %d, want auth", exitcode.For(err))
			}
			// A rejected-key message never contains the key.
			if strings.Contains(err.Error(), "lsv2_pt_secret") {
				t.Errorf("message leaks the key: %s", err)
			}
		})
	}

	// Credentials that would not travel encrypted are not sent to be checked.
	c := testClient(t, "http://langsmith.internal", "http://langsmith.internal", "")
	if check, err := VerifyAPIKey(context.Background(), c, CredentialSource{Kind: SourceProcessEnv}, ""); check != KeyUnverified || err != nil {
		t.Errorf("insecure platform = %v, %v", check, err)
	}
}

func TestRejectedKeyMessage(t *testing.T) {
	const platform = "https://api.smith.langchain.com"
	got := rejectedKeyMessage(CredentialSource{Kind: SourceEnvFile, EnvPath: "/project/.env"}, 403, platform, "")
	want := "LangSmith rejected LANGSMITH_API_KEY in /project/.env (HTTP 403 from https://api.smith.langchain.com).\n" +
		"The key is invalid, expired, or was created for another LangSmith region or installation. " +
		"If it belongs to another region, set LANGSMITH_ENDPOINT to that region's API, for example https://eu.api.smith.langchain.com.\n" +
		"Replace it with a new key from Settings → API Keys in LangSmith, or delete that line and sign in with `langsmith auth login`."
	if got != want {
		t.Errorf("env file message =\n%s\nwant\n%s", got, want)
	}
	for _, tc := range []struct {
		source CredentialSource
		wants  []string
	}{
		{CredentialSource{Kind: SourceProcessEnv}, []string{"LANGSMITH_API_KEY from the environment", "unset LANGSMITH_API_KEY"}},
		{CredentialSource{Kind: SourceFlag}, []string{"the key passed with --api-key", "drop --api-key"}},
		{CredentialSource{Kind: SourceProfile, Profile: "dev"}, []string{`langsmith profile "dev"`, "langsmith auth login --profile dev"}},
	} {
		message := rejectedKeyMessage(tc.source, 401, platform, "ws-9")
		for _, want := range append(tc.wants, "cannot access workspace ws-9") {
			if !strings.Contains(message, want) {
				t.Errorf("message for %+v lacks %q:\n%s", tc.source, want, message)
			}
		}
	}
}

func TestResolveDeploymentID(t *testing.T) {
	deployments := `{"resources":[{"id":"dep-other","name":"my-agent-2"},{"id":"dep-1","name":"my-agent"}]}`
	handle := func(listStatus int) func(recordedRequest) (int, string) {
		return func(r recordedRequest) (int, string) {
			switch r.Path {
			case "/v2/deployments":
				if listStatus != 200 {
					return listStatus, `{"detail":"Forbidden"}`
				}
				return 200, deployments
			case pathWorkspaceInfo:
				return 200, `{"dashboard_url":"https://smith.langchain.com/"}`
			}
			return 404, `{}`
		}
	}
	ctx := context.Background()

	stub := newStubServer(t, handle(200))
	c := testClient(t, stub.URL, stub.URL, "")
	// The filter is a substring match: the exact name is picked from the page.
	if id, err := ResolveDeploymentID(ctx, c, "my-agent"); id != "dep-1" || err != nil {
		t.Errorf("found = %q, %v", id, err)
	}
	_, err := ResolveDeploymentID(ctx, c, "ghost")
	want := "No Agent Server named 'ghost' exists in this workspace.\n" +
		"Deploy it with `mda deploy` first, or pass `-n <name>` / `--workspace-id <id>` " +
		"if it lives under a different name or workspace (https://smith.langchain.com)."
	if err == nil || err.Error() != want || exitcode.For(err) != exitcode.NotFound {
		t.Errorf("not found = %v (exit %d)", err, exitcode.For(err))
	}

	// The exact-name filter goes along with the substring one, which is all
	// an older host backend knows. A backend that has it answers with the one
	// deployment even when a page of similar names would hide it.
	similar := make([]string, 20)
	for i := range similar {
		similar[i] = fmt.Sprintf(`{"id":"dep-%d","name":"my-agent-%d"}`, i, i)
	}
	exact := newStubServer(t, func(r recordedRequest) (int, string) {
		query, _ := url.ParseQuery(r.Query)
		if query.Get("name_contains") != "my-agent" {
			return 400, `{"detail":"name_contains missing"}`
		}
		if query.Get("name") == "my-agent" {
			return 200, `{"resources":[{"id":"dep-1","name":"my-agent"}],"offset":1}`
		}
		return 200, `{"resources":[` + strings.Join(similar, ",") + `],"offset":20}`
	})
	c = testClient(t, exact.URL, exact.URL, "")
	if id, err := ResolveDeploymentID(ctx, c, "my-agent"); id != "dep-1" || err != nil {
		t.Errorf("behind a page of similar names = %q, %v", id, err)
	}

	refused := newStubServer(t, handle(403))
	c = testClient(t, refused.URL, refused.URL, "")
	_, err = ResolveDeploymentID(ctx, c, "my-agent")
	if err == nil || !strings.HasPrefix(err.Error(), "LangSmith refused to list Agent Servers with these credentials") || !strings.HasSuffix(err.Error(), "Forbidden (HTTP 403)") {
		t.Errorf("refused = %v", err)
	}

	down := newStubServer(t, handle(502))
	c = testClient(t, down.URL, down.URL, "")
	_, err = ResolveDeploymentID(ctx, c, "my-agent")
	if err == nil || err.Error() != "failed to reach LangSmith: Forbidden (HTTP 502)" {
		t.Errorf("unreachable = %v", err)
	}
}

func TestNormalizeDashboardURL(t *testing.T) {
	if got, err := normalizeDashboardURL(" https://langsmith.example.com/base/ "); got != "https://langsmith.example.com/base" || err != nil {
		t.Errorf("base path = %q, %v", got, err)
	}
	for _, bad := range []string{"https://smith.langchain.com/?next=x", "https://user:pw@smith.langchain.com", "smith.langchain.com", "ftp://smith.langchain.com", "https://smith.langchain.com/#frag"} {
		if got, err := normalizeDashboardURL(bad); err == nil {
			t.Errorf("normalizeDashboardURL(%q) = %q, want an error", bad, got)
		}
	}
}

func TestLogTimestampDecoding(t *testing.T) {
	var page LogPage
	body := `{"logs":[{"id":"a","timestamp":1769472000000,"level":"ERROR","message":"boom"},{"timestamp":"2026-01-27T00:00:00Z","message":"text"},{"message":"bare"}]}`
	if err := json.Unmarshal([]byte(body), &page); err != nil {
		t.Fatal(err)
	}
	if got := queryTimestamp(page.Logs[0]); got != "2026-01-27T00:00:00.000Z" {
		t.Errorf("epoch millis = %q", got)
	}
	if got := queryTimestamp(page.Logs[1]); got != "2026-01-27T00:00:00Z" {
		t.Errorf("text = %q", got)
	}
	if got := displayTimestamp(page.Logs[2]); got != "-" {
		t.Errorf("missing = %q", got)
	}
	if err := json.Unmarshal([]byte(`{"logs":[{"timestamp":1.5}]}`), &page); err == nil {
		t.Error("a fractional timestamp should not decode")
	}
}
