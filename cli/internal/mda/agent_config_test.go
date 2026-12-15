package mda

// Port of the tests in crates/mda/src/agent_config.rs.

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func mustTSFields(t *testing.T, source string) agentConfigFields {
	t.Helper()
	fields, err := extractAgentConfigTypeScript(source, "agent.ts")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return fields
}

func mustPyFields(t *testing.T, source string) agentConfigFields {
	t.Helper()
	fields, err := extractAgentConfigPython(source, "agent.py")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return fields
}

func needPython(t *testing.T) {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
}

func statics(names ...string) []agentNameValue {
	out := make([]agentNameValue, 0, len(names))
	for _, name := range names {
		out = append(out, staticName(name))
	}
	return out
}

func wantNames(t *testing.T, got, want []agentNameValue) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("names = %+v, want %+v", got, want)
	}
}

func TestTypeScriptCallablePropertiesArePresentButNotStatic(t *testing.T) {
	fields := mustTSFields(t, `export const agent = defineDeepAgent({
            get name() { return 'agent'; }, name: 'not-first',
            disableMemory() {},
            subagents: [
                { name: 'one', async: true, get async() { return false; } },
                { async: true, name: 'two', name() {} },
            ],
        });`)
	if fields.Name != dynamicName {
		t.Fatalf("name = %+v", fields.Name)
	}
	if !fields.DeclaresDisableMemory {
		t.Fatal("disableMemory not reported")
	}
	wantNames(t, fields.AsyncSubagents, []agentNameValue{dynamicName, dynamicName})
}

func TestPythonNamePayloadsDeserializeIntoAgentNameValues(t *testing.T) {
	for payload, want := range map[string]agentNameValue{
		`{"kind":"STATIC","value":"x"}`: staticName("x"),
		`{"kind":"DYNAMIC"}`:            dynamicName,
		`{"kind":"ABSENT"}`:             absentName,
	} {
		var got agentNameValue
		if err := json.Unmarshal([]byte(payload), &got); err != nil || got != want {
			t.Fatalf("%s: got %+v, %v", payload, got, err)
		}
	}
	for _, payload := range []string{`{"kind":"STATIC"}`, `{"kind":"OTHER"}`} {
		var got agentNameValue
		if err := json.Unmarshal([]byte(payload), &got); err == nil {
			t.Fatalf("%s: expected an error", payload)
		}
	}
}

func TestPlainTypeScriptFactoriesHaveStaticNamesWithoutExecution(t *testing.T) {
	for _, source := range []string{
		"export function agent(runtime) { markFactoryCalled(); return defineDeepAgent({ name: 'plain' }); }",
		"export async function agent(runtime) { return defineDeepAgent({ name: 'plain' }); }",
		"export const agent = (runtime) => defineDeepAgent({ name: 'plain' });",
		"export const agent = async function(runtime) { return defineDeepAgent({ name: 'plain' }); };",
		"function build(runtime) { return defineDeepAgent({ name: 'plain' }); } export const agent = build;",
	} {
		fields := mustTSFields(t, source)
		if fields.Name != staticName("plain") || !fields.IsFactory {
			t.Fatalf("%s: %+v", source, fields)
		}
	}
}

func TestCachedTypeScriptAgentsReadTheirBuildAsTheFactory(t *testing.T) {
	for _, source := range []string{
		"export const agent = cachedAgent({ keyedBy: agentParams }, (params) => defineDeepAgent({ name: 'cached', model: params.model }));",
		"export const agent = cachedAgent({ keyedBy: agentParams }, function (params) { return defineDeepAgent({ name: 'cached' }); });",
		"export const agent = cachedAgent(\n  { keyedBy: async (runtime) => ({ model: 'm' }) },\n  (params) => {\n    const model = params.model;\n    return defineDeepAgent({ name: 'cached', model });\n  }\n);",
	} {
		fields := mustTSFields(t, source)
		if fields.Name != staticName("cached") || !fields.IsFactory {
			t.Fatalf("%s: %+v", source, fields)
		}
	}
}

