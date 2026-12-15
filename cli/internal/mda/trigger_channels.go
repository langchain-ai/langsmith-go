package mda

// Port of crates/mda/src/deploy/trigger_channels.rs: the Slack channel that
// Trigger Server sets up. Deploy validates its manifest before uploading,
// writes it into the build artifacts, and registers it with Trigger Server
// for the live deployment, choosing its Slack app when Trigger Server has
// none for it yet.

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

const (
	slackIconImageMaxBytes      = 1_000_000
	slackIconImageSizePx        = 512
	slackAppNameMaxChars        = 35
	defaultSlackBackgroundColor = "#09090f"
	pngMinBytes                 = 33
	pngSignature                = "\x89PNG\r\n\x1a\n"
)

// errChannelRequiresUserKey marks a channel whose setup needs a person's
// credentials, which a service key cannot stand in for. Match it with
// errors.Is.
var errChannelRequiresUserKey = errors.New("channel setup requires a user key")

// channelRequiresUserKeyError is the message shown for
// errChannelRequiresUserKey.
type channelRequiresUserKeyError struct{ message string }

func (e *channelRequiresUserKeyError) Error() string { return e.message }

func (e *channelRequiresUserKeyError) Is(target error) bool {
	return target == errChannelRequiresUserKey
}

func pngDimensions(image []byte) (width, height uint32, ok bool) {
	if len(image) < 24 {
		return 0, 0, false
	}
	return binary.BigEndian.Uint32(image[16:20]), binary.BigEndian.Uint32(image[20:24]), true
}

func validateSlackIcon(image []byte) error {
	if len(image) > slackIconImageMaxBytes {
		return errors.New("Slack channel icon must be at most 1 MB")
	}
	if len(image) < pngMinBytes || !strings.HasPrefix(string(image[:len(pngSignature)]), pngSignature) || string(image[12:16]) != "IHDR" {
		return errors.New("Slack channel icon must be a valid PNG")
	}
	if width, height, ok := pngDimensions(image); !ok || width != slackIconImageSizePx || height != slackIconImageSizePx {
		return errors.New("Slack channel icon must be 512x512px")
	}
	return nil
}

type resolvedSlackIcon struct {
	image           []byte
	backgroundColor string
}

// resolveSlackIcon is the app's icon and the color behind it: the authored
// icon file, or one drawn from the app's name. icon and
// configuredBackgroundColor are nil when the channel sets none.
func resolveSlackIcon(projectRoot, name string, icon, configuredBackgroundColor *string) (resolvedSlackIcon, error) {
	if icon != nil {
		image, err := readSlackIcon(projectRoot, *icon)
		if err != nil {
			return resolvedSlackIcon{}, err
		}
		backgroundColor := defaultSlackBackgroundColor
		if configuredBackgroundColor != nil {
			backgroundColor = *configuredBackgroundColor
		}
		return resolvedSlackIcon{image: image, backgroundColor: backgroundColor}, nil
	}
	generated, err := generateTriggerIcon(name)
	if err != nil {
		return resolvedSlackIcon{}, err
	}
	backgroundColor := generated.backgroundColor
	if configuredBackgroundColor != nil {
		backgroundColor = *configuredBackgroundColor
	}
	return resolvedSlackIcon{image: generated.png, backgroundColor: backgroundColor}, nil
}

func readSlackIcon(projectRoot, icon string) ([]byte, error) {
	resolved, err := channelIconFile(projectRoot, icon, "Slack channel icon", slackIconImageMaxBytes)
	if err != nil {
		return nil, err
	}
	image, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("failed to read Slack channel icon %s: %w", icon, pathErrorCause(err))
	}
	if err := validateSlackIcon(image); err != nil {
		return nil, err
	}
	return image, nil
}

// triggerChannelManifestHeader is what every channel manifest says about
// itself, read to find the one Trigger Server sets up.
type triggerChannelManifestHeader struct {
	Name      *string `json:"name"`
	Provider  *string `json:"provider"`
	Transport *string `json:"transport"`
}

