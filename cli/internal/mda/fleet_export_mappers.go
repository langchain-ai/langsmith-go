package mda

// Port of crates/mda/src/fleet_export/mappers (mod.rs and the mappers for
// instructions, the model, subagents, skills, memory, leftover files,
// schedules, channels, middleware and the standing notices): one mapper per
// Fleet feature, run in a fixed order so the report is stable.
//
// A mapper that cannot carry its feature over yet still detects it and lists
// it as not exported, so export never silently drops part of an agent. The
// sandbox mapper is in fleet_export_mappers_sandbox.go and the tools mapper in
// fleet_export_mappers_tools.go.

import (
	"fmt"
	"strings"
)

// fleetMapper maps one Fleet feature onto the export, or records it in the
// report.
type fleetMapper func(agent *fleetAgent, out *fleetExport)

var fleetMappers = []fleetMapper{
	mapFleetInstructions,
	mapFleetModel,
	mapFleetSandbox,
	// Before tools, which fills in each subagent's MCP and approvals.
	mapFleetSubagents,
	mapFleetTools,
	mapFleetSkills,
	// After every mapper that claims files except the catch-all.
	mapFleetMemory,
	// After every mapper that claims files.
	mapFleetFiles,
	mapFleetSchedules,
	mapFleetChannels,
	mapFleetMiddleware,
	mapFleetNotices,
}

// mapFleetInstructions turns `AGENTS.md` into `instructions.md`.
func mapFleetInstructions(agent *fleetAgent, out *fleetExport) {
	out.claimedFiles["AGENTS.md"] = true
	if agent.SystemPrompt != nil && strings.TrimSpace(*agent.SystemPrompt) != "" {
		prompt := *agent.SystemPrompt
		out.blueprint.Instructions = &prompt
		return
	}
	out.report.warn("Instructions: the Fleet agent has none, so instructions.md has the starter prompt.")
}

// fleetOnlyModelPrefixes are the model ids MDA cannot run: Fleet's served
// tiers and Baseten.
var fleetOnlyModelPrefixes = []string{"langchain:", "baseten:"}

// mapFleetModel copies the model id as written. An id MDA can't run would
// only fail at model init after a successful deploy, so it becomes MDA's
// default instead.
func mapFleetModel(agent *fleetAgent, out *fleetExport) {
	model := defaultModel
	id := ""
	if agent.Model != nil {
		id = strings.TrimSpace(agent.Model.ID)
	}
	switch {
	case id == "":
		out.report.warn(fmt.Sprintf("Model: the Fleet agent runs on Fleet's default model, which MDA can't run, so export wrote MDA's default `%s`.", defaultModel))
	case isFleetOnlyModel(id):
		out.report.warn(fmt.Sprintf("Model: `%s` is a Fleet model MDA can't run, so export wrote MDA's default `%s` in its place.", id, defaultModel))
	default:
		model = id
	}
	out.blueprint.Model = &model
}

// isFleetOnlyModel reports whether MDA can't run id. A workspace model id has
// no `provider:` prefix.
func isFleetOnlyModel(id string) bool {
	if !strings.Contains(id, ":") {
		return true
	}
	for _, prefix := range fleetOnlyModelPrefixes {
		if strings.HasPrefix(id, prefix) {
			return true
		}
	}
	return false
}

// mapFleetSubagents turns Fleet subagents into `subagents` in the agent file.
// The tools mapper fills in each one's `mcp` and `interrupt_on` from its
// `tools.json`.
func mapFleetSubagents(agent *fleetAgent, out *fleetExport) {
	for _, spec := range agent.Subagents {
		out.claimedFiles[fmt.Sprintf("subagents/%s/AGENTS.md", spec.Name)] = true
		systemPrompt := spec.SystemPrompt
		if systemPrompt == "" {
			systemPrompt = spec.Instructions
		}
		var model *string
		if spec.Model != nil {
			if id := strings.TrimSpace(spec.Model.ID); id != "" {
				if isFleetOnlyModel(id) {
					out.report.warn(fmt.Sprintf("Model: subagent `%s` runs on `%s`, a Fleet model MDA can't run, so export wrote MDA's default `%s` in its place.", spec.Name, id, defaultModel))
					id = defaultModel
				}
				model = &id
			}
		}
		out.blueprint.Subagents = append(out.blueprint.Subagents, Subagent{
			Name:         spec.Name,
			Description:  spec.Description,
			SystemPrompt: systemPrompt,
			Model:        model,
			Mcp:          []string{},
		})
	}
}

