package mda

// Port of the deploy value types in crates/mda/src/langsmith/mod.rs (Secret,
// DeploymentType) and crates/mda/src/channel/mod.rs (ChannelKind).

import "fmt"

// Secret is a deployment secret: an environment variable injected into the
// deployment.
type Secret struct {
	// Name is the environment variable name.
	Name string `json:"name"`
	// Value is the environment variable value.
	Value string `json:"value"`
	// Build and Runtime, when set, say whether the image build and the
	// running deployment get the variable; unset keeps the deployment's
	// setting for it.
	Build   *bool `json:"build,omitempty"`
	Runtime *bool `json:"runtime,omitempty"`
}

// DeploymentType is the Agent Server type `mda deploy --agent-server-type`
// accepts.
type DeploymentType int

const (
	// DeploymentTypeServerless is the default.
	DeploymentTypeServerless DeploymentType = iota
	// DeploymentTypeDedicated is also spelled "prod" on the command line.
	DeploymentTypeDedicated
	// DeploymentTypeDev is accepted but not listed in help.
	DeploymentTypeDev
	// DeploymentTypeSandbox runs each thread's agent in a sandbox of its own,
	// driven by the sandbox deployments controller. A project chooses it with
	// `[tool.mda] runtime = "sandbox"`, not with the flag.
	DeploymentTypeSandbox
)

// DeploymentTypeNames are the values the flag lists.
var DeploymentTypeNames = []string{"serverless", "dedicated"}

// ParseDeploymentType reads a --agent-server-type value.
func ParseDeploymentType(value string) (DeploymentType, error) {
	switch value {
	case "serverless":
		return DeploymentTypeServerless, nil
	case "dedicated", "prod":
		return DeploymentTypeDedicated, nil
	case "dev":
		return DeploymentTypeDev, nil
	}
	return 0, fmt.Errorf("invalid value '%s' for '--agent-server-type <TYPE>'\n  [possible values: serverless, dedicated]", value)
}

// WireValue is the value sent to the LangSmith host backend.
func (t DeploymentType) WireValue() string {
	switch t {
	case DeploymentTypeDedicated:
		return "prod"
	case DeploymentTypeDev:
		return "dev"
	case DeploymentTypeSandbox:
		return "sandbox"
	default:
		return "dev_zero"
	}
}

// ChannelKind is a first-party channel a deploy can set up.
type ChannelKind int

const (
	// ChannelSlack is written as channels/slack.{ts,py}.
	ChannelSlack ChannelKind = iota
	// ChannelGitHub (experimental) is written as channels/github.{ts,py}.
	ChannelGitHub
	// ChannelLinear (experimental) is written as channels/linear.{ts,py}.
	ChannelLinear
)

// Label is the provider's name, as messages show it.
func (k ChannelKind) Label() string {
	switch k {
	case ChannelGitHub:
		return "GitHub"
	case ChannelLinear:
		return "Linear"
	default:
		return "Slack"
	}
}

// Command is the channel's name on the command line.
func (k ChannelKind) Command() string {
	switch k {
	case ChannelGitHub:
		return "github"
	case ChannelLinear:
		return "linear"
	default:
		return "slack"
	}
}

// IsExperimental reports whether the channel may still change in a minor
// release.
func (k ChannelKind) IsExperimental() bool {
	return k == ChannelGitHub || k == ChannelLinear
}

// ExperimentalWarning is what the CLI says when a user adds or sets up an
// experimental channel.
func (k ChannelKind) ExperimentalWarning() (string, bool) {
	if !k.IsExperimental() {
		return "", false
	}
	return fmt.Sprintf("The %s channel is experimental and may change in a minor release.", k.Label()), true
}
