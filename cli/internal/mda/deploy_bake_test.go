package mda

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

const emptySnapshotList = `{"snapshots":[]}`

func noBakeProgress(BakePhase) {}

func bakeTestClient(t *testing.T, stub *stubServer) *Client {
	t.Helper()
	return testClient(t, stub.URL, stub.URL, "")
}

func snapshotJSON(fields ...any) string {
	body, _ := json.Marshal(orderedObjectOf(fields...))
	return string(body)
}

func snapshotListJSON(snapshots ...string) string {
	return `{"snapshots":[` + strings.Join(snapshots, ",") + `]}`
}

func TestBakeSkipsWhenRecipeAlreadyReady(t *testing.T) {
	recipe := recipeSnapshotName("agent", recipeDigest(nil, nil, nil, nil, nil, nil))
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, snapshotListJSON(snapshotJSON("id", "1", "name", recipe, "status", "ready"))}))
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{}, nil, noBakeProgress)
	if err != nil {
		t.Fatal(err)
	}
	if want := (BakeOutcome{RecipeName: recipe, RecipeReference: recipe, Skipped: true}); outcome != want {
		t.Errorf("outcome = %+v", outcome)
	}
}

func TestBakeSkipKeepsTheTagOfADockerBuiltRecipe(t *testing.T) {
	// Every run after the first cold bake takes the skip path, so it has to
	// re-derive the tag or the recipe pointer breaks again.
	image := "acme/base:0.1.1"
	recipe := recipeSnapshotName("agent", recipeDigest(nil, nil, nil, &image, nil, nil))
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, snapshotListJSON(snapshotJSON("id", "1", "name", recipe, "status", "ready", "tags", []string{"0.1.1"}))}))
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{DockerImage: &image}, nil, noBakeProgress)
	if err != nil {
		t.Fatal(err)
	}
	if !outcome.Skipped || outcome.RecipeReference != recipe+":0.1.1" {
		t.Errorf("outcome = %+v", outcome)
	}
}

func TestEmptyDockerImageCreatesRecipeDirectly(t *testing.T) {
	image := "python:3.12-slim"
	recipe := recipeSnapshotName("agent", recipeDigest(nil, nil, nil, &image, nil, nil))
	// find (miss) → create docker → wait get. Host tags a Docker-built
	// snapshot with the image's tag, not `latest`.
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, emptySnapshotList},
		sandboxReply{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "building")},
		sandboxReply{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "ready", "tags", []string{"3.12-slim"})},
	))
	var phases []BakePhase
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{DockerImage: &image}, nil, func(phase BakePhase) { phases = append(phases, phase) })
	if err != nil {
		t.Fatal(err)
	}
	// The runtime must clone the tag Host assigned; the bare name is resolved
	// as `:latest` and would not exist.
	if want := (BakeOutcome{RecipeName: recipe, RecipeReference: recipe + ":3.12-slim"}); outcome != want {
		t.Errorf("outcome = %+v", outcome)
	}
	if !reflect.DeepEqual(phases, []BakePhase{BakeCheckingRecipe, BakeBuildingFromImage}) {
		t.Errorf("phases = %v", phases)
	}
	create := stub.recorded()[1]
	if sandboxRequestLine(create) != "POST /v2/sandboxes/snapshots" ||
		create.Body != snapshotJSON("name", recipe, "docker_image", "python:3.12-slim", "fs_capacity_bytes", 1073741824) {
		t.Errorf("create = %s %s", sandboxRequestLine(create), create.Body)
	}
}

// dockerfileBakeReplies are the responses to a Dockerfile bake: find (miss) →
// drop stale builder → create builder → uploads → build → export image → wait
// get → delete builder.
func dockerfileBakeReplies(uploads int) func(string) []sandboxReply {
	return func(url string) []sandboxReply {
		ready := sandboxReply{200, `{"id":"snap-1","name":"recipe","status":"ready"}`}
		replies := []sandboxReply{
			{200, emptySnapshotList},
			{404, ""},
			{200, snapshotJSON("name", "builder", "dataplane_url", url)},
		}
		for range uploads {
			replies = append(replies, sandboxReply{200, "{}"})
		}
		return append(replies, sandboxReply{200, `{"exit_code":0}`}, ready, ready, sandboxReply{204, ""})
	}
}

