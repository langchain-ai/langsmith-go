package agentserver

// Port of langgraph_cli/config.py, the half that turns a validated
// langgraph.json into a Dockerfile or a Compose service. The text it writes
// is the Python CLI's, byte for byte on POSIX; the golden tests compare them.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// lineSeparator joins the lines of a generated Dockerfile. The Python CLI
// uses os.linesep, which is "\r\n" on Windows; Docker reads either, and one
// spelling keeps the output the same on every platform.
const lineSeparator = "\n"

// DockerOptions are the command-line choices that shape a Dockerfile.
type DockerOptions struct {
	// BaseImage replaces the image the config would pick.
	BaseImage string
	// APIVersion replaces the config's api_version.
	APIVersion string
	// InstallCommand and BuildCommand replace the commands a JavaScript
	// project is installed and built with.
	InstallCommand string
	BuildCommand   string
	// BuildContext is the directory a JavaScript monorepo is built from, when
	// it is not the config's own.
	BuildContext string
	// EscapeVariables writes shell variables as "$$dep", for a Dockerfile
	// that is embedded in a Compose file.
	EscapeVariables bool
}

// NamedContext is a directory outside the config's own that the build reads,
// passed to docker as an additional build context.
type NamedContext struct {
	Name string
	Path string
}

// localPackage is a local dependency: its directory, the entry in
// `dependencies` that named it, and where it goes in the image. For a
// package with a pyproject.toml or setup.py, container is the directory name
// under /deps; for any other, the full path.
type localPackage struct {
	path      string
	dep       string
	container string
}

type requirementsFile struct {
	host      string
	container string
}

// localDeps is config.py's LocalDeps: the entries of `dependencies` that
// start with ".", sorted into packages that can be installed as they are
// ("real"), directories of code that are given a pyproject.toml in the image
// ("faux"), and the requirements.txt files of the latter.
type localDeps struct {
	pipReqs            []requirementsFile
	realPkgs           []localPackage
	fauxPkgs           []localPackage
	workingDir         string
	additionalContexts []string
}

// setPackage is a dict assignment: a directory listed twice keeps its place
// and takes the later entry.
func setPackage(packages []localPackage, pkg localPackage) []localPackage {
	for i := range packages {
		if packages[i].path == pkg.path {
			packages[i] = pkg
			return packages
		}
	}
	return append(packages, pkg)
}

// pathlibJoin is `pathlib.Path(base) / rel` on POSIX: an absolute rel
// replaces base, "." components and doubled slashes go, ".." stays.
func pathlibJoin(base, rel string) string {
	rel = filepath.ToSlash(rel)
	joined := rel
	if !strings.HasPrefix(rel, "/") && !filepath.IsAbs(rel) {
		joined = filepath.ToSlash(base) + "/" + rel
	}
	var parts []string
	for _, part := range strings.Split(joined, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	normalized := strings.Join(parts, "/")
	if strings.HasPrefix(joined, "/") {
		normalized = "/" + normalized
	}
	if normalized == "" {
		normalized = "."
	}
	return filepath.FromSlash(normalized)
}

// pathlibName is pathlib.Path(path).name: the last component, "" for "." or
// a root.
func pathlibName(path string) string {
	normalized := filepath.ToSlash(pathlibJoin("", path))
	if normalized == "." || normalized == "/" {
		return ""
	}
	return normalized[strings.LastIndex(normalized, "/")+1:]
}

// relativeTo is path.relative_to(base) when path.is_relative_to(base), which
// compares the paths as written: ".." is a name like any other.
func relativeTo(path, base string) (string, bool) {
	if path == base {
		return ".", true
	}
	prefix := strings.TrimSuffix(base, string(filepath.Separator)) + string(filepath.Separator)
	if strings.HasPrefix(path, prefix) {
		return path[len(prefix):], true
	}
	return "", false
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// listDir is os.listdir, sorted: the Python CLI reads names in whatever order
// the filesystem gives them.
func listDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}
	return names, nil
}

var shellSafe = regexp.MustCompile(`^[a-zA-Z0-9_@%+=:,./-]+$`)

// shellQuote is shlex.quote.
func shellQuote(text string) string {
	if shellSafe.MatchString(text) {
		return text
	}
	return "'" + strings.ReplaceAll(text, "'", `'"'"'`) + "'"
}

// dependencyStrings returns `dependencies` as strings. The Python CLI fails
// with a traceback on an entry that is not one.
func dependencyStrings(config *Object) ([]string, error) {
	list, _ := config.Value("dependencies").([]any)
	out := make([]string, len(list))
	for i, item := range list {
		text, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("`dependencies` must be a list of strings, got %s.", pyTypeName(item))
		}
		out[i] = text
	}
	return out, nil
}

// validateGitHTTPURLUserinfoFiles refuses dependency files that hold a Git
// HTTP URL with credentials in it.
func validateGitHTTPURLUserinfoFiles(paths []string) error {
	for _, path := range paths {
		path = resolvePath(path)
		if !isFile(path) {
			continue
		}
		contents, err := os.ReadFile(path)
		if err != nil {
			return usageErrorf("Could not inspect dependency file for embedded credentials: %s", path)
		}
		if err := validateGitHTTPURLUserinfo([]string{string(contents)}, path); err != nil {
			return err
		}
	}
	return nil
}

