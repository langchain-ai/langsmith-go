package mda

// Port of crates/mda/src/fleet_export/mod.rs: export a Fleet agent into a
// Managed Deep Agent project (`mda init --from`).
//
// The agent is read into a fleetAgent, every feature's mapper fills in its
// part of a Blueprint or records the feature as not exported, and `mda init`
// renders the blueprint. Export is best effort: a feature it can't carry over
// yet is listed in the report, so nothing is dropped silently.
//
// Credentials come from ResolveVerifiedContext, as in deploy.go. The Rust CLI
// can also ask for a key here and save it to the env file; this one never
// does.

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// fleetExport is a Fleet agent carried over as far as export supports.
type fleetExport struct {
	blueprint Blueprint
	// files are written into the project after init, keyed by path relative
	// to the project root. Fleet-only, so they stay off the shared blueprint.
	files map[string]string
	// claimedFiles are the Fleet file paths a mapper has read. The files
	// mapper copies the rest.
	claimedFiles map[string]bool
	report       fleetExportReport
}

// fleetDataDir is where `--from` saves each fetched agent, next to the
// projects it creates.
const fleetDataDir = ".data"

// fleetSnapshotEnv, set to `1`, saves the fetched Fleet responses under
// `.data/<agent-id>/`, for re-running the export offline with
// `--from-snapshot`.
const fleetSnapshotEnv = "MDA_FLEET_EXPORT_SNAPSHOT"

// fleetReportFile is the report written into every exported project.
const fleetReportFile = "FLEET_EXPORT.md"

// fleetExportFilesDir holds the Fleet files the project doesn't use directly:
// memory to upload after the first deploy, and files no mapper reads. Kept out
// of git, since memory holds whatever users told the agent.
const fleetExportFilesDir = "fleet_export_files"

// FleetExportSource is where the Fleet agent comes from.
type FleetExportSource struct {
	// AgentID, WorkspaceID, HostURL and EnvFile are --from and its options.
	// The agent is fetched, and the responses are saved under
	// `.data/<agent-id>/` when MDA_FLEET_EXPORT_SNAPSHOT=1.
	AgentID, WorkspaceID, HostURL, EnvFile string
	// SnapshotDir is --from-snapshot, a directory an earlier fetch saved.
	// When set the fields above are unused.
	SnapshotDir string
	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
}

// RunFleetExport creates the project name in cwd from a Fleet agent. The
// session's output goes to term's stderr; nothing is printed on stdout.
func RunFleetExport(ctx context.Context, term *Terminal, _ io.Writer, cwd, name string, language Language, source FleetExportSource) error {
	out := term.Stderr
	if err := ValidateProjectTarget(cwd, name); err != nil {
		return err
	}
	var dataDir string
	var snapshot *fleetSnapshot
	if source.SnapshotDir != "" {
		path := rustPathJoin(source.SnapshotDir, "agent.json")
		raw, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", path, pathErrorCause(err))
		}
		snapshot, err = parseFleetSnapshot(string(raw))
		if err != nil {
			return fmt.Errorf("%s is not a saved Fleet agent: %w", path, err)
		}
		dataDir = source.SnapshotDir
	} else {
		var err error
		dataDir, snapshot, err = fetchFleetAgent(ctx, out, cwd, source)
		if err != nil {
			return err
		}
	}
	agent, err := fleetAgentFromSnapshot(snapshot)
	if err != nil {
		return err
	}
	done := exportFleetAgent(agent, NewBlueprint(name, language))

	summary, err := InitProject(cwd, &done.blueprint)
	if err != nil {
		return err
	}
	reportPath := rustPathJoin(summary.Root, fleetReportFile)
	err = writeFleetFiles(summary.Root, done.files)
	if err == nil {
		err = ignoreFleetExportFiles(summary.Root, done.files)
	}
	if err == nil && dataDir != "" {
		err = writeFleetJSON(rustPathJoin(dataDir, "blueprint.json"), blueprintJSON(&done.blueprint))
	}
	if err == nil {
		if writeErr := os.WriteFile(reportPath, []byte(done.report.markdown(agent.Name, language)), 0o644); writeErr != nil {
			err = fmt.Errorf("failed to write %s: %w", reportPath, pathErrorCause(writeErr))
		}
	}
	if err != nil {
		// A project without its export report reads as a complete export.
		_ = os.RemoveAll(summary.Root)
		return err
	}

	if text, ok := done.report.notExportedSummary(); ok {
		logWarning(out, text)
	}
	for _, warning := range done.report.Warnings {
		logWarning(out, warning)
	}
	for _, item := range done.report.Sandbox {
		logWarning(out, "Sandbox: "+item)
	}
	if len(done.report.Skills) > 0 {
		logInfo(out, "Skills: "+done.report.Skills[0])
	}
	if count := len(done.report.MemoryFiles); count > 0 {
		logWarning(out, fmt.Sprintf("Memory: after your first deploy, run `mda memory upload %s/memories` to upload the Fleet agent's %d memory file(s).", fleetExportFilesDir, count))
	}
	for _, note := range done.report.Notes {
		logInfo(out, note)
	}
	if len(done.report.LeftBehind) > 0 {
		items := make([]string, len(done.report.LeftBehind))
		for index, item := range done.report.LeftBehind {
			items[index] = "- " + item
		}
		logInfo(out, "Left behind in Fleet:\n"+strings.Join(items, "\n"))
	}
	logInfo(out, fmt.Sprintf("Details: %s/%s", name, fleetReportFile))
	return showFleetNextSteps(out, summary.Root, name, language, done.report.AfterFirstDeploy)
}

