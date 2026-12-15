package mda

// Port of crates/mda/src/fleet_export/mappers/tools/mod.rs: Fleet tools
// become MCP servers in `tools/mcp.*`, one per server URL.

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// fleetToolServerHost is Fleet's own tool server. Only Fleet can call it.
const fleetToolServerHost = "tools.langchain.com"

// fleetMaxKeyLen is the longest connection slug Agent Auth accepts; server
// keys double as slugs.
const fleetMaxKeyLen = 64

// fleetMaxToolNameLen is the longest tool name some model providers accept.
const fleetMaxToolNameLen = 64

// managedToolsMcpRoutes are the path segments of Managed Tools MCP URLs. They
// match at the origin on SaaS and under `<installation>/api` on self-hosted.
var managedToolsMcpRoutes = []string{
	"/v1/managed-tools/servers/",
	"/v1/managed-tools/kits/",
	"/v1/managed-tools/gateways/",
}

// fleetToolGroup is the tools `tools.json` lists for one MCP server URL.
type fleetToolGroup struct {
	// url is the URL as Fleet stored it, written out unchanged.
	url string
	// serverName is Fleet's display name for the server, the first one any
	// tool gave; "" when none did.
	serverName string
	tools      map[string]bool
}

// mapFleetTools turns the agent's `tools.json` into the `mcp` definition, and
// each subagent's into its `mcp`. Fleet gives a subagent only its own tools,
// so each list keeps its own:
//
//	| A subagent's exported servers      | `mcp`                                  |
//	|------------------------------------|----------------------------------------|
//	| none                               | `[]`                                   |
//	| the agent's, with the same tools   | `[mcp]`                                |
//	| anything else                      | its own definition in `tools/mcp`      |
//
// For each list, the agent's first:
//
//  1. Group tools by server URL (see fleetGroupByURL).
//  2. Turn each URL into one server, the first of these that fits. A URL
//     another list already turned into a server reuses it, so the agent and
//     its subagents share one key and connection per server.
//     - Managed Tools: written as is, with no connection. LangSmith signs the
//     caller in when a tool first runs.
//     - A server in the workspace's Fleet MCP server list: written with the
//     connection its Fleet auth maps to (see fleetMcpConnection). One whose
//     connection is agent-owned is written commented out, since that
//     connection can only be created after the first deploy.
//     - Anything else: export can't tell how it signs in, so it isn't
//     exported.
//  3. Carry over the list's approval rules (see fleetApprovalRules) and list
//     each new connection under "Connections to create".
//
// Runs after the subagents mapper, which adds the subagents this fills in.
func mapFleetTools(agent *fleetAgent, out *fleetExport) {
	out.claimedFiles["tools.json"] = true
	for _, spec := range agent.Subagents {
		out.claimedFiles[fmt.Sprintf("subagents/%s/tools.json", spec.Name)] = true
	}
	shared := agent.Permissions != nil && agent.Permissions.Identity == fleetIdentityShared
	keys := map[string]bool{}
	// Keyed like fleetGroupByURL; nil for a URL export can't sign in to.
	built := map[string]*McpServer{}
	// Too-long names already warned about.
	warnedNames := map[string]bool{}
	var agentServers []McpServer
	definitionStems := map[string]bool{}
	var subagentUnmatched []string
	// Managed Tools servers whose default approvals couldn't be read, warned
	// once.
	unreadDefaults := map[string]bool{}

	type toolList struct {
		// subagent is the index of the subagent the list belongs to, -1 for
		// the agent's own.
		subagent int
		name     string
		config   *fleetToolsConfig
	}
	lists := []toolList{{subagent: -1, config: agent.Tools}}
	for index, spec := range agent.Subagents {
		lists = append(lists, toolList{subagent: index, name: spec.Name, config: spec.Tools})
	}
	for _, list := range lists {
		var entries []fleetToolEntry
		if list.config != nil {
			entries = list.config.Tools
		}
		byURL, builtin := fleetGroupByURL(entries)
		// A subagent's are named, since the subagent itself is still exported.
		summary, owner := "", ""
		if list.subagent >= 0 {
			summary = fmt.Sprintf("subagent `%s`: ", list.name)
			owner = fmt.Sprintf(" in subagent `%s`", list.name)
		}
		if len(builtin) > 0 {
			out.report.skip("tools",
				fmt.Sprintf("%s%d Fleet built-in tools", summary, len(builtin)),
				fmt.Sprintf("Fleet built-in tools%s aren't supported yet: %s", owner, strings.Join(builtin, ", ")))
		}

		servers := []McpServer{}
		var unknown []string
		var exported []fleetApprovalServer
		for _, normalized := range sortedKeys(byURL) {
			group := byURL[normalized]
			server, seen := built[normalized]
			if !seen {
				var step string
				server, step = fleetBuildServer(agent, normalized, group, shared, keys, out)
				if server != nil {
					if server.Connection != nil {
						fleetReportMcpConnection(agent, server, server.Connection.Slug, step, out)
					}
					if step != "" {
						out.report.AfterFirstDeploy = append(out.report.AfterFirstDeploy, server.Key+": "+step)
					}
				}
				built[normalized] = server
			}
			if server == nil {
				unknown = append(unknown, group.url)
				continue
			}
			tools := sortedKeys(group.tools)
			for _, tool := range tools {
				name := server.Key + "_" + tool
				if len(name) > fleetMaxToolNameLen && !warnedNames[name] {
					warnedNames[name] = true
					out.report.LongToolNames = append(out.report.LongToolNames, name)
				}
			}
			exported = append(exported, fleetApprovalServer{key: server.Key, url: normalized, tools: tools})
			withTools := *server
			withTools.IncludeTools = tools
			servers = append(servers, withTools)
		}
		if len(unknown) > 0 {
			out.report.skip("MCP servers",
				fmt.Sprintf("%s%d not in this workspace", summary, len(unknown)),
				fmt.Sprintf("these servers%s aren't in the workspace's MCP server list, so export can't tell how they sign in: %s", owner, strings.Join(unknown, ", ")))
		}

		interruptOn, unmatched := fleetApprovalRules(list.config, exported, agent.ManagedToolsAskFirst)
		for _, server := range exported {
			if entry, listed := agent.ManagedToolsAskFirst[server.url]; listed && !entry.Read && !unreadDefaults[server.key] {
				unreadDefaults[server.key] = true
				fleetWarnUnreadDefaults(server.key, out)
			}
		}
		if list.subagent < 0 {
			if len(exported) > 0 && len(unmatched) > 0 {
				out.report.warn("Approvals: Fleet has approval rules for tools export didn't carry over: " + strings.Join(unmatched, ", "))
			}
			if len(servers) > 0 {
				out.blueprint.InterruptOn = interruptOn
				agentServers = slices.Clone(servers)
				out.blueprint.McpDefinitions = append(out.blueprint.McpDefinitions, McpDefinition{Name: AgentMCP, Servers: servers})
			}
			continue
		}
		for _, tool := range unmatched {
			subagentUnmatched = append(subagentUnmatched, fmt.Sprintf("%s (%s)", tool, list.name))
		}
		mcp := []string{}
		switch {
		case len(servers) == 0:
		case slices.EqualFunc(servers, agentServers, mcpServersEqual):
			mcp = []string{AgentMCP}
		default:
			definition := fleetUniqueDefinitionStem(definitionStems, list.name) + "_subagent_mcp"
			out.blueprint.McpDefinitions = append(out.blueprint.McpDefinitions, McpDefinition{Name: definition, Servers: servers})
			mcp = []string{definition}
		}
		// The subagents mapper added one entry per Fleet subagent, in order.
		entry := &out.blueprint.Subagents[list.subagent]
		entry.Mcp = mcp
		entry.InterruptOn = interruptOn
	}
	if len(subagentUnmatched) > 0 {
		out.report.warn("Approvals: Fleet has subagent approval rules for tools export didn't carry over: " + strings.Join(subagentUnmatched, ", "))
	}
	if len(out.report.LongToolNames) > 0 {
		out.report.warn(fmt.Sprintf("Tools: %d tool names are longer than %d characters, which some model providers reject. Shorten their server names in tools/mcp; \"Tool names to shorten\" in FLEET_EXPORT.md lists them.", len(out.report.LongToolNames), fleetMaxToolNameLen))
	}
	if len(out.report.AfterFirstDeploy) > 0 {
		out.report.AfterFirstDeploy = append(out.report.AfterFirstDeploy, "Then uncomment those servers in tools/mcp and run `mda deploy` again")
	}
}

