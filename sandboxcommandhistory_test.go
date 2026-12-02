// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/internal/testutil"
	"github.com/langchain-ai/langsmith-go/option"
)

func TestSandboxCommandHistoryGet(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := langsmith.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
		option.WithTenantID("My Tenant ID"),
	)
	_, err := client.Sandboxes.CommandHistory.Get(
		context.TODO(),
		"sandbox_id",
		"command_id",
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestSandboxCommandHistoryQueryWithOptionalParams(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := langsmith.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
		option.WithTenantID("My Tenant ID"),
	)
	_, err := client.Sandboxes.CommandHistory.Query(
		context.TODO(),
		"sandbox_id",
		langsmith.SandboxCommandHistoryQueryParams{
			Cursor: langsmith.F("cursor"),
			Filters: langsmith.F(langsmith.SandboxCommandHistoryQueryParamsFilters{
				SearchContains: langsmith.F("search_contains"),
				StartedAfter:   langsmith.F(time.Now()),
				StartedBefore:  langsmith.F(time.Now()),
				Status:         langsmith.F([]langsmith.SandboxCommandHistoryQueryParamsFiltersStatus{langsmith.SandboxCommandHistoryQueryParamsFiltersStatusRunning}),
				Transport:      langsmith.F([]langsmith.SandboxCommandHistoryQueryParamsFiltersTransport{langsmith.SandboxCommandHistoryQueryParamsFiltersTransportHTTP}),
			}),
			PageSize: langsmith.F(int64(0)),
			Since:    langsmith.F("since"),
		},
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestSandboxCommandHistoryGetOutputWithOptionalParams(t *testing.T) {
	t.Skip("Mock server tests are disabled")
	baseURL := "http://localhost:4010"
	if envURL, ok := os.LookupEnv("TEST_API_BASE_URL"); ok {
		baseURL = envURL
	}
	if !testutil.CheckTestServer(t, baseURL) {
		return
	}
	client := langsmith.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey("My API Key"),
		option.WithTenantID("My Tenant ID"),
	)
	_, err := client.Sandboxes.CommandHistory.GetOutput(
		context.TODO(),
		"sandbox_id",
		"command_id",
		langsmith.SandboxCommandHistoryGetOutputParams{
			Cursor:             langsmith.F("cursor"),
			MaxBytesPerStream:  langsmith.F(int64(0)),
			MaxEventsPerStream: langsmith.F(int64(0)),
		},
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
