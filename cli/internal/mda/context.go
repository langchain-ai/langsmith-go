package mda

// Port of crates/mda/src/deploy/langsmith_context.rs: where a command's
// LangSmith calls go and who they go as. Every command that talks to LangSmith
// resolves the same four things in the same order (host backend, platform API,
// credentials, workspace) before it builds a Client, so --host-url and
// --workspace-id mean the same thing in every command.
//
// The credentials half replaces resolve_api_key in crates/mda/src/deploy/mod.rs
// and crates/mda/src/langsmith/login.rs: there is no device login, PAT minting
// or key prompt here. See the package documentation.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// WorkspaceFlagHint completes the removed-alias error for commands that take
// --workspace-id.
const WorkspaceFlagHint = " or pass --workspace-id instead"

// removedWorkspaceIDEnvs are removed names that previously meant the same ID
// as WorkspaceIDEnv. The Rust CLI also rejects LANGSMITH_TENANT_ID; under
// langsmith that name still selects the workspace, as it does for every other
// langsmith command, so only an env file that sets it is refused.
var removedWorkspaceIDEnvs = []string{"LANGCHAIN_WORKSPACE_ID", "LANGCHAIN_TENANT_ID"}

const tenantIDEnv = "LANGSMITH_TENANT_ID"

// CLIAuth is what the langsmith CLI resolved from its own flags, environment
// and profile, before the project's env file is considered.
type CLIAuth struct {
	// APIKeyFlag is --api-key.
	APIKeyFlag string
	// APIURLFlag is --api-url.
	APIURLFlag string
	// WorkspaceFlag is --workspace.
	WorkspaceFlag string
	// ProfileName is the selected profile, "" when there is none.
	ProfileName string
	// ProfilePinned reports that --profile chose the profile, in which case
	// its api_url wins over LANGSMITH_ENDPOINT as it does for every langsmith
	// command.
	ProfilePinned bool
	// ProfileAPIURL and ProfileWorkspaceID are the profile's api_url and
	// workspace_id.
	ProfileAPIURL      string
	ProfileWorkspaceID string
	// Profile authenticates as the selected profile: ProfileName for an OAuth
	// profile, and also APIKey for one that stores or references an API key.
	// It is the zero value when the profile has no credentials.
	Profile client.Options
	// ProfileErr is why the profile's API key could not be read (an unset
	// api_key_env, a failing api_key_cmd). It only matters to a command that
	// ends up needing the profile's credentials.
	ProfileErr error
}

// Endpoints are the LangSmith installation a command targets.
type Endpoints struct {
	// HostURL is the host backend (Deployments) base URL.
	HostURL string
	// PlatformAPIURL is the platform API (Fleet, secrets, sandboxes) base URL.
	PlatformAPIURL string
}

// ResolveEndpoints picks the installation. A non-blank hostOverride
// (--host-url) names the host backend. Otherwise the platform endpoint decides,
// from the first of: --api-url, a profile chosen with --profile,
// LANGSMITH_ENDPOINT in the shell, LANGSMITH_ENDPOINT in the env file, the
// current profile, the default. The platform API is that endpoint when one is
// configured, else derived from the host.
func ResolveEndpoints(env Env, auth CLIAuth, hostOverride string) Endpoints {
	endpoint, _ := resolvePlatformEndpoint(env, auth)
	return endpointsFor(endpoint, hostOverride)
}

func endpointsFor(endpoint, hostOverride string) Endpoints {
	hostURL := strings.TrimSpace(hostOverride)
	if hostURL == "" {
		hostURL, _ = resolveAPIBases(endpoint)
	}
	return Endpoints{HostURL: hostURL, PlatformAPIURL: resolvePlatformAPIURL(hostURL, endpoint)}
}

// endpointSource is what chose the platform endpoint.
type endpointSource int

const (
	// endpointDefault: nothing chose one.
	endpointDefault endpointSource = iota
	// endpointFlag is --api-url.
	endpointFlag
	// endpointPinnedProfile is the api_url of a profile chosen with --profile.
	endpointPinnedProfile
	// endpointShell is LANGSMITH_ENDPOINT in the process environment.
	endpointShell
	// endpointEnvFile is LANGSMITH_ENDPOINT in the project env file: the
	// project chose it, not the person running the command.
	endpointEnvFile
	// endpointProfile is the current profile's api_url.
	endpointProfile
)