func TestCachedPythonAgentsReadTheirBuildAsTheFactory(t *testing.T) {
	needPython(t)
	fields := mustPyFields(t, "@cached_agent(keyed_by=agent_params)\ndef agent(params):\n    model = params['model']\n    return define_deep_agent(name='cached', model=model)\n")
	if fields.Name != staticName("cached") || !fields.IsFactory {
		t.Fatalf("%+v", fields)
	}
}

func TestPlainPythonFactoriesHaveStaticNamesWithoutExecution(t *testing.T) {
	needPython(t)
	for _, source := range []string{
		"def agent(runtime):\n    mark_factory_called()\n    return define_deep_agent(name='plain')\n",
		"async def agent(runtime):\n    return define_deep_agent(name='plain')\n",
		"def build(runtime):\n    return define_deep_agent(name='plain')\nagent = build\n",
		"agent = lambda runtime: define_deep_agent(name='plain')\n",
	} {
		fields := mustPyFields(t, source)
		if fields.Name != staticName("plain") || !fields.IsFactory {
			t.Fatalf("%s: %+v", source, fields)
		}
	}
}

func TestManagedKeyExtractionIgnoresNestedConfigCommentsAndStrings(t *testing.T) {
	ts := mustTSFields(t, `// backend: oldBackend
            export const agent = defineDeepAgent({
                name: 'research', metadata: { memory: 'skills' },
                tools: [{ store: 'backend' }], stateSchema: schema,
            });`)
	if len(ts.UnsupportedKeys) != 0 {
		t.Fatalf("ts keys = %v", ts.UnsupportedKeys)
	}
	needPython(t)
	py := mustPyFields(t, "# backend=old_backend\nagent = define_deep_agent(name='research', metadata={'memory': 'skills'}, tools=[{'store': 'backend'}])")
	if len(py.UnsupportedKeys) != 0 {
		t.Fatalf("py keys = %v", py.UnsupportedKeys)
	}
}

func TestManagedKeyExtractionDetectsQuotedAndShorthandProperties(t *testing.T) {
	for _, source := range []string{
		"export const agent = defineDeepAgent({ name: 'research', memory });",
		"export const agent = defineDeepAgent({ name: 'research', 'memory': undefined });",
		"export const agent = defineDeepAgent({ name: 'research', ['memory']: [] });",
	} {
		fields := mustTSFields(t, source)
		if !reflect.DeepEqual(fields.UnsupportedKeys, []string{"memory"}) {
			t.Fatalf("%s: %v", source, fields.UnsupportedKeys)
		}
	}
}

func TestTypeScriptFactoryEntries(t *testing.T) {
	t.Run("without a direct definition has a dynamic name", func(t *testing.T) {
		fields := mustTSFields(t, "export const agent = () => {\n  throw new Error('factory must not run during build');\n};\n")
		want := agentConfigFields{Name: dynamicName, IsFactory: true}
		if !reflect.DeepEqual(fields, want) {
			t.Fatalf("%+v", fields)
		}
	})
	t.Run("reads a static name from a concise factory", func(t *testing.T) {
		fields := mustTSFields(t, "export const agent = (_ctx) =>\n  defineDeepAgent({ name: 'Support_Assistant', model: selectModel(_ctx) })\n;\n")
		if fields.Name != staticName("Support_Assistant") || !fields.IsFactory || fields.Model != nil {
			t.Fatalf("%+v", fields)
		}
	})
	t.Run("reads a static name from a direct return", func(t *testing.T) {
		fields := mustTSFields(t, "export const agent = (_ctx) => {\n  const model = selectModel(_ctx);\n  return defineDeepAgent({ name: 'support', model });\n};\n")
		if fields.Name != staticName("support") {
			t.Fatalf("%+v", fields)
		}
	})
	for name, source := range map[string]string{
		"rejects a module name binding":        "const NAME = 'support';\nexport const agent = () => defineDeepAgent({ name: NAME });\n",
		"rejects a local name binding":         "export const agent = () => {\n  const NAME = 'support';\n  return defineDeepAgent({ name: NAME });\n};\n",
		"rejects a computed name":              "export const agent = (ctx) => defineDeepAgent({ name: ctx.name });",
		"rejects control flow around the name": "export const agent = (ctx) => {\n  if (ctx.internal) return defineDeepAgent({ name: 'internal' });\n  return defineDeepAgent({ name: 'external' });\n};\n",
	} {
		t.Run(name, func(t *testing.T) {
			if fields := mustTSFields(t, source); fields.Name != dynamicName {
				t.Fatalf("%+v", fields)
			}
		})
	}
}

