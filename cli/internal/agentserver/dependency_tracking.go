package agentserver

// Port of langgraph_cli/dependency_tracking.py, which mirrors host-backend's
// host.models.dependency_tracking: a deploy reports the tracked packages a
// project depends on as `<name>:<version>` revision metadata.

import (
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// trackedPackages are the packages the host backend records. Keep in sync
// with host-backend/host/models/tracked_packages.py.
var trackedPackages = []string{"google-adk"}

const trackedMaxReadBytes = 5 * 1024 * 1024

var (
	trackedAlternation = func() string {
		quoted := make([]string, len(trackedPackages))
		for i, pkg := range trackedPackages {
			quoted[i] = regexp.QuoteMeta(pkg)
		}
		return strings.Join(quoted, "|")
	}()
	// Python's \s and \w, which match beyond ASCII in a str pattern.
	pySpace = `[\s\x1c-\x1f\x85\p{Z}]`
	pyWord  = `[\pL\pN_]`

	// The Python patterns begin with (?<![a-zA-Z0-9_-]); trackedMatches checks
	// that by hand, since RE2 has no lookbehind.
	trackedDepsRE = regexp.MustCompile(`^(` + trackedAlternation + `)(?:\[[^\]]*\])?` + pySpace +
		`*((?:(?:==|>=|<=|~=|!=|>|<)` + pySpace + `*(?:` + pyWord + `|[.*])+` + pySpace + `*,?` + pySpace + `*)+)`)
	trackedBareRE   = regexp.MustCompile(`^(` + trackedAlternation + `)(?:\[[^\]]*\])?` + pySpace + `*[,"'\n]`)
	trackedUVLockRE = regexp.MustCompile(`name` + pySpace + `*=` + pySpace + `*"(` + trackedAlternation + `)"` +
		pySpace + `*\n` + pySpace + `*version` + pySpace + `*=` + pySpace + `*"([^"]+)"`)
	trackedExtrasRE = regexp.MustCompile(`\[([a-zA-Z0-9_.\- ,\t]+)\]`)
)

func isPackageNameByte(b byte) bool {
	return b == '_' || b == '-' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// trackedMatches is re.finditer for a pattern that starts with the
// lookbehind: the groups of each match, left to right, without overlaps.
func trackedMatches(pattern *regexp.Regexp, content string) [][]string {
	var matches [][]string
	for i := 0; i < len(content); {
		if i > 0 && isPackageNameByte(content[i-1]) {
			i++
			continue
		}
		loc := pattern.FindStringSubmatchIndex(content[i:])
		if loc == nil {
			i++
			continue
		}
		groups := make([]string, len(loc)/2)
		for g := range groups {
			if loc[2*g] >= 0 {
				groups[g] = content[i+loc[2*g] : i+loc[2*g+1]]
			}
		}
		matches = append(matches, groups)
		i += loc[1]
	}
	return matches
}

func trackedAppearsInExtras(content, pkg string) bool {
	for _, match := range trackedExtrasRE.FindAllStringSubmatch(content, -1) {
		for _, token := range strings.Split(match[1], ",") {
			if pyStrip(token) == pkg {
				return true
			}
		}
	}
	return false
}

// pyStrip is str.strip().
func pyStrip(text string) string {
	return strings.TrimFunc(text, pyIsSpace)
}

// trackedReadText reads up to the size limit of a file; ok is false when it
// is not a readable file.
func trackedReadText(path string) (string, bool) {
	if !isFile(path) {
		return "", false
	}
	file, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, trackedMaxReadBytes))
	if err != nil {
		return "", false
	}
	return strings.ToValidUTF8(string(data), "�"), true
}

type trackedContent struct {
	text string
	ok   bool
}

func trackedVersionFor(pkg string, lock, pyproject, requirements trackedContent) (string, bool) {
	if lock.ok {
		for _, match := range trackedUVLockRE.FindAllStringSubmatch(lock.text, -1) {
			if match[1] == pkg {
				return match[2], true
			}
		}
	}
	for _, content := range []trackedContent{pyproject, requirements} {
		if !content.ok {
			continue
		}
		for _, match := range trackedMatches(trackedDepsRE, content.text) {
			if match[1] == pkg {
				return strings.TrimRight(pyStrip(match[2]), ","), true
			}
		}
		for _, match := range trackedMatches(trackedBareRE, content.text) {
			if match[1] == pkg {
				return "unknown", true
			}
		}
		if trackedAppearsInExtras(content.text, pkg) {
			return "unknown", true
		}
	}
	return "", false
}

// findTrackedPackages returns every tracked package the project's
// dependencies name, as `<name>:<version>`, in trackedPackages order. Per
// package the first hit wins: the version uv.lock resolved, then the
// specifier in pyproject.toml or requirements.txt, then "unknown" for a bare
// mention or one inside an extras bracket. A dependency path that leaves the
// project is not read.
func findTrackedPackages(configPath string, config *Object) []string {
	projectRoot := resolvePath(filepath.Dir(configPath))
	var depPaths []any
	if deps, ok := config.Value("dependencies").([]any); ok && len(deps) > 0 {
		depPaths = deps
	} else {
		depPaths = []any{"."}
	}

	found := map[string]string{}
	for _, entry := range depPaths {
		if len(found) == len(trackedPackages) {
			break
		}
		depPath, ok := entry.(string)
		if !ok {
			continue
		}
		base := resolvePath(pathlibJoin(projectRoot, depPath))
		if _, inside := relativeTo(base, projectRoot); !inside || !isDir(base) {
			continue
		}
		read := func(name string) trackedContent {
			text, ok := trackedReadText(filepath.Join(base, name))
			return trackedContent{text, ok}
		}
		lock, pyproject, requirements := read("uv.lock"), read("pyproject.toml"), read("requirements.txt")
		for _, pkg := range trackedPackages {
			if _, done := found[pkg]; done {
				continue
			}
			if version, ok := trackedVersionFor(pkg, lock, pyproject, requirements); ok {
				found[pkg] = version
			}
		}
	}
	var out []string
	for _, pkg := range trackedPackages {
		if version, ok := found[pkg]; ok {
			out = append(out, pkg+":"+version)
		}
	}
	return out
}
