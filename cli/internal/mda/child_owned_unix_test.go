//go:build unix

package mda

import (
	"bytes"
	"context"
	"io"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// stubbornTree is a child that ignores SIGINT and holds a grandchild open,
// which is the shape `uv run` wrapping a server has. Killing the child alone
// would leave the grandchild behind.
func stubbornTree(t *testing.T) *ownedChild {
	t.Helper()
	return spawnTestChild(t, `trap "" INT; sleep 30 & wait`)
}

// lingeringWorkerTree is a worker that ignores SIGINT under a leader that
// exits at once. Trusting the leader's exit would leave it serving the old
// build.
func lingeringWorkerTree(t *testing.T) *ownedChild {
	t.Helper()
	return spawnTestChild(t, `sh -c 'trap "" INT; sleep 30' &`)
}

// spawnTestChild runs script under sh as an owned child, and takes its group
// down when the test ends however the test went.
func spawnTestChild(t *testing.T, script string) *ownedChild {
	t.Helper()
	child, err := spawnOwnedChild(exec.Command("sh", "-c", script))
	if err != nil {
		t.Fatalf("failed to spawn the test child: %v", err)
	}
	t.Cleanup(func() { _, _ = child.stop() })
	return child
}

func registeredGroups() []int {
	liveGroups.mu.Lock()
	defer liveGroups.mu.Unlock()
	return liveGroups.snapshot()
}

// descendantsOf counts the processes in the child's group, zombies included.
func descendantsOf(t *testing.T, child *ownedChild) int {
	t.Helper()
	out, err := exec.Command("ps", "-eo", "pgid=").Output()
	if err != nil {
		t.Fatalf("ps failed: %v", err)
	}
	group := strconv.Itoa(child.pid)
	count := 0
	for _, pgid := range strings.Fields(string(out)) {
		if pgid == group {
			count++
		}
	}
	return count
}

// leftInGroup counts the group's members still running once the kill has had
// time to land. SIGKILL is asynchronous, and an orphaned worker stays a zombie
// until init reaps it, which a container's init can take a while to do.
func leftInGroup(t *testing.T, child *ownedChild) int {
	t.Helper()
	left := 0
	for range 50 {
		if left = runningMembersOf(t, child.pid); left == 0 {
			return 0
		}
		time.Sleep(100 * time.Millisecond)
	}
	return left
}

// runningMembersOf counts the members of the group still running. A killed
// leader stays a zombie until its owner reaps it, which is not the same as
// still running.
func runningMembersOf(t *testing.T, group int) int {
	t.Helper()
	out, err := exec.Command("ps", "-eo", "pgid=,stat=").Output()
	if err != nil {
		t.Fatalf("ps failed: %v", err)
	}
	count := 0
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == strconv.Itoa(group) && !strings.HasPrefix(fields[1], "Z") {
			count++
		}
	}
	return count
}

// waitForNoRunningMembers gives the groups up to three seconds to empty.
func waitForNoRunningMembers(groups ...int) {
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && anyGroupExists(groups) {
		time.Sleep(ownedPollInterval)
	}
}

func TestChildStopTakesDownTheWholeTree(t *testing.T) {
	child := stubbornTree(t)
	time.Sleep(300 * time.Millisecond)
	if descendantsOf(t, child) < 2 {
		t.Fatal("expected a child and a grandchild")
	}

	state, err := child.stop()
	if err != nil {
		t.Fatal(err)
	}
	if state != nil {
		t.Fatal("it was still running")
	}

	if left := leftInGroup(t, child); left != 0 {
		t.Fatalf("%d processes left in the group", left)
	}
}

// Through poll with no interrupt, which is how `dev` sees a server that
// exited on its own. Reporting that exit without taking the group down leaves
// the workers holding the port after `mda dev` is gone.
func TestChildPollTakesDownAWorkerThatOutlivesItsLeader(t *testing.T) {
	child := lingeringWorkerTree(t)
	time.Sleep(300 * time.Millisecond)
	if descendantsOf(t, child) < 1 {
		t.Fatal("expected a lingering worker")
	}

	outcome, err := child.poll(interruptForTest(false))
	if err != nil {
		t.Fatal(err)
	}

	if outcome == nil || outcome.stopped || outcome.state == nil {
		t.Fatalf("outcome = %+v, want the leader's own exit", outcome)
	}
	if left := leftInGroup(t, child); left != 0 {
		t.Fatalf("%d processes left in the group", left)
	}
}

