package mda

// Port of the client in crates/mda/src/langsmith/mod.rs: Client, its request
// path, ApiError and the error-body humanizer. The transport is the langsmith
// CLI's SDK-backed client, which attaches the credentials (X-API-Key, or a
// refreshed OAuth bearer token) and the X-Tenant-Id header.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// requestTimeout is the per-request timeout.
const requestTimeout = 30 * time.Second

// Client is a JSON client for the LangSmith APIs. It sends the credentials
// (and optional workspace) on every request and routes calls to either the
// host backend or the platform API depending on the endpoint group.
type Client struct {
	credentials Credentials
	tenantID    string
	// hostBackendURL is the host backend base URL
	// (https://api.host.langchain.com), trailing slash trimmed.
	hostBackendURL string
	// platformAPIURL is the LangSmith platform API base URL
	// (https://api.smith.langchain.com), trailing slash trimmed.
	platformAPIURL string

	mu      sync.Mutex
	origins map[string]*client.Client
}

// NewClient creates a client for hostBackendURL and platformAPIURL.
//
// Local LangSmith splits these: host backend (:8300, /v2/deployments) vs nginx
// (:1980, /v1/fleet/*). A blank platformAPIURL is derived from the host
// (api.host.* → api.smith.*), else shares its base. Commands build clients
// through Context.
func NewClient(hostBackendURL, platformAPIURL string, credentials Credentials, tenantID string) (*Client, error) {
	if hostBackendURL == "" {
		return nil, errors.New("Host backend URL is required")
	}
	hostBackendURL = strings.TrimRight(hostBackendURL, "/")
	platformAPIURL = strings.TrimRight(strings.TrimSpace(platformAPIURL), "/")
	if platformAPIURL == "" {
		if derived, ok := langsmithAPIBaseURL(hostBackendURL); ok {
			platformAPIURL = derived
		} else {
			// Non-SaaS single-origin installs: Fleet often shares the host base.
			platformAPIURL = hostBackendURL
		}
	}
	return &Client{
		credentials:    credentials,
		tenantID:       tenantID,
		hostBackendURL: hostBackendURL,
		platformAPIURL: platformAPIURL,
		origins:        map[string]*client.Client{},
	}, nil
}

// PlatformBase is the LangSmith platform API root.
func (c *Client) PlatformBase() string { return c.platformAPIURL }

// HostBackendBase is the host backend (Deployments) root.
func (c *Client) HostBackendBase() string { return c.hostBackendURL }

// IsSelfHosted reports whether this client reaches Deployments through a
// self-hosted frontend.
func (c *Client) IsSelfHosted() bool {
	return isSelfHostedHostBackendURL(c.hostBackendURL)
}

// PublicPlatformBase is the public platform API base for this installation.
// Self-hosted frontends reserve /api for backend traffic; SaaS and the direct
// local-development stack expose platform services at their API origin.
func (c *Client) PublicPlatformBase() (string, error) {
	if !c.IsSelfHosted() {
		return c.platformAPIURL, nil
	}
	base, ok := selfHostedPublicAPIBaseURL(c.platformAPIURL)
	if !ok {
		return "", errors.New("LangSmith platform API URL is invalid")
	}
	return base, nil
}

// PlatformAuthPath is the path of LangSmith's `/auth` API under
// PublicPlatformBase.
func (c *Client) PlatformAuthPath() string {
	return pathAuth(c.IsSelfHosted())
}

// SendsKeySecurely reports whether the credentials would travel encrypted: an
// https platform API, or plain http only to this machine (local LangSmith).
func (c *Client) SendsKeySecurely() bool {
	u, err := url.Parse(c.platformAPIURL)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "https":
		return true
	case "http":
		host := u.Hostname()
		if host == "localhost" {
			return true
		}
		ip := net.ParseIP(host)
		return ip != nil && ip.IsLoopback()
	}
	return false
}

// Param is one query parameter.
type Param struct{ Key, Value string }

// Request performs a request against baseURL and decodes the JSON response
// (nil when the body is empty).
func (c *Client) Request(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, error) {
	return c.RequestWithTimeout(ctx, baseURL, method, path, params, payload, requestTimeout)
}

