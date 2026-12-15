package mda

// Port of the init, Harbor and digest tests of crates/mda/src/eval/tests.rs.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func evalTestInitSummary(projectRoot string) *EvalInitSummary {
	return evalTestInitSummaryFor(projectRoot, Python)
}

func evalTestInitSummaryFor(projectRoot string, language Language) *EvalInitSummary {
	return &EvalInitSummary{
		ProjectRoot:   projectRoot,
		Language:      language,
		DatasetDir:    filepath.Join(projectRoot, "evals"),
		JobConfigPath: filepath.Join(projectRoot, "evals", "harbor-job.json"),
	}
}

func evalTestPrompt(t *testing.T, summary *EvalInitSummary) string {
	t.Helper()
	prompt, err := EvalCodingAgentPrompt(summary)
	if err != nil {
		t.Fatal(err)
	}
	return prompt
}

func evalTestContains(t *testing.T, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestEvalCodingAgentHandoffPromptContainsOnlySkillGuidance(t *testing.T) {
	want := "Create Harbor eval tasks under evals/ using the eval-engineering skill:\n" +
		"npx skills add langchain-ai/langchain-skills --skill eval-engineering --yes\n\n" +
		"If npx isn't installed, use the skill directly from:\n" +
		"https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/" +
		"eval-engineering/SKILL.md"
	if evalHandoffPrompt != want {
		t.Fatalf("prompt = %q", evalHandoffPrompt)
	}
}

func TestEvalCodingAgentPromptAsksForHarborTasks(t *testing.T) {
	summary := evalTestInitSummary(filepath.Join(t.TempDir(), "agent-project"))
	evalTestContains(t, evalTestPrompt(t, summary), "Create Harbor eval tasks under evals/")
}

func TestEvalCodingAgentPromptEndsWithTheHarborRunCommandAndANewline(t *testing.T) {
	summary := evalTestInitSummary(filepath.Join(t.TempDir(), "agent-project"))
	prompt := evalTestPrompt(t, summary)
	command, err := harborRunCommand(summary)
	if err != nil {
		t.Fatal(err)
	}

	evalTestContains(t, prompt, "To run these evals from the project root:\n")
	if !strings.HasSuffix(prompt, command+"\n") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
	if strings.Contains(prompt, "first task") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
}

func TestEvalCodingAgentPromptAsksATypeScriptProjectForTypeScriptVerifiers(t *testing.T) {
	summary := evalTestInitSummaryFor(filepath.Join(t.TempDir(), "agent-project"), TypeScript)

	prompt := evalTestPrompt(t, summary)

	evalTestContains(t, prompt,
		"This is a TypeScript agent.",
		"`evals/<task>/tests/*.test.ts`",
		"node --experimental-strip-types --test /tests/*.test.ts",
		"`environment/Dockerfile` on `node:24`",
		evalDocumentationURL(TypeScript),
	)
	if strings.Contains(prompt, "pytest") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
}

func TestEvalCodingAgentPromptAsksAPythonProjectForPythonVerifiers(t *testing.T) {
	summary := evalTestInitSummaryFor(filepath.Join(t.TempDir(), "agent-project"), Python)

	prompt := evalTestPrompt(t, summary)

	evalTestContains(t, prompt,
		"This is a Python agent.",
		"`evals/<task>/tests/test_*.py`",
		"python -m pytest /tests -q",
		"`environment/Dockerfile` on `python:3.12`",
		evalDocumentationURL(Python),
	)
	if strings.Contains(prompt, ".test.ts") {
		t.Errorf("unexpected prompt: %s", prompt)
	}
}

// The whole prompt, as the Rust CLI hands it to a coding agent.
func TestEvalCodingAgentPromptIsTheRustCLIsPrompt(t *testing.T) {
	summary := evalTestInitSummaryFor(filepath.Join(t.TempDir(), "agent-project"), Python)
	command, err := harborRunCommand(summary)
	if err != nil {
		t.Fatal(err)
	}
	want := evalHandoffPrompt + "\n\n" +
		"This is a Python agent. The skill's examples may be written in another language; " +
		"translate them to Python. Base each task's `environment/Dockerfile` on `python:3.12`, " +
		"and write each verifier as `evals/<task>/tests/test_*.py` using pytest, invoked from " +
		"`evals/<task>/tests/test.sh` with `python -m pytest /tests -q`.\n" +
		"Managed Deep Agents eval reference: https://docs.langchain.com/langsmith/python/managed-deep-agents-evals\n\n" +
		"To run these evals from the project root:\n" + command + "\n"
	if got := evalTestPrompt(t, summary); got != want {
		t.Errorf("prompt:\n%s\nwant:\n%s", got, want)
	}
}

func TestEvalDocumentationURLUsesPythonDocsForPythonProjects(t *testing.T) {
	if got := evalDocumentationURL(Python); got != "https://docs.langchain.com/langsmith/python/managed-deep-agents-evals" {
		t.Fatal(got)
	}
}

func TestEvalDocumentationURLUsesJavaScriptDocsForTypeScriptProjects(t *testing.T) {
	if got := evalDocumentationURL(TypeScript); got != "https://docs.langchain.com/langsmith/javascript/managed-deep-agents-evals" {
		t.Fatal(got)
	}
}

func evalTestStageAdapter(t *testing.T) string {
	t.Helper()
	adapter, err := stageHarborAdapter(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return adapter
}

func TestStageHarborAdapterWritesPackageFiles(t *testing.T) {
	root := t.TempDir()
	adapter, err := stageHarborAdapter(root)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(root, ".mda", "evals", "harbor-adapter"); adapter != want {
		t.Fatalf("adapter = %s, want %s", adapter, want)
	}
	for _, rel := range []string{
		"mda_harbor/__init__.py",
		"mda_harbor/agent.py",
		"mda_harbor/job_plugin.py",
		"mda_harbor/runners/node_runner.mjs",
		"mda_harbor/runners/python_runner.py",
	} {
		if !compileTestIsFile(filepath.Join(adapter, filepath.FromSlash(rel))) {
			t.Errorf("%s was not staged", rel)
		}
	}
	// Warm-snapshot helper was never wired into Harbor job generation.
	if compileTestExists(filepath.Join(adapter, "mda_harbor", "ensure_snapshot.py")) {
		t.Error("ensure_snapshot.py was staged")
	}
}

func TestStageHarborAdapterWritesLangsmithPlugin(t *testing.T) {
	adapter := evalTestStageAdapter(t)
	if !compileTestIsFile(filepath.Join(adapter, "mda_harbor", "langsmith_plugin.py")) {
		t.Fatal("langsmith_plugin.py was not staged")
	}
}

func TestHarborRunCommandMatchesDocumentedInvocation(t *testing.T) {
	summary := evalTestInitSummary("/tmp/research-agent")

	command, err := harborRunCommandForShell(summary, launchShellPosix)
	if err != nil {
		t.Fatal(err)
	}

	want := "HARBOR_LANGSMITH_DATASET=mda-research-agent-evals \\\n" +
		"PYTHONPATH=.mda/evals/harbor-adapter \\\n" +
		"uv run --python 3.12 --with 'harbor[langsmith]==0.21.0' harbor run \\\n" +
		"  --config evals/harbor-job.json --yes \\\n" +
		"  --plugin mda_harbor.job_plugin:MDAJobPlugin \\\n" +
		"  --plugin mda_harbor.langsmith_plugin:LangSmithPlugin"
	if command != want {
		t.Fatalf("command:\n%s\nwant:\n%s", command, want)
	}
}

func evalTestDotenvProject(t *testing.T) *EvalInitSummary {
	t.Helper()
	project := filepath.Join(t.TempDir(), "research-agent")
	compileTestWrite(t, project, ".env", "LANGSMITH_API_KEY=test-only\n")
	return evalTestInitSummary(project)
}

func TestHarborRunCommandLoadsProjectDotenvWhenPresent(t *testing.T) {
	command, err := harborRunCommandForShell(evalTestDotenvProject(t), launchShellPosix)
	if err != nil {
		t.Fatal(err)
	}
	evalTestContains(t, command, "uv run --env-file .env --python 3.12 --with 'harbor[langsmith]==0.21.0'")
	// The file is named, never read into the command.
	if strings.Contains(command, "test-only") {
		t.Errorf("unexpected command: %s", command)
	}
}

func TestHarborRunCommandLoadsProjectDotenvForPowerShell(t *testing.T) {
	command, err := harborRunCommandForShell(evalTestDotenvProject(t), launchShellPowerShell)
	if err != nil {
		t.Fatal(err)
	}
	evalTestContains(t, command, "uv run --env-file .env --python 3.12 --with 'harbor[langsmith]==0.21.0'")
}

func TestHarborRunCommandDoesNotUseHarborPrimaryKeyFlag(t *testing.T) {
	command, err := harborRunCommand(evalTestInitSummary("/tmp/research-agent"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(command, "--pk") {
		t.Errorf("unexpected command: %s", command)
	}
}

func TestHarborRunCommandPosixQuotesUnsafeProjectBasename(t *testing.T) {
	summary := evalTestInitSummary("/tmp/research;$(touch pwned)'agent")

	command, err := harborRunCommandForShell(summary, launchShellPosix)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(command, "\n")
	if want := `HARBOR_LANGSMITH_DATASET='mda-research;$(touch pwned)'\''agent-evals' \`; first != want {
		t.Fatalf("first line = %s, want %s", first, want)
	}
}

func TestHarborRunCommandRendersPowerShellLauncher(t *testing.T) {
	summary := evalTestInitSummary("C:/agents/research-agent")

	command, err := harborRunCommandForShell(summary, launchShellPowerShell)
	if err != nil {
		t.Fatal(err)
	}

	want := "$env:HARBOR_LANGSMITH_DATASET = 'mda-research-agent-evals'\n" +
		"$env:PYTHONPATH = '.mda/evals/harbor-adapter'\n" +
		"uv run --python 3.12 --with 'harbor[langsmith]==0.21.0' harbor run `\n" +
		"  --config evals/harbor-job.json --yes `\n" +
		"  --plugin mda_harbor.job_plugin:MDAJobPlugin `\n" +
		"  --plugin mda_harbor.langsmith_plugin:LangSmithPlugin"
	if command != want {
		t.Fatalf("command:\n%s\nwant:\n%s", command, want)
	}
}

func TestHarborRunCommandPowerShellQuotesProjectBasename(t *testing.T) {
	summary := evalTestInitSummary("C:/agents/research'agent")

	command, err := harborRunCommandForShell(summary, launchShellPowerShell)
	if err != nil {
		t.Fatal(err)
	}

	first, _, _ := strings.Cut(command, "\n")
	if want := "$env:HARBOR_LANGSMITH_DATASET = 'mda-research''agent-evals'"; first != want {
		t.Fatalf("first line = %s, want %s", first, want)
	}
}

func TestStagedHarborAdapterForwardsLangsmithParent(t *testing.T) {
	adapter := evalTestStageAdapter(t)
	source := compileTestRead(t, filepath.Join(adapter, "mda_harbor", "agent.py"))
	evalTestContains(t, source, "parent_env(self.context_id)")
}

func TestStagedPythonRunnerUsesLangsmithParent(t *testing.T) {
	adapter := evalTestStageAdapter(t)
	source := compileTestRead(t, filepath.Join(adapter, "mda_harbor", "runners", "python_runner.py"))
	evalTestContains(t, source, "tracing_context(parent=headers, enabled=True)")
}

func TestStagedNodeRunnerUsesLangsmithParent(t *testing.T) {
	adapter := evalTestStageAdapter(t)
	source := compileTestRead(t, filepath.Join(adapter, "mda_harbor", "runners", "node_runner.mjs"))
	evalTestContains(t, source, "RunTree.fromHeaders(headers, { tracingEnabled: true })")
}

func evalTestTemplate(templates *OrderedObject, name string) (string, bool) {
	return templates.str(name)
}

func TestProviderEnvTemplatesIncludeKnownProviderAPIKeys(t *testing.T) {
	templates := providerEnvTemplates(nil)
	if got, _ := evalTestTemplate(templates, "OPENAI_API_KEY"); got != "${OPENAI_API_KEY:-}" {
		t.Fatalf("OPENAI_API_KEY = %q", got)
	}
}

func TestProviderEnvTemplatesIncludesProjectEnvKeys(t *testing.T) {
	templates := providerEnvTemplates([]string{"ANTHROPIC_API_KEY", "LANGSMITH_GATEWAY_API_KEY"})
	if got, _ := evalTestTemplate(templates, "ANTHROPIC_API_KEY"); got != "${ANTHROPIC_API_KEY:-}" {
		t.Errorf("ANTHROPIC_API_KEY = %q", got)
	}
	if got, _ := evalTestTemplate(templates, "LANGSMITH_GATEWAY_API_KEY"); got != "${LANGSMITH_GATEWAY_API_KEY:-}" {
		t.Errorf("LANGSMITH_GATEWAY_API_KEY = %q", got)
	}
}

func TestProviderEnvTemplatesForwardsConnectorAndToolSecretsFromDotenv(t *testing.T) {
	// Container/runner wiring must not be overridable from `.env`.
	templates := providerEnvTemplates([]string{"HARBOR_SESSION_ID", "MCP_BEARER_TOKEN", "PYTHONPATH", "STRIPE_API_KEY"})
	if got, _ := evalTestTemplate(templates, "MCP_BEARER_TOKEN"); got != "${MCP_BEARER_TOKEN:-}" {
		t.Errorf("MCP_BEARER_TOKEN = %q", got)
	}
	if got, _ := evalTestTemplate(templates, "STRIPE_API_KEY"); got != "${STRIPE_API_KEY:-}" {
		t.Errorf("STRIPE_API_KEY = %q", got)
	}
	for _, name := range []string{"PYTHONPATH", "HARBOR_SESSION_ID"} {
		if _, ok := templates.Get(name); ok {
			t.Errorf("%s was templated", name)
		}
	}
}

func TestProviderEnvTemplatesDropsRetiredWorkspaceAndKeyNames(t *testing.T) {
	retired := []string{"LANGCHAIN_API_KEY", "LANGCHAIN_TENANT_ID", "LANGCHAIN_WORKSPACE_ID", "LANGSMITH_TENANT_ID"}
	templates := providerEnvTemplates(append(append([]string{}, retired...), "LANGSMITH_WORKSPACE_ID"))
	for _, name := range retired {
		if _, ok := templates.Get(name); ok {
			t.Errorf("%s must not reach trials", name)
		}
	}
	if got, _ := evalTestTemplate(templates, "LANGSMITH_WORKSPACE_ID"); got != "${LANGSMITH_WORKSPACE_ID:-}" {
		t.Errorf("LANGSMITH_WORKSPACE_ID = %q", got)
	}
}

func TestProviderEnvTemplatesSkipsKeysAShellCannotExport(t *testing.T) {
	// An env file accepts these; `export Key.Value=…` does not parse, which
	// would leave Harbor unable to resolve the template it was handed.
	unexportable := []string{"", "1LEADING_DIGIT", "Key.Value", "WITH SPACE", "WITH-DASH"}
	templates := providerEnvTemplates(append(append([]string{}, unexportable...), "_OK", "ok_KEY2"))
	for _, name := range unexportable {
		if _, ok := templates.Get(name); ok {
			t.Errorf("%q is not shell-exportable and must not be templated", name)
		}
	}
	for _, name := range []string{"_OK", "ok_KEY2"} {
		if _, ok := templates.Get(name); !ok {
			t.Errorf("%s was not templated", name)
		}
	}
}

func TestProviderEnvTemplatesAreIndependentOfHostValues(t *testing.T) {
	t.Setenv("OPENAI_BASE_URL", "")
	t.Setenv("LANGSMITH_GATEWAY_API_KEY", "")
	os.Unsetenv("OPENAI_BASE_URL")
	os.Unsetenv("LANGSMITH_GATEWAY_API_KEY")
	withoutHost := providerEnvTemplates(nil)
	if got, _ := evalTestTemplate(withoutHost, "OPENAI_BASE_URL"); got != "${OPENAI_BASE_URL:-}" {
		t.Errorf("OPENAI_BASE_URL = %q", got)
	}
	if got, _ := evalTestTemplate(withoutHost, "LANGSMITH_GATEWAY_API_KEY"); got != "${LANGSMITH_GATEWAY_API_KEY:-}" {
		t.Errorf("LANGSMITH_GATEWAY_API_KEY = %q", got)
	}

	t.Setenv("OPENAI_BASE_URL", "https://sentinel.invalid")
	t.Setenv("LANGSMITH_GATEWAY_API_KEY", "sentinel-secret")
	if withHost := providerEnvTemplates(nil); !reflect.DeepEqual(withHost, withoutHost) {
		t.Errorf("templates changed with the host environment: %v", withHost.Keys())
	}
}

func TestProviderEnvTemplatesNeverSerializeDotenvValues(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, ".env", "CUSTOM_TOOL_TOKEN=sentinel-secret-value\n")
	templates := providerEnvTemplates(projectEnvKeys(root))
	serialized, err := serdeJSONPretty(templates)
	if err != nil {
		t.Fatal(err)
	}

	if got, _ := evalTestTemplate(templates, "CUSTOM_TOOL_TOKEN"); got != "${CUSTOM_TOOL_TOKEN:-}" {
		t.Errorf("CUSTOM_TOOL_TOKEN = %q", got)
	}
	if strings.Contains(serialized, "sentinel-secret-value") {
		t.Errorf("a .env value was serialized:\n%s", serialized)
	}
}

func TestProjectEnvKeysReadsNonEmptyDotenvKeys(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, ".env", "OPENAI_API_KEY=sk-test\nEMPTY=\n# ANTHROPIC_API_KEY=skip\n")
	keys := projectEnvKeys(root)
	if !reflect.DeepEqual(keys, []string{"OPENAI_API_KEY"}) {
		t.Fatalf("keys = %v", keys)
	}
}

func evalTestDigestProject(root string, language Language) *Project {
	agent := "agent.ts"
	if language == Python {
		agent = "agent.py"
	}
	return &Project{Root: root, Language: language, AgentFile: agent, Files: []string{agent}}
}

func TestProjectDigestChangesWhenAgentChanges(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = 1;\n")
	project := evalTestDigestProject(root, TypeScript)
	inputs := projectDigestInputs{
		modelOverride:       someString("openai:gpt-5-mini"),
		runtimeSource:       filepath.Join(root, "node_modules", "managed-deepagents", "dist"),
		langgraphAPIVersion: "0.12.0rc9",
	}
	first, err := projectDigest(project, inputs)
	if err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, root, "agent.ts", "export const agent = 2;\n")
	second, err := projectDigest(project, inputs)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("the digest stayed %s", first)
	}
}

