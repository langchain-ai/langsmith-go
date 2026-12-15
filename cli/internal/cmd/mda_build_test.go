package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func writeMDABuildFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

// typeScriptBuildProject is a TypeScript project with no package.json, so the
// build needs no npm, and managed-deepagents installed in node_modules.
func typeScriptBuildProject(t *testing.T) string {
	t.Helper()
	for _, name := range []string{"MDA_INSTALL_CHANNEL", "MDA_BUNDLED_RUNTIME_PATH", "MDA_RUNTIME_VERSION", "MDA_LANGGRAPH_API_VERSION"} {
		old, set := os.LookupEnv(name)
		os.Unsetenv(name)
		if set {
			t.Cleanup(func() { os.Setenv(name, old) })
		}
	}
	// The build reports the project by its resolved path.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeMDABuildFile(t, root, "agent.ts", "import { defineDeepAgent } from \"managed-deepagents\";\n"+
		"export const agent = defineDeepAgent({ name: \"build-agent\" });\n")
	writeMDABuildFile(t, root, "instructions.md", "Be helpful.\n")
	writeMDABuildFile(t, root, "node_modules/managed-deepagents/package.json", `{"name":"managed-deepagents","version":"1.2.3"}`)
	writeMDABuildFile(t, root, "node_modules/managed-deepagents/dist/index.js", "// runtime\n")
	writeMDABuildFile(t, root, "node_modules/managed-deepagents/dist/runtime/index.js", "// runtime entry\n")
	return root
}

