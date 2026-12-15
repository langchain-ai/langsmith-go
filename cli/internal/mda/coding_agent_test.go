package mda

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func inertInstallerAction() installerAction {
	return installerAction{run: &commandPlan{program: "not-run"}}
}

// installFlowCalls counts what an install flow did.
type installFlowCalls struct {
	runner, resolver, launcher int
	launched                   string
}

// runCountedInstallFlow runs the install flow with a runner that returns
// runnerErr and a resolver that finds resolved ("" for nothing).
func runCountedInstallFlow(choice *installChoice, action installerAction, runnerErr error, resolved string) (installFlowOutcome, installFlowCalls, error) {
	var calls installFlowCalls
	outcome, err := runInstallFlow(
		choice,
		action,
		func(commandPlan) error {
			calls.runner++
			return runnerErr
		},
		func() (string, bool) {
			calls.resolver++
			return resolved, resolved != ""
		},
		func(executable string) error {
			calls.launcher++
			calls.launched = executable
			return nil
		},
	)
	return outcome, calls, err
}

func installChoicePtr(choice installChoice) *installChoice { return &choice }

func TestCodingAgentDeepAgentsCodeIsFirst(t *testing.T) {
	if codingAgents[0] != codingAgentDeepAgentsCode {
		t.Fatalf("first agent = %v", codingAgents[0])
	}
}

func TestCodingAgentAllowlistUsesTheSupportedDisplayOrder(t *testing.T) {
	var commands []string
	for _, agent := range codingAgents {
		commands = append(commands, agent.command())
	}
	want := []string{"dcode", "claude", "codex", "cursor-agent", "droid", "gemini", "opencode", "pi"}
	if !reflect.DeepEqual(commands, want) {
		t.Fatalf("commands = %v, want %v", commands, want)
	}
}