// showFleetNextSteps shows the steps after an export. `mda init`'s own steps
// point at building a new agent, which an exported one already is.
func showFleetNextSteps(out io.Writer, root, name string, language Language, afterFirstDeploy []string) error {
	if err := showInteractiveCreated(out, root); err != nil {
		return err
	}
	items := []SequenceItem{
		Section("Check the export", fmt.Sprintf("%s/%s lists the steps you need to take before your first deploy", name, fleetReportFile)),
		Section("Run locally", "cd "+name, installCommand(language), "mda dev"),
		Section("Deploy when ready", "mda deploy"),
	}
	if len(afterFirstDeploy) > 0 {
		items = append(items, Section("After your first deploy", afterFirstDeploy...))
	}
	return ContinueSequence(out, items)
}

// fetchFleetAgent fetches the agent, its schedules and Trigger Server
// registrations, its sandbox's access profiles, the workspace's MCP servers
// and connections, and which Managed Tools ask before running. With
// MDA_FLEET_EXPORT_SNAPSHOT=1, they are saved under `.data/<agent-id>/`,
// which is returned ("" otherwise).
func fetchFleetAgent(ctx context.Context, out io.Writer, cwd string, source FleetExportSource) (string, *fleetSnapshot, error) {
	agentID := source.AgentID
	// The id names a directory and a URL path segment.
	valid := agentID != ""
	for _, c := range agentID {
		valid = valid && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-')
	}
	if !valid {
		return "", nil, userInput("%s is not a Fleet agent id", rustDebug(agentID))
	}
	// CREDENTIAL-FLOW: the Rust CLI resolves an API key here and, when none
	// is set, asks for one or mints one, saving it to --env-file when that is
	// given. Here the credentials are whatever the langsmith CLI resolved (an
	// API key or an OAuth profile), nothing is asked for, and nothing is
	// written to an env file.
	envPath := ProjectEnvPath(cwd, source.EnvFile)
	env := Env{File: ParseEnvFile(envPath), Warn: out}
	resolved, err := ResolveVerifiedContext(ctx, env, envPath, source.Auth, source.HostURL, source.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return "", nil, err
	}
	client, err := resolved.Client()
	if err != nil {
		return "", nil, err
	}
	agent, middlewareBetaConfirmed, err := client.FleetAgent(ctx, agentID)
	if err != nil {
		return "", nil, err
	}
	parsed, err := parseFleetAgent(agent)
	if err != nil {
		return "", nil, err
	}
	// A subagent's tools are its own, so a lead that only delegates still
	// needs these.
	hasTools := parsed.Tools != nil && len(parsed.Tools.Tools) > 0
	for _, spec := range parsed.Subagents {
		hasTools = hasTools || (spec.Tools != nil && len(spec.Tools.Tools) > 0)
	}
	// Only a sandbox backend's own policies are mapped; a computer
	// environment isn't exported.
	var profileIDs []string
	if backend := parsed.Backend; backend != nil && backend.Kind == "sandbox" && backend.SandboxConfig != nil {
		profileIDs = backend.SandboxConfig.PolicyIDs
	}
	// One the caller can't read is left out, and the mapper says so.
	accessProfiles := []any{}
	for _, id := range profileIDs {
		profile, ok, err := client.FleetAccessProfile(ctx, id)
		if err != nil {
			return "", nil, err
		}
		if ok {
			accessProfiles = append(accessProfiles, profile)
		}
	}
	// Fetched only when a mapper reads them, so an agent without tools or
	// policies doesn't depend on the caller being allowed to list them.
	mcpServers := []fleetWorkspaceMcpServer{}
	if hasTools {
		raw, err := client.FleetMcpServers(ctx)
		if err == nil {
			// Only the header names are kept: decodeFleetWorkspaceMcpServer
			// has no field for a header's value.
			mcpServers, err = serdeSeq(raw, decodeFleetWorkspaceMcpServer)
			if err != nil {
				err = fmt.Errorf("Fleet MCP servers response is not in the expected shape: %w", err)
			}
		}
		if err != nil {
			return "", nil, err
		}
	}
	connections := []fleetWorkspaceConnection{}
	if hasTools || len(accessProfiles) > 0 {
		listed, err := client.ListConnectionsRaw(ctx)
		if err != nil {
			return "", nil, err
		}
		for _, connection := range listed {
			connections = append(connections, fleetWorkspaceConnection{ID: connection.ConnectionID, Slug: connection.Slug, Kind: connection.Kind})
		}
	}
	schedules, err := client.FleetAgentSchedules(ctx, agentID)
	if err != nil {
		return "", nil, err
	}
	snapshot := &fleetSnapshot{
		Agent:                   agent,
		Schedules:               schedules,
		McpServers:              mcpServers,
		Connections:             connections,
		ManagedToolsAskFirst:    map[string]fleetAskFirst{},
		AccessProfiles:          accessProfiles,
		MiddlewareBetaConfirmed: middlewareBetaConfirmed,
	}
	triggers, triggersRead, err := client.AgentTriggers(fleetOptionalRead(ctx), agentID)
	if err != nil {
		return "", nil, err
	}
	if triggersRead {
		// AgentTriggers decodes without key order, which the fields read here
		// don't depend on.
		snapshot.TriggersRead = true
		snapshot.Triggers, err = serdeSeq(triggers, func(item any) (fleetTriggerRegistration, error) {
			return decodeFleetTriggerRegistration(orderedJSONValue(item))
		})
		if err != nil {
			return "", nil, fmt.Errorf("Trigger Server triggers response is not in the expected shape: %w", err)
		}
	}
	// A failed lookup only loses those defaults; the approvals mapper warns.
	withResponses, err := fleetAgentFromSnapshot(snapshot)
	if err != nil {
		return "", nil, err
	}
	for _, url := range managedToolsURLs(withResponses) {
		names, err := client.ManagedToolsAskFirst(ctx, url)
		snapshot.ManagedToolsAskFirst[url] = fleetAskFirst{Read: err == nil, Names: names}
	}
	if os.Getenv(fleetSnapshotEnv) != "1" {
		return "", snapshot, nil
	}
	data := filepath.Join(cwd, fleetDataDir)
	dir := filepath.Join(data, agentID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", nil, fmt.Errorf("failed to create %s: %w", dir, pathErrorCause(err))
	}
	// Snapshots hold the agent's prompt and files; keep them out of any repo.
	ignore := filepath.Join(data, ".gitignore")
	if !pathExists(ignore) {
		if err := os.WriteFile(ignore, []byte("*\n"), 0o644); err != nil {
			return "", nil, fmt.Errorf("failed to write %s: %w", ignore, pathErrorCause(err))
		}
	}
	if err := writeFleetJSON(filepath.Join(dir, "agent.json"), snapshot.json()); err != nil {
		return "", nil, err
	}
	logInfo(out, fmt.Sprintf("Saved the Fleet responses to %s/%s/", fleetDataDir, agentID))
	return dir, snapshot, nil
}

