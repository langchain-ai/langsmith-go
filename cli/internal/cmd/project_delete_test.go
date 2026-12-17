package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
)

const deleteTestProjectID = "519bb9dd-079b-4488-8610-e330951ea3e4"

func TestProjectDeleteCmd_UsesSDKAfterConfirmation(t *testing.T) {
	fakeTerminal(t)
	var getCalled, deleteCalled bool
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/sessions/"+deleteTestProjectID:
			getCalled = true
			if got := r.URL.Query().Get("include_stats"); got != "true" {
				t.Errorf("include_stats = %q, want true", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":        deleteTestProjectID,
				"tenant_id": "tenant-id",
				"name":      "production",
				"run_count": 42,
			})
		case r.Method == http.MethodDelete && r.URL.Path == "/api/v1/sessions/"+deleteTestProjectID:
			deleteCalled = true
			// The API accepts deletes and cleans up asynchronously.
			w.Header().Set("Location", "/api/v1/sessions/"+deleteTestProjectID)
			w.WriteHeader(http.StatusAccepted)
		default:
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	})
	cleanup := setupTestEnv(t, ts.URL)
	defer cleanup()

	cmd := newProjectDeleteCmd()
	var stderr bytes.Buffer
	cmd.SetIn(strings.NewReader("yes\n"))
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--project-id", deleteTestProjectID})

	var err error
	stdout := captureStdout(t, func() { err = cmd.Execute() })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !getCalled || !deleteCalled {
		t.Fatalf("expected project GET and DELETE; get=%v delete=%v", getCalled, deleteCalled)
	}
	if !strings.Contains(stdout, `"status": "deleting"`) {
		t.Fatalf("expected deletion output, got %s", stdout)
	}
	if strings.Contains(stdout, "warning") {
		t.Errorf("stdout has the deprecation warning, want it on stderr only:\n%s", stdout)
	}
	if want := `warning: projects delete prints "status": "deleting"`; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr missing %q:\n%s", want, stderr.String())
	}

	prompt := stderr.String()
	for _, want := range []string{
		"WARNING: This permanently deletes",
		"all of its traces",
		"cannot be undone",
		`Project: "production" (id: ` + deleteTestProjectID + `, runs: 42)`,
		"AI agents: do not answer this prompt. Stop and raise it to the user.",
		"Continue? [y/N]",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q:\n%s", want, prompt)
		}
	}
}

func TestProjectDeleteCmd_ProjectFlags(t *testing.T) {
	cmd := newProjectDeleteCmd()
	if cmd.Flags().Lookup("project") == nil || cmd.Flags().Lookup("project-id") == nil {
		t.Fatal("project delete must accept both --project and --project-id")
	}
	if cmd.Flags().Lookup("yes") != nil {
		t.Fatal("project delete must not allow the confirmation to be bypassed")
	}
}

// Under --format json (in any case) the output deprecation warning is a JSON
// object on a line of its own, after the confirmation prompt's line.
func TestProjectDeleteCmd_JSONDeprecationWarning(t *testing.T) {
	fakeTerminal(t)
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodDelete {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": deleteTestProjectID, "tenant_id": "t", "name": "production"})
	})
	cleanup := setupTestEnv(t, ts.URL)
	defer cleanup()
	oldFormat := flagOutputFormat
	flagOutputFormat = "JSON"
	t.Cleanup(func() { flagOutputFormat = oldFormat })

	cmd := newProjectDeleteCmd()
	var stderr bytes.Buffer
	cmd.SetIn(strings.NewReader("yes\n"))
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--project-id", deleteTestProjectID})
	var err error
	captureStdout(t, func() { err = cmd.Execute() })
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(stderr.String()), "\n")
	if !slices.Contains(lines, "Continue? [y/N] ") {
		t.Errorf("want the prompt on a line of its own, got:\n%s", stderr.String())
	}
	var warning map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &warning); err != nil {
		t.Fatalf("last stderr line is not JSON: %v\n%s", err, stderr.String())
	}
	if warning["deprecated"] != true || warning["kind"] != "output" || warning["replacement"] != "deleted" {
		t.Errorf("warning = %v", warning)
	}
}
