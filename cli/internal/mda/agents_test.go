package mda

import (
	"context"
	"strings"
	"testing"
)

// cannedResponse is one response of a stub that answers requests in order.
type cannedResponse struct {
	status int
	body   string
}

// platformSequence serves responses in order from a platform API and returns a
// client for it, scoped to workspace "tenant"; the host backend is unroutable.
func platformSequence(t *testing.T, responses ...cannedResponse) (*Client, *stubServer) {
	t.Helper()
	next := 0
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		if next >= len(responses) {
			return 500, `{"detail":"unexpected request"}`
		}
		response := responses[next]
		next++
		return response.status, response.body
	})
	return testClient(t, "http://unused.invalid", stub.URL, "tenant"), stub
}

const (
	notFoundBody  = `{"detail":"not found"}`
	agentPageBody = `{"items":[{"id":"actual-agent","tag_value_id":null}],"next_cursor":null}`
)

func agentDetailBody(environments string) string {
	return `{"id":"actual-agent","agent_uuid":"agent-uuid","environments":` + environments + `}`
}

func TestLocalEnvironmentProjectCreatesAMissingAgent(t *testing.T) {
	c, stub := platformSequence(t,
		cannedResponse{404, notFoundBody},
		cannedResponse{201, `{"id":"research"}`},
		cannedResponse{200, `{"environment":"LOCAL","tracer_session_name":"research-local"}`},
	)

	project, err := c.LocalEnvironmentProject(context.Background(), "research")
	if err != nil || project != "research-local" {
		t.Fatalf("project = %q, err = %v", project, err)
	}
	requests := stub.recorded()
	if len(requests) != 3 {
		t.Fatalf("requests = %d", len(requests))
	}
	for i, path := range []string{"/api/v1/agents/research/environments", "/api/v1/agents", "/api/v1/agents/research/environments"} {
		if requests[i].Method != "POST" || requests[i].Path != path {
			t.Errorf("request %d = %s %s", i, requests[i].Method, requests[i].Path)
		}
	}
	if requests[0].Body != `{"environment":"LOCAL"}` || requests[1].Body != `{"id":"research","source_type":"MDA"}` {
		t.Errorf("bodies = %s, %s", requests[0].Body, requests[1].Body)
	}
}

func TestDeploymentAgentTagUsesTheRegisteredAgentNotTheDeploymentName(t *testing.T) {
	c, stub := platformSequence(t, cannedResponse{200, `{"items":[{"id":"actual-agent","tag_value_id":"agent-tag"}],"next_cursor":null}`})

	tag, ok, err := c.DeploymentAgentTagValueID(context.Background(), "deployment-id")
	if err != nil || !ok || tag != "agent-tag" {
		t.Fatalf("tag = %q, %v, %v", tag, ok, err)
	}
	lookup := stub.recorded()[0]
	if lookup.Method != "GET" || lookup.Path != "/api/v1/agents" || lookup.Query != "runtime_binding_source_id=deployment-id&source_type=MDA" {
		t.Errorf("lookup = %s %s?%s", lookup.Method, lookup.Path, lookup.Query)
	}
	if lookup.Header.Get("X-Tenant-Id") != "tenant" {
		t.Errorf("tenant header = %q", lookup.Header.Get("X-Tenant-Id"))
	}
}

func TestDeploymentAgentTagSkipsWorkspacesWithoutTheRollout(t *testing.T) {
	for _, response := range []cannedResponse{
		{200, `{"items":[],"next_cursor":null}`},
		{200, agentPageBody},
		{200, `{"items":[{"id":"actual-agent"}],"next_cursor":null}`},
		{404, notFoundBody},
	} {
		c, _ := platformSequence(t, response)
		if tag, ok, err := c.DeploymentAgentTagValueID(context.Background(), "deployment-id"); err != nil || ok || tag != "" {
			t.Errorf("%s: tag = %q, %v, %v", response.body, tag, ok, err)
		}
	}
}

