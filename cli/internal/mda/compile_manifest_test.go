package mda

// Port of the TypeScript/npm tests in crates/mda/src/compile/manifest.rs.
//
// compile_manifest_python_test.go holds the pyproject.toml tests. Not ported:
// the live-npm lockfile test (these tests stay offline).

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// manifestTestStubLockfileContents is the placeholder lockfile the Rust tests
// write instead of calling the npm registry (`write_stub_lockfile`): a
// minimal lockfileVersion 3 document without registry packages.
const manifestTestStubLockfileContents = "{\n  \"name\": \"mda-test-stub\",\n  \"lockfileVersion\": 3,\n  \"requires\": true,\n  \"packages\": {\n    \"\": {\n      \"name\": \"mda-test-stub\"\n    }\n  }\n}\n"

// manifestTestStubLockfile is the Rust tests' `write_stub_lockfile`.
func manifestTestStubLockfile(_ context.Context, outDir string, pkg []byte) error {
	if err := os.WriteFile(filepath.Join(outDir, "package-lock.json"), []byte(manifestTestStubLockfileContents), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, lockInputMarker), pkg, 0o644)
}

// manifestTestFailingLockfile fails the test when the lockfile would be
// regenerated.
func manifestTestFailingLockfile(t *testing.T) lockfileGenerator {
	return func(context.Context, string, []byte) error {
		t.Helper()
		t.Fatal("generateLockfile regenerated a lockfile that matches its marker")
		return nil
	}
}

func manifestTestGenerateLockfile(t *testing.T, outDir string) {
	t.Helper()
	if err := generateLockfile(context.Background(), outDir, manifestTestStubLockfile); err != nil {
		t.Fatalf("generateLockfile: %v", err)
	}
}

func manifestTestWriteFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func manifestTestReadFile(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func manifestTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func manifestTestObject(t *testing.T, text string) *OrderedObject {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatalf("parseSerdeJSON(%q): %v", text, err)
	}
	object, ok := value.(*OrderedObject)
	if !ok {
		t.Fatalf("%q is not a JSON object", text)
	}
	return object
}

// manifestTestAssertJSON asserts that value equals the JSON text want.
func manifestTestAssertJSON(t *testing.T, value any, want string) {
	t.Helper()
	got, err := serdeJSONPretty(value)
	if err != nil {
		t.Fatalf("serdeJSONPretty: %v", err)
	}
	parsed, err := parseSerdeJSON(want)
	if err != nil {
		t.Fatalf("parseSerdeJSON(%q): %v", want, err)
	}
	wantPretty, err := serdeJSONPretty(parsed)
	if err != nil {
		t.Fatalf("serdeJSONPretty: %v", err)
	}
	if got != wantPretty {
		t.Fatalf("got:\n%s\nwant:\n%s", got, wantPretty)
	}
}

func TestGenerateLockfileRerunsWhenALocalPackageManifestChanges(t *testing.T) {
	outDir := t.TempDir()
	manifestTestWriteFile(t, outDir, "package.json", `{"name":"x","workspaces":["__local__/dep"]}`)
	manifestTestWriteFile(t, outDir, "__local__/dep/package.json", `{"name":"dep"}`)
	manifestTestGenerateLockfile(t, outDir)
	lockPath := filepath.Join(outDir, "package-lock.json")
	if err := os.WriteFile(lockPath, []byte("sentinel"), 0o644); err != nil {
		t.Fatal(err)
	}

	manifestTestGenerateLockfile(t, outDir)
	if got := manifestTestReadFile(t, lockPath); got != "sentinel" {
		t.Fatalf("lockfile = %q, want it left alone", got)
	}

	manifestTestWriteFile(t, outDir, "__local__/dep/package.json", `{"name":"dep","dependencies":{"zod":"^3.0.0"}}`)
	manifestTestGenerateLockfile(t, outDir)
	if got := manifestTestReadFile(t, lockPath); got == "sentinel" {
		t.Fatal("lockfile was not regenerated after a local package manifest changed")
	}
}

func TestGenerateLockfileSkipsWhenPackageJsonMatchesMarker(t *testing.T) {
	outDir := t.TempDir()
	pkg := `{"name":"x","private":true,"dependencies":{}}`
	manifestTestWriteFile(t, outDir, "package.json", pkg)
	manifestTestWriteFile(t, outDir, "package-lock.json", "{\"lockfileVersion\":3}\n")
	manifestTestWriteFile(t, outDir, lockInputMarker, pkg)
	lockBefore := manifestTestReadFile(t, filepath.Join(outDir, "package-lock.json"))

	// Would fail if it tried to materialize a lockfile for this manifest.
	if err := generateLockfile(context.Background(), outDir, manifestTestFailingLockfile(t)); err != nil {
		t.Fatalf("generateLockfile: %v", err)
	}

	if got := manifestTestReadFile(t, filepath.Join(outDir, "package-lock.json")); got != lockBefore {
		t.Fatalf("lockfile = %q, want %q", got, lockBefore)
	}
}