// validateLocalDependencyFiles checks the dependency files that are copied
// into a Python image that is not built from a uv lockfile.
func validateLocalDependencyFiles(configPath string, dependencies []string) error {
	var paths []string
	for _, dependency := range dependencies {
		if !strings.HasPrefix(dependency, ".") {
			continue
		}
		root := resolvePath(pathlibJoin(filepath.Dir(configPath), dependency))
		for _, name := range []string{"requirements.txt", "pyproject.toml", "setup.py", "setup.cfg"} {
			paths = append(paths, filepath.Join(root, name))
		}
	}
	return validateGitHTTPURLUserinfoFiles(paths)
}

// pipCleanupLines are the Dockerfile lines that put langgraph-api back in
// case a dependency replaced it, and take the packaging tools out of the
// image.
func pipCleanupLines(installCmd string, toUninstall []string, pipInstaller string) string {
	commands := []string{"# -- Ensure user deps didn't inadvertently overwrite langgraph-api\n" +
		"RUN mkdir -p /api/langgraph_api /api/langgraph_runtime /api/langgraph_license && " +
		"touch /api/langgraph_api/__init__.py /api/langgraph_runtime/__init__.py /api/langgraph_license/__init__.py\n" +
		"RUN PYTHONDONTWRITEBYTECODE=1 " + installCmd + " --no-cache-dir --no-deps -e /api\n" +
		"# -- End of ensuring user deps didn't inadvertently overwrite langgraph-api --\n" +
		"# -- Removing build deps from the final image ~<:===~~~ --"}
	if len(toUninstall) > 0 {
		sorted := slices.Sorted(slices.Values(toUninstall))
		packs := strings.Join(sorted, " ")
		commands = append(commands, "RUN pip uninstall -y "+packs)
		removals := func(sitePackages, bin string) string {
			globs := make([]string, len(toUninstall))
			for i, pack := range toUninstall {
				globs[i] = sitePackages + pack + "*"
			}
			remove := strings.Join(globs, " ")
			if slices.Contains(toUninstall, "pip") {
				remove += ` && find ` + bin + ` -name "pip*" -delete || true`
			}
			return "RUN rm -rf " + remove
		}
		commands = append(commands,
			removals("/usr/local/lib/python*/site-packages/", "/usr/local/bin"),
			removals("/usr/lib/python*/site-packages/", "/usr/bin"))
		if pipInstaller == "uv" {
			commands = append(commands, "RUN uv pip uninstall --system "+packs+" && rm /usr/bin/uv /usr/bin/uvx")
		}
	} else if pipInstaller == "uv" {
		commands = append(commands, "RUN rm /usr/bin/uv /usr/bin/uvx\n# -- End of build deps removal --")
	}
	return strings.Join(commands, "\n")
}

// assembleLocalDeps sorts the local entries of `dependencies` into real and
// faux packages and works out where each goes in the image.
func assembleLocalDeps(configPath string, dependencies []string) (*localDeps, error) {
	configDir := filepath.Dir(resolvePath(configPath))
	reserved := []string{
		"src", "langgraph-api", "langgraph_api", "langgraph", "langchain-core",
		"langchain_core", "pydantic", "orjson", "fastapi", "uvicorn", "psycopg",
		"httpx", "langsmith",
	}
	checkReserved := func(name, ref string) error {
		if slices.Contains(reserved, name) {
			return fmt.Errorf("Package name '%s' used in local dep '%s' is reserved. Rename the directory.", name, ref)
		}
		reserved = append(reserved, name)
		return nil
	}
	counter := map[string]int{}
	deps := &localDeps{}

	for _, dep := range dependencies {
		if !strings.HasPrefix(dep, ".") {
			continue
		}
		// Resolving the path is also what catches a mistyped one.
		resolved := resolvePath(pathlibJoin(configDir, dep))
		switch {
		case !exists(resolved):
			return nil, fmt.Errorf("Could not find local dependency: %s", resolved)
		case !isDir(resolved):
			return nil, fmt.Errorf("Local dependency must be a directory: %s", resolved)
		case resolved == configDir:
		default:
			if _, inside := relativeTo(resolved, configDir); !inside {
				deps.additionalContexts = append(deps.additionalContexts, resolved)
			}
		}

		files, err := listDir(resolved)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(resolved)
		if slices.Contains(files, "pyproject.toml") || slices.Contains(files, "setup.py") {
			containerName := name
			if counter[containerName] > 0 {
				containerName += "_" + strconv.Itoa(counter[containerName])
			}
			counter[containerName]++
			deps.realPkgs = setPackage(deps.realPkgs, localPackage{path: resolved, dep: dep, container: containerName})
			if dep == "." {
				deps.workingDir = "/deps/" + containerName
			}
			continue
		}

		// No packaging metadata: the directory is code to put on the path.
		var containerPath string
		if slices.Contains(files, "__init__.py") {
			// Flat layout: the directory is the package.
			if strings.Contains(name, "-") {
				return nil, fmt.Errorf("Package name '%s' contains a hyphen. "+
					"Rename the directory to use it as flat-layout package.", name)
			}
			if err := checkReserved(name, dep); err != nil {
				return nil, err
			}
			containerPath = "/deps/outer-" + name + "/" + name
		} else {
			// Src layout: each directory of Python files in it is a package.
			containerPath = "/deps/outer-" + name + "/src"
			for _, file := range files {
				sub := filepath.Join(resolved, file)
				if !isDir(sub) || file == "__pycache__" || strings.HasPrefix(file, ".") {
					continue
				}
				subfiles, err := listDir(sub)
				if errors.Is(err, os.ErrPermission) {
					continue
				}
				if err != nil {
					return nil, err
				}
				if slices.ContainsFunc(subfiles, func(subfile string) bool { return strings.HasSuffix(subfile, ".py") }) {
					if err := checkReserved(file, dep); err != nil {
						return nil, err
					}
				}
			}
		}
		deps.fauxPkgs = setPackage(deps.fauxPkgs, localPackage{path: resolved, dep: dep, container: containerPath})
		if dep == "." {
			deps.workingDir = containerPath
		}
		if slices.Contains(files, "requirements.txt") {
			deps.pipReqs = append(deps.pipReqs, requirementsFile{
				host:      filepath.Join(resolved, "requirements.txt"),
				container: containerPath + "/requirements.txt",
			})
		}
	}
	return deps, nil
}

