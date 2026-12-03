//go:build !windows

package cmd

import (
	"encoding/json"

	"github.com/google/uuid"
	"strings"
	"testing"
	"time"
)

var replayNow = time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)

// replayScript stands in for the user's app: inputs mentioning "boom" still
// hit the rate limit ("nodeboom" as an uncaught Node.js exception, "loudboom"
// after 70 KiB of logs), "other" fails with a new error, "slow" hangs, and
// anything else succeeds and echoes the trace being replayed.
const replayScript = `in=$(cat)
case "$in" in
  *nodeprops*) printf '/app/index.js:3\n  throw err;\n  ^\n\nTypeError: bad input\n    at main (/app/index.js:3:9)\n    at node:internal/main:1:1 {\n  code: '"'"'ERR_BAD_INPUT'"'"'\n}\n\nNode.js v22.1.0\n' >&2; exit 1 ;;
  *nodenested*) printf 'TypeError: bad input\n    at main (/app/index.js:3:9) {\n  response: {\n    status: 500,\n    headers: { '"'"'content-type'"'"': '"'"'application/json'"'"' },\n    data: '"'"'{"error": "x}"}'"'"'\n  },\n  code: '"'"'ERR_BAD_INPUT'"'"'\n}\n\nNode.js v22.1.0\n' >&2; exit 1 ;;
  *jsonerr*) printf '{\n  "error": "quota"\n}\n' >&2; exit 1 ;;
  *nodeboom*) printf '/app/index.js:3\n  throw err;\n  ^\n\nRateLimitError: quota exceeded\n    at main (/app/index.js:3:9)\n\nNode.js v22.1.0\n' >&2; exit 1 ;;
  *handled*) echo "openai.RateLimitError: retrying" >&2; echo "permission denied: /data/out.json" >&2; exit 1 ;;
  *envcheck*) echo "{\"tracing\": \"$LANGSMITH_TRACING\", \"project\": \"$LANGSMITH_PROJECT\"}"; exit 0 ;;
  *loudboom*) head -c 72000 /dev/zero | tr '\0' 'x' >&2; echo >&2; echo "openai.RateLimitError: Error code: 429" >&2; exit 1 ;;
  *boom*) echo "openai.RateLimitError: Error code: 429" >&2; exit 1 ;;
  *other*) echo "Traceback (most recent call last):" >&2; echo "ValueError: bad input" >&2; exit 1 ;;
  *slow*) sleep 5 ;;
esac
echo "{\"ok\": true, \"trace\": \"$LANGSMITH_REPLAY_TRACE_ID\", \"replay\": \"$LANGSMITH_REPLAY\"}"`

const (
	replayT1 = "01a1f6b3-0000-7000-8000-000000000001"
	replayT2 = "01a1f6b3-0000-7000-8000-000000000002"
	replayT3 = "01a1f6b3-0000-7000-8000-000000000003"
	replayT4 = "01a1f6b3-0000-7000-8000-000000000004"
)

func rootRun(id, input, err string) map[string]any {
	r := map[string]any{"id": id, "trace_id": id, "name": "agent", "error": err}
	if input != "" {
		r["inputs"] = map[string]any{"question": input}
	}
	return r
}

// newReplayFake has ChatOpenAI rate limited in three traces (finding 1) and
// a search tool failing in one (finding 2) during the window.
func newReplayFake(t *testing.T) *fakeWorkflowAPI {
	t.Helper()
	at := replayNow.Add(-time.Hour)
	return &fakeWorkflowAPI{
		t:     t,
		split: replayNow.Add(-48 * time.Hour),
		failsAfter: []map[string]any{
			failedRun("r1", replayT1, "ChatOpenAI", "llm", rateLimitErr, at),
			failedRun("r2", replayT2, "ChatOpenAI", "llm", rateLimitErr, at),
			failedRun("r3", replayT3, "ChatOpenAI", "llm", rateLimitErr, at),
			failedRun("r4", replayT4, "search", "tool", "ToolException('index offline')", at),
		},
		roots: map[string]map[string]any{
			replayT1: rootRun(replayT1, "fixed now", rateLimitErr),
			replayT2: rootRun(replayT2, "boom", rateLimitErr),
			replayT3: rootRun(replayT3, "", rateLimitErr),
			replayT4: rootRun(replayT4, "other", "ToolException('index offline')"),
		},
	}
}

func replayTestOpts(command ...string) replayOptions {
	return replayOptions{projectID: workflowProjectID, sample: 200, findings: 3, samples: 3,
		timeout: 10 * time.Second, concurrency: 2, command: command}
}

func runReplayTest(t *testing.T, o replayOptions) *replayReport {
	t.Helper()
	r, err := runReplay(t.Context(), MustGetClient(), o, replayNow)
	if err != nil {
		t.Fatalf("runReplay: %v", err)
	}
	return r
}

