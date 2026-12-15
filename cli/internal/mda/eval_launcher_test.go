package mda

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The Harbor job plugin runs `<mda_executable> evals compile ...`; the
// launcher turns that into `<langsmith> mda evals compile ...`.
func TestEvalMDALauncherRunsLangsmithMDA(t *testing.T) {
	dir := t.TempDir()
	langsmith := filepath.Join(dir, "it's here", "langsmith")
	path, err := writeEvalMDALauncher(dir, langsmith)
	if err != nil {
		t.Fatal(err)
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if want := "@\"" + langsmith + "\" mda %*\r\n"; string(contents) != want || filepath.Base(path) != "mda.cmd" {
			t.Fatalf("launcher %s = %q, want %q", path, contents, want)
		}
		return
	}
	want := "#!/bin/sh\nexec '" + strings.ReplaceAll(langsmith, "'", `'\''`) + "' mda \"$@\"\n"
	if string(contents) != want || filepath.Base(path) != "mda" {
		t.Fatalf("launcher %s = %q, want %q", path, contents, want)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0o111 == 0 {
		t.Fatalf("launcher mode %v is not executable", info.Mode())
	}
}