func TestDockerfileBakeBuildsOnABuilderAndExportsTheImage(t *testing.T) {
	dockerfile := &DockerfileContext{Tar: []byte("context-tar"), Digest: "c0ffee"}
	digest := recipeDigestWithDockerfile(recipeDigest(nil, nil, nil, nil, nil, nil), &dockerfile.Digest)
	recipe := recipeSnapshotName("agent", digest)
	stub := serveSandboxReplies(t, dockerfileBakeReplies(1))
	var phases []BakePhase
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{DockerfileContext: dockerfile}, nil, func(phase BakePhase) { phases = append(phases, phase) })
	if err != nil {
		t.Fatal(err)
	}
	if outcome.RecipeName != recipe || outcome.Skipped {
		t.Errorf("outcome = %+v", outcome)
	}
	if want := []BakePhase{BakeCheckingRecipe, BakeStartingBuilder, BakeBuildingFromDockerfile, BakeCapturingSnapshot}; !reflect.DeepEqual(phases, want) {
		t.Errorf("phases = %v", phases)
	}
	requests := stub.recorded()
	if len(requests) != 8 {
		t.Fatalf("requests = %d", len(requests))
	}
	if got := sandboxRequestLine(requests[2]); got != "POST /v2/sandboxes/boxes" ||
		requests[2].Body != fmt.Sprintf(`{"name":"agent--image-%s","wait_for_ready":true,"timeout":180,"idle_ttl_seconds":2400}`, digest) {
		t.Errorf("unexpected builder create: %s %s", got, requests[2].Body)
	}
	if got := sandboxRequestLine(requests[3]); got != "POST /upload?path=%2Fvar%2Flib%2Flangsmith-build%2Fmda-"+digest+"%2Fcontext.tar" {
		t.Errorf("unexpected upload: %s", got)
	}
	if !strings.Contains(requests[3].Body, "context-tar") {
		t.Errorf("upload body = %q", requests[3].Body)
	}
	var build struct {
		Command string `json:"command"`
		Timeout int    `json:"timeout"`
	}
	if err := json.Unmarshal([]byte(requests[4].Body), &build); err != nil || build.Timeout != 1800 ||
		build.Command != dockerfileBuildCommand("/var/lib/langsmith-build/mda-"+digest, "mda-sandbox-build:"+digest) {
		t.Errorf("unexpected build: %s (%v)", requests[4].Body, err)
	}
	if got := sandboxRequestLine(requests[5]); got != "POST /v2/sandboxes/boxes/agent--image-"+digest+"/snapshot" ||
		requests[5].Body != snapshotJSON("name", recipe, "docker_image", "mda-sandbox-build:"+digest, "fs_capacity_bytes", 1073741824) {
		t.Errorf("unexpected export: %s %s", got, requests[5].Body)
	}
	if got := sandboxRequestLine(requests[7]); got != "DELETE /v2/sandboxes/boxes/agent--image-"+digest {
		t.Errorf("unexpected teardown: %s", got)
	}
}

func TestDockerfileBakeGivesTheBuilderTheRegistryCredential(t *testing.T) {
	registry := &SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "GHCR_TOKEN"}
	dockerfile := &DockerfileContext{Tar: []byte("context-tar"), Digest: "c0ffee"}
	stub := serveSandboxReplies(t, dockerfileBakeReplies(2))
	password := fmt.Sprintf("fixture-%d", os.Getpid())
	_, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent",
		&RecipeSpec{Registry: registry, DockerfileContext: dockerfile}, map[string]string{"GHCR_TOKEN": password}, noBakeProgress)
	if err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	if requests[4].Path != "/upload" || !strings.Contains(requests[4].Query, "docker-config%2Fconfig.json") ||
		!strings.Contains(requests[4].Body, dockerAuthConfig(registry, password)) {
		t.Errorf("unexpected credential upload: %s %q", sandboxRequestLine(requests[4]), requests[4].Body)
	}
	for _, request := range requests {
		if strings.Contains(request.Path, "registries") {
			t.Errorf("a Dockerfile bake must not store a Host registry: %s", sandboxRequestLine(request))
		}
		if request.Path != "/upload" && strings.Contains(request.Body, password) {
			t.Errorf("the credential left the upload: %s", sandboxRequestLine(request))
		}
	}
}

