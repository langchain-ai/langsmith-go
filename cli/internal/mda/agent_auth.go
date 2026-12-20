package mda

// Port of crates/mda/src/langsmith/agent_auth.rs (the calls `connections`
// uses): Agent Auth connection endpoints on the LangSmith platform API.
//
// Workspace connections (opaque secrets and OAuth configuration) live on
// /v1/agent-auth/connections. The developer-principal, agent-grant and GitHub
// App lookups in the Rust module belong to `dev` and the channel setup, and
// move here with those commands.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

const (
	kindSecret = "secret"
	kindOAuth2 = "oauth2"
)

// ConnectionOwnerPolicy is who supplies material for a workspace connection at
// runtime.
type ConnectionOwnerPolicy string

const (
	// OwnerAgent is a connection shared by the agent.
	OwnerAgent ConnectionOwnerPolicy = "agent"
	// OwnerUser is a per-caller grant.
	OwnerUser ConnectionOwnerPolicy = "user"
)

// connectionPageSize is the items per list request. This is exactly the
// server's cap; asking for more is a 400 rather than a clamp.
const connectionPageSize = 100

// ConnectionSummary is one workspace connection. It deliberately carries no
// secret field: this is what `connections --json` serializes, so a field here
// would be a field on stdout.
type ConnectionSummary struct {
	ConnectionID string `json:"connection_id"`
	Slug         string `json:"slug"`
	DisplayName  string `json:"display_name"`
	// Kind is `secret` or `oauth2`.
	Kind            string  `json:"kind"`
	OAuthProviderID *string `json:"oauth_provider_id"`
	// CreatedAt and UpdatedAt default to "" so a missing timestamp cannot fail
	// a whole listing.
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
	// OAuthAppSlug is the workspace OAuth provider slug when kind=oauth2
	// (enriched client-side).
	OAuthAppSlug *string `json:"oauth_app_slug,omitempty"`
	// Service is the catalog or custom service when kind=oauth2 (enriched
	// client-side).
	Service *string `json:"service,omitempty"`
	// OwnerPolicy is `agent` (shared) or `user` (per-caller grant). Omitted
	// when the server does not expose ownership on the connection row.
	OwnerPolicy *string `json:"owner_policy,omitempty"`
}

// IsSecret reports whether the connection stores an opaque secret.
func (c ConnectionSummary) IsSecret() bool { return c.Kind == kindSecret }

// CreateOAuthConnection is the fields for creating a workspace OAuth
// connection row.
//
// Agent Auth creates the OAuth provider in the same transaction as the
// connection (`credential.provider`). Linking an existing provider by id is no
// longer supported.
type CreateOAuthConnection struct {
	Slug        string
	OwnerPolicy ConnectionOwnerPolicy
	// Service is "" for a provider outside the catalog.
	Service                 string
	ClientID                *string
	ClientSecret            *string
	DisplayName             string
	Scopes                  []string
	AllowedScopes           []string
	AuthorizeURL            *string
	TokenURL                *string
	TokenEndpointAuthMethod string
	AuthorizationParams     *orderedParams
	GrantType               string
	TokenParams             *orderedParams
	// TokenRequestHeaders are write-only headers for token and revocation
	// requests. The server encrypts them and never returns them.
	TokenRequestHeaders *orderedParams
	// ClientRegistrationURL is "" when there is no page to register an app at.
	ClientRegistrationURL string
	// MCPServerURL, when set, makes Agent Auth run MCP discovery and DCR
	// instead of using the manual fields.
	MCPServerURL *string
}

// orderedParams is a string-to-string JSON object that keeps insertion order,
// with a later value for a key replacing the earlier one in place, as
// serde_json's map does.
type orderedParams struct {
	keys   []string
	values map[string]string
}

func newOrderedParams() *orderedParams {
	return &orderedParams{values: map[string]string{}}
}

