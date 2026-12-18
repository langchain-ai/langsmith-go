package mda

// Port of crates/mda/src/langsmith/context_hub.rs: the Context Hub calls
// deploy, pull, memory upload and delete make, with the base-URL derivation from
// crates/mda/src/deploy/helpers.rs (context_hub_base_url,
// resolve_context_hub_base_url). Calls go to the Context Hub base URL derived
// from the host backend URL and carry the same credentials and workspace.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// currentOwner resolves the current workspace as the repo owner.
const currentOwner = "-"

// managedRepoTag is stamped on every repo a deploy creates. It is the only
// durable record that a Context Hub repo is deploy-owned; repo_type "agent" is
// not used as the signal because the Agent Builder UI creates agent repos too.
const managedRepoTag = "managed-deepagents"

// agentRepoTag is the type tag of the deployment's own repo. Its memory repos
// get "user" or "assistant" instead (see repoTypeTag).
const agentRepoTag = "agent"

const pathHubRepos = "/api/v1/repos"

// pathWorkspaceTaggings attaches a tag value to a resource of the current
// workspace.
const pathWorkspaceTaggings = "/api/v1/workspaces/current/taggings"

// pathPlatformHub is Context Hub's platform API prefix.
func pathPlatformHub(selfHosted bool) string {
	if selfHosted {
		return "/api/v1/platform/hub"
	}
	return "/v1/platform/hub"
}

func pathHubRepo(owner, repo string) string {
	return pathHubRepos + "/" + owner + "/" + repo
}

func pathHubRepoDirectories(hub, owner, repo string) string {
	return hub + "/repos/" + owner + "/" + repo + "/directories"
}

func pathHubRepoDirectoryCommits(hub, owner, repo string) string {
	return hub + "/repos/" + owner + "/" + repo + "/directories/commits"
}

// localHostBackendPort is the port of a host URL, when it names one.
func localHostBackendPort(hostURL string) (int, bool) {
	_, afterScheme, ok := strings.Cut(hostURL, "://")
	if !ok {
		return 0, false
	}
	hostPort, _, _ := strings.Cut(afterScheme, "/")
	_, port, ok := strings.Cut(hostPort, ":")
	if !ok {
		return 0, false
	}
	value, err := strconv.ParseUint(port, 10, 16)
	if err != nil {
		return 0, false
	}
	return int(value), true
}

// contextHubBaseURL derives the Context Hub API base URL from the host backend
// API URL.
func contextHubBaseURL(hostURL string) string {
	parts := projectauth.ParseHostURL(hostURL)
	const apiHost = "api.host.langchain.com"
	// Local langchainplus splits host-backend (:8300) from the LangSmith API /
	// Context Hub surface (nginx :1980). SaaS maps api.host to api.smith;
	// mirror that split when targeting a local host-backend.
	if parts.Hostname == "localhost" || parts.Hostname == "127.0.0.1" {
		if port, ok := localHostBackendPort(parts.Trimmed); ok && port == 8300 {
			return parts.Scheme + "://" + parts.Hostname + ":1980"
		}
		return parts.Trimmed
	}
	if parts.Hostname == apiHost {
		return "https://api.smith.langchain.com"
	}
	if prefix, ok := strings.CutSuffix(parts.Hostname, "."+apiHost); ok {
		return "https://" + prefix + ".api.smith.langchain.com"
	}
	return parts.Trimmed
}

// resolveContextHubBaseURL resolves Context Hub independently from the
// Deployment API. Known SaaS and local-development host mappings stay
// authoritative. A custom host has no sibling-service mapping, so Context Hub
// uses the configured platform API instead of inheriting a path such as
// /api-host.
func resolveContextHubBaseURL(hostURL, platformAPIURL string) string {
	derived := contextHubBaseURL(hostURL)
	if derived == strings.TrimRight(hostURL, "/") {
		return strings.TrimRight(platformAPIURL, "/")
	}
	return derived
}

// RepoOwnership is what a same-name Context Hub repo is.
type RepoOwnership int

const (
	// RepoMissing: no repo with this handle.
	RepoMissing RepoOwnership = iota
	// RepoManagedDeepAgent: a repo a deploy created.
	RepoManagedDeepAgent
	// RepoForeign: a repo something else created that shares the name.
	RepoForeign
)

