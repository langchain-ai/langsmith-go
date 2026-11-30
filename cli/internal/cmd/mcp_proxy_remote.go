package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	// mcpRemoteMaxMessageBytes caps one message forwarded either way (a client
	// line, a JSON body, an SSE event), so a misbehaving server or client can't
	// grow memory without limit. Tool calls over mcpProxyMaxInspectBytes are
	// traced without their bodies, as with a stdio server.
	mcpRemoteMaxMessageBytes = mcpProxyMaxMessageBytes
	// mcpRemoteRejectPrefixBytes is how much of an over-limit client line is
	// kept to find the request ID to answer.
	mcpRemoteRejectPrefixBytes = 4 << 10
	// mcpRemoteDeleteTimeout bounds the best-effort session DELETE on exit.
	mcpRemoteDeleteTimeout = 5 * time.Second
)

// parseMCPRemoteURL accepts an https URL, or http for a loopback host, so the
// remote server's headers never cross the network in clear text.
func parseMCPRemoteURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("--url must be an absolute http(s) URL")
	}
	if u.User != nil {
		return nil, errors.New("--url must not contain credentials; pass them with --header")
	}
	if u.Scheme == "http" && !isLoopbackHost(u.Hostname()) {
		return nil, errors.New("--url must use https unless the host is localhost or 127.0.0.1")
	}
	return u, nil
}

// parseMCPRemoteHeaders parses repeated "Name: value" flags.
func parseMCPRemoteHeaders(values []string) (http.Header, error) {
	headers := http.Header{}
	for _, v := range values {
		name, value, ok := strings.Cut(v, ":")
		name = strings.TrimSpace(name)
		if !ok || name == "" || strings.ContainsAny(name, " \t\r\n") {
			return nil, fmt.Errorf("--header must be 'Name: value', got a header named %q", name)
		}
		value = strings.TrimSpace(value)
		if strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("--header %s: value must be one line", name)
		}
		headers.Add(textproto.CanonicalMIMEHeaderKey(name), value)
	}
	return headers, nil
}

// mcpRemoteHTTPClient refuses redirects to another scheme or host, so the
// remote server's headers only ever reach the origin the user named.
func mcpRemoteHTTPClient() *http.Client {
	return &http.Client{
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != via[0].URL.Scheme || req.URL.Host != via[0].URL.Host {
				return fmt.Errorf("refusing redirect to another host (%s)", req.URL.Host)
			}
			return nil
		},
	}
}

// mcpRemoteProxy relays stdio JSON-RPC from the client to a streamable HTTP
// MCP server and the server's messages back to the client.
type mcpRemoteProxy struct {
	url     *url.URL
	headers http.Header
	http    *http.Client
	tracer  *mcpTracer
	stderr  io.Writer

	outMu sync.Mutex
	out   io.Writer

	mu              sync.Mutex
	sessionID       string
	protocolVersion string
	initializeID    string
	streamStarted   bool
	// outstanding holds the IDs of client requests still awaiting a reply.
	// A response or fallback error is forwarded only while its ID is here, and
	// forwarding removes it, so each request gets exactly one reply and the set
	// never outgrows the requests in flight.
	outstanding map[string]struct{}
}

// mcpRemoteShutdownGrace is how long calls still in flight get to finish after
// the client closes stdin, before the proxy cancels them and ends the session.
var mcpRemoteShutdownGrace = 2 * time.Second

func runMCPRemoteProxy(ctx context.Context, u *url.URL, headers http.Header, clientIn io.Reader, clientOut, stderr io.Writer, tracer *mcpTracer, httpClient *http.Client) error {
	return newMCPRemoteProxy(u, headers, clientOut, stderr, tracer, httpClient).run(ctx, clientIn)
}

func newMCPRemoteProxy(u *url.URL, headers http.Header, clientOut, stderr io.Writer, tracer *mcpTracer, httpClient *http.Client) *mcpRemoteProxy {
	return &mcpRemoteProxy{url: u, headers: headers, http: httpClient, tracer: tracer, stderr: stderr, out: clientOut, outstanding: map[string]struct{}{}}
}

