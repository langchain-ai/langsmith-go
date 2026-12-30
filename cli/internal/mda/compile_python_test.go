package mda

// Ports the Python tests of the Rust CLI's crates/mda/src/compile/tests.rs,
// with the Python fixtures of crates/mda/src/compile/test_support.rs
// (`with_py_runtime` and its `_mock_runtime`). compile_test.go and
// compile_typescript_test.go hold the TypeScript cases and the fixtures both
// languages share. Nothing here installs a package or runs uv.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

const (
	compileTestPyAgentSource = "agent = define_deep_agent(name=\"agent\", model=\"openai:gpt-5\")\n"
	compileTestPyIdentity    = "from managed_deepagents import define_identity\n" +
		"identity = define_identity(auth=\"backend\")\n"
	compileTestPySlackChannel = "from managed_deepagents import channels\n" +
		"channel = channels.slack(name=\"Support Bot\")\n"
	// The generated entry's call for a locally built agent, split around the
	// keyword arguments a declaration adds.
	compileTestPyEntryCallHead = "await compile_managed_agent_async(_definition, config, context_root=_context_root, has_skills=_has_skills, "
	compileTestPyEntryCallTail = "async_subagent_graphs=_async_subagent_graphs, runtime=runtime)"
)

// compileTestPyProjectToml is a pyproject.toml named `example` with the given
// `dependencies` array body.
func compileTestPyProjectToml(dependencies string) string {
	return "[project]\nname = \"example\"\nversion = \"0.0.0\"\ndependencies = [" + dependencies + "]\n"
}

// compileTestPySetupRuntime is `setup_mock_py_runtime`.
func compileTestPySetupRuntime(t *testing.T, root string) {
	t.Helper()
	t.Setenv(LanggraphAPIVersionEnv, "")
	compileTestWrite(t, root, "_mock_runtime/__init__.py", "# mock\n")
	compileTestWrite(t, root, "_mock_runtime/runtime.py", "# mock runtime\n")
	compileTestWrite(t, root, "_mock_runtime/_connectors.py", "# mock connectors\n")
	compileTestWrite(t, root, "_mock_runtime/schedules.py", "# mock schedules\n")
}

// compileTestPyRoot is a temporary project root holding the mock Python
// runtime. Reading a Python project runs python3, so the test is skipped
// without it.
func compileTestPyRoot(t *testing.T) string {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
	root := t.TempDir()
	compileTestPySetupRuntime(t, root)
	return root
}

// compileTestPyAgentRoot is compileTestPyRoot with the default agent.py.
func compileTestPyAgentRoot(t *testing.T) string {
	t.Helper()
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", compileTestPyAgentSource)
	return root
}

// compileTestPyProject is a Python project whose agent file is agent.py.
func compileTestPyProject(root string, files ...string) *Project {
	native := make([]string, len(files))
	for index, file := range files {
		native[index] = filepath.FromSlash(file)
	}
	return &Project{Root: root, Language: Python, AgentFile: "agent.py", Files: native}
}

func compileTestPyRuntime(project *Project) Runtime {
	return Runtime{Source: filepath.Join(project.Root, "_mock_runtime"), Version: "0.0.0-test"}
}

func compileTestPyCompile(project *Project, outDir string) (*CompileSummary, error) {
	return Compile(context.Background(), project, outDir, compileTestPyRuntime(project), compileTestOptions())
}

func compileTestPyRefresh(project *Project, outDir string) (*CompileSummary, error) {
	return CompileDev(context.Background(), project, outDir, compileTestPyRuntime(project), CompileRefresh, false, compileTestOptions())
}

func compileTestPyDeploy(project *Project, outDir string, deploy DeployContext) (*CompileSummary, error) {
	return CompileForDeploy(context.Background(), project, outDir, deploy, compileTestPyRuntime(project), compileTestOptions())
}

func compileTestPyEval(project *Project, outDir, modelOverride string) (*CompileSummary, error) {
	apiVersion, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return nil, err
	}
	return CompileForEval(context.Background(), project, outDir, compileTestPyRuntime(project), apiVersion, modelOverride, compileTestOptions())
}

// compileTestPyBuild compiles a project that must build and returns the
// summary.
func compileTestPyBuild(t *testing.T, project *Project, outDir string) *CompileSummary {
	t.Helper()
	summary, err := compileTestPyCompile(project, outDir)
	return compileTestOK(t, summary, err)
}

// compileTestPyBuildError compiles a project that must not build and returns
// the error.
func compileTestPyBuildError(t *testing.T, project *Project, outDir string) string {
	t.Helper()
	summary, err := compileTestPyCompile(project, outDir)
	return compileTestFail(t, summary, err)
}

// compileTestPyAgentError compiles a project of one agent.py and returns the
// error.
func compileTestPyAgentError(t *testing.T, source string) string {
	t.Helper()
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", source)
	return compileTestPyBuildError(t, compileTestPyProject(root, "agent.py"), filepath.Join(root, "build"))
}

func compileTestWantCount(t *testing.T, text, needle string, want int) {
	t.Helper()
	if got := strings.Count(text, needle); got != want {
		t.Errorf("%q occurs %d times, want %d, in:\n%s", needle, got, want, text)
	}
}

func compileTestWantFile(t *testing.T, path string) {
	t.Helper()
	if !compileTestExists(path) {
		t.Errorf("%s is missing", path)
	}
}

// End-to-end Python compilation.

// The Python cases of `compile_rejects_managed_settings_before_replacing_build_output`.
func TestCompileRejectsManagedSettingsBeforeReplacingBuildOutputPython(t *testing.T) {
	cases := [][2]string{
		{"backend", "Configure the sandbox in sandbox/."},
		{"store", "MDA provides the store automatically."},
		{"checkpointer", "MDA provides the checkpointer automatically."},
		{"instructions", "Use a factory entrypoint to select instructions per run; static agents use instructions.md."},
		{"mcp", "Use a factory entrypoint to select MCP servers per run; static agents use tools/mcp.py."},
		{"memory", "Use a factory entrypoint to select memory per run; static agents use memory.py."},
		{"sandbox", "Use a factory entrypoint to select a sandbox per run; static agents use sandbox/__init__.py."},
		{"system_prompt", "Use a factory entrypoint with `instructions` for per-run prompts; static agents use instructions.md."},
		{"state_schema", "Custom state schemas are not supported in Python."},
	}
	for _, testCase := range cases {
		key, hint := testCase[0], testCase[1]
		root := compileTestPyRoot(t)
		compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name='research', "+key+"=None)\n")
		compileTestWrite(t, root, ".mda/build/previous.txt", "keep this build")
		compileTestWrite(t, root, ".mda/build/"+buildMarker, "")
		project := compileTestPyProject(root, "agent.py")

		message := compileTestPyBuildError(t, project, filepath.Join(root, ".mda/build"))

		if want := "agent.py: Remove `" + key + "` from define_deep_agent(...). " + hint; message != want {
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

// The Python case of `compile_builds_plain_factories_without_running_authored_code`.
func TestCompileBuildsPlainFactoriesWithoutRunningAuthoredCodePython(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py",
		"async def agent(runtime):\n    mark_factory_called()\n    return define_deep_agent(name='plain')\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, ".mda/build")

	summary := compileTestPyBuild(t, project, outDir)

	if summary.AssistantID != "plain" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry, "compile_managed_agent_async(_definition, config,", "runtime=runtime)")
	compileTestWantNot(t, entry, "assert_static_agent_definition")
}

func TestCompileBuildsPythonFactoryEntryWithoutRunningFactory(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "def build_agent(_ctx):\n"+
		"    mark_factory_called()\n"+
		"    return define_deep_agent(name=\"support\")\n"+
		"\n"+
		"agent = build_agent\n")
	compileTestWrite(t, root, "pyproject.toml", "[project]\n"+
		"name = \"dynamic-example\"\n"+
		"version = \"0.0.0\"\n"+
		"dependencies = [\n"+
		"    \"langchain-openai==1.4.2\",\n"+
		"    \"langchain-anthropic==1.5.4\",\n"+
		"]\n")
	compileTestWrite(t, root, "tools/mcp.py", "from managed_deepagents import define_mcp\n"+
		"mcp = define_mcp(servers={\n"+
		"    \"docs\": {\"transport\": \"http\", \"url\": \"https://docs.example.com/mcp\"}\n"+
		"})\n")
	compileTestWrite(t, root, "memory.py", "from managed_deepagents import MemoryLayer, define_memory\n"+
		"memory = define_memory(agent=MemoryLayer())\n")
	compileTestWrite(t, root, "skills/team-playbook/SKILL.md", "# Team playbook\n")
	project := compileTestPyProject(root, "agent.py", "memory.py", "pyproject.toml", "skills/team-playbook/SKILL.md", "tools/mcp.py")
	outDir := filepath.Join(root, ".mda/build")

	summary := compileTestPyBuild(t, project, outDir)

	if summary.AssistantID != "support" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	if !reflect.DeepEqual(summary.Connectors, []string{filepath.FromSlash("tools/mcp.py")}) {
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
		"support":                  "./_mda_entry.py:agent",
		"support--general-purpose": "./_mda_entry.py:agent__general_purpose",
	}, "graphs")
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWantNot(t, entry, "assert_static_agent_definition")
	compileTestWant(t, entry, "_connectors", "_memory")
	pyproject := compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
	compileTestWantCount(t, pyproject, "langchain-openai==1.4.2", 1)
	compileTestWantCount(t, pyproject, "langchain-anthropic==1.5.4", 1)
}

