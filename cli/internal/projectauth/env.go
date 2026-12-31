package projectauth

// Port of the environment lookups in crates/mda/src/langsmith/mod.rs
// (resolve_preferred_env, lookup_env and the shell-shadows-.env warning).

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// Env is where a command reads its settings from: the process environment and
// the project's env file. The shell wins over the file, so a one-off
// `KEY=value langsmith mda …` or a CI-injected variable is not silently
// shadowed by a project file.
type Env struct {
	// File is the parsed project env file (see ParseEnvFile).
	File map[string]string
	// Unresolved marks file values that depend on missing substitutions.
	Unresolved map[string]bool
	// Process reads a process environment variable; os.Getenv when nil.
	Process func(string) string
	// Warn receives warnings; os.Stderr when nil.
	Warn io.Writer
}

// Getenv reads a process environment variable.
func (e Env) Getenv(key string) string {
	if e.Process != nil {
		return e.Process(key)
	}
	return os.Getenv(key)
}

// WarnWriter is where warnings go.
func (e Env) WarnWriter() io.Writer {
	if e.Warn != nil {
		return e.Warn
	}
	return os.Stderr
}

// EnvOrigin is where Env.LookupWithOrigin found a value.
type EnvOrigin int

const (
	// EnvOriginShell is the process environment.
	EnvOriginShell EnvOrigin = iota
	// EnvOriginFile is the project env file.
	EnvOriginFile
)

// Lookup returns the non-empty trimmed value of key from the process
// environment, then the env file.
func (e Env) Lookup(key string) (string, bool) {
	value, _, ok := e.LookupWithOrigin(key)
	return value, ok
}

// LookupWithOrigin is Lookup that also reports which source supplied the
// value. When both are set and disagree it warns once per key, so a stale
// shell export is not silently used either.
func (e Env) LookupWithOrigin(key string) (string, EnvOrigin, bool) {
	if fromShell := strings.TrimSpace(e.Getenv(key)); fromShell != "" {
		e.WarnIfShellShadowsFile(key, fromShell)
		return fromShell, EnvOriginShell, true
	}
	if fromFile := strings.TrimSpace(e.File[key]); fromFile != "" {
		return fromFile, EnvOriginFile, true
	}
	return "", EnvOriginFile, false
}

// WarnIfShellShadowsFile warns once per key when a shell value shadows a
// different, non-empty value in the env file. A trailing `/` alone does not
// count as a difference.
func (e Env) WarnIfShellShadowsFile(key, fromShell string) {
	fromFile := strings.TrimSpace(e.File[key])
	if fromFile == "" || strings.TrimRight(fromFile, "/") == strings.TrimRight(strings.TrimSpace(fromShell), "/") {
		return
	}
	if _, warned := shadowWarned.LoadOrStore(key, true); warned {
		return
	}
	// Names the key only: values are often credentials.
	fmt.Fprintf(e.WarnWriter(), "warning: %s is set in both your shell and .env with different values; using the shell value. Unset it in your shell to use the .env value.\n", key)
}

var shadowWarned sync.Map

// ResolvePreferred resolves a setting from a CLI override, the process
// environment, then the env file. When the preferred name is unset but a
// removed alias is present, it returns an error of the form
// "{alias} is no longer supported; set {preferred}{hint}".
func (e Env) ResolvePreferred(preferred string, removed []string, cliOverride, replacementHint string) (string, bool, error) {
	if value := strings.TrimSpace(cliOverride); value != "" {
		return value, true, nil
	}
	if value, ok := e.Lookup(preferred); ok {
		return value, true, nil
	}
	for _, key := range removed {
		if _, ok := e.Lookup(key); ok {
			return "", false, fmt.Errorf("%s is no longer supported; set %s%s", key, preferred, replacementHint)
		}
	}
	return "", false, nil
}

// ForgetWarnings clears what the warn-once warnings have already said, so a
// test can see one again.
func ForgetWarnings() {
	shadowWarned.Clear()
	fileEndpointWarned.Clear()
}
