package mda

// Port of the tests of crates/mda/src/compile/entry.rs: the generated managed
// entry, the auth shim and the langgraph.json manifest.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// entryTestPythonVersion is any resolved runtime; these tests cover manifest
// shape, not resolution.
const entryTestPythonVersion = "3.11"

// entryTestContexts is one runtime context of each kind, without skills.
func entryTestContexts() []runtimeContext {
	return []runtimeContext{
		{kind: runtimeContextLocal, contextRoot: "/tmp/context"},
		{kind: runtimeContextHub, repo: "context-repo"},
		{kind: runtimeContextEval},
	}
}

// entryTestManifest generates langgraph.json and parses it.
func entryTestManifest(t *testing.T, inputs langgraphManifestInputs) (string, map[string]any) {
	t.Helper()
	out, err := generateLanggraphJSON(inputs)
	if err != nil {
		t.Fatalf("generateLanggraphJSON: %v", err)
	}
	var value map[string]any
	if err := json.Unmarshal([]byte(out), &value); err != nil {
		t.Fatalf("generated langgraph.json must be valid JSON: %v\n%s", err, out)
	}
	return out, value
}

// entryTestObject returns value[key] as an object, failing when it is not one.
func entryTestObject(t *testing.T, value map[string]any, key string) map[string]any {
	t.Helper()
	object, ok := value[key].(map[string]any)
	if !ok {
		t.Fatalf("%q is not an object: %#v", key, value[key])
	}
	return object
}

// entryTestStrings returns value[key] as a list of strings.
func entryTestStrings(t *testing.T, value map[string]any, key string) []string {
	t.Helper()
	items, ok := value[key].([]any)
	if !ok {
		t.Fatalf("%q is not an array: %#v", key, value[key])
	}
	out := make([]string, len(items))
	for index, item := range items {
		text, ok := item.(string)
		if !ok {
			t.Fatalf("%q[%d] is not a string: %#v", key, index, item)
		}
		out[index] = text
	}
	return out
}

func entryTestAbsent(t *testing.T, value map[string]any, key string) {
	t.Helper()
	if got, ok := value[key]; ok {
		t.Errorf("%q should be absent, got %#v", key, got)
	}
}

func entryTestEqual(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %#v, want %#v", got, want)
	}
}

func entryTestContains(t *testing.T, text, want string) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("missing %q in:\n%s", want, text)
	}
}

func entryTestNotContains(t *testing.T, text, unwanted string) {
	t.Helper()
	if strings.Contains(text, unwanted) {
		t.Errorf("unexpected %q in:\n%s", unwanted, text)
	}
}

