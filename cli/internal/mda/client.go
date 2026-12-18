package mda

// Port of the client in crates/mda/src/langsmith/mod.rs: Client, its request
// path, ApiError and the error-body humanizer. The transport is the langsmith
// CLI's SDK-backed client, which attaches the credentials (X-API-Key, or a
// refreshed OAuth bearer token) and the X-Tenant-Id header.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// Client is a JSON client for the LangSmith APIs. It sends the credentials
// (and optional workspace) on every request and routes calls to either the
// host backend or the platform API depending on the endpoint group.
type Client struct {
	// Transport sends the requests, as the credentials and workspace the
	// client was created with.
	*hostbackend.Transport
	credentials Credentials
	// hostBackendURL is the host backend base URL
	// (https://api.host.langchain.com), trailing slash trimmed.
	hostBackendURL string
	// platformAPIURL is the LangSmith platform API base URL
	// (https://api.smith.langchain.com), trailing slash trimmed.
	platformAPIURL string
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
		if derived, ok := projectauth.LangsmithAPIBaseURL(hostBackendURL); ok {
			platformAPIURL = derived
		} else {
			// Non-SaaS single-origin installs: Fleet often shares the host base.
			platformAPIURL = hostBackendURL
		}
	}
	return &Client{
		Transport:      hostbackend.NewTransport(credentials.Options, tenantID),
		credentials:    credentials,
		hostBackendURL: hostBackendURL,
		platformAPIURL: platformAPIURL,
	}, nil
}

// PlatformBase is the LangSmith platform API root.
func (c *Client) PlatformBase() string { return c.platformAPIURL }

// HostBackendBase is the host backend (Deployments) root.
func (c *Client) HostBackendBase() string { return c.hostBackendURL }

// IsSelfHosted reports whether this client reaches Deployments through a
// self-hosted frontend.
func (c *Client) IsSelfHosted() bool {
	return projectauth.IsSelfHostedHostBackendURL(c.hostBackendURL)
}

// PublicPlatformBase is the public platform API base for this installation.
// Self-hosted frontends reserve /api for backend traffic; SaaS and the direct
// local-development stack expose platform services at their API origin.
func (c *Client) PublicPlatformBase() (string, error) {
	if !c.IsSelfHosted() {
		return c.platformAPIURL, nil
	}
	base, ok := projectauth.SelfHostedPublicAPIBaseURL(c.platformAPIURL)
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

// RequestAgentServer is Request against a deployed Agent Server, using
// LangSmith auth even when the deployment registers a custom auth handler.
// LangGraph Platform's API middleware short-circuits to LangSmith auth when
// this header is present; otherwise the custom handler runs and rejects the
// call with a 401. Use it for control-plane calls against the Agent Server
// (e.g. cron reconciliation).
func (c *Client) RequestAgentServer(ctx context.Context, baseURL, method, path string, params []Param, payload any) (any, error) {
	status, body, err := c.SendWithHeaders(ctx, baseURL, method, path, params, payload, requestTimeout, http.Header{"X-Auth-Scheme": {"langsmith"}})
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, hostbackend.NewAPIError(status, body)
	}
	return hostbackend.DecodeJSONBody(body, path)
}

// requireStr extracts a required string field from a JSON object.
func requireStr(value any, key, context string) (string, error) {
	fields, _ := value.(map[string]any)
	if text, ok := fields[key].(string); ok {
		return text, nil
	}
	return "", fmt.Errorf("%s: response missing string field '%s'", context, key)
}

// requestTimeout is the per-request timeout.
const requestTimeout = hostbackend.RequestTimeout

type (
	// Param is one query parameter.
	Param = hostbackend.Param
	// APIError is an unsuccessful HTTP response from a LangSmith API.
	APIError = hostbackend.APIError
)

// IsRefusal reports whether err is LangSmith refusing the request (HTTP 401 or
// 403), rather than failing to answer it.
func IsRefusal(err error) bool { return hostbackend.IsRefusal(err) }