func mcpServersEqual(a, b McpServer) bool {
	return a.Key == b.Key && a.URL == b.URL && a.LangsmithAuth == b.LangsmithAuth &&
		(a.Connection == nil) == (b.Connection == nil) && (a.Connection == nil || *a.Connection == *b.Connection) &&
		slices.Equal(a.IncludeTools, b.IncludeTools) &&
		(a.CommentedOut == nil) == (b.CommentedOut == nil) && (a.CommentedOut == nil || *a.CommentedOut == *b.CommentedOut)
}

// managedToolsURLs is the Managed Tools server URLs the agent's and its
// subagents' tools use, sorted and without a trailing slash, as
// fleetAgent.ManagedToolsAskFirst keys them.
func managedToolsURLs(agent *fleetAgent) []string {
	configs := []*fleetToolsConfig{agent.Tools}
	for _, spec := range agent.Subagents {
		configs = append(configs, spec.Tools)
	}
	urls := map[string]bool{}
	for _, config := range configs {
		if config == nil {
			continue
		}
		for _, entry := range config.Tools {
			if entry.IsName || entry.McpServerURL == nil {
				continue
			}
			trimmed := strings.TrimRight(strings.TrimSpace(*entry.McpServerURL), "/")
			if _, ok := managedToolsID(trimmed); ok {
				urls[trimmed] = true
			}
		}
	}
	return sortedKeys(urls)
}

