package mda

// Port of crates/mda/src/compile/memory.rs (and the memory entry lookup in
// compile/discovery.rs): read the project's durable-memory declaration and
// decide what deploy seeds.
//
// Durable memory is opt-in and owned by one root module: a project with no
// memory.{ts,tsx,mts,cts,py} mounts nothing, whatever identity says. This is
// the single place build, deploy, `dev` and `memory upload` ask "does this
// project have memory", so they can never disagree.
//
// Extraction is AST-based and scoped to the exported `memory` binding, so
// comments and unrelated string literals cannot false-trigger a mount.
// Constructor recognition follows imports: `defineMemory as dm` /
// `define_memory as dm` and namespace imports still count as the managed
// constructor.
//
// Unlike the identity summary, an unresolvable value is a hard error rather
// than an unknown: deploy seeds the hot file from this answer, so guessing
// would either seed a tree the author did not ask for or drop the one they did.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// tsDefineMemory is the canonical TypeScript export name of the memory
// constructor.
const tsDefineMemory = "defineMemory"

// tsMemoryLayer is the TypeScript export name of the layer constructor.
const tsMemoryLayer = "memoryLayer"

// MemorySummary is the root memory declaration discovered for a project.
type MemorySummary struct {
	// Path is relative to the project root (memory.ts, memory.py, …).
	Path string
	// Scope is the statically resolved durable-memory scope.
	Scope MemoryLayers
}

// MemoryLayers is the durable-memory scope mounted by the root declaration.
type MemoryLayers struct {
	// Agent is deployment-shared memory mounted at /memories/agent/.
	Agent bool
	// Assistant is runtime-assistant-scoped memory mounted at
	// /memories/assistant/.
	Assistant bool
	// User is caller-scoped memory mounted at /memories/user/.
	User bool
}

// MemoryDecision is what memory a project has, from the one place that
// decides it. Declared is nil when there is no declaration (no durable
// memory); a declaration may still resolve to no scope.
type MemoryDecision struct {
	Declared *MemorySummary
}

// AgentEnabled reports whether deploy and dev should seed the shared agent
// layer.
func (d MemoryDecision) AgentEnabled() bool { return d.Declared != nil && d.Declared.Scope.Agent }

// AssistantEnabled reports whether runs mount memory keyed by the trusted
// runtime assistant ID.
func (d MemoryDecision) AssistantEnabled() bool {
	return d.Declared != nil && d.Declared.Scope.Assistant
}

// UserEnabled reports whether runs mount caller-scoped memory.
func (d MemoryDecision) UserEnabled() bool { return d.Declared != nil && d.Declared.Scope.User }

// memoryEntryCandidates is the candidate root `memory` modules for a language,
// in priority order. Package-dir forms (memory/index.ts, memory/__init__.py)
// are intentionally unsupported, matching the identity entry candidates.
func memoryEntryCandidates(language Language) []string {
	if language == Python {
		return []string{"memory.py"}
	}
	return []string{"memory.ts", "memory.tsx", "memory.mts", "memory.cts"}
}

// findMemoryEntry locates the root `memory` module, if the project opts into
// durable memory.
func findMemoryEntry(project *Project) (string, bool) {
	return findProjectEntry(project, memoryEntryCandidates(project.Language))
}