func TestCompileUsesStaticNameFromPythonFactory(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "def build_agent(ctx):\n"+
		"    return define_deep_agent(name=\"Support_Assistant\", model=select_model(ctx))\n"+
		"\n"+
		"agent = build_agent\n")
	compileTestWrite(t, root, "pyproject.toml",
		"[project]\nname = \"dynamic-example\"\nversion = \"0.0.0\"\ndependencies = []\n")
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	outDir := filepath.Join(root, ".mda/build")

	summary := compileTestPyBuild(t, project, outDir)

	if summary.AssistantID != "support-assistant" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, "./_mda_entry.py:agent", "graphs", "support-assistant")
	if compileTestHas(langgraph, "graphs", "agent") {
		t.Error("graphs.agent is present")
	}
}

// compileTestPyLockProject is a project with an author's uv.lock.
func compileTestPyLockProject(t *testing.T) *Project {
	t.Helper()
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"managed-deepagents>=0.1.2\""))
	compileTestWrite(t, root, "uv.lock", "version = 1\n# author lock\n")
	return compileTestPyProject(root, "agent.py", "pyproject.toml", "uv.lock")
}

func compileTestPyRefreshOK(t *testing.T, project *Project, outDir string) {
	t.Helper()
	summary, err := compileTestPyRefresh(project, outDir)
	compileTestOK(t, summary, err)
}

func TestCompileRefreshKeepsTheSyncedPythonLockfile(t *testing.T) {
	project := compileTestPyLockProject(t)
	outDir := filepath.Join(project.Root, "build")
	lock := filepath.Join(outDir, "uv.lock")
	compileTestPyBuild(t, project, outDir)
	// A full build seeds the build lock from the author's lock.
	if got := compileTestRead(t, lock); got != "version = 1\n# author lock\n" {
		t.Errorf("uv.lock = %q", got)
	}

	// `mda dev` runs `uv sync` in the build, which rewrites the lock to cover
	// the injected managed stack. Refresh must not copy the author's lock back
	// over it, or every source edit re-syncs `.venv` and bounces the worker.
	compileTestWrite(t, outDir, "uv.lock", "version = 1\n# synced lock\n")
	compileTestPyRefreshOK(t, project, outDir)
	if got := compileTestRead(t, lock); got != "version = 1\n# synced lock\n" {
		t.Errorf("uv.lock after refresh = %q", got)
	}

	// Upgrading over a build that predates the lock-input marker must not
	// recopy the author's lock either — that would dirty the deps stamp once.
	if err := os.Remove(filepath.Join(outDir, ".mda-lock-input")); err != nil {
		t.Fatal(err)
	}
	compileTestPyRefreshOK(t, project, outDir)
	if got := compileTestRead(t, lock); got != "version = 1\n# synced lock\n" {
		t.Errorf("uv.lock after a refresh without the marker = %q", got)
	}
}

func TestCompileRefreshCopiesPythonLockfileWhenTheAuthorEditsIt(t *testing.T) {
	project := compileTestPyLockProject(t)
	outDir := filepath.Join(project.Root, "build")
	compileTestPyBuild(t, project, outDir)
	compileTestWrite(t, outDir, "uv.lock", "version = 1\n# synced lock\n")

	compileTestWrite(t, project.Root, "uv.lock", "version = 1\n# author lock v2\n")
	compileTestPyRefreshOK(t, project, outDir)

	if got := compileTestRead(t, filepath.Join(outDir, "uv.lock")); got != "version = 1\n# author lock v2\n" {
		t.Errorf("uv.lock = %q", got)
	}
}

func TestCompileGeneratesAPythonEntry(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	summary := compileTestPyBuild(t, project, outDir)

	if summary.AssistantID != "agent" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	if got := compileTestRead(t, filepath.Join(outDir, "agent.py")); got != compileTestPyAgentSource {
		t.Errorf("agent.py = %q", got)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry,
		"from managed_deepagents.runtime import compile_managed_agent_async",
		"from agent import agent as _definition",
		"async def agent(config, runtime: ServerRuntime):",
		"from langgraph_sdk.runtime import ServerRuntime",
		"runtime=runtime",
	)
	compileTestWantNot(t, entry, "run_context=execution.context")
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "3.14", "python_version")
	compileTestJSONEq(t, manifest, LanggraphAPIVersion+"-py3.14", "_INTERNAL_docker_tag")
	compileTestJSONEq(t, manifest, "./_mda_entry.py:agent", "graphs", "agent")
}

// Async subagent graphs.

func TestCompileBuildsAGraphPerAsyncSubagent(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"lead\", subagents=[\n"+
		"    {\"name\": \"researcher\", \"description\": \"d\", \"async\": True},\n"+
		"    {\"name\": \"helper\", \"description\": \"d\"},\n"+
		"])\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, map[string]any{
		"lead":                  "./_mda_entry.py:agent",
		"lead--researcher":      "./_mda_entry.py:agent__researcher",
		"lead--general-purpose": "./_mda_entry.py:agent__general_purpose",
	}, "graphs")
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		"_async_subagent_graphs = {\"researcher\": \"lead--researcher\", \"general-purpose\": \"lead--general-purpose\"}",
		"async_subagent_graphs=_async_subagent_graphs",
		"@asynccontextmanager\nasync def agent__researcher(config, runtime: ServerRuntime):\n    async with parent_run(config):",
		"async_subagent=\"researcher\")",
	)
}

func TestEvalBuildsNoAsyncGeneralPurposeSubagent(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"lead\")\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestPyEval(project, outDir, "")
	compileTestOK(t, summary, err)

	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.py")),
		"general_purpose", "async_subagent_graphs")
}

func TestEvalBuildsAsyncSubagentGraphsAsServedEntries(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py",
		"agent = define_deep_agent(name=\"lead\", subagents=[{\"name\": \"r\", \"description\": \"d\", \"async\": True}])\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestPyEval(project, outDir, "")
	compileTestOK(t, summary, err)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.py"))
	compileTestWantNot(t, entry, "ServerRuntime")
	compileTestWant(t, entry,
		"model_override=_model_override, app_dir=_app_dir, async_subagent_graphs=_async_subagent_graphs)\n",
		"async def agent__r(config):\n    async with parent_run(config):\n",
	)
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, "./_mda_eval_entry.py:agent__general_purpose", "graphs", "lead--general-purpose")
}

func TestCompileWarnsAboutSubagentsItCannotRead(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"lead\", subagents=[make_subagent()])\n")
	project := compileTestPyProject(root, "agent.py")

	summary := compileTestPyBuild(t, project, filepath.Join(root, "build"))

	if !compileTestAnyWarning(summary, func(warning string) bool { return strings.Contains(warning, "1 subagent entry") }) {
		t.Errorf("warnings = %q", summary.Warnings)
	}
}

func compileTestAnyWarning(summary *CompileSummary, match func(string) bool) bool {
	for _, warning := range summary.Warnings {
		if match(warning) {
			return true
		}
	}
	return false
}

// Python version configuration and agent names.

func TestCompileAppliesPythonVersionConfiguration(t *testing.T) {
	cases := []struct {
		requirement string
		target      string
		expected    string
		warns       bool
	}{
		{">=3.11", "", "3.14", false},
		{">=3.11,<3.14", "", "3.13", false},
		{">=3.13.2,<3.14", "", "3.13", true},
		{">=3.11", "[tool.mda]\npython-version = \"3.12\"\n", "3.12", false},
		{">=3.9,<3.11", "", "", false},
	}
	for _, testCase := range cases {
		label := testCase.requirement + ", " + testCase.target
		root := compileTestPyAgentRoot(t)
		requiresPython := fmt.Sprintf("requires-python = %q", testCase.requirement)
		compileTestWrite(t, root, "pyproject.toml",
			"[project]\nname = \"agent\"\nversion = \"0.0.0\"\n"+requiresPython+"\n"+testCase.target)
		project := compileTestPyProject(root, "agent.py", "pyproject.toml")
		outDir := filepath.Join(root, "build")

		summary, err := compileTestPyCompile(project, outDir)
		if testCase.expected == "" {
			compileTestWant(t, compileTestFail(t, summary, err), "allows no Python")
			continue
		}
		summary = compileTestOK(t, summary, err)

		warns := compileTestAnyWarning(summary, func(warning string) bool { return strings.HasPrefix(warning, "requires-python ") })
		if warns != testCase.warns {
			t.Errorf("%s: requires-python warning = %v, want %v (%q)", label, warns, testCase.warns, summary.Warnings)
		}
		manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
		compileTestJSONEq(t, manifest, testCase.expected, "python_version")
		compileTestJSONEq(t, manifest, LanggraphAPIVersion+"-py"+testCase.expected, "_INTERNAL_docker_tag")
		compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "pyproject.toml")), requiresPython)
	}
}

