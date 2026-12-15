package mda

// Port of crates/mda/src/text_module.rs: resolve TypeScript "text module"
// imports at compile time.
//
// The text modules proposal lets a module import a file's raw contents as a
// string through an import attribute:
//
//	import systemPrompt from "./instructions.md" with { type: "text" };
//
// Not every runtime and bundler supports it, so the CLI resolves it ahead of
// time: it finds default imports carrying a `type: "text"` attribute, reads the
// referenced file, and rewrites the import into an inline `const` bound to a
// template literal. Only the matched import statements are rewritten; every
// other byte of the source is preserved. Backticks, `${` and backslashes in
// the inlined content are escaped.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// textModuleType is the import-attribute `type` value whose modules are
// inlined as raw text.
const textModuleType = "text"

// inlineTextModules inlines every text-module import found in source.
//
// fileName picks the TypeScript dialect (.tsx or .ts) and appears in error
// messages. resolveDir is the directory the importing file lives in, against
// which relative import specifiers are resolved.
//
// roots are the directories a text module may be read from: the project root
// and the local packages the build vendors. The inlined text is uploaded with
// the build, so an import that resolves anywhere else, by `..` or through a
// symlink, is refused rather than read (see textModulePath). The Rust CLI
// reads whatever the specifier names.
//
// Every TypeScript file in the project passes through here, so syntax errors
// are deliberately not reported: the file is copied verbatim and the language
// toolchain that compiles it produces the authoritative diagnostic.
func inlineTextModules(source, fileName, resolveDir string, roots []string) (string, error) {
	file, err := parseTypeScriptRecovered(source, fileName)
	if err != nil {
		return source, nil
	}
	var edits []textEdit
	for _, statement := range file.statements() {
		if !statement.is("import_statement") {
			continue
		}
		typeValue, ok := importAttributeType(statement)
		if !ok || typeValue != textModuleType {
			continue
		}
		specifier, ok := cookedString(statement.field("source"))
		if !ok {
			return "", fmt.Errorf("text-module import path in %s contains a lone surrogate", fileName)
		}
		local, ok := defaultImportBinding(statement)
		if !ok {
			return "", fmt.Errorf(
				"text-module import of \"%s\" in %s must use a single default import, e.g. `import name from \"%s\" with { type: \"%s\" }`",
				specifier, fileName, specifier, textModuleType)
		}
		resolved, err := textModulePath(filepath.Join(resolveDir, filepath.FromSlash(specifier)), roots)
		var outside *textModuleOutsideError
		if errors.As(err, &outside) {
			return "", fmt.Errorf(
				"text module \"%s\" imported by %s resolves to %s, which is outside the project. "+
					"A text-module import can only read a file in the project or in one of its local packages; move the file into the project",
				specifier, fileName, outside.path)
		}
		var contents []byte
		if err == nil {
			contents, err = os.ReadFile(resolved)
		}
		if err == nil && !utf8.Valid(contents) {
			err = fmt.Errorf("stream did not contain valid UTF-8")
		}
		if err != nil {
			return "", fmt.Errorf(
				"failed to inline text module \"%s\" imported by %s (resolved to %s): %w",
				specifier, fileName, rustJoin(resolveDir, specifier), err)
		}
		edits = append(edits, textEdit{
			start: int(statement.n.StartByte()),
			end:   consumeTrailingSemicolon(source, importStatementEnd(statement)),
			text:  fmt.Sprintf("const %s = `%s`;", local, escapeTemplateLiteral(string(contents))),
		})
	}
	if len(edits) == 0 {
		return source, nil
	}
	return applyTextEdits(source, edits), nil
}

// textModuleOutsideError says a text-module import resolves to path, outside
// every root it may be read from.
type textModuleOutsideError struct{ path string }

func (e *textModuleOutsideError) Error() string {
	return e.path + " is outside the project"
}

