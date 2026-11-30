package cmd

import (
	"context"
	"fmt"
	"os/exec"
)

// setExampleCommandTreeKill makes cancellation kill the command and every
// process it started, so none can outlive a timeout while holding its output
// pipes open.
func setExampleCommandTreeKill(proc *exec.Cmd) {
	proc.Cancel = func() error {
		return exec.CommandContext(context.Background(), "taskkill", "/T", "/F", "/PID", fmt.Sprint(proc.Process.Pid)).Run()
	}
}
