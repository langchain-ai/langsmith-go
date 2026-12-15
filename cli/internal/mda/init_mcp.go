package mda

// Port of crates/mda/src/init/mcp.rs: source text for a blueprint's MCP
// definitions (`tools/mcp.{ts,py}`) and its `interrupt_on` entries in the
// agent file.
//
// The agent loads only `mcp`; each other definition loads only for the
// subagents that select it.

import (
	"maps"
	"slices"
	"strings"
)

// mcpModule is `tools/mcp.ts` or `tools/mcp.py`, and false with no
// definitions. `mcp` comes first and is written even when only subagents have
// servers, since the build requires it. Every server may be commented out,
// leaving a map empty.
func mcpModule(definitions []McpDefinition, language Language) (string, bool) {
	if len(definitions) == 0 {
		return "", false
	}
	// Commented-out servers count too, so uncommenting one just works.
	usesConnections := false
	var agent []McpServer
	foundAgent := false
	for _, definition := range definitions {
		for _, server := range definition.Servers {
			usesConnections = usesConnections || server.Connection != nil
		}
		if definition.Name == AgentMCP && !foundAgent {
			agent, foundAgent = definition.Servers, true
		}
	}
	var out strings.Builder
	switch {
	case language == Python && usesConnections:
		out.WriteString("from managed_deepagents import connections, define_mcp\n\n")
	case language == Python:
		out.WriteString("from managed_deepagents import define_mcp\n\n")
	case usesConnections:
		out.WriteString("import { connections, defineMcp } from \"managed-deepagents\";\n\n")
	default:
		out.WriteString("import { defineMcp } from \"managed-deepagents\";\n\n")
	}
	out.WriteString(mcpDefinition(AgentMCP, agent, language))
	for _, own := range definitions {
		if own.Name == AgentMCP {
			continue
		}
		out.WriteString("\n")
		out.WriteString(mcpDefinition(mcpExportName(own.Name, language), own.Servers, language))
	}
	return out.String(), true
}

// mcpDefinition is one exported `define_mcp` / `defineMcp` named name.
func mcpDefinition(name string, servers []McpServer, language Language) string {
	open := "export const " + name + " = defineMcp({\n  servers: {\n"
	closing, comment, indent := "  },\n});\n", "// ", "    "
	if language == Python {
		open = name + " = define_mcp(\n    servers={\n"
		closing, comment, indent = "    },\n)\n", "# ", "        "
	}
	var out strings.Builder
	out.WriteString(open)
	for _, server := range servers {
		block := mcpServerBlock(server, language)
		if server.CommentedOut == nil {
			out.WriteString(block)
			continue
		}
		sourceCommentedOut(&out, *server.CommentedOut, block, indent, comment)
	}
	out.WriteString(closing)
	return out.String()
}

// mcpServerBlock is one `servers` entry, indented for its place in the module.
func mcpServerBlock(server McpServer, language Language) string {
	var out strings.Builder
	if language == Python {
		out.WriteString("        " + sourceLit(server.Key) + ": {\n")
		out.WriteString("            \"transport\": \"http\",\n")
		out.WriteString("            \"url\": " + sourceLit(server.URL) + ",\n")
		if server.LangsmithAuth {
			out.WriteString("            \"auth\": \"langsmith\",\n")
		}
		if connection := server.Connection; connection != nil {
			out.WriteString("            \"connection\": connections.get(" + sourceLit(connection.Slug) +
				", {\"type\": \"" + sourceOwner(connection.Owner) + "\"}),\n")
		}
		out.WriteString("            \"include_tools\": [\n")
		for _, tool := range server.IncludeTools {
			out.WriteString("                " + sourceLit(tool) + ",\n")
		}
		out.WriteString("            ],\n        },\n")
		return out.String()
	}
	out.WriteString("    " + sourceLit(server.Key) + ": {\n")
	out.WriteString("      transport: \"http\",\n")
	out.WriteString("      url: " + sourceLit(server.URL) + ",\n")
	if server.LangsmithAuth {
		out.WriteString("      auth: \"langsmith\",\n")
	}
	if connection := server.Connection; connection != nil {
		out.WriteString("      connection: connections.get(" + sourceLit(connection.Slug) +
			", { type: \"" + sourceOwner(connection.Owner) + "\" }),\n")
	}
	out.WriteString("      includeTools: [\n")
	for _, tool := range server.IncludeTools {
		out.WriteString("        " + sourceLit(tool) + ",\n")
	}
	out.WriteString("      ],\n    },\n")
	return out.String()
}

// mcpAgentOptions is the `interrupt_on` / `interruptOn` argument lines for the
// agent file, or nothing when no tool asks first.
func mcpAgentOptions(interruptOn map[string]InterruptRule, language Language) string {
	return mcpInterruptOption(interruptOn, 1, language)
}

// mcpInterruptOption is an `interrupt_on` / `interruptOn` entry indented depth
// levels, or nothing when no tool asks first. Python keys are quoted, as in a
// dict literal.
func mcpInterruptOption(interruptOn map[string]InterruptRule, depth int, language Language) string {
	if len(interruptOn) == 0 {
		return ""
	}
	step, open, yes, decisions, description := "  ", "interruptOn: ", "true", "allowedDecisions", "description"
	if language == Python {
		step, open, yes, decisions, description = "    ", "\"interrupt_on\": ", "True", "\"allowed_decisions\"", "\"description\""
		if depth == 1 {
			open = "interrupt_on="
		}
	}
	outer := strings.Repeat(step, depth)
	indent := strings.Repeat(step, depth+1)
	var out strings.Builder
	out.WriteString(outer + open + "{\n")
	for _, tool := range slices.Sorted(maps.Keys(interruptOn)) {
		rule := interruptOn[tool]
		value := yes
		if len(rule.AllowedDecisions) > 0 || rule.Description != nil {
			var fields []string
			if len(rule.AllowedDecisions) > 0 {
				items := make([]string, len(rule.AllowedDecisions))
				for i, decision := range rule.AllowedDecisions {
					items[i] = sourceLit(decision)
				}
				fields = append(fields, decisions+": ["+strings.Join(items, ", ")+"]")
			}
			if rule.Description != nil {
				fields = append(fields, description+": "+sourceLit(*rule.Description))
			}
			if language == Python {
				value = "{" + strings.Join(fields, ", ") + "}"
			} else {
				value = "{ " + strings.Join(fields, ", ") + " }"
			}
		}
		out.WriteString(indent + sourceLit(tool) + ": " + value + ",\n")
	}
	out.WriteString(outer + "},\n")
	return out.String()
}
