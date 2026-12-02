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

func TestSandboxNetworkLogGet(t *testing.T) {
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
	_, err := client.Sandboxes.NetworkLogs.Get(
		context.TODO(),
		"sandbox_id",
		"activity_id",
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestSandboxNetworkLogQueryWithOptionalParams(t *testing.T) {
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
	_, err := client.Sandboxes.NetworkLogs.Query(
		context.TODO(),
		"sandbox_id",
		langsmith.SandboxNetworkLogQueryParams{
			AuthVerdicts:     langsmith.F([]string{"string"}),
			Cursor:           langsmith.F("cursor"),
			Destination:      langsmith.F("destination"),
			DestinationPorts: langsmith.F([]int64{int64(0)}),
			Directions:       langsmith.F([]string{"string"}),
			From:             langsmith.F(time.Now()),
			HTTPStatuses:     langsmith.F([]int64{int64(0)}),
			Methods:          langsmith.F([]string{"string"}),
			Outcomes:         langsmith.F([]string{"string"}),
			PageSize:         langsmith.F(int64(0)),
			ParentActivityID: langsmith.F("parent_activity_id"),
			PolicyVerdicts:   langsmith.F([]string{"string"}),
			Protocols:        langsmith.F([]string{"string"}),
			Search:           langsmith.F("search"),
			ServicePorts:     langsmith.F([]int64{int64(0)}),
			Since:            langsmith.F("since"),
			Sources:          langsmith.F([]string{"string"}),
			To:               langsmith.F(time.Now()),
			Visibility:       langsmith.F([]string{"string"}),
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
