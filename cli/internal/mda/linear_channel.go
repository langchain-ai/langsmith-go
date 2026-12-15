package mda

// Port of crates/mda/src/deploy/linear_channel/mod.rs: Linear channel setup
// during deploy.
//
// A Linear channel needs a Linear OAuth app in the workspace, with client
// credentials turned on. Linear has no public API to create or change apps,
// so a workspace admin creates the app from a page deploy fills in, or points
// an app the workspace has at the agent, and pastes back its client ID, client
// secret and webhook signing secret. Deploy brings them into Agent Auth as an
// app the deployment owns.
//
// The channel's transport says where Linear sends the app's webhooks, and each
// has its own setup:
//
//   - webhook, the default (linear_channel_webhook.go): straight to the Agent
//     Server;
//   - channel_service (linear_channel_service.go): to LangSmith's Channel
//     Service, which delivers them to the Agent Server.
//
// Setup runs once the deployment is live, because the app's events go to the
// Agent Server URL. Delete removes the Agent Auth app (findLinearTeardown in
// channel_teardown.go); the app itself stays in Linear.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// linearTokenURL is Linear's token endpoint, which deploy asks whether a
// client ID and secret belong together. Agent Auth builds the app's OAuth
// provider itself. A variable so tests can answer for Linear.
var linearTokenURL = "https://api.linear.app/oauth/token"

const (
	// linearCreateAppPath is where Linear's apps are created, scoped to a
	// workspace when deploy knows it.
	linearCreateAppPath = "settings/api/applications/new"
	// linearAppsPath is where a workspace's apps are listed, each with its
	// settings page.
	linearAppsPath = "settings/api"
)

// CLI-only settings that replace setup's prompts, with or without a terminal;
// never uploaded.
const (
	linearClientIDEnv      = "MDA_LINEAR_CLIENT_ID"
	linearClientSecretEnv  = "MDA_LINEAR_CLIENT_SECRET"
	linearWebhookSecretEnv = "MDA_LINEAR_WEBHOOK_SECRET"
	linearWorkspaceEnv     = "MDA_LINEAR_WORKSPACE"
)

// linearSigningSecretPrefix starts Linear's webhook signing secrets.
const linearSigningSecretPrefix = "lin_wh_"

const linearNoEvents = "The Linear channel handles no events, so no Linear app is set up. Add handlers with `channels.linear({ onEvent: { ... } })`, or turn agent sessions on, and deploy again."

const linearSkippedSetup = "Continuing without the Linear channel. The Agent Server is live, but it receives no Linear events until you run `mda deploy` again and finish setting up the Linear app."

// linearCredentialsCheckTimeout is how long the credential check may take
// before deploy goes on without it.
const linearCredentialsCheckTimeout = 10 * time.Second

// linearUnknownWorkspacePage is how to get to the workspace's apps when deploy
// does not know the workspace.
const linearUnknownWorkspacePage = "Settings → Administration → API in Linear"

// linearLegacyConnectionsMessage is why the plain workspace connections an
// earlier mda set up must go, and who can delete them.
func linearLegacyConnectionsMessage(deploymentID string) string {
	connection := linearAppSlugs.connection(deploymentID)
	secret := linearAppSlugs.secret(deploymentID, webhookSecretSuffix)
	return fmt.Sprintf("An earlier version of mda stored this Agent Server's Linear app as the workspace connections %s and %s, and setting the app up again means deleting them first, which only a LangSmith workspace admin can do. Ask one to run `mda connections delete %s` and `mda connections delete %s`, or `mda deploy` once themselves, then run `mda deploy` again.", connection, secret, secret, connection)
}

// linearAppSource is where the Linear app comes from when setup asks.
type linearAppSource int

const (
	// linearAppSourceNew is one an admin creates from the page deploy fills
	// in.
	linearAppSourceNew linearAppSource = iota
	// linearAppSourceExisting is one the workspace already has, pointed at
	// this deployment.
	linearAppSourceExisting
)

