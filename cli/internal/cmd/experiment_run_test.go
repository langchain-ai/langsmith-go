package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
)

const (
	runTestDatasetID = "019a0000-0000-7000-8000-0000000000d1"
	runTestSessionID = "019a0000-0000-7000-8000-0000000000e1"
	runTestTenantID  = "019a0000-0000-7000-8000-0000000000f1"
	runTestRuleID    = "019a0000-0000-7000-8000-0000000000a1"
)

// TestExperimentRunHelperProcess is the user command in the experiments run
// tests, not a real test. It echoes {"answer": <question>}, fails for the
// question "fail", prints non-JSON for "garbage", prints an integer beyond
// float64 precision for "big", and runs until killed for "slow".
func TestExperimentRunHelperProcess(t *testing.T) {
	if os.Getenv("EXPERIMENT_RUN_HELPER") != "1" {
		return
	}
	var inputs map[string]any
	if err := json.NewDecoder(os.Stdin).Decode(&inputs); err != nil {
		fmt.Fprintln(os.Stderr, "bad stdin:", err)
		os.Exit(2)
	}
	if os.Getenv("LANGSMITH_EXAMPLE_ID") == "" || os.Getenv("LANGSMITH_RUN_ID") == "" {
		fmt.Fprintln(os.Stderr, "missing example or run ID")
		os.Exit(2)
	}
	switch inputs["question"] {
	case "fail":
		fmt.Fprintln(os.Stderr, "boom")
		os.Exit(1)
	case "garbage":
		fmt.Println("not json")
	case "big":
		fmt.Println(`{"account_id":9007199254740993}`)
	case "slow":
		time.Sleep(time.Minute)
	default:
		_ = json.NewEncoder(os.Stdout).Encode(map[string]any{"answer": inputs["question"]})
	}
	os.Exit(0)
}

type experimentRunServer struct {
	mu      sync.Mutex
	session map[string]any
	runs    []map[string]any
	endTime string
	// onRun, if set, is called after each run is recorded.
	onRun func()
	// stallRuns holds run uploads open until the client gives up.
	stallRuns bool
}