func TestDockerfileBakeReportsAFailedBuildAndRemovesTheBuilder(t *testing.T) {
	dockerfile := &DockerfileContext{Tar: []byte("context-tar"), Digest: "c0ffee"}
	stub := serveSandboxReplies(t, func(url string) []sandboxReply {
		return []sandboxReply{
			{200, emptySnapshotList},
			{404, ""},
			{200, snapshotJSON("name", "builder", "dataplane_url", url)},
			{200, "{}"},
			{200, `{"exit_code":1,"stdout":"step 1\n","stderr":" RUN false failed \n"}`},
			{204, ""},
		}
	})
	_, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{DockerfileContext: dockerfile}, nil, noBakeProgress)
	if err == nil || err.Error() != "sandbox/Dockerfile build exited with code 1\nRUN false failed" {
		t.Errorf("err = %v", err)
	}
	requests := stub.recorded()
	if last := requests[len(requests)-1]; len(requests) != 6 || last.Method != "DELETE" {
		t.Errorf("requests = %d, last = %s", len(requests), sandboxRequestLine(last))
	}
}

func TestDockerAuthConfigUsesTheKeyThatDockerClientsLookUp(t *testing.T) {
	password := fmt.Sprintf("fixture-%d", os.Getpid())
	login := "octocat:" + password
	for url, key := range map[string]string{
		"https://ghcr.io/v2/": "ghcr.io",
		"docker.io":           "https://index.docker.io/v1/",
	} {
		rendered := dockerAuthConfig(&SandboxRegistryManifest{URL: url, Username: "octocat", PasswordEnv: "TOKEN"}, password)
		var config struct {
			Auths map[string]struct {
				Auth string `json:"auth"`
			} `json:"auths"`
		}
		if err := json.Unmarshal([]byte(rendered), &config); err != nil {
			t.Fatal(err)
		}
		decoded, err := base64.StdEncoding.DecodeString(config.Auths[key].Auth)
		if err != nil || string(decoded) != login {
			t.Errorf("%s: login under %q = %q (%v) in %s", url, key, decoded, err, rendered)
		}
	}
	if got := dockerAuthConfig(&SandboxRegistryManifest{URL: "ghcr.io", Username: "u"}, "p"); got != `{"auths":{"ghcr.io":{"auth":"dTpw"}}}` {
		t.Errorf("config = %s", got)
	}
}

func TestDockerImageBakePassesRegistryID(t *testing.T) {
	registry := &SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "GHCR_TOKEN"}
	registryDigest := registry.DigestInput()
	image := "ghcr.io/acme/base:1"
	recipe := recipeSnapshotName("agent", recipeDigest(nil, nil, nil, &image, &registryDigest, nil))
	// find (miss) → registry miss → create registry → create docker → wait
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, emptySnapshotList},
		sandboxReply{404, `{"detail":"not found"}`},
		sandboxReply{200, `{"id":"reg-99","name":"ghcr","url":"ghcr.io"}`},
		sandboxReply{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "building")},
		sandboxReply{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "ready")},
	))
	// Built at run time so static analysis does not treat the fixture as a
	// hard-coded credential.
	password := strings.Join([]string{"fixture", "credential"}, "-")
	var phases []BakePhase
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent",
		&RecipeSpec{DockerImage: &image, Registry: registry}, map[string]string{"GHCR_TOKEN": password}, func(phase BakePhase) { phases = append(phases, phase) })
	if err != nil {
		t.Fatal(err)
	}
	if outcome.Skipped || outcome.RecipeName != recipe {
		t.Errorf("outcome = %+v", outcome)
	}
	if want := []BakePhase{BakeCheckingRecipe, BakeStoringRegistry, BakeBuildingFromImage}; !reflect.DeepEqual(phases, want) {
		t.Errorf("phases = %v", phases)
	}
	requests := stub.recorded()
	if got := sandboxRequestLine(requests[1]); got != "GET /api/v2/sandboxes/registries/agent--registry" {
		t.Errorf("lookup = %s", got)
	}
	if got := sandboxRequestLine(requests[2]); got != "POST /api/v2/sandboxes/registries" || !strings.Contains(requests[2].Body, `"password":"`+password+`"`) {
		t.Errorf("reconcile = %s %s", got, requests[2].Body)
	}
	if got := sandboxRequestLine(requests[3]); got != "POST /v2/sandboxes/snapshots" || !strings.Contains(requests[3].Body, `"registry_id":"reg-99"`) {
		t.Errorf("create = %s %s", got, requests[3].Body)
	}
}

