// File generated from our OpenAPI spec by Stainless. See CONTRIBUTING.md for details.

package langsmith

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/apijson"
	"github.com/langchain-ai/langsmith-go/internal/apiquery"
	"github.com/langchain-ai/langsmith-go/internal/param"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/langchain-ai/langsmith-go/packages/pagination"
	"github.com/langchain-ai/langsmith-go/shared"
	"github.com/tidwall/gjson"
)

// SessionService contains methods and other services that help with interacting
// with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSessionService] method instead.
type SessionService struct {
	Options  []option.RequestOption
	Views    *SessionViewService
	Users    *SessionUserService
	Insights *SessionInsightService
}

// NewSessionService generates a new service that applies the given options to each
// request. These options are applied after the parent client's options (if there
// is one), and before any request-specific options.
func NewSessionService(opts ...option.RequestOption) (r *SessionService) {
	r = &SessionService{}
	r.Options = opts
	r.Views = NewSessionViewService(opts...)
	r.Users = NewSessionUserService(opts...)
	r.Insights = NewSessionInsightService(opts...)
	return
}

// Create a new project.
//
// Deprecated: use POST /api/v2/sessions. The v1 endpoint is scheduled for removal
// on Jul 1, 2027.
//
// Deprecated: Deprecated: use NewV2 instead, which calls POST /api/v2/sessions.
// The v1 endpoint is scheduled for removal on Jul 1, 2027.
func (r *SessionService) New(ctx context.Context, params SessionNewParams, opts ...option.RequestOption) (res *TracerSessionWithoutVirtualFields, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/sessions"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// Get a specific project.
//
// Deprecated: use GET /api/v2/sessions/{session_id}. The v1 endpoint is scheduled
// for removal on Jul 1, 2027.
//
// Deprecated: Deprecated: use GetV2 instead, which calls GET
// /api/v2/sessions/{session_id}. The v1 endpoint is scheduled for removal on Jul
// 1, 2027.
func (r *SessionService) Get(ctx context.Context, sessionID string, params SessionGetParams, opts ...option.RequestOption) (res *TracerSession, err error) {
	if params.Accept.Present {
		opts = append(opts, option.WithHeader("accept", fmt.Sprintf("%v", params.Accept)))
	}
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, params, &res, opts...)
	return res, err
}

