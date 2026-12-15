package mda

// Port of the tests in crates/mda/src/init/mod.rs, and of the `mda init`
// tests in cli.rs that are about what the command does. The Rust cases that
// seed `.env` with a LangSmith key have no counterpart here (see
// init_env_test.go).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

const initTestVersion = "1.2.3"

// initTestBlueprint is the project `mda init myAgent` asks for.
func initTestBlueprint(language Language) *Blueprint {
	blueprint := NewBlueprint("myAgent", language)
	return &blueprint
}

// scaffoldMyAgent scaffolds blueprint as myAgent in a new directory.
func scaffoldMyAgent(t *testing.T, blueprint *Blueprint) (string, InitSummary) {
	t.Helper()
	t.Setenv(RuntimeVersionEnv, initTestVersion)
	dir := filepath.Join(t.TempDir(), "myAgent")
	summary, err := scaffold(dir, "myAgent", blueprint)
	if err != nil {
		t.Fatal(err)
	}
	return dir, summary
}

func readInitFile(t *testing.T, parts ...string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(parts...))
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func wantContains(t *testing.T, label, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not contain %q:\n%s", label, want, text)
		}
	}
}

func wantLacks(t *testing.T, label, text string, unwanted ...string) {
	t.Helper()
	for _, bad := range unwanted {
		if strings.Contains(text, bad) {
			t.Errorf("%s contains %q:\n%s", label, bad, text)
		}
	}
}

func missing(path string) bool {
	_, err := os.Stat(path)
	return errors.Is(err, os.ErrNotExist)
}

func TestCodingAgentPromptInstallsAndFollowsTheSkillFromTheProjectRoot(t *testing.T) {
	want := "Build out my agent using the managed-deep-agents skill:\nnpx skills add langchain-ai/langchain-skills --skill managed-deep-agents --yes\n\nIf npx isn't installed, use the skill directly from:\nhttps://github.com/langchain-ai/langchain-skills/blob/main/config/skills/managed-deep-agents/SKILL.md"
	if CodingAgentPrompt != want {
		t.Fatalf("%q", CodingAgentPrompt)
	}
}

func wantSharedReadme(t *testing.T, readme string) {
	t.Helper()
	wantContains(t, "README.md", readme,
		"# myAgent",
		"mda deploy --name myAgent-dev --agent-server-type serverless",
		"delete `sandbox/` to opt out",
		"Add `sandbox/setup.sh`",
		"mda evals init -i\n",
		"evals/<task>/",
		"evals/<task>/identity.json",
		"non-empty `user.id`",
		"every Harbor job start",
		"PowerShell on native Windows",
		"preserves your edits",
		"uv run --python 3.12 --with 'harbor[langsmith]==0.21.0' harbor view .mda/evals/jobs",
	)
	wantLacks(t, "README.md", readme, "--deployment-type serverless", "missing or stale eval artifact", "mda evals compile")
}

func TestScaffoldCreatesTypeScriptProject(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(TypeScript))

	agent := readInitFile(t, dir, "agent.ts")
	// Imports the published package, not the build-only vendored runtime
	// directory, so the scaffold runs as-is after `npm install`.
	wantContains(t, "agent.ts", agent, "defineDeepAgent", "name: \"myAgent\"", "from \"managed-deepagents\"")
	// The system prompt is managed: the scaffold never wires it manually.
	wantLacks(t, "agent.ts", agent, "__runtime__", "__MDA_AGENT_NAME__", "systemPrompt", "instructions.md")

	wantContains(t, "instructions.md", readInitFile(t, dir, "instructions.md"), "You are a helpful assistant.")

	sandbox := readInitFile(t, dir, "sandbox", "index.ts")
	wantContains(t, "sandbox/index.ts", sandbox, "defineSandbox(", "from \"managed-deepagents\"", "sandbox/setup.sh")
	if !missing(filepath.Join(dir, "sandbox", "setup.sh")) {
		t.Error("sandbox/setup.sh was written")
	}

	manifestText := readInitFile(t, dir, "package.json")
	wantContains(t, "package.json", manifestText, "\"name\": \"myAgent\"")
	var manifest struct {
		Dependencies    map[string]string `json:"dependencies"`
		DevDependencies map[string]string `json:"devDependencies"`
	}
	if err := json.Unmarshal([]byte(manifestText), &manifest); err != nil {
		t.Fatal(err)
	}
	if got := manifest.Dependencies["managed-deepagents"]; got != initTestVersion {
		t.Errorf("managed-deepagents = %q", got)
	}
	if got := manifest.DevDependencies["@types/node"]; got != "^26.1.1" {
		t.Errorf("@types/node = %q", got)
	}

	var tsconfig struct {
		CompilerOptions struct {
			Strict           bool   `json:"strict"`
			ModuleResolution string `json:"moduleResolution"`
			NoEmit           bool   `json:"noEmit"`
		} `json:"compilerOptions"`
		Include []string `json:"include"`
	}
	if err := json.Unmarshal([]byte(readInitFile(t, dir, "tsconfig.json")), &tsconfig); err != nil {
		t.Fatal(err)
	}
	options := tsconfig.CompilerOptions
	if !options.Strict || options.ModuleResolution != "Bundler" || !options.NoEmit || len(tsconfig.Include) != 1 || tsconfig.Include[0] != "**/*.ts" {
		t.Errorf("tsconfig = %+v", tsconfig)
	}

	readme := readInitFile(t, dir, "README.md")
	wantSharedReadme(t, readme)
	wantContains(t, "README.md", readme, "npm install", "sandbox/index.ts")
	if !missing(filepath.Join(dir, "evals")) {
		t.Error("evals/ was written")
	}
}

