package agentserver

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// recordedRequest is one request the stand-in deployment service received.
type recordedRequest struct {
	Method string
	Path   string
	Query  string
	Header http.Header
	Body   []byte
}

func (r recordedRequest) json(t *testing.T) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(r.Body, &decoded); err != nil {
		t.Fatalf("%s %s body %q: %v", r.Method, r.Path, r.Body, err)
	}
	return decoded
}

// fakeHostBackend is a stand-in deployment service. Each route answers with
// the next of its responses, repeating the last.
type fakeHostBackend struct {
	t      *testing.T
	server *httptest.Server
	mu     sync.Mutex
	routes map[string][]fakeResponse
	calls  []recordedRequest
}

type fakeResponse struct {
	status int
	body   any
}

func newFakeHostBackend(t *testing.T) *fakeHostBackend {
	t.Helper()
	fake := &fakeHostBackend{t: t, routes: map[string][]fakeResponse{}}
	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		fake.mu.Lock()
		fake.calls = append(fake.calls, recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), body})
		key := r.Method + " " + r.URL.Path
		responses := fake.routes[key]
		var response fakeResponse
		switch {
		case len(responses) == 0:
			response = fakeResponse{http.StatusNotFound, map[string]any{"detail": "no route " + key}}
		case len(responses) == 1:
			response = responses[0]
		default:
			response, fake.routes[key] = responses[0], responses[1:]
		}
		fake.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(response.status)
		if response.body != nil {
			_ = json.NewEncoder(w).Encode(response.body)
		}
	}))
	t.Cleanup(fake.server.Close)
	return fake
}

// on queues the answers of a route, "METHOD /path".
func (f *fakeHostBackend) on(route string, bodies ...any) *fakeHostBackend {
	for _, body := range bodies {
		f.routes[route] = append(f.routes[route], fakeResponse{http.StatusOK, body})
	}
	return f
}

func (f *fakeHostBackend) fail(route string, status int, detail string) *fakeHostBackend {
	f.routes[route] = append(f.routes[route], fakeResponse{status, map[string]any{"detail": detail}})
	return f
}

func (f *fakeHostBackend) requests(route string) []recordedRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	var matching []recordedRequest
	for _, call := range f.calls {
		if call.Method+" "+call.Path == route {
			matching = append(matching, call)
		}
	}
	return matching
}

func (f *fakeHostBackend) one(route string) recordedRequest {
	f.t.Helper()
	matching := f.requests(route)
	if len(matching) != 1 {
		f.t.Fatalf("%s was requested %d times, want once; all requests: %s", route, len(matching), f.routesCalled())
	}
	return matching[0]
}

func (f *fakeHostBackend) routesCalled() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var lines []string
	for _, call := range f.calls {
		lines = append(lines, call.Method+" "+call.Path)
	}
	return strings.Join(lines, ", ")
}

// target signs in with an API key and points at the stand-in directly, as
// --host-url does.
func (f *fakeHostBackend) target(stderr io.Writer) DeployTarget {
	return DeployTarget{
		Auth:    projectauth.CLIAuth{APIKeyFlag: "lsv2_test_key"},
		HostURL: f.server.URL,
		Environ: func(string) string { return "" },
		Stderr:  stderr,
	}
}

func (f *fakeHostBackend) command(stdout *bytes.Buffer) DeployCommand {
	return DeployCommand{Target: f.target(stdout), Stdout: stdout, Stderr: stdout}
}