// triggerSlackManifest is the Slack channel's manifest. It is decoded
// strictly: a field it does not declare is an error. Required fields are
// pointers so a missing one can be told from its zero value.
type triggerSlackManifest struct {
	Name                *string   `json:"name"`
	Provider            *string   `json:"provider"`
	Transport           *string   `json:"transport"`
	AutoReply           *bool     `json:"autoReply"`
	RequiredPermissions *[]string `json:"requiredPermissions"`
	RequiredEnv         *[]string `json:"requiredEnv"`
	// AgentConnections is read by the connection checks, not by setup.
	AgentConnections any                         `json:"agentConnections"`
	ProviderConfig   *triggerSlackProviderConfig `json:"providerConfig"`
}

type triggerSlackProviderConfig struct {
	App                  *triggerSlackProviderAppConfig `json:"app"`
	TriggerOnAllMessages *bool                          `json:"triggerOnAllMessages"`
	// SDKs only emit this for modes older CLIs cannot express.
	TriggerMode      SlackTriggerMode `json:"triggerMode"`
	AllowBotTriggers *bool            `json:"allowBotTriggers"`
	// SDKs only emit this for a channel with handlers that take such events.
	ForwardedEvents []string `json:"forwardedEvents"`
}

type triggerSlackProviderAppConfig struct {
	Name            *string `json:"name"`
	Description     *string `json:"description"`
	Icon            *string `json:"icon"`
	BackgroundColor *string `json:"backgroundColor"`
}

// decodeTriggerSlackManifest decodes the manifest and checks every required
// field is there.
func decodeTriggerSlackManifest(encoded []byte) (*triggerSlackManifest, error) {
	var manifest triggerSlackManifest
	if err := decodeStrictJSON(encoded, &manifest); err != nil {
		return nil, err
	}
	required := []struct {
		name    string
		missing bool
	}{
		{"name", manifest.Name == nil},
		{"provider", manifest.Provider == nil},
		{"transport", manifest.Transport == nil},
		{"autoReply", manifest.AutoReply == nil},
		{"requiredPermissions", manifest.RequiredPermissions == nil},
		{"requiredEnv", manifest.RequiredEnv == nil},
		{"providerConfig", manifest.ProviderConfig == nil},
	}
	if config := manifest.ProviderConfig; config != nil {
		required = append(required, []struct {
			name    string
			missing bool
		}{
			{"app", config.App == nil},
			{"triggerOnAllMessages", config.TriggerOnAllMessages == nil},
			{"allowBotTriggers", config.AllowBotTriggers == nil},
		}...)
	}
	for _, field := range required {
		if field.missing {
			return nil, errMissingField(field.name)
		}
	}
	return &manifest, nil
}

type preparedSlackApp struct {
	name            string
	description     string
	icon            []byte
	backgroundColor string
}

// preparedTriggerChannel is the project's Trigger Server channel, validated.
type preparedTriggerChannel struct {
	name                 string
	app                  preparedSlackApp
	triggerOnAllMessages bool
	// triggerMode is "" when the channel sets none, or sets `all`.
	triggerMode      SlackTriggerMode
	allowBotTriggers bool
	forwardedEvents  []string
}

// triggerSetupState is what a setup response means for the deploy: nil action
// when the channel is active, else what the user does in Slack first.
type triggerSetupState struct {
	action *requiredAction
}

func (s triggerSetupState) active() bool { return s.action == nil }

type requiredActionKind int

const (
	// requiredActionAuthorize: the user authorizes LangSmith in Slack.
	requiredActionAuthorize requiredActionKind = iota
	// requiredActionApprove: the app is installed, or a workspace admin
	// approves it.
	requiredActionApprove
)

// requiredAction is what the user does in Slack before setup can finish.
type requiredAction struct {
	kind    requiredActionKind
	message string
	// url is where they do it; "" when Trigger Server gave no safe link, which
	// only an approval can lack.
	url string
}

func (a *requiredAction) heading() string {
	if a.kind == requiredActionAuthorize {
		return "Connect Slack"
	}
	return "Approve Slack"
}

// instruction is what the user does with the action's link.
func (a *requiredAction) instruction() string {
	if a.kind == requiredActionAuthorize {
		return "Authorize LangSmith to set up your Slack app."
	}
	return "Install the Slack app. A workspace admin may need to approve it first."
}