// orderedJSONValue converts a value decoded by encoding/json into the form
// parseSerdeJSON produces, with object keys in sorted order.
func orderedJSONValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		object := NewOrderedObject()
		for _, key := range sortedKeys(typed) {
			object.Set(key, orderedJSONValue(typed[key]))
		}
		return object
	case []any:
		values := make([]any, len(typed))
		for index, item := range typed {
			values[index] = orderedJSONValue(item)
		}
		return values
	}
	return value
}

// writeFleetFiles writes files under root, refusing any path that would land
// outside it.
func writeFleetFiles(root string, files map[string]string) error {
	for _, relative := range sortedKeys(files) {
		if !isFleetFilePath(relative) {
			return fmt.Errorf("refusing to write %s outside the project", rustDebug(relative))
		}
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return fmt.Errorf("failed to create %s: %w", filepath.Dir(path), pathErrorCause(err))
		}
		if err := os.WriteFile(path, []byte(files[relative]), 0o644); err != nil {
			return fmt.Errorf("failed to write %s: %w", path, pathErrorCause(err))
		}
	}
	return nil
}

// isFleetFilePath reports whether every component of path is a plain
// name: no root, no drive, no `..`, and no leading `.`.
func isFleetFilePath(path string) bool {
	if filepath.VolumeName(path) != "" {
		return false
	}
	isSeparator := func(c rune) bool { return c == '/' || (c < 0x80 && os.IsPathSeparator(uint8(c))) }
	if path != "" && isSeparator(rune(path[0])) {
		return false
	}
	for index, component := range strings.FieldsFunc(path, isSeparator) {
		if component == ".." || (component == "." && index == 0) {
			return false
		}
	}
	return true
}