// Update a project.
//
// Deprecated: use PATCH /api/v2/sessions/{session_id}. The v1 endpoint is
// scheduled for removal on Jul 1, 2027.
//
// Deprecated: Deprecated: use UpdateV2 instead, which calls PATCH
// /api/v2/sessions/{session_id}. The v1 endpoint is scheduled for removal on Jul
// 1, 2027.
func (r *SessionService) Update(ctx context.Context, sessionID string, body SessionUpdateParams, opts ...option.RequestOption) (res *TracerSessionWithoutVirtualFields, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Delete a specific project.
//
// Returns 202 when deletion is accepted. Cleanup runs asynchronously. Location
// identifies the affected project, not a cleanup-status endpoint. For a caller
// with read access, GET at that URL returns 200 with the project while it is still
// available, or 404 after the project is removed. A 404 does not confirm that
// background trace cleanup has finished. Polling for cleanup completion is not
// supported.
//
// Deprecated: Deprecated: use DeleteV2 instead, which calls DELETE
// /api/v2/sessions/{session_id}. The v1 endpoint is scheduled for removal on Jul
// 1, 2027.
func (r *SessionService) Delete(ctx context.Context, sessionID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Create a session, or update an existing session with the same name when upsert
// is true. Returns the refreshed session representation without optional run
// statistics.
func (r *SessionService) NewV2(ctx context.Context, params SessionNewV2Params, opts ...option.RequestOption) (res *Session, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v2/sessions"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// GET with body payload — no resources created. Returns the prebuilt dashboard for
// the tracing project matching the query passed as the request payload.
func (r *SessionService) Dashboard(ctx context.Context, sessionID string, params SessionDashboardParams, opts ...option.RequestOption) (res *CustomChartsSection, err error) {
	if params.Accept.Present {
		opts = append(opts, option.WithHeader("accept", fmt.Sprintf("%v", params.Accept)))
	}
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/sessions/%s/dashboard", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// Deletes up to 100 tracing projects or experiments, each independently: a project
// that cannot be deleted is kept and reported as FAILED without stopping the
// others. Returns one status per distinct ID, in request order. A project that
// does not exist, including one already deleted, is reported as DELETED, so the
// request is safe to retry. Deleted projects are removed before the response;
// their runs, feedback and stored files are cleaned up in the background shortly
// after.
func (r *SessionService) DeleteMany(ctx context.Context, body SessionDeleteManyParams, opts ...option.RequestOption) (res *SessionDeleteManyResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v2/sessions"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, body, &res, opts...)
	return res, err
}

// Deletes a tracing project or experiment. The project is removed before the
// response; its runs, feedback and stored files are cleaned up in the background
// shortly after. Deleting a project that does not exist, including one already
// deleted, also returns 204, so the request is safe to retry.
func (r *SessionService) DeleteV2(ctx context.Context, sessionID string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v2/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// List all projects.
//
// Deprecated: use GET /api/v2/sessions, which pages with a cursor. The v1 endpoint
// is scheduled for removal on Jul 1, 2027.
//
// Deprecated: Deprecated: use ListV2 instead, which calls GET /api/v2/sessions and
// pages with a cursor. The v1 endpoint is scheduled for removal on Jul 1, 2027.
func (r *SessionService) ListV1(ctx context.Context, params SessionListV1Params, opts ...option.RequestOption) (res *pagination.OffsetPaginationTopLevelArray[TracerSession], err error) {
	var raw *http.Response
	if params.Accept.Present {
		opts = append(opts, option.WithHeader("accept", fmt.Sprintf("%v", params.Accept)))
	}
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/sessions"
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodGet, path, params, &res, opts...)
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

// List all projects.
//
// Deprecated: use GET /api/v2/sessions, which pages with a cursor. The v1 endpoint
// is scheduled for removal on Jul 1, 2027.
//
// Deprecated: Deprecated: use ListV2 instead, which calls GET /api/v2/sessions and
// pages with a cursor. The v1 endpoint is scheduled for removal on Jul 1, 2027.
func (r *SessionService) ListV1AutoPaging(ctx context.Context, params SessionListV1Params, opts ...option.RequestOption) *pagination.OffsetPaginationTopLevelArrayAutoPager[TracerSession] {
	return pagination.NewOffsetPaginationTopLevelArrayAutoPager(r.ListV1(ctx, params, opts...))
}

// Returns a page of the workspace's tracing projects and experiments. Pass the
// response's next_cursor as cursor to fetch the next page; next_cursor is null on
// the last page. A cursor is valid only with the same query parameters as the
// request that returned it.
func (r *SessionService) ListV2(ctx context.Context, query SessionListV2Params, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[Session], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v2/sessions"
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

// Returns a page of the workspace's tracing projects and experiments. Pass the
// response's next_cursor as cursor to fetch the next page; next_cursor is null on
// the last page. A cursor is valid only with the same query parameters as the
// request that returned it.
func (r *SessionService) ListV2AutoPaging(ctx context.Context, query SessionListV2Params, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[Session] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.ListV2(ctx, query, opts...))
}

// Returns the tracing project (session) an address names. An address is an AGENT
// (`id` and `environment`), an EXPERIMENT (`id`), or an EVALUATOR (no `id`:
// evaluator traces share one project per workspace). Send `kind` and `environment`
// in upper case, as listed; they are matched case-insensitively, while the Agent
// `id` is case-sensitive. An address that does not exist, or whose project you
// cannot read, is a 404. Pass the returned `session_id` to any endpoint that takes
// a project (session) ID. This is not supported on a BYOC data plane yet, and is a
// 501 there. Self-hosted deployments need LangSmith v0.18 or later.
func (r *SessionService) Resolve(ctx context.Context, query SessionResolveParams, opts ...option.RequestOption) (res *SessionResolveResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/sessions/resolutions"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Returns one tracing project or experiment by ID. Pass include_stats=true to
// include run statistics.
func (r *SessionService) GetV2(ctx context.Context, sessionID string, query SessionGetV2Params, opts ...option.RequestOption) (res *Session, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Updates the supplied fields of a tracing project or experiment and returns the
// refreshed project without optional run statistics. Omitted fields remain
// unchanged. Null clears description, default_dataset_id, end_time, or extra.
// Extra merges top-level keys; null values remove keys.
func (r *SessionService) UpdateV2(ctx context.Context, sessionID string, body SessionUpdateV2Params, opts ...option.RequestOption) (res *Session, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v2/sessions/%s", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// List all projects.
//
// Deprecated: use GET /api/v2/sessions, which pages with a cursor. The v1 endpoint
// is scheduled for removal on Jul 1, 2027.
func (r *SessionService) List(ctx context.Context, params SessionListParams, opts ...option.RequestOption) (res *pagination.OffsetPaginationTopLevelArray[TracerSession], err error) {
	var raw *http.Response
	if params.Accept.Present {
		opts = append(opts, option.WithHeader("accept", fmt.Sprintf("%v", params.Accept)))
	}
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/sessions"
	cfg, err := requestconfig.NewRequestConfig(ctx, http.MethodGet, path, params, &res, opts...)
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

// List all projects.
//
// Deprecated: use GET /api/v2/sessions, which pages with a cursor. The v1 endpoint
// is scheduled for removal on Jul 1, 2027.
func (r *SessionService) ListAutoPaging(ctx context.Context, params SessionListParams, opts ...option.RequestOption) *pagination.OffsetPaginationTopLevelArrayAutoPager[TracerSession] {
	return pagination.NewOffsetPaginationTopLevelArrayAutoPager(r.List(ctx, params, opts...))
}

type CustomChartsSection struct {
	ID     string                     `json:"id" api:"required" format:"uuid"`
	Charts []CustomChartsSectionChart `json:"charts" api:"required"`
	Title  string                     `json:"title" api:"required"`
	// Display name of the dashboard creator, when visible.
	CreatedBy   string                          `json:"created_by" api:"nullable"`
	Description string                          `json:"description" api:"nullable"`
	Index       int64                           `json:"index" api:"nullable"`
	Layout      CustomChartsSectionLayout       `json:"layout" api:"nullable"`
	SessionID   string                          `json:"session_id" api:"nullable" format:"uuid"`
	SubSections []CustomChartsSectionSubSection `json:"sub_sections" api:"nullable"`
	JSON        customChartsSectionJSON         `json:"-"`
}

// customChartsSectionJSON contains the JSON metadata for the struct
// [CustomChartsSection]
type customChartsSectionJSON struct {
	ID          apijson.Field
	Charts      apijson.Field
	Title       apijson.Field
	CreatedBy   apijson.Field
	Description apijson.Field
	Index       apijson.Field
	Layout      apijson.Field
	SessionID   apijson.Field
	SubSections apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSection) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChart struct {
	ID        string                             `json:"id" api:"required" format:"uuid"`
	ChartType CustomChartsSectionChartsChartType `json:"chart_type" api:"required"`
	Index     int64                              `json:"index" api:"required"`
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedCommonFilters].
	CommonFilters interface{} `json:"common_filters"`
	// This field can have the runtime type of
	// [[]CustomChartsSectionChartsSingleCustomChartResponseSerializedData].
	Data        interface{} `json:"data"`
	Description string      `json:"description" api:"nullable"`
	Markdown    string      `json:"markdown"`
	// This field can have the runtime type of [map[string]interface{}].
	Metadata interface{} `json:"metadata"`
	// This field can have the runtime type of
	// [[]CustomChartsSectionChartsSingleCustomChartResponseSerializedSeries].
	Series interface{}                  `json:"series"`
	Title  string                       `json:"title"`
	JSON   customChartsSectionChartJSON `json:"-"`
	union  CustomChartsSectionChartsUnion
}

// customChartsSectionChartJSON contains the JSON metadata for the struct
// [CustomChartsSectionChart]
type customChartsSectionChartJSON struct {
	ID            apijson.Field
	ChartType     apijson.Field
	Index         apijson.Field
	CommonFilters apijson.Field
	Data          apijson.Field
	Description   apijson.Field
	Markdown      apijson.Field
	Metadata      apijson.Field
	Series        apijson.Field
	Title         apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r customChartsSectionChartJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChart) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChart{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a [CustomChartsSectionChartsUnion] interface which you can cast
// to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerialized],
// [CustomChartsSectionChartsCustomTextBlock].
func (r CustomChartsSectionChart) AsUnion() CustomChartsSectionChartsUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerialized] or
// [CustomChartsSectionChartsCustomTextBlock].
type CustomChartsSectionChartsUnion interface {
	implementsCustomChartsSectionChart()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsUnion)(nil)).Elem(),
		"chart_type",
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "line",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "bar",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "table",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "kpi",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "top-k",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerialized{}),
			DiscriminatorValue: "pie",
		},
		apijson.UnionVariant{
			TypeFilter:         gjson.JSON,
			Type:               reflect.TypeOf(CustomChartsSectionChartsCustomTextBlock{}),
			DiscriminatorValue: "text",
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerialized struct {
	ID            string                                                                    `json:"id" api:"required" format:"uuid"`
	ChartType     CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType     `json:"chart_type" api:"required"`
	Data          []CustomChartsSectionChartsSingleCustomChartResponseSerializedData        `json:"data" api:"required"`
	Index         int64                                                                     `json:"index" api:"required"`
	Series        []CustomChartsSectionChartsSingleCustomChartResponseSerializedSeries      `json:"series" api:"required"`
	Title         string                                                                    `json:"title" api:"required"`
	CommonFilters CustomChartsSectionChartsSingleCustomChartResponseSerializedCommonFilters `json:"common_filters" api:"nullable"`
	Description   string                                                                    `json:"description" api:"nullable"`
	Metadata      map[string]interface{}                                                    `json:"metadata" api:"nullable"`
	JSON          customChartsSectionChartsSingleCustomChartResponseSerializedJSON          `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedJSON contains the
// JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerialized]
type customChartsSectionChartsSingleCustomChartResponseSerializedJSON struct {
	ID            apijson.Field
	ChartType     apijson.Field
	Data          apijson.Field
	Index         apijson.Field
	Series        apijson.Field
	Title         apijson.Field
	CommonFilters apijson.Field
	Description   apijson.Field
	Metadata      apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerialized) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerialized) implementsCustomChartsSectionChart() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeLine  CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "line"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeBar   CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "bar"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeTable CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "table"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeKpi   CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "kpi"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeTopK  CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "top-k"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypePie   CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType = "pie"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedChartType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeLine, CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeBar, CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeTable, CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeKpi, CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypeTopK, CustomChartsSectionChartsSingleCustomChartResponseSerializedChartTypePie:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedData struct {
	SeriesID  string                                                                     `json:"series_id" api:"required"`
	Timestamp time.Time                                                                  `json:"timestamp" api:"required" format:"date-time"`
	Value     CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion `json:"value" api:"required,nullable"`
	Group     string                                                                     `json:"group" api:"nullable"`
	JSON      customChartsSectionChartsSingleCustomChartResponseSerializedDataJSON       `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedDataJSON contains
// the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedData]
type customChartsSectionChartsSingleCustomChartResponseSerializedDataJSON struct {
	SeriesID    apijson.Field
	Timestamp   apijson.Field
	Value       apijson.Field
	Group       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedData) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedDataJSON) RawJSON() string {
	return r.raw
}

// Union satisfied by [shared.UnionFloat] or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueMap].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion interface {
	ImplementsCustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.Number,
			Type:       reflect.TypeOf(shared.UnionFloat(0)),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueMap{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueMap map[string]interface{}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueMap) ImplementsCustomChartsSectionChartsSingleCustomChartResponseSerializedDataValueUnion() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeries struct {
	ID               string                                                                             `json:"id" api:"required" format:"uuid"`
	Name             string                                                                             `json:"name" api:"required"`
	FeedbackKey      string                                                                             `json:"feedback_key" api:"nullable"`
	FilterDefinition CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition `json:"filter_definition" api:"nullable"`
	Filters          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilters          `json:"filters" api:"nullable"`
	// Include additional information about where the group_by param was set.
	GroupBy            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBy             `json:"group_by" api:"nullable"`
	GroupByDefinitions []CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition `json:"group_by_definitions" api:"nullable"`
	Metadata           map[string]interface{}                                                                `json:"metadata" api:"nullable"`
	// Metrics you can chart. Feedback metrics are not available for
	// organization-scoped charts.
	Metric           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric           `json:"metric" api:"nullable"`
	MetricDefinition CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition `json:"metric_definition" api:"nullable"`
	// LGP Metrics you can chart.
	ProjectMetric CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric `json:"project_metric" api:"nullable"`
	WorkspaceID   string                                                                          `json:"workspace_id" api:"nullable" format:"uuid"`
	JSON          customChartsSectionChartsSingleCustomChartResponseSerializedSeriesJSON          `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesJSON contains
// the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeries]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesJSON struct {
	ID                 apijson.Field
	Name               apijson.Field
	FeedbackKey        apijson.Field
	FilterDefinition   apijson.Field
	Filters            apijson.Field
	GroupBy            apijson.Field
	GroupByDefinitions apijson.Field
	Metadata           apijson.Field
	Metric             apijson.Field
	MetricDefinition   apijson.Field
	ProjectMetric      apijson.Field
	WorkspaceID        apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeries) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition struct {
	SourceType CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceType `json:"source_type" api:"required"`
	// This field can have the runtime type of [[]string].
	DatasetIDs interface{} `json:"dataset_ids"`
	// This field can have the runtime type of [[]string].
	ProjectIDs  interface{}                                                                            `json:"project_ids"`
	RunFilter   string                                                                                 `json:"run_filter" api:"nullable"`
	TraceFilter string                                                                                 `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                                                 `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionJSON `json:"-"`
	union       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionUnion
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionJSON struct {
	SourceType  apijson.Field
	DatasetIDs  apijson.Field
	ProjectIDs  apijson.Field
	RunFilter   apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset].
func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition) AsUnion() CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject]
// or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionUnion interface {
	implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject struct {
	ProjectIDs  []string                                                                                                                      `json:"project_ids" api:"required" format:"uuid"`
	SourceType  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType `json:"source_type" api:"required"`
	RunFilter   string                                                                                                                        `json:"run_filter" api:"nullable"`
	TraceFilter string                                                                                                                        `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                                                                                        `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON       `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON struct {
	ProjectIDs  apijson.Field
	SourceType  apijson.Field
	RunFilter   apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProject) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceTypeTracingProject CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType = "tracing_project"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceTypeTracingProject:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset struct {
	DatasetIDs []string                                                                                                               `json:"dataset_ids" api:"required" format:"uuid"`
	SourceType CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceType `json:"source_type" api:"required"`
	JSON       customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetJSON       `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetJSON struct {
	DatasetIDs  apijson.Field
	SourceType  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDataset) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceTypeDataset CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceType = "dataset"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionCustomChartFilterByDatasetSourceTypeDataset:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceTypeTracingProject CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceType = "tracing_project"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceTypeDataset        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceType = "dataset"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceTypeTracingProject, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilterDefinitionSourceTypeDataset:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilters struct {
	Filter      string                                                                        `json:"filter" api:"nullable"`
	Session     []string                                                                      `json:"session" api:"nullable" format:"uuid"`
	TraceFilter string                                                                        `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                                        `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFiltersJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFiltersJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilters]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFiltersJSON struct {
	Filter      apijson.Field
	Session     apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesFilters) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesFiltersJSON) RawJSON() string {
	return r.raw
}

// Include additional information about where the group_by param was set.
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBy struct {
	Attribute CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute `json:"attribute" api:"required"`
	MaxGroups int64                                                                              `json:"max_groups"`
	Path      string                                                                             `json:"path" api:"nullable"`
	SetBy     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBy     `json:"set_by" api:"nullable"`
	JSON      customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByJSON      `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBy]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByJSON struct {
	Attribute   apijson.Field
	MaxGroups   apijson.Field
	Path        apijson.Field
	SetBy       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBy) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeName     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute = "name"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeRunType  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute = "run_type"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeTag      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute = "tag"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeMetadata CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute = "metadata"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeName, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeRunType, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeTag, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByAttributeMetadata:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBy string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBySection CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBy = "section"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBySeries  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBy = "series"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBy) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBySection, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupBySetBySeries:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition struct {
	Attribute CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute `json:"attribute" api:"required"`
	Path      string                                                                                        `json:"path"`
	JSON      customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionJSON       `json:"-"`
	union     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsUnion
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionJSON struct {
	Attribute   apijson.Field
	Path        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex].
func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition) AsUnion() CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain]
// or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsUnion interface {
	implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain struct {
	Attribute CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute `json:"attribute" api:"required"`
	JSON      customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainJSON      `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainJSON struct {
	Attribute   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlain) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeName    CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "name"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeRunType CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "run_type"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeTag     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "tag"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeProject CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "project"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeStatus  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "status"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeName, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeRunType, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeTag, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeProject, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeStatus:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex struct {
	Attribute CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute `json:"attribute" api:"required"`
	Path      string                                                                                                                 `json:"path" api:"required"`
	JSON      customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexJSON      `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexJSON struct {
	Attribute   apijson.Field
	Path        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplex) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeMetadata      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute = "metadata"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeFeedbackLabel CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute = "feedback_label"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeMetadata, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeFeedbackLabel:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeName          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "name"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeRunType       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "run_type"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeTag           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "tag"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeProject       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "project"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeStatus        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "status"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeMetadata      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "metadata"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeFeedbackLabel CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute = "feedback_label"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeName, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeRunType, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeTag, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeProject, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeStatus, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeMetadata, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesGroupByDefinitionsAttributeFeedbackLabel:
		return true
	}
	return false
}

// Metrics you can chart. Feedback metrics are not available for
// organization-scoped charts.
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricRunCount            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "run_count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyP50          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "latency_p50"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyP99          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "latency_p99"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyAvg          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "latency_avg"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFirstTokenP50       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "first_token_p50"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFirstTokenP99       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "first_token_p99"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTotalTokens         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokens        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokens    CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricMedianTokens        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "median_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokensP50 CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "completion_tokens_p50"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokensP50     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "prompt_tokens_p50"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTokensP99           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "tokens_p99"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokensP99 CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "completion_tokens_p99"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokensP99     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "prompt_tokens_p99"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedback            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "feedback"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedbackScoreAvg    CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "feedback_score_avg"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedbackValues      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "feedback_values"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTotalCost           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptCost          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionCost      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricErrorRate           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "error_rate"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricStreamingRate       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "streaming_rate"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCostP50             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "cost_p50"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCostP99             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric = "cost_p99"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetric) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricRunCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyP50, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyP99, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricLatencyAvg, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFirstTokenP50, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFirstTokenP99, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricMedianTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokensP50, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokensP50, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTokensP99, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionTokensP99, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptTokensP99, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedback, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedbackScoreAvg, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricFeedbackValues, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricErrorRate, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricStreamingRate, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCostP50, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricCostP99:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition struct {
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator].
	Denominator interface{}                                                                              `json:"denominator"`
	Entity      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntity `json:"entity"`
	Field       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField  `json:"field"`
	Filter      string                                                                                   `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator].
	Numerator interface{} `json:"numerator"`
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParams].
	Params interface{}                                                                            `json:"params"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionJSON `json:"-"`
	union  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionUnion
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionJSON struct {
	Denominator apijson.Field
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Numerator   apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput].
func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition) AsUnion() CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile]
// or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionUnion interface {
	implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                                                 `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetric) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                                                     `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount struct {
	Filter string                                                                                                       `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCount) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                                                       `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                                           `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                                         `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                           `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                                               `json:"feedback_key" api:"required"`
	P           float64                                                                                                                              `json:"p" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                              `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParams struct {
	P    float64                                                                                                                 `json:"p" api:"required"`
	JSON customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput struct {
	Denominator CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator `json:"denominator" api:"required"`
	Numerator   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator   `json:"numerator" api:"required"`
	Type        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputType        `json:"type" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputJSON        `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputJSON struct {
	Denominator apijson.Field
	Numerator   apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutput) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinition() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator struct {
	Entity CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity `json:"entity"`
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField  `json:"field"`
	Filter string                                                                                                                          `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams].
	Params interface{}                                                                                                                   `json:"params"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON `json:"-"`
	union  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON struct {
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile].
func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator) AsUnion() CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile]
// or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion interface {
	implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                                                                                        `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                                                                                            `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount struct {
	Filter string                                                                                                                                              `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                                                                                              `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                                                                                  `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                                                                                `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                                                  `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                                                                                      `json:"feedback_key" api:"required"`
	P           float64                                                                                                                                                                     `json:"p" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                                     `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams struct {
	P    float64                                                                                                                                                        `json:"p" api:"required"`
	JSON customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "feedback_score"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_cost"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFeedbackScore, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeCount      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeSum        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMax        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMin        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeAvg        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "avg"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeAvg, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator struct {
	Entity CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity `json:"entity"`
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField  `json:"field"`
	Filter string                                                                                                                        `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams].
	Params interface{}                                                                                                                 `json:"params"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON `json:"-"`
	union  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON struct {
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile].
func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator) AsUnion() CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar],
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile]
// or
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile].
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion interface {
	implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile{}),
		},
	)
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                                                                                      `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                                                                                          `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount struct {
	Filter string                                                                                                                                            `json:"filter" api:"nullable"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountTypeCount CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                                                                                            `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                                                                                `json:"feedback_key" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                                                                              `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeSum CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMax CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMin CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeAvg CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                                                `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                                                                                    `json:"feedback_key" api:"required"`
	P           float64                                                                                                                                                                   `json:"p" api:"required"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile struct {
	Field  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                                   `json:"filter" api:"nullable"`
	JSON   customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile) implementsCustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams struct {
	P    float64                                                                                                                                                      `json:"p" api:"required"`
	JSON customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams]
type customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "feedback_score"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_cost"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFeedbackScore, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeCount      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeSum        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMax        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMin        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeAvg        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "avg"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "percentile"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeAvg, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputTypeRatio CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputType = "ratio"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionCustomChartMetricRatioOutputTypeRatio:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntity string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntityFeedback CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntity = "feedback"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldFeedbackScore                            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "feedback_score"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldLatencySeconds                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "latency_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldFirstTokenSeconds                        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "first_token_seconds"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldTotalTokens                              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "total_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokens                             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokens                         CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsCacheCreation          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.cache_creation"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsCacheRead              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.cache_read"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsAudio                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsImage                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsVideo                  CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsReasoning          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_token_details.reasoning"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsAudio              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_token_details.audio"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsImage              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_token_details.image"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsVideo              CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_token_details.video"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldTotalCost                                CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "total_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptCost                               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "prompt_cost"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionCost                           CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField = "completion_cost"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionField) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldFeedbackScore, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldLatencySeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldFirstTokenSeconds, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldTotalTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsCacheCreation, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsCacheRead, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsReasoning, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsAudio, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsImage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionTokenDetailsVideo, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldTotalCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldPromptCost, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeCount      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeSum        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "sum"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeMax        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "max"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeMin        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "min"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeAvg        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "avg"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypePercentile CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "percentile"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeRatio      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType = "ratio"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeSum, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeMax, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeMin, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeAvg, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypePercentile, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesMetricDefinitionTypeRatio:
		return true
	}
	return false
}

// LGP Metrics you can chart.
type CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric string