func TestCompileNormalizesStaticPythonNameAsAssistantId(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"Research_Assistant\", model=\"openai:gpt-5\")\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	summary := compileTestPyBuild(t, project, outDir)

	if summary.AssistantID != "research-assistant" {
		t.Errorf("AssistantID = %q", summary.AssistantID)
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_entry.py:agent", "graphs", "research-assistant")
	if compileTestHas(manifest, "graphs", "agent") {
		t.Error("graphs.agent is present")
	}
}

func TestCompileRejectsMissingPythonAgentName(t *testing.T) {
	message := compileTestPyAgentError(t, "agent = define_deep_agent(model=\"openai:gpt-5\")\n")
	// Python guidance must not be written in TypeScript.
	compileTestWant(t, message, "agent `name` is required", "name=\"research-assistant\"", "define_deep_agent(...)")
}

func TestCompileRejectsDynamicPythonAgentName(t *testing.T) {
	message := compileTestPyAgentError(t, "import os\n"+
		"agent = define_deep_agent(name=os.environ[\"AGENT_NAME\"])\n")
	compileTestWant(t, message, "must be a static string literal", "name=\"research-assistant\"")
}

func TestCompileRejectsNonliteralPythonFactoryAgentName(t *testing.T) {
	message := compileTestPyAgentError(t, "NAME = \"support\"\n"+
		"def build_agent(_ctx):\n"+
		"    return define_deep_agent(name=NAME)\n"+
		"\n"+
		"agent = build_agent\n")
	compileTestWant(t, message, "must be a static string literal")
}

// Managed schedules materialized as crons.

func TestCompileMaterializesPythonSchedulesAsCrons(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "schedules/nightly.py", "from managed_deepagents import define_schedule\n"+
		"schedule = define_schedule(\n"+
		"    cron=\"30 2 * * *\",\n"+
		"    input={\"messages\": [{\"role\": \"user\", \"content\": \"Sweep stale tickets.\"}]},\n"+
		"    thread={\"mode\": \"persistent\", \"id\": \"5f2b8a3e-9c41-4d7a-8e0b-6a1d2c3f4e5a\"},\n"+
		")\n")
	project := compileTestPyProject(root, "agent.py", "schedules/nightly.py")
	outDir := filepath.Join(root, "build")

	compileTestWant(t, compileTestPyBuildError(t, project, outDir), "schedules require a root identity")

	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	project.Files = append(project.Files, "identity.py")
	summary := compileTestPyBuild(t, project, outDir)

	if compileTestHas(compileTestJSON(t, filepath.Join(outDir, "langgraph.json")), "crons") {
		t.Error("langgraph.json has crons")
	}
	cron := compileTestCron(t, summary, "nightly")
	compileTestJSONEq(t, cron, "agent", "graph")
	compileTestJSONEq(t, cron, "30 2 * * *", "schedule")
	compileTestJSONEq(t, cron, "5f2b8a3e-9c41-4d7a-8e0b-6a1d2c3f4e5a", "thread_id")
	if compileTestHas(cron, "on_run_completed") {
		t.Error("the cron has on_run_completed")
	}
	compileTestJSONEq(t, cron, "Sweep stale tickets.", "input", "messages", 0, "content")
}

func TestCompilePreservesPythonScheduleDeliverTo(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "schedules/monday_greeting.py", "from managed_deepagents import define_schedule\n"+
		"schedule = define_schedule(\n"+
		"    cron=\"0 9 * * 1\",\n"+
		"    timezone=\"America/Los_Angeles\",\n"+
		"    prompt=\"Say hello\",\n"+
		"    deliver_to={\n"+
		"        \"channel\": \"slack\",\n"+
		"        \"to\": {\"type\": \"provider_conversation\", \"conversation_id\": \"C0123456789\"},\n"+
		"        \"auto_post\": True,\n"+
		"    },\n"+
		"    context={\"team\": \"eng\", \"limit\": 3},\n"+
		")\n")
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	project := compileTestPyProject(root, "identity.py", "agent.py", "schedules/monday_greeting.py")

	summary := compileTestPyBuild(t, project, filepath.Join(root, "build"))

	cron := compileTestCron(t, summary, "monday_greeting")
	if compileTestHas(cron, "config") {
		t.Error("the cron has a config")
	}
	compileTestJSONEq(t, cron, map[string]any{
		"mda_schedule": map[string]any{
			"name": "monday_greeting",
			"deliver_to": map[string]any{
				"channel": "slack",
				"to": map[string]any{
					"type":            "provider_conversation",
					"conversation_id": "C0123456789",
				},
				"auto_post": true,
			},
		},
		"team":  "eng",
		"limit": float64(3),
	}, "context")
}

// Context Hub wiring (local build/dev and deploy).

func TestCompileWiresLocalContextHubForPython(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "instructions.md", "Be helpful.\n")
	project := compileTestPyProject(root, "agent.py", "instructions.md")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	hub := filepath.Join(root, ".mda", "__contexthub__")
	if got := compileTestRead(t, filepath.Join(hub, "instructions.md")); got != "Be helpful.\n" {
		t.Errorf("instructions.md = %q", got)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry,
		"_context_root = ",
		"_has_skills = False",
		compileTestPyEntryCallHead+compileTestPyEntryCallTail,
	)
	compileTestWantNot(t, entry, "_system_prompt")
}

func TestCompileForDeployWiresContextHubMetadataForPython(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "instructions.md", "Do not embed me.\n")
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"managed-deepagents>=0.1.2\""))
	project := compileTestPyProject(root, "agent.py", "instructions.md", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry,
		"_context_repo = \"my-agent\"",
		"_has_skills = False",
		"await compile_managed_agent_async(_definition, config, context_repo=_context_repo, has_skills=_has_skills, "+compileTestPyEntryCallTail,
	)
	// Commit pinning is not wired in the runtime yet — do not emit it.
	compileTestWantNot(t, entry, "_context_commit", "context_commit", "Do not embed me")
	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "pyproject.toml")),
		"langgraph-cli[inmem]", "langgraph-api", "managed-deepagents")
	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, []any{".", "./__runtime__"}, "dependencies")
}

// Sandbox declaration (setup.sh is bake-only; not embedded in the runtime
// entry).

func TestCompileWiresPythonSandboxWithoutSetupScript(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "sandbox/__init__.py", "from managed_deepagents import define_sandbox\n"+
		"sandbox = define_sandbox(default_timeout=600)\n")
	compileTestWrite(t, root, "sandbox/setup.sh", "#!/usr/bin/env bash\necho hi\n")
	project := compileTestPyProject(root, "agent.py", "sandbox/__init__.py", "sandbox/setup.sh")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry,
		"from sandbox import sandbox as _sandbox",
		compileTestPyEntryCallHead+"sandbox=_sandbox, sandbox_setup=True, "+compileTestPyEntryCallTail,
		"from managed_deepagents.runtime import compile_managed_agent_async",
	)
	compileTestWantNot(t, entry, "_setup_script", "setup_script=")

	// The managed HTTP app serves the images the agent keeps in its sandbox,
	// with no identity, channels or connectors declared.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_http.py")), "app = build_managed_http_app()")
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_http.py:app", "http", "app")
	if compileTestHas(manifest, "auth") {
		t.Error("the manifest has auth")
	}
	if compileTestHas(manifest, "http", "middleware_order") {
		t.Error("the manifest has http.middleware_order")
	}
}

func TestCompileMarksPythonFactorySandboxSetup(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "def agent(runtime):\n    return define_deep_agent(name=\"agent\")\n")
	compileTestWrite(t, root, "sandbox/__init__.py", "sandbox = define_sandbox(docker_image=\"python:3.12-slim\")\n")
	compileTestWrite(t, root, "sandbox/setup.sh", "#!/usr/bin/env bash\necho ready\n")
	project := compileTestPyProject(root, "agent.py", "sandbox/__init__.py", "sandbox/setup.sh")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		compileTestPyEntryCallHead+"sandbox=_sandbox, sandbox_setup=True, "+compileTestPyEntryCallTail)
}

// Connector discovery and the generated aggregator.

const compileTestPyMcp = "from managed_deepagents import define_mcp\n" +
	"%s = define_mcp(servers={\"docs\": {\"transport\": \"http\", \"url\": \"https://docs.example.com/mcp\"}})\n"

// compileTestWantRuntimeConnectors asserts the vendored runtime carries its
// connectors module, as a package or a single file.
func compileTestWantRuntimeConnectors(t *testing.T, outDir string) {
	t.Helper()
	if !compileTestExists(filepath.Join(outDir, "__runtime__/managed_deepagents/_connectors/__init__.py")) &&
		!compileTestExists(filepath.Join(outDir, "__runtime__/managed_deepagents/_connectors.py")) {
		t.Error("the vendored runtime has no _connectors module")
	}
}

