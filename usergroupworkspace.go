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

// UserGroupWorkspaceService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewUserGroupWorkspaceService] method instead.
type UserGroupWorkspaceService struct {
	Options []option.RequestOption
}

// NewUserGroupWorkspaceService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewUserGroupWorkspaceService(opts ...option.RequestOption) (r *UserGroupWorkspaceService) {
	r = &UserGroupWorkspaceService{}
	r.Options = opts
	return
}

// Gives an organization-wide user group a role in a workspace. User Group members
// who are members of the workspace get the role's permissions there, and their
// workspace identities are recorded as the user group's members in the workspace.
// The grant also creates the user group's workspace scoped user group in the
// workspace, named after the user group and the workspace id, with no members or
// access policies. A user group has at most one grant per workspace. A workspace
// scoped user group's grant is set when it is created, so it cannot be granted.
// Needs organization:user-groups:manage-grants.
func (r *UserGroupWorkspaceService) New(ctx context.Context, userGroupID string, body UserGroupWorkspaceNewParams, opts ...option.RequestOption) (res *UserGroupWorkspaceGrant, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspaces", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Gets an organization-wide user group's grant in one workspace. A workspace
// scoped user group returns 400, since its access to its own workspace is set when
// it is created. Needs organization:user-groups:read, or
// workspaces:user-groups:read in the workspace.
func (r *UserGroupWorkspaceService) Get(ctx context.Context, userGroupID string, workspaceID string, opts ...option.RequestOption) (res *UserGroupWorkspaceGrant, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspaces/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Changes an organization-wide user group's role in a workspace it has access to.
// User Group members get the new role's permissions there in place of the old
// role's. Access policies attached to the user group for the workspace stay
// attached. Needs organization:user-groups:manage-grants.
func (r *UserGroupWorkspaceService) Update(ctx context.Context, userGroupID string, workspaceID string, body UserGroupWorkspaceUpdateParams, opts ...option.RequestOption) (res *UserGroupWorkspaceGrant, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspaces/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Lists the workspaces an organization-wide user group has access to and its role
// in each. A workspace scoped user group returns 400, since its access to its own
// workspace is set when it is created. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read. A cursor this endpoint did not issue for this user group starts again
// at the first page. Needs organization:user-groups:read.
func (r *UserGroupWorkspaceService) List(ctx context.Context, userGroupID string, query UserGroupWorkspaceListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[UserGroupWorkspaceGrant], err error) {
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
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspaces", pathParam0)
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

// Lists the workspaces an organization-wide user group has access to and its role
// in each. A workspace scoped user group returns 400, since its access to its own
// workspace is set when it is created. A page carries next_cursor, which is the
// value to send back as cursor for the next page, and null once the last page has
// been read. A cursor this endpoint did not issue for this user group starts again
// at the first page. Needs organization:user-groups:read.
func (r *UserGroupWorkspaceService) ListAutoPaging(ctx context.Context, userGroupID string, query UserGroupWorkspaceListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[UserGroupWorkspaceGrant] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, userGroupID, query, opts...))
}

// Removes an organization-wide user group's grant in a workspace. This also
// detaches the user group's access policies attached for that workspace and
// deletes the user group's workspace scoped user group there. Policies attached
// for every workspace stay. Returns 204 also when the user group had no access to
// the workspace. Needs organization:user-groups:manage-grants.
func (r *UserGroupWorkspaceService) Delete(ctx context.Context, userGroupID string, workspaceID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return err
	}
	if workspaceID == "" {
		err = errors.New("missing required workspace_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return err
	}
	pathParam1, err := requestconfig.PathParam("workspace_id", workspaceID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/workspaces/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

type UserGroupWorkspaceGrant struct {
	CreatedAt   string                      `json:"created_at" api:"required"`
	RoleID      string                      `json:"role_id" api:"required" format:"uuid"`
	RoleName    string                      `json:"role_name" api:"required"`
	UpdatedAt   string                      `json:"updated_at" api:"required"`
	WorkspaceID string                      `json:"workspace_id" api:"required" format:"uuid"`
	JSON        userGroupWorkspaceGrantJSON `json:"-"`
}

// userGroupWorkspaceGrantJSON contains the JSON metadata for the struct
// [UserGroupWorkspaceGrant]
type userGroupWorkspaceGrantJSON struct {
	CreatedAt   apijson.Field
	RoleID      apijson.Field
	RoleName    apijson.Field
	UpdatedAt   apijson.Field
	WorkspaceID apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupWorkspaceGrant) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupWorkspaceGrantJSON) RawJSON() string {
	return r.raw
}

type UserGroupWorkspaceNewParams struct {
	// RoleID is a workspace role: a built-in one, or a custom one in this
	// organization.
	RoleID param.Field[string] `json:"role_id" api:"required" format:"uuid"`
	// WorkspaceID is a workspace in this organization that the user group has no
	// access to yet.
	WorkspaceID param.Field[string] `json:"workspace_id" api:"required" format:"uuid"`
}

func (r UserGroupWorkspaceNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type UserGroupWorkspaceUpdateParams struct {
	// RoleID is a workspace role: a built-in one, or a custom one in this
	// organization.
	RoleID param.Field[string] `json:"role_id" api:"required" format:"uuid"`
}

func (r UserGroupWorkspaceUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type UserGroupWorkspaceListParams struct {
	// Where to resume, taken from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Grants per page
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [UserGroupWorkspaceListParams]'s query parameters as
// `url.Values`.
func (r UserGroupWorkspaceListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
