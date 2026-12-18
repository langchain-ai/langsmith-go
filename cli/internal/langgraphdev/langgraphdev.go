// Package langgraphdev builds the command line that runs the local Agent
// Server, `langgraph dev`, and holds the versions it is pinned to. The server
// is Python (langgraph-api) or Node, so the Go CLI starts the langgraph CLI of
// the project's language as a child process instead of running one itself.
// It is shared by internal/mda and internal/agentserver.
package langgraphdev

const (
	// APIVersion is the langgraph-api release the local server runs, the same
	// one deployments are built on, so crons and runs behave alike.
	APIVersion = "0.21.0rc2"
	// RuntimeInmemVersion is the in-memory runtime paired with APIVersion.
	RuntimeInmemVersion = "0.39.0rc21"

	// PythonCLIName and PythonCLIVersion are the Python langgraph CLI, with
	// the extra that brings the in-memory server.
	PythonCLIName    = "langgraph-cli[inmem]"
	PythonCLIVersion = ">=0.4.36"

	// TypeScriptCLIName and TypeScriptCLIVersion are the Node langgraph CLI.
	TypeScriptCLIName    = "@langchain/langgraph-cli"
	TypeScriptCLIVersion = "^1.7.0"
)

// PythonCommand is `uv run --with … langgraph dev` for apiVersion (APIVersion
// unless overridden). Explicit pins keep the project's own resolution and
// uv.lock untouched, even for pre-releases. The inmem extra brings the Go
// core that `langgraph dev` runs on from 0.19. The core is pinned too,
// because uv rejects a pre-release of a transitive dependency.
func PythonCommand(apiVersion string) (program string, args []string) {
	return "uv", []string{
		"run",
		"--with", PythonCLIName + PythonCLIVersion,
		"--with", "langgraph-api[inmem]==" + apiVersion,
		"--with", "langgraph-api-core-bin==" + apiVersion,
		"--with", "langgraph-runtime-inmem==" + RuntimeInmemVersion,
		"langgraph", "dev",
	}
}

// TypeScriptCommand is `npx --yes @langchain/langgraph-cli@<pin> dev`.
func TypeScriptCommand() (program string, args []string) {
	return "npx", []string{"--yes", TypeScriptCLIName + "@" + TypeScriptCLIVersion, "dev"}
}
