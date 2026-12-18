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

func TestAnnotationQueueItemNewWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.New(
		context.TODO(),
		"queue_id",
		langsmith.AnnotationQueueItemNewParams{
			ExtendTraceRetention: langsmith.F(true),
			Items: langsmith.F([]langsmith.AnnotationQueueItemNewParamsItem{{
				ItemType:                langsmith.F(langsmith.AnnotationQueueItemNewParamsItemsItemTypeRun),
				ProjectID:               langsmith.F("project_id"),
				RunID:                   langsmith.F("run_id"),
				SessionID:               langsmith.F("session_id"),
				SourceProposedExampleID: langsmith.F("source_proposed_example_id"),
				StartTime:               langsmith.F(time.Now()),
				ThreadID:                langsmith.F("thread_id"),
			}}),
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

func TestAnnotationQueueItemUpdateWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.Update(
		context.TODO(),
		"queue_id",
		"item_id",
		langsmith.AnnotationQueueItemUpdateParams{
			AddedAt:          langsmith.F(time.Now()),
			LastReviewedTime: langsmith.F(time.Now()),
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

func TestAnnotationQueueItemListWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.List(
		context.TODO(),
		"queue_id",
		langsmith.AnnotationQueueItemListParams{
			Status:            langsmith.F(langsmith.AnnotationQueueItemListParamsStatusOpen),
			Agreement:         langsmith.F(langsmith.AnnotationQueueItemListParamsAgreementDisagreed),
			Cursor:            langsmith.F("cursor"),
			Direction:         langsmith.F(langsmith.AnnotationQueueItemListParamsDirectionForward),
			HasUnresolvedKeys: langsmith.F(true),
			ItemType:          langsmith.F(langsmith.AnnotationQueueItemListParamsItemTypeRun),
			MaxStartTime:      langsmith.F(time.Now()),
			MinStartTime:      langsmith.F(time.Now()),
			PageSize:          langsmith.F(int64(0)),
			SourceRuleID:      langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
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

func TestAnnotationQueueItemClearFinal(t *testing.T) {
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
	err := client.AnnotationQueues.Items.ClearFinal(
		context.TODO(),
		"queue_id",
		"item_id",
		"key",
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestAnnotationQueueItemNewStatusWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.NewStatus(
		context.TODO(),
		"queue_item_id",
		langsmith.AnnotationQueueItemNewStatusParams{
			OverrideAddedAt: langsmith.F("override_added_at"),
			Status:          langsmith.F(langsmith.AnnotationQueueItemNewStatusParamsStatusViewed),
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

func TestAnnotationQueueItemDeleteAllWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.DeleteAll(
		context.TODO(),
		"queue_id",
		langsmith.AnnotationQueueItemDeleteAllParams{
			ItemIDs: langsmith.F([]string{"string"}),
			RunIDs:  langsmith.F([]string{"string"}),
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

func TestAnnotationQueueItemGetCountWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.GetCount(
		context.TODO(),
		"queue_id",
		langsmith.AnnotationQueueItemGetCountParams{
			Status:            langsmith.F("status"),
			Agreement:         langsmith.F(langsmith.AnnotationQueueItemGetCountParamsAgreementDisagreed),
			EndTime:           langsmith.F("end_time"),
			HasUnresolvedKeys: langsmith.F(true),
			MaxStartTime:      langsmith.F(time.Now()),
			MinStartTime:      langsmith.F(time.Now()),
			SourceRuleID:      langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
			StartTime:         langsmith.F("start_time"),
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

func TestAnnotationQueueItemGetPlacement(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.GetPlacement(
		context.TODO(),
		"queue_id",
		"item_id",
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestAnnotationQueueItemGetReviews(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.GetReviews(
		context.TODO(),
		"queue_id",
		"item_id",
	)
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestAnnotationQueueItemSetFinalWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.SetFinal(
		context.TODO(),
		"queue_id",
		"item_id",
		"key",
		langsmith.AnnotationQueueItemSetFinalParams{
			Score:  langsmith.F(0.000000),
			Value:  langsmith.F("value"),
			Values: langsmith.F([]string{"string"}),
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

func TestAnnotationQueueItemSetReviewWithOptionalParams(t *testing.T) {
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
	_, err := client.AnnotationQueues.Items.SetReview(
		context.TODO(),
		"queue_id",
		"item_id",
		"key",
		langsmith.AnnotationQueueItemSetReviewParams{
			Score:  langsmith.F(0.000000),
			Value:  langsmith.F("value"),
			Values: langsmith.F([]string{"string"}),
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
