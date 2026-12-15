package mda

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"syscall"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func TestLocalURLDetectionDoesNotMatchRemoteNames(t *testing.T) {
	for _, url := range []string{
		"http://localhost:2024",
		"http://LOCALHOST.:2024",
		"http://127.0.0.1:2024",
		"http://127.0.0.2:2024",
		"http://[::1]:2024",
	} {
		if !isLocalURL(url) {
			t.Errorf("%s is local", url)
		}
	}
	for _, url := range []string{
		"http://localhost.example.com",
		"http://example.com/localhost",
		"http://192.168.1.1",
		"bad url",
	} {
		if isLocalURL(url) {
			t.Errorf("%s is not local", url)
		}
	}
}

func TestLocalTLSFailureDoesNotSuggestStartingDev(t *testing.T) {
	// A plain HTTP server answers the TLS hello with something that is not
	// TLS: the connection was accepted, so no dev server is missing.
	plain := httptest.NewServer(http.NotFoundHandler())
	defer plain.Close()
	server := newAgentServer(strings.Replace(plain.URL, "http://", "https://", 1), "agent")
	_, err := server.ensureThread(context.Background(), nil)
	if err == nil {
		t.Fatal("a TLS failure was accepted")
	}
	if strings.Contains(err.Error(), "mda dev") || !strings.HasPrefix(err.Error(), "failed to reach the Agent Server: ") {
		t.Fatalf("got %q", err)
	}
}

func closedLocalURL(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + listener.Addr().String()
	_ = listener.Close()
	return url
}

func TestLocalConnectionFailureExplainsHowToStartDev(t *testing.T) {
	url := closedLocalURL(t)
	server := newAgentServer(url, "agent")
	thread := "11111111-1111-4111-8111-111111111111"
	for _, requested := range []*string{nil, &thread} {
		_, err := server.ensureThread(context.Background(), requested)
		if err == nil {
			t.Fatal("a closed port answered")
		}
		message := err.Error()
		if !strings.HasPrefix(message, "Nothing is serving "+url+".") || !strings.Contains(message, "`mda dev`") || !strings.Contains(message, "--url") {
			t.Fatalf("got %q", message)
		}
		if code := exitcode.For(err); code != exitcode.Unavailable {
			t.Fatalf("exit code %d", code)
		}
	}
	remote := newAgentServer("https://example.com", "agent")
	err := remote.connectionError(&net.OpError{Op: "dial", Err: syscall.ECONNREFUSED})
	if strings.Contains(err.Error(), "mda dev") {
		t.Fatalf("got %q", err)
	}
}

// A deployment answers, so this is not a connection failure: it is the one
// status that means "you sent no credentials", and the bare 401 would leave
// the author to work that out.
func TestAnUnauthenticatedResponseExplainsThatChatSendsNoCredentials(t *testing.T) {
	for _, status := range []int{401, 403} {
		err := agentServerResponseError(status, []byte(`{"detail": "Unauthorized"}`))
		message := err.Error()
		if !strings.Contains(message, "sends no credentials") || !strings.Contains(message, "Studio") {
			t.Fatalf("got %q", message)
		}
		if code := exitcode.For(err); code != exitcode.Auth {
			t.Fatalf("exit code %d", code)
		}
	}
	want := "The Agent Server rejected the request as unauthenticated (401 Unauthorized). " +
		"`mda chat` sends no credentials, so it reaches only a local `mda dev` server or a tunnel to one. " +
		"Chat with a deployed agent in Studio."
	if got := agentServerResponseError(401, nil).Error(); got != want {
		t.Fatalf("got %q", got)
	}
}

// Every other status keeps the server's own explanation.
func TestOtherFailuresKeepTheServerDetail(t *testing.T) {
	message := agentServerResponseError(404, []byte(`{"detail": "Thread not found"}`)).Error()
	if !strings.Contains(message, "Thread not found") || strings.Contains(message, "sends no credentials") {
		t.Fatalf("got %q", message)
	}
}

