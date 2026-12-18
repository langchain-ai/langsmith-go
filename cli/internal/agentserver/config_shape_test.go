package agentserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateConfigRefusesDockerfileLinesThatAreNotAList(t *testing.T) {
	for name, value := range map[string]string{"a string": `"RUN apt-get install -y ffmpeg"`, "null": `null`} {
		raw, err := ParseJSON(`{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "dockerfile_lines": ` + value + `}`)
		if err != nil {
			t.Fatal(err)
		}
		_, err = ValidateConfig(raw.(*Object), "")
		if err == nil || !strings.HasPrefix(err.Error(), "`dockerfile_lines` must be a list") {
			t.Errorf("%s: err = %v, want dockerfile_lines refused", name, err)
		}
	}
}

func TestUVWorkspaceMemberOutsideTheRootIsRefused(t *testing.T) {
	base := resolvePath(t.TempDir())
	root := filepath.Join(base, "repo")
	writeFiles(t, base, map[string]string{
		"repo/pyproject.toml":           "[project]\nname = \"root\"\n\n[tool.uv.workspace]\nmembers = [\"apps/*\"]\n",
		"repo/apps/.keep":               "",
		"outside/shared/pyproject.toml": "[project]\nname = \"shared\"\n",
	})
	if err := os.Symlink(filepath.Join(base, "outside", "shared"), filepath.Join(root, "apps", "shared")); err != nil {
		t.Skipf("symbolic links are not available: %v", err)
	}
	_, err := discoverUVLockWorkspacePackages(root, filepath.Join(root, "pyproject.toml"))
	want := "'" + filepath.Join(base, "outside", "shared") + "' is not in the subpath of '" + root + "'"
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}
