package mda

// Port of crates/mda/src/langsmith/urls.rs (the paths ported commands use) and
// of the URL derivation helpers in crates/mda/src/langsmith/mod.rs.

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// restSuffix is the REST suffix SDK endpoints carry, which installation bases
// drop.
const restSuffix = "/api/v1"

func withoutRestSuffix(path string) string {
	return strings.TrimSuffix(path, restSuffix)
}

// Paths under the host backend (Deployments) base.
const pathDeployments = "/v2/deployments"

func pathDeployment(deploymentID string) string {
	return pathDeployments + "/" + deploymentID
}

func pathDeploymentUploadURL(deploymentID string) string {
	return pathDeployment(deploymentID) + "/upload-url"
}

func pathDeploymentRevisions(deploymentID string) string {
	return pathDeployment(deploymentID) + "/revisions"
}

func pathDeploymentRevision(deploymentID, revisionID string) string {
	return pathDeploymentRevisions(deploymentID) + "/" + revisionID
}

// deploymentDashboardURL is a deployment's page in the LangSmith web app at
// dashboardURL.
func deploymentDashboardURL(dashboardURL, workspaceID, deploymentID string) string {
	return dashboardURL + "/o/" + workspaceID + "/host/deployments/" + deploymentID
}

// deploymentStudioChatURL is the Studio chat for a deployment, under the
// dashboard's own base path. It reports false when either id is blank or a
// dot segment, or dashboardURL is not an absolute URL.
func deploymentStudioChatURL(dashboardURL, workspaceID, deploymentID string) (string, bool) {
	for _, id := range []string{workspaceID, deploymentID} {
		switch strings.TrimSpace(id) {
		case "", ".", "..":
			return "", false
		}
	}
	u, err := url.Parse(dashboardURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", false
	}
	base := strings.TrimSuffix(u.EscapedPath(), "/")
	escaped := base + "/o/" + url.PathEscape(workspaceID) + "/studio/thread"
	path, err := url.PathUnescape(escaped)
	if err != nil {
		return "", false
	}
	u.Path, u.RawPath = path, escaped
	query := "hostProjectId=" + url.QueryEscape(deploymentID) +
		"&organizationId=" + url.QueryEscape(workspaceID) + "&mode=chat"
	if u.RawQuery != "" {
		query = u.RawQuery + "&" + query
	}
	u.RawQuery = query
	return u.String(), true
}

func pathDeployLogs(deploymentID string) string {
	return "/v1/projects/" + deploymentID + "/deploy_logs"
}

// Agent Auth paths, under Client.PublicPlatformBase.
const (
	pathAgentAuthConnections                = "/v1/agent-auth/connections"
	pathAgentAuthOAuthProviders             = "/v1/agent-auth/oauth-providers"
	pathAgentAuthOAuthAuthorizationSessions = "/v1/agent-auth/oauth-authorization-sessions"
	pathAgentAuthOAuthCallback              = "/v1/agent-auth/oauth/callback"
)

// idSegment is an Agent Auth id as a path segment: a UUID, or `invalid` so a
// malformed id cannot reach another route.
func idSegment(id string) string {
	if _, err := uuid.Parse(id); err == nil {
		return id
	}
	return "invalid"
}

func pathAgentAuthConnection(connectionID string) string {
	return pathAgentAuthConnections + "/" + idSegment(connectionID)
}

// Agent Auth apps: the apps a deployment's channels set up.
const pathAgentAuthApps = "/v1/agent-auth/apps"

func pathAgentAuthApp(appID string) string {
	return pathAgentAuthApps + "/" + appID
}

// Managed sandboxes, their snapshots and image registries (platform API).
const (
	pathSandboxes               = "/v2/sandboxes"
	pathSandboxBoxes            = "/v2/sandboxes/boxes"
	pathSandboxBoxesBatchDelete = "/v2/sandboxes/boxes/batch-delete"
	pathSandboxSnapshots        = pathSandboxes + "/snapshots"
	pathSandboxRegistries       = "/api/v2/sandboxes/registries"
)

func pathSandboxSnapshot(snapshotID string) string {
	return pathSandboxSnapshots + "/" + snapshotID
}

func pathSandboxRegistry(name string) string {
	return pathSandboxRegistries + "/" + encodePathSegment(name)
}

// encodePathSegment percent-encodes everything outside [A-Za-z0-9._-].
// Registry names are deployment-safe already; encode anyway.
func encodePathSegment(value string) string {
	var out strings.Builder
	for _, b := range []byte(value) {
		switch {
		case b >= 'A' && b <= 'Z', b >= 'a' && b <= 'z', b >= '0' && b <= '9', b == '-', b == '_', b == '.':
			out.WriteByte(b)
		default:
			fmt.Fprintf(&out, "%%%02X", b)
		}
	}
	return out.String()
}

func pathAgentAuthOAuthAuthorizationSession(sessionID string) string {
	return pathAgentAuthOAuthAuthorizationSessions + "/" + idSegment(sessionID)
}

