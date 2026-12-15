package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func TestMDAChannelsInitWritesTheChannelAndRefusesToReplaceIt(t *testing.T) {
	backend := newMDADeleteBackend(t)
	dir := mdaDeleteSetup(t, backend)

	stdout, stderr, err := runMDAConnections(t, "", "mda", "channels", "init", "slack")
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, want := range []string{
		"Slack channel added",
		filepath.FromSlash("channels/slack.ts"),
		"Your agent will be added to Slack on the next deploy.",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "experimental") {
		t.Errorf("Slack was called experimental:\n%s", stderr)
	}
	channel := filepath.Join(dir, "channels", "slack.ts")
	contents, err := os.ReadFile(channel)
	if err != nil {
		t.Fatal(err)
	}
	if want := "import { channels } from \"managed-deepagents\";\n\nexport const channel = channels.slack({});\n"; string(contents) != want {
		t.Errorf("contents = %q, want %q", contents, want)
	}

	// A channel that is already there is left as it is.
	if err := os.WriteFile(channel, []byte("keep me\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stderr, err = runMDAConnections(t, "", "mda", "channels", "init", "slack")
	if err == nil || err.Error() != "channels/slack.ts already exists" {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if strings.Contains(stderr, "Slack channel added") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if contents, err := os.ReadFile(channel); err != nil || string(contents) != "keep me\n" {
		t.Errorf("contents = %q, err = %v", contents, err)
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}

func TestMDAChannelsInitWorksThroughTheChannelAlias(t *testing.T) {
	backend := newMDADeleteBackend(t)
	dir := mdaDeleteSetup(t, backend)

	stdout, stderr, err := runMDAConnections(t, "", "mda", "channel", "init", "github")
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	for _, want := range []string{
		"GitHub channel added",
		filepath.FromSlash("channels/github.ts"),
		"The next deploy sets up a GitHub App for your agent.",
		"The GitHub channel is experimental and may change in a minor release.",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	contents, err := os.ReadFile(filepath.Join(dir, "channels", "github.ts"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "export const channel = channels.github({") {
		t.Errorf("contents:\n%s", contents)
	}
}

func TestMDAChannelsInitNeedsAProject(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	empty := t.TempDir()
	t.Chdir(empty)

	_, stderr, err := runMDAConnections(t, "", "mda", "channels", "init", "linear")
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if _, statErr := os.Stat(filepath.Join(empty, "channels")); !os.IsNotExist(statErr) {
		t.Errorf("a channels directory was left behind: %v", statErr)
	}
}

func TestMDAChannelsSetupRejectsBadArgumentsBeforeAnyRequest(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"unknown channel", []string{"discord"}, "invalid value 'discord' for '[CHANNEL]' [possible values: slack, github, linear]"},
		{"empty name", []string{"--name", ""}, "invalid value '' for '--name <NAME>': name must contain at least one ASCII letter or digit"},
		{"empty name through the short flag", []string{"-n", ""}, "invalid value '' for '--name <NAME>'"},
		{"unknown agent environment", []string{"--agent-environment", "qa"}, "qa"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := newMDADeleteBackend(t)
			mdaDeleteSetup(t, backend)
			stdout, stderr, err := runMDAConnections(t, "", append([]string{"mda", "channels", "setup", "--host-url", backend.URL}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q\nstderr:\n%s", err, tc.want, stderr)
			}
			if code := exitcode.For(err); code != exitcode.Input {
				t.Errorf("exit code = %d, want %d", code, exitcode.Input)
			}
			if stdout != "" {
				t.Errorf("stdout = %q", stdout)
			}
			if writes := backend.writes(); len(writes) != 0 {
				t.Errorf("writes: %v", writes)
			}
		})
	}
}

func TestMDAChannelsSetupTakesAtMostOneChannel(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	if _, _, err := runMDAConnections(t, "", "mda", "channels", "setup", "slack", "github"); err == nil {
		t.Fatal("two channels were accepted")
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}
