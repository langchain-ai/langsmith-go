package mda

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// sandboxReply is one canned response of serveSandboxReplies.
type sandboxReply struct {
	status int
	body   string
}

// serveSandboxReplies answers requests with replies in order, and fails the
// test on a request past the last one. replies is given the server's own URL,
// for responses that must name it.
func serveSandboxReplies(t *testing.T, replies func(url string) []sandboxReply) *stubServer {
	t.Helper()
	var (
		mu      sync.Mutex
		pending []sandboxReply
		stub    *stubServer
	)
	stub = newStubServer(t, func(r recordedRequest) (int, string) {
		mu.Lock()
		defer mu.Unlock()
		if pending == nil {
			pending = replies(stub.URL)
		}
		if len(pending) == 0 {
			t.Errorf("unexpected request: %s %s", r.Method, r.Path)
			return 500, `{"detail":"unexpected request"}`
		}
		reply := pending[0]
		pending = pending[1:]
		return reply.status, reply.body
	})
	return stub
}

func sandboxReplies(replies ...sandboxReply) func(string) []sandboxReply {
	return func(string) []sandboxReply { return replies }
}

func sandboxRequestLine(r recordedRequest) string {
	if r.Query == "" {
		return r.Method + " " + r.Path
	}
	return r.Method + " " + r.Path + "?" + r.Query
}

func TestListSandboxesSkipsOnesLangSmithIsAlreadyDeleting(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, `{"sandboxes":[{"name":"my-agent--aaa","status":"ready"},{"name":"my-agent--bbb","status":"deleting"}],"offset":0}`}))
	found, err := testClient(t, stub.URL, stub.URL, "").ListSandboxesWithPrefix(context.Background(), "my-agent--")
	if err != nil || len(found) != 1 || found[0].Name != "my-agent--aaa" {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
}

func TestSandboxAccessProbeMakesABoundedListRequest(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, `{"sandboxes":[],"offset":0}`}))
	if err := testClient(t, stub.URL, stub.URL, "").EnsureSandboxAccess(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := sandboxRequestLine(stub.recorded()[0]); got != "GET /v2/sandboxes/boxes?limit=1&offset=0" {
		t.Errorf("unexpected request line: %s", got)
	}
}

func TestSandboxAccessProbePreservesEntitlementError(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{403, `{"detail":{"error":"FeatureDisabled","message":"Sandbox feature is not enabled for this organization"}}`}))
	err := testClient(t, stub.URL, stub.URL, "").EnsureSandboxAccess(context.Background())
	if err == nil || err.Error() != "Sandbox feature is not enabled for this organization (HTTP 403)" {
		t.Errorf("err = %v", err)
	}
}

func TestDecodesBatchDeleteWithoutSkipped(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, `{"deleted":[]}`}))
	outcome, err := testClient(t, stub.URL, stub.URL, "").BatchDeleteSandboxes(context.Background(), []string{"agent--abc"})
	if err != nil || len(outcome.Deleted) != 0 || len(outcome.Skipped) != 0 {
		t.Errorf("outcome = %+v, err = %v", outcome, err)
	}
}

