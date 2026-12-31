// Package envfile reads a project's .env file. It is a port of the dotenvy
// 0.15.7 parser (iter.rs and parse.rs), so a project .env means the same
// thing to every command that reads one. It only reads: this CLI never saves
// a credential to a .env.
package envfile

import (
	"os"
	"strings"
	"unicode"
)

// ParseFile parses a .env file into KEY=VALUE pairs with standard dotenv
// semantics (quotes, `export`, full-line and inline `#` comments, escapes, and
// `$VAR` substitution). A missing or unreadable file yields an empty map;
// malformed lines are skipped.
func ParseFile(path string) map[string]string {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}
	}
	return Parse(string(data), os.LookupEnv)
}

// ParseFileWithoutProcessEnv parses a .env file like ParseFile, except `$VAR`
// and `${VAR}` substitutions read only earlier keys in the file and never the
// process environment.
func ParseFileWithoutProcessEnv(path string) map[string]string {
	values, _, _ := ParseProjectFile(path)
	return values
}

// ParseProjectFile also reports which values depend on missing substitutions,
// including through earlier assignments. An explicit empty value is resolved.
func ParseProjectFile(path string) (values map[string]string, unresolved, defaulted map[string]bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}, nil, nil
	}
	unresolved, defaulted = map[string]bool{}, map[string]bool{}
	values = parse(string(data), nil, unresolved, defaulted)
	return values, unresolved, defaulted
}

// Parse parses the text of a .env file. processEnv is consulted first when a
// value substitutes `$VAR`.
func Parse(data string, processEnv func(string) (string, bool)) map[string]string {
	return parse(data, processEnv, nil, nil)
}

func parse(data string, processEnv func(string) (string, bool), unresolved, defaulted map[string]bool) map[string]string {
	out := map[string]string{}
	missing, usedDefault := false, false
	lookup := func(expression string) string {
		name, fallback, hasDefault := strings.Cut(expression, ":-")
		if processEnv != nil {
			if value, ok := processEnv(name); ok {
				return value
			}
		}
		if value, ok := out[name]; ok {
			missing = missing || unresolved[name]
			usedDefault = usedDefault || defaulted[name]
			return value
		}
		if name != "" && !hasDefault {
			missing = true
		}
		usedDefault = usedDefault || hasDefault
		return fallback
	}
	for _, line := range quotedLines(data) {
		missing, usedDefault = false, false
		key, value, ok := parseEnvLine(line, lookup)
		if ok {
			out[key] = value
			if unresolved != nil {
				unresolved[key] = missing
				if usedDefault {
					defaulted[key] = true
				} else {
					delete(defaulted, key)
				}
			}
		}
	}
	return out
}

type envParseState int

const (
	envComplete envParseState = iota
	envEscape
	envStrongOpen
	envStrongOpenEscape
	envWeakOpen
	envWeakOpenEscape
	envComment
	envWhiteSpace
)

// quotedLines splits data into logical lines: a quoted value may span several
// physical lines. A logical line still open at the end of the file is dropped,
// as dotenvy reports it as an error.
func quotedLines(data string) []string {
	var lines []string
	rest := strings.TrimPrefix(data, "\ufeff")
	for rest != "" {
		var buf strings.Builder
		state := envComplete
		var retry string
		done := false
		for !done {
			if rest == "" {
				if retry == "" {
					return lines
				}
				rest = retry
				break
			}
			physical := rest
			// Keep the original line ending inside quoted secrets. Only trim
			// the terminator once the entire assignment is complete.
			if i := strings.IndexAny(rest, "\r\n"); i >= 0 {
				if strings.HasPrefix(rest[i:], "\r\n") {
					i++
				}
				physical, rest = rest[:i+1], rest[i+1:]
			} else {
				rest = ""
			}
			bufPos := buf.Len()
			buf.WriteString(physical)
			if strings.HasPrefix(strings.TrimLeftFunc(buf.String(), unicode.IsSpace), "#") {
				lines = append(lines, "")
				done = true
				break
			}
			pos, next := evalEnvEndState(state, physical)
			// Recover an unmatched quote in an unquoted word without
			// splitting valid multiline fragments such as prefix"a\nb".
			if bufPos == 0 && (next == envStrongOpen || next == envWeakOpen) {
				_, value, _ := strings.Cut(physical, "=")
				value = strings.TrimSpace(value)
				if !strings.HasPrefix(value, "'") && !strings.HasPrefix(value, `"`) {
					retry = rest
				}
			}
			// In an ambiguous prefixed fragment, an apostrophe in another
			// assignment or comment belongs to that statement, not this one.
			if retry != "" && bufPos > 0 && state == envStrongOpen && next != envStrongOpen && independentStatement(physical) {
				rest = retry
				break
			}
			state = next
			var candidate string
			switch state {
			case envComplete, envWhiteSpace:
				candidate = strings.TrimRight(buf.String(), "\r\n")
			case envComment:
				candidate = buf.String()[:bufPos+pos]
			default:
				continue
			}
			done = true
			if retry != "" {
				// Only consume subsequent lines if the complete fragment parses.
				if _, _, ok := parseEnvLine(candidate, func(string) string { return "" }); !ok {
					rest = retry
					continue
				}
			}
			lines = append(lines, candidate)
		}
	}
	return lines
}

func independentStatement(line string) bool {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "#") {
		return true
	}
	_, _, ok := splitAssignment(line)
	return ok
}

