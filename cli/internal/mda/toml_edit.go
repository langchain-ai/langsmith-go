package mda

// A format-preserving TOML editor for the pyproject.toml edits `mda build`
// performs. The Rust CLI uses the toml_edit crate (0.25); this file ports the
// parts of its document model, decor assignment and encoder that those edits
// touch (toml_edit's parser/document.rs, parser/key.rs, parser/array.rs,
// parser/inline_table.rs, encode.rs, and toml_writer's string.rs), so that an
// edit made through the same sequence of operations renders the same bytes.
//
// go-toml validates the input first; the parser here assumes a valid TOML 1.0
// document and only has to attribute every byte to the right node.

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

// tomlDecor is the whitespace and comments around a node. A nil side renders
// as the default for the node's position.
type tomlDecor struct {
	prefix *string
	suffix *string
}

func tomlRaw(s string) *string { return &s }

func decorOr(raw *string, fallback string) string {
	if raw == nil {
		return fallback
	}
	return *raw
}

type tomlKey struct {
	name    string
	repr    string
	hasRepr bool
	leaf    tomlDecor
	dotted  tomlDecor
}

func newTomlKey(name string) *tomlKey { return &tomlKey{name: name} }

// format drops the authored spelling and decor (toml_edit's Key::fmt).
func (k *tomlKey) format() {
	k.repr, k.hasRepr = "", false
	k.leaf = tomlDecor{}
	k.dotted = tomlDecor{}
}

func (k *tomlKey) display() string {
	if k.hasRepr {
		return k.repr
	}
	return tomlDefaultKeyRepr(k.name)
}

type tomlItemKind int

const (
	tomlItemNone tomlItemKind = iota
	tomlItemValue
	tomlItemTable
	tomlItemArrayOfTables
)

type tomlItem struct {
	kind   tomlItemKind
	value  *tomlValue
	table  *tomlTable
	tables []*tomlTable
}

func tomlValueItem(value *tomlValue) *tomlItem { return &tomlItem{kind: tomlItemValue, value: value} }
func tomlTableItem(table *tomlTable) *tomlItem { return &tomlItem{kind: tomlItemTable, table: table} }

type tomlEntry struct {
	key  *tomlKey
	item *tomlItem
}

// tomlTable is a standard table, a dotted-key table, or the body of an inline
// table (when it hangs off a tomlValue).
type tomlTable struct {
	entries     []*tomlEntry
	decor       tomlDecor
	implicit    bool
	dotted      bool
	position    int
	hasPosition bool
	// Inline tables only.
	trailing      string
	trailingComma bool
}

type tomlValueKind int

const (
	tomlString tomlValueKind = iota
	tomlScalar
	tomlArray
	tomlInlineTable
)

type tomlValue struct {
	kind    tomlValueKind
	decor   tomlDecor
	repr    string
	hasRepr bool
	str     string
	// Arrays.
	elems         []*tomlValue
	trailing      string
	trailingComma bool
	// Inline tables.
	inline *tomlTable
}

func newTomlString(s string) *tomlValue { return &tomlValue{kind: tomlString, str: s} }
func newTomlBool(b bool) *tomlValue {
	return &tomlValue{kind: tomlScalar, repr: strconv.FormatBool(b), hasRepr: true}
}
func newTomlArray() *tomlValue       { return &tomlValue{kind: tomlArray} }
func newTomlInlineTable() *tomlValue { return &tomlValue{kind: tomlInlineTable, inline: &tomlTable{}} }

type tomlDocument struct {
	root     *tomlTable
	trailing string
}

// ---------------------------------------------------------------------------
// Navigation and mutation, mirroring the toml_edit calls the build makes.

func (t *tomlTable) find(name string) *tomlEntry {
	for _, entry := range t.entries {
		if entry.key.name == name {
			return entry
		}
	}
	return nil
}

func (t *tomlTable) get(name string) *tomlItem {
	if entry := t.find(name); entry != nil && entry.item.kind != tomlItemNone {
		return entry.item
	}
	return nil
}

func (t *tomlTable) containsKey(name string) bool { return t.get(name) != nil }

// insert is Table::insert / InlineTable::insert: an occupied entry keeps its
// place, loses its key formatting and takes the new item.
func (t *tomlTable) insert(name string, item *tomlItem) {
	if entry := t.find(name); entry != nil {
		entry.key.format()
		entry.item = item
		return
	}
	t.entries = append(t.entries, &tomlEntry{key: newTomlKey(name), item: item})
}