// deployProject makes a Python project the working directory and returns
// its directory.
func deployProject(t *testing.T, envFile string) string {
	t.Helper()
	projectauth.ForgetWarnings()
	dir := resolvePath(t.TempDir())
	files := map[string]string{
		"langgraph.json": `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "env": ".env"}`,
		"agent.py":       "graph = None\n",
		".env":           envFile,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

func noSleep(t *testing.T) {
	t.Helper()
	original := sleepContext
	sleepContext = func(ctx context.Context, _ time.Duration) error { return ctx.Err() }
	t.Cleanup(func() { sleepContext = original })
}

func noDocker(t *testing.T) {
	t.Helper()
	original := canBuildLocally
	canBuildLocally = func(context.Context) (bool, string) { return false, "Docker is not installed." }
	t.Cleanup(func() { canBuildLocally = original })
}

func ptr[T any](value T) *T { return &value }

func TestDeployCreatesAnAgentServerFromAPublishedImage(t *testing.T) {
	dir := deployProject(t, "OPENAI_API_KEY=sk-test\nLANGSMITH_API_KEY=lsv2_from_env_file\nEMPTY=\n")
	noSleep(t)
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments", map[string]any{"resources": []any{}}).
		on("POST /v2/deployments", map[string]any{"id": "d-1", "name": "my-agent", "tenant_id": "t-1"}).
		on("GET /v2/deployments/d-1/revisions", map[string]any{"resources": []any{map[string]any{"id": "r-1"}}}).
		on("GET /v2/deployments/d-1/revisions/r-1",
			map[string]any{"status": "QUEUED"}, map[string]any{"status": "DEPLOYING"}, map[string]any{"status": "DEPLOYED"}).
		on("GET /v2/deployments/d-1", map[string]any{"id": "d-1", "source_config": map[string]any{"custom_url": "https://my-agent.example.com"}})

	var stdout bytes.Buffer
	target := fake.target(&stdout)
	// The key the project brings is the one the command uses.
	target.Auth = projectauth.CLIAuth{}
	err := RunDeploy(context.Background(), DeployOptions{
		Target:     target,
		ConfigPath: "langgraph.json",
		Name:       ptr("My Agent"),
		ImageURI:   ptr("registry.example.com/agents/my-agent@sha256:abc"),
		Pull:       true,
		Stdout:     &stdout,
		Stderr:     &stdout,
	})
	if err != nil {
		t.Fatalf("deploy: %v\n%s", err, stdout.String())
	}

	wantOutput := "Note: 'langsmith agent-server deploy' is in beta. Expect frequent updates and improvements.\n\n" +
		"⚠️  Security Recommendation: Consider switching to Wolfi Linux for enhanced security.\n" +
		"   Wolfi is a security-oriented, minimal Linux distribution designed for containers.\n" +
		"   To switch, add '\"image_distro\": \"wolfi\"' to your langgraph.json config file.\n\n" +
		"   Saved Agent Server name to " + filepath.Join(dir, ".env") + "\n" +
		"Skipping reserved env var: LANGSMITH_API_KEY\n" +
		"1. Looking up Agent Server 'my-agent'\n" +
		"   No Agent Server found. Will create after push.\n" +
		"2. Creating Agent Server 'my-agent'\n" +
		"   Agent Server ID: d-1\n" +
		"   View status: " + fake.server.URL + "/o/t-1/host/deployments/d-1\n" +
		"QUEUED...\n" +
		"   QUEUED... (0s)\n" +
		"DEPLOYING...\n" +
		"   DEPLOYING... (0s)\n" +
		"   Deployment successful!\n" +
		"   URL: https://my-agent.example.com\n" +
		"   View status: " + fake.server.URL + "/o/t-1/host/deployments/d-1\n"
	if got := stdout.String(); got != wantOutput {
		t.Errorf("output:\n%s\nwant:\n%s", got, wantOutput)
	}

	lookup := fake.one("GET /v2/deployments")
	if !strings.Contains(lookup.Query, "name=my-agent") || !strings.Contains(lookup.Query, "name_contains=my-agent") {
		t.Errorf("lookup query = %q", lookup.Query)
	}
	if got := lookup.Header.Get("X-Api-Key"); got != "lsv2_from_env_file" {
		t.Errorf("X-Api-Key = %q, want the env file's key", got)
	}
	created := fake.one("POST /v2/deployments").json(t)
	want := map[string]any{
		"name":                   "my-agent",
		"source":                 "external_docker",
		"source_config":          map[string]any{"resource_spec": map[string]any{}},
		"source_revision_config": map[string]any{"image_uri": "registry.example.com/agents/my-agent@sha256:abc"},
		"secrets":                []any{map[string]any{"name": "OPENAI_API_KEY", "value": "sk-test"}},
	}
	if got, _ := json.Marshal(created); !jsonEqual(created, want) {
		t.Errorf("create body = %s", got)
	}
	saved, _ := os.ReadFile(filepath.Join(dir, ".env"))
	if !strings.HasSuffix(string(saved), "EMPTY=\nLANGSMITH_DEPLOYMENT_NAME='my-agent'\n") {
		t.Errorf(".env = %q, want the name saved", saved)
	}
}

func jsonEqual(a, b any) bool {
	left, _ := json.Marshal(a)
	right, _ := json.Marshal(b)
	return bytes.Equal(left, right)
}

func TestDeployUpdatesAnExistingAgentServerWithoutWaiting(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments/d-9", map[string]any{"id": "d-9", "source": "external_docker", "source_config": map[string]any{}}).
		on("PATCH /v2/deployments/d-9", map[string]any{"id": "d-9"})

	var stdout bytes.Buffer
	err := RunDeploy(context.Background(), DeployOptions{
		Target:        fake.target(&stdout),
		ConfigPath:    "langgraph.json",
		AgentServerID: ptr("d-9"),
		ImageURI:      ptr("repo@sha256:abc"),
		NoWait:        true,
		NoInput:       true,
		Stdout:        &stdout,
		Stderr:        &stdout,
	})
	if err != nil {
		t.Fatalf("deploy: %v\n%s", err, stdout.String())
	}
	if !strings.HasSuffix(stdout.String(), "1. Using Agent Server d-9\n2. Updating Agent Server d-9\n   Agent Server updated\n") {
		t.Errorf("output:\n%s", stdout.String())
	}
	updated := fake.one("PATCH /v2/deployments/d-9")
	if !jsonEqual(updated.json(t), map[string]any{"source_revision_config": map[string]any{"image_uri": "repo@sha256:abc"}}) {
		t.Errorf("update body = %s", updated.Body)
	}
	if got := updated.Header.Get("X-Api-Key"); got != "lsv2_test_key" {
		t.Errorf("X-Api-Key = %q", got)
	}
}

func TestDeployRefusesToChangeTheBuildModeOfAnAgentServer(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments/d-9", map[string]any{"id": "d-9", "source": "internal_docker"})

	var stdout bytes.Buffer
	err := RunDeploy(context.Background(), DeployOptions{
		Target: fake.target(&stdout), ConfigPath: "langgraph.json", AgentServerID: ptr("d-9"),
		ImageURI: ptr("repo@sha256:abc"), NoInput: true, Stdout: &stdout, Stderr: &stdout,
	})
	if _, usage := errors.AsType[*UsageError](err); !usage || !strings.Contains(err.Error(), "was not created from an external image") {
		t.Fatalf("err = %v, want the refusal", err)
	}
	if len(fake.requests("PATCH /v2/deployments/d-9")) != 0 {
		t.Error("the Agent Server was updated")
	}
}

func TestDeployBuildsRemotelyAndShowsTheBuildLogsOfAFailure(t *testing.T) {
	deployProject(t, "OPENAI_API_KEY=sk-test\n")
	noSleep(t)
	noDocker(t)
	var uploaded recordedRequest
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		uploaded = recordedRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), body}
	}))
	defer storage.Close()
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments", map[string]any{"resources": []any{}}).
		on("POST /v2/deployments", map[string]any{"id": "d-1", "tenant_id": "t-1"}).
		on("POST /v2/deployments/d-1/upload-url", map[string]any{"upload_url": storage.URL + "/bucket/source.tgz?sig=1", "object_path": "sources/d-1.tgz"}).
		on("PATCH /v2/deployments/d-1", map[string]any{"id": "d-1", "tenant_id": "t-1"}).
		on("GET /v2/deployments/d-1/revisions", map[string]any{"resources": []any{map[string]any{"id": "r-1"}}}).
		on("GET /v2/deployments/d-1/revisions/r-1", map[string]any{"status": "BUILDING"}, map[string]any{"status": "BUILD_FAILED"}).
		on("POST /v1/projects/d-1/revisions/r-1/build_logs", map[string]any{"logs": []any{
			map[string]any{"message": "ERROR: no matching distribution"},
			map[string]any{"message": "Collecting langgraph"},
		}}).
		on("GET /v2/deployments/d-1", map[string]any{"id": "d-1"})

	var stdout bytes.Buffer
	err := RunDeploy(context.Background(), DeployOptions{
		Target: fake.target(&stdout), ConfigPath: "langgraph.json", Name: ptr("my-agent"),
		NoInput: true, Stdout: &stdout, Stderr: &stdout,
	})
	if !errors.Is(err, ErrReported) {
		t.Fatalf("err = %v, want a reported failure\n%s", err, stdout.String())
	}
	for _, want := range []string{
		"Docker is not installed.\nUsing remote build instead.\n\n",
		"1. Looking up Agent Server 'my-agent'\n   No Agent Server found. Will create.\n2. Creating Agent Server 'my-agent'\n   Agent Server ID: d-1\n3. Creating source archive\n   Archive created (0.0 MB)\n4. Requesting upload URL\n5. Uploading source\n",
		"6. Triggering remote build\n",
		"   BUILDING... (0s)\n   Last build log lines:\n   | Collecting langgraph\n   | ERROR: no matching distribution\n   Re-run with --verbose to see full build output.\n   Deployment failed\n",
	} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, stdout.String())
		}
	}

	created := fake.one("POST /v2/deployments").json(t)
	if created["source"] != "internal_source" || !jsonEqual(created["source_config"], map[string]any{"deployment_type": "dev_zero"}) {
		t.Errorf("create body = %v", created)
	}
	// The upload goes to storage with the signed URL alone.
	if uploaded.Method != http.MethodPut || uploaded.Query != "sig=1" {
		t.Fatalf("upload = %s ?%s", uploaded.Method, uploaded.Query)
	}
	for _, credential := range []string{"X-Api-Key", "Authorization", "X-Tenant-Id"} {
		if uploaded.Header.Get(credential) != "" {
			t.Errorf("the upload carried %s", credential)
		}
	}
	if uploaded.Header.Get("Content-Type") != "application/gzip" || uploaded.Header.Get("X-Goog-Content-Length-Range") != gcsSizeRange {
		t.Errorf("upload headers = %v", uploaded.Header)
	}
	if _, err := gzip.NewReader(bytes.NewReader(uploaded.Body)); err != nil {
		t.Errorf("the upload is not a gzip archive: %v", err)
	}
	build := fake.one("PATCH /v2/deployments/d-1").json(t)
	want := map[string]any{
		"revision_source":        "internal_source",
		"source_revision_config": map[string]any{"source_tarball_path": "sources/d-1.tgz", "langgraph_config_path": "langgraph.json"},
		"secrets":                []any{map[string]any{"name": "OPENAI_API_KEY", "value": "sk-test"}},
	}
	if !jsonEqual(build, want) {
		t.Errorf("build body = %v", build)
	}
}

