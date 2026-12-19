package cmd

import (
	"context"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
)

// sessionRow holds the fields the CLI prints for a tracing project or
// experiment, read from either the v1 or the v2 sessions list.
type sessionRow struct {
	ID                 string
	Name               string
	Description        string
	ReferenceDatasetID string
	RunCount           int64
	TotalTokens        int64
	HasTokens          bool
	LatencyP50         float64
	HasLatencyP50      bool
	LatencyP99         float64
	HasLatencyP99      bool
	ErrorRate          float64
	HasErrorRate       bool
	TotalCost          any // float64, or nil when the API returned null
	FeedbackStats      map[string]any
	StartTime          time.Time
	LastRunStartTime   time.Time
}

// sessionQuery selects sessions to list. Experiments picks experiments only;
// otherwise only tracing projects and agents are listed.
type sessionQuery struct {
	Experiments  bool
	Name         string
	NameContains string
	DatasetID    string
}

// listSessions returns up to limit sessions (all when limit <= 0) with run
// statistics, newest first. It reads GET /api/v2/sessions, and the v1 list on
// self-hosted versions that don't serve v2.
func listSessions(ctx context.Context, c *client.Client, q sessionQuery, limit int) ([]sessionRow, error) {
	v2, err := c.SupportsSessionsListV2(ctx)
	if err != nil {
		return nil, err
	}
	if v2 {
		return listSessionsV2(ctx, c, q, limit)
	}
	return listSessionsV1(ctx, c, q, limit)
}

func listSessionsV2(ctx context.Context, c *client.Client, q sessionQuery, limit int) ([]sessionRow, error) {
	types := []langsmith.SessionListV2ParamsType{
		langsmith.SessionListV2ParamsTypeProject,
		langsmith.SessionListV2ParamsTypeAgent,
	}
	if q.Experiments {
		types = []langsmith.SessionListV2ParamsType{langsmith.SessionListV2ParamsTypeExperiment}
	}
	params := langsmith.SessionListV2Params{
		Type:         langsmith.F(types),
		IncludeStats: langsmith.F(true),
		PageSize:     langsmith.F(sessionPageSize(limit, 100)),
	}
	if q.Name != "" {
		params.Name = langsmith.F(q.Name)
	}
	if q.NameContains != "" {
		params.NameContains = langsmith.F(q.NameContains)
	}
	if q.DatasetID != "" {
		params.ReferenceDatasetID = langsmith.F([]string{q.DatasetID})
	}
	var rows []sessionRow
	pager := c.SDK.Sessions.ListV2AutoPaging(ctx, params)
	for pager.Next() {
		rows = append(rows, sessionRowFromV2(pager.Current()))
		if limit > 0 && len(rows) >= limit {
			break
		}
	}
	return rows, pager.Err()
}

func listSessionsV1(ctx context.Context, c *client.Client, q sessionQuery, limit int) ([]sessionRow, error) {
	params := langsmith.SessionListParams{
		Limit:         langsmith.F(sessionPageSize(limit, 20)),
		ReferenceFree: langsmith.F(!q.Experiments),
		IncludeStats:  langsmith.F(true),
	}
	if q.Name != "" {
		params.Name = langsmith.F(q.Name)
	}
	if q.NameContains != "" {
		params.NameContains = langsmith.F(q.NameContains)
	}
	if q.DatasetID != "" {
		params.ReferenceDataset = langsmith.F([]string{q.DatasetID})
	}
	var rows []sessionRow
	pager := c.SDK.Sessions.ListAutoPaging(ctx, params) //nolint:staticcheck // self-hosted before 0.18.23 has no v2 list
	for pager.Next() {
		rows = append(rows, sessionRowFromV1(pager.Current()))
		if limit > 0 && len(rows) >= limit {
			break
		}
	}
	return rows, pager.Err()
}

// sessionPageSize is limit capped at max, or max when limit <= 0.
func sessionPageSize(limit, max int) int64 {
	if limit > 0 && limit < max {
		return int64(limit)
	}
	return int64(max)
}

func sessionRowFromV2(s langsmith.Session) sessionRow {
	row := sessionRow{
		ID:                 s.ID,
		Name:               s.Name,
		Description:        s.Description,
		ReferenceDatasetID: s.ReferenceDatasetID,
		RunCount:           s.RunCount,
		TotalTokens:        s.TotalTokens,
		HasTokens:          present(s.JSON.TotalTokens.IsNull(), s.JSON.TotalTokens.IsMissing()),
		LatencyP50:         s.LatencyP50,
		HasLatencyP50:      present(s.JSON.LatencyP50.IsNull(), s.JSON.LatencyP50.IsMissing()),
		LatencyP99:         s.LatencyP99,
		HasLatencyP99:      present(s.JSON.LatencyP99.IsNull(), s.JSON.LatencyP99.IsMissing()),
		ErrorRate:          s.ErrorRate,
		HasErrorRate:       present(s.JSON.ErrorRate.IsNull(), s.JSON.ErrorRate.IsMissing()),
		StartTime:          s.StartTime,
		LastRunStartTime:   s.LastRunStartTime,
	}
	if !s.JSON.TotalCost.IsNull() {
		row.TotalCost = s.TotalCost
	}
	// v2 spells feedback stat types in upper case; v1 output used lower case.
	row.FeedbackStats = lowerFeedbackStatTypes(s.JSON.FeedbackStats.Raw())
	return row
}

func sessionRowFromV1(p langsmith.TracerSession) sessionRow {
	row := sessionRow{
		ID:                 p.ID,
		Name:               p.Name,
		Description:        p.Description,
		ReferenceDatasetID: p.ReferenceDatasetID,
		RunCount:           p.RunCount,
		TotalTokens:        p.TotalTokens,
		HasTokens:          present(p.JSON.TotalTokens.IsNull(), p.JSON.TotalTokens.IsMissing()),
		LatencyP50:         p.LatencyP50,
		HasLatencyP50:      present(p.JSON.LatencyP50.IsNull(), p.JSON.LatencyP50.IsMissing()),
		LatencyP99:         p.LatencyP99,
		HasLatencyP99:      present(p.JSON.LatencyP99.IsNull(), p.JSON.LatencyP99.IsMissing()),
		ErrorRate:          p.ErrorRate,
		HasErrorRate:       present(p.JSON.ErrorRate.IsNull(), p.JSON.ErrorRate.IsMissing()),
		TotalCost:          projectTotalCost(p),
		FeedbackStats:      p.FeedbackStats,
		StartTime:          p.StartTime,
		LastRunStartTime:   p.LastRunStartTime,
	}
	return row
}

func present(isNull, isMissing bool) bool { return !isNull && !isMissing }
