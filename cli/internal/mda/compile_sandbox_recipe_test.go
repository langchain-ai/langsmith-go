package mda

// Ports the unit tests of the Rust CLI's compile/sandbox_recipe.rs, and the
// `recipe_digest` test of deploy/helpers.rs. The Python cases read the
// declaration with python3 and are skipped when it is not available.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recipeTestWriteSandbox(t *testing.T, root, relative, source string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
}

func recipeTestSandboxProject(root string, language Language, entry string) *Project {
	files := []string{filepath.FromSlash(entry)}
	if isRegularFile(filepath.Join(root, "sandbox", "setup.sh")) {
		files = append(files, filepath.Join("sandbox", "setup.sh"))
	}
	agentFile := "agent.ts"
	if language == Python {
		agentFile = "agent.py"
	}
	return &Project{Root: root, Language: language, AgentFile: agentFile, Files: files}
}

func recipeTestSetupOnlyProject(t *testing.T, root string) *Project {
	t.Helper()
	recipeTestWriteSandbox(t, root, "sandbox/setup.sh", "echo ready\n")
	return &Project{
		Root:      root,
		Language:  Python,
		AgentFile: "agent.py",
		Files:     []string{filepath.Join("sandbox", "setup.sh")},
	}
}

func recipeTestNeedPython(t *testing.T) {
	t.Helper()
	if !python3Available() {
		t.Skip("python3 is not available")
	}
}

func recipeTestText(value string) *string { return &value }

func recipeTestDeref(value *string) string {
	if value == nil {
		return "<nil>"
	}
	return *value
}

// recipeTestManifest compiles the recipe and requires one to be written.
func recipeTestManifest(t *testing.T, project *Project, factory bool) *SandboxRecipeManifest {
	t.Helper()
	manifest, err := writeSandboxRecipeManifest(project, filepath.Join(project.Root, "build"), factory, AgentRuntimeAgentServer)
	if err != nil {
		t.Fatalf("writeSandboxRecipeManifest: %v", err)
	}
	if manifest == nil {
		t.Fatal("writeSandboxRecipeManifest wrote no recipe")
	}
	return manifest
}

func recipeTestErrorContains(t *testing.T, err error, fragments ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, fragment := range fragments {
		if !strings.Contains(err.Error(), fragment) {
			t.Fatalf("unexpected error (no %q): %v", fragment, err)
		}
	}
}

func TestBasesFromTypescriptLiterals(t *testing.T) {
	config := orderedObjectOf(
		"idleTtlSeconds", float64(600),
		"snapshotName", "base-snap",
	)
	bases, err := basesFromConfig(config, TypeScript)
	if err != nil {
		t.Fatal(err)
	}
	if bases.snapshotName == nil || *bases.snapshotName != "base-snap" {
		t.Fatalf("snapshotName = %s, want base-snap", recipeTestDeref(bases.snapshotName))
	}
	if bases.snapshotID != nil || bases.dockerImage != nil || bases.registry != nil {
		t.Fatalf("unexpected bases: %+v", bases)
	}
}

func TestFsCapacityBytesFromLiterals(t *testing.T) {
	python := orderedObjectOf("fs_capacity_bytes", json.Number("2147483648"))
	typescript := orderedObjectOf("fsCapacityBytes", float64(2_147_483_648))
	for _, tc := range []struct {
		config   *OrderedObject
		language Language
	}{
		{python, Python},
		{typescript, TypeScript},
	} {
		got, err := fsCapacityBytes(tc.config, tc.language)
		if err != nil || got == nil || *got != 2<<30 {
			t.Fatalf("fsCapacityBytes(%s) = %v, %v, want %d", tc.language, got, err, uint64(2<<30))
		}
	}
	for _, bad := range []any{json.Number("0"), json.Number("1.5"), "2GiB"} {
		config := orderedObjectOf("fs_capacity_bytes", bad)
		if got, err := fsCapacityBytes(config, Python); err == nil {
			t.Fatalf("fsCapacityBytes(%v) = %v, want an error", bad, *got)
		}
	}
}

