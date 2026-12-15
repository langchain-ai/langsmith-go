package mda

// Port of crates/mda/src/typescript.rs: shared TypeScript / TSX parsing.
//
// The Rust CLI parses with oxc and walks its typed AST. This port parses with
// gotreesitter (a pure-Go tree-sitter runtime) and walks the concrete syntax
// tree through the small typed view below, which exposes the same questions
// the oxc code asks: a statement's variable declarators, an object literal's
// properties and their static keys, a call's callee and arguments, and the
// cooked value of string and template literals.
//
// Two differences from oxc are inherent to the parser:
//   - A syntax error has no parser-written message; it is reported as
//     "syntax error" at the position of the first error.
//   - tree-sitter checks syntax only. Sources oxc rejects for an early error
//     that is not a grammar error (a duplicate `const`, say) parse here.

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/odvcencio/gotreesitter"
	tsxgrammar "github.com/odvcencio/gotreesitter/grammars/tsx"
	tsgrammar "github.com/odvcencio/gotreesitter/grammars/typescript"
)

// tsNode is one syntax node together with the file it belongs to.
type tsNode struct {
	n *gotreesitter.Node
	f *tsFile
}

// tsFile is a parsed TypeScript or TSX source.
type tsFile struct {
	src  []byte
	lang *gotreesitter.Language
	root *gotreesitter.Node
}

func (f *tsFile) node(n *gotreesitter.Node) tsNode { return tsNode{n: n, f: f} }

func (n tsNode) ok() bool     { return n.n != nil }
func (n tsNode) kind() string { return n.n.Type(n.f.lang) }
func (n tsNode) text() string { return n.n.Text(n.f.src) }

func (n tsNode) is(kinds ...string) bool {
	if !n.ok() {
		return false
	}
	kind := n.kind()
	for _, candidate := range kinds {
		if kind == candidate {
			return true
		}
	}
	return false
}

// field is the child bound to a grammar field, or a zero node.
func (n tsNode) field(name string) tsNode {
	if !n.ok() {
		return tsNode{}
	}
	return n.f.node(n.n.ChildByFieldName(name, n.f.lang))
}

// named is the node's named children, comments excluded.
func (n tsNode) named() []tsNode {
	if !n.ok() {
		return nil
	}
	out := make([]tsNode, 0, n.n.NamedChildCount())
	for i := 0; i < n.n.NamedChildCount(); i++ {
		child := n.f.node(n.n.NamedChild(i))
		if child.is("comment") {
			continue
		}
		out = append(out, child)
	}
	return out
}

// firstNamed is the first named child that is not a comment.
func (n tsNode) firstNamed() tsNode {
	if children := n.named(); len(children) > 0 {
		return children[0]
	}
	return tsNode{}
}

// statements is the top-level statements of the program.
func (f *tsFile) statements() []tsNode { return f.node(f.root).named() }

// parseTypeScript parses source as TypeScript (or TSX when fileName ends with
// ".tsx"), rejecting any source the parser reported a syntax error for.
//
// A tree with an error in it stops reflecting what the author wrote. Deriving
// deploy configuration from such a tree is worse than failing: a stray brace in
// agent.ts takes the `agent` declarator with it, so a `name` that is plainly in
// the file reads as missing. The first error is reported with its position
// instead.
func parseTypeScript(source, fileName string) (*tsFile, error) {
	file, err := parseTypeScriptRecovered(source, fileName)
	if err != nil {
		return nil, err
	}
	if err := file.syntaxError(fileName); err != nil {
		return nil, err
	}
	return file, nil
}

// parseTypeScriptRecovered parses source keeping whatever the parser
// recovered, for callers that only rewrite source text. Callers must treat a
// missing construct as "not found here", never as "not authored".
func parseTypeScriptRecovered(source, fileName string) (*tsFile, error) {
	lang := tsgrammar.Language()
	if strings.HasSuffix(fileName, ".tsx") {
		lang = tsxgrammar.Language()
	}
	src := []byte(source)
	tree, err := gotreesitter.NewParser(lang).Parse(src)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", fileName, err)
	}
	return &tsFile{src: src, lang: lang, root: tree.RootNode()}, nil
}

// syntaxError renders the first syntax error as `failed to parse
// <file>:<line>:<column>: syntax error`, or nil when parsing was clean.
func (f *tsFile) syntaxError(fileName string) error {
	if !f.root.HasErrorOrMissing() {
		return nil
	}
	offset, found := f.firstErrorOffset(f.root)
	if !found {
		return fmt.Errorf("failed to parse %s: syntax error", fileName)
	}
	line, column := lineColumn(string(f.src), offset)
	return fmt.Errorf("failed to parse %s:%d:%d: syntax error", fileName, line, column)
}