func (p *orderedParams) set(key, value string) {
	if _, ok := p.values[key]; !ok {
		p.keys = append(p.keys, key)
	}
	p.values[key] = value
}

func (p *orderedParams) get(key string) (string, bool) {
	value, ok := p.values[key]
	return value, ok
}

func (p *orderedParams) len() int { return len(p.keys) }

func (p *orderedParams) clear() {
	p.keys, p.values = nil, map[string]string{}
}

// MarshalJSON writes the object in insertion order.
func (p *orderedParams) MarshalJSON() ([]byte, error) {
	var out strings.Builder
	out.WriteByte('{')
	for i, key := range p.keys {
		if i > 0 {
			out.WriteByte(',')
		}
		encodedKey, _ := marshalJSON(key)
		encodedValue, _ := marshalJSON(p.values[key])
		out.Write(encodedKey)
		out.WriteByte(':')
		out.Write(encodedValue)
	}
	out.WriteByte('}')
	return []byte(out.String()), nil
}

type oauthProviderRecord struct {
	ID        string `json:"id"`
	Slug      string `json:"slug"`
	ClientID  string `json:"client_id"`
	GrantType string `json:"grant_type"`
}

// OAuthAuthorizationSession is one Agent Auth authorization session.
type OAuthAuthorizationSession struct {
	ID              string `json:"id"`
	Status          string `json:"status"`
	VerificationURL string `json:"verification_url"`
	// ErrorCode is why a failed session failed, e.g. `app_store_failed`.
	ErrorCode *string `json:"error_code"`
}

// decodeInto decodes a response value into a typed shape.
func decodeInto(value any, target any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

// OAuthRedirectURI is the redirect URI to register with the OAuth provider.
func (c *Client) OAuthRedirectURI() (string, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return "", err
	}
	return base + pathAgentAuthOAuthCallback, nil
}

// pathAgentAuthOAuthClientMetadata is Agent Auth's OAuth client metadata,
// served only when its callback is HTTPS.
const pathAgentAuthOAuthClientMetadata = "/v1/agent-auth/oauth/client-metadata.json"

// PublishedOAuthRedirectURI is the redirect URI Agent Auth sends OAuth
// providers, when it publishes it: its OAuth client metadata, served only for
// an HTTPS callback.
func (c *Client) PublishedOAuthRedirectURI(ctx context.Context) (string, bool, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return "", false, err
	}
	metadata, found, err := c.RequestOptional(ctx, base, http.MethodGet, pathAgentAuthOAuthClientMetadata, nil, nil)
	if err != nil || !found {
		return "", false, err
	}
	fields, _ := metadata.(map[string]any)
	uris, _ := fields["redirect_uris"].([]any)
	if len(uris) == 0 {
		return "", false, nil
	}
	uri, _ := uris[0].(string)
	uri = strings.TrimSpace(uri)
	return uri, uri != "", nil
}

// CreateWorkspaceConnection creates a workspace-scoped opaque connection.
func (c *Client) CreateWorkspaceConnection(ctx context.Context, slug string, ownerPolicy ConnectionOwnerPolicy, agentOwnerID, secret *string) (ConnectionSummary, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return ConnectionSummary{}, err
	}
	var payload map[string]any
	switch ownerPolicy {
	case OwnerUser:
		if secret != nil {
			return ConnectionSummary{}, errors.New("user-owned opaque connections are slots only; omit the secret value")
		}
		// Incomplete secret credential creates the connection row only;
		// per-caller values are collected at runtime.
		payload = map[string]any{
			"slug":         slug,
			"display_name": slug,
			"credential":   map[string]any{"kind": kindSecret},
		}
	default:
		if secret == nil {
			return ConnectionSummary{}, errors.New("a secret value is required to create an agent-owned opaque connection")
		}
		if agentOwnerID == nil {
			return ConnectionSummary{}, errors.New("an Agent Server ID is required to create an agent-owned opaque connection")
		}
		payload = map[string]any{
			"slug":         slug,
			"display_name": slug,
			"credential": map[string]any{
				"kind":       kindSecret,
				"owner_type": "agent",
				"owner_id":   *agentOwnerID,
				"value":      *secret,
			},
		}
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthConnections, nil, payload)
	if err != nil {
		if secret != nil {
			err = redactSecret(err, *secret)
		}
		return ConnectionSummary{}, err
	}
	connection, err := decodeConnection(value)
	if err != nil {
		return ConnectionSummary{}, err
	}
	owner := string(ownerPolicy)
	connection.OwnerPolicy = &owner
	return connection, nil
}

