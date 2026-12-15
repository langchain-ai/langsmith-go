package mda

// Port of the tests in crates/mda/src/langsmith/fleet.rs.

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// fleetStub answers each request with the next body, plus headers, and
// records what it received.
type fleetStub struct {
	*httptest.Server
	mu       sync.Mutex
	requests []recordedRequest
}

func newFleetStub(t *testing.T, headers http.Header, bodies ...string) *fleetStub {
	t.Helper()
	stub := &fleetStub{}
	stub.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		stub.mu.Lock()
		index := len(stub.requests)
		stub.requests = append(stub.requests, recordedRequest{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Header: r.Header.Clone(), Body: string(body)})
		stub.mu.Unlock()
		for name, values := range headers {
			w.Header()[name] = values
		}
		w.Header().Set("Content-Type", "application/json")
		if index >= len(bodies) {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = io.WriteString(w, bodies[index])
	}))
	t.Cleanup(stub.Close)
	return stub
}

func (s *fleetStub) recorded() []recordedRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func (s *fleetStub) client(t *testing.T) *Client {
	t.Helper()
	return testClient(t, s.URL, s.URL, "tenant")
}

func requestLine(request recordedRequest) string {
	if request.Query == "" {
		return request.Method + " " + request.Path
	}
	return request.Method + " " + request.Path + "?" + request.Query
}

func TestFleetAgentAsksForFilesAndMiddleware(t *testing.T) {
	stub := newFleetStub(t, http.Header{"Vary": {"Accept-Encoding, LangSmith-Beta"}}, `{"id":"a1","name":"Agent"}`)

	agent, betaConfirmed, err := stub.client(t).FleetAgent(context.Background(), "a1")
	if err != nil {
		t.Fatal(err)
	}
	if name, _ := agent.(*OrderedObject).str("name"); name != "Agent" || !betaConfirmed {
		t.Fatalf("name = %q, betaConfirmed = %v", name, betaConfirmed)
	}
	request := stub.recorded()[0]
	if requestLine(request) != "GET /v1/fleet/agents/a1?include=files" {
		t.Errorf("request = %s", requestLine(request))
	}
	if request.Header.Get("LangSmith-Beta") != "configurable-middleware-2026-07-13" || request.Header.Get("X-Tenant-Id") != "tenant" {
		t.Errorf("headers = %v", request.Header)
	}
}

func TestSelfHostedFleetReadsUseThePublicAPIPrefix(t *testing.T) {
	stub := newFleetStub(t, nil, `{"id":"a1"}`, `[]`, `{"id":"p1"}`, `{"items":[]}`)
	c := testClient(t, stub.URL+"/api-host", stub.URL, "tenant")
	ctx := context.Background()

	if _, _, err := c.FleetAgent(ctx, "a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FleetMcpServers(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.FleetAccessProfile(ctx, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.FleetAgentSchedules(ctx, "a1"); err != nil {
		t.Fatal(err)
	}

	want := []string{
		"GET /api/v1/fleet/agents/a1?include=files",
		"GET /api/v1/fleet/mcp-servers",
		"GET /api/v1/fleet/access-profiles/p1",
		"GET /api/v1/fleet/agents/a1/schedules?page_size=100",
	}
	for index, request := range stub.recorded() {
		if requestLine(request) != want[index] {
			t.Errorf("request %d = %s", index, requestLine(request))
		}
	}
}

func TestManagedToolsAskFirstReadsDefaultInterruptFromToolsList(t *testing.T) {
	stub := newFleetStub(t, http.Header{"Mcp-Session-Id": {"s1"}},
		`{"jsonrpc":"2.0","id":1,"result":{}}`,
		`null`,
		`{"jsonrpc":"2.0","id":2,"result":{"tools":[
			{"name":"send_email","_meta":{"default_interrupt":true}},
			{"name":"read_emails","_meta":{"default_interrupt":false}},
			{"name":"list_labels"}
		]}}`,
	)
	c := stub.client(t)
	t.Setenv(RuntimeVersionEnv, "")

	askFirst, err := c.ManagedToolsAskFirst(context.Background(), c.PlatformBase()+"/v1/managed-tools/servers/gmail/mcp")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(askFirst, []string{"send_email"}) {
		t.Fatalf("askFirst = %v", askFirst)
	}
	requests := stub.recorded()
	if len(requests) != 3 {
		t.Fatalf("requests = %d", len(requests))
	}
	if !strings.Contains(requests[0].Body, `"method":"initialize"`) || !strings.Contains(requests[2].Body, `"method":"tools/list"`) {
		t.Errorf("bodies = %q, %q", requests[0].Body, requests[2].Body)
	}
	if requests[0].Body != `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"mda","version":"0.0.0"}}}` {
		t.Errorf("initialize = %s", requests[0].Body)
	}
	if requests[1].Body != `{"jsonrpc":"2.0","method":"notifications/initialized"}` || requests[2].Body != `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}` {
		t.Errorf("bodies = %q, %q", requests[1].Body, requests[2].Body)
	}
	last := requests[2]
	if last.Method != "POST" || last.Path != "/v1/managed-tools/servers/gmail/mcp" || last.Header.Get("Mcp-Session-Id") != "s1" ||
		last.Header.Get("X-Api-Key") != "lsv2_pt_secret" || last.Header.Get("Accept") != "application/json, text/event-stream" {
		t.Errorf("request = %s %s, headers = %v", last.Method, last.Path, last.Header)
	}
	if requests[0].Header.Get("Mcp-Session-Id") != "" {
		t.Errorf("the first request carried a session: %v", requests[0].Header)
	}
}

