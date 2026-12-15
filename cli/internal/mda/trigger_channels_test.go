package mda

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const testTriggerRequirements = `{
	"slack": {
		"name": "slack",
		"provider": "slack",
		"transport": "trigger_server",
		"autoReply": true,
		"requiredPermissions": [],
		"requiredEnv": [],
		"providerConfig": {
			"app": {
				"name": "Support Bot",
				"description": "Answers support questions",
				"backgroundColor": "#a1b2c3"
			},
			"triggerOnAllMessages": false,
			"allowBotTriggers": false
		}
	}
}`

const testDirectSlackManifest = `{
	"provider": "slack",
	"autoReply": true,
	"requiredPermissions": ["app_mentions:read", "chat:write"],
	"requiredEnv": ["SLACK_SIGNING_SECRET", "SLACK_BOT_TOKEN"],
	"providerConfig": {
		"mentionBehavior": "strip",
		"filters": {"allowSharedConversations": false},
		"conversation": {"appMention": "thread", "directMessage": "conversation"}
	}
}`

func triggerRequirements(t *testing.T) ChannelRequirements {
	t.Helper()
	var requirements ChannelRequirements
	if err := json.Unmarshal([]byte(testTriggerRequirements), &requirements); err != nil {
		t.Fatal(err)
	}
	return requirements
}

// triggerManifest is the trigger Slack manifest alone, to file under any key.
func triggerManifest(t *testing.T) map[string]any {
	t.Helper()
	return triggerRequirements(t)["slack"].(map[string]any)
}

func directSlackManifest(t *testing.T, name string) map[string]any {
	t.Helper()
	manifest := decodedJSON(t, testDirectSlackManifest).(map[string]any)
	manifest["name"] = name
	return manifest
}

func triggerProviderConfig(requirements ChannelRequirements) map[string]any {
	return requirements["slack"].(map[string]any)["providerConfig"].(map[string]any)
}

func triggerAppConfig(requirements ChannelRequirements) map[string]any {
	return triggerProviderConfig(requirements)["app"].(map[string]any)
}

func prepareTestTriggerChannel(requirements ChannelRequirements) (*preparedTriggerChannel, error) {
	return prepareTriggerChannel(requirements, ".", TypeScript, "assistant-id")
}

func mustPrepareTriggerChannel(t *testing.T, requirements ChannelRequirements) *preparedTriggerChannel {
	t.Helper()
	prepared, err := prepareTestTriggerChannel(requirements)
	if err != nil || prepared == nil {
		t.Fatalf("prepared = %+v, err = %v", prepared, err)
	}
	return prepared
}

func pngIcon(width, height uint32) []byte {
	icon := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	icon = binary.BigEndian.AppendUint32(icon, width)
	icon = binary.BigEndian.AppendUint32(icon, height)
	return append(icon, make([]byte, 33-len(icon))...)
}

