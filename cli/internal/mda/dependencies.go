package mda

// Port of crates/mda/src/dependencies.rs: the dependency stack the managed
// runtime needs, injected into the build manifest so authors only declare
// `managed-deepagents` and `deepagents`. The tables are the Rust crate's;
// TestDependencyTablesMatchRustCrate holds them to it.

import (
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/langgraphdev"
)

// Dependency is one package and the version range the build pins it to.
type Dependency struct {
	Name, Version string
}

// userRuntimePackage is the runtime package authors declare; it is defined in
// project.go.

// typescriptManaged is always injected into a TypeScript build.
var typescriptManaged = []Dependency{
	{Name: "@langchain/core", Version: "^1.3.2"},
	{Name: "@langchain/langgraph", Version: "^1.4.18"},
	{Name: "@langchain/langgraph-checkpoint", Version: "^1.1.3"},
	{Name: "@langchain/langgraph-sdk", Version: "^1.13.0"},
	{Name: "deepagents", Version: "^1.15.1"},
	{Name: "hono", Version: "^4.12.27"},
	{Name: "jose", Version: "^6.2.3"},
	{Name: "langchain", Version: "^1.5.12"},
	{Name: "@langchain/mcp-adapters", Version: "^2.0.0"},
	{Name: "langsmith", Version: "^0.8.9"},
	{Name: "uuid", Version: "^13.0.2"},
	{Name: "zod", Version: "^4.4.3"},
}

// pythonManaged is always injected into a Python build.
var pythonManaged = []Dependency{
	{Name: "deepagents", Version: ">=0.7.30,<1"},
	{Name: "langchain[mcp]", Version: ">=1.4.6,<2"},
	{Name: "langgraph", Version: ">=1.2.20,<2"},
	{Name: "langgraph-prebuilt", Version: ">=1.1.1,<2"},
	{Name: "langgraph-checkpoint", Version: ">=4.2.0"},
	{Name: "langgraph-sdk", Version: ">=0.4.14,<0.5"},
	{Name: "pyjwt[crypto]", Version: ">=2.8.0"},
	{Name: "fastmcp", Version: ">=4.0.10,<5"},
	{Name: "mcp", Version: ">=2.2.0,<3"},
	{Name: "langsmith", Version: ">=0.10.17"},
}

// typescriptBrowser is added when a TypeScript project declares a browser.
var typescriptBrowser = []Dependency{
	{Name: "@browserbasehq/stagehand", Version: "4.5.0"},
	{Name: "stagehand-middleware", Version: "0.1.2"},
}

// pythonBrowser is added when a Python project declares a browser.
var pythonBrowser = []Dependency{
	{Name: "stagehand", Version: "==4.5.0"},
	{Name: "stagehand-middleware", Version: "==0.1.2"},
}

// typescriptLocalDev is added to local (build, dev and eval) TypeScript builds.
var typescriptLocalDev = []Dependency{
	{Name: langgraphdev.TypeScriptCLIName, Version: langgraphdev.TypeScriptCLIVersion},
}

// pythonLocalDev is added to local (build, dev and eval) Python builds.
var pythonLocalDev = []Dependency{
	{Name: langgraphdev.PythonCLIName, Version: langgraphdev.PythonCLIVersion},
	{Name: "langgraph-api", Version: ">=0.16.0"},
}

// pythonThreadProgram is added to a Python build that runs as a thread program.
var pythonThreadProgram = Dependency{Name: "langgraph-checkpoint-sqlite", Version: ">=3.1.3,<4.0.0"}

// modelProvider maps the provider keys of a `model` string to the chat-model
// package of each language and the API key it reads.
type modelProvider struct {
	keys      []string
	npm, pypi Dependency
	// apiKeyEnv is "" when the provider needs no single API key.
	apiKeyEnv string
}