// fleetBuiltInSkills says what export can't see: Fleet's built-in skills come
// with its runtime, not the agent's repo, so it can't tell which ones an
// agent used.
const fleetBuiltInSkills = "Fleet's built-in skills (presentation-builder, svg-builder, mermaid-diagram-builder, generate-skill, fleet-guide and others) ship with Fleet's runtime. The exported agent doesn't have them."

// mapFleetSkills turns Fleet skills into `skills/<name>/`. The agent's own
// skills are files under `skills/<name>/`. A linked workspace skill is a
// `skill` entry at `skills/<repo_handle>`, and Fleet returns its files under
// that path at the commit the agent selected, so both kinds are copied the
// same way.
func mapFleetSkills(agent *fleetAgent, out *fleetExport) {
	linked := map[string]bool{}
	for _, path := range sortedKeys(agent.Files) {
		entry := agent.Files[path]
		rest, ok := strings.CutPrefix(path, "skills/")
		if !ok {
			continue
		}
		if entry.Kind == "skill" {
			out.claimedFiles[path] = true
			linked[rest] = true
			continue
		}
		// A file directly under `skills/` isn't a skill; it's memory.
		name, file, ok := strings.Cut(rest, "/")
		if !ok {
			continue
		}
		out.claimedFiles[path] = true
		if out.blueprint.Skills == nil {
			out.blueprint.Skills = map[string]map[string]string{}
		}
		if out.blueprint.Skills[name] == nil {
			out.blueprint.Skills[name] = map[string]string{}
		}
		out.blueprint.Skills[name][file] = entry.Content
	}
	out.report.skip("skills", "Fleet's built-in skills", fleetBuiltInSkills)

	// A linked skill Fleet returned no files for has nothing to copy.
	var copied, empty []string
	for _, name := range sortedKeys(linked) {
		if _, ok := out.blueprint.Skills[name]; ok {
			copied = append(copied, name)
		} else {
			empty = append(empty, name)
		}
	}
	if len(empty) > 0 {
		out.report.skip("linked skills", fmt.Sprint(len(empty)),
			"Fleet returned no files for these linked workspace skills: "+strings.Join(empty, ", "))
	}
	if len(out.blueprint.Skills) == 0 {
		return
	}
	out.report.skill(fmt.Sprintf("`mda deploy` uploads these skills from `skills/`: %s.", strings.Join(sortedKeys(out.blueprint.Skills), ", ")))
	out.report.skill("The agent can't edit its skills anymore. In Fleet it could save what it learned into them; it now saves to `memories/agent/` instead.")
	if len(copied) > 0 {
		out.report.skill(fmt.Sprintf("Linked workspace skills are copies taken at export and won't receive updates: %s.", strings.Join(copied, ", ")))
	}
}

// isFleetConfigFile reports whether path is Fleet's configuration, which
// other mappers carry over. Everything else in the repo is memory, including a
// file directly under `skills/`: Fleet loads only `skills/<name>/` folders as
// skills.
func isFleetConfigFile(path string) bool {
	if path == "AGENTS.md" || path == "tools.json" || strings.HasPrefix(path, "subagents/") {
		return true
	}
	rest, ok := strings.CutPrefix(path, "skills/")
	return ok && strings.Contains(rest, "/")
}

