package mda

// Port of the unit tests in crates/mda/src/compile/requirements.rs.
//
// Not ported: install_python_emit_deps_uses_uv_for_pipless_interpreter, which
// installs pydantic from the package index.

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func reqTestWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func reqTestMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func reqTestExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// reqTestBuildDir is an empty `build` directory under a fresh temp root.
func reqTestBuildDir(t *testing.T) (root, outDir string) {
	t.Helper()
	root = t.TempDir()
	outDir = filepath.Join(root, "build")
	reqTestMkdir(t, outDir)
	return root, outDir
}

// reqTestPythonProject is a Python project holding only `agent.py`, and its
// (existing, empty) build directory.
func reqTestPythonProject(t *testing.T) (project *Project, outDir string) {
	t.Helper()
	root := t.TempDir()
	reqTestWrite(t, filepath.Join(root, "agent.py"), "agent = {}\n")
	outDir = filepath.Join(root, "build")
	reqTestMkdir(t, outDir)
	return &Project{Root: root, Language: Python, AgentFile: "agent.py", Files: []string{"agent.py"}}, outDir
}

func reqTestFingerprint(t *testing.T, fingerprint string, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	return fingerprint
}

func reqTestWantStrings(t *testing.T, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func reqTestWantErrorContains(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("succeeded, want an error containing %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("unexpected error: %v (want it to contain %q)", err, want)
	}
}

func reqTestExpectedMcpConnectionEntry() []McpConnectionEntry {
	return []McpConnectionEntry{{
		ConnectorName: "mcp",
		ServerName:    "notion",
		URL:           "https://mcp.notion.com/mcp",
		Slug:          "notion",
		OwnerPolicy:   "user",
	}}
}

// The agent's entry, then a subagent-only Linear definition's.
func reqTestExpectedEntriesWithSubagentConnector() []McpConnectionEntry {
	return append(reqTestExpectedMcpConnectionEntry(), McpConnectionEntry{
		ConnectorName: "issue_triager_subagent_mcp",
		ServerName:    "linear",
		URL:           "https://mcp.linear.app/mcp",
		Slug:          "linear",
		OwnerPolicy:   "user",
	})
}

// reqTestRunMcpConnectionScript runs an emit script in a fresh directory that
// holds the given connectors module, and loads what it wrote.
func reqTestRunMcpConnectionScript(t *testing.T, program, connectorsFile, connectors, scriptFile, script string) []McpConnectionEntry {
	t.Helper()
	outDir := t.TempDir()
	reqTestWrite(t, filepath.Join(outDir, connectorsFile), connectors)
	reqTestWrite(t, filepath.Join(outDir, scriptFile), script)
	command := exec.Command(program, scriptFile)
	command.Dir = outDir
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("%s emitter failed: %v\n%s", program, err, output)
	}
	entries, err := LoadMcpConnectionEntries(outDir)
	if err != nil {
		t.Fatal(err)
	}
	return entries
}

func reqTestRunTypescriptMcpConnectionScript(t *testing.T, serverKey, subagentConnectors string) []McpConnectionEntry {
	t.Helper()
	if !probeVersion(nodeProgram()) {
		t.Skip("node is not available")
	}
	connectors := `export const connectors = [{
  kind: "mcp_servers",
  name: "mcp",
  __SERVER_KEY__: {
    notion: {
      url: "https://mcp.notion.com/mcp",
      connection: { slug: "notion", owner: { type: "user" } },
    },
  },
}];
export const subagentConnectors = [__SUBAGENT_CONNECTORS__];
`
	connectors = strings.ReplaceAll(connectors, "__SERVER_KEY__", serverKey)
	connectors = strings.ReplaceAll(connectors, "__SUBAGENT_CONNECTORS__", subagentConnectors)
	script := strings.ReplaceAll(emitScript("mcp_connections.mts"), "./_mda_connectors.ts", "./_mda_connectors.mjs")
	return reqTestRunMcpConnectionScript(t, nodeProgram(),
		"_mda_connectors.mjs", connectors, "_mda_emit_mcp_connections.mjs", script)
}

