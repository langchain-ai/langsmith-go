//go:build unix

package mda

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// writeFakeExecutable writes a file named name in dir with the given mode.
func writeFakeExecutable(t *testing.T, dir, name, content string, mode os.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
	return path
}

func interruptForTest(requested bool) *Interrupt {
	ctx, cancel := context.WithCancel(context.Background())
	if requested {
		cancel()
	}
	return procutil.InterruptFrom(ctx, cancel)
}

func TestCodingAgentOptionsIncludeOnlyExecutableAllowlistedFiles(t *testing.T) {
	root := t.TempDir()
	writeFakeExecutable(t, root, "dcode", "#!/bin/sh\n", 0o755)
	writeFakeExecutable(t, root, "claude", "#!/bin/sh\n", 0o755)
	writeFakeExecutable(t, root, "codex", "#!/bin/sh\n", 0o644)
	writeFakeExecutable(t, root, "other-agent", "#!/bin/sh\n", 0o755)

	want := []agentOption{
		{agent: codingAgentDeepAgentsCode, installed: true},
		{agent: codingAgentClaude, installed: true},
	}
	if got := agentOptionsIn(&root); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentOptionsSkipEmptyPathEntries(t *testing.T) {
	root := t.TempDir()
	writeFakeExecutable(t, root, "claude", "#!/bin/sh\n", 0o755)
	path := string(os.PathListSeparator) + root

	want := []agentOption{
		{agent: codingAgentDeepAgentsCode, installed: false},
		{agent: codingAgentClaude, installed: true},
	}
	if got := agentOptionsIn(&path); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentResolvesToTheFileBehindASymlink(t *testing.T) {
	root := t.TempDir()
	real := writeFakeExecutable(t, t.TempDir(), "claude-real", "#!/bin/sh\n", 0o755)
	if err := os.Symlink(real, filepath.Join(root, "claude")); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}

	got, ok := resolveAgentIn(codingAgentClaude, &root)
	if !ok || got != want {
		t.Fatalf("resolved = %q, %v; want %q", got, ok, want)
	}
}

func TestCodingAgentNativeWindowsDiscoveryTreatsDcodeCommandShimAsUnavailable(t *testing.T) {
	root := t.TempDir()
	writeFakeExecutable(t, root, "dcode.CMD", "not executed", 0o755)

	want := []agentOption{{agent: codingAgentDeepAgentsCode, installed: false}}
	if got := agentOptionsInForPlatform(&root, true, strPtr(".CMD")); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentNativeWindowsDiscoveryFindsDcodeExecutableAfterCommandShim(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"dcode.CMD", "dcode.EXE"} {
		writeFakeExecutable(t, root, name, "not executed", 0o755)
	}

	want := []agentOption{{agent: codingAgentDeepAgentsCode, installed: true}}
	if got := agentOptionsInForPlatform(&root, true, strPtr(".CMD;.EXE")); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentNativeWindowsDiscoveryKeepsOtherAgentCommandShims(t *testing.T) {
	root := t.TempDir()
	writeFakeExecutable(t, root, "claude.CMD", "not executed", 0o755)

	want := []agentOption{
		{agent: codingAgentDeepAgentsCode, installed: false},
		{agent: codingAgentClaude, installed: true},
	}
	if got := agentOptionsInForPlatform(&root, true, strPtr(".CMD")); !reflect.DeepEqual(got, want) {
		t.Fatalf("options = %v, want %v", got, want)
	}
}

func TestCodingAgentRunInstallerReportsNonzeroExitWithoutAShell(t *testing.T) {
	err := runInstaller(commandPlan{program: "/usr/bin/false"})
	if err == nil || err.Error() != "Deep Agents Code installer exited unsuccessfully (exit status: 1)" {
		t.Fatalf("err = %v", err)
	}
}

func TestCodingAgentRunInstallerReportsAnInstallerThatCannotStart(t *testing.T) {
	err := runInstaller(commandPlan{program: filepath.Join(t.TempDir(), "missing")})
	if err == nil || !strings.HasPrefix(err.Error(), "failed to start the Deep Agents Code installer: ") {
		t.Fatalf("err = %v", err)
	}
}

func TestCodingAgentStartsInsideTheProjectDirectory(t *testing.T) {
	root := t.TempDir()
	project := filepath.Join(root, "my-agent")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	executable := writeFakeExecutable(t, root, "record-working-directory", "#!/bin/sh\npwd -P > \"$1\"\n", 0o755)
	recorded := filepath.Join(root, "working-directory")

	var stderr bytes.Buffer
	if err := spawnCodingAgentAt(context.Background(), &stderr, codingAgentCodex, executable, project, recorded); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(recorded)
	if err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(project)
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(got)) != want {
		t.Fatalf("working directory = %q, want %q", got, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestCodingAgentErrorWithoutAnInterruptStaysAFailure(t *testing.T) {
	child := exec.Command("false")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}

	err := waitForCodingAgent(child, codingAgentCodex, ".", interruptForTest(false))
	if err == nil || err.Error() != "Codex exited unsuccessfully in ." {
		t.Fatalf("err = %v", err)
	}
}

// An agent that exits nonzero after the interrupt exited because of it, so
// quitting the agent with Ctrl-C is not reported as an agent failure.
func TestCodingAgentErrorAfterAnInterruptSucceeds(t *testing.T) {
	child := exec.Command("sh", "-c", "sleep 0.1; exit 1")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}

	if err := waitForCodingAgent(child, codingAgentCodex, ".", interruptForTest(true)); err != nil {
		t.Fatal(err)
	}
}

// handoffFixture is a handoff on a PATH holding only fake agents, with an
// installer that is counted instead of run.
type handoffFixture struct {
	bin, project string
	installs     int
	// afterInstall runs when the fake installer does.
	afterInstall func()
	installErr   error
	stdout       bytes.Buffer
	stderr       bytes.Buffer
}

func newHandoffFixture(t *testing.T) *handoffFixture {
	t.Helper()
	root := t.TempDir()
	fixture := &handoffFixture{bin: filepath.Join(root, "bin"), project: filepath.Join(root, "project")}
	for _, dir := range []string{fixture.bin, fixture.project} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return fixture
}

// recordingAgent installs a fake agent that writes its arguments, one per
// line after its working directory, to the returned file.
func (f *handoffFixture) recordingAgent(t *testing.T, command string, exitCode string) string {
	t.Helper()
	record := filepath.Join(filepath.Dir(f.bin), command+".record")
	script := "#!/bin/sh\n{ pwd -P; for arg in \"$@\"; do printf '%s\\n' \"$arg\"; done; } > '" + record + "'\nexit " + exitCode + "\n"
	writeFakeExecutable(t, f.bin, command, script, 0o755)
	return record
}

func (f *handoffFixture) offer(answers, prompt string) (HandoffOutcome, error) {
	term := &Terminal{Stdin: strings.NewReader(answers), Stderr: &f.stderr, StdinIsTerminal: true, StderrIsTerminal: true}
	platform := handoffPlatform{
		path:      func() *string { return &f.bin },
		installer: installerAction{run: &commandPlan{program: "not-run"}},
		runInstaller: func(commandPlan) error {
			f.installs++
			if f.afterInstall != nil {
				f.afterInstall()
			}
			return f.installErr
		},
	}
	return offerHandoff(context.Background(), term, &f.stdout, f.project, prompt, platform)
}

func TestHandoffOffersDeepAgentsCodeThenInstalledAgentsThenRawPromptAndExit(t *testing.T) {
	fixture := newHandoffFixture(t)
	fixture.recordingAgent(t, "claude", "0")
	fixture.recordingAgent(t, "pi", "0")

	outcome, err := fixture.offer("5\n", "Build it.")
	if err != nil || outcome != HandoffCancelled {
		t.Fatalf("outcome = %v, err = %v", outcome, err)
	}
	want := "Handoff to a coding agent\n" +
		"  1. Deep Agents Code\n" +
		"  2. Claude Code\n" +
		"  3. Pi\n" +
		"  4. View raw prompt\n" +
		"  5. Exit\n" +
		"Choose 1-5 [1]: "
	if got := fixture.stderr.String(); got != want {
		t.Fatalf("stderr = %q, want %q", got, want)
	}
}

func TestHandoffOutcomes(t *testing.T) {
	t.Run("the raw prompt goes to stdout", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		outcome, err := fixture.offer("2\n", "Use `code` literally.")
		if err != nil || outcome != HandoffPromptShown {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		if got := fixture.stdout.String(); got != "Use `code` literally.\n" {
			t.Fatalf("stdout = %q", got)
		}
	})

	t.Run("exit cancels", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		outcome, err := fixture.offer("3\n", "Build it.")
		if err != nil || outcome != HandoffCancelled {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		if fixture.stdout.Len() != 0 {
			t.Fatalf("stdout = %q", fixture.stdout.String())
		}
	})

	t.Run("a closed prompt cancels", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		outcome, err := fixture.offer("", "Build it.")
		if err != nil || outcome != HandoffCancelled {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
	})

	t.Run("an installed agent starts in the project with the prompt", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		record := fixture.recordingAgent(t, "gemini", "0")
		outcome, err := fixture.offer("2\n", "Build it.")
		if err != nil || outcome != HandoffStarted {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		project, err := filepath.EvalSymlinks(fixture.project)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		if want := project + "\n-i\nBuild it.\n"; string(got) != want {
			t.Fatalf("agent saw %q, want %q", got, want)
		}
	})

	t.Run("an agent that fails is an error", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		fixture.recordingAgent(t, "claude", "3")
		_, err := fixture.offer("2\n", "Build it.")
		if want := "Claude Code exited unsuccessfully in " + fixture.project; err == nil || err.Error() != want {
			t.Fatalf("err = %v, want %s", err, want)
		}
	})

	t.Run("going back from the install offer returns to the picker", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		outcome, err := fixture.offer("1\n2\n3\n", "Build it.")
		if err != nil || outcome != HandoffCancelled {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		if fixture.installs != 0 {
			t.Fatalf("installs = %d", fixture.installs)
		}
		stderr := fixture.stderr.String()
		for _, expected := range []string{
			"Install Deep Agents Code",
			"curl -LsSf https://langch.in/dcode | bash",
			"Continue with installation?\n  1. Install (Esc to cancel)\n  2. Go back\nChoose 1-2 [1]: ",
		} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("missing %q from %q", expected, stderr)
			}
		}
		if got := strings.Count(stderr, "Handoff to a coding agent\n"); got != 2 {
			t.Errorf("picker shown %d times", got)
		}
	})

	t.Run("an install that leaves dcode off PATH needs a restart", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		outcome, err := fixture.offer("1\n1\n", "Build it.")
		if err != nil || outcome != HandoffInstalledNeedsRestart {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		if fixture.installs != 1 {
			t.Fatalf("installs = %d", fixture.installs)
		}
		stderr := fixture.stderr.String()
		for _, expected := range []string{"Deep Agents Code installed", fixture.project, "Run `dcode`. When it opens, paste these instructions:", "Build it."} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("missing %q from %q", expected, stderr)
			}
		}
	})

	t.Run("an install that puts dcode on PATH starts it", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		var record string
		fixture.afterInstall = func() { record = fixture.recordingAgent(t, "dcode", "0") }
		outcome, err := fixture.offer("1\n1\n", "Build it.")
		if err != nil || outcome != HandoffStarted {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		got, err := os.ReadFile(record)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasSuffix(string(got), "\n-m\nBuild it.\n") {
			t.Fatalf("agent saw %q", got)
		}
	})

	t.Run("a failed install is an error", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		fixture.installErr = errors.New("installer failed")
		_, err := fixture.offer("1\n1\n", "Build it.")
		if err == nil || err.Error() != "installer failed" {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("where Deep Agents Code needs WSL the picker returns with guidance", func(t *testing.T) {
		fixture := newHandoffFixture(t)
		term := &Terminal{Stdin: strings.NewReader("1\n1\n3\n"), Stderr: &fixture.stderr, StdinIsTerminal: true, StderrIsTerminal: true}
		platform := handoffPlatform{
			path:      func() *string { return &fixture.bin },
			installer: deepAgentsCodeInstallerAction(true),
			runInstaller: func(commandPlan) error {
				fixture.installs++
				return nil
			},
		}
		outcome, err := offerHandoff(context.Background(), term, &fixture.stdout, fixture.project, "Build it.", platform)
		if err != nil || outcome != HandoffCancelled {
			t.Fatalf("outcome = %v, err = %v", outcome, err)
		}
		if fixture.installs != 0 {
			t.Fatalf("installs = %d", fixture.installs)
		}
		stderr := fixture.stderr.String()
		for _, expected := range []string{"WSL required", "Deep Agents Code requires WSL on Windows. Run the install command above inside WSL."} {
			if !strings.Contains(stderr, expected) {
				t.Errorf("missing %q from %q", expected, stderr)
			}
		}
	})
}
