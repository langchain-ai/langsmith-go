package mda

// Port of crates/mda/src/agent_config.rs: static extraction of the authored
// `defineDeepAgent` / `define_deep_agent` config.
//
// Most helpers are deliberately best-effort: if the agent config is dynamic or
// missing, MDA falls back to the default behavior instead of failing deploy.
// A file that does not parse is not best-effort territory — the config it
// declares is unknowable, so it is reported instead of defaulted.
//
// A static agent `name` is required because it becomes the LangGraph graph key
// / assistant id and the default LangSmith deployment name. A factory must
// return a definition with an inline string literal name so MDA can read it
// without executing the resolver.

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// agentNameKind is the outcome of reading an authored `name`.
type agentNameKind int

const (
	// agentNameAbsent: no `name` property/keyword on the definition.
	agentNameAbsent agentNameKind = iota
	// agentNameStatic: a compile-time string literal (or resolvable binding).
	agentNameStatic
	// agentNameDynamic: present but not a static string MDA can resolve.
	agentNameDynamic
)

// agentNameValue is an authored `name` as far as MDA can read it statically.
// The Python extractor emits it as `{"kind": "STATIC", "value": ...}`.
type agentNameValue struct {
	kind  agentNameKind
	value string
}

func staticName(value string) agentNameValue {
	return agentNameValue{kind: agentNameStatic, value: value}
}

var (
	absentName  = agentNameValue{kind: agentNameAbsent}
	dynamicName = agentNameValue{kind: agentNameDynamic}
)

