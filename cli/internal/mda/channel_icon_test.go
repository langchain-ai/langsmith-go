package mda

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRelativeIconPathIsAPlainRelativePath(t *testing.T) {
	for _, valid := range []string{"icon.png", "assets/icon.png", "assets/./icon.png"} {
		if got, err := relativeIconPath(valid, "Linear icon"); err != nil || got != valid {
			t.Errorf("%s: %q, %v", valid, got, err)
		}
	}
	for _, invalid := range []string{"", "/icon.png", "./icon.png", "../icon.png", "assets/../icon.png", "assets//icon.png", `assets\icon.png`, "assets/"} {
		if _, err := relativeIconPath(invalid, "Linear icon"); err == nil || err.Error() != "Linear icon must be a path relative to channels/" {
			t.Errorf("%q: err = %v", invalid, err)
		}
	}
}

func TestChannelIconFileStaysInsideARegularChannelsDirectory(t *testing.T) {
	root := t.TempDir()
	channels := filepath.Join(root, "channels")
	if err := os.MkdirAll(filepath.Join(channels, "assets"), 0o755); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(channels, "assets", "icon.png")
	if err := os.WriteFile(icon, []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(icon)
	if err != nil {
		t.Fatal(err)
	}
	for _, named := range []string{"assets/icon.png", "./assets/icon.png"} {
		if got, err := channelIconFile(root, named, "Slack icon", 1<<20); err != nil || got != want {
			t.Errorf("%s: %q, %v", named, got, err)
		}
	}
	for named, problem := range map[string]string{
		"":                   "Slack icon must be a path relative to channels/",
		"../icon.png":        "Slack icon must be a path relative to channels/",
		"assets/../icon.png": "Slack icon must be a path relative to channels/",
		icon:                 "Slack icon must be a path relative to channels/",
		"assets":             "Slack icon must be a regular file",
		"missing.png":        "failed to inspect Slack icon missing.png: ",
	} {
		if _, err := channelIconFile(root, named, "Slack icon", 1<<20); err == nil || !strings.HasPrefix(err.Error(), problem) {
			t.Errorf("%q: err = %v", named, err)
		}
	}
	if _, err := channelIconFile(root, "assets/icon.png", "Slack icon", 2); err == nil || err.Error() != "Slack icon must be at most 1 MB" {
		t.Fatalf("too large: %v", err)
	}
	if _, err := channelIconFile(t.TempDir(), "icon.png", "Slack icon", 1<<20); err == nil || !strings.HasPrefix(err.Error(), "failed to inspect ") {
		t.Fatalf("no channels/: %v", err)
	}

	if runtime.GOOS == "windows" {
		return // creating links needs a privilege there
	}
	if err := os.Symlink(icon, filepath.Join(channels, "link.png")); err != nil {
		t.Fatal(err)
	}
	if _, err := channelIconFile(root, "link.png", "Slack icon", 1<<20); err == nil || err.Error() != "Slack icon path must not contain symlinks" {
		t.Fatalf("link: %v", err)
	}
	linked := t.TempDir()
	if err := os.Symlink(channels, filepath.Join(linked, "channels")); err != nil {
		t.Fatal(err)
	}
	if _, err := channelIconFile(linked, "assets/icon.png", "Slack icon", 1<<20); err == nil || err.Error() != "Slack icon directory must be a regular channels/ directory" {
		t.Fatalf("linked channels/: %v", err)
	}
}
