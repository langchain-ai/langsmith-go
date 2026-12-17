// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// EvaluatorService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewEvaluatorService] method instead.
type EvaluatorService struct {
	Options []option.RequestOption
}

// NewEvaluatorService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewEvaluatorService(opts ...option.RequestOption) (r *EvaluatorService) {
	r = &EvaluatorService{}
	r.Options = opts
	return
}

// List run rules. Supplied filters are combined; a rule must match all of them.
//
// Deprecated: use GET /api/v2/runs/rules, which returns cursor-paginated results.
//
// Deprecated: Use ListV2 instead, which calls GET /api/v2/runs/rules and returns
// cursor-paginated results. Will be removed on Apr 1, 2027.
func (r *EvaluatorService) List(ctx context.Context, query EvaluatorListParams, opts ...option.RequestOption) (res *[]Evaluator, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/runs/rules"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Create a decision-model evaluator (Jev, SemIf or OpenAI Decisions) from its
// prompt and questions, and attach it to a project or dataset. Each question's key
// becomes a feedback key.
func (r *EvaluatorService) NewDecisionModel(ctx context.Context, body EvaluatorNewDecisionModelParams, opts ...option.RequestOption) (res *Evaluator, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/runs/rules/decision-models"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Create a run rule (automation) on a tracing project or dataset.
//
// The rule picks runs by filter and sampling rate, then evaluates them, adds them
// to an annotation queue or dataset, or sends them to webhooks. Set exactly one of
// session_id and dataset_id. Requires the rules:create permission.
func (r *EvaluatorService) NewRule(ctx context.Context, body EvaluatorNewRuleParams, opts ...option.RequestOption) (res *Evaluator, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/runs/rules"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Create a raven-1 trajectory model evaluator from its questions, and attach it to
// a project to evaluate each thread's trajectory once the thread goes idle. Each
// question's key becomes a feedback key. Requires an organization admin to turn on
// raven-1.
func (r *EvaluatorService) NewTrajectoryModel(ctx context.Context, body EvaluatorNewTrajectoryModelParams, opts ...option.RequestOption) (res *Evaluator, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/runs/rules/trajectory-models"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// List workspace rules in descending updated_at and id order. Filters combine with
// AND. Pass next_cursor unchanged with the same filters to continue; concurrent
// changes can affect later pages.
func (r *EvaluatorService) ListV2(ctx context.Context, query EvaluatorListV2Params, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[Rule], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v2/runs/rules"
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodGet, path, query, &res, opts...)
	if err != nil {
		return nil, err
	}
	err = cfg.Execute()
	if err != nil {
		return nil, err
	}
	res.SetPageConfig(cfg, raw)
	return res, nil
}

// List workspace rules in descending updated_at and id order. Filters combine with
// AND. Pass next_cursor unchanged with the same filters to continue; concurrent
// changes can affect later pages.
func (r *EvaluatorService) ListV2AutoPaging(ctx context.Context, query EvaluatorListV2Params, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[Rule] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.ListV2(ctx, query, opts...))
}

type CodeEvaluatorTopLevel struct {
	Code                    string `json:"code" api:"required"`
	AdvancedFeaturesEnabled bool   `json:"advanced_features_enabled"`
	// Input provided to a code evaluator.
	CodeEvaluatorInput CodeEvaluatorTopLevelCodeEvaluatorInput `json:"code_evaluator_input" api:"nullable"`
	Language           CodeEvaluatorTopLevelLanguage           `json:"language" api:"nullable"`
	RequireAttachments bool                                    `json:"require_attachments"`
	JSON               codeEvaluatorTopLevelJSON               `json:"-"`
}

// codeEvaluatorTopLevelJSON contains the JSON metadata for the struct
// [CodeEvaluatorTopLevel]
type codeEvaluatorTopLevelJSON struct {
	Code                    apijson.Field
	AdvancedFeaturesEnabled apijson.Field
	CodeEvaluatorInput      apijson.Field
	Language                apijson.Field
	RequireAttachments      apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *CodeEvaluatorTopLevel) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r codeEvaluatorTopLevelJSON) RawJSON() string {
	return r.raw
}

// Input provided to a code evaluator.
type CodeEvaluatorTopLevelCodeEvaluatorInput string

const (
	CodeEvaluatorTopLevelCodeEvaluatorInputThread           CodeEvaluatorTopLevelCodeEvaluatorInput = "thread"
	CodeEvaluatorTopLevelCodeEvaluatorInputAllMessages      CodeEvaluatorTopLevelCodeEvaluatorInput = "all_messages"
	CodeEvaluatorTopLevelCodeEvaluatorInputHumanAIPairs     CodeEvaluatorTopLevelCodeEvaluatorInput = "human_ai_pairs"
	CodeEvaluatorTopLevelCodeEvaluatorInputFirstHumanLastAI CodeEvaluatorTopLevelCodeEvaluatorInput = "first_human_last_ai"
	CodeEvaluatorTopLevelCodeEvaluatorInputTrajectory       CodeEvaluatorTopLevelCodeEvaluatorInput = "trajectory"
)

func (r CodeEvaluatorTopLevelCodeEvaluatorInput) IsKnown() bool {
	switch r {
	case CodeEvaluatorTopLevelCodeEvaluatorInputThread, CodeEvaluatorTopLevelCodeEvaluatorInputAllMessages, CodeEvaluatorTopLevelCodeEvaluatorInputHumanAIPairs, CodeEvaluatorTopLevelCodeEvaluatorInputFirstHumanLastAI, CodeEvaluatorTopLevelCodeEvaluatorInputTrajectory:
		return true
	}
	return false
}

type CodeEvaluatorTopLevelLanguage string

const (
	CodeEvaluatorTopLevelLanguagePython     CodeEvaluatorTopLevelLanguage = "python"
	CodeEvaluatorTopLevelLanguageJavascript CodeEvaluatorTopLevelLanguage = "javascript"
)

func (r CodeEvaluatorTopLevelLanguage) IsKnown() bool {
	switch r {
	case CodeEvaluatorTopLevelLanguagePython, CodeEvaluatorTopLevelLanguageJavascript:
		return true
	}
	return false
}

type CodeEvaluatorTopLevelParam struct {
	Code                    param.Field[string] `json:"code" api:"required"`
	AdvancedFeaturesEnabled param.Field[bool]   `json:"advanced_features_enabled"`
	// Input provided to a code evaluator.
	CodeEvaluatorInput param.Field[CodeEvaluatorTopLevelCodeEvaluatorInput] `json:"code_evaluator_input"`
	Language           param.Field[CodeEvaluatorTopLevelLanguage]           `json:"language"`
	RequireAttachments param.Field[bool]                                    `json:"require_attachments"`
}

func (r CodeEvaluatorTopLevelParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Run rules schema.
type Evaluator struct {
	ID                           string                    `json:"id" api:"required" format:"uuid"`
	CreatedAt                    time.Time                 `json:"created_at" api:"required" format:"date-time"`
	DisplayName                  string                    `json:"display_name" api:"required"`
	EvaluatorVersion             int64                     `json:"evaluator_version" api:"required"`
	SamplingRate                 float64                   `json:"sampling_rate" api:"required"`
	TenantID                     string                    `json:"tenant_id" api:"required" format:"uuid"`
	UpdatedAt                    time.Time                 `json:"updated_at" api:"required" format:"date-time"`
	Webhooks                     []EvaluatorWebhook        `json:"webhooks" api:"required,nullable"`
	AddToAnnotationQueueID       string                    `json:"add_to_annotation_queue_id" api:"nullable" format:"uuid"`
	AddToAnnotationQueueName     string                    `json:"add_to_annotation_queue_name" api:"nullable"`
	AddToDatasetID               string                    `json:"add_to_dataset_id" api:"nullable" format:"uuid"`
	AddToDatasetName             string                    `json:"add_to_dataset_name" api:"nullable"`
	AddToDatasetPreferCorrection bool                      `json:"add_to_dataset_prefer_correction"`
	Alerts                       []EvaluatorPagerdutyAlert `json:"alerts" api:"nullable"`
	AlignmentAnnotationQueueID   string                    `json:"alignment_annotation_queue_id" api:"nullable" format:"uuid"`
	BackfillCompletedAt          time.Time                 `json:"backfill_completed_at" api:"nullable" format:"date-time"`
	BackfillError                string                    `json:"backfill_error" api:"nullable"`
	BackfillFrom                 time.Time                 `json:"backfill_from" api:"nullable" format:"date-time"`
	BackfillID                   string                    `json:"backfill_id" api:"nullable" format:"uuid"`
	BackfillProgress             float64                   `json:"backfill_progress" api:"nullable"`
	BackfillStatus               string                    `json:"backfill_status" api:"nullable"`
	CodeEvaluators               []CodeEvaluatorTopLevel   `json:"code_evaluators" api:"nullable"`
	CorrectionsDatasetID         string                    `json:"corrections_dataset_id" api:"nullable" format:"uuid"`
	DatasetID                    string                    `json:"dataset_id" api:"nullable" format:"uuid"`
	DatasetName                  string                    `json:"dataset_name" api:"nullable"`
	DisabledReason               string                    `json:"disabled_reason" api:"nullable"`
	// spend_limit if set; otherwise the organization's default evaluator spend limit,
	// once the rule has made its first evaluator call.
	EffectiveSpendLimit                 EvaluatorEffectiveSpendLimit `json:"effective_spend_limit" api:"nullable"`
	EvaluatorID                         string                       `json:"evaluator_id" api:"nullable" format:"uuid"`
	EvaluatorName                       string                       `json:"evaluator_name" api:"nullable"`
	EvaluatorType                       string                       `json:"evaluator_type" api:"nullable"`
	Evaluators                          []EvaluatorTopLevel          `json:"evaluators" api:"nullable"`
	ExtendAnnotationQueueTraceRetention bool                         `json:"extend_annotation_queue_trace_retention" api:"nullable"`
	ExtendDatasetTraceRetention         bool                         `json:"extend_dataset_trace_retention" api:"nullable"`
	ExtendEvaluatorTraceRetention       bool                         `json:"extend_evaluator_trace_retention" api:"nullable"`
	ExtendOnly                          bool                         `json:"extend_only"`
	ExtendWebhookTraceRetention         bool                         `json:"extend_webhook_trace_retention" api:"nullable"`
	Filter                              string                       `json:"filter" api:"nullable"`
	GroupBy                             EvaluatorGroupBy             `json:"group_by" api:"nullable"`
	IncludeExtendedStats                bool                         `json:"include_extended_stats"`
	IsEnabled                           bool                         `json:"is_enabled"`
	IsManagedEvaluator                  bool                         `json:"is_managed_evaluator"`
	IsTracingDisabled                   bool                         `json:"is_tracing_disabled"`
	NumFewShotExamples                  int64                        `json:"num_few_shot_examples" api:"nullable"`
	SessionID                           string                       `json:"session_id" api:"nullable" format:"uuid"`
	SessionName                         string                       `json:"session_name" api:"nullable"`
	SpendLimit                          EvaluatorSpendLimit          `json:"spend_limit" api:"nullable"`
	SpendUsd                            float64                      `json:"spend_usd" api:"nullable"`
	ThreadFilter                        string                       `json:"thread_filter" api:"nullable"`
	TraceCount                          int64                        `json:"trace_count" api:"nullable"`
	TraceFilter                         string                       `json:"trace_filter" api:"nullable"`
	Transient                           bool                         `json:"transient"`
	TreeFilter                          string                       `json:"tree_filter" api:"nullable"`
	UseCorrectionsDataset               bool                         `json:"use_corrections_dataset"`
	JSON                                evaluatorJSON                `json:"-"`
}

// evaluatorJSON contains the JSON metadata for the struct [Evaluator]
type evaluatorJSON struct {
	ID                                  apijson.Field
	CreatedAt                           apijson.Field
	DisplayName                         apijson.Field
	EvaluatorVersion                    apijson.Field
	SamplingRate                        apijson.Field
	TenantID                            apijson.Field
	UpdatedAt                           apijson.Field
	Webhooks                            apijson.Field
	AddToAnnotationQueueID              apijson.Field
	AddToAnnotationQueueName            apijson.Field
	AddToDatasetID                      apijson.Field
	AddToDatasetName                    apijson.Field
	AddToDatasetPreferCorrection        apijson.Field
	Alerts                              apijson.Field
	AlignmentAnnotationQueueID          apijson.Field
	BackfillCompletedAt                 apijson.Field
	BackfillError                       apijson.Field
	BackfillFrom                        apijson.Field
	BackfillID                          apijson.Field
	BackfillProgress                    apijson.Field
	BackfillStatus                      apijson.Field
	CodeEvaluators                      apijson.Field
	CorrectionsDatasetID                apijson.Field
	DatasetID                           apijson.Field
	DatasetName                         apijson.Field
	DisabledReason                      apijson.Field
	EffectiveSpendLimit                 apijson.Field
	EvaluatorID                         apijson.Field
	EvaluatorName                       apijson.Field
	EvaluatorType                       apijson.Field
	Evaluators                          apijson.Field
	ExtendAnnotationQueueTraceRetention apijson.Field
	ExtendDatasetTraceRetention         apijson.Field
	ExtendEvaluatorTraceRetention       apijson.Field
	ExtendOnly                          apijson.Field
	ExtendWebhookTraceRetention         apijson.Field
	Filter                              apijson.Field
	GroupBy                             apijson.Field
	IncludeExtendedStats                apijson.Field
	IsEnabled                           apijson.Field
	IsManagedEvaluator                  apijson.Field
	IsTracingDisabled                   apijson.Field
	NumFewShotExamples                  apijson.Field
	SessionID                           apijson.Field
	SessionName                         apijson.Field
	SpendLimit                          apijson.Field
	SpendUsd                            apijson.Field
	ThreadFilter                        apijson.Field
	TraceCount                          apijson.Field
	TraceFilter                         apijson.Field
	Transient                           apijson.Field
	TreeFilter                          apijson.Field
	UseCorrectionsDataset               apijson.Field
	raw                                 string
	ExtraFields                         map[string]apijson.Field
}

func (r *Evaluator) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorJSON) RawJSON() string {
	return r.raw
}

// spend_limit if set; otherwise the organization's default evaluator spend limit,
// once the rule has made its first evaluator call.
type EvaluatorEffectiveSpendLimit struct {
	LimitUsd string                             `json:"limit_usd" api:"required"`
	Window   EvaluatorEffectiveSpendLimitWindow `json:"window" api:"required"`
	JSON     evaluatorEffectiveSpendLimitJSON   `json:"-"`
}

// evaluatorEffectiveSpendLimitJSON contains the JSON metadata for the struct
// [EvaluatorEffectiveSpendLimit]
type evaluatorEffectiveSpendLimitJSON struct {
	LimitUsd    apijson.Field
	Window      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EvaluatorEffectiveSpendLimit) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorEffectiveSpendLimitJSON) RawJSON() string {
	return r.raw
}

