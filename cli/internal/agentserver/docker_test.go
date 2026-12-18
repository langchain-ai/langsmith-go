package agentserver

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// composeGolden is one case of testdata/compose_golden.json: a compose()
// call and the file it wrote, or a version string and how _parse_version
// read it.
type composeGolden struct {
	Name                     string `json:"name"`
	HealthcheckStartInterval bool   `json:"healthcheck_start_interval"`
	Options                  struct {
		Port              int    `json:"port"`
		PostgresURI       string `json:"postgres_uri"`
		Image             string `json:"image"`
		EngineRuntimeMode string `json:"engine_runtime_mode"`
	} `json:"options"`
	Output  string `json:"output"`
	Version string `json:"version"`
	Parsed  []int  `json:"parsed"`
}

func TestComposeFileMatchesPythonCLI(t *testing.T) {
	for _, golden := range loadGolden[composeGolden](t, "compose_golden.json") {
		t.Run(golden.Name, func(t *testing.T) {
			if golden.Version != "" {
				parsed, err := parseDockerVersion(strings.TrimSpace(golden.Version))
				if err != nil || [3]int(golden.Parsed) != parsed {
					t.Errorf("parseDockerVersion(%q) = %v, %v; want %v", golden.Version, parsed, err, golden.Parsed)
				}
				return
			}
			capabilities := DockerCapabilities{HealthcheckStartInterval: golden.HealthcheckStartInterval, ComposeType: "plugin"}
			got := DictToYAML(ComposeAsDict(capabilities, ComposeFileOptions{
				Port:              golden.Options.Port,
				PostgresURI:       golden.Options.PostgresURI,
				Image:             golden.Options.Image,
				EngineRuntimeMode: golden.Options.EngineRuntimeMode,
			}))
			if got != golden.Output {
				t.Errorf("compose file =\n%s\nwant\n%s", got, golden.Output)
			}
		})
	}
}

func TestCheckCapabilitiesReadsDockerInfo(t *testing.T) {
	fakeDocker(t)
	var out bytes.Buffer
	got, err := CheckCapabilities(context.Background(), NewRunner(&out, &out))
	if err != nil {
		t.Fatal(err)
	}
	want := DockerCapabilities{
		DockerVersion:            [3]int{26, 1, 1},
		ComposeVersion:           [3]int{2, 27, 0},
		HealthcheckStartInterval: true,
		ComposeType:              "plugin",
	}
	if got != want {
		t.Errorf("capabilities = %+v; want %+v", got, want)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q; want nothing", out.String())
	}
}

func TestCheckCapabilitiesWithoutDocker(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	_, err := CheckCapabilities(context.Background(), NewRunner(nil, nil))
	if usage, ok := errors.AsType[*UsageError](err); !ok || usage.Msg != "Docker not installed" {
		t.Errorf("error = %v; want the usage error %q", err, "Docker not installed")
	}
}