func TestBasesFromPythonKwargs(t *testing.T) {
	config := orderedObjectOf(
		"default_timeout", json.Number("600"),
		"docker_image", "python:3.12-slim",
		"registry", orderedObjectOf(
			"url", "ghcr.io",
			"username", "octocat",
			"password_env", "GHCR_TOKEN",
		),
	)
	bases, err := basesFromConfig(config, Python)
	if err != nil {
		t.Fatal(err)
	}
	if bases.dockerImage == nil || *bases.dockerImage != "python:3.12-slim" {
		t.Fatalf("dockerImage = %s, want python:3.12-slim", recipeTestDeref(bases.dockerImage))
	}
	want := SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "GHCR_TOKEN"}
	if bases.registry == nil || *bases.registry != want {
		t.Fatalf("registry = %+v, want %+v", bases.registry, want)
	}
}

func TestBasesFromTypescriptRegistryObject(t *testing.T) {
	config := orderedObjectOf(
		"dockerImage", "ghcr.io/acme/base:1",
		"registry", orderedObjectOf(
			"url", "ghcr.io",
			"username", "octocat",
			"passwordEnv", "GHCR_TOKEN",
		),
	)
	bases, err := basesFromConfig(config, TypeScript)
	if err != nil {
		t.Fatal(err)
	}
	want := SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "GHCR_TOKEN"}
	if bases.registry == nil || *bases.registry != want {
		t.Fatalf("registry = %+v, want %+v", bases.registry, want)
	}
}

func TestDockerSandboxRecordsFsCapacityBytes(t *testing.T) {
	dockerfileTestUnsetUploadLimit(t)
	for _, tc := range []struct {
		language Language
		entry    string
		source   string
	}{
		{
			Python,
			"sandbox/__init__.py",
			"sandbox = define_sandbox(docker_image=\"python:3.12\", fs_capacity_bytes=2_147_483_648)\n",
		},
		{
			TypeScript,
			"sandbox/index.ts",
			"export const sandbox = defineSandbox({ dockerImage: \"python:3.12\", fsCapacityBytes: 2_147_483_648 });\n",
		},
	} {
		t.Run(tc.language.String(), func(t *testing.T) {
			if tc.language == Python {
				recipeTestNeedPython(t)
			}
			root := t.TempDir()
			recipeTestWriteSandbox(t, root, tc.entry, tc.source)
			project := recipeTestSandboxProject(root, tc.language, tc.entry)

			manifest := recipeTestManifest(t, project, false)

			if manifest.FsCapacityBytes == nil || *manifest.FsCapacityBytes != 2<<30 {
				t.Fatalf("fsCapacityBytes = %v, want %d", manifest.FsCapacityBytes, uint64(2<<30))
			}
		})
	}
}

func TestComputedFsCapacityBytesFailsOnlyWithADockerImage(t *testing.T) {
	recipeTestNeedPython(t)
	compile := func(base string) (*SandboxRecipeManifest, error) {
		root := t.TempDir()
		recipeTestWriteSandbox(t, root, "sandbox/__init__.py",
			"sandbox = define_sandbox("+base+", fs_capacity_bytes=2 * 1024**3)\n")
		project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")
		return writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)
	}

	manifest, err := compile("snapshot_name=\"base\"")
	if err != nil || manifest == nil {
		t.Fatalf("snapshot recipe = %v, %v", manifest, err)
	}
	if manifest.FsCapacityBytes != nil {
		t.Fatalf("fsCapacityBytes = %d, want none", *manifest.FsCapacityBytes)
	}
	_, err = compile("docker_image=\"python:3.12\"")
	recipeTestErrorContains(t, err, "must be an integer literal or a top-level constant")
}

func TestPlainTypescriptSandboxDoesNotEmitARecipe(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts", "export const sandbox = defineSandbox();\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	manifest, err := writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)
	if err != nil {
		t.Fatal(err)
	}

	if manifest != nil {
		t.Fatalf("manifest = %+v, want none", manifest)
	}
}

