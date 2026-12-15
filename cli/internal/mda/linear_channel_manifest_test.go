package mda

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// linearTestProviderConfig is the providerConfig channels.linear(...) emits
// with sessions on or off and no handlers of its own.
func linearTestProviderConfig(sessions bool) map[string]any {
	if !sessions {
		return map[string]any{
			"events":               []any{},
			"sessions":             false,
			"webhookResourceTypes": []any{"OAuthAuthorization"},
			"scopes":               []any{"read", "write"},
			"allowedScopes":        []any{"read", "write", "customer:read", "customer:write", "initiative:read", "initiative:write"},
		}
	}
	return map[string]any{
		"events":               []any{"AgentSessionEvent.created", "AgentSessionEvent.prompted"},
		"sessions":             true,
		"webhookResourceTypes": []any{"AgentSessionEvent", "OAuthAuthorization", "PermissionChange"},
		"scopes":               []any{"read", "write", "app:mentionable", "app:assignable"},
		"allowedScopes": []any{
			"read", "write", "app:mentionable", "app:assignable",
			"customer:read", "customer:write", "initiative:read", "initiative:write",
		},
	}
}

func linearTestManifest(sessions bool) map[string]any {
	return map[string]any{
		"name":                "linear",
		"provider":            "linear",
		"autoReply":           true,
		"eventsPath":          "/channels/linear/events",
		"requiredPermissions": []any{},
		"requiredEnv":         []any{},
		"providerConfig":      linearTestProviderConfig(sessions),
	}
}

func linearProviderConfigOf(manifest map[string]any) map[string]any {
	return manifest["providerConfig"].(map[string]any)
}

func mustPrepareLinearChannel(t *testing.T, manifest map[string]any, assistantID string) *linearChannel {
	t.Helper()
	channel, err := prepareLinearChannel(ChannelRequirements{"linear": manifest}, assistantID, ".", nil)
	if err != nil || channel == nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
	return channel
}

func TestLinearUsesTheAppSetupTheRuntimeEmits(t *testing.T) {
	channel := mustPrepareLinearChannel(t, linearTestManifest(true), "triage-agent")
	want := linearChannel{
		name:           "linear",
		eventsPath:     "/channels/linear/events",
		handled:        []string{"AgentSessionEvent.created", "AgentSessionEvent.prompted"},
		sessions:       true,
		resourceTypes:  []string{"AgentSessionEvent", "OAuthAuthorization", "PermissionChange"},
		scopes:         []string{"read", "write", "app:mentionable", "app:assignable"},
		allowedScopes:  channel.allowedScopes,
		appName:        "triage-agent",
		appDescription: linearDefaultAppDescription,
		transport:      linearTransportWebhook,
	}
	if !reflect.DeepEqual(*channel, want) {
		t.Fatalf("channel = %+v", channel)
	}
	if !slices.Contains(channel.allowedScopes, "initiative:write") {
		t.Fatalf("allowed scopes = %v", channel.allowedScopes)
	}

	manifest := linearTestManifest(false)
	linearProviderConfigOf(manifest)["app"] = map[string]any{"name": "Triage Bot", "description": "Triages new issues."}
	branded := mustPrepareLinearChannel(t, manifest, "a")
	if branded.sessions || branded.appName != "Triage Bot" || branded.appDescription != "Triages new issues." {
		t.Fatalf("branded = %+v", branded)
	}
	// Linear refuses app names that are too short or mention Linear.
	if got := mustPrepareLinearChannel(t, linearTestManifest(false), "a").appName; got != "Deep Agent" {
		t.Fatalf("app name = %q", got)
	}
	if got := mustPrepareLinearChannel(t, linearTestManifest(false), "my-LINEAR-agent").appName; got != "Deep Agent" {
		t.Fatalf("app name = %q", got)
	}
}

func TestLinearReadsTheTransportTheChannelOptsInTo(t *testing.T) {
	transport := func(value any) linearTransport {
		manifest := linearTestManifest(true)
		if value != nil {
			linearProviderConfigOf(manifest)["transport"] = value
		}
		return mustPrepareLinearChannel(t, manifest, "a").transport
	}
	if got := transport(nil); got != linearTransportWebhook {
		t.Fatalf("no transport = %v", got)
	}
	if got := transport("webhook"); got != linearTransportWebhook {
		t.Fatalf("webhook = %v", got)
	}
	if got := transport("channel_service"); got != linearTransportChannelService {
		t.Fatalf("channel_service = %v", got)
	}
}

