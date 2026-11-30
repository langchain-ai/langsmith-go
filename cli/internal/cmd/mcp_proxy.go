package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

const (
	// mcpProxyMaxInspectBytes is the largest message whose body the proxy
	// traces. A larger tool call is traced from its envelope alone, without
	// the arguments or result.
	mcpProxyMaxInspectBytes = 4 << 20
	// mcpProxyMaxMessageBytes is the largest message the proxy reads whole.
	// The stdio proxy forwards a longer line in chunks, unobserved; the remote
	// proxy rejects it.
	mcpProxyMaxMessageBytes = 32 << 20
	// mcpProxyMaxPendingBytes bounds the arguments held for calls awaiting a
	// response; the oldest calls are evicted past it.
	mcpProxyMaxPendingBytes = 64 << 20
	// mcpProxyMaxPending bounds the tools/call requests waiting for a response,
	// so a server that never answers can't grow memory without limit.
	mcpProxyMaxPending = 1024
	// mcpProxyFlushTimeout bounds how long the proxy waits for queued runs to
	// upload after the server exits.
	mcpProxyFlushTimeout = 5 * time.Second
	// mcpProxyToolError matches the error the Python SDK's MCP wrappers record
	// for a tool result with isError set.
	mcpProxyToolError = "MCP tool returned an error"
)

func newMCPCmd() *cobra.Command {
	mcp := &cobra.Command{
		Use:   "mcp",
		Short: "Trace MCP servers to LangSmith (experimental)",
	}
	mcp.AddCommand(newMCPProxyCmd())
	return mcp
}

func newMCPProxyCmd() *cobra.Command {
	var project, projectID, remoteURL string
	var remoteHeaders []string
	cmd := &cobra.Command{
		Use:   "proxy [--project <name>] (-- <command> [args...] | --url <url>)",
		Short: "Proxy an MCP server and trace each tool call to LangSmith",
		Long: `Proxy an MCP server and trace each tool call to LangSmith.

The client talks to the proxy over stdio. The proxy starts <command> and passes
MCP messages to it unchanged, or with --url forwards them to a remote server
over streamable HTTP, sending each --header with every request. Each
tools/call becomes a tool run with the tool's arguments and result, in
--project (default: LANGSMITH_PROJECT, then "default"). Use it in place of the
server in Claude Code, Cursor or Codex to trace an MCP server you don't own,
with no code changes.

--header values go only to --url, never to LangSmith, and LangSmith
credentials never go to --url. --url must be https unless the host is
localhost, and a redirect to another host is refused.

Tracing never blocks the server. Without LangSmith credentials, the proxy
warns on stderr and runs the server untraced.

Examples:
  langsmith mcp proxy --project my-mcp -- npx -y @modelcontextprotocol/server-everything
  claude mcp add everything -- langsmith mcp proxy --project my-mcp -- npx -y @modelcontextprotocol/server-everything
  langsmith mcp proxy --project my-mcp --url https://mcp.example.com/mcp --header "Authorization: Bearer $TOKEN"`,
		Args: func(cmd *cobra.Command, args []string) error {
			switch {
			case remoteURL != "" && len(args) > 0:
				return errors.New("pass either --url or -- <command>, not both")
			case remoteURL == "" && len(args) == 0:
				return errors.New("requires -- <command> [args...] to run a stdio server, or --url for a remote one")
			case remoteURL == "" && len(remoteHeaders) > 0:
				return errors.New("--header applies only with --url")
			}
			return nil
		},
		Annotations: map[string]string{cmdutil.NoJSONOutputAnnotation: "true"},
		RunE: func(cmd *cobra.Command, args []string) error {
			dest, err := mcpProxyDestination(project, projectID)
			if err != nil {
				return err
			}
			var remote *url.URL
			var headers http.Header
			if remoteURL != "" {
				if remote, err = parseMCPRemoteURL(remoteURL); err != nil {
					return err
				}
				if headers, err = parseMCPRemoteHeaders(remoteHeaders); err != nil {
					return err
				}
			}
			var sink mcpRunSink
			if tc, err := startMCPTraceClient(cmd.ErrOrStderr()); err != nil {
				fmt.Fprintf(cmd.ErrOrStderr(), "langsmith mcp proxy: tracing is off: %v\n", err)
			} else {
				sink = tc
				// Close waits at most mcpProxyFlushTimeout for queued runs.
				defer tc.Close()
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			tracer := newMCPTracer(sink, dest, cmd.ErrOrStderr())
			if remote != nil {
				return runMCPRemoteProxy(ctx, remote, headers, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), tracer, mcpRemoteHTTPClient())
			}
			return runMCPProxy(ctx, args, cmd.InOrStdin(), cmd.OutOrStdout(), cmd.ErrOrStderr(), tracer)
		},
	}
	addProjectFlags(cmd, &project, &projectID)
	cmd.Flags().StringVar(&remoteURL, "url", "", "Streamable HTTP URL of a remote MCP server, instead of -- <command>")
	cmd.Flags().StringArrayVar(&remoteHeaders, "header", nil, "Header to send to --url, as 'Name: value' (repeatable)")
	return cmd
}