func TestTypeScriptStaticEntryKeepsAuthoredNameAndModel(t *testing.T) {
	fields := mustTSFields(t, "export const agent = defineDeepAgent({ name: 'support', model: 'openai:gpt-5' });")
	if fields.Name != staticName("support") || fields.Model == nil || *fields.Model != "openai:gpt-5" || fields.IsFactory {
		t.Fatalf("%+v", fields)
	}
}

func TestPythonFactoryEntries(t *testing.T) {
	needPython(t)
	for _, tc := range []struct {
		label, source string
		want          agentNameValue
	}{
		{"recognizes an exported alias", "async def build_agent(ctx):\n    mark_factory_called()\n    return define_deep_agent(name='support')\n\nagent = build_agent\n", staticName("support")},
		{"requires a direct definition", "def agent(ctx):\n    return ctx\n", dynamicName},
		{"reads a static name from a direct return", "def build_agent(ctx):\n    model = select_model(ctx)\n    return define_deep_agent(name='Support_Assistant', model=model)\n\nagent = build_agent\n", staticName("Support_Assistant")},
		{"rejects a computed name", "def build_agent(ctx):\n    return define_deep_agent(name=ctx['name'])\n\nagent = build_agent\n", dynamicName},
		{"rejects control flow around the name", "def build_agent(ctx):\n    if ctx['internal']:\n        return define_deep_agent(name='internal')\n    return define_deep_agent(name='external')\n\nagent = build_agent\n", dynamicName},
	} {
		t.Run(tc.label, func(t *testing.T) {
			fields := mustPyFields(t, tc.source)
			if fields.Name != tc.want || !fields.IsFactory {
				t.Fatalf("%+v", fields)
			}
		})
	}
	if fields := mustPyFields(t, "async def build_agent(ctx):\n    return define_deep_agent(name='support')\n\nagent = build_agent\n"); fields.Model != nil {
		t.Fatalf("model = %v", *fields.Model)
	}
}

func tsAsyncSubagents(t *testing.T, source string) ([]agentNameValue, int) {
	t.Helper()
	fields := mustTSFields(t, source)
	return fields.AsyncSubagents, fields.UnreadableSubagents
}

