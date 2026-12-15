package mda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// evalTestInit initializes root as a launcher would have it initialized: the
// npm channel with the project's mock runtime.
func evalTestInit(t *testing.T, root string) (*EvalInitSummary, string, error) {
	t.Helper()
	runtimeSource := filepath.Join(root, "node_modules", "managed-deepagents", "dist")
	t.Setenv(InstallChannelEnv, "npm")
	t.Setenv(BundledRuntimePathEnv, runtimeSource)
	t.Setenv(RuntimeVersionEnv, "0.0.0-test")
	executable := filepath.Join(root, "node_modules", "cli")
	compileTestWrite(t, root, "node_modules/cli", "")
	summary, err := EvalInit(EvalInitOptions{Path: root, Executable: executable})
	return summary, executable, err
}

// evalTestJobConfig is the job config the Rust CLI writes for a project with
// no `.env`, with the generated paths spelled for this host.
func evalTestJobConfig(extraEnv string) string {
	generated := ".mda/evals" + string(filepath.Separator)
	if filepath.Separator == '\\' {
		generated = `.mda/evals\\`
	}
	return "{\n" +
		"  \"jobs_dir\": \"" + generated + "jobs\",\n" +
		"  \"n_attempts\": 1,\n" +
		"  \"n_concurrent_trials\": 1,\n" +
		"  \"quiet\": false,\n" +
		"  \"environment\": {\n" +
		"    \"type\": \"docker\"\n" +
		"  },\n" +
		"  \"agents\": [\n" +
		"    {\n" +
		"      \"import_path\": \"mda_harbor.agent:ManagedDeepAgent\",\n" +
		"      \"kwargs\": {\n" +
		"        \"artifact_path\": \"" + generated + "artifact\",\n" +
		"        \"runtime\": \"auto\",\n" +
		"        \"adapter_protocol_version\": 1\n" +
		"      },\n" +
		"      \"env\": {\n" +
		"        \"ANTHROPIC_API_KEY\": \"${ANTHROPIC_API_KEY:-}\",\n" +
		"        \"COHERE_API_KEY\": \"${COHERE_API_KEY:-}\",\n" +
		"        \"DEEPSEEK_API_KEY\": \"${DEEPSEEK_API_KEY:-}\",\n" +
		"        \"FIREWORKS_API_KEY\": \"${FIREWORKS_API_KEY:-}\",\n" +
		"        \"GOOGLE_API_KEY\": \"${GOOGLE_API_KEY:-}\",\n" +
		"        \"GROQ_API_KEY\": \"${GROQ_API_KEY:-}\",\n" +
		"        \"MISTRAL_API_KEY\": \"${MISTRAL_API_KEY:-}\",\n" +
		"        \"OPENAI_API_KEY\": \"${OPENAI_API_KEY:-}\",\n" +
		"        \"PPLX_API_KEY\": \"${PPLX_API_KEY:-}\",\n" +
		"        \"TOGETHER_AI_API_KEY\": \"${TOGETHER_AI_API_KEY:-}\",\n" +
		"        \"XAI_API_KEY\": \"${XAI_API_KEY:-}\",\n" +
		"        \"ANTHROPIC_BASE_URL\": \"${ANTHROPIC_BASE_URL:-}\",\n" +
		"        \"AZURE_OPENAI_API_KEY\": \"${AZURE_OPENAI_API_KEY:-}\",\n" +
		"        \"GOOGLE_GEMINI_BASE_URL\": \"${GOOGLE_GEMINI_BASE_URL:-}\",\n" +
		"        \"LANGSMITH_WORKSPACE_ID\": \"${LANGSMITH_WORKSPACE_ID:-}\",\n" +
		"        \"LANGSMITH_API_KEY\": \"${LANGSMITH_API_KEY:-}\",\n" +
		"        \"LANGSMITH_ENDPOINT\": \"${LANGSMITH_ENDPOINT:-}\",\n" +
		"        \"LANGSMITH_GATEWAY_API_KEY\": \"${LANGSMITH_GATEWAY_API_KEY:-}\",\n" +
		"        \"LANGSMITH_SANDBOX_API_KEY\": \"${LANGSMITH_SANDBOX_API_KEY:-}\",\n" +
		"        \"LANGSMITH_TRACING\": \"${LANGSMITH_TRACING:-}\",\n" +
		"        \"OPENAI_BASE_URL\": \"${OPENAI_BASE_URL:-}\",\n" +
		"        \"OPENROUTER_API_KEY\": \"${OPENROUTER_API_KEY:-}\"" + extraEnv + "\n" +
		"      },\n" +
		"      \"include_logs\": [\n" +
		"        \"**/*\"\n" +
		"      ]\n" +
		"    }\n" +
		"  ],\n" +
		"  \"datasets\": [\n" +
		"    {\n" +
		"      \"path\": \"evals\"\n" +
		"    }\n" +
		"  ],\n" +
		"  \"verifier\": {\n" +
		"    \"include_logs\": [\n" +
		"      \"**/*\"\n" +
		"    ]\n" +
		"  }\n" +
		"}\n"
}