// UnmarshalJSON reads the Python extractor's tagged form.
func (v *agentNameValue) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind  string  `json:"kind"`
		Value *string `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	switch raw.Kind {
	case "ABSENT":
		*v = absentName
	case "DYNAMIC":
		*v = dynamicName
	case "STATIC":
		if raw.Value == nil {
			return errors.New("missing field `value`")
		}
		*v = staticName(*raw.Value)
	default:
		return fmt.Errorf("unknown variant `%s`, expected one of `ABSENT`, `STATIC`, `DYNAMIC`", raw.Kind)
	}
	return nil
}

// AgentStaticConfig is the static fields extracted from the authored agent
// definition in one pass.
type AgentStaticConfig struct {
	// AssistantID is the canonical LangGraph graph / assistant id from the
	// authored `name`.
	AssistantID string
	// Model is the static `model` string when resolvable, else "".
	Model string
	// HasModel reports whether Model was resolved.
	HasModel bool
	// IsFactory reports whether the exported `agent` is a per-run factory.
	IsFactory bool
	// AsyncSubagents are the subagents marked async, each built as its own graph.
	AsyncSubagents []AsyncSubagentGraph
	// UnreadableSubagents counts subagent entries MDA cannot read statically
	// (helper calls, spreads, imports).
	UnreadableSubagents int
	// AsyncSubagentKeys is the literal keys each async subagent spec sets
	// (Python only).
	AsyncSubagentKeys []AsyncSubagentKeys
}

// AsyncSubagentKeys is the literal keys of one async subagent spec, and its
// name when it is a literal.
type AsyncSubagentKeys struct {
	Name *string  `json:"name"`
	Keys []string `json:"keys"`
}

// GeneralPurposeSubagent is the name of the general-purpose subagent, which
// MDA also runs async on served builds.
const GeneralPurposeSubagent = "general-purpose"

// ServedAsyncSubagents is the async subagents to build for a served agent: the
// declared ones, plus the general-purpose subagent unless one is declared
// async already.
func (c AgentStaticConfig) ServedAsyncSubagents() []AsyncSubagentGraph {
	graphs := slices.Clone(c.AsyncSubagents)
	graphID := c.AssistantID + "--" + GeneralPurposeSubagent
	// Compare graph ids: a declared `general_purpose` normalizes to the same one.
	for _, graph := range graphs {
		if graph.GraphID == graphID {
			return graphs
		}
	}
	return append(graphs, AsyncSubagentGraph{
		Name:    GeneralPurposeSubagent,
		GraphID: graphID,
		Export:  "agent__general_purpose",
	})
}

// AsyncSubagentGraph is an async subagent and the graph MDA builds for it.
type AsyncSubagentGraph struct {
	// Name is the authored subagent `name`.
	Name string
	// GraphID is the graph key in langgraph.json: `<assistant_id>--<normalized name>`.
	GraphID string
	// Export is the export of its graph factory in the generated entry.
	Export string
}

// agentConfigFields is the fields extracted before `name` validation, shared
// by the language extractors. Its JSON form is the Python extractor's output.
type agentConfigFields struct {
	Name                  agentNameValue      `json:"name"`
	Model                 *string             `json:"model"`
	IsFactory             bool                `json:"is_factory"`
	DeclaresDisableMemory bool                `json:"declares_disable_memory"`
	UnsupportedKeys       []string            `json:"unsupported_keys"`
	AsyncSubagents        []agentNameValue    `json:"async_subagents"`
	UnreadableSubagents   int                 `json:"unreadable_subagents"`
	AsyncSubagentKeys     []AsyncSubagentKeys `json:"async_subagent_keys"`
}

// projectError is an error about the authored project, which the user fixes
// by editing it.
func projectError(format string, args ...any) error {
	// The mda CLI's wording, kept verbatim: sentences, not Go error strings.
	return exitcode.WithCode(fmt.Errorf(format, args...), exitcode.Input)
}

// ReadAgentStaticConfig reads the agent file once and extracts graph identity
// and static build metadata.
func ReadAgentStaticConfig(project *Project) (AgentStaticConfig, error) {
	fileLabel := project.AgentFile
	fields, err := readAgentConfigFields(project)
	if err != nil {
		return AgentStaticConfig{}, err
	}
	assistantID, err := resolveAssistantID(fields.Name, fileLabel, project.Language)
	if err != nil {
		return AgentStaticConfig{}, err
	}
	asyncSubagents, err := resolveAsyncSubagents(fields.AsyncSubagents, assistantID, fileLabel, project.Language)
	if err != nil {
		return AgentStaticConfig{}, err
	}
	config := AgentStaticConfig{
		AssistantID:         assistantID,
		IsFactory:           fields.IsFactory,
		AsyncSubagents:      asyncSubagents,
		UnreadableSubagents: fields.UnreadableSubagents,
		AsyncSubagentKeys:   fields.AsyncSubagentKeys,
	}
	if fields.Model != nil {
		config.Model, config.HasModel = *fields.Model, true
	}
	return config, nil
}

func resolveAsyncSubagents(values []agentNameValue, assistantID, fileLabel string, language Language) ([]AsyncSubagentGraph, error) {
	var graphs []AsyncSubagentGraph
	for _, value := range values {
		if value.kind != agentNameStatic {
			flag := language.ident("`async: true`", "`\"async\": True`")
			spread := language.ident("`...spread`", "`**spread`")
			return nil, projectError(
				"async subagents in %s must set `name` and %s as literals, after any %s, so MDA can build a graph for each one.",
				fileLabel, flag, spread,
			)
		}
		name := value.value
		normalized, err := NormalizeName(name)
		if err != nil {
			return nil, fmt.Errorf("invalid async subagent name %s in %s: %w", rustDebug(name), fileLabel, err)
		}
		graphID := assistantID + "--" + normalized
		if err := ValidateAssistantID(graphID, fileLabel); err != nil {
			return nil, err
		}
		for _, graph := range graphs {
			if graph.GraphID == graphID {
				return nil, fmt.Errorf(
					"async subagent %s in %s has the same graph id as another subagent (%s); names are compared after normalization",
					rustDebug(name), fileLabel, graphID,
				)
			}
		}
		graphs = append(graphs, AsyncSubagentGraph{
			Name:    name,
			GraphID: graphID,
			Export:  "agent__" + strings.ReplaceAll(normalized, "-", "_"),
		})
	}
	return graphs, nil
}