// set is `table[name] = item`: the key keeps its formatting.
func (t *tomlTable) set(name string, item *tomlItem) {
	if entry := t.find(name); entry != nil {
		entry.item = item
		return
	}
	t.entries = append(t.entries, &tomlEntry{key: newTomlKey(name), item: item})
}

// entryOrInsert is `table.entry(name).or_insert_with(make)`.
func (t *tomlTable) entryOrInsert(name string, make func() *tomlItem) *tomlItem {
	if entry := t.find(name); entry != nil {
		return entry.item
	}
	item := make()
	t.entries = append(t.entries, &tomlEntry{key: newTomlKey(name), item: item})
	return item
}

func (t *tomlTable) remove(name string) bool {
	for i, entry := range t.entries {
		if entry.key.name == name {
			t.entries = append(t.entries[:i], t.entries[i+1:]...)
			return true
		}
	}
	return false
}

func (t *tomlTable) names() []string {
	names := make([]string, 0, len(t.entries))
	for _, entry := range t.entries {
		if entry.item.kind != tomlItemNone {
			names = append(names, entry.key.name)
		}
	}
	return names
}

// get is Item::get: it looks inside tables and inline tables.
func (i *tomlItem) get(name string) *tomlItem {
	if i == nil {
		return nil
	}
	if table := i.asTableLike(); table != nil {
		return table.get(name)
	}
	return nil
}

// getMut is Item::get_mut with a string index. Unlike get it writes: a missing
// key is recorded as an empty placeholder (which never renders), and a
// placeholder indexed in turn becomes an empty inline table.
func (i *tomlItem) getMut(name string) *tomlItem {
	if i == nil {
		return nil
	}
	if i.kind == tomlItemNone {
		*i = *tomlValueItem(newTomlInlineTable())
	}
	table := i.asTableLike()
	if table == nil {
		return nil
	}
	return table.entryOrInsert(name, func() *tomlItem { return &tomlItem{kind: tomlItemNone} })
}

// asTable is Item::as_table: standard and dotted tables only.
func (i *tomlItem) asTable() *tomlTable {
	if i != nil && i.kind == tomlItemTable {
		return i.table
	}
	return nil
}

// asTableLike is Item::as_table_like: tables and inline tables.
func (i *tomlItem) asTableLike() *tomlTable {
	if i == nil {
		return nil
	}
	switch i.kind {
	case tomlItemTable:
		return i.table
	case tomlItemValue:
		if i.value.kind == tomlInlineTable {
			return i.value.inline
		}
	}
	return nil
}

func (i *tomlItem) asArray() *tomlValue {
	if i != nil && i.kind == tomlItemValue && i.value.kind == tomlArray {
		return i.value
	}
	return nil
}

func (i *tomlItem) asString() (string, bool) {
	if i != nil && i.kind == tomlItemValue {
		return i.value.asString()
	}
	return "", false
}

func (v *tomlValue) asString() (string, bool) {
	if v != nil && v.kind == tomlString {
		return v.str, true
	}
	return "", false
}

// asInteger is toml_edit's Value::as_integer: the value when it is a TOML
// integer in any form TOML allows (`65_536`, `+1`, `0xff`, `0o17`, `0b1010`),
// false for any other value or one that doesn't fit an int64.
// parseTomlDocument has checked the document is valid TOML, so a scalar's text
// is well formed.
func (v *tomlValue) asInteger() (int64, bool) {
	if v == nil || v.kind != tomlScalar {
		return 0, false
	}
	text, base := strings.ReplaceAll(v.repr, "_", ""), 10
	if len(text) > 2 && text[0] == '0' && strings.ContainsRune("xob", rune(text[1])) {
		base = map[byte]int{'x': 16, 'o': 8, 'b': 2}[text[1]]
		text = text[2:]
	}
	n, err := strconv.ParseInt(text, base, 64)
	return n, err == nil
}

// push is Array::push: the value takes the default decor.
func (v *tomlValue) push(elem *tomlValue) { v.elems = append(v.elems, elem) }

// replace is Array::replace: the new value inherits the old one's decor.
func (v *tomlValue) replace(index int, elem *tomlValue) {
	elem.decor = v.elems[index].decor
	v.elems[index] = elem
}

