package mda

// Port of crates/mda/src/fleet_export/snapshot.rs: a saved Fleet agent and the
// typed view mappers read.
//
// Field names mirror the Fleet API (smith-go/fleet/agents/types.go,
// smith-go/fleet/schedules/types.go). Only fields a mapper reads are typed;
// the raw responses stay in fleetSnapshot so a saved agent loses nothing.
//
// The Rust CLI reads these with serde, whose rules decide which agents an
// export accepts: a required field must be present, a field with a default
// may be missing but not null unless it says so, and unknown fields are
// ignored. The decoders below follow those rules over values read by
// parseSerdeJSON, and word their errors as serde does.

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

// fleetSnapshot is the Fleet responses export reads, as
// `.data/<agent-id>/agent.json` stores them.
type fleetSnapshot struct {
	// Agent is `GET /v1/fleet/agents/{id}?include=files`.
	Agent any
	// Schedules is every item of `GET /v1/fleet/agents/{id}/schedules`.
	Schedules []any
	// McpServers is `GET /v1/fleet/mcp-servers`, reduced so no header value
	// is saved.
	McpServers []fleetWorkspaceMcpServer
	// Connections are the workspace's connections, to tell which slugs
	// already exist.
	Connections []fleetWorkspaceConnection
	// ManagedToolsAskFirst holds, for each Managed Tools server URL the agent
	// uses (without a trailing slash), the tools its `tools/list` marks to ask
	// before running.
	ManagedToolsAskFirst map[string]fleetAskFirst
	// AccessProfiles is `GET /v1/fleet/access-profiles/{id}` for each of the
	// sandbox's `policy_ids`. Credentials in them are workspace secret names,
	// not values.
	AccessProfiles []any
	// MiddlewareBetaConfirmed is whether Fleet confirmed the middleware beta,
	// so a missing `middleware` means the agent has none.
	MiddlewareBetaConfirmed bool
	// Triggers are the caller's `GET /v1/triggers/list?agent_id=`
	// registrations. TriggersRead is false when Trigger Server refused the
	// list.
	Triggers     []fleetTriggerRegistration
	TriggersRead bool
}

// fleetAskFirst is one Managed Tools server's default approvals. Read is
// false when that lookup failed.
type fleetAskFirst struct {
	Read bool
	// Names are sorted and distinct.
	Names []string
}

func (a fleetAskFirst) contains(tool string) bool {
	return a.Read && slices.Contains(a.Names, tool)
}

// fleetTriggerRegistration is a Trigger Server registration: a channel or
// inbox trigger. Reduced to what export reads, so no app ids or OAuth provider
// are saved.
type fleetTriggerRegistration struct {
	TemplateID string
	// Status is `active` or `paused`.
	Status string
	Config fleetTriggerConfig
}

// fleetTriggerConfig is the registration's settings. Custom Slack apps set
// the first three (app/triggers/slack/custom_app.py); the shared Slack app
// sets ChannelName.
type fleetTriggerConfig struct {
	AppName *string
	// TriggerMode is `mention`, `thread` or `channel`.
	TriggerMode      *string
	AllowBotTriggers *bool
	ChannelName      *string
}

// fleetWorkspaceMcpServer is a workspace MCP server, as much of it as export
// needs.
type fleetWorkspaceMcpServer struct {
	Name     string
	URL      string
	AuthType fleetMcpAuthType
	// Headers are the names of the headers the server sends. The API also
	// returns each value, which has no field here so it is never read or
	// saved.
	Headers []string
}

// fleetMcpAuthType is how a workspace MCP server signs in (`auth_type` in the
// Fleet API).
type fleetMcpAuthType string

const (
	fleetMcpAuthOAuth   fleetMcpAuthType = "oauth"
	fleetMcpAuthHeaders fleetMcpAuthType = "headers"
	fleetMcpAuthNone    fleetMcpAuthType = "none"
)

type fleetWorkspaceConnection struct {
	// ID is the Agent Auth connection id, which access profile rules refer to.
	ID   string
	Slug string
	// Kind is `secret` or `oauth2`.
	Kind string
}

