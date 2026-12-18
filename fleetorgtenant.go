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

// FleetOrgTenantService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewFleetOrgTenantService] method instead.
type FleetOrgTenantService struct {
	Options []option.RequestOption
}

// NewFleetOrgTenantService generates a new service that applies the given options
// to each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewFleetOrgTenantService(opts ...option.RequestOption) (r *FleetOrgTenantService) {
	r = &FleetOrgTenantService{}
	r.Options = opts
	return
}

// Returns the LangSmith tenants/workspaces visible to the authenticated caller in
// the requested organization. This endpoint does not require X-Tenant-Id and is
// intended for Fleet bootstrap.
func (r *FleetOrgTenantService) List(ctx context.Context, orgID string, query FleetOrgTenantListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[FleetOrgTenantListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if orgID == "" {
		err = errors.New("missing required org_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("org_id", orgID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("v1/fleet/orgs/%s/tenants", pathParam0)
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

// Returns the LangSmith tenants/workspaces visible to the authenticated caller in
// the requested organization. This endpoint does not require X-Tenant-Id and is
// intended for Fleet bootstrap.
func (r *FleetOrgTenantService) ListAutoPaging(ctx context.Context, orgID string, query FleetOrgTenantListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[FleetOrgTenantListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, orgID, query, opts...))
}

type FleetOrgTenantListResponse struct {
	ID              string                         `json:"id"`
	CreatedAt       string                         `json:"created_at"`
	DataPlaneName   string                         `json:"data_plane_name" api:"nullable"`
	DataPlaneRegion string                         `json:"data_plane_region" api:"nullable"`
	DataPlaneURL    string                         `json:"data_plane_url"`
	IsPersonal      bool                           `json:"is_personal"`
	Name            string                         `json:"name"`
	OrganizationID  string                         `json:"organization_id"`
	Permissions     []string                       `json:"permissions"`
	TenantHandle    string                         `json:"tenant_handle"`
	JSON            fleetOrgTenantListResponseJSON `json:"-"`
}

// fleetOrgTenantListResponseJSON contains the JSON metadata for the struct
// [FleetOrgTenantListResponse]
type fleetOrgTenantListResponseJSON struct {
	ID              apijson.Field
	CreatedAt       apijson.Field
	DataPlaneName   apijson.Field
	DataPlaneRegion apijson.Field
	DataPlaneURL    apijson.Field
	IsPersonal      apijson.Field
	Name            apijson.Field
	OrganizationID  apijson.Field
	Permissions     apijson.Field
	TenantHandle    apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *FleetOrgTenantListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetOrgTenantListResponseJSON) RawJSON() string {
	return r.raw
}

type FleetOrgTenantListParams struct {
	// Opaque pagination cursor returned by a prior response
	Cursor param.Field[string] `query:"cursor"`
	// Items per page (default 20, max 20)
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [FleetOrgTenantListParams]'s query parameters as
// `url.Values`.
func (r FleetOrgTenantListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
