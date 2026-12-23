package mda

// Port of the tests in crates/mda/src/dev/mod.rs that cover dev.go: the
// feature summary, the managed-deps stamp, the dev deployment name and how the
// server's end is read. The Unix-only cases are in dev_unix_test.go.

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

const devTestAssistantID = "test-agent"

// devTestProcessEnv is every process variable the staging and server code
// reads besides the ones isolateLangSmith clears.
var devTestProcessEnv = []string{
	langsmithProjectEnv,
	langchainProjectEnv,
	agentIDEnv,
	agentEnvironmentEnv,
	mdaAgentAuthPrincipalIDEnv,
	mdaChannelAPIURLEnv,
	"LANGGRAPH_API_URL",
	mdaPublicAPIURLEnv,
	IngressSecretEnv,
	sandboxEndpointEnv,
	sandboxAPIKeyEnv,
	sandboxWorkspaceIDEnv,
	"N_JOBS_PER_WORKER",
	"NODE_OPTIONS",
}

// devTestUnsetenv removes keys from the process environment until the test
// ends.
func devTestUnsetenv(t *testing.T, keys ...string) {
	t.Helper()
	for _, key := range keys {
		// Setenv registers the restore; the variable itself has to be absent.
		t.Setenv(key, "")
		if err := os.Unsetenv(key); err != nil {
			t.Fatal(err)
		}
	}
}

// devTestIsolate keeps the developer's shell out of what gets staged: the
// LangSmith settings, the dev-server overrides and the provider keys.
func devTestIsolate(t *testing.T) {
	t.Helper()
	isolateLangSmith(t)
	// An empty value is still a value to the SDK, which would send it as the
	// workspace header.
	devTestUnsetenv(t, WorkspaceIDEnv, "LANGSMITH_TENANT_ID")
	devTestUnsetenv(t, devTestProcessEnv...)
	devTestUnsetenv(t, ProviderAPIKeyEnvs()...)
}

// devTestOutDir is a project root and a build directory under it.
func devTestOutDir(t *testing.T) (root, outDir string) {
	t.Helper()
	root = t.TempDir()
	outDir = filepath.Join(root, ".mda", "build")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatal(err)
	}
	return root, outDir
}

func devTestWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
}