func (a *requiredAction) retryGuidance() string {
	action := "Approve"
	if a.kind == requiredActionAuthorize {
		action = "Authorize"
	}
	if a.url != "" {
		return fmt.Sprintf("%s %s the Slack app at %s, then rerun `mda deploy`.", a.message, action, a.url)
	}
	return fmt.Sprintf("%s %s the Slack app, then rerun `mda deploy`.", a.message, action)
}

// prepareTriggerChannel validates the project's Trigger Server channel. It
// returns nil when the project has none.
func prepareTriggerChannel(requirements ChannelRequirements, projectRoot string, language Language, assistantID string) (*preparedTriggerChannel, error) {
	var mapName string
	var encoded []byte
	var header triggerChannelManifestHeader
	found := false
	for _, key := range requirements.sortedKeys() {
		raw, err := json.Marshal(requirements[key])
		var candidate triggerChannelManifestHeader
		if err == nil {
			err = json.Unmarshal(raw, &candidate)
		}
		if err == nil && candidate.Name == nil {
			err = errMissingField("name")
		}
		if err == nil && candidate.Provider == nil {
			err = errMissingField("provider")
		}
		if err != nil {
			return nil, fmt.Errorf("channel requirements must include valid name, provider, and optional transport: %w", err)
		}
		if candidate.Transport == nil || *candidate.Transport != "trigger_server" {
			continue
		}
		if found {
			return nil, errors.New("Deploy currently supports one channel per agent.")
		}
		mapName, encoded, header, found = key, raw, candidate, true
	}
	if !found {
		return nil, nil
	}

	if mapName != *header.Name {
		return nil, errors.New("Channel name must match its manifest key.")
	}
	if *header.Provider != "slack" {
		return nil, errors.New("Deploy currently supports only Slack channels.")
	}

	// Either autoReply deploys: the channel itself posts the run's answer, or
	// with `reply: "none"` leaves it to the agent; Trigger Server never does.
	manifest, err := decodeTriggerSlackManifest(encoded)
	if err != nil {
		return nil, fmt.Errorf("Slack channel configuration is invalid.: %w", err)
	}
	if len(*manifest.RequiredPermissions) > 0 {
		return nil, fmt.Errorf("Slack channel configuration requires %s=[].", language.ident("requiredPermissions", "required_permissions"))
	}
	if len(*manifest.RequiredEnv) > 0 {
		return nil, fmt.Errorf("Slack channel configuration requires %s=[].", language.ident("requiredEnv", "required_env"))
	}
	config := manifest.ProviderConfig
	triggerOnAllMessages := *config.TriggerOnAllMessages
	if mode := config.TriggerMode; mode != "" {
		if triggerOnAllMessages != (mode == SlackTriggerAll) {
			return nil, fmt.Errorf("Slack channel configuration has a %s that conflicts with %s; set only %s.",
				language.ident("triggerOnAllMessages", "trigger_on_all_messages"),
				language.ident("triggerMode", "trigger_mode"),
				language.ident("triggerMode", "trigger_mode"))
		}
		triggerOnAllMessages = mode == SlackTriggerAll
	}
	appName := defaultSlackAppName(assistantID)
	if config.App.Name != nil {
		appName = *config.App.Name
	}
	icon, err := resolveSlackIcon(projectRoot, appName, config.App.Icon, config.App.BackgroundColor)
	if err != nil {
		return nil, err
	}
	description := ""
	if config.App.Description != nil {
		description = *config.App.Description
	}
	// "all" travels as the legacy flag so older Trigger Servers read it.
	triggerMode := config.TriggerMode
	if triggerMode == SlackTriggerAll {
		triggerMode = ""
	}
	return &preparedTriggerChannel{
		name: *manifest.Name,
		app: preparedSlackApp{
			name:            appName,
			description:     description,
			icon:            icon.image,
			backgroundColor: icon.backgroundColor,
		},
		triggerOnAllMessages: triggerOnAllMessages,
		triggerMode:          triggerMode,
		allowBotTriggers:     *config.AllowBotTriggers,
		forwardedEvents:      config.ForwardedEvents,
	}, nil
}