func casesByTrace(r *replayReport) map[string]replayCase {
	out := map[string]replayCase{}
	for _, c := range r.Cases {
		out[c.TraceID] = c
	}
	return out
}

func TestReplay_JudgesEachFindingCase(t *testing.T) {
	defer setupTestEnv(t, newReplayFake(t).server().URL)()

	r := runReplayTest(t, replayTestOpts("sh", "-c", replayScript))

	if len(r.Findings) != 2 || r.Findings[0].Run != "ChatOpenAI" || r.Findings[1].Run != "search" {
		t.Fatalf("findings = %+v, want ChatOpenAI then search, numbered as investigate", r.Findings)
	}
	cases := casesByTrace(r)
	want := map[string]string{
		replayT1: replayFixed,            // succeeds now
		replayT2: replayStillFailing,     // same RateLimitError
		replayT3: replaySkipped,          // root has no inputs
		replayT4: replayFailsDifferently, // ValueError instead of ToolException
	}
	for id, status := range want {
		if got := cases[id].Status; got != status {
			t.Errorf("case %s status = %s, want %s (%+v)", id, got, status, cases[id])
		}
	}
	if !strings.Contains(cases[replayT1].OutputPreview, replayT1) || !strings.Contains(cases[replayT1].OutputPreview, `"replay": "1"`) {
		t.Errorf("output preview = %q, want the trace ID and LANGSMITH_REPLAY=1 passed to the command", cases[replayT1].OutputPreview)
	}
	if c := cases[replayT4]; c.Error != "ValueError: bad input" || c.ExitCode == nil || *c.ExitCode != 1 {
		t.Errorf("case 4 = %+v, want the last stderr line as its error and exit code 1", c)
	}
	if r.Verdict != "partially_fixed" || r.Summary.Replayed != 3 || r.Summary.Skipped != 1 {
		t.Errorf("verdict = %s, summary = %+v; want partially_fixed with 3 replayed and 1 skipped", r.Verdict, r.Summary)
	}
	if f := r.Findings[0].Result; f.Fixed != 1 || f.StillFailing != 1 || f.Skipped != 1 {
		t.Errorf("finding 1 result = %+v", f)
	}
	if len(r.Next) == 0 || !strings.Contains(r.Next[0].Command, "traces get "+replayT2) {
		t.Errorf("next = %+v, want to inspect the trace that still fails", r.Next)
	}
}

func TestReplay_FindingNarrowsCases(t *testing.T) {
	defer setupTestEnv(t, newReplayFake(t).server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.finding = 2
	r := runReplayTest(t, o)
	if len(r.Cases) != 1 || r.Cases[0].TraceID != replayT4 || r.Cases[0].Finding != 2 {
		t.Fatalf("cases = %+v, want only finding 2's trace", r.Cases)
	}

	o.finding = 3
	if _, err := runReplay(t.Context(), MustGetClient(), o, replayNow); err == nil || !strings.Contains(err.Error(), "2 findings") {
		t.Errorf("--finding 3 of 2: err = %v", err)
	}
}

func TestReplay_DryRunRunsNothing(t *testing.T) {
	defer setupTestEnv(t, newReplayFake(t).server().URL)()

	o := replayTestOpts()
	o.dryRun = true
	r := runReplayTest(t, o)
	if r.Verdict != "not_run" || r.Summary.Replayed != 0 {
		t.Errorf("verdict = %s, summary = %+v; want nothing replayed", r.Verdict, r.Summary)
	}
	if c := casesByTrace(r)[replayT1]; c.Status != replayNotRun || c.InputBytes == 0 {
		t.Errorf("case = %+v, want not_run with its input size", c)
	}
	if len(r.Next) != 1 || !strings.Contains(r.Next[0].Command, "langsmith replay --project-id "+workflowProjectID) {
		t.Errorf("next = %+v, want the command that runs this replay", r.Next)
	}
}

func TestReplay_TraceIDsUseTheRootError(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT3] = rootRun(replayT3, "fine", "") // succeeded in production
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1, replayT3}
	r := runReplayTest(t, o)
	cases := casesByTrace(r)
	if cases[replayT1].Status != replayFixed || cases[replayT3].Status != replayPasses {
		t.Errorf("cases = %+v, want a failed trace fixed and a successful one passing", r.Cases)
	}
	if len(r.Findings) != 0 || len(fake.requestsTo("/api/v2/runs/query")) != 1 {
		t.Errorf("--trace-ids should read only the roots, not cluster failures")
	}
	if r.Verdict != "fixed" {
		t.Errorf("verdict = %s, want fixed", r.Verdict)
	}
}

