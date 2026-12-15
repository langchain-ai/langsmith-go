package mda

// Port of crates/mda/src/compile/discovery.rs: locating the optional
// instructions, opt-in sandbox and connectors declarations, and building the
// import specifiers the generated entry module uses to reach the author's
// declarations.
//
// The identity and memory entry finders live next to their extractors
// (identity.go, memory_decl.go).

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// sandboxDir holds the managed sandbox declaration and provisioning script.
	sandboxDir = "sandbox"
	// sandboxSetupFile is the provisioning script synced and run once per
	// newly created sandbox.
	sandboxSetupFile = "setup.sh"
)

// readInstructions reads the instructions.md sitting next to the agent file,
// if present.
//
// Eval entries still embed this prompt directly. Local/deploy prefer the
// Context Hub mock / Hub repo.
func readInstructions(project *Project) (string, bool, error) {
	path := filepath.Join(projectContextRoot(project), InstructionsFile)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", false, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return "", false, err
	}
	return contents, true, nil
}

// readUTF8File reads a file as Rust's fs::read_to_string does, with the same
// "failed to read <path>" context.
func readUTF8File(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", path, err)
	}
	return string(data), nil
}

// pathComponents splits a relative path into its components.
func pathComponents(rel string) []string {
	if rel == "" || rel == "." {
		return nil
	}
	return strings.Split(filepath.Clean(rel), string(filepath.Separator))
}

// projectHasSkills reports whether the project carries any skills/ file into
// the build. It tests the copied file list rather than the disk so the answer
// matches what lands in the artifact.
func projectHasSkills(project *Project) bool {
	rel := SkillsDir
	if parent := filepath.Dir(project.AgentFile); parent != "." {
		rel = filepath.Join(parent, SkillsDir)
	}
	prefix := rel + string(filepath.Separator)
	return slices.ContainsFunc(project.Files, func(path string) bool {
		return strings.HasPrefix(path, prefix) && len(path) > len(prefix)
	})
}

// sandboxEntryCandidates is the candidate sandbox/ index modules for a
// language, in priority order.
func sandboxEntryCandidates(language Language) []string {
	if language == Python {
		return []string{filepath.Join("sandbox", "__init__.py")}
	}
	return []string{
		filepath.Join("sandbox", "index.ts"),
		filepath.Join("sandbox", "index.tsx"),
		filepath.Join("sandbox", "index.mts"),
		filepath.Join("sandbox", "index.cts"),
	}
}

// findSandboxEntry locates the sandbox/ index module that exports the named
// `sandbox` declaration, if the project configures one.
func findSandboxEntry(project *Project) (string, bool) {
	return findProjectEntry(project, sandboxEntryCandidates(project.Language))
}

// pluginModuleExtensions is the module file extensions that can hold a
// connector or channel, per language.
func pluginModuleExtensions(language Language) []string {
	if language == Python {
		return []string{"py"}
	}
	return []string{"ts", "tsx", "mts", "cts"}
}

// rustFileStem is Path::file_stem: the file name without its last extension,
// keeping a leading dot.
func rustFileStem(path string) string {
	name := filepath.Base(path)
	if name == "." || name == string(filepath.Separator) {
		return ""
	}
	index := strings.LastIndexByte(name, '.')
	if index <= 0 {
		return name
	}
	return name[:index]
}

// rustExtension is Path::extension: the text after the last dot of the file
// name, when the name does not start with that dot.
func rustExtension(path string) (string, bool) {
	name := filepath.Base(path)
	index := strings.LastIndexByte(name, '.')
	if index <= 0 {
		return "", false
	}
	return name[index+1:], true
}

// withoutExtension is Path::with_extension("").
func withoutExtension(path string) string {
	if _, ok := rustExtension(path); !ok {
		return path
	}
	return path[:strings.LastIndexByte(path, '.')]
}

// isCoLocatedTestModule reports whether path looks like a co-located unit-test
// module under a plugin dir. These are never plugins even when they re-import
// a `connector` binding or sit next to a real module.
func isCoLocatedTestModule(path string) bool {
	stem := rustFileStem(path)
	if stem == "" {
		return false
	}
	lower := asciiLower(stem)
	return strings.HasSuffix(lower, ".test") ||
		strings.HasSuffix(lower, ".spec") ||
		strings.HasPrefix(lower, "test_") ||
		strings.HasSuffix(lower, "_test")
}

// asciiLower lowercases ASCII letters only, as to_ascii_lowercase does.
func asciiLower(text string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, text)
}

// isPluginModule reports whether path is a plugin module directly under the
// project's top-level directory. The parent must be exactly directory, so a
// nested directory of the same name elsewhere in the tree is never
// misdiscovered. Python package initializers and co-located unit tests are
// excluded.
func isPluginModule(path, directory string, language Language) bool {
	if filepath.Dir(path) != directory {
		return false
	}
	if language == Python && filepath.Base(path) == "__init__.py" {
		return false
	}
	if isCoLocatedTestModule(path) {
		return false
	}
	ext, ok := rustExtension(path)
	return ok && slices.Contains(pluginModuleExtensions(language), ext)
}

