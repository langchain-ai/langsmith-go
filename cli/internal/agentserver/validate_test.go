package agentserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// validateGolden is one case of testdata/validate_golden.json: a
// langgraph.json, the package.json beside it if any, and what the Python
// CLI's validate command and validate_config_file made of them.
type validateGolden struct {
	Name        string  `json:"name"`
	Text        string  `json:"text"`
	PackageJSON *string `json:"package_json"`
	ExitCode    int     `json:"exit_code"`
	Stdout      string  `json:"stdout"`
	Stderr      string  `json:"stderr"`
	Validated   *string `json:"validated"`
}

func loadGolden[T any](t *testing.T, name string) []T {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Cases []T `json:"cases"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	if len(golden.Cases) == 0 {
		t.Fatalf("%s has no cases", name)
	}
	return golden.Cases
}

// caseDir returns an empty directory with symlinks resolved, as the Python
// CLI names it in its output.
func caseDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// markedPath is a host path under one of the markers the goldens put in place
// of a directory.
var markedPath = regexp.MustCompile("<(?:DIR|OUT)>[^\\s\"`,=)]*")

// recordedPaths writes the host paths in text with "/", as the goldens have
// them: they are recorded on a POSIX host.
func recordedPaths(text string) string {
	return markedPath.ReplaceAllStringFunc(text, filepath.ToSlash)
}

func TestValidateMatchesPythonCLI(t *testing.T) {
	for _, golden := range loadGolden[validateGolden](t, "validate_golden.json") {
		t.Run(golden.Name, func(t *testing.T) {
			dir := caseDir(t)
			configPath := filepath.Join(dir, "langgraph.json")
			if err := os.WriteFile(configPath, []byte(golden.Text), 0o644); err != nil {
				t.Fatal(err)
			}
			if golden.PackageJSON != nil {
				if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(*golden.PackageJSON), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			clean := func(text string) string { return recordedPaths(strings.ReplaceAll(text, dir, "<DIR>")) }

			var stdout, stderr bytes.Buffer
			err := RunValidate(configPath, &stdout, &stderr)
			switch golden.ExitCode {
			case 0:
				if err != nil {
					t.Fatalf("RunValidate: %v", err)
				}
			case 1:
				if !errors.Is(err, ErrReported) {
					t.Fatalf("RunValidate error = %v; want ErrReported", err)
				}
			case 2:
				// click prints a usage error after the command's usage lines.
				usage, ok := errors.AsType[*UsageError](err)
				if !ok {
					t.Fatalf("RunValidate error = %v; want a usage error", err)
				}
				_, want, _ := strings.Cut(golden.Stderr, "\n\nError: ")
				if got := clean(usage.Msg) + "\n"; got != want {
					t.Errorf("usage error = %q; want %q", got, want)
				}
				stderr.Reset()
				golden.Stderr = ""
			default:
				t.Fatalf("golden exit code %d", golden.ExitCode)
			}
			if got := clean(stdout.String()); got != golden.Stdout {
				t.Errorf("stdout = %q; want %q", got, golden.Stdout)
			}
			if got := clean(stderr.String()); got != golden.Stderr {
				t.Errorf("stderr = %q; want %q", got, golden.Stderr)
			}

			config, err := ValidateConfigFile(configPath)
			switch {
			case golden.Validated == nil && err == nil:
				t.Errorf("ValidateConfigFile succeeded; the Python CLI refuses this config")
			case golden.Validated != nil && err != nil:
				t.Errorf("ValidateConfigFile: %v", err)
			case golden.Validated != nil:
				if got := DumpJSON(config); got != *golden.Validated {
					t.Errorf("validated config =\n%s\nwant\n%s", got, *golden.Validated)
				}
			}
		})
	}
}

func TestResolveConfigPathNeedsAFile(t *testing.T) {
	dir := caseDir(t)
	for path, want := range map[string]string{
		filepath.Join(dir, "missing.json"): "Invalid value for '--config' / '-c': File " + pyRepr(filepath.Join(dir, "missing.json")) + " does not exist.",
		dir:                                "Invalid value for '--config' / '-c': File " + pyRepr(dir) + " is a directory.",
	} {
		_, err := ResolveConfigPath(path)
		if err == nil || err.Error() != want {
			t.Errorf("ResolveConfigPath(%q) error = %v; want %q", path, err, want)
		}
	}
}
