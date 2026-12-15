package mda

// Port of crates/mda/src/init/mod.rs (data types): what a new project is
// created from. The functions that act on a Blueprint are in init.go.

// Blueprint is what to create, and how much of it the caller has already
// decided.
//
// A starter project is a starting point, and the parts a developer would
// change first (the prompt, who may call the agent, which model it runs) are
// the parts they often already know. Naming them here writes them into the
// project instead of leaving them to be edited afterwards, which is also what
// makes `mda init` usable from a script.
type Blueprint struct {
	// Version is the shape version of a blueprint; bumped on breaking changes.
	Version uint32
	// Name is the directory to create, relative to the working directory.
	Name string
	// Language is the authoring language.
	Language Language
	// Instructions is the system prompt for `instructions.md`. nil writes the
	// starter prompt.
	Instructions *string
	// Model is the model the agent is defined with. nil writes the starter
	// model.
	Model *string
	// Sandbox writes the managed sandbox declaration.
	Sandbox bool
	// Memory is the durable memory to declare in `memory.{ts,py}`, when the
	// author asks for it. nil writes no file: memory is opt-in.
	Memory *MemoryChoice
	// Channels are the messaging channels to scaffold next to the agent. Empty
	// leaves `channels/` uncreated; authors can still run `mda channels init`
	// later.
	Channels []InitChannel
	// McpDefinitions are the MCP definitions to export from
	// `tools/mcp.{ts,py}`. The agent loads the one named AgentMCP; subagents
	// select theirs by name. Empty writes no file.
	McpDefinitions []McpDefinition
	// InterruptOn are the tools that ask a person before they run, keyed by
	// the tool's exposed `{server}_{tool}` name. Written in key order.
	InterruptOn map[string]InterruptRule
	// Subagents are the sync subagents in the agent file's `subagents`.
	Subagents []Subagent
	// Skills are written under `skills/<name>/`, keyed by skill name, then by
	// path inside the skill. Written in key order.
	Skills map[string]map[string]string
	// SandboxOptions are the settings written into `sandbox/` in place of the
	// starter's. Only read when Sandbox is set; nil writes the starter's.
	SandboxOptions *SandboxOptions
}

// AgentMCP is the name of the MCP definition the agent loads.
const AgentMCP = "mcp"

// McpDefinition is one exported `define_mcp` / `defineMcp` in
// `tools/mcp.{ts,py}`.
type McpDefinition struct {
	// Name is the snake_case export name, such as `mcp` or
	// `web_researcher_subagent_mcp`. TypeScript writes it in camelCase.
	Name    string
	Servers []McpServer
}

// McpServer is one remote MCP server in `tools/mcp.{ts,py}`.
type McpServer struct {
	// Key is the logical server name; tools are exposed as `{key}_{tool}`.
	Key string
	URL string
	// Connection is nil when the server uses no connection.
	Connection *Connection
	// LangsmithAuth signs in through LangSmith (`auth: "langsmith"`), as a
	// Tool Gateway server does.
	LangsmithAuth bool
	// IncludeTools are the raw upstream tool names to expose.
	IncludeTools []string
	// CommentedOut, when non-nil, writes the server commented out under this
	// note, for one that can't load until the developer does something first.
	CommentedOut *string
}

// Connection is a `connections.get(slug, { type })` reference.
type Connection struct {
	Slug  string
	Owner ConnectionOwner
}

// ConnectionOwner is whose credential a Connection resolves to.
type ConnectionOwner int

// The connection owners.
const (
	ConnectionOwnerUser ConnectionOwner = iota
	ConnectionOwnerAgent
)

// Subagent is a declarative sync subagent in the agent file.
type Subagent struct {
	Name         string
	Description  string
	SystemPrompt string
	// Model is nil to inherit the agent's model.
	Model *string
	// Mcp are the names of the McpDefinitions it selects; empty is `mcp: []`.
	Mcp []string
	// InterruptOn is keyed by `{server}_{tool}`, like the agent's.
	InterruptOn map[string]InterruptRule
}

// SandboxOptions are the `define_sandbox` / `defineSandbox` options beyond the
// starter's.
type SandboxOptions struct {
	// SnapshotID is nil when unset.
	SnapshotID *string
	// IdleTTLSeconds is nil when unset.
	IdleTTLSeconds *uint64
	// DeleteAfterStopSeconds is nil when unset.
	DeleteAfterStopSeconds *uint64
	// EnvVars are set for every command run in the sandbox
	// (`run_config.env_vars`). Values go into `.env`; `sandbox/` reads them by
	// name. Written in key order.
	EnvVars map[string]string
	// AccessControl is nil when unset.
	AccessControl *AccessControl
	Rules         []ProxyRule
	// ProviderRules are AWS and GCP signing rules, passed to the sandbox proxy
	// as written. Each is a decoded JSON value (see parseSerdeJSON).
	ProviderRules []any
}

