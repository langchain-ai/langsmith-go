package mda

// Ports the TypeScript tests of the Rust CLI's
// crates/mda/src/compile/tests.rs that compile_test.go does not hold:
// schedules, the Context Hub, sandboxes, connectors, channels, identity, the
// vendored runtime, managed dependencies, memory, browser use, eval builds and
// local packages. The fixtures are in compile_test.go.

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// compileTestBuild compiles a project that must build and returns the summary.
func compileTestBuild(t *testing.T, project *Project, outDir string) *CompileSummary {
	t.Helper()
	summary, err := compileTestCompile(project, outDir)
	return compileTestOK(t, summary, err)
}

// compileTestBuildError compiles a project that must not build and returns
// the error.
func compileTestBuildError(t *testing.T, project *Project, outDir string) string {
	t.Helper()
	summary, err := compileTestCompile(project, outDir)
	return compileTestFail(t, summary, err)
}

// compileTestAgentRoot is a project root holding the mock runtime and the
// default agent.ts.
func compileTestAgentRoot(t *testing.T) string {
	t.Helper()
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	return root
}

// Managed schedules.

func TestCompileMaterializesTypescriptSchedulesAsCrons(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "schedules/daily.md", "Write the daily digest.\n")
	compileTestWrite(t, root, "schedules/daily-digest.ts", "import { defineSchedule } from \"managed-deepagents\";\n"+
		"import prompt from \"./daily.md\" with { type: \"text\" };\n"+
		"export const schedule = defineSchedule({\n"+
		"  cron: \"0 8 * * 1-5\",\n"+
		"  timezone: \"America/Los_Angeles\",\n"+
		"  prompt,\n"+
		"});\n")
	project := compileTestProject(root, "agent.ts", "schedules/daily.md", "schedules/daily-digest.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestWant(t, compileTestBuildError(t, project, outDir), "schedules require a root identity")

	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	project.Files = append(project.Files, "identity.ts")
	summary := compileTestBuild(t, project, outDir)

	if compileTestHas(compileTestJSON(t, filepath.Join(outDir, "langgraph.json")), "crons") {
		t.Error("langgraph.json has crons")
	}
	cron := compileTestCron(t, summary, "daily-digest")
	compileTestJSONEq(t, cron, "agent", "graph")
	compileTestJSONEq(t, cron, "0 8 * * 1-5", "schedule")
	compileTestJSONEq(t, cron, "America/Los_Angeles", "timezone")
	compileTestJSONEq(t, cron, "delete", "on_run_completed")
	compileTestJSONEq(t, cron, "user", "input", "messages", 0, "role")
	compileTestJSONEq(t, cron, "Write the daily digest.\n", "input", "messages", 0, "content")
	compileTestJSONEq(t, cron, true, "metadata", "mda_managed")
	compileTestJSONEq(t, cron, "daily-digest", "metadata", "mda_schedule")
	if compileTestHas(cron, "config") {
		t.Error("the cron has a config")
	}
	compileTestJSONEq(t, cron, map[string]any{"mda_schedule": map[string]any{"name": "daily-digest"}}, "context")
}

func TestCompilePreservesTypescriptScheduleDeliverTo(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "schedules/monday-greeting.ts", "import { defineSchedule } from \"managed-deepagents\";\n"+
		"const BOTCAVE_CHANNEL_ID = \"C0123456789\";\n"+
		"export const schedule = defineSchedule({\n"+
		"  cron: \"0 9 * * 1\",\n"+
		"  timezone: \"America/Los_Angeles\",\n"+
		"  prompt: \"Say hello\",\n"+
		"  deliverTo: {\n"+
		"    channel: \"slack\",\n"+
		"    to: { type: \"provider_conversation\", conversationId: BOTCAVE_CHANNEL_ID },\n"+
		"    autoPost: true,\n"+
		"  },\n"+
		"  context: { team: \"eng\", dryRun: true },\n"+
		"});\n")
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	project := compileTestProject(root, "identity.ts", "agent.ts", "schedules/monday-greeting.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	cron := compileTestCron(t, summary, "monday-greeting")
	if compileTestHas(cron, "config") {
		t.Error("the cron has a config")
	}
	compileTestJSONEq(t, cron, map[string]any{
		"mda_schedule": map[string]any{
			"name": "monday-greeting",
			"deliver_to": map[string]any{
				"channel": "slack",
				"to": map[string]any{
					"type":           "provider_conversation",
					"conversationId": "C0123456789",
				},
				"autoPost": true,
			},
		},
		"team":   "eng",
		"dryRun": true,
	}, "context")

	compileTestWrite(t, root, "schedules/monday-greeting.ts", "import { defineSchedule } from \"managed-deepagents\";\n"+
		"export const schedule = defineSchedule({\n"+
		"  cron: \"0 9 * * 1\",\n"+
		"  prompt: \"Say hello\",\n"+
		"  context: { channel: \"slack\" },\n"+
		"});\n")
	compileTestWant(t, compileTestBuildError(t, project, outDir), "reserved")
}

// The Context Hub.

func TestCompileWiresLocalContextHubForTypescript(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "instructions.md", "# Assistant\n\nUse `code` and ${vars}.\n")
	project := compileTestProject(root, "agent.ts", "instructions.md")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	// The agent file is still carried over verbatim — never rewritten.
	if got := compileTestRead(t, filepath.Join(outDir, "agent.ts")); got != compileTestAgentSource {
		t.Errorf("agent.ts = %q", got)
	}
	hub := filepath.Join(root, ".mda", "__contexthub__")
	if got := compileTestRead(t, filepath.Join(hub, "instructions.md")); got != "# Assistant\n\nUse `code` and ${vars}.\n" {
		t.Errorf("hub instructions.md = %q", got)
	}
	// No memory declaration → no hot file seeded locally, matching deploy.
	if compileTestExists(filepath.Join(hub, "memories/agent/AGENTS.md")) {
		t.Error("agent memory was seeded")
	}

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	hubPath, err := filepath.EvalSymlinks(hub)
	if err != nil {
		t.Fatal(err)
	}
	hubLiteral := strings.ReplaceAll(hubPath, "\\", "\\\\")
	compileTestWant(t, entry,
		"const contextRoot = \""+hubLiteral+"\";",
		"const hasSkills = false;",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, asyncSubagentGraphs }, runtime)",
	)
	compileTestWantNot(t, entry, "systemPrompt")
}