// linearAppCredentials is what a Linear admin copies from an app's settings
// page.
type linearAppCredentials struct {
	clientID      string
	clientSecret  string
	webhookSecret string
}

// Format prints the client ID and neither secret, whatever the verb.
func (c linearAppCredentials) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "AppCredentials { client_id: %q, .. }", c.clientID)
}

// existingApp is the credentials as the Linear app Agent Auth stores for the
// channel.
func (c linearAppCredentials) existingApp(channel *linearChannel) ExistingLinearApp {
	return ExistingLinearApp{
		ClientID:      c.clientID,
		ClientSecret:  c.clientSecret,
		WebhookSecret: c.webhookSecret,
		Scopes:        channel.scopes,
		AllowedScopes: channel.allowedScopes,
	}
}

var _ providerChannel = (*linearChannel)(nil)

func (l *linearChannel) kind() ChannelKind { return ChannelLinear }

func (l *linearChannel) status(ctx context.Context, client *Client, deploymentID string, env Env) (channelStatus, error) {
	if l.transport == linearTransportChannelService {
		return linearServiceStatus(ctx, client, l, deploymentID, env)
	}
	return linearWebhookStatus(ctx, client, l, deploymentID, env)
}

func (l *linearChannel) preflight(ctx context.Context, target *preflightTarget) error {
	if l.transport == linearTransportChannelService {
		return linearServicePreflight(ctx, target.client, l, target.deploymentID, target.env, target.interactive)
	}
	return linearWebhookPreflight(ctx, target.client, l, target.deploymentID, target.env, target.interactive)
}

func (l *linearChannel) setUp(ctx context.Context, target *setupTarget) error {
	if l.transport == linearTransportChannelService {
		return linearServiceSetup(ctx, target, l)
	}
	return linearWebhookSetup(ctx, target, l)
}

func linearChannelNeedsApp(channel *linearChannel) bool { return len(channel.handled) > 0 }

// linearIsForbidden reports whether Agent Auth refused the request with a 403.
func linearIsForbidden(err error) bool {
	var api *APIError
	return errors.As(err, &api) && api.Status == http.StatusForbidden
}

// linearWorkspaceKey is a workspace's URL key, from the key itself or any
// linear.app URL in it.
func linearWorkspaceKey(input string) (string, error) {
	key := strings.TrimSpace(input)
	if rest, ok := strings.CutPrefix(key, "https://linear.app/"); ok {
		key, _, _ = strings.Cut(rest, "/")
	}
	key = asciiLower(key)
	valid := key != "" && len(key) <= 64
	for _, char := range key {
		if (char < 'a' || char > 'z') && (char < '0' || char > '9') && char != '-' {
			valid = false
		}
	}
	if !valid {
		return "", errors.New("Enter the workspace's URL key, as in https://linear.app/<key>/.")
	}
	return key, nil
}

// validateLinearSigningSecret is what is wrong with a webhook signing secret,
// or "".
func validateLinearSigningSecret(value string) string {
	if strings.HasPrefix(strings.TrimSpace(value), linearSigningSecretPrefix) {
		return ""
	}
	return "Enter the webhook signing secret: it starts with lin_wh_ and is shown under Webhooks on the app's page."
}

// linearConfiguredWorkspaceKey is linearWorkspaceEnv as a workspace key, when
// set and valid; else "".
func linearConfiguredWorkspaceKey(env Env) string {
	configured, ok := overrideValue(linearWorkspaceEnv, env)
	if !ok {
		return ""
	}
	key, err := linearWorkspaceKey(configured)
	if err != nil {
		return ""
	}
	return key
}

// linearAppsPage is the workspace's API settings page, which lists its apps.
func linearAppsPage(workspace string) string {
	return fmt.Sprintf("https://linear.app/%s/%s", workspace, linearAppsPath)
}

