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
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// ModelPriceService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewModelPriceService] method instead.
type ModelPriceService struct {
	Options []option.RequestOption
}

// NewModelPriceService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewModelPriceService(opts ...option.RequestOption) (r *ModelPriceService) {
	r = &ModelPriceService{}
	r.Options = opts
	return
}

// Price a model for every workspace in the organization.
//
// To price one of the organization's saved model configurations instead, set
// `model_config_id` and leave out `match_pattern`. The caller also needs
// `organization:manage-model-configs`.
func (r *ModelPriceService) New(ctx context.Context, body ModelPriceNewParams, opts ...option.RequestOption) (res *ModelPrice, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/orgs/current/model-price-map"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Get one model price this organization has set.
func (r *ModelPriceService) Get(ctx context.Context, id string, opts ...option.RequestOption) (res *ModelPrice, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/orgs/current/model-price-map/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Replace every field of a model price this organization has set.
//
// The request body is the full entry, not a partial update: omitted optional
// fields are reset to their defaults. Costs already recorded on existing runs are
// not recomputed. A model config's price keeps its `model_config_id`, and updating
// it also needs `organization:manage-model-configs`.
func (r *ModelPriceService) Update(ctx context.Context, id string, body ModelPriceUpdateParams, opts ...option.RequestOption) (res *ModelPrice, err error) {
	opts = slices.Concat(r.Options, opts)
	if id == "" {
		err = errors.New("missing required id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/orgs/current/model-price-map/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPut, path, body, &res, opts...)
	return res, err
}

// List the model prices set for this organization.
//
// Returns only the organization's own entries, not the workspace or LangSmith
// default entries a workspace also prices against; list those from a workspace
// with `GET /model-price-map`.
func (r *ModelPriceService) List(ctx context.Context, query ModelPriceListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[ModelPrice], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/orgs/current/model-price-map"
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

// List the model prices set for this organization.
//
// Returns only the organization's own entries, not the workspace or LangSmith
// default entries a workspace also prices against; list those from a workspace
// with `GET /model-price-map`.
func (r *ModelPriceService) ListAutoPaging(ctx context.Context, query ModelPriceListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[ModelPrice] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// Delete an organization model price, whether or not it exists.
//
// Deleting a model config's price also needs `organization:manage-model-configs`.
func (r *ModelPriceService) Delete(ctx context.Context, id string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if id == "" {
		err = errors.New("missing required id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("id", id)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/orgs/current/model-price-map/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// A model price entry used to compute the cost of LLM runs.
type ModelPrice struct {
	// Cost in US dollars per output (completion) token.
	CompletionCost string `json:"completion_cost" api:"required"`
	// Regular expression matched against the run's model name, for example
	// `^gpt-4o-mini$`.
	MatchPattern string `json:"match_pattern" api:"required"`
	// Display name for the entry, usually the model name.
	Name string `json:"name" api:"required"`
	// Cost in US dollars per input (prompt) token.
	PromptCost string `json:"prompt_cost" api:"required"`
	// ID of the entry.
	ID string `json:"id" format:"uuid"`
	// Cost in US dollars per output token for specific token types, keyed by the token
	// detail name the run reports, for example `audio`. Output tokens not covered here
	// are priced at `completion_cost`.
	CompletionCostDetails map[string]string `json:"completion_cost_details" api:"nullable"`
	// Invocation parameter keys checked, in order, for the model name when the run
	// does not report `ls_model_name` metadata.
	MatchPath []string `json:"match_path"`
	// Saved model configuration this price belongs to. It prices only runs made
	// through that configuration, such as LLM gateway requests, and takes precedence
	// over prices matched by model name. Set exactly one of this and `match_pattern`;
	// a request with both or neither is rejected with 422.
	ModelConfigID string `json:"model_config_id" api:"nullable" format:"uuid"`
	// Organization that owns the entry, which every workspace in it prices against
	// unless the workspace overrides it. Null otherwise.
	OrganizationID string `json:"organization_id" api:"nullable" format:"uuid"`
	// Cost in US dollars per input token for specific token types, keyed by the token
	// detail name the run reports, for example `cache_read`. Input tokens not covered
	// here are priced at `prompt_cost`.
	PromptCostDetails map[string]string `json:"prompt_cost_details" api:"nullable"`
	// Only price requests with more input tokens than this, for long-context pricing
	// tiers. Null applies to every request.
	PromptTokensAbove int64 `json:"prompt_tokens_above" api:"nullable"`
	// Only price runs from this provider (the `ls_provider` metadata,
	// case-insensitive), for example `openai` or `anthropic`. Null matches any
	// provider.
	Provider string `json:"provider" api:"nullable"`
	// Which scope owns the entry. Server-assigned from the route that created it.
	Scope ModelPriceScope `json:"scope"`
	// Only price runs that started at or after this time. Null applies to runs from
	// any time.
	StartTime time.Time `json:"start_time" api:"nullable" format:"date-time"`
	// Workspace that owns the entry. Null for organization entries and for LangSmith
	// default entries.
	TenantID string         `json:"tenant_id" api:"nullable" format:"uuid"`
	JSON     modelPriceJSON `json:"-"`
}

// modelPriceJSON contains the JSON metadata for the struct [ModelPrice]
type modelPriceJSON struct {
	CompletionCost        apijson.Field
	MatchPattern          apijson.Field
	Name                  apijson.Field
	PromptCost            apijson.Field
	ID                    apijson.Field
	CompletionCostDetails apijson.Field
	MatchPath             apijson.Field
	ModelConfigID         apijson.Field
	OrganizationID        apijson.Field
	PromptCostDetails     apijson.Field
	PromptTokensAbove     apijson.Field
	Provider              apijson.Field
	Scope                 apijson.Field
	StartTime             apijson.Field
	TenantID              apijson.Field
	raw                   string
	ExtraFields           map[string]apijson.Field
}

func (r *ModelPrice) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r modelPriceJSON) RawJSON() string {
	return r.raw
}

// Which scope owns the entry. Server-assigned from the route that created it.
type ModelPriceScope string

const (
	ModelPriceScopeBuiltin      ModelPriceScope = "BUILTIN"
	ModelPriceScopeOrganization ModelPriceScope = "ORGANIZATION"
	ModelPriceScopeWorkspace    ModelPriceScope = "WORKSPACE"
)

func (r ModelPriceScope) IsKnown() bool {
	switch r {
	case ModelPriceScopeBuiltin, ModelPriceScopeOrganization, ModelPriceScopeWorkspace:
		return true
	}
	return false
}

type ModelPriceNewParams struct {
	// Cost in US dollars per output (completion) token.
	CompletionCost param.Field[ModelPriceNewParamsCompletionCostUnion] `json:"completion_cost" api:"required"`
	// Display name for the entry, usually the model name.
	Name param.Field[string] `json:"name" api:"required"`
	// Cost in US dollars per input (prompt) token.
	PromptCost param.Field[ModelPriceNewParamsPromptCostUnion] `json:"prompt_cost" api:"required"`
	// Cost in US dollars per output token for specific token types, keyed by the token
	// detail name the run reports, for example `audio`. Output tokens not covered here
	// are priced at `completion_cost`.
	CompletionCostDetails param.Field[map[string]ModelPriceNewParamsCompletionCostDetailsUnion] `json:"completion_cost_details"`
	// Invocation parameter keys checked, in order, for the model name when the run
	// does not report `ls_model_name` metadata.
	MatchPath param.Field[[]string] `json:"match_path"`
	// Regular expression matched against the run's model name, for example
	// `^gpt-4o-mini$`.
	MatchPattern param.Field[string] `json:"match_pattern"`
	// Saved model configuration this price belongs to. It prices only runs made
	// through that configuration, such as LLM gateway requests, and takes precedence
	// over prices matched by model name. Set exactly one of this and `match_pattern`;
	// a request with both or neither is rejected with 422.
	ModelConfigID param.Field[string] `json:"model_config_id" format:"uuid"`
	// Cost in US dollars per input token for specific token types, keyed by the token
	// detail name the run reports, for example `cache_read`. Input tokens not covered
	// here are priced at `prompt_cost`.
	PromptCostDetails param.Field[map[string]ModelPriceNewParamsPromptCostDetailsUnion] `json:"prompt_cost_details"`
	// Only price requests with more input tokens than this, for long-context pricing
	// tiers. Null applies to every request.
	PromptTokensAbove param.Field[int64] `json:"prompt_tokens_above"`
	// Only price runs from this provider (the `ls_provider` metadata,
	// case-insensitive), for example `openai` or `anthropic`. Null matches any
	// provider.
	Provider param.Field[string] `json:"provider"`
	// Only price runs that started at or after this time. Null applies to runs from
	// any time.
	StartTime param.Field[time.Time] `json:"start_time" format:"date-time"`
}

func (r ModelPriceNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Cost in US dollars per output (completion) token.
//
// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceNewParamsCompletionCostUnion interface {
	ImplementsModelPriceNewParamsCompletionCostUnion()
}

// Cost in US dollars per input (prompt) token.
//
// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceNewParamsPromptCostUnion interface {
	ImplementsModelPriceNewParamsPromptCostUnion()
}

// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceNewParamsCompletionCostDetailsUnion interface {
	ImplementsModelPriceNewParamsCompletionCostDetailsUnion()
}

// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceNewParamsPromptCostDetailsUnion interface {
	ImplementsModelPriceNewParamsPromptCostDetailsUnion()
}

type ModelPriceUpdateParams struct {
	// Cost in US dollars per output (completion) token.
	CompletionCost param.Field[ModelPriceUpdateParamsCompletionCostUnion] `json:"completion_cost" api:"required"`
	// Display name for the entry, usually the model name.
	Name param.Field[string] `json:"name" api:"required"`
	// Cost in US dollars per input (prompt) token.
	PromptCost param.Field[ModelPriceUpdateParamsPromptCostUnion] `json:"prompt_cost" api:"required"`
	// Cost in US dollars per output token for specific token types, keyed by the token
	// detail name the run reports, for example `audio`. Output tokens not covered here
	// are priced at `completion_cost`.
	CompletionCostDetails param.Field[map[string]ModelPriceUpdateParamsCompletionCostDetailsUnion] `json:"completion_cost_details"`
	// Invocation parameter keys checked, in order, for the model name when the run
	// does not report `ls_model_name` metadata.
	MatchPath param.Field[[]string] `json:"match_path"`
	// Regular expression matched against the run's model name, for example
	// `^gpt-4o-mini$`.
	MatchPattern param.Field[string] `json:"match_pattern"`
	// Saved model configuration this price belongs to. It prices only runs made
	// through that configuration, such as LLM gateway requests, and takes precedence
	// over prices matched by model name. Set exactly one of this and `match_pattern`;
	// a request with both or neither is rejected with 422.
	ModelConfigID param.Field[string] `json:"model_config_id" format:"uuid"`
	// Cost in US dollars per input token for specific token types, keyed by the token
	// detail name the run reports, for example `cache_read`. Input tokens not covered
	// here are priced at `prompt_cost`.
	PromptCostDetails param.Field[map[string]ModelPriceUpdateParamsPromptCostDetailsUnion] `json:"prompt_cost_details"`
	// Only price requests with more input tokens than this, for long-context pricing
	// tiers. Null applies to every request.
	PromptTokensAbove param.Field[int64] `json:"prompt_tokens_above"`
	// Only price runs from this provider (the `ls_provider` metadata,
	// case-insensitive), for example `openai` or `anthropic`. Null matches any
	// provider.
	Provider param.Field[string] `json:"provider"`
	// Only price runs that started at or after this time. Null applies to runs from
	// any time.
	StartTime param.Field[time.Time] `json:"start_time" format:"date-time"`
}

func (r ModelPriceUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Cost in US dollars per output (completion) token.
//
// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceUpdateParamsCompletionCostUnion interface {
	ImplementsModelPriceUpdateParamsCompletionCostUnion()
}

// Cost in US dollars per input (prompt) token.
//
// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceUpdateParamsPromptCostUnion interface {
	ImplementsModelPriceUpdateParamsPromptCostUnion()
}

// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceUpdateParamsCompletionCostDetailsUnion interface {
	ImplementsModelPriceUpdateParamsCompletionCostDetailsUnion()
}

// Satisfied by [shared.UnionFloat], [shared.UnionString].
type ModelPriceUpdateParamsPromptCostDetailsUnion interface {
	ImplementsModelPriceUpdateParamsPromptCostDetailsUnion()
}

type ModelPriceListParams struct {
	// `next_cursor` from the previous page. Treat as opaque.
	Cursor param.Field[string] `query:"cursor"`
	// Only return the prices of these saved model configurations. Without it, prices
	// that belong to a model configuration are left out.
	ModelConfigID param.Field[[]string] `query:"model_config_id" format:"uuid"`
	// Maximum number of entries to return.
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [ModelPriceListParams]'s query parameters as `url.Values`.
func (r ModelPriceListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