func TestTypeScriptAsyncSubagents(t *testing.T) {
	t.Run("inline and bound objects", func(t *testing.T) {
		names, unreadable := tsAsyncSubagents(t, "const writerName = 'writer';\n"+
			"const writer = { name: writerName, description: 'd', async: true };\n"+
			"const team = [writer, { name: 'editor', description: 'd', async: true }];\n"+
			"export const agent = defineDeepAgent({\n"+
			"  name: 'lead',\n"+
			"  subagents: [\n"+
			"    { name: 'researcher', description: 'd', async: true } satisfies ManagedAsyncSubAgent,\n"+
			"    { name: 'helper', description: 'd' },\n"+
			"    { name: 'sync', description: 'd', async: false },\n"+
			"    ...team,\n"+
			"  ],\n"+
			"});\n")
		wantNames(t, names, statics("researcher", "writer", "editor"))
		if unreadable != 0 {
			t.Fatalf("unreadable = %d", unreadable)
		}
	})
	t.Run("from a factory", func(t *testing.T) {
		names, _ := tsAsyncSubagents(t, "export async function agent() {\n"+
			"  return defineDeepAgent({ name: 'lead', subagents: [{ name: 'r', description: 'd', async: true }] });\n"+
			"}\n")
		wantNames(t, names, statics("r"))
	})
	t.Run("from a factory's own bindings", func(t *testing.T) {
		names, unreadable := tsAsyncSubagents(t, "const name = 'shadowed';\n"+
			"export const agent = async () => {\n"+
			"  const name = 'r';\n"+
			"  const researcher = { name, description: 'd', async: true };\n"+
			"  return defineDeepAgent({ name: 'lead', subagents: [researcher] });\n"+
			"};\n")
		wantNames(t, names, statics("r"))
		if unreadable != 0 {
			t.Fatalf("unreadable = %d", unreadable)
		}
	})
	t.Run("unreadable ones are dynamic or counted", func(t *testing.T) {
		names, unreadable := tsAsyncSubagents(t, "const name = makeName();\n"+
			"export const agent = defineDeepAgent({\n"+
			"  name: 'lead',\n"+
			"  subagents: [\n"+
			"    { name, description: 'd', async: true },\n"+
			"    { name: 'r', async: true, ...overrides },\n"+
			"    { ...defaults, name: 'kept', async: true },\n"+
			"    { name: 'flag', async: isAsync },\n"+
			"    makeSubagent(),\n"+
			"    ...helpers(),\n"+
			"  ],\n"+
			"});\n")
		wantNames(t, names, []agentNameValue{dynamicName, dynamicName, staticName("kept"), dynamicName})
		if unreadable != 2 {
			t.Fatalf("unreadable = %d", unreadable)
		}
	})
	t.Run("spread cycles are unreadable", func(t *testing.T) {
		names, unreadable := tsAsyncSubagents(t, "const a = [...b];\nconst b = [...a];\n"+
			"export const agent = defineDeepAgent({ name: 'lead', subagents: a });\n")
		if len(names) != 0 || unreadable != 1 {
			t.Fatalf("names = %+v, unreadable = %d", names, unreadable)
		}
	})
	t.Run("an unreadable list counts as one", func(t *testing.T) {
		names, unreadable := tsAsyncSubagents(t, "export const agent = defineDeepAgent({ name: 'lead', subagents: buildSubagents() });\n")
		if len(names) != 0 || unreadable != 1 {
			t.Fatalf("names = %+v, unreadable = %d", names, unreadable)
		}
	})
}

func TestTypeScriptAsyncSubagentNamesNeedLiteralsAfterAnySpread(t *testing.T) {
	_, err := resolveAsyncSubagents([]agentNameValue{dynamicName}, "lead", "agent.ts", TypeScript)
	if err == nil || !strings.Contains(err.Error(), "`async: true`") || !strings.Contains(err.Error(), "`...spread`") {
		t.Fatalf("err = %v", err)
	}
}

