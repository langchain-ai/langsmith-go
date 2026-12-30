package mda

// Port of crates/mda/src/langsmith/crons.rs, and of the managed-cron sweep in
// crates/mda/src/deploy/mod.rs. These calls go to the deployed Agent Server,
// not the host backend, as the workspace (see Client.RequestAgentServer).

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
)

const cronSearchPageSize = 100

// SearchManagedCrons returns every cron on a deployed Agent Server, all pages
// flattened into one list.
func (c *Client) SearchManagedCrons(ctx context.Context, deploymentURL string) ([]any, error) {
	base := strings.TrimRight(deploymentURL, "/")
	all := []any{}
	for {
		payload := map[string]any{
			"limit":      cronSearchPageSize,
			"offset":     len(all),
			"sort_by":    "created_at",
			"sort_order": "asc",
		}
		response, err := c.RequestAgentServer(ctx, base, http.MethodPost, "/runs/crons/search", nil, payload)
		if err != nil {
			return nil, err
		}
		page, ok := response.([]any)
		if !ok {
			object, _ := response.(map[string]any)
			if page, ok = object["items"].([]any); !ok {
				return nil, errors.New("unexpected cron search response shape")
			}
		}
		all = append(all, page...)
		if len(page) < cronSearchPageSize {
			return all, nil
		}
	}
}

// CreateCron creates a stateless cron, which runs on a new thread each time.
func (c *Client) CreateCron(ctx context.Context, deploymentURL string, payload any) (any, error) {
	return c.RequestAgentServer(ctx, strings.TrimRight(deploymentURL, "/"), http.MethodPost, "/runs/crons", nil, payload)
}

// CreateThreadCron creates a cron bound to an existing, persistent thread.
func (c *Client) CreateThreadCron(ctx context.Context, deploymentURL, threadID string, payload any) (any, error) {
	return c.RequestAgentServer(ctx, strings.TrimRight(deploymentURL, "/"), http.MethodPost, "/threads/"+threadID+"/runs/crons", nil, payload)
}

// DeleteCron deletes a cron by ID.
func (c *Client) DeleteCron(ctx context.Context, deploymentURL, cronID string) error {
	_, err := c.RequestAgentServer(ctx, strings.TrimRight(deploymentURL, "/"), http.MethodDelete, "/runs/crons/"+cronID, nil, nil)
	return err
}

// deleteManagedCrons deletes every MDA-owned cron on a deployment's Agent
// Server, deploy and runtime schedules alike: host teardown is delayed, so
// they would otherwise keep firing. It returns how many were deleted.
func deleteManagedCrons(ctx context.Context, c *Client, deploymentURL string) (int, error) {
	return deleteScheduleCrons(ctx, c, deploymentURL, false)
}