// ignoreFleetExportFiles adds fleetExportFilesDir to the project's
// `.gitignore` when export wrote it.
func ignoreFleetExportFiles(root string, files map[string]string) error {
	prefix := fleetExportFilesDir + "/"
	wrote := false
	for path := range files {
		wrote = wrote || strings.HasPrefix(path, prefix)
	}
	if !wrote {
		return nil
	}
	path := filepath.Join(root, ".gitignore")
	existing, _ := os.ReadFile(path)
	text := string(existing)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += fmt.Sprintf("\n# Fleet memory and leftover files; see %s.\n%s\n", fleetReportFile, prefix)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, pathErrorCause(err))
	}
	return nil
}

func writeFleetJSON(path string, value any) error {
	text, err := serdeJSONPretty(value)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(text+"\n"), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, pathErrorCause(err))
	}
	return nil
}

// exportFleetAgent runs every mapper over agent, starting from base.
func exportFleetAgent(agent *fleetAgent, base Blueprint) *fleetExport {
	out := &fleetExport{
		blueprint:    base,
		files:        map[string]string{},
		claimedFiles: map[string]bool{},
	}
	for _, mapper := range fleetMappers {
		mapper(agent, out)
	}
	return out
}

// blueprintJSON is a blueprint as the Rust CLI serializes it, for the
// `blueprint.json` saved next to a snapshot.
func blueprintJSON(blueprint *Blueprint) *OrderedObject {
	out := NewOrderedObject()
	out.Set("version", uint64(blueprint.Version))
	out.Set("name", blueprint.Name)
	out.Set("language", blueprint.Language.String())
	out.Set("instructions", fleetOptionalJSON(blueprint.Instructions))
	out.Set("model", fleetOptionalJSON(blueprint.Model))
	out.Set("sandbox", blueprint.Sandbox)
	if blueprint.Memory != nil {
		out.Set("memory", string(*blueprint.Memory))
	} else {
		out.Set("memory", nil)
	}
	channels := []any{}
	for _, channel := range blueprint.Channels {
		if channel.Kind != ChannelSlack {
			channels = append(channels, channel.Kind.Command())
			continue
		}
		options := NewOrderedObject()
		if channel.Slack.Name != "" {
			options.Set("name", channel.Slack.Name)
		}
		if channel.Slack.TriggerMode != "" {
			options.Set("trigger_mode", string(channel.Slack.TriggerMode))
		}
		if channel.Slack.AllowBotTriggers != nil {
			options.Set("allow_bot_triggers", *channel.Slack.AllowBotTriggers)
		}
		slack := NewOrderedObject()
		slack.Set("slack", options)
		channels = append(channels, slack)
	}
	out.Set("channels", channels)
	if len(blueprint.McpDefinitions) > 0 {
		definitions := []any{}
		for _, definition := range blueprint.McpDefinitions {
			servers := []any{}
			for _, server := range definition.Servers {
				item := NewOrderedObject()
				item.Set("key", server.Key)
				item.Set("url", server.URL)
				if server.Connection != nil {
					item.Set("connection", connectionJSON(*server.Connection))
				}
				if server.LangsmithAuth {
					item.Set("langsmith_auth", true)
				}
				item.Set("include_tools", stringValues(server.IncludeTools))
				if server.CommentedOut != nil {
					item.Set("commented_out", *server.CommentedOut)
				}
				servers = append(servers, item)
			}
			item := NewOrderedObject()
			item.Set("name", definition.Name)
			item.Set("servers", servers)
			definitions = append(definitions, item)
		}
		out.Set("mcp_definitions", definitions)
	}
	if len(blueprint.InterruptOn) > 0 {
		out.Set("interrupt_on", interruptOnJSON(blueprint.InterruptOn))
	}
	if len(blueprint.Subagents) > 0 {
		subagents := []any{}
		for _, subagent := range blueprint.Subagents {
			item := NewOrderedObject()
			item.Set("name", subagent.Name)
			item.Set("description", subagent.Description)
			item.Set("system_prompt", subagent.SystemPrompt)
			if subagent.Model != nil {
				item.Set("model", *subagent.Model)
			}
			item.Set("mcp", stringValues(subagent.Mcp))
			if len(subagent.InterruptOn) > 0 {
				item.Set("interrupt_on", interruptOnJSON(subagent.InterruptOn))
			}
			subagents = append(subagents, item)
		}
		out.Set("subagents", subagents)
	}
	if len(blueprint.Skills) > 0 {
		skills := NewOrderedObject()
		for _, name := range sortedKeys(blueprint.Skills) {
			files := NewOrderedObject()
			for _, path := range sortedKeys(blueprint.Skills[name]) {
				files.Set(path, blueprint.Skills[name][path])
			}
			skills.Set(name, files)
		}
		out.Set("skills", skills)
	}
	if blueprint.SandboxOptions != nil {
		out.Set("sandbox_options", sandboxOptionsJSON(blueprint.SandboxOptions))
	}
	return out
}

