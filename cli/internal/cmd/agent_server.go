package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/langchain-ai/langsmith-go/cli/internal/agentserver"
	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/spf13/cobra"
)

func newAgentServerCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent-server",
		Short: "Build, run and deploy LangGraph Agent Servers (experimental)",
		Long: `Build, run and deploy LangGraph Agent Servers (currently in experimental
preview).

These are the LangGraph CLI's commands, reading the same langgraph.json. They
use the LangSmith credentials this CLI resolved: --api-key, then
LANGSMITH_API_KEY, then the profile from 'langsmith auth login' (--profile).
They need no API key of their own.`,
		Example: `  langsmith agent-server new ./my-agent --template new-langgraph-project-python
  langsmith agent-server dev
  langsmith agent-server validate
  langsmith agent-server dockerfile Dockerfile
  langsmith agent-server build -t my-agent
  langsmith agent-server deploy`,
	}
	cmd.AddCommand(newAgentServerValidateCmd())
	cmd.AddCommand(newAgentServerDockerfileCmd())
	cmd.AddCommand(newAgentServerBuildCmd())
	cmd.AddCommand(newAgentServerDevCmd())
	cmd.AddCommand(newAgentServerNewCmd())
	cmd.AddCommand(newAgentServerDeployCmd())
	return cmd
}

// agentServerImageFlags are the flags that choose the base image, shared by
// every command that writes a Dockerfile.
type agentServerImageFlags struct {
	baseImage         string
	apiVersion        string
	engineRuntimeMode string
}

var agentServerEngineRuntimeModes = []string{"combined_queue_worker", "distributed"}

func (f *agentServerImageFlags) register(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.StringVar(&f.baseImage, "base-image", "",
		"Base image for the Agent Server, for example langchain/langgraph-server:0.2 (default langchain/langgraph-api, or langchain/langgraphjs-api for JavaScript)")
	flags.StringVar(&f.apiVersion, "api-version", "",
		"Agent Server version for the base image (default the latest stable). A range like ~=0.11.0 takes the newest compatible release, and >~=0.11.0 also later stable ones")
	flags.StringVar(&f.engineRuntimeMode, "engine-runtime-mode", agentServerEngineRuntimeModes[0],
		"Runtime mode: "+strings.Join(agentServerEngineRuntimeModes, " or ")+". distributed uses separate executor and orchestrator containers")
}

// validate is click.Choice's check, with its message.
func (f *agentServerImageFlags) validate() error {
	for _, mode := range agentServerEngineRuntimeModes {
		if f.engineRuntimeMode == mode {
			return nil
		}
	}
	return &agentserver.UsageError{Msg: fmt.Sprintf(
		"Invalid value for '--engine-runtime-mode': '%s' is not one of 'combined_queue_worker', 'distributed'.",
		f.engineRuntimeMode)}
}

// agentServerExit ends the process with a program's exit status. Tests
// replace it.
var agentServerExit = os.Exit

// agentServerContext is the command's context, ended by Ctrl-C or SIGTERM so
// that a docker the command started is stopped with it.
func agentServerContext(cmd *cobra.Command) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
}

// addAgentServerConfigFlag registers --config, which every agent-server
// command that reads a langgraph.json takes.
func addAgentServerConfigFlag(cmd *cobra.Command, config *string) {
	cmd.Flags().StringVarP(config, "config", "c", agentserver.DefaultConfig,
		"Path to the configuration file declaring dependencies, graphs and environment variables")
}

// agentServerPlainOutput marks a command that prints lines for a person,
// never JSON, so it takes no --jq.
func agentServerPlainOutput(cmd *cobra.Command) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[cmdutil.NoJSONOutputAnnotation] = "true"
}

// agentServerFinish turns a failure the command already printed into one the
// CLI does not print again.
func agentServerFinish(err error) error {
	if errors.Is(err, agentserver.ErrReported) || errors.Is(err, context.Canceled) {
		return ReportedError{Err: err}
	}
	// A program the command ran failed and printed why: exit as it did.
	if exit, ok := errors.AsType[*agentserver.ExitError](err); ok {
		agentServerExit(exit.Code)
		return ReportedError{Err: err}
	}
	return err
}