// firstErrorOffset is the byte offset of the first error in source order. A
// missing token is reported where it should have been. An error node covers the
// tokens the parser had to skip, so the token it could not place is the one
// after it; the error is reported there unless the node runs to the end.
func (f *tsFile) firstErrorOffset(node *gotreesitter.Node) (int, bool) {
	if node.IsMissing() {
		return int(node.StartByte()), true
	}
	if node.IsError() {
		end := int(node.EndByte())
		for end < len(f.src) && isJSWhitespace(f.src[end]) {
			end++
		}
		if end >= len(f.src) {
			return int(node.StartByte()), true
		}
		return end, true
	}
	if !node.HasErrorOrMissing() {
		return 0, false
	}
	for i := 0; i < node.ChildCount(); i++ {
		if offset, found := f.firstErrorOffset(node.Child(i)); found {
			return offset, true
		}
	}
	return 0, false
}

func isJSWhitespace(b byte) bool { return b == ' ' || b == '\t' || b == '\n' || b == '\r' }

// lineColumn is the 1-based line and column (counting characters) of byte
// offset in source.
func lineColumn(source string, offset int) (line, column int) {
	line, column = 1, 1
	for index, character := range source {
		if index >= offset {
			break
		}
		if character == '\n' {
			line++
			column = 1
		} else {
			column++
		}
	}
	return line, column
}

// tsDeclarator is one `name = init` of a variable declaration. name is ""
// for a destructuring pattern; init is a zero node when there is none.
type tsDeclarator struct {
	name string
	init tsNode
}

// statementDeclarators is the declarators a statement introduces, whether it
// is exported (`export const ...`) or a plain top-level declaration.
func statementDeclarators(statement tsNode) []tsDeclarator {
	declaration := statement
	if statement.is("export_statement") {
		declaration = statement.field("declaration")
	}
	if !declaration.is("lexical_declaration", "variable_declaration") {
		return nil
	}
	var out []tsDeclarator
	for _, child := range declaration.named() {
		if !child.is("variable_declarator") {
			continue
		}
		declarator := tsDeclarator{init: child.field("value")}
		if name := child.field("name"); name.is("identifier") {
			declarator.name = name.text()
		}
		out = append(out, declarator)
	}
	return out
}

// collectStringBindings collects every binding in body whose initializer is a
// static string, keyed by binding name. Later declarations win, which is good
// enough for best-effort resolution of string references (agent `model`,
// `name`, …).
func collectStringBindings(body []tsNode) map[string]string {
	bindings := map[string]string{}
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == "" || !declarator.init.ok() {
				continue
			}
			if value, ok := staticStringExpression(declarator.init); ok {
				bindings[declarator.name] = value
			}
		}
	}
	return bindings
}

// staticStringExpression is the string value of an expression that is a plain
// string literal or a no-substitution template literal.
func staticStringExpression(expression tsNode) (string, bool) {
	switch {
	case expression.is("string"):
		return cookedString(expression)
	case expression.is("template_string"):
		return singleQuasi(expression)
	}
	return "", false
}

// singleQuasi is the cooked text of a template literal without substitutions.
func singleQuasi(template tsNode) (string, bool) {
	for _, child := range template.named() {
		if child.is("template_substitution") {
			return "", false
		}
	}
	return cookedString(template)
}

// cookedString is the value of a string or substitution-free template
// literal, with escapes applied. It fails for a lone surrogate, which has no
// UTF-8 form.
func cookedString(literal tsNode) (string, bool) {
	var raw strings.Builder
	for _, child := range literal.named() {
		raw.WriteString(child.text())
	}
	return cookJSString(raw.String())
}

