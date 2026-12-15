//go:build unix

package mda

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// A termination signal marks the process as terminating before it touches a
// child, takes every registered group down, closes the registry, and exits
// with 128 + signal.
func TestTerminationTakesDownRegisteredGroupsAndExitsWithTheSignalStatus(t *testing.T) {
	registry := &groupRegistry{}
	child, err := spawnOwnedChildIn(registry, exec.Command("sh", "-c", `trap "" INT; sleep 30 & wait`))
	if err != nil {
		t.Fatalf("failed to spawn the test tree: %v", err)
	}
	defer func() { _, _ = child.stop() }()
	time.Sleep(300 * time.Millisecond)

	var flag atomic.Bool
	status := -1
	terminate(&flag, registry, int(syscall.SIGTERM), func(code int) {
		if !flag.Load() {
			t.Error("exited before marking the process as terminating")
		}
		status = code
	})

	if status != 143 {
		t.Fatalf("exit status = %d, want 143", status)
	}
	waitForNoRunningMembers(child.pid)
	if running := runningMembersOf(t, child.pid); running != 0 {
		t.Fatalf("group %d survived with %d running", child.pid, running)
	}
	registry.mu.Lock()
	closed := registry.closed
	registry.mu.Unlock()
	if !closed {
		t.Fatal("termination should close the registry to new groups")
	}
}

const signalHelperEnv = "MDA_TEST_SIGNAL_HELPER"

// TestSignalHelperProcess is not a test: it is the body of the process the
// two tests below signal. It installs the real handlers, starts a tree that
// ignores the interrupt, prints the tree's group and waits to be signalled.
func TestSignalHelperProcess(t *testing.T) {
	if os.Getenv(signalHelperEnv) == "" {
		t.Skip("only runs as a helper process")
	}
	installTermination()
	InstallInterrupt(context.Background())
	child, err := spawnOwnedChild(exec.Command("sh", "-c", `trap "" INT; sleep 30 & wait`))
	if err != nil {
		fmt.Println("spawn failed:", err)
		os.Exit(1)
	}
	time.Sleep(300 * time.Millisecond)
	fmt.Println(child.pid)
	time.Sleep(30 * time.Second)
	os.Exit(1)
}

// signalHelper starts the helper process, sends it each signal in turn, and
// returns its exit code and the group of the tree it started.
func signalHelper(t *testing.T, signals ...syscall.Signal) (exitCode, group int) {
	t.Helper()
	helper := exec.Command(os.Args[0], "-test.run=^TestSignalHelperProcess$")
	helper.Env = append(os.Environ(), signalHelperEnv+"=1")
	// Its own group, so the signals below reach it alone, as a signal sent to
	// the CLI by pid does.
	helper.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	stdout, err := helper.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := helper.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Process.Kill() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("the helper printed no group: %v", err)
	}
	group, err = strconv.Atoi(strings.TrimSpace(line))
	if err != nil {
		t.Fatalf("the helper printed %q", line)
	}
	t.Cleanup(func() { signalGroup(group, syscall.SIGKILL) })
	for _, sig := range signals {
		if err := helper.Process.Signal(sig); err != nil {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	err = helper.Wait()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("the helper should have exited unsuccessfully: %v", err)
	}
	return exit.ExitCode(), group
}

func TestTerminationSignalsExitWithTheirStatusAndLeaveNoChildren(t *testing.T) {
	for _, tc := range []struct {
		name   string
		signal syscall.Signal
		want   int
	}{
		{"SIGTERM", syscall.SIGTERM, 143},
		{"SIGHUP", syscall.SIGHUP, 129},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, group := signalHelper(t, tc.signal)

			if code != tc.want {
				t.Fatalf("exit code = %d, want %d", code, tc.want)
			}
			if running := runningMembersOf(t, group); running != 0 {
				t.Fatalf("group %d survived with %d running", group, running)
			}
		})
	}
}

// The first Ctrl-C only raises the flag, which the helper never looks at; the
// second takes the children down and exits with 128 + SIGINT.
func TestInterruptASecondCtrlCTakesTheChildrenDownAndExits(t *testing.T) {
	code, group := signalHelper(t, syscall.SIGINT, syscall.SIGINT)

	if code != 130 {
		t.Fatalf("exit code = %d, want 130", code)
	}
	if running := runningMembersOf(t, group); running != 0 {
		t.Fatalf("group %d survived with %d running", group, running)
	}
}
