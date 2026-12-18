package agentserver

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// fakeDocker puts a `docker` on PATH that answers `docker info` the way the
// Docker the goldens were made with does, and records every other call: its
// arguments in a line of the returned log file, and its stdin in a file named
// after the log with ".stdin" added.
func fakeDocker(t *testing.T) (logPath string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in docker is a shell script")
	}
	bin := t.TempDir()
	logPath = filepath.Join(bin, "calls.log")
	script := `#!/bin/sh
if [ "$1" = "info" ]; then
  echo '{"ServerVersion": "26.1.1", "ClientInfo": {"Plugins": [{"Name": "buildx", "Version": "v0.14.0"}, {"Name": "compose", "Version": "v2.27.0"}]}}'
  exit 0
fi
echo "$*" >> "` + logPath + `"
if [ "$1" = "build" ]; then
  cat > "` + logPath + `.stdin"
  echo "building" >&2
fi
if [ -n "$FAKE_DOCKER_EXIT" ]; then
  echo "docker failed" >&2
  exit "$FAKE_DOCKER_EXIT"
fi
echo "done $1"
`
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return logPath
}

// dockerfileCommandGolden is one run of the Python CLI's dockerfile command:
// what it printed and the files it wrote.
type dockerfileCommandGolden struct {
	Name       string            `json:"name"`
	ConfigPath string            `json:"config_path"`
	Args       []string          `json:"args"`
	HasEnv     bool              `json:"has_env"`
	ExitCode   int               `json:"exit_code"`
	Stdout     string            `json:"stdout"`
	Stderr     string            `json:"stderr"`
	Exception  *dockerOutcome    `json:"exception"`
	Files      map[string]string `json:"files"`
}

func TestDockerfileCommandMatchesPythonCLI(t *testing.T) {
	stubPyPI(t)
	for _, golden := range loadGolden[dockerfileCommandGolden](t, "dockerfile_command_golden.json") {
		t.Run(golden.Name, func(t *testing.T) {
			projects := projectsDir(t)
			out := filepath.Join(caseDir(t), "out")
			if err := os.Mkdir(out, 0o755); err != nil {
				t.Fatal(err)
			}
			if golden.HasEnv {
				writeFiles(t, out, map[string]string{".env": "MINE=1\n"})
			}
			clean := func(text string) string {
				return recordedPaths(strings.ReplaceAll(strings.ReplaceAll(text, projects, "<DIR>"), out, "<OUT>"))
			}

			options := DockerfileOptions{
				SavePath:   filepath.Join(out, "Dockerfile"),
				ConfigPath: filepath.Join(projects, filepath.FromSlash(golden.ConfigPath)),
			}
			for i := 0; i < len(golden.Args); i++ {
				switch golden.Args[i] {
				case "--add-docker-compose":
					fakeDocker(t)
					options.AddDockerCompose = true
				case "--base-image":
					i++
					options.BaseImage = golden.Args[i]
				case "--api-version":
					i++
					options.APIVersion = golden.Args[i]
				case "--engine-runtime-mode":
					i++
					options.EngineRuntimeMode = golden.Args[i]
				default:
					t.Fatalf("unknown argument %q", golden.Args[i])
				}
			}

			var stdout, stderr bytes.Buffer
			err := RunDockerfile(context.Background(), options, &stdout, &stderr)
			switch {
			case golden.ExitCode == 0:
				if err != nil {
					t.Fatalf("RunDockerfile: %v", err)
				}
			case golden.Exception != nil:
				// The Python CLI ends with a traceback here.
				if err == nil || clean(err.Error()) != *golden.Exception.Error {
					t.Errorf("RunDockerfile error = %v; want %q", err, *golden.Exception.Error)
				}
			default:
				// click prints a usage error after the command's usage lines.
				_, want, _ := strings.Cut(golden.Stderr, "\n\nError: ")
				usage, ok := errors.AsType[*UsageError](err)
				if !ok || clean(usage.Msg)+"\n" != want {
					t.Errorf("RunDockerfile error = %v; want the usage error %q", err, want)
				}
			}
			if got := clean(stdout.String()); got != golden.Stdout {
				t.Errorf("stdout =\n%s\nwant\n%s", got, golden.Stdout)
			}

			written := map[string]string{}
			entries, err := os.ReadDir(out)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				content, err := os.ReadFile(filepath.Join(out, entry.Name()))
				if err != nil {
					t.Fatal(err)
				}
				written[entry.Name()] = clean(string(content))
			}
			if got, want := slices.Sorted(maps.Keys(written)), slices.Sorted(maps.Keys(golden.Files)); !slices.Equal(got, want) {
				t.Fatalf("files written = %q; want %q", got, want)
			}
			for name, want := range golden.Files {
				if written[name] != want {
					t.Errorf("%s =\n%s\nwant\n%s", name, written[name], want)
				}
			}
		})
	}
}