// AccessControl is the hosts the sandbox may reach
// (`proxy_config.access_control`).
type AccessControl struct {
	Kind  AccessControlKind
	Hosts []string
}

// AccessControlKind says whether an AccessControl's hosts are allowed or
// denied.
type AccessControlKind int

// The access control kinds (Rust `AccessControl::AllowList` / `DenyList`).
const (
	AccessControlAllowList AccessControlKind = iota
	AccessControlDenyList
)

// ProxyRule is a sandbox proxy rule that adds headers to requests for
// MatchHosts.
type ProxyRule struct {
	Name       string
	MatchHosts []string
	Headers    []ProxyHeader
	// CommentedOut, when non-nil, writes the rule commented out under this
	// note, for one that can't work until the developer does something first.
	CommentedOut *string
}

// ProxyHeader is one header a ProxyRule adds.
type ProxyHeader struct {
	Name  string
	Value HeaderValue
}

// HeaderValue is where a ProxyHeader's value comes from.
type HeaderValue struct {
	Kind HeaderValueKind
	// WorkspaceSecret, for HeaderValueWorkspaceSecret, is a template the proxy
	// fills from workspace secrets, such as `Bearer {ACME_KEY}`.
	WorkspaceSecret string
	// Connection and Format, for HeaderValueConnection, are a connection's
	// credential, resolved before each command.
	Connection Connection
	Format     ConnectionFormat
}

// HeaderValueKind selects the HeaderValue variant.
type HeaderValueKind int

// The header value kinds (Rust `HeaderValue::WorkspaceSecret` / `Connection`).
const (
	HeaderValueWorkspaceSecret HeaderValueKind = iota
	HeaderValueConnection
)

// ConnectionFormat is how a connection's credential is written into a header.
type ConnectionFormat struct {
	Kind ConnectionFormatKind
	// Username is for ConnectionFormatBasic.
	Username string
	// Template, for ConnectionFormatTemplate, is `credential_template` text
	// with `{token}` where the credential goes.
	Template string
}

// ConnectionFormatKind selects the ConnectionFormat variant.
type ConnectionFormatKind int

// The connection formats (Rust `ConnectionFormat::Raw` / `Bearer` / `Basic` /
// `Template`).
const (
	ConnectionFormatRaw ConnectionFormatKind = iota
	ConnectionFormatBearer
	ConnectionFormatBasic
	ConnectionFormatTemplate
)

// InterruptRule is an `interrupt_on` entry. With neither field set it renders
// as `true`.
type InterruptRule struct {
	AllowedDecisions []string
	// Description is nil when unset.
	Description *string
}

// BlueprintVersion is the current Blueprint.Version.
//
// 2: a Slack channel carries its options.
const BlueprintVersion uint32 = 2

// NewBlueprint is the project `mda init <name>` creates when told nothing
// else.
func NewBlueprint(name string, language Language) Blueprint {
	return Blueprint{
		Version:  BlueprintVersion,
		Name:     name,
		Language: language,
		Sandbox:  true,
	}
}

// MemoryChoice is the durable memory a scaffolded `memory.ts` / `memory.py`
// declares.
//
// Memory is opt-in, so `mda init` writes the file only when asked.
// MemoryChoiceNone still writes one: an explicit "this agent keeps no durable
// memory" is a useful thing for a scaffold to say out loud.
type MemoryChoice string

// The memory choices, by their `--memory` value.
const (
	// MemoryChoiceAgent is deployment-shared memory at `/memories/agent/`,
	// readable and writable by every caller.
	MemoryChoiceAgent MemoryChoice = "agent"
	// MemoryChoiceNone is no durable memory.
	MemoryChoiceNone MemoryChoice = "none"
)

// MemoryChoices are the `--memory` values, in the order clap lists them.
var MemoryChoices = []MemoryChoice{MemoryChoiceAgent, MemoryChoiceNone}

// layersArgument is the layer arguments to write into the scaffolded
// declaration, in the authoring syntax of language.
func (m MemoryChoice) layersArgument(language Language) string {
	switch {
	case m == MemoryChoiceAgent && language == Python:
		return "agent=MemoryLayer()"
	case m == MemoryChoiceAgent:
		return "{ agent: memoryLayer() }"
	case language == Python:
		return ""
	default:
		return "{}"
	}
}

// layerName is the layer name, for prose that has to name it.
func (m MemoryChoice) layerName() string {
	if m == MemoryChoiceAgent {
		return "agent"
	}
	return "none"
}

// InitSummary is the outcome of creating a new project, returned for
// reporting.
type InitSummary struct {
	// Root is the directory the project was created in.
	Root string
	// Files are the files created, in creation order.
	Files []string
}
