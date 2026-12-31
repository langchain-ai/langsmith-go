package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeStreamableServer is a minimal streamable HTTP MCP server. initialize
// answers with JSON and a session ID, "echo" answers over SSE, "fail" returns
// an isError result, other tools a JSON-RPC error, and notifications get 202.
type fakeStreamableServer struct {
	mu       sync.Mutex
	requests []*http.Request
	deleted  []string
	resumeID string
	methods  []string
}

func (s *fakeStreamableServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.Clone(context.Background()))
	s.mu.Unlock()
	switch r.Method {
	case http.MethodGet:
		s.mu.Lock()
		resumeID := s.resumeID
		s.mu.Unlock()
		if r.Header.Get("Last-Event-ID") == "ev1" && resumeID != "" {
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprintf(w, "id: ev2\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"resumed\"}]}}\n\n", resumeID)
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	case http.MethodDelete:
		s.mu.Lock()
		s.deleted = append(s.deleted, r.Header.Get("Mcp-Session-Id"))
		s.mu.Unlock()
		return
	}
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		} `json:"params"`
	}
	body, _ := io.ReadAll(r.Body)
	_ = json.Unmarshal(body, &req)
	s.mu.Lock()
	s.methods = append(s.methods, req.Method)
	s.mu.Unlock()
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if req.Method == "initialize" {
		w.Header().Set("Mcp-Session-Id", "sess-1")
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(string(body), `"large":true`) {
			// Instructions before the version, so it isn't in a short prefix.
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"instructions":"%s","protocolVersion":"2025-06-18","serverInfo":{"name":"remote-weather"}}}`, req.ID, strings.Repeat("i", 5<<20))
			return
		}
		// Pretty-printed on purpose: stdio needs it on one line.
		fmt.Fprintf(w, "{\n  \"jsonrpc\": \"2.0\",\n  \"id\": %s,\n  \"result\": {\"protocolVersion\": \"2025-06-18\", \"serverInfo\": {\"name\": \"remote-weather\"}}\n}", req.ID)
		return
	}
	if sid := r.Header.Get("Mcp-Session-Id"); sid != "" && sid != "sess-1" {
		http.Error(w, "unknown session", http.StatusNotFound)
		return
	}
	if req.Method == "tools/list" {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"tools":[]}}`, req.ID)
		return
	}
	if req.Method == "trailing" {
		// A matching reply followed by junk is not valid JSON as a whole.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32600,"message":"bad"}} trailing junk`, req.ID)
		return
	}
	if req.Method == "servererror" {
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, "upstream exploded")
		return
	}
	if req.Params.Name == "reencode" || req.Params.Name == "wrongid" {
		// Answer with the same id spelled differently, or with another id.
		id := string(req.ID)
		switch {
		case req.Params.Name == "wrongid":
			id = "999"
		case strings.HasPrefix(id, `"`):
			id = fmt.Sprintf(`"\u%04x%s`, id[1], id[2:])
		default:
			id += ".0e0"
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[]}}`, id)
		return
	}
	if req.Params.Name == "hugenum" {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[],"n":1e400}}`, req.ID)
		return
	}
	if req.Method == "badversion" {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"supported":["2025-06-18"],"requested":"1999-01-01"}}}`, req.ID)
		return
	}
	switch req.Params.Name {
	case "hang":
		<-r.Context().Done()
		return
	case "dropped":
		// The stream ends before the reply, without event IDs to resume from.
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{}}\n\n")
		return
	case "resumable":
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "id: ev1\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notifications/progress\",\"params\":{}}\n\n")
		s.mu.Lock()
		s.resumeID = string(req.ID)
		s.mu.Unlock()
		return
	case "huge":
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "data: {\"jsonrpc\":\"2.0\",\"id\":"+string(req.ID)+",\"result\":{\"text\":\"\n")
		const chunkSize = 64 << 10
		chunk := "data: " + strings.Repeat("a", chunkSize) + "\n"
		for range mcpRemoteMaxMessageBytes / chunkSize {
			_, _ = io.WriteString(w, chunk)
		}
		fmt.Fprint(w, "data: \"}}\n\n")
		return
	case "echo":
		text, _ := json.Marshal(req.Params.Arguments["text"])
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprintf(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":%s,\"result\":{\"content\":[{\"type\":\"text\",\"text\":%s}]}}\n\n", req.ID, text)
	case "fail":
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"boom"}],"isError":true}}`, req.ID)
	default:
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%s,"error":{"code":-32602,"message":"unknown tool"}}`, req.ID)
	}
}

func (s *fakeStreamableServer) posts() []*http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*http.Request
	for _, r := range s.requests {
		if r.Method == http.MethodPost {
			out = append(out, r)
		}
	}
	return out
}

func runRemoteProxy(t *testing.T, serverURL string, headers http.Header, requests ...string) (string, string, []string) {
	t.Helper()
	out, stderr, runs, _ := runRemoteProxyWithTracer(t, serverURL, headers, requests...)
	return out, stderr, runs
}

func runRemoteProxyWithTracer(t *testing.T, serverURL string, headers http.Header, requests ...string) (string, string, []string, *mcpTracer) {
	t.Helper()
	u, err := url.Parse(serverURL)
	require.NoError(t, err)
	sink := &fakeRunSink{}
	var out, stderr bytes.Buffer
	in := strings.NewReader(strings.Join(requests, "\n") + "\n")
	tracer := newMCPTracer(sink, mcpRunDestination{name: "remote"}, &stderr)
	require.NoError(t, runMCPRemoteProxy(context.Background(), u, headers, in, &out, &stderr, tracer, mcpRemoteHTTPClient()))
	var names []string
	for _, run := range sink.all() {
		names = append(names, run.Name+":"+run.Error+":"+fmt.Sprint(run.Extra["metadata"].(map[string]any)["mcp_server"]))
	}
	return out.String(), stderr.String(), names, tracer
}

func TestMCPRemoteProxySendsMessagesInClientOrder(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	_, stderr, _ := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo","arguments":{"text":"a"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":3}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"fail"}}`,
	)
	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Equal(t, []string{"initialize", "notifications/initialized", "tools/list", "tools/call", "notifications/cancelled", "tools/call"}, server.methods, stderr)
}