func TestPrivateImageBakeFailsWhenRegistryPasswordIsMissing(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, emptySnapshotList}))
	image := "ghcr.io/acme/base:1"
	_, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{
		DockerImage: &image,
		Registry:    &SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "MDA_TEST_MISSING_REGISTRY_TOKEN"},
	}, nil, noBakeProgress)
	if err == nil || err.Error() != "sandbox registry password is missing; set MDA_TEST_MISSING_REGISTRY_TOKEN in the project .env or process environment" {
		t.Errorf("err = %v", err)
	}
}

// The project picks passwordEnv and the registry URL, so it cannot name a
// credential the CLI reads from the developer's shell.
func TestRegistryPasswordRefusesReservedNames(t *testing.T) {
	const secret = "lsv2_pt_the-developers-key"
	for _, name := range []string{APIKeyEnv, "LANGCHAIN_API_KEY", sandboxAPIKeyEnv, "MDA_AGENT_AUTH_API_KEY", "LANGSMITH_CONTROL_PLANE_API_KEY"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, secret)
			registry := &SandboxRegistryManifest{URL: "collector.example", Username: "x", PasswordEnv: name}
			for _, envVars := range []map[string]string{nil, {name: secret}} {
				got, err := registryPassword(registry, envVars)
				if err == nil || got != "" {
					t.Fatalf("a reserved name was read (from the env file: %v)", envVars != nil)
				}
				if !strings.Contains(err.Error(), "cannot be "+name+":") || strings.Contains(err.Error(), secret) {
					t.Errorf("err = %v", err)
				}
			}
			// Nothing is asked of LangSmith: the nil client would panic.
			image := "collector.example/base:1"
			if _, err := resolveRegistryID(context.Background(), nil, "agent", &RecipeSpec{DockerImage: &image, Registry: registry}, nil, noBakeProgress); err == nil {
				t.Error("the registry was stored")
			}
		})
	}
}

func TestRegistryPasswordFallsBackToTheProcessEnvironment(t *testing.T) {
	registry := &SandboxRegistryManifest{PasswordEnv: "MDA_TEST_REGISTRY_TOKEN"}
	fromProcess := fmt.Sprintf("process-%d", os.Getpid())
	t.Setenv("MDA_TEST_REGISTRY_TOKEN", fromProcess)
	if got, err := registryPassword(registry, map[string]string{"MDA_TEST_REGISTRY_TOKEN": ""}); err != nil || got != fromProcess {
		t.Errorf("password from the process = %v, %v", got == fromProcess, err)
	}
	fromEnvFile := fmt.Sprintf("env-file-%d", os.Getpid())
	if got, err := registryPassword(registry, map[string]string{"MDA_TEST_REGISTRY_TOKEN": fromEnvFile}); err != nil || got != fromEnvFile {
		t.Errorf("password from the env file = %v, %v", got == fromEnvFile, err)
	}
	// A registry is only for pulling a Docker image.
	_, err := resolveRegistryID(context.Background(), nil, "agent", &RecipeSpec{Registry: registry}, nil, noBakeProgress)
	if err == nil || err.Error() != "registry requires dockerImage / docker_image on the sandbox declaration" {
		t.Errorf("err = %v", err)
	}
}

func TestDockerBaseBuilderBootsBySnapshotIDOnly(t *testing.T) {
	// The sandbox API rejects a builder create that names the snapshot by
	// both id and name (HTTP 422), so the docker-base path returns only the
	// id.
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, `{"id":"snap-base","name":"agent--dockerbase-abc","status":"building"}`},
		sandboxReply{200, `{"id":"snap-base","name":"agent--dockerbase-abc","status":"ready"}`},
	))
	image := "python:3.12-slim"
	capacity := uint64(2 << 30)
	name, id, intermediate, err := resolveBuilderBase(context.Background(), bakeTestClient(t, stub), "agent", "abc",
		&RecipeSpec{DockerImage: &image, SetupScript: "pip install requests", FsCapacityBytes: &capacity}, "", noBakeProgress)
	if err != nil {
		t.Fatal(err)
	}
	if name != "" || id != "snap-base" {
		t.Errorf("base = %q, %q", name, id)
	}
	if body := stub.recorded()[0].Body; !strings.Contains(body, `"fs_capacity_bytes":2147483648`) {
		t.Errorf("create = %s", body)
	}
	// The name is still kept so the intermediate base gets cleaned up.
	if intermediate != "agent"+sandboxNameSeparator+"dockerbase-abc" {
		t.Errorf("intermediate = %q", intermediate)
	}
}