func TestGenerateLockfileStubsUnderTestsWithoutLiveNpm(t *testing.T) {
	outDir := t.TempDir()
	pkg := `{"name":"x","private":true,"dependencies":{"langchain":"^1.0.0"}}`
	manifestTestWriteFile(t, outDir, "package.json", pkg)

	manifestTestGenerateLockfile(t, outDir)

	lock := manifestTestReadFile(t, filepath.Join(outDir, "package-lock.json"))
	if !strings.Contains(lock, "mda-test-stub") {
		t.Fatalf("lockfile is not the stub: %q", lock)
	}
	if strings.Contains(lock, "node_modules/langchain") {
		t.Fatalf("stub lockfile resolved a registry package: %q", lock)
	}
	if got := manifestTestReadFile(t, filepath.Join(outDir, lockInputMarker)); got != pkg {
		t.Fatalf("marker = %q, want %q", got, pkg)
	}
}

// An older CLI let npm regenerate into a copied shrinkwrap and then recorded
// the marker, so a matching marker can vouch for a stale package lock.
func TestGenerateLockfileRegeneratesAfterRemovingAStaleShrinkwrap(t *testing.T) {
	outDir := t.TempDir()
	pkg := `{"name":"x","private":true,"dependencies":{}}`
	manifestTestWriteFile(t, outDir, "package.json", pkg)
	manifestTestWriteFile(t, outDir, "package-lock.json", "stale\n")
	manifestTestWriteFile(t, outDir, lockInputMarker, pkg)
	manifestTestWriteFile(t, outDir, "npm-shrinkwrap.json", "{\"lockfileVersion\":3}\n")

	manifestTestGenerateLockfile(t, outDir)

	if manifestTestExists(filepath.Join(outDir, "npm-shrinkwrap.json")) {
		t.Fatal("npm-shrinkwrap.json was not removed")
	}
	lock := manifestTestReadFile(t, filepath.Join(outDir, "package-lock.json"))
	if !strings.Contains(lock, "mda-test-stub") {
		t.Fatalf("lockfile was not regenerated: %q", lock)
	}
	if got := manifestTestReadFile(t, filepath.Join(outDir, lockInputMarker)); got != pkg {
		t.Fatalf("marker = %q, want %q", got, pkg)
	}
}

func TestEnsureWorkspaceAddsArrayEntry(t *testing.T) {
	object := NewOrderedObject()
	ensureWorkspace(object, runtimeDir)
	workspaces, _ := object.Get("workspaces")
	manifestTestAssertJSON(t, workspaces, `["__runtime__"]`)
}

func TestEnsureWorkspaceMergesIntoExistingArray(t *testing.T) {
	object := manifestTestObject(t, `{"workspaces":["packages/*"]}`)
	ensureWorkspace(object, runtimeDir)
	workspaces, _ := object.Get("workspaces")
	manifestTestAssertJSON(t, workspaces, `["packages/*", "__runtime__"]`)
}

func TestEnsureWorkspaceMergesIntoPackagesObject(t *testing.T) {
	object := manifestTestObject(t, `{"workspaces":{"packages":["packages/*"]}}`)
	ensureWorkspace(object, runtimeDir)
	workspaces, _ := object.Get("workspaces")
	manifestTestAssertJSON(t, workspaces, `{"packages": ["packages/*", "__runtime__"]}`)
}

func TestLangsmithOverrideMirrorsTheDirectDependency(t *testing.T) {
	manifest := manifestTestObject(t, `{
		"dependencies": { "langsmith": "^0.8.9", "zod": "^4.0.0" },
		"overrides": { "other": "1.0.0" }
	}`)
	if err := ensureLangsmithNpmOverride(manifest); err != nil {
		t.Fatal(err)
	}
	overrides, ok := manifest.object("overrides")
	if !ok {
		t.Fatal("overrides is not an object")
	}
	if got, ok := overrides.str("langsmith"); !ok || got != "^0.8.9" {
		t.Fatalf("overrides.langsmith = %q, %v", got, ok)
	}
	if got, ok := overrides.str("other"); !ok || got != "1.0.0" {
		t.Fatalf("overrides.other = %q, %v", got, ok)
	}
}

func TestLangsmithOverrideIsANoopWithoutTheDependency(t *testing.T) {
	manifest := manifestTestObject(t, `{ "dependencies": { "zod": "^4.0.0" } }`)
	if err := ensureLangsmithNpmOverride(manifest); err != nil {
		t.Fatal(err)
	}
	if _, exists := manifest.Get("overrides"); exists {
		t.Fatal("overrides was added without a langsmith dependency")
	}
}

func TestLangsmithOverrideReplacesAStaleOverride(t *testing.T) {
	manifest := manifestTestObject(t, `{
		"dependencies": { "langsmith": "^0.8.9" },
		"overrides": { "langsmith": "^0.7.16" }
	}`)
	if err := ensureLangsmithNpmOverride(manifest); err != nil {
		t.Fatal(err)
	}
	overrides, ok := manifest.object("overrides")
	if !ok {
		t.Fatal("overrides is not an object")
	}
	if got, ok := overrides.str("langsmith"); !ok || got != "^0.8.9" {
		t.Fatalf("overrides.langsmith = %q, %v", got, ok)
	}
}
