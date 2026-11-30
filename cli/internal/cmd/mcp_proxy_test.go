package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRunSink struct {
	mu   sync.Mutex
	runs []*langsmith.RunCreate
}

func (s *fakeRunSink) CreateRun(run *langsmith.RunCreate) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append(s.runs, run)
	return nil
}

func (s *fakeRunSink) all() []*langsmith.RunCreate {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*langsmith.RunCreate(nil), s.runs...)
}

// fakeMCPServerEnv makes the test binary act as a stdio MCP server (see
// TestMain), so the proxy tests run a real child process.
const fakeMCPServerEnv = "LANGSMITH_TEST_FAKE_MCP_SERVER"

// fakeMCPServer answers initialize and tools/call: "echo" succeeds, "fail"
// returns an isError result, and any other tool is a JSON-RPC error.
func fakeMCPServer(in io.Reader, out io.Writer) {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64<<10), 64<<20)
	for scanner.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			} `json:"params"`
		}
		if json.Unmarshal(scanner.Bytes(), &req) != nil || len(req.ID) == 0 {
			continue
		}
		var resp string
		switch {
		case req.Method == "initialize":
			resp = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"serverInfo":{"name":"fake-server","version":"1"}}}`, req.ID)
		case req.Params.Name == "echo":
			text, _ := json.Marshal(req.Params.Arguments["text"])
			resp = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":%s}]}}`, req.ID, text)
		case req.Params.Name == "fail":
			resp = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"boom"}],"isError":true}}`, req.ID)
		default:
			resp = fmt.Sprintf(`{"jsonrpc":"2.0","id":%s,"error":{"code":-32602,"message":"unknown tool"}}`, req.ID)
		}
		fmt.Fprintln(out, resp)
	}
}

func runProxyAgainstFakeServer(t *testing.T, requests []string, dest mcpRunDestination) (string, []*langsmith.RunCreate) {
	t.Helper()
	t.Setenv(fakeMCPServerEnv, "1")
	sink := &fakeRunSink{}
	var out, stderr bytes.Buffer
	in := strings.NewReader(strings.Join(requests, "\n") + "\n")
	err := runMCPProxy(context.Background(), []string{os.Args[0]}, in, &out, &stderr, newMCPTracer(sink, dest, &stderr))
	require.NoError(t, err, stderr.String())
	return out.String(), sink.all()
}

func TestMCPProxyRelaysMessagesAndTracesToolCalls(t *testing.T) {
	requests := []string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`,
		`{"jsonrpc":"2.0","id":"three","method":"tools/call","params":{"name":"fail","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"missing"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list"}`,
	}
	out, runs := runProxyAgainstFakeServer(t, requests, mcpRunDestination{name: "my-mcp"})

	lines := strings.Split(strings.TrimSpace(out), "\n")
	require.Len(t, lines, 5, "every server response reaches the client")
	assert.JSONEq(t, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"hi"}]}}`, lines[1])

	require.Len(t, runs, 3, "one run per tools/call, none for other methods")
	byName := map[string]*langsmith.RunCreate{}
	for _, run := range runs {
		byName[run.Name] = run
		assert.Equal(t, "tool", run.RunType)
		assert.Equal(t, "my-mcp", run.SessionName)
		assert.Equal(t, run.ID, run.TraceID, "each call is its own trace")
		assert.True(t, strings.HasSuffix(run.DottedOrder, run.ID.String()))
		assert.False(t, run.EndTime.Before(run.StartTime))
		assert.Equal(t, map[string]any{"ls_integration": "mcp", "mcp_server": "fake-server"}, run.Extra["metadata"])
	}

	echo := byName["echo"]
	require.NotNil(t, echo)
	assert.Empty(t, echo.Error)
	assert.Equal(t, "echo", echo.Inputs["name"])
	assert.JSONEq(t, `{"text":"hi"}`, string(echo.Inputs["arguments"].(json.RawMessage)))
	assert.Equal(t, []any{map[string]any{"type": "text", "text": "hi"}}, echo.Outputs["content"])

	assert.Equal(t, mcpProxyToolError, byName["fail"].Error)
	assert.Equal(t, true, byName["fail"].Outputs["isError"])

	assert.Equal(t, "unknown tool", byName["missing"].Error)
	assert.NotContains(t, byName["missing"].Inputs, "arguments")
}

func TestMCPProxyTracesToProjectID(t *testing.T) {
	id := uuid.New()
	_, runs := runProxyAgainstFakeServer(t, []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"x"}}}`,
	}, mcpRunDestination{id: &id})
	require.Len(t, runs, 1)
	assert.Empty(t, runs[0].SessionName)
	assert.Equal(t, &id, runs[0].SessionID)
	assert.NotContains(t, runs[0].Extra["metadata"], "mcp_server", "no initialize, so no server name")
}

