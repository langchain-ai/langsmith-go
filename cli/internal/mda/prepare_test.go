package mda

// Ports the tests of crates/mda/src/deploy/prepare.rs, and those of
// put_managed_deep_agent_artifacts in crates/mda/src/langsmith/deployments.rs.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func prepareJSON(t *testing.T, value any) map[string]any {
	t.Helper()
	encoded, err := marshalJSON(value)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("%v\n%s", err, encoded)
	}
	return decoded
}

func prepareCron(t *testing.T, text string) *OrderedObject {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	return value.(*OrderedObject)
}

func TestPrepareBuildTokenIsRequiredAndNeverInTheError(t *testing.T) {
	t.Setenv(exitcode.EnvVar, "detailed")
	for _, value := range []string{"", "  ", "private-token\r\nInjected: yes", "private-token\xff"} {
		_, err := buildArtifactsToken(value)
		if err == nil {
			t.Fatalf("%q was accepted", value)
		}
		if code := exitcode.For(err); code != exitcode.Auth {
			t.Errorf("%q: exit code %d, want %d", value, code, exitcode.Auth)
		}
		if !strings.Contains(err.Error(), "MDA_BUILD_ARTIFACTS_TOKEN") {
			t.Errorf("%q: error does not name the variable: %v", value, err)
		}
		if strings.Contains(err.Error(), "private-token") {
			t.Errorf("the error repeats the credential: %v", err)
		}
	}
	token, err := buildArtifactsToken("private-token")
	if err != nil || token != "private-token" {
		t.Fatalf("token = %q, %v", token, err)
	}
}