// AgentDeclaresDisableMemory reports whether the authored agent still sets the
// retired memory opt-out.
func AgentDeclaresDisableMemory(project *Project) (bool, error) {
	fields, err := readAgentConfigFields(project)
	if err != nil {
		return false, err
	}
	return fields.DeclaresDisableMemory, nil
}

// AgentAssistantID resolves the LangGraph graph / assistant id from the
// exported agent entry. Static definitions use their required authored `name`.
// Factories must return a definition whose `name` is an inline string literal.
func AgentAssistantID(project *Project) (string, error) {
	config, err := ReadAgentStaticConfig(project)
	if err != nil {
		return "", err
	}
	return config.AssistantID, nil
}

func readAgentConfigFields(project *Project) (agentConfigFields, error) {
	agentPath := filepath.Join(project.Root, project.AgentFile)
	source, err := os.ReadFile(agentPath)
	if err != nil {
		return agentConfigFields{}, fmt.Errorf("failed to read %s: %w", agentPath, err)
	}
	fileLabel := project.AgentFile
	var fields agentConfigFields
	switch project.Language {
	case TypeScript:
		fields, err = extractAgentConfigTypeScript(string(source), fileLabel)
	default:
		fields, err = extractAgentConfigPython(string(source), fileLabel)
	}
	if err != nil {
		return agentConfigFields{}, err
	}
	if err := validateAgentKeys(fields.UnsupportedKeys, fileLabel, project.Language); err != nil {
		return agentConfigFields{}, err
	}
	return fields, nil
}

func validateAgentKeys(keys []string, fileLabel string, language Language) error {
	define := language.ident("defineDeepAgent", "define_deep_agent")
	for _, key := range keys {
		var hint string
		switch key {
		case "backend":
			hint = "Configure the sandbox in sandbox/."
		case "store":
			hint = "MDA provides the store automatically."
		case "checkpointer":
			hint = "MDA provides the checkpointer automatically."
		case "instructions":
			hint = "Use a factory entrypoint to select instructions per run; static agents use instructions.md."
		case "mcp":
			hint = language.ident(
				"Use a factory entrypoint to select MCP servers per run; static agents use tools/mcp.ts.",
				"Use a factory entrypoint to select MCP servers per run; static agents use tools/mcp.py.",
			)
		case "memory":
			hint = language.ident(
				"Use a factory entrypoint to select memory per run; static agents use memory.ts.",
				"Use a factory entrypoint to select memory per run; static agents use memory.py.",
			)
		case "sandbox":
			hint = language.ident(
				"Use a factory entrypoint to select a sandbox per run; static agents use sandbox/index.ts.",
				"Use a factory entrypoint to select a sandbox per run; static agents use sandbox/__init__.py.",
			)
		case "systemPrompt", "system_prompt":
			hint = "Use a factory entrypoint with `instructions` for per-run prompts; static agents use instructions.md."
		case "state_schema":
			hint = "Custom state schemas are not supported in Python."
		default:
			continue
		}
		return projectError("%s: Remove `%s` from %s(...). %s", fileLabel, key, define, hint)
	}
	return nil
}

func resolveAssistantID(value agentNameValue, fileLabel string, language Language) (string, error) {
	define := language.ident("defineDeepAgent", "define_deep_agent")
	example := language.stringArgument("name", "research-assistant")
	switch value.kind {
	case agentNameStatic:
		name, err := NormalizeName(value.value)
		if err != nil {
			return "", fmt.Errorf("invalid agent `name` in %s: %w", fileLabel, err)
		}
		if err := ValidateAssistantID(name, fileLabel); err != nil {
			return "", err
		}
		return name, nil
	case agentNameDynamic:
		return "", projectError(
			"agent `name` in %s must be a static string literal (e.g. %s). Dynamic values cannot be used as the LangGraph assistant id.",
			fileLabel, example,
		)
	default:
		return "", projectError(
			"agent `name` is required in %s. Add a static string (e.g. %s) to %s(...); MDA uses it as the LangGraph assistant id and the default LangSmith Agent Server name.",
			fileLabel, example, define,
		)
	}
}