var modelProviders = []modelProvider{
	{
		keys:      []string{"openai", "azure_openai", "azure-openai"},
		npm:       Dependency{Name: "@langchain/openai", Version: "^1.5.5"},
		pypi:      Dependency{Name: "langchain-openai", Version: ">=1.4.2"},
		apiKeyEnv: "OPENAI_API_KEY",
	},
	{
		keys:      []string{"langsmith"},
		npm:       Dependency{Name: "@langchain/openai", Version: "^1.5.5"},
		pypi:      Dependency{Name: "langchain-openai", Version: ">=1.4.2"},
		apiKeyEnv: "",
	},
	{
		keys:      []string{"anthropic"},
		npm:       Dependency{Name: "@langchain/anthropic", Version: "^1.5.1"},
		pypi:      Dependency{Name: "langchain-anthropic", Version: ">=1.5.4"},
		apiKeyEnv: "ANTHROPIC_API_KEY",
	},
	{
		keys:      []string{"cohere"},
		npm:       Dependency{Name: "@langchain/cohere", Version: "^1.1.0"},
		pypi:      Dependency{Name: "langchain-cohere", Version: ">=0.6.0"},
		apiKeyEnv: "COHERE_API_KEY",
	},
	{
		keys:      []string{"google-vertexai", "google_vertexai", "google", "google-vertexai-web", "google_anthropic_vertex"},
		npm:       Dependency{Name: "@langchain/google-vertexai", Version: "^2.2.0"},
		pypi:      Dependency{Name: "langchain-google-vertexai", Version: ">=3.2.4"},
		apiKeyEnv: "",
	},
	{
		keys:      []string{"google-genai", "google_genai"},
		npm:       Dependency{Name: "@langchain/google-genai", Version: "^2.2.0"},
		pypi:      Dependency{Name: "langchain-google-genai", Version: ">=4.3.2"},
		apiKeyEnv: "GOOGLE_API_KEY",
	},
	{
		keys:      []string{"ollama"},
		npm:       Dependency{Name: "@langchain/ollama", Version: "^1.3.0"},
		pypi:      Dependency{Name: "langchain-ollama", Version: ">=1.1.0"},
		apiKeyEnv: "",
	},
	{
		keys:      []string{"mistralai", "mistral"},
		npm:       Dependency{Name: "@langchain/mistralai", Version: "^1.2.0"},
		pypi:      Dependency{Name: "langchain-mistralai", Version: ">=1.1.6"},
		apiKeyEnv: "MISTRAL_API_KEY",
	},
	{
		keys:      []string{"groq"},
		npm:       Dependency{Name: "@langchain/groq", Version: "^1.3.1"},
		pypi:      Dependency{Name: "langchain-groq", Version: ">=1.1.3"},
		apiKeyEnv: "GROQ_API_KEY",
	},
	{
		keys:      []string{"bedrock", "aws", "bedrock_converse"},
		npm:       Dependency{Name: "@langchain/aws", Version: "^1.4.2"},
		pypi:      Dependency{Name: "langchain-aws", Version: ">=1.7.0"},
		apiKeyEnv: "",
	},
	{
		keys:      []string{"deepseek"},
		npm:       Dependency{Name: "@langchain/deepseek", Version: "^1.1.3"},
		pypi:      Dependency{Name: "langchain-deepseek", Version: ">=1.1.0"},
		apiKeyEnv: "DEEPSEEK_API_KEY",
	},
	{
		keys:      []string{"xai"},
		npm:       Dependency{Name: "@langchain/xai", Version: "^1.4.3"},
		pypi:      Dependency{Name: "langchain-xai", Version: ">=1.3.0"},
		apiKeyEnv: "XAI_API_KEY",
	},
	{
		keys:      []string{"perplexity"},
		npm:       Dependency{Name: "@langchain/perplexity", Version: "^0.3.0"},
		pypi:      Dependency{Name: "langchain-perplexity", Version: ">=1.4.0"},
		apiKeyEnv: "PPLX_API_KEY",
	},
	{
		keys:      []string{"fireworks"},
		npm:       Dependency{Name: "@langchain/fireworks", Version: "^0.2.3"},
		pypi:      Dependency{Name: "langchain-fireworks", Version: ">=1.5.2"},
		apiKeyEnv: "FIREWORKS_API_KEY",
	},
	{
		keys:      []string{"together"},
		npm:       Dependency{Name: "@langchain/together-ai", Version: "^0.2.3"},
		pypi:      Dependency{Name: "langchain-together", Version: ">=0.4.0"},
		apiKeyEnv: "TOGETHER_AI_API_KEY",
	},
}