// mapFleetMemory turns on agent memory. A Fleet agent's repo is also its
// memory: every file outside Fleet's own configuration is something the agent
// wrote or a user uploaded. Those files are copied for `mda memory upload` to
// commit into the deployment's memory after the first deploy, since the
// deployment's memory doesn't exist until then and `mda deploy` doesn't upload
// memory.
func mapFleetMemory(agent *fleetAgent, out *fleetExport) {
	memory := MemoryChoiceAgent
	out.blueprint.Memory = &memory
	out.report.memory("Fleet's `AGENTS.md` is now `instructions.md`.")
	out.report.memory(fmt.Sprintf("`memory.%s` gives the agent its own memory in `memories/agent/`. It starts empty, and the agent adds to it as it learns.", out.blueprint.Language.Extension()))

	var paths []string
	for _, path := range sortedKeys(agent.Files) {
		if !isFleetConfigFile(path) && !out.claimedFiles[path] {
			paths = append(paths, path)
		}
	}
	if len(paths) == 0 {
		return
	}
	for _, path := range paths {
		out.claimedFiles[path] = true
		out.files[fleetExportFilesDir+"/memories/"+path] = agent.Files[path].Content
	}
	out.report.MemoryFiles = paths
}

// mapFleetFiles copies every file no other mapper claimed into
// `fleet_export_files/`. The exported agent cannot read them at runtime, so
// each one is listed. Runs after every mapper that claims files.
func mapFleetFiles(agent *fleetAgent, out *fleetExport) {
	var copied []string
	for _, path := range sortedKeys(agent.Files) {
		if out.claimedFiles[path] {
			continue
		}
		out.files[fleetExportFilesDir+"/"+path] = agent.Files[path].Content
		copied = append(copied, path)
	}
	if len(copied) > 0 {
		out.report.warn(fmt.Sprintf("Files: copied to %s/, but the agent can't read them: %s", fleetExportFilesDir, strings.Join(copied, ", ")))
	}
}

// mapFleetSchedules is a stub: schedules aren't exported yet. Only the
// caller's schedules are visible: Fleet lists schedules per user, so other
// users' schedules on a shared agent are unseen.
func mapFleetSchedules(agent *fleetAgent, out *fleetExport) {
	if len(agent.Schedules) == 0 {
		return
	}
	crons := make([]string, len(agent.Schedules))
	for index, schedule := range agent.Schedules {
		crons[index] = schedule.Cron
	}
	out.report.skip("schedules", fmt.Sprint(len(crons)), "schedules aren't exported yet: "+strings.Join(crons, ", "))
}

// Trigger Server's default template ids
// (agent-builder-trigger-server/trigger_server/config.py).
const (
	fleetTriggerCron           = "c809e66e-0000-4000-8000-000000000001"
	fleetTriggerGmail          = "c809e66e-0000-4000-8000-000000000002"
	fleetTriggerSlackSharedApp = "d809e66e-0000-4000-8000-000000000002"
	fleetTriggerSlackCustomApp = "d809e66e-0000-4000-8000-000000000003"
	fleetTriggerTeams          = "d809e66e-0000-4000-8000-000000000004"
	fleetTriggerOutlook        = "e809e66e-0000-4000-8000-000000000003"
)

// mapFleetChannels copies the agent's custom Slack app settings into
// `channels/slack.*`. `mda deploy` creates a new Slack app from them; Fleet's
// app isn't reused. Only the caller's registrations are visible, as with
// schedules.
func mapFleetChannels(agent *fleetAgent, out *fleetExport) {
	if !agent.TriggersRead {
		out.report.warn("Couldn't read this agent's channels from Trigger Server. If it answered in Slack, run `mda channels init slack`.")
		return
	}

	// Trigger Server keeps one custom Slack app per agent.
	hasSlackApp := false
	for index := range agent.Triggers {
		if agent.Triggers[index].TemplateID == fleetTriggerSlackCustomApp {
			hasSlackApp = true
			mapFleetSlackApp(&agent.Triggers[index], out)
			break
		}
	}

	for _, trigger := range agent.Triggers {
		var summary, detail string
		switch trigger.TemplateID {
		case fleetTriggerCron, fleetTriggerSlackCustomApp:
			continue
		case fleetTriggerSlackSharedApp:
			channel := "channel"
			if trigger.Config.ChannelName != nil {
				channel = *trigger.Config.ChannelName
			}
			summary = "Slack #" + channel
			detail = "Fleet's shared Slack app isn't exported"
			if !hasSlackApp {
				detail += "; run `mda channels init slack` to deploy the agent's own Slack app"
			}
		case fleetTriggerGmail:
			summary, detail = "Gmail", "MDA has no Gmail channel"
		case fleetTriggerOutlook:
			summary, detail = "Outlook", "MDA has no Outlook channel"
		case fleetTriggerTeams:
			summary, detail = "Teams", "MDA has no Teams channel"
		default:
			summary, detail = "trigger "+trigger.TemplateID, "unknown Fleet trigger"
		}
		out.report.skip("channels", summary, detail)
	}
}

