package agentserver

// This file ports python-dotenv (1.2.4), the parser the Python CLI reads a
// project's env file with: dotenv/parser.py, dotenv/variables.py and
// resolve_variables in dotenv/main.py, as dotenv_values runs them.

import (
	"iter"
	"strings"
)

// dotenvReader is parser.py's Reader: a position in the file's text.
type dotenvReader struct {
	text []rune
	pos  int
}

func (r *dotenvReader) hasNext() bool { return r.pos < len(r.text) }

// peek is the character at the position, or -1 at the end.
func (r *dotenvReader) peek() rune {
	if r.pos < len(r.text) {
		return r.text[r.pos]
	}
	return -1
}

// skip moves past the characters that satisfy accept.
func (r *dotenvReader) skip(accept func(rune) bool) {
	for r.pos < len(r.text) && accept(r.text[r.pos]) {
		r.pos++
	}
}

func isDotenvNewline(c rune) bool { return c == '\n' || c == '\r' }

// isDotenvBlank is [^\S\r\n]: white space that does not end a line.
func isDotenvBlank(c rune) bool { return pyIsSpace(c) && !isDotenvNewline(c) }

// dotenvBinding is one KEY=value of the file. hasValue is false for a key
// written without "=".
type dotenvBinding struct {
	key      string
	value    string
	hasValue bool
}

// parseDotenvBinding is parse_binding. ok is false for what binds nothing: a
// comment, the white space at the end of the file, or a statement that is not
// a binding, which is skipped and reported as unparsed.
func parseDotenvBinding(r *dotenvReader) (binding dotenvBinding, ok, unparsed bool) {
	r.skip(pyIsSpace)
	if !r.hasNext() {
		return dotenvBinding{}, false, false
	}
	binding, ok = parseDotenvLine(r)
	if !ok {
		// _rest_of_line: the line and one "\r" or "\n" after it.
		r.skip(func(c rune) bool { return !isDotenvNewline(c) })
		if r.hasNext() {
			r.pos++
		}
		return dotenvBinding{}, false, true
	}
	return binding, binding.key != "", false
}

// parseDotenvLine reads one binding or comment. ok is false where the Python
// parser raises its Error.
func parseDotenvLine(r *dotenvReader) (binding dotenvBinding, ok bool) {
	// _export: "export" and the white space after it.
	if after := r.pos + len("export"); after < len(r.text) && string(r.text[r.pos:after]) == "export" && isDotenvBlank(r.text[after]) {
		r.pos = after
		r.skip(isDotenvBlank)
	}

	switch r.peek() {
	case '#':
	case '\'':
		end := r.pos + 1
		for end < len(r.text) && r.text[end] != '\'' {
			end++
		}
		if end >= len(r.text) || end == r.pos+1 {
			return dotenvBinding{}, false
		}
		binding.key = string(r.text[r.pos+1 : end])
		r.pos = end + 1
	default:
		start := r.pos
		r.skip(func(c rune) bool { return c != '=' && c != '#' && !pyIsSpace(c) })
		if r.pos == start {
			return dotenvBinding{}, false
		}
		binding.key = string(r.text[start:r.pos])
	}
	comment := binding.key == ""

	r.skip(isDotenvBlank)
	if r.peek() == '=' {
		r.pos++
		afterEqual := r.pos
		r.skip(isDotenvBlank)
		binding.hasValue = true
		// "KEY= # comment" has an empty value; "KEY=#value" does not.
		if r.pos == afterEqual || r.peek() != '#' {
			value, ok := parseDotenvValue(r)
			if !ok {
				return dotenvBinding{}, false
			}
			binding.value = value
		}
	}

	// _comment, then _end_of_line.
	blanks := r.pos
	r.skip(isDotenvBlank)
	if r.peek() == '#' {
		r.skip(func(c rune) bool { return !isDotenvNewline(c) })
	} else {
		r.pos = blanks
	}
	r.skip(isDotenvBlank)
	switch {
	case !r.hasNext():
	case r.peek() == '\r' && r.pos+1 < len(r.text) && r.text[r.pos+1] == '\n':
		r.pos += 2
	case isDotenvNewline(r.peek()):
		r.pos++
	default:
		return dotenvBinding{}, false
	}
	if comment {
		return dotenvBinding{}, true
	}
	return binding, true
}

// parseDotenvValue is parse_value.
func parseDotenvValue(r *dotenvReader) (string, bool) {
	switch quote := r.peek(); quote {
	case '\'', '"':
		// A backslash escapes the character after it, whatever it is.
		end := r.pos + 1
		for end < len(r.text) && r.text[end] != quote {
			if r.text[end] == '\\' {
				end++
			}
			end++
		}
		if end >= len(r.text) {
			return "", false
		}
		raw := r.text[r.pos+1 : end]
		r.pos = end + 1
		escapes := dotenvSingleQuoteEscapes
		if quote == '"' {
			escapes = dotenvDoubleQuoteEscapes
		}
		return decodeDotenvEscapes(raw, escapes), true
	case -1, '\n', '\r':
		return "", true
	}
	start := r.pos
	r.skip(func(c rune) bool { return !isDotenvNewline(c) })
	part := r.text[start:r.pos]
	// re.sub(r"\s+#.*", "", part): "." stops at a "\n", which part has none of.
	for i, c := range part {
		if !pyIsSpace(c) {
			continue
		}
		after := i
		for after < len(part) && pyIsSpace(part[after]) {
			after++
		}
		if after < len(part) && part[after] == '#' {
			part = part[:i]
			break
		}
	}
	return strings.TrimRightFunc(string(part), pyIsSpace), true
}

