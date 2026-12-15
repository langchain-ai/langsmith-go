package mda

// Port of crates/mda/src/project.rs: discovery of a Managed Deep Agent project
// on disk. Loading scans the project root, collects every file that should be
// carried into the build, and locates the agent entry (agent.ts / agent.tsx /
// agent.py) that exports the named `agent`.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// agentEntrypoints are the candidate agent entry files, in priority order.
var agentEntrypoints = []string{"agent.ts", "agent.tsx", "agent.py"}

// userRuntimePackage is the authoring package projects depend on.
const userRuntimePackage = "managed-deepagents"

// junkDirs are tooling / OS cache directories that are never meaningful source
// or skill content.
var junkDirs = []string{"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache"}

// junkFiles are OS junk files that are often binary (and abort UTF-8 Context
// Hub sync).
var junkFiles = []string{".DS_Store", "Thumbs.db", "desktop.ini"}

// ignoredFiles are files never carried into the compiled output. Other
// lockfiles would override the installer and the lock generated for the
// rewritten package.json.
var ignoredFiles = []string{
	".env", ".DS_Store", "Thumbs.db", "desktop.ini", "pnpm-lock.yaml", "yarn.lock", "bun.lock",
	"bun.lockb", "npm-shrinkwrap.json",
}

// Language is the language a project is authored in.
type Language int

const (
	// TypeScript projects have an agent.ts or agent.tsx entry.
	TypeScript Language = iota
	// Python projects have an agent.py entry.
	Python
)

// languageOfEntry is the language of an agent entry file name.
func languageOfEntry(name string) Language {
	if strings.HasSuffix(name, ".py") {
		return Python
	}
	return TypeScript
}

// Label is the human-readable label for CLI messaging.
func (l Language) Label() string {
	if l == Python {
		return "Python"
	}
	return "TypeScript"
}

// String is the lowercase form the Rust CLI serializes.
func (l Language) String() string {
	if l == Python {
		return "python"
	}
	return "typescript"
}

// Extension is the source file extension (no dot) for authored modules.
func (l Language) Extension() string {
	if l == Python {
		return "py"
	}
	return "ts"
}

// ManifestName is the package manifest file name for projects in this language.
func (l Language) ManifestName() string {
	if l == Python {
		return "pyproject.toml"
	}
	return "package.json"
}

// ident is the spelling an author uses for an API name in this language. CLI
// messages quote authored code, so a Python project must never be told to edit
// `defineDeepAgent` (and a TypeScript one never `define_deep_agent`).
func (l Language) ident(typescript, python string) string {
	if l == Python {
		return python
	}
	return typescript
}

// stringArgument is a string argument written the way this language passes it
// (`name: "research-assistant"` / `name="research-assistant"`).
func (l Language) stringArgument(key, value string) string {
	if l == Python {
		return fmt.Sprintf("%s=\"%s\"", key, value)
	}
	return fmt.Sprintf("%s: \"%s\"", key, value)
}

// Project is a loaded Managed Deep Agent project.
type Project struct {
	// Root is the absolute, symlink-resolved path to the project root.
	Root string
	// Language is the detected project language.
	Language Language
	// AgentFile is the agent entry file, relative to Root.
	AgentFile string
	// Files are all files to carry into the build, relative to Root, sorted.
	Files []string
}

// WithoutEnvFile leaves an --env-file that lives in the project out of the
// build. Discovery already skips .env and .env.*; this covers other names
// (config/staging.env), whose secrets would otherwise be copied into the build
// and uploaded with a deploy. envFile is "" when the flag was not given.
func (p *Project) WithoutEnvFile(envFile string) *Project {
	if envFile == "" {
		return p
	}
	// Root is canonical, so the env file must be too before stripping.
	resolved, ok := canonicalize(envFile)
	if !ok {
		return p
	}
	rel, err := filepath.Rel(p.Root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return p
	}
	p.Files = slices.DeleteFunc(p.Files, func(file string) bool { return file == rel })
	return p
}

// projectLoadError marks a failure of the directory to be a loadable project
// (what LoadProject reports under the Rust CLI's `project` error category),
// which some callers treat as "there is no project here" rather than as a
// failure.
type projectLoadError struct{ error }

func (e projectLoadError) Unwrap() error { return e.error }

func projectFailure(err error) error {
	return exitcode.WithCode(projectLoadError{err}, exitcode.Input)
}

func isProjectError(err error) bool {
	var marked projectLoadError
	return errors.As(err, &marked)
}