func TestScaffoldCreatesPythonProject(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(Python))

	agent := readInitFile(t, dir, "agent.py")
	// Imports the published package, not the build-only vendored runtime
	// directory, so the scaffold runs as-is after `uv sync`.
	wantContains(t, "agent.py", agent, "define_deep_agent", "name=\"myAgent\"", "from managed_deepagents import")
	// The system prompt is managed: the scaffold never wires it manually.
	wantLacks(t, "agent.py", agent, "__runtime__", "__MDA_AGENT_NAME__", "system_prompt", "instructions.md")

	sandbox := readInitFile(t, dir, "sandbox", "__init__.py")
	// The template must preserve a real Python module docstring.
	if !strings.HasPrefix(sandbox, `"""`) {
		t.Error("sandbox/__init__.py must start with a triple-quoted docstring")
	}
	wantContains(t, "sandbox/__init__.py", sandbox, "define_sandbox(", "from managed_deepagents import", "sandbox/setup.sh")
	if !missing(filepath.Join(dir, "sandbox", "setup.sh")) {
		t.Error("sandbox/setup.sh was written")
	}

	manifest := readInitFile(t, dir, "pyproject.toml")
	wantContains(t, "pyproject.toml", manifest,
		"[tool.mda]\npython-version = \"3.14\"\n", "name = \"myAgent\"", "managed-deepagents=="+initTestVersion)

	readme := readInitFile(t, dir, "README.md")
	wantSharedReadme(t, readme)
	wantContains(t, "README.md", readme, "uv sync", "sandbox/__init__.py")
	if !missing(filepath.Join(dir, "evals")) {
		t.Error("evals/ was written")
	}
}

// Without a launcher there is no runtime version to pin, so the manifests ask
// for the newest release. The Rust CLI always has a version.
func TestScaffoldLeavesTheRuntimeUnpinnedWithoutALauncherVersion(t *testing.T) {
	t.Setenv(RuntimeVersionEnv, "")
	if manifest := packageJSON("myAgent"); !strings.Contains(manifest, "    \"managed-deepagents\": \"latest\"\n") {
		t.Errorf("package.json:\n%s", manifest)
	}
	if manifest := pyprojectTOML("myAgent"); !strings.Contains(manifest, "dependencies = [\n    \"managed-deepagents\"\n]\n") {
		t.Errorf("pyproject.toml:\n%s", manifest)
	}
}

func TestScaffoldWritesAgentsMDForAPythonProject(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(Python))
	agents := readInitFile(t, dir, "AGENTS.md")
	if !strings.HasPrefix(agents, "# myAgent\n") {
		t.Errorf("%s", agents)
	}
	wantContains(t, "AGENTS.md", agents,
		"`agent.py` defines the agent",
		"- `uv sync` installs dependencies.",
		"Docs: https://docs.langchain.com/langsmith/python/managed-deep-agents-quickstart",
		"- `mda --help` lists the other commands",
		"Don't run `mda deploy` unless the user asks you to.",
	)
	wantLacks(t, "AGENTS.md", agents, "__MDA_")
	wantContains(t, "README.md", readInitFile(t, dir, "README.md"), "AGENTS.md")
}