func TestPendingInterruptsAcceptsListAndTaskKeyedShapes(t *testing.T) {
	flat := chatJSON(t, `{"__interrupt__":[{"id":"i1","value":{"q":1}}]}`)
	want := []pendingInterrupt{{id: "i1", hasID: true, value: chatJSON(t, `{"q":1}`)}}
	if got := pendingInterrupts(flat); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	keyed := chatJSON(t, `{"__interrupt__":{"task":[{"value":"ask"}]}}`)
	want = []pendingInterrupt{{id: "task", hasID: true, value: "ask"}}
	if got := pendingInterrupts(keyed); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	if got := pendingInterrupts(chatJSON(t, `{"messages":[]}`)); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestPendingInterruptsKeepTheResponseSchema(t *testing.T) {
	schema := `{"oneOf":[{"properties":{"type":{"const":"approve"}}}]}`
	parsed := pendingInterrupts(chatJSON(t, `{"__interrupt__":[
		{"id":"i1","value":{"type":"tool_approval"},"response_schema":`+schema+`},
		{"id":"i2","value":"ask","response_schema":null}]}`))
	if !reflect.DeepEqual(parsed[0].responseSchema, chatJSON(t, schema)) {
		t.Fatalf("got %+v", parsed[0].responseSchema)
	}
	if parsed[1].responseSchema != nil {
		t.Fatalf("got %+v", parsed[1].responseSchema)
	}
}

func TestConcurrentInterruptsKeepKeysAndPreferExplicitIDs(t *testing.T) {
	parsed := pendingInterrupts(chatJSON(t, `{"__interrupt__":{
		"task-a":[{"value":"first"}],
		"task-b":{"id":"interrupt-b","value":"second"}}}`))
	want := []pendingInterrupt{
		{id: "task-a", hasID: true, value: "first"},
		{id: "interrupt-b", hasID: true, value: "second"},
	}
	if !reflect.DeepEqual(parsed, want) {
		t.Fatalf("got %+v", parsed)
	}
	fromTasks := stateInterrupts(chatJSON(t, `{"tasks":[{"id":"task-a","interrupts":[{"value":"first"}]}]}`))
	if !reflect.DeepEqual(fromTasks, want[:1]) {
		t.Fatalf("got %+v", fromTasks)
	}
}

func TestStateRecoversInterruptsFromTasksTopLevelOrValuesWithoutDuplicates(t *testing.T) {
	interrupt := `{"id":"i1","value":{"question":"Proceed?"}}`
	want := []pendingInterrupt{{id: "i1", hasID: true, value: chatJSON(t, `{"question":"Proceed?"}`)}}
	for _, state := range []string{
		`{"tasks":[{"interrupts":[` + interrupt + `]}]}`,
		`{"interrupts":[` + interrupt + `]}`,
		`{"values":{"__interrupt__":{"task":[` + interrupt + `]}}}`,
		`{"interrupts":[` + interrupt + `],"tasks":[{"interrupts":[` + interrupt + `]}]}`,
	} {
		if got := stateInterrupts(chatJSON(t, state)); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %+v", state, got)
		}
	}
	if got := stateInterrupts(chatJSON(t, `{"values":null,"tasks":[]}`)); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

// The Agent Server is a local dev server or a tunnel to one, never the
// LangSmith the langsmith CLI signed in to: its requests carry no credentials
// and nothing that names a workspace.
func TestAgentServerRequestsCarryNoCredentials(t *testing.T) {
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_testfake")
	t.Setenv(RuntimeVersionEnv, "9.9.9")
	var seen []http.Header
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Clone())
		switch {
		case strings.HasSuffix(r.URL.Path, "/runs/stream"):
			_, _ = w.Write([]byte("event: end\ndata: null\n\n"))
		case strings.HasSuffix(r.URL.Path, "/state"):
			_, _ = w.Write([]byte(`{"values":{}}`))
		default:
			_, _ = w.Write([]byte(`{"thread_id":"11111111-1111-4111-8111-111111111111"}`))
		}
	}))
	defer backend.Close()
	if !devServerIsUp(context.Background(), backend.URL) {
		t.Fatal("the server did not answer /ok")
	}
	server := newAgentServer(backend.URL, "agent")
	thread, err := server.ensureThread(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := server.streamRun(context.Background(), thread, orderedObjectOf("input", NewOrderedObject()))
	if err != nil {
		t.Fatal(err)
	}
	stream.close()
	if len(seen) != 4 {
		t.Fatalf("saw %d requests", len(seen))
	}
	for _, headers := range seen {
		for name := range headers {
			switch name {
			case "Accept", "User-Agent", "Content-Type", "Content-Length":
			default:
				t.Errorf("unexpected header %s", name)
			}
		}
		if got := headers.Get("User-Agent"); got != "mda-cli/9.9.9" {
			t.Errorf("User-Agent %q", got)
		}
		if got := headers.Get("Accept"); got != "*/*" {
			t.Errorf("Accept %q", got)
		}
	}
}

func TestAgentServerStreamIsCancelledWithItsContext(t *testing.T) {
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/state") {
			_, _ = w.Write([]byte(`{"values":{}}`))
			return
		}
		_, _ = w.Write([]byte("event: metadata\ndata: {}\n\n"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer backend.Close()
	defer close(release)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stream, err := newAgentServer(backend.URL, "agent").streamRun(ctx, "t", NewOrderedObject())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.close()
	if event, ok, err := stream.next(); err != nil || !ok || event.kind != runEventIgnored {
		t.Fatalf("got %+v, %v, %v", event, ok, err)
	}
	cancel()
	if _, _, err := stream.next(); !errors.Is(err, errCancelled) {
		t.Fatalf("got %v", err)
	}
}

func TestAgentServerStreamTimesOutWhenItGoesQuiet(t *testing.T) {
	release := make(chan struct{})
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/state") {
			_, _ = w.Write([]byte(`{"values":{}}`))
			return
		}
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer backend.Close()
	defer close(release)
	server := newAgentServer(backend.URL, "agent")
	server.idleTimeout = 50 * 1e6
	stream, err := server.streamRun(context.Background(), "t", NewOrderedObject())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.close()
	_, _, err = stream.next()
	if err == nil || err.Error() != "failed to read the event stream: operation timed out" {
		t.Fatalf("got %v", err)
	}
}