func (v *tomlValue) removeAt(index int) {
	v.elems = append(v.elems[:index], v.elems[index+1:]...)
}

// ---------------------------------------------------------------------------
// Parsing.

// parseTomlDocument parses contents for editing. The error for an invalid
// document is go-toml's, which differs in wording from toml_edit's.
func parseTomlDocument(contents string) (*tomlDocument, error) {
	var probe map[string]any
	if err := toml.Unmarshal([]byte(contents), &probe); err != nil {
		return nil, err
	}
	p := &tomlParser{src: contents}
	doc, err := p.document()
	if err != nil {
		return nil, err
	}
	return doc, nil
}

type tomlParser struct {
	src string
	pos int
}

func (p *tomlParser) errorf(format string, args ...any) error {
	line := 1 + strings.Count(p.src[:min(p.pos, len(p.src))], "\n")
	return fmt.Errorf("TOML parse error at line %d: %s", line, fmt.Sprintf(format, args...))
}

func (p *tomlParser) eof() bool { return p.pos >= len(p.src) }

func (p *tomlParser) peek() byte {
	if p.eof() {
		return 0
	}
	return p.src[p.pos]
}

func (p *tomlParser) hasPrefix(prefix string) bool {
	return strings.HasPrefix(p.src[p.pos:], prefix)
}

// skipWhitespace consumes spaces and tabs and returns them.
func (p *tomlParser) skipWhitespace() string {
	start := p.pos
	for !p.eof() && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t') {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *tomlParser) skipComment() {
	if p.peek() != '#' {
		return
	}
	for !p.eof() && p.src[p.pos] != '\n' {
		if p.src[p.pos] == '\r' && p.pos+1 < len(p.src) && p.src[p.pos+1] == '\n' {
			return
		}
		p.pos++
	}
}

// skipNewline consumes one line ending, reporting whether it found one.
func (p *tomlParser) skipNewline() bool {
	if p.hasPrefix("\r\n") {
		p.pos += 2
		return true
	}
	if p.peek() == '\n' {
		p.pos++
		return true
	}
	return false
}

// skipTrivia consumes whitespace, comments and newlines and returns them.
func (p *tomlParser) skipTrivia() string {
	start := p.pos
	for {
		p.skipWhitespace()
		p.skipComment()
		if !p.skipNewline() {
			break
		}
	}
	return p.src[start:p.pos]
}

// lineTail consumes whitespace and a comment up to and including the line
// ending, returning the text before the line ending.
func (p *tomlParser) lineTail() string {
	start := p.pos
	p.skipWhitespace()
	p.skipComment()
	tail := p.src[start:p.pos]
	p.skipNewline()
	return tail
}

