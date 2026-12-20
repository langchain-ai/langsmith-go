package mda

// Port of what `mda delete` removes for a deployment's channels:
// find_teardown / tear_down in crates/mda/src/deploy/channel_setup.rs, the
// Agent Auth override in deploy/channel_app.rs, and the teardown.rs of
// deploy/github_webhook_channel, deploy/linear_channel and
// deploy/slack_channel.

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// Hidden overrides that point Agent Auth calls at another LangSmith (the local
// stack sets them).
const (
	agentAuthURLEnv    = "MDA_AGENT_AUTH_URL"
	agentAuthAPIKeyEnv = "MDA_AGENT_AUTH_API_KEY"
	agentAuthTenantEnv = "MDA_AGENT_AUTH_TENANT_ID"
)

// Agent Auth provider names of the app channels.
const (
	githubAppProvider = "github"
	linearAppProvider = "linear"
	slackAppProvider  = "slack"
)

// appSlugs are the slugs of a deployment's app connection and what deploy
// stores next to it.
type appSlugs struct{ prefix string }

var (
	githubAppSlugs = appSlugs{"mda/github-app/"}
	linearAppSlugs = appSlugs{"mda/linear-app/"}
)

const (
	// webhookSecretSuffix names the secret connection next to an app's,
	// holding its webhook secret.
	webhookSecretSuffix = "/webhook-secret"
	// githubBotIDSuffix names the connection holding the GitHub App's bot ID.
	githubBotIDSuffix = "/bot-id"
	// githubWebhookElsewhereSuffix prefixes one marker per webhook URL the App
	// kept.
	githubWebhookElsewhereSuffix = "/webhook-elsewhere/"
)

// connection is the slug of the connection that holds the deployment's app.
func (s appSlugs) connection(deploymentID string) string { return s.prefix + deploymentID }

// secret is the slug of a value stored next to the app's connection.
func (s appSlugs) secret(deploymentID, suffix string) string {
	return s.connection(deploymentID) + suffix
}

// teardownItem is an Agent Auth app or connection to delete, by ID, with the
// slug it is reported under.
type teardownItem struct{ id, slug string }

// teardownNote is something only the user can remove.
type teardownNote struct{ title, message string }

// ChannelTeardown is what delete removes for the deployment's channels.
type ChannelTeardown struct {
	// apps are Agent Auth apps. Deleting an app removes its connection,
	// credentials and webhook secret.
	apps      []teardownItem
	localApps []string
	// connections are Agent Auth connections, in deletion order.
	connections []teardownItem
	// notes are what only the user can remove.
	notes []teardownNote
}

// agentAuthClient is the client for Agent Auth calls: c, unless the hidden
// MDA_AGENT_AUTH_URL override points them at another LangSmith.
func agentAuthClient(c *Client, env Env) (*Client, error) {
	url, ok := env.Lookup(agentAuthURLEnv)
	if !ok {
		return c, nil
	}
	apiKey, ok := env.Lookup(agentAuthAPIKeyEnv)
	if !ok {
		return nil, fmt.Errorf("%s is set, so %s must be set too", agentAuthURLEnv, agentAuthAPIKeyEnv)
	}
	tenant, _ := env.Lookup(agentAuthTenantEnv)
	credentials := Credentials{Options: client.Options{APIKey: apiKey}, Source: CredentialSource{Kind: SourceProcessEnv}}
	return NewClient(url, url, credentials, tenant)
}

// deploymentApp is the deployment's Agent Auth app for provider; Agent Auth
// keeps one per provider per agent.
func deploymentApp(ctx context.Context, agentAuth *Client, deploymentID, provider string) (*AgentAuthApp, error) {
	apps, _, err := agentAuth.AgentAppsIfSupported(ctx, deploymentID)
	if err != nil {
		return nil, err
	}
	for _, app := range apps {
		if app.Provider == provider {
			return &app, nil
		}
	}
	return nil, nil
}

func findConnection(listed []ConnectionSummary, slug string) (ConnectionSummary, bool) {
	for _, connection := range listed {
		if connection.Slug == slug {
			return connection, true
		}
	}
	return ConnectionSummary{}, false
}

// plannedConnections is the listed connections with these slugs, in order.
func plannedConnections(listed []ConnectionSummary, slugs ...string) []teardownItem {
	var planned []teardownItem
	for _, slug := range slugs {
		if connection, ok := findConnection(listed, slug); ok {
			planned = append(planned, teardownItem{connection.ConnectionID, slug})
		}
	}
	return planned
}

// findChannelTeardown finds the Agent Auth apps and connections the
// deployment's channels left. It returns nil when there are none.
func findChannelTeardown(ctx context.Context, c *Client, env Env, deploymentID string) (*ChannelTeardown, error) {
	agentAuth, err := agentAuthClient(c, env)
	if err != nil {
		return nil, err
	}
	var all *ChannelTeardown
	for _, find := range []func(context.Context, *Client, string) (*ChannelTeardown, error){
		findGitHubTeardown, findLinearTeardown, findSlackTeardown,
	} {
		found, err := find(ctx, agentAuth, deploymentID)
		if err != nil {
			return nil, err
		}
		switch {
		case found == nil:
		case all == nil:
			all = found
		default:
			all.apps = append(all.apps, found.apps...)
			all.localApps = append(all.localApps, found.localApps...)
			all.connections = append(all.connections, found.connections...)
			all.notes = append(all.notes, found.notes...)
		}
	}
	return all, nil
}