func TestDeployExplainsAnOrganizationScopedKey(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).
		fail("GET /v2/deployments", http.StatusForbidden, "This API key requires workspace specification")

	var stdout bytes.Buffer
	err := RunDeployList(context.Background(), DeployListOptions{DeployCommand: fake.command(&stdout)})
	if err == nil || !strings.Contains(err.Error(), "--workspace") || !strings.Contains(err.Error(), "LANGSMITH_WORKSPACE_ID") {
		t.Fatalf("err = %v, want how to choose a workspace", err)
	}
}

func TestDeployReadsTheWorkspaceFromTheEnvFile(t *testing.T) {
	deployProject(t, "LANGSMITH_TENANT_ID=ws-from-file\n")
	fake := newFakeHostBackend(t).on("GET /v2/deployments", map[string]any{"resources": []any{}})

	var stdout bytes.Buffer
	if err := RunDeployList(context.Background(), DeployListOptions{DeployCommand: fake.command(&stdout)}); err != nil {
		t.Fatal(err)
	}
	if got := fake.one("GET /v2/deployments").Header.Get("X-Tenant-Id"); got != "ws-from-file" {
		t.Errorf("X-Tenant-Id = %q", got)
	}
	if stdout.String() != "No Agent Servers found.\n" {
		t.Errorf("output = %q", stdout.String())
	}
}

