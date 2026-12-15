//go:build unix

package cmd

import "syscall"

// replaceWithMDA replaces this process with mda, so mda gets the terminal,
// the signals and the process ID its caller started, with no langsmith
// process left between them.
var replaceWithMDA func(path string, argv, env []string) error = syscall.Exec
