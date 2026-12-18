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

// CustomAppService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewCustomAppService] method instead.
type CustomAppService struct {
	Options []option.RequestOption
}

// NewCustomAppService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewCustomAppService(opts ...option.RequestOption) (r *CustomAppService) {
	r = &CustomAppService{}
	r.Options = opts
	return
}

// Creates a custom app from an uploaded file bundle. The entrypoint must be one of
// the uploaded files. A name already used by another app in the workspace is
// refused with 409. On a plan limited to one app, a second app is refused with 403
// and code custom_app_limit_reached.
func (r *CustomAppService) New(ctx context.Context, body CustomAppNewParams, opts ...option.RequestOption) (res *CustomApp, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v2/custom-apps"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Returns a custom app without its files. Pass include_files=true to also return
// them; a bundle can be up to 5 MiB.
func (r *CustomAppService) Get(ctx context.Context, customAppID string, query CustomAppGetParams, opts ...option.RequestOption) (res *CustomApp, err error) {
	opts = slices.Concat(r.Options, opts)
	if customAppID == "" {
		err = errors.New("missing required custom_app_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("custom_app_id", customAppID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/custom-apps/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Renames an app, changes its entrypoint, or publishes a new bundle. Sending files
// replaces the whole bundle: the new version goes live for every viewer at once,
// and the previous version is not kept. A request without files, such as a rename,
// does not publish. Files, when sent, must include the entrypoint. Without files,
// a changed entrypoint must name a file in the current bundle. A new name already
// used by another app in the same workspace, or by another organization-scoped app
// for an app shared with the organization, is refused with 409, as is an update
// that races another update of the same app. On a plan limited to one app,
// publishing files to an app that has never been deployed is refused with 403 and
// code custom_app_limit_reached when the organization already has a deployed app.
func (r *CustomAppService) Update(ctx context.Context, customAppID string, body CustomAppUpdateParams, opts ...option.RequestOption) (res *CustomApp, err error) {
	opts = slices.Concat(r.Options, opts)
	if customAppID == "" {
		err = errors.New("missing required custom_app_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("custom_app_id", customAppID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/custom-apps/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Lists the workspace's own custom apps and the apps shared with its whole
// organization, newest first. Items never include files; get an app with
// include_files=true to read them.
func (r *CustomAppService) List(ctx context.Context, query CustomAppListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[CustomApp], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v2/custom-apps"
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

// Lists the workspace's own custom apps and the apps shared with its whole
// organization, newest first. Items never include files; get an app with
// include_files=true to read them.
func (r *CustomAppService) ListAutoPaging(ctx context.Context, query CustomAppListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[CustomApp] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, query, opts...))
}

// Deletes a custom app and its files, and removes it from any annotation queue
// that uses it. Deleting is idempotent: an app that is already deleted, or doesn't
// exist in this workspace, also returns 204.
func (r *CustomAppService) Delete(ctx context.Context, customAppID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if customAppID == "" {
		err = errors.New("missing required custom_app_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("custom_app_id", customAppID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v2/custom-apps/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

type CustomApp struct {
	ID string `json:"id" api:"required" format:"uuid"`
	// Where the app is shown: none for a standalone app, annotation_queue or thread
	// for an app shown alongside an annotation queue or a thread.
	ContextType CustomAppContextType `json:"context_type" api:"required"`
	CreatedAt   time.Time            `json:"created_at" api:"required" format:"date-time"`
	// The bundle's version, incremented each time new files are published.
	CurrentVersion int64 `json:"current_version" api:"required"`
	// The path of the bundle file that renders the app.
	Entrypoint string `json:"entrypoint" api:"required"`
	// Whether the app has been deployed. Lists hide undeployed apps unless
	// include_undeployed is set.
	IsDeployed bool   `json:"is_deployed" api:"required"`
	Name       string `json:"name" api:"required"`
	// Who can see the app: workspace for the workspace that owns it, organization for
	// every workspace in the organization.
	Scope CustomAppScope `json:"scope" api:"required"`
	// The workspace that owns the app; null for an app shared with the whole
	// organization.
	TenantID  string    `json:"tenant_id" api:"required,nullable" format:"uuid"`
	UpdatedAt time.Time `json:"updated_at" api:"required" format:"date-time"`
	// Views of the app over the last 7 days. Only list responses count views; other
	// responses return 0.
	Views7d int64 `json:"views_7d" api:"required"`
	// The name of the user who created the app.
	CreatedBy string `json:"created_by"`
	// The app's bundle: file contents keyed by relative path. Only create, get and
	// update return it, and the v2 get returns it only when include_files is true.
	Files map[string]string `json:"files"`
	// The name of the user who last updated the app.
	UpdatedBy string        `json:"updated_by"`
	JSON      customAppJSON `json:"-"`
}

// customAppJSON contains the JSON metadata for the struct [CustomApp]
type customAppJSON struct {
	ID             apijson.Field
	ContextType    apijson.Field
	CreatedAt      apijson.Field
	CurrentVersion apijson.Field
	Entrypoint     apijson.Field
	IsDeployed     apijson.Field
	Name           apijson.Field
	Scope          apijson.Field
	TenantID       apijson.Field
	UpdatedAt      apijson.Field
	Views7d        apijson.Field
	CreatedBy      apijson.Field
	Files          apijson.Field
	UpdatedBy      apijson.Field
	raw            string
	ExtraFields    map[string]apijson.Field
}

func (r *CustomApp) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customAppJSON) RawJSON() string {
	return r.raw
}

// Where the app is shown: none for a standalone app, annotation_queue or thread
// for an app shown alongside an annotation queue or a thread.
type CustomAppContextType string

const (
	CustomAppContextTypeNone            CustomAppContextType = "none"
	CustomAppContextTypeAnnotationQueue CustomAppContextType = "annotation_queue"
	CustomAppContextTypeThread          CustomAppContextType = "thread"
)

func (r CustomAppContextType) IsKnown() bool {
	switch r {
	case CustomAppContextTypeNone, CustomAppContextTypeAnnotationQueue, CustomAppContextTypeThread:
		return true
	}
	return false
}

// Who can see the app: workspace for the workspace that owns it, organization for
// every workspace in the organization.
type CustomAppScope string

const (
	CustomAppScopeWorkspace    CustomAppScope = "workspace"
	CustomAppScopeOrganization CustomAppScope = "organization"
)

func (r CustomAppScope) IsKnown() bool {
	switch r {
	case CustomAppScopeWorkspace, CustomAppScopeOrganization:
		return true
	}
	return false
}

type CustomAppNewParams struct {
	// The path of the bundle file that renders the app. Must be one of files.
	Entrypoint param.Field[string] `json:"entrypoint" api:"required"`
	// The app's bundle: file contents keyed by relative path, at most 5 MiB in total.
	Files param.Field[map[string]string] `json:"files" api:"required"`
	Name  param.Field[string]            `json:"name" api:"required"`
	// Where the app is shown. Defaults to none.
	ContextType param.Field[CustomAppNewParamsContextType] `json:"context_type"`
	// The app's source code, as a base64-encoded gzip tarball of at most 50 MiB. It is
	// stored with the app; files is what runs.
	SourceArchive param.Field[string] `json:"source_archive"`
}

func (r CustomAppNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Where the app is shown. Defaults to none.
type CustomAppNewParamsContextType string

const (
	CustomAppNewParamsContextTypeNone            CustomAppNewParamsContextType = "none"
	CustomAppNewParamsContextTypeAnnotationQueue CustomAppNewParamsContextType = "annotation_queue"
	CustomAppNewParamsContextTypeThread          CustomAppNewParamsContextType = "thread"
)

func (r CustomAppNewParamsContextType) IsKnown() bool {
	switch r {
	case CustomAppNewParamsContextTypeNone, CustomAppNewParamsContextTypeAnnotationQueue, CustomAppNewParamsContextTypeThread:
		return true
	}
	return false
}

type CustomAppGetParams struct {
	// Include the app's files
	IncludeFiles param.Field[bool] `query:"include_files"`
}

// URLQuery serializes [CustomAppGetParams]'s query parameters as `url.Values`.
func (r CustomAppGetParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type CustomAppUpdateParams struct {
	// A new entrypoint. When files is sent, it must be one of them; otherwise it must
	// name a file in the current bundle.
	Entrypoint param.Field[string] `json:"entrypoint"`
	// A new bundle, replacing the whole current one: file contents keyed by relative
	// path. Publishes a new version to every viewer.
	Files param.Field[map[string]string] `json:"files"`
	// A new name for the app.
	Name param.Field[string] `json:"name"`
	// New source code for the app, replacing the stored source: a base64-encoded gzip
	// tarball of at most 50 MiB.
	SourceArchive param.Field[string] `json:"source_archive"`
}

func (r CustomAppUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type CustomAppListParams struct {
	// Only apps shown in this context
	ContextType param.Field[CustomAppListParamsContextType] `query:"context_type"`
	// The next_cursor of the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Include apps that have never been deployed
	IncludeUndeployed param.Field[bool] `query:"include_undeployed"`
	// Number of apps per page
	PageSize param.Field[int64] `query:"page_size"`
	// Only apps tagged with every one of these tag value IDs in this workspace
	TagValueID param.Field[[]string] `query:"tag_value_id"`
}

// URLQuery serializes [CustomAppListParams]'s query parameters as `url.Values`.
func (r CustomAppListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Only apps shown in this context
type CustomAppListParamsContextType string

const (
	CustomAppListParamsContextTypeNone            CustomAppListParamsContextType = "none"
	CustomAppListParamsContextTypeAnnotationQueue CustomAppListParamsContextType = "annotation_queue"
	CustomAppListParamsContextTypeThread          CustomAppListParamsContextType = "thread"
)

func (r CustomAppListParamsContextType) IsKnown() bool {
	switch r {
	case CustomAppListParamsContextTypeNone, CustomAppListParamsContextTypeAnnotationQueue, CustomAppListParamsContextTypeThread:
		return true
	}
	return false
}