// The same worker when the child's output goes through an os/exec pipe, which
// the worker holds open: the leader's exit must still be seen.
func TestChildPollSeesALeaderExitBehindAPipeItsWorkerHolds(t *testing.T) {
	var out bytes.Buffer
	cmd := exec.Command("sh", "-c", `sh -c 'trap "" INT; sleep 30' &`)
	cmd.Stdout, cmd.Stderr = &out, &out
	child, err := spawnOwnedChild(cmd)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = child.stop() })
	started := time.Now()

	outcome, err := child.wait(interruptForTest(false))
	if err != nil {
		t.Fatal(err)
	}

	if outcome.stopped || outcome.state == nil {
		t.Fatalf("outcome = %+v, want the leader's own exit", outcome)
	}
	if elapsed := time.Since(started); elapsed >= stopGracePeriod+3*time.Second {
		t.Fatalf("took %s to see the leader exit", elapsed)
	}
	if left := leftInGroup(t, child); left != 0 {
		t.Fatalf("%d processes left in the group", left)
	}
}

// What a termination signal runs while the main goroutine may be blocked:
// every group this process owns goes down without its ownedChild.
func TestChildTerminatingTakesDownEveryRegisteredTree(t *testing.T) {
	first := stubbornTree(t)
	second := stubbornTree(t)
	time.Sleep(300 * time.Millisecond)
	groups := []int{first.pid, second.pid}
	registered := registeredGroups()
	for _, group := range groups {
		if !slices.Contains(registered, group) {
			t.Fatalf("spawned groups should be registered: %v", registered)
		}
	}

	terminateGroups(groups)

	deadline := time.Now().Add(3 * time.Second)
	for (runningMembersOf(t, groups[0]) > 0 || runningMembersOf(t, groups[1]) > 0) && time.Now().Before(deadline) {
		time.Sleep(ownedPollInterval)
	}
	for _, group := range groups {
		if running := runningMembersOf(t, group); running != 0 {
			t.Fatalf("group %d survived", group)
		}
	}

	if _, err := first.stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := second.stop(); err != nil {
		t.Fatal(err)
	}
	registered = registeredGroups()
	for _, group := range groups {
		if slices.Contains(registered, group) {
			t.Fatalf("stopped groups should be unregistered: %v", registered)
		}
	}
}

// Termination snapshots the registry once, then spends a grace period on it.
// A child the main goroutine starts in that window (a `mda dev` restart, the
// next toolchain step) must not escape the snapshot and outlive us.
func TestChildAGroupStartedAfterTerminationBeganIsKilled(t *testing.T) {
	registry := &groupRegistry{}
	if groups := registry.close(); len(groups) != 0 {
		t.Fatalf("a new registry holds %v", groups)
	}

	late := exec.Command("sh", "-c", `trap "" INT TERM; sleep 30 & wait`)
	isolateOwnedChild(late)
	if err := late.Start(); err != nil {
		t.Fatalf("failed to spawn the test tree: %v", err)
	}
	group := late.Process.Pid
	t.Cleanup(func() {
		signalGroup(group, 9)
		_ = late.Wait()
	})

	registration := registerGroup(registry, group)

	deadline := time.Now().Add(3 * time.Second)
	for runningMembersOf(t, group) > 0 && time.Now().Before(deadline) {
		time.Sleep(ownedPollInterval)
	}
	if running := runningMembersOf(t, group); running != 0 {
		t.Fatal("the late group survived")
	}
	registry.mu.Lock()
	grew := len(registry.groups) != 0
	registry.mu.Unlock()
	if grew {
		t.Fatal("a closed registry grew")
	}

	registration.release()
}

func TestChildAnInterruptStopsARunningChild(t *testing.T) {
	child := stubbornTree(t)
	started := time.Now()

	outcome, err := child.wait(interruptForTest(true))
	if err != nil {
		t.Fatal(err)
	}

	if !outcome.stopped {
		t.Fatalf("outcome = %+v, want stopped", outcome)
	}
	if elapsed := time.Since(started); elapsed >= stopGracePeriod+3*time.Second {
		t.Fatalf("took %s to stop", elapsed)
	}
}

// An interrupt that arrives while wait is blocked, not before it.
func TestChildAnInterruptDuringTheWaitStopsTheChild(t *testing.T) {
	child := stubbornTree(t)
	interrupt := interruptForTest(false)
	time.AfterFunc(200*time.Millisecond, interrupt.Stop)

	outcome, err := child.wait(interrupt)
	if err != nil {
		t.Fatal(err)
	}

	if !outcome.stopped {
		t.Fatalf("outcome = %+v, want stopped", outcome)
	}
	if left := leftInGroup(t, child); left != 0 {
		t.Fatalf("%d processes left in the group", left)
	}
}

// Nothing asked it to stop, so the status is its own and reaches the caller.
func TestChildAnUninterruptedChildReportsItsOwnStatus(t *testing.T) {
	child := spawnTestChild(t, "exit 3")

	outcome, err := child.wait(interruptForTest(false))
	if err != nil {
		t.Fatal(err)
	}

	if outcome.stopped {
		t.Fatal("nothing stopped it")
	}
	if code := outcome.state.ExitCode(); code != 3 {
		t.Fatalf("exit code = %d, want 3", code)
	}
}

