package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
)

// runDryRunCommand runs args against a server that records writes and finds
// no project by name, with stdin that is not a terminal.
func runDryRunCommand(t *testing.T, args ...string) (stdout, stderr string, err error, writes []string) {
	t.Helper()
	notTerminal(t)
	var mu sync.Mutex
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			mu.Lock()
			writes = append(writes, r.Method+" "+r.URL.Path)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`[]`))
	})
	t.Cleanup(setupTestEnv(t, ts.URL))
	// A request that skips the explicit flags must reach this server too, not
	// the default API URL.
	t.Setenv("LANGSMITH_ENDPOINT", ts.URL)
	t.Setenv("LANGSMITH_API_KEY", "test-api-key")
	prevExit := exitGenerated
	exitGenerated = func(int) {}
	t.Cleanup(func() { exitGenerated = prevExit })
	root := NewRootCmd("test", "test")
	var out, errOut bytes.Buffer
	root.SetIn(strings.NewReader(""))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append(args, "--api-key", "test-api-key", "--api-url", ts.URL))
	captureStdout(t, func() { err = root.Execute() })
	mu.Lock()
	defer mu.Unlock()
	return out.String(), errOut.String(), err, writes
}

func TestDryRunAppliesJQ(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "generated delete", args: []string{"prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111"}},
		{name: "hand-written delete", args: []string{"sandboxes", "delete", "my-box"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, _, err, writes := runDryRunCommand(t, append(tt.args, "--dry-run", "--jq", ".dry_run")...)
			if !errors.Is(err, ErrDryRun) {
				t.Fatalf("err = %v, want ErrDryRun", err)
			}
			if strings.TrimSpace(stdout) != "true" {
				t.Errorf("stdout = %q, want the filtered value true", stdout)
			}
			if len(writes) > 0 {
				t.Errorf("writes = %v, want none", writes)
			}
		})
	}
}

func TestGeneratedDryRunValues(t *testing.T) {
	webhook := []string{"prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111"}

	t.Run("explicit false asks for confirmation like no flag", func(t *testing.T) {
		_, _, err, writes := runDryRunCommand(t, append(webhook, "--dry-run=false")...)
		if err == nil || !strings.Contains(err.Error(), "refusing to continue without confirmation") {
			t.Fatalf("err = %v, want the confirmation refusal", err)
		}
		if len(writes) > 0 {
			t.Errorf("writes = %v, want none", writes)
		}
	})
	t.Run("malformed value is an error", func(t *testing.T) {
		_, _, err, writes := runDryRunCommand(t, append(webhook, "--dry-run=maybe")...)
		if err == nil || !strings.Contains(err.Error(), `invalid value "maybe" for --dry-run`) {
			t.Fatalf("err = %v, want an invalid-value error", err)
		}
		if len(writes) > 0 {
			t.Errorf("writes = %v, want none", writes)
		}
	})
	t.Run("unknown project fails before the preview", func(t *testing.T) {
		stdout, _, err, writes := runDryRunCommand(t, "projects", "insights", "delete", "--project", "no-such-project", "--job-id", "11111111-1111-1111-1111-111111111111", "--dry-run")
		if err == nil || errors.Is(err, ErrDryRun) || !strings.Contains(err.Error(), "no-such-project") {
			t.Fatalf("err = %v, want project not found", err)
		}
		if strings.Contains(stdout, "dry_run") || strings.Contains(stdout, "Dry run:") {
			t.Errorf("stdout = %q, want no preview", stdout)
		}
		if len(writes) > 0 {
			t.Errorf("writes = %v, want none", writes)
		}
	})
}

func TestGeneratedDryRunStopsAtDoubleDash(t *testing.T) {
	// A literal --dry-run=false or --yes after -- is a positional value and
	// must not turn the preview into a delete.
	_, _, err, writes := runDryRunCommand(t, "prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111", "--yes", "--dry-run", "--", "--dry-run=false")
	if !errors.Is(err, ErrDryRun) {
		t.Fatalf("err = %v, want ErrDryRun", err)
	}
	if len(writes) > 0 {
		t.Errorf("writes = %v, want none", writes)
	}
	if rest, found := extractFlag([]string{"a", "--", "--yes"}, "--yes"); found || strings.Join(rest, " ") != "a -- --yes" {
		t.Errorf("extractFlag after -- = %q, %v; want the args untouched", rest, found)
	}
}

func TestGeneratedDryRunWithoutCredentials(t *testing.T) {
	notTerminal(t)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_PROFILE", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	oldKey, oldURL := flagAPIKey, flagAPIURL
	flagAPIKey, flagAPIURL = "", ""
	t.Cleanup(func() { flagAPIKey, flagAPIURL = oldKey, oldURL })

	root := NewRootCmd("test", "test")
	var out, errOut bytes.Buffer
	root.SetIn(strings.NewReader(""))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs([]string{"prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111", "--dry-run", "--format", "json"})
	var err error
	captureStdout(t, func() { err = root.Execute() })
	if !errors.Is(err, ErrDryRun) {
		t.Fatalf("err = %v, want ErrDryRun: a preview with nothing to look up needs no credentials\nstderr: %s", err, errOut.String())
	}
	if !strings.Contains(out.String(), "dry_run") {
		t.Errorf("stdout = %q, want the dry-run report", out.String())
	}
}

