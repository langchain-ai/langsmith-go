package mda

// Ports the unit tests of the Rust CLI's compile/diagnostics.rs.

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func diagnosticsTestWrite(t *testing.T, root, rel, contents string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func diagnosticsTestProject(root string, language Language) *Project {
	return &Project{Root: root, Language: language, AgentFile: "agent." + language.Extension()}
}

func diagnosticsTestMemory(language Language, agent bool) MemoryDecision {
	return MemoryDecision{Declared: &MemorySummary{
		Path:  "memory." + language.Extension(),
		Scope: MemoryLayers{Agent: agent, Assistant: false, User: true},
	}}
}

func diagnosticsTestLocal(root string) runtimeContext {
	return runtimeContext{kind: runtimeContextLocal, contextRoot: root}
}

func diagnosticsTestWarnings(
	t *testing.T, project *Project, memory MemoryDecision, context runtimeContext, isFactory bool,
) []string {
	t.Helper()
	warnings, err := projectWarnings(project, memory, context, isFactory)
	if err != nil {
		t.Fatal(err)
	}
	return warnings
}

var diagnosticsTestLanguages = []Language{TypeScript, Python}

func TestMissingInstructionsWarnsInBothLanguages(t *testing.T) {
	root := t.TempDir()
	for _, language := range diagnosticsTestLanguages {
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, language), MemoryDecision{}, diagnosticsTestLocal(root), false)
		want := []string{"instructions.md is missing. Add it next to the agent file to set the system prompt."}
		if !slices.Equal(warnings, want) {
			t.Fatalf("%s: warnings = %q, want %q", language, warnings, want)
		}
	}
}

func TestDynamicEntriesDoNotRequireAStaticPromptInBothLanguages(t *testing.T) {
	for _, language := range diagnosticsTestLanguages {
		root := t.TempDir()
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, language), MemoryDecision{}, diagnosticsTestLocal(root), true)
		if len(warnings) != 0 {
			t.Fatalf("%s: warnings = %q, want none", language, warnings)
		}
	}
}

func TestDynamicEntriesStillWarnAboutEmptyAgentMemory(t *testing.T) {
	root := t.TempDir()
	for _, language := range diagnosticsTestLanguages {
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, language), diagnosticsTestMemory(language, true), diagnosticsTestLocal(root), true)
		if len(warnings) != 1 || !strings.Contains(warnings[0], "enables agent memory") {
			t.Fatalf("%s: warnings = %q, want one about agent memory", language, warnings)
		}
	}
}

func TestInstructionsAreCheckedNextToTheAgent(t *testing.T) {
	root := t.TempDir()
	project := diagnosticsTestProject(root, TypeScript)
	project.AgentFile = filepath.Join("src", "agent.ts")
	diagnosticsTestWrite(t, root, "instructions.md", "root instructions")
	if warnings := diagnosticsTestWarnings(t, project, MemoryDecision{}, diagnosticsTestLocal(root), false); len(warnings) != 1 {
		t.Fatalf("warnings = %q, want one", warnings)
	}
	diagnosticsTestWrite(t, root, "src/instructions.md", "")
	if warnings := diagnosticsTestWarnings(t, project, MemoryDecision{}, diagnosticsTestLocal(root), false); len(warnings) != 0 {
		t.Fatalf("warnings = %q, want none", warnings)
	}
}

func TestAbsentOrUserOnlyMemoryDoesNotWarn(t *testing.T) {
	root := t.TempDir()
	diagnosticsTestWrite(t, root, "instructions.md", "instructions")
	for _, memory := range []MemoryDecision{{}, diagnosticsTestMemory(Python, false)} {
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, Python), memory, diagnosticsTestLocal(root), false)
		if len(warnings) != 0 {
			t.Fatalf("warnings = %q, want none", warnings)
		}
	}
}

