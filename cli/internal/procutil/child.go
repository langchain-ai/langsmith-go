package procutil

// Port of the captured-child half of crates/mda/src/child.rs: run a
// subprocess to completion in its own process group, collecting its output,
// and take the whole group down when it runs past a timeout or the user
// interrupts.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"time"
)

// StopGracePeriod is how long a child gets to act on the interrupt before it
// is killed.
const StopGracePeriod = time.Second

// Output is what a finished child wrote, and how it exited.
type Output struct {
	Stdout, Stderr []byte
	// ExitCode is the child's exit code; -1 when a signal ended it.
	ExitCode int
}

func (o Output) Success() bool { return o.ExitCode == 0 }

// OutputWithTimeout runs program in dir with no stdin and collects its
// output, stopping the child's group if it runs past timeout or ctx is
// cancelled (Ctrl-C). A child that could not be started is an error; one that
// exited unsuccessfully is not.
func OutputWithTimeout(ctx context.Context, timeout time.Duration, dir, program string, args ...string) (Output, error) {
	deadline, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	child := exec.CommandContext(deadline, program, args...)
	child.Dir = dir
	output, err := runCaptured(ctx, child)
	if ctx.Err() == nil && deadline.Err() != nil {
		return output, fmt.Errorf("subprocess timed out after %ds", int(timeout.Seconds()))
	}
	return output, err
}

// OutputOf runs program in dir with no stdin and collects its output,
// stopping the child's group if ctx is cancelled (Ctrl-C). env, when not nil,
// is added to the inherited environment. A child that could not be started is
// an error; one that exited unsuccessfully is not.
func OutputOf(ctx context.Context, dir string, env []string, program string, args ...string) (Output, error) {
	child := exec.CommandContext(ctx, program, args...)
	child.Dir = dir
	if env != nil {
		child.Env = append(os.Environ(), env...)
	}
	return runCaptured(ctx, child)
}

func runCaptured(ctx context.Context, child *exec.Cmd) (Output, error) {
	var stdout, stderr bytes.Buffer
	child.Stdout, child.Stderr = &stdout, &stderr
	isolateChild(child)
	child.WaitDelay = StopGracePeriod

	err := child.Run()
	output := Output{Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if ctx.Err() != nil {
		return output, ErrCancelled
	}
	var exit *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exit):
		output.ExitCode = exit.ExitCode()
	default:
		return output, err
	}
	return output, nil
}

// ErrCancelled is the person asking to stop: Ctrl-C, or closing a prompt.
var ErrCancelled = errors.New("cancelled")
