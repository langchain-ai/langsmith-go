//go:build unix

package mda

import (
	"fmt"
	"os"
	"syscall"
)

// signalNames names the signals that usually end a child.
var signalNames = map[syscall.Signal]string{
	syscall.SIGHUP:  "SIGHUP",
	syscall.SIGINT:  "SIGINT",
	syscall.SIGQUIT: "SIGQUIT",
	syscall.SIGILL:  "SIGILL",
	syscall.SIGABRT: "SIGABRT",
	syscall.SIGBUS:  "SIGBUS",
	syscall.SIGFPE:  "SIGFPE",
	syscall.SIGKILL: "SIGKILL",
	syscall.SIGSEGV: "SIGSEGV",
	syscall.SIGPIPE: "SIGPIPE",
	syscall.SIGALRM: "SIGALRM",
	syscall.SIGTERM: "SIGTERM",
}

// exitStatusText describes how a child ended, in the words the Rust CLI uses:
// "exit status: 1", "signal: 9 (SIGKILL)".
func exitStatusText(state *os.ProcessState) string {
	status, ok := state.Sys().(syscall.WaitStatus)
	if !ok || status.Exited() {
		return fmt.Sprintf("exit status: %d", state.ExitCode())
	}
	if status.Signaled() {
		signal := status.Signal()
		text := fmt.Sprintf("signal: %d", int(signal))
		if name, ok := signalNames[signal]; ok {
			text += " (" + name + ")"
		}
		if status.CoreDump() {
			text += " (core dumped)"
		}
		return text
	}
	return state.String()
}
