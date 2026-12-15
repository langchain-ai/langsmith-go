package cmd

import (
	"path/filepath"

	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

func newMDABuildCmd() *cobra.Command {
	var out string
	cmd := &cobra.Command{
		Use:   "build [PATH]",
		Short: "Compile a Deep Agent project into a managed LangGraph app",
		Long: `Compile a Deep Agent project into a managed LangGraph app.

PATH is the Deep Agent project (defaults to the current directory). The build
makes no LangSmith request and needs no credentials.

The project needs managed-deepagents installed ('npm install' for TypeScript,
'uv sync' or pip into the project's virtualenv for Python): the build vendors
that runtime. For a TypeScript project npm also writes the build's
package-lock.json.`,
		Example: `  langsmith mda build
  langsmith mda build ./my-agent
  langsmith mda build --out /tmp/my-agent-build`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			installation, err := mda.InstallationFromEnv()
			if err != nil {
				return err
			}
			project, err := installation.LoadProject(path)
			if err != nil {
				return err
			}
			outDir := out
			if !cmd.Flags().Changed("out") {
				outDir = filepath.Join(project.Root, ".mda", "build")
			}
			runtime, err := mda.ResolveRuntime(installation, project)
			if err != nil {
				return err
			}
			summary, err := mda.Compile(cmd.Context(), project, outDir, runtime, mda.CompileOptions{Stderr: cmd.ErrOrStderr()})
			if err != nil {
				return mdaFinish(err)
			}
			return mda.ShowBuildSummary(cmd.ErrOrStderr(), summary, path)
		},
	}
	cmd.Flags().StringVar(&out, "out", "", `Output directory for the compiled app (defaults to <path>/.mda/build). The directory is emptied before the build, so it must be missing, empty, or a directory a previous build wrote`)
	mdaPlainOutput(cmd)
	return cmd
}
