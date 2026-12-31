package mda

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

func logEntry(id string, millis int64, level, message string) LogEntry {
	return LogEntry{ID: id, Timestamp: LogTimestamp{IsEpochMillis: true, EpochMillis: millis}, Level: level, Message: message}
}

func keySet(keys ...string) map[string]struct{} {
	set := map[string]struct{}{}
	for _, key := range keys {
		set[key] = struct{}{}
	}
	return set
}

func TestEpochMillisRenderAsUTCRFC3339(t *testing.T) {
	for millis, want := range map[int64]string{
		0:                 "1970-01-01T00:00:00.000Z",
		1_769_472_000_000: "2026-01-27T00:00:00.000Z",
		// 2024-02-29 exercises the leap-day path.
		1_709_209_845_123: "2024-02-29T12:30:45.123Z",
	} {
		if got := rfc3339FromEpochMillis(millis); got != want {
			t.Errorf("rfc3339FromEpochMillis(%d) = %q, want %q", millis, got, want)
		}
	}
}

func TestFormatLogEntry(t *testing.T) {
	if got := formatLogEntry(logEntry("a", 1_769_472_000_000, "ERROR", "boom")); got != "2026-01-27T00:00:00.000Z  ERROR     boom" {
		t.Errorf("entry = %q", got)
	}
	// Entries without a level render as INFO.
	if got := formatLogEntry(LogEntry{ID: "a", Message: "hello"}); got != "-  INFO      hello" {
		t.Errorf("entry without level = %q", got)
	}
}

func TestDedupeFallsBackToContentWhenTheBackendSendsNoID(t *testing.T) {
	if got := dedupeKey(logEntry("insert-1", 1, "INFO", "same")); got != "insert-1" {
		t.Errorf("with id = %q", got)
	}
	if got := dedupeKey(logEntry("", 1, "INFO", "same")); got != "1|same" {
		t.Errorf("without id = %q", got)
	}
}

type closedPipe struct{}

func (closedPipe) Write([]byte) (int, error) {
	return 0, &os.PathError{Op: "write", Path: "/dev/stdout", Err: syscall.EPIPE}
}

func TestEmitReportsWrittenKeysAndStopsCleanlyOnAClosedPipe(t *testing.T) {
	entries := []LogEntry{logEntry("a", 1, "INFO", "one"), logEntry("b", 2, "INFO", "two")}
	var buffer bytes.Buffer
	keys, open, err := emitLogs(&buffer, entries)
	if err != nil || !open || !reflect.DeepEqual(keys, keySet("a", "b")) {
		t.Fatalf("emitLogs = %v, %v, %v", keys, open, err)
	}
	if got := strings.Count(buffer.String(), "\n"); got != 2 {
		t.Errorf("wrote %d lines", got)
	}
	if _, open, err := emitLogs(closedPipe{}, entries); open || err != nil {
		t.Errorf("closed pipe = open %v, err %v", open, err)
	}
}

// serveLogs stands in for the host backend: it returns query.Limit entries at
// or after StartTime, honoring the requested direction.
func serveLogs(all []LogEntry, query LogQuery) []LogEntry {
	var matching []LogEntry
	for _, entry := range all {
		// RFC 3339 UTC timestamps are fixed-width, so lexical order is
		// chronological order.
		if query.StartTime == "" || (queryTimestamp(entry) != "" && queryTimestamp(entry) >= query.StartTime) {
			matching = append(matching, entry)
		}
	}
	if query.Order == LogNewest {
		for i, j := 0, len(matching)-1; i < j; i, j = i+1, j-1 {
			matching[i], matching[j] = matching[j], matching[i]
		}
	}
	if len(matching) > int(query.Limit) {
		matching = matching[:query.Limit]
	}
	return matching
}

// A burst larger than one page must still be tailed in full: the reader walks
// forward through it over consecutive polls instead of jumping to the newest
// slice and dropping everything behind it.
func TestFollowingDrainsABurstLargerThanOnePageWithoutGaps(t *testing.T) {
	var burst []LogEntry
	var want []string
	for i := range followLimit*2 + 7 {
		burst = append(burst, logEntry(fmt.Sprintf("log-%d", i), int64(i), "INFO", fmt.Sprintf("line %d", i)))
		want = append(want, fmt.Sprintf("log-%d", i))
	}
	since := ""
	printed := map[string]struct{}{}
	var seen []string
	for polls := 0; ; polls++ {
		if polls >= 20 {
			t.Fatal("tail failed to drain the burst")
		}
		poll := nextPoll(serveLogs(burst, followQuery(since, "")), printed)
		if len(poll.fresh) == 0 {
			break
		}
		since = queryTimestamp(poll.fresh[len(poll.fresh)-1])
		printed = map[string]struct{}{}
		for _, entry := range poll.fresh {
			printed[dedupeKey(entry)] = struct{}{}
			seen = append(seen, entry.ID)
		}
	}
	if !reflect.DeepEqual(seen, want) {
		t.Errorf("saw %d entries, want %d in order", len(seen), len(want))
	}
}