func managedDependencies(language Language) []Dependency {
	if language == Python {
		return pythonManaged
	}
	return typescriptManaged
}

func browserDependencies(language Language) []Dependency {
	if language == Python {
		return pythonBrowser
	}
	return typescriptBrowser
}

func localDevDependencies(language Language) []Dependency {
	if language == Python {
		return pythonLocalDev
	}
	return typescriptLocalDev
}

// providerDependencyForModel is the chat-model package the agent's `model`
// implies, if the provider is known.
func providerDependencyForModel(model string, language Language) (Dependency, bool) {
	provider, ok := providerForModel(model)
	if !ok {
		return Dependency{}, false
	}
	if language == Python {
		return provider.pypi, true
	}
	return provider.npm, true
}

func providerForModel(model string) (modelProvider, bool) {
	find := func(key string) (modelProvider, bool) {
		for _, provider := range modelProviders {
			for _, candidate := range provider.keys {
				if candidate == key {
					return provider, true
				}
			}
		}
		return modelProvider{}, false
	}
	if prefix, _, ok := strings.Cut(model, ":"); ok {
		if provider, ok := find(prefix); ok {
			return provider, true
		}
	}
	key, ok := inferProviderFromModelName(model)
	if !ok {
		return modelProvider{}, false
	}
	return find(key)
}

// inferProviderFromModelName guesses the provider of a bare model name, as
// `init_chat_model` does.
func inferProviderFromModelName(model string) (string, bool) {
	hasPrefix := func(prefixes ...string) bool {
		for _, prefix := range prefixes {
			if strings.HasPrefix(model, prefix) {
				return true
			}
		}
		return false
	}
	switch {
	case hasPrefix("gpt-3", "gpt-4", "gpt-5", "o1", "o3", "o4"):
		return "openai", true
	case hasPrefix("claude"):
		return "anthropic", true
	case hasPrefix("command"):
		return "cohere", true
	case hasPrefix("accounts/fireworks"):
		return "fireworks", true
	case hasPrefix("gemini"):
		return "google-vertexai", true
	case hasPrefix("amazon."):
		return "bedrock", true
	case hasPrefix("mistral"):
		return "mistralai", true
	case hasPrefix("deepseek"):
		return "deepseek", true
	case hasPrefix("grok"):
		return "xai", true
	case hasPrefix("sonar", "pplx"):
		return "perplexity", true
	}
	return "", false
}

// RequiredAPIKeyEnvForModel is the environment variable that must carry an
// API key for model's provider at runtime. It reports false when the provider
// cannot be determined from the model string or does not authenticate with a
// single API key (Bedrock, Vertex AI, a local Ollama server); callers treat
// that as "nothing to verify".
func RequiredAPIKeyEnvForModel(model string) (string, bool) {
	provider, ok := providerForModel(model)
	if !ok || provider.apiKeyEnv == "" {
		return "", false
	}
	return provider.apiKeyEnv, true
}

// ModelAPIKeyRequirementKind says where a deploy must find a model's API key.
type ModelAPIKeyRequirementKind int