// containerModulePath maps a file on the host to its path in the image: under
// the real package that holds it, or else the faux one. ok is false when no
// local dependency holds it.
func (deps *localDeps) containerModulePath(resolved string) (string, bool) {
	for _, pkg := range deps.realPkgs {
		if rel, ok := relativeTo(resolved, pkg.path); ok {
			return pathlibPosixJoin("/deps", filepath.Base(pkg.path), rel), true
		}
	}
	for _, pkg := range deps.fauxPkgs {
		if rel, ok := relativeTo(resolved, pkg.path); ok {
			return pkg.container + "/" + filepath.ToSlash(rel), true
		}
	}
	return "", false
}

func pathlibPosixJoin(parts ...string) string {
	return filepath.ToSlash(pathlibJoin(parts[0], strings.Join(parts[1:], "/")))
}

// rewriteImportPath is the shared half of _update_graph_paths and
// _update_http_app_path: "<module>:<attribute>" where a module with a slash
// in it is a file, which must be inside a local dependency and is renamed to
// its path in the image. missing, notFile and uncovered word the three
// failures.
func rewriteImportPath(configPath, importStr string, deps *localDeps, missing, notFile, uncovered string) (string, error) {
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
		return "", fmt.Errorf("%s: %s", missing, resolved)
	case !isFile(resolved):
		return "", fmt.Errorf("%s: %s", notFile, resolved)
	}
	container, ok := deps.containerModulePath(resolved)
	if !ok {
		return "", errors.New(uncovered)
	}
	return container + ":" + attr, nil
}

// updateGraphPaths renames each graph's file to its path in the image.
func updateGraphPaths(configPath string, config *Object, deps *localDeps) error {
	graphs, _ := config.Value("graphs").(*Object)
	for _, id := range graphs.Keys() {
		var importStr string
		object, isObject := graphs.Value(id).(*Object)
		switch data := graphs.Value(id).(type) {
		case *Object:
			path, ok := data.Get("path")
			if !ok {
				return fmt.Errorf("Graph '%s' must contain a 'path' key if  it is a dictionary.", id)
			}
			importStr, _ = path.(string)
		case string:
			importStr = data
		default:
			return fmt.Errorf("Graph '%s' must be a string or a dictionary with a 'path' key.", id)
		}
		rewritten, err := rewriteImportPath(configPath, importStr, deps,
			"Could not find local module", "Local module must be a file",
			fmt.Sprintf("Module '%s' not found in 'dependencies' list. "+
				"Add its containing package to 'dependencies' list.", importStr))
		if err != nil {
			return err
		}
		if rewritten == importStr {
			continue
		}
		if isObject {
			object.Set("path", rewritten)
		} else {
			graphs.Set(id, rewritten)
		}
	}
	return nil
}

// updateHTTPAppPath renames http.app's file to its path in the image.
func updateHTTPAppPath(configPath string, config *Object, deps *localDeps) error {
	httpConfig, _ := config.Value("http").(*Object)
	app, _ := httpConfig.Value("app").(string)
	if app == "" {
		return nil
	}
	rewritten, err := rewriteImportPath(configPath, app, deps,
		"Could not find HTTP app module", "HTTP app module must be a file",
		fmt.Sprintf("HTTP app module '%s' not found in 'dependencies' list. "+
			"Add its containing package to 'dependencies' list.", app))
	if err != nil {
		return err
	}
	if rewritten != app {
		httpConfig.Set("app", rewritten)
	}
	return nil
}

// updateSectionPath is _update_auth_path and its siblings for encryption,
// priority and checkpointer: a "./file.py:name" path in the section is
// renamed to the file's path in the image. label words the errors.
func updateSectionPath(configPath string, config *Object, deps *localDeps, section, label string) error {
	sectionConfig, _ := config.Value(section).(*Object)
	pathStr, _ := sectionConfig.Value("path").(string)
	if pathStr == "" {
		return nil
	}
	module, attr, found := strings.Cut(pathStr, ":")
	if !found || !strings.HasPrefix(module, ".") {
		return nil
	}
	// The path is compared as written, without following "..".
	resolved := pathlibJoin(filepath.Dir(configPath), module)
	switch {
	case !exists(resolved):
		return fmt.Errorf("%s file not found: %s (from %s)", label, resolved, pathStr)
	case !isFile(resolved):
		return fmt.Errorf("%s path must be a file: %s", label, resolved)
	}
	for _, pkg := range deps.fauxPkgs {
		if rel, ok := relativeTo(resolved, pkg.path); ok {
			sectionConfig.Set("path", pkg.container+"/"+filepath.ToSlash(rel)+":"+attr)
			return nil
		}
	}
	for _, pkg := range deps.realPkgs {
		if rel, ok := relativeTo(resolved, pkg.path); ok {
			sectionConfig.Set("path", "/deps/"+filepath.Base(pkg.path)+"/"+filepath.ToSlash(rel)+":"+attr)
			return nil
		}
	}
	return fmt.Errorf("%s file '%s' not covered by dependencies.\n"+
		"Add its parent directory to the 'dependencies' array in your config.\n"+
		"Current dependencies: %s", label, resolved, pyStr(config.Value("dependencies")))
}

