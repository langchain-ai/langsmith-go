package mda

// Port of crates/mda/src/langsmith/sandboxes.rs, snapshots.rs and
// registries.rs: the managed sandboxes a deployment's runtime created, the
// builder sandboxes and snapshots of a recipe bake, and the deployment's
// private image registry.
//
// Sandboxes carry no deployment reference of their own, so attribution rides
// on the name: the runtimes name every sandbox they create
// `{deployment}--{digest}`, and teardown matches on that prefix. Calls go to
// the platform API, not the host backend.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// sandboxPageSize is the page size for sandbox and snapshot listing. The API
// defaults to 50 and reports no total, so pagination runs until a short page
// comes back.
const sandboxPageSize = 100

// sandboxStatusDeleting is the status of a sandbox LangSmith is already
// tearing down.
const sandboxStatusDeleting = "deleting"

// SandboxSummary is a sandbox as the list endpoint returns it.
type SandboxSummary struct {
	// Name is the display name, which is also the delete key.
	Name string `json:"name"`
	// Status is provisioning, ready, failed, stopped or deleting.
	Status string `json:"status"`
	// DataplaneURL is where commands and uploads for this sandbox go, "" when
	// the response named none.
	DataplaneURL string `json:"dataplane_url"`
	// ID is the sandbox UUID, "" when the response named none.
	ID string `json:"id"`
}

// SandboxBatchDelete is the outcome of a batch delete: LangSmith reports
// per-name results rather than failing the whole request.
type SandboxBatchDelete struct {
	// Deleted are the names LangSmith accepted for deletion.
	Deleted []string `json:"deleted"`
	// Skipped are the names LangSmith declined, with its reason.
	Skipped []SandboxSkipped `json:"skipped"`
}

// SandboxSkipped is a sandbox the batch delete did not remove.
type SandboxSkipped struct {
	Name string `json:"name"`
	// Reason is LangSmith's explanation, "" when it supplied none.
	Reason string `json:"reason"`
}

func listPageParams(nameContains string, offset int) []Param {
	return []Param{
		{Key: "name_contains", Value: nameContains},
		{Key: "limit", Value: strconv.Itoa(sandboxPageSize)},
		{Key: "offset", Value: strconv.Itoa(offset)},
	}
}

// ListSandboxesWithPrefix lists sandboxes whose name starts with prefix,
// excluding ones already being deleted.
//
// The API filter is name_contains (a substring match), so results are narrowed
// server-side and then re-checked as a true prefix locally; otherwise a
// deployment would adopt sandboxes that merely mention its name.
func (c *Client) ListSandboxesWithPrefix(ctx context.Context, prefix string) ([]SandboxSummary, error) {
	var found []SandboxSummary
	for offset := 0; ; {
		value, err := c.Request(ctx, c.platformAPIURL, http.MethodGet, pathSandboxBoxes, listPageParams(prefix, offset), nil)
		if err != nil {
			return nil, err
		}
		if value == nil {
			break
		}
		var page struct {
			Sandboxes []SandboxSummary `json:"sandboxes"`
		}
		if err := decodeInto(value, &page); err != nil {
			return nil, fmt.Errorf("failed to decode the sandbox list response: %w", err)
		}
		for _, sandbox := range page.Sandboxes {
			if strings.HasPrefix(sandbox.Name, prefix) && sandbox.Status != sandboxStatusDeleting {
				found = append(found, sandbox)
			}
		}
		if len(page.Sandboxes) < sandboxPageSize {
			break
		}
		offset += len(page.Sandboxes)
	}
	return found, nil
}

// BatchDeleteSandboxes deletes sandboxes by name in one request.
//
// LangSmith reports per-name results instead of failing outright, so a sandbox
// that vanished between listing and deleting is reported as skipped rather
// than erroring the teardown.
func (c *Client) BatchDeleteSandboxes(ctx context.Context, names []string) (SandboxBatchDelete, error) {
	var outcome SandboxBatchDelete
	if len(names) == 0 {
		return outcome, nil
	}
	value, err := c.Request(ctx, c.platformAPIURL, http.MethodPost, pathSandboxBoxesBatchDelete, nil, map[string]any{"names": names})
	if err != nil || value == nil {
		return outcome, err
	}
	if err := decodeInto(value, &outcome); err != nil {
		return SandboxBatchDelete{}, fmt.Errorf("failed to decode the sandbox batch-delete response: %w", err)
	}
	return outcome, nil
}

