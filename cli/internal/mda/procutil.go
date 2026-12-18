package mda

// The child-process, Ctrl-C and termination-signal handling this package
// ported from the Rust crate (child.rs, interrupt.rs, termination.rs) lives in
// internal/procutil, which internal/agentserver shares.

import (
	"context"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// Interrupt is a handle on this process's Ctrl-C request.
type Interrupt = procutil.Interrupt

// InstallInterrupt starts listening for Ctrl-C.
func InstallInterrupt(parent context.Context) *Interrupt {
	return procutil.InstallInterrupt(parent)
}
