package mda

// Port of the tests in crates/mda/src/python_extract.rs.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func extractModel(source string) (string, bool, error) {
	return runPythonExtractor(pythonScriptModel, source, "agent.py", "the agent model")
}

func TestPythonExtractorReturnsTheExtractedValue(t *testing.T) {
	needPython(t)
	model, found, err := extractModel("agent = define_deep_agent(model=\"openai:gpt-5\")\n")
	if err != nil || !found || model != "openai:gpt-5" {
		t.Fatalf("%q, %v, %v", model, found, err)
	}
}

func TestPythonExtractorReturnsNothingWhenTheScriptPrintsNothing(t *testing.T) {
	needPython(t)
	if model, found, err := extractModel("agent = define_deep_agent()\n"); err != nil || found {
		t.Fatalf("%q, %v, %v", model, found, err)
	}
}

func TestPythonExtractorReportsASyntaxErrorWithItsPosition(t *testing.T) {
	needPython(t)
	_, _, err := extractModel("agent = define_deep_agent(model=\n")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.py:1:") {
		t.Fatalf("err = %v", err)
	}
}

func TestPythonExtractedValueCannotImpersonateADiagnostic(t *testing.T) {
	needPython(t)
	model, found, err := extractModel("agent = define_deep_agent(model=\"ERROR:1:2:not a diagnostic\")\n")
	if err != nil || !found || model != "ERROR:1:2:not a diagnostic" {
		t.Fatalf("%q, %v, %v", model, found, err)
	}
}

func TestPythonExtractorReportsACrashingScript(t *testing.T) {
	needPython(t)
	_, _, err := runPythonExtractor("raise RuntimeError('boom')", "x = 1\n", "agent.py", "the model")
	prefix := python3Program() + " failed to read the model from agent.py"
	if err == nil || !strings.HasPrefix(err.Error(), prefix) {
		t.Fatalf("err = %v", err)
	}
}

// The embedded scripts are the Rust crate's, byte for byte. This holds them
// together while both CLIs live in the monorepo; outside it (the exported Go
// module) there is nothing to compare against.
func TestEmbeddedPythonScriptsMatchTheRustCrate(t *testing.T) {
	rust := filepath.Join("..", "..", "..", "..", "managed-deepagents", "crates", "mda", "src", "python_extract")
	if _, err := os.Stat(rust); err != nil {
		t.Skip("the Rust mda crate is not in this checkout")
	}
	entries, err := os.ReadDir("python_extract")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatal("no embedded scripts")
	}
	for _, entry := range entries {
		ours, err := os.ReadFile(filepath.Join("python_extract", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		theirs, err := os.ReadFile(filepath.Join(rust, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if string(ours) != string(theirs) {
			t.Errorf("%s differs from the Rust crate's copy", entry.Name())
		}
	}
	theirs, err := os.ReadDir(rust)
	if err != nil {
		t.Fatal(err)
	}
	if len(theirs) != len(entries) {
		t.Errorf("the Rust crate has %d scripts, this package embeds %d", len(theirs), len(entries))
	}
}

// The scripts for extractors whose callers are not ported yet (identity,
// memory layers, channel ingress) are embedded with the rest, so check that
// each one at least compiles after the prelude.
func TestEmbeddedPythonScriptsCompile(t *testing.T) {
	needPython(t)
	for name, script := range map[string]string{
		"model.py":            pythonScriptModel,
		"agent.py":            pythonScriptAgent,
		"identity_summary.py": pythonScriptIdentitySummary,
		"memory_layers.py":    pythonScriptMemoryLayers,
		"channel_ingress.py":  pythonScriptChannelIngress,
	} {
		cmd := isolatedPython3("-c", "import sys; compile(sys.stdin.read(), sys.argv[1], 'exec')", name)
		cmd.Stdin = strings.NewReader(pythonParsePrelude + "\n" + script)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
	}
}

// The embedded scripts are copies of the Rust crate's: Go cannot embed files
// from outside its module, and the two trees are exported to different
// repositories. In the monorepo, where both are present, the copies must stay
// byte-identical, or `langsmith mda` would read a project differently from
// `mda deploy`. Update both together.
func TestEmbeddedPythonExtractorsMatchTheRustCrate(t *testing.T) {
	crate := filepath.Join("..", "..", "..", "..", "managed-deepagents", "crates", "mda", "src", "python_extract")
	crateEntries, err := os.ReadDir(crate)
	if err != nil {
		t.Skipf("the Rust mda crate is not in this checkout: %v", err)
	}
	names := map[string]bool{}
	for _, entry := range crateEntries {
		if strings.HasSuffix(entry.Name(), ".py") {
			names[entry.Name()] = true
		}
	}
	embedded, err := os.ReadDir("python_extract")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range embedded {
		if strings.HasSuffix(entry.Name(), ".py") && !names[entry.Name()] {
			t.Errorf("python_extract/%s is not in the Rust crate", entry.Name())
		}
	}
	for name := range names {
		want, err := os.ReadFile(filepath.Join(crate, name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join("python_extract", name))
		if err != nil {
			t.Errorf("python_extract/%s is missing: copy it from %s", name, crate)
			continue
		}
		if string(got) != string(want) {
			t.Errorf("python_extract/%s differs from %s; copy the crate's file over it", name, filepath.Join(crate, name))
		}
	}
}