// IsValidAssistantID reports whether name is a valid assistant / graph id (and
// scaffold agent name).
func IsValidAssistantID(name string) bool {
	return ValidateAssistantID(name, "agent") == nil
}

// ValidateAssistantID validates a candidate assistant / graph id.
func ValidateAssistantID(name, fileLabel string) error {
	if name == "" {
		return fmt.Errorf("agent `name` in %s must be a non-empty string", fileLabel)
	}
	if !isASCIILetter(name[0]) {
		return fmt.Errorf("agent `name` in %s must start with an ASCII letter (got %s)", fileLabel, rustDebug(name))
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if !isASCIILetter(c) && !(c >= '0' && c <= '9') && c != '_' && c != '-' {
			return fmt.Errorf("agent `name` in %s must match [a-zA-Z][a-zA-Z0-9_-]* (got %s)", fileLabel, rustDebug(name))
		}
	}
	return nil
}

// defineDeepAgentUnsupportedKeys are config keys MDA owns in a static agent.
var defineDeepAgentUnsupportedKeys = []string{
	"backend", "store", "checkpointer", "instructions", "mcp", "memory", "sandbox", "systemPrompt",
}

func extractAgentConfigTypeScript(source, fileName string) (agentConfigFields, error) {
	file, err := parseTypeScript(source, fileName)
	if err != nil {
		return agentConfigFields{}, err
	}
	body := file.statements()
	bindings := collectStringBindings(body)

	if factory, ok := typescriptFactoryReturn(body); ok {
		// The factory's own declarations shadow the module's, as in Python.
		strs := bindings
		for name, value := range collectStringBindings(factory.statements) {
			strs[name] = value
		}
		var config tsNode
		name := dynamicName
		if factory.returned.ok() {
			config, _ = factoryDefinitionConfig(factory.returned)
			name = factoryDefinitionName(factory.returned)
		}
		asyncSubagents, unreadable := typescriptSubagentFields(config, [][]tsNode{body, factory.statements}, strs)
		return agentConfigFields{
			Name:                name,
			IsFactory:           true,
			AsyncSubagents:      asyncSubagents,
			UnreadableSubagents: unreadable,
		}, nil
	}

	// Model historically accepts any call on `agent`; name/memory require
	// `defineDeepAgent`. Share one walk and specialize per field.
	call, ok := findAgentCall(body)
	if !ok {
		return agentConfigFields{Name: absentName}, nil
	}

	config, hasConfig := firstObjectArgument(call)
	var model *string
	if hasConfig {
		model = objectModelProperty(config, bindings)
	}
	if !isDefineDeepAgentCallee(call) {
		return agentConfigFields{Name: absentName, Model: model}, nil
	}

	fields := agentConfigFields{Name: absentName, Model: model}
	if !hasConfig {
		return fields, nil
	}
	fields.AsyncSubagents, fields.UnreadableSubagents = typescriptSubagentFields(config, [][]tsNode{body}, bindings)
	fields.Name = objectNameProperty(config, bindings)
	_, fields.DeclaresDisableMemory = findProperty(config, "disableMemory")
	for _, key := range defineDeepAgentUnsupportedKeys {
		if _, found := findProperty(config, key); found {
			fields.UnsupportedKeys = append(fields.UnsupportedKeys, key)
		}
	}
	return fields, nil
}

// collectLiteralBindings is the `const`/`let`/`var` bindings in body to an
// object or array literal, by name.
func collectLiteralBindings(body []tsNode, into map[string]tsNode) {
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == "" || !declarator.init.ok() {
				continue
			}
			if unwrapTypeExpression(declarator.init).is("object", "array") {
				into[declarator.name] = declarator.init
			}
		}
	}
}

// unwrapTypeExpression reads `x as T`, `x satisfies T`, `(x)` and `x!` as `x`.
func unwrapTypeExpression(expression tsNode) tsNode {
	for expression.is("as_expression", "satisfies_expression", "non_null_expression", "parenthesized_expression") {
		inner := expression.firstNamed()
		if !inner.ok() {
			break
		}
		expression = inner
	}
	return expression
}

