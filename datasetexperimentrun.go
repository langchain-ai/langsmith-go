// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// DatasetExperimentRunService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewDatasetExperimentRunService] method instead.
type DatasetExperimentRunService struct {
	Options []option.RequestOption
}

// NewDatasetExperimentRunService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewDatasetExperimentRunService(opts ...option.RequestOption) (r *DatasetExperimentRunService) {
	r = &DatasetExperimentRunService{}
	r.Options = opts
	return
}

// Returns a paginated page of dataset examples with runs from the requested
// experiments. Response uses the canonical `{items, next_cursor}` envelope.
//
// `example_filter` restricts the page to examples whose reference outputs match
// all of its conditions, matched like a run's output key filter, for example
// `{"outputs": [{"key": {"operator": "eq", "value": "shouldDelegate"}, "value": {"operator": "contains", "value": "true"}}]}`.
// It uses only the first 1000 matching examples, by example ID. It returns 400
// when the dataset is too large to filter, and 503 when the filter takes too long
// to evaluate.
//
// Self-hosted deployments require LangSmith `v0.16` or later.
func (r *DatasetExperimentRunService) Query(ctx context.Context, datasetID string, body DatasetExperimentRunQueryParams, opts ...option.RequestOption) (res *pagination.ItemsCursorPostPagination[DatasetExperimentRunQueryResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if datasetID == "" {
		err = errors.New("missing required dataset_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("dataset_id", datasetID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/datasets/%s/experiment-runs", pathParam0)
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodPost, path, body, &res, opts...)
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

// Returns a paginated page of dataset examples with runs from the requested
// experiments. Response uses the canonical `{items, next_cursor}` envelope.
//
// `example_filter` restricts the page to examples whose reference outputs match
// all of its conditions, matched like a run's output key filter, for example
// `{"outputs": [{"key": {"operator": "eq", "value": "shouldDelegate"}, "value": {"operator": "contains", "value": "true"}}]}`.
// It uses only the first 1000 matching examples, by example ID. It returns 400
// when the dataset is too large to filter, and 503 when the filter takes too long
// to evaluate.
//
// Self-hosted deployments require LangSmith `v0.16` or later.
func (r *DatasetExperimentRunService) QueryAutoPaging(ctx context.Context, datasetID string, body DatasetExperimentRunQueryParams, opts ...option.RequestOption) *pagination.ItemsCursorPostPaginationAutoPager[DatasetExperimentRunQueryResponse] {
	return pagination.NewItemsCursorPostPaginationAutoPager(r.Query(ctx, datasetID, body, opts...))
}

type DatasetExperimentRunQueryResponse struct {
	// `id` is the dataset example UUID.
	ID string `json:"id" format:"uuid"`
	// `attachment_urls` maps each attachment name to a pre-signed download URL.
	AttachmentURLs interface{} `json:"attachment_urls"`
	// `created_at` is when the example was created (RFC3339 date-time).
	CreatedAt time.Time `json:"created_at" format:"date-time"`
	// `dataset_id` is the parent dataset UUID.
	DatasetID string `json:"dataset_id" format:"uuid"`
	// `inputs` is the example input payload (arbitrary JSON object).
	Inputs interface{} `json:"inputs"`
	// `metadata` is arbitrary user-defined JSON metadata on the example.
	Metadata interface{} `json:"metadata"`
	// `modified_at` is when the example was last modified (RFC3339 date-time).
	ModifiedAt time.Time `json:"modified_at" format:"date-time"`
	// `name` is the example's optional name.
	Name string `json:"name"`
	// `outputs` is the example reference-output payload (arbitrary JSON object).
	Outputs interface{} `json:"outputs"`
	// `runs` is the list of experiment runs produced for this example.
	Runs []Run `json:"runs"`
	// `source_run_id` is the run UUID the example was created from, if any.
	SourceRunID string                                `json:"source_run_id" format:"uuid"`
	JSON        datasetExperimentRunQueryResponseJSON `json:"-"`
}

// datasetExperimentRunQueryResponseJSON contains the JSON metadata for the struct
// [DatasetExperimentRunQueryResponse]
type datasetExperimentRunQueryResponseJSON struct {
	ID             apijson.Field
	AttachmentURLs apijson.Field
	CreatedAt      apijson.Field
	DatasetID      apijson.Field
	Inputs         apijson.Field
	Metadata       apijson.Field
	ModifiedAt     apijson.Field
	Name           apijson.Field
	Outputs        apijson.Field
	Runs           apijson.Field
	SourceRunID    apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *DatasetExperimentRunQueryResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r datasetExperimentRunQueryResponseJSON) RawJSON() string {
	return r.raw
}

type DatasetExperimentRunQueryParams struct {
	// `comparative_experiment_id` scopes pairwise-annotation feedback (optional).
	ComparativeExperimentID param.Field[string] `json:"comparative_experiment_id"`
	// `cursor` is the opaque string from a previous response's `next_cursor`. Absent
	// for the first page.
	Cursor param.Field[string] `json:"cursor"`
	// `example_filter` restricts the page to dataset examples whose reference outputs
	// match all of its conditions, evaluated at the experiments' dataset version
	// (optional). Examples without runs in the requested experiments are left out.
	// Combined with `example_ids`, only examples in both are returned. Only the first
	// 1000 matching examples, by example ID, are used.
	ExampleFilter param.Field[DatasetExperimentRunQueryParamsExampleFilter] `json:"example_filter"`
	// `example_ids` optionally restricts the page to these dataset example UUIDs (max
	// 1000).
	ExampleIDs param.Field[[]string] `json:"example_ids"`
	// `experiment_ids` lists the experiment (tracing session) UUIDs to query.
	// Required, non-empty.
	ExperimentIDs param.Field[[]string] `json:"experiment_ids"`
	// `filters` maps a project (session) UUID string to a list of filter expressions
	// (optional).
	Filters param.Field[map[string][]string] `json:"filters"`
	// `page_size` is the maximum number of examples to return. Defaults to 20,
	// max 100.
	PageSize param.Field[int64] `json:"page_size"`
	// `selects` lists which run properties to include. Omitted => only `id`. Tokens
	// mirror /v2/runs/query.
	Selects param.Field[[]RunSelectField] `json:"selects"`
	// `sort` controls feedback-score sorting (single project only).
	Sort param.Field[DatasetExperimentRunQueryParamsSort] `json:"sort"`
}

func (r DatasetExperimentRunQueryParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// `example_filter` restricts the page to dataset examples whose reference outputs
// match all of its conditions, evaluated at the experiments' dataset version
// (optional). Examples without runs in the requested experiments are left out.
// Combined with `example_ids`, only examples in both are returned. Only the first
// 1000 matching examples, by example ID, are used.
type DatasetExperimentRunQueryParamsExampleFilter struct {
	// `outputs` lists 1 to 20 conditions on the example's reference outputs. An
	// example is kept only when it matches all of them.
	Outputs param.Field[[]DatasetExperimentRunQueryParamsExampleFilterOutput] `json:"outputs" api:"required"`
}

func (r DatasetExperimentRunQueryParamsExampleFilter) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type DatasetExperimentRunQueryParamsExampleFilterOutput struct {
	// `key` matches the key path. A condition with only `key` keeps examples that have
	// a matching key.
	Key param.Field[DatasetExperimentRunQueryParamsExampleFilterOutputsKey] `json:"key"`
	// `value` matches the value text. `contains` keeps examples with a value that
	// contains the text, under a matching key when `key` is given. `not_contains`
	// keeps examples where no value contains the text; with `key`, the example must
	// have a matching key and no value under it may contain the text, so
	// `{"labels": ["sales", "support"]}` fails "labels does not contain support".
	Value param.Field[DatasetExperimentRunQueryParamsExampleFilterOutputsValue] `json:"value"`
}

func (r DatasetExperimentRunQueryParamsExampleFilterOutput) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// `key` matches the key path. A condition with only `key` keeps examples that have
// a matching key.
type DatasetExperimentRunQueryParamsExampleFilterOutputsKey struct {
	// `operator` is how the key path is compared with `value`: `eq` is the same path,
	// `neq` a different path, `contains` and `not_contains` test whether the path
	// contains `value`, and `in` is any of the paths in `value`.
	Operator param.Field[DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator] `json:"operator" api:"required"`
	// `value` is a key path of 1 to 256 characters, such as `shouldDelegate` or
	// `answer.text`. For `in`, it is an array of 1 to 100 key paths.
	Value param.Field[interface{}] `json:"value" api:"required"`
}

func (r DatasetExperimentRunQueryParamsExampleFilterOutputsKey) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// `operator` is how the key path is compared with `value`: `eq` is the same path,
// `neq` a different path, `contains` and `not_contains` test whether the path
// contains `value`, and `in` is any of the paths in `value`.
type DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator string

const (
	DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorEq          DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator = "eq"
	DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorNeq         DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator = "neq"
	DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorContains    DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator = "contains"
	DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorNotContains DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator = "not_contains"
	DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorIn          DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator = "in"
)

func (r DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperator) IsKnown() bool {
	switch r {
	case DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorEq, DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorNeq, DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorContains, DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorNotContains, DatasetExperimentRunQueryParamsExampleFilterOutputsKeyOperatorIn:
		return true
	}
	return false
}

// `value` matches the value text. `contains` keeps examples with a value that
// contains the text, under a matching key when `key` is given. `not_contains`
// keeps examples where no value contains the text; with `key`, the example must
// have a matching key and no value under it may contain the text, so
// `{"labels": ["sales", "support"]}` fails "labels does not contain support".
type DatasetExperimentRunQueryParamsExampleFilterOutputsValue struct {
	// `operator` is `contains` or `not_contains`.
	Operator param.Field[DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperator] `json:"operator" api:"required"`
	// `value` is the text to look for, 1 to 512 characters. A string value is searched
	// without its quotes; other values are searched as JSON, such as `true` or `42`.
	Value param.Field[string] `json:"value" api:"required"`
}

func (r DatasetExperimentRunQueryParamsExampleFilterOutputsValue) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// `operator` is `contains` or `not_contains`.
type DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperator string

const (
	DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperatorContains    DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperator = "contains"
	DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperatorNotContains DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperator = "not_contains"
)

func (r DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperator) IsKnown() bool {
	switch r {
	case DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperatorContains, DatasetExperimentRunQueryParamsExampleFilterOutputsValueOperatorNotContains:
		return true
	}
	return false
}

// `sort` controls feedback-score sorting (single project only).
type DatasetExperimentRunQueryParamsSort struct {
	// `by` is the feedback selector, e.g. `feedback.correctness` (the `feedback.`
	// prefix is optional).
	By param.Field[string] `json:"by"`
	// `order` is `ASC` or `DESC` (defaults to `DESC`).
	Order param.Field[string] `json:"order"`
}

func (r DatasetExperimentRunQueryParamsSort) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