// CreateOAuthWorkspaceConnection creates a workspace-scoped OAuth connection
// with a nested provider.
func (c *Client) CreateOAuthWorkspaceConnection(ctx context.Context, options CreateOAuthConnection) (ConnectionSummary, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return ConnectionSummary{}, err
	}
	provider, err := oauthProviderCreateBody(options)
	if err != nil {
		return ConnectionSummary{}, err
	}
	// The provider is named after the connection unless it has its own slug,
	// and provider slugs can't have the "/" namespaces connection slugs can
	// (`mda/linear-app/<deployment>`).
	if strings.Contains(options.Slug, "/") {
		provider["slug"] = strings.ReplaceAll(options.Slug, "/", "-")
	}
	payload := map[string]any{
		"slug":         options.Slug,
		"display_name": options.Slug,
		"credential": map[string]any{
			"kind":     kindOAuth2,
			"provider": provider,
		},
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthConnections, nil, payload)
	if err != nil {
		return ConnectionSummary{}, redactCreateSecrets(err, options)
	}
	connection, err := decodeConnection(value)
	if err != nil {
		return ConnectionSummary{}, err
	}
	owner := string(options.OwnerPolicy)
	connection.OwnerPolicy = &owner
	if options.Service != "" {
		service := options.Service
		connection.Service = &service
	}
	return connection, nil
}

// CreateAgentOAuthAuthorizationSession starts OAuth for an agent-owned
// credential.
func (c *Client) CreateAgentOAuthAuthorizationSession(ctx context.Context, connectionID, ownerID string) (OAuthAuthorizationSession, error) {
	return c.startAuthorizationSession(ctx, map[string]any{
		"connection_id": connectionID,
		"owner_type":    "agent",
		"owner_id":      ownerID,
	})
}

func (c *Client) startAuthorizationSession(ctx context.Context, payload any) (OAuthAuthorizationSession, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	value, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthOAuthAuthorizationSessions, nil, payload)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var session OAuthAuthorizationSession
	if err := decodeInto(value, &session); err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the OAuth authorization session: %w", err)
	}
	if strings.TrimSpace(session.ID) == "" {
		return OAuthAuthorizationSession{}, errors.New("OAuth authorization session response missing id")
	}
	if session.Status != "completed" && strings.TrimSpace(session.VerificationURL) == "" {
		return OAuthAuthorizationSession{}, errors.New("OAuth authorization session response missing verification_url")
	}
	return session, nil
}

// GetOAuthAuthorizationSession waits up to waitSeconds for an OAuth
// authorization session to change state.
func (c *Client) GetOAuthAuthorizationSession(ctx context.Context, sessionID string, waitSeconds uint8) (OAuthAuthorizationSession, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	params := []Param{{Key: "wait_seconds", Value: strconv.Itoa(int(waitSeconds))}}
	value, err := c.Request(ctx, base, http.MethodGet, pathAgentAuthOAuthAuthorizationSession(sessionID), params, nil)
	if err != nil {
		return OAuthAuthorizationSession{}, err
	}
	var session OAuthAuthorizationSession
	if err := decodeInto(value, &session); err != nil {
		return OAuthAuthorizationSession{}, fmt.Errorf("failed to decode the OAuth authorization session status: %w", err)
	}
	return session, nil
}