const (
	// ModelKeyNoPreflight: nothing to verify.
	ModelKeyNoPreflight ModelAPIKeyRequirementKind = iota
	// ModelKeyDeploymentSecret: the deployment's own secret named Secret.
	ModelKeyDeploymentSecret
	// ModelKeyWorkspaceProviderSecret: the workspace Provider Secret named
	// Secret, read by the LangSmith gateway.
	ModelKeyWorkspaceProviderSecret
	// ModelKeyUnresolvedLangsmithProvider: a `langsmith:` model whose
	// provider is not one the gateway is known to serve.
	ModelKeyUnresolvedLangsmithProvider
)

// ModelAPIKeyRequirement is the API-key preflight for a deploy model.
type ModelAPIKeyRequirement struct {
	Kind ModelAPIKeyRequirementKind
	// Secret is the secret's name for the two kinds that have one.
	Secret string
}

var keylessLangsmithModels = []string{"langsmith:moonshotai/kimi-k3"}

// langsmithGatewayProviderSecrets maps a gateway provider key to the
// workspace Provider Secret it reads.
var langsmithGatewayProviderSecrets = []struct{ provider, secretName string }{
	{"anthropic", "ANTHROPIC_API_KEY"},
	{"baseten", "BASETEN_API_KEY"},
	{"bedrock", "AWS_BEARER_TOKEN_BEDROCK"},
	{"fireworks", "FIREWORKS_API_KEY"},
	{"gemini", "GOOGLE_API_KEY"},
	{"openai", "OPENAI_API_KEY"},
	{"vertex", "VERTEX_SERVICE_ACCOUNT_JSON"},
}

// DeployModelAPIKeyRequirement resolves the API-key preflight for a deploy
// model.
//
// A Gateway model must either match a keyless identifier exactly or resolve
// to a workspace Provider Secret. An unmapped provider is rejected instead of
// silently skipping the preflight.
func DeployModelAPIKeyRequirement(model string) ModelAPIKeyRequirement {
	if slices.Contains(keylessLangsmithModels, model) {
		return ModelAPIKeyRequirement{Kind: ModelKeyNoPreflight}
	}
	gatewayModel, ok := strings.CutPrefix(model, "langsmith:")
	if !ok {
		if env, ok := RequiredAPIKeyEnvForModel(model); ok {
			return ModelAPIKeyRequirement{Kind: ModelKeyDeploymentSecret, Secret: env}
		}
		return ModelAPIKeyRequirement{Kind: ModelKeyNoPreflight}
	}
	providerKey, modelName, ok := strings.Cut(gatewayModel, "/")
	if !ok || providerKey == "" || modelName == "" {
		return ModelAPIKeyRequirement{Kind: ModelKeyUnresolvedLangsmithProvider}
	}
	for _, provider := range langsmithGatewayProviderSecrets {
		if provider.provider == providerKey {
			return ModelAPIKeyRequirement{Kind: ModelKeyWorkspaceProviderSecret, Secret: provider.secretName}
		}
	}
	return ModelAPIKeyRequirement{Kind: ModelKeyUnresolvedLangsmithProvider}
}

// ProviderAPIKeyEnvs is every distinct API-key environment variable the
// provider registry declares, sorted.
func ProviderAPIKeyEnvs() []string {
	var names []string
	for _, provider := range modelProviders {
		if provider.apiKeyEnv != "" {
			names = append(names, provider.apiKeyEnv)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// PackageJSONEntries renders the user-facing TypeScript dependency (the
// runtime package every project gets) as a `"name": "version"` JSON member
// indented by indent spaces.
func PackageJSONEntries(indent int, packageVersion string) string {
	return strings.Repeat(" ", indent) + `"` + userRuntimePackage + `": "` + packageVersion + `"`
}

// PyprojectEntries renders the user-facing Python dependency as a quoted TOML
// array element (e.g. `"managed-deepagents==0.7.3"`) indented by indent
// spaces.
func PyprojectEntries(indent int, packageVersion string) string {
	return strings.Repeat(" ", indent) + `"` + userRuntimePackage + "==" + packageVersion + `"`
}
