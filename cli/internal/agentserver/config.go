package agentserver

// Port of langgraph_cli/config.py: reading and validating langgraph.json.
// Every message is the Python CLI's, character for character, because the
// golden tests compare the two.

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const (
	// DefaultConfig is the file every command reads when --config is not given.
	DefaultConfig = "langgraph.json"
	// DefaultPort is the port `up` and `dev`-style commands publish by default.
	DefaultPort = 8123

	minNodeVersion       = "20"
	defaultNodeVersion   = "20"
	minPythonVersion     = "3.11"
	defaultPythonVersion = "3.11"
	defaultImageDistro   = "debian"
)

// distros are the values image_distro accepts, schemas.py's Distros.
var distros = []string{"debian", "wolfi", "bookworm"}

// buildTools are the packaging tools keep_pkg_tools can name.
var buildTools = []string{"pip", "setuptools", "wheel"}

// UsageError is click.UsageError: the command was given something it cannot
// use. The Python CLI exits 2 on one outside `validate`.
type UsageError struct {
	Msg string
}

func (e *UsageError) Error() string { return e.Msg }

func usageErrorf(format string, args ...any) error {
	return &UsageError{Msg: fmt.Sprintf(format, args...)}
}

var (
	gitHTTPAuthorityPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)git\+https?://([^/\s"']+)`),
		regexp.MustCompile(`(?i)\bgit\s*=\s*["']https?://([^/\s"']+)`),
	}
	apiVersionPattern      = regexp.MustCompile(`^(\d+)(?:\.(\d+))?(?:\.(\d+))?(?:(?:\.|)(?:[A-Za-z][0-9A-Za-z]*))?$`)
	apiVersionRangePattern = regexp.MustCompile(`^(~=|>~=)\s*(.+)$`)
)

// hasGitHTTPURLUserinfo reports whether a Git HTTP URL in the text carries
// userinfo ("user:token@host").
func hasGitHTTPURLUserinfo(text string) bool {
	for _, pattern := range gitHTTPAuthorityPatterns {
		for _, match := range pattern.FindAllStringSubmatch(text, -1) {
			if strings.Contains(match[1], "@") {
				return true
			}
		}
	}
	return false
}

// validateGitHTTPURLUserinfo refuses Git HTTP URLs with credentials in them,
// without repeating the values. source, when set, is the file they are in.
func validateGitHTTPURLUserinfo(values []string, source string) error {
	if !slices.ContainsFunc(values, hasGitHTTPURLUserinfo) {
		return nil
	}
	message := "Git dependency URLs must not contain credentials or other URL " +
		"userinfo because generated Dockerfiles and image layers can retain " +
		"them. Use a credential-free Git URL and provide short-lived " +
		"credentials through your build environment's secret-backed Git " +
		"credential helper."
	if source != "" {
		message += " Found in: " + source
	}
	return &UsageError{Msg: message}
}

// parsePyInt is int(text): surrounding whitespace, a sign, and underscores
// between digits are all accepted. A value too large for an int saturates.
func parsePyInt(text string) (int, bool) {
	text = strings.TrimSpace(text)
	digits := strings.TrimLeft(text, "+-")
	if len(text)-len(digits) > 1 || digits == "" {
		return 0, false
	}
	for i, r := range digits {
		switch {
		case r >= '0' && r <= '9':
		case r == '_' && i > 0 && i < len(digits)-1 && digits[i-1] != '_':
		default:
			return 0, false
		}
	}
	negative := strings.HasPrefix(text, "-")
	value, err := strconv.Atoi(strings.ReplaceAll(digits, "_", ""))
	if err != nil {
		value = math.MaxInt
	}
	if negative {
		value = -value
	}
	return value, true
}

// parseNodeVersion reads a Node.js version, which is a major version alone.
func parseNodeVersion(version any) (int, error) {
	if text, ok := version.(string); ok && !strings.Contains(text, ".") {
		if major, ok := parsePyInt(text); ok {
			return major, nil
		}
	}
	return 0, usageErrorf("Invalid Node.js version format: %s. Use major version only (e.g., '20').", pyStr(version))
}