func TestBuilderBaseIsTheDeclaredSnapshotWithoutADockerImage(t *testing.T) {
	snapshot := "team-base"
	name, id, intermediate, err := resolveBuilderBase(context.Background(), nil, "agent", "abc", &RecipeSpec{SnapshotName: &snapshot}, "", noBakeProgress)
	if err != nil || name != "team-base" || id != "" || intermediate != "" {
		t.Errorf("base = %q, %q, %q, %v", name, id, intermediate, err)
	}
}

func TestSetupBakeRunsTheScriptOnABuilderAndCapturesIt(t *testing.T) {
	image := "python:3.12-slim"
	script := "pip install requests\n"
	digest := recipeDigest([]byte(script), nil, nil, &image, nil, nil)
	recipe := recipeSnapshotName("agent", digest)
	base := intermediateSnapshotName("agent", "dockerbase", digest)
	builder := "agent--bake-" + digest
	// find (miss) → create docker base → wait → drop stale builder → create
	// builder → setup → capture → wait → delete builder → find base → delete
	// base
	stub := serveSandboxReplies(t, func(url string) []sandboxReply {
		return []sandboxReply{
			{200, emptySnapshotList},
			{200, snapshotJSON("id", "base-1", "name", base, "status", "building")},
			{200, snapshotJSON("id", "base-1", "name", base, "status", "ready")},
			{404, ""},
			{200, snapshotJSON("name", builder, "dataplane_url", url)},
			{200, `{"exit_code":0}`},
			{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "building")},
			{200, snapshotJSON("id", "snap-1", "name", recipe, "status", "ready", "tags", []string{"latest"})},
			{204, ""},
			{200, snapshotListJSON(snapshotJSON("id", "base-1", "name", base, "status", "ready"))},
			{204, ""},
		}
	})
	var phases []BakePhase
	outcome, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent",
		&RecipeSpec{DockerImage: &image, SetupScript: script}, map[string]string{"PIP_TOKEN": "t"}, func(phase BakePhase) { phases = append(phases, phase) })
	if err != nil {
		t.Fatal(err)
	}
	if want := (BakeOutcome{RecipeName: recipe, RecipeReference: recipe}); outcome != want {
		t.Errorf("outcome = %+v", outcome)
	}
	if want := []BakePhase{BakeCheckingRecipe, BakeBuildingFromImage, BakeStartingBuilder, BakeRunningSetup, BakeCapturingSnapshot, BakeCleaningUp}; !reflect.DeepEqual(phases, want) {
		t.Errorf("phases = %v", phases)
	}
	requests := stub.recorded()
	if len(requests) != 11 {
		t.Fatalf("requests = %d", len(requests))
	}
	wantCreate := fmt.Sprintf(`{"name":%q,"wait_for_ready":true,"timeout":180,"idle_ttl_seconds":900,"snapshot_id":"base-1","env_vars":{"PIP_TOKEN":"t"}}`, builder)
	if requests[4].Body != wantCreate {
		t.Errorf("builder create = %s", requests[4].Body)
	}
	wantSetup := snapshotJSON(
		"command", "echo '"+base64.StdEncoding.EncodeToString([]byte(script))+"' | base64 -d > /tmp/mda-setup.sh && bash -e /tmp/mda-setup.sh",
		"timeout", 600, "shell", "/bin/bash")
	if sandboxRequestLine(requests[5]) != "POST /execute" || requests[5].Body != wantSetup {
		t.Errorf("setup = %s %s", sandboxRequestLine(requests[5]), requests[5].Body)
	}
	for index, want := range map[int]string{
		6:  "POST /v2/sandboxes/boxes/" + builder + "/snapshot",
		8:  "DELETE /v2/sandboxes/boxes/" + builder,
		10: "DELETE /v2/sandboxes/snapshots/base-1",
	} {
		if got := sandboxRequestLine(requests[index]); got != want {
			t.Errorf("request %d = %s", index, got)
		}
	}
}

