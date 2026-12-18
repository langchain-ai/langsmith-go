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

// SessionUserService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewSessionUserService] method instead.
type SessionUserService struct {
	Options []option.RequestOption
}

// NewSessionUserService generates a new service that applies the given options to
// each request. These options are applied after the parent client's options (if
// there is one), and before any request-specific options.
func NewSessionUserService(opts ...option.RequestOption) (r *SessionUserService) {
	r = &SessionUserService{}
	r.Options = opts
	return
}

// Stores a user of your application and its traits, such as `name` and `email`,
// for one tracing project. `user_id` is the ID your runs send in
// `metadata.user_id`: 1 to 512 characters. `traits` is an optional JSON object of
// at most 50 keys per request and 16384 bytes as stored, with no null values;
// `name` and `email` must be strings. Creating a user that already exists returns
// 409 and never changes the stored traits.
func (r *SessionUserService) New(ctx context.Context, sessionID string, body SessionUserNewParams, opts ...option.RequestOption) (res *EndUser, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/sessions/%s/users", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Returns one user of your application and its traits in a tracing project.
// URL-encode `user_id` in the path, but send a `/` in it as is, not as `%2F`. A
// user ID with a `.` or `..` part, `//`, or a leading `/` cannot be used in the
// path: proxies rewrite it to a different path.
func (r *SessionUserService) Get(ctx context.Context, sessionID string, userID string, opts ...option.RequestOption) (res *EndUser, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	if userID == "" {
		err = errors.New("missing required user_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParamWithSlashes("user_id", userID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/sessions/%s/users/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Merges `traits` into the stored traits of an existing user of your application
// in a tracing project: keys you send overwrite stored values, keys you do not
// send are kept, and a key sent as `null` is removed. `traits` is a JSON object of
// at most 50 keys per request; `name` and `email` must be strings or null. The
// merged traits may be at most 16384 bytes as stored. Every successful update sets
// `updated_at`. Updating a user that does not exist returns 404 and never creates
// it. Because the response includes the stored traits, the caller needs permission
// to read runs as well as create them. URL-encode `user_id` in the path, but send
// a `/` in it as is, not as `%2F`. A user ID with a `.` or `..` part, `//`, or a
// leading `/` cannot be used in the path: proxies rewrite it to a different path.
func (r *SessionUserService) Update(ctx context.Context, sessionID string, userID string, body SessionUserUpdateParams, opts ...option.RequestOption) (res *EndUser, err error) {
	opts = slices.Concat(r.Options, opts)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	if userID == "" {
		err = errors.New("missing required user_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParamWithSlashes("user_id", userID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/sessions/%s/users/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// Returns one page of the users of your application in a tracing project, most
// recently updated first. `page_size` sets the number of users per page. To get
// the next page, pass the response's `next_cursor` as `cursor` with the same other
// parameters; `next_cursor` is null on the last page. `user_id_prefix` returns
// only users whose `user_id` starts with it, matched literally and
// case-sensitively.
func (r *SessionUserService) List(ctx context.Context, sessionID string, query SessionUserListParams, opts ...option.RequestOption) (res *pagination.ItemsCursorGetPagination[EndUser], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if sessionID == "" {
		err = errors.New("missing required session_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("session_id", sessionID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/sessions/%s/users", pathParam0)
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

// Returns one page of the users of your application in a tracing project, most
// recently updated first. `page_size` sets the number of users per page. To get
// the next page, pass the response's `next_cursor` as `cursor` with the same other
// parameters; `next_cursor` is null on the last page. `user_id_prefix` returns
// only users whose `user_id` starts with it, matched literally and
// case-sensitively.
func (r *SessionUserService) ListAutoPaging(ctx context.Context, sessionID string, query SessionUserListParams, opts ...option.RequestOption) *pagination.ItemsCursorGetPaginationAutoPager[EndUser] {
	return pagination.NewItemsCursorGetPaginationAutoPager(r.List(ctx, sessionID, query, opts...))
}

type EndUser struct {
	CreatedAt time.Time   `json:"created_at" api:"required" format:"date-time"`
	Traits    interface{} `json:"traits" api:"required"`
	UpdatedAt time.Time   `json:"updated_at" api:"required" format:"date-time"`
	UserID    string      `json:"user_id" api:"required"`
	JSON      endUserJSON `json:"-"`
}

// endUserJSON contains the JSON metadata for the struct [EndUser]
type endUserJSON struct {
	CreatedAt   apijson.Field
	Traits      apijson.Field
	UpdatedAt   apijson.Field
	UserID      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *EndUser) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r endUserJSON) RawJSON() string {
	return r.raw
}

type SessionUserNewParams struct {
	// The user's ID, as sent in metadata.user_id on runs.
	UserID param.Field[string] `json:"user_id" api:"required"`
	// Traits to store, such as name and email. Defaults to an empty object.
	Traits param.Field[interface{}] `json:"traits"`
}

func (r SessionUserNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type SessionUserUpdateParams struct {
	// Traits to merge into the stored traits. A key with a null value is removed.
	Traits param.Field[interface{}] `json:"traits" api:"required"`
}

func (r SessionUserUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type SessionUserListParams struct {
	// next_cursor from the previous page
	Cursor param.Field[string] `query:"cursor"`
	// Users per page
	PageSize param.Field[int64] `query:"page_size"`
	// Return only users whose user_id starts with this text
	UserIDPrefix param.Field[string] `query:"user_id_prefix"`
}

// URLQuery serializes [SessionUserListParams]'s query parameters as `url.Values`.
func (r SessionUserListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}
