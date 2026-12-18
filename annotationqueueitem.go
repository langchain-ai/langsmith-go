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

// AnnotationQueueItemService contains methods and other services that help with
// interacting with the langChain API.
//
// Note, unlike clients, this service does not read variables from the environment
// automatically. You should not instantiate this service directly, and instead use
// the [NewAnnotationQueueItemService] method instead.
type AnnotationQueueItemService struct {
	Options []option.RequestOption
}

// NewAnnotationQueueItemService generates a new service that applies the given
// options to each request. These options are applied after the parent client's
// options (if there is one), and before any request-specific options.
func NewAnnotationQueueItemService(opts ...option.RequestOption) (r *AnnotationQueueItemService) {
	r = &AnnotationQueueItemService{}
	r.Options = opts
	return
}

// Add RUN or THREAD items to a single annotation queue. RUN items require run_id
// unless they are created from a suggested example. THREAD items require thread_id
// and project_id.
func (r *AnnotationQueueItemService) New(ctx context.Context, queueID string, params AnnotationQueueItemNewParams, opts ...option.RequestOption) (res *AnnotationQueueItemNewResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, params, &res, opts...)
	return res, err
}

// Partially update mutable timestamps (added_at, last_reviewed_time) for a RUN or
// THREAD annotation queue item. Omit a field, or pass JSON null, to leave it
// unchanged.
func (r *AnnotationQueueItemService) Update(ctx context.Context, queueID string, itemID string, body AnnotationQueueItemUpdateParams, opts ...option.RequestOption) (res *AnnotationQueueItemUpdateResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPatch, path, body, &res, opts...)
	return res, err
}

// List RUN and THREAD items in a single annotation queue for one review status
// section, with opaque cursor pagination. Optional item_type=RUN|THREAD filters
// the page. Optional min_start_time/max_start_time bound the item's trace start
// time; items with no start time are excluded when either bound is set.
// direction=backward returns the page before the supplied cursor, or the last page
// of the list when no cursor is given. Items in a page are always in list order;
// use previous_cursor to keep going backward. next_cursor marks the end of the
// page; pass it with direction=forward to get the page after it. SDK auto-paging
// sends next_cursor with your original direction, so to page backward, call list
// once per page and pass previous_cursor. open, waiting_on_others and
// needs_my_review list oldest first; needs_others_review and archived list newest
// first, so their last page holds the oldest items. The response contains item
// metadata only, not expanded run or thread payloads. status=open returns every
// open item in the queue, oldest first, whoever it waits on.
// status=waiting_on_others returns the active items outside the caller's
// needs_my_review, oldest first, including items dealt only to other reviewers.
// status=archived returns items whose queue review requirements have been
// satisfied, not merely items the caller personally marked completed.
func (r *AnnotationQueueItemService) List(ctx context.Context, queueID string, query AnnotationQueueItemListParams, opts ...option.RequestOption) (res *pagination.ItemsBidirectionalCursorGetPagination[AnnotationQueueItemListResponse], err error) {
	var raw *http.Response
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithResponseInto(&raw)}, opts...)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items", pathParam0)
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

// List RUN and THREAD items in a single annotation queue for one review status
// section, with opaque cursor pagination. Optional item_type=RUN|THREAD filters
// the page. Optional min_start_time/max_start_time bound the item's trace start
// time; items with no start time are excluded when either bound is set.
// direction=backward returns the page before the supplied cursor, or the last page
// of the list when no cursor is given. Items in a page are always in list order;
// use previous_cursor to keep going backward. next_cursor marks the end of the
// page; pass it with direction=forward to get the page after it. SDK auto-paging
// sends next_cursor with your original direction, so to page backward, call list
// once per page and pass previous_cursor. open, waiting_on_others and
// needs_my_review list oldest first; needs_others_review and archived list newest
// first, so their last page holds the oldest items. The response contains item
// metadata only, not expanded run or thread payloads. status=open returns every
// open item in the queue, oldest first, whoever it waits on.
// status=waiting_on_others returns the active items outside the caller's
// needs_my_review, oldest first, including items dealt only to other reviewers.
// status=archived returns items whose queue review requirements have been
// satisfied, not merely items the caller personally marked completed.
func (r *AnnotationQueueItemService) ListAutoPaging(ctx context.Context, queueID string, query AnnotationQueueItemListParams, opts ...option.RequestOption) *pagination.ItemsBidirectionalCursorGetPaginationAutoPager[AnnotationQueueItemListResponse] {
	return pagination.NewItemsBidirectionalCursorGetPaginationAutoPager(r.List(ctx, queueID, query, opts...))
}

// Remove the final for one rubric key. The key's answer goes back to the
// reviewers' majority, or null when they disagreed. Clearing a key that has no
// final succeeds. Also deletes the item's {key}.final feedback.
func (r *AnnotationQueueItemService) ClearFinal(ctx context.Context, queueID string, itemID string, key string, opts ...option.RequestOption) (err error) {
	opts = slices.Concat(r.Options, opts)
	opts = append([]option.RequestOption{option.WithHeader("Accept", "*/*")}, opts...)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return err
	}
	if key == "" {
		err = errors.New("missing required key parameter")
		return err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return err
	}
	pathParam2, err := requestconfig.PathParam("key", key)
	if err != nil {
		return err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s/finals/%s", pathParam0, pathParam1, pathParam2)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodDelete, path, nil, nil, opts...)
	return err
}

