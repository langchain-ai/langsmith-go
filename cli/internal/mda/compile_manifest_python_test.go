package mda

// Port of the pyproject.toml tests in crates/mda/src/compile/manifest.rs.

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestPythonManagedExtrasAreNotSuppressedByAnAuthorPin(t *testing.T) {
	cases := []struct {
		authored string
		injected bool
	}{
		{"langchain==1.4.3", true},
		{"LangChain[other]==1.4.3", true},
		{"langchain[mcp]==1.4.3", false},
		{"LangChain[other, MCP]==1.4.3", false},
	}
	for _, tc := range cases {
		root := t.TempDir()
		manifestTestWriteFile(t, root, "pyproject.toml", "[project]\ndependencies = [\""+tc.authored+"\"]\n")
		dependency := Dependency{Name: "langchain[mcp]", Version: ">=1.4.3,<2"}
		// Repeated compilation neither rewrites the pin nor duplicates extras.
		for range 2 {
			if err := mergePyprojectDeps(root, []Dependency{dependency}); err != nil {
				t.Fatalf("%s: %v", tc.authored, err)
			}
		}
		doc, err := parseTomlDocument(manifestTestReadFile(t, filepath.Join(root, "pyproject.toml")))
		if err != nil {
			t.Fatalf("%s: %v", tc.authored, err)
		}
		array := tomlProjectDependencies(doc)
		if array == nil {
			t.Fatalf("%s: [project] dependencies is not an array", tc.authored)
		}
		var deps []string
		for _, elem := range array.elems {
			dep, _ := elem.asString()
			deps = append(deps, dep)
		}
		want := []string{tc.authored}
		if tc.injected {
			want = append(want, "langchain[mcp]>=1.4.3,<2")
		}
		if strings.Join(deps, "\n") != strings.Join(want, "\n") {
			t.Errorf("%s: dependencies = %q, want %q", tc.authored, deps, want)
		}
	}
}

func TestPythonVersionConfigReadsOptionalFieldsAndRejectsNonStrings(t *testing.T) {
	root := t.TempDir()
	assertUnset := func(label string) {
		t.Helper()
		config, err := readPyprojectConfig(root)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if config.hasPythonVersion || config.hasRequiresPython {
			t.Errorf("%s: read python-version %v, requires-python %v, want neither",
				label, config.hasPythonVersion, config.hasRequiresPython)
		}
	}
	assertUnset("no pyproject.toml")

	for _, source := range []string{"[project]\n", "[tool.mda]\nother = true\n"} {
		manifestTestWriteFile(t, root, "pyproject.toml", source)
		assertUnset(source)
	}
	for _, tc := range []struct{ source, field string }{
		{"[project]\nrequires-python = 3.11\n", "[project] requires-python"},
		{"[tool.mda]\npython-version = 3.14\n", "[tool.mda] python-version"},
	} {
		manifestTestWriteFile(t, root, "pyproject.toml", tc.source)
		_, err := readPyprojectConfig(root)
		if err == nil {
			t.Errorf("%q: read a config, want an error naming %s", tc.source, tc.field)
			continue
		}
		for _, want := range []string{tc.field, "must be a quoted string"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q: error %q does not contain %q", tc.source, err, want)
			}
		}
	}
}

func TestPyprojectConfigReadsTheAgentRuntime(t *testing.T) {
	root := t.TempDir()
	assertRuntime := func(label string, want AgentRuntime) {
		t.Helper()
		config, err := readPyprojectConfig(root)
		if err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if config.runtime != want {
			t.Errorf("%s: runtime = %v, want %v", label, config.runtime, want)
		}
	}
	assertRuntime("no pyproject.toml", AgentRuntimeAgentServer)
	for _, tc := range []struct {
		source  string
		runtime AgentRuntime
	}{
		{"[tool.mda]\n", AgentRuntimeAgentServer},
		{"[tool.mda]\nruntime = \"agent-server\"\n", AgentRuntimeAgentServer},
		{"[tool.mda]\nruntime = \"sandbox\"\n", AgentRuntimeSandbox},
	} {
		manifestTestWriteFile(t, root, "pyproject.toml", tc.source)
		assertRuntime(tc.source, tc.runtime)
	}
	manifestTestWriteFile(t, root, "pyproject.toml", "[tool.mda]\nruntime = \"lambda\"\n")
	_, err := readPyprojectConfig(root)
	if err == nil {
		t.Fatal("read a config with runtime = \"lambda\", want an error")
	}
	if !strings.Contains(err.Error(), "[tool.mda] runtime") {
		t.Errorf("error %q does not name [tool.mda] runtime", err)
	}
}