type EvaluatorEffectiveSpendLimitWindow string

const (
	EvaluatorEffectiveSpendLimitWindowWeekly EvaluatorEffectiveSpendLimitWindow = "weekly"
)

func (r EvaluatorEffectiveSpendLimitWindow) IsKnown() bool {
	switch r {
	case EvaluatorEffectiveSpendLimitWindowWeekly:
		return true
	}
	return false
}

type EvaluatorGroupBy string

const (
	EvaluatorGroupByThreadID     EvaluatorGroupBy = "thread_id"
	EvaluatorGroupByTrajectoryID EvaluatorGroupBy = "trajectory_id"
)

func (r EvaluatorGroupBy) IsKnown() bool {
	switch r {
	case EvaluatorGroupByThreadID, EvaluatorGroupByTrajectoryID:
		return true
	}
	return false
}

type EvaluatorSpendLimit struct {
	LimitUsd string                    `json:"limit_usd" api:"required"`
	Window   EvaluatorSpendLimitWindow `json:"window" api:"required"`
	JSON     evaluatorSpendLimitJSON   `json:"-"`
}

// evaluatorSpendLimitJSON contains the JSON metadata for the struct
// [EvaluatorSpendLimit]
type evaluatorSpendLimitJSON struct {
	LimitUsd    apijson.Field
	Window      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EvaluatorSpendLimit) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorSpendLimitJSON) RawJSON() string {
	return r.raw
}

