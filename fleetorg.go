// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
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

// FleetOrgService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewFleetOrgService] method instead.
type FleetOrgService struct {
	Options []option.RequestOption
	Tenants *FleetOrgTenantService
}

// NewFleetOrgService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewFleetOrgService(opts ...option.RequestOption) (r *FleetOrgService) {
	r = &FleetOrgService{}
	r.Options = opts
	r.Tenants = NewFleetOrgTenantService(opts...)
	return
}

// Returns the organizations the authenticated caller belongs to. This endpoint
// does not require X-Tenant-Id and is the entry point for Fleet bootstrap: take an
// organization's `id` and list its workspaces via GET
// /v1/fleet/orgs/{org_id}/tenants, then call workspace-scoped endpoints with that
// tenant's id in X-Tenant-Id.
func (r *FleetOrgService) List(ctx context.Context, query FleetOrgListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[FleetOrgListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "v1/fleet/orgs"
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

// Returns the organizations the authenticated caller belongs to. This endpoint
// does not require X-Tenant-Id and is the entry point for Fleet bootstrap: take an
// organization's `id` and list its workspaces via GET
// /v1/fleet/orgs/{org_id}/tenants, then call workspace-scoped endpoints with that
// tenant's id in X-Tenant-Id.
func (r *FleetOrgService) ListAutoPaging(ctx context.Context, query FleetOrgListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[FleetOrgListResponse] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

type FleetOrgListResponse struct {
	ID          string                   `json:"id"`
	DisplayName string                   `json:"display_name"`
	IsPersonal  bool                     `json:"is_personal"`
	JSON        fleetOrgListResponseJSON `json:"-"`
}

// fleetOrgListResponseJSON contains the JSON metadata for the struct
// [FleetOrgListResponse]
type fleetOrgListResponseJSON struct {
	ID          apijson.Field
	DisplayName apijson.Field
	IsPersonal  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *FleetOrgListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r fleetOrgListResponseJSON) RawJSON() string {
	return r.raw
}

type FleetOrgListParams struct {
	// Opaque pagination cursor returned by a prior response
	Cursor param.Field[string] `query:"cursor"`
	// Items per page (default 20, max 20)
	PageSize param.Field[int64] `query:"page_size"`
}

// URLQuery serializes [FleetOrgListParams]'s query parameters as `url.Values`.
func (r FleetOrgListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
