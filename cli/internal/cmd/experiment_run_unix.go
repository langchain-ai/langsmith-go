//go:build !windows

package cmd

import (
	"os/exec"
	"syscall"
)

// setExampleCommandTreeKill starts the command in its own process group and
// makes cancellation kill the whole group, so children the command started
// can't outlive a timeout while holding its output pipes open.
func setExampleCommandTreeKill(proc *exec.Cmd) {
	proc.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	proc.Cancel = func() error {
		return syscall.Kill(-proc.Process.Pid, syscall.SIGKILL)
	}
}
