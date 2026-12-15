package mda

// Port of the Python tests in crates/mda/src/compile/runtime.rs.
//
// `re_vendoring_leaves_unchanged_runtime_files_untouched` drives the Python
// layout in Rust; compile_runtime_test.go carries its TypeScript counterpart,
// so the Python one has its own name here.

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func pyRuntimeTestDocument(t *testing.T, contents string) *tomlDocument {
	t.Helper()
	doc, err := parseTomlDocument(contents)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func pyRuntimeTestDependencies(t *testing.T, doc *tomlDocument) []string {
	t.Helper()
	array := tomlProjectDependencies(doc)
	if array == nil {
		t.Fatal("[project] dependencies is not an array")
	}
	deps := make([]string, 0, len(array.elems))
	for _, elem := range array.elems {
		dep, ok := elem.asString()
		if !ok {
			t.Fatalf("[project] dependencies has a non-string entry: %s", elem.display())
		}
		deps = append(deps, dep)
	}
	return deps
}

func pyRuntimeTestString(t *testing.T, doc *tomlDocument, key string) string {
	t.Helper()
	value, ok := doc.root.get("project").get(key).asString()
	if !ok {
		t.Fatalf("[project] %s is not a string", key)
	}
	return value
}

func TestVendorPyRuntimePreservesPackageMetadata(t *testing.T) {
	published := pyRuntimeTestDocument(t, depsTestReadSDKFile(t, "packages/pypi/pyproject.toml"))
	source := t.TempDir()
	runtimeTestWriteFile(t, filepath.Join(source, "__init__.py"), "")
	out := t.TempDir()
	if err := vendorPythonRuntime(source, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(filepath.Join(out, "pyproject.toml"))
	if err != nil {
		t.Fatal(err)
	}
	vendored := pyRuntimeTestDocument(t, string(contents))
	if got := pyRuntimeTestString(t, vendored, "version"); got != runtimeTestVersion {
		t.Errorf("vendored version = %q, want %q", got, runtimeTestVersion)
	}
	if got, want := pyRuntimeTestString(t, vendored, "requires-python"), pyRuntimeTestString(t, published, "requires-python"); got != want {
		t.Errorf("vendored requires-python = %q, published %q", got, want)
	}
	if got, want := pyRuntimeTestDependencies(t, vendored), pyRuntimeTestDependencies(t, published); !slices.Equal(got, want) {
		t.Errorf("vendored dependencies = %q\npublished %q", got, want)
	}
}

func TestVendorPyRuntimeCopiesPackageSubmodules(t *testing.T) {
	workspace := filepath.Join(depsTestSDKRoot, "packages", "pypi", "src", "managed_deepagents")
	if !isRegularFile(filepath.Join(workspace, "connectors", "__init__.py")) {
		t.Skipf("the managed-deepagents Python package is not in this checkout (%s)", workspace)
	}

	out := t.TempDir()
	if err := vendorPythonRuntime(workspace, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}

	pkg := filepath.Join(out, "managed_deepagents")
	for _, rel := range []string{"connectors/__init__.py", "connectors/mcp/load.py", "py.typed"} {
		if !isRegularFile(filepath.Join(pkg, filepath.FromSlash(rel))) {
			t.Errorf("managed_deepagents/%s was not vendored", rel)
		}
	}
	// Generated code imports the runtime modules under connectors/ directly,
	// so the package carries no top-level compatibility shims.
	for _, rel := range []string{"_binaries", "_connectors_manager.py", "_github_sandbox.py", "_langsmith_connector.py"} {
		if _, err := os.Lstat(filepath.Join(pkg, rel)); err == nil {
			t.Errorf("managed_deepagents/%s was vendored", rel)
		}
	}
}

func TestReVendoringLeavesUnchangedPythonRuntimeFilesUntouched(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "managed_deepagents")
	runtimeTestWriteFile(t, filepath.Join(pkg, "__init__.py"), "# pkg\n")
	runtimeTestWriteFile(t, filepath.Join(pkg, "connectors", "__init__.py"), "# connectors\n")

	out := t.TempDir()
	if err := vendorPythonRuntime(pkg, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	vendored := filepath.Join(out, "managed_deepagents", "connectors", "__init__.py")
	mtimeBefore := runtimeTestModTime(t, vendored)
	time.Sleep(20 * time.Millisecond)

	// A `mda dev` refresh re-vendors the tree; identical files must keep
	// their mtime so the LangGraph watcher does not restart the worker.
	if err := vendorPythonRuntime(pkg, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestModTime(t, vendored); !got.Equal(mtimeBefore) {
		t.Fatalf("unchanged file was rewritten: mtime %v, was %v", got, mtimeBefore)
	}

	runtimeTestWriteFile(t, filepath.Join(pkg, "connectors", "__init__.py"), "# changed\n")
	if err := vendorPythonRuntime(pkg, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestModTime(t, vendored); got.Equal(mtimeBefore) {
		t.Fatal("changed file kept its mtime")
	}
}

func TestVendorPyRuntimeSkipsCacheDirs(t *testing.T) {
	pkg := filepath.Join(t.TempDir(), "managed_deepagents")
	runtimeTestWriteFile(t, filepath.Join(pkg, "__init__.py"), "# pkg\n")
	runtimeTestWriteFile(t, filepath.Join(pkg, "connectors", "__init__.py"), "# connectors\n")
	runtimeTestWriteFile(t, filepath.Join(pkg, "__pycache__", "mod.cpython-311.pyc"), "cache")

	out := t.TempDir()
	if err := vendorPythonRuntime(pkg, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}

	if !isRegularFile(filepath.Join(out, "managed_deepagents", "connectors", "__init__.py")) {
		t.Error("managed_deepagents/connectors/__init__.py was not vendored")
	}
	if _, err := os.Lstat(filepath.Join(out, "managed_deepagents", "__pycache__")); err == nil {
		t.Error("managed_deepagents/__pycache__ was vendored")
	}
}