func evalTestJSONString(t *testing.T, value string) string {
	t.Helper()
	rendered, err := serdeJSONPretty(value)
	if err != nil {
		t.Fatal(err)
	}
	return rendered
}

func TestEvalInitWritesTheWorkspaceTheRustCLIWrites(t *testing.T) {
	root := evalTestProject(t)

	summary, executable, err := evalTestInit(t, root)
	if err != nil {
		t.Fatal(err)
	}

	want := EvalInitSummary{
		ProjectRoot:   root,
		Language:      TypeScript,
		DatasetDir:    filepath.Join(root, "evals"),
		JobConfigPath: filepath.Join(root, "evals", "harbor-job.json"),
	}
	if *summary != want {
		t.Errorf("summary = %+v, want %+v", *summary, want)
	}
	if got := compileTestRead(t, summary.JobConfigPath); got != evalTestJobConfig("") {
		t.Errorf("job config:\n%s\nwant:\n%s", got, evalTestJobConfig(""))
	}
	wantSettings := "{\n" +
		"  \"project_root\": " + evalTestJSONString(t, root) + ",\n" +
		"  \"mda_executable\": " + evalTestJSONString(t, executable) + ",\n" +
		"  \"install_channel\": \"npm\",\n" +
		"  \"bundled_runtime_path\": " + evalTestJSONString(t, filepath.Join(root, "node_modules", "managed-deepagents", "dist")) + ",\n" +
		"  \"runtime_version\": \"0.0.0-test\"\n" +
		"}\n"
	if got := compileTestRead(t, filepath.Join(root, ".mda", "evals", "runtime.json")); got != wantSettings {
		t.Errorf("runtime settings:\n%s\nwant:\n%s", got, wantSettings)
	}
	adapter := filepath.Join(root, ".mda", "evals", "harbor-adapter")
	for _, file := range harborAdapterFiles() {
		if got := compileTestRead(t, filepath.Join(adapter, filepath.FromSlash(file.rel))); got != file.contents {
			t.Errorf("%s is not the embedded file", file.rel)
		}
	}
	// Init compiles nothing.
	for _, name := range []string{"artifact", "artifacts", "jobs"} {
		if compileTestExists(filepath.Join(root, ".mda", "evals", name)) {
			t.Errorf("init wrote %s", name)
		}
	}
}

// The job config is the author's after the first init; everything generated
// is written again.
func TestEvalInitPreservesTheJobConfigAndRestoresGeneratedFiles(t *testing.T) {
	root := evalTestProject(t)
	summary, _, err := evalTestInit(t, root)
	if err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, root, "evals/harbor-job.json", "user-owned config\n")
	agent := filepath.Join(root, ".mda", "evals", "harbor-adapter", "mda_harbor", "agent.py")
	compileTestWrite(t, root, ".mda/evals/harbor-adapter/mda_harbor/agent.py", "# edited\n")
	compileTestWrite(t, root, ".mda/evals/runtime.json", "{}\n")

	if _, _, err := evalTestInit(t, root); err != nil {
		t.Fatal(err)
	}

	if got := compileTestRead(t, summary.JobConfigPath); got != "user-owned config\n" {
		t.Errorf("job config = %q", got)
	}
	if got := compileTestRead(t, agent); got != harborAdapterAgent {
		t.Error("the adapter was not restored")
	}
	if got := compileTestRead(t, filepath.Join(root, ".mda", "evals", "runtime.json")); !strings.Contains(got, `"install_channel": "npm"`) {
		t.Errorf("runtime settings = %q", got)
	}
}

