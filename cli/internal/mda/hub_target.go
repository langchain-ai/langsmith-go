package mda

// Port of crates/mda/src/hub_target.rs, with the agent-environment helpers it
// uses from crates/mda/src/deploy/mod.rs (agent_environment, agent_target,
// find_target_deployment) and crates/mda/src/langsmith/mod.rs
// (AgentEnvironment, DeploymentAgent).

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// AgentEnvironment is an agent environment of the Agent Platform.
type AgentEnvironment string

// The agent environments, in the order the Rust CLI lists them.
const (
	AgentEnvironmentDevelopment AgentEnvironment = "development"
	AgentEnvironmentStaging     AgentEnvironment = "staging"
	AgentEnvironmentProduction  AgentEnvironment = "production"
)

// AgentEnvironmentNames are the values --agent-environment accepts.
var AgentEnvironmentNames = []string{
	string(AgentEnvironmentDevelopment),
	string(AgentEnvironmentStaging),
	string(AgentEnvironmentProduction),
}

// ParseAgentEnvironment reads an --agent-environment value.
func ParseAgentEnvironment(value string) (AgentEnvironment, error) {
	for _, name := range AgentEnvironmentNames {
		if value == name {
			return AgentEnvironment(name), nil
		}
	}
	return "", fmt.Errorf("invalid value '%s' for '--agent-environment <AGENT_ENVIRONMENT>' [possible values: %s]", value, strings.Join(AgentEnvironmentNames, ", "))
}

// DeploymentAgent is the agent a deployment belongs to in agent mode.
type DeploymentAgent struct {
	AgentID     string
	Environment AgentEnvironment
}

// ResourceName is the prefix of the deploy-owned resources (sandboxes, Context
// Hub repos, recipes). Production keeps the bare agent ID: a name-only deploy
// lands in the production environment too, so switching it to agent mode keeps
// its memories and sandboxes. Other environments get a suffix to stay apart.
func (a DeploymentAgent) ResourceName() (string, error) {
	if a.Environment == AgentEnvironmentProduction {
		return a.AgentID, nil
	}
	return NormalizeName(a.AgentID + "-" + string(a.Environment))
}

const agentEnvironmentEnv = "LANGSMITH_AGENT_ENVIRONMENT"

// agentEnvironment is --agent-environment, else LANGSMITH_AGENT_ENVIRONMENT
// from the env file. ok is false when neither names one.
func agentEnvironment(flag AgentEnvironment, envVars map[string]string) (environment AgentEnvironment, ok bool, err error) {
	if flag != "" {
		return flag, true, nil
	}
	value := strings.TrimSpace(envVars[agentEnvironmentEnv])
	if value == "" {
		return "", false, nil
	}
	for _, name := range AgentEnvironmentNames {
		if value == name {
			return AgentEnvironment(name), true, nil
		}
	}
	return "", false, fmt.Errorf("invalid value '%s' for %s in .env [possible values: %s]", value, agentEnvironmentEnv, strings.Join(AgentEnvironmentNames, ", "))
}

// agentTarget returns the name of the deploy-owned resources and, in agent
// mode, the agent: there the deployment name is the agent ID.
func agentTarget(name string, environment AgentEnvironment, agentMode bool) (string, *DeploymentAgent, error) {
	if !agentMode {
		return name, nil, nil
	}
	if err := ValidateAgentID(name); err != nil {
		return "", nil, err
	}
	agent := &DeploymentAgent{AgentID: name, Environment: environment}
	resource, err := agent.ResourceName()
	if err != nil {
		return "", nil, err
	}
	return resource, agent, nil
}

// ListAgentDeployments lists the deployments of one agent environment.
func (c *Client) ListAgentDeployments(ctx context.Context, agent DeploymentAgent) (any, error) {
	return c.Request(ctx, c.hostBackendURL, http.MethodGet, pathDeployments, []Param{
		{Key: "agent_id", Value: agent.AgentID},
		{Key: "agent_environment", Value: string(agent.Environment)},
	}, nil)
}

// findAgentDeployment picks the agent's deployment out of a list response:
// the first that is not a preview.
func findAgentDeployment(response any) (map[string]any, bool) {
	body, _ := response.(map[string]any)
	resources, _ := body["resources"].([]any)
	for _, resource := range resources {
		deployment, ok := resource.(map[string]any)
		if !ok {
			continue
		}
		if preview, _ := deployment["is_preview"].(bool); preview {
			continue
		}
		return deployment, true
	}
	return nil, false
}

// FindTargetDeployment is the deployment a command targets: the agent's
// deployment in agent mode (agent deployments are server-named), otherwise the
// exact-name match.
func FindTargetDeployment(ctx context.Context, c *Client, name string, agent *DeploymentAgent) (map[string]any, bool, error) {
	if agent != nil {
		listed, err := c.ListAgentDeployments(ctx, *agent)
		if err != nil {
			return nil, false, err
		}
		deployment, ok := findAgentDeployment(listed)
		return deployment, ok, nil
	}
	listed, err := c.ListDeployments(ctx, name)
	if err != nil {
		return nil, false, err
	}
	deployment, ok := FindDeploymentByName(listed, name)
	return deployment, ok, nil
}

// HubTargetOptions are the flags that pick the deployment, and so the Context
// Hub repo, a command works on after a deploy created it.
type HubTargetOptions struct {
	// Name is the Agent Server name (-n); the authored agent name when "".
	Name string
	// AgentEnvironment is --agent-environment; "" when not given.
	AgentEnvironment AgentEnvironment
	// WorkspaceID is --workspace-id.
	WorkspaceID string
	// HostURL is --host-url.
	HostURL string
	// EnvFile is read instead of the project .env (--env-file).
	EnvFile string

	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
	// Stderr receives warnings.
	Stderr io.Writer
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
}

// HubTarget is a resolved deployment and how to reach it.
type HubTarget struct {
	// Name is the deployment's name, which is also its Context Hub repo.
	Name    string
	Agent   *DeploymentAgent
	Context *Context
}

// Resolve names the target the way deploy does, then resolves and verifies the
// credentials.
func (o HubTargetOptions) Resolve(ctx context.Context, projectPath string, project *Project) (*HubTarget, error) {
	var baseName string
	var err error
	if strings.TrimSpace(o.Name) != "" {
		baseName, err = NormalizeName(o.Name)
	} else {
		baseName, err = AgentAssistantID(project)
	}
	if err != nil {
		return nil, err
	}
	envPath := ProjectEnvPath(projectPath, o.EnvFile)
	envVars := ParseEnvFile(envPath)
	environment, agentMode, err := agentEnvironment(o.AgentEnvironment, envVars)
	if err != nil {
		return nil, err
	}
	name, agent, err := agentTarget(baseName, environment, agentMode)
	if err != nil {
		return nil, err
	}
	env := Env{File: envVars, Process: o.Process, Warn: o.Stderr}
	resolved, err := ResolveVerifiedContext(ctx, env, envPath, o.Auth, o.HostURL, o.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return nil, err
	}
	return &HubTarget{Name: name, Agent: agent, Context: resolved}, nil
}
