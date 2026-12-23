package mda

// Ports the Rust CLI's compile tests that apply to TypeScript projects:
//
//   - crates/mda/src/compile/mod.rs: `api_version_tests` and `output_tests`
//     (`python_version_tests` covers Python version resolution, which is not
//     ported).
//   - crates/mda/src/compile/tests.rs, with the fixtures of
//     crates/mda/src/compile/test_support.rs: the build-directory, refresh,
//     naming and async-subagent tests. compile_typescript_test.go holds the
//     rest of that file.
//
// compile_python_test.go holds the Python cases. The npm lockfile is stubbed
// the way the Rust unit tests stub it, so nothing here runs npm.

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	compileTestAgentSource = "export const agent = defineDeepAgent({ name: \"agent\", model: \"openai:gpt-5\" });\n"
	compileTestIdentity    = "import { defineIdentity } from \"managed-deepagents\";\n" +
		"export const identity = defineIdentity({ auth: \"backend\" });\n"
	compileTestEmptyPackage = "{\n  \"name\": \"example\",\n  \"dependencies\": {}\n}\n"
	// compileTestStubLock is the placeholder lockfile of the Rust unit tests
	// (`write_stub_lockfile` in compile/manifest.rs).
	compileTestStubLock = "{\n  \"name\": \"mda-test-stub\",\n  \"lockfileVersion\": 3,\n  \"requires\": true,\n" +
		"  \"packages\": {\n    \"\": {\n      \"name\": \"mda-test-stub\"\n    }\n  }\n}\n"
)

func compileTestWrite(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func compileTestRead(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func compileTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func compileTestIsFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func compileTestIsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// compileTestSetupRuntime is `setup_mock_ts_runtime`.
func compileTestSetupRuntime(t *testing.T, root string) {
	t.Helper()
	t.Setenv(LanggraphAPIVersionEnv, "")
	compileTestWrite(t, root, "node_modules/managed-deepagents/dist/index.js", "// mock runtime\n")
	compileTestWrite(t, root, "node_modules/managed-deepagents/dist/runtime/index.js", "// mock runtime entry\n")
}

// compileTestRoot is a temporary project root holding the mock runtime.
func compileTestRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	compileTestSetupRuntime(t, root)
	return root
}

// compileTestProject is a TypeScript project whose agent file is agent.ts.
func compileTestProject(root string, files ...string) *Project {
	// Tests name files with forward slashes; a project lists them as OS paths.
	native := make([]string, len(files))
	for index, file := range files {
		native[index] = filepath.FromSlash(file)
	}
	return &Project{Root: root, Language: TypeScript, AgentFile: "agent.ts", Files: native}
}

func compileTestRuntime(project *Project) Runtime {
	return Runtime{
		Source:  filepath.Join(project.Root, "node_modules", "managed-deepagents", "dist"),
		Version: "0.0.0-test",
	}
}

func compileTestStubLockfile(_ context.Context, outDir string, pkg []byte) error {
	if err := os.WriteFile(filepath.Join(outDir, "package-lock.json"), []byte(compileTestStubLock), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(outDir, lockInputMarker), pkg, 0o644)
}

func compileTestOptions() CompileOptions {
	return CompileOptions{Stderr: io.Discard, lockfile: compileTestStubLockfile}
}

func compileTestCompile(project *Project, outDir string) (*CompileSummary, error) {
	return Compile(context.Background(), project, outDir, compileTestRuntime(project), compileTestOptions())
}

func compileTestRefresh(project *Project, outDir string) (*CompileSummary, error) {
	return CompileDev(context.Background(), project, outDir, compileTestRuntime(project), CompileRefresh, false, compileTestOptions())
}

func compileTestDeploy(project *Project, outDir string, deploy DeployContext) (*CompileSummary, error) {
	return CompileForDeploy(context.Background(), project, outDir, deploy, compileTestRuntime(project), compileTestOptions())
}

func compileTestEval(project *Project, outDir, modelOverride string) (*CompileSummary, error) {
	apiVersion, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return nil, err
	}
	return CompileForEval(context.Background(), project, outDir, compileTestRuntime(project), apiVersion, modelOverride, compileTestOptions())
}

// compileTestOK unwraps a compile that must succeed.
func compileTestOK(t *testing.T, summary *CompileSummary, err error) *CompileSummary {
	t.Helper()
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	return summary
}

// compileTestFail is the message of a compile that must fail.
func compileTestFail(t *testing.T, _ *CompileSummary, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("compile succeeded, want an error")
	}
	return err.Error()
}

func compileTestWant(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if !strings.Contains(text, needle) {
			t.Errorf("missing %q in:\n%s", needle, text)
		}
	}
}