func (p *tomlParser) document() (*tomlDocument, error) {
	root := &tomlTable{}
	current := &tomlTable{}
	type header struct {
		path  []*tomlKey
		key   *tomlKey
		array bool
	}
	var open *header
	position := 0
	finish := func() error {
		if open == nil {
			root = current
			return nil
		}
		parent, err := tomlDescend(root, open.path, false)
		if err != nil {
			return err
		}
		if open.array {
			entry := parent.find(open.key.name)
			if entry == nil {
				entry = &tomlEntry{key: open.key, item: &tomlItem{kind: tomlItemArrayOfTables}}
				parent.entries = append(parent.entries, entry)
			}
			if entry.item.kind != tomlItemArrayOfTables {
				return p.errorf("duplicate key")
			}
			entry.item.tables = append(entry.item.tables, current)
			return nil
		}
		parent.entries = append(parent.entries, &tomlEntry{key: open.key, item: tomlTableItem(current)})
		return nil
	}
	for {
		trailing := p.skipTrivia()
		if p.eof() {
			if err := finish(); err != nil {
				return nil, err
			}
			return &tomlDocument{root: root, trailing: trailing}, nil
		}
		if p.peek() == '[' {
			if err := finish(); err != nil {
				return nil, err
			}
			array := p.hasPrefix("[[")
			if array {
				p.pos += 2
			} else {
				p.pos++
			}
			leafPrefix := p.skipWhitespace()
			keys, err := p.keyPath()
			if err != nil {
				return nil, err
			}
			leafSuffix := p.skipWhitespace()
			closer := "]"
			if array {
				closer = "]]"
			}
			if !p.hasPrefix(closer) {
				return nil, p.errorf("expected %s", closer)
			}
			p.pos += len(closer)
			suffix := p.lineTail()
			key := keys[len(keys)-1]
			key.leaf = tomlDecor{prefix: tomlRaw(leafPrefix), suffix: tomlRaw(leafSuffix)}
			open = &header{path: keys[:len(keys)-1], key: key, array: array}
			current = &tomlTable{}
			if !array {
				parent, err := tomlDescend(root, open.path, false)
				if err != nil {
					return nil, err
				}
				if existing := parent.find(key.name); existing != nil {
					parent.remove(key.name)
					table := existing.item.asTable()
					if table == nil || !table.implicit || table.dotted {
						return nil, p.errorf("duplicate key")
					}
					current = table
				}
			}
			position++
			current.decor = tomlDecor{prefix: tomlRaw(trailing), suffix: tomlRaw(suffix)}
			current.implicit = false
			current.position, current.hasPosition = position, true
			continue
		}

		keys, err := p.keyPath()
		if err != nil {
			return nil, err
		}
		keySuffix := p.skipWhitespace()
		if p.peek() != '=' {
			return nil, p.errorf("expected `=`")
		}
		p.pos++
		valuePrefix := p.skipWhitespace()
		value, err := p.value()
		if err != nil {
			return nil, err
		}
		value.decor = tomlDecor{prefix: tomlRaw(valuePrefix), suffix: tomlRaw(p.lineTail())}
		key := keys[len(keys)-1]
		key.leaf = tomlDecor{prefix: tomlRaw(trailing), suffix: tomlRaw(keySuffix)}
		parent, err := tomlDescend(current, keys[:len(keys)-1], len(keys) > 1)
		if err != nil {
			return nil, err
		}
		if parent.find(key.name) != nil {
			return nil, p.errorf("duplicate key")
		}
		parent.entries = append(parent.entries, &tomlEntry{key: key, item: tomlValueItem(value)})
	}
}

// tomlDescend is toml_edit's descend_path: missing tables are created
// implicit, and an array of tables resolves to its last element.
func tomlDescend(table *tomlTable, path []*tomlKey, dotted bool) (*tomlTable, error) {
	for _, key := range path {
		entry := table.find(key.name)
		if entry == nil {
			created := &tomlTable{implicit: true, dotted: dotted}
			table.entries = append(table.entries, &tomlEntry{key: key, item: tomlTableItem(created)})
			table = created
			continue
		}
		switch entry.item.kind {
		case tomlItemArrayOfTables:
			table = entry.item.tables[len(entry.item.tables)-1]
		case tomlItemTable:
			child := entry.item.table
			if dotted && child.implicit {
				child.dotted = true
			}
			if dotted && !child.implicit {
				return nil, fmt.Errorf("TOML parse error: duplicate key")
			}
			table = child
		default:
			return nil, fmt.Errorf("TOML parse error: cannot extend value with a dotted key")
		}
	}
	return table, nil
}

// keyPath parses a possibly dotted key. Whitespace around the dots becomes
// each key's dotted decor; whitespace outside the path is left to the caller.
func (p *tomlParser) keyPath() ([]*tomlKey, error) {
	var keys []*tomlKey
	prefix := ""
	for {
		key, err := p.simpleKey()
		if err != nil {
			return nil, err
		}
		key.dotted = tomlDecor{prefix: tomlRaw(prefix), suffix: tomlRaw("")}
		keys = append(keys, key)
		mark := p.pos
		suffix := p.skipWhitespace()
		if p.peek() != '.' {
			p.pos = mark
			return keys, nil
		}
		key.dotted.suffix = tomlRaw(suffix)
		p.pos++
		prefix = p.skipWhitespace()
	}
}

func isTomlBareKeyByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || b == '-' || b == '_'
}

func (p *tomlParser) simpleKey() (*tomlKey, error) {
	start := p.pos
	switch p.peek() {
	case '"', '\'':
		decoded, err := p.stringLiteral()
		if err != nil {
			return nil, err
		}
		return &tomlKey{name: decoded, repr: p.src[start:p.pos], hasRepr: true}, nil
	}
	for !p.eof() && isTomlBareKeyByte(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		return nil, p.errorf("expected a key")
	}
	raw := p.src[start:p.pos]
	return &tomlKey{name: raw, repr: raw, hasRepr: true}, nil
}

