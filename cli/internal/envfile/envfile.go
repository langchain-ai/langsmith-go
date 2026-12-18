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

// Parse parses the text of a .env file. processEnv is consulted first when a
// value substitutes `$VAR`.
func Parse(data string, processEnv func(string) (string, bool)) map[string]string {
	out := map[string]string{}
	// substitution holds every key seen so far; a key with no value is
	// present with ok=false, which substitutes as empty.
	substitution := map[string]*string{}
	for _, line := range quotedLines(data) {
		key, value, ok := parseEnvLine(line, substitution, processEnv)
		if ok {
			out[key] = value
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
	rest := data
	for rest != "" {
		var buf strings.Builder
		state := envComplete
		done := false
		for !done {
			if rest == "" {
				// EOF inside a quote or after an escape: an error line.
				return lines
			}
			physical := rest
			if i := strings.IndexByte(rest, '\n'); i >= 0 {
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
			state = next
			switch state {
			case envComplete:
				line := buf.String()
				if strings.HasSuffix(line, "\n") {
					line = strings.TrimSuffix(line, "\n")
					line = strings.TrimSuffix(line, "\r")
				}
				lines = append(lines, line)
				done = true
			case envComment:
				lines = append(lines, buf.String()[:bufPos+pos])
				done = true
			}
		}
	}
	return lines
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

func parseEnvLine(original string, substitution map[string]*string, processEnv func(string) (string, bool)) (string, string, bool) {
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
	line = strings.TrimLeftFunc(line[1:], unicode.IsSpace)

	if line == "" || strings.HasPrefix(line, "#") {
		substitution[key] = nil
		return key, "", true
	}
	value, ok := parseEnvValue(line, substitution, processEnv)
	if !ok {
		return "", "", false
	}
	substitution[key] = &value
	return key, value, true
}

func parseEnvKey(line string) (key, rest string, ok bool) {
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

func parseEnvValue(input string, substitution map[string]*string, processEnv func(string) (string, bool)) (string, bool) {
	strongQuote, weakQuote, escaped, expectingEnd := false, false, false, false
	var output, name strings.Builder
	mode := envSubNone

	apply := func() {
		key := name.String()
		name.Reset()
		if value, ok := processEnv(key); ok {
			output.WriteString(value)
		} else if stored := substitution[key]; stored != nil {
			output.WriteString(*stored)
		}
	}

loop:
	for _, c := range input {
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
		case mode != envSubNone:
			if unicode.IsLetter(c) || unicode.IsNumber(c) {
				name.WriteRune(c)
				continue
			}
			switch mode {
			case envSubBlock:
				if c == '{' && name.Len() == 0 {
					mode = envSubEscapedBlock
				} else {
					apply()
					if c == '$' {
						mode = envSubBlock
					} else {
						mode = envSubNone
						output.WriteRune(c)
					}
				}
			case envSubEscapedBlock:
				if c == '}' {
					mode = envSubNone
					apply()
				} else {
					name.WriteRune(c)
				}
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
	apply()
	return output.String(), true
}

func isASCIIDigit(b byte) bool { return b >= '0' && b <= '9' }

func isASCIILetter(b byte) bool { return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') }
