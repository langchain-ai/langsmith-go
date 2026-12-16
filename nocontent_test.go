package langsmith_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/option"
)

// Methods generated when a delete returned a body must still succeed once the
// API answers 204 with no body.
func TestDeleteAcceptsNoContent(t *testing.T) {
	for name, contentType := range map[string]string{"no content type": "", "json content type": "application/json"} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if contentType != "" {
					w.Header().Set("Content-Type", contentType)
				}
				w.WriteHeader(http.StatusNoContent)
			}))
			t.Cleanup(srv.Close)
			client := langsmith.NewClient(option.WithBaseURL(srv.URL), option.WithAPIKey("key"), option.WithMaxRetries(0))
			res, err := client.Feedback.Delete(context.Background(), "0190a5b4-1c2d-7e3f-8a9b-0c1d2e3f4a5b")
			if err != nil {
				t.Fatalf("Delete with 204: %v", err)
			}
			if res == nil {
				t.Fatal("Delete returned a nil result; want an empty one")
			}
		})
	}
}
