package mda

// Port of the tests in crates/mda/src/project.rs, install.rs and version.rs.

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func writeStubFile(t *testing.T, root, rel string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("// stub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustLoad(t *testing.T, root string) *Project {
	t.Helper()
	project, err := LoadProject(root)
	if err != nil {
		t.Fatal(err)
	}
	return project
}

func hasFile(project *Project, rel string) bool {
	return slices.Contains(project.Files, filepath.FromSlash(rel))
}

func canonicalTempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestIsIgnoredDirMatchesKnownDirectories(t *testing.T) {
	for _, name := range []string{"node_modules", ".git", "dist", ".venv", "venv", "__pycache__", ".pytest_cache",
		".agents", ".claude", ".cursor", ".factory", ".gemini", ".opencode"} {
		if !isIgnoredDir(filepath.Join("/proj", name)) {
			t.Errorf("%s should be ignored", name)
		}
	}
	for _, name := range []string{"src", "tools"} {
		if isIgnoredDir(filepath.Join("/proj", name)) {
			t.Errorf("%s should not be ignored", name)
		}
	}
}

func TestIsIgnoredFileMatchesSecretEnvAndOSJunk(t *testing.T) {
	for _, path := range []string{"/proj/.env", "/proj/.env.local", "/proj/.env.production", "/proj/.DS_Store",
		"/proj/skills/foo/.DS_Store", "/proj/Thumbs.db", "/proj/desktop.ini", "/proj/__pycache__/mod.pyc"} {
		if !isIgnoredFile(path) {
			t.Errorf("%s should be ignored", path)
		}
	}
	for _, path := range []string{"/proj/env.example", "/proj/package.json"} {
		if isIgnoredFile(path) {
			t.Errorf("%s should not be ignored", path)
		}
	}
}

func TestIsJunkPathSkipsOSCachesButNotSkillLayoutNames(t *testing.T) {
	for _, path := range []string{"/proj/skills/foo/__pycache__", "/proj/skills/foo/.pytest_cache"} {
		if !isJunkDir(path) {
			t.Errorf("%s should be junk", path)
		}
	}
	for _, name := range []string{"build", "dist", "evals", "memories"} {
		if isJunkDir("/proj/skills/release/" + name) {
			t.Errorf("%s should not be junk", name)
		}
	}
	if !isJunkFile("/proj/skills/foo/.DS_Store") || !isJunkFile("/proj/skills/foo/mod.pyc") {
		t.Error("OS junk and bytecode should be junk files")
	}
	if isJunkFile("/proj/skills/foo/.env") || isJunkFile("/proj/skills/release/build/steps.md") {
		t.Error(".env and ordinary files are not junk")
	}
}

func TestLoadDiscoversAgentEntryAndFiles(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"agent.ts", "tools/query-db.ts", ".env", ".env.local", ".DS_Store", "Thumbs.db"} {
		writeStubFile(t, root, rel)
	}
	project := mustLoad(t, root)
	if project.Language != TypeScript || project.AgentFile != "agent.ts" {
		t.Fatalf("%+v", project)
	}
	for _, rel := range []string{"agent.ts", "tools/query-db.ts"} {
		if !hasFile(project, rel) {
			t.Errorf("missing %s", rel)
		}
	}
	for _, rel := range []string{".env", ".env.local", ".DS_Store", "Thumbs.db"} {
		if hasFile(project, rel) {
			t.Errorf("should skip %s", rel)
		}
	}
}

func TestWithoutEnvFileDropsAnEnvFileDiscoveryKeeps(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "agent.ts")
	writeStubFile(t, root, "config/staging.env")
	project := mustLoad(t, root)
	if !hasFile(project, "config/staging.env") {
		t.Fatal("discovery should keep config/staging.env")
	}
	// An env file outside the project changes nothing.
	outside := t.TempDir()
	writeStubFile(t, outside, "staging.env")
	files := slices.Clone(project.Files)
	project = project.WithoutEnvFile(filepath.Join(outside, "staging.env"))
	if !reflect.DeepEqual(project.Files, files) {
		t.Fatalf("files changed: %v", project.Files)
	}
	if got := project.WithoutEnvFile(""); !reflect.DeepEqual(got.Files, files) {
		t.Fatalf("files changed: %v", got.Files)
	}
	project = project.WithoutEnvFile(filepath.Join(root, "config", "staging.env"))
	if hasFile(project, "config/staging.env") || !hasFile(project, "agent.ts") {
		t.Fatalf("files = %v", project.Files)
	}
}