func entryTestHasString(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

func TestStaticEntryChecksDynamicOnlyFieldsBeforeCompilation(t *testing.T) {
	for _, context := range entryTestContexts() {
		inputs := entryInputs{agentImport: "./agent", factory: false, context: context}
		for _, tc := range []struct {
			language Language
			check    string
		}{
			{TypeScript, "assertStaticAgentDefinition(definition);"},
			{Python, "assert_static_agent_definition(_definition)"},
		} {
			entry := generateEntry(tc.language, inputs)
			checkPosition := strings.Index(entry, tc.check)
			if checkPosition < 0 {
				t.Fatalf("missing %q in:\n%s", tc.check, entry)
			}
			// Served Python entries yield the graph instead of returning it.
			compilePosition := strings.LastIndex(entry, "return ")
			if compilePosition < 0 {
				compilePosition = strings.LastIndex(entry, "yield ")
			}
			if compilePosition < 0 {
				t.Fatalf("no return or yield in:\n%s", entry)
			}
			if checkPosition >= compilePosition {
				t.Errorf("the check does not precede compilation:\n%s", entry)
			}
		}
	}
}

func TestFactoryEntryOmitsStaticDefinitionCheck(t *testing.T) {
	for _, context := range entryTestContexts() {
		inputs := entryInputs{agentImport: "./agent", factory: true, context: context}
		for _, language := range []Language{TypeScript, Python} {
			entry := generateEntry(language, inputs)
			entryTestNotContains(t, entry, "assertStaticAgentDefinition")
			entryTestNotContains(t, entry, "assert_static_agent_definition")
		}
	}
}

func TestPythonDynamicEvalEntryAwaitsDynamicEvalCompiler(t *testing.T) {
	entry := generateEntry(Python, entryInputs{
		agentImport: "agent",
		factory:     true,
		context:     runtimeContext{kind: runtimeContextEval},
	})

	entryTestContains(t, entry, "from managed_deepagents.runtime import compile_agent_factory_for_eval_async")
	entryTestContains(t, entry, "async def agent(config):")
	entryTestContains(t, entry, "return await compile_agent_factory_for_eval_async(_definition, config")
}

func TestPythonServedEntryHoldsParentRunForTheRun(t *testing.T) {
	entry := generateEntry(Python, entryInputs{
		agentImport: "agent",
		factory:     false,
		context:     runtimeContext{kind: runtimeContextLocal, contextRoot: "/tmp/context"},
	})

	entryTestContains(t, entry, "@asynccontextmanager\nasync def agent(config, runtime: ServerRuntime):")
	entryTestContains(t, entry, "    async with parent_run(config):\n        yield await compile_managed_agent_async(")
}

func TestPythonStaticEvalEntryStaysSynchronous(t *testing.T) {
	entry := generateEntry(Python, entryInputs{
		agentImport: "agent",
		factory:     false,
		context:     runtimeContext{kind: runtimeContextEval},
	})

	entryTestContains(t, entry, "from managed_deepagents.runtime import compile_managed_agent_for_eval")
	entryTestContains(t, entry, "def agent(config):")
	entryTestNotContains(t, entry, "async def agent(config):")
	entryTestContains(t, entry, "return compile_managed_agent_for_eval(_definition, config")
}

func TestGeneratedAuthLoadsConnectorsBeforeConstructingAuth(t *testing.T) {
	for _, tc := range []struct {
		language       Language
		identity       string
		connectors     string
		expectedImport string
		authAssignment string
	}{
		{
			TypeScript,
			"./identity",
			"./_mda_connectors",
			"import \"./_mda_connectors\";",
			"export const auth = buildManagedAuth(identity);",
		},
		{
			Python,
			"identity",
			"_mda_connectors",
			"import _mda_connectors",
			"auth = build_managed_auth(_identity)",
		},
	} {
		module := generateAuthModule(tc.language, tc.identity, tc.connectors, "")
		imports, _, found := strings.Cut(module, tc.authAssignment)
		if !found {
			t.Fatalf("missing %q in:\n%s", tc.authAssignment, module)
		}
		if !strings.Contains(imports, tc.expectedImport) {
			t.Errorf("missing %q before the auth assignment in:\n%s", tc.expectedImport, module)
		}
		entryTestNotContains(t, module, "_mda_channels")
	}
}

func TestGenerateLanggraphJSONIsValidAndComplete(t *testing.T) {
	out, value := entryTestManifest(t, langgraphManifestInputs{
		graph:         "./_mda_entry.ts:agent",
		language:      TypeScript,
		apiVersion:    LanggraphAPIVersion,
		pythonVersion: entryTestPythonVersion,
		assistantID:   "agent",
	})

	if !strings.HasSuffix(out, "\n") {
		t.Errorf("file should end with a trailing newline")
	}

	entryTestEqual(t, value["node_version"], any(nodeVersion))
	entryTestEqual(t, value["_INTERNAL_docker_tag"], any(LanggraphAPIVersion+"-node"+nodeVersion))
	entryTestAbsent(t, value, "api_version")
	entryTestAbsent(t, value, "python_version")
	entryTestEqual(t, entryTestObject(t, value, "graphs")["agent"], any("./_mda_entry.ts:agent"))
	entryTestEqual(t, value["dependencies"], any([]any{"."}))
	entryTestEqual(t, value["env"], any(".env"))
	// Without identity there is no auth block.
	entryTestAbsent(t, value, "auth")
	entryTestAbsent(t, value, "http")
	// Without the dev opt-in the Agent Server keeps refusing loopback webhooks.
	entryTestAbsent(t, value, "webhooks")
}

func TestGenerateLanggraphJSONLetsDevNameLoopbackWebhooks(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                 "./_mda_entry.py:agent",
		language:              Python,
		apiVersion:            LanggraphAPIVersion,
		pythonVersion:         entryTestPythonVersion,
		assistantID:           "agent",
		disableStudioAuth:     true,
		allowLoopbackWebhooks: true,
	})

	entryTestEqual(t, value["webhooks"], any(map[string]any{"url": map[string]any{
		"disable_loopback": false,
		"require_https":    false,
		"max_url_length":   float64(4096),
	}}))
}