// fleetGroupByURL is one list's tools by MCP server URL, without a trailing
// slash as Fleet compares them, so server keys come out the same on every
// run. Also the Fleet built-in tools, sorted: those without a URL or on
// Fleet's own tool server. Only Fleet can call them, so they aren't exported.
func fleetGroupByURL(entries []fleetToolEntry) (map[string]*fleetToolGroup, []string) {
	byURL := map[string]*fleetToolGroup{}
	builtin := map[string]bool{}
	for _, entry := range entries {
		name, rawURL, serverName := "", "", ""
		if entry.Name != nil {
			name = *entry.Name
		}
		if entry.McpServerURL != nil {
			rawURL = strings.TrimSpace(*entry.McpServerURL)
		}
		if entry.McpServerName != nil {
			serverName = *entry.McpServerName
		}
		if rawURL == "" || isFleetToolServer(rawURL) || name == "" {
			if name == "" {
				name = "(unnamed)"
			}
			builtin[name] = true
			continue
		}
		normalized := strings.TrimRight(rawURL, "/")
		group := byURL[normalized]
		if group == nil {
			group = &fleetToolGroup{url: rawURL, tools: map[string]bool{}}
			byURL[normalized] = group
		}
		group.tools[name] = true
		if group.serverName == "" {
			group.serverName = serverName
		}
	}
	return byURL, sortedKeys(builtin)
}