func devTestRead(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func devTestModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

func devTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// devTestDefaultEnv is the env file `mda dev` stages for root without
// --env-file.
func devTestDefaultEnv(root string) string {
	return projectEnvPersistPath(root, "")
}

func devTestOpts() DevOptions {
	return DevOptions{Path: "."}
}

func devTestProject(root string, language Language, agentFile string, files ...string) *Project {
	native := make([]string, len(files))
	for index, file := range files {
		native[index] = filepath.FromSlash(file)
	}
	return &Project{Root: root, Language: language, AgentFile: agentFile, Files: native}
}

// devTestNoStderr is the stderr of a server that wrote none.
func devTestNoStderr() *procutil.StderrTail {
	return procutil.TeeStderr(io.NopCloser(strings.NewReader("")), io.Discard, 0)
}

func TestDevLanggraphGraphKeysReadsTheGraphsMap(t *testing.T) {
	manifest := []byte(`{"graphs": {"lead": "a", "lead--researcher": "b"}}`)
	if got := langgraphGraphKeys(manifest); !slices.Equal(got, []string{"lead", "lead--researcher"}) {
		t.Errorf("got %v", got)
	}
	if got := langgraphGraphKeys(nil); len(got) != 0 {
		t.Errorf("got %v", got)
	}
	if got := langgraphGraphKeys([]byte("not json")); len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestDevManifestChangesWhenThreadTTLChanges(t *testing.T) {
	without := []byte(`{"graphs":{"agent":"entry"}}`)
	with := []byte(`{"graphs":{"agent":"entry"},"checkpointer":{"ttl":{"default_ttl":60,"strategy":"delete"}}}`)
	updated := []byte(`{"graphs":{"agent":"entry"},"checkpointer":{"ttl":{"default_ttl":10,"strategy":"delete"}}}`)
	reordered := []byte(`{"checkpointer":{"ttl":{"strategy":"delete","default_ttl":60}},"graphs":{"agent":"entry"}}`)
	for _, tc := range []struct {
		name          string
		before, after []byte
		want          bool
	}{
		{"added", without, with, true},
		{"updated", with, updated, true},
		{"removed", with, without, true},
		{"reordered", with, reordered, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := devManifestChanged(tc.before, tc.after); got != tc.want {
				t.Errorf("restart = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestDevAStopWeSentSucceeds(t *testing.T) {
	if err := classifyLangGraphOutcome(procutil.Outcome{Stopped: true}, devTestNoStderr()); err != nil {
		t.Fatal(err)
	}
}

func TestDevDeploymentNameIsScopedToCredentialAndAssistant(t *testing.T) {
	project := devTestProject(filepath.FromSlash("/projects/agent"), TypeScript, "agent.ts")
	first := devDeploymentName("key-a", project, "agent")
	otherCredential := devDeploymentName("key-b", project, "agent")
	otherAssistant := devDeploymentName("key-a", project, "other-agent")

	if first == otherCredential || first == otherAssistant {
		t.Fatalf("got %q, %q, %q", first, otherCredential, otherAssistant)
	}
}

func TestDevDeploymentNameIsScopedToProject(t *testing.T) {
	project := devTestProject(filepath.FromSlash("/projects/agent-a"), TypeScript, "agent.ts")
	otherProject := devTestProject(filepath.FromSlash("/projects/agent-b"), TypeScript, "agent.ts")

	if first, second := devDeploymentName("key", project, "agent"), devDeploymentName("key", otherProject, "agent"); first == second {
		t.Fatalf("both are %q", first)
	}
}

func TestDevDeploymentNameDoesNotExposeIdentityInputs(t *testing.T) {
	project := devTestProject(filepath.FromSlash("/projects/private-project"), TypeScript, "agent.ts")
	name := devDeploymentName("secret-key", project, "private-agent")

	if !strings.HasPrefix(name, "dev-") {
		t.Errorf("got %q", name)
	}
	for _, input := range []string{"secret-key", "private-agent", "private-project"} {
		if strings.Contains(name, input) {
			t.Errorf("%q exposes %q", name, input)
		}
	}
}

// devTestCompiledScheduleCrons compiles `schedules/` the way `mda dev` does,
// so the banner is tested against the shape the compiler actually writes.
func devTestCompiledScheduleCrons(t *testing.T, schedules ...[2]string) ScheduleCrons {
	t.Helper()
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({ name: \"demo\", model: \"openai:gpt-5\" });\n")
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	files := []string{"agent.ts", "identity.ts"}
	for _, schedule := range schedules {
		path := "schedules/" + schedule[0] + ".ts"
		compileTestWrite(t, root, path, "import { defineSchedule } from \"managed-deepagents\";\n"+
			"export const schedule = defineSchedule({ cron: \""+schedule[1]+"\", prompt: \"Go\" });\n")
		files = append(files, path)
	}
	project := compileTestProject(root, files...)
	summary, err := compileTestCompile(project, filepath.Join(root, ".mda", "build"))
	if err != nil {
		t.Fatal(err)
	}
	return summary.ScheduleCrons
}

func devTestSummaryFixture(t *testing.T) (*Project, *CompileSummary) {
	t.Helper()
	project := devTestProject(filepath.FromSlash("/tmp/demo"), TypeScript, "agent.ts", "agent.ts")
	summary := &CompileSummary{
		OutDir:      filepath.FromSlash("/tmp/demo/.mda/build"),
		Copied:      []string{"agent.ts"},
		AssistantID: "demo",
		Connectors:  []string{filepath.FromSlash("connectors/gmail.ts"), filepath.FromSlash("connectors/notion.ts")},
		Identity: &IdentitySummary{
			Path:  "identity.ts",
			Auth:  IdentityAuthBackend,
			Scope: &IdentityScopeAxes{Credentials: "agent"},
		},
		Memory: MemoryDecision{Declared: &MemorySummary{
			Path:  "memory.ts",
			Scope: MemoryLayers{Agent: true},
		}},
		Sandbox: true,
		ScheduleCrons: devTestCompiledScheduleCrons(t,
			[2]string{"daily-check-in", "0 9 * * *"},
			[2]string{"weekly-digest", "0 10 * * 1"},
		),
	}
	return project, summary
}

func devTestWantContains(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("missing %q in:\n%s", needle, text)
		}
	}
}

func devTestWantNotContains(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			t.Errorf("unexpected %q in:\n%s", needle, text)
		}
	}
}

func TestDevFeatureSummaryListsSchedulesAndOmitsEmptySkills(t *testing.T) {
	project, summary := devTestSummaryFixture(t)
	labels := []string{"gmail", "notion (word)"}
	lines := featureSummaryLines(project, summary, labels, &publicAPIURL{Kind: publicAPIURLMissing}, true, true)
	joined := strings.Join(lines, "\n")

	devTestWantContains(t, joined,
		"Agent          demo (agent.ts)",
		"Identity       identity.ts\n│                 auth=backend\n│                 credentials=agent",
		// Memory reports its own line: scope + file, never contents.
		"Memory         agent\n│                 memory.ts",
		"local Studio uses MDA_LOCAL_DEV",
		"Connectors     gmail, notion (word)",
		"Schedules      daily-check-in (0 9 * * *), weekly-digest (0 10 * * 1)",
		"Sandbox        LangSmith",
		"Public URL     not set — Events connectors need",
		"Context        .mda/__contexthub__",
	)
	devTestWantNotContains(t, joined, "not provisioned", "Skills")
}

func TestDevFeatureSummaryNamesAssistantMemory(t *testing.T) {
	_, summary := devTestSummaryFixture(t)
	summary.Memory.Declared.Scope.Assistant = true
	if got, want := formatMemoryLine(summary.Memory), "Memory         agent, assistant\n│                 memory.ts"; got != want {
		t.Fatalf("got %q", got)
	}
}

func TestDevFeatureSummarySaysWhenSchedulesStayOffTheLocalServer(t *testing.T) {
	project, summary := devTestSummaryFixture(t)
	lines := featureSummaryLines(project, summary, nil, nil, false, false)
	devTestWantContains(t, strings.Join(lines, "\n"),
		"Schedules      daily-check-in (0 9 * * *), weekly-digest (0 10 * * 1)\n│                 not provisioned locally (--no-schedules)")
}

func TestFeatureSummaryNotesGithubChannelIsNotAvailableInDev(t *testing.T) {
	project, summary := devTestSummaryFixture(t)
	summary.Channels = []string{filepath.FromSlash("channels/github.ts")}
	summary.ChannelProviders = []string{"github"}
	joined := strings.Join(featureSummaryLines(project, summary, nil, nil, false, true), "\n")

	devTestWantContains(t, joined, "GitHub         not available in dev · deploy to receive GitHub events")
	devTestWantNotContains(t, joined, "Public URL")
}

func TestDevFeatureSummaryOmitsConnectorsSchedulesSandboxWhenAbsent(t *testing.T) {
	project, summary := devTestSummaryFixture(t)
	summary.Connectors = nil
	summary.ScheduleCrons = ScheduleCrons{}
	summary.Sandbox = false
	summary.Identity = nil
	joined := strings.Join(featureSummaryLines(project, summary, nil, nil, false, true), "\n")

	devTestWantContains(t, joined, "Identity       none — no managed auth")
	devTestWantNotContains(t, joined, "Connectors", "Schedules", "Sandbox", "Public URL", "GitHub")
}

func TestDevConnectorLabelIsTheFileStem(t *testing.T) {
	if got := connectorSummaryLabels([]string{filepath.FromSlash("tools/mcp.ts")}); !slices.Equal(got, []string{"mcp"}) {
		t.Fatalf("got %v", got)
	}
}

func TestDevPublicUrlHttpsIsShownWhenSet(t *testing.T) {
	line, ok := formatPublicURLLine(&publicAPIURL{Kind: publicAPIURLHTTPS, URL: "https://tunnel.example"}, false)
	if !ok || line != "Public URL     https://tunnel.example" {
		t.Fatalf("got %q, %v", line, ok)
	}
}

func TestDevTypescriptDepsFingerprintChangesWhenPackageJsonChanges(t *testing.T) {
	dir := t.TempDir()
	devTestWrite(t, filepath.Join(dir, "package.json"), "{\"name\":\"a\"}\n")
	devTestWrite(t, filepath.Join(dir, "package-lock.json"), "{\"lockfileVersion\":3}\n")
	first, err := typeScriptDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}

	devTestWrite(t, filepath.Join(dir, "package.json"), "{\"name\":\"b\"}\n")
	second, err := typeScriptDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("both are %q", first)
	}
}

func TestDevPythonDepsFingerprintChangesWhenALocalPackageManifestChanges(t *testing.T) {
	dir := t.TempDir()
	devTestWrite(t, filepath.Join(dir, "pyproject.toml"), "[project]\nname = \"a\"\n")
	local := filepath.Join(dir, "__local__", "my-dep", "pyproject.toml")
	devTestWrite(t, local, "[project]\nname = \"my-dep\"\ndependencies = []\n")
	first, err := pythonDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}

	devTestWrite(t, local, "[project]\nname = \"my-dep\"\ndependencies = [\"httpx\"]\n")
	second, err := pythonDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("both are %q", first)
	}
}

