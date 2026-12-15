package mda

// Ports the unit tests of crates/mda/src/channel/mod.rs.

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// channelProject is a temp project holding only the named agent file.
func channelProject(t *testing.T, agentFile, source string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, agentFile), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func pythonChannelProject(t *testing.T) string {
	t.Helper()
	return channelProject(t, "agent.py", "agent = define_deep_agent(name=\"support-agent\")\n")
}

// initChannelAndRead scaffolds kind with its defaults and returns the created
// path and what was written there.
func initChannelAndRead(t *testing.T, root string, kind ChannelKind) (string, string) {
	t.Helper()
	created, err := InitChannelFile(root, DefaultInitChannel(kind))
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(filepath.Join(root, created))
	if err != nil {
		t.Fatal(err)
	}
	return created, string(contents)
}

func TestChannelCommandsMatchTheCLINames(t *testing.T) {
	if len(ChannelKindNames) != len(ChannelKinds) {
		t.Fatalf("names = %v, kinds = %v", ChannelKindNames, ChannelKinds)
	}
	for index, kind := range ChannelKinds {
		if name := ChannelKindNames[index]; kind.Command() != name {
			t.Errorf("command = %q, name = %q", kind.Command(), name)
		}
		parsed, err := ParseChannelKind(kind.Command())
		if err != nil || parsed != kind {
			t.Errorf("ParseChannelKind(%q) = %v, %v", kind.Command(), parsed, err)
		}
	}
	_, err := ParseChannelKind("discord")
	if err == nil || err.Error() != "invalid value 'discord' for '[CHANNEL]' [possible values: slack, github, linear]" {
		t.Errorf("err = %v", err)
	}
}

// What managed_deepagents exports, so a scaffold can't import a name the
// package renamed.
func TestChannelPythonTemplatesImportOnlyWhatThePackageExports(t *testing.T) {
	path := filepath.Join("..", "..", "..", "..", "managed-deepagents", "packages", "pypi", "src", "managed_deepagents", "__init__.py")
	source, err := os.ReadFile(path)
	if err != nil {
		t.Skipf("the managed_deepagents package is not next to the Go module: %v", err)
	}
	_, exports, found := strings.Cut(string(source), "__all__ = [")
	if !found {
		t.Fatal("the package does not list its exports")
	}
	for _, template := range []string{githubPythonTemplate} {
		var imports string
		imported := false
		for _, line := range strings.Split(template, "\n") {
			if imports, imported = strings.CutPrefix(line, "from managed_deepagents import "); imported {
				break
			}
		}
		if !imported {
			t.Fatal("the template does not import from managed_deepagents")
		}
		for _, name := range strings.Split(imports, ",") {
			name = strings.TrimSpace(name)
			if !strings.Contains(exports, `"`+name+`"`) {
				t.Errorf("%s is not exported by managed_deepagents", name)
			}
		}
	}
}

func TestInitSlackCreatesPythonChannel(t *testing.T) {
	created, contents := initChannelAndRead(t, pythonChannelProject(t), ChannelSlack)

	if created != filepath.FromSlash("channels/slack.py") {
		t.Errorf("created = %q", created)
	}
	if want := "from managed_deepagents import channels\n\nchannel = channels.slack()\n"; contents != want {
		t.Errorf("contents = %q, want %q", contents, want)
	}
}

func TestInitSlackCreatesTypescriptChannel(t *testing.T) {
	root := channelProject(t, "agent.ts", "export const agent = defineDeepAgent({ name: \"research-agent\" });\n")

	created, contents := initChannelAndRead(t, root, ChannelSlack)

	if created != filepath.FromSlash("channels/slack.ts") {
		t.Errorf("created = %q", created)
	}
	if want := "import { channels } from \"managed-deepagents\";\n\nexport const channel = channels.slack({});\n"; contents != want {
		t.Errorf("contents = %q, want %q", contents, want)
	}
}

func TestSlackAppNamesFollowTheSDKRules(t *testing.T) {
	for _, valid := range []string{"yoda -slack", "support.bot_2", strings.Repeat("a", 35)} {
		if !IsValidSlackAppName(valid) {
			t.Errorf("%q was rejected", valid)
		}
	}
	for _, invalid := range []string{"", "yoda (slack)", " yoda", "yoda-", strings.Repeat("a", 36), "café"} {
		if IsValidSlackAppName(invalid) {
			t.Errorf("%q was accepted", invalid)
		}
	}
}

func TestSlackOptionsRenderOnlyWhatIsSet(t *testing.T) {
	allow := true
	options := InitSlackChannelOptions{Name: "yoda (slack)", TriggerMode: SlackTriggerAll, AllowBotTriggers: &allow}

	wantTypeScript := "import { channels } from \"managed-deepagents\";\n\n" +
		"export const channel = channels.slack({\n" +
		"  name: \"yoda (slack)\",\n" +
		"  triggerMode: \"all\",\n" +
		"  allowBotTriggers: true,\n" +
		"});\n"
	if got := slackTypeScript(options); got != wantTypeScript {
		t.Errorf("typescript = %q, want %q", got, wantTypeScript)
	}
	wantPython := "from managed_deepagents import channels\n\n" +
		"channel = channels.slack(\n" +
		"    name=\"yoda (slack)\",\n" +
		"    trigger_mode=\"all\",\n" +
		"    allow_bot_triggers=True,\n" +
		")\n"
	if got := slackPython(options); got != wantPython {
		t.Errorf("python = %q, want %q", got, wantPython)
	}
	nameOnly := InitSlackChannelOptions{Name: `say "hi"`}
	if got := slackPython(nameOnly); !strings.Contains(got, "channels.slack(\n    name=\"say \\\"hi\\\"\",\n)") {
		t.Errorf("python = %q", got)
	}
}