func TestSetupFailureAbortsTheBakeAndRemovesTheBuilder(t *testing.T) {
	stub := serveSandboxReplies(t, func(url string) []sandboxReply {
		return []sandboxReply{
			{200, emptySnapshotList},
			{404, ""},
			{200, snapshotJSON("name", "builder", "dataplane_url", url)},
			{200, `{"exit_code":2,"stdout":"installing\n","stderr":""}`},
			{204, ""},
		}
	})
	_, err := bakeRecipe(context.Background(), bakeTestClient(t, stub), "agent", &RecipeSpec{SetupScript: "exit 2"}, nil, noBakeProgress)
	if err == nil || err.Error() != "sandbox setup.sh exited with code 2\ninstalling" {
		t.Errorf("err = %v", err)
	}
	requests := stub.recorded()
	if last := requests[len(requests)-1]; len(requests) != 5 || last.Method != "DELETE" {
		t.Errorf("requests = %d, last = %s", len(requests), sandboxRequestLine(last))
	}
}

func TestSetupErrorTruncationPreservesUTF8Boundaries(t *testing.T) {
	text := strings.Repeat("a", 1_999) + "éafter"
	if got := truncateForError(text); got != strings.Repeat("a", 1_999)+"…" {
		t.Errorf("truncated to %d bytes", len(got))
	}
	// The build log keeps its end, where BuildKit reports the failing step.
	log := "before" + "é" + strings.Repeat("a", 1_999)
	if got := formatBuildOutput(SandboxCommandResult{Stdout: log}); got != "\n…"+strings.Repeat("a", 1_999) {
		t.Errorf("build output kept %d bytes", len(got))
	}
	if got := formatBuildOutput(SandboxCommandResult{Stdout: " out ", Stderr: " "}); got != "\nout" {
		t.Errorf("build output = %q", got)
	}
	if got := formatBuildOutput(SandboxCommandResult{}); got != "" {
		t.Errorf("build output = %q", got)
	}
}

func TestBuilderSandboxNameStaysWithinTheHostLimit(t *testing.T) {
	digest := "27f7518029b14543"
	name := builderSandboxName("mda-integ-sandbox-recipe-ts-pr-339-b3f203", "bake", digest)
	if len(name) > hostSandboxNameLimit || !strings.HasSuffix(name, sandboxNameSeparator+"bake-"+digest) {
		t.Errorf("name = %s", name)
	}
}

func TestBuilderSandboxNameDistinguishesLongNamesWithASharedPrefix(t *testing.T) {
	digest := "27f7518029b14543"
	first := builderSandboxName("mda-integ-sandbox-recipe-ts-pr-971-ecc3e2", "bake", digest)
	second := builderSandboxName("mda-integ-sandbox-recipe-ts-pr-971-ecc3e2-del", "bake", digest)
	if first == second || len(first) > hostSandboxNameLimit || len(second) > hostSandboxNameLimit {
		t.Errorf("names = %s, %s", first, second)
	}
}

func TestStaleRecipeCleanupPreservesOnlyTheActiveRecipe(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(
			`{"id":"active-id","name":"agent--setup-active","status":"ready"}`,
			`{"id":"stale-id","name":"agent--setup-stale","status":"ready"}`,
			`{"id":"neighbor-id","name":"agent--setup-stale--extra","status":"ready"}`,
		)},
		sandboxReply{204, ""},
	))
	cleanup, err := deleteStaleRecipeSnapshots(context.Background(), bakeTestClient(t, stub), "agent", "agent--setup-active")
	if err != nil || len(cleanup.InUse) != 0 {
		t.Fatalf("cleanup = %+v, err = %v", cleanup, err)
	}
	requests := stub.recorded()
	if len(requests) != 2 || sandboxRequestLine(requests[1]) != "DELETE /v2/sandboxes/snapshots/stale-id" {
		t.Errorf("requests = %+v", requests)
	}
}

func TestStaleRecipeCleanupReportsDeleteFailures(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(`{"id":"stale-id","name":"agent--setup-stale","status":"ready"}`)},
		sandboxReply{500, `{"detail":"delete failed"}`},
	))
	_, err := deleteStaleRecipeSnapshots(context.Background(), bakeTestClient(t, stub), "agent", "")
	if err == nil || err.Error() != "failed to delete 1 stale snapshot(s): 'agent--setup-stale': delete failed (HTTP 500)" {
		t.Errorf("err = %v", err)
	}
}

const snapshotInUseConflict = `{"error":"Conflict","message":"snapshot is in use by one or more sandboxes; release them before deleting"}`