func (p *mcpRemoteProxy) run(ctx context.Context, clientIn io.Reader) error {
	stderr := p.stderr
	httpCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	lines := make(chan []byte)
	stdinClosed := make(chan struct{})
	go func() {
		defer close(lines)
		defer close(stdinClosed)
		r := bufio.NewReaderSize(clientIn, 64<<10)
		for {
			line, skipped, err := readClientMessage(r)
			if skipped != nil {
				// One message over the limit doesn't end the session.
				p.rejectOversized(skipped)
			} else if len(bytes.TrimSpace(line)) > 0 {
				select {
				case lines <- line:
				case <-httpCtx.Done():
					return
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					fmt.Fprintf(stderr, "langsmith mcp proxy: %v\n", err)
				}
				return
			}
		}
	}()
	finished := make(chan struct{})
	defer close(finished)
	grace := mcpRemoteShutdownGrace
	go func() {
		select {
		case <-stdinClosed:
		case <-finished:
			return
		}
		select {
		case <-time.After(grace):
			cancel()
		case <-finished:
		}
	}()

	// POSTs go out one at a time, in the client's order, because servers rely
	// on it (notifications/initialized before tools/list, a call before its
	// cancellation). Only response bodies are read concurrently, so a long
	// call or stream doesn't hold up the next message.
	var bodies sync.WaitGroup
loop:
	for {
		select {
		case <-httpCtx.Done():
			break loop
		case line, ok := <-lines:
			if !ok {
				break loop
			}
			var msg mcpMessage
			_ = json.Unmarshal(line, &msg)
			// Later requests need the session ID and protocol version the
			// initialize response sets, so its body is read before moving on.
			initialize := msg.Method == "initialize" && len(msg.ID) > 0
			if initialize {
				p.mu.Lock()
				p.initializeID, _ = mcpIDKey(msg.ID)
				p.mu.Unlock()
			}
			if msg.Method == "notifications/cancelled" {
				// The client stops waiting, so a late reply is dropped.
				var params struct {
					RequestID json.RawMessage `json:"requestId"`
				}
				if json.Unmarshal(msg.Params, &params) == nil && len(params.RequestID) > 0 {
					p.claimReply(params.RequestID)
				}
			}
			p.send(httpCtx, &bodies, line, msg, initialize)
			p.startStream(httpCtx)
		}
	}
	bodies.Wait()
	cancel()
	p.mu.Lock()
	clear(p.outstanding)
	p.mu.Unlock()
	p.deleteSession()
	return nil
}

var errMCPMessageTooLarge = errors.New("MCP message over the size limit")

// readClientMessage reads one client line. A line over
// mcpRemoteMaxMessageBytes is consumed through its newline and returned as
// skipped, its first mcpRemoteRejectPrefixBytes, instead of line.
func readClientMessage(r *bufio.Reader) (line, skipped []byte, err error) {
	for {
		chunk, err := r.ReadSlice('\n')
		if skipped == nil && len(line)+len(chunk) > mcpRemoteMaxMessageBytes {
			if len(line) < mcpRemoteRejectPrefixBytes {
				line = append(line, chunk[:min(len(chunk), mcpRemoteRejectPrefixBytes-len(line))]...)
			}
			skipped, line = line[:min(len(line), mcpRemoteRejectPrefixBytes)], nil
		} else if skipped == nil {
			line = append(line, chunk...)
		}
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, skipped, err
		}
	}
}

// mcpIDPrefix finds a message's id near its start, where JSON-RPC encoders
// put it, without parsing the whole message.
var mcpIDPrefix = regexp.MustCompile(`"id"\s*:\s*(-?\d+|"(?:[^"\\]|\\.)*")`)

// rejectOversized answers a client request too large to forward, when its ID
// can be read from the start of the message, so the client doesn't wait.
func (p *mcpRemoteProxy) rejectOversized(prefix []byte) {
	reason := fmt.Sprintf("message over the %d MiB limit was not forwarded to the remote MCP server", mcpRemoteMaxMessageBytes>>20)
	m := mcpIDPrefix.FindSubmatch(prefix)
	if m == nil || !bytes.Contains(prefix, []byte(`"method"`)) {
		fmt.Fprintf(p.stderr, "langsmith mcp proxy: %s\n", reason)
		return
	}
	id := json.RawMessage(m[1])
	p.expectReply(id)
	p.fail(mcpMessage{ID: id, Method: "oversized"}, reason)
}