func TestScaffoldWritesAgentsMDForATypeScriptProject(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(TypeScript))
	agents := readInitFile(t, dir, "AGENTS.md")
	wantContains(t, "AGENTS.md", agents,
		"`agent.ts` defines the agent",
		"- `npm install` installs dependencies.",
		"Docs: https://docs.langchain.com/langsmith/javascript/managed-deep-agents-quickstart",
	)
	wantLacks(t, "AGENTS.md", agents, "__MDA_")
}

func TestScaffoldWritesDocumentedEnvFile(t *testing.T) {
	// The shell's key is not copied into the project.
	t.Setenv("LANGSMITH_API_KEY", "ls-secret")
	t.Setenv("LANGCHAIN_API_KEY", "ls-retired")
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(TypeScript))
	env := readInitFile(t, dir, ".env")
	// The required key is present but left empty, and the default model's
	// key is the one line left to fill in.
	wantContains(t, ".env", env, "LANGSMITH_API_KEY=\n", "\nOPENAI_API_KEY=\n", "# ANTHROPIC_API_KEY=")
	wantLacks(t, ".env", env, "# OPENAI_API_KEY=", "ls-secret", "ls-retired")
}

func TestCreatedMessageIsPlainWhenColorsAreDisabled(t *testing.T) {
	if got := createdLine("my-agent", false); got != "│  Created my-agent/\n│" {
		t.Fatalf("%q", got)
	}
}

func TestHandoffContinuationIsASingleBarLine(t *testing.T) {
	if got := handoffContinuationLine(false); got != "│\n" {
		t.Fatalf("%q", got)
	}
}

func TestPromptedProjectNameTrimsAValidName(t *testing.T) {
	name, err := normalizePromptedProjectName(t.TempDir(), "  my-agent  ")
	if err != nil || name != "my-agent" {
		t.Fatalf("%q, %v", name, err)
	}
}

func TestPromptedProjectNameRejectsAnInvalidAgentName(t *testing.T) {
	_, err := normalizePromptedProjectName(t.TempDir(), "not/a/name")
	if err == nil || !strings.Contains(err.Error(), "is not a valid agent name") {
		t.Fatalf("err = %v", err)
	}
}

func TestPromptedProjectNameRejectsAnExistingDestination(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "my-agent"), 0o755); err != nil {
		t.Fatal(err)
	}
	_, err := normalizePromptedProjectName(root, "my-agent")
	if err == nil || !strings.Contains(err.Error(), "destination") || !strings.Contains(err.Error(), "choose another name") {
		t.Fatalf("err = %v", err)
	}
}

func TestInitErrorsWhenDestinationExists(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "myAgent")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "agent.ts"), []byte("export const agent = 1;"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := InitProject(root, initTestBlueprint(TypeScript))
	want := "destination " + dir + " already exists; remove it or run `mda init` with another name"
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %s", err, want)
	}
	if err := ValidateProjectTarget(root, "myAgent"); err == nil || err.Error() != want {
		t.Fatalf("ValidateProjectTarget: %v", err)
	}
}

func TestInitErrorsOnEmptyName(t *testing.T) {
	blueprint := NewBlueprint("  ", Python)
	_, err := InitProject(t.TempDir(), &blueprint)
	if err == nil || err.Error() != "project name must not be empty" {
		t.Fatalf("err = %v", err)
	}
}

func TestInitRejectsInvalidAgentNamesBeforeCreatingAnything(t *testing.T) {
	root := t.TempDir()
	blueprint := NewBlueprint("1bad", TypeScript)
	_, err := InitProject(root, &blueprint)
	want := `project name "1bad" is not a valid agent name; use [a-zA-Z][a-zA-Z0-9_-]* (e.g. my-agent)`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v", err)
	}
	if !missing(filepath.Join(root, "1bad")) {
		t.Error("a rejected name must not leave a directory behind")
	}
}

func TestScaffoldRejectsInvalidAgentName(t *testing.T) {
	blueprint := NewBlueprint("1bad", TypeScript)
	_, err := scaffold(filepath.Join(t.TempDir(), "1bad"), "1bad", &blueprint)
	if err == nil || !strings.Contains(err.Error(), "not a valid agent name") {
		t.Fatalf("err = %v", err)
	}
}