// parseVersion reads "major.minor", ignoring anything after a "-".
func parseVersion(version string) ([2]int, error) {
	core, _, _ := strings.Cut(version, "-")
	parts := strings.Split(core, ".")
	if len(parts) == 2 {
		major, okMajor := parsePyInt(parts[0])
		minor, okMinor := parsePyInt(parts[1])
		if okMajor && okMinor {
			return [2]int{major, minor}, nil
		}
	}
	return [2]int{}, usageErrorf("Invalid version format: %s", version)
}

// pySplitExt is os.path.splitext(path)[1]: the last component's extension,
// where dots that lead the name do not start one.
func pySplitExt(path string) string {
	name := path[strings.LastIndex(path, "/")+1:]
	trimmed := strings.TrimLeft(name, ".")
	dot := strings.LastIndex(trimmed, ".")
	if dot < 0 {
		return ""
	}
	return trimmed[dot:]
}

var nodeGraphExtensions = []string{".ts", ".mts", ".cts", ".js", ".mjs", ".cjs"}

// isNodeGraph reports whether a graph spec, "./file.ts:name" or an object
// with that under "path", names a JavaScript or TypeScript file.
func isNodeGraph(spec any) bool {
	if object, ok := spec.(*Object); ok {
		spec = object.Value("path")
	}
	text, ok := spec.(string)
	if !ok {
		return false
	}
	file, _, _ := strings.Cut(text, ":")
	return slices.Contains(nodeGraphExtensions, pySplitExt(file))
}

// sourceKind is source.kind when source is an object and kind a string.
func sourceKind(config *Object) string {
	source, ok := config.Value("source").(*Object)
	if !ok {
		return ""
	}
	kind, _ := source.Value("kind").(string)
	return kind
}

// configDefault is config.get(key, fallback).
func configDefault(config *Object, key string, fallback any) any {
	if value, ok := config.Get(key); ok {
		return value
	}
	return fallback
}

// apiVersionIsValid reports whether api_version, with any "~=" or ">~="
// range operator taken off, is major, major.minor or major.minor.patch.
func apiVersionIsValid(apiVersion any) bool {
	text, ok := apiVersion.(string)
	if !ok {
		return false
	}
	if match := apiVersionRangePattern.FindStringSubmatch(text); match != nil {
		text = strings.TrimSpace(match[2])
	}
	core, _, _ := strings.Cut(text, "-")
	return apiVersionPattern.MatchString(core)
}

