package mda

// Port of crates/mda/src/langsmith/workspaces.rs: the identity check behind
// VerifyAPIKey, the workspace dashboard URL, and best-effort workspace and
// organization names and authenticated identity for CLI output. An ambiguous
// workspace stays unknown rather than guessing which accessible workspace the
// credentials selected.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
	"github.com/langchain-ai/langsmith-go/option"
)

// lookupTimeout bounds the optional lookups. They only ever decorate output (a
// dashboard link, or the lines naming where a deploy is going), and at
// requestTimeout an unreachable platform API would read as a hung CLI.
const lookupTimeout = 5 * time.Second

// WorkspaceSummary is a workspace as listed by the platform API.
type WorkspaceSummary struct {
	// ID is the workspace id, the /o/{id} segment of every dashboard link.
	ID string
	// DisplayName is the workspace's name as shown in the dashboard, "" when
	// the listing carried none.
	DisplayName string
}

// Label is the workspace's name, falling back to its id when unnamed.
func (w WorkspaceSummary) Label() string {
	if w.DisplayName != "" {
		return w.DisplayName
	}
	return w.ID
}

// DeployTarget is the LangSmith organization and workspace a client acts in.
//
// Both fields are optional: this exists to tell a developer where their deploy
// is going, so an unavailable platform API or credentials without organization
// read degrade to saying less rather than to an error.
type DeployTarget struct {
	// Organization is the organization's display name, "" when unknown.
	Organization string
	// Workspace is the workspace, when exactly one could be identified.
	Workspace *WorkspaceSummary
	// workspaces is every workspace the lookup saw, for naming an id that
	// turns up later.
	workspaces []WorkspaceSummary
}

// LabelFor names workspaceID, falling back to the id when it was not listed.
func (t DeployTarget) LabelFor(workspaceID string) string {
	for _, workspace := range t.workspaces {
		if workspace.ID == workspaceID {
			return workspace.Label()
		}
	}
	return workspaceID
}

// AuthIdentity is the user, organization and workspace LangSmith verifies
// behind the credentials; a field is "" when LangSmith named none.
type AuthIdentity struct {
	UserID      string
	OrgID       string
	WorkspaceID string
}

// CheckAPIKey asks the identity endpoint whether LangSmith accepts this
// client's credentials. It returns the refusing status with KeyRejected. The
// check is skipped (KeyUnverified) when the credentials would not travel
// encrypted.
func (c *Client) CheckAPIKey(ctx context.Context) (KeyCheck, int) {
	if !c.SendsKeySecurely() {
		return KeyUnverified, 0
	}
	base, err := c.PublicPlatformBase()
	if err == nil {
		// A refusal is the answer here, not a failure to explain to the user.
		ctx = client.ExpectForbidden(ctx)
		_, err = c.RequestWithTimeout(ctx, base, http.MethodGet, pathAuthPublic(c.IsSelfHosted()), nil, nil, lookupTimeout)
	}
	if err == nil {
		return KeyAccepted, 0
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) && (apiErr.Status == http.StatusUnauthorized || apiErr.Status == http.StatusForbidden) {
		return KeyRejected, apiErr.Status
	}
	return KeyUnverified, 0
}

// AuthIdentityWithin is AuthIdentity, giving up after timeout. It is skipped
// when the credentials would not travel encrypted, since nothing the user
// asked for depends on it.
func (c *Client) AuthIdentityWithin(ctx context.Context, timeout time.Duration) (AuthIdentity, bool) {
	if !c.SendsKeySecurely() {
		return AuthIdentity{}, false
	}
	return c.authIdentity(ctx, timeout)
}

// PreflightIdentity is the credentials' identity for a preflight, bounded by
// lookupTimeout like CheckAPIKey.
func (c *Client) PreflightIdentity(ctx context.Context) (AuthIdentity, bool) {
	return c.AuthIdentityWithin(ctx, lookupTimeout)
}

// AuthIdentity is a best-effort identity lookup; a failure leaves the optional
// metadata unknown.
func (c *Client) AuthIdentity(ctx context.Context) (AuthIdentity, bool) {
	return c.authIdentity(ctx, requestTimeout)
}

func (c *Client) authIdentity(ctx context.Context, timeout time.Duration) (AuthIdentity, bool) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return AuthIdentity{}, false
	}
	// A refusal leaves the identity unknown; it is not a failure to explain.
	ctx = client.ExpectForbidden(ctx)
	value, err := c.RequestWithTimeout(ctx, base, http.MethodGet, pathAuthPublic(c.IsSelfHosted()), nil, nil, timeout)
	if err != nil {
		return AuthIdentity{}, false
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return AuthIdentity{}, false
	}
	var identity AuthIdentity
	for key, target := range map[string]*string{
		"ls_user_id":      &identity.UserID,
		"organization_id": &identity.OrgID,
		"tenant_id":       &identity.WorkspaceID,
	} {
		id, err := optionalStringField(fields, key)
		if err != nil {
			return AuthIdentity{}, false
		}
		if id == nil {
			continue
		}
		if trimmed := strings.TrimSpace(*id); !strings.ContainsAny(trimmed, "\n\r") {
			*target = trimmed
		}
	}
	if c.TenantID() != "" && identity.WorkspaceID != c.TenantID() {
		return AuthIdentity{}, false
	}
	return identity, true
}

