//go:build !unix

package procutil

import (
	"context"
	"fmt"
	"os/exec"
)

// isolateChild makes cancellation kill the child and every process it
// started, so none outlives it holding its output pipes open.
func isolateChild(child *exec.Cmd) {
	child.Cancel = func() error {
		return exec.CommandContext(context.Background(), "taskkill", "/T", "/F", "/PID", fmt.Sprint(child.Process.Pid)).Run()
	}
}
