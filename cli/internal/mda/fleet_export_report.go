package mda

// Port of crates/mda/src/fleet_export/report.rs: what an export could not
// carry over, and what the developer should know.

import (
	"fmt"
	"strings"
)

// fleetOAuthIntro explains, above the connections, that MDA has no OAuth app
// to lend.
const fleetOAuthIntro = "Each OAuth connection below needs an OAuth app that you register with the service yourself. For services listed by `mda connections catalog`, MDA already has the service's endpoints and default scopes, so you only pass your app's client ID and secret. For any other service, also pass its authorization and token URLs (`--authorize-url`, `--token-url`)."

// fleetNotExported is a Fleet feature the agent uses that export can't carry
// over yet.
type fleetNotExported struct {
	Feature string
	// Summary is a few words for the console, such as `2 skills`.
	Summary string
	// Detail is the full list, for FLEET_EXPORT.md.
	Detail string
}

// fleetConnectionToCreate is a connection the exported project reads that the
// developer creates, with the steps to create it in order.
type fleetConnectionToCreate struct {
	Slug string
	// AfterFirstDeploy is set for agent-owned connections, which need the
	// deployment to exist first.
	AfterFirstDeploy bool
	// Summary is what the connection signs in to, and with whose account.
	Summary string
	Steps   []string
}

// fleetExportReport is the findings collected across every mapper, in mapper
// order.
type fleetExportReport struct {
	// NotExported are Fleet features the project doesn't have.
	NotExported []fleetNotExported
	// Warnings are things the developer must act on before deploying.
	Warnings []string
	// LeftBehind is Fleet state that never travels with an export.
	LeftBehind []string
	// Notes are printed after a successful export as information, not a
	// warning.
	Notes []string
	// Connections are the connections the exported tools and sandbox read,
	// with the steps that create each.
	Connections []fleetConnectionToCreate
	// Sandbox is what the developer should know about `sandbox/`. Printed as
	// warnings and listed under "Sandbox" in FLEET_EXPORT.md.
	Sandbox []string
	// AfterFirstDeploy are steps that need the deployment to exist, printed
	// as the console's last next step. FLEET_EXPORT.md has them under
	// "Connections to create".
	AfterFirstDeploy []string
	// LongToolNames are exported tool names longer than some model providers
	// accept. The console gives the count; FLEET_EXPORT.md lists them.
	LongToolNames []string
	// Skills is what the developer should know about `skills/`. Listed under
	// "Skills" in FLEET_EXPORT.md. The console prints only the first, so it
	// says where the skills went.
	Skills []string
	// Memory is what the developer should know about memory. Listed under
	// "Memory" in FLEET_EXPORT.md.
	Memory []string
	// MemoryFiles are Fleet memory files for `mda memory upload` to upload
	// after the first deploy.
	MemoryFiles []string
}

// skip leaves a feature out of the project. The export still completes.
func (r *fleetExportReport) skip(feature, summary, detail string) {
	r.NotExported = append(r.NotExported, fleetNotExported{Feature: feature, Summary: summary, Detail: detail})
}

// warn is printed after a successful export and listed under "Before you
// deploy" in FLEET_EXPORT.md.
func (r *fleetExportReport) warn(warning string) { r.Warnings = append(r.Warnings, warning) }

// note is printed to the console only.
func (r *fleetExportReport) note(note string) { r.Notes = append(r.Notes, note) }

// leaveBehind is printed after a successful export and listed under "Left
// behind" in FLEET_EXPORT.md.
func (r *fleetExportReport) leaveBehind(item string) { r.LeftBehind = append(r.LeftBehind, item) }

// connection is listed under "Connections to create" in FLEET_EXPORT.md only.
func (r *fleetExportReport) connection(item fleetConnectionToCreate) {
	r.Connections = append(r.Connections, item)
}

// sandbox is printed after a successful export and listed under "Sandbox" in
// FLEET_EXPORT.md.
func (r *fleetExportReport) sandbox(item string) { r.Sandbox = append(r.Sandbox, item) }

func (r *fleetExportReport) skill(item string) { r.Skills = append(r.Skills, item) }

func (r *fleetExportReport) memory(item string) { r.Memory = append(r.Memory, item) }

// notExportedSummary is the console line naming what wasn't exported, if
// anything was left out.
func (r *fleetExportReport) notExportedSummary() (string, bool) {
	if len(r.NotExported) == 0 {
		return "", false
	}
	items := make([]string, len(r.NotExported))
	for index, item := range r.NotExported {
		items[index] = fmt.Sprintf("%s (%s)", item.Feature, item.Summary)
	}
	return "Not exported: " + strings.Join(items, ", "), true
}

