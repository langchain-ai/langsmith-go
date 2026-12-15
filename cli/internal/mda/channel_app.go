package mda

// Port of crates/mda/src/deploy/channel_app.rs: what the channels that set up
// an app during deploy share. GitHub and Linear keep theirs in Agent Auth, and
// so does the Slack channel on the Channel Service; Trigger Server keeps the
// other Slack channel's.
//
//   - CLI-only settings from the project's .env or the shell;
//   - the webhook URL an app sends the deployment's events to;
//   - the loop that offers to try a failed setup step again, or to continue
//     the deploy without the channel;
//   - finding the provider's one channel in the project and the manifest
//     checks every app channel shares.
//
// The Agent Auth client with its hidden overrides, the app slugs and the
// deployment's app lookup are in channel_teardown.go, which delete shares.
// The types every provider's channel implements (providerChannel,
// channelStatus, preflightTarget, setupTarget) come from
// crates/mda/src/deploy/channel_setup.rs.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// oauthCallbackEnv says where Agent Auth's OAuth callback is, when it is not
// where the CLI derives it from the LangSmith URL. The local stack sets it,
// since its Agent Auth is configured with a callback the CLI cannot know.
const oauthCallbackEnv = "MDA_AGENT_AUTH_OAUTH_CALLBACK_URL"

// channelIngressURLEnv is CLI-only: the public base a provider reaches the
// Channel Service at, when it is not the LangSmith API (the local stack's
// tunnel).
const channelIngressURLEnv = "MDA_CHANNEL_INGRESS_URL"

// channelState is where a channel's setup stands; see channelStatus.
type channelState int

const (
	// channelStateReady: the provider sends the channel's events to the
	// deployment.
	channelStateReady channelState = iota
	// channelStateNoApp: the channel handles no events, so it needs no app.
	channelStateNoApp
	// channelStateNeedsSetup: setup has not finished.
	channelStateNeedsSetup
)

// channelStatus is where a channel's setup stands for a deployment, read
// without changing anything.
type channelStatus struct {
	state channelState
	// needs is what is left, for channelStateNeedsSetup.
	needs string
}

var (
	channelReady = channelStatus{state: channelStateReady}
	channelNoApp = channelStatus{state: channelStateNoApp}
)

// channelNeedsSetup is the status of a channel whose setup has not finished;
// message says what is left.
func channelNeedsSetup(message string) channelStatus {
	return channelStatus{state: channelStateNeedsSetup, needs: message}
}

// preflightTarget is the deployment the channels are checked for before
// anything is created or uploaded.
type preflightTarget struct {
	client *Client
	// deploymentID is the deployment being updated; empty when there is none.
	deploymentID string
	// agentServerURL is its Agent Server URL; empty until it has one.
	agentServerURL string
	env            Env
	interactive    bool
}

// setupTarget is the live deployment the channels are set up for.
type setupTarget struct {
	client         *Client
	agentServerURL string
	deploymentID   string
	assistantID    string
	projectRoot    string
	env            Env
	// newRevisionLive is whether the running revision is the one this deploy
	// uploaded: false before the upload and for `channels setup`.
	newRevisionLive bool
	// term is the person setup prompts and reports to.
	term *Terminal
}

// providerChannel is a provider's channel, set up the provider's way.
type providerChannel interface {
	kind() ChannelKind
	// status is where setup stands for the deployment, read without changing
	// anything.
	status(ctx context.Context, client *Client, deploymentID string, env Env) (channelStatus, error)
	// preflight fails before anything is created or uploaded when setup could
	// not finish.
	preflight(ctx context.Context, target *preflightTarget) error
	// setUp runs before the upload for a channel already set up, and once the
	// new revision is live for the others, so it must be safe to repeat.
	setUp(ctx context.Context, target *setupTarget) error
}

// appChannelManifestData is a channel manifest of an app channel; C is the
// provider's config.
type appChannelManifestData[C any] struct {
	name                string
	transport           *string
	autoReply           bool
	eventsPath          string
	requiredPermissions []string
	requiredEnv         []string
	providerConfig      C
}

