package mda

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func decodeTestJSON(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestDirectorySnapshotParsing(t *testing.T) {
	directory, err := directorySnapshotFromValue(decodeTestJSON(t, `{"commit_hash":"abc123","files":{"instructions.md":{"type":"file","content":"hi"}}}`))
	if err != nil || directory.CommitHash != "abc123" || len(directory.Files) != 1 {
		t.Fatalf("directory = %+v, %v", directory, err)
	}

	empty, err := directorySnapshotFromValue(decodeTestJSON(t, `{"files":null}`))
	if err != nil || len(empty.Files) != 0 || empty.CommitHash != "" {
		t.Fatalf("empty directory = %+v, %v", empty, err)
	}

	// "Empty" has to mean empty, never "the field moved".
	for _, payload := range []string{
		`{}`,
		`{"data":{"files":{"instructions.md":{"content":"hi"}}}}`,
		`{"commit_hash":"abc123","files":[]}`,
		`{"files":{"instructions.md":{"content":"hi"}}}`,
	} {
		if _, err := directorySnapshotFromValue(decodeTestJSON(t, payload)); err == nil {
			t.Errorf("parsed drift as empty: %s", payload)
		}
	}
}

func TestContextHubBaseURL(t *testing.T) {
	for hostURL, want := range map[string]string{
		"https://api.host.langchain.com":    "https://api.smith.langchain.com",
		"https://eu.api.host.langchain.com": "https://eu.api.smith.langchain.com",
		"http://localhost:8123":             "http://localhost:8123",
		"http://localhost:8300":             "http://localhost:1980",
		"http://127.0.0.1:8300":             "http://127.0.0.1:1980",
		"https://custom.example.com":        "https://custom.example.com",
	} {
		if got := contextHubBaseURL(hostURL); got != want {
			t.Errorf("contextHubBaseURL(%q) = %q, want %q", hostURL, got, want)
		}
	}
	if got := resolveContextHubBaseURL("http://langsmith.localhost/api-host", "http://langsmith.localhost"); got != "http://langsmith.localhost" {
		t.Errorf("self-hosted Context Hub base = %q", got)
	}
}

func testHubClient(t *testing.T, baseURL, hostBackendURL string) *ContextHubClient {
	t.Helper()
	hub, err := newContextHubClient(testClient(t, hostBackendURL, baseURL, "tenant"), baseURL, hostBackendURL)
	if err != nil {
		t.Fatal(err)
	}
	return hub
}

func TestContextHubPlatformPrefix(t *testing.T) {
	for _, tc := range []struct{ base, host, want string }{
		{"https://langsmith.example.com", "https://langsmith.example.com/api-host", "/api/v1/platform/hub"},
		{"https://eu.api.smith.langchain.com", "https://eu.api.smith.langchain.com", "/v1/platform/hub"},
		{"http://localhost:1980", "http://localhost:1980", "/v1/platform/hub"},
	} {
		if got := testHubClient(t, tc.base, tc.host).platformHubPrefix; got != tc.want {
			t.Errorf("prefix for %s = %q, want %q", tc.base, got, tc.want)
		}
	}
}

func TestRepoOwnership(t *testing.T) {
	const managed = `{"repo":{"repo_handle":"my-agent","tags":["managed-deepagents"]}}`
	for _, tc := range []struct {
		name   string
		status int
		body   string
		want   RepoOwnership
	}{
		{"managed", 200, managed, RepoManagedDeepAgent},
		{"missing", 404, `{"detail":"nope"}`, RepoMissing},
		{"untagged", 200, `{"repo":{"repo_handle":"my-agent","repo_type":"agent","tags":[]}}`, RepoForeign},
		{"another tag", 200, `{"repo":{"repo_handle":"my-agent","tags":["production"]}}`, RepoForeign},
		{"not json", 200, `not json`, RepoForeign},
		{"empty object", 200, `{}`, RepoForeign},
		{"no tags", 200, `{"repo":{}}`, RepoForeign},
		{"tags is a string", 200, `{"repo":{"tags":"managed-deepagents"}}`, RepoForeign},
		{"tags are objects", 200, `{"repo":{"tags":[{"name":"managed-deepagents"}]}}`, RepoForeign},
		{"tag only in description", 200, `{"repo":{"description":"copied from managed-deepagents","tags":[]}}`, RepoForeign},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := newStubServer(t, func(recordedRequest) (int, string) { return tc.status, tc.body })
			got, err := testHubClient(t, stub.URL, stub.URL+"/api-host").RepoOwnership(context.Background(), "my-agent")
			if err != nil || got != tc.want {
				t.Fatalf("ownership = %v, %v; want %v", got, err, tc.want)
			}
			requests := stub.recorded()
			if len(requests) != 1 || requests[0].Method != "GET" || requests[0].Path != "/api/v1/repos/-/my-agent" {
				t.Fatalf("unexpected requests: %+v", requests)
			}
		})
	}

	stub := newStubServer(t, func(recordedRequest) (int, string) { return 403, `{"detail":"missing permission"}` })
	_, err := testHubClient(t, stub.URL, stub.URL+"/api-host").RepoOwnership(context.Background(), "my-agent")
	if err == nil || !strings.Contains(err.Error(), "missing permission") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestGetDirectoryAndCommit(t *testing.T) {
	stub := newStubServer(t, func(request recordedRequest) (int, string) {
		if request.Method == "POST" {
			return 409, `{"detail":"stale"}`
		}
		return 404, `{"detail":"nope"}`
	})
	hub := testHubClient(t, stub.URL, stub.URL)
	snapshot, err := hub.GetDirectory(context.Background(), "my-agent")
	if err != nil || len(snapshot.Files) != 0 || snapshot.CommitHash != "" {
		t.Fatalf("snapshot = %+v, %v", snapshot, err)
	}
	err = hub.CreateDirectoryCommit(context.Background(), "my-agent", "abc", map[string]any{"a": hubFile("x")}, "the upload", "mda memory upload")
	want := "Context Hub repo 'my-agent' changed during the upload; rerun `mda memory upload` to retry"
	if err == nil || err.Error() != want {
		t.Fatalf("commit error = %v, want %q", err, want)
	}
	requests := stub.recorded()
	if requests[0].Path != "/v1/platform/hub/repos/-/my-agent/directories" || requests[1].Path != "/v1/platform/hub/repos/-/my-agent/directories/commits" {
		t.Fatalf("unexpected paths: %s, %s", requests[0].Path, requests[1].Path)
	}
	if !strings.Contains(requests[1].Body, `"parent_commit":"abc"`) {
		t.Fatalf("commit body has no parent: %s", requests[1].Body)
	}
}