func defaultSlackAppName(assistantID string) string {
	name := []rune(assistantID)
	if len(name) > slackAppNameMaxChars {
		name = name[:slackAppNameMaxChars]
	}
	return strings.TrimRight(string(name), "-")
}

// triggerEndpointURL is where Trigger Server sends the channel's events: the
// channel's events route on the validated Agent Server URL.
func triggerEndpointURL(agentServerURL, channelName string) (string, error) {
	parsed, err := validatedAgentServerURL(agentServerURL)
	if err != nil {
		return "", err
	}
	host := strings.ToLower(parsed.Host)
	host = strings.TrimSuffix(host, ":443")
	path := strings.TrimSuffix(parsed.EscapedPath(), "/")
	return "https://" + host + path + "/v1/channels/" + url.PathEscape(channelName) + "/events", nil
}

func buildTriggerSetupRequest(prepared *preparedTriggerChannel, agentServerURL, deploymentID, assistantID string) (*ChannelSetupRequest, error) {
	endpoint, err := triggerEndpointURL(agentServerURL, prepared.name)
	if err != nil {
		return nil, err
	}
	return &ChannelSetupRequest{
		Provider: "slack",
		Target: ChannelSetupTarget{
			DeploymentID: deploymentID,
			EndpointURL:  endpoint,
			ChannelName:  prepared.name,
			AgentID:      assistantID,
		},
		Slack: triggerSlackSetup(prepared),
	}, nil
}

func triggerSlackSetup(prepared *preparedTriggerChannel) SlackChannelSetup {
	return SlackChannelSetup{
		App: SlackChannelApp{
			Name:            prepared.app.name,
			Description:     prepared.app.description,
			Image:           "data:image/png;base64," + base64.StdEncoding.EncodeToString(prepared.app.icon),
			BackgroundColor: prepared.app.backgroundColor,
		},
		Options: SlackChannelOptions{
			TriggerOnAllMessages: prepared.triggerOnAllMessages,
			TriggerMode:          prepared.triggerMode,
			AllowBotTriggers:     prepared.allowBotTriggers,
			ForwardedEvents:      prepared.forwardedEvents,
		},
	}
}

// triggerChannelArtifact is the channel as a build artifact: everything
// host-backend needs to call the channel setup API once the Agent Server URL
// and deployment id are known.
func triggerChannelArtifact(prepared *preparedTriggerChannel) (*OrderedObject, error) {
	encoded, err := marshalJSON(triggerSlackSetup(prepared))
	if err != nil {
		return nil, err
	}
	slack, err := parseSerdeJSON(string(encoded))
	if err != nil {
		return nil, err
	}
	return orderedObjectOf("provider", "slack", "name", prepared.name, "slack", slack), nil
}

const triggerSkippedSetup = "Continuing without the Slack channel. The Agent Server is live, but it receives no Slack events until you run `mda deploy` again and finish setting up the Slack app."

var _ providerChannel = (*preparedTriggerChannel)(nil)

func (p *preparedTriggerChannel) kind() ChannelKind { return ChannelSlack }

func (p *preparedTriggerChannel) status(ctx context.Context, client *Client, deploymentID string, _ Env) (channelStatus, error) {
	return triggerChannelStatus(ctx, client, p, deploymentID)
}

func (p *preparedTriggerChannel) preflight(ctx context.Context, target *preflightTarget) error {
	return preflightTriggerChannel(ctx, target.client, p, target.deploymentID, target.env, target.interactive)
}

func (p *preparedTriggerChannel) setUp(ctx context.Context, target *setupTarget) error {
	return registerTriggerChannel(ctx, target.term, target.client, p, target.agentServerURL, target.deploymentID, target.assistantID, target.env)
}

// triggerRegistrationLookup is whether Trigger Server already has the
// deployment's channel in a state deploy can reuse. looked is false when
// there is no deployment yet to ask about; err is why it could not say.
type triggerRegistrationLookup struct {
	looked   bool
	reusable bool
	err      error
}