func TestCompileWiresToolsPythonMcp(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "tools/mcp.py", fmt.Sprintf(compileTestPyMcp, "mcp"))
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "tools/mcp.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		"from _mda_connectors import connectors as _connectors",
		compileTestPyEntryCallHead+"connectors=_connectors, "+compileTestPyEntryCallTail,
	)
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_connectors.py")),
		"from managed_deepagents.runtime import collect_connectors, collect_subagent_connectors",
		"subagent_connectors = [*collect_subagent_connectors(_connector0)]",
		"import tools.mcp as _connector0",
		"(\"tools/mcp.py\", SimpleNamespace(connector=_connector0.mcp))",
	)
	compileTestWantFile(t, filepath.Join(outDir, "tools/mcp.py"))

	pyproject := compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
	// `mcp` uses the native SDK 2 baseline.
	compileTestWant(t, pyproject, "fastmcp>=4.0.10,<5", "langchain[mcp]>=1.4.6,<2", "mcp>=2.2.0,<3")
	compileTestWantNot(t, pyproject, "langchain-mcp-adapters")
	compileTestWantRuntimeConnectors(t, outDir)
}

func TestCompileRejectsAPythonModuleUnderTheRemovedConnectorsLayout(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "connectors/mcp.py", fmt.Sprintf(compileTestPyMcp, "connector"))
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "connectors/mcp.py", "pyproject.toml")

	compileTestWant(t, compileTestPyBuildError(t, project, filepath.Join(root, "build")),
		filepath.FromSlash("connectors/mcp.py")+" uses the removed `connectors/` MCP layout", "tools/mcp.py")
}

// Ingress channels (Slack `on:`), aggregators, and the managed HTTP app.

func TestCompileSkipsPythonIngressChannelHelpers(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root, "channels/slack.py", compileTestPySlackChannel)
	compileTestWrite(t, root, "channels/test_slack.py", "raise RuntimeError(\n"+
		"    \"channels/test_slack.py must not be imported at managed runtime startup\"\n"+
		")\n")
	compileTestWrite(t, root, "channels/helper.py", "SHARED_ON = [\"app_mention\"]\n")
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root,
		"agent.py", "identity.py", "channels/helper.py", "channels/slack.py", "channels/test_slack.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	summary := compileTestPyBuild(t, project, outDir)

	if !reflect.DeepEqual(summary.Channels, []string{filepath.FromSlash("channels/slack.py")}) {
		t.Errorf("Channels = %v", summary.Channels)
	}
	channels := compileTestRead(t, filepath.Join(outDir, "_mda_channels.py"))
	compileTestWant(t, channels, "import channels.slack")
	compileTestWantNot(t, channels, "test_slack", "helper")
	compileTestWantFile(t, filepath.Join(outDir, "channels/test_slack.py"))
	compileTestWantFile(t, filepath.Join(outDir, "channels/helper.py"))
}

func TestCompileRequiresIdentityForPythonIngressChannel(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "channels/slack.py", compileTestPySlackChannel)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml(""))
	project := compileTestPyProject(root, "agent.py", "channels/slack.py", "pyproject.toml")

	compileTestWant(t, compileTestPyBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"require a root identity")
}

func TestCompileRequiresIdentityForPythonGithubChannel(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "channels/github.py", "from managed_deepagents import channels\n"+
		"channel = channels.github(on_event={})\n")
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml(""))
	project := compileTestPyProject(root, "agent.py", "channels/github.py", "pyproject.toml")

	compileTestWant(t, compileTestPyBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"require a root identity")
}

func TestCompileWiresPythonHttpAppToLiveChannels(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root, "channels/slack.py", compileTestPySlackChannel)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "identity.py", "channels/slack.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_channels.py")),
		"channels = collect_channels([", "import channels.slack")

	auth := compileTestRead(t, filepath.Join(outDir, "_mda_auth.py"))
	// Auth must load declared channel providers.
	compileTestWant(t, auth, "import _mda_channels")
	compileTestWantNot(t, auth, "_mda_http")

	http := compileTestRead(t, filepath.Join(outDir, "_mda_http.py"))
	compileTestWant(t, http, "channels=_channels, root=str(_Path(__file__).resolve().parent)")
	// The HTTP module must not wire connectors when none are declared.
	compileTestWantNot(t, http, "_mda_connectors")
}

// Identity wiring and the generated auth module.

func TestCompileWiresPythonIdentity(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "identity.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		"from identity import identity as _identity",
		compileTestPyEntryCallHead+"identity=_identity, "+compileTestPyEntryCallTail,
	)
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_auth.py")),
		"from managed_deepagents.runtime import build_managed_auth",
		"from identity import identity as _identity",
		"auth = build_managed_auth(_identity)",
	)
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_http.py")),
		"from managed_deepagents.runtime import build_managed_http_app",
		"from identity import identity as _identity",
		"app = build_managed_http_app(identity=_identity)",
	)
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_auth.py:auth", "auth", "path")
	compileTestJSONEq(t, manifest, "./_mda_http.py:app", "http", "app")
	compileTestJSONEq(t, manifest, "middleware_first", "http", "middleware_order")
}

// Vendoring the managed runtime into the build.

func TestCompileVendorsPythonRuntimeIntoBuild(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	// The vendored runtime declares pydantic for Host/emit installs.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "__runtime__/pyproject.toml")), "pydantic")
	compileTestWantFile(t, filepath.Join(outDir, "__runtime__/managed_deepagents/__init__.py"))
	compileTestWantFile(t, filepath.Join(outDir, "__runtime__/managed_deepagents/runtime.py"))
	compileTestWantRuntimeConnectors(t, outDir)
}

// Managed dependencies, lockfiles, and Python packaging.

func TestCompileMakesPythonBuildDepsOnlyInstallable(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "tools/query_db.py", "def query_db():\n    pass\n")
	compileTestWrite(t, root, "middleware/audit.py", "def audit():\n    pass\n")
	compileTestWrite(t, root, "pyproject.toml",
		compileTestPyProjectToml("\"deepagents>=0.7.3\", \"managed-deepagents>=0.1.0\""))
	project := compileTestPyProject(root, "agent.py", "tools/query_db.py", "middleware/audit.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "pyproject.toml")),
		"build-backend = \"setuptools.build_meta\"",
		"py-modules = []",
		"deepagents>=0.7.3",
		"managed-deepagents @ file://",
	)
}

func TestCompileSynthesizesPyprojectWhenAuthorOmitsIt(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"agent\", model=\"langsmith:moonshotai/kimi-k3\")\n")
	project := compileTestPyProject(root, "agent.py")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	// The LangSmith provider rides on the OpenAI integration package.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "pyproject.toml")),
		"name = \"mda-agent\"",
		"build-backend = \"setuptools.build_meta\"",
		"py-modules = []",
		"managed-deepagents @ file://",
		"langchain-openai",
	)
}

func TestCompileInjectsManagedStackAndProviderForPython(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", "agent = define_deep_agent(name=\"agent\", model=\"anthropic:claude-sonnet-4-5\")\n")
	compileTestWrite(t, root, "pyproject.toml",
		"[project]\nname = \"example\"\nversion = \"0.0.0\"\ndependencies = [\n    \"deepagents>=0.7.3\",\n    \"managed-deepagents>=0.1.2\",\n]\n")
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	pyproject := compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
	// Author-declared packages are preserved (not duplicated).
	compileTestWantCount(t, pyproject, "deepagents>=0.7.3", 1)
	// The managed runtime stack is injected, and so is the provider package
	// implied by `anthropic:...`.
	compileTestWant(t, pyproject,
		"langgraph>=1.2.20,<2",
		"langgraph-prebuilt>=1.1.1,<2",
		"langgraph-checkpoint>=4.2.0",
		"langsmith>=0.10.17",
		"langchain[mcp]>=1.4.6,<2",
		"langgraph-api>=0.16.0",
		"langgraph-cli[inmem]>=0.4.36",
		"langchain-anthropic>=1.5.4",
	)
}

// compileTestPyEvalPyproject is the eval build's pyproject.toml for a project
// of agent.py and a pyproject.toml that depends on the runtime alone.
func compileTestPyEvalPyproject(t *testing.T, agent, modelOverride string) string {
	t.Helper()
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", agent)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"managed-deepagents\""))
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestPyEval(project, outDir, modelOverride)
	compileTestOK(t, summary, err)

	return compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
}

func TestCompileForEvalInjectsExplicitOverrideProviderForPython(t *testing.T) {
	pyproject := compileTestPyEvalPyproject(t,
		"agent = define_deep_agent(name=\"agent\", model=object())\n", "anthropic:claude-sonnet-4-5")
	compileTestWant(t, pyproject, "langchain-anthropic>=1.5.4")
}

func TestFactoryPythonEvalInjectsOnlyExplicitOverrideProvider(t *testing.T) {
	pyproject := compileTestPyEvalPyproject(t, "def build_agent(_ctx):\n"+
		"    return define_deep_agent(name=\"selected\", model=\"openai:gpt-5\")\n"+
		"\n"+
		"agent = build_agent\n", "anthropic:claude-sonnet-4-5")
	compileTestWant(t, pyproject, "langchain-anthropic>=1.5.4")
	compileTestWantNot(t, pyproject, "langchain-openai")
}