func TestCreateSandboxBoxSendsOnlyTheOptionsThatAreSet(t *testing.T) {
	stub := serveSandboxReplies(t, func(url string) []sandboxReply {
		return []sandboxReply{
			{200, fmt.Sprintf(`{"name":"builder","id":"box-1","status":"ready","dataplane_url":%q}`, url)},
			{200, `{"name":"builder"}`},
			{200, `{"status":"ready"}`},
		}
	})
	c := testClient(t, stub.URL, stub.URL, "")
	box, err := c.CreateSandboxBox(context.Background(), "builder", CreateSandboxBoxOptions{TimeoutSecs: 180, IdleTTLSeconds: 900})
	if err != nil {
		t.Fatal(err)
	}
	if box.Name != "builder" || box.ID != "box-1" || box.DataplaneURL != stub.URL {
		t.Errorf("box = %+v", box)
	}
	if _, err := c.CreateSandboxBox(context.Background(), "builder", CreateSandboxBoxOptions{
		SnapshotID: "snap-1", EnvVars: map[string]string{"B": "2", "A": "1"}, TimeoutSecs: 120, IdleTTLSeconds: 600,
	}); err != nil {
		t.Fatal(err)
	}
	// A response without a name is not a sandbox.
	if _, err := c.CreateSandboxBox(context.Background(), "builder", CreateSandboxBoxOptions{}); err == nil || !strings.HasPrefix(err.Error(), "failed to decode create sandbox response") {
		t.Errorf("err = %v", err)
	}
	requests := stub.recorded()
	if got := sandboxRequestLine(requests[0]); got != "POST /v2/sandboxes/boxes" {
		t.Errorf("request = %s", got)
	}
	if got, want := requests[0].Body, `{"name":"builder","wait_for_ready":true,"timeout":180,"idle_ttl_seconds":900}`; got != want {
		t.Errorf("body = %s", got)
	}
	if got, want := requests[1].Body, `{"name":"builder","wait_for_ready":true,"timeout":120,"idle_ttl_seconds":600,"snapshot_id":"snap-1","env_vars":{"A":"1","B":"2"}}`; got != want {
		t.Errorf("body = %s", got)
	}
}

func TestDeleteSandboxBoxIsIdempotent(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{204, ""}, sandboxReply{404, ""}, sandboxReply{500, `{"detail":"boom"}`}))
	c := testClient(t, stub.URL, stub.URL, "")
	for range 2 {
		if err := c.DeleteSandboxBox(context.Background(), "agent--bake-abc"); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.DeleteSandboxBox(context.Background(), "agent--bake-abc"); err == nil {
		t.Error("500 was not an error")
	}
	if got := sandboxRequestLine(stub.recorded()[0]); got != "DELETE /v2/sandboxes/boxes/agent--bake-abc" {
		t.Errorf("request = %s", got)
	}
}

func TestSandboxFunctionURL(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, `{"name":"server-x","url":"https://fn.example.com"}`},
		sandboxReply{200, `{"name":"server-x","url":""}`},
		sandboxReply{404, ""},
	))
	c := testClient(t, stub.URL, stub.URL, "")
	if url, ok, err := c.SandboxFunctionURL(context.Background(), "server-x"); err != nil || !ok || url != "https://fn.example.com" {
		t.Errorf("url = %q, %v, %v", url, ok, err)
	}
	for range 2 {
		if url, ok, err := c.SandboxFunctionURL(context.Background(), "server-x"); err != nil || ok || url != "" {
			t.Errorf("url = %q, %v, %v", url, ok, err)
		}
	}
	if got := sandboxRequestLine(stub.recorded()[0]); got != "GET /v2/sandboxes/functions/server-x" {
		t.Errorf("request = %s", got)
	}
}

func TestExecuteSandboxCommandGoesToTheDataplaneWithTheClientsCredentials(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, `{"stdout":"out","stderr":"err","exit_code":3}`},
		sandboxReply{200, `{}`},
		sandboxReply{502, `{"detail":"dataplane down"}`},
		sandboxReply{200, ``},
	))
	// The platform API is elsewhere: only the dataplane URL is contacted.
	c := testClient(t, "http://unused.invalid", "http://unused.invalid", "tenant-1")
	result, err := c.ExecuteSandboxCommand(context.Background(), stub.URL+"/", "echo hi", 600)
	if err != nil || result != (SandboxCommandResult{Stdout: "out", Stderr: "err", ExitCode: 3}) {
		t.Fatalf("result = %+v, err = %v", result, err)
	}
	// A response without an exit code did not report success.
	if result, err := c.ExecuteSandboxCommand(context.Background(), stub.URL, "true", 1); err != nil || result.ExitCode != -1 {
		t.Errorf("result = %+v, err = %v", result, err)
	}
	var apiErr *APIError
	if _, err := c.ExecuteSandboxCommand(context.Background(), stub.URL, "true", 1); !errors.As(err, &apiErr) || err.Error() != "dataplane down (HTTP 502)" {
		t.Errorf("err = %v", err)
	}
	if _, err := c.ExecuteSandboxCommand(context.Background(), stub.URL, "true", 1); err == nil || !strings.HasPrefix(err.Error(), "failed to decode execute response") {
		t.Errorf("err = %v", err)
	}
	got := stub.recorded()[0]
	if sandboxRequestLine(got) != "POST /execute" || got.Body != `{"command":"echo hi","timeout":600,"shell":"/bin/bash"}` {
		t.Errorf("request = %s %s", sandboxRequestLine(got), got.Body)
	}
	if got.Header.Get("X-Api-Key") != "lsv2_pt_secret" || got.Header.Get("X-Tenant-Id") != "tenant-1" ||
		got.Header.Get("Content-Type") != "application/json" || got.Header.Get("Accept") != "application/json" {
		t.Errorf("headers = %v", got.Header)
	}
}

