package projectauth

// Port of the endpoint resolution in crates/mda/src/deploy/helpers.rs
// (resolve_langsmith_api_bases, resolve_platform_api_url) and
// crates/mda/src/langsmith/login.rs (resolve_login_api_url,
// normalize_platform_api_url).

import "strings"

const (
	// DefaultHostURL is the default host backend API URL.
	DefaultHostURL = "https://api.host.langchain.com"
	// DefaultLocalHostBackendURL is the local langchainplus host backend
	// (Deployments API /v2/deployments).
	DefaultLocalHostBackendURL = "http://localhost:8300"
	// DefaultAPIURL is the default LangSmith platform API URL.
	DefaultAPIURL = "https://api.smith.langchain.com"

	// EndpointEnv names the LangSmith platform API (Fleet, secrets). It also
	// selects the matching host backend for SaaS (api.smith ↔ api.host) and the
	// local nginx→:8300 split when set to http://localhost:1980.
	EndpointEnv = "LANGSMITH_ENDPOINT"
	// WorkspaceIDEnv scopes LangSmith clients to a workspace.
	WorkspaceIDEnv = "LANGSMITH_WORKSPACE_ID"
	// APIKeyEnv is the LangSmith API key.
	APIKeyEnv = "LANGSMITH_API_KEY"
)

// RemovedAPIKeyEnvs are removed names that previously aliased APIKeyEnv.
var RemovedAPIKeyEnvs = []string{"LANGCHAIN_API_KEY"}

// ResolveAPIBases resolves the host backend and platform API bases from the
// platform endpoint a command targets ("" when none is configured).
//
// One endpoint is enough for every SaaS environment: name the platform API
// (https://eu.api.smith.langchain.com, …) and the matching host backend is
// derived (…api.host…). Local LangSmith serves Deployments on the host backend
// (:8300) and Fleet on nginx (:1980). Self-hosted LangSmith serves the
// platform API at the configured origin and the Deployment API below
// /api-host on that origin.
func ResolveAPIBases(endpoint string) (host, platform string) {
	endpoint = strings.TrimRight(endpoint, "/")
	switch {
	case endpoint == "":
		host = DefaultHostURL
		platform = host
		if derived, ok := LangsmithAPIBaseURL(host); ok {
			platform = derived
		}
	case isLocalLangSmithNginx(endpoint):
		host, platform = DefaultLocalHostBackendURL, endpoint
	case IsLangSmithHostBackendHostname(ParseHostURL(endpoint).Hostname):
		// Allow pointing at the host backend directly; derive the platform.
		host, platform = endpoint, endpoint
		if derived, ok := LangsmithAPIBaseURL(host); ok {
			platform = derived
		}
	default:
		host, platform = endpoint, endpoint
		if derived, ok := LangsmithHostBackendURL(platform); ok {
			host = derived
		} else if derived, ok := SelfHostedHostBackendURL(platform); ok {
			host = derived
		}
	}
	return host, platform
}

// isLocalLangSmithNginx reports the local `poe run-auth` nginx that fronts
// Fleet but not /v2/deployments.
func isLocalLangSmithNginx(endpoint string) bool {
	parts := ParseHostURL(endpoint)
	switch parts.Hostname {
	case "localhost", "127.0.0.1", "::1", "[::1]":
	default:
		return false
	}
	// ParseHostURL strips the port from hostname; recover it from the authority.
	authority, _, _ := strings.Cut(strings.TrimPrefix(parts.Trimmed, parts.Scheme+"://"), "/")
	return strings.HasSuffix(authority, ":1980")
}

// NormalizePlatformAPIURL strips trailing slashes and an optional /api/v1 REST
// suffix. It returns "" when the value is blank after trimming.
func NormalizePlatformAPIURL(value string) string {
	return WithoutRestSuffix(strings.TrimRight(strings.TrimSpace(value), "/"))
}

// ResolvePlatformAPIURL resolves the platform API origin: the configured
// endpoint, else derived from the host backend (api.host.* → api.smith.*,
// including regional prefixes), else the host URL itself (local and custom
// single-origin installs), else the default.
func ResolvePlatformAPIURL(hostURL, endpoint string) string {
	if explicit := NormalizePlatformAPIURL(endpoint); explicit != "" {
		return explicit
	}
	if derived, ok := LangsmithAPIBaseURL(hostURL); ok {
		return derived
	}
	if host := NormalizePlatformAPIURL(hostURL); host != "" {
		return host
	}
	return DefaultAPIURL
}