// managedCronIDs is the IDs of the crons MDA owns. With deployOnly it is only
// those a deploy created: the ones marked so, and the ones from before the
// marker existed, which name their schedule. Schedules the agent created at
// runtime are left out.
func managedCronIDs(crons []any, deployOnly bool) []string {
	var ids []string
	for _, item := range crons {
		cron, _ := item.(map[string]any)
		metadata, _ := cron["metadata"].(map[string]any)
		if metadata["mda_managed"] != true {
			continue
		}
		if deployOnly && metadata["mda_managed_by"] != "deploy" {
			if _, marked := metadata["mda_managed_by"]; marked {
				continue
			}
			if schedule, _ := metadata["mda_schedule"].(string); schedule == "" {
				continue
			}
		}
		if id, ok := cron["cron_id"].(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// poorwillScheduleAPI is the poorwill /schedules & /threads calls made when
// reconciling or tearing down schedules on a sandbox deployment.
type poorwillScheduleAPI interface {
	ListPoorwillSchedules(ctx context.Context, deploymentURL string) ([]any, error)
	EnsurePoorwillThread(ctx context.Context, deploymentURL, threadID string) error
	CreatePoorwillSchedule(ctx context.Context, deploymentURL string, payload any) (any, error)
	DeletePoorwillSchedule(ctx context.Context, deploymentURL, scheduleID string) error
}

// ListPoorwillSchedules returns every schedule on a poorwill deployment,
// following next_cursor until exhausted.
func (c *Client) ListPoorwillSchedules(ctx context.Context, deploymentURL string) ([]any, error) {
	base := strings.TrimRight(deploymentURL, "/")
	all := []any{}
	cursor := ""
	for {
		params := []Param{{Key: "page_size", Value: strconv.Itoa(cronSearchPageSize)}}
		if cursor != "" {
			params = append(params, Param{Key: "cursor", Value: cursor})
		}
		response, err := c.RequestAgentServer(ctx, base, http.MethodGet, "/schedules", params, nil)
		if err != nil {
			return nil, err
		}
		object, ok := response.(map[string]any)
		if !ok {
			return nil, errors.New("unexpected schedules list response shape")
		}
		items, ok := object["items"].([]any)
		if !ok {
			return nil, errors.New("unexpected schedules list response shape")
		}
		all = append(all, items...)
		next, _ := object["next_cursor"].(string)
		if next == "" {
			return all, nil
		}
		cursor = next
	}
}

// EnsurePoorwillThread creates threadID on a poorwill deployment if it does
// not already exist (409 Conflict is treated as already present).
func (c *Client) EnsurePoorwillThread(ctx context.Context, deploymentURL, threadID string) error {
	base := strings.TrimRight(deploymentURL, "/")
	_, err := c.RequestAgentServer(ctx, base, http.MethodPost, "/threads", nil, map[string]any{"id": threadID})
	if err != nil {
		var apiErr *APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict {
			return nil
		}
		return err
	}
	return nil
}

// CreatePoorwillSchedule creates a schedule via POST /schedules on poorwill.
func (c *Client) CreatePoorwillSchedule(ctx context.Context, deploymentURL string, payload any) (any, error) {
	return c.RequestAgentServer(ctx, strings.TrimRight(deploymentURL, "/"), http.MethodPost, "/schedules", nil, payload)
}

// DeletePoorwillSchedule deletes a schedule via DELETE /schedules/{id} on poorwill.
func (c *Client) DeletePoorwillSchedule(ctx context.Context, deploymentURL, scheduleID string) error {
	_, err := c.RequestAgentServer(ctx, strings.TrimRight(deploymentURL, "/"), http.MethodDelete, "/schedules/"+scheduleID, nil, nil)
	return err
}

// managedPoorwillScheduleIDs selects MDA-owned schedules from poorwill's
// flat-string metadata (`mda_managed: "true"`).
func managedPoorwillScheduleIDs(schedules []any, deployOnly bool) []string {
	var ids []string
	for _, item := range schedules {
		sched, _ := item.(map[string]any)
		metadata, _ := sched["metadata"].(map[string]any)
		if metadata["mda_managed"] != "true" {
			continue
		}
		if deployOnly && metadata["mda_managed_by"] != "deploy" {
			if _, marked := metadata["mda_managed_by"]; marked {
				continue
			}
			if schedule, _ := metadata["mda_schedule"].(string); schedule == "" {
				continue
			}
		}
		if id, ok := sched["id"].(string); ok && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// poorwillScheduleRequest turns a compiled schedule entry into poorwill's
// POST /schedules body with flat-string metadata.
func poorwillScheduleRequest(name string, cron *OrderedObject) (threadID string, payload *OrderedObject, err error) {
	if cron == nil {
		return "", nil, fmt.Errorf("schedule '%s' did not compile to an object", name)
	}
	rawThread, _ := cron.Get("thread_id")
	var ok bool
	if threadID, ok = rawThread.(string); !ok || strings.TrimSpace(threadID) == "" {
		return "", nil, fmt.Errorf("schedule '%s' requires a persistent thread_id on a sandbox deployment", name)
	}
	rawCron, _ := cron.Get("schedule")
	cronExpr, ok := rawCron.(string)
	if !ok || cronExpr == "" {
		return "", nil, fmt.Errorf("schedule '%s' is missing cron expression", name)
	}
	rawInput, _ := cron.Get("input")
	inputObj, ok := rawInput.(*OrderedObject)
	if !ok || inputObj == nil {
		return "", nil, fmt.Errorf("schedule '%s' input must be an object", name)
	}
	messages, _ := inputObj.Get("messages")

	eventMeta := NewOrderedObject()
	if rawContext, has := cron.Get("context"); has {
		if ctxObj, ok := rawContext.(*OrderedObject); ok && ctxObj != nil {
			authored := NewOrderedObject()
			for _, key := range ctxObj.Keys() {
				value, _ := ctxObj.Get(key)
				if key == "mda_schedule" {
					encoded, err := serdeJSONCompact(value)
					if err != nil {
						return "", nil, err
					}
					eventMeta.Set("mda_schedule", encoded)
				} else {
					authored.Set(key, value)
				}
			}
			if len(authored.Keys()) > 0 {
				encoded, err := serdeJSONCompact(authored)
				if err != nil {
					return "", nil, err
				}
				eventMeta.Set("mda_context", encoded)
			}
		}
	}

	event := NewOrderedObject()
	event.Set("type", "user.message")
	event.Set("messages", messages)
	if len(eventMeta.Keys()) > 0 {
		event.Set("metadata", eventMeta)
	}

	payload = NewOrderedObject()
	payload.Set("cron", cronExpr)
	if tz, has := cron.Get("timezone"); has {
		if tzText, ok := tz.(string); ok && tzText != "" {
			payload.Set("timezone", tzText)
		}
	}
	payload.Set("thread_id", threadID)
	payload.Set("event", event)
	payload.Set("metadata", orderedObjectOf("mda_managed", "true", "mda_managed_by", "deploy", "mda_schedule", name))
	return threadID, payload, nil
}

func deletePoorwillSchedules(ctx context.Context, client poorwillScheduleAPI, deploymentURL string, deployOnly bool) (int, error) {
	existing, err := client.ListPoorwillSchedules(ctx, deploymentURL)
	if err != nil {
		return 0, fmt.Errorf("failed to list existing managed schedules: %w", err)
	}
	stale := managedPoorwillScheduleIDs(existing, deployOnly)
	for _, scheduleID := range stale {
		if err := client.DeletePoorwillSchedule(ctx, deploymentURL, scheduleID); err != nil {
			return 0, fmt.Errorf("failed to delete existing schedule %s: %w", scheduleID, err)
		}
	}
	return len(stale), nil
}

func deleteManagedPoorwillSchedules(ctx context.Context, c *Client, deploymentURL string) (int, error) {
	return deletePoorwillSchedules(ctx, c, deploymentURL, false)
}

func reconcilePoorwillSchedulesAtURL(ctx context.Context, client poorwillScheduleAPI, deploymentURL string, scheduleCrons ScheduleCrons) (int, error) {
	stale, err := deletePoorwillSchedules(ctx, client, deploymentURL, true)
	if err != nil {
		return 0, err
	}
	for _, name := range scheduleCrons.Names() {
		threadID, payload, err := poorwillScheduleRequest(name, scheduleCrons[name])
		if err != nil {
			return 0, fmt.Errorf("failed to build schedule '%s': %w", name, err)
		}
		if err := client.EnsurePoorwillThread(ctx, deploymentURL, threadID); err != nil {
			return 0, fmt.Errorf("failed to ensure thread for schedule '%s': %w", name, err)
		}
		if _, err := client.CreatePoorwillSchedule(ctx, deploymentURL, payload); err != nil {
			return 0, fmt.Errorf("failed to create schedule '%s': %w", name, err)
		}
	}
	return stale, nil
}