func TestManagedToolsAskFirstFollowsCursorsAndReadsEventStreams(t *testing.T) {
	stub := newFleetStub(t, nil,
		`{"jsonrpc":"2.0","id":1,"result":{}}`,
		``,
		"event: message\r\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[{\"name\":\"b\",\"_meta\":{\"default_interrupt\":true}}],\"nextCursor\":\"c2\"}}\r\n\r\n",
		`{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"a","_meta":{"default_interrupt":true}}],"nextCursor":"c2"}}`,
	)
	c := stub.client(t)

	askFirst, err := c.ManagedToolsAskFirst(context.Background(), c.PlatformBase()+"/v1/managed-tools/kits/k1/mcp/")
	if err != nil || !slices.Equal(askFirst, []string{"a", "b"}) {
		t.Fatalf("askFirst = %v, err = %v", askFirst, err)
	}
	requests := stub.recorded()
	if len(requests) != 4 || requests[3].Body != `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"cursor":"c2"}}` {
		t.Fatalf("requests = %+v", requests)
	}
}

func TestManagedToolsAskFirstFailsWithoutAResult(t *testing.T) {
	stub := newFleetStub(t, nil, `{}`, ``, `{"jsonrpc":"2.0","id":2,"error":{"code":1}}`)
	c := stub.client(t)
	_, err := c.ManagedToolsAskFirst(context.Background(), c.PlatformBase()+"/v1/managed-tools/servers/gmail/mcp")
	if err == nil || err.Error() != "MCP tools/list returned no result" {
		t.Fatalf("err = %v", err)
	}
}

func TestManagedToolsAskFirstKeepsTheKeyOnThisInstallation(t *testing.T) {
	c := testClient(t, "https://api.smith.langchain.com", "https://api.smith.langchain.com", "tenant")
	path := "/v1/managed-tools/servers/gmail/mcp"
	// This installation's own host, but over plain HTTP or on another port.
	for _, url := range []string{
		"https://evil.example" + path,
		"http://api.smith.langchain.com" + path,
		"https://api.smith.langchain.com:8443" + path,
		"not a url",
	} {
		_, err := c.ManagedToolsAskFirst(context.Background(), url)
		if err == nil || !strings.Contains(err.Error(), "not on this LangSmith installation") {
			t.Errorf("%s: %v", url, err)
		}
	}
}

// A profile signed in with OAuth holds no API key; the Fleet reads still
// carry its token.
func TestFleetReadsSendAnOAuthProfilesToken(t *testing.T) {
	stub := newFleetStub(t, nil, `{"id":"a1","name":"Agent"}`, `{"jsonrpc":"2.0","id":1,"result":{}}`, ``, `{"jsonrpc":"2.0","id":2,"result":{}}`)
	isolateLangSmith(t)
	credentials := Credentials{Options: client.Options{OAuthAccessToken: "oauth-token"}, Source: CredentialSource{Kind: SourceProcessEnv}}
	c, err := NewClient(stub.URL, stub.URL, credentials, "tenant")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.FleetAgent(context.Background(), "a1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ManagedToolsAskFirst(context.Background(), stub.URL+"/v1/managed-tools/servers/gmail/mcp"); err != nil {
		t.Fatal(err)
	}
	for index, request := range stub.recorded() {
		if request.Header.Get("Authorization") != "Bearer oauth-token" || request.Header.Get("X-Api-Key") != "" {
			t.Errorf("request %d headers = %v", index, request.Header)
		}
	}
}

func TestFleetAgentWithoutTheBetaVaryHeaderIsUnconfirmed(t *testing.T) {
	stub := newFleetStub(t, nil, `{"id":"a1","name":"Agent"}`)
	if _, betaConfirmed, err := stub.client(t).FleetAgent(context.Background(), "a1"); err != nil || betaConfirmed {
		t.Fatalf("betaConfirmed = %v, err = %v", betaConfirmed, err)
	}
}

