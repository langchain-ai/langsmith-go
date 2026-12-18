package procutil

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"syscall"
)

// isolateOwnedChild starts the child in a new process group, so a console
// Ctrl-C reaches only us.
func isolateOwnedChild(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}

// stopTree takes the child's tree down in one step: Windows has no signal to
// forward.
func stopTree(child *OwnedChild) error {
	return killTree(child.pid)
}

// killTree kills pid and every process it started. Only starting taskkill can
// fail: it exits unsuccessfully for a tree that is already gone.
func killTree(pid int) error {
	err := exec.CommandContext(context.Background(), "taskkill", "/PID", strconv.Itoa(pid), "/T", "/F").Run()
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return nil
	}
	return err
}

// groupExists reports whether a reaped child's tree can still be reached by
// its pid. It cannot: taskkill finds a tree through its root, and a reaped
// root's pid is free for reuse.
func groupExists(int) bool { return false }

func killLateGroup(group int) {
	_ = killTree(group)
}

// terminateGroups kills every tree. The Rust CLI leaves them running here; it
// has no group walk on Windows.
func terminateGroups(groups []int) {
	for _, group := range groups {
		_ = killTree(group)
	}
}