// markdown is `FLEET_EXPORT.md`: what the developer needs to know about the
// export, written so a person or a coding agent can follow it top to bottom.
// language picks the docs pages the sections link to.
func (r *fleetExportReport) markdown(agentName string, language Language) string {
	var text strings.Builder
	fmt.Fprintf(&text, "# Exported from Fleet\n\nGenerated by `mda init --from` from the Fleet agent \"%s\".\n", agentName)
	notExported := make([]string, len(r.NotExported))
	for index, item := range r.NotExported {
		notExported[index] = item.Feature + ": " + item.Detail
	}
	fleetListSection(&text, "Not exported", "", "", notExported)
	fleetListSection(&text, "Before you deploy", "", "", r.Warnings)
	r.connectionsSection(&text, language)
	fleetListSection(&text, "Tool names to shorten", "", "", r.LongToolNames)
	fleetListSection(&text, "Sandbox", "sandboxes", fleetDocsURL(language, "sandboxes"), r.Sandbox)
	fleetListSection(&text, "Skills", "", "", r.Skills)
	r.memorySection(&text)
	fleetListSection(&text, "Left behind", "", "", r.LeftBehind)
	return text.String()
}

// memorySection is the memory notes, then the steps that upload Fleet's
// memory files.
func (r *fleetExportReport) memorySection(text *strings.Builder) {
	fleetListSection(text, "Memory", "", "", r.Memory)
	if len(r.MemoryFiles) == 0 {
		return
	}
	files := make([]string, len(r.MemoryFiles))
	for index, path := range r.MemoryFiles {
		files[index] = "`" + path + "`"
	}
	dir := fleetExportFilesDir
	fmt.Fprintf(text, "\nThe Fleet agent's other memory files are in `%s/memories/`: %s. To move them into the deployment's memory:\n\n"+
		"1. Deploy: `mda deploy`\n"+
		"2. Upload: `mda memory upload %s/memories`. It skips files the deployment's memory already has.\n"+
		"3. Delete `%s/` once you've read the rest of it.\n",
		dir, strings.Join(files, ", "), dir, dir)
}

// connectionsSection is one heading per connection, then its steps as a
// numbered list.
func (r *fleetExportReport) connectionsSection(text *strings.Builder, language Language) {
	if len(r.Connections) == 0 {
		return
	}
	fmt.Fprintf(text, "\n## Connections to create\n\nHow connections work: %s\n\n%s\n",
		fleetDocsURL(language, "connections"), fleetOAuthIntro)
	for _, item := range r.Connections {
		when := "before you deploy"
		if item.AfterFirstDeploy {
			when = "after your first deploy"
		}
		fmt.Fprintf(text, "\n### `%s`: %s\n\n%s\n", item.Slug, when, item.Summary)
		if len(item.Steps) > 0 {
			text.WriteByte('\n')
			for index, step := range item.Steps {
				fmt.Fprintf(text, "%d. %s\n", index+1, step)
			}
		}
	}
}

// fleetListSection writes a `## heading` and its items as a bullet list,
// after a docs link when docsTopic is set, or nothing when there are no items.
func fleetListSection(text *strings.Builder, heading, docsTopic, docsURL string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(text, "\n## %s\n\n", heading)
	if docsTopic != "" {
		fmt.Fprintf(text, "How %s work: %s\n\n", docsTopic, docsURL)
	}
	for _, item := range items {
		fmt.Fprintf(text, "- %s\n", item)
	}
}

// fleetDocsURL is the MDA docs page on topic for the project's language.
func fleetDocsURL(language Language, topic string) string {
	name := "javascript"
	if language == Python {
		name = "python"
	}
	return fmt.Sprintf("https://docs.langchain.com/langsmith/%s/managed-deep-agents-%s", name, topic)
}

// json is the report as serde serializes it, for the export fixtures.
func (r *fleetExportReport) json() *OrderedObject {
	out := NewOrderedObject()
	notExported := []any{}
	for _, item := range r.NotExported {
		entry := NewOrderedObject()
		entry.Set("feature", item.Feature)
		entry.Set("summary", item.Summary)
		entry.Set("detail", item.Detail)
		notExported = append(notExported, entry)
	}
	out.Set("not_exported", notExported)
	out.Set("warnings", stringValues(r.Warnings))
	out.Set("left_behind", stringValues(r.LeftBehind))
	setUnlessEmpty(out, "notes", r.Notes)
	if len(r.Connections) > 0 {
		connections := []any{}
		for _, item := range r.Connections {
			entry := NewOrderedObject()
			entry.Set("slug", item.Slug)
			entry.Set("after_first_deploy", item.AfterFirstDeploy)
			entry.Set("summary", item.Summary)
			entry.Set("steps", stringValues(item.Steps))
			connections = append(connections, entry)
		}
		out.Set("connections", connections)
	}
	setUnlessEmpty(out, "sandbox", r.Sandbox)
	setUnlessEmpty(out, "after_first_deploy", r.AfterFirstDeploy)
	setUnlessEmpty(out, "long_tool_names", r.LongToolNames)
	setUnlessEmpty(out, "skills", r.Skills)
	setUnlessEmpty(out, "memory", r.Memory)
	setUnlessEmpty(out, "memory_files", r.MemoryFiles)
	return out
}

func setUnlessEmpty(out *OrderedObject, key string, values []string) {
	if len(values) > 0 {
		out.Set(key, stringValues(values))
	}
}