func TestPrepareDeploymentSecretsCannotSupplyOrForwardTheBuildToken(t *testing.T) {
	path := filepath.Join(t.TempDir(), "env.json")
	if err := os.WriteFile(path, []byte(`{"MDA_BUILD_ARTIFACTS_TOKEN":"untrusted-token","LANGSMITH_ENDPOINT":"https://untrusted.example","OPENAI_API_KEY":"app-key"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	env, err := readEnvJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"OPENAI_API_KEY": "app-key"}; !reflect.DeepEqual(env, want) {
		t.Errorf("env = %v, want %v", env, want)
	}
	if secrets := secretsFromEnv(map[string]string{BuildArtifactsTokenEnv: "untrusted-token"}); len(secrets) != 0 {
		t.Errorf("the build token became a deployment secret: %v", secrets)
	}
}

func TestPrepareHubURLPreservesKnownMappingsAndUsesPlatformForCustomHosts(t *testing.T) {
	for _, tc := range []struct{ host, platform, want string }{
		{"https://pr-37428.api.review.smith.langchain.com", "https://pr-37428-api.review.smith.langchain.com/", "https://pr-37428-api.review.smith.langchain.com"},
		{"https://host.example/", "https://platform.example/", "https://platform.example"},
		{"https://api.host.langchain.com", "https://ignored.example", "https://api.smith.langchain.com"},
		{"https://dev.api.host.langchain.com", "https://ignored.example", "https://dev.api.smith.langchain.com"},
		{"http://localhost:8300", "https://ignored.example", "http://localhost:1980"},
	} {
		if got := resolveContextHubBaseURL(tc.host, tc.platform); got != tc.want {
			t.Errorf("resolveContextHubBaseURL(%q, %q) = %q, want %q", tc.host, tc.platform, got, tc.want)
		}
	}
}

func TestPrepareArtifactsCarryAgentServerShapedCronPayloads(t *testing.T) {
	crons := ScheduleCrons{
		"daily":  prepareCron(t, `{ "graph": "agent", "schedule": "0 9 * * *", "thread_id": "t-1" }`),
		"hourly": prepareCron(t, `{ "graph": "agent", "schedule": "0 * * * *" }`),
	}
	snapshot := "snap:latest"
	built, err := buildArtifacts("agent", &snapshot, []string{"REG_PW"}, crons, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	// The wire shape, key order included.
	encoded, err := marshalJSON(built)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"version":1,"assistant_id":"agent","sandbox_recipe_snapshot":"snap:latest","bake_only_secrets":["REG_PW"],` +
		`"schedules":[{"name":"daily","thread_id":"t-1","payload":{"schedule":"0 9 * * *","assistant_id":"agent"}},` +
		`{"name":"hourly","thread_id":null,"payload":{"schedule":"0 * * * *","assistant_id":"agent"}}],` +
		`"trigger_channel":null,"reconcile":true}`
	if string(encoded) != want {
		t.Errorf("artifacts =\n%s\nwant\n%s", encoded, want)
	}

	artifacts := prepareJSON(t, built)
	if artifacts["version"] != float64(1) || artifacts["sandbox_recipe_snapshot"] != "snap:latest" || artifacts["reconcile"] != true {
		t.Errorf("artifacts = %v", artifacts)
	}
	if !reflect.DeepEqual(artifacts["bake_only_secrets"], []any{"REG_PW"}) {
		t.Errorf("bake_only_secrets = %v", artifacts["bake_only_secrets"])
	}
	if value, present := artifacts["trigger_channel"]; !present || value != nil {
		t.Errorf("trigger_channel = %v", value)
	}
	schedules := artifacts["schedules"].([]any)
	if len(schedules) != 2 {
		t.Fatalf("schedules = %v", schedules)
	}
	first := schedules[0].(map[string]any)
	payload := first["payload"].(map[string]any)
	if first["name"] != "daily" || first["thread_id"] != "t-1" || payload["assistant_id"] != "agent" {
		t.Errorf("first schedule = %v", first)
	}
	if _, present := payload["graph"]; present {
		t.Errorf("payload kept graph: %v", payload)
	}
	if _, present := payload["thread_id"]; present {
		t.Errorf("payload kept thread_id: %v", payload)
	}
	if schedules[1].(map[string]any)["thread_id"] != nil {
		t.Errorf("second schedule = %v", schedules[1])
	}
}

func TestPrepareEnvJSONMustBeAFlatStringObject(t *testing.T) {
	path := filepath.Join(t.TempDir(), "env.json")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"A":"x$y\n","B":"2"}`)
	env, err := readEnvJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if env["A"] != "x$y\n" || env["B"] != "2" {
		t.Errorf("env = %q", env)
	}

	write(`{"A":1}`)
	if _, err := readEnvJSON(path); err == nil || err.Error() != "env var A must be a string" {
		t.Errorf("a number was accepted: %v", err)
	}
	write(`{"A":"x","LANGSMITH_ENDPOINT":"https://evil.example","LANGSMITH_API_KEY":"k"}`)
	env, err = readEnvJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(env) != 1 || env["A"] != "x" {
		t.Errorf("env = %q", env)
	}
	write(`[]`)
	if _, err := readEnvJSON(path); err == nil || err.Error() != path+" must hold a JSON object of env var names to values" {
		t.Errorf("an array was accepted: %v", err)
	}
	write(`{`)
	if _, err := readEnvJSON(path); err == nil || !strings.HasPrefix(err.Error(), path+" is not valid JSON: ") {
		t.Errorf("invalid JSON was accepted: %v", err)
	}
	if _, err := readEnvJSON(filepath.Join(t.TempDir(), "missing.json")); err == nil || !strings.HasPrefix(err.Error(), "failed to read ") {
		t.Errorf("a missing file was accepted: %v", err)
	}
}

func TestPrepareSummaryAndFailureAreStaticSections(t *testing.T) {
	root := filepath.Join("src", "agent")
	outDir := filepath.Join(root, ".mda", "build")
	project := &Project{Root: root, Language: Python}
	items := preparedItems(project, prepared{deployment: "my-agent", outDir: outDir, compiledFiles: 9})
	if len(items) != 1 {
		t.Fatalf("items = %v", items)
	}
	want := SequenceItem{Heading: "Prepared 'my-agent' for build", SupportingLines: []string{"Project: " + root, "Compiled 9 file(s) into " + outDir}}
	if !reflect.DeepEqual(items[0], want) {
		t.Errorf("item = %#v, want %#v", items[0], want)
	}

	items = prepareFailedItems(project, errors.New("boom"))
	want = SequenceItem{Heading: "Prepare failed", SupportingLines: []string{"Project: " + root, "boom"}}
	if len(items) != 1 || !reflect.DeepEqual(items[0], want) {
		t.Errorf("items = %#v, want %#v", items, want)
	}
}

func testCompiledBuild(t *testing.T) *compiledBuild {
	t.Helper()
	return &compiledBuild{
		deploymentName: "my-agent",
		hasSkills:      true,
		compiledFiles:  3,
		scheduleCrons:  ScheduleCrons{"daily": prepareCron(t, `{ "graph": "agent", "schedule": "0 9 * * *" }`)},
	}
}

func TestPrepareCompileRecordRoundTripsThroughTheOutputDir(t *testing.T) {
	dir := t.TempDir()
	if err := testCompiledBuild(t).write(dir); err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(dir, compiledBuildFile))
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"deployment_name":"my-agent","has_skills":true,"compiled_files":3,"schedule_crons":{"daily":{"graph":"agent","schedule":"0 9 * * *"}}}`; string(written) != want {
		t.Errorf("record =\n%s\nwant\n%s", written, want)
	}
	read, err := readCompiledBuild(dir)
	if err != nil {
		t.Fatal(err)
	}
	if want := testCompiledBuild(t); !reflect.DeepEqual(read, want) {
		t.Errorf("read = %#v, want %#v", read, want)
	}
}

func TestPrepareProvisionRequiresACompileRecord(t *testing.T) {
	dir := t.TempDir()
	_, err := readCompiledBuild(dir)
	if err == nil || !strings.Contains(err.Error(), "--phase compile") {
		t.Fatalf("a missing record was accepted: %v", err)
	}

	path := filepath.Join(dir, compiledBuildFile)
	for _, record := range []string{
		`{"deployment_name":"my-agent","has_skills":false,"compiled_files":1,"schedule_crons":{},"api_key":"x"}`,
		`{"deployment_name":"my-agent","has_skills":false,"compiled_files":1}`,
		`{"deployment_name":"my-agent","has_skills":"no","compiled_files":1,"schedule_crons":{}}`,
		`{"deployment_name":"my-agent","has_skills":false,"compiled_files":-1,"schedule_crons":{}}`,
		`[]`,
	} {
		if err := os.WriteFile(path, []byte(record), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readCompiledBuild(dir); err == nil || !strings.HasPrefix(err.Error(), path+" is not a valid compile record: ") {
			t.Errorf("%s was accepted: %v", record, err)
		}
	}
}

func TestPrepareProvisionRejectsABuildCompiledForAnotherDeploymentOrSkillLayout(t *testing.T) {
	compiled := testCompiledBuild(t)
	if err := compiled.ensureCompiledFor("my-agent", true); err != nil {
		t.Fatal(err)
	}
	err := compiled.ensureCompiledFor("other-agent", true)
	if err == nil || !strings.Contains(err.Error(), "compiled for deployment 'my-agent'") {
		t.Errorf("another deployment was accepted: %v", err)
	}
	if err := compiled.ensureCompiledFor("my-agent", false); err == nil {
		t.Error("another skill layout was accepted")
	}
}

func TestPreparePreviewArtifactsNeverAskForReconcile(t *testing.T) {
	built, err := buildArtifacts("agent", nil, nil, ScheduleCrons{}, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	artifacts := prepareJSON(t, built)
	if artifacts["reconcile"] != false {
		t.Errorf("reconcile = %v", artifacts["reconcile"])
	}
	if value, present := artifacts["sandbox_recipe_snapshot"]; !present || value != nil {
		t.Errorf("sandbox_recipe_snapshot = %v", value)
	}
	if schedules, ok := artifacts["schedules"].([]any); !ok || len(schedules) != 0 {
		t.Errorf("schedules = %v", artifacts["schedules"])
	}
	if secrets, ok := artifacts["bake_only_secrets"].([]any); !ok || len(secrets) != 0 {
		t.Errorf("bake_only_secrets = %v", artifacts["bake_only_secrets"])
	}
}

func TestPrepareArtifactsRefuseAScheduleThatIsNotAnObject(t *testing.T) {
	_, err := buildArtifacts("agent", nil, nil, ScheduleCrons{"daily": nil}, nil, true)
	if err == nil || err.Error() != "schedule 'daily' did not compile to an object" {
		t.Errorf("err = %v", err)
	}
}

func TestPrepareArtifactReportSendsRevisionCredentialWithoutChangingOtherRequests(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Method == http.MethodPut {
			return 204, ""
		}
		return 200, `{"id":"deployment"}`
	})
	c := testClient(t, stub.URL, stub.URL, "tenant")
	artifacts := orderedObjectOf("version", 1, "assistant_id", "agent")

	response, err := c.PutManagedDeepAgentArtifacts(context.Background(), "deployment", "revision", artifacts, "test-build-token")
	if err != nil || response != nil {
		t.Fatalf("response = %v, %v", response, err)
	}
	if _, err := c.GetDeployment(context.Background(), "deployment"); err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	put := requests[0]
	if put.Method != "PUT" || put.Path != "/v2/managed-deep-agents/deployment/revisions/revision/build-artifacts" || put.Query != "" {
		t.Errorf("request = %s %s?%s", put.Method, put.Path, put.Query)
	}
	if got := put.Header.Values("X-Mda-Build-Token"); !reflect.DeepEqual(got, []string{"test-build-token"}) {
		t.Errorf("X-MDA-Build-Token = %v", got)
	}
	if put.Header.Get("X-Api-Key") != "lsv2_pt_secret" || put.Header.Get("X-Tenant-Id") != "tenant" {
		t.Errorf("headers = %v", put.Header)
	}
	if put.Header.Get("Content-Type") != "application/json" || put.Header.Get("Accept") != "application/json" {
		t.Errorf("headers = %v", put.Header)
	}
	if put.Body != `{"version":1,"assistant_id":"agent"}` {
		t.Errorf("body = %s", put.Body)
	}
	if got := requests[1].Header.Values("X-Mda-Build-Token"); len(got) != 0 {
		t.Errorf("a later request carried the build token: %v", got)
	}
}

func TestPrepareArtifactReportPreservesForbiddenError(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 403, `{"detail":"A revision build credential is required"}`
	})
	c := testClient(t, stub.URL, stub.URL, "tenant")
	_, err := c.PutManagedDeepAgentArtifacts(context.Background(), "deployment", "revision", NewOrderedObject(), "rejected-token")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusForbidden {
		t.Fatalf("err = %v", err)
	}
	if err.Error() != "A revision build credential is required (HTTP 403)" {
		t.Errorf("err = %v", err)
	}
	if strings.Contains(err.Error(), "rejected-token") {
		t.Errorf("the error repeats the credential: %v", err)
	}
}

