package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
)

const (
	mdaPrepareRunnerKey = "lsv2_pt_runner"
	mdaPrepareToken     = "test-build-token"
)

type mdaPrepareRequest struct {
	Method, Path string
	Header       http.Header
	Body         string
}

// mdaPrepareBackend stands in for the host backend, the platform API and the
// Context Hub a build runner reaches, and records what it was sent.
type mdaPrepareBackend struct {
	*httptest.Server
	mu       sync.Mutex
	requests []mdaPrepareRequest
	// deployment is the body of GET /v2/deployments/{id}.
	deployment string
	// artifactStatus answers the artifact report.
	artifactStatus int
}

func newMDAPrepareBackend(t *testing.T) *mdaPrepareBackend {
	t.Helper()
	backend := &mdaPrepareBackend{
		deployment:     `{"id":"dep-1","name":"build-agent","tenant_id":"ws-runner","is_managed_deep_agent":true}`,
		artifactStatus: http.StatusNoContent,
	}
	repoCreated := false
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		backend.mu.Lock()
		backend.requests = append(backend.requests, mdaPrepareRequest{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: string(body)})
		backend.mu.Unlock()
		status, response := http.StatusOK, `{}`
		switch path := r.URL.Path; {
		case strings.HasSuffix(path, "/build-artifacts"):
			status, response = backend.artifactStatus, ""
			if status >= 300 {
				response = `{"detail":"A revision build credential is required"}`
			}
		case strings.HasSuffix(path, "/workspaces/current/info"):
			response = `{"id":"ws-runner","display_name":"Runner","langsmith_url":"https://smith.example.com"}`
		case strings.Contains(path, "/v2/deployments/"):
			response = backend.deployment
		case regexp.MustCompile(`/repos/-/[^/]+$`).MatchString(path) && r.Method == http.MethodGet:
			if repoCreated {
				response = `{"repo":{"repo_handle":"build-agent","tags":["managed-deepagents","managed-deepagents:github","agent"]}}`
			} else {
				status, response = http.StatusNotFound, `{"detail":"not found"}`
			}
		case strings.HasSuffix(path, "/api/v1/repos") && r.Method == http.MethodPost:
			repoCreated = true
			response = `{"repo":{"repo_handle":"build-agent"}}`
		case strings.HasSuffix(path, "/directories") && r.Method == http.MethodGet:
			response = `{"commit_hash":"c0","files":{}}`
		case strings.HasSuffix(path, "/directories/commits"):
			response = `{"commit":{"commit_hash":"c1"}}`
		case strings.HasSuffix(path, "/api/v1/repos"):
			response = `{"repos":[]}`
		case strings.HasSuffix(path, "/api/v1/agents"):
			response = `{"items":[]}`
		case r.Method == http.MethodGet:
			status, response = http.StatusNotFound, `{"detail":"unrouted `+path+`"}`
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(backend.Close)
	return backend
}

func (b *mdaPrepareBackend) recorded() []mdaPrepareRequest {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]mdaPrepareRequest(nil), b.requests...)
}