func TestCompileForDeployWiresContextHubMetadataForTypescript(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "instructions.md", "Do not embed me.\n")
	project := compileTestProject(root, "agent.ts", "instructions.md")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestDeploy(project, outDir, DeployContext{Repo: "my-agent", HasSkills: true})
	compileTestOK(t, summary, err)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWant(t, entry,
		"const contextRepo = \"my-agent\";",
		"const hasSkills = true;",
		"compileManagedAgent(definition, config, { contextRepo, hasSkills, asyncSubagentGraphs }, runtime)",
	)
	// Commit pinning is not wired in the runtime yet — do not emit it.
	compileTestWantNot(t, entry, "contextCommit", "systemPrompt", "Do not embed me")
}

func TestCompileWiresLocalContextHubWhenInstructionsAreAbsent(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	hub := filepath.Join(root, ".mda", "__contexthub__")
	if compileTestIsFile(filepath.Join(hub, "instructions.md")) {
		t.Error("hub instructions.md exists")
	}
	// No memory declaration → no hot file seeded locally, matching deploy.
	if compileTestExists(filepath.Join(hub, "memories/agent/AGENTS.md")) {
		t.Error("agent memory was seeded")
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWantNot(t, entry, "systemPrompt")
	compileTestWant(t, entry,
		"const contextRoot = ",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, asyncSubagentGraphs }, runtime)",
	)
}

func TestCompileFindsInstructionsNextToANestedAgentFile(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "src/agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "src/instructions.md", "Nested prompt.\n")
	// A root-level instructions.md must be ignored — only the one next to
	// the agent file counts.
	compileTestWrite(t, root, "instructions.md", "Root prompt.\n")
	project := &Project{
		Root: root, Language: TypeScript, AgentFile: "src/agent.ts",
		Files: []string{"src/agent.ts", "src/instructions.md", "instructions.md"},
	}
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	hub := filepath.Join(root, ".mda", "__contexthub__")
	if got := compileTestRead(t, filepath.Join(hub, "instructions.md")); got != "Nested prompt.\n" {
		t.Errorf("hub instructions.md = %q", got)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWant(t, entry, "const contextRoot = ")
	compileTestWantNot(t, entry, "Root prompt", "Nested prompt")
}

// Sandbox declaration (setup.sh is bake-only; not embedded in the runtime
// entry).

func TestCompileWiresTypescriptSandboxWithoutSetupScript(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "sandbox/index.ts", "import { defineSandbox } from \"managed-deepagents\";\n"+
		"export const sandbox = defineSandbox({ defaultTimeout: 600 });\n")
	compileTestWrite(t, root, "sandbox/setup.sh", "#!/usr/bin/env bash\necho hello > /tmp/marker\n")
	project := compileTestProject(root, "agent.ts", "sandbox/index.ts", "sandbox/setup.sh")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWant(t, entry,
		"import { sandbox } from \"./sandbox/index\";",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, sandbox, sandboxSetup, asyncSubagentGraphs }, runtime)",
		"import { compileManagedAgent } from \"managed-deepagents/runtime\";",
	)
	compileTestWantNot(t, entry, "setupScript")
	// Sandbox module and setup script are still carried for bake/recipe digest.
	for _, name := range []string{"sandbox/index.ts", "sandbox/setup.sh"} {
		if !compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s is missing", name)
		}
	}
	// Only the Python runtime serves offloaded images.
	if compileTestExists(filepath.Join(outDir, "_mda_http.ts")) {
		t.Error("_mda_http.ts was generated")
	}
}

func TestCompileOmitsSandboxWiringWhenAbsent(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWantNot(t, entry, "import { sandbox }", "setupScript")
	compileTestWant(t, entry,
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, asyncSubagentGraphs }, runtime)")
}

func TestCompileIgnoresSetupScriptWithoutSandboxDeclaration(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "sandbox/setup.sh", "#!/usr/bin/env bash\necho orphaned\n")
	project := compileTestProject(root, "agent.ts", "sandbox/setup.sh")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWantNot(t, entry, "import { sandbox }", "setupScript", "sandboxSetup")
	compileTestWant(t, entry,
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, asyncSubagentGraphs }, runtime)")
	if compileTestExists(filepath.Join(outDir, "sandbox-recipe.json")) {
		t.Error("sandbox-recipe.json was written")
	}
}

func TestCompileBakesFactorySetupScriptWithoutSandboxDeclaration(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = () => defineDeepAgent({ name: \"agent\" });\n")
	compileTestWrite(t, root, "sandbox/setup.sh", "#!/usr/bin/env bash\necho ready\n")
	project := compileTestProject(root, "agent.ts", "sandbox/setup.sh")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"const sandboxSetup = true;",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, sandboxSetup, asyncSubagentGraphs }, runtime)",
	)
	manifest, err := LoadSandboxRecipeManifest(outDir)
	if err != nil || manifest == nil {
		t.Fatalf("LoadSandboxRecipeManifest = %v, %v", manifest, err)
	}
	if !manifest.HasSetupScript {
		t.Error("HasSetupScript is false")
	}
	if manifest.DockerImage != nil {
		t.Errorf("DockerImage = %q", *manifest.DockerImage)
	}
}

// Connector discovery and the generated aggregator.

// compileTestMcpAdapterVersion is the managed `@langchain/mcp-adapters` spec.
// Asserting through it keeps these tests stable while the pin moves.
func compileTestMcpAdapterVersion(t *testing.T) string {
	t.Helper()
	for _, dependency := range managedDependencies(TypeScript) {
		if dependency.Name == "@langchain/mcp-adapters" {
			return dependency.Version
		}
	}
	t.Fatal("the managed TypeScript stack carries the MCP adapter")
	return ""
}

const compileTestMcpServers = "  servers: { docs: { transport: \"http\", url: \"https://docs.example.com/mcp\" } },\n});\n"

