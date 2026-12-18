package cmd

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/langchain-ai/langsmith-go/cli/internal/agentserver"
)

// agentServerDeployAuthHelp is the part of every deploy command's help that
// says how it signs in.
const agentServerDeployAuthHelp = `
Signs in as this CLI does: --api-key, then LANGSMITH_API_KEY in the shell or
the project's .env, then the profile from 'langsmith auth login'. The profile
is only used for the installation it names. LANGSMITH_ENDPOINT and
LANGSMITH_WORKSPACE_ID (or --workspace) choose the installation and
workspace.`

// agentServerDeployCommand is what every deploy command hands the
// agentserver package: the credentials this CLI resolved, and --host-url.
func agentServerDeployCommand(cmd *cobra.Command, hostURL string) (agentserver.DeployCommand, error) {
	auth, err := mdaCLIAuth()
	if err != nil {
		return agentserver.DeployCommand{}, err
	}
	return agentserver.DeployCommand{
		Target: agentserver.DeployTarget{Auth: auth, HostURL: hostURL, Stderr: cmd.ErrOrStderr()},
		Stdout: cmd.OutOrStdout(),
		Stderr: cmd.ErrOrStderr(),
	}, nil
}

// addAgentServerHostURLFlag registers the hidden --host-url, which points a
// deploy command at a deployment service directly.
func addAgentServerHostURLFlag(cmd *cobra.Command, hostURL *string) {
	cmd.Flags().StringVar(hostURL, "host-url", "", "Deployment service URL override [env: LANGGRAPH_HOST_URL]")
	_ = cmd.Flags().MarkHidden("host-url")
}

// givenFlag is the value of the first of names that was passed, nil when
// none was. The names after the first are legacy spellings.
func givenFlag(cmd *cobra.Command, names ...string) *string {
	for _, name := range names {
		if flag := cmd.Flags().Lookup(name); flag != nil && flag.Changed {
			value := flag.Value.String()
			return &value
		}
	}
	return nil
}

