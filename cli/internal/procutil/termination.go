package procutil

// Port of crates/mda/src/termination.rs: termination signals, SIGTERM from an
// agent's or CI's timeout and SIGHUP from a closed terminal.
//
// Ctrl-C is a request each command answers in its own time (see interrupt.go).
// These are not: the main goroutine may be blocked on a prompt or a network
// read and never look at a flag again. So a watcher takes down every process
// group the CLI owns (see child_owned.go) and exits with the conventional
// 128 + signal status. SIGKILL cannot be caught, so a caller that skips
// straight to it still leaves the children behind.
//
// Killing the children wakes the main goroutine too: it sees its server exit
// and would report that as the command's failure. HandOverIfTerminating lets
// it step aside so the status and output are the signal's.

import "sync/atomic"

// terminating is set once a termination signal arrives, before any child is
// touched.
var terminating atomic.Bool

// HandOverIfTerminating blocks forever if a termination signal is being
// handled, so the watcher's exit decides the status instead of whatever the
// command made of its children dying. It returns at once otherwise.
func HandOverIfTerminating() {
	if terminating.Load() {
		select {}
	}
}

// terminate is what a termination signal runs: mark the process as
// terminating, take down every group in registry, and exit with 128 + signal.
func terminate(flag *atomic.Bool, registry *groupRegistry, signal int, exit func(int)) {
	flag.Store(true)
	terminateGroups(registry.close())
	exit(128 + signal)
}