// So a crash racing a Ctrl-C is not reported as a clean stop.
func TestChildStoppingAnAlreadyExitedChildReturnsItsStatus(t *testing.T) {
	child := spawnTestChild(t, "exit 3")
	if state, err := child.waitForExit(stopGracePeriod); err != nil || state == nil {
		t.Fatalf("the test child should have exited: %v", err)
	}

	state, err := child.stop()
	if err != nil {
		t.Fatal(err)
	}
	if state == nil {
		t.Fatal("it exited on its own")
	}
	if code := state.ExitCode(); code != 3 {
		t.Fatalf("exit code = %d, want 3", code)
	}

	again, err := child.stop()
	if err != nil || again != state {
		t.Fatalf("a second stop returned %v, %v", again, err)
	}
}

// The same guarantee through poll, which is what an interrupted command
// actually calls.
func TestChildAnExitedChildKeepsItsStatusOverAnInterrupt(t *testing.T) {
	child := spawnTestChild(t, "exit 3")
	if state, err := child.waitForExit(stopGracePeriod); err != nil || state == nil {
		t.Fatalf("the test child should have exited: %v", err)
	}

	outcome, err := child.poll(interruptForTest(true))
	if err != nil {
		t.Fatal(err)
	}

	if outcome == nil || outcome.stopped || outcome.state.ExitCode() != 3 {
		t.Fatalf("outcome = %+v, want the child's own status", outcome)
	}
}

func TestChildARunningChildPollsAsNotOver(t *testing.T) {
	child := stubbornTree(t)

	outcome, err := child.poll(interruptForTest(false))

	if err != nil || outcome != nil {
		t.Fatalf("poll = %+v, %v, want nothing yet", outcome, err)
	}
}

func TestChildAStderrTailKeepsTheEnd(t *testing.T) {
	var terminal bytes.Buffer
	cmd := exec.Command("sh", "-c", "{ printf start; printf '%0100d' 0; printf end; } >&2; exit 1")
	child, tail, err := spawnOwnedChildTeeingStderr(cmd, &terminal, 10)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = child.stop() })

	if _, err := child.wait(interruptForTest(false)); err != nil {
		t.Fatal(err)
	}

	if got := string(tail.finish()); got != "0000000end" {
		t.Fatalf("tail = %q, want %q", got, "0000000end")
	}
	if want := "start" + strings.Repeat("0", 100) + "end"; terminal.String() != want {
		t.Fatalf("passed through %q, want %q", terminal.String(), want)
	}
}

func TestChildSpawnReturnsTheStartError(t *testing.T) {
	missing := "mda-no-such-program-for-the-owned-child-test"
	if _, err := spawnOwnedChild(exec.Command(missing)); err == nil {
		t.Fatal("expected the start to fail")
	}
	if _, _, err := spawnOwnedChildTeeingStderr(exec.Command(missing), io.Discard, 10); err == nil {
		t.Fatal("expected the start to fail")
	}
}

// A leader that ignores SIGINT and keeps a grandchild alive: the shape of a
// hung `npm` wrapper. Killing only the leader would leave the grandchild
// holding stdout and stderr and hang the capture.
func TestChildACaptureTimeoutKillsATreeThatHoldsPipes(t *testing.T) {
	started := time.Now()

	_, err := outputWithTimeout(context.Background(), time.Second, "", "sh", "-c", `trap "" INT; sleep 30 & wait`)

	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("unexpected error: %v", err)
	}
	if elapsed := time.Since(started); elapsed >= 5*time.Second {
		t.Fatalf("timeout path hung on the output pipes (%s)", elapsed)
	}
}

// The Go capture takes no stdin, so unlike the Rust case this child only
// writes.
func TestChildACaptureReturnsWhatTheChildWrote(t *testing.T) {
	output, err := childOutputOf(context.Background(), "", nil, "sh", "-c", "printf in; echo oops >&2; exit 3")
	if err != nil {
		t.Fatal(err)
	}

	if output.exitCode != 3 {
		t.Fatalf("exit code = %d, want 3", output.exitCode)
	}
	if string(output.stdout) != "in" || string(output.stderr) != "oops\n" {
		t.Fatalf("stdout = %q, stderr = %q", output.stdout, output.stderr)
	}
}

func TestChildAnInterruptedCaptureIsACancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(200*time.Millisecond, cancel)
	started := time.Now()

	_, err := childOutputOf(ctx, "", nil, "sleep", "30")

	if !IsCancellation(err) {
		t.Fatalf("err = %v, want a cancellation", err)
	}
	if elapsed := time.Since(started); elapsed >= 5*time.Second {
		t.Fatalf("took %s to cancel", elapsed)
	}
}
