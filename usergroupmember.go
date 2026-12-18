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

// UserGroupMemberService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewUserGroupMemberService] method instead.
type UserGroupMemberService struct {
	Options []option.RequestOption
}

// NewUserGroupMemberService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewUserGroupMemberService(opts ...option.RequestOption) (r *UserGroupMemberService) {
	r = &UserGroupMemberService{}
	r.Options = opts
	return
}

// Lists the members of a user group. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read. A cursor this endpoint did not issue for this user group starts again
// at the first page. An organization scoped user group needs
// organization:user-groups:read. A workspace scoped user group needs
// workspaces:user-groups:read in its workspace.
func (r *UserGroupMemberService) List(ctx context.Context, userGroupID string, query UserGroupMemberListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[UserGroupMemberListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/members", pathParam0)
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

// Lists the members of a user group. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read. A cursor this endpoint did not issue for this user group starts again
// at the first page. An organization scoped user group needs
// organization:user-groups:read. A workspace scoped user group needs
// workspaces:user-groups:read in its workspace.
func (r *UserGroupMemberService) ListAutoPaging(ctx context.Context, userGroupID string, query UserGroupMemberListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[UserGroupMemberListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, userGroupID, query, opts...))
}

// Removes an organization member from a user group, along with the workspace
// identities the user group recorded for them. Returns 204 also when the identity
// was not a member. Needs the same permissions as adding members.
func (r *UserGroupMemberService) Delete(ctx context.Context, userGroupID string, identityID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return err
	}
	if identityID == "" {
		err = errors.New("missing required identity_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return err
	}
	pathParam1, err := requestconfig.PathParam("identity_id", identityID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/members/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Adds organization members to a user group and returns a status for each
// identity: CREATED when it was added, UNCHANGED when it was already a member, and
// FAILED when it is not an organization identity in this organization. A workspace
// scoped user group only takes people who are members of its workspace, and also
// records their workspace identity. An organization scoped user group records each
// person's workspace identity in every workspace it is granted into. The other
// identities are still added. A workspace scoped user group needs
// workspaces:user-groups:manage-members in its workspace, and an organization
// scoped user group needs organization:user-groups:manage-members.
func (r *UserGroupMemberService) Add(ctx context.Context, userGroupID string, body UserGroupMemberAddParams, opts ...option.RequestOption) (res *UserGroupMemberAddResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/members", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Lists the workspace identities of a workspace scoped user group's members. A
// page carries next_cursor, which is the value to send back as cursor for the next
// page, and null once the last page has been read. A cursor this endpoint did not
// issue for this user group starts again at the first page. Needs
// workspaces:user-groups:read in the user group's workspace.
func (r *UserGroupMemberService) ListWorkspace(ctx context.Context, userGroupID string, query UserGroupMemberListWorkspaceParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[UserGroupMemberListWorkspaceResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspace-members", pathParam0)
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

// Lists the workspace identities of a workspace scoped user group's members. A
// page carries next_cursor, which is the value to send back as cursor for the next
// page, and null once the last page has been read. A cursor this endpoint did not
// issue for this user group starts again at the first page. Needs
// workspaces:user-groups:read in the user group's workspace.
func (r *UserGroupMemberService) ListWorkspaceAutoPaging(ctx context.Context, userGroupID string, query UserGroupMemberListWorkspaceParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[UserGroupMemberListWorkspaceResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.ListWorkspace(ctx, userGroupID, query, opts...))
}

type UserGroupMemberListResponse struct {
	CreatedAt  string                          `json:"created_at" api:"required"`
	IdentityID string                          `json:"identity_id" api:"required" format:"uuid"`
	JSON       userGroupMemberListResponseJSON `json:"-"`
}

// userGroupMemberListResponseJSON contains the JSON metadata for the struct
// [UserGroupMemberListResponse]
type userGroupMemberListResponseJSON struct {
	CreatedAt   apijson.Field
	IdentityID  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupMemberListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupMemberListResponseJSON) RawJSON() string {
	return r.raw
}

type UserGroupMemberAddResponse struct {
	Statuses []UserGroupMemberAddResponseStatus `json:"statuses" api:"required"`
	JSON     userGroupMemberAddResponseJSON     `json:"-"`
}

// userGroupMemberAddResponseJSON contains the JSON metadata for the struct
// [UserGroupMemberAddResponse]
type userGroupMemberAddResponseJSON struct {
	Statuses    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupMemberAddResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupMemberAddResponseJSON) RawJSON() string {
	return r.raw
}

type UserGroupMemberAddResponseStatus struct {
	ID          string                                   `json:"id" api:"required" format:"uuid"`
	Status      UserGroupMemberAddResponseStatusesStatus `json:"status" api:"required"`
	Description string                                   `json:"description"`
	JSON        userGroupMemberAddResponseStatusJSON     `json:"-"`
}

// userGroupMemberAddResponseStatusJSON contains the JSON metadata for the struct
// [UserGroupMemberAddResponseStatus]
type userGroupMemberAddResponseStatusJSON struct {
	ID          apijson.Field
	Status      apijson.Field
	Description apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupMemberAddResponseStatus) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupMemberAddResponseStatusJSON) RawJSON() string {
	return r.raw
}

type UserGroupMemberAddResponseStatusesStatus string

const (
	UserGroupMemberAddResponseStatusesStatusCreated   UserGroupMemberAddResponseStatusesStatus = "CREATED"
	UserGroupMemberAddResponseStatusesStatusUnchanged UserGroupMemberAddResponseStatusesStatus = "UNCHANGED"
	UserGroupMemberAddResponseStatusesStatusFailed    UserGroupMemberAddResponseStatusesStatus = "FAILED"
)

func (r UserGroupMemberAddResponseStatusesStatus) IsKnown() bool {
	switch r {
	case UserGroupMemberAddResponseStatusesStatusCreated, UserGroupMemberAddResponseStatusesStatusUnchanged, UserGroupMemberAddResponseStatusesStatusFailed:
		return true
	}
	return false
}

type UserGroupMemberListWorkspaceResponse struct {
	CreatedAt   string                                   `json:"created_at" api:"required"`
	IdentityID  string                                   `json:"identity_id" api:"required" format:"uuid"`
	WorkspaceID string                                   `json:"workspace_id" api:"required" format:"uuid"`
	JSON        userGroupMemberListWorkspaceResponseJSON `json:"-"`
}

// userGroupMemberListWorkspaceResponseJSON contains the JSON metadata for the
// struct [UserGroupMemberListWorkspaceResponse]
type userGroupMemberListWorkspaceResponseJSON struct {
	CreatedAt   apijson.Field
	IdentityID  apijson.Field
	WorkspaceID apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupMemberListWorkspaceResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupMemberListWorkspaceResponseJSON) RawJSON() string {
	return r.raw
}

type UserGroupMemberListParams struct {
	// Where to resume, taken from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Members per page
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [UserGroupMemberListParams]'s query parameters as
// `url.Values`.
func (r UserGroupMemberListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type UserGroupMemberAddParams struct {
	// IdentityIDs are the organization identities of the users to add.
	IdentityIDs param.Field[[]string] `json:"identity_ids" api:"required" format:"uuid"`
}

func (r UserGroupMemberAddParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type UserGroupMemberListWorkspaceParams struct {
	// Where to resume, taken from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Members per page
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [UserGroupMemberListWorkspaceParams]'s query parameters as
// `url.Values`.
func (r UserGroupMemberListWorkspaceParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
