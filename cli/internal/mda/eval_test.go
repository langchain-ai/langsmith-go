package mda

// Port of the compile tests of crates/mda/src/eval/tests.rs.

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEvalCompileResultUsesTheSharedSequenceWithoutTheInternalGraph(t *testing.T) {
	summary := &EvalCompileSummary{
		ArtifactDir:    filepath.Join("agent", ".mda", "evals", "artifact"),
		ModelName:      "openai:gpt-5",
		HasModelName:   true,
		ArtifactSHA256: "64fe",
	}
	want := []SequenceItem{Section("Eval artifact ready",
		filepath.Join(".mda", "evals", "artifact"), "Model: openai:gpt-5", "Digest: 64fe")}
	if got := evalCompileResultItems("agent", summary); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

// evalTestProject is `write_eval_compile_project`; it returns the resolved
// root.
func evalTestProject(t *testing.T) string {
	t.Helper()
	root, ok := canonicalize(t.TempDir())
	if !ok {
		t.Fatal("cannot resolve the temporary directory")
	}
	compileTestSetupRuntime(t, root)
	compileTestWrite(t, root, "agent.ts",
		"export const agent = defineDeepAgent({ name: \"eval-agent\", model: \"openai:gpt-5-mini\" });\n")
	compileTestWrite(t, root, "instructions.md", "Be precise.\n")
	return root
}

func evalTestHarborTask(t *testing.T, root string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, evalDatasetDir, "sample", "tests"), 0o755); err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, root, evalDatasetDir+"/sample/instruction.md", "Do the thing.\n")
}

// evalTestCompileOptions compiles root as a launcher would have it compiled:
// the npm channel with the project's mock runtime.
func evalTestCompileOptions(t *testing.T, root, apiVersion string, options EvalCompileOptions) (*EvalCompileSummary, error) {
	t.Helper()
	t.Setenv(InstallChannelEnv, "npm")
	t.Setenv(BundledRuntimePathEnv, filepath.Join(root, "node_modules", "managed-deepagents", "dist"))
	t.Setenv(RuntimeVersionEnv, "0.0.0-test")
	t.Setenv(LanggraphAPIVersionEnv, apiVersion)
	options.Path = root
	options.Stderr = io.Discard
	options.lockfile = compileTestStubLockfile
	return EvalCompile(context.Background(), options)
}

func evalTestCompile(t *testing.T, root string, models ...string) (*EvalCompileSummary, error) {
	t.Helper()
	return evalTestCompileWithAPIVersion(t, root, "", models...)
}

func evalTestCompileWithAPIVersion(t *testing.T, root, apiVersion string, models ...string) (*EvalCompileSummary, error) {
	t.Helper()
	if len(models) > 1 {
		t.Fatal("eval compile accepts one model override")
	}
	options := EvalCompileOptions{}
	if len(models) == 1 {
		options.Model, options.HasModel = models[0], true
	}
	return evalTestCompileOptions(t, root, apiVersion, options)
}

