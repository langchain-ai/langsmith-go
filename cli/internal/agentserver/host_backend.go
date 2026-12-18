package agentserver

// Port of langgraph_cli/host_backend.py: where the deployment service of a
// LangSmith installation lives, and the requests the deploy commands send
// it. The Python client sends an API key itself; this one goes through the
// langsmith CLI's client (internal/hostbackend), which attaches the API key or
// the signed-in profile's OAuth token and the workspace.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
	"github.com/langchain-ai/langsmith-go/option"
)

const (
	cloudControlPlaneURL  = "https://api.host.langchain.com"
	cloudDashboardURL     = "https://smith.langchain.com"
	cloudDomain           = "langchain.com"
	cloudAPIHost          = "api.smith.langchain.com"
	cloudControlPlaneHost = "api.host.langchain.com"
	cloudDashboardHost    = "smith.langchain.com"
	cloudLangSmithAPIURL  = "https://" + cloudAPIHost
	controlPlanePath      = "/api-host"
	instanceInfoPath      = "/api/v1/info"
	hostBackendPageSize   = 100

	workspaceLookupTimeout = 5 * time.Second
)

var (
	langSmithAPIPaths = []string{"/api/v1", "/api"}
	localHostnames    = []string{"localhost", "127.0.0.1"}
)

// urlHostname is urlparse(url).hostname: lower-cased, without a port, "" when
// there is none.
func urlHostname(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(parsed.Hostname())
}

func isLocalHostname(hostname string) bool {
	for _, local := range localHostnames {
		if hostname == local {
			return true
		}
	}
	return false
}

// controlPlaneEndpoints is where one installation's deployment service is.
type controlPlaneEndpoints struct {
	// ControlPlaneURL is the host backend's base URL.
	ControlPlaneURL string
	// DashboardURL is the LangSmith UI that shows its deployments.
	DashboardURL string
	// InfoURL is the instance's /info on a data plane, "" off one.
	InfoURL string
}

// resolveControlPlane picks the deployment service: hostURL when given, else
// the one that belongs to the LangSmith endpoint, else LangSmith Cloud's.
func resolveControlPlane(hostURL, langsmithEndpoint string) controlPlaneEndpoints {
	if hostURL != "" {
		return controlPlaneFromURL(hostURL)
	}
	if langsmithEndpoint != "" {
		return controlPlaneFromLangSmithEndpoint(langsmithEndpoint)
	}
	return controlPlaneEndpoints{ControlPlaneURL: cloudControlPlaneURL, DashboardURL: cloudDashboardURL}
}

// isCloud reports whether the deployment service is LangSmith Cloud's.
func (e controlPlaneEndpoints) isCloud() bool {
	hostname := urlHostname(e.ControlPlaneURL)
	return hostname == cloudControlPlaneHost || strings.HasSuffix(hostname, "."+cloudControlPlaneHost)
}

func controlPlaneFromURL(raw string) controlPlaneEndpoints {
	controlPlaneURL := strings.TrimRight(raw, "/")
	hostname := urlHostname(controlPlaneURL)
	if strings.HasSuffix(controlPlaneURL, controlPlanePath) {
		return controlPlaneEndpoints{ControlPlaneURL: controlPlaneURL, DashboardURL: strings.TrimSuffix(controlPlaneURL, controlPlanePath)}
	}
	if isLocalHostname(hostname) {
		return controlPlaneEndpoints{ControlPlaneURL: controlPlaneURL, DashboardURL: controlPlaneURL}
	}
	return controlPlaneEndpoints{ControlPlaneURL: controlPlaneURL, DashboardURL: cloudDashboardFor(hostname)}
}

func controlPlaneFromLangSmithEndpoint(endpoint string) controlPlaneEndpoints {
	hostname := urlHostname(endpoint)
	if hostname == cloudDomain || strings.HasSuffix(hostname, "."+cloudDomain) {
		return controlPlaneFromURL("https://" + cloudControlPlaneHostFor(hostname))
	}
	root := langSmithAPIURL(endpoint)
	return controlPlaneEndpoints{ControlPlaneURL: root + controlPlanePath, DashboardURL: root}
}