// SnapshotSummary is a snapshot as the list and get endpoints return it.
type SnapshotSummary struct {
	// ID is the snapshot UUID.
	ID string `json:"id"`
	// Name is "" when the snapshot has none. Recipe snapshots use
	// `{deployment}--setup-{digest}`.
	Name string `json:"name"`
	// Status is building, ready, failed, ...
	Status string `json:"status"`
	// Tags are the tags Host assigned. A snapshot built from a Docker image
	// inherits the image's tag rather than `latest`, which decides how the
	// runtime must reference the recipe (recipeSnapshotReference).
	Tags []string `json:"tags"`
}

// SnapshotDelete is the result of deleting a sandbox snapshot.
type SnapshotDelete int

const (
	// SnapshotDeleted: the snapshot was removed.
	SnapshotDeleted SnapshotDelete = iota
	// SnapshotMissing: the snapshot was already gone (HTTP 404).
	SnapshotMissing
	// SnapshotInUse: LangSmith refused because one or more sandboxes still
	// clone it (HTTP 409).
	SnapshotInUse
)

// ListSnapshotsWithPrefix lists snapshots whose name contains prefix, then
// keeps the prefix matches.
func (c *Client) ListSnapshotsWithPrefix(ctx context.Context, prefix string) ([]SnapshotSummary, error) {
	var found []SnapshotSummary
	for offset := 0; ; {
		value, err := c.Request(ctx, c.platformAPIURL, http.MethodGet, pathSandboxSnapshots, listPageParams(prefix, offset), nil)
		if err != nil {
			return nil, err
		}
		if value == nil {
			break
		}
		var page struct {
			Snapshots []SnapshotSummary `json:"snapshots"`
		}
		if err := decodeInto(value, &page); err != nil {
			return nil, fmt.Errorf("failed to decode the snapshot list response: %w", err)
		}
		for _, snapshot := range page.Snapshots {
			if snapshot.Name != "" && strings.HasPrefix(snapshot.Name, prefix) {
				found = append(found, snapshot)
			}
		}
		if len(page.Snapshots) < sandboxPageSize {
			break
		}
		offset += len(page.Snapshots)
	}
	return found, nil
}

// DeleteSnapshot deletes a snapshot by id. It is idempotent on 404. A 409 is
// SnapshotInUse, not an error: live boxes keep the recipe they were created
// from until idle TTL or delete.
func (c *Client) DeleteSnapshot(ctx context.Context, snapshotID string) (SnapshotDelete, error) {
	_, found, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodDelete, pathSandboxSnapshot(snapshotID), nil, nil)
	var apiErr *APIError
	switch {
	case errors.As(err, &apiErr) && apiErr.Status == http.StatusConflict:
		return SnapshotInUse, nil
	case err != nil:
		return SnapshotDeleted, err
	case !found:
		return SnapshotMissing, nil
	}
	return SnapshotDeleted, nil
}

// FindRegistryByName reports whether the sandbox image registry named name
// exists.
func (c *Client) FindRegistryByName(ctx context.Context, name string) (bool, error) {
	value, found, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodGet, pathSandboxRegistry(name), nil, nil)
	if err != nil || !found {
		return false, err
	}
	var registry struct {
		ID *string `json:"id"`
	}
	if err := decodeInto(value, &registry); err != nil || registry.ID == nil {
		return false, errors.New("failed to decode sandbox registry response")
	}
	return true, nil
}

// DeleteRegistry deletes a deployment-owned registry. A missing registry is a
// success.
func (c *Client) DeleteRegistry(ctx context.Context, name string) error {
	_, _, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodDelete, pathSandboxRegistry(name), nil, nil)
	return err
}