func TestMCPRemoteProxyResumesAnSSEStreamThatEndsBeforeTheReply(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, stderr, runs, tracer := runRemoteProxyWithTracer(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"resumable"}}`)
	assert.Contains(t, out, `{"jsonrpc":"2.0","id":7,"result":{"content":[{"type":"text","text":"resumed"}]}}`, stderr)
	assert.Equal(t, []string{"resumable::<nil>"}, runs)
	assert.Empty(t, tracer.pending)
}

func TestMCPRemoteProxyAnswersWhenAnSSEStreamEndsBeforeTheReply(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, _, runs, tracer := runRemoteProxyWithTracer(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"dropped"}}`)
	assert.Contains(t, out, `"method":"notifications/progress"`, "messages before the drop still arrive")
	assert.Contains(t, out, `{"code":-32603,"message":"remote MCP server ended the response before replying"}`)
	assert.Contains(t, out, `"id":8`)
	require.Len(t, runs, 1)
	assert.Contains(t, runs[0], "dropped:remote MCP server ended the response before replying")
	assert.Empty(t, tracer.pending)
}

func TestMCPRemoteProxyPassesThroughJSONRPCErrorsInHTTPErrorBodies(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, _, _ := runRemoteProxy(t, srv.URL+"/mcp", nil, `{"jsonrpc":"2.0","id":9,"method":"badversion","params":{}}`)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":9,"error":{"code":-32022,"message":"Unsupported protocol version","data":{"supported":["2025-06-18"],"requested":"1999-01-01"}}}`, strings.TrimSpace(out))
}

func TestMCPRemoteProxyDropsOversizedSSEEvents(t *testing.T) {
	srv := httptest.NewServer(&fakeStreamableServer{})
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL + "/mcp")
	require.NoError(t, err)

	// Read the whole response without racing the shutdown timer triggered by stdin EOF.
	var out bytes.Buffer
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	proxy := newMCPRemoteProxy(u, nil, &out, io.Discard, tracer, mcpRemoteHTTPClient())
	line := []byte(`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"huge"}}`)
	var msg mcpMessage
	require.NoError(t, json.Unmarshal(line, &msg))
	proxy.send(t.Context(), &sync.WaitGroup{}, line, msg, true)

	assert.Less(t, out.Len(), 1024, "the oversized event is not relayed")
	assert.Contains(t, out.String(), `"message":"remote MCP server sent a message over the size limit"`)
	runs := sink.all()
	require.Len(t, runs, 1)
	assert.Equal(t, "huge", runs[0].Name)
	assert.Equal(t, "remote MCP server sent a message over the size limit", runs[0].Error)
	assert.Empty(t, tracer.pending)
}

