package mda

// Port of the tests in crates/mda/src/toolchain.rs.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// toolchainTestWriteUsableVenvInterpreter gives venv an interpreter that
// answers `--version`, and returns its path.
func toolchainTestWriteUsableVenvInterpreter(t *testing.T, venv string) string {
	t.Helper()
	python := venvInterpreterCandidates(venv)[0]
	if err := os.MkdirAll(filepath.Dir(python), 0o755); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.WriteFile(python, []byte("#!/bin/sh\necho Python 3.11.0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		return python
	}
	// Windows runs no shell script as `python.exe`, so the stand-in is a copy
	// of the host interpreter.
	if !python3Available() {
		t.Skip("python3 is not available")
	}
	output, err := exec.Command(python3Program(), "-c", "import sys; print(sys.executable)").Output()
	if err != nil {
		t.Fatalf("host python executable lookup failed: %v", err)
	}
	host, err := os.ReadFile(strings.TrimSpace(string(output)))
	if err != nil {
		t.Fatalf("read host python: %v", err)
	}
	if err := os.WriteFile(python, host, 0o755); err != nil {
		t.Fatalf("copy host python into test venv: %v", err)
	}
	return python
}

// toolchainTestWriteVenvPython gives venv an interpreter file; an unusable
// one is empty, so it exists but cannot run.
func toolchainTestWriteVenvPython(t *testing.T, venv string, usable bool) string {
	t.Helper()
	if usable {
		return toolchainTestWriteUsableVenvInterpreter(t, venv)
	}
	python := venvInterpreterCandidates(venv)[0]
	if err := os.MkdirAll(filepath.Dir(python), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(python, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	return python
}

func toolchainTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func toolchainTestUnder(path, dir string) bool {
	return strings.HasPrefix(path, dir+string(filepath.Separator))
}

func TestIsolatedPythonIgnoresModulesInTheWorkingDirectory(t *testing.T) {
	if !python3Available() {
		t.Skip("python3 is not available")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "ast.py"), []byte("raise SystemExit('project code ran')\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	command := isolatedPython3("-c", "import ast; print(ast.parse('x').body[0].value.id)")
	command.Dir = dir
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	if got := strings.TrimSpace(string(output)); got != "x" {
		t.Errorf("output = %q, want %q", got, "x")
	}
}

func TestNpmCandidatesPreferCmdOnWindows(t *testing.T) {
	candidates := npmCandidates()
	if runtime.GOOS == "windows" {
		if candidates[0] != "npm.cmd" || !slices.Contains(candidates, "npm") {
			t.Errorf("npmCandidates = %q, want npm.cmd first and npm among them", candidates)
		}
	} else if !slices.Equal(candidates, []string{"npm"}) {
		t.Errorf("npmCandidates = %q, want [npm]", candidates)
	}
}

func TestNpxCandidatesPreferCmdOnWindows(t *testing.T) {
	candidates := npxCandidates()
	if runtime.GOOS == "windows" {
		if candidates[0] != "npx.cmd" {
			t.Errorf("npxCandidates = %q, want npx.cmd first", candidates)
		}
	} else if !slices.Equal(candidates, []string{"npx"}) {
		t.Errorf("npxCandidates = %q, want [npx]", candidates)
	}
}

func TestPython3CandidatesIncludePythonOnWindows(t *testing.T) {
	candidates := python3Candidates()
	if candidates[0] != "python3" {
		t.Errorf("python3Candidates = %q, want python3 first", candidates)
	}
	if runtime.GOOS == "windows" {
		if !slices.Contains(candidates, "python") {
			t.Errorf("python3Candidates = %q, want python among them", candidates)
		}
	} else if !slices.Equal(candidates, []string{"python3"}) {
		t.Errorf("python3Candidates = %q, want [python3]", candidates)
	}
}

func TestNpmBinPrefersCmdOnWindows(t *testing.T) {
	binDir := filepath.Join("node_modules", ".bin")
	candidates := npmBinCandidates(binDir, "tsx")
	if runtime.GOOS == "windows" {
		if want := filepath.Join(binDir, "tsx.cmd"); candidates[0] != want {
			t.Errorf("npmBinCandidates = %q, want %s first", candidates, want)
		}
	} else if want := []string{filepath.Join(binDir, "tsx")}; !slices.Equal(candidates, want) {
		t.Errorf("npmBinCandidates = %q, want %q", candidates, want)
	}
}

func TestResolvedProgramsAreCachedCandidates(t *testing.T) {
	if !slices.Contains(npmCandidates(), npmProgram()) {
		t.Errorf("npmProgram %q is not one of %q", npmProgram(), npmCandidates())
	}
	if !slices.Contains(npxCandidates(), npxProgram()) {
		t.Errorf("npxProgram %q is not one of %q", npxProgram(), npxCandidates())
	}
	if !slices.Contains(python3Candidates(), python3Program()) {
		t.Errorf("python3Program %q is not one of %q", python3Program(), python3Candidates())
	}
}

func TestProjectPythonPrefersDotVenvOverVirtualEnv(t *testing.T) {
	root := t.TempDir()
	want := toolchainTestWriteVenvPython(t, filepath.Join(root, ".venv"), true)
	other := toolchainTestWriteVenvPython(t, filepath.Join(root, "other-env"), true)
	resolved, err := resolveProjectPython(root, filepath.Join(root, "other-env"))
	if err != nil {
		t.Fatalf("project .venv: %v", err)
	}
	if resolved != want || resolved == other {
		t.Errorf("resolved %s, want %s", resolved, want)
	}
}

func TestProjectPythonUsesVirtualEnvWhenDotVenvIsMissing(t *testing.T) {
	root := t.TempDir()
	env := filepath.Join(root, "custom-env")
	want := toolchainTestWriteVenvPython(t, env, true)
	resolved, err := resolveProjectPython(root, env)
	if err != nil {
		t.Fatalf("VIRTUAL_ENV: %v", err)
	}
	if resolved != want {
		t.Errorf("resolved %s, want %s", resolved, want)
	}
}

func TestProjectPythonSkipsUnusableDotVenvForVirtualEnv(t *testing.T) {
	root := t.TempDir()
	toolchainTestWriteVenvPython(t, filepath.Join(root, ".venv"), false)
	env := filepath.Join(root, "active-env")
	want := toolchainTestWriteVenvPython(t, env, true)
	resolved, err := resolveProjectPython(root, env)
	if err != nil {
		t.Fatalf("working VIRTUAL_ENV after stale .venv: %v", err)
	}
	if resolved != want {
		t.Errorf("resolved %s, want %s", resolved, want)
	}
}

func TestProjectPythonDoesNotFallBackToPathPython(t *testing.T) {
	root := t.TempDir()
	toolchainTestWriteVenvPython(t, filepath.Join(root, ".venv"), false)
	resolved, err := resolveProjectPython(root, "")
	if err == nil {
		t.Fatalf("resolved %s, want an error", resolved)
	}
	message := err.Error()
	if !strings.Contains(message, "no usable Python virtualenv") {
		t.Errorf("unexpected error: %s", message)
	}
	if !strings.Contains(message, "uv sync") {
		t.Errorf("expected uv sync guidance, got: %s", message)
	}
	if strings.Contains(message, python3Program()) {
		t.Errorf("must not silently fall back to PATH python, got: %s", message)
	}
}

func TestPythonForEmitPrefersProjectVenv(t *testing.T) {
	root := t.TempDir()
	want := toolchainTestWriteVenvPython(t, filepath.Join(root, ".venv"), true)
	outDir := filepath.Join(root, "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := pythonForEmit(root, outDir)
	if err != nil {
		t.Fatalf("project venv: %v", err)
	}
	if resolved != want {
		t.Errorf("resolved %s, want %s", resolved, want)
	}
	if toolchainTestExists(emitVenvDir(outDir)) {
		t.Errorf("an isolated emit venv was created at %s", emitVenvDir(outDir))
	}
	if toolchainTestExists(filepath.Join(outDir, pythonEmitVenvDir)) {
		t.Error("an emit venv was created inside the build directory")
	}
}

func TestPythonForEmitCreatesIsolatedVenvWhenProjectEnvIsMissing(t *testing.T) {
	if !uvAvailable() && !python3Available() {
		t.Skip("no uv or python3 to create an emit venv")
	}
	// An active virtualenv would be reused instead of creating one.
	t.Setenv("VIRTUAL_ENV", "")
	root := t.TempDir()
	outDir := filepath.Join(root, "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	python, err := pythonForEmit(root, outDir)
	if err != nil {
		t.Fatalf("isolated emit venv: %v", err)
	}
	venv := emitVenvDir(outDir)
	if !toolchainTestUnder(python, venv) {
		t.Errorf("expected interpreter under isolated emit venv %s, got %s", venv, python)
	}
	if toolchainTestUnder(python, outDir) {
		t.Errorf("emit venv must live outside the build directory, got %s", python)
	}
	if !probeVersion(python) {
		t.Errorf("%s does not answer --version", python)
	}
	again, err := pythonForEmit(root, outDir)
	if err != nil {
		t.Fatalf("reuse emit venv: %v", err)
	}
	if again != python {
		t.Errorf("second resolution gave %s, want the reused %s", again, python)
	}
}