// isPyDigits is str.isdigit().
func isPyDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// ValidateConfig is validate_config: it checks a langgraph.json and returns
// it with the defaults filled in, its keys in a fixed order. sourcePath, when
// set, is the file the config came from, named in errors about its contents.
func ValidateConfig(raw *Object, sourcePath string) (*Object, error) {
	graphs, ok := configDefault(raw, "graphs", NewObject()).(*Object)
	if !ok {
		return nil, usageErrorf("`graphs` must be an object, got %s.", pyTypeName(raw.Value("graphs")))
	}
	someNode, somePython := false, false
	for _, name := range graphs.Keys() {
		if isNodeGraph(graphs.Value(name)) {
			someNode = true
		} else {
			somePython = true
		}
	}

	var nodeDefault, pythonDefault any
	if someNode {
		nodeDefault = defaultNodeVersion
	}
	if somePython {
		pythonDefault = defaultPythonVersion
	}
	internalDockerTag := raw.Value("_INTERNAL_docker_tag")
	apiVersion := raw.Value("api_version")
	if pyTruthy(internalDockerTag) && pyTruthy(apiVersion) {
		return nil, usageErrorf("Cannot specify both _INTERNAL_docker_tag and api_version.")
	}
	if pyTruthy(apiVersion) && !apiVersionIsValid(apiVersion) {
		return nil, usageErrorf("Invalid version format: %s.\n\n"+
			"Pin to a minor version, e.g.:\n"+
			`  "api_version": "0.8"`, pyStr(apiVersion))
	}

	config := NewObject()
	config.Set("node_version", configDefault(raw, "node_version", nodeDefault))
	config.Set("python_version", configDefault(raw, "python_version", pythonDefault))
	config.Set("pip_config_file", raw.Value("pip_config_file"))
	config.Set("pip_installer", configDefault(raw, "pip_installer", "auto"))
	config.Set("source", raw.Value("source"))
	config.Set("base_image", raw.Value("base_image"))
	config.Set("image_distro", configDefault(raw, "image_distro", defaultImageDistro))
	config.Set("dependencies", configDefault(raw, "dependencies", []any{}))
	config.Set("dockerfile_lines", configDefault(raw, "dockerfile_lines", []any{}))
	config.Set("graphs", graphs)
	config.Set("env", configDefault(raw, "env", NewObject()))
	for _, key := range []string{"store", "auth", "encryption", "priority", "http", "webhooks", "checkpointer", "ui", "ui_config", "keep_pkg_tools"} {
		config.Set(key, raw.Value(key))
	}
	if pyTruthy(internalDockerTag) {
		config.Set("_INTERNAL_docker_tag", internalDockerTag)
	}
	if pyTruthy(apiVersion) {
		config.Set("api_version", apiVersion)
	}

	if nodeVersion := config.Value("node_version"); pyTruthy(nodeVersion) {
		major, err := parseNodeVersion(nodeVersion)
		if err != nil {
			return nil, err
		}
		if minMajor, _ := parseNodeVersion(minNodeVersion); major < minMajor {
			return nil, usageErrorf("Node.js version %s is not supported. "+
				"Minimum required version is %s.\n\n"+
				"Set node_version to %s or higher:\n"+
				`  "node_version": "%s"`, pyStr(nodeVersion), minNodeVersion, minNodeVersion, minNodeVersion)
		}
	}

	if installer := config.Value("pip_installer"); pyTruthy(installer) {
		if text, ok := installer.(string); !ok || !slices.Contains([]string{"auto", "pip", "uv"}, text) {
			return nil, usageErrorf("Invalid pip_installer: '%s'. "+
				"Consider using uv-based source management instead:\n\n"+
				`  "source": {"kind": "uv", "root": ".."}`, pyStr(installer))
		}
	}

	dependencies, ok := config.Value("dependencies").([]any)
	if !ok {
		return nil, usageErrorf("`dependencies` must be a list, got %s.", pyTypeName(config.Value("dependencies")))
	}
	if _, ok := config.Value("dockerfile_lines").([]any); !ok {
		return nil, usageErrorf("`dockerfile_lines` must be a list, got %s.", pyTypeName(config.Value("dockerfile_lines")))
	}
	var dependencyStrings []string
	for _, dependency := range dependencies {
		if text, ok := dependency.(string); ok {
			dependencyStrings = append(dependencyStrings, text)
		}
	}
	if err := validateGitHTTPURLUserinfo(dependencyStrings, sourcePath); err != nil {
		return nil, err
	}

	source := config.Value("source")
	sourceObject, sourceIsObject := source.(*Object)
	kind := sourceKind(config)
	if source != nil && !sourceIsObject {
		return nil, usageErrorf("`source` must be an object, e.g.:\n" +
			`  "source": {"kind": "uv", "root": ".."}`)
	}
	if source != nil && kind != "uv" {
		return nil, usageErrorf("Invalid source.kind. The only supported value is 'uv':\n" +
			`  "source": {"kind": "uv", "root": ".."}`)
	}

	if pythonVersion := config.Value("python_version"); pyTruthy(pythonVersion) {
		version, _ := pythonVersion.(string)
		core, _, _ := strings.Cut(version, "-")
		parts := strings.Split(core, ".")
		if version == "" || strings.Count(version, ".") != 1 || slices.ContainsFunc(parts, func(part string) bool { return !isPyDigits(part) }) {
			fix := minPythonVersion
			if version != "" && len(parts) >= 2 {
				fix = parts[0] + "." + parts[1]
			}
			return nil, usageErrorf("Invalid Python version format: %s. "+
				"Use 'major.minor' format — patch version cannot be specified.\n\n"+
				`  "python_version": "%s"`, pyStr(pythonVersion), fix)
		}
		parsed, err := parseVersion(version)
		if err != nil {
			return nil, err
		}
		if minimum, _ := parseVersion(minPythonVersion); slices.Compare(parsed[:], minimum[:]) < 0 {
			return nil, usageErrorf("Python version %s is not supported. "+
				"Minimum required version is %s.\n\n"+
				`  "python_version": "%s"`, version, minPythonVersion, minPythonVersion)
		}
		if strings.Contains(version, "bullseye") {
			return nil, usageErrorf("Bullseye images were deprecated in version 0.4.13. " +
				"Please use 'bookworm' or 'debian' instead.")
		}
		if kind != "uv" && len(dependencies) == 0 {
			return nil, usageErrorf("No dependencies found in config. " +
				"Consider using uv-based source management:\n\n" +
				`  "source": {"kind": "uv", "root": ".."}`)
		}
	}

	if graphs.Len() == 0 {
		return nil, usageErrorf("No graphs found in config. Add at least one graph, e.g.:\n" +
			"  \"graphs\": {\n" +
			"    \"agent\": \"./my_agent/graph.py:graph\"\n" +
			"  }")
	}

	if distro := config.Value("image_distro"); pyTruthy(distro) {
		if distro == "bullseye" {
			return nil, usageErrorf("Bullseye images were deprecated in version 0.4.13. " +
				"Please use 'bookworm' or 'debian' instead.")
		}
		if text, ok := distro.(string); !ok || !slices.Contains(distros, text) {
			quoted := make([]string, len(distros))
			for i, name := range distros {
				quoted[i] = pyRepr(name)
			}
			return nil, usageErrorf("Invalid image_distro: '%s'. "+
				"Must be one of: %s.\n\n"+
				`  "image_distro": "wolfi"  (recommended)`, pyStr(distro), strings.Join(quoted, ", "))
		}
	}

	if kind == "uv" {
		var problems []string
		if !pyTruthy(config.Value("python_version")) {
			problems = append(problems, "source.kind 'uv' requires `python_version` — "+
				"it is a Python-only deployment mode. "+
				"Node.js-only graphs are not supported.")
		}
		if len(dependencies) > 0 {
			problems = append(problems, "Remove `dependencies` from your config. With "+
				"`source.kind = \"uv\"`, all dependencies "+
				"are read from your pyproject.toml and uv.lock instead.")
		}
		root := configDefault(sourceObject, "root", ".")
		if text, ok := root.(string); !ok {
			problems = append(problems, fmt.Sprintf("`source.root` must be a string, got %s.", pyTypeName(root)))
		} else if strings.TrimSpace(text) == "" {
			problems = append(problems, "`source.root` must be a non-empty string. Use `\".\"`.")
		}
		if pkg := sourceObject.Value("package"); pkg != nil {
			if text, ok := pkg.(string); !ok || strings.TrimSpace(text) == "" {
				problems = append(problems, "`source.package` must be a non-empty string.")
			}
		}
		if len(problems) > 0 {
			return nil, usageErrorf("source.kind 'uv' requires a different "+
				"config shape than dependency-based installs:\n  - %s", strings.Join(problems, "\n  - "))
		}
	}

	if pyTruthy(raw.Value("project_root")) || pyTruthy(raw.Value("package")) {
		return nil, usageErrorf("Top-level `project_root` and `package` are no longer supported. " +
			"Use `source.root` and `source.package` instead.")
	}

	for _, check := range []struct{ section, key string }{
		{"auth", "path"}, {"encryption", "path"}, {"priority", "path"}, {"http", "app"},
	} {
		section, _ := config.Value(check.section).(*Object)
		value, ok := section.Get(check.key)
		if !ok {
			continue
		}
		text, isString := value.(string)
		if !isString || !strings.Contains(text, ":") {
			return nil, fmt.Errorf("Invalid %s.%s format: '%s'. "+
				"Must be in format './path/to/file.py:attribute_name'", check.section, check.key, pyStr(value))
		}
		if check.section == "priority" && isNodeGraph(text) {
			return nil, fmt.Errorf("JavaScript priority callbacks are not supported: "+
				"'%s'. Use a Python file or module instead.", text)
		}
	}

	if keep := config.Value("keep_pkg_tools"); pyTruthy(keep) {
		switch keep := keep.(type) {
		case []any:
			for _, tool := range keep {
				if text, ok := tool.(string); !ok || !slices.Contains(buildTools, text) {
					return nil, fmt.Errorf("Invalid keep_pkg_tools: '%s'. "+
						"Must be one of 'pip', 'setuptools', 'wheel'.", pyStr(tool))
				}
			}
		case bool:
		default:
			return nil, fmt.Errorf("Invalid keep_pkg_tools: '%s'. "+
				"Must be bool or list[str] (with values"+
				" 'pip', 'setuptools', and/or 'wheel').", pyStr(keep))
		}
	}
	return config, nil
}