// appChannelManifestFields are the manifest's fields, and whether each must
// be there. Any other field is an error.
var appChannelManifestFields = map[string]bool{
	"name":                true,
	"provider":            true,
	"transport":           false,
	"autoReply":           false,
	"eventsPath":          true,
	"requiredPermissions": false,
	"requiredEnv":         false,
	"userConnections":     false,
	"agentConnections":    false,
	"providerConfig":      true,
}

func decodeAppChannelManifest[C any](value any) (*appChannelManifestData[C], error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return nil, errors.New("invalid type: expected a channel manifest object")
	}
	for name := range fields {
		if _, known := appChannelManifestFields[name]; !known {
			return nil, fmt.Errorf("unknown field `%s`", name)
		}
	}
	for _, name := range []string{"name", "provider", "eventsPath", "providerConfig"} {
		if _, present := fields[name]; !present {
			return nil, errMissingField(name)
		}
	}
	manifest := &appChannelManifestData[C]{}
	var provider string
	for _, field := range []struct {
		name   string
		target any
	}{
		{"name", &manifest.name},
		{"provider", &provider},
		{"transport", &manifest.transport},
		{"autoReply", &manifest.autoReply},
		{"eventsPath", &manifest.eventsPath},
		{"requiredPermissions", &manifest.requiredPermissions},
		{"requiredEnv", &manifest.requiredEnv},
		{"providerConfig", &manifest.providerConfig},
	} {
		encoded, present := fields[field.name]
		if !present {
			continue
		}
		// A provider's config rejects fields it does not know, as the
		// manifest does.
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(field.target); err != nil {
			return nil, fmt.Errorf("%s: %w", field.name, err)
		}
	}
	return manifest, nil
}

// appChannelManifest is the provider's channel, if the project declares one,
// after the checks every app channel shares: there is only one, it is named by
// its key, it receives events directly on an absolute path, and declares no
// permissions or env. label names the provider in errors, such as `GitHub`.
// It returns nil when the project has no such channel.
func appChannelManifest[C any](requirements ChannelRequirements, provider, label string) (*appChannelManifestData[C], error) {
	var names []string
	for _, name := range requirements.sortedKeys() {
		fields, _ := requirements[name].(map[string]any)
		if declared, _ := fields["provider"].(string); declared == provider && fields != nil {
			names = append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return nil, nil
	case 1:
	default:
		return nil, fmt.Errorf("An agent can have only one %s channel (found: %s).", label, strings.Join(names, ", "))
	}
	key := names[0]
	manifest, err := decodeAppChannelManifest[C](requirements[key])
	if err != nil {
		return nil, fmt.Errorf("%s channel configuration is invalid.: %w", label, err)
	}
	if manifest.name != key {
		return nil, errors.New("Channel name must match its manifest key.")
	}
	if manifest.transport != nil {
		return nil, fmt.Errorf("%s channels receive events directly and must not set a transport.", label)
	}
	if len(manifest.requiredPermissions) > 0 || len(manifest.requiredEnv) > 0 {
		return nil, fmt.Errorf("%s channel configuration must not declare requiredPermissions or requiredEnv.", label)
	}
	path := manifest.eventsPath
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "://") || strings.Contains(path, "?") {
		return nil, fmt.Errorf("%s channel events path must be an absolute path on the Agent Server.", label)
	}
	return manifest, nil
}

// isInteractive reports whether deploy can ask questions: both a terminal to
// read from and one to show prompts on.
func isInteractive(term *Terminal) bool {
	return term != nil && term.StdinIsTerminal && term.StderrIsTerminal
}

// overrideValue is a CLI-only setting from the shell, else from the project's
// .env, like other CLI settings. The deploy never uploads these as secrets.
func overrideValue(key string, env Env) (string, bool) {
	return env.Lookup(key)
}

// agentAuth is the client for Agent Auth calls, honoring the hidden overrides
// in the shell or the project's .env.
func agentAuth(client *Client, env Env) (*Client, error) {
	return agentAuthClient(client, env)
}

