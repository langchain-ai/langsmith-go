package toolgateway

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Parameter describes one argument of a tool for display.
type Parameter struct {
	Name, Type, Description string
	// Default is the default value as JSON, or "" when there is none.
	Default  string
	Required bool
	// Placeholder stands for a value in an example call.
	Placeholder string
}

// Parameters returns a tool's arguments, required ones first.
func Parameters(tool *mcp.Tool) []Parameter {
	schema := readInputSchema(tool)
	var required, optional []Parameter
	for _, name := range slices.Sorted(maps.Keys(schema.Properties)) {
		prop := schema.Properties[name]
		parameter := Parameter{Name: name, Type: prop.display(), Description: prop.Description,
			Default: string(prop.Default), Required: slices.Contains(schema.Required, name), Placeholder: prop.placeholder()}
		if parameter.Required {
			required = append(required, parameter)
		} else {
			optional = append(optional, parameter)
		}
	}
	return append(required, optional...)
}

// Signature renders a tool as name(required: type, optional?: type).
func Signature(tool *mcp.Tool) string {
	var parts []string
	for _, p := range Parameters(tool) {
		mark := ""
		if !p.Required {
			mark = "?"
		}
		parts = append(parts, fmt.Sprintf("%s%s: %s", p.Name, mark, p.Type))
	}
	return tool.Name + "(" + strings.Join(parts, ", ") + ")"
}

// placeholder stands for a value of the property in an example call.
func (p property) placeholder() string {
	if len(p.Enum) > 0 {
		if value, ok := p.Enum[0].(string); ok {
			return value
		}
	}
	types := p.types()
	if slices.Contains(types, "object") || slices.Contains(types, "array") {
		return "<json>"
	}
	if len(types) == 0 {
		return "<value>"
	}
	return "<" + types[0] + ">"
}

func (p property) display() string {
	if len(p.Enum) > 0 {
		values := make([]string, len(p.Enum))
		for i, value := range p.Enum {
			raw, _ := json.Marshal(value)
			values[i] = string(raw)
		}
		return strings.Join(values, " | ")
	}
	var names []string
	for _, name := range p.types() {
		if name == "array" {
			if item := p.itemProperty().display(); item != "any" {
				name = item + "[]"
				if strings.Contains(item, " ") {
					name = "(" + item + ")[]"
				}
			}
		}
		if name != "null" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return "any"
	}
	return strings.Join(names, " | ")
}

// Text renders a tool result for reading: its text, a line in place of each
// image, sound or file, and its structured content when there is no text.
func Text(result *mcp.CallToolResult) string {
	var parts []string
	for _, content := range result.Content {
		switch c := content.(type) {
		case *mcp.TextContent:
			parts = append(parts, c.Text)
		case *mcp.ImageContent:
			parts = append(parts, fmt.Sprintf("[image: %s, %d bytes; use --save-images to keep it]", c.MIMEType, len(c.Data)))
		case *mcp.AudioContent:
			parts = append(parts, fmt.Sprintf("[audio: %s, %d bytes; use --format json for the data]", c.MIMEType, len(c.Data)))
		case *mcp.ResourceLink:
			parts = append(parts, fmt.Sprintf("[resource: %s]", c.URI))
		case *mcp.EmbeddedResource:
			if c.Resource != nil && c.Resource.Text != "" {
				parts = append(parts, c.Resource.Text)
			} else if c.Resource != nil {
				parts = append(parts, fmt.Sprintf("[resource: %s, %d bytes; use --format json for the data]", c.Resource.URI, len(c.Resource.Blob)))
			}
		}
	}
	if len(parts) == 0 && result.StructuredContent != nil {
		if raw, err := json.MarshalIndent(result.StructuredContent, "", "  "); err == nil {
			return string(raw)
		}
	}
	return strings.Join(parts, "\n")
}

// Data returns what a result holds, without MCP's wrapping: its structured
// content, or else its text, read as JSON when it is JSON. Content that isn't
// text, such as an image, stays as MCP encodes it, so nothing is lost. Several
// items become an array, and an empty result is null.
func Data(result *mcp.CallToolResult) (json.RawMessage, error) {
	if result.StructuredContent != nil {
		return json.Marshal(result.StructuredContent)
	}
	var values []json.RawMessage
	for _, content := range result.Content {
		var item any = content
		switch c := content.(type) {
		case *mcp.TextContent:
			item = c.Text
		case *mcp.EmbeddedResource:
			if c.Resource != nil && c.Resource.Blob == nil {
				item = c.Resource.Text
			}
		}
		if text, ok := item.(string); ok {
			if value := json.RawMessage(strings.TrimSpace(text)); json.Valid(value) {
				values = append(values, value)
				continue
			}
		}
		value, err := json.Marshal(item)
		if err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	switch len(values) {
	case 0:
		return json.RawMessage("null"), nil
	case 1:
		return values[0], nil
	}
	return json.Marshal(values)
}

// Summary is the first line of the tool's description.
func (r SearchResult) Summary() string { return FirstLine(r.Description) }

// FirstLine returns the first line of a description.
func FirstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(line)
}