func compileTestWantNot(t *testing.T, text string, needles ...string) {
	t.Helper()
	for _, needle := range needles {
		if strings.Contains(text, needle) {
			t.Errorf("unexpected %q in:\n%s", needle, text)
		}
	}
}

func compileTestJSON(t *testing.T, path string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(compileTestRead(t, path)), &value); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return value
}

// compileTestLookup walks object keys (string) and array indexes (int).
func compileTestLookup(value any, path ...any) (any, bool) {
	for _, step := range path {
		switch step := step.(type) {
		case string:
			object, ok := value.(map[string]any)
			if !ok {
				return nil, false
			}
			if value, ok = object[step]; !ok {
				return nil, false
			}
		case int:
			array, ok := value.([]any)
			if !ok || step >= len(array) {
				return nil, false
			}
			value = array[step]
		}
	}
	return value, true
}

func compileTestHas(value any, path ...any) bool {
	_, ok := compileTestLookup(value, path...)
	return ok
}

// compileTestJSONEq asserts the value at path, written as decoded JSON.
func compileTestJSONEq(t *testing.T, value any, want any, path ...any) {
	t.Helper()
	got, ok := compileTestLookup(value, path...)
	if !ok {
		t.Errorf("%v is missing, want %v", path, want)
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%v = %v, want %v", path, got, want)
	}
}

