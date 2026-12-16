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

func TestFleetThreadNewWithOptionalParams(t *testing.T) {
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
	_, err := client.Fleet.Threads.New(context.TODO(), langsmith.FleetThreadNewParams{
		AgentID:  langsmith.F("11111111-1111-1111-1111-111111111111"),
		IfExists: langsmith.F(langsmith.FleetThreadNewParamsIfExistsDoNothing),
		Metadata: langsmith.F(map[string]interface{}{
			"foo": "bar",
		}),
		Options: langsmith.F(langsmith.FleetThreadNewParamsOptions{
			ShouldProvisionSandbox: langsmith.F(true),
			TestRun:                langsmith.F(true),
		}),
		ThreadID: langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestFleetThreadGetWithOptionalParams(t *testing.T) {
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
	_, err := client.Fleet.Threads.Get(
		context.TODO(),
		"thread_id",
		langsmith.FleetThreadGetParams{
			Include: langsmith.F([]langsmith.FleetThreadGetParamsInclude{langsmith.FleetThreadGetParamsIncludeAgent}),
			Select:  langsmith.F([]string{"string"}),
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

func TestFleetThreadUpdateWithOptionalParams(t *testing.T) {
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
	_, err := client.Fleet.Threads.Update(
		context.TODO(),
		"thread_id",
		langsmith.FleetThreadUpdateParams{
			Metadata: langsmith.F(langsmith.FleetThreadUpdateParamsMetadata{
				IsPinned:           langsmith.F(true),
				IsTestRun:          langsmith.F(true),
				ReadStatus:         langsmith.F(true),
				SandboxRecreatedAt: langsmith.F(time.Now()),
			}),
			Title: langsmith.F("title"),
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

func TestFleetThreadListWithOptionalParams(t *testing.T) {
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
	_, err := client.Fleet.Threads.List(context.TODO(), langsmith.FleetThreadListParams{
		AgentID:  langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		Cursor:   langsmith.F("cursor"),
		Include:  langsmith.F([]langsmith.FleetThreadListParamsInclude{langsmith.FleetThreadListParamsIncludeAgent}),
		IsPinned: langsmith.F(true),
		PageSize: langsmith.F(int64(0)),
		Status:   langsmith.F(langsmith.FleetThreadListParamsStatusIdle),
		TestRun:  langsmith.F(true),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestFleetThreadActivateSandbox(t *testing.T) {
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
	_, err := client.Fleet.Threads.ActivateSandbox(context.TODO(), "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