// findLegacyConnectorEntries is the modules directly under the removed
// top-level connectors/ layout.
func findLegacyConnectorEntries(project *Project) []string {
	return findPluginEntries(project, "connectors")
}

// mcpEntryCandidates is the candidate MCP declaration modules under tools/,
// in priority order.
func mcpEntryCandidates(language Language) []string {
	if language == Python {
		return []string{filepath.Join("tools", "mcp.py")}
	}
	return []string{
		filepath.Join("tools", "mcp.ts"),
		filepath.Join("tools", "mcp.tsx"),
		filepath.Join("tools", "mcp.mts"),
		filepath.Join("tools", "mcp.cts"),
	}
}

// findMcpEntry locates the canonical MCP declaration, if the project defines
// one.
func findMcpEntry(project *Project) (string, bool) {
	return findProjectEntry(project, mcpEntryCandidates(project.Language))
}

// findChannelEntries locates every channel candidate module directly under
// channels/, sorted by path for deterministic generated output.
func findChannelEntries(project *Project) []string {
	return findPluginEntries(project, "channels")
}

// findPluginEntries is the plugin modules directly under the top-level
// directory, sorted by path.
func findPluginEntries(project *Project, directory string) []string {
	var entries []string
	for _, path := range project.Files {
		if isPluginModule(path, directory, project.Language) {
			entries = append(entries, path)
		}
	}
	slices.SortFunc(entries, comparePaths)
	return entries
}

func hasFilesUnder(project *Project, directory string) bool {
	return slices.ContainsFunc(project.Files, func(path string) bool {
		components := pathComponents(path)
		return len(components) > 0 && components[0] == directory
	})
}

// misspelledChannelDirectoryWarning is the advisory for a project with a
// top-level channel/ tree but no channels/. Returned rather than printed so
// callers render it once their own output is settled.
func misspelledChannelDirectoryWarning(project *Project) (string, bool) {
	if hasFilesUnder(project, "channels") || !hasFilesUnder(project, "channel") {
		return "", false
	}
	return "found `channel/`, but channel deploys are discovered from `channels/` — check the directory name", true
}

// languageDirEntries is the language source modules that are direct children
// of dir (e.g. schedules/). Unlike channels, Python __init__.py and co-located
// tests are included.
func languageDirEntries(project *Project, dir string) []string {
	var entries []string
	for _, rel := range project.Files {
		if isLanguageDirEntry(rel, dir, project.Language) {
			entries = append(entries, rel)
		}
	}
	return entries
}

func isLanguageDirEntry(rel, dir string, language Language) bool {
	if filepath.Dir(rel) != dir {
		return false
	}
	ext, ok := rustExtension(rel)
	return ok && slices.Contains(pluginModuleExtensions(language), ext)
}

// entryStemName is the file-stem name for a discovered schedule/connector
// entry.
func entryStemName(rel, kind string) (string, error) {
	if stem := rustFileStem(rel); stem != "" {
		return stem, nil
	}
	return "", fmt.Errorf("invalid %s file name %s", kind, rel)
}

// browserEntryCandidates is the candidate root `browser` modules for a
// language, in priority order. Browser use is opt-in.
func browserEntryCandidates(language Language) []string {
	if language == Python {
		return []string{"browser.py"}
	}
	return []string{"browser.ts", "browser.tsx", "browser.mts", "browser.cts"}
}

// findBrowserEntry locates the root `browser` module, if the project opts into
// browser use.
func findBrowserEntry(project *Project) (string, bool) {
	return findProjectEntry(project, browserEntryCandidates(project.Language))
}

// readSetupScript reads sandbox/setup.sh, if present.
func readSetupScript(project *Project) (string, bool, error) {
	rel := filepath.Join(sandboxDir, sandboxSetupFile)
	if !slices.Contains(project.Files, rel) {
		return "", false, nil
	}
	contents, err := readUTF8File(filepath.Join(project.Root, rel))
	if err != nil {
		return "", false, err
	}
	return contents, true, nil
}

// sandboxImportSpecifier builds the import specifier the generated entry uses
// to reach the user's `sandbox` declaration. TypeScript imports are
// extensionless and module-relative (./sandbox/index). Python imports use the
// dotted package path, collapsing the __init__ module to its package.
func sandboxImportSpecifier(sandboxEntry string, language Language) string {
	if language == TypeScript {
		return agentImportSpecifier(sandboxEntry, language)
	}
	var parts []string
	for _, part := range pathComponents(withoutExtension(sandboxEntry)) {
		if part != "__init__" {
			parts = append(parts, part)
		}
	}
	return strings.Join(parts, ".")
}

// agentImportSpecifier builds the import specifier the generated entry uses to
// reach the user's agent definition. TypeScript imports are extensionless and
// module-relative (./agent, ./src/agent). Python imports use the dotted module
// path rooted at the build directory (agent, src.agent).
func agentImportSpecifier(agentFile string, language Language) string {
	parts := pathComponents(withoutExtension(agentFile))
	if language == TypeScript {
		return "./" + strings.Join(parts, "/")
	}
	return strings.Join(parts, ".")
}

// toUnixPath renders a relative path with forward slashes
// (crates/mda/src/path_util.rs).
func toUnixPath(rel string) string {
	return filepath.ToSlash(rel)
}