// readMCPLine reads one newline-terminated line of at most
// mcpRemoteMaxMessageBytes.
func readMCPLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		chunk, err := r.ReadSlice('\n')
		if len(line)+len(chunk) > mcpRemoteMaxMessageBytes {
			return nil, errMCPMessageTooLarge
		}
		line = append(line, chunk...)
		if !errors.Is(err, bufio.ErrBufferFull) {
			return line, err
		}
	}
}

// send POSTs one client message and waits for the response status, then reads
// the body inline or on bodies. The tracer registers a tools/call before the
// request goes out; every way a request can go unanswered ends in an error
// response to the client, which also closes the call as an error run.
func (p *mcpRemoteProxy) send(ctx context.Context, bodies *sync.WaitGroup, line []byte, msg mcpMessage, inline bool) {
	if isMCPRequest(msg) {
		p.expectReply(msg.ID)
	}
	p.tracer.observeClient(line)
	resp, err := p.do(ctx, http.MethodPost, line, mcpRoutingHeaders(msg)...)
	if err != nil {
		p.fail(msg, fmt.Sprintf("remote MCP server request failed: %v", err))
		return
	}
	if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
		p.mu.Lock()
		p.sessionID = id
		p.mu.Unlock()
	}
	if resp.StatusCode == http.StatusAccepted {
		_ = resp.Body.Close()
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		p.relayErrorResponse(resp, msg)
		return
	}
	finish := func() {
		defer resp.Body.Close()
		if !p.relayResponse(ctx, resp, msg) {
			p.fail(msg, "remote MCP server ended the response before replying")
		}
	}
	if inline {
		finish()
		return
	}
	bodies.Go(finish)
}

// isMCPRequest reports whether msg expects a response.
func isMCPRequest(msg mcpMessage) bool {
	_, ok := mcpIDKey(msg.ID)
	return ok && msg.Method != ""
}

// relayErrorResponse passes a JSON-RPC response in an HTTP error body through
// unchanged, since it can carry details the client needs (such as the
// supported protocol versions). Any other body becomes a generic error.
func (p *mcpRemoteProxy) relayErrorResponse(resp *http.Response, msg mcpMessage) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, mcpRemoteMaxMessageBytes+1))
	if err == nil && len(body) <= mcpRemoteMaxMessageBytes && isMCPRequest(msg) && respondsTo(body, msg) && p.writeServerMessage(body, msg) {
		return
	}
	p.fail(msg, fmt.Sprintf("remote MCP server returned HTTP %d", resp.StatusCode))
}

// respondsTo reports whether raw is a JSON-RPC response to msg.
func respondsTo(raw []byte, msg mcpMessage) bool {
	env, ok := scanMCPEnvelope(raw)
	return ok && env.isResponse() && sameMCPID(env.ID, msg.ID)
}

func (p *mcpRemoteProxy) do(ctx context.Context, method string, body []byte, extra ...[2]string) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, p.url.String(), reader)
	if err != nil {
		return nil, err
	}
	for name, values := range p.headers {
		req.Header[name] = append([]string(nil), values...)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if method == http.MethodGet {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json, text/event-stream")
	}
	p.mu.Lock()
	if p.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", p.sessionID)
	}
	if p.protocolVersion != "" {
		req.Header.Set("Mcp-Protocol-Version", p.protocolVersion)
	}
	p.mu.Unlock()
	for _, h := range extra {
		req.Header.Set(h[0], h[1])
	}
	resp, err := p.http.Do(req)
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		// url.Error repeats the URL, which can carry a token in its query.
		err = urlErr.Err
	}
	return resp, err
}

// mcpNameParams names the param each method mirrors into Mcp-Name.
var mcpNameParams = map[string]string{"tools/call": "name", "prompts/get": "name", "resources/read": "uri"}