// compileTestCron is a schedule's cron as decoded JSON.
func compileTestCron(t *testing.T, summary *CompileSummary, name string) any {
	t.Helper()
	cron, ok := summary.ScheduleCrons[name]
	if !ok {
		t.Fatalf("no cron %q in %v", name, summary.ScheduleCrons.Names())
	}
	text, err := serdeJSONPretty(cron)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func compileTestContainsValue(values any, want string) bool {
	array, _ := values.([]any)
	for _, value := range array {
		if value == want {
			return true
		}
	}
	return false
}

func compileTestMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func compileTestModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

// compile/mod.rs: api_version_tests.

func TestDefaultIs0210rc2(t *testing.T) {
	if LanggraphAPIVersion != "0.21.0rc2" {
		t.Errorf("LanggraphAPIVersion = %q", LanggraphAPIVersion)
	}
}

func TestResolveFallsBackToDefaultWhenUnset(t *testing.T) {
	if got, err := resolveLanggraphAPIVersion(""); err != nil || got != LanggraphAPIVersion {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestResolveFallsBackToDefaultWhenBlank(t *testing.T) {
	if got, err := resolveLanggraphAPIVersion("   "); err != nil || got != LanggraphAPIVersion {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestResolveAcceptsVersionStemOverride(t *testing.T) {
	if got, err := resolveLanggraphAPIVersion("0.13.0rc1"); err != nil || got != "0.13.0rc1" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestResolveTrimsVersionStemOverride(t *testing.T) {
	if got, err := resolveLanggraphAPIVersion("  0.13.0rc1  "); err != nil || got != "0.13.0rc1" {
		t.Errorf("got %q, %v", got, err)
	}
}

func compileTestResolveError(t *testing.T, override, want string) {
	t.Helper()
	_, err := resolveLanggraphAPIVersion(override)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestResolveRejectsInternalWhitespace(t *testing.T) {
	compileTestResolveError(t, "0.13.0 rc1", "must not contain whitespace")
}

func TestResolveRejectsFullDockerTag(t *testing.T) {
	compileTestResolveError(t, "0.13.0rc1-node22", "version stem only")
}

func TestResolveRejectsPythonTagSuffix(t *testing.T) {
	compileTestResolveError(t, "0.13.0rc1-py3.11", "version stem only")
}

func TestResolveRejectsRegistryPath(t *testing.T) {
	compileTestResolveError(t, "registry.example/langgraph-api:0.13", "version stem only")
}

// compile/mod.rs: output_tests.

func TestBuildResultUsesInitActionVocabularyAndHidesInternalDetails(t *testing.T) {
	got := buildResultItems(".mda/build", ".", nil)
	want := []SequenceItem{
		Section("Managed app compiled", ".mda/build"),
		Section("Run locally", "mda dev"),
		Section("Deploy when ready", "mda deploy"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBuildResultQualifiesCommandsForAnExplicitProjectPath(t *testing.T) {
	got := buildResultItems("agents/research/.mda/build", "agents/research", nil)
	want := []SequenceItem{
		Section("Managed app compiled", "agents/research/.mda/build"),
		Section("Run locally", "mda dev agents/research"),
		Section("Deploy when ready", "mda deploy agents/research"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestBuildResultKeepsCompilerWarningsInTheSequence(t *testing.T) {
	got := buildResultItems(".mda/build", ".", []string{"Public HTTP route found"})
	want := []SequenceItem{
		Section("Managed app compiled", ".mda/build"),
		Section("Build warnings", "Public HTTP route found"),
		Section("Run locally", "mda dev"),
		Section("Deploy when ready", "mda deploy"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// compile/tests.rs: end-to-end TypeScript compilation.

// The Rust test also runs every case for Python.
func TestCompileRejectsManagedSettingsBeforeReplacingBuildOutput(t *testing.T) {
	cases := [][2]string{
		{"backend", "Configure the sandbox in sandbox/."},
		{"store", "MDA provides the store automatically."},
		{"checkpointer", "MDA provides the checkpointer automatically."},
		{"instructions", "Use a factory entrypoint to select instructions per run; static agents use instructions.md."},
		{"mcp", "Use a factory entrypoint to select MCP servers per run; static agents use tools/mcp.ts."},
		{"memory", "Use a factory entrypoint to select memory per run; static agents use memory.ts."},
		{"sandbox", "Use a factory entrypoint to select a sandbox per run; static agents use sandbox/index.ts."},
		{"systemPrompt", "Use a factory entrypoint with `instructions` for per-run prompts; static agents use instructions.md."},
	}
	for _, testCase := range cases {
		key, hint := testCase[0], testCase[1]
		root := compileTestRoot(t)
		compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({ name: 'research', "+key+": undefined });")
		compileTestWrite(t, root, ".mda/build/previous.txt", "keep this build")
		compileTestWrite(t, root, ".mda/build/"+buildMarker, "")
		project := compileTestProject(root, "agent.ts")

		summary, err := compileTestCompile(project, filepath.Join(root, ".mda/build"))
		message := compileTestFail(t, summary, err)

		if want := "agent.ts: Remove `" + key + "` from defineDeepAgent(...). " + hint; message != want {
			t.Errorf("error = %q, want %q", message, want)
		}
		if got := compileTestRead(t, filepath.Join(root, ".mda/build/previous.txt")); got != "keep this build" {
			t.Errorf("previous.txt = %q", got)
		}
		if compileTestExists(filepath.Join(root, ".mda/__contexthub__")) {
			t.Errorf("%s: the local context hub was created", key)
		}
	}
}

func TestCompileCopiesFilesVerbatimAndGeneratesAManagedEntry(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "tools/query-db.ts", "export const queryDB = 1;\n")
	project := compileTestProject(root, "agent.ts", "tools/query-db.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestCompile(project, outDir)
	summary = compileTestOK(t, summary, err)

	if summary.AssistantID != "agent" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	// The user's agent file is carried over byte-for-byte: no transform.
	if got := compileTestRead(t, filepath.Join(outDir, "agent.ts")); got != compileTestAgentSource {
		t.Errorf("agent.ts = %q", got)
	}
	// The generated entry imports from the vendored runtime (workspace package).
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"managed-deepagents/runtime",
		"import { agent as definition } from \"./agent\"",
		"export function agent(config: ManagedRunConfig, runtime: ManagedServerRuntime)",
	)
	// Other files are carried over byte-for-byte too.
	if got := compileTestRead(t, filepath.Join(outDir, "tools/query-db.ts")); got != "export const queryDB = 1;\n" {
		t.Errorf("tools/query-db.ts = %q", got)
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_entry.ts:agent", "graphs", "agent")
}

func TestCompilePreservesThreadTTLWithoutReplacingManagedConfig(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "langgraph.json", `{
		"graphs": {"unmanaged": "./other.ts:graph"},
		"checkpointer": {
			"backend": "custom",
			"path": "./other.ts:checkpointer",
			"ttl": {"strategy": "delete", "default_ttl": 43200, "sweep_interval_minutes": 60}
		}
	}`)
	project := compileTestProject(root, "agent.ts", "langgraph.json")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)
	path := filepath.Join(outDir, "langgraph.json")
	manifest := compileTestJSON(t, path)
	compileTestJSONEq(t, manifest, "./_mda_entry.ts:agent", "graphs", "agent")
	if compileTestHas(manifest, "graphs", "unmanaged") {
		t.Fatal("source graphs must not replace managed graphs")
	}
	compileTestJSONEq(t, manifest, map[string]any{
		"ttl": map[string]any{"strategy": "delete", "default_ttl": float64(43200), "sweep_interval_minutes": float64(60)},
	}, "checkpointer")

	previous := compileTestRead(t, path)
	compileTestWrite(t, root, "langgraph.json", `{"checkpointer":{"ttl":{"default_ttl":"60m"}}}`)
	summary, err = compileTestRefresh(project, outDir)
	compileTestWant(t, compileTestFail(t, summary, err), "checkpointer.ttl.default_ttl must be a JSON number")
	if got := compileTestRead(t, path); got != previous {
		t.Fatal("invalid TTL replaced the running build's manifest")
	}

	compileTestWrite(t, root, "langgraph.json", `{"checkpointer":{"ttl":{"default_ttl":10.5}}}`)
	summary, err = compileTestRefresh(project, outDir)
	compileTestOK(t, summary, err)
	compileTestJSONEq(t, compileTestJSON(t, path), 10.5, "checkpointer", "ttl", "default_ttl")

	compileTestWrite(t, root, "langgraph.json", `{}`)
	summary, err = compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)
	if compileTestHas(compileTestJSON(t, path), "checkpointer") {
		t.Fatal("removing the project TTL must remove it from the compiled manifest")
	}
}

func TestCompileNormalizesStaticNameAsAssistantId(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({\n"+
		"  name: \"Research_Assistant\",\n"+
		"  model: \"openai:gpt-5\",\n"+
		"});\n")
	compileTestWrite(t, root, "schedules/daily.ts", "import { defineSchedule } from \"managed-deepagents\";\n"+
		"export const schedule = defineSchedule({\n"+
		"  cron: \"0 9 * * *\",\n"+
		"  prompt: \"Write the digest.\",\n"+
		"});\n")
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	project := compileTestProject(root, "identity.ts", "agent.ts", "schedules/daily.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestCompile(project, outDir)
	summary = compileTestOK(t, summary, err)

	if summary.AssistantID != "research-assistant" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_entry.ts:agent", "graphs", "research-assistant")
	if compileTestHas(manifest, "graphs", "agent") {
		t.Error("graphs.agent is present")
	}
	compileTestJSONEq(t, compileTestCron(t, summary, "daily"), "research-assistant", "graph")
}

// The Rust test also builds a Python factory.
func TestCompileBuildsPlainFactoriesWithoutRunningAuthoredCode(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "agent.ts",
		"export async function agent(runtime) { markFactoryCalled(); return defineDeepAgent({ name: 'plain' }); }")
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda/build")
	compileTestSetupRuntime(t, root)

	summary, err := compileTestCompile(project, outDir)
	summary = compileTestOK(t, summary, err)

	if summary.AssistantID != "plain" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWant(t, entry, "compileManagedAgent(definition, config,", "}, runtime)")
	compileTestWantNot(t, entry, "assertStaticAgentDefinition")
}

func TestCompileBuildsTypescriptFactoryEntryWithoutRunningFactory(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = () => {\n"+
		"  markFactoryCalled();\n"+
		"  return defineDeepAgent({ name: \"support\" });\n"+
		"};\n")
	compileTestWrite(t, root, "package.json", "{\n"+
		"  \"name\": \"dynamic-example\",\n"+
		"  \"dependencies\": {\n"+
		"    \"@langchain/openai\": \"1.5.5\",\n"+
		"    \"@langchain/anthropic\": \"1.5.1\"\n"+
		"  }\n"+
		"}\n")
	compileTestWrite(t, root, "tools/mcp.ts", "import { defineMcp } from \"managed-deepagents\";\n"+
		"export const mcp = defineMcp({\n"+
		"  servers: { docs: { transport: \"http\", url: \"https://docs.example.com/mcp\" } },\n"+
		"});\n")
	compileTestWrite(t, root, "memory.ts", "import { defineMemory, memoryLayer } from \"managed-deepagents\";\n"+
		"export const memory = defineMemory({ agent: memoryLayer() });\n")
	compileTestWrite(t, root, "skills/team-playbook/SKILL.md", "# Team playbook\n")
	project := compileTestProject(root, "agent.ts", "memory.ts", "package.json", "skills/team-playbook/SKILL.md", "tools/mcp.ts")
	outDir := filepath.Join(root, ".mda/build")

	summary, err := compileTestCompile(project, outDir)
	summary = compileTestOK(t, summary, err)

	if summary.AssistantID != "support" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	if !reflect.DeepEqual(summary.Connectors, []string{filepath.FromSlash("tools/mcp.ts")}) {
		t.Errorf("Connectors = %v", summary.Connectors)
	}
	if !summary.Memory.AgentEnabled() {
		t.Error("agent memory is off")
	}
	if !summary.HasSkills {
		t.Error("HasSkills is false")
	}
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, map[string]any{
		"support":                  "./_mda_entry.ts:agent",
		"support--general-purpose": "./_mda_entry.ts:agent__general_purpose",
	}, "graphs")
	// Only `mda dev` relaxes the Agent Server's webhook policy; `mda build` keeps it.
	if compileTestHas(langgraph, "webhooks") {
		t.Errorf("webhooks is present: %v", langgraph)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWantNot(t, entry, "assertStaticAgentDefinition")
	compileTestWant(t, entry, "connectors", "memory")
	pkg := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, pkg, "1.5.5", "dependencies", "@langchain/openai")
	compileTestJSONEq(t, pkg, "1.5.1", "dependencies", "@langchain/anthropic")
}

func TestCompileUsesStaticNameFromTypescriptFactory(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = (ctx) =>\n"+
		"  defineDeepAgent({ name: \"Support_Assistant\", model: selectModel(ctx) })\n"+
		";\n")
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda/build")

	summary, err := compileTestCompile(project, outDir)
	summary = compileTestOK(t, summary, err)

	if summary.AssistantID != "support-assistant" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, "./_mda_entry.ts:agent", "graphs", "support-assistant")
	if compileTestHas(langgraph, "graphs", "agent") {
		t.Error("graphs.agent is present")
	}
}

// compileTestAgentError compiles a project of one agent.ts and returns the
// error.
func compileTestAgentError(t *testing.T, source string) string {
	t.Helper()
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", source)
	summary, err := compileTestCompile(compileTestProject(root, "agent.ts"), filepath.Join(root, ".mda", "build"))
	return compileTestFail(t, summary, err)
}

func TestCompileRejectsMissingAgentName(t *testing.T) {
	message := compileTestAgentError(t, "export const agent = defineDeepAgent({ model: \"openai:gpt-5\" });\n")
	compileTestWant(t, message, "agent `name` is required", "name: \"research-assistant\"", "defineDeepAgent(...)")
}

func TestCompileRejectsDynamicAgentName(t *testing.T) {
	message := compileTestAgentError(t, "export const agent = defineDeepAgent({ name: process.env.AGENT_NAME });\n")
	compileTestWant(t, message, "must be a static string literal")
}

func TestCompileRejectsNonliteralTypescriptFactoryAgentName(t *testing.T) {
	message := compileTestAgentError(t, "const NAME = \"support\";\n"+
		"export const agent = () => defineDeepAgent({ name: NAME });\n")
	compileTestWant(t, message, "must be a static string literal")
}

func TestCompileRejectsInvalidAgentName(t *testing.T) {
	message := compileTestAgentError(t, "export const agent = defineDeepAgent({ name: \"1bad\" });\n")
	compileTestWant(t, message, "must start with an ASCII letter")
}

func TestCompileInlinesTextModuleImports(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "prompt.md", "# Prompt\n\nUse `code` and ${vars}.\n")
	compileTestWrite(t, root, "agent.ts", "import { defineDeepAgent } from \"managed-deepagents\";\n"+
		"import promptText from \"./prompt.md\" with { type: \"text\" };\n"+
		"export const agent = defineDeepAgent({ name: \"agent\", promptText });\n")
	project := compileTestProject(root, "agent.ts", "prompt.md")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	want := "import { defineDeepAgent } from \"managed-deepagents\";\n" +
		"const promptText = `# Prompt\n\nUse \\`code\\` and \\${vars}.\n`;\n" +
		"export const agent = defineDeepAgent({ name: \"agent\", promptText });\n"
	if got := compileTestRead(t, filepath.Join(outDir, "agent.ts")); got != want {
		t.Errorf("agent.ts = %q, want %q", got, want)
	}
	// The referenced markdown is still carried into the build verbatim.
	if !compileTestExists(filepath.Join(outDir, "prompt.md")) {
		t.Error("prompt.md is missing")
	}
}

func TestCompileReplacesPreviousBuildOutput(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, "build")
	// Seed a stale artifact in a stamped build directory: it should be removed
	// by the next compile.
	compileTestWrite(t, outDir, buildMarker, "stamp")
	compileTestWrite(t, outDir, "stale.txt", "old")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	if compileTestExists(filepath.Join(outDir, "stale.txt")) {
		t.Error("stale.txt survived")
	}
	for _, name := range []string{"agent.ts", "_mda_entry.ts"} {
		if !compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s is missing", name)
		}
	}
	if !compileTestIsFile(filepath.Join(outDir, buildMarker)) {
		t.Error("the build marker is missing")
	}
}

func TestCompileRefreshPreservesNodeModulesAndStagedEnvWhileDroppingStaleSources(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "tools/query.ts", "export const q = 1;\n")
	project := compileTestProject(root, "agent.ts", "tools/query.ts")
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	// Simulate a prior `mda dev` install + staged env + LangGraph state.
	compileTestWrite(t, outDir, "node_modules/left-pad/index.js", "module.exports=1\n")
	compileTestWrite(t, outDir, ".mda-deps-stamp", "stamp\n")
	compileTestWrite(t, outDir, ".env", "LANGSMITH_API_KEY=test\n")
	compileTestWrite(t, outDir, ".langgraph_api/keep", "1\n")
	site := filepath.Join(outDir, pythonEmitSiteDir)
	compileTestWrite(t, site, "pydantic/__init__.py", "\n")

	// Drop a source file and refresh: stale copy goes away; preserved dirs stay.
	refreshed := compileTestProject(root, "agent.ts")
	summary, err = compileTestRefresh(refreshed, outDir)
	compileTestOK(t, summary, err)

	if compileTestExists(filepath.Join(outDir, "tools/query.ts")) {
		t.Error("tools/query.ts survived")
	}
	if !compileTestExists(filepath.Join(outDir, "agent.ts")) {
		t.Error("agent.ts is missing")
	}
	if !compileTestIsFile(filepath.Join(outDir, "node_modules/left-pad/index.js")) {
		t.Error("node_modules was dropped")
	}
	if got := compileTestRead(t, filepath.Join(outDir, ".mda-deps-stamp")); got != "stamp\n" {
		t.Errorf(".mda-deps-stamp = %q", got)
	}
	if got := compileTestRead(t, filepath.Join(outDir, ".env")); got != "LANGSMITH_API_KEY=test\n" {
		t.Errorf(".env = %q", got)
	}
	if !compileTestIsFile(filepath.Join(outDir, ".langgraph_api/keep")) {
		t.Error(".langgraph_api was dropped")
	}
	if !compileTestIsFile(filepath.Join(site, "pydantic/__init__.py")) {
		t.Error("the emit site was dropped")
	}
}

func TestCompileFullKeepsDependencyCachesButDropsStagedEnvAndStaleSources(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "tools/query.ts", "export const q = 1;\n")
	project := compileTestProject(root, "agent.ts", "tools/query.ts")
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	// Simulate a prior emit / `mda dev` install, emit site, and staged env.
	compileTestWrite(t, outDir, "node_modules/left-pad/index.js", "module.exports=1\n")
	site := filepath.Join(outDir, pythonEmitSiteDir)
	compileTestMkdir(t, filepath.Join(site, "pydantic"))
	compileTestWrite(t, outDir, ".env", "LANGSMITH_API_KEY=test\n")
	compileTestMkdir(t, filepath.Join(outDir, ".langgraph_api"))

	rebuilt := compileTestProject(root, "agent.ts")
	summary, err = compileTestCompile(rebuilt, outDir)
	compileTestOK(t, summary, err)

	if !compileTestIsFile(filepath.Join(outDir, "node_modules/left-pad/index.js")) {
		t.Error("node_modules was dropped")
	}
	if !compileTestIsDir(filepath.Join(site, "pydantic")) {
		t.Error("the emit site was dropped")
	}
	if !compileTestIsFile(filepath.Join(outDir, "agent.ts")) {
		t.Error("agent.ts is missing")
	}
	for _, name := range []string{"tools/query.ts", ".env", ".langgraph_api"} {
		if compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s survived", name)
		}
	}
}

func TestWriteIfChangedPreservesMtimeWhenBytesMatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "langgraph.json")
	if err := os.WriteFile(path, []byte("{\"graphs\":{}}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before := compileTestModTime(t, path)
	time.Sleep(20 * time.Millisecond)

	if wrote, err := writeIfChanged(path, []byte("{\"graphs\":{}}\n")); err != nil || wrote {
		t.Errorf("writeIfChanged = %v, %v, want no write", wrote, err)
	}
	if !compileTestModTime(t, path).Equal(before) {
		t.Error("mtime changed on an identical write")
	}

	if wrote, err := writeIfChanged(path, []byte("{\"graphs\":{\"a\":\"./x\"}}\n")); err != nil || !wrote {
		t.Errorf("writeIfChanged = %v, %v, want a write", wrote, err)
	}
	if compileTestModTime(t, path).Equal(before) {
		t.Error("mtime did not change on a new write")
	}
}

func TestCompileRefreshDoesNotReplaceManagedLockfileWithAuthorLock(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "package.json",
		"{\n  \"name\": \"example\",\n  \"dependencies\": { \"managed-deepagents\": \"^0.0.2\" }\n}\n")
	compileTestWrite(t, root, "package-lock.json",
		"{\n  \"name\": \"example\",\n  \"lockfileVersion\": 3,\n  \"requires\": true,\n  \"packages\": {}\n}\n")
	project := compileTestProject(root, "agent.ts", "package.json", "package-lock.json")
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)
	managedLock := compileTestRead(t, filepath.Join(outDir, "package-lock.json"))
	if !strings.Contains(managedLock, "mda-test-stub") {
		t.Error("expected compile to replace the author lock with a managed lockfile")
	}

	// Author lock stays stale; refresh must keep the managed lock so the deps
	// stamp does not look dirty on every model-only rebuild.
	summary, err = compileTestRefresh(project, outDir)
	compileTestOK(t, summary, err)
	if got := compileTestRead(t, filepath.Join(outDir, "package-lock.json")); got != managedLock {
		t.Errorf("package-lock.json = %q, want %q", got, managedLock)
	}
}

// `--env-file config/staging.env` is not a name discovery skips; its secrets
// must still stay out of the build that deploy uploads.
func TestCompileLeavesOutTheEnvFile(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "config/staging.env", "OPENAI_API_KEY=secret\n")
	loaded, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	project := loaded.WithoutEnvFile(filepath.Join(root, "config/staging.env"))
	outDir := filepath.Join(root, "build")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	if !compileTestIsFile(filepath.Join(outDir, "agent.ts")) {
		t.Error("agent.ts is missing")
	}
	if compileTestExists(filepath.Join(outDir, "config/staging.env")) {
		t.Error("config/staging.env was carried into the build")
	}
}

// A build dir written by an older CLI still holds the author's pnpm lockfile;
// refresh must prune it rather than let it survive next to the managed lock.
func TestCompileRefreshPrunesLockfilesAnOlderCliCopied(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "package.json",
		"{\n  \"name\": \"example\",\n  \"dependencies\": { \"managed-deepagents\": \"^0.0.2\" }\n}\n")
	compileTestWrite(t, root, "pnpm-lock.yaml", "author\n")
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)
	if compileTestExists(filepath.Join(outDir, "pnpm-lock.yaml")) {
		t.Error("pnpm-lock.yaml was carried into the build")
	}
	compileTestWrite(t, outDir, "pnpm-lock.yaml", "stale\n")

	summary, err = compileTestRefresh(project, outDir)
	compileTestOK(t, summary, err)

	if compileTestExists(filepath.Join(outDir, "pnpm-lock.yaml")) {
		t.Error("pnpm-lock.yaml survived the refresh")
	}
	if !compileTestIsFile(filepath.Join(outDir, "package-lock.json")) {
		t.Error("package-lock.json is missing")
	}
}