func TestCompileWiresToolsTypescriptMcp(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "tools/mcp.ts", "import { defineMcp } from \"managed-deepagents\";\n"+
		"export const mcp = defineMcp({\n"+compileTestMcpServers)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "tools/mcp.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	// The entry imports the validated `connectors` list from the generated
	// aggregator and passes it in shorthand form to the managed runtime.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"import { connectors } from \"./_mda_connectors\";",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, connectors, asyncSubagentGraphs }, runtime)",
	)
	// The aggregator imports each connector module name-agnostically and
	// validates the connector brand via `collectConnectors`.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_connectors.ts")),
		"import { collectConnectors, collectSubagentConnectors } from \"managed-deepagents/runtime\";",
		"import * as _connector0 from \"./tools/mcp\";",
		"{ source: \"tools/mcp.ts\", module: { connector: _connector0.mcp } }",
		"export const subagentConnectors = [...collectSubagentConnectors(_connector0)];",
	)
	// The connectors module is carried over verbatim.
	if !compileTestExists(filepath.Join(outDir, "tools/mcp.ts")) {
		t.Error("tools/mcp.ts is missing")
	}
	// The built-in MCP adapter rides along in the managed stack.
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, compileTestMcpAdapterVersion(t), "dependencies", "@langchain/mcp-adapters")
}

func TestCompileRejectsATypescriptModuleUnderTheRemovedConnectorsLayout(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "connectors/mcp.ts", "import { defineMcp } from \"managed-deepagents\";\n"+
		"export const connector = defineMcp({\n"+compileTestMcpServers)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "connectors/mcp.ts", "package.json")

	// Silently skipping the old layout would deploy an agent missing its tools.
	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		filepath.FromSlash("connectors/mcp.ts")+" uses the removed `connectors/` MCP layout", "tools/mcp.ts")
}

func TestCompileRejectsADefaultExportUnderTheRemovedConnectorsLayout(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "connectors/mcp.ts", "import { defineMcp } from \"managed-deepagents\";\n"+
		"export default defineMcp({\n"+compileTestMcpServers)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "connectors/mcp.ts", "package.json")

	// A default export was a hard error before the removal; treating it as a
	// helper would drop the MCP tools without a word.
	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		filepath.FromSlash("connectors/mcp.ts")+" uses the removed `connectors/` MCP layout")
}

func TestCompileIgnoresConnectorsHelpersWithoutAConnectorExport(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "connectors/helper.ts", "export const sharedUrl = \"https://docs.example.com/mcp\";\n")
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "connectors/helper.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	if len(summary.Connectors) != 0 {
		t.Errorf("Connectors = %v", summary.Connectors)
	}
	if compileTestExists(filepath.Join(outDir, "_mda_connectors.ts")) {
		t.Error("_mda_connectors.ts was generated")
	}
	if !compileTestExists(filepath.Join(outDir, "connectors/helper.ts")) {
		t.Error("connectors/helper.ts is missing")
	}
}

func TestCompileOmitsConnectorsWiringWhenAbsent(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")), "connectors")
	// No connectors means no aggregator module is generated.
	if compileTestExists(filepath.Join(outDir, "_mda_connectors.ts")) {
		t.Error("_mda_connectors.ts was generated")
	}
	// The built-in MCP adapter still rides along in the managed stack, since
	// the CLI no longer infers connector dependencies from `connectors/`.
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, compileTestMcpAdapterVersion(t), "dependencies", "@langchain/mcp-adapters")
}

// Ingress channels (Slack `on:`), aggregators, and the managed HTTP app.
// Helpers / co-located tests under plugin dirs must not be imported; HTTP
// wiring uses live `_mda_connectors`, never compile-time embeds.

const compileTestSlackChannel = "import { channels } from \"managed-deepagents\";\n" +
	"export const channel = channels.slack({ name: \"Support Bot\" });\n"

func TestCompileSkipsTypescriptIngressChannelHelpers(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	compileTestWrite(t, root, "channels/slack.ts", compileTestSlackChannel)
	compileTestWrite(t, root, "channels/slack.test.ts", "throw new Error(\n"+
		"  \"channels/slack.test.ts must not be imported at managed runtime startup\"\n"+
		");\n")
	compileTestWrite(t, root, "channels/helper.ts", "export const SHARED_ON = [\"app_mention\"] as const;\n")
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root,
		"agent.ts", "identity.ts", "channels/helper.ts", "channels/slack.test.ts", "channels/slack.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	if !reflect.DeepEqual(summary.Channels, []string{filepath.FromSlash("channels/slack.ts")}) {
		t.Errorf("Channels = %v", summary.Channels)
	}
	channels := compileTestRead(t, filepath.Join(outDir, "_mda_channels.ts"))
	compileTestWant(t, channels, "from \"./channels/slack\"")
	compileTestWantNot(t, channels, "slack.test", "helper")
	for _, name := range []string{"channels/slack.test.ts", "channels/helper.ts"} {
		if !compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s is missing", name)
		}
	}
}

func TestCompileRequiresIdentityForIngressChannel(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "channels/slack.ts", compileTestSlackChannel)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "channels/slack.ts", "package.json")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")), "require a root identity")
}

func TestCompileRequiresIdentityForGithubChannel(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "channels/github.ts", "import { channels } from \"managed-deepagents\";\n"+
		"export const channel = channels.github({ onEvent: {} });\n")
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "channels/github.ts", "package.json")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")), "require a root identity")
}

func TestCompileWiresTypescriptHttpAppToLiveChannels(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	compileTestWrite(t, root, "channels/slack.ts", compileTestSlackChannel)
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "identity.ts", "channels/slack.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_channels.ts")),
		"collectChannels([", "from \"./channels/slack\"")

	auth := compileTestRead(t, filepath.Join(outDir, "_mda_auth.ts"))
	// Auth must load declared channel providers.
	compileTestWant(t, auth, "import \"./_mda_channels\";")
	compileTestWantNot(t, auth, "_mda_http")

	http := compileTestRead(t, filepath.Join(outDir, "_mda_http.ts"))
	compileTestWant(t, http,
		"buildManagedHttpApp({ identity, channels, root: fileURLToPath(new URL(\".\", import.meta.url)) })")
	// The HTTP module must not wire connectors when none are declared.
	compileTestWantNot(t, http, "_mda_connectors")
}

// Identity and the generated auth module.

func TestCompileRejectsIdentityThatOmitsAuth(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", "export const identity = defineIdentity();\n")
	project := compileTestProject(root, "agent.ts", "identity.ts")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, "build")),
		"must select authentication explicitly")
}

// Deploy leaves the Studio scheme on so LangSmith Studio and the CLI's
// schedule reconciliation can still reach the deployment. The runtime, not
// the manifest, is what stops a Studio principal reading other callers'
// threads.
func TestCompileForDeployKeepsStudioAuthEnabled(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	project := compileTestProject(root, "agent.ts", "identity.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestDeploy(project, outDir, DeployContext{Repo: "my-agent"})
	compileTestOK(t, summary, err)

	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, false, "auth", "disable_studio_auth")
}

