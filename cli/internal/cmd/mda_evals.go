package cmd

import (
	"fmt"
	"os"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDAEvalsCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:     "evals",
		Aliases: []string{"eval"},
		Short:   "Initialize evaluations for a Deep Agent project",
		Long: `Initialize evaluations for a Deep Agent project.

Evals run with Harbor: 'evals init' writes the Harbor job config and adapter
into the project and prints the command that runs them.`,
		Example: `  langsmith mda evals init
  langsmith mda evals init -i`,
	}
	cmd.AddCommand(newMDAEvalsInitCmd())
	cmd.AddCommand(newMDAEvalsCompileCmd())
	return cmd
}

func newMDAEvalsInitCmd() *cobra.Command {
	var interactive bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Initialize evaluations for a Deep Agent project",
		Long: `Initialize evaluations for the Deep Agent project in the current directory.

Creates evals/ (the Harbor dataset) with evals/harbor-job.json, which is
written once and then yours to edit, and stages the Harbor adapter under
.mda/evals/. The job config names the environment variables Harbor passes to
each trial (model provider keys, LANGSMITH_API_KEY, and the keys of the
project's .env) as ${NAME:-} templates; Harbor reads their values from your
shell when it runs, and no value is written to disk.

The command makes no LangSmith request and needs no credentials. The project
needs managed-deepagents installed, as 'langsmith mda build' does.`,
		Example: `  langsmith mda evals init
  langsmith mda evals init --interactive`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			stderr := cmd.ErrOrStderr()
			term := mda.NewTerminal(cmd.InOrStdin(), stderr)
			if interactive {
				if err := mda.RequireTerminal(term); err != nil {
					return exitcode.WithCode(err, exitcode.Input)
				}
			}
			cwd, err := os.Getwd()
			if err != nil {
				return err
			}
			summary, err := mda.EvalInit(mda.EvalInitOptions{Path: cwd})
			if err != nil {
				return err
			}
			if !interactive {
				return mda.ShowEvalNonInteractiveNextSteps(stderr, summary)
			}
			if err := mda.ShowEvalInitialized(stderr, summary); err != nil {
				return err
			}
			prompt, err := mda.EvalCodingAgentPrompt(summary)
			if err != nil {
				return err
			}
			outcome, err := mda.OfferHandoff(cmd.Context(), term, cmd.OutOrStdout(), summary.ProjectRoot, prompt, true)
			if err != nil {
				return mdaFinish(err)
			}
			if outcome == mda.HandoffPromptShown {
				if _, err := fmt.Fprintln(stderr); err != nil {
					return fmt.Errorf("failed to finish the coding-agent handoff: %w", err)
				}
			}
			return nil
		},
	}
	cmd.Flags().BoolVarP(&interactive, "interactive", "i", false, "Offer a coding-agent handoff after initializing the eval workspace")
	mdaPlainOutput(cmd)
	return cmd
}

// newMDAEvalsCompileCmd is the entrypoint the MDA Harbor job plugin calls
// before trials start; it is not for people, so it is hidden.
func newMDAEvalsCompileCmd() *cobra.Command {
	var model, artifactID string
	cmd := &cobra.Command{
		Use:    "compile [PATH]",
		Short:  "Internal entrypoint used by the MDA Harbor JobPlugin",
		Hidden: true,
		Args:   cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			_, err := mda.EvalCompile(cmd.Context(), mda.EvalCompileOptions{
				Path:       path,
				Model:      model,
				HasModel:   cmd.Flags().Changed("model"),
				ArtifactID: artifactID,
				Stderr:     cmd.ErrOrStderr(),
			})
			return mdaFinish(err)
		},
	}
	cmd.Flags().Var(&mdaSingleValue{value: &model, name: "model", valueName: "MODEL"}, "model", "Model override for this eval artifact")
	cmd.Flags().StringVar(&artifactID, "artifact-id", "", "Compile into this job-scoped artifact UUID (Harbor plugin use only)")
	_ = cmd.Flags().MarkHidden("artifact-id")
	mdaPlainOutput(cmd)
	return cmd
}

// mdaSingleValue is a string flag that may be given once, as the mda command
// line's single-value options are: a repeat is an error, not an override.
type mdaSingleValue struct {
	value           *string
	name, valueName string
	set             bool
}

func (v *mdaSingleValue) String() string {
	if v.value == nil {
		return ""
	}
	return *v.value
}

func (v *mdaSingleValue) Set(value string) error {
	if v.set {
		return fmt.Errorf("the argument '--%s <%s>' cannot be used multiple times", v.name, v.valueName)
	}
	*v.value, v.set = value, true
	return nil
}

func (v *mdaSingleValue) Type() string { return "string" }
