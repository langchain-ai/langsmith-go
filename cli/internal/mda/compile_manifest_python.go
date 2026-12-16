package mda

// Port of the Python half of crates/mda/src/compile/manifest.rs: reading
// `[tool.mda]` and `requires-python` from the authored pyproject.toml, and
// every edit the build makes to the pyproject.toml it ships (packaging,
// dependency injection, the vendored runtime and local-package requirements).
//
// The edits go through the toml_edit port in toml_edit.go, in the order the
// Rust CLI applies them, so the rewritten file keeps the author's comments,
// ordering and spacing exactly as toml_edit would.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// pyprojectConfig is the compatibility, deployment target and runtime read
// from the authored pyproject.toml.
type pyprojectConfig struct {
	requiresPython    string
	hasRequiresPython bool
	pythonVersion     string
	hasPythonVersion  bool
	runtime           AgentRuntime
}

func readPyprojectConfig(projectRoot string) (pyprojectConfig, error) {
	path := filepath.Join(projectRoot, "pyproject.toml")
	if !isRegularFile(path) {
		return pyprojectConfig{}, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return pyprojectConfig{}, err
	}
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return pyprojectConfig{}, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	readString := func(item *tomlItem, field string) (string, bool, error) {
		if item == nil {
			return "", false, nil
		}
		value, ok := item.asString()
		if !ok {
			return "", false, fmt.Errorf("%s in %s must be a quoted string", field, path)
		}
		return value, true, nil
	}
	toolMda := func(key string) *tomlItem {
		return doc.root.get("tool").get("mda").get(key)
	}
	var config pyprojectConfig
	runtime, hasRuntime, err := readString(toolMda("runtime"), "[tool.mda] runtime")
	if err != nil {
		return pyprojectConfig{}, err
	}
	switch {
	case !hasRuntime || runtime == "agent-server":
		config.runtime = AgentRuntimeAgentServer
	case runtime == "sandbox":
		config.runtime = AgentRuntimeSandbox
	default:
		return pyprojectConfig{}, fmt.Errorf(
			"[tool.mda] runtime in %s must be \"agent-server\" or \"sandbox\" (got %s)", path, rustDebugString(runtime))
	}
	config.requiresPython, config.hasRequiresPython, err = readString(
		doc.root.get("project").get("requires-python"), "[project] requires-python")
	if err != nil {
		return pyprojectConfig{}, err
	}
	config.pythonVersion, config.hasPythonVersion, err = readString(toolMda("python-version"), "[tool.mda] python-version")
	if err != nil {
		return pyprojectConfig{}, err
	}
	return config, nil
}

// syntheticPyproject is the manifest written for a project that has none.
const syntheticPyproject = "[project]\nname = \"mda-agent\"\nversion = \"0.0.0\"\nrequires-python = \">=3.11\"\ndependencies = []\n"

// readPyprojectDocument reads and parses path for editing.
func readPyprojectDocument(path string) (*tomlDocument, error) {
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return doc, nil
}

