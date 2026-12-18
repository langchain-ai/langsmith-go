package mda

// Port of crates/mda/src/langsmith/agents.rs: the Agent Platform endpoints
// deploy and dev use.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
)

// DeploymentAgentTagValueID finds the Agent resource tag of the MDA agent
// bound to deploymentID.
//
// ok is false when the server has no Agent API, no agent is bound, or the
// agent has no tag. The lookup is by deployment, not name, because the host
// backend can derive or suffix the agent ID.
func (c *Client) DeploymentAgentTagValueID(ctx context.Context, deploymentID string) (tag string, ok bool, err error) {
	agent, ok, err := c.agentBoundTo(ctx, deploymentID)
	if err != nil || !ok || agent.tagValueID == nil {
		return "", false, err
	}
	if *agent.tagValueID == "" {
		return "", false, errors.New("Agent lookup response has an invalid tag_value_id")
	}
	return *agent.tagValueID, true, nil
}

// DeploymentAgentIdentity is the identifier of the agent environment that runs
// deploymentID. ok is false when the server has no Agent API, no agent is
// bound, the agent cannot be read, or no environment that runs the deployment
// has an identifier.
func (c *Client) DeploymentAgentIdentity(ctx context.Context, deploymentID string) (identity string, ok bool, err error) {
	agent, ok, err := c.agentBoundTo(ctx, deploymentID)
	if err != nil || !ok {
		return "", false, err
	}
	detail, found, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodGet, pathAgent(agent.id), []Param{{Key: "include", Value: "runtime_bindings"}}, nil)
	if err != nil || !found {
		return "", false, err
	}
	environments, err := decodeAgentEnvironments(detail)
	if err != nil {
		return "", false, fmt.Errorf("Agent response is invalid: %w", err)
	}
	for _, environment := range environments {
		if environment.runs(deploymentID) {
			return environment.identifier, environment.identifier != "", nil
		}
	}
	return "", false, nil
}

func (c *Client) agentBoundTo(ctx context.Context, deploymentID string) (listedAgent, bool, error) {
	page, found, err := c.RequestOptional(ctx, c.platformAPIURL, http.MethodGet, pathAgents, []Param{
		{Key: "runtime_binding_source_id", Value: deploymentID},
		{Key: "source_type", Value: "MDA"},
	}, nil)
	if err != nil || !found {
		return listedAgent{}, false, err
	}
	agents, err := decodeAgentPage(page)
	if err != nil {
		return listedAgent{}, false, fmt.Errorf("Agent lookup response is invalid: %w", err)
	}
	if len(agents) == 0 {
		return listedAgent{}, false, nil
	}
	return agents[0], true, nil
}

// LocalEnvironmentProject is the tracing project of agentID's LOCAL
// environment, creating the agent or the environment when missing.
func (c *Client) LocalEnvironmentProject(ctx context.Context, agentID string) (string, error) {
	base := c.platformAPIURL
	path := pathAgentEnvironments(agentID)
	local := map[string]any{"environment": "LOCAL"}
	environment, found, err := c.RequestOptional(ctx, base, http.MethodPost, path, nil, local)
	if err != nil {
		return "", err
	}
	if !found {
		agent := struct {
			ID         string `json:"id"`
			SourceType string `json:"source_type"`
		}{agentID, "MDA"}
		if _, err := c.Request(ctx, base, http.MethodPost, pathAgents, nil, agent); err != nil {
			return "", err
		}
		if environment, err = c.Request(ctx, base, http.MethodPost, path, nil, local); err != nil {
			return "", err
		}
	}
	fields, _ := environment.(map[string]any)
	name, ok := fields["tracer_session_name"].(string)
	if !ok {
		return "", errors.New("Agent environment response has no tracer_session_name")
	}
	return name, nil
}

// listedAgent is one agent of an agent listing.
type listedAgent struct {
	id string
	// tagValueID is nil when the agent has no tag.
	tagValueID *string
}

// decodeAgentPage reads the agents of a listing, rejecting the whole page when
// any entry is malformed.
func decodeAgentPage(page any) ([]listedAgent, error) {
	fields, ok := page.(map[string]any)
	if !ok {
		return nil, errors.New("expected an object")
	}
	items, ok := fields["items"].([]any)
	if !ok {
		return nil, errors.New("missing list field `items`")
	}
	agents := make([]listedAgent, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("an agent is not an object")
		}
		id, ok := entry["id"].(string)
		if !ok {
			return nil, errors.New("an agent has no string field `id`")
		}
		tag, err := optionalStringField(entry, "tag_value_id")
		if err != nil {
			return nil, err
		}
		agents = append(agents, listedAgent{id: id, tagValueID: tag})
	}
	return agents, nil
}

// agentEnvironmentDetail is one environment of an agent read with its runtime
// bindings.
type agentEnvironmentDetail struct {
	// identifier is "" when the environment has none.
	identifier string
	// sourceIDs are the deployments bound to the environment.
	sourceIDs []string
}

func (e agentEnvironmentDetail) runs(deploymentID string) bool {
	for _, sourceID := range e.sourceIDs {
		if sourceID == deploymentID {
			return true
		}
	}
	return false
}

func decodeAgentEnvironments(detail any) ([]agentEnvironmentDetail, error) {
	fields, ok := detail.(map[string]any)
	if !ok {
		return nil, errors.New("expected an object")
	}
	items, ok := fields["environments"].([]any)
	if !ok {
		return nil, errors.New("missing list field `environments`")
	}
	environments := make([]agentEnvironmentDetail, 0, len(items))
	for _, item := range items {
		entry, ok := item.(map[string]any)
		if !ok {
			return nil, errors.New("an environment is not an object")
		}
		identifier, err := optionalStringField(entry, "identifier")
		if err != nil {
			return nil, err
		}
		var environment agentEnvironmentDetail
		if identifier != nil {
			environment.identifier = *identifier
		}
		if raw, present := entry["runtime_bindings"]; present {
			bindings, ok := raw.([]any)
			if !ok {
				return nil, errors.New("`runtime_bindings` is not a list")
			}
			for _, binding := range bindings {
				bound, _ := binding.(map[string]any)
				sourceID, ok := bound["source_id"].(string)
				if !ok {
					return nil, errors.New("a runtime binding has no string field `source_id`")
				}
				environment.sourceIDs = append(environment.sourceIDs, sourceID)
			}
		}
		environments = append(environments, environment)
	}
	return environments, nil
}

// optionalStringField is the string bound to key, nil when the key is absent or
// null.
func optionalStringField(fields map[string]any, key string) (*string, error) {
	switch value := fields[key].(type) {
	case nil:
		return nil, nil
	case string:
		return &value, nil
	default:
		return nil, fmt.Errorf("`%s` is not a string", key)
	}
}
