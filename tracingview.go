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

// TracingViewService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewTracingViewService] method instead.
type TracingViewService struct {
	Options []option.RequestOption
}

// NewTracingViewService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewTracingViewService(opts ...option.RequestOption) (r *TracingViewService) {
	r = &TracingViewService{}
	r.Options = opts
	return
}

// Creates a tracing custom view in the workspace or in the agent selected by
// agent_id. The request contains the editable component and the JavaScript
// compiled for the selected runtime.
func (r *TracingViewService) New(ctx context.Context, body TracingViewNewParams, opts ...option.RequestOption) (res *TracingView, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/platform/tracing-views"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Gets a saved workspace or agent view by ID.
func (r *TracingViewService) Get(ctx context.Context, viewID string, opts ...option.RequestOption) (res *TracingView, err error) {
	opts = slices.Concat(r.Options, opts)
	if viewID == "" {
		err = errors.New("missing required view_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("view_id", viewID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/tracing-views/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Updates a tracing custom view in the workspace or agent that owns it. Omitted
// fields keep their current values. When editing the component, send the new
// source and its compiled JavaScript together.
func (r *TracingViewService) Update(ctx context.Context, viewID string, body TracingViewUpdateParams, opts ...option.RequestOption) (res *TracingView, err error) {
	opts = slices.Concat(r.Options, opts)
	if viewID == "" {
		err = errors.New("missing required view_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("view_id", viewID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/tracing-views/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Lists workspace tracing views. With agent_id, includes views owned by that agent
// and workspace views the caller can read.
func (r *TracingViewService) List(ctx context.Context, query TracingViewListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[TracingView], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/platform/tracing-views"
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

// Lists workspace tracing views. With agent_id, includes views owned by that agent
// and workspace views the caller can read.
func (r *TracingViewService) ListAutoPaging(ctx context.Context, query TracingViewListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[TracingView] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// Deletes a tracing custom view from the workspace or agent that owns it.
func (r *TracingViewService) Delete(ctx context.Context, viewID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if viewID == "" {
		err = errors.New("missing required view_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("view_id", viewID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/tracing-views/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

type TracingView struct {
	ID string `json:"id" api:"required" format:"uuid"`
	// Owning agent ID. Null for workspace views.
	AgentID        string          `json:"agent_id" api:"required,nullable"`
	Compiled       string          `json:"compiled" api:"required"`
	CreatedAt      time.Time       `json:"created_at" api:"required" format:"date-time"`
	Name           string          `json:"name" api:"required"`
	RuntimeVersion int64           `json:"runtime_version" api:"required"`
	Source         string          `json:"source" api:"required"`
	UpdatedAt      time.Time       `json:"updated_at" api:"required" format:"date-time"`
	JSON           tracingViewJSON `json:"-"`
}

// tracingViewJSON contains the JSON metadata for the struct [TracingView]
type tracingViewJSON struct {
	ID             apijson.Field
	AgentID        apijson.Field
	Compiled       apijson.Field
	CreatedAt      apijson.Field
	Name           apijson.Field
	RuntimeVersion apijson.Field
	Source         apijson.Field
	UpdatedAt      apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *TracingView) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r tracingViewJSON) RawJSON() string {
	return r.raw
}

type TracingViewNewParams struct {
	// CommonJS JavaScript produced by the custom view compiler.
	Compiled param.Field[string] `json:"compiled" api:"required"`
	// Display name for the view.
	Name param.Field[string] `json:"name" api:"required"`
	// Editable JSX or TSX component source.
	Source param.Field[string] `json:"source" api:"required"`
	// Owning agent ID. Omit to create a workspace view.
	AgentID param.Field[string] `json:"agent_id"`
	// Sandbox runtime version. Use 1 for Preact or 2 for React with Macaw. Defaults
	// to 1.
	RuntimeVersion param.Field[int64] `json:"runtime_version"`
}

func (r TracingViewNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type TracingViewUpdateParams struct {
	// CommonJS JavaScript produced by the custom view compiler.
	Compiled param.Field[string] `json:"compiled"`
	// Display name for the view.
	Name param.Field[string] `json:"name"`
	// Sandbox runtime version. Use 1 for Preact or 2 for React with Macaw. Send
	// compiled JavaScript when changing the runtime.
	RuntimeVersion param.Field[int64] `json:"runtime_version"`
	// Editable JSX or TSX component source.
	Source param.Field[string] `json:"source"`
}

func (r TracingViewUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type TracingViewListParams struct {
	// Agent ID. Omit to use the workspace.
	AgentID param.Field[string] `query:"agent_id"`
	// Cursor returned by the previous page. Use the same workspace and agent scope.
	Cursor param.Field[string] `query:"cursor"`
	// Maximum number of tracing views per page.
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [TracingViewListParams]'s query parameters as `url.Values`.
func (r TracingViewListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