func TestPythonAsyncSubagents(t *testing.T) {
	needPython(t)
	names := func(source string) []agentNameValue { return mustPyFields(t, source).AsyncSubagents }
	t.Run("inline and bound dicts", func(t *testing.T) {
		wantNames(t, names("writer = {'name': 'writer', 'description': 'd', 'async': True}\n"+
			"agent = define_deep_agent(name='lead', subagents=[\n"+
			"    {'name': 'researcher', 'description': 'd', 'async': True},\n"+
			"    writer,\n"+
			"    {'name': 'helper', 'description': 'd'},\n"+
			"    {'name': 'off', 'description': 'd', 'async': False},\n"+
			"    make_subagent(),\n"+
			"])\n"), statics("researcher", "writer"))
	})
	t.Run("annotated and list bindings", func(t *testing.T) {
		wantNames(t, names("researcher: ManagedAsyncSubAgent = {'name': 'researcher', 'description': 'd', 'async': True}\n"+
			"SUBAGENTS = [researcher]\n"+
			"agent = define_deep_agent(name='lead', subagents=SUBAGENTS)\n"), statics("researcher"))
	})
	t.Run("type calls and None are not unreadable", func(t *testing.T) {
		for _, source := range []string{
			"helper = SubAgent(name='h', description='d', system_prompt='p')\n" +
				"agent = define_deep_agent(name='lead', subagents=[\n" +
				"    helper,\n" +
				"    SubAgent(name='s', description='d', system_prompt='p'),\n" +
				"    deepagents.CompiledSubAgent(name='c', description='d', runnable=graph),\n" +
				"])\n",
			"agent = define_deep_agent(name='lead', subagents=None)\n",
		} {
			fields := mustPyFields(t, source)
			if fields.UnreadableSubagents != 0 || len(fields.AsyncSubagents) != 0 {
				t.Fatalf("%s: %+v", source, fields)
			}
		}
	})
	t.Run("spreads without async entries are read", func(t *testing.T) {
		readWith := func(spread, built string) ([]agentNameValue, int) {
			source := fmt.Sprintf("def agent(ctx):\n"+
				"    %s\n"+
				"    built = [%s for s in specs]\n"+
				"    worker = {'name': 'worker', 'description': 'd', 'async': True}\n"+
				"    return define_deep_agent(name='lead', subagents=[*sync, *built, worker])\n", spread, built)
			fields := mustPyFields(t, source)
			return fields.AsyncSubagents, fields.UnreadableSubagents
		}
		read := func(spread string) ([]agentNameValue, int) {
			return readWith(spread, "{'name': s.name, 'description': 'd'}")
		}
		for _, tc := range []struct {
			spread     string
			unreadable int
		}{
			{"sync: list[SubAgent] = build()", 0},
			{"sync: list[dict] = build()", 1},
			{"sync = build()", 1},
		} {
			got, unreadable := read(tc.spread)
			wantNames(t, got, statics("worker"))
			if unreadable != tc.unreadable {
				t.Fatalf("%s: unreadable = %d", tc.spread, unreadable)
			}
		}
		// Each `**s` could copy `"async": True` in.
		got, unreadable := readWith("sync: list[SubAgent] = build()", "{**s, 'description': 'd'}")
		wantNames(t, got, statics("worker"))
		if unreadable != 1 {
			t.Fatalf("unreadable = %d", unreadable)
		}
	})
	t.Run("literal keys after a spread", func(t *testing.T) {
		// A spread after the literal keys could replace them at runtime. A sync
		// subagent (`"async": False`) is skipped, like one with no `async` key.
		wantNames(t, names("agent = define_deep_agent(name='lead', subagents=[\n"+
			"    {**worker('low'), 'name': 'low', 'async': True},\n"+
			"    {'name': 'max', 'async': True, **worker('max')},\n"+
			"    {'name': 'mid', **worker('mid'), 'async': True},\n"+
			"    {'name': 'off', 'async': False, **worker('off')},\n"+
			"])\n"), []agentNameValue{staticName("low"), dynamicName, dynamicName})
	})
	t.Run("from factories", func(t *testing.T) {
		wantNames(t, names("def agent(ctx):\n"+
			"    researcher = {'name': 'researcher', 'description': 'd', 'async': True}\n"+
			"    return define_deep_agent(name='lead', subagents=[researcher])\n"), statics("researcher"))
	})
	t.Run("computed fields are dynamic", func(t *testing.T) {
		wantNames(t, names("agent = define_deep_agent(name='lead', subagents=[\n"+
			"    {'name': NAME, 'async': True},\n"+
			"    {'name': 'researcher', 'async': ENABLED},\n"+
			"])\n"), []agentNameValue{dynamicName, dynamicName})
	})
}