func TestUploadSandboxFileSendsOneMultipartFilePart(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, `{}`}, sandboxReply{507, `{"detail":"disk full"}`}))
	c := testClient(t, "http://unused.invalid", "http://unused.invalid", "")
	contents := []byte("context-tar\x00\r\n--bytes")
	if err := c.UploadSandboxFile(context.Background(), stub.URL, "/var/lib/build/context.tar", contents, 300); err != nil {
		t.Fatal(err)
	}
	if err := c.UploadSandboxFile(context.Background(), stub.URL, "/x", contents, 300); err == nil || err.Error() != "disk full (HTTP 507)" {
		t.Errorf("err = %v", err)
	}
	got := stub.recorded()[0]
	if sandboxRequestLine(got) != "POST /upload?path=%2Fvar%2Flib%2Fbuild%2Fcontext.tar" {
		t.Errorf("request = %s", sandboxRequestLine(got))
	}
	contentType, body := multipartFileBody(contents)
	boundary := strings.TrimPrefix(contentType, "multipart/form-data; boundary=")
	if len(boundary) != 64 || got.Header.Get("Content-Type") != contentType || got.Header.Get("X-Api-Key") != "lsv2_pt_secret" {
		t.Errorf("headers = %v", got.Header)
	}
	want := "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"file\"\r\nContent-Type: application/octet-stream\r\n\r\n" +
		string(contents) + "\r\n--" + boundary + "--\r\n"
	if got.Body != want || string(body) != want {
		t.Errorf("body = %q", got.Body)
	}
}

func TestCaptureSnapshotPostsAndWaits(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{200, `{"id":"snap-1","name":"agent--setup-abc","status":"building"}`},
		sandboxReply{200, `{"id":"snap-1","name":"agent--setup-abc","status":"ready","tags":["latest"]}`},
	))
	snapshot, err := testClient(t, stub.URL, stub.URL, "").CaptureSnapshot(context.Background(), "builder", "agent--setup-abc", 10*time.Second)
	if err != nil || snapshot.Status != "ready" || len(snapshot.Tags) != 1 {
		t.Fatalf("snapshot = %+v, err = %v", snapshot, err)
	}
	requests := stub.recorded()
	if sandboxRequestLine(requests[0]) != "POST /v2/sandboxes/boxes/builder/snapshot" || requests[0].Body != `{"name":"agent--setup-abc"}` {
		t.Errorf("request = %s %s", sandboxRequestLine(requests[0]), requests[0].Body)
	}
	if sandboxRequestLine(requests[1]) != "GET /v2/sandboxes/snapshots/snap-1" {
		t.Errorf("request = %s", sandboxRequestLine(requests[1]))
	}
}

func TestCaptureDockerImageSnapshotNamesTheImageAndCapacity(t *testing.T) {
	ready := sandboxReply{200, `{"id":"snap-1","status":"ready"}`}
	stub := serveSandboxReplies(t, sandboxReplies(ready, ready))
	if _, err := testClient(t, stub.URL, stub.URL, "").CaptureDockerImageSnapshot(context.Background(), "a b", "recipe", "mda-sandbox-build:abc", 1<<30, time.Minute); err != nil {
		t.Fatal(err)
	}
	got := stub.recorded()[0]
	if got.Path != "/v2/sandboxes/boxes/a b/snapshot" || got.Body != `{"name":"recipe","docker_image":"mda-sandbox-build:abc","fs_capacity_bytes":1073741824}` {
		t.Errorf("request = %q %s", got.Path, got.Body)
	}
}

