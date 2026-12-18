package mda

// Port of crates/mda/src/langsmith/deployments.rs (the host backend's
// deployment endpoints), with the deployment lookup shared by logs, delete and
// deploy: find_deployment_by_name / find_deployment_id_by_name /
// deployment_managed_deep_agent_marker in crates/mda/src/deploy/helpers.rs and
// resolve_deployment_id in crates/mda/src/deploy/mod.rs. The agent listing
// (list_agent_deployments) is in hub_target.go.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// ListDeployments lists the deployments named name. It sends both filters the
// host backend has: `name`, an exact match, and `name_contains`, a substring
// match and the only one older backends know. With the exact filter the
// deployment is the whole answer; without it, it can sit behind a page of
// similar names, as it does for the Rust CLI. Either way, pick the exact match
// out of the page with FindDeploymentByName rather than assuming a single
// resource comes back.
func (c *Client) ListDeployments(ctx context.Context, name string) (any, error) {
	return c.Request(ctx, c.hostBackendURL, http.MethodGet, pathDeployments, []Param{{Key: "name_contains", Value: name}, {Key: "name", Value: name}}, nil)
}

// GetDeployment reads one deployment in full.
func (c *Client) GetDeployment(ctx context.Context, deploymentID string) (any, error) {
	return c.Request(ctx, c.hostBackendURL, http.MethodGet, pathDeployment(deploymentID), nil, nil)
}

// DeploymentManagedDeepAgentMarker reads the managed-deep-agent marker off a
// deployment, reporting false when the object carries none. List rows are
// trimmed, so callers that use the marker to decide whether overwriting is safe
// must treat an absent marker as unknown and re-read the full object.
//
// Both spellings are accepted: create sends the flag as `managed_deep_agent`,
// and the host backend surfaces the persisted marker as
// `is_managed_deep_agent`.
func DeploymentManagedDeepAgentMarker(deployment any) (managed, present bool) {
	fields, _ := deployment.(map[string]any)
	for _, key := range []string{"is_managed_deep_agent", "managed_deep_agent"} {
		if marker, ok := fields[key].(bool); ok {
			return marker, true
		}
	}
	return false, false
}

// FindDeploymentByName finds a deployment by exact name within a
// list-deployments response.
func FindDeploymentByName(response any, name string) (map[string]any, bool) {
	fields, _ := response.(map[string]any)
	resources, _ := fields["resources"].([]any)
	for _, resource := range resources {
		deployment, _ := resource.(map[string]any)
		if deployment["name"] == name {
			return deployment, true
		}
	}
	return nil, false
}

// FindDeploymentIDByName is FindDeploymentByName for the deployment's ID.
func FindDeploymentIDByName(response any, name string) (string, bool) {
	deployment, ok := FindDeploymentByName(response, name)
	if !ok {
		return "", false
	}
	id, ok := deployment["id"].(string)
	return id, ok
}

// ResolveDeploymentID returns the ID of the Agent Server named name in this
// client's workspace.
func ResolveDeploymentID(ctx context.Context, c *Client, name string) (string, error) {
	listed, err := c.ListDeployments(ctx, name)
	if err != nil {
		if IsRefusal(err) {
			return "", fmt.Errorf("LangSmith refused to list Agent Servers with these credentials; check that they can read Agent Servers in this workspace: %w", err)
		}
		return "", fmt.Errorf("failed to reach LangSmith: %w", err)
	}
	if id, ok := FindDeploymentIDByName(listed, name); ok {
		return id, nil
	}
	dashboard := ""
	if url, err := c.DashboardURL(ctx); err == nil {
		dashboard = " (" + url + ")"
	}
	// The mda CLI's wording, kept verbatim: a sentence, not a Go error string.
	message := fmt.Sprintf("No Agent Server named '%s' exists in this workspace.\n"+
		"Deploy it with `mda deploy` first, or pass `-n <name>` / `--workspace-id <id>` "+
		"if it lives under a different name or workspace%s.", name, dashboard)
	return "", exitcode.WithCode(errors.New(message), exitcode.NotFound)
}

