package agentserver

// No langgraph_cli counterpart: Python's json module, as far as the CLI leans
// on it. langgraph.json is read into dicts that keep their key order, pieces
// of it are written back out with json.dumps into the Dockerfile, and a file
// that does not parse is reported with json.JSONDecodeError's message. Go's
// encoding/json keeps no key order and words its errors differently, so the
// reading and writing are done here.

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Object is a JSON object that keeps its keys in the order they were first
// set, as a Python dict does.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Get returns the value for key and whether it is present.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	value, ok := o.values[key]
	return value, ok
}

// Value returns the value for key, nil when it is absent: dict.get(key).
func (o *Object) Value(key string) any {
	value, _ := o.Get(key)
	return value
}

// Has reports whether key is present.
func (o *Object) Has(key string) bool {
	_, ok := o.Get(key)
	return ok
}

// Set sets key to value. A key that is already present keeps its place.
func (o *Object) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Keys returns the keys in order. The slice is the object's own.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

// Len is the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Copy returns a deep copy, as copy.deepcopy does.
func (o *Object) Copy() *Object {
	if o == nil {
		return nil
	}
	out := NewObject()
	for _, key := range o.keys {
		out.Set(key, copyJSON(o.values[key]))
	}
	return out
}

func copyJSON(value any) any {
	switch value := value.(type) {
	case *Object:
		return value.Copy()
	case []any:
		out := make([]any, len(value))
		for i, item := range value {
			out[i] = copyJSON(item)
		}
		return out
	default:
		return value
	}
}

// Int is a JSON number without a fraction or exponent, which Python reads as
// an int of any size. Float is every other number.
type (
	Int   string
	Float float64
)

// JSONError is json.JSONDecodeError: Msg and the position it was raised at,
// counted in characters as Python counts them.
type JSONError struct {
	Msg    string
	Pos    int
	Line   int
	Column int
}

// Error is the exception's first argument, "msg: line L column C (char P)".
func (e *JSONError) Error() string {
	return fmt.Sprintf("%s: line %d column %d (char %d)", e.Msg, e.Line, e.Column, e.Pos)
}

// ParseJSON is json.loads: objects become *Object, arrays []any, strings
// string, numbers Int or Float, and true, false and null bool and nil.
func ParseJSON(text string) (any, error) {
	p := &jsonParser{src: []rune(text)}
	if len(p.src) > 0 && p.src[0] == 0xFEFF {
		return nil, p.fail("Unexpected UTF-8 BOM (decode using utf-8-sig)", 0)
	}
	start := p.skipSpace(0)
	value, end, err := p.value(start)
	if err != nil {
		return nil, err
	}
	end = p.skipSpace(end)
	if end != len(p.src) {
		return nil, p.fail("Extra data", end)
	}
	return value, nil
}

type jsonParser struct {
	src []rune
}

func (p *jsonParser) fail(msg string, pos int) *JSONError {
	line, lastNewline := 1, -1
	for i := 0; i < pos && i < len(p.src); i++ {
		if p.src[i] == '\n' {
			line++
			lastNewline = i
		}
	}
	return &JSONError{Msg: msg, Pos: pos, Line: line, Column: pos - lastNewline}
}

func (p *jsonParser) skipSpace(i int) int {
	for i < len(p.src) {
		switch p.src[i] {
		case ' ', '\t', '\n', '\r':
			i++
		default:
			return i
		}
	}
	return i
}

func (p *jsonParser) at(i int) rune {
	if i < len(p.src) {
		return p.src[i]
	}
	return -1
}

func (p *jsonParser) hasPrefix(i int, literal string) bool {
	runes := []rune(literal)
	if i+len(runes) > len(p.src) {
		return false
	}
	for j, r := range runes {
		if p.src[i+j] != r {
			return false
		}
	}
	return true
}

var jsonNumber = regexp.MustCompile(`^(-?(?:0|[1-9][0-9]*))(\.[0-9]+)?([eE][-+]?[0-9]+)?`)

func (p *jsonParser) value(i int) (any, int, error) {
	switch c := p.at(i); {
	case c == '"':
		return p.str(i + 1)
	case c == '{':
		return p.object(i + 1)
	case c == '[':
		return p.array(i + 1)
	case c == 'n' && p.hasPrefix(i, "null"):
		return nil, i + 4, nil
	case c == 't' && p.hasPrefix(i, "true"):
		return true, i + 4, nil
	case c == 'f' && p.hasPrefix(i, "false"):
		return false, i + 5, nil
	case c == 'N' && p.hasPrefix(i, "NaN"):
		return Float(math.NaN()), i + 3, nil
	case c == 'I' && p.hasPrefix(i, "Infinity"):
		return Float(math.Inf(1)), i + 8, nil
	case c == '-' && p.hasPrefix(i, "-Infinity"):
		return Float(math.Inf(-1)), i + 9, nil
	}
	// A number is ASCII, so a window of the source is enough to match one.
	end := i
	for end < len(p.src) && p.src[end] < 0x80 && strings.ContainsRune("-+.eE0123456789", p.src[end]) {
		end++
	}
	match := jsonNumber.FindStringSubmatch(string(p.src[i:end]))
	if match == nil {
		return nil, 0, p.fail("Expecting value", i)
	}
	next := i + len(match[0])
	if match[2] == "" && match[3] == "" {
		if match[1] == "-0" {
			return Int("0"), next, nil
		}
		return Int(match[1]), next, nil
	}
	number, _ := strconv.ParseFloat(match[0], 64)
	return Float(number), next, nil
}

