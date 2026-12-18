package mda

// Port of crates/mda/src/langsmith/agent_server/mod.rs: unauthenticated Agent
// Server thread and run operations for the terminal client.
//
// These requests go to the server `mda chat` was pointed at, a local dev
// server or a tunnel to one, on a plain HTTP client. They carry no LangSmith
// credentials, unlike (*Client).RequestAgentServer, which is for a deployed
// Agent Server and signs every request.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// agentServerConnectTimeout is the time allowed to open a connection.
const agentServerConnectTimeout = 15 * time.Second

type agentServer struct {
	http *http.Client
	// apiURL is the base URL, trailing slash trimmed.
	apiURL      string
	assistantID string
	// idleTimeout bounds the wait for the response headers and for each read
	// of the body, so a stream may run as long as it keeps sending.
	idleTimeout time.Duration
}

// pendingInterrupt is one entry of a paused run's `__interrupt__`.
type pendingInterrupt struct {
	id    string
	hasID bool
	value any
	// responseSchema is the JSON schema for the answer, when the interrupt
	// declares one (per-call HITL does), else nil. Run streams carry it, and
	// thread state does from langgraph-api 0.16.
	responseSchema any
}

func newAgentServer(apiURL, assistantID string) *agentServer {
	return &agentServer{
		http:        newUnauthenticatedHTTPClient(agentServerConnectTimeout),
		apiURL:      apiURL,
		assistantID: assistantID,
		idleTimeout: requestTimeout,
	}
}

// newUnauthenticatedHTTPClient is an HTTP client that knows nothing of the
// LangSmith credentials and refuses a redirect to another origin.
func newUnauthenticatedHTTPClient(connectTimeout time.Duration) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = (&net.Dialer{Timeout: connectTimeout, KeepAlive: 30 * time.Second}).DialContext
	// An event stream must arrive as it is sent, not as a compressed body.
	transport.DisableCompression = true
	return &http.Client{
		Transport: transport,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if initial := via[0].URL; initial.Scheme != request.URL.Scheme || initial.Host != request.URL.Host {
				return errors.New("cross-origin redirect refused")
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return nil
		},
	}
}

// setUnauthenticatedHeaders sets the only headers these requests carry besides
// the transport's own (Host, Content-Length): no Authorization, no X-Api-Key,
// no workspace.
func setUnauthenticatedHeaders(request *http.Request, hasBody bool) {
	request.Header.Set("Accept", "*/*")
	if hasBody {
		request.Header.Set("Content-Type", "application/json")
	}
	if version, ok := PackageVersion(); ok {
		request.Header.Set("User-Agent", "mda-cli/"+version)
	}
}

// idleTimeoutBody ends a response whose next bytes do not arrive in time.
type idleTimeoutBody struct {
	body     io.ReadCloser
	timer    *time.Timer
	timeout  time.Duration
	timedOut *atomic.Bool
	cancel   context.CancelFunc
}

func (b *idleTimeoutBody) Read(buffer []byte) (int, error) {
	b.timer.Reset(b.timeout)
	read, err := b.body.Read(buffer)
	b.timer.Stop()
	if err != nil && !errors.Is(err, io.EOF) && b.timedOut.Load() {
		err = errors.New("operation timed out")
	}
	return read, err
}

func (b *idleTimeoutBody) Close() error {
	b.timer.Stop()
	err := b.body.Close()
	b.cancel()
	return err
}

// send performs one request. The caller closes the response body, which also
// releases the request.
func (s *agentServer) send(ctx context.Context, method, path string, payload any) (*http.Response, error) {
	var body io.Reader
	if payload != nil {
		encoded, err := serdeJSONCompact(payload)
		if err != nil {
			return nil, err
		}
		body = strings.NewReader(encoded)
	}
	requestCtx, cancel := context.WithCancel(ctx)
	request, err := http.NewRequestWithContext(requestCtx, method, s.apiURL+path, body)
	if err != nil {
		cancel()
		return nil, s.connectionError(err)
	}
	setUnauthenticatedHeaders(request, payload != nil)
	timedOut := &atomic.Bool{}
	timer := time.AfterFunc(s.idleTimeout, func() {
		timedOut.Store(true)
		cancel()
	})
	response, err := s.http.Do(request)
	timer.Stop()
	if err != nil {
		cancel()
		switch {
		case ctx.Err() != nil:
			// Ctrl-C while the request was in flight.
			return nil, errCancelled
		case timedOut.Load():
			err = fmt.Errorf("%s %s: operation timed out", method, s.apiURL+path)
		}
		return nil, s.connectionError(err)
	}
	response.Body = &idleTimeoutBody{body: response.Body, timer: timer, timeout: s.idleTimeout, timedOut: timedOut, cancel: cancel}
	return response, nil
}