func TestMCPRemoteProxyForwardsMessagesLargerThanTheTracingLimit(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	big := strings.Repeat("b", 5<<20)
	out, stderr, runs := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"`+big+`"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"fail"}}`,
	)
	// Bodies are read concurrently, so the replies can arrive in either order.
	byID := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		var msg mcpMessage
		require.NoError(t, json.Unmarshal([]byte(line), &msg), stderr)
		byID[string(msg.ID)] = line
	}
	require.Len(t, byID, 2, stderr)
	assert.True(t, strings.Contains(byID["1"], big), "the 5 MiB request and its 5 MiB reply are forwarded")
	assert.Contains(t, byID["2"], `"isError":true`, "the session keeps working")
	assert.ElementsMatch(t, []string{"echo::<nil>", "fail:" + mcpProxyToolError + ":<nil>"}, runs, "the large call is traced too, without its body")
}

func TestMCPRemoteProxyClosesLargeCallsAndKeepsALargeInitializeVersion(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	text := strings.Repeat("y", 5<<20)
	_, stderr, runs, tracer := runRemoteProxyWithTracer(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"large":true}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"`+text+`"}}}`,
	)
	assert.Empty(t, tracer.pending, "the 5 MiB reply closes the call")
	assert.Equal(t, []string{"echo::remote-weather"}, runs, stderr)
	posts := server.posts()
	require.Len(t, posts, 2)
	assert.Equal(t, "2025-06-18", posts[1].Header.Get("Mcp-Protocol-Version"), "a 5 MiB initialize reply still sets the version")
}

func TestMCPRemoteProxyAnswersALineOverTheTransportLimitAndContinues(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	tooBig := strings.Repeat("c", mcpRemoteMaxMessageBytes)
	out, stderr, runs := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"echo","arguments":{"text":"`+tooBig+`"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/progress","params":{"blob":"`+tooBig+`"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"fail"}}`,
	)
	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 2, stderr)
	assert.Contains(t, lines[0], `"id":5`)
	assert.Contains(t, lines[0], "was not forwarded to the remote MCP server")
	assert.Contains(t, lines[1], `"id":6`, "the session continues after the oversized lines")
	assert.Contains(t, stderr, "was not forwarded", "a notification without an ID is only logged")
	assert.Len(t, runs, 1)
	server.mu.Lock()
	defer server.mu.Unlock()
	assert.Equal(t, []string{"tools/call"}, server.methods, "neither oversized line reaches the server")
}

// repliesByID counts the client's replies per request ID.
func repliesByID(t *testing.T, out string) map[string]int {
	t.Helper()
	counts := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		if line == "" {
			continue
		}
		var msg mcpMessage
		require.NoError(t, json.Unmarshal([]byte(line), &msg), line)
		if msg.Method == "" && len(msg.ID) > 0 {
			counts[string(msg.ID)]++
		}
	}
	return counts
}

func TestMCPRemoteProxyRepliesOnceToAResultWithAHugeNumber(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, stderr, runs := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hugenum"}}`)
	assert.Equal(t, map[string]int{"1": 1}, repliesByID(t, out), stderr)
	assert.Contains(t, out, `"n":1e400`, "the reply is forwarded unchanged")
	assert.Equal(t, []string{"hugenum::<nil>"}, runs, "and traced")
}

func TestMCPRemoteProxyFallsBackOnceForAnErrorBodyWithTrailingData(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, stderr, _ := runRemoteProxy(t, srv.URL+"/mcp", nil, `{"jsonrpc":"2.0","id":1,"method":"trailing","params":{}}`)
	assert.Equal(t, map[string]int{"1": 1}, repliesByID(t, out), stderr)
	assert.Contains(t, out, "remote MCP server returned HTTP 400")
}