func evalTestMustCompile(t *testing.T, root string, models ...string) *EvalCompileSummary {
	t.Helper()
	summary, err := evalTestCompile(t, root, models...)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func evalTestManifest(t *testing.T, artifactDir string) *OrderedObject {
	t.Helper()
	manifest, err := readEvalArtifactManifest(artifactDir)
	if err != nil {
		t.Fatal(err)
	}
	return manifest
}

func evalTestManifestField(t *testing.T, artifactDir, field string) any {
	t.Helper()
	value, _ := evalTestManifest(t, artifactDir).Get(field)
	return value
}

func evalTestDigest(t *testing.T, artifactDir string) string {
	t.Helper()
	digest, ok := evalTestManifest(t, artifactDir).str("artifact_sha256")
	if !ok {
		t.Fatal("the manifest has no artifact_sha256")
	}
	return digest
}

func evalTestWriteManifest(t *testing.T, artifactDir string, manifest *OrderedObject) {
	t.Helper()
	contents, err := serdeJSONPretty(manifest)
	if err != nil {
		t.Fatal(err)
	}
	compileTestWrite(t, artifactDir, evalManifestFile, contents+"\n")
}

func evalTestSentinel(t *testing.T, artifactDir, name string) string {
	t.Helper()
	compileTestWrite(t, artifactDir, name, "remove me\n")
	return filepath.Join(artifactDir, name)
}

func TestEvalCompileReusesCurrentArtifactWithoutReplacingInternalFiles(t *testing.T) {
	root := evalTestProject(t)
	evalTestHarborTask(t, root)

	first := evalTestMustCompile(t, root)
	expected := filepath.Join(root, ".mda", "evals", "artifact")
	if first.ArtifactDir != expected {
		t.Fatalf("artifact dir = %s, want %s", first.ArtifactDir, expected)
	}
	manifestPath := filepath.Join(expected, evalManifestFile)
	firstManifest := compileTestRead(t, manifestPath)
	firstDigest := evalTestDigest(t, expected)
	compileTestWrite(t, expected, "cache-sentinel", "keep me\n")

	second := evalTestMustCompile(t, root)

	if second.ArtifactDir != expected {
		t.Fatalf("artifact dir = %s, want %s", second.ArtifactDir, expected)
	}
	if got := evalTestDigest(t, expected); got != firstDigest {
		t.Errorf("digest = %s, want %s", got, firstDigest)
	}
	if got := compileTestRead(t, manifestPath); got != firstManifest {
		t.Errorf("manifest changed:\n%s", got)
	}
	if got := compileTestRead(t, filepath.Join(expected, "cache-sentinel")); got != "keep me\n" {
		t.Errorf("sentinel = %q", got)
	}
}

func TestEvalCompileIsolatesArtifactByValidatedJobID(t *testing.T) {
	root := evalTestProject(t)
	const artifactID = "11111111-1111-4111-8111-111111111111"

	summary, err := evalTestCompileOptions(t, root, "", EvalCompileOptions{ArtifactID: artifactID})
	if err != nil {
		t.Fatal(err)
	}

	if want := filepath.Join(root, ".mda", "evals", "artifacts", artifactID); summary.ArtifactDir != want {
		t.Fatalf("artifact dir = %s, want %s", summary.ArtifactDir, want)
	}
	if compileTestExists(filepath.Join(root, ".mda", "evals", "artifact")) {
		t.Fatal("the shared artifact was written too")
	}
}

func TestEvalCompileRejectsInvalidArtifactIDWithoutCreatingArtifact(t *testing.T) {
	root := evalTestProject(t)

	_, err := evalTestCompileOptions(t, root, "", EvalCompileOptions{ArtifactID: "../outside"})

	if err == nil || !strings.Contains(err.Error(), "artifact ID") {
		t.Fatalf("err = %v", err)
	}
	if !strings.HasPrefix(err.Error(), `invalid eval artifact ID "../outside"`) {
		t.Errorf("err = %v", err)
	}
	if compileTestExists(filepath.Join(root, ".mda", "evals", "artifacts")) {
		t.Fatal("an artifacts directory was created")
	}
}

func TestEvalCompileReplacesStaleArtifactWhenAuthoredInputChanges(t *testing.T) {
	root := evalTestProject(t)
	evalTestHarborTask(t, root)

	first := evalTestMustCompile(t, root)
	firstDigest := evalTestDigest(t, first.ArtifactDir)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "stale-sentinel")
	compileTestWrite(t, root, "instructions.md", "Be concise.\n")

	second := evalTestMustCompile(t, root)

	if evalTestDigest(t, second.ArtifactDir) == firstDigest {
		t.Error("the digest did not change")
	}
	if compileTestExists(sentinel) {
		t.Error("the stale artifact was kept")
	}
}

func TestEvalCompileReplacesStaleArtifactWhenBundledRuntimeChanges(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	firstDigest := evalTestDigest(t, first.ArtifactDir)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "runtime-sentinel")
	compileTestWrite(t, root, "node_modules/managed-deepagents/dist/runtime/index.js", "// updated runtime entry\n")

	second := evalTestMustCompile(t, root)

	if evalTestDigest(t, second.ArtifactDir) == firstDigest {
		t.Error("the digest did not change")
	}
	if compileTestExists(sentinel) {
		t.Error("the stale artifact was kept")
	}
	entry := filepath.Join(second.ArtifactDir, "project", "__runtime__", "runtime", "index.js")
	if got := compileTestRead(t, entry); got != "// updated runtime entry\n" {
		t.Errorf("runtime entry = %q", got)
	}
}