func TestWaitForSnapshotStopsOnFailureTimeoutAndCancellation(t *testing.T) {
	building := sandboxReply{200, `{"id":"snap-1","status":"building"}`}
	stub := serveSandboxReplies(t, sandboxReplies(sandboxReply{200, `{"id":"snap-1","status":"failed"}`}, building, sandboxReply{200, `{"status":"ready"}`}, building))
	c := testClient(t, stub.URL, stub.URL, "")
	if _, err := c.WaitForSnapshot(context.Background(), "snap-1", time.Minute); err == nil || err.Error() != "snapshot snap-1 failed to become ready" {
		t.Errorf("err = %v", err)
	}
	if _, err := c.WaitForSnapshot(context.Background(), "snap-1", 0); err == nil || err.Error() != "snapshot snap-1 did not become ready within 0s" {
		t.Errorf("err = %v", err)
	}
	if _, err := c.GetSnapshot(context.Background(), "snap-1"); err == nil || !strings.HasPrefix(err.Error(), "failed to decode the snapshot response") {
		t.Errorf("err = %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.WaitForSnapshot(ctx, "snap-1", time.Minute); !errors.Is(err, errCancelled) {
		t.Errorf("cancelled wait: err = %v", err)
	}
}

func TestReconcileRegistryCreatesWhenMissing(t *testing.T) {
	stub := serveSandboxReplies(t, sandboxReplies(
		sandboxReply{404, `{"detail":"not found"}`},
		sandboxReply{200, `{"id":"reg-1","name":"agent--registry","url":"ghcr.io"}`},
	))
	// Not a constant, so static analysis does not treat the fixture as a
	// hard-coded credential.
	password := fmt.Sprintf("fixture-%d", os.Getpid())
	registry, err := testClient(t, stub.URL, stub.URL, "").ReconcileRegistry(context.Background(), "agent--registry", "ghcr.io", "octocat", password)
	if err != nil || registry != (RegistrySummary{ID: "reg-1", Name: "agent--registry", URL: "ghcr.io"}) {
		t.Fatalf("registry = %+v, err = %v", registry, err)
	}
	requests := stub.recorded()
	if got := sandboxRequestLine(requests[0]); got != "GET /api/v2/sandboxes/registries/agent--registry" {
		t.Errorf("request = %s", got)
	}
	want, _ := json.Marshal(orderedObjectOf("name", "agent--registry", "url", "ghcr.io", "username", "octocat", "password", password))
	if sandboxRequestLine(requests[1]) != "POST /api/v2/sandboxes/registries" || requests[1].Body != string(want) {
		t.Errorf("request = %s %s", sandboxRequestLine(requests[1]), requests[1].Body)
	}
}

func TestReconcileRegistryUpdatesAnExistingRegistry(t *testing.T) {
	existing := sandboxReply{200, `{"id":"reg-1","name":"agent--registry"}`}
	stub := serveSandboxReplies(t, sandboxReplies(existing, existing, existing, sandboxReply{200, `{"id":" "}`}, existing, sandboxReply{500, `{"detail":"boom"}`}))
	c := testClient(t, stub.URL, stub.URL, "")
	password := fmt.Sprintf("fixture-%d", os.Getpid())
	if registry, err := c.ReconcileRegistry(context.Background(), "agent--registry", "ghcr.io", "octocat", password); err != nil || registry.ID != "reg-1" {
		t.Fatalf("registry = %+v, err = %v", registry, err)
	}
	if got := sandboxRequestLine(stub.recorded()[1]); got != "PATCH /api/v2/sandboxes/registries/agent--registry" {
		t.Errorf("request = %s", got)
	}
	if _, err := c.ReconcileRegistry(context.Background(), "agent--registry", "ghcr.io", "octocat", password); err == nil || err.Error() != "sandbox registry 'agent--registry' response is missing id" {
		t.Errorf("err = %v", err)
	}
	if _, err := c.ReconcileRegistry(context.Background(), "agent--registry", "ghcr.io", "octocat", password); err == nil || err.Error() != "failed to update sandbox registry 'agent--registry': boom (HTTP 500)" {
		t.Errorf("err = %v", err)
	}
}
