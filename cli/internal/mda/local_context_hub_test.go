package mda

// Ports the unit tests of the Rust CLI's local_context_hub.rs, and the agent
// memory seed tests of context_layout.rs.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func hubTestWrite(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func hubTestRead(t *testing.T, root, rel string) string {
	t.Helper()
	contents, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func hubTestAssertFile(t *testing.T, root, rel, want string) {
	t.Helper()
	if got := hubTestRead(t, root, rel); got != want {
		t.Fatalf("%s = %q, want %q", rel, got, want)
	}
}

func hubTestExists(root, rel string) bool {
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
	return err == nil
}

func hubTestProject(root, agent string) *Project {
	agent = filepath.FromSlash(agent)
	return &Project{Root: root, Language: TypeScript, AgentFile: agent, Files: []string{agent}}
}

func hubTestEnsure(t *testing.T, project *Project, agentMemoryEnabled bool) LocalContextHub {
	t.Helper()
	hub, err := EnsureLocalContextHub(project, agentMemoryEnabled)
	if err != nil {
		t.Fatal(err)
	}
	return hub
}

func TestEnsureLocalContextHubSeedsAgentMemory(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")
	hubTestWrite(t, tmp, "instructions.md", "Be helpful.\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)

	if suffix := string(filepath.Separator) + filepath.Join(".mda", LocalContextHubDir); !strings.HasSuffix(hub.Root, suffix) {
		t.Fatalf("root = %s, want it to end with %s", hub.Root, suffix)
	}
	hubTestAssertFile(t, hub.Root, InstructionsFile, "Be helpful.\n")
	if !isRegularFile(filepath.Join(hub.Root, filepath.FromSlash(AgentMemoryFile))) {
		t.Fatalf("%s was not seeded", AgentMemoryFile)
	}
	if hub.HasSkills {
		t.Fatal("hasSkills = true")
	}
}

func TestEnsureLocalContextHubPreservesExistingMemory(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")
	hubTestWrite(t, tmp, "instructions.md", "v1\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)
	hubTestWrite(t, hub.Root, AgentMemoryFile, "custom preference\n")

	hubTestWrite(t, tmp, "instructions.md", "v2\n")
	hub2 := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)

	hubTestAssertFile(t, hub2.Root, InstructionsFile, "v2\n")
	hubTestAssertFile(t, hub.Root, AgentMemoryFile, "custom preference\n")
}

func TestEnsureLocalContextHubSeedsAnEmptyHotFile(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)

	if !isRegularFile(filepath.Join(hub.Root, filepath.FromSlash(AgentMemoryFile))) {
		t.Fatal("the file exists so edit_file works on turn one")
	}
	hubTestAssertFile(t, hub.Root, AgentMemoryFile, "")
}

func TestEnsureLocalContextHubSkipsTheSeedWhenMemoryIsOff(t *testing.T) {
	// A fresh project that declares no memory gets no local hot file. A
	// dynamic run can create memory later if it selects the agent layer.
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), false)

	for _, rel := range []string{AgentMemoryFile, FlatMemoryFile, MemoriesDir} {
		if hubTestExists(hub.Root, rel) {
			t.Fatalf("%s exists", rel)
		}
	}
}

func TestEnsureLocalContextHubPreservesMemoryWhenDisabledAfterUse(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)
	hubTestWrite(t, hub.Root, AgentMemoryFile, "remember this\n")
	hubTestWrite(t, hub.Root, "memories/agent/notes.md", "extra\n")
	hubTestWrite(t, hub.Root, "__users__/opaque/AGENTS.md", "user memory\n")

	hub2 := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), false)

	hubTestAssertFile(t, hub.Root, AgentMemoryFile, "remember this\n")
	hubTestAssertFile(t, hub2.Root, "memories/agent/notes.md", "extra\n")
	hubTestAssertFile(t, hub2.Root, "__users__/opaque/AGENTS.md", "user memory\n")
}

func TestEnsureLocalContextHubSyncsSkillsNextToAgent(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "src/agent.ts", "export const agent = {};\n")
	hubTestWrite(t, tmp, "src/skills/research/SKILL.md", "Research.\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "src/agent.ts"), true)

	if !hub.HasSkills {
		t.Fatal("hasSkills = false")
	}
	hubTestAssertFile(t, hub.Root, "skills/research/SKILL.md", "Research.\n")
}

func TestEnsureLocalContextHubMigratesFlatMemoryIntoAgentSlice(t *testing.T) {
	tmp := t.TempDir()
	hubTestWrite(t, tmp, "agent.ts", "export const agent = {};\n")
	hubRoot := filepath.Join(tmp, ".mda", LocalContextHubDir)
	hubTestWrite(t, hubRoot, FlatMemoryFile, "legacy hot\n")

	hub := hubTestEnsure(t, hubTestProject(tmp, "agent.ts"), true)

	hubTestAssertFile(t, hub.Root, AgentMemoryFile, "legacy hot\n")
	hubTestAssertFile(t, hub.Root, FlatMemoryFile, "legacy hot\n")
}

// From context_layout.rs. AgentMemorySeed::Keep is write == false, and
// AgentMemorySeed::Write(content) is content with write == true.

func TestResolveLeavesDeployedMemoryAlone(t *testing.T) {
	// Deploy must never rewrite memory. That includes files an older CLI seeded
	// with its own instructions: they are the agent's file now, and the runtime
	// states the policy regardless of what the file happens to contain.
	for _, content := range []string{
		"",
		"- favorite color: blue\n",
		"<!-- MANAGED-DEEPAGENTS MEMORY INSTRUCTIONS: DO NOT DELETE -->\n# Memory Instructions\n",
	} {
		if seed, write := ResolveAgentMemorySeed(&content, nil); write || seed != "" {
			t.Fatalf("ResolveAgentMemorySeed(%q, nil) = %q, %v, want to keep the file", content, seed, write)
		}
	}
}

func TestResolveSeedsAnEmptyFileForAFreshDeploy(t *testing.T) {
	// The instructions live in the runtime, so a new deployment starts with a
	// file that holds nothing but what its agent goes on to write.
	if seed, write := ResolveAgentMemorySeed(nil, nil); !write || seed != "" {
		t.Fatalf("ResolveAgentMemorySeed(nil, nil) = %q, %v, want an empty seed", seed, write)
	}
	if DefaultMemoryContent != "" {
		t.Fatalf("DefaultMemoryContent = %q, want it empty", DefaultMemoryContent)
	}
}

func TestResolveMigratesLegacyFlatMemoryVerbatim(t *testing.T) {
	flat := "- from the flat layout\n"

	if seed, write := ResolveAgentMemorySeed(nil, &flat); !write || seed != flat {
		t.Fatalf("ResolveAgentMemorySeed(nil, flat) = %q, %v, want %q", seed, write, flat)
	}
}