func TestMCPRemoteProxyAnswersEveryRequestExactlyOnce(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	requests := []string{
		`{"jsonrpc":"2.0","id":"a","method":"badversion","params":{}}`,
		`{"jsonrpc":"2.0","id":"b","method":"trailing","params":{}}`,
		`{"jsonrpc":"2.0","id":"c","method":"servererror","params":{}}`,
		`{"jsonrpc":"2.0","id":"d","method":"tools/call","params":{"name":"hugenum"}}`,
		`{"jsonrpc":"2.0","id":"e","method":"tools/call","params":{"name":"dropped"}}`,
		`{"jsonrpc":"2.0","id":"f","method":"tools/call","params":{"name":"resumable"}}`,
		`{"jsonrpc":"2.0","id":"g","method":"tools/call","params":{"name":"huge"}}`,
		`{"jsonrpc":"2.0","id":"h","method":"tools/call","params":{"name":"missing"}}`,
		`{"jsonrpc":"2.0","id":"i","method":"tools/call","params":{"name":"fail"}}`,
		`{"jsonrpc":"2.0","id":"j","method":"tools/call","params":{"name":"echo","arguments":{"text":"` + strings.Repeat("c", mcpRemoteMaxMessageBytes) + `"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
	}
	out, stderr, _ := runRemoteProxy(t, srv.URL+"/mcp", nil, requests...)
	want := map[string]int{}
	for _, id := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"} {
		want[`"`+id+`"`] = 1
	}
	assert.Equal(t, want, repliesByID(t, out), stderr)
}

func TestMCPRemoteProxyMatchesRepliesThatSpellTheIDDifferently(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	out, stderr, runs := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":"abc","method":"tools/call","params":{"name":"reencode"}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"reencode"}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"wrongid"}}`,
	)
	// Replies are forwarded with the server's spelling, so count by canonical id.
	counts := map[string]int{}
	for raw, n := range repliesByID(t, out) {
		key, ok := mcpIDKey(json.RawMessage(raw))
		require.True(t, ok, raw)
		counts[key] += n
	}
	assert.Equal(t, map[string]int{"s:abc": 1, "n:7": 1, "n:8": 1}, counts, stderr)
	assert.Contains(t, out, "\"id\":\"\\u0061bc\"", "the server's bytes are forwarded unchanged")
	assert.Contains(t, out, `"id":7.0e0`)
	assert.NotContains(t, out, `"id":999`, "a reply to an id never sent is dropped")
	assert.Regexp(t, `"code":-32603[^\n]*"id":8`, out, "and the request it didn't answer gets the fallback")
	assert.ElementsMatch(t, []string{"reencode::<nil>", "reencode::<nil>", "wrongid:remote MCP server ended the response before replying:<nil>"}, runs)
}