// RequestWithTimeout is Request with its own timeout.
func (c *Client) RequestWithTimeout(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration) (any, error) {
	status, body, err := c.send(ctx, baseURL, method, path, params, payload, timeout)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, newAPIError(status, body)
	}
	return decodeJSONBody(body, path)
}

// RequestOptional is Request that treats HTTP 404 as (nil, false, nil).
// Teardown paths are idempotent: a resource that is already gone is a success.
func (c *Client) RequestOptional(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, bool, error) {
	status, body, err := c.send(ctx, baseURL, method, path, params, payload, requestTimeout)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if status < 200 || status > 299 {
		return nil, false, newAPIError(status, body)
	}
	value, err := decodeJSONBody(body, path)
	return value, err == nil, err
}

// RequestAgentServer is Request against a deployed Agent Server, using
// LangSmith auth even when the deployment registers a custom auth handler.
// LangGraph Platform's API middleware short-circuits to LangSmith auth when
// this header is present; otherwise the custom handler runs and rejects the
// call with a 401. Use it for control-plane calls against the Agent Server
// (e.g. cron reconciliation).
func (c *Client) RequestAgentServer(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, error) {
	status, body, err := c.sendWithHeaders(ctx, baseURL, method, path, params, payload, requestTimeout, http.Header{"X-Auth-Scheme": {"langsmith"}})
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, newAPIError(status, body)
	}
	return decodeJSONBody(body, path)
}

func (c *Client) send(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration) (int, []byte, error) {
	return c.sendWithHeaders(ctx, baseURL, method, path, params, payload, timeout, nil)
}

func (c *Client) sendWithHeaders(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration, extra http.Header) (int, []byte, error) {
	var body *bytes.Reader
	switch {
	case payload != nil:
		data, err := json.Marshal(payload)
		if err != nil {
			return 0, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
		}
		body = bytes.NewReader(data)
	case method != http.MethodGet && method != http.MethodHead:
		// Bodyless POST/PATCH requests still need body framing: some gateways
		// (e.g. Google frontends) reject them with HTTP 411 otherwise.
		body = bytes.NewReader(nil)
	}
	return c.sendBody(ctx, baseURL, method, path, params, body, timeout, extra)
}

// sendBody sends an already-encoded body (nil for none). The request is JSON
// unless extra carries another Content-Type.
func (c *Client) sendBody(ctx context.Context, baseURL, method, path string, params []Param, body *bytes.Reader, timeout time.Duration, extra http.Header) (int, []byte, error) {
	origin, prefix, err := splitBaseURL(baseURL)
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
	}
	target := prefix + path
	if len(params) > 0 {
		query := url.Values{}
		for _, p := range params {
			query.Add(p.Key, p.Value)
		}
		target += "?" + query.Encode()
	}

	ctx = client.WithRawTimeout(ctx, timeout)
	headers := http.Header{"Accept": {"application/json"}}
	if c.tenantID == "" {
		// No workspace is named for this LangSmith, so none is sent: without
		// this the SDK falls back to LANGSMITH_WORKSPACE_ID in the shell,
		// which names a workspace of the LangSmith the shell points at.
		headers["X-Tenant-Id"] = nil
	}
	for name, values := range extra {
		headers[name] = values
	}
	var status int
	var respBody []byte
	if body == nil {
		status, _, _, respBody, err = c.origin(origin).RawDo(ctx, method, target, nil, headers)
	} else {
		status, _, _, respBody, err = c.origin(origin).RawDo(ctx, method, target, body, headers)
	}
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
	}
	return status, respBody, nil
}

// origin returns the SDK-backed client for one scheme://host, created on
// first use so each base URL a command reaches shares the credentials.
func (c *Client) origin(origin string) *client.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.origins[origin]; ok {
		return existing
	}
	options := c.credentials.Options
	options.APIURL = origin
	options.WorkspaceID = c.tenantID
	created := client.NewWithOptions(options)
	c.origins[origin] = created
	return created
}

// splitBaseURL splits a base URL into its origin and path prefix: the SDK
// client addresses an origin, and a self-hosted base carries a path
// (/api-host, /api) that every request path hangs off.
func splitBaseURL(baseURL string) (origin, prefix string, err error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", fmt.Errorf("invalid LangSmith URL %q", baseURL)
	}
	return u.Scheme + "://" + u.Host, strings.TrimRight(u.EscapedPath(), "/"), nil
}