// The author declares a managed package using the PEP 503-equivalent
// underscore spelling. The canonical-name dedup must treat it as the same
// package as the managed `langgraph-checkpoint` and not inject a hyphenated
// duplicate alongside it.
func TestCompileDedupsAPythonDependencyDeclaredWithUnderscores(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"langgraph_checkpoint>=4.1.1\""))
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	pyproject := compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
	compileTestWantCount(t, pyproject, "langgraph_checkpoint", 1)
	compileTestWantNot(t, pyproject, "langgraph-checkpoint")
}

func TestCompileRespectsAnExistingPythonBuildSystem(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "pyproject.toml",
		"[build-system]\nrequires = [\"hatchling\"]\nbuild-backend = \"hatchling.build\"\n\n[project]\nname = \"example\"\nversion = \"0.0.0\"\n")
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	pyproject := compileTestRead(t, filepath.Join(outDir, "pyproject.toml"))
	compileTestWant(t, pyproject, "hatchling.build")
	compileTestWantNot(t, pyproject, "setuptools.build_meta", "py-modules")
}

// Durable memory.

const (
	compileTestPyQuotedAgent     = "agent = define_deep_agent(name='agent', model='openai:gpt-5')\n"
	compileTestPyQuotedPyproject = "[project]\nname = 'example'\nversion = '0.0.0'\ndependencies = []\n"
	compileTestPyScopedMemory    = "from managed_deepagents import define_memory\n" +
		"memory = define_memory(scope=[{\"type\": \"agent\"}])\n"
)

// The Python case of `compile_preserves_named_memory_policies`.
func TestCompilePreservesNamedMemoryPoliciesPython(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", compileTestPyQuotedAgent)
	compileTestWrite(t, root, "identity.py", "identity = define_identity(auth='backend')\n")
	memorySource := "from managed_deepagents import define_memory as dm, MemoryLayer\n" +
		"async def allow(context):\n    raise RuntimeError('must not run at build time')\n" +
		"memory = dm(agent=MemoryLayer(allow=allow), assistant=MemoryLayer(allow=allow), user=MemoryLayer(allow=allow))\n"
	compileTestWrite(t, root, "memory.py", memorySource)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyQuotedPyproject)
	project := compileTestPyProject(root, "agent.py", "identity.py", "memory.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	summary := compileTestPyBuild(t, project, outDir)

	if !summary.Memory.AgentEnabled() || !summary.Memory.AssistantEnabled() || !summary.Memory.UserEnabled() {
		t.Errorf("Memory = %+v, want every layer on", summary.Memory)
	}
	if got := compileTestRead(t, filepath.Join(outDir, "memory.py")); got != memorySource {
		t.Errorf("memory.py = %q", got)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.py"))
	compileTestWant(t, entry,
		"from memory import memory as _memory",
		"identity=_identity, memory=_memory, "+compileTestPyEntryCallTail,
	)
	compileTestWantNot(t, entry, "must not run at build time")
}

// The Python case of `compile_assistant_memory_needs_no_identity_or_shared_seed`.
func TestCompileAssistantMemoryNeedsNoIdentityOrSharedSeedPython(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", compileTestPyQuotedAgent)
	memorySource := "memory = define_memory(assistant=MemoryLayer())\n"
	compileTestWrite(t, root, "memory.py", memorySource)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyQuotedPyproject)
	project := compileTestPyProject(root, "agent.py", "memory.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	summary := compileTestPyBuild(t, project, outDir)

	if !summary.Memory.AssistantEnabled() || summary.Memory.AgentEnabled() || summary.Memory.UserEnabled() {
		t.Errorf("Memory = %+v, want the assistant layer alone", summary.Memory)
	}
	if summary.Identity != nil {
		t.Errorf("Identity = %+v", summary.Identity)
	}
	if got := compileTestRead(t, filepath.Join(outDir, "memory.py")); got != memorySource {
		t.Errorf("memory.py = %q", got)
	}
	for _, scope := range []string{"agent", "assistant"} {
		if compileTestExists(filepath.Join(root, ".mda/__contexthub__/memories", scope, "AGENTS.md")) {
			t.Errorf("the %s memory was seeded", scope)
		}
	}
}

func TestCompileWiresPythonMemory(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "memory.py", compileTestPyScopedMemory)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "memory.py", "pyproject.toml")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestPyBuild(t, project, outDir)

	if !summary.Memory.AgentEnabled() {
		t.Error("agent memory is off")
	}
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		"from memory import memory as _memory",
		compileTestPyEntryCallHead+"memory=_memory, "+compileTestPyEntryCallTail,
	)
}

// Browser use.

const compileTestPyBrowser = "from managed_deepagents import define_browser\n" +
	"browser = define_browser(scope=\"user\")\n"

func TestCompileWiresPythonBrowserAndAddsStagehand(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "browser.py", compileTestPyBrowser)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "browser.py", "pyproject.toml")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")),
		"from browser import browser as _browser",
		compileTestPyEntryCallHead+"browser=_browser, "+compileTestPyEntryCallTail,
		// The handoff watcher's graph, beside the agent's.
		"from managed_deepagents.browser import handoff_watcher as _handoff_watcher",
		"async def browser_handoff_watcher(config, runtime: ServerRuntime):\n"+
			"    async with parent_run(config):\n"+
			"        yield _handoff_watcher\n",
	)
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_entry.py:browser_handoff_watcher", "graphs", "mda-browser-handoff")
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "pyproject.toml")),
		"stagehand==4.5.0", "stagehand-middleware==0.1.2")

	// Eval trials never get a browser, so they never install its client or tools.
	evalDir := filepath.Join(root, "eval")
	summary, err := compileTestPyEval(project, evalDir, "")
	compileTestOK(t, summary, err)
	compileTestWantNot(t, compileTestRead(t, filepath.Join(evalDir, "pyproject.toml")), "stagehand")
}

func TestCompileKeepsMemoryOffTheGeneratedPythonAuthModule(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root, "memory.py", compileTestPyScopedMemory)
	compileTestWrite(t, root, "pyproject.toml", compileTestPyProjectToml("\"deepagents>=0.7.3\""))
	project := compileTestPyProject(root, "agent.py", "identity.py", "memory.py", "pyproject.toml")
	outDir := filepath.Join(root, "build")

	compileTestPyBuild(t, project, outDir)

	// Passing memory to `build_managed_auth` crashes Host boot: it takes the
	// identity alone.
	auth := compileTestRead(t, filepath.Join(outDir, "_mda_auth.py"))
	compileTestWantNot(t, auth, "memory")
	compileTestWant(t, auth, "auth = build_managed_auth(_identity)")
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.py")), "from memory import memory as _memory")
}

// Eval builds.

func TestCompileForEvalMountsTheProjectsSkillsForPython(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "skills/research-brief/SKILL.md", "---\nname: research-brief\ndescription: Write a brief.\n---\n")
	compileTestWrite(t, root, "instructions.md", "# Research assistant\n")
	project := compileTestPyProject(root, "agent.py", "instructions.md", "skills/research-brief/SKILL.md")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestPyEval(project, outDir, "")
	compileTestOK(t, summary, err)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.py")),
		"_has_skills = True",
		"compile_managed_agent_for_eval(_definition, config, system_prompt=_system_prompt, has_skills=_has_skills)",
	)
}

// Local packages outside the project root.

// compileTestPyLocalPackageProject is `py_project_with_local_package`: an
// `app` project beside the `my-dep` package its uv sources name.
func compileTestPyLocalPackageProject(t *testing.T) (workspace string, project *Project) {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
	workspace = t.TempDir()
	root := filepath.Join(workspace, "app")
	compileTestPySetupRuntime(t, root)
	compileTestWrite(t, root, "agent.py", compileTestPyAgentSource)
	compileTestWrite(t, root, "pyproject.toml", "[project]\n"+
		"name = \"app\"\n"+
		"version = \"0.0.0\"\n"+
		"dependencies = [\"managed-deepagents\", \"my-dep\"]\n"+
		"\n"+
		"[tool.uv.sources]\n"+
		"my-dep = { path = \"../dep\" }\n")
	compileTestWrite(t, workspace, "dep/pyproject.toml",
		"[project]\nname = \"my-dep\"\nversion = \"0.1.0\"\ndependencies = [\"httpx\"]\n")
	compileTestWrite(t, workspace, "dep/my_dep/__init__.py", "VALUE = 1\n")
	compileTestWrite(t, workspace, "dep/my_dep/__pycache__/x.pyc", "")
	compileTestWrite(t, workspace, "dep/.venv/bin/python", "")
	return workspace, compileTestPyProject(root, "agent.py", "pyproject.toml")
}

