package mda

// Port of crates/mda/src/init/readme.rs: README generation for scaffolded
// projects.

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

// readme builds a `README.md` describing the project that was actually
// written.
func readme(name string, blueprint *Blueprint) string {
	language := blueprint.Language
	ext, define, install, manifest := "ts", "defineDeepAgent", "npm install", "package.json"
	sandboxEntry, mcpEntry, devNote := "sandbox/index.ts", "tools/mcp.ts", ""
	identityEntry, memoryEntry := "identity.ts", "memory.ts"
	if language == Python {
		ext, define, install, manifest = "py", "define_deep_agent", "uv sync", "pyproject.toml"
		sandboxEntry, mcpEntry = "sandbox/__init__.py", "tools/mcp.py"
		devNote = "For Python projects, `mda dev` requires `uv` on `PATH`, but it resolves the local LangGraph dev server automatically; you do not need to install a global `langgraph` command.\n\n"
		identityEntry, memoryEntry = "identity.py", "memory.py"
	}

	entries := [][2]string{
		{"agent." + ext, define + "(...) — required `name` is the deploy id"},
		{"instructions.md", "always-loaded system prompt"},
		{manifest, "project dependencies"},
		{".env", "API keys (LangSmith + model providers); never commit"},
		{"AGENTS.md", "guidance for coding agents working on this project"},
		{identityEntry, "managed authentication"},
	}
	if blueprint.Memory != nil {
		entries = append(entries, [2]string{memoryEntry, "durable memory (`" + blueprint.Memory.layerName() + "` layer)"})
	}
	if blueprint.Sandbox {
		entries = append(entries, [2]string{sandboxEntry, "managed LangSmith sandbox (delete `sandbox/` to opt out)"})
	}
	hasChannel := func(kind ChannelKind) bool {
		return slices.ContainsFunc(blueprint.Channels, func(channel InitChannel) bool { return channel.Kind == kind })
	}
	if hasChannel(ChannelSlack) {
		entries = append(entries, [2]string{"channels/slack." + ext, "Slack messaging channel"})
	}
	if hasChannel(ChannelGitHub) {
		entries = append(entries, [2]string{"channels/github." + ext, "GitHub channel, experimental (GitHub App set up on deploy)"})
	}
	if hasChannel(ChannelLinear) {
		entries = append(entries, [2]string{"channels/linear." + ext, "Linear channel, experimental (Linear app set up on deploy)"})
	}
	mcpComment := "optional MCP server declaration"
	if slices.ContainsFunc(blueprint.McpDefinitions, func(definition McpDefinition) bool { return definition.Name == AgentMCP }) {
		mcpComment = "MCP servers the agent's tools come from"
	}
	entries = append(entries,
		[2]string{"tools/", "optional custom tools"},
		[2]string{"middleware/", "optional middleware"},
		[2]string{"skills/", "optional skills synced to Context Hub"},
		[2]string{mcpEntry, mcpComment},
	)
	structure := readmeTree(name, entries)

	evaluate := readmeEvaluate()
	sandbox := readmeSandboxSection(sandboxEntry, blueprint)
	identity := readmeIdentitySection(identityEntry)
	memory := readmeMemorySection(memoryEntry, blueprint, language)

	return "# " +
		name +
		"\n" +
		"\n" +
		"A Managed Deep Agent built with [`managed-deepagents`](https://github.com/langchain-ai/managed-deepagents-sdk).\n" +
		"\n" +
		"## Project structure\n" +
		"\n" +
		"```text\n" +
		structure +
		"\n" +
		"```\n" +
		"\n" +
		"## Install\n" +
		"\n" +
		"```bash\n" +
		install +
		"\n" +
		"```\n" +
		"\n" +
		evaluate +
		"\n" +
		"## Develop\n" +
		"\n" +
		"Edit `agent." +
		ext +
		"` to configure your model, tools, and middleware, and edit\n" +
		"`instructions.md` to shape the system prompt.\n" +
		"\n" +
		"Run the compiled app on the local LangGraph dev server:\n" +
		"\n" +
		"```bash\n" +
		"mda dev\n" +
		"```\n" +
		"\n" +
		devNote +
		identity +
		"\n" +
		memory +
		"\n" +
		sandbox +
		"\n" +
		"## Optional Runtime Pieces\n" +
		"\n" +
		"Add `" +
		mcpEntry +
		"` to attach MCP servers. The file must expose a named `mcp`\n" +
		"declaration.\n" +
		"\n" +
		"## Deploy\n" +
		"\n" +
		"Compile and deploy the project to LangSmith:\n" +
		"\n" +
		"```bash\n" +
		"mda deploy\n" +
		"```\n" +
		"\n" +
		"This copies your files verbatim, generates a managed entry module, and writes a\n" +
		"deployable build (including `langgraph.json`) to `.mda/build`. The CLI uploads\n" +
		"that build to LangSmith to run your agent on the managed runtime.\n" +
		"\n" +
		"The Agent Server type defaults to `serverless`. Use `--agent-server-type dedicated`\n" +
		"for a dedicated Agent Server. Serverless requires a supported GCP SaaS environment.\n" +
		"The old `--deployment-type` spelling remains a hidden compatibility alias.\n" +
		"\n" +
		"Common options:\n" +
		"\n" +
		"```bash\n" +
		"mda deploy --name " +
		name +
		"-dev --agent-server-type serverless\n" +
		"mda deploy --workspace-id \"$LANGSMITH_WORKSPACE_ID\"\n" +
		"mda deploy --no-wait\n" +
		"```\n" +
		"\n" +
		"Deploy prints both the Agent Server URL to call and the LangSmith dashboard URL\n" +
		"to inspect.\n" +
		"\n" +
		"## Logs\n" +
		"\n" +
		"Read the deployed agent's server logs:\n" +
		"\n" +
		"```bash\n" +
		"mda logs\n" +
		"mda logs --lines 200 --level error\n" +
		"```\n" +
		"\n" +
		"In a terminal this streams new output until you press Ctrl-C. When the output is\n" +
		"piped or redirected it prints the most recent lines (1000 by default) and exits.\n" +
		"\n" +
		"## Delete\n" +
		"\n" +
		"Remove the Agent Server and the LangSmith resources it created:\n" +
		"\n" +
		"```bash\n" +
		"mda delete\n" +
		"```\n" +
		"\n" +
		"This deletes the Agent Server, the tracing project created alongside it, the\n" +
		"Context Hub repo holding this agent's context and memory, and the managed\n" +
		"sandboxes this agent created. It asks first; pass `--yes` to skip the prompt.\n" +
		"Agent memory and thread history are not recoverable afterwards.\n" +
		"\n" +
		"## Environment\n" +
		"\n" +
		"`mda deploy` loads `.env`, uses `LANGSMITH_API_KEY` for LangSmith, and forwards\n" +
		"model provider keys such as `OPENAI_API_KEY` or `ANTHROPIC_API_KEY` as deployment\n" +
		"secrets. Provider keys must be in `.env` or configured as LangSmith workspace\n" +
		"secrets — a value exported in your shell is not read. Set\n" +
		"`LANGSMITH_WORKSPACE_ID` or pass `--workspace-id` if your LangSmith API key\n" +
		"requires a workspace selection.\n" +
		"\n" +
		"To keep separate settings per environment, pass `--env-file` to `mda dev`,\n" +
		"`mda chat`, `mda deploy`, `mda delete`, `mda logs` or `mda connections` in\n" +
		"place of `.env`:\n" +
		"\n" +
		"```bash\n" +
		"mda deploy --agent-environment staging --env-file .env.staging\n" +
		"```\n"
}