// preflightTriggerChannel fails before uploading when registering the channel
// could not finish. The env credentials are checked always. Without a
// terminal, a new channel needs them unless LangSmith can create the Slack
// app on its own: it cannot on a self-hosted LangSmith, and first needs the
// user to authorize it in Slack when they have not yet. deploymentID is ""
// when no deployment exists yet; interactive says whether setup can ask in a
// terminal.
func preflightTriggerChannel(ctx context.Context, client *Client, prepared *preparedTriggerChannel, deploymentID string, env Env, interactive bool) error {
	credentials, err := slackAppCredentialsEnv(env)
	if err != nil {
		return err
	}
	if credentials != nil {
		return nil
	}
	var lookup triggerRegistrationLookup
	draft := false
	if deploymentID != "" {
		channel, err := registeredTriggerChannel(ctx, client, deploymentID, prepared.name)
		draft = err == nil && channel != nil && channel.Status != nil && *channel.Status == "draft"
		lookup = triggerRegistrationLookup{looked: true, reusable: channel != nil && !draft, err: err}
	}
	return triggerPreflightOutcome(lookup, func() error {
		return triggerSetupProblem(ctx, client, !interactive && !draft)
	})
}

// triggerSetupProblem is why a new or draft managed Slack app cannot be set
// up with these credentials, or nil.
func triggerSetupProblem(ctx context.Context, client *Client, unattendedNew bool) error {
	if identity, ok := client.PreflightIdentity(ctx); ok && identity.UserID == "" && (identity.OrgID != "" || identity.WorkspaceID != "") {
		return exitcode.WithCode(&channelRequiresUserKeyError{message: fmt.Sprintf("Setting up a LangSmith-managed Slack app requires a person to authorize it in Slack. Remove the service key from your shell or .env, then rerun this command in a terminal to sign in with your browser. To use your own Slack app instead, set %s and %s.", slackBotTokenEnv, slackSigningSecretEnv)}, exitcode.Auth)
	}
	if !unattendedNew {
		return nil
	}
	// A manager that cannot be read is treated as one that could not say.
	manager, _ := client.SlackManager(ctx)
	if problem, ok := slackAppUnattendedProblem(client.IsSelfHosted(), manager); ok {
		return errors.New(problem)
	}
	return nil
}

// triggerRegistered reports whether Trigger Server already has the
// deployment's channel, so deploy keeps its Slack app instead of asking for
// one; an error when it can't say.
func triggerRegistered(ctx context.Context, client *Client, deploymentID, channelName string) (bool, error) {
	channel, err := registeredTriggerChannel(ctx, client, deploymentID, channelName)
	return channel != nil, err
}

// registeredTriggerChannel is the deployment's channel as Trigger Server has
// it registered; nil when it has none.
func registeredTriggerChannel(ctx context.Context, client *Client, deploymentID, channelName string) (*TriggerChannel, error) {
	channels, err := client.TriggerChannels(ctx, deploymentID)
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		if channel.Provider == "slack" && channel.ChannelName == channelName {
			return &channel, nil
		}
	}
	return nil, nil
}

// triggerChannelStatus is where the channel's setup stands for the
// deployment, read without changing anything.
func triggerChannelStatus(ctx context.Context, client *Client, prepared *preparedTriggerChannel, deploymentID string) (channelStatus, error) {
	registered, err := registeredTriggerChannel(ctx, client, deploymentID, prepared.name)
	if err != nil {
		return channelStatus{}, err
	}
	if registered == nil {
		return triggerRegisteredStatus(false, nil), nil
	}
	return triggerRegisteredStatus(true, registered.Status), nil
}

// triggerRegisteredStatus reads a channel's Trigger Server status, when it is
// registered: one an older Trigger Server does not report (nil) counts as
// active.
func triggerRegisteredStatus(registered bool, status *string) channelStatus {
	switch {
	case !registered:
		return channelNeedsSetup("No Slack app is connected to this Agent Server yet.")
	case status == nil || *status == "active":
		return channelReady
	}
	shown := "not active"
	if safe, ok := triggerSafeMessage(*status); ok {
		shown = strings.ReplaceAll(safe, "_", " ")
	}
	return channelNeedsSetup(fmt.Sprintf("The Slack channel is registered, but %s.", shown))
}

