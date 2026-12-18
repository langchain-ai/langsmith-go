package mda

// Port of crates/mda/src/langsmith/urls.rs (the paths ported commands use) and
// of the URL derivation helpers in crates/mda/src/langsmith/mod.rs.

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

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
