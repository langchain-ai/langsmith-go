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

func TestEvaluatorListWithOptionalParams(t *testing.T) {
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
	_, err := client.Evaluators.List(context.TODO(), langsmith.EvaluatorListParams{
		ID:                      langsmith.F([]string{"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"}),
		DatasetID:               langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		EvaluatorID:             langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		IncludeBackfillProgress: langsmith.F(true),
		NameContains:            langsmith.F("name_contains"),
		SessionID:               langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		TagValueID:              langsmith.F([]string{"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e", "182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"}),
		Type:                    langsmith.F(langsmith.EvaluatorListParamsTypeSession),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestEvaluatorNewDecisionModelWithOptionalParams(t *testing.T) {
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
	_, err := client.Evaluators.NewDecisionModel(context.TODO(), langsmith.EvaluatorNewDecisionModelParams{
		DisplayName: langsmith.F("display_name"),
		Prompt:      langsmith.F([][]interface{}{{map[string]interface{}{}, map[string]interface{}{}}}),
		Questions: langsmith.F(map[string]langsmith.EvaluatorNewDecisionModelParamsQuestions{
			"foo": {
				Instructions: langsmith.F("instructions"),
				Type:         langsmith.F(langsmith.EvaluatorNewDecisionModelParamsQuestionsTypeNoul),
				Levels:       langsmith.F([]string{"string"}),
				No:           langsmith.F("no"),
				Options:      langsmith.F[langsmith.EvaluatorNewDecisionModelParamsQuestionsOptionsUnion](langsmith.EvaluatorNewDecisionModelParamsQuestionsOptionsArray([]string{"string"})),
				Yes:          langsmith.F("yes"),
			},
		}),
		BaseURL:    langsmith.F("base_url"),
		DatasetID:  langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		Filter:     langsmith.F("filter"),
		GroupBy:    langsmith.F(langsmith.EvaluatorNewDecisionModelParamsGroupByThreadID),
		MaxRetries: langsmith.F(int64(0)),
		Model:      langsmith.F("model"),
		ModelHeaders: langsmith.F(map[string]string{
			"foo": "string",
		}),
		PlaygroundSettingsID: langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		Provider:             langsmith.F(langsmith.EvaluatorNewDecisionModelParamsProviderTypesafe),
		SamplingRate:         langsmith.F(0.000000),
		SessionID:            langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		TemplateFormat:       langsmith.F(langsmith.EvaluatorNewDecisionModelParamsTemplateFormatMustache),
		TimeoutSeconds:       langsmith.F(int64(0)),
		VariableMapping: langsmith.F(map[string]string{
			"foo": "string",
		}),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestEvaluatorNewRuleWithOptionalParams(t *testing.T) {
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
	_, err := client.Evaluators.NewRule(context.TODO(), langsmith.EvaluatorNewRuleParams{
		DisplayName:                  langsmith.F("display_name"),
		SamplingRate:                 langsmith.F(0.000000),
		AddToAnnotationQueueID:       langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		AddToDatasetID:               langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		AddToDatasetPreferCorrection: langsmith.F(true),
		Alerts: langsmith.F([]langsmith.EvaluatorPagerdutyAlertParam{{
			RoutingKey: langsmith.F("routing_key"),
			Severity:   langsmith.F(langsmith.EvaluatorPagerdutyAlertSeverityCritical),
			Summary:    langsmith.F("summary"),
			Type:       langsmith.F(langsmith.EvaluatorPagerdutyAlertTypePagerduty),
		}}),
		BackfillFrom: langsmith.F(time.Now()),
		CodeEvaluators: langsmith.F([]langsmith.CodeEvaluatorTopLevelParam{{
			Code:                    langsmith.F("code"),
			AdvancedFeaturesEnabled: langsmith.F(true),
			CodeEvaluatorInput:      langsmith.F(langsmith.CodeEvaluatorTopLevelCodeEvaluatorInputThread),
			Language:                langsmith.F(langsmith.CodeEvaluatorTopLevelLanguagePython),
			RequireAttachments:      langsmith.F(true),
		}}),
		CreateAlignmentQueue: langsmith.F(true),
		DatasetID:            langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		EvaluatorID:          langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		EvaluatorVersion:     langsmith.F(int64(0)),
		Evaluators: langsmith.F([]langsmith.EvaluatorTopLevelParam{{
			Structured: langsmith.F(langsmith.EvaluatorTopLevelStructuredParam{
				HubRef: langsmith.F("hub_ref"),
				Model: langsmith.F(map[string]interface{}{
					"foo": "bar",
				}),
				PlaygroundSettingsID: langsmith.F("playground_settings_id"),
				Prompt:               langsmith.F([][]interface{}{{map[string]interface{}{}, map[string]interface{}{}}}),
				Schema: langsmith.F(map[string]interface{}{
					"foo": "bar",
				}),
				TemplateFormat: langsmith.F("template_format"),
				VariableMapping: langsmith.F(map[string]string{
					"foo": "string",
				}),
			}),
		}}),
		ExtendAnnotationQueueTraceRetention: langsmith.F(true),
		ExtendDatasetTraceRetention:         langsmith.F(true),
		ExtendEvaluatorTraceRetention:       langsmith.F(true),
		ExtendOnly:                          langsmith.F(true),
		ExtendWebhookTraceRetention:         langsmith.F(true),
		Filter:                              langsmith.F("filter"),
		GroupBy:                             langsmith.F(langsmith.EvaluatorNewRuleParamsGroupByThreadID),
		IncludeExtendedStats:                langsmith.F(true),
		IsEnabled:                           langsmith.F(true),
		IsTracingDisabled:                   langsmith.F(true),
		NumFewShotExamples:                  langsmith.F(int64(0)),
		SessionID:                           langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		SpendLimit: langsmith.F(langsmith.EvaluatorNewRuleParamsSpendLimit{
			LimitUsd: langsmith.F[langsmith.EvaluatorNewRuleParamsSpendLimitLimitUsdUnion](shared.UnionFloat(1.000000)),
			Window:   langsmith.F(langsmith.EvaluatorNewRuleParamsSpendLimitWindowWeekly),
		}),
		ThreadFilter:          langsmith.F("thread_filter"),
		TraceFilter:           langsmith.F("trace_filter"),
		TracerSessionIssueID:  langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		Transient:             langsmith.F(true),
		TreeFilter:            langsmith.F("tree_filter"),
		UseCorrectionsDataset: langsmith.F(true),
		Webhooks: langsmith.F([]langsmith.EvaluatorWebhookParam{{
			URL: langsmith.F("url"),
			Headers: langsmith.F(map[string]string{
				"foo": "string",
			}),
		}}),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestEvaluatorNewTrajectoryModelWithOptionalParams(t *testing.T) {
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
	_, err := client.Evaluators.NewTrajectoryModel(context.TODO(), langsmith.EvaluatorNewTrajectoryModelParams{
		DisplayName: langsmith.F("display_name"),
		Questions: langsmith.F(map[string]langsmith.EvaluatorNewTrajectoryModelParamsQuestions{
			"foo": {
				Instructions: langsmith.F("instructions"),
				Type:         langsmith.F(langsmith.EvaluatorNewTrajectoryModelParamsQuestionsTypeNoul),
				Levels:       langsmith.F([]string{"string"}),
				No:           langsmith.F("no"),
				Options:      langsmith.F[langsmith.EvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion](langsmith.EvaluatorNewTrajectoryModelParamsQuestionsOptionsArray([]string{"string"})),
				Yes:          langsmith.F("yes"),
			},
		}),
		SessionID:    langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		Filter:       langsmith.F("filter"),
		SamplingRate: langsmith.F(0.000000),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}

func TestEvaluatorListV2WithOptionalParams(t *testing.T) {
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
	_, err := client.Evaluators.ListV2(context.TODO(), langsmith.EvaluatorListV2Params{
		ID:                      langsmith.F([]string{"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"}),
		Cursor:                  langsmith.F("cursor"),
		DatasetID:               langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		EvaluatorID:             langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		IncludeBackfillProgress: langsmith.F(true),
		NameContains:            langsmith.F("name_contains"),
		PageSize:                langsmith.F(int64(1)),
		ProjectID:               langsmith.F("182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"),
		TagValueID:              langsmith.F([]string{"182bd5e5-6e1a-4fe4-a799-aa6d9a6ab26e"}),
		Type:                    langsmith.F(langsmith.EvaluatorListV2ParamsTypeProject),
	})
	if err != nil {
		var apierr *langsmith.Error
		if errors.As(err, &apierr) {
			t.Log(string(apierr.DumpRequest(true)))
		}
		t.Fatalf("err should be nil: %s", err.Error())
	}
}