// typescriptSubagentFields is the async subagent names and unreadable entry
// count of a `defineDeepAgent` config. scopes run outermost first; a later
// scope's literals shadow an earlier one's.
func typescriptSubagentFields(config tsNode, scopes [][]tsNode, strs map[string]string) ([]agentNameValue, int) {
	if !config.ok() {
		return nil, 0
	}
	objects := map[string]tsNode{}
	for _, scope := range scopes {
		collectLiteralBindings(scope, objects)
	}
	return typescriptAsyncSubagents(config, objects, strs)
}

// typescriptAsyncSubagents is the async subagent names in a `defineDeepAgent`
// config, and how many subagent entries MDA can't read (the runtime rejects
// any of those that is async).
func typescriptAsyncSubagents(config tsNode, objects map[string]tsNode, strs map[string]string) ([]agentNameValue, int) {
	property, found := findProperty(config, "subagents")
	if !found {
		return nil, 0
	}
	if property.kind != tsPropertyValue {
		return nil, 1
	}
	var seen []string
	entries, readable := subagentEntries(property.value, objects, &seen)
	if !readable {
		return nil, 1
	}
	var names []agentNameValue
	unreadable := 0
	for _, entry := range entries {
		if !entry.ok() {
			unreadable++
			continue
		}
		if name, async := asyncSubagentName(entry, strs); async {
			names = append(names, name)
		}
	}
	return names, unreadable
}

// subagentEntries is the object literals a subagent list holds, with
// `...spread`s expanded; a zero node for an entry MDA can't read, or false
// overall when the list itself can't be read.
func subagentEntries(value tsNode, objects map[string]tsNode, seen *[]string) ([]tsNode, bool) {
	value = unwrapTypeExpression(value)
	if value.is("identifier") {
		// Keep the name marked while its spreads are walked, so a cycle ends.
		name := value.text()
		if slices.Contains(*seen, name) {
			return nil, false
		}
		bound, ok := objects[name]
		if !ok {
			return nil, false
		}
		*seen = append(*seen, name)
		entries, readable := subagentEntries(bound, objects, seen)
		*seen = (*seen)[:len(*seen)-1]
		return entries, readable
	}
	if !value.is("array") {
		return nil, false
	}
	entries := []tsNode{}
	for _, element := range value.named() {
		if element.is("spread_element") {
			if spread, readable := subagentEntries(element.firstNamed(), objects, seen); readable {
				entries = append(entries, spread...)
			} else {
				entries = append(entries, tsNode{})
			}
			continue
		}
		resolved, ok := resolveLiteral(element, objects, seen)
		if ok && resolved.is("object") {
			entries = append(entries, resolved)
		} else {
			entries = append(entries, tsNode{})
		}
	}
	return entries, true
}

// resolveLiteral is the literal an expression is, or the one a module-level
// binding names.
func resolveLiteral(value tsNode, objects map[string]tsNode, seen *[]string) (tsNode, bool) {
	value = unwrapTypeExpression(value)
	if !value.is("identifier") {
		return value, true
	}
	name := value.text()
	if slices.Contains(*seen, name) {
		return tsNode{}, false
	}
	bound, ok := objects[name]
	if !ok {
		return tsNode{}, false
	}
	*seen = append(*seen, name)
	resolved, ok := resolveLiteral(bound, objects, seen)
	*seen = (*seen)[:len(*seen)-1]
	return resolved, ok
}

