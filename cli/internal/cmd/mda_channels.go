package cmd

import (
	"io"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDAChannelsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "channels",
		Aliases: []string{"channel"},
		Short:   "Add a messaging channel to a Deep Agent, or set its channels up",
		Long: `Initialize an external messaging channel in a Deep Agent project, or set up
the project's channels for its Agent Server.`,
		Example: `  langsmith mda channels init slack
  langsmith mda channels setup
  langsmith mda channels setup github --json`,
	}
	cmd.AddCommand(newMDAChannelsInitCmd(), newMDAChannelsSetupCmd())
	return cmd
}

func newMDAChannelsInitCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize a channel in the current project",
		Long: `Initialize a channel in the Deep Agent project in the current directory: write
its definition as channels/<channel>.ts or channels/<channel>.py. A channel
file that is already there is left as it is. The next deploy sets the channel
up.`,
		Example: `  langsmith mda channels init slack
  langsmith mda channels init github`,
	}
	for _, channel := range []struct {
		kind  mda.ChannelKind
		short string
	}{
		{mda.ChannelSlack, "Create a Slack channel definition"},
		{mda.ChannelGitHub, "Create a GitHub channel definition (experimental)"},
		{mda.ChannelLinear, "Create a Linear channel definition (experimental)"},
	} {
		kind := channel.kind
		sub := &cobra.Command{
			Use:   kind.Command(),
			Short: channel.short,
			Args:  cobra.NoArgs,
			RunE: func(cmd *cobra.Command, _ []string) error {
				path, err := mda.InitChannelFile(".", mda.DefaultInitChannel(kind))
				if err != nil {
					return err
				}
				return mda.ShowChannelAdded(cmd.ErrOrStderr(), kind, path)
			},
		}
		mdaPlainOutput(sub)
		cmd.AddCommand(sub)
	}
	return cmd
}

func newMDAChannelsSetupCmd() *cobra.Command {
	var (
		name, agentEnvironment, workspaceID, hostURL, envFile string
	)
	cmd := &cobra.Command{
		Use:   "setup [CHANNEL]",
		Short: "Set up the project's channels for its Agent Server, as mda deploy does",
		Long: `Set up the channels of the Deep Agent project in the current directory for its
Agent Server, as 'langsmith mda deploy' does.

Needs a deployed agent. In a terminal, asks which channels to set up and runs
their setup. Without a terminal, or with --json (or --format json), only
reports where each channel stands, as JSON on stdout with --json, and sets
nothing up. Exits non-zero unless every channel is set up.

CHANNEL is the one channel to set up: ` + strings.Join(mda.ChannelKindNames, ", ") + ` (defaults to every
channel of the project).

Credentials are the ones langsmith resolved: --api-key, LANGSMITH_API_KEY in
the shell or the project's .env, or the profile, whether it holds an API key
or an OAuth sign-in.`,
		Example: `  langsmith mda channels setup
  langsmith mda channels setup slack
  langsmith mda channels setup --json
  langsmith --profile dev mda channels setup -n my-agent`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			opts := mda.ChannelSetupOptions{
				Path:        ".",
				Name:        name,
				WorkspaceID: workspaceID,
				HostURL:     hostURL,
				JSON:        mdaWantsJSON(),
				Terminal:    mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}
			if len(args) == 1 {
				kind, err := mda.ParseChannelKind(args[0])
				if err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
				opts.Kind = &kind
			}
			var err error
			if agentEnvironment != "" {
				if opts.AgentEnvironment, err = mda.ParseAgentEnvironment(agentEnvironment); err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
			}
			if opts.EnvFile, err = mda.ResolveEnvFileFlag(envFile); err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if opts.Auth, err = mdaCLIAuth(); err != nil {
				return err
			}
			if opts.JSON {
				// The report stays whole for --jq even when the command then
				// fails because a channel is left to set up.
				var failed error
				err = mdaJSONOutput(cmd, func(out io.Writer) error {
					opts.Stdout = out
					failed = mda.RunChannelSetup(cmd.Context(), opts)
					if mda.IsReported(failed) {
						return nil
					}
					return failed
				})
				if err == nil {
					err = failed
				}
			} else {
				err = mda.RunChannelSetup(cmd.Context(), opts)
			}
			err = mdaFinish(err)
			if mda.IsReported(err) {
				// The report or the session's closing line already said why.
				return ReportedError{Err: err}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVarP(&name, "name", "n", "", "Agent Server name (defaults to the agent name in the agent file)")
	f.StringVar(&agentEnvironment, "agent-environment", "", "Agent environment to target, with the Agent Server name as the agent ID: "+strings.Join(mda.AgentEnvironmentNames, ", ")+" (defaults to LANGSMITH_AGENT_ENVIRONMENT in .env)")
	f.StringVar(&workspaceID, "workspace-id", "", "Workspace ID the Agent Server lives in (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&envFile, "env-file", "", "Read environment variables from this file instead of the project .env")
	_ = f.MarkHidden("host-url")
	return cmd
}
