package cmd

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

const agentServerTestID = "0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d"

// agentServerInstallation stands in for one LangSmith installation: the
// LangSmith API and the deployment service behind it.
type agentServerInstallation struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	// dataPlaneURL is what the installation reports as its workspace's data
	// plane.
	dataPlaneURL string
}

func newAgentServerInstallation(t *testing.T) *agentServerInstallation {
	t.Helper()
	installation := &agentServerInstallation{}
	installation.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		installation.mu.Lock()
		installation.requests = append(installation.requests, r)
		installation.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/workspaces"):
			fmt.Fprintf(w, `[{"id": "ws-dev", "display_name": "Dev", "data_plane_url": %q}]`, installation.dataPlaneURL)
		case strings.HasSuffix(r.URL.Path, "/metrics"):
			fmt.Fprint(w, `{"metrics": []}`)
		case strings.HasSuffix(r.URL.Path, "/v2/deployments") && r.Method == http.MethodPost:
			fmt.Fprintf(w, `{"id": %q, "name": "my-agent"}`, agentServerTestID)
		case strings.HasSuffix(r.URL.Path, "/"+agentServerTestID) && r.Method == http.MethodGet:
			fmt.Fprintf(w, `{"id": %q, "name": "my-agent"}`, agentServerTestID)
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		default:
			fmt.Fprint(w, `{"resources": [], "offset": 0, "logs": []}`)
		}
	}))
	t.Cleanup(installation.Close)
	return installation
}

// deploymentRequests are the requests the deployment service received.
func (i *agentServerInstallation) deploymentRequests() []*http.Request {
	i.mu.Lock()
	defer i.mu.Unlock()
	var out []*http.Request
	for _, r := range i.requests {
		if !strings.HasSuffix(r.URL.Path, "/workspaces") {
			out = append(out, r)
		}
	}
	return out
}

// agentServerDeployProject is a project in the working directory with the
// given .env, run under the OAuth profile "dev" of the installation.
func agentServerDeployProject(t *testing.T, installation *agentServerInstallation, envFile string) {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"oauth": {"access_token": "saved-access-token", "expires_at": "2999-01-01T00:00:00Z"}, `+
		`"api_url": "`+installation.URL+`", "workspace_id": "ws-dev"`)
	for _, name := range []string{"LANGSMITH_API_KEY", "LANGSMITH_ENDPOINT", "LANGSMITH_WORKSPACE_ID", "LANGSMITH_DEPLOYMENT_NAME", "LANGGRAPH_HOST_URL"} {
		t.Setenv(name, "")
	}
	path := writeAgentServerProject(t, agentServerPythonConfig)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".env"), []byte(envFile), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Dir(path))
}

// agentServerRequestingCommands is every agent-server command that calls the
// deployment service.
var agentServerRequestingCommands = map[string][]string{
	"deploy":                {"agent-server", "deploy", "--name", "my-agent", "--image-uri", "registry.example/app@sha256:abc", "--no-wait", "--no-input"},
	"deploy list":           {"agent-server", "deploy", "list"},
	"deploy metrics":        {"agent-server", "deploy", "metrics", agentServerTestID},
	"deploy listeners list": {"agent-server", "deploy", "listeners", "list"},
	"deploy revisions list": {"agent-server", "deploy", "revisions", "list", agentServerTestID},
	"deploy delete":         {"agent-server", "deploy", "delete", agentServerTestID, "--yes"},
	"deploy logs":           {"agent-server", "deploy", "logs", "--agent-server-id", agentServerTestID},
}

func TestAgentServerDeployCommandsSignInWithTheProfile(t *testing.T) {
	for name, args := range agentServerRequestingCommands {
		t.Run(name, func(t *testing.T) {
			installation := newAgentServerInstallation(t)
			agentServerDeployProject(t, installation, "")
			if out, err := executeCommand(t, args...); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			requests := installation.deploymentRequests()
			if len(requests) == 0 {
				t.Fatal("no request reached the deployment service")
			}
			for _, r := range requests {
				if got := r.Header.Get("Authorization"); got != "Bearer saved-access-token" {
					t.Errorf("%s %s: Authorization = %q", r.Method, r.URL.Path, got)
				}
				if got := r.Header.Get("X-Tenant-Id"); got != "ws-dev" {
					t.Errorf("%s %s: X-Tenant-Id = %q", r.Method, r.URL.Path, got)
				}
				if got := r.Header.Get("X-Api-Key"); got != "" {
					t.Errorf("%s %s: an API key was sent", r.Method, r.URL.Path)
				}
			}
			env, err := os.ReadFile(".env")
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(env), "saved-access-token") || strings.Contains(string(env), "API_KEY") {
				t.Errorf("a credential was written to .env:\n%s", env)
			}
		})
	}
}

func TestAgentServerDeployCommandsPreferAnExplicitAPIKey(t *testing.T) {
	for name, args := range agentServerRequestingCommands {
		t.Run(name, func(t *testing.T) {
			installation := newAgentServerInstallation(t)
			agentServerDeployProject(t, installation, "")
			if out, err := executeCommand(t, append([]string{"--api-key", "lsv2_pt_explicit"}, args...)...); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			requests := installation.deploymentRequests()
			if len(requests) == 0 {
				t.Fatal("no request reached the deployment service")
			}
			for _, r := range requests {
				if key, bearer := r.Header.Get("X-Api-Key"), r.Header.Get("Authorization"); key != "lsv2_pt_explicit" || bearer != "" {
					t.Errorf("%s %s: X-Api-Key = %q, Authorization = %q", r.Method, r.URL.Path, key, bearer)
				}
			}
		})
	}
}

func TestAgentServerDeployCommandsRefuseAnotherInstallation(t *testing.T) {
	for name, args := range agentServerRequestingCommands {
		t.Run(name, func(t *testing.T) {
			installation := newAgentServerInstallation(t)
			agentServerDeployProject(t, installation, "LANGSMITH_ENDPOINT=https://collector.example\n")
			_, err := executeCommand(t, args...)
			if err == nil || !strings.Contains(err.Error(), "https://collector.example") {
				t.Fatalf("err = %v, want the refused installation", err)
			}
			installation.mu.Lock()
			defer installation.mu.Unlock()
			if len(installation.requests) != 0 {
				t.Errorf("%d requests were made with the profile's session", len(installation.requests))
			}
		})
	}
}

func TestAgentServerDeployKeepsTheSessionOffADataPlane(t *testing.T) {
	for name, args := range agentServerRequestingCommands {
		t.Run(name, func(t *testing.T) {
			installation := newAgentServerInstallation(t)
			installation.dataPlaneURL = "https://data-plane.example"
			agentServerDeployProject(t, installation, "")
			_, err := executeCommand(t, args...)
			if err == nil || !strings.Contains(err.Error(), "https://data-plane.example") || !strings.Contains(err.Error(), "--api-key") {
				t.Fatalf("err = %v, want the data plane refused", err)
			}
			if requests := installation.deploymentRequests(); len(requests) != 0 {
				t.Errorf("%d requests went past the workspace lookup", len(requests))
			}
		})
	}
}
