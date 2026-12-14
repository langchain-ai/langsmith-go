package cmd

import (
	"context"
	"fmt"
	"sort"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// traceRunsV1Limit caps how many runs a v1 trace fetch returns. The v2 trace
// fetch reads every page of the trace.
const traceRunsV1Limit = 1000

// traceRunsV2PageSize is the largest page /v2/traces/{trace_id}/runs serves.
const traceRunsV2PageSize = 100

// traceRunsV2PagedAttempts is how many times a paged walk of a trace runs
// before falling back to one unpaged request, when a storage-backend switch
// keeps restarting it.
const traceRunsV2PagedAttempts = 3

// queryTracesAuto lists traces (root runs). On v2 it reads /v2/traces/query,
// whose total_tokens, total_cost and first_token_time cover the whole trace; a
// root row from /v2/runs/query carries only the root's own usage, which is
// empty for a chain root. v1 root rows already carry the trace-wide rollup.
// params is the canonical v1 query from BuildRunQueryParams; setV2 applies only
// to the v2 request.
func queryTracesAuto(ctx context.Context, c *client.Client, params langsmith.RunQueryParams, v2Selects []langsmith.RunSelectField, sessionID string, limit, minTokens int, setV2 ...func(*langsmith.TraceQueryParams)) ([]langsmith.RunSchema, error) {
	runs, _, err := queryTracesAutoPage(ctx, c, params, v2Selects, sessionID, "", limit, minTokens, setV2...)
	return runs, err
}

// queryTracesAutoPage is queryTracesAuto starting at cursor; it also returns
// the cursor that resumes after the last trace returned ("" when there are no
// more).
func queryTracesAutoPage(ctx context.Context, c *client.Client, params langsmith.RunQueryParams, v2Selects []langsmith.RunSelectField, sessionID, cursor string, limit, minTokens int, setV2 ...func(*langsmith.TraceQueryParams)) ([]langsmith.RunSchema, string, error) {
	useV2, err := c.UseV2API(ctx)
	if err != nil {
		return nil, "", err
	}
	if !useV2 {
		return queryRunsPage(ctx, c, params, sessionID, cursor, limit, minTokens)
	}
	return queryTracesV2(ctx, c, params, v2Selects, sessionID, cursor, limit, minTokens, setV2...)
}

// maxTracePageSize is the largest page_size /v2/traces/query accepts.
const maxTracePageSize = 100

func queryTracesV2(ctx context.Context, c *client.Client, params langsmith.RunQueryParams, selects []langsmith.RunSelectField, sessionID, cursor string, limit, minTokens int, setV2 ...func(*langsmith.TraceQueryParams)) ([]langsmith.RunSchema, string, error) {
	if params.Error.Present {
		if params.Error.Value {
			addFilterClause(&params, `eq(status, "error")`)
		} else {
			addFilterClause(&params, `neq(status, "error")`)
		}
	}
	// On this endpoint total_tokens in a filter resolves to the trace total.
	if minTokens > 0 {
		addFilterClause(&params, fmt.Sprintf("gte(total_tokens, %d)", minTokens))
	}

	query := langsmith.TraceQueryParams{
		ProjectID: langsmith.F(sessionID),
		Selects:   langsmith.F(selects),
	}
	if params.StartTime.Present {
		query.MinStartTime = langsmith.F(params.StartTime.Value)
	}
	if params.EndTime.Present {
		query.MaxStartTime = langsmith.F(params.EndTime.Value)
	}
	if params.Trace.Present {
		query.TraceIDs = langsmith.F([]string{params.Trace.Value})
	}
	if params.Filter.Present && params.Filter.Value != "" {
		query.TraceFilter = langsmith.F(params.Filter.Value)
	}
	for _, set := range setV2 {
		set(&query)
	}

	fetch := func(cursor string, pageSize int) ([]langsmith.RunSchema, string, error) {
		query.PageSize = langsmith.F(int64(pageSize))
		if cursor != "" {
			query.Cursor = langsmith.F(cursor)
		}
		page, err := c.SDK.Traces.Query(ctx, query)
		if start, ok := shortenV2Start(err, query.MinStartTime.Value, query.MaxStartTime.Value); ok {
			query.MinStartTime = langsmith.F(start)
			page, err = c.SDK.Traces.Query(ctx, query)
		}
		if err != nil {
			return nil, "", withQueryHint(fmt.Errorf("querying traces (v2): %w", err), len(query.TraceIDs.Value) > 0)
		}
		runs := make([]langsmith.RunSchema, len(page.Items))
		for i, t := range page.Items {
			runs[i] = withTraceAggregates(runV2ToSchema(t.RootRun), t.TraceAggregates)
		}
		return runs, page.NextCursor, nil
	}
	return collectPages(cursor, limit, maxTracePageSize, fetch, nil)
}

// traceFeedbackWindow sets the feedback modified-at window on a
// /v2/traces/query request.
func traceFeedbackWindow(since, before time.Time) func(*langsmith.TraceQueryParams) {
	return func(q *langsmith.TraceQueryParams) {
		if !since.IsZero() {
			q.MinFeedbackModifiedAt = langsmith.F(since)
		}
		if !before.IsZero() {
			q.MaxFeedbackModifiedAt = langsmith.F(before)
		}
	}
}

// withTraceAggregates replaces a root's own usage with the trace-wide totals.
// The aggregates have no prompt/completion split, so those fields are cleared
// rather than left describing the root run alone.
func withTraceAggregates(run langsmith.RunSchema, agg langsmith.TraceAggregates) langsmith.RunSchema {
	run.TotalTokens = agg.TotalTokens
	run.TotalCost = agg.TotalCost
	run.PromptTokens, run.CompletionTokens = 0, 0
	run.PromptCost, run.CompletionCost = 0, 0
	if !agg.FirstTokenTime.IsZero() {
		run.FirstTokenTime = agg.FirstTokenTime
	}
	return run
}

// hydrateTraceAggregates fills trace-wide usage onto v2 roots that were read
// from /v2/runs/query, which `trace list` uses for the feedback window on
// servers whose /v2/traces/query does not accept it.
func hydrateTraceAggregates(ctx context.Context, c *client.Client, sessionID string, roots []langsmith.RunSchema) error {
	for start := 0; start < len(roots); start += 100 {
		batch := roots[start:min(start+100, len(roots))]
		ids := make([]string, len(batch))
		earliest := batch[0].StartTime
		for i, r := range batch {
			ids[i] = r.TraceID
			if r.StartTime.Before(earliest) {
				earliest = r.StartTime
			}
		}
		query := langsmith.TraceQueryParams{
			ProjectID: langsmith.F(sessionID),
			TraceIDs:  langsmith.F(ids),
			PageSize:  langsmith.F(int64(len(batch))),
			Selects: langsmith.F([]langsmith.RunSelectField{
				langsmith.RunSelectFieldTraceID,
				langsmith.RunSelectFieldTotalTokens,
				langsmith.RunSelectFieldTotalCost,
				langsmith.RunSelectFieldFirstTokenTime,
			}),
		}
		if !earliest.IsZero() {
			query.MinStartTime = langsmith.F(earliest)
		}
		page, err := c.SDK.Traces.Query(ctx, query)
		if err != nil {
			return fmt.Errorf("querying trace totals (v2): %w", err)
		}
		aggs := make(map[string]langsmith.TraceAggregates, len(page.Items))
		for _, t := range page.Items {
			aggs[t.RootRun.TraceID] = t.TraceAggregates
		}
		for i := range batch {
			if agg, ok := aggs[batch[i].TraceID]; ok {
				batch[i] = withTraceAggregates(batch[i], agg)
			}
		}
	}
	return nil
}

// fetchTraceRuns returns every run in one trace, oldest first. On v2 it reads
// /v2/traces/{trace_id}/runs page by page, which finds the trace without a
// start-time window; since, when set, keeps only runs that
// started at or after it. v1 queries runs by trace from v1Start and caps the
// result at traceRunsV1Limit.
func fetchTraceRuns(ctx context.Context, c *client.Client, sessionID, traceID string, v1Start, since time.Time, v1Select []langsmith.RunQueryParamsSelect, v2Selects []langsmith.RunSelectField) ([]langsmith.RunSchema, error) {
	useV2, err := c.UseV2API(ctx)
	if err != nil {
		return nil, err
	}
	if !useV2 {
		params := langsmith.RunQueryParams{
			Trace: langsmith.F(traceID),
			Order: langsmith.F(langsmith.RunQueryParamsOrderAsc),
		}
		if v1Select != nil {
			params.Select = langsmith.F(v1Select)
		}
		if !v1Start.IsZero() {
			params.StartTime = langsmith.F(v1Start)
		}
		return queryRuns(ctx, c, params, sessionID, traceRunsV1Limit, 0)
	}

	selects := make([]langsmith.TraceListRunsParamsSelect, len(v2Selects))
	for i, s := range v2Selects {
		selects[i] = langsmith.TraceListRunsParamsSelect(s)
	}
	unpaged := langsmith.TraceListRunsParams{
		ProjectID: langsmith.F(sessionID),
		Selects:   langsmith.F(selects),
	}
	// The endpoint takes both bounds or neither.
	if !since.IsZero() {
		unpaged.MinStartTime = langsmith.F(since)
		unpaged.MaxStartTime = langsmith.F(time.Now().UTC())
	}
	// Servers without trace paging ignore page_size and return the whole trace
	// with no next_cursor, which ends the walk after one page.
	paged := unpaged
	paged.PageSize = langsmith.F(int64(traceRunsV2PageSize))
	// While a project is split between storage backends, each page request
	// can land on either one, and a cursor from the other backend restarts at
	// page one. Walk the pages again a few times before falling back to one
	// unpaged request: the whole trace in one response can exceed the native
	// reader's response limit even when every page fits.
	walk := func() ([]langsmith.RunSchema, error) {
		var runs []langsmith.RunSchema
		var err error
		restarted := true
		for attempt := 0; err == nil && restarted && attempt < traceRunsV2PagedAttempts; attempt++ {
			runs, restarted, err = listTraceRunPages(ctx, c, traceID, paged)
		}
		if err == nil && restarted {
			runs, _, err = listTraceRunPages(ctx, c, traceID, unpaged)
		}
		return runs, err
	}
	runs, err := walk()
	if start, ok := shortenV2Start(err, unpaged.MinStartTime.Value, unpaged.MaxStartTime.Value); ok {
		unpaged.MinStartTime = langsmith.F(start)
		paged.MinStartTime = langsmith.F(start)
		runs, err = walk()
	}
	if err != nil {
		return nil, fmt.Errorf("querying trace runs (v2): %w", err)
	}
	// The endpoint does not order its items.
	sort.SliceStable(runs, func(i, j int) bool {
		if !runs[i].StartTime.Equal(runs[j].StartTime) {
			return runs[i].StartTime.Before(runs[j].StartTime)
		}
		return runs[i].DottedOrder < runs[j].DottedOrder
	})
	return runs, nil
}

// listTraceRunPages follows next_cursor through every page of a trace's runs.
// restarted reports a page that repeated a run already read, which means the
// walk started over, and the runs read so far should be discarded.
func listTraceRunPages(ctx context.Context, c *client.Client, traceID string, params langsmith.TraceListRunsParams) (runs []langsmith.RunSchema, restarted bool, err error) {
	seen := map[string]bool{}
	page, err := c.SDK.Traces.ListRuns(ctx, traceID, params)
	for err == nil && page != nil && len(page.Items) > 0 {
		for _, r := range page.Items {
			if seen[r.ID] {
				return nil, true, nil
			}
			seen[r.ID] = true
			runs = append(runs, runV2ToSchema(r))
		}
		page, err = page.GetNextPage()
	}
	return runs, false, err
}
