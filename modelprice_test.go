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
	"github.com/langchain-ai/langsmith-go/shared"
)

func TestModelPriceNewWithOptionalParams(t *testing.T) {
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
	_, err := client.ModelPrices.New(context.TODO(), langsmith.ModelPriceNewParams{
		CompletionCost: langsmith.F[langsmith.ModelPriceNewParamsCompletionCostUnion](shared.UnionString("0.000008")),
		Name:           langsmith.F("gpt-4o (negotiated rate)"),
		PromptCost:     langsmith.F[langsmith.ModelPriceNewParamsPromptCostUnion](shared.UnionString("0.000002")),
		CompletionCostDetails: langsmith.F(map[string]langsmith.ModelPriceNewParamsCompletionCostDetailsUnion{
			"foo": shared.UnionFloat(0.000000),
		}),
		MatchPath:     langsmith.F([]string{"string"}),
		MatchPattern:  langsmith.F("^gpt-4o$"),
		ModelConfigID: langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		PromptCostDetails: langsmith.F(map[string]langsmith.ModelPriceNewParamsPromptCostDetailsUnion{
			"cache_read": shared.UnionString("0.000001"),
		}),
		PromptTokensAbove: langsmith.F(int64(0)),
		Provider:          langsmith.F("openai"),
		StartTime:         langsmith.F(time.Now()),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestModelPriceGet(t *testing.T) {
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
	_, err := client.ModelPrices.Get(context.TODO(), "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestModelPriceUpdateWithOptionalParams(t *testing.T) {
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
	_, err := client.ModelPrices.Update(
		context.TODO(),
		"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e",
		langsmith.ModelPriceUpdateParams{
			CompletionCost: langsmith.F[langsmith.ModelPriceUpdateParamsCompletionCostUnion](shared.UnionString("0.000008")),
			Name:           langsmith.F("gpt-4o (negotiated rate)"),
			PromptCost:     langsmith.F[langsmith.ModelPriceUpdateParamsPromptCostUnion](shared.UnionString("0.000002")),
			CompletionCostDetails: langsmith.F(map[string]langsmith.ModelPriceUpdateParamsCompletionCostDetailsUnion{
				"foo": shared.UnionFloat(0.000000),
			}),
			MatchPath:     langsmith.F([]string{"string"}),
			MatchPattern:  langsmith.F("^gpt-4o$"),
			ModelConfigID: langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
			PromptCostDetails: langsmith.F(map[string]langsmith.ModelPriceUpdateParamsPromptCostDetailsUnion{
				"cache_read": shared.UnionString("0.000001"),
			}),
			PromptTokensAbove: langsmith.F(int64(0)),
			Provider:          langsmith.F("openai"),
			StartTime:         langsmith.F(time.Now()),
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

func TestModelPriceListWithOptionalParams(t *testing.T) {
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
	_, err := client.ModelPrices.List(context.TODO(), langsmith.ModelPriceListParams{
		Cursor:        langsmith.F("cursor"),
		ModelConfigID: langsmith.F([]string{"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"}),
		PageSize:      langsmith.F(int64(1)),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestModelPriceDelete(t *testing.T) {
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
	err := client.ModelPrices.Delete(context.TODO(), "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e")
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
