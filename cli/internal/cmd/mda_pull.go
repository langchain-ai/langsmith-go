package cmd

import (
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

// mdaHubTargetFlags are the flags that pick the Agent Server, and so the
// Context Hub repo, a command works on after a deploy created it.
type mdaHubTargetFlags struct {
	name, agentEnvironment, workspaceID, hostURL, envFile string
}

func (t *mdaHubTargetFlags) register(cmd *cobra.Command) {
	f := cmd.Flags()
	f.StringVarP(&t.name, "name", "n", "", "Agent Server name (defaults to the authored agent name)")
	f.StringVar(&t.agentEnvironment, "agent-environment", "", "Agent environment; the Agent Server name is used as the agent ID. Defaults to LANGSMITH_AGENT_ENVIRONMENT in .env")
	f.StringVar(&t.workspaceID, "workspace-id", "", "Workspace (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&t.hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&t.envFile, "env-file", "", "Read credentials from this file instead of the project .env")
	_ = f.MarkHidden("host-url")
}

func (t *mdaHubTargetFlags) resolve(cmd *cobra.Command) (mda.HubTargetOptions, error) {
	if err := mdaRejectEmptyFlags(cmd); err != nil {
		return mda.HubTargetOptions{}, err
	}
	var environment mda.AgentEnvironment
	if t.agentEnvironment != "" {
		parsed, err := mda.ParseAgentEnvironment(t.agentEnvironment)
		if err != nil {
			return mda.HubTargetOptions{}, exitcode.WithCode(err, exitcode.Input)
		}
		environment = parsed
	}
	envFile, err := mda.ResolveEnvFileFlag(t.envFile)
	if err != nil {
		return mda.HubTargetOptions{}, exitcode.WithCode(err, exitcode.Input)
	}
	auth, err := mdaCLIAuth()
	if err != nil {
		return mda.HubTargetOptions{}, err
	}
	return mda.HubTargetOptions{
		Name:             t.name,
		AgentEnvironment: environment,
		WorkspaceID:      t.workspaceID,
		HostURL:          t.hostURL,
		EnvFile:          envFile,
		Auth:             auth,
		Stderr:           cmd.ErrOrStderr(),
	}, nil
}

func newMDAPullCmd() *cobra.Command {
	var (
		target      mdaHubTargetFlags
		dryRun, yes bool
	)
	cmd := &cobra.Command{
		Use:   "pull [PATH]",
		Short: "Pull remote instructions and skills into an existing local project",
		Long: `Pull remote instructions and skills into an existing local project.

PATH is the existing Deep Agent project (defaults to the current directory).
The project's instructions.md and skills/ are replaced with the ones in the
Agent Server's Context Hub repo: files are added and overwritten, and skills
that exist only locally are deleted. Memories and code are never touched.

Preview with --dry-run. Without a terminal, --yes is required to apply.`,
		Example: `  langsmith mda pull --dry-run
  langsmith mda pull --yes
  langsmith mda pull ./my-agent -n my-agent --yes`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			resolved, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			return mdaFinish(mda.RunPull(cmd.Context(), mda.PullOptions{
				Path:     path,
				Target:   resolved,
				DryRun:   dryRun,
				Yes:      yes,
				Terminal: mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}))
		},
	}
	target.register(cmd)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Preview additions, overwrites, and deletions without changing files")
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Replace local instructions and skills without asking for confirmation")
	mdaPlainOutput(cmd)
	return cmd
}
