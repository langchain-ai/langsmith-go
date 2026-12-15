package mda

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, root, rel, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, root, rel string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func hubFile(content string) map[string]any {
	return map[string]any{"type": "file", "content": content}
}

func pullRemote() map[string]any {
	return map[string]any{
		"instructions.md":          hubFile("remote prompt"),
		"skills/research/SKILL.md": hubFile("remote skill"),
		"memories/agent/AGENTS.md": hubFile("private"),
		"agent.py":                 hubFile("not local code"),
	}
}

func TestPullPreviewsThenMirrorsOnlyInstructionsAndSkills(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "instructions.md", "local prompt")
	writeTestFile(t, dir, "skills/obsolete/SKILL.md", "local skill")
	writeTestFile(t, dir, "agent.py", "local code")
	writeTestFile(t, dir, "memories/agent/AGENTS.md", "local memory")
	changes, err := planPull(dir, pullRemote())
	if err != nil {
		t.Fatal(err)
	}
	var got [][2]string
	for _, change := range changes {
		got = append(got, [2]string{change.action(), change.path})
	}
	want := [][2]string{
		{"Overwrite", "instructions.md"},
		{"Delete", "skills/obsolete/SKILL.md"},
		{"Add", "skills/research/SKILL.md"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("changes = %v, want %v", got, want)
	}
	if content := readTestFile(t, dir, "instructions.md"); content != "local prompt" {
		t.Fatalf("planning changed instructions.md to %q", content)
	}
	if err := applyPull(dir, changes); err != nil {
		t.Fatal(err)
	}
	for rel, want := range map[string]string{
		"instructions.md":          "remote prompt",
		"skills/research/SKILL.md": "remote skill",
		"agent.py":                 "local code",
		"memories/agent/AGENTS.md": "local memory",
	} {
		if content := readTestFile(t, dir, rel); content != want {
			t.Errorf("%s = %q, want %q", rel, content, want)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "skills/obsolete/SKILL.md")); !os.IsNotExist(err) {
		t.Errorf("skills/obsolete/SKILL.md still exists (err %v)", err)
	}
	again, err := planPull(dir, pullRemote())
	if err != nil || len(again) != 0 {
		t.Fatalf("second plan = %v, %v; want no changes", again, err)
	}
}

func TestPullKeepsLocalJunkFilesDeployNeverUploads(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "instructions.md", "remote prompt")
	writeTestFile(t, dir, "skills/research/SKILL.md", "remote skill")
	writeTestFile(t, dir, "skills/.DS_Store", "junk")
	writeTestFile(t, dir, "skills/research/__pycache__/x.cpython-312.pyc", "junk")
	writeTestFile(t, dir, "skills/research/helper.pyc", "junk")
	changes, err := planPull(dir, pullRemote())
	if err != nil || len(changes) != 0 {
		t.Fatalf("plan = %v, %v; want no changes", changes, err)
	}
}

func TestPullRefusesMissingPromptMalformedEntriesAndUnsafePathsBeforeWriting(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "instructions.md", "local")
	if _, err := planPull(dir, map[string]any{}); err == nil {
		t.Error("an empty remote was accepted")
	}
	for _, unsafe := range []string{
		"skills/../agent.py",
		"skills//file",
		"skills/./file",
		"skills/\\file",
		"skills/C:/file",
		"skills/bad\nfile",
		"skills/a/../../outside",
	} {
		files := pullRemote()
		files[unsafe] = hubFile("bad")
		if _, err := planPull(dir, files); err == nil {
			t.Errorf("%q was accepted", unsafe)
		}
	}
	for _, entry := range []map[string]any{
		{"type": "file"},
		{"type": "directory", "content": "bad"},
	} {
		files := pullRemote()
		files["skills/bad"] = entry
		if _, err := planPull(dir, files); err == nil {
			t.Errorf("entry %v was accepted", entry)
		}
	}
	files := pullRemote()
	files["skills/research"] = hubFile("bad")
	if _, err := planPull(dir, files); err == nil {
		t.Error("a file that is also a directory was accepted")
	}
	if content := readTestFile(t, dir, "instructions.md"); content != "local" {
		t.Fatalf("instructions.md = %q, want it untouched", content)
	}
}

