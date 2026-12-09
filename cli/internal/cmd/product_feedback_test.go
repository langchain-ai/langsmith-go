package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/cache"
	"github.com/spf13/cobra"
)

func TestProductFeedbackCommandMetadata(t *testing.T) {
	cmd := newProductFeedbackCmd("1.2.3")
	if cmd.Use != "report <note>" {
		t.Fatalf("Use = %q", cmd.Use)
	}
	if got := cmd.Flags().Lookup("category").DefValue; got != "usability" {
		t.Fatalf("default category = %q", got)
	}
	if !strings.Contains(cmd.Long, "does not collect command") || !strings.Contains(cmd.Long, "Authentication, routing, idempotency") {
		t.Fatalf("privacy disclosure missing from help: %q", cmd.Long)
	}
}

// feedback is the run feedback API resource, not the old alias of report.
func TestFeedbackIsTheRunFeedbackResource(t *testing.T) {
	root := NewRootCmd("1.2.3", "1.2.3")
	c, _, err := root.Find([]string{"feedback"})
	if err != nil || c.Name() != "feedback" {
		t.Fatalf("find feedback = %v, %v", c, err)
	}
	if c.Deprecated != "" || !c.IsAvailableCommand() {
		t.Errorf("feedback should be a visible command, deprecated=%q", c.Deprecated)
	}
	if strings.Contains(c.Short, "LangSmith CLI") {
		t.Errorf("feedback help still describes product feedback: %q", c.Short)
	}
}

func TestProductFeedbackValidation(t *testing.T) {
	cmd := newProductFeedbackCmd("1.2.3")
	cmd.SetArgs([]string{"  "})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("empty note error = %v", err)
	}

	cmd = newProductFeedbackCmd("1.2.3")
	cmd.SetArgs([]string{"--category", "invalid", "note"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "invalid category") {
		t.Fatalf("invalid category error = %v", err)
	}

	cmd = newProductFeedbackCmd("1.2.3")
	cmd.SetArgs([]string{strings.Repeat("a", 4001)})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "at most 4000 characters") {
		t.Fatalf("long note error = %v", err)
	}
}

func TestProductFeedbackSubmission(t *testing.T) {
	var received map[string]any
	var idempotencyKey string
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/platform/product-feedbacks" {
			http.NotFound(w, r)
			return
		}
		idempotencyKey = r.Header.Get("Idempotency-Key")
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"feedback-id","created_at":"2026-04-16T12:00:00Z"}`))
	})
	cleanup := setupTestEnv(t, server.URL)
	defer cleanup()

	cmd := newProductFeedbackCmd("1.2.3")
	var output bytes.Buffer
	cmd.SetOut(&output)
	cmd.SetArgs([]string{"--category", "bug", "  broken output  "})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if idempotencyKey == "" {
		t.Fatal("Idempotency-Key header missing")
	}
	if received["category"] != "BUG" || received["message"] != "broken output" || received["source"] != "LANGSMITH_CLI" {
		t.Fatalf("request = %#v", received)
	}
	if len(received) != 4 {
		t.Fatalf("unexpected feedback payload fields: %#v", received)
	}
	client, ok := received["client"].(map[string]any)
	if !ok || client["version"] != "1.2.3" || client["os"] == "" || client["architecture"] == "" {
		t.Fatalf("client metadata = %#v", received["client"])
	}
	if !strings.Contains(output.String(), "feedback-id") {
		t.Fatalf("output = %q", output.String())
	}
}

func TestProductFeedbackRateLimit(t *testing.T) {
	calls := 0
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "3600")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"detail":"rate limit exceeded"}`))
	})
	cleanup := setupTestEnv(t, server.URL)
	defer cleanup()

	cmd := newProductFeedbackCmd("1.2.3")
	cmd.SetArgs([]string{"note"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "retry after 3600") {
		t.Fatalf("rate limit error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("requests = %d, want 1", calls)
	}
}

func TestProductFeedbackUnavailable(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	})
	cleanup := setupTestEnv(t, server.URL)
	defer cleanup()

	cmd := newProductFeedbackCmd("1.2.3")
	cmd.SetArgs([]string{"note"})
	err := cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "unavailable on this LangSmith deployment") {
		t.Fatalf("unavailable error = %v", err)
	}
}

