package langsmith_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/option"
)

// The repo delete endpoint returns 200 with a JSON body today and will return
// 204 No Content; Repos.Delete has to succeed on both, and on a 200 with no
// body, and return an empty object rather than null.
func TestRepoDeleteAcceptsJSONAndNoContent(t *testing.T) {
	tests := []struct {
		name  string
		write func(w http.ResponseWriter)
	}{
		{
			name: "200 with JSON",
			write: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte(`{}`))
			},
		},
		{
			name: "204 No Content",
			write: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusNoContent)
			},
		},
		{
			name: "200 with no body",
			write: func(w http.ResponseWriter) {
				w.WriteHeader(http.StatusOK)
			},
		},
		{
			name: "chunked 200 with no body",
			write: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
			},
		},
		{
			name: "chunked 200 with JSON",
			write: func(w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				_, _ = w.Write([]byte(`{}`))
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodDelete || r.URL.Path != "/api/v1/repos/owner/repo" {
					http.Error(w, "unexpected request", http.StatusBadRequest)
					return
				}
				tt.write(w)
			}))
			defer srv.Close()

			client := langsmith.NewClient(
				option.WithBaseURL(srv.URL),
				option.WithAPIKey("test-api-key"),
				option.WithMaxRetries(0),
			)
			res, err := client.Repos.Delete(context.Background(), "owner", "repo")
			if err != nil {
				t.Fatalf("Repos.Delete: %v", err)
			}
			got, err := json.Marshal(res)
			if err != nil {
				t.Fatalf("marshal result: %v", err)
			}
			if string(got) != "{}" {
				t.Fatalf("result = %s, want {}", got)
			}
		})
	}
}

// A response from a custom transport that leaves ContentLength at zero still
// decodes its body rather than being treated as empty.
func TestNoContentKeepsBodyWithUnsetLength(t *testing.T) {
	client := langsmith.NewClient(
		option.WithBaseURL("https://example.com"),
		option.WithAPIKey("test-api-key"),
		option.WithMaxRetries(0),
		option.WithHTTPClient(&http.Client{Transport: &closureTransport{
			fn: func(*http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     http.Header{"Content-Type": {"application/json"}},
					Body:       io.NopCloser(strings.NewReader(`{"id":"kept"}`)),
				}, nil
			},
		}}),
	)
	var got map[string]any
	if err := client.Get(context.Background(), "api/v1/thing", nil, &got); err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got["id"] != "kept" {
		t.Fatalf("body = %v, want id kept", got)
	}
}

// Raw destinations get a 204 or empty 200 exactly as sent, not a substituted
// JSON body.
func TestNoContentKeepsRawResponses(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
			}))
			defer srv.Close()

			client := langsmith.NewClient(
				option.WithBaseURL(srv.URL),
				option.WithAPIKey("test-api-key"),
				option.WithMaxRetries(0),
			)

			got := []byte("unset")
			if err := client.Get(context.Background(), "api/v1/file", nil, &got); err != nil {
				t.Fatalf("Get into []byte: %v", err)
			}
			if len(got) != 0 {
				t.Fatalf("[]byte body = %q, want empty", got)
			}

			var res *http.Response
			if _, err := client.Repos.Delete(context.Background(), "owner", "repo", option.WithResponseBodyInto(&res)); err != nil {
				t.Fatalf("Repos.Delete into *http.Response: %v", err)
			}
			body, err := io.ReadAll(res.Body)
			_ = res.Body.Close()
			if err != nil {
				t.Fatalf("reading raw body: %v", err)
			}
			if len(body) != 0 {
				t.Fatalf("raw body = %q, want empty", body)
			}
		})
	}
}