func TestEmptyAgentMemoryWarnsWithoutChangingFiles(t *testing.T) {
	root := t.TempDir()
	diagnosticsTestWrite(t, root, "instructions.md", "instructions")
	diagnosticsTestWrite(t, root, "memories/agent/AGENTS.md", "")
	for _, language := range diagnosticsTestLanguages {
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, language), diagnosticsTestMemory(language, true), diagnosticsTestLocal(root), false)
		if len(warnings) != 1 {
			t.Fatalf("%s: warnings = %q, want one", language, warnings)
		}
		if !strings.Contains(warnings[0], "memory."+language.Extension()) {
			t.Fatalf("%s: warning does not name the declaration: %s", language, warnings[0])
		}
		if !strings.Contains(filepath.ToSlash(warnings[0]), "memories/agent/") {
			t.Fatalf("%s: warning does not name the memory folder: %s", language, warnings[0])
		}
	}
	info, err := os.Stat(filepath.Join(root, "memories", "agent", "AGENTS.md"))
	if err != nil || info.Size() != 0 {
		t.Fatalf("AGENTS.md = %v, %v, want an empty file", info, err)
	}
}

func TestNonemptyAgentMemoryDoesNotWarn(t *testing.T) {
	for _, file := range []string{"memories/agent/AGENTS.md", "memories/agent/nested/notes.md"} {
		root := t.TempDir()
		diagnosticsTestWrite(t, root, "instructions.md", "instructions")
		diagnosticsTestWrite(t, root, "memories/agent/AGENTS.md", "")
		diagnosticsTestWrite(t, root, file, "fixture data")
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, Python), diagnosticsTestMemory(Python, true), diagnosticsTestLocal(root), false)
		if len(warnings) != 0 {
			t.Fatalf("%s: warnings = %q, want none", file, warnings)
		}
	}
}

func TestRemoteAndEvalMemoryDoNotWarn(t *testing.T) {
	root := t.TempDir()
	diagnosticsTestWrite(t, root, "instructions.md", "instructions")
	for _, context := range []runtimeContext{
		{kind: runtimeContextHub, repo: "test", hasSkills: false},
		{kind: runtimeContextEval, hasSkills: false},
	} {
		warnings := diagnosticsTestWarnings(t,
			diagnosticsTestProject(root, Python), diagnosticsTestMemory(Python, true), context, false)
		if len(warnings) != 0 {
			t.Fatalf("warnings = %q, want none", warnings)
		}
	}
}

func TestJunkFilesDoNotCountAsMemory(t *testing.T) {
	root := t.TempDir()
	diagnosticsTestWrite(t, root, "instructions.md", "instructions")
	diagnosticsTestWrite(t, root, "memories/agent/.DS_Store", "junk")
	diagnosticsTestWrite(t, root, "memories/agent/__pycache__/memory.pyc", "junk")
	warnings := diagnosticsTestWarnings(t,
		diagnosticsTestProject(root, Python), diagnosticsTestMemory(Python, true), diagnosticsTestLocal(root), false)
	if len(warnings) != 1 {
		t.Fatalf("warnings = %q, want one", warnings)
	}
}

func TestSymlinksDoNotCountAsMemory(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	root := t.TempDir()
	diagnosticsTestWrite(t, root, "instructions.md", "instructions")
	diagnosticsTestWrite(t, root, "outside/notes.md", "fixture data")
	diagnosticsTestWrite(t, root, "memories/agent/AGENTS.md", "")
	if err := os.Symlink(filepath.Join(root, "outside"), filepath.Join(root, "memories", "agent", "linked")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(
		filepath.Join(root, "outside", "notes.md"), filepath.Join(root, "memories", "agent", "notes.md"),
	); err != nil {
		t.Fatal(err)
	}
	warnings := diagnosticsTestWarnings(t,
		diagnosticsTestProject(root, Python), diagnosticsTestMemory(Python, true), diagnosticsTestLocal(root), false)
	if len(warnings) != 1 {
		t.Fatalf("warnings = %q, want one", warnings)
	}
}
