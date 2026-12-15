package mda

// Port of the tests in crates/mda/src/fleet_export/mappers (model.rs,
// subagents.rs and memory.rs).

import (
	"strings"
	"testing"
)

func newFleetExport() *fleetExport {
	return &fleetExport{blueprint: NewBlueprint("demo", Python), files: map[string]string{}, claimedFiles: map[string]bool{}}
}

func mustDecodeFleetAgent(t *testing.T, text string) *fleetAgent {
	t.Helper()
	agent, err := decodeFleetAgent(mustParseSerdeJSON(t, text))
	if err != nil {
		t.Fatal(err)
	}
	return &agent
}

func runFleetModelMapper(t *testing.T, model string) *fleetExport {
	t.Helper()
	out := newFleetExport()
	mapFleetModel(mustDecodeFleetAgent(t, `{ "name": "demo", "model": `+model+` }`), out)
	return out
}

func TestModelMapperCopiesAProviderModelWithoutAWarning(t *testing.T) {
	out := runFleetModelMapper(t, `{ "id": "anthropic:claude-sonnet-4-6" }`)
	if out.blueprint.Model == nil || *out.blueprint.Model != "anthropic:claude-sonnet-4-6" || len(out.report.Warnings) != 0 {
		t.Fatalf("model = %v, warnings = %v", out.blueprint.Model, out.report.Warnings)
	}
}

func TestModelMapperReplacesModelsMDACannotRunWithTheDefault(t *testing.T) {
	for _, tc := range [][2]string{
		{`null`, "Fleet's default model"},
		{`{ "id": "" }`, "Fleet's default model"},
		{`{ "id": "langchain:default" }`, "`langchain:default`"},
		{`{ "id": "baseten:kimi" }`, "`baseten:kimi`"},
		{`{ "id": "0f6c1e5a-2f43-4b8e-9d1c-3a7b2c9e8d10" }`, "`0f6c1e5a-2f43-4b8e-9d1c-3a7b2c9e8d10`"},
	} {
		out := runFleetModelMapper(t, tc[0])
		if out.blueprint.Model == nil || *out.blueprint.Model != defaultModel {
			t.Errorf("%s: model = %v", tc[1], out.blueprint.Model)
		}
		if len(out.report.Warnings) != 1 || !strings.Contains(out.report.Warnings[0], tc[1]) || !strings.Contains(out.report.Warnings[0], defaultModel) {
			t.Errorf("%s: warnings = %v", tc[1], out.report.Warnings)
		}
	}
}

func runFleetSubagentsMapper(t *testing.T, model string) *fleetExport {
	t.Helper()
	out := newFleetExport()
	mapFleetSubagents(mustDecodeFleetAgent(t, `{
		"name": "demo",
		"subagents": [{ "name": "helper", "description": "Helps.", "model": `+model+` }]
	}`), out)
	return out
}

func TestSubagentsMapperCopiesASubagentModelMDACanRun(t *testing.T) {
	out := runFleetSubagentsMapper(t, `{ "id": "anthropic:claude-sonnet-4-6" }`)
	if model := out.blueprint.Subagents[0].Model; model == nil || *model != "anthropic:claude-sonnet-4-6" || len(out.report.Warnings) != 0 {
		t.Fatalf("model = %v, warnings = %v", model, out.report.Warnings)
	}
}

func TestSubagentsMapperReplacesASubagentModelMDACannotRunWithTheDefault(t *testing.T) {
	for _, id := range []string{"langchain:default", "baseten:kimi", "0f6c1e5a-2f43-4b8e"} {
		out := runFleetSubagentsMapper(t, `{ "id": "`+id+`" }`)
		if model := out.blueprint.Subagents[0].Model; model == nil || *model != defaultModel {
			t.Errorf("%s: model = %v", id, model)
		}
		if len(out.report.Warnings) != 1 || !strings.Contains(out.report.Warnings[0], "subagent `helper`") || !strings.Contains(out.report.Warnings[0], id) {
			t.Errorf("%s: warnings = %v", id, out.report.Warnings)
		}
	}
}

func TestASubagentWithoutAModelInheritsTheAgents(t *testing.T) {
	out := runFleetSubagentsMapper(t, `null`)
	if out.blueprint.Subagents[0].Model != nil || len(out.report.Warnings) != 0 {
		t.Fatalf("model = %v, warnings = %v", out.blueprint.Subagents[0].Model, out.report.Warnings)
	}
}

func TestOnlyFilesOutsideFleetConfigAreMemory(t *testing.T) {
	for path, config := range map[string]bool{
		"AGENTS.md":                      true,
		"tools.json":                     true,
		"skills/triage/SKILL.md":         true,
		"skills/README.md":               false,
		"subagents/researcher/AGENTS.md": true,
		"wiki/AGENTS.md":                 false,
		"notes/tools.json":               false,
		"skills.md":                      false,
		"pricing.md":                     false,
	} {
		if isFleetConfigFile(path) != config {
			t.Errorf("%s: config = %v", path, !config)
		}
	}
}
