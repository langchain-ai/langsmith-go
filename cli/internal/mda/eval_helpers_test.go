package mda

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Rust's `DefaultHasher::new().finish()`: SipHash-1-3 of nothing, zero key.
func TestRustHasherOfNothingIsRustsDefaultHasher(t *testing.T) {
	if got := newRustHasher().digest(); got != "d1fba762150c532c" {
		t.Fatalf("digest = %s", got)
	}
}

// The hash is of the byte stream, however the writes divide it.
func TestRustHasherIsIndependentOfHowWritesSplit(t *testing.T) {
	data := []byte("the quick brown fox jumps over the lazy dog")
	whole := newRustHasher()
	whole.write(data)
	for _, size := range []int{1, 3, 7, 8, 9, 16} {
		split := newRustHasher()
		for start := 0; start < len(data); start += size {
			split.write(data[start:min(start+size, len(data))])
		}
		if split.digest() != whole.digest() {
			t.Errorf("writes of %d bytes: %s, want %s", size, split.digest(), whole.digest())
		}
	}
}

func evalTestPathDigest(path string) string {
	hasher := newRustHasher()
	hasher.writePath(path)
	return hasher.digest()
}

// Rust hashes a path by its components: separators and `.` components do not
// count, but where the components divide does.
func TestRustHasherHashesPathsByComponent(t *testing.T) {
	if evalTestPathDigest("a/b") != evalTestPathDigest("a//b") || evalTestPathDigest("a/b") != evalTestPathDigest("a/./b") {
		t.Error("equal paths hash differently")
	}
	if evalTestPathDigest("a/b") != evalTestPathDigest("a/b/") {
		t.Error("a trailing separator changed the hash")
	}
	if evalTestPathDigest("ab") == evalTestPathDigest("a/b") || evalTestPathDigest("a/bc") == evalTestPathDigest("ab/c") {
		t.Error("different paths hash alike")
	}
}

// Digests the Rust CLI computed for these inputs (`mda evals compile` on this
// project and runtime, outside git, reported them), so a change here that
// would part the two CLIs fails.
func TestProjectDigestMatchesTheRustCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the digests were computed on Unix, where file modes are hashed")
	}
	root := t.TempDir()
	compileTestWrite(t, root, "proj/agent.ts",
		"export const agent = defineDeepAgent({ name: \"eval-agent\", model: \"openai:gpt-5-mini\" });\n")
	compileTestWrite(t, root, "proj/instructions.md", "Be precise.\n")
	compileTestWrite(t, root, "rt/index.js", "// mock runtime\n")
	compileTestWrite(t, root, "rt/runtime/index.js", "// mock runtime entry\n")
	for path, mode := range map[string]os.FileMode{
		"rt": 0o755, "rt/runtime": 0o755, "rt/index.js": 0o644, "rt/runtime/index.js": 0o644,
	} {
		if err := os.Chmod(filepath.Join(root, filepath.FromSlash(path)), mode); err != nil {
			t.Fatal(err)
		}
	}
	project := &Project{
		Root:      filepath.Join(root, "proj"),
		Language:  TypeScript,
		AgentFile: "agent.ts",
		Files:     []string{"agent.ts", "instructions.md"},
	}
	inputs := projectDigestInputs{
		runtimeSource:       filepath.Join(root, "rt"),
		runtimeVersion:      "0.0.0-test",
		langgraphAPIVersion: "0.12.0rc9",
		dirty:               true,
	}
	for _, tc := range []struct {
		override optionalString
		want     string
	}{
		{optionalString{}, "d5395843eb474338"},
		{someString("openai:gpt-5.2"), "11eaef03738206f4"},
	} {
		inputs.modelOverride = tc.override
		got, err := projectDigest(project, inputs)
		if err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("override %+v: digest = %s, want %s", tc.override, got, tc.want)
		}
	}
}

func TestTreeDigestSeesModesNamesAndContents(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "a", "one\n")
	digest := func() string {
		t.Helper()
		got, err := treeDigest(root)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := digest()
	compileTestWrite(t, root, "a", "two\n")
	second := digest()
	if first == second {
		t.Error("new contents kept the digest")
	}
	if err := os.Rename(filepath.Join(root, "a"), filepath.Join(root, "b")); err != nil {
		t.Fatal(err)
	}
	third := digest()
	if third == second {
		t.Error("a new name kept the digest")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(root, "b"), 0o755); err != nil {
			t.Fatal(err)
		}
		if digest() == third {
			t.Error("a new mode kept the digest")
		}
	}
}

func TestUnixStModeCarriesTheFileType(t *testing.T) {
	root := t.TempDir()
	compileTestWrite(t, root, "file", "x")
	file, err := os.Lstat(filepath.Join(root, "file"))
	if err != nil {
		t.Fatal(err)
	}
	dir, err := os.Lstat(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := unixStMode(file.Mode()) &^ 0o777; got != 0o100000 {
		t.Errorf("file type bits = %o", got)
	}
	if got := unixStMode(dir.Mode()) &^ 0o7777; got != 0o040000 {
		t.Errorf("directory type bits = %o", got)
	}
}
