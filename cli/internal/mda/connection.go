package mda

// Port of crates/mda/src/connection/mod.rs: `mda connections`, which manages
// workspace-scoped connections (opaque secrets and OAuth slots).
//
// A value only travels one way. Nothing here reads a secret back.
//
// Inside a project, `create` asks the project's connector declarations which
// owner a slug declares and which MCP server it names. Both answers come from
// compiling the project into `<project>/.mda/build` and running the emitted
// requirement scripts there (compile_requirements.go).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// ConnectionTarget is where a connections command points: the project (for its
// env file), the workspace and the installation.
type ConnectionTarget struct {
	// Path is the Deep Agent project (defaults to the current directory).
	Path string
	// WorkspaceID overrides LANGSMITH_WORKSPACE_ID.
	WorkspaceID string
	// HostURL overrides the host backend URL.
	HostURL string
	// EnvFile is read instead of the project .env (--env-file).
	EnvFile string
}

func (t ConnectionTarget) envPath() string {
	return ProjectEnvPath(t.Path, t.EnvFile)
}

// ConnectionIO is what every connections command needs from its caller.
type ConnectionIO struct {
	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
	// Stdout receives tables and JSON; everything else goes to Terminal.Stderr.
	Stdout io.Writer
	// Terminal reads values and prompts the person running the command.
	Terminal *Terminal
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
}

// stderr is where diagnostics go, nil when the caller gave no terminal.
func (c ConnectionIO) stderr() io.Writer {
	if c.Terminal == nil {
		return nil
	}
	return c.Terminal.Stderr
}

func (c ConnectionIO) env(target ConnectionTarget) Env {
	return Env{File: ParseEnvFile(target.envPath()), Process: c.Process, Warn: c.Terminal.Stderr}
}

// CreateConnectionOptions are the options for `connections create`.
type CreateConnectionOptions struct {
	ConnectionIO
	Target ConnectionTarget
	Slug   string
	Value  ValueSource
	// Authorize signs in to the account the deployed agent will use.
	Authorize bool
	// DeploymentID is --agent-server-id, "" when not passed.
	DeploymentID string
	// OAuth is the OAuth flags.
	OAuth OAuthCreateOptions
	// MCP is --mcp, nil when not passed.
	MCP *string
}

// OAuthCreateOptions are the OAuth flags for `connections create`. A nil
// pointer is a flag that was not passed.
type OAuthCreateOptions struct {
	Service             *string
	GrantType           *string
	ClientID            *string
	Scopes              []string
	AllowedScopes       []string
	AuthorizationParams []string
	TokenParams         []string
	TokenRequestHeaders []string
	AuthMethod          *string
	AuthorizeURL        *string
	TokenURL            *string
}

type oauthGrantType string

const (
	grantAuthorizationCode oauthGrantType = "authorization_code"
	grantClientCredentials oauthGrantType = "client_credentials"
)

// ListConnectionsOptions are the options for `connections list`.
type ListConnectionsOptions struct {
	ConnectionIO
	Target ConnectionTarget
	JSON   bool
}

// GetConnectionOptions are the options for `connections get`.
type GetConnectionOptions struct {
	ConnectionIO
	Target ConnectionTarget
	Slug   string
	JSON   bool
}

// DeleteConnectionOptions are the options for `connections delete`.
type DeleteConnectionOptions struct {
	ConnectionIO
	Target ConnectionTarget
	Slug   string
	Yes    bool
}

type connectionSession struct {
	client *Client
}

func agentCreatedItems(slug, source string) []SequenceItem {
	details := []string{slug}
	if source != "" {
		details = append(details, "Source: "+source)
	}
	return []SequenceItem{Section("Agent connection created", details...)}
}

func oauthRedirectURIItems(redirectURI, registerAt string) []SequenceItem {
	details := []string{redirectURI}
	if registerAt != "" {
		details = append(details, "", "Register an app at "+registerAt)
	}
	return []SequenceItem{Section("Redirect URI", details...)}
}

func scopesSummary(scopes []string) string {
	if len(scopes) == 0 {
		return "Scopes: none"
	}
	return "Scopes: " + strings.Join(scopes, " ")
}

// oauthCreatedItems reports a new OAuth connection.
//
// The registered scopes are the only thing that decides whether the provider's
// consent screen will accept the authorization request, so they are reported
// alongside the redirect URI. A manual registration that named none is almost
// always a mistake: a catalog service supplies its own, and a provider that
// genuinely takes no scope is rare enough to be worth stating out loud.
func oauthCreatedItems(slug, redirectURI string, scopes []string, service string) []SequenceItem {
	items := []SequenceItem{Section("OAuth connection created", slug, "Redirect URI: "+redirectURI, scopesSummary(scopes))}
	if len(scopes) == 0 && service == "" {
		items = append(items, Section("No scopes registered",
			"Connect will send an authorization request without a scope parameter.",
			"Most providers reject that. Re-create with --scope, or with --oauth "+
				"<service> when the catalog covers this provider."))
	}
	return items
}

func mcpOAuthCreatedItems(slug, mcpURL string) []SequenceItem {
	return []SequenceItem{Section("Automatically discovered and created MCP connection",
		"connection:   "+slug,
		"url:          "+mcpURL)}
}

func userSlotCreatedItems(slug string) []SequenceItem {
	return []SequenceItem{Section("User connection slot created", slug, "Callers grant values at runtime")}
}

func authorizationStartedItem(slug, verificationURL string) SequenceItem {
	return Section(fmt.Sprintf("Sign in to the account that this agent will use for '%s'", slug), verificationURL)
}

func authorizationCompletedItems(slug string) []SequenceItem {
	return []SequenceItem{Section("Agent account connected", slug)}
}

func clientCredentialsCreatedItems(slug string, grantType oauthGrantType, scopes []string) []SequenceItem {
	return []SequenceItem{Section("Agent OAuth connection created", slug, "Grant type: "+string(grantType), scopesSummary(scopes))}
}

func oauthCreateResultItems(slug, redirectURI string, scopes []string, service, verificationURL string) []SequenceItem {
	if verificationURL != "" {
		return []SequenceItem{authorizationStartedItem(slug, verificationURL)}
	}
	return oauthCreatedItems(slug, redirectURI, scopes, service)
}

func mcpOAuthCreateResultItems(slug, mcpURL string, authorization *OAuthAuthorizationSession) []SequenceItem {
	if authorization != nil {
		return []SequenceItem{authorizationStartedItem(slug, authorization.VerificationURL)}
	}
	return mcpOAuthCreatedItems(slug, mcpURL)
}

const (
	oauthAuthorizationWaitSeconds = 25
	openBrowserPrompt             = "Press Enter to open your browser"
)