type fleetAgent struct {
	Name         string
	SystemPrompt *string
	Model        *fleetAgentModel
	Backend      *fleetAgentBackend
	Tools        *fleetToolsConfig
	Subagents    []fleetSubagentSpec
	Middleware   []fleetAgentMiddleware
	Files        map[string]fleetFileEntry
	Permissions  *fleetPermissions

	// The rest comes from the other saved responses, not the agent's.
	Schedules               []fleetSchedule
	MiddlewareBetaConfirmed bool
	WorkspaceMcpServers     []fleetWorkspaceMcpServer
	WorkspaceConnections    []fleetWorkspaceConnection
	ManagedToolsAskFirst    map[string]fleetAskFirst
	AccessProfiles          []fleetAccessProfile
	Triggers                []fleetTriggerRegistration
	TriggersRead            bool
}

type fleetAgentModel struct {
	// ID is `provider:model` for built-in models, a workspace model id
	// otherwise.
	ID string
}

type fleetAgentBackend struct {
	// Kind is `state` (no computer), `sandbox` or `computer_environment`.
	Kind          string
	SandboxConfig *fleetSandboxConfig
}

type fleetSandboxConfig struct {
	// Scope is `thread` (one sandbox per thread) or `agent` (one for every
	// thread).
	Scope      string
	SnapshotID *string
	// PolicyIDs are access profiles, fetched into fleetSnapshot.AccessProfiles.
	PolicyIDs              []string
	IdleTTLSeconds         *uint64
	DeleteAfterStopSeconds *uint64
}

// fleetAccessProfile is a Fleet access profile (sandbox policy): what the
// sandbox may reach and which credentials its proxy adds
// (smith-go/fleet/accessprofiles/types.go).
type fleetAccessProfile struct {
	ID      string
	Rules   []fleetAccessRule
	Network *fleetNetwork
	// ProxyRules are AWS and GCP signing rules; their credentials are
	// workspace secret names.
	ProxyRules []any
	EnvVars    map[string]string
}

// fleetAccessRule adds Inject headers, filled from Source, to requests for
// MatchHosts.
type fleetAccessRule struct {
	MatchHosts []string
	Source     fleetRuleSource
	Inject     []fleetInject
}

type fleetRuleSource struct {
	// Kind is `secret`, `connection` (an OAuth provider) or `agent_auth`.
	Kind         string
	ProviderID   string
	ConnectionID string
	// Key is the workspace secret's name.
	Key string
	// Scopes are the OAuth scopes a `connection` source requests.
	Scopes []string
}

type fleetInject struct {
	Header string
	Value  fleetInjectValue
}

// fleetInjectValue is a header value: `template`, or `http_basic` from
// Username and Password. `{value}` and `{access_token}` stand for the
// credential.
type fleetInjectValue struct {
	Kind     string
	Template string
	Username string
	Password string
}

type fleetNetwork struct {
	// Kind is `allow`, `deny` or `block_all`.
	Kind  string
	Hosts []string
}

type fleetToolsConfig struct {
	Tools []fleetToolEntry
	// InterruptConfig maps a tool name to `true`, `false`, or an approval
	// config object.
	InterruptConfig map[string]any
}

// fleetToolEntry is a `tools.json` entry. Fleet also accepts a bare tool name
// (IsName), and an entry without a URL; both mean its own built-in tool
// server.
type fleetToolEntry struct {
	IsName        bool
	Name          *string
	McpServerURL  *string
	McpServerName *string
}

// fleetIdentity is whose credentials the Fleet agent runs with.
type fleetIdentity int

const (
	// fleetIdentityPersonal is the caller's own credentials; Fleet's default.
	fleetIdentityPersonal fleetIdentity = iota
	// fleetIdentityShared is one set of credentials for every caller.
	fleetIdentityShared
)

type fleetPermissions struct {
	Identity fleetIdentity
	// Visibility is `user` (private to its owner, the default) or `tenant`
	// (published to the workspace).
	Visibility string
	// SharedUsers maps an access level (`read`, `run`, `write`) to the user
	// ids granted it.
	SharedUsers map[string][]string
}

// isShared reports whether anyone besides the owner can open the agent.
func (p *fleetPermissions) isShared() bool {
	if p.Visibility == "tenant" {
		return true
	}
	for _, users := range p.SharedUsers {
		if len(users) > 0 {
			return true
		}
	}
	return false
}

