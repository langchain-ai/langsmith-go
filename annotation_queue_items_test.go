package langsmith_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/option"
)

func TestAnnotationQueueItemsPreviousCursorWalksBack(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var mu sync.Mutex
	var queries []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/platform/annotation-queues/queue-1/items" {
			t.Errorf("got %s %s", r.Method, r.URL.Path)
		}
		query := map[string]string{}
		for key, values := range r.URL.Query() {
			query[key] = values[0]
		}
		mu.Lock()
		queries = append(queries, query)
		mu.Unlock()

		page := map[string]any{
			"items": []map[string]any{{"id": "item-3", "item_type": "RUN"}}, "next_cursor": nil, "previous_cursor": "before-item-3",
		}
		if query["cursor"] != "" {
			page = map[string]any{
				"items": []map[string]any{{"id": "item-2", "item_type": "RUN"}}, "next_cursor": nil, "previous_cursor": nil,
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(page); err != nil {
			t.Errorf("encode page: %v", err)
		}
	}))
	defer server.Close()
	client := langsmith.NewClient(
		option.WithBaseURL(server.URL), option.WithHTTPClient(server.Client()), option.WithAPIKey("synthetic-test-key"), option.WithTenantID("synthetic-test-tenant"), option.WithMaxRetries(0),
	)
	params := langsmith.AnnotationQueueItemListParams{
		Status:    langsmith.F(langsmith.AnnotationQueueItemListParamsStatusNeedsMyReview),
		Direction: langsmith.F(langsmith.AnnotationQueueItemListParamsDirectionBackward),
		PageSize:  langsmith.F(int64(1)),
	}

	last, err := client.AnnotationQueues.Items.List(ctx, "queue-1", params)
	if err != nil {
		t.Fatalf("list the last page: %v", err)
	}
	if len(last.Items) != 1 || last.Items[0].ID != "item-3" || last.PreviousCursor != "before-item-3" {
		t.Fatalf("last page: got items %+v, previous cursor %q", last.Items, last.PreviousCursor)
	}

	params.Cursor = langsmith.F(last.PreviousCursor)
	earlier, err := client.AnnotationQueues.Items.List(ctx, "queue-1", params)
	if err != nil {
		t.Fatalf("list the page before: %v", err)
	}
	if len(earlier.Items) != 1 || earlier.Items[0].ID != "item-2" || earlier.PreviousCursor != "" {
		t.Fatalf("page before: got items %+v, previous cursor %q", earlier.Items, earlier.PreviousCursor)
	}

	sent := map[string]string{"status": "needs_my_review", "direction": "backward", "page_size": "1"}
	withCursor := map[string]string{"status": "needs_my_review", "direction": "backward", "page_size": "1", "cursor": "before-item-3"}
	if want := []map[string]string{sent, withCursor}; !reflect.DeepEqual(queries, want) {
		t.Fatalf("requests: got %v, want %v", queries, want)
	}
}