// waitForOAuthSession returns the session once its status changes,
// long-polling Agent Auth on a goroutine so Ctrl-C stays responsive.
func waitForOAuthSession(ctx context.Context, c *Client, sessionID string, interrupt *Interrupt) (OAuthAuthorizationSession, error) {
	if interrupt.Requested() {
		return OAuthAuthorizationSession{}, errCancelled
	}
	type result struct {
		session OAuthAuthorizationSession
		err     error
	}
	results := make(chan result, 1)
	// Keep the 25-second server long poll without making Ctrl-C wait for it.
	go func() {
		session, err := c.GetOAuthAuthorizationSession(ctx, sessionID, oauthAuthorizationWaitSeconds)
		if err != nil {
			err = fmt.Errorf("failed to check the OAuth authorization session: %w", err)
		}
		results <- result{session, err}
	}()
	select {
	case <-interrupt.Done():
		return OAuthAuthorizationSession{}, errCancelled
	case got := <-results:
		return got.session, got.err
	}
}

// oauthWaitMessages is what a wait on an OAuth authorization session says when
// it ends badly.
type oauthWaitMessages struct {
	failed  string
	expired string
	// unexpected is followed by the status.
	unexpected string
}

var signInMessages = oauthWaitMessages{
	failed:     "Agent account sign-in failed; try again.",
	expired:    "Agent account sign-in expired; run the command again.",
	unexpected: "Agent account sign-in returned an unexpected status",
}

// pollOAuthSession follows a session from initialStatus until it completes.
func pollOAuthSession(initialStatus string, nextStatus func() (string, error), messages oauthWaitMessages) error {
	status := initialStatus
	for {
		switch status {
		case "pending":
			next, err := nextStatus()
			if err != nil {
				return err
			}
			status = next
		case "completed":
			return nil
		case "failed":
			return errors.New(messages.failed)
		case "expired":
			return errors.New(messages.expired)
		default:
			return fmt.Errorf("%s: %s.", messages.unexpected, status) //nolint:staticcheck,revive // The mda CLI's wording, kept verbatim.
		}
	}
}

func completeAgentOAuthAuthorization(ctx context.Context, c *Client, session OAuthAuthorizationSession, interrupt *Interrupt, term *Terminal) error {
	if interrupt.Requested() {
		return errCancelled
	}
	if session.Status == "completed" {
		return nil
	}
	if term.StdinIsTerminal && term.StderrIsTerminal {
		if err := term.waitForEnter(openBrowserPrompt, interrupt.Done()); err != nil {
			if IsCancellation(err) {
				return err
			}
			return fmt.Errorf("failed to wait for browser confirmation: %w", err)
		}
		// Enter and Ctrl-C can arrive together; the sign-in page must not
		// open for a connection about to be rolled back.
		if interrupt.Requested() {
			return errCancelled
		}
		term.openBrowser(session.VerificationURL)
	}

	fmt.Fprintln(term.Stderr, "Waiting for you to finish signing in...")
	err := pollOAuthSession(session.Status, func() (string, error) {
		next, err := waitForOAuthSession(ctx, c, session.ID, interrupt)
		return next.Status, err
	}, signInMessages)
	switch {
	case err == nil:
		return nil
	case IsCancellation(err):
		fmt.Fprintln(term.Stderr, "Sign-in cancelled")
	default:
		fmt.Fprintln(term.Stderr, "Sign-in did not complete")
	}
	return err
}

func showOAuthCreateResult(ctx context.Context, c *Client, term *Terminal, connectionID, slug string, resultItems []SequenceItem, authorization *OAuthAuthorizationSession) error {
	if authorization == nil {
		return ShowSequence(term.Stderr, resultItems)
	}
	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	authorizationErr := ShowSequence(term.Stderr, resultItems)
	if authorizationErr == nil {
		authorizationErr = completeAgentOAuthAuthorization(ctx, c, *authorization, interrupt, term)
	}
	if err := rollbackOnAuthorizationFailure(authorizationErr, func() (bool, error) {
		// The command's context ends with Ctrl-C; the cleanup must still run.
		return c.DeleteConnection(context.WithoutCancel(ctx), connectionID)
	}, slug); err != nil {
		return err
	}
	return ShowSequence(term.Stderr, authorizationCompletedItems(slug))
}

func shouldShowOAuthRegistrationGuidance(clientID *string) bool {
	return clientID == nil
}

// rollbackOnAuthorizationFailure removes the new connection when authorization
// did not finish, and says so when the removal fails too.
func rollbackOnAuthorizationFailure(authorization error, deleteConnection func() (bool, error), slug string) error {
	if authorization == nil {
		return nil
	}
	_, deleteErr := deleteConnection()
	if deleteErr == nil {
		return authorization
	}
	message := fmt.Sprintf("OAuth authorization failed and mda could not remove the new connection "+
		"'%s'. Delete it with `mda connections delete %s`. Cleanup error: %v", slug, slug, deleteErr)
	if IsCancellation(authorization) {
		return errors.New(message)
	}
	return fmt.Errorf("%s: %w", message, authorization)
}

// startAgentOAuthAuthorization starts an authorization for deploymentID,
// rolling the connection back when it cannot. It returns nil with no
// deployment.
func startAgentOAuthAuthorization(deploymentID *string, createAuthorization func(string) (OAuthAuthorizationSession, error), deleteConnection func() (bool, error), slug string) (*OAuthAuthorizationSession, error) {
	if deploymentID == nil {
		return nil, nil
	}
	session, err := createAuthorization(*deploymentID)
	if err := rollbackOnAuthorizationFailure(err, deleteConnection, slug); err != nil {
		return nil, err
	}
	return &session, nil
}

func requireCompletedClientCredentialsSession(session OAuthAuthorizationSession) error {
	if session.Status == "completed" {
		return nil
	}
	return fmt.Errorf("OAuth client credentials token acquisition returned status '%s'.", session.Status) //nolint:staticcheck,revive // The mda CLI's wording, kept verbatim.
}

func noConnectionsFoundItems() []SequenceItem {
	return []SequenceItem{Section("No connections found", "This workspace has no connections.")}
}

func connectionDeletedItems(slug string, deleted bool) []SequenceItem {
	heading := "Connection already absent"
	if deleted {
		heading = "Connection deleted"
	}
	return []SequenceItem{Section(heading, slug)}
}

func connectionKeptItems(slug string) []SequenceItem {
	return []SequenceItem{Section("Connection kept", slug)}
}

type createIntent int

const (
	intentOAuth createIntent = iota
	intentSecret
	intentInferMCP
)

func resolveIntent(oauth OAuthCreateOptions, value ValueSource, pipedStdinSecret bool) createIntent {
	switch {
	case oauthCreateRequested(oauth):
		return intentOAuth
	case value.isExplicit() || pipedStdinSecret:
		return intentSecret
	default:
		return intentInferMCP
	}
}

