package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// mcpAuthHeaderNames are the headers that authenticate an upload. The proxy's
// transport replaces whatever the exporter set with freshly resolved values.
var mcpAuthHeaderNames = []string{"Authorization", "X-API-Key", "X-Tenant-Id", "X-User-Id"}

// mcpHeaderSource returns the current authentication headers. The CLI passes
// the SDK client's AuthHeaders, which refreshes an expiring OAuth profile
// token and includes the selected workspace as X-Tenant-Id.
type mcpHeaderSource func(context.Context) (http.Header, error)

// newMCPTraceClient returns the tracing client for the proxy's runs. Uploads go
// to the configured endpoint as given, so a self-hosted /api/v1 prefix is kept
// (the CLI strips it only for REST calls). Each upload resolves its headers on
// the export worker, never on the stdio relay.
func newMCPTraceClient(opts client.Options, headers mcpHeaderSource, stderr io.Writer) (*mcpTraceClient, error) {
	drain := langsmith.DefaultDrainConfig()
	drain.MaxQueueSize = 1000
	drain.CloseTimeout = mcpProxyFlushTimeout
	tracingOpts := []langsmith.TracingOption{
		langsmith.WithTracingHTTPClient(&http.Client{
			Timeout:   30 * time.Second,
			Transport: &mcpAuthTransport{base: http.DefaultTransport, headers: headers, stderr: stderr},
			// Credentials must not follow a redirect to another origin.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}),
		langsmith.WithTracingDrain(drain),
		langsmith.WithTracingLogger(&mcpTraceLogger{w: stderr}),
	}
	if base := strings.TrimRight(strings.TrimSpace(opts.APIURL), "/"); base != "" {
		tracingOpts = append(tracingOpts, langsmith.WithTracingAPIURL(base))
	}
	// Uploads run under ctx, so Close can abort one still in flight (or
	// waiting out a Retry-After) when the flush deadline passes.
	ctx, cancel := context.WithCancel(context.Background())
	tc, err := langsmith.NewTracingClient(ctx, tracingOpts...)
	if err != nil {
		cancel()
		return nil, err
	}
	return &mcpTraceClient{TracingClient: tc, cancel: cancel, flushTimeout: mcpProxyFlushTimeout}, nil
}

// mcpTraceClient is the proxy's tracing client with a bounded Close.
type mcpTraceClient struct {
	*langsmith.TracingClient
	cancel       context.CancelFunc
	flushTimeout time.Duration
}

// Close flushes queued runs for at most flushTimeout, then cancels every
// upload still running so the proxy exits promptly. The SDK's own drain
// timeout covers only batches collected after Close starts.
func (c *mcpTraceClient) Close() {
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.TracingClient.Close()
	}()
	select {
	case <-done:
	case <-time.After(c.flushTimeout):
		c.cancel()
		select {
		case <-done:
		case <-time.After(time.Second):
		}
	}
	c.cancel()
}

// mcpAuthTransport sets each upload's authentication headers from headers and
// warns once when LangSmith rejects them.
type mcpAuthTransport struct {
	base     http.RoundTripper
	headers  mcpHeaderSource
	stderr   io.Writer
	warnOnce sync.Once
}

func (t *mcpAuthTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	headers, err := t.headers(req.Context())
	if err != nil {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, fmt.Errorf("resolve LangSmith credentials: %w", err)
	}
	req = req.Clone(req.Context())
	for _, name := range mcpAuthHeaderNames {
		req.Header.Del(name)
	}
	for _, name := range mcpAuthHeaderNames {
		for _, value := range headers.Values(name) {
			req.Header.Add(name, value)
		}
	}
	resp, err := t.base.RoundTrip(req)
	if err == nil && (resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden) {
		t.warnOnce.Do(func() {
			fmt.Fprintf(t.stderr, "langsmith mcp proxy: LangSmith rejected trace uploads (HTTP %d); check the API key, login and workspace\n", resp.StatusCode)
		})
	}
	return resp, err
}

// mcpTraceLogger writes the exporter's warnings and errors to stderr, at most
// mcpTraceLogLimit lines, so a long session with a failing upload doesn't fill
// the client's server log.
type mcpTraceLogger struct {
	w     io.Writer
	mu    sync.Mutex
	lines int
}

const mcpTraceLogLimit = 5

func (*mcpTraceLogger) Debug(string, ...any) {}
func (*mcpTraceLogger) Info(string, ...any)  {}
func (l *mcpTraceLogger) Warn(msg string, keyvals ...any) {
	l.write("warning", msg, keyvals)
}
func (l *mcpTraceLogger) Error(msg string, keyvals ...any) {
	l.write("error", msg, keyvals)
}

func (l *mcpTraceLogger) write(level, msg string, keyvals []any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.lines >= mcpTraceLogLimit {
		return
	}
	l.lines++
	if len(keyvals) == 0 {
		fmt.Fprintf(l.w, "langsmith mcp proxy: trace upload %s: %s\n", level, msg)
		return
	}
	fmt.Fprintf(l.w, "langsmith mcp proxy: trace upload %s: %s %v\n", level, msg, keyvals)
}