// fleetBuildServer is a server for one URL, with the step that creates its
// connection after the first deploy when that connection is agent-owned (""
// otherwise), or nil when export can't tell how the server signs in.
func fleetBuildServer(agent *fleetAgent, normalized string, group *fleetToolGroup, shared bool, keys map[string]bool, out *fleetExport) (*McpServer, string) {
	if id, ok := managedToolsID(normalized); ok {
		// Managed Tools signs the caller in itself, so no connection, even
		// when Fleet stored a kit with an API key header. Keyed by its id
		// (`gmail`), or its display name when the id is a UUID.
		base := id
		if !isReadableManagedToolsID(id) {
			base = fleetServerSlug(cmpOr(group.serverName, "managed-tools"))
		}
		return &McpServer{
			Key:           fleetUniqueKey(keys, base, nil),
			URL:           group.url,
			LangsmithAuth: true,
		}, ""
	}
	// Not Managed Tools and not in the workspace list (for example, removed
	// from the workspace since): export can't tell how it signs in.
	workspace := fleetWorkspaceServer(agent, normalized)
	if workspace == nil {
		return nil, ""
	}
	// A server someone added to the workspace in Fleet. Its auth type and
	// header names decide the connection. Keyed by its name, which doubles as
	// the connection slug.
	name := workspace.Name
	if name == "" {
		name = group.serverName
	}
	if name == "" {
		name = cmpOr(urlHost(group.url), "mcp")
	}
	// The key doubles as the connection slug, so it skips workspace
	// connections it must not use: only an OAuth one can be reused for a
	// user-owned server (any other kind would send its secret to this URL),
	// and an agent-owned one is always created new.
	owner, needsConnection := fleetConnectionOwner(workspace, shared)
	key := fleetUniqueKey(keys, fleetServerSlug(name), func(slug string) bool {
		if !needsConnection {
			return false
		}
		return slices.ContainsFunc(agent.WorkspaceConnections, func(existing fleetWorkspaceConnection) bool {
			return existing.Slug == slug && (owner == ConnectionOwnerAgent || existing.Kind != "oauth2")
		})
	})
	connection, step := fleetMcpConnection(workspace, key, group.url, shared, out)
	var commentedOut *string
	if step != "" {
		note := fmt.Sprintf("After your first `mda deploy`, %s.\nThen uncomment this server and deploy again.", step)
		commentedOut = &note
	}
	return &McpServer{
		Key:          key,
		URL:          group.url,
		Connection:   connection,
		CommentedOut: commentedOut,
	}, step
}

func cmpOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

// fleetMcpConnection is the connection a workspace server signs in with, and
// for an agent-owned one, the step that creates it after the first deploy.
//
//	| Fleet auth             | Fleet agent | Connection  | In tools/mcp      |
//	|------------------------|-------------|-------------|-------------------|
//	| OAuth                  | personal    | user-owned  | active            |
//	| OAuth                  | shared      | agent-owned | commented out     |
//	| `Authorization` header | either      | agent-owned | commented out     |
//	| other headers / none   | either      | none        | active            |
//
// A user-owned connection is created by `mda deploy` through the server's
// OAuth discovery. An agent-owned one has to exist before `mda deploy`, but
// creating it needs the deployment, hence the step and the commented-out
// server. Headers other than `Authorization` are warned about, not carried.
func fleetMcpConnection(server *fleetWorkspaceMcpServer, slug, url string, shared bool, out *fleetExport) (*Connection, string) {
	var otherHeaders []string
	for _, name := range server.Headers {
		if !strings.EqualFold(name, "authorization") {
			otherHeaders = append(otherHeaders, name)
		}
	}
	if len(otherHeaders) > 0 {
		out.report.warn(fmt.Sprintf("MCP server `%s` (%s) needs headers export can't set up: %s. Add them to tools/mcp yourself before you deploy.", slug, url, strings.Join(otherHeaders, ", ")))
	}
	owner, ok := fleetConnectionOwner(server, shared)
	if !ok {
		return nil, ""
	}
	afterDeploy := ""
	switch {
	case owner == ConnectionOwnerUser:
	case server.AuthType == fleetMcpAuthOAuth:
		// A shared Fleet agent signs in to one account for every caller.
		afterDeploy = fmt.Sprintf("run `mda connections create %s --mcp %s --authorize` and sign in to the account every caller shares", slug, url)
	default:
		// An MCP connection is sent as `Authorization: Bearer <value>`.
		env := fleetTokenEnv(slug)
		afterDeploy = fmt.Sprintf("set `%s` to the token (without `Bearer `) and run `mda connections create %s --secret-from-env %s`", env, slug, env)
	}
	return &Connection{Slug: slug, Owner: owner}, afterDeploy
}

