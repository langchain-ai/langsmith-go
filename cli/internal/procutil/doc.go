// Package procutil runs the child processes the CLI's local commands start:
// captured children that run to completion, owned children whose lifetime a
// command controls, and the Ctrl-C and termination-signal handling that takes
// them down. It began as the Go port of the Rust mda crate's child.rs,
// interrupt.rs and termination.rs, and is shared by internal/mda and
// internal/agentserver.
package procutil
