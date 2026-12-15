package mda

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// devSchedulesStagedBuild is a build directory whose staged `.env` holds a
// handoff secret.
func devSchedulesStagedBuild(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(mdaHandoffSecretEnv+"=local-handoff\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func devSchedulesTracked(t *testing.T, url string, crons ScheduleCrons) (*scheduleSync, *bytes.Buffer) {
	t.Helper()
	out := &bytes.Buffer{}
	return newScheduleSync(out, url, devSchedulesStagedBuild(t), crons), out
}

func devSchedulesCrons(t *testing.T, schedule string) ScheduleCrons {
	t.Helper()
	encoded, err := json.Marshal(schedule)
	if err != nil {
		t.Fatal(err)
	}
	return ScheduleCrons{"daily": stepsOrdered(t, `{
		"graph": "agent",
		"schedule": `+string(encoded)+`,
		"input": {"messages": [{"role": "user", "content": "Summarize"}]},
		"metadata": {"mda_managed": true, "mda_managed_by": "deploy", "mda_schedule": "daily"},
		"on_run_completed": "delete"
	}`)}
}

// devSchedulesServe answers each request in turn, reporting
// `METHOD path HTTP/1.1 <auth> body`, where `<auth>` is
// `handoff-secret/user-id` or `-`. A request past the last response is
// reported too and refused.
func devSchedulesServe(t *testing.T, responses ...string) (string, <-chan string) {
	t.Helper()
	requests := make(chan string, 16)
	remaining := make(chan string, len(responses))
	for _, response := range responses {
		remaining <- response
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if _, sent := r.Header["X-Auth-Scheme"]; sent {
			t.Errorf("x-auth-scheme was sent: %v", r.Header)
		}
		auth := "-"
		secret, user := r.Header["X-Mda-Handoff-Secret"], r.Header["X-Mda-User-Id"]
		if len(secret) > 0 && len(user) > 0 {
			auth = secret[0] + "/" + user[0]
		}
		requests <- fmt.Sprintf("%s %s %s %s %s", r.Method, r.URL.RequestURI(), r.Proto, auth, body)
		select {
		case response := <-remaining:
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, response)
		default:
			http.Error(w, "unexpected request", http.StatusInternalServerError)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL, requests
}

func devSchedulesNext(t *testing.T, requests <-chan string) string {
	t.Helper()
	select {
	case request := <-requests:
		return request
	case <-time.After(5 * time.Second):
		t.Fatal("no request arrived")
		return ""
	}
}

func devSchedulesNothingSent(t *testing.T, requests <-chan string, message string) {
	t.Helper()
	select {
	case request := <-requests:
		t.Fatalf("%s: %s", message, request)
	default:
	}
}

func TestDevSchedulesNothingIsQueuedForAProjectWithoutSchedules(t *testing.T) {
	sync, _ := devSchedulesTracked(t, "http://127.0.0.1:9", ScheduleCrons{})
	if sync.isPending() {
		t.Fatal("a reconcile was queued")
	}
}

func TestDevSchedulesOnlyAChangedRebuildQueuesAReconcile(t *testing.T) {
	sync, _ := devSchedulesTracked(t, "http://127.0.0.1:9", devSchedulesCrons(t, "0 9 * * *"))
	sync.pending = false

	sync.rebuilt(devSchedulesCrons(t, "0 9 * * *"))
	if sync.isPending() {
		t.Fatal("an unchanged rebuild queued a reconcile")
	}

	sync.rebuilt(devSchedulesCrons(t, "0 10 * * *"))
	if !sync.isPending() {
		t.Fatal("a changed rebuild queued nothing")
	}

	sync.pending = false
	sync.rebuilt(ScheduleCrons{})
	if !sync.isPending() {
		t.Fatal("removing every schedule still reconciles")
	}
}

func TestDevSchedulesARestartRequeuesOnlyWhenSchedulesExist(t *testing.T) {
	sync, _ := devSchedulesTracked(t, "http://127.0.0.1:9", ScheduleCrons{})
	sync.restarted()
	if sync.isPending() {
		t.Fatal("a restart without schedules queued a reconcile")
	}

	sync, _ = devSchedulesTracked(t, "http://127.0.0.1:9", devSchedulesCrons(t, "0 9 * * *"))
	sync.pending = false
	sync.restarted()
	if !sync.isPending() {
		t.Fatal("a restart with schedules queued nothing")
	}
}

func TestDevSchedulesARebuildWaitsOutTheReloadGrace(t *testing.T) {
	url, requests := devSchedulesServe(t)
	sync, _ := devSchedulesTracked(t, url, ScheduleCrons{})
	sync.rebuilt(devSchedulesCrons(t, "0 9 * * *"))

	if err := sync.tick(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !sync.isPending() {
		t.Fatal("the reconcile ran inside the reload grace")
	}
	devSchedulesNothingSent(t, requests, "nothing was sent yet")
}

func TestDevSchedulesAServerThatIsDownKeepsTheReconcileQueued(t *testing.T) {
	sync, out := devSchedulesTracked(t, closedLocalURL(t), devSchedulesCrons(t, "0 9 * * *"))

	if err := sync.tick(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !sync.isPending() {
		t.Fatal("waiting on startup is not a failure")
	}
	if out.Len() != 0 {
		t.Fatalf("waiting on startup printed %q", out.String())
	}
}

func TestDevSchedulesTickProvisionsTheCompiledCronsAsTheLocalDevOperator(t *testing.T) {
	url, requests := devSchedulesServe(t, "{}", `{"flags":{"crons":true}}`, "[]", "{}")
	sync, out := devSchedulesTracked(t, url, devSchedulesCrons(t, "0 9 * * *"))

	if err := sync.tick(context.Background()); err != nil {
		t.Fatal(err)
	}

	if sync.isPending() {
		t.Fatal("the reconcile is still queued")
	}
	if probe := devSchedulesNext(t, requests); !strings.HasPrefix(probe, "GET /ok ") {
		t.Fatal(probe)
	}
	if info := devSchedulesNext(t, requests); !strings.HasPrefix(info, "GET /info ") {
		t.Fatal(info)
	}
	if search := devSchedulesNext(t, requests); !strings.HasPrefix(search, "POST /runs/crons/search HTTP/1.1 local-handoff/mda:local-dev ") {
		t.Fatal(search)
	}
	create := devSchedulesNext(t, requests)
	head, body, found := strings.Cut(create, " local-handoff/mda:local-dev ")
	if !found {
		t.Fatalf("create authenticates as the local-dev operator: %s", create)
	}
	if head != "POST /runs/crons HTTP/1.1" {
		t.Fatalf("head = %q", head)
	}
	var payload struct {
		AssistantID string `json:"assistant_id"`
		Schedule    string `json:"schedule"`
		Metadata    struct {
			ManagedBy string `json:"mda_managed_by"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatal(err)
	}
	if payload.AssistantID != "agent" || payload.Schedule != "0 9 * * *" || payload.Metadata.ManagedBy != "deploy" {
		t.Fatalf("payload = %s", body)
	}
	if !strings.Contains(out.String(), "Reconciled 1 schedule(s) on the local dev server") {
		t.Fatalf("out = %q", out.String())
	}
}

func TestDevSchedulesAServerWithoutCronsIsToldAboutOnceAndLeftAlone(t *testing.T) {
	url, requests := devSchedulesServe(t,
		"{}",
		`{"version":"1.5.3","flags":{"assistants":true,"crons":false}}`,
	)
	sync, out := devSchedulesTracked(t, url, devSchedulesCrons(t, "0 9 * * *"))

	if err := sync.tick(context.Background()); err != nil {
		t.Fatal(err)
	}

	if sync.isPending() {
		t.Fatal("the reconcile is still queued")
	}
	if probe := devSchedulesNext(t, requests); !strings.HasPrefix(probe, "GET /ok ") {
		t.Fatal(probe)
	}
	if info := devSchedulesNext(t, requests); !strings.HasPrefix(info, "GET /info ") {
		t.Fatal(info)
	}
	select {
	case request := <-requests:
		t.Fatalf("no cron calls against a server without crons: %s", request)
	case <-time.After(200 * time.Millisecond):
	}
	if got := strings.Count(out.String(), "Schedules are not active locally: this dev server has no cron support"); got != 1 {
		t.Fatalf("warned %d times: %q", got, out.String())
	}

	sync.rebuilt(devSchedulesCrons(t, "0 10 * * *"))
	sync.restarted()
	if sync.isPending() {
		t.Fatal("no retries once the server said no")
	}
}

func TestDevSchedulesAMissingHandoffSecretFailsWithoutCallingCrons(t *testing.T) {
	url, requests := devSchedulesServe(t)
	sync := newScheduleSync(io.Discard, url, t.TempDir(), devSchedulesCrons(t, "0 9 * * *"))

	_, err := sync.reconcile(context.Background())

	if err == nil || !strings.Contains(err.Error(), "MDA_HANDOFF_SECRET is not staged") {
		t.Fatalf("err = %v", err)
	}
	devSchedulesNothingSent(t, requests, "nothing was sent")
}