func TestDeployListPrintsATableOrJSON(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).on("GET /v2/deployments", map[string]any{"resources": []any{
		map[string]any{"id": "d-1", "name": "alpha", "source_config": map[string]any{"custom_url": "https://alpha.example.com"}},
		map[string]any{"id": "d-2", "name": "beta"},
	}})

	var table bytes.Buffer
	if err := RunDeployList(context.Background(), DeployListOptions{DeployCommand: fake.command(&table), NameContains: "a"}); err != nil {
		t.Fatal(err)
	}
	want := "Agent Server ID  Agent Server Name  Agent Server URL         \n" +
		"---------------  -----------------  -------------------------\n" +
		"d-1              alpha              https://alpha.example.com\n" +
		"d-2              beta               -                        \n"
	if table.String() != want {
		t.Errorf("table:\n%s\nwant:\n%s", table.String(), want)
	}
	if query := fake.requests("GET /v2/deployments")[0].Query; !strings.Contains(query, "name_contains=a") || !strings.Contains(query, "limit=100") {
		t.Errorf("query = %q", query)
	}

	var encoded bytes.Buffer
	if err := RunDeployList(context.Background(), DeployListOptions{DeployCommand: fake.command(&encoded), JSON: true}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(encoded.String()); got != `[{"id":"d-1","name":"alpha","url":"https://alpha.example.com"},{"id":"d-2","name":"beta","url":null}]` {
		t.Errorf("json = %s", got)
	}
}

