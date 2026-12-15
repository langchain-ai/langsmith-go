package mda

// The starter templates of crates/mda/src/init/templates, embedded unchanged
// from the Rust crate (init/scaffold.rs includes them).

import _ "embed"

var (
	// initAgentTS is the minimal `agent.ts` scaffold.
	//
	// The agent imports from the published `managed-deepagents` package so the
	// project runs as-is after `npm install`. `mda build`/`mda deploy` vendor
	// the runtime into `__runtime__/` and rewrite the dependency to embed it;
	// the agent file itself is never rewritten.
	//
	// The system prompt is managed: the CLI embeds `instructions.md` at deploy
	// time, so the agent file never sets `systemPrompt` directly.
	//
	//go:embed init_templates/agent.ts.txt
	initAgentTS string
	// initAgentPY is the minimal `agent.py` scaffold, with the same
	// conventions as initAgentTS (`uv sync`, `system_prompt`).
	//
	//go:embed init_templates/agent.py.txt
	initAgentPY string
	// initInstructionsMD is the minimal `instructions.md` system prompt.
	//
	//go:embed init_templates/instructions.md.txt
	initInstructionsMD string
	// initIdentityTS is `identity.ts` declaring managed user identity.
	//
	//go:embed init_templates/identity.ts.txt
	initIdentityTS string
	// initIdentityPY is `identity.py` declaring managed user identity.
	//
	//go:embed init_templates/identity.py.txt
	initIdentityPY string
	// initMemoryTS is `memory.ts` declaring the project's durable memory.
	//
	//go:embed init_templates/memory.ts.txt
	initMemoryTS string
	// initMemoryPY is `memory.py` declaring the project's durable memory.
	//
	//go:embed init_templates/memory.py.txt
	initMemoryPY string
	// initTsconfigJSON is the default TypeScript compiler configuration.
	//
	// The starter uses the modern ESM/bundler module settings expected by the
	// managed runtime and validates author code without emitting build
	// artifacts.
	//
	//go:embed init_templates/tsconfig.json.txt
	initTsconfigJSON string
	// initSandboxTS is the default TypeScript LangSmith sandbox declaration.
	//
	// Scaffolded by `mda init` so new projects get a managed execution
	// environment out of the box. Delete `sandbox/` to opt out (for example
	// chat-only agents).
	//
	//go:embed init_templates/sandbox.ts.txt
	initSandboxTS string
	// initSandboxPY is the default Python LangSmith sandbox declaration.
	//
	//go:embed init_templates/sandbox.py.txt
	initSandboxPY string
	// initAgentsMD is `AGENTS.md` for coding agents working in the project.
	//
	// Coding agents load it as project instructions. It names the project's
	// commands and asks the agent to end each session by asking whether to
	// keep the agent local or deploy it, without running `mda deploy` on its
	// own.
	//
	//go:embed init_templates/AGENTS.md.txt
	initAgentsMD string
	// initGitignore is the `.gitignore` keeping secrets (`.env`) and generated
	// output out of version control while preserving authored `evals/` tasks.
	//
	//go:embed init_templates/gitignore.txt
	initGitignore string
)
