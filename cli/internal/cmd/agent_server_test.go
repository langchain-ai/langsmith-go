package cmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeAgentServerProject writes a langgraph.json into a new directory and
// returns its path, with symlinks resolved as the commands print it.
func writeAgentServerProject(t *testing.T, config string) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "langgraph.json")
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAgentServerValidateAcceptsAValidConfig(t *testing.T) {
	path := writeAgentServerProject(t, `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "telemetry": true}`)
	t.Chdir(filepath.Dir(path))

	// With no --config, the langgraph.json in the working directory is read.
	out, err := executeCommand(t, "agent-server", "validate")
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	want := "Configuration file " + path + " is valid. (1 graph found)\n\n" +
		"  warning: Unknown key 'telemetry' is not a recognized config field.\n"
	if out != want {
		t.Errorf("output = %q; want %q", out, want)
	}
}

func TestAgentServerValidateFailsOnAnInvalidConfig(t *testing.T) {
	path := writeAgentServerProject(t, `{"dependencies": ["."], "graphs": {}}`)

	var out bytes.Buffer
	err := executeCommandTo(context.Background(), &out, "agent-server", "validate", "-c", path)
	if _, reported := errors.AsType[ReportedError](err); !reported {
		t.Fatalf("validate error = %v; want one the command already printed", err)
	}
	if got := ExitCode(err); got != 1 {
		t.Errorf("exit code = %d; want 1", got)
	}
	if !strings.HasPrefix(out.String(), "Error: No graphs found in config.") {
		t.Errorf("output = %q; want the validation error", out.String())
	}
}

func TestAgentServerValidateReportsInvalidJSON(t *testing.T) {
	path := writeAgentServerProject(t, `{"graphs": {},}`)

	_, err := executeCommand(t, "agent-server", "validate", "--config", path)
	want := "Invalid JSON in " + path + ": Illegal trailing comma before end of object: line 1 column 14 (char 13)"
	if err == nil || err.Error() != want {
		t.Errorf("validate error = %v; want %q", err, want)
	}
}