// LoadProject loads and validates the project rooted at root.
func LoadProject(root string) (*Project, error) {
	if err := EnsureProjectDir(root); err != nil {
		return nil, err
	}
	resolved, ok := canonicalize(root)
	if !ok {
		return nil, projectFailure(fmt.Errorf("failed to resolve project root %s", root))
	}
	root = resolved

	var files []string
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if isIgnoredDir(path) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if isIgnoredFile(rel) || isCodingAgentFile(rel) {
			return nil
		}
		files = append(files, rel)
		return nil
	})
	if err != nil {
		return nil, err
	}
	slices.SortFunc(files, comparePaths)

	hasTypeScriptEntry := slices.Contains(files, "agent.ts") || slices.Contains(files, "agent.tsx")
	if hasTypeScriptEntry && slices.Contains(files, "agent.py") {
		return nil, projectFailure(fmt.Errorf(
			"ambiguous project in %s: found both TypeScript and Python agent entry files", root,
		))
	}
	for _, name := range agentEntrypoints {
		if slices.Contains(files, name) {
			return &Project{Root: root, Language: languageOfEntry(name), AgentFile: name, Files: files}, nil
		}
	}
	return nil, notAProject(root)
}

// comparePaths orders relative paths component by component, as the Rust CLI
// sorts its file list.
func comparePaths(a, b string) int {
	return slices.Compare(
		strings.Split(a, string(filepath.Separator)),
		strings.Split(b, string(filepath.Separator)),
	)
}

// ValidateAuthoringPackageVersion rejects an exact Authoring Package version
// that differs from the bundled runtime. Ranges and non-registry sources are
// intentionally left to their package managers; this check only handles the
// exact pins generated by `mda init`.
func ValidateAuthoringPackageVersion(project *Project, expected string) error {
	var declared string
	var err error
	if project.Language == Python {
		declared, err = declaredPythonAuthoringVersion(project.Root)
	} else {
		declared, err = declaredTypeScriptAuthoringVersion(project.Root)
	}
	if err != nil {
		return err
	}
	if declared == "" || declared == expected {
		return nil
	}
	uninstall, run := "npm uninstall -g managed-deepagents", "npx mda <command>"
	if project.Language == Python {
		uninstall, run = "uv tool uninstall managed-deepagents", "uv run mda <command>"
	}
	// The mda CLI's wording, kept verbatim: its string continuation drops the
	// indentation the Rust source appears to give the two commands.
	return errors.New("managed-deepagents version mismatch: project declares " + declared +
		", but this mda CLI bundles " + expected + ".\n\n" +
		"A globally installed `mda` is likely shadowing the project CLI. Uninstall the global " +
		"CLI and run the project-local one instead:\n\n" +
		uninstall + "\n" +
		run)
}

func declaredTypeScriptAuthoringVersion(root string) (string, error) {
	path := filepath.Join(root, "package.json")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", nil
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", path, err)
	}
	var manifest map[string]json.RawMessage
	if err := json.Unmarshal(contents, &manifest); err != nil {
		return "", fmt.Errorf("failed to parse %s: %w", path, err)
	}
	for _, section := range []string{"dependencies", "devDependencies"} {
		var dependencies map[string]json.RawMessage
		if json.Unmarshal(manifest[section], &dependencies) != nil {
			continue
		}
		var specifier string
		if json.Unmarshal(dependencies[userRuntimePackage], &specifier) != nil {
			continue
		}
		if _, present := dependencies[userRuntimePackage]; !present {
			continue
		}
		return exactRegistryVersion(specifier), nil
	}
	return "", nil
}

func declaredPythonAuthoringVersion(root string) (string, error) {
	path := filepath.Join(root, "pyproject.toml")
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return "", nil
	}
	contents, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", path, err)
	}
	var manifest struct {
		Project struct {
			Dependencies []any `toml:"dependencies"`
		} `toml:"project"`
	}
	if err := toml.Unmarshal(contents, &manifest); err != nil {
		return "", fmt.Errorf("failed to parse %s: %w", path, err)
	}
	for _, item := range manifest.Project.Dependencies {
		dependency, ok := item.(string)
		if !ok {
			continue
		}
		name, version, found := strings.Cut(dependency, "==")
		if !found || canonicalPackageName(strings.TrimSpace(name)) != userRuntimePackage {
			continue
		}
		return exactRegistryVersion(version), nil
	}
	return "", nil
}

// exactRegistryVersion is specifier when it is an exact registry version, else "".
func exactRegistryVersion(specifier string) string {
	version := strings.TrimSpace(specifier)
	if version == "" || version[0] < '0' || version[0] > '9' {
		return ""
	}
	for i := 0; i < len(version); i++ {
		c := version[i]
		if !isASCIILetter(c) && !(c >= '0' && c <= '9') && !strings.ContainsRune(".+-", rune(c)) {
			return ""
		}
	}
	return version
}

func canonicalPackageName(name string) string {
	return strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name))
}

// isIgnoredFile reports whether path's final component is a file that should
// be skipped when scanning a project for compile/deploy inputs.
func isIgnoredFile(path string) bool {
	name := filepath.Base(path)
	return slices.Contains(ignoredFiles, name) || strings.HasPrefix(name, ".env.") || isBytecodeFileName(name)
}

// isCodingAgentFile reports whether rel is the project-root AGENTS.md, which
// guides the coding agent editing the project rather than the deployed agent.
// Only the root copy is skipped: agent code may read a nested AGENTS.md at
// runtime, so that one stays in the build.
func isCodingAgentFile(rel string) bool { return rel == "AGENTS.md" }