func TestScaffoldWritesSkillsAndRefusesPathsOutsideThem(t *testing.T) {
	root := t.TempDir()
	skill := func(path string) map[string]map[string]string {
		return map[string]map[string]string{"triage": {path: "# Triage"}}
	}

	requested := initTestBlueprint(Python)
	requested.Skills = skill("refs/SKILL.md")
	dir := filepath.Join(root, "myAgent")
	if _, err := scaffold(dir, "myAgent", requested); err != nil {
		t.Fatal(err)
	}
	if got := readInitFile(t, dir, "skills", "triage", "refs", "SKILL.md"); got != "# Triage" {
		t.Errorf("skill = %q", got)
	}

	for _, path := range []string{"../../agent.py", "/etc/passwd", "refs/../../x"} {
		escaping := initTestBlueprint(Python)
		escaping.Skills = skill(path)
		other := filepath.Join(root, "other")
		_, err := scaffold(other, "other", escaping)
		if err == nil || !strings.Contains(err.Error(), "refusing to write skill file triage/"+path+" outside skills/triage/") {
			t.Errorf("%s: err = %v", path, err)
		}
		if !missing(filepath.Join(other, "agent.py")) {
			t.Errorf("%s: files were written", path)
		}
	}
}

func TestScaffoldWritesTheRequestedInstructions(t *testing.T) {
	requested := initTestBlueprint(TypeScript)
	text := "  You triage inbound support tickets.  "
	requested.Instructions = &text
	dir, _ := scaffoldMyAgent(t, requested)
	if got := readInitFile(t, dir, "instructions.md"); got != "  You triage inbound support tickets.\n" {
		t.Fatalf("%q", got)
	}
}

func TestIdentityScaffoldsLangsmithAPIKeyAuthForTypeScript(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(TypeScript))
	identity := readInitFile(t, dir, "identity.ts")
	wantContains(t, "identity.ts", identity, "auth.langsmithApiKey()")
	wantLacks(t, "identity.ts", identity, "scope:")
}

func TestIdentityScaffoldsLangsmithAPIKeyAuthForPython(t *testing.T) {
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(Python))
	identity := readInitFile(t, dir, "identity.py")
	wantContains(t, "identity.py", identity, "auth.langsmith_api_key()")
	wantLacks(t, "identity.py", identity, "scope=")
	wantContains(t, "README.md", readInitFile(t, dir, "README.md"), "managed authentication")
}

func TestDefaultScaffoldedIdentityDoesNotNeedTheIngressSecret(t *testing.T) {
	for _, language := range []Language{TypeScript, Python} {
		t.Run(language.String(), func(t *testing.T) {
			if language == Python {
				needPython(t)
			}
			dir, _ := scaffoldMyAgent(t, initTestBlueprint(language))
			entry := language.ident("identity.ts", "identity.py")
			if _, err := os.Stat(filepath.Join(dir, entry)); err != nil {
				t.Fatalf("missing %s", entry)
			}
			project := &Project{Root: dir, Language: language, AgentFile: entry, Files: []string{entry}}
			needs, err := IdentityRequiresIngressSecret(project)
			if err != nil {
				t.Fatal(err)
			}
			if needs {
				t.Error("identity should use LangSmith API-key auth")
			}
		})
	}
}

func TestScaffoldDefinesTheAgentWithTheRequestedModel(t *testing.T) {
	requested := initTestBlueprint(Python)
	model := "anthropic:claude-sonnet-4-5"
	requested.Model = &model
	dir, _ := scaffoldMyAgent(t, requested)
	agent := readInitFile(t, dir, "agent.py")
	wantContains(t, "agent.py", agent, `model="anthropic:claude-sonnet-4-5"`)
	wantLacks(t, "agent.py", agent, "__MDA_MODEL__")
}

func TestScaffoldRejectsAModelThatWouldBreakTheAgentFile(t *testing.T) {
	requested := initTestBlueprint(TypeScript)
	model := `openai:gpt", tools: []`
	requested.Model = &model
	dir := filepath.Join(t.TempDir(), "myAgent")
	_, err := scaffold(dir, "myAgent", requested)
	want := `model "openai:gpt\", tools: []" contains characters that cannot be written into an agent file`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v", err)
	}
	if !missing(dir) {
		t.Error("a rejected model must not leave files behind")
	}
}

func TestScaffoldLeavesOutTheSandboxAndEvalsByDefault(t *testing.T) {
	requested := initTestBlueprint(TypeScript)
	requested.Sandbox = false
	dir, summary := scaffoldMyAgent(t, requested)
	if !missing(filepath.Join(dir, "sandbox")) || !missing(filepath.Join(dir, "evals")) {
		t.Error("sandbox/ or evals/ was written")
	}
	for _, file := range summary.Files {
		relative, err := filepath.Rel(dir, file)
		if err != nil || strings.HasPrefix(relative, "sandbox") || strings.HasPrefix(relative, "evals") {
			t.Errorf("summary lists %s", file)
		}
	}
	readme := readInitFile(t, dir, "README.md")
	wantContains(t, "README.md", readme, "This project has no sandbox", "initialize the Harbor eval workspace")
	wantLacks(t, "README.md", readme, "delete `sandbox/` to opt out")
}