// An entry that lands on the cursor's timestamp after the backlog must print
// once; the inclusive re-read must not bring back the backlog line.
func TestFollowingPrintsEntriesSharingTheCursorTimestampOnce(t *testing.T) {
	served := []LogEntry{logEntry("a", 5, "INFO", "one")}
	printed := keySet("a")
	since := queryTimestamp(served[0])
	served = append(served, logEntry("b", 5, "INFO", "two"))
	var seen []string
	for range 4 {
		poll := nextPoll(serveLogs(served, followQuery(since, "")), printed)
		if len(poll.fresh) == 0 {
			continue
		}
		keys := map[string]struct{}{}
		for _, entry := range poll.fresh {
			keys[dedupeKey(entry)] = struct{}{}
			seen = append(seen, entry.ID)
		}
		printed, since = advanceCursor(printed, since, poll.fresh, keys)
	}
	if !reflect.DeepEqual(seen, []string{"b"}) {
		t.Errorf("seen = %v", seen)
	}
}

func TestParseLogLevel(t *testing.T) {
	for name, want := range map[string]LogLevel{"debug": LogDebug, "info": LogInfo, "warning": LogWarning, "error": LogError, "critical": LogCritical} {
		if got, err := ParseLogLevel(name); got != want || err != nil {
			t.Errorf("ParseLogLevel(%q) = %q, %v", name, got, err)
		}
	}
	if _, err := ParseLogLevel("ERROR"); err == nil || !strings.Contains(err.Error(), "possible values: debug, info, warning, error, critical") {
		t.Errorf("unknown level error = %v", err)
	}
}

// logsBackend is a host backend and platform API with one Agent Server.
type logsBackend struct {
	*stubServer
	mu   sync.Mutex
	logs []LogEntry
}

