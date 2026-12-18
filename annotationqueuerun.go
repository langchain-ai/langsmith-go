// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

// AnnotationQueueRunService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewAnnotationQueueRunService] method instead.
type AnnotationQueueRunService struct {
	Options []option.RequestOption
}

// NewAnnotationQueueRunService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewAnnotationQueueRunService(opts ...option.RequestOption) (r *AnnotationQueueRunService) {
	r = &AnnotationQueueRunService{}
	r.Options = opts
	return
}

// Add Runs To Annotation Queue
//
// Deprecated: Deprecated: use AnnotationQueues.Items.New() instead. Will be
// removed after Feb 15, 2027.
func (r *AnnotationQueueRunService) New(ctx context.Context, queueID string, params AnnotationQueueRunNewParams, opts ...option.RequestOption) (res *[]AnnotationQueueRunNewResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// Update Run In Annotation Queue
//
// Deprecated: Deprecated: use the annotation queue items update method (PATCH
// /api/v1/platform/annotation-queues/{queue_id}/items/{item_id}) instead. Will be
// removed after Feb 15, 2027.
func (r *AnnotationQueueRunService) Update(ctx context.Context, queueID string, queueRunID string, body AnnotationQueueRunUpdateParams, opts ...option.RequestOption) (res *AnnotationQueueRunUpdateResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if queueRunID == "" {
		err = errors.New("missing required queue_run_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("queue_run_id", queueRunID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Get Runs From Annotation Queue
//
// Deprecated: Deprecated: use the annotation queue items list method (GET
// /api/v1/platform/annotation-queues/{queue_id}/items) instead. Will be removed
// after Feb 15, 2027.
func (r *AnnotationQueueRunService) List(ctx context.Context, queueID string, query AnnotationQueueRunListParams, opts ...option.RequestOption) (res *[]RunSchemaWithAnnotationQueueInfo, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Self-hosted deployments require LangSmith `v0.16` or later.
//
// Deprecated: Deprecated: use AnnotationQueues.Items.New() instead. Will be
// removed after Feb 15, 2027.
func (r *AnnotationQueueRunService) NewByKey(ctx context.Context, queueID string, params AnnotationQueueRunNewByKeyParams, opts ...option.RequestOption) (res *[]AnnotationQueueRunNewByKeyResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs/by-key", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// Delete Runs From Annotation Queue
//
// Deprecated: Deprecated: use the annotation queue items delete_all method (POST
// /api/v1/platform/annotation-queues/{queue_id}/items/delete) instead. Will be
// removed after Feb 15, 2027.
func (r *AnnotationQueueRunService) DeleteAll(ctx context.Context, queueID string, body AnnotationQueueRunDeleteAllParams, opts ...option.RequestOption) (res *AnnotationQueueRunDeleteAllResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs/delete", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Delete Run From Annotation Queue
//
// Deprecated: Deprecated: use the annotation queue items delete_all method (POST
// /api/v1/platform/annotation-queues/{queue_id}/items/delete) with the item ID
// instead. Will be removed after Feb 15, 2027.
func (r *AnnotationQueueRunService) DeleteQueue(ctx context.Context, queueID string, queueRunID string, opts ...option.RequestOption) (res *AnnotationQueueRunDeleteQueueResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if queueRunID == "" {
		err = errors.New("missing required queue_run_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("queue_run_id", queueRunID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/annotation-queues/%s/runs/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, &res, opts...)
	return res, err
}

type AnnotationQueueRunNewResponse struct {
	ID                      string                            `json:"id" api:"required" format:"uuid"`
	QueueID                 string                            `json:"queue_id" api:"required" format:"uuid"`
	RunID                   string                            `json:"run_id" api:"required" format:"uuid"`
	AddedAt                 time.Time                         `json:"added_at" format:"date-time"`
	LastReviewedTime        time.Time                         `json:"last_reviewed_time" api:"nullable" format:"date-time"`
	SourceProposedExampleID string                            `json:"source_proposed_example_id" api:"nullable" format:"uuid"`
	JSON                    annotationQueueRunNewResponseJSON `json:"-"`
}

// annotationQueueRunNewResponseJSON contains the JSON metadata for the struct
// [AnnotationQueueRunNewResponse]
type annotationQueueRunNewResponseJSON struct {
	ID                      apijson.Field
	QueueID                 apijson.Field
	RunID                   apijson.Field
	AddedAt                 apijson.Field
	LastReviewedTime        apijson.Field
	SourceProposedExampleID apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *AnnotationQueueRunNewResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueRunNewResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueRunUpdateResponse = interface{}

type AnnotationQueueRunNewByKeyResponse struct {
	ID                      string                                 `json:"id" api:"required" format:"uuid"`
	QueueID                 string                                 `json:"queue_id" api:"required" format:"uuid"`
	RunID                   string                                 `json:"run_id" api:"required" format:"uuid"`
	AddedAt                 time.Time                              `json:"added_at" format:"date-time"`
	LastReviewedTime        time.Time                              `json:"last_reviewed_time" api:"nullable" format:"date-time"`
	SourceProposedExampleID string                                 `json:"source_proposed_example_id" api:"nullable" format:"uuid"`
	JSON                    annotationQueueRunNewByKeyResponseJSON `json:"-"`
}

// annotationQueueRunNewByKeyResponseJSON contains the JSON metadata for the struct
// [AnnotationQueueRunNewByKeyResponse]
type annotationQueueRunNewByKeyResponseJSON struct {
	ID                      apijson.Field
	QueueID                 apijson.Field
	RunID                   apijson.Field
	AddedAt                 apijson.Field
	LastReviewedTime        apijson.Field
	SourceProposedExampleID apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *AnnotationQueueRunNewByKeyResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueRunNewByKeyResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueRunDeleteAllResponse = interface{}

type AnnotationQueueRunDeleteQueueResponse = interface{}

type AnnotationQueueRunNewParams struct {
	Body                 AnnotationQueueRunNewParamsBodyUnion `json:"body" api:"required" format:"uuid"`
	ExtendTraceRetention param.Field[bool]                    `query:"extend_trace_retention"`
}

func (r AnnotationQueueRunNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r.Body)
}

// URLQuery serializes [AnnotationQueueRunNewParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueRunNewParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Satisfied by [AnnotationQueueRunNewParamsBodyRunsUuidArray],
// [AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArray],
// [AnnotationQueueRunNewParamsBodyArray].
type AnnotationQueueRunNewParamsBodyUnion interface {
	implementsAnnotationQueueRunNewParamsBodyUnion()
}

type AnnotationQueueRunNewParamsBodyRunsUuidArray []string

func (r AnnotationQueueRunNewParamsBodyRunsUuidArray) implementsAnnotationQueueRunNewParamsBodyUnion() {
}

type AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArray []AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArrayItem

func (r AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArray) implementsAnnotationQueueRunNewParamsBodyUnion() {
}

// Add a single run to AQ (CH path) with an optional back-pointer to the
// issues-agent proposal that seeded this add. Use when bulk-adding runs that come
// from different proposals — each row carries its own source_proposed_example_id.
// For unrelated bulk adds, prefer plain List[UUID] on the same endpoint.
type AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArrayItem struct {
	RunID                   param.Field[string] `json:"run_id" api:"required" format:"uuid"`
	SourceProposedExampleID param.Field[string] `json:"source_proposed_example_id" format:"uuid"`
}

func (r AnnotationQueueRunNewParamsBodyRunsAnnotationQueueRunAddSchemaArrayItem) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueRunNewParamsBodyArray []AnnotationQueueRunNewParamsBodyArrayItem

func (r AnnotationQueueRunNewParamsBodyArray) implementsAnnotationQueueRunNewParamsBodyUnion() {}

// Deprecated: use plain UUID list or AddRunToQueueByKeyRequest instead.
type AnnotationQueueRunNewParamsBodyArrayItem struct {
	// Deprecated: deprecated
	RunID param.Field[string] `json:"run_id" api:"required" format:"uuid"`
	// Deprecated: deprecated
	ParentRunID param.Field[string] `json:"parent_run_id" format:"uuid"`
	// Deprecated: deprecated
	SessionID param.Field[string] `json:"session_id" format:"uuid"`
	// Deprecated: deprecated
	StartTime param.Field[time.Time] `json:"start_time" format:"date-time"`
	// Deprecated: deprecated
	TraceID param.Field[string] `json:"trace_id" format:"uuid"`
	// Deprecated: deprecated
	TraceTier param.Field[AnnotationQueueRunNewParamsBodyArrayTraceTier] `json:"trace_tier"`
}

func (r AnnotationQueueRunNewParamsBodyArrayItem) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueRunNewParamsBodyArrayTraceTier string

const (
	AnnotationQueueRunNewParamsBodyArrayTraceTierLonglived  AnnotationQueueRunNewParamsBodyArrayTraceTier = "longlived"
	AnnotationQueueRunNewParamsBodyArrayTraceTierShortlived AnnotationQueueRunNewParamsBodyArrayTraceTier = "shortlived"
)

func (r AnnotationQueueRunNewParamsBodyArrayTraceTier) IsKnown() bool {
	switch r {
	case AnnotationQueueRunNewParamsBodyArrayTraceTierLonglived, AnnotationQueueRunNewParamsBodyArrayTraceTierShortlived:
		return true
	}
	return false
}

type AnnotationQueueRunUpdateParams struct {
	AddedAt          param.Field[time.Time] `json:"added_at" format:"date-time"`
	LastReviewedTime param.Field[time.Time] `json:"last_reviewed_time" format:"date-time"`
}

func (r AnnotationQueueRunUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueRunListParams struct {
	Archived     param.Field[bool]                               `query:"archived"`
	IncludeStats param.Field[bool]                               `query:"include_stats"`
	Limit        param.Field[int64]                              `query:"limit"`
	Offset       param.Field[int64]                              `query:"offset"`
	Status       param.Field[AnnotationQueueRunListParamsStatus] `query:"status"`
}

// URLQuery serializes [AnnotationQueueRunListParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueRunListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type AnnotationQueueRunListParamsStatus string

const (
	AnnotationQueueRunListParamsStatusNeedsMyReview     AnnotationQueueRunListParamsStatus = "needs_my_review"
	AnnotationQueueRunListParamsStatusNeedsOthersReview AnnotationQueueRunListParamsStatus = "needs_others_review"
	AnnotationQueueRunListParamsStatusCompleted         AnnotationQueueRunListParamsStatus = "completed"
)

func (r AnnotationQueueRunListParamsStatus) IsKnown() bool {
	switch r {
	case AnnotationQueueRunListParamsStatusNeedsMyReview, AnnotationQueueRunListParamsStatusNeedsOthersReview, AnnotationQueueRunListParamsStatusCompleted:
		return true
	}
	return false
}

type AnnotationQueueRunNewByKeyParams struct {
	Body                 []AnnotationQueueRunNewByKeyParamsBody `json:"body" api:"required"`
	ExtendTraceRetention param.Field[bool]                      `query:"extend_trace_retention"`
}

func (r AnnotationQueueRunNewByKeyParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r.Body)
}

// URLQuery serializes [AnnotationQueueRunNewByKeyParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueRunNewByKeyParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Add run to AQ by SmithDB key. is_root derived server-side (LSAQ-141).
type AnnotationQueueRunNewByKeyParamsBody struct {
	RunID                   param.Field[string]    `json:"run_id" api:"required" format:"uuid"`
	SessionID               param.Field[string]    `json:"session_id" api:"required" format:"uuid"`
	StartTime               param.Field[time.Time] `json:"start_time" api:"required" format:"date-time"`
	SourceProposedExampleID param.Field[string]    `json:"source_proposed_example_id" format:"uuid"`
}

func (r AnnotationQueueRunNewByKeyParamsBody) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueRunDeleteAllParams struct {
	DeleteAll     param.Field[bool]     `json:"delete_all"`
	ExcludeRunIDs param.Field[[]string] `json:"exclude_run_ids" format:"uuid"`
	RunIDs        param.Field[[]string] `json:"run_ids" format:"uuid"`
}

func (r AnnotationQueueRunDeleteAllParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