func reqTestRunPythonMcpConnectionScript(t *testing.T, serverKey, subagentConnectors string) []McpConnectionEntry {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
	connectors := `from types import SimpleNamespace

connectors = [
    SimpleNamespace(
        kind="mcp_servers",
        name="mcp",
        config={
            "__SERVER_KEY__": {
                "notion": {
                    "url": "https://mcp.notion.com/mcp",
                    "connection": SimpleNamespace(
                        slug="notion",
                        owner={"type": "user"},
                    ),
                },
            },
        },
    ),
]
subagent_connectors = [__SUBAGENT_CONNECTORS__]
`
	connectors = strings.ReplaceAll(connectors, "__SERVER_KEY__", serverKey)
	connectors = strings.ReplaceAll(connectors, "__SUBAGENT_CONNECTORS__", subagentConnectors)
	return reqTestRunMcpConnectionScript(t, python3Program(),
		"_mda_connectors.py", connectors, "_mda_emit_mcp_connections.py", emitScript("mcp_connections.py"))
}

func reqTestWantEntries(t *testing.T, got, want []McpConnectionEntry) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("entries = %+v, want %+v", got, want)
	}
}

func TestTypescriptMcpConnectionEmitReadsNormalizedServers(t *testing.T) {
	reqTestWantEntries(t,
		reqTestRunTypescriptMcpConnectionScript(t, "servers", ""),
		reqTestExpectedMcpConnectionEntry())
}

func TestPythonMcpConnectionEmitReadsNormalizedServers(t *testing.T) {
	reqTestWantEntries(t,
		reqTestRunPythonMcpConnectionScript(t, "servers", ""),
		reqTestExpectedMcpConnectionEntry())
}

func TestTypescriptMcpConnectionEmitReadsSubagentConnectors(t *testing.T) {
	subagent := `{
  kind: "mcp_servers",
  name: "issue_triager_subagent_mcp",
  servers: {
    linear: {
      url: "https://mcp.linear.app/mcp",
      connection: { slug: "linear", owner: { type: "user" } },
    },
  },
}`
	reqTestWantEntries(t,
		reqTestRunTypescriptMcpConnectionScript(t, "servers", subagent),
		reqTestExpectedEntriesWithSubagentConnector())
}

func TestPythonMcpConnectionEmitReadsSubagentConnectors(t *testing.T) {
	subagent := `SimpleNamespace(
        kind="mcp_servers",
        name="issue_triager_subagent_mcp",
        config={
            "servers": {
                "linear": {
                    "url": "https://mcp.linear.app/mcp",
                    "connection": SimpleNamespace(slug="linear", owner={"type": "user"}),
                },
            },
        },
    )`
	reqTestWantEntries(t,
		reqTestRunPythonMcpConnectionScript(t, "servers", subagent),
		reqTestExpectedEntriesWithSubagentConnector())
}

func TestLinksVendoredRuntimeIntoNodeModulesForEmit(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestWrite(t, filepath.Join(outDir, "__runtime__", "package.json"), "{}\n")

	if err := ensureVendoredRuntimeNodeLink(outDir); err != nil {
		t.Fatal(err)
	}

	link := filepath.Join(outDir, "node_modules", "managed-deepagents")
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%s is not a symlink (mode %v)", link, info.Mode())
	}
	if !isRegularFile(filepath.Join(link, "package.json")) {
		t.Errorf("%s does not resolve to the vendored runtime", link)
	}
}

func TestLeavesExistingInstalledManagedDeepagentsDirectory(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestMkdir(t, filepath.Join(outDir, "__runtime__"))
	installed := filepath.Join(outDir, "node_modules", "managed-deepagents")
	reqTestWrite(t, filepath.Join(installed, "marker"), "installed\n")

	if err := ensureVendoredRuntimeNodeLink(outDir); err != nil {
		t.Fatal(err)
	}

	contents, err := os.ReadFile(filepath.Join(installed, "marker"))
	if err != nil {
		t.Fatal(err)
	}
	if string(contents) != "installed\n" {
		t.Errorf("marker = %q, want %q", contents, "installed\n")
	}
}

func TestInstallTypescriptBuildDepsRequiresLockfile(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestWrite(t, filepath.Join(outDir, "package.json"), "{\"name\":\"x\"}\n")
	err := installTypeScriptBuildDeps(context.Background(), outDir)
	reqTestWantErrorContains(t, err, "package-lock.json")
}

func TestInstallPythonEmitDepsRequiresVendoredRuntime(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	err := installPythonEmitDeps(context.Background(), outDir, "python3")
	reqTestWantErrorContains(t, err, "missing vendored runtime")
}