// fleetSubagentSpec is a Fleet subagent, from `subagents/<name>/AGENTS.md`
// and `tools.json`.
type fleetSubagentSpec struct {
	Name        string
	Description string
	// Model is nil to run on the agent's model.
	Model *fleetAgentModel
	// Fleet echoes the prompt as Instructions too, its older name.
	SystemPrompt string
	Instructions string
	Tools        *fleetToolsConfig
}

type fleetAgentMiddleware struct {
	ID string
	// IsEnabled defaults to true: Fleet treats middleware without
	// `is_enabled` as enabled.
	IsEnabled bool
}

type fleetFileEntry struct {
	// Kind is `file` (inline, the default) or `skill` (a linked workspace
	// skill).
	Kind    string
	Content string
}

type fleetSchedule struct {
	Cron string
}

// sortedKeys is the keys of m in order, as a Rust BTreeMap iterates them.
func sortedKeys[V any](m map[string]V) []string {
	return slices.Sorted(maps.Keys(m))
}

// parseFleetAgent reads the agent response alone, without the other saved
// responses.
func parseFleetAgent(agent any) (*fleetAgent, error) {
	parsed, err := decodeFleetAgent(agent)
	if err != nil {
		return nil, fmt.Errorf("Fleet agent response is not in the expected shape: %w", err)
	}
	return &parsed, nil
}

func fleetAgentFromSnapshot(snapshot *fleetSnapshot) (*fleetAgent, error) {
	agent, err := parseFleetAgent(snapshot.Agent)
	if err != nil {
		return nil, err
	}
	agent.MiddlewareBetaConfirmed = snapshot.MiddlewareBetaConfirmed
	agent.WorkspaceMcpServers = snapshot.McpServers
	agent.WorkspaceConnections = snapshot.Connections
	agent.ManagedToolsAskFirst = snapshot.ManagedToolsAskFirst
	agent.Triggers = snapshot.Triggers
	agent.TriggersRead = snapshot.TriggersRead
	agent.AccessProfiles, err = serdeSeq(snapshot.AccessProfiles, decodeFleetAccessProfile)
	if err != nil {
		return nil, fmt.Errorf("Fleet access profile is not in the expected shape: %w", err)
	}
	agent.Schedules, err = serdeSeq(snapshot.Schedules, decodeFleetSchedule)
	if err != nil {
		return nil, fmt.Errorf("Fleet schedule is not in the expected shape: %w", err)
	}
	return agent, nil
}

// parseFleetSnapshot reads the text of a saved `agent.json`.
func parseFleetSnapshot(text string) (*fleetSnapshot, error) {
	value, err := parseSerdeJSON(text)
	if err != nil {
		return nil, err
	}
	snapshot := &fleetSnapshot{
		// Snapshots saved before these fields existed came from the beta, and
		// weren't asked for channels.
		MiddlewareBetaConfirmed: true,
		TriggersRead:            true,
		ManagedToolsAskFirst:    map[string]fleetAskFirst{},
	}
	seen, err := serdeStruct(value, "Snapshot", map[string]func(any) error{
		"agent": func(v any) error {
			snapshot.Agent = v
			return nil
		},
		"schedules": func(v any) (err error) {
			snapshot.Schedules, err = serdeSeq(v, serdeAny)
			return err
		},
		"mcp_servers": func(v any) (err error) {
			snapshot.McpServers, err = serdeSeq(v, decodeFleetWorkspaceMcpServer)
			return err
		},
		"connections": func(v any) (err error) {
			snapshot.Connections, err = serdeSeq(v, decodeFleetWorkspaceConnection)
			return err
		},
		"managed_tools_ask_first": func(v any) (err error) {
			snapshot.ManagedToolsAskFirst, err = serdeMap(v, func(v any) (fleetAskFirst, error) {
				if v == nil {
					return fleetAskFirst{}, nil
				}
				names, err := serdeSeq(v, serdeStr)
				if err != nil {
					return fleetAskFirst{}, err
				}
				slices.Sort(names)
				return fleetAskFirst{Read: true, Names: slices.Compact(names)}, nil
			})
			return err
		},
		"access_profiles": func(v any) (err error) {
			snapshot.AccessProfiles, err = serdeSeq(v, serdeAny)
			return err
		},
		"middleware_beta_confirmed": func(v any) (err error) {
			snapshot.MiddlewareBetaConfirmed, err = serdeBool(v)
			return err
		},
		"triggers": func(v any) (err error) {
			if v == nil {
				snapshot.Triggers, snapshot.TriggersRead = nil, false
				return nil
			}
			snapshot.Triggers, err = serdeSeq(v, decodeFleetTriggerRegistration)
			return err
		},
	})
	if err != nil {
		return nil, err
	}
	return snapshot, serdeRequire(seen, "agent", "schedules")
}

