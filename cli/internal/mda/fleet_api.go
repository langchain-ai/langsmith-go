package mda

// Port of crates/mda/src/langsmith/fleet.rs: the Fleet agent endpoints read
// by `mda init --from`.
//
// Responses are decoded with parseSerdeJSON so a saved agent keeps the key
// order LangSmith sent.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// mcpProtocolVersion is the MCP revision of the `initialize` request for
// Managed Tools servers.
const mcpProtocolVersion = "2025-03-26"

const mcpSessionHeader = "Mcp-Session-Id"

// Without this opt-in the agent response omits `middleware`, and an agent
// with a guardrail would export as if it had none.
const (
	fleetBetaHeader = "LangSmith-Beta"
	fleetBetaValue  = "configurable-middleware-2026-07-13"
)

// fleetSchedulesPageSize is the largest page the schedules endpoint serves.
const fleetSchedulesPageSize = "100"

// Fleet, under the platform API.
const pathFleetMcpServers = "/v1/fleet/mcp-servers"

func pathFleetAgent(agentID string) string { return "/v1/fleet/agents/" + agentID }

func pathFleetAgentSchedules(agentID string) string { return pathFleetAgent(agentID) + "/schedules" }

func pathFleetAccessProfile(profileID string) string {
	return "/v1/fleet/access-profiles/" + profileID
}

// fleetSend performs one request against baseURL and returns the response
// whatever its status. Unlike send it keeps the response headers and writes
// the query in the order given.
func (c *Client) fleetSend(ctx context.Context, baseURL, method, path string, params []Param, body []byte, headers http.Header) (int, http.Header, []byte, error) {
	origin, prefix, err := hostbackend.SplitBaseURL(baseURL)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
	}
	target := prefix + path
	for index, param := range params {
		separator := "&"
		if index == 0 {
			separator = "?"
		}
		target += separator + url.QueryEscape(param.Key) + "=" + url.QueryEscape(param.Value)
	}
	ctx = client.WithRawTimeout(ctx, requestTimeout)
	var status int
	var responseHeaders http.Header
	var responseBody []byte
	if body == nil {
		status, _, responseHeaders, responseBody, err = c.Origin(origin).RawDo(ctx, method, target, nil, headers)
	} else {
		status, _, responseHeaders, responseBody, err = c.Origin(origin).RawDo(ctx, method, target, bytes.NewReader(body), headers)
	}
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
	}
	return status, responseHeaders, responseBody, nil
}

// fleetGet is a GET under the public platform API, decoded keeping key order
// (nil for an empty body).
func (c *Client) fleetGet(ctx context.Context, path string, params []Param) (any, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	status, _, body, err := c.fleetSend(ctx, base, http.MethodGet, path, params, nil, http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, hostbackend.NewAPIError(status, body)
	}
	return decodeOrderedJSONBody(body, path)
}

func decodeOrderedJSONBody(body []byte, context string) (any, error) {
	if len(body) == 0 {
		return nil, nil
	}
	value, err := parseSerdeJSON(string(body))
	if err != nil {
		return nil, fmt.Errorf("failed to decode response from %s: %w", context, err)
	}
	return value, nil
}

// FleetAgent is the agent at its latest revision, with its raw file map, and
// whether Fleet confirmed the middleware beta (`Vary: LangSmith-Beta`). Fleet
// omits `middleware` both when there is none and when it ignores the beta, so
// only the header tells them apart.
func (c *Client) FleetAgent(ctx context.Context, agentID string) (any, bool, error) {
	path := pathFleetAgent(agentID)
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, false, err
	}
	status, headers, body, err := c.fleetSend(ctx, base, http.MethodGet, path, []Param{{Key: "include", Value: "files"}}, nil,
		http.Header{"Accept": {"application/json"}, fleetBetaHeader: {fleetBetaValue}})
	if err != nil {
		return nil, false, err
	}
	betaConfirmed := false
	for _, value := range headers.Values("Vary") {
		for name := range strings.SplitSeq(value, ",") {
			if strings.EqualFold(strings.TrimSpace(name), fleetBetaHeader) {
				betaConfirmed = true
			}
		}
	}
	if status < 200 || status > 299 {
		return nil, false, hostbackend.NewAPIError(status, body)
	}
	agent, err := decodeOrderedJSONBody(body, path)
	return agent, betaConfirmed, err
}