func TestScaffoldWritesTheRequestedMemory(t *testing.T) {
	for _, tc := range []struct {
		choice   MemoryChoice
		language Language
		file     string
		want     string
	}{
		{MemoryChoiceAgent, TypeScript, "memory.ts", "export const memory = defineMemory({ agent: memoryLayer() });\n"},
		{MemoryChoiceNone, TypeScript, "memory.ts", "export const memory = defineMemory({});\n"},
		{MemoryChoiceAgent, Python, "memory.py", "memory = define_memory(agent=MemoryLayer())\n"},
		{MemoryChoiceNone, Python, "memory.py", "memory = define_memory()\n"},
	} {
		requested := initTestBlueprint(tc.language)
		requested.Memory = &tc.choice
		dir, _ := scaffoldMyAgent(t, requested)
		if memory := readInitFile(t, dir, tc.file); !strings.HasSuffix(memory, tc.want) {
			t.Errorf("%s %s:\n%s", tc.choice, tc.file, memory)
		}
		wantContains(t, "README.md", readInitFile(t, dir, "README.md"), "durable memory (`"+string(tc.choice)+"` layer)")
	}
	dir, _ := scaffoldMyAgent(t, initTestBlueprint(Python))
	if !missing(filepath.Join(dir, "memory.py")) {
		t.Error("memory.py was written without a choice")
	}
}

func TestProjectNameUsesFinalPathComponent(t *testing.T) {
	dir := rustPathJoin(t.TempDir(), "./hahah")
	if name, err := projectNameFromPath(dir, "./hahah"); err != nil || name != "hahah" {
		t.Fatalf("%q, %v", name, err)
	}
}

func TestRustFileName(t *testing.T) {
	separator := string(filepath.Separator)
	for _, tc := range []struct {
		path string
		want string
		ok   bool
	}{
		{"a" + separator + "b", "b", true},
		{"a" + separator + "b" + separator, "b", true},
		{"a" + separator + "b" + separator + ".", "b", true},
		{"a" + separator + "." + separator + "b", "b", true},
		{"a" + separator + "..", "", false},
		{separator, "", false},
		{".", "", false},
		{"", "", false},
		{"name", "name", true},
	} {
		if got, ok := rustFileName(tc.path); got != tc.want || ok != tc.ok {
			t.Errorf("rustFileName(%q) = %q, %v; want %q, %v", tc.path, got, ok, tc.want, tc.ok)
		}
	}
	_, err := projectNameFromPath(rustPathJoin("root", ".."), "..")
	if err == nil || err.Error() != `project name ".." must include a directory name` {
		t.Errorf("err = %v", err)
	}
}

