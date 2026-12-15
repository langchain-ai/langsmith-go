package mda

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The embedded templates are the Rust crate's, byte for byte, with a .txt
// suffix so source formatters leave them alone. This holds them
// together while both CLIs live in the monorepo; outside it (the exported Go
// module) there is nothing to compare against.
func TestEmbeddedInitTemplatesMatchTheRustCrate(t *testing.T) {
	rust := filepath.Join("..", "..", "..", "..", "managed-deepagents", "crates", "mda", "src", "init", "templates")
	theirs, err := os.ReadDir(rust)
	if err != nil {
		t.Skip("the Rust mda crate is not in this checkout")
	}
	ours, err := os.ReadDir("init_templates")
	if err != nil {
		t.Fatal(err)
	}
	if len(ours) == 0 || len(ours) != len(theirs) {
		t.Fatalf("%d embedded templates, the crate has %d", len(ours), len(theirs))
	}
	for _, entry := range ours {
		embedded, err := os.ReadFile(filepath.Join("init_templates", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		original, err := os.ReadFile(filepath.Join(rust, strings.TrimSuffix(entry.Name(), ".txt")))
		if err != nil {
			t.Fatal(err)
		}
		// A Windows checkout may convert line endings on either side.
		lf := func(raw []byte) string { return strings.ReplaceAll(string(raw), "\r\n", "\n") }
		if lf(embedded) != lf(original) {
			t.Errorf("init_templates/%s differs from the Rust crate's", entry.Name())
		}
	}
}

// Every template is embedded under the name the scaffold reads it by.
func TestEveryInitTemplateIsEmbedded(t *testing.T) {
	for name, embedded := range map[string]string{
		"AGENTS.md": initAgentsMD, "agent.py": initAgentPY, "agent.ts": initAgentTS, "gitignore": initGitignore,
		"identity.py": initIdentityPY, "identity.ts": initIdentityTS, "instructions.md": initInstructionsMD,
		"memory.py": initMemoryPY, "memory.ts": initMemoryTS, "sandbox.py": initSandboxPY, "sandbox.ts": initSandboxTS,
		"tsconfig.json": initTsconfigJSON,
	} {
		onDisk, err := os.ReadFile(filepath.Join("init_templates", name+".txt"))
		if err != nil {
			t.Fatal(err)
		}
		if embedded == "" || embedded != string(onDisk) {
			t.Errorf("%s is not embedded as written", name)
		}
	}
}