// oauthCallbackURL is where Agent Auth's OAuth callback is, for an app that
// must list it before Agent Auth starts its first authorization:
// oauthCallbackEnv when set, else what Agent Auth publishes, else the callback
// on the LangSmith API Agent Auth is reached at. The install session later
// names the redirect URI Agent Auth really uses, and setup checks it then.
func oauthCallbackURL(ctx context.Context, agentAuth *Client, env Env) (string, error) {
	configured, isSet := overrideValue(oauthCallbackEnv, env)
	if callback, ok, err := configuredOAuthCallback(configured, isSet); err != nil || ok {
		return callback, err
	}
	// Only a 404 means "not published": an older Agent Auth, or a callback it
	// does not publish (not HTTPS). Any other failure, such as a network
	// error, a 5xx or rejected credentials, says nothing about the callback,
	// and guessing it would break the app's OAuth install later.
	published, ok, err := agentAuth.PublishedOAuthRedirectURI(ctx)
	if err != nil {
		return "", fmt.Errorf("failed to read Agent Auth's OAuth callback from its client metadata: %w", err)
	}
	if ok {
		return published, nil
	}
	return agentAuth.OAuthRedirectURI()
}

// configuredOAuthCallback is oauthCallbackEnv, checked.
func configuredOAuthCallback(configured string, isSet bool) (string, bool, error) {
	if !isSet {
		return "", false, nil
	}
	parsed, err := url.Parse(configured)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", false, fmt.Errorf("%s must be an http(s) URL", oauthCallbackEnv)
	}
	return configured, true, nil
}

// joinNames is `a`, `a and b`, `a, b and c`.
func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " and " + names[last]
}

// envAppNotice is what deploy says when a channel's app comes from CLI-only
// env vars: which ones, and that every one of them can go once store keeps the
// app.
func envAppNotice(app, store string, vars []string) string {
	names := joinNames(vars)
	return fmt.Sprintf("Using the %s from %s. %s keeps its credentials, so you can remove %s afterwards.", app, names, store, names)
}

// webhookURL is the validated https:// Agent Server URL plus the channel's
// events path.
func webhookURL(agentServerURL, eventsPath string) (string, error) {
	if _, err := validatedAgentServerURL(agentServerURL); err != nil {
		return "", err
	}
	return strings.TrimRight(agentServerURL, "/") + eventsPath, nil
}

// deploymentOf is the deployment an app connection slug belongs to.
func (s appSlugs) deploymentOf(slug string) (string, bool) {
	deploymentID, ok := strings.CutPrefix(slug, s.prefix)
	if !ok || deploymentID == "" || strings.Contains(deploymentID, "/") {
		return "", false
	}
	return deploymentID, true
}

// ingressBase is the base a provider reaches the Channel Service at:
// channelIngressURLEnv when set, else Agent Auth's public API.
func ingressBase(agentAuth *Client, env Env) (string, error) {
	if configured, ok := overrideValue(channelIngressURLEnv, env); ok {
		return strings.TrimRight(configured, "/"), nil
	}
	return agentAuth.PublicPlatformBase()
}

// appIngressURL is the ingress URL of the deployment's app appID, named app in
// errors.
func appIngressURL(ctx context.Context, agentAuth *Client, env Env, provider, app, appID string) (string, error) {
	// The app lives in the workspace of the credentials Agent Auth is reached
	// with.
	identity, _ := agentAuth.AuthIdentity(ctx)
	tenantID := identity.WorkspaceID
	if tenantID == "" {
		key := "the LangSmith API key"
		if _, overridden := overrideValue(agentAuthURLEnv, env); overridden {
			key = "the Agent Auth key in MDA_AGENT_AUTH_API_KEY"
		}
		// The lookup fails for any reason, so the message names none.
		return "", fmt.Errorf("Could not look up which workspace %s belongs to, which the %s's events URL needs. Run `mda deploy` again.", key, app)
	}
	base, err := ingressBase(agentAuth, env)
	if err != nil {
		return "", err
	}
	return channelIngressURL(base, tenantID, provider, appID), nil
}

// installations is the accounts the app is installed in, by their provider
// ID: Slack teams, GitHub installations.
func installations(ctx context.Context, agentAuth *Client, appID string) ([]string, error) {
	listed, err := agentAuth.AgentAppInstallations(ctx, appID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(listed))
	for _, installation := range listed {
		ids = append(ids, installation.ExternalID)
	}
	return ids, nil
}