func resolveCreateIntent(opts CreateConnectionOptions) (intent createIntent, stdinSecret string, hasStdinSecret bool, err error) {
	intent = resolveIntent(opts.OAuth, opts.Value, false)
	if intent != intentInferMCP {
		return intent, "", false, nil
	}
	piped, ok, err := readPipedStdinSecret(opts.Terminal)
	if err != nil {
		return 0, "", false, err
	}
	return resolveIntent(opts.OAuth, opts.Value, ok), piped, ok, nil
}

// CreateConnection runs `connections create`.
func CreateConnection(ctx context.Context, opts CreateConnectionOptions) error {
	var mcpURL *string
	if opts.MCP != nil {
		normalized, err := normalizeMCPServerURL(*opts.MCP)
		if err != nil {
			return err
		}
		mcpURL = &normalized
	}
	intent, stdinSecret, hasStdinSecret, err := resolveCreateIntent(opts)
	if err != nil {
		return err
	}
	if mcpURL != nil && (intent == intentOAuth || intent == intentSecret) {
		return userInput("--mcp cannot be combined with --oauth, --authorize-url, --token-url, " +
			"--client-id, or a secret value.")
	}
	if mcpURL == nil && intent == intentInferMCP {
		inferred, err := inferredUserOwnedMCPConnectionForTarget(ctx, opts)
		if err != nil {
			return err
		}
		if inferred != nil {
			mcpURL = &inferred.URL
		}
	}
	isOAuth := intent == intentOAuth || mcpURL != nil
	if opts.Authorize && !isOAuth {
		return userInput("--authorize requires OAuth connection flags such as --oauth <service>.")
	}
	owner, err := resolveCreateOwnerPolicy(ctx, opts, isOAuth)
	if err != nil {
		return err
	}
	if mcpURL != nil {
		return createMCPOAuth(ctx, opts, *mcpURL)
	}
	if isOAuth {
		return createOAuth(ctx, opts, owner)
	}
	env := opts.env(opts.Target)
	if owner == OwnerUser {
		if intent == intentSecret {
			return userInput("user-owned opaque connections are slots only. Omit a secret value; " +
				"per-caller values are collected at runtime.")
		}
		session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, env)
		if err != nil {
			return err
		}
		if _, err := session.client.CreateWorkspaceConnection(ctx, opts.Slug, owner, nil, nil); err != nil {
			return explainConnectionError(err, opts.Slug)
		}
		return ShowSequence(opts.Terminal.Stderr, userSlotCreatedItems(opts.Slug))
	}
	resolved := resolvedValue{value: stdinSecret, source: "stdin"}
	if !hasStdinSecret {
		resolved, err = resolveValue(opts.Value, env, opts.Terminal, "Secret value", "mda connections create <slug> < key.txt")
		if err != nil {
			return err
		}
	}
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, env)
	if err != nil {
		return err
	}
	agentOwnerID, err := requireManagedDeploymentID(ctx, session, opts.Target, opts.DeploymentID)
	if err != nil {
		return err
	}
	if _, err := session.client.CreateWorkspaceConnection(ctx, opts.Slug, owner, &agentOwnerID, &resolved.value); err != nil {
		return explainConnectionError(err, opts.Slug)
	}
	return ShowSequence(opts.Terminal.Stderr, agentCreatedItems(opts.Slug, resolved.source))
}

// requireManagedDeploymentID resolves the deployment that must own a shared
// opaque secret or an agent grant: --agent-server-id, or the one the project
// names.
//
// Agent-owned secrets are readable with the deployment's `deployments:read`
// key, so create refuses to store one until that MDA deployment exists.
func requireManagedDeploymentID(ctx context.Context, session *connectionSession, target ConnectionTarget, deploymentID string) (string, error) {
	if deploymentID != "" {
		return explicitManagedDeploymentID(deploymentID, func(id string) (any, error) {
			return session.client.GetDeployment(ctx, id)
		})
	}
	project, err := LoadProject(target.Path)
	if err != nil {
		return "", fmt.Errorf("Pass --agent-server-id to target a deployed agent without a local project.: %w", err) //nolint:staticcheck,revive // The mda CLI's wording, kept verbatim.
	}
	name, err := AgentAssistantID(project)
	if err != nil {
		return "", err
	}
	deployments, err := session.client.ListDeployments(ctx, name)
	if err != nil {
		return "", fmt.Errorf("failed to check for an existing Agent Server: %w", err)
	}
	return managedDeploymentID(deployments, name, func(id string) (any, error) {
		full, err := session.client.GetDeployment(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("failed to read the existing Agent Server: %w", err)
		}
		return full, nil
	})
}

// managedDeploymentID is the id of the deployment named name, refused when it
// is known not to be managed.
//
// List rows are trimmed, so a missing marker means unknown rather than "not
// managed": read the full deployment before deciding, and accept one the host
// backend marks neither way. Only an explicit `false` is a refusal.
func managedDeploymentID(deployments any, name string, fullDeployment func(string) (any, error)) (string, error) {
	listed, ok := FindDeploymentByName(deployments, name)
	if !ok {
		return "", userInput("No Agent Server named '%s' exists in this workspace. "+
			"Deploy it with `mda deploy` first.", name)
	}
	id, ok := listed["id"].(string)
	if !ok {
		return "", fmt.Errorf("Agent Server '%s' is missing an id", name) //nolint:staticcheck,revive // The mda CLI's wording, kept verbatim.
	}
	managed, present := DeploymentManagedDeepAgentMarker(listed)
	if !present {
		full, err := fullDeployment(id)
		if err != nil {
			return "", err
		}
		// Absent on the full object too means the backend reports the marker
		// nowhere, which is no reason to refuse a deployment this project named.
		if managed, present = DeploymentManagedDeepAgentMarker(full); !present {
			managed = true
		}
	}
	if !managed {
		return "", notManagedDeepAgent(name)
	}
	return id, nil
}

func explicitManagedDeploymentID(id string, getDeployment func(string) (any, error)) (string, error) {
	deployment, err := getDeployment(id)
	if err != nil {
		return "", fmt.Errorf("failed to read the target Agent Server: %w", err)
	}
	if managed, present := DeploymentManagedDeepAgentMarker(deployment); present && !managed {
		return "", notManagedDeepAgent(id)
	}
	return id, nil
}

func notManagedDeepAgent(name string) error {
	return userInput("An Agent Server named '%s' exists but is not a Managed Deep Agent. "+
		"Recreate it with `mda deploy`.", name)
}