// str reads a string whose opening quote is just before i.
func (p *jsonParser) str(i int) (string, int, error) {
	begin := i - 1
	var out strings.Builder
	for {
		if i >= len(p.src) {
			return "", 0, p.fail("Unterminated string starting at", begin)
		}
		c := p.src[i]
		switch {
		case c == '"':
			return out.String(), i + 1, nil
		case c < 0x20:
			return "", 0, p.fail("Invalid control character at", i)
		case c != '\\':
			out.WriteRune(c)
			i++
			continue
		}
		i++
		if i >= len(p.src) {
			return "", 0, p.fail("Unterminated string starting at", begin)
		}
		esc := p.src[i]
		if esc != 'u' {
			unescaped, ok := map[rune]rune{'"': '"', '\\': '\\', '/': '/', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t'}[esc]
			if !ok {
				return "", 0, p.fail("Invalid \\escape", i-1)
			}
			out.WriteRune(unescaped)
			i++
			continue
		}
		code, ok := p.hex4(i + 1)
		if !ok {
			return "", 0, p.fail("Invalid \\uXXXX escape", i)
		}
		i += 5
		if code >= 0xD800 && code <= 0xDBFF && p.at(i) == '\\' && p.at(i+1) == 'u' {
			if low, ok := p.hex4(i + 2); ok && low >= 0xDC00 && low <= 0xDFFF {
				code = 0x10000 + (code-0xD800)<<10 + (low - 0xDC00)
				i += 6
			}
		}
		out.WriteRune(code)
	}
}

func (p *jsonParser) hex4(i int) (rune, bool) {
	if i+4 > len(p.src) {
		return 0, false
	}
	var code rune
	for _, c := range p.src[i : i+4] {
		switch {
		case c >= '0' && c <= '9':
			code = code<<4 | (c - '0')
		case c >= 'a' && c <= 'f':
			code = code<<4 | (c - 'a' + 10)
		case c >= 'A' && c <= 'F':
			code = code<<4 | (c - 'A' + 10)
		default:
			return 0, false
		}
	}
	return code, true
}

// object reads an object whose opening brace is just before i.
func (p *jsonParser) object(i int) (any, int, error) {
	out := NewObject()
	i = p.skipSpace(i)
	if p.at(i) == '}' {
		return out, i + 1, nil
	}
	if p.at(i) != '"' {
		return nil, 0, p.fail("Expecting property name enclosed in double quotes", i)
	}
	for {
		key, next, err := p.str(i + 1)
		if err != nil {
			return nil, 0, err
		}
		i = p.skipSpace(next)
		if p.at(i) != ':' {
			return nil, 0, p.fail("Expecting ':' delimiter", i)
		}
		i = p.skipSpace(i + 1)
		value, next, err := p.value(i)
		if err != nil {
			return nil, 0, err
		}
		out.Set(key, value)
		i = p.skipSpace(next)
		if p.at(i) == '}' {
			return out, i + 1, nil
		}
		if p.at(i) != ',' {
			return nil, 0, p.fail("Expecting ',' delimiter", i)
		}
		comma := i
		i = p.skipSpace(i + 1)
		if p.at(i) == '"' {
			continue
		}
		if p.at(i) == '}' {
			return nil, 0, p.fail("Illegal trailing comma before end of object", comma)
		}
		return nil, 0, p.fail("Expecting property name enclosed in double quotes", i)
	}
}

// array reads an array whose opening bracket is just before i.
func (p *jsonParser) array(i int) (any, int, error) {
	out := []any{}
	i = p.skipSpace(i)
	if p.at(i) == ']' {
		return out, i + 1, nil
	}
	for {
		value, next, err := p.value(i)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, value)
		i = p.skipSpace(next)
		if p.at(i) == ']' {
			return out, i + 1, nil
		}
		if p.at(i) != ',' {
			return nil, 0, p.fail("Expecting ',' delimiter", i)
		}
		comma := i
		i = p.skipSpace(i + 1)
		if p.at(i) == ']' {
			return nil, 0, p.fail("Illegal trailing comma before end of array", comma)
		}
	}
}

// DumpJSON is json.dumps with its defaults: ", " and ": " separators, and
// every non-ASCII character escaped.
func DumpJSON(value any) string {
	var out strings.Builder
	dumpJSON(&out, value, ", ", ": ")
	return out.String()
}

// DumpJSONCompact is json.dumps with separators=(",", ":").
func DumpJSONCompact(value any) string {
	var out strings.Builder
	dumpJSON(&out, value, ",", ":")
	return out.String()
}