// json is the snapshot as serde serializes it, for `agent.json`.
func (s *fleetSnapshot) json() *OrderedObject {
	out := NewOrderedObject()
	out.Set("agent", s.Agent)
	out.Set("schedules", orEmpty(s.Schedules))
	servers := []any{}
	for _, server := range s.McpServers {
		headers := []any{}
		for _, key := range server.Headers {
			header := NewOrderedObject()
			header.Set("key", key)
			headers = append(headers, header)
		}
		item := NewOrderedObject()
		item.Set("name", server.Name)
		item.Set("url", server.URL)
		item.Set("auth_type", string(server.AuthType))
		item.Set("headers", headers)
		servers = append(servers, item)
	}
	out.Set("mcp_servers", servers)
	connections := []any{}
	for _, connection := range s.Connections {
		item := NewOrderedObject()
		item.Set("id", connection.ID)
		item.Set("slug", connection.Slug)
		item.Set("kind", connection.Kind)
		connections = append(connections, item)
	}
	out.Set("connections", connections)
	askFirst := NewOrderedObject()
	for _, url := range sortedKeys(s.ManagedToolsAskFirst) {
		if entry := s.ManagedToolsAskFirst[url]; entry.Read {
			askFirst.Set(url, stringValues(entry.Names))
		} else {
			askFirst.Set(url, nil)
		}
	}
	out.Set("managed_tools_ask_first", askFirst)
	out.Set("access_profiles", orEmpty(s.AccessProfiles))
	out.Set("middleware_beta_confirmed", s.MiddlewareBetaConfirmed)
	if !s.TriggersRead {
		out.Set("triggers", nil)
		return out
	}
	triggers := []any{}
	for _, trigger := range s.Triggers {
		config := NewOrderedObject()
		if trigger.Config.AppName != nil {
			config.Set("app_name", *trigger.Config.AppName)
		}
		if trigger.Config.TriggerMode != nil {
			config.Set("trigger_mode", *trigger.Config.TriggerMode)
		}
		if trigger.Config.AllowBotTriggers != nil {
			config.Set("allow_bot_triggers", *trigger.Config.AllowBotTriggers)
		}
		if trigger.Config.ChannelName != nil {
			config.Set("channel_name", *trigger.Config.ChannelName)
		}
		item := NewOrderedObject()
		item.Set("template_id", trigger.TemplateID)
		item.Set("status", trigger.Status)
		item.Set("config", config)
		triggers = append(triggers, item)
	}
	out.Set("triggers", triggers)
	return out
}

func orEmpty(values []any) []any {
	if values == nil {
		return []any{}
	}
	return values
}

func stringValues(values []string) []any {
	out := make([]any, len(values))
	for index, value := range values {
		out[index] = value
	}
	return out
}

func decodeFleetTriggerRegistration(value any) (fleetTriggerRegistration, error) {
	var trigger fleetTriggerRegistration
	seen, err := serdeStruct(value, "TriggerRegistration", map[string]func(any) error{
		"template_id": func(v any) (err error) { trigger.TemplateID, err = serdeStr(v); return err },
		"status":      func(v any) (err error) { trigger.Status, err = serdeStr(v); return err },
		"config": func(v any) (err error) {
			if v == nil {
				return nil
			}
			_, err = serdeStruct(v, "TriggerConfig", map[string]func(any) error{
				"app_name":           func(v any) (err error) { trigger.Config.AppName, err = serdeOpt(v, serdeStr); return err },
				"trigger_mode":       func(v any) (err error) { trigger.Config.TriggerMode, err = serdeOpt(v, serdeStr); return err },
				"allow_bot_triggers": func(v any) (err error) { trigger.Config.AllowBotTriggers, err = serdeOpt(v, serdeBool); return err },
				"channel_name":       func(v any) (err error) { trigger.Config.ChannelName, err = serdeOpt(v, serdeStr); return err },
			})
			return err
		},
	})
	if err != nil {
		return trigger, err
	}
	return trigger, serdeRequire(seen, "template_id")
}

