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

// FleetAgentService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewFleetAgentService] method instead.
type FleetAgentService struct {
	Options []option.RequestOption
}

// NewFleetAgentService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewFleetAgentService(opts ...option.RequestOption) (r *FleetAgentService) {
	r = &FleetAgentService{}
	r.Options = opts
	return
}

// Returns the specified agent: its metadata (name, description, permissions,
// runtime, extras) plus the parsed file tree (system prompt, tools, subagents,
// skills) at the latest commit. Pass `include=owner` to resolve `owner_id` into an
// `owner` object, and/or `include=files` to also receive the raw file map. For
// agents shared from another workspace, the response is read-only and contains
// only files stored directly in the home workspace's agent repository, not linked
// files.
//
// Responses include `system_prompt` and `instructions` with the same value;
// `instructions` is deprecated.
func (r *FleetAgentService) Get(ctx context.Context, agentID string, query FleetAgentGetParams, opts ...option.RequestOption) (res *FleetAgentGetResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if agentID == "" {
		err = errors.New("missing required agent_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("agent_id", agentID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("v1/fleet/agents/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Returns the agents the authenticated user has access to. The default
// `audience=user` view returns the agents the caller owns plus any agents that
// have been directly shared with the caller via `permissions.shared_users`. With
// per-resource grants enabled, this view also includes available agents shared
// from other workspaces in the same organization; these appear with
// `access_level=read`. The alternate `audience=tenant` view returns only the
// workspace-shared agents (those whose `permissions.visibility` is `tenant`). The
// `audience=workspace_admin` view returns every agent in the workspace, including
// private agents the caller can't otherwise see. It requires `fleet-agents:read`
// and `workspaces:resources:read-metadata`. This access is audited. System-created
// defaults are always excluded.
//
// Each item carries two caller-relative fields that describe the authenticated
// user's relationship to that agent:
//
//   - `is_owner` — `true` if the caller is the agent's owner.
//   - `access_level` — one of `read`, `run`, or `write`. Owners get `write`. Direct
//     shares get the level matching the `shared_users` list they appear in.
//     Tenant-shared rows get the agent's `tenant_access_level`. The maximum
//     applicable level always wins. Empty in the `audience=workspace_admin` view
//     when the caller has no access to the agent.
//
// Results are cursor-paginated. Pass the `cursor` value from the previous response
// to fetch the next page; `next_cursor` is omitted when no further pages exist.
//
// Known limit: a list returns at most 500 agents across all pages and scans at
// most 5,000 agents in the workspace to find them. Agents past those limits are
// not returned, even when the caller has access to them. Narrow the list with
// `name` or `id`. Cross-workspace discovery is best effort and checks at most
// 5,000 shared agents for list details.
func (r *FleetAgentService) List(ctx context.Context, query FleetAgentListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[FleetAgentListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/fleet/agents"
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

// Returns the agents the authenticated user has access to. The default
// `audience=user` view returns the agents the caller owns plus any agents that
// have been directly shared with the caller via `permissions.shared_users`. With
// per-resource grants enabled, this view also includes available agents shared
// from other workspaces in the same organization; these appear with
// `access_level=read`. The alternate `audience=tenant` view returns only the
// workspace-shared agents (those whose `permissions.visibility` is `tenant`). The
// `audience=workspace_admin` view returns every agent in the workspace, including
// private agents the caller can't otherwise see. It requires `fleet-agents:read`
// and `workspaces:resources:read-metadata`. This access is audited. System-created
// defaults are always excluded.
//
// Each item carries two caller-relative fields that describe the authenticated
// user's relationship to that agent:
//
//   - `is_owner` — `true` if the caller is the agent's owner.
//   - `access_level` — one of `read`, `run`, or `write`. Owners get `write`. Direct
//     shares get the level matching the `shared_users` list they appear in.
//     Tenant-shared rows get the agent's `tenant_access_level`. The maximum
//     applicable level always wins. Empty in the `audience=workspace_admin` view
//     when the caller has no access to the agent.
//
// Results are cursor-paginated. Pass the `cursor` value from the previous response
// to fetch the next page; `next_cursor` is omitted when no further pages exist.
//
// Known limit: a list returns at most 500 agents across all pages and scans at
// most 5,000 agents in the workspace to find them. Agents past those limits are
// not returned, even when the caller has access to them. Narrow the list with
// `name` or `id`. Cross-workspace discovery is best effort and checks at most
// 5,000 shared agents for list details.
func (r *FleetAgentService) ListAutoPaging(ctx context.Context, query FleetAgentListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[FleetAgentListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

type FleetAgentGetResponse struct {
	ID string `json:"id" format:"uuid"`
	// The caller's access level on this agent.
	AccessLevel FleetAgentGetResponseAccessLevel `json:"access_level"`
	ArchivedAt  time.Time                        `json:"archived_at" format:"date-time"`
	Backend     FleetAgentGetResponseBackend     `json:"backend"`
	// True when the caller may share or delete this agent. Set only when per-resource
	// grants are enabled.
	CanManage   bool                         `json:"can_manage"`
	CreatedAt   time.Time                    `json:"created_at" format:"date-time"`
	Description string                       `json:"description"`
	Display     FleetAgentGetResponseDisplay `json:"display"`
	Extras      map[string]interface{}       `json:"extras"`
	// Raw file map. Returned only when `include_files=true`.
	Files map[string]FleetAgentGetResponseFile `json:"files"`
	// Deprecated: use `system_prompt`. Echoed alongside `system_prompt` with the same
	// value for backwards compatibility.
	Instructions string `json:"instructions"`
	// True when the caller owns this agent.
	IsOwner bool `json:"is_owner"`
	// True when a workspace admin has locked the agent. A locked agent can't start
	// runs or call tools.
	Locked   bool      `json:"locked"`
	LockedAt time.Time `json:"locked_at" format:"date-time"`
	// The user who locked the agent. Empty when a service API key locked it.
	LockedBy string `json:"locked_by" format:"uuid"`
	// The service API key that locked the agent, when no user did.
	LockedByAPIKeyID string                           `json:"locked_by_api_key_id" format:"uuid"`
	Model            FleetAgentGetResponseModel       `json:"model"`
	Name             string                           `json:"name"`
	Options          FleetAgentGetResponseOptions     `json:"options"`
	Owner            FleetAgentGetResponseOwner       `json:"owner"`
	OwnerID          string                           `json:"owner_id" format:"uuid"`
	Permissions      FleetAgentGetResponsePermissions `json:"permissions"`
	Registry         FleetAgentGetResponseRegistry    `json:"registry"`
	// Opaque identifier for the agent's current revision.
	Revision string `json:"revision"`
	// Subagents parsed from `subagents/<name>/AGENTS.md` +
	// `subagents/<name>/tools.json`.
	Subagents []FleetAgentGetResponseSubagent `json:"subagents"`
	// Agent system prompt parsed from `AGENTS.md`.
	SystemPrompt string `json:"system_prompt"`
	// Tool config parsed from `tools.json`.
	Tools FleetAgentGetResponseTools `json:"tools"`
	// The tracing project the agent's runs are traced to.
	Tracing   FleetAgentGetResponseTracing `json:"tracing"`
	UpdatedAt time.Time                    `json:"updated_at" format:"date-time"`
	JSON      fleetAgentGetResponseJSON    `json:"-"`
}

// fleetAgentGetResponseJSON contains the JSON metadata for the struct
// [FleetAgentGetResponse]
type fleetAgentGetResponseJSON struct {
	ID               apijson.Field
	AccessLevel      apijson.Field
	ArchivedAt       apijson.Field
	Backend          apijson.Field
	CanManage        apijson.Field
	CreatedAt        apijson.Field
	Description      apijson.Field
	Display          apijson.Field
	Extras           apijson.Field
	Files            apijson.Field
	Instructions     apijson.Field
	IsOwner          apijson.Field
	Locked           apijson.Field
	LockedAt         apijson.Field
	LockedBy         apijson.Field
	LockedByAPIKeyID apijson.Field
	Model            apijson.Field
	Name             apijson.Field
	Options          apijson.Field
	Owner            apijson.Field
	OwnerID          apijson.Field
	Permissions      apijson.Field
	Registry         apijson.Field
	Revision         apijson.Field
	Subagents        apijson.Field
	SystemPrompt     apijson.Field
	Tools            apijson.Field
	Tracing          apijson.Field
	UpdatedAt        apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *FleetAgentGetResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseJSON) RawJSON() string {
	return r.raw
}

// The caller's access level on this agent.
type FleetAgentGetResponseAccessLevel string

const (
	FleetAgentGetResponseAccessLevelRead  FleetAgentGetResponseAccessLevel = "read"
	FleetAgentGetResponseAccessLevelRun   FleetAgentGetResponseAccessLevel = "run"
	FleetAgentGetResponseAccessLevelWrite FleetAgentGetResponseAccessLevel = "write"
)

func (r FleetAgentGetResponseAccessLevel) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseAccessLevelRead, FleetAgentGetResponseAccessLevelRun, FleetAgentGetResponseAccessLevelWrite:
		return true
	}
	return false
}

type FleetAgentGetResponseBackend struct {
	// Only for computer_environment. Omit on create to inherit the workspace default.
	// On PATCH, null inherits the default and omitting it keeps the selection. Reads
	// omit it when inheriting the workspace default.
	ComputerEnvironment FleetAgentGetResponseBackendComputerEnvironment `json:"computer_environment" api:"nullable"`
	// Required for both computer backends; computer_environment accepts only scope.
	SandboxConfig FleetAgentGetResponseBackendSandboxConfig `json:"sandbox_config"`
	// Defaults to state: no computer, files scoped to a thread. sandbox uses an
	// isolated computer; computer_environment uses a workspace-managed environment.
	Type FleetAgentGetResponseBackendType `json:"type"`
	JSON fleetAgentGetResponseBackendJSON `json:"-"`
}

// fleetAgentGetResponseBackendJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseBackend]
type fleetAgentGetResponseBackendJSON struct {
	ComputerEnvironment apijson.Field
	SandboxConfig       apijson.Field
	Type                apijson.Field
	raw                 string
	ExtraFields         map[string]apijson.Field
}

func (r *FleetAgentGetResponseBackend) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseBackendJSON) RawJSON() string {
	return r.raw
}

// Only for computer_environment. Omit on create to inherit the workspace default.
// On PATCH, null inherits the default and omitting it keeps the selection. Reads
// omit it when inheriting the workspace default.
type FleetAgentGetResponseBackendComputerEnvironment struct {
	ID   string                                              `json:"id" api:"required" format:"uuid"`
	JSON fleetAgentGetResponseBackendComputerEnvironmentJSON `json:"-"`
}

// fleetAgentGetResponseBackendComputerEnvironmentJSON contains the JSON metadata
// for the struct [FleetAgentGetResponseBackendComputerEnvironment]
type fleetAgentGetResponseBackendComputerEnvironmentJSON struct {
	ID          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseBackendComputerEnvironment) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseBackendComputerEnvironmentJSON) RawJSON() string {
	return r.raw
}

// Required for both computer backends; computer_environment accepts only scope.
type FleetAgentGetResponseBackendSandboxConfig struct {
	// Time after a sandbox is stopped before it is deleted, in seconds. Omit it to use
	// the platform default. Set it to 0 to disable automatic deletion.
	DeleteAfterStopSeconds int64 `json:"delete_after_stop_seconds"`
	// Idle timeout after which an unused sandbox is paused, in seconds.
	IdleTtlSeconds int64 `json:"idle_ttl_seconds"`
	// Sandbox policies governing tool execution.
	PolicyIDs []string `json:"policy_ids"`
	// Pinned sandbox instance the agent reuses across runs. When omitted for an
	// agent-scoped sandbox, the server provisions one before returning the agent.
	SandboxID string `json:"sandbox_id"`
	// Server-generated slug used to address a provisioned agent-scoped sandbox.
	SandboxSlug string `json:"sandbox_slug"`
	// Required for sandbox and computer_environment: thread isolates each thread;
	// agent shares one computer across threads.
	Scope FleetAgentGetResponseBackendSandboxConfigScope `json:"scope"`
	// Snapshot used when creating new sandbox-backed computers.
	SnapshotID string `json:"snapshot_id"`
	// Current state of a server-provisioned agent-scoped sandbox.
	Status string                                        `json:"status"`
	JSON   fleetAgentGetResponseBackendSandboxConfigJSON `json:"-"`
}

// fleetAgentGetResponseBackendSandboxConfigJSON contains the JSON metadata for the
// struct [FleetAgentGetResponseBackendSandboxConfig]
type fleetAgentGetResponseBackendSandboxConfigJSON struct {
	DeleteAfterStopSeconds apijson.Field
	IdleTtlSeconds         apijson.Field
	PolicyIDs              apijson.Field
	SandboxID              apijson.Field
	SandboxSlug            apijson.Field
	Scope                  apijson.Field
	SnapshotID             apijson.Field
	Status                 apijson.Field
	raw                    string
	ExtraFields            map[string]apijson.Field
}

func (r *FleetAgentGetResponseBackendSandboxConfig) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseBackendSandboxConfigJSON) RawJSON() string {
	return r.raw
}

// Required for sandbox and computer_environment: thread isolates each thread;
// agent shares one computer across threads.
type FleetAgentGetResponseBackendSandboxConfigScope string

const (
	FleetAgentGetResponseBackendSandboxConfigScopeThread FleetAgentGetResponseBackendSandboxConfigScope = "thread"
	FleetAgentGetResponseBackendSandboxConfigScopeAgent  FleetAgentGetResponseBackendSandboxConfigScope = "agent"
)

func (r FleetAgentGetResponseBackendSandboxConfigScope) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseBackendSandboxConfigScopeThread, FleetAgentGetResponseBackendSandboxConfigScopeAgent:
		return true
	}
	return false
}

