package cmd

import (
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDAChatCmd() *cobra.Command {
	var url, assistant, thread, envFile string
	cmd := &cobra.Command{
		Use:   "chat [PATH]",
		Short: "Chat with a Deep Agent from the terminal",
		Long: `Chat with a Deep Agent from the terminal.

PATH is the Deep Agent project (defaults to the current directory). Chat talks
to the local dev server 'langsmith mda dev' runs for it, at the URL that server
staged in .mda/dev/.env or http://localhost:2024, or to the Agent Server --url
names. Each message streams one run; a run that pauses for a tool approval or a
question is answered at a prompt and resumed. Type /new for a fresh thread and
/exit (or /quit) to leave.

Chat sends no credentials to the Agent Server: not an API key, not a profile's
token. A local dev server accepts that; a deployed Agent Server does not, so
--url must name a local dev server or a tunnel to one.

Without --url, when no local dev server answers, chat starts one for the
session as 'langsmith mda dev' would, with no watcher and no schedules, and
stops it at the end. Its output goes to .mda/dev-server.log, and --env-file
names the env file it stages. That server is given the LangSmith API key this
CLI resolved, as 'langsmith mda dev' describes.`,
		Example: `  langsmith mda chat
  langsmith mda chat ./my-agent
  langsmith mda chat --url http://localhost:3030
  langsmith mda chat --assistant my-agent --thread <thread-id>`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			resolvedEnvFile, err := mda.ResolveEnvFileFlag(envFile)
			if err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			opts := mda.ChatOptions{
				Path:      path,
				URL:       url,
				Assistant: assistant,
				EnvFile:   resolvedEnvFile,
				Terminal:  mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}
			if cmd.Flags().Changed("thread") {
				opts.Thread = &thread
			}
			if opts.Auth, err = mdaCLIAuth(); err != nil {
				return err
			}
			return mdaFinish(mda.RunChat(cmd.Context(), opts))
		},
	}
	f := cmd.Flags()
	f.StringVar(&url, "url", "", "Agent Server URL to talk to instead of the local dev server: a local server, or a tunnel to one")
	f.StringVar(&assistant, "assistant", "", "Assistant ID (defaults to the one the dev server staged, then the agent name)")
	f.StringVarP(&thread, "thread", "t", "", "Continue an existing thread instead of starting a new one")
	f.StringVar(&envFile, "env-file", "", "Env file a dev server started for this session stages instead of the project .env")
	cmd.MarkFlagsMutuallyExclusive("env-file", "url")
	mdaPlainOutput(cmd)
	return cmd
}
