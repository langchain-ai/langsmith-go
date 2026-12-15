package mda

// Port of crates/mda/src/init/scaffold.rs: create the target directory and
// write starter project files.

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

const (
	// agentNamePlaceholder in agent templates is replaced with the scaffold
	// project name.
	agentNamePlaceholder = "__MDA_AGENT_NAME__"
	// modelPlaceholder in agent templates is replaced with the model to run.
	modelPlaceholder = "__MDA_MODEL__"
	// agentOptionsPlaceholder in agent templates is replaced with extra
	// `define…Agent` arguments (`interrupt_on`), or nothing.
	agentOptionsPlaceholder = "__MDA_AGENT_OPTIONS__"
	// agentImportsPlaceholder in agent templates is replaced with the import
	// of the `tools/mcp` definitions subagents select, or nothing.
	agentImportsPlaceholder = "__MDA_AGENT_IMPORTS__"
	// memoryLayersPlaceholder in memory templates is replaced with the chosen
	// layer arguments.
	memoryLayersPlaceholder = "__MDA_MEMORY_LAYERS__"
	// agentFilePlaceholder in the `AGENTS.md` template is replaced with the
	// agent file name.
	agentFilePlaceholder = "__MDA_AGENT_FILE__"
	// installCommandPlaceholder in the `AGENTS.md` template is replaced with
	// the install command.
	installCommandPlaceholder = "__MDA_INSTALL_COMMAND__"
	// docsURLPlaceholder in the `AGENTS.md` template is replaced with the
	// quickstart docs URL.
	docsURLPlaceholder = "__MDA_DOCS_URL__"

	// defaultModel is the model a scaffolded agent runs on when the caller
	// names none.
	defaultModel = "openai:gpt-6-luna"
)

// validateProjectName rejects a project name that cannot be used as an agent
// name.
//
// The project name becomes the deployed agent's assistant id, so it has to
// satisfy the same rules `mda deploy` enforces.
func validateProjectName(name string) error {
	if IsValidAssistantID(name) {
		return nil
	}
	return fmt.Errorf("project name %s is not a valid agent name; use [a-zA-Z][a-zA-Z0-9_-]* (e.g. my-agent)", rustDebug(name))
}

// scaffoldFile is one file to write, at a path relative to the project with
// forward slashes.
type scaffoldFile struct{ name, contents string }

// scaffold creates the target directory and writes the starter project files.
func scaffold(dir, name string, blueprint *Blueprint) (InitSummary, error) {
	if err := validateProjectName(name); err != nil {
		return InitSummary{}, err
	}
	language := blueprint.Language
	model, err := scaffoldModel(blueprint.Model)
	if err != nil {
		return InitSummary{}, err
	}

	if err := os.MkdirAll(dir, 0o755); err != nil {
		return InitSummary{}, fmt.Errorf("failed to create project directory %s: %w", dir, pathErrorCause(err))
	}

	agentFileName, sandboxFile, sandboxContents, agentTemplate := "agent.ts", "sandbox/index.ts", initSandboxTS, initAgentTS
	if language == Python {
		agentFileName, sandboxFile, sandboxContents, agentTemplate = "agent.py", "sandbox/__init__.py", initSandboxPY, initAgentPY
	}
	agentContents := strings.ReplaceAll(agentTemplate, agentNamePlaceholder, name)
	agentContents = strings.ReplaceAll(agentContents, modelPlaceholder, model)
	agentContents = strings.ReplaceAll(agentContents, agentImportsPlaceholder, subagentImports(blueprint.Subagents, language))
	agentContents = strings.ReplaceAll(agentContents, agentOptionsPlaceholder,
		mcpAgentOptions(blueprint.InterruptOn, language)+subagentsOption(blueprint.Subagents, language))

	files := []scaffoldFile{
		{agentFileName, agentContents},
		{"instructions.md", scaffoldInstructions(blueprint.Instructions)},
		{language.ManifestName(), manifestContents(name, language)},
	}
	if language == TypeScript {
		files = append(files, scaffoldFile{"tsconfig.json", initTsconfigJSON})
	}
	// Deployment requires an identity declaration, so every starter has one.
	if language == Python {
		files = append(files, scaffoldFile{"identity.py", initIdentityPY})
	} else {
		files = append(files, scaffoldFile{"identity.ts", initIdentityTS})
	}
	// Memory is opt-in end to end: no `--memory` flag means no declaration,
	// and a project without one keeps nothing between runs.
	if choice := blueprint.Memory; choice != nil {
		fileName, template := "memory.ts", initMemoryTS
		if language == Python {
			fileName, template = "memory.py", initMemoryPY
		}
		files = append(files, scaffoldFile{fileName, strings.ReplaceAll(template, memoryLayersPlaceholder, choice.layersArgument(language))})
	}
	if blueprint.Sandbox {
		files = append(files, scaffoldFile{sandboxFile, sandboxModule(sandboxContents, blueprint.SandboxOptions, language)})
	}
	if module, ok := mcpModule(blueprint.McpDefinitions, language); ok {
		files = append(files, scaffoldFile{language.ident("tools/mcp.ts", "tools/mcp.py"), module})
	}
	var subagentModels []string
	for _, subagent := range blueprint.Subagents {
		if subagent.Model != nil {
			subagentModels = append(subagentModels, *subagent.Model)
		}
	}
	env := envFile(model, subagentModels)
	if blueprint.Sandbox && blueprint.SandboxOptions != nil {
		env += sandboxEnvVars(blueprint.SandboxOptions.EnvVars)
	}
	files = append(files,
		scaffoldFile{"README.md", readme(name, blueprint)},
		scaffoldFile{"AGENTS.md", scaffoldAgentsMD(name, agentFileName, language)},
		scaffoldFile{".env", env},
		scaffoldFile{".gitignore", initGitignore},
	)
	skills, err := scaffoldSkillFiles(blueprint.Skills)
	if err != nil {
		return InitSummary{}, err
	}
	files = append(files, skills...)

	created := make([]string, 0, len(files))
	for _, file := range files {
		path := rustPathJoin(dir, filepath.FromSlash(file.name))
		if parent := filepath.Dir(path); parent != "" {
			if err := os.MkdirAll(parent, 0o755); err != nil {
				return InitSummary{}, fmt.Errorf("failed to create %s: %w", parent, pathErrorCause(err))
			}
		}
		if err := os.WriteFile(path, []byte(file.contents), 0o644); err != nil {
			return InitSummary{}, fmt.Errorf("failed to write %s: %w", path, pathErrorCause(err))
		}
		created = append(created, path)
	}
	return InitSummary{Root: dir, Files: created}, nil
}

