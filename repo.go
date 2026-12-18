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

// RepoService contains methods and other services that help with interacting with
// the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewRepoService] method instead.
type RepoService struct {
	Options     []option.RequestOption
	Directories *RepoDirectoryService
}

// NewRepoService generates a new service that applies the given options to each
// request. These options are applied after the parent client's options (if there
// is one), and before any request-specific options.
func NewRepoService(opts ...option.RequestOption) (r *RepoService) {
	r = &RepoService{}
	r.Options = opts
	r.Directories = NewRepoDirectoryService(opts...)
	return
}

// Create an empty repo in the current workspace.
//
// Push content to it with a commit. Returns 409 when the workspace already has a
// repo with the same handle.
func (r *RepoService) New(ctx context.Context, body RepoNewParams, opts ...option.RequestOption) (res *CreateRepoResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	path := "api/v1/repos"
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Get a repo by owner and handle, with its likes, downloads and latest commit
// hash.
func (r *RepoService) Get(ctx context.Context, owner string, repo string, opts ...option.RequestOption) (res *GetRepoResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if owner == "" {
		err = errors.New("missing required owner parameter")
		return nil, err
	}
	if repo == "" {
		err = errors.New("missing required repo parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("owner", owner)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("repo", repo)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/repos/%s/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Update a repo's description, readme, tags, visibility, archive state or
// restricted mode.
//
// Only the fields sent change; send at least one. Only repos in the current
// workspace can be updated.
func (r *RepoService) Update(ctx context.Context, owner string, repo string, body RepoUpdateParams, opts ...option.RequestOption) (res *GetRepoResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if owner == "" {
		err = errors.New("missing required owner parameter")
		return nil, err
	}
	if repo == "" {
		err = errors.New("missing required repo parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("owner", owner)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("repo", repo)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/repos/%s/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// List the prompt, file, agent and skill repos the caller can read: the current
// workspace's repos and public repos, sorted by likes by default. Only prompt
// repos are returned unless repo_types is set, and archived repos are hidden
// unless is_archived is set.
func (r *RepoService) List(ctx context.Context, query RepoListParams, opts ...option.RequestOption) (res *pagination.OffsetPaginationRepos[RepoWithLookups], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	path := "api/v1/repos"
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

// List the prompt, file, agent and skill repos the caller can read: the current
// workspace's repos and public repos, sorted by likes by default. Only prompt
// repos are returned unless repo_types is set, and archived repos are hidden
// unless is_archived is set.
func (r *RepoService) ListAutoPaging(ctx context.Context, query RepoListParams, opts ...option.RequestOption) *pagination.OffsetPaginationReposAutoPager[RepoWithLookups] {
	return pagination.NewOffsetPaginationReposAutoPager(r.List(ctx, query, opts...))
}

// Delete a repo with all its commits and tags.
//
// Deleting a repo that does not exist succeeds. In restricted mode only the repo's
// owners can delete it.
func (r *RepoService) Delete(ctx context.Context, owner string, repo string, opts ...option.RequestOption) (res *RepoDeleteResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if owner == "" {
		err = errors.New("missing required owner parameter")
		return nil, err
	}
	if repo == "" {
		err = errors.New("missing required repo parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("owner", owner)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("repo", repo)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/repos/%s/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, &res, opts...)
	return res, err
}

type CreateRepoResponse struct {
	// All database fields for repos, plus helpful computed fields.
	Repo RepoWithLookups        `json:"repo" api:"required"`
	JSON createRepoResponseJSON `json:"-"`
}

// createRepoResponseJSON contains the JSON metadata for the struct
// [CreateRepoResponse]
type createRepoResponseJSON struct {
	Repo        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *CreateRepoResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r createRepoResponseJSON) RawJSON() string {
	return r.raw
}

type GetRepoResponse struct {
	// All database fields for repos, plus helpful computed fields.
	Repo RepoWithLookups     `json:"repo" api:"required"`
	JSON getRepoResponseJSON `json:"-"`
}

// getRepoResponseJSON contains the JSON metadata for the struct [GetRepoResponse]
type getRepoResponseJSON struct {
	Repo        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *GetRepoResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r getRepoResponseJSON) RawJSON() string {
	return r.raw
}

// All database fields for repos, plus helpful computed fields.
type RepoWithLookups struct {
	ID             string                  `json:"id" api:"required" format:"uuid"`
	CreatedAt      time.Time               `json:"created_at" api:"required" format:"date-time"`
	FullName       string                  `json:"full_name" api:"required"`
	IsArchived     bool                    `json:"is_archived" api:"required"`
	IsPublic       bool                    `json:"is_public" api:"required"`
	NumCommits     int64                   `json:"num_commits" api:"required"`
	NumDownloads   int64                   `json:"num_downloads" api:"required"`
	NumLikes       int64                   `json:"num_likes" api:"required"`
	NumViews       int64                   `json:"num_views" api:"required"`
	Owner          string                  `json:"owner" api:"required,nullable"`
	RepoHandle     string                  `json:"repo_handle" api:"required"`
	RepoType       RepoWithLookupsRepoType `json:"repo_type" api:"required"`
	Tags           []string                `json:"tags" api:"required"`
	TenantID       string                  `json:"tenant_id" api:"required" format:"uuid"`
	UpdatedAt      time.Time               `json:"updated_at" api:"required" format:"date-time"`
	CommitTags     []string                `json:"commit_tags"`
	CreatedBy      string                  `json:"created_by" api:"nullable"`
	Description    string                  `json:"description" api:"nullable"`
	LastCommitHash string                  `json:"last_commit_hash" api:"nullable"`
	// Response model for get_commit_manifest.
	LatestCommitManifest CommitManifestResponse `json:"latest_commit_manifest" api:"nullable"`
	LikedByAuthUser      bool                   `json:"liked_by_auth_user" api:"nullable"`
	OriginalRepoFullName string                 `json:"original_repo_full_name" api:"nullable"`
	OriginalRepoID       string                 `json:"original_repo_id" api:"nullable" format:"uuid"`
	Owners               []RepoWithLookupsOwner `json:"owners" api:"nullable"`
	Readme               string                 `json:"readme" api:"nullable"`
	RestrictedMode       bool                   `json:"restricted_mode"`
	Source               RepoWithLookupsSource  `json:"source" api:"nullable"`
	UpstreamRepoFullName string                 `json:"upstream_repo_full_name" api:"nullable"`
	UpstreamRepoID       string                 `json:"upstream_repo_id" api:"nullable" format:"uuid"`
	JSON                 repoWithLookupsJSON    `json:"-"`
}

// repoWithLookupsJSON contains the JSON metadata for the struct [RepoWithLookups]
type repoWithLookupsJSON struct {
	ID                   apijson.Field
	CreatedAt            apijson.Field
	FullName             apijson.Field
	IsArchived           apijson.Field
	IsPublic             apijson.Field
	NumCommits           apijson.Field
	NumDownloads         apijson.Field
	NumLikes             apijson.Field
	NumViews             apijson.Field
	Owner                apijson.Field
	RepoHandle           apijson.Field
	RepoType             apijson.Field
	Tags                 apijson.Field
	TenantID             apijson.Field
	UpdatedAt            apijson.Field
	CommitTags           apijson.Field
	CreatedBy            apijson.Field
	Description          apijson.Field
	LastCommitHash       apijson.Field
	LatestCommitManifest apijson.Field
	LikedByAuthUser      apijson.Field
	OriginalRepoFullName apijson.Field
	OriginalRepoID       apijson.Field
	Owners               apijson.Field
	Readme               apijson.Field
	RestrictedMode       apijson.Field
	Source               apijson.Field
	UpstreamRepoFullName apijson.Field
	UpstreamRepoID       apijson.Field
	raw                  string
	ExtraFields          map[string]apijson.Field
}

func (r *RepoWithLookups) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r repoWithLookupsJSON) RawJSON() string {
	return r.raw
}

type RepoWithLookupsRepoType string

const (
	RepoWithLookupsRepoTypePrompt RepoWithLookupsRepoType = "prompt"
	RepoWithLookupsRepoTypeFile   RepoWithLookupsRepoType = "file"
	RepoWithLookupsRepoTypeAgent  RepoWithLookupsRepoType = "agent"
	RepoWithLookupsRepoTypeSkill  RepoWithLookupsRepoType = "skill"
)

func (r RepoWithLookupsRepoType) IsKnown() bool {
	switch r {
	case RepoWithLookupsRepoTypePrompt, RepoWithLookupsRepoTypeFile, RepoWithLookupsRepoTypeAgent, RepoWithLookupsRepoTypeSkill:
		return true
	}
	return false
}

// A repo owner with user details.
//
// Note: identity_id and email may be None when returned to users outside the
// repo's tenant (PII protection).
type RepoWithLookupsOwner struct {
	CreatedAt  time.Time                `json:"created_at" api:"required" format:"date-time"`
	Email      string                   `json:"email" api:"required,nullable"`
	FullName   string                   `json:"full_name" api:"required,nullable"`
	IdentityID string                   `json:"identity_id" api:"required,nullable" format:"uuid"`
	LsUserID   string                   `json:"ls_user_id" api:"required" format:"uuid"`
	JSON       repoWithLookupsOwnerJSON `json:"-"`
}

// repoWithLookupsOwnerJSON contains the JSON metadata for the struct
// [RepoWithLookupsOwner]
type repoWithLookupsOwnerJSON struct {
	CreatedAt   apijson.Field
	Email       apijson.Field
	FullName    apijson.Field
	IdentityID  apijson.Field
	LsUserID    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *RepoWithLookupsOwner) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r repoWithLookupsOwnerJSON) RawJSON() string {
	return r.raw
}

type RepoWithLookupsSource string

const (
	RepoWithLookupsSourceInternal RepoWithLookupsSource = "internal"
	RepoWithLookupsSourceExternal RepoWithLookupsSource = "external"
)

func (r RepoWithLookupsSource) IsKnown() bool {
	switch r {
	case RepoWithLookupsSourceInternal, RepoWithLookupsSourceExternal:
		return true
	}
	return false
}

type RepoDeleteResponse = interface{}

type RepoNewParams struct {
	// Whether anyone can read the repo. Public repos are refused when the organization
	// disables public sharing.
	IsPublic param.Field[bool] `json:"is_public" api:"required"`
	// Name of the repo, unique in the workspace: lowercase letters, digits, hyphens
	// and underscores, starting with a letter.
	RepoHandle param.Field[string] `json:"repo_handle" api:"required"`
	// Short description of the repo.
	Description param.Field[string] `json:"description"`
	// Markdown readme shown on the repo page.
	Readme param.Field[string] `json:"readme"`
	// Kind of repo: prompt (the default), file, agent or skill.
	RepoType param.Field[RepoNewParamsRepoType] `json:"repo_type"`
	// When true, only the repo's owners can manage its tags and owners or delete it.
	// The creator becomes the first owner.
	RestrictedMode param.Field[bool] `json:"restricted_mode"`
	// Where the repo comes from: internal or external.
	Source param.Field[RepoNewParamsSource] `json:"source"`
	// IDs of resource tag values to apply to the new repo. At most 100.
	TagValueIDs param.Field[[]string] `json:"tag_value_ids" format:"uuid"`
	// Free-form labels stored on the repo, for example a use case or model.
	Tags param.Field[[]string] `json:"tags"`
}

func (r RepoNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// Kind of repo: prompt (the default), file, agent or skill.
type RepoNewParamsRepoType string

const (
	RepoNewParamsRepoTypePrompt RepoNewParamsRepoType = "prompt"
	RepoNewParamsRepoTypeFile   RepoNewParamsRepoType = "file"
	RepoNewParamsRepoTypeAgent  RepoNewParamsRepoType = "agent"
	RepoNewParamsRepoTypeSkill  RepoNewParamsRepoType = "skill"
)

func (r RepoNewParamsRepoType) IsKnown() bool {
	switch r {
	case RepoNewParamsRepoTypePrompt, RepoNewParamsRepoTypeFile, RepoNewParamsRepoTypeAgent, RepoNewParamsRepoTypeSkill:
		return true
	}
	return false
}

// Where the repo comes from: internal or external.
type RepoNewParamsSource string

const (
	RepoNewParamsSourceInternal RepoNewParamsSource = "internal"
	RepoNewParamsSourceExternal RepoNewParamsSource = "external"
)

func (r RepoNewParamsSource) IsKnown() bool {
	switch r {
	case RepoNewParamsSourceInternal, RepoNewParamsSourceExternal:
		return true
	}
	return false
}

type RepoUpdateParams struct {
	// New description. Omitted fields keep their current value.
	Description param.Field[string] `json:"description"`
	// Archive the repo (true) or restore it (false). Archived repos are hidden from
	// lists by default.
	IsArchived param.Field[bool] `json:"is_archived"`
	// Make the repo public or private. Changing it requires the prompts:make-public
	// permission.
	IsPublic param.Field[bool] `json:"is_public"`
	// New markdown readme.
	Readme param.Field[string] `json:"readme"`
	// Turn restricted mode on or off. Turning it on requires the prompts:tag
	// permission; turning it off requires being an owner of the repo.
	RestrictedMode param.Field[bool] `json:"restricted_mode"`
	// Labels for the repo, replacing the current list.
	Tags param.Field[[]string] `json:"tags"`
}

func (r RepoUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type RepoListParams struct {
	// When true, only repos with at least one published commit.
	HasCommits param.Field[bool] `query:"has_commits"`
	// Include each repo's owners.
	IncludeOwners param.Field[bool] `query:"include_owners"`
	// true returns only archived repos, allow returns archived and active repos, and
	// false (the default) only active ones.
	IsArchived param.Field[RepoListParamsIsArchived] `query:"is_archived"`
	// true returns only public repos and false only private ones. Omit for both.
	IsPublic param.Field[RepoListParamsIsPublic] `query:"is_public"`
	// Number of repos per page, 1 to 100. Defaults to 20.
	Limit param.Field[int64] `query:"limit"`
	// Number of repos to skip before the page starts.
	Offset param.Field[int64] `query:"offset"`
	// Search text matched against the repo handle, description and owner handle. An
	// owner/repo value searches that owner's repos by name.
	Query param.Field[string] `query:"query"`
	// Single repo type to include. Use repo_types to pass several.
	SingleRepoType param.Field[RepoListParamsRepoType] `query:"repo_type"`
	// Repo types to include: prompt, file, agent or skill. Defaults to prompt only.
	RepoTypes param.Field[[]RepoListParamsRepoType] `query:"repo_types"`
	// Sort direction: asc or desc (the default).
	SortDirection param.Field[RepoListParamsSortDirection] `query:"sort_direction"`
	// Field to sort by: num_likes (the default), num_downloads, num_views, updated_at
	// or relevance.
	SortField param.Field[RepoListParamsSortField] `query:"sort_field"`
	// Only repos with this source: internal or external.
	Source param.Field[RepoListParamsSource] `query:"source"`
	// Only repos with these resource tag value IDs.
	TagValueID param.Field[[]string] `query:"tag_value_id" format:"uuid"`
	// Only repos that have every one of these tags (the repo's tags field, not
	// resource tags).
	Tags param.Field[[]string] `query:"tags"`
	// Only repos owned by the workspace with this handle. Ignored when tenant_id is
	// set.
	TenantHandle param.Field[string] `query:"tenant_handle"`
	// Only repos owned by this workspace ID.
	TenantID param.Field[string] `query:"tenant_id" format:"uuid"`
	// Only repos forked from the repo with this handle.
	UpstreamRepoHandle param.Field[string] `query:"upstream_repo_handle"`
	// Owner handle of the repo given in upstream_repo_handle. Defaults to the current
	// workspace.
	UpstreamRepoOwner param.Field[string] `query:"upstream_repo_owner"`
	// Include each repo's latest commit manifest.
	WithLatestManifest param.Field[bool] `query:"with_latest_manifest"`
}

// URLQuery serializes [RepoListParams]'s query parameters as `url.Values`.
func (r RepoListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// true returns only archived repos, allow returns archived and active repos, and
// false (the default) only active ones.
type RepoListParamsIsArchived string

const (
	RepoListParamsIsArchivedTrue  RepoListParamsIsArchived = "true"
	RepoListParamsIsArchivedAllow RepoListParamsIsArchived = "allow"
	RepoListParamsIsArchivedFalse RepoListParamsIsArchived = "false"
)

func (r RepoListParamsIsArchived) IsKnown() bool {
	switch r {
	case RepoListParamsIsArchivedTrue, RepoListParamsIsArchivedAllow, RepoListParamsIsArchivedFalse:
		return true
	}
	return false
}

// true returns only public repos and false only private ones. Omit for both.
type RepoListParamsIsPublic string

const (
	RepoListParamsIsPublicTrue  RepoListParamsIsPublic = "true"
	RepoListParamsIsPublicFalse RepoListParamsIsPublic = "false"
)

func (r RepoListParamsIsPublic) IsKnown() bool {
	switch r {
	case RepoListParamsIsPublicTrue, RepoListParamsIsPublicFalse:
		return true
	}
	return false
}

// Single repo type to include. Use repo_types to pass several.
type RepoListParamsRepoType string

const (
	RepoListParamsRepoTypePrompt RepoListParamsRepoType = "prompt"
	RepoListParamsRepoTypeFile   RepoListParamsRepoType = "file"
	RepoListParamsRepoTypeAgent  RepoListParamsRepoType = "agent"
	RepoListParamsRepoTypeSkill  RepoListParamsRepoType = "skill"
)

func (r RepoListParamsRepoType) IsKnown() bool {
	switch r {
	case RepoListParamsRepoTypePrompt, RepoListParamsRepoTypeFile, RepoListParamsRepoTypeAgent, RepoListParamsRepoTypeSkill:
		return true
	}
	return false
}

// Sort direction: asc or desc (the default).
type RepoListParamsSortDirection string

const (
	RepoListParamsSortDirectionAsc  RepoListParamsSortDirection = "asc"
	RepoListParamsSortDirectionDesc RepoListParamsSortDirection = "desc"
)

func (r RepoListParamsSortDirection) IsKnown() bool {
	switch r {
	case RepoListParamsSortDirectionAsc, RepoListParamsSortDirectionDesc:
		return true
	}
	return false
}

// Field to sort by: num_likes (the default), num_downloads, num_views, updated_at
// or relevance.
type RepoListParamsSortField string

const (
	RepoListParamsSortFieldNumLikes     RepoListParamsSortField = "num_likes"
	RepoListParamsSortFieldNumDownloads RepoListParamsSortField = "num_downloads"
	RepoListParamsSortFieldNumViews     RepoListParamsSortField = "num_views"
	RepoListParamsSortFieldUpdatedAt    RepoListParamsSortField = "updated_at"
	RepoListParamsSortFieldRelevance    RepoListParamsSortField = "relevance"
)

func (r RepoListParamsSortField) IsKnown() bool {
	switch r {
	case RepoListParamsSortFieldNumLikes, RepoListParamsSortFieldNumDownloads, RepoListParamsSortFieldNumViews, RepoListParamsSortFieldUpdatedAt, RepoListParamsSortFieldRelevance:
		return true
	}
	return false
}

// Only repos with this source: internal or external.
type RepoListParamsSource string

const (
	RepoListParamsSourceInternal RepoListParamsSource = "internal"
	RepoListParamsSourceExternal RepoListParamsSource = "external"
)

func (r RepoListParamsSource) IsKnown() bool {
	switch r {
	case RepoListParamsSourceInternal, RepoListParamsSourceExternal:
		return true
	}
	return false
}