func mapFleetSlackApp(app *fleetTriggerRegistration, out *fleetExport) {
	options := InitSlackChannelOptions{AllowBotTriggers: app.Config.AllowBotTriggers}
	// Trigger Server reads any other mode as `mention`, MDA's default too.
	if app.Config.TriggerMode != nil {
		switch *app.Config.TriggerMode {
		case "thread":
			options.TriggerMode = SlackTriggerThread
		case "channel":
			options.TriggerMode = SlackTriggerAll
		}
	}
	// Fleet doesn't check the name of a Slack app the user brought, so one
	// the SDKs reject is left out instead of failing the first build.
	if name := app.Config.AppName; name != nil {
		if IsValidSlackAppName(*name) {
			options.Name = *name
		} else {
			out.report.warn(fmt.Sprintf("Fleet's Slack app name `%s` isn't a valid `channels.slack` name (letters, numbers, spaces, `_`, `.` and `-`, at most 35 characters), so `channels/slack` leaves it out and the deployment uses the agent's name. Set `name` to choose another.", *name))
		}
	}
	out.blueprint.Channels = append(out.blueprint.Channels, InitChannel{Kind: ChannelSlack, Slack: options})

	fleetApp := "Slack app"
	if app.Config.AppName != nil {
		fleetApp = fmt.Sprintf("Slack app `%s`", *app.Config.AppName)
	}
	warning := fmt.Sprintf("`mda deploy` creates a new Slack app; it doesn't reuse Fleet's %s. Invite its bot to the channels Fleet's bot was in. Fleet's Slack app keeps answering until you remove the channel from the Fleet agent.", fleetApp)
	if app.Status == "paused" {
		warning += " The Fleet channel was paused; the exported one is active."
	}
	out.report.warn(warning)
}

// mapFleetMiddleware lists enabled middleware as not exported: MDA has no
// equivalent in v0.
func mapFleetMiddleware(agent *fleetAgent, out *fleetExport) {
	if !agent.MiddlewareBetaConfirmed {
		out.report.warn("Middleware: Fleet didn't confirm it returned this agent's guardrails. Check the agent's middleware in Fleet.")
	}
	var enabled []string
	for _, middleware := range agent.Middleware {
		if middleware.IsEnabled {
			enabled = append(enabled, middleware.ID)
		}
	}
	if len(enabled) > 0 {
		out.report.skip("middleware", fmt.Sprint(len(enabled)), "MDA has no equivalent yet: "+strings.Join(enabled, ", "))
	}
}

// mapFleetNotices adds what every export tells the developer about Fleet
// state that never moves. For example, past conversations stay in Fleet.
// These are not features a mapper carries over, so they come from here
// instead of a feature mapper.
func mapFleetNotices(agent *fleetAgent, out *fleetExport) {
	out.report.leaveBehind("Conversations: past threads stay in Fleet. The deployment starts with none.")
	if agent.Permissions != nil && agent.Permissions.isShared() {
		out.report.leaveBehind("Sharing: people you shared the agent with in Fleet don't get access to the deployment.")
	}
	if agent.Tools != nil && len(agent.Tools.Tools) > 0 {
		out.report.leaveBehind("Credentials: saved logins don't carry over. Each user signs in again the first time a tool needs it.")
	}
	out.report.leaveBehind("Traces: the deployment traces to a new LangSmith project. Past traces stay in the Fleet agent's project.")
}
