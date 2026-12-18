package mda

// Port of crates/mda/src/langsmith/trigger_server.rs: the Trigger Server
// routes channel setup uses, under the platform API.
//
// Requests go through Client, so they carry whichever credentials the command
// resolved (an API key or a signed-in session) and the workspace header.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// Trigger Server routes, under Client.PublicPlatformBase.
const (
	pathTriggerSlackAppManifest = "/v1/triggers/slack-custom-app/manifest"
	pathTriggerSlackAppManager  = "/v1/triggers/slack-custom-app/manager"
	pathTriggerList             = "/v1/triggers/list"
	pathTriggerChannels         = "/v1/channels"
)

// transientSetupError is a channel setup request that may succeed when made
// again: it never reached Trigger Server (cause says why), or Trigger Server
// or Slack was busy (a 5xx or 429).
type transientSetupError struct {
	message string
	cause   error
}

func (e *transientSetupError) Error() string {
	if e.cause != nil {
		return e.message + ": " + e.cause.Error()
	}
	return e.message
}

func (e *transientSetupError) Unwrap() error { return e.cause }

// isTransientSetupError reports whether a failed channel setup may succeed
// when asked again.
func isTransientSetupError(err error) bool {
	var transient *transientSetupError
	return errors.As(err, &transient)
}

const setupErrorFieldMaxChars = 512

// ChannelSetupRequest asks Trigger Server to set a channel up for a
// deployment.
type ChannelSetupRequest struct {
	Provider string             `json:"provider"`
	Target   ChannelSetupTarget `json:"target"`
	Slack    SlackChannelSetup  `json:"slack"`
}

// ChannelSetupTarget is the deployment a channel is set up for.
type ChannelSetupTarget struct {
	DeploymentID string `json:"deployment_id"`
	EndpointURL  string `json:"endpoint_url"`
	ChannelName  string `json:"channel_name"`
	AgentID      string `json:"agent_id"`
}

// SlackAppInUse is channel setup refusing the user's Slack app because
// another deployment in the workspace uses it. Slack sends an app's events to
// one place, so it can serve one deployment at a time.
type SlackAppInUse struct {
	DeploymentID string
}

func (e *SlackAppInUse) Error() string {
	return fmt.Sprintf("Slack app is connected to Agent Server %s.", e.DeploymentID)
}

// slackAppInUse is the holder a 409 names when it refuses a Slack app another
// deployment uses. Only a well-formed deployment ID is taken from the
// untrusted body.
func slackAppInUse(status int, text string) (*SlackAppInUse, bool) {
	if status != http.StatusConflict {
		return nil, false
	}
	var body struct {
		Detail struct {
			Code         any `json:"code"`
			DeploymentID any `json:"deployment_id"`
		} `json:"detail"`
	}
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		return nil, false
	}
	if code, _ := body.Detail.Code.(string); code != "slack_app_in_use" {
		return nil, false
	}
	raw, _ := body.Detail.DeploymentID.(string)
	deploymentID, err := uuid.Parse(raw)
	if err != nil {
		return nil, false
	}
	return &SlackAppInUse{DeploymentID: deploymentID.String()}, true
}

// endpointURLRefused reports whether a 400 is Trigger Server's SSRF refusal
// of the endpoint URL. Only an exact match counts, so nothing else from the
// untrusted body is shown.
func endpointURLRefused(text string) bool {
	var body struct {
		Detail any `json:"detail"`
	}
	if err := json.Unmarshal([]byte(text), &body); err != nil {
		return false
	}
	return body.Detail == "endpoint_url is not allowed"
}

// TriggerChannel is a channel Trigger Server has registered for a deployment.
type TriggerChannel struct {
	Provider    string
	ChannelName string
	// Status is `active` once Slack delivers the channel's events; nil from
	// older Trigger Servers, which do not report it.
	Status *string
}

// ChannelSetupResponse is Trigger Server's answer to a setup request. An
// optional field it left out or sent as null is nil.
type ChannelSetupResponse struct {
	Status               ChannelSetupStatus `json:"status"`
	ChannelID            *string            `json:"channel_id"`
	SourceRegistrationID *string            `json:"source_registration_id"`
	AuthorizationURL     *string            `json:"authorization_url"`
	Message              *string            `json:"message"`
}

// ChannelSetupStatus is where a channel's setup stands after a request.
type ChannelSetupStatus string

const (
	ChannelSetupActive                ChannelSetupStatus = "active"
	ChannelSetupAuthorizationRequired ChannelSetupStatus = "authorization_required"
	ChannelSetupPendingApproval       ChannelSetupStatus = "pending_approval"
)