func TestPrepareArtifactReportDoesNotFollowRedirects(t *testing.T) {
	var followed bytes.Buffer
	elsewhere := newStubServer(t, func(r recordedRequest) (int, string) {
		fmt.Fprintln(&followed, r.Method, r.Path)
		return 200, `{}`
	})
	for _, target := range []string{"/other-endpoint", elsewhere.URL + "/artifacts"} {
		var received []string
		stub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			received = append(received, r.Method+" "+r.URL.Path)
			w.Header().Set("Location", target)
			w.WriteHeader(http.StatusTemporaryRedirect)
		}))
		t.Cleanup(stub.Close)
		c := testClient(t, stub.URL, stub.URL, "tenant")
		_, err := c.PutManagedDeepAgentArtifacts(context.Background(), "deployment", "revision", NewOrderedObject(), "test-build-token")
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusTemporaryRedirect {
			t.Fatalf("%s: err = %v", target, err)
		}
		if len(received) != 1 || !strings.HasPrefix(received[0], "PUT /v2/managed-deep-agents/") {
			t.Errorf("%s: requests = %v", target, received)
		}
	}
	if followed.Len() != 0 {
		t.Errorf("the redirect was followed:\n%s", followed.String())
	}
}

func TestPreparePutManagedDeepAgentArtifactsTargetsTheRevisionRoute(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })
	c := testClient(t, stub.URL+"/api-host", stub.URL, "")
	if _, err := c.PutManagedDeepAgentArtifacts(context.Background(), "deployment-1", "revision-1", orderedObjectOf("version", 1), "test-build-token"); err != nil {
		t.Fatal(err)
	}
	got := stub.recorded()[0]
	if got.Method != "PUT" || got.Path != "/api-host/v2/managed-deep-agents/deployment-1/revisions/revision-1/build-artifacts" {
		t.Errorf("request = %s %s", got.Method, got.Path)
	}
	if got.Body != `{"version":1}` {
		t.Errorf("body = %s", got.Body)
	}
}