// tearDownChannels deletes the apps, then the connections left next to them.
// It returns how many still existed.
func tearDownChannels(ctx context.Context, c *Client, env Env, teardown *ChannelTeardown) (int, error) {
	agentAuth, err := agentAuthClient(c, env)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, app := range teardown.apps {
		existed, err := agentAuth.DeleteAgentApp(ctx, app.id, slices.Contains(teardown.localApps, app.id))
		if err != nil {
			return deleted, err
		}
		if existed {
			deleted++
		}
	}
	for _, connection := range teardown.connections {
		existed, err := agentAuth.DeleteConnection(ctx, connection.id)
		if err != nil {
			return deleted, err
		}
		if existed {
			deleted++
		}
	}
	return deleted, nil
}

// findGitHubTeardown finds the deployment's GitHub App in Agent Auth, which
// takes its connection, key, the agent's token and the webhook secret with it,
// and what deploy stored next to it: the bot ID and the markers of webhook
// URLs the App kept.
//
// GitHub has no API to delete an App, so the App stays on GitHub; delete links
// its page so its owner can remove it.
func findGitHubTeardown(ctx context.Context, agentAuth *Client, deploymentID string) (*ChannelTeardown, error) {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, githubAppProvider)
	if err != nil {
		return nil, err
	}
	listed, err := agentAuth.ListConnectionsRaw(ctx)
	if err != nil {
		return nil, err
	}
	connections := planGitHubConnections(listed, deploymentID, app != nil)
	if app == nil && len(connections) == 0 {
		return nil, nil
	}
	teardown := &ChannelTeardown{connections: connections}
	if app != nil {
		teardown.apps = []teardownItem{{app.ID, app.Slug}}
		teardown.notes = githubDeletionNotes(*app)
	}
	return teardown, nil
}

// githubDeletionNotes is what the App's owner deletes on GitHub by hand: the
// App this agent used, and any App GitHub created for it that Agent Auth could
// not store.
func githubDeletionNotes(app AgentAuthApp) []teardownNote {
	const title = "Delete the GitHub App on GitHub"
	var notes []teardownNote
	if url, ok := app.htmlURL(); ok {
		notes = append(notes, teardownNote{title, "GitHub has no API to delete an App, so the App this agent used still " +
			"exists. Its owner can delete it under App settings → Advanced:\n" + url})
	}
	for _, url := range app.strandedURLs() {
		notes = append(notes, teardownNote{title, "GitHub created this App for the agent, but Agent Auth could not store " +
			"it. Its owner can delete it under App settings → Advanced:\n" + url})
	}
	return notes
}

// planGitHubConnections is the secrets deploy stored next to the App.
// Deleting the App takes its webhook secret with it, so that is only left over
// when the App is gone.
func planGitHubConnections(listed []ConnectionSummary, deploymentID string, appExists bool) []teardownItem {
	slugs := []string{githubAppSlugs.secret(deploymentID, githubBotIDSuffix)}
	if !appExists {
		slugs = append(slugs, githubAppSlugs.secret(deploymentID, webhookSecretSuffix))
	}
	planned := plannedConnections(listed, slugs...)
	// One marker per webhook URL the App kept.
	kept := githubAppSlugs.secret(deploymentID, githubWebhookElsewhereSuffix)
	for _, connection := range listed {
		if strings.HasPrefix(connection.Slug, kept) {
			planned = append(planned, teardownItem{connection.ConnectionID, connection.Slug})
		}
	}
	return planned
}

// findLinearTeardown finds the deployment's Linear app in Agent Auth, which
// takes its connection, the agent's token and the webhook signing secret with
// it. Deployments set up by an earlier mda hold the app as two workspace
// connections instead.
//
// Linear has no public API to delete an app, so the app stays in Linear;
// delete says where its admins can remove it.
func findLinearTeardown(ctx context.Context, agentAuth *Client, deploymentID string) (*ChannelTeardown, error) {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, linearAppProvider)
	if err != nil {
		return nil, err
	}
	teardown := &ChannelTeardown{notes: []teardownNote{{
		"Delete the Linear app in Linear",
		"Linear has no API to delete an app, so the app this agent used still exists. A workspace admin can delete it under Settings → Administration → API → OAuth Applications.",
	}}}
	if app != nil {
		// The app's connection and secret go with it.
		teardown.apps = []teardownItem{{app.ID, app.Slug}}
		return teardown, nil
	}
	// Only an earlier mda's connections are deleted one by one: its signing
	// secret, then its app connection.
	listed, err := agentAuth.ListConnectionsRaw(ctx)
	if err != nil {
		return nil, err
	}
	teardown.connections = plannedConnections(listed,
		linearAppSlugs.secret(deploymentID, webhookSecretSuffix), linearAppSlugs.connection(deploymentID))
	if len(teardown.connections) == 0 {
		return nil, nil
	}
	return teardown, nil
}

// findSlackTeardown finds the deployment's Slack app in Agent Auth. Agent Auth
// cannot delete an app in Slack, so it stays there.
func findSlackTeardown(ctx context.Context, agentAuth *Client, deploymentID string) (*ChannelTeardown, error) {
	app, err := deploymentApp(ctx, agentAuth, deploymentID, slackAppProvider)
	if err != nil || app == nil {
		return nil, err
	}
	var localApps []string
	if app.Source == "manifest" {
		localApps = []string{app.ID}
	}
	page := slackAppsURL
	if app.AppID != "" && !strings.ContainsFunc(app.AppID, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		page = slackAppsURL + "/" + app.AppID
	}
	return &ChannelTeardown{
		apps:      []teardownItem{{app.ID, app.Slug}},
		localApps: localApps,
		notes: []teardownNote{{
			"Delete the Slack app in Slack",
			"Agent Auth no longer keeps the agent's Slack app, but Slack still has it. If nothing else uses it, delete it at " + page + ".",
		}},
	}, nil
}