// UnmarshalJSON accepts only the statuses setup knows how to continue from.
func (s *ChannelSetupStatus) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return errors.New("invalid type: expected a channel setup status string")
	}
	switch status := ChannelSetupStatus(text); status {
	case ChannelSetupActive, ChannelSetupAuthorizationRequired, ChannelSetupPendingApproval:
		*s = status
		return nil
	}
	return fmt.Errorf("unknown variant `%s`, expected one of `active`, `authorization_required`, `pending_approval`", text)
}

// decodeStrictJSON decodes one JSON value into target, refusing fields target
// does not declare and anything after the value.
func decodeStrictJSON(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return errors.New("trailing characters")
	}
	return nil
}

// SlackChannelSetup is the Slack part of a channel setup request.
type SlackChannelSetup struct {
	App     SlackChannelApp     `json:"app"`
	Options SlackChannelOptions `json:"options"`
	// CustomerApp is a Slack app the user owns, instead of one LangSmith
	// creates. Trigger Server keeps its credentials, so a redeploy leaves
	// this out.
	CustomerApp *SlackCustomerApp `json:"customer_app,omitempty"`
}

// Format prints the setup without the customer app's credentials, whatever
// the verb.
func (s SlackChannelSetup) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "SlackChannelSetup{app: %+v, options: %+v", s.App, s.Options)
	if s.CustomerApp != nil {
		fmt.Fprintf(state, ", customer_app: %v", *s.CustomerApp)
	}
	fmt.Fprint(state, "}")
}

// SlackCustomerApp is the credentials of a Slack app the user owns.
type SlackCustomerApp struct {
	BotToken      string `json:"bot_token"`
	SigningSecret string `json:"signing_secret"`
	// MoveFromDeployment is the deployment this app may be moved away from,
	// once the user agreed. Trigger Server refuses to take an app another
	// deployment uses otherwise.
	MoveFromDeployment string `json:"move_from_deployment,omitempty"`
}

// Format prints the app without its credentials, whatever the verb.
func (a SlackCustomerApp) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "SlackCustomerApp{bot_token: [REDACTED], signing_secret: [REDACTED], move_from_deployment: %q}", a.MoveFromDeployment)
}

// SlackManagerState is whether LangSmith can create a Slack app for the user.
type SlackManagerState int

const (
	// SlackManagerAuthorized means the user let LangSmith create apps in a
	// workspace, named by SlackManager.TeamName.
	SlackManagerAuthorized SlackManagerState = iota
	// SlackManagerNotAuthorized means creating one first asks the user to
	// authorize LangSmith in Slack.
	SlackManagerNotAuthorized
	// SlackManagerUnavailable means this LangSmith cannot create Slack apps.
	SlackManagerUnavailable
)

// SlackManager is whether LangSmith can create a Slack app for the user, and
// where. A nil *SlackManager means Trigger Server could not say.
type SlackManager struct {
	State SlackManagerState
	// TeamName is the authorized workspace, for SlackManagerAuthorized.
	TeamName string
}

// SlackChannelApp is how the channel's Slack app presents itself.
type SlackChannelApp struct {
	Name            string `json:"name"`
	Description     string `json:"description"`
	Image           string `json:"image"`
	BackgroundColor string `json:"background_color"`
}

// SlackChannelOptions is how the channel's Slack app triggers runs.
type SlackChannelOptions struct {
	// TriggerOnAllMessages is deprecated in favor of TriggerMode; still sent
	// for Trigger Servers that only read this flag.
	TriggerOnAllMessages bool `json:"triggerOnAllMessages"`
	// TriggerMode is only sent when the channel sets it, so default payloads
	// stay identical for consumers that predate the option. Unset ("") lets
	// Trigger Server keep an existing app's mode or default a new one to
	// `mention`.
	TriggerMode      SlackTriggerMode `json:"triggerMode,omitempty"`
	AllowBotTriggers bool             `json:"allowBotTriggers"`
	// ForwardedEvents are the Slack events besides messages the channel's
	// handlers take, which Trigger Server forwards. Always sent, so removing
	// the handlers stops them; Trigger Servers that predate it ignore it.
	ForwardedEvents []string `json:"forwardedEvents"`
}

// MarshalJSON sends ForwardedEvents as a list even when there are none.
func (o SlackChannelOptions) MarshalJSON() ([]byte, error) {
	type wire SlackChannelOptions
	sent := wire(o)
	sent.ForwardedEvents = nonNil(sent.ForwardedEvents)
	return marshalJSON(sent)
}