// cookJSString applies JavaScript string escapes to raw.
func cookJSString(raw string) (string, bool) {
	if !strings.ContainsRune(raw, '\\') {
		return strings.ReplaceAll(raw, "\r\n", "\n"), true
	}
	var units []uint16
	appendRune := func(r rune) { units = utf16.AppendRune(units, r) }
	for i := 0; i < len(raw); {
		if raw[i] != '\\' {
			r, size := utf8.DecodeRuneInString(raw[i:])
			appendRune(r)
			i += size
			continue
		}
		i++
		if i >= len(raw) {
			return "", false
		}
		switch c := raw[i]; c {
		case 'n':
			appendRune('\n')
			i++
		case 't':
			appendRune('\t')
			i++
		case 'r':
			appendRune('\r')
			i++
		case 'b':
			appendRune('\b')
			i++
		case 'f':
			appendRune('\f')
			i++
		case 'v':
			appendRune('\v')
			i++
		case '0', '1', '2', '3', '4', '5', '6', '7':
			// `\0` is NUL; legacy octal escapes are read the same way.
			end := i
			for end < len(raw) && end < i+3 && raw[end] >= '0' && raw[end] <= '7' {
				end++
			}
			value, err := strconv.ParseUint(raw[i:end], 8, 16)
			if err != nil {
				return "", false
			}
			units = append(units, uint16(value))
			i = end
		case 'x':
			if i+3 > len(raw) {
				return "", false
			}
			value, err := strconv.ParseUint(raw[i+1:i+3], 16, 16)
			if err != nil {
				return "", false
			}
			units = append(units, uint16(value))
			i += 3
		case 'u':
			if i+1 < len(raw) && raw[i+1] == '{' {
				end := strings.IndexByte(raw[i:], '}')
				if end < 0 {
					return "", false
				}
				value, err := strconv.ParseUint(raw[i+2:i+end], 16, 32)
				if err != nil || value > utf8.MaxRune {
					return "", false
				}
				appendRune(rune(value))
				i += end + 1
				break
			}
			if i+5 > len(raw) {
				return "", false
			}
			value, err := strconv.ParseUint(raw[i+1:i+5], 16, 16)
			if err != nil {
				return "", false
			}
			units = append(units, uint16(value))
			i += 5
		case '\r':
			// Line continuation.
			i++
			if i < len(raw) && raw[i] == '\n' {
				i++
			}
		case '\n':
			i++
		default:
			r, size := utf8.DecodeRuneInString(raw[i:])
			if r == ' ' || r == ' ' {
				i += size
				break
			}
			appendRune(r)
			i += size
		}
	}
	// A lone surrogate cannot be written as UTF-8.
	for i := 0; i < len(units); i++ {
		switch {
		case utf16.IsSurrogate(rune(units[i])) && units[i] < 0xDC00:
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				return "", false
			}
			i++
		case utf16.IsSurrogate(rune(units[i])):
			return "", false
		}
	}
	return string(utf16.Decode(units)), true
}