func TestGenerateLanggraphJSONUsesPythonVersionForPython(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:         "./_mda_entry.py:agent",
		language:      Python,
		apiVersion:    LanggraphAPIVersion,
		pythonVersion: entryTestPythonVersion,
		assistantID:   "agent",
	})

	entryTestEqual(t, value["python_version"], any(entryTestPythonVersion))
	entryTestEqual(t, value["_INTERNAL_docker_tag"], any(LanggraphAPIVersion+"-py"+entryTestPythonVersion))
	entryTestAbsent(t, value, "api_version")
	entryTestAbsent(t, value, "node_version")
	entryTestEqual(t, entryTestObject(t, value, "graphs")["agent"], any("./_mda_entry.py:agent"))
	entryTestAbsent(t, value, "dockerfile_lines")
}

func TestTheDeploymentRuntimeImageIsPinnedByDigest(t *testing.T) {
	_, digest, found := strings.Cut(deploymentRuntimeImage, "@sha256:")
	if !found {
		t.Fatalf("the runtime image names its digest: %s", deploymentRuntimeImage)
	}
	if len(digest) != 64 {
		t.Errorf("digest length = %d, want 64", len(digest))
	}
	for _, char := range []byte(digest) {
		isHex := (char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || (char >= 'A' && char <= 'F')
		if !isHex {
			t.Errorf("digest has a non-hex byte %q: %s", char, digest)
			break
		}
	}
	entryTestNotContains(t, deploymentRuntimeImage, ":latest")
}

func TestTheDeploymentRuntimeImageCanBeOverridden(t *testing.T) {
	// The Rust `None` is the Go "".
	entryTestEqual(t, resolveDeploymentRuntimeImage(""), deploymentRuntimeImage)
	entryTestEqual(t, resolveDeploymentRuntimeImage("  "), deploymentRuntimeImage)
	entryTestEqual(t, resolveDeploymentRuntimeImage("registry.test/runtime:branch"), "registry.test/runtime:branch")
}

func TestAThreadProgramSGraphIsKeyedAgentWhateverTheAgentIsNamed(t *testing.T) {
	t.Setenv(deploymentRuntimeImageEnv, "")
	graphs := func(threadProgram bool) []string {
		_, value := entryTestManifest(t, langgraphManifestInputs{
			graph:                  "./_mda_entry.py:agent",
			language:               Python,
			apiVersion:             LanggraphAPIVersion,
			pythonVersion:          entryTestPythonVersion,
			assistantID:            "support",
			includeVendoredRuntime: true,
			threadProgram:          threadProgram,
		})
		var keys []string
		for key := range entryTestObject(t, value, "graphs") {
			keys = append(keys, key)
		}
		return keys
	}
	entryTestEqual(t, graphs(true), []string{ThreadProgramGraph})
	entryTestEqual(t, graphs(false), []string{"support"})
}

func TestAThreadProgramSImageBringsTheDeploymentRuntimeAndRunsTheProgram(t *testing.T) {
	t.Setenv(deploymentRuntimeImageEnv, "")
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                  "./_mda_entry.py:agent",
		language:               Python,
		apiVersion:             LanggraphAPIVersion,
		pythonVersion:          entryTestPythonVersion,
		assistantID:            "agent",
		includeVendoredRuntime: true,
		threadProgram:          true,
	})
	lines := entryTestStrings(t, value, "dockerfile_lines")
	if len(lines) == 0 {
		t.Fatalf("no dockerfile_lines")
	}
	prefix := "COPY --from=us-docker.pkg.dev/langchain-artifacts/langgraph-api/deployment-runtime-python:"
	if !strings.HasPrefix(lines[0], prefix) {
		t.Errorf("first line = %q, want prefix %q", lines[0], prefix)
	}
	if !entryTestHasString(lines, "ENTRYPOINT [\"python\", \"-m\", \"managed_deepagents.program\"]") {
		t.Errorf("no program entrypoint in %q", lines)
	}
	// The Agent Server's graph stays, for the image's graphs that the program reads.
	entryTestEqual(t, entryTestObject(t, value, "graphs")["agent"], any("./_mda_entry.py:agent"))
	// No routes of its own, so no server.
	for _, line := range lines {
		if strings.HasPrefix(line, "LABEL langsmith.deployment.server") {
			t.Errorf("unexpected server label: %q", line)
		}
	}
}