func TestInstallTypescriptBuildDepsSkipsWhenStampMatches(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestMkdir(t, filepath.Join(outDir, "node_modules"))
	// Unparseable manifests: any real npm run would fail the test.
	reqTestWrite(t, filepath.Join(outDir, "package.json"), "not json\n")
	reqTestWrite(t, filepath.Join(outDir, "package-lock.json"), "not json\n")
	stamp := filepath.Join(outDir, "node_modules", typescriptEmitStamp)
	fingerprint, err := typescriptEmitFingerprint(outDir)
	if err := writeStamp(stamp, reqTestFingerprint(t, fingerprint, err)); err != nil {
		t.Fatal(err)
	}
	reqTestWrite(t, localTsxCLI(outDir), "")

	if err := installTypeScriptBuildDeps(context.Background(), outDir); err != nil {
		t.Fatal(err)
	}
}

func TestTypescriptEmitDepsAreNotReadyOnceTsxIsPruned(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestMkdir(t, filepath.Join(outDir, "node_modules"))
	reqTestWrite(t, filepath.Join(outDir, "package.json"), "{}\n")
	reqTestWrite(t, filepath.Join(outDir, "package-lock.json"), "{}\n")
	stamp := filepath.Join(outDir, "node_modules", typescriptEmitStamp)
	fingerprint, err := typescriptEmitFingerprint(outDir)
	if err := writeStamp(stamp, reqTestFingerprint(t, fingerprint, err)); err != nil {
		t.Fatal(err)
	}

	// A matching stamp without tsx is what `mda dev`'s plain install leaves.
	ready, err := typescriptEmitDepsReady(outDir, stamp)
	if err != nil {
		t.Fatal(err)
	}
	if ready {
		t.Error("emit deps are ready without tsx")
	}

	reqTestWrite(t, localTsxCLI(outDir), "")
	ready, err = typescriptEmitDepsReady(outDir, stamp)
	if err != nil {
		t.Fatal(err)
	}
	if !ready {
		t.Error("emit deps are not ready with tsx and a matching stamp")
	}
}

func TestTypescriptEmitFingerprintTracksLockfile(t *testing.T) {
	root := t.TempDir()
	reqTestWrite(t, filepath.Join(root, "package.json"), "{}\n")
	reqTestWrite(t, filepath.Join(root, "package-lock.json"), "{\"a\":1}\n")
	fingerprint, err := typescriptEmitFingerprint(root)
	first := reqTestFingerprint(t, fingerprint, err)
	reqTestWrite(t, filepath.Join(root, "package-lock.json"), "{\"a\":2}\n")
	fingerprint, err = typescriptEmitFingerprint(root)
	if first == reqTestFingerprint(t, fingerprint, err) {
		t.Error("the fingerprint did not change with the lockfile")
	}
}

func TestInstallPythonEmitDepsSkipsWhenStampMatches(t *testing.T) {
	root, outDir := reqTestBuildDir(t)
	reqTestWrite(t, filepath.Join(outDir, "__runtime__", "pyproject.toml"), "[project]\n")
	// A missing interpreter: any real install attempt would fail the test.
	python := filepath.Join(root, "missing", "python")
	site := filepath.Join(outDir, pythonEmitSiteDir)
	reqTestMkdir(t, filepath.Join(site, "pydantic"))
	fingerprint, err := pythonEmitFingerprint(outDir, python)
	if err := writeStamp(filepath.Join(site, pythonEmitStamp), reqTestFingerprint(t, fingerprint, err)); err != nil {
		t.Fatal(err)
	}

	if err := installPythonEmitDeps(context.Background(), outDir, python); err != nil {
		t.Fatal(err)
	}
	if !isDirectory(filepath.Join(site, "pydantic")) {
		t.Error("the installed site was cleared despite a matching stamp")
	}
}

func TestInstallPythonEmitDepsClearsAStaleSiteBeforeReinstalling(t *testing.T) {
	root, outDir := reqTestBuildDir(t)
	reqTestWrite(t, filepath.Join(outDir, "__runtime__", "pyproject.toml"), "[project]\n")
	site := filepath.Join(outDir, pythonEmitSiteDir)
	reqTestMkdir(t, filepath.Join(site, "pydantic"))
	reqTestWrite(t, filepath.Join(site, pythonEmitStamp), "stale\n")

	// The install itself fails (no such interpreter); the stale tree must
	// already be gone so `--target` cannot keep old packages.
	python := filepath.Join(root, "missing", "python")
	if err := installPythonEmitDeps(context.Background(), outDir, python); err == nil {
		t.Fatal("the install succeeded with a missing interpreter")
	}
	if reqTestExists(filepath.Join(site, "pydantic")) {
		t.Error("the stale package survived")
	}
	if reqTestExists(filepath.Join(site, pythonEmitStamp)) {
		t.Error("the stale stamp survived")
	}
}