// DeleteDeployment deletes a deployment, optionally removing its tracing
// project too. It reports false when the deployment is already gone (HTTP
// 404), so teardown can report "nothing to do" instead of failing.
//
// The tracing project LangSmith auto-creates alongside a deployment is a
// separate resource that outlives the deployment. Leaving it behind makes the
// next deploy of the same name fail with a conflict, so callers tearing a
// deployment down should pass deleteTracingProject.
func (c *Client) DeleteDeployment(ctx context.Context, deploymentID string, deleteTracingProject bool) (bool, error) {
	params := []Param{{Key: "delete_tracing_project", Value: strconv.FormatBool(deleteTracingProject)}}
	_, found, err := c.RequestOptional(ctx, c.hostBackendURL, http.MethodDelete, pathDeployment(deploymentID), params, nil)
	return found, err
}

// liveDeployment is the ID and Agent Server URL of deployment, an existing
// deployment as listed, once it has an Agent Server; ok is false before its
// first build.
func liveDeployment(ctx context.Context, c *Client, deployment map[string]any) (id, url string, ok bool, err error) {
	id, ok = deployment["id"].(string)
	if !ok {
		return "", "", false, nil
	}
	// Listings may leave the URL out; the deployment itself has it.
	if url, ok := deploymentRuntimeURL(deployment); ok {
		return id, url, true, nil
	}
	full, err := c.GetDeployment(ctx, id)
	if err != nil {
		return "", "", false, fmt.Errorf("failed to read Agent Server %s: %w", id, err)
	}
	object, _ := full.(map[string]any)
	url, ok = deploymentRuntimeURL(object)
	return id, url, ok, nil
}

// createDeploymentTimeout bounds deployment creation: a first create can
// provision backend resources and routinely exceeds requestTimeout.
const createDeploymentTimeout = 120 * time.Second

// threadProgramController is the controller that runs each thread's program in
// a sandbox deployment.
const threadProgramController = "sandbox-deployments"

// mdaInitiatorClaims are the claims of the user MDA's server names a run for
// (X-LangSmith-Initiator-Claims) that reach the thread program in the run's
// principal: the fields of MDA's ManagedUser that the server resolves from its
// identity headers, as managed_deepagents._deployment_api.INITIATOR_CLAIMS
// lists them.
var mdaInitiatorClaims = []string{
	"mda_user_kind",
	"mda_source_provider",
	"mda_source_thread_id",
	"mda_agent_auth_principal_id",
	"mda_tenant_id",
}

// sandboxDeploymentAuth is a sandbox deployment's auth settings
// (source_config.auth): the claims of the users MDA's server names reach the
// program, and end_users thread access: an end user sees only the threads they
// created, and LangSmith callers with runtime access, MDA's server among them,
// see every thread.
type sandboxDeploymentAuth struct {
	Claims       []string `json:"claims"`
	ThreadAccess string   `json:"thread_access"`
}

func newSandboxDeploymentAuth() *sandboxDeploymentAuth {
	return &sandboxDeploymentAuth{Claims: mdaInitiatorClaims, ThreadAccess: "end_users"}
}

// deploymentAgentPayload is a DeploymentAgent on the wire.
type deploymentAgentPayload struct {
	AgentID     string `json:"agent_id"`
	Environment string `json:"environment"`
}

func newDeploymentAgentPayload(agent DeploymentAgent) *deploymentAgentPayload {
	return &deploymentAgentPayload{AgentID: agent.AgentID, Environment: string(agent.Environment)}
}

// deploymentSourceConfig is the source_config of a deployment request.
type deploymentSourceConfig struct {
	DeploymentType    string                 `json:"deployment_type,omitempty"`
	ResourceSpec      *struct{}              `json:"resource_spec,omitempty"`
	SandboxController string                 `json:"sandbox_controller,omitempty"`
	Auth              *sandboxDeploymentAuth `json:"auth,omitempty"`
}

// deploymentSourceRevisionConfig is the source_revision_config of a deployment
// request; it is an empty object when no field is set.
type deploymentSourceRevisionConfig struct {
	ImageURI            string `json:"image_uri,omitempty"`
	SourceTarballPath   string `json:"source_tarball_path,omitempty"`
	LanggraphConfigPath string `json:"langgraph_config_path,omitempty"`
}