// mdaPrepareRunner is a build runner's environment: its own key, endpoint and
// workspace, and a langsmith profile for somewhere else that must stay unused.
func mdaPrepareRunner(t *testing.T, endpoint string) {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "http://profile.invalid", "workspace_id": "ws-profile"`)
	t.Setenv("LANGSMITH_API_KEY", mdaPrepareRunnerKey)
	t.Setenv("LANGSMITH_ENDPOINT", endpoint)
	t.Setenv("LANGSMITH_WORKSPACE_ID", "ws-runner")
	t.Setenv("LANGCHAIN_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	t.Setenv(mda.BuildArtifactsTokenEnv, mdaPrepareToken)
}

// runMDAPrepare runs the command on its own, as the `mda` group would.
func runMDAPrepare(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	cmd := newMDAPrepareCmd()
	cmd.SilenceUsage = true
	cmd.SilenceErrors = true
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetIn(strings.NewReader(""))
	cmd.SetArgs(args)
	err := cmd.ExecuteContext(context.Background())
	return out.String(), err
}

func TestMDAPrepareIsHiddenAndTakesTheBuildRunnersFlags(t *testing.T) {
	cmd := newMDAPrepareCmd()
	if !cmd.Hidden {
		t.Error("prepare is listed in help")
	}
	if cmd.Annotations[cmdutil.NoJSONOutputAnnotation] != "true" {
		t.Error("prepare is not marked as plain output")
	}
	for name, hidden := range map[string]bool{
		"out": false, "agent-server-id": false, "deployment-id": true, "revision-id": false, "env-json": false,
		"host-url": true, "preview": false, "snapshot-owner": false, "phase": false, "deployment-name": false,
	} {
		flag := cmd.Flags().Lookup(name)
		if flag == nil {
			t.Errorf("--%s is missing", name)
			continue
		}
		if flag.Hidden != hidden {
			t.Errorf("--%s hidden = %v, want %v", name, flag.Hidden, hidden)
		}
	}
	if got := cmd.Flags().Lookup("phase").DefValue; got != "all" {
		t.Errorf("--phase default = %q", got)
	}
}

func TestMDAPrepareRejectsBadCommandLinesBeforeAnyRequest(t *testing.T) {
	backend := newMDAPrepareBackend(t)
	mdaPrepareRunner(t, backend.URL)
	root := typeScriptBuildProject(t)
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{root}, "the following required arguments were not provided:\n  --agent-server-id <AGENT_SERVER_ID>\n  --revision-id <UUID>"},
		{[]string{root, "--revision-id", "rev-1"}, "the following required arguments were not provided:\n  --agent-server-id <AGENT_SERVER_ID>"},
		{[]string{root, "--deployment-id", "dep-1"}, "the following required arguments were not provided:\n  --revision-id <UUID>"},
		{[]string{root, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", "bake"}, "invalid value 'bake' for '--phase <PHASE>'\n  [possible values: all, compile, provision]"},
		{[]string{root, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", "compile"}, "--deployment-name is required with --phase compile"},
	} {
		_, err := runMDAPrepare(t, tc.args...)
		if err == nil || err.Error() != tc.want {
			t.Errorf("%v: err = %v, want %q", tc.args, err, tc.want)
		}
	}
	if _, err := runMDAPrepare(t, root, root, "--agent-server-id", "dep-1", "--revision-id", "rev-1"); err == nil {
		t.Error("two paths were accepted")
	}
	if requests := backend.recorded(); len(requests) != 0 {
		t.Errorf("requests: %v", requests)
	}
}

// Without the revision's build credential nothing is compiled, synced or even
// looked at, and the credential never stays in the environment children get.
func TestMDAPrepareNeedsTheBuildCredentialBeforeAnythingElse(t *testing.T) {
	backend := newMDAPrepareBackend(t)
	mdaPrepareRunner(t, backend.URL)
	missing := filepath.Join(t.TempDir(), "missing")
	for _, phase := range []string{"all", "provision"} {
		for _, token := range []string{"", "  ", "private-token\r\nInjected: yes"} {
			t.Setenv(mda.BuildArtifactsTokenEnv, token)
			out, err := runMDAPrepare(t, missing, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", phase)
			if err == nil || !strings.Contains(err.Error(), "MDA_BUILD_ARTIFACTS_TOKEN") {
				t.Errorf("%s, %q: err = %v", phase, token, err)
			}
			if err != nil && strings.Contains(err.Error()+out, "private-token") {
				t.Errorf("the credential was printed: %v\n%s", err, out)
			}
			if value, set := os.LookupEnv(mda.BuildArtifactsTokenEnv); set {
				t.Errorf("the credential stayed in the environment: %q", value)
			}
		}
	}
	if requests := backend.recorded(); len(requests) != 0 {
		t.Errorf("requests: %v", requests)
	}
}

// The compile phase runs in the runner's credential-free sandbox: no key, no
// build credential, no request.
func TestMDAPrepareCompilePhaseNeedsNoCredentialsAndMakesNoRequest(t *testing.T) {
	backend := newMDAPrepareBackend(t)
	mdaPrepareRunner(t, backend.URL)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_WORKSPACE_ID", "")
	t.Setenv(mda.BuildArtifactsTokenEnv, "")
	root := typeScriptBuildProject(t)

	out, err := runMDAPrepare(t, root, "--deployment-id", "dep-1", "--revision-id", "rev-1", "--phase", "compile", "--deployment-name", "build-agent")
	if err != nil {
		t.Fatalf("mda prepare: %v\n%s", err, out)
	}
	build := filepath.Join(root, ".mda", "build")
	for _, want := range []string{"Prepared 'build-agent' for build", "Project: " + root, "file(s) into " + build} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
	record, err := os.ReadFile(filepath.Join(build, ".mda-prepare.json"))
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		DeploymentName string         `json:"deployment_name"`
		HasSkills      bool           `json:"has_skills"`
		CompiledFiles  int            `json:"compiled_files"`
		ScheduleCrons  map[string]any `json:"schedule_crons"`
	}
	if err := json.Unmarshal(record, &decoded); err != nil {
		t.Fatalf("%v\n%s", err, record)
	}
	if decoded.DeploymentName != "build-agent" || decoded.HasSkills || decoded.CompiledFiles == 0 || decoded.ScheduleCrons == nil {
		t.Errorf("record = %s", record)
	}
	if requests := backend.recorded(); len(requests) != 0 {
		t.Errorf("requests: %v", requests)
	}
}

// mdaPrepareCompiled is a project the compile phase already ran on, written to
// a separate output directory.
func mdaPrepareCompiled(t *testing.T) (root, out string) {
	t.Helper()
	root = typeScriptBuildProject(t)
	out = filepath.Join(t.TempDir(), "build")
	if output, err := runMDAPrepare(t, root, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", "compile", "--deployment-name", "build-agent", "--out", out); err != nil {
		t.Fatalf("compile phase: %v\n%s", err, output)
	}
	return root, out
}

// Provision authenticates as the runner, never as a langsmith profile, and the
// build credential travels on the artifact report alone.
func TestMDAPrepareProvisionReportsArtifactsWithTheBuildCredential(t *testing.T) {
	backend := newMDAPrepareBackend(t)
	mdaPrepareRunner(t, backend.URL)
	root, build := mdaPrepareCompiled(t)
	t.Setenv(mda.BuildArtifactsTokenEnv, mdaPrepareToken)
	envJSON := filepath.Join(t.TempDir(), "env.json")
	if err := os.WriteFile(envJSON, []byte(`{"EXTRA":"1","LANGSMITH_ENDPOINT":"http://untrusted.invalid","LANGSMITH_API_KEY":"untrusted","MDA_BUILD_ARTIFACTS_TOKEN":"untrusted-token"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	out, err := runMDAPrepare(t, root, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", "provision", "--out", build, "--env-json", envJSON, "--preview")
	if err != nil {
		t.Fatalf("mda prepare: %v\n%s", err, out)
	}
	for _, want := range []string{"Prepared 'build-agent' for build", "Project: " + root, "file(s) into " + build} {
		if !strings.Contains(out, want) {
			t.Errorf("output is missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, mdaPrepareToken) || strings.Contains(out, mdaPrepareRunnerKey) {
		t.Errorf("a credential was printed:\n%s", out)
	}

	requests := backend.recorded()
	if len(requests) == 0 {
		t.Fatal("no request was made")
	}
	var reports []mdaPrepareRequest
	for _, request := range requests {
		if got := request.Header.Get("X-Api-Key"); got != mdaPrepareRunnerKey {
			t.Errorf("%s %s: X-Api-Key = %q", request.Method, request.Path, got)
		}
		if got := request.Header.Get("X-Tenant-Id"); got != "ws-runner" {
			t.Errorf("%s %s: X-Tenant-Id = %q", request.Method, request.Path, got)
		}
		if request.Header.Get("Authorization") != "" {
			t.Errorf("%s %s carried an Authorization header", request.Method, request.Path)
		}
		if strings.HasSuffix(request.Path, "/build-artifacts") {
			reports = append(reports, request)
			continue
		}
		if got := request.Header.Values("X-Mda-Build-Token"); len(got) != 0 {
			t.Errorf("%s %s carried the build credential", request.Method, request.Path)
		}
		if strings.Contains(request.Body, mdaPrepareToken) {
			t.Errorf("%s %s sent the build credential in its body", request.Method, request.Path)
		}
	}
	if len(reports) != 1 {
		t.Fatalf("artifact reports: %v", reports)
	}
	report := reports[0]
	if last := requests[len(requests)-1]; last.Path != report.Path {
		t.Errorf("the artifact report was not the last request: %s %s", last.Method, last.Path)
	}
	if report.Method != http.MethodPut || !strings.HasSuffix(report.Path, "/v2/managed-deep-agents/dep-1/revisions/rev-1/build-artifacts") {
		t.Errorf("report = %s %s", report.Method, report.Path)
	}
	if got := report.Header.Values("X-Mda-Build-Token"); len(got) != 1 || got[0] != mdaPrepareToken {
		t.Errorf("X-MDA-Build-Token = %v", got)
	}
	if want := `{"version":1,"assistant_id":"build-agent","sandbox_recipe_snapshot":null,"bake_only_secrets":[],"schedules":[],"trigger_channel":null,"reconcile":false}`; report.Body != want {
		t.Errorf("report body =\n%s\nwant\n%s", report.Body, want)
	}
	// The repository owns the context: the Hub repo is created with the tag
	// that makes it read-only there.
	created := false
	for _, request := range requests {
		if request.Method == http.MethodPost && strings.HasSuffix(request.Path, "/api/v1/repos") {
			created = true
			if !strings.Contains(request.Body, `"managed-deepagents:github"`) {
				t.Errorf("the Context Hub repo is not tagged as GitHub-sourced: %s", request.Body)
			}
		}
	}
	if !created {
		t.Error("the Context Hub repo was not created")
	}
}

// A failure after the project loads closes the output itself, and stops
// before anything is written.
func TestMDAPrepareProvisionFailuresCloseTheOutput(t *testing.T) {
	backend := newMDAPrepareBackend(t)
	mdaPrepareRunner(t, backend.URL)
	root, build := mdaPrepareCompiled(t)
	args := []string{root, "--agent-server-id", "dep-1", "--revision-id", "rev-1", "--phase", "provision", "--out", build}

	writes := func() []string {
		var found []string
		for _, request := range backend.recorded() {
			if request.Method != http.MethodGet {
				found = append(found, request.Method+" "+request.Path)
			}
		}
		return found
	}
	check := func(name, want string) {
		t.Helper()
		t.Setenv(mda.BuildArtifactsTokenEnv, mdaPrepareToken)
		out, err := runMDAPrepare(t, args...)
		var reported ReportedError
		if err == nil || !errors.As(err, &reported) {
			t.Fatalf("%s: err = %v\n%s", name, err, out)
		}
		for _, line := range []string{"Prepare failed", "Project: " + root, want} {
			if !strings.Contains(out, line) {
				t.Errorf("%s: output is missing %q:\n%s", name, line, out)
			}
		}
	}

	backend.deployment = `{"id":"dep-1","name":"build-agent"}`
	check("not a Managed Deep Agent", "Agent Server dep-1 does not host a Managed Deep Agent")
	if found := writes(); len(found) != 0 {
		t.Errorf("writes: %v", found)
	}

	backend.deployment = `{"id":"dep-1","name":"other-agent","is_managed_deep_agent":true}`
	check("compiled for another deployment", "the build was compiled for deployment 'build-agent', not 'other-agent'")
	for _, write := range writes() {
		if strings.HasSuffix(write, "/build-artifacts") {
			t.Errorf("artifacts were reported: %s", write)
		}
	}

	backend.deployment = `{"id":"dep-1","name":"build-agent","is_managed_deep_agent":true}`
	backend.artifactStatus = http.StatusForbidden
	check("refused report", "failed to report build artifacts to LangSmith: A revision build credential is required (HTTP 403)")

	t.Setenv("LANGSMITH_WORKSPACE_ID", "")
	check("no workspace", "LANGSMITH_WORKSPACE_ID is required so platform calls are scoped to the Agent Server's workspace")
	t.Setenv("LANGSMITH_API_KEY", "")
	check("no key", "LANGSMITH_API_KEY is required; `mda prepare` never prompts")
}