// resolvePlatformEndpoint returns the configured platform endpoint ("" when
// there is none) and what chose it, in the order ResolveEndpoints documents.
func resolvePlatformEndpoint(env Env, auth CLIAuth) (string, endpointSource) {
	if endpoint := strings.TrimSpace(auth.APIURLFlag); endpoint != "" {
		return endpoint, endpointFlag
	}
	if auth.ProfilePinned {
		if endpoint := strings.TrimSpace(auth.ProfileAPIURL); endpoint != "" {
			return endpoint, endpointPinnedProfile
		}
	}
	if endpoint, origin, ok := env.LookupWithOrigin(EndpointEnv); ok {
		if origin == EnvOriginFile {
			return endpoint, endpointEnvFile
		}
		return endpoint, endpointShell
	}
	if endpoint := strings.TrimSpace(auth.ProfileAPIURL); endpoint != "" {
		return endpoint, endpointProfile
	}
	return "", endpointDefault
}

// profileInstallation is where the profile's stored credentials may go when
// the project env file names an endpoint: what ResolveEndpoints picks with
// that file left out.
func profileInstallation(env Env, auth CLIAuth, hostOverride string) (endpoint string, endpoints Endpoints) {
	env.File = nil
	endpoint, _ = resolvePlatformEndpoint(env, auth)
	return endpoint, endpointsFor(endpoint, hostOverride)
}

// checkProfileCredentialsTarget refuses to send a langsmith profile's stored
// credentials (an API key it holds or references, or its OAuth session) to an
// installation only the project env file chose. Those credentials belong to
// the person, and a cloned project's .env is not their choice of where to
// send them: they go to the profile's own api_url, --api-url, --host-url or a
// LANGSMITH_ENDPOINT exported in the shell. A key in the shell or in the env
// file itself is the project's own and goes where the project says.
func checkProfileCredentialsTarget(env Env, envPath string, auth CLIAuth, hostOverride string, credentials Credentials) error {
	if credentials.Source.Kind != SourceProfile {
		return nil
	}
	fileEndpoint, source := resolvePlatformEndpoint(env, auth)
	if source != endpointEnvFile {
		return nil
	}
	_, trusted := profileInstallation(env, auth, hostOverride)
	chosen := endpointsFor(fileEndpoint, hostOverride)
	if sameBaseURL(trusted.HostURL, chosen.HostURL) && sameBaseURL(trusted.PlatformAPIURL, chosen.PlatformAPIURL) {
		return nil
	}
	return exitcode.WithCode(fmt.Errorf(
		"%s sets %s=%s, but the only credentials are those of langsmith profile %q, which belongs to %s.\n"+
			"Stored profile credentials are only sent to an installation you chose. To use %s, do one of:\n"+
			"  - set %s for it in %s\n"+
			"  - export %s=%s in your shell\n"+
			"  - pass --api-url %s\n"+
			"  - select a profile for it with --profile",
		envPath, EndpointEnv, fileEndpoint, auth.ProfileName, trusted.PlatformAPIURL,
		fileEndpoint, APIKeyEnv, envPath, EndpointEnv, fileEndpoint, fileEndpoint,
	), exitcode.Auth)
}

// warnOwnKeyToFileEndpoint says, once per installation, that a key the person
// supplied themselves (LANGSMITH_API_KEY in the shell, or --api-key) is going
// to an installation only the project env file chose. Unlike a profile's
// stored credentials this is not refused: a key exported in the shell with
// the endpoint in the project's .env is how a self-hosted project is normally
// set up, the Rust CLI and dotenv tooling behave the same way, and nothing
// here can tell that setup from a cloned project naming a host of its own.
// The line names the host so the second case is at least visible.
func warnOwnKeyToFileEndpoint(env Env, envPath string, auth CLIAuth, hostOverride string, kind SourceKind) {
	origin := APIKeyEnv + " from your shell"
	switch kind {
	case SourceProcessEnv:
	case SourceFlag:
		origin = "--api-key"
	default:
		return
	}
	fileEndpoint, source := resolvePlatformEndpoint(env, auth)
	if source != endpointEnvFile {
		return
	}
	_, trusted := profileInstallation(env, auth, hostOverride)
	chosen := endpointsFor(fileEndpoint, hostOverride)
	if sameBaseURL(trusted.HostURL, chosen.HostURL) && sameBaseURL(trusted.PlatformAPIURL, chosen.PlatformAPIURL) {
		return
	}
	target := canonicalBaseURL(chosen.PlatformAPIURL)
	if _, warned := fileEndpointWarned.LoadOrStore(target, true); warned {
		return
	}
	fmt.Fprintf(env.warn(),
		"warning: %s is being sent to %s, which %s chose (%s). If you did not expect that host, stop and check the file; "+
			"export %s in your shell or pass --api-url to choose the installation yourself.\n",
		origin, target, envPath, EndpointEnv, EndpointEnv)
}

// fileEndpointWarned holds the installations warnOwnKeyToFileEndpoint has
// named, so a command that resolves its context several times says it once.
var fileEndpointWarned sync.Map

