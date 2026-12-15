package mda

// Port of crates/mda/src/toolchain.rs: resolve host toolchain binaries for
// subprocesses.
//
// Windows `CreateProcess` does not honor `PATHEXT` the way shells do: a bare
// `npm` looks for `npm.exe` only, while Node ships `npm.cmd`. The same applies
// to `npx` and npm `.bin` shims (`tsx.cmd`). Python 3 is usually installed as
// `python.exe` with no `python3.exe`. This file picks working program names
// so the spawn sites stay OS-agnostic.

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// toolProbeTimeout bounds a one-line question asked of a local tool.
const toolProbeTimeout = 30 * time.Second

// python3Candidates are the interpreter names to try, in order.
func python3Candidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"python3", "python"}
	}
	return []string{"python3"}
}

// python3Program is the resolved Python 3 program name (also useful in error
// messages): the first candidate whose `--version` succeeds, else the first
// candidate.
var python3Program = sync.OnceValue(func() string {
	candidates := python3Candidates()
	for _, candidate := range candidates {
		if probeVersion(candidate) {
			return candidate
		}
	}
	return candidates[0]
})

func probeVersion(program string) bool {
	return exec.Command(program, "--version").Run() == nil
}

// python3Available reports whether a working Python 3 interpreter is on PATH.
func python3Available() bool { return probeVersion(python3Program()) }

// isolatedPython3 is `python3 -I` for scripts that only parse project source:
// the working directory, PYTHON* env, and user site can't shadow the stdlib
// modules they import, so project files never run inside them.
func isolatedPython3(args ...string) *exec.Cmd {
	return exec.Command(python3Program(), append([]string{"-I"}, args...)...)
}

// npmCandidates are the npm program names to try, in order. Node's Windows
// install ships npm.cmd, which a bare `npm` does not find.
func npmCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"npm.cmd", "npm"}
	}
	return []string{"npm"}
}

// npmProgram is the program name used for npm spawns (also useful in error
// messages): the first candidate whose `--version` succeeds, else the first
// candidate.
var npmProgram = sync.OnceValue(func() string {
	candidates := npmCandidates()
	for _, candidate := range candidates {
		if probeVersion(candidate) {
			return candidate
		}
	}
	return candidates[0]
})

func firstWorking(candidates []string) string {
	for _, candidate := range candidates {
		if probeVersion(candidate) {
			return candidate
		}
	}
	return candidates[0]
}

func nodeCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"node.exe", "node"}
	}
	return []string{"node"}
}

func npxCandidates() []string {
	if runtime.GOOS == "windows" {
		return []string{"npx.cmd", "npx"}
	}
	return []string{"npx"}
}

// nodeProgram and npxProgram are the program names used for node and npx
// spawns: the first candidate whose `--version` succeeds, else the first.
var (
	nodeProgram = sync.OnceValue(func() string { return firstWorking(nodeCandidates()) })
	npxProgram  = sync.OnceValue(func() string { return firstWorking(npxCandidates()) })
)

func uvAvailable() bool { return probeVersion("uv") }

// pythonPipAvailableFor reports whether `python -m pip` works.
func pythonPipAvailableFor(python string) bool {
	return exec.Command(python, "-m", "pip", "--version").Run() == nil
}

// npmBinCandidates are the names an npm `.bin` shim may have.
func npmBinCandidates(binDir, name string) []string {
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(binDir, name+".cmd"),
			filepath.Join(binDir, name+".exe"),
			filepath.Join(binDir, name),
		}
	}
	return []string{filepath.Join(binDir, name)}
}

// npmBin is the npm `.bin` shim for name, if one exists.
func npmBin(binDir, name string) (string, bool) {
	for _, candidate := range npmBinCandidates(binDir, name) {
		if isRegularFile(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func venvInterpreterCandidates(venv string) []string {
	if runtime.GOOS == "windows" {
		return []string{
			filepath.Join(venv, "Scripts", "python.exe"),
			filepath.Join(venv, "Scripts", "python3.exe"),
		}
	}
	return []string{filepath.Join(venv, "bin", "python"), filepath.Join(venv, "bin", "python3")}
}

// venvPython is the usable interpreter of a virtualenv, if it has one.
func venvPython(venv string) (string, bool) {
	for _, candidate := range venvInterpreterCandidates(venv) {
		if isRegularFile(candidate) && probeVersion(candidate) {
			return candidate, true
		}
	}
	return "", false
}

// projectPython is the interpreter of the project's virtualenv: `.venv` in
// the project, then `$VIRTUAL_ENV`.
func projectPython(root string) (string, error) {
	return resolveProjectPython(root, os.Getenv("VIRTUAL_ENV"))
}

func resolveProjectPython(root, virtualEnv string) (string, error) {
	if python, ok := venvPython(filepath.Join(root, ".venv")); ok {
		return python, nil
	}
	if virtualEnv != "" {
		if python, ok := venvPython(virtualEnv); ok {
			return python, nil
		}
	}
	return "", fmt.Errorf(
		"no usable Python virtualenv for connector discovery\n"+
			"Looked for %s and $VIRTUAL_ENV.\n"+
			"Run `uv sync` so `.venv` exists, or invoke `mda` via `uv run`.",
		filepath.Join(root, ".venv"))
}

// pythonForEmit is the interpreter that runs the connector and channel emit
// scripts: the project's virtualenv, else a venv created beside the build.
func pythonForEmit(projectRoot, outDir string) (string, error) {
	if python, err := projectPython(projectRoot); err == nil {
		return python, nil
	}
	return isolatedEmitPython(outDir)
}

const pythonEmitVenvDir = ".mda-emit-venv"

// emitVenvDir is the emit venv for a build: a sibling of the build
// directory, so a full build's clear does not remove it.
func emitVenvDir(outDir string) string {
	return filepath.Join(filepath.Dir(outDir), pythonEmitVenvDir)
}

func isolatedEmitPython(outDir string) (string, error) {
	venv := emitVenvDir(outDir)
	if python, ok := venvPython(venv); ok {
		return python, nil
	}
	if err := createIsolatedVenv(venv); err != nil {
		return "", err
	}
	if python, ok := venvPython(venv); ok {
		return python, nil
	}
	return "", fmt.Errorf("created isolated emit venv at %s but found no usable interpreter", venv)
}

func createIsolatedVenv(venv string) error {
	if _, err := os.Lstat(venv); err == nil {
		if err := os.RemoveAll(venv); err != nil {
			return fmt.Errorf("failed to replace %s: %w", venv, err)
		}
	}
	if err := os.MkdirAll(filepath.Dir(venv), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(venv), err)
	}
	if uvAvailable() {
		if exec.Command("uv", "venv", "--python", python3Program(), venv).Run() == nil {
			return nil
		}
	}
	const hint = "Run `uv sync` so `.venv` exists, or invoke `mda` via `uv run`."
	output, err := exec.Command(python3Program(), "-m", "venv", venv).CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &exit):
		return fmt.Errorf("failed to create isolated emit venv at %s\n%s\n%s", venv, output, hint)
	}
	return fmt.Errorf("failed to create isolated emit venv at %s\n%s: %w", venv, hint, err)
}