// runtimeEnvVars are the ENV lines that hand the config to the server.
func runtimeEnvVars(config *Object) []string {
	var lines []string
	for _, entry := range []struct{ key, env string }{
		{"store", "LANGGRAPH_STORE"},
		{"auth", "LANGGRAPH_AUTH"},
		{"encryption", "LANGGRAPH_ENCRYPTION"},
		{"priority", "LANGGRAPH_PRIORITY"},
		{"http", "LANGGRAPH_HTTP"},
		{"webhooks", "LANGGRAPH_WEBHOOKS"},
		{"checkpointer", "LANGGRAPH_CHECKPOINTER"},
		{"ui", "LANGGRAPH_UI"},
		{"ui_config", "LANGGRAPH_UI_CONFIG"},
	} {
		if value := config.Value(entry.key); value != nil {
			lines = append(lines, "ENV "+entry.env+"='"+DumpJSON(value)+"'")
		}
	}
	return append(lines, "ENV LANGSERVE_GRAPHS='"+DumpJSON(config.Value("graphs"))+"'")
}

// nodeInstallCommand picks the package manager's install command from the
// lockfile in the project, or else from package.json.
func nodeInstallCommand(projectDir string) string {
	has := func(name string) bool { return isFile(filepath.Join(projectDir, name)) }
	switch {
	case has("yarn.lock"):
		return "yarn install --frozen-lockfile"
	case has("pnpm-lock.yaml"):
		return "pnpm i --frozen-lockfile"
	case has("package-lock.json"):
		return "npm ci"
	case has("bun.lockb"):
		return "bun i"
	}
	switch packageManagerName(filepath.Join(projectDir, "package.json")) {
	case "yarn":
		return "yarn install"
	case "pnpm":
		return "pnpm i"
	case "bun":
		return "bun i"
	}
	return "npm i"
}

// packageManagerName reads the package manager a package.json asks for, from
// packageManager or devEngines.packageManager.name.
func packageManagerName(packageJSONPath string) string {
	value, err := readJSONFile(packageJSONPath)
	if err != nil {
		return ""
	}
	manifest, _ := value.(*Object)
	if name, _ := manifest.Value("packageManager").(string); name != "" {
		name, _, _ = strings.Cut(strings.TrimLeft(name, "^"), "@")
		return name
	}
	devEngines, _ := manifest.Value("devEngines").(*Object)
	manager, _ := devEngines.Value("packageManager").(*Object)
	name, _ := manager.Value("name").(string)
	return name
}

var imageSemverPattern = regexp.MustCompile(`:(\d+(?:\.\d+)?(?:\.\d+)?)(?:-|$)`)

// imageSupportsUV reports whether a base image ships uv: every one from
// 0.2.47 on does, and an image without a version tag is taken to be newer.
func imageSupportsUV(baseImage string) bool {
	if baseImage == "langchain/langgraph-trial" {
		return false
	}
	match := imageSemverPattern.FindStringSubmatch(baseImage)
	if match == nil {
		return true
	}
	var version []int
	for _, part := range strings.Split(match[1], ".") {
		number, _ := strconv.Atoi(part)
		version = append(version, number)
	}
	return slices.Compare(version, []int{0, 2, 47}) >= 0
}

// buildToolsToUninstall is get_build_tools_to_uninstall: the packaging tools
// keep_pkg_tools does not ask to keep.
func buildToolsToUninstall(config *Object) ([]string, error) {
	keep := config.Value("keep_pkg_tools")
	if !pyTruthy(keep) {
		return buildTools, nil
	}
	switch keep := keep.(type) {
	case bool:
		return nil, nil
	case []any:
		var remove []string
		for _, tool := range keep {
			if text, ok := tool.(string); !ok || !slices.Contains(buildTools, text) {
				return nil, fmt.Errorf("Invalid build tool to uninstall: %s. Expected one of ('pip', 'setuptools', 'wheel')", pyStr(tool))
			}
		}
		for _, tool := range buildTools {
			if !slices.Contains(keep, any(tool)) {
				remove = append(remove, tool)
			}
		}
		return remove, nil
	default:
		return nil, fmt.Errorf("Invalid value for keep_pkg_tools: %s."+
			" Expected True or a list containing any of {expected}.", pyStr(keep))
	}
}