func createMCPOAuth(ctx context.Context, opts CreateConnectionOptions, mcpURL string) error {
	env := opts.env(opts.Target)
	endpoints := ResolveEndpoints(env, opts.Auth, opts.Target.HostURL)
	if err := rejectMCPAddressLangSmithCannotReach(mcpURL, endpoints.HostURL); err != nil {
		return err
	}
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, env)
	if err != nil {
		return err
	}
	var deploymentID *string
	if opts.Authorize {
		id, err := requireManagedDeploymentID(ctx, session, opts.Target, opts.DeploymentID)
		if err != nil {
			return err
		}
		deploymentID = &id
	}
	created, err := CreateDiscoveredMCPConnection(ctx, session.client, opts.Slug, mcpURL)
	if err != nil {
		return err
	}
	deleteConnection := func() (bool, error) {
		return session.client.DeleteConnection(ctx, created.ConnectionID)
	}
	authorization, err := startAgentOAuthAuthorization(deploymentID, func(deploymentID string) (OAuthAuthorizationSession, error) {
		return session.client.CreateAgentOAuthAuthorizationSession(ctx, created.ConnectionID, deploymentID)
	}, deleteConnection, opts.Slug)
	if err != nil {
		return err
	}
	resultItems := mcpOAuthCreateResultItems(opts.Slug, mcpURL, authorization)
	return showOAuthCreateResult(ctx, session.client, opts.Terminal, created.ConnectionID, opts.Slug, resultItems, authorization)
}

func trimmedPtr(value *string) (string, bool) {
	if value == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(*value)
	return trimmed, trimmed != ""
}

func createOAuth(ctx context.Context, opts CreateConnectionOptions, owner ConnectionOwnerPolicy) error {
	oauth := opts.OAuth
	if !oauthCreateRequested(oauth) {
		return userInput("OAuth create flags are required.")
	}
	grantType, err := resolveOAuthGrantType(oauth)
	if err != nil {
		return err
	}
	if grantType == grantClientCredentials {
		if err := validateClientCredentialsFlags(oauth); err != nil {
			return err
		}
	}
	if opts.Value.isExplicit() && oauth.ClientID == nil {
		return userInput("OAuth create cannot read --secret-from-env or --secret-from-file unless also " +
			"supplying --client-id for BYOT credentials.")
	}
	endpoints, err := resolveOAuthEndpoints(oauth)
	if err != nil {
		return err
	}
	manual := oauthManualEndpointsRequested(oauth)
	if manual && grantType == grantAuthorizationCode {
		if oauth.AuthorizeURL == nil || oauth.TokenURL == nil {
			return userInput("manual OAuth create requires both --authorize-url and --token-url.")
		}
	} else if oauth.Service == nil && oauth.TokenURL == nil {
		return userInput("OAuth create requires --oauth <service>, or manual OAuth endpoint flags.")
	}
	if grantType == grantClientCredentials {
		if _, ok := trimmedPtr(endpoints.tokenURL); !ok {
			return userInput("OAuth client credentials requires --token-url or a catalog service with a token URL.")
		}
		if _, ok := trimmedPtr(oauth.ClientID); !ok {
			return userInput("OAuth client credentials requires --client-id.")
		}
		if endpoints.tokenEndpointAuthMethod != DefaultAuthMethod && endpoints.tokenEndpointAuthMethod != authMethodPost {
			return userInput("OAuth client credentials requires --auth-method client_secret_basic or client_secret_post.")
		}
	}
	if endpoints.isPublicClient() && opts.Value.isExplicit() {
		return userInput("--auth-method none registers a public client, which stores no secret, so it " +
			"cannot be combined with --secret-from-env or --secret-from-file.")
	}
	tokenParams, err := parseTokenParams(oauth.TokenParams)
	if err != nil {
		return err
	}
	tokenRequestHeaders, err := parseTokenRequestHeaders(oauth.TokenRequestHeaders)
	if err != nil {
		return err
	}
	env := opts.env(opts.Target)
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, env)
	if err != nil {
		return err
	}
	var deploymentID *string
	if opts.Authorize || grantType == grantClientCredentials {
		id, err := requireManagedDeploymentID(ctx, session, opts.Target, opts.DeploymentID)
		if err != nil {
			return err
		}
		deploymentID = &id
	}
	redirectURI := ""
	if grantType == grantAuthorizationCode {
		redirectURI, err = session.client.OAuthRedirectURI()
		if err != nil {
			return err
		}
		if shouldShowOAuthRegistrationGuidance(oauth.ClientID) {
			if err := ContinueSequence(opts.Terminal.Stderr, oauthRedirectURIItems(redirectURI, endpoints.clientRegistrationURL)); err != nil {
				return err
			}
		}
	}
	var clientSecret *string
	if !endpoints.isPublicClient() && oauthClientSecretRequested(oauth, opts.Value) {
		resolved, err := resolveValue(opts.Value, env, opts.Terminal, "OAuth client secret", "mda connections create <slug> < key.txt")
		if err != nil {
			return err
		}
		clientSecret = &resolved.value
	}
	if grantType == grantClientCredentials && clientSecret == nil {
		return userInput("OAuth client credentials requires a client secret from --secret-from-env, --secret-from-file, or stdin.")
	}
	displayName := endpoints.displayName
	if displayName == "" {
		displayName = opts.Slug
	}
	created, err := session.client.CreateOAuthWorkspaceConnection(ctx, CreateOAuthConnection{
		Slug:                    opts.Slug,
		OwnerPolicy:             owner,
		Service:                 endpoints.service,
		ClientID:                oauth.ClientID,
		ClientSecret:            clientSecret,
		DisplayName:             displayName,
		Scopes:                  endpoints.scopes,
		AllowedScopes:           endpoints.allowedScopes,
		AuthorizeURL:            endpoints.authorizeURL,
		TokenURL:                endpoints.tokenURL,
		TokenEndpointAuthMethod: endpoints.tokenEndpointAuthMethod,
		AuthorizationParams:     endpoints.authorizationParams,
		GrantType:               string(grantType),
		TokenParams:             tokenParams,
		TokenRequestHeaders:     tokenRequestHeaders,
		ClientRegistrationURL:   endpoints.clientRegistrationURL,
	})
	if err != nil {
		return explainConnectionError(err, opts.Slug)
	}
	deleteConnection := func() (bool, error) {
		return session.client.DeleteConnection(ctx, created.ConnectionID)
	}
	if grantType == grantClientCredentials {
		authorization, err := startAgentOAuthAuthorization(deploymentID, func(deploymentID string) (OAuthAuthorizationSession, error) {
			session, err := session.client.CreateAgentOAuthAuthorizationSession(ctx, created.ConnectionID, deploymentID)
			if err != nil {
				if clientSecret != nil {
					err = redactSecret(err, *clientSecret)
				}
				for _, key := range tokenRequestHeaders.keys {
					err = redactSecret(err, tokenRequestHeaders.values[key])
				}
			}
			return session, err
		}, deleteConnection, opts.Slug)
		if err != nil {
			return err
		}
		if authorization == nil {
			return errors.New("OAuth client credentials require a managed Agent Server")
		}
		if err := rollbackOnAuthorizationFailure(requireCompletedClientCredentialsSession(*authorization), deleteConnection, opts.Slug); err != nil {
			return err
		}
		return ShowSequence(opts.Terminal.Stderr, clientCredentialsCreatedItems(opts.Slug, grantType, endpoints.scopes))
	}
	authorization, err := startAgentOAuthAuthorization(deploymentID, func(deploymentID string) (OAuthAuthorizationSession, error) {
		return session.client.CreateAgentOAuthAuthorizationSession(ctx, created.ConnectionID, deploymentID)
	}, deleteConnection, opts.Slug)
	if err != nil {
		return err
	}
	verificationURL := ""
	if authorization != nil {
		verificationURL = authorization.VerificationURL
	}
	resultItems := oauthCreateResultItems(opts.Slug, redirectURI, endpoints.scopes, endpoints.service, verificationURL)
	return showOAuthCreateResult(ctx, session.client, opts.Terminal, created.ConnectionID, opts.Slug, resultItems, authorization)
}

