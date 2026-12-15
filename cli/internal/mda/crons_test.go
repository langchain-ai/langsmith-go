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