// ListWorkspaceConnections lists every connection row in the authenticated
// workspace.
func (c *Client) ListWorkspaceConnections(ctx context.Context) ([]ConnectionSummary, error) {
	connections, err := c.ListConnectionsRaw(ctx)
	if err != nil {
		return nil, err
	}
	providers := map[string]oauthProviderRecord{}
	for _, connection := range connections {
		if connection.OAuthProviderID != nil {
			providers, err = c.oauthProviderIndex(ctx)
			if err != nil {
				return nil, err
			}
			break
		}
	}
	for i := range connections {
		enrichConnection(&connections[i], providers)
	}
	return connections, nil
}

// FindWorkspaceConnectionBySlug finds the connection named slug.
func (c *Client) FindWorkspaceConnectionBySlug(ctx context.Context, slug string) (ConnectionSummary, bool, error) {
	connections, err := c.ListWorkspaceConnections(ctx)
	if err != nil {
		return ConnectionSummary{}, false, err
	}
	for _, connection := range connections {
		if connection.Slug == slug {
			return connection, true, nil
		}
	}
	return ConnectionSummary{}, false, nil
}

// DeleteConnection deletes a connection, reporting false when it was already
// gone.
func (c *Client) DeleteConnection(ctx context.Context, connectionID string) (bool, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return false, err
	}
	_, found, err := c.RequestOptional(ctx, base, http.MethodDelete, pathAgentAuthConnection(connectionID), nil, nil)
	return found, err
}

// ListConnectionsRaw lists every connection row, without the OAuth provider
// slugs ListWorkspaceConnections looks up for display.
func (c *Client) ListConnectionsRaw(ctx context.Context) ([]ConnectionSummary, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	connections := []ConnectionSummary{}
	var cursor *string
	for {
		value, err := c.Request(ctx, base, http.MethodGet, pathAgentAuthConnections, pageParams(cursor), nil)
		if err != nil {
			return nil, err
		}
		if value == nil {
			return connections, nil
		}
		var page struct {
			Items      []any   `json:"items"`
			NextCursor *string `json:"next_cursor"`
		}
		if err := decodeInto(value, &page); err != nil {
			return nil, fmt.Errorf("failed to decode the connection list response: %w", err)
		}
		for _, item := range page.Items {
			connection, err := decodeConnection(item)
			if err != nil {
				return nil, err
			}
			connections = append(connections, connection)
		}
		switch {
		case page.NextCursor == nil:
			return connections, nil
		case cursor != nil && *page.NextCursor == *cursor:
			return nil, errors.New("connection list returned a repeated cursor")
		}
		cursor = page.NextCursor
	}
}

func (c *Client) oauthProviderIndex(ctx context.Context) (map[string]oauthProviderRecord, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	providers := map[string]oauthProviderRecord{}
	var cursor *string
	for {
		value, err := c.Request(ctx, base, http.MethodGet, pathAgentAuthOAuthProviders, pageParams(cursor), nil)
		if err != nil {
			return nil, err
		}
		var page struct {
			Items      []oauthProviderRecord `json:"items"`
			NextCursor *string               `json:"next_cursor"`
		}
		if err := decodeInto(value, &page); err != nil {
			return nil, fmt.Errorf("failed to decode the OAuth provider list response: %w", err)
		}
		for _, provider := range page.Items {
			providers[provider.ID] = provider
		}
		switch {
		case page.NextCursor == nil:
			return providers, nil
		case cursor != nil && *page.NextCursor == *cursor:
			return nil, errors.New("OAuth provider list returned a repeated cursor")
		}
		cursor = page.NextCursor
	}
}

func pageParams(cursor *string) []Param {
	params := []Param{{Key: "page_size", Value: strconv.Itoa(connectionPageSize)}}
	if cursor != nil {
		params = append(params, Param{Key: "cursor", Value: *cursor})
	}
	return params
}