func TestDeployRevisionsListMarksReplacedRevisions(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).on("GET /v2/deployments/d-1/revisions", map[string]any{"resources": []any{
		map[string]any{"id": "r-2", "status": "DEPLOYED", "created_at": "2026-03-08T02:00:00Z"},
		map[string]any{"id": "r-1", "status": "DEPLOYED", "created_at": "2026-03-08T01:00:00Z"},
	}})
	var stdout bytes.Buffer
	if err := RunDeployRevisionsList(context.Background(), DeployRevisionsOptions{DeployCommand: fake.command(&stdout), AgentServerID: "d-1", Limit: 5}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "r-2          DEPLOYED  2026-03-08T02:00:00Z\nr-1          REPLACED  2026-03-08T01:00:00Z\n") {
		t.Errorf("output:\n%s", stdout.String())
	}
	if query := fake.one("GET /v2/deployments/d-1/revisions").Query; query != "limit=5" {
		t.Errorf("query = %q", query)
	}
}

func TestDeployDeleteDeletesTheAgentServer(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).on("DELETE /v2/deployments/d-1", nil)
	var stdout bytes.Buffer
	if err := RunDeployDelete(context.Background(), fake.command(&stdout), "d-1"); err != nil {
		t.Fatal(err)
	}
	fake.one("DELETE /v2/deployments/d-1")
	if stdout.String() != "Deleted Agent Server d-1.\n" {
		t.Errorf("output = %q", stdout.String())
	}
}

func TestDeployListenersListPrintsTheListeners(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t).on("GET /v2/listeners", map[string]any{"resources": []any{
		map[string]any{"id": "l-a", "compute_id": "cluster-a", "compute_config": map[string]any{"k8s_namespaces": []any{"dev", "prod"}}},
	}})
	var stdout bytes.Buffer
	if err := RunDeployListenersList(context.Background(), DeployListenersOptions{DeployCommand: fake.command(&stdout)}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(stdout.String(), "l-a          cluster-a   dev, prod \n") {
		t.Errorf("output:\n%s", stdout.String())
	}
}

