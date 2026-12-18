package hostbackend

// Port of the request path of the client in crates/mda/src/langsmith/mod.rs:
// JSON requests, ApiError and the error-body humanizer. The transport is the
// langsmith CLI's SDK-backed client, which attaches the credentials (X-API-Key,
// or a refreshed OAuth bearer token) and the X-Tenant-Id header.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// RequestTimeout is the per-request timeout.
const RequestTimeout = 30 * time.Second

// Transport sends JSON requests to LangSmith base URLs as one set of
// credentials and one workspace. A base URL may carry a path (a self-hosted
// /api-host or /api mount) that every request path hangs off.
type Transport struct {
	options  client.Options
	tenantID string

	mu      sync.Mutex
	origins map[string]*client.Client
}

// NewTransport creates a transport that authenticates as options (its URL and
// workspace are unused: they are set per base URL) and names tenantID as the
// workspace, or none when it is "".
func NewTransport(options client.Options, tenantID string) *Transport {
	return &Transport{options: options, tenantID: tenantID, origins: map[string]*client.Client{}}
}

// Options are the credentials requests are sent with.
func (c *Transport) Options() client.Options { return c.options }

// TenantID is the workspace requests name, "" for none.
func (c *Transport) TenantID() string { return c.tenantID }

// Param is one query parameter.
type Param struct{ Key, Value string }

// Request performs a request against baseURL and decodes the JSON response
// (nil when the body is empty).
func (c *Transport) Request(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, error) {
	return c.RequestWithTimeout(ctx, baseURL, method, path, params, payload, RequestTimeout)
}

// RequestWithTimeout is Request with its own timeout.
func (c *Transport) RequestWithTimeout(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration) (any, error) {
	status, body, err := c.Send(ctx, baseURL, method, path, params, payload, timeout)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, NewAPIError(status, body)
	}
	return DecodeJSONBody(body, path)
}

// RequestOptional is Request that treats HTTP 404 as (nil, false, nil).
// Teardown paths are idempotent: a resource that is already gone is a success.
func (c *Transport) RequestOptional(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, bool, error) {
	status, body, err := c.Send(ctx, baseURL, method, path, params, payload, RequestTimeout)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if status < 200 || status > 299 {
		return nil, false, NewAPIError(status, body)
	}
	value, err := DecodeJSONBody(body, path)
	return value, err == nil, err
}

// Send performs a request and returns the status and raw body, whatever the
// status.
func (c *Transport) Send(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration) (int, []byte, error) {
	return c.SendWithHeaders(ctx, baseURL, method, path, params, payload, timeout, nil)
}

// SendWithHeaders is Send with extra request headers.
func (c *Transport) SendWithHeaders(ctx context.Context, baseURL, method, path string, params []Param, payload any, timeout time.Duration, extra http.Header) (int, []byte, error) {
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
	return c.SendBody(ctx, baseURL, method, path, params, body, timeout, extra)
}

// SendBody sends an already-encoded body (nil for none). The request is JSON
// unless extra carries another Content-Type.
func (c *Transport) SendBody(ctx context.Context, baseURL, method, path string, params []Param, body *bytes.Reader, timeout time.Duration, extra http.Header) (int, []byte, error) {
	origin, prefix, err := SplitBaseURL(baseURL)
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

	// A followed redirect would resend the API key, the workspace and a
	// POST or PATCH body to wherever the response points.
	ctx = client.WithoutRedirects(client.WithRawTimeout(ctx, timeout))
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
		status, _, _, respBody, err = c.Origin(origin).RawDo(ctx, method, target, nil, headers)
	} else {
		status, _, _, respBody, err = c.Origin(origin).RawDo(ctx, method, target, body, headers)
	}
	if err != nil {
		return 0, nil, fmt.Errorf("%s %s request failed: %w", method, path, err)
	}
	return status, respBody, nil
}

// Origin returns the SDK-backed client for one scheme://host, created on
// first use so each base URL a command reaches shares the credentials.
func (c *Transport) Origin(origin string) *client.Client {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.origins[origin]; ok {
		return existing
	}
	options := c.options
	options.APIURL = origin
	options.WorkspaceID = c.tenantID
	created := client.NewWithOptions(options)
	c.origins[origin] = created
	return created
}

// SplitBaseURL splits a base URL into its origin and path prefix: the SDK
// client addresses an origin, and a self-hosted base carries a path
// (/api-host, /api) that every request path hangs off.
func SplitBaseURL(baseURL string) (origin, prefix string, err error) {
	u, err := url.Parse(baseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", "", fmt.Errorf("invalid LangSmith URL %q", baseURL)
	}
	return u.Scheme + "://" + u.Host, strings.TrimRight(u.EscapedPath(), "/"), nil
}

// DecodeJSONBody decodes a response body, nil when it is empty. context names
// the request in the error.
func DecodeJSONBody(body []byte, context string) (any, error) {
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
	// Type is the last segment of an RFC 7807 problem type, such as
	// github-installation-not-found; empty for any other response.
	Type string
}

// NewAPIError is the error for an unsuccessful response.
func NewAPIError(status int, body []byte) error {
	text := string(body)
	detail, ok := HumanizeErrorBody(text)
	if !ok {
		detail = text
		if detail == "" {
			// Error always prints the status, so this must not repeat it.
			detail = "the server sent no detail"
		}
	}
	// WithHTTPStatus lets the langsmith exit codes see the status.
	return client.WithHTTPStatus(&APIError{Status: status, Detail: detail, Type: problemType(body)}, status)
}

// problemType is the last segment of body's RFC 7807 type, or "".
func problemType(body []byte) string {
	var problem struct {
		Type string `json:"type"`
	}
	if json.Unmarshal(body, &problem) != nil {
		return ""
	}
	return problem.Type[strings.LastIndex(problem.Type, "/")+1:]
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

// HumanizeErrorBody turns a host-backend error response body into a concise
// message, avoiding raw JSON in user-facing errors. It handles FastAPI-style
// payloads where `detail` is a string, an array of {loc, msg} validation
// errors, or an {error, message} envelope, and reports false when the body has
// no recognizable detail.
func HumanizeErrorBody(text string) (string, bool) {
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