// deploymentPayload is the body of a create or update deployment request, its
// fields in the order the Rust CLI sends them.
type deploymentPayload struct {
	Source               string                         `json:"source,omitempty"`
	SourceConfig         *deploymentSourceConfig        `json:"source_config,omitempty"`
	SourceRevisionConfig deploymentSourceRevisionConfig `json:"source_revision_config"`
	// ManagedDeepAgent is request-only: the host backend gates it on the
	// org's Managed Deep Agents entitlement and persists the marker used for
	// billing and the UI tag.
	ManagedDeepAgent bool                    `json:"managed_deep_agent"`
	Name             *string                 `json:"name,omitempty"`
	Agent            *deploymentAgentPayload `json:"agent,omitempty"`
	// Secrets is always sent: the host backend requires the field, and an
	// empty list is valid.
	Secrets []Secret `json:"secrets"`
}

func deploymentSecrets(secrets []Secret) []Secret {
	if secrets == nil {
		return []Secret{}
	}
	return secrets
}

// expectEntitlementGate marks a deployment write as one whose 403 the caller
// explains: the host backend answers 403 when the organization lacks the
// Managed Deep Agents entitlement, which deploy reports as a plan upsell
// rather than as a credentials problem.
func expectEntitlementGate(ctx context.Context) context.Context {
	return client.ExpectForbidden(ctx)
}

// CreateDeployment creates an internal-source deployment named name and
// returns the created object. The tarball and langgraph.json path are attached
// later by UpdateDeploymentInternalSource.
func (c *Client) CreateDeployment(ctx context.Context, name string, deploymentType DeploymentType, secrets []Secret) (any, error) {
	return c.postDeployment(ctx, &name, nil, deploymentType, secrets)
}

// CreateAgentDeployment is CreateDeployment for an agent environment; the host
// backend names the deployment.
func (c *Client) CreateAgentDeployment(ctx context.Context, agent DeploymentAgent, deploymentType DeploymentType, secrets []Secret) (any, error) {
	return c.postDeployment(ctx, nil, newDeploymentAgentPayload(agent), deploymentType, secrets)
}

func (c *Client) postDeployment(ctx context.Context, name *string, agent *deploymentAgentPayload, deploymentType DeploymentType, secrets []Secret) (any, error) {
	// The caller-selected deployment type is set at creation only.
	config := &deploymentSourceConfig{DeploymentType: deploymentType.WireValue()}
	if deploymentType == DeploymentTypeSandbox {
		config.SandboxController = threadProgramController
		config.Auth = newSandboxDeploymentAuth()
	}
	payload := deploymentPayload{
		Source:           "internal_source",
		SourceConfig:     config,
		ManagedDeepAgent: true,
		Name:             name,
		Agent:            agent,
		Secrets:          deploymentSecrets(secrets),
	}
	created, err := c.RequestWithTimeout(expectEntitlementGate(ctx), c.hostBackendURL, http.MethodPost, pathDeployments, nil, payload, createDeploymentTimeout)
	if err != nil && deploymentType == DeploymentTypeServerless && isUnsupportedServerless(err) {
		return nil, fmt.Errorf("Serverless Agent Servers are not supported in this environment. Use --agent-server-type dedicated for always-on capacity, or --agent-server-type dev to retain legacy deployment behavior: %w", err)
	}
	return created, err
}

// isUnsupportedServerless reports whether err is the host backend refusing a
// scale-to-zero deployment in an environment that cannot run one.
func isUnsupportedServerless(err error) bool {
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest {
		return false
	}
	return strings.Contains(apiErr.Detail, "not supported") &&
		(strings.Contains(apiErr.Detail, "dev_zero") || strings.Contains(strings.ToLower(apiErr.Detail), "scale to zero"))
}

// CreateExternalDeployment creates a deployment from an image in a
// customer-managed registry.
func (c *Client) CreateExternalDeployment(ctx context.Context, name, imageURI string, secrets []Secret) (any, error) {
	return c.postExternalDeployment(ctx, &name, nil, imageURI, secrets)
}

// CreateExternalAgentDeployment creates an agent deployment from an image in a
// customer-managed registry.
func (c *Client) CreateExternalAgentDeployment(ctx context.Context, agent DeploymentAgent, imageURI string, secrets []Secret) (any, error) {
	return c.postExternalDeployment(ctx, nil, newDeploymentAgentPayload(agent), imageURI, secrets)
}