// mcpRoutingHeaders mirrors a message's method, name and per-request protocol
// version into the headers newer MCP revisions route and check over HTTP.
// Messages without a method (responses) get none.
func mcpRoutingHeaders(msg mcpMessage) [][2]string {
	if msg.Method == "" {
		return nil
	}
	headers := [][2]string{{"Mcp-Method", encodeMCPHeaderValue(msg.Method)}}
	var params map[string]any
	if json.Unmarshal(msg.Params, &params) != nil {
		return headers
	}
	if key, ok := mcpNameParams[msg.Method]; ok {
		if name, ok := params[key].(string); ok {
			headers = append(headers, [2]string{"Mcp-Name", encodeMCPHeaderValue(name)})
		}
	}
	meta, _ := params["_meta"].(map[string]any)
	if version, ok := meta["io.modelcontextprotocol/protocolVersion"].(string); ok && version != "" {
		headers = append(headers, [2]string{"Mcp-Protocol-Version", encodeMCPHeaderValue(version)})
	}
	return headers
}

// encodeMCPHeaderValue passes printable ASCII through and wraps anything else
// in MCP's =?base64?...?= form, so the server can recover the exact value.
func encodeMCPHeaderValue(v string) string {
	safe := v == strings.TrimSpace(v) && !(strings.HasPrefix(v, "=?base64?") && strings.HasSuffix(v, "?="))
	for _, r := range v {
		if r < 0x20 || r > 0x7e {
			safe = false
			break
		}
	}
	if safe {
		return v
	}
	return "=?base64?" + base64.StdEncoding.EncodeToString([]byte(v)) + "?="
}

// relayResponse writes the server's messages from a JSON or SSE response and
// reports whether msg is answered (or needs no answer). An SSE stream that
// ends early is resumed with Last-Event-ID when the server numbered its events.
func (p *mcpRemoteProxy) relayResponse(ctx context.Context, resp *http.Response, msg mcpMessage) bool {
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	switch mediaType {
	case "text/event-stream":
		answered, lastID := p.relayEvents(resp.Body, msg)
		for attempt := 0; !answered && lastID != "" && attempt < 3 && ctx.Err() == nil; attempt++ {
			resumed, err := p.do(ctx, http.MethodGet, nil, [2]string{"Last-Event-ID", lastID})
			if err != nil {
				break
			}
			var next string
			if resumed.StatusCode == http.StatusOK {
				answered, next = p.relayEvents(resumed.Body, msg)
			}
			_ = resumed.Body.Close()
			if next == "" || next == lastID {
				break
			}
			lastID = next
		}
		return answered || !isMCPRequest(msg)
	case "application/json":
		body, err := io.ReadAll(io.LimitReader(resp.Body, mcpRemoteMaxMessageBytes+1))
		if err != nil || len(body) > mcpRemoteMaxMessageBytes {
			return !isMCPRequest(msg)
		}
		return p.writeServerMessage(body, msg) || !isMCPRequest(msg)
	}
	return !isMCPRequest(msg)
}

// relayEvents writes each SSE event's data as one message. It reports whether
// one answered msg, and the last event ID seen. An event over
// mcpRemoteMaxMessageBytes is dropped; on a POST stream that fails msg, since
// its answer may be the event that was lost, and ends the stream.
func (p *mcpRemoteProxy) relayEvents(body io.Reader, msg mcpMessage) (answered bool, lastID string) {
	r := bufio.NewReaderSize(body, 64<<10)
	var data []byte
	oversized := false
	dispatch := func() bool {
		defer func() { data, oversized = data[:0], false }()
		if oversized {
			if isMCPRequest(msg) && !answered {
				p.fail(msg, "remote MCP server sent a message over the size limit")
				answered = true
				return false
			}
			fmt.Fprintln(p.stderr, "langsmith mcp proxy: dropped a remote MCP message over the size limit")
			return true
		}
		if len(data) > 0 && p.writeServerMessage(data, msg) {
			answered = true
		}
		return true
	}
	for {
		line, err := readMCPLine(r)
		if err != nil && !errors.Is(err, io.EOF) {
			// A line over the limit can't be skipped safely; end the stream.
			oversized = oversized || errors.Is(err, errMCPMessageTooLarge)
			dispatch()
			return answered, lastID
		}
		trimmed := strings.TrimRight(string(line), "\r\n")
		switch {
		case trimmed == "":
			if !dispatch() {
				return answered, lastID
			}
		case strings.HasPrefix(trimmed, "data:"):
			chunk := strings.TrimPrefix(strings.TrimPrefix(trimmed, "data:"), " ")
			if oversized || len(data)+len(chunk)+1 > mcpRemoteMaxMessageBytes {
				oversized, data = true, data[:0]
				continue
			}
			if len(data) > 0 {
				data = append(data, '\n')
			}
			data = append(data, chunk...)
		case strings.HasPrefix(trimmed, "id:"):
			lastID = strings.TrimSpace(strings.TrimPrefix(trimmed, "id:"))
		}
		if err != nil {
			dispatch()
			return answered, lastID
		}
	}
}

