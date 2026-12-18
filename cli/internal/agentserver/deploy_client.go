package agentserver

// Port of the client factory in langgraph_cli/deploy.py
// (_create_host_backend_client, _discover_target and
// _call_host_backend_with_optional_tenant), with the credentials resolved by
// the langsmith CLI's own rules (internal/projectauth) in place of the
// Python CLI's API key lookups and prompts.

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// hostURLEnv overrides the deployment service's URL, as --host-url does.
const hostURLEnv = "LANGGRAPH_HOST_URL"

// DeployTarget is what the langsmith CLI resolved for a deploy command
// before the project's env file is read: its credentials and flags.
type DeployTarget struct {
	Auth projectauth.CLIAuth
	// HostURL is --host-url; LANGGRAPH_HOST_URL is read when it is empty.
	HostURL string
	// Environ reads the process environment; os.Getenv when nil.
	Environ func(string) string
	Stderr  io.Writer
}

func (t DeployTarget) getenv(key string) string {
	if t.Environ != nil {
		return t.Environ(key)
	}
	return os.Getenv(key)
}

func (t DeployTarget) stderr() io.Writer {
	if t.Stderr != nil {
		return t.Stderr
	}
	return os.Stderr
}

// projectEnv is the settings of a deploy command's project: the env file
// (or the langgraph.json's inline env) under the process environment. The
// Python CLI names the workspace LANGSMITH_TENANT_ID in the env file; it is
// read as LANGSMITH_WORKSPACE_ID.
func (t DeployTarget) projectEnv(envVars map[string]string) projectauth.Env {
	file := make(map[string]string, len(envVars))
	for key, value := range envVars {
		file[key] = value
	}
	if tenant := strings.TrimSpace(file[projectauth.TenantIDEnv]); tenant != "" {
		if strings.TrimSpace(file[projectauth.WorkspaceIDEnv]) == "" {
			file[projectauth.WorkspaceIDEnv] = tenant
		}
		delete(file, projectauth.TenantIDEnv)
	}
	return projectauth.Env{File: file, Process: t.getenv, Warn: t.stderr()}
}

// discoverTarget is _discover_target: the workspace and data plane the
// credentials deploy to. dataPlaneURL is "" for the installation's own
// control plane.
func discoverTarget(workspaces []workspace, tenantID string) (workspaceID, dataPlaneURL string, err error) {
	if tenantID != "" && len(workspaces) > 0 {
		var matching []workspace
		for _, candidate := range workspaces {
			if sameWorkspaceID(candidate.ID, tenantID) {
				matching = append(matching, candidate)
			}
		}
		if len(matching) == 0 {
			return "", "", fmt.Errorf("These credentials have no access to workspace %s. Check --workspace or %s.", tenantID, projectauth.WorkspaceIDEnv)
		}
		workspaces = matching
	}
	if len(workspaces) == 0 {
		return tenantID, "", nil
	}
	shared := workspaces[0].DataPlaneURL
	for _, candidate := range workspaces {
		if candidate.DataPlaneURL != shared {
			return tenantID, "", nil
		}
	}
	if shared == "" {
		return tenantID, "", nil
	}
	if len(workspaces) == 1 {
		return workspaces[0].ID, shared, nil
	}
	return "", shared, nil
}

// connect resolves the deployment service and the credentials for it.
// envVars is the project's env file, read from envPath.
//
// The credentials follow internal/projectauth: --api-key, LANGSMITH_API_KEY
// in the shell, then in the env file, then the profile; a profile's
// credentials only go to the installation the profile names. The control
// plane is --host-url when given, else the one of the LangSmith endpoint, or
// the data plane of the workspace when it has one.
func (t DeployTarget) connect(ctx context.Context, envVars map[string]string, envPath string) (*hostBackendClient, error) {
	env := t.projectEnv(envVars)
	hostURL := strings.TrimSpace(t.HostURL)
	if hostURL == "" {
		hostURL = strings.TrimSpace(t.getenv(hostURLEnv))
	}
	resolved, err := projectauth.ResolveContext(env, envPath, t.Auth, hostURL, "", "")
	if err != nil {
		return nil, err
	}
	credentials := resolved.Credentials
	langsmithEndpoint, _ := projectauth.ResolvePlatformEndpoint(env, t.Auth)
	if hostURL != "" {
		client := newHostBackendClient(resolveControlPlane(hostURL, langsmithEndpoint), credentials.Options, resolved.WorkspaceID)
		client.credentials = credentials.Source
		return client, nil
	}
	workspaces, err := listWorkspaces(ctx, credentials.Options, langSmithAPIURL(langsmithEndpoint))
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		fmt.Fprintln(t.stderr(), "Could not look up the LangSmith workspaces of these credentials; using the default LangSmith control plane.")
		workspaces = nil
	}
	workspaceID, dataPlaneURL, err := discoverTarget(workspaces, resolved.WorkspaceID)
	if err != nil {
		return nil, err
	}
	// The session of `langsmith auth login` is valid for every organization
	// the user belongs to and is not bound to a data plane, so it is not sent
	// to one: a data plane's URL is set by its organization's admins.
	if dataPlaneURL != "" && credentials.Source.Kind == projectauth.SourceProfile && credentials.Options.APIKey == "" {
		return nil, fmt.Errorf("This workspace deploys through its own data plane at %s, and the session from `langsmith auth login` "+
			"cannot be used there yet. Pass an API key of that workspace with --api-key or %s.", dataPlaneURL, projectauth.APIKeyEnv)
	}
	endpoints, err := controlPlaneForWorkspace(dataPlaneURL, langsmithEndpoint)
	if err != nil {
		return nil, err
	}
	client := newHostBackendClient(endpoints, credentials.Options, workspaceID)
	client.credentials = credentials.Source
	return client, nil
}

// explain rewrites the refusals of a first request that say something about
// the credentials rather than the request.
func (c *hostBackendClient) explain(err error) error {
	failure, ok := asHostBackendError(err)
	if !ok || failure.Status != 403 {
		return err
	}
	if strings.Contains(failure.Message, "requires workspace specification") {
		return newHostBackendError(fmt.Sprintf("These credentials are organization-scoped, so the request needs a workspace. "+
			"Choose one with --workspace or %s (the ID is under Settings > Workspaces in LangSmith).", projectauth.WorkspaceIDEnv), 403, failure.Detail)
	}
	if strings.Contains(strings.ToLower(failure.Message), "not enabled") {
		return newHostBackendError(fmt.Sprintf("LangSmith Agent Server hosting is not enabled for this organization. "+
			"Enable it at %s/host/deployments (ensure this matches the organization of %s).", c.endpoints.DashboardURL, c.credentials.Describe()), 403, failure.Detail)
	}
	return err
}
