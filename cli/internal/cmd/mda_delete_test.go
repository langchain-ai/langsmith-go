package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
)

// mdaDeleteBackend is one LangSmith holding everything `mda deploy` leaves for
// an Agent Server named my-agent: the deployment, its Context Hub repos, a
// sandbox, a recipe snapshot, the image registry, a managed cron and a channel
// app. The deployment's runtime URL is the backend itself. With empty set, it
// holds nothing.
type mdaDeleteBackend struct {
	*httptest.Server
	empty bool
	mu    sync.Mutex
	calls []string
}

func newMDADeleteBackend(t *testing.T) *mdaDeleteBackend {
	t.Helper()
	backend := &mdaDeleteBackend{}
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet && r.URL.Path != "/runs/crons/search" {
			call := r.Method + " " + r.URL.Path
			if r.URL.RawQuery != "" {
				call += "?" + r.URL.RawQuery
			}
			if len(body) > 0 {
				call += " " + string(body)
			}
			backend.mu.Lock()
			backend.calls = append(backend.calls, call)
			backend.mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		respond := func(full string) {
			if backend.empty {
				w.WriteHeader(http.StatusNotFound)
				full = `{"detail":"Not Found"}`
			}
			_, _ = io.WriteString(w, full)
		}
		list := func(full, none string) {
			if backend.empty {
				full = none
			}
			_, _ = io.WriteString(w, full)
		}
		switch {
		case r.Method == http.MethodDelete:
			_, _ = io.WriteString(w, `{}`)
		case r.URL.Path == "/auth/public":
			_, _ = io.WriteString(w, `{}`)
		case r.URL.Path == "/v2/deployments":
			list(`{"resources":[{"id":"dep-1","name":"my-agent"}]}`, `{"resources":[]}`)
		case r.URL.Path == "/v2/deployments/dep-1":
			respond(`{"id":"dep-1","name":"my-agent","deployment_url":"` + backend.URL + `"}`)
		case r.URL.Path == "/api/v1/repos":
			list(`{"repos":[{"repo_handle":"my-agent"},{"repo_handle":"my-agent--u--user-1"},{"repo_handle":"my-agent-staging"}],"total":3}`, `{"repos":[],"total":0}`)
		case r.URL.Path == "/v2/sandboxes/boxes":
			list(`{"sandboxes":[{"name":"my-agent--0123456789ab","status":"ready"},{"name":"my-agent--other--0123456789ab","status":"ready"}]}`, `{"sandboxes":[]}`)
		case r.URL.Path == "/v2/sandboxes/boxes/batch-delete":
			_, _ = io.WriteString(w, `{"deleted":["my-agent--0123456789ab"],"skipped":[]}`)
		case r.URL.Path == "/v2/sandboxes/snapshots":
			list(`{"snapshots":[{"id":"snap-1","name":"my-agent--setup-0123456789abcdef"}]}`, `{"snapshots":[]}`)
		case strings.HasPrefix(r.URL.Path, "/api/v2/sandboxes/registries/"):
			respond(`{"id":"reg-1","name":"my-agent--registry"}`)
		case r.URL.Path == "/runs/crons/search":
			_, _ = io.WriteString(w, `[{"cron_id":"cron-1","metadata":{"mda_managed":true}},{"cron_id":"cron-2","metadata":{}}]`)
		case r.URL.Path == "/v1/agent-auth/apps":
			_, _ = io.WriteString(w, `[{"id":"app-1","provider":"slack","slug":"mda/slack-app/dep-1"}]`)
		case r.URL.Path == "/v1/agent-auth/connections":
			_, _ = io.WriteString(w, `{"items":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"detail":"Not Found"}`)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

func (b *mdaDeleteBackend) writes() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.calls...)
}

// mdaDeleteSetup points an API-key profile at backend and moves into a Deep
// Agent project named my-agent.
func mdaDeleteSetup(t *testing.T, backend *mdaDeleteBackend) string {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "`+backend.URL+`", "workspace_id": "ws-profile"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	noPackagedMDA(t)
	dir := mdaProject(t, "")
	agent := "import { defineDeepAgent } from \"managed-deepagents\";\n\nexport const agent = defineDeepAgent({\n  name: \"my-agent\",\n  model: \"openai:gpt-5\",\n});\n"
	if err := os.WriteFile(filepath.Join(dir, "agent.ts"), []byte(agent), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	return dir
}

func TestMDADeleteRefusesWithoutConfirmationAndListsThePlan(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	stdout, stderr, err := runMDAConnections(t, "", "mda", "delete", "--host-url", backend.URL)
	if err == nil || err.Error() != "Refusing to delete 'my-agent' without confirmation. Re-run with --yes." {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("stdout = %q", stdout)
	}
	// The refusal closes delete's own output, as in the Rust CLI, so it is
	// reported once.
	if strings.Count(stderr, "Refusing to delete") != 1 || !strings.Contains(stderr, "└  Refusing to delete 'my-agent' without confirmation. Re-run with --yes.") {
		t.Errorf("stderr:\n%s", stderr)
	}
	for _, want := range []string{
		"Will delete the LangSmith Agent Server and its tracing project",
		"Will delete Context Hub repo 'my-agent--u--user-1'",
		"Will delete Context Hub repo 'my-agent'",
		"Will delete 1 managed sandbox(es)",
		"Will delete 1 recipe snapshot(s)",
		"Will delete sandbox registry 'my-agent--registry'",
		"Will delete the Agent Auth app behind connection 'mda/slack-app/dep-1'",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr lacks %q:\n%s", want, stderr)
		}
	}
	if strings.Contains(stderr, "my-agent-staging") {
		t.Errorf("a neighbouring deployment's repo is in the plan:\n%s", stderr)
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes without confirmation: %v", writes)
	}
}

func TestMDADeleteWithYesRemovesEveryResourceInOrder(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	// `destroy` is the alias the Rust CLI has.
	_, stderr, err := runMDAConnections(t, "", "mda", "destroy", "--yes", "--host-url", backend.URL)
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	want := []string{
		`POST /v2/sandboxes/boxes/batch-delete {"names":["my-agent--0123456789ab"]}`,
		"DELETE /v2/sandboxes/snapshots/snap-1",
		"DELETE /api/v2/sandboxes/registries/my-agent--registry",
		"DELETE /runs/crons/cron-1",
		"DELETE /v1/agent-auth/apps/app-1",
		"DELETE /v2/deployments/dep-1?delete_tracing_project=true",
		"DELETE /v1/platform/hub/repos/-/my-agent--u--user-1/directories",
		"DELETE /v1/platform/hub/repos/-/my-agent/directories",
	}
	if got := backend.writes(); !reflect.DeepEqual(got, want) {
		t.Errorf("writes:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	for _, wantLine := range []string{"Delete the Slack app in Slack", "Deleted 'my-agent'."} {
		if !strings.Contains(stderr, wantLine) {
			t.Errorf("stderr lacks %q:\n%s", wantLine, stderr)
		}
	}
}

func TestMDADeleteReportsNothingToDelete(t *testing.T) {
	backend := newMDADeleteBackend(t)
	backend.empty = true
	mdaDeleteSetup(t, backend)
	// No --yes: with nothing to delete there is nothing to confirm.
	_, stderr, err := runMDAConnections(t, "", "mda", "delete", "-n", "gone-agent", "--host-url", backend.URL)
	if err != nil {
		t.Fatalf("err = %v\nstderr:\n%s", err, stderr)
	}
	if !strings.Contains(stderr, "Nothing to delete for 'gone-agent'.") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}

func TestMDADeleteNeedsAProjectDirectory(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	_, _, err := runMDAConnections(t, "", "mda", "delete", filepath.Join(t.TempDir(), "missing"), "--yes", "--host-url", backend.URL)
	if err == nil {
		t.Fatal("a missing project directory was accepted")
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}
