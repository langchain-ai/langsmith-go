package mda

// Port of the tests in crates/mda/src/compile/memory.rs. The scaffold test
// stays with the Rust crate until `init` is ported.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tsLayers and pyLayers read fixtures that are expected to parse; ok is false
// when the module declares no memory.
func tsLayers(t *testing.T, source string) (memoryLayersValue, bool) {
	t.Helper()
	value, found, err := extractMemoryLayersTypeScript(source, "memory.ts")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return value, found
}

func pyLayers(t *testing.T, source string) (memoryLayersValue, bool) {
	t.Helper()
	value, found, err := extractMemoryLayersPython(source, "memory.py")
	if err != nil {
		t.Fatalf("extract %q: %v", source, err)
	}
	return value, found
}

func wantLayers(t *testing.T, source string, got memoryLayersValue, found bool, want memoryLayersValue) {
	t.Helper()
	if !found || got != want {
		t.Errorf("%s\n got %+v (found %v)\nwant %+v", source, got, found, want)
	}
}

func wantTSLayers(t *testing.T, source string, want memoryLayersValue) {
	t.Helper()
	got, found := tsLayers(t, source)
	wantLayers(t, source, got, found, want)
}

func wantPyLayers(t *testing.T, source string, want memoryLayersValue) {
	t.Helper()
	got, found := pyLayers(t, source)
	wantLayers(t, source, got, found, want)
}

func tsMemory(options string) string {
	return "export const memory = defineMemory({ " + options + " });"
}

func pyMemory(arguments string) string { return "memory = define_memory(" + arguments + ")" }

func isUnreadable(value memoryLayersValue) bool {
	return value.kind == memoryLayersDynamic || value.kind == memoryLayersUnknown
}

func TestMemoryReadsEveryLayerCombinationInBothLanguages(t *testing.T) {
	needPython(t)
	for bits := range 8 {
		expected := MemoryLayers{Agent: bits&1 != 0, Assistant: bits&2 != 0, User: bits&4 != 0}
		var names []string
		for _, layer := range []struct {
			name    string
			enabled bool
		}{{"agent", expected.Agent}, {"assistant", expected.Assistant}, {"user", expected.User}} {
			if layer.enabled {
				names = append(names, layer.name)
			}
		}
		var tsNamed, pyNamed, scope []string
		for i, name := range names {
			tsNamed = append(tsNamed, name+": memoryLayer({ allow: policy })")
			pyNamed = append(pyNamed, name+"=MemoryLayer(allow=policy)")
			reversed := names[len(names)-1-i]
			scope = append(scope, fmt.Sprintf("{'type': '%s', 'allow': policy}", reversed))
		}
		scopeList := strings.Join(scope, ", ")
		sources := []struct {
			source string
			read   func(*testing.T, string) (memoryLayersValue, bool)
		}{
			{tsMemory(strings.Join(tsNamed, ", ")), tsLayers},
			{tsMemory("scope: [" + scopeList + "]"), tsLayers},
			{pyMemory(strings.Join(pyNamed, ", ")), pyLayers},
			{pyMemory("scope=[" + scopeList + "]"), pyLayers},
		}
		for _, tc := range sources {
			value, found := tc.read(t, tc.source)
			if !found {
				t.Errorf("%s: no declaration", tc.source)
				continue
			}
			got, err := value.mountedLayers("memory")
			if err != nil || got != expected {
				t.Errorf("%s: got %+v, %v; want %+v", tc.source, got, err, expected)
			}
		}
	}
}