func pathAgentAuthOAuthProvider(providerID string) string {
	return pathAgentAuthOAuthProviders + "/" + idSegment(providerID)
}

// Paths under Client.publicPlatformBase.
const pathWorkspaceInfo = "/v1/platform/workspaces/current/info"

// LangSmith's REST API (/api/v1), under the platform API base.
const (
	pathOrgsCurrent      = "/api/v1/orgs/current"
	pathWorkspaceSecrets = "/api/v1/workspaces/current/secrets"
	pathAgents           = "/api/v1/agents"
)

func pathAgent(agentID string) string {
	return pathAgents + "/" + agentID
}

func pathAgentEnvironments(agentID string) string {
	return pathAgent(agentID) + "/environments"
}

// pathAuth is LangSmith's `/auth` API; a self-hosted frontend routes it only
// as `/api/v1/auth`.
func pathAuth(selfHosted bool) string {
	if selfHosted {
		return "/v1/auth"
	}
	return "/auth"
}

// pathAuthPublic is LangSmith's `/auth/public`; a self-hosted frontend routes
// it only as `/api/v1/auth/public`.
func pathAuthPublic(selfHosted bool) string {
	if selfHosted {
		return "/v1/auth/public"
	}
	return "/auth/public"
}

// hostURLParts are the parsed pieces of a host-backend style URL.
type hostURLParts struct {
	scheme string
	// hostname has no port or path (e.g. eu.api.host.langchain.com).
	hostname string
	// trimmed is the original URL with trailing slashes removed.
	trimmed string
}

// parseHostURL splits a host-backend URL into scheme and hostname for
// sibling-service mapping.
func parseHostURL(hostURL string) hostURLParts {
	trimmed := strings.TrimRight(hostURL, "/")
	scheme, afterScheme := "https", trimmed
	if s, rest, ok := strings.Cut(trimmed, "://"); ok && s != "" {
		scheme, afterScheme = s, rest
	}
	hostPort, _, _ := strings.Cut(afterScheme, "/")
	hostname, _, _ := strings.Cut(hostPort, ":")
	return hostURLParts{scheme: scheme, hostname: hostname, trimmed: trimmed}
}

// langsmithAPIBaseURL derives the LangSmith API base
// (https://api.smith.langchain.com) from the host backend URL, preserving any
// regional prefix. It reports false for hosts that are not
// *.host.langchain.com, where the platform API location is unknown.
func langsmithAPIBaseURL(hostURL string) (string, bool) {
	parts := parseHostURL(hostURL)
	if !strings.HasSuffix(parts.hostname, "host.langchain.com") {
		return "", false
	}
	smith := strings.Replace(parts.hostname, "host.langchain.com", "smith.langchain.com", 1)
	return parts.scheme + "://" + smith, true
}

// langsmithHostBackendURL is the inverse of langsmithAPIBaseURL. It maps only
// api.smith.langchain.com and {region}.api.smith.langchain.com, not bare
// dashboard hosts like smith.langchain.com.
func langsmithHostBackendURL(platformURL string) (string, bool) {
	parts := parseHostURL(platformURL)
	if parts.hostname != "api.smith.langchain.com" && !strings.HasSuffix(parts.hostname, ".api.smith.langchain.com") {
		return "", false
	}
	host := strings.Replace(parts.hostname, "smith.langchain.com", "host.langchain.com", 1)
	return parts.scheme + "://" + host, true
}

// isSelfHostedHostBackendURL reports whether hostBackendURL is the Deployment
// API mounted by a self-hosted frontend. Origins and hostnames are
// configurable for self-hosted installations, so the resolved /api-host mount
// is the authoritative signal.
func isSelfHostedHostBackendURL(hostBackendURL string) bool {
	u, err := url.Parse(hostBackendURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return false
	}
	path := strings.TrimRight(u.Path, "/")
	return path[strings.LastIndexByte(path, '/')+1:] == "api-host"
}

// selfHostedHostBackendURL derives the Deployment API base mounted by a
// self-hosted frontend.
func selfHostedHostBackendURL(platformURL string) (string, bool) {
	return selfHostedURLWithSuffix(platformURL, "api-host")
}

// selfHostedPublicAPIBaseURL derives the public backend API base mounted by a
// self-hosted frontend.
func selfHostedPublicAPIBaseURL(platformURL string) (string, bool) {
	return selfHostedURLWithSuffix(platformURL, "api")
}

func selfHostedURLWithSuffix(platformURL, suffix string) (string, bool) {
	u, err := url.Parse(platformURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return "", false
	}
	path := withoutRestSuffix(strings.TrimRight(u.Path, "/"))
	if path[strings.LastIndexByte(path, '/')+1:] != suffix {
		path += "/" + suffix
	}
	u.Path, u.RawPath, u.RawQuery, u.Fragment = path, "", "", ""
	return strings.TrimRight(u.String(), "/"), true
}