const (
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricMemoryUsage                    CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "memory_usage"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricCPUUsage                       CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "cpu_usage"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricDiskUsage                      CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "disk_usage"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRestartCount                   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "restart_count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricReplicaCount                   CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "replica_count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricWorkerCount                    CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "worker_count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricLgRunCount                     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "lg_run_count"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricResponsesPerSecond             CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "responses_per_second"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricErrorResponsesPerSecond        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "error_responses_per_second"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricP95Latency                     CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "p95_latency"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRunQueueWaitTime               CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "run_queue_wait_time"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricStartableRunsWaitMaxByPriority CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "startable_runs_wait_max_by_priority"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricStartableRunsByPriority        CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "startable_runs_by_priority"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRunningRunsByPriority          CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "running_runs_by_priority"
	CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricOutOfMemoryRestarts            CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric = "out_of_memory_restarts"
)

func (r CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetric) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricMemoryUsage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricCPUUsage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricDiskUsage, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRestartCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricReplicaCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricWorkerCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricLgRunCount, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricResponsesPerSecond, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricErrorResponsesPerSecond, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricP95Latency, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRunQueueWaitTime, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricStartableRunsWaitMaxByPriority, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricStartableRunsByPriority, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricRunningRunsByPriority, CustomChartsSectionChartsSingleCustomChartResponseSerializedSeriesProjectMetricOutOfMemoryRestarts:
		return true
	}
	return false
}

type CustomChartsSectionChartsSingleCustomChartResponseSerializedCommonFilters struct {
	Filter      string                                                                        `json:"filter" api:"nullable"`
	Session     []string                                                                      `json:"session" api:"nullable" format:"uuid"`
	TraceFilter string                                                                        `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                                        `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionChartsSingleCustomChartResponseSerializedCommonFiltersJSON `json:"-"`
}

// customChartsSectionChartsSingleCustomChartResponseSerializedCommonFiltersJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionChartsSingleCustomChartResponseSerializedCommonFilters]
type customChartsSectionChartsSingleCustomChartResponseSerializedCommonFiltersJSON struct {
	Filter      apijson.Field
	Session     apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsSingleCustomChartResponseSerializedCommonFilters) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsSingleCustomChartResponseSerializedCommonFiltersJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionChartsCustomTextBlock struct {
	ID        string                                            `json:"id" api:"required" format:"uuid"`
	ChartType CustomChartsSectionChartsCustomTextBlockChartType `json:"chart_type" api:"required"`
	Index     int64                                             `json:"index" api:"required"`
	Markdown  string                                            `json:"markdown" api:"required"`
	Metadata  map[string]interface{}                            `json:"metadata" api:"nullable"`
	JSON      customChartsSectionChartsCustomTextBlockJSON      `json:"-"`
}

// customChartsSectionChartsCustomTextBlockJSON contains the JSON metadata for the
// struct [CustomChartsSectionChartsCustomTextBlock]
type customChartsSectionChartsCustomTextBlockJSON struct {
	ID          apijson.Field
	ChartType   apijson.Field
	Index       apijson.Field
	Markdown    apijson.Field
	Metadata    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionChartsCustomTextBlock) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionChartsCustomTextBlockJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionChartsCustomTextBlock) implementsCustomChartsSectionChart() {}

type CustomChartsSectionChartsCustomTextBlockChartType string

const (
	CustomChartsSectionChartsCustomTextBlockChartTypeText CustomChartsSectionChartsCustomTextBlockChartType = "text"
)

func (r CustomChartsSectionChartsCustomTextBlockChartType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsCustomTextBlockChartTypeText:
		return true
	}
	return false
}

type CustomChartsSectionChartsChartType string

const (
	CustomChartsSectionChartsChartTypeLine  CustomChartsSectionChartsChartType = "line"
	CustomChartsSectionChartsChartTypeBar   CustomChartsSectionChartsChartType = "bar"
	CustomChartsSectionChartsChartTypeTable CustomChartsSectionChartsChartType = "table"
	CustomChartsSectionChartsChartTypeKpi   CustomChartsSectionChartsChartType = "kpi"
	CustomChartsSectionChartsChartTypeTopK  CustomChartsSectionChartsChartType = "top-k"
	CustomChartsSectionChartsChartTypePie   CustomChartsSectionChartsChartType = "pie"
	CustomChartsSectionChartsChartTypeText  CustomChartsSectionChartsChartType = "text"
)

func (r CustomChartsSectionChartsChartType) IsKnown() bool {
	switch r {
	case CustomChartsSectionChartsChartTypeLine, CustomChartsSectionChartsChartTypeBar, CustomChartsSectionChartsChartTypeTable, CustomChartsSectionChartsChartTypeKpi, CustomChartsSectionChartsChartTypeTopK, CustomChartsSectionChartsChartTypePie, CustomChartsSectionChartsChartTypeText:
		return true
	}
	return false
}

type CustomChartsSectionLayout struct {
	Breakpoints CustomChartsSectionLayoutBreakpoints `json:"breakpoints" api:"required"`
	Version     CustomChartsSectionLayoutVersion     `json:"version" api:"required"`
	JSON        customChartsSectionLayoutJSON        `json:"-"`
}

// customChartsSectionLayoutJSON contains the JSON metadata for the struct
// [CustomChartsSectionLayout]
type customChartsSectionLayoutJSON struct {
	Breakpoints apijson.Field
	Version     apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayout) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpoints struct {
	Md   CustomChartsSectionLayoutBreakpointsMd   `json:"md" api:"required"`
	Sm   CustomChartsSectionLayoutBreakpointsSm   `json:"sm" api:"required"`
	JSON customChartsSectionLayoutBreakpointsJSON `json:"-"`
}

// customChartsSectionLayoutBreakpointsJSON contains the JSON metadata for the
// struct [CustomChartsSectionLayoutBreakpoints]
type customChartsSectionLayoutBreakpointsJSON struct {
	Md          apijson.Field
	Sm          apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpoints) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsMd struct {
	Rows []CustomChartsSectionLayoutBreakpointsMdRow `json:"rows" api:"required"`
	JSON customChartsSectionLayoutBreakpointsMdJSON  `json:"-"`
}

// customChartsSectionLayoutBreakpointsMdJSON contains the JSON metadata for the
// struct [CustomChartsSectionLayoutBreakpointsMd]
type customChartsSectionLayoutBreakpointsMdJSON struct {
	Rows        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsMd) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsMdJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsMdRow struct {
	HeightUnits int64                                            `json:"height_units" api:"required"`
	Items       []CustomChartsSectionLayoutBreakpointsMdRowsItem `json:"items" api:"required"`
	JSON        customChartsSectionLayoutBreakpointsMdRowJSON    `json:"-"`
}

// customChartsSectionLayoutBreakpointsMdRowJSON contains the JSON metadata for the
// struct [CustomChartsSectionLayoutBreakpointsMdRow]
type customChartsSectionLayoutBreakpointsMdRowJSON struct {
	HeightUnits apijson.Field
	Items       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsMdRow) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsMdRowJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsMdRowsItem struct {
	ChartID    string                                             `json:"chart_id" api:"required" format:"uuid"`
	WidthUnits int64                                              `json:"width_units" api:"required"`
	JSON       customChartsSectionLayoutBreakpointsMdRowsItemJSON `json:"-"`
}

// customChartsSectionLayoutBreakpointsMdRowsItemJSON contains the JSON metadata
// for the struct [CustomChartsSectionLayoutBreakpointsMdRowsItem]
type customChartsSectionLayoutBreakpointsMdRowsItemJSON struct {
	ChartID     apijson.Field
	WidthUnits  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsMdRowsItem) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsMdRowsItemJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsSm struct {
	Rows []CustomChartsSectionLayoutBreakpointsSmRow `json:"rows" api:"required"`
	JSON customChartsSectionLayoutBreakpointsSmJSON  `json:"-"`
}

// customChartsSectionLayoutBreakpointsSmJSON contains the JSON metadata for the
// struct [CustomChartsSectionLayoutBreakpointsSm]
type customChartsSectionLayoutBreakpointsSmJSON struct {
	Rows        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsSm) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsSmJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsSmRow struct {
	HeightUnits int64                                            `json:"height_units" api:"required"`
	Items       []CustomChartsSectionLayoutBreakpointsSmRowsItem `json:"items" api:"required"`
	JSON        customChartsSectionLayoutBreakpointsSmRowJSON    `json:"-"`
}

// customChartsSectionLayoutBreakpointsSmRowJSON contains the JSON metadata for the
// struct [CustomChartsSectionLayoutBreakpointsSmRow]
type customChartsSectionLayoutBreakpointsSmRowJSON struct {
	HeightUnits apijson.Field
	Items       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsSmRow) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsSmRowJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutBreakpointsSmRowsItem struct {
	ChartID    string                                             `json:"chart_id" api:"required" format:"uuid"`
	WidthUnits int64                                              `json:"width_units" api:"required"`
	JSON       customChartsSectionLayoutBreakpointsSmRowsItemJSON `json:"-"`
}

// customChartsSectionLayoutBreakpointsSmRowsItemJSON contains the JSON metadata
// for the struct [CustomChartsSectionLayoutBreakpointsSmRowsItem]
type customChartsSectionLayoutBreakpointsSmRowsItemJSON struct {
	ChartID     apijson.Field
	WidthUnits  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionLayoutBreakpointsSmRowsItem) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionLayoutBreakpointsSmRowsItemJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionLayoutVersion int64

const (
	CustomChartsSectionLayoutVersion1 CustomChartsSectionLayoutVersion = 1
)

func (r CustomChartsSectionLayoutVersion) IsKnown() bool {
	switch r {
	case CustomChartsSectionLayoutVersion1:
		return true
	}
	return false
}

type CustomChartsSectionSubSection struct {
	ID          string                                `json:"id" api:"required" format:"uuid"`
	Charts      []CustomChartsSectionSubSectionsChart `json:"charts" api:"required"`
	Index       int64                                 `json:"index" api:"required"`
	Title       string                                `json:"title" api:"required"`
	Description string                                `json:"description" api:"nullable"`
	JSON        customChartsSectionSubSectionJSON     `json:"-"`
}

// customChartsSectionSubSectionJSON contains the JSON metadata for the struct
// [CustomChartsSectionSubSection]
type customChartsSectionSubSectionJSON struct {
	ID          apijson.Field
	Charts      apijson.Field
	Index       apijson.Field
	Title       apijson.Field
	Description apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSection) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChart struct {
	ID            string                                            `json:"id" api:"required" format:"uuid"`
	ChartType     CustomChartsSectionSubSectionsChartsChartType     `json:"chart_type" api:"required"`
	Data          []CustomChartsSectionSubSectionsChartsData        `json:"data" api:"required"`
	Index         int64                                             `json:"index" api:"required"`
	Series        []CustomChartsSectionSubSectionsChartsSeries      `json:"series" api:"required"`
	Title         string                                            `json:"title" api:"required"`
	CommonFilters CustomChartsSectionSubSectionsChartsCommonFilters `json:"common_filters" api:"nullable"`
	Description   string                                            `json:"description" api:"nullable"`
	Metadata      map[string]interface{}                            `json:"metadata" api:"nullable"`
	JSON          customChartsSectionSubSectionsChartJSON           `json:"-"`
}

// customChartsSectionSubSectionsChartJSON contains the JSON metadata for the
// struct [CustomChartsSectionSubSectionsChart]
type customChartsSectionSubSectionsChartJSON struct {
	ID            apijson.Field
	ChartType     apijson.Field
	Data          apijson.Field
	Index         apijson.Field
	Series        apijson.Field
	Title         apijson.Field
	CommonFilters apijson.Field
	Description   apijson.Field
	Metadata      apijson.Field
	raw           string
	ExtraFields   map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChart) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsChartType string

const (
	CustomChartsSectionSubSectionsChartsChartTypeLine  CustomChartsSectionSubSectionsChartsChartType = "line"
	CustomChartsSectionSubSectionsChartsChartTypeBar   CustomChartsSectionSubSectionsChartsChartType = "bar"
	CustomChartsSectionSubSectionsChartsChartTypeTable CustomChartsSectionSubSectionsChartsChartType = "table"
	CustomChartsSectionSubSectionsChartsChartTypeKpi   CustomChartsSectionSubSectionsChartsChartType = "kpi"
	CustomChartsSectionSubSectionsChartsChartTypeTopK  CustomChartsSectionSubSectionsChartsChartType = "top-k"
	CustomChartsSectionSubSectionsChartsChartTypePie   CustomChartsSectionSubSectionsChartsChartType = "pie"
)

func (r CustomChartsSectionSubSectionsChartsChartType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsChartTypeLine, CustomChartsSectionSubSectionsChartsChartTypeBar, CustomChartsSectionSubSectionsChartsChartTypeTable, CustomChartsSectionSubSectionsChartsChartTypeKpi, CustomChartsSectionSubSectionsChartsChartTypeTopK, CustomChartsSectionSubSectionsChartsChartTypePie:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsData struct {
	SeriesID  string                                             `json:"series_id" api:"required"`
	Timestamp time.Time                                          `json:"timestamp" api:"required" format:"date-time"`
	Value     CustomChartsSectionSubSectionsChartsDataValueUnion `json:"value" api:"required,nullable"`
	Group     string                                             `json:"group" api:"nullable"`
	JSON      customChartsSectionSubSectionsChartsDataJSON       `json:"-"`
}

// customChartsSectionSubSectionsChartsDataJSON contains the JSON metadata for the
// struct [CustomChartsSectionSubSectionsChartsData]
type customChartsSectionSubSectionsChartsDataJSON struct {
	SeriesID    apijson.Field
	Timestamp   apijson.Field
	Value       apijson.Field
	Group       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsData) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsDataJSON) RawJSON() string {
	return r.raw
}

