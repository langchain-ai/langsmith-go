package cmd

import (
	"fmt"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDADeployCmd() *cobra.Command {
	var (
		name, agentEnvironment, serverType, workspaceID, hostURL, envFile, pushTo, contextStrategy string
		noWait, yes                                                                                bool
		waitTimeoutSeconds                                                                         uint64
	)
	cmd := &cobra.Command{
		Use:   "deploy [PATH]",
		Short: "Deploy a Deep Agent to LangSmith",
		Long: `Deploy a Deep Agent to LangSmith.

PATH is the Deep Agent project (defaults to the current directory); its .env is
read for LANGSMITH_ENDPOINT, LANGSMITH_WORKSPACE_ID and LANGSMITH_API_KEY, and
its other variables become the Agent Server's secrets. LANGSMITH_API_KEY and
the other names LangSmith sets itself are never uploaded.

Deploy checks the model key, ingress secret, connections and channel settings
the agent needs, syncs instructions and skills to its Context Hub repo,
compiles the project, bakes a sandbox recipe snapshot when the project declares
one, creates or updates the Agent Server, uploads the build and waits for the
revision. Once it is live, deploy reconciles the agent's schedules and sets up
its channels.

A first deploy asks before overwriting a same-name Agent Server or Context Hub
repo that this command did not create; --yes answers for you. When
instructions or skills were edited in Context Hub since the last deploy, pass
--context-strategy to resolve them without a prompt.

Credentials are the ones langsmith resolved: --api-key, LANGSMITH_API_KEY in
the shell or the project's .env, or the profile, whether it holds an API key
or an OAuth sign-in.`,
		Example: `  langsmith mda deploy
  langsmith mda deploy ./my-agent -n my-agent
  langsmith mda deploy --no-wait
  langsmith mda deploy --yes --context-strategy overwrite
  langsmith --profile dev mda deploy --agent-server-type dedicated`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			opts := mda.DeployOptions{
				Path:        path,
				Name:        name,
				WorkspaceID: workspaceID,
				HostURL:     hostURL,
				Wait:        !noWait,
				Yes:         yes,
				Terminal:    mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}
			if waitTimeoutSeconds < 1 || waitTimeoutSeconds > 3600 {
				return exitcode.WithCode(fmt.Errorf("invalid value '%d' for '--wait-timeout-seconds <WAIT_TIMEOUT_SECONDS>': %d is not in 1..=3600", waitTimeoutSeconds, waitTimeoutSeconds), exitcode.Input)
			}
			opts.WaitTimeout = time.Duration(waitTimeoutSeconds) * time.Second
			var err error
			if opts.DeploymentType, err = mda.ParseDeploymentType(serverType); err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if agentEnvironment != "" {
				if opts.AgentEnvironment, err = mda.ParseAgentEnvironment(agentEnvironment); err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
			}
			if contextStrategy != "" {
				if opts.ContextStrategy, err = mda.ParseContextStrategy(contextStrategy); err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
			}
			if cmd.Flags().Changed("push-to") {
				opts.PushTo = &pushTo
			}
			if opts.EnvFile, err = mda.ResolveEnvFileFlag(envFile); err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if opts.Auth, err = mdaCLIAuth(); err != nil {
				return err
			}
			err = mdaFinish(mda.RunDeploy(cmd.Context(), opts))
			if mda.IsReported(err) {
				// Deploy closed its own output with the failure.
				return ReportedError{Err: err}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVarP(&name, "name", "n", "", "Agent Server name (defaults to the static agent name, or agent for a dynamic entry)")
	f.StringVar(&agentEnvironment, "agent-environment", "", "Agent environment to target, with the Agent Server name as the agent ID: "+strings.Join(mda.AgentEnvironmentNames, ", ")+" (defaults to LANGSMITH_AGENT_ENVIRONMENT in .env)")
	f.StringVar(&serverType, "agent-server-type", "serverless", "Agent Server type when creating: "+strings.Join(mda.DeploymentTypeNames, ", "))
	f.StringVar(&serverType, "deployment-type", "serverless", "Alias of --agent-server-type")
	f.StringVar(&workspaceID, "workspace-id", "", "Workspace ID to deploy into (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&envFile, "env-file", "", "Read environment variables from this file instead of the project .env")
	f.StringVar(&pushTo, "push-to", "", "Build, push and deploy through a customer-managed container registry: REPOSITORY[:TAG]")
	f.BoolVar(&noWait, "no-wait", false, "Trigger the build but do not wait for it to finish")
	f.StringVar(&contextStrategy, "context-strategy", "", "Resolve instructions and skills edited in Context Hub without prompting: "+strings.Join(mda.ContextStrategyNames, ", "))
	f.BoolVarP(&yes, "yes", "y", false, "Overwrite existing same-name resources on a first deploy without asking")
	f.Uint64Var(&waitTimeoutSeconds, "wait-timeout-seconds", 1800, "Maximum seconds to wait for the deployment to finish (1 to 3600)")
	_ = f.MarkHidden("host-url")
	_ = f.MarkHidden("deployment-type")
	mdaPlainOutput(cmd)
	return cmd
}
