package mda

// Port of the Rust CLI's compile/diagnostics.rs: non-fatal advisories about
// the project's shape.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

func projectWarnings(project *Project, memory MemoryDecision, context runtimeContext, isFactory bool) ([]string, error) {
	var warnings []string
	instructions := filepath.Join(projectContextRoot(project), InstructionsFile)
	if !isFactory && !isRegularFile(instructions) {
		warnings = append(warnings,
			"instructions.md is missing. Add it next to the agent file to set the system prompt.")
	}
	if context.kind != runtimeContextLocal || memory.Declared == nil {
		return warnings, nil
	}
	if memory.Declared.Scope.Agent {
		has, err := hasAgentMemory(context.contextRoot)
		if err != nil {
			return nil, err
		}
		if !has {
			location := filepath.Join(context.contextRoot, MemoriesDir, "agent")
			if rel, err := filepath.Rel(project.Root, location); err == nil && pathStartsWith(location, project.Root) {
				location = rel
			}
			warnings = append(warnings, fmt.Sprintf(
				"%s enables agent memory, but %s/ is empty. Add initial memory there if needed.",
				memory.Declared.Path, location,
			))
		}
	}
	return warnings, nil
}

// hasAgentMemory does not read memory contents; they can contain private data.
func hasAgentMemory(contextRoot string) (bool, error) {
	memories := filepath.Join(contextRoot, MemoriesDir)
	agent := filepath.Join(memories, "agent")
	for _, path := range []string{contextRoot, memories, agent} {
		info, err := os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return false, nil
		case err != nil:
			return false, fmt.Errorf("could not inspect local agent memory: %w", err)
		case !info.IsDir():
			return false, nil
		}
	}
	found := false
	err := filepath.WalkDir(agent, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("could not inspect local agent memory: %w", err)
		}
		if isJunkDir(path) || isJunkFile(path) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("could not inspect local agent memory: %w", err)
		}
		if info.Size() > 0 {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	return found, err
}