// controlPlaneOnDataPlane is the deployment service of a workspace whose
// data plane is at dataPlaneURL. The dashboard stays LangSmith's own.
func controlPlaneOnDataPlane(dataPlaneURL, langsmithEndpoint string) (controlPlaneEndpoints, error) {
	if err := requireHTTPS(dataPlaneURL); err != nil {
		return controlPlaneEndpoints{}, err
	}
	if langsmithEndpoint != "" && urlHostname(langsmithEndpoint) == urlHostname(dataPlaneURL) {
		langsmithEndpoint = ""
	}
	root := strings.TrimRight(dataPlaneURL, "/")
	return controlPlaneEndpoints{
		ControlPlaneURL: root + controlPlanePath,
		DashboardURL:    resolveControlPlane("", langsmithEndpoint).DashboardURL,
		InfoURL:         root + instanceInfoPath,
	}, nil
}

func controlPlaneForWorkspace(dataPlaneURL, langsmithEndpoint string) (controlPlaneEndpoints, error) {
	if dataPlaneURL != "" {
		return controlPlaneOnDataPlane(dataPlaneURL, langsmithEndpoint)
	}
	return resolveControlPlane("", langsmithEndpoint), nil
}

// requireHTTPS refuses a data plane URL that would carry credentials in the
// clear. A local one may use http.
func requireHTTPS(raw string) error {
	parsed, err := url.Parse(raw)
	if err == nil && (parsed.Scheme == "https" || (parsed.Scheme == "http" && isLocalHostname(strings.ToLower(parsed.Hostname())))) {
		return nil
	}
	return fmt.Errorf("Refusing to send your LangSmith credentials to the data plane at %s: data plane URLs must use https.", raw)
}

// langSmithAPIURL is the root of the LangSmith API an endpoint names, without
// its /api or /api/v1 path.
func langSmithAPIURL(langsmithEndpoint string) string {
	if langsmithEndpoint == "" {
		return cloudLangSmithAPIURL
	}
	trimmed := strings.TrimRight(langsmithEndpoint, "/")
	scheme, rest, found := strings.Cut(trimmed, "://")
	if !found {
		// urlparse reads a URL without a scheme as a bare path.
		return "://" + withoutAPIPath(trimmed)
	}
	netloc, path := rest, ""
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		netloc, path = rest[:i], rest[i:]
		if j := strings.IndexAny(path, "?#"); j >= 0 {
			path = path[:j]
		}
	}
	return strings.ToLower(scheme) + "://" + netloc + withoutAPIPath(path)
}

func withoutAPIPath(path string) string {
	for _, apiPath := range langSmithAPIPaths {
		if strings.HasSuffix(path, apiPath) {
			return strings.TrimSuffix(path, apiPath)
		}
	}
	return path
}

func cloudControlPlaneHostFor(langsmithAPIHost string) string {
	if strings.HasSuffix(langsmithAPIHost, "."+cloudAPIHost) {
		return strings.TrimSuffix(langsmithAPIHost, cloudAPIHost) + cloudControlPlaneHost
	}
	return cloudControlPlaneHost
}

func cloudDashboardFor(controlPlaneHost string) string {
	if strings.HasSuffix(controlPlaneHost, "."+cloudControlPlaneHost) {
		region := strings.TrimSuffix(controlPlaneHost, "."+cloudControlPlaneHost)
		return "https://" + region + "." + cloudDashboardHost
	}
	return cloudDashboardURL
}

// hostBackendError is an error response, or a failed request, from the host
// backend.
type hostBackendError struct {
	Message string
	// Status is the HTTP status, 0 when the request got no response.
	Status int
	// Detail is the response's `detail` when it is a string.
	Detail string
}

func (e *hostBackendError) Error() string { return e.Message }