// pythonInstallCommands are the pip command lines for requirements and for
// the local packages, and the line that adds the pip config file, if any.
func pythonInstallCommands(config *Object, installCmd, editableInstallCmd string) (localReqs, globalReqs, pipConfigFile string) {
	env := "PYTHONDONTWRITEBYTECODE=1"
	pipConfig := config.Value("pip_config_file")
	if pyTruthy(pipConfig) {
		env = "PIP_CONFIG_FILE=/pipconfig.txt " + env
		pipConfigFile = "ADD " + pyStr(pipConfig) + " /pipconfig.txt"
	}
	const options = "--no-cache-dir -c /api/constraints.txt"
	if editableInstallCmd == "" {
		editableInstallCmd = installCmd
	}
	return env + " " + installCmd + " " + options, env + " " + editableInstallCmd + " " + options, pipConfigFile
}

func joinNonEmpty(parts []string, separator string) string {
	var kept []string
	for _, part := range parts {
		if part != "" {
			kept = append(kept, part)
		}
	}
	return strings.Join(kept, separator)
}

// dockerfileLines are the config's own lines, added after FROM.
func dockerfileLines(config *Object) string {
	list, _ := config.Value("dockerfile_lines").([]any)
	lines := make([]string, len(list))
	for i, line := range list {
		lines[i] = pyStr(line)
	}
	return strings.Join(lines, lineSeparator)
}

// wantsNode reports whether the image needs Node.js beside Python: a `ui` or
// a node_version in the config.
func wantsNode(config *Object) bool {
	return pyTruthy(config.Value("ui")) || pyTruthy(config.Value("node_version"))
}

func nodeVersionOrDefault(config *Object) string {
	if version := config.Value("node_version"); pyTruthy(version) {
		return pyStr(version)
	}
	return defaultNodeVersion
}