func TestCompilePreservesExecutablePermissionsOnCopiedHelpers(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix permission bits")
	}
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "scripts/run.sh", "#!/bin/sh\necho hi\n")
	if err := os.Chmod(filepath.Join(root, "scripts/run.sh"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := compileTestProject(root, "agent.ts", "scripts/run.sh")
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	mode := func(path string) os.FileMode {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		return info.Mode() & 0o777
	}
	copied := filepath.Join(outDir, "scripts/run.sh")
	if got := mode(copied); got != 0o755 {
		t.Errorf("mode = %o, want 755", got)
	}

	// Mode-only drift on the build copy must be repaired on refresh even when
	// bytes are unchanged (`write_if_changed` skips the write).
	if err := os.Chmod(copied, 0o644); err != nil {
		t.Fatal(err)
	}
	summary, err = compileTestRefresh(project, outDir)
	compileTestOK(t, summary, err)
	if got := mode(copied); got != 0o755 {
		t.Errorf("mode after refresh = %o, want 755", got)
	}
}

func TestPokeDevReloadSignalUpdatesEntryMtime(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, "build")
	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	entry := filepath.Join(outDir, "_mda_entry.ts")
	before := compileTestModTime(t, entry)
	time.Sleep(20 * time.Millisecond)
	if err := PokeDevReloadSignal(outDir, TypeScript); err != nil {
		t.Fatal(err)
	}
	if after := compileTestModTime(t, entry); after.Before(before) {
		t.Errorf("mtime went back: %v -> %v", before, after)
	}
}