// iconProject is a project root whose channels/ holds files, by their path
// under it.
func iconProject(t *testing.T, files map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "channels"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		path := filepath.Join(root, "channels", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func activeSetupResponse() *ChannelSetupResponse {
	return &ChannelSetupResponse{Status: ChannelSetupActive, ChannelID: strPtr("a6190f67-865d-4705-8171-35c90e64c730")}
}

func authorizationSetupResponse() *ChannelSetupResponse {
	return &ChannelSetupResponse{Status: ChannelSetupAuthorizationRequired, AuthorizationURL: strPtr("https://trigger.example/authorize")}
}

func pendingApprovalSetupResponse() *ChannelSetupResponse {
	return &ChannelSetupResponse{Status: ChannelSetupPendingApproval}
}

func transientSetupFailure() error {
	return &transientSetupError{message: "Channel setup failed (HTTP 503)."}
}

func TestRegisteredStatusNeedsAnActiveChannel(t *testing.T) {
	if status := triggerRegisteredStatus(false, nil); status.state != channelStateNeedsSetup || status.needs != "No Slack app is connected to this Agent Server yet." {
		t.Errorf("unregistered = %+v", status)
	}
	if status := triggerRegisteredStatus(true, strPtr("active")); status != channelReady {
		t.Errorf("active = %+v", status)
	}
	// An older Trigger Server does not report the status.
	if status := triggerRegisteredStatus(true, nil); status != channelReady {
		t.Errorf("unreported = %+v", status)
	}
	if status := triggerRegisteredStatus(true, strPtr("pending_approval")); status != channelNeedsSetup("The Slack channel is registered, but pending approval.") {
		t.Errorf("pending = %+v", status)
	}
	if status := triggerRegisteredStatus(true, strPtr("bad\nstatus")); status != channelNeedsSetup("The Slack channel is registered, but not active.") {
		t.Errorf("unsafe = %+v", status)
	}
}

func TestTriggerChannelStatusReadsTheRegistration(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	for _, tc := range []struct {
		body string
		want channelStatus
	}{
		{`{"channels":[{"provider":"slack","channel_name":"slack","status":"active"}]}`, channelReady},
		{`{"channels":[{"provider":"slack","channel_name":"other","status":"active"},{"provider":"teams","channel_name":"slack"}]}`, channelNeedsSetup("No Slack app is connected to this Agent Server yet.")},
		{`{"channels":[{"provider":"slack","channel_name":"slack","status":"draft"}]}`, channelNeedsSetup("The Slack channel is registered, but draft.")},
	} {
		stub := sequenceStub(t, cannedResponse{200, tc.body})
		status, err := prepared.status(context.Background(), stubClient(t, stub), "deployment-id", fileEnv())
		if err != nil || status != tc.want {
			t.Errorf("%s: status = %+v, err = %v", tc.body, status, err)
		}
	}
	if prepared.kind() != ChannelSlack {
		t.Errorf("kind = %v", prepared.kind())
	}
}

func TestASlackAppAnotherDeploymentUsesMovesOnceConfirmed(t *testing.T) {
	var moves []string
	asked := ""
	term, shown := quietTerminal()
	err := registerTriggerCustomerApp(term, true,
		func(moveFrom string) (*ChannelSetupResponse, error) {
			moves = append(moves, moveFrom)
			if moveFrom == "" {
				return nil, &SlackAppInUse{DeploymentID: testSlackAppHolder}
			}
			return activeSetupResponse(), nil
		},
		func(deploymentID string) (bool, error) {
			asked = deploymentID
			return true, nil
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if asked != testSlackAppHolder || !reflect.DeepEqual(moves, []string{"", testSlackAppHolder}) {
		t.Fatalf("asked = %q, moves = %q", asked, moves)
	}
	if !strings.Contains(shown.String(), "Moved the Slack app from Agent Server "+testSlackAppHolder+".") {
		t.Fatalf("shown = %q", shown.String())
	}
}

func TestADeclinedSlackAppMoveLeavesItWhereItIs(t *testing.T) {
	calls := 0
	term, _ := quietTerminal()
	err := registerTriggerCustomerApp(term, true,
		func(string) (*ChannelSetupResponse, error) {
			calls++
			return nil, &SlackAppInUse{DeploymentID: testSlackAppHolder}
		},
		func(string) (bool, error) { return false, nil },
	)
	if calls != 1 || err == nil || !strings.Contains(err.Error(), "stays connected to Agent Server "+testSlackAppHolder) {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
}

func TestUnattendedDeploysNeverMoveASlackApp(t *testing.T) {
	calls := 0
	term, _ := quietTerminal()
	err := registerTriggerCustomerApp(term, false,
		func(string) (*ChannelSetupResponse, error) {
			calls++
			return nil, &SlackAppInUse{DeploymentID: testSlackAppHolder}
		},
		func(string) (bool, error) {
			t.Fatal("an unattended deploy must not ask")
			return false, nil
		},
	)
	if calls != 1 || err == nil || !strings.Contains(err.Error(), testSlackAppHolder) {
		t.Fatalf("calls = %d, err = %v", calls, err)
	}
}

func TestOtherCustomerAppSetupFailuresAreNotOfferedAMove(t *testing.T) {
	term, _ := quietTerminal()
	err := registerTriggerCustomerApp(term, true,
		func(string) (*ChannelSetupResponse, error) {
			return nil, errors.New("Channel setup failed (HTTP 409): This Slack app is already in use.")
		},
		func(string) (bool, error) {
			t.Fatal("only an app another deployment uses is moved")
			return false, nil
		},
	)
	if err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("err = %v", err)
	}
}

func TestACustomerAppThatDoesNotActivateNamesItsCredentials(t *testing.T) {
	term, _ := quietTerminal()
	err := registerTriggerCustomerApp(term, true,
		func(string) (*ChannelSetupResponse, error) { return pendingApprovalSetupResponse(), nil },
		func(string) (bool, error) { return false, nil },
	)
	if err == nil || err.Error() != "Slack channel setup did not finish with your Slack app. Check its bot token and signing secret, then rerun `mda deploy`." {
		t.Fatalf("err = %v", err)
	}
}

func TestConfirmSlackAppMoveDefaultsToYes(t *testing.T) {
	var shown strings.Builder
	move, err := confirmSlackAppMove(&Terminal{Stdin: strings.NewReader("\n"), Stderr: &shown}, testSlackAppHolder)
	if err != nil || !move {
		t.Fatalf("move = %v, err = %v", move, err)
	}
	if !strings.Contains(shown.String(), "Slack app is connected to Agent Server "+testSlackAppHolder+". Move it to this Agent Server? That Agent Server's Slack channel stops receiving events.") {
		t.Fatalf("shown = %q", shown.String())
	}
	if move, err := confirmSlackAppMove(&Terminal{Stdin: strings.NewReader("n\n"), Stderr: &shown}, testSlackAppHolder); err != nil || move {
		t.Fatalf("move = %v, err = %v", move, err)
	}
}

func TestUnattendedDeploysWithoutAnAppGoOnOnlyForARegisteredChannel(t *testing.T) {
	noApp := func() error { return errors.New(slackAppUnattendedMessage(true)) }
	canCreate := func() error { return nil }
	failed := triggerRegistrationLookup{looked: true, err: errors.New("Channel listing failed (HTTP 503).")}

	if err := triggerPreflightOutcome(triggerRegistrationLookup{looked: true, reusable: true}, noApp); err != nil {
		t.Errorf("registered: %v", err)
	}
	for name, lookup := range map[string]triggerRegistrationLookup{
		"not registered": {looked: true},
		"no deployment":  {},
	} {
		if err := triggerPreflightOutcome(lookup, noApp); err == nil || err.Error() != slackAppUnattendedMessage(true) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// A failed listing names itself, not a missing Slack app.
	err := triggerPreflightOutcome(failed, noApp)
	if err == nil || !strings.Contains(err.Error(), "Channel listing failed (HTTP 503).") || !strings.Contains(err.Error(), "Could not check") {
		t.Errorf("failed listing: %v", err)
	}
	// LangSmith can create the app, so nothing stops the deploy.
	if err := triggerPreflightOutcome(failed, canCreate); err != nil {
		t.Errorf("failed listing, managed app: %v", err)
	}
	if err := triggerPreflightOutcome(triggerRegistrationLookup{looked: true}, canCreate); err != nil {
		t.Errorf("not registered, managed app: %v", err)
	}
}

// triggerPreflightStub answers the channel listing with channels and the
// identity lookup with identity.
func triggerPreflightStub(t *testing.T, channels, identity string) *stubServer {
	t.Helper()
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case pathTriggerChannels:
			return 200, channels
		case pathAuthPublic(false):
			return 200, identity
		case pathTriggerSlackAppManager:
			return 200, `{"authorized":false}`
		}
		return 500, `{"detail":"unexpected request"}`
	})
}

func TestSlackPreflightAllowsServiceKeysOnlyForReadyRegistrationsWithoutAppCredentials(t *testing.T) {
	channel := mustPrepareTriggerChannel(t, triggerRequirements(t))
	const identity = `{"ls_user_id":null,"organization_id":"org-1","tenant_id":"ws-1"}`
	for _, interactive := range []bool{false, true} {
		for _, tc := range []struct {
			status   string
			reusable bool
		}{
			{`"active"`, true},
			{`null`, true},
			{`"draft"`, false},
		} {
			name := fmt.Sprintf("interactive=%v status=%s", interactive, tc.status)
			stub := triggerPreflightStub(t, `{"channels":[{"provider":"slack","channel_name":"slack","status":`+tc.status+`}]}`, identity)
			client := stubClient(t, stub)
			err := channel.preflight(context.Background(), &preflightTarget{client: client, deploymentID: "existing", env: fileEnv(), interactive: interactive})
			if tc.reusable {
				if err != nil {
					t.Errorf("%s: %v", name, err)
				}
			} else if !errors.Is(err, errChannelRequiresUserKey) {
				t.Errorf("%s: err = %v", name, err)
			}
			err = channel.preflight(context.Background(), &preflightTarget{client: client, env: fileEnv(), interactive: interactive})
			if !errors.Is(err, errChannelRequiresUserKey) {
				t.Errorf("%s, new deployment: err = %v", name, err)
			}
			if want := "Setting up a LangSmith-managed Slack app requires a person to authorize it in Slack. Remove the service key from your shell or .env, then rerun this command in a terminal to sign in with your browser. To use your own Slack app instead, set MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET."; err == nil || err.Error() != want {
				t.Errorf("%s, new deployment: err = %v", name, err)
			}
		}
	}
}

func TestSlackPreflightForAPersonDependsOnTheTerminalAndTheManager(t *testing.T) {
	channel := mustPrepareTriggerChannel(t, triggerRequirements(t))
	const person = `{"ls_user_id":"user-1","organization_id":"org-1","tenant_id":"ws-1"}`
	stub := triggerPreflightStub(t, `{"channels":[]}`, person)
	client := stubClient(t, stub)

	if err := channel.preflight(context.Background(), &preflightTarget{client: client, deploymentID: "existing", env: fileEnv(), interactive: true}); err != nil {
		t.Fatalf("in a terminal: %v", err)
	}
	// LangSmith is not authorized in Slack yet, and nobody is there to do it.
	err := channel.preflight(context.Background(), &preflightTarget{client: client, deploymentID: "existing", env: fileEnv()})
	if err == nil || err.Error() != slackAppUnattendedMessage(false) {
		t.Fatalf("unattended: %v", err)
	}
	// The user's own app needs no question, and no request.
	before := len(stub.recorded())
	env := fileEnv(slackBotTokenEnv, "xoxb-token", slackSigningSecretEnv, "signing")
	if err := channel.preflight(context.Background(), &preflightTarget{client: client, deploymentID: "existing", env: env}); err != nil {
		t.Fatalf("env credentials: %v", err)
	}
	if len(stub.recorded()) != before {
		t.Fatalf("env credentials made requests: %+v", stub.recorded()[before:])
	}
	// Half of them is a mistake whatever else is true.
	err = channel.preflight(context.Background(), &preflightTarget{client: client, env: fileEnv(slackBotTokenEnv, "xoxb-token"), interactive: true})
	if err == nil || !strings.Contains(err.Error(), "Set both") {
		t.Fatalf("half the credentials: %v", err)
	}
}

func TestPrepareAcceptsTheTriggerSlackManifest(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	if prepared.name != "slack" || prepared.triggerOnAllMessages || prepared.triggerMode != "" || prepared.allowBotTriggers {
		t.Fatalf("prepared = %+v", prepared)
	}
}

func TestPrepareSendsTriggerModeOnlyWhenItIsSet(t *testing.T) {
	for _, tc := range []struct {
		providerConfig string
		options        string
	}{
		{`{"triggerOnAllMessages":false}`, `{"triggerOnAllMessages":false,"allowBotTriggers":false,"forwardedEvents":[]}`},
		{`{"triggerOnAllMessages":true}`, `{"triggerOnAllMessages":true,"allowBotTriggers":false,"forwardedEvents":[]}`},
		{`{"triggerOnAllMessages":false,"triggerMode":"thread"}`, `{"triggerOnAllMessages":false,"triggerMode":"thread","allowBotTriggers":false,"forwardedEvents":[]}`},
		{`{"triggerOnAllMessages":false,"triggerMode":"mention"}`, `{"triggerOnAllMessages":false,"triggerMode":"mention","allowBotTriggers":false,"forwardedEvents":[]}`},
		{`{"triggerOnAllMessages":true,"forwardedEvents":["message_changed","reaction_added"]}`, `{"triggerOnAllMessages":true,"allowBotTriggers":false,"forwardedEvents":["message_changed","reaction_added"]}`},
		{`{"triggerOnAllMessages":true,"triggerMode":"all"}`, `{"triggerOnAllMessages":true,"allowBotTriggers":false,"forwardedEvents":[]}`},
	} {
		requirements := triggerRequirements(t)
		config := triggerProviderConfig(requirements)
		for key, value := range decodedJSON(t, tc.providerConfig).(map[string]any) {
			config[key] = value
		}
		prepared := mustPrepareTriggerChannel(t, requirements)
		encoded, err := marshalJSON(triggerSlackSetup(prepared).Options)
		if err != nil || string(encoded) != tc.options {
			t.Errorf("%s: options = %s, err = %v", tc.providerConfig, encoded, err)
		}
	}
}

func TestPrepareRejectsALegacyFlagThatConflictsWithTriggerMode(t *testing.T) {
	requirements := triggerRequirements(t)
	triggerProviderConfig(requirements)["triggerOnAllMessages"] = true
	triggerProviderConfig(requirements)["triggerMode"] = "thread"
	_, err := prepareTestTriggerChannel(requirements)
	if err == nil || err.Error() != "Slack channel configuration has a triggerOnAllMessages that conflicts with triggerMode; set only triggerMode." {
		t.Fatalf("err = %v", err)
	}
	_, err = prepareTriggerChannel(requirements, ".", Python, "assistant-id")
	if err == nil || err.Error() != "Slack channel configuration has a trigger_on_all_messages that conflicts with trigger_mode; set only trigger_mode." {
		t.Fatalf("python err = %v", err)
	}

	for _, mode := range []string{"all", "channel"} {
		requirements := triggerRequirements(t)
		triggerProviderConfig(requirements)["triggerMode"] = mode
		if _, err := prepareTestTriggerChannel(requirements); err == nil {
			t.Errorf("triggerMode %q with the flag off prepared", mode)
		}
	}
}

func TestPrepareDefaultsMissingAppMetadataFromTheAssistantID(t *testing.T) {
	requirements := triggerRequirements(t)
	triggerProviderConfig(requirements)["app"] = map[string]any{}
	prepared, err := prepareTriggerChannel(requirements, ".", TypeScript, "abcdefghijklmnopqrstuvwxyzabcdefghij")
	if err != nil {
		t.Fatal(err)
	}
	const expectedName = "abcdefghijklmnopqrstuvwxyzabcdefghi"
	generated, err := generateTriggerIcon(expectedName)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.app.name != expectedName || prepared.app.description != "" || !bytes.Equal(prepared.app.icon, generated.png) || prepared.app.backgroundColor != generated.backgroundColor {
		t.Fatalf("app = %q %q %s", prepared.app.name, prepared.app.description, prepared.app.backgroundColor)
	}
	if name := defaultSlackAppName("support-agent-with-a-very-long-name--and-more"); name != "support-agent-with-a-very-long-name" {
		t.Fatalf("default name = %q", name)
	}
}

func TestPrepareAcceptsACustomIconPath(t *testing.T) {
	icon := pngIcon(512, 512)
	root := iconProject(t, map[string][]byte{"assets/support.png": icon})
	requirements := triggerRequirements(t)
	triggerAppConfig(requirements)["icon"] = "assets/support.png"
	prepared, err := prepareTriggerChannel(requirements, root, TypeScript, "assistant-id")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(prepared.app.icon, icon) || prepared.app.backgroundColor != "#a1b2c3" {
		t.Fatalf("background = %s", prepared.app.backgroundColor)
	}
	// Without an authored color, an authored icon sits on the default one.
	delete(triggerAppConfig(requirements), "backgroundColor")
	prepared, err = prepareTriggerChannel(requirements, root, TypeScript, "assistant-id")
	if err != nil || prepared.app.backgroundColor != defaultSlackBackgroundColor {
		t.Fatalf("prepared = %+v, err = %v", prepared, err)
	}
}

func TestResolveSlackIconWhenIconIsOmitted(t *testing.T) {
	root := t.TempDir()
	generated, err := generateTriggerIcon("Support Bot")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name       string
		configured *string
		want       string
	}{
		{"derives the background", nil, generated.backgroundColor},
		{"keeps an authored background", strPtr("#a1b2c3"), "#a1b2c3"},
		{"keeps an explicit default background", strPtr(defaultSlackBackgroundColor), defaultSlackBackgroundColor},
	} {
		icon, err := resolveSlackIcon(root, "Support Bot", nil, tc.configured)
		if err != nil || !bytes.Equal(icon.image, generated.png) || icon.backgroundColor != tc.want {
			t.Errorf("%s: background = %s, err = %v", tc.name, icon.backgroundColor, err)
		}
		if tc.configured != nil && icon.backgroundColor == generated.backgroundColor {
			t.Errorf("%s: the authored color is the generated one", tc.name)
		}
	}
}

func TestReadSlackIconRejectsAnAbsolutePath(t *testing.T) {
	root := iconProject(t, nil)
	outside := filepath.Join(t.TempDir(), "icon.png")
	if err := os.WriteFile(outside, pngIcon(512, 512), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSlackIcon(root, outside); err == nil || !strings.Contains(err.Error(), "relative to channels/") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSlackIconTakesAnyRelativePathInsideChannels(t *testing.T) {
	png := pngIcon(512, 512)
	root := iconProject(t, map[string][]byte{"assets/icon.png": png})
	// Paths Slack's icon has always accepted, unlike Linear's plain paths.
	for _, icon := range []string{"./assets/icon.png", "assets/./icon.png", "assets//icon.png"} {
		if image, err := readSlackIcon(root, icon); err != nil || !bytes.Equal(image, png) {
			t.Errorf("%s: err = %v", icon, err)
		}
	}
}

func TestReadSlackIconRejectsParentTraversal(t *testing.T) {
	root := iconProject(t, nil)
	if err := os.WriteFile(filepath.Join(root, "outside.png"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readSlackIcon(root, "../outside.png"); err == nil || !strings.Contains(err.Error(), "relative to channels/") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSlackIconRejectsASymlink(t *testing.T) {
	root := iconProject(t, nil)
	outside := filepath.Join(root, "outside.png")
	if err := os.WriteFile(outside, []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "channels", "icon.png")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}
	if _, err := readSlackIcon(root, "icon.png"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSlackIconRejectsADirectory(t *testing.T) {
	root := iconProject(t, map[string][]byte{"assets/icon.png": pngIcon(512, 512)})
	if _, err := readSlackIcon(root, "assets"); err == nil || !strings.Contains(err.Error(), "regular file") {
		t.Fatalf("err = %v", err)
	}
}

func TestPrepareRejectsAJPEGIcon(t *testing.T) {
	root := iconProject(t, map[string][]byte{"icon.jpg": []byte("\xff\xd8\xff")})
	requirements := triggerRequirements(t)
	triggerAppConfig(requirements)["icon"] = "icon.jpg"
	if _, err := prepareTriggerChannel(requirements, root, TypeScript, "assistant-id"); err == nil || !strings.Contains(err.Error(), "valid PNG") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSlackIconRejectsIncorrectDimensions(t *testing.T) {
	root := iconProject(t, map[string][]byte{"icon.png": pngIcon(256, 512)})
	if _, err := readSlackIcon(root, "icon.png"); err == nil || !strings.Contains(err.Error(), "512x512") {
		t.Fatalf("err = %v", err)
	}
}

func TestReadSlackIconRejectsAnOversizedPNG(t *testing.T) {
	icon := append(pngIcon(512, 512), make([]byte, 1_000_001-33)...)
	root := iconProject(t, map[string][]byte{"icon.png": icon})
	if _, err := readSlackIcon(root, "icon.png"); err == nil || !strings.Contains(err.Error(), "1 MB") {
		t.Fatalf("err = %v", err)
	}
	if err := validateSlackIcon(icon); err == nil || err.Error() != "Slack channel icon must be at most 1 MB" {
		t.Fatalf("validate err = %v", err)
	}
}

func TestPrepareIgnoresChannelsTriggerServerDoesNotSetUp(t *testing.T) {
	withoutTransport := triggerManifest(t)
	delete(withoutTransport, "transport")
	direct := triggerManifest(t)
	direct["transport"] = "direct"
	for name, manifest := range map[string]map[string]any{
		"a direct Slack manifest":         directSlackManifest(t, "slack"),
		"Slack without a transport":       withoutTransport,
		"a transport that is not trigger": direct,
	} {
		prepared, err := prepareTestTriggerChannel(ChannelRequirements{"slack": manifest})
		if err != nil || prepared != nil {
			t.Errorf("%s: prepared = %+v, err = %v", name, prepared, err)
		}
	}
	if prepared, err := prepareTestTriggerChannel(ChannelRequirements{}); err != nil || prepared != nil {
		t.Errorf("no channels: prepared = %+v, err = %v", prepared, err)
	}
}

func TestPrepareRejectsAManifestWithoutAValidHeader(t *testing.T) {
	const context = "channel requirements must include valid name, provider, and optional transport"
	nonStringTransport := triggerManifest(t)
	nonStringTransport["transport"] = 42
	withoutName := triggerManifest(t)
	delete(withoutName, "name")
	for name, manifest := range map[string]any{
		"a non-string transport": nonStringTransport,
		"no name":                withoutName,
		"not an object":          "slack",
	} {
		_, err := prepareTestTriggerChannel(ChannelRequirements{"slack": manifest})
		if err == nil || !strings.HasPrefix(err.Error(), context+": ") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestPrepareSelectsTheTriggerManifestAmongOtherChannels(t *testing.T) {
	requirements := triggerRequirements(t)
	requirements["internal"] = directSlackManifest(t, "internal")
	if prepared := mustPrepareTriggerChannel(t, requirements); prepared.name != "slack" {
		t.Fatalf("name = %s", prepared.name)
	}
}

func TestPrepareRejectsATriggerChannelWithANonSlackProvider(t *testing.T) {
	requirements := ChannelRequirements{"teams": decodedJSON(t, `{"name":"teams","provider":"teams","transport":"trigger_server","providerConfig":{"tenantId":"tenant-id"}}`)}
	if _, err := prepareTestTriggerChannel(requirements); err == nil || err.Error() != "Deploy currently supports only Slack channels." {
		t.Fatalf("err = %v", err)
	}
}

func TestPrepareAcceptsATriggerChannelThatLeavesReplyingToTheAgent(t *testing.T) {
	manifest := triggerManifest(t)
	manifest["autoReply"] = false
	if prepared := mustPrepareTriggerChannel(t, ChannelRequirements{"slack": manifest}); prepared.name != "slack" {
		t.Fatalf("name = %s", prepared.name)
	}
}

func TestPrepareRejectsATriggerChannelWithRequiredPermissionsOrEnv(t *testing.T) {
	for _, tc := range []struct {
		field    string
		value    string
		language Language
		want     string
	}{
		{"requiredPermissions", "chat:write", TypeScript, "Slack channel configuration requires requiredPermissions=[]."},
		{"requiredPermissions", "chat:write", Python, "Slack channel configuration requires required_permissions=[]."},
		{"requiredEnv", "SLACK_BOT_TOKEN", TypeScript, "Slack channel configuration requires requiredEnv=[]."},
		{"requiredEnv", "SLACK_BOT_TOKEN", Python, "Slack channel configuration requires required_env=[]."},
	} {
		manifest := triggerManifest(t)
		manifest[tc.field] = []any{tc.value}
		_, err := prepareTriggerChannel(ChannelRequirements{"slack": manifest}, ".", tc.language, "assistant-id")
		if err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v", tc.field, err)
		}
	}
}

func TestPrepareRejectsAnInvalidSlackManifest(t *testing.T) {
	const context = "Slack channel configuration is invalid.: "
	for name, change := range map[string]func(manifest map[string]any){
		"an unknown field":                 func(manifest map[string]any) { manifest["extra"] = true },
		"an unknown provider config field": func(manifest map[string]any) { manifest["providerConfig"].(map[string]any)["extra"] = true },
		"an unknown app field": func(manifest map[string]any) {
			manifest["providerConfig"].(map[string]any)["app"].(map[string]any)["extra"] = true
		},
		"no autoReply":            func(manifest map[string]any) { delete(manifest, "autoReply") },
		"no requiredPermissions":  func(manifest map[string]any) { delete(manifest, "requiredPermissions") },
		"no providerConfig":       func(manifest map[string]any) { delete(manifest, "providerConfig") },
		"no app":                  func(manifest map[string]any) { delete(manifest["providerConfig"].(map[string]any), "app") },
		"no allowBotTriggers":     func(manifest map[string]any) { delete(manifest["providerConfig"].(map[string]any), "allowBotTriggers") },
		"a non-boolean autoReply": func(manifest map[string]any) { manifest["autoReply"] = "yes" },
	} {
		manifest := triggerManifest(t)
		change(manifest)
		_, err := prepareTestTriggerChannel(ChannelRequirements{"slack": manifest})
		if err == nil || !strings.HasPrefix(err.Error(), context) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	// Read by the connection checks, so setup lets it through.
	manifest := triggerManifest(t)
	manifest["agentConnections"] = map[string]any{"github": map[string]any{}}
	mustPrepareTriggerChannel(t, ChannelRequirements{"slack": manifest})
}

func TestPrepareAcceptsANoncanonicalChannelName(t *testing.T) {
	manifest := triggerManifest(t)
	manifest["name"] = "support"
	if prepared := mustPrepareTriggerChannel(t, ChannelRequirements{"support": manifest}); prepared.name != "support" {
		t.Fatalf("name = %s", prepared.name)
	}
}

func TestPrepareRejectsAChannelNameThatDiffersFromItsMapKey(t *testing.T) {
	manifest := triggerManifest(t)
	manifest["name"] = "support"
	if _, err := prepareTestTriggerChannel(ChannelRequirements{"help": manifest}); err == nil || err.Error() != "Channel name must match its manifest key." {
		t.Fatalf("err = %v", err)
	}
}

func TestPrepareRejectsMultipleTriggerChannels(t *testing.T) {
	support := triggerManifest(t)
	support["name"] = "support"
	requirements := triggerRequirements(t)
	requirements["support"] = support
	if _, err := prepareTestTriggerChannel(requirements); err == nil || err.Error() != "Deploy currently supports one channel per agent." {
		t.Fatalf("err = %v", err)
	}
}

func TestSetupRequestMatchesTheTriggerServerContract(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	request, err := buildTriggerSetupRequest(prepared, "https://agent.example/base", "deployment-id", "assistant-id")
	if err != nil {
		t.Fatal(err)
	}
	image := request.Slack.App.Image
	request.Slack.App.Image = "<embedded png>"
	encoded, err := marshalJSON(request)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"provider":"slack","target":{"deployment_id":"deployment-id","endpoint_url":"https://agent.example/base/v1/channels/slack/events","channel_name":"slack","agent_id":"assistant-id"},` +
		`"slack":{"app":{"name":"Support Bot","description":"Answers support questions","image":"<embedded png>","background_color":"#a1b2c3"},` +
		`"options":{"triggerOnAllMessages":false,"allowBotTriggers":false,"forwardedEvents":[]}}}`
	if string(encoded) != want {
		t.Fatalf("request = %s", encoded)
	}
	if !strings.HasPrefix(image, "data:image/png;base64,") {
		t.Fatalf("image = %.40s", image)
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(image, "data:image/png;base64,"))
	if err != nil || !bytes.Equal(decoded, prepared.app.icon) {
		t.Fatalf("image does not decode to the icon: %v", err)
	}
}

func TestTriggerChannelArtifactDescribesTheSetup(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	prepared.app.icon = []byte("custom-icon")
	artifact, err := triggerChannelArtifact(prepared)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := serdeJSONCompact(artifact)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"provider":"slack","name":"slack","slack":{"app":{"name":"Support Bot","description":"Answers support questions","image":"data:image/png;base64,Y3VzdG9tLWljb24=","background_color":"#a1b2c3"},` +
		`"options":{"triggerOnAllMessages":false,"allowBotTriggers":false,"forwardedEvents":[]}}}`
	if encoded != want {
		t.Fatalf("artifact = %s", encoded)
	}
}

func TestSetupRequestEmbedsThePreparedCustomIcon(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	prepared.app.icon = []byte("custom-icon")
	request, err := buildTriggerSetupRequest(prepared, "https://agent.example", "deployment-id", "assistant-id")
	if err != nil || request.Slack.App.Image != "data:image/png;base64,Y3VzdG9tLWljb24=" {
		t.Fatalf("image = %v, err = %v", request, err)
	}
}

func TestSetupRequestDerivesTheIconAndBackgroundFromTheAppName(t *testing.T) {
	requestFor := func(name string) SlackChannelApp {
		requirements := triggerRequirements(t)
		delete(triggerAppConfig(requirements), "backgroundColor")
		triggerAppConfig(requirements)["name"] = name
		request, err := buildTriggerSetupRequest(mustPrepareTriggerChannel(t, requirements), "https://agent.example", "deployment-id", "assistant-id")
		if err != nil {
			t.Fatal(err)
		}
		return request.Slack.App
	}
	support, billing := requestFor("Support Bot"), requestFor("Billing Bot")
	if support.Image == billing.Image && support.BackgroundColor == billing.BackgroundColor {
		t.Fatal("both apps got the same icon and background")
	}
}

func TestSetupRequestTargetsTheDeclaredChannelName(t *testing.T) {
	manifest := triggerManifest(t)
	manifest["name"] = "support"
	prepared := mustPrepareTriggerChannel(t, ChannelRequirements{"support": manifest})
	for _, agentServerURL := range []string{"https://agent.example", "https://agent.example/", "https://AGENT.example:443"} {
		request, err := buildTriggerSetupRequest(prepared, agentServerURL, "deployment-id", "assistant-id")
		if err != nil || request.Target.EndpointURL != "https://agent.example/v1/channels/support/events" {
			t.Errorf("%s: request = %v, err = %v", agentServerURL, request, err)
		}
	}
	if _, err := buildTriggerSetupRequest(prepared, "http://agent.example", "deployment-id", "assistant-id"); err == nil {
		t.Error("an http Agent Server URL built a request")
	}
}

func TestActiveResponseNeedsAChannelUUID(t *testing.T) {
	state, err := classifyTriggerSetupResponse(activeSetupResponse())
	if err != nil || !state.active() {
		t.Fatalf("state = %+v, err = %v", state, err)
	}
	for name, response := range map[string]*ChannelSetupResponse{
		"a non-UUID channel ID": {Status: ChannelSetupActive, ChannelID: strPtr("channel-id")},
		"no channel ID":         {Status: ChannelSetupActive},
		"a blank channel ID":    {Status: ChannelSetupActive, ChannelID: strPtr("   ")},
		"a non-UUID source registration ID": {Status: ChannelSetupActive, ChannelID: strPtr("a6190f67-865d-4705-8171-35c90e64c730"),
			SourceRegistrationID: strPtr("registration")},
		"a non-UUID channel ID while pending": {Status: ChannelSetupPendingApproval, ChannelID: strPtr("channel-id")},
	} {
		if _, err := classifyTriggerSetupResponse(response); err == nil || err.Error() != "Channel setup returned an invalid response." {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestAuthorizationResponseClassifiesAValidHTTPSURL(t *testing.T) {
	state, err := classifyTriggerSetupResponse(&ChannelSetupResponse{
		Status:           ChannelSetupAuthorizationRequired,
		AuthorizationURL: strPtr("https://trigger.example/authorize?state=resume-setup"),
	})
	want := &requiredAction{kind: requiredActionAuthorize, message: "Slack channel setup requires authorization.", url: "https://trigger.example/authorize?state=resume-setup"}
	if err != nil || !reflect.DeepEqual(state.action, want) {
		t.Fatalf("state = %+v, err = %v", state.action, err)
	}
}

func TestPendingApprovalOmitsAnUnsafeURL(t *testing.T) {
	state, err := classifyTriggerSetupResponse(&ChannelSetupResponse{
		Status:           ChannelSetupPendingApproval,
		AuthorizationURL: strPtr("http://unsafe.example/approve"),
	})
	want := &requiredAction{kind: requiredActionApprove, message: "Slack channel setup is pending workspace approval."}
	if err != nil || !reflect.DeepEqual(state.action, want) {
		t.Fatalf("state = %+v, err = %v", state.action, err)
	}
}

func TestAuthorizationResponseRejectsAnUnsafeURL(t *testing.T) {
	for _, unsafe := range []string{
		"http://unsafe.example/authorize",
		"https://user@unsafe.example/authorize",
		"https://user:pass@unsafe.example/authorize",
		"https://unsafe.example/authorize#fragment",
		"https://unsafe.example/authorize\x1b[2J",
		"https:///authorize",
		"not a url",
	} {
		_, err := classifyTriggerSetupResponse(&ChannelSetupResponse{Status: ChannelSetupAuthorizationRequired, AuthorizationURL: &unsafe})
		if err == nil || err.Error() != "Slack channel setup requires authorization. Authorize the Slack app, then rerun `mda deploy`." {
			t.Errorf("%q: err = %v", unsafe, err)
		}
	}
}

func TestPendingApprovalIncludesASafeTriggerMessage(t *testing.T) {
	state, err := classifyTriggerSetupResponse(&ChannelSetupResponse{
		Status:  ChannelSetupPendingApproval,
		Message: strPtr("Reconnect the existing Slack installation."),
	})
	want := &requiredAction{kind: requiredActionApprove, message: "Slack channel setup is pending workspace approval. Reconnect the existing Slack installation."}
	if err != nil || !reflect.DeepEqual(state.action, want) {
		t.Fatalf("state = %+v, err = %v", state.action, err)
	}
	for name, message := range map[string]string{
		"control characters": "Reconnect\x1b[2J",
		"too long":           strings.Repeat("x", 257),
		"blank":              "   ",
	} {
		state, err := classifyTriggerSetupResponse(&ChannelSetupResponse{Status: ChannelSetupPendingApproval, Message: &message})
		if err != nil || state.action.message != "Slack channel setup is pending workspace approval." {
			t.Errorf("%s: state = %+v, err = %v", name, state.action, err)
		}
	}
}

// registerWith runs runTriggerRegistration over responses, recording each
// setup call, shown action and wait. interruptAt is the wait that gets
// Ctrl-C; 0 for none.
func registerWith(t *testing.T, responses []*ChannelSetupResponse, interruptAt int) (error, []string) {
	t.Helper()
	var log []string
	waits := 0
	err := runTriggerRegistration(
		func() (*ChannelSetupResponse, error) {
			log = append(log, "setup")
			if len(responses) == 0 {
				t.Fatal("unexpected setup call")
			}
			response := responses[0]
			responses = responses[1:]
			return response, nil
		},
		func(action *requiredAction) error {
			log = append(log, "show "+action.heading())
			return nil
		},
		func(duration time.Duration) waitTick {
			if duration != triggerActionPollInterval {
				t.Fatalf("waited %s", duration)
			}
			waits++
			log = append(log, "wait")
			if waits == interruptAt {
				return waitInterrupted
			}
			return waitElapsed
		},
	)
	return err, log
}

type setupAnswer struct {
	response *ChannelSetupResponse
	err      error
}

// registerAnswers runs runTriggerRegistration over answers and counts the
// actions shown.
func registerAnswers(t *testing.T, answers ...setupAnswer) (error, int) {
	t.Helper()
	shows := 0
	err := runTriggerRegistration(
		func() (*ChannelSetupResponse, error) {
			if len(answers) == 0 {
				t.Fatal("unexpected setup call")
			}
			answer := answers[0]
			answers = answers[1:]
			return answer.response, answer.err
		},
		func(*requiredAction) error {
			shows++
			return nil
		},
		func(time.Duration) waitTick { return waitElapsed },
	)
	return err, shows
}

func TestRegistrationKeepsWaitingThroughAFailedRequestOnceTheLinkIsShown(t *testing.T) {
	refused := errors.New("Channel setup failed (HTTP 400).")
	err, shows := registerAnswers(t,
		setupAnswer{response: authorizationSetupResponse()},
		setupAnswer{err: transientSetupFailure()},
		setupAnswer{response: activeSetupResponse()},
	)
	if err != nil || shows != 1 {
		t.Fatalf("err = %v, shows = %d", err, shows)
	}

	// Before anything is shown, and for any other error, it ends.
	for _, first := range []error{transientSetupFailure(), refused} {
		if err, _ := registerAnswers(t, setupAnswer{err: first}); !errors.Is(err, first) {
			t.Errorf("first answer %v: err = %v", first, err)
		}
	}
	err, _ = registerAnswers(t, setupAnswer{response: authorizationSetupResponse()}, setupAnswer{err: refused})
	if err == nil || !strings.Contains(err.Error(), "HTTP 400") {
		t.Fatalf("err = %v", err)
	}
}

func TestRegistrationShowsTheLinkAndPollsUntilActive(t *testing.T) {
	err, log := registerWith(t, []*ChannelSetupResponse{authorizationSetupResponse(), authorizationSetupResponse(), activeSetupResponse()}, 0)
	want := []string{"setup", "show Connect Slack", "wait", "setup", "wait", "setup"}
	if err != nil || !reflect.DeepEqual(log, want) {
		t.Fatalf("err = %v, log = %q", err, log)
	}
}

func TestRegistrationShowsEachNewStepOnce(t *testing.T) {
	err, log := registerWith(t, []*ChannelSetupResponse{
		authorizationSetupResponse(), pendingApprovalSetupResponse(), pendingApprovalSetupResponse(), activeSetupResponse(),
	}, 0)
	want := []string{"setup", "show Connect Slack", "wait", "setup", "show Approve Slack", "wait", "setup", "wait", "setup"}
	if err != nil || !reflect.DeepEqual(log, want) {
		t.Fatalf("err = %v, log = %q", err, log)
	}
}

func TestRegistrationStopsWaitingOnCtrlC(t *testing.T) {
	err, log := registerWith(t, []*ChannelSetupResponse{authorizationSetupResponse(), authorizationSetupResponse()}, 2)
	want := []string{"setup", "show Connect Slack", "wait", "setup", "wait"}
	if !IsCancellation(err) || !reflect.DeepEqual(log, want) {
		t.Fatalf("err = %v, log = %q", err, log)
	}
}

func TestRegistrationGivesUpAfterAnHourWithGuidance(t *testing.T) {
	polls := int(triggerActionWaitLimit / triggerActionPollInterval)
	responses := make([]*ChannelSetupResponse, polls+1)
	for index := range responses {
		responses[index] = authorizationSetupResponse()
	}
	err, log := registerWith(t, responses, 0)
	if err == nil || err.Error() != "Stopped waiting for Slack after an hour. Slack channel setup requires authorization. Authorize the Slack app at https://trigger.example/authorize, then rerun `mda deploy`." {
		t.Fatalf("err = %v", err)
	}
	counts := map[string]int{}
	for _, entry := range log {
		counts[strings.Fields(entry)[0]]++
	}
	if counts["setup"] != polls+1 || counts["wait"] != polls || counts["show"] != 1 {
		t.Fatalf("counts = %v", counts)
	}
}

func TestRegistrationPropagatesAFailedSetupCallWithoutWaiting(t *testing.T) {
	waits := 0
	err := runTriggerRegistration(
		func() (*ChannelSetupResponse, error) { return nil, errors.New("Channel setup request failed.") },
		func(*requiredAction) error { return nil },
		func(time.Duration) waitTick {
			waits++
			return waitElapsed
		},
	)
	if err == nil || err.Error() != "Channel setup request failed." || waits != 0 {
		t.Fatalf("err = %v, waits = %d", err, waits)
	}
}

func TestRequiredActionsHavePresentationValues(t *testing.T) {
	authorize := &requiredAction{kind: requiredActionAuthorize, message: "Slack channel setup requires authorization.", url: "https://trigger.example/authorize?state=resume-setup"}
	if authorize.heading() != "Connect Slack" || authorize.instruction() != "Authorize LangSmith to set up your Slack app." {
		t.Errorf("authorize = %q, %q", authorize.heading(), authorize.instruction())
	}
	if got := authorize.retryGuidance(); got != "Slack channel setup requires authorization. Authorize the Slack app at https://trigger.example/authorize?state=resume-setup, then rerun `mda deploy`." {
		t.Errorf("authorize guidance = %q", got)
	}
	approve := &requiredAction{kind: requiredActionApprove, message: "Slack channel setup is pending workspace approval."}
	if approve.heading() != "Approve Slack" || approve.instruction() != "Install the Slack app. A workspace admin may need to approve it first." {
		t.Errorf("approve = %q, %q", approve.heading(), approve.instruction())
	}
	if got := approve.retryGuidance(); got != "Slack channel setup is pending workspace approval. Approve the Slack app, then rerun `mda deploy`." {
		t.Errorf("approve guidance = %q", got)
	}
}

func TestShowTriggerActionSaysWhatToDoWithTheLink(t *testing.T) {
	authorize := &requiredAction{kind: requiredActionAuthorize, url: "https://trigger.example/authorize"}
	approve := &requiredAction{kind: requiredActionApprove}
	for _, tc := range []struct {
		name        string
		action      *requiredAction
		interactive bool
		want        string
		opens       string
	}{
		{"a link in a terminal", authorize, true,
			"Connect Slack\nAuthorize LangSmith to set up your Slack app. If your browser does not open, visit:\nhttps://trigger.example/authorize\nSetup continues here once Slack reports it. Press Ctrl-C to skip.",
			"https://trigger.example/authorize"},
		{"a link without a terminal", authorize, false,
			"Connect Slack\nAuthorize LangSmith to set up your Slack app. Open this link in a browser signed in to Slack. Deploy waits up to an hour for it to finish.\nhttps://trigger.example/authorize", ""},
		{"an approval in a terminal", approve, true,
			"Approve Slack\nWaiting for a Slack workspace admin to approve the Slack app. Press Ctrl-C to skip.", ""},
		{"an approval without a terminal", approve, false,
			"Approve Slack\nWaiting for a Slack workspace admin to approve the Slack app. Deploy waits up to an hour for it.", ""},
	} {
		var shown, expected strings.Builder
		opened := ""
		term := &Terminal{Stderr: &shown, OpenBrowser: func(url string) { opened = url }}
		if err := showTriggerAction(term, tc.action, tc.interactive); err != nil {
			t.Fatal(err)
		}
		logStepText(&expected, tc.want)
		if shown.String() != expected.String() || opened != tc.opens {
			t.Errorf("%s: shown = %q, opened = %q", tc.name, shown.String(), opened)
		}
	}
}

// triggerSetupStub lists channels and answers each setup request with the
// next of setups.
func triggerSetupStub(t *testing.T, channels cannedResponse, setups ...cannedResponse) *stubServer {
	t.Helper()
	next := 0
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Method == "GET" && r.Path == pathTriggerChannels:
			return channels.status, channels.body
		case r.Method == "POST" && r.Path == pathTriggerChannels && next < len(setups):
			next++
			return setups[next-1].status, setups[next-1].body
		}
		return 500, `{"detail":"unexpected request"}`
	})
}

func triggerSetupTarget(t *testing.T, stub *stubServer, env Env) (*setupTarget, *bytes.Buffer) {
	t.Helper()
	term, shown := quietTerminal()
	return &setupTarget{
		client:         stubClient(t, stub),
		agentServerURL: "https://agent.example",
		deploymentID:   "deployment-id",
		assistantID:    "assistant-id",
		projectRoot:    t.TempDir(),
		env:            env,
		term:           term,
	}, shown
}

func TestSetUpRegistersTheUsersOwnAppFromTheEnv(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	stub := triggerSetupStub(t, cannedResponse{200, `{"channels":[]}`}, cannedResponse{200, testActiveSetupResponse})
	target, shown := triggerSetupTarget(t, stub, fileEnv(slackBotTokenEnv, "xoxb-token", slackSigningSecretEnv, "signing"))

	if err := prepared.setUp(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	if len(requests) != 2 || requests[0].Method != "GET" || requests[0].Query != "deployment_id=deployment-id" || requests[1].Method != "POST" {
		t.Fatalf("requests = %+v", requests)
	}
	var sent ChannelSetupRequest
	if err := decodeStrictJSON([]byte(requests[1].Body), &sent); err != nil {
		t.Fatal(err)
	}
	if sent.Target.EndpointURL != "https://agent.example/v1/channels/slack/events" || sent.Target.AgentID != "assistant-id" ||
		sent.Slack.CustomerApp == nil || sent.Slack.CustomerApp.BotToken != "xoxb-token" || sent.Slack.CustomerApp.SigningSecret != "signing" || sent.Slack.CustomerApp.MoveFromDeployment != "" {
		t.Fatalf("sent = %v, target = %+v", sent, sent.Target)
	}
	if !strings.Contains(shown.String(), triggerChannelReady) || strings.Contains(shown.String(), "xoxb-token") {
		t.Fatalf("shown = %q", shown.String())
	}
}

func TestSetUpKeepsARegisteredChannelsApp(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	stub := triggerSetupStub(t, cannedResponse{200, `{"channels":[{"provider":"slack","channel_name":"slack","status":"active"}]}`}, cannedResponse{200, testActiveSetupResponse})
	target, shown := triggerSetupTarget(t, stub, fileEnv())

	if err := prepared.setUp(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	if len(requests) != 2 || strings.Contains(requests[1].Body, "customer_app") {
		t.Fatalf("requests = %+v", requests)
	}
	if !strings.Contains(shown.String(), triggerChannelReady) {
		t.Fatalf("shown = %q", shown.String())
	}
}

func TestSetUpWithoutATerminalEndsOnAFailedSetup(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	stub := triggerSetupStub(t, cannedResponse{200, `{"channels":[{"provider":"slack","channel_name":"slack"}]}`}, cannedResponse{503, `{"detail":"Slack is busy"}`})
	target, shown := triggerSetupTarget(t, stub, fileEnv())

	err := prepared.setUp(context.Background(), target)
	if err == nil || err.Error() != "Channel setup failed (HTTP 503): Slack is busy." || !isTransientSetupError(err) {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(shown.String(), triggerChannelReady) {
		t.Fatalf("shown = %q", shown.String())
	}
}

func TestSetUpWithoutATerminalNamesAFailedLookupWhenNoAppCanBeCreated(t *testing.T) {
	prepared := mustPrepareTriggerChannel(t, triggerRequirements(t))
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case pathAuthPublic(false):
			return 200, `{"ls_user_id":"user-1","organization_id":"org-1","tenant_id":"ws-1"}`
		case pathTriggerSlackAppManager:
			return 200, `{"authorized":false}`
		}
		return 503, `{}`
	})
	target, _ := triggerSetupTarget(t, stub, fileEnv())

	err := prepared.setUp(context.Background(), target)
	if err == nil || err.Error() != "Could not check whether this agent's Slack channel is already set up (Channel listing failed (HTTP 503).). Rerun `mda deploy` to try again, or set MDA_SLACK_BOT_TOKEN and MDA_SLACK_SIGNING_SECRET to your app's bot token and signing secret." {
		t.Fatalf("err = %v", err)
	}
	for _, request := range stub.recorded() {
		if request.Method == "POST" {
			t.Fatalf("setup was requested: %+v", request)
		}
	}
}
