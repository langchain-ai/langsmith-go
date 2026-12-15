package mda

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

// hostStub serves one canned response from a host backend and returns a client
// for it; the platform API is unroutable.
func hostStub(t *testing.T, status int, body string) (*Client, *stubServer) {
	t.Helper()
	stub := newStubServer(t, func(recordedRequest) (int, string) { return status, body })
	return testClient(t, stub.URL, "http://unused.invalid", "tenant"), stub
}

func requestJSONBody(t *testing.T, request recordedRequest) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal([]byte(request.Body), &body); err != nil {
		t.Fatalf("request body %q: %v", request.Body, err)
	}
	return body
}

func TestCreateDeploymentSendsTheWireTypeAndKeepsTheManagedDeepAgentFlag(t *testing.T) {
	for _, tc := range []struct {
		deploymentType DeploymentType
		wire           string
	}{
		{DeploymentTypeServerless, "dev_zero"},
		{DeploymentTypeDedicated, "prod"},
		// The legacy value is preserved.
		{DeploymentTypeDev, "dev"},
	} {
		c, stub := hostStub(t, 200, `{"id":"deployment-1"}`)
		if _, err := c.CreateDeployment(context.Background(), "agent", tc.deploymentType, nil); err != nil {
			t.Fatal(err)
		}
		request := stub.recorded()[0]
		if request.Method != "POST" || request.Path != "/v2/deployments" {
			t.Errorf("request = %s %s", request.Method, request.Path)
		}
		// The caller-selected deployment type is sent, and the deployment is
		// still tagged with the request-only managed_deep_agent flag.
		want := `{"source":"internal_source","source_config":{"deployment_type":"` + tc.wire +
			`"},"source_revision_config":{},"managed_deep_agent":true,"name":"agent","secrets":[]}`
		if request.Body != want {
			t.Errorf("body = %s\nwant   %s", request.Body, want)
		}
	}
}

func TestCreateDeploymentExplainsUnsupportedServerlessWithoutLosingTheAPIError(t *testing.T) {
	for _, detail := range []string{
		"Scale to zero deployments are not supported in AWS environments",
		"Scale to zero deployments are not supported in Azure environments",
		"dev_zero deployments are not supported in self-hosted or hybrid environments",
	} {
		body, _ := json.Marshal(map[string]string{"detail": detail})
		c, _ := hostStub(t, 400, string(body))

		_, err := c.CreateDeployment(context.Background(), "agent", DeploymentTypeServerless, nil)
		if err == nil {
			t.Fatal("no error")
		}
		for _, flag := range []string{"--agent-server-type dedicated", "--agent-server-type dev"} {
			if !strings.Contains(err.Error(), flag) {
				t.Errorf("error %q does not name %s", err, flag)
			}
		}
		var apiErr *APIError
		if !errors.As(err, &apiErr) || apiErr.Status != http.StatusBadRequest || apiErr.Detail != detail {
			t.Errorf("api error = %+v", apiErr)
		}
	}
}

func TestCreateAgentDeploymentSendsAgentInsteadOfName(t *testing.T) {
	c, stub := hostStub(t, 200, `{"id":"deployment-1","name":"generated"}`)
	agent := DeploymentAgent{AgentID: "customer-support", Environment: AgentEnvironmentStaging}

	if _, err := c.CreateAgentDeployment(context.Background(), agent, DeploymentTypeServerless, nil); err != nil {
		t.Fatal(err)
	}
	body := requestJSONBody(t, stub.recorded()[0])
	want := map[string]any{"agent_id": "customer-support", "environment": "staging"}
	if !reflect.DeepEqual(body["agent"], want) {
		t.Errorf("agent = %v", body["agent"])
	}
	if _, named := body["name"]; named {
		t.Errorf("body names the deployment: %v", body)
	}
}

func TestCreateExternalDeploymentSendsImageSource(t *testing.T) {
	c, stub := hostStub(t, 200, `{"id":"deployment-1"}`)
	image := "registry.example/agent@sha256:" + strings.Repeat("a", 64)

	if _, err := c.CreateExternalDeployment(context.Background(), "agent", image, []Secret{{Name: "KEY", Value: "value"}}); err != nil {
		t.Fatal(err)
	}
	request := stub.recorded()[0]
	want := `{"source":"external_docker","source_config":{"resource_spec":{}},"source_revision_config":{"image_uri":"` + image +
		`"},"managed_deep_agent":true,"name":"agent","secrets":[{"name":"KEY","value":"value"}]}`
	if request.Method != "POST" || request.Path != "/v2/deployments" || request.Body != want {
		t.Errorf("request = %s %s %s\nwant body %s", request.Method, request.Path, request.Body, want)
	}

	c, stub = hostStub(t, 200, `{"id":"deployment-1"}`)
	agent := DeploymentAgent{AgentID: "customer-support", Environment: AgentEnvironmentProduction}
	if _, err := c.CreateExternalAgentDeployment(context.Background(), agent, image, nil); err != nil {
		t.Fatal(err)
	}
	body := requestJSONBody(t, stub.recorded()[0])
	if _, named := body["name"]; named || body["source"] != "external_docker" ||
		!reflect.DeepEqual(body["agent"], map[string]any{"agent_id": "customer-support", "environment": "production"}) {
		t.Errorf("agent body = %v", body)
	}
}

