package mda

// Port of crates/mda/src/init/env.rs: environment variable seeding for
// scaffolded `.env` files.

import (
	"maps"
	"slices"
	"strings"
)

// providerAPIKeys are the commented-out model provider API keys to document in
// the generated `.env`.
//
// These are forwarded to your deployment as secrets, so the agent's model can
// authenticate. Users uncomment the providers they actually use.
var providerAPIKeys = []struct{ key, provider string }{
	{"OPENAI_API_KEY", "OpenAI"},
	{"ANTHROPIC_API_KEY", "Anthropic"},
	{"GOOGLE_API_KEY", "Google Gemini"},
	{"GROQ_API_KEY", "Groq"},
	{"MISTRAL_API_KEY", "Mistral"},
}

// envFile builds the contents of the scaffolded `.env` file.
//
// The LangSmith key line is always left empty for the user to fill in: a
// credential in the shell or the langsmith profile is never copied into a
// project file. The keys model and subagentModels authenticate with are
// written uncommented and empty, so the lines to fill in are obvious; every
// other provider key stays commented out.
func envFile(model string, subagentModels []string) string {
	var out strings.Builder
	out.WriteString("# Environment variables for your Managed Deep Agent.\n" +
		"#\n" +
		"# `mda` loads this file on deploy and forwards non-reserved variables to\n" +
		"# your deployment as secrets. Do NOT commit real secrets to version control.\n" +
		"\n" +
		"# LangSmith API key — required to deploy. Create one under\n" +
		"# Settings > API Keys in LangSmith (https://smith.langchain.com).\n")
	// CREDENTIAL-FLOW: the Rust CLI writes the shell's LANGSMITH_API_KEY (or a
	// retired alias of it) here. This CLI never writes a credential into a
	// file, so the line stays empty whatever the environment holds.
	out.WriteString("LANGSMITH_API_KEY=\n")

	modelKey, hasModelKey := deploymentKey(model)
	var written []string
	if hasModelKey {
		written = append(written, modelKey)
	}
	// One line per key, under the first subagent model that needs it.
	type subagentKey struct{ key, model string }
	var subagentKeys []subagentKey
	for _, subagentModel := range subagentModels {
		if key, ok := deploymentKey(subagentModel); ok && !slices.Contains(written, key) {
			written = append(written, key)
			subagentKeys = append(subagentKeys, subagentKey{key, subagentModel})
		}
	}
	if hasModelKey {
		out.WriteString("\n" +
			"# API key for your agent's model (" + model + "). `mda dev`, `mda chat`, and\n" +
			"# `mda deploy` need it; it is forwarded to your deployment.\n" +
			modelKey + "=\n")
	}
	for _, entry := range subagentKeys {
		out.WriteString("\n" +
			"# API key for a subagent's model (" + entry.model + "). It is forwarded to\n" +
			"# your deployment.\n" +
			entry.key + "=\n")
	}
	if len(written) == 0 {
		out.WriteString("\n" +
			"# Model provider API keys. Uncomment the provider(s) your agent uses;\n" +
			"# they are forwarded to your deployment so the model can authenticate.\n")
	} else {
		out.WriteString("\n# Other model providers. Uncomment the one(s) your agent switches to.\n")
	}
	for _, entry := range providerAPIKeys {
		if !slices.Contains(written, entry.key) {
			out.WriteString("# " + entry.key + "=  # " + entry.provider + "\n")
		}
	}
	return out.String()
}

// deploymentKey is the key model needs as a deployment secret, if any.
func deploymentKey(model string) (string, bool) {
	requirement := DeployModelAPIKeyRequirement(model)
	if requirement.Kind == ModelKeyDeploymentSecret {
		return requirement.Secret, true
	}
	return "", false
}

// sandboxEnvPrefix is the prefix of the `.env` keys that hold sandbox env
// vars. `mda deploy` sends `.env` as the deployment's own environment, so an
// unprefixed `PATH` or `DATABASE_URI` would be dropped as reserved (and the
// server's value sent to the sandbox), and a sandbox-only `HOME` would change
// the server's.
const sandboxEnvPrefix = "SANDBOX_ENV_"

// sandboxEnvKey is the `.env` key holding the sandbox env var name.
func sandboxEnvKey(name string) string {
	return sandboxEnvPrefix + name
}

// sandboxEnvVars is the `.env` lines for the env vars `sandbox/` reads, or
// nothing. Values are written here rather than into `sandbox/`, which gets
// committed.
//
// A name that is not a plain variable name is never written: it could hold a
// line break and so add a line of its own to `.env`. The Fleet export, the
// one source of these, already leaves such names out and reports them
// (fleetSandboxOptions); this keeps the file safe whatever the caller passes.
func sandboxEnvVars(vars map[string]string) string {
	names := slices.DeleteFunc(slices.Sorted(maps.Keys(vars)), func(name string) bool { return !isShellIdentifier(name) })
	if len(names) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\n# Set for every command in the sandbox under the name after `SANDBOX_ENV_`.\n")
	for _, name := range names {
		out.WriteString(sandboxEnvKey(name) + "=" + dotenvValue(vars[name]) + "\n")
	}
	return out.String()
}

// dotenvValue is value quoted for `.env`: single quotes keep it literal; a
// value holding a single quote or a line break uses double quotes with
// escapes instead.
func dotenvValue(value string) string {
	if !strings.ContainsAny(value, "'\n\r") {
		return "'" + value + "'"
	}
	// `$NAME` inside double quotes is filled in when the file is read.
	escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`, "\n", `\n`, "\r", `\r`).Replace(value)
	return `"` + escaped + `"`
}