func TestReplay_TimesOut(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT1] = rootRun(replayT1, "slow", rateLimitErr)
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1}
	o.timeout = 200 * time.Millisecond
	r := runReplayTest(t, o)
	if c := r.Cases[0]; c.Status != replayTimedOut || c.ExitCode != nil {
		t.Errorf("case = %+v, want timed_out", c)
	}
}

func TestReplay_RejectsBadInputBeforeAnyRequest(t *testing.T) {
	fake := newReplayFake(t)
	defer setupTestEnv(t, fake.server().URL)()

	for name, mut := range map[string]func(*replayOptions){
		"no command":      func(o *replayOptions) { o.command = nil },
		"bad trace ID":    func(o *replayOptions) { o.traceIDs = []string{"not-a-uuid"} },
		"concurrency":     func(o *replayOptions) { o.concurrency = 0 },
		"negative sample": func(o *replayOptions) { o.samples = -1 },
	} {
		o := replayTestOpts("true")
		mut(&o)
		if _, err := runReplay(t.Context(), MustGetClient(), o, replayNow); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
	if n := len(fake.requestsTo("/api/v2/runs/query")); n != 0 {
		t.Errorf("made %d run queries for invalid input", n)
	}
}

func TestReplayCmd_DryRunPrintsJSON(t *testing.T) {
	ts := newReplayFake(t).server()
	if _, err := executeCommand(t, "replay", "--api-url", ts.URL, "--api-key", "k", "--project-id", workflowProjectID, "python", "app.py"); err == nil || !strings.Contains(err.Error(), "after --") {
		t.Fatalf("command without --: err = %v", err)
	}
	out := captureStdout(t, func() {
		if _, err := executeCommand(t, "replay", "--api-url", ts.URL, "--api-key", "k", "--project-id", workflowProjectID,
			"--before", replayNow.Format(time.RFC3339), "--dry-run", "--format", "json"); err != nil {
			t.Fatalf("replay: %v", err)
		}
	})
	var r replayReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !r.DryRun || len(r.Cases) != 4 || r.Verdict != "not_run" {
		t.Errorf("report = %+v, want a dry run listing 4 cases", r)
	}
}

func TestReplay_RecoveredChildFailurePasses(t *testing.T) {
	fake := newReplayFake(t)
	// The ChatOpenAI rate limit was retried and the trace's root succeeded.
	fake.roots[replayT1] = rootRun(replayT1, "fixed now", "")
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.finding = 1
	r := runReplayTest(t, o)
	if c := casesByTrace(r)[replayT1]; c.Status != replayPasses || c.Original.Failed {
		t.Errorf("case = %+v, want passes: the root did not fail in production", c)
	}
}

func TestReplay_FindsTheErrorLine(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT1] = rootRun(replayT1, "nodeboom", rateLimitErr)
	fake.roots[replayT2] = rootRun(replayT2, "loudboom", rateLimitErr)
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1, replayT2}
	r := runReplayTest(t, o)
	cases := casesByTrace(r)
	if c := cases[replayT1]; c.Status != replayStillFailing || c.Error != "RateLimitError: quota exceeded" {
		t.Errorf("node case = %+v, want still_failing on the exception, not the Node.js version line", c)
	}
	if c := cases[replayT2]; c.Status != replayStillFailing {
		t.Errorf("verbose case = %+v, want still_failing on the exception after 70 KiB of logs", c)
	}
}

func TestReplay_FailOn(t *testing.T) {
	defer setupTestEnv(t, newReplayFake(t).server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.finding = 1 // one fixed, one still failing: partially_fixed
	o.failOn = "partially_fixed"
	r, err := runReplay(t.Context(), MustGetClient(), o, replayNow)
	if r == nil || r.Verdict != "partially_fixed" || err == nil || !strings.Contains(err.Error(), "--fail-on partially_fixed") {
		t.Errorf("--fail-on partially_fixed: verdict = %v, err = %v; want the report and an error", r, err)
	}
	o.failOn = "not_fixed"
	if _, err := runReplay(t.Context(), MustGetClient(), o, replayNow); err != nil {
		t.Errorf("--fail-on not_fixed with a partial fix: err = %v, want none", err)
	}
	o.failOn = "fixed"
	if _, err := runReplay(t.Context(), MustGetClient(), o, replayNow); err == nil {
		t.Errorf("--fail-on fixed: want an invalid-value error")
	}
}

func TestReplay_DryRunNextKeepsFlags(t *testing.T) {
	defer setupTestEnv(t, newReplayFake(t).server().URL)()

	o := replayTestOpts()
	o.dryRun, o.sample, o.findings, o.samples = true, 50, 1, 1
	o.timeout, o.concurrency, o.traceProject, o.failOn = 30*time.Second, 4, "my-app-replay", "not_fixed"
	r := runReplayTest(t, o)
	next := r.Next[0].Command
	for _, flag := range []string{"--sample 50", "--findings 1", "--samples 1", "--timeout 30s", "--concurrency 4", "--trace-project my-app-replay", "--fail-on not_fixed"} {
		if !strings.Contains(next, flag) {
			t.Errorf("next command %q is missing %s", next, flag)
		}
	}
	if len(r.Cases) != 1 {
		t.Errorf("cases = %d, want the 1 trace --findings 1 --samples 1 selects", len(r.Cases))
	}
}

func TestReplay_ChildFailureRecurringStillFails(t *testing.T) {
	fake := newReplayFake(t)
	// Production recovered from the rate limit at the root; the replay doesn't.
	fake.roots[replayT2] = rootRun(replayT2, "boom", "")
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.finding = 1
	r := runReplayTest(t, o)
	if c := casesByTrace(r)[replayT2]; c.Status != replayStillFailing {
		t.Errorf("case = %+v, want still_failing: it reproduced the finding's error", c)
	}
}

func TestReplay_FinalMessageWinsOverHandledException(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT1] = rootRun(replayT1, "handled", rateLimitErr)
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1}
	r := runReplayTest(t, o)
	if c := r.Cases[0]; c.Status != replayFailsDifferently || !strings.HasPrefix(c.Error, "permission denied") {
		t.Errorf("case = %+v, want fails_differently on the final permission error", c)
	}
}

