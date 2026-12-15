package mda

// Port of the writer tests in crates/mda/src/deploy/env_file.rs.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func envWriteTestFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func envWriteTestRead(t *testing.T, path string) []byte {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return contents
}

func TestProjectEnvPersistPathPrefersTheEnvFileFlag(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("OPENAI_API_KEY=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	staging := filepath.Join(dir, "config", ".env.staging")
	if got, want := projectEnvPersistPath(dir, ""), filepath.Join(dir, ".env"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := projectEnvPersistPath(dir, staging); got != staging {
		t.Errorf("got %q, want %q", got, staging)
	}
}

func TestEnvFilePersistPathFallsBackToEnvLocal(t *testing.T) {
	dir := t.TempDir()
	// Neither file exists: `.env` is where one would be created.
	if got, want := projectEnvPersistPath(dir, ""), filepath.Join(dir, ".env"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	local := filepath.Join(dir, ".env.local")
	if err := os.WriteFile(local, []byte("OPENAI_API_KEY=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := projectEnvPersistPath(dir, ""); got != local {
		t.Errorf("got %q, want %q", got, local)
	}
}

func TestSetEnvKeyAppendsThenReplaces(t *testing.T) {
	path := envWriteTestFile(t, "EXISTING=1\n")

	if err := setEnvKey(path, "SOME_SETTING", "ls-abc"); err != nil {
		t.Fatal(err)
	}
	env := ParseEnvFile(path)
	if env["EXISTING"] != "1" || env["SOME_SETTING"] != "ls-abc" {
		t.Fatalf("got %v", env)
	}

	if err := setEnvKey(path, "SOME_SETTING", "ls-xyz"); err != nil {
		t.Fatal(err)
	}
	if got := ParseEnvFile(path)["SOME_SETTING"]; got != "ls-xyz" {
		t.Fatalf("got %q", got)
	}
	// The key was not duplicated.
	count := 0
	for _, line := range strings.Split(string(envWriteTestRead(t, path)), "\n") {
		if strings.HasPrefix(line, "SOME_SETTING=") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("SOME_SETTING is assigned %d times", count)
	}
}

func TestSetEnvKeyCreatesAMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), ".env")
	if err := setEnvKey(path, "FOO", "bar"); err != nil {
		t.Fatal(err)
	}
	if got := string(envWriteTestRead(t, path)); got != "FOO=bar\n" {
		t.Fatalf("got %q", got)
	}
}

func TestSetEnvKeyNoopWhenValueAlreadyMatches(t *testing.T) {
	path := envWriteTestFile(t, "FOO=bar\nOTHER=1\n")
	before := envWriteTestRead(t, path)

	if err := setEnvKey(path, "FOO", "bar"); err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(envWriteTestRead(t, path), before) {
		t.Fatalf("got %q", envWriteTestRead(t, path))
	}
}

func TestRemoveEnvKeyDropsMatchingLineAndNoopsWhenAbsent(t *testing.T) {
	path := envWriteTestFile(t, "FOO=bar\nOTHER=1\n")

	if err := removeEnvKey(path, "FOO"); err != nil {
		t.Fatal(err)
	}
	if got := string(envWriteTestRead(t, path)); got != "OTHER=1\n" {
		t.Fatalf("got %q", got)
	}

	before := envWriteTestRead(t, path)
	if err := removeEnvKey(path, "FOO"); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(envWriteTestRead(t, path), before) {
		t.Fatalf("got %q", envWriteTestRead(t, path))
	}
}