func TestGeneratedDryRunWithoutCredentialsStillChecksTheCommand(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		wantErr string
	}{
		{name: "unknown profile", args: []string{"prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111", "--profile", "no-such-profile"}, wantErr: "profile not found"},
		{name: "project from LANGSMITH_PROJECT needs a lookup", env: map[string]string{"LANGSMITH_PROJECT": "staging"}, args: []string{"projects", "insights", "delete", "--job-id", "11111111-1111-1111-1111-111111111111"}, wantErr: "not authenticated"},
		{name: "malformed --project-id", args: []string{"projects", "insights", "delete", "--project-id", "not-a-uuid", "--job-id", "11111111-1111-1111-1111-111111111111"}, wantErr: "not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			notTerminal(t)
			t.Setenv("LANGSMITH_API_KEY", "")
			t.Setenv("LANGSMITH_PROFILE", "")
			t.Setenv("LANGSMITH_PROJECT", "")
			t.Setenv("HOME", t.TempDir())
			t.Setenv("XDG_CONFIG_HOME", t.TempDir())
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			oldKey, oldURL, oldProfile := flagAPIKey, flagAPIURL, flagProfile
			flagAPIKey, flagAPIURL, flagProfile = "", "", ""
			t.Cleanup(func() { flagAPIKey, flagAPIURL, flagProfile = oldKey, oldURL, oldProfile })

			root := NewRootCmd("test", "test")
			var out, errOut bytes.Buffer
			root.SetIn(strings.NewReader(""))
			root.SetOut(&out)
			root.SetErr(&errOut)
			root.SetArgs(append(tt.args, "--dry-run", "--format", "json"))
			var err error
			captureStdout(t, func() { err = root.Execute() })
			if err == nil || errors.Is(err, ErrDryRun) || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("err = %v, want an error containing %q", err, tt.wantErr)
			}
			if strings.Contains(out.String(), "dry_run") {
				t.Errorf("stdout = %q, want no preview", out.String())
			}
		})
	}
}

func TestGeneratedDryRunNeverWrites(t *testing.T) {
	id := "11111111-1111-1111-1111-111111111111"
	tests := []struct {
		name string
		args []string
	}{
		{name: "help as the value of --transform", args: []string{"prompt-webhooks", "delete", "--webhook-id", id, "--dry-run", "--transform", "--help"}},
		{name: "--transform --help before the operation", args: []string{"prompt-webhooks", "--dry-run", "--transform", "--help", "delete", "--webhook-id", id}},
		{name: "-h as the value of --transform", args: []string{"prompt-webhooks", "delete", "--webhook-id", id, "--transform", "-h", "--dry-run=true"}},
		{name: "help as the value of --format", args: []string{"prompt-webhooks", "delete", "--dry-run", "--format", "--help", "--webhook-id", id}},
		{name: "help as the value of an operation flag", args: []string{"prompt-webhooks", "delete", "--dry-run", "--webhook-id", "--help"}},
		{name: "with --yes", args: []string{"prompt-webhooks", "delete", "--yes", "--webhook-id", id, "--transform", "--help", "--dry-run"}},
		{name: "--dry-run=true with --format json", args: []string{"prompt-webhooks", "delete", "--dry-run=true", "--webhook-id", id, "--format", "json", "--transform", "id"}},
		{name: "flags before the operation", args: []string{"prompt-webhooks", "--format", "json", "--dry-run", "delete", "--webhook-id", id}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, writes := runDryRunCommand(t, tt.args...)
			if len(writes) > 0 {
				t.Errorf("writes = %v, want none: --dry-run must never delete", writes)
			}
		})
	}
}

func TestGeneratedDeleteHelpAsFlagValueStillConfirms(t *testing.T) {
	// "--help" as the value of --transform is not a request for help, so the
	// delete still needs confirmation.
	_, _, err, writes := runDryRunCommand(t, "prompt-webhooks", "delete", "--webhook-id", "11111111-1111-1111-1111-111111111111", "--transform", "--help")
	if err == nil || !strings.Contains(err.Error(), "refusing to continue without confirmation") {
		t.Fatalf("err = %v, want the confirmation refusal", err)
	}
	if len(writes) > 0 {
		t.Errorf("writes = %v, want none", writes)
	}
}

func TestReadOnlyDefaultTransportRefusesWrites(t *testing.T) {
	var got []string
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) { got = append(got, r.Method) })
	restore := readOnlyDefaultTransport()
	defer restore()
	for _, method := range []string{http.MethodGet, http.MethodDelete, http.MethodPost, http.MethodPatch, http.MethodPut} {
		req, _ := http.NewRequest(method, ts.URL+"/x", strings.NewReader("{}"))
		resp, err := http.DefaultClient.Do(req)
		if method == http.MethodGet {
			if err != nil {
				t.Fatalf("GET: %v", err)
			}
			resp.Body.Close()
		} else if err == nil {
			resp.Body.Close()
			t.Errorf("%s was sent, want it refused", method)
		}
	}
	if strings.Join(got, ",") != http.MethodGet {
		t.Errorf("server saw %v, want only GET", got)
	}
}
