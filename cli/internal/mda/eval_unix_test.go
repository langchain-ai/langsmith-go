//go:build unix

package mda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func evalTestCompileRejectsOutputSymlink(t *testing.T, relative string) {
	t.Helper()
	root := evalTestProject(t)
	outside := t.TempDir()
	evalTestHarborTask(t, root)
	compileTestWrite(t, outside, "sentinel", "keep me\n")
	link := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	_, err := evalTestCompile(t, root)

	if err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Fatalf("err = %v", err)
	}
	if got := compileTestRead(t, filepath.Join(outside, "sentinel")); got != "keep me\n" {
		t.Errorf("sentinel = %q", got)
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sentinel" {
		t.Errorf("the directory outside the project was written to: %v", entries)
	}
}

func TestEvalCompileRejectsSymlinkedMDARootBeforeExternalMutation(t *testing.T) {
	evalTestCompileRejectsOutputSymlink(t, ".mda")
}

func TestEvalCompileRejectsSymlinkedEvalsRootBeforeExternalMutation(t *testing.T) {
	evalTestCompileRejectsOutputSymlink(t, generatedEvalDir)
}

func TestEvalCompileRejectsSymlinkedArtifactBeforeExternalMutation(t *testing.T) {
	evalTestCompileRejectsOutputSymlink(t, generatedEvalDir+"/artifact")
}

func TestEvalCompileReplacesNestedProjectSymlinkWithoutFollowingIt(t *testing.T) {
	root := evalTestProject(t)
	outside := t.TempDir()
	artifact := filepath.Join(root, ".mda", "evals", "artifact")
	if err := os.MkdirAll(artifact, 0o755); err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, outside, "sentinel", "keep me\n")
	if err := os.Symlink(outside, filepath.Join(artifact, "project")); err != nil {
		t.Fatal(err)
	}

	summary := evalTestMustCompile(t, root)

	if got := compileTestRead(t, filepath.Join(outside, "sentinel")); got != "keep me\n" {
		t.Errorf("sentinel = %q", got)
	}
	info, err := os.Lstat(filepath.Join(summary.ArtifactDir, "project"))
	if err != nil {
		t.Fatal(err)
	}
	if !info.IsDir() {
		t.Errorf("project is %v, not a directory", info.Mode())
	}
}

func TestEvalInitRejectsSymlinkedWorkspaceBeforeExternalMutation(t *testing.T) {
	for _, relative := range []string{".mda", "evals", ".mda/evals", ".mda/evals/harbor-adapter"} {
		t.Run(relative, func(t *testing.T) {
			root := evalTestProject(t)
			outside := t.TempDir()
			link := filepath.Join(root, filepath.FromSlash(relative))
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, link); err != nil {
				t.Fatal(err)
			}

			_, _, err := evalTestInit(t, root)

			if err == nil || !strings.Contains(err.Error(), "workspace path must not be a symlink: "+link) {
				t.Fatalf("err = %v", err)
			}
			if entries, _ := os.ReadDir(outside); len(entries) != 0 {
				t.Errorf("the directory outside the project was written to: %v", entries)
			}
		})
	}
}

func TestEvalInitRejectsSymlinkedGeneratedFiles(t *testing.T) {
	root := evalTestProject(t)
	outside := filepath.Join(t.TempDir(), "target")
	compileTestWrite(t, filepath.Dir(outside), "target", "keep me\n")
	link := filepath.Join(root, ".mda", "evals", "runtime.json")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}

	_, _, err := evalTestInit(t, root)

	if err == nil || !strings.Contains(err.Error(), "generated file must not be a symlink: "+link) {
		t.Fatalf("err = %v", err)
	}
	if got := compileTestRead(t, outside); got != "keep me\n" {
		t.Errorf("the symlink's target = %q", got)
	}
	if compileTestExists(filepath.Join(root, ".mda", "evals", "harbor-adapter")) {
		t.Error("init staged the adapter")
	}
}