func TestMCPProxyWithoutCredentialsRelaysUntraced(t *testing.T) {
	t.Setenv(fakeMCPServerEnv, "1")
	var out, stderr bytes.Buffer
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"x"}}}` + "\n")
	require.NoError(t, runMCPProxy(context.Background(), []string{os.Args[0]}, in, &out, &stderr, newMCPTracer(nil, mcpRunDestination{}, &stderr)))
	assert.Contains(t, out.String(), `"text":"x"`)
}

func TestMCPTracerIgnoresServerRequestsWithClientIDs(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"echo"}}`))
	// A sampling request from the server can reuse the number 7 in its own ID space.
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":7,"method":"sampling/createMessage","params":{}}`))
	assert.Empty(t, sink.all())
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":7,"result":{"content":[]}}`))
	assert.Len(t, sink.all(), 1)
}

func TestMCPTracerReadsServerNameFromResultMeta(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo"}}`))
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":1,"result":{"_meta":{"io.modelcontextprotocol/serverInfo":{"name":"weather"}},"content":[]}}`))
	runs := sink.all()
	require.Len(t, runs, 1)
	assert.Equal(t, "weather", runs[0].Extra["metadata"].(map[string]any)["mcp_server"])
}

func TestMCPTracerBoundsPendingCallsByEvictingTheOldest(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	for i := range mcpProxyMaxPending + 10 {
		tracer.observeClient(fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"echo"}}`, i))
	}
	assert.Len(t, tracer.pending, mcpProxyMaxPending)
	// The newest call is still tracked, so its response is traced.
	tracer.observeServer(fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%d,"result":{}}`, mcpProxyMaxPending+9))
	assert.Len(t, sink.all(), 1)
}

func TestMCPTracerForgetsCancelledCalls(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":"a1","method":"tools/call","params":{"name":"slow"}}`))
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"a1","reason":"user"}}`))
	assert.Empty(t, tracer.pending)
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":"a1","result":{}}`))
	assert.Empty(t, sink.all())
}

// respondingWriter stands in for a server that answers a request before the
// write that delivered it returns.
type respondingWriter struct {
	tracer   *mcpTracer
	response string
	err      error
}

func (w *respondingWriter) Write(p []byte) (int, error) {
	w.tracer.observeServer([]byte(w.response))
	return len(p), w.err
}

func TestMCPProxyTracesAResponseHandledBeforeTheRequestWriteReturns(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	request := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"fast"}}}` + "\n"
	w := &respondingWriter{tracer: tracer, response: `{"jsonrpc":"2.0","id":2,"result":{"content":[]}}`}
	relayMCPMessages(strings.NewReader(request), w, tracer.observeClient)
	runs := sink.all()
	require.Len(t, runs, 1)
	assert.Equal(t, "echo", runs[0].Name)
	assert.Empty(t, tracer.pending)
}

func TestMCPProxyForgetsARequestWhoseWriteFails(t *testing.T) {
	tracer := newMCPTracer(&fakeRunSink{}, mcpRunDestination{}, io.Discard)
	request := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo"}}` + "\n"
	// The response names another ID, so only the undo can clear ID 2.
	w := &respondingWriter{tracer: tracer, response: `{"jsonrpc":"2.0","id":99,"result":{}}`, err: io.ErrClosedPipe}
	relayMCPMessages(strings.NewReader(request), w, tracer.observeClient)
	assert.Empty(t, tracer.pending)
}

func TestRelayMCPMessagesForwardsOversizedLinesUnobserved(t *testing.T) {
	big := `{"jsonrpc":"2.0","id":1,"result":{"text":"` + strings.Repeat("a", mcpProxyMaxMessageBytes) + `"}}`
	input := big + "\n" + `{"jsonrpc":"2.0","id":2,"result":{}}` + "\n" + `{"partial":true}`
	var out bytes.Buffer
	var observed []string
	relayMCPMessages(strings.NewReader(input), &out, func(line []byte) func() {
		observed = append(observed, string(line))
		return nil
	})
	assert.Equal(t, input, out.String(), "bytes pass through unchanged")
	assert.Equal(t, []string{`{"jsonrpc":"2.0","id":2,"result":{}}` + "\n", `{"partial":true}`}, observed)
}