func TestAssistantLayerRejectsDuplicatesIDsAndKeyCallbacks(t *testing.T) {
	needPython(t)
	for _, tc := range [][2]string{
		{"scope: [{ type: 'assistant' }, { type: 'assistant' }]", "scope=[{'type': 'assistant'}, {'type': 'assistant'}]"},
		{"scope: { type: 'assistant', id: 'other' }", "scope={'type': 'assistant', 'id': 'other'}"},
		{"scope: { type: 'assistant', key: choose }", "scope={'type': 'assistant', 'key': choose}"},
		{"assistant: memoryLayer({ key: choose })", "assistant=MemoryLayer(key=choose)"},
		{"assistant: memoryLayer(), scope: []", "assistant=MemoryLayer(), scope=[]"},
		{"assistant: choose()", "assistant=choose()"},
	} {
		ts, found := tsLayers(t, tsMemory(tc[0]))
		if _, err := ts.mountedLayers("memory"); !found || err == nil {
			t.Errorf("typescript accepted %s", tc[0])
		}
		py, found := pyLayers(t, pyMemory(tc[1]))
		if _, err := py.mountedLayers("memory"); !found || err == nil {
			t.Errorf("python accepted %s", tc[1])
		}
	}
}

func TestMemoryReadsNamedLayersWithoutEvaluatingPolicies(t *testing.T) {
	needPython(t)
	for _, tc := range []struct {
		ts, py string
		want   memoryLayersKind
	}{
		{"agent: memoryLayer()", "agent=MemoryLayer()", memoryLayersAgent},
		{"user: memoryLayer({ allow: policy })", "user=MemoryLayer(allow=policy)", memoryLayersUser},
		{
			"agent: memoryLayer({ allow: () => { throw Error(); } }), user: memoryLayer()",
			"agent=MemoryLayer(allow=lambda ctx: 1 / 0), user=MemoryLayer()",
			memoryLayersAgentAndUser,
		},
	} {
		wantTSLayers(t, tsMemory(tc.ts), memoryValue(tc.want))
		wantPyLayers(t, pyMemory(tc.py), memoryValue(tc.want))
	}
}

func TestTypeScriptPreservesMemoryPropertySyntaxAndOrder(t *testing.T) {
	for _, options := range []string{
		`'agent': memoryLayer({ 'allow'() { return true; } })`,
		"agent: memoryLayer({ get allow() { return policy; } })",
		"agent: memoryLayer({ set allow(value) {} })",
		"agent() {}, agent: memoryLayer()",
		"'scope': [{ [`type`]: 'agent', ['allow']() {} }]",
		"scope() {}, scope: [{ 'type': 'agent', allow() {} }]",
		"scope: [{ type: 'agent' }], unrelated() {}",
	} {
		wantTSLayers(t, tsMemory(options), memoryValue(memoryLayersAgent))
	}

	for _, tc := range [][2]string{
		{"['agent']: memoryLayer()", "a computed memory option"},
		{"[`scope`]: []", "a computed memory option"},
		{"[kind]() {}, scope: []", "a computed memory option"},
		{"agent: memoryLayer({ ['allow']() {} })", "memoryLayer only accepts allow"},
		{"agent: memoryLayer({ [`allow`]: policy })", "memoryLayer only accepts allow"},
		{"get agent() { return memoryLayer(); }", "agent must use memoryLayer"},
		{"agent: memoryLayer(), agent() {}", "agent must use memoryLayer"},
		{"agent: memoryLayer(), unrelated() {}", "named layers only accept"},
		{"scope: [], get scope() { return []; }", "a computed value"},
		{"scope: [], layers() {}", "declares memory as"},
		{"scope: [{ type: 'agent', type() {} }]", "a computed layer `type`"},
		{"scope: [{ type: 'user', get id() { return 'user'; } }]", "a computed layer `id`"},
		{"scope: [{ type: 'agent', other() {} }]", "the key `other`"},
		{"scope: [{ type: 'agent', [key]: 1 }]", "a computed key"},
	} {
		source := tsMemory(tc[0])
		value, found := tsLayers(t, source)
		_, err := value.mountedLayers("memory.ts")
		if !found || err == nil || !strings.Contains(err.Error(), tc[1]) {
			t.Errorf("%s: %v, want %q", source, err, tc[1])
		}
	}
}