type EvaluatorSpendLimitWindow string

const (
	EvaluatorSpendLimitWindowWeekly EvaluatorSpendLimitWindow = "weekly"
)

func (r EvaluatorSpendLimitWindow) IsKnown() bool {
	switch r {
	case EvaluatorSpendLimitWindowWeekly:
		return true
	}
	return false
}

type EvaluatorPagerdutyAlert struct {
	RoutingKey string `json:"routing_key" api:"required"`
	// Enum for severity.
	Severity EvaluatorPagerdutyAlertSeverity `json:"severity" api:"nullable"`
	Summary  string                          `json:"summary" api:"nullable"`
	// Enum for alert types.
	Type EvaluatorPagerdutyAlertType `json:"type" api:"nullable"`
	JSON evaluatorPagerdutyAlertJSON `json:"-"`
}

// evaluatorPagerdutyAlertJSON contains the JSON metadata for the struct
// [EvaluatorPagerdutyAlert]
type evaluatorPagerdutyAlertJSON struct {
	RoutingKey  apijson.Field
	Severity    apijson.Field
	Summary     apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EvaluatorPagerdutyAlert) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorPagerdutyAlertJSON) RawJSON() string {
	return r.raw
}

// Enum for severity.
type EvaluatorPagerdutyAlertSeverity string

const (
	EvaluatorPagerdutyAlertSeverityCritical EvaluatorPagerdutyAlertSeverity = "critical"
	EvaluatorPagerdutyAlertSeverityWarning  EvaluatorPagerdutyAlertSeverity = "warning"
	EvaluatorPagerdutyAlertSeverityError    EvaluatorPagerdutyAlertSeverity = "error"
	EvaluatorPagerdutyAlertSeverityInfo     EvaluatorPagerdutyAlertSeverity = "info"
)

func (r EvaluatorPagerdutyAlertSeverity) IsKnown() bool {
	switch r {
	case EvaluatorPagerdutyAlertSeverityCritical, EvaluatorPagerdutyAlertSeverityWarning, EvaluatorPagerdutyAlertSeverityError, EvaluatorPagerdutyAlertSeverityInfo:
		return true
	}
	return false
}

// Enum for alert types.
type EvaluatorPagerdutyAlertType string

const (
	EvaluatorPagerdutyAlertTypePagerduty EvaluatorPagerdutyAlertType = "pagerduty"
)

func (r EvaluatorPagerdutyAlertType) IsKnown() bool {
	switch r {
	case EvaluatorPagerdutyAlertTypePagerduty:
		return true
	}
	return false
}

type EvaluatorPagerdutyAlertParam struct {
	RoutingKey param.Field[string] `json:"routing_key" api:"required"`
	// Enum for severity.
	Severity param.Field[EvaluatorPagerdutyAlertSeverity] `json:"severity"`
	Summary  param.Field[string]                          `json:"summary"`
	// Enum for alert types.
	Type param.Field[EvaluatorPagerdutyAlertType] `json:"type"`
}

func (r EvaluatorPagerdutyAlertParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type EvaluatorTopLevel struct {
	// Evaluator structured output schema.
	Structured EvaluatorTopLevelStructured `json:"structured" api:"required"`
	JSON       evaluatorTopLevelJSON       `json:"-"`
}

// evaluatorTopLevelJSON contains the JSON metadata for the struct
// [EvaluatorTopLevel]
type evaluatorTopLevelJSON struct {
	Structured  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EvaluatorTopLevel) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorTopLevelJSON) RawJSON() string {
	return r.raw
}

// Evaluator structured output schema.
type EvaluatorTopLevelStructured struct {
	HubRef               string                 `json:"hub_ref" api:"nullable"`
	Model                map[string]interface{} `json:"model" api:"nullable"`
	PlaygroundSettingsID string                 `json:"playground_settings_id" api:"nullable"`
	Prompt               [][]interface{}        `json:"prompt" api:"nullable"`
	// Output schema for the evaluator's feedback. Not accepted for decision-model
	// (TypeSafe or OpenAI Decisions) evaluators, whose schema comes from their
	// questions.
	Schema          map[string]interface{}          `json:"schema" api:"nullable"`
	TemplateFormat  string                          `json:"template_format" api:"nullable"`
	VariableMapping map[string]string               `json:"variable_mapping" api:"nullable"`
	JSON            evaluatorTopLevelStructuredJSON `json:"-"`
}

// evaluatorTopLevelStructuredJSON contains the JSON metadata for the struct
// [EvaluatorTopLevelStructured]
type evaluatorTopLevelStructuredJSON struct {
	HubRef               apijson.Field
	Model                apijson.Field
	PlaygroundSettingsID apijson.Field
	Prompt               apijson.Field
	Schema               apijson.Field
	TemplateFormat       apijson.Field
	VariableMapping      apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *EvaluatorTopLevelStructured) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorTopLevelStructuredJSON) RawJSON() string {
	return r.raw
}

type EvaluatorTopLevelParam struct {
	// Evaluator structured output schema.
	Structured param.Field[EvaluatorTopLevelStructuredParam] `json:"structured" api:"required"`
}