func TestPullRefusesChangesMadeAfterPreviewBeforeApplyingAnyFile(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, dir, "instructions.md", "local")
	changes, err := planPull(dir, pullRemote())
	if err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, dir, "skills/research/SKILL.md", "new local edit")
	if err := applyPull(dir, changes); err == nil {
		t.Fatal("apply succeeded over a local edit made after the preview")
	}
	if content := readTestFile(t, dir, "instructions.md"); content != "local" {
		t.Fatalf("instructions.md = %q, want it untouched", content)
	}
}

func TestPullRejectsSymlinkFilesAndDirectoriesWithoutTouchingTheTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	outside := t.TempDir()
	writeTestFile(t, outside, "prompt", "untouched")
	for _, rel := range []string{"instructions.md", "skills", "skills/research", "skills/research/SKILL.md"} {
		dir := t.TempDir()
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(outside, "prompt"), target); err != nil {
			t.Fatal(err)
		}
		if _, err := planPull(dir, pullRemote()); err == nil {
			t.Errorf("a symlink at %s was accepted", rel)
		}
	}
	if content := readTestFile(t, outside, "prompt"); content != "untouched" {
		t.Fatalf("symlink target = %q, want it untouched", content)
	}
}

func TestRunPullPreviewsAndAppliesAgainstContextHub(t *testing.T) {
	t.Setenv(InstallChannelEnv, "")
	os.Unsetenv(InstallChannelEnv)
	t.Setenv(RuntimeVersionEnv, "")
	t.Setenv("NO_COLOR", "1")
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Path == "/auth/public":
			return 200, `{}`
		case strings.HasSuffix(r.Path, "/repos/-/my-agent/directories"):
			return 200, `{"commit_hash":"abc","files":{"instructions.md":{"type":"file","content":"remote prompt"},"skills/research/SKILL.md":{"type":"file","content":"remote skill"},"memories/agent/AGENTS.md":{"type":"file","content":"private"}}}`
		}
		return 404, `{"detail":"Not Found"}`
	})
	logs := &logsBackend{stubServer: stub}
	base := logs.options(t, io.Discard, io.Discard)
	project := base.Path
	writeTestFile(t, project, "agent.ts", "export const agent = defineDeepAgent({ name: \"other\", model: \"openai:gpt-5\" });\n")
	writeTestFile(t, project, "instructions.md", "local prompt")
	writeTestFile(t, project, "skills/obsolete/SKILL.md", "local skill")

	run := func(dryRun, yes bool) (string, error) {
		var stderr bytes.Buffer
		err := RunPull(context.Background(), PullOptions{
			Path:     project,
			Target:   HubTargetOptions{Name: "My Agent", HostURL: base.HostURL, Auth: base.Auth, Stderr: &stderr, Process: base.Process},
			DryRun:   dryRun,
			Yes:      yes,
			Terminal: &Terminal{Stdin: strings.NewReader(""), Stderr: &stderr},
		})
		return stderr.String(), err
	}

	preview := "●  Overwrite instructions.md\n│  \n●  Delete skills/obsolete/SKILL.md\n│  \n●  Add skills/research/SKILL.md\n│  \n"
	out, err := run(true, false)
	if err != nil || out != preview {
		t.Fatalf("dry run = %q, %v", out, err)
	}
	if content := readTestFile(t, project, "instructions.md"); content != "local prompt" {
		t.Fatalf("dry run changed instructions.md to %q", content)
	}

	// Without a terminal, applying needs --yes.
	_, err = run(false, false)
	if err == nil || err.Error() != "Pull would replace local context. Inspect with --dry-run, then pass --yes to apply." {
		t.Fatalf("err = %v", err)
	}

	out, err = run(false, true)
	if err != nil || out != preview+"◆  Pulled instructions and skills from 'my-agent'.\n│  \n" {
		t.Fatalf("apply = %q, %v", out, err)
	}
	if content := readTestFile(t, project, "skills/research/SKILL.md"); content != "remote skill" {
		t.Fatalf("skill = %q", content)
	}

	out, err = run(false, false)
	if err != nil || out != "◆  Local instructions and skills already match Context Hub.\n│  \n" {
		t.Fatalf("second pull = %q, %v", out, err)
	}
}
