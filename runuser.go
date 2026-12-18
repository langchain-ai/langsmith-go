// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"net/http"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

// RunUserService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewRunUserService] method instead.
type RunUserService struct {
	Options []option.RequestOption
}

// NewRunUserService generates a new service that applies the given options to each
// request. These options are applied after the parent client's options (if there
// is one), and before any request-specific options.
func NewRunUserService(opts ...option.RequestOption) (r *RunUserService) {
	r = &RunUserService{}
	r.Options = opts
	return
}

// GET with body payload — no resources created. Returns users ordered by their
// most recent matching finished root run, with cursor pagination. Costs and token
// usage aggregate the window's runs that carry the user's metadata.user_id. The
// activity window defaults to seven days and must not exceed 31 days. Continuation
// keeps a fixed activity window but does not provide a snapshot; concurrent
// activity changes can cause skipped or repeated users. Users whose statistics are
// not yet available have stats_status=pending and null trace_count and
// error_count. Query again with the same project_id, filters, min_start_time and
// max_start_time (set max_start_time explicitly, because it otherwise defaults to
// the current time) to retrieve statistics; stats_status=ready means statistics
// were returned, but they may still lag recent activity. Other unavailable metrics
// are omitted. Backend query failures still return an error.
func (r *RunUserService) Query(ctx context.Context, body RunUserQueryParams, opts ...option.RequestOption) (res *RunUserQueryResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v2/runs/users/query"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

type RunUserQueryResponse struct {
	// IsPartial is true when discovery reaches its work limit before filling the
	// requested page. A full page can have is_partial=false and a non-null
	// next_cursor. Always use next_cursor to determine whether to continue, including
	// after an empty partial page. Available statistics for returned users cover the
	// entire requested window. Missing statistics are indicated by each user's
	// stats_status, not is_partial.
	IsPartial bool `json:"is_partial" api:"required"`
	// Users on this page, most recently active first.
	Items []RunUserQueryResponseItem `json:"items" api:"required"`
	// Cursor for the next page, or null when there are no more users.
	NextCursor string                   `json:"next_cursor" api:"required,nullable"`
	JSON       runUserQueryResponseJSON `json:"-"`
}

// runUserQueryResponseJSON contains the JSON metadata for the struct
// [RunUserQueryResponse]
type runUserQueryResponseJSON struct {
	IsPartial   apijson.Field
	Items       apijson.Field
	NextCursor  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RunUserQueryResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r runUserQueryResponseJSON) RawJSON() string {
	return r.raw
}

type RunUserQueryResponseItem struct {
	// Number of finished root runs that failed. Null while statistics are pending, or
	// when no error rate is available.
	ErrorCount int64 `json:"error_count" api:"required,nullable"`
	// Latest start time among matching root runs.
	LastSeen time.Time `json:"last_seen" api:"required" format:"date-time"`
	// Whether statistics were returned: pending when none are available yet, or ready
	// when they were returned. Ready statistics may still lag recent activity. Query
	// again with the same activity window and filters to retrieve statistics that were
	// pending.
	StatsStatus RunUserQueryResponseItemsStatsStatus `json:"stats_status" api:"required"`
	// Number of finished root runs; runs that have not finished are not counted. Null
	// while statistics are pending.
	TraceCount int64 `json:"trace_count" api:"required,nullable"`
	// Application-defined user identity from a root run's metadata.user_id, returned
	// as a string. Values need not be UUIDs.
	UserID string `json:"user_id" api:"required"`
	// Fraction of finished root runs that failed, from 0 to 1. Omitted while
	// statistics are pending or when the user has no finished root runs.
	ErrorRate float64 `json:"error_rate"`
	// Median latency of the user's root runs, in seconds. Omitted while statistics are
	// pending or when unavailable.
	LatencyP50Seconds float64 `json:"latency_p50_seconds"`
	// 99th percentile latency of the user's root runs, in seconds. Omitted while
	// statistics are pending or when unavailable.
	LatencyP99Seconds float64 `json:"latency_p99_seconds"`
	// Total cost in US dollars of the same runs as total_tokens. Omitted while
	// statistics are pending or when unavailable.
	TotalCost float64 `json:"total_cost"`
	// Total tokens of the window's runs that carry this user's metadata.user_id. That
	// is not the total for the user's traces: a run tagged with a different user is
	// not counted here, and an untagged run counts for no user at all. Omitted while
	// statistics are pending.
	TotalTokens int64                        `json:"total_tokens"`
	JSON        runUserQueryResponseItemJSON `json:"-"`
}

// runUserQueryResponseItemJSON contains the JSON metadata for the struct
// [RunUserQueryResponseItem]
type runUserQueryResponseItemJSON struct {
	ErrorCount        apijson.Field
	LastSeen          apijson.Field
	StatsStatus       apijson.Field
	TraceCount        apijson.Field
	UserID            apijson.Field
	ErrorRate         apijson.Field
	LatencyP50Seconds apijson.Field
	LatencyP99Seconds apijson.Field
	TotalCost         apijson.Field
	TotalTokens       apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *RunUserQueryResponseItem) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r runUserQueryResponseItemJSON) RawJSON() string {
	return r.raw
}