func asHostBackendError(err error) (*hostBackendError, bool) {
	for err != nil {
		if typed, ok := err.(*hostBackendError); ok {
			return typed, true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return nil, false
		}
		err = unwrapper.Unwrap()
	}
	return nil, false
}

func newHostBackendError(message string, status int, detail string) error {
	err := &hostBackendError{Message: message, Status: status, Detail: detail}
	if status == 0 {
		return err
	}
	// WithHTTPStatus lets the langsmith exit codes see the status.
	return client.WithHTTPStatus(err, status)
}

// errorDetail is the `detail` of an error body when it is a string.
func errorDetail(body []byte) string {
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return ""
	}
	object, _ := decoded.(map[string]any)
	detail, _ := object["detail"].(string)
	return detail
}

// workspace is one LangSmith workspace the credentials can reach.
type workspace struct {
	ID string
	// DataPlaneURL is "" for a workspace on the installation's own plane.
	DataPlaneURL string
}

// sameWorkspaceID compares two workspace IDs as UUIDs when both are.
func sameWorkspaceID(a, b string) bool {
	canonical := func(id string) string {
		compact := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(id), "-", ""))
		compact = strings.TrimPrefix(strings.TrimPrefix(compact, "urn:uuid:"), "{")
		compact = strings.TrimSuffix(compact, "}")
		if len(compact) != 32 {
			return id
		}
		for _, c := range compact {
			if !strings.ContainsRune("0123456789abcdef", c) {
				return id
			}
		}
		return compact
	}
	return canonical(a) == canonical(b)
}

// instanceFlags is what a data plane can run.
type instanceFlags struct {
	ScaleToZero bool
	Dedicated   bool
	CLIBuilds   bool
}

func instanceFlagsFromInfo(info any) instanceFlags {
	object, _ := info.(map[string]any)
	flags, _ := object["instance_flags"].(map[string]any)
	return instanceFlags{
		ScaleToZero: flags["deployments_scale_to_zero_supported"] == true,
		Dedicated:   flags["deployments_dedicated_supported"] == true,
		CLIBuilds:   flags["deployments_cli_builds_supported"] == true,
	}
}

// hostBackendClient sends the deploy commands' requests to one deployment
// service as one set of credentials.
type hostBackendClient struct {
	transport *hostbackend.Transport
	endpoints controlPlaneEndpoints
	// credentials is where the credentials came from, for messages.
	credentials projectauth.CredentialSource
}

func newHostBackendClient(endpoints controlPlaneEndpoints, options client.Options, tenantID string) *hostBackendClient {
	return &hostBackendClient{endpoints: endpoints, transport: hostbackend.NewTransport(options, tenantID)}
}

// request sends one JSON request to baseURL and decodes the answer.
func (c *hostBackendClient) request(ctx context.Context, baseURL, method, path string, params []hostbackend.Param, payload any) (any, error) {
	return sendJSON(ctx, c.transport, baseURL, method, path, params, payload, hostbackend.RequestTimeout)
}

func sendJSON(ctx context.Context, transport *hostbackend.Transport, baseURL, method, path string, params []hostbackend.Param, payload any, timeout time.Duration) (any, error) {
	status, body, err := transport.Send(ctx, baseURL, method, path, params, payload, timeout)
	if err != nil {
		return nil, newHostBackendError(err.Error(), 0, "")
	}
	if status < 200 || status > 299 {
		detail := errorDetail(body)
		reason := detail
		if reason == "" {
			reason = string(body)
		}
		if reason == "" {
			reason = strconv.Itoa(status)
		}
		return nil, newHostBackendError(fmt.Sprintf("%s %s failed with status %d: %s", method, path, status, reason), status, detail)
	}
	if len(body) == 0 {
		return nil, nil
	}
	var decoded any
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, newHostBackendError(fmt.Sprintf("Failed to decode response from %s: %v", path, err), 0, "")
	}
	return decoded, nil
}

func (c *hostBackendClient) call(ctx context.Context, method, path string, params []hostbackend.Param, payload any) (any, error) {
	return c.request(ctx, c.endpoints.ControlPlaneURL, method, path, params, payload)
}

