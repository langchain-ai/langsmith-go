package langgraphdev

import (
	"slices"
	"testing"
)

func TestPythonCommandPinsTheServerAndItsCore(t *testing.T) {
	program, args := PythonCommand("1.2.3rc1")
	want := []string{
		"run",
		"--with", "langgraph-cli[inmem]>=0.4.36",
		"--with", "langgraph-api[inmem]==1.2.3rc1",
		"--with", "langgraph-api-core-bin==1.2.3rc1",
		"--with", "langgraph-runtime-inmem==" + RuntimeInmemVersion,
		"langgraph", "dev",
	}
	if program != "uv" || !slices.Equal(args, want) {
		t.Fatalf("got %s %q, want uv %q", program, args, want)
	}
}

func TestTypeScriptCommandRunsThePinnedCLI(t *testing.T) {
	program, args := TypeScriptCommand()
	want := []string{"--yes", "@langchain/langgraph-cli@^1.7.0", "dev"}
	if program != "npx" || !slices.Equal(args, want) {
		t.Fatalf("got %s %q, want npx %q", program, args, want)
	}
}
