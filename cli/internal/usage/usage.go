// Package usage adds the headers LangSmith uses to count CLI usage: the CLI
// version, the command name as typed (never its arguments), the coding agent
// running the CLI, if any, the skill that ran it, if any, and whether that
// agent has the LangSmith skills installed, when the CLI can tell.
package usage

import (
	"net/http"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/internal"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/spf13/cobra"
)

const (
	CommandHeader = "X-LangSmith-CLI-Command"
	AgentHeader   = "X-LangSmith-CLI-Agent"
	SkillHeader   = "X-LangSmith-CLI-Skill"
	// SkillsInstalledHeader is "true" or "false" for agents the CLI can check
	// for installed LangSmith skills, and absent otherwise.
	SkillsInstalledHeader = "X-LangSmith-CLI-Skills-Installed"

	// SkillFlag and SkillEnv name the agent skill running the CLI, so usage
	// can be broken down by skill. Skills pass the flag: a command that starts
	// with an environment assignment doesn't match a coding agent's
	// `langsmith` allow rules. The flag wins over the variable.
	SkillFlag = "skill"
	SkillEnv  = "LANGSMITH_SKILL"
)

var (
	version   string
	userAgent string
	command   string
	agent     string
	skill     string
	// skillsInstalled is "", "true" or "false".
	skillsInstalled string
)

// SetVersion sets the CLI version reported in the User-Agent.
func SetVersion(v string) {
	version = v
	userAgent = "langsmith-cli/" + version
	if sdk := sdkVersion(); sdk != "" {
		userAgent += " langsmith-go/" + sdk
	}
}

// Version returns the CLI version set by SetVersion.
func Version() string { return version }

// SetCommand records the running command and detects the calling agent.
func SetCommand(cmd *cobra.Command) {
	command = invokedPath(cmd, os.Args[1:])
	agent = detectAgent(os.Getenv)
	skill = strings.TrimSpace(os.Getenv(SkillEnv))
	skillsInstalled = ""
	if f := cmd.Flags().Lookup(SkillFlag); f != nil && f.Changed {
		SetSkill(f.Value.String())
	}
}

// SetSkill records a skill named on the command line. An empty name keeps the
// one from SkillEnv.
func SetSkill(name string) {
	if name = strings.TrimSpace(name); name != "" {
		skill = name
	}
}

// Agent returns the coding agent SetCommand detected, or "none".
func Agent() string { return agent }

// Skill returns the skill running the CLI, from SkillFlag or SkillEnv.
func Skill() string { return skill }

// SetSkillsInstalled records whether the calling agent has the LangSmith
// skills installed.
func SetSkillsInstalled(installed bool) {
	if installed {
		skillsInstalled = "true"
	} else {
		skillsInstalled = "false"
	}
}

// Apply sets the usage headers on an outgoing LangSmith API request.
func Apply(h http.Header) {
	if userAgent != "" {
		h.Set("User-Agent", userAgent)
	}
	if command != "" {
		h.Set(CommandHeader, command)
		h.Set(AgentHeader, agent)
		if skill != "" {
			h.Set(SkillHeader, skill)
		}
		if skillsInstalled != "" {
			h.Set(SkillsInstalledHeader, skillsInstalled)
		}
	}
}

// Option applies the usage headers to every request an SDK client sends.
func Option() option.RequestOption {
	return option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
		Apply(req.Header)
		return next(req)
	})
}

// WrapDefaultTransport tags requests sent through http.DefaultTransport, which
// the SDK uses by default, until restore is called. The SDK keeps a wrapped
// transport as-is, so the clone carries the SDK's response header timeout.
func WrapDefaultTransport() (restore func()) {
	prev := http.DefaultTransport
	base := prev
	if t, ok := prev.(*http.Transport); ok {
		t = t.Clone()
		t.ResponseHeaderTimeout = 10 * time.Minute
		base = t
	}
	http.DefaultTransport = roundTripper{base}
	return func() { http.DefaultTransport = prev }
}

type roundTripper struct{ base http.RoundTripper }

func (t roundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	Apply(req.Header)
	return t.base.RoundTrip(req)
}

// invokedPath is the command path below the root, using the alias the user
// typed at each level (so alias use can be measured before removing one).
func invokedPath(cmd *cobra.Command, args []string) string {
	var parts []string
	for c := cmd; c.HasParent(); c = c.Parent() {
		parts = append([]string{invokedName(c, args)}, parts...)
	}
	return strings.Join(parts, " ")
}

func invokedName(c *cobra.Command, args []string) string {
	if name := c.CalledAs(); name != "" {
		return name
	}
	for _, alias := range c.Aliases {
		if slices.Contains(args, alias) {
			return alias
		}
	}
	return c.Name()
}

func detectAgent(getenv func(string) string) string {
	switch {
	case getenv("CLAUDECODE") != "":
		return "claude-code"
	case getenv("CODEX_SANDBOX") != "" || getenv("CODEX_SANDBOX_NETWORK_DISABLED") != "":
		return "codex"
	case getenv("CURSOR_AGENT") != "":
		return "cursor"
	case getenv("DCODE") != "":
		return "dcode"
	default:
		return "none"
	}
}

func sdkVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	return sdkVersionFrom(info)
}

// sdkVersionFrom finds the Go SDK's version in a binary's build info. The SDK
// is a dependency when langsmith-cli builds the CLI, and the main module when
// the binary is built from langsmith-go itself. A build from a local checkout
// (the main module, a workspace or a path replace) has no module version, so
// the SDK's own version constant stands in.
func sdkVersionFrom(info *debug.BuildInfo) string {
	const module = "github.com/langchain-ai/langsmith-go"
	mod := &info.Main
	if mod.Path != module {
		mod = nil
		for _, dep := range info.Deps {
			if dep.Path == module {
				mod = dep
				break
			}
		}
	}
	if mod == nil {
		return ""
	}
	if mod.Replace != nil {
		mod = mod.Replace
	}
	if mod.Version == "" || mod.Version == "(devel)" {
		return internal.PackageVersion
	}
	return strings.TrimPrefix(mod.Version, "v")
}