func TestAsyncSubagentsResolveToGraphsUnderTheAssistant(t *testing.T) {
	graphs, err := resolveAsyncSubagents(statics("Deep Researcher"), "lead", "agent.py", Python)
	want := []AsyncSubagentGraph{{Name: "Deep Researcher", GraphID: "lead--deep-researcher", Export: "agent__deep_researcher"}}
	if err != nil || !reflect.DeepEqual(graphs, want) {
		t.Fatalf("graphs = %+v, err = %v", graphs, err)
	}
}

func TestServedAsyncSubagents(t *testing.T) {
	config := func(graphs []AsyncSubagentGraph) AgentStaticConfig {
		return AgentStaticConfig{AssistantID: "lead", AsyncSubagents: graphs}
	}
	want := []AsyncSubagentGraph{{Name: "general-purpose", GraphID: "lead--general-purpose", Export: "agent__general_purpose"}}
	if got := config(nil).ServedAsyncSubagents(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v", got)
	}
	for _, name := range []string{"general-purpose", "General Purpose"} {
		declared, err := resolveAsyncSubagents(statics(name), "lead", "agent.py", Python)
		if err != nil {
			t.Fatal(err)
		}
		if got := config(declared).ServedAsyncSubagents(); !reflect.DeepEqual(got, declared) {
			t.Fatalf("%s: got %+v", name, got)
		}
	}
}

func TestAsyncSubagentsRejectDynamicAndDuplicateNames(t *testing.T) {
	_, err := resolveAsyncSubagents([]agentNameValue{dynamicName}, "lead", "agent.py", Python)
	if err == nil || !strings.Contains(err.Error(), "as literals") {
		t.Fatalf("err = %v", err)
	}
	_, err = resolveAsyncSubagents(statics("researcher", "Researcher"), "lead", "agent.py", Python)
	if err == nil || !strings.Contains(err.Error(), "names are compared after normalization") {
		t.Fatalf("err = %v", err)
	}
}

