package mda

// Port of the unit tests in crates/mda/src/text_module.rs.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// textModuleTestWrite writes contents to dir/name.
func textModuleTestWrite(t *testing.T, dir, name, contents string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func textModuleTestInline(t *testing.T, dir, source string) string {
	t.Helper()
	out, err := inlineTextModules(source, "agent.ts", dir, []string{dir})
	if err != nil {
		t.Fatalf("inlineTextModules: %v", err)
	}
	return out
}

func textModuleTestEqual(t *testing.T, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func textModuleTestErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected an error containing %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err.Error(), want)
	}
}

func TestEscapesBackticksDollarsAndBackslashes(t *testing.T) {
	textModuleTestEqual(t, escapeTemplateLiteral("plain"), "plain")
	textModuleTestEqual(t, escapeTemplateLiteral("a`b"), "a\\`b")
	textModuleTestEqual(t, escapeTemplateLiteral("${x}"), "\\${x}")
	textModuleTestEqual(t, escapeTemplateLiteral("a\\b"), "a\\\\b")
	// Backslash-escaped first so the original `\${` survives intact.
	textModuleTestEqual(t, escapeTemplateLiteral("\\${x}"), "\\\\\\${x}")
	textModuleTestEqual(t, escapeTemplateLiteral("`${a}`"), "\\`\\${a}\\`")
}

func TestInlinesATextImportAsATemplateLiteral(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "instructions.md", "# Assistant\n\nBe helpful.\n")

	source := "import systemPrompt from \"./instructions.md\" with { type: \"text\" };\nexport const x = systemPrompt;\n"
	out := textModuleTestInline(t, dir, source)

	textModuleTestEqual(t, out,
		"const systemPrompt = `# Assistant\n\nBe helpful.\n`;\nexport const x = systemPrompt;\n")
}

func TestLeavesMarkdownTypeUntouched(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "instructions.md", "hello")

	// Only `type: "text"` is supported (text modules proposal). A bare
	// `type: "markdown"` attribute is left for the language toolchain.
	source := "import sp from \"./instructions.md\" with { type: \"markdown\" };\n"
	out := textModuleTestInline(t, dir, source)

	textModuleTestEqual(t, out, source)
}

func TestEscapesMarkdownContainingBackticksAndInterpolation(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "instructions.md", "Use `code` and ${vars} and a path C:\\tmp")

	source := "import sp from \"./instructions.md\" with { type: \"text\" };\n"
	out := textModuleTestInline(t, dir, source)

	textModuleTestEqual(t, out, "const sp = `Use \\`code\\` and \\${vars} and a path C:\\\\tmp`;\n")
}

func TestLeavesNonTextAttributeTypesUntouched(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "data.json", "{}")

	source := "import data from \"./data.json\" with { type: \"json\" };\n"
	out := textModuleTestInline(t, dir, source)

	textModuleTestEqual(t, out, source)
}

func TestLeavesPlainImportsUntouched(t *testing.T) {
	dir := t.TempDir()
	source := "import { foo } from \"./foo\";\nimport bar from \"./bar\";\n"
	out := textModuleTestInline(t, dir, source)
	textModuleTestEqual(t, out, source)
}

func TestRejectsNamedTextImports(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "instructions.md", "hi")

	source := "import { systemPrompt } from \"./instructions.md\" with { type: \"text\" };\n"
	_, err := inlineTextModules(source, "agent.ts", dir, []string{dir})
	textModuleTestErrorContains(t, err, "single default import")
}

func TestRejectsTextImportPathsWithLoneSurrogates(t *testing.T) {
	dir := t.TempDir()
	source := `import sp from "./\uD800.md" with { "type": "text" };`
	_, err := inlineTextModules(source, "agent.ts", dir, []string{dir})
	textModuleTestErrorContains(t, err, "contains a lone surrogate")
}

func TestErrorsWhenReferencedFileIsMissing(t *testing.T) {
	dir := t.TempDir()
	source := "import sp from \"./missing.md\" with { type: \"text\" };\n"
	_, err := inlineTextModules(source, "agent.ts", dir, []string{dir})
	textModuleTestErrorContains(t, err, "failed to inline text module")
}

func TestResolvesRelativePathsInSubdirectories(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "prompts"), 0o755); err != nil {
		t.Fatal(err)
	}
	textModuleTestWrite(t, filepath.Join(dir, "prompts"), "system.md", "nested prompt")

	source := "import sp from \"./prompts/system.md\" with { type: \"text\" };\n"
	out := textModuleTestInline(t, dir, source)
	textModuleTestEqual(t, out, "const sp = `nested prompt`;\n")
}

func TestInlinesMultipleImportsAndPreservesSurroundingCode(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "a.md", "AAA")
	textModuleTestWrite(t, dir, "b.md", "BBB")

	source := "import { defineDeepAgent } from \"managed-deepagents\";\n" +
		"import a from \"./a.md\" with { type: \"text\" };\n" +
		"import b from \"./b.md\" with { type: \"text\" };\n" +
		"export const agent = defineDeepAgent({ a, b });\n"
	out := textModuleTestInline(t, dir, source)

	textModuleTestEqual(t, out,
		"import { defineDeepAgent } from \"managed-deepagents\";\n"+
			"const a = `AAA`;\n"+
			"const b = `BBB`;\n"+
			"export const agent = defineDeepAgent({ a, b });\n")
}

func TestHandlesTsxSources(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "prompt.md", "tsx prompt")

	source := "import sp from \"./prompt.md\" with { type: \"text\" };\nconst el = <div>{sp}</div>;\n"
	out, err := inlineTextModules(source, "view.tsx", dir, []string{dir})
	if err != nil {
		t.Fatalf("inlineTextModules: %v", err)
	}
	if !strings.HasPrefix(out, "const sp = `tsx prompt`;\n") {
		t.Errorf("unexpected output %q", out)
	}
}