// compileTestPyNestedLocalPackageProject is
// `py_project_with_nested_local_package`: `my-dep` names a sibling `other`
// package in its own uv sources.
func compileTestPyNestedLocalPackageProject(t *testing.T) *Project {
	t.Helper()
	workspace, project := compileTestPyLocalPackageProject(t)
	compileTestWrite(t, workspace, "dep/pyproject.toml", "[project]\n"+
		"name = \"my-dep\"\n"+
		"version = \"0.1.0\"\n"+
		"dependencies = [\"httpx\", \"other\"]\n"+
		"\n"+
		"[tool.uv.sources]\n"+
		"other = { path = \"../other\" }\n")
	compileTestWrite(t, workspace, "other/pyproject.toml", "[project]\nname = \"other\"\nversion = \"0.1.0\"\n")
	compileTestWrite(t, workspace, "other/other/__init__.py", "VALUE = 2\n")
	return project
}

// compileTestPyRequiringLocalPackageProject is
// `py_project_requiring_local_package`: the project requires `my-dep`, which
// declares extras, with requirement.
func compileTestPyRequiringLocalPackageProject(t *testing.T, requirement string) *Project {
	t.Helper()
	workspace, project := compileTestPyLocalPackageProject(t)
	compileTestWrite(t, project.Root, "pyproject.toml", fmt.Sprintf(
		"[project]\nname = \"app\"\nversion = \"0.0.0\"\ndependencies = [\"managed-deepagents\", %q]\n\n"+
			"[tool.uv.sources]\nmy-dep = { path = \"../dep\" }\n", requirement))
	compileTestWrite(t, workspace, "dep/pyproject.toml", "[project]\n"+
		"name = \"my-dep\"\n"+
		"version = \"0.1.0\"\n"+
		"dependencies = [\"httpx\"]\n"+
		"\n"+
		"[project.optional-dependencies]\n"+
		"fast = [\"orjson\"]\n"+
		"all = [\"my-dep[fast]\", \"rich\"]\n")
	return project
}

// compileTestToml is `read_toml`, as decoded TOML.
func compileTestToml(t *testing.T, path string) any {
	t.Helper()
	var value map[string]any
	if err := toml.Unmarshal([]byte(compileTestRead(t, path)), &value); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return value
}

// compileTestTomlDependencies is `toml_dependencies`.
func compileTestTomlDependencies(t *testing.T, document any) []string {
	t.Helper()
	value, ok := compileTestLookup(document, "project", "dependencies")
	array, isArray := value.([]any)
	if !ok || !isArray {
		t.Fatalf("no project.dependencies array in %v", document)
	}
	dependencies := make([]string, len(array))
	for index, dependency := range array {
		text, isString := dependency.(string)
		if !isString {
			t.Fatalf("dependency %v is not a string", dependency)
		}
		dependencies[index] = text
	}
	return dependencies
}

func compileTestPyDeployOK(t *testing.T, project *Project, outDir string) {
	t.Helper()
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "app"})
	compileTestOK(t, summary, err)
}

func compileTestPyEvalOK(t *testing.T, project *Project, outDir string) {
	t.Helper()
	summary, err := compileTestPyEval(project, outDir, "")
	compileTestOK(t, summary, err)
}

func TestCompilePointsAPythonDevBuildAtTheVendoredLocalPackage(t *testing.T) {
	_, project := compileTestPyLocalPackageProject(t)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	if !compileTestIsFile(filepath.Join(outDir, "__local__/my-dep/my_dep/__init__.py")) {
		t.Error("__local__/my-dep/my_dep/__init__.py is missing")
	}
	for _, name := range []string{"__local__/my-dep/.venv", "__local__/my-dep/my_dep/__pycache__"} {
		if compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s was copied", name)
		}
	}
	pyproject := compileTestToml(t, filepath.Join(outDir, "pyproject.toml"))
	compileTestJSONEq(t, pyproject, "__local__/my-dep", "tool", "uv", "sources", "my-dep", "path")
	compileTestJSONEq(t, pyproject, true, "tool", "uv", "sources", "my-dep", "editable")
	if dependencies := compileTestTomlDependencies(t, pyproject); !slices.Contains(dependencies, "my-dep") {
		t.Errorf("dependencies = %q", dependencies)
	}
}

func TestCompileForDeployInstallsAPythonLocalPackageFromLanggraphJson(t *testing.T) {
	_, project := compileTestPyLocalPackageProject(t)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyDeployOK(t, project, outDir)

	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph, []any{".", "./__runtime__", "./__local__/my-dep"}, "dependencies")
	pyproject := compileTestToml(t, filepath.Join(outDir, "pyproject.toml"))
	for _, dependency := range compileTestTomlDependencies(t, pyproject) {
		if strings.Contains(dependency, "my-dep") {
			t.Errorf("dependency %q names the local package", dependency)
		}
	}
	if compileTestHas(pyproject, "tool", "uv", "sources", "my-dep") {
		t.Error("the uv source for my-dep survived")
	}
}

func TestCompileForEvalPointsAPythonLocalPackageAtTheContainerPath(t *testing.T) {
	_, project := compileTestPyLocalPackageProject(t)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyEvalOK(t, project, outDir)

	pyproject := compileTestToml(t, filepath.Join(outDir, "pyproject.toml"))
	if dependencies := compileTestTomlDependencies(t, pyproject); !slices.Contains(dependencies, "my-dep @ file:///app/__local__/my-dep") {
		t.Errorf("dependencies = %q", dependencies)
	}
	if compileTestHas(pyproject, "tool", "uv", "sources", "my-dep") {
		t.Error("the uv source for my-dep survived")
	}
}

func TestCompileLeavesALocalPythonRuntimeSourceToTheVendoredRuntime(t *testing.T) {
	workspace, project := compileTestPyLocalPackageProject(t)
	compileTestWrite(t, project.Root, "pyproject.toml", "[project]\n"+
		"name = \"app\"\n"+
		"version = \"0.0.0\"\n"+
		"dependencies = [\"managed-deepagents\"]\n"+
		"\n"+
		"[tool.uv.sources]\n"+
		"managed_deepagents = { path = \"../runtime\" }\n")
	compileTestWrite(t, workspace, "runtime/pyproject.toml", "[project]\nname = \"managed-deepagents\"\nversion = \"0.0.0\"\n")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	if compileTestExists(filepath.Join(outDir, "__local__")) {
		t.Error("__local__ was created")
	}
	pyproject := compileTestToml(t, filepath.Join(outDir, "pyproject.toml"))
	if compileTestHas(pyproject, "tool", "uv", "sources", "managed_deepagents") {
		t.Error("the uv source for managed_deepagents survived")
	}
}

func TestCompilePointsANestedPythonLocalPackageAtItsSiblingCopy(t *testing.T) {
	project := compileTestPyNestedLocalPackageProject(t)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	if !compileTestIsFile(filepath.Join(outDir, "__local__/other/other/__init__.py")) {
		t.Error("__local__/other/other/__init__.py is missing")
	}
	dep := compileTestToml(t, filepath.Join(outDir, "__local__/my-dep/pyproject.toml"))
	compileTestJSONEq(t, dep, "../other", "tool", "uv", "sources", "other", "path")
	compileTestJSONEq(t, dep, true, "tool", "uv", "sources", "other", "editable")
	if compileTestHas(compileTestToml(t, filepath.Join(outDir, "pyproject.toml")), "tool", "uv", "sources", "other") {
		t.Error("the root pyproject.toml has a uv source for other")
	}
}

func TestCompileDropsTheRuntimeSourceOfANestedPythonLocalPackage(t *testing.T) {
	workspace, project := compileTestPyLocalPackageProject(t)
	compileTestWrite(t, workspace, "dep/pyproject.toml", "[project]\n"+
		"name = \"my-dep\"\n"+
		"version = \"0.1.0\"\n"+
		"dependencies = [\"managed-deepagents\", \"other\"]\n"+
		"\n"+
		"[tool.uv.sources]\n"+
		"managed-deepagents = { path = \"../runtime\", editable = true }\n"+
		"other = { path = \"../other\" }\n")
	compileTestWrite(t, workspace, "other/pyproject.toml", "[project]\nname = \"other\"\nversion = \"0.1.0\"\n")
	compileTestWrite(t, workspace, "other/other/__init__.py", "VALUE = 2\n")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	dep := compileTestToml(t, filepath.Join(outDir, "__local__/my-dep/pyproject.toml"))
	if compileTestHas(dep, "tool", "uv", "sources", "managed-deepagents") {
		t.Error("the uv source for the runtime survived in the vendored package")
	}
	compileTestJSONEq(t, dep, "../other", "tool", "uv", "sources", "other", "path")
}

func TestCompileDropsTheRuntimeSourceOfALeafPythonLocalPackage(t *testing.T) {
	workspace, project := compileTestPyLocalPackageProject(t)
	compileTestWrite(t, workspace, "dep/pyproject.toml", "[project]\n"+
		"name = \"my-dep\"\n"+
		"version = \"0.1.0\"\n"+
		"dependencies = [\"managed-deepagents\"]\n"+
		"\n"+
		"[tool.uv.sources]\n"+
		"managed_deepagents = { path = \"../runtime\", editable = true }\n")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyBuild(t, project, outDir)

	dep := compileTestToml(t, filepath.Join(outDir, "__local__/my-dep/pyproject.toml"))
	if compileTestHas(dep, "tool", "uv", "sources", "managed_deepagents") {
		t.Error("the uv source for the runtime survived in the vendored package")
	}
	if dependencies := compileTestTomlDependencies(t, dep); !reflect.DeepEqual(dependencies, []string{"managed-deepagents"}) {
		t.Errorf("dependencies = %q", dependencies)
	}
}

