package mda

// Port of the tests in crates/mda/src/delete/mod.rs, with the tests of the
// client calls delete uses from crates/mda/src/langsmith/{sandboxes,snapshots,
// registries,crons,deployments,context_hub,agent_auth_apps}.rs and of the
// channel teardown plans in crates/mda/src/deploy/*/teardown.rs.

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestDeleteRefusesUnresolvedWorkspace(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TEAM_WORKSPACE", "other")
	compileTestWrite(t, root, ".env", "SELECTED=${TEAM_WORKSPACE}\nLANGSMITH_WORKSPACE_ID=${SELECTED}\n")
	stub := sequenceStub(t)
	auth := CLIAuth{APIKeyFlag: "test", APIURLFlag: stub.URL, ProfileAPIURL: stub.URL, ProfileWorkspaceID: "profile"}
	target := HubTargetOptions{Name: "support-agent", Auth: auth, Process: func(string) string { return "" }}
	opts := DeleteOptions{Path: root, Target: target, Yes: true, Terminal: &Terminal{}}
	err := runDeleteSession(t.Context(), opts, nil)
	if err == nil || !strings.Contains(err.Error(), WorkspaceIDEnv) || len(stub.recorded()) != 0 {
		t.Fatalf("expected workspace error before any request, got %v", err)
	}
	path := ProjectEnvPath(root, "")
	env := CredentialEnv(path, target.Process, nil)
	resolved, err := ResolveContext(env, path, auth, "", "explicit", WorkspaceFlagHint)
	if err != nil || resolved.WorkspaceID != "explicit" {
		t.Fatalf("explicit workspace: %v, %v", resolved, err)
	}
}

func TestDeploymentReposSelectsTheDeployRepoAndItsMemoryChildren(t *testing.T) {
	all := []string{"my-agent", "my-agent--u--user-1", "my-agent--a--assistant-1", "my-agent--t--tenant-1", "other-agent"}
	want := []string{"my-agent--a--assistant-1", "my-agent--t--tenant-1", "my-agent--u--user-1", "my-agent"}
	if got := deploymentRepos(all, "my-agent"); !reflect.DeepEqual(got, want) {
		t.Errorf("repos = %v", got)
	}
	// `my-agent-staging` is a different deployment, and `my-agentx--u--…` does
	// not use the `--u--` separator directly after the name.
	similar := []string{"my-agent-staging", "my-agent-staging--u--user-1", "my-agentx--u--user-1"}
	if got := deploymentRepos(similar, "my-agent"); len(got) != 0 {
		t.Errorf("similar names selected: %v", got)
	}
	// Children are deleted before their parent.
	ordered := deploymentRepos([]string{"my-agent", "my-agent--u--a", "my-agent--u--longer-actor"}, "my-agent")
	if ordered[len(ordered)-1] != "my-agent" {
		t.Errorf("order = %v", ordered)
	}
}

func TestDeletePlanIsEmptyOnlyWhenNothingRemains(t *testing.T) {
	if !(&deletePlan{}).isEmpty() {
		t.Error("zero plan is not empty")
	}
	for name, plan := range map[string]*deletePlan{
		"deployment": {deploymentID: "dep-1"},
		"repos":      {repos: []string{"my-agent"}},
		"sandboxes":  {sandboxes: []string{"my-agent--abc123"}},
		"snapshots":  {recipeSnapshots: []recipeSnapshot{{"id", "my-agent--setup-abc"}}},
		"registry":   {registry: "my-agent--registry"},
		"channels":   {channelConnections: &ChannelTeardown{apps: []teardownItem{{"a1", "mda/github-app/dep-1"}}}},
	} {
		if plan.isEmpty() {
			t.Errorf("%s: plan reads as empty", name)
		}
	}
	// A runtime URL is a route to resources, not a resource: on its own it
	// must not make the command claim there is something to delete.
	if !(&deletePlan{deploymentURL: "https://agent.example.com"}).isEmpty() {
		t.Error("a runtime URL alone is not something to delete")
	}
	// Nothing is left to confirm, so the command must not prompt, but it still
	// has to warn rather than report a clean teardown: sandboxes it could not
	// enumerate may still be running.
	for _, plan := range []*deletePlan{{sandboxLookupError: "platform API unavailable"}, {channelLookupError: "Agent Auth unavailable"}} {
		if !plan.isEmpty() || !plan.lookupFailed() {
			t.Errorf("plan %+v", plan)
		}
	}
}