func TestSupportsTheLegacyAssertKeyword(t *testing.T) {
	dir := t.TempDir()
	textModuleTestWrite(t, dir, "instructions.md", "asserted")

	source := "import sp from \"./instructions.md\" assert { type: \"text\" };\n"
	out := textModuleTestInline(t, dir, source)
	textModuleTestEqual(t, out, "const sp = `asserted`;\n")
}

func TestRoundTripsPathComponents(t *testing.T) {
	// Guards the join behavior used for resolution: filepath.Join reads the
	// file, rustJoin renders the path the way Rust's PathBuf::join displays.
	root := filepath.FromSlash("/tmp/project")
	if joined := filepath.Join(root, filepath.FromSlash("./instructions.md")); filepath.Base(joined) != "instructions.md" {
		t.Errorf("filepath.Join = %q, want it to end with instructions.md", joined)
	}
	if joined := rustJoin(root, "./instructions.md"); filepath.Base(joined) != "instructions.md" {
		t.Errorf("rustJoin = %q, want it to end with instructions.md", joined)
	}
}

// No Rust counterpart: the Rust CLI reads whatever the specifier names. The
// inlined text is uploaded with the build, so it has to come from the project
// or one of its local packages.
func TestRefusesTextImportsFromOutsideTheProject(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	if err := os.MkdirAll(filepath.Join(root, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	const secret = "PRIVATE KEY MATERIAL"
	textModuleTestWrite(t, base, "id_rsa", secret)

	refused := func(t *testing.T, source, resolveDir string) {
		t.Helper()
		out, err := inlineTextModules(source, "src/agent.ts", resolveDir, []string{root})
		if err == nil || strings.Contains(out, secret) {
			t.Fatalf("the file outside the project was inlined: %q", out)
		}
		textModuleTestErrorContains(t, err, "which is outside the project")
		textModuleTestErrorContains(t, err, "id_rsa")
		if strings.Contains(err.Error(), secret) {
			t.Errorf("the error carries the file's contents: %v", err)
		}
	}
	t.Run("by ..", func(t *testing.T) {
		refused(t, "import key from \"../../id_rsa\" with { type: \"text\" };\n", filepath.Join(root, "src"))
	})
	t.Run("through a symlink inside the project", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(base, "id_rsa"), filepath.Join(root, "notes.md")); err != nil {
			t.Skipf("symlinks are not available: %v", err)
		}
		refused(t, "import key from \"./notes.md\" with { type: \"text\" };\n", root)
	})
	t.Run("through a symlinked directory inside the project", func(t *testing.T) {
		if err := os.Symlink(base, filepath.Join(root, "up")); err != nil {
			t.Skipf("symlinks are not available: %v", err)
		}
		refused(t, "import key from \"./up/id_rsa\" with { type: \"text\" };\n", root)
	})
	t.Run("a sibling whose name starts with the project's", func(t *testing.T) {
		sibling := filepath.Join(base, "project-secrets")
		if err := os.MkdirAll(sibling, 0o755); err != nil {
			t.Fatal(err)
		}
		textModuleTestWrite(t, sibling, "id_rsa", secret)
		refused(t, "import key from \"../project-secrets/id_rsa\" with { type: \"text\" };\n", root)
	})
}

func TestInlinesTextImportsFromInsideTheProjectAndItsLocalPackages(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "project")
	pkg := filepath.Join(base, "shared")
	for _, dir := range []string{filepath.Join(root, "src"), filepath.Join(root, "prompts"), pkg} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	textModuleTestWrite(t, filepath.Join(root, "prompts"), "system.md", "in the project")
	textModuleTestWrite(t, pkg, "prompt.md", "in a local package")
	const want = "const sp = `in the project`;\n"

	t.Run("up and back down inside the project", func(t *testing.T) {
		out, err := inlineTextModules("import sp from \"../prompts/system.md\" with { type: \"text\" };\n", "src/agent.ts", filepath.Join(root, "src"), []string{root})
		if err != nil || out != want {
			t.Fatalf("out = %q, %v", out, err)
		}
	})
	t.Run("a local package the build vendors", func(t *testing.T) {
		out, err := inlineTextModules("import sp from \"../shared/prompt.md\" with { type: \"text\" };\n", "agent.ts", root, []string{root, pkg})
		if err != nil || out != "const sp = `in a local package`;\n" {
			t.Fatalf("out = %q, %v", out, err)
		}
	})
	t.Run("a project reached through a symlink", func(t *testing.T) {
		link := filepath.Join(base, "link")
		if err := os.Symlink(root, link); err != nil {
			t.Skipf("symlinks are not available: %v", err)
		}
		source := "import sp from \"../prompts/system.md\" with { type: \"text\" };\n"
		// The root named through the link, and the canonical root with files
		// named through the link.
		for _, roots := range [][]string{{link}, {root}} {
			out, err := inlineTextModules(source, "src/agent.ts", filepath.Join(link, "src"), roots)
			if err != nil || out != want {
				t.Fatalf("roots %v: out = %q, %v", roots, out, err)
			}
		}
	})
	t.Run("a symlink that stays inside the project", func(t *testing.T) {
		if err := os.Symlink(filepath.Join(root, "prompts", "system.md"), filepath.Join(root, "alias.md")); err != nil {
			t.Skipf("symlinks are not available: %v", err)
		}
		out, err := inlineTextModules("import sp from \"./alias.md\" with { type: \"text\" };\n", "agent.ts", root, []string{root})
		if err != nil || out != want {
			t.Fatalf("out = %q, %v", out, err)
		}
	})
}