func TestProjectDigestIncludesThePythonDeploymentTarget(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "agent.py", "agent = 1\n")
	project := evalTestDigestProject(root, Python)
	inputs := projectDigestInputs{
		runtimeSource:       root,
		langgraphAPIVersion: "0.16.0.dev1",
		pythonVersion:       someString("3.11"),
	}
	first, err := projectDigest(project, inputs)
	if err != nil {
		t.Fatal(err)
	}
	inputs.pythonVersion = someString("3.14")
	second, err := projectDigest(project, inputs)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("the digest stayed %s", first)
	}
}

func TestLooksLikeProjectRootDetectsAgentEntry(t *testing.T) {
	root := t.TempDir()
	if looksLikeProjectRoot(root) {
		t.Fatal("an empty directory looks like a project")
	}
	compileTestWrite(t, root, "agent.py", "agent = 1\n")
	if !looksLikeProjectRoot(root) {
		t.Fatal("a directory with agent.py does not look like a project")
	}
}

// The embedded Harbor adapter is the Rust crate's, byte for byte. This holds
// them together while both CLIs live in the monorepo; outside it (the exported
// Go module) there is nothing to compare against.
func TestEmbeddedHarborAdapterMatchesTheRustCrate(t *testing.T) {
	rust := filepath.Join("..", "..", "..", "..", "managed-deepagents", "crates", "mda", "harbor")
	if _, err := os.Stat(rust); err != nil {
		t.Skip("the Rust mda crate is not in this checkout")
	}
	files := harborAdapterFiles()
	if len(files) != 6 {
		t.Fatalf("%d embedded files", len(files))
	}
	for _, file := range files {
		theirs, err := os.ReadFile(filepath.Join(rust, filepath.FromSlash(file.rel)))
		if err != nil {
			t.Fatal(err)
		}
		// A Windows checkout may convert line endings on either side.
		lf := func(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }
		if lf(file.contents) != lf(string(theirs)) {
			t.Errorf("%s differs from the Rust crate's copy", file.rel)
		}
		ours, err := os.ReadFile(filepath.Join("eval_harbor", filepath.FromSlash(file.rel)+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		if file.contents != string(ours) {
			t.Errorf("%s is not the file embedded from eval_harbor", file.rel)
		}
	}
	// Every file of the crate's adapter is embedded.
	count := 0
	err := filepath.WalkDir(rust, func(_ string, entry os.DirEntry, err error) error {
		if err == nil && entry.Type().IsRegular() {
			count++
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if count != len(files) {
		t.Errorf("the Rust crate has %d adapter files, %d are embedded", count, len(files))
	}
}
