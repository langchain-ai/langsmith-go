package cmd

import (
	"fmt"
	"io"

	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/spf13/cobra"
)

func newProjectDeleteCmd() *cobra.Command {
	var projectName, projectID string

	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Permanently delete a tracing project and all of its traces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			c, err := getClient()
			if err != nil {
				return err
			}

			ctx := cmd.Context()
			id, err := resolveSessionID(ctx, c, projectName, projectID, "project delete")
			if err != nil {
				return err
			}
			project, err := c.SDK.Sessions.GetV2(ctx, id, langsmith.SessionGetV2Params{
				IncludeStats: langsmith.F(true),
			})
			if err != nil {
				return fmt.Errorf("getting tracing project %s: %w", id, err)
			}

			if err := confirmDelete(cmd, deleteConfirmation{
				target:   "the tracing project and all of its traces",
				identity: fmt.Sprintf("Project: %q (id: %s, runs: %d)", project.Name, project.ID, project.RunCount),
				noSkip:   true,
			}); err != nil {
				return err
			}

			if err := c.SDK.Sessions.Delete(ctx, id); err != nil { //nolint:staticcheck // keeps v1's "deleting" output until 1.0.0 moves the command to v2
				return fmt.Errorf("deleting tracing project %s: %w", id, err)
			}
			warnProjectDeleteOutput(cmd.ErrOrStderr(), noticesAsJSON())
			// The API accepts the delete (202) and removes the project and
			// its traces in the background, so it is not gone yet.
			return output.OutputJSON(map[string]any{
				"status": "deleting",
				"id":     project.ID,
				"name":   project.Name,
			}, "")
		},
	}

	addProjectFlags(cmd, &projectName, &projectID)
	// Deleting a project and its traces has no --yes: only a person at a
	// terminal can confirm it.
	markConfirms(cmd)
	return cmd
}

// projectDeleteV2In is the major version from which projects delete calls
// DELETE /api/v2/sessions/{session_id}. That endpoint removes the project
// before it responds, so the command reports "deleted" instead of "deleting".
const projectDeleteV2In = "1.0.0"

// warnProjectDeleteOutput writes the deprecation warning for the "deleting"
// status projects delete prints until projectDeleteV2In.
func warnProjectDeleteOutput(w io.Writer, asJSON bool) {
	writeDeprecationWarning(w, deprecationWarning{
		Deprecated:  true,
		Kind:        "output",
		Name:        "projects delete status deleting",
		RemovedIn:   projectDeleteV2In,
		Replacement: "deleted",
		Message: fmt.Sprintf(`projects delete prints "status": "deleting" because the project and its traces are removed in the background; `+
			`from %s it removes the project before returning and prints "status": "deleted". Treat both values as success.`, projectDeleteV2In),
	}, asJSON)
}
