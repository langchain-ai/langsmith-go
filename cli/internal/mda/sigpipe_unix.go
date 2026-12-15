//go:build unix

package mda

import (
	"os/signal"
	"syscall"
)

// IgnoreBrokenPipe makes a write to a closed stdout return EPIPE instead of
// ending the process with SIGPIPE, which is what Go does by default for file
// descriptors 1 and 2. Commands that print to a pipe call it before writing so
// `… | head` ends them quietly and successfully, also under `set -o pipefail`.
// It is for commands that run here: one handed to the packaged mda keeps the
// default.
func IgnoreBrokenPipe() { signal.Ignore(syscall.SIGPIPE) }