func initWithChannels(t *testing.T, language Language, kinds ...ChannelKind) InitSummary {
	t.Helper()
	t.Setenv(RuntimeVersionEnv, initTestVersion)
	requested := initTestBlueprint(language)
	for _, kind := range kinds {
		requested.Channels = append(requested.Channels, DefaultInitChannel(kind))
	}
	summary, err := InitProject(t.TempDir(), requested)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func countFilesEnding(summary InitSummary, suffix string) int {
	count := 0
	for _, file := range summary.Files {
		if strings.HasSuffix(filepath.ToSlash(file), "/"+suffix) {
			count++
		}
	}
	return count
}

func TestInitWithoutChannelsDoesNotCreateAChannelsDirectory(t *testing.T) {
	summary := initWithChannels(t, TypeScript)
	if !missing(filepath.Join(summary.Root, "channels")) || countFilesEnding(summary, "channels/slack.ts") != 0 {
		t.Error("channels/ was written")
	}
}

func TestInitWithSlackChannelWritesThePythonChannelFile(t *testing.T) {
	summary := initWithChannels(t, Python, ChannelSlack)
	if countFilesEnding(summary, "channels/slack.py") != 1 {
		t.Errorf("files = %v", summary.Files)
	}
	wantContains(t, "channels/slack.py", readInitFile(t, summary.Root, "channels", "slack.py"), "channel = channels.slack()")
	wantContains(t, "README.md", readInitFile(t, summary.Root, "README.md"), "channels/slack.py")
}

func TestInitWithSlackChannelWritesTheTypeScriptChannelFile(t *testing.T) {
	summary := initWithChannels(t, TypeScript, ChannelSlack)
	wantContains(t, "channels/slack.ts", readInitFile(t, summary.Root, "channels", "slack.ts"), "export const channel = channels.slack({});")
}

func TestInitWithGitHubChannelWritesTheChannelFileAndReadmeEntry(t *testing.T) {
	summary := initWithChannels(t, TypeScript, ChannelGitHub)
	wantContains(t, "channels/github.ts", readInitFile(t, summary.Root, "channels", "github.ts"), "export const channel = channels.github({")
	if countFilesEnding(summary, "channels/github.ts") != 1 {
		t.Errorf("files = %v", summary.Files)
	}
	wantContains(t, "README.md", readInitFile(t, summary.Root, "README.md"), "channels/github.ts")
}

func TestInitDedupesARepeatedSlackChannel(t *testing.T) {
	summary := initWithChannels(t, Python, ChannelSlack, ChannelSlack)
	if count := countFilesEnding(summary, "channels/slack.py"); count != 1 {
		t.Errorf("channels/slack.py listed %d times", count)
	}
}

func TestDeployStepsFollowEveryNonAgentOutcome(t *testing.T) {
	for outcome, want := range map[HandoffOutcome]bool{
		HandoffStarted:               false,
		HandoffInstalledNeedsRestart: false,
		HandoffPromptShown:           true,
		HandoffCancelled:             true,
	} {
		if got := shouldShowDeploySteps(outcome); got != want {
			t.Errorf("shouldShowDeploySteps(%v) = %v", outcome, got)
		}
	}
}

func TestInitReadsInstructionsFromAFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "prompt.md")
	if err := os.WriteFile(file, []byte("You answer questions about our docs.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prompt, err := initInstructions(nil, &file, nil)
	if err != nil || prompt == nil || *prompt != "You answer questions about our docs.\n" {
		t.Fatalf("%v, %v", prompt, err)
	}

	typed, dash := "typed", "-"
	if prompt, _ := initInstructions(&typed, &file, nil); prompt == nil || *prompt != "typed" {
		t.Errorf("--instructions did not win: %v", prompt)
	}
	if prompt, err := initInstructions(nil, &dash, strings.NewReader("piped")); err != nil || prompt == nil || *prompt != "piped" {
		t.Errorf("stdin: %v, %v", prompt, err)
	}
	if prompt, err := initInstructions(nil, nil, nil); err != nil || prompt != nil {
		t.Errorf("nothing given: %v, %v", prompt, err)
	}
	absent := filepath.Join(t.TempDir(), "absent.md")
	_, err = initInstructions(nil, &absent, nil)
	if err == nil || !strings.HasPrefix(err.Error(), "failed to read instructions from "+absent+": ") || exitcode.For(err) != exitcode.Input {
		t.Errorf("missing file: %v", err)
	}
}

// initTerminal is a terminal a person is at, answering with input.
func initTerminal(input string) (*Terminal, *bytes.Buffer) {
	var stderr bytes.Buffer
	return &Terminal{Stdin: strings.NewReader(input), Stderr: &stderr, StdinIsTerminal: true, StderrIsTerminal: true}, &stderr
}

// initPipe is a run without a terminal.
func initPipe() (*Terminal, *bytes.Buffer) {
	var stderr bytes.Buffer
	return &Terminal{Stdin: strings.NewReader(""), Stderr: &stderr}, &stderr
}

func initTestEnv(t *testing.T) string {
	t.Helper()
	t.Setenv("NO_COLOR", "1")
	t.Setenv(RuntimeVersionEnv, initTestVersion)
	t.Setenv(InstallChannelEnv, "")
	os.Unsetenv(InstallChannelEnv)
	return t.TempDir()
}

const initNextStepsTypeScript = `
 ⡷⢾ ⣎⣱ ⡷⣸ ⣎⣱ ⡎⠑ ⣏⡉ ⡏⢱           
 ⠇⠸ ⠇⠸ ⠇⠹ ⠇⠸ ⠣⠝ ⠧⠤ ⠧⠜           
 ⡏⢱ ⣏⡉ ⣏⡉ ⣏⡱   ⣎⣱ ⡎⠑ ⣏⡉ ⡷⣸ ⢹⠁ ⢎⡑
 ⠧⠜ ⠧⠤ ⠧⠤ ⠇    ⠇⠸ ⠣⠝ ⠧⠤ ⠇⠹ ⠸  ⠢⠜
┌  v1.2.3
│
│  Created demo/
│
◇  Get started
│  Docs: https://docs.langchain.com/langsmith/javascript/managed-deep-agents-quickstart
│  
◇  Run locally
│  cd demo
│  npm install
│  mda dev
│  
├  Use a coding agent to build your agent. Give it this prompt: ──────────────╮
│                                                                             │
│  Build out my agent using the managed-deep-agents skill:                    │
│  npx skills add langchain-ai/langchain-skills --skill managed-deep-agents   │
│  --yes                                                                      │
│                                                                             │
│  If npx isn't installed, use the skill directly from:                       │
│  https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/  │
│  managed-deep-agents/SKILL.md                                               │
├─────────────────────────────────────────────────────────────────────────────╯
│
◇  Deploy when ready
│  cd demo
│  npm install
└  mda deploy

`

// The whole of what `mda init demo` prints without a terminal, as the Rust
// CLI prints it.
func TestRunInitShowsTheNextStepsWithoutATerminal(t *testing.T) {
	cwd := initTestEnv(t)
	term, stderr := initPipe()
	var stdout bytes.Buffer
	name, language := "demo", TypeScript
	err := RunInit(context.Background(), InitOptions{Cwd: cwd, Name: &name, Language: &language, Terminal: term, Stdin: term.Stdin, Stdout: &stdout})
	if err != nil {
		t.Fatal(err)
	}
	if stderr.String() != initNextStepsTypeScript {
		t.Errorf("stderr:\n%s", stderr.String())
	}
	if stdout.Len() != 0 {
		t.Errorf("stdout: %q", stdout.String())
	}
	wantContains(t, ".env", readInitFile(t, cwd, "demo", ".env"), "LANGSMITH_API_KEY=\n")
}

func TestRunInitTakesTheLanguageFromTheLauncher(t *testing.T) {
	cwd := initTestEnv(t)
	runtime := t.TempDir()
	if err := os.WriteFile(filepath.Join(runtime, "runtime.py"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(InstallChannelEnv, "pypi")
	t.Setenv(BundledRuntimePathEnv, runtime)
	term, stderr := initPipe()
	name := "demo"
	if err := RunInit(context.Background(), InitOptions{Cwd: cwd, Name: &name, Terminal: term, Stdin: term.Stdin, Stdout: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if missing(filepath.Join(cwd, "demo", "agent.py")) {
		t.Error("no agent.py")
	}
	wantContains(t, "stderr", stderr.String(), "│  uv sync\n└  mda deploy\n")

	// --language wins over the launcher.
	other, typescript := "other", TypeScript
	if err := RunInit(context.Background(), InitOptions{Cwd: cwd, Name: &other, Language: &typescript, Terminal: term, Stdin: term.Stdin, Stdout: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if missing(filepath.Join(cwd, "other", "agent.ts")) {
		t.Error("no agent.ts")
	}
}

func TestRunInitNeedsANameAndALanguageWithoutATerminal(t *testing.T) {
	cwd := initTestEnv(t)
	term, stderr := initPipe()
	language, name := Python, "demo"
	for _, tc := range []struct {
		opts InitOptions
		want string
	}{
		{InitOptions{Language: &language}, "project name is required without a terminal; run `mda init <name>` instead"},
		{InitOptions{Name: &name}, "choose a language with --language typescript or --language python"},
	} {
		tc.opts.Cwd, tc.opts.Terminal, tc.opts.Stdout = cwd, term, &bytes.Buffer{}
		err := RunInit(context.Background(), tc.opts)
		if err == nil || err.Error() != tc.want || exitcode.For(err) != exitcode.Input {
			t.Errorf("err = %v, want %s", err, tc.want)
		}
	}
	interactive := InitOptions{Cwd: cwd, Name: &name, Language: &language, Interactive: true, Terminal: term, Stdout: &bytes.Buffer{}}
	if err := RunInit(context.Background(), interactive); err == nil || err.Error() != "coding-agent handoff requires a terminal; omit `-i` to disable it" {
		t.Errorf("-i: err = %v", err)
	}
	if stderr.Len() != 0 || !missing(filepath.Join(cwd, "demo")) {
		t.Errorf("something was shown or written: %q", stderr.String())
	}
}

func TestRunInitAsksForTheNameAndTheLanguage(t *testing.T) {
	cwd := initTestEnv(t)
	if err := os.Mkdir(filepath.Join(cwd, "taken"), 0o755); err != nil {
		t.Fatal(err)
	}
	// An invalid name and a taken one are asked again; 2 picks Python.
	term, stderr := initTerminal("1bad\ntaken\n  my-agent  \n2\n")
	if err := RunInit(context.Background(), InitOptions{Cwd: cwd, Terminal: term, Stdin: term.Stdin, Stdout: &bytes.Buffer{}}); err != nil {
		t.Fatal(err)
	}
	if missing(filepath.Join(cwd, "my-agent", "agent.py")) {
		t.Error("no my-agent/agent.py")
	}
	shown := stderr.String()
	wantContains(t, "stderr", shown,
		"┌  v1.2.3\n│\nName your agent: ",
		"project name \"1bad\" is not a valid agent name; use [a-zA-Z][a-zA-Z0-9_-]* (e.g. my-agent)\nName your agent: ",
		"destination "+filepath.Join(cwd, "taken")+" already exists; choose another name\nName your agent: ",
		"Which language?\n  1. TypeScript\n  2. Python\n",
		"│  Created my-agent/\n",
	)
	if strings.Count(shown, "┌") != 1 {
		t.Errorf("the session opened more than once:\n%s", shown)
	}
}

func TestRunInitIsCancelledWhenTheNamePromptCloses(t *testing.T) {
	cwd := initTestEnv(t)
	term, _ := initTerminal("")
	language := TypeScript
	err := RunInit(context.Background(), InitOptions{Cwd: cwd, Language: &language, Terminal: term, Stdin: term.Stdin, Stdout: &bytes.Buffer{}})
	if !IsCancellation(err) {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(cwd); len(entries) != 0 {
		t.Errorf("files were written: %v", entries)
	}
}

// With -i the picker follows the created line; viewing the raw prompt prints
// it to stdout and leaves the deploy commands on stderr.
func TestRunInitInteractiveShowsTheRawPromptAndTheDeploySteps(t *testing.T) {
	cwd := initTestEnv(t)
	t.Setenv("PATH", t.TempDir())
	choices := handoffChoices(agentOptionsIn(lookupEnv("PATH")))
	rawPrompt := 0
	for index, choice := range choices {
		if choice.kind == handoffChoiceViewRawPrompt {
			rawPrompt = index + 1
		}
	}
	term, stderr := initTerminal(strconv.Itoa(rawPrompt) + "\n")
	var stdout bytes.Buffer
	name, language := "demo", Python
	err := RunInit(context.Background(), InitOptions{Cwd: cwd, Name: &name, Language: &language, Interactive: true, Terminal: term, Stdin: term.Stdin, Stdout: &stdout})
	if err != nil {
		t.Fatal(err)
	}
	if stdout.String() != CodingAgentPrompt+"\n" {
		t.Errorf("stdout = %q", stdout.String())
	}
	shown := stderr.String()
	wantContains(t, "stderr", shown, "┌  v1.2.3\n│\n│  Created demo/\n│\n")
	if !strings.HasSuffix(shown, "│\n◇  Deploy when ready\n│  cd demo\n│  uv sync\n└  mda deploy\n\n") {
		t.Errorf("stderr:\n%s", shown)
	}
	wantLacks(t, "stderr", shown, "Get started")
}

func TestRunInitWarnsAboutExperimentalChannels(t *testing.T) {
	cwd := initTestEnv(t)
	term, stderr := initPipe()
	name, language := "demo", TypeScript
	opts := InitOptions{Cwd: cwd, Name: &name, Language: &language, Channels: []ChannelKind{ChannelGitHub, ChannelSlack}, Terminal: term, Stdin: term.Stdin, Stdout: &bytes.Buffer{}}
	if err := RunInit(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	wantContains(t, "stderr", stderr.String(), "│\n▲  The GitHub channel is experimental and may change in a minor release.\n│  \n│  Created demo/\n")
	for _, file := range []string{"github.ts", "slack.ts"} {
		if missing(filepath.Join(cwd, "demo", "channels", file)) {
			t.Errorf("no channels/%s", file)
		}
	}
}

func TestParseInitLanguage(t *testing.T) {
	for value, want := range map[string]Language{"typescript": TypeScript, "ts": TypeScript, "python": Python, "py": Python} {
		if got, err := ParseInitLanguage(value); err != nil || got != want {
			t.Errorf("%s: %v, %v", value, got, err)
		}
	}
	_, err := ParseInitLanguage("rust")
	if err == nil || err.Error() != "invalid value 'rust' for '--language <LANGUAGE>' [possible values: typescript, python]" {
		t.Errorf("err = %v", err)
	}
}