func (r EvaluatorTopLevelParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Evaluator structured output schema.
type EvaluatorTopLevelStructuredParam struct {
	HubRef               param.Field[string]                 `json:"hub_ref"`
	Model                param.Field[map[string]interface{}] `json:"model"`
	PlaygroundSettingsID param.Field[string]                 `json:"playground_settings_id"`
	Prompt               param.Field[[][]interface{}]        `json:"prompt"`
	// Output schema for the evaluator's feedback. Not accepted for decision-model
	// (TypeSafe or OpenAI Decisions) evaluators, whose schema comes from their
	// questions.
	Schema          param.Field[map[string]interface{}] `json:"schema"`
	TemplateFormat  param.Field[string]                 `json:"template_format"`
	VariableMapping param.Field[map[string]string]      `json:"variable_mapping"`
}

func (r EvaluatorTopLevelStructuredParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type EvaluatorWebhook struct {
	URL     string               `json:"url" api:"required"`
	Headers map[string]string    `json:"headers" api:"nullable"`
	JSON    evaluatorWebhookJSON `json:"-"`
}

// evaluatorWebhookJSON contains the JSON metadata for the struct
// [EvaluatorWebhook]
type evaluatorWebhookJSON struct {
	URL         apijson.Field
	Headers     apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EvaluatorWebhook) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r evaluatorWebhookJSON) RawJSON() string {
	return r.raw
}

type EvaluatorWebhookParam struct {
	URL     param.Field[string]            `json:"url" api:"required"`
	Headers param.Field[map[string]string] `json:"headers"`
}

func (r EvaluatorWebhookParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type Rule struct {
	ID                           string              `json:"id" api:"required" format:"uuid"`
	AddToDatasetPreferCorrection bool                `json:"add_to_dataset_prefer_correction" api:"required"`
	CreatedAt                    time.Time           `json:"created_at" api:"required" format:"date-time"`
	DisplayName                  string              `json:"display_name" api:"required"`
	EvaluatorVersion             int64               `json:"evaluator_version" api:"required"`
	ExtendOnly                   bool                `json:"extend_only" api:"required"`
	IncludeExtendedStats         bool                `json:"include_extended_stats" api:"required"`
	IsEnabled                    bool                `json:"is_enabled" api:"required"`
	IsManagedEvaluator           bool                `json:"is_managed_evaluator" api:"required"`
	IsTracingDisabled            bool                `json:"is_tracing_disabled" api:"required"`
	SamplingRate                 float64             `json:"sampling_rate" api:"required"`
	TenantID                     string              `json:"tenant_id" api:"required" format:"uuid"`
	Transient                    bool                `json:"transient" api:"required"`
	UpdatedAt                    time.Time           `json:"updated_at" api:"required" format:"date-time"`
	UseCorrectionsDataset        bool                `json:"use_corrections_dataset" api:"required"`
	AddToAnnotationQueueID       string              `json:"add_to_annotation_queue_id" format:"uuid"`
	AddToAnnotationQueueName     string              `json:"add_to_annotation_queue_name"`
	AddToDatasetID               string              `json:"add_to_dataset_id" format:"uuid"`
	AddToDatasetName             string              `json:"add_to_dataset_name"`
	Alerts                       []RuleAlert         `json:"alerts"`
	AlignmentAnnotationQueueID   string              `json:"alignment_annotation_queue_id" format:"uuid"`
	BackfillCompletedAt          time.Time           `json:"backfill_completed_at" format:"date-time"`
	BackfillError                string              `json:"backfill_error"`
	BackfillFrom                 time.Time           `json:"backfill_from" format:"date-time"`
	BackfillID                   string              `json:"backfill_id" format:"uuid"`
	BackfillProgress             float64             `json:"backfill_progress"`
	BackfillStatus               string              `json:"backfill_status"`
	CodeEvaluators               []RuleCodeEvaluator `json:"code_evaluators"`
	CorrectionsDatasetID         string              `json:"corrections_dataset_id" format:"uuid"`
	DatasetID                    string              `json:"dataset_id" format:"uuid"`
	DatasetName                  string              `json:"dataset_name"`
	// DisabledReason says why LangSmith turned the rule off. "invalid_filter" means
	// the rule's filter uses syntax that is no longer supported; update the filter and
	// enable the rule again. Absent when the rule is enabled or was turned off by a
	// user.
	DisabledReason                      string                  `json:"disabled_reason"`
	EffectiveSpendLimit                 RuleEffectiveSpendLimit `json:"effective_spend_limit"`
	EvaluatorID                         string                  `json:"evaluator_id" format:"uuid"`
	EvaluatorName                       string                  `json:"evaluator_name"`
	EvaluatorType                       string                  `json:"evaluator_type"`
	Evaluators                          []RuleEvaluator         `json:"evaluators"`
	ExtendAnnotationQueueTraceRetention bool                    `json:"extend_annotation_queue_trace_retention"`
	ExtendDatasetTraceRetention         bool                    `json:"extend_dataset_trace_retention"`
	ExtendEvaluatorTraceRetention       bool                    `json:"extend_evaluator_trace_retention"`
	ExtendWebhookTraceRetention         bool                    `json:"extend_webhook_trace_retention"`
	Filter                              string                  `json:"filter"`
	GroupBy                             RuleGroupBy             `json:"group_by"`
	NumFewShotExamples                  int64                   `json:"num_few_shot_examples"`
	ProjectID                           string                  `json:"project_id" format:"uuid"`
	ProjectName                         string                  `json:"project_name"`
	SpendLimit                          RuleSpendLimit          `json:"spend_limit"`
	SpendUsd                            float64                 `json:"spend_usd"`
	ThreadFilter                        string                  `json:"thread_filter"`
	TraceCount                          int64                   `json:"trace_count"`
	TraceFilter                         string                  `json:"trace_filter"`
	TreeFilter                          string                  `json:"tree_filter"`
	Webhooks                            []RuleWebhook           `json:"webhooks"`
	JSON                                ruleJSON                `json:"-"`
}

// ruleJSON contains the JSON metadata for the struct [Rule]
type ruleJSON struct {
	ID                                  apijson.Field
	AddToDatasetPreferCorrection        apijson.Field
	CreatedAt                           apijson.Field
	DisplayName                         apijson.Field
	EvaluatorVersion                    apijson.Field
	ExtendOnly                          apijson.Field
	IncludeExtendedStats                apijson.Field
	IsEnabled                           apijson.Field
	IsManagedEvaluator                  apijson.Field
	IsTracingDisabled                   apijson.Field
	SamplingRate                        apijson.Field
	TenantID                            apijson.Field
	Transient                           apijson.Field
	UpdatedAt                           apijson.Field
	UseCorrectionsDataset               apijson.Field
	AddToAnnotationQueueID              apijson.Field
	AddToAnnotationQueueName            apijson.Field
	AddToDatasetID                      apijson.Field
	AddToDatasetName                    apijson.Field
	Alerts                              apijson.Field
	AlignmentAnnotationQueueID          apijson.Field
	BackfillCompletedAt                 apijson.Field
	BackfillError                       apijson.Field
	BackfillFrom                        apijson.Field
	BackfillID                          apijson.Field
	BackfillProgress                    apijson.Field
	BackfillStatus                      apijson.Field
	CodeEvaluators                      apijson.Field
	CorrectionsDatasetID                apijson.Field
	DatasetID                           apijson.Field
	DatasetName                         apijson.Field
	DisabledReason                      apijson.Field
	EffectiveSpendLimit                 apijson.Field
	EvaluatorID                         apijson.Field
	EvaluatorName                       apijson.Field
	EvaluatorType                       apijson.Field
	Evaluators                          apijson.Field
	ExtendAnnotationQueueTraceRetention apijson.Field
	ExtendDatasetTraceRetention         apijson.Field
	ExtendEvaluatorTraceRetention       apijson.Field
	ExtendWebhookTraceRetention         apijson.Field
	Filter                              apijson.Field
	GroupBy                             apijson.Field
	NumFewShotExamples                  apijson.Field
	ProjectID                           apijson.Field
	ProjectName                         apijson.Field
	SpendLimit                          apijson.Field
	SpendUsd                            apijson.Field
	ThreadFilter                        apijson.Field
	TraceCount                          apijson.Field
	TraceFilter                         apijson.Field
	TreeFilter                          apijson.Field
	Webhooks                            apijson.Field
	raw                                 string
	ExtraFields                         map[string]apijson.Field
}

func (r *Rule) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleJSON) RawJSON() string {
	return r.raw
}

type RuleAlert struct {
	RoutingKey string             `json:"routing_key" api:"required"`
	Severity   RuleAlertsSeverity `json:"severity"`
	Summary    string             `json:"summary"`
	Type       RuleAlertsType     `json:"type"`
	JSON       ruleAlertJSON      `json:"-"`
}

// ruleAlertJSON contains the JSON metadata for the struct [RuleAlert]
type ruleAlertJSON struct {
	RoutingKey  apijson.Field
	Severity    apijson.Field
	Summary     apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RuleAlert) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleAlertJSON) RawJSON() string {
	return r.raw
}

type RuleAlertsSeverity string

const (
	RuleAlertsSeverityCritical RuleAlertsSeverity = "CRITICAL"
	RuleAlertsSeverityWarning  RuleAlertsSeverity = "WARNING"
	RuleAlertsSeverityError    RuleAlertsSeverity = "ERROR"
	RuleAlertsSeverityInfo     RuleAlertsSeverity = "INFO"
)

