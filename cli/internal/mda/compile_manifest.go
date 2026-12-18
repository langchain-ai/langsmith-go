package mda

// Port of crates/mda/src/compile/manifest.rs: injecting the managed
// dependency stack into the build manifest, rewriting the
// `managed-deepagents` and local-package dependencies to point at the copies
// vendored into the build, and generating package-lock.json. The
// pyproject.toml half is in compile_manifest_python.go.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// npmLockfileTimeout caps `npm install --package-lock-only` so a hung
// registry fails the compile instead of stalling it.
const npmLockfileTimeout = 90 * time.Second

// AgentRuntime is where a deployed agent runs.
type AgentRuntime int

const (
	// AgentRuntimeAgentServer: an Agent Server serves the deployment and runs
	// every thread's graph.
	AgentRuntimeAgentServer AgentRuntime = iota
	// AgentRuntimeSandbox: each thread's agent runs as a thread program in a
	// sandbox of its own (`[tool.mda] runtime = "sandbox"`, Python only).
	AgentRuntimeSandbox
)

// readPackageJSON reads and parses dir/package.json. found is false when the
// file does not exist; a root that is not an object is returned as nil.
func readPackageJSON(path string) (manifest any, found bool, err error) {
	if info, statErr := os.Stat(path); statErr != nil || !info.Mode().IsRegular() {
		return nil, false, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, false, err
	}
	manifest, err = parseSerdeJSON(contents)
	if err != nil {
		return nil, false, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return manifest, true, nil
}

// writePackageJSON writes manifest pretty-printed with a trailing newline,
// leaving the file alone when its bytes already match.
func writePackageJSON(path string, manifest any) error {
	out, err := serdeJSONPretty(manifest)
	if err != nil {
		return fmt.Errorf("failed to serialize package.json: %w", err)
	}
	if _, err := writeIfChanged(path, []byte(out+"\n")); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// injectManagedDependencies injects the managed dependency stack into the
// build manifest: the always-required LangChain/LangGraph runtime
// dependencies plus the chat-model provider package inferred from the agent's
// `model`. An author-declared version always wins.
func injectManagedDependencies(project *Project, outDir string, includeLocalDev bool, model, modelOverride string, browser bool, runtime AgentRuntime) error {
	deps := append([]Dependency(nil), managedDependencies(project.Language)...)
	if browser {
		deps = append(deps, browserDependencies(project.Language)...)
	}
	if runtime == AgentRuntimeSandbox && project.Language == Python {
		deps = append(deps, pythonThreadProgram)
	}
	if includeLocalDev {
		deps = append(deps, localDevDependencies(project.Language)...)
	}
	selected := modelOverride
	if selected == "" {
		selected = model
	}
	if selected != "" {
		if provider, ok := providerDependencyForModel(selected, project.Language); ok {
			deps = append(deps, provider)
		}
	}
	if project.Language == Python {
		return mergePyprojectDeps(outDir, deps)
	}
	return mergePackageJSONDeps(outDir, deps)
}

// mergePackageJSONDeps merges deps into the build's package.json, adding only
// packages the author has not already declared. The dependency map is
// rewritten in sorted order for stable output.
func mergePackageJSONDeps(outDir string, deps []Dependency) error {
	path := filepath.Join(outDir, "package.json")
	manifest, found, err := readPackageJSON(path)
	if err != nil {
		return err
	}
	if !found {
		// No manifest to augment. A TypeScript build needs one to install
		// against, but that is reported by the downstream langgraph build.
		return nil
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		return fmt.Errorf("%s is not a JSON object", path)
	}
	if _, exists := object.Get("dependencies"); !exists {
		object.Set("dependencies", NewOrderedObject())
	}
	dependencies, ok := object.object("dependencies")
	if !ok {
		return fmt.Errorf("\"dependencies\" in %s is not an object", path)
	}
	for _, dep := range deps {
		if _, declared := dependencies.Get(dep.Name); !declared {
			dependencies.Set(dep.Name, dep.Version)
		}
	}
	dependencies.SortKeys()

	// `deepagents` still peers `langsmith@^0.7.1`. Mirror the build's
	// langsmith pin into `overrides` so `npm install --package-lock-only`
	// (and Host `npm ci`) can resolve until that peer range widens.
	if err := ensureLangsmithNpmOverride(object); err != nil {
		return err
	}
	return writePackageJSON(path, manifest)
}

// ensureLangsmithNpmOverride sets `overrides.langsmith` to the same range as
// `dependencies.langsmith`, overwriting any prior override so it cannot drift
// from the direct dependency (npm rejects that with EOVERRIDE). It does
// nothing when the build has no langsmith dependency.
func ensureLangsmithNpmOverride(manifest *OrderedObject) error {
	dependencies, ok := manifest.object("dependencies")
	if !ok {
		return nil
	}
	langsmith, ok := dependencies.str("langsmith")
	if !ok {
		return nil
	}
	if _, exists := manifest.Get("overrides"); !exists {
		manifest.Set("overrides", NewOrderedObject())
	}
	overrides, ok := manifest.object("overrides")
	if !ok {
		return errors.New("\"overrides\" in package.json is not an object")
	}
	overrides.Set("langsmith", langsmith)
	return nil
}

// rewriteRuntimeDependency rewrites the `managed-deepagents` dependency for
// the build language.
//
// TypeScript builds expose the runtime vendored under `__runtime__/` as an npm
// workspace package instead of a `file:` dependency, because hosted npm 11.x
// has crashed with `Exit handler never called!` when installing `file:` deps.
// Python builds point at the vendored `file://` URI.
func rewriteRuntimeDependency(language Language, outDir string, mode runtimePathMode) error {
	if language == Python {
		return rewritePyRuntimeDep(outDir, mode)
	}
	path := filepath.Join(outDir, "package.json")
	manifest, found, err := readPackageJSON(path)
	if err != nil || !found {
		return err
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		return fmt.Errorf("%s root must be a JSON object", path)
	}
	// Drop any registry/`file:` entry; the workspace package supplies the name.
	if dependencies, ok := object.object("dependencies"); ok {
		dependencies.SwapRemove(runtimePackage)
	}
	ensureWorkspace(object, runtimeDir)
	// Workspace roots are not published; keep npm from treating this as a
	// publishable package when it sees `workspaces`.
	object.Set("private", true)
	return writePackageJSON(path, manifest)
}

// ensureWorkspace makes `workspaces` list entry.
func ensureWorkspace(object *OrderedObject, entry string) {
	listed := func(packages []any) bool {
		for _, value := range packages {
			if text, ok := value.(string); ok && (text == entry || text == "./"+entry) {
				return true
			}
		}
		return false
	}
	workspaces, _ := object.Get("workspaces")
	switch typed := workspaces.(type) {
	case []any:
		if !listed(typed) {
			object.Set("workspaces", append(typed, entry))
		}
	case *OrderedObject:
		if _, exists := typed.Get("packages"); !exists {
			typed.Set("packages", []any{})
		}
		packages, _ := typed.Get("packages")
		if list, ok := packages.([]any); ok {
			if !listed(list) {
				typed.Set("packages", append(list, entry))
			}
		} else {
			typed.Set("packages", []any{entry})
		}
	default:
		object.Set("workspaces", []any{entry})
	}
}

// rewriteLocalPackageDependencies points the build manifest at the local
// packages vendored under `__local__/`. TypeScript links each copy as an npm
// workspace, like the runtime; Python follows mode (see rewritePyLocalDeps).
func rewriteLocalPackageDependencies(language Language, outDir string, packages []LocalPackage, mode runtimePathMode) error {
	if len(packages) == 0 {
		return nil
	}
	if language == Python {
		return rewritePyLocalDeps(outDir, packages, mode)
	}
	path := filepath.Join(outDir, "package.json")
	contents, err := readUTF8File(path)
	if err != nil {
		return err
	}
	manifest, err := parseSerdeJSON(contents)
	if err != nil {
		return fmt.Errorf("failed to parse %s: %w", path, err)
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		return fmt.Errorf("%s root must be a JSON object", path)
	}
	for _, pkg := range packages {
		if dependencies, ok := object.object("dependencies"); ok {
			dependencies.SwapRemove(pkg.Name)
		}
		ensureWorkspace(object, pkg.buildDir())
	}
	object.Set("private", true)
	return writePackageJSON(path, manifest)
}

// rewriteVendoredManifest rewrites the manifest of a vendored local package
// so its own local packages resolve to their sibling copies under
// `__local__/`.
func rewriteVendoredManifest(language Language, contents string, pkg LocalPackage, mode runtimePathMode) (string, error) {
	if language == Python {
		return rewriteVendoredPyManifest(contents, pkg, mode)
	}
	manifest, err := parseSerdeJSON(contents)
	if err != nil {
		return "", err
	}
	if object, ok := manifest.(*OrderedObject); ok {
		if dependencies, ok := object.object("dependencies"); ok {
			for _, name := range pkg.LocalDependencies {
				dependencies.SwapRemove(name)
			}
		}
	}
	out, err := serdeJSONPretty(manifest)
	if err != nil {
		return "", err
	}
	return out + "\n", nil
}

// requirementName is the package name of a PEP 508 requirement string: the
// leading run of name characters before any version specifier or extras.
func requirementName(requirement string) string {
	requirement = strings.TrimLeft(requirement, " \t\n\r\f\v")
	end := 0
	for end < len(requirement) {
		char := requirement[end]
		if !isASCIILetter(char) && !isASCIIDigit(char) && char != '-' && char != '_' && char != '.' {
			break
		}
		end++
	}
	return requirement[:end]
}

// canonicalRequirementName is the PEP 503-style canonical package name used
// to compare requirement strings: the leading name lowercased with `_` and
// `.` folded to `-`.
func canonicalRequirementName(requirement string) string {
	return strings.NewReplacer("_", "-", ".", "-").Replace(asciiLower(requirementName(requirement)))
}

// stripPackageJSONDevDependencies drops author `devDependencies` from the
// deploy build's package.json. Hosted builds run `npm ci` with no
// `--omit=dev`, so UI tooling would otherwise be installed on Linux and pull
// optional peers that macOS lockfile generation often omits.
func stripPackageJSONDevDependencies(outDir string) error {
	path := filepath.Join(outDir, "package.json")
	manifest, found, err := readPackageJSON(path)
	if err != nil || !found {
		return err
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		return nil
	}
	if _, removed := object.SwapRemove("devDependencies"); !removed {
		return nil
	}
	out, err := serdeJSONPretty(manifest)
	if err != nil {
		return fmt.Errorf("failed to serialize package.json: %w", err)
	}
	if err := os.WriteFile(path, []byte(out+"\n"), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// lockInputMarker records the input that produced the current lockfile: the
// package.json bytes, plus vendored local package manifests, that generated
// package-lock.json. Watch rebuilds skip `npm install --package-lock-only`
// when it matches.
const lockInputMarker = ".mda-lock-input"

// lockfileGenerator materializes package-lock.json in outDir and records pkg
// as its input. Tests replace it so they stay offline.
type lockfileGenerator func(ctx context.Context, outDir string, pkg []byte) error

// generateLockfile runs `npm install --package-lock-only` in the build output
// to generate a package-lock.json that matches the rewritten package.json.
// The remote builder runs `npm ci`, which requires a lockfile.
//
// It skips when package-lock.json already exists and was generated from the
// same manifest bytes (see lockInputMarker).
func generateLockfile(ctx context.Context, outDir string, materialize lockfileGenerator) error {
	pkgPath := filepath.Join(outDir, "package.json")
	if info, err := os.Stat(pkgPath); err != nil || !info.Mode().IsRegular() {
		return nil
	}
	// npm regenerates into an existing npm-shrinkwrap.json, so drop it and
	// the marker that may vouch for a lock npm never wrote.
	removed, err := removeIfPresent(filepath.Join(outDir, "npm-shrinkwrap.json"))
	if err != nil {
		return err
	}
	if removed {
		if _, err := removeIfPresent(filepath.Join(outDir, lockInputMarker)); err != nil {
			return err
		}
	}
	pkg, err := os.ReadFile(pkgPath)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", pkgPath, err)
	}
	for _, manifest := range vendoredManifests(outDir, "package.json") {
		path := filepath.Join(outDir, manifest)
		contents, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", path, err)
		}
		pkg = append(append(pkg, manifest...), contents...)
	}
	lockPath := filepath.Join(outDir, "package-lock.json")
	if info, err := os.Stat(lockPath); err == nil && info.Mode().IsRegular() {
		if marker, err := os.ReadFile(filepath.Join(outDir, lockInputMarker)); err == nil && bytes.Equal(marker, pkg) {
			return nil
		}
	}
	if materialize == nil {
		materialize = materializeNpmLockfile
	}
	return materialize(ctx, outDir, pkg)
}

func materializeNpmLockfile(ctx context.Context, outDir string, pkg []byte) error {
	args := []string{"install", "--package-lock-only", "--include=optional"}
	command := npmProgram() + " " + strings.Join(args, " ")
	output, err := procutil.OutputWithTimeout(ctx, npmLockfileTimeout, outDir, npmProgram(), args...)
	if err != nil {
		if IsCancellation(err) {
			return err
		}
		return fmt.Errorf("failed to run %s: %w", command, err)
	}
	if !output.Success() {
		return childFailed(output.Stderr, command+" failed")
	}
	marker := filepath.Join(outDir, lockInputMarker)
	if err := os.WriteFile(marker, pkg, 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", marker, err)
	}
	return nil
}

// removeIfPresent deletes path if it exists; false when it was already
// absent.
func removeIfPresent(path string) (bool, error) {
	err := os.Remove(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, os.ErrNotExist):
		return false, nil
	}
	return false, fmt.Errorf("failed to remove %s: %w", path, err)
}