func TestCompileReplacesABuildDirectoryWrittenBeforeTheStampExisted(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	project := compileTestProject(root, "agent.ts")

	// A build from a CLI version that predates the stamp: generated artifacts,
	// no marker file.
	outDir := filepath.Join(root, "build")
	compileTestWrite(t, outDir, "langgraph.json", "{}")
	compileTestWrite(t, outDir, "_mda_entry.ts", "// old entry\n")
	compileTestWrite(t, outDir, "stale.txt", "old")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	if compileTestExists(filepath.Join(outDir, "stale.txt")) {
		t.Error("stale.txt survived")
	}
	if !compileTestIsFile(filepath.Join(outDir, buildMarker)) {
		t.Error("the build marker is missing")
	}
}

func TestCompileRefusesAnOutDirItDidNotWrite(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, "notes")
	compileTestWrite(t, outDir, "NOTES.md", "keep me\n")
	compileTestWrite(t, outDir, "nested/.env", "OPENAI_API_KEY=secret\n")

	summary, err := compileTestCompile(project, outDir)
	compileTestWant(t, compileTestFail(t, summary, err), "it is not empty and was not written by `mda`")

	if got := compileTestRead(t, filepath.Join(outDir, "NOTES.md")); got != "keep me\n" {
		t.Errorf("NOTES.md = %q", got)
	}
	if !compileTestIsFile(filepath.Join(outDir, "nested/.env")) {
		t.Error("nested/.env was deleted")
	}
}

