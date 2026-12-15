//go:build !unix

package cmd

// replaceWithMDA is nil where a process cannot be replaced: mda runs as a
// child instead, with signals forwarded to it.
var replaceWithMDA func(path string, argv, env []string) error