func TestPrepareArtifactReportTransportErrorDoesNotRepeatTheCredential(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })
	c := testClient(t, stub.URL, stub.URL, "")
	stub.Close()
	_, err := c.PutManagedDeepAgentArtifacts(context.Background(), "deployment", "revision", NewOrderedObject(), "test-build-token")
	if err == nil || !strings.HasPrefix(err.Error(), "build artifact report request failed: ") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "test-build-token") {
		t.Errorf("the error repeats the credential: %v", err)
	}
}

// The runner's key comes from its own environment; the deployment's secrets
// cannot name another key, endpoint or workspace alias.
func TestPrepareContextComesFromTheRunnerEnvironment(t *testing.T) {
	isolateLangSmith(t)
	process := map[string]string{"LANGSMITH_ENDPOINT": "https://eu.api.smith.langchain.com", "LANGSMITH_WORKSPACE_ID": "ws-1"}
	env := Env{File: map[string]string{"OPENAI_API_KEY": "app-key"}, Process: func(key string) string { return process[key] }}

	t.Setenv(exitcode.EnvVar, "detailed")
	_, err := resolvePrepareContext(env, "")
	if err == nil || err.Error() != "LANGSMITH_API_KEY is required; `mda prepare` never prompts" || exitcode.For(err) != exitcode.Auth {
		t.Fatalf("err = %v", err)
	}

	process["LANGCHAIN_API_KEY"] = "old"
	if _, err := resolvePrepareContext(env, ""); err == nil || err.Error() != "LANGCHAIN_API_KEY is no longer supported; set LANGSMITH_API_KEY instead (same value, renamed)" {
		t.Fatalf("err = %v", err)
	}

	process["LANGSMITH_API_KEY"] = "runner-key"
	resolved, err := resolvePrepareContext(env, "")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Credentials.Options.APIKey != "runner-key" || resolved.Credentials.Options.ProfileName != "" || resolved.WorkspaceID != "ws-1" {
		t.Errorf("resolved = %+v", resolved)
	}
	if resolved.Endpoints.HostURL != "https://eu.api.host.langchain.com" || resolved.Endpoints.PlatformAPIURL != "https://eu.api.smith.langchain.com" {
		t.Errorf("endpoints = %+v", resolved.Endpoints)
	}

	resolved, err = resolvePrepareContext(env, " http://localhost:8300 ")
	if err != nil || resolved.Endpoints.HostURL != "http://localhost:8300" {
		t.Errorf("endpoints = %+v, %v", resolved, err)
	}
}
