package mda

// Port of crates/mda/src/deploy/channel_setup.rs: the project's channels that
// need setup, validated, in setup order. The provider interface and the status
// and target types live in channel_app.go; teardown lives in
// channel_teardown.go.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// channelSetup is the project's channels that need setup.
type channelSetup struct {
	channels []providerChannel
	// trigger is the Trigger Server channel the build artifacts describe.
	trigger *preparedTriggerChannel
}

// channelStatusResult is one channel's status, or why it could not be read.
type channelStatusResult struct {
	kind   ChannelKind
	status channelStatus
	err    error
}

// isSettled reports whether the status leaves nothing to set up. A channel
// whose status could not be read is not settled.
func (r channelStatusResult) isSettled() bool {
	return r.err == nil && (r.status == channelReady || r.status == channelNoApp)
}

// prepareChannelSetup validates the channels' configuration.
func prepareChannelSetup(requirements ChannelRequirements, projectRoot string, projectFiles []string, language Language, assistantID string) (*channelSetup, error) {
	setup := &channelSetup{}
	trigger, err := prepareTriggerChannel(requirements, projectRoot, language, assistantID)
	if err != nil {
		return nil, err
	}
	if trigger != nil {
		setup.trigger = trigger
		setup.channels = append(setup.channels, trigger)
	}
	slack, err := prepareSlackChannel(requirements, assistantID)
	if err != nil {
		return nil, err
	}
	if slack != nil {
		if trigger != nil {
			return nil, errors.New("An agent can have only one Slack channel.")
		}
		setup.channels = append(setup.channels, slack)
	}
	github, err := prepareGitHubChannel(requirements, assistantID)
	if err != nil {
		return nil, err
	}
	if github != nil {
		if github.transport == githubTransportChannelService {
			setup.channels = append(setup.channels, newGitHubServiceChannel(github))
		} else {
			setup.channels = append(setup.channels, newGitHubWebhookChannel(github))
		}
	}
	linear, err := prepareLinearChannel(requirements, assistantID, projectRoot, projectFiles)
	if err != nil {
		return nil, err
	}
	if linear != nil {
		setup.channels = append(setup.channels, linear)
	}
	return setup, nil
}

// kinds are the channels the project has, in setup order.
func (s *channelSetup) kinds() []ChannelKind {
	kinds := make([]ChannelKind, 0, len(s.channels))
	for _, channel := range s.channels {
		kinds = append(kinds, channel.kind())
	}
	return kinds
}

// take moves the channels in kinds out into a setup of their own.
func (s *channelSetup) take(kinds []ChannelKind) *channelSetup {
	taken := &channelSetup{}
	var kept []providerChannel
	for _, channel := range s.channels {
		if slices.Contains(kinds, channel.kind()) {
			taken.channels = append(taken.channels, channel)
		} else {
			kept = append(kept, channel)
		}
	}
	s.channels = kept
	if s.trigger != nil && slices.Contains(kinds, ChannelSlack) {
		taken.trigger, s.trigger = s.trigger, nil
	}
	return taken
}

// statuses is where each channel's setup stands for the deployment. A channel
// whose lookup fails gets its error; the others are still checked.
func (s *channelSetup) statuses(ctx context.Context, client *Client, deploymentID string, env Env) []channelStatusResult {
	results := make([]channelStatusResult, 0, len(s.channels))
	for _, channel := range s.channels {
		status, err := channel.status(ctx, client, deploymentID, env)
		results = append(results, channelStatusResult{kind: channel.kind(), status: status, err: err})
	}
	return results
}

// preflight fails before anything is created or uploaded when setup could not
// finish, e.g. without a terminal to answer a question it needs. deploymentID
// is the deployment being updated, "" when there is none, and agentServerURL
// its Agent Server URL once it has one.
func (s *channelSetup) preflight(ctx context.Context, client *Client, deploymentID, agentServerURL string, env Env, interactive bool) error {
	target := &preflightTarget{
		client:         client,
		deploymentID:   deploymentID,
		agentServerURL: agentServerURL,
		env:            env,
		interactive:    interactive,
	}
	for _, channel := range s.channels {
		if err := channel.preflight(ctx, target); err != nil {
			return err
		}
	}
	return nil
}

// needsLiveURL reports whether setup needs the live Agent Server URL.
func (s *channelSetup) needsLiveURL() bool { return len(s.channels) > 0 }

// setUp sets the channels up for the live deployment. Each channel is set up
// even when another's setup fails; the failures end the deploy together once
// every channel had its turn.
func (s *channelSetup) setUp(ctx context.Context, target *setupTarget) error {
	var failures []channelFailure
	for _, channel := range s.channels {
		if err := channel.setUp(ctx, target); err != nil {
			failures = append(failures, channelFailure{channel: channel.kind().Label(), err: err})
		}
	}
	return combineChannelFailures(failures)
}

type channelFailure struct {
	channel string
	err     error
}

// combineChannelFailures returns one channel's failure as it is; several, each
// under its channel's name. Neither says whether the new revision is live:
// deploy sets channels up both before uploading it and after.
func combineChannelFailures(failures []channelFailure) error {
	switch len(failures) {
	case 0:
		return nil
	case 1:
		return failures[0].err
	}
	lines := make([]string, 0, len(failures))
	for _, failure := range failures {
		lines = append(lines, fmt.Sprintf("%s: %v", failure.channel, failure.err))
	}
	return fmt.Errorf("These channels did not finish setting up:\n%s", strings.Join(lines, "\n"))
}

// listsEventsURL reports whether deploy lists a channel's events URL for the
// user to configure. Channels set up here point their provider at it
// themselves.
func listsEventsURL(manifest any) bool {
	object, _ := manifest.(map[string]any)
	field := func(key string) string {
		value, _ := object[key].(string)
		return value
	}
	return field("transport") != "trigger_server" &&
		field("provider") != githubAppProvider &&
		field("provider") != linearAppProvider &&
		field("provider") != slackAppProvider
}