// fleetConnectionOwner is who owns a workspace server's connection, or false
// when it needs none.
func fleetConnectionOwner(server *fleetWorkspaceMcpServer, shared bool) (ConnectionOwner, bool) {
	switch {
	case server.AuthType == fleetMcpAuthOAuth && shared:
		return ConnectionOwnerAgent, true
	case server.AuthType == fleetMcpAuthOAuth:
		return ConnectionOwnerUser, true
	case slices.ContainsFunc(server.Headers, func(name string) bool { return strings.EqualFold(name, "authorization") }):
		return ConnectionOwnerAgent, true
	}
	return 0, false
}

// fleetReportMcpConnection lists the connection under "Connections to create"
// with its steps, or notes that an existing user-owned connection with the
// same slug is reused. afterDeploy is "" for a user-owned connection.
func fleetReportMcpConnection(agent *fleetAgent, server *McpServer, slug, afterDeploy string, out *fleetExport) {
	url := server.URL
	// A user-owned connection with this slug is reused as is. Agent-owned
	// ones are created per deployment, so they keep their step.
	exists := afterDeploy == "" && slices.ContainsFunc(agent.WorkspaceConnections, func(connection fleetWorkspaceConnection) bool {
		return connection.Slug == slug
	})
	if exists {
		// Nothing to create, so it isn't listed under "Connections to create".
		out.report.note(fmt.Sprintf("Connections: the agent uses your existing `%s` connection for %s.", slug, url))
		return
	}
	if afterDeploy == "" {
		out.report.connection(fleetConnectionToCreate{
			Slug:    slug,
			Summary: fmt.Sprintf("The agent signs in to %s with each user's own account. `mda deploy` creates this connection through the server's OAuth discovery, and each user signs in the first time a tool needs it.", url),
			Steps:   []string{},
		})
		return
	}
	file := "tools/mcp." + out.blueprint.Language.Extension()
	out.report.connection(fleetConnectionToCreate{
		Slug:             slug,
		AfterFirstDeploy: true,
		Summary:          fmt.Sprintf("The agent owns this connection to %s, and a connection the agent owns can only be created once the deployment exists, so the server is commented out in `%s`.", url, file),
		Steps: []string{
			"Deploy: `mda deploy`",
			fleetCapitalize(afterDeploy),
			fmt.Sprintf("In `%s`, uncomment the server `%s`.", file, slug),
			"Deploy again: `mda deploy`",
		},
	})
}

func fleetCapitalize(text string) string {
	first, size := utf8.DecodeRuneInString(text)
	if size == 0 {
		return ""
	}
	return string(unicode.ToUpper(first)) + text[size:]
}

// fleetTokenEnv is a shell variable name for a server's token: letters,
// digits and underscores, not starting with a digit.
func fleetTokenEnv(slug string) string {
	name := fleetEnvName(slug)
	if name != "" && name[0] >= '0' && name[0] <= '9' {
		return "MCP_" + name + "_TOKEN"
	}
	return name + "_TOKEN"
}

func fleetWorkspaceServer(agent *fleetAgent, url string) *fleetWorkspaceMcpServer {
	for index := range agent.WorkspaceMcpServers {
		server := &agent.WorkspaceMcpServers[index]
		if strings.TrimRight(strings.TrimSpace(server.URL), "/") == url {
			return server
		}
	}
	return nil
}