// ResolveMemory resolves the project's memory decision, rejecting the retired
// knobs.
//
// The legacy checks live here rather than at each call site so a project can
// never end up with two answers to "which layers does a run mount": whichever
// entry point asks gets the same error.
func ResolveMemory(project *Project) (MemoryDecision, error) {
	if err := assertNoLegacyMemoryConfig(project); err != nil {
		return MemoryDecision{}, err
	}
	rel, ok := findMemoryEntry(project)
	if !ok {
		return MemoryDecision{}, nil
	}
	path := filepath.Join(project.Root, rel)
	source, err := os.ReadFile(path)
	if err != nil {
		return MemoryDecision{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var (
		declared memoryLayersValue
		found    bool
	)
	if project.Language == Python {
		declared, found, err = extractMemoryLayersPython(string(source), rel)
	} else {
		declared, found, err = extractMemoryLayersTypeScript(string(source), rel)
	}
	if err != nil {
		return MemoryDecision{}, err
	}
	if !found {
		declare := declareMemorySnippet(project.Language)
		verb := project.Language.ident("export", "declare")
		imperative := project.Language.ident("Export", "Declare")
		return MemoryDecision{}, fmt.Errorf(
			"%s does not %s a static `memory` declaration. "+
				"%s `memory` from a `%s` call with explicit named layers. "+
				"Deploy seeds durable memory from this value, so it cannot be computed at runtime. Delete the file to "+
				"keep no memory.",
			rel, verb, imperative, declare)
	}
	scope, err := declared.mountedLayers(rel)
	if err != nil {
		return MemoryDecision{}, err
	}
	if scope.User {
		identity, err := ReadIdentitySummary(project)
		if err != nil {
			return MemoryDecision{}, err
		}
		if identity == nil {
			return MemoryDecision{}, fmt.Errorf(
				"%s enables user memory, but user memory requires identity.%s so the runtime can resolve a trusted caller ID",
				rel, project.Language.Extension())
		}
	}
	return MemoryDecision{Declared: &MemorySummary{Path: rel, Scope: scope}}, nil
}

// assertNoLegacyMemoryConfig fails when a project still configures memory the
// old way.
//
// Both knobs are refused outright instead of being read as "off":
// `disableMemory: false` and `scope.memory: "agent"` used to *enable* memory,
// so honoring either under an opt-in contract would silently invert what the
// author wrote.
func assertNoLegacyMemoryConfig(project *Project) error {
	language := project.Language
	declare := declareMemorySnippet(language)
	verb := language.ident("export", "declare")
	disables, err := AgentDeclaresDisableMemory(project)
	if err != nil {
		return err
	}
	if disables {
		return fmt.Errorf(
			"%s sets `%s`, which is no longer "+
				"supported. Durable memory is opt-in and declared in its own module: "+
				"%s `memory` from memory.%s with `%s` "+
				"to enable it, or leave that file out to keep no memory. Remove the "+
				"flag from the agent definition.",
			project.AgentFile, language.ident("disableMemory", "disable_memory"), verb, language.Extension(), declare)
	}
	identity, err := ReadIdentitySummary(project)
	if err != nil {
		return err
	}
	if identity != nil && identity.DeclaresMemory {
		return fmt.Errorf(
			"%s sets `scope.memory`, which is no longer supported. Durable "+
				"memory has its own root declaration: %s `memory` from "+
				"memory.%s with `%s`, and drop "+
				"`scope.memory` from the identity declaration.",
			identity.Path, verb, language.Extension(), declare)
	}
	return nil
}

// declareMemorySnippet is the `memory` constructor call an author of this
// language would write.
func declareMemorySnippet(language Language) string {
	return language.ident("defineMemory({ agent: memoryLayer() })", "define_memory(agent=MemoryLayer())")
}

// memoryLayersKind classifies a statically resolved `scope` value before it is
// reduced to a mount decision.
type memoryLayersKind int

const (
	// memoryLayersNone is `scope: []` / omitted.
	memoryLayersNone memoryLayersKind = iota
	// memoryLayersAgent is `scope: [{ type: "agent" }]`.
	memoryLayersAgent
	// memoryLayersAssistant is `scope: [{ type: "assistant" }]`.
	memoryLayersAssistant
	// memoryLayersUser is `scope: [{ type: "user" }]`.
	memoryLayersUser
	// memoryLayersAgentAndUser is both layers, normalized agent first.
	memoryLayersAgentAndUser
	// memoryLayersWithAssistant is a combination containing assistant memory;
	// the set is in layers.
	memoryLayersWithAssistant
	// memoryLayersDuplicate is a layer type that appeared more than once.
	memoryLayersDuplicate
	// memoryLayersShorthand is the retired string shorthand
	// (`scope: ["agent"]`, `scope: "agent"`).
	memoryLayersShorthand
	// memoryLayersReserved is a literal MDA recognizes but does not accept yet
	// (per-layer options).
	memoryLayersReserved
	// memoryLayersUnknown is a literal outside the contract entirely.
	memoryLayersUnknown
	// memoryLayersDynamic is not a literal at all (an identifier, a call, an
	// env lookup, …).
	memoryLayersDynamic
)

// memoryLayersValue is one classified value. detail is the layer name for a
// duplicate and the rendering of the offending value for the other
// non-mounting kinds.
type memoryLayersValue struct {
	kind   memoryLayersKind
	layers MemoryLayers
	detail string
}

func memoryValue(kind memoryLayersKind) memoryLayersValue { return memoryLayersValue{kind: kind} }

func memoryDetail(kind memoryLayersKind, detail string) memoryLayersValue {
	return memoryLayersValue{kind: kind, detail: detail}
}

func (v memoryLayersValue) mountedLayers(fileLabel string) (MemoryLayers, error) {
	switch v.kind {
	case memoryLayersAgent:
		return MemoryLayers{Agent: true}, nil
	case memoryLayersAssistant:
		return MemoryLayers{Assistant: true}, nil
	case memoryLayersWithAssistant:
		return v.layers, nil
	case memoryLayersUser:
		return MemoryLayers{User: true}, nil
	case memoryLayersAgentAndUser:
		return MemoryLayers{Agent: true, User: true}, nil
	case memoryLayersNone:
		return MemoryLayers{}, nil
	case memoryLayersDuplicate:
		return MemoryLayers{}, fmt.Errorf("%s declares the %s memory layer more than once", fileLabel, v.detail)
	case memoryLayersShorthand:
		return MemoryLayers{}, fmt.Errorf(
			"%s declares memory as %s. A layer names whose memory "+
				"is mounted. Use named `agent`, `assistant`, and `user` options with layer constructors.",
			fileLabel, v.detail)
	case memoryLayersReserved:
		return MemoryLayers{}, fmt.Errorf(
			"%s declares a memory layer with %s, which is not "+
				"supported yet. Per-layer mounts, access modes, and retention are "+
				"not implemented. Named layers accept only an optional `allow` callback.",
			fileLabel, v.detail)
	case memoryLayersUnknown:
		return MemoryLayers{}, fmt.Errorf(
			"%s declares an unknown memory layer: %s. Use "+
				"named `agent`, `assistant`, and `user` layers.",
			fileLabel, v.detail)
	default:
		return MemoryLayers{}, fmt.Errorf(
			"%s declares memory that is not a static literal "+
				"(%s). Deploy seeds durable memory from this value, so it has to "+
				"use explicit named layer constructors.",
			fileLabel, v.detail)
	}
}

// rustDebugString renders text the way Rust's `{:?}` renders a string, which
// is how the Rust CLI quotes offending values in these messages.
func rustDebugString(text string) string {
	var out strings.Builder
	out.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"':
			out.WriteString(`\"`)
		case '\\':
			out.WriteString(`\\`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		case 0:
			out.WriteString(`\0`)
		default:
			if strconv.IsPrint(r) {
				out.WriteRune(r)
			} else {
				fmt.Fprintf(&out, `\u{%x}`, r)
			}
		}
	}
	out.WriteByte('"')
	return out.String()
}

// layerTypeValue classifies one resolved layer type.
func layerTypeValue(layerType string, hasID bool) memoryLayersValue {
	switch layerType {
	case "agent":
		// The deployment owns the agent layer, so there is no id to assert.
		if hasID {
			return memoryDetail(memoryLayersUnknown, "an `id` on the agent layer")
		}
		return memoryValue(memoryLayersAgent)
	case "assistant":
		if hasID {
			return memoryDetail(memoryLayersUnknown, "an `id` on the assistant layer")
		}
		return memoryValue(memoryLayersAssistant)
	case "user":
		return memoryValue(memoryLayersUser)
	}
	return memoryDetail(memoryLayersUnknown, "type "+rustDebugString(layerType))
}

// reduceLayerEntries reduces a list of layer entries to the canonical mounted
// set.
func reduceLayerEntries(entries []memoryLayersValue) memoryLayersValue {
	var agent, assistant, user bool
	for _, entry := range entries {
		switch entry.kind {
		case memoryLayersAgent:
			if agent {
				return memoryDetail(memoryLayersDuplicate, "agent")
			}
			agent = true
		case memoryLayersAssistant:
			if assistant {
				return memoryDetail(memoryLayersDuplicate, "assistant")
			}
			assistant = true
		case memoryLayersUser:
			if user {
				return memoryDetail(memoryLayersDuplicate, "user")
			}
			user = true
		default:
			// A duplicate, shorthand, reserved, unknown, or dynamic entry
			// decides the whole list.
			return entry
		}
	}
	switch {
	case assistant && (agent || user):
		return memoryLayersValue{kind: memoryLayersWithAssistant, layers: MemoryLayers{Agent: agent, Assistant: true, User: user}}
	case assistant:
		return memoryValue(memoryLayersAssistant)
	case agent && user:
		return memoryValue(memoryLayersAgentAndUser)
	case agent:
		return memoryValue(memoryLayersAgent)
	case user:
		return memoryValue(memoryLayersUser)
	}
	return memoryValue(memoryLayersNone)
}

// extractMemoryLayersTypeScript reads the `memory` declaration of a
// TypeScript module. found is false when the module declares none.
func extractMemoryLayersTypeScript(source, fileName string) (value memoryLayersValue, found bool, err error) {
	parsed, err := parseTypeScript(source, fileName)
	if err != nil {
		return memoryLayersValue{}, false, err
	}
	body := parsed.statements()
	bindings := collectManagedExportBindings(body, tsDefineMemory)
	layerBindings := collectManagedExportBindings(body, tsMemoryLayer)
	for _, statement := range body {
		for _, declarator := range statementDeclarators(statement) {
			if declarator.name != "memory" || !declarator.init.is("call_expression") {
				continue
			}
			// Skip unrelated calls assigned to `memory` so a later
			// `defineMemory(...)` declarator still wins.
			if !isManagedExportCall(declarator.init, bindings, tsDefineMemory) {
				continue
			}
			return callMemoryLayers(declarator.init, layerBindings), true, nil
		}
	}
	return memoryLayersValue{}, false, nil
}

// tsMember is one member of an object literal with the key detail the memory
// extractor needs: whether the key is computed, and whether the member is a
// plain property (as opposed to a method or accessor).
type tsMember struct {
	spread bool
	// computed is true for a `[...]` key, literal or not.
	computed bool
	// name is the static name of the key, valid when hasName is set.
	name    string
	hasName bool
	// property is true for `key: value` and the shorthand `key`; value is then
	// the property value.
	property bool
	value    tsNode
}

// isStaticName mirrors oxc's `PropertyKey::is_specific_static_name`.
func (m tsMember) isStaticName(name string) bool { return m.hasName && m.name == name }

// isLiteralName mirrors oxc's `PropertyKey::is_specific_literal_name`: the
// static name of a key that is not computed.
func (m tsMember) isLiteralName(name string) bool { return !m.computed && m.isStaticName(name) }

// objectMembers is the members of an object literal in source order.
func objectMembers(object tsNode) []tsMember {
	var out []tsMember
	for _, member := range object.named() {
		switch {
		case member.is("pair"):
			key := member.field("key")
			entry := tsMember{computed: key.is("computed_property_name"), property: true, value: member.field("value")}
			entry.name, entry.hasName = staticPropertyName(key)
			out = append(out, entry)
		case member.is("shorthand_property_identifier"):
			out = append(out, tsMember{name: member.text(), hasName: true, property: true, value: member})
		case member.is("method_definition"):
			key := member.field("name")
			entry := tsMember{computed: key.is("computed_property_name")}
			entry.name, entry.hasName = staticPropertyName(key)
			out = append(out, entry)
		case member.is("spread_element"):
			out = append(out, tsMember{spread: true, value: member.firstNamed()})
		default:
			out = append(out, tsMember{})
		}
	}
	return out
}

var memoryLayerNames = []string{"agent", "assistant", "user"}

// callMemoryLayers resolves `scope` off a `defineMemory(...)` call. A
// declaration that names no layer mounts nothing, matching the runtime
// default.
func callMemoryLayers(call tsNode, layerBindings ManagedExportBindings) memoryLayersValue {
	arguments := callArguments(call)
	if len(arguments) > 1 {
		return memoryDetail(memoryLayersDynamic, "extra positional arguments")
	}
	if len(arguments) == 0 {
		// `defineMemory()`.
		return memoryValue(memoryLayersNone)
	}
	if !arguments[0].is("object") {
		// A non-object argument the runtime rejects anyway.
		return memoryDetail(memoryLayersDynamic, "a non-object argument")
	}
	members := objectMembers(arguments[0])
	if value, ok := namedMemoryLayers(members, layerBindings); ok {
		return value
	}
	return objectMemoryLayers(members)
}

// namedMemoryLayers reads named declarations without executing their
// policies. ok is false when the options name no layer, so the retired
// `scope` form is read instead.
func namedMemoryLayers(members []tsMember, bindings ManagedExportBindings) (memoryLayersValue, bool) {
	named := false
	for _, member := range members {
		if member.spread {
			continue
		}
		if member.computed {
			return memoryDetail(memoryLayersDynamic, "a computed memory option"), true
		}
	}
	for _, member := range members {
		if member.spread {
			continue
		}
		for _, name := range memoryLayerNames {
			if member.isStaticName(name) {
				named = true
			}
		}
	}
	if !named {
		return memoryLayersValue{}, false
	}
	targets := map[string]*tsMember{}
	for i := range members {
		member := &members[i]
		if member.spread {
			return memoryDetail(memoryLayersDynamic, "a spread that can set memory layers"), true
		}
		matched := false
		for _, name := range memoryLayerNames {
			if member.isStaticName(name) {
				targets[name] = member
				matched = true
				break
			}
		}
		if !matched {
			return memoryDetail(memoryLayersUnknown,
				"named layers only accept agent, assistant, and user; do not mix them with scope"), true
		}
	}
	var entries []memoryLayersValue
	for _, name := range memoryLayerNames {
		member, ok := targets[name]
		if !ok {
			continue
		}
		mustUseLayer := memoryDetail(memoryLayersDynamic, name+" must use memoryLayer(...)")
		if !member.property || !member.value.is("call_expression") {
			return mustUseLayer, true
		}
		call := member.value
		arguments := callArguments(call)
		if !isManagedExportCall(call, bindings, tsMemoryLayer) || len(arguments) > 1 {
			return mustUseLayer, true
		}
		if len(arguments) == 1 {
			if !arguments[0].is("object") {
				return memoryDetail(memoryLayersDynamic, "memoryLayer options must be an object literal"), true
			}
			for _, option := range objectMembers(arguments[0]) {
				if option.spread {
					return memoryDetail(memoryLayersDynamic, "a spread inside memoryLayer"), true
				}
				if !option.isLiteralName("allow") {
					return memoryDetail(memoryLayersUnknown, "memoryLayer only accepts allow"), true
				}
			}
		}
		entries = append(entries, layerTypeValue(name, false))
	}
	return reduceLayerEntries(entries), true
}

// objectMemoryLayers resolves `scope` off the options object, refusing what a
// spread could change.
//
// JavaScript evaluates properties in order and the last write wins, so reading
// the first `scope` key is not enough to know what the runtime receives. A
// spread *before* an explicit `scope` cannot change it, so `{ ...opts, scope:
// [...] }` still resolves. A spread after it, or a spread with no literal
// `scope` at all, can hand the runtime a value the build cannot see, so those
// shapes fail instead of being guessed at.
func objectMemoryLayers(members []tsMember) memoryLayersValue {
	const (
		writerAbsent = iota
		writerLiteral
		writerScope
		writerSpread
	)
	writer := writerAbsent
	var literal tsMember
	for _, member := range members {
		switch {
		case member.spread:
			writer = writerSpread
		case member.isStaticName("scope"):
			writer, literal = writerLiteral, member
		case member.isStaticName("layers"):
			// Named so the retired shorthand reports the new shape rather than
			// reading as "no memory declared".
			writer = writerScope
		}
	}
	switch writer {
	case writerAbsent:
		return memoryValue(memoryLayersNone)
	case writerScope:
		return memoryDetail(memoryLayersShorthand, "`scope`")
	case writerSpread:
		return memoryDetail(memoryLayersDynamic, "a spread that can set or override `scope`")
	}
	// Methods and accessors have no literal value.
	if !literal.property {
		return memoryDetail(memoryLayersDynamic, "a computed value")
	}
	scope := literal.value
	if scope.is("object") {
		return layerEntryValue(scope)
	}
	if !scope.is("array") {
		if text, ok := staticStringExpression(scope); ok {
			return memoryDetail(memoryLayersShorthand, rustDebugString(text))
		}
		return memoryDetail(memoryLayersDynamic, "a computed value")
	}
	var entries []memoryLayersValue
	for _, element := range scope.named() {
		if element.is("object") {
			entries = append(entries, layerEntryValue(element))
			continue
		}
		if text, ok := staticStringExpression(element); ok {
			entries = append(entries, memoryDetail(memoryLayersShorthand, rustDebugString(text)))
			continue
		}
		entries = append(entries, memoryDetail(memoryLayersDynamic, "a dynamic list entry"))
	}
	return reduceLayerEntries(entries)
}

// layerEntryValue resolves one layer object (`{ type: "user", id: "..." }`).
//
// `type` and `id` must be static. The runtime validates and calls a user
// layer's optional `allow` callback; extraction does not evaluate or serialize
// it.
func layerEntryValue(object tsNode) memoryLayersValue {
	layerType, hasType, hasID := "", false, false
	for _, member := range objectMembers(object) {
		if member.spread {
			return memoryDetail(memoryLayersDynamic, "a spread inside a layer")
		}
		staticValue := func() (string, bool) {
			if !member.property {
				return "", false
			}
			return staticStringExpression(member.value)
		}
		switch {
		case member.isStaticName("type"):
			text, ok := staticValue()
			if !ok {
				return memoryDetail(memoryLayersDynamic, "a computed layer `type`")
			}
			layerType, hasType = text, true
		case member.isStaticName("id"):
			hasID = true
			if _, ok := staticValue(); !ok {
				return memoryDetail(memoryLayersDynamic, "a computed layer `id`")
			}
		case !member.isStaticName("allow"):
			if member.hasName {
				return memoryDetail(memoryLayersReserved, "the key `"+member.name+"`")
			}
			return memoryDetail(memoryLayersReserved, "a computed key")
		}
	}
	if !hasType {
		return memoryDetail(memoryLayersUnknown, "a layer with no `type`")
	}
	return layerTypeValue(layerType, hasID)
}

// pythonMemoryLayers is the JSON the memory layers script prints.
type pythonMemoryLayers struct {
	// Kind is the mounted layer set or an error classification.
	Kind string `json:"kind"`
	// Detail renders the offending value, for the non-mounting cases.
	Detail *string `json:"detail"`
}

// extractMemoryLayersPython reads the `memory` declaration of a Python module
// via python3 + ast. found is false when the module declares none.
func extractMemoryLayersPython(source, fileLabel string) (value memoryLayersValue, found bool, err error) {
	output, ok, err := runPythonExtractor(pythonScriptMemoryLayers, source, fileLabel, "the memory declaration")
	if err != nil {
		return memoryLayersValue{}, false, err
	}
	if !ok {
		return memoryLayersValue{}, false, fmt.Errorf("memory layers extractor produced no output for %s", fileLabel)
	}
	var extracted pythonMemoryLayers
	if err := json.Unmarshal([]byte(output), &extracted); err != nil {
		return memoryLayersValue{}, false, fmt.Errorf("failed to parse memory scope JSON from %s: %w", fileLabel, err)
	}
	detail := "a computed value"
	if extracted.Detail != nil {
		detail = *extracted.Detail
	}
	switch extracted.Kind {
	case "absent":
		return memoryLayersValue{}, false, nil
	case "agent":
		return memoryValue(memoryLayersAgent), true, nil
	case "assistant":
		return memoryValue(memoryLayersAssistant), true, nil
	case "user":
		return memoryValue(memoryLayersUser), true, nil
	case "agent_user":
		return memoryValue(memoryLayersAgentAndUser), true, nil
	case "agent_assistant", "assistant_user", "agent_assistant_user":
		return memoryLayersValue{kind: memoryLayersWithAssistant, layers: MemoryLayers{
			Agent:     strings.HasPrefix(extracted.Kind, "agent_"),
			Assistant: true,
			User:      strings.HasSuffix(extracted.Kind, "_user"),
		}}, true, nil
	case "none":
		return memoryValue(memoryLayersNone), true, nil
	case "duplicate_agent":
		return memoryDetail(memoryLayersDuplicate, "agent"), true, nil
	case "duplicate_assistant":
		return memoryDetail(memoryLayersDuplicate, "assistant"), true, nil
	case "duplicate_user":
		return memoryDetail(memoryLayersDuplicate, "user"), true, nil
	case "shorthand":
		return memoryDetail(memoryLayersShorthand, detail), true, nil
	case "reserved":
		return memoryDetail(memoryLayersReserved, detail), true, nil
	case "unknown":
		return memoryDetail(memoryLayersUnknown, detail), true, nil
	case "dynamic":
		return memoryDetail(memoryLayersDynamic, detail), true, nil
	}
	return memoryLayersValue{}, false, fmt.Errorf("unexpected memory scope kind from %s: %s", fileLabel, rustDebugString(extracted.Kind))
}
