package cmd

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// mdaLogsBackend is a LangSmith with one Agent Server, "my-agent", and two
// log lines. It records the auth each logs request carried.
type mdaLogsBackend struct {
	*httptest.Server
	mu      sync.Mutex
	headers []http.Header
	bodies  []string
}

func newMDALogsBackend(t *testing.T) *mdaLogsBackend {
	t.Helper()
	backend := &mdaLogsBackend{}
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/auth/public":
			_, _ = io.WriteString(w, `{}`)
		case "/v2/deployments":
			_, _ = io.WriteString(w, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`)
		case "/v1/platform/workspaces/current/info":
			_, _ = io.WriteString(w, `{"dashboard_url":"https://smith.example.com"}`)
		case "/v1/projects/dep-1/deploy_logs":
			body, _ := io.ReadAll(r.Body)
			backend.mu.Lock()
			backend.headers = append(backend.headers, r.Header.Clone())
			backend.bodies = append(backend.bodies, string(body))
			backend.mu.Unlock()
			_, _ = io.WriteString(w, `{"logs":[{"id":"b","timestamp":1769472001000,"level":"ERROR","message":"two"},{"id":"a","timestamp":1769472000000,"level":"INFO","message":"one"}]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"detail":"Not Found"}`)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

// mdaProject returns a project directory whose .env holds env.
func mdaProject(t *testing.T, env string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

// noPackagedMDA fails the test if the command reaches for the packaged mda.
func noPackagedMDA(t *testing.T) {
	t.Helper()
	t.Setenv(envMDABin, filepath.Join(t.TempDir(), "no-such-mda"))
	t.Setenv("PATH", t.TempDir())
}

func TestMDALogsRunsNativelyWithProfileCredentials(t *testing.T) {
	backend := newMDALogsBackend(t)
	cases := []struct {
		name       string
		profile    string
		envKey     string
		projectEnv string
		agent      string
		args       []string
		wantHeader [2]string
		wantTenant string
	}{
		{
			name:       "oauth profile",
			profile:    `"oauth": {"access_token": "saved-access-token", "expires_at": "2999-01-01T00:00:00Z"}, "api_url": "` + backend.URL + `", "workspace_id": "ws-profile"`,
			args:       []string{"mda", "logs", "-n", "My Agent", "--level", "warning", "-l", "50"},
			wantHeader: [2]string{"Authorization", "Bearer saved-access-token"},
			wantTenant: "ws-profile",
		},
		{
			name:       "api key profile, workspace flag",
			profile:    `"api_key": "lsv2_pt_profile", "api_url": "` + backend.URL + `", "workspace_id": "ws-profile"`,
			args:       []string{"mda", "logs", "--name", "my-agent", "--level", "warning", "-l", "50", "--workspace-id", "ws-flag"},
			wantHeader: [2]string{"X-Api-Key", "lsv2_pt_profile"},
			wantTenant: "ws-flag",
		},
		{
			name:       "project .env key and workspace over the profile",
			profile:    `"api_key": "lsv2_pt_profile", "api_url": "` + backend.URL + `", "workspace_id": "ws-profile"`,
			projectEnv: "LANGSMITH_API_KEY=lsv2_pt_file\nLANGSMITH_WORKSPACE_ID=ws-file\n",
			args:       []string{"mda", "logs", "-n", "my-agent", "--level", "warning", "-l", "50"},
			wantHeader: [2]string{"X-Api-Key", "lsv2_pt_file"},
			wantTenant: "ws-file",
		},
		{
			name:       "shell key over the project .env",
			profile:    `"api_url": "` + backend.URL + `"`,
			envKey:     "lsv2_pt_shell",
			projectEnv: "LANGSMITH_API_KEY=lsv2_pt_file\n",
			args:       []string{"--workspace", "ws-global", "mda", "logs", "-n", "my-agent", "--level", "warning", "-l", "50", "--no-follow"},
			wantHeader: [2]string{"X-Api-Key", "lsv2_pt_shell"},
			wantTenant: "ws-global",
		},
		{
			// Without --name the agent file names the Agent Server, and it is
			// read here: no packaged mda is involved.
			name:       "name from the project's agent file",
			profile:    `"api_key": "lsv2_pt_profile", "api_url": "` + backend.URL + `", "workspace_id": "ws-profile"`,
			agent:      "import { defineDeepAgent } from \"managed-deepagents\";\n\nexport const agent = defineDeepAgent({\n  name: \"my-agent\",\n  model: \"openai:gpt-5\",\n});\n",
			args:       []string{"mda", "logs", "--level", "warning", "-l", "50", "--no-follow"},
			wantHeader: [2]string{"X-Api-Key", "lsv2_pt_profile"},
			wantTenant: "ws-profile",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetClaudeGlobals(t)
			writeClaudeTestConfig(t, tc.profile)
			t.Setenv("LANGSMITH_API_KEY", tc.envKey)
			noPackagedMDA(t)
			backend.mu.Lock()
			backend.headers, backend.bodies = nil, nil
			backend.mu.Unlock()

			// A stub on localhost is neither SaaS nor a self-hosted install, so
			// name its host backend outright.
			project := mdaProject(t, tc.projectEnv)
			if tc.agent != "" {
				if err := os.WriteFile(filepath.Join(project, "agent.ts"), []byte(tc.agent), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			args := append(tc.args, "--host-url", backend.URL, project)
			out, err := executeCommand(t, args...)
			if err != nil {
				t.Fatalf("langsmith mda logs returned error: %v\n%s", err, out)
			}
			// A buffer is not a terminal, so the command prints and exits.
			want := "2026-01-27T00:00:00.000Z  INFO      one\n2026-01-27T00:00:01.000Z  ERROR     two\n"
			if !strings.Contains(out, want) {
				t.Errorf("output = %q, want it to contain %q", out, want)
			}
			backend.mu.Lock()
			defer backend.mu.Unlock()
			if len(backend.headers) != 1 {
				t.Fatalf("logs requests = %d, want 1", len(backend.headers))
			}
			if got := backend.headers[0].Get(tc.wantHeader[0]); got != tc.wantHeader[1] {
				t.Errorf("%s = %q, want %q", tc.wantHeader[0], got, tc.wantHeader[1])
			}
			if got := backend.headers[0].Get("X-Tenant-Id"); got != tc.wantTenant {
				t.Errorf("X-Tenant-Id = %q, want %q", got, tc.wantTenant)
			}
			if got := backend.bodies[0]; got != `{"level":"WARNING","limit":50,"order":"desc"}` {
				t.Errorf("logs request body = %s", got)
			}
		})
	}
}

func TestMDALogsFailures(t *testing.T) {
	backend := newMDALogsBackend(t)
	profile := `"api_key": "lsv2_pt_profile", "api_url": "` + backend.URL + `"`
	cases := []struct {
		name    string
		profile string
		args    []string
		want    string
	}{
		{"unknown agent server", profile, []string{"mda", "logs", "-n", "ghost"}, "No Agent Server named 'ghost' exists in this workspace.\nDeploy it with `mda deploy` first, or pass `-n <name>` / `--workspace-id <id>` if it lives under a different name or workspace (https://smith.example.com)."},
		{"ambiguous name", profile, []string{"mda", "logs", "-n", "foo--bar"}, `name "foo--bar" is ambiguous after normalization; use "foo-bar" explicitly`},
		{"no name outside a project", profile, []string{"mda", "logs"}, "is not a Managed Deep Agent project (no agent.ts, agent.tsx, or agent.py found)"},
		{"unknown level", profile, []string{"mda", "logs", "-n", "my-agent", "--level", "loud"}, "invalid value 'loud' for '--level <LEVEL>'"},
		{"too many lines", profile, []string{"mda", "logs", "-n", "my-agent", "--lines", "10001"}, "10001 is not in 1..=10000"},
		{"follow and no-follow", profile, []string{"mda", "logs", "-n", "my-agent", "-f", "--no-follow"}, "[follow no-follow]"},
		{"missing env file", profile, []string{"mda", "logs", "-n", "my-agent", "--env-file", "no-such.env"}, "--env-file no-such.env does not exist or is not a file"},
		{"no credentials", `"api_url": "` + backend.URL + `"`, []string{"mda", "logs", "-n", "my-agent"}, "no LangSmith credentials found.\nSign in with `langsmith auth login`"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resetClaudeGlobals(t)
			writeClaudeTestConfig(t, tc.profile)
			t.Setenv("LANGSMITH_API_KEY", "")
			noPackagedMDA(t)
			t.Chdir(mdaProject(t, ""))

			_, err := executeCommand(t, append(tc.args, "--host-url", backend.URL)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// Anything after -- runs in the packaged mda, a ported command included.
func TestMDALogsAfterDoubleDashRunsInThePackagedMDA(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	dir := t.TempDir()
	out := fakeMDA(t, dir, "mda")
	t.Setenv(envMDABin, filepath.Join(dir, "mda"))
	exitCode := captureExit(t)

	if _, err := executeCommand(t, "mda", "--", "logs", "-n", "my-agent", "-f"); err != nil {
		t.Fatalf("langsmith mda returned error: %v", err)
	}
	if *exitCode != 7 {
		t.Fatalf("exit code = %d, want mda's 7", *exitCode)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"arg=logs\narg=-n\narg=my-agent\narg=-f\n", "LANGSMITH_API_KEY=lsv2_pt_profile"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("mda did not see %q; got:\n%s", want, got)
		}
	}
}

// `mda dev` hands an OAuth profile to the dev server by name, so the name has
// to be the one --profile chose, not LANGSMITH_PROFILE's or the current one.
func TestMDACLIAuthNamesTheProfileTheFlagChose(t *testing.T) {
	resetClaudeGlobals(t)
	path := filepath.Join(t.TempDir(), "config.json")
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_API_KEY", "")
	config := `{"current_profile": "dev", "profiles": {` +
		`"dev": {"api_url": "https://dev.example.com", "oauth": {"access_token": "dev-access-token", "expires_at": "2999-01-01T00:00:00Z"}},` +
		`"other": {"api_url": "https://other.example.com", "oauth": {"access_token": "other-access-token", "expires_at": "2999-01-01T00:00:00Z"}},` +
		`"staging": {"api_url": "https://staging.example.com", "workspace_id": "ws-staging", "oauth": {"access_token": "staging-access-token", "expires_at": "2999-01-01T00:00:00Z"}}}}`
	if err := os.WriteFile(path, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_PROFILE", "other")
	flagProfile = "staging"

	auth, err := mdaCLIAuth()
	if err != nil {
		t.Fatal(err)
	}
	if auth.Profile.ProfileName != "staging" || auth.ProfileName != "staging" || !auth.ProfilePinned {
		t.Errorf("profile = %q / %q, pinned %v; want staging, pinned", auth.Profile.ProfileName, auth.ProfileName, auth.ProfilePinned)
	}
	if auth.Profile.APIKey != "" || auth.Profile.OAuthAccessToken != "" {
		t.Error("an OAuth profile is handed over by name, without a key or token")
	}
	if auth.ProfileAPIURL != "https://staging.example.com" || auth.ProfileWorkspaceID != "ws-staging" {
		t.Errorf("api_url = %q, workspace = %q", auth.ProfileAPIURL, auth.ProfileWorkspaceID)
	}
}
