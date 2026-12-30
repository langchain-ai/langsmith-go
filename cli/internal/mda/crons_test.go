package mda

import (
	"context"
	"encoding/json"
	"reflect"
	"strconv"
	"testing"
)

func TestSearchCollectsAllPagesBeforeReturningRecords(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		var search struct {
			Offset int `json:"offset"`
		}
		_ = json.Unmarshal([]byte(r.Body), &search)
		count := 100
		if search.Offset == 100 {
			count = 1
		}
		var page []map[string]any
		for id := search.Offset; id < search.Offset+count; id++ {
			page = append(page, map[string]any{"cron_id": strconv.Itoa(id), "metadata": map[string]any{"mda_managed": true}})
		}
		body, _ := json.Marshal(page)
		return 200, string(body)
	})
	c := testClient(t, "http://unused.invalid", "http://unused.invalid", "tenant")

	crons, err := c.SearchManagedCrons(context.Background(), stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	if len(crons) != 101 {
		t.Fatalf("crons = %d", len(crons))
	}
	if last, _ := crons[100].(map[string]any); last["cron_id"] != "100" {
		t.Errorf("last cron = %v", last)
	}
	requests := stub.recorded()
	if len(requests) != 2 {
		t.Fatalf("requests = %d", len(requests))
	}
	for i, offset := range []float64{0, 100} {
		var search map[string]any
		_ = json.Unmarshal([]byte(requests[i].Body), &search)
		// The search does not filter by assistant: the caller picks out the
		// crons MDA owns.
		if _, filtered := search["assistant_id"]; filtered || search["offset"] != offset {
			t.Errorf("search %d = %v", i, search)
		}
	}
}

func TestCronsAreCreatedOnTheAgentServerWithLangSmithAuth(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{"cron_id":"cron-1"}` })
	c := testClient(t, "http://unused.invalid", "http://unused.invalid", "tenant")
	ctx := context.Background()
	payload := map[string]any{"assistant_id": "agent", "schedule": "0 9 * * *"}

	created, err := c.CreateCron(ctx, stub.URL+"/", payload)
	if err != nil || !reflect.DeepEqual(created, map[string]any{"cron_id": "cron-1"}) {
		t.Fatalf("created = %v, err = %v", created, err)
	}
	if _, err := c.CreateThreadCron(ctx, stub.URL, "thread-1", payload); err != nil {
		t.Fatal(err)
	}
	requests := stub.recorded()
	for i, path := range []string{"/runs/crons", "/threads/thread-1/runs/crons"} {
		request := requests[i]
		if request.Method != "POST" || request.Path != path || request.Body != `{"assistant_id":"agent","schedule":"0 9 * * *"}` {
			t.Errorf("request %d = %s %s %s", i, request.Method, request.Path, request.Body)
		}
		// The deployment's own auth handler would reject the call otherwise.
		if request.Header.Get("X-Auth-Scheme") != "langsmith" {
			t.Errorf("%s sent no x-auth-scheme", request.Path)
		}
	}
}

func TestPoorwillScheduleReconcileAndDelete(t *testing.T) {
	pageCalls := 0
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Method == "GET" && r.Path == "/schedules":
			pageCalls++
			if pageCalls == 1 {
				return 200, `{"items":[{"id":"deploy-old","metadata":{"mda_managed":"true","mda_managed_by":"deploy","mda_schedule":"old"}},{"id":"runtime-1","metadata":{"mda_managed":"true","mda_managed_by":"runtime"}}],"next_cursor":"c2"}`
			}
			return 200, `{"items":[{"id":"user-1","metadata":{"owner":"alice"}}],"next_cursor":null}`
		case r.Method == "DELETE" && r.Path == "/schedules/deploy-old":
			return 204, ""
		case r.Method == "POST" && r.Path == "/threads":
			// Existing thread returns 409; reconcile treats that as already present.
			return 409, `{"code":"thread_already_exists","status":409}`
		case r.Method == "POST" && r.Path == "/schedules":
			return 201, `{"id":"sched-new"}`
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.Path)
			return 500, "{}"
		}
	})
	c := testClient(t, "http://unused.invalid", "http://unused.invalid", "tenant")
	schedules := ScheduleCrons{
		"nightly": stepsOrdered(t, `{
			"graph": "agent",
			"schedule": "30 2 * * *",
			"timezone": "UTC",
			"thread_id": "11111111-1111-1111-1111-111111111111",
			"input": {"messages": [{"role": "user", "content": "Sweep."}]},
			"context": {"team": "ops", "mda_schedule": {"name": "nightly"}}
		}`),
	}

	removed, err := reconcilePoorwillSchedulesAtURL(context.Background(), c, stub.URL, schedules)
	if err != nil {
		t.Fatalf("reconcilePoorwillSchedulesAtURL: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	requests := stub.recorded()
	if len(requests) != 5 {
		t.Fatalf("requests = %d, want 5: %+v", len(requests), requests)
	}
	if requests[2].Method != "DELETE" || requests[2].Path != "/schedules/deploy-old" {
		t.Errorf("delete = %s %s", requests[2].Method, requests[2].Path)
	}
	if requests[3].Method != "POST" || requests[3].Path != "/threads" || requests[3].Body != `{"id":"11111111-1111-1111-1111-111111111111"}` {
		t.Errorf("ensure thread = %s %s %s", requests[3].Method, requests[3].Path, requests[3].Body)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(requests[4].Body), &created); err != nil {
		t.Fatal(err)
	}
	if created["cron"] != "30 2 * * *" || created["timezone"] != "UTC" || created["thread_id"] != "11111111-1111-1111-1111-111111111111" {
		t.Errorf("created = %v", created)
	}
	meta, _ := created["metadata"].(map[string]any)
	if !reflect.DeepEqual(meta, map[string]any{"mda_managed": "true", "mda_managed_by": "deploy", "mda_schedule": "nightly"}) {
		t.Errorf("metadata = %v", meta)
	}
	ev, _ := created["event"].(map[string]any)
	evMeta, _ := ev["metadata"].(map[string]any)
	if ev["type"] != "user.message" || evMeta["mda_schedule"] != `{"name":"nightly"}` || evMeta["mda_context"] != `{"team":"ops"}` {
		t.Errorf("event = %v", ev)
	}
}