// readmeTree is the project listing, with every comment in the same column.
//
// Which entries appear depends on what was scaffolded, so the column they line
// up in is whatever the longest of them needs rather than a fixed width.
func readmeTree(name string, entries [][2]string) string {
	width := 0
	for _, entry := range entries {
		width = max(width, utf8.RuneCountInString(entry[0]))
	}
	lines := []string{name + "/"}
	for _, entry := range entries {
		padding := strings.Repeat(" ", width-utf8.RuneCountInString(entry[0]))
		lines = append(lines, fmt.Sprintf("  %s%s  # %s", entry[0], padding, entry[1]))
	}
	return strings.Join(lines, "\n")
}

// readmeEvaluate explains how to create and run the project's first eval
// task.
func readmeEvaluate() string {
	return "## Evaluate\n" +
		"\n" +
		"From the project root, initialize the Harbor eval workspace:\n" +
		"\n" +
		"```bash\n" +
		"mda evals init -i\n" +
		"```\n" +
		"\n" +
		"Follow the coding-agent prompt to author tasks directly under `evals/<task>/`. The CLI\n" +
		"creates `evals/harbor-job.json` once and preserves your edits; `.mda/evals/` is generated.\n" +
		"\n" +
		"A task may include an authored `evals/<task>/identity.json` fixture. It requires a\n" +
		"non-empty `user.id`; `user.kind`, `user.email`, and top-level `groups`, `claims`, and\n" +
		"`source.provider` are optional. Keep the fixture with the task, not in generated\n" +
		"`.mda/evals/`.\n" +
		"\n" +
		"Running evals requires `uv` and Docker. Export `LANGSMITH_API_KEY`,\n" +
		"`LANGSMITH_WORKSPACE_ID` when your credentials require it, and the model or tool\n" +
		"credential variables used by the agent. Then run the pinned two-plugin Harbor command\n" +
		"included at the end of the coding-agent prompt from the project root. It uses POSIX\n" +
		"syntax on macOS/Linux and PowerShell on native Windows. `MDAJobPlugin` compiles a fresh\n" +
		"eval artifact at every Harbor job start. From the same project root, inspect results:\n" +
		"\n" +
		"```bash\n" +
		"uv run --python 3.12 --with 'harbor[langsmith]==0.21.0' harbor view .mda/evals/jobs\n" +
		"```\n" +
		"\n" +
		"This POC keeps MDA's custom Harbor adapter. Migration to Harbor's built-in LangGraph\n" +
		"agent is deferred.\n"
}