func newAgentServerDeployCmd() *cobra.Command {
	var (
		config, hostURL                                         string
		imageName, baseImage, apiVersion                        string
		imagePullSecrets                                        []string
		noWait, verbose, noInput, pull, noPull, remote, noLocal bool
	)
	cmd := &cobra.Command{
		Use:   "deploy [flags] [-- DOCKER_BUILD_ARGS...]",
		Short: "Build and deploy an Agent Server to LangSmith (beta)",
		Long: `Build and deploy an Agent Server image to LangSmith.

Run from the root of your LangGraph project (where langgraph.json is). The
Agent Server is found by --name (default: LANGSMITH_DEPLOYMENT_NAME, then the
directory's name) or --agent-server-id, and created when there is none. Its
image is built with Docker here and pushed to LangSmith's registry, or built
by LangSmith from an upload of the source when Docker is not available
(--remote, --no-remote). --push-to and --image-uri deploy from a registry you
manage instead, for self-hosted and hybrid LangSmith.

The variables in the langgraph.json's env (or the .env) become the Agent
Server's secrets, apart from the ones LangSmith reserves, such as
LANGSMITH_API_KEY. Unless --no-input is given, the name is saved to the env
file as LANGSMITH_DEPLOYMENT_NAME for the next deploy.

Arguments after -- go to 'docker build' as they are.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy
  langsmith agent-server deploy --name my-agent --no-wait
  langsmith agent-server deploy --remote --verbose
  langsmith agent-server deploy --push-to registry.example.com/agents/my-agent --tag v1
  langsmith agent-server deploy list`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Words before -- are not docker's: a mistyped subcommand is
			// refused, not sent to `docker build`.
			if before := cmd.ArgsLenAtDash(); len(args) > 0 && before != 0 {
				return fmt.Errorf("unknown command %q for %q (arguments for 'docker build' go after --)", args[0], cmd.CommandPath())
			}
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			var remoteBuild *bool
			switch {
			case cmd.Flags().Changed("remote"):
				remoteBuild = &remote
			case cmd.Flags().Changed("no-remote"):
				local := !noLocal
				remoteBuild = &local
			}
			ctx, stop := agentServerContext(cmd)
			defer stop()
			return agentServerFinish(agentserver.RunDeploy(ctx, agentserver.DeployOptions{
				Target:           command.Target,
				ConfigPath:       config,
				Name:             givenFlag(cmd, "name"),
				AgentID:          givenFlag(cmd, "agent-id"),
				AgentEnvironment: givenFlag(cmd, "agent-environment"),
				AgentServerID:    givenFlag(cmd, "agent-server-id", "deployment-id"),
				AgentServerType:  givenFlag(cmd, "agent-server-type", "deployment-type"),
				NoWait:           noWait,
				Verbose:          verbose,
				NoInput:          noInput,
				Interactive:      inputIsTerminal(cmd.InOrStdin()),
				ImageName:        imageName,
				Tag:              givenFlag(cmd, "tag"),
				Image:            givenFlag(cmd, "image"),
				PushTo:           givenFlag(cmd, "push-to"),
				ImageURI:         givenFlag(cmd, "image-uri"),
				ListenerID:       givenFlag(cmd, "listener-id"),
				K8sNamespace:     givenFlag(cmd, "k8s-namespace"),
				ImagePullSecrets: imagePullSecrets,
				Remote:           remoteBuild,
				Pull:             pull && !noPull,
				BaseImage:        baseImage,
				APIVersion:       apiVersion,
				InstallCommand:   givenFlag(cmd, "install-command"),
				BuildCommand:     givenFlag(cmd, "build-command"),
				DockerBuildArgs:  args,
				Stdin:            cmd.InOrStdin(),
				Stdout:           cmd.OutOrStdout(),
				Stderr:           cmd.ErrOrStderr(),
			}))
		},
	}
	flags := cmd.Flags()
	flags.String("name", "", "Agent Server name [env: LANGSMITH_DEPLOYMENT_NAME] (default: the directory's name, unless --agent-server-id is given)")
	flags.String("agent-id", "", "Logical agent ID; needs agent mode enabled for the workspace [env: LANGSMITH_AGENT_ID]")
	flags.String("agent-environment", "", "Agent environment: development, staging or production; needs agent mode enabled for the workspace [env: LANGSMITH_AGENT_ENVIRONMENT]")
	flags.String("agent-server-id", "", "ID of an existing Agent Server to update. Without it, --name finds or creates the Agent Server")
	flags.String("agent-server-type", "", "Type of a new Agent Server: serverless (scale to zero) or dedicated; the legacy dev and prod are also accepted (default serverless, or dev on a LangSmith data plane without scale to zero). With --push-to or --image-uri it applies only on a LangSmith data plane, and only when set")
	// The LangGraph CLI's earlier names for the two flags above.
	flags.String("deployment-id", "", "")
	flags.String("deployment-type", "", "")
	flags.BoolVar(&noWait, "no-wait", false, "Skip waiting for the revision to deploy")
	flags.BoolVar(&verbose, "verbose", false, "Show docker's output and the remote build's logs")
	flags.BoolVar(&noInput, "no-input", false, "Never prompt, and do not save the name to the env file")
	addAgentServerHostURLFlag(cmd, &hostURL)
	flags.StringVar(&imageName, "image-name", "", "")
	flags.StringP("tag", "t", "", "Tag for the pushed Agent Server image (default latest)")
	flags.String("image", "", "Use an existing local image (for example repo:tag) and skip building. The image must target linux/amd64")
	flags.String("push-to", "", "Push the image to this repository in a registry you manage, then deploy it from there, with your existing Docker credentials. Builds the project, or retags the local image given with --image. Give the tag here or with --tag")
	flags.String("image-uri", "", "Deploy an image that is already in a registry you manage, pinned by digest (...@sha256:<digest>), without building or pushing anything. Cannot be combined with --push-to, --image, --tag or --remote")
	flags.String("listener-id", "", "Listener that will run the Agent Server, for workspaces that deploy through a listener in your own cluster. Only used when creating an Agent Server with --push-to or --image-uri")
	flags.String("k8s-namespace", "", "Kubernetes namespace the listener deploys into. Only used when creating an Agent Server with --push-to or --image-uri")
	flags.StringArrayVar(&imagePullSecrets, "image-pull-secret", nil, "Name of a Kubernetes secret (type kubernetes.io/dockerconfigjson) in the Agent Server's namespace for pulling the image from a private registry. Repeat for more than one. Only used when creating an Agent Server with --push-to or --image-uri")
	flags.StringVarP(&config, "config", "c", agentserver.DefaultConfig, "")
	flags.BoolVar(&pull, "pull", true, "")
	flags.BoolVar(&noPull, "no-pull", false, "")
	flags.StringVar(&baseImage, "base-image", "", "")
	flags.String("install-command", "", "")
	flags.String("build-command", "", "")
	flags.StringVar(&apiVersion, "api-version", "", "")
	flags.BoolVar(&remote, "remote", false, "Have LangSmith build the image from an upload of the source (default: only when Docker cannot build here)")
	flags.BoolVar(&noLocal, "no-remote", false, "Build the image with Docker on this machine")
	cmd.MarkFlagsMutuallyExclusive("remote", "no-remote")
	cmd.MarkFlagsMutuallyExclusive("pull", "no-pull")
	// The build flags are `agent-server build`'s, kept out of the help as
	// the LangGraph CLI keeps them.
	for _, hidden := range []string{"deployment-id", "deployment-type", "image-name", "config", "pull", "no-pull",
		"base-image", "install-command", "build-command", "api-version"} {
		_ = flags.MarkHidden(hidden)
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		if strings.Contains(err.Error(), "unknown") {
			return fmt.Errorf("%w (arguments for 'docker build' go after --)", err)
		}
		return err
	})
	cmd.Annotations = map[string]string{passthroughArgsAnnotation: "true"}
	agentServerPlainOutput(cmd)

	cmd.AddCommand(newAgentServerDeployListCmd())
	cmd.AddCommand(newAgentServerDeployMetricsCmd())
	cmd.AddCommand(newAgentServerDeployListenersCmd())
	cmd.AddCommand(newAgentServerDeployRevisionsCmd())
	cmd.AddCommand(newAgentServerDeployDeleteCmd())
	cmd.AddCommand(newAgentServerDeployLogsCmd())
	return cmd
}

