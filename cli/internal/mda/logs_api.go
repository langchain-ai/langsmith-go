package mda

// Port of crates/mda/src/langsmith/logs.rs: Agent Server (deploy) logs for a
// deployment.
//
// These live on the host backend's v1 project routes, which are registered
// with include_in_schema=False and therefore absent from the published control
// plane OpenAPI document. The LangSmith deployment UI reads its "Server Logs"
// tab through the same endpoint with the same auth, so treat the shape below
// as an internal contract that may change without a version bump.
//
// A v1 project id is the same identifier as a v2 deployment id.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

const logsRequestTimeout = 60 * time.Second

// LogOrder is the direction a log query reads in.
type LogOrder int

const (
	// LogNewest reads newest first.
	LogNewest LogOrder = iota
	// LogOldest reads oldest first.
	LogOldest
)

func (o LogOrder) wire() string {
	if o == LogOldest {
		return "asc"
	}
	return "desc"
}

// LogLevel is a minimum severity. Its value is what the API expects.
type LogLevel string

// The severities `logs --level` accepts.
const (
	LogDebug    LogLevel = "DEBUG"
	LogInfo     LogLevel = "INFO"
	LogWarning  LogLevel = "WARNING"
	LogError    LogLevel = "ERROR"
	LogCritical LogLevel = "CRITICAL"
)

// LogLevelNames are the values `--level` accepts, in order of severity.
var LogLevelNames = []string{"debug", "info", "warning", "error", "critical"}

// ParseLogLevel parses a `--level` value.
func ParseLogLevel(value string) (LogLevel, error) {
	for _, name := range LogLevelNames {
		if value == name {
			return LogLevel(strings.ToUpper(name)), nil
		}
	}
	return "", fmt.Errorf("invalid value '%s' for '--level <LEVEL>'\n  [possible values: %s]", value, strings.Join(LogLevelNames, ", "))
}

// LogQuery selects a page of log entries.
type LogQuery struct {
	Limit uint32
	Order LogOrder
	// StartTime is an inclusive RFC 3339 lower bound, "" for none.
	StartTime string
	// Level is the minimum severity, "" for all.
	Level LogLevel
	// Offset continues the scan a previous page of the same query stopped at
	// (LogPage.NextOffset), "" to start one.
	Offset string
}

// LogTimestamp is an entry's timestamp: epoch milliseconds or text, depending
// on the backend that stored the entry.
type LogTimestamp struct {
	// IsEpochMillis reports that EpochMillis holds the timestamp, else Text.
	IsEpochMillis bool
	EpochMillis   int64
	Text          string
}

// UnmarshalJSON accepts an integer or a string.
func (t *LogTimestamp) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) > 0 && data[0] == '"' {
		t.IsEpochMillis = false
		return json.Unmarshal(data, &t.Text)
	}
	millis, err := strconv.ParseInt(string(data), 10, 64)
	if err != nil {
		return fmt.Errorf("log timestamp %s is neither an integer nor a string", data)
	}
	t.IsEpochMillis, t.EpochMillis = true, millis
	return nil
}

// LogEntry is one Agent Server log line.
type LogEntry struct {
	ID        string       `json:"id"`
	Timestamp LogTimestamp `json:"timestamp"`
	Level     string       `json:"level"`
	Message   string       `json:"message"`
}

// LogPage is one response from the logs endpoint.
type LogPage struct {
	Logs []LogEntry `json:"logs"`
	// NextOffset is set when the backend stopped before the end of the scan:
	// it bounds how much it reads per request, so a page can be short, or
	// empty, with more behind it.
	NextOffset string `json:"next_offset"`
}

// DeploymentLogs reads a page of a deployment's Agent Server logs.
func (c *Client) DeploymentLogs(ctx context.Context, deploymentID string, query LogQuery) (*LogPage, error) {
	payload := map[string]any{
		"order": query.Order.wire(),
		"limit": query.Limit,
	}
	if query.StartTime != "" {
		payload["start_time"] = query.StartTime
	}
	if query.Level != "" {
		payload["level"] = string(query.Level)
	}
	if query.Offset != "" {
		payload["offset"] = query.Offset
	}

	status, body, err := c.Send(ctx, c.hostBackendURL, http.MethodPost, pathDeployLogs(deploymentID), nil, payload, logsRequestTimeout)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, hostbackend.NewAPIError(status, body)
	}
	page := &LogPage{}
	if len(body) == 0 {
		return page, nil
	}
	if err := json.Unmarshal(body, page); err != nil {
		return nil, fmt.Errorf("failed to decode the Agent Server logs response: %w", err)
	}
	return page, nil
}