// Paths this file adds to the sandbox routes in urls.go.
const pathSandboxFunctions = "/v2/sandboxes/functions"

func pathSandboxBox(name string) string {
	return pathSandboxBoxes + "/" + name
}

func pathSandboxBoxSnapshot(boxName string) string {
	return pathSandboxBoxes + "/" + encodePathSegment(boxName) + "/snapshot"
}

func pathSandboxFunction(name string) string {
	return pathSandboxFunctions + "/" + name
}

// defaultSnapshotReadyTimeout bounds the wait for a captured snapshot to
// become ready.
const defaultSnapshotReadyTimeout = 60 * time.Second

// snapshotReadyPollInterval is the pause between snapshot readiness checks.
const snapshotReadyPollInterval = 2 * time.Second

// decodeObject decodes a response object into target. Like serde on a struct
// with a required string field, it rejects a response that is not an object or
// lacks required.
func decodeObject(value any, target any, required string) error {
	object, ok := value.(map[string]any)
	if !ok {
		return errors.New("expected a JSON object")
	}
	if _, ok := object[required].(string); !ok {
		return fmt.Errorf("missing field `%s`", required)
	}
	return decodeInto(value, target)
}

// EnsureSandboxAccess verifies that the current organization may use managed
// sandboxes.
//
// A sandbox declaration without a recipe does not otherwise touch the sandbox
// API during deploy, so an entitlement failure would only surface later when
// the agent first uses a filesystem or execution tool.
func (c *Client) EnsureSandboxAccess(ctx context.Context) error {
	// The caller explains a refusal itself (explainSandboxAccessError).
	_, err := c.Request(client.ExpectForbidden(ctx), c.platformAPIURL, http.MethodGet, pathSandboxBoxes, []Param{{Key: "limit", Value: "1"}, {Key: "offset", Value: "0"}}, nil)
	return err
}

// CreateSandboxBoxOptions are the options of CreateSandboxBox.
type CreateSandboxBoxOptions struct {
	// SnapshotName and SnapshotID name the snapshot to boot from; "" leaves
	// the field out. The sandbox API rejects a request that sets both.
	SnapshotName string
	SnapshotID   string
	// EnvVars are set on the sandbox; an empty map is left out.
	EnvVars map[string]string
	// TimeoutSecs bounds the wait for the sandbox to become ready.
	TimeoutSecs uint64
	// IdleTTLSeconds is how long an idle sandbox is kept.
	IdleTTLSeconds uint64
}

// CreateSandboxBox creates a sandbox (a bake builder) and waits until it is
// ready.
func (c *Client) CreateSandboxBox(ctx context.Context, name string, options CreateSandboxBoxOptions) (SandboxSummary, error) {
	payload := orderedObjectOf(
		"name", name,
		"wait_for_ready", true,
		"timeout", options.TimeoutSecs,
		"idle_ttl_seconds", options.IdleTTLSeconds,
	)
	if options.SnapshotName != "" {
		payload.Set("snapshot_name", options.SnapshotName)
	}
	if options.SnapshotID != "" {
		payload.Set("snapshot_id", options.SnapshotID)
	}
	if len(options.EnvVars) > 0 {
		payload.Set("env_vars", options.EnvVars)
	}
	timeout := secondsDuration(saturatingAdd(options.TimeoutSecs, 30))
	value, err := c.RequestWithTimeout(ctx, c.platformAPIURL, http.MethodPost, pathSandboxBoxes, nil, payload, timeout)
	if err != nil {
		return SandboxSummary{}, err
	}
	var sandbox SandboxSummary
	if err := decodeObject(value, &sandbox, "name"); err != nil {
		return SandboxSummary{}, fmt.Errorf("failed to decode create sandbox response: %w", err)
	}
	return sandbox, nil
}

func saturatingAdd(left, right uint64) uint64 {
	if left > ^uint64(0)-right {
		return ^uint64(0)
	}
	return left + right
}