func TestCodingAgentOptionsWithoutPathOnlyIncludeUnavailableDeepAgentsCode(t *testing.T) {
	want := []agentOption{{agent: codingAgentDeepAgentsCode, installed: false}}
	if got := agentOptionsIn(nil); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentOptionLabelsDoNotDependOnAvailability(t *testing.T) {
	for _, test := range []struct {
		option agentOption
		want   string
	}{
		{agentOption{agent: codingAgentDeepAgentsCode, installed: false}, "Deep Agents Code"},
		{agentOption{agent: codingAgentDeepAgentsCode, installed: true}, "Deep Agents Code"},
		{agentOption{agent: codingAgentClaude, installed: false}, "Claude Code"},
	} {
		if got := test.option.label(); got != test.want {
			t.Errorf("label(%v) = %q, want %q", test.option, got, test.want)
		}
	}
}

func TestCodingAgentOptionsRejectEmptyPath(t *testing.T) {
	want := []agentOption{{agent: codingAgentDeepAgentsCode, installed: false}}
	if got := agentOptionsIn(strPtr("")); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentOptionsRejectRelativePathEntries(t *testing.T) {
	want := []agentOption{{agent: codingAgentDeepAgentsCode, installed: false}}
	if got := agentOptionsIn(strPtr("relative/bin")); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestHandoffChoicesPutRawPromptAfterAgentsAndBeforeExit(t *testing.T) {
	dcode := agentOption{agent: codingAgentDeepAgentsCode, installed: true}
	want := []handoffChoice{
		{kind: handoffChoiceAgent, option: dcode},
		{kind: handoffChoiceViewRawPrompt},
		{kind: handoffChoiceExit},
	}
	if got := handoffChoices([]agentOption{dcode}); !reflect.DeepEqual(got, want) {
		t.Fatalf("choices = %v, want %v", got, want)
	}
}

func TestHandoffRawPromptChoiceUsesALiteralLabel(t *testing.T) {
	if got := (handoffChoice{kind: handoffChoiceViewRawPrompt}).label(); got != "View raw prompt" {
		t.Fatalf("label = %q", got)
	}
	if got := (handoffChoice{kind: handoffChoiceExit}).label(); got != "Exit" {
		t.Fatalf("label = %q", got)
	}
}

func TestHandoffUsesTheSharedHeading(t *testing.T) {
	if handoffHeading != "Handoff to a coding agent" {
		t.Fatalf("heading = %q", handoffHeading)
	}
}

func TestHandoffRawPromptOutputEndsWithOneNewline(t *testing.T) {
	for _, prompt := range []string{"Use `code` literally.", "Use `code` literally.\n"} {
		var output bytes.Buffer
		if err := writeRawPrompt(&output, prompt); err != nil {
			t.Fatal(err)
		}
		if got := output.String(); got != "Use `code` literally.\n" {
			t.Errorf("writeRawPrompt(%q) wrote %q", prompt, got)
		}
	}
}

func TestHandoffInstallRestartNoteContinuesInTheScaffoldedProject(t *testing.T) {
	prompt := "Build this project with the user."
	title, body := installedNeedsRestartNote("/tmp/my-agent", prompt)

	if title != "Deep Agents Code installed" {
		t.Fatalf("title = %q", title)
	}
	for _, expected := range []string{"/tmp/my-agent", "`dcode`", prompt} {
		if !strings.Contains(body, expected) {
			t.Errorf("missing %q from %s", expected, body)
		}
	}
	if strings.Contains(body, "mda init") {
		t.Error(body)
	}
	want := "Restart your shell, then continue in the project directory:\n\n/tmp/my-agent\n\n" +
		"Run `dcode`. When it opens, paste these instructions:\n\nBuild this project with the user."
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}

func TestCodingAgentPromptArgumentsMatchEachAgentsInteractiveMode(t *testing.T) {
	prompt := "Build this agent.\nKeep the prompt literal & safe."
	for _, test := range []struct {
		agent codingAgent
		want  []string
	}{
		{codingAgentDeepAgentsCode, []string{"-m", prompt}},
		{codingAgentClaude, []string{prompt}},
		{codingAgentCodex, []string{prompt}},
		{codingAgentCursor, []string{prompt}},
		{codingAgentDroid, []string{prompt}},
		{codingAgentGemini, []string{"-i", prompt}},
		{codingAgentOpenCode, []string{"--prompt", prompt}},
		{codingAgentPi, []string{prompt}},
	} {
		if got := promptArgs(test.agent, prompt); !reflect.DeepEqual(got, test.want) {
			t.Errorf("promptArgs(%s) = %q, want %q", test.agent.label(), got, test.want)
		}
	}
}

func TestCodingAgentDeepAgentsCodePromptUsesMessageArgumentWithoutAShell(t *testing.T) {
	if got := promptArgs(codingAgentDeepAgentsCode, "Build it"); !reflect.DeepEqual(got, []string{"-m", "Build it"}) {
		t.Fatalf("args = %q", got)
	}
}

func TestCodingAgentUnixInstallerUsesTheFixedOfficialCommand(t *testing.T) {
	want := installerAction{run: &commandPlan{
		program: "/bin/sh",
		args:    []string{"-c", "curl -LsSf https://langch.in/dcode | bash"},
	}}
	if got := deepAgentsCodeInstallerAction(false); !reflect.DeepEqual(got, want) {
		t.Fatalf("action = %+v, want %+v", got, want)
	}
}

func TestCodingAgentInstallChoicesPutInstallBeforeGoBack(t *testing.T) {
	var items [][2]string
	for _, choice := range deepAgentsCodeInstallChoices {
		items = append(items, [2]string{choice.label(), choice.hint()})
	}
	want := [][2]string{{"Install", "Esc to cancel"}, {"Go back", ""}}
	if !reflect.DeepEqual(items, want) {
		t.Fatalf("items = %q, want %q", items, want)
	}
}

func TestCodingAgentInterruptedInstallChoiceReturnsToTheAgentSelector(t *testing.T) {
	choice, err := normalizeInstallChoice(installChoiceInstall, errCancelled)
	if err != nil || choice != nil {
		t.Fatalf("choice = %v, err = %v", choice, err)
	}
}

func TestCodingAgentNonInterruptedInstallChoiceErrorIsPreserved(t *testing.T) {
	other := errors.New("terminal unavailable")
	if _, err := normalizeInstallChoice(installChoiceInstall, other); !errors.Is(err, other) {
		t.Fatalf("err = %v", err)
	}
}

func TestCodingAgentNativeWindowsInstallRequiresWSLWithoutAShellPlan(t *testing.T) {
	want := installerAction{guidance: "Deep Agents Code requires WSL on Windows. Run the install command above inside WSL."}
	if got := deepAgentsCodeInstallerAction(true); !reflect.DeepEqual(got, want) {
		t.Fatalf("action = %+v, want %+v", got, want)
	}
}

func TestCodingAgentInstallFlowInterruptionReturnsToSelectorWithoutSideEffects(t *testing.T) {
	outcome, calls, err := runCountedInstallFlow(nil, inertInstallerAction(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if outcome.kind != installFlowReturnToSelector || calls != (installFlowCalls{}) {
		t.Fatalf("outcome = %+v, calls = %+v", outcome, calls)
	}
}

func TestCodingAgentInstallFlowGoBackReturnsToSelectorWithoutSideEffects(t *testing.T) {
	outcome, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceGoBack), inertInstallerAction(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if outcome.kind != installFlowReturnToSelector || calls != (installFlowCalls{}) {
		t.Fatalf("outcome = %+v, calls = %+v", outcome, calls)
	}
}

func TestCodingAgentInstallFlowConfirmationCallsRunnerOnce(t *testing.T) {
	_, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceInstall), inertInstallerAction(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if calls.runner != 1 {
		t.Fatalf("runner calls = %d", calls.runner)
	}
}

func TestCodingAgentInstallFlowRunnerErrorSkipsResolveAndLaunch(t *testing.T) {
	_, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceInstall), inertInstallerAction(), errors.New("installer failed"), "")
	if err == nil || err.Error() != "installer failed" {
		t.Fatalf("err = %v", err)
	}
	if calls != (installFlowCalls{runner: 1}) {
		t.Fatalf("calls = %+v", calls)
	}
}

func TestCodingAgentInstallFlowSuccessWithResolvedDcodeLaunchesOnce(t *testing.T) {
	outcome, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceInstall), inertInstallerAction(), nil, "/resolved/dcode")
	if err != nil {
		t.Fatal(err)
	}
	want := installFlowCalls{runner: 1, resolver: 1, launcher: 1, launched: "/resolved/dcode"}
	if outcome.kind != installFlowStarted || calls != want {
		t.Fatalf("outcome = %+v, calls = %+v", outcome, calls)
	}
}

func TestCodingAgentInstallFlowSuccessWithoutResolvedDcodeNeedsRestart(t *testing.T) {
	outcome, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceInstall), inertInstallerAction(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if outcome.kind != installFlowInstalledNeedsRestart || calls != (installFlowCalls{runner: 1, resolver: 1}) {
		t.Fatalf("outcome = %+v, calls = %+v", outcome, calls)
	}
}

func TestCodingAgentInstallFlowWindowsGuidanceSkipsRunnerAndShell(t *testing.T) {
	outcome, calls, err := runCountedInstallFlow(installChoicePtr(installChoiceInstall), deepAgentsCodeInstallerAction(true), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	want := installFlowOutcome{
		kind:     installFlowRequiresWSL,
		guidance: "Deep Agents Code requires WSL on Windows. Run the install command above inside WSL.",
	}
	if outcome != want || calls != (installFlowCalls{}) {
		t.Fatalf("outcome = %+v, calls = %+v", outcome, calls)
	}
}

func TestCodingAgentDirectSpawnPlanPassesThePromptWithoutAShell(t *testing.T) {
	prompt := "line one\nline two (literal) & safe"
	executable := "/usr/local/bin/codex"

	plan, err := planSpawn(codingAgentCodex, executable, prompt, false)
	if err != nil {
		t.Fatal(err)
	}
	want := spawnPlan{
		command:      commandPlan{program: executable, args: []string{prompt}},
		promptSeeded: true,
	}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan = %+v, want %+v", plan, want)
	}
}

func TestCodingAgentDeepAgentsCodeWindowsCommandShimRequiresWSL(t *testing.T) {
	_, err := planSpawn(codingAgentDeepAgentsCode, `C:\Tools\dcode.cmd`, "literal prompt & safe", true)
	if err == nil || err.Error() != "Deep Agents Code requires WSL on Windows" {
		t.Fatalf("err = %v", err)
	}
}

func TestCodingAgentWindowsCommandShimNeverReceivesThePrompt(t *testing.T) {
	prompt := "line one\nline two (literal) & safe"

	plan, err := planSpawn(codingAgentClaude, `C:\Tools\claude.CMD`, prompt, true)
	if err != nil {
		t.Fatal(err)
	}
	want := spawnPlan{command: commandPlan{
		program: "cmd.exe",
		args:    []string{"/D", "/S", "/C", `"C:\Tools\claude.CMD"`},
	}}
	if !reflect.DeepEqual(plan, want) {
		t.Fatalf("plan = %+v, want %+v", plan, want)
	}
}

func TestCodingAgentExecutableNamesFollowPathExtOnNativeWindows(t *testing.T) {
	for _, test := range []struct {
		name          string
		nativeWindows bool
		pathExt       *string
		want          []string
	}{
		{"elsewhere the command itself", false, strPtr(".CMD"), []string{"claude"}},
		{"the default extensions without PATHEXT", true, nil, []string{"claude.COM", "claude.EXE", "claude.BAT", "claude.CMD"}},
		{"the default extensions for an empty PATHEXT", true, strPtr(";"), []string{"claude.COM", "claude.EXE", "claude.BAT", "claude.CMD"}},
		{"PATHEXT in its order", true, strPtr(".CMD;;.EXE"), []string{"claude.CMD", "claude.EXE"}},
	} {
		if got := executableNames("claude", test.nativeWindows, test.pathExt); !reflect.DeepEqual(got, test.want) {
			t.Errorf("%s: names = %q, want %q", test.name, got, test.want)
		}
	}
}

func TestHandoffRequiresATerminalOnBothStreams(t *testing.T) {
	const message = "coding-agent handoff requires a terminal; omit `-i` to disable it"
	for _, term := range []*Terminal{
		nil,
		{},
		{StdinIsTerminal: true},
		{StderrIsTerminal: true},
	} {
		if HasTerminal(term) {
			t.Errorf("HasTerminal(%+v) = true", term)
		}
		if err := RequireTerminal(term); err == nil || err.Error() != message {
			t.Errorf("RequireTerminal(%+v) = %v", term, err)
		}
	}
	both := &Terminal{StdinIsTerminal: true, StderrIsTerminal: true}
	if !HasTerminal(both) {
		t.Error("HasTerminal = false with both terminals")
	}
	if err := RequireTerminal(both); err != nil {
		t.Errorf("RequireTerminal = %v", err)
	}
}
