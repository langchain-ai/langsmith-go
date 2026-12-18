// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
)

// UserGroupService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewUserGroupService] method instead.
type UserGroupService struct {
	Options        []option.RequestOption
	Members        *UserGroupMemberService
	AccessPolicies *UserGroupAccessPolicyService
	Workspaces     *UserGroupWorkspaceService
}

// NewUserGroupService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewUserGroupService(opts ...option.RequestOption) (r *UserGroupService) {
	r = &UserGroupService{}
	r.Options = opts
	r.Members = NewUserGroupMemberService(opts...)
	r.AccessPolicies = NewUserGroupAccessPolicyService(opts...)
	r.Workspaces = NewUserGroupWorkspaceService(opts...)
	return
}

// Creates an organization-wide user group. Needs organization:user-groups:manage.
// Workspace scoped user groups are not created here: granting an organization-wide
// user group access to a workspace creates its workspace scoped user group there,
// so workspace_id and parent_user_group_id return 400.
func (r *UserGroupService) New(ctx context.Context, body UserGroupNewParams, opts ...option.RequestOption) (res *UserGroup, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/platform/orgs/current/user-groups"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Gets one user group in the organization. An organization scoped user group needs
// organization:user-groups:read. A workspace scoped user group needs
// workspaces:user-groups:read in its workspace.
func (r *UserGroupService) Get(ctx context.Context, userGroupID string, opts ...option.RequestOption) (res *UserGroup, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Renames an organization-wide user group or changes its description or IdP group
// mapping. Omitted fields are left unchanged, and a null description or
// idp_group_name clears it. idp_sync_enabled needs an IdP group. A workspace
// scoped user group returns 400: its workspace grant creates and deletes it. Needs
// organization:user-groups:manage.
func (r *UserGroupService) Update(ctx context.Context, userGroupID string, body UserGroupUpdateParams, opts ...option.RequestOption) (res *UserGroup, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Lists the organization's user groups in name order. A page carries next_cursor,
// which is the value to send back as cursor for the next page, and null once the
// last page has been read. A cursor this endpoint did not issue, or one issued for
// different filters, starts again at the first page. Organization scoped user
// groups are listed when the caller has organization:user-groups:read. Workspace
// scoped user groups are listed only in workspaces where the caller has
// workspaces:user-groups:read. With workspace_id, the list has the workspace's own
// user groups and the organization scoped user groups granted into it, each with
// role_id and role_name; granted user groups are also listed when the caller has
// workspaces:user-groups:read in that workspace.
func (r *UserGroupService) List(ctx context.Context, query UserGroupListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[UserGroupListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/platform/orgs/current/user-groups"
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

// Lists the organization's user groups in name order. A page carries next_cursor,
// which is the value to send back as cursor for the next page, and null once the
// last page has been read. A cursor this endpoint did not issue, or one issued for
// different filters, starts again at the first page. Organization scoped user
// groups are listed when the caller has organization:user-groups:read. Workspace
// scoped user groups are listed only in workspaces where the caller has
// workspaces:user-groups:read. With workspace_id, the list has the workspace's own
// user groups and the organization scoped user groups granted into it, each with
// role_id and role_name; granted user groups are also listed when the caller has
// workspaces:user-groups:read in that workspace.
func (r *UserGroupService) ListAutoPaging(ctx context.Context, query UserGroupListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[UserGroupListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// Deletes an organization-wide user group with its members, workspace grants and
// access policies, and the workspace scoped user groups under it. A workspace
// scoped user group returns 400: removing its parent's grant in the workspace
// deletes it. Returns 204 also when the user group does not exist. Needs
// organization:user-groups:manage.
func (r *UserGroupService) Delete(ctx context.Context, userGroupID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

type UserGroup struct {
	ID             string `json:"id" api:"required" format:"uuid"`
	CreatedAt      string `json:"created_at" api:"required"`
	Description    string `json:"description" api:"required"`
	IdpSyncEnabled bool   `json:"idp_sync_enabled" api:"required"`
	Name           string `json:"name" api:"required"`
	OrganizationID string `json:"organization_id" api:"required" format:"uuid"`
	UpdatedAt      string `json:"updated_at" api:"required"`
	IdpGroupName   string `json:"idp_group_name"`
	// ParentUserGroupID is the organization-wide user group a workspace user group
	// belongs to. It is omitted for organization-wide user groups.
	ParentUserGroupID string `json:"parent_user_group_id" format:"uuid"`
	// WorkspaceID is the workspace the user group belongs to. It is omitted for
	// organization-wide user groups.
	WorkspaceID string        `json:"workspace_id" format:"uuid"`
	JSON        userGroupJSON `json:"-"`
}

// userGroupJSON contains the JSON metadata for the struct [UserGroup]
type userGroupJSON struct {
	ID                apijson.Field
	CreatedAt         apijson.Field
	Description       apijson.Field
	IdpSyncEnabled    apijson.Field
	Name              apijson.Field
	OrganizationID    apijson.Field
	UpdatedAt         apijson.Field
	IdpGroupName      apijson.Field
	ParentUserGroupID apijson.Field
	WorkspaceID       apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *UserGroup) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupJSON) RawJSON() string {
	return r.raw
}

type UserGroupListResponse struct {
	ID             string `json:"id" api:"required" format:"uuid"`
	CreatedAt      string `json:"created_at" api:"required"`
	Description    string `json:"description" api:"required"`
	IdpSyncEnabled bool   `json:"idp_sync_enabled" api:"required"`
	Name           string `json:"name" api:"required"`
	OrganizationID string `json:"organization_id" api:"required" format:"uuid"`
	UpdatedAt      string `json:"updated_at" api:"required"`
	IdpGroupName   string `json:"idp_group_name"`
	// ParentUserGroupID is the organization-wide user group a workspace user group
	// belongs to. It is omitted for organization-wide user groups.
	ParentUserGroupID string `json:"parent_user_group_id" format:"uuid"`
	// RoleID is the role an organization scoped user group is granted in the workspace
	// given by the workspace_id filter. It is omitted otherwise.
	RoleID string `json:"role_id" format:"uuid"`
	// RoleName is the display name of RoleID.
	RoleName string `json:"role_name"`
	// WorkspaceID is the workspace the user group belongs to. It is omitted for
	// organization-wide user groups.
	WorkspaceID string                    `json:"workspace_id" format:"uuid"`
	JSON        userGroupListResponseJSON `json:"-"`
}

// userGroupListResponseJSON contains the JSON metadata for the struct
// [UserGroupListResponse]
type userGroupListResponseJSON struct {
	ID                apijson.Field
	CreatedAt         apijson.Field
	Description       apijson.Field
	IdpSyncEnabled    apijson.Field
	Name              apijson.Field
	OrganizationID    apijson.Field
	UpdatedAt         apijson.Field
	IdpGroupName      apijson.Field
	ParentUserGroupID apijson.Field
	RoleID            apijson.Field
	RoleName          apijson.Field
	WorkspaceID       apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *UserGroupListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupListResponseJSON) RawJSON() string {
	return r.raw
}

type UserGroupNewParams struct {
	// Name of the user group. It must be unique among the organization's
	// organization-wide user groups.
	Name param.Field[string] `json:"name" api:"required"`
	// Description of the user group. Defaults to empty.
	Description param.Field[string] `json:"description"`
	// Rejected with 400 for the same reason as workspace_id.
	ParentUserGroupID param.Field[string] `json:"parent_user_group_id" format:"uuid"`
	// Rejected with 400, so a request for a workspace user group does not create an
	// organization-wide user group. Granting a user group a workspace creates its
	// workspace user group.
	WorkspaceID param.Field[string] `json:"workspace_id" format:"uuid"`
}

func (r UserGroupNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type UserGroupUpdateParams struct {
	// Description is cleared by null.
	Description param.Field[string] `json:"description"`
	// IdpGroupName is cleared by null. Workspace scoped user groups cannot have one.
	IdpGroupName param.Field[string] `json:"idp_group_name"`
	// IdpSyncEnabled can be true only while the user group has an IdpGroupName.
	IdpSyncEnabled param.Field[bool] `json:"idp_sync_enabled"`
	// Name is the new name. It must be unique among the organization's
	// organization-wide user groups.
	Name param.Field[string] `json:"name"`
}

func (r UserGroupUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type UserGroupListParams struct {
	// Where to resume, taken from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Only return user groups this organization identity is a direct member of
	IdentityID param.Field[string] `query:"identity_id" format:"uuid"`
	// User Groups per page
	PageSize param.Field[int64] `query:"page_size"`
	// Only return workspace user groups under this organization-wide user group
	ParentUserGroupID param.Field[string] `query:"parent_user_group_id" format:"uuid"`
	// Only return user groups that belong to or are granted into this workspace
	WorkspaceID param.Field[string] `query:"workspace_id" format:"uuid"`
}

// URLQuery serializes [UserGroupListParams]'s query parameters as `url.Values`.
func (r UserGroupListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
