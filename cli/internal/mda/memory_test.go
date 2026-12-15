package mda

// Port of the tests in crates/mda/src/memory.rs.

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func TestMemoryUploadRequiresTheAgentMemoryLayer(t *testing.T) {
	files := map[string]string{"agent.ts": "export const agent = defineDeepAgent({ name: \"support\" });\n"}
	err := requireAgentMemory(writeMemoryProject(t, files))
	if err == nil || !strings.Contains(err.Error(), "Add memory.ts") {
		t.Fatalf("err = %v", err)
	}
	files["memory.ts"] = "export const memory = defineMemory({ agent: memoryLayer() });\n"
	if err := requireAgentMemory(writeMemoryProject(t, files)); err != nil {
		t.Fatal(err)
	}
}

func TestMemoryUploadWritesOnlyToARepoDeployCreated(t *testing.T) {
	if err := requireDeployedRepo(RepoManagedDeepAgent, "support"); err != nil {
		t.Fatal(err)
	}
	if err := requireDeployedRepo(RepoMissing, "support"); err == nil || !strings.Contains(err.Error(), "Run `mda deploy` first") {
		t.Fatalf("missing: %v", err)
	}
	if err := requireDeployedRepo(RepoForeign, "support"); err == nil || !strings.Contains(err.Error(), "not created by") {
		t.Fatalf("foreign: %v", err)
	}
}

func TestPlanMemoryUploadAddsNewFilesUnderAgentMemoryAndSkipsExistingOnes(t *testing.T) {
	local := map[string]string{"wiki/INDEX.md": "index", "pricing.md": "local"}
	remote := map[string]any{
		"memories/agent/pricing.md": map[string]any{"type": "file", "content": "learned since deploy"},
	}

	files, skipped := planMemoryUpload(local, remote)

	want := map[string]any{"memories/agent/wiki/INDEX.md": map[string]any{"type": "file", "content": "index"}}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("files = %v", files)
	}
	if !reflect.DeepEqual(skipped, []string{"memories/agent/pricing.md"}) {
		t.Errorf("skipped = %v", skipped)
	}
}

func TestReadMemoryFolderReadsNestedTextFilesAndSkipsJunk(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "wiki/INDEX.md", "index")
	writeTestFile(t, dir, "skills/README.md", "notes")
	writeTestFile(t, dir, ".DS_Store", "junk")
	writeTestFile(t, dir, "__pycache__/x.pyc", "junk")

	files, err := readMemoryFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"skills/README.md": "notes", "wiki/INDEX.md": "index"}
	if !reflect.DeepEqual(files, want) {
		t.Errorf("files = %v", files)
	}
}

func TestReadMemoryFolderRefusesMissingEmptyAndBinaryFolders(t *testing.T) {
	dir := t.TempDir()
	if _, err := readMemoryFolder(filepath.Join(dir, "missing")); err == nil {
		t.Error("missing folder was read")
	}
	if _, err := readMemoryFolder(dir); err == nil || !strings.Contains(err.Error(), "no files to upload") {
		t.Errorf("empty: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "image.png"), []byte{0xff, 0xfe, 0x00}, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := readMemoryFolder(dir); err == nil || !strings.Contains(err.Error(), "UTF-8") {
		t.Errorf("binary: %v", err)
	}
}

func TestReadMemoryFolderRefusesSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, outside := t.TempDir(), t.TempDir()
	writeTestFile(t, outside, "secret.md", "secret")
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(dir, "a.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := readMemoryFolder(dir); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
	// The folder itself may not be a symlink either.
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	if _, err := readMemoryFolder(link); err == nil || !strings.Contains(err.Error(), "must be a folder") {
		t.Fatalf("err = %v", err)
	}
}