func decodeFleetWorkspaceMcpServer(value any) (fleetWorkspaceMcpServer, error) {
	server := fleetWorkspaceMcpServer{AuthType: fleetMcpAuthNone}
	_, err := serdeStruct(value, "WorkspaceMcpServer", map[string]func(any) error{
		"name": func(v any) (err error) { server.Name, err = serdeStr(v); return err },
		"url":  func(v any) (err error) { server.URL, err = serdeStr(v); return err },
		"auth_type": func(v any) error {
			text, ok := v.(string)
			if !ok {
				return serdeInvalidType(v, "variant identifier")
			}
			switch fleetMcpAuthType(text) {
			case fleetMcpAuthOAuth, fleetMcpAuthHeaders:
				server.AuthType = fleetMcpAuthType(text)
			default:
				server.AuthType = fleetMcpAuthNone
			}
			return nil
		},
		"headers": func(v any) (err error) {
			if v == nil {
				return nil
			}
			server.Headers, err = serdeSeq(v, func(v any) (string, error) {
				var key string
				seen, err := serdeStruct(v, "HeaderName", map[string]func(any) error{
					"key": func(v any) (err error) { key, err = serdeStr(v); return err },
				})
				if err != nil {
					return "", err
				}
				return key, serdeRequire(seen, "key")
			})
			return err
		},
	})
	return server, err
}

func decodeFleetWorkspaceConnection(value any) (fleetWorkspaceConnection, error) {
	var connection fleetWorkspaceConnection
	seen, err := serdeStruct(value, "WorkspaceConnection", map[string]func(any) error{
		"id":   func(v any) (err error) { connection.ID, err = serdeStr(v); return err },
		"slug": func(v any) (err error) { connection.Slug, err = serdeStr(v); return err },
		"kind": func(v any) (err error) { connection.Kind, err = serdeStr(v); return err },
	})
	if err != nil {
		return connection, err
	}
	return connection, serdeRequire(seen, "slug", "kind")
}

func decodeFleetAgent(value any) (fleetAgent, error) {
	var agent fleetAgent
	seen, err := serdeStruct(value, "FleetAgent", map[string]func(any) error{
		"name":          func(v any) (err error) { agent.Name, err = serdeStr(v); return err },
		"system_prompt": func(v any) (err error) { agent.SystemPrompt, err = serdeOpt(v, serdeStr); return err },
		"model":         func(v any) (err error) { agent.Model, err = serdeOpt(v, decodeFleetAgentModel); return err },
		"backend":       func(v any) (err error) { agent.Backend, err = serdeOpt(v, decodeFleetAgentBackend); return err },
		"tools":         func(v any) (err error) { agent.Tools, err = serdeOpt(v, decodeFleetToolsConfig); return err },
		"subagents":     func(v any) (err error) { agent.Subagents, err = serdeSeq(v, decodeFleetSubagentSpec); return err },
		"middleware":    func(v any) (err error) { agent.Middleware, err = serdeSeq(v, decodeFleetAgentMiddleware); return err },
		"files":         func(v any) (err error) { agent.Files, err = serdeMap(v, decodeFleetFileEntry); return err },
		"permissions":   func(v any) (err error) { agent.Permissions, err = serdeOpt(v, decodeFleetPermissions); return err },
	})
	if err != nil {
		return agent, err
	}
	return agent, serdeRequire(seen, "name")
}

func decodeFleetAgentModel(value any) (fleetAgentModel, error) {
	var model fleetAgentModel
	_, err := serdeStruct(value, "AgentModel", map[string]func(any) error{
		"id": func(v any) (err error) { model.ID, err = serdeStr(v); return err },
	})
	return model, err
}

func decodeFleetAgentBackend(value any) (fleetAgentBackend, error) {
	var backend fleetAgentBackend
	_, err := serdeStruct(value, "AgentBackend", map[string]func(any) error{
		"type": func(v any) (err error) { backend.Kind, err = serdeStr(v); return err },
		"sandbox_config": func(v any) (err error) {
			backend.SandboxConfig, err = serdeOpt(v, decodeFleetSandboxConfig)
			return err
		},
	})
	return backend, err
}