func TestUpdateExternalDeploymentSendsImageRevisionWithoutRevisionSource(t *testing.T) {
	c, stub := hostStub(t, 200, `{"id":"deployment-1"}`)
	image := "registry.example/agent@sha256:" + strings.Repeat("b", 64)

	if _, err := c.UpdateDeploymentExternalImage(context.Background(), "deployment-1", image, nil); err != nil {
		t.Fatal(err)
	}
	request := stub.recorded()[0]
	want := `{"source_revision_config":{"image_uri":"` + image + `"},"managed_deep_agent":true,"secrets":[]}`
	if request.Method != "PATCH" || request.Path != "/v2/deployments/deployment-1" || request.Body != want {
		t.Errorf("request = %s %s %s", request.Method, request.Path, request.Body)
	}
}

// The entitlement gate has to reach deploy as a typed error, not just a
// message: that is what lets deploy report it as a plan upsell.
func TestCreateDeploymentReportsAnEntitlementGateAsATypedError(t *testing.T) {
	c, _ := hostStub(t, 403, `{"detail":"Managed Deep Agents is not enabled for this organization"}`)

	_, err := c.CreateDeployment(context.Background(), "agent", DeploymentTypeServerless, nil)

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("no typed API error in %v", err)
	}
	if apiErr.Status != http.StatusForbidden || apiErr.Detail != "Managed Deep Agents is not enabled for this organization" {
		t.Errorf("api error = %+v", apiErr)
	}
}

func TestUpdateInternalSourceSendsManagedDeepAgentFlag(t *testing.T) {
	c, stub := hostStub(t, 200, `{"latest_revision_id":"revision-1"}`)

	if _, err := c.UpdateDeploymentInternalSource(context.Background(), "deployment-1", "source.tar.gz", "langgraph.json", nil, false); err != nil {
		t.Fatal(err)
	}
	request := stub.recorded()[0]
	// The update carries the flag but does not resend source_config (the
	// deployment type is fixed at create time).
	want := `{"revision_source":"internal_source","source_revision_config":{"source_tarball_path":"source.tar.gz",` +
		`"langgraph_config_path":"langgraph.json"},"managed_deep_agent":true,"secrets":[]}`
	if request.Method != "PATCH" || request.Path != "/v2/deployments/deployment-1" || request.Body != want {
		t.Errorf("request = %s %s %s", request.Method, request.Path, request.Body)
	}
}

func TestASandboxDeploymentSendsItsAuthSettingsOnCreateAndUpdate(t *testing.T) {
	claims := []any{}
	for _, claim := range mdaInitiatorClaims {
		claims = append(claims, claim)
	}
	auth := map[string]any{"claims": claims, "thread_access": "end_users"}

	c, stub := hostStub(t, 200, `{"id":"deployment-1"}`)
	if _, err := c.CreateDeployment(context.Background(), "agent", DeploymentTypeSandbox, nil); err != nil {
		t.Fatal(err)
	}
	config, _ := requestJSONBody(t, stub.recorded()[0])["source_config"].(map[string]any)
	want := map[string]any{"deployment_type": "sandbox", "sandbox_controller": "sandbox-deployments", "auth": auth}
	if !reflect.DeepEqual(config, want) {
		t.Errorf("create source_config = %v", config)
	}

	c, stub = hostStub(t, 200, `{"latest_revision_id":"revision-1"}`)
	if _, err := c.UpdateDeploymentInternalSource(context.Background(), "deployment-1", "source.tar.gz", "langgraph.json", nil, true); err != nil {
		t.Fatal(err)
	}
	config, _ = requestJSONBody(t, stub.recorded()[0])["source_config"].(map[string]any)
	if !reflect.DeepEqual(config, map[string]any{"auth": auth}) {
		t.Errorf("update source_config = %v", config)
	}
}

func TestUploadURLAndRevisionRoutes(t *testing.T) {
	c, stub := hostStub(t, 200, `{}`)
	ctx := context.Background()
	if _, err := c.RequestUploadURL(ctx, "deployment-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.ListRevisions(ctx, "deployment-1", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := c.GetRevision(ctx, "deployment-1", "revision-1"); err != nil {
		t.Fatal(err)
	}
	var calls []string
	for _, request := range stub.recorded() {
		call := request.Method + " " + request.Path
		if request.Query != "" {
			call += "?" + request.Query
		}
		calls = append(calls, call)
	}
	want := []string{
		"POST /v2/deployments/deployment-1/upload-url",
		"GET /v2/deployments/deployment-1/revisions?limit=1",
		"GET /v2/deployments/deployment-1/revisions/revision-1",
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %v", calls)
	}
	if upload := stub.recorded()[0]; upload.Body != "" {
		t.Errorf("upload-url body = %q", upload.Body)
	}
}

func TestRequireStr(t *testing.T) {
	value := map[string]any{"id": "deployment-1", "count": json.Number("1")}
	if got, err := requireStr(value, "id", "create deployment"); got != "deployment-1" || err != nil {
		t.Errorf("id = %q, %v", got, err)
	}
	for _, key := range []string{"count", "name"} {
		_, err := requireStr(value, key, "create deployment")
		if err == nil || err.Error() != "create deployment: response missing string field '"+key+"'" {
			t.Errorf("%s: err = %v", key, err)
		}
	}
}