// readmeSandboxSection is the sandbox section, which either explains the
// declaration that was written or says how to add one.
func readmeSandboxSection(sandboxEntry string, blueprint *Blueprint) string {
	if !blueprint.Sandbox {
		return "## Sandbox\n" +
			"\n" +
			"This project has no sandbox: MDA only provisions one when a declaration\n" +
			"is present. Add `" +
			sandboxEntry +
			"` to give the agent a managed execution\n" +
			"environment with a filesystem and a shell.\n"
	}
	return "## Sandbox\n" +
		"\n" +
		"`" +
		sandboxEntry +
		"` declares a managed LangSmith sandbox. MDA only enables the\n" +
		"sandbox when this declaration is present — remove the `sandbox/` directory to\n" +
		"opt out (for example for chat-only agents). Add `sandbox/setup.sh` if you want\n" +
		"to provision a recipe snapshot; `mda deploy` / `mda dev` bake it once and new\n" +
		"threads clone that image without re-running the script.\n"
}

// readmeMemorySection is the memory section, which either names the declared
// layer or says plainly that the agent keeps nothing between runs.
func readmeMemorySection(memoryEntry string, blueprint *Blueprint, language Language) string {
	if blueprint.Memory == nil {
		declare := declareMemorySnippet(language)
		verb := language.ident("exporting", "declaring")
		return "## Memory\n" +
			"\n" +
			"This project declares no memory, so nothing is kept between runs. Add\n" +
			"`" +
			memoryEntry +
			"` " +
			verb +
			" `" +
			declare +
			"` to mount one deployment-shared tree\n" +
			"at `/memories/agent/`.\n"
	}
	if blueprint.Memory.layerName() == "none" {
		return "## Memory\n" +
			"\n" +
			"`" +
			memoryEntry +
			"` declares no scope, so this agent keeps no durable\n" +
			"memory. Add `{ type: \"agent\" }` to `scope` to mount\n" +
			"`/memories/agent/`.\n"
	}
	return "## Memory\n" +
		"\n" +
		"`" +
		memoryEntry +
		"` mounts one deployment-shared memory tree at\n" +
		"`/memories/agent/` (read/write). `/memories/agent/AGENTS.md` is hot memory,\n" +
		"loaded into every run; other files under that path are read on demand. The\n" +
		"content lives in Context Hub, so deploys never overwrite what earlier runs\n" +
		"learned. Every caller shares it — keep procedural knowledge there, never\n" +
		"per-person facts or credentials.\n" +
		"\n" +
		"The memory file holds only what the agent wrote. How to use memory — the\n" +
		"paths, which tools reach them, that the tree is shared — is stated in the\n" +
		"system prompt at runtime whenever a slice is mounted, so there is nothing to\n" +
		"maintain in the file and nothing to repeat in `instructions.md`.\n"
}

// readmeIdentitySection is the identity section.
func readmeIdentitySection(identityEntry string) string {
	return "## Identity\n" +
		"\n" +
		"`" +
		identityEntry +
		"` enables managed authentication: threads are owned\n" +
		"per caller. Set `auth` to one or more `auth.*` entries if browsers call\n" +
		"the Agent Server directly. Durable memory is declared separately.\n"
}