func decodeFleetSandboxConfig(value any) (fleetSandboxConfig, error) {
	var config fleetSandboxConfig
	_, err := serdeStruct(value, "SandboxConfig", map[string]func(any) error{
		"scope":                     func(v any) (err error) { config.Scope, err = serdeStr(v); return err },
		"snapshot_id":               func(v any) (err error) { config.SnapshotID, err = serdeOpt(v, serdeStr); return err },
		"policy_ids":                func(v any) (err error) { config.PolicyIDs, err = serdeNullOr(v, serdeStrings); return err },
		"idle_ttl_seconds":          func(v any) (err error) { config.IdleTTLSeconds, err = serdeOpt(v, serdeU64); return err },
		"delete_after_stop_seconds": func(v any) (err error) { config.DeleteAfterStopSeconds, err = serdeOpt(v, serdeU64); return err },
	})
	return config, err
}

func decodeFleetAccessProfile(value any) (fleetAccessProfile, error) {
	var profile fleetAccessProfile
	_, err := serdeStruct(value, "AccessProfile", map[string]func(any) error{
		"id": func(v any) (err error) { profile.ID, err = serdeStr(v); return err },
		"rules": func(v any) (err error) {
			profile.Rules, err = serdeNullOr(v, func(v any) ([]fleetAccessRule, error) { return serdeSeq(v, decodeFleetAccessRule) })
			return err
		},
		"network": func(v any) (err error) { profile.Network, err = serdeOpt(v, decodeFleetNetwork); return err },
		"proxy_rules": func(v any) (err error) {
			profile.ProxyRules, err = serdeNullOr(v, func(v any) ([]any, error) { return serdeSeq(v, serdeAny) })
			return err
		},
		"env_vars": func(v any) (err error) {
			profile.EnvVars, err = serdeNullOr(v, func(v any) (map[string]string, error) { return serdeMap(v, serdeStr) })
			return err
		},
	})
	return profile, err
}

func decodeFleetAccessRule(value any) (fleetAccessRule, error) {
	var rule fleetAccessRule
	seen, err := serdeStruct(value, "AccessRule", map[string]func(any) error{
		"match_hosts": func(v any) (err error) { rule.MatchHosts, err = serdeStrings(v); return err },
		"source":      func(v any) (err error) { rule.Source, err = decodeFleetRuleSource(v); return err },
		"inject":      func(v any) (err error) { rule.Inject, err = serdeSeq(v, decodeFleetInject); return err },
	})
	if err != nil {
		return rule, err
	}
	return rule, serdeRequire(seen, "source")
}

func decodeFleetRuleSource(value any) (fleetRuleSource, error) {
	var source fleetRuleSource
	seen, err := serdeStruct(value, "RuleSource", map[string]func(any) error{
		"type":          func(v any) (err error) { source.Kind, err = serdeStr(v); return err },
		"provider_id":   func(v any) (err error) { source.ProviderID, err = serdeStr(v); return err },
		"connection_id": func(v any) (err error) { source.ConnectionID, err = serdeStr(v); return err },
		"key":           func(v any) (err error) { source.Key, err = serdeStr(v); return err },
		"scopes":        func(v any) (err error) { source.Scopes, err = serdeNullOr(v, serdeStrings); return err },
	})
	if err != nil {
		return source, err
	}
	return source, serdeRequire(seen, "type")
}

func decodeFleetInject(value any) (fleetInject, error) {
	var inject fleetInject
	seen, err := serdeStruct(value, "Inject", map[string]func(any) error{
		"header": func(v any) (err error) { inject.Header, err = serdeStr(v); return err },
		"value": func(v any) error {
			seen, err := serdeStruct(v, "InjectValue", map[string]func(any) error{
				"type":     func(v any) (err error) { inject.Value.Kind, err = serdeStr(v); return err },
				"template": func(v any) (err error) { inject.Value.Template, err = serdeStr(v); return err },
				"username": func(v any) (err error) { inject.Value.Username, err = serdeStr(v); return err },
				"password": func(v any) (err error) { inject.Value.Password, err = serdeStr(v); return err },
			})
			if err != nil {
				return err
			}
			return serdeRequire(seen, "type")
		},
	})
	if err != nil {
		return inject, err
	}
	return inject, serdeRequire(seen, "header", "value")
}