func TestReplay_DoesNotTraceIntoInheritedProject(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT1] = rootRun(replayT1, "envcheck", rateLimitErr)
	defer setupTestEnv(t, fake.server().URL)()
	t.Setenv("LANGSMITH_TRACING", "true")
	t.Setenv("LANGSMITH_PROJECT", "prod-app")

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1}
	r := runReplayTest(t, o)
	if p := r.Cases[0].OutputPreview; !strings.Contains(p, `"tracing": "false"`) {
		t.Errorf("output = %q, want tracing off without --trace-project", p)
	}
	o.traceProject = "prod-app-replay"
	r = runReplayTest(t, o)
	if p := r.Cases[0].OutputPreview; !strings.Contains(p, `"tracing": "true", "project": "prod-app-replay"`) {
		t.Errorf("output = %q, want tracing to --trace-project", p)
	}
}

func TestReplayReadStart(t *testing.T) {
	w := timeWindow{Start: replayNow.Add(-24 * time.Hour), End: replayNow}
	old := uuidV7At(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC))
	start, bounded := replayReadStart(w, []replayCase{{TraceID: old}}, true)
	if !bounded || !start.Before(time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)) || start.Before(time.Date(2026, 10, 1, 11, 0, 0, 0, time.UTC)) {
		t.Errorf("start = %s, bounded = %v; want just before the UUIDv7's time", start, bounded)
	}
	if _, bounded := replayReadStart(w, []replayCase{{TraceID: uuid.NewString()}}, true); bounded {
		t.Errorf("a UUIDv4 trace ID carries no time; want unbounded")
	}
	if start, _ := replayReadStart(w, nil, false); !start.Equal(w.Start.Add(-24 * time.Hour)) {
		t.Errorf("finding cases start = %s, want a day before the window", start)
	}
}

// uuidV7At is a UUIDv7 whose timestamp is t.
func uuidV7At(t time.Time) string {
	u := uuid.New()
	ms := uint64(t.UnixMilli())
	for i := range 6 {
		u[i] = byte(ms >> (40 - 8*i))
	}
	u[6] = u[6]&0x0f | 0x70
	u[8] = u[8]&0x3f | 0x80
	return u.String()
}

func TestReplay_NodeErrorWithProperties(t *testing.T) {
	fake := newReplayFake(t)
	fake.roots[replayT1] = rootRun(replayT1, "nodeprops", "TypeError('bad input')")
	fake.roots[replayT2] = rootRun(replayT2, "jsonerr", "TypeError('bad input')")
	fake.roots[replayT3] = rootRun(replayT3, "nodenested", "TypeError('bad input')")
	defer setupTestEnv(t, fake.server().URL)()

	o := replayTestOpts("sh", "-c", replayScript)
	o.traceIDs = []string{replayT1, replayT2, replayT3}
	r := runReplayTest(t, o)
	cases := casesByTrace(r)
	if c := cases[replayT1]; c.Status != replayStillFailing || c.Error != "TypeError: bad input" {
		t.Errorf("node case = %+v, want still_failing on the exception above its property block", c)
	}
	if c := cases[replayT3]; c.Status != replayStillFailing || c.Error != "TypeError: bad input" {
		t.Errorf("nested node case = %+v, want the exception above a block with nested objects and quoted braces", c)
	}
	// Without a Node.js footer a closing brace is ordinary output.
	if c := cases[replayT2]; c.Status != replayFailsDifferently || c.Error != "}" {
		t.Errorf("json case = %+v, want the last line as is", c)
	}
}