// asyncSubagentName is an async subagent's name: false when the spec isn't
// async, dynamic when MDA can't read `name` or `async`. The last literal key
// wins, as at runtime, and a `...spread` after it could replace it.
func asyncSubagentName(spec tsNode, strs map[string]string) (agentNameValue, bool) {
	properties := objectProperties(spec)
	flagAt, flagProperty, found := lastProperty(properties, "async")
	if !found {
		return agentNameValue{}, false
	}
	flagKnown, flag := false, false
	if flagProperty.kind == tsPropertyValue {
		switch value := unwrapTypeExpression(flagProperty.value); {
		case value.is("true"):
			flagKnown, flag = true, true
		case value.is("false"):
			flagKnown, flag = true, false
		}
	}
	if flagKnown && !flag {
		return agentNameValue{}, false
	}
	nameAt, nameProperty, hasName := lastProperty(properties, "name")
	first := flagAt
	if hasName && nameAt < first {
		first = nameAt
	}
	spreadAfter := false
	for index, property := range properties {
		if index > first && property.kind == tsPropertySpread {
			spreadAfter = true
		}
	}
	name, nameKnown := "", false
	if hasName && nameProperty.kind == tsPropertyValue {
		value := unwrapTypeExpression(nameProperty.value)
		if value.is("identifier", "shorthand_property_identifier") {
			name, nameKnown = strs[value.text()]
		} else {
			name, nameKnown = staticStringExpression(value)
		}
	}
	if nameKnown && flagKnown && flag && !spreadAfter {
		return staticName(name), true
	}
	return dynamicName, true
}

// lastProperty is the index and member of the last literal key in an object
// literal, which wins at runtime.
func lastProperty(properties []tsProperty, key string) (int, tsProperty, bool) {
	for index := len(properties) - 1; index >= 0; index-- {
		if properties[index].hasKey && properties[index].key == key {
			return index, properties[index], true
		}
	}
	return 0, tsProperty{}, false
}

// statementFunction is the function declaration a statement introduces.
func statementFunction(statement tsNode) (tsNode, bool) {
	declaration := statement
	if statement.is("export_statement") {
		declaration = statement.field("declaration")
	}
	if declaration.is("function_declaration", "generator_function_declaration") {
		return declaration, true
	}
	return tsNode{}, false
}

// factoryReturn is what the exported `agent` factory returns, and the
// statements before its return.
type factoryReturn struct {
	// returned is a zero node when the return can't be read.
	returned   tsNode
	statements []tsNode
}

// typescriptFactoryReturn is the exported `agent` factory's return, read
// without importing the module or running the factory; false if `agent` isn't
// a factory.
func typescriptFactoryReturn(body []tsNode) (factoryReturn, bool) {
	binding := "agent"
	for _, statement := range body {
		if !statement.is("export_statement") {
			continue
		}
		for _, clause := range statement.named() {
			if !clause.is("export_clause") {
				continue
			}
			for _, specifier := range clause.named() {
				if !specifier.is("export_specifier") {
					continue
				}
				local := moduleExportName(specifier.field("name"))
				exported := local
				if alias := specifier.field("alias"); alias.ok() {
					exported = moduleExportName(alias)
				}
				if exported == "agent" {
					binding = local
				}
			}
		}
	}
	// Resolve `agent = build` without evaluating authored code.
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name == binding && declarator.init.is("identifier") {
				binding = declarator.init.text()
			}
		}
	}
	for _, statement := range body {
		if function, ok := statementFunction(statement); ok {
			if name := function.field("name"); name.ok() && name.text() == binding {
				return functionBodyReturn(function.field("body")), true
			}
		}
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name != binding {
				continue
			}
			if !declarator.init.ok() {
				return factoryReturn{}, false
			}
			return factoryExpressionReturn(declarator.init)
		}
	}
	return factoryReturn{}, false
}

// factoryExpressionReturn is what an inline factory expression returns: an
// arrow or function expression, or `cachedAgent({ keyedBy }, build)`, whose
// `build` (its last argument) returns the definition. False for any other
// expression.
func factoryExpressionReturn(expression tsNode) (factoryReturn, bool) {
	switch {
	case expression.is("arrow_function"):
		body := expression.field("body")
		if body.is("statement_block") {
			return functionBodyReturn(body), true
		}
		return factoryReturn{returned: body}, true
	case expression.is("function_expression", "generator_function"):
		return functionBodyReturn(expression.field("body")), true
	case expression.is("call_expression") && isIdentifierNamed(expression.field("function"), "cachedAgent"):
		arguments := callArguments(expression)
		if len(arguments) == 0 {
			return factoryReturn{}, false
		}
		last := arguments[len(arguments)-1]
		if last.is("spread_element") {
			return factoryReturn{}, false
		}
		return factoryExpressionReturn(last)
	}
	return factoryReturn{}, false
}

