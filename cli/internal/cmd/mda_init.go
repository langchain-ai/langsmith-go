package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

// mdaInitFromConflicts are the `mda init` flags that set what a Fleet export
// already decides, so --from and --from-snapshot take none of them.
var mdaInitFromConflicts = []string{"interactive", "instructions", "instructions-file", "memory", "model", "no-sandbox", "channel", "channels"}

// mdaInitFlagUsage is how the mda command line names each flag in a usage
// error.
var mdaInitFlagUsage = map[string]string{
	"interactive":       "--interactive",
	"instructions":      "--instructions <TEXT>",
	"instructions-file": "--instructions-file <PATH>",
	"memory":            "--memory <SCOPE>",
	"model":             "--model <SPEC>",
	"no-sandbox":        "--no-sandbox",
	"channel":           "--channel <CHANNEL>",
	"channels":          "--channel <CHANNEL>",
	"from":              "--from <AGENT_ID>",
	"from-snapshot":     "--from-snapshot <DIR>",
	"workspace-id":      "--workspace-id <WORKSPACE_ID>",
	"host-url":          "--host-url <HOST_URL>",
	"env-file":          "--env-file <PATH>",
}

// mdaChannelValues collects --channel and its --channels alias in the order
// they were given.
type mdaChannelValues []string

func (v *mdaChannelValues) String() string { return strings.Join(*v, ",") }
func (v *mdaChannelValues) Type() string   { return "CHANNEL" }
func (v *mdaChannelValues) Set(value string) error {
	*v = append(*v, value)
	return nil
}