var (
	dotenvSingleQuoteEscapes = map[rune]rune{'\\': '\\', '\'': '\''}
	dotenvDoubleQuoteEscapes = map[rune]rune{
		'\\': '\\', '\'': '\'', '"': '"',
		'a': '\a', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t', 'v': '\v',
	}
)

// decodeDotenvEscapes is decode_escapes: the listed escapes are replaced and
// every other backslash stays.
func decodeDotenvEscapes(raw []rune, escapes map[rune]rune) string {
	var out strings.Builder
	for i := 0; i < len(raw); i++ {
		if raw[i] == '\\' && i+1 < len(raw) {
			if decoded, ok := escapes[raw[i+1]]; ok {
				out.WriteRune(decoded)
				i++
				continue
			}
		}
		out.WriteRune(raw[i])
	}
	return out.String()
}

// expandDotenvVariables is parse_variables and Atom.resolve: every ${NAME}
// and ${NAME:-default} is replaced by what lookup gives. A "$NAME" without
// braces is text.
func expandDotenvVariables(value string, lookup func(name string) (string, bool)) string {
	var out strings.Builder
	for {
		start := strings.Index(value, "${")
		if start < 0 {
			break
		}
		rest := value[start+2:]
		nameEnd := strings.IndexAny(rest, "}:")
		if nameEnd < 0 {
			break
		}
		name, fallback, end := rest[:nameEnd], "", nameEnd
		if rest[nameEnd] == ':' {
			closing := strings.IndexByte(rest[nameEnd:], '}')
			if !strings.HasPrefix(rest[nameEnd:], ":-") || closing < 0 {
				// Not a variable: the search goes on after this "$".
				out.WriteString(value[:start+1])
				value = value[start+1:]
				continue
			}
			fallback, end = rest[nameEnd+2:nameEnd+closing], nameEnd+closing
		}
		out.WriteString(value[:start])
		if found, ok := lookup(name); ok {
			out.WriteString(found)
		} else {
			out.WriteString(fallback)
		}
		value = rest[end+1:]
	}
	out.WriteString(value)
	return out.String()
}

// DotenvLines yields each Python dotenv binding and its original statement.
// A quote only starts a multiline value at the beginning of the value.
func DotenvLines(text string) iter.Seq2[string, string] {
	return func(yield func(string, string) bool) {
		r := &dotenvReader{text: []rune(strings.TrimPrefix(text, "\ufeff"))}
		for r.hasNext() {
			start := r.pos
			binding, _, failed := parseDotenvBinding(r)
			if failed {
				continue
			}
			line := strings.TrimRight(string(r.text[start:r.pos]), "\r\n")
			// Bare declarations do not assign an empty value to the child.
			if !binding.hasValue {
				binding.key = ""
			}
			if !yield(binding.key, line) {
				return
			}
		}
	}
}

// parseDotenv is dotenv_values on a file's text, without the keys that have
// no value (written without "="): the variables, and their names in the
// order the file first has them. A ${NAME} is a variable set earlier in the
// file, else what environ gives. unparsed holds the line each statement that
// could not be read starts on.
func parseDotenv(text string, environ func(name string) (string, bool)) (values map[string]string, names []string, unparsed []int) {
	reader := &dotenvReader{text: []rune(strings.TrimPrefix(text, string(rune(0xFEFF))))}
	// set holds every key the file has had so far; one without a value
	// expands to "" and hides the environment's.
	set := map[string]*string{}
	line := 1
	for reader.hasNext() {
		start := reader.pos
		binding, ok, failed := parseDotenvBinding(reader)
		if failed {
			unparsed = append(unparsed, line)
		}
		// A line ends at "\r\n", "\n" or "\r".
		for i := start; i < reader.pos; i++ {
			if c := reader.text[i]; c == '\n' || (c == '\r' && (i+1 >= len(reader.text) || reader.text[i+1] != '\n')) {
				line++
			}
		}
		if !ok {
			continue
		}
		if _, seen := set[binding.key]; !seen {
			names = append(names, binding.key)
		}
		if !binding.hasValue {
			set[binding.key] = nil
			continue
		}
		value := expandDotenvVariables(binding.value, func(name string) (string, bool) {
			if earlier, ok := set[name]; ok {
				if earlier == nil {
					return "", true
				}
				return *earlier, true
			}
			return environ(name)
		})
		set[binding.key] = &value
	}
	values = map[string]string{}
	kept := names[:0]
	for _, name := range names {
		if value := set[name]; value != nil {
			values[name] = *value
			kept = append(kept, name)
		}
	}
	return values, kept, unparsed
}

// noEnviron is the environ of a parse that expands nothing from the shell.
func noEnviron(string) (string, bool) { return "", false }