// triggerPreflightOutcome decides whether a deploy without a terminal or the
// user's own Slack app can set up the channel: one Trigger Server already has
// keeps its app, and otherwise LangSmith has to be able to create one
// (problem says why it can't). A failed lookup then says so, not that the
// channel needs an app: it may well work already.
func triggerPreflightOutcome(lookup triggerRegistrationLookup, problem func() error) error {
	if lookup.looked && lookup.err == nil && lookup.reusable {
		return nil
	}
	found := problem()
	switch {
	case found == nil:
		return nil
	case lookup.looked && lookup.err != nil:
		return triggerLookupFailed(lookup.err)
	}
	return found
}

func triggerLookupFailed(err error) error {
	return fmt.Errorf("Could not check whether this agent's Slack channel is already set up (%v). Rerun `mda deploy` to try again, or set MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET to your app's bot token and signing secret.", err)
}

// registerTriggerChannel registers the channel with Trigger Server for the
// live deployment. As for the GitHub and Linear channels, a failed attempt
// offers to try again or to continue without the channel; without a terminal
// the error ends setup.
func registerTriggerChannel(ctx context.Context, term *Terminal, client *Client, prepared *preparedTriggerChannel, agentServerURL, deploymentID, assistantID string, env Env) error {
	ui := &triggerLiveUI{term: term, isTerminal: isInteractive(term)}
	_, registered, err := retryOrSkip(ui, struct{}{}, triggerSkippedSetup,
		func(ui *triggerLiveUI, _ struct{}) (struct{}, error) {
			return struct{}{}, registerTriggerChannelOnce(ctx, term, client, prepared, agentServerURL, deploymentID, assistantID, env, ui.isTerminal)
		},
		func(*triggerLiveUI) (struct{}, error) { return struct{}{}, nil },
	)
	if err != nil {
		return err
	}
	if registered {
		return ui.success(triggerChannelReady)
	}
	return nil
}

const triggerChannelReady = "Slack channel ready: the Slack app sends its events to this Agent Server through LangSmith"

// triggerLiveUI is what Slack setup shows in a terminal.
type triggerLiveUI struct {
	term       *Terminal
	isTerminal bool
}

func (u *triggerLiveUI) interactive() bool { return u.isTerminal }

func (u *triggerLiveUI) retryOrSkip(err error) (bool, error) {
	return askRetryOrSkip(u.term, "Slack channel setup", "Slack", err)
}

func (u *triggerLiveUI) success(message string) error { return showSuccess(u.term, message) }

func (u *triggerLiveUI) info(message string) error { return showInfo(u.term, message) }

func (u *triggerLiveUI) warning(message string) error { return showWarning(u.term, message) }

// registerTriggerChannelOnce is one attempt at registering the channel,
// choosing its app when Trigger Server has none for it yet.
func registerTriggerChannelOnce(ctx context.Context, term *Terminal, client *Client, prepared *preparedTriggerChannel, agentServerURL, deploymentID, assistantID string, env Env, interactive bool) error {
	request, err := buildTriggerSetupRequest(prepared, agentServerURL, deploymentID, assistantID)
	if err != nil {
		return err
	}
	registered, lookupErr := triggerRegistered(ctx, client, deploymentID, prepared.name)
	if lookupErr != nil {
		registered = false
		// Without a terminal, deploy can't ask for an app instead.
		if !interactive {
			credentials, err := slackAppCredentialsEnv(env)
			if err != nil {
				return err
			}
			if credentials == nil && triggerSetupProblem(ctx, client, true) != nil {
				return triggerLookupFailed(lookupErr)
			}
		}
		// Asking again is harmless: Trigger Server keeps a registered app.
		logWarning(term.Stderr, fmt.Sprintf("Could not check whether the Slack channel is already set up: %v", lookupErr))
	}
	var customerApp *SlackCustomerApp
	if registered {
		// Trigger Server keeps the app's credentials; ones in the env must match.
		if customerApp, err = slackAppCredentialsEnv(env); err != nil {
			return err
		}
	} else {
		chosen, err := chooseSlackApp(newSlackLiveChoice(ctx, term, client, &request.Slack, env, interactive))
		if err != nil {
			return err
		}
		customerApp = chosen.customer
	}
	if customerApp != nil {
		request.Slack.CustomerApp = customerApp
		return registerTriggerCustomerApp(term, interactive,
			func(moveFrom string) (*ChannelSetupResponse, error) {
				request.Slack.CustomerApp.MoveFromDeployment = moveFrom
				return client.SetupTriggerChannel(ctx, request)
			},
			func(deploymentID string) (bool, error) { return confirmSlackAppMove(term, deploymentID) },
		)
	}
	return runTriggerRegistration(
		func() (*ChannelSetupResponse, error) { return client.SetupTriggerChannel(ctx, request) },
		func(action *requiredAction) error { return showTriggerAction(term, action, interactive) },
		func(duration time.Duration) waitTick { return wait(ctx, duration) },
	)
}