// subscribed reports whether the installation's events go to the Agent
// Server's eventsPath. The Agent Server's URL stays the same across revisions,
// so the path alone tells whether a subscription is the one the channel needs.
func subscribed(ctx context.Context, agentAuth *Client, appID, externalID, eventsPath string) (bool, error) {
	subscriptions, err := agentAuth.ChannelSubscriptions(ctx, appID, externalID)
	if err != nil {
		return false, err
	}
	for _, subscription := range subscriptions {
		if strings.HasSuffix(subscription.Destination.URL, eventsPath) {
			return true, nil
		}
	}
	return false, nil
}

// subscribe sends the installation's events to url and nowhere else, so a
// changed events path doesn't leave the old one receiving them. Other
// installations' subscriptions are left alone.
func subscribe(ctx context.Context, agentAuth *Client, appID, externalID, url string) error {
	if _, err := agentAuth.SubscribeChannel(ctx, appID, externalID, url); err != nil {
		return err
	}
	subscriptions, err := agentAuth.ChannelSubscriptions(ctx, appID, externalID)
	if err != nil {
		return err
	}
	for _, stale := range subscriptions {
		if stale.Destination.URL == url {
			continue
		}
		if err := agentAuth.DeleteChannelSubscription(ctx, stale.ID); err != nil {
			return err
		}
	}
	return nil
}

// refused turns Agent Auth's 409 for an app another agent in the workspace
// holds into a user-input error worded by message from Agent Auth's detail.
// Any other error is returned as it is.
func refused(err error, message func(detail string) string) error {
	var api *APIError
	if errors.As(err, &api) && api.Status == http.StatusConflict {
		return userInput("%s", message(api.Detail))
	}
	return err
}

// setupUI is what a channel's setup shows, and how it asks what to do after a
// failed step. Each channel's setup environment builds on it, so its flow
// stays testable.
type setupUI interface {
	interactive() bool
	// retryOrSkip is asked after a setup step failed: show why and ask
	// whether to try again (true) or continue the deploy without the channel
	// (false).
	retryOrSkip(err error) (bool, error)
	success(message string) error
	info(message string) error
	warning(message string) error
}

// retryOrSkip runs attempt until it succeeds. The deployment is already live,
// so a failed attempt offers to try again, from what refresh finds then, or to
// continue without the channel: false, after warning skipped. Without a
// terminal nobody can choose, so the error ends the deploy.
func retryOrSkip[E setupUI, C, T any](env E, current C, skipped string, attempt func(E, C) (T, error), refresh func(E) (C, error)) (T, bool, error) {
	var none T
	for {
		done, err := attempt(env, current)
		if err == nil {
			return done, true, nil
		}
		if !env.interactive() {
			return none, false, err
		}
		retry := false
		if !IsCancellation(err) {
			if retry, err = env.retryOrSkip(err); err != nil {
				return none, false, err
			}
		}
		if !retry {
			return none, false, env.warning(skipped)
		}
		if current, err = refresh(env); err != nil {
			return none, false, err
		}
	}
}

// waitTick is how a wait while setup polls for the user's action ended.
type waitTick int

const (
	waitElapsed waitTick = iota
	waitInterrupted
)

// wait sleeps for duration, or until Ctrl-C.
func wait(ctx context.Context, duration time.Duration) waitTick {
	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	interrupt.Sleep(duration)
	if interrupt.Requested() {
		return waitInterrupted
	}
	return waitElapsed
}

// askRetryOrSkip is setupUI.retryOrSkip in a terminal: setup names what did
// not finish ("GitHub App setup"), channel the channel ("GitHub").
func askRetryOrSkip(term *Terminal, setup, channel string, failure error) (bool, error) {
	logWarning(term.Stderr, fmt.Sprintf("%s did not finish: %v", setup, failure))
	choice, err := term.selectOne("How do you want to continue?", []selectOption{
		{label: "Try again"},
		{label: fmt.Sprintf("Continue without the %s channel", channel), hint: "set it up on the next deploy"},
	})
	// Closing the prompt means "skip".
	return err == nil && choice == 0, nil
}

// showSuccess, showInfo and showWarning are setupUI's messages in a terminal.
func showSuccess(term *Terminal, message string) error {
	logSuccess(term.Stderr, message)
	return nil
}

func showInfo(term *Terminal, message string) error {
	logInfo(term.Stderr, message)
	return nil
}

func showWarning(term *Terminal, message string) error {
	logWarning(term.Stderr, message)
	return nil
}