func TestCompileAcceptsAnEmptyOutDir(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, "empty")
	compileTestMkdir(t, outDir)

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	if !compileTestIsFile(filepath.Join(outDir, "_mda_entry.ts")) {
		t.Error("_mda_entry.ts is missing")
	}
}

func TestCompileRefusesAnOutDirEqualToTheProjectRoot(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, ".env", "OPENAI_API_KEY=secret\n")
	project := compileTestProject(root, "agent.ts")

	summary, err := compileTestCompile(project, root)
	compileTestWant(t, compileTestFail(t, summary, err), "refusing to build into the project directory")

	for _, name := range []string{"agent.ts", ".env"} {
		if !compileTestIsFile(filepath.Join(root, name)) {
			t.Errorf("%s was deleted", name)
		}
	}
}

func TestCompileRefusesAnOutDirThatContainsTheProject(t *testing.T) {
	root := t.TempDir()
	projectRoot := filepath.Join(root, "project")
	compileTestSetupRuntime(t, projectRoot)
	compileTestWrite(t, projectRoot, "agent.ts", compileTestAgentSource)
	project := compileTestProject(projectRoot, "agent.ts")

	summary, err := compileTestCompile(project, root)
	compileTestWant(t, compileTestFail(t, summary, err), "it contains the project at")

	if !compileTestIsFile(filepath.Join(projectRoot, "agent.ts")) {
		t.Error("agent.ts was deleted")
	}
}