// SlackTriggerMode is which channel messages start a run; DMs always do. Its
// value is the mode as Trigger Server spells it.
type SlackTriggerMode string

const (
	// SlackTriggerMention is only messages that mention the agent.
	SlackTriggerMention SlackTriggerMode = "mention"
	// SlackTriggerThread is mentions, and later replies in threads the agent
	// was mentioned in.
	SlackTriggerThread SlackTriggerMode = "thread"
	// SlackTriggerAll is every message in the agent's channels. Sent to
	// Trigger Server as the legacy triggerOnAllMessages flag, which every
	// version understands.
	SlackTriggerAll SlackTriggerMode = "all"
)

// UnmarshalJSON accepts only the modes Trigger Server spells; null leaves the
// mode unset.
func (m *SlackTriggerMode) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return nil
	}
	var text string
	if err := json.Unmarshal(data, &text); err != nil {
		return errors.New("invalid type: expected a trigger mode string")
	}
	switch mode := SlackTriggerMode(text); mode {
	case SlackTriggerMention, SlackTriggerThread, SlackTriggerAll:
		*m = mode
		return nil
	}
	return fmt.Errorf("unknown variant `%s`, expected one of `mention`, `thread`, `all`", text)
}

// triggerGet GETs a Trigger Server path under the platform API and returns
// the status and body, whatever the status. what names the request in errors.
func (c *Client) triggerGet(ctx context.Context, path string, query []Param, what string) (int, []byte, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return 0, nil, err
	}
	// A redirect is returned as it is: following one would resend the
	// credentials to wherever the answer points.
	ctx = client.WithoutRedirects(ctx)
	status, body, err := c.Send(ctx, base, http.MethodGet, path, query, nil, requestTimeout)
	if err != nil {
		return 0, nil, fmt.Errorf("%s request failed.: %w", what, err)
	}
	return status, body, nil
}

// triggerPost POSTs payload as JSON to a Trigger Server path under the
// platform API and returns the status and body, whatever the status. Like
// triggerGet it does not follow redirects.
func (c *Client) triggerPost(ctx context.Context, path string, payload any) (int, []byte, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return 0, nil, err
	}
	encoded, err := marshalJSON(payload)
	if err != nil {
		return 0, nil, err
	}
	ctx = client.WithoutRedirects(ctx)
	return c.SendBody(ctx, base, http.MethodPost, path, nil, bytes.NewReader(encoded), requestTimeout, nil)
}

// redactCredential replaces the credentials this client sends, wherever text
// repeats them, with `[REDACTED]`. Trigger Server's answers are untrusted and
// may echo what the request carried.
//
// CREDENTIAL-FLOW: the Rust CLI holds the API key and redacts exactly that
// value. Here the SDK-backed transport attaches the credentials, so only the
// values this client was built with are known: the API key, and the OAuth
// access token the profile held when the command resolved it. A token the SDK
// refreshes mid-command is never handed to this package and is not redacted;
// such a field still has to pass the length and control-character checks
// before it is shown. The value never leaves this method.
func (c *Client) redactCredential(text string) string {
	for _, secret := range []string{c.credentials.Options.APIKey, c.credentials.Options.OAuthAccessToken} {
		if secret != "" {
			text = strings.ReplaceAll(text, secret, "[REDACTED]")
		}
	}
	return text
}

// triggerStatusError is a Trigger Server refusal. It names the status only:
// the body is untrusted and is never shown.
func triggerStatusError(status int, format string, args ...any) error {
	return client.WithHTTPStatus(fmt.Errorf(format, args...), status)
}

// SlackAppManifest is the manifest of a Slack app Trigger Server can receive
// events from, for the user to create or match their own app with. Objects in
// it are *OrderedObject, in the order Trigger Server wrote them.
func (c *Client) SlackAppManifest(ctx context.Context, app SlackChannelApp, options SlackChannelOptions) (any, error) {
	triggerOnAll := "false"
	if options.TriggerOnAllMessages {
		triggerOnAll = "true"
	}
	query := []Param{
		{Key: "name", Value: app.Name},
		{Key: "description", Value: app.Description},
		{Key: "background_color", Value: app.BackgroundColor},
		{Key: "trigger_on_all_messages", Value: triggerOnAll},
	}
	if options.TriggerMode != "" {
		query = append(query, Param{Key: "trigger_mode", Value: string(options.TriggerMode)})
	}
	// Each forwarded event adds its event subscription and scopes to the
	// app, one query parameter apiece.
	for _, event := range options.ForwardedEvents {
		query = append(query, Param{Key: "forwarded_events", Value: event})
	}
	status, body, err := c.triggerGet(ctx, pathTriggerSlackAppManifest, query, "Slack manifest")
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, triggerStatusError(status, "Slack manifest request failed (HTTP %d).", status)
	}
	manifest, err := parseSerdeJSON(string(body))
	if err != nil {
		return nil, errors.New("Slack manifest request returned invalid JSON.")
	}
	return manifest, nil
}

