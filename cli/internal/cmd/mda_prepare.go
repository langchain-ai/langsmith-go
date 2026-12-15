package cmd

import (
	"errors"
	"os"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/mda"
	"github.com/spf13/cobra"
)

// newMDAPrepareCmd is `mda prepare`, which the LangSmith build runner runs on
// a checked-out project. It is hidden: nobody runs it by hand.
func newMDAPrepareCmd() *cobra.Command {
	var (
		out, deploymentID, revisionID, envJSON, hostURL, snapshotOwner, phase, deploymentName string
		preview                                                                               bool
	)
	cmd := &cobra.Command{
		Use:    "prepare [PATH]",
		Short:  "Prepare a checked-out Deep Agent project for a LangSmith build job",
		Hidden: true,
		Long: `Prepare a checked-out Deep Agent project for a LangSmith build job.

The LangSmith build runner runs this on a cloned repository, for an Agent
Server and revision that already exist. It checks the model key, ingress
secret and connections the agent needs, syncs instructions and skills to the
Agent Server's Context Hub repo with the repository winning, compiles the
project, bakes a sandbox recipe snapshot when the project declares one, and
reports the build's artifacts for the revision. It never prompts.

'--phase compile' compiles and makes no LangSmith request; '--phase provision'
runs every other step on that output.

Credentials are the build runner's own, not a langsmith profile's:
LANGSMITH_API_KEY, LANGSMITH_ENDPOINT and LANGSMITH_WORKSPACE_ID from the
environment, and the revision's build credential in MDA_BUILD_ARTIFACTS_TOKEN.`,
		Example: `  langsmith mda prepare --agent-server-id ID --revision-id ID --env-json secrets.json
  langsmith mda prepare --phase compile --deployment-name my-agent --agent-server-id ID --revision-id ID
  langsmith mda prepare --phase provision --agent-server-id ID --revision-id ID --env-json secrets.json`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// The runner-only credential leaves the environment before any
			// project code, package installer or compiler can inherit it.
			buildToken := os.Getenv(mda.BuildArtifactsTokenEnv)
			if err := os.Unsetenv(mda.BuildArtifactsTokenEnv); err != nil {
				return err
			}

			path := "."
			if len(args) == 1 {
				path = args[0]
			}
			var missing []string
			if !cmd.Flags().Changed("agent-server-id") && !cmd.Flags().Changed("deployment-id") {
				missing = append(missing, "  --agent-server-id <AGENT_SERVER_ID>")
			}
			if !cmd.Flags().Changed("revision-id") {
				missing = append(missing, "  --revision-id <UUID>")
			}
			if len(missing) > 0 {
				return exitcode.WithCode(errors.New("the following required arguments were not provided:\n"+strings.Join(missing, "\n")), exitcode.Input)
			}
			parsedPhase, err := mda.ParsePreparePhase(phase)
			if err != nil {
				return exitcode.WithCode(err, exitcode.Input)
			}
			if parsedPhase == mda.PrepareCompile && !cmd.Flags().Changed("deployment-name") {
				return exitcode.WithCode(errors.New("--deployment-name is required with --phase compile"), exitcode.Input)
			}
			err = mdaFinish(mda.RunPrepare(cmd.Context(), mda.PrepareOptions{
				Phase:               parsedPhase,
				DeploymentName:      deploymentName,
				BuildArtifactsToken: buildToken,
				Path:                path,
				Out:                 out,
				DeploymentID:        deploymentID,
				RevisionID:          revisionID,
				EnvJSON:             envJSON,
				HostURL:             hostURL,
				IsPreview:           preview,
				SnapshotOwner:       snapshotOwner,
				Terminal:            mda.NewTerminal(cmd.InOrStdin(), cmd.ErrOrStderr()),
			}))
			if mda.IsReported(err) {
				// Prepare closed its own output with the failure.
				return ReportedError{Err: err}
			}
			return err
		},
	}
	f := cmd.Flags()
	f.StringVar(&out, "out", "", "Output directory for the compiled app (defaults to <path>/.mda/build)")
	f.StringVar(&deploymentID, "agent-server-id", "", "Agent Server this build belongs to")
	f.StringVar(&deploymentID, "deployment-id", "", "Alias of --agent-server-id")
	f.StringVar(&revisionID, "revision-id", "", "Revision this build belongs to")
	f.StringVar(&envJSON, "env-json", "", "JSON object file holding the Agent Server's secrets")
	f.StringVar(&hostURL, "host-url", "", "Host backend URL override (advanced)")
	f.BoolVar(&preview, "preview", false, "Prepare a preview Agent Server: never reconcile schedules or channels")
	f.StringVar(&snapshotOwner, "snapshot-owner", "", "Agent Server name whose sandbox snapshots this build shares")
	f.StringVar(&phase, "phase", "all", "Part of prepare to run: "+strings.Join(mda.PreparePhaseNames, ", ")+". Build runners run compile without credentials, then provision on its output")
	f.StringVar(&deploymentName, "deployment-name", "", "Deployment name, required with --phase compile")
	_ = f.MarkHidden("host-url")
	_ = f.MarkHidden("deployment-id")
	mdaPlainOutput(cmd)
	return cmd
}