func validateClientCredentialsFlags(oauth OAuthCreateOptions) error {
	if oauth.AuthorizeURL != nil || len(oauth.AuthorizationParams) > 0 || len(oauth.AllowedScopes) > 0 {
		return userInput("OAuth client credentials cannot use --authorize-url, --authorization-param, or --allowed-scope.")
	}
	return nil
}

// CreateDiscoveredMCPConnection creates a user-owned OAuth connection by
// asking Agent Auth to discover the MCP server's OAuth metadata and dynamically
// register a client.
func CreateDiscoveredMCPConnection(ctx context.Context, c *Client, slug, mcpServerURL string) (ConnectionSummary, error) {
	created, err := c.CreateOAuthWorkspaceConnection(ctx, CreateOAuthConnection{
		Slug:                    slug,
		OwnerPolicy:             OwnerUser,
		DisplayName:             slug,
		TokenEndpointAuthMethod: PublicClient,
		GrantType:               string(grantAuthorizationCode),
		MCPServerURL:            &mcpServerURL,
	})
	if err != nil {
		return ConnectionSummary{}, explainMCPDCR(err, slug, mcpServerURL)
	}
	return created, nil
}

type resolvedOAuthEndpoints struct {
	// service and displayName are "" outside the catalog.
	service                 string
	displayName             string
	authorizeURL            *string
	tokenURL                *string
	tokenEndpointAuthMethod string
	authorizationParams     *orderedParams
	scopes                  []string
	allowedScopes           []string
	// clientRegistrationURL is "" outside the catalog.
	clientRegistrationURL string
}

func (e resolvedOAuthEndpoints) isPublicClient() bool {
	return e.tokenEndpointAuthMethod == PublicClient
}

func resolveOAuthEndpoints(oauth OAuthCreateOptions) (resolvedOAuthEndpoints, error) {
	grantType, err := resolveOAuthGrantType(oauth)
	if err != nil {
		return resolvedOAuthEndpoints{}, err
	}
	var entry *OAuthService
	if service, ok := trimmedPtr(oauth.Service); ok {
		found, ok := FindOAuthService(service)
		if !ok {
			return resolvedOAuthEndpoints{}, userInput("'%s' is not a known OAuth service. Supported: %s. See "+
				"`mda connections catalog`, or pass --authorize-url and --token-url for a "+
				"service the catalog does not cover.", service, oauthServiceNames())
		}
		entry = &found
	}

	authorizationParams := newOrderedParams()
	if entry != nil && grantType == grantAuthorizationCode {
		for _, param := range entry.AuthorizationParams {
			authorizationParams.set(param.Key, param.Value)
		}
	}
	extra, err := parseAuthorizationParams(oauth.AuthorizationParams)
	if err != nil {
		return resolvedOAuthEndpoints{}, err
	}
	for _, key := range extra.keys {
		authorizationParams.set(key, extra.values[key])
	}

	scopes := slices.Clone(oauth.Scopes)
	if len(oauth.Scopes) == 0 && grantType == grantAuthorizationCode && entry != nil {
		scopes = slices.Clone(entry.DefaultScopes)
	}
	allowedScopes := slices.Clone(scopes)
	if len(oauth.AllowedScopes) > 0 {
		if outside := scopesOutside(scopes, oauth.AllowedScopes); len(outside) > 0 {
			return resolvedOAuthEndpoints{}, userInput("--scope %s is not in --allowed-scope, which the server requires to be the "+
				"ceiling. Add it to --allowed-scope or drop it from --scope.", strings.Join(outside, ", "))
		}
		allowedScopes = slices.Clone(oauth.AllowedScopes)
	}

	tokenEndpointAuthMethod, ok := trimmedPtr(oauth.AuthMethod)
	if !ok {
		tokenEndpointAuthMethod = DefaultAuthMethod
		if entry != nil {
			tokenEndpointAuthMethod = entry.TokenEndpointAuthMethod
		}
	}

	var authorizeURL, tokenURL *string
	switch {
	case oauthManualEndpointsRequested(oauth):
		authorizeURL, tokenURL = oauth.AuthorizeURL, oauth.TokenURL
	case entry != nil:
		authorizeURL, tokenURL = &entry.AuthorizationURL, &entry.TokenURL
	}

	if grantType == grantClientCredentials {
		authorizeURL = nil
		authorizationParams.clear()
	}

	resolved := resolvedOAuthEndpoints{
		authorizeURL:            authorizeURL,
		tokenURL:                tokenURL,
		tokenEndpointAuthMethod: tokenEndpointAuthMethod,
		authorizationParams:     authorizationParams,
		scopes:                  scopes,
		allowedScopes:           allowedScopes,
	}
	if entry != nil {
		resolved.service = entry.Service
		resolved.displayName = entry.DisplayName
		resolved.clientRegistrationURL = entry.ClientRegistrationURL
	}
	return resolved, nil
}

func resolveOAuthGrantType(oauth OAuthCreateOptions) (oauthGrantType, error) {
	value, ok := trimmedPtr(oauth.GrantType)
	switch {
	case !ok, value == string(grantAuthorizationCode):
		return grantAuthorizationCode, nil
	case value == string(grantClientCredentials):
		return grantClientCredentials, nil
	}
	return "", userInput("unsupported OAuth grant type '%s'; expected authorization_code or client_credentials", value)
}

func scopesOutside(requested, allowed []string) []string {
	var outside []string
	for _, scope := range requested {
		if !slices.Contains(allowed, scope) {
			outside = append(outside, scope)
		}
	}
	return outside
}

func parseAuthorizationParams(pairs []string) (*orderedParams, error) {
	return parseKeyValueParams(pairs, "--authorization-param", nil)
}

func parseTokenParams(pairs []string) (*orderedParams, error) {
	return parseKeyValueParams(pairs, "--token-param", []string{"grant_type", "client_id", "client_secret", "scope"})
}

func parseTokenRequestHeaders(pairs []string) (*orderedParams, error) {
	reserved := []string{"host", "content-type", "content-length"}
	headers := newOrderedParams()
	// Never put input in these errors: even malformed names can contain secrets.
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, userInput("--token-request-header requires KEY=VALUE")
		}
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, userInput("--token-request-header requires a non-empty header name")
		}
		if containsFold(reserved, name) {
			return nil, userInput("--token-request-header contains a reserved header")
		}
		headers.set(name, value)
	}
	return headers, nil
}