// Defaults to state: no computer, files scoped to a thread. sandbox uses an
// isolated computer; computer_environment uses a workspace-managed environment.
type FleetAgentGetResponseBackendType string

const (
	FleetAgentGetResponseBackendTypeState               FleetAgentGetResponseBackendType = "state"
	FleetAgentGetResponseBackendTypeSandbox             FleetAgentGetResponseBackendType = "sandbox"
	FleetAgentGetResponseBackendTypeComputerEnvironment FleetAgentGetResponseBackendType = "computer_environment"
)

func (r FleetAgentGetResponseBackendType) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseBackendTypeState, FleetAgentGetResponseBackendTypeSandbox, FleetAgentGetResponseBackendTypeComputerEnvironment:
		return true
	}
	return false
}

type FleetAgentGetResponseDisplay struct {
	Icon      string                           `json:"icon"`
	IconColor string                           `json:"icon_color"`
	JSON      fleetAgentGetResponseDisplayJSON `json:"-"`
}

// fleetAgentGetResponseDisplayJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseDisplay]
type fleetAgentGetResponseDisplayJSON struct {
	Icon        apijson.Field
	IconColor   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseDisplay) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseDisplayJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseFile struct {
	// Optional pin to a specific skill commit (`type=skill` only). Defaults to the
	// repo's latest commit.
	CommitID string `json:"commit_id"`
	// File contents as a UTF-8 string, or base64 when `encoding` is `base64`. Required
	// for `file` entries; must be empty for `skill` entries.
	Content string `json:"content"`
	// `base64` when `content` is base64-encoded binary content; omitted for text.
	Encoding FleetAgentGetResponseFilesEncoding `json:"encoding"`
	// Workspace skill repo handle. Required when `type=skill`, otherwise empty.
	// Resolve it with `GET /v1/fleet/skills/{skill_id}` — a skill's id is its
	// repo_handle.
	RepoHandle string `json:"repo_handle"`
	// Entry kind. `file` (default) carries inline `content`; `skill` links a shared
	// workspace skill repo via `repo_handle`.
	Type FleetAgentGetResponseFilesType `json:"type"`
	JSON fleetAgentGetResponseFileJSON  `json:"-"`
}

// fleetAgentGetResponseFileJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseFile]
type fleetAgentGetResponseFileJSON struct {
	CommitID    apijson.Field
	Content     apijson.Field
	Encoding    apijson.Field
	RepoHandle  apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseFile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseFileJSON) RawJSON() string {
	return r.raw
}

// `base64` when `content` is base64-encoded binary content; omitted for text.
type FleetAgentGetResponseFilesEncoding string

const (
	FleetAgentGetResponseFilesEncodingUtf8   FleetAgentGetResponseFilesEncoding = "utf-8"
	FleetAgentGetResponseFilesEncodingBase64 FleetAgentGetResponseFilesEncoding = "base64"
)

func (r FleetAgentGetResponseFilesEncoding) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseFilesEncodingUtf8, FleetAgentGetResponseFilesEncodingBase64:
		return true
	}
	return false
}

// Entry kind. `file` (default) carries inline `content`; `skill` links a shared
// workspace skill repo via `repo_handle`.
type FleetAgentGetResponseFilesType string

const (
	FleetAgentGetResponseFilesTypeFile  FleetAgentGetResponseFilesType = "file"
	FleetAgentGetResponseFilesTypeSkill FleetAgentGetResponseFilesType = "skill"
)

func (r FleetAgentGetResponseFilesType) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseFilesTypeFile, FleetAgentGetResponseFilesTypeSkill:
		return true
	}
	return false
}

type FleetAgentGetResponseModel struct {
	// Model id from GET /v1/fleet/models. Built-in ids are `provider:model` (e.g.
	// anthropic:claude-sonnet-4-6); workspace (custom) models use the workspace model
	// id.
	ID   string                         `json:"id"`
	JSON fleetAgentGetResponseModelJSON `json:"-"`
}

// fleetAgentGetResponseModelJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseModel]
type fleetAgentGetResponseModelJSON struct {
	ID          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseModel) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseModelJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseOptions struct {
	// Whether the agent records run inputs/outputs to its tracing project.
	TraceInputsOutputs bool `json:"trace_inputs_outputs"`
	// Default IANA timezone for runs that don't supply one (e.g. trigger-fired runs
	// with no browser). Interactive runs inject the live timezone per-run and override
	// this. Defaults to UTC on create when omitted.
	UserTimezone string                           `json:"user_timezone"`
	JSON         fleetAgentGetResponseOptionsJSON `json:"-"`
}

// fleetAgentGetResponseOptionsJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseOptions]
type fleetAgentGetResponseOptionsJSON struct {
	TraceInputsOutputs apijson.Field
	UserTimezone       apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *FleetAgentGetResponseOptions) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseOptionsJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseOwner struct {
	ID   string                         `json:"id" format:"uuid"`
	Name string                         `json:"name"`
	JSON fleetAgentGetResponseOwnerJSON `json:"-"`
}

// fleetAgentGetResponseOwnerJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseOwner]
type fleetAgentGetResponseOwnerJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseOwner) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseOwnerJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponsePermissions struct {
	// Whose credentials the agent runs with. `personal` (the default) uses the calling
	// user's own credentials; `shared` uses a fixed, shared set of credentials, so
	// every caller runs the agent as the same account.
	Identity FleetAgentGetResponsePermissionsIdentity `json:"identity"`
	// Per-user access grants, applied on top of `visibility`.
	SharedUsers FleetAgentGetResponsePermissionsSharedUsers `json:"shared_users"`
	// Access level every workspace member gets when `visibility` is `tenant`. `read`
	// (the default) allows viewing, `run` adds running, and `write` adds editing; each
	// level includes the ones before it.
	TenantAccessLevel FleetAgentGetResponsePermissionsTenantAccessLevel `json:"tenant_access_level"`
	// Where the agent is published. `user` (the default) keeps it private to its
	// owner; `tenant` publishes it to the whole workspace, where every member gets
	// `tenant_access_level`.
	Visibility FleetAgentGetResponsePermissionsVisibility `json:"visibility"`
	JSON       fleetAgentGetResponsePermissionsJSON       `json:"-"`
}

// fleetAgentGetResponsePermissionsJSON contains the JSON metadata for the struct
// [FleetAgentGetResponsePermissions]
type fleetAgentGetResponsePermissionsJSON struct {
	Identity          apijson.Field
	SharedUsers       apijson.Field
	TenantAccessLevel apijson.Field
	Visibility        apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *FleetAgentGetResponsePermissions) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponsePermissionsJSON) RawJSON() string {
	return r.raw
}

// Whose credentials the agent runs with. `personal` (the default) uses the calling
// user's own credentials; `shared` uses a fixed, shared set of credentials, so
// every caller runs the agent as the same account.
type FleetAgentGetResponsePermissionsIdentity string

const (
	FleetAgentGetResponsePermissionsIdentityPersonal FleetAgentGetResponsePermissionsIdentity = "personal"
	FleetAgentGetResponsePermissionsIdentityShared   FleetAgentGetResponsePermissionsIdentity = "shared"
)

func (r FleetAgentGetResponsePermissionsIdentity) IsKnown() bool {
	switch r {
	case FleetAgentGetResponsePermissionsIdentityPersonal, FleetAgentGetResponsePermissionsIdentityShared:
		return true
	}
	return false
}

// Per-user access grants, applied on top of `visibility`.
type FleetAgentGetResponsePermissionsSharedUsers struct {
	// User IDs that can view the agent.
	Read []string `json:"read"`
	// User IDs that can view and run the agent.
	Run []string `json:"run"`
	// Deprecated: use `write`. Accepted on input and echoed on output for backwards
	// compatibility; `update` and `write` resolve to the same users.
	Update []string `json:"update"`
	// User IDs that can view, run, and edit the agent.
	Write []string                                        `json:"write"`
	JSON  fleetAgentGetResponsePermissionsSharedUsersJSON `json:"-"`
}

// fleetAgentGetResponsePermissionsSharedUsersJSON contains the JSON metadata for
// the struct [FleetAgentGetResponsePermissionsSharedUsers]
type fleetAgentGetResponsePermissionsSharedUsersJSON struct {
	Read        apijson.Field
	Run         apijson.Field
	Update      apijson.Field
	Write       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponsePermissionsSharedUsers) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponsePermissionsSharedUsersJSON) RawJSON() string {
	return r.raw
}