// SlackManager asks whether LangSmith can create a Slack app for the user,
// and in which workspace. It returns nil when this Trigger Server cannot say.
func (c *Client) SlackManager(ctx context.Context) (*SlackManager, error) {
	status, body, err := c.triggerGet(ctx, pathTriggerSlackAppManager, nil, "Slack app management")
	if err != nil {
		return nil, err
	}
	switch {
	case status == http.StatusNotFound:
		return nil, nil
	case status == http.StatusServiceUnavailable:
		return &SlackManager{State: SlackManagerUnavailable}, nil
	case status < 200 || status > 299:
		return nil, triggerStatusError(status, "Slack app management lookup failed (HTTP %d).", status)
	}
	var answer struct {
		Authorized *bool   `json:"authorized"`
		TeamID     *string `json:"team_id"`
		TeamName   *string `json:"team_name"`
	}
	if err := json.Unmarshal(body, &answer); err != nil || answer.Authorized == nil {
		return nil, errors.New("Slack app management lookup returned invalid JSON.")
	}
	if !*answer.Authorized {
		return &SlackManager{State: SlackManagerNotAuthorized}, nil
	}
	teamName := "your Slack workspace"
	for _, candidate := range []*string{answer.TeamName, answer.TeamID} {
		if candidate != nil && isPrintableName(*candidate) {
			teamName = *candidate
			break
		}
	}
	return &SlackManager{State: SlackManagerAuthorized, TeamName: teamName}, nil
}

// isPrintableName reports whether an untrusted name can be shown: not blank,
// and without control characters.
func isPrintableName(value string) bool {
	return strings.TrimSpace(value) != "" && !strings.ContainsFunc(value, unicode.IsControl)
}

// AgentTriggers lists the caller's registrations for a Fleet agent (its
// channels and inbox triggers), across pages. It reports false when Trigger
// Server refuses the list, as on an install without it.
func (c *Client) AgentTriggers(ctx context.Context, agentID string) ([]any, bool, error) {
	items := []any{}
	cursor := ""
	for {
		query := []Param{{Key: "agent_id", Value: agentID}, {Key: "page_size", Value: "100"}}
		if cursor != "" {
			query = append(query, Param{Key: "cursor", Value: cursor})
		}
		status, body, err := c.triggerGet(ctx, pathTriggerList, query, "Trigger listing")
		if err != nil {
			return nil, false, err
		}
		if status == http.StatusNotFound || status == http.StatusForbidden {
			return nil, false, nil
		}
		if status < 200 || status > 299 {
			return nil, false, triggerStatusError(status, "Trigger listing failed (HTTP %d).", status)
		}
		decoded, err := hostbackend.DecodeJSONBody(body, pathTriggerList)
		if err != nil || len(body) == 0 {
			return nil, false, errors.New("Trigger listing returned invalid JSON.")
		}
		page, _ := decoded.(map[string]any)
		pageItems, ok := page["items"].([]any)
		if !ok {
			return nil, false, errors.New("Trigger listing response has no items array")
		}
		items = append(items, pageItems...)
		// An empty or repeated cursor would refetch the same page forever.
		next, _ := page["next_cursor"].(string)
		if next == "" || next == cursor {
			return items, true, nil
		}
		cursor = next
	}
}

// TriggerChannels lists the channels Trigger Server has registered for the
// deployment.
func (c *Client) TriggerChannels(ctx context.Context, deploymentID string) ([]TriggerChannel, error) {
	status, body, err := c.triggerGet(ctx, pathTriggerChannels, []Param{{Key: "deployment_id", Value: deploymentID}}, "Channel listing")
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, triggerStatusError(status, "Channel listing failed (HTTP %d).", status)
	}
	invalid := errors.New("Channel listing returned an invalid response.")
	var list struct {
		Channels *[]struct {
			Provider    *string `json:"provider"`
			ChannelName *string `json:"channel_name"`
			Status      *string `json:"status"`
		} `json:"channels"`
	}
	if err := json.Unmarshal(body, &list); err != nil || list.Channels == nil {
		return nil, invalid
	}
	channels := make([]TriggerChannel, 0, len(*list.Channels))
	for _, channel := range *list.Channels {
		if channel.Provider == nil || channel.ChannelName == nil {
			return nil, invalid
		}
		channels = append(channels, TriggerChannel{Provider: *channel.Provider, ChannelName: *channel.ChannelName, Status: channel.Status})
	}
	return channels, nil
}

