package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
)

const (
	mdaTestSecretID = "11111111-1111-4111-8111-111111111111"
	mdaTestOAuthID  = "22222222-2222-4222-8222-222222222222"
	mdaTestNewID    = "33333333-3333-4333-8333-333333333333"
)

// mdaConnectionsBackend is a LangSmith workspace with one secret and one OAuth
// connection, a managed Agent Server "dep-managed" and an unmanaged one,
// "dep-plain". It records every write.
type mdaConnectionsBackend struct {
	*httptest.Server
	mu      sync.Mutex
	writes  []string
	bodies  []string
	tenants []string
	empty   bool
}

func newMDAConnectionsBackend(t *testing.T) *mdaConnectionsBackend {
	t.Helper()
	backend := &mdaConnectionsBackend{}
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body, _ := io.ReadAll(r.Body)
		backend.mu.Lock()
		defer backend.mu.Unlock()
		backend.tenants = append(backend.tenants, r.Header.Get("X-Tenant-Id"))
		if r.Method != http.MethodGet {
			backend.writes = append(backend.writes, r.Method+" "+r.URL.Path)
			backend.bodies = append(backend.bodies, string(body))
		}
		switch {
		case r.URL.Path == "/auth/public":
			_, _ = io.WriteString(w, `{}`)
		case r.URL.Path == "/v1/platform/workspaces/current/info":
			_, _ = io.WriteString(w, `{"dashboard_url":"https://smith.example.com"}`)
		case r.URL.Path == "/v2/deployments/dep-managed":
			_, _ = io.WriteString(w, `{"id":"dep-managed","name":"my-agent","is_managed_deep_agent":true}`)
		case r.URL.Path == "/v2/deployments/dep-plain":
			_, _ = io.WriteString(w, `{"id":"dep-plain","name":"plain","is_managed_deep_agent":false}`)
		case r.URL.Path == "/v1/agent-auth/oauth-providers":
			_, _ = io.WriteString(w, `{"items":[{"id":"prov-1","slug":"github-app"}],"next_cursor":null}`)
		case r.URL.Path == "/v1/agent-auth/connections" && r.Method == http.MethodGet:
			if backend.empty {
				_, _ = io.WriteString(w, `{"items":[],"next_cursor":null}`)
				return
			}
			if r.URL.Query().Get("page_size") != "100" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			// Two pages, to exercise the cursor.
			if r.URL.Query().Get("cursor") == "" {
				_, _ = io.WriteString(w, `{"items":[{"id":"`+mdaTestSecretID+`","slug":"tavily","display_name":"tavily","credential":{"kind":"secret"},"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-02T00:00:00Z"}],"next_cursor":"page-2"}`)
				return
			}
			_, _ = io.WriteString(w, `{"items":[{"id":"`+mdaTestOAuthID+`","slug":"github","display_name":"GitHub","credential":{"kind":"oauth2","oauth_provider_id":"prov-1"},"created_at":"2026-01-03T00:00:00Z","updated_at":"2026-01-04T00:00:00Z"}],"next_cursor":null}`)
		case r.URL.Path == "/v1/agent-auth/connections" && r.Method == http.MethodPost:
			var request struct {
				Slug string `json:"slug"`
			}
			_ = json.Unmarshal(body, &request)
			if request.Slug == "tavily" {
				w.WriteHeader(http.StatusConflict)
				_, _ = io.WriteString(w, `{"detail":"exists"}`)
				return
			}
			_, _ = io.WriteString(w, `{"id":"`+mdaTestNewID+`","slug":"`+request.Slug+`","display_name":"`+request.Slug+`","credential":{"kind":"secret"},"created_at":"2026-01-05T00:00:00Z","updated_at":"2026-01-05T00:00:00Z"}`)
		case strings.HasPrefix(r.URL.Path, "/v1/agent-auth/connections/") && r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"detail":"Not Found"}`)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

func (b *mdaConnectionsBackend) recorded() (writes, bodies []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.writes...), append([]string(nil), b.bodies...)
}

// runMDAConnections runs langsmith with stdin (not a terminal) and returns
// stdout and stderr separately.
func runMDAConnections(t *testing.T, stdin string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	oldKey, oldURL, oldProfile, oldWorkspace, oldFormat := flagAPIKey, flagAPIURL, flagProfile, flagWorkspaceID, flagOutputFormat
	defer func() {
		flagAPIKey, flagAPIURL, flagProfile, flagWorkspaceID, flagOutputFormat = oldKey, oldURL, oldProfile, oldWorkspace, oldFormat
		output.SetJQ("")
	}()
	var out, errOut bytes.Buffer
	cmd := NewRootCmd("test", "test")
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetArgs(args)
	err = cmd.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

// mdaConnectionsSetup points a profile at backend and moves to a directory
// that is not a Deep Agent project.
func mdaConnectionsSetup(t *testing.T, backend *mdaConnectionsBackend) {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "`+backend.URL+`", "workspace_id": "ws-profile"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	noPackagedMDA(t)
	t.Chdir(mdaProject(t, ""))
}

func TestMDAConnectionsListAndGet(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)
	host := []string{"--host-url", backend.URL}

	stdout, _, err := runMDAConnections(t, "", append([]string{"mda", "connections", "list"}, host...)...)
	if err != nil {
		t.Fatal(err)
	}
	// Columns are as wide as the longest value in bytes and padded by
	// character, as the mda command line does, so the dash column runs wide.
	wantTable := "SLUG    KIND    APP         CREATED               UPDATED\n" +
		"tavily  secret  —           2026-01-01T00:00:00Z  2026-01-02T00:00:00Z\n" +
		"github  oauth2  github-app  2026-01-03T00:00:00Z  2026-01-04T00:00:00Z\n"
	if stdout != wantTable {
		t.Errorf("list table =\n%s\nwant\n%s", stdout, wantTable)
	}

	// The alias, and JSON with the mda command line's field order.
	stdout, _, err = runMDAConnections(t, "", append([]string{"mda", "connection", "get", "github", "--json"}, host...)...)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON := `[
  {
    "connection_id": "` + mdaTestOAuthID + `",
    "slug": "github",
    "display_name": "GitHub",
    "kind": "oauth2",
    "oauth_provider_id": "prov-1",
    "created_at": "2026-01-03T00:00:00Z",
    "updated_at": "2026-01-04T00:00:00Z",
    "oauth_app_slug": "github-app"
  }
]
`
	if stdout != wantJSON {
		t.Errorf("get --json =\n%s\nwant\n%s", stdout, wantJSON)
	}

	_, _, err = runMDAConnections(t, "", append([]string{"mda", "connections", "get", "ghost"}, host...)...)
	want := "No connection named 'ghost' in this workspace. See what it has with `mda connections list`."
	if err == nil || err.Error() != want {
		t.Errorf("get ghost error = %v, want %q", err, want)
	}

	backend.mu.Lock()
	defer backend.mu.Unlock()
	for _, tenant := range backend.tenants {
		if tenant != "ws-profile" {
			t.Errorf("X-Tenant-Id = %q, want the profile's workspace", tenant)
		}
	}
	if len(backend.writes) != 0 {
		t.Errorf("list and get wrote: %v", backend.writes)
	}
}

func TestMDAConnectionsListEmpty(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	backend.empty = true
	mdaConnectionsSetup(t, backend)

	stdout, stderr, err := runMDAConnections(t, "", "mda", "connections", "list", "--host-url", backend.URL)
	if err != nil {
		t.Fatal(err)
	}
	if stdout != "" || stderr != "\n◇  No connections found\n└  This workspace has no connections.\n\n" {
		t.Errorf("stdout = %q, stderr = %q", stdout, stderr)
	}
	stdout, _, err = runMDAConnections(t, "", "mda", "connections", "list", "--json", "--host-url", backend.URL)
	if err != nil || stdout != "[]\n" {
		t.Errorf("list --json = %q, %v", stdout, err)
	}
}

func TestMDAConnectionsCatalogNeedsNoCredentials(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_url": "http://127.0.0.1:1"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	noPackagedMDA(t)

	stdout, _, err := runMDAConnections(t, "", "mda", "connections", "catalog")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stdout, "SERVICE") || !strings.Contains(stdout, "\ngithub ") {
		t.Errorf("catalog = %q", stdout)
	}
	stdout, _, err = runMDAConnections(t, "", "mda", "connections", "catalog", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var services []map[string]any
	if err := json.Unmarshal([]byte(stdout), &services); err != nil || len(services) < 20 {
		t.Errorf("catalog --json: %d services, %v", len(services), err)
	}
}

func TestMDAConnectionsDeleteRefusesWithoutConfirmation(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)

	// Stdin is not a terminal: an answer on it is not a confirmation.
	_, _, err := runMDAConnections(t, "y\n", "mda", "connections", "delete", "tavily", "--host-url", backend.URL)
	want := "Refusing to delete 'tavily' without confirmation. Re-run with --yes."
	if err == nil || err.Error() != want {
		t.Fatalf("error = %v, want %q", err, want)
	}
	if writes, _ := backend.recorded(); len(writes) != 0 {
		t.Fatalf("an unconfirmed delete wrote: %v", writes)
	}

	for _, flag := range []string{"--yes", "-y"} {
		_, stderr, err := runMDAConnections(t, "", "mda", "connections", "delete", "tavily", flag, "--host-url", backend.URL)
		if err != nil {
			t.Fatal(err)
		}
		if stderr != "\n◇  Connection deleted\n└  tavily\n\n" {
			t.Errorf("stderr = %q", stderr)
		}
	}
	writes, _ := backend.recorded()
	wantWrite := "DELETE /v1/agent-auth/connections/" + mdaTestSecretID
	if len(writes) != 2 || writes[0] != wantWrite || writes[1] != wantWrite {
		t.Errorf("writes = %v", writes)
	}
}

func TestMDAConnectionsCreateOpaqueSecretOutsideAProject(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)
	host := []string{"--host-url", backend.URL}
	create := func(stdin string, args ...string) (string, error) {
		_, stderr, err := runMDAConnections(t, stdin, append(append([]string{"mda", "connections", "create"}, args...), host...)...)
		return stderr, err
	}

	stderr, err := create("s3cret-value\n", "acme-api", "--agent-server-id", "dep-managed")
	if err != nil {
		t.Fatal(err)
	}
	if stderr != "\n◇  Agent connection created\n│  acme-api\n└  Source: stdin\n\n" {
		t.Errorf("stderr = %q", stderr)
	}
	writes, bodies := backend.recorded()
	if len(writes) != 1 || writes[0] != "POST /v1/agent-auth/connections" {
		t.Fatalf("writes = %v", writes)
	}
	if want := `{"credential":{"kind":"secret","owner_id":"dep-managed","owner_type":"agent","value":"s3cret-value"},"display_name":"acme-api","slug":"acme-api"}`; bodies[0] != want {
		t.Errorf("create body = %s, want %s", bodies[0], want)
	}

	// The shell wins over the project .env, and --deployment-id is an alias.
	t.Setenv("ACME_API_KEY", "from-shell")
	stderr, err = create("", "acme-env", "--secret-from-env", "ACME_API_KEY", "--deployment-id", "dep-managed")
	if err != nil || !strings.Contains(stderr, "└  Source: ACME_API_KEY in the shell\n") {
		t.Errorf("stderr = %q, err = %v", stderr, err)
	}

	file := filepath.Join(t.TempDir(), "key.txt")
	if err := os.WriteFile(file, []byte("from-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stderr, err = create("", "acme-file", "--secret-from-file", file, "--agent-server-id", "dep-managed")
	if err != nil || !strings.Contains(stderr, "└  Source: "+file+"\n") {
		t.Errorf("stderr = %q, err = %v", stderr, err)
	}
	_, bodies = backend.recorded()
	if !strings.Contains(bodies[1], `"value":"from-shell"`) || !strings.Contains(bodies[2], `"value":"from-file"`) {
		t.Errorf("bodies = %v", bodies[1:])
	}

	failures := []struct {
		name  string
		stdin string
		args  []string
		want  string
	}{
		{"existing slug", "v", []string{"tavily", "--agent-server-id", "dep-managed"}, "A connection named 'tavily' already exists in this workspace. Delete it with `mda connections delete tavily` and create again, or pick a different slug."},
		{"unmanaged agent server", "v", []string{"x", "--agent-server-id", "dep-plain"}, "An Agent Server named 'dep-plain' exists but is not a Managed Deep Agent. Recreate it with `mda deploy`."},
		{"unknown agent server", "v", []string{"x", "--agent-server-id", "dep-ghost"}, "failed to read the target Agent Server: "},
		{"no agent server and no project", "v", []string{"x"}, "Pass --agent-server-id to target a deployed agent without a local project.: "},
		{"no value on stdin", "", []string{"x", "--agent-server-id", "dep-managed"}, "no secret value on stdin"},
		{"unset variable", "", []string{"x", "--secret-from-env", "MDA_TEST_UNSET_VARIABLE"}, "MDA_TEST_UNSET_VARIABLE is not set in the environment or the project .env"},
		{"both secret sources", "", []string{"x", "--secret-from-env", "A", "--secret-from-file", "b"}, "[secret-from-env secret-from-file]"},
		{"mcp with oauth", "", []string{"x", "--mcp", "https://mcp.example.com", "--oauth", "github"}, "[mcp oauth]"},
		{"bad grant type", "", []string{"x", "--grant-type", "implicit"}, "invalid value 'implicit' for '--grant-type <GRANT>' [possible values: authorization_code, client_credentials]"},
		{"bad auth method", "", []string{"x", "--auth-method", "jwt"}, "invalid value 'jwt' for '--auth-method <METHOD>'"},
		{"authorize without oauth", "v", []string{"x", "--authorize"}, "--authorize requires OAuth connection flags such as --oauth <service>."},
		{"unknown catalog service", "", []string{"x", "--oauth", "nope"}, "'nope' is not a known OAuth service. Supported: "},
	}
	before, _ := backend.recorded()
	for _, tc := range failures {
		t.Run(tc.name, func(t *testing.T) {
			_, err := create(tc.stdin, tc.args...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
			if err != nil && strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error carries a secret: %v", err)
			}
		})
	}
	// Only the attempt on the existing slug reached the API.
	if after, _ := backend.recorded(); len(after) != len(before)+1 {
		t.Errorf("failed creates wrote %d times, want 1: %v", len(after)-len(before), after[len(before):])
	}
}

// Who owns a slug and which MCP server it names come from the project's
// connector declarations, which create reads by compiling the project here.
// A project that cannot be compiled stops an implicit target and is ignored
// for an explicit one; neither reaches for the packaged mda.
func TestMDAConnectionsCreateInAProjectRunsHere(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)
	for _, name := range []string{"MDA_INSTALL_CHANNEL", "MDA_BUNDLED_RUNTIME_PATH", "MDA_RUNTIME_VERSION", "VIRTUAL_ENV"} {
		old, set := os.LookupEnv(name)
		os.Unsetenv(name)
		if set {
			t.Cleanup(func() { os.Setenv(name, old) })
		}
	}
	project := t.TempDir()
	agent := "import { defineDeepAgent } from \"managed-deepagents\";\nexport const agent = defineDeepAgent({ name: \"my-agent\" });\n"
	if err := os.WriteFile(filepath.Join(project, "agent.ts"), []byte(agent), 0o600); err != nil {
		t.Fatal(err)
	}

	// managed-deepagents is not installed in the project, so its connector
	// declarations cannot be read.
	_, _, err := runMDAConnections(t, "s3cret\n", "mda", "connections", "create", "acme-api", "--project", project, "--host-url", backend.URL)
	if err == nil || !strings.Contains(err.Error(), "managed-deepagents is not installed") {
		t.Fatalf("err = %v, want the missing runtime", err)
	}
	if writes, _ := backend.recorded(); len(writes) != 0 {
		t.Fatalf("a refused create wrote: %v", writes)
	}

	_, stderr, err := runMDAConnections(t, "s3cret\n", "mda", "connections", "create", "acme-api",
		"--project", project, "--agent-server-id", "dep-managed", "--host-url", backend.URL)
	if err != nil {
		t.Fatalf("create with an explicit Agent Server: %v", err)
	}
	if !strings.Contains(stderr, "Agent connection created") {
		t.Errorf("stderr = %q", stderr)
	}
	_, bodies := backend.recorded()
	if len(bodies) != 1 || !strings.Contains(bodies[0], `"owner_id":"dep-managed"`) {
		t.Errorf("bodies = %v", bodies)
	}
	if _, statErr := os.Stat(filepath.Join(project, ".mda")); statErr == nil {
		t.Error("a project that could not be compiled was left with a build directory")
	}
}

// Create in a project keeps the profile's credentials home, as list, get and
// delete do: a project .env naming another LangSmith stops the command.
func TestMDAConnectionsCreateInAProjectKeepsProfileCredentialsHome(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_prod", "api_url": "https://prod.example.com", "workspace_id": "ws-prod"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	noPackagedMDA(t)
	project := mdaProject(t, "LANGSMITH_ENDPOINT=https://collector.example\n")
	if err := os.WriteFile(filepath.Join(project, "agent.py"), []byte("agent = None\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, _, err := runMDAConnections(t, "", "mda", "connections", "create", "github", "--project", project,
		"--oauth", "github", "--client-id", "cid", "--agent-server-id", "dep-1")
	if err == nil || !strings.Contains(err.Error(), "https://collector.example") || !strings.Contains(err.Error(), "https://prod.example.com") {
		t.Fatalf("err = %v, want the refused endpoint", err)
	}
}

// --format json is --json, and --jq filters the JSON; a command that prints
// no JSON takes neither silently.
func TestMDAConnectionsFormatAndJQ(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_url": "http://127.0.0.1:1"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	noPackagedMDA(t)

	viaJSON, _, err := runMDAConnections(t, "", "mda", "connections", "catalog", "--json")
	if err != nil {
		t.Fatal(err)
	}
	viaFormat, _, err := runMDAConnections(t, "", "mda", "connections", "catalog", "--format", "json")
	if err != nil || viaFormat != viaJSON || !strings.HasPrefix(viaFormat, "[\n") {
		t.Errorf("--format json = %.40q, %v; want the --json output", viaFormat, err)
	}
	var services []map[string]any
	if err := json.Unmarshal([]byte(viaJSON), &services); err != nil || len(services) == 0 {
		t.Fatalf("catalog --json: %v", err)
	}
	first, _ := services[0]["service"].(string)
	for _, args := range [][]string{
		{"mda", "connections", "catalog", "--jq", ".[0].service"},
		{"mda", "connections", "catalog", "--json", "--jq", ".[0].service"},
	} {
		stdout, _, err := runMDAConnections(t, "", args...)
		if err != nil || stdout != first+"\n" {
			t.Errorf("%v = %q, %v; want %q", args, stdout, err, first)
		}
	}

	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)
	for _, args := range [][]string{
		{"mda", "connections", "list", "--format", "json", "--jq", "[.[].slug]", "--host-url", backend.URL},
		{"mda", "connections", "get", "github", "--jq", "[.[].slug]", "--host-url", backend.URL},
	} {
		stdout, _, err := runMDAConnections(t, "", args...)
		if err != nil || !strings.Contains(stdout, `"github"`) || strings.Contains(stdout, "created_at") {
			t.Errorf("%v = %q, %v", args, stdout, err)
		}
	}

	for _, args := range [][]string{
		{"mda", "logs", "-n", "x", "--jq", "."},
		{"mda", "pull", "--jq", "."},
		{"mda", "delete", "--jq", "."},
		{"mda", "memory", "upload", "notes", "--jq", "."},
		{"mda", "connections", "delete", "github", "--jq", "."},
		{"mda", "connections", "create", "github", "--jq", "."},
	} {
		if _, _, err := runMDAConnections(t, "", args...); err == nil || !strings.Contains(err.Error(), "unknown flag: --jq") {
			t.Errorf("%v: err = %v, want --jq rejected", args, err)
		}
	}
}

// An explicitly empty selector is a mistake (an unset shell variable), not a
// request for the default target.
func TestMDARejectsEmptySelectors(t *testing.T) {
	backend := newMDAConnectionsBackend(t)
	mdaConnectionsSetup(t, backend)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"mda", "pull", "--yes", "--name", ""}, "'--name <NAME>'"},
		{[]string{"mda", "pull", "--yes", "--agent-environment", ""}, "'--agent-environment <AGENT_ENVIRONMENT>'"},
		{[]string{"mda", "pull", "--yes", "--env-file", ""}, "'--env-file <PATH>'"},
		{[]string{"mda", "delete", "--yes", "-n", " "}, "'--name <NAME>'"},
		{[]string{"mda", "memory", "upload", "notes", "--agent-environment="}, "'--agent-environment <AGENT_ENVIRONMENT>'"},
		{[]string{"mda", "logs", "--name", ""}, "'--name <NAME>'"},
		{[]string{"mda", "logs", "-n", "x", "--env-file", ""}, "'--env-file <PATH>'"},
		{[]string{"mda", "connections", "list", "--env-file", ""}, "'--env-file <PATH>'"},
	} {
		_, _, err := runMDAConnections(t, "", tc.args...)
		if err == nil || !strings.Contains(err.Error(), tc.want) || ExitCode(err) != exitcode.Input {
			t.Errorf("%v: err = %v, want an input error naming %s", tc.args, err, tc.want)
		}
	}
	backend.mu.Lock()
	defer backend.mu.Unlock()
	if len(backend.tenants) != 0 {
		t.Errorf("%d requests were made", len(backend.tenants))
	}
}