func newMDAInitCmd() *cobra.Command {
	var (
		interactive, noSandbox                                  bool
		instructions, instructionsFile, memory, model, language string
		from, fromSnapshot, workspaceID, hostURL, envFile       string
		channels                                                mdaChannelValues
	)
	cmd := &cobra.Command{
		Use:   "init [NAME]",
		Short: "Scaffold a new Deep Agent project",
		Long: `Scaffold a new Deep Agent project.

NAME is the new project directory; in a terminal it is asked for when omitted.

--language selects the project language, typescript or python. Without it the
language is the one of the managed-deepagents package that launched the
command (MDA_INSTALL_CHANNEL: npm is TypeScript, pypi is Python), and
otherwise it is asked for in a terminal.

The project's .env is written with an empty LANGSMITH_API_KEY line: no
credential is copied into it, and none is needed to create a project. With
--from, the Fleet agent is read with the credentials langsmith resolved:
--api-key, LANGSMITH_API_KEY, or the profile.

Docs:
  https://docs.langchain.com/langsmith/python/managed-deep-agents-quickstart
  https://docs.langchain.com/langsmith/javascript/managed-deep-agents-quickstart`,
		Example: `  langsmith mda init my-agent --language typescript
  langsmith mda init my-agent --language python --model anthropic:claude-sonnet-5-5 -c slack
  langsmith mda init my-agent --language python --instructions-file prompt.md --memory agent
  langsmith mda init my-agent --language typescript -i`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := mdaInitCheckFlags(cmd); err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if err := mdaRejectEmptyFlags(cmd); err != nil {
				return err
			}
			changed := func(name string) bool { return cmd.Flags().Changed(name) }
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			opts := mda.InitOptions{
				Cwd:         cwd,
				Interactive: interactive,
				NoSandbox:   noSandbox,
				Terminal:    mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
				Stdin:       cmd.InOrStdin(),
				Stdout:      cmd.OutOrStdout(),
			}
			if len(args) == 1 {
				opts.Name = &args[0]
			}
			if changed("language") {
				parsed, err := mda.ParseInitLanguage(language)
				if err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
				opts.Language = &parsed
			}
			if changed("instructions") {
				opts.Instructions = &instructions
			}
			if changed("instructions-file") {
				opts.InstructionsFile = &instructionsFile
			}
			if changed("memory") {
				choice := mda.MemoryChoice(memory)
				if choice != mda.MemoryChoiceAgent && choice != mda.MemoryChoiceNone {
					return exitcode.WithCode(fmt.Errorf("invalid value '%s' for '--memory <SCOPE>' [possible values: agent, none]", memory), exitcode.Input)
				}
				opts.Memory = &choice
			}
			if changed("model") {
				opts.Model = &model
			}
			for _, value := range channels {
				kind, err := mda.ParseChannelKind(value)
				if err != nil {
					return exitcode.WithCode(fmt.Errorf("invalid value '%s' for '--channel <CHANNEL>' [possible values: %s]", value, strings.Join(mda.ChannelKindNames, ", ")), exitcode.Input)
				}
				opts.Channels = append(opts.Channels, kind)
			}
			switch {
			case changed("from"):
				source := mda.FleetExportSource{AgentID: from, WorkspaceID: workspaceID, HostURL: hostURL}
				if source.EnvFile, err = mda.ResolveEnvFileFlag(envFile); err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
				if source.Auth, err = mdaCLIAuth(); err != nil {
					return err
				}
				opts.Fleet = &source
			case changed("from-snapshot"):
				// A saved snapshot is read from disk: no request, no
				// credentials.
				opts.Fleet = &mda.FleetExportSource{SnapshotDir: fromSnapshot}
			}
			err = mdaFinish(mda.RunInit(cmd.Context(), opts))
			if mda.IsReported(err) {
				return ReportedError{Err: err}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.BoolVarP(&interactive, "interactive", "i", false, "Offer a coding-agent handoff after scaffolding")
	f.StringVar(&language, "language", "", "Project language: typescript or python (also ts, py)")
	f.StringVar(&instructions, "instructions", "", "System prompt to write into instructions.md")
	f.StringVar(&instructionsFile, "instructions-file", "", `Read the system prompt for instructions.md from a file, or from stdin when given "-"`)
	f.StringVar(&memory, "memory", "", "Durable memory to declare: agent (deployment-shared memory at /memories/agent/) or none. Omitted means no memory")
	f.StringVar(&model, "model", "", "Model the agent runs on, as provider:model (for example openai:gpt-6-luna)")
	f.BoolVar(&noSandbox, "no-sandbox", false, "Leave out the managed sandbox declaration")
	f.VarP(&channels, "channel", "c", "Messaging channel to scaffold into the new project: "+strings.Join(mda.ChannelKindNames, ", ")+". Repeatable")
	f.Var(&channels, "channels", "Alias of --channel")
	f.StringVar(&from, "from", "", "Export this Fleet agent into the new project")
	f.StringVar(&fromSnapshot, "from-snapshot", "", "Export a Fleet agent an earlier --from saved (its .data/<agent-id> directory), without network access")
	f.StringVar(&workspaceID, "workspace-id", "", "Workspace of the Fleet agent (overrides LANGSMITH_WORKSPACE_ID)")
	f.StringVar(&hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.StringVar(&envFile, "env-file", "", "Read environment variables from this file instead of the .env in the current directory")
	_ = f.MarkHidden("from-snapshot")
	_ = f.MarkHidden("host-url")
	mdaPlainOutput(cmd)
	return cmd
}

// mdaInitCheckFlags applies the mda command line's rules between `mda init`
// flags: which cannot be combined, and which need --from.
func mdaInitCheckFlags(cmd *cobra.Command) error {
	changed := func(name string) bool { return cmd.Flags().Changed(name) }
	conflict := func(a, b string) error {
		if changed(a) && changed(b) {
			return fmt.Errorf("the argument '%s' cannot be used with '%s'", mdaInitFlagUsage[a], mdaInitFlagUsage[b])
		}
		return nil
	}
	var errs []error
	errs = append(errs, conflict("instructions", "instructions-file"))
	for _, source := range []string{"from", "from-snapshot"} {
		for _, name := range mdaInitFromConflicts {
			errs = append(errs, conflict(source, name))
		}
	}
	errs = append(errs, conflict("from", "from-snapshot"))
	for _, name := range []string{"workspace-id", "host-url", "env-file"} {
		errs = append(errs, conflict("from-snapshot", name))
		if changed(name) && !changed("from") {
			errs = append(errs, fmt.Errorf("the following required arguments were not provided:\n  %s", mdaInitFlagUsage["from"]))
		}
	}
	// The first broken rule is the one reported.
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return errors.Join(errs...)
}