func TestEvalCompileReplacesStaleArtifactWhenLanggraphAPIVersionChanges(t *testing.T) {
	root := evalTestProject(t)

	first, err := evalTestCompileWithAPIVersion(t, root, "0.12.0rc9")
	if err != nil {
		t.Fatal(err)
	}
	firstDigest := evalTestDigest(t, first.ArtifactDir)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "api-version-sentinel")

	second, err := evalTestCompileWithAPIVersion(t, root, "0.13.0rc1")
	if err != nil {
		t.Fatal(err)
	}
	langgraph, err := parseSerdeJSON(compileTestRead(t, filepath.Join(second.ArtifactDir, "project", "langgraph.json")))
	if err != nil {
		t.Fatal(err)
	}

	if evalTestDigest(t, second.ArtifactDir) == firstDigest {
		t.Error("the digest did not change")
	}
	if compileTestExists(sentinel) {
		t.Error("the stale artifact was kept")
	}
	if tag, _ := langgraph.(*OrderedObject).str("_INTERNAL_docker_tag"); tag != "0.13.0rc1-node22" {
		t.Errorf("docker tag = %q", tag)
	}
	if got := evalTestManifestField(t, second.ArtifactDir, "langgraph_api_version"); got != "0.13.0rc1" {
		t.Errorf("langgraph_api_version = %v", got)
	}
}

func TestEvalCompileFingerprintsExactManifestProvenance(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	root := evalTestProject(t)
	compileTestWrite(t, root, ".gitignore", ".mda/\nnode_modules/\n")
	git := func(args ...string) {
		t.Helper()
		command := exec.Command("git", append([]string{"-C", root}, args...)...)
		if output, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, output)
		}
	}
	git("init", "-q")
	git("config", "user.email", "eval-test@example.com")
	git("config", "user.name", "Eval Test")
	git("config", "commit.gpgsign", "false")
	git("add", ".gitignore", "agent.ts", "instructions.md")
	git("commit", "-q", "-m", "initial")

	first := evalTestMustCompile(t, root)
	firstDigest := evalTestDigest(t, first.ArtifactDir)
	revision, ok := evalTestManifest(t, first.ArtifactDir).str("source_revision")
	if !ok || revision == "" {
		t.Fatal("the manifest has no source_revision")
	}
	if got := evalTestManifestField(t, first.ArtifactDir, "dirty"); got != false {
		t.Fatalf("dirty = %v", got)
	}
	dirtySentinel := evalTestSentinel(t, first.ArtifactDir, "dirty-sentinel")
	compileTestWrite(t, root, ".env", "TEST_ONLY=1\n")

	dirty := evalTestMustCompile(t, root)
	dirtyDigest := evalTestDigest(t, dirty.ArtifactDir)
	if dirtyDigest == firstDigest {
		t.Error("a dirty tree kept the digest")
	}
	if compileTestExists(dirtySentinel) {
		t.Error("the clean artifact was kept")
	}
	if got := evalTestManifestField(t, dirty.ArtifactDir, "source_revision"); got != revision {
		t.Errorf("source_revision = %v, want %s", got, revision)
	}
	if got := evalTestManifestField(t, dirty.ArtifactDir, "dirty"); got != true {
		t.Errorf("dirty = %v", got)
	}

	if err := os.Remove(filepath.Join(root, ".env")); err != nil {
		t.Fatal(err)
	}
	git("commit", "-q", "--allow-empty", "-m", "new revision")
	revisionSentinel := evalTestSentinel(t, dirty.ArtifactDir, "revision-sentinel")

	revised := evalTestMustCompile(t, root)
	if evalTestDigest(t, revised.ArtifactDir) == dirtyDigest {
		t.Error("a new revision kept the digest")
	}
	if compileTestExists(revisionSentinel) {
		t.Error("the dirty artifact was kept")
	}
	if got := evalTestManifestField(t, revised.ArtifactDir, "source_revision"); got == revision {
		t.Errorf("source_revision is still %v", got)
	}
	if got := evalTestManifestField(t, revised.ArtifactDir, "dirty"); got != false {
		t.Errorf("dirty = %v", got)
	}
}

func TestEvalCompileMarksProjectOutsideGitAsDirty(t *testing.T) {
	root := evalTestProject(t)
	// The temporary directory may itself sit inside a checkout.
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))

	summary := evalTestMustCompile(t, root)

	if got := evalTestManifestField(t, summary.ArtifactDir, "source_revision"); got != nil {
		t.Errorf("source_revision = %v", got)
	}
	if got := evalTestManifestField(t, summary.ArtifactDir, "dirty"); got != true {
		t.Errorf("dirty = %v", got)
	}
}

