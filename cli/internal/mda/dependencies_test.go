package mda

// Port of the tests in crates/mda/src/dependencies.rs whose subject exists
// here, plus TestDependencyTablesMatchRustCrate, which holds the tables in
// dependencies.go to the Rust crate's.
//
// Not ported: the tests of `package_json_entries` / `pyproject_entries`
// (scaffolding), `deploy_model_api_key_requirement` (deploy preflight) and
// `provider_api_key_envs` (evals), none of which is ported.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// depsTestSDKRoot is the managed-deepagents SDK next to the Go module in the
// monorepo. The exported Go module does not carry it.
var depsTestSDKRoot = filepath.Join("..", "..", "..", "..", "managed-deepagents")

// depsTestReadSDKFile reads a file of the managed-deepagents SDK, skipping
// the test when this checkout does not have it.
func depsTestReadSDKFile(t *testing.T, rel string) string {
	t.Helper()
	path := filepath.Join(depsTestSDKRoot, filepath.FromSlash(rel))
	contents, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skipf("the managed-deepagents SDK is not in this checkout (%s)", path)
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func depsTestHas(deps []Dependency, name string) bool {
	return slices.ContainsFunc(deps, func(dep Dependency) bool { return dep.Name == name })
}

func depsTestFind(t *testing.T, deps []Dependency, name string) Dependency {
	t.Helper()
	index := slices.IndexFunc(deps, func(dep Dependency) bool { return dep.Name == name })
	if index < 0 {
		t.Fatalf("%s dependency must be present", name)
	}
	return deps[index]
}

// depsTestProviderName is the provider package name for model, "" when the
// provider is unknown.
func depsTestProviderName(model string, language Language) string {
	dep, ok := providerDependencyForModel(model, language)
	if !ok {
		return ""
	}
	return dep.Name
}

// depsTestRequiredAPIKeyEnv is RequiredAPIKeyEnvForModel with "" for none.
func depsTestRequiredAPIKeyEnv(model string) string {
	env, _ := RequiredAPIKeyEnvForModel(model)
	return env
}

func TestBrowserDependencyMatchesTheRuntimeStagehandVersion(t *testing.T) {
	runtime := depsTestReadSDKFile(t, "packages/pypi/src/managed_deepagents/browser.py")
	version := ""
	for _, line := range strings.Split(runtime, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if rest, ok := strings.CutPrefix(line, "STAGEHAND_VERSION = \""); ok {
			if pinned, ok := strings.CutSuffix(rest, "\""); ok {
				version = pinned
			}
			break
		}
	}
	if version == "" {
		t.Fatal("browser.py does not set STAGEHAND_VERSION")
	}
	if got, want := pythonBrowser[0].Version, "=="+version; got != want {
		t.Fatalf("stagehand = %q, want %q", got, want)
	}
}

func TestTypescriptBrowserDependencyMatchesTheNpmPackagesPin(t *testing.T) {
	parsed, err := parseSerdeJSON(depsTestReadSDKFile(t, "packages/npm/package.json"))
	if err != nil {
		t.Fatal(err)
	}
	peers, ok := parsed.(*OrderedObject).object("peerDependencies")
	if !ok {
		t.Fatal("packages/npm/package.json has no peerDependencies")
	}
	if len(typescriptBrowser) != 2 {
		t.Fatalf("typescriptBrowser = %v", typescriptBrowser)
	}
	for _, dep := range typescriptBrowser {
		if got, _ := peers.str(dep.Name); got != dep.Version {
			t.Errorf("peerDependencies[%s] = %q, want %q", dep.Name, got, dep.Version)
		}
	}
	// The browser loads its extension from the same Stagehand release.
	runtime := depsTestReadSDKFile(t, "packages/npm/src/runtime/browser-langsmith.ts")
	pin := "STAGEHAND_VERSION = \"" + typescriptBrowser[0].Version + "\""
	if !strings.Contains(runtime, pin) {
		t.Errorf("browser-langsmith.ts lacks %s", pin)
	}
	// Python deployments run the same Stagehand.
	if got, want := pythonBrowser[0].Version, "=="+typescriptBrowser[0].Version; got != want {
		t.Errorf("python stagehand = %q, want %q", got, want)
	}
}

func TestBrowserToolsDependencyMatchesThePackagesTypingPin(t *testing.T) {
	// The package's tests and type checks run against the release deployments get.
	pyproject := depsTestReadSDKFile(t, "packages/pypi/pyproject.toml")
	pin := "\"" + pythonBrowser[1].Name + pythonBrowser[1].Version + "\""
	if !strings.Contains(pyproject, pin) {
		t.Fatalf("pyproject.toml does not pin %s", pin)
	}
}

func TestEveryDependencyHasANameAndVersion(t *testing.T) {
	if userRuntimePackage == "" {
		t.Fatal("userRuntimePackage is empty")
	}
	for _, dep := range slices.Concat(typescriptManaged, pythonManaged, pythonLocalDev) {
		if dep.Name == "" {
			t.Error("dependency name must not be empty")
		}
		if dep.Version == "" {
			t.Errorf("%s must declare a version", dep.Name)
		}
	}
	for _, provider := range modelProviders {
		if len(provider.keys) == 0 {
			t.Error("provider must declare keys")
		}
		if provider.npm.Name == "" || provider.pypi.Name == "" {
			t.Errorf("provider %v lacks a package name", provider.keys)
		}
	}
}

func TestDeepagentsIsInjectedByTheManagedStack(t *testing.T) {
	if !depsTestHas(typescriptManaged, "deepagents") {
		t.Error("typescriptManaged lacks deepagents")
	}
	if !depsTestHas(pythonManaged, "deepagents") {
		t.Error("pythonManaged lacks deepagents")
	}
}

func TestLanggraphSdkIsInjectedForTheManagedAuthHandler(t *testing.T) {
	// The generated `_mda_auth.py` builds `langgraph_sdk.Auth`, and the
	// TypeScript stack injects `@langchain/langgraph-sdk`, so the Python
	// manifest must inject `langgraph-sdk` explicitly for parity.
	if !depsTestHas(pythonManaged, "langgraph-sdk") {
		t.Error("pythonManaged lacks langgraph-sdk")
	}
	if !depsTestHas(pythonManaged, "langgraph-prebuilt") {
		t.Error("pythonManaged lacks langgraph-prebuilt")
	}
	if !depsTestHas(typescriptManaged, "@langchain/langgraph-sdk") {
		t.Error("typescriptManaged lacks @langchain/langgraph-sdk")
	}
}

func TestDevServerCliIsInjectedForLocalDev(t *testing.T) {
	if !depsTestHas(localDevDependencies(Python), "langgraph-cli[inmem]") {
		t.Error("python local dev lacks langgraph-cli[inmem]")
	}
	// Thread state keeps interrupt `response_schema` from langgraph-api 0.16.
	if !slices.Contains(localDevDependencies(Python), Dependency{Name: "langgraph-api", Version: ">=0.16.0"}) {
		t.Error("python local dev lacks langgraph-api>=0.16.0")
	}
	if !depsTestHas(localDevDependencies(TypeScript), "@langchain/langgraph-cli") {
		t.Error("typescript local dev lacks @langchain/langgraph-cli")
	}
}

func TestTypescriptDevServerCliUsesACompatibleRange(t *testing.T) {
	if got := depsTestFind(t, typescriptLocalDev, "@langchain/langgraph-cli").Version; got != "^1.7.0" {
		t.Fatalf("@langchain/langgraph-cli = %q", got)
	}
}

func TestLanggraphStackUsesServerCompatibleFloors(t *testing.T) {
	// Host JS graphs load these from the deploy npm tree. The generated
	// lockfile records a concrete compatible resolution for these floors.
	langgraph := depsTestFind(t, typescriptManaged, "@langchain/langgraph")
	checkpoint := depsTestFind(t, typescriptManaged, "@langchain/langgraph-checkpoint")
	sdk := depsTestFind(t, typescriptManaged, "@langchain/langgraph-sdk")
	if langgraph.Version != "^1.4.18" {
		t.Errorf("langgraph = %q", langgraph.Version)
	}
	if checkpoint.Version != "^1.1.3" {
		t.Errorf("checkpoint = %q", checkpoint.Version)
	}
	if sdk.Version != "^1.13.0" {
		t.Errorf("sdk = %q", sdk.Version)
	}
}

func TestProviderInferredFromExplicitPrefix(t *testing.T) {
	if got := depsTestProviderName("openai:gpt-5.5", TypeScript); got != "@langchain/openai" {
		t.Errorf("openai:gpt-5.5 -> %q", got)
	}
	if got := depsTestProviderName("anthropic:claude-x", Python); got != "langchain-anthropic" {
		t.Errorf("anthropic:claude-x -> %q", got)
	}
}

func TestLangsmithProviderUsesOpenaiIntegrationPackages(t *testing.T) {
	got := []string{
		depsTestProviderName("langsmith:moonshotai/kimi-k3", TypeScript),
		depsTestProviderName("langsmith:moonshotai/kimi-k3", Python),
	}
	if want := []string{"@langchain/openai", "langchain-openai"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestProviderInferredFromBareModelName(t *testing.T) {
	if got := depsTestProviderName("gpt-5.5", TypeScript); got != "@langchain/openai" {
		t.Errorf("gpt-5.5 -> %q", got)
	}
	if got := depsTestProviderName("claude-sonnet-4-5", Python); got != "langchain-anthropic" {
		t.Errorf("claude-sonnet-4-5 -> %q", got)
	}
	if got := depsTestProviderName("gemini-2.0-flash", TypeScript); got != "@langchain/google-vertexai" {
		t.Errorf("gemini-2.0-flash -> %q", got)
	}
}

func TestProviderAliasesResolveToTheSamePackage(t *testing.T) {
	// Python-style underscore spelling resolves identically to the
	// hyphenated JS spelling.
	if got := depsTestProviderName("google_genai:gemini-2.0", Python); got != "langchain-google-genai" {
		t.Errorf("google_genai:gemini-2.0 -> %q", got)
	}
	if got := depsTestProviderName("mistral:mistral-large", TypeScript); got != "@langchain/mistralai" {
		t.Errorf("mistral:mistral-large -> %q", got)
	}
}

func TestManagedStackIncludesBuiltinConnectorAdapter(t *testing.T) {
	if !slices.Contains(managedDependencies(TypeScript), Dependency{Name: "@langchain/mcp-adapters", Version: "^2.0.0"}) {
		t.Error("typescript stack lacks @langchain/mcp-adapters ^2.0.0")
	}
	python := managedDependencies(Python)
	for _, want := range []Dependency{
		{Name: "langchain[mcp]", Version: ">=1.4.6,<2"},
		{Name: "fastmcp", Version: ">=4.0.10,<5"},
		{Name: "mcp", Version: ">=2.2.0,<3"},
	} {
		if !slices.Contains(python, want) {
			t.Errorf("python stack lacks %s%s", want.Name, want.Version)
		}
	}
	if depsTestHas(python, "langchain-mcp-adapters") {
		t.Error("python stack lists langchain-mcp-adapters")
	}
}

func TestManagedTypescriptStackIncludesUuidForTriggerThreadIds(t *testing.T) {
	if !slices.Contains(managedDependencies(TypeScript), Dependency{Name: "uuid", Version: "^13.0.2"}) {
		t.Fatal("typescript stack lacks uuid ^13.0.2")
	}
}

func TestUnknownProviderYieldsNoDependency(t *testing.T) {
	if dep, ok := providerDependencyForModel("acme-llm-2", TypeScript); ok {
		t.Errorf("acme-llm-2 -> %v", dep)
	}
	// An unknown prefix is not stripped, and the full string doesn't infer.
	if dep, ok := providerDependencyForModel("acme:super-model", Python); ok {
		t.Errorf("acme:super-model -> %v", dep)
	}
}

func TestRequiredApiKeyEnvResolvesForKeyedProviders(t *testing.T) {
	for _, tc := range []struct{ model, want string }{
		{"openai:gpt-5.5", "OPENAI_API_KEY"},
		{"gpt-5.5", "OPENAI_API_KEY"},
		{"claude-sonnet-4-5", "ANTHROPIC_API_KEY"},
		{"groq:llama-3.1", "GROQ_API_KEY"},
		{"mistral:mistral-large", "MISTRAL_API_KEY"},
	} {
		if got := depsTestRequiredAPIKeyEnv(tc.model); got != tc.want {
			t.Errorf("%s -> %q, want %q", tc.model, got, tc.want)
		}
	}
}

func TestRequiredApiKeyEnvIsNoneForCredentialOrKeylessProviders(t *testing.T) {
	// Bedrock (AWS credentials), Vertex AI (ADC), and Ollama (local) have
	// no single API-key env var to pre-flight.
	for _, model := range []string{"amazon.titan-text", "gemini-2.0-flash", "ollama:llama3"} {
		if _, ok := providerForModel(model); !ok {
			t.Errorf("%s has no provider", model)
		}
		if got := depsTestRequiredAPIKeyEnv(model); got != "" {
			t.Errorf("%s -> %q, want none", model, got)
		}
	}
}

func TestRequiredApiKeyEnvIsNoneForUnknownProvider(t *testing.T) {
	for _, model := range []string{"acme-llm-2", "acme:super-model"} {
		if got := depsTestRequiredAPIKeyEnv(model); got != "" {
			t.Errorf("%s -> %q, want none", model, got)
		}
	}
}

// depsTestRustDependency matches a `Dependency { name: "..", version: ".." }`
// literal in the Rust source.
const depsTestRustDependency = `Dependency\s*\{\s*name:\s*"([^"]*)",\s*version:\s*"([^"]*)",?\s*\}`

// depsTestRustTables is the dependency tables parsed out of dependencies.rs.
type depsTestRustTables struct {
	// consts is every `const NAME: Dependency`.
	consts map[string]Dependency
	// slices is every `const NAME: &[Dependency]`, with references to consts
	// resolved.
	slices map[string][]Dependency
	// browser is the arrays `browser_dependencies` returns, by language.
	browser   map[string][]Dependency
	providers []modelProvider
}

// depsTestRustList resolves the body of a Rust `&[...]` of dependencies: each
// element is a `Dependency { .. }` literal or the name of a const.
func depsTestRustList(t *testing.T, body string, consts map[string]Dependency) []Dependency {
	t.Helper()
	element := regexp.MustCompile(depsTestRustDependency + `|\b([A-Z][A-Z0-9_]*)\b`)
	var deps []Dependency
	for _, match := range element.FindAllStringSubmatch(body, -1) {
		if match[3] == "" {
			deps = append(deps, Dependency{Name: match[1], Version: match[2]})
			continue
		}
		dep, ok := consts[match[3]]
		if !ok {
			t.Fatalf("dependencies.rs lists %s, which is not a `const %s: Dependency`", match[3], match[3])
		}
		deps = append(deps, dep)
	}
	return deps
}

func depsTestParseRustTables(t *testing.T, source string) depsTestRustTables {
	t.Helper()
	// Drop comment lines and the unit tests, so neither prose nor test code
	// is read as a table.
	if index := strings.Index(source, "#[cfg(test)]"); index >= 0 {
		source = source[:index]
	}
	var code []string
	for _, line := range strings.Split(source, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), "//") {
			code = append(code, line)
		}
	}
	source = strings.Join(code, "\n")

	tables := depsTestRustTables{
		consts:  map[string]Dependency{},
		slices:  map[string][]Dependency{},
		browser: map[string][]Dependency{},
	}
	single := regexp.MustCompile(`const ([A-Z0-9_]+): Dependency = ` + depsTestRustDependency + `;`)
	for _, match := range single.FindAllStringSubmatch(source, -1) {
		tables.consts[match[1]] = Dependency{Name: match[2], Version: match[3]}
	}
	list := regexp.MustCompile(`(?s)const ([A-Z0-9_]+): &\[Dependency\] = &\[(.*?)\];`)
	for _, match := range list.FindAllStringSubmatch(source, -1) {
		tables.slices[match[1]] = depsTestRustList(t, match[2], tables.consts)
	}

	browser := regexp.MustCompile(`(?s)pub fn browser_dependencies\(.*?\n\}`).FindString(source)
	if browser == "" {
		t.Fatal("dependencies.rs has no browser_dependencies function")
	}
	arm := regexp.MustCompile(`Language::(\w+) => &\[([^\]]*)\]`)
	for _, match := range arm.FindAllStringSubmatch(browser, -1) {
		tables.browser[match[1]] = depsTestRustList(t, match[2], tables.consts)
	}

	registry := regexp.MustCompile(`(?s)const MODEL_PROVIDERS: &\[ModelProvider\] = &\[(.*?)\n\];`).FindStringSubmatch(source)
	if registry == nil {
		t.Fatal("dependencies.rs has no MODEL_PROVIDERS table")
	}
	provider := regexp.MustCompile(`(?s)ModelProvider\s*\{\s*keys:\s*&\[(.*?)\],\s*npm:\s*` + depsTestRustDependency +
		`,\s*pypi:\s*` + depsTestRustDependency + `,\s*api_key_env:\s*(?:None|Some\("([^"]*)"\)),?\s*\}`)
	quoted := regexp.MustCompile(`"([^"]*)"`)
	for _, match := range provider.FindAllStringSubmatch(registry[1], -1) {
		var keys []string
		for _, key := range quoted.FindAllStringSubmatch(match[1], -1) {
			keys = append(keys, key[1])
		}
		tables.providers = append(tables.providers, modelProvider{
			keys:      keys,
			npm:       Dependency{Name: match[2], Version: match[3]},
			pypi:      Dependency{Name: match[4], Version: match[5]},
			apiKeyEnv: match[6],
		})
	}
	// Every entry of the registry must have been understood.
	if got, want := len(tables.providers), strings.Count(registry[1], "ModelProvider {"); got != want {
		t.Fatalf("parsed %d of the %d MODEL_PROVIDERS entries in dependencies.rs", got, want)
	}
	return tables
}

// The dependency tables are the Rust crate's, entry for entry and in the same
// order. This holds them together while both CLIs live in the monorepo: a
// version bump in dependencies.rs fails here until dependencies.go follows.
// Outside it (the exported Go module) there is nothing to compare against.
func TestDependencyTablesMatchRustCrate(t *testing.T) {
	path := filepath.Join(depsTestSDKRoot, "crates", "mda", "src", "dependencies.rs")
	contents, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		t.Skip("the Rust mda crate is not in this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	rust := depsTestParseRustTables(t, string(contents))

	rustConst := func(name string) []Dependency {
		dep, ok := rust.consts[name]
		if !ok {
			t.Errorf("dependencies.rs has no `const %s: Dependency`", name)
			return nil
		}
		return []Dependency{dep}
	}
	rustSlice := func(name string) []Dependency {
		deps, ok := rust.slices[name]
		if !ok {
			t.Errorf("dependencies.rs has no `const %s: &[Dependency]`", name)
		}
		return deps
	}
	rustBrowser := func(language string) []Dependency {
		deps, ok := rust.browser[language]
		if !ok {
			t.Errorf("browser_dependencies in dependencies.rs has no Language::%s arm", language)
		}
		return deps
	}

	for _, table := range []struct {
		goName, rustName string
		ours, theirs     []Dependency
	}{
		{"typescriptManaged", "TYPESCRIPT_MANAGED", typescriptManaged, rustSlice("TYPESCRIPT_MANAGED")},
		{"pythonManaged", "PYTHON_MANAGED", pythonManaged, rustSlice("PYTHON_MANAGED")},
		{"typescriptBrowser", "browser_dependencies(Language::TypeScript)", typescriptBrowser, rustBrowser("TypeScript")},
		{"pythonBrowser", "browser_dependencies(Language::Python)", pythonBrowser, rustBrowser("Python")},
		{"typescriptLocalDev", "TYPESCRIPT_LOCAL_DEV", typescriptLocalDev, rustSlice("TYPESCRIPT_LOCAL_DEV")},
		{"pythonLocalDev", "PYTHON_LOCAL_DEV", pythonLocalDev, rustSlice("PYTHON_LOCAL_DEV")},
		{"pythonThreadProgram", "PYTHON_THREAD_PROGRAM", []Dependency{pythonThreadProgram}, rustConst("PYTHON_THREAD_PROGRAM")},
	} {
		if len(table.theirs) == 0 {
			t.Errorf("%s in dependencies.rs is empty or was not parsed", table.rustName)
			continue
		}
		if !slices.Equal(table.ours, table.theirs) {
			t.Errorf("%s differs from %s in dependencies.rs; update dependencies.go\n  go:   %v\n  rust: %v",
				table.goName, table.rustName, table.ours, table.theirs)
		}
	}

	if got, want := userRuntimePackage, regexp.MustCompile(`const USER_RUNTIME_PACKAGE: &str = "([^"]*)";`).FindStringSubmatch(string(contents)); want == nil || got != want[1] {
		t.Errorf("userRuntimePackage = %q, dependencies.rs has %v", got, want)
	}

	if len(rust.providers) == 0 {
		t.Fatal("no MODEL_PROVIDERS entries were parsed from dependencies.rs")
	}
	if len(modelProviders) != len(rust.providers) {
		t.Errorf("modelProviders has %d entries, MODEL_PROVIDERS in dependencies.rs has %d; update dependencies.go",
			len(modelProviders), len(rust.providers))
	}
	for index := 0; index < min(len(modelProviders), len(rust.providers)); index++ {
		ours, theirs := modelProviders[index], rust.providers[index]
		if !slices.Equal(ours.keys, theirs.keys) || ours.npm != theirs.npm || ours.pypi != theirs.pypi || ours.apiKeyEnv != theirs.apiKeyEnv {
			t.Errorf("modelProviders[%d] differs from MODEL_PROVIDERS in dependencies.rs; update dependencies.go\n  go:   %+v\n  rust: %+v",
				index, ours, theirs)
		}
	}
}

func TestUserManifestOnlyListsManagedDeepagents(t *testing.T) {
	if got := PackageJSONEntries(0, "1.2.3"); got != `"managed-deepagents": "1.2.3"` {
		t.Errorf("package.json entry = %s", got)
	}
	if got := PyprojectEntries(0, "1.2.3"); got != `"managed-deepagents==1.2.3"` {
		t.Errorf("pyproject entry = %s", got)
	}
}

func TestUserManagedDeepagentsIsPinnedToTheRuntimePackageVersion(t *testing.T) {
	if got := PackageJSONEntries(4, "0.0.3-dev.22"); got != `    "managed-deepagents": "0.0.3-dev.22"` {
		t.Errorf("package.json entry = %q", got)
	}
	if got := PyprojectEntries(4, "0.0.3-dev.22"); got != `    "managed-deepagents==0.0.3-dev.22"` {
		t.Errorf("pyproject entry = %q", got)
	}
}

func TestPackageJsonEntriesComposeIntoValidJson(t *testing.T) {
	manifest := "{\n  \"dependencies\": {\n" + PackageJSONEntries(4, "1.2.3") + "\n  }\n}"
	var value struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(manifest), &value); err != nil {
		t.Fatal(err)
	}
	if got := value.Dependencies["managed-deepagents"]; got != "1.2.3" {
		t.Errorf("managed-deepagents = %q", got)
	}
}

func TestDeployModelAPIKeyRequirement(t *testing.T) {
	unresolved := ModelAPIKeyRequirement{Kind: ModelKeyUnresolvedLangsmithProvider}
	workspace := func(secret string) ModelAPIKeyRequirement {
		return ModelAPIKeyRequirement{Kind: ModelKeyWorkspaceProviderSecret, Secret: secret}
	}
	deployment := func(secret string) ModelAPIKeyRequirement {
		return ModelAPIKeyRequirement{Kind: ModelKeyDeploymentSecret, Secret: secret}
	}
	for _, tc := range []struct {
		name, model string
		want        ModelAPIKeyRequirement
	}{
		{"skips the exact keyless model", "langsmith:moonshotai/kimi-k3", ModelAPIKeyRequirement{Kind: ModelKeyNoPreflight}},
		{"rejects unqualified gateway model", "langsmith:kimi-k3", unresolved},
		{"rejects empty gateway model", "langsmith:openai/", unresolved},
		{"rejects keyless model case variants", "langsmith:moonshotai/Kimi-K3", unresolved},
		{"rejects other models from the keyless provider", "langsmith:moonshotai/other-model", unresolved},
		{"resolves slash gateway provider", "langsmith:openai/gpt-5.5", workspace("OPENAI_API_KEY")},
		{"direct openai", "openai:gpt-5.5", deployment("OPENAI_API_KEY")},
		{"direct anthropic", "anthropic:claude-sonnet-4-5", deployment("ANTHROPIC_API_KEY")},
		{"direct cohere", "cohere:command-r", deployment("COHERE_API_KEY")},
		{"resolves baseten gateway provider", "langsmith:baseten/zai-org/GLM-5.2", workspace("BASETEN_API_KEY")},
		{"resolves gemini gateway provider", "langsmith:gemini/gemini-3.6-flash", workspace("GOOGLE_API_KEY")},
		{"resolves vertex gateway provider", "langsmith:vertex/gemini-3.1-pro", workspace("VERTEX_SERVICE_ACCOUNT_JSON")},
		{"rejects colon gateway provider", "langsmith:anthropic:claude-sonnet-4-5", unresolved},
		{"rejects unknown gateway provider", "langsmith:acme/model", unresolved},
		{"resolves bedrock gateway provider", "langsmith:bedrock/amazon.nova", workspace("AWS_BEARER_TOKEN_BEDROCK")},
	} {
		if got := DeployModelAPIKeyRequirement(tc.model); got != tc.want {
			t.Errorf("%s: %s -> %+v, want %+v", tc.name, tc.model, got, tc.want)
		}
	}
}

func TestProviderApiKeyEnvsCoversRegistryKeys(t *testing.T) {
	names := ProviderAPIKeyEnvs()
	for _, expected := range []string{
		"ANTHROPIC_API_KEY", "COHERE_API_KEY", "DEEPSEEK_API_KEY", "FIREWORKS_API_KEY", "GOOGLE_API_KEY",
		"GROQ_API_KEY", "MISTRAL_API_KEY", "OPENAI_API_KEY", "PPLX_API_KEY", "TOGETHER_AI_API_KEY", "XAI_API_KEY",
	} {
		if !slices.Contains(names, expected) {
			t.Errorf("missing %s in %v", expected, names)
		}
	}
	if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("names are not sorted and distinct: %v", names)
	}
}