func parseKeyValueParams(pairs []string, flag string, reserved []string) (*orderedParams, error) {
	params := newOrderedParams()
	for _, pair := range pairs {
		key, value, ok := strings.Cut(pair, "=")
		if !ok {
			return nil, userInput("%s takes KEY=VALUE, but got '%s'", flag, pair)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, userInput("%s needs a key before the '=', but got '%s'", flag, pair)
		}
		if containsFold(reserved, key) {
			return nil, userInput("%s cannot set reserved OAuth parameter '%s'", flag, key)
		}
		params.set(key, value)
	}
	return params, nil
}

func containsFold(values []string, candidate string) bool {
	return slices.ContainsFunc(values, func(value string) bool { return strings.EqualFold(value, candidate) })
}

func oauthManualEndpointsRequested(oauth OAuthCreateOptions) bool {
	return oauth.AuthorizeURL != nil || oauth.TokenURL != nil
}

func oauthCreateRequested(oauth OAuthCreateOptions) bool {
	return oauth.Service != nil ||
		oauth.GrantType != nil ||
		oauth.ClientID != nil ||
		oauth.AuthorizeURL != nil ||
		oauth.TokenURL != nil ||
		oauth.AuthMethod != nil ||
		len(oauth.Scopes) > 0 ||
		len(oauth.AllowedScopes) > 0 ||
		len(oauth.AuthorizationParams) > 0 ||
		len(oauth.TokenParams) > 0 ||
		len(oauth.TokenRequestHeaders) > 0
}

func oauthClientSecretRequested(oauth OAuthCreateOptions, value ValueSource) bool {
	return oauth.ClientID != nil || value.isExplicit()
}

// loadTargetProject loads the project a connections target names for its
// connector declarations. A target that is not a project has none: that is
// (nil, nil), where any other failure is an error.
func loadTargetProject(target ConnectionTarget) (*Project, error) {
	project, err := LoadProject(target.Path)
	if err != nil {
		if isProjectError(err) {
			return nil, nil
		}
		return nil, err
	}
	return project.WithoutEnvFile(target.EnvFile), nil
}

// targetBuildDir is where create compiles the project to read its connector
// declarations.
func targetBuildDir(target ConnectionTarget) string {
	return filepath.Join(target.Path, ".mda", "build")
}

func inferredUserOwnedMCPConnectionForTarget(ctx context.Context, opts CreateConnectionOptions) (*McpConnectionEntry, error) {
	project, err := loadTargetProject(opts.Target)
	if project == nil || err != nil {
		return nil, err
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return nil, err
	}
	runtime, err := ResolveRuntime(installation, project)
	if err != nil {
		return nil, err
	}
	entries, err := McpConnectionEntriesForProject(ctx, project, targetBuildDir(opts.Target), runtime, CompileOptions{Stderr: opts.stderr()})
	if err != nil {
		return nil, err
	}
	return selectUserOwnedMCPConnection(entries, opts.Slug)
}

func selectUserOwnedMCPConnection(connections []McpConnectionEntry, slug string) (*McpConnectionEntry, error) {
	// One server in several definitions (an agent's and a subagent's) is one connection.
	urls := map[string]bool{}
	var matches []McpConnectionEntry
	for _, entry := range connections {
		if entry.Slug == slug && entry.OwnerPolicy == string(OwnerUser) && !urls[entry.URL] {
			urls[entry.URL] = true
			matches = append(matches, entry)
		}
	}
	switch len(matches) {
	case 0:
		return nil, nil
	case 1:
		return &matches[0], nil
	}
	names := make([]string, len(matches))
	for i, entry := range matches {
		names[i] = entry.ConnectorName + "::" + entry.ServerName
	}
	return nil, userInput("connection '%s' is used by multiple user-owned MCP servers in this project: %s. "+
		"Keep the slug unique per MCP server, or create the connection with explicit OAuth flags.",
		slug, strings.Join(names, ", "))
}

// connectorRequirementsLoader reads a loaded project's connector
// declarations.
type connectorRequirementsLoader func(project *Project, target ConnectionTarget) (ConnectorRequirements, error)

// resolveCreateOwnerPolicy decides who owns the new connection: the owner the
// project's connector declarations name for the slug, checked against the
// kind of connection being created.
func resolveCreateOwnerPolicy(ctx context.Context, opts CreateConnectionOptions, isOAuth bool) (ConnectionOwnerPolicy, error) {
	return resolveCreateOwnerPolicyWith(opts, isOAuth, func(project *Project, target ConnectionTarget) (ConnectorRequirements, error) {
		installation, err := InstallationFromEnv()
		if err != nil {
			return nil, err
		}
		runtime, err := ResolveRuntime(installation, project)
		if err != nil {
			return nil, err
		}
		return ConnectorRequirementsForProject(ctx, project, targetBuildDir(target), runtime, CompileOptions{Stderr: opts.stderr()})
	})
}

func resolveCreateOwnerPolicyWith(opts CreateConnectionOptions, isOAuth bool, load connectorRequirementsLoader) (ConnectionOwnerPolicy, error) {
	manifest, err := manifestOwnerPolicyForSlug(opts, load)
	if err != nil {
		return "", err
	}
	grantType, err := resolveOAuthGrantType(opts.OAuth)
	if err != nil {
		return "", err
	}
	return resolveOwnerFromManifestAndKind(manifest, isOAuth, opts.Authorize, grantType)
}

func manifestOwnerPolicyForSlug(opts CreateConnectionOptions, load connectorRequirementsLoader) (*ConnectionOwnerPolicy, error) {
	explicitTarget := opts.Target.WorkspaceID != "" || opts.DeploymentID != ""
	project, err := loadTargetProject(opts.Target)
	var requirements ConnectorRequirements
	if err == nil {
		if project == nil {
			return nil, nil
		}
		requirements, err = load(project, opts.Target)
	}
	if err != nil {
		// Explicit remote targets may proceed without a usable local project.
		if explicitTarget {
			return nil, nil
		}
		return nil, err
	}
	if owner, ok := ConnectionOwnerPolicyForSlug(requirements, opts.Slug); ok {
		return &owner, nil
	}
	if slices.Contains(AgentConnectionsFromConnectorRequirements(requirements), opts.Slug) &&
		slices.Contains(UserConnectionsFromConnectorRequirements(requirements), opts.Slug) {
		return nil, userInput("connection '%s' is declared as both agent-owned and user-owned in this "+
			"project. Use one owner per slug in connectors.", opts.Slug)
	}
	return nil, nil
}