// secondsDuration is seconds as a Duration, capped at the longest one.
func secondsDuration(seconds uint64) time.Duration {
	const longest = time.Duration(1<<63 - 1)
	if seconds > uint64(longest/time.Second) {
		return longest
	}
	return time.Duration(seconds) * time.Second
}

// SandboxFunctionURL is the URL of the sandbox function name, or false when
// there is no such function or it has no URL.
func (c *Client) SandboxFunctionURL(ctx context.Context, name string) (string, bool, error) {
	value, found, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodGet, pathSandboxFunction(name), nil, nil)
	if err != nil || !found {
		return "", false, err
	}
	function, _ := value.(map[string]any)
	url, _ := function["url"].(string)
	return url, url != "", nil
}

// DeleteSandboxBox deletes one sandbox by name. A missing sandbox is a
// success.
func (c *Client) DeleteSandboxBox(ctx context.Context, name string) error {
	_, _, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodDelete, pathSandboxBox(name), nil, nil)
	return err
}

// SandboxCommandResult is the result of a blocking dataplane /execute call.
type SandboxCommandResult struct {
	Stdout string
	Stderr string
	// ExitCode is -1 when the response reported none.
	ExitCode int32
}

// sendDataplane sends one request to a sandbox's dataplane, which is not a
// LangSmith API base but a per-sandbox URL the create response named. It
// accepts the same credentials and workspace header as the platform API, so
// the request goes through the client like any other and works with an API
// key and with an OAuth profile alike.
func (c *Client) sendDataplane(ctx context.Context, dataplaneURL, path string, params []Param, body []byte, contentType string, timeout time.Duration) (int, []byte, error) {
	base := strings.TrimRight(dataplaneURL, "/")
	return c.SendBody(ctx, base, http.MethodPost, path, params, bytes.NewReader(body), timeout, http.Header{"Content-Type": {contentType}})
}

// ExecuteSandboxCommand runs a command on a sandbox through the dataplane
// execute endpoint and waits for it to finish.
func (c *Client) ExecuteSandboxCommand(ctx context.Context, dataplaneURL, command string, timeoutSecs uint64) (SandboxCommandResult, error) {
	payload, err := json.Marshal(orderedObjectOf(
		"command", command,
		"timeout", timeoutSecs,
		"shell", "/bin/bash",
	))
	if err != nil {
		return SandboxCommandResult{}, fmt.Errorf("sandbox execute request failed: %w", err)
	}
	timeout := secondsDuration(saturatingAdd(timeoutSecs, 30))
	status, body, err := c.sendDataplane(ctx, dataplaneURL, "/execute", nil, payload, "application/json", timeout)
	if err != nil {
		return SandboxCommandResult{}, fmt.Errorf("sandbox execute request failed: %w", err)
	}
	if status < 200 || status > 299 {
		return SandboxCommandResult{}, hostbackend.NewAPIError(status, body)
	}
	return decodeSandboxCommandResult(body)
}

