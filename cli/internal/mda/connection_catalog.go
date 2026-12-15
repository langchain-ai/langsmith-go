package mda

// Port of crates/mda/src/connection/catalog.rs: the OAuth services
// `connections create --oauth` recognizes.
//
// Endpoints are transcribed from each vendor's own OAuth documentation rather
// than copied from a third-party catalog. Auth.js's provider list is only a
// discovery source of which services expose public OAuth apps; tenant-specific
// issuers, email/passkey/SAML, and Apple's JWT client-secret flow are omitted.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"syscall"
	"unicode/utf8"
)

const (
	// DefaultAuthMethod is the default token endpoint authentication. RFC 6749
	// requires client support for Basic and only says servers MAY accept
	// credentials in the body.
	DefaultAuthMethod = "client_secret_basic"
	// PublicClient is a client with no secret, which is stated rather than
	// inferred.
	PublicClient = "none"

	authMethodPost = "client_secret_post"
)

// OAuthParam is one extra authorization query parameter.
type OAuthParam struct{ Key, Value string }

// OAuthService is one catalog entry.
type OAuthService struct {
	Service                 string
	DisplayName             string
	AuthorizationURL        string
	TokenURL                string
	TokenEndpointAuthMethod string
	AuthorizationParams     []OAuthParam
	DefaultScopes           []string
	ClientRegistrationURL   string
}

// MarshalJSON writes the entry as `connections catalog --json` prints it, with
// the authorization parameters as an object in their declared order.
func (s OAuthService) MarshalJSON() ([]byte, error) {
	var params bytes.Buffer
	params.WriteByte('{')
	for i, param := range s.AuthorizationParams {
		if i > 0 {
			params.WriteByte(',')
		}
		key, _ := marshalJSON(param.Key)
		value, _ := marshalJSON(param.Value)
		params.Write(key)
		params.WriteByte(':')
		params.Write(value)
	}
	params.WriteByte('}')
	return marshalJSON(struct {
		Service                 string          `json:"service"`
		DisplayName             string          `json:"display_name"`
		AuthorizationURL        string          `json:"authorization_url"`
		TokenURL                string          `json:"token_url"`
		TokenEndpointAuthMethod string          `json:"token_endpoint_auth_method"`
		AuthorizationParams     json.RawMessage `json:"authorization_params"`
		DefaultScopes           []string        `json:"default_scopes"`
		ClientRegistrationURL   string          `json:"client_registration_url"`
	}{s.Service, s.DisplayName, s.AuthorizationURL, s.TokenURL, s.TokenEndpointAuthMethod, params.Bytes(), s.DefaultScopes, s.ClientRegistrationURL})
}

