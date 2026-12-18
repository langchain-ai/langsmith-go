package agentserver

// Port of langgraph_cli/uv_lock.py: the Dockerfile for a project whose
// dependencies come from a uv lockfile (source.kind "uv"). The project is a
// uv workspace: the package langgraph.json belongs to is installed with the
// workspace packages it depends on, each copied to the same place under
// /deps/workspace that it has under the workspace root.
//
// The Python module leans on tomllib and pathlib. What it needs of them is
// at the end of this file: pyproject.toml read into tables that keep their
// key order, and Path.glob.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"
)

// uvContainerWorkspaceRoot is where the workspace root goes in the image.
const uvContainerWorkspaceRoot = "/deps/workspace"

// uvLockPackage is a package of the workspace: the root project or a
// member. The last three fields are set when the package is validated, which
// happens only to the packages that are installed.
type uvLockPackage struct {
	name           string
	normalizedName string
	root           string
	pyprojectPath  string
	// rawDependencySpecs is [project].dependencies and rawUVTool is
	// [tool.uv], as the file has them.
	rawDependencySpecs any
	rawUVTool          any

	packageEnabled        bool
	dependencyNames       []string
	workspaceDependencies []string
}

// uvLockWorkspace is what a uv workspace root holds: its packages in the
// order they were found, each with a name and a directory of its own, and
// the root's [tool.uv.sources].
type uvLockWorkspace struct {
	projectRoot          string
	pyprojectPath        string
	rawRootSourceEntries any
	packages             []*uvLockPackage
}

// byName returns the package with a normalized name, nil when there is none.
func (workspace *uvLockWorkspace) byName(normalizedName string) *uvLockPackage {
	for _, pkg := range workspace.packages {
		if pkg.normalizedName == normalizedName {
			return pkg
		}
	}
	return nil
}

// byRoot returns the package in a directory, nil when there is none.
func (workspace *uvLockWorkspace) byRoot(root string) *uvLockPackage {
	for _, pkg := range workspace.packages {
		if pkg.root == root {
			return pkg
		}
	}
	return nil
}

// uvLockPlan is what goes into the image: the target package and the
// workspace packages it depends on, dependencies first, and where each is
// put.
type uvLockPlan struct {
	projectRoot  string
	target       *uvLockPackage
	installOrder []*uvLockPackage
	// containerRoots maps the directory of each installed package to its
	// directory in the image.
	containerRoots map[string]string
	workingDir     string
	// allWorkspaceRoots are the directories of every workspace package,
	// installed or not.
	allWorkspaceRoots []string
}

var packageNameSeparators = regexp.MustCompile(`[-_.]+`)

// normalizePackageName is the PEP 503 normalized form of a package name.
func normalizePackageName(name string) string {
	return strings.ToLower(packageNameSeparators.ReplaceAllString(name, "-"))
}

var dependencyNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*`)

// parseDependencyName returns the normalized package name a PEP 508
// dependency string starts with.
func parseDependencyName(dependency, packageName, pyprojectPath string) (string, error) {
	name := dependencyNamePattern.FindString(strings.TrimLeftFunc(dependency, pyIsSpace))
	if name == "" {
		return "", usageErrorf("source.kind 'uv' only supports PEP 508 dependency strings "+
			"with an explicit package name. Could not parse dependency "+
			"%s in %s for package '%s'.", pyRepr(dependency), pyprojectPath, packageName)
	}
	return normalizePackageName(name), nil
}

// dependencyNames returns the normalized names in [project].dependencies.
func dependencyNames(specs any, packageName, pyprojectPath string) ([]string, error) {
	list, ok := specs.([]any)
	if specs == nil {
		ok = true
	}
	if ok {
		ok = !slices.ContainsFunc(list, func(spec any) bool {
			_, isString := spec.(string)
			return !isString
		})
	}
	names := make([]string, 0, len(list))
	if !ok {
		return nil, usageErrorf("source.kind 'uv' requires [project].dependencies to be a "+
			"list of strings in %s.", pyprojectPath)
	}
	for _, spec := range list {
		name, err := parseDependencyName(spec.(string), packageName, pyprojectPath)
		if err != nil {
			return nil, err
		}
		names = append(names, name)
	}
	return names, nil
}

// validateSourceEntry checks one entry of [tool.uv.sources], and whatever
// tables and lists are nested in it: a `workspace = true` or `path` source
// has to name a buildable package of the workspace. The normalized names of
// the workspace packages the entry points at are added to found.
func (workspace *uvLockWorkspace) validateSourceEntry(sourceName string, sourceValue any, declaredRoot, pyprojectPath string, found map[string]bool) error {
	if list, ok := sourceValue.([]any); ok {
		for _, item := range list {
			if err := workspace.validateSourceEntry(sourceName, item, declaredRoot, pyprojectPath, found); err != nil {
				return err
			}
		}
		return nil
	}
	table, ok := sourceValue.(*Object)
	if !ok {
		return nil
	}
	normalizedSourceName := normalizePackageName(sourceName)
	projectRoot := workspace.projectRoot

	if table.Value("workspace") == true {
		pkg := workspace.byName(normalizedSourceName)
		if pkg == nil {
			return usageErrorf("'%s' in %s is marked as "+
				"`{{ workspace = true }}` but no matching workspace package was "+
				"found under project_root (%s). Check that "+
				"'%s' appears in [tool.uv.workspace].members.", sourceName, pyprojectPath, projectRoot, sourceName)
		}
		enabled, err := uvLockPackageEnabled(pkg)
		if err != nil {
			return err
		}
		if !enabled {
			return usageErrorf("'%s' in %s is a workspace dependency "+
				"but sets `tool.uv.package = false` in %s. "+
				"Workspace dependencies must be buildable packages.", sourceName, pyprojectPath, pkg.pyprojectPath)
		}
		found[pkg.normalizedName] = true
	}

	if pathRef, ok := table.Value("path").(string); ok {
		if filepath.IsAbs(pathRef) || strings.HasPrefix(pathRef, "/") {
			return usageErrorf("'%s' in %s uses an absolute path "+
				"(%s), which is not supported. Use a relative path or "+
				"`{{ workspace = true }}` instead.", sourceName, pyprojectPath, pathRef)
		}
		resolved := resolvePath(pathlibJoin(declaredRoot, pathRef))
		if _, inside := relativeTo(resolved, projectRoot); !inside {
			return usageErrorf("'%s' in %s uses a path source that "+
				"resolves to %s, which is outside project_root "+
				"(%s).", sourceName, pyprojectPath, resolved, projectRoot)
		}
		pkg := workspace.byRoot(resolved)
		if pkg == nil {
			return usageErrorf("'%s' in %s uses a path source that "+
				"resolves to %s, which is not a workspace package under "+
				"project_root (%s).", sourceName, pyprojectPath, resolved, projectRoot)
		}
		if pkg.normalizedName != normalizedSourceName {
			return usageErrorf("'%s' in %s points to %s, which "+
				"defines package '%s'. The dependency name and the "+
				"workspace package name must match.", sourceName, pyprojectPath, resolved, pkg.name)
		}
		enabled, err := uvLockPackageEnabled(pkg)
		if err != nil {
			return err
		}
		if !enabled {
			return usageErrorf("'%s' in %s resolves to workspace package "+
				"'%s', which sets `tool.uv.package = false` in "+
				"%s. Workspace dependencies must be "+
				"buildable packages.", sourceName, pyprojectPath, pkg.name, pkg.pyprojectPath)
		}
		found[pkg.normalizedName] = true
	}

	for _, key := range table.Keys() {
		if key == "workspace" || key == "path" {
			continue
		}
		if err := workspace.validateSourceEntry(sourceName, table.Value(key), declaredRoot, pyprojectPath, found); err != nil {
			return err
		}
	}
	return nil
}

// uvLockPackageEnabled is [tool.uv].package, true when it is not set: false
// marks a project that is not built as a package.
func uvLockPackageEnabled(pkg *uvLockPackage) (bool, error) {
	uvTool, isTable := pkg.rawUVTool.(*Object)
	if pyTruthy(pkg.rawUVTool) && !isTable {
		return false, usageErrorf("source.kind 'uv' requires [tool.uv] to be a table "+
			"in %s.", pkg.pyprojectPath)
	}
	if !uvTool.Has("package") {
		return true, nil
	}
	enabled, ok := uvTool.Value("package").(bool)
	if !ok {
		return false, usageErrorf("source.kind 'uv' requires [tool.uv].package to be a boolean "+
			"in %s.", pkg.pyprojectPath)
	}
	return enabled, nil
}

// uvLockSourceEntry is one entry of a [tool.uv.sources], with the directory
// its relative paths start from and the file it was read from.
type uvLockSourceEntry struct {
	name          string
	value         any
	declaredRoot  string
	pyprojectPath string
}

// sourceEntries returns the [tool.uv.sources] entries that apply to a
// package: the workspace root's, with the package's own in place of those of
// the same name.
func (workspace *uvLockWorkspace) sourceEntries(pkg *uvLockPackage) ([]uvLockSourceEntry, error) {
	rootEntries, ok := workspace.rawRootSourceEntries.(*Object)
	if !ok {
		return nil, usageErrorf("source.kind 'uv' requires [tool.uv.sources] to be a table "+
			"in %s.", workspace.pyprojectPath)
	}
	packageEntries := NewObject()
	if uvTool, ok := pkg.rawUVTool.(*Object); ok && uvTool.Has("sources") {
		if packageEntries, ok = uvTool.Value("sources").(*Object); !ok {
			return nil, usageErrorf("source.kind 'uv' requires [tool.uv.sources] to be a table "+
				"in %s.", pkg.pyprojectPath)
		}
	}

	var entries []uvLockSourceEntry
	for _, name := range rootEntries.Keys() {
		entries = append(entries, uvLockSourceEntry{
			name: name, value: rootEntries.Value(name),
			declaredRoot: workspace.projectRoot, pyprojectPath: workspace.pyprojectPath,
		})
	}
	for _, name := range packageEntries.Keys() {
		entry := uvLockSourceEntry{
			name: name, value: packageEntries.Value(name),
			declaredRoot: pkg.root, pyprojectPath: pkg.pyprojectPath,
		}
		if i := slices.IndexFunc(entries, func(existing uvLockSourceEntry) bool { return existing.name == name }); i >= 0 {
			entries[i] = entry
		} else {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

// validatePackage checks a package that is going into the image and works
// out which of its dependencies are workspace packages.
func (workspace *uvLockWorkspace) validatePackage(pkg *uvLockPackage) error {
	names, err := dependencyNames(pkg.rawDependencySpecs, pkg.name, pkg.pyprojectPath)
	if err != nil {
		return err
	}
	entries, err := workspace.sourceEntries(pkg)
	if err != nil {
		return err
	}
	workspaceNames := map[string]bool{}
	for _, entry := range entries {
		if !slices.Contains(names, normalizePackageName(entry.name)) {
			continue
		}
		if err := workspace.validateSourceEntry(entry.name, entry.value, entry.declaredRoot, entry.pyprojectPath, workspaceNames); err != nil {
			return err
		}
	}

	if pkg.packageEnabled, err = uvLockPackageEnabled(pkg); err != nil {
		return err
	}
	pkg.dependencyNames = names
	pkg.workspaceDependencies = nil
	for _, name := range names {
		if workspaceNames[name] {
			pkg.workspaceDependencies = append(pkg.workspaceDependencies, name)
		}
	}
	return nil
}

// tomlTable is value.get(key, {}) for a value the Python CLI takes to be a
// table without checking. It fails with a traceback on any other; here that
// is an error naming the table.
func tomlTable(value any, key, tableName, pyprojectPath string) (any, error) {
	table, ok := value.(*Object)
	if !ok {
		return nil, fmt.Errorf("source.kind 'uv' requires %s to be a table in %s.", tableName, pyprojectPath)
	}
	if !table.Has(key) {
		return NewObject(), nil
	}
	return table.Value(key), nil
}

// tomlUVTool is data.get("tool", {}).get("uv", {}).
func tomlUVTool(data *Object, pyprojectPath string) (any, error) {
	return tomlTable(configDefault(data, "tool", NewObject()), "uv", "[tool]", pyprojectPath)
}

// discoverUVLockWorkspacePackages reads the workspace root's pyproject.toml
// and finds the packages of the workspace: the root, when it is a project
// itself, and every directory with a pyproject.toml that a
// [tool.uv.workspace].members pattern matches.
func discoverUVLockWorkspacePackages(projectRoot, pyprojectPath string) (*uvLockWorkspace, error) {
	rootData, err := loadPyproject(pyprojectPath)
	if err != nil {
		return nil, err
	}
	uvTool, err := tomlUVTool(rootData, pyprojectPath)
	if err != nil {
		return nil, err
	}
	rootSourceEntries, err := tomlTable(uvTool, "sources", "[tool.uv]", pyprojectPath)
	if err != nil {
		return nil, err
	}

	var candidateRoots []string
	if rootProject, ok := rootData.Value("project").(*Object); ok {
		if _, named := rootProject.Value("name").(string); named {
			candidateRoots = append(candidateRoots, projectRoot)
		}
	}

	uvWorkspace, err := tomlTable(uvTool, "workspace", "[tool.uv]", pyprojectPath)
	if err != nil {
		return nil, err
	}
	workspaceTable, ok := uvWorkspace.(*Object)
	if !ok {
		return nil, fmt.Errorf("source.kind 'uv' requires [tool.uv.workspace] to be a table in %s.", pyprojectPath)
	}
	var patterns []any
	if workspaceTable.Has("members") {
		members := workspaceTable.Value("members")
		list, isList := members.([]any)
		_, isString := members.(string)
		_, isTable := members.(*Object)
		switch {
		case isList:
			patterns = list
		case pyTruthy(members):
			return nil, usageErrorf("source.kind 'uv' requires [tool.uv.workspace].members to be a list.")
		case isString, isTable:
			// An empty string or table has no patterns, like an empty list.
		default:
			return nil, fmt.Errorf("source.kind 'uv' requires [tool.uv.workspace].members to be a list in %s.", pyprojectPath)
		}
	}
	for _, pattern := range patterns {
		text, ok := pattern.(string)
		if !ok {
			return nil, usageErrorf("source.kind 'uv' requires every [tool.uv.workspace].members " +
				"entry to be a string.")
		}
		matches, err := pathlibGlob(projectRoot, text)
		if err != nil {
			return nil, err
		}
		for _, match := range matches {
			packageRoot := match
			if !isDir(match) {
				packageRoot = filepath.Dir(match)
			}
			packageRoot = resolvePath(packageRoot)
			// A member is copied to its place under the workspace root in
			// the image, which one outside the root does not have.
			if _, inside := relativeTo(packageRoot, projectRoot); !inside {
				return nil, fmt.Errorf("'%s' is not in the subpath of '%s'", packageRoot, projectRoot)
			}
			if isFile(filepath.Join(packageRoot, "pyproject.toml")) {
				candidateRoots = append(candidateRoots, packageRoot)
			}
		}
	}

	workspace := &uvLockWorkspace{
		projectRoot:          projectRoot,
		pyprojectPath:        pyprojectPath,
		rawRootSourceEntries: rootSourceEntries,
	}
	var packages []*uvLockPackage
	var seenRoots []string
	for _, packageRoot := range candidateRoots {
		if slices.Contains(seenRoots, packageRoot) {
			continue
		}
		seenRoots = append(seenRoots, packageRoot)

		memberPyprojectPath := filepath.Join(packageRoot, "pyproject.toml")
		data, err := loadPyproject(memberPyprojectPath)
		if err != nil {
			return nil, err
		}
		projectData, _ := data.Value("project").(*Object)
		packageName, _ := projectData.Value("name").(string)
		if strings.TrimFunc(packageName, pyIsSpace) == "" {
			return nil, usageErrorf("source.kind 'uv' requires every workspace package to define "+
				"[project].name in %s.", memberPyprojectPath)
		}
		memberUVTool, err := tomlUVTool(data, memberPyprojectPath)
		if err != nil {
			return nil, err
		}
		packages = append(packages, &uvLockPackage{
			name:               packageName,
			normalizedName:     normalizePackageName(packageName),
			root:               packageRoot,
			pyprojectPath:      memberPyprojectPath,
			rawDependencySpecs: configDefault(projectData, "dependencies", []any{}),
			rawUVTool:          memberUVTool,
		})
	}

	for _, pkg := range packages {
		if existing := workspace.byName(pkg.normalizedName); existing != nil {
			return nil, usageErrorf("source.kind 'uv' requires unique workspace package names, "+
				"but both %s and %s "+
				"define '%s'.", existing.pyprojectPath, pkg.pyprojectPath, pkg.name)
		}
		workspace.packages = append(workspace.packages, pkg)
	}
	return workspace, nil
}

// containerRootForUVLockPackage is where a package's directory goes in the
// image: the same place under /deps/workspace as under the workspace root.
func containerRootForUVLockPackage(projectRoot, packageRoot string) string {
	relative, _ := relativeTo(packageRoot, projectRoot)
	return posixJoinUnder(uvContainerWorkspaceRoot, relative)
}

// posixJoinUnder joins a relative host path, "." for none, to a path in the
// image.
func posixJoinUnder(containerRoot, relative string) string {
	if relative == "." || relative == "" {
		return containerRoot
	}
	return containerRoot + "/" + filepath.ToSlash(relative)
}

// isInside reports whether path is root or below it, comparing the paths as
// written.
func isInside(path, root string) bool {
	_, inside := relativeTo(path, root)
	return inside
}

// pathDepth orders absolute paths by how many directories deep they are.
func pathDepth(path string) int {
	slashed := filepath.ToSlash(path)
	return strings.Count(strings.TrimSuffix(slashed, "/"), "/")
}

// copyItem is one path to copy into the image: where it is under the
// workspace root, slash-separated, and where it goes.
type copyItem struct {
	source      string
	destination string
}

// uvLockPackageCopyItems lists what is copied for one package. A member is
// copied as one directory. The workspace root is copied entry by entry,
// without the other members, which are copied on their own or not at all,
// and without what Docker leaves out of the build context: an ADD of a path
// that .dockerignore excludes fails the build.
func uvLockPackageCopyItems(pkg *uvLockPackage, plan *uvLockPlan, ignoreSpec *gitWildMatchSpec) ([]copyItem, error) {
	if pkg.root != plan.projectRoot {
		relative, _ := relativeTo(pkg.root, plan.projectRoot)
		relativeRoot := filepath.ToSlash(relative)
		if isAlwaysExcluded(relativeRoot, true) || ignoreSpec.matchFile(relativeRoot+"/") {
			return nil, usageErrorf("Workspace member '%s' at %s is "+
				"excluded from the Docker build context, but uv.lock requires "+
				"it to be copied into the build context. Remove the matching "+
				"pattern or drop the member from [tool.uv.workspace].members.", pkg.name, relativeRoot)
		}
		return []copyItem{{relativeRoot, plan.containerRoots[pkg.root]}}, nil
	}

	rootContainer := plan.containerRoots[pkg.root]
	var memberRoots []string
	for _, root := range plan.allWorkspaceRoots {
		if root != plan.projectRoot {
			memberRoots = append(memberRoots, root)
		}
	}
	hints, err := buildDockerignoreNegationHints(plan.projectRoot)
	if err != nil {
		return nil, err
	}

	var items []copyItem
	var walk func(dir string) error
	walk = func(dir string) error {
		names, err := listDir(dir)
		if err != nil {
			return err
		}
		for _, name := range names {
			child := filepath.Join(dir, name)
			if slices.Contains(memberRoots, child) {
				continue
			}
			relative, _ := relativeTo(child, plan.projectRoot)
			relativeChild := filepath.ToSlash(relative)
			childIsDir := isDir(child)
			if isAlwaysExcluded(relativeChild, childIsDir) {
				continue
			}
			matched := relativeChild
			if childIsDir {
				matched += "/"
			}
			ignored := ignoreSpec.matchFile(matched)
			holdsMember := childIsDir && slices.ContainsFunc(memberRoots, func(root string) bool {
				return root != child && isInside(root, child)
			})
			switch {
			case holdsMember, childIsDir && ignored && hints.requiresDirWalk(relativeChild):
				// Part of the directory is copied: go through what is in it.
				if err := walk(child); err != nil {
					return err
				}
			case !ignored:
				items = append(items, copyItem{relativeChild, rootContainer + "/" + relativeChild})
			}
		}
		return nil
	}
	if err := walk(plan.projectRoot); err != nil {
		return nil, err
	}
	return items, nil
}

// containerPath maps a path on the host to its path in the image: under the
// deepest installed package that holds it. ok is false when none does, or
// when the path belongs to a workspace member that is not installed.
func (plan *uvLockPlan) containerPath(hostPath string) (string, bool) {
	roots := make([]string, len(plan.installOrder))
	for i, pkg := range plan.installOrder {
		roots[i] = pkg.root
	}
	slices.SortStableFunc(roots, func(a, b string) int { return pathDepth(b) - pathDepth(a) })
	for _, packageRoot := range roots {
		relative, inside := relativeTo(hostPath, packageRoot)
		if !inside || plan.inUnrelatedMember(hostPath, packageRoot) {
			continue
		}
		return posixJoinUnder(plan.containerRoots[packageRoot], relative), true
	}
	return "", false
}

// inUnrelatedMember reports whether hostPath, which is under matchedRoot, is
// in fact inside a workspace member below matchedRoot that is not installed.
// The workspace root holds every member's files, and the files of the ones
// that were left out are not in the image.
func (plan *uvLockPlan) inUnrelatedMember(hostPath, matchedRoot string) bool {
	for _, root := range plan.allWorkspaceRoots {
		if isInside(matchedRoot, root) {
			continue
		}
		if _, installed := plan.containerRoots[root]; !installed && isInside(hostPath, root) {
			return true
		}
	}
	return false
}

// packageNamesList is the workspace's package names, sorted, for an error
// message.
func (workspace *uvLockWorkspace) packageNamesList() string {
	if len(workspace.packages) == 0 {
		return "(none)"
	}
	names := make([]string, len(workspace.packages))
	for i, pkg := range workspace.packages {
		names[i] = pkg.name
	}
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// inferTargetPackage picks the package to deploy: the one source.package
// names, or else the package whose directory holds langgraph.json, or else
// the only package there is.
func (workspace *uvLockWorkspace) inferTargetPackage(configRoot string, source *Object) (*uvLockPackage, error) {
	if packageName := source.Value("package"); packageName != nil {
		text, ok := packageName.(string)
		if !ok || strings.TrimFunc(text, pyIsSpace) == "" {
			return nil, usageErrorf("`source.package` must be a non-empty string.")
		}
		target := workspace.byName(normalizePackageName(text))
		if target == nil {
			return nil, usageErrorf("Could not find source.package "+
				"'%s' in the uv project at %s. "+
				"It must match a [project].name from one of the discovered "+
				"packages. Available packages: %s.", text, workspace.projectRoot, workspace.packageNamesList())
		}
		return target, nil
	}

	var containing *uvLockPackage
	for _, pkg := range workspace.packages {
		if isInside(configRoot, pkg.root) && (containing == nil || pathDepth(pkg.root) > pathDepth(containing.root)) {
			containing = pkg
		}
	}
	// The workspace root holds every langgraph.json. It is the target only
	// when nothing else could be: it is the one package, or langgraph.json
	// is right beside it.
	if containing != nil && (containing.root != workspace.projectRoot ||
		len(workspace.packages) == 1 || configRoot == workspace.projectRoot) {
		return containing, nil
	}
	if len(workspace.packages) == 1 {
		return workspace.packages[0], nil
	}
	return nil, usageErrorf("source.package is required because source.root resolves to a uv "+
		"workspace with multiple packages and no unique target package could be "+
		"inferred from langgraph.json at %s. Available packages: "+
		"%s. "+
		"Move langgraph.json into the target package or set source.package.", configRoot, workspace.packageNamesList())
}

// planUVLockWorkspace finds the workspace, the target package and the
// workspace packages it depends on, and places them in the image.
func planUVLockWorkspace(configPath string, config *Object) (*uvLockPlan, error) {
	configRoot := resolvePath(filepath.Dir(configPath))
	source, _ := config.Value("source").(*Object)
	root, ok := configDefault(source, "root", ".").(string)
	if !ok || strings.TrimFunc(root, pyIsSpace) == "" {
		return nil, usageErrorf("`source.root` must be a non-empty string. Use `\".\"`.")
	}
	projectRoot := resolvePath(pathlibJoin(configRoot, root))
	pyprojectPath := filepath.Join(projectRoot, "pyproject.toml")
	uvLockPath := filepath.Join(projectRoot, "uv.lock")

	if !exists(uvLockPath) {
		return nil, usageErrorf("No uv.lock found at %s. Your langgraph.json sets "+
			"source.root=%s, which resolves to "+
			"%s. Make sure this is the directory where you run "+
			"`uv lock` (it should contain both pyproject.toml and uv.lock).", uvLockPath, pyRepr(root), projectRoot)
	}
	if !exists(pyprojectPath) {
		return nil, usageErrorf("No pyproject.toml found at %s. Your langgraph.json "+
			"sets source.root=%s, which resolves to "+
			"%s. This should be your uv workspace root.", pyprojectPath, pyRepr(root), projectRoot)
	}

	workspace, err := discoverUVLockWorkspacePackages(projectRoot, pyprojectPath)
	if err != nil {
		return nil, err
	}
	target, err := workspace.inferTargetPackage(configRoot, source)
	if err != nil {
		return nil, err
	}
	if err := workspace.validatePackage(target); err != nil {
		return nil, err
	}
	if !target.packageEnabled {
		return nil, usageErrorf("'%s' has `tool.uv.package = false` in "+
			"%s, so it cannot be deployed. Either remove "+
			"that setting or point `source.package` at a different workspace "+
			"member.", target.name, target.pyprojectPath)
	}

	plan := &uvLockPlan{projectRoot: projectRoot, target: target, containerRoots: map[string]string{}}
	visited := map[string]bool{}
	validated := map[string]bool{target.normalizedName: true}
	var visit func(pkg *uvLockPackage) error
	visit = func(pkg *uvLockPackage) error {
		if visited[pkg.normalizedName] {
			return nil
		}
		visited[pkg.normalizedName] = true
		if !validated[pkg.normalizedName] {
			if err := workspace.validatePackage(pkg); err != nil {
				return err
			}
			validated[pkg.normalizedName] = true
		}
		for _, name := range pkg.workspaceDependencies {
			if dependency := workspace.byName(name); dependency != nil {
				if err := visit(dependency); err != nil {
					return err
				}
			}
		}
		plan.installOrder = append(plan.installOrder, pkg)
		return nil
	}
	if err := visit(target); err != nil {
		return nil, err
	}

	for _, pkg := range plan.installOrder {
		plan.containerRoots[pkg.root] = containerRootForUVLockPackage(projectRoot, pkg.root)
	}
	for _, pkg := range workspace.packages {
		plan.allWorkspaceRoots = append(plan.allWorkspaceRoots, pkg.root)
	}
	// The server starts where langgraph.json is, when that is in the image.
	workingDir, ok := plan.containerPath(configRoot)
	if !ok {
		workingDir = plan.containerRoots[target.root]
	}
	plan.workingDir = workingDir
	return plan, nil
}

