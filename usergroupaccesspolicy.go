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

// UserGroupAccessPolicyService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewUserGroupAccessPolicyService] method instead.
type UserGroupAccessPolicyService struct {
	Options []option.RequestOption
}

// NewUserGroupAccessPolicyService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewUserGroupAccessPolicyService(opts ...option.RequestOption) (r *UserGroupAccessPolicyService) {
	r = &UserGroupAccessPolicyService{}
	r.Options = opts
	return
}

// Lists the access policies attached to a user group. A page carries next_cursor,
// which is the value to send back as cursor for the next page, and null once the
// last page has been read. A cursor this endpoint did not issue for this user
// group starts again at the first page. An organization scoped user group needs
// organization:user-groups:read. A workspace scoped user group needs
// workspaces:user-groups:read in its workspace.
func (r *UserGroupAccessPolicyService) List(ctx context.Context, userGroupID string, query UserGroupAccessPolicyListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[UserGroupAccessPolicy], err error) {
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
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/access-policies", pathParam0)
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

// Lists the access policies attached to a user group. A page carries next_cursor,
// which is the value to send back as cursor for the next page, and null once the
// last page has been read. A cursor this endpoint did not issue for this user
// group starts again at the first page. An organization scoped user group needs
// organization:user-groups:read. A workspace scoped user group needs
// workspaces:user-groups:read in its workspace.
func (r *UserGroupAccessPolicyService) ListAutoPaging(ctx context.Context, userGroupID string, query UserGroupAccessPolicyListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[UserGroupAccessPolicy] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, userGroupID, query, opts...))
}

// Detaches an access policy from a user group. A workspace scoped user group's
// policy is detached from its workspace. An organization-wide user group's policy
// is detached from the workspace_id given, or from every workspace the user group
// has access to when it is omitted. Returns 204 also when the policy was not
// attached. Needs the same permissions as attaching the policy.
func (r *UserGroupAccessPolicyService) Delete(ctx context.Context, userGroupID string, accessPolicyID string, body UserGroupAccessPolicyDeleteParams, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return err
	}
	if accessPolicyID == "" {
		err = errors.New("missing required access_policy_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return err
	}
	pathParam1, err := requestconfig.PathParam("access_policy_id", accessPolicyID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/access-policies/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, body, nil, opts...)
	return err
}

// Attaches an existing access policy in the organization to a user group. A
// workspace scoped user group's policy applies in its workspace. An
// organization-wide user group's policy applies in the workspace_id given, or in
// every workspace the user group has access to when it is omitted. Returns 201
// when the policy is attached, or 200 when it was already attached. A workspace
// scoped user group needs workspaces:user-groups:manage-policies in its workspace.
// An organization scoped user group needs
// organization:user-groups:manage-policies, and for a policy in one workspace the
// caller must also be a member of that workspace.
func (r *UserGroupAccessPolicyService) Attach(ctx context.Context, userGroupID string, body UserGroupAccessPolicyAttachParams, opts ...option.RequestOption) (res *UserGroupAccessPolicy, err error) {
	opts = slices.Concat(r.Options, opts)
	if userGroupID == "" {
		err = errors.New("missing required user_group_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("user_group_id", userGroupID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/orgs/current/user-groups/%s/access-policies", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

type UserGroupAccessPolicy struct {
	ID          string                      `json:"id" api:"required" format:"uuid"`
	AttachedAt  string                      `json:"attached_at" api:"required"`
	Description string                      `json:"description" api:"required"`
	Effect      UserGroupAccessPolicyEffect `json:"effect" api:"required"`
	Name        string                      `json:"name" api:"required"`
	// When the policy stops applying. Null means the policy never expires. A policy
	// past its end time stays attached and listed, but no longer grants or denies
	// access.
	ExpiresAt time.Time `json:"expires_at" api:"nullable" format:"date-time"`
	// WorkspaceID is the workspace the policy applies in. It is omitted when the
	// policy applies in every workspace an organization-wide user group has access to.
	WorkspaceID string                    `json:"workspace_id" format:"uuid"`
	JSON        userGroupAccessPolicyJSON `json:"-"`
}

// userGroupAccessPolicyJSON contains the JSON metadata for the struct
// [UserGroupAccessPolicy]
type userGroupAccessPolicyJSON struct {
	ID          apijson.Field
	AttachedAt  apijson.Field
	Description apijson.Field
	Effect      apijson.Field
	Name        apijson.Field
	ExpiresAt   apijson.Field
	WorkspaceID apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *UserGroupAccessPolicy) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r userGroupAccessPolicyJSON) RawJSON() string {
	return r.raw
}

type UserGroupAccessPolicyEffect string

const (
	UserGroupAccessPolicyEffectAllow UserGroupAccessPolicyEffect = "allow"
	UserGroupAccessPolicyEffectDeny  UserGroupAccessPolicyEffect = "deny"
)

func (r UserGroupAccessPolicyEffect) IsKnown() bool {
	switch r {
	case UserGroupAccessPolicyEffectAllow, UserGroupAccessPolicyEffectDeny:
		return true
	}
	return false
}

type UserGroupAccessPolicyListParams struct {
	// Where to resume, taken from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Access policies per page
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [UserGroupAccessPolicyListParams]'s query parameters as
// `url.Values`.
func (r UserGroupAccessPolicyListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type UserGroupAccessPolicyDeleteParams struct {
	// Workspace the policy was attached in
	WorkspaceID param.Field[string] `query:"workspace_id" format:"uuid"`
}

// URLQuery serializes [UserGroupAccessPolicyDeleteParams]'s query parameters as
// `url.Values`.
func (r UserGroupAccessPolicyDeleteParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type UserGroupAccessPolicyAttachParams struct {
	// AccessPolicyID is an existing access policy in this organization. Attaching one
	// that is already attached returns it with 200.
	AccessPolicyID param.Field[string] `json:"access_policy_id" api:"required" format:"uuid"`
	// WorkspaceID limits an organization-wide user group's policy to one workspace.
	// Omit it to apply the policy in every workspace the user group has access to. A
	// workspace user group's policy always applies in the user group's workspace, so
	// this must be omitted or match it.
	WorkspaceID param.Field[string] `json:"workspace_id" format:"uuid"`
}

func (r UserGroupAccessPolicyAttachParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