func TestAThreadProgramSImageRunsSetupShBeforeTheProgram(t *testing.T) {
	t.Setenv(deploymentRuntimeImageEnv, "")
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                  "./_mda_entry.py:agent",
		language:               Python,
		apiVersion:             LanggraphAPIVersion,
		pythonVersion:          entryTestPythonVersion,
		assistantID:            "agent",
		includeVendoredRuntime: true,
		threadProgram:          true,
		threadBoxSetup:         true,
	})
	lines := entryTestStrings(t, value, "dockerfile_lines")
	at := func(wanted string) int {
		t.Helper()
		index := slices.Index(lines, wanted)
		if index < 0 {
			t.Fatalf("no %q in %q", wanted, lines)
		}
		return index
	}
	copyLine := at("COPY sandbox/setup.sh /tmp/mda-setup.sh")
	run := at("RUN bash -e /tmp/mda-setup.sh && rm -f /tmp/mda-setup.sh")
	entrypoint := at(`ENTRYPOINT ["python", "-m", "managed_deepagents.program"]`)
	if !(copyLine < run && run < entrypoint) {
		t.Errorf("setup.sh lines out of order: %q", lines)
	}
}

func TestSetupShSeesEachMountedSecretAsAnEnvVar(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	secrets := filepath.Join(dir, "secrets")
	if err := os.MkdirAll(secrets, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(secrets, "GH_TOKEN"), []byte("t0k'en $x"), 0o600); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "setup.sh")
	out := filepath.Join(dir, "out")
	body := fmt.Sprintf("printf '%%s|%%s' \"$GH_TOKEN\" \"${UNSET_TOKEN-unset}\" > %s\n", out)
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	// The step as the image build runs it, at this test's paths.
	command := strings.NewReplacer(setupSecretsDir, secrets, "/tmp/mda-setup.sh", script).Replace(setupWithSecrets)
	if output, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "t0k'en $x|unset" {
		t.Errorf("setup.sh saw %q", got)
	}
}

func TestSetupShRunsWhenTheBuildMountedNoSecret(t *testing.T) {
	skipOnWindows(t)
	dir := t.TempDir()
	script := filepath.Join(dir, "setup.sh")
	if err := os.WriteFile(script, []byte("exit 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	command := strings.NewReplacer(setupSecretsDir, filepath.Join(dir, "none"), "/tmp/mda-setup.sh", script).Replace(setupWithSecrets)
	if output, err := exec.Command("sh", "-c", command).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, output)
	}
}

func TestAThreadProgramWithRoutesOfItsOwnNamesTheirServer(t *testing.T) {
	t.Setenv(deploymentRuntimeImageEnv, "")
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                  "./_mda_entry.py:agent",
		language:               Python,
		apiVersion:             LanggraphAPIVersion,
		pythonVersion:          entryTestPythonVersion,
		authPath:               "./_mda_auth.py:auth",
		managedHTTPPath:        "./_mda_http.py:app",
		assistantID:            "agent",
		includeVendoredRuntime: true,
		threadProgram:          true,
	})
	lines := entryTestStrings(t, value, "dockerfile_lines")
	if !entryTestHasString(lines, `LABEL langsmith.deployment.server='["python","-m","managed_deepagents.server"]'`) {
		t.Errorf("no server label in %q", lines)
	}
	// The server finds the app through the image's LANGGRAPH_HTTP.
	entryTestEqual(t, entryTestObject(t, value, "http")["app"], any("./_mda_http.py:app"))
}