func writePyprojectDocument(path string, doc *tomlDocument) error {
	if err := os.WriteFile(path, []byte(doc.String()), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// configurePythonPackaging makes a compiled Python build installable as a
// dependency-only project.
//
// LangSmith installs the project with `pip install -e .`, which triggers
// setuptools flat-layout auto-discovery — and that fails on the MDA folder
// convention (`tools/`, `middleware/`, `skills/` look like competing
// top-level packages). The agent itself runs from source on `sys.path`, so
// the install only needs to bring in dependencies.
//
// When the compile output has no manifest, a minimal one is synthesized so
// dependency injection and `pip install -e .` still work.
func configurePythonPackaging(outDir string) error {
	path := filepath.Join(outDir, "pyproject.toml")
	if !isRegularFile(path) {
		if err := os.WriteFile(path, []byte(syntheticPyproject), 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", path, err)
		}
	}
	doc, err := readPyprojectDocument(path)
	if err != nil {
		return err
	}
	// Respect an author-declared build system; only fix the default case.
	if doc.root.containsKey("build-system") {
		return nil
	}
	requires := newTomlArray()
	requires.push(newTomlString("setuptools>=61"))
	buildSystem := &tomlTable{}
	buildSystem.set("requires", tomlValueItem(requires))
	buildSystem.set("build-backend", tomlValueItem(newTomlString("setuptools.build_meta")))
	doc.root.insert("build-system", tomlTableItem(buildSystem))

	// Disable setuptools package auto-discovery: no user modules are
	// installed, only dependencies.
	newTable := func() *tomlItem { return tomlTableItem(&tomlTable{}) }
	tool := doc.root.entryOrInsert("tool", newTable).asTable()
	if tool == nil {
		return fmt.Errorf("[tool] in %s is not a table", path)
	}
	setuptools := tool.entryOrInsert("setuptools", newTable).asTable()
	if setuptools == nil {
		return fmt.Errorf("[tool.setuptools] in %s is not a table", path)
	}
	setuptools.set("py-modules", tomlValueItem(newTomlArray()))
	return writePyprojectDocument(path, doc)
}

// runtimePathMode is where the vendored Python runtime dependency resolves.
type runtimePathMode int

const (
	// runtimePathAbsoluteDev: an absolute `file://` URI rooted at the local
	// build output (dev installs).
	runtimePathAbsoluteDev runtimePathMode = iota
	// runtimePathDeploy: the LangSmith deploy layout under `/deps/source`.
	runtimePathDeploy
	// runtimePathRelative: a portable URI for eval artifacts uploaded into
	// trial containers.
	runtimePathRelative
)

func tomlUvSources(doc *tomlDocument) *tomlTable {
	return doc.root.get("tool").get("uv").get("sources").asTableLike()
}

func tomlProjectDependencies(doc *tomlDocument) *tomlValue {
	return doc.root.get("project").get("dependencies").asArray()
}

// tomlUvSourcesMut is the `get_mut` chain toml_edit callers use to reach
// `[tool.uv.sources]` for writing. Like toml_edit's, it leaves a mark when the
// path is incomplete: a `[tool]` table without `uv` gains `uv = {}`.
func tomlUvSourcesMut(doc *tomlDocument) *tomlTable {
	return doc.root.get("tool").getMut("uv").getMut("sources").asTableLike()
}

func tomlProjectDependenciesMut(doc *tomlDocument) *tomlValue {
	return doc.root.get("project").getMut("dependencies").asArray()
}

// rewritePyRuntimeDep points the `managed-deepagents` requirement at the
// runtime vendored under `__runtime__/`.
func rewritePyRuntimeDep(outDir string, mode runtimePathMode) error {
	path := filepath.Join(outDir, "pyproject.toml")
	if !isRegularFile(path) {
		return nil
	}
	doc, err := readPyprojectDocument(path)
	if err != nil {
		return err
	}
	// A runtime source would win over the vendored copy, and its path is
	// relative to the project, not the build.
	if sources := tomlUvSourcesMut(doc); sources != nil {
		for _, name := range sources.names() {
			if canonicalRequirementName(name) == runtimePackage {
				sources.remove(name)
			}
		}
	}
	fileURI := ""
	switch mode {
	case runtimePathAbsoluteDev:
		abs, ok := canonicalize(outDir)
		if !ok {
			return fmt.Errorf("failed to canonicalize %s", outDir)
		}
		fileURI = runtimePackage + " @ file://" + filepath.Join(abs, runtimeDir)
	case runtimePathRelative:
		// Absolute-in-container path used by Harbor/Docker eval trials.
		fileURI = runtimePackage + " @ file:///app/" + runtimeDir
	}
	isRuntime := func(elem *tomlValue) bool {
		requirement, ok := elem.asString()
		return ok && canonicalRequirementName(requirement) == runtimePackage
	}
	if deps := tomlProjectDependenciesMut(doc); deps != nil {
		if mode == runtimePathDeploy {
			deps.elems = slices.DeleteFunc(deps.elems, isRuntime)
			return writePyprojectDocument(path, doc)
		}
		// Replace any existing managed-deepagents entry (matching equivalent
		// PEP 503 spellings) with the vendored file:// URI, or add it if the
		// author never declared it.
		if index := slices.IndexFunc(deps.elems, isRuntime); index >= 0 {
			deps.elems[index] = newTomlString(fileURI)
		} else {
			deps.push(newTomlString(fileURI))
		}
	}
	return writePyprojectDocument(path, doc)
}

// rewritePyLocalDeps points the build manifest at the local packages vendored
// under `__local__/`. Dev builds use an editable uv path source; eval builds
// use a container `file://` URI; deploy builds drop the requirement because
// `langgraph.json` installs the copy as its own local dependency.
func rewritePyLocalDeps(outDir string, packages []LocalPackage, mode runtimePathMode) error {
	path := filepath.Join(outDir, "pyproject.toml")
	contents, err := readUTF8File(path)
	if err != nil {
		return err
	}
	var direct []string
	for _, pkg := range packages {
		if pkg.Direct {
			direct = append(direct, pkg.Name)
		}
	}
	rewritten, err := pointPyRequirements(contents, direct, mode, localPackagesDir)
	if err != nil {
		return fmt.Errorf("failed to rewrite %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(rewritten), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// rewriteVendoredPyManifest rewrites the pyproject.toml of a vendored local
// package so its own local packages resolve to their sibling copies.
func rewriteVendoredPyManifest(contents string, pkg LocalPackage, mode runtimePathMode) (string, error) {
	if hasRuntimeSource(contents) {
		doc, err := parseTomlDocument(contents)
		if err != nil {
			return "", err
		}
		removeRuntimeSources(doc)
		contents = doc.String()
	}
	return pointVendoredPyRequirements(contents, pkg, mode)
}

// pointVendoredPyRequirements points a vendored package's local dependencies
// at their sibling copies and, for a deploy build, folds in the extras
// requested of it.
func pointVendoredPyRequirements(contents string, pkg LocalPackage, mode runtimePathMode) (string, error) {
	rewritten, err := pointPyRequirements(contents, pkg.LocalDependencies, mode, "..")
	if err != nil {
		return "", err
	}
	if mode == runtimePathDeploy && len(pkg.Extras) > 0 {
		return foldRequestedExtras(rewritten, pkg)
	}
	return rewritten, nil
}

// removeRuntimeSources drops any uv source for the runtime package from a
// vendored local package's manifest.
//
// A runtime source would win over the vendored copy, and its path is relative
// to the manifest's original directory, not the build. Unlike the project
// manifest's edit, it reads through tomlUvSources, which adds no missing table.
func removeRuntimeSources(doc *tomlDocument) {
	sources := tomlUvSources(doc)
	if sources == nil {
		return
	}
	for _, name := range sources.names() {
		if canonicalRequirementName(name) == runtimePackage {
			sources.remove(name)
		}
	}
}

// hasRuntimeSource reports whether a Python manifest has a uv source for the
// runtime package.
func hasRuntimeSource(contents string) bool {
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return false
	}
	sources := tomlUvSources(doc)
	if sources == nil {
		return false
	}
	return slices.ContainsFunc(sources.names(), func(name string) bool {
		return canonicalRequirementName(name) == runtimePackage
	})
}

// pointPyRequirements points the uv path sources named in names at their
// vendored copies.
//
// Dev builds keep the requirement and use an editable uv source under devDir.
// Eval builds use a container `file://` URI. Deploy builds drop the
// requirement because `langgraph.json` installs each copy separately.
func pointPyRequirements(contents string, names []string, mode runtimePathMode, devDir string) (string, error) {
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		sources := tomlUvSourcesMut(doc)
		if sources == nil {
			return "", errors.New("[tool.uv.sources] is not a table")
		}
		if mode == runtimePathAbsoluteDev {
			source := newTomlInlineTable()
			source.inline.insert("path", tomlValueItem(newTomlString(devDir+"/"+name)))
			source.inline.insert("editable", tomlValueItem(newTomlBool(true)))
			sources.insert(name, tomlValueItem(source))
			continue
		}
		sources.remove(name)

		deps := tomlProjectDependenciesMut(doc)
		if deps == nil {
			continue
		}
		canonical := canonicalRequirementName(name)
		found := false
		for index := 0; index < len(deps.elems); {
			requirement, ok := deps.elems[index].asString()
			if !ok || canonicalRequirementName(requirement) != canonical {
				index++
				continue
			}
			found = true
			marker, hasMarker := requirementMarker(requirement)
			if mode == runtimePathRelative {
				extras := ""
				if list := requirementExtras(requirement); len(list) > 0 {
					extras = "[" + strings.Join(list, ",") + "]"
				}
				suffix := ""
				if hasMarker {
					suffix = " ; " + marker
				}
				deps.replace(index, newTomlString(
					name+extras+" @ file:///app/"+localPackagesDir+"/"+name+suffix))
				index++
				continue
			}
			if hasMarker {
				return "", fmt.Errorf(
					"mda deploy always installs local package `%s`, so it cannot honor the marker `%s`. "+
						"Remove the marker from `%s`.", name, marker, requirement)
			}
			deps.removeAt(index)
		}
		if !found && mode == runtimePathRelative {
			deps.push(newTomlString(name + " @ file:///app/" + localPackagesDir + "/" + name))
		}
	}
	return doc.String(), nil
}

func normalizeExtraName(extra string) string {
	return strings.NewReplacer("_", "-", ".", "-").Replace(asciiLower(extra))
}

// foldRequestedExtras adds the requested extras of a vendored Python package
// to its own dependencies. Deploy installs the copy as a bare
// `langgraph.json` path, which cannot select extras.
func foldRequestedExtras(contents string, pkg LocalPackage) (string, error) {
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return "", err
	}
	own := canonicalRequirementName(pkg.Name)
	type optionalExtra struct {
		name         string
		requirements []string
	}
	var optional []optionalExtra
	if table := doc.root.get("project").get("optional-dependencies").asTableLike(); table != nil {
		for _, entry := range table.entries {
			if entry.item.kind == tomlItemNone {
				continue
			}
			var requirements []string
			if array := entry.item.asArray(); array != nil {
				for _, elem := range array.elems {
					if requirement, ok := elem.asString(); ok {
						requirements = append(requirements, requirement)
					}
				}
			}
			optional = append(optional, optionalExtra{normalizeExtraName(entry.key.name), requirements})
		}
	}

	pending := append([]string(nil), pkg.Extras...)
	seen := map[string]bool{}
	var added []string
	for len(pending) > 0 {
		extra := pending[0]
		pending = pending[1:]
		if seen[extra] {
			continue
		}
		seen[extra] = true
		index := slices.IndexFunc(optional, func(candidate optionalExtra) bool { return candidate.name == extra })
		if index < 0 {
			return "", fmt.Errorf("local package `%s` has no extra `%s`", pkg.Name, extra)
		}
		for _, requirement := range optional[index].requirements {
			if canonicalRequirementName(requirement) == own {
				pending = append(pending, requirementExtras(requirement)...)
			} else {
				added = append(added, requirement)
			}
		}
	}

	project := doc.root.entryOrInsert("project", func() *tomlItem { return tomlTableItem(&tomlTable{}) }).asTableLike()
	if project == nil {
		return "", errors.New("[project] is not a table")
	}
	deps := project.entryOrInsert("dependencies", func() *tomlItem { return tomlValueItem(newTomlArray()) }).asArray()
	if deps == nil {
		return "", errors.New("[project].dependencies is not an array")
	}
	for _, requirement := range added {
		declared := slices.ContainsFunc(deps.elems, func(elem *tomlValue) bool {
			existing, ok := elem.asString()
			return ok && existing == requirement
		})
		if !declared {
			deps.push(newTomlString(requirement))
		}
	}
	return doc.String(), nil
}

// mergePyprojectDeps merges deps into the build's pyproject.toml, adding only
// packages the author has not already declared.
func mergePyprojectDeps(outDir string, deps []Dependency) error {
	path := filepath.Join(outDir, "pyproject.toml")
	if !isRegularFile(path) {
		return nil
	}
	doc, err := readPyprojectDocument(path)
	if err != nil {
		return err
	}
	// Get or create `[project].dependencies`: a freshly scaffolded project
	// may have a `[project]` table without a `dependencies` array yet.
	project := doc.root.entryOrInsert("project", func() *tomlItem { return tomlTableItem(&tomlTable{}) }).asTable()
	if project == nil {
		return fmt.Errorf("[project] in %s is not a table", path)
	}
	array := project.entryOrInsert("dependencies", func() *tomlItem { return tomlValueItem(newTomlArray()) }).asArray()
	if array == nil {
		return fmt.Errorf("[project].dependencies in %s is not an array", path)
	}

	// Whether the author's array spans multiple lines, so injected entries
	// can match that style instead of being crammed onto the closing-bracket
	// line.
	multiline := len(array.elems) == 0 || strings.Contains(array.display(), "\n")
	// The previous last element often carries the pre-`]` newline as its
	// suffix decor, which would otherwise push the separating comma onto its
	// own line.
	if len(array.elems) > 0 {
		array.elems[len(array.elems)-1].decor.suffix = tomlRaw("")
	}
	appended := false
	for _, dep := range deps {
		// Compare PEP 503-canonical names so an author-declared package is
		// matched regardless of `-`/`_`/`.` or case differences in its
		// spelling.
		depName := canonicalRequirementName(dep.Name)
		depExtras := requirementExtras(dep.Name)
		declared := slices.ContainsFunc(array.elems, func(elem *tomlValue) bool {
			requirement, ok := elem.asString()
			if !ok || canonicalRequirementName(requirement) != depName {
				return false
			}
			have := requirementExtras(requirement)
			for _, extra := range depExtras {
				if !slices.Contains(have, extra) {
					return false
				}
			}
			return true
		})
		if declared {
			continue
		}
		value := newTomlString(dep.Name + dep.Version)
		if multiline {
			value.decor.prefix = tomlRaw("\n    ")
		} else {
			value.decor.prefix = tomlRaw(" ")
		}
		array.elems = append(array.elems, value)
		appended = true
	}
	if appended && multiline {
		// Drop the closing bracket onto its own line for a tidy array.
		array.trailing = "\n"
		array.trailingComma = false
	}
	return writePyprojectDocument(path, doc)
}

// requirementMarker is the environment marker after `;`, if any.
func requirementMarker(requirement string) (string, bool) {
	_, marker, found := strings.Cut(requirement, ";")
	if !found {
		return "", false
	}
	marker = strings.TrimSpace(marker)
	return marker, marker != ""
}

// requirementExtras is the requirement's extras, normalized. Extras are
// additive: a bare author pin does not supply managed runtime extras.
func requirementExtras(requirement string) []string {
	name := requirementName(requirement)
	trimmed := strings.TrimLeft(requirement, " \t\n\r\f\v")
	rest := strings.TrimLeft(trimmed[len(name):], " \t\n\r\f\v")
	if !strings.HasPrefix(rest, "[") {
		return nil
	}
	inner, _, found := strings.Cut(rest[1:], "]")
	if !found {
		return nil
	}
	parts := strings.Split(inner, ",")
	for i, part := range parts {
		parts[i] = normalizeExtraName(strings.TrimSpace(part))
	}
	return parts
}
