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
)

// SandboxNetworkLogService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSandboxNetworkLogService] method instead.
type SandboxNetworkLogService struct {
	Options []option.RequestOption
}

// NewSandboxNetworkLogService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewSandboxNetworkLogService(opts ...option.RequestOption) (r *SandboxNetworkLogService) {
	r = &SandboxNetworkLogService{}
	r.Options = opts
	return
}

// Beta: these log reads may change in incompatible ways before general
// availability. Return retained metadata for one network activity. Readable while
// the sandbox is stopped. Only retained traffic metadata is returned, not request
// or response bodies, headers, URL paths, or query strings. Capture may be
// incomplete; an empty result does not prove that no traffic occurred. Access
// requires the sandbox creator or sandboxes:exec.
func (r *SandboxNetworkLogService) Get(ctx context.Context, sandboxID string, activityID string, opts ...option.RequestOption) (res *NetworkActivity, err error) {
	opts = slices.Concat(r.Options, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	if activityID == "" {
		err = errors.New("missing required activity_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("activity_id", activityID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/network-logs/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// GET with body payload — no resources created. Returns the network activities
// matching the query passed as the request payload. Beta: these log reads may
// change in incompatible ways before general availability. Search retained network
// metadata using bounded structured filters and a snapshot cursor, newest first by
// start. Even a short or empty page may return next_cursor; continue until
// next_cursor is null. Every response carries a tail_cursor; a request with since
// set to it returns the activities that started or changed since, with
// tail_overflow when more changed than page_size; reload the first page when
// tail_overflow is true. Readable while the sandbox is stopped. Only retained
// traffic metadata is returned, not request or response bodies, headers, URL
// paths, or query strings. Capture may be incomplete; an empty result does not
// prove that no traffic occurred. Access requires the sandbox creator or
// sandboxes:exec.
func (r *SandboxNetworkLogService) Query(ctx context.Context, sandboxID string, body SandboxNetworkLogQueryParams, opts ...option.RequestOption) (res *SandboxNetworkLogQueryResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if sandboxID == "" {
		err = errors.New("missing required sandbox_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("sandbox_id", sandboxID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sandboxes/%s/network-logs/query", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

type NetworkActivity struct {
	ActivityID       string                    `json:"activity_id"`
	ActivityVersion  int64                     `json:"activity_version"`
	AggregationCount int64                     `json:"aggregation_count"`
	AggregationUnit  string                    `json:"aggregation_unit"`
	AuthVerdict      string                    `json:"auth_verdict"`
	ByteScope        string                    `json:"byte_scope"`
	BytesReceived    int64                     `json:"bytes_received"`
	BytesSent        int64                     `json:"bytes_sent"`
	Decisions        []NetworkActivityDecision `json:"decisions"`
	DestinationHost  string                    `json:"destination_host"`
	DestinationIP    string                    `json:"destination_ip"`
	DestinationPort  int64                     `json:"destination_port"`
	Direction        string                    `json:"direction"`
	DNSQueryType     int64                     `json:"dns_query_type"`
	DNSResponseCode  int64                     `json:"dns_response_code"`
	EndedAt          time.Time                 `json:"ended_at" format:"date-time"`
	EventID          string                    `json:"event_id"`
	FailureReason    string                    `json:"failure_reason"`
	GuestReported    bool                      `json:"guest_reported"`
	HTTPStatus       int64                     `json:"http_status"`
	Method           string                    `json:"method"`
	ObservedAt       time.Time                 `json:"observed_at" format:"date-time"`
	Outcome          string                    `json:"outcome"`
	ParentActivityID string                    `json:"parent_activity_id"`
	PolicyVerdict    string                    `json:"policy_verdict"`
	ProducerID       string                    `json:"producer_id"`
	ProducerSequence int64                     `json:"producer_sequence"`
	Protocol         string                    `json:"protocol"`
	ResponseOrigin   string                    `json:"response_origin"`
	ServicePort      int64                     `json:"service_port"`
	Source           string                    `json:"source"`
	Sources          []string                  `json:"sources"`
	StartedAt        time.Time                 `json:"started_at" format:"date-time"`
	Visibility       string                    `json:"visibility"`
	JSON             networkActivityJSON       `json:"-"`
}

// networkActivityJSON contains the JSON metadata for the struct [NetworkActivity]
type networkActivityJSON struct {
	ActivityID       apijson.Field
	ActivityVersion  apijson.Field
	AggregationCount apijson.Field
	AggregationUnit  apijson.Field
	AuthVerdict      apijson.Field
	ByteScope        apijson.Field
	BytesReceived    apijson.Field
	BytesSent        apijson.Field
	Decisions        apijson.Field
	DestinationHost  apijson.Field
	DestinationIP    apijson.Field
	DestinationPort  apijson.Field
	Direction        apijson.Field
	DNSQueryType     apijson.Field
	DNSResponseCode  apijson.Field
	EndedAt          apijson.Field
	EventID          apijson.Field
	FailureReason    apijson.Field
	GuestReported    apijson.Field
	HTTPStatus       apijson.Field
	Method           apijson.Field
	ObservedAt       apijson.Field
	Outcome          apijson.Field
	ParentActivityID apijson.Field
	PolicyVerdict    apijson.Field
	ProducerID       apijson.Field
	ProducerSequence apijson.Field
	Protocol         apijson.Field
	ResponseOrigin   apijson.Field
	ServicePort      apijson.Field
	Source           apijson.Field
	Sources          apijson.Field
	StartedAt        apijson.Field
	Visibility       apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *NetworkActivity) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r networkActivityJSON) RawJSON() string {
	return r.raw
}

type NetworkActivityDecision struct {
	Layer    string                      `json:"layer"`
	Reason   string                      `json:"reason"`
	Revision string                      `json:"revision"`
	Verdict  string                      `json:"verdict"`
	JSON     networkActivityDecisionJSON `json:"-"`
}

// networkActivityDecisionJSON contains the JSON metadata for the struct
// [NetworkActivityDecision]
type networkActivityDecisionJSON struct {
	Layer       apijson.Field
	Reason      apijson.Field
	Revision    apijson.Field
	Verdict     apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *NetworkActivityDecision) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r networkActivityDecisionJSON) RawJSON() string {
	return r.raw
}

type SandboxNetworkLogQueryResponse struct {
	Coverage     SandboxNetworkLogQueryResponseCoverage `json:"coverage"`
	Items        []NetworkActivity                      `json:"items"`
	NextCursor   string                                 `json:"next_cursor" api:"nullable"`
	SnapshotAt   time.Time                              `json:"snapshot_at" format:"date-time"`
	TailCursor   string                                 `json:"tail_cursor"`
	TailOverflow bool                                   `json:"tail_overflow"`
	JSON         sandboxNetworkLogQueryResponseJSON     `json:"-"`
}

// sandboxNetworkLogQueryResponseJSON contains the JSON metadata for the struct
// [SandboxNetworkLogQueryResponse]
type sandboxNetworkLogQueryResponseJSON struct {
	Coverage     apijson.Field
	Items        apijson.Field
	NextCursor   apijson.Field
	SnapshotAt   apijson.Field
	TailCursor   apijson.Field
	TailOverflow apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *SandboxNetworkLogQueryResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxNetworkLogQueryResponseJSON) RawJSON() string {
	return r.raw
}

type SandboxNetworkLogQueryResponseCoverage struct {
	// This is persisted loss disposition only, not every missing observation.
	AcknowledgedDropped string `json:"acknowledged_dropped"`
	Reason              string `json:"reason"`
	// Registration does not establish that a source is healthy or complete.
	RegisteredSources  []string                                   `json:"registered_sources"`
	RetentionTruncated bool                                       `json:"retention_truncated"`
	State              string                                     `json:"state"`
	JSON               sandboxNetworkLogQueryResponseCoverageJSON `json:"-"`
}

// sandboxNetworkLogQueryResponseCoverageJSON contains the JSON metadata for the
// struct [SandboxNetworkLogQueryResponseCoverage]
type sandboxNetworkLogQueryResponseCoverageJSON struct {
	AcknowledgedDropped apijson.Field
	Reason              apijson.Field
	RegisteredSources   apijson.Field
	RetentionTruncated  apijson.Field
	State               apijson.Field
	raw                 string
	ExtraFields         map[string]apijson.Field
}

func (r *SandboxNetworkLogQueryResponseCoverage) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sandboxNetworkLogQueryResponseCoverageJSON) RawJSON() string {
	return r.raw
}

type SandboxNetworkLogQueryParams struct {
	AuthVerdicts     param.Field[[]string]  `json:"auth_verdicts"`
	Cursor           param.Field[string]    `json:"cursor"`
	Destination      param.Field[string]    `json:"destination"`
	DestinationPorts param.Field[[]int64]   `json:"destination_ports"`
	Directions       param.Field[[]string]  `json:"directions"`
	From             param.Field[time.Time] `json:"from" format:"date-time"`
	HTTPStatuses     param.Field[[]int64]   `json:"http_statuses"`
	Methods          param.Field[[]string]  `json:"methods"`
	Outcomes         param.Field[[]string]  `json:"outcomes"`
	// Maximum activities per page.
	PageSize         param.Field[int64]     `json:"page_size"`
	ParentActivityID param.Field[string]    `json:"parent_activity_id"`
	PolicyVerdicts   param.Field[[]string]  `json:"policy_verdicts"`
	Protocols        param.Field[[]string]  `json:"protocols"`
	Search           param.Field[string]    `json:"search"`
	ServicePorts     param.Field[[]int64]   `json:"service_ports"`
	Since            param.Field[string]    `json:"since"`
	Sources          param.Field[[]string]  `json:"sources"`
	To               param.Field[time.Time] `json:"to" format:"date-time"`
	Visibility       param.Field[[]string]  `json:"visibility"`
}

func (r SandboxNetworkLogQueryParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