func decodeSandboxCommandResult(body []byte) (SandboxCommandResult, error) {
	var decoded *struct {
		Stdout   string `json:"stdout"`
		Stderr   string `json:"stderr"`
		ExitCode *int32 `json:"exit_code"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return SandboxCommandResult{}, fmt.Errorf("failed to decode execute response: %w", err)
	}
	if decoded == nil {
		return SandboxCommandResult{}, errors.New("failed to decode execute response: expected a JSON object")
	}
	result := SandboxCommandResult{Stdout: decoded.Stdout, Stderr: decoded.Stderr, ExitCode: -1}
	if decoded.ExitCode != nil {
		result.ExitCode = *decoded.ExitCode
	}
	return result, nil
}

// UploadSandboxFile writes contents to path on a sandbox through the dataplane
// upload endpoint.
func (c *Client) UploadSandboxFile(ctx context.Context, dataplaneURL, path string, contents []byte, timeoutSecs uint64) error {
	contentType, body := multipartFileBody(contents)
	status, response, err := c.sendDataplane(ctx, dataplaneURL, "/upload", []Param{{Key: "path", Value: path}}, body, contentType, secondsDuration(timeoutSecs))
	if err != nil {
		return fmt.Errorf("sandbox upload request failed: %w", err)
	}
	if status < 200 || status > 299 {
		return hostbackend.NewAPIError(status, response)
	}
	return nil
}

// multipartFileBody is a multipart/form-data body with contents as the single
// `file` part, plus its Content-Type header value.
func multipartFileBody(contents []byte) (string, []byte) {
	// A boundary must not occur in the part. One derived from the content's
	// own hash cannot, short of the content containing its SHA-256.
	digest := sha256.Sum256(contents)
	boundary := hex.EncodeToString(digest[:])
	head := "--" + boundary + "\r\nContent-Disposition: form-data; name=\"file\"; filename=\"file\"\r\nContent-Type: application/octet-stream\r\n\r\n"
	tail := "\r\n--" + boundary + "--\r\n"
	body := make([]byte, 0, len(head)+len(contents)+len(tail))
	body = append(body, head...)
	body = append(body, contents...)
	body = append(body, tail...)
	return "multipart/form-data; boundary=" + boundary, body
}

// GetSnapshot fetches a snapshot by id.
func (c *Client) GetSnapshot(ctx context.Context, snapshotID string) (SnapshotSummary, error) {
	value, err := c.Request(ctx, c.platformAPIURL, http.MethodGet, pathSandboxSnapshot(snapshotID), nil, nil)
	if err != nil {
		return SnapshotSummary{}, err
	}
	var snapshot SnapshotSummary
	if err := decodeObject(value, &snapshot, "id"); err != nil {
		return SnapshotSummary{}, fmt.Errorf("failed to decode the snapshot response: %w", err)
	}
	return snapshot, nil
}

// FindReadySnapshotByName looks up a snapshot by exact name, reporting false
// unless one exists and is ready.
func (c *Client) FindReadySnapshotByName(ctx context.Context, name string) (SnapshotSummary, bool, error) {
	matches, err := c.ListSnapshotsWithPrefix(ctx, name)
	if err != nil {
		return SnapshotSummary{}, false, err
	}
	for _, snapshot := range matches {
		if snapshot.Name == name && snapshot.Status == "ready" {
			return snapshot, true, nil
		}
	}
	return SnapshotSummary{}, false, nil
}

// startedSnapshot decodes the response to a request that starts a snapshot and
// waits until that snapshot is ready.
func (c *Client) startedSnapshot(ctx context.Context, value any, decodeContext string, timeout time.Duration) (SnapshotSummary, error) {
	var started SnapshotSummary
	if err := decodeObject(value, &started, "id"); err != nil {
		return SnapshotSummary{}, fmt.Errorf("%s: %w", decodeContext, err)
	}
	return c.WaitForSnapshot(ctx, started.ID, timeout)
}

// CaptureSnapshot captures a snapshot from a running sandbox and waits until
// it is ready.
func (c *Client) CaptureSnapshot(ctx context.Context, boxName, snapshotName string, timeout time.Duration) (SnapshotSummary, error) {
	value, err := c.Request(ctx, c.platformAPIURL, http.MethodPost, pathSandboxBoxSnapshot(boxName), nil, orderedObjectOf("name", snapshotName))
	if err != nil {
		return SnapshotSummary{}, err
	}
	return c.startedSnapshot(ctx, value, "failed to decode capture snapshot response", timeout)
}

// CaptureDockerImageSnapshot exports a Docker image that was built inside a
// running sandbox as a snapshot and waits until it is ready.
//
// Host exports the image before it answers, so the request itself is bounded
// by timeout.
func (c *Client) CaptureDockerImageSnapshot(ctx context.Context, boxName, snapshotName, dockerImage string, fsCapacityBytes uint64, timeout time.Duration) (SnapshotSummary, error) {
	payload := orderedObjectOf(
		"name", snapshotName,
		"docker_image", dockerImage,
		"fs_capacity_bytes", fsCapacityBytes,
	)
	value, err := c.RequestWithTimeout(ctx, c.platformAPIURL, http.MethodPost, pathSandboxBoxSnapshot(boxName), nil, payload, timeout)
	if err != nil {
		return SnapshotSummary{}, err
	}
	return c.startedSnapshot(ctx, value, "failed to decode capture snapshot response", timeout)
}

// CreateSnapshotFromDockerImage builds a snapshot from a Docker image and
// waits until it is ready. registryID names the Host registry holding the
// pull credentials; "" leaves it out.
func (c *Client) CreateSnapshotFromDockerImage(ctx context.Context, name, dockerImage string, fsCapacityBytes uint64, timeout time.Duration, registryID string) (SnapshotSummary, error) {
	payload := orderedObjectOf(
		"name", name,
		"docker_image", dockerImage,
		"fs_capacity_bytes", fsCapacityBytes,
	)
	if registryID != "" {
		payload.Set("registry_id", registryID)
	}
	value, err := c.Request(ctx, c.platformAPIURL, http.MethodPost, pathSandboxSnapshots, nil, payload)
	if err != nil {
		return SnapshotSummary{}, err
	}
	return c.startedSnapshot(ctx, value, "failed to decode create snapshot response", timeout)
}

// WaitForSnapshot polls until the snapshot is ready or failed, or timeout
// elapses. A cancelled ctx ends the wait with errCancelled.
func (c *Client) WaitForSnapshot(ctx context.Context, snapshotID string, timeout time.Duration) (SnapshotSummary, error) {
	deadline := time.Now().Add(timeout)
	for {
		snapshot, err := c.GetSnapshot(ctx, snapshotID)
		if err != nil {
			if ctx.Err() != nil {
				return SnapshotSummary{}, errCancelled
			}
			return SnapshotSummary{}, err
		}
		switch snapshot.Status {
		case "ready":
			return snapshot, nil
		case "failed":
			return SnapshotSummary{}, fmt.Errorf("snapshot %s failed to become ready", snapshotID)
		}
		if !time.Now().Before(deadline) {
			return SnapshotSummary{}, fmt.Errorf("snapshot %s did not become ready within %ds", snapshotID, int64(timeout/time.Second))
		}
		timer := time.NewTimer(snapshotReadyPollInterval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return SnapshotSummary{}, errCancelled
		case <-timer.C:
		}
	}
}

// RegistrySummary is a sandbox image registry as the API returns it.
type RegistrySummary struct {
	// ID is the registry UUID passed as registry_id on snapshot create.
	ID string `json:"id"`
	// Name is the registry's name, "" when the response named none.
	Name string `json:"name"`
	// URL is the registry host (e.g. ghcr.io).
	URL string `json:"url"`
}

// ReconcileRegistry creates or updates a deployment-owned registry and returns
// it with its id.
func (c *Client) ReconcileRegistry(ctx context.Context, name, url, username, password string) (RegistrySummary, error) {
	exists, err := c.FindRegistryByName(ctx, name)
	if err != nil {
		return RegistrySummary{}, err
	}
	payload := orderedObjectOf(
		"name", name,
		"url", url,
		"username", username,
		"password", password,
	)
	var value any
	if exists {
		value, err = c.Request(ctx, c.platformAPIURL, http.MethodPatch, pathSandboxRegistry(name), nil, payload)
		if err != nil {
			return RegistrySummary{}, fmt.Errorf("failed to update sandbox registry '%s': %w", name, err)
		}
	} else {
		value, err = c.Request(ctx, c.platformAPIURL, http.MethodPost, pathSandboxRegistries, nil, payload)
		if err != nil {
			return RegistrySummary{}, fmt.Errorf("failed to create sandbox registry '%s': %w", name, err)
		}
	}
	var registry RegistrySummary
	if err := decodeObject(value, &registry, "id"); err != nil {
		return RegistrySummary{}, fmt.Errorf("failed to decode sandbox registry response: %w", err)
	}
	if strings.TrimSpace(registry.ID) == "" {
		return RegistrySummary{}, fmt.Errorf("sandbox registry '%s' response is missing id", name)
	}
	return registry, nil
}