// Access level every workspace member gets when `visibility` is `tenant`. `read`
// (the default) allows viewing, `run` adds running, and `write` adds editing; each
// level includes the ones before it.
type FleetAgentGetResponsePermissionsTenantAccessLevel string

const (
	FleetAgentGetResponsePermissionsTenantAccessLevelRead  FleetAgentGetResponsePermissionsTenantAccessLevel = "read"
	FleetAgentGetResponsePermissionsTenantAccessLevelRun   FleetAgentGetResponsePermissionsTenantAccessLevel = "run"
	FleetAgentGetResponsePermissionsTenantAccessLevelWrite FleetAgentGetResponsePermissionsTenantAccessLevel = "write"
)

func (r FleetAgentGetResponsePermissionsTenantAccessLevel) IsKnown() bool {
	switch r {
	case FleetAgentGetResponsePermissionsTenantAccessLevelRead, FleetAgentGetResponsePermissionsTenantAccessLevelRun, FleetAgentGetResponsePermissionsTenantAccessLevelWrite:
		return true
	}
	return false
}

// Where the agent is published. `user` (the default) keeps it private to its
// owner; `tenant` publishes it to the whole workspace, where every member gets
// `tenant_access_level`.
type FleetAgentGetResponsePermissionsVisibility string

const (
	FleetAgentGetResponsePermissionsVisibilityTenant FleetAgentGetResponsePermissionsVisibility = "tenant"
	FleetAgentGetResponsePermissionsVisibilityUser   FleetAgentGetResponsePermissionsVisibility = "user"
)

func (r FleetAgentGetResponsePermissionsVisibility) IsKnown() bool {
	switch r {
	case FleetAgentGetResponsePermissionsVisibilityTenant, FleetAgentGetResponsePermissionsVisibilityUser:
		return true
	}
	return false
}

type FleetAgentGetResponseRegistry struct {
	ID           string                                     `json:"id"`
	Environments []FleetAgentGetResponseRegistryEnvironment `json:"environments"`
	Name         string                                     `json:"name"`
	SourceType   FleetAgentGetResponseRegistrySourceType    `json:"source_type"`
	TagKeyID     string                                     `json:"tag_key_id"`
	TagValueID   string                                     `json:"tag_value_id"`
	JSON         fleetAgentGetResponseRegistryJSON          `json:"-"`
}

// fleetAgentGetResponseRegistryJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseRegistry]
type fleetAgentGetResponseRegistryJSON struct {
	ID           apijson.Field
	Environments apijson.Field
	Name         apijson.Field
	SourceType   apijson.Field
	TagKeyID     apijson.Field
	TagValueID   apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *FleetAgentGetResponseRegistry) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseRegistryJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseRegistryEnvironment struct {
	ID                string                                               `json:"id"`
	AgentID           string                                               `json:"agent_id"`
	Environment       FleetAgentGetResponseRegistryEnvironmentsEnvironment `json:"environment"`
	TracerSessionID   string                                               `json:"tracer_session_id"`
	TracerSessionName string                                               `json:"tracer_session_name"`
	JSON              fleetAgentGetResponseRegistryEnvironmentJSON         `json:"-"`
}

// fleetAgentGetResponseRegistryEnvironmentJSON contains the JSON metadata for the
// struct [FleetAgentGetResponseRegistryEnvironment]
type fleetAgentGetResponseRegistryEnvironmentJSON struct {
	ID                apijson.Field
	AgentID           apijson.Field
	Environment       apijson.Field
	TracerSessionID   apijson.Field
	TracerSessionName apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *FleetAgentGetResponseRegistryEnvironment) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseRegistryEnvironmentJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseRegistryEnvironmentsEnvironment string

const (
	FleetAgentGetResponseRegistryEnvironmentsEnvironmentLocal       FleetAgentGetResponseRegistryEnvironmentsEnvironment = "local"
	FleetAgentGetResponseRegistryEnvironmentsEnvironmentDevelopment FleetAgentGetResponseRegistryEnvironmentsEnvironment = "development"
	FleetAgentGetResponseRegistryEnvironmentsEnvironmentStaging     FleetAgentGetResponseRegistryEnvironmentsEnvironment = "staging"
	FleetAgentGetResponseRegistryEnvironmentsEnvironmentProduction  FleetAgentGetResponseRegistryEnvironmentsEnvironment = "production"
)

func (r FleetAgentGetResponseRegistryEnvironmentsEnvironment) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseRegistryEnvironmentsEnvironmentLocal, FleetAgentGetResponseRegistryEnvironmentsEnvironmentDevelopment, FleetAgentGetResponseRegistryEnvironmentsEnvironmentStaging, FleetAgentGetResponseRegistryEnvironmentsEnvironmentProduction:
		return true
	}
	return false
}

type FleetAgentGetResponseRegistrySourceType string

const (
	FleetAgentGetResponseRegistrySourceTypeLsd      FleetAgentGetResponseRegistrySourceType = "lsd"
	FleetAgentGetResponseRegistrySourceTypeMda      FleetAgentGetResponseRegistrySourceType = "mda"
	FleetAgentGetResponseRegistrySourceTypeExternal FleetAgentGetResponseRegistrySourceType = "external"
	FleetAgentGetResponseRegistrySourceTypeFleet    FleetAgentGetResponseRegistrySourceType = "fleet"
)

func (r FleetAgentGetResponseRegistrySourceType) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseRegistrySourceTypeLsd, FleetAgentGetResponseRegistrySourceTypeMda, FleetAgentGetResponseRegistrySourceTypeExternal, FleetAgentGetResponseRegistrySourceTypeFleet:
		return true
	}
	return false
}

type FleetAgentGetResponseSubagent struct {
	// Short human-readable description.
	Description string `json:"description"`
	// Deprecated: use `system_prompt`. Accepted for backwards compatibility;
	// `system_prompt` takes precedence when both are set.
	Instructions string `json:"instructions"`
	// Model for this subagent. Inherits the parent agent's model when omitted.
	Model FleetAgentGetResponseSubagentsModel `json:"model"`
	// Subagent slug. Becomes `subagents/<name>/AGENTS.md`.
	Name string `json:"name"`
	// Subagent system prompt. Written to `subagents/<name>/AGENTS.md`.
	SystemPrompt string `json:"system_prompt"`
	// Subagent tool config. Written to `subagents/<name>/tools.json`.
	Tools FleetAgentGetResponseSubagentsTools `json:"tools"`
	JSON  fleetAgentGetResponseSubagentJSON   `json:"-"`
}

// fleetAgentGetResponseSubagentJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseSubagent]
type fleetAgentGetResponseSubagentJSON struct {
	Description  apijson.Field
	Instructions apijson.Field
	Model        apijson.Field
	Name         apijson.Field
	SystemPrompt apijson.Field
	Tools        apijson.Field
	raw          string
	ExtraFields  map[string]apijson.Field
}

func (r *FleetAgentGetResponseSubagent) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseSubagentJSON) RawJSON() string {
	return r.raw
}

// Model for this subagent. Inherits the parent agent's model when omitted.
type FleetAgentGetResponseSubagentsModel struct {
	// Model id from GET /v1/fleet/models. Built-in ids are `provider:model` (e.g.
	// anthropic:claude-sonnet-4-6); workspace (custom) models use the workspace model
	// id.
	ID   string                                  `json:"id"`
	JSON fleetAgentGetResponseSubagentsModelJSON `json:"-"`
}

