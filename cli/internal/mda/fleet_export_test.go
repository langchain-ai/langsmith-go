package mda

// Port of the tests in crates/mda/src/fleet_export/mod.rs.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Each case under testdata/fleet_export holds an `agent.json` snapshot and
// the expected `blueprint.json` and `report.json`, plus `files.json` when the
// export copies files. They are the Rust crate's fixtures.
const fleetExportTestdata = "testdata/fleet_export"

func fleetExportCases(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(fleetExportTestdata)
	if err != nil {
		t.Fatal(err)
	}
	var cases []string
	for _, entry := range entries {
		cases = append(cases, filepath.Join(fleetExportTestdata, entry.Name()))
	}
	if len(cases) == 0 {
		t.Fatal("no fixtures")
	}
	return cases
}

func exportFleetFixture(t *testing.T, dir string) (*fleetExport, string, string, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "agent.json"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := parseFleetSnapshot(string(raw))
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	agent, err := fleetAgentFromSnapshot(snapshot)
	if err != nil {
		t.Fatalf("%s: %v", dir, err)
	}
	done := exportFleetAgent(agent, NewBlueprint("demo", Python))
	pretty := func(value any) string {
		text, err := serdeJSONPretty(value)
		if err != nil {
			t.Fatal(err)
		}
		return text + "\n"
	}
	files := NewOrderedObject()
	for _, path := range sortedKeys(done.files) {
		files.Set(path, done.files[path])
	}
	return done, pretty(blueprintJSON(&done.blueprint)), pretty(done.report.json()), pretty(files)
}

func TestFleetExportFixturesMatch(t *testing.T) {
	check := func(dir, file, actual string) {
		t.Helper()
		expected, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatalf("missing %s", filepath.Join(dir, file))
		}
		// A Windows checkout may hold the fixtures with CRLF line endings.
		if actual != strings.ReplaceAll(string(expected), "\r\n", "\n") {
			t.Errorf("%s differs:\n%s", filepath.Join(dir, file), actual)
		}
	}
	for _, dir := range fleetExportCases(t) {
		done, blueprint, report, files := exportFleetFixture(t, dir)
		check(dir, "blueprint.json", blueprint)
		check(dir, "report.json", report)
		if len(done.files) == 0 {
			if pathExists(filepath.Join(dir, "files.json")) {
				t.Errorf("%s: unexpected files.json", dir)
			}
		} else {
			check(dir, "files.json", files)
		}
	}
}

func TestFleetExportIsDeterministic(t *testing.T) {
	for _, dir := range fleetExportCases(t) {
		_, blueprint, report, files := exportFleetFixture(t, dir)
		_, blueprintAgain, reportAgain, filesAgain := exportFleetFixture(t, dir)
		if blueprint != blueprintAgain || report != reportAgain || files != filesAgain {
			t.Errorf("%s: two runs differ", dir)
		}
	}
}

// The fixtures are the Rust crate's, byte for byte. This holds them together
// while both CLIs live in the monorepo; outside it (the exported Go module)
// there is nothing to compare against.
func TestFleetExportFixturesMatchTheRustCrate(t *testing.T) {
	rust := filepath.Join("..", "..", "..", "..", "managed-deepagents", "crates", "mda", "src", "fleet_export", "testdata")
	if _, err := os.Stat(rust); err != nil {
		t.Skip("the Rust crate is not next to this module")
	}
	list := func(root string) map[string]string {
		files := map[string]string{}
		err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			relative, _ := filepath.Rel(root, path)
			files[filepath.ToSlash(relative)] = string(data)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return files
	}
	ours, theirs := list(fleetExportTestdata), list(rust)
	for path, contents := range theirs {
		if ours[path] != contents {
			t.Errorf("%s differs from the Rust crate's", path)
		}
	}
	for path := range ours {
		if _, ok := theirs[path]; !ok {
			t.Errorf("%s is not in the Rust crate", path)
		}
	}
}

func TestFleetFilesStayInsideTheProject(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{"../escape.md", "/etc/escape", "./notes.md", "a/../../b"} {
		err := writeFleetFiles(root, map[string]string{path: "x"})
		if err == nil || err.Error() != "refusing to write "+rustDebug(path)+" outside the project" {
			t.Errorf("%s: %v", path, err)
		}
	}
	if err := writeFleetFiles(root, map[string]string{"fleet_export_files/memories/a/b.md": "x"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(root, "fleet_export_files", "memories", "a", "b.md"))
	if err != nil || string(data) != "x" {
		t.Fatalf("%q, %v", data, err)
	}
}

func TestFleetExportFilesAreIgnoredByGit(t *testing.T) {
	root := t.TempDir()
	ignore := filepath.Join(root, ".gitignore")
	if err := os.WriteFile(ignore, []byte(".env"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ignoreFleetExportFiles(root, map[string]string{"other/file.md": "x"}); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(ignore); string(data) != ".env" {
		t.Fatalf("%q", data)
	}
	if err := ignoreFleetExportFiles(root, map[string]string{"fleet_export_files/a.md": "x"}); err != nil {
		t.Fatal(err)
	}
	want := ".env\n\n# Fleet memory and leftover files; see FLEET_EXPORT.md.\nfleet_export_files/\n"
	if data, _ := os.ReadFile(ignore); string(data) != want {
		t.Fatalf("%q", data)
	}
}