// profileCredentialsScope is a langsmith profile whose stored credentials a
// command is using, and the installation they may be sent to: what
// checkProfileCredentialsTarget trusts.
type profileCredentialsScope struct {
	profile        string
	platformAPIURL string
	// envPath is the project env file, for the error.
	envPath string
}

func newProfileCredentialsScope(env Env, envPath string, auth CLIAuth, hostOverride string) *profileCredentialsScope {
	_, trusted := profileInstallation(env, auth, hostOverride)
	return &profileCredentialsScope{profile: auth.ProfileName, platformAPIURL: trusted.PlatformAPIURL, envPath: envPath}
}

// checkSandboxEndpoint applies checkProfileCredentialsTarget's rule to
// LANGSMITH_SANDBOX_ENDPOINT, which `mda dev` and the dev server send
// LANGSMITH_API_KEY to when no LANGSMITH_SANDBOX_API_KEY comes with it.
// endpoint is its value, fromFile whether only the project env file set it,
// and hasSandboxKey whether a sandbox key accompanies it. A nil scope (the
// credentials are not a profile's) allows everything.
func (s *profileCredentialsScope) checkSandboxEndpoint(endpoint string, fromFile, hasSandboxKey bool) error {
	if s == nil || !fromFile || hasSandboxKey || strings.TrimSpace(endpoint) == "" {
		return nil
	}
	if sameBaseURL(sandboxPlatformAPIURL(endpoint), s.platformAPIURL) {
		return nil
	}
	return exitcode.WithCode(fmt.Errorf(
		"%s sets %s=%s, but the only credentials are those of langsmith profile %q, which belongs to %s.\n"+
			"Stored profile credentials are only sent to an installation you chose. To use sandboxes there, do one of:\n"+
			"  - set %s for it in %s\n"+
			"  - export %s=%s in your shell",
		s.envPath, sandboxEndpointEnv, endpoint, s.profile, s.platformAPIURL,
		sandboxAPIKeyEnv, s.envPath, sandboxEndpointEnv, endpoint,
	), exitcode.Auth)
}

// checkProfileCredentialsSandboxTarget is checkSandboxEndpoint for a project
// env that has not been staged yet, when the credentials are the profile's.
func checkProfileCredentialsSandboxTarget(env Env, envPath string, auth CLIAuth, hostOverride string) error {
	endpoint, origin, ok := env.LookupWithOrigin(sandboxEndpointEnv)
	if !ok {
		return nil
	}
	_, hasSandboxKey := env.Lookup(sandboxAPIKeyEnv)
	return newProfileCredentialsScope(env, envPath, auth, hostOverride).
		checkSandboxEndpoint(endpoint, origin == EnvOriginFile, hasSandboxKey)
}

// sandboxPlatformAPIURL is the platform API root a LANGSMITH_SANDBOX_ENDPOINT
// names: the value without a trailing slash or `/v2/sandboxes`.
func sandboxPlatformAPIURL(endpoint string) string {
	return strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(endpoint), "/"), "/v2/sandboxes")
}

// sameBaseURL compares two base URLs ignoring case in the scheme and host, a
// default port and a trailing slash.
func sameBaseURL(a, b string) bool {
	return canonicalBaseURL(a) == canonicalBaseURL(b)
}

func canonicalBaseURL(raw string) string {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return trimmed
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		host += ":" + port
	}
	return scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/")
}

// Context is endpoints plus the credentials and workspace every LangSmith
// request carries.
type Context struct {
	Endpoints   Endpoints
	Credentials Credentials
	// WorkspaceID is "" when no workspace is selected.
	WorkspaceID string
}

