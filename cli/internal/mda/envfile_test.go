package mda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noProcessEnv(string) (string, bool) { return "", false }

func TestProjectEnvPathPrefersTheEnvFileFlag(t *testing.T) {
	root := filepath.FromSlash("/proj")
	if got := ProjectEnvPath(root, ""); got != filepath.Join(root, ".env") {
		t.Errorf("default = %q", got)
	}
	staging := filepath.FromSlash("/secrets/.env.staging")
	if got := ProjectEnvPath(root, staging); got != staging {
		t.Errorf("with flag = %q", got)
	}
}

func TestResolveEnvFileFlag(t *testing.T) {
	dir := t.TempDir()
	staging := filepath.Join(dir, ".env.staging")
	if err := os.WriteFile(staging, []byte("OPENAI_API_KEY=test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ResolveEnvFileFlag(""); got != "" || err != nil {
		t.Errorf("empty flag = %q, %v", got, err)
	}
	if got, err := ResolveEnvFileFlag(staging); got != staging || err != nil {
		t.Errorf("existing file = %q, %v", got, err)
	}
	if _, err := ResolveEnvFileFlag(filepath.Join(dir, ".env.stagign")); err == nil || !strings.Contains(err.Error(), ".env.stagign") {
		t.Errorf("missing file error = %v", err)
	}
	if _, err := ResolveEnvFileFlag(dir); err == nil || !strings.Contains(err.Error(), "not a file") {
		t.Errorf("directory error = %v", err)
	}

	t.Chdir(dir)
	got, err := ResolveEnvFileFlag(".env.staging")
	if err != nil || !filepath.IsAbs(got) || filepath.Base(got) != ".env.staging" {
		t.Errorf("relative path = %q, %v", got, err)
	}
}