func TestEvalCompileReplacesStructurallyIncompleteCachedArtifact(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "incomplete-cache-sentinel")
	if err := os.Remove(filepath.Join(first.ArtifactDir, evalArchiveFile)); err != nil {
		t.Fatal(err)
	}

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the incomplete artifact was kept")
	}
	if !compileTestIsFile(filepath.Join(first.ArtifactDir, evalArchiveFile)) {
		t.Error("the archive was not rebuilt")
	}
}

func TestEvalCompileRebuildsCacheAfterLiveRuntimeDirectoryIsRemoved(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	runtimeDir := filepath.Join(first.ArtifactDir, "project", "__runtime__")
	runtimeEntry := filepath.Join(runtimeDir, "runtime", "index.js")
	expected := compileTestRead(t, runtimeEntry)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "missing-runtime-sentinel")
	if err := os.RemoveAll(runtimeDir); err != nil {
		t.Fatal(err)
	}

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the damaged artifact was kept")
	}
	if got := compileTestRead(t, runtimeEntry); got != expected {
		t.Errorf("runtime entry = %q", got)
	}
}

func TestEvalCompileRebuildsCacheAfterLiveProjectContentsAreTampered(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	runtimeEntry := filepath.Join(first.ArtifactDir, "project", "__runtime__", "runtime", "index.js")
	expected := compileTestRead(t, runtimeEntry)
	unexpected := filepath.Join(first.ArtifactDir, "project", "unexpected.txt")
	compileTestWrite(t, first.ArtifactDir, "project/__runtime__/runtime/index.js", "// tampered cached runtime\n")
	compileTestWrite(t, first.ArtifactDir, "project/unexpected.txt", "not in the compiled artifact\n")
	sentinel := evalTestSentinel(t, first.ArtifactDir, "tampered-project-sentinel")

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) || compileTestExists(unexpected) {
		t.Error("the tampered artifact was kept")
	}
	if got := compileTestRead(t, runtimeEntry); got != expected {
		t.Errorf("runtime entry = %q", got)
	}
}

func TestEvalCompileRebuildsCacheAfterLanggraphJSONIsMalformed(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	langgraphPath := filepath.Join(first.ArtifactDir, "project", "langgraph.json")
	expected := compileTestRead(t, langgraphPath)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "malformed-langgraph-sentinel")
	compileTestWrite(t, first.ArtifactDir, "project/langgraph.json", "{not json\n")

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the damaged artifact was kept")
	}
	if got := compileTestRead(t, langgraphPath); got != expected {
		t.Errorf("langgraph.json = %q", got)
	}
}

func TestEvalCompileRebuildsCacheAfterProjectArchiveIsCorrupt(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	archivePath := filepath.Join(first.ArtifactDir, evalArchiveFile)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "corrupt-archive-sentinel")
	compileTestWrite(t, first.ArtifactDir, evalArchiveFile, "")

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the damaged artifact was kept")
	}
	entries := evalTestArchiveEntries(t, archivePath)
	if _, ok := entries["project/langgraph.json"]; !ok {
		t.Errorf("the archive has no project/langgraph.json: %v", entries)
	}
}

// evalTestArchiveEntries lists an eval archive: each entry's type by name.
func evalTestArchiveEntries(t *testing.T, archivePath string) map[string]byte {
	t.Helper()
	file, err := os.Open(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	decoder, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	archive := tar.NewReader(decoder)
	entries := map[string]byte{}
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			return entries
		}
		if err != nil {
			t.Fatal(err)
		}
		entries[header.Name] = header.Typeflag
	}
}

// The archive holds the compiled project under `project/`, directories
// included, named as the Rust CLI's tar builder names them.
func TestEvalArchiveListsDirectoriesAndFilesUnderProject(t *testing.T) {
	root := evalTestProject(t)

	summary := evalTestMustCompile(t, root)

	entries := evalTestArchiveEntries(t, filepath.Join(summary.ArtifactDir, evalArchiveFile))
	for name, kind := range map[string]byte{
		"project":                              tar.TypeDir,
		"project/__runtime__":                  tar.TypeDir,
		"project/__runtime__/runtime/index.js": tar.TypeReg,
		"project/langgraph.json":               tar.TypeReg,
		"project/.mda-build":                   tar.TypeReg,
	} {
		if got, ok := entries[name]; !ok || got != kind {
			t.Errorf("entry %s: type %q, present %v", name, got, ok)
		}
	}
}