// linearSettingsPage is where a Linear admin changes the workspace's apps: its
// API settings page when the workspace is known, else how to get there.
func linearSettingsPage(workspace string) string {
	if workspace == "" {
		return linearUnknownWorkspacePage
	}
	return linearAppsPage(workspace)
}

// linearCreateAppURL is the page that creates the app, filled in from an app
// manifest so the admin only has to create it. Its webhook goes to webhookURL;
// the deployment, whose events route is eventsURL, serves the channel's icon
// next to that route. iconContext words the error when eventsURL does not end
// in the channel's events path. Linear's pages are scoped to the workspace;
// workspace is "" when deploy does not know it.
func linearCreateAppURL(workspace string, channel *linearChannel, webhookURL, eventsURL, iconContext string) (string, error) {
	base := "https://linear.app/" + linearCreateAppPath
	if workspace != "" {
		key, err := linearWorkspaceKey(workspace)
		if err != nil {
			return "", err
		}
		base = fmt.Sprintf("https://linear.app/%s/%s", key, linearCreateAppPath)
	}
	display := orderedObjectOf("description", channel.appDescription)
	if channel.appIcon != "" {
		agentServer, ok := strings.CutSuffix(eventsURL, channel.eventsPath)
		if !ok {
			return "", errors.New(iconContext)
		}
		display.Set("iconUrl", fmt.Sprintf("%s/channels/%s/icon", agentServer, channel.name))
	}
	manifest := orderedObjectOf(
		"$schema", "https://linear.app/.well-known/oauth-app-manifest.schema.json",
		"schemaVersion", "1.0.0",
		"distribution", "private",
		"display", display,
		"developer", orderedObjectOf("name", "LangSmith"),
		"oauth", orderedObjectOf(
			"client_name", channel.appName,
			"client_uri", "https://www.langchain.com/langsmith",
			// Linear requires authorization_code, and redirect URIs only
			// without client_credentials.
			"grant_types", []string{"authorization_code", "client_credentials"},
		),
		"webhook", orderedObjectOf(
			"url", webhookURL,
			"enabled", true,
			"resourceTypes", nonNil(channel.resourceTypes),
		),
	)
	serialized, err := serdeJSONCompact(manifest)
	if err != nil {
		return "", err
	}
	return base + "?manifest=" + formURLEncode(serialized), nil
}

