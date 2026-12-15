package mda

// Port of crates/mda/src/python_extract.rs: the shared `python3` subprocess
// runner for AST-based Python extraction.
//
// Individual extractors live in python_extract/ as .py scripts, embedded
// unchanged from the Rust crate. Every script runs after the parse prelude,
// which parses the piped source into `tree` and reports a SyntaxError back
// rather than printing nothing — an empty result is indistinguishable from
// "this option is not configured", which is how a broken file used to deploy
// with defaults silently applied.
//
// A script's stdout is the extraction result and nothing else. Diagnostics
// travel out of band (the syntax-error exit code plus stderr) because scripts
// print authored values verbatim and must not be able to spell a diagnostic.

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"unicode/utf8"
)

// pythonParsePrelude is prepended to every extractor script: it binds the
// parsed source to `tree`.
//
//go:embed python_extract/prelude.py
var pythonParsePrelude string

// Extractor scripts.
var (
	//go:embed python_extract/model.py
	pythonScriptModel string
	// pythonScriptAgent is the combined agent name / model /
	// retired-memory-knob extraction (one subprocess).
	//
	//go:embed python_extract/agent.py
	pythonScriptAgent string
	// pythonScriptIdentitySummary is the combined identity auth + scope
	// extraction (one subprocess).
	//
	//go:embed python_extract/identity_summary.py
	pythonScriptIdentitySummary string
	// pythonScriptMemoryLayers is the root `memory` declaration scope extraction.
	//
	//go:embed python_extract/memory_layers.py
	pythonScriptMemoryLayers string
	//go:embed python_extract/channel_ingress.py
	pythonScriptChannelIngress string
)

// pythonSyntaxErrorExitCode is the exit code the prelude uses to report a
// SyntaxError, with `<line>:<column>:<message>` on stderr. 3 avoids python3's
// own codes — 1 for an uncaught exception, 2 for a usage error.
const pythonSyntaxErrorExitCode = 3

// pythonSyntaxErrorExitCodeBinding is the Python name the prelude reads the
// exit code from, so the code has one definition rather than one per language.
const pythonSyntaxErrorExitCodeBinding = "_MDA_SYNTAX_ERROR_EXIT_CODE"

// childStderrError is what a failed child process wrote to stderr, kept as its
// own link in the error chain so reporters can tell it apart from our messages.
type childStderrError string

func (e childStderrError) Error() string { return string(e) }

// childFailed is the error for a child process that exited unsuccessfully:
// message, caused by the child's stderr when it wrote any.
func childFailed(stderr []byte, message string) error {
	text := strings.TrimSpace(string(bytes.ToValidUTF8(stderr, []byte("�"))))
	if text == "" {
		return errors.New(message)
	}
	return fmt.Errorf("%s: %w", message, childStderrError(text))
}

// runPython runs an isolated python3 with source on stdin. started is false
// when the interpreter could not be run at all.
func runPython(source string, args ...string) (stdout, stderr []byte, exitCode int, err error) {
	command := isolatedPython3(args...)
	command.Stdin = strings.NewReader(source)
	var out, errOut bytes.Buffer
	command.Stdout, command.Stderr = &out, &errOut
	runErr := command.Run()
	var exit *exec.ExitError
	switch {
	case runErr == nil:
		return out.Bytes(), errOut.Bytes(), 0, nil
	case errors.As(runErr, &exit):
		return out.Bytes(), errOut.Bytes(), exit.ExitCode(), nil
	default:
		return nil, nil, 0, runErr
	}
}

// runPythonExtractor runs script over source and returns its trimmed stdout;
// found is false when the script printed nothing (the value it looks for is
// absent or dynamic).
//
// fileLabel names the file source was read from and purpose describes what is
// being read; both appear in error messages. An unusable interpreter, a
// crashing script, and a syntax error in source are all hard errors: these
// extractors decide deploy configuration, so guessing a default would deploy
// something the author did not write.
func runPythonExtractor(script, source, fileLabel, purpose string) (output string, found bool, err error) {
	program := fmt.Sprintf("%s = %d\n%s\n%s", pythonSyntaxErrorExitCodeBinding, pythonSyntaxErrorExitCode, pythonParsePrelude, script)
	python := python3Program()
	stdout, stderr, exitCode, err := runPython(source, "-c", program)
	if err != nil {
		return "", false, fmt.Errorf("failed to run %s to read %s from %s (is Python 3 installed?): %w", python, purpose, fileLabel, err)
	}
	if exitCode == pythonSyntaxErrorExitCode {
		return "", false, pythonSyntaxError(fileLabel, strings.TrimSpace(string(stderr)))
	}
	if exitCode != 0 {
		return "", false, childFailed(stderr, fmt.Sprintf("%s failed to read %s from %s", python, purpose, fileLabel))
	}
	if !utf8.Valid(stdout) {
		return "", false, fmt.Errorf("reading %s from %s returned non-UTF-8 output", purpose, fileLabel)
	}
	text := strings.TrimSpace(string(stdout))
	return text, text != "", nil
}

// pythonSyntaxError renders the `<line>:<column>:<message>` report the prelude
// writes to stderr the same way TypeScript parse errors are rendered:
// `failed to parse <file>:<line>:<column>: <message>`.
func pythonSyntaxError(fileLabel, report string) error {
	parts := strings.SplitN(report, ":", 3)
	if len(parts) == 3 {
		return fmt.Errorf("failed to parse %s:%s:%s: %s", fileLabel, parts[0], parts[1], parts[2])
	}
	return fmt.Errorf("failed to parse %s: %s", fileLabel, report)
}