// textModulePath is the file to read for a text module at path: path with its
// symlinks resolved, which has to lie in one of roots once theirs are
// resolved too. Both sides are resolved so that a project reached through a
// symlink (macOS's /tmp, a linked checkout) still contains its own files,
// while a link inside the project that points out of it does not smuggle a
// file in. A path that cannot be resolved is returned with the error, for
// the caller's "failed to inline" message.
func textModulePath(path string, roots []string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	for _, root := range roots {
		if canonical, ok := canonicalize(root); ok && pathStartsWith(resolved, canonical) {
			return resolved, nil
		}
	}
	return "", &textModuleOutsideError{path: resolved}
}

// rustJoin is Path::join as it displays: the joined path, not cleaned.
func rustJoin(dir, rel string) string {
	if filepath.IsAbs(rel) {
		return rel
	}
	if dir == "" {
		return rel
	}
	if strings.HasSuffix(dir, string(filepath.Separator)) {
		return dir + rel
	}
	return dir + string(filepath.Separator) + rel
}

// importStatementEnd is the byte offset just past the import declaration.
// The statement node already covers a `;` that directly follows it.
func importStatementEnd(statement tsNode) int { return int(statement.n.EndByte()) }

// importAttributeType is the value of the first `type` entry of the import's
// `with { ... }` attributes.
func importAttributeType(statement tsNode) (string, bool) {
	for _, child := range statement.named() {
		if !child.is("import_attribute") {
			continue
		}
		for _, object := range child.named() {
			if !object.is("object") {
				continue
			}
			for _, pair := range object.named() {
				if !pair.is("pair") {
					continue
				}
				key := pair.field("key")
				name := key.text()
				if key.is("string") {
					name, _ = cookedString(key)
				}
				if name != "type" {
					continue
				}
				return cookedString(pair.field("value"))
			}
		}
	}
	return "", false
}

// defaultImportBinding is the binding name of a sole default import (`x` in
// `import x from "..."`). Named or namespace imports, several specifiers and
// side-effect imports have none.
func defaultImportBinding(statement tsNode) (string, bool) {
	var clause tsNode
	for _, child := range statement.named() {
		if child.is("import_clause") {
			clause = child
		}
	}
	if !clause.ok() {
		return "", false
	}
	var defaults []string
	others := 0
	for _, part := range clause.named() {
		switch {
		case part.is("identifier"):
			defaults = append(defaults, part.text())
		case part.is("named_imports"):
			for _, specifier := range part.named() {
				if specifier.is("import_specifier") {
					others++
				}
			}
			if len(part.named()) == 0 {
				// `import {} from` has a specifier list, an empty one.
				others++
			}
		default:
			others++
		}
	}
	if len(defaults) != 1 || others != 0 {
		return "", false
	}
	return defaults[0], true
}

// escapeTemplateLiteral escapes a raw string so it can be embedded inside a
// backtick template literal without changing its meaning. Backslashes first,
// so the escapes added after are not doubled.
func escapeTemplateLiteral(content string) string {
	content = strings.ReplaceAll(content, `\`, `\\`)
	content = strings.ReplaceAll(content, "`", "\\`")
	return strings.ReplaceAll(content, "${", `\${`)
}

// textEdit is a single non-overlapping replacement of source[start:end].
type textEdit struct {
	start, end int
	text       string
}

// applyTextEdits applies non-overlapping edits, right to left so earlier
// offsets stay valid.
func applyTextEdits(source string, edits []textEdit) string {
	slices.SortFunc(edits, func(a, b textEdit) int {
		if a.start != b.start {
			return a.start - b.start
		}
		return a.end - b.end
	})
	for index := len(edits) - 1; index >= 0; index-- {
		edit := edits[index]
		source = source[:edit.start] + edit.text + source[edit.end:]
	}
	return source
}

// consumeTrailingSemicolon is the byte offset just past an optional `;`
// following from, skipping only spaces and tabs (never newlines, to avoid
// swallowing the next statement).
func consumeTrailingSemicolon(source string, from int) int {
	index := from
	for index < len(source) && (source[index] == ' ' || source[index] == '\t') {
		index++
	}
	if index < len(source) && source[index] == ';' {
		return index + 1
	}
	return from
}