// Union satisfied by [shared.UnionFloat] or
// [CustomChartsSectionSubSectionsChartsDataValueMap].
type CustomChartsSectionSubSectionsChartsDataValueUnion interface {
	ImplementsCustomChartsSectionSubSectionsChartsDataValueUnion()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsDataValueUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.Number,
			Type:       reflect.TypeOf(shared.UnionFloat(0)),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsDataValueMap{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsDataValueMap map[string]interface{}

func (r CustomChartsSectionSubSectionsChartsDataValueMap) ImplementsCustomChartsSectionSubSectionsChartsDataValueUnion() {
}

type CustomChartsSectionSubSectionsChartsSeries struct {
	ID               string                                                     `json:"id" api:"required" format:"uuid"`
	Name             string                                                     `json:"name" api:"required"`
	FeedbackKey      string                                                     `json:"feedback_key" api:"nullable"`
	FilterDefinition CustomChartsSectionSubSectionsChartsSeriesFilterDefinition `json:"filter_definition" api:"nullable"`
	Filters          CustomChartsSectionSubSectionsChartsSeriesFilters          `json:"filters" api:"nullable"`
	// Include additional information about where the group_by param was set.
	GroupBy            CustomChartsSectionSubSectionsChartsSeriesGroupBy             `json:"group_by" api:"nullable"`
	GroupByDefinitions []CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition `json:"group_by_definitions" api:"nullable"`
	Metadata           map[string]interface{}                                        `json:"metadata" api:"nullable"`
	// Metrics you can chart. Feedback metrics are not available for
	// organization-scoped charts.
	Metric           CustomChartsSectionSubSectionsChartsSeriesMetric           `json:"metric" api:"nullable"`
	MetricDefinition CustomChartsSectionSubSectionsChartsSeriesMetricDefinition `json:"metric_definition" api:"nullable"`
	// LGP Metrics you can chart.
	ProjectMetric CustomChartsSectionSubSectionsChartsSeriesProjectMetric `json:"project_metric" api:"nullable"`
	WorkspaceID   string                                                  `json:"workspace_id" api:"nullable" format:"uuid"`
	JSON          customChartsSectionSubSectionsChartsSeriesJSON          `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesJSON contains the JSON metadata for
// the struct [CustomChartsSectionSubSectionsChartsSeries]
type customChartsSectionSubSectionsChartsSeriesJSON struct {
	ID                 apijson.Field
	Name               apijson.Field
	FeedbackKey        apijson.Field
	FilterDefinition   apijson.Field
	Filters            apijson.Field
	GroupBy            apijson.Field
	GroupByDefinitions apijson.Field
	Metadata           apijson.Field
	Metric             apijson.Field
	MetricDefinition   apijson.Field
	ProjectMetric      apijson.Field
	WorkspaceID        apijson.Field
	raw                string
	ExtraFields        map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeries) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinition struct {
	SourceType CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceType `json:"source_type" api:"required"`
	// This field can have the runtime type of [[]string].
	DatasetIDs interface{} `json:"dataset_ids"`
	// This field can have the runtime type of [[]string].
	ProjectIDs  interface{}                                                    `json:"project_ids"`
	RunFilter   string                                                         `json:"run_filter" api:"nullable"`
	TraceFilter string                                                         `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                         `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionSubSectionsChartsSeriesFilterDefinitionJSON `json:"-"`
	union       CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionUnion
}

// customChartsSectionSubSectionsChartsSeriesFilterDefinitionJSON contains the JSON
// metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinition]
type customChartsSectionSubSectionsChartsSeriesFilterDefinitionJSON struct {
	SourceType  apijson.Field
	DatasetIDs  apijson.Field
	ProjectIDs  apijson.Field
	RunFilter   apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionSubSectionsChartsSeriesFilterDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionSubSectionsChartsSeriesFilterDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionSubSectionsChartsSeriesFilterDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionUnion] interface
// which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject],
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset].
func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinition) AsUnion() CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject]
// or
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset].
type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionUnion interface {
	implementsCustomChartsSectionSubSectionsChartsSeriesFilterDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject struct {
	ProjectIDs  []string                                                                                              `json:"project_ids" api:"required" format:"uuid"`
	SourceType  CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType `json:"source_type" api:"required"`
	RunFilter   string                                                                                                `json:"run_filter" api:"nullable"`
	TraceFilter string                                                                                                `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                                                                `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON       `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject]
type customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON struct {
	ProjectIDs  apijson.Field
	SourceType  apijson.Field
	RunFilter   apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProject) implementsCustomChartsSectionSubSectionsChartsSeriesFilterDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType string

const (
	CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceTypeTracingProject CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType = "tracing_project"
)

func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByTracingProjectSourceTypeTracingProject:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset struct {
	DatasetIDs []string                                                                                       `json:"dataset_ids" api:"required" format:"uuid"`
	SourceType CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceType `json:"source_type" api:"required"`
	JSON       customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetJSON       `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset]
type customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetJSON struct {
	DatasetIDs  apijson.Field
	SourceType  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDataset) implementsCustomChartsSectionSubSectionsChartsSeriesFilterDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceType string

const (
	CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceTypeDataset CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceType = "dataset"
)

func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionCustomChartFilterByDatasetSourceTypeDataset:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceType string

const (
	CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceTypeTracingProject CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceType = "tracing_project"
	CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceTypeDataset        CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceType = "dataset"
)

func (r CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceTypeTracingProject, CustomChartsSectionSubSectionsChartsSeriesFilterDefinitionSourceTypeDataset:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesFilters struct {
	Filter      string                                                `json:"filter" api:"nullable"`
	Session     []string                                              `json:"session" api:"nullable" format:"uuid"`
	TraceFilter string                                                `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionSubSectionsChartsSeriesFiltersJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesFiltersJSON contains the JSON metadata
// for the struct [CustomChartsSectionSubSectionsChartsSeriesFilters]
type customChartsSectionSubSectionsChartsSeriesFiltersJSON struct {
	Filter      apijson.Field
	Session     apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesFilters) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesFiltersJSON) RawJSON() string {
	return r.raw
}

// Include additional information about where the group_by param was set.
type CustomChartsSectionSubSectionsChartsSeriesGroupBy struct {
	Attribute CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute `json:"attribute" api:"required"`
	MaxGroups int64                                                      `json:"max_groups"`
	Path      string                                                     `json:"path" api:"nullable"`
	SetBy     CustomChartsSectionSubSectionsChartsSeriesGroupBySetBy     `json:"set_by" api:"nullable"`
	JSON      customChartsSectionSubSectionsChartsSeriesGroupByJSON      `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesGroupByJSON contains the JSON metadata
// for the struct [CustomChartsSectionSubSectionsChartsSeriesGroupBy]
type customChartsSectionSubSectionsChartsSeriesGroupByJSON struct {
	Attribute   apijson.Field
	MaxGroups   apijson.Field
	Path        apijson.Field
	SetBy       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesGroupBy) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesGroupByJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute string

const (
	CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeName     CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute = "name"
	CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeRunType  CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute = "run_type"
	CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeTag      CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute = "tag"
	CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeMetadata CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute = "metadata"
)

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeName, CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeRunType, CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeTag, CustomChartsSectionSubSectionsChartsSeriesGroupByAttributeMetadata:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesGroupBySetBy string

const (
	CustomChartsSectionSubSectionsChartsSeriesGroupBySetBySection CustomChartsSectionSubSectionsChartsSeriesGroupBySetBy = "section"
	CustomChartsSectionSubSectionsChartsSeriesGroupBySetBySeries  CustomChartsSectionSubSectionsChartsSeriesGroupBySetBy = "series"
)

func (r CustomChartsSectionSubSectionsChartsSeriesGroupBySetBy) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesGroupBySetBySection, CustomChartsSectionSubSectionsChartsSeriesGroupBySetBySeries:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition struct {
	Attribute CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute `json:"attribute" api:"required"`
	Path      string                                                                `json:"path"`
	JSON      customChartsSectionSubSectionsChartsSeriesGroupByDefinitionJSON       `json:"-"`
	union     CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsUnion
}

// customChartsSectionSubSectionsChartsSeriesGroupByDefinitionJSON contains the
// JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition]
type customChartsSectionSubSectionsChartsSeriesGroupByDefinitionJSON struct {
	Attribute   apijson.Field
	Path        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionSubSectionsChartsSeriesGroupByDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsUnion] interface
// which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain],
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex].
func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinition) AsUnion() CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain]
// or
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex].
type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsUnion interface {
	implementsCustomChartsSectionSubSectionsChartsSeriesGroupByDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain struct {
	Attribute CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute `json:"attribute" api:"required"`
	JSON      customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainJSON      `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain]
type customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainJSON struct {
	Attribute   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlain) implementsCustomChartsSectionSubSectionsChartsSeriesGroupByDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute string

const (
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeName    CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "name"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeRunType CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "run_type"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeTag     CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "tag"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeProject CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "project"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeStatus  CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute = "status"
)

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeName, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeRunType, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeTag, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeProject, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByPlainAttributeStatus:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex struct {
	Attribute CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute `json:"attribute" api:"required"`
	Path      string                                                                                         `json:"path" api:"required"`
	JSON      customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexJSON      `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex]
type customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexJSON struct {
	Attribute   apijson.Field
	Path        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplex) implementsCustomChartsSectionSubSectionsChartsSeriesGroupByDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute string

const (
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeMetadata      CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute = "metadata"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeFeedbackLabel CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute = "feedback_label"
)

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeMetadata, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsCustomChartGroupByComplexAttributeFeedbackLabel:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute string

const (
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeName          CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "name"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeRunType       CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "run_type"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeTag           CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "tag"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeProject       CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "project"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeStatus        CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "status"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeMetadata      CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "metadata"
	CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeFeedbackLabel CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute = "feedback_label"
)

func (r CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttribute) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeName, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeRunType, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeTag, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeProject, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeStatus, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeMetadata, CustomChartsSectionSubSectionsChartsSeriesGroupByDefinitionsAttributeFeedbackLabel:
		return true
	}
	return false
}

// Metrics you can chart. Feedback metrics are not available for
// organization-scoped charts.
type CustomChartsSectionSubSectionsChartsSeriesMetric string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricRunCount            CustomChartsSectionSubSectionsChartsSeriesMetric = "run_count"
	CustomChartsSectionSubSectionsChartsSeriesMetricLatencyP50          CustomChartsSectionSubSectionsChartsSeriesMetric = "latency_p50"
	CustomChartsSectionSubSectionsChartsSeriesMetricLatencyP99          CustomChartsSectionSubSectionsChartsSeriesMetric = "latency_p99"
	CustomChartsSectionSubSectionsChartsSeriesMetricLatencyAvg          CustomChartsSectionSubSectionsChartsSeriesMetric = "latency_avg"
	CustomChartsSectionSubSectionsChartsSeriesMetricFirstTokenP50       CustomChartsSectionSubSectionsChartsSeriesMetric = "first_token_p50"
	CustomChartsSectionSubSectionsChartsSeriesMetricFirstTokenP99       CustomChartsSectionSubSectionsChartsSeriesMetric = "first_token_p99"
	CustomChartsSectionSubSectionsChartsSeriesMetricTotalTokens         CustomChartsSectionSubSectionsChartsSeriesMetric = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokens        CustomChartsSectionSubSectionsChartsSeriesMetric = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokens    CustomChartsSectionSubSectionsChartsSeriesMetric = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricMedianTokens        CustomChartsSectionSubSectionsChartsSeriesMetric = "median_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokensP50 CustomChartsSectionSubSectionsChartsSeriesMetric = "completion_tokens_p50"
	CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokensP50     CustomChartsSectionSubSectionsChartsSeriesMetric = "prompt_tokens_p50"
	CustomChartsSectionSubSectionsChartsSeriesMetricTokensP99           CustomChartsSectionSubSectionsChartsSeriesMetric = "tokens_p99"
	CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokensP99 CustomChartsSectionSubSectionsChartsSeriesMetric = "completion_tokens_p99"
	CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokensP99     CustomChartsSectionSubSectionsChartsSeriesMetric = "prompt_tokens_p99"
	CustomChartsSectionSubSectionsChartsSeriesMetricFeedback            CustomChartsSectionSubSectionsChartsSeriesMetric = "feedback"
	CustomChartsSectionSubSectionsChartsSeriesMetricFeedbackScoreAvg    CustomChartsSectionSubSectionsChartsSeriesMetric = "feedback_score_avg"
	CustomChartsSectionSubSectionsChartsSeriesMetricFeedbackValues      CustomChartsSectionSubSectionsChartsSeriesMetric = "feedback_values"
	CustomChartsSectionSubSectionsChartsSeriesMetricTotalCost           CustomChartsSectionSubSectionsChartsSeriesMetric = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricPromptCost          CustomChartsSectionSubSectionsChartsSeriesMetric = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricCompletionCost      CustomChartsSectionSubSectionsChartsSeriesMetric = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricErrorRate           CustomChartsSectionSubSectionsChartsSeriesMetric = "error_rate"
	CustomChartsSectionSubSectionsChartsSeriesMetricStreamingRate       CustomChartsSectionSubSectionsChartsSeriesMetric = "streaming_rate"
	CustomChartsSectionSubSectionsChartsSeriesMetricCostP50             CustomChartsSectionSubSectionsChartsSeriesMetric = "cost_p50"
	CustomChartsSectionSubSectionsChartsSeriesMetricCostP99             CustomChartsSectionSubSectionsChartsSeriesMetric = "cost_p99"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetric) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricRunCount, CustomChartsSectionSubSectionsChartsSeriesMetricLatencyP50, CustomChartsSectionSubSectionsChartsSeriesMetricLatencyP99, CustomChartsSectionSubSectionsChartsSeriesMetricLatencyAvg, CustomChartsSectionSubSectionsChartsSeriesMetricFirstTokenP50, CustomChartsSectionSubSectionsChartsSeriesMetricFirstTokenP99, CustomChartsSectionSubSectionsChartsSeriesMetricTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricMedianTokens, CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokensP50, CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokensP50, CustomChartsSectionSubSectionsChartsSeriesMetricTokensP99, CustomChartsSectionSubSectionsChartsSeriesMetricCompletionTokensP99, CustomChartsSectionSubSectionsChartsSeriesMetricPromptTokensP99, CustomChartsSectionSubSectionsChartsSeriesMetricFeedback, CustomChartsSectionSubSectionsChartsSeriesMetricFeedbackScoreAvg, CustomChartsSectionSubSectionsChartsSeriesMetricFeedbackValues, CustomChartsSectionSubSectionsChartsSeriesMetricTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricErrorRate, CustomChartsSectionSubSectionsChartsSeriesMetricStreamingRate, CustomChartsSectionSubSectionsChartsSeriesMetricCostP50, CustomChartsSectionSubSectionsChartsSeriesMetricCostP99:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinition struct {
	// This field can have the runtime type of
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator].
	Denominator interface{}                                                      `json:"denominator"`
	Entity      CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntity `json:"entity"`
	Field       CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField  `json:"field"`
	Filter      string                                                           `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator].
	Numerator interface{} `json:"numerator"`
	// This field can have the runtime type of
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParams].
	Params interface{}                                                    `json:"params"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionJSON `json:"-"`
	union  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionUnion
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionJSON contains the JSON
// metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinition]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionJSON struct {
	Denominator apijson.Field
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Numerator   apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinition) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionSubSectionsChartsSeriesMetricDefinition{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionUnion] interface
// which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput].
func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinition) AsUnion() CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile]
// or
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput].
type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionUnion interface {
	implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                         `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetric) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                             `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount struct {
	Filter string                                                                               `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCount) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                               `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                   `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                 `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                   `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                       `json:"feedback_key" api:"required"`
	P           float64                                                                                                      `json:"p" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                      `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParams struct {
	P    float64                                                                                         `json:"p" api:"required"`
	JSON customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput struct {
	Denominator CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator `json:"denominator" api:"required"`
	Numerator   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator   `json:"numerator" api:"required"`
	Type        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputType        `json:"type" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputJSON        `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputJSON struct {
	Denominator apijson.Field
	Numerator   apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutput) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinition() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator struct {
	Entity CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity `json:"entity"`
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField  `json:"field"`
	Filter string                                                                                                  `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams].
	Params interface{}                                                                                           `json:"params"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON `json:"-"`
	union  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON struct {
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile].
func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator) AsUnion() CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile]
// or
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile].
type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion interface {
	implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                                                                `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetric) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                                                                    `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount struct {
	Filter string                                                                                                                      `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCount) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                                                                      `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                                                          `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                                                        `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                          `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                                                              `json:"feedback_key" api:"required"`
	P           float64                                                                                                                                             `json:"p" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                             `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams struct {
	P    float64                                                                                                                                `json:"p" api:"required"`
	JSON customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "feedback_score"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField = "completion_cost"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFeedbackScore, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeCount      CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "count"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeSum        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMax        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMin        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeAvg        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "avg"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeCount, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypeAvg, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputDenominatorTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator struct {
	Entity CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity `json:"entity"`
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField  `json:"field"`
	Filter string                                                                                                `json:"filter" api:"nullable"`
	// This field can have the runtime type of
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams],
	// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams].
	Params interface{}                                                                                         `json:"params"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON `json:"-"`
	union  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON struct {
	Entity      apijson.Field
	Field       apijson.Field
	Filter      apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorJSON) RawJSON() string {
	return r.raw
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator) UnmarshalJSON(data []byte) (err error) {
	*r = CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator{}
	err = apijson.UnmarshalRoot(data, &r.union)
	if err != nil {
		return err
	}
	return apijson.Port(r.union, &r)
}

// AsUnion returns a
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion]
// interface which you can cast to the specific types for more type safety.
//
// Possible runtime types of the union are
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile].
func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator) AsUnion() CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion {
	return r.union
}