// mcpRunDestination is the project runs go to. Both fields empty means the
// tracing client's default project.
type mcpRunDestination struct {
	name string
	id   *uuid.UUID
}

func mcpProxyDestination(project, projectID string) (mcpRunDestination, error) {
	if projectID == "" {
		return mcpRunDestination{name: project}, nil
	}
	id, err := uuid.Parse(projectID)
	if err != nil {
		return mcpRunDestination{}, fmt.Errorf("--project-id must be a UUID: %w", err)
	}
	return mcpRunDestination{id: &id}, nil
}

// startMCPTraceClient resolves the CLI's credentials, endpoint and workspace
// and returns the tracing client for the proxy's runs.
func startMCPTraceClient(stderr io.Writer) (*mcpTraceClient, error) {
	opts, err := resolveAuthenticatedOptions(currentGlobalFlags())
	if err != nil {
		return nil, err
	}
	cmdutil.NoteActiveProfile(flagProfile, opts, noticesAsJSON())
	c := client.NewWithOptions(opts)
	return newMCPTraceClient(opts, func(ctx context.Context) (http.Header, error) { return c.SDK.AuthHeaders(ctx) }, stderr)
}

// runMCPProxy runs the server in args and relays newline-delimited JSON-RPC
// between it and the client until either side closes or ctx ends.
func runMCPProxy(ctx context.Context, args []string, clientIn io.Reader, clientOut, stderr io.Writer, tracer *mcpTracer) error {
	server := exec.Command(args[0], args[1:]...)
	server.Stderr = stderr
	serverIn, err := server.StdinPipe()
	if err != nil {
		return err
	}
	serverOut, err := server.StdoutPipe()
	if err != nil {
		return err
	}
	if err := server.Start(); err != nil {
		return fmt.Errorf("start MCP server: %w", err)
	}

	go func() {
		// The client closing stdin ends the session: close the server's stdin
		// so it shuts down, as MCP's stdio transport expects. This goroutine can
		// outlive the server while the client keeps stdin open; the process
		// exits without waiting for it.
		relayMCPMessages(clientIn, serverIn, tracer.observeClient)
		_ = serverIn.Close()
	}()
	exited := make(chan error, 1)
	go func() {
		// Wait closes the stdout pipe, so it runs only after every message the
		// server wrote has been relayed.
		relayMCPMessages(serverOut, clientOut, tracer.observeServer)
		exited <- server.Wait()
	}()

	select {
	case err = <-exited:
	case <-ctx.Done():
		_ = server.Process.Signal(syscall.SIGTERM)
		select {
		case err = <-exited:
		case <-time.After(5 * time.Second):
			_ = server.Process.Kill()
			err = <-exited
		}
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return fmt.Errorf("MCP server exited with code %d", exitErr.ExitCode())
	}
	return err
}