func TestLoadSkipsOtherPackageManagerLockfiles(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "agent.ts")
	writeStubFile(t, root, "package-lock.json")
	lockfiles := []string{"pnpm-lock.yaml", "yarn.lock", "bun.lock", "bun.lockb", "npm-shrinkwrap.json"}
	for _, name := range lockfiles {
		writeStubFile(t, root, name)
	}
	project := mustLoad(t, root)
	if !hasFile(project, "package-lock.json") {
		t.Error("package-lock.json should be kept")
	}
	for _, name := range lockfiles {
		if hasFile(project, name) {
			t.Errorf("discovered foreign lockfile %s", name)
		}
	}
}

func TestLoadReturnsFilesSorted(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"agent.ts", "z.ts", "a.ts", "a/b.ts", "a.b/c.ts"} {
		writeStubFile(t, root, rel)
	}
	project := mustLoad(t, root)
	sorted := slices.Clone(project.Files)
	slices.SortFunc(sorted, comparePaths)
	if !reflect.DeepEqual(project.Files, sorted) {
		t.Fatalf("files = %v", project.Files)
	}
	// Rust orders paths by component, so a/b.ts sorts before a.b/c.ts.
	want := []string{filepath.FromSlash("a/b.ts"), filepath.FromSlash("a.b/c.ts"), "a.ts", "agent.ts", "z.ts"}
	if !reflect.DeepEqual(project.Files, want) {
		t.Fatalf("files = %v, want %v", project.Files, want)
	}
}

func TestLoadSkipsIgnoredDirectories(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"agent.ts", "node_modules/dep/index.ts", "dist/old.ts",
		"mda_evals/smoke/task/tests/answer.test.ts", "evals/smoke/task/tests/answer.test.ts", "memories/AGENTS.md"} {
		writeStubFile(t, root, rel)
	}
	project := mustLoad(t, root)
	if !reflect.DeepEqual(project.Files, []string{"agent.ts"}) {
		t.Fatalf("files = %v", project.Files)
	}
}

func TestLoadSkipsOnlyTheRootAgentsMD(t *testing.T) {
	root := t.TempDir()
	for _, rel := range []string{"agent.ts", "AGENTS.md", "tools/AGENTS.md"} {
		writeStubFile(t, root, rel)
	}
	project := mustLoad(t, root)
	if want := []string{"agent.ts", filepath.FromSlash("tools/AGENTS.md")}; !reflect.DeepEqual(project.Files, want) {
		t.Fatalf("files = %v", project.Files)
	}
}

func TestLoadDetectsPythonProjects(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "agent.py")
	writeStubFile(t, root, "tools/query_db.py")
	project := mustLoad(t, root)
	if project.Language != Python || project.AgentFile != "agent.py" {
		t.Fatalf("%+v", project)
	}
}

func TestLoadPrefersAgentTSOverAgentTSX(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "agent.ts")
	writeStubFile(t, root, "agent.tsx")
	if project := mustLoad(t, root); project.AgentFile != "agent.ts" {
		t.Fatalf("agent file = %s", project.AgentFile)
	}
}

func TestLoadRejectsEntriesForBothLanguages(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "agent.ts")
	writeStubFile(t, root, "agent.py")
	if _, err := LoadProject(root); err == nil || !strings.Contains(err.Error(), "ambiguous project") {
		t.Fatalf("err = %v", err)
	}
}