// Log the caller's reviewer status for a RUN or THREAD annotation queue item. A
// null status re-shows the item for this reviewer. `is_archived` in the response
// is true when this status closed the item. Service accounts are not reviewers. A
// service account's `completed` closes the item only in a queue with 1 review per
// item and no assigned reviewers. In every other queue, only people's completions
// count, and a service account's `completed` returns 409 and records nothing.
func (r *AnnotationQueueItemService) NewStatus(ctx context.Context, queueItemID string, body AnnotationQueueItemNewStatusParams, opts ...option.RequestOption) (res *AnnotationQueueItemNewStatusResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueItemID == "" {
		err = errors.New("missing required queue_item_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_item_id", queueItemID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/items/%s/status", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Remove RUN or THREAD items from a single annotation queue by item ID, or remove
// RUN items by run ID. Provide item_ids or run_ids, not both. Both active and
// completed items can be removed. With run_ids, every item of each run is removed.
func (r *AnnotationQueueItemService) DeleteAll(ctx context.Context, queueID string, body AnnotationQueueItemDeleteAllParams, opts ...option.RequestOption) (res *AnnotationQueueItemDeleteAllResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/delete", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPost, path, body, &res, opts...)
	return res, err
}

// Returns the number of annotation queue items in one status bucket. The two time
// windows are independent: start_time/end_time bound when an item was archived,
// min_start_time/max_start_time bound when its trace ran. Items with no trace
// start time are excluded when either of the latter is set.
func (r *AnnotationQueueItemService) GetCount(ctx context.Context, queueID string, query AnnotationQueueItemGetCountParams, opts ...option.RequestOption) (res *AnnotationQueueItemGetCountResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/count", pathParam0)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, query, &res, opts...)
	return res, err
}

// Resolve a RUN or THREAD item to its current review section and zero-based
// position for deep linking. An active item outside the caller's needs_my_review
// and needs_others_review, such as one dealt only to other reviewers, resolves to
// waiting_on_others. The returned cursor counts RUN and THREAD items together, so
// it is only valid for a list request with no item_type or start-time filter.
func (r *AnnotationQueueItemService) GetPlacement(ctx context.Context, queueID string, itemID string, opts ...option.RequestOption) (res *AnnotationQueueItemGetPlacementResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s/placement", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// For each rubric key: whether the reviewers agreed, the final if one is set, and
// each reviewer's answer. Reviewers are listed in the order they completed the
// item. Their name and email are empty when the caller cannot see other workspace
// members. Returns 404 unless the item is completed.
func (r *AnnotationQueueItemService) GetReviews(ctx context.Context, queueID string, itemID string, opts ...option.RequestOption) (res *AnnotationQueueItemGetReviewsResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s/reviews", pathParam0, pathParam1)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodGet, path, nil, &res, opts...)
	return res, err
}

// Set the answer downstream uses for one rubric key when the item's reviewers
// disagreed. A key that already has a final can be changed even after reviewers
// come to agree. Multi-select keys take a list of category labels in values.
// final_set_by is empty for API key callers. The final is also saved as feedback
// with the key {key}.final, on the item's run or its thread's latest run.
func (r *AnnotationQueueItemService) SetFinal(ctx context.Context, queueID string, itemID string, key string, body AnnotationQueueItemSetFinalParams, opts ...option.RequestOption) (res *AnnotationQueueItemSetFinalResponse, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return nil, err
	}
	if key == "" {
		err = errors.New("missing required key parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return nil, err
	}
	pathParam2, err := requestconfig.PathParam("key", key)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s/finals/%s", pathParam0, pathParam1, pathParam2)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPut, path, body, &res, opts...)
	return res, err
}

// Replace your own answer on one rubric key and update the item's agreement. Only
// a reviewer who completed the item can edit their answer. Multi-select keys take
// a list of category labels in values; free-text keys take text in value. An empty
// body clears your answer.
func (r *AnnotationQueueItemService) SetReview(ctx context.Context, queueID string, itemID string, key string, body AnnotationQueueItemSetReviewParams, opts ...option.RequestOption) (res *AnnotationQueueItemKeyReviews, err error) {
	opts = slices.Concat(r.Options, opts)
	if queueID == "" {
		err = errors.New("missing required queue_id parameter")
		return nil, err
	}
	if itemID == "" {
		err = errors.New("missing required item_id parameter")
		return nil, err
	}
	if key == "" {
		err = errors.New("missing required key parameter")
		return nil, err
	}
	pathParam0, err := requestconfig.PathParam("queue_id", queueID)
	if err != nil {
		return nil, err
	}
	pathParam1, err := requestconfig.PathParam("item_id", itemID)
	if err != nil {
		return nil, err
	}
	pathParam2, err := requestconfig.PathParam("key", key)
	if err != nil {
		return nil, err
	}
	path := fmt.Sprintf("api/v1/platform/annotation-queues/%s/items/%s/reviews/%s", pathParam0, pathParam1, pathParam2)
	err = requestconfig.ExecuteNewRequest(ctx, http.MethodPut, path, body, &res, opts...)
	return res, err
}

type AnnotationQueueItemAgreementState string

const (
	AnnotationQueueItemAgreementStateAgreed    AnnotationQueueItemAgreementState = "agreed"
	AnnotationQueueItemAgreementStateDisagreed AnnotationQueueItemAgreementState = "disagreed"
	AnnotationQueueItemAgreementStateNone      AnnotationQueueItemAgreementState = "none"
)

func (r AnnotationQueueItemAgreementState) IsKnown() bool {
	switch r {
	case AnnotationQueueItemAgreementStateAgreed, AnnotationQueueItemAgreementStateDisagreed, AnnotationQueueItemAgreementStateNone:
		return true
	}
	return false
}

type AnnotationQueueItemAnswer struct {
	Score  float64                       `json:"score"`
	Scores []float64                     `json:"scores"`
	Value  string                        `json:"value"`
	Values []string                      `json:"values"`
	JSON   annotationQueueItemAnswerJSON `json:"-"`
}

// annotationQueueItemAnswerJSON contains the JSON metadata for the struct
// [AnnotationQueueItemAnswer]
type annotationQueueItemAnswerJSON struct {
	Score       apijson.Field
	Scores      apijson.Field
	Value       apijson.Field
	Values      apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemAnswer) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemAnswerJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemKeyReviews struct {
	Answer     AnnotationQueueItemAnswer             `json:"answer"`
	Final      AnnotationQueueItemAnswer             `json:"final"`
	FinalSetAt time.Time                             `json:"final_set_at" format:"date-time"`
	FinalSetBy string                                `json:"final_set_by"`
	HasFinal   bool                                  `json:"has_final"`
	Key        string                                `json:"key"`
	Reviews    []AnnotationQueueItemKeyReviewsReview `json:"reviews"`
	State      AnnotationQueueItemAgreementState     `json:"state"`
	JSON       annotationQueueItemKeyReviewsJSON     `json:"-"`
}

// annotationQueueItemKeyReviewsJSON contains the JSON metadata for the struct
// [AnnotationQueueItemKeyReviews]
type annotationQueueItemKeyReviewsJSON struct {
	Answer      apijson.Field
	Final       apijson.Field
	FinalSetAt  apijson.Field
	FinalSetBy  apijson.Field
	HasFinal    apijson.Field
	Key         apijson.Field
	Reviews     apijson.Field
	State       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemKeyReviews) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemKeyReviewsJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemKeyReviewsReview struct {
	Answer   AnnotationQueueItemAnswer               `json:"answer"`
	LsUserID string                                  `json:"ls_user_id"`
	JSON     annotationQueueItemKeyReviewsReviewJSON `json:"-"`
}

// annotationQueueItemKeyReviewsReviewJSON contains the JSON metadata for the
// struct [AnnotationQueueItemKeyReviewsReview]
type annotationQueueItemKeyReviewsReviewJSON struct {
	Answer      apijson.Field
	LsUserID    apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemKeyReviewsReview) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemKeyReviewsReviewJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemNewResponse struct {
	Items []AnnotationQueueItemNewResponseItem `json:"items"`
	JSON  annotationQueueItemNewResponseJSON   `json:"-"`
}

// annotationQueueItemNewResponseJSON contains the JSON metadata for the struct
// [AnnotationQueueItemNewResponse]
type annotationQueueItemNewResponseJSON struct {
	Items       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemNewResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemNewResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemNewResponseItem struct {
	ID       string                                      `json:"id"`
	AddedAt  string                                      `json:"added_at"`
	ItemType AnnotationQueueItemNewResponseItemsItemType `json:"item_type"`
	// LastReviewedTime is always present on the wire (null until reviewed).
	LastReviewedTime        string                                        `json:"last_reviewed_time"`
	ProjectID               string                                        `json:"project_id"`
	QueueID                 string                                        `json:"queue_id"`
	RunID                   string                                        `json:"run_id"`
	SourceProposedExampleID string                                        `json:"source_proposed_example_id"`
	SourceRuleID            string                                        `json:"source_rule_id" format:"uuid"`
	SourceType              AnnotationQueueItemNewResponseItemsSourceType `json:"source_type" api:"nullable"`
	StartTime               string                                        `json:"start_time"`
	ThreadID                string                                        `json:"thread_id"`
	JSON                    annotationQueueItemNewResponseItemJSON        `json:"-"`
}

// annotationQueueItemNewResponseItemJSON contains the JSON metadata for the struct
// [AnnotationQueueItemNewResponseItem]
type annotationQueueItemNewResponseItemJSON struct {
	ID                      apijson.Field
	AddedAt                 apijson.Field
	ItemType                apijson.Field
	LastReviewedTime        apijson.Field
	ProjectID               apijson.Field
	QueueID                 apijson.Field
	RunID                   apijson.Field
	SourceProposedExampleID apijson.Field
	SourceRuleID            apijson.Field
	SourceType              apijson.Field
	StartTime               apijson.Field
	ThreadID                apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *AnnotationQueueItemNewResponseItem) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemNewResponseItemJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemNewResponseItemsItemType string

const (
	AnnotationQueueItemNewResponseItemsItemTypeRun    AnnotationQueueItemNewResponseItemsItemType = "RUN"
	AnnotationQueueItemNewResponseItemsItemTypeThread AnnotationQueueItemNewResponseItemsItemType = "THREAD"
)

func (r AnnotationQueueItemNewResponseItemsItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemNewResponseItemsItemTypeRun, AnnotationQueueItemNewResponseItemsItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemNewResponseItemsSourceType string

const (
	AnnotationQueueItemNewResponseItemsSourceTypeRule      AnnotationQueueItemNewResponseItemsSourceType = "RULE"
	AnnotationQueueItemNewResponseItemsSourceTypeUi        AnnotationQueueItemNewResponseItemsSourceType = "UI"
	AnnotationQueueItemNewResponseItemsSourceTypeAPI       AnnotationQueueItemNewResponseItemsSourceType = "API"
	AnnotationQueueItemNewResponseItemsSourceTypeBulkAdd   AnnotationQueueItemNewResponseItemsSourceType = "BULK_ADD"
	AnnotationQueueItemNewResponseItemsSourceTypeFlagIssue AnnotationQueueItemNewResponseItemsSourceType = "FLAG_ISSUE"
)

func (r AnnotationQueueItemNewResponseItemsSourceType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemNewResponseItemsSourceTypeRule, AnnotationQueueItemNewResponseItemsSourceTypeUi, AnnotationQueueItemNewResponseItemsSourceTypeAPI, AnnotationQueueItemNewResponseItemsSourceTypeBulkAdd, AnnotationQueueItemNewResponseItemsSourceTypeFlagIssue:
		return true
	}
	return false
}

type AnnotationQueueItemUpdateResponse struct {
	ID       string                                    `json:"id"`
	AddedAt  string                                    `json:"added_at"`
	ItemType AnnotationQueueItemUpdateResponseItemType `json:"item_type"`
	// LastReviewedTime is always present on the wire (null until reviewed).
	LastReviewedTime        string                                      `json:"last_reviewed_time"`
	ProjectID               string                                      `json:"project_id"`
	QueueID                 string                                      `json:"queue_id"`
	RunID                   string                                      `json:"run_id"`
	SourceProposedExampleID string                                      `json:"source_proposed_example_id"`
	SourceRuleID            string                                      `json:"source_rule_id" format:"uuid"`
	SourceType              AnnotationQueueItemUpdateResponseSourceType `json:"source_type" api:"nullable"`
	StartTime               string                                      `json:"start_time"`
	ThreadID                string                                      `json:"thread_id"`
	JSON                    annotationQueueItemUpdateResponseJSON       `json:"-"`
}

// annotationQueueItemUpdateResponseJSON contains the JSON metadata for the struct
// [AnnotationQueueItemUpdateResponse]
type annotationQueueItemUpdateResponseJSON struct {
	ID                      apijson.Field
	AddedAt                 apijson.Field
	ItemType                apijson.Field
	LastReviewedTime        apijson.Field
	ProjectID               apijson.Field
	QueueID                 apijson.Field
	RunID                   apijson.Field
	SourceProposedExampleID apijson.Field
	SourceRuleID            apijson.Field
	SourceType              apijson.Field
	StartTime               apijson.Field
	ThreadID                apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *AnnotationQueueItemUpdateResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemUpdateResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemUpdateResponseItemType string

const (
	AnnotationQueueItemUpdateResponseItemTypeRun    AnnotationQueueItemUpdateResponseItemType = "RUN"
	AnnotationQueueItemUpdateResponseItemTypeThread AnnotationQueueItemUpdateResponseItemType = "THREAD"
)

func (r AnnotationQueueItemUpdateResponseItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemUpdateResponseItemTypeRun, AnnotationQueueItemUpdateResponseItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemUpdateResponseSourceType string

const (
	AnnotationQueueItemUpdateResponseSourceTypeRule      AnnotationQueueItemUpdateResponseSourceType = "RULE"
	AnnotationQueueItemUpdateResponseSourceTypeUi        AnnotationQueueItemUpdateResponseSourceType = "UI"
	AnnotationQueueItemUpdateResponseSourceTypeAPI       AnnotationQueueItemUpdateResponseSourceType = "API"
	AnnotationQueueItemUpdateResponseSourceTypeBulkAdd   AnnotationQueueItemUpdateResponseSourceType = "BULK_ADD"
	AnnotationQueueItemUpdateResponseSourceTypeFlagIssue AnnotationQueueItemUpdateResponseSourceType = "FLAG_ISSUE"
)

func (r AnnotationQueueItemUpdateResponseSourceType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemUpdateResponseSourceTypeRule, AnnotationQueueItemUpdateResponseSourceTypeUi, AnnotationQueueItemUpdateResponseSourceTypeAPI, AnnotationQueueItemUpdateResponseSourceTypeBulkAdd, AnnotationQueueItemUpdateResponseSourceTypeFlagIssue:
		return true
	}
	return false
}

type AnnotationQueueItemListResponse struct {
	ID      string `json:"id"`
	AddedAt string `json:"added_at"`
	// Whether the item's reviewers agreed across its rubric keys.
	AgreementState   AnnotationQueueItemAgreementState `json:"agreement_state"`
	AssignedTo       []string                          `json:"assigned_to"`
	CompletedBy      []string                          `json:"completed_by"`
	EffectiveAddedAt string                            `json:"effective_added_at"`
	// True while a key the reviewers disagreed on has no final answer.
	HasUnresolvedKeys bool                                    `json:"has_unresolved_keys"`
	ItemType          AnnotationQueueItemListResponseItemType `json:"item_type"`
	// The reviewers' result for each rubric key.
	KeyAgreements map[string]AnnotationQueueItemListResponseKeyAgreement `json:"key_agreements"`
	// LastReviewedTime is always present on the wire (null until reviewed).
	LastReviewedTime        string                                    `json:"last_reviewed_time"`
	ProjectID               string                                    `json:"project_id"`
	QueueID                 string                                    `json:"queue_id"`
	ReservedBy              []string                                  `json:"reserved_by"`
	RunID                   string                                    `json:"run_id"`
	SourceProposedExampleID string                                    `json:"source_proposed_example_id"`
	SourceRuleID            string                                    `json:"source_rule_id" format:"uuid"`
	SourceType              AnnotationQueueItemListResponseSourceType `json:"source_type" api:"nullable"`
	StartTime               string                                    `json:"start_time"`
	ThreadID                string                                    `json:"thread_id"`
	JSON                    annotationQueueItemListResponseJSON       `json:"-"`
}

// annotationQueueItemListResponseJSON contains the JSON metadata for the struct
// [AnnotationQueueItemListResponse]
type annotationQueueItemListResponseJSON struct {
	ID                      apijson.Field
	AddedAt                 apijson.Field
	AgreementState          apijson.Field
	AssignedTo              apijson.Field
	CompletedBy             apijson.Field
	EffectiveAddedAt        apijson.Field
	HasUnresolvedKeys       apijson.Field
	ItemType                apijson.Field
	KeyAgreements           apijson.Field
	LastReviewedTime        apijson.Field
	ProjectID               apijson.Field
	QueueID                 apijson.Field
	ReservedBy              apijson.Field
	RunID                   apijson.Field
	SourceProposedExampleID apijson.Field
	SourceRuleID            apijson.Field
	SourceType              apijson.Field
	StartTime               apijson.Field
	ThreadID                apijson.Field
	raw                     string
	ExtraFields             map[string]apijson.Field
}

func (r *AnnotationQueueItemListResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemListResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemListResponseItemType string

const (
	AnnotationQueueItemListResponseItemTypeRun    AnnotationQueueItemListResponseItemType = "RUN"
	AnnotationQueueItemListResponseItemTypeThread AnnotationQueueItemListResponseItemType = "THREAD"
)

func (r AnnotationQueueItemListResponseItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListResponseItemTypeRun, AnnotationQueueItemListResponseItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemListResponseKeyAgreement struct {
	Answer   AnnotationQueueItemAnswer                       `json:"answer"`
	HasFinal bool                                            `json:"has_final"`
	State    AnnotationQueueItemAgreementState               `json:"state"`
	JSON     annotationQueueItemListResponseKeyAgreementJSON `json:"-"`
}

// annotationQueueItemListResponseKeyAgreementJSON contains the JSON metadata for
// the struct [AnnotationQueueItemListResponseKeyAgreement]
type annotationQueueItemListResponseKeyAgreementJSON struct {
	Answer      apijson.Field
	HasFinal    apijson.Field
	State       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemListResponseKeyAgreement) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemListResponseKeyAgreementJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemListResponseSourceType string

const (
	AnnotationQueueItemListResponseSourceTypeRule      AnnotationQueueItemListResponseSourceType = "RULE"
	AnnotationQueueItemListResponseSourceTypeUi        AnnotationQueueItemListResponseSourceType = "UI"
	AnnotationQueueItemListResponseSourceTypeAPI       AnnotationQueueItemListResponseSourceType = "API"
	AnnotationQueueItemListResponseSourceTypeBulkAdd   AnnotationQueueItemListResponseSourceType = "BULK_ADD"
	AnnotationQueueItemListResponseSourceTypeFlagIssue AnnotationQueueItemListResponseSourceType = "FLAG_ISSUE"
)

func (r AnnotationQueueItemListResponseSourceType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListResponseSourceTypeRule, AnnotationQueueItemListResponseSourceTypeUi, AnnotationQueueItemListResponseSourceTypeAPI, AnnotationQueueItemListResponseSourceTypeBulkAdd, AnnotationQueueItemListResponseSourceTypeFlagIssue:
		return true
	}
	return false
}

type AnnotationQueueItemNewStatusResponse struct {
	IsArchived      bool                                       `json:"is_archived"`
	OverrideAddedAt string                                     `json:"override_added_at"`
	QueueItemID     string                                     `json:"queue_item_id"`
	Status          AnnotationQueueItemNewStatusResponseStatus `json:"status"`
	JSON            annotationQueueItemNewStatusResponseJSON   `json:"-"`
}

// annotationQueueItemNewStatusResponseJSON contains the JSON metadata for the
// struct [AnnotationQueueItemNewStatusResponse]
type annotationQueueItemNewStatusResponseJSON struct {
	IsArchived      apijson.Field
	OverrideAddedAt apijson.Field
	QueueItemID     apijson.Field
	Status          apijson.Field
	raw             string
	ExtraFields     map[string]apijson.Field
}

func (r *AnnotationQueueItemNewStatusResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemNewStatusResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemNewStatusResponseStatus string

const (
	AnnotationQueueItemNewStatusResponseStatusViewed    AnnotationQueueItemNewStatusResponseStatus = "viewed"
	AnnotationQueueItemNewStatusResponseStatusCompleted AnnotationQueueItemNewStatusResponseStatus = "completed"
)

func (r AnnotationQueueItemNewStatusResponseStatus) IsKnown() bool {
	switch r {
	case AnnotationQueueItemNewStatusResponseStatusViewed, AnnotationQueueItemNewStatusResponseStatusCompleted:
		return true
	}
	return false
}

type AnnotationQueueItemDeleteAllResponse map[string]string

type AnnotationQueueItemGetCountResponse struct {
	Count int64                                   `json:"count"`
	JSON  annotationQueueItemGetCountResponseJSON `json:"-"`
}

// annotationQueueItemGetCountResponseJSON contains the JSON metadata for the
// struct [AnnotationQueueItemGetCountResponse]
type annotationQueueItemGetCountResponseJSON struct {
	Count       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemGetCountResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemGetCountResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemGetPlacementResponse struct {
	// Cursor for the items list with status=archived and, when has_unresolved_keys is
	// true, agreement=disagreed&has_unresolved_keys=true, otherwise
	// has_unresolved_keys=false. Null opens the first page.
	AgreementCursor string `json:"agreement_cursor" api:"nullable"`
	Cursor          string `json:"cursor"`
	// Whether an archived item has a disagreed rubric key with no final answer.
	// Omitted unless the item is archived and multi-reviewer queues are on.
	HasUnresolvedKeys bool                                            `json:"has_unresolved_keys"`
	ItemType          AnnotationQueueItemGetPlacementResponseItemType `json:"item_type"`
	Position          int64                                           `json:"position"`
	Section           AnnotationQueueItemGetPlacementResponseSection  `json:"section"`
	// For an item in needs_others_review, the cursor that opens it in
	// waiting_on_others instead, for clients that show that list in its place. Null
	// opens the first page; null for every other section.
	WaitingOnOthersCursor string                                      `json:"waiting_on_others_cursor" api:"nullable"`
	JSON                  annotationQueueItemGetPlacementResponseJSON `json:"-"`
}

// annotationQueueItemGetPlacementResponseJSON contains the JSON metadata for the
// struct [AnnotationQueueItemGetPlacementResponse]
type annotationQueueItemGetPlacementResponseJSON struct {
	AgreementCursor       apijson.Field
	Cursor                apijson.Field
	HasUnresolvedKeys     apijson.Field
	ItemType              apijson.Field
	Position              apijson.Field
	Section               apijson.Field
	WaitingOnOthersCursor apijson.Field
	raw                   string
	ExtraFields           map[string]apijson.Field
}

func (r *AnnotationQueueItemGetPlacementResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemGetPlacementResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemGetPlacementResponseItemType string

const (
	AnnotationQueueItemGetPlacementResponseItemTypeRun    AnnotationQueueItemGetPlacementResponseItemType = "RUN"
	AnnotationQueueItemGetPlacementResponseItemTypeThread AnnotationQueueItemGetPlacementResponseItemType = "THREAD"
)

func (r AnnotationQueueItemGetPlacementResponseItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemGetPlacementResponseItemTypeRun, AnnotationQueueItemGetPlacementResponseItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemGetPlacementResponseSection string

const (
	AnnotationQueueItemGetPlacementResponseSectionNeedsMyReview     AnnotationQueueItemGetPlacementResponseSection = "needs_my_review"
	AnnotationQueueItemGetPlacementResponseSectionNeedsOthersReview AnnotationQueueItemGetPlacementResponseSection = "needs_others_review"
	AnnotationQueueItemGetPlacementResponseSectionWaitingOnOthers   AnnotationQueueItemGetPlacementResponseSection = "waiting_on_others"
	AnnotationQueueItemGetPlacementResponseSectionArchived          AnnotationQueueItemGetPlacementResponseSection = "archived"
)

func (r AnnotationQueueItemGetPlacementResponseSection) IsKnown() bool {
	switch r {
	case AnnotationQueueItemGetPlacementResponseSectionNeedsMyReview, AnnotationQueueItemGetPlacementResponseSectionNeedsOthersReview, AnnotationQueueItemGetPlacementResponseSectionWaitingOnOthers, AnnotationQueueItemGetPlacementResponseSectionArchived:
		return true
	}
	return false
}

type AnnotationQueueItemGetReviewsResponse struct {
	Keys      []AnnotationQueueItemKeyReviews                 `json:"keys"`
	Reviewers []AnnotationQueueItemGetReviewsResponseReviewer `json:"reviewers"`
	JSON      annotationQueueItemGetReviewsResponseJSON       `json:"-"`
}

// annotationQueueItemGetReviewsResponseJSON contains the JSON metadata for the
// struct [AnnotationQueueItemGetReviewsResponse]
type annotationQueueItemGetReviewsResponseJSON struct {
	Keys        apijson.Field
	Reviewers   apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemGetReviewsResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemGetReviewsResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemGetReviewsResponseReviewer struct {
	CompletedAt time.Time                                         `json:"completed_at" format:"date-time"`
	Email       string                                            `json:"email"`
	IdentityID  string                                            `json:"identity_id"`
	LsUserID    string                                            `json:"ls_user_id"`
	Name        string                                            `json:"name"`
	JSON        annotationQueueItemGetReviewsResponseReviewerJSON `json:"-"`
}

// annotationQueueItemGetReviewsResponseReviewerJSON contains the JSON metadata for
// the struct [AnnotationQueueItemGetReviewsResponseReviewer]
type annotationQueueItemGetReviewsResponseReviewerJSON struct {
	CompletedAt apijson.Field
	Email       apijson.Field
	IdentityID  apijson.Field
	LsUserID    apijson.Field
	Name        apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemGetReviewsResponseReviewer) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemGetReviewsResponseReviewerJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemSetFinalResponse struct {
	Answer     AnnotationQueueItemAnswer               `json:"answer"`
	Final      AnnotationQueueItemAnswer               `json:"final"`
	FinalSetAt time.Time                               `json:"final_set_at" format:"date-time"`
	FinalSetBy string                                  `json:"final_set_by"`
	HasFinal   bool                                    `json:"has_final"`
	Key        string                                  `json:"key"`
	State      AnnotationQueueItemAgreementState       `json:"state"`
	JSON       annotationQueueItemSetFinalResponseJSON `json:"-"`
}

// annotationQueueItemSetFinalResponseJSON contains the JSON metadata for the
// struct [AnnotationQueueItemSetFinalResponse]
type annotationQueueItemSetFinalResponseJSON struct {
	Answer      apijson.Field
	Final       apijson.Field
	FinalSetAt  apijson.Field
	FinalSetBy  apijson.Field
	HasFinal    apijson.Field
	Key         apijson.Field
	State       apijson.Field
	raw         string
	ExtraFields map[string]apijson.Field
}

func (r *AnnotationQueueItemSetFinalResponse) UnmarshalJSON(data []byte) (err error) {
	return apijson.UnmarshalRoot(data, r)
}

func (r annotationQueueItemSetFinalResponseJSON) RawJSON() string {
	return r.raw
}

type AnnotationQueueItemNewParams struct {
	// Defaults to false. When true, upgrade the traces of added runs from base to
	// extended retention. Thread items are not upgraded.
	ExtendTraceRetention param.Field[bool]                               `query:"extend_trace_retention"`
	Items                param.Field[[]AnnotationQueueItemNewParamsItem] `json:"items"`
}

func (r AnnotationQueueItemNewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

// URLQuery serializes [AnnotationQueueItemNewParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueItemNewParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

type AnnotationQueueItemNewParamsItem struct {
	ItemType  param.Field[AnnotationQueueItemNewParamsItemsItemType] `json:"item_type"`
	ProjectID param.Field[string]                                    `json:"project_id"`
	// RUN fields
	RunID param.Field[string] `json:"run_id"`
	// SessionID is an alias for project_id.
	SessionID param.Field[string] `json:"session_id"`
	// SourceProposedExampleID links the queue item to the suggested example it was
	// created from, when applicable.
	SourceProposedExampleID param.Field[string]    `json:"source_proposed_example_id"`
	StartTime               param.Field[time.Time] `json:"start_time" format:"date-time"`
	ThreadID                param.Field[string]    `json:"thread_id"`
}

func (r AnnotationQueueItemNewParamsItem) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueItemNewParamsItemsItemType string

const (
	AnnotationQueueItemNewParamsItemsItemTypeRun    AnnotationQueueItemNewParamsItemsItemType = "RUN"
	AnnotationQueueItemNewParamsItemsItemTypeThread AnnotationQueueItemNewParamsItemsItemType = "THREAD"
)

func (r AnnotationQueueItemNewParamsItemsItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemNewParamsItemsItemTypeRun, AnnotationQueueItemNewParamsItemsItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemUpdateParams struct {
	AddedAt          param.Field[time.Time] `json:"added_at" format:"date-time"`
	LastReviewedTime param.Field[time.Time] `json:"last_reviewed_time" format:"date-time"`
}

func (r AnnotationQueueItemUpdateParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueItemListParams struct {
	// Review section: open, waiting_on_others, needs_my_review, needs_others_review,
	// or archived
	Status param.Field[AnnotationQueueItemListParamsStatus] `query:"status" api:"required"`
	// Only completed items whose reviewers disagreed on at least one rubric key.
	// Returns 501 unless multi-reviewer queues are on for the workspace. Requires
	// status=archived
	Agreement param.Field[AnnotationQueueItemListParamsAgreement] `query:"agreement"`
	// Opaque pagination cursor
	Cursor param.Field[string] `query:"cursor"`
	// Pagination direction. backward without a cursor starts from the end of the list
	Direction param.Field[AnnotationQueueItemListParamsDirection] `query:"direction"`
	// true: only completed items with a disagreed rubric key that has no final answer.
	// false: every other completed item. Returns 501 unless multi-reviewer queues are
	// on for the workspace. Requires status=archived
	HasUnresolvedKeys param.Field[bool] `query:"has_unresolved_keys"`
	// Filter to RUN or THREAD
	ItemType param.Field[AnnotationQueueItemListParamsItemType] `query:"item_type"`
	// Only items whose trace start time is at or before this timestamp. Omit or send
	// the zero time for no bound
	MaxStartTime param.Field[time.Time] `query:"max_start_time" format:"date-time"`
	// Only items whose trace start time is at or after this timestamp. Omit or send
	// the zero time for no bound
	MinStartTime param.Field[time.Time] `query:"min_start_time" format:"date-time"`
	// Page size (max 100)
	PageSize param.Field[int64] `query:"page_size"`
	// Only items added by this automation rule
	SourceRuleID param.Field[string] `query:"source_rule_id" format:"uuid"`
}

// URLQuery serializes [AnnotationQueueItemListParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueItemListParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Review section: open, waiting_on_others, needs_my_review, needs_others_review,
// or archived
type AnnotationQueueItemListParamsStatus string

const (
	AnnotationQueueItemListParamsStatusOpen              AnnotationQueueItemListParamsStatus = "open"
	AnnotationQueueItemListParamsStatusWaitingOnOthers   AnnotationQueueItemListParamsStatus = "waiting_on_others"
	AnnotationQueueItemListParamsStatusNeedsMyReview     AnnotationQueueItemListParamsStatus = "needs_my_review"
	AnnotationQueueItemListParamsStatusNeedsOthersReview AnnotationQueueItemListParamsStatus = "needs_others_review"
	AnnotationQueueItemListParamsStatusArchived          AnnotationQueueItemListParamsStatus = "archived"
)

func (r AnnotationQueueItemListParamsStatus) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListParamsStatusOpen, AnnotationQueueItemListParamsStatusWaitingOnOthers, AnnotationQueueItemListParamsStatusNeedsMyReview, AnnotationQueueItemListParamsStatusNeedsOthersReview, AnnotationQueueItemListParamsStatusArchived:
		return true
	}
	return false
}

// Only completed items whose reviewers disagreed on at least one rubric key.
// Returns 501 unless multi-reviewer queues are on for the workspace. Requires
// status=archived
type AnnotationQueueItemListParamsAgreement string

const (
	AnnotationQueueItemListParamsAgreementDisagreed AnnotationQueueItemListParamsAgreement = "disagreed"
)

func (r AnnotationQueueItemListParamsAgreement) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListParamsAgreementDisagreed:
		return true
	}
	return false
}

// Pagination direction. backward without a cursor starts from the end of the list
type AnnotationQueueItemListParamsDirection string

const (
	AnnotationQueueItemListParamsDirectionForward  AnnotationQueueItemListParamsDirection = "forward"
	AnnotationQueueItemListParamsDirectionBackward AnnotationQueueItemListParamsDirection = "backward"
)

func (r AnnotationQueueItemListParamsDirection) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListParamsDirectionForward, AnnotationQueueItemListParamsDirectionBackward:
		return true
	}
	return false
}

// Filter to RUN or THREAD
type AnnotationQueueItemListParamsItemType string

const (
	AnnotationQueueItemListParamsItemTypeRun    AnnotationQueueItemListParamsItemType = "RUN"
	AnnotationQueueItemListParamsItemTypeThread AnnotationQueueItemListParamsItemType = "THREAD"
)

func (r AnnotationQueueItemListParamsItemType) IsKnown() bool {
	switch r {
	case AnnotationQueueItemListParamsItemTypeRun, AnnotationQueueItemListParamsItemTypeThread:
		return true
	}
	return false
}

type AnnotationQueueItemNewStatusParams struct {
	OverrideAddedAt param.Field[string]                                   `json:"override_added_at"`
	Status          param.Field[AnnotationQueueItemNewStatusParamsStatus] `json:"status"`
}

func (r AnnotationQueueItemNewStatusParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueItemNewStatusParamsStatus string

const (
	AnnotationQueueItemNewStatusParamsStatusViewed    AnnotationQueueItemNewStatusParamsStatus = "viewed"
	AnnotationQueueItemNewStatusParamsStatusCompleted AnnotationQueueItemNewStatusParamsStatus = "completed"
)

func (r AnnotationQueueItemNewStatusParamsStatus) IsKnown() bool {
	switch r {
	case AnnotationQueueItemNewStatusParamsStatusViewed, AnnotationQueueItemNewStatusParamsStatusCompleted:
		return true
	}
	return false
}

type AnnotationQueueItemDeleteAllParams struct {
	ItemIDs param.Field[[]string] `json:"item_ids"`
	RunIDs  param.Field[[]string] `json:"run_ids"`
}

func (r AnnotationQueueItemDeleteAllParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueItemGetCountParams struct {
	// Count bucket: open, all (the same open items, kept for existing callers),
	// waiting_on_others, needs_my_review, needs_others_review, or archived.
	Status param.Field[string] `query:"status" api:"required"`
	// Count only completed items whose reviewers disagreed on at least one rubric key.
	// Returns 501 unless multi-reviewer queues are on for the workspace. Requires
	// status=archived
	Agreement param.Field[AnnotationQueueItemGetCountParamsAgreement] `query:"agreement"`
	// Archived strictly before this time. Only used when status=archived
	EndTime param.Field[string] `query:"end_time"`
	// true: count only completed items with a disagreed rubric key that has no final
	// answer. false: count every other completed item. Returns 501 unless
	// multi-reviewer queues are on for the workspace. Requires status=archived
	HasUnresolvedKeys param.Field[bool] `query:"has_unresolved_keys"`
	// Trace started at or before this time
	MaxStartTime param.Field[time.Time] `query:"max_start_time" format:"date-time"`
	// Trace started at or after this time
	MinStartTime param.Field[time.Time] `query:"min_start_time" format:"date-time"`
	// Only items added by this automation rule
	SourceRuleID param.Field[string] `query:"source_rule_id" format:"uuid"`
	// Archived strictly after this time. Only used when status=archived
	StartTime param.Field[string] `query:"start_time"`
}

// URLQuery serializes [AnnotationQueueItemGetCountParams]'s query parameters as
// `url.Values`.
func (r AnnotationQueueItemGetCountParams) URLQuery() (v url.Values) {
	return apiquery.MarshalWithSettings(r, apiquery.QuerySettings{
		ArrayFormat:  apiquery.ArrayQueryFormatRepeat,
		NestedFormat: apiquery.NestedQueryFormatBrackets,
	})
}

// Count only completed items whose reviewers disagreed on at least one rubric key.
// Returns 501 unless multi-reviewer queues are on for the workspace. Requires
// status=archived
type AnnotationQueueItemGetCountParamsAgreement string

const (
	AnnotationQueueItemGetCountParamsAgreementDisagreed AnnotationQueueItemGetCountParamsAgreement = "disagreed"
)

func (r AnnotationQueueItemGetCountParamsAgreement) IsKnown() bool {
	switch r {
	case AnnotationQueueItemGetCountParamsAgreementDisagreed:
		return true
	}
	return false
}

type AnnotationQueueItemSetFinalParams struct {
	Score  param.Field[float64]  `json:"score"`
	Value  param.Field[string]   `json:"value"`
	Values param.Field[[]string] `json:"values"`
}

func (r AnnotationQueueItemSetFinalParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}

type AnnotationQueueItemSetReviewParams struct {
	Score  param.Field[float64]  `json:"score"`
	Value  param.Field[string]   `json:"value"`
	Values param.Field[[]string] `json:"values"`
}

func (r AnnotationQueueItemSetReviewParams) MarshalJSON() (data []byte, err error) {
	return apijson.MarshalRoot(r)
}