func TestMemoryReadsNamedLayerImportAliasesAndNamespaces(t *testing.T) {
	for _, source := range []string{
		"import { defineMemory as dm, memoryLayer as ml } from 'managed-deepagents'; export const memory = dm({ user: ml() });",
		"import * as mda from 'managed-deepagents'; export const memory = mda.defineMemory({ user: mda.memoryLayer() });",
	} {
		wantTSLayers(t, source, memoryValue(memoryLayersUser))
	}
	needPython(t)
	for _, source := range []string{
		"from managed_deepagents import define_memory as dm, MemoryLayer as ML\nmemory = dm(user=ML())",
		"import managed_deepagents as mda\nmemory = mda.define_memory(user=mda.MemoryLayer())",
	} {
		wantPyLayers(t, source, memoryValue(memoryLayersUser))
	}
}

func TestMemoryRejectsUnreadableNamedLayersAndMixedDeclarations(t *testing.T) {
	for _, options := range []string{
		"agent: true",
		"agent: {}",
		"user: makeLayer()",
		"agent: memoryLayer(), ...opts",
		"...opts, user: memoryLayer()",
		"[kind]: memoryLayer()",
		"agent: memoryLayer(), scope: []",
		"agent: memoryLayer({ ...opts })",
	} {
		if value, found := tsLayers(t, tsMemory(options)); !found || !isUnreadable(value) {
			t.Errorf("%s: %+v", options, value)
		}
	}
	needPython(t)
	for _, options := range []string{
		"agent=True",
		"agent={}",
		"user=make_layer()",
		"agent=MemoryLayer(), **opts",
		"agent=MemoryLayer(), scope=[]",
		"agent=MemoryLayer(**opts)",
	} {
		if value, found := pyLayers(t, pyMemory(options)); !found || !isUnreadable(value) {
			t.Errorf("%s: %+v", options, value)
		}
	}
}

