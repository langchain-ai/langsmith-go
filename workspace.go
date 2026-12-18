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

// WorkspaceService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewWorkspaceService] method instead.
type WorkspaceService struct {
	Options []option.RequestOption
}

// NewWorkspaceService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewWorkspaceService(opts ...option.RequestOption) (r *WorkspaceService) {
	r = &WorkspaceService{}
	r.Options = opts
	return
}

// Create a new workspace.
func (r *WorkspaceService) New(ctx context.Context, body WorkspaceNewParams, opts ...option.RequestOption) (res *WorkspaceNewResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/workspaces"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Get a single workspace by ID, scoped to the current org and identity.
func (r *WorkspaceService) Get(ctx context.Context, workspaceID string, query WorkspaceGetParams, opts ...option.RequestOption) (res *WorkspaceGetResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/workspaces/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Rename a workspace in the current organization.
//
// Requires the workspace settings manage permission. A name that is already taken
// returns 409.
func (r *WorkspaceService) Update(ctx context.Context, workspaceID string, body WorkspaceUpdateParams, opts ...option.RequestOption) (res *WorkspaceUpdateResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/workspaces/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Delete a workspace and its data.
//
// Only the workspace the request is scoped to (the X-Tenant-Id header, or the API
// key's workspace) can be deleted; any other ID returns 403. Requires the
// workspace delete permission.
func (r *WorkspaceService) Delete(ctx context.Context, workspaceID string, opts ...option.RequestOption) (res *WorkspaceDeleteResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/workspaces/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, &res, opts...)
	return res, err
}

// Get all workspaces visible to this auth in the current org. Does not create a
// new workspace/org.
//
// Deprecated: use GET /api/v2/workspaces, which returns an object with items and
// next_cursor. Pass next_cursor as cursor until it is null. The include_deleted
// option is supported on both versions.
//
// Deprecated: Deprecated: use ListV2 instead, which calls GET /api/v2/workspaces
// and pages with a cursor. The v1 endpoint is scheduled for removal on May
// 31, 2027.
func (r *WorkspaceService) ListV1(ctx context.Context, query WorkspaceListV1Params, opts ...option.RequestOption) (res *[]WorkspaceListV1Response, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/workspaces"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// List the workspaces in the current organization where the caller has a role,
// with the caller's role and permissions in each. Workspaces are sorted by
// sort_by, then by id. Pass next_cursor as cursor to retrieve the next page,
// keeping the other query parameters unchanged. Pagination reflects the current
// workspaces on each request, rather than a snapshot.
func (r *WorkspaceService) ListV2(ctx context.Context, query WorkspaceListV2Params, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[WorkspaceListV2Response], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v2/workspaces"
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

// List the workspaces in the current organization where the caller has a role,
// with the caller's role and permissions in each. Workspaces are sorted by
// sort_by, then by id. Pass next_cursor as cursor to retrieve the next page,
// keeping the other query parameters unchanged. Pagination reflects the current
// workspaces on each request, rather than a snapshot.
func (r *WorkspaceService) ListV2AutoPaging(ctx context.Context, query WorkspaceListV2Params, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[WorkspaceListV2Response] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.ListV2(ctx, query, opts...))
}

// Get all workspaces visible to this auth in the current org. Does not create a
// new workspace/org.
//
// Deprecated: use GET /api/v2/workspaces, which returns an object with items and
// next_cursor. Pass next_cursor as cursor until it is null. The include_deleted
// option is supported on both versions.
func (r *WorkspaceService) List(ctx context.Context, body WorkspaceListParams, opts ...option.RequestOption) (res *[]WorkspaceListResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/workspaces"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, body, &res, opts...)
	return res, err
}

type WorkspaceNewResponse struct {
	ID                       string    `json:"id" api:"required" format:"uuid"`
	CreatedAt                time.Time `json:"created_at" api:"required" format:"date-time"`
	DisplayName              string    `json:"display_name" api:"required"`
	IsDeleted                bool      `json:"is_deleted" api:"required"`
	IsPersonal               bool      `json:"is_personal" api:"required"`
	DataPlaneFrontendEnabled bool      `json:"data_plane_frontend_enabled"`
	DataPlaneName            string    `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion          string    `json:"data_plane_region" api:"nullable"`
	DataPlaneURL             string    `json:"data_plane_url" api:"nullable"`
	OrganizationID           string    `json:"organization_id" api:"nullable" format:"uuid"`
	Permissions              []string  `json:"permissions" api:"nullable"`
	// Deprecated: deprecated
	ReadOnly     bool                     `json:"read_only"`
	RoleID       string                   `json:"role_id" api:"nullable" format:"uuid"`
	RoleName     string                   `json:"role_name" api:"nullable"`
	TenantHandle string                   `json:"tenant_handle" api:"nullable"`
	JSON         workspaceNewResponseJSON `json:"-"`
}

// workspaceNewResponseJSON contains the JSON metadata for the struct
// [WorkspaceNewResponse]
type workspaceNewResponseJSON struct {
	ID                       apijson.Field
	CreatedAt                apijson.Field
	DisplayName              apijson.Field
	IsDeleted                apijson.Field
	IsPersonal               apijson.Field
	DataPlaneFrontendEnabled apijson.Field
	DataPlaneName            apijson.Field
	DataPlaneRegion          apijson.Field
	DataPlaneURL             apijson.Field
	OrganizationID           apijson.Field
	Permissions              apijson.Field
	ReadOnly                 apijson.Field
	RoleID                   apijson.Field
	RoleName                 apijson.Field
	TenantHandle             apijson.Field
	raw                      string
	ExtraFields              map[string]apijson.Field
}

func (r *WorkspaceNewResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r workspaceNewResponseJSON) RawJSON() string {
	return r.raw
}

type WorkspaceGetResponse struct {
	ID                       string    `json:"id" api:"required" format:"uuid"`
	CreatedAt                time.Time `json:"created_at" api:"required" format:"date-time"`
	DisplayName              string    `json:"display_name" api:"required"`
	IsDeleted                bool      `json:"is_deleted" api:"required"`
	IsPersonal               bool      `json:"is_personal" api:"required"`
	DataPlaneFrontendEnabled bool      `json:"data_plane_frontend_enabled"`
	DataPlaneName            string    `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion          string    `json:"data_plane_region" api:"nullable"`
	DataPlaneURL             string    `json:"data_plane_url" api:"nullable"`
	OrganizationID           string    `json:"organization_id" api:"nullable" format:"uuid"`
	Permissions              []string  `json:"permissions" api:"nullable"`
	// Deprecated: deprecated
	ReadOnly     bool                     `json:"read_only"`
	RoleID       string                   `json:"role_id" api:"nullable" format:"uuid"`
	RoleName     string                   `json:"role_name" api:"nullable"`
	TenantHandle string                   `json:"tenant_handle" api:"nullable"`
	JSON         workspaceGetResponseJSON `json:"-"`
}

// workspaceGetResponseJSON contains the JSON metadata for the struct
// [WorkspaceGetResponse]
type workspaceGetResponseJSON struct {
	ID                       apijson.Field
	CreatedAt                apijson.Field
	DisplayName              apijson.Field
	IsDeleted                apijson.Field
	IsPersonal               apijson.Field
	DataPlaneFrontendEnabled apijson.Field
	DataPlaneName            apijson.Field
	DataPlaneRegion          apijson.Field
	DataPlaneURL             apijson.Field
	OrganizationID           apijson.Field
	Permissions              apijson.Field
	ReadOnly                 apijson.Field
	RoleID                   apijson.Field
	RoleName                 apijson.Field
	TenantHandle             apijson.Field
	raw                      string
	ExtraFields              map[string]apijson.Field
}

func (r *WorkspaceGetResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r workspaceGetResponseJSON) RawJSON() string {
	return r.raw
}

type WorkspaceUpdateResponse struct {
	ID                       string    `json:"id" api:"required" format:"uuid"`
	CreatedAt                time.Time `json:"created_at" api:"required" format:"date-time"`
	DisplayName              string    `json:"display_name" api:"required"`
	IsDeleted                bool      `json:"is_deleted" api:"required"`
	IsPersonal               bool      `json:"is_personal" api:"required"`
	DataPlaneFrontendEnabled bool      `json:"data_plane_frontend_enabled"`
	DataPlaneName            string    `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion          string    `json:"data_plane_region" api:"nullable"`
	DataPlaneURL             string    `json:"data_plane_url" api:"nullable"`
	OrganizationID           string    `json:"organization_id" api:"nullable" format:"uuid"`
	Permissions              []string  `json:"permissions" api:"nullable"`
	// Deprecated: deprecated
	ReadOnly     bool                        `json:"read_only"`
	RoleID       string                      `json:"role_id" api:"nullable" format:"uuid"`
	RoleName     string                      `json:"role_name" api:"nullable"`
	TenantHandle string                      `json:"tenant_handle" api:"nullable"`
	JSON         workspaceUpdateResponseJSON `json:"-"`
}

// workspaceUpdateResponseJSON contains the JSON metadata for the struct
// [WorkspaceUpdateResponse]
type workspaceUpdateResponseJSON struct {
	ID                       apijson.Field
	CreatedAt                apijson.Field
	DisplayName              apijson.Field
	IsDeleted                apijson.Field
	IsPersonal               apijson.Field
	DataPlaneFrontendEnabled apijson.Field
	DataPlaneName            apijson.Field
	DataPlaneRegion          apijson.Field
	DataPlaneURL             apijson.Field
	OrganizationID           apijson.Field
	Permissions              apijson.Field
	ReadOnly                 apijson.Field
	RoleID                   apijson.Field
	RoleName                 apijson.Field
	TenantHandle             apijson.Field
	raw                      string
	ExtraFields              map[string]apijson.Field
}

func (r *WorkspaceUpdateResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r workspaceUpdateResponseJSON) RawJSON() string {
	return r.raw
}

type WorkspaceDeleteResponse = interface{}

type WorkspaceListV1Response struct {
	ID                       string    `json:"id" api:"required" format:"uuid"`
	CreatedAt                time.Time `json:"created_at" api:"required" format:"date-time"`
	DisplayName              string    `json:"display_name" api:"required"`
	IsDeleted                bool      `json:"is_deleted" api:"required"`
	IsPersonal               bool      `json:"is_personal" api:"required"`
	DataPlaneFrontendEnabled bool      `json:"data_plane_frontend_enabled"`
	DataPlaneName            string    `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion          string    `json:"data_plane_region" api:"nullable"`
	DataPlaneURL             string    `json:"data_plane_url" api:"nullable"`
	OrganizationID           string    `json:"organization_id" api:"nullable" format:"uuid"`
	Permissions              []string  `json:"permissions" api:"nullable"`
	// Deprecated: deprecated
	ReadOnly     bool                        `json:"read_only"`
	RoleID       string                      `json:"role_id" api:"nullable" format:"uuid"`
	RoleName     string                      `json:"role_name" api:"nullable"`
	TenantHandle string                      `json:"tenant_handle" api:"nullable"`
	JSON         workspaceListV1ResponseJSON `json:"-"`
}

// workspaceListV1ResponseJSON contains the JSON metadata for the struct
// [WorkspaceListV1Response]
type workspaceListV1ResponseJSON struct {
	ID                       apijson.Field
	CreatedAt                apijson.Field
	DisplayName              apijson.Field
	IsDeleted                apijson.Field
	IsPersonal               apijson.Field
	DataPlaneFrontendEnabled apijson.Field
	DataPlaneName            apijson.Field
	DataPlaneRegion          apijson.Field
	DataPlaneURL             apijson.Field
	OrganizationID           apijson.Field
	Permissions              apijson.Field
	ReadOnly                 apijson.Field
	RoleID                   apijson.Field
	RoleName                 apijson.Field
	TenantHandle             apijson.Field
	raw                      string
	ExtraFields              map[string]apijson.Field
}

func (r *WorkspaceListV1Response) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r workspaceListV1ResponseJSON) RawJSON() string {
	return r.raw
}

type WorkspaceListV2Response struct {
	ID                       string    `json:"id" api:"required" format:"uuid"`
	CreatedAt                time.Time `json:"created_at" api:"required" format:"date-time"`
	DisplayName              string    `json:"display_name" api:"required"`
	IsDeleted                bool      `json:"is_deleted" api:"required"`
	IsPersonal               bool      `json:"is_personal" api:"required"`
	DataPlaneFrontendEnabled bool      `json:"data_plane_frontend_enabled"`
	DataPlaneName            string    `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion          string    `json:"data_plane_region" api:"nullable"`
	DataPlaneURL             string    `json:"data_plane_url" api:"nullable"`
	OrganizationID           string    `json:"organization_id" api:"nullable" format:"uuid"`
	Permissions              []string  `json:"permissions" api:"nullable"`
	// Deprecated: deprecated
	ReadOnly     bool                        `json:"read_only"`
	RoleID       string                      `json:"role_id" api:"nullable" format:"uuid"`
	RoleName     string                      `json:"role_name" api:"nullable"`
	TenantHandle string                      `json:"tenant_handle" api:"nullable"`
	JSON         workspaceListV2ResponseJSON `json:"-"`
}

// workspaceListV2ResponseJSON contains the JSON metadata for the struct
// [WorkspaceListV2Response]
type workspaceListV2ResponseJSON struct {
	ID                       apijson.Field
	CreatedAt                apijson.Field
	DisplayName              apijson.Field
	IsDeleted                apijson.Field
	IsPersonal               apijson.Field
	DataPlaneFrontendEnabled apijson.Field
	DataPlaneName            apijson.Field
	DataPlaneRegion          apijson.Field
	DataPlaneURL             apijson.Field
	OrganizationID           apijson.Field
	Permissions              apijson.Field
	ReadOnly                 apijson.Field
	RoleID                   apijson.Field
	RoleName                 apijson.Field
	TenantHandle             apijson.Field
	raw                      string
	ExtraFields              map[string]apijson.Field
}

func (r *WorkspaceListV2Response) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r workspaceListV2ResponseJSON) RawJSON() string {
	return r.raw
}

type WorkspaceNewParams struct {
	DisplayName  param.Field[string] `json:"display_name" api:"required"`
	ID           param.Field[string] `json:"id" format:"uuid"`
	TenantHandle param.Field[string] `json:"tenant_handle"`
}

func (r WorkspaceNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type WorkspaceGetParams struct {
	// Accepted only from a data plane service; other callers get 403.
	DataPlaneID param.Field[string] `query:"data_plane_id" format:"uuid"`
	// Also return the workspace if it has been deleted.
	IncludeDeleted param.Field[bool] `query:"include_deleted"`
}

// URLQuery serializes [WorkspaceGetParams]'s query parameters as `url.Values`.
func (r WorkspaceGetParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type WorkspaceUpdateParams struct {
	// New workspace name. Letters, digits, spaces and - \_ ' @ ( ) only.
	DisplayName param.Field[string] `json:"display_name" api:"required"`
}

func (r WorkspaceUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type WorkspaceListV1Params struct {
	DataPlaneID    param.Field[string] `query:"data_plane_id" format:"uuid"`
	IncludeDeleted param.Field[bool]   `query:"include_deleted"`
}

// URLQuery serializes [WorkspaceListV1Params]'s query parameters as `url.Values`.
func (r WorkspaceListV1Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type WorkspaceListV2Params struct {
	// Opaque cursor from a previous response
	Cursor param.Field[string] `query:"cursor"`
	// Include deleted workspaces
	IncludeDeleted param.Field[bool] `query:"include_deleted"`
	// Number of workspaces per page
	PageSize param.Field[int64] `query:"page_size"`
	// Field to sort by
	SortBy param.Field[WorkspaceListV2ParamsSortBy] `query:"sort_by"`
	// Sort direction
	SortOrder param.Field[WorkspaceListV2ParamsSortOrder] `query:"sort_order"`
}

// URLQuery serializes [WorkspaceListV2Params]'s query parameters as `url.Values`.
func (r WorkspaceListV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Field to sort by
type WorkspaceListV2ParamsSortBy string

const (
	WorkspaceListV2ParamsSortByDisplayName WorkspaceListV2ParamsSortBy = "display_name"
	WorkspaceListV2ParamsSortByCreatedAt   WorkspaceListV2ParamsSortBy = "created_at"
)

func (r WorkspaceListV2ParamsSortBy) IsKnown() bool {
	switch r {
	case WorkspaceListV2ParamsSortByDisplayName, WorkspaceListV2ParamsSortByCreatedAt:
		return true
	}
	return false
}

// Sort direction
type WorkspaceListV2ParamsSortOrder string

const (
	WorkspaceListV2ParamsSortOrderAsc  WorkspaceListV2ParamsSortOrder = "asc"
	WorkspaceListV2ParamsSortOrderDesc WorkspaceListV2ParamsSortOrder = "desc"
)

func (r WorkspaceListV2ParamsSortOrder) IsKnown() bool {
	switch r {
	case WorkspaceListV2ParamsSortOrderAsc, WorkspaceListV2ParamsSortOrderDesc:
		return true
	}
	return false
}

type WorkspaceListParams struct {
	DataPlaneID    param.Field[string] `query:"data_plane_id" format:"uuid"`
	IncludeDeleted param.Field[bool]   `query:"include_deleted"`
}

// URLQuery serializes [WorkspaceListParams]'s query parameters as `url.Values`.
func (r WorkspaceListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