func resolveOwnerFromManifestAndKind(manifest *ConnectionOwnerPolicy, isOAuth, authorize bool, grantType oauthGrantType) (ConnectionOwnerPolicy, error) {
	if isOAuth && grantType == grantClientCredentials {
		if manifest != nil && *manifest == OwnerUser {
			return "", userInput("OAuth client credentials connections are agent-owned. Change the connector declaration to owner agent.")
		}
		return OwnerAgent, nil
	}
	if isOAuth && authorize {
		if manifest != nil {
			return *manifest, nil
		}
		return OwnerUser, nil
	}
	required := OwnerAgent
	if isOAuth {
		required = OwnerUser
	}
	if manifest != nil && *manifest != required {
		if isOAuth {
			return "", userInput("OAuth connections are user-owned. Change the connector declaration to owner user.")
		}
		return "", userInput("Fixed secrets are agent-owned. Change the connector declaration to owner agent.")
	}
	return required, nil
}

// ListConnections runs `connections list`.
func ListConnections(ctx context.Context, opts ListConnectionsOptions) error {
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, opts.env(opts.Target))
	if err != nil {
		return err
	}
	connections, err := session.client.ListWorkspaceConnections(ctx)
	if err != nil {
		return explainConnectionError(err, "")
	}
	if len(connections) == 0 && !opts.JSON {
		return ShowSequence(opts.Terminal.Stderr, noConnectionsFoundItems())
	}
	return writeConnections(opts.Stdout, connections, opts.JSON)
}

// GetConnection runs `connections get`.
func GetConnection(ctx context.Context, opts GetConnectionOptions) error {
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, opts.env(opts.Target))
	if err != nil {
		return err
	}
	found, err := session.find(ctx, opts.Slug)
	if err != nil {
		return err
	}
	return writeConnections(opts.Stdout, []ConnectionSummary{found}, opts.JSON)
}

// DeleteConnectionCommand runs `connections delete`.
func DeleteConnectionCommand(ctx context.Context, opts DeleteConnectionOptions) error {
	session, err := openConnectionSession(ctx, opts.ConnectionIO, opts.Target, opts.env(opts.Target))
	if err != nil {
		return err
	}
	found, err := session.find(ctx, opts.Slug)
	if err != nil {
		return err
	}
	confirmed, err := confirmDelete(found, opts.Yes, opts.Terminal)
	if err != nil {
		return err
	}
	if !confirmed {
		return ShowSequence(opts.Terminal.Stderr, connectionKeptItems(opts.Slug))
	}
	deleted, err := session.client.DeleteConnection(ctx, found.ConnectionID)
	if err != nil {
		return explainConnectionError(err, opts.Slug)
	}
	return ShowSequence(opts.Terminal.Stderr, connectionDeletedItems(opts.Slug, deleted))
}

func openConnectionSession(ctx context.Context, io ConnectionIO, target ConnectionTarget, env Env) (*connectionSession, error) {
	resolved, err := ResolveVerifiedContext(ctx, env, target.envPath(), io.Auth, target.HostURL, target.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return nil, err
	}
	if resolved.WorkspaceID == "" {
		return nil, userInput("A workspace ID is required for connection commands. Set %s "+
			"in the environment or project .env, or pass --workspace-id.", WorkspaceIDEnv)
	}
	c, err := resolved.Client()
	if err != nil {
		return nil, err
	}
	return &connectionSession{client: c}, nil
}

func (s *connectionSession) find(ctx context.Context, slug string) (ConnectionSummary, error) {
	found, ok, err := s.client.FindWorkspaceConnectionBySlug(ctx, slug)
	if err != nil {
		return ConnectionSummary{}, explainConnectionError(err, slug)
	}
	if !ok {
		message := fmt.Sprintf("No connection named '%s' in this workspace. See what it "+
			"has with `mda connections list`.", slug)
		return ConnectionSummary{}, exitcode.WithCode(errors.New(message), exitcode.NotFound)
	}
	return found, nil
}

func confirmDelete(found ConnectionSummary, yes bool, term *Terminal) (bool, error) {
	if yes {
		return true, nil
	}
	if !term.StdinIsTerminal {
		return false, userInput("Refusing to delete '%s' without confirmation. Re-run with --yes.", found.Slug)
	}
	return term.confirm(deleteConfirmPrompt(found))
}

func deleteConfirmPrompt(found ConnectionSummary) string {
	switch {
	case found.IsSecret():
		return fmt.Sprintf("Delete '%s'? The secret value cannot be recovered.", found.Slug)
	case strings.EqualFold(found.Kind, kindOAuth2):
		return fmt.Sprintf("Delete OAuth connection '%s'? Linked grants will stop resolving.", found.Slug)
	default:
		return fmt.Sprintf("Delete connection '%s'?", found.Slug)
	}
}

func isBrokenPipe(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrClosedPipe)
}

func writeConnections(out io.Writer, connections []ConnectionSummary, asJSON bool) error {
	var err error
	if asJSON {
		if connections == nil {
			connections = []ConnectionSummary{}
		}
		err = writePrettyJSON(out, connections)
	} else {
		err = writeConnectionTable(out, connections)
	}
	if err != nil && !isBrokenPipe(err) {
		return fmt.Errorf("failed to write connections to stdout: %w", err)
	}
	return nil
}

func writeConnectionTable(out io.Writer, connections []ConnectionSummary) error {
	app := func(item ConnectionSummary) string {
		if item.OAuthAppSlug == nil {
			return "—"
		}
		return *item.OAuthAppSlug
	}
	var slugs, kinds, apps, created []string
	for _, item := range connections {
		slugs = append(slugs, item.Slug)
		kinds = append(kinds, item.Kind)
		apps = append(apps, app(item))
		created = append(created, item.CreatedAt)
	}
	slugWidth := columnWidth("SLUG", slugs)
	kindWidth := columnWidth("KIND", kinds)
	appWidth := columnWidth("APP", apps)
	createdWidth := columnWidth("CREATED", created)
	var table strings.Builder
	fmt.Fprintf(&table, "%s  %s  %s  %s  UPDATED\n", padRight("SLUG", slugWidth), padRight("KIND", kindWidth), padRight("APP", appWidth), padRight("CREATED", createdWidth))
	for i, item := range connections {
		fmt.Fprintf(&table, "%s  %s  %s  %s  %s\n", padRight(item.Slug, slugWidth), padRight(item.Kind, kindWidth), padRight(apps[i], appWidth), padRight(item.CreatedAt, createdWidth), item.UpdatedAt)
	}
	_, err := io.WriteString(out, table.String())
	return err
}

func normalizeMCPServerURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", userInput("--mcp needs an MCP server URL, for example https://mcp.acme.com/mcp.")
	}
	candidate := trimmed
	if !hasURLScheme(trimmed) {
		candidate = "https://" + trimmed
	}
	parsed, err := url.Parse(candidate)
	if err != nil {
		return "", userInput("'%s' is not a valid MCP server URL.", trimmed)
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", userInput("--mcp only accepts http or https URLs, not %s.", scheme)
	}
	if parsed.Hostname() == "" {
		return "", userInput("'%s' is not a valid MCP server URL.", trimmed)
	}
	if parsed.User != nil {
		return "", userInput("--mcp URLs cannot include a username or password.")
	}
	// Written back the way the Rust CLI's URL type serializes it: lower-case
	// scheme and host, and "/" for an empty path.
	parsed.Scheme = scheme
	parsed.Host = strings.ToLower(parsed.Host)
	if parsed.Path == "" {
		parsed.Path = "/"
	}
	return parsed.String(), nil
}

// rejectMCPAddressLangSmithCannotReach refuses an MCP address that LangSmith
// has no route to.
//
// Discovery and client registration run inside LangSmith, not on this machine,
// so an address that only resolves on a private network is a dead end unless
// the backend is local too. Without this the probe answers from the developer's
// machine and the failure reads as missing CIMD or DCR, which is wrong.
//
// This is a reachability check, not a security control: a public name that
// resolves to a private address still reaches Agent Auth, so the SSRF boundary
// belongs server-side.
func rejectMCPAddressLangSmithCannotReach(mcpURL, langsmithHostURL string) error {
	if !isPrivateAddress(mcpURL) || isPrivateAddress(langsmithHostURL) {
		return nil
	}
	return userInput("Could not reach '%s'. Make sure the MCP server is available on the public "+
		"internet.", mcpURL)
}

// isPrivateAddress reports whether a URL's host is only reachable from a
// private network.
//
// A host that is not an IP literal counts as public. The CLI cannot resolve it
// the way LangSmith would, and guessing would refuse legitimate servers.
func isPrivateAddress(rawURL string) bool {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	if ip.Is4() {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
	}
	// Unique local (fc00::/7) and link-local unicast (fe80::/10).
	return ip.IsLoopback() || ip.IsUnspecified() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
}

func hasURLScheme(value string) bool {
	scheme, rest, ok := strings.Cut(value, "://")
	if !ok || scheme == "" || rest == "" {
		return false
	}
	for _, c := range scheme {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '+' || c == '.' || c == '-') {
			return false
		}
	}
	return true
}

// mcpProbe is how a direct request to the MCP URL answered.
//
// Agent Auth reports a failed discovery the same way whether the host does not
// exist or simply registers no client, so a typo reads as missing CIMD or DCR.
// The CLI asks the server itself to tell the two apart.
type mcpProbe int

const (
	// mcpUnreachable is no HTTP response at all: unknown host, refused
	// connection, or timeout.
	mcpUnreachable mcpProbe = iota
	// mcpNotFound is the host answering that nothing is served at that path.
	mcpNotFound
	// mcpResponded is the host answering anything else. An MCP server rejects
	// an unauthenticated probe, so any other status still means discovery had
	// something to talk to.
	mcpResponded
)

const mcpProbeTimeout = 8 * time.Second

// probeMCPServer is replaced in tests.
var probeMCPServer = func(ctx context.Context, mcpURL string) mcpProbe {
	ctx, cancel := context.WithTimeout(ctx, mcpProbeTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, mcpURL, nil)
	if err != nil {
		return mcpUnreachable
	}
	// A plain client on purpose: the probe goes to a third party and must
	// carry no LangSmith credentials.
	response, err := (&http.Client{Transport: &http.Transport{
		Proxy:       http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{Timeout: mcpProbeTimeout}).DialContext,
	}}).Do(request)
	if err != nil {
		return classifyMCPProbe(0)
	}
	defer response.Body.Close()
	return classifyMCPProbe(response.StatusCode)
}

// classifyMCPProbe classifies a probe's status, 0 for no response.
func classifyMCPProbe(status int) mcpProbe {
	switch status {
	case 0:
		return mcpUnreachable
	case http.StatusNotFound:
		return mcpNotFound
	default:
		return mcpResponded
	}
}

func explainMCPDCR(err error, slug, mcpURL string) error {
	err = explainConnectionError(err, slug)
	var api *APIError
	if !errors.As(err, &api) || !mcpDCRUnsupported(api) {
		return err
	}
	return mcpDiscoveryError(probeMCPServer(context.Background(), mcpURL), slug, mcpURL)
}

func mcpDiscoveryError(probe mcpProbe, slug, mcpURL string) error {
	switch probe {
	case mcpUnreachable:
		message := fmt.Sprintf("'%s' did not answer when mda checked it from this machine, so it is "+
			"not possible to tell whether it supports CIMD or OAuth Dynamic Client "+
			"Registration. Check the host for a typo.", mcpURL)
		return exitcode.WithCode(errors.New(message), exitcode.Unavailable)
	case mcpNotFound:
		return userInput("'%s' answered 404, so that host serves no MCP endpoint at that path. "+
			"Check the path for a typo.", mcpURL)
	default:
		return fmt.Errorf("'%s' does not support CIMD or OAuth Dynamic Client Registration, so "+
			"mda cannot register a client automatically. Create the connection with "+
			"`mda connections create %s --oauth <service>` when the provider is in "+
			"`mda connections catalog`, or pass --authorize-url, --token-url, and "+
			"--client-id.", mcpURL, slug) //nolint:staticcheck,revive // The mda CLI's wording, kept verbatim.
	}
}

func mcpDCRUnsupported(api *APIError) bool {
	switch api.Status {
	case http.StatusBadRequest, http.StatusUnprocessableEntity, http.StatusNotFound:
		return true
	}
	return dcrUnsupportedDetail(api.Detail)
}

func dcrUnsupportedDetail(detail string) bool {
	detail = strings.ToLower(detail)
	return strings.Contains(detail, "registration_endpoint") ||
		strings.Contains(detail, "dynamic client registration") ||
		strings.Contains(detail, "client id metadata") ||
		strings.Contains(detail, "cimd") ||
		strings.Contains(detail, "oauth discovery") ||
		(strings.Contains(detail, "dcr") && strings.Contains(detail, "not support"))
}

// explainConnectionError rewrites the API errors a connections command can act
// on. An empty slug skips the already-exists rewrite.
func explainConnectionError(err error, slug string) error {
	var api *APIError
	if !errors.As(err, &api) {
		return err
	}
	if api.Status == http.StatusConflict && slug != "" {
		message := fmt.Sprintf("A connection named '%s' already exists in this workspace. "+
			"Delete it with `mda connections delete %s` and create again, or pick a "+
			"different slug.", slug, slug)
		return exitcode.WithCode(errors.New(message), exitcode.Conflict)
	}
	if api.Status == http.StatusForbidden && strings.Contains(strings.ToLower(api.Detail), "org_scoped_key_requires_workspace") {
		message := fmt.Sprintf("This API key is not scoped to a workspace, so LangSmith cannot tell "+
			"which one to use. Pass --workspace-id, or set %s.", WorkspaceIDEnv)
		return exitcode.WithCode(errors.New(message), exitcode.Auth)
	}
	return err
}