func newAgentServerDeployListCmd() *cobra.Command {
	var hostURL, nameContains string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Agent Servers (beta)",
		Long: `List the workspace's Agent Servers: ID, name and URL.

With --format json or --jq, prints an array of {id, name, url}.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy list
  langsmith agent-server deploy list --name-contains support
  langsmith agent-server deploy list --jq '.[].id'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				command.Stdout = out
				return agentServerFinish(agentserver.RunDeployList(cmd.Context(), agentserver.DeployListOptions{
					DeployCommand:    command,
					NameContains:     nameContains,
					AgentID:          givenFlag(cmd, "agent-id"),
					AgentEnvironment: givenFlag(cmd, "agent-environment"),
					JSON:             mdaWantsJSON(),
				}))
			})
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&nameContains, "name-contains", "", "Only show Agent Servers whose names contain this value")
	flags.String("agent-id", "", "Only show the Agent Servers of this logical agent (private beta) [env: LANGSMITH_AGENT_ID]")
	flags.String("agent-environment", "", "Only show Agent Servers in this agent environment: development, staging or production (private beta) [env: LANGSMITH_AGENT_ENVIRONMENT]")
	addAgentServerHostURLFlag(cmd, &hostURL)
	return cmd
}

func newAgentServerDeployMetricsCmd() *cobra.Command {
	var (
		hostURL      string
		summary, raw bool
	)
	cmd := &cobra.Command{
		Use:   "metrics AGENT_SERVER_ID",
		Short: "Fetch an Agent Server's monitoring time series as compact JSON (beta)",
		Long: `Fetch an Agent Server's monitoring time series as compact JSON.

The window is the 15 minutes before --end-time (default now) unless
--start-time is given. --summary leaves out the points and keeps each series'
statistics; --raw prints the deployment service's own chart schema.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy metrics 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d
  langsmith agent-server deploy metrics 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d --metrics cpu_usage,memory_usage --summary
  langsmith agent-server deploy metrics 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d --start-time 2026-03-08T00:00:00Z --end-time 2026-03-08T01:00:00Z`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				command.Stdout = out
				return agentServerFinish(agentserver.RunDeployMetrics(cmd.Context(), agentserver.DeployMetricsOptions{
					DeployCommand: command,
					AgentServerID: args[0],
					StartTime:     givenFlag(cmd, "start-time"),
					EndTime:       givenFlag(cmd, "end-time"),
					Metrics:       givenFlag(cmd, "metrics"),
					Summary:       summary,
					Raw:           raw,
				}))
			})
		},
	}
	flags := cmd.Flags()
	flags.String("start-time", "", "ISO8601 start time (default: 15 minutes before --end-time)")
	flags.String("end-time", "", "ISO8601 end time (default: now)")
	flags.String("metrics", "", "Comma-separated metric names (default: all). Supported: memory_usage, cpu_usage, disk_usage, restart_count, replica_count, worker_count, lg_run_count, responses_per_second, error_responses_per_second, p95_latency, run_queue_wait_time. Availability depends on the Agent Server and platform")
	flags.BoolVar(&summary, "summary", false, "Omit points and print per-series statistics only")
	flags.BoolVar(&raw, "raw", false, "Print the deployment service's original chart schema")
	addAgentServerHostURLFlag(cmd, &hostURL)
	return cmd
}

func newAgentServerDeployListenersCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "listeners",
		Short: "Inspect the listeners available to this workspace (beta)",
	}
	var hostURL string
	list := &cobra.Command{
		Use:   "list",
		Short: "List the listeners available to this workspace (beta)",
		Long: `List the listeners available to this workspace: ID, compute ID and namespaces.

Pass a listener's ID to 'langsmith agent-server deploy --push-to ...
--listener-id <id>' to deploy through it. With --format json or --jq, prints
the listeners as the deployment service returns them.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy listeners list
  langsmith agent-server deploy listeners list --jq '.[].id'`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			return mdaJSONOutput(cmd, func(out io.Writer) error {
				command.Stdout = out
				return agentServerFinish(agentserver.RunDeployListenersList(cmd.Context(), agentserver.DeployListenersOptions{
					DeployCommand: command,
					JSON:          mdaWantsJSON(),
				}))
			})
		},
	}
	addAgentServerHostURLFlag(list, &hostURL)
	group.AddCommand(list)
	return group
}

func newAgentServerDeployRevisionsCmd() *cobra.Command {
	group := &cobra.Command{
		Use:   "revisions",
		Short: "Inspect an Agent Server's revisions (beta)",
	}
	var (
		hostURL string
		limit   int
	)
	list := &cobra.Command{
		Use:   "list AGENT_SERVER_ID",
		Short: "List an Agent Server's revisions (beta)",
		Long: `List an Agent Server's newest revisions: ID, status and creation time. Only
the newest DEPLOYED revision is live; older ones are shown as REPLACED.

'langsmith agent-server deploy list' lists Agent Server IDs.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy revisions list 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d
  langsmith agent-server deploy revisions list 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d --limit 3`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			return agentServerFinish(agentserver.RunDeployRevisionsList(cmd.Context(), agentserver.DeployRevisionsOptions{
				DeployCommand: command,
				AgentServerID: args[0],
				Limit:         limit,
			}))
		},
	}
	list.Flags().IntVar(&limit, "limit", 10, "Maximum number of revisions to return")
	addAgentServerHostURLFlag(list, &hostURL)
	agentServerPlainOutput(list)
	group.AddCommand(list)
	return group
}

func newAgentServerDeployDeleteCmd() *cobra.Command {
	var (
		hostURL string
		yes     bool
	)
	cmd := &cobra.Command{
		Use:   "delete AGENT_SERVER_ID",
		Short: "Delete an Agent Server (beta)",
		Long: `Delete an Agent Server.

Asks for confirmation on a terminal. Without one, pass --yes once the user has
approved deleting this Agent Server. 'langsmith agent-server deploy list'
lists Agent Server IDs.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy delete 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d
  langsmith agent-server deploy delete 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d --yes`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			if !yes || dryRunRequested(cmd) {
				if err := confirmDelete(cmd, deleteConfirmation{target: "Agent Server " + args[0]}); err != nil {
					return err
				}
			}
			return agentServerFinish(agentserver.RunDeployDelete(cmd.Context(), command, args[0]))
		},
	}
	addYesFlag(cmd, &yes, "Delete without asking for confirmation")
	addAgentServerHostURLFlag(cmd, &hostURL)
	agentServerPlainOutput(cmd)
	return cmd
}

func newAgentServerDeployLogsCmd() *cobra.Command {
	var opts agentserver.DeployLogsOptions
	var hostURL string
	cmd := &cobra.Command{
		Use:   "logs",
		Short: "Fetch an Agent Server's runtime or build logs (beta)",
		Long: `Fetch an Agent Server's logs, oldest first: its runtime logs (--type deploy,
the default) or the logs of a remote build (--type build, of the newest
revision unless --revision-id is given).