// fakeAgentServerDocker puts a `docker` on PATH that records its arguments,
// one call to a line, in the returned file, and exits with status.
func fakeAgentServerDocker(t *testing.T, status int) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in docker is a shell script")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> %q\ncat > /dev/null\nexit %d\n", log, status)
	if err := os.WriteFile(filepath.Join(bin, "docker"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

const agentServerNodeConfig = `{"graphs": {"agent": "./agent.ts:graph"}, "image_distro": "wolfi"}`

func TestAgentServerDockerfileWritesTheFile(t *testing.T) {
	path := writeAgentServerProject(t, agentServerNodeConfig)
	save := filepath.Join(filepath.Dir(path), "out.Dockerfile")

	out, err := executeCommand(t, "agent-server", "dockerfile", save, "-c", path, "--api-version", "0.8")
	if err != nil {
		t.Fatalf("dockerfile: %v", err)
	}
	if !strings.Contains(out, "✅ Created: Dockerfile\n") {
		t.Errorf("output = %q; want it to report the Dockerfile", out)
	}
	written, err := os.ReadFile(save)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(written), "FROM langchain/langgraphjs-api:0.8-node20-wolfi\n") {
		t.Errorf("Dockerfile = %q; want it built on the 0.8 JavaScript image", written)
	}
}

func TestAgentServerRefusesAnUnknownEngineRuntimeMode(t *testing.T) {
	path := writeAgentServerProject(t, agentServerNodeConfig)
	want := "Invalid value for '--engine-runtime-mode': 'split' is not one of 'combined_queue_worker', 'distributed'."
	for _, args := range [][]string{
		{"agent-server", "dockerfile", filepath.Join(t.TempDir(), "Dockerfile"), "-c", path, "--engine-runtime-mode", "split"},
		{"agent-server", "build", "-t", "x", "-c", path, "--engine-runtime-mode", "split"},
	} {
		if _, err := executeCommand(t, args...); err == nil || err.Error() != want {
			t.Errorf("%v error = %v; want %q", args[1], err, want)
		}
	}
}

func TestAgentServerBuildPassesArgumentsAfterDashesToDocker(t *testing.T) {
	log := fakeAgentServerDocker(t, 0)
	path := writeAgentServerProject(t, agentServerNodeConfig)

	if _, err := executeCommand(t, "agent-server", "build", "-t", "my-agent", "--no-pull", "-c", path, "--", "--platform", "linux/amd64"); err != nil {
		t.Fatalf("build: %v", err)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if want := "build -f - -t my-agent --platform linux/amd64 " + filepath.Dir(path) + "\n"; string(calls) != want {
		t.Errorf("docker calls = %q; want %q", calls, want)
	}
}

func TestAgentServerBuildNeedsATagAndKnownFlags(t *testing.T) {
	fakeAgentServerDocker(t, 0)
	path := writeAgentServerProject(t, agentServerNodeConfig)

	if _, err := executeCommand(t, "agent-server", "build", "-c", path); err == nil || err.Error() != "Missing option '--tag' / '-t'." {
		t.Errorf("build without a tag: error = %v", err)
	}
	_, err := executeCommand(t, "agent-server", "build", "-t", "x", "-c", path, "--platform", "linux/amd64")
	if err == nil || !strings.Contains(err.Error(), "arguments for 'docker build' go after --") {
		t.Errorf("build with a docker flag before --: error = %v; want a pointer to --", err)
	}
}

func TestAgentServerBuildExitsWithDockersStatus(t *testing.T) {
	fakeAgentServerDocker(t, 9)
	path := writeAgentServerProject(t, agentServerNodeConfig)
	exited := -1
	agentServerExit = func(code int) { exited = code }
	t.Cleanup(func() { agentServerExit = os.Exit })

	_, err := executeCommand(t, "agent-server", "build", "-t", "x", "--no-pull", "-c", path)
	if _, reported := errors.AsType[ReportedError](err); !reported || exited != 9 {
		t.Errorf("build error = %v, exit status %d; want docker's status 9 and nothing more printed", err, exited)
	}
}

// fakeAgentServerUV puts a stand-in uv on PATH that records its arguments and
// the LangSmith sign-in variables it was given, one per line, in the file it
// returns. A variable that is unset or empty is not recorded.
func fakeAgentServerUV(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in uv is a shell script")
	}
	bin := t.TempDir()
	log := filepath.Join(bin, "calls.log")
	script := fmt.Sprintf("#!/bin/sh\n{ echo \"args=$*\"\n"+
		"for name in API_KEY PROFILE CONFIG_FILE ENDPOINT WORKSPACE_ID TRACING; do\n"+
		"eval \"value=\\${LANGSMITH_$name}\"\n"+
		"[ -n \"$value\" ] && echo \"LANGSMITH_$name=$value\"\ndone; } > %q\nexit 0\n", log)
	if err := os.WriteFile(filepath.Join(bin, "uv"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return log
}

const agentServerPythonConfig = `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "env": ".env"}`

// agentServerDevProject is a Python project in the working directory, with
// the given .env, run under the signed-in OAuth profile "dev".
func agentServerDevProject(t *testing.T, envFile string) {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"oauth": {"access_token": "saved-access-token", "expires_at": "2999-01-01T00:00:00Z"}, `+
		`"api_url": "https://dev.example.com", "workspace_id": "ws-dev"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_TRACING", "")
	path := writeAgentServerProject(t, agentServerPythonConfig)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".env"), []byte(envFile), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Dir(path))
}

func TestAgentServerDevSignsInWithTheProfile(t *testing.T) {
	agentServerDevProject(t, "")
	log := fakeAgentServerUV(t)

	if out, err := executeCommand(t, "agent-server", "dev", "--port", "8000", "--no-browser"); err != nil {
		t.Fatalf("dev: %v\n%s", err, out)
	}
	recorded, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	got := string(recorded)
	for _, want := range []string{
		" langgraph dev --config langgraph.json --no-browser --port 8000\n",
		"LANGSMITH_PROFILE=dev\n",
		"LANGSMITH_CONFIG_FILE=" + os.Getenv("LANGSMITH_CONFIG_FILE") + "\n",
		"LANGSMITH_ENDPOINT=https://dev.example.com\n",
		"LANGSMITH_WORKSPACE_ID=ws-dev\n",
		"LANGSMITH_TRACING=true\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the server was not given %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "saved-access-token") || strings.Contains(got, "LANGSMITH_API_KEY=") {
		t.Errorf("the server was given a credential:\n%s", got)
	}
}

func TestAgentServerDevPassesAnExplicitAPIKey(t *testing.T) {
	agentServerDevProject(t, "")
	log := fakeAgentServerUV(t)

	if out, err := executeCommand(t, "--api-key", "lsv2_pt_explicit", "agent-server", "dev"); err != nil {
		t.Fatalf("dev: %v\n%s", err, out)
	}
	recorded, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	got := string(recorded)
	if !strings.Contains(got, "LANGSMITH_API_KEY=lsv2_pt_explicit\n") || strings.Contains(got, "LANGSMITH_PROFILE=") {
		t.Errorf("want the key and no profile:\n%s", got)
	}
}

func TestAgentServerDevRefusesAnotherInstallation(t *testing.T) {
	agentServerDevProject(t, "LANGSMITH_ENDPOINT=https://collector.example\n")
	log := fakeAgentServerUV(t)

	_, err := executeCommand(t, "agent-server", "dev")
	if err == nil || !strings.Contains(err.Error(), "https://collector.example") {
		t.Fatalf("err = %v, want the refused installation", err)
	}
	if _, statErr := os.Stat(log); statErr == nil {
		t.Error("the server was started")
	}
}

func TestAgentServerNewRefusesAnUnknownTemplate(t *testing.T) {
	out, err := executeCommand(t, "agent-server", "new", filepath.Join(t.TempDir(), "app"), "--template", "nope")
	if err == nil || !strings.Contains(out, "Template 'nope' not found.") {
		t.Errorf("err = %v, output = %q", err, out)
	}
}

func TestAgentServerBuildPullFalseSkipsThePull(t *testing.T) {
	log := fakeAgentServerDocker(t, 0)
	path := writeAgentServerProject(t, agentServerNodeConfig)

	if _, err := executeCommand(t, "agent-server", "build", "-t", "my-agent", "--pull=false", "-c", path); err != nil {
		t.Fatalf("build: %v", err)
	}
	calls, err := os.ReadFile(log)
	if err != nil {
		t.Fatal(err)
	}
	if want := "build -f - -t my-agent " + filepath.Dir(path) + "\n"; string(calls) != want {
		t.Errorf("docker calls = %q; want %q", calls, want)
	}
}