func (s *agentServer) post(ctx context.Context, path string, payload any) (*http.Response, error) {
	return s.send(ctx, http.MethodPost, path, payload)
}

func (s *agentServer) get(ctx context.Context, path string) (*http.Response, error) {
	return s.send(ctx, http.MethodGet, path, nil)
}

// wsaeConnRefused is Windows' "connection refused", which the syscall
// package's portable ECONNREFUSED does not match there.
const wsaeConnRefused = syscall.Errno(10061)

func (s *agentServer) connectionError(err error) error {
	// TLS failures also count as connection errors. A dev server only helps
	// when no process accepts the connection.
	refused := errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, wsaeConnRefused)
	if refused && isLocalURL(s.apiURL) {
		// Reaching here means a URL was named: without one `mda chat` looks
		// for a running server before it sends anything.
		return exitcode.WithCode(fmt.Errorf(
			"Nothing is serving %s. Start it with `mda dev`, or run `mda chat` without "+
				"`--url` to have it start one.", s.apiURL), exitcode.Unavailable)
	}
	return fmt.Errorf("failed to reach the Agent Server: %w", err)
}

// ensureThread creates the thread, or adopts requested when it already
// exists. requested is nil for a new thread.
func (s *agentServer) ensureThread(ctx context.Context, requested *string) (string, error) {
	var response *http.Response
	var err error
	if requested != nil {
		id := strings.TrimSpace(*requested)
		if _, parseErr := uuid.Parse(id); parseErr != nil {
			return "", exitcode.WithCode(fmt.Errorf("--thread must be a UUID (got %s)", rustDebugString(id)), exitcode.Input)
		}
		response, err = s.get(ctx, "/threads/"+id)
	} else {
		response, err = s.post(ctx, "/threads", NewOrderedObject())
	}
	if err != nil {
		return "", err
	}
	value, err := readAgentServerJSON(ctx, response)
	if err != nil {
		return "", err
	}
	id, ok := jsonStringField(value, "thread_id")
	if !ok {
		return "", errors.New("the Agent Server did not return a thread_id")
	}
	parsed, err := uuid.Parse(id)
	if err != nil {
		return "", fmt.Errorf("the Agent Server returned an invalid thread_id: %w", err)
	}
	return parsed.String(), nil
}

// threadInterrupts loads pending decisions without advancing or changing the
// thread.
func (s *agentServer) threadInterrupts(ctx context.Context, threadID string) ([]pendingInterrupt, error) {
	state, err := s.threadState(ctx, threadID)
	if err != nil {
		return nil, err
	}
	return stateInterrupts(state), nil
}

func (s *agentServer) threadState(ctx context.Context, threadID string) (any, error) {
	response, err := s.get(ctx, "/threads/"+threadID+"/state")
	if err != nil {
		return nil, err
	}
	return readAgentServerJSON(ctx, response)
}

// threadValues snapshots message history before a run so final state is not
// mistaken for newly generated output.
func (s *agentServer) threadValues(ctx context.Context, threadID string) (any, error) {
	state, err := s.threadState(ctx, threadID)
	if err != nil {
		return nil, err
	}
	values, _ := jsonField(state, "values")
	return values, nil
}

// runStream is the typed events of one run, read as they arrive.
type runStream struct {
	ctx      context.Context
	events   *sseReader
	body     io.Closer
	previous any
}

// next returns the next event; ok is false once the stream has ended.
func (r *runStream) next() (event runEvent, ok bool, err error) {
	raw, ok, err := r.events.next()
	if err != nil {
		if r.ctx.Err() != nil {
			return runEvent{}, false, errCancelled
		}
		return runEvent{}, false, err
	}
	if !ok {
		return runEvent{}, false, nil
	}
	event, err = decodeRunEvent(raw, r.previous)
	return event, err == nil, err
}

func (r *runStream) close() { _ = r.body.Close() }