// A TypeScript project is compiled here, with the runtime the project
// installed, and the summary goes to stderr.
func TestMDABuildCompilesATypeScriptProject(t *testing.T) {
	root := typeScriptBuildProject(t)
	out, err := executeCommand(t, "mda", "build", root)
	if err != nil {
		t.Fatalf("mda build: %v\n%s", err, out)
	}
	build := filepath.Join(root, ".mda", "build")
	for _, want := range []string{"Managed app compiled", build, "mda dev " + root, "mda deploy " + root} {
		if !strings.Contains(out, want) {
			t.Errorf("summary is missing %q:\n%s", want, out)
		}
	}
	for _, rel := range []string{".mda-build", "agent.ts", "_mda_entry.ts", "langgraph.json", "__runtime__/runtime/index.js"} {
		if _, err := os.Stat(filepath.Join(build, rel)); err != nil {
			t.Errorf("build is missing %s: %v", rel, err)
		}
	}
	vendored, err := os.ReadFile(filepath.Join(build, "__runtime__", "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(vendored), `"version": "1.2.3"`) {
		t.Errorf("vendored runtime does not carry the installed version:\n%s", vendored)
	}
}

func TestMDABuildWritesToOut(t *testing.T) {
	root := typeScriptBuildProject(t)
	target := filepath.Join(t.TempDir(), "out")
	t.Chdir(root)
	out, err := executeCommand(t, "mda", "build", "--out", target)
	if err != nil {
		t.Fatalf("mda build --out: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(target, "langgraph.json")); err != nil {
		t.Errorf("--out was not built: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, ".mda", "build")); err == nil {
		t.Error("the default build directory was written despite --out")
	}
	if !strings.Contains(out, "│  mda dev\n") {
		t.Errorf("summary for the current directory should name plain `mda dev`:\n%s", out)
	}
}

// The build never empties a directory it did not write.
func TestMDABuildRefusesTheProjectDirectory(t *testing.T) {
	root := typeScriptBuildProject(t)
	_, err := executeCommand(t, "mda", "build", root, "--out", root)
	if err == nil || !strings.Contains(err.Error(), "refusing to build into the project directory") {
		t.Fatalf("err = %v, want a refusal", err)
	}
	if _, statErr := os.Stat(filepath.Join(root, "agent.ts")); statErr != nil {
		t.Errorf("the project was touched: %v", statErr)
	}
}

func TestMDABuildNeedsTheRuntimeInstalled(t *testing.T) {
	root := typeScriptBuildProject(t)
	if err := os.RemoveAll(filepath.Join(root, "node_modules")); err != nil {
		t.Fatal(err)
	}
	_, err := executeCommand(t, "mda", "build", root)
	if err == nil || !strings.Contains(err.Error(), "managed-deepagents is not installed") || !strings.Contains(err.Error(), "npm install") {
		t.Fatalf("err = %v, want a not-installed message", err)
	}
}

func TestMDABuildReportsADirectoryThatIsNotAProject(t *testing.T) {
	_, err := executeCommand(t, "mda", "build", t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Fatalf("err = %v, want not-a-project", err)
	}
}

// pythonBuildProject is a Python project with managed-deepagents installed
// in its virtualenv, the way `uv sync` leaves it.
func pythonBuildProject(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 is not available")
	}
	for _, name := range []string{"MDA_INSTALL_CHANNEL", "MDA_BUNDLED_RUNTIME_PATH", "MDA_RUNTIME_VERSION", "MDA_LANGGRAPH_API_VERSION", "MDA_PYTHON_VERSION", "VIRTUAL_ENV"} {
		old, set := os.LookupEnv(name)
		os.Unsetenv(name)
		if set {
			t.Cleanup(func() { os.Setenv(name, old) })
		}
	}
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeMDABuildFile(t, root, "agent.py", "from managed_deepagents import define_deep_agent\n\n"+
		"agent = define_deep_agent(name=\"build-agent\")\n")
	writeMDABuildFile(t, root, "instructions.md", "Be helpful.\n")
	site := filepath.Join(".venv", "lib", "python3.12", "site-packages")
	writeMDABuildFile(t, root, filepath.Join(site, "managed_deepagents", "__init__.py"), "")
	writeMDABuildFile(t, root, filepath.Join(site, "managed_deepagents", "runtime.py"), "# runtime\n")
	writeMDABuildFile(t, root, filepath.Join(site, "managed_deepagents-1.2.3.dist-info", "METADATA"),
		"Metadata-Version: 2.4\nName: managed-deepagents\nVersion: 1.2.3\n\nA description.\n")
	return root
}

// A Python project is compiled here too, with the runtime installed in the
// project's virtualenv; nothing is handed to the packaged mda.
func TestMDABuildCompilesAPythonProject(t *testing.T) {
	root := pythonBuildProject(t)
	t.Setenv(envMDABin, filepath.Join(root, "no-such-mda"))
	out, err := executeCommand(t, "mda", "build", root)
	if err != nil {
		t.Fatalf("mda build: %v\n%s", err, out)
	}
	build := filepath.Join(root, ".mda", "build")
	if !strings.Contains(out, "Managed app compiled") || !strings.Contains(out, build) {
		t.Errorf("summary does not report the build:\n%s", out)
	}
	for _, rel := range []string{".mda-build", "agent.py", "_mda_entry.py", "langgraph.json", "pyproject.toml", "__runtime__/managed_deepagents/runtime.py"} {
		if _, err := os.Stat(filepath.Join(build, filepath.FromSlash(rel))); err != nil {
			t.Errorf("build is missing %s: %v", rel, err)
		}
	}
	vendored, err := os.ReadFile(filepath.Join(build, "__runtime__", "pyproject.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(vendored), `version = "1.2.3"`) {
		t.Errorf("vendored runtime does not carry the installed version:\n%s", vendored)
	}
}

func TestMDABuildNeedsThePythonRuntimeInstalled(t *testing.T) {
	root := pythonBuildProject(t)
	if err := os.RemoveAll(filepath.Join(root, ".venv")); err != nil {
		t.Fatal(err)
	}
	_, err := executeCommand(t, "mda", "build", root)
	if err == nil || !strings.Contains(err.Error(), "managed-deepagents is not installed") || !strings.Contains(err.Error(), "uv sync") {
		t.Fatalf("err = %v, want a not-installed message", err)
	}
}