func TestValidateAuthoringPackageVersion(t *testing.T) {
	mismatch := func(t *testing.T, entry, manifest, body string, want ...string) {
		root := t.TempDir()
		writeStubFile(t, root, entry)
		if err := os.WriteFile(filepath.Join(root, manifest), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		err := ValidateAuthoringPackageVersion(mustLoad(t, root), "0.4.0")
		if len(want) == 0 {
			if err != nil {
				t.Fatalf("err = %v", err)
			}
			return
		}
		if err == nil {
			t.Fatal("expected a mismatch")
		}
		for _, fragment := range append(want, "project declares 0.3.0", "bundles 0.4.0") {
			if !strings.Contains(err.Error(), fragment) {
				t.Errorf("%q missing from %q", fragment, err)
			}
		}
	}
	t.Run("rejects typescript mismatch", func(t *testing.T) {
		mismatch(t, "agent.ts", "package.json", `{"dependencies":{"managed-deepagents":"0.3.0"}}`,
			"npm uninstall -g managed-deepagents", "npx mda <command>")
	})
	t.Run("rejects python mismatch", func(t *testing.T) {
		mismatch(t, "agent.py", "pyproject.toml", "[project]\ndependencies = [\"managed-deepagents==0.3.0\"]\n",
			"uv tool uninstall managed-deepagents", "uv run mda <command>")
	})
	t.Run("ignores ranges", func(t *testing.T) {
		mismatch(t, "agent.ts", "package.json", `{"dependencies":{"managed-deepagents":"^0.3.0"}}`)
	})
}

func TestLoadErrorsWhenNoAgentEntryExists(t *testing.T) {
	root := t.TempDir()
	writeStubFile(t, root, "index.ts")
	_, err := LoadProject(root)
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project (no agent.ts, agent.tsx, or agent.py found)") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadErrorsWhenRootIsNotADirectory(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-dir.ts")
	if err := os.WriteFile(file, []byte("// stub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadProject(file); err == nil || !strings.Contains(err.Error(), "is not a directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestLoadAndEnsureProjectDirReportAMissingProjectIdentically(t *testing.T) {
	dir := canonicalTempDir(t)
	writeStubFile(t, dir, "my-agent/agent.ts")
	_, fromLoad := LoadProject(dir)
	fromEnsure := EnsureProjectDir(dir)
	if fromLoad == nil || fromEnsure == nil || fromLoad.Error() != fromEnsure.Error() {
		t.Fatalf("load = %v, ensure = %v", fromLoad, fromEnsure)
	}
}

func TestMissingProjectHints(t *testing.T) {
	t.Run("suggests cd into the only child project", func(t *testing.T) {
		dir := canonicalTempDir(t)
		writeStubFile(t, dir, "my-agent/agent.ts")
		writeStubFile(t, dir, "notes/readme.md")
		message := notAProjectMessage(dir, dir)
		if !strings.HasSuffix(message, "\nFound a project in my-agent. Run `cd my-agent` first.") {
			t.Fatal(message)
		}
	})
	t.Run("spells the child absolutely outside the working directory", func(t *testing.T) {
		dir := canonicalTempDir(t)
		writeStubFile(t, dir, "my-agent/agent.py")
		message := notAProjectMessage(dir, "")
		if want := "Run `cd " + shellWord(filepath.Join(dir, "my-agent")) + "` first."; !strings.Contains(message, want) {
			t.Fatal(message)
		}
	})
	t.Run("does not guess between several child projects", func(t *testing.T) {
		dir := canonicalTempDir(t)
		writeStubFile(t, dir, "first/agent.ts")
		writeStubFile(t, dir, "second/agent.py")
		message := notAProjectMessage(dir, dir)
		if !strings.HasSuffix(message, "\nRun `mda init <name>` to create one, or `cd` into an existing project.") {
			t.Fatal(message)
		}
	})
	t.Run("ignores entries under dependency and hidden dirs", func(t *testing.T) {
		dir := canonicalTempDir(t)
		writeStubFile(t, dir, "node_modules/pkg/agent.ts")
		writeStubFile(t, dir, ".cache/agent.py")
		if child, ok := nearbyChildProject(dir); ok {
			t.Fatalf("found %s", child)
		}
	})
	t.Run("points back up to the enclosing project", func(t *testing.T) {
		root := canonicalTempDir(t)
		writeStubFile(t, root, "agent.ts")
		writeStubFile(t, root, "tools/search/index.ts")
		dir := filepath.Join(root, "tools", "search")
		message := notAProjectMessage(dir, dir)
		if want := "\nThis directory is inside the project at " + root + ". Run `cd ../..` first."; !strings.HasSuffix(message, want) {
			t.Fatal(message)
		}
	})
}

func TestInstallChannel(t *testing.T) {
	if channel, err := parseInstallChannel("npm"); err != nil || channel != ChannelNpm {
		t.Fatalf("npm: %v, %v", channel, err)
	}
	if channel, err := parseInstallChannel("pypi"); err != nil || channel != ChannelPyPI {
		t.Fatalf("pypi: %v, %v", channel, err)
	}
	if _, err := parseInstallChannel("pip"); err == nil || !strings.Contains(err.Error(), `expected "npm" or "pypi"`) {
		t.Fatalf("err = %v", err)
	}
	if err := ChannelNpm.ensureLanguage(Python); err == nil || !strings.Contains(err.Error(), "pip install") {
		t.Fatalf("err = %v", err)
	}
	if err := ChannelPyPI.ensureLanguage(TypeScript); err == nil || !strings.Contains(err.Error(), "npm install") {
		t.Fatalf("err = %v", err)
	}
	// Without a launcher there is no channel, so either language loads.
	if err := ChannelNone.ensureLanguage(Python); err != nil {
		t.Fatal(err)
	}
}

func TestInstallationFromEnv(t *testing.T) {
	t.Run("no launcher detects the language from the entry file", func(t *testing.T) {
		t.Setenv(InstallChannelEnv, "")
		os.Unsetenv(InstallChannelEnv)
		t.Setenv(RuntimeVersionEnv, "")
		installation, err := InstallationFromEnv()
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := installation.RuntimeSource(); ok || installation.ChannelName() != "" {
			t.Fatalf("%+v", installation)
		}
		for entry, want := range map[string]Language{"agent.ts": TypeScript, "agent.py": Python} {
			root := t.TempDir()
			writeStubFile(t, root, entry)
			project, err := installation.LoadProject(root)
			if err != nil || project.Language != want {
				t.Fatalf("%s: %+v, %v", entry, project, err)
			}
		}
	})
	t.Run("a launcher channel is honoured", func(t *testing.T) {
		runtime := t.TempDir()
		writeStubFile(t, runtime, "runtime/index.js")
		t.Setenv(InstallChannelEnv, "npm")
		t.Setenv(BundledRuntimePathEnv, runtime)
		t.Setenv(RuntimeVersionEnv, "0.4.0")
		installation, err := InstallationFromEnv()
		if err != nil {
			t.Fatal(err)
		}
		if source, ok := installation.RuntimeSource(); !ok || source != runtime || installation.ChannelName() != "npm" {
			t.Fatalf("%+v", installation)
		}
		python := t.TempDir()
		writeStubFile(t, python, "agent.py")
		if _, err := installation.LoadProject(python); err == nil || !strings.Contains(err.Error(), "pip install") {
			t.Fatalf("err = %v", err)
		}
		pinned := t.TempDir()
		writeStubFile(t, pinned, "agent.ts")
		if err := os.WriteFile(filepath.Join(pinned, "package.json"), []byte(`{"dependencies":{"managed-deepagents":"0.3.0"}}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := installation.LoadProject(pinned); err == nil || !strings.Contains(err.Error(), "bundles 0.4.0") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("a channel without a runtime is rejected", func(t *testing.T) {
		t.Setenv(InstallChannelEnv, "pypi")
		t.Setenv(BundledRuntimePathEnv, "")
		os.Unsetenv(BundledRuntimePathEnv)
		if _, err := InstallationFromEnv(); err == nil || !strings.Contains(err.Error(), BundledRuntimePathEnv) {
			t.Fatalf("err = %v", err)
		}
		t.Setenv(BundledRuntimePathEnv, t.TempDir())
		if _, err := InstallationFromEnv(); err == nil {
			t.Fatal("a runtime path without runtime.py should be rejected")
		}
	})
}

func TestResolvePackageVersion(t *testing.T) {
	if version, ok := resolvePackageVersion("1.2.3"); !ok || version != "1.2.3" {
		t.Fatalf("%q, %v", version, ok)
	}
	// The Rust CLI falls back to its crate version; this CLI has no bundled
	// runtime of its own, so an unset or blank value means "unknown".
	for _, blank := range []string{"", "   "} {
		if _, ok := resolvePackageVersion(blank); ok {
			t.Fatalf("%q should be unknown", blank)
		}
	}
}