func (r RuleAlertsSeverity) IsKnown() bool {
	switch r {
	case RuleAlertsSeverityCritical, RuleAlertsSeverityWarning, RuleAlertsSeverityError, RuleAlertsSeverityInfo:
		return true
	}
	return false
}

type RuleAlertsType string

const (
	RuleAlertsTypePagerduty RuleAlertsType = "PAGERDUTY"
)

func (r RuleAlertsType) IsKnown() bool {
	switch r {
	case RuleAlertsTypePagerduty:
		return true
	}
	return false
}

type RuleCodeEvaluator struct {
	Code                    string                               `json:"code" api:"required"`
	RequireAttachments      bool                                 `json:"require_attachments" api:"required"`
	AdvancedFeaturesEnabled bool                                 `json:"advanced_features_enabled"`
	CodeEvaluatorInput      RuleCodeEvaluatorsCodeEvaluatorInput `json:"code_evaluator_input"`
	Language                RuleCodeEvaluatorsLanguage           `json:"language"`
	JSON                    ruleCodeEvaluatorJSON                `json:"-"`
}

// ruleCodeEvaluatorJSON contains the JSON metadata for the struct
// [RuleCodeEvaluator]
type ruleCodeEvaluatorJSON struct {
	Code                    apijson.Field
	RequireAttachments      apijson.Field
	AdvancedFeaturesEnabled apijson.Field
	CodeEvaluatorInput      apijson.Field
	Language                apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *RuleCodeEvaluator) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleCodeEvaluatorJSON) RawJSON() string {
	return r.raw
}

type RuleCodeEvaluatorsCodeEvaluatorInput string

const (
	RuleCodeEvaluatorsCodeEvaluatorInputThread           RuleCodeEvaluatorsCodeEvaluatorInput = "THREAD"
	RuleCodeEvaluatorsCodeEvaluatorInputAllMessages      RuleCodeEvaluatorsCodeEvaluatorInput = "ALL_MESSAGES"
	RuleCodeEvaluatorsCodeEvaluatorInputHumanAIPairs     RuleCodeEvaluatorsCodeEvaluatorInput = "HUMAN_AI_PAIRS"
	RuleCodeEvaluatorsCodeEvaluatorInputFirstHumanLastAI RuleCodeEvaluatorsCodeEvaluatorInput = "FIRST_HUMAN_LAST_AI"
	RuleCodeEvaluatorsCodeEvaluatorInputTrajectory       RuleCodeEvaluatorsCodeEvaluatorInput = "TRAJECTORY"
)

func (r RuleCodeEvaluatorsCodeEvaluatorInput) IsKnown() bool {
	switch r {
	case RuleCodeEvaluatorsCodeEvaluatorInputThread, RuleCodeEvaluatorsCodeEvaluatorInputAllMessages, RuleCodeEvaluatorsCodeEvaluatorInputHumanAIPairs, RuleCodeEvaluatorsCodeEvaluatorInputFirstHumanLastAI, RuleCodeEvaluatorsCodeEvaluatorInputTrajectory:
		return true
	}
	return false
}

type RuleCodeEvaluatorsLanguage string

const (
	RuleCodeEvaluatorsLanguagePython     RuleCodeEvaluatorsLanguage = "PYTHON"
	RuleCodeEvaluatorsLanguageJavascript RuleCodeEvaluatorsLanguage = "JAVASCRIPT"
)

func (r RuleCodeEvaluatorsLanguage) IsKnown() bool {
	switch r {
	case RuleCodeEvaluatorsLanguagePython, RuleCodeEvaluatorsLanguageJavascript:
		return true
	}
	return false
}

type RuleEffectiveSpendLimit struct {
	LimitUsd string                        `json:"limit_usd" api:"required"`
	Window   RuleEffectiveSpendLimitWindow `json:"window" api:"required"`
	JSON     ruleEffectiveSpendLimitJSON   `json:"-"`
}

// ruleEffectiveSpendLimitJSON contains the JSON metadata for the struct
// [RuleEffectiveSpendLimit]
type ruleEffectiveSpendLimitJSON struct {
	LimitUsd    apijson.Field
	Window      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RuleEffectiveSpendLimit) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleEffectiveSpendLimitJSON) RawJSON() string {
	return r.raw
}

type RuleEffectiveSpendLimitWindow string

const (
	RuleEffectiveSpendLimitWindowWeekly RuleEffectiveSpendLimitWindow = "WEEKLY"
)

func (r RuleEffectiveSpendLimitWindow) IsKnown() bool {
	switch r {
	case RuleEffectiveSpendLimitWindowWeekly:
		return true
	}
	return false
}

type RuleEvaluator struct {
	Structured RuleEvaluatorsStructured `json:"structured" api:"required"`
	JSON       ruleEvaluatorJSON        `json:"-"`
}

// ruleEvaluatorJSON contains the JSON metadata for the struct [RuleEvaluator]
type ruleEvaluatorJSON struct {
	Structured  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RuleEvaluator) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleEvaluatorJSON) RawJSON() string {
	return r.raw
}

type RuleEvaluatorsStructured struct {
	HubRef               string                       `json:"hub_ref"`
	Model                map[string]interface{}       `json:"model"`
	PlaygroundSettingsID string                       `json:"playground_settings_id"`
	Prompt               [][]string                   `json:"prompt"`
	Schema               map[string]interface{}       `json:"schema"`
	TemplateFormat       string                       `json:"template_format"`
	VariableMapping      map[string]string            `json:"variable_mapping"`
	JSON                 ruleEvaluatorsStructuredJSON `json:"-"`
}

// ruleEvaluatorsStructuredJSON contains the JSON metadata for the struct
// [RuleEvaluatorsStructured]
type ruleEvaluatorsStructuredJSON struct {
	HubRef               apijson.Field
	Model                apijson.Field
	PlaygroundSettingsID apijson.Field
	Prompt               apijson.Field
	Schema               apijson.Field
	TemplateFormat       apijson.Field
	VariableMapping      apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *RuleEvaluatorsStructured) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleEvaluatorsStructuredJSON) RawJSON() string {
	return r.raw
}

type RuleGroupBy string

const (
	RuleGroupByThreadID     RuleGroupBy = "THREAD_ID"
	RuleGroupByTrajectoryID RuleGroupBy = "TRAJECTORY_ID"
)

func (r RuleGroupBy) IsKnown() bool {
	switch r {
	case RuleGroupByThreadID, RuleGroupByTrajectoryID:
		return true
	}
	return false
}

type RuleSpendLimit struct {
	LimitUsd string               `json:"limit_usd" api:"required"`
	Window   RuleSpendLimitWindow `json:"window" api:"required"`
	JSON     ruleSpendLimitJSON   `json:"-"`
}

// ruleSpendLimitJSON contains the JSON metadata for the struct [RuleSpendLimit]
type ruleSpendLimitJSON struct {
	LimitUsd    apijson.Field
	Window      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RuleSpendLimit) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleSpendLimitJSON) RawJSON() string {
	return r.raw
}

type RuleSpendLimitWindow string

const (
	RuleSpendLimitWindowWeekly RuleSpendLimitWindow = "WEEKLY"
)

func (r RuleSpendLimitWindow) IsKnown() bool {
	switch r {
	case RuleSpendLimitWindowWeekly:
		return true
	}
	return false
}

type RuleWebhook struct {
	URL     string            `json:"url" api:"required"`
	Headers map[string]string `json:"headers"`
	JSON    ruleWebhookJSON   `json:"-"`
}

// ruleWebhookJSON contains the JSON metadata for the struct [RuleWebhook]
type ruleWebhookJSON struct {
	URL         apijson.Field
	Headers     apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RuleWebhook) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r ruleWebhookJSON) RawJSON() string {
	return r.raw
}