func TestConfirmDeleteAgent(t *testing.T) {
	// --yes short-circuits the prompt; the non-terminal guard only applies
	// when confirmation was not already given.
	term := &Terminal{}
	if confirmed, err := confirmDeleteAgent(term, "my-agent", true); err != nil || !confirmed {
		t.Fatalf("confirmed = %v, err = %v", confirmed, err)
	}
	_, err := confirmDeleteAgent(term, "my-agent", false)
	if err == nil || err.Error() != "Refusing to delete 'my-agent' without confirmation. Re-run with --yes." {
		t.Fatalf("err = %v", err)
	}
}

func TestLiveDeploymentFallsBackToTheFullDeploymentWhenTheListingIsTrimmed(t *testing.T) {
	// List responses are trimmed, so a live deployment can appear with an id
	// and no runtime URL. Missing it would skip the cron sweep.
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 200, `{"id":"dep-1","name":"my-agent","deployment_url":"https://my-agent-abc.us.langgraph.app/"}`
	})
	c := testClient(t, stub.URL, stub.URL, "")
	id, url, ok, err := liveDeployment(context.Background(), c, map[string]any{"id": "dep-1", "name": "my-agent"})
	if err != nil || !ok || id != "dep-1" || url != "https://my-agent-abc.us.langgraph.app" {
		t.Fatalf("live = %q %q %v %v", id, url, ok, err)
	}
	if got := stub.recorded()[0]; got.Path != "/v2/deployments/dep-1" {
		t.Errorf("path = %s", got.Path)
	}
	// A listing that carries the URL needs no second request.
	_, url, ok, _ = liveDeployment(context.Background(), c, map[string]any{"id": "dep-1", "deployment_url": "https://listed.example.com"})
	if !ok || url != "https://listed.example.com" || len(stub.recorded()) != 1 {
		t.Errorf("listed url = %q, requests = %d", url, len(stub.recorded()))
	}
}

func TestDeleteDeployment(t *testing.T) {
	status := 200
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		if status == 200 {
			return 200, `{}`
		}
		return status, `{"detail":"nope"}`
	})
	c := testClient(t, stub.URL, stub.URL, "")
	for _, deleteProject := range []bool{true, false} {
		existed, err := c.DeleteDeployment(context.Background(), "dep-1", deleteProject)
		if err != nil || !existed {
			t.Fatalf("existed = %v, err = %v", existed, err)
		}
		got := stub.recorded()[len(stub.recorded())-1]
		if got.Method != "DELETE" || got.Path != "/v2/deployments/dep-1" || got.Query != fmt.Sprintf("delete_tracing_project=%v", deleteProject) {
			t.Errorf("request = %s %s?%s", got.Method, got.Path, got.Query)
		}
	}
	// A missing deployment is already gone; other failures surface.
	status = 404
	if existed, err := c.DeleteDeployment(context.Background(), "dep-1", true); err != nil || existed {
		t.Errorf("404: existed = %v, err = %v", existed, err)
	}
	status = 500
	if _, err := c.DeleteDeployment(context.Background(), "dep-1", true); err == nil {
		t.Error("500 was not an error")
	}
}

func TestListSandboxesWithPrefixKeepsTruePrefixesAndPaginates(t *testing.T) {
	var full []map[string]any
	for i := range sandboxPageSize {
		full = append(full, map[string]any{"name": fmt.Sprintf("my-agent--%012x", i), "status": "ready"})
	}
	second := []map[string]any{
		{"name": "my-agent--aaaaaaaaaaaa"},
		// name_contains is a substring match.
		{"name": "not-my-agent--bbbbbbbbbbbb", "status": "ready"},
		{"name": "my-agent--cccccccccccc", "status": "deleting"},
	}
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		page := full
		if strings.Contains(r.Query, "offset=100") {
			page = second
		}
		body, _ := json.Marshal(map[string]any{"sandboxes": page})
		return 200, string(body)
	})
	c := testClient(t, stub.URL, stub.URL, "")
	found, err := c.ListSandboxesWithPrefix(context.Background(), "my-agent--")
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != sandboxPageSize+1 || found[len(found)-1].Name != "my-agent--aaaaaaaaaaaa" {
		t.Errorf("found %d, last %+v", len(found), found[len(found)-1])
	}
	requests := stub.recorded()
	if len(requests) != 2 || requests[0].Path != "/v2/sandboxes/boxes" || requests[0].Query != "limit=100&name_contains=my-agent--&offset=0" {
		t.Errorf("requests = %+v", requests)
	}
}