func TestMCPProxyTracesLargeCallsWithoutTheirBodies(t *testing.T) {
	t.Setenv(fakeMCPServerEnv, "1")
	sink := &fakeRunSink{}
	var out, stderr bytes.Buffer
	text := strings.Repeat("z", 5<<20)
	request := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo","arguments":{"text":"` + text + `"}}}`
	in := strings.NewReader(request + "\n")
	tracer := newMCPTracer(sink, mcpRunDestination{}, &stderr)
	require.NoError(t, runMCPProxy(context.Background(), []string{os.Args[0]}, in, &out, &stderr, tracer))

	assert.Contains(t, out.String(), text, "the 5 MiB reply is forwarded")
	assert.Empty(t, tracer.pending, "the reply closes the call")
	runs := sink.all()
	require.Len(t, runs, 1)
	assert.Equal(t, map[string]any{"name": "echo", "truncated": true, "bytes": len(request) + 1}, runs[0].Inputs, "the line includes its newline")
	assert.Equal(t, true, runs[0].Outputs["truncated"])
	assert.Greater(t, runs[0].Outputs["bytes"], 5<<20)
	assert.Empty(t, runs[0].Error)
}

func TestMCPTracerBoundsHeldArgumentBytes(t *testing.T) {
	tracer := newMCPTracer(&fakeRunSink{}, mcpRunDestination{}, io.Discard)
	args := strings.Repeat("q", 3<<20)
	for i := range 30 {
		tracer.observeClient(fmt.Appendf(nil, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"echo","arguments":{"a":"%s"}}}`, i, args))
	}
	assert.LessOrEqual(t, tracer.pendingBytes, mcpProxyMaxPendingBytes)
	assert.Less(t, len(tracer.pending), 30, "the oldest calls are evicted")
}

func TestMCPIDKey(t *testing.T) {
	same := [][]string{
		{`"abc"`, `"\u0061bc"`, ` "abc" `, `"a\u0062c"`},
		{`1`, `1.0`, `1e0`, `10e-1`, `0.1e1`},
		{`-3`, `-3.00`, `-0.3E1`},
	}
	keys := map[string]bool{}
	for _, group := range same {
		want, ok := mcpIDKey(json.RawMessage(group[0]))
		require.True(t, ok, group[0])
		for _, raw := range group[1:] {
			got, ok := mcpIDKey(json.RawMessage(raw))
			require.True(t, ok, raw)
			assert.Equal(t, want, got, raw)
		}
		keys[want] = true
	}
	stringOne, _ := mcpIDKey(json.RawMessage(`"1"`))
	assert.False(t, keys[stringOne], `the string "1" is not the number 1`)
	for _, none := range []string{``, `null`, `true`, `{}`, `[1]`} {
		_, ok := mcpIDKey(json.RawMessage(none))
		assert.False(t, ok, none)
	}
	// A huge exponent isn't expanded; the id still matches its own spelling.
	k1, ok := mcpIDKey(json.RawMessage(`1e999999999`))
	require.True(t, ok)
	k2, _ := mcpIDKey(json.RawMessage(`1e999999999`))
	assert.Equal(t, k1, k2)
}

func TestMCPTracerMatchesRepliesThatSpellTheIDDifferently(t *testing.T) {
	sink := &fakeRunSink{}
	tracer := newMCPTracer(sink, mcpRunDestination{}, io.Discard)
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":"abc","method":"tools/call","params":{"name":"a"}}`))
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"b"}}`))
	tracer.observeClient([]byte(`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"c"}}`))
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":"\u0061bc","result":{}}`))
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":7.0,"result":{}}`))
	tracer.observeServer([]byte(`{"jsonrpc":"2.0","id":"8","result":{}}`))
	var names []string
	for _, run := range sink.all() {
		names = append(names, run.Name)
	}
	assert.ElementsMatch(t, []string{"a", "b"}, names, `"8" (a string) does not answer 8 (a number)`)
	assert.Len(t, tracer.pending, 1)
}

func TestMCPProxyDestination(t *testing.T) {
	dest, err := mcpProxyDestination("my-mcp", "")
	require.NoError(t, err)
	assert.Equal(t, mcpRunDestination{name: "my-mcp"}, dest)

	_, err = mcpProxyDestination("", "not-a-uuid")
	require.Error(t, err)
}
