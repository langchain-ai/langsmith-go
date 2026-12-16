package mda

// Port of crates/mda/src/compile/local_packages.rs: local packages that live
// outside the project root.
//
// Authors declare them the usual way: `npm install ../dep` writes
// `"dep": "file:../dep"` and `uv add ../dep` writes a `[tool.uv.sources]`
// path. The build only carries files under the project root, so each package
// is copied into `__local__/<name>/` and the build manifests point at the
// copy. Local packages of local packages are copied the same way.

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const localPackagesDir = "__local__"

// skippedPackageDirs are never copied out of a local package.
var skippedPackageDirs = []string{
	"node_modules",
	".git",
	".mda",
	".venv",
	"venv",
	"__pycache__",
	".pytest_cache",
	".mypy_cache",
	".ruff_cache",
}

// LocalPackage is a local package vendored into the build.
type LocalPackage struct {
	Name string
	// Source is the package's canonical directory.
	Source string
	// Direct says the project manifest declares it, not only another local
	// package.
	Direct bool
	// LocalDependencies are the names of the local packages this package
	// declares.
	LocalDependencies []string
	// Extras are the extras Python manifests request for the package.
	Extras []string
}

// buildDir is the package's directory in the build, with forward slashes.
func (p LocalPackage) buildDir() string { return localPackagesDir + "/" + p.Name }

// pathStartsWith is Path::starts_with: prefix is path or one of its
// ancestors, compared by whole components.
func pathStartsWith(path, prefix string) bool {
	if path == prefix {
		return true
	}
	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}
	return strings.HasPrefix(path, prefix)
}

type pendingLocalPackage struct {
	declaredIn, name, path string
	direct                 bool
}

// FindLocalPackages is the local packages declared in the project manifest
// that resolve outside the project root, followed by the local packages they
// declare. Packages inside the root are already part of the build.
func FindLocalPackages(project *Project) ([]LocalPackage, error) {
	root, ok := canonicalize(project.Root)
	if !ok {
		return nil, fmt.Errorf("failed to resolve %s", project.Root)
	}
	declared, err := declaredLocalPaths(project.Language, project.Root)
	if err != nil {
		return nil, err
	}
	var pending []pendingLocalPackage
	for _, entry := range declared {
		pending = append(pending, pendingLocalPackage{declaredIn: project.Root, name: entry.name, path: entry.path, direct: true})
	}
	var packages []LocalPackage
	for len(pending) > 0 {
		next := pending[0]
		pending = pending[1:]
		name, path := next.name, next.path
		source, ok := canonicalize(filepath.Join(next.declaredIn, filepath.FromSlash(path)))
		if !ok {
			return nil, fmt.Errorf("local package `%s` points to `%s`, which does not exist", name, path)
		}
		if next.direct && pathStartsWith(source, root) {
			// Already part of the build, so its manifest is copied as written
			// and a path outside the project would still point outside the
			// build.
			inside := strings.TrimPrefix(strings.TrimPrefix(source, root), string(filepath.Separator))
			nested, err := declaredLocalPaths(project.Language, source)
			if err != nil {
				return nil, err
			}
			for _, entry := range nested {
				resolved, ok := canonicalize(filepath.Join(source, filepath.FromSlash(entry.path)))
				if ok && !pathStartsWith(resolved, root) {
					return nil, fmt.Errorf(
						"local package `%s` at `%s` is declared by `%s`, which is inside the project, but resolves outside it; move `%s` into the project",
						entry.name, entry.path, inside, entry.name)
				}
			}
			continue
		}
		if info, err := os.Stat(source); err != nil || !info.IsDir() {
			return nil, fmt.Errorf("local package `%s` points to `%s`, which is not a directory", name, path)
		}
		if !isNormalRelativePath(name) {
			return nil, fmt.Errorf("local package name `%s` is not a valid package name", name)
		}
		manifest := project.Language.ManifestName()
		if info, err := os.Stat(filepath.Join(source, manifest)); err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("local package `%s` at `%s` has no %s", name, path, manifest)
		}
		// The copy is linked under its own name, so an alias would not resolve.
		actual, err := manifestPackageName(project.Language, source)
		if err != nil {
			return nil, err
		}
		sameName := actual == name
		if project.Language == Python {
			sameName = canonicalRequirementName(actual) == canonicalRequirementName(name)
		}
		if !sameName {
			return nil, fmt.Errorf(
				"local package `%s` at `%s` is named `%s` in its %s; declare it as `%s`",
				name, path, actual, manifest, actual)
		}
		extras, err := requestedExtras(project.Language, next.declaredIn, name)
		if err != nil {
			return nil, err
		}
		if index := slices.IndexFunc(packages, func(pkg LocalPackage) bool { return pkg.Source == source }); index >= 0 {
			for _, extra := range extras {
				if !slices.Contains(packages[index].Extras, extra) {
					packages[index].Extras = append(packages[index].Extras, extra)
				}
			}
			continue
		}
		if index := slices.IndexFunc(packages, func(pkg LocalPackage) bool { return pkg.Name == name }); index >= 0 {
			return nil, fmt.Errorf("two different local packages are named `%s`: %s and %s", name, packages[index].Source, source)
		}
		nested, err := declaredLocalPaths(project.Language, source)
		if err != nil {
			return nil, err
		}
		var localDependencies []string
		for _, entry := range nested {
			localDependencies = append(localDependencies, entry.name)
			pending = append(pending, pendingLocalPackage{declaredIn: source, name: entry.name, path: entry.path})
		}
		packages = append(packages, LocalPackage{
			Name:              name,
			Source:            source,
			Direct:            next.direct,
			LocalDependencies: localDependencies,
			Extras:            extras,
		})
	}
	return packages, nil
}