func TestEvalCompileRebuildsCacheAfterBuildMarkerIsWrong(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	markerPath := filepath.Join(first.ArtifactDir, "project", buildMarker)
	expected := compileTestRead(t, markerPath)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "wrong-marker-sentinel")
	compileTestWrite(t, first.ArtifactDir, "project/"+buildMarker, "")

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the damaged artifact was kept")
	}
	if got := compileTestRead(t, markerPath); got != expected {
		t.Errorf("build marker = %q", got)
	}
}

func TestEvalCompileRebuildsCacheAfterManifestGraphIsTampered(t *testing.T) {
	root := evalTestProject(t)

	first := evalTestMustCompile(t, root)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "tampered-graph-sentinel")
	manifest := evalTestManifest(t, first.ArtifactDir)
	manifest.Set("graph", "another-valid-agent")
	evalTestWriteManifest(t, first.ArtifactDir, manifest)

	evalTestMustCompile(t, root)

	if compileTestExists(sentinel) {
		t.Error("the tampered artifact was kept")
	}
	if got := evalTestManifestField(t, first.ArtifactDir, "graph"); got != "eval-agent" {
		t.Errorf("graph = %v", got)
	}
}

func TestEvalCompileRebuildsCacheAfterRuntimeContractIsTampered(t *testing.T) {
	root := evalTestProject(t)
	summary := evalTestMustCompile(t, root)
	cases := []struct {
		field string
		wrong any
	}{
		{"language", "python"},
		{"node_version", "999"},
		{"python_version", "3.11"},
		{"adapter_protocol_version", 99},
		{"runtime_version", "9.9.9"},
	}

	for _, tc := range cases {
		manifest := evalTestManifest(t, summary.ArtifactDir)
		expected, _ := manifest.Get(tc.field)
		if evalJSONEqual(expected, tc.wrong) {
			t.Fatalf("%s is already %v", tc.field, tc.wrong)
		}
		manifest.Set(tc.field, tc.wrong)
		evalTestWriteManifest(t, summary.ArtifactDir, manifest)
		sentinel := evalTestSentinel(t, summary.ArtifactDir, "tampered-"+tc.field+"-sentinel")

		evalTestMustCompile(t, root)

		if compileTestExists(sentinel) {
			t.Errorf("cache reused manifest with stale %s", tc.field)
		}
		if got := evalTestManifestField(t, summary.ArtifactDir, tc.field); !evalJSONEqual(got, expected) {
			t.Errorf("compile did not restore %s: %v", tc.field, got)
		}
	}
}

func TestEvalCompileDoesNotStageHarborRuntimeState(t *testing.T) {
	root := evalTestProject(t)
	evalTestHarborTask(t, root)

	evalTestMustCompile(t, root)

	generated := filepath.Join(root, ".mda", "evals")
	for _, name := range []string{"tasks", "harbor-adapter", "harbor-job.json", "harbor-jobs", "jobs"} {
		if compileTestExists(filepath.Join(generated, name)) {
			t.Errorf("compile wrote %s", name)
		}
	}
}

func TestEvalCompileNeedsNoDatasetAndPreservesUserJobConfig(t *testing.T) {
	root := evalTestProject(t)
	compileTestWrite(t, root, evalDatasetDir+"/harbor-job.json", "user-owned config\n")

	evalTestMustCompile(t, root)

	if got := compileTestRead(t, filepath.Join(root, evalDatasetDir, "harbor-job.json")); got != "user-owned config\n" {
		t.Errorf("job config = %q", got)
	}
	if compileTestExists(filepath.Join(root, ".mda", "evals", "tasks")) {
		t.Error("compile wrote tasks")
	}
}