func newExperimentRunServer(t *testing.T, questions ...string) (*experimentRunServer, string) {
	t.Helper()
	s := &experimentRunServer{}
	srv := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/datasets/"+runTestDatasetID:
			_, _ = io.WriteString(w, `{"id":"`+runTestDatasetID+`","name":"qa","tenant_id":"`+runTestTenantID+`","created_at":"2026-11-01T00:00:00Z"}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/examples":
			if got := r.URL.Query().Get("dataset"); got != runTestDatasetID {
				t.Errorf("examples listed for dataset %q", got)
			}
			if r.URL.Query().Get("offset") != "" && r.URL.Query().Get("offset") != "0" {
				_, _ = io.WriteString(w, `[]`)
				return
			}
			var items []string
			for i, q := range questions {
				items = append(items, fmt.Sprintf(`{"id":"019a0000-0000-7000-8000-00000000000%d","dataset_id":"%s","name":"e%d","inputs":{"question":%q},"created_at":"2026-11-01T00:00:00Z","modified_at":"2026-11-0%dT00:00:00Z"}`, i, runTestDatasetID, i, q, i+1))
			}
			_, _ = io.WriteString(w, "["+strings.Join(items, ",")+"]")
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/runs/rules":
			_, _ = io.WriteString(w, `{"items":[{"id":"`+runTestRuleID+`","display_name":"correctness","dataset_id":"`+runTestDatasetID+`","evaluator_id":"019a0000-0000-7000-8000-0000000000b1"}]}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v2/sessions":
			body := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			s.mu.Lock()
			s.session = body
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"id":"`+runTestSessionID+`","tenant_id":"`+runTestTenantID+`","name":"`+body["name"].(string)+`","type":"EXPERIMENT","start_time":"2026-11-17T00:00:00Z","reference_dataset_id":"`+runTestDatasetID+`"}`)
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/runs":
			body := map[string]any{}
			dec := json.NewDecoder(r.Body)
			dec.UseNumber()
			_ = dec.Decode(&body)
			s.mu.Lock()
			s.runs = append(s.runs, body)
			onRun, stall := s.onRun, s.stallRuns
			s.mu.Unlock()
			if stall {
				<-r.Context().Done()
				return
			}
			if onRun != nil {
				onRun()
			}
			if inputs, _ := body["inputs"].(map[string]any); inputs["question"] == "unrecordable" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				_, _ = io.WriteString(w, `{"detail":"rejected"}`)
				return
			}
			w.WriteHeader(http.StatusAccepted)
			_, _ = io.WriteString(w, `{}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/api/v2/sessions/"+runTestSessionID:
			body := map[string]any{}
			_ = json.NewDecoder(r.Body).Decode(&body)
			s.mu.Lock()
			s.endTime, _ = body["end_time"].(string)
			s.mu.Unlock()
			_, _ = io.WriteString(w, `{"id":"`+runTestSessionID+`","tenant_id":"`+runTestTenantID+`","name":"x"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.String())
			w.WriteHeader(http.StatusNotFound)
		}
	})
	return s, srv.URL
}

func runExperimentCommand(t *testing.T, serverURL string, extra ...string) (map[string]any, error) {
	t.Helper()
	t.Setenv("EXPERIMENT_RUN_HELPER", "1")
	return runExperimentWith(t, serverURL, []string{os.Args[0], "-test.run=^TestExperimentRunHelperProcess$"}, extra...)
}

// runExperimentWith runs 'experiments run' with command as the user command.
func runExperimentWith(t *testing.T, serverURL string, command []string, extra ...string) (map[string]any, error) {
	t.Helper()
	return runExperimentWithContext(t, context.Background(), serverURL, command, extra...)
}

// runExperimentWithContext returns the printed result, if any, alongside the
// command's error.
func runExperimentWithContext(t *testing.T, ctx context.Context, serverURL string, command []string, extra ...string) (map[string]any, error) {
	t.Helper()
	args := append([]string{"--api-url", serverURL, "--api-key", "test", "--format", "json",
		"experiments", "run", "--dataset", runTestDatasetID}, extra...)
	args = append(append(args, "--"), command...)
	var runErr error
	out := captureStdout(t, func() {
		_, runErr = executeCommandContext(t, ctx, args...)
	})
	if runErr != nil && strings.TrimSpace(out) == "" {
		return nil, runErr
	}
	var result map[string]any
	if err := json.Unmarshal([]byte(out), &result); err != nil {
		t.Fatalf("output is not a JSON object: %v\n%s", err, out)
	}
	return result, runErr
}

func TestExperimentRun_RecordsOneRunPerExample(t *testing.T) {
	s, url := newExperimentRunServer(t, "hi", "fail", "garbage")
	result, err := runExperimentCommand(t, url, "--name", "baseline", "--metadata", "model=m1", "--evaluator", "correctness")
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if result["id"] != runTestSessionID || result["name"] != "baseline" || result["example_count"] != 3.0 || result["error_count"] != 2.0 {
		t.Errorf("result = %v", result)
	}
	wantURL := "/o/" + runTestTenantID + "/datasets/" + runTestDatasetID + "/compare?selectedSessions=" + runTestSessionID
	if u, _ := result["url"].(string); !strings.HasSuffix(u, wantURL) {
		t.Errorf("url = %q, want suffix %q", u, wantURL)
	}

	if s.session["type"] != "EXPERIMENT" || s.session["reference_dataset_id"] != runTestDatasetID || s.session["name"] != "baseline" || s.session["num_examples"] != 3.0 {
		t.Errorf("session request = %v", s.session)
	}
	extra, _ := s.session["extra"].(map[string]any)
	meta, _ := extra["metadata"].(map[string]any)
	if meta["model"] != "m1" || meta["__ls_runner"] != experimentRunner || meta["dataset_version"] != "2026-11-03T00:00:00Z" {
		t.Errorf("session metadata = %v", meta)
	}
	info, _ := extra["evaluator_info"].(map[string]any)
	if rules, _ := info["selected_rules"].([]any); len(rules) != 1 || rules[0] != runTestRuleID {
		t.Errorf("selected_rules = %v, want [%s]", info["selected_rules"], runTestRuleID)
	}

	if s.endTime == "" {
		t.Error("experiment end_time was never set")
	}
	if len(s.runs) != 3 {
		t.Fatalf("recorded %d runs, want 3", len(s.runs))
	}
	byQuestion := map[string]map[string]any{}
	for _, run := range s.runs {
		if run["session_id"] != runTestSessionID || run["reference_example_id"] == "" || run["trace_id"] != run["id"] {
			t.Errorf("run not tied to the experiment and example: %v", run)
		}
		if d, _ := run["dotted_order"].(string); !strings.HasSuffix(d, "Z"+run["id"].(string)) {
			t.Errorf("dotted_order = %q", d)
		}
		inputs, _ := run["inputs"].(map[string]any)
		byQuestion[inputs["question"].(string)] = run
	}
	if out, _ := byQuestion["hi"]["outputs"].(map[string]any); out["answer"] != "hi" || byQuestion["hi"]["error"] != nil {
		t.Errorf("successful run = %v", byQuestion["hi"])
	}
	if e, _ := byQuestion["fail"]["error"].(string); !strings.Contains(e, "boom") {
		t.Errorf("failed run error = %q, want the command's stderr", e)
	}
	if e, _ := byQuestion["garbage"]["error"].(string); !strings.Contains(e, "not JSON") {
		t.Errorf("non-JSON run error = %q", e)
	}
}

func TestExperimentRun_KeepsLargeIntegersExact(t *testing.T) {
	s, url := newExperimentRunServer(t, "big")
	if _, err := runExperimentCommand(t, url); err != nil {
		t.Fatalf("run: %v", err)
	}
	if len(s.runs) != 1 {
		t.Fatalf("recorded %d runs, want 1", len(s.runs))
	}
	out, _ := s.runs[0]["outputs"].(map[string]any)
	if got := fmt.Sprint(out["account_id"]); got != "9007199254740993" {
		t.Errorf("account_id = %s, want 9007199254740993", got)
	}
}

func TestExperimentRun_RecordFailureStillClosesAndPrintsExperiment(t *testing.T) {
	s, url := newExperimentRunServer(t, "hi", "unrecordable")
	result, err := runExperimentCommand(t, url)
	if err == nil || !strings.Contains(err.Error(), "recording runs in experiment "+runTestSessionID) {
		t.Fatalf("err = %v, want a recording error naming the experiment", err)
	}
	if result["id"] != runTestSessionID || result["example_count"] != 2.0 {
		t.Errorf("result = %v, want the experiment printed", result)
	}
	if s.endTime == "" {
		t.Error("experiment end_time was never set")
	}
}

func TestExperimentRun_InterruptStopsStartingExamples(t *testing.T) {
	// "slow" is still running when "a" is recorded and the run is interrupted.
	s, url := newExperimentRunServer(t, "a", "slow", "c", "d")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.onRun = cancel
	t.Setenv("EXPERIMENT_RUN_HELPER", "1")
	result, err := runExperimentWithContext(t, ctx, url,
		[]string{os.Args[0], "-test.run=^TestExperimentRunHelperProcess$"}, "--concurrency", "2")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	var reported ReportedError
	if !errors.As(err, &reported) {
		t.Errorf("err = %v, want a ReportedError so stdout holds only the JSON result", err)
	}
	if len(s.runs) != 1 {
		t.Errorf("recorded %d runs, want 1: the killed example and unstarted ones should not be recorded", len(s.runs))
	}
	if result["id"] != runTestSessionID || result["skipped_count"] != 3.0 || result["error_count"] != 0.0 {
		t.Errorf("result = %v", result)
	}
	if s.endTime == "" {
		t.Error("experiment end_time was never set")
	}
}

func TestExperimentRun_StalledUploadTimesOut(t *testing.T) {
	s, url := newExperimentRunServer(t, "a")
	s.stallRuns = true
	old := finishRequestTimeout
	finishRequestTimeout = 200 * time.Millisecond
	t.Cleanup(func() { finishRequestTimeout = old })
	result, err := runExperimentCommand(t, url)
	if err == nil || !strings.Contains(err.Error(), "recording runs in experiment "+runTestSessionID) {
		t.Fatalf("err = %v, want a recording error naming the experiment", err)
	}
	if result["id"] != runTestSessionID {
		t.Errorf("result = %v, want the experiment printed", result)
	}
	if s.endTime == "" {
		t.Error("experiment end_time was never set")
	}
}

func TestExperimentRun_UnknownEvaluator(t *testing.T) {
	s, url := newExperimentRunServer(t, "hi")
	_, err := runExperimentCommand(t, url, "--evaluator", "missing")
	if err == nil || !strings.Contains(err.Error(), `no evaluator rule named "missing"`) {
		t.Fatalf("err = %v, want an unknown-evaluator error", err)
	}
	if s.session != nil {
		t.Error("created an experiment for an unknown evaluator")
	}
}

func TestExperimentRun_RequiresCommand(t *testing.T) {
	_, err := executeCommand(t, "--api-key", "test", "experiments", "run", "--dataset", "qa")
	if err == nil || !strings.Contains(err.Error(), "after --") {
		t.Fatalf("err = %v, want a missing-command error", err)
	}
}

func TestPercentile(t *testing.T) {
	values := []float64{4, 1, 3, 2}
	if got := percentile(values, 0.5); got != 2 {
		t.Errorf("p50 = %v, want 2", got)
	}
	if got := percentile(values, 0.99); got != 4 {
		t.Errorf("p99 = %v, want 4", got)
	}
	var many []float64
	for i := 1; i <= 51; i++ {
		many = append(many, float64(i))
	}
	if got := percentile(many, 0.99); got != 51 {
		t.Errorf("p99 of 1..51 = %v, want 51", got)
	}
	if got := percentile(nil, 0.5); got != 0 {
		t.Errorf("p50 of nothing = %v, want 0", got)
	}
}

func TestRunExampleCommand_InterruptBeforeStartIsCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	t.Setenv("EXPERIMENT_RUN_HELPER", "1")
	res := runExampleCommand(ctx, []string{os.Args[0], "-test.run=^TestExperimentRunHelperProcess$"},
		langsmith.Example{ID: "ex", Inputs: map[string]any{"question": "a"}}, 0)
	if !res.canceled || res.errorText != "" {
		t.Errorf("canceled = %v, errorText = %q; an example interrupted before it started should be canceled, not failed", res.canceled, res.errorText)
	}
}
