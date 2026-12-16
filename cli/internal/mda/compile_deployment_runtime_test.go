package mda

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const runtimeTestSHA = "0123456789abcdef0123456789abcdef01234567"

func runtimeTestWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func runtimeTestRead(t *testing.T, path string) string {
	t.Helper()
	contents, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(contents)
}

func runtimeTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := deploymentRuntimeGit(dir, "", args...)
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return out
}

func TestAGitSourceIsPinnedToAFullCommit(t *testing.T) {
	for _, unset := range []string{"", "  "} {
		source, err := parseDeploymentRuntimeSource(unset)
		if err != nil || source != nil {
			t.Fatalf("parse(%q) = %v, %v; want nil", unset, source, err)
		}
	}
	source, err := parseDeploymentRuntimeSource(
		"git+https://github.com/langchain-ai/langchainplus@" + runtimeTestSHA + "#subdirectory=deployment-runtime")
	if err != nil {
		t.Fatal(err)
	}
	want := deploymentRuntimeSource{
		url:          "https://github.com/langchain-ai/langchainplus",
		commit:       runtimeTestSHA,
		subdirectory: "deployment-runtime",
	}
	if *source != want {
		t.Fatalf("source = %+v, want %+v", *source, want)
	}
	source, err = parseDeploymentRuntimeSource("git+ssh://git@github.com/o/r@" + strings.ToUpper(runtimeTestSHA))
	if err != nil {
		t.Fatal(err)
	}
	if source.url != "ssh://git@github.com/o/r" || source.subdirectory != "deployment-runtime" || source.commit != runtimeTestSHA {
		t.Fatalf("source = %+v", *source)
	}
	local, err := parseDeploymentRuntimeSource(" ../langchainplus ")
	if err != nil || local.local != "../langchainplus" || local.url != "" {
		t.Fatalf("local source = %+v, %v", local, err)
	}
	for _, refused := range []string{
		"git+https://github.com/o/r",
		"git+https://github.com/o/r@main",
		"git+https://github.com/o/r@0123abc",
		"git+-u@" + runtimeTestSHA,
		"git+https://github.com/o/r@" + runtimeTestSHA + "#egg=x",
		"git+https://github.com/o/r@" + runtimeTestSHA + "#subdirectory=../x",
		"git+https://github.com/o/r@" + runtimeTestSHA + "#subdirectory=-x",
		"git+https://github.com/o/r@" + runtimeTestSHA + "#subdirectory=/",
	} {
		if _, err := parseDeploymentRuntimeSource(refused); err == nil {
			t.Errorf("parse(%q) succeeded", refused)
		}
	}
}

func TestALocalSourceIsARuntimeProjectOrACheckoutHoldingOne(t *testing.T) {
	checkout := t.TempDir()
	pkg := filepath.Join(checkout, "deployment-runtime", "py", "agent_runtime")
	runtimeTestWrite(t, filepath.Join(pkg, "__init__.py"), "")
	for _, path := range []string{checkout, filepath.Join(checkout, "deployment-runtime")} {
		got, err := localDeploymentRuntimePackage(path)
		if err != nil || got != pkg {
			t.Fatalf("package(%s) = %s, %v; want %s", path, got, err, pkg)
		}
	}
	if _, err := localDeploymentRuntimePackage(filepath.Join(checkout, "py")); err == nil {
		t.Fatal("a directory holding no runtime was accepted")
	}
}