func (p *tomlParser) value() (*tomlValue, error) {
	start := p.pos
	switch p.peek() {
	case '"', '\'':
		decoded, err := p.stringLiteral()
		if err != nil {
			return nil, err
		}
		return &tomlValue{kind: tomlString, str: decoded, repr: p.src[start:p.pos], hasRepr: true}, nil
	case '[':
		return p.array()
	case '{':
		return p.inlineTable()
	}
	isEnd := func(b byte) bool {
		return b == ' ' || b == '\t' || b == '\n' || b == '\r' || b == ',' || b == ']' || b == '}' || b == '#'
	}
	for !p.eof() && !isEnd(p.src[p.pos]) {
		p.pos++
	}
	// A date and a time may be separated by a single space.
	if token := p.src[start:p.pos]; len(token) == 10 && token[4] == '-' && token[7] == '-' &&
		p.pos+1 < len(p.src) && p.src[p.pos] == ' ' && p.src[p.pos+1] >= '0' && p.src[p.pos+1] <= '9' {
		p.pos++
		for !p.eof() && !isEnd(p.src[p.pos]) {
			p.pos++
		}
	}
	if p.pos == start {
		return nil, p.errorf("expected a value")
	}
	return &tomlValue{kind: tomlScalar, repr: p.src[start:p.pos], hasRepr: true}, nil
}

func (p *tomlParser) array() (*tomlValue, error) {
	array := &tomlValue{kind: tomlArray}
	p.pos++ // [
	for {
		prefix := p.skipTrivia()
		if p.peek() == ']' {
			p.pos++
			array.trailing = prefix
			return array, nil
		}
		elem, err := p.value()
		if err != nil {
			return nil, err
		}
		suffix := p.skipTrivia()
		elem.decor = tomlDecor{prefix: tomlRaw(prefix), suffix: tomlRaw(suffix)}
		array.elems = append(array.elems, elem)
		switch p.peek() {
		case ',':
			p.pos++
			array.trailingComma = true
		case ']':
			p.pos++
			array.trailingComma = false
			return array, nil
		default:
			return nil, p.errorf("expected `,` or `]`")
		}
	}
}

func (p *tomlParser) inlineTable() (*tomlValue, error) {
	value := newTomlInlineTable()
	table := value.inline
	p.pos++ // {
	for {
		prefix := p.skipTrivia()
		if p.peek() == '}' {
			p.pos++
			table.trailing = prefix
			return value, nil
		}
		keys, err := p.keyPath()
		if err != nil {
			return nil, err
		}
		keySuffix := p.skipTrivia()
		if p.peek() != '=' {
			return nil, p.errorf("expected `=`")
		}
		p.pos++
		valuePrefix := p.skipTrivia()
		elem, err := p.value()
		if err != nil {
			return nil, err
		}
		elem.decor = tomlDecor{prefix: tomlRaw(valuePrefix), suffix: tomlRaw(p.skipTrivia())}
		key := keys[len(keys)-1]
		key.leaf = tomlDecor{prefix: tomlRaw(prefix), suffix: tomlRaw(keySuffix)}
		parent, err := tomlDescend(table, keys[:len(keys)-1], len(keys) > 1)
		if err != nil {
			return nil, err
		}
		parent.entries = append(parent.entries, &tomlEntry{key: key, item: tomlValueItem(elem)})
		switch p.peek() {
		case ',':
			p.pos++
			table.trailingComma = true
		case '}':
			p.pos++
			table.trailingComma = false
			return value, nil
		default:
			return nil, p.errorf("expected `,` or `}`")
		}
	}
}