// writeServerMessage sends one server message to the client as a single line
// and reports whether it is the response to msg. Each request ID is answered
// once: a response for an ID that already has one is dropped.
func (p *mcpRemoteProxy) writeServerMessage(raw []byte, msg mcpMessage) bool {
	var line bytes.Buffer
	if err := json.Compact(&line, raw); err != nil {
		fmt.Fprintln(p.stderr, "langsmith mcp proxy: skipped a remote MCP message that isn't JSON")
		return false
	}
	env, _ := scanMCPEnvelope(line.Bytes())
	if env.isResponse() && !p.claimReply(env.ID) {
		fmt.Fprintln(p.stderr, "langsmith mcp proxy: dropped a response to a request that was already answered or cancelled")
		return false
	}
	answers := isMCPRequest(msg) && env.isResponse() && sameMCPID(env.ID, msg.ID)
	p.noteInitializeResult(env)
	p.tracer.observeServer(line.Bytes())
	line.WriteByte('\n')
	p.outMu.Lock()
	_, _ = p.out.Write(line.Bytes())
	p.outMu.Unlock()
	return answers
}

// noteInitializeResult keeps the negotiated protocol version for later
// requests. It reads the scanned envelope, so a large initialize response
// still sets it.
func (p *mcpRemoteProxy) noteInitializeResult(env mcpEnvelope) {
	if !env.isResponse() {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if id, _ := mcpIDKey(env.ID); id == p.initializeID && id != "" && env.ProtocolVersion != "" {
		p.protocolVersion = env.ProtocolVersion
		p.initializeID = ""
	}
}

// claimReply takes id off the outstanding set, and reports false when it
// wasn't outstanding: already answered, cancelled, or never sent.
func (p *mcpRemoteProxy) claimReply(id json.RawMessage) bool {
	key, ok := mcpIDKey(id)
	if !ok {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, ok := p.outstanding[key]; !ok {
		return false
	}
	delete(p.outstanding, key)
	return true
}

// expectReply marks a client request as awaiting its reply.
func (p *mcpRemoteProxy) expectReply(id json.RawMessage) {
	key, ok := mcpIDKey(id)
	if !ok {
		return
	}
	p.mu.Lock()
	p.outstanding[key] = struct{}{}
	p.mu.Unlock()
}

// fail answers a request the server couldn't, so the client doesn't wait,
// unless it is no longer outstanding.
func (p *mcpRemoteProxy) fail(msg mcpMessage, reason string) {
	fmt.Fprintf(p.stderr, "langsmith mcp proxy: %s\n", reason)
	if len(msg.ID) == 0 || msg.Method == "" {
		return
	}
	resp, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      msg.ID,
		"error":   map[string]any{"code": -32603, "message": reason},
	})
	p.writeServerMessage(resp, msg)
}

// startStream opens the optional GET stream for server-initiated messages
// once a session exists. A server without one answers 405; it isn't retried.
func (p *mcpRemoteProxy) startStream(ctx context.Context) {
	p.mu.Lock()
	start := p.sessionID != "" && !p.streamStarted
	p.streamStarted = p.streamStarted || start
	p.mu.Unlock()
	if !start {
		return
	}
	go func() {
		resp, err := p.do(ctx, http.MethodGet, nil)
		if err != nil {
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusOK {
			p.relayEvents(resp.Body, mcpMessage{})
		}
	}()
}

// deleteSession ends the server's session, best effort.
func (p *mcpRemoteProxy) deleteSession() {
	p.mu.Lock()
	hasSession := p.sessionID != ""
	p.mu.Unlock()
	if !hasSession {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), mcpRemoteDeleteTimeout)
	defer cancel()
	if resp, err := p.do(ctx, http.MethodDelete, nil); err == nil {
		_ = resp.Body.Close()
	}
}