func TestPythonEmitFingerprintTracksInterpreterAndRuntimeManifest(t *testing.T) {
	root := t.TempDir()
	pyproject := filepath.Join(root, "__runtime__", "pyproject.toml")
	reqTestWrite(t, pyproject, "[project]\n")
	fingerprint, err := pythonEmitFingerprint(root, "/a/python")
	base := reqTestFingerprint(t, fingerprint, err)
	fingerprint, err = pythonEmitFingerprint(root, "/b/python")
	if base == reqTestFingerprint(t, fingerprint, err) {
		t.Error("the fingerprint did not change with the interpreter")
	}
	reqTestWrite(t, pyproject, "[project]\ndependencies = [\"pydantic\"]\n")
	fingerprint, err = pythonEmitFingerprint(root, "/a/python")
	if base == reqTestFingerprint(t, fingerprint, err) {
		t.Error("the fingerprint did not change with the runtime manifest")
	}
}

func TestPythonEmitFingerprintTracksAVenvRebuiltOnAnotherPython(t *testing.T) {
	root, outDir := reqTestBuildDir(t)
	reqTestWrite(t, filepath.Join(outDir, "__runtime__", "pyproject.toml"), "[project]\n")
	venv := filepath.Join(root, ".venv")
	python := filepath.Join(venv, "bin", "python")
	reqTestWrite(t, python, "")

	reqTestWrite(t, filepath.Join(venv, "pyvenv.cfg"), "version_info = 3.11.9\n")
	fingerprint, err := pythonEmitFingerprint(outDir, python)
	before := reqTestFingerprint(t, fingerprint, err)
	// Same `bin/python` path, different interpreter underneath.
	reqTestWrite(t, filepath.Join(venv, "pyvenv.cfg"), "version_info = 3.12.4\n")
	fingerprint, err = pythonEmitFingerprint(outDir, python)
	if before == reqTestFingerprint(t, fingerprint, err) {
		t.Error("the fingerprint did not change with pyvenv.cfg")
	}
}

func TestPythonEmitFingerprintFollowsTheInterpreterSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("interpreter symlinks are a Unix venv layout")
	}
	root, outDir := reqTestBuildDir(t)
	reqTestMkdir(t, filepath.Join(outDir, "__runtime__"))
	bin := filepath.Join(root, ".venv", "bin")
	reqTestMkdir(t, bin)
	for _, version := range []string{"python3.11", "python3.12"} {
		reqTestWrite(t, filepath.Join(root, version), "")
	}
	python := filepath.Join(bin, "python")

	if err := os.Symlink(filepath.Join(root, "python3.11"), python); err != nil {
		t.Fatal(err)
	}
	fingerprint, err := pythonEmitFingerprint(outDir, python)
	before := reqTestFingerprint(t, fingerprint, err)
	if err := os.Remove(python); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "python3.12"), python); err != nil {
		t.Fatal(err)
	}
	fingerprint, err = pythonEmitFingerprint(outDir, python)
	if before == reqTestFingerprint(t, fingerprint, err) {
		t.Error("the fingerprint did not change with the symlink target")
	}
}

func TestPreferUvOnlyWhenPythonPipIsUnavailable(t *testing.T) {
	cases := []struct{ pip, uv, want bool }{
		{true, true, false},
		{true, false, false},
		{false, true, true},
		{false, false, false},
	}
	for _, tc := range cases {
		if got := preferUvForPythonEmitInstall(tc.pip, tc.uv); got != tc.want {
			t.Errorf("preferUvForPythonEmitInstall(%v, %v) = %v, want %v", tc.pip, tc.uv, got, tc.want)
		}
	}
}

func TestPythonEmitInstallCommandUsesUvWithoutPythonPip(t *testing.T) {
	program, args := pythonEmitInstallCommand("emit-site", true, "/venv/bin/python")
	reqTestWantStrings(t, append([]string{program}, args...), []string{
		"uv",
		"pip",
		"install",
		"--quiet",
		"--python",
		"/venv/bin/python",
		"--target",
		"emit-site",
		"./__runtime__",
	})
}

func TestPythonEmitInstallCommandPrefersPythonPipWhenAvailable(t *testing.T) {
	program, args := pythonEmitInstallCommand("emit-site", false, "/venv/bin/python")
	reqTestWantStrings(t, append([]string{program}, args...), []string{
		"/venv/bin/python",
		"-m",
		"pip",
		"install",
		"--quiet",
		"--disable-pip-version-check",
		"--target",
		"emit-site",
		"./__runtime__",
	})
}