// isNormalRelativePath reports whether every component of name is a plain
// name: no root, no `..`, no leading `.`.
func isNormalRelativePath(name string) bool {
	if strings.HasPrefix(name, "/") || name == "." || strings.HasPrefix(name, "./") {
		return false
	}
	for _, component := range strings.Split(name, "/") {
		if component == ".." {
			return false
		}
	}
	return true
}

// vendorLocalPackages copies each local package into the build and records
// the copied files in keep. A package that declares local packages gets its
// manifest rewritten to point at their copies.
func vendorLocalPackages(language Language, packages []LocalPackage, outDir string, mode runtimePathMode, keep map[string]bool) error {
	manifest := language.ManifestName()
	for _, pkg := range packages {
		buildDir := filepath.FromSlash(pkg.buildDir())
		err := filepath.WalkDir(pkg.Source, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("failed to read local package %s: %w", pkg.Source, err)
			}
			if path != pkg.Source && isSkippedPackageDir(path) {
				if entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			rel, err := filepath.Rel(pkg.Source, path)
			if err != nil {
				return err
			}
			if isIgnoredFile(rel) {
				return nil
			}
			dst := filepath.Join(outDir, buildDir, rel)
			if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
				return fmt.Errorf("failed to create %s: %w", filepath.Dir(dst), err)
			}
			rewrite := false
			contents := ""
			if rel == manifest {
				if contents, err = readUTF8File(path); err != nil {
					return err
				}
				// A leaf package is copied as is unless its manifest names
				// the runtime's source, which does not exist in the build.
				rewrite = len(pkg.LocalDependencies) > 0 || len(pkg.Extras) > 0 ||
					(language == Python && hasRuntimeSource(contents))
			}
			if rewrite {
				rewritten, err := rewriteVendoredManifest(language, contents, pkg, mode)
				if err != nil {
					return fmt.Errorf("failed to rewrite %s: %w", path, err)
				}
				if _, err := writeIfChanged(dst, []byte(rewritten)); err != nil {
					return fmt.Errorf("failed to write %s: %w", dst, err)
				}
			} else if err := copyFileIfChanged(path, dst); err != nil {
				return err
			}
			keep[filepath.Join(buildDir, rel)] = true
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// vendoredManifests is the manifests named fileName of the packages vendored
// into outDir, relative to outDir and sorted. A scoped package
// (`@scope/name`) sits one level deeper than a plain one.
func vendoredManifests(outDir, fileName string) []string {
	var manifests []string
	base := filepath.Join(outDir, localPackagesDir)
	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			switch {
			case entry.IsDir() && depth < 3:
				walk(path, depth+1)
			case entry.Type().IsRegular() && depth >= 2 && entry.Name() == fileName:
				if rel, err := filepath.Rel(outDir, path); err == nil {
					manifests = append(manifests, rel)
				}
			}
		}
	}
	walk(base, 1)
	slices.SortFunc(manifests, comparePaths)
	return manifests
}

// IsVendoredPath reports whether a change at rel inside a local package
// affects the build.
func IsVendoredPath(rel string) bool {
	for _, component := range pathComponents(rel) {
		if slices.Contains(skippedPackageDirs, component) {
			return false
		}
	}
	return !isIgnoredFile(rel)
}

// typescriptImportsOutsideRoot is the relative import specifiers in a
// TypeScript file that resolve outside the project root. Type-only imports
// are skipped because they are erased.
func typescriptImportsOutsideRoot(source, rel string) []string {
	file, err := parseTypeScriptRecovered(source, rel)
	if err != nil {
		return nil
	}
	depth := len(pathComponents(filepath.Dir(rel)))
	var outside []string
	for _, statement := range file.statements() {
		var source tsNode
		switch {
		case statement.is("import_statement"):
			source = statement.field("source")
		case statement.is("export_statement"):
			source = statement.field("source")
		}
		if !source.ok() || isTypeOnlyModuleStatement(statement) {
			continue
		}
		specifier, ok := cookedString(source)
		if ok && escapesRoot(depth, specifier) {
			outside = append(outside, specifier)
		}
	}
	return outside
}