const oauthEndpointsNeeded = "This OAuth connection needs endpoints. Name a catalog service with --oauth, " +
	"or pass --authorize-url and --token-url."

// oauthProviderCreateBody builds the nested `credential.provider` object for
// connection create.
func oauthProviderCreateBody(options CreateOAuthConnection) (map[string]any, error) {
	if options.MCPServerURL != nil {
		return map[string]any{
			"display_name":   options.DisplayName,
			"mcp_server_url": *options.MCPServerURL,
		}, nil
	}
	if options.TokenURL == nil {
		if options.GrantType == "client_credentials" {
			return nil, userInput("This OAuth connection needs a token endpoint. Name a catalog service with --oauth, " +
				"or pass --token-url.")
		}
		return nil, userInput(oauthEndpointsNeeded)
	}
	if options.GrantType != "client_credentials" && options.AuthorizeURL == nil {
		return nil, userInput(oauthEndpointsNeeded)
	}
	if options.ClientID == nil {
		if options.ClientRegistrationURL != "" {
			return nil, userInput("This OAuth connection needs --client-id (and usually --secret-from-env "+
				"for the client secret). Register an app at %s, then pass the "+
				"credentials.", options.ClientRegistrationURL)
		}
		return nil, userInput("This OAuth connection needs --client-id (and usually --secret-from-env " +
			"for the client secret). Register an app, then pass the credentials.")
	}
	scopes := nonNil(options.Scopes)
	if options.GrantType == "client_credentials" {
		if options.TokenEndpointAuthMethod != DefaultAuthMethod && options.TokenEndpointAuthMethod != authMethodPost {
			return nil, userInput("OAuth client credentials requires client_secret_basic or client_secret_post token endpoint authentication.")
		}
		if options.ClientSecret == nil {
			return nil, userInput("OAuth client credentials requires a client secret.")
		}
		return map[string]any{
			"display_name":               options.DisplayName,
			"client_id":                  *options.ClientID,
			"token_url":                  *options.TokenURL,
			"token_endpoint_auth_method": options.TokenEndpointAuthMethod,
			"grant_type":                 options.GrantType,
			"token_params":               paramsOrEmpty(options.TokenParams),
			"token_request_headers":      paramsOrEmpty(options.TokenRequestHeaders),
			"default_scopes":             scopes,
			"allowed_scopes":             scopes,
			"client_secret":              *options.ClientSecret,
		}, nil
	}
	provider := map[string]any{
		"display_name":               options.DisplayName,
		"client_id":                  *options.ClientID,
		"authorization_url":          *options.AuthorizeURL,
		"token_url":                  *options.TokenURL,
		"token_endpoint_auth_method": options.TokenEndpointAuthMethod,
		"grant_type":                 options.GrantType,
		"authorization_params":       paramsOrEmpty(options.AuthorizationParams),
		"token_params":               paramsOrEmpty(options.TokenParams),
		"token_request_headers":      paramsOrEmpty(options.TokenRequestHeaders),
		"default_scopes":             scopes,
		"allowed_scopes":             nonNil(options.AllowedScopes),
	}
	if options.ClientSecret != nil {
		provider["client_secret"] = *options.ClientSecret
	}
	return provider, nil
}

func paramsOrEmpty(params *orderedParams) *orderedParams {
	if params == nil {
		return newOrderedParams()
	}
	return params
}

// nonNil keeps an empty list a JSON `[]` rather than `null`.
func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// enrichConnection fills display metadata and the OAuth provider slug.
//
// It does not invent owner_policy when the connections API omits it. Deploy
// skips the ownership mismatch check when owner_policy is absent; MCP user
// connections are kind=oauth2, not opaque secrets.
func enrichConnection(connection *ConnectionSummary, providers map[string]oauthProviderRecord) {
	if connection.DisplayName == "" {
		connection.DisplayName = connection.Slug
	}
	if connection.OAuthProviderID != nil {
		if provider, ok := providers[*connection.OAuthProviderID]; ok {
			slug := provider.Slug
			connection.OAuthAppSlug = &slug
		}
	}
}