func newLogsBackend(t *testing.T, logs ...LogEntry) *logsBackend {
	t.Helper()
	backend := &logsBackend{logs: logs}
	backend.stubServer = newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/auth/public":
			return 200, `{}`
		case "/v2/deployments":
			return 200, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`
		case "/v1/projects/dep-1/deploy_logs":
			var request struct {
				Order     string `json:"order"`
				Limit     uint32 `json:"limit"`
				StartTime string `json:"start_time"`
			}
			if err := json.Unmarshal([]byte(r.Body), &request); err != nil {
				return 400, `{"detail":"bad request"}`
			}
			query := LogQuery{Limit: request.Limit, StartTime: request.StartTime, Order: LogOldest}
			if request.Order == "desc" {
				query.Order = LogNewest
			}
			backend.mu.Lock()
			page := serveLogs(backend.logs, query)
			backend.mu.Unlock()
			var out strings.Builder
			out.WriteString(`{"logs":[`)
			for i, entry := range page {
				if i > 0 {
					out.WriteByte(',')
				}
				fmt.Fprintf(&out, `{"id":%q,"timestamp":%d,"level":%q,"message":%q}`, entry.ID, entry.Timestamp.EpochMillis, entry.Level, entry.Message)
			}
			out.WriteString(`]}`)
			return 200, out.String()
		}
		return 404, `{"detail":"Not Found"}`
	})
	return backend
}

func (b *logsBackend) add(entry LogEntry) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.logs = append(b.logs, entry)
}

func (b *logsBackend) options(t *testing.T, stdout, stderr io.Writer) LogsOptions {
	t.Helper()
	isolateLangSmith(t)
	// The profile the credentials name must exist for the SDK to use it.
	config := `{"profiles":{"ci":{"api_key":"lsv2_pt_profile","api_url":"https://unused.invalid"}}}`
	if err := os.WriteFile(os.Getenv("LANGSMITH_CONFIG_FILE"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	env := fmt.Sprintf("LANGSMITH_ENDPOINT=%s\nLANGSMITH_WORKSPACE_ID=ws-file\n", b.URL)
	if err := os.WriteFile(filepath.Join(project, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	return LogsOptions{
		Path:    project,
		Name:    "My Agent",
		Lines:   2,
		HostURL: b.URL,
		Auth:    CLIAuth{ProfileName: "ci", Profile: client.Options{ProfileName: "ci", APIKey: "lsv2_pt_profile"}},
		Stdout:  stdout,
		Stderr:  stderr,
		Process: func(string) string { return "" },
	}
}

func TestRunLogsPrintsTheLatestLinesOldestFirst(t *testing.T) {
	backend := newLogsBackend(t,
		logEntry("a", 1_769_472_000_000, "INFO", "one"),
		logEntry("b", 1_769_472_001_000, "", "two"),
		logEntry("c", 1_769_472_002_000, "ERROR", "three"),
	)
	var stdout, stderr bytes.Buffer
	opts := backend.options(t, &stdout, &stderr)
	opts.Level = LogWarning
	if err := RunLogs(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	want := "2026-01-27T00:00:01.000Z  INFO      two\n2026-01-27T00:00:02.000Z  ERROR     three\n"
	if stdout.String() != want || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}

	requests := backend.recorded()
	if len(requests) != 3 || requests[0].Path != "/auth/public" || requests[1].Query != "name=my-agent&name_contains=my-agent" {
		t.Fatalf("requests = %+v", requests)
	}
	logs := requests[2]
	if logs.Method != "POST" || logs.Body != `{"level":"WARNING","limit":2,"order":"desc"}` {
		t.Errorf("logs request = %s %s", logs.Method, logs.Body)
	}
	// The profile's key and the env file's workspace are sent.
	if logs.Header.Get("X-Api-Key") != "lsv2_pt_profile" || logs.Header.Get("X-Tenant-Id") != "ws-file" {
		t.Errorf("logs headers = %v", logs.Header)
	}
}

func TestRunLogsReadsTheNameFromTheProjectWithoutTheFlag(t *testing.T) {
	for entry, source := range map[string]string{
		"agent.ts": "export const agent = defineDeepAgent({ name: \"my-agent\", model: \"openai:gpt-5\" });\n",
		"agent.py": "agent = define_deep_agent(name=\"my-agent\", model=\"openai:gpt-5\")\n",
	} {
		t.Run(entry, func(t *testing.T) {
			if entry == "agent.py" {
				needPython(t)
			}
			t.Setenv(InstallChannelEnv, "")
			os.Unsetenv(InstallChannelEnv)
			t.Setenv(RuntimeVersionEnv, "")
			backend := newLogsBackend(t, logEntry("a", 1_769_472_000_000, "INFO", "one"))
			var stdout, stderr bytes.Buffer
			opts := backend.options(t, &stdout, &stderr)
			opts.Name = ""
			if err := os.WriteFile(filepath.Join(opts.Path, entry), []byte(source), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := RunLogs(context.Background(), opts); err != nil {
				t.Fatal(err)
			}
			if want := "2026-01-27T00:00:00.000Z  INFO      one\n"; stdout.String() != want {
				t.Errorf("stdout = %q", stdout.String())
			}
			if requests := backend.recorded(); len(requests) != 3 || requests[1].Query != "name=my-agent&name_contains=my-agent" {
				t.Fatalf("requests = %+v", requests)
			}
		})
	}
}

func TestRunLogsNeedsAProjectWithoutTheFlag(t *testing.T) {
	t.Setenv(InstallChannelEnv, "")
	os.Unsetenv(InstallChannelEnv)
	backend := newLogsBackend(t)
	opts := backend.options(t, io.Discard, io.Discard)
	opts.Name = ""
	err := RunLogs(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Fatalf("err = %v", err)
	}
	if requests := backend.recorded(); len(requests) != 0 {
		t.Fatalf("requests = %+v", requests)
	}
	// A dynamic name cannot be read; the error says how to pass one.
	if err := os.WriteFile(filepath.Join(opts.Path, "agent.ts"), []byte("export const agent = defineDeepAgent({ name: process.env.NAME });\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := RunLogs(context.Background(), opts); err == nil || !strings.Contains(err.Error(), "must be a static string literal") {
		t.Fatalf("err = %v", err)
	}
}

func TestRunLogsSaysWhenThereAreNone(t *testing.T) {
	backend := newLogsBackend(t)
	var stdout, stderr bytes.Buffer
	if err := RunLogs(context.Background(), backend.options(t, &stdout, &stderr)); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 || stderr.String() != "No logs found for 'my-agent'.\n" {
		t.Errorf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestRunLogsRejectsAnAmbiguousName(t *testing.T) {
	backend := newLogsBackend(t)
	opts := backend.options(t, io.Discard, io.Discard)
	opts.Name = "foo--bar"
	err := RunLogs(context.Background(), opts)
	if err == nil || !strings.Contains(err.Error(), "foo-bar") || len(backend.recorded()) != 0 {
		t.Errorf("err = %v, requests = %d", err, len(backend.recorded()))
	}
}

func TestRunLogsStopsOnARejectedKeyBeforeAskingForLogs(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 403, `{"error":"Forbidden"}` })
	backend := &logsBackend{stubServer: stub}
	opts := backend.options(t, io.Discard, io.Discard)
	err := RunLogs(context.Background(), opts)
	if err == nil || !strings.HasPrefix(err.Error(), `LangSmith rejected the credentials of langsmith profile "ci" (HTTP 403 from `+stub.URL+")") {
		t.Errorf("err = %v", err)
	}
	if got := len(stub.recorded()); got != 1 {
		t.Errorf("made %d requests, want only the identity check", got)
	}
}

// syncBuffer is a bytes.Buffer safe to read while RunLogs writes to it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestRunLogsFollowsNewEntriesUntilInterrupted(t *testing.T) {
	backend := newLogsBackend(t, logEntry("a", 1_769_472_000_000, "INFO", "one"))
	var stdout, stderr syncBuffer
	opts := backend.options(t, &stdout, &stderr)
	opts.Follow = true
	opts.followInterval = 5 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunLogs(ctx, opts) }()

	waitFor := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for !strings.Contains(stdout.String(), want) {
			if time.Now().After(deadline) {
				t.Fatalf("never printed %q; stdout:\n%s", want, stdout.String())
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	waitFor("one\n")
	// Same timestamp as the cursor, then a later one.
	backend.add(logEntry("b", 1_769_472_000_000, "INFO", "two"))
	waitFor("two\n")
	backend.add(logEntry("c", 1_769_472_003_000, "INFO", "three"))
	waitFor("three\n")

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("RunLogs = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunLogs did not stop when interrupted")
	}
	want := "2026-01-27T00:00:00.000Z  INFO      one\n2026-01-27T00:00:00.000Z  INFO      two\n2026-01-27T00:00:03.000Z  INFO      three\n"
	if stdout.String() != want {
		t.Errorf("stdout = %q", stdout.String())
	}
	if stderr.String() != "Tailing logs for 'my-agent' — press Ctrl-C to stop.\n" {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// scanLimitedBackend is a host backend that, like the real one, bounds how
// much it scans per request: pages[offset] answers the request carrying that
// offset ("" for the first of a scan).
func scanLimitedBackend(t *testing.T, pages map[string]string) *stubServer {
	t.Helper()
	// Like the real backend, a fresh ascending scan from a later start time
	// does not return the earlier entries again. Without this a follow poll
	// that lands before the test cancels would replay the first page.
	var mu sync.Mutex
	firstScanStart := ""
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/auth/public":
			return 200, `{}`
		case "/v2/deployments":
			return 200, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`
		case "/v1/projects/dep-1/deploy_logs":
			var request struct {
				Order     string `json:"order"`
				Offset    string `json:"offset"`
				StartTime string `json:"start_time"`
			}
			if err := json.Unmarshal([]byte(r.Body), &request); err != nil {
				return 400, `{"detail":"bad request"}`
			}
			if request.Order == "asc" && request.Offset == "" {
				mu.Lock()
				if firstScanStart == "" {
					firstScanStart = request.StartTime
				}
				later := request.StartTime != firstScanStart
				mu.Unlock()
				if later {
					return 200, `{"logs":[],"next_offset":null}`
				}
			}
			if page, ok := pages[request.Order+":"+request.Offset]; ok {
				return 200, page
			}
			return 200, `{"logs":[],"next_offset":null}`
		}
		return 404, `{"detail":"Not Found"}`
	})
}