func functionBodyReturn(body tsNode) factoryReturn {
	if !body.ok() {
		return factoryReturn{}
	}
	statements := body.named()
	return factoryReturn{returned: directReturnExpression(statements), statements: statements}
}

// directReturnExpression is the expression of a trailing `return` that only
// plain statements precede.
func directReturnExpression(statements []tsNode) tsNode {
	if len(statements) == 0 {
		return tsNode{}
	}
	last := statements[len(statements)-1]
	for _, statement := range statements[:len(statements)-1] {
		if !statement.is("empty_statement", "expression_statement", "lexical_declaration", "variable_declaration") {
			return tsNode{}
		}
	}
	if !last.is("return_statement") {
		return tsNode{}
	}
	return last.firstNamed()
}

func factoryDefinitionName(expression tsNode) agentNameValue {
	switch {
	case expression.is("call_expression") && isDefineDeepAgentCallee(expression):
		object, ok := firstObjectArgument(expression)
		if !ok {
			return absentName
		}
		return inlineObjectNameProperty(object)
	case expression.is("parenthesized_expression"):
		if inner := expression.firstNamed(); inner.ok() {
			return factoryDefinitionName(inner)
		}
	}
	return dynamicName
}

// factoryDefinitionConfig is the config object of a returned
// `defineDeepAgent({...})` call.
func factoryDefinitionConfig(expression tsNode) (tsNode, bool) {
	expression = unwrapTypeExpression(expression)
	if expression.is("call_expression") && isDefineDeepAgentCallee(expression) {
		return firstObjectArgument(expression)
	}
	return tsNode{}, false
}

func inlineObjectNameProperty(object tsNode) agentNameValue {
	property, found := findProperty(object, "name")
	if !found {
		return absentName
	}
	if property.kind == tsPropertyValue && property.value.is("string") {
		if name, ok := cookedString(property.value); ok {
			return staticName(name)
		}
	}
	return dynamicName
}

func objectNameProperty(object tsNode, bindings map[string]string) agentNameValue {
	property, found := findProperty(object, "name")
	if !found {
		return absentName
	}
	if property.kind != tsPropertyValue {
		return dynamicName
	}
	if value, ok := stringOrBinding(property.value, bindings); ok {
		return staticName(value)
	}
	return dynamicName
}

func objectModelProperty(object tsNode, bindings map[string]string) *string {
	property, found := findProperty(object, "model")
	if !found || property.kind != tsPropertyValue {
		return nil
	}
	if value, ok := stringOrBinding(property.value, bindings); ok {
		return &value
	}
	return nil
}

// stringOrBinding is a static string, or the one a string binding names.
func stringOrBinding(value tsNode, bindings map[string]string) (string, bool) {
	if value.is("identifier", "shorthand_property_identifier") {
		bound, ok := bindings[value.text()]
		return bound, ok
	}
	return staticStringExpression(value)
}

func extractAgentConfigPython(source, fileLabel string) (agentConfigFields, error) {
	output, found, err := runPythonExtractor(pythonScriptAgent, source, fileLabel, "the agent config")
	if err != nil {
		return agentConfigFields{}, err
	}
	if !found {
		return agentConfigFields{}, projectError("agent config extractor produced no output for %s", fileLabel)
	}
	var fields agentConfigFields
	if err := json.Unmarshal([]byte(output), &fields); err != nil {
		return agentConfigFields{}, fmt.Errorf("failed to parse agent config JSON from %s: %w", fileLabel, err)
	}
	return fields, nil
}

// ExtractModelFromTypeScriptSource extracts a static `model` string from
// TypeScript source.
func ExtractModelFromTypeScriptSource(source, fileName string) (string, bool, error) {
	fields, err := extractAgentConfigTypeScript(source, fileName)
	if err != nil || fields.Model == nil {
		return "", false, err
	}
	return *fields.Model, true, nil
}
