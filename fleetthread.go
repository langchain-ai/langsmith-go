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

// FleetThreadService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewFleetThreadService] method instead.
type FleetThreadService struct {
	Options []option.RequestOption
}

// NewFleetThreadService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewFleetThreadService(opts ...option.RequestOption) (r *FleetThreadService) {
	r = &FleetThreadService{}
	r.Options = opts
	return
}

// Create a thread, optionally bound to an agent. Subsequent runs are started on it
// via `POST /v1/fleet/threads/{thread_id}/runs/stream`.
func (r *FleetThreadService) New(ctx context.Context, body FleetThreadNewParams, opts ...option.RequestOption) (res *FleetThreadNewResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "v1/fleet/threads"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Returns thread metadata, status, and runtime state for the given thread id. A
// thread whose state grew past the size other endpoints will relay is still
// returned in full, with `state_too_large` set — writes to it will fail, so treat
// it as read-only. Past 32 MiB the state cannot be relayed at all and the request
// returns 422. When present, `sandbox.status` reflects the sandbox's current
// status.
func (r *FleetThreadService) Get(ctx context.Context, threadID string, query FleetThreadGetParams, opts ...option.RequestOption) (res *FleetThreadGetResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if threadID == "" {
		err = errors.New("missing required thread_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("thread_id", threadID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("v1/fleet/threads/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Updates thread fields such as title and metadata. Omitted fields are unchanged;
// null values clear fields where supported.
func (r *FleetThreadService) Update(ctx context.Context, threadID string, body FleetThreadUpdateParams, opts ...option.RequestOption) (res *FleetThreadUpdateResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if threadID == "" {
		err = errors.New("missing required thread_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("thread_id", threadID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("v1/fleet/threads/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Returns one page of the caller's recent non-test threads, ordered by latest
// conversation activity. Omit `agent_id` to list across all of the caller's agents
// (an inbox); pass it to scope to a single agent. Results are always limited to
// threads owned by the caller. Returns a slim summary per thread without full
// LangGraph thread state.
//
// Sort order is fixed to recency descending — `state_updated_at` desc nulls last,
// then `updated_at` desc nulls last, then `created_at` desc. By default only
// non-test threads are returned (`test_run=false`); pass `test_run=true` to list
// test-run threads instead. Pagination is cursor-based; pass `next_cursor` from
// the previous response to fetch the next page.
//
// Each thread's `title` is sourced from `metadata.thread_title` (fallback
// `metadata.first_message_preview`) and `last_message` from
// `metadata.last_message_preview`, both written by the agent runtime at the end of
// each turn and lazily backfilled on thread open. Neither requires reading
// `values`, keeping the list query cheap.
//
// Note: `is_pinned` is supported as a temporary filter while pinning lives in
// metadata; it will be removed once pinning becomes a first-class field.
func (r *FleetThreadService) List(ctx context.Context, query FleetThreadListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[FleetThreadListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/fleet/threads"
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

// Returns one page of the caller's recent non-test threads, ordered by latest
// conversation activity. Omit `agent_id` to list across all of the caller's agents
// (an inbox); pass it to scope to a single agent. Results are always limited to
// threads owned by the caller. Returns a slim summary per thread without full
// LangGraph thread state.
//
// Sort order is fixed to recency descending — `state_updated_at` desc nulls last,
// then `updated_at` desc nulls last, then `created_at` desc. By default only
// non-test threads are returned (`test_run=false`); pass `test_run=true` to list
// test-run threads instead. Pagination is cursor-based; pass `next_cursor` from
// the previous response to fetch the next page.
//
// Each thread's `title` is sourced from `metadata.thread_title` (fallback
// `metadata.first_message_preview`) and `last_message` from
// `metadata.last_message_preview`, both written by the agent runtime at the end of
// each turn and lazily backfilled on thread open. Neither requires reading
// `values`, keeping the list query cheap.
//
// Note: `is_pinned` is supported as a temporary filter while pinning lives in
// metadata; it will be removed once pinning becomes a first-class field.
func (r *FleetThreadService) ListAutoPaging(ctx context.Context, query FleetThreadListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[FleetThreadListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// Starts or resumes the sandbox referenced by the thread and returns when it is
// ready. The operation is idempotent. The thread must include
// sandbox.sandbox_slug.
func (r *FleetThreadService) ActivateSandbox(ctx context.Context, threadID string, opts ...option.RequestOption) (res *FleetThreadActivateSandboxResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if threadID == "" {
		err = errors.New("missing required thread_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("thread_id", threadID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("v1/fleet/threads/%s/sandbox-activation", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, nil, &res, opts...)
	return res, err
}

type FleetThreadNewResponse struct {
	ID        string                        `json:"id" format:"uuid"`
	AgentID   string                        `json:"agent_id" format:"uuid"`
	CreatedAt time.Time                     `json:"created_at" format:"date-time"`
	Metadata  map[string]interface{}        `json:"metadata"`
	Sandbox   FleetThreadNewResponseSandbox `json:"sandbox"`
	Status    FleetThreadNewResponseStatus  `json:"status"`
	UpdatedAt time.Time                     `json:"updated_at" format:"date-time"`
	JSON      fleetThreadNewResponseJSON    `json:"-"`
}

// fleetThreadNewResponseJSON contains the JSON metadata for the struct
// [FleetThreadNewResponse]
type fleetThreadNewResponseJSON struct {
	ID          apijson.Field
	AgentID     apijson.Field
	CreatedAt   apijson.Field
	Metadata    apijson.Field
	Sandbox     apijson.Field
	Status      apijson.Field
	UpdatedAt   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadNewResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadNewResponseJSON) RawJSON() string {
	return r.raw
}

type FleetThreadNewResponseSandbox struct {
	SandboxSlug string                              `json:"sandbox_slug" api:"required"`
	Scope       FleetThreadNewResponseSandboxScope  `json:"scope" api:"required"`
	Status      FleetThreadNewResponseSandboxStatus `json:"status" api:"required"`
	JSON        fleetThreadNewResponseSandboxJSON   `json:"-"`
}

// fleetThreadNewResponseSandboxJSON contains the JSON metadata for the struct
// [FleetThreadNewResponseSandbox]
type fleetThreadNewResponseSandboxJSON struct {
	SandboxSlug apijson.Field
	Scope       apijson.Field
	Status      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadNewResponseSandbox) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadNewResponseSandboxJSON) RawJSON() string {
	return r.raw
}

type FleetThreadNewResponseSandboxScope string

const (
	FleetThreadNewResponseSandboxScopeAgent  FleetThreadNewResponseSandboxScope = "agent"
	FleetThreadNewResponseSandboxScopeThread FleetThreadNewResponseSandboxScope = "thread"
)

func (r FleetThreadNewResponseSandboxScope) IsKnown() bool {
	switch r {
	case FleetThreadNewResponseSandboxScopeAgent, FleetThreadNewResponseSandboxScopeThread:
		return true
	}
	return false
}

type FleetThreadNewResponseSandboxStatus string

const (
	FleetThreadNewResponseSandboxStatusProvisioning FleetThreadNewResponseSandboxStatus = "provisioning"
	FleetThreadNewResponseSandboxStatusReady        FleetThreadNewResponseSandboxStatus = "ready"
	FleetThreadNewResponseSandboxStatusFailed       FleetThreadNewResponseSandboxStatus = "failed"
	FleetThreadNewResponseSandboxStatusStopped      FleetThreadNewResponseSandboxStatus = "stopped"
	FleetThreadNewResponseSandboxStatusDeleting     FleetThreadNewResponseSandboxStatus = "deleting"
)

func (r FleetThreadNewResponseSandboxStatus) IsKnown() bool {
	switch r {
	case FleetThreadNewResponseSandboxStatusProvisioning, FleetThreadNewResponseSandboxStatusReady, FleetThreadNewResponseSandboxStatusFailed, FleetThreadNewResponseSandboxStatusStopped, FleetThreadNewResponseSandboxStatusDeleting:
		return true
	}
	return false
}

type FleetThreadNewResponseStatus string

const (
	FleetThreadNewResponseStatusIdle        FleetThreadNewResponseStatus = "idle"
	FleetThreadNewResponseStatusBusy        FleetThreadNewResponseStatus = "busy"
	FleetThreadNewResponseStatusInterrupted FleetThreadNewResponseStatus = "interrupted"
	FleetThreadNewResponseStatusError       FleetThreadNewResponseStatus = "error"
)

func (r FleetThreadNewResponseStatus) IsKnown() bool {
	switch r {
	case FleetThreadNewResponseStatusIdle, FleetThreadNewResponseStatusBusy, FleetThreadNewResponseStatusInterrupted, FleetThreadNewResponseStatusError:
		return true
	}
	return false
}

type FleetThreadGetResponse struct {
	ID      string                      `json:"id" format:"uuid"`
	Agent   FleetThreadGetResponseAgent `json:"agent"`
	AgentID string                      `json:"agent_id" format:"uuid"`
	// Run configuration captured on the thread's latest checkpoint.
	Config    map[string]interface{} `json:"config"`
	CreatedAt time.Time              `json:"created_at" format:"date-time"`
	// Details of the last run's failure, if any.
	Error interface{} `json:"error"`
	// True when the thread has interrupts awaiting resolution.
	HasInterrupts bool `json:"has_interrupts"`
	// Pending interrupts, keyed by interrupt ID (each ID maps to an array of
	// Interrupt). Each Interrupt.value is agent-defined and polymorphic — branch on
	// its shape: the built-in agents emit InterruptToolApproval or InterruptAuth (the
	// latter may also arrive as an array), custom graphs may emit any JSON. Resume
	// with a run carrying `command.resume`. See the Interrupts section of the API
	// overview. Typed as an open object because the value shape is agent-defined.
	Interrupts map[string]interface{}        `json:"interrupts"`
	Metadata   map[string]interface{}        `json:"metadata"`
	Sandbox    FleetThreadGetResponseSandbox `json:"sandbox"`
	// True when the thread's stored state exceeded the size this API relays in a
	// single response. The thread itself is still complete; other calls on it —
	// update, bulk-modify — will fail, so treat the thread as read-only.
	StateTooLarge bool `json:"state_too_large"`
	// When the thread's state last changed; null until the thread has run.
	StateUpdatedAt time.Time                    `json:"state_updated_at" format:"date-time"`
	Status         FleetThreadGetResponseStatus `json:"status"`
	ThreadID       string                       `json:"thread_id" format:"uuid"`
	Title          string                       `json:"title"`
	UpdatedAt      time.Time                    `json:"updated_at" format:"date-time"`
	// Current thread state. For chat agents this holds `messages`; the agent's latest
	// reply is the last entry. Shape mirrors RunOutput.
	Values map[string]interface{}     `json:"values"`
	JSON   fleetThreadGetResponseJSON `json:"-"`
}

// fleetThreadGetResponseJSON contains the JSON metadata for the struct
// [FleetThreadGetResponse]
type fleetThreadGetResponseJSON struct {
	ID             apijson.Field
	Agent          apijson.Field
	AgentID        apijson.Field
	Config         apijson.Field
	CreatedAt      apijson.Field
	Error          apijson.Field
	HasInterrupts  apijson.Field
	Interrupts     apijson.Field
	Metadata       apijson.Field
	Sandbox        apijson.Field
	StateTooLarge  apijson.Field
	StateUpdatedAt apijson.Field
	Status         apijson.Field
	ThreadID       apijson.Field
	Title          apijson.Field
	UpdatedAt      apijson.Field
	Values         apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *FleetThreadGetResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadGetResponseJSON) RawJSON() string {
	return r.raw
}

type FleetThreadGetResponseAgent struct {
	ID   string                          `json:"id" format:"uuid"`
	Name string                          `json:"name"`
	JSON fleetThreadGetResponseAgentJSON `json:"-"`
}

// fleetThreadGetResponseAgentJSON contains the JSON metadata for the struct
// [FleetThreadGetResponseAgent]
type fleetThreadGetResponseAgentJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadGetResponseAgent) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadGetResponseAgentJSON) RawJSON() string {
	return r.raw
}

type FleetThreadGetResponseSandbox struct {
	SandboxSlug string                              `json:"sandbox_slug" api:"required"`
	Scope       FleetThreadGetResponseSandboxScope  `json:"scope" api:"required"`
	Status      FleetThreadGetResponseSandboxStatus `json:"status" api:"required"`
	JSON        fleetThreadGetResponseSandboxJSON   `json:"-"`
}

// fleetThreadGetResponseSandboxJSON contains the JSON metadata for the struct
// [FleetThreadGetResponseSandbox]
type fleetThreadGetResponseSandboxJSON struct {
	SandboxSlug apijson.Field
	Scope       apijson.Field
	Status      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadGetResponseSandbox) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadGetResponseSandboxJSON) RawJSON() string {
	return r.raw
}

type FleetThreadGetResponseSandboxScope string

const (
	FleetThreadGetResponseSandboxScopeAgent  FleetThreadGetResponseSandboxScope = "agent"
	FleetThreadGetResponseSandboxScopeThread FleetThreadGetResponseSandboxScope = "thread"
)

func (r FleetThreadGetResponseSandboxScope) IsKnown() bool {
	switch r {
	case FleetThreadGetResponseSandboxScopeAgent, FleetThreadGetResponseSandboxScopeThread:
		return true
	}
	return false
}

type FleetThreadGetResponseSandboxStatus string

const (
	FleetThreadGetResponseSandboxStatusProvisioning FleetThreadGetResponseSandboxStatus = "provisioning"
	FleetThreadGetResponseSandboxStatusReady        FleetThreadGetResponseSandboxStatus = "ready"
	FleetThreadGetResponseSandboxStatusFailed       FleetThreadGetResponseSandboxStatus = "failed"
	FleetThreadGetResponseSandboxStatusStopped      FleetThreadGetResponseSandboxStatus = "stopped"
	FleetThreadGetResponseSandboxStatusDeleting     FleetThreadGetResponseSandboxStatus = "deleting"
)

func (r FleetThreadGetResponseSandboxStatus) IsKnown() bool {
	switch r {
	case FleetThreadGetResponseSandboxStatusProvisioning, FleetThreadGetResponseSandboxStatusReady, FleetThreadGetResponseSandboxStatusFailed, FleetThreadGetResponseSandboxStatusStopped, FleetThreadGetResponseSandboxStatusDeleting:
		return true
	}
	return false
}

type FleetThreadGetResponseStatus string

const (
	FleetThreadGetResponseStatusIdle        FleetThreadGetResponseStatus = "idle"
	FleetThreadGetResponseStatusBusy        FleetThreadGetResponseStatus = "busy"
	FleetThreadGetResponseStatusInterrupted FleetThreadGetResponseStatus = "interrupted"
	FleetThreadGetResponseStatusError       FleetThreadGetResponseStatus = "error"
)

func (r FleetThreadGetResponseStatus) IsKnown() bool {
	switch r {
	case FleetThreadGetResponseStatusIdle, FleetThreadGetResponseStatusBusy, FleetThreadGetResponseStatusInterrupted, FleetThreadGetResponseStatusError:
		return true
	}
	return false
}

type FleetThreadUpdateResponse struct {
	ID        string                            `json:"id" format:"uuid"`
	AgentID   string                            `json:"agent_id" format:"uuid"`
	CreatedAt time.Time                         `json:"created_at" format:"date-time"`
	Metadata  FleetThreadUpdateResponseMetadata `json:"metadata"`
	Title     string                            `json:"title"`
	UpdatedAt time.Time                         `json:"updated_at" format:"date-time"`
	JSON      fleetThreadUpdateResponseJSON     `json:"-"`
}

// fleetThreadUpdateResponseJSON contains the JSON metadata for the struct
// [FleetThreadUpdateResponse]
type fleetThreadUpdateResponseJSON struct {
	ID          apijson.Field
	AgentID     apijson.Field
	CreatedAt   apijson.Field
	Metadata    apijson.Field
	Title       apijson.Field
	UpdatedAt   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadUpdateResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadUpdateResponseJSON) RawJSON() string {
	return r.raw
}

type FleetThreadUpdateResponseMetadata struct {
	// Whether the thread is pinned.
	IsPinned bool `json:"is_pinned"`
	// Whether the thread is a test run.
	IsTestRun bool `json:"is_test_run"`
	// Whether the thread has been read.
	ReadStatus bool `json:"read_status"`
	// When the thread's sandbox was last recreated.
	SandboxRecreatedAt time.Time                             `json:"sandbox_recreated_at" format:"date-time"`
	JSON               fleetThreadUpdateResponseMetadataJSON `json:"-"`
}

// fleetThreadUpdateResponseMetadataJSON contains the JSON metadata for the struct
// [FleetThreadUpdateResponseMetadata]
type fleetThreadUpdateResponseMetadataJSON struct {
	IsPinned           apijson.Field
	IsTestRun          apijson.Field
	ReadStatus         apijson.Field
	SandboxRecreatedAt apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *FleetThreadUpdateResponseMetadata) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadUpdateResponseMetadataJSON) RawJSON() string {
	return r.raw
}

type FleetThreadListResponse struct {
	ID        string                       `json:"id" format:"uuid"`
	Agent     FleetThreadListResponseAgent `json:"agent"`
	AgentID   string                       `json:"agent_id" format:"uuid"`
	CreatedAt time.Time                    `json:"created_at" format:"date-time"`
	// True when the thread has interrupts awaiting resolution.
	HasInterrupts bool `json:"has_interrupts"`
	// Most recent AI message preview, sourced from metadata.last_message_preview
	// (written by ThreadMetadataMiddleware at the end of each turn). Nil when no
	// preview has been written yet.
	LastMessage    FleetThreadListResponseLastMessage `json:"last_message"`
	Metadata       map[string]interface{}             `json:"metadata"`
	StateUpdatedAt time.Time                          `json:"state_updated_at" format:"date-time"`
	Status         FleetThreadListResponseStatus      `json:"status"`
	Title          string                             `json:"title"`
	UpdatedAt      time.Time                          `json:"updated_at" format:"date-time"`
	JSON           fleetThreadListResponseJSON        `json:"-"`
}

// fleetThreadListResponseJSON contains the JSON metadata for the struct
// [FleetThreadListResponse]
type fleetThreadListResponseJSON struct {
	ID             apijson.Field
	Agent          apijson.Field
	AgentID        apijson.Field
	CreatedAt      apijson.Field
	HasInterrupts  apijson.Field
	LastMessage    apijson.Field
	Metadata       apijson.Field
	StateUpdatedAt apijson.Field
	Status         apijson.Field
	Title          apijson.Field
	UpdatedAt      apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *FleetThreadListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadListResponseJSON) RawJSON() string {
	return r.raw
}

type FleetThreadListResponseAgent struct {
	ID   string                           `json:"id" format:"uuid"`
	Name string                           `json:"name"`
	JSON fleetThreadListResponseAgentJSON `json:"-"`
}

// fleetThreadListResponseAgentJSON contains the JSON metadata for the struct
// [FleetThreadListResponseAgent]
type fleetThreadListResponseAgentJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadListResponseAgent) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadListResponseAgentJSON) RawJSON() string {
	return r.raw
}

// Most recent AI message preview, sourced from metadata.last_message_preview
// (written by ThreadMetadataMiddleware at the end of each turn). Nil when no
// preview has been written yet.
type FleetThreadListResponseLastMessage struct {
	Content string                                 `json:"content"`
	Type    FleetThreadListResponseLastMessageType `json:"type"`
	JSON    fleetThreadListResponseLastMessageJSON `json:"-"`
}

// fleetThreadListResponseLastMessageJSON contains the JSON metadata for the struct
// [FleetThreadListResponseLastMessage]
type fleetThreadListResponseLastMessageJSON struct {
	Content     apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadListResponseLastMessage) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadListResponseLastMessageJSON) RawJSON() string {
	return r.raw
}

type FleetThreadListResponseLastMessageType string

const (
	FleetThreadListResponseLastMessageTypeHuman  FleetThreadListResponseLastMessageType = "human"
	FleetThreadListResponseLastMessageTypeAI     FleetThreadListResponseLastMessageType = "ai"
	FleetThreadListResponseLastMessageTypeSystem FleetThreadListResponseLastMessageType = "system"
	FleetThreadListResponseLastMessageTypeTool   FleetThreadListResponseLastMessageType = "tool"
)

func (r FleetThreadListResponseLastMessageType) IsKnown() bool {
	switch r {
	case FleetThreadListResponseLastMessageTypeHuman, FleetThreadListResponseLastMessageTypeAI, FleetThreadListResponseLastMessageTypeSystem, FleetThreadListResponseLastMessageTypeTool:
		return true
	}
	return false
}

type FleetThreadListResponseStatus string

const (
	FleetThreadListResponseStatusIdle        FleetThreadListResponseStatus = "idle"
	FleetThreadListResponseStatusBusy        FleetThreadListResponseStatus = "busy"
	FleetThreadListResponseStatusInterrupted FleetThreadListResponseStatus = "interrupted"
	FleetThreadListResponseStatusError       FleetThreadListResponseStatus = "error"
)

func (r FleetThreadListResponseStatus) IsKnown() bool {
	switch r {
	case FleetThreadListResponseStatusIdle, FleetThreadListResponseStatusBusy, FleetThreadListResponseStatusInterrupted, FleetThreadListResponseStatusError:
		return true
	}
	return false
}

type FleetThreadActivateSandboxResponse struct {
	SandboxSlug string                                   `json:"sandbox_slug" api:"required"`
	Scope       FleetThreadActivateSandboxResponseScope  `json:"scope" api:"required"`
	Status      FleetThreadActivateSandboxResponseStatus `json:"status" api:"required"`
	JSON        fleetThreadActivateSandboxResponseJSON   `json:"-"`
}

// fleetThreadActivateSandboxResponseJSON contains the JSON metadata for the struct
// [FleetThreadActivateSandboxResponse]
type fleetThreadActivateSandboxResponseJSON struct {
	SandboxSlug apijson.Field
	Scope       apijson.Field
	Status      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetThreadActivateSandboxResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetThreadActivateSandboxResponseJSON) RawJSON() string {
	return r.raw
}

type FleetThreadActivateSandboxResponseScope string

const (
	FleetThreadActivateSandboxResponseScopeAgent  FleetThreadActivateSandboxResponseScope = "agent"
	FleetThreadActivateSandboxResponseScopeThread FleetThreadActivateSandboxResponseScope = "thread"
)

func (r FleetThreadActivateSandboxResponseScope) IsKnown() bool {
	switch r {
	case FleetThreadActivateSandboxResponseScopeAgent, FleetThreadActivateSandboxResponseScopeThread:
		return true
	}
	return false
}

type FleetThreadActivateSandboxResponseStatus string

const (
	FleetThreadActivateSandboxResponseStatusProvisioning FleetThreadActivateSandboxResponseStatus = "provisioning"
	FleetThreadActivateSandboxResponseStatusReady        FleetThreadActivateSandboxResponseStatus = "ready"
	FleetThreadActivateSandboxResponseStatusFailed       FleetThreadActivateSandboxResponseStatus = "failed"
	FleetThreadActivateSandboxResponseStatusStopped      FleetThreadActivateSandboxResponseStatus = "stopped"
	FleetThreadActivateSandboxResponseStatusDeleting     FleetThreadActivateSandboxResponseStatus = "deleting"
)

func (r FleetThreadActivateSandboxResponseStatus) IsKnown() bool {
	switch r {
	case FleetThreadActivateSandboxResponseStatusProvisioning, FleetThreadActivateSandboxResponseStatusReady, FleetThreadActivateSandboxResponseStatusFailed, FleetThreadActivateSandboxResponseStatusStopped, FleetThreadActivateSandboxResponseStatusDeleting:
		return true
	}
	return false
}

type FleetThreadNewParams struct {
	AgentID param.Field[string] `json:"agent_id"`
	// How to handle a thread_id that already exists: "raise" returns an error,
	// "do_nothing" returns the existing thread.
	IfExists param.Field[FleetThreadNewParamsIfExists] `json:"if_exists"`
	Metadata param.Field[map[string]interface{}]       `json:"metadata"`
	Options  param.Field[FleetThreadNewParamsOptions]  `json:"options"`
	ThreadID param.Field[string]                       `json:"thread_id" format:"uuid"`
}

func (r FleetThreadNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// How to handle a thread_id that already exists: "raise" returns an error,
// "do_nothing" returns the existing thread.
type FleetThreadNewParamsIfExists string

const (
	FleetThreadNewParamsIfExistsDoNothing FleetThreadNewParamsIfExists = "do_nothing"
	FleetThreadNewParamsIfExistsRaise     FleetThreadNewParamsIfExists = "raise"
)

func (r FleetThreadNewParamsIfExists) IsKnown() bool {
	switch r {
	case FleetThreadNewParamsIfExistsDoNothing, FleetThreadNewParamsIfExistsRaise:
		return true
	}
	return false
}

type FleetThreadNewParamsOptions struct {
	// ShouldProvisionSandbox overrides whether to provision a sandbox. When omitted,
	// provisioning follows the assistant configuration.
	ShouldProvisionSandbox param.Field[bool] `json:"should_provision_sandbox"`
	// TestRun marks the thread as a test run; filtered out of usage and analytics.
	TestRun param.Field[bool] `json:"test_run"`
}

func (r FleetThreadNewParamsOptions) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type FleetThreadGetParams struct {
	// Relations to include. `agent` adds the current agent id and name.
	Include param.Field[[]FleetThreadGetParamsInclude] `query:"include"`
	// State keys to keep in `values`, each as `values.<key>`, such as `values.files`.
	// Other fields are always returned, and keys the state lacks are left out. Omit to
	// return the whole state.
	Select param.Field[[]string] `query:"select"`
}

// URLQuery serializes [FleetThreadGetParams]'s query parameters as `url.Values`.
func (r FleetThreadGetParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type FleetThreadGetParamsInclude string

const (
	FleetThreadGetParamsIncludeAgent FleetThreadGetParamsInclude = "agent"
)

func (r FleetThreadGetParamsInclude) IsKnown() bool {
	switch r {
	case FleetThreadGetParamsIncludeAgent:
		return true
	}
	return false
}

type FleetThreadUpdateParams struct {
	Metadata param.Field[FleetThreadUpdateParamsMetadata] `json:"metadata"`
	// New thread title. Send null to clear it.
	Title param.Field[string] `json:"title"`
}

func (r FleetThreadUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type FleetThreadUpdateParamsMetadata struct {
	// Whether the thread is pinned.
	IsPinned param.Field[bool] `json:"is_pinned"`
	// Whether the thread is a test run.
	IsTestRun param.Field[bool] `json:"is_test_run"`
	// Whether the thread has been read.
	ReadStatus param.Field[bool] `json:"read_status"`
	// When the thread's sandbox was last recreated.
	SandboxRecreatedAt param.Field[time.Time] `json:"sandbox_recreated_at" format:"date-time"`
}

func (r FleetThreadUpdateParamsMetadata) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type FleetThreadListParams struct {
	// Agent UUID. Omit to list the caller's threads across all their agents.
	AgentID param.Field[string] `query:"agent_id" format:"uuid"`
	// Opaque pagination cursor returned by the previous list call.
	Cursor param.Field[string] `query:"cursor"`
	// Comma-separated relations to include. `agent` adds the current agent id and
	// name. `last_message` is deprecated and accepted for backward compatibility;
	// last_message is always returned when available.
	Include param.Field[[]FleetThreadListParamsInclude] `query:"include"`
	// Filter by pinned state. Temporary; will be removed once pinning is first-class.
	IsPinned param.Field[bool] `query:"is_pinned"`
	// Items per page (1-100). Default 20.
	PageSize param.Field[int64] `query:"page_size"`
	// Filter to a single thread status.
	Status param.Field[FleetThreadListParamsStatus] `query:"status"`
	// Return test-run threads instead of non-test threads. Default false.
	TestRun param.Field[bool] `query:"test_run"`
}

// URLQuery serializes [FleetThreadListParams]'s query parameters as `url.Values`.
func (r FleetThreadListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type FleetThreadListParamsInclude string

const (
	FleetThreadListParamsIncludeAgent       FleetThreadListParamsInclude = "agent"
	FleetThreadListParamsIncludeLastMessage FleetThreadListParamsInclude = "last_message"
)

func (r FleetThreadListParamsInclude) IsKnown() bool {
	switch r {
	case FleetThreadListParamsIncludeAgent, FleetThreadListParamsIncludeLastMessage:
		return true
	}
	return false
}

// Filter to a single thread status.
type FleetThreadListParamsStatus string

const (
	FleetThreadListParamsStatusIdle        FleetThreadListParamsStatus = "idle"
	FleetThreadListParamsStatusBusy        FleetThreadListParamsStatus = "busy"
	FleetThreadListParamsStatusInterrupted FleetThreadListParamsStatus = "interrupted"
	FleetThreadListParamsStatusError       FleetThreadListParamsStatus = "error"
)

func (r FleetThreadListParamsStatus) IsKnown() bool {
	switch r {
	case FleetThreadListParamsStatusIdle, FleetThreadListParamsStatusBusy, FleetThreadListParamsStatusInterrupted, FleetThreadListParamsStatusError:
		return true
	}
	return false
}
