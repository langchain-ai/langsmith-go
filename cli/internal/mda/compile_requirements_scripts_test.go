package mda

import (
	"io/fs"
	"strings"
	"testing"
)

// The embedded emit scripts are the ones compile/requirements.rs writes: each
// appears in that file verbatim. On Windows a checkout may convert line
// endings, so both sides are compared with LF.
func TestEmitScriptsMatchRustCrate(t *testing.T) {
	lf := func(text string) string { return strings.ReplaceAll(text, "\r\n", "\n") }
	rust := lf(depsTestReadSDKFile(t, "crates/mda/src/compile/requirements.rs"))
	entries, err := fs.ReadDir(emitScripts, "emit_scripts")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 6 {
		t.Errorf("found %d emit scripts, want 6", len(entries))
	}
	for _, entry := range entries {
		script := lf(emitScript(strings.TrimSuffix(entry.Name(), ".txt")))
		if !strings.Contains(rust, script) {
			t.Errorf("%s is not in requirements.rs verbatim", entry.Name())
		}
	}
}
