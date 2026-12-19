// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// DatasetVersionService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewDatasetVersionService] method instead.
type DatasetVersionService struct {
	Options []option.RequestOption
}

// NewDatasetVersionService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewDatasetVersionService(opts ...option.RequestOption) (r *DatasetVersionService) {
	r = &DatasetVersionService{}
	r.Options = opts
	return
}

// Get dataset versions.
func (r *DatasetVersionService) List(ctx context.Context, datasetID string, query DatasetVersionListParams, opts ...option.RequestOption) (res *pagination.OffsetPaginationTopLevelArray[DatasetVersion], err error) {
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
	path := fmt.Sprintf("api/v1/datasets/%s/versions", pathParam0)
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

// Get dataset versions.
func (r *DatasetVersionService) ListAutoPaging(ctx context.Context, datasetID string, query DatasetVersionListParams, opts ...option.RequestOption) *pagination.OffsetPaginationTopLevelArrayAutoPager[DatasetVersion] {
	return pagination.NewOffsetPaginationTopLevelArrayAutoPager(r.List(ctx, datasetID, query, opts...))
}

// Returns one page of the versions of a dataset, newest first. A version is the
// state of the dataset after a change to its examples; its as_of is the time of
// that change, and its tags are the tags pointing at it. Pass the next_cursor of a
// response as cursor, with the same search and example_id, to get the next page.
// next_cursor is null on the last page. Requires permission to read the dataset.
func (r *DatasetVersionService) ListV2(ctx context.Context, datasetID string, query DatasetVersionListV2Params, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[DatasetVersion], err error) {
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
	path := fmt.Sprintf("api/v2/datasets/%s/versions", pathParam0)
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

// Returns one page of the versions of a dataset, newest first. A version is the
// state of the dataset after a change to its examples; its as_of is the time of
// that change, and its tags are the tags pointing at it. Pass the next_cursor of a
// response as cursor, with the same search and example_id, to get the next page.
// next_cursor is null on the last page. Requires permission to read the dataset.
func (r *DatasetVersionService) ListV2AutoPaging(ctx context.Context, datasetID string, query DatasetVersionListV2Params, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[DatasetVersion] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.ListV2(ctx, datasetID, query, opts...))
}

// Get diff between two dataset versions.
func (r *DatasetVersionService) GetDiff(ctx context.Context, datasetID string, query DatasetVersionGetDiffParams, opts ...option.RequestOption) (res *DatasetVersionGetDiffResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if datasetID == "" {
		err = errors.New("missing required dataset_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("dataset_id", datasetID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/datasets/%s/versions/diff", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Dataset diff schema.
type DatasetVersionGetDiffResponse struct {
	ExamplesAdded    []string                          `json:"examples_added" api:"required" format:"uuid"`
	ExamplesModified []string                          `json:"examples_modified" api:"required" format:"uuid"`
	ExamplesRemoved  []string                          `json:"examples_removed" api:"required" format:"uuid"`
	JSON             datasetVersionGetDiffResponseJSON `json:"-"`
}

// datasetVersionGetDiffResponseJSON contains the JSON metadata for the struct
// [DatasetVersionGetDiffResponse]
type datasetVersionGetDiffResponseJSON struct {
	ExamplesAdded    apijson.Field
	ExamplesModified apijson.Field
	ExamplesRemoved  apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *DatasetVersionGetDiffResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r datasetVersionGetDiffResponseJSON) RawJSON() string {
	return r.raw
}

type DatasetVersionListParams struct {
	Example param.Field[string] `query:"example" format:"uuid"`
	Limit   param.Field[int64]  `query:"limit"`
	Offset  param.Field[int64]  `query:"offset"`
	Search  param.Field[string] `query:"search"`
}

// URLQuery serializes [DatasetVersionListParams]'s query parameters as
// `url.Values`.
func (r DatasetVersionListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type DatasetVersionListV2Params struct {
	// The next_cursor of the previous response. Omit it for the first page.
	Cursor param.Field[string] `query:"cursor"`
	// Return only versions in which the example with this ID was created, changed, or
	// deleted.
	ExampleID param.Field[string] `query:"example_id" format:"uuid"`
	// Maximum number of versions to return.
	PageSize param.Field[int64] `query:"page_size"`
	// Return only versions with a tag that contains this text, ignoring case.
	Search param.Field[string] `query:"search"`
}

// URLQuery serializes [DatasetVersionListV2Params]'s query parameters as
// `url.Values`.
func (r DatasetVersionListV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type DatasetVersionGetDiffParams struct {
	FromVersion param.Field[DatasetVersionGetDiffParamsFromVersionUnion] `query:"from_version" api:"required" format:"date-time"`
	ToVersion   param.Field[DatasetVersionGetDiffParamsToVersionUnion]   `query:"to_version" api:"required" format:"date-time"`
}

// URLQuery serializes [DatasetVersionGetDiffParams]'s query parameters as
// `url.Values`.
func (r DatasetVersionGetDiffParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Satisfied by [shared.UnionTime], [shared.UnionString].
type DatasetVersionGetDiffParamsFromVersionUnion interface {
	ImplementsDatasetVersionGetDiffParamsFromVersionUnion()
}

// Satisfied by [shared.UnionTime], [shared.UnionString].
type DatasetVersionGetDiffParamsToVersionUnion interface {
	ImplementsDatasetVersionGetDiffParamsToVersionUnion()
}