// relayMCPMessages copies src to dst one line at a time, unchanged. Each
// complete line up to mcpProxyMaxMessageBytes goes to observe before it is
// written, so a request is registered before the server can answer it; the
// undo observe returns runs when the write fails. A longer line is forwarded in
// chunks as it arrives and not observed.
func relayMCPMessages(src io.Reader, dst io.Writer, observe func([]byte) (undo func())) {
	r := bufio.NewReaderSize(src, 64<<10)
	var line []byte
	oversized := false
	for {
		chunk, err := r.ReadSlice('\n')
		complete := err == nil
		if len(chunk) > 0 {
			if oversized || len(line)+len(chunk) > mcpProxyMaxMessageBytes {
				if !oversized {
					oversized = true
					if _, werr := dst.Write(line); werr != nil {
						return
					}
					line = line[:0]
				}
				if _, werr := dst.Write(chunk); werr != nil {
					return
				}
			} else {
				line = append(line, chunk...)
			}
		}
		if complete || (err != nil && !errors.Is(err, bufio.ErrBufferFull)) {
			if len(line) > 0 {
				undo := observe(line)
				if _, werr := dst.Write(line); werr != nil {
					if undo != nil {
						undo()
					}
					return
				}
			}
			line = line[:0]
			oversized = false
		}
		if err != nil && !errors.Is(err, bufio.ErrBufferFull) {
			return
		}
	}
}

// mcpRunSink receives finished runs. The tracing client's CreateRun only queues
// the run and drops it when the queue is full, so it never blocks the relay.
type mcpRunSink interface {
	CreateRun(*langsmith.RunCreate) error
}

type mcpPendingCall struct {
	name      string
	arguments json.RawMessage
	// requestBytes is set instead of arguments for a request over
	// mcpProxyMaxInspectBytes, whose arguments aren't kept.
	requestBytes int
	start        time.Time
}

// mcpTracer pairs tools/call requests from the client with the server's
// responses and records each pair as a tool run.
type mcpTracer struct {
	sink   mcpRunSink
	dest   mcpRunDestination
	stderr io.Writer

	mu           sync.Mutex
	pending      map[string]mcpPendingCall
	pendingBytes int
	initializeID string
	serverName   string
	warned       bool
}

func newMCPTracer(sink mcpRunSink, dest mcpRunDestination, stderr io.Writer) *mcpTracer {
	return &mcpTracer{sink: sink, dest: dest, stderr: stderr, pending: map[string]mcpPendingCall{}}
}

type mcpMessage struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *mcpRPCError    `json:"error"`
}

// observeClient registers a tools/call or initialize request before it reaches
// the server and forgets a call the client cancels. The returned undo forgets
// the request again if it never reaches the server. A message over
// mcpProxyMaxInspectBytes is read only for its envelope, and its call is kept
// without the arguments.
func (t *mcpTracer) observeClient(line []byte) (undo func()) {
	if t.sink == nil {
		return nil
	}
	env, ok := scanMCPEnvelope(line)
	if !ok {
		return nil
	}
	id, hasID := mcpIDKey(env.ID)
	switch env.Method {
	case "initialize":
		if !hasID {
			return nil
		}
		t.mu.Lock()
		t.initializeID = id
		t.mu.Unlock()
	case "tools/call":
		if !hasID || env.ToolName == "" {
			return nil
		}
		call := mcpPendingCall{name: env.ToolName, start: time.Now().UTC()}
		if len(line) > mcpProxyMaxInspectBytes {
			call.requestBytes = len(line)
		} else {
			var msg struct {
				Params struct {
					Arguments json.RawMessage `json:"arguments"`
				} `json:"params"`
			}
			if json.Unmarshal(line, &msg) == nil {
				call.arguments = msg.Params.Arguments
			}
		}
		t.mu.Lock()
		t.removeLocked(id)
		for len(t.pending) > 0 && (len(t.pending) >= mcpProxyMaxPending || t.pendingBytes+len(call.arguments) > mcpProxyMaxPendingBytes) {
			t.evictOldestLocked()
		}
		t.pending[id] = call
		t.pendingBytes += len(call.arguments)
		t.mu.Unlock()
		return func() { t.forget(id) }
	case "notifications/cancelled":
		if requestID, ok := mcpIDKey(env.RequestID); ok {
			t.forget(requestID)
		}
	}
	return nil
}

func (t *mcpTracer) forget(id string) {
	t.mu.Lock()
	t.removeLocked(id)
	t.mu.Unlock()
}