// streamRun snapshots history and opens a typed run stream. Rendering and
// user decisions belong to the caller; wire formats and reply detection stay
// here. The caller closes the stream.
func (s *agentServer) streamRun(ctx context.Context, threadID string, body *OrderedObject) (*runStream, error) {
	previous, err := s.threadValues(ctx, threadID)
	if err != nil {
		return nil, err
	}
	body.Set("assistant_id", s.assistantID)
	body.Set("stream_mode", []any{"messages-tuple", "values"})
	response, err := s.post(ctx, "/threads/"+threadID+"/runs/stream", body)
	if err != nil {
		return nil, err
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		text, _ := io.ReadAll(response.Body)
		_ = response.Body.Close()
		return nil, agentServerResponseError(response.StatusCode, text)
	}
	return &runStream{ctx: ctx, events: newSSEReader(response.Body), body: response.Body, previous: previous}, nil
}

func isLocalURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return false
	}
	host := parsed.Hostname()
	if strings.EqualFold(strings.TrimRight(host, "."), "localhost") {
		return true
	}
	address := net.ParseIP(host)
	return address != nil && address.IsLoopback()
}

// agentServerResponseError turns a failed Agent Server response into an error.
//
// A rejected credential gets its own explanation, because `mda chat` never
// sends one: the cause is almost always a URL naming a deployment instead of
// a local dev server, and the bare status leaves the author to work that out.
// A tunnel to a local server still authenticates, so the URL cannot be
// screened up front, only its answer can.
func agentServerResponseError(status int, body []byte) error {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return client.WithHTTPStatus(fmt.Errorf(
			"The Agent Server rejected the request as unauthenticated (%d %s). "+
				"`mda chat` sends no credentials, so it reaches only a local `mda dev` "+
				"server or a tunnel to one. Chat with a deployed agent in Studio.",
			status, http.StatusText(status)), status)
	}
	return hostbackend.NewAPIError(status, body)
}

func readAgentServerJSON(ctx context.Context, response *http.Response) (any, error) {
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errCancelled
		}
		return nil, fmt.Errorf("failed to read the Agent Server response: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, agentServerResponseError(response.StatusCode, text)
	}
	value, err := parseSerdeJSON(string(text))
	if err != nil {
		return nil, fmt.Errorf("failed to decode the Agent Server response: %w", err)
	}
	return value, nil
}

// stateInterrupts reads a state snapshot's interrupts. Snapshots carry them on
// tasks; some versions also expose them at the top level. One representation
// is chosen so each interrupt is asked once.
func stateInterrupts(state any) []pendingInterrupt {
	topLevel, _ := jsonField(state, "interrupts")
	if found := parseInterrupts(topLevel, nil); len(found) > 0 {
		return found
	}
	var fromTasks []pendingInterrupt
	tasks, _ := jsonArrayField(state, "tasks")
	for _, task := range tasks {
		interrupts, _ := jsonField(task, "interrupts")
		var fallback *string
		if id, ok := jsonStringField(task, "id"); ok {
			fallback = &id
		}
		fromTasks = append(fromTasks, parseInterrupts(interrupts, fallback)...)
	}
	if len(fromTasks) > 0 {
		return fromTasks
	}
	values, ok := jsonField(state, "values")
	if !ok {
		return nil
	}
	return pendingInterrupts(values)
}

// pendingInterrupts reads `__interrupt__`, which arrives as a flat list, or
// keyed by task id.
func pendingInterrupts(values any) []pendingInterrupt {
	raw, _ := jsonField(values, "__interrupt__")
	return parseInterrupts(raw, nil)
}

func parseInterrupts(raw any, fallbackID *string) []pendingInterrupt {
	type keyed struct {
		fallback *string
		entry    any
	}
	var entries []keyed
	switch raw := raw.(type) {
	case []any:
		for _, entry := range raw {
			entries = append(entries, keyed{fallbackID, entry})
		}
	case *OrderedObject:
		for _, key := range raw.keys {
			if list, ok := raw.values[key].([]any); ok {
				for _, entry := range list {
					entries = append(entries, keyed{&key, entry})
				}
			} else {
				entries = append(entries, keyed{&key, raw.values[key]})
			}
		}
	}
	var parsed []pendingInterrupt
	for _, item := range entries {
		pending := pendingInterrupt{}
		if id, _ := jsonStringField(item.entry, "id"); id != "" {
			pending.id, pending.hasID = id, true
		} else if item.fallback != nil {
			pending.id, pending.hasID = *item.fallback, true
		}
		if value, ok := jsonField(item.entry, "value"); ok {
			pending.value = value
		} else {
			pending.value = item.entry
		}
		pending.responseSchema, _ = jsonField(item.entry, "response_schema")
		parsed = append(parsed, pending)
	}
	return parsed
}