func TestDeploymentAgentTagReportsLookupErrors(t *testing.T) {
	for _, response := range []cannedResponse{
		{403, `{"detail":"lookup failed"}`},
		{500, `{"detail":"lookup failed"}`},
		{200, `{"items":[{"id":"actual-agent","tag_value_id":""}],"next_cursor":null}`},
	} {
		c, _ := platformSequence(t, response)
		if _, _, err := c.DeploymentAgentTagValueID(context.Background(), "deployment-id"); err == nil {
			t.Errorf("%d %s: no error", response.status, response.body)
		}
	}
}

// environmentBody is one environment of an agent; identifier "" leaves the
// field out.
func environmentBody(name, identifier string, sourceIDs ...string) string {
	var bindings []string
	for _, sourceID := range sourceIDs {
		bindings = append(bindings, `{"source_id":"`+sourceID+`"}`)
	}
	body := `{"environment":"` + name + `","runtime_bindings":[` + strings.Join(bindings, ",") + `]`
	if identifier != "" {
		body += `,"identifier":"` + identifier + `"`
	}
	return body + "}"
}

func TestDeploymentAgentIdentityNamesTheEnvironmentThatRunsTheDeployment(t *testing.T) {
	c, stub := platformSequence(t,
		cannedResponse{200, agentPageBody},
		cannedResponse{200, agentDetailBody("[" +
			environmentBody("DEVELOPMENT", "agent:agent-uuid:env:development", "other-deployment") + "," +
			environmentBody("PRODUCTION", "agent:agent-uuid:env:production", "deployment-id") + "]")},
	)

	identity, ok, err := c.DeploymentAgentIdentity(context.Background(), "deployment-id")
	if err != nil || !ok || identity != "agent:agent-uuid:env:production" {
		t.Fatalf("identity = %q, %v, %v", identity, ok, err)
	}
	requests := stub.recorded()
	if requests[0].Method != "GET" || requests[0].Path != "/api/v1/agents" || requests[0].Query != "runtime_binding_source_id=deployment-id&source_type=MDA" {
		t.Errorf("lookup = %s %s?%s", requests[0].Method, requests[0].Path, requests[0].Query)
	}
	if requests[1].Method != "GET" || requests[1].Path != "/api/v1/agents/actual-agent" || requests[1].Query != "include=runtime_bindings" {
		t.Errorf("read = %s %s?%s", requests[1].Method, requests[1].Path, requests[1].Query)
	}
}

func TestDeploymentAgentIdentityIsAbsentWhenThereIsNothingToShow(t *testing.T) {
	notFound := cannedResponse{404, notFoundBody}
	page := cannedResponse{200, agentPageBody}
	for name, responses := range map[string][]cannedResponse{
		"the server has no Agent API": {notFound},
		"no agent is bound":           {{200, `{"items":[],"next_cursor":null}`}},
		"the agent cannot be read":    {page, notFound},
		"the environment has no identifier": {page, {200, agentDetailBody("[" +
			environmentBody("PRODUCTION", "", "deployment-id") + "]")}},
		"no environment runs the deployment": {page, {200, agentDetailBody("[" +
			environmentBody("PRODUCTION", "agent:agent-uuid:env:production", "other-deployment") + "]")}},
	} {
		c, stub := platformSequence(t, responses...)
		if identity, ok, err := c.DeploymentAgentIdentity(context.Background(), "deployment-id"); err != nil || ok || identity != "" {
			t.Errorf("%s: identity = %q, %v, %v", name, identity, ok, err)
		}
		if got := len(stub.recorded()); got != len(responses) {
			t.Errorf("%s: %d requests, want %d", name, got, len(responses))
		}
	}
}

func TestDeploymentAgentIdentityReportsLookupErrors(t *testing.T) {
	page := cannedResponse{200, agentPageBody}
	for name, responses := range map[string][]cannedResponse{
		"the agent read fails":          {page, {500, `{"detail":"lookup failed"}`}},
		"the agent detail is malformed": {page, {200, `{"id":"actual-agent","environments":"none"}`}},
		"a listed agent has no id":      {{200, `{"items":[{"tag_value_id":null}],"next_cursor":null}`}},
	} {
		c, _ := platformSequence(t, responses...)
		if _, _, err := c.DeploymentAgentIdentity(context.Background(), "deployment-id"); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