// FleetMcpServers is the workspace's MCP servers. For a caller who may invoke
// them this includes header values, so callers must not persist the raw
// response.
func (c *Client) FleetMcpServers(ctx context.Context) ([]any, error) {
	value, err := c.fleetGet(ctx, pathFleetMcpServers, nil)
	if err != nil {
		return nil, err
	}
	items, ok := value.([]any)
	if !ok {
		return nil, errors.New("Fleet MCP servers response is not a list")
	}
	return items, nil
}

// ManagedToolsAskFirst is the tools on a Managed Tools server that ask before
// they run by default, sorted. Fleet keeps this per tool in the server's
// `tools/list` (`_meta.default_interrupt`), not on the agent, so an agent's
// `interrupt_config` omits it.
func (c *Client) ManagedToolsAskFirst(ctx context.Context, serverURL string) ([]string, error) {
	// The credentials only go to this LangSmith installation: same scheme,
	// host and port.
	origin, ok := urlOrigin(serverURL)
	if platform, platformOK := urlOrigin(c.PlatformBase()); !ok || !platformOK || origin != platform {
		return nil, fmt.Errorf("%s is not on this LangSmith installation", serverURL)
	}
	version, ok := PackageVersion()
	if !ok {
		version = "0.0.0"
	}
	initialize, err := marshalJSON(mcpRequest{
		JSONRPC: "2.0", ID: 1, Method: "initialize",
		Params: mcpInitializeParams{
			ProtocolVersion: mcpProtocolVersion,
			Capabilities:    struct{}{},
			ClientInfo:      mcpClientInfo{Name: "mda", Version: version},
		},
	})
	if err != nil {
		return nil, err
	}
	_, session, err := c.mcpCall(ctx, serverURL, "", initialize)
	if err != nil {
		return nil, err
	}
	if _, _, err := c.mcpCall(ctx, serverURL, session, []byte(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)); err != nil {
		return nil, err
	}
	askFirst := []string{}
	cursor := ""
	for {
		var params any = struct{}{}
		if cursor != "" {
			params = mcpCursorParams{Cursor: cursor}
		}
		request, err := marshalJSON(mcpRequest{JSONRPC: "2.0", ID: 2, Method: "tools/list", Params: params})
		if err != nil {
			return nil, err
		}
		response, _, err := c.mcpCall(ctx, serverURL, session, request)
		if err != nil {
			return nil, err
		}
		object, _ := response.(*OrderedObject)
		var result *OrderedObject
		if object != nil {
			raw, present := object.Get("result")
			if !present {
				return nil, errors.New("MCP tools/list returned no result")
			}
			result, _ = raw.(*OrderedObject)
		} else {
			return nil, errors.New("MCP tools/list returned no result")
		}
		next := ""
		if result != nil {
			tools, _ := result.values["tools"].([]any)
			for _, raw := range tools {
				tool, ok := raw.(*OrderedObject)
				if !ok {
					continue
				}
				meta, _ := tool.values["_meta"].(*OrderedObject)
				if meta == nil {
					continue
				}
				asks, _ := meta.values["default_interrupt"].(bool)
				if name, ok := tool.values["name"].(string); ok && asks {
					askFirst = append(askFirst, name)
				}
			}
			next, _ = result.values["nextCursor"].(string)
		}
		// An empty or repeated cursor would refetch the same page forever.
		if next == "" || next == cursor {
			slices.Sort(askFirst)
			return slices.Compact(askFirst), nil
		}
		cursor = next
	}
}

type mcpRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

type mcpInitializeParams struct {
	ProtocolVersion string        `json:"protocolVersion"`
	Capabilities    struct{}      `json:"capabilities"`
	ClientInfo      mcpClientInfo `json:"clientInfo"`
}

type mcpClientInfo struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

type mcpCursorParams struct {
	Cursor string `json:"cursor"`
}