func newAgentServerDockerfileCmd() *cobra.Command {
	var (
		config           string
		addDockerCompose bool
		image            agentServerImageFlags
	)
	cmd := &cobra.Command{
		Use:   "dockerfile SAVE_PATH",
		Short: "Generate a Dockerfile for the Agent Server",
		Long: `Generate a Dockerfile for the Agent Server and write it to SAVE_PATH.

With --add-docker-compose, a docker-compose.yml that runs the server with
Redis and Postgres, a .dockerignore, and an .env with commented-out examples
(unless one exists) are written beside it. That needs Docker, to see which
Compose features it supports.`,
		Example: `  langsmith agent-server dockerfile Dockerfile
  langsmith agent-server dockerfile deploy/Dockerfile --add-docker-compose
  langsmith agent-server dockerfile Dockerfile -c ./apps/agent/langgraph.json --api-version 0.8`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := image.validate(); err != nil {
				return err
			}
			ctx, stop := agentServerContext(cmd)
			defer stop()
			return agentServerFinish(agentserver.RunDockerfile(ctx, agentserver.DockerfileOptions{
				SavePath:          args[0],
				ConfigPath:        config,
				AddDockerCompose:  addDockerCompose,
				BaseImage:         image.baseImage,
				APIVersion:        image.apiVersion,
				EngineRuntimeMode: image.engineRuntimeMode,
			}, cmd.OutOrStdout(), cmd.ErrOrStderr()))
		},
	}
	addAgentServerConfigFlag(cmd, &config)
	cmd.Flags().BoolVar(&addDockerCompose, "add-docker-compose", false,
		"Also write a docker-compose.yml, a .dockerignore and an .env for running the Agent Server with Docker Compose")
	image.register(cmd)
	agentServerPlainOutput(cmd)
	return cmd
}

func newAgentServerBuildCmd() *cobra.Command {
	var (
		config         string
		tag            string
		pull, noPull   bool
		installCommand string
		buildCommand   string
		image          agentServerImageFlags
	)
	cmd := &cobra.Command{
		Use:   "build -t TAG [flags] [-- DOCKER_BUILD_ARGS...]",
		Short: "Build the Agent Server Docker image",
		Long: `Build the Agent Server Docker image for a langgraph.json.

The Dockerfile is generated and given to 'docker build' on stdin. Arguments
after -- go to 'docker build' as they are.

--install-command and --build-command are for JavaScript projects in a
monorepo: with either, the image is built from the working directory, the
install command runs there and the build command in the langgraph.json's
directory.`,
		Example: `  langsmith agent-server build -t my-agent
  langsmith agent-server build -t my-agent --no-pull -c ./apps/agent/langgraph.json
  langsmith agent-server build -t my-agent -- --platform linux/amd64`,
		Args: cobra.ArbitraryArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if tag == "" {
				return &agentserver.UsageError{Msg: "Missing option '--tag' / '-t'."}
			}
			if err := image.validate(); err != nil {
				return err
			}
			ctx, stop := agentServerContext(cmd)
			defer stop()
			return agentServerFinish(agentserver.RunBuild(ctx, agentserver.BuildCommandOptions{
				ConfigPath:        config,
				Tag:               tag,
				Pull:              pull && !noPull,
				BaseImage:         image.baseImage,
				APIVersion:        image.apiVersion,
				EngineRuntimeMode: image.engineRuntimeMode,
				InstallCommand:    installCommand,
				BuildCommand:      buildCommand,
				DockerBuildArgs:   args,
			}, cmd.OutOrStdout(), cmd.ErrOrStderr()))
		},
	}
	addAgentServerConfigFlag(cmd, &config)
	flags := cmd.Flags()
	flags.StringVarP(&tag, "tag", "t", "", "Tag for the Docker image (required)")
	flags.BoolVar(&pull, "pull", true, "Pull the latest base image before building")
	flags.BoolVar(&noPull, "no-pull", false, "Build on the base image that is already local")
	cmd.MarkFlagsMutuallyExclusive("pull", "no-pull")
	flags.StringVar(&installCommand, "install-command", "",
		"Install command to run from the build context root (default: chosen from the package manager's lockfile)")
	flags.StringVar(&buildCommand, "build-command", "",
		"Build command to run from the langgraph.json directory (default: the Agent Server's own build)")
	image.register(cmd)
	// The Python CLI hands flags it does not know to docker. Here they go
	// after --, so that a mistyped flag is not sent to docker in silence.
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		if strings.Contains(err.Error(), "unknown") {
			return fmt.Errorf("%w (arguments for 'docker build' go after --)", err)
		}
		return err
	})
	cmd.Annotations = map[string]string{passthroughArgsAnnotation: "true"}
	agentServerPlainOutput(cmd)
	return cmd
}

func newAgentServerValidateCmd() *cobra.Command {
	var config string
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate the LangGraph configuration file",
		Long: `Validate the LangGraph configuration file.

Checks langgraph.json the way build and deploy do, without building anything,
and warns about top-level keys it does not recognize. Exits non-zero when the
file is not valid.`,
		Example: `  langsmith agent-server validate
  langsmith agent-server validate -c ./apps/agent/langgraph.json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return agentServerFinish(agentserver.RunValidate(config, cmd.OutOrStdout(), cmd.ErrOrStderr()))
		},
	}
	addAgentServerConfigFlag(cmd, &config)
	agentServerPlainOutput(cmd)
	return cmd
}