func TestCompileWiresTypescriptIdentity(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", compileTestIdentity)
	project := compileTestProject(root, "agent.ts", "identity.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	// The entry imports the identity declaration and passes it to the runtime.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"import { identity } from \"./identity\";",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, identity, asyncSubagentGraphs }, runtime)",
	)
	// The thin custom-auth module is generated and delegates to the runtime.
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_auth.ts")),
		"import { buildManagedAuth } from \"managed-deepagents/runtime\";",
		"import { identity } from \"./identity\";",
		"export const auth = buildManagedAuth(identity);",
	)
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_http.ts")),
		"import { buildManagedHttpApp } from \"managed-deepagents/runtime\";",
		"export const app = buildManagedHttpApp({ identity });",
	)
	// langgraph.json points at the auth module and allowlists reserved headers.
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_auth.ts:auth", "auth", "path")
	compileTestJSONEq(t, manifest, "./_mda_http.ts:app", "http", "app")
	compileTestJSONEq(t, manifest, "middleware_first", "http", "middleware_order")
	// Local builds turn off the Studio auth scheme: the dev server grants that
	// identity on the `x-auth-scheme` header alone, with no credential check.
	compileTestJSONEq(t, manifest, true, "auth", "disable_studio_auth")
	compileTestJSONEq(t, manifest, []any{"x-mda-user-id"}, "http", "configurable_headers", "includes")
	// The identity module is carried over verbatim.
	if !compileTestExists(filepath.Join(outDir, "identity.ts")) {
		t.Error("identity.ts is missing")
	}
}

func TestCompileOmitsIdentityWiringWhenAbsent(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")), "identity")
	if compileTestExists(filepath.Join(outDir, "_mda_auth.ts")) {
		t.Error("_mda_auth.ts was generated")
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	for _, key := range []string{"auth", "http"} {
		if compileTestHas(manifest, key) {
			t.Errorf("langgraph.json has %s", key)
		}
	}
}

// Vendoring the managed runtime into the build.

func TestCompileVendorsTypescriptRuntimeIntoBuild(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	for _, name := range []string{"__runtime__/index.js", "__runtime__/runtime/index.js"} {
		if !compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s is missing", name)
		}
	}
}

// Managed dependencies and the lockfile.

const compileTestRuntimePackage = "{\n  \"name\": \"example\",\n  \"dependencies\": { \"managed-deepagents\": \"^0.0.2\" }\n}\n"

func TestCompileInjectsManagedStackAndProviderForTypescript(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"agent\", model: \"langsmith:moonshotai/kimi-k3\" });\n")
	compileTestWrite(t, root, "package.json",
		"{\n  \"name\": \"example\",\n  \"dependencies\": { \"managed-deepagents\": \"^0.0.2\", \"deepagents\": \"1.12.1\" }\n}\n")
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	// Runtime is an npm workspace package, not a `file:` dependency.
	if compileTestHas(manifest, "dependencies", "managed-deepagents") {
		t.Error("managed-deepagents is still a dependency")
	}
	compileTestJSONEq(t, manifest, []any{"__runtime__"}, "workspaces")
	compileTestJSONEq(t, manifest, true, "private")
	// Other author-declared packages are preserved.
	compileTestJSONEq(t, manifest, "1.12.1", "dependencies", "deepagents")
	// The managed runtime stack is injected as compatible ranges.
	compileTestJSONEq(t, manifest, "^1.3.2", "dependencies", "@langchain/core")
	compileTestJSONEq(t, manifest, "^1.4.18", "dependencies", "@langchain/langgraph")
	compileTestJSONEq(t, manifest, "^1.1.3", "dependencies", "@langchain/langgraph-checkpoint")
	compileTestJSONEq(t, manifest, "^1.13.0", "dependencies", "@langchain/langgraph-sdk")
	compileTestJSONEq(t, manifest, "^1.5.12", "dependencies", "langchain")
	compileTestJSONEq(t, manifest, "^13.0.2", "dependencies", "uuid")
	// The `langsmith:` provider uses the OpenAI integration package to speak
	// the LangSmith Gateway's OpenAI-compatible API.
	compileTestJSONEq(t, manifest, "^1.5.5", "dependencies", "@langchain/openai")
}

func TestCompileMaterializesAnNpmLockfileForTypescriptBuilds(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"agent\", model: \"openai:gpt-5.5\" });\n")
	compileTestWrite(t, root, "package.json", compileTestRuntimePackage)
	// Stale lockfile copied from the author's tree must not survive compile.
	compileTestWrite(t, root, "package-lock.json",
		"{\n  \"name\": \"example\",\n  \"lockfileVersion\": 3,\n  \"requires\": true,\n  \"packages\": {\n    \"\": {\n"+
			"      \"name\": \"example\",\n      \"dependencies\": {\n        \"managed-deepagents\": \"^0.0.2\"\n      }\n    }\n  }\n}\n")
	project := compileTestProject(root, "agent.ts", "package.json", "package-lock.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	lockfile := compileTestRead(t, filepath.Join(outDir, "package-lock.json"))
	// Compile must replace the author lockfile; the stale author packages
	// entry must not survive.
	compileTestWant(t, lockfile, "mda-test-stub")
	compileTestWantNot(t, lockfile, "\"managed-deepagents\": \"^0.0.2\"")
	if !compileTestIsFile(filepath.Join(outDir, ".mda-lock-input")) {
		t.Error(".mda-lock-input is missing")
	}
}

func TestCompileResolvesAuthoredLangchainAndMcpToolDependencies(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "import { authoredTool } from \"./tools/authored-tool\";\n"+
		"export const agent = defineDeepAgent({\n"+
		"  name: \"agent\",\n"+
		"  model: \"openai:gpt-5.5\",\n"+
		"  tools: [authoredTool],\n"+
		"});\n")
	compileTestWrite(t, root, "tools/authored-tool.ts", "import { BaseMessage } from \"@langchain/core/messages\";\n"+
		"import { MultiServerMCPClient } from \"@langchain/mcp-adapters\";\n"+
		"import { tool } from \"langchain\";\n"+
		"import { z } from \"zod\";\n"+
		"\n"+
		"void BaseMessage;\n"+
		"void MultiServerMCPClient;\n"+
		"export const authoredTool = tool(\n"+
		"  ({ query }) => query,\n"+
		"  { name: \"search\", schema: z.object({ query: z.string() }) },\n"+
		");\n")
	compileTestWrite(t, root, "package.json",
		"{\n  \"name\": \"example\",\n  \"dependencies\": { \"langchain\": \"1.5.10\" }\n}\n")
	project := compileTestProject(root, "agent.ts", "tools/authored-tool.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, "^1.3.2", "dependencies", "@langchain/core")
	compileTestJSONEq(t, manifest, "1.5.10", "dependencies", "langchain")
	compileTestJSONEq(t, manifest, compileTestMcpAdapterVersion(t), "dependencies", "@langchain/mcp-adapters")
	compileTestJSONEq(t, manifest, "^1.15.1", "dependencies", "deepagents")
	if !compileTestIsFile(filepath.Join(outDir, "package-lock.json")) {
		t.Error("package-lock.json is missing")
	}
}