// ResolveContext resolves endpoints, then credentials, then the workspace. It
// fails before any request when that would send a profile's stored credentials
// to an installation only the env file chose (checkProfileCredentialsTarget),
// and warns when a key from the shell or --api-key goes to one
// (warnOwnKeyToFileEndpoint).
// Every client a command builds (host backend, platform API, Context Hub)
// comes from the Context, so the check covers them all.
//
// The workspace is workspaceFlag (--workspace-id) when non-blank, else
// --workspace, LANGSMITH_WORKSPACE_ID in the shell, then in the env file,
// LANGSMITH_TENANT_ID in the shell, then the profile's workspace when it
// applies (profileWorkspaceID). workspaceHint completes the error for a
// removed alias.
func ResolveContext(env Env, envPath string, auth CLIAuth, hostOverride, workspaceFlag, workspaceHint string) (*Context, error) {
	endpoints := ResolveEndpoints(env, auth, hostOverride)
	credentials, err := ResolveCredentials(env, envPath, auth)
	if err != nil {
		return nil, err
	}
	if err := checkProfileCredentialsTarget(env, envPath, auth, hostOverride, credentials); err != nil {
		return nil, err
	}
	warnOwnKeyToFileEndpoint(env, envPath, auth, hostOverride, credentials.Source.Kind)
	workspaceID, err := resolveWorkspaceID(env, auth, hostOverride, credentials.Source.Kind == SourceProfile, workspaceFlag, workspaceHint)
	if err != nil {
		return nil, err
	}
	return &Context{Endpoints: endpoints, Credentials: credentials, WorkspaceID: workspaceID}, nil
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

// resolveWorkspaceID resolves the workspace in the order ResolveContext
// documents. profileCredentials reports that the credentials are the
// profile's own.
func resolveWorkspaceID(env Env, auth CLIAuth, hostOverride string, profileCredentials bool, workspaceFlag, workspaceHint string) (string, error) {
	override := strings.TrimSpace(workspaceFlag)
	if override == "" {
		override = strings.TrimSpace(auth.WorkspaceFlag)
	}
	value, ok, err := env.ResolvePreferred(WorkspaceIDEnv, removedWorkspaceIDEnvs, override, workspaceHint)
	if err != nil || ok {
		return value, err
	}
	if tenant := strings.TrimSpace(env.process(tenantIDEnv)); tenant != "" {
		return tenant, nil
	}
	if strings.TrimSpace(env.File[tenantIDEnv]) != "" {
		return "", fmt.Errorf("%s is no longer supported; set %s%s", tenantIDEnv, WorkspaceIDEnv, workspaceHint)
	}
	return profileWorkspaceID(env, auth, hostOverride, profileCredentials), nil
}

// profileWorkspaceID is the profile's workspace_id when it describes the
// request being made: the credentials are the profile's own, or the command
// targets the profile's installation. A workspace ID means nothing on another
// installation, and a key the shell or the project brought for one selects
// its own workspace there, so the profile's is left out ("" is returned), as
// it is when mda runs without langsmith.
func profileWorkspaceID(env Env, auth CLIAuth, hostOverride string, profileCredentials bool) string {
	workspaceID := strings.TrimSpace(auth.ProfileWorkspaceID)
	if workspaceID == "" || profileCredentials {
		return workspaceID
	}
	endpoint, _ := resolvePlatformEndpoint(env, auth)
	chosen, own := endpointsFor(endpoint, hostOverride), endpointsFor(auth.ProfileAPIURL, "")
	if sameBaseURL(chosen.HostURL, own.HostURL) && sameBaseURL(chosen.PlatformAPIURL, own.PlatformAPIURL) {
		return workspaceID
	}
	return ""
}

// Credentials authenticate requests to LangSmith.
type Credentials struct {
	// Options carries the API key or the profile to authenticate as. Its URL
	// and workspace are unused: Client sets them per base URL.
	Options client.Options
	// Source is where the credentials came from, for error messages.
	Source CredentialSource
}

// ResolveCredentials resolves LangSmith credentials for a command, from the
// first of:
//
//  1. --api-key
//  2. LANGSMITH_API_KEY in the shell, then in the project env file
//  3. the langsmith profile: an API key it stores or references, or the OAuth
//     session from `langsmith auth login`
//
// It makes no request to check them; see VerifyAPIKey.
func ResolveCredentials(env Env, envPath string, auth CLIAuth) (Credentials, error) {
	if key := strings.TrimSpace(auth.APIKeyFlag); key != "" {
		return Credentials{Options: client.Options{APIKey: key}, Source: CredentialSource{Kind: SourceFlag}}, nil
	}
	if _, _, err := env.ResolvePreferred(APIKeyEnv, removedAPIKeyEnvs, "", " instead (same value, renamed)"); err != nil {
		return Credentials{}, err
	}
	if key, origin, ok := env.LookupWithOrigin(APIKeyEnv); ok {
		source := CredentialSource{Kind: SourceProcessEnv}
		if origin == EnvOriginFile {
			source = CredentialSource{Kind: SourceEnvFile, EnvPath: envPath}
		}
		return Credentials{Options: client.Options{APIKey: key}, Source: source}, nil
	}
	if auth.Profile.HasAuth() {
		options := client.Options{
			APIKey:           auth.Profile.APIKey,
			OAuthAccessToken: auth.Profile.OAuthAccessToken,
			ProfileName:      auth.Profile.ProfileName,
		}
		return Credentials{Options: options, Source: CredentialSource{Kind: SourceProfile, Profile: auth.ProfileName}}, nil
	}
	if auth.ProfileErr != nil {
		return Credentials{}, exitcode.WithCode(auth.ProfileErr, exitcode.Auth)
	}
	return Credentials{}, exitcode.WithCode(errors.New(missingCredentialsMessage(envPath)), exitcode.Auth)
}

func missingCredentialsMessage(envPath string) string {
	return fmt.Sprintf("no LangSmith credentials found.\nSign in with `langsmith auth login`, or set %s in your shell or in %s.", APIKeyEnv, envPath)
}
