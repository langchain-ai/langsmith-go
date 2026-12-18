package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// threadMessagesServer X// used, recording the limit and cursor of every request.
func threadMessagesServer(t *testing.T, total int) (string, func() []messagesRequest) {
	t.Helper()
	var (
		mu   sync.Mutex
		seen []messagesRequest
	)
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/messages") {
			http.NotFound(w, r)
			return
		}
		q := r.URL.Query()
		mu.Lock()
		seen = append(seen, messagesRequest{limit: q.Get("limit"), cursor: q.Get("cursor"), traceID: q.Get("trace_id")})
		mu.Unlock()

		start := 0
		if c := q.Get("cursor"); c != "" {
			start, _ = strconv.Atoi(strings.TrimPrefix(c, "c"))
		}
		limit, _ := strconv.Atoi(q.Get("limit"))
		if limit <= 0 || limit > 100 {
			limit = min(max(limit, 10), 100)
		}
		end := min(start+limit, total)
		w.Header().Set("Content-Type", "text/event-stream")
		for i := start; i < end; i++ {
			fmt.Fprintf(w, "event: data\ndata: {\"turn\":%d}\n\n", i)
		}
		next := "null"
		if end < total {
			next = fmt.Sprintf("%q", fmt.Sprintf("c%d", end))
		}
		fmt.Fprintf(w, "event: metadata\ndata: {\"next_cursor\":%s,\"prev_cursor\":\"p%d\"}\n\n", next, start)
	})
	return ts.URL, func() []messagesRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]messagesRequest(nil), seen...)
	}
}

type messagesRequest struct{ limit, cursor, traceID string }

func TestThreadMessagesPagesPastTheServerCap(t *testing.T) {
	serverURL, requests := threadMessagesServer(t, 1000)

	out := captureStdout(t, func() {
		if _, err := executeCommand(t, "--api-key", "test-api-key", "--api-url", serverURL, "threads", "messages", "th-1", "--project-id", testProjectID,
			"--limit", "250", "--trace-id", "tr-1", "--format", "json"); err != nil {
			t.Fatalf("threads messages: %v", err)
		}
	})

	var got struct {
		Groups  []map[string]any `json:"groups"`
		Cursors struct{ Next, Prev string }
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
	if len(got.Groups) != 250 {
		t.Fatalf("got %d turns, want 250", len(got.Groups))
	}
	if got.Cursors.Next != "c250" || got.Cursors.Prev != "p0" {
		t.Errorf("cursors = %+v, want next c250 (to continue) and prev p0 (before the first page)", got.Cursors)
	}
	want := []messagesRequest{{"100", "", "tr-1"}, {"100", "c100", ""}, {"50", "c200", ""}}
	if fmt.Sprint(requests()) != fmt.Sprint(want) {
		t.Errorf("requests = %+v, want %+v", requests(), want)
	}
}

func TestThreadMessagesStopsAtTheEndOfTheThread(t *testing.T) {
	serverURL, requests := threadMessagesServer(t, 120)

	out := captureStdout(t, func() {
		if _, err := executeCommand(t, "--api-key", "test-api-key", "--api-url", serverURL, "threads", "messages", "th-1", "--project-id", testProjectID,
			"--limit", "500", "--format", "json"); err != nil {
			t.Fatalf("threads messages: %v", err)
		}
	})
	var got struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got.Groups) != 120 || len(requests()) != 2 {
		t.Errorf("got %d turns in %d requests, want 120 in 2", len(got.Groups), len(requests()))
	}
}

func TestOutputFileIsWrittenInEveryFormat(t *testing.T) {
	serverURL, _ := threadMessagesServer(t, 3)

	for name, formatArgs := range map[string][]string{
		// No --format: the default is pretty, which prints a table to stdout.
		"default":       nil,
		"format pretty": {"--format", "pretty"},
		"format json":   {"--format", "json"},
		"json":          {"--json"},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "messages.json")
			args := append([]string{"--api-key", "test-api-key", "--api-url", serverURL, "threads", "messages", "th-1", "--project-id", testProjectID,
				"--output", path}, formatArgs...)
			stdout := captureStdout(t, func() {
				if _, err := executeCommand(t, args...); err != nil {
					t.Fatalf("threads messages: %v", err)
				}
			})
			if strings.TrimSpace(stdout) != "" {
				t.Errorf("stdout = %q, want nothing: the result goes to the file", stdout)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read output file: %v", err)
			}
			var got struct {
				Groups []map[string]any `json:"groups"`
			}
			if err := json.Unmarshal(data, &got); err != nil || len(got.Groups) != 3 {
				t.Errorf("file = %s (err %v), want JSON with 3 groups", data, err)
			}
		})
	}
}

func TestIssueEventsClampsTheLimitAndSaysSo(t *testing.T) {
	var gotLimit string
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotLimit = r.URL.Query().Get("limit")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("[]"))
	})

	var combined string
	captureStdout(t, func() {
		var err error
		combined, err = executeCommand(t, "--api-key", "test-api-key", "--api-url", ts.URL, "projects", "issues", "events", "--project-id", testProjectID,
			"--limit", "900", "--format", "json")
		if err != nil {
			t.Fatalf("issues events: %v", err)
		}
	})
	if gotLimit != "500" {
		t.Errorf("limit sent = %q, want 500", gotLimit)
	}
	if !strings.Contains(combined, `"notice":"limit_clamped"`) {
		t.Errorf("stderr = %q, want a limit_clamped notice", combined)
	}
}

func TestThreadMessagesFromACursorFetchesOnePage(t *testing.T) {
	serverURL, requests := threadMessagesServer(t, 1000)

	var combined string
	out := captureStdout(t, func() {
		var err error
		combined, err = executeCommand(t, "--api-key", "test-api-key", "--api-url", serverURL,
			"threads", "messages", "th-1", "--project-id", testProjectID,
			"--cursor", "c300", "--limit", "250", "--format", "json")
		if err != nil {
			t.Fatalf("threads messages: %v", err)
		}
	})
	var got struct {
		Groups []map[string]any `json:"groups"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	want := []messagesRequest{{"100", "c300", ""}}
	if len(got.Groups) != 100 || fmt.Sprint(requests()) != fmt.Sprint(want) {
		t.Errorf("got %d turns from %+v, want 100 from %+v", len(got.Groups), requests(), want)
	}
	if !strings.Contains(combined, `"notice":"limit_clamped"`) {
		t.Errorf("stderr = %q, want a limit_clamped notice", combined)
	}
}

func TestThreadMessagesFailsWhenALaterPageIsRejected(t *testing.T) {
	t.Setenv(exitcode.EnvVar, "detailed")
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("cursor") != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"detail":"page too large"}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, "event: data\ndata: {\"turn\":0}\n\nevent: metadata\ndata: {\"next_cursor\":\"c1\"}\n\n")
	})

	var code int
	stdout := captureStdout(t, func() {
		code = runExpectingExit(t, "--api-key", "test-api-key", "--api-url", ts.URL,
			"threads", "messages", "th-1", "--project-id", testProjectID, "--limit", "250", "--format", "json")
	})
	if code != exitcode.Input {
		t.Errorf("exit code = %d, want %d (input)", code, exitcode.Input)
	}
	if strings.TrimSpace(stdout) != "" {
		t.Errorf("stdout = %q, want nothing: a partial result is not written", stdout)
	}
}