// decodeConnection flattens nested `credential.{kind,oauth_provider_id}` onto
// the summary shape the CLI and deploy gates already speak.
func decodeConnection(value any) (ConnectionSummary, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return ConnectionSummary{}, errors.New("connection response must be a JSON object")
	}
	flat := make(map[string]any, len(fields)+2)
	for key, field := range fields {
		flat[key] = field
	}
	if credential, ok := fields["credential"].(map[string]any); ok {
		if kind, ok := credential["kind"]; ok {
			flat["kind"] = kind
		}
		if providerID, ok := credential["oauth_provider_id"]; ok {
			flat["oauth_provider_id"] = providerID
		}
	}
	if _, ok := flat["kind"]; !ok {
		return ConnectionSummary{}, errors.New("connection response missing credential.kind")
	}
	// The id travels as `connection_id`, `credential_id` or `id`.
	if _, ok := flat["connection_id"]; !ok {
		for _, alias := range []string{"credential_id", "id"} {
			if id, ok := flat[alias]; ok {
				flat["connection_id"] = id
				break
			}
		}
	}
	for _, required := range []string{"connection_id", "slug"} {
		if _, ok := flat[required].(string); !ok {
			return ConnectionSummary{}, fmt.Errorf("failed to decode the connection response: missing field `%s`", required)
		}
	}
	var connection ConnectionSummary
	if err := decodeInto(flat, &connection); err != nil {
		return ConnectionSummary{}, fmt.Errorf("failed to decode the connection response: %w", err)
	}
	return connection, nil
}

// redactSecret withholds an error response that echoed a secret.
//
// The API error falls back to the whole response body when it finds no
// `detail` it can humanize, and the command prints the entire error chain, so a
// server that echoed its input would print the secret.
//
// A credential can also be echoed without its wrapper (a `Bearer <token>`
// header value rejected as `invalid token: <token>`), so the header test strips
// a `scheme ` prefix as well as matching the whole value.
func redactSecret(err error, secret string) error {
	var api *APIError
	if !errors.As(err, &api) {
		return err
	}
	trimmed := strings.TrimLeft(api.Detail, " \t\r\n")
	isRawBody := strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "[")
	if isRawBody || detailEchoesSecret(api.Detail, secret) {
		// Rebuilt rather than replaced, so callers can still read the status
		// off it.
		return client.WithHTTPStatus(&APIError{
			Status: api.Status,
			Detail: "the response was withheld because it echoed the value",
		}, api.Status)
	}
	return err
}

// detailEchoesSecret reports whether an error detail repeats a secret, either
// whole or after one scheme token such as `Bearer` / `Basic` / `token`.
func detailEchoesSecret(detail, secret string) bool {
	if strings.Contains(detail, secret) {
		return true
	}
	scheme, credential, ok := strings.Cut(secret, " ")
	if !ok || strings.Contains(scheme, "=") {
		return false
	}
	return strings.Contains(detail, credential)
}

// redactCreateSecrets redacts every write-only value a connection create
// carries: the client secret and each token request header value. Any one of
// them failing the same echo test withholds the response.
func redactCreateSecrets(err error, options CreateOAuthConnection) error {
	if options.ClientSecret != nil {
		err = redactSecret(err, *options.ClientSecret)
	}
	if options.TokenRequestHeaders != nil {
		for _, key := range options.TokenRequestHeaders.keys {
			err = redactSecret(err, options.TokenRequestHeaders.values[key])
		}
	}
	return err
}

// pathAgentAuthCredentials is where Agent Auth serves a credential's metadata,
// never its token.
const pathAgentAuthCredentials = "/v1/agent-auth/credentials"

func pathAgentAuthCredential(credentialID string) string {
	return pathAgentAuthCredentials + "/" + idSegment(credentialID)
}

