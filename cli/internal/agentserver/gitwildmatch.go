package agentserver

// No langgraph_cli counterpart: the part of the pathspec package (1.1.1) the
// Python CLI reads ignore files with, PathSpec.from_lines("gitwildmatch",
// lines) and PathSpec.match_file. Each pattern is translated to the regular
// expression pathspec's GitIgnoreSpecPattern makes of it, rewritten where
// Go's regexp syntax differs from Python's.

import (
	"errors"
	"regexp"
	"strings"
)

const (
	// gitDirMark matches the slash that marks a path as a directory.
	gitDirMark = `(?P<ps_d>/)`
	// gitDirMarkOpt ends a pattern that matches a file, or a directory and
	// everything under it.
	gitDirMarkOpt = `(?:` + gitDirMark + `|$)`
)

// errGitRange is an unclosed "[" in a pattern. Git drops such a pattern.
var errGitRange = errors.New("invalid range notation")

// gitWildMatchPattern is one compiled line of an ignore file. include is
// false for a line that starts with "!".
type gitWildMatchPattern struct {
	regex   *regexp.Regexp
	include bool
}

// gitWildMatchSpec is a pathspec.PathSpec: the patterns of an ignore file,
// in order.
type gitWildMatchSpec struct {
	patterns []gitWildMatchPattern
}

// newGitWildMatchSpec is PathSpec.from_lines("gitwildmatch", lines). Blank
// lines and comments are left out. A pattern pathspec refuses is an error
// with pathspec's message.
func newGitWildMatchSpec(lines []string) (*gitWildMatchSpec, error) {
	spec := &gitWildMatchSpec{}
	for _, line := range lines {
		if line == "" {
			continue
		}
		expr, include, ok, err := gitWildMatchRegex(line)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		regex, err := regexp.Compile(expr)
		if err != nil {
			return nil, errors.New("Invalid git pattern: " + pyRepr(line))
		}
		spec.patterns = append(spec.patterns, gitWildMatchPattern{regex: regex, include: include})
	}
	return spec, nil
}

// matchFile is PathSpec.match_file: the last pattern that matches the path
// decides, and a path no pattern matches is not ignored. The path is
// slash-separated and relative to the ignore file's directory; a directory
// is given with a trailing slash so that directory-only patterns match it.
func (spec *gitWildMatchSpec) matchFile(file string) bool {
	if strings.HasPrefix(file, "/") {
		file = file[1:]
	} else if strings.HasPrefix(file, "./") {
		file = file[2:]
	}
	for i := len(spec.patterns) - 1; i >= 0; i-- {
		if spec.patterns[i].regex.MatchString(file) {
			return spec.patterns[i].include
		}
	}
	return false
}

// gitWildMatchRegex is GitIgnoreSpecPattern.pattern_to_regex: the regular
// expression for one line, and whether a match ignores the path (true) or
// brings it back (false). ok is false for a line that matches nothing: a
// blank, a comment, a lone "/", or a pattern with an unclosed "[".
func gitWildMatchRegex(pattern string) (expr string, include, ok bool, err error) {
	original := pattern
	// An escaped trailing space is part of the pattern.
	if !strings.HasSuffix(pattern, `\ `) {
		pattern = strings.TrimRightFunc(pattern, pyIsSpace)
	}
	if pattern == "" || pattern[0] == '#' || pattern == "/" {
		return "", false, false, nil
	}
	include = true
	if pattern[0] == '!' {
		include = false
		pattern = pattern[1:]
	}
	invalid := errors.New("Invalid git pattern: " + pyRepr(original))

	segments := strings.Split(pattern, "/")
	isDirPattern := segments[len(segments)-1] == ""
	segments, override := gitNormalizeSegments(isDirPattern, segments)
	if override != "" {
		return override, include, true, nil
	}
	if len(segments) == 0 {
		return "", false, false, invalid
	}
	expr, err = gitTranslateSegments(isDirPattern, segments)
	if errors.Is(err, errGitRange) {
		return "", false, false, nil
	}
	if err != nil {
		return "", false, false, invalid
	}
	return expr, include, true, nil
}