func TestDevPythonDepsFingerprintChangesWhenPyprojectChanges(t *testing.T) {
	dir := t.TempDir()
	devTestWrite(t, filepath.Join(dir, "pyproject.toml"), "[project]\nname = \"a\"\ndependencies = []\n")
	first, err := pythonDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}

	devTestWrite(t, filepath.Join(dir, "pyproject.toml"), "[project]\nname = \"a\"\ndependencies = [\"httpx\"]\n")
	second, err := pythonDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("both are %q", first)
	}
}

func TestDevInstallTypescriptBuildDepsSkipsWhenStampMatches(t *testing.T) {
	dir := t.TempDir()
	devTestWrite(t, filepath.Join(dir, "package.json"), "{\"name\":\"smoke\",\"private\":true}\n")
	devTestWrite(t, filepath.Join(dir, "package-lock.json"), "{\"lockfileVersion\":3}\n")
	if err := os.MkdirAll(filepath.Join(dir, "node_modules"), 0o755); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := typeScriptDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeDepsStamp(dir, fingerprint); err != nil {
		t.Fatal(err)
	}
	if stale, err := typeScriptDepsStale(dir); err != nil || stale {
		t.Fatalf("stale = %v, %v", stale, err)
	}

	// Would fail if it tried to run npm ci against this incomplete manifest.
	var out bytes.Buffer
	installed, err := installDevTypeScriptDeps(context.Background(), &out, dir)
	if err != nil || installed != depsUpToDate {
		t.Fatalf("got %v, %v", installed, err)
	}
	if out.Len() != 0 {
		t.Fatalf("got %q", out.String())
	}
}

func TestDevInstallPythonBuildDepsSkipsWhenStampMatches(t *testing.T) {
	dir := t.TempDir()
	devTestWrite(t, filepath.Join(dir, "pyproject.toml"), "[project]\nname = \"smoke\"\nversion = \"0.0.0\"\ndependencies = []\n")
	if err := os.MkdirAll(filepath.Join(dir, ".venv"), 0o755); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := pythonDepsFingerprint(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeDepsStamp(dir, fingerprint); err != nil {
		t.Fatal(err)
	}

	// Would fail if it tried to run uv sync against this incomplete project.
	installed, err := installDevPythonDeps(context.Background(), io.Discard, dir)
	if err != nil || installed != depsUpToDate {
		t.Fatalf("got %v, %v", installed, err)
	}
}
