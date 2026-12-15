package mda

// Port of the TypeScript tests in crates/mda/src/compile/runtime.rs.
//
// compile_runtime_python_test.go holds the Python ones.
// `re_vendoring_leaves_unchanged_runtime_files_untouched` drives the Python
// layout in Rust; here it drives the TypeScript one, which shares the
// copy-if-changed behaviour under test.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const runtimeTestVersion = "1.2.3-test.4"

func runtimeTestWriteFile(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runtimeTestModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

func TestVendorTsRuntimeExportsRuntimeSubpath(t *testing.T) {
	source := t.TempDir()
	runtimeTestWriteFile(t, filepath.Join(source, "index.js"), "export {};\n")
	runtimeTestWriteFile(t, filepath.Join(source, "runtime", "index.js"), "export {};\n")

	out := t.TempDir()
	if err := vendorTypeScriptRuntime(source, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(filepath.Join(out, "package.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := parseSerdeJSON(string(contents))
	if err != nil {
		t.Fatal(err)
	}
	pkg, ok := parsed.(*OrderedObject)
	if !ok {
		t.Fatalf("package.json is not an object: %s", contents)
	}
	exports, ok := pkg.object("exports")
	if !ok {
		t.Fatalf("package.json has no exports object: %s", contents)
	}
	if got, _ := pkg.str("version"); got != runtimeTestVersion {
		t.Fatalf("version = %q, want %q", got, runtimeTestVersion)
	}
	if got, _ := exports.str("."); got != "./index.js" {
		t.Fatalf("exports[.] = %q", got)
	}
	if got, _ := exports.str("./runtime"); got != "./runtime/index.js" {
		t.Fatalf("exports[./runtime] = %q", got)
	}
	if info, err := os.Stat(filepath.Join(out, "runtime", "index.js")); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("runtime/index.js was not vendored: %v", err)
	}
	// Legacy channel / evals subpaths were removed from the public
	// package.json; the vendored copy must not resurrect them.
	if _, exists := exports.Get("./channels"); exists {
		t.Fatal("exports lists ./channels")
	}
	if _, exists := exports.Get("./evals"); exists {
		t.Fatal("exports lists ./evals")
	}
}

func TestCopyDirRecursiveNamesUnreadableSource(t *testing.T) {
	out := t.TempDir()
	missing := filepath.Join(out, "missing")

	err := copyDirRecursive(missing, out)
	if err == nil {
		t.Fatal("copying a missing directory succeeded")
	}
	// Rust's anyhow `to_string()` is the outermost context alone; the Go
	// error carries the OS error after it.
	if want := "failed to read " + missing + ": "; !strings.HasPrefix(err.Error(), want) {
		t.Fatalf("err = %q, want prefix %q", err, want)
	}
}

func TestReVendoringLeavesUnchangedRuntimeFilesUntouched(t *testing.T) {
	source := t.TempDir()
	runtimeTestWriteFile(t, filepath.Join(source, "index.js"), "// pkg\n")
	runtimeTestWriteFile(t, filepath.Join(source, "connectors", "index.js"), "// connectors\n")

	out := t.TempDir()
	if err := vendorTypeScriptRuntime(source, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	vendored := filepath.Join(out, "connectors", "index.js")
	manifest := filepath.Join(out, "package.json")
	mtimeBefore := runtimeTestModTime(t, vendored)
	manifestBefore := runtimeTestModTime(t, manifest)
	time.Sleep(20 * time.Millisecond)

	// A `mda dev` refresh re-vendors the tree; identical files must keep
	// their mtime so the LangGraph watcher does not restart the worker.
	if err := vendorTypeScriptRuntime(source, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestModTime(t, vendored); !got.Equal(mtimeBefore) {
		t.Fatalf("unchanged file was rewritten: mtime %v, was %v", got, mtimeBefore)
	}
	if got := runtimeTestModTime(t, manifest); !got.Equal(manifestBefore) {
		t.Fatalf("unchanged package.json was rewritten: mtime %v, was %v", got, manifestBefore)
	}

	runtimeTestWriteFile(t, filepath.Join(source, "connectors", "index.js"), "// changed\n")
	if err := vendorTypeScriptRuntime(source, out, runtimeTestVersion); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestModTime(t, vendored); got.Equal(mtimeBefore) {
		t.Fatal("changed file kept its mtime")
	}
	contents, err := os.ReadFile(vendored)
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "// changed\n" {
		t.Fatalf("vendored contents = %q", contents)
	}
}