// urlOrigin is the scheme, host and port of an http(s) URL, with the scheme's
// default port filled in, or false for anything else.
func urlOrigin(rawURL string) (string, bool) {
	parsed, ok := parseAbsoluteURL(rawURL)
	if !ok || parsed.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	port := parsed.Port()
	switch {
	case port != "":
	case scheme == "https":
		port = "443"
	case scheme == "http":
		port = "80"
	}
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	return scheme + "://" + strings.ToLower(parsed.Hostname()) + ":" + port, true
}

// mcpCall is one MCP Streamable HTTP request: the JSON-RPC response (nil for
// a notification) and the session id the server assigned, if any. serverURL
// is on this installation (see ManagedToolsAskFirst), so the request goes
// through the client that holds the credentials.
func (c *Client) mcpCall(ctx context.Context, serverURL, session string, body []byte) (any, string, error) {
	parsed, err := url.Parse(serverURL)
	if err != nil {
		return nil, "", fmt.Errorf("POST %s request failed: %w", serverURL, err)
	}
	path := parsed.EscapedPath()
	if parsed.RawQuery != "" {
		path += "?" + parsed.RawQuery
	}
	headers := http.Header{"Accept": {"application/json, text/event-stream"}}
	if session != "" {
		headers[mcpSessionHeader] = []string{session}
	}
	// A redirect is returned as it is: following one would resend the
	// credentials to wherever the answer points.
	ctx = client.WithoutRedirects(ctx)
	// A lookup that fails becomes a line in the export report, so a 403 here
	// isn't a credentials problem to hint about.
	ctx = client.ExpectForbidden(ctx)
	status, responseHeaders, responseBody, err := c.fleetSend(ctx, parsed.Scheme+"://"+parsed.Host, http.MethodPost, path, nil, body, headers)
	if err != nil {
		return nil, "", fmt.Errorf("POST %s request failed: %w", serverURL, errors.Unwrap(err))
	}
	assigned := responseHeaders.Get(mcpSessionHeader)
	if status < 200 || status > 299 {
		return nil, "", hostbackend.NewAPIError(status, responseBody)
	}
	text := string(responseBody)
	if strings.TrimSpace(text) == "" {
		return nil, assigned, nil
	}
	// A server may answer as a one-event stream instead of plain JSON.
	payload := text
	for line := range strings.Lines(text) {
		line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
		if data, ok := strings.CutPrefix(line, "data:"); ok {
			payload = data
		}
	}
	value, err := decodeOrderedJSONBody([]byte(payload), serverURL)
	return value, assigned, err
}

// FleetAccessProfile is one access profile (a sandbox policy) from
// `backend.sandbox_config.policy_ids`, or false when the caller can't read
// it. Fleet lets a profile be deleted while agents still list it.
func (c *Client) FleetAccessProfile(ctx context.Context, profileID string) (any, bool, error) {
	profile, err := c.fleetGet(client.ExpectForbidden(ctx), pathFleetAccessProfile(profileID), nil)
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && (apiErr.Status == http.StatusNotFound || apiErr.Status == http.StatusForbidden) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return profile, true, nil
}

// FleetAgentSchedules is every cron schedule of the agent, across pages.
func (c *Client) FleetAgentSchedules(ctx context.Context, agentID string) ([]any, error) {
	path := pathFleetAgentSchedules(agentID)
	schedules := []any{}
	cursor := ""
	for {
		params := []Param{{Key: "page_size", Value: fleetSchedulesPageSize}}
		if cursor != "" {
			params = append(params, Param{Key: "cursor", Value: cursor})
		}
		page, err := c.fleetGet(ctx, path, params)
		if err != nil {
			return nil, err
		}
		object, _ := page.(*OrderedObject)
		var items []any
		ok := false
		if object != nil {
			items, ok = object.values["items"].([]any)
		}
		if !ok {
			return nil, errors.New("Fleet schedules response has no items array")
		}
		schedules = append(schedules, items...)
		// An empty or repeated cursor would refetch the same page forever.
		next, _ := object.values["next_cursor"].(string)
		if next == "" || next == cursor {
			return schedules, nil
		}
		cursor = next
	}
}

// fleetOptionalRead marks a read the export carries on without, so its 403
// doesn't print the credentials hint.
func fleetOptionalRead(ctx context.Context) context.Context {
	return client.ExpectForbidden(ctx)
}