func decodeJSONBody(body []byte, context string) (any, error) {
	if len(body) == 0 {
		return nil, nil
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("failed to decode response from %s: %w", context, err)
	}
	return value, nil
}

// APIError is an unsuccessful HTTP response from a LangSmith API.
//
// It carries the status next to the humanized detail so callers can react to a
// specific server condition instead of pattern-matching a message. Error keeps
// the "{detail} (HTTP {code})" shape the mda CLI has always printed.
type APIError struct {
	// Status is the status the API returned.
	Status int
	// Detail is the server's explanation, humanized, falling back to the raw
	// body and then to a stand-in when the response explained nothing.
	Detail string
}

func newAPIError(status int, body []byte) error {
	text := string(body)
	detail, ok := humanizeErrorBody(text)
	if !ok {
		detail = text
		if detail == "" {
			// Error always prints the status, so this must not repeat it.
			detail = "the server sent no detail"
		}
	}
	// WithHTTPStatus lets the langsmith exit codes see the status.
	return client.WithHTTPStatus(&APIError{Status: status, Detail: detail}, status)
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s (HTTP %d)", e.Detail, e.Status)
}

// IsRefusal reports whether err is LangSmith refusing the request (HTTP 401 or
// 403), rather than failing to answer it.
func IsRefusal(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden)
}

// humanizeErrorBody turns a host-backend error response body into a concise
// message, avoiding raw JSON in user-facing errors. It handles FastAPI-style
// payloads where `detail` is a string, an array of {loc, msg} validation
// errors, or an {error, message} envelope, and reports false when the body has
// no recognizable detail.
func humanizeErrorBody(text string) (string, bool) {
	var value map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return "", false
	}
	raw, ok := value["detail"]
	if !ok {
		return "", false
	}
	var detail any
	if err := json.Unmarshal(raw, &detail); err != nil {
		return "", false
	}
	switch detail := detail.(type) {
	case string:
		return detail, true
	case []any:
		var messages []string
		for _, item := range detail {
			if message, ok := formatValidationItem(item); ok {
				messages = append(messages, message)
			}
		}
		if len(messages) == 0 {
			return "", false
		}
		return strings.Join(messages, "; "), true
	case map[string]any:
		if message, ok := detail["message"].(string); ok {
			return message, true
		}
		return compactJSON(raw), true
	default:
		return compactJSON(raw), true
	}
}

func compactJSON(raw json.RawMessage) string {
	var out bytes.Buffer
	if err := json.Compact(&out, raw); err != nil {
		return string(raw)
	}
	return out.String()
}

// formatValidationItem formats one FastAPI validation error, surfacing the
// offending property path. Well-known error types are rewritten into friendlier
// phrasing; anything else falls back to the server-provided msg.
func formatValidationItem(item any) (string, bool) {
	fields, _ := item.(map[string]any)
	field, hasField := fieldPath(fields)
	errorType, _ := fields["type"].(string)
	switch errorType {
	case "missing", "value_error.missing":
		if hasField {
			return fmt.Sprintf("Missing required field '%s'", field), true
		}
		return "Missing a required field", true
	}
	message, ok := fields["msg"].(string)
	if !ok {
		return "", false
	}
	if hasField {
		return fmt.Sprintf("Invalid value for '%s': %s", field, message), true
	}
	return message, true
}

// fieldPath extracts the dotted property path from a validation error's loc,
// dropping the leading body/query location prefix.
func fieldPath(item map[string]any) (string, bool) {
	loc, ok := item["loc"].([]any)
	if !ok {
		return "", false
	}
	var parts []string
	skippingPrefix := true
	for _, part := range loc {
		var segment string
		switch part := part.(type) {
		case string:
			segment = part
		case float64:
			segment = strconv.FormatFloat(part, 'f', -1, 64)
		default:
			continue
		}
		if skippingPrefix && (segment == "body" || segment == "query") {
			continue
		}
		skippingPrefix = false
		parts = append(parts, segment)
	}
	return strings.Join(parts, "."), len(parts) > 0
}

// requireStr extracts a required string field from a JSON object.
func requireStr(value any, key, context string) (string, error) {
	fields, _ := value.(map[string]any)
	if text, ok := fields[key].(string); ok {
		return text, nil
	}
	return "", fmt.Errorf("%s: response missing string field '%s'", context, key)
}