// knownConfigKeys are the top-level keys ValidateConfig reads, the legacy
// ones it refuses included.
var knownConfigKeys = []string{
	"python_version", "node_version", "api_version", "base_image",
	"image_distro", "pip_config_file", "pip_installer", "source",
	"dependencies", "dockerfile_lines", "graphs", "env", "store", "auth",
	"encryption", "priority", "http", "webhooks", "checkpointer", "ui",
	"ui_config", "keep_pkg_tools",
	"_INTERNAL_docker_tag", "project_root", "package",
}

// UnknownKeyWarnings is get_unknown_keys: one warning for each top-level key
// ValidateConfig does not read, with the key it was probably meant to be.
func UnknownKeyWarnings(raw *Object) []string {
	var unknown []string
	for _, key := range raw.Keys() {
		if !slices.Contains(knownConfigKeys, key) {
			unknown = append(unknown, key)
		}
	}
	slices.Sort(unknown)
	warnings := make([]string, 0, len(unknown))
	for _, key := range unknown {
		if close := closestMatch(key, knownConfigKeys); close != "" {
			warnings = append(warnings, fmt.Sprintf("Unknown key '%s' — did you mean '%s'?", key, close))
		} else {
			warnings = append(warnings, fmt.Sprintf("Unknown key '%s' is not a recognized config field.", key))
		}
	}
	return warnings
}