var oauthServices = []OAuthService{
	{
		Service:                 "atlassian",
		DisplayName:             "Atlassian",
		AuthorizationURL:        "https://auth.atlassian.com/authorize",
		TokenURL:                "https://auth.atlassian.com/oauth/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{{"audience", "api.atlassian.com"}},
		DefaultScopes:           []string{"read:me", "offline_access"},
		ClientRegistrationURL:   "https://developer.atlassian.com/console/myapps/",
	},
	{
		Service:                 "bitbucket",
		DisplayName:             "Bitbucket",
		AuthorizationURL:        "https://bitbucket.org/site/oauth2/authorize",
		TokenURL:                "https://bitbucket.org/site/oauth2/access_token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"account"},
		ClientRegistrationURL:   "https://bitbucket.org/account/settings/app-auth/",
	},
	{
		Service:                 "box",
		DisplayName:             "Box",
		AuthorizationURL:        "https://account.box.com/api/oauth2/authorize",
		TokenURL:                "https://api.box.com/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{},
		ClientRegistrationURL:   "https://app.box.com/developers/console",
	},
	{
		Service:                 "click-up",
		DisplayName:             "ClickUp",
		AuthorizationURL:        "https://app.clickup.com/api",
		TokenURL:                "https://api.clickup.com/api/v2/oauth/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{},
		ClientRegistrationURL:   "https://app.clickup.com/settings/apps",
	},
	{
		Service:                 "discord",
		DisplayName:             "Discord",
		AuthorizationURL:        "https://discord.com/api/oauth2/authorize",
		TokenURL:                "https://discord.com/api/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"identify", "email"},
		ClientRegistrationURL:   "https://discord.com/developers/applications",
	},
	{
		Service:                 "dropbox",
		DisplayName:             "Dropbox",
		AuthorizationURL:        "https://www.dropbox.com/oauth2/authorize",
		TokenURL:                "https://api.dropboxapi.com/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{{"token_access_type", "offline"}},
		DefaultScopes:           []string{"account_info.read"},
		ClientRegistrationURL:   "https://www.dropbox.com/developers/apps",
	},
	{
		Service:                 "facebook",
		DisplayName:             "Facebook",
		AuthorizationURL:        "https://www.facebook.com/dialog/oauth",
		TokenURL:                "https://graph.facebook.com/oauth/access_token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"email", "public_profile"},
		ClientRegistrationURL:   "https://developers.facebook.com/apps/",
	},
	{
		Service:                 "figma",
		DisplayName:             "Figma",
		AuthorizationURL:        "https://www.figma.com/oauth",
		TokenURL:                "https://api.figma.com/v1/oauth/token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"current_user:read"},
		ClientRegistrationURL:   "https://www.figma.com/developers/apps",
	},
	{
		Service:                 "github",
		DisplayName:             "GitHub",
		AuthorizationURL:        "https://github.com/login/oauth/authorize",
		TokenURL:                "https://github.com/login/oauth/access_token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"read:user"},
		ClientRegistrationURL:   "https://github.com/settings/developers",
	},
	{
		Service:                 "gitlab",
		DisplayName:             "GitLab",
		AuthorizationURL:        "https://gitlab.com/oauth/authorize",
		TokenURL:                "https://gitlab.com/oauth/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"read_user"},
		ClientRegistrationURL:   "https://gitlab.com/-/user_settings/applications",
	},
	{
		Service:                 "google",
		DisplayName:             "Google",
		AuthorizationURL:        "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL:                "https://oauth2.googleapis.com/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{{"access_type", "offline"}, {"prompt", "consent"}},
		DefaultScopes:           []string{"openid", "https://www.googleapis.com/auth/userinfo.email"},
		ClientRegistrationURL:   "https://console.cloud.google.com/apis/credentials",
	},
	{
		Service:                 "hubspot",
		DisplayName:             "HubSpot",
		AuthorizationURL:        "https://app.hubspot.com/oauth/authorize",
		TokenURL:                "https://api.hubapi.com/oauth/v1/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"oauth"},
		ClientRegistrationURL:   "https://developers.hubspot.com/",
	},
	{
		Service:                 "huggingface",
		DisplayName:             "Hugging Face",
		AuthorizationURL:        "https://huggingface.co/oauth/authorize",
		TokenURL:                "https://huggingface.co/oauth/token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"openid", "profile", "email"},
		ClientRegistrationURL:   "https://huggingface.co/settings/applications/new",
	},
	{
		Service:                 "linear",
		DisplayName:             "Linear",
		AuthorizationURL:        "https://linear.app/oauth/authorize",
		TokenURL:                "https://api.linear.app/oauth/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"read"},
		ClientRegistrationURL:   "https://linear.app/settings/api/applications/new",
	},
	{
		Service:                 "linkedin",
		DisplayName:             "LinkedIn",
		AuthorizationURL:        "https://www.linkedin.com/oauth/v2/authorization",
		TokenURL:                "https://www.linkedin.com/oauth/v2/accessToken",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"openid", "profile", "email"},
		ClientRegistrationURL:   "https://www.linkedin.com/developers/apps",
	},
	{
		Service:                 "notion-api",
		DisplayName:             "Notion API",
		AuthorizationURL:        "https://api.notion.com/v1/oauth/authorize",
		TokenURL:                "https://api.notion.com/v1/oauth/token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{{"owner", "user"}},
		DefaultScopes:           []string{},
		ClientRegistrationURL:   "https://www.notion.so/my-integrations",
	},
	{
		Service:                 "patreon",
		DisplayName:             "Patreon",
		AuthorizationURL:        "https://www.patreon.com/oauth2/authorize",
		TokenURL:                "https://www.patreon.com/api/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"identity", "identity[email]"},
		ClientRegistrationURL:   "https://www.patreon.com/portal/registration/register-clients",
	},
	{
		Service:                 "reddit",
		DisplayName:             "Reddit",
		AuthorizationURL:        "https://www.reddit.com/api/v1/authorize",
		TokenURL:                "https://www.reddit.com/api/v1/access_token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{{"duration", "permanent"}},
		DefaultScopes:           []string{"identity"},
		ClientRegistrationURL:   "https://www.reddit.com/prefs/apps",
	},
	{
		Service:                 "salesforce",
		DisplayName:             "Salesforce",
		AuthorizationURL:        "https://login.salesforce.com/services/oauth2/authorize",
		TokenURL:                "https://login.salesforce.com/services/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"api", "refresh_token"},
		ClientRegistrationURL:   "https://login.salesforce.com/",
	},
	{
		Service:                 "slack",
		DisplayName:             "Slack",
		AuthorizationURL:        "https://slack.com/oauth/v2/authorize",
		TokenURL:                "https://slack.com/api/oauth.v2.access",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"chat:write"},
		ClientRegistrationURL:   "https://api.slack.com/apps",
	},
	{
		Service:                 "spotify",
		DisplayName:             "Spotify",
		AuthorizationURL:        "https://accounts.spotify.com/authorize",
		TokenURL:                "https://accounts.spotify.com/api/token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"user-read-email"},
		ClientRegistrationURL:   "https://developer.spotify.com/dashboard",
	},
	{
		Service:                 "stripe-link",
		DisplayName:             "Stripe Link",
		AuthorizationURL:        "https://login.link.com/auth",
		TokenURL:                "https://login.link.com/auth/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"payment_methods.agentic", "userinfo:read"},
		ClientRegistrationURL:   "https://docs.stripe.com/agentic-commerce/link-cli/oauth",
	},
	{
		Service:                 "twitch",
		DisplayName:             "Twitch",
		AuthorizationURL:        "https://id.twitch.tv/oauth2/authorize",
		TokenURL:                "https://id.twitch.tv/oauth2/token",
		TokenEndpointAuthMethod: authMethodPost,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"user:read:email"},
		ClientRegistrationURL:   "https://dev.twitch.tv/console/apps",
	},
	{
		Service:                 "x",
		DisplayName:             "X",
		AuthorizationURL:        "https://x.com/i/oauth2/authorize",
		TokenURL:                "https://api.x.com/2/oauth2/token",
		TokenEndpointAuthMethod: DefaultAuthMethod,
		AuthorizationParams:     []OAuthParam{},
		DefaultScopes:           []string{"tweet.read", "users.read", "offline.access"},
		ClientRegistrationURL:   "https://developer.x.com/en/portal/dashboard",
	},
}