// registerTriggerCustomerApp registers the user's own app, which Trigger
// Server activates at once. When another deployment in the workspace uses the
// app, it offers to move it here. setup is called with the deployment to move
// the app from, "" for none.
func registerTriggerCustomerApp(term *Terminal, interactive bool, setup func(moveFrom string) (*ChannelSetupResponse, error), confirmMove func(deploymentID string) (bool, error)) error {
	response, err := setup("")
	if err != nil {
		var inUse *SlackAppInUse
		if !errors.As(err, &inUse) {
			return err
		}
		holder := inUse.DeploymentID
		if !interactive {
			return fmt.Errorf("Slack app is connected to Agent Server %s and stays there. Rerun `mda deploy` in a terminal to move it to this Agent Server, or use another Slack app.", holder)
		}
		move, err := confirmMove(holder)
		if err != nil {
			return err
		}
		if !move {
			return fmt.Errorf("Slack app stays connected to Agent Server %s. Use another Slack app for this Agent Server.", holder)
		}
		if response, err = setup(holder); err != nil {
			return err
		}
		logInfo(term.Stderr, fmt.Sprintf("Moved the Slack app from Agent Server %s.", holder))
	}
	state, err := classifyTriggerSetupResponse(response)
	if err != nil {
		return err
	}
	if !state.active() {
		return errors.New("Slack channel setup did not finish with your Slack app. Check its bot token and signing secret, then rerun `mda deploy`.")
	}
	return nil
}

func confirmSlackAppMove(term *Terminal, deploymentID string) (bool, error) {
	move, err := term.confirmWithDefault(fmt.Sprintf("Slack app is connected to Agent Server %s. Move it to this Agent Server? That Agent Server's Slack channel stops receiving events.", deploymentID), true)
	if err != nil {
		return false, fmt.Errorf("failed to confirm moving the Slack app: %w", err)
	}
	return move, nil
}

// showTriggerAction shows what the user does in Slack before setup can
// finish. In a terminal the link also opens in the browser; without one,
// whoever runs deploy (a coding agent, say) hands it to the person who can
// act on it.
func showTriggerAction(term *Terminal, action *requiredAction, interactive bool) error {
	heading := action.heading()
	var message string
	switch {
	case action.url != "" && interactive:
		message = fmt.Sprintf("%s\n%s If your browser does not open, visit:\n%s\nSetup continues here once Slack reports it. Press Ctrl-C to skip.", heading, action.instruction(), action.url)
	case action.url != "":
		message = fmt.Sprintf("%s\n%s Open this link in a browser signed in to Slack. Deploy waits up to an hour for it to finish.\n%s", heading, action.instruction(), action.url)
	case interactive:
		message = heading + "\nWaiting for a Slack workspace admin to approve the Slack app. Press Ctrl-C to skip."
	default:
		message = heading + "\nWaiting for a Slack workspace admin to approve the Slack app. Deploy waits up to an hour for it."
	}
	logStepText(term.Stderr, message)
	if action.url != "" && interactive {
		term.openBrowser(action.url)
	}
	return nil
}