type EvaluatorListParams struct {
	ID                      param.Field[[]string]                `query:"id" format:"uuid"`
	DatasetID               param.Field[string]                  `query:"dataset_id" format:"uuid"`
	EvaluatorID             param.Field[string]                  `query:"evaluator_id" format:"uuid"`
	IncludeBackfillProgress param.Field[bool]                    `query:"include_backfill_progress"`
	NameContains            param.Field[string]                  `query:"name_contains"`
	SessionID               param.Field[string]                  `query:"session_id" format:"uuid"`
	TagValueID              param.Field[[]string]                `query:"tag_value_id" format:"uuid"`
	Type                    param.Field[EvaluatorListParamsType] `query:"type"`
}

// URLQuery serializes [EvaluatorListParams]'s query parameters as `url.Values`.
func (r EvaluatorListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type EvaluatorListParamsType string

const (
	EvaluatorListParamsTypeSession EvaluatorListParamsType = "session"
	EvaluatorListParamsTypeDataset EvaluatorListParamsType = "dataset"
)

func (r EvaluatorListParamsType) IsKnown() bool {
	switch r {
	case EvaluatorListParamsTypeSession, EvaluatorListParamsTypeDataset:
		return true
	}
	return false
}

type EvaluatorNewDecisionModelParams struct {
	// The evaluator's name.
	DisplayName param.Field[string] `json:"display_name" api:"required"`
	// The prompt the model reads, as (role, template) pairs.
	Prompt param.Field[[][]interface{}] `json:"prompt" api:"required"`
	// The questions, keyed by feedback key, in the order to ask them.
	Questions param.Field[map[string]EvaluatorNewDecisionModelParamsQuestions] `json:"questions" api:"required"`
	// Call this endpoint directly instead of through the LangSmith gateway, with the
	// workspace's TYPESAFE_API_KEY or OPENAI_API_KEY secret. Required for
	// typesafe_compatible. For azure_openai_decisions, the Azure OpenAI resource
	// endpoint (required), called with the AZURE_OPENAI_API_KEY secret.
	BaseURL param.Field[string] `json:"base_url"`
	// The dataset whose experiments to evaluate.
	DatasetID param.Field[string] `json:"dataset_id" format:"uuid"`
	// Only evaluate runs that match this filter.
	Filter param.Field[string] `json:"filter"`
	// Set to thread_id to evaluate each thread once it goes idle, instead of each run.
	// Requires session_id. Decision models don't support trajectory_id.
	GroupBy param.Field[EvaluatorNewDecisionModelParamsGroupBy] `json:"group_by"`
	// How many times to retry a failed model call. openai_decisions and
	// azure_openai_decisions only.
	MaxRetries param.Field[int64] `json:"max_retries"`
	// Defaults to jev-latest for typesafe and gpt-6-luna for openai_decisions. Use
	// semif-qwen3.5-4b for SemIf. For azure_openai_decisions, the deployment name
	// (required).
	Model param.Field[string] `json:"model"`
	// Headers sent with each model call. They are saved in the evaluator's prompt as
	// given, so do not put API keys here.
	ModelHeaders param.Field[map[string]string] `json:"model_headers"`
	// A saved model configuration to start from: its model, endpoint, key and settings
	// apply unless set here.
	PlaygroundSettingsID param.Field[string] `json:"playground_settings_id" format:"uuid"`
	// typesafe for Jev and SemIf, typesafe_compatible for a TypeSafe-compatible
	// endpoint, openai_decisions, or azure_openai_decisions for the Decisions API on
	// an Azure OpenAI resource.
	Provider param.Field[EvaluatorNewDecisionModelParamsProvider] `json:"provider"`
	// The fraction of runs to evaluate.
	SamplingRate param.Field[float64] `json:"sampling_rate"`
	// The tracing project to evaluate.
	SessionID      param.Field[string]                                        `json:"session_id" format:"uuid"`
	TemplateFormat param.Field[EvaluatorNewDecisionModelParamsTemplateFormat] `json:"template_format"`
	// Seconds to wait for each model call. openai_decisions and azure_openai_decisions
	// only.
	TimeoutSeconds param.Field[int64] `json:"timeout_seconds"`
	// Maps the prompt's variables to run fields.
	VariableMapping param.Field[map[string]string] `json:"variable_mapping"`
}

func (r EvaluatorNewDecisionModelParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// A question a decision model answers about each run.
type EvaluatorNewDecisionModelParamsQuestions struct {
	Instructions param.Field[string] `json:"instructions" api:"required"`
	// noul: a yes/no question scored 0 to 1. choice: one of the options. score: one of
	// the levels, scored by position.
	Type param.Field[EvaluatorNewDecisionModelParamsQuestionsType] `json:"type" api:"required"`
	// 2 to 10 level names, lowest first. score only.
	Levels param.Field[[]string] `json:"levels"`
	// What a no answer means. noul only; set both yes and no, or neither.
	No param.Field[string] `json:"no"`
	// 2 to 255 option names, or names mapped to descriptions. choice only.
	Options param.Field[EvaluatorNewDecisionModelParamsQuestionsOptionsUnion] `json:"options"`
	// What a yes answer means. noul only; set both yes and no, or neither.
	Yes param.Field[string] `json:"yes"`
}

func (r EvaluatorNewDecisionModelParamsQuestions) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// noul: a yes/no question scored 0 to 1. choice: one of the options. score: one of
// the levels, scored by position.
type EvaluatorNewDecisionModelParamsQuestionsType string

const (
	EvaluatorNewDecisionModelParamsQuestionsTypeNoul   EvaluatorNewDecisionModelParamsQuestionsType = "noul"
	EvaluatorNewDecisionModelParamsQuestionsTypeChoice EvaluatorNewDecisionModelParamsQuestionsType = "choice"
	EvaluatorNewDecisionModelParamsQuestionsTypeScore  EvaluatorNewDecisionModelParamsQuestionsType = "score"
)

func (r EvaluatorNewDecisionModelParamsQuestionsType) IsKnown() bool {
	switch r {
	case EvaluatorNewDecisionModelParamsQuestionsTypeNoul, EvaluatorNewDecisionModelParamsQuestionsTypeChoice, EvaluatorNewDecisionModelParamsQuestionsTypeScore:
		return true
	}
	return false
}

// 2 to 255 option names, or names mapped to descriptions. choice only.
//
// Satisfied by [EvaluatorNewDecisionModelParamsQuestionsOptionsArray],
// [EvaluatorNewDecisionModelParamsQuestionsOptionsMap].
type EvaluatorNewDecisionModelParamsQuestionsOptionsUnion interface {
	implementsEvaluatorNewDecisionModelParamsQuestionsOptionsUnion()
}

type EvaluatorNewDecisionModelParamsQuestionsOptionsArray []string

func (r EvaluatorNewDecisionModelParamsQuestionsOptionsArray) implementsEvaluatorNewDecisionModelParamsQuestionsOptionsUnion() {
}

type EvaluatorNewDecisionModelParamsQuestionsOptionsMap map[string]string

func (r EvaluatorNewDecisionModelParamsQuestionsOptionsMap) implementsEvaluatorNewDecisionModelParamsQuestionsOptionsUnion() {
}

// Set to thread_id to evaluate each thread once it goes idle, instead of each run.
// Requires session_id. Decision models don't support trajectory_id.
type EvaluatorNewDecisionModelParamsGroupBy string

const (
	EvaluatorNewDecisionModelParamsGroupByThreadID EvaluatorNewDecisionModelParamsGroupBy = "thread_id"
)

func (r EvaluatorNewDecisionModelParamsGroupBy) IsKnown() bool {
	switch r {
	case EvaluatorNewDecisionModelParamsGroupByThreadID:
		return true
	}
	return false
}

// typesafe for Jev and SemIf, typesafe_compatible for a TypeSafe-compatible
// endpoint, openai_decisions, or azure_openai_decisions for the Decisions API on
// an Azure OpenAI resource.
type EvaluatorNewDecisionModelParamsProvider string

const (
	EvaluatorNewDecisionModelParamsProviderTypesafe             EvaluatorNewDecisionModelParamsProvider = "typesafe"
	EvaluatorNewDecisionModelParamsProviderTypesafeCompatible   EvaluatorNewDecisionModelParamsProvider = "typesafe_compatible"
	EvaluatorNewDecisionModelParamsProviderOpenAIDecisions      EvaluatorNewDecisionModelParamsProvider = "openai_decisions"
	EvaluatorNewDecisionModelParamsProviderAzureOpenAIDecisions EvaluatorNewDecisionModelParamsProvider = "azure_openai_decisions"
)

func (r EvaluatorNewDecisionModelParamsProvider) IsKnown() bool {
	switch r {
	case EvaluatorNewDecisionModelParamsProviderTypesafe, EvaluatorNewDecisionModelParamsProviderTypesafeCompatible, EvaluatorNewDecisionModelParamsProviderOpenAIDecisions, EvaluatorNewDecisionModelParamsProviderAzureOpenAIDecisions:
		return true
	}
	return false
}

type EvaluatorNewDecisionModelParamsTemplateFormat string

const (
	EvaluatorNewDecisionModelParamsTemplateFormatMustache EvaluatorNewDecisionModelParamsTemplateFormat = "mustache"
	EvaluatorNewDecisionModelParamsTemplateFormatFString  EvaluatorNewDecisionModelParamsTemplateFormat = "f-string"
)

func (r EvaluatorNewDecisionModelParamsTemplateFormat) IsKnown() bool {
	switch r {
	case EvaluatorNewDecisionModelParamsTemplateFormatMustache, EvaluatorNewDecisionModelParamsTemplateFormatFString:
		return true
	}
	return false
}

type EvaluatorNewRuleParams struct {
	// Name of the rule.
	DisplayName param.Field[string] `json:"display_name" api:"required"`
	// Fraction of matching runs the rule processes, from 0 to 1. 1 processes every
	// matching run; 0 processes none.
	SamplingRate param.Field[float64] `json:"sampling_rate" api:"required"`
	// ID of an annotation queue to add matching runs to.
	AddToAnnotationQueueID param.Field[string] `json:"add_to_annotation_queue_id" format:"uuid"`
	// ID of a dataset to add matching runs to as examples.
	AddToDatasetID param.Field[string] `json:"add_to_dataset_id" format:"uuid"`
	// Whether examples added to add_to_dataset_id use a run's corrected output when it
	// has one. Needs add_to_dataset_id.
	AddToDatasetPreferCorrection param.Field[bool] `json:"add_to_dataset_prefer_correction"`
	// No longer supported. A non-empty list is rejected.
	Alerts param.Field[[]EvaluatorPagerdutyAlertParam] `json:"alerts"`
	// Start time (RFC 3339) of a one-time backfill over runs that already exist. Unset
	// processes only runs that arrive after the rule is created. A backfill starts
	// only when the rule is created.
	BackfillFrom param.Field[time.Time] `json:"backfill_from" format:"date-time"`
	// An inline code evaluator for the rule, as a list of one item with code and
	// language (python or javascript).
	CodeEvaluators param.Field[[]CodeEvaluatorTopLevelParam] `json:"code_evaluators"`
	// Whether to create an annotation queue for aligning the evaluator with human
	// judgments. Needs an LLM evaluator.
	CreateAlignmentQueue param.Field[bool] `json:"create_alignment_queue"`
	// ID of the dataset whose experiment runs the rule processes. Set exactly one of
	// session_id and dataset_id.
	DatasetID param.Field[string] `json:"dataset_id" format:"uuid"`
	// ID of an existing evaluator to attach to the rule, instead of an inline
	// evaluator.
	EvaluatorID param.Field[string] `json:"evaluator_id" format:"uuid"`
	// Version of the evaluator format. Ignored on create, where the server picks the
	// version; on update, unset keeps the stored version.
	EvaluatorVersion param.Field[int64] `json:"evaluator_version"`
	// An inline LLM-as-judge evaluator for the rule, as a list of one item with a
	// structured key (prompt, model, schema, variable_mapping). A rule has at most one
	// evaluator across evaluators, code_evaluators and evaluator_id.
	Evaluators param.Field[[]EvaluatorTopLevelParam] `json:"evaluators"`
	// Whether traces the rule adds to an annotation queue upgrade to extended
	// retention. Unset means true, or false on a transient rule.
	ExtendAnnotationQueueTraceRetention param.Field[bool] `json:"extend_annotation_queue_trace_retention"`
	// Whether traces the rule adds to a dataset upgrade to extended retention. Unset
	// means false.
	ExtendDatasetTraceRetention param.Field[bool] `json:"extend_dataset_trace_retention"`
	// Whether traces the evaluator scores upgrade to extended retention. Needs an
	// evaluator; not allowed on dataset rules. On a project rule with an evaluator,
	// omitting it turns it on.
	ExtendEvaluatorTraceRetention param.Field[bool] `json:"extend_evaluator_trace_retention"`
	// Whether the rule upgrades matching traces to extended retention. With no
	// evaluator or other action set, that is all it does.
	ExtendOnly param.Field[bool] `json:"extend_only"`
	// Whether traces the rule sends to a webhook upgrade to extended retention. Unset
	// means false.
	ExtendWebhookTraceRetention param.Field[bool] `json:"extend_webhook_trace_retention"`
	// Run filter in the LangSmith filter query language, for example eq(is_root,
	// true). Only runs that match are processed. Empty matches every run.
	Filter param.Field[string] `json:"filter"`
	// Process whole threads (thread_id) or agent trajectories (trajectory_id) instead
	// of each run. Unset processes each run. Ignored on dataset rules.
	GroupBy param.Field[EvaluatorNewRuleParamsGroupBy] `json:"group_by"`
	// Whether to give the evaluator and webhooks per-type token and cost details for
	// each run. Not for thread or trajectory rules.
	IncludeExtendedStats param.Field[bool] `json:"include_extended_stats"`
	// Whether the rule processes new runs. A disabled rule does nothing.
	IsEnabled param.Field[bool] `json:"is_enabled"`
	// Whether to skip tracing the evaluator's own runs. Set to false to record each
	// evaluation as a trace.
	IsTracingDisabled param.Field[bool] `json:"is_tracing_disabled"`
	// How many examples from the corrections dataset to include in the evaluator
	// prompt. Used with use_corrections_dataset.
	NumFewShotExamples param.Field[int64] `json:"num_few_shot_examples"`
	// ID of the tracing project whose runs the rule processes. Set exactly one of
	// session_id and dataset_id.
	SessionID param.Field[string] `json:"session_id" format:"uuid"`
	// Model spend cap for the rule's evaluator, with limit_usd and window (weekly).
	SpendLimit param.Field[EvaluatorNewRuleParamsSpendLimit] `json:"spend_limit"`
	// Filter applied to threads. Only for rules with group_by set to thread_id or
	// trajectory_id.
	ThreadFilter param.Field[string] `json:"thread_filter"`
	// Filter applied to the root run of each run's trace. Only runs whose trace root
	// matches are processed.
	TraceFilter param.Field[string] `json:"trace_filter"`
	// ID of an issue in the project that this rule's evaluator was created for.
	// Records the evaluator on the issue. Needs session_id.
	TracerSessionIssueID param.Field[string] `json:"tracer_session_issue_id" format:"uuid"`
	// Whether the rule is a one-off backfill, deleted once it has processed the runs
	// up to its creation time.
	Transient param.Field[bool] `json:"transient"`
	// Filter applied to the other runs in each run's trace. Only runs whose trace
	// contains a matching run are processed.
	TreeFilter param.Field[string] `json:"tree_filter"`
	// Whether to store human corrections of the evaluator's feedback in a corrections
	// dataset and use them as few-shot examples. Needs an LLM evaluator with a single
	// feedback key.
	UseCorrectionsDataset param.Field[bool] `json:"use_corrections_dataset"`
	// Webhooks to POST matching runs to, each with a url and optional headers.
	Webhooks param.Field[[]EvaluatorWebhookParam] `json:"webhooks"`
}

func (r EvaluatorNewRuleParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Process whole threads (thread_id) or agent trajectories (trajectory_id) instead
// of each run. Unset processes each run. Ignored on dataset rules.
type EvaluatorNewRuleParamsGroupBy string

const (
	EvaluatorNewRuleParamsGroupByThreadID     EvaluatorNewRuleParamsGroupBy = "thread_id"
	EvaluatorNewRuleParamsGroupByTrajectoryID EvaluatorNewRuleParamsGroupBy = "trajectory_id"
)

func (r EvaluatorNewRuleParamsGroupBy) IsKnown() bool {
	switch r {
	case EvaluatorNewRuleParamsGroupByThreadID, EvaluatorNewRuleParamsGroupByTrajectoryID:
		return true
	}
	return false
}

// Model spend cap for the rule's evaluator, with limit_usd and window (weekly).
type EvaluatorNewRuleParamsSpendLimit struct {
	LimitUsd param.Field[EvaluatorNewRuleParamsSpendLimitLimitUsdUnion] `json:"limit_usd" api:"required"`
	Window   param.Field[EvaluatorNewRuleParamsSpendLimitWindow]        `json:"window" api:"required"`
}

func (r EvaluatorNewRuleParamsSpendLimit) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Satisfied by [shared.UnionFloat], [shared.UnionString].
type EvaluatorNewRuleParamsSpendLimitLimitUsdUnion interface {
	ImplementsEvaluatorNewRuleParamsSpendLimitLimitUsdUnion()
}

type EvaluatorNewRuleParamsSpendLimitWindow string

const (
	EvaluatorNewRuleParamsSpendLimitWindowWeekly EvaluatorNewRuleParamsSpendLimitWindow = "weekly"
)

func (r EvaluatorNewRuleParamsSpendLimitWindow) IsKnown() bool {
	switch r {
	case EvaluatorNewRuleParamsSpendLimitWindowWeekly:
		return true
	}
	return false
}

type EvaluatorNewTrajectoryModelParams struct {
	// The evaluator's name.
	DisplayName param.Field[string] `json:"display_name" api:"required"`
	// The questions, keyed by feedback key, in the order to ask them. Choice questions
	// take up to 16 options.
	Questions param.Field[map[string]EvaluatorNewTrajectoryModelParamsQuestions] `json:"questions" api:"required"`
	// The tracing project whose threads to evaluate.
	SessionID param.Field[string] `json:"session_id" api:"required" format:"uuid"`
	// Only evaluate threads whose runs match this filter.
	Filter param.Field[string] `json:"filter"`
	// The fraction of threads to evaluate.
	SamplingRate param.Field[float64] `json:"sampling_rate"`
}

func (r EvaluatorNewTrajectoryModelParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// A question a decision model answers about each run.
type EvaluatorNewTrajectoryModelParamsQuestions struct {
	Instructions param.Field[string] `json:"instructions" api:"required"`
	// noul: a yes/no question scored 0 to 1. choice: one of the options. score: one of
	// the levels, scored by position.
	Type param.Field[EvaluatorNewTrajectoryModelParamsQuestionsType] `json:"type" api:"required"`
	// 2 to 10 level names, lowest first. score only.
	Levels param.Field[[]string] `json:"levels"`
	// What a no answer means. noul only; set both yes and no, or neither.
	No param.Field[string] `json:"no"`
	// 2 to 255 option names, or names mapped to descriptions. choice only.
	Options param.Field[EvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion] `json:"options"`
	// What a yes answer means. noul only; set both yes and no, or neither.
	Yes param.Field[string] `json:"yes"`
}

func (r EvaluatorNewTrajectoryModelParamsQuestions) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// noul: a yes/no question scored 0 to 1. choice: one of the options. score: one of
// the levels, scored by position.
type EvaluatorNewTrajectoryModelParamsQuestionsType string

const (
	EvaluatorNewTrajectoryModelParamsQuestionsTypeNoul   EvaluatorNewTrajectoryModelParamsQuestionsType = "noul"
	EvaluatorNewTrajectoryModelParamsQuestionsTypeChoice EvaluatorNewTrajectoryModelParamsQuestionsType = "choice"
	EvaluatorNewTrajectoryModelParamsQuestionsTypeScore  EvaluatorNewTrajectoryModelParamsQuestionsType = "score"
)

func (r EvaluatorNewTrajectoryModelParamsQuestionsType) IsKnown() bool {
	switch r {
	case EvaluatorNewTrajectoryModelParamsQuestionsTypeNoul, EvaluatorNewTrajectoryModelParamsQuestionsTypeChoice, EvaluatorNewTrajectoryModelParamsQuestionsTypeScore:
		return true
	}
	return false
}

// 2 to 255 option names, or names mapped to descriptions. choice only.
//
// Satisfied by [EvaluatorNewTrajectoryModelParamsQuestionsOptionsArray],
// [EvaluatorNewTrajectoryModelParamsQuestionsOptionsMap].
type EvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion interface {
	implementsEvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion()
}

type EvaluatorNewTrajectoryModelParamsQuestionsOptionsArray []string

func (r EvaluatorNewTrajectoryModelParamsQuestionsOptionsArray) implementsEvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion() {
}

type EvaluatorNewTrajectoryModelParamsQuestionsOptionsMap map[string]string

func (r EvaluatorNewTrajectoryModelParamsQuestionsOptionsMap) implementsEvaluatorNewTrajectoryModelParamsQuestionsOptionsUnion() {
}

type EvaluatorListV2Params struct {
	// Rule UUIDs
	ID param.Field[[]string] `query:"id" format:"uuid"`
	// Cursor from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Source dataset UUID
	DatasetID param.Field[string] `query:"dataset_id" format:"uuid"`
	// Linked evaluator UUID
	EvaluatorID param.Field[string] `query:"evaluator_id" format:"uuid"`
	// Include backfill progress
	IncludeBackfillProgress param.Field[bool] `query:"include_backfill_progress"`
	// Case-insensitive display-name pattern
	NameContains param.Field[string] `query:"name_contains"`
	// Page size
	PageSize param.Field[int64] `query:"page_size"`
	// Source project UUID
	ProjectID param.Field[string] `query:"project_id" format:"uuid"`
	// Source must have every tag UUID
	TagValueID param.Field[[]string] `query:"tag_value_id" format:"uuid"`
	// Rule source type
	Type param.Field[EvaluatorListV2ParamsType] `query:"type"`
}

// URLQuery serializes [EvaluatorListV2Params]'s query parameters as `url.Values`.
func (r EvaluatorListV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Rule source type
type EvaluatorListV2ParamsType string

const (
	EvaluatorListV2ParamsTypeProject EvaluatorListV2ParamsType = "PROJECT"
	EvaluatorListV2ParamsTypeDataset EvaluatorListV2ParamsType = "DATASET"
)

func (r EvaluatorListV2ParamsType) IsKnown() bool {
	switch r {
	case EvaluatorListV2ParamsTypeProject, EvaluatorListV2ParamsTypeDataset:
		return true
	}
	return false
}