// linearTokenAnswer asks Linear's token endpoint about a client ID and secret
// with a code that cannot exist: the endpoint checks the client before the
// code. answered is false when Linear gave no answer, such as on a network
// error.
//
// The request goes to Linear, not LangSmith, and carries the Linear app's own
// client ID and secret, so it does not go through the LangSmith client and
// carries no LangSmith credential.
func linearTokenAnswer(ctx context.Context, clientID, clientSecret string) (status int, body string, answered bool) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {"mda-deploy-credentials-check"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, linearTokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, "", false
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{
		Timeout:       linearCredentialsCheckTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	response, err := client.Do(request)
	if err != nil {
		return 0, "", false
	}
	defer response.Body.Close()
	// An unreadable body says nothing, like an empty one.
	text, _ := io.ReadAll(response.Body)
	return response.StatusCode, string(text), true
}

// linearTokenError is the `error` Linear's token endpoint names for a client
// it refuses; "" when the answer says nothing about the client.
func linearTokenError(status int, body string) string {
	if status != http.StatusBadRequest && status != http.StatusUnauthorized {
		return ""
	}
	var answer map[string]any
	if json.Unmarshal([]byte(body), &answer) != nil {
		return ""
	}
	name, _ := answer["error"].(string)
	return name
}

// linearAskLine asks for one line, again until validate finds nothing wrong
// with it.
func linearAskLine(term *Terminal, prompt string, validate func(string) string) (string, error) {
	for {
		fmt.Fprintf(term.Stderr, "%s: ", prompt)
		value, err := term.readLine()
		if err != nil {
			return "", err
		}
		problem := validate(value)
		if problem == "" {
			return value, nil
		}
		fmt.Fprintln(term.Stderr, problem)
	}
}

// askLinearWorkspace asks for the workspace's URL key. It is required: Linear
// opens a link without a workspace in the one the person last used, where they
// may not be an admin.
func askLinearWorkspace(term *Terminal) (string, error) {
	input, err := linearAskLine(term, "Linear workspace for the app (its URL or key, as in https://linear.app/<key>/)", func(value string) string {
		if _, err := linearWorkspaceKey(value); err != nil {
			return err.Error()
		}
		return ""
	})
	if err != nil {
		return "", fmt.Errorf("failed to read the Linear workspace: %w", err)
	}
	return linearWorkspaceKey(input)
}

// chooseLinearAppSource asks whether to create a new app or use one the
// workspace has.
func chooseLinearAppSource(term *Terminal) (linearAppSource, error) {
	choice, err := term.selectOne("This agent's Linear channel needs a Linear app", []selectOption{
		{label: "Create a new Linear app", hint: "recommended: deploy opens Linear's create page, filled in"},
		{label: "Use an existing Linear app", hint: "enter its client ID, client secret and webhook signing secret"},
	})
	if err != nil {
		return 0, fmt.Errorf("failed to choose a Linear app: %w", err)
	}
	return []linearAppSource{linearAppSourceNew, linearAppSourceExisting}[choice], nil
}

// showLinearCreatePage shows and opens the page that creates the app, filled
// in.
func showLinearCreatePage(term *Terminal, url string) {
	logStepText(term.Stderr, fmt.Sprintf("Create the Linear app for this agent. Only admins of the Linear workspace can open this page; anyone else sees \"Not found\". The page opens filled in, so check it and click Create. If your browser does not open, visit:\n%s\nThen copy the app's client ID, client secret and webhook signing secret into the prompts below.\n\nNot an admin? Send the link to one: they click Create and send you the three values, or set %s, %s and %s and run `mda deploy` themselves.", url, linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv))
	term.openBrowser(url)
}

func askLinearClientID(term *Terminal) (string, error) {
	clientID, err := linearAskLine(term, "Client ID", func(value string) string {
		if strings.TrimSpace(value) == "" {
			return "Enter the client ID shown on the app's page."
		}
		return ""
	})
	if err != nil {
		return "", fmt.Errorf("failed to read the Linear client ID: %w", err)
	}
	return strings.TrimSpace(clientID), nil
}

func askLinearClientSecret(term *Terminal) (string, error) {
	clientSecret, err := askSlackSecret(term, "Client secret", func(value string) string {
		if strings.TrimSpace(value) == "" {
			return "Enter the client secret shown on the app's page."
		}
		return ""
	})
	if err != nil {
		return "", fmt.Errorf("failed to read the Linear client secret: %w", err)
	}
	return clientSecret, nil
}

func askLinearWebhookSecret(term *Terminal) (string, error) {
	secret, err := askSlackSecret(term, "Webhook signing secret", validateLinearSigningSecret)
	if err != nil {
		return "", fmt.Errorf("failed to read the Linear webhook signing secret: %w", err)
	}
	return secret, nil
}

// confirmLinear asks a yes/no question that Enter answers with yes. what names
// what is confirmed, in the error.
func confirmLinear(term *Terminal, prompt, what string) (bool, error) {
	answer, err := term.confirmWithDefault(prompt, true)
	if err != nil {
		return false, fmt.Errorf("failed to confirm the Linear app's %s: %w", what, err)
	}
	return answer, nil
}

// linearEnvAppNotice is what the live setups say when the app comes from the
// CLI-only env vars.
func linearEnvAppNotice() string {
	return envAppNotice(linearAppDisplayName, "Agent Auth", []string{linearClientIDEnv, linearClientSecretEnv, linearWebhookSecretEnv})
}