func classifyTriggerSetupResponse(response *ChannelSetupResponse) (triggerSetupState, error) {
	invalid := errors.New("Channel setup returned an invalid response.")
	for _, id := range []*string{response.ChannelID, response.SourceRegistrationID} {
		if id == nil {
			continue
		}
		if _, err := uuid.Parse(*id); err != nil {
			return triggerSetupState{}, invalid
		}
	}
	if response.Status == ChannelSetupActive {
		if response.ChannelID == nil {
			return triggerSetupState{}, invalid
		}
		return triggerSetupState{}, nil
	}

	message := "Slack channel setup is pending workspace approval."
	if response.Status == ChannelSetupAuthorizationRequired {
		message = "Slack channel setup requires authorization."
	}
	if response.Message != nil {
		if detail, ok := triggerSafeMessage(*response.Message); ok {
			message += " " + detail
		}
	}
	authorizationURL := ""
	if response.AuthorizationURL != nil {
		authorizationURL, _ = safeAuthorizationURL(*response.AuthorizationURL)
	}
	if response.Status == ChannelSetupAuthorizationRequired {
		if authorizationURL == "" {
			return triggerSetupState{}, fmt.Errorf("%s Authorize the Slack app, then rerun `mda deploy`.", message)
		}
		return triggerSetupState{action: &requiredAction{kind: requiredActionAuthorize, message: message, url: authorizationURL}}, nil
	}
	return triggerSetupState{action: &requiredAction{kind: requiredActionApprove, message: message, url: authorizationURL}}, nil
}

const (
	// triggerActionPollInterval is how often setup asks Trigger Server again
	// while it waits for the user. Each check retries the setup, which calls
	// Slack, so it is not as eager as the GitHub installation check.
	triggerActionPollInterval = 5 * time.Second
	// triggerActionWaitLimit is how long setup waits for the user, as GitHub
	// setup does.
	triggerActionWaitLimit = time.Hour
)

// runTriggerRegistration asks Trigger Server to set the channel up until it
// is active. While it waits for the user to authorize LangSmith or to install
// the app, show shows what to do (again only when that changes), and setup
// asks again after each wait. Once the user has been shown what to do, a
// request that may succeed when made again (a timeout, 5xx or 429) doesn't
// end the wait, as the GitHub installation check keeps going; any other error
// does. Ctrl-C stops waiting; so does the hour running out.
func runTriggerRegistration(setup func() (*ChannelSetupResponse, error), show func(*requiredAction) error, wait func(time.Duration) waitTick) error {
	type step struct {
		heading string
		hasURL  bool
	}
	var shown *step
	var last *requiredAction
	var waited time.Duration
	for {
		response, err := setup()
		switch {
		case err == nil:
			state, err := classifyTriggerSetupResponse(response)
			if err != nil {
				return err
			}
			if state.active() {
				return nil
			}
			action := state.action
			// Every answer carries a fresh link, and the one shown still works.
			current := step{action.heading(), action.url != ""}
			if shown == nil || *shown != current {
				if err := show(action); err != nil {
					return err
				}
				shown = &current
			}
			last = action
		case last != nil && isTransientSetupError(err):
		default:
			return err
		}
		if waited >= triggerActionWaitLimit {
			guidance := ""
			if last != nil {
				guidance = last.retryGuidance()
			}
			return fmt.Errorf("Stopped waiting for Slack after an hour. %s", guidance)
		}
		if wait(triggerActionPollInterval) == waitInterrupted {
			return errCancelled
		}
		waited += triggerActionPollInterval
	}
}

// triggerSafeMessage is an untrusted message trimmed, when it is short,
// printable text.
func triggerSafeMessage(message string) (string, bool) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 256 || hasControl(trimmed) {
		return "", false
	}
	return trimmed, true
}

// safeAuthorizationURL is an untrusted link when it is one to show and open:
// HTTPS to a host, without credentials or a fragment.
func safeAuthorizationURL(rawURL string) (string, bool) {
	if hasControl(rawURL) {
		return "", false
	}
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || strings.Contains(rawURL, "#") {
		return "", false
	}
	return parsed.String(), true
}