// FindOAuthService looks a catalog service up by name, ignoring case.
func FindOAuthService(service string) (OAuthService, bool) {
	service = strings.TrimSpace(service)
	for _, entry := range oauthServices {
		if strings.EqualFold(entry.Service, service) {
			return entry, true
		}
	}
	return OAuthService{}, false
}

// oauthServiceNames lists the catalog's service names for error messages.
func oauthServiceNames() string {
	names := make([]string, len(oauthServices))
	for i, entry := range oauthServices {
		names[i] = entry.Service
	}
	return strings.Join(names, ", ")
}

// ShowCatalog prints the catalog as a table, or as JSON.
func ShowCatalog(out io.Writer, asJSON bool) error {
	return writeOAuthServices(out, oauthServices, asJSON)
}

func writeOAuthServices(out io.Writer, services []OAuthService, asJSON bool) error {
	var err error
	if asJSON {
		err = writePrettyJSON(out, services)
	} else {
		err = writeOAuthServiceTable(out, services)
	}
	if err != nil && !errors.Is(err, syscall.EPIPE) {
		return fmt.Errorf("failed to write the OAuth catalog to stdout: %w", err)
	}
	return nil
}

func writeOAuthServiceTable(out io.Writer, services []OAuthService) error {
	scopes := make([]string, len(services))
	serviceNames := make([]string, len(services))
	displayNames := make([]string, len(services))
	for i, item := range services {
		scopes[i] = scopeSummary(item)
		serviceNames[i] = item.Service
		displayNames[i] = item.DisplayName
	}
	serviceWidth := columnWidth("SERVICE", serviceNames)
	nameWidth := columnWidth("NAME", displayNames)
	scopeWidth := columnWidth("DEFAULT SCOPES", scopes)
	var table strings.Builder
	fmt.Fprintf(&table, "%s  %s  %s  REGISTER AT\n", padRight("SERVICE", serviceWidth), padRight("NAME", nameWidth), padRight("DEFAULT SCOPES", scopeWidth))
	for i, item := range services {
		fmt.Fprintf(&table, "%s  %s  %s  %s\n", padRight(item.Service, serviceWidth), padRight(item.DisplayName, nameWidth), padRight(scopes[i], scopeWidth), item.ClientRegistrationURL)
	}
	_, err := io.WriteString(out, table.String())
	return err
}

func scopeSummary(service OAuthService) string {
	if len(service.DefaultScopes) == 0 {
		return "—"
	}
	return strings.Join(service.DefaultScopes, " ")
}

// columnWidth is the widest of header and values, in bytes, as the Rust CLI
// measures it.
func columnWidth(header string, values []string) int {
	width := len(header)
	for _, value := range values {
		width = max(width, len(value))
	}
	return width
}

// padRight pads value with spaces to width characters, as Rust's `{:<width$}`
// does. Width is measured in bytes by columnWidth and applied in characters
// here, so a column holding "—" comes out wider than its longest value, exactly
// as the Rust CLI prints it.
func padRight(value string, width int) string {
	if missing := width - utf8.RuneCountInString(value); missing > 0 {
		return value + strings.Repeat(" ", missing)
	}
	return value
}

// marshalJSON is json.Marshal without HTML escaping, as serde_json writes.
func marshalJSON(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(out.Bytes(), []byte("\n")), nil
}

// writePrettyJSON writes value as serde_json's pretty printer does: two-space
// indent, no HTML escaping, and a trailing newline.
func writePrettyJSON(out io.Writer, value any) error {
	compact, err := marshalJSON(value)
	if err != nil {
		return err
	}
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, compact, "", "  "); err != nil {
		return err
	}
	pretty.WriteByte('\n')
	_, err = out.Write(pretty.Bytes())
	return err
}