func TestTypeScriptMemoryLayers(t *testing.T) {
	dynamic := func(detail string) memoryLayersValue { return memoryDetail(memoryLayersDynamic, detail) }
	unknown := func(detail string) memoryLayersValue { return memoryDetail(memoryLayersUnknown, detail) }
	cases := []struct {
		source string
		want   memoryLayersValue
	}{
		// The agent layer.
		{"export const memory = defineMemory({ agent: memoryLayer() });\n", memoryValue(memoryLayersAgent)},
		{"export const memory = defineMemory({\n  scope: [{ type: \"agent\" }],\n});\n", memoryValue(memoryLayersAgent)},
		// A single scope object.
		{`export const memory = defineMemory({ scope: { type: "user" } });`, memoryValue(memoryLayersUser)},
		// User and both layers.
		{"export const memory = defineMemory({ scope: [{ type: \"user\" }] });\n", memoryValue(memoryLayersUser)},
		{"export const memory = defineMemory({ scope: [{ type: \"user\" }, { type: \"agent\" }] });\n", memoryValue(memoryLayersAgentAndUser)},
		// The id is an assertion the runtime checks against the authenticated
		// principal, so the build only has to see that it is written out.
		{"export const memory = defineMemory({ scope: [{ type: \"user\", id: \"usr_1\" }] });\n", memoryValue(memoryLayersUser)},
		// `allow` on the agent layer.
		{"export const memory = defineMemory({ scope: { allow: policy, type: 'agent' } });", memoryValue(memoryLayersAgent)},
		// `allow` does not hide invalid layers.
		{tsMemory("scope: [{ allow: policy, type: 'user' }, { type: 'user' }]"), memoryDetail(memoryLayersDuplicate, "user")},
		{tsMemory("scope: [{ allow: policy, type: 'workspace' }]"), unknown(`type "workspace"`)},
		{tsMemory("scope: [{ allow: policy }]"), unknown("a layer with no `type`")},
		{tsMemory("scope: [{ allow: policy, type: 'user', access: 'rw' }]"), memoryDetail(memoryLayersReserved, "the key `access`")},
		// The deployment owns the agent layer, so there is no principal to assert.
		{"export const memory = defineMemory({ scope: [{ type: \"agent\", id: \"usr_1\" }] });\n", unknown("an `id` on the agent layer")},
		// A file that names no layer is legal and mounts nothing: memory is
		// opt-in, so silence means "no memory" rather than a default layer.
		{"export const memory = defineMemory();\n", memoryValue(memoryLayersNone)},
		{"export const memory = defineMemory({});\n", memoryValue(memoryLayersNone)},
		{"export const memory = defineMemory({ scope: [] });\n", memoryValue(memoryLayersNone)},
		// Import aliases and namespaces.
		{"import { defineMemory as dm } from \"managed-deepagents\";\nexport const memory = dm({ scope: [{ type: \"agent\" }] });\n", memoryValue(memoryLayersAgent)},
		{"import * as mda from \"managed-deepagents\";\nexport const memory = mda.defineMemory({ agent: memoryLayer() });\n", memoryValue(memoryLayersAgent)},
		// The shape that shipped before scope has to report the new form rather
		// than read as "no memory declared".
		{"export const memory = defineMemory({ scope: \"agent\" });\n", memoryDetail(memoryLayersShorthand, `"agent"`)},
		{"export const memory = defineMemory({ scope: [\"agent\"] });\n", memoryDetail(memoryLayersShorthand, `"agent"`)},
		// Reserved and unknown layers.
		{"export const memory = defineMemory({ scope: [{ type: \"agent\", access: \"rw\" }] });\n", memoryDetail(memoryLayersReserved, "the key `access`")},
		{"export const memory = defineMemory({ scope: [{ type: \"workspace\" }] });\n", unknown(`type "workspace"`)},
		{"export const memory = defineMemory({ scope: [{}] });\n", unknown("a layer with no `type`")},
		// A duplicate layer.
		{"export const memory = defineMemory({ scope: [{ type: \"agent\" }, { type: \"agent\" }] });\n", memoryDetail(memoryLayersDuplicate, "agent")},
		// Dynamic values are unresolvable.
		{"const scope = process.env.LAYERS;\nexport const memory = defineMemory({ scope });\n", dynamic("a computed value")},
		{"const kind = process.env.KIND;\nexport const memory = defineMemory({ scope: [{ type: kind }] });\n", dynamic("a computed layer `type`")},
		{"const caller = process.env.CALLER;\nexport const memory = defineMemory({ scope: [{ type: \"user\", id: caller }] });\n", dynamic("a computed layer `id`")},
		{"export const memory = defineMemory({ scope: [{ ...base }] });\n", dynamic("a spread inside a layer")},
		// JS evaluates the spread last, so the runtime would mount memory while
		// the build read none; the shapes it cannot read fail rather than guess.
		{"export const memory = defineMemory({ scope: [], ...override });\n", dynamic("a spread that can set or override `scope`")},
		{"export const memory = defineMemory({ ...opts });\n", dynamic("a spread that can set or override `scope`")},
		// A spread before an explicit `scope` cannot change it.
		{"export const memory = defineMemory({ ...opts, scope: [{ type: \"agent\" }] });\n", memoryValue(memoryLayersAgent)},
		// The last `scope` key wins, like JavaScript.
		{"export const memory = defineMemory({ scope: [{ type: \"agent\" }], scope: [] });\n", memoryValue(memoryLayersNone)},
	}
	for _, tc := range cases {
		wantTSLayers(t, tc.source, tc.want)
	}
}

func TestTypeScriptReadsUserAllowCallbacksWithoutEvaluatingThem(t *testing.T) {
	for _, callback := range []string{
		"(context) => context.source?.audience === 'private'",
		"async (context) => context.source?.audience === 'private'",
		"function (context) { return context.source?.audience === 'private'; }",
		"async function (context) { return context.source?.audience === 'private'; }",
		"allowUserMemory",
	} {
		source := "import { defineMemory as dm } from 'managed-deepagents';\n" +
			"import { allowUserMemory } from './policy';\n" +
			"export const memory = dm({ scope: [{ type: 'agent' }, " +
			"{ allow: " + callback + ", type: 'user', id: 'usr_1' }] });"
		wantTSLayers(t, source, memoryValue(memoryLayersAgentAndUser))
	}
}