func TestFactorySetupScriptWithoutDeclarationBakesOnTheDefaultImage(t *testing.T) {
	root := t.TempDir()
	project := recipeTestSetupOnlyProject(t, root)

	manifest := recipeTestManifest(t, project, true)

	if !manifest.HasSetupScript {
		t.Fatal("hasSetupScript = false")
	}
	if manifest.SnapshotName != nil || manifest.SnapshotID != nil || manifest.DockerImage != nil {
		t.Fatalf("unexpected bases: %+v", manifest)
	}
	if want := recipeDigest([]byte("echo ready\n"), nil, nil, nil, nil, nil); manifest.Digest != want {
		t.Fatalf("digest = %s, want %s", manifest.Digest, want)
	}
}

func TestStaticSetupScriptWithoutDeclarationDoesNotEmitARecipe(t *testing.T) {
	root := t.TempDir()
	project := recipeTestSetupOnlyProject(t, root)

	manifest, err := writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)
	if err != nil {
		t.Fatal(err)
	}

	if manifest != nil {
		t.Fatalf("manifest = %+v, want none", manifest)
	}
}

func TestProjectUsesSandboxForAFactorySetupScriptWithoutDeclaration(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/setup.sh", "echo ready\n")
	project := func(agent string) *Project {
		recipeTestWriteSandbox(t, root, "agent.ts", agent)
		return &Project{
			Root:      root,
			Language:  TypeScript,
			AgentFile: "agent.ts",
			Files:     []string{"agent.ts", filepath.Join("sandbox", "setup.sh")},
		}
	}

	factory := project("export const agent = () => defineDeepAgent({ name: \"a\" });\n")
	if uses, err := ProjectUsesSandbox(factory); err != nil || !uses {
		t.Fatalf("ProjectUsesSandbox(factory) = %v, %v, want true", uses, err)
	}

	fixed := project("export const agent = defineDeepAgent({ name: \"a\" });\n")
	if uses, err := ProjectUsesSandbox(fixed); err != nil || uses {
		t.Fatalf("ProjectUsesSandbox(fixed) = %v, %v, want false", uses, err)
	}
}

func TestDynamicRuntimeOnlyOptionsDoNotBlockRecipeExtraction(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts",
		"export const sandbox = defineSandbox({\n"+
			"  defaultTimeout: Number(process.env.TIMEOUT),\n"+
			"});\n")
	recipeTestWriteSandbox(t, root, "sandbox/setup.sh", "echo ready\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	manifest := recipeTestManifest(t, project, false)

	if !manifest.HasSetupScript {
		t.Fatal("hasSetupScript = false")
	}
}

func TestDynamicPythonRuntimeOnlyOptionsDoNotEmitARecipe(t *testing.T) {
	recipeTestNeedPython(t)
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py",
		"sandbox = define_sandbox(default_timeout=int(os.environ['TIMEOUT']))\n")
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")

	manifest, err := writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)
	if err != nil {
		t.Fatal(err)
	}

	if manifest != nil {
		t.Fatalf("manifest = %+v, want none", manifest)
	}
}

func TestDynamicBakeOptionsStillFailStaticExtraction(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts",
		"export const sandbox = defineSandbox({ dockerImage: process.env.IMAGE });\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	_, err := writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)

	recipeTestErrorContains(t, err, "dockerImage", "not static")
}

func TestRejectsTypescriptSandboxScope(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts",
		"export const sandbox = defineSandbox({\n"+
			"  scope: \"thread\",\n"+
			"  idleTtlSeconds: 600,\n"+
			"});\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	err := rejectRemovedSandboxScope(project)
	recipeTestErrorContains(t, err, filepath.FromSlash("sandbox/index.ts"), "removed sandbox `scope` option")
}

func TestRejectsPythonSandboxScope(t *testing.T) {
	recipeTestNeedPython(t)
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py",
		"sandbox = define_sandbox(\n"+
			"    scope=\"thread\",\n"+
			"    idle_ttl_seconds=600,\n"+
			")\n")
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")

	err := rejectRemovedSandboxScope(project)
	recipeTestErrorContains(t, err, filepath.FromSlash("sandbox/__init__.py"), "removed sandbox `scope` option")
}

func TestAcceptsSandboxWithoutScope(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts",
		"export const sandbox = defineSandbox({ idleTtlSeconds: 600 });\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	if err := rejectRemovedSandboxScope(project); err != nil {
		t.Fatal(err)
	}
}