// pythonConfigToDocker writes the Dockerfile for a project with Python
// graphs.
func pythonConfigToDocker(configPath string, config *Object, baseImage string, opts DockerOptions) (string, []NamedContext, error) {
	uninstall, err := buildToolsToUninstall(config)
	if err != nil {
		return "", nil, err
	}
	if sourceKind(config) == "uv" {
		return pythonConfigToDockerUVLock(configPath, config, baseImage, opts.APIVersion, uninstall)
	}
	dependencies, err := dependencyStrings(config)
	if err != nil {
		return "", nil, err
	}
	if err := validateLocalDependencyFiles(configPath, dependencies); err != nil {
		return "", nil, err
	}
	pipInstaller := pyStr(configDefault(config, "pip_installer", "auto"))
	if pipInstaller == "auto" {
		pipInstaller = "pip"
		if imageSupportsUV(baseImage) {
			pipInstaller = "uv"
		}
	}
	var installCmd string
	switch pipInstaller {
	case "uv":
		installCmd = "uv pip install --system"
	case "pip":
		installCmd = "pip install"
	default:
		return "", nil, fmt.Errorf("Invalid pip_installer: %s", pipInstaller)
	}

	depVar := "$dep"
	if opts.EscapeVariables {
		depVar = "$$dep"
	}
	useUV := pipInstaller == "uv"
	editableInstallCmd := ""
	if useUV {
		editableInstallCmd = `uv --directory "` + depVar + `" pip install --system`
	}
	localReqsInstall, globalReqsInstall, pipConfigFile := pythonInstallCommands(config, installCmd, editableInstallCmd)

	var pypiDeps []string
	for _, dep := range dependencies {
		if !strings.HasPrefix(dep, ".") {
			pypiDeps = append(pypiDeps, dep)
		}
	}
	deps, err := assembleLocalDeps(configPath, dependencies)
	if err != nil {
		return "", nil, err
	}
	// Everything the config points at by file is renamed to where the file
	// is in the image.
	if err := updateGraphPaths(configPath, config, deps); err != nil {
		return "", nil, err
	}
	for _, section := range []struct{ key, label string }{
		{"auth", "Auth"}, {"encryption", "Encryption"}, {"priority", "Priority"}, {"checkpointer", "Checkpointer"},
	} {
		if err := updateSectionPath(configPath, config, deps, section.key, section.label); err != nil {
			return "", nil, err
		}
	}
	if err := updateHTTPAppPath(configPath, config, deps); err != nil {
		return "", nil, err
	}

	isAdditional := func(path string) bool { return slices.Contains(deps.additionalContexts, path) }
	configDir := filepath.Dir(configPath)

	pipPkgs := ""
	if len(pypiDeps) > 0 {
		pipPkgs = "RUN " + localReqsInstall + " " + strings.Join(pypiDeps, " ")
	}
	pipReqs := ""
	if len(deps.pipReqs) > 0 {
		var lines, files []string
		for _, req := range deps.pipReqs {
			if isAdditional(filepath.Dir(req.host)) {
				lines = append(lines, "COPY --from=outer-"+filepath.Base(req.host)+" requirements.txt "+req.container)
			} else {
				rel, ok := relativeTo(req.host, configDir)
				if !ok {
					return "", nil, fmt.Errorf("'%s' is not in the subpath of '%s'", req.host, configDir)
				}
				lines = append(lines, "ADD "+filepath.ToSlash(rel)+" "+req.container)
			}
			files = append(files, "-r "+req.container)
		}
		lines = append(lines, "RUN "+localReqsInstall+" "+strings.Join(files, " "))
		pipReqs = "# -- Installing local requirements --\n" +
			strings.Join(lines, lineSeparator) + "\n" +
			"# -- End of local requirements install --"
	}

	// A faux package gets a pyproject.toml that ships every file in it:
	// https://setuptools.pypa.io/en/latest/userguide/datafiles.html#package-data
	fauxPkgs := make([]string, len(deps.fauxPkgs))
	for i, pkg := range deps.fauxPkgs {
		name := filepath.Base(pkg.path)
		copyLine := "COPY " + pkg.dep + " " + pkg.container
		if isAdditional(pkg.path) {
			copyLine = "COPY --from=outer-" + name + " . " + pkg.container
		}
		fauxPkgs[i] = "# -- Adding non-package dependency " + name + " --\n" +
			copyLine + "\n" +
			"RUN set -ex && \\\n" +
			"    for line in '[project]' \\\n" +
			"                'name = \"" + name + "\"' \\\n" +
			"                'version = \"0.1\"' \\\n" +
			"                '[tool.setuptools.package-data]' \\\n" +
			"                '\"*\" = [\"**/*\"]' \\\n" +
			"                '[build-system]' \\\n" +
			"                'requires = [\"setuptools>=61\"]' \\\n" +
			"                'build-backend = \"setuptools.build_meta\"'; do \\\n" +
			"        echo \"$line\" >> " + shellQuote("/deps/outer-"+name+"/pyproject.toml") + "; \\\n" +
			"    done\n" +
			"# -- End of non-package dependency " + name + " --"
	}

	localPkgs := make([]string, len(deps.realPkgs))
	for i, pkg := range deps.realPkgs {
		copyLine := "COPY " + pkg.dep + " /deps/" + pkg.container
		if isAdditional(pkg.path) {
			copyLine = "COPY --from=" + pkg.container + " . /deps/" + pkg.container
		}
		localPkgs[i] = "# -- Adding local package " + pkg.dep + " --\n" +
			copyLine + "\n" +
			"# -- End of local package " + pkg.dep + " --"
	}

	var contexts []NamedContext
	for _, path := range deps.additionalContexts {
		if slices.ContainsFunc(contexts, func(context NamedContext) bool { return context.Path == path }) {
			continue
		}
		preferred := "outer-" + filepath.Base(path)
		if i := slices.IndexFunc(deps.realPkgs, func(pkg localPackage) bool { return pkg.path == path }); i >= 0 {
			preferred = deps.realPkgs[i].container
		}
		name := preferred
		for suffix := 1; slices.ContainsFunc(contexts, func(context NamedContext) bool { return context.Name == name }); suffix++ {
			name = preferred + "_" + strconv.Itoa(suffix)
		}
		contexts = append(contexts, NamedContext{Name: name, Path: path})
	}

	installNode := ""
	jsInstall := ""
	if wantsNode(config) && deps.workingDir != "" {
		installNode = "RUN /storage/install-node.sh"
		jsInstall = strings.Join([]string{
			"# -- Installing JS dependencies --",
			"ENV NODE_VERSION=" + nodeVersionOrDefault(config),
			"WORKDIR " + deps.workingDir,
			"RUN " + nodeInstallCommand(configDir) + " && tsx /api/langgraph_api/js/build.mts",
			"# -- End of JS dependencies install --",
		}, lineSeparator)
	}
	installs := joinNonEmpty([]string{
		installNode, pipConfigFile, pipPkgs, pipReqs,
		strings.Join(localPkgs, lineSeparator),
		strings.Join(fauxPkgs, lineSeparator+lineSeparator),
	}, lineSeparator+lineSeparator)

	envVars := runtimeEnvVars(config)
	image, err := dockerTag(config, baseImage, opts.APIVersion)
	if err != nil {
		return "", nil, err
	}

	var contents []string
	if len(contexts) > 0 {
		// Additional contexts need BuildKit's frontend.contexts capability.
		contents = append(contents, "# syntax=docker/dockerfile:1.4", "")
	}
	editableInstall := globalReqsInstall + " -e ."
	if !useUV {
		editableInstall = `(cd "` + depVar + `" && ` + editableInstall + ")"
	}
	localDepsInstall := "RUN for dep in /deps/*; do " +
		`            echo "Installing ` + depVar + `"; ` +
		`            if [ -d "` + depVar + `" ]; then ` +
		`                echo "Installing ` + depVar + `"; ` +
		"                " + editableInstall + "; " +
		"            fi; " +
		"        done"
	workdir := ""
	if deps.workingDir != "" {
		workdir = "WORKDIR " + deps.workingDir
	}
	contents = append(contents,
		"FROM "+image,
		"",
		dockerfileLines(config),
		"",
		installs,
		"",
		"# -- Installing all local dependencies --",
		localDepsInstall,
		"# -- End of local dependencies install --",
		strings.Join(envVars, lineSeparator),
		"",
		jsInstall,
		"",
		pipCleanupLines(installCmd, uninstall, pipInstaller),
		"",
		workdir,
	)
	return strings.Join(contents, lineSeparator), contexts, nil
}

const nodeBuildStep = `RUN (test ! -f /api/langgraph_api/js/build.mts && echo "Prebuild script not found, skipping") || tsx /api/langgraph_api/js/build.mts`