func (c *Client) postExternalDeployment(ctx context.Context, name *string, agent *deploymentAgentPayload, imageURI string, secrets []Secret) (any, error) {
	payload := deploymentPayload{
		Source:               "external_docker",
		SourceConfig:         &deploymentSourceConfig{ResourceSpec: &struct{}{}},
		SourceRevisionConfig: deploymentSourceRevisionConfig{ImageURI: imageURI},
		ManagedDeepAgent:     true,
		Name:                 name,
		Agent:                agent,
		Secrets:              deploymentSecrets(secrets),
	}
	return c.RequestWithTimeout(expectEntitlementGate(ctx), c.hostBackendURL, http.MethodPost, pathDeployments, nil, payload, createDeploymentTimeout)
}

// RequestUploadURL requests a signed upload URL for the source tarball used by
// remote builds.
func (c *Client) RequestUploadURL(ctx context.Context, deploymentID string) (any, error) {
	return c.Request(ctx, c.hostBackendURL, http.MethodPost, pathDeploymentUploadURL(deploymentID), nil, nil)
}

// internalSourceUpdatePayload is the body of UpdateDeploymentInternalSource,
// its fields in the order the Rust CLI sends them.
type internalSourceUpdatePayload struct {
	RevisionSource       string                         `json:"revision_source"`
	SourceRevisionConfig deploymentSourceRevisionConfig `json:"source_revision_config"`
	ManagedDeepAgent     bool                           `json:"managed_deep_agent"`
	SourceConfig         *deploymentSourceConfig        `json:"source_config,omitempty"`
	Secrets              []Secret                       `json:"secrets"`
}

// UpdateDeploymentInternalSource triggers a remote build revision from an
// uploaded source tarball.
//
// The managed-deep-agent marker is sent again, so the host backend re-checks
// the entitlement when an existing deployment skips creation; the deployment
// type is set at create and is not resent. A sandbox deployment's auth
// settings are sent again too, so a deployment created before MDA set them
// gets them.
func (c *Client) UpdateDeploymentInternalSource(ctx context.Context, deploymentID, sourceTarballPath, configPath string, secrets []Secret, sandbox bool) (any, error) {
	payload := internalSourceUpdatePayload{
		RevisionSource: "internal_source",
		SourceRevisionConfig: deploymentSourceRevisionConfig{
			SourceTarballPath:   sourceTarballPath,
			LanggraphConfigPath: configPath,
		},
		ManagedDeepAgent: true,
		Secrets:          deploymentSecrets(secrets),
	}
	if sandbox {
		payload.SourceConfig = &deploymentSourceConfig{Auth: newSandboxDeploymentAuth()}
	}
	return c.Request(expectEntitlementGate(ctx), c.hostBackendURL, http.MethodPatch, pathDeployment(deploymentID), nil, payload)
}

// UpdateDeploymentExternalImage creates a new revision from a customer-managed
// image.
func (c *Client) UpdateDeploymentExternalImage(ctx context.Context, deploymentID, imageURI string, secrets []Secret) (any, error) {
	payload := deploymentPayload{
		SourceRevisionConfig: deploymentSourceRevisionConfig{ImageURI: imageURI},
		ManagedDeepAgent:     true,
		Secrets:              deploymentSecrets(secrets),
	}
	return c.Request(expectEntitlementGate(ctx), c.hostBackendURL, http.MethodPatch, pathDeployment(deploymentID), nil, payload)
}

// ListRevisions lists a deployment's revisions, newest first.
func (c *Client) ListRevisions(ctx context.Context, deploymentID string, limit uint32) (any, error) {
	params := []Param{{Key: "limit", Value: strconv.FormatUint(uint64(limit), 10)}}
	return c.Request(ctx, c.hostBackendURL, http.MethodGet, pathDeploymentRevisions(deploymentID), params, nil)
}

// GetRevision reads one revision, which is expected to carry a status.
func (c *Client) GetRevision(ctx context.Context, deploymentID, revisionID string) (any, error) {
	return c.Request(ctx, c.hostBackendURL, http.MethodGet, pathDeploymentRevision(deploymentID, revisionID), nil, nil)
}