// fleetAgentGetResponseSubagentsModelJSON contains the JSON metadata for the
// struct [FleetAgentGetResponseSubagentsModel]
type fleetAgentGetResponseSubagentsModelJSON struct {
	ID          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseSubagentsModel) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseSubagentsModelJSON) RawJSON() string {
	return r.raw
}

// Subagent tool config. Written to `subagents/<name>/tools.json`.
type FleetAgentGetResponseSubagentsTools struct {
	// Per-tool interrupt rules keyed by tool name. Each value is `true` (require
	// approval before the tool runs) / `false` (run automatically), or an object with
	// `allowed_decisions` (subset of approve/edit/reject/respond), `description`, and
	// `args_schema`. `{}` = no interrupts.
	InterruptConfig interface{} `json:"interrupt_config"`
	// MCP tools available to the agent. Serialised to `tools.json`.
	Tools []FleetAgentGetResponseSubagentsToolsTool `json:"tools"`
	JSON  fleetAgentGetResponseSubagentsToolsJSON   `json:"-"`
}

// fleetAgentGetResponseSubagentsToolsJSON contains the JSON metadata for the
// struct [FleetAgentGetResponseSubagentsTools]
type fleetAgentGetResponseSubagentsToolsJSON struct {
	InterruptConfig apijson.Field
	Tools           apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *FleetAgentGetResponseSubagentsTools) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseSubagentsToolsJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseSubagentsToolsTool struct {
	// Display name for the tool. Defaults to the tool name when empty.
	DisplayName string `json:"display_name"`
	// Display name for the MCP server. Defaults to the URL when empty.
	McpServerName string `json:"mcp_server_name"`
	// URL of the MCP server hosting this tool.
	McpServerURL string `json:"mcp_server_url"`
	// Tool name as exposed by the MCP server.
	Name string                                      `json:"name"`
	JSON fleetAgentGetResponseSubagentsToolsToolJSON `json:"-"`
}

// fleetAgentGetResponseSubagentsToolsToolJSON contains the JSON metadata for the
// struct [FleetAgentGetResponseSubagentsToolsTool]
type fleetAgentGetResponseSubagentsToolsToolJSON struct {
	DisplayName   apijson.Field
	McpServerName apijson.Field
	McpServerURL  apijson.Field
	Name          apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *FleetAgentGetResponseSubagentsToolsTool) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseSubagentsToolsToolJSON) RawJSON() string {
	return r.raw
}

// Tool config parsed from `tools.json`.
type FleetAgentGetResponseTools struct {
	// Per-tool interrupt rules keyed by tool name. Each value is `true` (require
	// approval before the tool runs) / `false` (run automatically), or an object with
	// `allowed_decisions` (subset of approve/edit/reject/respond), `description`, and
	// `args_schema`. `{}` = no interrupts.
	InterruptConfig interface{} `json:"interrupt_config"`
	// MCP tools available to the agent. Serialised to `tools.json`.
	Tools []FleetAgentGetResponseToolsTool `json:"tools"`
	JSON  fleetAgentGetResponseToolsJSON   `json:"-"`
}

// fleetAgentGetResponseToolsJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseTools]
type fleetAgentGetResponseToolsJSON struct {
	InterruptConfig apijson.Field
	Tools           apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *FleetAgentGetResponseTools) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseToolsJSON) RawJSON() string {
	return r.raw
}

type FleetAgentGetResponseToolsTool struct {
	// Display name for the tool. Defaults to the tool name when empty.
	DisplayName string `json:"display_name"`
	// Display name for the MCP server. Defaults to the URL when empty.
	McpServerName string `json:"mcp_server_name"`
	// URL of the MCP server hosting this tool.
	McpServerURL string `json:"mcp_server_url"`
	// Tool name as exposed by the MCP server.
	Name string                             `json:"name"`
	JSON fleetAgentGetResponseToolsToolJSON `json:"-"`
}

// fleetAgentGetResponseToolsToolJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseToolsTool]
type fleetAgentGetResponseToolsToolJSON struct {
	DisplayName   apijson.Field
	McpServerName apijson.Field
	McpServerURL  apijson.Field
	Name          apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *FleetAgentGetResponseToolsTool) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseToolsToolJSON) RawJSON() string {
	return r.raw
}

// The tracing project the agent's runs are traced to.
type FleetAgentGetResponseTracing struct {
	// `dedicated` when the agent traces to its own project; `fleet` when it traces to
	// the workspace's shared `fleet` project.
	Mode FleetAgentGetResponseTracingMode `json:"mode"`
	// The tracing project's ID. Set only in `dedicated` mode.
	ProjectID string `json:"project_id" format:"uuid"`
	// The tracing project's name.
	ProjectName string                           `json:"project_name"`
	JSON        fleetAgentGetResponseTracingJSON `json:"-"`
}

// fleetAgentGetResponseTracingJSON contains the JSON metadata for the struct
// [FleetAgentGetResponseTracing]
type fleetAgentGetResponseTracingJSON struct {
	Mode        apijson.Field
	ProjectID   apijson.Field
	ProjectName apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentGetResponseTracing) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentGetResponseTracingJSON) RawJSON() string {
	return r.raw
}

// `dedicated` when the agent traces to its own project; `fleet` when it traces to
// the workspace's shared `fleet` project.
type FleetAgentGetResponseTracingMode string

const (
	FleetAgentGetResponseTracingModeDedicated FleetAgentGetResponseTracingMode = "dedicated"
	FleetAgentGetResponseTracingModeFleet     FleetAgentGetResponseTracingMode = "fleet"
)

func (r FleetAgentGetResponseTracingMode) IsKnown() bool {
	switch r {
	case FleetAgentGetResponseTracingModeDedicated, FleetAgentGetResponseTracingModeFleet:
		return true
	}
	return false
}

type FleetAgentListResponse struct {
	ID string `json:"id" format:"uuid"`
	// The caller's access level on this agent.
	AccessLevel FleetAgentListResponseAccessLevel `json:"access_level"`
	ArchivedAt  time.Time                         `json:"archived_at" format:"date-time"`
	Backend     FleetAgentListResponseBackend     `json:"backend"`
	// True when the caller may share or delete this agent. Set only when per-resource
	// grants are enabled.
	CanManage   bool                          `json:"can_manage"`
	CreatedAt   time.Time                     `json:"created_at" format:"date-time"`
	Description string                        `json:"description"`
	Display     FleetAgentListResponseDisplay `json:"display"`
	Extras      map[string]interface{}        `json:"extras"`
	// True when the caller owns this agent.
	IsOwner bool `json:"is_owner"`
	// True when a workspace admin has locked the agent. A locked agent can't start
	// runs or call tools.
	Locked   bool      `json:"locked"`
	LockedAt time.Time `json:"locked_at" format:"date-time"`
	// The user who locked the agent. Empty when a service API key locked it.
	LockedBy string `json:"locked_by" format:"uuid"`
	// The service API key that locked the agent, when no user did.
	LockedByAPIKeyID string                            `json:"locked_by_api_key_id" format:"uuid"`
	Model            FleetAgentListResponseModel       `json:"model"`
	Name             string                            `json:"name"`
	Options          FleetAgentListResponseOptions     `json:"options"`
	Owner            FleetAgentListResponseOwner       `json:"owner"`
	OwnerID          string                            `json:"owner_id" format:"uuid"`
	Permissions      FleetAgentListResponsePermissions `json:"permissions"`
	// The tracing project the agent's runs are traced to.
	Tracing   FleetAgentListResponseTracing `json:"tracing"`
	UpdatedAt time.Time                     `json:"updated_at" format:"date-time"`
	JSON      fleetAgentListResponseJSON    `json:"-"`
}