// jsNumber is the value of a numeric literal. BigInt literals are not numbers.
func jsNumber(literal tsNode) (float64, bool) {
	text := strings.ReplaceAll(literal.text(), "_", "")
	if text == "" || strings.HasSuffix(text, "n") {
		return 0, false
	}
	lower := strings.ToLower(text)
	for prefix, base := range map[string]int{"0x": 16, "0o": 8, "0b": 2} {
		if strings.HasPrefix(lower, prefix) {
			value, err := strconv.ParseUint(lower[2:], base, 64)
			if err != nil {
				return 0, false
			}
			return float64(value), true
		}
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// formatJSNumber renders a number the way the Rust CLI renders numeric object
// keys: the shortest decimal form, never exponent notation.
func formatJSNumber(value float64) string {
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// tsPropertyKind says what an object literal member is.
type tsPropertyKind int

const (
	// tsPropertyValue is `key: value` or the shorthand `key`.
	tsPropertyValue tsPropertyKind = iota
	// tsPropertyMethod is a method, getter or setter: present, never static.
	tsPropertyMethod
	// tsPropertySpread is `...expr`.
	tsPropertySpread
)

// tsProperty is one member of an object literal.
type tsProperty struct {
	kind tsPropertyKind
	// key is the static name, valid when hasKey is set. A computed key that is
	// not a literal, and a spread, have none.
	key    string
	hasKey bool
	// value is the property value (the identifier itself for a shorthand), or
	// the spread argument.
	value tsNode
}

// objectProperties is the members of an object literal in source order.
func objectProperties(object tsNode) []tsProperty {
	var out []tsProperty
	for _, member := range object.named() {
		switch {
		case member.is("pair"):
			property := tsProperty{kind: tsPropertyValue, value: member.field("value")}
			property.key, property.hasKey = staticPropertyName(member.field("key"))
			out = append(out, property)
		case member.is("shorthand_property_identifier"):
			out = append(out, tsProperty{kind: tsPropertyValue, key: member.text(), hasKey: true, value: member})
		case member.is("method_definition"):
			property := tsProperty{kind: tsPropertyMethod}
			property.key, property.hasKey = staticPropertyName(member.field("name"))
			out = append(out, property)
		case member.is("spread_element"):
			out = append(out, tsProperty{kind: tsPropertySpread, value: member.firstNamed()})
		default:
			// An object assignment pattern default (`{ a = 1 }`) only parses in
			// a destructuring position; treat anything else as unreadable.
			out = append(out, tsProperty{kind: tsPropertyMethod})
		}
	}
	return out
}

// staticPropertyName is the static name of a property key: an identifier, a
// string, a number in its decimal rendering, or a computed key that is one of
// those literals.
func staticPropertyName(key tsNode) (string, bool) {
	switch {
	case !key.ok():
		return "", false
	case key.is("property_identifier", "private_property_identifier"):
		return key.text(), true
	case key.is("string"):
		return cookedString(key)
	case key.is("template_string"):
		return singleQuasi(key)
	case key.is("number"):
		if value, ok := jsNumber(key); ok {
			return formatJSNumber(value), true
		}
		text := key.text()
		return strings.TrimSuffix(text, "n"), strings.HasSuffix(text, "n")
	case key.is("null"):
		return "null", true
	case key.is("computed_property_name"):
		inner := key.firstNamed()
		if inner.is("string", "template_string", "number", "null") {
			return staticPropertyName(inner)
		}
	}
	return "", false
}

// findProperty is the first member of object whose static key is name.
func findProperty(object tsNode, name string) (tsProperty, bool) {
	for _, property := range objectProperties(object) {
		if property.hasKey && property.key == name {
			return property, true
		}
	}
	return tsProperty{}, false
}

// ManagedExportBindings is the local aliases and namespace imports for a named
// export from `managed-deepagents`.
type ManagedExportBindings struct {
	// Aliases are local names bound to the named export (including aliases).
	Aliases map[string]bool
	// Namespaces are local names of `import * as ns from "…managed-deepagents…"`.
	Namespaces map[string]bool
}

// collectManagedExportBindings collects aliases for exportName plus
// managed-deepagents namespace imports. The canonical exportName always counts
// as an alias even when the import is omitted from a snippet under test.
func collectManagedExportBindings(body []tsNode, exportName string) ManagedExportBindings {
	bindings := ManagedExportBindings{
		Aliases:    map[string]bool{exportName: true},
		Namespaces: map[string]bool{},
	}
	for _, statement := range body {
		if !statement.is("import_statement") {
			continue
		}
		var clause tsNode
		for _, child := range statement.named() {
			if child.is("import_clause") {
				clause = child
			}
		}
		if !clause.ok() {
			continue
		}
		source, _ := cookedString(statement.field("source"))
		fromManaged := strings.Contains(source, "managed-deepagents")
		for _, part := range clause.named() {
			switch {
			case part.is("named_imports"):
				for _, specifier := range part.named() {
					if !specifier.is("import_specifier") {
						continue
					}
					imported := moduleExportName(specifier.field("name"))
					if imported != exportName {
						continue
					}
					local := imported
					if alias := specifier.field("alias"); alias.ok() {
						local = alias.text()
					}
					bindings.Aliases[local] = true
				}
			case part.is("namespace_import") && fromManaged:
				if local := part.firstNamed(); local.ok() {
					bindings.Namespaces[local.text()] = true
				}
			}
		}
	}
	return bindings
}

// moduleExportName is the identifier or string form of a module export name.
func moduleExportName(name tsNode) string {
	if name.is("string") {
		value, _ := cookedString(name)
		return value
	}
	if !name.ok() {
		return ""
	}
	return name.text()
}

// findAgentCall is the call that initializes the top-level `agent` binding.
func findAgentCall(body []tsNode) (tsNode, bool) {
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name != "agent" {
				continue
			}
			if declarator.init.is("call_expression") {
				return declarator.init, true
			}
			return tsNode{}, false
		}
	}
	return tsNode{}, false
}

// isIdentifierNamed reports whether expression is the identifier name.
func isIdentifierNamed(expression tsNode, name string) bool {
	return expression.is("identifier") && expression.text() == name
}

// isDefineDeepAgentCallee reports whether call's callee is the identifier
// `defineDeepAgent`.
func isDefineDeepAgentCallee(call tsNode) bool {
	return isIdentifierNamed(call.field("function"), "defineDeepAgent")
}

// callArguments is the arguments of a call, spreads included.
func callArguments(call tsNode) []tsNode {
	return call.field("arguments").named()
}

// firstObjectArgument is the first object-literal argument of a call.
func firstObjectArgument(call tsNode) (tsNode, bool) {
	for _, argument := range callArguments(call) {
		if argument.is("object") {
			return argument, true
		}
	}
	return tsNode{}, false
}
