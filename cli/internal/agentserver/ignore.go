package agentserver

// Port of langgraph_cli/_ignore.py: which local files are left out of what
// is copied into an image, from the built-in exclusions and the project's
// ignore files.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// alwaysExclude are the directories that are never source, as ignore-file
// patterns.
var alwaysExclude = []string{
	"__pycache__/",
	".git/",
	".venv/",
	"venv/",
	"node_modules/",
	".tox/",
	".mypy_cache/",
}

// alwaysExcludeNames are the directory names alwaysExclude matches.
var alwaysExcludeNames = []string{
	"__pycache__", ".git", ".venv", "venv", "node_modules", ".tox", ".mypy_cache",
}

// pyIsSpace is str.isspace() for one character, which is what str.strip()
// takes off.
func pyIsSpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// pySplitLines is str.splitlines(): lines end at every line boundary Python
// knows, and a final boundary does not start an empty last line.
func pySplitLines(text string) []string {
	var lines []string
	runes := []rune(text)
	start := 0
	for i := 0; i < len(runes); i++ {
		switch runes[i] {
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, string(runes[start:i]))
			start = i + 1
		case '\r':
			lines = append(lines, string(runes[start:i]))
			if i+1 < len(runes) && runes[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(runes) {
		lines = append(lines, string(runes[start:]))
	}
	return lines
}

// negatedDockerignoreHints says which ignored directories still have to be
// walked, because a "!" pattern in .dockerignore may bring back something
// inside them. Paths are slash-separated and relative to the ignore file's
// directory.
type negatedDockerignoreHints struct {
	// exactDirs are the parents of the paths that are brought back by name.
	exactDirs []string
	// wildcardPrefixes are the literal directories in front of the first
	// wildcard of a "!" pattern that has one.
	wildcardPrefixes []string
	// recurseAll is set by a "!" pattern that starts with a wildcard: it may
	// match anywhere.
	recurseAll bool
}

// requiresDirWalk reports whether the ignored directory at path may hold
// something a "!" pattern brings back.
func (hints negatedDockerignoreHints) requiresDirWalk(path string) bool {
	if hints.recurseAll || slices.Contains(hints.exactDirs, path) {
		return true
	}
	return slices.ContainsFunc(hints.wildcardPrefixes, func(prefix string) bool {
		return path == prefix || strings.HasPrefix(prefix, path+"/") || strings.HasPrefix(path, prefix+"/")
	})
}

// buildIgnoreSpec is _build_ignore_spec: the built-in exclusions, then the
// patterns of the directory's .dockerignore, then, with includeGitignore,
// those of its .gitignore. Docker reads only the first of the two files, so
// a caller that wants what a build context holds leaves .gitignore out.
func buildIgnoreSpec(directory string, includeGitignore bool) (*gitWildMatchSpec, error) {
	lines := slices.Clone(alwaysExclude)
	ignoreFiles := []string{".dockerignore"}
	if includeGitignore {
		ignoreFiles = append(ignoreFiles, ".gitignore")
	}
	for _, name := range ignoreFiles {
		ignoreFile := filepath.Join(directory, name)
		if !isFile(ignoreFile) {
			continue
		}
		contents, err := os.ReadFile(ignoreFile)
		if err != nil {
			return nil, err
		}
		lines = append(lines, pySplitLines(string(contents))...)
	}
	return newGitWildMatchSpec(lines)
}

// isAlwaysExcluded reports whether path, slash-separated and relative, is
// one of the built-in excluded directories or inside one.
func isAlwaysExcluded(path string, isDir bool) bool {
	parts := strings.Split(path, "/")
	if !isDir {
		parts = parts[:len(parts)-1]
	}
	return slices.ContainsFunc(parts, func(part string) bool {
		return slices.Contains(alwaysExcludeNames, part)
	})
}

// buildDockerignoreNegationHints is _build_dockerignore_negation_hints. A
// "!" pattern that names a path needs only that path's parents walked
// ("!assets/keep.txt" needs assets/); one with a wildcard needs everything
// under the directories in front of the wildcard.
func buildDockerignoreNegationHints(directory string) (negatedDockerignoreHints, error) {
	var hints negatedDockerignoreHints
	ignoreFile := filepath.Join(directory, ".dockerignore")
	if !isFile(ignoreFile) {
		return hints, nil
	}
	contents, err := os.ReadFile(ignoreFile)
	if err != nil {
		return hints, err
	}
	for _, rawLine := range pySplitLines(string(contents)) {
		line := strings.TrimFunc(rawLine, pyIsSpace)
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, `\!`) {
			continue
		}
		if strings.HasPrefix(line, `\#`) {
			line = line[1:]
		}
		if !strings.HasPrefix(line, "!") {
			continue
		}

		pattern := strings.TrimLeft(line[1:], "/")
		for strings.HasPrefix(pattern, "./") {
			pattern = pattern[2:]
		}
		pattern = strings.TrimRight(pattern, "/")
		var parts []string
		for _, part := range strings.Split(pattern, "/") {
			if part != "" && part != "." {
				parts = append(parts, part)
			}
		}
		if len(parts) == 0 {
			hints.recurseAll = true
			continue
		}

		wildcard := slices.IndexFunc(parts, func(part string) bool { return strings.ContainsAny(part, "*?[") })
		if wildcard == 0 {
			hints.recurseAll = true
			continue
		}
		if wildcard > 0 {
			hints.wildcardPrefixes = append(hints.wildcardPrefixes, strings.Join(parts[:wildcard], "/"))
			continue
		}
		for i := 1; i < len(parts); i++ {
			hints.exactDirs = append(hints.exactDirs, strings.Join(parts[:i], "/"))
		}
	}
	return hints, nil
}