// fleetAgentListResponseJSON contains the JSON metadata for the struct
// [FleetAgentListResponse]
type fleetAgentListResponseJSON struct {
	ID               apijson.Field
	AccessLevel      apijson.Field
	ArchivedAt       apijson.Field
	Backend          apijson.Field
	CanManage        apijson.Field
	CreatedAt        apijson.Field
	Description      apijson.Field
	Display          apijson.Field
	Extras           apijson.Field
	IsOwner          apijson.Field
	Locked           apijson.Field
	LockedAt         apijson.Field
	LockedBy         apijson.Field
	LockedByAPIKeyID apijson.Field
	Model            apijson.Field
	Name             apijson.Field
	Options          apijson.Field
	Owner            apijson.Field
	OwnerID          apijson.Field
	Permissions      apijson.Field
	Tracing          apijson.Field
	UpdatedAt        apijson.Field
	raw              string
	ExtraFields      map[string]apijson.Field
}

func (r *FleetAgentListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseJSON) RawJSON() string {
	return r.raw
}

// The caller's access level on this agent.
type FleetAgentListResponseAccessLevel string

const (
	FleetAgentListResponseAccessLevelRead  FleetAgentListResponseAccessLevel = "read"
	FleetAgentListResponseAccessLevelRun   FleetAgentListResponseAccessLevel = "run"
	FleetAgentListResponseAccessLevelWrite FleetAgentListResponseAccessLevel = "write"
)

func (r FleetAgentListResponseAccessLevel) IsKnown() bool {
	switch r {
	case FleetAgentListResponseAccessLevelRead, FleetAgentListResponseAccessLevelRun, FleetAgentListResponseAccessLevelWrite:
		return true
	}
	return false
}

type FleetAgentListResponseBackend struct {
	// Only for computer_environment. Omit on create to inherit the workspace default.
	// On PATCH, null inherits the default and omitting it keeps the selection. Reads
	// omit it when inheriting the workspace default.
	ComputerEnvironment FleetAgentListResponseBackendComputerEnvironment `json:"computer_environment" api:"nullable"`
	// Required for both computer backends; computer_environment accepts only scope.
	SandboxConfig FleetAgentListResponseBackendSandboxConfig `json:"sandbox_config"`
	// Defaults to state: no computer, files scoped to a thread. sandbox uses an
	// isolated computer; computer_environment uses a workspace-managed environment.
	Type FleetAgentListResponseBackendType `json:"type"`
	JSON fleetAgentListResponseBackendJSON `json:"-"`
}

// fleetAgentListResponseBackendJSON contains the JSON metadata for the struct
// [FleetAgentListResponseBackend]
type fleetAgentListResponseBackendJSON struct {
	ComputerEnvironment apijson.Field
	SandboxConfig       apijson.Field
	Type                apijson.Field
	raw                 string
	ExtraFields         map[string]apijson.Field
}

func (r *FleetAgentListResponseBackend) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseBackendJSON) RawJSON() string {
	return r.raw
}

// Only for computer_environment. Omit on create to inherit the workspace default.
// On PATCH, null inherits the default and omitting it keeps the selection. Reads
// omit it when inheriting the workspace default.
type FleetAgentListResponseBackendComputerEnvironment struct {
	ID   string                                               `json:"id" api:"required" format:"uuid"`
	JSON fleetAgentListResponseBackendComputerEnvironmentJSON `json:"-"`
}

// fleetAgentListResponseBackendComputerEnvironmentJSON contains the JSON metadata
// for the struct [FleetAgentListResponseBackendComputerEnvironment]
type fleetAgentListResponseBackendComputerEnvironmentJSON struct {
	ID          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponseBackendComputerEnvironment) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseBackendComputerEnvironmentJSON) RawJSON() string {
	return r.raw
}

// Required for both computer backends; computer_environment accepts only scope.
type FleetAgentListResponseBackendSandboxConfig struct {
	// Time after a sandbox is stopped before it is deleted, in seconds. Omit it to use
	// the platform default. Set it to 0 to disable automatic deletion.
	DeleteAfterStopSeconds int64 `json:"delete_after_stop_seconds"`
	// Idle timeout after which an unused sandbox is paused, in seconds.
	IdleTtlSeconds int64 `json:"idle_ttl_seconds"`
	// Sandbox policies governing tool execution.
	PolicyIDs []string `json:"policy_ids"`
	// Pinned sandbox instance the agent reuses across runs. When omitted for an
	// agent-scoped sandbox, the server provisions one before returning the agent.
	SandboxID string `json:"sandbox_id"`
	// Server-generated slug used to address a provisioned agent-scoped sandbox.
	SandboxSlug string `json:"sandbox_slug"`
	// Required for sandbox and computer_environment: thread isolates each thread;
	// agent shares one computer across threads.
	Scope FleetAgentListResponseBackendSandboxConfigScope `json:"scope"`
	// Snapshot used when creating new sandbox-backed computers.
	SnapshotID string `json:"snapshot_id"`
	// Current state of a server-provisioned agent-scoped sandbox.
	Status string                                         `json:"status"`
	JSON   fleetAgentListResponseBackendSandboxConfigJSON `json:"-"`
}

// fleetAgentListResponseBackendSandboxConfigJSON contains the JSON metadata for
// the struct [FleetAgentListResponseBackendSandboxConfig]
type fleetAgentListResponseBackendSandboxConfigJSON struct {
	DeleteAfterStopSeconds apijson.Field
	IdleTtlSeconds         apijson.Field
	PolicyIDs              apijson.Field
	SandboxID              apijson.Field
	SandboxSlug            apijson.Field
	Scope                  apijson.Field
	SnapshotID             apijson.Field
	Status                 apijson.Field
	raw                    string
	ExtraFields            map[string]apijson.Field
}

func (r *FleetAgentListResponseBackendSandboxConfig) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseBackendSandboxConfigJSON) RawJSON() string {
	return r.raw
}

// Required for sandbox and computer_environment: thread isolates each thread;
// agent shares one computer across threads.
type FleetAgentListResponseBackendSandboxConfigScope string

const (
	FleetAgentListResponseBackendSandboxConfigScopeThread FleetAgentListResponseBackendSandboxConfigScope = "thread"
	FleetAgentListResponseBackendSandboxConfigScopeAgent  FleetAgentListResponseBackendSandboxConfigScope = "agent"
)

func (r FleetAgentListResponseBackendSandboxConfigScope) IsKnown() bool {
	switch r {
	case FleetAgentListResponseBackendSandboxConfigScopeThread, FleetAgentListResponseBackendSandboxConfigScopeAgent:
		return true
	}
	return false
}

// Defaults to state: no computer, files scoped to a thread. sandbox uses an
// isolated computer; computer_environment uses a workspace-managed environment.
type FleetAgentListResponseBackendType string

