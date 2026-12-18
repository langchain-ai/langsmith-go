//go:build unix

package procutil

import (
	"os/exec"
	"syscall"
	"time"
)

// isolateOwnedChild starts the child as the leader of its own process group.
func isolateOwnedChild(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.SysProcAttr.Pgid = 0
}

// stopTree asks the child's whole group to stop, then insists.
//
// The child leads its own group, so its pid doubles as the group id. The
// interrupt is forwarded because the terminal no longer delivers it, and a
// server killed outright never flushes.
//
// The kill is unconditional because the leader exiting does not mean the group
// is empty: a reloading server's worker can ignore the interrupt and outlive
// the supervisor that took it, and it would then keep serving the old build.
func stopTree(child *OwnedChild) error {
	signalGroup(child.pid, syscall.SIGINT)
	if _, err := child.WaitForExit(StopGracePeriod); err != nil {
		return err
	}
	signalGroup(child.pid, syscall.SIGKILL)
	return nil
}

// signalGroup sends signal to every process in group. The escalating KILL
// routinely finds a group the INT already emptied, so a failure is not
// reported.
func signalGroup(group int, signal syscall.Signal) {
	_ = syscall.Kill(-group, signal)
}

// groupExists reports whether any process is still in group.
func groupExists(group int) bool {
	return syscall.Kill(-group, 0) == nil
}

func killLateGroup(group int) {
	signalGroup(group, syscall.SIGKILL)
}

// terminateGroups interrupts groups together, gives them one shared grace
// period, then kills whatever is left: the same escalation as stopTree,
// without the children to reap.
func terminateGroups(groups []int) {
	for _, group := range groups {
		signalGroup(group, syscall.SIGINT)
	}
	deadline := time.Now().Add(StopGracePeriod)
	for time.Now().Before(deadline) && anyGroupExists(groups) {
		time.Sleep(ownedPollInterval)
	}
	for _, group := range groups {
		signalGroup(group, syscall.SIGKILL)
	}
}

func anyGroupExists(groups []int) bool {
	for _, group := range groups {
		if groupExists(group) {
			return true
		}
	}
	return false
}