func TestCompileForDeployInstallsNestedPythonLocalPackagesFromLanggraphJson(t *testing.T) {
	project := compileTestPyNestedLocalPackageProject(t)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyDeployOK(t, project, outDir)

	langgraph := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, langgraph,
		[]any{".", "./__runtime__", "./__local__/my-dep", "./__local__/other"}, "dependencies")
	dep := compileTestToml(t, filepath.Join(outDir, "__local__/my-dep/pyproject.toml"))
	if dependencies := compileTestTomlDependencies(t, dep); !reflect.DeepEqual(dependencies, []string{"httpx"}) {
		t.Errorf("dependencies = %q", dependencies)
	}
	if compileTestHas(dep, "tool", "uv", "sources", "other") {
		t.Error("the uv source for other survived")
	}
}

func TestCompileForEvalKeepsExtrasAndMarkersOfAPythonLocalPackage(t *testing.T) {
	project := compileTestPyRequiringLocalPackageProject(t, "my-dep[fast]>=0.1; python_version >= '3.11'")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyEvalOK(t, project, outDir)

	pyproject := compileTestToml(t, filepath.Join(outDir, "pyproject.toml"))
	want := "my-dep[fast] @ file:///app/__local__/my-dep ; python_version >= '3.11'"
	if dependencies := compileTestTomlDependencies(t, pyproject); !slices.Contains(dependencies, want) {
		t.Errorf("dependencies = %q, want %q among them", dependencies, want)
	}
}

func TestCompileForDeployInstallsTheExtrasOfAPythonLocalPackage(t *testing.T) {
	project := compileTestPyRequiringLocalPackageProject(t, "my-dep[all]")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestPyDeployOK(t, project, outDir)

	dependencies := compileTestTomlDependencies(t, compileTestToml(t, filepath.Join(outDir, "__local__/my-dep/pyproject.toml")))
	slices.Sort(dependencies)
	if !reflect.DeepEqual(dependencies, []string{"httpx", "orjson", "rich"}) {
		t.Errorf("dependencies = %q", dependencies)
	}
}

func TestCompileForDeployRejectsAMarkerOnAPythonLocalPackage(t *testing.T) {
	project := compileTestPyRequiringLocalPackageProject(t, "my-dep; sys_platform == 'linux'")
	outDir := filepath.Join(project.Root, ".mda", "build")

	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "app"})
	compileTestWant(t, compileTestFail(t, summary, err), "sys_platform == 'linux'")
}

// Sandbox deployments (`[tool.mda] runtime = "sandbox"`).

const compileTestPySandboxPyproject = "[project]\nname = \"example\"\nversion = \"0.0.0\"\ndependencies = [\"deepagents>=0.7.3\"]\n\n" +
	"[tool.mda]\nruntime = \"sandbox\"\n"

func TestCompileAllowsPersistentSchedulesAndRefusesEphemeralOnASandboxDeployment(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "schedules/ephemeral.py", "from managed_deepagents import define_schedule\n"+
		"schedule = define_schedule(\n"+
		"    cron=\"30 2 * * *\",\n"+
		"    input={\"messages\": [{\"role\": \"user\", \"content\": \"Sweep stale tickets.\"}]},\n"+
		")\n")
	compileTestWrite(t, root, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root, "pyproject.toml", compileTestPySandboxPyproject)
	project := compileTestPyProject(root, "identity.py", "agent.py", "schedules/ephemeral.py", "pyproject.toml")

	summary, err := compileTestPyDeploy(project, filepath.Join(root, "build"), DeployContext{Repo: "my-agent"})
	compileTestWant(t, compileTestFail(t, summary, err), "uses an ephemeral thread")

	root2 := compileTestPyAgentRoot(t)
	compileTestWrite(t, root2, "schedules/nightly.py", "from managed_deepagents import define_schedule\n"+
		"schedule = define_schedule(\n"+
		"    cron=\"30 2 * * *\",\n"+
		"    prompt=\"Sweep stale tickets.\",\n"+
		"    thread={\"mode\": \"persistent\"},\n"+
		"    context={\"team\": \"ops\"},\n"+
		")\n")
	compileTestWrite(t, root2, "identity.py", compileTestPyIdentity)
	compileTestWrite(t, root2, "pyproject.toml", compileTestPySandboxPyproject)
	project2 := compileTestPyProject(root2, "identity.py", "agent.py", "schedules/nightly.py", "pyproject.toml")

	summary2, err := compileTestPyDeploy(project2, filepath.Join(root2, "build"), DeployContext{Repo: "my-agent"})
	if err != nil {
		t.Fatalf("persistent schedule on sandbox deployment failed: %v", err)
	}
	if _, ok := summary2.ScheduleCrons["nightly"]; !ok {
		t.Fatalf("expected nightly schedule in compiled crons: %v", summary2.ScheduleCrons)
	}
}

func TestCompileRefusesABrowserOnASandboxDeployment(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "browser.py", compileTestPyBrowser)
	compileTestWrite(t, root, "pyproject.toml", compileTestPySandboxPyproject)
	project := compileTestPyProject(root, "agent.py", "browser.py", "pyproject.toml")

	summary, err := compileTestPyDeploy(project, filepath.Join(root, ".mda", "build"), DeployContext{Repo: "my-agent"})
	compileTestWant(t, compileTestFail(t, summary, err), "a sandbox deployment can't hand off a browser")
}

// Deploy runs the check before it writes anything, so it reads only the
// project's files.
func TestASandboxDeploymentSUnsupportedPartsAreFoundFromTheFileList(t *testing.T) {
	project := func(files ...string) *Project {
		return compileTestPyProject(filepath.FromSlash("/nonexistent"), files...)
	}
	if err := CheckSandboxRuntimeSupported(project("agent.py")); err != nil {
		t.Errorf("agent.py alone: %v", err)
	}
	if err := CheckSandboxRuntimeSupported(project("agent.py", "schedules/nightly.py")); err != nil {
		t.Errorf("schedules should be allowed past file-list preflight: %v", err)
	}
	err := CheckSandboxRuntimeSupported(project("agent.py", "browser.py"))
	if err == nil || !strings.Contains(err.Error(), "can't hand off a browser") {
		t.Errorf("browser: %v", err)
	}
}

func TestASandboxDeploymentRefusesSlackOnTheChannelService(t *testing.T) {
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "channels/slack.py",
		"from managed_deepagents import channels\nchannel = channels.slack(transport=\"channel_service\")\n")
	project := compileTestPyProject(root, "agent.py", "channels/slack.py")

	err := CheckSandboxRuntimeSupported(project)
	if err == nil || !strings.Contains(err.Error(), "not yet supported on the sandbox runtime") {
		t.Errorf("channel service: %v", err)
	}

	// The default channel, on the Trigger Server, is fine.
	compileTestWrite(t, root, "channels/slack.py", "from managed_deepagents import channels\nchannel = channels.slack()\n")
	if err := CheckSandboxRuntimeSupported(project); err != nil {
		t.Errorf("default transport: %v", err)
	}
}

// A sandbox deployment's agent works in the thread's own box, unless its
// sandbox declaration sets `separate=True`.

func compileTestPyThreadBoxProject(t *testing.T, sandbox string) *Project {
	t.Helper()
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "sandbox/__init__.py", sandbox)
	compileTestWrite(t, root, "sandbox/setup.sh", "apt-get install -y ripgrep\n")
	compileTestWrite(t, root, "pyproject.toml", compileTestPySandboxPyproject)
	return compileTestPyProject(root, "agent.py", "sandbox/__init__.py", "sandbox/setup.sh", "pyproject.toml")
}

func TestASandboxDeploymentRunsSetupShInItsImageAndBakesNoRecipe(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	outDir := filepath.Join(project.Root, "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)
	if !compileTestIsFile(filepath.Join(outDir, "sandbox", "setup.sh")) {
		t.Error("the image build copies sandbox/setup.sh, but the build has none")
	}
	if compileTestExists(filepath.Join(outDir, SandboxRecipeFile)) {
		t.Errorf("%s was written", SandboxRecipeFile)
	}
	manifest := compileTestRead(t, filepath.Join(outDir, "langgraph.json"))
	compileTestWant(t, manifest, "RUN bash -e /tmp/mda-setup.sh && rm -f /tmp/mda-setup.sh")
	if !summary.ThreadBoxSetup {
		t.Error("the summary doesn't say the image build runs setup.sh, so `mda deploy` can't warn it gets no secrets")
	}
}

func TestASandboxDeploymentSSetupShRunsWithTheBuildSSecrets(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	outDir := filepath.Join(project.Root, "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{
		Repo:         "my-agent",
		BuildSecrets: []string{"MDA_SETUP_GITHUB_TOKEN", "LANGSMITH_API_KEY", "not-a-name", "A_TOKEN", "A_TOKEN"},
	})
	compileTestOK(t, summary, err)
	manifest := compileTestRead(t, filepath.Join(outDir, "langgraph.json"))
	var value struct {
		DockerfileLines []string `json:"dockerfile_lines"`
	}
	if err := json.Unmarshal([]byte(manifest), &value); err != nil {
		t.Fatal(err)
	}
	want := "RUN --mount=type=secret,id=A_TOKEN,target=/run/mda-setup-secrets/A_TOKEN,required=false " +
		"--mount=type=secret,id=MDA_SETUP_GITHUB_TOKEN,target=/run/mda-setup-secrets/MDA_SETUP_GITHUB_TOKEN,required=false " +
		setupWithSecrets + " && rm -f /tmp/mda-setup.sh"
	if !slices.Contains(value.DockerfileLines, want) {
		t.Errorf("no %q in %q: reserved names and non-names are left out", want, value.DockerfileLines)
	}
}