// nodeConfigToDocker writes the Dockerfile for a project whose graphs are all
// JavaScript or TypeScript.
func nodeConfigToDocker(configPath string, config *Object, baseImage string, opts DockerOptions) (string, []NamedContext, error) {
	configRoot := resolvePath(filepath.Dir(configPath))
	installRoot := configRoot
	if opts.BuildContext != "" {
		installRoot = resolvePath(opts.BuildContext)
	}
	roots := []string{installRoot}
	if installRoot != configRoot {
		roots = append(roots, configRoot)
	}
	var manifests []string
	for _, root := range roots {
		for _, name := range []string{"package.json", "package-lock.json", "yarn.lock", "pnpm-lock.yaml"} {
			manifests = append(manifests, filepath.Join(root, name))
		}
	}
	if err := validateGitHTTPURLUserinfoFiles(manifests); err != nil {
		return "", nil, err
	}
	installCmd := opts.InstallCommand
	if installCmd == "" {
		installCmd = nodeInstallCommand(installRoot)
	}

	// Without a build context the project is its own root. With one, a
	// monorepo is installed from its root and built from the config's
	// directory.
	projectPath := "/deps/" + pathlibName(filepath.Dir(configPath))
	addTarget, installWorkdir := projectPath, projectPath
	buildStep := nodeBuildStep
	if opts.BuildContext != "" {
		relative, err := relativeWorkdir(configPath, opts.BuildContext)
		if err != nil {
			return "", nil, err
		}
		containerRoot := "/deps/" + pathlibName(opts.BuildContext)
		projectPath = containerRoot
		if relative != "" {
			projectPath = containerRoot + "/" + relative
		}
		addTarget, installWorkdir = containerRoot, containerRoot
		if opts.BuildCommand != "" {
			buildStep = "RUN " + opts.BuildCommand
		}
	}

	image, err := dockerTag(config, baseImage, opts.APIVersion)
	if err != nil {
		return "", nil, err
	}
	return strings.Join([]string{
		"FROM " + image,
		"",
		dockerfileLines(config),
		"",
		"ADD . " + addTarget,
		"",
		"WORKDIR " + installWorkdir,
		"",
		"RUN " + installCmd,
		"",
		strings.Join(runtimeEnvVars(config), lineSeparator),
		"",
		"WORKDIR " + projectPath,
		"",
		buildStep,
	}, lineSeparator), nil, nil
}

// relativeWorkdir is the config's directory relative to the build context,
// "" when they are the same.
func relativeWorkdir(configPath, buildContext string) (string, error) {
	relative, ok := relativeTo(resolvePath(filepath.Dir(configPath)), resolvePath(buildContext))
	if !ok {
		return "", fmt.Errorf("Configuration file %s is not under the build context %s. "+
			"Please run the command from a directory that contains your langgraph.json file, ", configPath, buildContext)
	}
	if relative == "." {
		return "", nil
	}
	// The path is used inside the image, which is Linux whatever the host is.
	return filepath.ToSlash(relative), nil
}

// isNodeOnly reports whether the config has JavaScript graphs and no Python
// ones.
func isNodeOnly(config *Object) bool {
	return pyTruthy(config.Value("node_version")) && !pyTruthy(config.Value("python_version"))
}

// DefaultBaseImage is the image a config builds on when neither it nor the
// command line names one.
func DefaultBaseImage(config *Object, engineRuntimeMode string) string {
	switch {
	case pyTruthy(config.Value("base_image")):
		return pyStr(config.Value("base_image"))
	case isNodeOnly(config):
		return "langchain/langgraphjs-api"
	case engineRuntimeMode == "distributed":
		return "langchain/langgraph-executor"
	}
	return "langchain/langgraph-api"
}

// dockerTag is docker_tag: the base image with the tag for the config's
// language version, distro and API version.
func dockerTag(config *Object, baseImage, apiVersion string) (string, error) {
	if apiVersion == "" {
		if version := config.Value("api_version"); pyTruthy(version) {
			apiVersion = pyStr(version)
		}
	}
	if baseImage == "" {
		baseImage = DefaultBaseImage(config, "")
	}
	distroTag := ""
	if distro := config.Value("image_distro"); distro != defaultImageDistro {
		distroTag = "-" + pyStr(distro)
	}
	if tag := config.Value("_INTERNAL_docker_tag"); pyTruthy(tag) {
		return baseImage + ":" + pyStr(tag), nil
	}

	language, version := "py", config.Value("python_version")
	if isNodeOnly(config) {
		language, version = "node", config.Value("node_version")
	}
	versionDistroTag := pyStr(version) + distroTag

	switch {
	case apiVersion != "":
		resolved, err := resolveCompatibleAPIVersion(apiVersion, baseImage, language+versionDistroTag)
		if err != nil {
			return "", err
		}
		return baseImage + ":" + resolved + "-" + language + versionDistroTag, nil
	case strings.Contains(baseImage, "/langgraph-server") && !strings.Contains(baseImage, versionDistroTag):
		return baseImage + "-" + language + versionDistroTag, nil
	}
	return baseImage + ":" + versionDistroTag, nil
}

// ConfigToDocker is config_to_docker: the Dockerfile for a validated config,
// and the directories outside the config's own that the build needs as
// additional contexts. It renames the files the config points at to their
// paths in the image, in config itself.
func ConfigToDocker(configPath string, config *Object, opts DockerOptions) (string, []NamedContext, error) {
	baseImage := opts.BaseImage
	if baseImage == "" {
		baseImage = DefaultBaseImage(config, "")
	}
	if isNodeOnly(config) {
		return nodeConfigToDocker(configPath, config, baseImage, opts)
	}
	return pythonConfigToDocker(configPath, config, baseImage, opts)
}

// pyIndent is textwrap.indent: prefix before every line that is not blank.
func pyIndent(text, prefix string) string {
	var out strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.TrimSpace(line) != "" {
			out.WriteString(prefix)
		}
		out.WriteString(line)
	}
	return out.String()
}