// isTypeOnlyModuleStatement reports `import type …` and `export type …`:
// the `type` keyword directly after `import` or `export`.
func isTypeOnlyModuleStatement(statement tsNode) bool {
	if statement.n.ChildCount() < 2 {
		return false
	}
	return statement.f.node(statement.n.Child(1)).is("type")
}

func escapesRoot(depth int, specifier string) bool {
	if !strings.HasPrefix(specifier, "../") {
		return false
	}
	for _, component := range strings.Split(specifier, "/") {
		switch component {
		case "", ".":
		case "..":
			depth--
		default:
			depth++
		}
		if depth < 0 {
			return true
		}
	}
	return false
}

// isRuntimePackage reports the runtime dependency, which is always replaced
// by the vendored `__runtime__`.
func isRuntimePackage(name string) bool {
	return canonicalRequirementName(name) == runtimePackage
}

func isSkippedPackageDir(path string) bool {
	return slices.Contains(skippedPackageDirs, filepath.Base(path))
}

// manifestPackageName is the name a package gives itself in its manifest.
func manifestPackageName(language Language, dir string) (string, error) {
	path := filepath.Join(dir, language.ManifestName())
	contents, err := readUTF8File(path)
	if err != nil {
		return "", err
	}
	if language == Python {
		doc, err := parseTomlDocument(contents)
		if err != nil {
			return "", fmt.Errorf("failed to parse %s: %w", path, err)
		}
		if name, ok := doc.root.get("project").get("name").asString(); ok {
			return name, nil
		}
		return "", fmt.Errorf("%s has no package name", path)
	}
	manifest, err := parseSerdeJSON(contents)
	if err != nil {
		return "", fmt.Errorf("failed to parse %s: %w", path, err)
	}
	if object, ok := manifest.(*OrderedObject); ok {
		if name, ok := object.str("name"); ok {
			return name, nil
		}
	}
	return "", fmt.Errorf("%s has no package name", path)
}

type declaredLocalPath struct {
	name, path string
}

func declaredLocalPaths(language Language, dir string) ([]declaredLocalPath, error) {
	path := filepath.Join(dir, language.ManifestName())
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	parse := npmFileDependencies
	if language == Python {
		parse = uvPathSources
	}
	declared, err := parse(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return slices.DeleteFunc(declared, func(entry declaredLocalPath) bool { return isRuntimePackage(entry.name) }), nil
}

// npmFileDependencies is the `file:` specs, which `npm install ../dep`
// writes, and the `link:` specs, which `pnpm add ../dep` writes.
func npmFileDependencies(contents string) ([]declaredLocalPath, error) {
	manifest, err := parseSerdeJSON(contents)
	if err != nil {
		return nil, err
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		return nil, nil
	}
	dependencies, ok := object.object("dependencies")
	if !ok {
		return nil, nil
	}
	var declared []declaredLocalPath
	for _, name := range dependencies.Keys() {
		spec, ok := dependencies.str(name)
		if !ok {
			continue
		}
		path, ok := strings.CutPrefix(spec, "file:")
		if !ok {
			path, ok = strings.CutPrefix(spec, "link:")
		}
		if ok {
			declared = append(declared, declaredLocalPath{name: name, path: path})
		}
	}
	return declared, nil
}

// requestedExtras is the extras that the Python manifest in dir requests for
// name.
func requestedExtras(language Language, dir, name string) ([]string, error) {
	if language != Python {
		return nil, nil
	}
	path := filepath.Join(dir, "pyproject.toml")
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	canonical := canonicalRequirementName(name)
	var extras []string
	if deps := tomlProjectDependencies(doc); deps != nil {
		for _, elem := range deps.elems {
			requirement, ok := elem.asString()
			if !ok || canonicalRequirementName(requirement) != canonical {
				continue
			}
			for _, extra := range requirementExtras(requirement) {
				if !slices.Contains(extras, extra) {
					extras = append(extras, extra)
				}
			}
		}
	}
	return extras, nil
}

// uvPathSources is the path sources of `[project.dependencies]`. A source
// that only serves a dependency group is not installed, so it is not
// vendored.
func uvPathSources(contents string) ([]declaredLocalPath, error) {
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return nil, err
	}
	var required []string
	if deps := tomlProjectDependencies(doc); deps != nil {
		for _, elem := range deps.elems {
			if requirement, ok := elem.asString(); ok {
				required = append(required, canonicalRequirementName(requirement))
			}
		}
	}
	sources := tomlUvSources(doc)
	if sources == nil {
		return nil, nil
	}
	var declared []declaredLocalPath
	for _, entry := range sources.entries {
		if entry.item.kind == tomlItemNone || !slices.Contains(required, canonicalRequirementName(entry.key.name)) {
			continue
		}
		if path, ok := entry.item.get("path").asString(); ok {
			declared = append(declared, declaredLocalPath{name: entry.key.name, path: path})
		}
	}
	return declared, nil
}
