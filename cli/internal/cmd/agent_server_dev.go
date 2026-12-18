package cmd

import (
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/langchain-ai/langsmith-go/cli/internal/agentserver"
)

func newAgentServerDevCmd() *cobra.Command {
	var config string
	cmd := &cobra.Command{
		Use:   "dev",
		Short: "Run the Agent Server in development mode, with hot reloading",
		Long: `Run the Agent Server in development mode, with hot reloading and debugging
support.

The langgraph.json is checked here; the server itself is the in-memory
'langgraph dev', started with uv for Python graphs and with npx for
JavaScript graphs, and given the options you set. JavaScript graphs take
--host, --port, --no-browser, --n-jobs-per-worker and --tunnel only.

The server signs in to LangSmith as this CLI does. With a profile from
'langsmith auth login' it is handed the profile, not a token, and reads and
refreshes the session itself; tracing is turned on unless LANGSMITH_TRACING
says otherwise. An API key from --api-key, LANGSMITH_API_KEY or the
langgraph.json's env is used instead when there is one. Credentials only go
to the installation they belong to: a langgraph.json env that names another
LANGSMITH_ENDPOINT must bring its own LANGSMITH_API_KEY.`,
		Example: `  langsmith agent-server dev
  langsmith agent-server dev --port 8000 --no-browser
  langsmith agent-server dev --config ./apps/agent/langgraph.json --no-reload`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			opts := agentserver.DevOptions{ConfigPath: config, Stderr: cmd.ErrOrStderr()}
			var flagErr error
			own := cmd.LocalNonPersistentFlags()
			cmd.Flags().Visit(func(flag *pflag.Flag) {
				if flag.Name == "config" || flagErr != nil || own.Lookup(flag.Name) == nil {
					return
				}
				value := flag.Value.String()
				if strings.HasPrefix(flag.Name, "ssl-") {
					if value, flagErr = agentserver.ResolveDevSSLPath(flag.Name, value); flagErr != nil {
						return
					}
				}
				isSwitch := flag.Value.Type() == "bool"
				if isSwitch && value != "true" {
					return
				}
				opts.Flags = append(opts.Flags, agentserver.DevFlag{Name: flag.Name, Value: value, Switch: isSwitch})
			})
			if flagErr != nil {
				return flagErr
			}
			auth, err := mdaCLIAuth()
			if err != nil {
				return err
			}
			opts.Auth = auth
			return agentServerFinish(agentserver.RunDev(cmd.Context(), opts))
		},
	}
	flags := cmd.Flags()
	flags.StringVar(&config, "config", agentserver.DefaultConfig,
		"Path to the configuration file declaring dependencies, graphs and environment variables")
	flags.String("host", "127.0.0.1",
		"Network interface to bind the server to. Use 0.0.0.0 only in trusted networks")
	flags.Int("port", 2024, "Port to bind the server to")
	flags.Bool("no-reload", false, "Disable automatic reloading when code changes are detected")
	flags.Int("n-jobs-per-worker", 0, "Maximum number of concurrent jobs each worker process handles (default 10)")
	flags.Bool("no-browser", false, "Skip opening the browser when the server starts")
	flags.Int("debug-port", 0, "Listen for a debugger on this port. Requires debugpy")
	flags.Bool("wait-for-client", false, "Wait for a debugger to connect to the debug port before starting the server")
	flags.String("studio-url", "", "URL of the LangGraph Studio instance to connect to (default https://smith.langchain.com)")
	flags.Bool("allow-blocking", false, "Don't raise errors for synchronous I/O blocking operations in your code")
	flags.Bool("tunnel", false,
		"Expose the local server through a public Cloudflare tunnel, for browsers or networks that block localhost connections")
	flags.String("server-log-level", "WARNING", "Log level for the Agent Server")
	flags.String("ssl-certfile", "", "SSL certificate file, to serve over HTTPS")
	flags.String("ssl-keyfile", "", "SSL key file, to serve over HTTPS")
	agentServerPlainOutput(cmd)
	return cmd
}

func newAgentServerNewCmd() *cobra.Command {
	var template string
	cmd := &cobra.Command{
		Use:   "new [PATH]",
		Short: "Create a new LangGraph project from a template",
		Long: `Create a new LangGraph project from a template.

PATH is where the project goes; it must be empty or not exist yet. Without
PATH or --template the command asks for them.`,
		Example: `  langsmith agent-server new ./my-agent --template new-langgraph-project-python
  langsmith agent-server new`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts := agentserver.NewOptions{
				Template: template,
				In:       cmd.InOrStdin(),
				Stdout:   cmd.OutOrStdout(),
				Stderr:   cmd.ErrOrStderr(),
			}
			if len(args) == 1 {
				opts.Path = args[0]
			}
			ctx, stop := agentServerContext(cmd)
			defer stop()
			return agentServerFinish(agentserver.RunNew(ctx, opts))
		},
	}
	cmd.Flags().StringVar(&template, "template", "",
		"The template to use: "+strings.Join(agentserver.TemplateIDs(), ", "))
	agentServerPlainOutput(cmd)
	return cmd
}