// buildProject is a Python project with one PyPI dependency, in a directory
// named project.
func buildProject(t *testing.T, config string) string {
	t.Helper()
	root := filepath.Join(caseDir(t), "project")
	writeFiles(t, root, map[string]string{"agent.py": "", "agent.ts": "", "langgraph.json": config})
	return filepath.Join(root, "langgraph.json")
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBuildPullsThenBuildsFromStdin(t *testing.T) {
	log := fakeDocker(t)
	configPath := buildProject(t, `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "image_distro": "wolfi"}`)

	var stdout, stderr bytes.Buffer
	err := RunBuild(context.Background(), BuildCommandOptions{
		ConfigPath:      configPath,
		Tag:             "my-image",
		Pull:            true,
		DockerBuildArgs: []string{"--platform", "linux/amd64"},
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("RunBuild: %v", err)
	}

	dir := filepath.Dir(configPath)
	wantCalls := "pull langchain/langgraph-api:3.11-wolfi\n" +
		"build -f - -t my-image --platform linux/amd64 " + dir + "\n"
	if got := readFile(t, log); got != wantCalls {
		t.Errorf("docker calls =\n%s\nwant\n%s", got, wantCalls)
	}
	// The Dockerfile goes to docker on stdin, with the graph renamed to its
	// path in the image.
	dockerfile := readFile(t, log+".stdin")
	for _, want := range []string{
		"FROM langchain/langgraph-api:3.11-wolfi\n",
		`ENV LANGSERVE_GRAPHS='{"agent": "/deps/outer-project/src/agent.py:graph"}'`,
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("Dockerfile on stdin lacks %q:\n%s", want, dockerfile)
		}
	}
	// Each command line is echoed, then docker's output from both streams.
	wantStdout := "+ docker pull langchain/langgraph-api:3.11-wolfi\n" +
		"done pull\n" +
		"+ docker build -f - -t my-image --platform linux/amd64 " + dir + "\n"
	if got := stdout.String(); !strings.HasPrefix(got, wantStdout) || !strings.Contains(got, "building\n") || !strings.Contains(got, "done build\n") {
		t.Errorf("stdout =\n%s\nwant it to start with\n%s\nand hold docker's output", got, wantStdout)
	}
	if got := stderr.String(); got != "Building...\n" {
		t.Errorf("stderr = %q; want the status line", got)
	}
}

func TestBuildWithoutPullForJavaScriptMonorepo(t *testing.T) {
	log := fakeDocker(t)
	configPath := buildProject(t, `{"graphs": {"agent": "./agent.ts:graph"}}`)
	// With an install or build command, a JavaScript project is built from
	// the working directory.
	root := filepath.Dir(filepath.Dir(configPath))
	t.Chdir(root)

	var stdout, stderr bytes.Buffer
	err := RunBuild(context.Background(), BuildCommandOptions{
		ConfigPath:     configPath,
		Tag:            "js-image",
		InstallCommand: "pnpm install && pnpm prune",
		BuildCommand:   "pnpm build",
	}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("RunBuild: %v", err)
	}
	if got, want := readFile(t, log), "build -f - -t js-image "+root+"\n"; got != want {
		t.Errorf("docker calls = %q; want %q", got, want)
	}
	dockerfile := readFile(t, log+".stdin")
	for _, want := range []string{
		"ADD . /deps/" + filepath.Base(root) + "\n",
		"RUN pnpm install && pnpm prune\n",
		"WORKDIR /deps/" + filepath.Base(root) + "/project\n",
		"RUN pnpm build",
	} {
		if !strings.Contains(dockerfile, want) {
			t.Errorf("Dockerfile on stdin lacks %q:\n%s", want, dockerfile)
		}
	}
	if !strings.HasPrefix(stdout.String(), "⚠️  Security Recommendation:") {
		t.Errorf("stdout = %q; want the Wolfi recommendation first", stdout.String())
	}
}

func TestBuildRefusesUnsafeCommands(t *testing.T) {
	fakeDocker(t)
	configPath := buildProject(t, `{"graphs": {"agent": "./agent.ts:graph"}}`)
	for command, refused := range map[string]bool{
		"pnpm install":              false,
		"pnpm i && pnpm build":      false,
		"a && b && c":               false,
		"pnpm install &":            true,
		"a & b":                     true,
		"a &&& b":                   true,
		"echo $HOME":                true,
		"a; b":                      true,
		"a | b":                     true,
		"a > b":                     true,
		"echo `id`":                 true,
		"echo \"x\"":                true,
		"a\nb":                      true,
		"pnpm install --filter=web": false,
	} {
		if got := HasDisallowedBuildCommandContent(command); got != refused {
			t.Errorf("HasDisallowedBuildCommandContent(%q) = %t; want %t", command, got, refused)
		}
	}
	for option, want := range map[string]string{
		"install": "install_command contains disallowed characters or patterns.",
		"build":   "build_command contains disallowed characters or patterns.",
	} {
		opts := BuildCommandOptions{ConfigPath: configPath, Tag: "x"}
		if option == "install" {
			opts.InstallCommand = "npm i; rm -rf /"
		} else {
			opts.BuildCommand = "npm run build | tee log"
		}
		err := RunBuild(context.Background(), opts, &bytes.Buffer{}, &bytes.Buffer{})
		if usage, ok := errors.AsType[*UsageError](err); !ok || usage.Msg != want {
			t.Errorf("RunBuild error = %v; want the usage error %q", err, want)
		}
	}
}

func TestBuildExitsWithDockersStatus(t *testing.T) {
	fakeDocker(t)
	t.Setenv("FAKE_DOCKER_EXIT", "7")
	configPath := buildProject(t, `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "image_distro": "wolfi"}`)

	var stdout, stderr bytes.Buffer
	err := RunBuild(context.Background(), BuildCommandOptions{ConfigPath: configPath, Tag: "x"}, &stdout, &stderr)
	if exit, ok := errors.AsType[*ExitError](err); !ok || exit.Code != 7 {
		t.Fatalf("RunBuild error = %v; want exit status 7", err)
	}
	// What docker wrote to stderr is printed again on stderr when it fails.
	if !strings.Contains(stderr.String(), "docker failed\n") {
		t.Errorf("stderr = %q; want docker's error", stderr.String())
	}
}

func TestExecTreats130AsInterruptedNotFailed(t *testing.T) {
	fakeDocker(t)
	t.Setenv("FAKE_DOCKER_EXIT", "130")
	var out bytes.Buffer
	stdout, _, err := NewRunner(&out, &out).Exec(context.Background(), ExecOptions{}, "docker", "pull", "x")
	if err != nil || stdout != "" {
		t.Errorf("Exec = %q, %v; want no output and no error", stdout, err)
	}
}

func TestExecShowsOutputOnceOnStdoutAsksForIt(t *testing.T) {
	fakeDocker(t)
	var out bytes.Buffer
	var seen []string
	stdout, _, err := NewRunner(&out, &out).Exec(context.Background(), ExecOptions{
		OnStdout: func(line string) bool {
			seen = append(seen, line)
			return true
		},
	}, "docker", "compose", "up")
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "done compose\n" || len(seen) != 1 || out.String() != "" {
		t.Errorf("Exec = %q, callback saw %q, printed %q", stdout, seen, out.String())
	}
}