func TestLeavesDynamicSandboxScopeToTheRuntime(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/index.ts",
		"export const sandbox = defineSandbox({ scope: process.env.SCOPE });\n")
	project := recipeTestSandboxProject(root, TypeScript, "sandbox/index.ts")

	if err := rejectRemovedSandboxScope(project); err != nil {
		t.Fatal(err)
	}
}

func TestDockerfileWithADeclaredBaseIsRejected(t *testing.T) {
	recipeTestNeedPython(t)
	dockerfileTestUnsetUploadLimit(t)
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py",
		"sandbox = define_sandbox(docker_image=\"python:3.12-slim\")\n")
	recipeTestWriteSandbox(t, root, "sandbox/Dockerfile", "FROM python:3.12-slim\n")
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")
	project.Files = append([]string{filepath.Join("sandbox", "Dockerfile")}, project.Files...)

	_, err := writeSandboxRecipeManifest(project, filepath.Join(root, "build"), false, AgentRuntimeAgentServer)

	recipeTestErrorContains(t, err, "sandbox/Dockerfile cannot be combined")
}

func TestRegistryNeedsADockerImageOrADockerfile(t *testing.T) {
	recipeTestNeedPython(t)
	dockerfileTestUnsetUploadLimit(t)
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py",
		"sandbox = define_sandbox(registry={\"url\": \"ghcr.io\", \"username\": \"octocat\", \"password_env\": \"GHCR_TOKEN\"})\n")
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")
	outDir := filepath.Join(root, "build")

	_, err := writeSandboxRecipeManifest(project, outDir, false, AgentRuntimeAgentServer)
	recipeTestErrorContains(t, err, "sandbox registry requires")

	recipeTestWriteSandbox(t, root, "sandbox/Dockerfile", "FROM ghcr.io/acme/base:1\n")
	project.Files = append([]string{filepath.Join("sandbox", "Dockerfile")}, project.Files...)
	manifest, err := writeSandboxRecipeManifest(project, outDir, false, AgentRuntimeAgentServer)
	if err != nil || manifest == nil {
		t.Fatalf("writeSandboxRecipeManifest = %v, %v", manifest, err)
	}
	if manifest.Registry == nil || manifest.Registry.URL != "ghcr.io" {
		t.Fatalf("registry = %+v, want url ghcr.io", manifest.Registry)
	}
	if manifest.DockerfileContextDigest == nil {
		t.Fatal("dockerfileContextDigest is missing")
	}
}

// From deploy/helpers.rs.
func TestRecipeDigestIsStableAndLengthBounded(t *testing.T) {
	script := []byte("#!/bin/sh\necho hi\n")
	a := recipeDigest(script, recipeTestText("base"), nil, nil, nil, nil)
	b := recipeDigest(script, recipeTestText("base"), nil, nil, nil, nil)
	if a != b {
		t.Fatalf("digests differ: %s, %s", a, b)
	}
	if len(a) != recipeDigestLength {
		t.Fatalf("digest %q is %d characters, want %d", a, len(a), recipeDigestLength)
	}
	if strings.Trim(a, "0123456789abcdefABCDEF") != "" {
		t.Fatalf("digest %q is not hex", a)
	}
	changed := recipeDigest([]byte("#!/bin/sh\necho bye\n"), recipeTestText("base"), nil, nil, nil, nil)
	if a == changed {
		t.Fatal("digest ignores the setup script")
	}
	otherBase := recipeDigest(script, nil, recipeTestText("id-1"), nil, nil, nil)
	if a == otherBase {
		t.Fatal("digest ignores the base")
	}
	withRegistry := recipeDigest(script, nil, nil, recipeTestText("ghcr.io/acme/base:1"), recipeTestText("ghcr"), nil)
	if withRegistry == recipeDigest(script, nil, nil, recipeTestText("ghcr.io/acme/base:1"), nil, nil) {
		t.Fatal("digest ignores the registry")
	}
	capacity := uint64(2 << 30)
	if recipeDigest(nil, nil, nil, recipeTestText("python:3.12"), nil, nil) ==
		recipeDigest(nil, nil, nil, recipeTestText("python:3.12"), nil, &capacity) {
		t.Fatal("digest ignores fs_capacity_bytes")
	}
}