// ContextHubClient reaches the Context Hub that pairs with a Context's
// endpoints.
type ContextHubClient struct {
	client            *Client
	baseURL           string
	platformHubPrefix string
	// extraRepoTags are added alongside managedRepoTag when this client
	// creates a repo (for example the GitHub-sourced marker the Hub UI reads).
	extraRepoTags []string
}

// ContextHubClient returns a client for the Context Hub that pairs with these
// endpoints.
func (c *Context) ContextHubClient() (*ContextHubClient, error) {
	client, err := c.Client()
	if err != nil {
		return nil, err
	}
	return newContextHubClient(client, resolveContextHubBaseURL(c.Endpoints.HostURL, c.Endpoints.PlatformAPIURL), c.Endpoints.HostURL)
}

func newContextHubClient(client *Client, baseURL, hostBackendURL string) (*ContextHubClient, error) {
	if baseURL == "" {
		return nil, errors.New("Context Hub base URL is required")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Host == "" {
		return nil, errors.New("Context Hub base URL is invalid")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, errors.New("Context Hub base URL must use http or https")
	}
	return &ContextHubClient{
		client:            client,
		baseURL:           strings.TrimRight(baseURL, "/"),
		platformHubPrefix: pathPlatformHub(projectauth.IsSelfHostedHostBackendURL(hostBackendURL)),
	}, nil
}

func (h *ContextHubClient) send(ctx context.Context, method, path string, payload any) (int, []byte, error) {
	return h.sendWithParams(ctx, method, path, nil, payload)
}

func (h *ContextHubClient) sendWithParams(ctx context.Context, method, path string, params []Param, payload any) (int, []byte, error) {
	return h.client.Send(ctx, h.baseURL, method, path, params, payload, requestTimeout)
}

// WithExtraRepoTags returns a client that tags the repos it creates with tags
// in addition to the ownership tag. Ownership detection only ever looks for
// managedRepoTag, so extra tags never change what RepoOwnership reports.
func (h *ContextHubClient) WithExtraRepoTags(tags []string) *ContextHubClient {
	tagged := *h
	tagged.extraRepoTags = slices.Clone(tags)
	return &tagged
}

// repoTags are the tags of a repo this client creates, ownership tag first.
func (h *ContextHubClient) repoTags() []string {
	tags := []string{managedRepoTag}
	for _, tag := range h.extraRepoTags {
		if tag != managedRepoTag {
			tags = append(tags, tag)
		}
	}
	return tags
}

// EnsureRepo ensures a Context Hub repo exists for this deployment.
func (h *ContextHubClient) EnsureRepo(ctx context.Context, repo string) error {
	ownership, err := h.RepoOwnership(ctx, repo)
	if err != nil {
		return err
	}
	if ownership == RepoMissing {
		return h.createRepo(ctx, repo)
	}
	return nil
}

// getRepo reads the `repo` object of this workspace's repo named repo.
func (h *ContextHubClient) getRepo(ctx context.Context, repo string) (map[string]any, error) {
	status, body, err := h.send(ctx, http.MethodGet, pathHubRepo(currentOwner, repo), nil)
	if err != nil {
		return nil, err
	}
	if status < 200 || status > 299 {
		return nil, hostbackend.NewAPIError(status, body)
	}
	decoded, err := hostbackend.DecodeJSONBody(body, "Context Hub repo")
	if err != nil {
		return nil, err
	}
	object, _ := decoded.(map[string]any)
	found, _ := object["repo"].(map[string]any)
	return found, nil
}

// TagRepo tags repo with the Agent tag value tagValueID, which lists the repo
// under that agent in Context Hub. Tagging twice is a no-op.
func (h *ContextHubClient) TagRepo(ctx context.Context, repo, tagValueID string) error {
	found, err := h.getRepo(ctx, repo)
	if err != nil {
		return err
	}
	repoID, ok := found["id"].(string)
	if !ok {
		return errors.New("Context Hub repo: response missing string field 'id'")
	}
	payload := struct {
		TagValueID   string `json:"tag_value_id"`
		ResourceType string `json:"resource_type"`
		ResourceID   string `json:"resource_id"`
	}{tagValueID, "agent", repoID}
	status, body, err := h.send(ctx, http.MethodPost, pathWorkspaceTaggings, payload)
	if err != nil {
		return err
	}
	if status < 200 || status > 299 {
		return hostbackend.NewAPIError(status, body)
	}
	return nil
}

// AddTypeTag adds managedRepoTag and typeTag to repo when it does not have
// them yet, keeping the tags it already has.
//
// It reads the tags from this workspace's repo just before the update: a list
// can be stale, and it also holds other workspaces' public repos.
func (h *ContextHubClient) AddTypeTag(ctx context.Context, repo, typeTag string) error {
	found, err := h.getRepo(ctx, repo)
	if err != nil {
		return err
	}
	tags := repoTagsOf(found)
	missing := false
	for _, tag := range []string{managedRepoTag, typeTag} {
		if !slices.Contains(tags, tag) {
			tags = append(tags, tag)
			missing = true
		}
	}
	if !missing {
		return nil
	}
	status, body, err := h.send(ctx, http.MethodPatch, pathHubRepo(currentOwner, repo), map[string]any{"tags": tags})
	if err != nil {
		return err
	}
	if status < 200 || status > 299 {
		return hostbackend.NewAPIError(status, body)
	}
	return nil
}

// createRepo creates the deployment's repo. A 409 means it already exists.
func (h *ContextHubClient) createRepo(ctx context.Context, repo string) error {
	payload := struct {
		RepoHandle  string `json:"repo_handle"`
		RepoType    string `json:"repo_type"`
		IsPublic    bool   `json:"is_public"`
		Description string `json:"description"`
		// Tags are read back by RepoOwnership to tell deploy's repos from
		// same-name ones it must not overwrite. Keep the two in step.
		Tags []string `json:"tags"`
	}{repo, "agent", false, "Managed Deep Agents deployed context", append(h.repoTags(), agentRepoTag)}
	status, body, err := h.send(ctx, http.MethodPost, pathHubRepos, payload)
	if err != nil {
		return err
	}
	if (status >= 200 && status <= 299) || status == http.StatusConflict {
		return nil
	}
	return hostbackend.NewAPIError(status, body)
}

// RepoOwnership classifies the repo named repo. Only a clean 404 is
// RepoMissing, and a repo is RepoManagedDeepAgent only when its tags can be
// read and include the deploy tag; an unreadable body or an unexpected shape
// is RepoForeign, because callers use this to decide whether writing is safe.
// Other failures are errors: a 403 must never be mistaken for "nothing there".
func (h *ContextHubClient) RepoOwnership(ctx context.Context, repo string) (RepoOwnership, error) {
	status, body, err := h.send(ctx, http.MethodGet, pathHubRepo(currentOwner, repo), nil)
	if err != nil {
		return RepoMissing, err
	}
	if status == http.StatusNotFound {
		return RepoMissing, nil
	}
	if status < 200 || status > 299 {
		return RepoMissing, hostbackend.NewAPIError(status, body)
	}
	if repoHasManagedTag(body) {
		return RepoManagedDeepAgent, nil
	}
	return RepoForeign, nil
}

// repoHasManagedTag reports whether a get-repo response body carries the
// deploy tag as an exact string element of repo.tags. Matching the raw body
// would let a repo that mentions the tag in its description pass as
// deploy-owned.
func repoHasManagedTag(body []byte) bool {
	decoded, err := hostbackend.DecodeJSONBody(body, "Context Hub repo")
	if err != nil {
		return false
	}
	object, _ := decoded.(map[string]any)
	repo, _ := object["repo"].(map[string]any)
	tags, ok := repo["tags"].([]any)
	if !ok {
		return false
	}
	for _, tag := range tags {
		if tag == managedRepoTag {
			return true
		}
	}
	return false
}

// DirectorySnapshot is a Context Hub repo's files at one commit.
type DirectorySnapshot struct {
	// CommitHash is "" for a repo with no directory yet.
	CommitHash string
	// Files maps a /-separated path to its entry object.
	Files map[string]any
}

// GetDirectory reads the repo's directory. A repo with no directory answers
// 404, which reads as an empty snapshot.
func (h *ContextHubClient) GetDirectory(ctx context.Context, repo string) (DirectorySnapshot, error) {
	status, body, err := h.send(ctx, http.MethodGet, pathHubRepoDirectories(h.platformHubPrefix, currentOwner, repo), nil)
	if err != nil {
		return DirectorySnapshot{}, err
	}
	if status == http.StatusNotFound {
		return DirectorySnapshot{Files: map[string]any{}}, nil
	}
	if status < 200 || status > 299 {
		return DirectorySnapshot{}, hostbackend.NewAPIError(status, body)
	}
	decoded, err := hostbackend.DecodeJSONBody(body, "Context Hub directory")
	if err != nil {
		return DirectorySnapshot{}, err
	}
	return directorySnapshotFromValue(decoded)
}

// directorySnapshotFromValue parses a directories response, refusing to read
// shape drift as "empty". Callers treat an absent file as "nothing deployed
// yet" and pass CommitHash as a commit's parent so the Hub can reject a racing
// write; quietly defaulting both would turn a renamed field into a write over
// someone's memory with the conflict check waived.
func directorySnapshotFromValue(value any) (DirectorySnapshot, error) {
	object, _ := value.(map[string]any)
	commitHash, _ := object["commit_hash"].(string)
	files := map[string]any{}
	raw, present := object["files"]
	switch typed := raw.(type) {
	case map[string]any:
		files = typed
	case nil:
		// An existing directory with nothing in it is `"files": null`. A
		// missing field is drift, not emptiness.
		if !present {
			return DirectorySnapshot{}, errors.New("Context Hub directory response has no `files` field")
		}
	default:
		return DirectorySnapshot{}, errors.New("Context Hub directory response has a non-object `files` field")
	}
	_, hasCommit := object["commit_hash"].(string)
	if len(files) > 0 && !hasCommit {
		return DirectorySnapshot{}, errors.New("Context Hub directory response lists files but no `commit_hash`")
	}
	return DirectorySnapshot{CommitHash: commitHash, Files: files}, nil
}

// CreateDirectoryCommit commits files on top of parentCommit ("" for none).
// during and command name the caller in the error when someone else commits
// first, e.g. "the upload" and "mda memory upload".
func (h *ContextHubClient) CreateDirectoryCommit(ctx context.Context, repo, parentCommit string, files map[string]any, during, command string) error {
	payload := map[string]any{"files": files}
	if parentCommit != "" {
		payload["parent_commit"] = parentCommit
	}
	status, body, err := h.send(ctx, http.MethodPost, pathHubRepoDirectoryCommits(h.platformHubPrefix, currentOwner, repo), payload)
	if err != nil {
		return err
	}
	if status == http.StatusConflict {
		return fmt.Errorf("Context Hub repo '%s' changed during %s; rerun `%s` to retry", repo, during, command)
	}
	if status < 200 || status > 299 {
		return hostbackend.NewAPIError(status, body)
	}
	_, err = hostbackend.DecodeJSONBody(body, "Context Hub commit")
	return err
}

// isMemoryChildRepo reports whether handle is a per-user (--u--),
// per-assistant (--a--) or legacy org (--t--) memory child of the deployment
// repo name. The runtimes create these on first write.
func isMemoryChildRepo(handle, name string) bool {
	for _, kind := range []string{"u", "a", "t"} {
		if strings.HasPrefix(handle, name+"--"+kind+"--") {
			return true
		}
	}
	return false
}

// DeleteRepo deletes a Context Hub repo and everything committed to it. It
// reports false when the repo is already gone (HTTP 404), so teardown is
// idempotent.
func (h *ContextHubClient) DeleteRepo(ctx context.Context, repo string) (bool, error) {
	status, body, err := h.send(ctx, http.MethodDelete, pathHubRepoDirectories(h.platformHubPrefix, currentOwner, repo), nil)
	if err != nil {
		return false, err
	}
	if status == http.StatusNotFound {
		return false, nil
	}
	if status < 200 || status > 299 {
		return false, hostbackend.NewAPIError(status, body)
	}
	return true, nil
}

// repoTypeTag is the type tag of handle when it is the deployment repo name
// ("agent") or one of its user ("user") or assistant ("assistant") memory
// repos. Legacy --t-- repos and other repos get none.
func repoTypeTag(handle, name string) (string, bool) {
	if handle == name {
		return agentRepoTag, true
	}
	kind, ok := strings.CutPrefix(handle, name+"--")
	switch {
	case !ok:
		return "", false
	case strings.HasPrefix(kind, "u--"):
		return "user", true
	case strings.HasPrefix(kind, "a--"):
		return "assistant", true
	}
	return "", false
}

// RepoSummary is one repo from a Context Hub list.
type RepoSummary struct {
	Handle string
	Tags   []string
}

// HasTypeTag reports whether the repo has managedRepoTag and typeTag.
func (r RepoSummary) HasTypeTag(typeTag string) bool {
	return slices.Contains(r.Tags, managedRepoTag) && slices.Contains(r.Tags, typeTag)
}

// repoTagsOf is the string elements of a repo object's `tags` array.
func repoTagsOf(repo map[string]any) []string {
	raw, _ := repo["tags"].([]any)
	tags := []string{}
	for _, item := range raw {
		if tag, ok := item.(string); ok {
			tags = append(tags, tag)
		}
	}
	return tags
}

func repoHandles(repos []RepoSummary) []string {
	var handles []string
	for _, repo := range repos {
		handles = append(handles, repo.Handle)
	}
	return handles
}

// ListAgentRepoHandles lists the handles of every non-archived agent repo in
// the workspace, paginating to exhaustion. Teardown uses it to find a
// deployment's repo plus any memory children under it, which are not
// discoverable by name alone.
func (h *ContextHubClient) ListAgentRepoHandles(ctx context.Context) ([]string, error) {
	repos, err := h.listAgentReposMatching(ctx, "")
	return repoHandles(repos), err
}

// ListAgentRepos lists every non-archived agent repo in the workspace, with
// its tags.
func (h *ContextHubClient) ListAgentRepos(ctx context.Context) ([]RepoSummary, error) {
	return h.listAgentReposMatching(ctx, "")
}

// ListAgentRepoHandlesTagged lists the handles of every non-archived agent
// repo tagged with the Agent tag value tagValueID.
func (h *ContextHubClient) ListAgentRepoHandlesTagged(ctx context.Context, tagValueID string) ([]string, error) {
	repos, err := h.listAgentReposMatching(ctx, tagValueID)
	return repoHandles(repos), err
}

// listAgentReposMatching pages through the agent repos; tagValueID "" lists
// them all.
func (h *ContextHubClient) listAgentReposMatching(ctx context.Context, tagValueID string) ([]RepoSummary, error) {
	const pageSize = 100
	var repos []RepoSummary
	for offset := 0; ; {
		params := []Param{
			{Key: "repo_type", Value: "agent"},
			{Key: "is_archived", Value: "false"},
			{Key: "limit", Value: strconv.Itoa(pageSize)},
			{Key: "offset", Value: strconv.Itoa(offset)},
		}
		if tagValueID != "" {
			params = append(params, Param{Key: "tag_value_id", Value: tagValueID})
		}
		status, body, err := h.sendWithParams(ctx, http.MethodGet, pathHubRepos, params, nil)
		if err != nil {
			return nil, err
		}
		if status < 200 || status > 299 {
			return nil, hostbackend.NewAPIError(status, body)
		}
		decoded, err := hostbackend.DecodeJSONBody(body, "Context Hub repos")
		if err != nil {
			return nil, err
		}
		payload, _ := decoded.(map[string]any)
		page, _ := payload["repos"].([]any)
		for _, item := range page {
			repo, _ := item.(map[string]any)
			if handle, ok := repo["repo_handle"].(string); ok {
				repos = append(repos, RepoSummary{Handle: handle, Tags: repoTagsOf(repo)})
			}
		}
		if len(page) < pageSize {
			break
		}
		offset += len(page)
		if total, ok := payload["total"].(json.Number); ok {
			if count, err := total.Int64(); err == nil && count >= 0 && int64(offset) >= count {
				break
			}
		}
	}
	return repos, nil
}