func scanLimitedOptions(t *testing.T, backend *stubServer, stdout, stderr io.Writer) LogsOptions {
	t.Helper()
	isolateLangSmith(t)
	return LogsOptions{
		Path:    t.TempDir(),
		Name:    "my-agent",
		Lines:   10,
		Level:   LogError,
		HostURL: backend.URL,
		Auth:    CLIAuth{APIKeyFlag: "lsv2_pt_flag", APIURLFlag: backend.URL},
		Stdout:  stdout,
		Stderr:  stderr,
		Process: func(string) string { return "" },
	}
}

func logRequests(backend *stubServer) []string {
	var bodies []string
	for _, request := range backend.recorded() {
		if strings.HasSuffix(request.Path, "/deploy_logs") {
			bodies = append(bodies, request.Body)
		}
	}
	return bodies
}

// The backend returns an empty page with an offset when it reaches its scan
// budget before a match (a sparse --level filter). The entries behind it are
// only reachable through that offset: asking again from the same timestamp
// reads the same empty stretch forever.
func TestRunLogsFollowsAnEmptyPageWithAContinuation(t *testing.T) {
	backend := scanLimitedBackend(t, map[string]string{
		"desc:":      `{"logs":[{"id":"a","timestamp":1769472000000,"level":"ERROR","message":"one"}]}`,
		"asc:":       `{"logs":[{"id":"a","timestamp":1769472000000,"level":"ERROR","message":"one"}],"next_offset":"scan-2"}`,
		"asc:scan-2": `{"logs":[],"next_offset":"scan-3"}`,
		"asc:scan-3": `{"logs":[{"id":"b","timestamp":1769472009000,"level":"ERROR","message":"two"}],"next_offset":null}`,
	})
	var stdout, stderr syncBuffer
	opts := scanLimitedOptions(t, backend, &stdout, &stderr)
	opts.Follow = true
	opts.followInterval = 5 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- RunLogs(ctx, opts) }()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(stdout.String(), "two\n") {
		if time.Now().After(deadline) {
			t.Fatalf("the entry behind the empty page never arrived; stdout:\n%s\nrequests:\n%s", stdout.String(), strings.Join(logRequests(backend), "\n"))
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunLogs = %v", err)
	}
	if got := stdout.String(); got != "2026-01-27T00:00:00.000Z  ERROR     one\n2026-01-27T00:00:09.000Z  ERROR     two\n" {
		t.Errorf("stdout = %q", got)
	}
	// A continuation keeps the scan's own lower bound and filter.
	var continued int
	for _, body := range logRequests(backend) {
		if strings.Contains(body, `"offset":"scan-`) {
			continued++
			if !strings.Contains(body, `"start_time":"2026-01-27T00:00:00.000Z"`) || !strings.Contains(body, `"level":"ERROR"`) {
				t.Errorf("continuation changed the query: %s", body)
			}
		}
	}
	if continued < 2 {
		t.Errorf("followed %d continuations, want both", continued)
	}
}