func TestMCPRemoteProxyOutstandingSetStaysBoundedByRequestsInFlight(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	u, err := url.Parse(srv.URL + "/mcp")
	require.NoError(t, err)

	clientIn, toProxy := io.Pipe()
	fromProxy, clientOut := io.Pipe()
	p := newMCPRemoteProxy(u, nil, clientOut, io.Discard, newMCPTracer(&fakeRunSink{}, mcpRunDestination{}, io.Discard), mcpRemoteHTTPClient())
	done := make(chan error, 1)
	go func() { done <- p.run(context.Background(), clientIn) }()
	replies := bufio.NewReader(fromProxy)

	outstanding := func() int {
		p.mu.Lock()
		defer p.mu.Unlock()
		return len(p.outstanding)
	}
	for i := range 200 {
		_, err := fmt.Fprintf(toProxy, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"fail"}}`+"\n", i)
		require.NoError(t, err)
		_, err = replies.ReadBytes('\n')
		require.NoError(t, err)
	}
	assert.Equal(t, 0, outstanding(), "every answered request leaves the set")

	// A cancelled request leaves the set too, so its late reply is dropped.
	_, err = fmt.Fprint(toProxy, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"never-sent"}}`+"\n")
	require.NoError(t, err)
	p.expectReply(json.RawMessage(`"x"`))
	_, err = fmt.Fprint(toProxy, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"x"}}`+"\n")
	require.NoError(t, err)
	assert.Eventually(t, func() bool { return outstanding() == 0 }, 2*time.Second, 10*time.Millisecond)

	// A server-initiated request is relayed without touching the set. The
	// client pipe is unbuffered, so the write runs while the test reads.
	go p.writeServerMessage([]byte(`{"jsonrpc":"2.0","id":0,"method":"sampling/createMessage","params":{}}`), mcpMessage{})
	line, err := replies.ReadBytes('\n')
	require.NoError(t, err)
	assert.Contains(t, string(line), "sampling/createMessage")
	assert.Equal(t, 0, outstanding())

	require.NoError(t, toProxy.Close())
	go func() { _, _ = io.Copy(io.Discard, fromProxy) }()
	require.NoError(t, <-done)
	assert.Equal(t, 0, outstanding())
}

func TestMCPRemoteProxyExitsSoonAfterStdinClosesDuringAHangingCall(t *testing.T) {
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	defer func(grace time.Duration) { mcpRemoteShutdownGrace = grace }(mcpRemoteShutdownGrace)
	mcpRemoteShutdownGrace = 200 * time.Millisecond

	start := time.Now()
	out, _, runs := runRemoteProxy(t, srv.URL+"/mcp", nil,
		`{"jsonrpc":"2.0","id":11,"method":"tools/call","params":{"name":"hang"}}`)
	assert.Less(t, time.Since(start), 2*time.Second)
	assert.Contains(t, out, `"id":11`, "the client gets an error for the cancelled call")
	require.Len(t, runs, 1)
	assert.Contains(t, runs[0], "hang:remote MCP server request failed")
}

func TestMCPRemoteProxyRelaysJSONAndSSEAndTracesToolCalls(t *testing.T) {
	// The LangSmith key in the environment must never reach the remote server.
	t.Setenv("LANGSMITH_API_KEY", "langsmith-secret")
	server := &fakeStreamableServer{}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)

	headers := http.Header{"Authorization": {"Bearer remote-token"}}
	out, stderr, runs := runRemoteProxy(t, srv.URL+"/mcp", headers,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"fail","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"missing"}}`,
	)

	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 4, stderr)
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18","serverInfo":{"name":"remote-weather"}}}`, lines[0], "multi-line JSON arrives as one line")
	assert.Contains(t, out, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"hi"}]}}`, "SSE event relayed")
	assert.ElementsMatch(t, []string{
		"echo::remote-weather",
		"fail:" + mcpProxyToolError + ":remote-weather",
		"missing:unknown tool:remote-weather",
	}, runs)

	posts := server.posts()
	require.Len(t, posts, 5)
	for _, r := range posts {
		assert.Equal(t, "Bearer remote-token", r.Header.Get("Authorization"), "--header forwarded")
		assert.Empty(t, r.Header.Get("X-Api-Key"))
		assert.NotContains(t, fmt.Sprint(r.Header), "langsmith-secret")
	}
	assert.Empty(t, posts[0].Header.Get("Mcp-Session-Id"))
	for _, r := range posts[1:] {
		assert.Equal(t, "sess-1", r.Header.Get("Mcp-Session-Id"))
		assert.Equal(t, "2025-06-18", r.Header.Get("Mcp-Protocol-Version"))
	}
	assert.Equal(t, []string{"sess-1"}, server.deleted, "session deleted on exit")
	assert.NotContains(t, stderr, "remote-token")
}

func TestMCPRemoteProxyRefusesCrossHostRedirects(t *testing.T) {
	hit := false
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hit = true }))
	t.Cleanup(other.Close)
	redirector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/mcp", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(redirector.Close)

	out, stderr, runs := runRemoteProxy(t, redirector.URL+"/mcp", http.Header{"Authorization": {"Bearer remote-token"}},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`)

	assert.False(t, hit, "the redirect target must not receive the request or its headers")
	assert.Contains(t, out, `"id":1`)
	assert.Contains(t, out, `"error"`, "the client gets an error instead of waiting")
	require.Len(t, runs, 1)
	assert.Contains(t, runs[0], "refusing redirect to another host")
	assert.NotContains(t, stderr, "remote-token")
}

func TestParseMCPRemoteURL(t *testing.T) {
	for _, ok := range []string{"https://mcp.example.com/mcp", "http://localhost:8000/mcp", "http://127.0.0.1:8766/mcp", "http://[::1]:9000/mcp"} {
		_, err := parseMCPRemoteURL(ok)
		assert.NoError(t, err, ok)
	}
	for _, bad := range []string{"http://mcp.example.com/mcp", "ftp://x/mcp", "/mcp", "https://user:pass@mcp.example.com/mcp"} {
		_, err := parseMCPRemoteURL(bad)
		assert.Error(t, err, bad)
	}
}

func TestParseMCPRemoteHeaders(t *testing.T) {
	headers, err := parseMCPRemoteHeaders([]string{"authorization: Bearer x", "X-Team: a:b"})
	require.NoError(t, err)
	assert.Equal(t, "Bearer x", headers.Get("Authorization"))
	assert.Equal(t, "a:b", headers.Get("X-Team"))
	_, err = parseMCPRemoteHeaders([]string{"no-colon"})
	assert.Error(t, err)
}

func TestMCPProxyURLAndCommandAreMutuallyExclusive(t *testing.T) {
	_, err := executeCommand(t, "mcp", "proxy", "--url", "https://mcp.example.com/mcp", "--", "server")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "pass either --url or -- <command>, not both")

	_, err = executeCommand(t, "mcp", "proxy")
	require.Error(t, err)

	_, err = executeCommand(t, "mcp", "proxy", "--header", "A: b", "--", "server")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "--header applies only with --url")
}
