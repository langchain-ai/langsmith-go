package mda

// Port of the tests in crates/mda/src/compile/discovery.rs.

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func discoveryProject(files ...string) *Project {
	native := make([]string, len(files))
	for i, file := range files {
		native[i] = filepath.FromSlash(file)
	}
	return &Project{Root: os.TempDir(), Language: TypeScript, AgentFile: "agent.ts", Files: native}
}

func TestPluginModuleDiscovery(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		language Language
		want     bool
	}{
		{"top-level python module", "channels/slack.py", Python, true},
		{"top-level typescript module", "channels/slack.ts", TypeScript, true},
		{"package initializer", "channels/__init__.py", Python, false},
		{"vendored package under a virtualenv", ".venv/lib/python3.13/site-packages/managed_deepagents/channels/slack.py", Python, false},
		{"nested directory of the same name", "src/channels/foo.py", Python, false},
		{"non-module extension", "channels/readme.md", Python, false},
		{"typescript .test module", "channels/slack.test.ts", TypeScript, false},
		{"typescript .spec module", "channels/slack.spec.ts", TypeScript, false},
		{"python test_ module", "channels/test_slack.py", Python, false},
		{"python _test module", "channels/slack_test.py", Python, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isPluginModule(filepath.FromSlash(tc.path), "channels", tc.language); got != tc.want {
				t.Fatalf("isPluginModule(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestToolsMcpModuleIsDiscovered(t *testing.T) {
	project := discoveryProject("agent.ts", "tools/mcp.ts", "tools/mcp.mts")
	got, ok := findMcpEntry(project)
	if !ok || got != filepath.FromSlash("tools/mcp.ts") {
		t.Fatalf("findMcpEntry = %q, %v", got, ok)
	}
}

func TestImportSpecifiers(t *testing.T) {
	cases := []struct {
		got, want string
	}{
		{agentImportSpecifier("agent.ts", TypeScript), "./agent"},
		{agentImportSpecifier(filepath.FromSlash("src/agent.ts"), TypeScript), "./src/agent"},
		{agentImportSpecifier("agent.py", Python), "agent"},
		{agentImportSpecifier(filepath.FromSlash("src/agent.py"), Python), "src.agent"},
		{sandboxImportSpecifier(filepath.FromSlash("sandbox/index.ts"), TypeScript), "./sandbox/index"},
		{sandboxImportSpecifier(filepath.FromSlash("sandbox/__init__.py"), Python), "sandbox"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("got %q, want %q", tc.got, tc.want)
		}
	}
}

func TestPluginEntriesAreSortedTopLevelModules(t *testing.T) {
	project := discoveryProject(
		"channels/slack.ts",
		"connectors/mcp.ts",
		"channels/discord.ts",
		"channels/discord.test.ts",
		"channels/nested/teams.ts",
		"connectors/readme.md",
	)
	wantChannels := []string{filepath.FromSlash("channels/discord.ts"), filepath.FromSlash("channels/slack.ts")}
	if got := findChannelEntries(project); !slices.Equal(got, wantChannels) {
		t.Fatalf("findChannelEntries = %v", got)
	}
	if got := findLegacyConnectorEntries(project); !slices.Equal(got, []string{filepath.FromSlash("connectors/mcp.ts")}) {
		t.Fatalf("findLegacyConnectorEntries = %v", got)
	}
}

func TestLanguageDirEntriesKeepOnlyLanguageModules(t *testing.T) {
	project := discoveryProject(
		"schedules/a.ts",
		"schedules/b.tsx",
		"schedules/c.mts",
		"schedules/d.cts",
		"schedules/e.js",
		"schedules/notes.md",
		"schedules/nested/f.ts",
	)
	want := []string{
		filepath.FromSlash("schedules/a.ts"),
		filepath.FromSlash("schedules/b.tsx"),
		filepath.FromSlash("schedules/c.mts"),
		filepath.FromSlash("schedules/d.cts"),
	}
	if got := languageDirEntries(project, "schedules"); !slices.Equal(got, want) {
		t.Fatalf("languageDirEntries = %v", got)
	}
}

func TestInstructionsAreReadNextToANestedAgentFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "src", "instructions.md"), []byte("be brief"), 0o644); err != nil {
		t.Fatal(err)
	}
	project := &Project{Root: dir, Language: TypeScript, AgentFile: filepath.FromSlash("src/agent.ts")}
	got, ok, err := readInstructions(project)
	if err != nil || !ok || got != "be brief" {
		t.Fatalf("readInstructions = %q, %v, %v", got, ok, err)
	}
}

func TestProjectSkillsDetection(t *testing.T) {
	cases := []struct {
		name  string
		files []string
		want  bool
	}{
		{"detected from the copied file list", []string{"agent.ts", "skills/research-brief/SKILL.md"}, true},
		{"no skills directory", []string{"agent.ts", "skills-notes.md"}, false},
		// `skills` as a file would make the runtime mount a non-directory.
		{"a bare skills file is not a directory", []string{"agent.ts", "skills"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := projectHasSkills(discoveryProject(tc.files...)); got != tc.want {
				t.Fatalf("projectHasSkills = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestMisspelledChannelDirectoryWarning(t *testing.T) {
	const warning = "found `channel/`, but channel deploys are discovered from `channels/` — check the directory name"
	cases := []struct {
		name  string
		files []string
		want  string
	}{
		{"channel exists without channels", []string{"agent.ts", "channel/slack.ts"}, warning},
		{"absent when channels exists", []string{"agent.ts", "channels/slack.ts", "channel/slack.ts"}, ""},
		{"absent without either directory", []string{"agent.ts"}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := misspelledChannelDirectoryWarning(discoveryProject(tc.files...))
			if got != tc.want || ok != (tc.want != "") {
				t.Fatalf("warning = %q, %v", got, ok)
			}
		})
	}
}

func TestSandboxBrowserAndSetupDiscovery(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sandbox"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sandbox", "setup.sh"), []byte("echo hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	project := &Project{
		Root:      dir,
		Language:  TypeScript,
		AgentFile: "agent.ts",
		Files: []string{
			"agent.ts",
			"browser.ts",
			filepath.FromSlash("sandbox/index.ts"),
			filepath.FromSlash("sandbox/setup.sh"),
		},
	}
	if got, ok := findSandboxEntry(project); !ok || got != filepath.FromSlash("sandbox/index.ts") {
		t.Fatalf("findSandboxEntry = %q, %v", got, ok)
	}
	if got, ok := findBrowserEntry(project); !ok || got != "browser.ts" {
		t.Fatalf("findBrowserEntry = %q, %v", got, ok)
	}
	script, ok, err := readSetupScript(project)
	if err != nil || !ok || script != "echo hi\n" {
		t.Fatalf("readSetupScript = %q, %v, %v", script, ok, err)
	}
	if name, err := entryStemName(filepath.FromSlash("channels/slack.ts"), "channel"); err != nil || name != "slack" {
		t.Fatalf("entryStemName = %q, %v", name, err)
	}
	if got := toUnixPath(filepath.FromSlash("src/agents/agent.ts")); got != "src/agents/agent.ts" {
		t.Fatalf("toUnixPath = %q", got)
	}
}