func TestTypeScriptAllowKeepsLayerOwnershipStatic(t *testing.T) {
	for _, scope := range []string{
		"layers",
		"[{ allow: policy, type: kind }]",
		"[{ allow: policy, type: 'user', id: caller }]",
		"[{ allow: policy, ...base }]",
		"[{ allow: policy, type: 'user' }, ...layers]",
	} {
		source := tsMemory("scope: " + scope)
		if value, found := tsLayers(t, source); !found || value.kind != memoryLayersDynamic {
			t.Errorf("%s: %+v", source, value)
		}
	}
}

func TestTypeScriptMemoryIgnoresCommentsAndUnrelatedBindings(t *testing.T) {
	source := "// export const memory = defineMemory({ agent: memoryLayer() });\n" +
		"const other = defineMemory({ agent: memoryLayer() });\n"
	if value, found := tsLayers(t, source); found {
		t.Fatalf("read %+v", value)
	}
}

func TestMemorySyntaxErrorIsReportedInsteadOfDefaulting(t *testing.T) {
	// The `memory` declarator does not survive the error, so the declaration
	// would otherwise read as absent and silently drop durable memory.
	_, _, err := extractMemoryLayersTypeScript("export const memory = defineMemory({{ scope: [] });\n", "memory.ts")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse memory.ts:") {
		t.Fatalf("typescript error = %v", err)
	}
	needPython(t)
	_, _, err = extractMemoryLayersPython("memory = define_memory(scope=[{\"type\": \"agent\"}]\n", "memory.py")
	if err == nil || !strings.HasPrefix(err.Error(), "failed to parse memory.py:") {
		t.Fatalf("python error = %v", err)
	}
}

func TestNonMountingMemoryValuesFailWithActionableErrors(t *testing.T) {
	for _, tc := range []struct {
		value memoryLayersValue
		label string
		want  []string
	}{
		{memoryDetail(memoryLayersShorthand, "`scope`"), "memory.ts", []string{"names whose memory", "named `agent`, `assistant`, and `user`"}},
		{memoryDetail(memoryLayersReserved, "the key `access`"), "memory.ts", []string{"not supported yet", "memory.ts"}},
		{memoryDetail(memoryLayersUnknown, `type "workspace"`), "memory.py", []string{"unknown memory layer"}},
		// The dynamic case says why a literal is required, since the author did
		// not write anything invalid, just something the build cannot read.
		{memoryDetail(memoryLayersDynamic, "a computed value"), "memory.ts", []string{"not a static literal", "Deploy seeds durable memory"}},
	} {
		_, err := tc.value.mountedLayers(tc.label)
		if err == nil {
			t.Errorf("%+v mounted", tc.value)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%v: missing %q", err, want)
			}
		}
	}
}

func TestDeclareMemorySnippetFollowsTheProjectLanguage(t *testing.T) {
	if got := declareMemorySnippet(Python); got != "define_memory(agent=MemoryLayer())" {
		t.Errorf("python = %q", got)
	}
	if got := declareMemorySnippet(TypeScript); got != "defineMemory({ agent: memoryLayer() })" {
		t.Errorf("typescript = %q", got)
	}
}