// scaffoldAgentsMD is the `AGENTS.md` to write for this project and language.
func scaffoldAgentsMD(name, agentFile string, language Language) string {
	contents := strings.ReplaceAll(initAgentsMD, agentNamePlaceholder, name)
	contents = strings.ReplaceAll(contents, agentFilePlaceholder, agentFile)
	contents = strings.ReplaceAll(contents, installCommandPlaceholder, installCommand(language))
	return strings.ReplaceAll(contents, docsURLPlaceholder, quickstartDocsURL(language))
}

// scaffoldSkillFiles is each skill file at `skills/<name>/<path>`, refusing a
// name or path that would land outside its skill's directory.
func scaffoldSkillFiles(skills map[string]map[string]string) ([]scaffoldFile, error) {
	var files []scaffoldFile
	for _, name := range slices.Sorted(maps.Keys(skills)) {
		skill := skills[name]
		for _, path := range slices.Sorted(maps.Keys(skill)) {
			relative, ok := normalPathComponents(name, path)
			if !ok {
				return nil, fmt.Errorf("refusing to write skill file %s/%s outside skills/%s/", name, path, name)
			}
			files = append(files, scaffoldFile{"skills/" + relative, skill[path]})
		}
	}
	return files, nil
}

// normalPathComponents joins name and path the way Rust's Path::join does and
// returns the result with forward slashes, or false unless every component is
// a plain name: no root, no drive, no `..`, and no `.` that Rust keeps (a
// leading one).
func normalPathComponents(name, path string) (string, bool) {
	joined := name + "/" + path
	if name == "" || filepath.IsAbs(path) || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) || filepath.VolumeName(path) != "" {
		joined = path
	}
	if os.PathSeparator == '\\' {
		joined = strings.ReplaceAll(joined, `\`, "/")
	}
	if joined == "" || strings.HasPrefix(joined, "/") || filepath.VolumeName(joined) != "" {
		return "", false
	}
	var components []string
	for index, component := range strings.Split(joined, "/") {
		switch component {
		case "":
			// Repeated and trailing separators are not components.
		case ".":
			// Rust drops `.` everywhere but at the start of a path.
			if index == 0 {
				return "", false
			}
		case "..":
			return "", false
		default:
			components = append(components, component)
		}
	}
	if len(components) == 0 {
		return "", true
	}
	return strings.Join(components, "/"), true
}

// scaffoldInstructions is the system prompt to write, from the caller's own
// text or the starter.
//
// A prompt handed over on a command line rarely ends in a newline, and one
// read out of a file usually ends in several; `instructions.md` is a file the
// developer will edit next, so it gets exactly one. Leading whitespace is
// kept: it can be part of the prompt (an indented first line).
func scaffoldInstructions(text *string) string {
	if text != nil {
		if trimmed := strings.TrimRightFunc(*text, unicode.IsSpace); trimmed != "" {
			return trimmed + "\n"
		}
	}
	return initInstructionsMD
}

// scaffoldModel is the model to define the agent with, rejecting anything
// that would not survive being written into a source file as a quoted string.
func scaffoldModel(requested *string) (string, error) {
	if requested == nil {
		return defaultModel, nil
	}
	model := strings.TrimSpace(*requested)
	if model == "" {
		return defaultModel, nil
	}
	if strings.ContainsAny(model, "\"'\\\n\r") {
		return "", fmt.Errorf("model %s contains characters that cannot be written into an agent file", rustDebug(model))
	}
	return model, nil
}
