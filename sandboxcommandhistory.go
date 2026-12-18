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

// SandboxCommandHistoryService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSandboxCommandHistoryService] method instead.
type SandboxCommandHistoryService struct {
	Options []option.RequestOption
}

// NewSandboxCommandHistoryService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewSandboxCommandHistoryService(opts ...option.RequestOption) (r *SandboxCommandHistoryService) {
	r = &SandboxCommandHistoryService{}
	r.Options = opts
	return
}

// Beta: these log reads may change in incompatible ways before general
// availability. Return metadata for one retained Execute API command. History
// remains readable while the sandbox is stopped. Access requires the sandbox
// creator or sandboxes:exec. Capture and retention may be incomplete; UNKNOWN
// status has no known exit result.
func (r *SandboxCommandHistoryService) Get(ctx context.Context, sandboxID string, commandID string, opts ...option.RequestOption) (res *CommandHistory, err error) {
	opts = slices.Concat(r.Options, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	if commandID == "" {
		err = errors.New("missing required command_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("command_id", commandID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/commands/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// GET with body payload — no resources created. Returns the commands matching the
// query passed as the request payload: retained Execute API commands, newest
// first. Beta: these log reads may change in incompatible ways before general
// availability. A cursor continues the first page's listing; even a short or empty
// page may return next_cursor. Continue until next_cursor is null. cursor and
// since are mutually exclusive. Every response carries a tail_cursor; a request
// with since set to it returns the commands that started or changed since, with
// tail_overflow when more changed than page_size; reload the first page when
// tail_overflow is true. History remains readable while the sandbox is stopped.
// Access requires the sandbox creator or sandboxes:exec. Capture and retention may
// be incomplete; UNKNOWN status has no known exit result.
func (r *SandboxCommandHistoryService) Query(ctx context.Context, sandboxID string, body SandboxCommandHistoryQueryParams, opts ...option.RequestOption) (res *SandboxCommandHistoryQueryResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/commands/query", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Beta: these log reads may change in incompatible ways before general
// availability. Return retained stdout and stderr with timing spans, continuing
// from an opaque byte-position cursor. Each stream's data is base64-encoded
// arbitrary bytes; offsets and sizes refer to decoded bytes. Events describe spans
// within those bytes, with optional observation timestamps in Unix microseconds. A
// truncated stream may skip bytes. is_eof describes the current captured output,
// not command completion; more output may arrive later. Output remains readable
// while the sandbox is stopped. Access requires the sandbox creator or
// sandboxes:exec.
func (r *SandboxCommandHistoryService) GetOutput(ctx context.Context, sandboxID string, commandID string, query SandboxCommandHistoryGetOutputParams, opts ...option.RequestOption) (res *SandboxCommandHistoryGetOutputResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	if commandID == "" {
		err = errors.New("missing required command_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("command_id", commandID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/commands/%s/output", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

type CommandHistory struct {
	ID                   string                      `json:"id"`
	Command              string                      `json:"command"`
	DurationMs           int64                       `json:"duration_ms"`
	ExitCode             int64                       `json:"exit_code"`
	FinishedAt           time.Time                   `json:"finished_at" format:"date-time"`
	IsCommandTruncated   bool                        `json:"is_command_truncated"`
	IsPty                bool                        `json:"is_pty"`
	MatchSources         []CommandHistoryMatchSource `json:"match_sources"`
	OutputCapture        CommandHistoryOutputCapture `json:"output_capture"`
	StartedAt            time.Time                   `json:"started_at" format:"date-time"`
	Status               CommandHistoryStatus        `json:"status"`
	StderrSizeBytes      int64                       `json:"stderr_size_bytes"`
	StderrTruncatedBytes int64                       `json:"stderr_truncated_bytes"`
	StdoutSizeBytes      int64                       `json:"stdout_size_bytes"`
	StdoutTruncatedBytes int64                       `json:"stdout_truncated_bytes"`
	Transport            CommandHistoryTransport     `json:"transport"`
	JSON                 commandHistoryJSON          `json:"-"`
}

// commandHistoryJSON contains the JSON metadata for the struct [CommandHistory]
type commandHistoryJSON struct {
	ID                   apijson.Field
	Command              apijson.Field
	DurationMs           apijson.Field
	ExitCode             apijson.Field
	FinishedAt           apijson.Field
	IsCommandTruncated   apijson.Field
	IsPty                apijson.Field
	MatchSources         apijson.Field
	OutputCapture        apijson.Field
	StartedAt            apijson.Field
	Status               apijson.Field
	StderrSizeBytes      apijson.Field
	StderrTruncatedBytes apijson.Field
	StdoutSizeBytes      apijson.Field
	StdoutTruncatedBytes apijson.Field
	Transport            apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *CommandHistory) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r commandHistoryJSON) RawJSON() string {
	return r.raw
}

type CommandHistoryMatchSource string

const (
	CommandHistoryMatchSourceCommand CommandHistoryMatchSource = "COMMAND"
	CommandHistoryMatchSourceStdout  CommandHistoryMatchSource = "STDOUT"
	CommandHistoryMatchSourceStderr  CommandHistoryMatchSource = "STDERR"
)

func (r CommandHistoryMatchSource) IsKnown() bool {
	switch r {
	case CommandHistoryMatchSourceCommand, CommandHistoryMatchSourceStdout, CommandHistoryMatchSourceStderr:
		return true
	}
	return false
}

type CommandHistoryOutputCapture string

const (
	CommandHistoryOutputCaptureNotCaptured CommandHistoryOutputCapture = "NOT_CAPTURED"
	CommandHistoryOutputCapturePartial     CommandHistoryOutputCapture = "PARTIAL"
	CommandHistoryOutputCaptureComplete    CommandHistoryOutputCapture = "COMPLETE"
)

func (r CommandHistoryOutputCapture) IsKnown() bool {
	switch r {
	case CommandHistoryOutputCaptureNotCaptured, CommandHistoryOutputCapturePartial, CommandHistoryOutputCaptureComplete:
		return true
	}
	return false
}

type CommandHistoryStatus string

const (
	CommandHistoryStatusRunning   CommandHistoryStatus = "RUNNING"
	CommandHistoryStatusSucceeded CommandHistoryStatus = "SUCCEEDED"
	CommandHistoryStatusFailed    CommandHistoryStatus = "FAILED"
	CommandHistoryStatusUnknown   CommandHistoryStatus = "UNKNOWN"
)

func (r CommandHistoryStatus) IsKnown() bool {
	switch r {
	case CommandHistoryStatusRunning, CommandHistoryStatusSucceeded, CommandHistoryStatusFailed, CommandHistoryStatusUnknown:
		return true
	}
	return false
}

type CommandHistoryTransport string

const (
	CommandHistoryTransportHTTP      CommandHistoryTransport = "HTTP"
	CommandHistoryTransportSse       CommandHistoryTransport = "SSE"
	CommandHistoryTransportWebsocket CommandHistoryTransport = "WEBSOCKET"
)

func (r CommandHistoryTransport) IsKnown() bool {
	switch r {
	case CommandHistoryTransportHTTP, CommandHistoryTransportSse, CommandHistoryTransportWebsocket:
		return true
	}
	return false
}

type SandboxCommandHistoryQueryResponse struct {
	Items        []CommandHistory                       `json:"items"`
	NextCursor   string                                 `json:"next_cursor" api:"nullable"`
	TailCursor   string                                 `json:"tail_cursor"`
	TailOverflow bool                                   `json:"tail_overflow"`
	JSON         sandboxCommandHistoryQueryResponseJSON `json:"-"`
}

// sandboxCommandHistoryQueryResponseJSON contains the JSON metadata for the struct
// [SandboxCommandHistoryQueryResponse]
type sandboxCommandHistoryQueryResponseJSON struct {
	Items        apijson.Field
	NextCursor   apijson.Field
	TailCursor   apijson.Field
	TailOverflow apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *SandboxCommandHistoryQueryResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryQueryResponseJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponse struct {
	CommandID string                                       `json:"command_id"`
	Cursor    string                                       `json:"cursor"`
	Stderr    SandboxCommandHistoryGetOutputResponseStderr `json:"stderr"`
	Stdout    SandboxCommandHistoryGetOutputResponseStdout `json:"stdout"`
	JSON      sandboxCommandHistoryGetOutputResponseJSON   `json:"-"`
}

// sandboxCommandHistoryGetOutputResponseJSON contains the JSON metadata for the
// struct [SandboxCommandHistoryGetOutputResponse]
type sandboxCommandHistoryGetOutputResponseJSON struct {
	CommandID   apijson.Field
	Cursor      apijson.Field
	Stderr      apijson.Field
	Stdout      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *SandboxCommandHistoryGetOutputResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryGetOutputResponseJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponseStderr struct {
	Data                 string                                              `json:"data" format:"byte"`
	DataOffsetBytes      int64                                               `json:"data_offset_bytes"`
	Events               []SandboxCommandHistoryGetOutputResponseStderrEvent `json:"events"`
	IsEof                bool                                                `json:"is_eof"`
	IsTruncated          bool                                                `json:"is_truncated"`
	NextOffsetBytes      int64                                               `json:"next_offset_bytes"`
	RequestedOffsetBytes int64                                               `json:"requested_offset_bytes"`
	TotalSizeBytes       int64                                               `json:"total_size_bytes"`
	JSON                 sandboxCommandHistoryGetOutputResponseStderrJSON    `json:"-"`
}

// sandboxCommandHistoryGetOutputResponseStderrJSON contains the JSON metadata for
// the struct [SandboxCommandHistoryGetOutputResponseStderr]
type sandboxCommandHistoryGetOutputResponseStderrJSON struct {
	Data                 apijson.Field
	DataOffsetBytes      apijson.Field
	Events               apijson.Field
	IsEof                apijson.Field
	IsTruncated          apijson.Field
	NextOffsetBytes      apijson.Field
	RequestedOffsetBytes apijson.Field
	TotalSizeBytes       apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *SandboxCommandHistoryGetOutputResponseStderr) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryGetOutputResponseStderrJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponseStderrEvent struct {
	DataOffsetBytes int64                                                    `json:"data_offset_bytes"`
	SizeBytes       int64                                                    `json:"size_bytes"`
	Stream          SandboxCommandHistoryGetOutputResponseStderrEventsStream `json:"stream"`
	TimestampMicros int64                                                    `json:"timestamp_micros"`
	JSON            sandboxCommandHistoryGetOutputResponseStderrEventJSON    `json:"-"`
}

// sandboxCommandHistoryGetOutputResponseStderrEventJSON contains the JSON metadata
// for the struct [SandboxCommandHistoryGetOutputResponseStderrEvent]
type sandboxCommandHistoryGetOutputResponseStderrEventJSON struct {
	DataOffsetBytes apijson.Field
	SizeBytes       apijson.Field
	Stream          apijson.Field
	TimestampMicros apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *SandboxCommandHistoryGetOutputResponseStderrEvent) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryGetOutputResponseStderrEventJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponseStderrEventsStream string

const (
	SandboxCommandHistoryGetOutputResponseStderrEventsStreamStdout SandboxCommandHistoryGetOutputResponseStderrEventsStream = "STDOUT"
	SandboxCommandHistoryGetOutputResponseStderrEventsStreamStderr SandboxCommandHistoryGetOutputResponseStderrEventsStream = "STDERR"
)

func (r SandboxCommandHistoryGetOutputResponseStderrEventsStream) IsKnown() bool {
	switch r {
	case SandboxCommandHistoryGetOutputResponseStderrEventsStreamStdout, SandboxCommandHistoryGetOutputResponseStderrEventsStreamStderr:
		return true
	}
	return false
}

type SandboxCommandHistoryGetOutputResponseStdout struct {
	Data                 string                                              `json:"data" format:"byte"`
	DataOffsetBytes      int64                                               `json:"data_offset_bytes"`
	Events               []SandboxCommandHistoryGetOutputResponseStdoutEvent `json:"events"`
	IsEof                bool                                                `json:"is_eof"`
	IsTruncated          bool                                                `json:"is_truncated"`
	NextOffsetBytes      int64                                               `json:"next_offset_bytes"`
	RequestedOffsetBytes int64                                               `json:"requested_offset_bytes"`
	TotalSizeBytes       int64                                               `json:"total_size_bytes"`
	JSON                 sandboxCommandHistoryGetOutputResponseStdoutJSON    `json:"-"`
}

// sandboxCommandHistoryGetOutputResponseStdoutJSON contains the JSON metadata for
// the struct [SandboxCommandHistoryGetOutputResponseStdout]
type sandboxCommandHistoryGetOutputResponseStdoutJSON struct {
	Data                 apijson.Field
	DataOffsetBytes      apijson.Field
	Events               apijson.Field
	IsEof                apijson.Field
	IsTruncated          apijson.Field
	NextOffsetBytes      apijson.Field
	RequestedOffsetBytes apijson.Field
	TotalSizeBytes       apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *SandboxCommandHistoryGetOutputResponseStdout) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryGetOutputResponseStdoutJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponseStdoutEvent struct {
	DataOffsetBytes int64                                                    `json:"data_offset_bytes"`
	SizeBytes       int64                                                    `json:"size_bytes"`
	Stream          SandboxCommandHistoryGetOutputResponseStdoutEventsStream `json:"stream"`
	TimestampMicros int64                                                    `json:"timestamp_micros"`
	JSON            sandboxCommandHistoryGetOutputResponseStdoutEventJSON    `json:"-"`
}

// sandboxCommandHistoryGetOutputResponseStdoutEventJSON contains the JSON metadata
// for the struct [SandboxCommandHistoryGetOutputResponseStdoutEvent]
type sandboxCommandHistoryGetOutputResponseStdoutEventJSON struct {
	DataOffsetBytes apijson.Field
	SizeBytes       apijson.Field
	Stream          apijson.Field
	TimestampMicros apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *SandboxCommandHistoryGetOutputResponseStdoutEvent) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxCommandHistoryGetOutputResponseStdoutEventJSON) RawJSON() string {
	return r.raw
}

type SandboxCommandHistoryGetOutputResponseStdoutEventsStream string

const (
	SandboxCommandHistoryGetOutputResponseStdoutEventsStreamStdout SandboxCommandHistoryGetOutputResponseStdoutEventsStream = "STDOUT"
	SandboxCommandHistoryGetOutputResponseStdoutEventsStreamStderr SandboxCommandHistoryGetOutputResponseStdoutEventsStream = "STDERR"
)

func (r SandboxCommandHistoryGetOutputResponseStdoutEventsStream) IsKnown() bool {
	switch r {
	case SandboxCommandHistoryGetOutputResponseStdoutEventsStreamStdout, SandboxCommandHistoryGetOutputResponseStdoutEventsStreamStderr:
		return true
	}
	return false
}

type SandboxCommandHistoryQueryParams struct {
	Cursor  param.Field[string]                                  `json:"cursor"`
	Filters param.Field[SandboxCommandHistoryQueryParamsFilters] `json:"filters"`
	// Maximum commands per page.
	PageSize param.Field[int64]  `json:"page_size"`
	Since    param.Field[string] `json:"since"`
}

func (r SandboxCommandHistoryQueryParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type SandboxCommandHistoryQueryParamsFilters struct {
	SearchContains param.Field[string]                                             `json:"search_contains"`
	StartedAfter   param.Field[time.Time]                                          `json:"started_after" format:"date-time"`
	StartedBefore  param.Field[time.Time]                                          `json:"started_before" format:"date-time"`
	Status         param.Field[[]SandboxCommandHistoryQueryParamsFiltersStatus]    `json:"status"`
	Transport      param.Field[[]SandboxCommandHistoryQueryParamsFiltersTransport] `json:"transport"`
}

func (r SandboxCommandHistoryQueryParamsFilters) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type SandboxCommandHistoryQueryParamsFiltersStatus string

const (
	SandboxCommandHistoryQueryParamsFiltersStatusRunning   SandboxCommandHistoryQueryParamsFiltersStatus = "RUNNING"
	SandboxCommandHistoryQueryParamsFiltersStatusSucceeded SandboxCommandHistoryQueryParamsFiltersStatus = "SUCCEEDED"
	SandboxCommandHistoryQueryParamsFiltersStatusFailed    SandboxCommandHistoryQueryParamsFiltersStatus = "FAILED"
	SandboxCommandHistoryQueryParamsFiltersStatusUnknown   SandboxCommandHistoryQueryParamsFiltersStatus = "UNKNOWN"
)

func (r SandboxCommandHistoryQueryParamsFiltersStatus) IsKnown() bool {
	switch r {
	case SandboxCommandHistoryQueryParamsFiltersStatusRunning, SandboxCommandHistoryQueryParamsFiltersStatusSucceeded, SandboxCommandHistoryQueryParamsFiltersStatusFailed, SandboxCommandHistoryQueryParamsFiltersStatusUnknown:
		return true
	}
	return false
}

type SandboxCommandHistoryQueryParamsFiltersTransport string

const (
	SandboxCommandHistoryQueryParamsFiltersTransportHTTP      SandboxCommandHistoryQueryParamsFiltersTransport = "HTTP"
	SandboxCommandHistoryQueryParamsFiltersTransportSse       SandboxCommandHistoryQueryParamsFiltersTransport = "SSE"
	SandboxCommandHistoryQueryParamsFiltersTransportWebsocket SandboxCommandHistoryQueryParamsFiltersTransport = "WEBSOCKET"
)

func (r SandboxCommandHistoryQueryParamsFiltersTransport) IsKnown() bool {
	switch r {
	case SandboxCommandHistoryQueryParamsFiltersTransportHTTP, SandboxCommandHistoryQueryParamsFiltersTransportSse, SandboxCommandHistoryQueryParamsFiltersTransportWebsocket:
		return true
	}
	return false
}

type SandboxCommandHistoryGetOutputParams struct {
	// Output continuation cursor; omit to start at the beginning
	Cursor param.Field[string] `query:"cursor"`
	// Maximum bytes returned per stream
	MaxBytesPerStream param.Field[int64] `query:"max_bytes_per_stream"`
	// Maximum timing spans per stream
	MaxEventsPerStream param.Field[int64] `query:"max_events_per_stream"`
}

// URLQuery serializes [SandboxCommandHistoryGetOutputParams]'s query parameters as
// `url.Values`.
func (r SandboxCommandHistoryGetOutputParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
