//go:build !unix

package mda

// IgnoreBrokenPipe does nothing where there is no SIGPIPE: a write to a
// closed pipe already returns an error.
func IgnoreBrokenPipe() {}
