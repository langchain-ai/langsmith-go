package mda

// Port of the Rust CLI's local_context_hub.rs: the local Context Hub mock for
// `mda build` / `mda dev`.
//
// Mirrors the deploy-time Hub layout on disk under `.mda/__contexthub__` so
// the managed runtime mounts instructions, skills, and agent memory the same
// way it does against a remote Context Hub repo. Local user memory lives
// separately under `__users__/`, where the runtime opens it by opaque
// user-repo handle.
//
// The agent tree is seeded only when the project declares the agent slice.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	// AgentMemoryFile is the hot memory file for the agent-scoped slice.
	AgentMemoryFile = "memories/agent/AGENTS.md"
	// FlatMemoryFile is the legacy flat hot memory path (pre-slice layout).
	// Preserved when already present.
	FlatMemoryFile = "memories/AGENTS.md"
	// LocalContextHubDir is the directory under `.mda/` for the local Context
	// Hub filesystem mock.
	LocalContextHubDir = "__contexthub__"
	// DefaultMemoryContent seeds a new agent-scoped hot memory file. Empty on
	// purpose: the runtime states how to use memory, and prose committed into
	// a Hub file is customer data.
	DefaultMemoryContent = ""
)

// ResolveAgentMemorySeed decides what to do with agent-scoped hot memory given
// the current Hub state: write reports whether content should be written to
// AgentMemoryFile.
//
// Deploy never rewrites memory. An existing AgentMemoryFile is left exactly as
// it is; a legacy FlatMemoryFile is copied across verbatim when it is the only
// hot memory present. Only a repo with neither gets the empty seed.
func ResolveAgentMemorySeed(agentContent, flatContent *string) (content string, write bool) {
	if agentContent != nil {
		return "", false
	}
	if flatContent != nil {
		return *flatContent, true
	}
	return DefaultMemoryContent, true
}

// LocalContextHub is the resolved local Context Hub mock used by compile/dev
// entries.
type LocalContextHub struct {
	// Root is the absolute path to `.mda/__contexthub__`.
	Root string
	// HasSkills reports whether the mock contains deploy-owned skills.
	HasSkills bool
}

// EnsureLocalContextHub ensures `.mda/__contexthub__` exists, syncs harness
// files, and seeds memory.
//
//   - `instructions.md` and `skills/**` are refreshed from the project each
//     call.
//   - When agentMemoryEnabled, `memories/agent/**` is seeded once and then
//     preserved (same as deploy: never overwrite existing hot memory).
//   - Otherwise existing memory is left untouched. Runtime layer selection
//     controls whether preserved memory is mounted.
func EnsureLocalContextHub(project *Project, agentMemoryEnabled bool) (LocalContextHub, error) {
	root := filepath.Join(project.Root, ".mda", LocalContextHubDir)
	if err := os.MkdirAll(root, 0o755); err != nil {
		return LocalContextHub{}, fmt.Errorf("failed to create %s: %w", root, err)
	}
	sourceRoot := projectContextRoot(project)
	if err := syncHubInstructions(sourceRoot, root); err != nil {
		return LocalContextHub{}, err
	}
	hasSkills, err := syncHubSkills(sourceRoot, root)
	if err != nil {
		return LocalContextHub{}, err
	}
	if agentMemoryEnabled {
		if err := seedAgentMemory(root); err != nil {
			return LocalContextHub{}, err
		}
	}
	absolute, err := filepath.EvalSymlinks(root)
	if err == nil {
		absolute, err = filepath.Abs(absolute)
	}
	if err != nil {
		return LocalContextHub{}, fmt.Errorf("failed to resolve %s: %w", root, err)
	}
	return LocalContextHub{Root: absolute, HasSkills: hasSkills}, nil
}

func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func syncHubInstructions(sourceRoot, hubRoot string) error {
	src := filepath.Join(sourceRoot, InstructionsFile)
	dst := filepath.Join(hubRoot, InstructionsFile)
	if isRegularFile(src) {
		contents, err := readUTF8File(src)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", src, err)
		}
		if err := os.WriteFile(dst, []byte(contents), 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", dst, err)
		}
	} else if isRegularFile(dst) {
		if err := os.Remove(dst); err != nil {
			return fmt.Errorf("failed to remove stale %s: %w", dst, err)
		}
	}
	return nil
}

func syncHubSkills(sourceRoot, hubRoot string) (bool, error) {
	srcSkills := filepath.Join(sourceRoot, SkillsDir)
	dstSkills := filepath.Join(hubRoot, SkillsDir)
	if isDirectory(dstSkills) {
		if err := os.RemoveAll(dstSkills); err != nil {
			return false, fmt.Errorf("failed to clear %s: %w", dstSkills, err)
		}
	}
	if !isDirectory(srcSkills) {
		return false, nil
	}
	hasSkills := false
	err := filepath.WalkDir(srcSkills, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("failed to walk %s: %w", srcSkills, err)
		}
		if path != srcSkills && entry.IsDir() && isJunkDir(path) {
			return filepath.SkipDir
		}
		if !entry.Type().IsRegular() || isJunkFile(path) {
			return nil
		}
		rel, err := filepath.Rel(srcSkills, path)
		if err != nil {
			return fmt.Errorf("failed to relativize %s: %w", path, err)
		}
		dst := filepath.Join(dstSkills, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fmt.Errorf("failed to create %s: %w", filepath.Dir(dst), err)
		}
		if err := copyFileWithMode(path, dst); err != nil {
			return fmt.Errorf("failed to copy %s -> %s: %w", path, dst, err)
		}
		hasSkills = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return hasSkills, nil
}

// copyFileWithMode copies src to dst with its permission bits, as Rust's
// `fs::copy` does.
func copyFileWithMode(src, dst string) error {
	contents, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	info, err := os.Stat(src)
	if err != nil {
		return err
	}
	if err := os.WriteFile(dst, contents, info.Mode().Perm()); err != nil {
		return err
	}
	return os.Chmod(dst, info.Mode().Perm())
}

func seedAgentMemory(hubRoot string) error {
	read := func(path string) (*string, error) {
		if !isRegularFile(path) {
			return nil, nil
		}
		contents, err := readUTF8File(path)
		if err != nil {
			return nil, fmt.Errorf("failed to read %s: %w", path, err)
		}
		return &contents, nil
	}
	agent := filepath.Join(hubRoot, filepath.FromSlash(AgentMemoryFile))
	agentContent, err := read(agent)
	if err != nil {
		return err
	}
	var flatContent *string
	if agentContent == nil {
		flatContent, err = read(filepath.Join(hubRoot, filepath.FromSlash(FlatMemoryFile)))
		if err != nil {
			return err
		}
	}
	content, write := ResolveAgentMemorySeed(agentContent, flatContent)
	if !write {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(agent), 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", filepath.Dir(agent), err)
	}
	if err := os.WriteFile(agent, []byte(content), 0o644); err != nil {
		return fmt.Errorf("failed to seed %s: %w", agent, err)
	}
	return nil
}