func decodeFleetNetwork(value any) (fleetNetwork, error) {
	var network fleetNetwork
	seen, err := serdeStruct(value, "Network", map[string]func(any) error{
		"type":  func(v any) (err error) { network.Kind, err = serdeStr(v); return err },
		"hosts": func(v any) (err error) { network.Hosts, err = serdeNullOr(v, serdeStrings); return err },
	})
	if err != nil {
		return network, err
	}
	return network, serdeRequire(seen, "type")
}

func decodeFleetToolsConfig(value any) (fleetToolsConfig, error) {
	var config fleetToolsConfig
	_, err := serdeStruct(value, "ToolsConfig", map[string]func(any) error{
		"tools": func(v any) (err error) {
			config.Tools, err = serdeNullOr(v, func(v any) ([]fleetToolEntry, error) { return serdeSeq(v, decodeFleetToolEntry) })
			return err
		},
		"interrupt_config": func(v any) (err error) {
			config.InterruptConfig, err = serdeNullOr(v, func(v any) (map[string]any, error) { return serdeMap(v, serdeAny) })
			return err
		},
	})
	return config, err
}

func decodeFleetToolEntry(value any) (fleetToolEntry, error) {
	if name, ok := value.(string); ok {
		return fleetToolEntry{IsName: true, Name: &name}, nil
	}
	var entry fleetToolEntry
	_, err := serdeStruct(value, "ToolSpec", map[string]func(any) error{
		"name":            func(v any) (err error) { entry.Name, err = serdeOpt(v, serdeStr); return err },
		"mcp_server_url":  func(v any) (err error) { entry.McpServerURL, err = serdeOpt(v, serdeStr); return err },
		"mcp_server_name": func(v any) (err error) { entry.McpServerName, err = serdeOpt(v, serdeStr); return err },
	})
	if err != nil {
		return entry, errors.New("data did not match any variant of untagged enum ToolEntry")
	}
	return entry, nil
}

func decodeFleetPermissions(value any) (fleetPermissions, error) {
	var permissions fleetPermissions
	_, err := serdeStruct(value, "Permissions", map[string]func(any) error{
		"identity": func(v any) error {
			text, ok := v.(string)
			if !ok {
				return serdeInvalidType(v, "variant identifier")
			}
			if text == "shared" {
				permissions.Identity = fleetIdentityShared
			}
			return nil
		},
		"visibility": func(v any) (err error) { permissions.Visibility, err = serdeStr(v); return err },
		"shared_users": func(v any) (err error) {
			permissions.SharedUsers, err = serdeNullOr(v, func(v any) (map[string][]string, error) {
				return serdeMap(v, func(v any) ([]string, error) { return serdeNullOr(v, serdeStrings) })
			})
			return err
		},
	})
	return permissions, err
}

func decodeFleetSubagentSpec(value any) (fleetSubagentSpec, error) {
	var spec fleetSubagentSpec
	seen, err := serdeStruct(value, "SubagentSpec", map[string]func(any) error{
		"name":          func(v any) (err error) { spec.Name, err = serdeStr(v); return err },
		"description":   func(v any) (err error) { spec.Description, err = serdeStr(v); return err },
		"model":         func(v any) (err error) { spec.Model, err = serdeOpt(v, decodeFleetAgentModel); return err },
		"system_prompt": func(v any) (err error) { spec.SystemPrompt, err = serdeStr(v); return err },
		"instructions":  func(v any) (err error) { spec.Instructions, err = serdeStr(v); return err },
		"tools":         func(v any) (err error) { spec.Tools, err = serdeOpt(v, decodeFleetToolsConfig); return err },
	})
	if err != nil {
		return spec, err
	}
	return spec, serdeRequire(seen, "name")
}

func decodeFleetAgentMiddleware(value any) (fleetAgentMiddleware, error) {
	middleware := fleetAgentMiddleware{IsEnabled: true}
	seen, err := serdeStruct(value, "AgentMiddleware", map[string]func(any) error{
		"id":         func(v any) (err error) { middleware.ID, err = serdeStr(v); return err },
		"is_enabled": func(v any) (err error) { middleware.IsEnabled, err = serdeBool(v); return err },
	})
	if err != nil {
		return middleware, err
	}
	return middleware, serdeRequire(seen, "id")
}

func decodeFleetFileEntry(value any) (fleetFileEntry, error) {
	var entry fleetFileEntry
	_, err := serdeStruct(value, "FileEntry", map[string]func(any) error{
		"type":    func(v any) (err error) { entry.Kind, err = serdeStr(v); return err },
		"content": func(v any) (err error) { entry.Content, err = serdeStr(v); return err },
	})
	return entry, err
}