func TestALocalSourceSBytecodeStaysOutOfTheBuild(t *testing.T) {
	checkout := t.TempDir()
	pkg := filepath.Join(checkout, "py", "agent_runtime")
	runtimeTestWrite(t, filepath.Join(pkg, "__init__.py"), "")
	runtimeTestWrite(t, filepath.Join(pkg, "stale.pyc"), "")
	runtimeTestWrite(t, filepath.Join(pkg, "__pycache__", "x.cpython-312.pyc"), "")
	runtimeTestWrite(t, filepath.Join(pkg, "sub", "wire.py"), "")
	runtimeTestWrite(t, filepath.Join(pkg, "sub", "__pycache__", "wire.cpython-312.pyc"), "")

	out := t.TempDir()
	// A file an earlier build vendored and the source no longer has.
	runtimeTestWrite(t, filepath.Join(out, vendoredDeploymentRuntimeDir, "agent_runtime", "gone.py"), "")
	if err := vendorDeploymentRuntime(&deploymentRuntimeSource{local: checkout}, t.TempDir(), out); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(out, vendoredDeploymentRuntimeDir, "agent_runtime")
	var files []string
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, _ := filepath.Rel(root, path); rel != "." {
			files = append(files, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	if want := []string{"__init__.py", "sub", "sub/wire.py"}; !reflect.DeepEqual(files, want) {
		t.Fatalf("vendored files = %v, want %v", files, want)
	}
}

func TestAGitSourceVendorsTheRuntimeAtItsCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	// Keep the caller's git configuration out of the fixture repository.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	pkg := filepath.Join(repo, "deployment-runtime", "py", "agent_runtime")
	runtimeTestWrite(t, filepath.Join(pkg, "__init__.py"), "PINNED = True\n")
	runtimeTestWrite(t, filepath.Join(repo, "other-runtime", "py", "agent_runtime", "__init__.py"), "OTHER = True\n")
	runtimeTestGit(t, repo, "init", "--quiet")
	runtimeTestGit(t, repo, "add", ".")
	runtimeTestGit(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "-m", "runtime")
	// Serve the commit to a by-SHA fetch, as GitHub does.
	runtimeTestGit(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	runtimeTestGit(t, repo, "config", "uploadpack.allowFilter", "true")
	commit := runtimeTestGit(t, repo, "rev-parse", "HEAD")
	// The working tree moves on; the pinned commit is what is vendored.
	runtimeTestWrite(t, filepath.Join(pkg, "__init__.py"), "PINNED = False\n")

	cache, out := t.TempDir(), t.TempDir()
	url := "file://" + filepath.ToSlash(repo)
	source, err := parseDeploymentRuntimeSource("git+" + url + "@" + commit)
	if err != nil {
		t.Fatal(err)
	}
	if err := vendorDeploymentRuntime(source, cache, out); err != nil {
		t.Fatal(err)
	}
	vendored := filepath.Join(out, vendoredDeploymentRuntimeDir, "agent_runtime", "__init__.py")
	if got := runtimeTestRead(t, vendored); got != "PINNED = True\n" {
		t.Fatalf("vendored = %q", got)
	}

	// The cache keeps no remote, and so no URL or credential.
	entry := filepath.Join(cache, deploymentRuntimeCacheKey(commit, "deployment-runtime"))
	if remotes := runtimeTestGit(t, entry, "remote"); remotes != "" {
		t.Fatalf("cache entry keeps remotes: %q", remotes)
	}

	// The cached checkout serves the next build without fetching.
	runtimeTestGit(t, repo, "config", "uploadpack.allowAnySHA1InWant", "false")
	if err := os.RemoveAll(filepath.Join(out, vendoredDeploymentRuntimeDir)); err != nil {
		t.Fatal(err)
	}
	if err := vendorDeploymentRuntime(source, cache, out); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestRead(t, vendored); got != "PINNED = True\n" {
		t.Fatalf("vendored from cache = %q", got)
	}

	// Another runtime directory at the same commit gets its own entry.
	runtimeTestGit(t, repo, "config", "uploadpack.allowAnySHA1InWant", "true")
	other, err := parseDeploymentRuntimeSource("git+" + url + "@" + commit + "#subdirectory=other-runtime")
	if err != nil {
		t.Fatal(err)
	}
	if err := vendorDeploymentRuntime(other, cache, out); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestRead(t, vendored); got != "OTHER = True\n" {
		t.Fatalf("vendored other = %q", got)
	}
	if deploymentRuntimeCacheKey(commit, "a/b") == deploymentRuntimeCacheKey(commit, "a%2Fb") {
		t.Fatal("two directories share a cache key")
	}
}

func TestACacheEntryMdaDidNotCompleteIsRefusedAndKept(t *testing.T) {
	cache := t.TempDir()
	foreign := filepath.Join(cache, deploymentRuntimeCacheKey(runtimeTestSHA, "deployment-runtime"))
	runtimeTestWrite(t, filepath.Join(foreign, "work.txt"), "uncommitted")
	_, err := fetchDeploymentRuntime("file:///nowhere", runtimeTestSHA, "deployment-runtime", cache)
	if err == nil || !strings.Contains(err.Error(), "not a deployment runtime mda fetched") {
		t.Fatalf("err = %v", err)
	}
	if got := runtimeTestRead(t, filepath.Join(foreign, "work.txt")); got != "uncommitted" {
		t.Fatalf("the foreign entry changed: %q", got)
	}
}

func TestAFailedFetchNamesItsURLWithoutCredentialsAndLeavesNothing(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	cache := t.TempDir()
	_, err := fetchDeploymentRuntime("https://user:s3cret@127.0.0.1:9/o/r", runtimeTestSHA, "deployment-runtime", cache)
	if err == nil {
		t.Fatal("the fetch succeeded")
	}
	message := err.Error()
	if strings.Contains(message, "s3cret") || !strings.Contains(message, "https://***@127.0.0.1:9/o/r") {
		t.Fatalf("message = %s", message)
	}
	entries, err := os.ReadDir(cache)
	if err != nil || len(entries) != 0 {
		t.Fatalf("cache holds %v, %v", entries, err)
	}
}

func TestAURLSUserAndPasswordAreRedacted(t *testing.T) {
	for url, want := range map[string]string{
		"https://x-access-token:ghs_abc@github.com/o/r": "https://***@github.com/o/r",
		"https://github.com/o/r@v1":                     "https://github.com/o/r@v1",
		"ssh://git@github.com/o/r":                      "ssh://***@github.com/o/r",
		"/local/repo":                                   "/local/repo",
	} {
		if got := redactedGitURL(url); got != want {
			t.Errorf("redactedGitURL(%q) = %q, want %q", url, got, want)
		}
	}
}

func TestTheRuntimeSourceAndImageAreNotBothSet(t *testing.T) {
	checkout := t.TempDir()
	runtimeTestWrite(t, filepath.Join(checkout, "py", "agent_runtime", "__init__.py"), "")
	project := &Project{Root: t.TempDir()}

	t.Setenv(deploymentRuntimeSourceEnv, "")
	t.Setenv(deploymentRuntimeImageEnv, "registry.test/runtime:branch")
	keep := map[string]bool{}
	vendored, err := vendorConfiguredDeploymentRuntime(project, t.TempDir(), keep)
	if err != nil || vendored || len(keep) != 0 {
		t.Fatalf("unset source: vendored = %v, keep = %v, err = %v", vendored, keep, err)
	}

	t.Setenv(deploymentRuntimeSourceEnv, checkout)
	if _, err := vendorConfiguredDeploymentRuntime(project, t.TempDir(), keep); err == nil || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("err = %v", err)
	}

	t.Setenv(deploymentRuntimeImageEnv, "")
	out := t.TempDir()
	vendored, err = vendorConfiguredDeploymentRuntime(project, out, keep)
	if err != nil || !vendored || !keep[vendoredDeploymentRuntimeDir] {
		t.Fatalf("vendored = %v, keep = %v, err = %v", vendored, keep, err)
	}
	if !isRegularFile(filepath.Join(out, vendoredDeploymentRuntimeDir, "agent_runtime", "__init__.py")) {
		t.Fatal("the runtime was not vendored")
	}
}

func TestAThreadProgramSImageCopiesAVendoredDeploymentRuntimeFromTheBuild(t *testing.T) {
	t.Setenv(deploymentRuntimeImageEnv, "")
	_, value := entryTestManifest(t, langgraphManifestInputs{
		graph:                     "./_mda_entry.py:agent",
		language:                  Python,
		apiVersion:                LanggraphAPIVersion,
		pythonVersion:             entryTestPythonVersion,
		assistantID:               "agent",
		includeVendoredRuntime:    true,
		threadProgram:             true,
		vendoredDeploymentRuntime: true,
	})
	lines, _ := value["dockerfile_lines"].([]any)
	if len(lines) == 0 || lines[0] != "COPY __deployment_runtime__ /opt/deployment-runtime" {
		t.Fatalf("dockerfile_lines = %v", lines)
	}
	for _, line := range lines {
		if strings.Contains(line.(string), "--from=") {
			t.Fatalf("the image still copies from a runtime image: %v", line)
		}
	}
}

func TestASandboxDeployBuildsItsImageFromTheVendoredRuntime(t *testing.T) {
	checkout := t.TempDir()
	runtimeTestWrite(t, filepath.Join(checkout, "deployment-runtime", "py", "agent_runtime", "__init__.py"), "VENDORED = True\n")
	t.Setenv(deploymentRuntimeImageEnv, "")
	t.Setenv(deploymentRuntimeSourceEnv, filepath.Join(checkout, "deployment-runtime"))

	root := compileTestPyAgentRoot(t)
	compileTestWrite(t, root, "pyproject.toml", compileTestPySandboxPyproject)
	project := compileTestPyProject(root, "agent.py", "pyproject.toml")
	out := filepath.Join(root, ".mda", "build")
	if _, err := compileTestPyDeploy(project, out, DeployContext{Repo: "my-agent"}); err != nil {
		t.Fatal(err)
	}
	if got := runtimeTestRead(t, filepath.Join(out, vendoredDeploymentRuntimeDir, "agent_runtime", "__init__.py")); got != "VENDORED = True\n" {
		t.Fatalf("vendored runtime = %q", got)
	}
	manifest := runtimeTestRead(t, filepath.Join(out, "langgraph.json"))
	if !strings.Contains(manifest, `"COPY __deployment_runtime__ /opt/deployment-runtime"`) || strings.Contains(manifest, "--from=") {
		t.Fatalf("langgraph.json does not copy the vendored runtime:\n%s", manifest)
	}

	// An Agent Server deploy ignores the source.
	plain := compileTestPyAgentRoot(t)
	plainOut := filepath.Join(plain, ".mda", "build")
	if _, err := compileTestPyDeploy(compileTestPyProject(plain, "agent.py"), plainOut, DeployContext{Repo: "my-agent"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(plainOut, vendoredDeploymentRuntimeDir)); !os.IsNotExist(err) {
		t.Fatalf("an Agent Server build holds a deployment runtime: %v", err)
	}
}