// AgentGrantState is where the OAuth grant an agent holds on a connection
// stands, as Agent Auth records it.
type AgentGrantState int

const (
	// AgentGrantMissing: no credential. Nobody approved the install, or it was
	// removed.
	AgentGrantMissing AgentGrantState = iota
	AgentGrantActive
	// AgentGrantAuthorizationRequired: the grant lapsed (the provider refused
	// to renew it) and needs consent again. Agent Auth keeps the credential,
	// and a new authorization session on the same connection makes it active
	// again.
	AgentGrantAuthorizationRequired
	// AgentGrantRevoked: the grant was revoked and Agent Auth is removing the
	// credential. The app itself, its connection and webhook secret, is still
	// good, so setup keeps it and has an admin approve it again, as for
	// AgentGrantAuthorizationRequired. Counting it as missing would delete the
	// connection and ask for a brand-new app instead. It is its own state so
	// setup can say why consent is needed.
	AgentGrantRevoked
	// AgentGrantUnknown: a status this CLI does not know, kept verbatim in
	// AgentGrant.Status so setup can name it rather than quietly treating the
	// grant as healthy.
	AgentGrantUnknown
)

// AgentGrant is the OAuth grant an agent holds on a connection.
type AgentGrant struct {
	State AgentGrantState
	// Status is Agent Auth's status, for AgentGrantUnknown only.
	Status string
}

// agentGrantFromStatus reads Agent Auth's `oauth2.status`. A credential
// without a status is active, as Agent Auth treats it.
func agentGrantFromStatus(status string, present bool) AgentGrant {
	switch {
	case !present, status == "active":
		return AgentGrant{State: AgentGrantActive}
	case status == "authorization_required":
		return AgentGrant{State: AgentGrantAuthorizationRequired}
	case status == "revocation_pending":
		return AgentGrant{State: AgentGrantRevoked}
	}
	return AgentGrant{State: AgentGrantUnknown, Status: status}
}

// AgentOAuthGrant is the state of the OAuth grant an agent holds on a
// connection, from Agent Auth's credential metadata. It never reads the token
// itself.
func (c *Client) AgentOAuthGrant(ctx context.Context, connectionID, agentOwnerID string) (AgentGrant, error) {
	credential, found, err := c.agentCredential(ctx, connectionID, agentOwnerID)
	if err != nil || !found {
		return AgentGrant{State: AgentGrantMissing}, err
	}
	oauth2, _ := credential["oauth2"].(map[string]any)
	status, present := oauth2["status"].(string)
	return agentGrantFromStatus(status, present), nil
}

// agentCredential is the metadata of the credential agentOwnerID holds on a
// connection: its stored status and installation, never its token.
func (c *Client) agentCredential(ctx context.Context, connectionID, agentOwnerID string) (map[string]any, bool, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, false, err
	}
	params := []Param{
		{Key: "credential_owner_type", Value: string(OwnerAgent)},
		{Key: "credential_owner_id", Value: agentOwnerID},
	}
	connection, found, err := c.RequestOptional(ctx, base, http.MethodGet, pathAgentAuthConnection(connectionID), params, nil)
	if err != nil || !found {
		return nil, false, err
	}
	credentialID, ok := linkedCredentialID(connection)
	if !ok {
		return nil, false, nil
	}
	value, found, err := c.RequestOptional(ctx, base, http.MethodGet, pathAgentAuthCredential(credentialID), nil, nil)
	if err != nil || !found {
		return nil, false, err
	}
	credential, _ := value.(map[string]any)
	return credential, true, nil
}

// linkedCredentialID is the linked credential's ID in a connection read with
// owner query parameters.
func linkedCredentialID(connection any) (string, bool) {
	fields, _ := connection.(map[string]any)
	credential, _ := fields["credential"].(map[string]any)
	id, _ := credential["credential_id"].(string)
	id = strings.TrimSpace(id)
	return id, id != ""
}
