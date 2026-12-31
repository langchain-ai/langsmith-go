package projectauth

// Port of the URL derivation helpers in crates/mda/src/langsmith/mod.rs: how
// a LangSmith platform API URL and its host backend (Deployments) URL are
// derived from each other, for SaaS regions and for self-hosted installs.

import (
	"net/url"
	"strings"
)

// restSuffix is the REST suffix SDK endpoints carry, which installation bases
// drop.
const restSuffix = "/api/v1"

// WithoutRestSuffix drops a trailing /api/v1 from path.
func WithoutRestSuffix(path string) string {
	return strings.TrimSuffix(path, restSuffix)
}

// HostURLParts are the parsed pieces of a host-backend style URL.
type HostURLParts struct {
	Scheme string
	// Hostname has no port or path (e.g. eu.api.host.langchain.com).
	Hostname string
	// Trimmed is the original URL with trailing slashes removed.
	Trimmed string
}

// ParseHostURL splits a host-backend URL into scheme and hostname for
// sibling-service mapping.
func ParseHostURL(hostURL string) HostURLParts {
	trimmed := strings.TrimRight(hostURL, "/")
	scheme, afterScheme := "https", trimmed
	if s, rest, ok := strings.Cut(trimmed, "://"); ok && s != "" {
		scheme, afterScheme = s, rest
	}
	hostPort, _, _ := strings.Cut(afterScheme, "/")
	hostname, _, _ := strings.Cut(hostPort, ":")
	return HostURLParts{Scheme: scheme, Hostname: hostname, Trimmed: trimmed}
}

func canonicalHostname(hostname string) string {
	return strings.ToLower(strings.TrimSuffix(hostname, "."))
}

// IsLangSmithHostBackendHostname reports whether hostname is
// host.langchain.com or a subdomain of it.
func IsLangSmithHostBackendHostname(hostname string) bool {
	host := canonicalHostname(hostname)
	return host == "host.langchain.com" || strings.HasSuffix(host, ".host.langchain.com")
}

// LangsmithAPIBaseURL derives the LangSmith API base
// (https://api.smith.langchain.com) from the host backend URL, preserving any
// regional prefix. It reports false for hosts that are not
// *.host.langchain.com, where the platform API location is unknown.
func LangsmithAPIBaseURL(hostURL string) (string, bool) {
	parts := ParseHostURL(hostURL)
	if !IsLangSmithHostBackendHostname(parts.Hostname) {
		return "", false
	}
	smith := strings.TrimSuffix(canonicalHostname(parts.Hostname), "host.langchain.com") + "smith.langchain.com"
	return parts.Scheme + "://" + smith, true
}

// LangsmithHostBackendURL is the inverse of LangsmithAPIBaseURL. It maps only
// api.smith.langchain.com and {region}.api.smith.langchain.com, not bare
// dashboard hosts like smith.langchain.com.
func LangsmithHostBackendURL(platformURL string) (string, bool) {
	parts := ParseHostURL(platformURL)
	hostname := canonicalHostname(parts.Hostname)
	if hostname != "api.smith.langchain.com" && !strings.HasSuffix(hostname, ".api.smith.langchain.com") {
		return "", false
	}
	host := strings.TrimSuffix(hostname, "smith.langchain.com") + "host.langchain.com"
	return parts.Scheme + "://" + host, true
}

// IsSelfHostedHostBackendURL reports whether hostBackendURL is the Deployment
// API mounted by a self-hosted frontend. Origins and hostnames are
// configurable for self-hosted installations, so the resolved /api-host mount
// is the authoritative signal.
func IsSelfHostedHostBackendURL(hostBackendURL string) bool {
	u, err := url.Parse(hostBackendURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	path := strings.TrimRight(u.Path, "/")
	return path[strings.LastIndexByte(path, '/')+1:] == "api-host"
}

// SelfHostedHostBackendURL derives the Deployment API base mounted by a
// self-hosted frontend.
func SelfHostedHostBackendURL(platformURL string) (string, bool) {
	return selfHostedURLWithSuffix(platformURL, "api-host")
}

// SelfHostedPublicAPIBaseURL derives the public backend API base mounted by a
// self-hosted frontend.
func SelfHostedPublicAPIBaseURL(platformURL string) (string, bool) {
	return selfHostedURLWithSuffix(platformURL, "api")
}

func selfHostedURLWithSuffix(platformURL, suffix string) (string, bool) {
	u, err := url.Parse(platformURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	path := WithoutRestSuffix(strings.TrimRight(u.Path, "/"))
	if path[strings.LastIndexByte(path, '/')+1:] != suffix {
		path += "/" + suffix
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = path, "", "", ""
	return strings.TrimRight(u.String(), "/"), true
}