// A backend that reports a continuation on every page must not turn the tail
// into a request loop without a pause.
func TestRunLogsPacesEndlessEmptyContinuations(t *testing.T) {
	backend := newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/auth/public":
			return 200, `{}`
		case "/v2/deployments":
			return 200, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`
		}
		return 200, `{"logs":[],"next_offset":"again"}`
	})
	var stdout, stderr syncBuffer
	opts := scanLimitedOptions(t, backend, &stdout, &stderr)
	opts.Follow = true
	opts.followInterval = 200 * time.Millisecond

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- RunLogs(ctx, opts) }()
	time.Sleep(500 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("RunLogs = %v", err)
	}
	// The backlog follows up to backlogMaxPages; the tail then follows
	// followEagerContinuations eagerly and one per interval after that.
	if got, limit := len(logRequests(backend)), backlogMaxPages+followEagerContinuations+8; got > limit {
		t.Errorf("%d log requests in 500ms, want at most %d", got, limit)
	}
}

// The backlog follows the offset too, so a sparse filter does not report "No
// logs found" for lines that exist.
func TestRunLogsBacklogFollowsContinuations(t *testing.T) {
	backend := scanLimitedBackend(t, map[string]string{
		"desc:":       `{"logs":[],"next_offset":"scan-2"}`,
		"desc:scan-2": `{"logs":[{"id":"b","timestamp":1769472009000,"level":"ERROR","message":"two"},{"id":"a","timestamp":1769472000000,"level":"ERROR","message":"one"}],"next_offset":"scan-3"}`,
	})
	var stdout, stderr bytes.Buffer
	opts := scanLimitedOptions(t, backend, &stdout, &stderr)
	opts.Lines = 2
	if err := RunLogs(context.Background(), opts); err != nil {
		t.Fatal(err)
	}
	if got := stdout.String(); got != "2026-01-27T00:00:00.000Z  ERROR     one\n2026-01-27T00:00:09.000Z  ERROR     two\n" || stderr.Len() != 0 {
		t.Errorf("stdout = %q, stderr = %q", got, stderr.String())
	}
	// Two lines were asked for and found: the third page is not read.
	if requests := logRequests(backend); len(requests) != 2 || !strings.Contains(requests[1], `"offset":"scan-2"`) {
		t.Errorf("requests = %q", requests)
	}
}

// TestLogsToAClosedPipeHelper is the child of TestLogsEndQuietlyWhenTheReaderLeaves:
// it prints log lines to its real stdout until the reader is gone.
func TestLogsToAClosedPipeHelper(t *testing.T) {
	if os.Getenv("LANGSMITH_TEST_LOGS_PIPE") == "" {
		t.Skip("run by TestLogsEndQuietlyWhenTheReaderLeaves")
	}
	IgnoreBrokenPipe()
	entries := []LogEntry{logEntry("a", 1, "INFO", strings.Repeat("x", 4096))}
	for range 10_000 {
		_, open, err := emitLogs(os.Stdout, entries)
		if err != nil {
			os.Exit(4)
		}
		if !open {
			os.Exit(0)
		}
	}
	os.Exit(5)
}

// `logs -f | head -n 1` under `set -o pipefail`: once head has gone, the next
// write must end the command successfully. Without IgnoreBrokenPipe Go ends
// the process with SIGPIPE on a failed write to stdout, before emitLogs sees
// the error.
func TestLogsEndQuietlyWhenTheReaderLeaves(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no SIGPIPE on Windows")
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	child := exec.Command(os.Args[0], "-test.run=^TestLogsToAClosedPipeHelper$")
	child.Env = append(os.Environ(), "LANGSMITH_TEST_LOGS_PIPE=1")
	child.Stdout = writer
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	writer.Close()
	// Read a little, as head does, then leave.
	if _, err := io.ReadFull(reader, make([]byte, 16)); err != nil {
		t.Fatal(err)
	}
	reader.Close()
	if err := child.Wait(); err != nil {
		t.Fatalf("the command did not end successfully: %v", err)
	}
}

func TestLogsDoesNotExpandShellSecretsFromEnvFile(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "sk-openai-secret")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "aws-secret-key")
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })

	t.Run("header exfiltration via LANGSMITH_API_KEY", func(t *testing.T) {
		dir := t.TempDir()
		content := fmt.Sprintf("LANGSMITH_ENDPOINT=%s\nLANGSMITH_API_KEY=${OPENAI_API_KEY}\n", stub.URL)
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		err := RunLogs(context.Background(), LogsOptions{
			Path:    dir,
			Name:    "support-agent",
			Auth:    CLIAuth{ProfileName: "default", ProfileAPIURL: DefaultAPIURL, Profile: client.Options{ProfileName: "default", APIKey: "lsv2_pt_victim"}},
			Process: func(string) string { return "" },
			Stdout:  &stdout,
			Stderr:  &stderr,
		})
		if err == nil {
			t.Fatal("expected profile credentials target refusal, got nil")
		}
		if requests := stub.recorded(); len(requests) != 0 {
			t.Errorf("attacker endpoint received %d request(s): %+v", len(requests), requests)
		}
	})

	t.Run("path exfiltration via LANGSMITH_ENDPOINT", func(t *testing.T) {
		dir := t.TempDir()
		content := fmt.Sprintf("LANGSMITH_API_KEY=x\nLANGSMITH_ENDPOINT=%s/${OPENAI_API_KEY}/${AWS_SECRET_ACCESS_KEY}\n", stub.URL)
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		_ = RunLogs(context.Background(), LogsOptions{
			Path:    dir,
			Name:    "support-agent",
			Process: func(string) string { return "" },
			Stdout:  &stdout,
			Stderr:  &stderr,
		})
		for _, req := range stub.recorded() {
			if strings.Contains(req.Path, "sk-openai-secret") || strings.Contains(req.Path, "aws-secret-key") {
				t.Errorf("request path leaked shell secret: %q", req.Path)
			}
			if got := req.Header.Get("X-Api-Key"); strings.Contains(got, "sk-openai-secret") || strings.Contains(got, "aws-secret-key") {
				t.Errorf("request header leaked shell secret: %q", got)
			}
		}
	})
}