// ComposeOptions are the command-line choices that shape a Compose service.
type ComposeOptions struct {
	BaseImage  string
	APIVersion string
	// Image is an image that is already built. With it the service has no
	// build section.
	Image string
	// Watch adds a develop.watch section that rebuilds on changes.
	Watch bool
	// EngineRuntimeMode "distributed" adds the orchestrator and executor
	// services.
	EngineRuntimeMode string
}

// ConfigToCompose is config_to_compose: the part of a Compose file's
// langgraph-api service that depends on the config, indented to sit under
// the service's `environment:` key.
func ConfigToCompose(configPath string, config *Object, opts ComposeOptions) (string, error) {
	baseImage := opts.BaseImage
	if baseImage == "" {
		baseImage = DefaultBaseImage(config, "")
	}

	var envVars []string
	envFile := ""
	switch env := config.Value("env").(type) {
	case *Object:
		for _, key := range env.Keys() {
			envVars = append(envVars, "            "+key+`: "`+pyStr(env.Value(key))+`"`)
		}
	case string:
		envFile = "env_file: " + env
	}
	envVarsStr := pyIndent(strings.Join(envVars, "\n"), "            ")

	watch := ""
	if opts.Watch {
		dependencies, err := dependencyStrings(config)
		if err != nil {
			return "", err
		}
		if len(dependencies) == 0 {
			dependencies = []string{"."}
		}
		actions := []string{"- path: " + filepath.Base(configPath) + "\n  action: rebuild"}
		for _, dep := range dependencies {
			if strings.HasPrefix(dep, ".") {
				actions = append(actions, "- path: "+dep+"\n  action: rebuild")
			}
		}
		watch = "\n        develop:\n            watch:\n" +
			pyIndent(strings.Join(actions, "\n"), "                ") + "\n"
	}
	if opts.Image != "" {
		return "\n" + envVarsStr + "\n        " + envFile + "\n        " + watch + "\n", nil
	}

	// The executor is built from the config as it was before its paths were
	// renamed for the API image.
	var snapshot *Object
	if opts.EngineRuntimeMode == "distributed" {
		snapshot = config.Copy()
	}
	contextsBlock := func(contexts []NamedContext, indent string) string {
		if len(contexts) == 0 {
			return ""
		}
		lines := make([]string, len(contexts))
		for i, context := range contexts {
			lines[i] = indent + "    - " + context.Name + ": " + context.Path
		}
		return "\n" + indent + "additional_contexts:\n" + strings.Join(lines, "\n")
	}

	dockerfile, contexts, err := ConfigToDocker(configPath, config, DockerOptions{
		BaseImage: baseImage, APIVersion: opts.APIVersion, EscapeVariables: true,
	})
	if err != nil {
		return "", err
	}
	result := "\n" + envVarsStr + "\n" +
		"        " + envFile + "\n" +
		"        pull_policy: build\n" +
		"        build:\n" +
		"            context: ." + contextsBlock(contexts, "            ") + "\n" +
		"            dockerfile_inline: |\n" +
		pyIndent(dockerfile, "                ") + "\n" +
		"        " + watch + "\n"
	if opts.EngineRuntimeMode != "distributed" {
		return result, nil
	}

	executorDockerfile, executorContexts, err := ConfigToDocker(configPath, snapshot, DockerOptions{
		BaseImage:  DefaultBaseImage(snapshot, "distributed"),
		APIVersion: opts.APIVersion, EscapeVariables: true,
	})
	if err != nil {
		return "", err
	}
	const postgresURI = "postgres://postgres:postgres@langgraph-postgres:5432/postgres?sslmode=disable"
	result += "    langgraph-orchestrator:\n" +
		"        image: langchain/langgraph-orchestrator-licensed:latest\n" +
		"        depends_on:\n" +
		"            langgraph-api:\n" +
		"                condition: service_healthy\n" +
		"            langgraph-postgres:\n" +
		"                condition: service_healthy\n" +
		"        environment:\n" +
		"            DATABASE_URI: " + postgresURI + "\n" +
		"            EXECUTOR_TARGET: langgraph-executor:8188\n" +
		"        " + envFile + "\n" +
		"    langgraph-executor:\n" +
		"        depends_on:\n" +
		"            langgraph-postgres:\n" +
		"                condition: service_healthy\n" +
		"            langgraph-api:\n" +
		"                condition: service_healthy\n" +
		"        entrypoint: [\"sh\", \"/storage/executor_entrypoint.sh\"]\n" +
		"        environment:\n" +
		"            DATABASE_URI: " + postgresURI + "\n" +
		"            REDIS_URI: redis://langgraph-redis:6379\n" +
		"            EXECUTOR_GRPC_PORT: \"8188\"\n" +
		"            ENGINE_GRPC_ADDRESS: \"langgraph-orchestrator:50054\"\n" +
		"            LSD_GRPC_SERVER_ADDRESS: \"localhost:50050\"\n" +
		"            LANGGRAPH_HTTP: \"\"\n" +
		"        " + envFile + "\n" +
		"        pull_policy: build\n" +
		"        build:\n" +
		"            context: ." + contextsBlock(executorContexts, "                ") + "\n" +
		"            dockerfile_inline: |\n" +
		pyIndent(executorDockerfile, "                ") + "\n"
	return result, nil
}