// pyCapitalize is str.capitalize(): the first character in title case and
// the rest in lower case.
func pyCapitalize(text string) string {
	runes := []rune(text)
	if len(runes) == 0 {
		return text
	}
	return string(unicode.ToTitle(runes[0])) + strings.ToLower(string(runes[1:]))
}

// copiedDirs lists the installed packages' directories, relative to the
// workspace root, for an error message.
func (plan *uvLockPlan) copiedDirs() string {
	dirs := make([]string, len(plan.installOrder))
	for i, pkg := range plan.installOrder {
		relative, _ := relativeTo(pkg.root, plan.projectRoot)
		dirs[i] = filepath.ToSlash(relative)
	}
	return strings.Join(dirs, ", ")
}

// rewriteImportPath renames the file of a "<file>:<attribute>" import string
// to its path in the image. A module that is not a file path is left as it
// is. label names what the string is, for the errors.
func (plan *uvLockPlan) rewriteImportPath(configPath, importStr, label string) (string, error) {
	module, attr, _ := strings.Cut(importStr, ":")
	if module == "" || attr == "" {
		return "", fmt.Errorf(`Import string "%s" must be in format "<module>:<attribute>".`, importStr)
	}
	if !strings.ContainsAny(module, `/\`) {
		return importStr, nil
	}
	resolved := resolvePath(pathlibJoin(filepath.Dir(configPath), module))
	switch {
	case !exists(resolved):
		return "", fmt.Errorf("Could not find %s: %s", label, resolved)
	case !isFile(resolved):
		return "", fmt.Errorf("%s must be a file: %s", pyCapitalize(label), resolved)
	}
	container, ok := plan.containerPath(resolved)
	if !ok {
		return "", usageErrorf("%s '%s' resolves to %s, which is "+
			"not inside the target package '%s' or any of its "+
			"workspace dependencies. Only these directories are copied into the "+
			"container: %s. If this file lives in another workspace "+
			"package, add it as a dependency of '%s' with "+
			"`{ workspace = true }` in [tool.uv.sources].",
			pyCapitalize(label), importStr, resolved, plan.target.name, plan.copiedDirs(), plan.target.name)
	}
	return container + ":" + attr, nil
}

// updateGraphPaths renames each graph's file to its path in the image.
func (plan *uvLockPlan) updateGraphPaths(configPath string, config *Object) error {
	graphs, _ := config.Value("graphs").(*Object)
	for _, id := range graphs.Keys() {
		label := "graph '" + id + "'"
		switch data := graphs.Value(id).(type) {
		case *Object:
			if !data.Has("path") {
				return fmt.Errorf("Graph '%s' must contain a 'path' key if it is a dictionary.", id)
			}
			importStr, ok := data.Value("path").(string)
			if !ok {
				return fmt.Errorf("Graph '%s' must have a string 'path', got %s.", id, pyTypeName(data.Value("path")))
			}
			rewritten, err := plan.rewriteImportPath(configPath, importStr, label)
			if err != nil {
				return err
			}
			data.Set("path", rewritten)
		case string:
			rewritten, err := plan.rewriteImportPath(configPath, data, label)
			if err != nil {
				return err
			}
			graphs.Set(id, rewritten)
		default:
			return fmt.Errorf("Graph '%s' must be a string or a dictionary with a 'path' key.", id)
		}
	}
	return nil
}

// updateComponentPath renames the file that config[section][key] imports
// from, when there is one, to its path in the image.
func (plan *uvLockPlan) updateComponentPath(configPath string, config *Object, section, key string) error {
	sectionConfig, ok := config.Value(section).(*Object)
	if !ok {
		return nil
	}
	pathStr, ok := sectionConfig.Value(key).(string)
	if !ok {
		return nil
	}
	rewritten, err := plan.rewriteImportPath(configPath, pathStr, section+"."+key)
	if err != nil {
		return err
	}
	sectionConfig.Set(key, rewritten)
	return nil
}

// updateUIPaths renames each `ui` component's file to its path in the image.
func (plan *uvLockPlan) updateUIPaths(configPath string, config *Object) error {
	ui, ok := config.Value("ui").(*Object)
	if !ok {
		return nil
	}
	for _, name := range ui.Keys() {
		pathStr, ok := ui.Value(name).(string)
		if !ok {
			continue
		}
		resolved := resolvePath(pathlibJoin(filepath.Dir(configPath), pathStr))
		switch {
		case !exists(resolved):
			return fmt.Errorf("Could not find ui '%s': %s", name, resolved)
		case !isFile(resolved):
			return fmt.Errorf("Ui '%s' must be a file: %s", name, resolved)
		}
		container, ok := plan.containerPath(resolved)
		if !ok {
			return usageErrorf("Ui '%s' resolves to %s, which is not inside the "+
				"target package '%s' or any of its workspace "+
				"dependencies. Only these directories are copied into the "+
				"container: %s. If this file lives in another "+
				"workspace package, add it as a dependency of "+
				"'%s' with `{ workspace = true }` in "+
				"[tool.uv.sources].", name, resolved, plan.target.name, plan.copiedDirs(), plan.target.name)
		}
		ui.Set(name, container)
	}
	return nil
}

// pythonConfigToDockerUVLock writes the Dockerfile for a project with
// source.kind "uv". The locked third-party dependencies are installed first,
// from the export of uv.lock, and then each workspace package without its
// dependencies. A workspace root that is not under langgraph.json's
// directory is outside the build context, and is returned as an additional
// one.
func pythonConfigToDockerUVLock(configPath string, config *Object, baseImage, apiVersion string, toUninstall []string) (string, []NamedContext, error) {
	if !imageSupportsUV(baseImage) {
		return "", nil, errors.New("source.kind 'uv' requires a base image with uv support " +
			"(langchain/langgraph-api >= 0.2.47)")
	}

	configRoot := resolvePath(filepath.Dir(configPath))
	source, _ := config.Value("source").(*Object)
	sourceRoot, ok := configDefault(source, "root", ".").(string)
	if !ok {
		return "", nil, fmt.Errorf("`source.root` must be a string, got %s.", pyTypeName(source.Value("root")))
	}
	projectRoot := resolvePath(pathlibJoin(configRoot, sourceRoot))
	if err := validateGitHTTPURLUserinfoFiles([]string{
		filepath.Join(projectRoot, "pyproject.toml"), filepath.Join(projectRoot, "uv.lock"),
	}); err != nil {
		return "", nil, err
	}

	const installCmd = "uv pip install --system"
	_, globalReqsInstall, pipConfigFile := pythonInstallCommands(config, installCmd, "")
	plan, err := planUVLockWorkspace(configPath, config)
	if err != nil {
		return "", nil, err
	}
	pyprojects := make([]string, len(plan.installOrder))
	for i, pkg := range plan.installOrder {
		pyprojects[i] = pkg.pyprojectPath
	}
	if err := validateGitHTTPURLUserinfoFiles(pyprojects); err != nil {
		return "", nil, err
	}

	// Everything the config points at by file is renamed to where the file
	// is in the image.
	if err := plan.updateGraphPaths(configPath, config); err != nil {
		return "", nil, err
	}
	for _, component := range []struct{ section, key string }{
		{"auth", "path"}, {"encryption", "path"}, {"priority", "path"}, {"checkpointer", "path"}, {"http", "app"},
	} {
		if err := plan.updateComponentPath(configPath, config, component.section, component.key); err != nil {
			return "", nil, err
		}
	}
	if err := plan.updateUIPaths(configPath, config); err != nil {
		return "", nil, err
	}

	const workspaceContextName = "uv-workspace-root"
	var contexts []NamedContext
	relativeProjectRoot, insideConfigRoot := relativeTo(plan.projectRoot, configRoot)
	if !insideConfigRoot {
		contexts = append(contexts, NamedContext{Name: workspaceContextName, Path: plan.projectRoot})
	}
	// copyFromProjectRoot copies a path under the workspace root, from the
	// build context or from the workspace's own.
	copyFromProjectRoot := func(relativePath, destination string) string {
		if !insideConfigRoot {
			return "COPY --from=" + workspaceContextName + " " + relativePath + " " + destination
		}
		return "ADD " + filepath.ToSlash(pathlibJoin(relativeProjectRoot, relativePath)) + " " + destination
	}

	const exportDir = "/tmp/uv_export/project"
	envVars := runtimeEnvVars(config)
	image, err := dockerTag(config, baseImage, apiVersion)
	if err != nil {
		return "", nil, err
	}

	var lines []string
	if len(contexts) > 0 {
		// Additional contexts need BuildKit's frontend.contexts capability.
		lines = append(lines, "# syntax=docker/dockerfile:1.4", "")
	}
	lines = append(lines, "FROM "+image, "")
	dockerfileLines, _ := config.Value("dockerfile_lines").([]any)
	for _, line := range dockerfileLines {
		if pyTruthy(line) {
			lines = append(lines, pyStr(line))
		}
	}
	if len(dockerfileLines) > 0 {
		lines = append(lines, "")
	}
	if wantsNode(config) {
		lines = append(lines, "RUN /storage/install-node.sh", "")
	}
	if pipConfigFile != "" {
		lines = append(lines, pipConfigFile, "")
	}

	// uv export reads the lockfile next to every workspace member's
	// pyproject.toml, installed or not.
	lines = append(lines,
		"# -- Installing dependencies from uv.lock --",
		copyFromProjectRoot("pyproject.toml", exportDir+"/pyproject.toml"),
		copyFromProjectRoot("uv.lock", exportDir+"/uv.lock"))
	for _, packageRoot := range slices.Sorted(slices.Values(plan.allWorkspaceRoots)) {
		if packageRoot == plan.projectRoot {
			continue
		}
		relative, _ := relativeTo(packageRoot, plan.projectRoot)
		packagePyproject := filepath.ToSlash(relative) + "/pyproject.toml"
		lines = append(lines, copyFromProjectRoot(packagePyproject, exportDir+"/"+packagePyproject))
	}
	lines = append(lines,
		"WORKDIR "+exportDir,
		"RUN uv export --package "+shellQuote(plan.target.name)+
			" --frozen --no-hashes --no-emit-project --no-emit-workspace -o uv_requirements.txt",
		"RUN "+globalReqsInstall+" -r uv_requirements.txt",
		"RUN rm -rf /tmp/uv_export",
		"# -- End of uv.lock dependencies install --",
		"")

	ignoreSpec, err := buildIgnoreSpec(plan.projectRoot, false)
	if err != nil {
		return "", nil, err
	}
	for _, pkg := range plan.installOrder {
		relative, _ := relativeTo(pkg.root, plan.projectRoot)
		label := filepath.ToSlash(relative)
		lines = append(lines, "# -- Adding workspace package "+label+" --")
		items, err := uvLockPackageCopyItems(pkg, plan, ignoreSpec)
		if err != nil {
			return "", nil, err
		}
		for _, item := range items {
			lines = append(lines, copyFromProjectRoot(item.source, item.destination))
		}
		lines = append(lines,
			"WORKDIR "+plan.containerRoots[pkg.root],
			"RUN "+globalReqsInstall+" --no-deps -e .",
			"# -- End of workspace package "+label+" --",
			"")
	}

	lines = append(lines, envVars...)
	lines = append(lines, "")

	if wantsNode(config) {
		lines = append(lines,
			"# -- Installing JS dependencies --",
			"ENV NODE_VERSION="+nodeVersionOrDefault(config),
			"WORKDIR "+plan.workingDir,
			"RUN "+nodeInstallCommand(plan.target.root)+" && tsx /api/langgraph_api/js/build.mts",
			"# -- End of JS dependencies install --",
			"")
	}

	lines = append(lines, pipCleanupLines(installCmd, toUninstall, "uv"), "", "WORKDIR "+plan.workingDir)
	return strings.Join(lines, lineSeparator), contexts, nil
}

// tomlOrder records the order in which the keys of a TOML table first
// appear in the document, which is the order tomllib's dict has them in.
// children are the tables and arrays under the keys, and items the elements
// of an array.
type tomlOrder struct {
	keys     []string
	children map[string]*tomlOrder
	items    []*tomlOrder
}

// child returns the node for key, adding the key when it is new.
func (order *tomlOrder) child(key string) *tomlOrder {
	if child, ok := order.children[key]; ok {
		return child
	}
	if order.children == nil {
		order.children = map[string]*tomlOrder{}
	}
	child := &tomlOrder{}
	order.children[key] = child
	order.keys = append(order.keys, key)
	return child
}

// descend follows a dotted key. A key that names an array of tables leads to
// the array's last table.
func (order *tomlOrder) descend(parts []string) *tomlOrder {
	for _, part := range parts {
		order = order.child(part)
		if len(order.items) > 0 {
			order = order.items[len(order.items)-1]
		}
	}
	return order
}

// fill records the keys of an inline table or of the tables in an array.
func (order *tomlOrder) fill(value *unstable.Node) {
	switch value.Kind {
	case unstable.InlineTable:
		for it := value.Children(); it.Next(); {
			order.set(it.Node())
		}
	case unstable.Array:
		for it := value.Children(); it.Next(); {
			item := &tomlOrder{}
			order.items = append(order.items, item)
			item.fill(it.Node())
		}
	}
}

// set records a `key = value` line or inline-table entry.
func (order *tomlOrder) set(keyValue *unstable.Node) {
	parts := tomlKeyParts(keyValue.Key())
	order.descend(parts[:len(parts)-1]).child(parts[len(parts)-1]).fill(keyValue.Value())
}

func tomlKeyParts(it unstable.Iterator) []string {
	var parts []string
	for it.Next() {
		parts = append(parts, string(it.Node().Data))
	}
	return parts
}

// tomlKeyOrder reads the key order of a TOML document that is known to
// parse.
func tomlKeyOrder(data []byte) *tomlOrder {
	root := &tomlOrder{}
	current := root
	var parser unstable.Parser
	parser.Reset(data)
	for parser.NextExpression() {
		expression := parser.Expression()
		switch expression.Kind {
		case unstable.Table:
			current = root.descend(tomlKeyParts(expression.Key()))
		case unstable.ArrayTable:
			parts := tomlKeyParts(expression.Key())
			array := root.descend(parts[:len(parts)-1]).child(parts[len(parts)-1])
			current = &tomlOrder{}
			array.items = append(array.items, current)
		case unstable.KeyValue:
			current.set(expression)
		}
	}
	return root
}

// orderedTOML turns a decoded TOML value into the types langgraph.json is
// read into: tables become *Object with their keys in document order,
// integers Int and floats Float. Dates and times stay as they are; nothing
// reads them.
func orderedTOML(value any, order *tomlOrder) any {
	if order == nil {
		order = &tomlOrder{}
	}
	item := func(i int) *tomlOrder {
		if i < len(order.items) {
			return order.items[i]
		}
		return nil
	}
	switch value := value.(type) {
	case map[string]any:
		out := NewObject()
		for _, key := range order.keys {
			if child, ok := value[key]; ok {
				out.Set(key, orderedTOML(child, order.children[key]))
			}
		}
		for _, key := range slices.Sorted(func(yield func(string) bool) {
			for key := range value {
				if !out.Has(key) && !yield(key) {
					return
				}
			}
		}) {
			out.Set(key, orderedTOML(value[key], nil))
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, element := range value {
			out[i] = orderedTOML(element, item(i))
		}
		return out
	case []map[string]any:
		out := make([]any, len(value))
		for i, element := range value {
			out[i] = orderedTOML(element, item(i))
		}
		return out
	case int64:
		return Int(strconv.FormatInt(value, 10))
	case float64:
		return Float(value)
	default:
		return value
	}
}

// loadPyproject is tomllib.load on a pyproject.toml. A file that is not
// TOML is reported in go-toml's words, not tomllib's.
func loadPyproject(pyprojectPath string) (*Object, error) {
	data, err := os.ReadFile(pyprojectPath)
	if err != nil {
		return nil, err
	}
	var values map[string]any
	if err := toml.Unmarshal(data, &values); err != nil {
		return nil, fmt.Errorf("Invalid TOML in %s: %v", pyprojectPath, err)
	}
	return orderedTOML(values, tomlKeyOrder(data)).(*Object), nil
}

// pathlibGlob is sorted(pathlib.Path(root).glob(pattern)) as Python 3.13 has
// it: "**" is any number of directories, and at the end of a pattern files
// too; wildcards match names that start with a dot; "**" does not go through
// symlinks; a pattern that ends in a slash matches directories only.
func pathlibGlob(root, pattern string) ([]string, error) {
	slashed := filepath.ToSlash(pattern)
	if strings.HasPrefix(slashed, "/") || filepath.IsAbs(pattern) {
		return nil, errors.New("Non-relative patterns are unsupported")
	}
	var parts []string
	for _, part := range strings.Split(slashed, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return nil, errors.New("Unacceptable pattern: PosixPath('.')")
	}
	directoriesOnly := strings.HasSuffix(slashed, "/")
	if directoriesOnly {
		parts = append(parts, "")
	}

	separator := string(filepath.Separator)
	addSlash := func(path string) string {
		if strings.HasSuffix(path, separator) {
			return path
		}
		return path + separator
	}
	var matches []string
	var compileErr error
	var selectFrom func(path string, parts []string, exists bool)
	selectFrom = func(path string, parts []string, exists bool) {
		if len(parts) == 0 {
			if !exists {
				if _, err := os.Lstat(path); err != nil {
					return
				}
			}
			matches = append(matches, path)
			return
		}
		part, rest := parts[0], parts[1:]
		switch {
		case part == "**":
			for len(rest) > 0 && rest[0] == "**" {
				rest = rest[1:]
			}
			directories := len(rest) > 0
			selectFrom(addSlash(path), rest, exists)
			stack := []string{addSlash(path)}
			for len(stack) > 0 {
				dir := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				entries, err := os.ReadDir(dir)
				if err != nil {
					continue
				}
				for _, entry := range entries {
					entryPath := addSlash(dir) + entry.Name()
					if entry.IsDir() || !directories {
						selectFrom(entryPath, rest, true)
					}
					if entry.IsDir() {
						stack = append(stack, entryPath)
					}
				}
			}
		case !strings.ContainsAny(part, "*?["):
			// A name, "..", or the empty part a trailing slash leaves.
			selectFrom(addSlash(path)+part, rest, false)
		default:
			var match *regexp.Regexp
			if part != "*" {
				var err error
				if match, err = regexp.Compile(fnmatchSegmentRegex(part)); err != nil {
					compileErr = err
					return
				}
			}
			entries, err := os.ReadDir(path)
			if err != nil {
				return
			}
			for _, entry := range entries {
				if match != nil && !match.MatchString(entry.Name()) {
					continue
				}
				entryPath := addSlash(path) + entry.Name()
				if len(rest) > 0 && !isDir(entryPath) {
					continue
				}
				selectFrom(entryPath, rest, true)
			}
		}
	}
	selectFrom(root, parts, false)
	if compileErr != nil {
		return nil, compileErr
	}

	for i, match := range matches {
		if len(match) > 1 {
			matches[i] = strings.TrimSuffix(match, separator)
		}
	}
	// Paths sort by their components, not as text.
	slices.SortFunc(matches, func(a, b string) int {
		return slices.Compare(strings.Split(a, separator), strings.Split(b, separator))
	})
	return matches, nil
}

// fnmatchSegmentRegex is glob.translate for one path segment, written for
// Go's regexp: "*" and "?" match anything but a slash, "[...]" a set of
// characters, "[!...]" its complement.
func fnmatchSegmentRegex(segment string) string {
	const star = `[^/]*`
	pattern := []rune(segment)
	var parts []string
	for i := 0; i < len(pattern); {
		char := pattern[i]
		i++
		switch char {
		case '*':
			if len(parts) == 0 || parts[len(parts)-1] != star {
				parts = append(parts, star)
			}
		case '?':
			parts = append(parts, `[^/]`)
		case '[':
			j := i
			if j < len(pattern) && pattern[j] == '!' {
				j++
			}
			if j < len(pattern) && pattern[j] == ']' {
				j++
			}
			for j < len(pattern) && pattern[j] != ']' {
				j++
			}
			if j >= len(pattern) {
				parts = append(parts, `\[`)
				continue
			}
			parts = append(parts, fnmatchClass(pattern, i, j))
			i = j + 1
		default:
			parts = append(parts, regexp.QuoteMeta(string(char)))
		}
	}
	return `^(?s:` + strings.Join(parts, "") + `)$`
}

// fnmatchClass translates the bracket expression pattern[i:j], without its
// brackets. A range whose ends are out of order is dropped, as fnmatch drops
// it.
func fnmatchClass(pattern []rune, i, j int) string {
	escape := func(chunk []rune) string {
		return strings.ReplaceAll(strings.ReplaceAll(string(chunk), `\`, `\\`), `-`, `\-`)
	}
	var stuff string
	if !slices.Contains(pattern[i:j], '-') {
		stuff = strings.ReplaceAll(string(pattern[i:j]), `\`, `\\`)
	} else {
		// A hyphen between two characters makes a range of them: the chunks
		// are what lies between such hyphens.
		var chunks [][]rune
		k := i + 1
		if pattern[i] == '!' {
			k = i + 2
		}
		for {
			next := -1
			if k < j {
				next = slices.Index(pattern[k:j], '-')
			}
			if next < 0 {
				break
			}
			k += next
			chunks = append(chunks, slices.Clone(pattern[i:k]))
			i = k + 1
			k += 3
		}
		if i < j {
			chunks = append(chunks, slices.Clone(pattern[i:j]))
		} else {
			chunks[len(chunks)-1] = append(chunks[len(chunks)-1], '-')
		}
		for k := len(chunks) - 1; k > 0; k-- {
			low, high := chunks[k-1], chunks[k]
			if len(low) > 0 && len(high) > 0 && low[len(low)-1] > high[0] {
				chunks[k-1] = append(low[:len(low)-1], high[1:]...)
				chunks = slices.Delete(chunks, k, k+1)
			}
		}
		escaped := make([]string, len(chunks))
		for k, chunk := range chunks {
			escaped[k] = escape(chunk)
		}
		stuff = strings.Join(escaped, "-")
	}
	for _, operator := range []string{"&", "~", "|"} {
		stuff = strings.ReplaceAll(stuff, operator, `\`+operator)
	}
	switch {
	case stuff == "":
		// An empty set matches nothing.
		return `[^\x{0}-\x{10FFFF}]`
	case stuff == "!":
		return `.`
	case stuff[0] == '!':
		stuff = "^" + re2ClassBody(stuff[1:])
	case stuff[0] == '^':
		stuff = `\^` + re2ClassBody(stuff[1:])
	default:
		stuff = re2ClassBody(stuff)
	}
	return "[" + stuff + "]"
}