func TestAThreadProgramSEntryExportsItsCompileOptions(t *testing.T) {
	entry := generateEntry(Python, entryInputs{
		agentImport:   "agent",
		factory:       true,
		context:       runtimeContext{kind: runtimeContextHub, repo: "-/demo"},
		sandboxImport: "sandbox",
		threadProgram: true,
	})
	entryTestContains(t, entry, "thread_program_options = dict(context_repo=_context_repo, has_skills=_has_skills, sandbox=_sandbox)")
}

func TestGenerateLanggraphJSONAddsVendoredRuntimeForPythonDeploys(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                  "./_mda_entry.py:agent",
		language:               Python,
		apiVersion:             LanggraphAPIVersion,
		pythonVersion:          entryTestPythonVersion,
		assistantID:            "agent",
		includeVendoredRuntime: true,
	})

	entryTestEqual(t, value["dependencies"], any([]any{".", "./__runtime__"}))
}

func TestGenerateLanggraphJSONUsesOverrideAPIVersionStem(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:         "./_mda_entry.ts:agent",
		language:      TypeScript,
		apiVersion:    "0.13.0rc1",
		pythonVersion: entryTestPythonVersion,
		assistantID:   "agent",
	})

	entryTestEqual(t, value["_INTERNAL_docker_tag"], any("0.13.0rc1-node"+nodeVersion))
	entryTestAbsent(t, value, "api_version")
}

func TestGenerateLanggraphJSONUsesCustomAssistantIDAsGraphKey(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:         "./_mda_entry.ts:agent",
		language:      TypeScript,
		apiVersion:    LanggraphAPIVersion,
		pythonVersion: entryTestPythonVersion,
		assistantID:   "research-assistant",
	})

	graphs := entryTestObject(t, value, "graphs")
	entryTestEqual(t, graphs["research-assistant"], any("./_mda_entry.ts:agent"))
	entryTestAbsent(t, graphs, "agent")
}

func TestGenerateLanggraphJSONDisablesStudioAuthForLocalBuilds(t *testing.T) {
	// The dev server grants Studio identity on `x-auth-scheme: langsmith`
	// with no credential check, and `MDA_LOCAL_DEV` already unscopes local
	// Studio, so local builds must turn the scheme off.
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:             "./_mda_entry.py:agent",
		language:          Python,
		apiVersion:        LanggraphAPIVersion,
		pythonVersion:     entryTestPythonVersion,
		authPath:          "./_mda_auth.py:auth",
		assistantID:       "agent",
		disableStudioAuth: true,
	})

	entryTestEqual(t, entryTestObject(t, value, "auth")["disable_studio_auth"], any(true))
}

func TestGenerateLanggraphJSONAddsAuthBlockWhenIdentityPresent(t *testing.T) {
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:         "./_mda_entry.py:agent",
		language:      Python,
		apiVersion:    LanggraphAPIVersion,
		pythonVersion: entryTestPythonVersion,
		authPath:      "./_mda_auth.py:auth",
		assistantID:   "agent",
	})

	auth := entryTestObject(t, value, "auth")
	entryTestEqual(t, auth["path"], any("./_mda_auth.py:auth"))
	entryTestEqual(t, auth["disable_studio_auth"], any(false))
	http := entryTestObject(t, value, "http")
	includes := entryTestStrings(t, entryTestObject(t, http, "configurable_headers"), "includes")
	entryTestEqual(t, includes, []string{"x-mda-user-id"})
	entryTestEqual(t, http["middleware_order"], any("auth_first"))
	// The ingress secret must never be allowlisted into config.configurable.
	if entryTestHasString(includes, "x-mda-ingress-secret") {
		t.Errorf("the ingress secret is allowlisted: %q", includes)
	}
}

// skipOnWindows skips a test that runs the image build's setup step under sh:
// the step runs only in a Linux image build, and sh on Windows can't read the
// test's Windows paths.
func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the setup step runs only in a Linux image build")
	}
}