func TestLinearServesAnIconFileInsideChannels(t *testing.T) {
	// Like the Slack channel's icon, a path relative to channels/.
	project := t.TempDir()
	channels := filepath.Join(project, "channels")
	write := func(path string, content []byte) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	png := []byte("\x89PNG\r\n\x1a\nrest")
	write(filepath.Join(channels, "assets", "icon.png"), png)
	write(filepath.Join(project, "top.png"), png)
	write(filepath.Join(channels, "fake.png"), []byte("<svg/>"))
	write(filepath.Join(channels, "big.jpg"), bytes.Repeat([]byte{0xff}, linearIconMaxBytes+1))
	// On disk, but in a folder the build leaves out.
	write(filepath.Join(channels, "build", "icon.png"), png)
	// What loading the project carries into the build: regular files outside
	// ignored folders.
	built := []string{
		filepath.Join("channels", "assets", "icon.png"),
		filepath.Join("channels", "fake.png"),
		filepath.Join("channels", "big.jpg"),
		"top.png",
	}
	withIcon := func(app map[string]any) (*linearChannel, error) {
		manifest := linearTestManifest(false)
		linearProviderConfigOf(manifest)["app"] = app
		return prepareLinearChannel(ChannelRequirements{"linear": manifest}, "a", project, built)
	}

	channel, err := withIcon(map[string]any{"icon": " assets/icon.png "})
	if err != nil || channel.appIcon != "assets/icon.png" {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
	for _, icon := range []string{
		"missing.png",
		// At the project's root, not under channels/.
		"top.png",
		"fake.png",
		"big.jpg",
		"../icon.png",
		"/etc/icon.png",
		"./assets/icon.png",
		"assets//icon.png",
		`assets\icon.png`,
		"icon.svg",
	} {
		if _, err := withIcon(map[string]any{"icon": icon}); err == nil {
			t.Errorf("%s: no error", icon)
		}
	}
	// The deployment serves the icon from the build, so one the build doesn't
	// carry fails here rather than as a broken link in Linear.
	if _, err := withIcon(map[string]any{"icon": "build/icon.png"}); err == nil || !strings.Contains(err.Error(), "isn't part of the build") {
		t.Fatalf("err = %v", err)
	}
	// A link is refused, whether it leads out of channels/ or not.
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Symlink(filepath.Join(channels, "assets", "icon.png"), filepath.Join(channels, "alias.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := withIcon(map[string]any{"icon": "alias.png"}); err == nil || !strings.Contains(err.Error(), "isn't part of the build") {
		t.Fatalf("err = %v", err)
	}
	outside := t.TempDir()
	write(filepath.Join(outside, "icon.png"), []byte("\x89PNG\r\n\x1a\n"))
	if err := os.Symlink(filepath.Join(outside, "icon.png"), filepath.Join(channels, "linked.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := withIcon(map[string]any{"icon": "linked.png"}); err == nil {
		t.Fatal("linked.png: no error")
	}
}

func TestLinearRejectsWhatSetupCannotHonor(t *testing.T) {
	prepare := func(requirements ChannelRequirements) (*linearChannel, error) {
		return prepareLinearChannel(requirements, "a", ".", nil)
	}
	unknown := linearTestManifest(true)
	// Like Slack's and GitHub's, the app takes no icon URL.
	linearProviderConfigOf(unknown)["app"] = map[string]any{"iconUrl": "https://acme.dev/icon.png"}
	if _, err := prepare(ChannelRequirements{"linear": unknown}); err == nil {
		t.Fatal("iconUrl: no error")
	}
	transport := linearTestManifest(true)
	transport["transport"] = "trigger_server"
	if _, err := prepare(ChannelRequirements{"linear": transport}); err == nil {
		t.Fatal("manifest transport: no error")
	}
	unknownTransport := linearTestManifest(true)
	linearProviderConfigOf(unknownTransport)["transport"] = "trigger_server"
	if _, err := prepare(ChannelRequirements{"linear": unknownTransport}); err == nil || !strings.Contains(err.Error(), "expected `webhook` or `channel_service`") {
		t.Fatalf("err = %v", err)
	}
	// The runtime always emits what the app needs.
	incomplete := linearTestManifest(true)
	delete(linearProviderConfigOf(incomplete), "scopes")
	if _, err := prepare(ChannelRequirements{"linear": incomplete}); err == nil || !strings.Contains(err.Error(), "missing field `scopes`") {
		t.Fatalf("err = %v", err)
	}

	two := ChannelRequirements{"a": linearTestManifest(true), "b": linearTestManifest(true)}
	if _, err := prepare(two); err == nil {
		t.Fatal("two channels: no error")
	}
	if channel, err := prepare(ChannelRequirements{}); err != nil || channel != nil {
		t.Fatalf("channel = %+v, err = %v", channel, err)
	}
}