func dumpJSON(out *strings.Builder, value any, itemSeparator, keySeparator string) {
	switch value := value.(type) {
	case nil:
		out.WriteString("null")
	case bool:
		if value {
			out.WriteString("true")
		} else {
			out.WriteString("false")
		}
	case string:
		dumpJSONString(out, value)
	case Int:
		out.WriteString(string(value))
	case int:
		out.WriteString(strconv.Itoa(value))
	case Float:
		out.WriteString(pyFloatRepr(float64(value)))
	case []any:
		out.WriteByte('[')
		for i, item := range value {
			if i > 0 {
				out.WriteString(itemSeparator)
			}
			dumpJSON(out, item, itemSeparator, keySeparator)
		}
		out.WriteByte(']')
	case []string:
		out.WriteByte('[')
		for i, item := range value {
			if i > 0 {
				out.WriteString(itemSeparator)
			}
			dumpJSONString(out, item)
		}
		out.WriteByte(']')
	case *Object:
		if value == nil {
			out.WriteString("null")
			return
		}
		out.WriteByte('{')
		for i, key := range value.keys {
			if i > 0 {
				out.WriteString(itemSeparator)
			}
			dumpJSONString(out, key)
			out.WriteString(keySeparator)
			dumpJSON(out, value.values[key], itemSeparator, keySeparator)
		}
		out.WriteByte('}')
	default:
		panic(fmt.Sprintf("agentserver: cannot write %T as JSON", value))
	}
}

func dumpJSONString(out *strings.Builder, text string) {
	out.WriteByte('"')
	for _, r := range text {
		switch {
		case r == '"':
			out.WriteString(`\"`)
		case r == '\\':
			out.WriteString(`\\`)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\t':
			out.WriteString(`\t`)
		case r == '\b':
			out.WriteString(`\b`)
		case r == '\f':
			out.WriteString(`\f`)
		case r < 0x20 || (r >= 0x7F && r <= 0xFFFF):
			if r == 0x7F {
				out.WriteRune(r)
				continue
			}
			fmt.Fprintf(out, `\u%04x`, r)
		case r > 0xFFFF:
			r -= 0x10000
			fmt.Fprintf(out, `\u%04x\u%04x`, 0xD800+(r>>10), 0xDC00+(r&0x3FF))
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte('"')
}

// pyFloatRepr is repr(float): the shortest digits that round-trip, in
// exponent form below 1e-4 and from 1e16 up, and never without a ".0" or an
// exponent.
func pyFloatRepr(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	if abs := math.Abs(f); abs != 0 && (abs < 1e-4 || abs >= 1e16) {
		mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(f, 'e', -1, 64), "e")
		sign, digits := exponent[:1], strings.TrimLeft(exponent[1:], "0")
		if len(digits) < 2 {
			digits = strings.Repeat("0", 2-len(digits)) + digits
		}
		return mantissa + "e" + sign + digits
	}
	text := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}
	return text
}

// pyRepr is repr() of a str: single-quoted unless the text has a single quote
// and no double quote.
func pyRepr(text string) string {
	quote := byte('\'')
	if strings.Contains(text, "'") && !strings.Contains(text, `"`) {
		quote = '"'
	}
	var out strings.Builder
	out.WriteByte(quote)
	for _, r := range text {
		switch {
		case r == rune(quote) || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\n':
			out.WriteString(`\n`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\t':
			out.WriteString(`\t`)
		case r < 0x20 || r == 0x7F:
			fmt.Fprintf(&out, `\x%02x`, r)
		default:
			out.WriteRune(r)
		}
	}
	out.WriteByte(quote)
	return out.String()
}

// pyTruthy is bool(value) for a JSON value.
func pyTruthy(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case Int:
		return strings.TrimLeft(string(value), "-0") != ""
	case Float:
		return value != 0
	case []any:
		return len(value) > 0
	case *Object:
		return value.Len() > 0
	default:
		return true
	}
}

// pyTypeName is type(value).__name__ for a JSON value.
func pyTypeName(value any) string {
	switch value.(type) {
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	case string:
		return "str"
	case Int:
		return "int"
	case Float:
		return "float"
	case []any:
		return "list"
	case *Object:
		return "dict"
	default:
		return fmt.Sprintf("%T", value)
	}
}

// pyStr is str(value) for a JSON value, as an f-string prints it.
func pyStr(value any) string {
	switch value := value.(type) {
	case nil:
		return "None"
	case bool:
		if value {
			return "True"
		}
		return "False"
	case string:
		return value
	case Int:
		return string(value)
	case Float:
		text := pyFloatRepr(float64(value))
		switch text {
		case "NaN":
			return "nan"
		case "Infinity":
			return "inf"
		case "-Infinity":
			return "-inf"
		}
		return text
	case []any:
		parts := make([]string, len(value))
		for i, item := range value {
			parts[i] = pyReprValue(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *Object:
		parts := make([]string, 0, value.Len())
		for _, key := range value.Keys() {
			parts = append(parts, pyRepr(key)+": "+pyReprValue(value.Value(key)))
		}
		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return fmt.Sprint(value)
	}
}

// pyReprValue is repr(value) for a JSON value.
func pyReprValue(value any) string {
	if text, ok := value.(string); ok {
		return pyRepr(text)
	}
	return pyStr(value)
}