func TestBatchDeleteSandboxes(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 200, `{"deleted":["a"],"skipped":[{"name":"b","reason":"not found"},{"name":"c"}]}`
	})
	c := testClient(t, stub.URL, stub.URL, "")
	// Nothing to delete makes no request.
	if outcome, err := c.BatchDeleteSandboxes(context.Background(), nil); err != nil || len(outcome.Deleted) != 0 || len(stub.recorded()) != 0 {
		t.Fatalf("empty: %+v %v", outcome, err)
	}
	outcome, err := c.BatchDeleteSandboxes(context.Background(), []string{"a", "b", "c"})
	if err != nil {
		t.Fatal(err)
	}
	want := SandboxBatchDelete{Deleted: []string{"a"}, Skipped: []SandboxSkipped{{"b", "not found"}, {"c", ""}}}
	if !reflect.DeepEqual(outcome, want) {
		t.Errorf("outcome = %+v", outcome)
	}
	got := stub.recorded()[0]
	if got.Method != "POST" || got.Path != "/v2/sandboxes/boxes/batch-delete" || got.Body != `{"names":["a","b","c"]}` {
		t.Errorf("request = %s %s %s", got.Method, got.Path, got.Body)
	}
}

func TestSnapshotsAreListedByPrefixAndDeletedIdempotently(t *testing.T) {
	status := 200
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Method == "GET" {
			return 200, `{"snapshots":[{"id":"s1","name":"my-agent--setup-abc"},{"id":"s2","name":"x-my-agent--setup-abc"},{"id":"s3"}]}`
		}
		return status, `{"detail":"busy"}`
	})
	c := testClient(t, stub.URL, stub.URL, "")
	found, err := c.ListSnapshotsWithPrefix(context.Background(), "my-agent--")
	if err != nil || !reflect.DeepEqual(found, []SnapshotSummary{{ID: "s1", Name: "my-agent--setup-abc"}}) {
		t.Fatalf("found = %+v, err = %v", found, err)
	}
	if got := stub.recorded()[0]; got.Path != "/v2/sandboxes/snapshots" {
		t.Errorf("path = %s", got.Path)
	}
	for code, want := range map[int]SnapshotDelete{200: SnapshotDeleted, 204: SnapshotDeleted, 404: SnapshotMissing, 409: SnapshotInUse} {
		status = code
		got, err := c.DeleteSnapshot(context.Background(), "s1")
		if err != nil || got != want {
			t.Errorf("HTTP %d: %v, %v", code, got, err)
		}
	}
	if got := stub.recorded()[1]; got.Method != "DELETE" || got.Path != "/v2/sandboxes/snapshots/s1" {
		t.Errorf("request = %s %s", got.Method, got.Path)
	}
	status = 500
	if _, err := c.DeleteSnapshot(context.Background(), "s1"); err == nil {
		t.Error("500 was not an error")
	}
}

func TestRegistryLookupAndDelete(t *testing.T) {
	status := 200
	stub := newStubServer(t, func(recordedRequest) (int, string) { return status, `{"id":"reg-1","name":"my agent--registry"}` })
	c := testClient(t, stub.URL, stub.URL, "")
	if exists, err := c.FindRegistryByName(context.Background(), "my agent--registry"); err != nil || !exists {
		t.Fatalf("exists = %v, err = %v", exists, err)
	}
	if got := stub.recorded()[0]; got.Method != "GET" || got.Path != "/api/v2/sandboxes/registries/my agent--registry" {
		t.Errorf("request = %s %q", got.Method, got.Path)
	}
	status = 404
	if exists, err := c.FindRegistryByName(context.Background(), "gone"); err != nil || exists {
		t.Errorf("404: exists = %v, err = %v", exists, err)
	}
	// A missing registry is already deleted.
	if err := c.DeleteRegistry(context.Background(), "gone"); err != nil {
		t.Errorf("delete: %v", err)
	}
	if got := stub.recorded()[2]; got.Method != "DELETE" || got.Path != "/api/v2/sandboxes/registries/gone" {
		t.Errorf("request = %s %s", got.Method, got.Path)
	}
	if encodePathSegment("a b/c") != "a%20b%2Fc" {
		t.Errorf("encoded = %q", encodePathSegment("a b/c"))
	}
}