func TestInitGitHubCreatesTypescriptChannel(t *testing.T) {
	root := channelProject(t, "agent.ts", "export const agent = defineDeepAgent({ name: \"triage-agent\" });\n")

	created, contents := initChannelAndRead(t, root, ChannelGitHub)

	if created != filepath.FromSlash("channels/github.ts") {
		t.Errorf("created = %q", created)
	}
	if contents != githubTypeScriptTemplate {
		t.Errorf("contents = %q", contents)
	}
	for _, want := range []string{
		"export const channel = channels.github({",
		"\"issues.opened\": (event) =>",
		"${event.payload.issue.title}\\n",
	} {
		if !strings.Contains(contents, want) {
			t.Errorf("contents lack %q:\n%s", want, contents)
		}
	}
}

func TestInitGitHubCreatesPythonChannel(t *testing.T) {
	root := channelProject(t, "agent.py", "agent = define_deep_agent(name=\"triage-agent\")\n")

	created, contents := initChannelAndRead(t, root, ChannelGitHub)

	if created != filepath.FromSlash("channels/github.py") {
		t.Errorf("created = %q", created)
	}
	if contents != githubPythonTemplate {
		t.Errorf("contents = %q", contents)
	}
	if want := "channel = channels.github(on_event={\"issues.opened\": on_issue_opened})"; !strings.Contains(contents, want) {
		t.Errorf("contents lack %q:\n%s", want, contents)
	}
}

func TestChannelInitSummaryUsesGitHubCopy(t *testing.T) {
	summary := initSummary(ChannelGitHub, "channels/github.ts")

	if summary.title != "GitHub channel added" || summary.nextStep != "The next deploy sets up a GitHub App for your agent." {
		t.Errorf("summary = %+v", summary)
	}
}

func TestOnlyGitHubAndLinearChannelsAreExperimental(t *testing.T) {
	var warnings []string
	for _, kind := range ChannelKinds {
		warning, ok := kind.ExperimentalWarning()
		if ok != (warning != "") {
			t.Errorf("%s: warning = %q, ok = %v", kind.Command(), warning, ok)
		}
		warnings = append(warnings, warning)
	}
	want := []string{
		"",
		"The GitHub channel is experimental and may change in a minor release.",
		"The Linear channel is experimental and may change in a minor release.",
	}
	if !reflect.DeepEqual(warnings, want) {
		t.Errorf("warnings = %q, want %q", warnings, want)
	}
}

func TestChannelInitSummaryUsesStandardSlackCopy(t *testing.T) {
	summary := initSummary(ChannelSlack, "channels/slack.py")

	want := channelInitSummary{
		title:    "Slack channel added",
		path:     "channels/slack.py",
		nextStep: "Your agent will be added to Slack on the next deploy.",
	}
	if summary != want {
		t.Errorf("summary = %+v, want %+v", summary, want)
	}
}

func TestInitSlackChannelRequiresAnInitializedProject(t *testing.T) {
	_, err := InitChannelFile(t.TempDir(), DefaultInitChannel(ChannelSlack))

	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Errorf("err = %v", err)
	}
}

func TestInitSlackPreservesExistingChannel(t *testing.T) {
	root := pythonChannelProject(t)
	if err := os.Mkdir(filepath.Join(root, "channels"), 0o755); err != nil {
		t.Fatal(err)
	}
	existing := filepath.Join(root, "channels", "slack.py")
	if err := os.WriteFile(existing, []byte("keep me\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := InitChannelFile(root, DefaultInitChannel(ChannelSlack))

	// The error names the file with forward slashes on every host.
	if err == nil || err.Error() != "channels/slack.py already exists" {
		t.Errorf("err = %v", err)
	}
	contents, readErr := os.ReadFile(existing)
	if readErr != nil || string(contents) != "keep me\n" {
		t.Errorf("contents = %q, err = %v", contents, readErr)
	}
}

func TestInitSlackRejectsChannelsSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating a symlink needs a privilege on Windows")
	}
	root := pythonChannelProject(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "channels")); err != nil {
		t.Fatal(err)
	}

	_, err := InitChannelFile(root, DefaultInitChannel(ChannelSlack))

	if err == nil || err.Error() != "refusing unsafe channels directory" {
		t.Errorf("err = %v", err)
	}
	if _, statErr := os.Stat(filepath.Join(outside, "slack.py")); !os.IsNotExist(statErr) {
		t.Errorf("the channel was written through the symlink: %v", statErr)
	}
}