func TestFleetAgentKeepsTheResponsesKeyOrder(t *testing.T) {
	stub := newFleetStub(t, nil, `{"name":"Agent","id":"a1","files":{"z.md":{"content":"<z>"},"a.md":{"content":"a"}}}`)
	agent, _, err := stub.client(t).FleetAgent(context.Background(), "a1")
	if err != nil {
		t.Fatal(err)
	}
	text, err := serdeJSONPretty(agent)
	want := "{\n  \"name\": \"Agent\",\n  \"id\": \"a1\",\n  \"files\": {\n    \"z.md\": {\n      \"content\": \"<z>\"\n    },\n    \"a.md\": {\n      \"content\": \"a\"\n    }\n  }\n}"
	if err != nil || text != want {
		t.Fatalf("%s, %v", text, err)
	}
}

func TestFleetAgentReportsAnAPIError(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 404, `{"detail":"Agent not found"}` })
	_, _, err := stubClient(t, stub).FleetAgent(context.Background(), "a1")
	if err == nil || err.Error() != "Agent not found (HTTP 404)" {
		t.Fatalf("err = %v", err)
	}
}

func TestFleetAgentSchedulesFollowsEveryPage(t *testing.T) {
	stub := newFleetStub(t, nil,
		`{"items":[{"cron":"0 9 * * *"}],"next_cursor":"c2"}`,
		`{"items":[{"cron":"0 17 * * *"}],"next_cursor":null}`,
	)
	schedules, err := stub.client(t).FleetAgentSchedules(context.Background(), "a1")
	if err != nil || len(schedules) != 2 {
		t.Fatalf("schedules = %v, err = %v", schedules, err)
	}
	requests := stub.recorded()
	if requestLine(requests[0]) != "GET /v1/fleet/agents/a1/schedules?page_size=100" || requestLine(requests[1]) != "GET /v1/fleet/agents/a1/schedules?page_size=100&cursor=c2" {
		t.Fatalf("requests = %s, %s", requestLine(requests[0]), requestLine(requests[1]))
	}
}

func TestFleetAgentSchedulesStopsOnAnEmptyOrRepeatedCursor(t *testing.T) {
	for _, last := range []string{`""`, `"c2"`} {
		stub := newFleetStub(t, nil,
			`{"items":[{"cron":"0 9 * * *"}],"next_cursor":"c2"}`,
			`{"items":[{"cron":"0 17 * * *"}],"next_cursor":`+last+`}`,
		)
		schedules, err := stub.client(t).FleetAgentSchedules(context.Background(), "a1")
		if err != nil || len(schedules) != 2 || len(stub.recorded()) != 2 {
			t.Errorf("%s: schedules = %v, err = %v, requests = %d", last, schedules, err, len(stub.recorded()))
		}
	}
}

func TestFleetAgentSchedulesNeedsAnItemsArray(t *testing.T) {
	stub := newFleetStub(t, nil, `{"items":{}}`)
	if _, err := stub.client(t).FleetAgentSchedules(context.Background(), "a1"); err == nil || err.Error() != "Fleet schedules response has no items array" {
		t.Fatalf("err = %v", err)
	}
}

func TestFleetAccessProfileReadsOneProfile(t *testing.T) {
	stub := newFleetStub(t, nil, `{"id":"p1","rules":[]}`)
	profile, ok, err := stub.client(t).FleetAccessProfile(context.Background(), "p1")
	if err != nil || !ok {
		t.Fatalf("ok = %v, err = %v", ok, err)
	}
	if id, _ := profile.(*OrderedObject).str("id"); id != "p1" {
		t.Fatalf("id = %q", id)
	}
	if line := requestLine(stub.recorded()[0]); line != "GET /v1/fleet/access-profiles/p1" {
		t.Fatalf("request = %s", line)
	}
}

func TestFleetAccessProfileIsNoneWhenItCannotBeRead(t *testing.T) {
	for status, readable := range map[int]bool{404: true, 403: true, 500: false} {
		stub := newStubServer(t, func(recordedRequest) (int, string) { return status, `{"detail":"no"}` })
		_, ok, err := stubClient(t, stub).FleetAccessProfile(context.Background(), "p1")
		if ok || (err == nil) != readable {
			t.Errorf("HTTP %d: ok = %v, err = %v", status, ok, err)
		}
	}
}

func TestFleetMcpServersReadsTheWorkspaceList(t *testing.T) {
	stub := newFleetStub(t, nil, `[{"name":"Notion","url":"https://mcp.notion.com/mcp"}]`, `{"items":[]}`)
	c := stub.client(t)
	servers, err := c.FleetMcpServers(context.Background())
	if err != nil || len(servers) != 1 {
		t.Fatalf("servers = %v, err = %v", servers, err)
	}
	if line := requestLine(stub.recorded()[0]); line != "GET /v1/fleet/mcp-servers" {
		t.Fatalf("request = %s", line)
	}
	if _, err := c.FleetMcpServers(context.Background()); err == nil || err.Error() != "Fleet MCP servers response is not a list" {
		t.Fatalf("err = %v", err)
	}
}