func TestPythonMemoryLayers(t *testing.T) {
	needPython(t)
	unknown := func(detail string) memoryLayersValue { return memoryDetail(memoryLayersUnknown, detail) }
	cases := []struct {
		source string
		want   memoryLayersValue
	}{
		{"memory = define_memory(agent=MemoryLayer())\n", memoryValue(memoryLayersAgent)},
		{"memory: object = define_memory(agent=MemoryLayer())\n", memoryValue(memoryLayersAgent)},
		{`memory = define_memory(scope={"type": "agent"})`, memoryValue(memoryLayersAgent)},
		{"memory = define_memory(scope=[{\"type\": \"user\"}])\n", memoryValue(memoryLayersUser)},
		{"memory = define_memory(scope=[{\"type\": \"user\"}, {\"type\": \"agent\"}])\n", memoryValue(memoryLayersAgentAndUser)},
		{"memory = define_memory(scope=[{\"type\": \"user\", \"id\": \"usr_1\"}])\n", memoryValue(memoryLayersUser)},
		{"memory = define_memory(scope={'allow': policy, 'type': 'agent'})", memoryValue(memoryLayersAgent)},
		{pyMemory("scope=[{'allow': policy, 'type': 'user'}, {'type': 'user'}]"), memoryDetail(memoryLayersDuplicate, "user")},
		{pyMemory("scope=[{'allow': policy, 'type': 'workspace'}]"), unknown("type 'workspace'")},
		{pyMemory("scope=[{'allow': policy}]"), unknown("a layer with no `type`")},
		{pyMemory("scope=[{'allow': policy, 'type': 'user', 'access': 'rw'}]"), memoryDetail(memoryLayersReserved, "the key `access`")},
		{"memory = define_memory()\n", memoryValue(memoryLayersNone)},
		{"memory = define_memory(scope=[])\n", memoryValue(memoryLayersNone)},
		{"from managed_deepagents import define_memory as dm\nmemory = dm(scope=[{\"type\": \"agent\"}])\n", memoryValue(memoryLayersAgent)},
		{"import managed_deepagents\nmemory = managed_deepagents.define_memory(agent=MemoryLayer())\n", memoryValue(memoryLayersAgent)},
		{"memory = define_memory(scope=\"agent\")\n", memoryDetail(memoryLayersShorthand, `"agent"`)},
		{"memory = define_memory(scope=[{\"type\": \"agent\", \"access\": \"rw\"}])\n", memoryDetail(memoryLayersReserved, "the key `access`")},
		{"memory = define_memory(scope=[{\"type\": \"agent\", \"id\": \"usr_1\"}])\n", unknown("an `id` on the agent layer")},
		{"memory = define_memory(scope=[{\"type\": \"user\"}, {\"type\": \"user\"}])\n", memoryDetail(memoryLayersDuplicate, "user")},
	}
	for _, tc := range cases {
		wantPyLayers(t, tc.source, tc.want)
	}

	kinds := []struct {
		source string
		want   memoryLayersKind
	}{
		{"memory = define_memory(scope=[\"agent\"])\n", memoryLayersShorthand},
		{"memory = define_memory(scope=[{\"type\": \"workspace\"}])\n", memoryLayersUnknown},
		// `allow` keeps layer ownership static.
		{pyMemory("scope=layers"), memoryLayersDynamic},
		{pyMemory("scope=[{'allow': policy, 'type': kind}]"), memoryLayersDynamic},
		{pyMemory("scope=[{'allow': policy, 'type': 'user', 'id': caller}]"), memoryLayersDynamic},
		{pyMemory("scope=[{'allow': policy, **base}]"), memoryLayersDynamic},
		{pyMemory("scope=[{'allow': policy, 'type': 'user'}, *layers]"), memoryLayersDynamic},
		// Dynamic values are unresolvable.
		{"import os\nmemory = define_memory(scope=os.environ[\"LAYERS\"])\n", memoryLayersDynamic},
		{"import os\nmemory = define_memory(scope=[{\"type\": os.environ[\"KIND\"]}])\n", memoryLayersDynamic},
		{"import os\nmemory = define_memory(scope=[{\"type\": \"user\", \"id\": os.environ[\"WHO\"]}])\n", memoryLayersDynamic},
		{"memory = define_memory(scope=[{**base}])\n", memoryLayersDynamic},
		// A double-star entry can set layers.
		{"memory = define_memory(**opts)\n", memoryLayersDynamic},
		{"memory = define_memory(**{\"scope\": []})\n", memoryLayersDynamic},
	}
	for _, tc := range kinds {
		if value, found := pyLayers(t, tc.source); !found || value.kind != tc.want {
			t.Errorf("%s: %+v", tc.source, value)
		}
	}

	if value, found := pyLayers(t, "other = define_memory(agent=MemoryLayer())\n"); found {
		t.Errorf("unrelated binding read as %+v", value)
	}
}