func TestHubTargetNamesTheAgentEnvironmentRepoDeployWrites(t *testing.T) {
	env := map[string]string{"LANGSMITH_AGENT_ENVIRONMENT": "staging"}
	name := func(flag AgentEnvironment, envVars map[string]string) string {
		environment, agentMode, err := agentEnvironment(flag, envVars)
		if err != nil {
			t.Fatal(err)
		}
		resolved, _, err := agentTarget("support", environment, agentMode)
		if err != nil {
			t.Fatal(err)
		}
		return resolved
	}
	if got := name("", env); got != "support-staging" {
		t.Errorf("env staging = %q", got)
	}
	if got := name(AgentEnvironmentProduction, env); got != "support" {
		t.Errorf("flag production = %q", got)
	}
	if got := name("", map[string]string{}); got != "support" {
		t.Errorf("no environment = %q", got)
	}
	if _, _, err := agentEnvironment("", map[string]string{"LANGSMITH_AGENT_ENVIRONMENT": "prod"}); err == nil ||
		err.Error() != "invalid value 'prod' for LANGSMITH_AGENT_ENVIRONMENT in .env [possible values: development, staging, production]" {
		t.Errorf("unexpected error: %v", err)
	}
}

func TestHasTypeTagNeedsTheManagedTagToo(t *testing.T) {
	repo := func(tags ...string) RepoSummary { return RepoSummary{Handle: "agent--u--abc", Tags: tags} }
	if !repo("managed-deepagents", "user").HasTypeTag("user") {
		t.Error("a repo with both tags has no type tag")
	}
	if repo("user").HasTypeTag("user") || repo("managed-deepagents").HasTypeTag("user") {
		t.Error("one tag alone counts as the type tag")
	}
}

func TestRepoTypeTagNamesTheDeploymentAndItsMemoryRepos(t *testing.T) {
	for handle, want := range map[string]string{
		"agent":                 "agent",
		"agent--u--abc":         "user",
		"agent--a--abc":         "assistant",
		"agent--t--abc":         "",
		"agent-staging--u--abc": "",
	} {
		if got, ok := repoTypeTag(handle, "agent"); got != want || ok != (want != "") {
			t.Errorf("repoTypeTag(%q) = %q, %v, want %q", handle, got, ok, want)
		}
	}
}

