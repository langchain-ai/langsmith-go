package cmd

import (
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDADeleteCmd() *cobra.Command {
	var (
		target mdaHubTargetFlags
		yes    bool
	)
	cmd := &cobra.Command{
		Use:     "delete [PATH]",
		Aliases: []string{"destroy"},
		Short:   "Delete a deployed Deep Agent and the LangSmith resources it created",
		Long: `Delete a deployed Deep Agent and the LangSmith resources it created.

PATH is the Deep Agent project (defaults to the current directory). Delete
removes the Agent Server and its tracing project, its schedules, its Context
Hub repo with the memory repos under it, the managed sandboxes, recipe
snapshots and image registry its runtime created, and the Agent Auth
connections its channels set up. Agent memory, thread history and recipe
snapshots cannot be recovered.

Every step treats a resource that is already gone as done, so a delete that
stopped partway can be run again. The resources are listed before anything is
removed. Without a terminal, --yes is required.`,
		Example: `  langsmith mda delete
  langsmith mda delete ./my-agent -n my-agent
  langsmith mda delete --yes`,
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
			err = mdaFinish(mda.RunDelete(cmd.Context(), mda.DeleteOptions{
				Path:     path,
				Target:   resolved,
				Yes:      yes,
				Terminal: mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}))
			if mda.IsReported(err) {
				// Delete closed its own output with the failure.
				return ReportedError{Err: err}
			}
			return err
		},
	}
	target.register(cmd)
	cmd.Flags().BoolVarP(&yes, "yes", "y", false, "Delete without asking for confirmation")
	mdaPlainOutput(cmd)
	return cmd
}