// stringLiteral consumes a basic, literal or multi-line string and returns
// its decoded value.
func (p *tomlParser) stringLiteral() (string, error) {
	quote := p.src[p.pos]
	triple := strings.Repeat(string(quote), 3)
	if p.hasPrefix(triple) {
		p.pos += 3
		start := p.pos
		for {
			end := strings.Index(p.src[p.pos:], triple)
			if end < 0 {
				return "", p.errorf("unterminated multi-line string")
			}
			p.pos += end
			if quote == '"' {
				// An escaped quote does not close the string.
				backslashes := 0
				for i := p.pos - 1; i >= start && p.src[i] == '\\'; i-- {
					backslashes++
				}
				if backslashes%2 == 1 {
					p.pos++
					continue
				}
			}
			break
		}
		// Up to two quotes may sit directly before the closing delimiter.
		p.pos += 3
		for extra := 0; extra < 2 && p.peek() == quote; extra++ {
			p.pos++
		}
		body := p.src[start : p.pos-3]
		if trimmed, ok := strings.CutPrefix(body, "\r\n"); ok {
			body = trimmed
		} else {
			body = strings.TrimPrefix(body, "\n")
		}
		if quote == '\'' {
			return body, nil
		}
		return decodeTomlBasic(body, true)
	}
	p.pos++
	start := p.pos
	for !p.eof() && p.src[p.pos] != quote {
		if p.src[p.pos] == '\n' {
			return "", p.errorf("unterminated string")
		}
		if quote == '"' && p.src[p.pos] == '\\' {
			p.pos++
		}
		p.pos++
	}
	if p.eof() {
		return "", p.errorf("unterminated string")
	}
	body := p.src[start:p.pos]
	p.pos++
	if quote == '\'' {
		return body, nil
	}
	return decodeTomlBasic(body, false)
}

func decodeTomlBasic(body string, multiline bool) (string, error) {
	if !strings.Contains(body, "\\") {
		return body, nil
	}
	var out strings.Builder
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\\' {
			out.WriteByte(c)
			continue
		}
		i++
		if i >= len(body) {
			return "", fmt.Errorf("TOML parse error: invalid escape sequence")
		}
		switch body[i] {
		case 'b':
			out.WriteByte('\b')
		case 't':
			out.WriteByte('\t')
		case 'n':
			out.WriteByte('\n')
		case 'f':
			out.WriteByte('\f')
		case 'r':
			out.WriteByte('\r')
		case 'e':
			out.WriteByte(0x1b)
		case '"':
			out.WriteByte('"')
		case '\\':
			out.WriteByte('\\')
		case 'x', 'u', 'U':
			width := map[byte]int{'x': 2, 'u': 4, 'U': 8}[body[i]]
			if i+width >= len(body) {
				return "", fmt.Errorf("TOML parse error: invalid unicode escape")
			}
			code, err := strconv.ParseUint(body[i+1:i+1+width], 16, 32)
			if err != nil {
				return "", fmt.Errorf("TOML parse error: invalid unicode escape")
			}
			out.WriteRune(rune(code))
			i += width
		case ' ', '\t', '\n', '\r':
			if !multiline {
				return "", fmt.Errorf("TOML parse error: invalid escape sequence")
			}
			// A line-ending backslash trims whitespace up to the next
			// non-whitespace character.
			for i < len(body) && (body[i] == ' ' || body[i] == '\t' || body[i] == '\n' || body[i] == '\r') {
				i++
			}
			i--
		default:
			return "", fmt.Errorf("TOML parse error: invalid escape sequence")
		}
	}
	return out.String(), nil
}

// ---------------------------------------------------------------------------
// Encoding.

const (
	tomlDefaultTablePrefix = "\n"
)

func (d *tomlDocument) String() string {
	var out strings.Builder
	type visited struct {
		position int
		table    *tomlTable
		path     []*tomlKey
		array    bool
	}
	var tables []visited
	last := 0
	var walk func(table *tomlTable, path []*tomlKey, array bool)
	walk = func(table *tomlTable, path []*tomlKey, array bool) {
		if !table.dotted {
			if table.hasPosition {
				last = table.position
			}
			tables = append(tables, visited{last, table, append([]*tomlKey(nil), path...), array})
		}
		for _, entry := range table.entries {
			switch entry.item.kind {
			case tomlItemTable:
				walk(entry.item.table, append(path, entry.key), false)
			case tomlItemArrayOfTables:
				for _, child := range entry.item.tables {
					walk(child, append(path, entry.key), true)
				}
			}
		}
	}
	walk(d.root, nil, false)
	sort.SliceStable(tables, func(i, j int) bool {
		a, b := tables[i], tables[j]
		if (len(a.path) != 0) != (len(b.path) != 0) {
			return len(a.path) == 0
		}
		return a.position < b.position
	})
	first := true
	for _, visit := range tables {
		encodeTomlTable(&out, visit.table, visit.path, visit.array, &first)
	}
	out.WriteString(d.trailing)
	// toml_edit drops carriage returns from every piece of source text it
	// re-emits; generated strings escape theirs, so none of those are lost.
	return strings.ReplaceAll(out.String(), "\r", "")
}