// Whether statistics were returned: pending when none are available yet, or ready
// when they were returned. Ready statistics may still lag recent activity. Query
// again with the same activity window and filters to retrieve statistics that were
// pending.
type RunUserQueryResponseItemsStatsStatus string

const (
	RunUserQueryResponseItemsStatsStatusPending RunUserQueryResponseItemsStatsStatus = "pending"
	RunUserQueryResponseItemsStatsStatusReady   RunUserQueryResponseItemsStatsStatus = "ready"
)

func (r RunUserQueryResponseItemsStatsStatus) IsKnown() bool {
	switch r {
	case RunUserQueryResponseItemsStatsStatusPending, RunUserQueryResponseItemsStatsStatusReady:
		return true
	}
	return false
}

type RunUserQueryParams struct {
	// ID of the tracing project whose users to query.
	ProjectID param.Field[string] `json:"project_id" api:"required" format:"uuid"`
	// Opaque cursor from a previous response's next_cursor; omit for the first page.
	// The activity window stays fixed, but activity that changes between pages can
	// cause skipped or repeated users. Maximum encoded length is 65536 bytes.
	Cursor param.Field[string] `json:"cursor"`
	// LangSmith filter expression evaluated against each finished root run; only
	// matching root runs count toward a user, and users with no matching root run are
	// not returned. For example: status:error. See
	// https://docs.langchain.com/langsmith/filter-traces#query-syntax for syntax.
	Filter param.Field[string] `json:"filter"`
	// Exclusive upper bound on root run start time, in RFC 3339 format. Defaults to
	// the current time on the first page; continuation pages keep the original window.
	MaxStartTime param.Field[time.Time] `json:"max_start_time" format:"date-time"`
	// Inclusive lower bound on root run start time, in RFC 3339 format. Defaults to
	// seven days before max_start_time. The window must not exceed 31 days.
	MinStartTime param.Field[time.Time] `json:"min_start_time" format:"date-time"`
	// Number of users per page, from 1 to 100. Defaults to 20. Changing it between
	// pages keeps the cursor's position and activity window.
	PageSize param.Field[int64] `json:"page_size"`
	// Milliseconds to wait for user statistics, from 1 to 60000. When the limit
	// passes, users are returned with stats_status=pending and null statistics. To get
	// them, query again with the same project_id, filters, min_start_time and
	// max_start_time; set max_start_time explicitly, because it otherwise defaults to
	// the current time and the window moves. Omit to wait for statistics until the
	// request deadline.
	StatsWaitMs param.Field[int64] `json:"stats_wait_ms"`
	// LangSmith filter expression that restricts the traces used to find users and
	// compute their statistics. Project and trace access restrictions always apply.
	TraceFilter param.Field[string] `json:"trace_filter"`
}

func (r RunUserQueryParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