// removeLocked drops a pending call and returns it.
func (t *mcpTracer) removeLocked(id string) (mcpPendingCall, bool) {
	call, ok := t.pending[id]
	if ok {
		delete(t.pending, id)
		t.pendingBytes -= len(call.arguments)
	}
	return call, ok
}

// evictOldestLocked drops the longest-waiting call, which a server that never
// answers would otherwise hold forever.
func (t *mcpTracer) evictOldestLocked() {
	var oldestID string
	var oldest time.Time
	for id, call := range t.pending {
		if oldestID == "" || call.start.Before(oldest) {
			oldestID, oldest = id, call.start
		}
	}
	t.removeLocked(oldestID)
}

// observeServer closes the call a response answers and records it. A response
// over mcpProxyMaxInspectBytes is read only for its envelope, so the call is
// still traced as complete, without the result body.
func (t *mcpTracer) observeServer(line []byte) (undo func()) {
	if t.sink == nil {
		return nil
	}
	env, ok := scanMCPEnvelope(line)
	// Only responses close a call: a server request (sampling, elicitation)
	// carries a method and an ID from its own ID space.
	if !ok || !env.isResponse() {
		return nil
	}
	id, _ := mcpIDKey(env.ID)
	t.mu.Lock()
	if id == t.initializeID {
		t.initializeID = ""
		t.serverName = env.ServerName
	}
	call, ok := t.removeLocked(id)
	serverName := t.serverName
	t.mu.Unlock()
	if !ok {
		return nil
	}
	if len(line) > mcpProxyMaxInspectBytes {
		outputs := map[string]any{"truncated": true, "bytes": len(line)}
		t.record(call, outputs, responseError(env), serverName)
		return nil
	}
	var msg mcpMessage
	if json.Unmarshal(line, &msg) != nil {
		return nil
	}
	var outputs map[string]any
	if msg.Error != nil {
		outputs = map[string]any{"error": msg.Error}
	} else if json.Unmarshal(msg.Result, &outputs) != nil {
		outputs = map[string]any{"output": msg.Result}
	}
	if serverName == "" {
		// Without initialize, servers name themselves in each result's _meta.
		meta, _ := outputs["_meta"].(map[string]any)
		info, _ := meta["io.modelcontextprotocol/serverInfo"].(map[string]any)
		serverName, _ = info["name"].(string)
	}
	t.record(call, outputs, responseError(env), serverName)
	return nil
}

// responseError is the run error for a response: the JSON-RPC error message,
// or the Python SDK wrappers' message for a result with isError set.
func responseError(env mcpEnvelope) string {
	switch {
	case env.Error != nil:
		return env.Error.Message
	case env.IsError:
		return mcpProxyToolError
	}
	return ""
}

func (t *mcpTracer) record(call mcpPendingCall, outputs map[string]any, runError, serverName string) {
	end := time.Now().UTC()
	runID, err := uuid.NewV7()
	if err != nil {
		return
	}
	inputs := map[string]any{"name": call.name}
	switch {
	case call.requestBytes > 0:
		inputs["truncated"] = true
		inputs["bytes"] = call.requestBytes
	case len(call.arguments) > 0:
		inputs["arguments"] = call.arguments
	}
	metadata := map[string]any{"ls_integration": "mcp"}
	if serverName != "" {
		metadata["mcp_server"] = serverName
	}
	run := &langsmith.RunCreate{
		ID:          runID,
		TraceID:     runID,
		Name:        call.name,
		RunType:     "tool",
		Inputs:      inputs,
		Outputs:     outputs,
		Error:       runError,
		Extra:       map[string]any{"metadata": metadata},
		StartTime:   call.start,
		EndTime:     end,
		DottedOrder: fmt.Sprintf("%s%06dZ%s", call.start.Format("20060102T150405"), call.start.Nanosecond()/1000, runID),
		SessionName: t.dest.name,
		SessionID:   t.dest.id,
	}
	if err := t.sink.CreateRun(run); err != nil {
		t.mu.Lock()
		warn := !t.warned
		t.warned = true
		t.mu.Unlock()
		if warn {
			fmt.Fprintf(t.stderr, "langsmith mcp proxy: could not trace tool calls: %v\n", err)
		}
	}
}
