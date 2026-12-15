//go:build !unix

package mda

import (
	"fmt"
	"os"
)

// exitStatusText describes how a child ended, in the words the Rust CLI uses:
// "exit code: 1".
func exitStatusText(state *os.ProcessState) string {
	return fmt.Sprintf("exit code: %d", state.ExitCode())
}