func TestCompileForDeployStripsDevDependenciesBeforeLockfile(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"agent\", model: \"openai:gpt-5.5\" });\n")
	compileTestWrite(t, root, "package.json", `{
  "name": "example",
  "dependencies": { "managed-deepagents": "^0.0.2" },
  "devDependencies": { "vite": "^8.0.14", "wrangler": "^4.112.0" }
}
`)
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestDeploy(project, outDir, DeployContext{Repo: "example"})
	compileTestOK(t, summary, err)

	// A deploy build must not ship author UI tooling as installable deps.
	if compileTestHas(compileTestJSON(t, filepath.Join(outDir, "package.json")), "devDependencies") {
		t.Error("devDependencies survived")
	}
	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "package.json")), "vite")
	// The lockfile is stubbed in unit tests; the strip above is what keeps
	// vite out of a real `npm install --package-lock-only` input.
	if !compileTestIsFile(filepath.Join(outDir, "package-lock.json")) {
		t.Error("package-lock.json is missing")
	}
}

func TestFactoryTypescriptEvalInjectsOnlyExplicitOverrideProvider(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = () =>\n"+
		"  defineDeepAgent({ name: \"selected\", model: \"openai:gpt-5\" })\n"+
		";\n")
	compileTestWrite(t, root, "package.json", "{\"name\":\"example\",\"dependencies\":{}}\n")
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, "build")

	summary, err := compileTestEval(project, outDir, "anthropic:claude-sonnet-4-5")
	compileTestOK(t, summary, err)

	pkg := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	if !compileTestHas(pkg, "dependencies", "@langchain/anthropic") {
		t.Error("@langchain/anthropic is missing")
	}
	if compileTestHas(pkg, "dependencies", "@langchain/openai") {
		t.Error("@langchain/openai was injected")
	}
}

func TestEvalDependencyInjectionPrefersExplicitOverrideForTypescript(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "package.json", "{\"name\":\"example\",\"dependencies\":{}}\n")
	project := compileTestProject(root, "package.json")

	err := injectManagedDependencies(project, root, true, "openai:gpt-5-mini", "anthropic:claude-sonnet-4-5", false, AgentRuntimeAgentServer)
	if err != nil {
		t.Fatal(err)
	}

	pkg := compileTestJSON(t, filepath.Join(root, "package.json"))
	if !compileTestHas(pkg, "dependencies", "@langchain/anthropic") {
		t.Error("@langchain/anthropic is missing")
	}
	if compileTestHas(pkg, "dependencies", "@langchain/openai") {
		t.Error("@langchain/openai was injected")
	}
}

func TestCompileRespectsAnAuthorPinnedManagedDependency(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"agent\", model: \"openai:gpt-5.5\" });\n")
	// The author overrides the managed `langchain` range with an exact
	// version; compile must not clobber the author-declared version.
	compileTestWrite(t, root, "package.json",
		"{\n  \"name\": \"example\",\n  \"dependencies\": { \"langchain\": \"1.5.10\" }\n}\n")
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	// The author's version wins; the managed pin does not clobber it.
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, "1.5.10", "dependencies", "langchain")
}

func TestCompileSkipsProviderInjectionForUnreadableModels(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts",
		"const m = pickModel();\nexport const agent = defineDeepAgent({ name: \"agent\", model: m });\n")
	compileTestWrite(t, root, "package.json", "{\n  \"name\": \"example\",\n  \"dependencies\": {} \n}\n")
	project := compileTestProject(root, "agent.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	value, _ := compileTestLookup(compileTestJSON(t, filepath.Join(outDir, "package.json")), "dependencies")
	dependencies, ok := value.(map[string]any)
	if !ok {
		t.Fatalf("dependencies = %v", value)
	}
	// The managed runtime stack is still injected.
	if _, ok := dependencies["@langchain/core"]; !ok {
		t.Error("@langchain/core is missing")
	}
	// But no provider package is guessed when the model isn't a literal.
	for name := range dependencies {
		if strings.HasPrefix(name, "@langchain/openai") {
			t.Errorf("%s was injected", name)
		}
	}
}

// Durable memory.

func TestCompileWiresTypescriptMemory(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "memory.ts", "import { defineMemory } from \"managed-deepagents\";\n"+
		"export const memory = defineMemory({ scope: [{ type: \"agent\" }] });\n")
	project := compileTestProject(root, "agent.ts", "memory.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	// Agent memory does not require identity.
	if !summary.Memory.AgentEnabled() {
		t.Error("agent memory is off")
	}
	if summary.Memory.Declared == nil || summary.Memory.Declared.Path != "memory.ts" {
		t.Errorf("Memory.Declared = %+v", summary.Memory.Declared)
	}
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"import { memory } from \"./memory\";",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, memory, asyncSubagentGraphs }, runtime)",
	)
	// Carried over verbatim, like every other authored declaration.
	if !compileTestExists(filepath.Join(outDir, "memory.ts")) {
		t.Error("memory.ts is missing")
	}
}

