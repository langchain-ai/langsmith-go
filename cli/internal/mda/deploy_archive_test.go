package mda

// Port of the tests in crates/mda/src/deploy/archive.rs.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"testing"
)

func writeArchiveTestFile(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func archivedHeaders(t *testing.T, data []byte) []*tar.Header {
	t.Helper()
	decoder, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	reader := tar.NewReader(decoder)
	var headers []*tar.Header
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return headers
		}
		if err != nil {
			t.Fatal(err)
		}
		headers = append(headers, header)
	}
}

func archivedPaths(t *testing.T, data []byte) []string {
	t.Helper()
	var paths []string
	for _, header := range archivedHeaders(t, data) {
		paths = append(paths, header.Name)
	}
	sort.Strings(paths)
	return paths
}

func TestCreateArchiveOmitsLocalEmitScratch(t *testing.T) {
	build := filepath.Join(t.TempDir(), "build")
	writeArchiveTestFile(t, build, "langgraph.json", "{}\n")
	writeArchiveTestFile(t, build, "agent.py", "agent = {}\n")
	writeArchiveTestFile(t, build, pythonEmitVenvDir+"/pyvenv.cfg", "home = /usr/bin\n")
	writeArchiveTestFile(t, build, pythonEmitVenvDir+"/bin/python", "#!/bin/sh\n")
	writeArchiveTestFile(t, build, pythonEmitSiteDir+"/pydantic/__init__.py", "")
	writeArchiveTestFile(t, build, "node_modules/left-pad/index.js", "")
	// Only the top-level install tree is local; a nested source dir that
	// happens to share the name still ships.
	writeArchiveTestFile(t, build, "vendor/node_modules/keep.js", "")

	archive, err := createArchive(build)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"agent.py", "langgraph.json", "vendor/node_modules/keep.js"}
	if got := archivedPaths(t, archive.Bytes); !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %v", got)
	}
	if archive.ConfigRel != "langgraph.json" {
		t.Errorf("config = %q", archive.ConfigRel)
	}
}

func TestCreateArchiveOmitsTypescriptEmitNodeModules(t *testing.T) {
	build := filepath.Join(t.TempDir(), "build")
	writeArchiveTestFile(t, build, "langgraph.json", "{}\n")
	writeArchiveTestFile(t, build, "package.json", "{}\n")
	writeArchiveTestFile(t, build, "package-lock.json", "{}\n")
	writeArchiveTestFile(t, build, "__runtime__/index.js", "export {};\n")
	writeArchiveTestFile(t, build, "node_modules/zod/package.json", "{}\n")
	writeArchiveTestFile(t, build, "node_modules/.bin/tsx", "#!/bin/sh\n")

	archive, err := createArchive(build)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"__runtime__/index.js", "langgraph.json", "package-lock.json", "package.json"}
	if got := archivedPaths(t, archive.Bytes); !reflect.DeepEqual(got, want) {
		t.Errorf("paths = %v", got)
	}
}

func TestCreateArchiveRequiresLanggraphJSON(t *testing.T) {
	build := t.TempDir()
	writeArchiveTestFile(t, build, "agent.py", "agent = {}\n")
	_, err := createArchive(build)
	if want := "compiled build at " + build + " is missing langgraph.json"; err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

// The remote builder unpacks what the Rust CLI's tar builder writes: regular
// files only, walked in name order, each with its content and mode and no
// owner names.
func TestCreateArchiveEntriesMatchTheRustBuilder(t *testing.T) {
	build := t.TempDir()
	writeArchiveTestFile(t, build, "langgraph.json", "{}\n")
	writeArchiveTestFile(t, build, "b/z.py", "z = 1\n")
	writeArchiveTestFile(t, build, "b.py", "b = 1\n")
	writeArchiveTestFile(t, build, "a/run.sh", "#!/bin/sh\n")
	if err := os.MkdirAll(filepath.Join(build, "empty"), 0o755); err != nil {
		t.Fatal(err)
	}
	wantScriptMode := int64(0o644)
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(build, "a", "run.sh"), 0o755); err != nil {
			t.Fatal(err)
		}
		wantScriptMode = 0o100755
		// A link is not a regular file, so it is left out.
		if err := os.Symlink("b.py", filepath.Join(build, "link.py")); err != nil {
			t.Fatal(err)
		}
	}

	archive, err := createArchive(build)
	if err != nil {
		t.Fatal(err)
	}
	headers := archivedHeaders(t, archive.Bytes)
	var names []string
	for _, header := range headers {
		names = append(names, header.Name)
		if header.Typeflag != tar.TypeReg || header.Format != tar.FormatGNU || header.Uname != "" || header.Gname != "" {
			t.Errorf("%s: header %+v", header.Name, header)
		}
	}
	if want := []string{"a/run.sh", "b/z.py", "b.py", "langgraph.json"}; !reflect.DeepEqual(names, want) {
		t.Errorf("entries = %v", names)
	}
	if len(headers) > 0 && headers[0].Mode != wantScriptMode {
		t.Errorf("mode = %o, want %o", headers[0].Mode, wantScriptMode)
	}
}