const (
	FleetAgentListResponseBackendTypeState               FleetAgentListResponseBackendType = "state"
	FleetAgentListResponseBackendTypeSandbox             FleetAgentListResponseBackendType = "sandbox"
	FleetAgentListResponseBackendTypeComputerEnvironment FleetAgentListResponseBackendType = "computer_environment"
)

func (r FleetAgentListResponseBackendType) IsKnown() bool {
	switch r {
	case FleetAgentListResponseBackendTypeState, FleetAgentListResponseBackendTypeSandbox, FleetAgentListResponseBackendTypeComputerEnvironment:
		return true
	}
	return false
}

type FleetAgentListResponseDisplay struct {
	Icon      string                            `json:"icon"`
	IconColor string                            `json:"icon_color"`
	JSON      fleetAgentListResponseDisplayJSON `json:"-"`
}

// fleetAgentListResponseDisplayJSON contains the JSON metadata for the struct
// [FleetAgentListResponseDisplay]
type fleetAgentListResponseDisplayJSON struct {
	Icon        apijson.Field
	IconColor   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponseDisplay) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseDisplayJSON) RawJSON() string {
	return r.raw
}

type FleetAgentListResponseModel struct {
	// Model id from GET /v1/fleet/models. Built-in ids are `provider:model` (e.g.
	// anthropic:claude-sonnet-4-6); workspace (custom) models use the workspace model
	// id.
	ID   string                          `json:"id"`
	JSON fleetAgentListResponseModelJSON `json:"-"`
}

// fleetAgentListResponseModelJSON contains the JSON metadata for the struct
// [FleetAgentListResponseModel]
type fleetAgentListResponseModelJSON struct {
	ID          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponseModel) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseModelJSON) RawJSON() string {
	return r.raw
}

type FleetAgentListResponseOptions struct {
	// Whether the agent records run inputs/outputs to its tracing project.
	TraceInputsOutputs bool `json:"trace_inputs_outputs"`
	// Default IANA timezone for runs that don't supply one (e.g. trigger-fired runs
	// with no browser). Interactive runs inject the live timezone per-run and override
	// this. Defaults to UTC on create when omitted.
	UserTimezone string                            `json:"user_timezone"`
	JSON         fleetAgentListResponseOptionsJSON `json:"-"`
}

// fleetAgentListResponseOptionsJSON contains the JSON metadata for the struct
// [FleetAgentListResponseOptions]
type fleetAgentListResponseOptionsJSON struct {
	TraceInputsOutputs apijson.Field
	UserTimezone       apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *FleetAgentListResponseOptions) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseOptionsJSON) RawJSON() string {
	return r.raw
}

type FleetAgentListResponseOwner struct {
	ID   string                          `json:"id" format:"uuid"`
	Name string                          `json:"name"`
	JSON fleetAgentListResponseOwnerJSON `json:"-"`
}

// fleetAgentListResponseOwnerJSON contains the JSON metadata for the struct
// [FleetAgentListResponseOwner]
type fleetAgentListResponseOwnerJSON struct {
	ID          apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponseOwner) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseOwnerJSON) RawJSON() string {
	return r.raw
}

type FleetAgentListResponsePermissions struct {
	// Whose credentials the agent runs with. `personal` (the default) uses the calling
	// user's own credentials; `shared` uses a fixed, shared set of credentials, so
	// every caller runs the agent as the same account.
	Identity FleetAgentListResponsePermissionsIdentity `json:"identity"`
	// Per-user access grants, applied on top of `visibility`.
	SharedUsers FleetAgentListResponsePermissionsSharedUsers `json:"shared_users"`
	// Access level every workspace member gets when `visibility` is `tenant`. `read`
	// (the default) allows viewing, `run` adds running, and `write` adds editing; each
	// level includes the ones before it.
	TenantAccessLevel FleetAgentListResponsePermissionsTenantAccessLevel `json:"tenant_access_level"`
	// Where the agent is published. `user` (the default) keeps it private to its
	// owner; `tenant` publishes it to the whole workspace, where every member gets
	// `tenant_access_level`.
	Visibility FleetAgentListResponsePermissionsVisibility `json:"visibility"`
	JSON       fleetAgentListResponsePermissionsJSON       `json:"-"`
}

// fleetAgentListResponsePermissionsJSON contains the JSON metadata for the struct
// [FleetAgentListResponsePermissions]
type fleetAgentListResponsePermissionsJSON struct {
	Identity          apijson.Field
	SharedUsers       apijson.Field
	TenantAccessLevel apijson.Field
	Visibility        apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *FleetAgentListResponsePermissions) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponsePermissionsJSON) RawJSON() string {
	return r.raw
}

// Whose credentials the agent runs with. `personal` (the default) uses the calling
// user's own credentials; `shared` uses a fixed, shared set of credentials, so
// every caller runs the agent as the same account.
type FleetAgentListResponsePermissionsIdentity string

const (
	FleetAgentListResponsePermissionsIdentityPersonal FleetAgentListResponsePermissionsIdentity = "personal"
	FleetAgentListResponsePermissionsIdentityShared   FleetAgentListResponsePermissionsIdentity = "shared"
)

func (r FleetAgentListResponsePermissionsIdentity) IsKnown() bool {
	switch r {
	case FleetAgentListResponsePermissionsIdentityPersonal, FleetAgentListResponsePermissionsIdentityShared:
		return true
	}
	return false
}

// Per-user access grants, applied on top of `visibility`.
type FleetAgentListResponsePermissionsSharedUsers struct {
	// User IDs that can view the agent.
	Read []string `json:"read"`
	// User IDs that can view and run the agent.
	Run []string `json:"run"`
	// Deprecated: use `write`. Accepted on input and echoed on output for backwards
	// compatibility; `update` and `write` resolve to the same users.
	Update []string `json:"update"`
	// User IDs that can view, run, and edit the agent.
	Write []string                                         `json:"write"`
	JSON  fleetAgentListResponsePermissionsSharedUsersJSON `json:"-"`
}

// fleetAgentListResponsePermissionsSharedUsersJSON contains the JSON metadata for
// the struct [FleetAgentListResponsePermissionsSharedUsers]
type fleetAgentListResponsePermissionsSharedUsersJSON struct {
	Read        apijson.Field
	Run         apijson.Field
	Update      apijson.Field
	Write       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponsePermissionsSharedUsers) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponsePermissionsSharedUsersJSON) RawJSON() string {
	return r.raw
}

// Access level every workspace member gets when `visibility` is `tenant`. `read`
// (the default) allows viewing, `run` adds running, and `write` adds editing; each
// level includes the ones before it.
type FleetAgentListResponsePermissionsTenantAccessLevel string

const (
	FleetAgentListResponsePermissionsTenantAccessLevelRead  FleetAgentListResponsePermissionsTenantAccessLevel = "read"
	FleetAgentListResponsePermissionsTenantAccessLevelRun   FleetAgentListResponsePermissionsTenantAccessLevel = "run"
	FleetAgentListResponsePermissionsTenantAccessLevelWrite FleetAgentListResponsePermissionsTenantAccessLevel = "write"
)

func (r FleetAgentListResponsePermissionsTenantAccessLevel) IsKnown() bool {
	switch r {
	case FleetAgentListResponsePermissionsTenantAccessLevelRead, FleetAgentListResponsePermissionsTenantAccessLevelRun, FleetAgentListResponsePermissionsTenantAccessLevelWrite:
		return true
	}
	return false
}

// Where the agent is published. `user` (the default) keeps it private to its
// owner; `tenant` publishes it to the whole workspace, where every member gets
// `tenant_access_level`.
type FleetAgentListResponsePermissionsVisibility string