type tomlKeyValue struct {
	path  []*tomlKey
	value *tomlValue
}

// values is Table::get_values: dotted tables flatten into key paths.
func (t *tomlTable) values() []tomlKeyValue {
	var out []tomlKeyValue
	var walk func(table *tomlTable, path []*tomlKey)
	walk = func(table *tomlTable, path []*tomlKey) {
		for _, entry := range table.entries {
			next := append(append([]*tomlKey(nil), path...), entry.key)
			switch entry.item.kind {
			case tomlItemTable:
				if entry.item.table.dotted {
					walk(entry.item.table, next)
				}
			case tomlItemValue:
				value := entry.item.value
				if value.kind == tomlInlineTable && value.inline.dotted {
					walk(value.inline, next)
				} else {
					out = append(out, tomlKeyValue{next, value})
				}
			}
		}
	}
	walk(t, nil)
	return out
}

func encodeTomlTable(out *strings.Builder, table *tomlTable, path []*tomlKey, array bool, first *bool) {
	children := table.values()
	switch {
	case len(path) == 0:
		if len(children) != 0 {
			*first = false
		}
	case array || !(table.implicit && len(children) == 0):
		defaultPrefix := tomlDefaultTablePrefix
		if *first {
			*first = false
			defaultPrefix = ""
		}
		leaf := path[len(path)-1].leaf
		keyDecor := leaf
		if leaf.prefix != nil && strings.Contains(*leaf.prefix, "\n") {
			out.WriteString(*leaf.prefix)
			keyDecor = tomlDecor{}
		}
		out.WriteString(decorOr(table.decor.prefix, defaultPrefix))
		if array {
			out.WriteString("[[")
		} else {
			out.WriteString("[")
		}
		encodeTomlKeyPath(out, path, "", "", keyDecor)
		if array {
			out.WriteString("]]")
		} else {
			out.WriteString("]")
		}
		out.WriteString(decorOr(table.decor.suffix, ""))
		out.WriteString("\n")
	}
	for _, child := range children {
		encodeTomlKeyPath(out, child.path, "", " ", child.path[len(child.path)-1].leaf)
		out.WriteString("=")
		encodeTomlValue(out, child.value, " ", "")
		out.WriteString("\n")
	}
}

func encodeTomlKeyPath(out *strings.Builder, path []*tomlKey, defaultPrefix, defaultSuffix string, leaf tomlDecor) {
	for i, key := range path {
		if i == 0 {
			out.WriteString(decorOr(leaf.prefix, defaultPrefix))
		} else {
			out.WriteString(".")
			out.WriteString(decorOr(key.dotted.prefix, ""))
		}
		out.WriteString(key.display())
		if i+1 == len(path) {
			out.WriteString(decorOr(leaf.suffix, defaultSuffix))
		} else {
			out.WriteString(decorOr(key.dotted.suffix, ""))
		}
	}
}

func encodeTomlValue(out *strings.Builder, value *tomlValue, defaultPrefix, defaultSuffix string) {
	out.WriteString(decorOr(value.decor.prefix, defaultPrefix))
	switch value.kind {
	case tomlString:
		if value.hasRepr {
			out.WriteString(value.repr)
		} else {
			out.WriteString(tomlDefaultStringRepr(value.str))
		}
	case tomlScalar:
		out.WriteString(value.repr)
	case tomlArray:
		out.WriteString("[")
		for i, elem := range value.elems {
			if i == 0 {
				encodeTomlValue(out, elem, "", "")
			} else {
				out.WriteString(",")
				encodeTomlValue(out, elem, " ", "")
			}
		}
		if value.trailingComma && len(value.elems) != 0 {
			out.WriteString(",")
		}
		out.WriteString(value.trailing)
		out.WriteString("]")
	case tomlInlineTable:
		out.WriteString("{")
		children := value.inline.values()
		for i, child := range children {
			if i != 0 {
				out.WriteString(",")
			}
			encodeTomlKeyPath(out, child.path, " ", " ", child.path[len(child.path)-1].leaf)
			out.WriteString("=")
			if i == len(children)-1 {
				encodeTomlValue(out, child.value, " ", " ")
			} else {
				encodeTomlValue(out, child.value, " ", "")
			}
		}
		if value.inline.trailingComma && len(children) != 0 {
			out.WriteString(",")
		}
		out.WriteString(value.inline.trailing)
		out.WriteString("}")
	}
	out.WriteString(decorOr(value.decor.suffix, defaultSuffix))
}