func TestRepoTagsAlwaysLeadWithTheOwnershipTag(t *testing.T) {
	hub := testHubClient(t, "http://localhost:1980", "http://localhost:1980")
	if got := hub.repoTags(); len(got) != 1 || got[0] != "managed-deepagents" {
		t.Errorf("repoTags = %v", got)
	}
	tagged := hub.WithExtraRepoTags([]string{"managed-deepagents:github", "managed-deepagents"})
	if got := strings.Join(tagged.repoTags(), ","); got != "managed-deepagents,managed-deepagents:github" {
		t.Errorf("repoTags = %s", got)
	}
	if got := hub.repoTags(); len(got) != 1 {
		t.Errorf("WithExtraRepoTags changed the original client: %v", got)
	}
}

func TestTagRepoDoesNotWriteWhenTheRepoIDIsMissing(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 200, `{"repo":{"repo_handle":"my-agent","tags":["managed-deepagents"]}}`
	})
	err := testHubClient(t, stub.URL, stub.URL+"/api-host").TagRepo(context.Background(), "my-agent", "agent-tag")
	if want := "Context Hub repo: response missing string field 'id'"; err == nil || err.Error() != want {
		t.Errorf("err = %v", err)
	}
	if got := len(stub.recorded()); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestEnsureRepo(t *testing.T) {
	const managed = `{"repo":{"repo_handle":"my-agent","tags":["managed-deepagents"]}}`
	t.Run("creates only when the repo is missing", func(t *testing.T) {
		stub := newStubServer(t, func(r recordedRequest) (int, string) {
			if r.Method == "GET" {
				return 404, `{"detail":"nope"}`
			}
			return 200, managed
		})
		hub := testHubClient(t, stub.URL, stub.URL+"/api-host").WithExtraRepoTags([]string{"managed-deepagents:github"})
		if err := hub.EnsureRepo(context.Background(), "my-agent"); err != nil {
			t.Fatal(err)
		}
		requests := stub.recorded()
		if len(requests) != 2 || requests[0].Method != "GET" || requests[0].Path != "/api/v1/repos/-/my-agent" || requests[1].Method != "POST" || requests[1].Path != "/api/v1/repos" {
			t.Fatalf("requests = %+v", requests)
		}
		if !strings.Contains(requests[1].Body, `"tags":["managed-deepagents","managed-deepagents:github","agent"]`) {
			t.Errorf("create body = %s", requests[1].Body)
		}
	})
	t.Run("leaves an existing repo alone", func(t *testing.T) {
		stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, managed })
		if err := testHubClient(t, stub.URL, stub.URL).EnsureRepo(context.Background(), "my-agent"); err != nil {
			t.Fatal(err)
		}
		if got := len(stub.recorded()); got != 1 {
			t.Errorf("an existing repo must not be re-created: %d requests", got)
		}
	})
	t.Run("a racing create is not an error", func(t *testing.T) {
		stub := newStubServer(t, func(r recordedRequest) (int, string) {
			if r.Method == "GET" {
				return 404, `{"detail":"nope"}`
			}
			return 409, `{"detail":"exists"}`
		})
		if err := testHubClient(t, stub.URL, stub.URL).EnsureRepo(context.Background(), "my-agent"); err != nil {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("surfaces other errors", func(t *testing.T) {
		stub := newStubServer(t, func(recordedRequest) (int, string) { return 403, `{"detail":"missing permission"}` })
		err := testHubClient(t, stub.URL, stub.URL).EnsureRepo(context.Background(), "my-agent")
		if err == nil || !strings.Contains(err.Error(), "missing permission") {
			t.Errorf("err = %v", err)
		}
	})
}

func TestListAgentReposCarriesTagsAndFiltersByAgentTag(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 200, `{"repos":[{"repo_handle":"my-agent","tags":["managed-deepagents",7]},{"id":"no-handle"},{"repo_handle":"other"}]}`
	})
	hub := testHubClient(t, stub.URL, stub.URL)
	repos, err := hub.ListAgentRepos(context.Background())
	if err != nil || len(repos) != 2 || repos[0].Handle != "my-agent" || strings.Join(repos[0].Tags, ",") != "managed-deepagents" || len(repos[1].Tags) != 0 {
		t.Fatalf("repos = %+v, %v", repos, err)
	}
	handles, err := hub.ListAgentRepoHandlesTagged(context.Background(), "agent-tag")
	if err != nil || strings.Join(handles, ",") != "my-agent,other" {
		t.Fatalf("handles = %v, %v", handles, err)
	}
	if got := stub.recorded()[1].Query; got != "is_archived=false&limit=100&offset=0&repo_type=agent&tag_value_id=agent-tag" {
		t.Errorf("query = %s", got)
	}
}