// WorkspaceIDForLinks resolves a workspace id for this client, for use in
// dashboard links.
//
// It prefers the workspace the client is already scoped to and otherwise takes
// the first workspace the credentials can see in their own organization. Any
// of them is good enough for an organization-level page (billing, plans): the
// route segment selects the org through the workspace, so every workspace in
// the org lands on the same settings page.
//
// Best effort by design: this only ever decorates a message, so an unavailable
// platform API, credentials without organization read, or an unexpected body
// all read as "no link to offer" rather than an error.
func (c *Client) WorkspaceIDForLinks(ctx context.Context) (string, bool) {
	if c.TenantID() != "" {
		return c.TenantID(), true
	}
	workspaces, err := c.listWorkspaces(ctx)
	if err != nil || len(workspaces) == 0 {
		return "", false
	}
	return workspaces[0].ID, true
}

// DescribeDeployTarget names the organization and workspace this client acts
// in.
//
// The workspace is only claimed when it is unambiguous: either the client is
// scoped to one, or the credentials can see exactly one. A personal access
// token that can see several resolves its default workspace server-side, and
// guessing which one that is would be worse than saying nothing;
// DeployTarget.LabelFor names it from the same listing once a response reveals
// the id.
//
// Best effort, like WorkspaceIDForLinks: every lookup failure leaves the
// corresponding field empty.
func (c *Client) DescribeDeployTarget(ctx context.Context) DeployTarget {
	workspaces, _ := c.listWorkspaces(ctx)
	var workspace *WorkspaceSummary
	switch {
	case c.TenantID() != "":
		workspace = &WorkspaceSummary{ID: c.TenantID()}
		for _, listed := range workspaces {
			if listed.ID == c.TenantID() {
				workspace.DisplayName = listed.DisplayName
				break
			}
		}
	case len(workspaces) == 1:
		only := workspaces[0]
		workspace = &only
	}
	organization, _ := c.organizationName(ctx)
	return DeployTarget{Organization: organization, Workspace: workspace, workspaces: workspaces}
}

// organizationName is the organization's display name, "" when it has none.
func (c *Client) organizationName(ctx context.Context) (string, error) {
	// Credentials without organization read are expected here.
	ctx = client.ExpectForbidden(ctx)
	value, err := c.RequestWithTimeout(ctx, c.platformAPIURL, http.MethodGet, pathOrgsCurrent, nil, nil, lookupTimeout)
	if err != nil {
		return "", err
	}
	fields, _ := value.(map[string]any)
	name, _ := fields["display_name"].(string)
	return strings.TrimSpace(name), nil
}

// listWorkspaces is the workspaces the credentials can see, a bounded read
// through the generated SDK. An entry without an id is not a workspace.
func (c *Client) listWorkspaces(ctx context.Context) ([]WorkspaceSummary, error) {
	origin, prefix, err := hostbackend.SplitBaseURL(c.platformAPIURL)
	if err != nil {
		return nil, err
	}
	// Credentials that cannot list workspaces are expected here.
	ctx = client.ExpectForbidden(ctx)
	listed, err := c.Origin(origin).SDK.Workspaces.List(ctx, langsmith.WorkspaceListParams{}, //nolint:staticcheck // stays on v1 until the SDK switches callers to ListV2
		option.WithBaseURL(origin+prefix+"/"),
		option.WithRequestTimeout(lookupTimeout),
		option.WithMaxRetries(0),
	)
	if err != nil || listed == nil {
		return nil, err
	}
	workspaces := make([]WorkspaceSummary, 0, len(*listed))
	for _, entry := range *listed {
		if workspace, ok := newWorkspaceSummary(entry.ID, entry.DisplayName); ok {
			workspaces = append(workspaces, workspace)
		}
	}
	return workspaces, nil
}

func newWorkspaceSummary(id, displayName string) (WorkspaceSummary, bool) {
	id = strings.TrimSpace(id)
	if id == "" {
		return WorkspaceSummary{}, false
	}
	return WorkspaceSummary{ID: id, DisplayName: strings.TrimSpace(displayName)}, true
}

// AgentPlatformReady reports whether the workspace uses the Agent platform,
// false when unknown.
func (c *Client) AgentPlatformReady(ctx context.Context) bool {
	info, err := c.workspaceInfo(ctx)
	if err != nil {
		return false
	}
	fields, _ := info.(map[string]any)
	config, _ := fields["config"].(map[string]any)
	ready, _ := config["agent_platform_workspace_ready"].(bool)
	return ready
}

// DashboardURL is the LangSmith web app for this client's workspace.
func (c *Client) DashboardURL(ctx context.Context) (string, error) {
	info, err := c.workspaceInfo(ctx)
	if err != nil {
		return "", err
	}
	fields, _ := info.(map[string]any)
	value, ok := fields["dashboard_url"].(string)
	if !ok {
		return "", errors.New("workspace info did not include dashboard_url")
	}
	return normalizeDashboardURL(value)
}

func (c *Client) workspaceInfo(ctx context.Context) (any, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return nil, err
	}
	return c.RequestWithTimeout(ctx, base, http.MethodGet, pathWorkspaceInfo, nil, nil, lookupTimeout)
}

func normalizeDashboardURL(value string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return "", errors.New("dashboard_url is not a valid URL")
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil ||
		u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || strings.Contains(value, "#") {
		return "", errors.New("dashboard_url must be an absolute HTTP(S) URL without credentials or query data")
	}
	return strings.TrimRight(u.String(), "/"), nil
}