const (
	FleetAgentListResponsePermissionsVisibilityTenant FleetAgentListResponsePermissionsVisibility = "tenant"
	FleetAgentListResponsePermissionsVisibilityUser   FleetAgentListResponsePermissionsVisibility = "user"
)

func (r FleetAgentListResponsePermissionsVisibility) IsKnown() bool {
	switch r {
	case FleetAgentListResponsePermissionsVisibilityTenant, FleetAgentListResponsePermissionsVisibilityUser:
		return true
	}
	return false
}

// The tracing project the agent's runs are traced to.
type FleetAgentListResponseTracing struct {
	// `dedicated` when the agent traces to its own project; `fleet` when it traces to
	// the workspace's shared `fleet` project.
	Mode FleetAgentListResponseTracingMode `json:"mode"`
	// The tracing project's ID. Set only in `dedicated` mode.
	ProjectID string `json:"project_id" format:"uuid"`
	// The tracing project's name.
	ProjectName string                            `json:"project_name"`
	JSON        fleetAgentListResponseTracingJSON `json:"-"`
}

// fleetAgentListResponseTracingJSON contains the JSON metadata for the struct
// [FleetAgentListResponseTracing]
type fleetAgentListResponseTracingJSON struct {
	Mode        apijson.Field
	ProjectID   apijson.Field
	ProjectName apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetAgentListResponseTracing) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetAgentListResponseTracingJSON) RawJSON() string {
	return r.raw
}

// `dedicated` when the agent traces to its own project; `fleet` when it traces to
// the workspace's shared `fleet` project.
type FleetAgentListResponseTracingMode string

const (
	FleetAgentListResponseTracingModeDedicated FleetAgentListResponseTracingMode = "dedicated"
	FleetAgentListResponseTracingModeFleet     FleetAgentListResponseTracingMode = "fleet"
)

func (r FleetAgentListResponseTracingMode) IsKnown() bool {
	switch r {
	case FleetAgentListResponseTracingModeDedicated, FleetAgentListResponseTracingModeFleet:
		return true
	}
	return false
}

type FleetAgentGetParams struct {
	// Comma-separated relations to hydrate: `owner` (resolve `owner_id` into an
	// `owner` object) and/or `files` (raw file map). Omitted by default. The legacy
	// `include_files=true` boolean is a deprecated alias for `include=files`.
	Include param.Field[FleetAgentGetParamsInclude] `query:"include"`
}

// URLQuery serializes [FleetAgentGetParams]'s query parameters as `url.Values`.
func (r FleetAgentGetParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Comma-separated relations to hydrate: `owner` (resolve `owner_id` into an
// `owner` object) and/or `files` (raw file map). Omitted by default. The legacy
// `include_files=true` boolean is a deprecated alias for `include=files`.
type FleetAgentGetParamsInclude string

const (
	FleetAgentGetParamsIncludeOwner FleetAgentGetParamsInclude = "owner"
	FleetAgentGetParamsIncludeFiles FleetAgentGetParamsInclude = "files"
)

func (r FleetAgentGetParamsInclude) IsKnown() bool {
	switch r {
	case FleetAgentGetParamsIncludeOwner, FleetAgentGetParamsIncludeFiles:
		return true
	}
	return false
}

type FleetAgentListParams struct {
	// Return only these agents (up to 100). Repeat the parameter for each id. Unless
	// `surface` or `is_archived` is also set, agents on every surface and in either
	// archive state are returned.
	ID param.Field[[]string] `query:"id"`
	// Scope of agents to return. `user` (default) returns owned + directly-shared.
	// `tenant` returns workspace-shared only. `workspace_admin` returns every agent in
	// the workspace and requires `workspaces:resources:read-metadata` in addition to
	// `fleet-agents:read`.
	Audience param.Field[FleetAgentListParamsAudience] `query:"audience"`
	// Opaque pagination cursor returned by the previous list call.
	Cursor param.Field[string] `query:"cursor"`
	// Comma-separated relations to hydrate. `owner` resolves each item's `owner_id`
	// into an `owner` object. Omitted by default to avoid overfetching. `files` is not
	// available on the list endpoint.
	Include param.Field[FleetAgentListParamsInclude] `query:"include"`
	// Return only archived agents when `true`. Archived agents are excluded by
	// default.
	IsArchived param.Field[bool] `query:"is_archived"`
	// Case-insensitive substring filter on the agent name.
	Name param.Field[string] `query:"name"`
	// Items per page (1-100). Default 20.
	PageSize param.Field[int64] `query:"page_size"`
	// Field to sort by.
	SortBy param.Field[FleetAgentListParamsSortBy] `query:"sort_by"`
	// Sort direction.
	SortOrder param.Field[FleetAgentListParamsSortOrder] `query:"sort_order"`
}

// URLQuery serializes [FleetAgentListParams]'s query parameters as `url.Values`.
func (r FleetAgentListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Scope of agents to return. `user` (default) returns owned + directly-shared.
// `tenant` returns workspace-shared only. `workspace_admin` returns every agent in
// the workspace and requires `workspaces:resources:read-metadata` in addition to
// `fleet-agents:read`.
type FleetAgentListParamsAudience string

const (
	FleetAgentListParamsAudienceUser           FleetAgentListParamsAudience = "user"
	FleetAgentListParamsAudienceTenant         FleetAgentListParamsAudience = "tenant"
	FleetAgentListParamsAudienceWorkspaceAdmin FleetAgentListParamsAudience = "workspace_admin"
)

func (r FleetAgentListParamsAudience) IsKnown() bool {
	switch r {
	case FleetAgentListParamsAudienceUser, FleetAgentListParamsAudienceTenant, FleetAgentListParamsAudienceWorkspaceAdmin:
		return true
	}
	return false
}

// Comma-separated relations to hydrate. `owner` resolves each item's `owner_id`
// into an `owner` object. Omitted by default to avoid overfetching. `files` is not
// available on the list endpoint.
type FleetAgentListParamsInclude string

const (
	FleetAgentListParamsIncludeOwner FleetAgentListParamsInclude = "owner"
)

func (r FleetAgentListParamsInclude) IsKnown() bool {
	switch r {
	case FleetAgentListParamsIncludeOwner:
		return true
	}
	return false
}

// Field to sort by.
type FleetAgentListParamsSortBy string

const (
	FleetAgentListParamsSortByCreatedAt FleetAgentListParamsSortBy = "created_at"
	FleetAgentListParamsSortByUpdatedAt FleetAgentListParamsSortBy = "updated_at"
	FleetAgentListParamsSortByName      FleetAgentListParamsSortBy = "name"
)

func (r FleetAgentListParamsSortBy) IsKnown() bool {
	switch r {
	case FleetAgentListParamsSortByCreatedAt, FleetAgentListParamsSortByUpdatedAt, FleetAgentListParamsSortByName:
		return true
	}
	return false
}

// Sort direction.
type FleetAgentListParamsSortOrder string

const (
	FleetAgentListParamsSortOrderAsc  FleetAgentListParamsSortOrder = "asc"
	FleetAgentListParamsSortOrderDesc FleetAgentListParamsSortOrder = "desc"
)

func (r FleetAgentListParamsSortOrder) IsKnown() bool {
	switch r {
	case FleetAgentListParamsSortOrderAsc, FleetAgentListParamsSortOrderDesc:
		return true
	}
	return false
}
