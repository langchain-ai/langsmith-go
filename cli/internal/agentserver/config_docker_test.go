package agentserver

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// dockerOutcome is what the Python CLI made of one call: its output, or the
// exception it raised.
type dockerOutcome struct {
	Dockerfile string      `json:"dockerfile"`
	Contexts   [][2]string `json:"contexts"`
	Output     string      `json:"output"`
	Error      *string     `json:"error"`
	ErrorType  string      `json:"error_type"`
}

// dockerGolden is one case of testdata/docker_golden.json: a project, either
// one of the copies under testdata/projects or the files listed, and what
// config_to_docker and config_to_compose made of it.
type dockerGolden struct {
	Name       string            `json:"name"`
	Project    bool              `json:"project"`
	ConfigPath string            `json:"config_path"`
	Files      map[string]string `json:"files"`
	Options    struct {
		BaseImage      string `json:"base_image"`
		APIVersion     string `json:"api_version"`
		InstallCommand string `json:"install_command"`
		BuildCommand   string `json:"build_command"`
		BuildContext   string `json:"build_context"`
	} `json:"options"`
	Result  dockerOutcome `json:"result"`
	Compose []struct {
		Options struct {
			BaseImage         string `json:"base_image"`
			APIVersion        string `json:"api_version"`
			Image             string `json:"image"`
			Watch             bool   `json:"watch"`
			EngineRuntimeMode string `json:"engine_runtime_mode"`
		} `json:"options"`
		dockerOutcome
	} `json:"compose"`
}

// pythonCrashes are the exceptions the Python CLI raises on a config whose
// shape it never checked. The port reports those in its own words.
var pythonCrashes = []string{"AttributeError", "TypeError", "KeyError"}

// stubPyPI makes api_version ranges resolve against the releases the goldens
// were made with.
func stubPyPI(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "docker_golden.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden struct {
		Versions []string `json:"pypi_versions"`
	}
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	original := pypiVersions
	pypiVersions = func(string) ([]string, error) { return golden.Versions, nil }
	t.Cleanup(func() { pypiVersions = original })
}

// projectsDir is testdata/projects, the copies of the Python CLI's example
// projects, as the Python CLI names it.
func projectsDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("testdata", "projects"))
	if err != nil {
		t.Fatal(err)
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeFiles writes files, keyed by slash-separated path, under root.
func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// checkOutcome compares one call's result with the Python CLI's.
func checkOutcome(t *testing.T, what string, want dockerOutcome, wantText, got string, err error, clean func(string) string) {
	t.Helper()
	switch {
	case want.Error != nil && err == nil:
		t.Errorf("%s succeeded; the Python CLI fails with %q", what, *want.Error)
	case want.Error != nil && slices.Contains(pythonCrashes, want.ErrorType):
	case want.Error != nil:
		if got := clean(err.Error()); got != *want.Error {
			t.Errorf("%s error =\n%s\nwant\n%s", what, got, *want.Error)
		}
		_, usage := err.(*UsageError)
		if wantUsage := want.ErrorType == "UsageError"; usage != wantUsage {
			t.Errorf("%s error is a usage error: %t; want %t", what, usage, wantUsage)
		}
	case err != nil:
		t.Errorf("%s: %v", what, err)
	case clean(got) != wantText:
		t.Errorf("%s =\n%s\nwant\n%s", what, clean(got), wantText)
	}
}

func TestDockerfileMatchesPythonCLI(t *testing.T) {
	stubPyPI(t)
	for _, golden := range loadGolden[dockerGolden](t, "docker_golden.json") {
		t.Run(golden.Name, func(t *testing.T) {
			if runtime.GOOS == "windows" && golden.Name == "uv graph with backslash path" {
				t.Skip("a backslash separates directories on Windows, so the path names a file that exists")
			}
			root := projectsDir(t)
			if !golden.Project {
				root = filepath.Join(caseDir(t), "project")
				writeFiles(t, root, golden.Files)
			}
			clean := func(text string) string { return recordedPaths(strings.ReplaceAll(text, root, "<DIR>")) }
			configPath := filepath.Join(root, filepath.FromSlash(golden.ConfigPath))

			options := DockerOptions{
				BaseImage:      golden.Options.BaseImage,
				APIVersion:     golden.Options.APIVersion,
				InstallCommand: golden.Options.InstallCommand,
				BuildCommand:   golden.Options.BuildCommand,
			}
			if golden.Options.BuildContext != "" {
				options.BuildContext = filepath.Join(root, golden.Options.BuildContext)
			}
			var dockerfile string
			var contexts []NamedContext
			config, err := ValidateConfigFile(configPath)
			if err == nil {
				dockerfile, contexts, err = ConfigToDocker(configPath, config, options)
			}
			checkOutcome(t, "Dockerfile", golden.Result, golden.Result.Dockerfile, dockerfile, err, clean)
			if golden.Result.Error == nil && err == nil {
				got := [][2]string{}
				for _, context := range contexts {
					got = append(got, [2]string{context.Name, clean(context.Path)})
				}
				if !slices.Equal(got, golden.Result.Contexts) {
					t.Errorf("additional contexts = %q; want %q", got, golden.Result.Contexts)
				}
			}

			for _, compose := range golden.Compose {
				var output string
				config, err := ValidateConfigFile(configPath)
				if err == nil {
					output, err = ConfigToCompose(configPath, config, ComposeOptions{
						BaseImage:         compose.Options.BaseImage,
						APIVersion:        compose.Options.APIVersion,
						Image:             compose.Options.Image,
						Watch:             compose.Options.Watch,
						EngineRuntimeMode: compose.Options.EngineRuntimeMode,
					})
				}
				options, _ := json.Marshal(compose.Options)
				checkOutcome(t, "Compose "+string(options), compose.dockerOutcome, compose.Output, output, err, clean)
			}
		})
	}
}
