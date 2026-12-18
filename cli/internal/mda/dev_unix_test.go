//go:build unix

package mda

// The `#[cfg(unix)]` tests of crates/mda/src/dev/mod.rs: how a real server's
// end is read, and the symlinks a project can plant under `.mda`.

import (
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// devTestExitState is the status of a shell that ran script to its end.
func devTestExitState(t *testing.T, script string) *os.ProcessState {
	t.Helper()
	command := exec.Command("sh", "-c", script)
	_ = command.Run()
	if command.ProcessState == nil {
		t.Fatalf("sh -c %q did not run", script)
	}
	return command.ProcessState
}

func TestDevACleanExitSucceeds(t *testing.T) {
	outcome := procutil.Outcome{State: devTestExitState(t, "exit 0")}
	if err := classifyLangGraphOutcome(outcome, devTestNoStderr()); err != nil {
		t.Fatal(err)
	}
}

func TestDevAServerErrorIsAFailure(t *testing.T) {
	for script, want := range map[string]string{
		"exit 1":     "langgraph dev exited with status 1",
		"kill -9 $$": "langgraph dev was terminated by a signal",
	} {
		err := classifyLangGraphOutcome(procutil.Outcome{State: devTestExitState(t, script)}, devTestNoStderr())
		if err == nil || err.Error() != want {
			t.Errorf("%q: got %v", script, err)
		}
	}
}

func TestDevAnInterruptStopsAServerThatIsStillRunning(t *testing.T) {
	child := spawnTestChild(t, "sleep 30")
	started := time.Now()

	outcome, err := child.Wait(interruptForTest(true))
	if err != nil {
		t.Fatal(err)
	}
	if err := classifyLangGraphOutcome(outcome, devTestNoStderr()); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(started); elapsed >= 5*time.Second {
		t.Fatalf("the stop took %v", elapsed)
	}
}

// Even though `uv run` reports a Ctrl-C the same way a crash exits.
func TestDevANonzeroExitWithoutAnInterruptStaysAFailure(t *testing.T) {
	child := spawnTestChild(t, "exit 1")

	outcome, err := child.Wait(interruptForTest(false))
	if err != nil {
		t.Fatal(err)
	}
	if err := classifyLangGraphOutcome(outcome, devTestNoStderr()); err == nil {
		t.Fatal("a crash was read as success")
	}
}

func TestDevACrashReportsTheEndOfTheServersStderr(t *testing.T) {
	command := exec.Command("sh", "-c", "echo 'ImportError: no module named agent' >&2; exit 1")
	child, stderr, err := procutil.SpawnOwnedTeeingStderr(command, io.Discard, devStderrTailBytes)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = child.Stop() })

	outcome, err := child.Wait(interruptForTest(false))
	if err != nil {
		t.Fatal(err)
	}
	err = classifyLangGraphOutcome(outcome, stderr)
	if want := "langgraph dev exited with status 1: ImportError: no module named agent"; err == nil || err.Error() != want {
		t.Fatalf("got %v", err)
	}
}

// A clone controls everything under the project root, including
// `.mda/dev-server.log`. Creating that file follows a symlink and truncates
// its target, so the link has to be refused, not followed.
func TestDevASymlinkedLogPathIsRefused(t *testing.T) {
	dir := t.TempDir()
	victim := filepath.Join(dir, "bashrc")
	devTestWrite(t, victim, "# important user config\n")
	logPath := filepath.Join(dir, ".mda", devServerLog)
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, logPath); err != nil {
		t.Fatal(err)
	}

	log, err := redirectToLog(exec.Command("true"), logPath)
	if err == nil {
		_ = log.Close()
		t.Fatal("the log was written through the symlink")
	}
	if code := exitcode.For(err); code != exitcode.Input {
		t.Errorf("exit code = %d (%v)", code, err)
	}
	if got := devTestRead(t, victim); got != "# important user config\n" {
		t.Errorf("the victim file must be untouched, got %q", got)
	}
}

// The same trick one level up: `.mda` itself as a link. MkdirAll accepts an
// existing symlinked directory without complaint.
func TestDevASymlinkedLogDirectoryIsRefused(t *testing.T) {
	dir := t.TempDir()
	elsewhere := filepath.Join(dir, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	mda := filepath.Join(dir, ".mda")
	if err := os.Symlink(elsewhere, mda); err != nil {
		t.Fatal(err)
	}

	log, err := redirectToLog(exec.Command("true"), filepath.Join(mda, devServerLog))
	if err == nil {
		_ = log.Close()
		t.Fatal("the log was written through the symlinked directory")
	}
	if code := exitcode.For(err); code != exitcode.Input {
		t.Errorf("exit code = %d (%v)", code, err)
	}
	if devTestExists(filepath.Join(elsewhere, devServerLog)) {
		t.Error("the log was created behind the link")
	}
}

// spawnTestChild runs script under sh as an owned child, and takes its group
// down when the test ends however the test went.
func spawnTestChild(t *testing.T, script string) *procutil.OwnedChild {
	t.Helper()
	child, err := procutil.SpawnOwned(exec.Command("sh", "-c", script))
	if err != nil {
		t.Fatalf("failed to spawn the test child: %v", err)
	}
	t.Cleanup(func() { _, _ = child.Stop() })
	return child
}