func (c *hostBackendClient) callObject(ctx context.Context, method, path string, params []hostbackend.Param, payload any) (map[string]any, error) {
	decoded, err := c.call(ctx, method, path, params, payload)
	if err != nil {
		return nil, err
	}
	object, _ := decoded.(map[string]any)
	return object, nil
}

// instanceFlags is the data plane's capabilities; ok is false when the
// deployment service is not on a data plane.
func (c *hostBackendClient) instanceFlags(ctx context.Context) (flags instanceFlags, ok bool, err error) {
	if c.endpoints.InfoURL == "" {
		return instanceFlags{}, false, nil
	}
	base := strings.TrimSuffix(c.endpoints.InfoURL, instanceInfoPath)
	info, err := c.request(ctx, base, http.MethodGet, instanceInfoPath, nil, nil)
	if err != nil {
		return instanceFlags{}, false, err
	}
	return instanceFlagsFromInfo(info), true, nil
}

func resourcesOf(payload any) []map[string]any {
	object, _ := payload.(map[string]any)
	list, _ := object["resources"].([]any)
	var out []map[string]any
	for _, item := range list {
		if resource, ok := item.(map[string]any); ok {
			out = append(out, resource)
		}
	}
	return out
}

// everyPage reads a list endpoint to its end.
func (c *hostBackendClient) everyPage(ctx context.Context, path string, filters []hostbackend.Param) ([]map[string]any, error) {
	var resources []map[string]any
	seen := map[string]bool{}
	for {
		params := append(append([]hostbackend.Param{}, filters...),
			hostbackend.Param{Key: "limit", Value: strconv.Itoa(hostBackendPageSize)},
			hostbackend.Param{Key: "offset", Value: strconv.Itoa(len(resources))})
		payload, err := c.call(ctx, http.MethodGet, path, params, nil)
		if err != nil {
			return nil, err
		}
		page := resourcesOf(payload)
		fresh := false
		for _, resource := range page {
			if !seen[fmt.Sprint(resource["id"])] {
				fresh = true
			}
		}
		if len(page) > 0 && !fresh {
			return nil, newHostBackendError(fmt.Sprintf(
				"GET %s returned the same resources again: this control plane ignores 'offset', so the CLI cannot read past the first page.", path), 0, "")
		}
		for _, resource := range page {
			seen[fmt.Sprint(resource["id"])] = true
		}
		resources = append(resources, page...)
		if len(page) < hostBackendPageSize {
			return resources, nil
		}
	}
}

type deploymentFilters struct {
	Name, NameContains, AgentID, AgentEnvironment *string
}

func (c *hostBackendClient) listDeployments(ctx context.Context, filters deploymentFilters) ([]map[string]any, error) {
	var params []hostbackend.Param
	for _, given := range []struct {
		key   string
		value *string
	}{
		{"name", filters.Name}, {"name_contains", filters.NameContains},
		{"agent_id", filters.AgentID}, {"agent_environment", filters.AgentEnvironment},
	} {
		if given.value != nil {
			params = append(params, hostbackend.Param{Key: given.key, Value: *given.value})
		}
	}
	return c.everyPage(ctx, "/v2/deployments", params)
}

func (c *hostBackendClient) getListener(ctx context.Context, listenerID string) (map[string]any, error) {
	return c.callObject(ctx, http.MethodGet, "/v2/listeners/"+listenerID, nil, nil)
}

func (c *hostBackendClient) listListeners(ctx context.Context) ([]map[string]any, error) {
	return c.everyPage(ctx, "/v2/listeners", nil)
}

func (c *hostBackendClient) getDeployment(ctx context.Context, deploymentID string) (map[string]any, error) {
	return c.callObject(ctx, http.MethodGet, "/v2/deployments/"+deploymentID, nil, nil)
}

