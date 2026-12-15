package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	lsconfig "github.com/langchain-ai/langsmith-go/cli/internal/config"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

// mdaCLIAuth returns what this CLI resolved from its global flags, the
// environment and the selected profile, for a command implemented in the mda
// package. The project's env file is applied there, on top of this.
//
// A profile whose API key cannot be read is not an error here: the project's
// env file may supply the key, so the failure is kept for the command that
// turns out to need the profile's.
func mdaCLIAuth() (mda.CLIAuth, error) {
	flags := currentGlobalFlags()
	auth := mda.CLIAuth{
		APIKeyFlag:    flags.APIKey,
		APIURLFlag:    client.NormalizeURL(flags.APIURL),
		WorkspaceFlag: flags.WorkspaceID,
		ProfilePinned: flags.Profile != "",
	}
	opts, err := resolveClientOptionsFor(flags)
	var keyErr *profileAPIKeyError
	switch {
	case errors.As(err, &keyErr):
		auth.ProfileErr = err
	case err != nil:
		return mda.CLIAuth{}, err
	case opts.ProfileName != "":
		// resolveClientOptionsFor sets a profile name only when the
		// credentials are the profile's own: an OAuth session, or an API key
		// it holds.
		auth.Profile = client.Options{APIKey: opts.APIKey, ProfileName: opts.ProfileName}
	}
	if cfg, err := lsconfig.Load(); err == nil {
		if name, profile, ok := cfg.ResolveProfile(flags.Profile, strings.TrimSpace(os.Getenv("LANGSMITH_PROFILE"))); ok {
			auth.ProfileName = name
			auth.ProfileAPIURL = client.NormalizeURL(profile.APIURL)
			auth.ProfileWorkspaceID = profile.WorkspaceID
		}
	}
	return auth, nil
}

func newMDALogsCmd() *cobra.Command {
	var (
		name, level, workspaceID, hostURL, envFile string
		lines                                      uint32
		follow, noFollow                           bool
	)
	cmd := &cobra.Command{
		Use:   "logs [PATH]",
		Short: "Tail the Agent Server logs of a deployed Deep Agent",
		Long: `Tail the Agent Server logs of a deployed Deep Agent.

PATH is the Deep Agent project (defaults to the current directory); its .env is
read for LANGSMITH_ENDPOINT, LANGSMITH_WORKSPACE_ID and LANGSMITH_API_KEY.

A terminal gets a live tail; a pipe or file gets the recent lines once, so
'langsmith mda logs -n my-agent | grep ERROR' ends. Log lines go to stdout and
status messages to stderr.

Without --name the Agent Server name is the agent name written in the
project's agent file (agent.ts, agent.tsx or agent.py), read without running
it. A Python project needs python3 on PATH for that.`,
		Example: `  langsmith mda logs
  langsmith mda logs -n my-agent
  langsmith mda logs -n my-agent --level error --no-follow
  langsmith --profile dev mda logs -n my-agent -l 200`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			if lines < 1 || lines > 10_000 {
				return exitcode.WithCode(fmt.Errorf("invalid value '%d' for '--lines <LINES>': %d is not in 1..=10000", lines, lines), exitcode.Input)
			}
			var minLevel mda.LogLevel
			if level != "" {
				parsed, err := mda.ParseLogLevel(level)
				if err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
				minLevel = parsed
			}

			envFile, err := mda.ResolveEnvFileFlag(envFile)
			if err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			auth, err := mdaCLIAuth()
			if err != nil {
				return err
			}
			// Neither flag: follow only when a human is watching.
			tail := follow
			if !follow && !noFollow {
				tail = cmd.OutOrStdout() == os.Stdout && term.IsTerminal(int(os.Stdout.Fd()))
			}
			if cmd.OutOrStdout() == os.Stdout {
				mda.IgnoreBrokenPipe()
			}
			return mda.RunLogs(cmd.Context(), mda.LogsOptions{
				Path:        path,
				Name:        name,
				Lines:       lines,
				Level:       minLevel,
				Follow:      tail,
				WorkspaceID: workspaceID,
				HostURL:     hostURL,
				EnvFile:     envFile,
				Auth:        auth,
				Stdout:      cmd.OutOrStdout(),
				Stderr:      cmd.ErrOrStderr(),
			})
		},
	}
	f := cmd.Flags()
	f.StringVarP(&name, "name", "n", "", "Agent Server name (defaults to the agent name from the project)")
	f.Uint32VarP(&lines, "lines", "l", 1000, "How many recent log lines to fetch")
	f.StringVar(&level, "level", "", "Only show entries at or above this severity: "+strings.Join(mda.LogLevelNames, ", "))
	f.BoolVarP(&follow, "follow", "f", false, "Keep streaming new logs. This is the default in an interactive terminal")
	f.BoolVar(&noFollow, "no-follow", false, "Print the recent logs and exit. This is the default when output is piped")
	f.StringVar(&workspaceID, "workspace-id", "", "Workspace ID to read from (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&envFile, "env-file", "", "Read environment variables from this file instead of the project .env")
	_ = f.MarkHidden("host-url")
	cmd.MarkFlagsMutuallyExclusive("follow", "no-follow")
	mdaPlainOutput(cmd)
	return cmd
}