// The job config names the project's `.env` keys for Harbor to read from the
// host, after the provider names, and holds none of their values.
func TestEvalInitTemplatesProjectEnvKeysWithoutTheirValues(t *testing.T) {
	root := evalTestProject(t)
	compileTestWrite(t, root, ".env", "ZED_TOKEN=sentinel-secret-value\nOPENAI_API_KEY=sk-sentinel\nEMPTY=\n"+
		"PYTHONPATH=/x\nHARBOR_X=1\nLANGCHAIN_API_KEY=old-sentinel\nCUSTOM_TOOL_TOKEN=another-sentinel\n")

	summary, _, err := evalTestInit(t, root)
	if err != nil {
		t.Fatal(err)
	}

	config := compileTestRead(t, summary.JobConfigPath)
	want := evalTestJobConfig(",\n        \"CUSTOM_TOOL_TOKEN\": \"${CUSTOM_TOOL_TOKEN:-}\",\n        \"ZED_TOKEN\": \"${ZED_TOKEN:-}\"")
	if config != want {
		t.Errorf("job config:\n%s\nwant:\n%s", config, want)
	}
	err = filepath.WalkDir(filepath.Join(root, ".mda"), func(path string, entry os.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		if contents := compileTestRead(t, path); strings.Contains(contents, "sentinel") {
			t.Errorf("%s holds a .env value", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(config, "sentinel") {
		t.Error("the job config holds a .env value")
	}
}

func TestEvalInitRejectsALegacyJobConfigBeforeWritingAnything(t *testing.T) {
	root := evalTestProject(t)
	legacy := `{"job_name":"mda-eval","agents":[{"kwargs":{"artifact_sha256":"abc"}}]}` + "\n"
	compileTestWrite(t, root, "evals/harbor-job.json", legacy)

	_, _, err := evalTestInit(t, root)

	path := filepath.Join(root, "evals", "harbor-job.json")
	want := path + " was generated by mda 0.5 or earlier and no longer works. " +
		"Delete it, move evals/tasks/* into evals/, then re-run `mda evals init`."
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
	if code := exitcode.For(err); code != exitcode.Input {
		t.Errorf("exit code = %d", code)
	}
	if compileTestExists(filepath.Join(root, ".mda")) {
		t.Error("init wrote .mda")
	}
	if got := compileTestRead(t, path); got != legacy {
		t.Errorf("job config = %q", got)
	}
}

// Only the exact legacy shape is refused: anything else in the file, JSON or
// not, is the author's.
func TestEvalInitLeavesOtherJobConfigsAlone(t *testing.T) {
	for name, contents := range map[string]string{
		"not json":          "user-owned config\n",
		"another job name":  `{"job_name":"mine","agents":[{"kwargs":{"artifact_sha256":"abc"}}]}`,
		"no digest kwarg":   `{"job_name":"mda-eval","agents":[{"kwargs":{}}]}`,
		"no agents":         `{"job_name":"mda-eval"}`,
		"not an object":     `[1, 2]`,
		"agents not a list": `{"job_name":"mda-eval","agents":"x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			root := evalTestProject(t)
			compileTestWrite(t, root, "evals/harbor-job.json", contents)
			summary, _, err := evalTestInit(t, root)
			if err != nil {
				t.Fatal(err)
			}
			if got := compileTestRead(t, summary.JobConfigPath); got != contents {
				t.Errorf("job config = %q", got)
			}
		})
	}
}

// Without a launcher the project's own language and installed runtime are
// recorded, so the Harbor job plugin can compile with them.
func TestEvalInitWithoutALauncherRecordsTheProjectsRuntime(t *testing.T) {
	root := evalTestProject(t)
	for _, name := range []string{InstallChannelEnv, BundledRuntimePathEnv, RuntimeVersionEnv} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	compileTestWrite(t, root, "node_modules/managed-deepagents/package.json", `{"name":"managed-deepagents","version":"1.2.3"}`)
	compileTestWrite(t, root, "node_modules/cli", "")

	if _, err := EvalInit(EvalInitOptions{Path: root, Executable: filepath.Join(root, "node_modules", "cli")}); err != nil {
		t.Fatal(err)
	}

	settings := compileTestRead(t, filepath.Join(root, ".mda", "evals", "runtime.json"))
	for _, want := range []string{
		`"install_channel": "npm"`,
		`"bundled_runtime_path": ` + evalTestJSONString(t, filepath.Join(root, "node_modules", "managed-deepagents", "dist")),
		`"runtime_version": "1.2.3"`,
	} {
		if !strings.Contains(settings, want) {
			t.Errorf("runtime settings lack %s:\n%s", want, settings)
		}
	}
}

func TestEvalInitNeedsAProject(t *testing.T) {
	root := t.TempDir()
	if _, err := EvalInit(EvalInitOptions{Path: root}); err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("init wrote %v", entries)
	}
}

func TestWorkspacePathsAreRelativePlainNames(t *testing.T) {
	root := t.TempDir()
	for relative, want := range map[string]string{
		"/abs":         "workspace path must be relative",
		"../outside":   "workspace path has an invalid component",
		".mda/../evil": "workspace path has an invalid component",
		"./evals":      "workspace path has an invalid component",
	} {
		if err := validateProjectDirectoryPath(root, relative); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err = %v, want %s", relative, err, want)
		}
		if _, err := ensureProjectDirectory(root, relative); err == nil {
			t.Errorf("%s was created", relative)
		}
	}
	compileTestWrite(t, root, "file", "x")
	if err := validateProjectDirectoryPath(root, "file/child"); err == nil || !strings.Contains(err.Error(), "workspace path is not a directory") {
		t.Errorf("err = %v", err)
	}
	created, err := ensureProjectDirectory(root, ".mda/evals/harbor-adapter")
	if err != nil || created != filepath.Join(root, ".mda", "evals", "harbor-adapter") || !compileTestIsDir(created) {
		t.Errorf("created %q, err %v", created, err)
	}
}

func TestGeneratedFilesMustBeRegularFiles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "runtime.json"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := writeGeneratedFile(filepath.Join(root, "runtime.json"), "{}\n")
	if err == nil || !strings.Contains(err.Error(), "generated file is not a regular file") {
		t.Fatalf("err = %v", err)
	}
}
