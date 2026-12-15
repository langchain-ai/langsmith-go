package mda

// Port of the uv_path_sources tests (pyproject `[tool.uv.sources]`) in
// crates/mda/src/compile/local_packages.rs.

import (
	"slices"
	"testing"
)

func TestUvPathSourcesSkipsSourcesOutsideProjectDependencies(t *testing.T) {
	sources, err := uvPathSources("[project]\n" +
		"dependencies = [\"My_Dep[fast]>=1\"]\n" +
		"\n" +
		"[dependency-groups]\n" +
		"dev = [\"dev-tool\"]\n" +
		"\n" +
		"[tool.uv.sources]\n" +
		"my-dep = { path = \"../dep\" }\n" +
		"dev-tool = { path = \"../dev-tool\" }\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []declaredLocalPath{{name: "my-dep", path: "../dep"}}; !slices.Equal(sources, want) {
		t.Errorf("uvPathSources = %+v, want %+v", sources, want)
	}
}

func TestUvPathSourcesReadsOnlyPathSources(t *testing.T) {
	sources, err := uvPathSources("[project]\n" +
		"dependencies = [\"my-dep\", \"other\"]\n" +
		"\n" +
		"[tool.uv.sources]\n" +
		"my-dep = { path = \"../dep\", editable = true }\n" +
		"other = { git = \"https://example.com/other\" }\n")
	if err != nil {
		t.Fatal(err)
	}
	if want := []declaredLocalPath{{name: "my-dep", path: "../dep"}}; !slices.Equal(sources, want) {
		t.Errorf("uvPathSources = %+v, want %+v", sources, want)
	}
}