func isFleetToolServer(url string) bool {
	host := urlHost(url)
	return host == fleetToolServerHost || strings.HasSuffix(host, "."+fleetToolServerHost)
}

// managedToolsID is the server or kit id in a Managed Tools URL
// (`.../v1/managed-tools/servers/<id>/mcp`, or `kits/<id>`).
func managedToolsID(rawURL string) (string, bool) {
	parsed, ok := parseAbsoluteURL(rawURL)
	if !ok {
		return "", false
	}
	path := parsed.EscapedPath()
	for _, route := range managedToolsMcpRoutes {
		index := strings.Index(path, route)
		if index < 0 {
			continue
		}
		id, ok := strings.CutSuffix(path[index+len(route):], "/mcp")
		if !ok || id == "" || strings.Contains(id, "/") {
			return "", false
		}
		return id, true
	}
	return "", false
}

// isReadableManagedToolsID tells built-in Managed Tools servers, which have
// slug ids (`gmail`), from servers people register, which have UUIDs: those
// make poor tool name prefixes.
func isReadableManagedToolsID(id string) bool {
	// The forms the Rust CLI's UUID parser reads: 32 hex digits, the
	// hyphenated 8-4-4-4-12 form, and that form in braces or after
	// `urn:uuid:`.
	text := id
	if rest, ok := strings.CutPrefix(text, "urn:uuid:"); ok {
		text = rest
	} else if len(text) == 38 && text[0] == '{' && text[37] == '}' {
		text = text[1:37]
	}
	if isHyphenatedUUID(text) {
		return false
	}
	if len(text) != 32 || text != id {
		return true
	}
	for _, c := range text {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return true
		}
	}
	return false
}

// parseAbsoluteURL parses a URL that has a scheme, as the Rust CLI's URL
// parser requires.
func parseAbsoluteURL(rawURL string) (*url.URL, bool) {
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" {
		return nil, false
	}
	return parsed, true
}

// urlHost is the host of an absolute URL, lowercased, or "" when it has none.
func urlHost(rawURL string) string {
	parsed, ok := parseAbsoluteURL(rawURL)
	if !ok {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

// fleetServerSlug is text made valid as a server key and as a connection
// slug.
func fleetServerSlug(text string) string {
	if slug := CanonicalName(text); slug != "" {
		return slug
	}
	return "mcp"
}

// fleetUniqueKey is base, or `base-2`, `base-3`… when a different server
// already took it or taken rejects it.
func fleetUniqueKey(used map[string]bool, base string, taken func(string) bool) string {
	// Leave room for a suffix within the slug limit.
	if runes := []rune(base); len(runes) > fleetMaxKeyLen-3 {
		base = string(runes[:fleetMaxKeyLen-3])
	}
	base = strings.TrimRight(base, "-")
	key := base
	for n := 2; used[key] || (taken != nil && taken(key)); n++ {
		key = fmt.Sprintf("%s-%d", base, n)
	}
	used[key] = true
	return key
}

// fleetUniqueDefinitionStem is a unique snake_case name for a subagent's MCP
// definition, from its Fleet name (letters, digits, spaces, `_` and `-`):
// `Web Researcher` becomes `web_researcher`. One starting with a digit gets a
// `subagent_` prefix.
func fleetUniqueDefinitionStem(used map[string]bool, name string) string {
	words := strings.FieldsFunc(name, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')
	})
	base := strings.ToLower(strings.Join(words, "_"))
	switch {
	case base == "":
		base = "subagent"
	case base[0] >= '0' && base[0] <= '9':
		base = "subagent_" + base
	}
	candidate := base
	for n := 2; used[candidate]; n++ {
		candidate = fmt.Sprintf("%s_%d", base, n)
	}
	used[candidate] = true
	return candidate
}