func TestASandboxDeploymentSSetupShGetsTheSetupSecretsItLists(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	compileTestWrite(t, project.Root, "pyproject.toml",
		compileTestPySandboxPyproject+"\n[tool.mda.sandbox]\nsetup_secrets = [\"MDA_SETUP_GITHUB_TOKEN\"]\n")
	outDir := filepath.Join(project.Root, "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)
	manifest := compileTestRead(t, filepath.Join(outDir, "langgraph.json"))
	compileTestWant(t, manifest, "--mount=type=secret,id=MDA_SETUP_GITHUB_TOKEN,target=/run/mda-setup-secrets/MDA_SETUP_GITHUB_TOKEN,required=false")
}

func TestASandboxDeploymentSImageCarriesItsBoxSize(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	compileTestWrite(t, project.Root, "pyproject.toml",
		compileTestPySandboxPyproject+"\n[tool.mda.sandbox.box]\nvcpus = 2\nmemory_mib = 7936\ndisk_gib = 64\n")
	outDir := filepath.Join(project.Root, "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)
	manifest := compileTestRead(t, filepath.Join(outDir, "langgraph.json"))
	var value struct {
		DockerfileLines []string `json:"dockerfile_lines"`
	}
	if err := json.Unmarshal([]byte(manifest), &value); err != nil {
		t.Fatal(err)
	}
	want := `LABEL langsmith.deployment.sandbox-box='{"vcpus":2,"mem_bytes":8321499136,"fs_capacity_bytes":68719476736}'`
	if !slices.Contains(value.DockerfileLines, want) {
		t.Errorf("no %q in %q", want, value.DockerfileLines)
	}
}

func TestAnAgentServerDeployRefusesABoxSize(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "pyproject.toml", "[project]\nname = \"example\"\nversion = \"0.0.0\"\n"+
		"dependencies = [\"deepagents>=0.7.3\"]\n\n[tool.mda.sandbox.box]\nvcpus = 2\n")
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	summary, err := compileTestPyDeploy(project, filepath.Join(root, "build"), DeployContext{Repo: "my-agent"})
	compileTestWant(t, compileTestFail(t, summary, err), "this build is for an Agent Server")
}

func TestASandboxDeploymentRefusesASeparateSandboxOption(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(idle_ttl_seconds=600)\n")
	summary, err := compileTestPyDeploy(project, filepath.Join(project.Root, "build"), DeployContext{Repo: "my-agent"})
	compileTestWant(t, compileTestFail(t, summary, err), "sets `idle_ttl_seconds`, which a sandbox deployment")
}

func TestASeparateSandboxOnASandboxDeploymentBakesItsRecipeAsOnAgentServer(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(separate=True, idle_ttl_seconds=600, vcpus=2)\n")
	outDir := filepath.Join(project.Root, "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)
	if !compileTestIsFile(filepath.Join(outDir, SandboxRecipeFile)) {
		t.Errorf("%s is missing", SandboxRecipeFile)
	}
	manifest := compileTestRead(t, filepath.Join(outDir, "langgraph.json"))
	compileTestWantNot(t, manifest, "mda-setup.sh")
	uses, err := DeployUsesSandbox(project)
	if err != nil || !uses {
		t.Errorf("DeployUsesSandbox = %v, %v; want true", uses, err)
	}
}

func TestSeparateMustBeWrittenOut(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(separate=flag())\n")
	_, err := sandboxIsSeparate(project)
	if err == nil {
		t.Fatal("sandboxIsSeparate succeeded, want an error")
	}
	compileTestWant(t, err.Error(), "must be True or False")
}

func TestAThreadBoxDeployNeedsNoLangsmithSandbox(t *testing.T) {
	project := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	uses, err := DeployUsesSandbox(project)
	if err != nil || uses {
		t.Errorf("DeployUsesSandbox = %v, %v; want false", uses, err)
	}
}

func compileTestPySandboxProjectWith(t *testing.T, agent string) *Project {
	t.Helper()
	root := compileTestPyRoot(t)
	compileTestWrite(t, root, "agent.py", agent)
	compileTestWrite(t, root, "pyproject.toml", compileTestPySandboxPyproject)
	return compileTestPyProject(root, "agent.py", "pyproject.toml")
}

func TestASandboxDeploymentRunsAsyncSubagentsInItsOneProgram(t *testing.T) {
	project := compileTestPySandboxProjectWith(t,
		"agent = define_deep_agent(name=\"lead\", model=\"openai:gpt-5\", subagents=[\n"+
			"    {\"name\": \"researcher\", \"description\": \"d\", \"async\": True},\n"+
			"])\n")
	outDir := filepath.Join(project.Root, ".mda", "build")
	summary, err := compileTestPyDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	summary = compileTestOK(t, summary, err)
	for _, warning := range summary.Warnings {
		if strings.Contains(warning, "async subagent") {
			t.Errorf("unexpected warning: %q", warning)
		}
	}
	graphs, _ := compileTestLookup(compileTestJSON(t, filepath.Join(outDir, "langgraph.json")), "graphs")
	want := map[string]any{"agent": "./_mda_entry.py:agent"}
	if !reflect.DeepEqual(graphs, want) {
		t.Errorf("graphs = %v, want %v: a worker runs the same program, on a child thread", graphs, want)
	}
}

func TestASandboxDeploymentRefusesTheAsyncSubagentKeysItCantHonour(t *testing.T) {
	for _, tc := range []struct{ key, value, says string }{
		{"notify_parent", "False", "always hears when a task ends"},
		{"webhook", "\"https://example.com/hook\"", "calls no webhook"},
		{"update_strategy", "\"enqueue\"", "`message_task`'s `delivery`"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			project := compileTestPySandboxProjectWith(t, fmt.Sprintf(
				"agent = define_deep_agent(name=\"lead\", model=\"openai:gpt-5\", subagents=[\n"+
					"    {\"name\": \"researcher\", \"description\": \"d\", \"async\": True, \"%s\": %s},\n])\n",
				tc.key, tc.value))
			summary, err := compileTestPyDeploy(project, filepath.Join(project.Root, ".mda", "build"), DeployContext{Repo: "my-agent"})
			compileTestWant(t, compileTestFail(t, summary, err),
				fmt.Sprintf("async subagent `researcher` sets `%s`", tc.key),
				tc.says,
				fmt.Sprintf("Remove `%s`", tc.key),
			)
			// `mda dev` and evals build for an Agent Server, which takes the key.
			compileTestPyBuild(t, project, filepath.Join(project.Root, "dev"))
		})
	}
}

// Deploy runs CheckSandboxDeployment before its Context Hub plan, which
// creates a missing repo.
func TestASandboxDeploymentIsRefusedFromItsFilesBeforeAnythingIsCompiled(t *testing.T) {
	check := func(project *Project) error {
		t.Helper()
		agent, err := ReadAgentStaticConfig(project)
		if err != nil {
			t.Fatalf("ReadAgentStaticConfig: %v", err)
		}
		return CheckSandboxDeployment(project, agent)
	}

	keyed := compileTestPySandboxProjectWith(t,
		"agent = define_deep_agent(name=\"lead\", model=\"openai:gpt-5\", subagents=[\n"+
			"    {\"name\": \"researcher\", \"description\": \"d\", \"async\": True, \"webhook\": \"https://example.com/hook\"},\n])\n")
	if err := check(keyed); err == nil {
		t.Error("an async subagent's `webhook` was accepted")
	} else {
		compileTestWant(t, err.Error(), "async subagent `researcher` sets `webhook`")
	}

	boxed := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(idle_ttl_seconds=600)\n")
	if err := check(boxed); err == nil {
		t.Error("a thread box's `idle_ttl_seconds` was accepted")
	} else {
		compileTestWant(t, err.Error(), "sets `idle_ttl_seconds`")
	}

	fine := compileTestPyThreadBoxProject(t,
		"from managed_deepagents import define_sandbox\nsandbox = define_sandbox(default_timeout=30)\n")
	if err := check(fine); err != nil {
		t.Errorf("default_timeout=30: %v", err)
	}
}
