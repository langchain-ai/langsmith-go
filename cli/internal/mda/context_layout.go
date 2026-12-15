package mda

// Port of crates/mda/src/context_layout.rs: the Context Hub layout shared by
// deploy sync, pull and memory upload.

import "path/filepath"

const (
	// InstructionsFile is the deploy-owned system prompt at the Hub root.
	InstructionsFile = "instructions.md"
	// SkillsDir is the deploy-owned skills directory at the Hub root.
	SkillsDir = "skills"
	// MemoriesDir is the agent-owned memory tree at the Hub root.
	MemoriesDir = "memories"
	// AgentMemoryDir holds the agent-scoped memory slice.
	AgentMemoryDir = "memories/agent"
)

// projectContextRoot is the project directory that owns instructions.md,
// skills/ and memories/: the agent file's directory.
func projectContextRoot(project *Project) string {
	return filepath.Join(project.Root, filepath.Dir(project.AgentFile))
}
