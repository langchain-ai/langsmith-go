package mda

// Port of crates/mda/src/langsmith/crons.rs, and of the managed-cron sweep in
// crates/mda/src/deploy/mod.rs. These calls go to the deployed Agent Server,
// not the host backend, as the workspace (see Client.RequestAgentServer).

import (
	"context"
	"errors"
	"net/http"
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