func TestPythonpathWithPrefersRuntimeBeforeEmitSite(t *testing.T) {
	_, outDir := reqTestBuildDir(t)
	reqTestMkdir(t, filepath.Join(outDir, "__runtime__"))
	reqTestMkdir(t, filepath.Join(outDir, pythonEmitSiteDir))
	joined := pythonpathWith(outDir, "")
	runtimeIndex := strings.Index(joined, "__runtime__")
	siteIndex := strings.Index(joined, pythonEmitSiteDir)
	if runtimeIndex < 0 {
		t.Fatalf("__runtime__ is not on PYTHONPATH %s", joined)
	}
	if siteIndex < 0 {
		t.Fatalf("%s is not on PYTHONPATH %s", pythonEmitSiteDir, joined)
	}
	if runtimeIndex >= siteIndex {
		t.Errorf("expected __runtime__ before %s in %s", pythonEmitSiteDir, joined)
	}
}

func TestRequiredEnvFromConnectorRequirementsDedupesAndSorts(t *testing.T) {
	requirements := ConnectorRequirements{
		"slack":  map[string]any{"requiredEnv": []any{"SLACK_SIGNING_SECRET", "SLACK_BOT_TOKEN"}},
		"notion": map[string]any{"requiredEnv": []any{"SLACK_BOT_TOKEN"}},
	}
	reqTestWantStrings(t, RequiredEnvFromConnectorRequirements(requirements),
		[]string{"SLACK_BOT_TOKEN", "SLACK_SIGNING_SECRET"})
}

func TestReferencedConnectionSlugsDedupesUserAndAgent(t *testing.T) {
	requirements := ConnectorRequirements{"mcp": map[string]any{
		"userConnections":  []any{"notion"},
		"agentConnections": []any{"docs-token", "notion"},
	}}
	reqTestWantStrings(t, ReferencedConnectionSlugs(requirements), []string{"docs-token", "notion"})
}

func TestUserConnectionsFromConnectorRequirementsDedupesAndSorts(t *testing.T) {
	requirements := ConnectorRequirements{
		"first":  map[string]any{"userConnections": []any{"tavily", "notion"}},
		"second": map[string]any{"userConnections": []any{"notion"}},
	}
	reqTestWantStrings(t, UserConnectionsFromConnectorRequirements(requirements), []string{"notion", "tavily"})
}

func TestChannelReservedAgentConnectionsAreNotWorkspaceConnections(t *testing.T) {
	// The GitHub channel's setup provides the App's installation token, so
	// deploy neither checks for it nor creates it.
	requirements := ConnectorRequirements{"mcp": map[string]any{
		"userConnections":  []any{"notion"},
		"agentConnections": []any{"mda/github-token", "mda/slack-bot-token", "docs-token"},
	}}
	reqTestWantStrings(t, ReferencedConnectionSlugs(requirements), []string{"docs-token", "notion"})
}

func TestAChannelReservedConnectionIsNotSupportedAsAUserConnection(t *testing.T) {
	requirements := ConnectorRequirements{"mcp": map[string]any{
		"userConnections": []any{"mda/github-token"},
	}}

	// It stays listed, so deploy can refuse it.
	reqTestWantStrings(t, UserConnectionsFromConnectorRequirements(requirements), []string{"mda/github-token"})
	channels := ChannelRequirements{"github": map[string]any{
		"provider":         "github",
		"agentConnections": []any{"mda/github-token"},
	}}
	provided := ChannelProvidedConnections(channels)
	if want := map[string]string{"mda/github-token": "github"}; !maps.Equal(provided, want) {
		t.Errorf("ChannelProvidedConnections = %v, want %v", provided, want)
	}
	message := ReservedUserConnectionError("mda/github-token", provided)
	for _, want := range []string{
		"not supported as a user connection yet",
		"the github channel's app",
		"{ type: \"agent\" }",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("error %q does not contain %q", message, want)
		}
	}
	// The whole namespace is reserved, provided by a channel or not.
	message = ReservedUserConnectionError("mda/acme-token", provided)
	if !strings.Contains(message, "names under mda/ are reserved") {
		t.Errorf("error %q does not say the namespace is reserved", message)
	}
	if message := ReservedUserConnectionError("notion", provided); message != "" {
		t.Errorf("notion was refused as a user connection: %s", message)
	}
}

