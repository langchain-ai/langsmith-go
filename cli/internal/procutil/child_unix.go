//go:build unix

package procutil

import (
	"os/exec"
	"syscall"
	"time"
)

// isolateChild starts the child in its own process group and makes
// cancellation stop the whole group: an interrupt first, then a kill once the
// grace period is over, so nothing the child started outlives it holding its
// output pipes open.
func isolateChild(child *exec.Cmd) {
	child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	child.Cancel = func() error {
		group := -child.Process.Pid
		time.AfterFunc(StopGracePeriod, func() { _ = syscall.Kill(group, syscall.SIGKILL) })
		return syscall.Kill(group, syscall.SIGINT)
	}
}
