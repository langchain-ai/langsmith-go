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

// SessionViewService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSessionViewService] method instead.
type SessionViewService struct {
	Options []option.RequestOption
}

// NewSessionViewService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewSessionViewService(opts ...option.RequestOption) (r *SessionViewService) {
	r = &SessionViewService{}
	r.Options = opts
	return
}

// Lists a project's saved views, newest first, a page at a time. Pass next_cursor
// from a response as cursor to get the next page; it is null on the last page.
// Returns 404 if the project is not in the workspace. Requires projects:read on
// the project.
func (r *SessionViewService) List(ctx context.Context, sessionID string, query SessionViewListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[FilterView], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sessions/%s/views", pathParam0)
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

// Lists a project's saved views, newest first, a page at a time. Pass next_cursor
// from a response as cursor to get the next page; it is null on the last page.
// Returns 404 if the project is not in the workspace. Requires projects:read on
// the project.
func (r *SessionViewService) ListAutoPaging(ctx context.Context, sessionID string, query SessionViewListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[FilterView] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, sessionID, query, opts...))
}

type FilterView struct {
	ID                 string         `json:"id" api:"required" format:"uuid"`
	CreatedAt          time.Time      `json:"created_at" api:"required" format:"date-time"`
	DisplayName        string         `json:"display_name" api:"required"`
	UpdatedAt          time.Time      `json:"updated_at" api:"required" format:"date-time"`
	Description        string         `json:"description" api:"nullable"`
	Duration           string         `json:"duration" api:"nullable"`
	EndTime            time.Time      `json:"end_time" api:"nullable" format:"date-time"`
	FilterString       string         `json:"filter_string" api:"nullable"`
	SessionID          string         `json:"session_id" api:"nullable" format:"uuid"`
	StartTime          time.Time      `json:"start_time" api:"nullable" format:"date-time"`
	SyntaxVersion      int64          `json:"syntax_version"`
	ThreadFilterString string         `json:"thread_filter_string" api:"nullable"`
	TraceFilterString  string         `json:"trace_filter_string" api:"nullable"`
	TreeFilterString   string         `json:"tree_filter_string" api:"nullable"`
	Type               FilterViewType `json:"type"`
	JSON               filterViewJSON `json:"-"`
}

// filterViewJSON contains the JSON metadata for the struct [FilterView]
type filterViewJSON struct {
	ID                 apijson.Field
	CreatedAt          apijson.Field
	DisplayName        apijson.Field
	UpdatedAt          apijson.Field
	Description        apijson.Field
	Duration           apijson.Field
	EndTime            apijson.Field
	FilterString       apijson.Field
	SessionID          apijson.Field
	StartTime          apijson.Field
	SyntaxVersion      apijson.Field
	ThreadFilterString apijson.Field
	TraceFilterString  apijson.Field
	TreeFilterString   apijson.Field
	Type               apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *FilterView) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r filterViewJSON) RawJSON() string {
	return r.raw
}

type FilterViewType string

const (
	FilterViewTypeRuns      FilterViewType = "runs"
	FilterViewTypeThreads   FilterViewType = "threads"
	FilterViewTypeSingleRun FilterViewType = "single_run"
)

func (r FilterViewType) IsKnown() bool {
	switch r {
	case FilterViewTypeRuns, FilterViewTypeThreads, FilterViewTypeSingleRun:
		return true
	}
	return false
}

type SessionViewListParams struct {
	// next_cursor from the previous page. Omit for the first page.
	Cursor param.Field[string] `query:"cursor"`
	// Views per page, 1 to 100. Defaults to 20.
	PageSize param.Field[int64] `query:"page_size"`
	// Only views of this type: runs, threads or single_run. All types when omitted.
	Type param.Field[SessionViewListParamsType] `query:"type"`
}

// URLQuery serializes [SessionViewListParams]'s query parameters as `url.Values`.
func (r SessionViewListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Only views of this type: runs, threads or single_run. All types when omitted.
type SessionViewListParamsType string

const (
	SessionViewListParamsTypeRuns      SessionViewListParamsType = "runs"
	SessionViewListParamsTypeThreads   SessionViewListParamsType = "threads"
	SessionViewListParamsTypeSingleRun SessionViewListParamsType = "single_run"
)

func (r SessionViewListParamsType) IsKnown() bool {
	switch r {
	case SessionViewListParamsTypeRuns, SessionViewListParamsTypeThreads, SessionViewListParamsTypeSingleRun:
		return true
	}
	return false
}