func TestManagedCronsAreSweptWithLangSmithAuth(t *testing.T) {
	var first []map[string]any
	for i := range cronSearchPageSize {
		first = append(first, map[string]any{"cron_id": fmt.Sprintf("other-%d", i), "metadata": map[string]any{}})
	}
	second := []map[string]any{
		{"cron_id": "deploy-1", "metadata": map[string]any{"mda_managed": true, "mda_managed_by": "deploy"}},
		// Runtime schedules go too: host teardown is delayed.
		{"cron_id": "runtime-1", "metadata": map[string]any{"mda_managed": true, "mda_managed_by": "runtime"}},
		{"cron_id": "user-1", "metadata": map[string]any{"mda_managed": false}},
	}
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Method == "DELETE" {
			return 204, ""
		}
		page := first
		if strings.Contains(r.Body, `"offset":100`) {
			page = second
		}
		body, _ := json.Marshal(page)
		return 200, string(body)
	})
	c := testClient(t, "https://host.example.com", "https://platform.example.com", "")
	deleted, err := deleteManagedCrons(context.Background(), c, stub.URL+"/")
	if err != nil || deleted != 2 {
		t.Fatalf("deleted = %d, err = %v", deleted, err)
	}
	var calls []string
	for _, request := range stub.recorded() {
		calls = append(calls, request.Method+" "+request.Path)
		// The deployment's own auth handler would reject the call otherwise.
		if request.Header.Get("X-Auth-Scheme") != "langsmith" {
			t.Errorf("%s %s sent no x-auth-scheme", request.Method, request.Path)
		}
	}
	want := []string{"POST /runs/crons/search", "POST /runs/crons/search", "DELETE /runs/crons/deploy-1", "DELETE /runs/crons/runtime-1"}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %v", calls)
	}
	var search map[string]any
	_ = json.Unmarshal([]byte(stub.recorded()[0].Body), &search)
	if _, filtered := search["assistant_id"]; filtered || search["sort_by"] != "created_at" {
		t.Errorf("search payload = %v", search)
	}
}

func TestContextHubReposAreListedAndDeleted(t *testing.T) {
	status := 200
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Method == "DELETE" {
			return status, `{"detail":"nope"}`
		}
		if strings.Contains(r.Query, "offset=100") {
			return 200, `{"repos":[{"repo_handle":"last"}],"total":101}`
		}
		repos := make([]map[string]any, 100)
		for i := range repos {
			repos[i] = map[string]any{"repo_handle": fmt.Sprintf("repo-%d", i)}
		}
		body, _ := json.Marshal(map[string]any{"repos": repos, "total": 101})
		return 200, string(body)
	})
	c := testClient(t, stub.URL, stub.URL, "")
	hub, err := newContextHubClient(c, stub.URL, stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	handles, err := hub.ListAgentRepoHandles(context.Background())
	if err != nil || len(handles) != 101 || handles[100] != "last" {
		t.Fatalf("handles = %d, err = %v", len(handles), err)
	}
	if got := stub.recorded()[0]; got.Path != "/api/v1/repos" || got.Query != "is_archived=false&limit=100&offset=0&repo_type=agent" {
		t.Errorf("request = %s?%s", got.Path, got.Query)
	}
	existed, err := hub.DeleteRepo(context.Background(), "my-agent")
	if err != nil || !existed {
		t.Fatalf("existed = %v, err = %v", existed, err)
	}
	if got := stub.recorded()[2]; got.Method != "DELETE" || got.Path != "/v1/platform/hub/repos/-/my-agent/directories" {
		t.Errorf("request = %s %s", got.Method, got.Path)
	}
	status = 404
	if existed, err := hub.DeleteRepo(context.Background(), "my-agent"); err != nil || existed {
		t.Errorf("404: existed = %v, err = %v", existed, err)
	}
	status = 403
	if _, err := hub.DeleteRepo(context.Background(), "my-agent"); err == nil {
		t.Error("403 was not an error")
	}
}