func fleetOptionalJSON(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func connectionJSON(connection Connection) *OrderedObject {
	out := NewOrderedObject()
	out.Set("slug", connection.Slug)
	owner := "user"
	if connection.Owner == ConnectionOwnerAgent {
		owner = "agent"
	}
	out.Set("owner", owner)
	return out
}

func interruptOnJSON(rules map[string]InterruptRule) *OrderedObject {
	out := NewOrderedObject()
	for _, name := range sortedKeys(rules) {
		rule := rules[name]
		item := NewOrderedObject()
		if len(rule.AllowedDecisions) > 0 {
			item.Set("allowed_decisions", stringValues(rule.AllowedDecisions))
		}
		if rule.Description != nil {
			item.Set("description", *rule.Description)
		}
		out.Set(name, item)
	}
	return out
}

func sandboxOptionsJSON(options *SandboxOptions) *OrderedObject {
	out := NewOrderedObject()
	if options.SnapshotID != nil {
		out.Set("snapshot_id", *options.SnapshotID)
	}
	if options.IdleTTLSeconds != nil {
		out.Set("idle_ttl_seconds", *options.IdleTTLSeconds)
	}
	if options.DeleteAfterStopSeconds != nil {
		out.Set("delete_after_stop_seconds", *options.DeleteAfterStopSeconds)
	}
	if len(options.EnvVars) > 0 {
		vars := NewOrderedObject()
		for _, name := range sortedKeys(options.EnvVars) {
			vars.Set(name, options.EnvVars[name])
		}
		out.Set("env_vars", vars)
	}
	if control := options.AccessControl; control != nil {
		kind := "allow_list"
		if control.Kind == AccessControlDenyList {
			kind = "deny_list"
		}
		item := NewOrderedObject()
		item.Set(kind, stringValues(control.Hosts))
		out.Set("access_control", item)
	}
	if len(options.Rules) > 0 {
		rules := []any{}
		for _, rule := range options.Rules {
			headers := []any{}
			for _, header := range rule.Headers {
				value := NewOrderedObject()
				if header.Value.Kind == HeaderValueWorkspaceSecret {
					value.Set("workspace_secret", header.Value.WorkspaceSecret)
				} else {
					connection := NewOrderedObject()
					connection.Set("connection", connectionJSON(header.Value.Connection))
					connection.Set("format", connectionFormatJSON(header.Value.Format))
					value.Set("connection", connection)
				}
				item := NewOrderedObject()
				item.Set("name", header.Name)
				item.Set("value", value)
				headers = append(headers, item)
			}
			item := NewOrderedObject()
			item.Set("name", rule.Name)
			item.Set("match_hosts", stringValues(rule.MatchHosts))
			item.Set("headers", headers)
			if rule.CommentedOut != nil {
				item.Set("commented_out", *rule.CommentedOut)
			}
			rules = append(rules, item)
		}
		out.Set("rules", rules)
	}
	if len(options.ProviderRules) > 0 {
		out.Set("provider_rules", options.ProviderRules)
	}
	return out
}

func connectionFormatJSON(format ConnectionFormat) any {
	switch format.Kind {
	case ConnectionFormatRaw:
		return "raw"
	case ConnectionFormatBearer:
		return "bearer"
	case ConnectionFormatBasic:
		basic := NewOrderedObject()
		basic.Set("username", format.Username)
		out := NewOrderedObject()
		out.Set("basic", basic)
		return out
	}
	out := NewOrderedObject()
	out.Set("template", format.Template)
	return out
}