// Union satisfied by
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar],
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile]
// or
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile].
type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion interface {
	implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator()
}

func init() {
	apijson.RegisterUnion(
		reflect.TypeOf((*CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorUnion)(nil)).Elem(),
		"",
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile{}),
		},
		apijson.UnionVariant{
			TypeFilter: gjson.JSON,
			Type:       reflect.TypeOf(CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile{}),
		},
	)
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric struct {
	Entity CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity `json:"entity" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams `json:"params" api:"required"`
	Filter string                                                                                                                              `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType   `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON struct {
	Entity      apijson.Field
	Params      apijson.Field
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetric) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams struct {
	FeedbackKey string                                                                                                                                  `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackCountMetricTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount struct {
	Filter string                                                                                                                    `json:"filter" api:"nullable"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType `json:"type"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON struct {
	Filter      apijson.Field
	Type        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCount) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountTypeCount CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType = "count"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricCountTypeCount:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType   `json:"type" api:"required"`
	Filter string                                                                                                                                    `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams struct {
	FeedbackKey string                                                                                                                                        `json:"feedback_key" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON struct {
	FeedbackKey apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField `json:"field" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType  `json:"type" api:"required"`
	Filter string                                                                                                                      `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON  `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON struct {
	Field       apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalar) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeSum CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMax CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMin CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeAvg CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType = "avg"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricScalarTypeAvg:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                                        `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams struct {
	FeedbackKey string                                                                                                                                            `json:"feedback_key" api:"required"`
	P           float64                                                                                                                                           `json:"p" api:"required"`
	JSON        customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON struct {
	FeedbackKey apijson.Field
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartFeedbackScoreMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile struct {
	Field  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField  `json:"field" api:"required"`
	Params CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams `json:"params" api:"required"`
	Type   CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType   `json:"type" api:"required"`
	Filter string                                                                                                                           `json:"filter" api:"nullable"`
	JSON   customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON   `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON struct {
	Field       apijson.Field
	Params      apijson.Field
	Type        apijson.Field
	Filter      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileJSON) RawJSON() string {
	return r.raw
}

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentile) implementsCustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumerator() {
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "completion_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField = "feedback_score"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldCompletionCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileFieldFeedbackScore:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams struct {
	P    float64                                                                                                                              `json:"p" api:"required"`
	JSON customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON
// contains the JSON metadata for the struct
// [CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams]
type customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON struct {
	P           apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParams) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileParamsJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorCustomChartMetricPercentileTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "feedback_score"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField = "completion_cost"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFeedbackScore, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeCount      CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "count"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeSum        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMax        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMin        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeAvg        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "avg"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType = "percentile"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeCount, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypeAvg, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputNumeratorTypePercentile:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputTypeRatio CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputType = "ratio"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionCustomChartMetricRatioOutputTypeRatio:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntity string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntityFeedback CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntity = "feedback"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntity) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionEntityFeedback:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldFeedbackScore                            CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "feedback_score"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldLatencySeconds                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "latency_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldFirstTokenSeconds                        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "first_token_seconds"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldTotalTokens                              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "total_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokens                             CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokens                         CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsCacheCreation          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.cache_creation"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsCacheRead              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.cache_read"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral1hInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.ephemeral_1h_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral5mInputTokens CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.ephemeral_5m_input_tokens"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsAudio                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsImage                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsVideo                  CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsReasoning          CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_token_details.reasoning"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsAudio              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_token_details.audio"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsImage              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_token_details.image"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsVideo              CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_token_details.video"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldTotalCost                                CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "total_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptCost                               CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "prompt_cost"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionCost                           CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField = "completion_cost"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionField) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldFeedbackScore, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldLatencySeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldFirstTokenSeconds, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldTotalTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsCacheCreation, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsCacheRead, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral1hInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsEphemeral5mInputTokens, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsReasoning, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsAudio, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsImage, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionTokenDetailsVideo, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldTotalCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldPromptCost, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionFieldCompletionCost:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType string

const (
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeCount      CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "count"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeSum        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "sum"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeMax        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "max"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeMin        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "min"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeAvg        CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "avg"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypePercentile CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "percentile"
	CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeRatio      CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType = "ratio"
)

func (r CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionType) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeCount, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeSum, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeMax, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeMin, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeAvg, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypePercentile, CustomChartsSectionSubSectionsChartsSeriesMetricDefinitionTypeRatio:
		return true
	}
	return false
}

// LGP Metrics you can chart.
type CustomChartsSectionSubSectionsChartsSeriesProjectMetric string

const (
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricMemoryUsage                    CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "memory_usage"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricCPUUsage                       CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "cpu_usage"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricDiskUsage                      CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "disk_usage"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricRestartCount                   CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "restart_count"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricReplicaCount                   CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "replica_count"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricWorkerCount                    CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "worker_count"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricLgRunCount                     CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "lg_run_count"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricResponsesPerSecond             CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "responses_per_second"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricErrorResponsesPerSecond        CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "error_responses_per_second"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricP95Latency                     CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "p95_latency"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricRunQueueWaitTime               CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "run_queue_wait_time"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricStartableRunsWaitMaxByPriority CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "startable_runs_wait_max_by_priority"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricStartableRunsByPriority        CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "startable_runs_by_priority"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricRunningRunsByPriority          CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "running_runs_by_priority"
	CustomChartsSectionSubSectionsChartsSeriesProjectMetricOutOfMemoryRestarts            CustomChartsSectionSubSectionsChartsSeriesProjectMetric = "out_of_memory_restarts"
)

func (r CustomChartsSectionSubSectionsChartsSeriesProjectMetric) IsKnown() bool {
	switch r {
	case CustomChartsSectionSubSectionsChartsSeriesProjectMetricMemoryUsage, CustomChartsSectionSubSectionsChartsSeriesProjectMetricCPUUsage, CustomChartsSectionSubSectionsChartsSeriesProjectMetricDiskUsage, CustomChartsSectionSubSectionsChartsSeriesProjectMetricRestartCount, CustomChartsSectionSubSectionsChartsSeriesProjectMetricReplicaCount, CustomChartsSectionSubSectionsChartsSeriesProjectMetricWorkerCount, CustomChartsSectionSubSectionsChartsSeriesProjectMetricLgRunCount, CustomChartsSectionSubSectionsChartsSeriesProjectMetricResponsesPerSecond, CustomChartsSectionSubSectionsChartsSeriesProjectMetricErrorResponsesPerSecond, CustomChartsSectionSubSectionsChartsSeriesProjectMetricP95Latency, CustomChartsSectionSubSectionsChartsSeriesProjectMetricRunQueueWaitTime, CustomChartsSectionSubSectionsChartsSeriesProjectMetricStartableRunsWaitMaxByPriority, CustomChartsSectionSubSectionsChartsSeriesProjectMetricStartableRunsByPriority, CustomChartsSectionSubSectionsChartsSeriesProjectMetricRunningRunsByPriority, CustomChartsSectionSubSectionsChartsSeriesProjectMetricOutOfMemoryRestarts:
		return true
	}
	return false
}

type CustomChartsSectionSubSectionsChartsCommonFilters struct {
	Filter      string                                                `json:"filter" api:"nullable"`
	Session     []string                                              `json:"session" api:"nullable" format:"uuid"`
	TraceFilter string                                                `json:"trace_filter" api:"nullable"`
	TreeFilter  string                                                `json:"tree_filter" api:"nullable"`
	JSON        customChartsSectionSubSectionsChartsCommonFiltersJSON `json:"-"`
}

// customChartsSectionSubSectionsChartsCommonFiltersJSON contains the JSON metadata
// for the struct [CustomChartsSectionSubSectionsChartsCommonFilters]
type customChartsSectionSubSectionsChartsCommonFiltersJSON struct {
	Filter      apijson.Field
	Session     apijson.Field
	TraceFilter apijson.Field
	TreeFilter  apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CustomChartsSectionSubSectionsChartsCommonFilters) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r customChartsSectionSubSectionsChartsCommonFiltersJSON) RawJSON() string {
	return r.raw
}

type CustomChartsSectionRequestParam struct {
	EndTime param.Field[time.Time] `json:"end_time" format:"date-time"`
	// Group by param for run stats.
	GroupBy   param.Field[RunStatsGroupByParam] `json:"group_by"`
	OmitData  param.Field[bool]                 `json:"omit_data"`
	StartTime param.Field[time.Time]            `json:"start_time" format:"date-time"`
	// Timedelta input.
	Stride   param.Field[TimedeltaInputParam] `json:"stride"`
	Timezone param.Field[string]              `json:"timezone"`
}

func (r CustomChartsSectionRequestParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Group by param for run stats.
type RunStatsGroupByParam struct {
	Attribute param.Field[RunStatsGroupByAttribute] `json:"attribute" api:"required"`
	MaxGroups param.Field[int64]                    `json:"max_groups"`
	Path      param.Field[string]                   `json:"path"`
}

func (r RunStatsGroupByParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type RunStatsGroupByAttribute string

const (
	RunStatsGroupByAttributeName     RunStatsGroupByAttribute = "name"
	RunStatsGroupByAttributeRunType  RunStatsGroupByAttribute = "run_type"
	RunStatsGroupByAttributeTag      RunStatsGroupByAttribute = "tag"
	RunStatsGroupByAttributeMetadata RunStatsGroupByAttribute = "metadata"
)

func (r RunStatsGroupByAttribute) IsKnown() bool {
	switch r {
	case RunStatsGroupByAttributeName, RunStatsGroupByAttributeRunType, RunStatsGroupByAttributeTag, RunStatsGroupByAttributeMetadata:
		return true
	}
	return false
}

// TracerSession schema.
type Session struct {
	ID        string    `json:"id" api:"required" format:"uuid"`
	Name      string    `json:"name" api:"required"`
	StartTime time.Time `json:"start_time" api:"required" format:"date-time"`
	TenantID  string    `json:"tenant_id" api:"required" format:"uuid"`
	// `PROJECT` for a tracing project, `AGENT` for an Agent's tracing project, or
	// `EXPERIMENT` for an evaluation run against a dataset.
	Type               SessionType               `json:"type" api:"required"`
	CompletionCost     float64                   `json:"completion_cost" api:"nullable"`
	CompletionTokens   int64                     `json:"completion_tokens" api:"nullable"`
	DefaultDatasetID   string                    `json:"default_dataset_id" api:"nullable" format:"uuid"`
	Description        string                    `json:"description" api:"nullable"`
	EndTime            time.Time                 `json:"end_time" api:"nullable" format:"date-time"`
	ErrorRate          float64                   `json:"error_rate" api:"nullable"`
	ExperimentProgress SessionExperimentProgress `json:"experiment_progress" api:"nullable"`
	Extra              map[string]interface{}    `json:"extra" api:"nullable"`
	// Feedback on the session's runs, by feedback key.
	FeedbackStats        map[string]SessionFeedbackStat `json:"feedback_stats" api:"nullable"`
	FirstTokenP50        float64                        `json:"first_token_p50" api:"nullable"`
	FirstTokenP99        float64                        `json:"first_token_p99" api:"nullable"`
	LastRunStartTime     time.Time                      `json:"last_run_start_time" api:"nullable" format:"date-time"`
	LastRunStartTimeLive time.Time                      `json:"last_run_start_time_live" api:"nullable" format:"date-time"`
	LatencyP50           float64                        `json:"latency_p50" api:"nullable"`
	LatencyP99           float64                        `json:"latency_p99" api:"nullable"`
	// Retention in days for traces while trace_tier is longlived. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info), up to the
	// maximum of the deployment. The value is kept while trace_tier is shortlived.
	// Null means the project uses the workspace retention.
	LonglivedTtlDays   int64                    `json:"longlived_ttl_days" api:"nullable"`
	PromptCost         float64                  `json:"prompt_cost" api:"nullable"`
	PromptTokens       int64                    `json:"prompt_tokens" api:"nullable"`
	ReferenceDatasetID string                   `json:"reference_dataset_id" api:"nullable" format:"uuid"`
	RunCount           int64                    `json:"run_count" api:"nullable"`
	RunFacets          []map[string]interface{} `json:"run_facets" api:"nullable"`
	// Feedback on the session itself, by feedback key.
	SessionFeedbackStats map[string]SessionFeedbackStat `json:"session_feedback_stats" api:"nullable"`
	StreamingRate        float64                        `json:"streaming_rate" api:"nullable"`
	TestRunNumber        int64                          `json:"test_run_number" api:"nullable"`
	TotalCost            float64                        `json:"total_cost" api:"nullable"`
	TotalTokens          int64                          `json:"total_tokens" api:"nullable"`
	TraceTier            SessionTraceTier               `json:"trace_tier" api:"nullable"`
	JSON                 sessionJSON                    `json:"-"`
}

// sessionJSON contains the JSON metadata for the struct [Session]
type sessionJSON struct {
	ID                   apijson.Field
	Name                 apijson.Field
	StartTime            apijson.Field
	TenantID             apijson.Field
	Type                 apijson.Field
	CompletionCost       apijson.Field
	CompletionTokens     apijson.Field
	DefaultDatasetID     apijson.Field
	Description          apijson.Field
	EndTime              apijson.Field
	ErrorRate            apijson.Field
	ExperimentProgress   apijson.Field
	Extra                apijson.Field
	FeedbackStats        apijson.Field
	FirstTokenP50        apijson.Field
	FirstTokenP99        apijson.Field
	LastRunStartTime     apijson.Field
	LastRunStartTimeLive apijson.Field
	LatencyP50           apijson.Field
	LatencyP99           apijson.Field
	LonglivedTtlDays     apijson.Field
	PromptCost           apijson.Field
	PromptTokens         apijson.Field
	ReferenceDatasetID   apijson.Field
	RunCount             apijson.Field
	RunFacets            apijson.Field
	SessionFeedbackStats apijson.Field
	StreamingRate        apijson.Field
	TestRunNumber        apijson.Field
	TotalCost            apijson.Field
	TotalTokens          apijson.Field
	TraceTier            apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *Session) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionJSON) RawJSON() string {
	return r.raw
}

// `PROJECT` for a tracing project, `AGENT` for an Agent's tracing project, or
// `EXPERIMENT` for an evaluation run against a dataset.
type SessionType string

const (
	SessionTypeProject    SessionType = "PROJECT"
	SessionTypeAgent      SessionType = "AGENT"
	SessionTypeExperiment SessionType = "EXPERIMENT"
)

func (r SessionType) IsKnown() bool {
	switch r {
	case SessionTypeProject, SessionTypeAgent, SessionTypeExperiment:
		return true
	}
	return false
}

type SessionExperimentProgress struct {
	EvaluatorProgress map[string]float64            `json:"evaluator_progress" api:"required"`
	ExpectedRunCount  int64                         `json:"expected_run_count" api:"required"`
	RunProgress       float64                       `json:"run_progress" api:"required"`
	JSON              sessionExperimentProgressJSON `json:"-"`
}

// sessionExperimentProgressJSON contains the JSON metadata for the struct
// [SessionExperimentProgress]
type sessionExperimentProgressJSON struct {
	EvaluatorProgress apijson.Field
	ExpectedRunCount  apijson.Field
	RunProgress       apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *SessionExperimentProgress) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionExperimentProgressJSON) RawJSON() string {
	return r.raw
}

type SessionTraceTier string

const (
	SessionTraceTierLongLived  SessionTraceTier = "LONG_LIVED"
	SessionTraceTierShortLived SessionTraceTier = "SHORT_LIVED"
)

func (r SessionTraceTier) IsKnown() bool {
	switch r {
	case SessionTraceTierLongLived, SessionTraceTierShortLived:
		return true
	}
	return false
}

// Aggregate feedback for one feedback key.
type SessionFeedbackStat struct {
	// Mean numeric score.
	Avg float64 `json:"avg" api:"required,nullable"`
	// Whether any feedback was left on a thread.
	ContainsThreadFeedback bool `json:"contains_thread_feedback" api:"required"`
	// Number of feedback entries recorded as errors.
	Errors int64 `json:"errors" api:"required"`
	// Highest numeric score.
	Max float64 `json:"max" api:"required,nullable"`
	// Median numeric score.
	Median float64 `json:"median" api:"required,nullable"`
	// Lowest numeric score.
	Min float64 `json:"min" api:"required,nullable"`
	// Number of feedback scores for this key.
	N int64 `json:"n" api:"required"`
	// Standard deviation of numeric scores.
	Stdev float64 `json:"stdev" api:"required,nullable"`
	// `PRIMARY` for recorded feedback, `COMPOSITE` for a score computed from other
	// feedback keys.
	Type SessionFeedbackStatType `json:"type" api:"required"`
	// Count of each categorical value.
	Values map[string]int64        `json:"values" api:"required"`
	JSON   sessionFeedbackStatJSON `json:"-"`
}

// sessionFeedbackStatJSON contains the JSON metadata for the struct
// [SessionFeedbackStat]
type sessionFeedbackStatJSON struct {
	Avg                    apijson.Field
	ContainsThreadFeedback apijson.Field
	Errors                 apijson.Field
	Max                    apijson.Field
	Median                 apijson.Field
	Min                    apijson.Field
	N                      apijson.Field
	Stdev                  apijson.Field
	Type                   apijson.Field
	Values                 apijson.Field
	raw                    string
	ExtraFields            map[string]apijson.Field
}

func (r *SessionFeedbackStat) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionFeedbackStatJSON) RawJSON() string {
	return r.raw
}

// `PRIMARY` for recorded feedback, `COMPOSITE` for a score computed from other
// feedback keys.
type SessionFeedbackStatType string

const (
	SessionFeedbackStatTypePrimary   SessionFeedbackStatType = "PRIMARY"
	SessionFeedbackStatTypeComposite SessionFeedbackStatType = "COMPOSITE"
)

func (r SessionFeedbackStatType) IsKnown() bool {
	switch r {
	case SessionFeedbackStatTypePrimary, SessionFeedbackStatTypeComposite:
		return true
	}
	return false
}

type SessionSortableColumns string

const (
	SessionSortableColumnsName             SessionSortableColumns = "name"
	SessionSortableColumnsStartTime        SessionSortableColumns = "start_time"
	SessionSortableColumnsLastRunStartTime SessionSortableColumns = "last_run_start_time"
	SessionSortableColumnsLatencyP50       SessionSortableColumns = "latency_p50"
	SessionSortableColumnsLatencyP99       SessionSortableColumns = "latency_p99"
	SessionSortableColumnsErrorRate        SessionSortableColumns = "error_rate"
	SessionSortableColumnsFeedback         SessionSortableColumns = "feedback"
)

func (r SessionSortableColumns) IsKnown() bool {
	switch r {
	case SessionSortableColumnsName, SessionSortableColumnsStartTime, SessionSortableColumnsLastRunStartTime, SessionSortableColumnsLatencyP50, SessionSortableColumnsLatencyP99, SessionSortableColumnsErrorRate, SessionSortableColumnsFeedback:
		return true
	}
	return false
}

// Timedelta input.
type TimedeltaInputParam struct {
	Days    param.Field[int64] `json:"days"`
	Hours   param.Field[int64] `json:"hours"`
	Minutes param.Field[int64] `json:"minutes"`
}

func (r TimedeltaInputParam) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// TracerSession schema.
type TracerSession struct {
	ID                   string                          `json:"id" api:"required" format:"uuid"`
	TenantID             string                          `json:"tenant_id" api:"required" format:"uuid"`
	CompletionCost       float64                         `json:"completion_cost" api:"nullable"`
	CompletionTokens     int64                           `json:"completion_tokens" api:"nullable"`
	DefaultDatasetID     string                          `json:"default_dataset_id" api:"nullable" format:"uuid"`
	Description          string                          `json:"description" api:"nullable"`
	EndTime              time.Time                       `json:"end_time" api:"nullable" format:"date-time"`
	ErrorRate            float64                         `json:"error_rate" api:"nullable"`
	ExperimentProgress   TracerSessionExperimentProgress `json:"experiment_progress" api:"nullable"`
	Extra                map[string]interface{}          `json:"extra" api:"nullable"`
	FeedbackStats        map[string]interface{}          `json:"feedback_stats" api:"nullable"`
	FirstTokenP50        float64                         `json:"first_token_p50" api:"nullable"`
	FirstTokenP99        float64                         `json:"first_token_p99" api:"nullable"`
	LastRunStartTime     time.Time                       `json:"last_run_start_time" api:"nullable" format:"date-time"`
	LastRunStartTimeLive time.Time                       `json:"last_run_start_time_live" api:"nullable" format:"date-time"`
	LatencyP50           float64                         `json:"latency_p50" api:"nullable"`
	LatencyP99           float64                         `json:"latency_p99" api:"nullable"`
	// Retention in days for traces while trace_tier is longlived. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info), up to the
	// maximum of the deployment. The value is kept while trace_tier is shortlived.
	// Null means the project uses the workspace retention.
	LonglivedTtlDays     int64                    `json:"longlived_ttl_days" api:"nullable"`
	Name                 string                   `json:"name"`
	PromptCost           float64                  `json:"prompt_cost" api:"nullable"`
	PromptTokens         int64                    `json:"prompt_tokens" api:"nullable"`
	ReferenceDatasetID   string                   `json:"reference_dataset_id" api:"nullable" format:"uuid"`
	RunCount             int64                    `json:"run_count" api:"nullable"`
	RunFacets            []map[string]interface{} `json:"run_facets" api:"nullable"`
	SessionFeedbackStats map[string]interface{}   `json:"session_feedback_stats" api:"nullable"`
	StartTime            time.Time                `json:"start_time" format:"date-time"`
	StreamingRate        float64                  `json:"streaming_rate" api:"nullable"`
	TestRunNumber        int64                    `json:"test_run_number" api:"nullable"`
	TotalCost            float64                  `json:"total_cost" api:"nullable"`
	TotalTokens          int64                    `json:"total_tokens" api:"nullable"`
	TraceTier            TracerSessionTraceTier   `json:"trace_tier" api:"nullable"`
	JSON                 tracerSessionJSON        `json:"-"`
}

// tracerSessionJSON contains the JSON metadata for the struct [TracerSession]
type tracerSessionJSON struct {
	ID                   apijson.Field
	TenantID             apijson.Field
	CompletionCost       apijson.Field
	CompletionTokens     apijson.Field
	DefaultDatasetID     apijson.Field
	Description          apijson.Field
	EndTime              apijson.Field
	ErrorRate            apijson.Field
	ExperimentProgress   apijson.Field
	Extra                apijson.Field
	FeedbackStats        apijson.Field
	FirstTokenP50        apijson.Field
	FirstTokenP99        apijson.Field
	LastRunStartTime     apijson.Field
	LastRunStartTimeLive apijson.Field
	LatencyP50           apijson.Field
	LatencyP99           apijson.Field
	LonglivedTtlDays     apijson.Field
	Name                 apijson.Field
	PromptCost           apijson.Field
	PromptTokens         apijson.Field
	ReferenceDatasetID   apijson.Field
	RunCount             apijson.Field
	RunFacets            apijson.Field
	SessionFeedbackStats apijson.Field
	StartTime            apijson.Field
	StreamingRate        apijson.Field
	TestRunNumber        apijson.Field
	TotalCost            apijson.Field
	TotalTokens          apijson.Field
	TraceTier            apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *TracerSession) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r tracerSessionJSON) RawJSON() string {
	return r.raw
}

type TracerSessionExperimentProgress struct {
	EvaluatorProgress map[string]float64                  `json:"evaluator_progress" api:"required"`
	ExpectedRunCount  int64                               `json:"expected_run_count" api:"required"`
	RunProgress       float64                             `json:"run_progress" api:"required"`
	JSON              tracerSessionExperimentProgressJSON `json:"-"`
}

// tracerSessionExperimentProgressJSON contains the JSON metadata for the struct
// [TracerSessionExperimentProgress]
type tracerSessionExperimentProgressJSON struct {
	EvaluatorProgress apijson.Field
	ExpectedRunCount  apijson.Field
	RunProgress       apijson.Field
	raw               string
	ExtraFields       map[string]apijson.Field
}

func (r *TracerSessionExperimentProgress) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r tracerSessionExperimentProgressJSON) RawJSON() string {
	return r.raw
}

type TracerSessionTraceTier string

const (
	TracerSessionTraceTierLonglived  TracerSessionTraceTier = "longlived"
	TracerSessionTraceTierShortlived TracerSessionTraceTier = "shortlived"
)

func (r TracerSessionTraceTier) IsKnown() bool {
	switch r {
	case TracerSessionTraceTierLonglived, TracerSessionTraceTierShortlived:
		return true
	}
	return false
}

// Legacy session response model. Use TracerSession for new integrations.
//
// Deprecated: deprecated
type TracerSessionWithoutVirtualFields struct {
	ID                   string                 `json:"id" api:"required" format:"uuid"`
	TenantID             string                 `json:"tenant_id" api:"required" format:"uuid"`
	DefaultDatasetID     string                 `json:"default_dataset_id" api:"nullable" format:"uuid"`
	Description          string                 `json:"description" api:"nullable"`
	EndTime              time.Time              `json:"end_time" api:"nullable" format:"date-time"`
	Extra                map[string]interface{} `json:"extra" api:"nullable"`
	LastRunStartTimeLive time.Time              `json:"last_run_start_time_live" api:"nullable" format:"date-time"`
	// Retention in days for traces while trace_tier is longlived. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info), up to the
	// maximum of the deployment. The value is kept while trace_tier is shortlived.
	// Null means the project uses the workspace retention.
	LonglivedTtlDays   int64                                      `json:"longlived_ttl_days" api:"nullable"`
	Name               string                                     `json:"name"`
	ReferenceDatasetID string                                     `json:"reference_dataset_id" api:"nullable" format:"uuid"`
	StartTime          time.Time                                  `json:"start_time" format:"date-time"`
	TraceTier          TracerSessionWithoutVirtualFieldsTraceTier `json:"trace_tier" api:"nullable"`
	JSON               tracerSessionWithoutVirtualFieldsJSON      `json:"-"`
}

// tracerSessionWithoutVirtualFieldsJSON contains the JSON metadata for the struct
// [TracerSessionWithoutVirtualFields]
type tracerSessionWithoutVirtualFieldsJSON struct {
	ID                   apijson.Field
	TenantID             apijson.Field
	DefaultDatasetID     apijson.Field
	Description          apijson.Field
	EndTime              apijson.Field
	Extra                apijson.Field
	LastRunStartTimeLive apijson.Field
	LonglivedTtlDays     apijson.Field
	Name                 apijson.Field
	ReferenceDatasetID   apijson.Field
	StartTime            apijson.Field
	TraceTier            apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *TracerSessionWithoutVirtualFields) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r tracerSessionWithoutVirtualFieldsJSON) RawJSON() string {
	return r.raw
}

type TracerSessionWithoutVirtualFieldsTraceTier string

const (
	TracerSessionWithoutVirtualFieldsTraceTierLonglived  TracerSessionWithoutVirtualFieldsTraceTier = "longlived"
	TracerSessionWithoutVirtualFieldsTraceTierShortlived TracerSessionWithoutVirtualFieldsTraceTier = "shortlived"
)

func (r TracerSessionWithoutVirtualFieldsTraceTier) IsKnown() bool {
	switch r {
	case TracerSessionWithoutVirtualFieldsTraceTierLonglived, TracerSessionWithoutVirtualFieldsTraceTierShortlived:
		return true
	}
	return false
}

type SessionDeleteManyResponse struct {
	Statuses []SessionDeleteManyResponseStatus `json:"statuses" api:"required"`
	JSON     sessionDeleteManyResponseJSON     `json:"-"`
}

// sessionDeleteManyResponseJSON contains the JSON metadata for the struct
// [SessionDeleteManyResponse]
type sessionDeleteManyResponseJSON struct {
	Statuses    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *SessionDeleteManyResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionDeleteManyResponseJSON) RawJSON() string {
	return r.raw
}

type SessionDeleteManyResponseStatus struct {
	// Project ID, as requested.
	ID string `json:"id" api:"required" format:"uuid"`
	// DELETED when the project is gone, including when it was already absent. FAILED
	// when it was kept; description says why.
	Status SessionDeleteManyResponseStatusesStatus `json:"status" api:"required"`
	// Why the project was kept. Present only when status is FAILED.
	Description string                              `json:"description"`
	JSON        sessionDeleteManyResponseStatusJSON `json:"-"`
}

// sessionDeleteManyResponseStatusJSON contains the JSON metadata for the struct
// [SessionDeleteManyResponseStatus]
type sessionDeleteManyResponseStatusJSON struct {
	ID          apijson.Field
	Status      apijson.Field
	Description apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *SessionDeleteManyResponseStatus) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionDeleteManyResponseStatusJSON) RawJSON() string {
	return r.raw
}

// DELETED when the project is gone, including when it was already absent. FAILED
// when it was kept; description says why.
type SessionDeleteManyResponseStatusesStatus string

const (
	SessionDeleteManyResponseStatusesStatusDeleted SessionDeleteManyResponseStatusesStatus = "DELETED"
	SessionDeleteManyResponseStatusesStatusFailed  SessionDeleteManyResponseStatusesStatus = "FAILED"
)

func (r SessionDeleteManyResponseStatusesStatus) IsKnown() bool {
	switch r {
	case SessionDeleteManyResponseStatusesStatusDeleted, SessionDeleteManyResponseStatusesStatusFailed:
		return true
	}
	return false
}

type SessionResolveResponse struct {
	// `session_id` is the tracing project (session) the address names.
	SessionID string                     `json:"session_id" api:"required" format:"uuid"`
	JSON      sessionResolveResponseJSON `json:"-"`
}

// sessionResolveResponseJSON contains the JSON metadata for the struct
// [SessionResolveResponse]
type sessionResolveResponseJSON struct {
	SessionID   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *SessionResolveResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r sessionResolveResponseJSON) RawJSON() string {
	return r.raw
}

type SessionNewParams struct {
	Upsert           param.Field[bool]                   `query:"upsert"`
	ID               param.Field[string]                 `json:"id" format:"uuid"`
	DefaultDatasetID param.Field[string]                 `json:"default_dataset_id" format:"uuid"`
	Description      param.Field[string]                 `json:"description"`
	EndTime          param.Field[time.Time]              `json:"end_time" format:"date-time"`
	EvaluatorKeys    param.Field[[]string]               `json:"evaluator_keys"`
	Extra            param.Field[map[string]interface{}] `json:"extra"`
	KickedOffBy      param.Field[string]                 `json:"kicked_off_by"`
	// Retention in days for traces while trace_tier is longlived. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info), up to the
	// maximum of the deployment. The value is kept while trace_tier is shortlived.
	// Null means the project uses the workspace retention.
	LonglivedTtlDays   param.Field[int64]                     `json:"longlived_ttl_days"`
	Name               param.Field[string]                    `json:"name"`
	NumExamples        param.Field[int64]                     `json:"num_examples"`
	NumRepetitions     param.Field[int64]                     `json:"num_repetitions"`
	ReferenceDatasetID param.Field[string]                    `json:"reference_dataset_id" format:"uuid"`
	StartTime          param.Field[time.Time]                 `json:"start_time" format:"date-time"`
	TagValueIDs        param.Field[[]string]                  `json:"tag_value_ids" format:"uuid"`
	TraceTier          param.Field[SessionNewParamsTraceTier] `json:"trace_tier"`
}

func (r SessionNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// URLQuery serializes [SessionNewParams]'s query parameters as `url.Values`.
func (r SessionNewParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionNewParamsTraceTier string

const (
	SessionNewParamsTraceTierLonglived  SessionNewParamsTraceTier = "longlived"
	SessionNewParamsTraceTierShortlived SessionNewParamsTraceTier = "shortlived"
)

func (r SessionNewParamsTraceTier) IsKnown() bool {
	switch r {
	case SessionNewParamsTraceTierLonglived, SessionNewParamsTraceTierShortlived:
		return true
	}
	return false
}

type SessionGetParams struct {
	IncludeStats   param.Field[bool]      `query:"include_stats"`
	StatsStartTime param.Field[time.Time] `query:"stats_start_time" format:"date-time"`
	Accept         param.Field[string]    `header:"accept"`
}

// URLQuery serializes [SessionGetParams]'s query parameters as `url.Values`.
func (r SessionGetParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionUpdateParams struct {
	DefaultDatasetID param.Field[string]                 `json:"default_dataset_id" format:"uuid"`
	Description      param.Field[string]                 `json:"description"`
	EndTime          param.Field[time.Time]              `json:"end_time" format:"date-time"`
	Extra            param.Field[map[string]interface{}] `json:"extra"`
	// Retention in days for traces while trace_tier is longlived. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info), up to the
	// maximum of the deployment. The value is kept while trace_tier is shortlived.
	// Null means the project uses the workspace retention. Omit the field to keep the
	// current value.
	LonglivedTtlDays param.Field[int64]                        `json:"longlived_ttl_days"`
	Name             param.Field[string]                       `json:"name"`
	TraceTier        param.Field[SessionUpdateParamsTraceTier] `json:"trace_tier"`
}

func (r SessionUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type SessionUpdateParamsTraceTier string

const (
	SessionUpdateParamsTraceTierLonglived  SessionUpdateParamsTraceTier = "longlived"
	SessionUpdateParamsTraceTierShortlived SessionUpdateParamsTraceTier = "shortlived"
)

func (r SessionUpdateParamsTraceTier) IsKnown() bool {
	switch r {
	case SessionUpdateParamsTraceTierLonglived, SessionUpdateParamsTraceTierShortlived:
		return true
	}
	return false
}

type SessionNewV2Params struct {
	// Type identifies a tracing project, Agent tracing project, or experiment.
	Type param.Field[SessionNewV2ParamsType] `json:"type" api:"required"`
	// Update an existing session with the same name
	Upsert           param.Field[bool]                   `query:"upsert"`
	ID               param.Field[string]                 `json:"id" format:"uuid"`
	DefaultDatasetID param.Field[string]                 `json:"default_dataset_id" format:"uuid"`
	Description      param.Field[string]                 `json:"description"`
	EndTime          param.Field[time.Time]              `json:"end_time" format:"date-time"`
	EvaluatorKeys    param.Field[[]string]               `json:"evaluator_keys"`
	Extra            param.Field[map[string]interface{}] `json:"extra"`
	KickedOffBy      param.Field[string]                 `json:"kicked_off_by"`
	// LonglivedTTLDays overrides long-lived trace retention. Null restores the
	// workspace default.
	LonglivedTtlDays   param.Field[int64]                       `json:"longlived_ttl_days"`
	Name               param.Field[string]                      `json:"name"`
	NumExamples        param.Field[int64]                       `json:"num_examples"`
	NumRepetitions     param.Field[int64]                       `json:"num_repetitions"`
	ReferenceDatasetID param.Field[string]                      `json:"reference_dataset_id" format:"uuid"`
	StartTime          param.Field[time.Time]                   `json:"start_time" format:"date-time"`
	TagValueIDs        param.Field[[]string]                    `json:"tag_value_ids"`
	TraceTier          param.Field[SessionNewV2ParamsTraceTier] `json:"trace_tier"`
}

func (r SessionNewV2Params) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// URLQuery serializes [SessionNewV2Params]'s query parameters as `url.Values`.
func (r SessionNewV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Type identifies a tracing project, Agent tracing project, or experiment.
type SessionNewV2ParamsType string

const (
	SessionNewV2ParamsTypeProject    SessionNewV2ParamsType = "PROJECT"
	SessionNewV2ParamsTypeAgent      SessionNewV2ParamsType = "AGENT"
	SessionNewV2ParamsTypeExperiment SessionNewV2ParamsType = "EXPERIMENT"
)

func (r SessionNewV2ParamsType) IsKnown() bool {
	switch r {
	case SessionNewV2ParamsTypeProject, SessionNewV2ParamsTypeAgent, SessionNewV2ParamsTypeExperiment:
		return true
	}
	return false
}

type SessionNewV2ParamsTraceTier string

const (
	SessionNewV2ParamsTraceTierLongLived  SessionNewV2ParamsTraceTier = "LONG_LIVED"
	SessionNewV2ParamsTraceTierShortLived SessionNewV2ParamsTraceTier = "SHORT_LIVED"
)

func (r SessionNewV2ParamsTraceTier) IsKnown() bool {
	switch r {
	case SessionNewV2ParamsTraceTierLongLived, SessionNewV2ParamsTraceTierShortLived:
		return true
	}
	return false
}

type SessionDashboardParams struct {
	CustomChartsSectionRequest CustomChartsSectionRequestParam `json:"custom_charts_section_request" api:"required"`
	Accept                     param.Field[string]             `header:"accept"`
}

func (r SessionDashboardParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r.CustomChartsSectionRequest)
}

type SessionDeleteManyParams struct {
	// Project or experiment UUIDs (repeat the parameter; maximum 100 distinct)
	SessionIDs param.Field[[]string] `query:"session_ids" api:"required" format:"uuid"`
}

// URLQuery serializes [SessionDeleteManyParams]'s query parameters as
// `url.Values`.
func (r SessionDeleteManyParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionListV1Params struct {
	ID                   param.Field[[]string]                                `query:"id" format:"uuid"`
	DatasetVersion       param.Field[string]                                  `query:"dataset_version"`
	Facets               param.Field[bool]                                    `query:"facets"`
	Filter               param.Field[string]                                  `query:"filter"`
	IncludeStats         param.Field[bool]                                    `query:"include_stats"`
	Limit                param.Field[int64]                                   `query:"limit"`
	Metadata             param.Field[string]                                  `query:"metadata"`
	Name                 param.Field[string]                                  `query:"name"`
	NameContains         param.Field[string]                                  `query:"name_contains"`
	Offset               param.Field[int64]                                   `query:"offset"`
	ReferenceDataset     param.Field[[]string]                                `query:"reference_dataset" format:"uuid"`
	ReferenceFree        param.Field[bool]                                    `query:"reference_free"`
	SortBy               param.Field[SessionSortableColumns]                  `query:"sort_by"`
	SortByDesc           param.Field[bool]                                    `query:"sort_by_desc"`
	SortByFeedbackKey    param.Field[string]                                  `query:"sort_by_feedback_key"`
	SortByFeedbackSource param.Field[SessionListV1ParamsSortByFeedbackSource] `query:"sort_by_feedback_source"`
	StatsFilter          param.Field[string]                                  `query:"stats_filter"`
	StatsSelect          param.Field[[]string]                                `query:"stats_select"`
	StatsStartTime       param.Field[time.Time]                               `query:"stats_start_time" format:"date-time"`
	TagValueID           param.Field[[]string]                                `query:"tag_value_id" format:"uuid"`
	UseApproxStats       param.Field[bool]                                    `query:"use_approx_stats"`
	Accept               param.Field[string]                                  `header:"accept"`
}

// URLQuery serializes [SessionListV1Params]'s query parameters as `url.Values`.
func (r SessionListV1Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionListV1ParamsSortByFeedbackSource string

const (
	SessionListV1ParamsSortByFeedbackSourceSession SessionListV1ParamsSortByFeedbackSource = "session"
	SessionListV1ParamsSortByFeedbackSourceRun     SessionListV1ParamsSortByFeedbackSource = "run"
)

func (r SessionListV1ParamsSortByFeedbackSource) IsKnown() bool {
	switch r {
	case SessionListV1ParamsSortByFeedbackSourceSession, SessionListV1ParamsSortByFeedbackSourceRun:
		return true
	}
	return false
}

type SessionListV2Params struct {
	// Only return projects with these IDs
	ID param.Field[[]string] `query:"id"`
	// next_cursor from the previous page; omit for the first page
	Cursor param.Field[string] `query:"cursor"`
	// Only return experiments run against this dataset version (RFC 3339 timestamp)
	DatasetVersion param.Field[time.Time] `query:"dataset_version" format:"date-time"`
	// Filter expression, for example eq(name, 'my-project')
	Filter param.Field[string] `query:"filter"`
	// Include run facets
	IncludeFacets param.Field[bool] `query:"include_facets"`
	// Include run statistics
	IncludeStats param.Field[bool] `query:"include_stats"`
	// JSON object the project metadata must contain
	Metadata param.Field[string] `query:"metadata"`
	// Only return the project with this exact name
	Name param.Field[string] `query:"name"`
	// Only return projects whose name contains this substring
	NameContains param.Field[string] `query:"name_contains"`
	// Number of projects per page
	PageSize param.Field[int64] `query:"page_size"`
	// Only return experiments run against these dataset IDs
	ReferenceDatasetID param.Field[[]string] `query:"reference_dataset_id"`
	// Sort column. FEEDBACK requires reference_dataset_id
	SortBy param.Field[SessionListV2ParamsSortBy] `query:"sort_by"`
	// Feedback key to sort by; required when sort_by is FEEDBACK
	SortByFeedbackKey param.Field[string] `query:"sort_by_feedback_key"`
	// Where the sort feedback is recorded; defaults to RUN when sort_by is FEEDBACK
	SortByFeedbackSource param.Field[SessionListV2ParamsSortByFeedbackSource] `query:"sort_by_feedback_source"`
	// Sort direction
	SortOrder param.Field[SessionListV2ParamsSortOrder] `query:"sort_order"`
	// Run filter expression that scopes the statistics
	StatsFilter param.Field[string] `query:"stats_filter"`
	// Statistics to include when include_stats is true; defaults to all
	StatsSelect param.Field[[]string] `query:"stats_select"`
	// Only aggregate statistics at or after this time, within the last 31 days
	StatsStartTime param.Field[time.Time] `query:"stats_start_time" format:"date-time"`
	// Only return projects tagged with all of these tag value IDs
	TagValueID param.Field[[]string] `query:"tag_value_id"`
	// Only return projects of these types
	Type param.Field[[]SessionListV2ParamsType] `query:"type"`
	// Compute statistics from pre-aggregated data, which is faster but up to an hour
	// stale
	UseApproxStats param.Field[bool] `query:"use_approx_stats"`
}

// URLQuery serializes [SessionListV2Params]'s query parameters as `url.Values`.
func (r SessionListV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Sort column. FEEDBACK requires reference_dataset_id
type SessionListV2ParamsSortBy string

const (
	SessionListV2ParamsSortByName             SessionListV2ParamsSortBy = "NAME"
	SessionListV2ParamsSortByStartTime        SessionListV2ParamsSortBy = "START_TIME"
	SessionListV2ParamsSortByLastRunStartTime SessionListV2ParamsSortBy = "LAST_RUN_START_TIME"
	SessionListV2ParamsSortByErrorRate        SessionListV2ParamsSortBy = "ERROR_RATE"
	SessionListV2ParamsSortByLatencyP50       SessionListV2ParamsSortBy = "LATENCY_P50"
	SessionListV2ParamsSortByLatencyP99       SessionListV2ParamsSortBy = "LATENCY_P99"
	SessionListV2ParamsSortByFeedback         SessionListV2ParamsSortBy = "FEEDBACK"
)

func (r SessionListV2ParamsSortBy) IsKnown() bool {
	switch r {
	case SessionListV2ParamsSortByName, SessionListV2ParamsSortByStartTime, SessionListV2ParamsSortByLastRunStartTime, SessionListV2ParamsSortByErrorRate, SessionListV2ParamsSortByLatencyP50, SessionListV2ParamsSortByLatencyP99, SessionListV2ParamsSortByFeedback:
		return true
	}
	return false
}

// Where the sort feedback is recorded; defaults to RUN when sort_by is FEEDBACK
type SessionListV2ParamsSortByFeedbackSource string

const (
	SessionListV2ParamsSortByFeedbackSourceRun     SessionListV2ParamsSortByFeedbackSource = "RUN"
	SessionListV2ParamsSortByFeedbackSourceSession SessionListV2ParamsSortByFeedbackSource = "SESSION"
)

func (r SessionListV2ParamsSortByFeedbackSource) IsKnown() bool {
	switch r {
	case SessionListV2ParamsSortByFeedbackSourceRun, SessionListV2ParamsSortByFeedbackSourceSession:
		return true
	}
	return false
}

// Sort direction
type SessionListV2ParamsSortOrder string

const (
	SessionListV2ParamsSortOrderAsc  SessionListV2ParamsSortOrder = "asc"
	SessionListV2ParamsSortOrderDesc SessionListV2ParamsSortOrder = "desc"
)

func (r SessionListV2ParamsSortOrder) IsKnown() bool {
	switch r {
	case SessionListV2ParamsSortOrderAsc, SessionListV2ParamsSortOrderDesc:
		return true
	}
	return false
}

type SessionListV2ParamsType string

const (
	SessionListV2ParamsTypeProject    SessionListV2ParamsType = "PROJECT"
	SessionListV2ParamsTypeAgent      SessionListV2ParamsType = "AGENT"
	SessionListV2ParamsTypeExperiment SessionListV2ParamsType = "EXPERIMENT"
)

func (r SessionListV2ParamsType) IsKnown() bool {
	switch r {
	case SessionListV2ParamsTypeProject, SessionListV2ParamsTypeAgent, SessionListV2ParamsTypeExperiment:
		return true
	}
	return false
}

type SessionResolveParams struct {
	// The kind of address.
	Kind param.Field[SessionResolveParamsKind] `query:"kind" api:"required"`
	// The Agent's user-assigned id for AGENT, or the experiment's id for EXPERIMENT.
	// Not set for EVALUATOR.
	ID param.Field[string] `query:"id"`
	// The Agent environment. Only set for AGENT.
	Environment param.Field[SessionResolveParamsEnvironment] `query:"environment"`
}

// URLQuery serializes [SessionResolveParams]'s query parameters as `url.Values`.
func (r SessionResolveParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// The kind of address.
type SessionResolveParamsKind string

const (
	SessionResolveParamsKindAgent      SessionResolveParamsKind = "AGENT"
	SessionResolveParamsKindExperiment SessionResolveParamsKind = "EXPERIMENT"
	SessionResolveParamsKindEvaluator  SessionResolveParamsKind = "EVALUATOR"
)

func (r SessionResolveParamsKind) IsKnown() bool {
	switch r {
	case SessionResolveParamsKindAgent, SessionResolveParamsKindExperiment, SessionResolveParamsKindEvaluator:
		return true
	}
	return false
}

// The Agent environment. Only set for AGENT.
type SessionResolveParamsEnvironment string

const (
	SessionResolveParamsEnvironmentLocal       SessionResolveParamsEnvironment = "LOCAL"
	SessionResolveParamsEnvironmentDevelopment SessionResolveParamsEnvironment = "DEVELOPMENT"
	SessionResolveParamsEnvironmentStaging     SessionResolveParamsEnvironment = "STAGING"
	SessionResolveParamsEnvironmentProduction  SessionResolveParamsEnvironment = "PRODUCTION"
)

func (r SessionResolveParamsEnvironment) IsKnown() bool {
	switch r {
	case SessionResolveParamsEnvironmentLocal, SessionResolveParamsEnvironmentDevelopment, SessionResolveParamsEnvironmentStaging, SessionResolveParamsEnvironmentProduction:
		return true
	}
	return false
}

type SessionGetV2Params struct {
	// Include run statistics
	IncludeStats param.Field[bool] `query:"include_stats"`
	// Only aggregate statistics at or after this time, within the last 31 days
	StatsStartTime param.Field[time.Time] `query:"stats_start_time" format:"date-time"`
}

// URLQuery serializes [SessionGetV2Params]'s query parameters as `url.Values`.
func (r SessionGetV2Params) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionUpdateV2Params struct {
	// The project's default dataset, used when adding its runs to a dataset. Null
	// clears it.
	DefaultDatasetID param.Field[string] `json:"default_dataset_id" format:"uuid"`
	// Project description. Null clears it.
	Description param.Field[string] `json:"description"`
	// When the project ended, as an ISO 8601 timestamp. Null clears it.
	EndTime param.Field[time.Time] `json:"end_time" format:"date-time"`
	// Project metadata. Its top-level keys are merged into the existing value; a key
	// set to null is removed. Null clears all of it.
	Extra param.Field[interface{}] `json:"extra"`
	// Retention in days for traces while trace_tier is LONG_LIVED. One of the
	// deployment's allowed values (allowed_longlived_ttl_days in /info). The value is
	// kept while trace_tier is SHORT_LIVED. Null means the project uses the workspace
	// retention.
	LonglivedTtlDays param.Field[int64] `json:"longlived_ttl_days"`
	// New project name. Cannot be null.
	Name param.Field[string] `json:"name"`
	// Retention tier for new traces: LONG_LIVED or SHORT_LIVED. Changing it requires
	// the permission to increase or decrease the project's trace tier.
	TraceTier param.Field[SessionUpdateV2ParamsTraceTier] `json:"trace_tier"`
}

func (r SessionUpdateV2Params) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Retention tier for new traces: LONG_LIVED or SHORT_LIVED. Changing it requires
// the permission to increase or decrease the project's trace tier.
type SessionUpdateV2ParamsTraceTier string

const (
	SessionUpdateV2ParamsTraceTierLongLived  SessionUpdateV2ParamsTraceTier = "LONG_LIVED"
	SessionUpdateV2ParamsTraceTierShortLived SessionUpdateV2ParamsTraceTier = "SHORT_LIVED"
)

func (r SessionUpdateV2ParamsTraceTier) IsKnown() bool {
	switch r {
	case SessionUpdateV2ParamsTraceTierLongLived, SessionUpdateV2ParamsTraceTierShortLived:
		return true
	}
	return false
}

type SessionListParams struct {
	ID                   param.Field[[]string]                              `query:"id" format:"uuid"`
	DatasetVersion       param.Field[string]                                `query:"dataset_version"`
	Facets               param.Field[bool]                                  `query:"facets"`
	Filter               param.Field[string]                                `query:"filter"`
	IncludeStats         param.Field[bool]                                  `query:"include_stats"`
	Limit                param.Field[int64]                                 `query:"limit"`
	Metadata             param.Field[string]                                `query:"metadata"`
	Name                 param.Field[string]                                `query:"name"`
	NameContains         param.Field[string]                                `query:"name_contains"`
	Offset               param.Field[int64]                                 `query:"offset"`
	ReferenceDataset     param.Field[[]string]                              `query:"reference_dataset" format:"uuid"`
	ReferenceFree        param.Field[bool]                                  `query:"reference_free"`
	SortBy               param.Field[SessionSortableColumns]                `query:"sort_by"`
	SortByDesc           param.Field[bool]                                  `query:"sort_by_desc"`
	SortByFeedbackKey    param.Field[string]                                `query:"sort_by_feedback_key"`
	SortByFeedbackSource param.Field[SessionListParamsSortByFeedbackSource] `query:"sort_by_feedback_source"`
	StatsFilter          param.Field[string]                                `query:"stats_filter"`
	StatsSelect          param.Field[[]string]                              `query:"stats_select"`
	StatsStartTime       param.Field[time.Time]                             `query:"stats_start_time" format:"date-time"`
	TagValueID           param.Field[[]string]                              `query:"tag_value_id" format:"uuid"`
	UseApproxStats       param.Field[bool]                                  `query:"use_approx_stats"`
	Accept               param.Field[string]                                `header:"accept"`
}

// URLQuery serializes [SessionListParams]'s query parameters as `url.Values`.
func (r SessionListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type SessionListParamsSortByFeedbackSource string

const (
	SessionListParamsSortByFeedbackSourceSession SessionListParamsSortByFeedbackSource = "session"
	SessionListParamsSortByFeedbackSourceRun     SessionListParamsSortByFeedbackSource = "run"
)

func (r SessionListParamsSortByFeedbackSource) IsKnown() bool {
	switch r {
	case SessionListParamsSortByFeedbackSourceSession, SessionListParamsSortByFeedbackSourceRun:
		return true
	}
	return false
}
