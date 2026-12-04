package langsmith_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/option"
)

// Every clone call inserts new examples, so a replay after a lost response
// would copy them all again. Datasets.Clone makes one attempt unless the call
// itself asks for retries.
func TestDatasetCloneDoesNotRetryByDefault(t *testing.T) {
	tests := []struct {
		name     string
		callOpts []option.RequestOption
		attempts int
	}{
		{name: "client retries are not used", attempts: 1},
		{name: "a per-call option still applies", callOpts: []option.RequestOption{option.WithMaxRetries(1)}, attempts: 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempts := 0
			client := langsmith.NewClient(
				option.WithAPIKey("My API Key"),
				option.WithTenantID("My Tenant ID"),
				option.WithMaxRetries(2),
				option.WithHTTPClient(&http.Client{
					Transport: &closureTransport{
						fn: func(req *http.Request) (*http.Response, error) {
							attempts++
							return &http.Response{
								StatusCode: http.StatusServiceUnavailable,
								Header:     http.Header{"Retry-After": []string{"0"}},
							}, nil
						},
					},
				}),
			)
			_, err := client.Datasets.Clone(context.Background(), langsmith.DatasetCloneParams{
				SourceDatasetID: langsmith.F("00000000-0000-0000-0000-000000000001"),
				TargetDatasetID: langsmith.F("00000000-0000-0000-0000-000000000002"),
			}, tt.callOpts...)
			if err == nil {
				t.Fatal("expected an error for a 503 response")
			}
			if attempts != tt.attempts {
				t.Errorf("expected %d attempts, got %d", tt.attempts, attempts)
			}
		})
	}
}