func (c *hostBackendClient) deleteDeployment(ctx context.Context, deploymentID string) error {
	_, err := c.call(ctx, http.MethodDelete, "/v2/deployments/"+deploymentID, nil, nil)
	return err
}

// createDeployment creates an Agent Server. agent names the logical agent it
// belongs to in place of a name.
func (c *hostBackendClient) createDeployment(ctx context.Context, name *string, source string, sourceConfig, sourceRevisionConfig map[string]any, secrets []map[string]string, agent map[string]string) (map[string]any, error) {
	payload := map[string]any{
		"source":                 source,
		"source_config":          sourceConfig,
		"source_revision_config": sourceRevisionConfig,
	}
	if agent != nil {
		payload["agent"] = agent
	} else if name != nil {
		payload["name"] = *name
	} else {
		payload["name"] = nil
	}
	if secrets != nil {
		payload["secrets"] = secrets
	}
	return c.callObject(ctx, http.MethodPost, "/v2/deployments", nil, payload)
}

// requestPushToken asks for a token to push the image with. The body says
// this client logs in with the returned `username` and pushes to
// `repository_url`, which LangSmith on AWS requires.
func (c *hostBackendClient) requestPushToken(ctx context.Context, deploymentID string) (map[string]any, error) {
	return c.callObject(ctx, http.MethodPost, "/v2/deployments/"+deploymentID+"/push-token", nil,
		map[string]any{"supports_registry_username": true})
}

// requestUploadURL asks for a signed URL to upload the source tarball to.
// The body says this client sends the returned `upload_headers` with the
// upload, which some storage requires.
func (c *hostBackendClient) requestUploadURL(ctx context.Context, deploymentID string) (map[string]any, error) {
	return c.callObject(ctx, http.MethodPost, "/v2/deployments/"+deploymentID+"/upload-url", nil,
		map[string]any{"supports_upload_headers": true})
}

func withSecretsToReplace(payload map[string]any, secrets []map[string]string) {
	if len(secrets) > 0 {
		payload["secrets"] = secrets
	}
}

// updateDeployment starts a revision that runs imageURI.
func (c *hostBackendClient) updateDeployment(ctx context.Context, deploymentID, imageURI, revisionSource string, secrets []map[string]string, trackedPackages []string) (map[string]any, error) {
	payload := map[string]any{"source_revision_config": map[string]any{"image_uri": imageURI}}
	if revisionSource != "" {
		payload["revision_source"] = revisionSource
	}
	if len(trackedPackages) > 0 {
		payload["tracked_packages"] = trackedPackages
	}
	withSecretsToReplace(payload, secrets)
	return c.callObject(ctx, http.MethodPatch, "/v2/deployments/"+deploymentID, nil, payload)
}

// updateDeploymentInternalSource starts a remote build of an uploaded
// tarball. installCommand and buildCommand are sent when not nil.
func (c *hostBackendClient) updateDeploymentInternalSource(ctx context.Context, deploymentID, sourceTarballPath, configPath string, secrets []map[string]string, installCommand, buildCommand *string, trackedPackages []string) (map[string]any, error) {
	payload := map[string]any{
		"revision_source": "internal_source",
		"source_revision_config": map[string]any{
			"source_tarball_path":   sourceTarballPath,
			"langgraph_config_path": configPath,
		},
	}
	if len(trackedPackages) > 0 {
		payload["tracked_packages"] = trackedPackages
	}
	sourceConfig := map[string]any{}
	if installCommand != nil {
		sourceConfig["install_command"] = *installCommand
	}
	if buildCommand != nil {
		sourceConfig["build_command"] = *buildCommand
	}
	if len(sourceConfig) > 0 {
		payload["source_config"] = sourceConfig
	}
	withSecretsToReplace(payload, secrets)
	return c.callObject(ctx, http.MethodPatch, "/v2/deployments/"+deploymentID, nil, payload)
}