// isJunkDir reports whether path's final component is a tooling/OS cache
// directory. Safe to apply under skills/**, unlike isIgnoredDir, which also
// skips ordinary names such as build / dist / evals / memories.
func isJunkDir(path string) bool { return slices.Contains(junkDirs, filepath.Base(path)) }

// isJunkFile reports whether path's final component is OS junk or Python
// bytecode. Safe to apply under skills/**.
func isJunkFile(path string) bool {
	name := filepath.Base(path)
	return slices.Contains(junkFiles, name) || isBytecodeFileName(name)
}

func isBytecodeFileName(name string) bool {
	return strings.HasSuffix(name, ".pyc") || strings.HasSuffix(name, ".pyo")
}

// ignoredDirs are directories never carried into the compiled output.
var ignoredDirs = []string{
	"node_modules", ".git", ".mda", "mda_evals", "evals", ".deepagents", ".agents", ".claude",
	".cursor", ".factory", ".gemini", ".opencode", "memories", "dist", "build", ".venv", "venv",
	"__pycache__", ".pytest_cache", ".mypy_cache", ".ruff_cache",
}

func isIgnoredDir(path string) bool {
	return slices.Contains(ignoredDirs, filepath.Base(path))
}

// HasAgentEntry reports whether dir directly holds an agent entry file, which
// is what makes a directory a Managed Deep Agent project.
func HasAgentEntry(dir string) bool {
	for _, name := range agentEntrypoints {
		if info, err := os.Stat(filepath.Join(dir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

// EnsureProjectDir rejects path unless it is a directory holding an agent
// entry file, with the message every project command gives for a wrong
// working directory.
func EnsureProjectDir(path string) error {
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return projectFailure(fmt.Errorf("project root %s is not a directory", path))
	}
	if !HasAgentEntry(path) {
		return notAProject(path)
	}
	return nil
}

func canonicalize(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", false
	}
	return resolved, true
}

// notAProject is the error for a directory without an agent entry.
func notAProject(dir string) error {
	if resolved, ok := canonicalize(dir); ok {
		dir = resolved
	}
	cwd := ""
	if wd, err := os.Getwd(); err == nil {
		cwd, _ = canonicalize(wd)
	}
	// The mda CLI's wording, kept verbatim: sentences, not a Go error string.
	return projectFailure(errors.New(notAProjectMessage(dir, cwd)))
}

// notAProjectMessage explains that dir is not a project and names the
// likeliest way to reach one. cwd ("" when unknown) decides how the suggested
// `cd` is spelled: relative when dir is the working directory, absolute
// otherwise.
func notAProjectMessage(dir, cwd string) string {
	last := len(agentEntrypoints) - 1
	expected := strings.Join(agentEntrypoints[:last], ", ") + ", or " + agentEntrypoints[last]
	inCwd := cwd != "" && cwd == dir
	var hint string
	if child, ok := nearbyChildProject(dir); ok {
		target := child
		if inCwd {
			target = filepath.Base(child)
		}
		hint = fmt.Sprintf("Found a project in %s. Run `cd %s` first.", target, shellWord(target))
	} else if root, depth, ok := nearbyAncestorProject(dir); ok {
		target := root
		if inCwd {
			target = strings.TrimSuffix(strings.Repeat("../", depth), "/")
		}
		hint = fmt.Sprintf("This directory is inside the project at %s. Run `cd %s` first.", root, shellWord(target))
	} else {
		hint = "Run `mda init <name>` to create one, or `cd` into an existing project."
	}
	return fmt.Sprintf("%s is not a Managed Deep Agent project (no %s found).\n%s", dir, expected, hint)
}

// nearbyChildProject is the only immediate subdirectory holding an agent
// entry: the usual result of forgetting to `cd` after `mda init`.
func nearbyChildProject(dir string) (string, bool) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", false
	}
	var found []string
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path)
		if err != nil || !info.IsDir() || isIgnoredDir(path) || strings.HasPrefix(entry.Name(), ".") || !HasAgentEntry(path) {
			continue
		}
		found = append(found, path)
		if len(found) > 1 {
			return "", false
		}
	}
	if len(found) == 1 {
		return found[0], true
	}
	return "", false
}

// nearbyAncestorProject is the closest enclosing project, depth levels up (for
// example when working in its tools/ directory).
func nearbyAncestorProject(dir string) (root string, depth int, ok bool) {
	current := dir
	for depth := 1; ; depth++ {
		parent := filepath.Dir(current)
		if parent == current {
			return "", 0, false
		}
		if HasAgentEntry(parent) {
			return parent, depth, true
		}
		current = parent
	}
}

// shellWord is path as a single shell word, quoted only when it needs to be.
func shellWord(path string) string {
	plain := true
	for _, c := range path {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("/._-", c)) {
			plain = false
			break
		}
	}
	switch {
	case plain:
		return path
	case runtime.GOOS == "windows":
		return "'" + strings.ReplaceAll(path, "'", "''") + "'"
	default:
		return "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	}
}