func secretConnection(id, slug string) ConnectionSummary {
	return ConnectionSummary{ConnectionID: id, Slug: slug, Kind: "secret"}
}

func TestGitHubTeardownPlansTheSecretsDeployStoredNextToTheApp(t *testing.T) {
	listed := []ConnectionSummary{
		secretConnection("c1", "mda/github-app/dep-1"),
		secretConnection("c2", "mda/github-app/dep-1/webhook-secret"),
		secretConnection("c3", "mda/github-app/dep-1/bot-id"),
		secretConnection("c4", "mda/github-app/dep-10/bot-id"),
		secretConnection("c5", "mda/github-app/dep-1/other"),
		secretConnection("c6", "tavily"),
		secretConnection("c7", "mda/github-app/dep-1/webhook-elsewhere/0123456789abcdef"),
		secretConnection("c8", "mda/github-app/dep-10/webhook-elsewhere/0123456789abcdef"),
	}
	botID := teardownItem{"c3", "mda/github-app/dep-1/bot-id"}
	elsewhere := teardownItem{"c7", "mda/github-app/dep-1/webhook-elsewhere/0123456789abcdef"}
	// The App takes its connection and webhook secret with it.
	if got := planGitHubConnections(listed, "dep-1", true); !reflect.DeepEqual(got, []teardownItem{botID, elsewhere}) {
		t.Errorf("with app: %v", got)
	}
	want := []teardownItem{botID, {"c2", "mda/github-app/dep-1/webhook-secret"}, elsewhere}
	if got := planGitHubConnections(listed, "dep-1", false); !reflect.DeepEqual(got, want) {
		t.Errorf("without app: %v", got)
	}
	if got := planGitHubConnections(listed, "dep-2", false); len(got) != 0 {
		t.Errorf("other deployment: %v", got)
	}
}

func TestGitHubTeardownNotesEveryAppLeftOnGitHub(t *testing.T) {
	var app AgentAuthApp
	raw := `{"id":"app-1","provider":"github","source":"manifest","slug":"mda/github-app/dep-1","app_id":"42",
		"app_metadata":{"slug":"acme","html_url":"https://github.com/apps/acme"},
		"stranded_apps":[{"slug":"acme-1","html_url":"https://github.com/apps/acme-1"},{"slug":"x","html_url":"https://evil.example/x"}]}`
	if err := json.Unmarshal([]byte(raw), &app); err != nil {
		t.Fatal(err)
	}
	notes := githubDeletionNotes(app)
	if len(notes) != 2 {
		t.Fatalf("notes = %+v", notes)
	}
	if !strings.HasSuffix(notes[0].message, "\nhttps://github.com/apps/acme") {
		t.Errorf("used: %q", notes[0].message)
	}
	if !strings.Contains(notes[1].message, "could not store") || !strings.HasSuffix(notes[1].message, "\nhttps://github.com/apps/acme-1") {
		t.Errorf("stranded: %q", notes[1].message)
	}
}

// agentAuthStub serves the Agent Auth routes channel teardown reads and
// writes.
func agentAuthStub(t *testing.T, apps, connections string) *stubServer {
	t.Helper()
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Method == "DELETE":
			return 204, ""
		case r.Path == "/v1/agent-auth/apps":
			if apps == "" {
				return 404, `{"detail":"Not Found"}`
			}
			return 200, apps
		case r.Path == "/v1/agent-auth/connections":
			return 200, connections
		}
		return 404, `{"detail":"Not Found"}`
	})
}