The Agent Server is --agent-server-id, else --name, else
LANGSMITH_DEPLOYMENT_NAME in the environment or the working directory's .env.
--follow keeps printing new entries until interrupted.
` + agentServerDeployAuthHelp,
		Example: `  langsmith agent-server deploy logs --name my-agent
  langsmith agent-server deploy logs --agent-server-id 0190a5c2-7c4f-7e7a-9a3e-0d4f5a6b7c8d --level error --limit 50
  langsmith agent-server deploy logs --name my-agent --type build
  langsmith agent-server deploy logs --name my-agent --follow`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			command, err := agentServerDeployCommand(cmd, hostURL)
			if err != nil {
				return err
			}
			opts.DeployCommand = command
			if legacy := givenFlag(cmd, "deployment-id"); legacy != nil && opts.AgentServerID == "" {
				opts.AgentServerID = *legacy
			}
			ctx, stop := agentServerContext(cmd)
			defer stop()
			return agentServerFinish(agentserver.RunDeployLogs(ctx, opts))
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&opts.Name, "name", "", "Agent Server name [env: LANGSMITH_DEPLOYMENT_NAME]")
	flags.StringVar(&opts.AgentServerID, "agent-server-id", "", "Agent Server ID. Without it, --name finds the Agent Server")
	flags.String("deployment-id", "", "")
	_ = flags.MarkHidden("deployment-id")
	flags.StringVar(&opts.Type, "type", "deploy", "Log stream: deploy (runtime logs) or build (logs of a remote build)")
	flags.StringVar(&opts.RevisionID, "revision-id", "", "Revision ID (default for build logs: the newest revision)")
	flags.StringVar(&opts.Level, "level", "", "Only show entries of this level: debug, info, warning, error or critical")
	flags.IntVar(&opts.Limit, "limit", 100, "Maximum number of log entries to fetch")
	flags.StringVarP(&opts.Query, "query", "q", "", "Only show entries that contain this text")
	flags.StringVar(&opts.StartTime, "start-time", "", "ISO8601 start time, for example 2026-03-08T00:00:00Z")
	flags.StringVar(&opts.EndTime, "end-time", "", "ISO8601 end time, for example 2026-03-08T00:00:00Z")
	flags.BoolVarP(&opts.Follow, "follow", "f", false, "Keep polling for new entries until interrupted")
	addAgentServerHostURLFlag(cmd, &hostURL)
	agentServerPlainOutput(cmd)
	return cmd
}