// mdaPlainOutput marks a command that prints lines for a person or for grep,
// never JSON, so it takes no --jq.
func mdaPlainOutput(cmd *cobra.Command) {
	if cmd.Annotations == nil {
		cmd.Annotations = map[string]string{}
	}
	cmd.Annotations[cmdutil.NoJSONOutputAnnotation] = "true"
}

// mdaWantsJSON reports whether the command was asked for JSON: --json,
// --format json, or --jq, which filters JSON. Unlike GetFormat it never
// defaults to JSON for a pipe: these commands print the mda command line's
// table unless asked.
func mdaWantsJSON() bool {
	return output.JQ() != "" || strings.EqualFold(flagOutputFormat, "json")
}

// mdaJSONOutput runs write, which prints the mda command line's JSON to the
// writer it is given, and applies --jq to it when one is set.
func mdaJSONOutput(cmd *cobra.Command, write func(io.Writer) error) error {
	if cmd.OutOrStdout() == os.Stdout {
		mda.IgnoreBrokenPipe()
	}
	expr := output.JQ()
	if expr == "" {
		return write(cmd.OutOrStdout())
	}
	var buffer bytes.Buffer
	if err := write(&buffer); err != nil {
		return err
	}
	if buffer.Len() == 0 {
		return nil
	}
	var model any
	decoder := json.NewDecoder(&buffer)
	decoder.UseNumber()
	if err := decoder.Decode(&model); err != nil {
		return fmt.Errorf("failed to read the command's JSON for --jq: %w", err)
	}
	return output.RenderJQ(cmd.OutOrStdout(), model, expr)
}

// mdaRejectEmptyFlags fails when a flag that selects the target was passed an
// empty value, as the mda command line does. An empty value is what a script
// passes when its variable is unset (--agent-environment "$TARGET"); read as
// "not given" it would silently pick the default target.
func mdaRejectEmptyFlags(cmd *cobra.Command) error {
	for _, check := range []struct{ name, message string }{
		{"name", "invalid value '' for '--name <NAME>': name must contain at least one ASCII letter or digit"},
		{"agent-environment", "invalid value '' for '--agent-environment <AGENT_ENVIRONMENT>' [possible values: " + strings.Join(mda.AgentEnvironmentNames, ", ") + "]"},
		{"env-file", "a value is required for '--env-file <PATH>' but none was supplied"},
	} {
		flag := cmd.Flags().Lookup(check.name)
		if flag != nil && flag.Changed && strings.TrimSpace(flag.Value.String()) == "" {
			return exitcode.WithCode(errors.New(check.message), exitcode.Input)
		}
	}
	return nil
}
