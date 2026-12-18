package mda

// The rules for where a command's LangSmith calls go and who they go as
// (ported from crates/mda/src/deploy/langsmith_context.rs) live in
// internal/projectauth, which internal/agentserver shares. This file keeps
// mda's names for them and the parts that need mda's own Client.

import (
	"context"

	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

type (
	// Env is where a command reads its settings from.
	Env = projectauth.Env
	// EnvOrigin is where Env.LookupWithOrigin found a value.
	EnvOrigin = projectauth.EnvOrigin
	// CLIAuth is what the langsmith CLI resolved before the project's env
	// file is considered.
	CLIAuth = projectauth.CLIAuth
	// Endpoints are the LangSmith installation a command targets.
	Endpoints = projectauth.Endpoints
	// Credentials authenticate requests to LangSmith.
	Credentials = projectauth.Credentials
	// CredentialSource is where the credentials a command uses came from.
	CredentialSource = projectauth.CredentialSource
	// SourceKind is the kind of place a command's credentials came from.
	SourceKind = projectauth.SourceKind
	// Handoff is the LangSmith environment to give the packaged mda.
	Handoff = projectauth.Handoff
)

const (
	EnvOriginShell = projectauth.EnvOriginShell
	EnvOriginFile  = projectauth.EnvOriginFile

	SourceEnvFile    = projectauth.SourceEnvFile
	SourceProcessEnv = projectauth.SourceProcessEnv
	SourceFlag       = projectauth.SourceFlag
	SourceProfile    = projectauth.SourceProfile

	DefaultHostURL             = projectauth.DefaultHostURL
	DefaultLocalHostBackendURL = projectauth.DefaultLocalHostBackendURL
	DefaultAPIURL              = projectauth.DefaultAPIURL
	EndpointEnv                = projectauth.EndpointEnv
	WorkspaceIDEnv             = projectauth.WorkspaceIDEnv
	APIKeyEnv                  = projectauth.APIKeyEnv
	WorkspaceFlagHint          = projectauth.WorkspaceFlagHint
)

// ResolveEndpoints picks the installation a command targets.
func ResolveEndpoints(env Env, auth CLIAuth, hostOverride string) Endpoints {
	return projectauth.ResolveEndpoints(env, auth, hostOverride)
}

// ResolveCredentials resolves LangSmith credentials for a command.
func ResolveCredentials(env Env, envPath string, auth CLIAuth) (Credentials, error) {
	return projectauth.ResolveCredentials(env, envPath, auth)
}

// ResolveHandoff resolves what the packaged mda is given.
func ResolveHandoff(env Env, envPath string, auth CLIAuth, hostOverride, workspaceFlag string) (Handoff, error) {
	return projectauth.ResolveHandoff(env, envPath, auth, hostOverride, workspaceFlag)
}

// Context is endpoints plus the credentials and workspace every LangSmith
// request carries.
type Context struct {
	projectauth.Context
}

// ResolveContext resolves endpoints, then credentials, then the workspace,
// by projectauth.ResolveContext's rules.
func ResolveContext(env Env, envPath string, auth CLIAuth, hostOverride, workspaceFlag, workspaceHint string) (*Context, error) {
	resolved, err := projectauth.ResolveContext(env, envPath, auth, hostOverride, workspaceFlag, workspaceHint)
	if err != nil {
		return nil, err
	}
	return &Context{Context: *resolved}, nil
}

// ResolveVerifiedContext is ResolveContext that then fails as VerifyAPIKey does
// when LangSmith refuses the credentials. For commands whose first LangSmith
// call would otherwise turn a bad key into a misleading 403.
func ResolveVerifiedContext(ctx context.Context, env Env, envPath string, auth CLIAuth, hostOverride, workspaceFlag, workspaceHint string) (*Context, error) {
	resolved, err := ResolveContext(env, envPath, auth, hostOverride, workspaceFlag, workspaceHint)
	if err != nil {
		return nil, err
	}
	c, err := resolved.Client()
	if err != nil {
		return nil, err
	}
	if _, err := VerifyAPIKey(ctx, c, resolved.Credentials.Source, resolved.WorkspaceID); err != nil {
		return nil, err
	}
	return resolved, nil
}

// Client returns a client for the host backend and platform API.
func (c *Context) Client() (*Client, error) {
	return NewClient(c.Endpoints.HostURL, c.Endpoints.PlatformAPIURL, c.Credentials, c.WorkspaceID)
}