// The Rust test also builds the Python declaration.
func TestCompilePreservesNamedMemoryPolicies(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({ name: 'agent', model: 'openai:gpt-5' });\n")
	compileTestWrite(t, root, "identity.ts", "export const identity = defineIdentity({ auth: 'backend' });\n")
	memorySource := "import { defineMemory as dm, memoryLayer } from 'managed-deepagents';\n" +
		"const allow = async () => { throw new Error('must not run at build time'); };\n" +
		"export const memory = dm({ agent: memoryLayer({ allow }), assistant: memoryLayer({ allow }), user: memoryLayer({ allow }) });\n"
	compileTestWrite(t, root, "memory.ts", memorySource)
	compileTestSetupRuntime(t, root)
	project := compileTestProject(root, "agent.ts", "identity.ts", "memory.ts")
	outDir := filepath.Join(root, "build")

	summary := compileTestBuild(t, project, outDir)

	if !summary.Memory.AgentEnabled() || !summary.Memory.AssistantEnabled() || !summary.Memory.UserEnabled() {
		t.Errorf("Memory = %+v", summary.Memory.Declared)
	}
	if got := compileTestRead(t, filepath.Join(outDir, "memory.ts")); got != memorySource {
		t.Errorf("memory.ts = %q", got)
	}
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts"))
	compileTestWant(t, entry,
		"import { memory } from \"./memory\";",
		"identity, memory, asyncSubagentGraphs }, runtime)",
	)
	compileTestWantNot(t, entry, "must not run at build time")
}

// The Rust test also builds the Python declaration.
func TestCompileAssistantMemoryNeedsNoIdentityOrSharedSeed(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({ name: 'agent', model: 'openai:gpt-5' });\n")
	memorySource := "export const memory = defineMemory({ assistant: memoryLayer() });\n"
	compileTestWrite(t, root, "memory.ts", memorySource)
	compileTestSetupRuntime(t, root)
	project := compileTestProject(root, "agent.ts", "memory.ts")
	outDir := filepath.Join(root, "build")

	summary := compileTestBuild(t, project, outDir)

	if !summary.Memory.AssistantEnabled() || summary.Memory.AgentEnabled() || summary.Memory.UserEnabled() {
		t.Errorf("Memory = %+v", summary.Memory.Declared)
	}
	if summary.Identity != nil {
		t.Errorf("Identity = %+v", summary.Identity)
	}
	if got := compileTestRead(t, filepath.Join(outDir, "memory.ts")); got != memorySource {
		t.Errorf("memory.ts = %q", got)
	}
	for _, name := range []string{"agent", "assistant"} {
		if compileTestExists(filepath.Join(root, ".mda/__contexthub__/memories", name, "AGENTS.md")) {
			t.Errorf("%s memory was seeded", name)
		}
	}
}

func TestCompileRejectsUserMemoryWithoutIdentity(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "memory.ts", "export const memory = defineMemory({ scope: [{ type: \"user\" }] });\n")
	project := compileTestProject(root, "agent.ts", "memory.ts")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, "build")),
		"user memory requires identity.ts")
}

// Browser use.

func TestCompileWiresTypescriptBrowserAndAddsStagehand(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "browser.ts", "export const browser = defineBrowser({ scope: \"user\" });\n")
	compileTestWrite(t, root, "package.json", compileTestEmptyPackage)
	project := compileTestProject(root, "agent.ts", "browser.ts", "package.json")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")),
		"import { browser } from \"./browser\";",
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, browser, asyncSubagentGraphs }, runtime)",
		// Async subagents run with the lead's browser.
		"compileManagedAgent(definition, config, { contextRoot, hasSkills, browser, asyncSubagent: \"general-purpose\" }, runtime)",
		// The handoff watcher's graph, beside the agent's.
		"export { browserHandoffWatcher as browser_handoff_watcher } from \"managed-deepagents/runtime\";",
	)
	manifest := compileTestJSON(t, filepath.Join(outDir, "langgraph.json"))
	compileTestJSONEq(t, manifest, "./_mda_entry.ts:browser_handoff_watcher", "graphs", "mda-browser-handoff")
	pkg := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, pkg, "4.5.0", "dependencies", "@browserbasehq/stagehand")
	compileTestJSONEq(t, pkg, "0.1.2", "dependencies", "stagehand-middleware")

	// Eval trials never get a browser, so they never install Stagehand.
	evalDir := filepath.Join(root, "eval")
	summary, err := compileTestEval(project, evalDir, "")
	compileTestOK(t, summary, err)
	compileTestWantNot(t, compileTestRead(t, filepath.Join(evalDir, "_mda_eval_entry.ts")), "browser")
	compileTestWantNot(t, compileTestRead(t, filepath.Join(evalDir, "langgraph.json")), "mda-browser-handoff")
	compileTestWantNot(t, compileTestRead(t, filepath.Join(evalDir, "package.json")), "stagehand")
}

func TestCompileIgnoresBrowserInTypescript(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "browser.py", "browser = None\n")
	project := compileTestProject(root, "agent.ts", "browser.py")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")), "browser")
}

func TestCompileOmitsMemoryWhenTheProjectDeclaresNone(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	if summary.Memory.AgentEnabled() || summary.Memory.UserEnabled() || summary.Memory.Declared != nil {
		t.Errorf("Memory = %+v", summary.Memory.Declared)
	}
	compileTestWantNot(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")), "memory")
}

func TestCompileKeepsMemoryOffTheGeneratedAuthModule(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", "export const identity = defineIdentity({ auth: \"backend\" });\n")
	compileTestWrite(t, root, "memory.ts", "export const memory = defineMemory({ scope: [{ type: \"agent\" }] });\n")
	project := compileTestProject(root, "agent.ts", "identity.ts", "memory.ts")
	outDir := filepath.Join(root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	// Auth takes identity only; memory mounts are wired through the graph entry.
	auth := compileTestRead(t, filepath.Join(outDir, "_mda_auth.ts"))
	compileTestWantNot(t, auth, "memory")
	compileTestWant(t, auth, "export const auth = buildManagedAuth(identity);")
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_entry.ts")), "import { memory } from \"./memory\";")
}

// Eval builds.

func TestCompileForEvalNeverMountsDeclaredMemory(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "memory.ts", "export const memory = defineMemory({ scope: [{ type: \"agent\" }] });\n")
	project := compileTestProject(root, "agent.ts", "memory.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestEval(project, outDir, "")
	compileTestOK(t, summary, err)

	// Harbor trials get no durable memory, declared or not.
	entry := compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.ts"))
	compileTestWant(t, entry, "compileManagedAgentForEval")
	compileTestWantNot(t, entry, "memory")
}

func TestCompileForEvalMountsTheProjectsSkills(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "skills/research-brief/SKILL.md",
		"---\nname: research-brief\ndescription: Write a brief.\n---\n")
	project := compileTestProject(root, "agent.ts", "skills/research-brief/SKILL.md")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestEval(project, outDir, "")
	summary = compileTestOK(t, summary, err)

	if !summary.HasSkills {
		t.Error("HasSkills is false")
	}
	// Harbor copies the artifact project into the trial workspace, so the trial
	// reads the same `skills/` tree carried into the build.
	if !compileTestIsFile(filepath.Join(outDir, "skills/research-brief/SKILL.md")) {
		t.Error("the skill is missing from the build")
	}
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.ts")),
		"const hasSkills = true;",
		"compileManagedAgentForEval(definition, config, { hasSkills })",
	)
}