func TestPythonReadsUserAllowCallbacksWithoutEvaluatingThem(t *testing.T) {
	needPython(t)
	for _, callback := range []string{
		"lambda context: context.source.audience == 'private'",
		"allow_user_memory",
		"allow_async",
	} {
		source := "from managed_deepagents import define_memory as dm\n" +
			"from policy import allow_user_memory\n" +
			"async def allow_async(context):\n    raise RuntimeError('must not run at build time')\n" +
			"memory = dm(scope=[{'type': 'agent'}, " +
			"{'allow': " + callback + ", 'type': 'user', 'id': 'usr_1'}])\n"
		wantPyLayers(t, source, memoryValue(memoryLayersAgentAndUser))
	}
}

// writeMemoryProject writes a TypeScript project with the given root modules.
func writeMemoryProject(t *testing.T, files map[string]string) *Project {
	t.Helper()
	root := t.TempDir()
	project := &Project{Root: root, Language: TypeScript, AgentFile: "agent.ts"}
	for _, rel := range []string{"agent.ts", "identity.ts", "memory.ts"} {
		source, ok := files[rel]
		if !ok {
			continue
		}
		if err := os.WriteFile(filepath.Join(root, rel), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
		project.Files = append(project.Files, rel)
	}
	return project
}

func TestResolveMemory(t *testing.T) {
	const agent = "export const agent = defineDeepAgent({ name: 'a' });\n"
	const backend = "export const identity = defineIdentity({ auth: 'backend' });\n"

	t.Run("no memory module means no memory", func(t *testing.T) {
		decision, err := ResolveMemory(writeMemoryProject(t, map[string]string{"agent.ts": agent}))
		if err != nil || decision.Declared != nil || decision.AgentEnabled() {
			t.Fatalf("decision = %+v, err = %v", decision, err)
		}
	})
	t.Run("agent layer", func(t *testing.T) {
		decision, err := ResolveMemory(writeMemoryProject(t, map[string]string{
			"agent.ts":  agent,
			"memory.ts": "export const memory = defineMemory({ agent: memoryLayer() });\n",
		}))
		if err != nil || !decision.AgentEnabled() || decision.UserEnabled() || decision.AssistantEnabled() || decision.Declared.Path != "memory.ts" {
			t.Fatalf("decision = %+v, err = %v", decision, err)
		}
	})
	t.Run("user layer needs identity", func(t *testing.T) {
		files := map[string]string{
			"agent.ts":  agent,
			"memory.ts": "export const memory = defineMemory({ user: memoryLayer() });\n",
		}
		_, err := ResolveMemory(writeMemoryProject(t, files))
		if err == nil || !strings.Contains(err.Error(), "user memory requires identity.ts") {
			t.Fatalf("err = %v", err)
		}
		files["identity.ts"] = backend
		decision, err := ResolveMemory(writeMemoryProject(t, files))
		if err != nil || !decision.UserEnabled() || decision.AgentEnabled() {
			t.Fatalf("decision = %+v, err = %v", decision, err)
		}
	})
	t.Run("module without a declaration", func(t *testing.T) {
		_, err := ResolveMemory(writeMemoryProject(t, map[string]string{
			"agent.ts":  agent,
			"memory.ts": "export const other = 1;\n",
		}))
		want := "memory.ts does not export a static `memory` declaration. Export `memory` from a `defineMemory({ agent: memoryLayer() })` call with explicit named layers."
		if err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("retired disableMemory flag", func(t *testing.T) {
		_, err := ResolveMemory(writeMemoryProject(t, map[string]string{
			"agent.ts": "export const agent = defineDeepAgent({ name: 'a', disableMemory: false });\n",
		}))
		if err == nil || !strings.HasPrefix(err.Error(), "agent.ts sets `disableMemory`, which is no longer supported.") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("retired scope.memory axis", func(t *testing.T) {
		_, err := ResolveMemory(writeMemoryProject(t, map[string]string{
			"agent.ts":    agent,
			"identity.ts": "export const identity = defineIdentity({ auth: 'backend', scope: { memory: 'agent' } });\n",
		}))
		if err == nil || !strings.HasPrefix(err.Error(), "identity.ts sets `scope.memory`, which is no longer supported.") {
			t.Fatalf("err = %v", err)
		}
	})
}
