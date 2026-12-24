package toolgateway

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Argument is one name=value tool argument from the command line.
type Argument struct {
	Name, Value string
}

var argumentPattern = regexp.MustCompile(`(?s)^([A-Za-z_$][\w.$-]*)[=:](.*)$`)

// ParseArguments reads name=value and name:value words. A value that starts
// with @ names a file to read the value from, and @@ stands for a literal @.
func ParseArguments(words []string) ([]Argument, error) {
	arguments := make([]Argument, 0, len(words))
	for _, word := range words {
		m := argumentPattern.FindStringSubmatch(word)
		if m == nil {
			return nil, fmt.Errorf("argument %q must be name=value", word)
		}
		value := m[2]
		switch {
		case strings.HasPrefix(value, "@@"):
			value = value[1:]
		case strings.HasPrefix(value, "@"):
			data, err := os.ReadFile(value[1:])
			if err != nil {
				return nil, fmt.Errorf("argument %s: %w", m[1], err)
			}
			if !utf8.Valid(data) {
				return nil, fmt.Errorf("argument %s: %s is not UTF-8 text", m[1], value[1:])
			}
			value = string(data)
		}
		arguments = append(arguments, Argument{Name: m[1], Value: value})
	}
	return arguments, nil
}

// Word returns the name=value word ParseArguments reads as name and exactly
// value, never as a file. It reports false for a name no word can carry.
func Word(name, value string) (string, bool) {
	if strings.HasPrefix(value, "@") {
		value = "@" + value
	}
	word := name + "=" + value
	m := argumentPattern.FindStringSubmatch(word)
	return word, m != nil && m[1] == name
}

// property is the part of a tool's input schema that decides how a
// command-line value becomes JSON.
type property struct {
	Type        any        `json:"type"`
	Enum        []any      `json:"enum"`
	Items       *property  `json:"items"`
	AnyOf       []property `json:"anyOf"`
	OneOf       []property `json:"oneOf"`
	Description string     `json:"description"`
	// Default is raw so that a default of null or 0 is told from none.
	Default json.RawMessage `json:"default"`
}

type inputSchema struct {
	Properties           map[string]property `json:"properties"`
	Required             []string            `json:"required"`
	AdditionalProperties any                 `json:"additionalProperties"`
}

func readInputSchema(tool *mcp.Tool) inputSchema {
	var schema inputSchema
	// Unmarshal skips the parts it can't read, such as a property whose schema
	// is just true, and those accept any value.
	if raw, err := json.Marshal(tool.InputSchema); err == nil {
		_ = json.Unmarshal(raw, &schema)
	}
	return schema
}

// types returns the JSON types the property accepts, or none when its schema
// doesn't say.
func (p property) types() []string {
	var types []string
	switch t := p.Type.(type) {
	case string:
		types = append(types, t)
	case []any:
		for _, each := range t {
			if name, ok := each.(string); ok {
				types = append(types, name)
			}
		}
	}
	for _, option := range slices.Concat(p.AnyOf, p.OneOf) {
		types = append(types, option.types()...)
	}
	return types
}

// itemProperty returns the schema of the property's array items.
func (p property) itemProperty() property {
	if p.Items != nil {
		return *p.Items
	}
	for _, option := range slices.Concat(p.AnyOf, p.OneOf) {
		if option.Items != nil {
			return *option.Items
		}
	}
	return property{}
}

// EncodeArguments turns command-line arguments into the JSON object a tool
// call takes, reading each value as the type the tool's schema gives it, so a
// numeric-looking ID stays a string when the tool takes a string. Repeating a
// name builds an array.
func EncodeArguments(tool *mcp.Tool, arguments []Argument) (json.RawMessage, error) {
	schema := readInputSchema(tool)
	values := map[string][]string{}
	for _, argument := range arguments {
		values[argument.Name] = append(values[argument.Name], argument.Value)
	}
	object := make(map[string]json.RawMessage, len(values))
	var problems []error
	for _, name := range slices.Sorted(maps.Keys(values)) {
		prop, known := schema.Properties[name]
		if !known && schema.AdditionalProperties == false {
			problems = append(problems, fmt.Errorf("unknown argument %q", name))
			continue
		}
		value, err := encodeValues(prop, values[name])
		if err != nil {
			problems = append(problems, fmt.Errorf("argument %s %w", name, err))
			continue
		}
		object[name] = value
	}
	for _, name := range schema.Required {
		if _, ok := values[name]; !ok {
			problems = append(problems, fmt.Errorf("missing argument %q", name))
		}
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%w\nusage: %s", errors.Join(problems...), Signature(tool))
	}
	return json.Marshal(object)
}

func encodeValues(prop property, values []string) (json.RawMessage, error) {
	types := prop.types()
	if len(values) == 1 {
		value, err := encodeValue(types, values[0])
		if err == nil || !slices.Contains(types, "array") {
			return value, err
		}
	} else if len(types) > 0 && !slices.Contains(types, "array") {
		return nil, errors.New("was given more than once, and takes one value")
	}
	items := make([]json.RawMessage, len(values))
	for i, value := range values {
		item, err := encodeValue(prop.itemProperty().types(), value)
		if err != nil {
			return nil, err
		}
		items[i] = item
	}
	return json.Marshal(items)
}

// encodeValue reads value as one of types. JSON of a listed type wins over a
// string, so null and 5 keep their meaning for a nullable or mixed property.
// With no types, JSON is taken as it is and anything else is a string.
func encodeValue(types []string, value string) (json.RawMessage, error) {
	var parsed any
	raw := json.RawMessage(strings.TrimSpace(value))
	if json.Unmarshal(raw, &parsed) == nil {
		_, isString := parsed.(string)
		if len(types) == 0 || !isString && slices.ContainsFunc(types, func(t string) bool { return hasType(parsed, t) }) {
			return raw, nil
		}
	}
	if len(types) == 0 || slices.Contains(types, "string") {
		return json.Marshal(value)
	}
	return nil, fmt.Errorf("must be %s, got %q", strings.Join(types, " or "), value)
}

func hasType(value any, name string) bool {
	switch v := value.(type) {
	case nil:
		return name == "null"
	case bool:
		return name == "boolean"
	case float64:
		return name == "number" || name == "integer" && v == float64(int64(v))
	case []any:
		return name == "array"
	case map[string]any:
		return name == "object"
	}
	return false
}
