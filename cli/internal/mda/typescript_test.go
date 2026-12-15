package mda

// Port of the tests in crates/mda/src/typescript.rs.
//
// The Rust CLI parses with oxc; this one parses with tree-sitter, which has no
// diagnostics of its own and no semantic checks. Two Rust cases therefore
// differ here, and say so where they do.

import (
	"reflect"
	"strings"
	"testing"
)

// bailoutSource has a syntax error on its second line.
const bailoutSource = "export const agent = defineDeepAgent({ name: \"x\" });\nconst b = ;\n"

func TestParseTypeScriptAcceptsCleanTypeScript(t *testing.T) {
	file, err := parseTypeScript("export const agent = 1;\n", "agent.ts")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(file.statements()); got != 1 {
		t.Fatalf("statements = %d", got)
	}
}

func TestStatementDeclaratorsFindAnExportedVariableDeclaration(t *testing.T) {
	file, err := parseTypeScript("export const agent = 1;\n", "agent.ts")
	if err != nil {
		t.Fatal(err)
	}
	declarators := statementDeclarators(file.statements()[0])
	if len(declarators) != 1 || declarators[0].name != "agent" {
		t.Fatalf("declarators = %+v", declarators)
	}
}

func TestParseTypeScriptRejectsASyntaxErrorWithItsPosition(t *testing.T) {
	_, err := parseTypeScript(bailoutSource, "agent.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.ts:2:11:") {
		t.Fatalf("err = %v", err)
	}
}

// oxc recovers from a duplicate modifier and reports it at 1:18. tree-sitter
// reads the second `public` as the field name and trips on `x`, so the file is
// rejected all the same, one token later.
func TestParseTypeScriptRejectsARecoveredSyntaxError(t *testing.T) {
	_, err := parseTypeScript("class A { public public x = 1; }\n", "agent.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.ts:1:") {
		t.Fatalf("err = %v", err)
	}
}

func TestParseTypeScriptRecoveredKeepsTheTreeAndStaysQuiet(t *testing.T) {
	file, err := parseTypeScriptRecovered(bailoutSource, "agent.ts")
	if err != nil {
		t.Fatal(err)
	}
	// Unlike oxc, which returns an empty program after bailing out, the
	// statements before the error survive.
	declarators := statementDeclarators(file.statements()[0])
	if len(declarators) != 1 || declarators[0].name != "agent" {
		t.Fatalf("declarators = %+v", declarators)
	}
}

// oxc appends "(and N more errors)". tree-sitter reports no count, so the
// message names the first error only.
func TestSyntaxErrorNamesTheFirstErrorOnly(t *testing.T) {
	_, err := parseTypeScript("const a = ;\nconst b = ;\n", "agent.ts")
	if err == nil || err.Error() != "failed to parse agent.ts:1:11: syntax error" {
		t.Fatalf("err = %v", err)
	}
}

func TestParseTypeScriptUsesTheTSXGrammarForTSXFiles(t *testing.T) {
	source := "export const view = <div className=\"a\">{1}</div>;\n"
	if _, err := parseTypeScript(source, "agent.tsx"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseTypeScript("export const x = <T,>(v: T) => v;\n", "agent.ts"); err != nil {
		t.Fatal(err)
	}
}

func TestLineColumnCountsFromOne(t *testing.T) {
	for _, tc := range []struct{ offset, line, column int }{{0, 1, 1}, {3, 2, 1}, {4, 2, 2}} {
		if line, column := lineColumn("ab\ncd", tc.offset); line != tc.line || column != tc.column {
			t.Fatalf("offset %d = %d:%d", tc.offset, line, column)
		}
	}
}

func TestCookJSString(t *testing.T) {
	for raw, want := range map[string]string{
		`plain`:        "plain",
		`a\nb\t\\\'\"`: "a\nb\t\\'\"",
		`\x41B\u{43}`:  "ABC",
		`😀`:            "😀",
		"a\\\nb":       "ab",
		`\0`:           "\x00",
	} {
		if got, ok := cookJSString(raw); !ok || got != want {
			t.Errorf("%q = %q, %v; want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{`\uD800`, `\uDC00`, `\uD800x`} {
		if got, ok := cookJSString(raw); ok {
			t.Errorf("%q = %q; a lone surrogate has no string value", raw, got)
		}
	}
}

func TestFormatJSNumber(t *testing.T) {
	for value, want := range map[float64]string{2: "2", 1e-7: "0.0000001", 1e21: "1000000000000000000000", 1.5: "1.5"} {
		if got := formatJSNumber(value); got != want {
			t.Errorf("%v = %q, want %q", value, got, want)
		}
	}
}

func TestCollectManagedExportBindings(t *testing.T) {
	file, err := parseTypeScript("import { defineDeepAgent, channels as ch, other } from \"managed-deepagents\";\n"+
		"import * as mda from \"managed-deepagents/channels\";\n"+
		"import * as fs from \"node:fs\";\n"+
		"import { channels as unrelated } from \"elsewhere\";\n", "agent.ts")
	if err != nil {
		t.Fatal(err)
	}
	// Aliases are collected from any module; only namespaces need the package.
	bindings := collectManagedExportBindings(file.statements(), "channels")
	if !reflect.DeepEqual(bindings.Aliases, map[string]bool{"channels": true, "ch": true, "unrelated": true}) {
		t.Errorf("aliases = %v", bindings.Aliases)
	}
	if !reflect.DeepEqual(bindings.Namespaces, map[string]bool{"mda": true}) {
		t.Errorf("namespaces = %v", bindings.Namespaces)
	}
}
