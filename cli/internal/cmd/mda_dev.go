package cmd

import (
	"fmt"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDADevCmd() *cobra.Command {
	var (
		port                                     uint
		hostname, envFile                        string
		noBrowser, noReload, tunnel, noSchedules bool
	)
	cmd := &cobra.Command{
		Use:   "dev [PATH]",
		Short: "Run a Deep Agent on the local LangGraph dev server",
		Long: `Compile a Deep Agent project and run it on the local LangGraph dev server.

PATH is the Deep Agent project (defaults to the current directory). The project
is compiled into .mda/dev, its .env (or .env.local, or --env-file) is staged
there, the managed dependencies are installed, and the LangGraph dev server for
the project's language is started: 'npx @langchain/langgraph-cli dev' for
TypeScript, 'uv run … langgraph dev' for Python. Node.js or uv must be
installed, and managed-deepagents must be installed in the project, since the
build vendors that runtime.

While it runs, the project is watched: code and manifest edits rebuild into
.mda/dev, instructions.md and skills/ sync into the local Context Hub mock, and
an edited env file is restaged and the server restarted. --no-reload turns the
watching off. Schedules under schedules/ are provisioned on the local server
unless --no-schedules is given. Ctrl-C stops the server and everything it
started.

The dev server is given LANGSMITH_API_KEY, LANGSMITH_ENDPOINT and
LANGSMITH_WORKSPACE_ID in its environment: the key from --api-key, the shell,
the project's env file, or an API key the profile stores. It is used for
tracing, sandboxes, connections and user memory, and is not written to any
file. A profile signed in with 'langsmith auth login' has no API key. The
server is then given the profile instead (LANGSMITH_PROFILE, with its endpoint
and workspace, never its access token), and a managed-deepagents runtime that
supports it signs in from that profile. With an older runtime, or when the
project's env file or your shell names another LangSmith than the profile's,
the server runs without credentials and those features need LANGSMITH_API_KEY
in the project's env file. A project that declares a sandbox recipe,
user-owned connections or user memory does not start without a key.`,
		Example: `  langsmith mda dev
  langsmith mda dev ./my-agent --port 8123
  langsmith mda dev --no-browser --no-reload
  langsmith --profile dev mda dev --env-file .env.staging`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			opts := mda.DevOptions{
				Path:        path,
				NoBrowser:   noBrowser,
				NoReload:    noReload,
				Tunnel:      tunnel,
				NoSchedules: noSchedules,
				Terminal:    mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}
			if cmd.Flags().Changed("port") {
				if port > 65535 {
					return exitcode.WithCode(fmt.Errorf("invalid value '%d' for '--port <PORT>': %d is not in 0..=65535", port, port), exitcode.Input)
				}
				value := uint16(port)
				opts.Port = &value
			}
			if cmd.Flags().Changed("hostname") {
				opts.Hostname = &hostname
			}
			var err error
			if opts.EnvFile, err = mda.ResolveEnvFileFlag(envFile); err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if opts.Auth, err = mdaCLIAuth(); err != nil {
				return err
			}
			return mdaFinish(mda.RunDev(cmd.Context(), opts))
		},
	}
	f := cmd.Flags()
	f.UintVarP(&port, "port", "p", 0, "Port the dev server binds to (defaults to the LangGraph CLI default, 2024)")
	f.StringVar(&hostname, "hostname", "", "Hostname the dev server binds to (defaults to the LangGraph CLI default)")
	f.BoolVar(&noBrowser, "no-browser", false, "Prevent the dev server from opening Studio in a browser when it starts")
	f.BoolVar(&noReload, "no-reload", false, "Disable the dev server's hot reload")
	f.BoolVar(&tunnel, "tunnel", false, "Expose the dev server through a public Cloudflare tunnel, for browsers that block requests from the HTTPS Studio origin to localhost (Safari, Brave)")
	f.BoolVar(&noSchedules, "no-schedules", false, "Do not provision schedules/ on the local server, so they never fire while you iterate")
	f.StringVar(&envFile, "env-file", "", "Stage environment variables from this file instead of the project .env (or .env.local), and reload when it changes")
	mdaPlainOutput(cmd)
	return cmd
}
