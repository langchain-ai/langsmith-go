package cmd

import (
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDAMemoryCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "memory",
		Short: "Upload files into a deployed agent's memory",
		Long:  "Upload files into a deployed agent's memory.",
	}
	cmd.AddCommand(newMDAMemoryUploadCmd())
	return cmd
}

func newMDAMemoryUploadCmd() *cobra.Command {
	var (
		target  mdaHubTargetFlags
		project string
		dryRun  bool
	)
	cmd := &cobra.Command{
		Use:   "upload FOLDER",
		Short: "Upload a folder of files into a deployed agent's memory",
		Long: `Upload a folder of files into a deployed agent's memory (memories/agent/).
Files the agent's memory already has are skipped.

FOLDER's files become memories/agent/<path>. The project must turn on agent
memory in memory.ts or memory.py, and its Agent Server must already be
deployed. Only text files are uploaded; symlinks are refused.`,
		Example: `  langsmith mda memory upload ./notes --dry-run
  langsmith mda memory upload ./notes
  langsmith mda memory upload ./notes --project ./my-agent -n my-agent`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			resolved, err := target.resolve(cmd)
			if err != nil {
				return err
			}
			return mdaFinish(mda.RunMemoryUpload(cmd.Context(), mda.MemoryUploadOptions{
				Folder:   args[0],
				Path:     project,
				Target:   resolved,
				DryRun:   dryRun,
				Terminal: mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}))
		},
	}
	cmd.Flags().StringVar(&project, "project", ".", "Path to the Deep Agent project (defaults to the current directory)")
	target.register(cmd)
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "List what would upload and what would be skipped, without writing")
	mdaPlainOutput(cmd)
	return cmd
}