// enableFeedbackHint turns the hint on with an empty cache directory.
func enableFeedbackHint(t *testing.T) {
	t.Helper()
	// The home directory is USERPROFILE on Windows.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	feedbackHintEnabled = true
	t.Cleanup(func() { feedbackHintEnabled = false })
}

func TestFeedbackHintAfterFailedCommand(t *testing.T) {
	server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"detail":"page size too large"}`))
	})
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "API error", args: []string{"--api-url", server.URL, "--api-key", "test-key", "projects", "list"}, want: "Tip: report CLI friction"},
		{name: "API error as JSON", args: []string{"--api-url", server.URL, "--api-key", "test-key", "--format", "json", "projects", "list"}, want: `"notice":"feedback"`},
		{name: "unknown flag", args: []string{"projects", "list", "--bogus"}, want: "Tip: report CLI friction"},
		{name: "unknown command", args: []string{"projectz"}, want: "Tip: report CLI friction"},
		{name: "bad --jq", args: []string{"projects", "list", "--jq", "["}, want: `"notice":"feedback"`},
		{name: "generated API error", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: "Tip: report CLI friction"},
		{name: "generated API error as JSON", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--json", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: `"notice":"feedback"`},
		{name: "generated API error as JSONL", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--format=jsonl", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: `"notice":"feedback"`},
		{name: "generated API error as uppercase JSON", args: []string{"--api-url", server.URL, "--api-key", "test-key", "datasets", "update", "--format", "JSON", "--dataset-id", "11111111-1111-1111-1111-111111111111", "--name", "x"}, want: `"notice":"feedback"`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			enableFeedbackHint(t)
			if stderr := runFailingCommand(t, test.args...); !strings.Contains(stderr, test.want) {
				t.Fatalf("stderr = %q, want it to contain %q", stderr, test.want)
			}
		})
	}

	// `langsmith report` with no note fails argument validation before it
	// runs; the hint must not suggest `langsmith report` there or use up the
	// day's hint.
	t.Run("report without a note", func(t *testing.T) {
		enableFeedbackHint(t)
		if stderr := runFailingCommand(t, "report"); strings.Contains(stderr, "report CLI friction") {
			t.Fatalf("report stderr = %q, want no hint", stderr)
		}
		if stderr := runFailingCommand(t, "projectz"); !strings.Contains(stderr, "Tip: report CLI friction") {
			t.Fatalf("next failure stderr = %q, want the hint", stderr)
		}
	})

	// Without a home directory the cache would be in the shared temp dir, so
	// no hint is shown and no marker is written.
	t.Run("no home directory", func(t *testing.T) {
		enableFeedbackHint(t)
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")
		if stderr := runFailingCommand(t, "projectz"); strings.Contains(stderr, "report CLI friction") {
			t.Fatalf("stderr = %q, want no hint", stderr)
		}
	})
}

// runFailingCommand runs `langsmith <args>` in-process the way Main does and
// returns its stderr.
func runFailingCommand(t *testing.T, args ...string) string {
	t.Helper()
	prev, prevGenerated, oldKey, oldURL, oldFormat := exitProcess, exitGenerated, flagAPIKey, flagAPIURL, flagOutputFormat
	exitProcess = func(code int) { panic(exitCalled{code}) }
	exitGenerated = func(int) {}
	t.Cleanup(func() {
		exitProcess, exitGenerated, flagAPIKey, flagAPIURL, flagOutputFormat = prev, prevGenerated, oldKey, oldURL, oldFormat
	})

	var stderr bytes.Buffer
	func() {
		defer func() {
			if r := recover(); r != nil {
				if _, ok := r.(exitCalled); !ok {
					panic(r)
				}
			}
		}()
		root := NewRootCmd("test", "test")
		root.SetOut(&bytes.Buffer{})
		root.SetErr(&stderr)
		root.SetArgs(args)
		captureStdout(t, func() {
			if c, err := root.ExecuteC(); err != nil {
				NoteFailedCommand(c)
			}
		})
	}()
	return stderr.String()
}

func TestFeedbackHint(t *testing.T) {
	enableFeedbackHint(t)
	oldFormat := flagOutputFormat
	t.Cleanup(func() { flagOutputFormat = oldFormat })
	root := &cobra.Command{Use: "langsmith"}
	report := &cobra.Command{Use: "report"}
	auth := &cobra.Command{Use: "auth"}
	login := &cobra.Command{Use: "login"}
	project := &cobra.Command{Use: "project"}
	root.AddCommand(report, auth, project)
	auth.AddCommand(login)

	var output bytes.Buffer
	for _, test := range []struct {
		name string
		cmd  *cobra.Command
	}{
		{name: "report", cmd: report},
		{name: "auth", cmd: auth},
		{name: "auth login", cmd: login},
	} {
		t.Run(test.name, func(t *testing.T) {
			output.Reset()
			test.cmd.SetErr(&output)
			showFeedbackHint(test.cmd)
			if output.Len() != 0 {
				t.Fatalf("hint = %q", output.String())
			}
		})
	}

	// Under JSON output the hint is a JSON notice agents can parse.
	flagOutputFormat = "json"
	project.SetErr(&output)
	showFeedbackHint(project)
	var notice map[string]string
	if err := json.Unmarshal(output.Bytes(), &notice); err != nil || notice["notice"] != "feedback" || !strings.Contains(notice["message"], "langsmith report") {
		t.Fatalf("JSON hint = %q (%v)", output.String(), err)
	}
	if err := os.Remove(filepath.Join(cache.DefaultDir(), "feedback-hint")); err != nil {
		t.Fatal(err)
	}

	output.Reset()
	flagOutputFormat = "pretty"
	showFeedbackHint(project)
	showFeedbackHint(project)
	if got := strings.Count(output.String(), "langsmith report"); got != 1 {
		t.Fatalf("feedback hints = %d, output = %q", got, output.String())
	}

	for _, age := range []time.Duration{23 * time.Hour, 25 * time.Hour} {
		output.Reset()
		modified := time.Now().Add(-age)
		if err := os.Chtimes(filepath.Join(cache.DefaultDir(), "feedback-hint"), modified, modified); err != nil {
			t.Fatal(err)
		}
		showFeedbackHint(project)
		if got, want := strings.Contains(output.String(), "langsmith report"), age > 24*time.Hour; got != want {
			t.Fatalf("hint after %s = %t, want %t", age, got, want)
		}
	}
}

func TestWriteProductFeedbackResult(t *testing.T) {
	response := &langsmith.ProductFeedbackNewResponse{
		ID:        "feedback-id",
		CreatedAt: time.Date(2026, 4, 16, 12, 0, 0, 0, time.UTC),
	}

	var pretty bytes.Buffer
	if err := writeProductFeedbackResult(&pretty, "pretty", response); err != nil {
		t.Fatal(err)
	}
	if got := pretty.String(); !strings.Contains(got, "feedback-id") || !strings.Contains(got, "2026-04-16T12:00:00Z") {
		t.Fatalf("pretty output = %q", got)
	}

	var jsonOutput bytes.Buffer
	if err := writeProductFeedbackResult(&jsonOutput, "json", response); err != nil {
		t.Fatal(err)
	}
	if got := jsonOutput.String(); !strings.Contains(got, `"id":"feedback-id"`) || !strings.Contains(got, `"created_at":"2026-04-16T12:00:00Z"`) {
		t.Fatalf("JSON output = %q", got)
	}
}