func TestReservedAgentConnectionsNoChannelProvidesAreListed(t *testing.T) {
	connectors := ConnectorRequirements{"mcp": map[string]any{
		"agentConnections": []any{"mda/github-token", "mda/linear-token", "docs-token"},
	}}
	channels := ChannelRequirements{"linear": map[string]any{
		"provider":         "linear",
		"agentConnections": []any{"mda/linear-token"},
	}}

	reqTestWantStrings(t, UnprovidedReservedConnections(connectors, channels), []string{"mda/github-token"})
	reqTestWantStrings(t, UnprovidedReservedConnections(connectors, ChannelRequirements{}),
		[]string{"mda/github-token", "mda/linear-token"})
}

func TestConnectionOwnerPolicyForSlugReadsManifestLists(t *testing.T) {
	requirements := ConnectorRequirements{"mcp": map[string]any{
		"userConnections":  []any{"notion"},
		"agentConnections": []any{"docs-token"},
	}}
	shared := ConnectorRequirements{"mcp": map[string]any{
		"userConnections":  []any{"shared"},
		"agentConnections": []any{"shared"},
	}}
	cases := []struct {
		requirements ConnectorRequirements
		slug         string
		want         ConnectionOwnerPolicy
		ok           bool
	}{
		{requirements, "notion", OwnerUser, true},
		{requirements, "docs-token", OwnerAgent, true},
		{requirements, "missing", "", false},
		{shared, "shared", "", false},
	}
	for _, tc := range cases {
		got, ok := ConnectionOwnerPolicyForSlug(tc.requirements, tc.slug)
		if got != tc.want || ok != tc.ok {
			t.Errorf("ConnectionOwnerPolicyForSlug(%q) = %q, %v; want %q, %v", tc.slug, got, ok, tc.want, tc.ok)
		}
	}
}

func TestAgentConnectionsFromConnectorRequirementsDedupesAndSorts(t *testing.T) {
	requirements := ConnectorRequirements{
		"first":  map[string]any{"agentConnections": []any{"docs", "tavily"}},
		"second": map[string]any{"agentConnections": []any{"docs"}},
	}
	reqTestWantStrings(t, AgentConnectionsFromConnectorRequirements(requirements), []string{"docs", "tavily"})
}

func TestPythonConnectorEmitSkipsInterpreterWhenNoConnectors(t *testing.T) {
	project, outDir := reqTestPythonProject(t)
	requirements, err := EmitConnectorRequirementsForEntries(context.Background(), project, outDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(requirements) != 0 {
		t.Errorf("requirements = %v, want none", requirements)
	}
}

func TestPythonConnectorEmitUsesIsolatedVenvWhenProjectEnvMissing(t *testing.T) {
	if !uvAvailable() && !python3Available() {
		t.Skip("no uv or python3 to create an emit venv")
	}
	// An active virtualenv would be used instead of an isolated one.
	t.Setenv("VIRTUAL_ENV", "")
	project, outDir := reqTestPythonProject(t)
	err := runPythonEmit(context.Background(), project, outDir, emitConnectorRequirements)
	// The isolated emit venv is accepted, then the install fails.
	reqTestWantErrorContains(t, err, "missing vendored runtime")
	if !isDirectory(emitVenvDir(outDir)) {
		t.Errorf("expected isolated emit venv next to %s", outDir)
	}
	if reqTestExists(filepath.Join(outDir, pythonEmitVenvDir)) {
		t.Error("emit venv must not be created inside the build directory")
	}
}

func TestPythonConnectorEmitUsesProjectVenvBeforeInstalling(t *testing.T) {
	project, outDir := reqTestPythonProject(t)
	toolchainTestWriteUsableVenvInterpreter(t, filepath.Join(project.Root, ".venv"))
	err := runPythonEmit(context.Background(), project, outDir, emitConnectorRequirements)
	// The project .venv is accepted, then the install fails.
	reqTestWantErrorContains(t, err, "missing vendored runtime")
}

func TestPythonChannelEmitUsesProjectVenvBeforeInstalling(t *testing.T) {
	project, outDir := reqTestPythonProject(t)
	toolchainTestWriteUsableVenvInterpreter(t, filepath.Join(project.Root, ".venv"))
	err := runPythonEmit(context.Background(), project, outDir, emitChannelRequirements)
	// The project .venv is accepted, then the install fails.
	reqTestWantErrorContains(t, err, "missing vendored runtime")
}
