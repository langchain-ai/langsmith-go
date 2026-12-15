package mda

// Port of crates/mda/src/init/subagents.rs: source text for a blueprint's
// subagents: the `subagents` argument in the agent file, and the import of the
// `tools/mcp` definitions they select.

import (
	"slices"
	"strings"
)

// mcpExportName is a `tools/mcp` export name as written in language:
// snake_case in Python, camelCase in TypeScript
// (`web_researcher_subagent_mcp` becomes `webResearcherSubagentMcp`).
func mcpExportName(name string, language Language) string {
	if language == Python {
		return name
	}
	var out strings.Builder
	index := 0
	for _, word := range strings.Split(name, "_") {
		if word == "" {
			continue
		}
		if index > 0 {
			first := word[0]
			if first >= 'a' && first <= 'z' {
				first -= 'a' - 'A'
			}
			out.WriteByte(first)
			word = word[1:]
		}
		out.WriteString(word)
		index++
	}
	return out.String()
}

// subagentImports is the import of the definitions the subagents select, for
// the line after the agent file's `managed-deepagents` import, or nothing.
func subagentImports(subagents []Subagent, language Language) string {
	var names []string
	for _, subagent := range subagents {
		for _, name := range subagent.Mcp {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	if len(names) == 0 {
		return ""
	}
	// `mcp` first, then each subagent's own in order.
	slices.SortStableFunc(names, func(a, b string) int {
		switch {
		case a == AgentMCP && b != AgentMCP:
			return -1
		case a != AgentMCP && b == AgentMCP:
			return 1
		}
		return 0
	})
	for i, name := range names {
		names[i] = mcpExportName(name, language)
	}
	if language == Python {
		return "\nfrom tools.mcp import " + strings.Join(names, ", ") + "\n"
	}
	return "import { " + strings.Join(names, ", ") + " } from \"./tools/mcp\";\n"
}

// subagentsOption is the `subagents` argument lines for the agent file, or
// nothing.
func subagentsOption(subagents []Subagent, language Language) string {
	if len(subagents) == 0 {
		return ""
	}
	py := language == Python
	open, closing, item, field := "  subagents: [\n", "  ],\n", "    ", "      "
	if py {
		open, closing, item, field = "    subagents=[\n", "    ],\n", "        ", "            "
	}
	// Python dict keys are string literals; TypeScript object keys are bare.
	key := func(python, typescript string) string {
		if py {
			return sourceLit(python)
		}
		return typescript
	}
	var out strings.Builder
	out.WriteString(open)
	for _, subagent := range subagents {
		out.WriteString(item + "{\n")
		out.WriteString(field + key("name", "name") + ": " + sourceLit(subagent.Name) + ",\n")
		out.WriteString(field + key("description", "description") + ": " + sourceLit(subagent.Description) + ",\n")
		out.WriteString(field + key("system_prompt", "systemPrompt") + ": " + sourceLit(subagent.SystemPrompt) + ",\n")
		if subagent.Model != nil {
			out.WriteString(field + key("model", "model") + ": " + sourceLit(*subagent.Model) + ",\n")
		}
		mcp := make([]string, len(subagent.Mcp))
		for i, name := range subagent.Mcp {
			mcp[i] = mcpExportName(name, language)
		}
		out.WriteString(field + key("mcp", "mcp") + ": [" + strings.Join(mcp, ", ") + "],\n")
		out.WriteString(mcpInterruptOption(subagent.InterruptOn, 3, language))
		out.WriteString(item + "},\n")
	}
	out.WriteString(closing)
	return out.String()
}