// SetupTriggerChannel asks Trigger Server to set the channel up. A request
// that may succeed when made again fails with a transient error (see
// isTransientSetupError), and a Slack app another deployment uses with
// *SlackAppInUse.
func (c *Client) SetupTriggerChannel(ctx context.Context, payload *ChannelSetupRequest) (*ChannelSetupResponse, error) {
	status, body, err := c.triggerPost(ctx, pathTriggerChannels, payload)
	if err != nil {
		return nil, exitcode.WithCode(&transientSetupError{message: "Channel setup request failed.", cause: err}, exitcode.Unavailable)
	}
	customerApp := payload.Slack.CustomerApp != nil
	if status < 200 || status > 299 {
		text := string(body)
		if inUse, ok := slackAppInUse(status, text); ok {
			return nil, inUse
		}
		transient := status >= 500 || status == http.StatusTooManyRequests
		if customerApp {
			// The body is untrusted and may echo the app's credentials, so
			// none of it is shown.
			switch {
			case transient:
				return nil, client.WithHTTPStatus(&transientSetupError{message: fmt.Sprintf("Channel setup failed (HTTP %d).", status)}, status)
			case status == http.StatusConflict:
				// The user's app, not a platform failure.
				return nil, userInput("Slack channel setup conflicts with the existing registration. Check the app setup, or delete and recreate the channel.")
			case status == http.StatusBadRequest && endpointURLRefused(text):
				// LangSmith's refusal, which nothing the user passed causes.
				return nil, exitcode.WithCode(errors.New("Channel setup failed (HTTP 400): endpoint_url is not allowed. LangSmith refused this Agent Server's URL as the Slack events endpoint before checking the Slack app's credentials."), exitcode.Unavailable)
			case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
				return nil, userInput("Channel setup failed (HTTP %d). Check the Slack app's bot token and signing secret.", status)
			}
			return nil, triggerStatusError(status, "Channel setup failed (HTTP %d).", status)
		}
		message := setupFailureMessage(status, text, c.redactCredential)
		if transient {
			return nil, client.WithHTTPStatus(&transientSetupError{message: message}, status)
		}
		return nil, triggerStatusError(status, "%s", message)
	}
	var response ChannelSetupResponse
	if err := decodeStrictJSON(body, &response); err != nil || response.Status == "" {
		return nil, errors.New("Channel setup returned an invalid response.")
	}
	if customerApp {
		response.Message = nil
		response.AuthorizationURL = nil
		return &response, nil
	}
	if response.Message != nil {
		redacted := c.redactCredential(*response.Message)
		response.Message = &redacted
	}
	// A link that repeats the credentials is not one to show or open.
	if response.AuthorizationURL != nil && c.redactCredential(*response.AuthorizationURL) != *response.AuthorizationURL {
		response.AuthorizationURL = nil
	}
	return &response, nil
}

// setupFailureMessage is the error for a failed channel setup: the status,
// plus the Trigger Server's `detail` and `remedy` when its body is JSON. A
// body that is not JSON is never echoed, and each field is dropped unless it
// is short, printable text. redact removes the client's credentials from a
// field before it is checked.
func setupFailureMessage(status int, text string, redact func(string) string) string {
	safe := func(field string) (string, bool) {
		field = strings.TrimSpace(redact(field))
		if field == "" || utf8.RuneCountInString(field) > setupErrorFieldMaxChars || hasControl(field) {
			return "", false
		}
		return field, true
	}
	detail, ok := hostbackend.HumanizeErrorBody(text)
	if ok {
		detail, ok = safe(detail)
	}
	if !ok {
		return fmt.Sprintf("Channel setup failed (HTTP %d).", status)
	}
	message := fmt.Sprintf("Channel setup failed (HTTP %d): %s", status, detail)
	if !strings.HasSuffix(detail, ".") && !strings.HasSuffix(detail, "!") && !strings.HasSuffix(detail, "?") {
		message += "."
	}
	var body struct {
		Remedy any `json:"remedy"`
	}
	if err := json.Unmarshal([]byte(text), &body); err == nil {
		if remedy, ok := body.Remedy.(string); ok {
			if remedy, ok := safe(remedy); ok {
				message += " " + remedy
			}
		}
	}
	return message
}
