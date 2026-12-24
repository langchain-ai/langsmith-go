package toolgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/usage"
)

// maxNamedTools caps how many tools an unknown tool's error suggests.
const maxNamedTools = 30

// maxErrorBytes caps how much of an error response is read.
const maxErrorBytes = 1 << 20

// approvalRequiredCode is the problem code of a tool call that an approval
// policy matches and that was sent without a way to ask the user.
const approvalRequiredCode = "tool_call_requires_approval"

// Approve asks the user whether a tool call may run, showing message, and
// reports the answer. It is nil when there is nobody to ask.
type Approve func(ctx context.Context, message string) (bool, error)

// Session is an MCP session with one server, or with the caller's tool kit.
type Session struct {
	mcp *mcp.ClientSession
	kit bool
}

func (c *Client) openServer(ctx context.Context, serverID string, approve Approve) (*Session, error) {
	path, err := c.path(ctx, "servers", serverID, "mcp")
	if err != nil {
		return nil, err
	}
	return c.open(ctx, path, false, approve)
}

// Open starts a session with the server of a <server> or <server>.<tool>
// selector, and returns the tool's name, or "" for a server alone. Tool Gateway
// takes a server's ID or key as it is, so only a server named another way is
// looked up, which lists every server. That includes one named like a built-in
// the caller can't use, which the gateway refuses.
func (c *Client) Open(ctx context.Context, selector string, approve Approve) (*Session, string, error) {
	id, tool, dotted := strings.Cut(selector, ".")
	if id != "" && (tool != "" || !dotted) {
		session, err := c.openServer(ctx, id, approve)
		switch client.HTTPStatus(err) {
		case http.StatusNotFound:
		case http.StatusForbidden, http.StatusConflict:
			if server, _, findErr := c.Resolve(ctx, selector); findErr != nil || server.ID == id {
				return nil, tool, err
			}
		default:
			return session, tool, err
		}
	}
	server, tool, err := c.Resolve(ctx, selector)
	if err != nil {
		return nil, "", err
	}
	session, err := c.openServer(ctx, server.ID, approve)
	return session, tool, err
}

// OpenKit starts a session with the tool kit of every server the caller can
// use. Its tools carry the names Search returns.
func (c *Client) OpenKit(ctx context.Context, approve Approve) (*Session, error) {
	path, err := c.path(ctx, "kits", meKit, "mcp")
	if err != nil {
		return nil, err
	}
	return c.open(ctx, path+"?mode=search", true, approve)
}

func (c *Client) open(ctx context.Context, path string, kit bool, approve Approve) (*Session, error) {
	endpoint, err := c.api.RequestURL(path)
	if err != nil {
		return nil, err
	}
	// Non-nil capabilities drop the SDK's default "roots", which the CLI
	// doesn't serve.
	options := &mcp.ClientOptions{Capabilities: &mcp.ClientCapabilities{}}
	if approve != nil {
		options.Capabilities.Elicitation = &mcp.ElicitationCapabilities{Form: &mcp.FormElicitationCapabilities{}}
		options.ElicitationHandler = answerForm(approve)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "langsmith-cli", Version: usage.Version()}, options).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: endpoint,
		HTTPClient: &http.Client{
			Transport: transport{api: c.api},
			// The transport attaches the credentials to every request it
			// sends, so following a redirect would hand them to its target.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		return nil, plainError(err)
	}
	return &Session{mcp: session, kit: kit}, nil
}

// answerForm answers a form elicitation. Tool Gateway's approval form has no
// fields: accepting it approves the call. A server's own form, which asks for
// values, is cancelled, because the CLI can't fill one in.
func answerForm(approve Approve) func(context.Context, *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
	return func(ctx context.Context, req *mcp.ElicitRequest) (*mcp.ElicitResult, error) {
		if hasFields(req.Params.RequestedSchema) {
			return nil, errors.New("the server asked for more input, which this command can't collect")
		}
		approved, err := approve(ctx, req.Params.Message)
		if err != nil {
			return nil, err
		}
		if !approved {
			return &mcp.ElicitResult{Action: "decline"}, nil
		}
		return &mcp.ElicitResult{Action: "accept", Content: map[string]any{}}, nil
	}
}

func hasFields(schema any) bool {
	raw, err := json.Marshal(schema)
	if err != nil {
		return true
	}
	var form struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	return json.Unmarshal(raw, &form) != nil || len(form.Properties) > 0
}

// Close ends the session.
func (s *Session) Close() { _ = s.mcp.Close() }

// Tools returns every tool the server lists.
func (s *Session) Tools(ctx context.Context) ([]*mcp.Tool, error) {
	tools := []*mcp.Tool{}
	for tool, err := range s.mcp.Tools(ctx, nil) {
		if err != nil {
			return nil, plainError(err)
		}
		tools = append(tools, tool)
	}
	return tools, nil
}