// gitNormalizeSegments puts a pattern's segments in one shape: anchored at
// the root, a pattern of one name matching at any depth ("**" in front), and
// a trailing slash turned into "**". The patterns that match everything, or
// every directory, are returned as a regular expression instead. No segments
// and no expression means the pattern is empty.
func gitNormalizeSegments(isDirPattern bool, segments []string) ([]string, string) {
	switch {
	case segments[0] == "":
		// A leading slash anchors the pattern at the root.
		segments = segments[1:]
	case len(segments) == 1 || (len(segments) == 2 && segments[1] == ""):
		if segments[0] != "**" {
			segments = append([]string{"**"}, segments...)
		}
	}
	if len(segments) == 0 {
		return nil, ""
	}
	if segments[len(segments)-1] == "" {
		segments[len(segments)-1] = "**"
	}
	collapsed := segments[:1]
	for _, segment := range segments[1:] {
		if segment == "**" && collapsed[len(collapsed)-1] == "**" {
			continue
		}
		collapsed = append(collapsed, segment)
	}
	segments = collapsed

	switch {
	case len(segments) == 1 && segments[0] == "**":
		if isDirPattern {
			return nil, gitDirMark
		}
		return nil, "."
	case len(segments) == 2 && segments[0] == "**" && segments[1] == "*":
		return nil, "."
	case len(segments) == 3 && segments[0] == "**" && segments[1] == "*" && segments[2] == "**":
		if isDirPattern {
			return nil, gitDirMark
		}
		return nil, "/"
	}
	return segments, ""
}

// gitTranslateSegments joins the regular expressions of normalized segments.
func gitTranslateSegments(isDirPattern bool, segments []string) (string, error) {
	var out strings.Builder
	needSlash := false
	end := len(segments) - 1
	for i, segment := range segments {
		if segment == "**" {
			switch {
			case i == 0:
				out.WriteString(`^(?:.+/)?`)
			case i < end:
				out.WriteString(`(?:/.+)?`)
				needSlash = true
			case isDirPattern:
				out.WriteString(gitDirMark)
			default:
				out.WriteString("/")
			}
			continue
		}
		if i == 0 {
			out.WriteString("^")
		}
		if needSlash {
			out.WriteString("/")
		}
		if segment == "*" {
			out.WriteString(`[^/]+`)
		} else {
			glob, err := gitTranslateSegmentGlob(segment)
			if err != nil {
				return "", err
			}
			out.WriteString(glob)
		}
		if i == end {
			out.WriteString(gitDirMarkOpt)
		}
		needSlash = true
	}
	return out.String(), nil
}

// gitTranslateSegmentGlob translates the wildcards of one path segment: "*",
// "?", "[...]" and backslash escapes. An unclosed "[" is errGitRange.
func gitTranslateSegmentGlob(segment string) (string, error) {
	pattern := []rune(segment)
	var out strings.Builder
	escape := false
	for i := 0; i < len(pattern); {
		char := pattern[i]
		i++
		switch {
		case escape:
			escape = false
			out.WriteString(regexp.QuoteMeta(string(char)))
		case char == '\\':
			escape = true
		case char == '*':
			out.WriteString(`[^/]*`)
		case char == '?':
			out.WriteString(`[^/]`)
		case char == '[':
			// The expression ends at the first "]" that is not its first
			// character: "[]a]" and "[!]a]" hold a "]".
			j := i
			if j < len(pattern) && (pattern[j] == '!' || pattern[j] == '^') {
				j++
			}
			if j < len(pattern) && pattern[j] == ']' {
				j++
			}
			for j < len(pattern) && pattern[j] != ']' {
				j++
			}
			if j >= len(pattern) {
				return "", errGitRange
			}
			out.WriteString("[")
			if pattern[i] == '!' || pattern[i] == '^' {
				out.WriteString("^")
				i++
			}
			// Inside the brackets a backslash is a character like any other.
			body := strings.ReplaceAll(string(pattern[i:j]), `\`, `\\`)
			out.WriteString(re2ClassBody(body))
			out.WriteString("]")
			i = j + 1
		default:
			out.WriteString(regexp.QuoteMeta(string(char)))
		}
	}
	if escape {
		return "", errors.New("escape character with nothing to escape")
	}
	return out.String(), nil
}

// re2ClassBody rewrites what is between the brackets of a Python character
// class for Go's regexp: a "[" is one more character to Python, and the start
// of a named class such as "[:alpha:]" to Go, so it is escaped.
func re2ClassBody(body string) string {
	var out strings.Builder
	runes := []rune(body)
	for i := 0; i < len(runes); i++ {
		switch {
		case runes[i] == '\\' && i+1 < len(runes):
			out.WriteRune(runes[i])
			i++
			out.WriteRune(runes[i])
		case runes[i] == '[':
			out.WriteString(`\[`)
		default:
			out.WriteRune(runes[i])
		}
	}
	return out.String()
}