func TestCompileForEvalMountsNoSkillsWithoutASkillsDirectory(t *testing.T) {
	root := compileTestAgentRoot(t)
	project := compileTestProject(root, "agent.ts")
	outDir := filepath.Join(root, ".mda", "build")

	summary, err := compileTestEval(project, outDir, "")
	summary = compileTestOK(t, summary, err)

	if summary.HasSkills {
		t.Error("HasSkills is true")
	}
	compileTestWant(t, compileTestRead(t, filepath.Join(outDir, "_mda_eval_entry.ts")), "const hasSkills = false;")
}

// Retired memory configuration.

func TestCompileRejectsTheRetiredDisableMemoryFlag(t *testing.T) {
	root := compileTestRoot(t)
	compileTestWrite(t, root, "agent.ts", "export const agent = defineDeepAgent({\n"+
		"  name: \"agent\",\n"+
		"  model: \"openai:gpt-5\",\n"+
		"  disableMemory: true,\n"+
		"});\n")
	project := compileTestProject(root, "agent.ts")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"no longer supported", "memory.ts")
}

func TestCompileRejectsTheRetiredIdentityMemoryAxis(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "identity.ts", "export const identity = defineIdentity({ scope: { memory: \"agent\" } });\n")
	project := compileTestProject(root, "agent.ts", "identity.ts")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"`scope.memory`", "memory.ts")
}

func TestCompileRejectsDynamicMemoryLayers(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "memory.ts", "const scope = process.env.MEMORY_LAYERS;\n"+
		"export const memory = defineMemory({ scope });\n")
	project := compileTestProject(root, "agent.ts", "memory.ts")

	// Deploy seeds from this value, so unresolvable scope fail the build
	// instead of quietly seeding (or dropping) durable memory.
	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"not a static literal", "Deploy seeds durable memory")
}

func TestCompileRejectsASpreadThatCanOverrideMemoryLayers(t *testing.T) {
	root := compileTestAgentRoot(t)
	compileTestWrite(t, root, "memory.ts", "const override = { scope: [{ type: \"agent\" }] };\n"+
		"export const memory = defineMemory({ scope: [], ...override });\n")
	project := compileTestProject(root, "agent.ts", "memory.ts")

	// Reading the literal would report "none" while the runtime mounts agent
	// memory, so the build refuses rather than seeding the wrong tree.
	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(root, ".mda", "build")),
		"not a static literal", "spread")
}

// Local packages outside the project root.

// compileTestLocalPackageProject is `ts_project_with_local_package`: an `app`
// project beside a `dep` package it names with dependency.
func compileTestLocalPackageProject(t *testing.T, dependency string) (workspace string, project *Project) {
	t.Helper()
	workspace = t.TempDir()
	root := filepath.Join(workspace, "app")
	compileTestSetupRuntime(t, root)
	compileTestWrite(t, root, "agent.ts", compileTestAgentSource)
	compileTestWrite(t, root, "package.json",
		`{"name":"app","dependencies":{"managed-deepagents":"^0.0.2","dep":"`+dependency+`"}}`)
	compileTestWrite(t, workspace, "dep/package.json",
		`{"name":"dep","version":"1.0.0","main":"index.js","dependencies":{"zod":"^3.0.0"},"devDependencies":{"vitest":"^3.0.0"}}`)
	compileTestWrite(t, workspace, "dep/index.js", "export const helper = () => 1;\n")
	compileTestWrite(t, workspace, "dep/node_modules/zod/index.js", "")
	compileTestWrite(t, workspace, "dep/.env", "SECRET=1\n")
	return workspace, compileTestProject(root, "agent.ts", "package.json")
}

func compileTestWorkspaces(t *testing.T, manifest any) any {
	t.Helper()
	workspaces, ok := compileTestLookup(manifest, "workspaces")
	if !ok {
		t.Fatalf("no workspaces in %v", manifest)
	}
	return workspaces
}

func TestCompileVendorsATypescriptLocalPackageAsAWorkspace(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "file:../dep")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	for _, name := range []string{"__local__/dep/index.js", "__local__/dep/package.json"} {
		if !compileTestIsFile(filepath.Join(outDir, name)) {
			t.Errorf("%s is missing", name)
		}
	}
	for _, name := range []string{"__local__/dep/node_modules", "__local__/dep/.env"} {
		if compileTestExists(filepath.Join(outDir, name)) {
			t.Errorf("%s was copied", name)
		}
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	if compileTestHas(manifest, "dependencies", "dep") {
		t.Error("dep is still a dependency")
	}
	if !compileTestContainsValue(compileTestWorkspaces(t, manifest), "__local__/dep") {
		t.Errorf("workspaces = %v", compileTestWorkspaces(t, manifest))
	}
}

func TestCompileVendorsAPnpmLinkLocalPackageAsAWorkspace(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "link:../dep")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	if !compileTestIsFile(filepath.Join(outDir, "__local__/dep/index.js")) {
		t.Error("__local__/dep/index.js is missing")
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	if compileTestHas(manifest, "dependencies", "dep") {
		t.Error("dep is still a dependency")
	}
	if !compileTestContainsValue(compileTestWorkspaces(t, manifest), "__local__/dep") {
		t.Errorf("workspaces = %v", compileTestWorkspaces(t, manifest))
	}
}

func TestCompileForDeployStripsDevDependenciesFromTypescriptLocalPackages(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "file:../dep")
	outDir := filepath.Join(project.Root, ".mda", "build")

	summary, err := compileTestDeploy(project, outDir, DeployContext{Repo: "app"})
	compileTestOK(t, summary, err)

	manifest := compileTestJSON(t, filepath.Join(outDir, "__local__/dep/package.json"))
	if compileTestHas(manifest, "devDependencies") {
		t.Error("devDependencies survived")
	}
	compileTestJSONEq(t, manifest, "^3.0.0", "dependencies", "zod")
}