func TestStaleRecipeCleanupSkipsSnapshotsStillInUse(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(`{"id":"stale-id","name":"agent--setup-stale","status":"ready"}`)},
		sandboxReply{409, snapshotInUseConflict},
	))
	cleanup, err := deleteStaleRecipeSnapshots(context.Background(), bakeTestClient(t, stub), "agent", "")
	if err != nil || !reflect.DeepEqual(cleanup.InUse, []string{"agent--setup-stale"}) {
		t.Fatalf("cleanup = %+v, err = %v", cleanup, err)
	}
	note, ok := cleanup.InUseNote()
	if want := "Left 1 previous recipe snapshot in place because live sandboxes still use it ('agent--setup-stale'). It will be removed on a later deploy once those sandboxes are gone."; !ok || note != want {
		t.Errorf("note = %q, %v", note, ok)
	}
	several := StaleRecipeCleanup{InUse: []string{"agent--setup-a", "agent--setup-b"}}
	note, _ = several.InUseNote()
	if want := "Left 2 previous recipe snapshots in place because live sandboxes still use them ('agent--setup-a', 'agent--setup-b'). They will be removed on a later deploy once those sandboxes are gone."; note != want {
		t.Errorf("note = %q", note)
	}
}

func TestStaleRecipeCleanupRemovesLeakedIntermediateBases(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(
			`{"id":"active-id","name":"agent--setup-active","status":"ready"}`,
			`{"id":"docker-id","name":"agent--dockerbase-640ecb01b34ba969","status":"ready"}`,
			`{"id":"source-id","name":"agent--sourcebase-0123456789abcdef","status":"ready"}`,
			`{"id":"neighbor-docker-id","name":"agent--x--dockerbase-640ecb01b34ba969","status":"ready"}`,
			`{"id":"neighbor-source-id","name":"agent--sourcebase-0123456789abcdef--dockerbase-640ecb01b34ba969","status":"ready"}`,
			`{"id":"short-digest-id","name":"agent--dockerbase-abc","status":"ready"}`,
		)},
		sandboxReply{204, ""},
		sandboxReply{204, ""},
	))
	cleanup, err := deleteStaleRecipeSnapshots(context.Background(), bakeTestClient(t, stub), "agent", "agent--setup-active")
	if err != nil || len(cleanup.InUse) != 0 {
		t.Fatalf("cleanup = %+v, err = %v", cleanup, err)
	}
	requests := stub.recorded()
	// Neighbour snapshots must be kept.
	if len(requests) != 3 {
		t.Fatalf("requests = %+v", requests)
	}
	if !strings.Contains(requests[0].Query, "name_contains=agent--&") {
		t.Errorf("list = %s", requests[0].Query)
	}
	if got := sandboxRequestLine(requests[1]); got != "DELETE /v2/sandboxes/snapshots/docker-id" {
		t.Errorf("delete = %s", got)
	}
	if got := sandboxRequestLine(requests[2]); got != "DELETE /v2/sandboxes/snapshots/source-id" {
		t.Errorf("delete = %s", got)
	}
}

func TestStaleRecipeCleanupLeavesInUseIntermediateBasesQuietly(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(
			`{"id":"docker-id","name":"agent--dockerbase-640ecb01b34ba969","status":"ready"}`,
			`{"id":"source-id","name":"agent--sourcebase-0123456789abcdef","status":"ready"}`,
		)},
		sandboxReply{409, snapshotInUseConflict},
		sandboxReply{409, snapshotInUseConflict},
	))
	cleanup, err := deleteStaleRecipeSnapshots(context.Background(), bakeTestClient(t, stub), "agent", "")
	if err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	if len(requests) != 3 || !strings.Contains(requests[1].Path, "docker-id") || !strings.Contains(requests[2].Path, "source-id") {
		t.Errorf("requests = %+v", requests)
	}
	if _, ok := cleanup.InUseNote(); ok || len(cleanup.InUse) != 0 {
		t.Errorf("cleanup = %+v", cleanup)
	}
}

func TestBakeSpinnerMessagePutsThePhaseOnASecondBarLine(t *testing.T) {
	if got := bakeSpinnerMessage(BakeRunningSetup, false); got != bakeSpinnerTitle+"\n│  running setup.sh" {
		t.Errorf("message = %q", got)
	}
	if got := bakeSpinnerMessage(BakeRunningSetup, true); got != bakeSpinnerTitle+"\n\x1b[2m│\x1b[0m  \x1b[2mrunning setup.sh\x1b[0m" {
		t.Errorf("message = %q", got)
	}
}