func (c *hostBackendClient) listRevisions(ctx context.Context, deploymentID string, limit int) ([]map[string]any, error) {
	payload, err := c.call(ctx, http.MethodGet, "/v2/deployments/"+deploymentID+"/revisions",
		[]hostbackend.Param{{Key: "limit", Value: strconv.Itoa(limit)}}, nil)
	if err != nil {
		return nil, err
	}
	return resourcesOf(payload), nil
}

func (c *hostBackendClient) getRevision(ctx context.Context, deploymentID, revisionID string) (map[string]any, error) {
	return c.callObject(ctx, http.MethodGet, "/v2/deployments/"+deploymentID+"/revisions/"+revisionID, nil, nil)
}

// getDeploymentMetrics returns the raw response body, so that the order of
// its sections and charts is kept.
func (c *hostBackendClient) getDeploymentMetrics(ctx context.Context, deploymentID string, params []hostbackend.Param) ([]byte, error) {
	path := "/v2/deployments/" + deploymentID + "/metrics"
	status, body, err := c.transport.Send(ctx, c.endpoints.ControlPlaneURL, http.MethodGet, path, params, nil, hostbackend.RequestTimeout)
	if err != nil {
		return nil, newHostBackendError(err.Error(), 0, "")
	}
	if status < 200 || status > 299 {
		detail := errorDetail(body)
		reason := detail
		if reason == "" {
			reason = string(body)
		}
		if reason == "" {
			reason = strconv.Itoa(status)
		}
		return nil, newHostBackendError(fmt.Sprintf("GET %s failed with status %d: %s", path, status, reason), status, detail)
	}
	return body, nil
}

func (c *hostBackendClient) getBuildLogs(ctx context.Context, projectID, revisionID string, payload map[string]any) (any, error) {
	return c.call(ctx, http.MethodPost, "/v1/projects/"+projectID+"/revisions/"+revisionID+"/build_logs", nil, payload)
}

func (c *hostBackendClient) getDeployLogs(ctx context.Context, projectID string, payload map[string]any, revisionID string) (any, error) {
	path := "/v1/projects/" + projectID + "/deploy_logs"
	if revisionID != "" {
		path = "/v1/projects/" + projectID + "/revisions/" + revisionID + "/deploy_logs"
	}
	return c.call(ctx, http.MethodPost, path, nil, payload)
}

// listWorkspaces returns the live workspaces the credentials reach on the
// LangSmith API at apiURL.
func listWorkspaces(ctx context.Context, options client.Options, apiURL string) ([]workspace, error) {
	origin, prefix, err := hostbackend.SplitBaseURL(apiURL)
	if err != nil {
		return nil, err
	}
	// No workspace is named: the list is of every workspace the credentials
	// reach.
	sdk := hostbackend.NewTransport(options, "").Origin(origin).SDK
	listed, err := sdk.Workspaces.ListV1(ctx, langsmith.WorkspaceListV1Params{}, //nolint:staticcheck // stays on v1 with mda until the SDK switches callers to ListV2
		option.WithBaseURL(origin+prefix+"/"), option.WithHeaderDel("X-Tenant-Id"),
		option.WithRequestTimeout(workspaceLookupTimeout), option.WithMaxRetries(0),
		// As for the deployment service's requests: the credentials are not
		// resent to where a redirect points.
		option.WithHTTPClient(&http.Client{
			Transport:     http.DefaultTransport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}))
	if err != nil {
		return nil, err
	}
	var out []workspace
	if listed == nil {
		return out, nil
	}
	for _, entry := range *listed {
		if entry.ID == "" || entry.IsDeleted {
			continue
		}
		out = append(out, workspace{ID: entry.ID, DataPlaneURL: strings.TrimRight(entry.DataPlaneURL, "/")})
	}
	return out, nil
}

// pyTruthyJSON is bool(value) for a value decoded by encoding/json.
func pyTruthyJSON(value any) bool {
	switch value := value.(type) {
	case nil:
		return false
	case bool:
		return value
	case string:
		return value != ""
	case float64:
		return value != 0
	case []any:
		return len(value) > 0
	case map[string]any:
		return len(value) > 0
	}
	return true
}