// ReadConfigFile reads a langgraph.json as written, before any validation. A
// file that is not JSON fails with a *JSONError.
func ReadConfigFile(path string) (*Object, error) {
	value, err := readJSONFile(path)
	if err != nil {
		return nil, err
	}
	object, ok := value.(*Object)
	if !ok {
		return nil, usageErrorf("%s must hold a JSON object, got %s.", path, pyTypeName(value))
	}
	return object, nil
}

func readJSONFile(path string) (any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseJSON(string(data))
}

// resolvePath is pathlib's Path.resolve(): absolute, with symlinks followed
// as far as the path exists.
func resolvePath(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		return resolved
	}
	// The tail does not exist: resolve the part that does.
	parent, name := filepath.Split(absolute)
	parent = filepath.Clean(parent)
	if parent == absolute {
		return absolute
	}
	return filepath.Join(resolvePath(parent), name)
}

// ValidateConfigFile is validate_config_file: it reads and validates a
// langgraph.json, and checks that a package.json beside a JavaScript project
// asks for a Node.js version the platform runs.
func ValidateConfigFile(path string) (*Object, error) {
	raw, err := ReadConfigFile(path)
	if err != nil {
		return nil, err
	}
	validated, err := ValidateConfig(raw, resolvePath(path))
	if err != nil {
		return nil, err
	}
	if !pyTruthy(validated.Value("node_version")) {
		return validated, nil
	}
	packageJSONPath := filepath.Join(filepath.Dir(path), "package.json")
	if info, err := os.Stat(packageJSONPath); err != nil || !info.Mode().IsRegular() {
		return validated, nil
	}
	packageJSON, err := readJSONFile(packageJSONPath)
	if _, invalid := errors.AsType[*JSONError](err); invalid {
		return nil, usageErrorf("Invalid package.json found in langgraph "+
			"config directory %s: file is not valid JSON", packageJSONPath)
	}
	if err != nil {
		return nil, err
	}
	manifest, _ := packageJSON.(*Object)
	engines, ok := manifest.Value("engines").(*Object)
	if !ok || engines.Len() == 0 {
		return validated, nil
	}
	if slices.ContainsFunc(engines.Keys(), func(engine string) bool { return engine != "node" }) {
		quoted := make([]string, engines.Len())
		for i, engine := range engines.Keys() {
			quoted[i] = pyRepr(engine)
		}
		return nil, usageErrorf("Only 'node' engine is supported in package.json engines."+
			" Got engines: [%s]", strings.Join(quoted, ", "))
	}
	nodeVersion := engines.Value("node")
	major, err := parseNodeVersion(nodeVersion)
	if err != nil {
		return nil, err
	}
	if minMajor, _ := parseNodeVersion(minNodeVersion); major < minMajor {
		return nil, usageErrorf("Node.js version in package.json engines must be >= %s "+
			"(major version only), got '%s'. Minor/patch versions "+
			"(like '20.x.y') are not supported to prevent deployment issues "+
			"when new Node.js versions are released.", minNodeVersion, pyStr(nodeVersion))
	}
	return validated, nil
}