func evalEnvEndState(prev envParseState, buf string) (int, envParseState) {
	state := prev
	pos := 0
	for i, c := range buf {
		pos = i
		switch state {
		case envWhiteSpace:
			switch c {
			case '#':
				return pos, envComment
			case '\\':
				state = envEscape
			case '"':
				state = envWeakOpen
			case '\'':
				state = envStrongOpen
			default:
				state = envComplete
			}
		case envEscape:
			state = envComplete
		case envComplete:
			switch {
			case unicode.IsSpace(c) && c != '\n' && c != '\r':
				state = envWhiteSpace
			case c == '\\':
				state = envEscape
			case c == '"':
				state = envWeakOpen
			case c == '\'':
				state = envStrongOpen
			}
		case envWeakOpen:
			switch c {
			case '\\':
				state = envWeakOpenEscape
			case '"':
				state = envComplete
			}
		case envWeakOpenEscape:
			state = envWeakOpen
		case envStrongOpen:
			switch c {
			case '\\':
				state = envStrongOpenEscape
			case '\'':
				state = envComplete
			}
		case envStrongOpenEscape:
			state = envStrongOpen
		}
	}
	return pos, state
}

func splitAssignment(original string) (string, string, bool) {
	line := strings.TrimRightFunc(original, unicode.IsSpace)
	line = strings.TrimLeftFunc(line, unicode.IsSpace)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}

	key, line, ok := parseEnvKey(line)
	if !ok {
		return "", "", false
	}
	line = strings.TrimLeftFunc(line, unicode.IsSpace)

	// `export` is an optional prefix, or a key itself.
	if key == "export" && !strings.HasPrefix(line, "=") {
		key, line, ok = parseEnvKey(line)
		if !ok {
			return "", "", false
		}
		line = strings.TrimLeftFunc(line, unicode.IsSpace)
	}
	if !strings.HasPrefix(line, "=") {
		return "", "", false
	}
	return key, strings.TrimLeftFunc(line[1:], unicode.IsSpace), true
}

func parseEnvLine(original string, lookup func(string) string) (string, string, bool) {
	key, line, ok := splitAssignment(original)
	if !ok {
		return "", "", false
	}

	if line == "" || strings.HasPrefix(line, "#") {
		return key, "", true
	}
	value, ok := parseEnvValue(line, lookup)
	if !ok {
		return "", "", false
	}
	return key, value, true
}

func parseEnvKey(line string) (key, rest string, ok bool) {
	if strings.HasPrefix(line, "'") {
		name, suffix, closed := strings.Cut(line[1:], "'")
		if !closed || name == "" {
			return "", line, false
		}
		for i := range len(name) {
			if !(isASCIILetter(name[i]) || isASCIIDigit(name[i]) || name[i] == '_' || name[i] == '.') {
				return "", line, false
			}
		}
		return name, suffix, true
	}
	if line == "" || !(isASCIILetter(line[0]) || line[0] == '_') {
		return "", line, false
	}
	end := len(line)
	for i := 0; i < len(line); i++ {
		b := line[i]
		if !(isASCIILetter(b) || isASCIIDigit(b) || b == '_' || b == '.') {
			end = i
			break
		}
	}
	return line[:end], line[end:], true
}

type envSubstitution int

const (
	envSubNone envSubstitution = iota
	envSubBlock
	envSubEscapedBlock
)

func parseEnvValue(input string, lookup func(string) string) (string, bool) {
	strongQuote, weakQuote, escaped, expectingEnd := false, false, false, false
	var output, name strings.Builder
	mode := envSubNone

	apply := func() {
		output.WriteString(lookup(name.String()))
		name.Reset()
	}

loop:
	for _, c := range input {
		switch mode {
		case envSubEscapedBlock:
			if c == '}' {
				apply()
				mode = envSubNone
			} else {
				name.WriteRune(c)
			}
			continue
		case envSubBlock:
			if c == '{' && name.Len() == 0 {
				mode = envSubEscapedBlock
				continue
			}
			if c == '_' || unicode.IsLetter(c) || unicode.IsNumber(c) {
				name.WriteRune(c)
				continue
			}
			// The delimiter belongs to the surrounding value (e.g. the
			// closing quote of "$BASE_URL"), not the variable name.
			apply()
			mode = envSubNone
		}
		switch {
		case expectingEnd:
			// Permits `k=v #comment` without affecting `k=v#comment`, and
			// rejects `k=v w`.
			switch c {
			case ' ', '\t':
				continue
			case '#':
				break loop
			default:
				return "", false
			}
		case escaped:
			switch c {
			case '\\', '\'', '"', '$', ' ':
				output.WriteRune(c)
			case 'n':
				output.WriteByte('\n')
			default:
				return "", false
			}
			escaped = false
		case strongQuote:
			if c == '\'' {
				strongQuote = false
			} else {
				output.WriteRune(c)
			}
		case c == '$':
			mode = envSubBlock
		case weakQuote:
			switch c {
			case '"':
				weakQuote = false
			case '\\':
				escaped = true
			default:
				output.WriteRune(c)
			}
		case c == '\'':
			strongQuote = true
		case c == '"':
			weakQuote = true
		case c == '\\':
			escaped = true
		case c == ' ' || c == '\t':
			expectingEnd = true
		default:
			output.WriteRune(c)
		}
	}

	if mode == envSubEscapedBlock || strongQuote || weakQuote {
		return "", false
	}
	if mode == envSubBlock {
		apply()
	}
	return output.String(), true
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func isASCIILetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