// display is `value.to_string()`: the value with the default empty decor.
func (v *tomlValue) display() string {
	var out strings.Builder
	encodeTomlValue(&out, v, "", "")
	return strings.ReplaceAll(out.String(), "\r", "")
}

// tomlDefaultKeyRepr is toml_writer's TomlKeyBuilder::as_default.
func tomlDefaultKeyRepr(name string) string {
	bare := name != ""
	single, double, escape, codes := false, false, false, false
	for i := 0; i < len(name); i++ {
		b := name[i]
		if !isTomlBareKeyByte(b) {
			bare = false
		}
		switch {
		case b == '\'':
			single = true
		case b == '"':
			double = true
		case b == '\\':
			escape = true
		case b == '\t':
		case b <= 0x1f || b == 0x7f:
			codes = true
		}
	}
	switch {
	case bare:
		return name
	case !codes && !escape && !double:
		return `"` + name + `"`
	case !codes && !single:
		return "'" + name + "'"
	}
	return writeTomlEscaped(name, false, false)
}

// tomlDefaultStringRepr is toml_writer's TomlStringBuilder::as_default.
func tomlDefaultStringRepr(s string) string {
	subset := true
	for i := 0; i < len(s); i++ {
		b := s[i]
		if !isTomlBareKeyByte(b) && b != '.' && b != '/' && b != ' ' && b != ':' {
			subset = false
			break
		}
	}
	if subset {
		return `"` + s + `"`
	}
	maxSingle, maxDouble, runSingle, runDouble := 0, 0, 0, 0
	escape, codes, newline := false, false, false
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '\'' {
			runSingle++
			maxSingle = max(maxSingle, runSingle)
		} else {
			runSingle = 0
		}
		if b == '"' {
			runDouble++
			maxDouble = max(maxDouble, runDouble)
		} else {
			runDouble = 0
		}
		switch {
		case b == '\\':
			escape = true
		case b == '\t':
		case b == '\n':
			newline = true
		case b <= 0x1f || b == 0x7f:
			codes = true
		}
	}
	switch {
	case !codes && !escape && maxDouble == 0 && !newline:
		return writeTomlEscaped(s, false, false)
	case !codes && maxSingle == 0 && !newline:
		return "'" + s + "'"
	case !codes && !escape && maxDouble <= 2:
		return writeTomlEscaped(s, true, newline)
	case !codes && maxSingle <= 2:
		if newline {
			return "'''\n" + s + "'''"
		}
		return "'''" + s + "'''"
	case newline:
		return writeTomlEscaped(s, true, newline)
	}
	return writeTomlEscaped(s, false, false)
}

// writeTomlEscaped renders a basic or multi-line basic string.
func writeTomlEscaped(s string, multiline, newline bool) string {
	var out strings.Builder
	delimiter := `"`
	maxQuotes := 0
	if multiline {
		delimiter = `"""`
		maxQuotes = 2
	}
	out.WriteString(delimiter)
	if multiline && newline {
		out.WriteString("\n")
	}
	quotes := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '"' {
			quotes++
			if quotes > maxQuotes {
				out.WriteString(`\"`)
				quotes = 0
				continue
			}
			out.WriteByte(b)
			continue
		}
		quotes = 0
		switch {
		case b == 0x8:
			out.WriteString(`\b`)
		case b == 0x9:
			out.WriteString(`\t`)
		case b == 0xa && !multiline:
			out.WriteString(`\n`)
		case b == 0xa:
			out.WriteByte(b)
		case b == 0xc:
			out.WriteString(`\f`)
		case b == 0xd:
			out.WriteString(`\r`)
		case b == 0x5c:
			out.WriteString(`\\`)
		case b <= 0x1f || b == 0x7f:
			fmt.Fprintf(&out, "\\u%04X", b)
		default:
			out.WriteByte(b)
		}
	}
	out.WriteString(delimiter)
	return out.String()
}