func TestEvalCompileModelChangeUpdatesManifestAndInvalidatesCache(t *testing.T) {
	root := evalTestProject(t)
	evalTestHarborTask(t, root)

	first := evalTestMustCompile(t, root, "anthropic:claude-sonnet-4-5")
	firstDigest := evalTestDigest(t, first.ArtifactDir)
	sentinel := evalTestSentinel(t, first.ArtifactDir, "model-sentinel")

	second := evalTestMustCompile(t, root, "openai:gpt-5.2")

	if got := evalTestManifestField(t, second.ArtifactDir, "model_name"); got != "openai:gpt-5.2" {
		t.Errorf("model_name = %v", got)
	}
	if got := evalTestManifestField(t, second.ArtifactDir, "model_override"); got != "openai:gpt-5.2" {
		t.Errorf("model_override = %v", got)
	}
	if evalTestDigest(t, second.ArtifactDir) == firstDigest {
		t.Error("the digest did not change")
	}
	if compileTestExists(sentinel) {
		t.Error("the stale artifact was kept")
	}
}

func TestEvalCompileWithoutOverridePreservesDynamicAuthoredModel(t *testing.T) {
	root := evalTestProject(t)
	compileTestWrite(t, root, "agent.ts",
		"const gatewayModel = new ChatOpenAI({ model: \"openai/gpt-5\", "+
			"configuration: { baseURL: \"https://api.smith.langchain.com/api/v1/gateway\" } });\n"+
			"export const agent = defineDeepAgent({ name: \"eval-agent\", model: gatewayModel });\n")

	summary := evalTestMustCompile(t, root)

	if summary.HasModelName {
		t.Errorf("model name = %q", summary.ModelName)
	}
	if got := evalTestManifestField(t, summary.ArtifactDir, "model_name"); got != nil {
		t.Errorf("model_name = %v", got)
	}
	if got := evalTestManifestField(t, summary.ArtifactDir, "model_override"); got != nil {
		t.Errorf("model_override = %v", got)
	}
}

func TestEvalCompileRejectsBlankModelOverride(t *testing.T) {
	root := evalTestProject(t)

	_, err := evalTestCompile(t, root, "   ")

	if err == nil || !strings.Contains(err.Error(), "must not be blank") {
		t.Fatalf("err = %v", err)
	}
}

func TestEvalCompileExplicitModelRecordsOverrideAndInjectsProvider(t *testing.T) {
	root := evalTestProject(t)

	summary := evalTestMustCompile(t, root, "anthropic:claude-sonnet-4-5")

	if got := evalTestManifestField(t, summary.ArtifactDir, "model_name"); got != "anthropic:claude-sonnet-4-5" {
		t.Errorf("model_name = %v", got)
	}
	if got := evalTestManifestField(t, summary.ArtifactDir, "model_override"); got != "anthropic:claude-sonnet-4-5" {
		t.Errorf("model_override = %v", got)
	}
}

// The manifest is the Rust CLI's, key for key and byte for byte.
func TestEvalManifestIsWrittenAsTheRustCLIWritesIt(t *testing.T) {
	root := evalTestProject(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(root))

	summary := evalTestMustCompile(t, root)

	treeHash, err := treeDigest(filepath.Join(summary.ArtifactDir, "project"))
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n" +
		"  \"schema_version\": \"mda.eval-artifact/v2\",\n" +
		"  \"artifact_sha256\": \"" + summary.ArtifactSHA256 + "\",\n" +
		"  \"project_tree_hash\": \"" + treeHash + "\",\n" +
		"  \"language\": \"typescript\",\n" +
		"  \"node_version\": \"22\",\n" +
		"  \"python_version\": null,\n" +
		"  \"graph\": \"eval-agent\",\n" +
		"  \"adapter_protocol_version\": 1,\n" +
		"  \"model_name\": \"openai:gpt-5-mini\",\n" +
		"  \"model_override\": null,\n" +
		"  \"langgraph_api_version\": \"" + LanggraphAPIVersion + "\",\n" +
		"  \"source_revision\": null,\n" +
		"  \"dirty\": true,\n" +
		"  \"runtime_version\": \"0.0.0-test\"\n" +
		"}\n"
	if got := compileTestRead(t, filepath.Join(summary.ArtifactDir, evalManifestFile)); got != want {
		t.Errorf("manifest:\n%s\nwant:\n%s", got, want)
	}
	if len(summary.ArtifactSHA256) != 16 || strings.Trim(summary.ArtifactSHA256, "0123456789abcdef") != "" {
		t.Errorf("digest = %q, want 16 lowercase hex digits", summary.ArtifactSHA256)
	}
}