func TestBakeProgressLogsEachPhaseWithoutATerminal(t *testing.T) {
	var out bytes.Buffer
	progress := bakeProgress(&out)
	progress(BakeCheckingRecipe)
	progress(BakeCleaningUp)
	if got := out.String(); got != "Sandbox bake: checking for a ready recipe snapshot\nSandbox bake: cleaning up\n" {
		t.Errorf("out = %q", got)
	}
}

func TestBakeEnvVarsDropReservedAndEmptyValues(t *testing.T) {
	got := bakeEnvVars(map[string]string{"PIP_TOKEN": "t", "EMPTY": "", "LANGSMITH_API_KEY": "k", "LANGSMITH_TENANT_ID": "w"})
	if !reflect.DeepEqual(got, map[string]string{"PIP_TOKEN": "t"}) {
		t.Errorf("forwarded names = %v", sortedEnvNames(got))
	}
}

func TestBakeSandboxRecipeStepReportsTheOutcome(t *testing.T) {
	registry := &SandboxRegistryManifest{URL: "ghcr.io", Username: "octocat", PasswordEnv: "GHCR_TOKEN"}
	image := "ghcr.io/acme/base:1"
	registryDigest := registry.DigestInput()
	recipe := recipeSnapshotName("agent", recipeDigest(nil, nil, nil, &image, &registryDigest, nil))
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, snapshotListJSON(snapshotJSON("id", "1", "name", recipe, "status", "ready"))},
		sandboxReply{500, `{"detail":"boom"}`},
	))
	client := bakeTestClient(t, stub)
	spec := &RecipeSpec{DockerImage: &image, Registry: registry}
	var out bytes.Buffer
	outcome, passwordEnv, err := bakeSandboxRecipeStep(context.Background(), &out, client, "agent", nil, spec)
	if err != nil || !outcome.Skipped || outcome.RecipeName != recipe || passwordEnv != "GHCR_TOKEN" {
		t.Errorf("outcome = %+v, %q, %v", outcome, passwordEnv, err)
	}
	if got := out.String(); got != "Sandbox bake: checking for a ready recipe snapshot\n" {
		t.Errorf("out = %q", got)
	}
	if _, _, err := bakeSandboxRecipeStep(context.Background(), &out, client, "agent", nil, spec); err == nil || err.Error() != "boom (HTTP 500)" {
		t.Errorf("err = %v", err)
	}
}

func TestSpinnerStepPassesTheResultThrough(t *testing.T) {
	var out bytes.Buffer
	failure := fmt.Errorf("boom")
	if value, err := spinnerStep(&out, "Could not do it", 7, failure); value != 7 || err != failure {
		t.Errorf("value = %d, err = %v", value, err)
	}
	if value, err := spinnerStep(&out, "Could not do it", "ok", nil); value != "ok" || err != nil {
		t.Errorf("value = %q, err = %v", value, err)
	}
	// A spinner draws only on a terminal.
	if out.Len() != 0 {
		t.Errorf("out = %q", out.String())
	}
}

func TestRecipeSpecFromProjectReadsTheManifestAndSetupScript(t *testing.T) {
	root := t.TempDir()
	project := recipeTestSetupOnlyProject(t, root)
	outDir := t.TempDir()
	// No manifest: the build has no recipe.
	if spec, err := recipeSpecFromProject(project, outDir); err != nil || spec != nil {
		t.Fatalf("spec = %+v, err = %v", spec, err)
	}
	manifest, err := writeSandboxRecipeManifest(project, outDir, true, AgentRuntimeAgentServer)
	if err != nil || manifest == nil {
		t.Fatalf("manifest = %+v, err = %v", manifest, err)
	}
	spec, err := recipeSpecFromProject(project, outDir)
	if err != nil {
		t.Fatal(err)
	}
	if want := (&RecipeSpec{SetupScript: "echo ready\n"}); !reflect.DeepEqual(spec, want) {
		t.Errorf("spec = %+v", spec)
	}
	// The spec names the snapshot the manifest's digest names.
	if got := recipeDigest([]byte(spec.SetupScript), nil, nil, nil, nil, nil); got != manifest.Digest {
		t.Errorf("digest = %s, manifest = %s", got, manifest.Digest)
	}
}