func TestChannelTeardownFindsAndDeletesAppsAndConnections(t *testing.T) {
	const linearSecret = "11111111-1111-4111-8111-111111111111"
	const linearApp = "22222222-2222-4222-8222-222222222222"
	apps := `[{"id":"gh-app","provider":"github","slug":"mda/github-app/dep-1","app_metadata":{"html_url":"https://github.com/apps/acme"}},
		{"id":"slack-app","provider":"slack","source":"manifest","slug":"mda/slack-app/dep-1"}]`
	// An earlier mda's Linear channel: two workspace connections, no app.
	connections := `{"items":[
		{"connection_id":"` + linearApp + `","slug":"mda/linear-app/dep-1","kind":"oauth2"},
		{"connection_id":"` + linearSecret + `","slug":"mda/linear-app/dep-1/webhook-secret","kind":"secret"},
		{"connection_id":"33333333-3333-4333-8333-333333333333","slug":"mda/linear-app/dep-10","kind":"oauth2"}]}`
	stub := agentAuthStub(t, apps, connections)
	c := testClient(t, stub.URL, stub.URL, "tenant-1")

	teardown, err := findChannelTeardown(context.Background(), c, Env{}, "dep-1")
	if err != nil || teardown == nil {
		t.Fatalf("teardown = %+v, err = %v", teardown, err)
	}
	wantApps := []teardownItem{{"gh-app", "mda/github-app/dep-1"}, {"slack-app", "mda/slack-app/dep-1"}}
	wantConnections := []teardownItem{{linearSecret, "mda/linear-app/dep-1/webhook-secret"}, {linearApp, "mda/linear-app/dep-1"}}
	if !reflect.DeepEqual(teardown.apps, wantApps) || !reflect.DeepEqual(teardown.connections, wantConnections) {
		t.Errorf("apps = %v\nconnections = %v", teardown.apps, teardown.connections)
	}
	var titles []string
	for _, note := range teardown.notes {
		titles = append(titles, note.title)
	}
	if !reflect.DeepEqual(titles, []string{"Delete the GitHub App on GitHub", "Delete the Linear app in Linear", "Delete the Slack app in Slack"}) {
		t.Errorf("notes = %v", titles)
	}
	if got := stub.recorded()[0]; got.Path != "/v1/agent-auth/apps" || got.Query != "owner_id=dep-1" {
		t.Errorf("apps request = %s?%s", got.Path, got.Query)
	}

	before := len(stub.recorded())
	deleted, err := tearDownChannels(context.Background(), c, Env{}, teardown)
	if err != nil || deleted != 4 {
		t.Fatalf("deleted = %d, err = %v", deleted, err)
	}
	var writes []string
	for _, request := range stub.recorded()[before:] {
		write := request.Method + " " + request.Path
		if request.Query != "" {
			write += "?" + request.Query
		}
		writes = append(writes, write)
	}
	want := []string{
		"DELETE /v1/agent-auth/apps/gh-app", "DELETE /v1/agent-auth/apps/slack-app?local=true",
		"DELETE /v1/agent-auth/connections/" + linearSecret, "DELETE /v1/agent-auth/connections/" + linearApp,
	}
	if !reflect.DeepEqual(writes, want) {
		t.Errorf("writes = %v", writes)
	}
}

func TestChannelTeardownIsNilWhenNoChannelLeftAnything(t *testing.T) {
	// A LangSmith without Agent Auth apps answers 404 for the route.
	stub := agentAuthStub(t, "", `{"items":[{"connection_id":"c1","slug":"tavily","kind":"secret"}]}`)
	c := testClient(t, stub.URL, stub.URL, "")
	teardown, err := findChannelTeardown(context.Background(), c, Env{}, "dep-1")
	if err != nil || teardown != nil {
		t.Fatalf("teardown = %+v, err = %v", teardown, err)
	}
}

func TestAgentAuthOverridePointsChannelCallsAtAnotherLangSmith(t *testing.T) {
	c := testClient(t, "https://host.example.com", "https://platform.example.com", "tenant-1")
	same, err := agentAuthClient(c, Env{Process: func(string) string { return "" }})
	if err != nil || same != c {
		t.Fatalf("client = %p, err = %v", same, err)
	}
	env := Env{File: map[string]string{agentAuthURLEnv: "http://localhost:1980/"}, Process: func(string) string { return "" }}
	if _, err := agentAuthClient(c, env); err == nil || err.Error() != "MDA_AGENT_AUTH_URL is set, so MDA_AGENT_AUTH_API_KEY must be set too" {
		t.Fatalf("err = %v", err)
	}
	env.File[agentAuthAPIKeyEnv] = "lsv2_pt_other"
	other, err := agentAuthClient(c, env)
	if err != nil || other == c || other.PlatformBase() != "http://localhost:1980" {
		t.Fatalf("client = %+v, err = %v", other, err)
	}
}
