package agentserver

// Port of langgraph_cli/exec.py: running docker and the other programs the
// commands shell out to.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ExitError is click.exceptions.Exit: a program the command ran failed, its
// output is already printed, and the command exits with the program's status.
type ExitError struct {
	Code int
}

func (e *ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

// Runner runs programs for a command, printing to the command's output.
type Runner struct {
	Stdout io.Writer
	Stderr io.Writer
}

// NewRunner returns a Runner that prints to stdout and stderr, or to the
// process's own when they are nil.
func NewRunner(stdout, stderr io.Writer) *Runner {
	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}
	return &Runner{Stdout: stdout, Stderr: stderr}
}

// ExecOptions are subp_exec's keyword arguments.
type ExecOptions struct {
	// Input is written to the program's stdin. It is never printed: it can
	// carry a secret, as `docker login --password-stdin` does.
	Input string
	// Verbose prints the command line, then the program's output as it comes.
	Verbose bool
	// OnStdout is called with each line of stdout. Once it returns true it is
	// not called again and the rest of the output is printed.
	OnStdout func(line string) bool
}

// stopGrace is how long a program is given to exit after it is asked to.
const stopGrace = 10 * time.Second

// Exec is subp_exec: it runs a program to the end and returns what it wrote.
// A program that fails has its output printed and the error is an *ExitError
// with its status; 130, the status of an interrupted program, is not a
// failure. When ctx ends, the program is asked to stop.
func (r *Runner) Exec(ctx context.Context, opts ExecOptions, program string, args ...string) (stdout, stderr string, err error) {
	var printing sync.Mutex
	if opts.Verbose {
		fmt.Fprintf(r.Stdout, "+ %s %s\n", program, strings.Join(args, " "))
	}
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return cmd.Process.Signal(syscall.SIGTERM)
	}
	cmd.WaitDelay = stopGrace
	if opts.Input != "" {
		cmd.Stdin = strings.NewReader(opts.Input)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return "", "", err
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		return "", "", err
	}
	if err := cmd.Start(); err != nil {
		return "", "", err
	}

	// Both streams are printed to stdout, as the Python CLI prints them.
	monitor := func(stream io.Reader, onLine func(string) bool, collected *strings.Builder) {
		display := opts.Verbose
		reader := bufio.NewReader(stream)
		for {
			line, readErr := reader.ReadString('\n')
			if line != "" {
				printing.Lock()
				if display {
					_, _ = io.WriteString(r.Stdout, line)
				}
				printing.Unlock()
				collected.WriteString(line)
				if onLine != nil && onLine(line) {
					onLine = nil
					display = true
				}
			}
			if readErr != nil {
				return
			}
		}
	}
	var outText, errText strings.Builder
	var streams sync.WaitGroup
	streams.Go(func() { monitor(stdoutPipe, opts.OnStdout, &outText) })
	streams.Go(func() { monitor(stderrPipe, nil, &errText) })
	streams.Wait()
	waitErr := cmd.Wait()

	if ctx.Err() != nil {
		return "", "", ctx.Err()
	}
	if exit, failed := errors.AsType[*exec.ExitError](waitErr); failed {
		if code := exit.ExitCode(); code != 130 {
			_, _ = io.WriteString(r.Stdout, outText.String())
			_, _ = io.WriteString(r.Stderr, errText.String())
			return "", "", &ExitError{Code: code}
		}
	} else if waitErr != nil {
		return "", "", waitErr
	}
	return outText.String(), errText.String(), nil
}