// Tool returns one tool's definition.
func (s *Session) Tool(ctx context.Context, name string) (*mcp.Tool, error) {
	if s.kit {
		tool := &mcp.Tool{}
		err := s.lookup(ctx, "get_tool", map[string]any{"name": name}, tool)
		if rpc, ok := errors.AsType[*jsonrpc.Error](err); ok && rpc.Code == jsonrpc.CodeInvalidParams {
			return nil, fmt.Errorf("tool %w: %s; name a tool as <server>.<tool>, or by its name from `langsmith tools search`", client.ErrNotFound, name)
		}
		return tool, err
	}
	tools, err := s.Tools(ctx)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(tools, func(tool *mcp.Tool) bool { return tool.Name == name })
	if i < 0 {
		names := make([]string, len(tools))
		for i, tool := range tools {
			names[i] = tool.Name
		}
		if suggestion := closest(name, names); suggestion != "" {
			return nil, fmt.Errorf("tool %w: %s; did you mean %s?", client.ErrNotFound, name, suggestion)
		}
		if len(names) > maxNamedTools {
			names = append(names[:maxNamedTools], "...")
		}
		return nil, fmt.Errorf("tool %w: %s; the server has: %s", client.ErrNotFound, name, strings.Join(names, ", "))
	}
	return tools[i], nil
}

// Call runs a tool. A failure the tool itself reports is a result with
// IsError set, not an error.
func (s *Session) Call(ctx context.Context, name string, arguments json.RawMessage) (*mcp.CallToolResult, error) {
	result, err := s.mcp.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: arguments})
	if err != nil {
		return nil, plainError(err)
	}
	return result, nil
}

// SearchResult is one tool that matches a search.
type SearchResult struct {
	Name        string `json:"name"`
	Server      string `json:"server"`
	Description string `json:"description"`
	Connected   bool   `json:"connected"`
	InputSchema any    `json:"inputSchema,omitempty"`
}

// Search ranks the caller's tools against query. Only a kit session has it.
func (s *Session) Search(ctx context.Context, query string, limit int, schemas bool) ([]SearchResult, error) {
	var found struct {
		Tools []SearchResult `json:"tools"`
	}
	err := s.lookup(ctx, "search_tools", map[string]any{"query": query, "limit": limit, "full_results": schemas}, &found)
	return found.Tools, err
}

// lookup calls one of the kit's own tools and decodes its structured result.
func (s *Session) lookup(ctx context.Context, name string, arguments map[string]any, out any) error {
	raw, err := json.Marshal(arguments)
	if err != nil {
		return err
	}
	result, err := s.Call(ctx, name, raw)
	if err != nil {
		return err
	}
	if result.IsError {
		return errors.New(Text(result))
	}
	if raw, err = json.Marshal(result.StructuredContent); err != nil {
		return err
	}
	return json.Unmarshal(raw, out)
}

// transport authenticates each request as the LangSmith client would, and
// returns an HTTP error response as an error that keeps Tool Gateway's
// explanation, which the MCP SDK would otherwise reduce to its status text.
type transport struct {
	api *client.Client
}

func (t transport) RoundTrip(req *http.Request) (*http.Response, error) {
	auth, err := t.api.SDK.AuthHeaders(req.Context())
	if err != nil {
		return nil, err
	}
	req = req.Clone(req.Context())
	for name, values := range auth {
		req.Header[name] = values
	}
	usage.Apply(req.Header)
	resp, err := http.DefaultTransport.RoundTrip(req)
	if err != nil || resp.StatusCode < 300 {
		return resp, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxErrorBytes))
	if err != nil {
		return nil, fmt.Errorf("reading HTTP %d response: %w", resp.StatusCode, err)
	}
	if message, err := jsonrpc.DecodeMessage(body); err == nil {
		// The upstream server's own answer, such as an unsupported protocol
		// version, which the MCP SDK acts on.
		if _, ok := message.(*jsonrpc.Response); ok {
			resp.Body = io.NopCloser(bytes.NewReader(body))
			return resp, nil
		}
	}
	return nil, &responseError{responseFailure(resp.StatusCode, body)}
}

// responseError marks an error made from an HTTP response, so plainError can
// find it under the layers the HTTP client and MCP SDK add.
type responseError struct{ err error }

func (e *responseError) Error() string { return e.err.Error() }

func (e *responseError) Unwrap() error { return e.err }

// missingCredential is a server the user must connect before a call can run.
type missingCredential struct {
	DisplayName     string `json:"display_name"`
	VerificationURL string `json:"verification_url"`
}

func responseFailure(status int, body []byte) error {
	var problem struct {
		missingCredential
		Code        string              `json:"code"`
		Credentials []missingCredential `json:"credentials"`
	}
	_ = json.Unmarshal(body, &problem)
	missing := append(problem.Credentials, problem.missingCredential)
	switch {
	case status == http.StatusPreconditionRequired:
		for _, credential := range missing {
			if credential.VerificationURL != "" {
				return exitcode.WithCode(fmt.Errorf("%s is not connected to your account. Open this link to connect it, then run the command again:\n  %s",
					credential.DisplayName, credential.VerificationURL), exitcode.Conflict)
			}
		}
	case problem.Code == approvalRequiredCode:
		return exitcode.WithCode(errors.New("your organization's policy requires a person to approve this tool call. "+
			"Run it in a terminal, with the tool's name from `langsmith tools search`, to be asked"), exitcode.Conflict)
	case status < 400:
		return fmt.Errorf("Tool Gateway answered with an unexpected redirect (HTTP %d)", status)
	}
	return client.StatusError(status, body)
}

// plainError drops the transport details the MCP SDK wraps around an error
// response from Tool Gateway or an error the server returned.
func plainError(err error) error {
	if response, ok := errors.AsType[*responseError](err); ok {
		return response.err
	}
	if rpc, ok := errors.AsType[*jsonrpc.Error](err); ok && rpc.Message != "" {
		return fmt.Errorf("the MCP server returned an error: %w", rpc)
	}
	return err
}