func decodeFleetSchedule(value any) (fleetSchedule, error) {
	var schedule fleetSchedule
	seen, err := serdeStruct(value, "Schedule", map[string]func(any) error{
		"cron": func(v any) (err error) { schedule.Cron, err = serdeStr(v); return err },
	})
	if err != nil {
		return schedule, err
	}
	return schedule, serdeRequire(seen, "cron")
}

// serdeStruct reads a JSON object as a serde struct named name: each known
// field is handed to its reader in the order the object lists them, and
// unknown fields are ignored. It returns the known fields that were present.
func serdeStruct(value any, name string, fields map[string]func(any) error) (map[string]bool, error) {
	object, ok := value.(*OrderedObject)
	if !ok {
		return nil, serdeInvalidType(value, "struct "+name)
	}
	seen := map[string]bool{}
	for _, key := range object.keys {
		read, known := fields[key]
		if !known {
			continue
		}
		if err := read(object.values[key]); err != nil {
			return nil, err
		}
		seen[key] = true
	}
	return seen, nil
}

// serdeRequire fails for the first of fields that seen lacks.
func serdeRequire(seen map[string]bool, fields ...string) error {
	for _, field := range fields {
		if !seen[field] {
			return fmt.Errorf("missing field `%s`", field)
		}
	}
	return nil
}

func serdeInvalidType(value any, expected string) error {
	var found string
	switch typed := value.(type) {
	case nil:
		found = "null"
	case bool:
		found = fmt.Sprintf("boolean `%t`", typed)
	case json.Number:
		if strings.ContainsAny(typed.String(), ".eE") {
			found = fmt.Sprintf("floating point `%s`", serdeJSONNumber(typed))
		} else {
			found = fmt.Sprintf("integer `%s`", typed)
		}
	case string:
		found = "string " + rustDebug(typed)
	case []any:
		found = "sequence"
	default:
		found = "map"
	}
	return fmt.Errorf("invalid type: %s, expected %s", found, expected)
}

func serdeAny(value any) (any, error) { return value, nil }

func serdeStr(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", serdeInvalidType(value, "a string")
	}
	return text, nil
}

func serdeBool(value any) (bool, error) {
	flag, ok := value.(bool)
	if !ok {
		return false, serdeInvalidType(value, "a boolean")
	}
	return flag, nil
}

func serdeU64(value any) (uint64, error) {
	number, ok := value.(json.Number)
	if !ok || strings.ContainsAny(number.String(), ".eE") {
		return 0, serdeInvalidType(value, "u64")
	}
	parsed, err := strconv.ParseUint(number.String(), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid value: integer `%s`, expected u64", number)
	}
	return parsed, nil
}

func serdeStrings(value any) ([]string, error) { return serdeSeq(value, serdeStr) }

// serdeSeq reads a JSON array. The result is never nil.
func serdeSeq[T any](value any, item func(any) (T, error)) ([]T, error) {
	values, ok := value.([]any)
	if !ok {
		return nil, serdeInvalidType(value, "a sequence")
	}
	out := make([]T, 0, len(values))
	for _, raw := range values {
		decoded, err := item(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, decoded)
	}
	return out, nil
}

// serdeMap reads a JSON object with string keys.
func serdeMap[T any](value any, item func(any) (T, error)) (map[string]T, error) {
	object, ok := value.(*OrderedObject)
	if !ok {
		return nil, serdeInvalidType(value, "a map")
	}
	out := make(map[string]T, len(object.keys))
	for _, key := range object.keys {
		decoded, err := item(object.values[key])
		if err != nil {
			return nil, err
		}
		out[key] = decoded
	}
	return out, nil
}

// serdeOpt reads an Option: null is nil.
func serdeOpt[T any](value any, item func(any) (T, error)) (*T, error) {
	if value == nil {
		return nil, nil
	}
	decoded, err := item(value)
	if err != nil {
		return nil, err
	}
	return &decoded, nil
}

// serdeNullOr reads a field for which null means its default. Fleet sends
// null for these when `tools.json` was written without them.
func serdeNullOr[T any](value any, item func(any) (T, error)) (T, error) {
	if value == nil {
		var zero T
		return zero, nil
	}
	return item(value)
}