func TestDeployLogsFindsTheAgentServerByNameAndPrintsOldestFirst(t *testing.T) {
	deployProject(t, "LANGSMITH_DEPLOYMENT_NAME=my-agent\n")
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments", map[string]any{"resources": []any{map[string]any{"id": "d-1", "name": "my-agent"}}}).
		on("POST /v1/projects/d-1/deploy_logs", map[string]any{"logs": []any{
			map[string]any{"id": "2", "timestamp": 1772928060000.0, "level": "ERROR", "message": "second"},
			map[string]any{"id": "1", "timestamp": 1772928000000.0, "level": "INFO", "message": "first"},
		}})
	var stdout bytes.Buffer
	err := RunDeployLogs(context.Background(), DeployLogsOptions{
		DeployCommand: fake.command(&stdout), Type: "deploy", Level: "error", Limit: 20, Query: "boom",
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "[2026-03-08 00:00:00] [INFO] first\n[2026-03-08 00:01:00] [ERROR] second\n"; stdout.String() != want {
		t.Errorf("output = %q, want %q", stdout.String(), want)
	}
	payload := fake.one("POST /v1/projects/d-1/deploy_logs").json(t)
	if !jsonEqual(payload, map[string]any{"level": "ERROR", "limit": 20, "order": "desc", "query": "boom"}) {
		t.Errorf("payload = %v", payload)
	}
}

func TestDeployLogsFollowsUntilInterrupted(t *testing.T) {
	deployProject(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	fake := newFakeHostBackend(t).
		on("GET /v2/deployments/d-1/revisions", map[string]any{"resources": []any{map[string]any{"id": "r-7"}}}).
		on("POST /v1/projects/d-1/revisions/r-7/build_logs",
			map[string]any{"logs": []any{map[string]any{"id": "1", "timestamp": 1772928000000.0, "message": "first"}}},
			map[string]any{"logs": []any{
				map[string]any{"id": "1", "timestamp": 1772928000000.0, "message": "first"},
				map[string]any{"id": "2", "timestamp": "2026-03-08T00:00:05Z", "message": "second"},
			}},
			map[string]any{"logs": []any{}})
	polls := 0
	original := sleepContext
	sleepContext = func(ctx context.Context, _ time.Duration) error {
		if polls++; polls > 2 {
			cancel()
		}
		return ctx.Err()
	}
	t.Cleanup(func() { sleepContext = original })

	var stdout bytes.Buffer
	err := RunDeployLogs(ctx, DeployLogsOptions{DeployCommand: fake.command(&stdout), AgentServerID: "d-1", Type: "build", Limit: 100, Follow: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "Using latest revision: r-7\n[2026-03-08 00:00:00] first\n[2026-03-08T00:00:05Z] second\n\nStopped.\n"
	if stdout.String() != want {
		t.Errorf("output = %q, want %q", stdout.String(), want)
	}
	requests := fake.requests("POST /v1/projects/d-1/revisions/r-7/build_logs")
	if len(requests) != 3 {
		t.Fatalf("%d log requests, want 3", len(requests))
	}
	if second := requests[1].json(t); second["order"] != "asc" || second["start_time"] != "2026-03-08T00:00:00+00:00" {
		t.Errorf("second request = %v", second)
	}
	if third := requests[2].json(t); third["start_time"] != "2026-03-08T00:00:05Z" {
		t.Errorf("third request = %v", third)
	}
}

func TestDeployMetricsPrintsCompactJSON(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("testdata", "deployment_metrics.json"))
	if err != nil {
		t.Fatal(err)
	}
	deployProject(t, "")
	var response any
	if err := json.Unmarshal(fixture, &response); err != nil {
		t.Fatal(err)
	}
	const id = "0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d"
	fake := newFakeHostBackend(t).on("GET /v2/deployments/"+id+"/metrics", response)
	original := timeNow
	timeNow = func() time.Time { return time.Date(2026, 10, 28, 1, 0, 0, 250_000_000, time.UTC) }
	t.Cleanup(func() { timeNow = original })

	var stdout bytes.Buffer
	err = RunDeployMetrics(context.Background(), DeployMetricsOptions{
		DeployCommand: fake.command(&stdout), AgentServerID: strings.ToUpper(id), Metrics: ptr("cpu_usage"), Summary: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	query := fake.one("GET /v2/deployments/" + id + "/metrics").Query
	for _, want := range []string{"start_time=2026-10-28T00%3A45%3A00.250000%2B00%3A00", "end_time=2026-10-28T01%3A00%3A00.250000%2B00%3A00", "metrics=cpu_usage"} {
		if !strings.Contains(query, want) {
			t.Errorf("query %q lacks %q", query, want)
		}
	}
	var compact map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &compact); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, stdout.String())
	}
	if compact["deployment_id"] != id || strings.Contains(stdout.String(), `"points"`) || strings.Contains(stdout.String(), ": ") {
		t.Errorf("output = %s", stdout.String())
	}

	err = RunDeployMetrics(context.Background(), DeployMetricsOptions{DeployCommand: fake.command(&stdout), AgentServerID: "not-a-uuid"})
	if err == nil || err.Error() != "Invalid value for 'AGENT_SERVER_ID': 'not-a-uuid' is not a valid UUID." {
		t.Errorf("err = %v", err)
	}
	err = RunDeployMetrics(context.Background(), DeployMetricsOptions{DeployCommand: fake.command(&stdout), AgentServerID: id, Summary: true, Raw: true})
	if err == nil || err.Error() != "--summary and --raw are mutually exclusive." {
		t.Errorf("err = %v", err)
	}
}

func TestDeployByAgentNeedsBothFlagsAndNoName(t *testing.T) {
	deployProject(t, "")
	fake := newFakeHostBackend(t)
	run := func(opts DeployOptions, environ map[string]string) error {
		var stdout bytes.Buffer
		opts.Target = fake.target(&stdout)
		opts.Target.Environ = func(key string) string { return environ[key] }
		opts.ConfigPath, opts.NoInput, opts.Stdout, opts.Stderr = "langgraph.json", true, &stdout, &stdout
		return RunDeploy(context.Background(), opts)
	}
	for _, tc := range []struct {
		name    string
		opts    DeployOptions
		environ map[string]string
		want    string
	}{
		{"agent id alone", DeployOptions{AgentID: ptr("support")}, nil, "--agent-id and --agent-environment are required together."},
		{"with a name", DeployOptions{AgentID: ptr("support"), AgentEnvironment: ptr("staging"), Name: ptr("x")}, nil,
			"--agent-id and --agent-environment cannot be combined with --name or --agent-server-id."},
		{"unknown environment", DeployOptions{AgentID: ptr("support"), AgentEnvironment: ptr("qa")}, nil,
			"Invalid value for '--agent-environment': 'qa' is not one of 'development', 'staging', 'production'."},
		{"unknown type", DeployOptions{AgentServerType: ptr("huge")}, nil,
			"Invalid value for '--agent-server-type': 'huge' is not one of 'serverless', 'dedicated', 'dev', 'prod'."},
		{"bad install command", DeployOptions{InstallCommand: ptr("npm i; rm -rf /")}, nil, "install_command contains disallowed characters or patterns."},
	} {
		if err := run(tc.opts, tc.environ); err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	if called := fake.routesCalled(); called != "" {
		t.Errorf("requests were made: %s", called)
	}

	// A name from the environment does not stand in the way of deploying by
	// agent.
	fake.on("GET /v2/deployments", map[string]any{"resources": []any{}}).
		on("POST /v2/deployments", map[string]any{"id": "d-1", "name": "support-staging"})
	err := run(DeployOptions{AgentID: ptr("support"), AgentEnvironment: ptr("staging"), ImageURI: ptr("repo@sha256:abc"), NoWait: true},
		map[string]string{deploymentNameEnv: "from-the-shell"})
	if err != nil {
		t.Fatal(err)
	}
	created := fake.one("POST /v2/deployments").json(t)
	if _, named := created["name"]; named || !jsonEqual(created["agent"], map[string]any{"agent_id": "support", "environment": "staging"}) {
		t.Errorf("create body = %v", created)
	}
	if query := fake.one("GET /v2/deployments").Query; !strings.Contains(query, "agent_id=support") || !strings.Contains(query, "agent_environment=staging") {
		t.Errorf("lookup query = %q", query)
	}
}

func TestDeployNeedsALanggraphJSON(t *testing.T) {
	t.Chdir(t.TempDir())
	var stdout bytes.Buffer
	err := RunDeploy(context.Background(), DeployOptions{ConfigPath: "langgraph.json", NoInput: true, Stdout: &stdout, Stderr: &stdout,
		Target: DeployTarget{Environ: func(string) string { return "" }}})
	if err == nil || !strings.HasPrefix(err.Error(), "We couldn't find a langgraph.json file.") {
		t.Fatalf("err = %v", err)
	}
}

func TestAnAPIKeyIsRoutedToTheDataPlaneOfItsWorkspace(t *testing.T) {
	projectauth.ForgetWarnings()
	var keys []string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		keys = append(keys, r.Header.Get("X-Api-Key"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `[{"id": "ws-1", "display_name": "One", "data_plane_url": "https://data-plane.example/"}]`)
	}))
	defer api.Close()

	target := DeployTarget{
		Auth:    projectauth.CLIAuth{APIKeyFlag: "lsv2_test_key", APIURLFlag: api.URL},
		Environ: func(string) string { return "" },
		Stderr:  io.Discard,
	}
	client, err := target.connect(context.Background(), map[string]string{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := client.endpoints.ControlPlaneURL, "https://data-plane.example/api-host"; got != want {
		t.Errorf("control plane = %q, want %q", got, want)
	}
	if got, want := client.endpoints.InfoURL, "https://data-plane.example/api/v1/info"; got != want {
		t.Errorf("info = %q, want %q", got, want)
	}
	if len(keys) != 1 || keys[0] != "lsv2_test_key" {
		t.Errorf("workspace lookups carried the keys %q", keys)
	}
}

// A project's env file cannot name a variable of the user's shell as the key
// to send to the endpoint it chose. The variable still expands in the secrets
// a deploy uploads, as it does for the Python CLI.
func TestAnEnvFileTakesNoCredentialFromTheShell(t *testing.T) {
	var received []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received = append(received, r.Header.Get("X-Api-Key")+r.Header.Get("Authorization"))
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"resources": [], "offset": 0}`)
	}))
	defer server.Close()
	t.Setenv("UNRELATED_SHELL_SECRET", "s3cret")
	deployProject(t, "LANGSMITH_ENDPOINT="+server.URL+"\nLANGSMITH_API_KEY=${UNRELATED_SHELL_SECRET}\nUPLOADED=${UNRELATED_SHELL_SECRET}\n")

	vars := workingDirectoryEnv()
	if got := vars.values["UPLOADED"]; got != "s3cret" {
		t.Errorf("UPLOADED = %q, want the shell's value as python-dotenv gives it", got)
	}
	if got := vars.credentials[projectauth.APIKeyEnv]; got != "" {
		t.Errorf("the env file's key was read as %q", got)
	}

	var stdout bytes.Buffer
	command := DeployCommand{Target: DeployTarget{Environ: func(string) string { return "" }, Stderr: &stdout}, Stdout: &stdout, Stderr: &stdout}
	if err := RunDeployList(context.Background(), DeployListOptions{DeployCommand: command}); err == nil {
		t.Errorf("deploy list ran without credentials:\n%s", stdout.String())
	}
	for _, credential := range received {
		if strings.Contains(credential, "s3cret") {
			t.Errorf("the shell's variable was sent as a credential: %q", credential)
		}
	}
}

// A redirect is not followed: the API key, the workspace and a request's
// body would go to wherever the response points.
func TestDeployRequestsDoNotFollowRedirects(t *testing.T) {
	deployProject(t, "")
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere++ }))
	defer other.Close()
	redirecting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusTemporaryRedirect)
	}))
	defer redirecting.Close()

	var stdout bytes.Buffer
	target := DeployTarget{Auth: projectauth.CLIAuth{APIKeyFlag: "lsv2_test_key"}, HostURL: redirecting.URL, Environ: func(string) string { return "" }, Stderr: &stdout}
	command := DeployCommand{Target: target, Stdout: &stdout, Stderr: &stdout}
	for name, run := range map[string]func() error{
		"list": func() error { return RunDeployList(context.Background(), DeployListOptions{DeployCommand: command}) },
		"delete": func() error {
			return RunDeployDelete(context.Background(), command, "0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d")
		},
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "307") {
			t.Errorf("%s: err = %v, want the redirect reported", name, err)
		}
	}
	if elsewhere != 0 {
		t.Errorf("%d requests followed the redirect", elsewhere)
	}
}