func TestCompileLeavesTypescriptLocalPackagesInsideTheProjectAlone(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "file:./packages/dep")
	compileTestWrite(t, project.Root, "packages/dep/package.json", `{"name":"dep","version":"1.0.0"}`)
	project.Files = append(project.Files, filepath.FromSlash("packages/dep/package.json"))
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	if compileTestExists(filepath.Join(outDir, "__local__")) {
		t.Error("__local__ was created")
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, "file:./packages/dep", "dependencies", "dep")
}

func TestCompileRejectsAMissingLocalPackage(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "file:../missing")

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(project.Root, ".mda", "build")),
		"`dep`", "../missing")
}

func TestCompileVendorsNestedTypescriptLocalPackagesAsWorkspaces(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, workspace, "dep/package.json",
		`{"name":"dep","version":"1.0.0","dependencies":{"zod":"^3.0.0","other":"file:../other"}}`)
	compileTestWrite(t, workspace, "other/package.json", `{"name":"other","version":"1.0.0","main":"index.js"}`)
	compileTestWrite(t, workspace, "other/index.js", "export const other = 1;\n")
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	if !compileTestIsFile(filepath.Join(outDir, "__local__/other/index.js")) {
		t.Error("__local__/other/index.js is missing")
	}
	workspaces := compileTestWorkspaces(t, compileTestJSON(t, filepath.Join(outDir, "package.json")))
	for _, name := range []string{"__local__/dep", "__local__/other"} {
		if !compileTestContainsValue(workspaces, name) {
			t.Errorf("workspaces = %v, missing %s", workspaces, name)
		}
	}
	dep := compileTestJSON(t, filepath.Join(outDir, "__local__/dep/package.json"))
	if compileTestHas(dep, "dependencies", "other") {
		t.Error("other is still a dependency of dep")
	}
	compileTestJSONEq(t, dep, "^3.0.0", "dependencies", "zod")
}

func TestCompileCopiesASharedLocalPackageOnce(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, project.Root, "package.json",
		`{"name":"app","dependencies":{"dep":"file:../dep","other":"file:../other"}}`)
	compileTestWrite(t, workspace, "dep/package.json",
		`{"name":"dep","version":"1.0.0","dependencies":{"other":"file:../other"}}`)
	compileTestWrite(t, workspace, "other/package.json", `{"name":"other"}`)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, []any{"__runtime__", "__local__/dep", "__local__/other"}, "workspaces")
}

func TestCompileRejectsTwoLocalPackagesWithTheSameName(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, workspace, "dep/package.json",
		`{"name":"dep","version":"1.0.0","dependencies":{"dep":"file:../copy"}}`)
	compileTestWrite(t, workspace, "copy/package.json", `{"name":"dep"}`)

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(project.Root, ".mda", "build")), "`dep`")
}

func TestCompileRejectsALocalPackageDeclaredUnderAnotherName(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, workspace, "dep/package.json", `{"name":"@acme/actual","version":"1.0.0","main":"index.js"}`)

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(project.Root, ".mda", "build")),
		"`dep`", "`@acme/actual`")
}

func TestCompileRejectsAProjectPackageThatDeclaresAPackageOutsideTheProject(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:./packages/dep")
	compileTestWrite(t, project.Root, "packages/dep/package.json",
		`{"name":"dep","version":"1.0.0","dependencies":{"shared":"file:../../../shared"}}`)
	compileTestWrite(t, workspace, "shared/package.json", `{"name":"shared"}`)
	project.Files = append(project.Files, filepath.FromSlash("packages/dep/package.json"))

	compileTestWant(t, compileTestBuildError(t, project, filepath.Join(project.Root, ".mda", "build")),
		"`shared`", filepath.FromSlash("packages/dep"))
}

func TestCompileRefreshRecopiesLocalPackagesAndPrunesRemovedFiles(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	outDir := filepath.Join(project.Root, ".mda", "build")
	compileTestWrite(t, workspace, "dep/extra.js", "export {};\n")
	compileTestBuild(t, project, outDir)
	if !compileTestIsFile(filepath.Join(outDir, "__local__/dep/extra.js")) {
		t.Error("__local__/dep/extra.js is missing")
	}

	if err := os.Remove(filepath.Join(workspace, "dep/extra.js")); err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, workspace, "dep/index.js", "export const helper = () => 2;\n")
	summary, err := compileTestRefresh(project, outDir)
	compileTestOK(t, summary, err)

	if compileTestExists(filepath.Join(outDir, "__local__/dep/extra.js")) {
		t.Error("__local__/dep/extra.js survived the refresh")
	}
	if got := compileTestRead(t, filepath.Join(outDir, "__local__/dep/index.js")); got != "export const helper = () => 2;\n" {
		t.Errorf("__local__/dep/index.js = %q", got)
	}
}

func TestCompileWarnsAboutTypescriptImportsOutsideTheProject(t *testing.T) {
	_, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, project.Root, "agent.ts", "import { helper } from \"../dep/helper\";\n"+
		"import type { Shape } from \"../dep/types\";\n"+
		"import { local } from \"./local\";\n"+
		"export const agent = defineDeepAgent({ name: \"agent\", model: \"openai:gpt-5\" });\n")
	outDir := filepath.Join(project.Root, ".mda", "build")

	summary := compileTestBuild(t, project, outDir)

	var outside []string
	for _, warning := range summary.Warnings {
		if strings.Contains(warning, "outside the project") {
			outside = append(outside, warning)
		}
	}
	if len(outside) != 1 {
		t.Fatalf("warnings = %q", summary.Warnings)
	}
	compileTestWant(t, outside[0], "agent.ts", "../dep/helper")
}

func TestCompileLeavesALocalRuntimeDependencyToTheVendoredRuntime(t *testing.T) {
	workspace, project := compileTestLocalPackageProject(t, "file:../dep")
	compileTestWrite(t, project.Root, "package.json",
		`{"name":"app","dependencies":{"managed-deepagents":"file:../runtime"}}`)
	compileTestWrite(t, workspace, "runtime/package.json", `{"name":"managed-deepagents","version":"0.0.0"}`)
	outDir := filepath.Join(project.Root, ".mda", "build")

	compileTestBuild(t, project, outDir)

	if compileTestExists(filepath.Join(outDir, "__local__")) {
		t.Error("__local__ was created")
	}
	manifest := compileTestJSON(t, filepath.Join(outDir, "package.json"))
	compileTestJSONEq(t, manifest, []any{"__runtime__"}, "workspaces")
}
