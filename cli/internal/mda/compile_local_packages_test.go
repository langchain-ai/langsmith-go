package mda

// Port of the unit tests in crates/mda/src/compile/local_packages.rs.
//
// This file holds the npm (`file:` / `link:`) side;
// compile_local_packages_python_test.go holds the uv_path_sources tests.

import (
	"slices"
	"testing"
)

func TestEscapesRootCountsParentSegmentsFromTheImportingFile(t *testing.T) {
	cases := []struct {
		depth     int
		specifier string
		want      bool
	}{
		{0, "../dep/helper", true},
		{1, "../helper", false},
		{1, "../../dep", true},
		{0, "./local", false},
		{0, "zod", false},
	}
	for _, tc := range cases {
		if got := escapesRoot(tc.depth, tc.specifier); got != tc.want {
			t.Errorf("escapesRoot(%d, %q) = %v, want %v", tc.depth, tc.specifier, got, tc.want)
		}
	}
}

func TestTypescriptImportsOutsideRootSkipsTypeOnlyImports(t *testing.T) {
	source := "import { a } from \"../../shared/a\";\n" +
		"import type { B } from \"../../shared/b\";\n" +
		"export * from \"../../shared/c\";\n" +
		"export type { D } from \"../../shared/d\";\n" +
		"import { e } from \"../e\";\n"
	got := typescriptImportsOutsideRoot(source, "tools/search.ts")
	want := []string{"../../shared/a", "../../shared/c"}
	if !slices.Equal(got, want) {
		t.Errorf("typescriptImportsOutsideRoot = %q, want %q", got, want)
	}
}

func TestIsVendoredPathSkipsInstallsCachesAndEnvFiles(t *testing.T) {
	cases := []struct {
		rel  string
		want bool
	}{
		{"src/index.ts", true},
		{"dist/index.js", true},
		{"node_modules/zod/index.js", false},
		{"pkg/__pycache__/a.pyc", false},
		{".env", false},
	}
	for _, tc := range cases {
		if got := IsVendoredPath(tc.rel); got != tc.want {
			t.Errorf("IsVendoredPath(%q) = %v, want %v", tc.rel, got, tc.want)
		}
	}
}