func TestTypeScriptDisableMemory(t *testing.T) {
	for label, tc := range map[string]struct {
		source string
		want   bool
	}{
		// Presence is what matters: `false` used to mean "memory on", so both
		// spellings have to reach the migration error.
		"true":                           {"export const agent = defineDeepAgent({ disableMemory: true });\n", true},
		"false":                          {"export const agent = defineDeepAgent({ disableMemory: false });\n", true},
		"multiline":                      {"import { defineDeepAgent } from \"managed-deepagents\";\nexport const agent = defineDeepAgent({\n  model: \"openai:gpt-5\",\n  disableMemory: true,\n});\n", true},
		"comments and unrelated objects": {"// disableMemory: true\nconst other = { disableMemory: true };\nexport const agent = defineDeepAgent({ model: \"openai:gpt-5\" });\n", false},
		// A dynamic value cannot be read, but it still has to fail the build.
		"dynamic value": {"const disabled = true;\nexport const agent = defineDeepAgent({ disableMemory: disabled });\n", true},
	} {
		t.Run(label, func(t *testing.T) {
			if got := mustTSFields(t, tc.source).DeclaresDisableMemory; got != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
	fields, err := extractAgentConfigTypeScript("export const agent = defineDeepAgent({ disableMemory: true });\n", "agent.tsx")
	if err != nil || !fields.DeclaresDisableMemory {
		t.Fatalf("tsx: %+v, %v", fields, err)
	}
	// The `agent` declarator does not survive the error, so the knob would
	// otherwise read as absent and the migration error would never fire.
	_, err = extractAgentConfigTypeScript("export const agent = defineDeepAgent({{ disableMemory: true });\n", "agent.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.ts:") {
		t.Fatalf("err = %v", err)
	}
}

func TestPythonDisableMemory(t *testing.T) {
	needPython(t)
	_, err := extractAgentConfigPython("agent = define_deep_agent(disable_memory=True\n", "agent.py")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.py:") {
		t.Fatalf("err = %v", err)
	}
	for label, tc := range map[string]struct {
		source string
		want   bool
	}{
		"true":               {"agent = define_deep_agent(disable_memory=True)\n", true},
		"false":              {"agent = define_deep_agent(disable_memory=False)\n", true},
		"multiline":          {"agent = define_deep_agent(\n    model=\"openai:gpt-5\",\n    disable_memory=True,\n)\n", true},
		"annotated":          {"agent: object = define_deep_agent(disable_memory=True)\n", true},
		"unrelated keywords": {"tool = make_tool(disable_memory=True)\nagent = define_deep_agent(model=\"openai:gpt-5\")\n", false},
		"dynamic value":      {"disabled = True\nagent = define_deep_agent(disable_memory=disabled)\n", true},
	} {
		t.Run(label, func(t *testing.T) {
			if got := mustPyFields(t, tc.source).DeclaresDisableMemory; got != tc.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}

func TestTypeScriptName(t *testing.T) {
	for label, tc := range map[string]struct {
		source string
		want   agentNameValue
	}{
		"static literal":           {"export const agent = defineDeepAgent({ name: \"research\" });\n", staticName("research")},
		"no-substitution template": {"export const agent = defineDeepAgent({ name: `research` });\n", staticName("research")},
		"module-level binding":     {"const AGENT_NAME = \"research\";\nexport const agent = defineDeepAgent({ name: AGENT_NAME });\n", staticName("research")},
		"omitted":                  {"export const agent = defineDeepAgent({ model: \"openai:gpt-5\" });\n", absentName},
		"env lookup":               {"export const agent = defineDeepAgent({ name: process.env.AGENT_NAME });\n", dynamicName},
		"interpolated template":    {"const suffix = \"bot\";\nexport const agent = defineDeepAgent({ name: `research-${suffix}` });\n", dynamicName},
		"unresolved identifier":    {"const AGENT_NAME = process.env.NAME;\nexport const agent = defineDeepAgent({ name: AGENT_NAME });\n", dynamicName},
	} {
		t.Run(label, func(t *testing.T) {
			if got := mustTSFields(t, tc.source).Name; got != tc.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
	// The name is right there in the source, but the tree does not survive the
	// error, so the caller used to demand a `name` already written.
	_, err := extractAgentConfigTypeScript("export const agent = defineDeepAgent({ name: \"research\" });\nconst x = ;\n", "agent.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.ts:2:11:") {
		t.Fatalf("err = %v", err)
	}
}

func TestPythonName(t *testing.T) {
	needPython(t)
	_, err := extractAgentConfigPython("agent = define_deep_agent(name=\"research\"\n", "agent.py")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse agent.py:") {
		t.Fatalf("err = %v", err)
	}
	for label, tc := range map[string]struct {
		source string
		want   agentNameValue
	}{
		"static literal":                      {"agent = define_deep_agent(name=\"research\")\n", staticName("research")},
		"skips an unrelated agent assignment": {"agent = helper(model=\"openai:gpt-5\")\nagent = define_deep_agent(name=\"research\")\n", staticName("research")},
		"omitted":                             {"agent = define_deep_agent(model=\"openai:gpt-5\")\n", absentName},
		"variable reference":                  {"NAME = \"research\"\nagent = define_deep_agent(name=NAME)\n", dynamicName},
		"f-string":                            {"agent = define_deep_agent(name=f\"research\")\n", dynamicName},
	} {
		t.Run(label, func(t *testing.T) {
			if got := mustPyFields(t, tc.source).Name; got != tc.want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestValidateAssistantID(t *testing.T) {
	if !IsValidAssistantID("my-agent") || IsValidAssistantID("1bad") || IsValidAssistantID("") {
		t.Fatal("IsValidAssistantID disagrees with ValidateAssistantID")
	}
	for _, id := range []string{"agent", "research-assistant", "Research_Bot1"} {
		if err := ValidateAssistantID(id, "agent.ts"); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	for _, id := range []string{"", "1agent", "research assistant", "foo/bar"} {
		if err := ValidateAssistantID(id, "agent.ts"); err == nil {
			t.Fatalf("%q: expected an error", id)
		}
	}
}