// compile/tests.rs: async subagent graphs.

func TestCompileBuildsAGraphPerTypescriptAsyncSubagent(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({ name: \"lead\", subagents: [\n"+
		"  { name: \"researcher\", description: \"d\", async: true },\n"+
		"  { name: \"helper\", description: \"d\" },\n"+
		"] });\n")
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda/build")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, map[string]any{
		"lead":                  "./_mda_entry.ts:agent",
		"lead--researcher":      "./_mda_entry.ts:agent__researcher",
		"lead--general-purpose": "./_mda_entry.ts:agent__general_purpose",
	}, "graphs")
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"const asyncSubagentGraphs = { \"researcher\": \"lead--researcher\", \"general-purpose\": \"lead--general-purpose\" };",
		"asyncSubagentGraphs }, runtime);",
		"export function agent__researcher(config: ManagedRunConfig, runtime: ManagedServerRuntime) {",
		"asyncSubagent: \"researcher\" }, runtime);",
	)
}

func TestEvalBuildsTypescriptAsyncSubagentGraphs(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"lead\", subagents: [{ name: \"r\", description: \"d\", async: true }] });\n")
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestEval(project, outDir, "")
	compileTestOK(t, summary, err)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.ts")),
		"modelOverride, appDir, asyncSubagentGraphs });",
		"export function agent__r(config) {",
	)
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, "./_mda_eval_entry.ts:agent__r", "graphs", "lead--r")
}

// A TypeScript manifest keys the runtime on `node_version`, so Python
// configuration is irrelevant to it. An unparseable `requires-python` at the
// project root must not fail a build that never reads it.
func TestCompileIgnoresPythonConfigForTypescript(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "pyproject.toml",
		"[project]\nname = \"unrelated\"\nrequires-python = \"not a specifier\"\n")
	project := compileTestProject(root, "agent.ts", "pyproject.toml")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestCompile(project, outDir)
	compileTestOK(t, summary, err)

	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "22", "node_version")
	if compileTestHas(manifest, "python_version") {
		t.Error("python_version is present")
	}
}