// threadBoxTestCheck runs checkThreadBoxSandbox on a Python project whose
// sandbox/__init__.py holds declaration.
func threadBoxTestCheck(t *testing.T, declaration string) error {
	t.Helper()
	recipeTestNeedPython(t)
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py", declaration)
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")
	return checkThreadBoxSandbox(project)
}

func TestAThreadBoxTakesDefaultTimeoutOrNothing(t *testing.T) {
	for _, declaration := range []string{
		"sandbox = define_sandbox()\n",
		"sandbox = define_sandbox(default_timeout=30)\n",
	} {
		if err := threadBoxTestCheck(t, declaration); err != nil {
			t.Errorf("%q: %v", declaration, err)
		}
	}
}

func TestAThreadBoxRefusesStaticSeparateOptions(t *testing.T) {
	err := threadBoxTestCheck(t, "sandbox = define_sandbox(idle_ttl_seconds=600, default_timeout=30, vcpus=2)\n")
	recipeTestErrorContains(t, err,
		"sets `idle_ttl_seconds`, `vcpus`, which a sandbox deployment",
		"Remove them",
	)
}

func TestAThreadBoxRefusesOptionsItCannotRead(t *testing.T) {
	err := threadBoxTestCheck(t,
		"def pick(rt):\n    return None\n\nsandbox = define_sandbox(resolve=pick, proxy_config=PROXY)\n")
	recipeTestErrorContains(t, err, "`proxy_config`", "`resolve`")
}

func TestASeparateSandboxTakesEveryOptionAndADockerfile(t *testing.T) {
	if err := threadBoxTestCheck(t,
		"sandbox = define_sandbox(separate=True, idle_ttl_seconds=600, resolve=pick, proxy_config=PROXY)\n",
	); err != nil {
		t.Errorf("separate options: %v", err)
	}
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/Dockerfile", "FROM python:3.12\n")
	recipeTestWriteSandbox(t, root, "sandbox/__init__.py", "sandbox = define_sandbox(separate=True)\n")
	project := recipeTestSandboxProject(root, Python, "sandbox/__init__.py")
	project.Files = append(project.Files, filepath.Join("sandbox", "Dockerfile"))
	if err := checkThreadBoxSandbox(project); err != nil {
		t.Errorf("separate Dockerfile: %v", err)
	}
}

func TestSeparateFalseIsAThreadBox(t *testing.T) {
	err := threadBoxTestCheck(t, "sandbox = define_sandbox(separate=False, vcpus=2)\n")
	recipeTestErrorContains(t, err, "sets `vcpus`", "set `separate=True`")
}

func TestAThreadBoxRefusesASandboxDockerfile(t *testing.T) {
	root := t.TempDir()
	recipeTestWriteSandbox(t, root, "sandbox/Dockerfile", "FROM python:3.12\n")
	project := &Project{
		Root:      root,
		Language:  Python,
		AgentFile: "agent.py",
		Files:     []string{filepath.Join("sandbox", "Dockerfile")},
	}
	recipeTestErrorContains(t, checkThreadBoxSandbox(project), "Move what it installs into sandbox/setup.sh")
}

func TestAThreadBoxTakesOnlyEnvVarsInRunConfig(t *testing.T) {
	if err := threadBoxTestCheck(t,
		"sandbox = define_sandbox(run_config={\"env_vars\": {\"A\": \"1\"}})\n",
	); err != nil {
		t.Errorf("env_vars: %v", err)
	}
	err := threadBoxTestCheck(t,
		"sandbox = define_sandbox(run_config={\"env_vars\": {\"A\": \"1\"}, \"user\": \"root\"})\n")
	recipeTestErrorContains(t, err, "sets `run_config.user`", "Remove it")
	// The rest of the declaration isn't static, but run_config is.
	err = threadBoxTestCheck(t,
		"sandbox = define_sandbox(default_timeout=TIMEOUT, run_config={\"user\": \"root\"})\n")
	recipeTestErrorContains(t, err, "sets `run_config.user`")
	err = threadBoxTestCheck(t, "sandbox = define_sandbox(run_config=[1])\n")
	recipeTestErrorContains(t, err, "sets `run_config`,")
}
