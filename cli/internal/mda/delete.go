package mda

// Port of crates/mda/src/delete/mod.rs: `mda delete` tears down the LangSmith
// resources a deploy created.
//
// Deploy leaves several kinds of remote state behind, and only the first is
// obvious from the LangSmith deployments page:
//
//  1. the LangGraph deployment on the host backend;
//  2. the tracing project LangSmith auto-creates with the same name, a
//     separate resource that survives deployment deletion and then blocks the
//     next deploy of that name with a conflict;
//  3. the Context Hub agent repo for deploy-owned context, plus its per-user
//     ({name}--u--…), per-assistant ({name}--a--…) and legacy org
//     ({name}--t--…) memory children, which are keyed off the deploy name and
//     are not touched by host teardown;
//  4. the managed sandboxes the runtime provisioned, their recipe snapshots
//     and the deployment's image registry, which carry no deployment reference
//     of their own and are matched by the {name}-- prefix; and
//  5. the Agent Auth connections the deployment's channels set up, e.g. a
//     GitHub channel's App; what only the user can remove is linked instead.
//
// Managed crons live on the deployment's Agent Server, and they do go away
// with it, but not promptly. Host teardown of the running container is delayed
// by an hour after the deployment is marked deleted, and the Agent Server
// keeps serving for that whole window, so a deleted agent would go on firing
// its schedules and billing model calls long after this command reports
// success. Delete therefore sweeps the crons itself while the deployment is
// still reachable, before dropping the deployment.
//
// Every step is idempotent (a resource that is already gone counts as done),
// so a partially torn-down deployment can be cleaned up by running the command
// again.
//
// Where the Rust CLI closes a failed session by printing the error in its
// footer, this command closes the session and returns the error, so langsmith
// reports it and sets the exit code as it does for every command.

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"
)

// sandboxDocsURL is the docs page explaining managed sandbox lifetime and
// retention.
const sandboxDocsURL = "https://docs.langchain.com/langsmith/sandboxes"

// DeleteOptions are the user-facing options of `mda delete`.
type DeleteOptions struct {
	// Path is the Deep Agent project.
	Path string
	// Target picks the Agent Server to delete.
	Target HubTargetOptions
	// Yes skips the confirmation prompt.
	Yes bool

	// Terminal asks for confirmation and receives the report.
	Terminal *Terminal
}

// recipeSnapshot is a bake snapshot to delete.
type recipeSnapshot struct{ id, name string }

// deletePlan is what a delete is about to remove, resolved before anything is
// destroyed so the user can be shown (and confirm) the full list up front.
type deletePlan struct {
	// deploymentID is the host deployment id, "" when no deployment with this
	// name exists any more.
	deploymentID string
	// deploymentURL is the deployment's Agent Server URL, used to clear its
	// crons before the deployment is dropped. "" when the payload carries no
	// runtime URL, which is the case for a deployment that never finished
	// building.
	deploymentURL string
	// isSandbox is true when the deployment runs on the sandbox-deployments
	// controller (poorwill), whose schedules live at /schedules.
	isSandbox bool
	// repos are Context Hub repo handles: the deploy repo plus its memory
	// children.
	repos []string
	// sandboxes are managed sandbox names carrying this deployment's prefix.
	sandboxes []string
	// recipeSnapshots are recipe snapshots ({deployment}--setup-*) and leftover
	// temporary bake bases ({deployment}--dockerbase-* / --sourcebase-*).
	recipeSnapshots []recipeSnapshot
	// registry is the deployment-owned private image registry, "" when absent.
	registry string
	// sandboxLookupError is set when sandboxes could not be enumerated, so
	// teardown can say the deployment is gone without claiming its sandboxes
	// were reclaimed.
	sandboxLookupError string
	// recipeLookupError is set when recipe snapshots could not be enumerated.
	recipeLookupError string
	// registryLookupError is set when the registry could not be queried.
	registryLookupError string
	// channelConnections are the Agent Auth connections the deployment's
	// channels set up.
	channelConnections *ChannelTeardown
	// channelLookupError is set when Agent Auth could not be asked for them.
	channelLookupError string
}

func (p *deletePlan) isEmpty() bool {
	return p.deploymentID == "" && len(p.repos) == 0 && len(p.sandboxes) == 0 &&
		len(p.recipeSnapshots) == 0 && p.registry == "" && p.channelConnections == nil
}

func (p *deletePlan) lookupFailed() bool {
	return p.sandboxLookupError != "" || p.recipeLookupError != "" ||
		p.registryLookupError != "" || p.channelLookupError != ""
}

func (p *deletePlan) warnLookupErrors(out io.Writer) {
	if p.sandboxLookupError != "" {
		// Sandboxes may still be running, since they could not be enumerated.
		showNote(out, "Sandboxes were not deleted",
			"Listing managed sandboxes failed, so none were removed. LangSmith still "+
				"stops an idle sandbox and deletes it after its retention window; you can "+
				"also remove them by hand.\n"+sandboxDocsURL)
	}
	if p.recipeLookupError != "" {
		showNote(out, "Recipe snapshots were not deleted",
			"Listing sandbox recipe snapshots failed, so none were removed. You can "+
				"remove leftover recipe snapshots by hand in LangSmith.\n"+sandboxDocsURL)
	}
	if p.registryLookupError != "" {
		showNote(out, "Sandbox registry was not deleted",
			"Looking up the Agent Server-owned private image registry failed, so it was "+
				"not removed. You can remove it by hand in LangSmith.\n"+sandboxDocsURL)
	}
	if p.channelLookupError != "" {
		showNote(out, "Channel connections were not deleted",
			"Looking up the Agent Server's channel connections in Agent Auth failed, so they "+
				"were not removed. You can remove them with `mda connections delete`.")
	}
}

// RunDelete runs the delete command end to end.
//
// Pre-flight validation happens before the session starts so those failures
// print plainly; once the intro is on screen the session is always closed.
func RunDelete(ctx context.Context, opts DeleteOptions) error {
	if err := EnsureProjectDir(opts.Path); err != nil {
		return err
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return err
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return err
	}
	out := opts.Terminal.Stderr
	showWordmarkIntro(out)
	logInfo(out, "Project: "+project.Root)

	err = runDeleteSession(ctx, opts, project)
	switch {
	case err == nil:
	case IsCancellation(err):
		outroCancel(out, "Cancelled")
	default:
		// As in the Rust CLI, once the intro is on screen a failure is the
		// session's closing line rather than a separate message.
		outroCancel(out, err.Error())
		return reportedError{err}
	}
	return err
}

// runDeleteSession is the part of the delete framed by the intro and outro.
func runDeleteSession(ctx context.Context, opts DeleteOptions, project *Project) error {
	out := opts.Terminal.Stderr
	target, err := opts.Target.Resolve(ctx, opts.Path, project)
	if err != nil {
		return err
	}
	name := target.Name
	env := Env{
		File:    ParseEnvFile(ProjectEnvPath(opts.Path, opts.Target.EnvFile)),
		Process: opts.Target.Process,
		Warn:    io.Discard,
	}
	client, err := target.Context.Client()
	if err != nil {
		return err
	}
	hub, err := target.Context.ContextHubClient()
	if err != nil {
		return err
	}

	plan, err := resolveDeletePlan(ctx, out, client, hub, name, target.Agent)
	if err != nil {
		return err
	}
	if plan.deploymentID != "" {
		resolveChannelConnections(ctx, out, plan, client, env)
	}
	if plan.isEmpty() {
		// Everything else is gone, but an unreadable sandbox list means
		// teardown cannot be called complete: sandboxes may still be running.
		plan.warnLookupErrors(out)
		if plan.lookupFailed() {
			outro(out, fmt.Sprintf("Nothing else to delete for '%s'.", name))
		} else {
			outro(out, fmt.Sprintf("Nothing to delete for '%s'.", name))
		}
		return nil
	}

	// An agent environment owns its tracing project, and the host cannot
	// deploy into the environment again once that project is gone.
	deleteTracingProject := target.Agent == nil
	reportDeletePlan(out, plan, deleteTracingProject)
	confirmed, err := confirmDeleteAgent(opts.Terminal, name, opts.Yes)
	if err != nil {
		return err
	}
	if !confirmed {
		outroCancel(out, "Cancelled — nothing was deleted.")
		return nil
	}

	// Sandboxes first: they are the only resource that keeps costing while it
	// runs, and they are reachable independently of the deployment.
	if err := deleteSandboxes(ctx, out, client, plan.sandboxes); err != nil {
		return err
	}
	if err := deleteRecipeSnapshots(ctx, out, client, plan.recipeSnapshots); err != nil {
		return err
	}
	if plan.registry != "" {
		if err := client.DeleteRegistry(ctx, plan.registry); err != nil {
			logStepFailed(out, fmt.Sprintf("Could not delete sandbox registry '%s'", plan.registry))
			return err
		}
		logStep(out, fmt.Sprintf("Deleted sandbox registry '%s'", plan.registry))
	}
	// Crons must go before the deployment: the sweep talks to the Agent
	// Server, which stays reachable after the deployment is marked deleted but
	// is no longer discoverable, so there would be no way back to it
	// afterwards.
	if plan.deploymentURL != "" {
		deleteCrons(ctx, out, client, plan.deploymentURL, plan.isSandbox)
	}
	// The connections are found through the deployment ID, so they go first: a
	// failure here leaves the deployment for a second run to find them by.
	if plan.channelConnections != nil {
		deleted, err := tearDownChannels(ctx, client, env, plan.channelConnections)
		if err != nil {
			logStepFailed(out, "Could not delete the channel connections")
			return err
		}
		logStep(out, fmt.Sprintf("Deleted %d channel connection(s)", deleted))
	}
	if plan.deploymentID != "" {
		if err := deleteDeployment(ctx, out, client, plan.deploymentID, name, deleteTracingProject); err != nil {
			return err
		}
	}
	if err := deleteContextHubRepos(ctx, out, hub, plan.repos); err != nil {
		return err
	}

	plan.warnLookupErrors(out)
	if plan.channelConnections != nil {
		for _, note := range plan.channelConnections.notes {
			showNote(out, note.title, note.message)
		}
	}
	outro(out, fmt.Sprintf("Deleted '%s'.", name))
	return nil
}

// resolveChannelConnections finds the Agent Auth connections the deployment's
// channels set up. Best-effort, like sandboxes: an unreachable Agent Auth must
// not block tearing down the deployment.
func resolveChannelConnections(ctx context.Context, out io.Writer, plan *deletePlan, client *Client, env Env) {
	teardown, err := findChannelTeardown(ctx, client, env, plan.deploymentID)
	switch {
	case err != nil:
		logStep(out, "Could not look up channel connections")
		plan.channelLookupError = err.Error()
	case teardown != nil:
		logStep(out, fmt.Sprintf("Found %d channel connection(s)", len(teardown.apps)+len(teardown.connections)))
		plan.channelConnections = teardown
	}
}

// resolveDeletePlan discovers which of the deployment's resources still exist.
func resolveDeletePlan(ctx context.Context, out io.Writer, client *Client, hub *ContextHubClient, name string, agent *DeploymentAgent) (*deletePlan, error) {
	plan := &deletePlan{}
	deployment, found, err := FindTargetDeployment(ctx, client, name, agent)
	if err != nil {
		logStepFailed(out, "Could not reach LangSmith")
		return nil, err
	}
	if found {
		plan.deploymentID, _ = deployment["id"].(string)
		plan.isSandbox = isPoorwillDeployment(deployment)
		// List responses are trimmed, so a live deployment can appear with an
		// id but no runtime URL. Missing the URL would silently skip the cron
		// sweep and leave the schedules firing for the whole teardown window,
		// which is the case this command exists to prevent, so liveDeployment
		// asks for the full deployment. No URL means there is nothing to
		// sweep, or that the lookup failed, which deleteCrons already treats
		// as best-effort.
		if _, url, ok, err := liveDeployment(ctx, client, deployment); err == nil && ok {
			plan.deploymentURL = url
		}
	}
	if plan.deploymentID != "" {
		logStep(out, "Found Agent Server "+plan.deploymentID)
	} else {
		logStep(out, fmt.Sprintf("No Agent Server named '%s'", name))
	}

	handles, err := hub.ListAgentRepoHandles(ctx)
	if err != nil {
		logStepFailed(out, "Could not list Context Hub repos")
		return nil, err
	}
	plan.repos = deploymentRepos(handles, name)
	if len(plan.repos) == 0 {
		logStep(out, "No Context Hub repos to remove")
	} else {
		logStep(out, fmt.Sprintf("Found %d Context Hub repo(s)", len(plan.repos)))
	}

	// Sandbox enumeration is best-effort: the deployment and its context are
	// the resources that block a redeploy, so a workspace where the sandbox
	// API is unavailable should still be able to tear those down.
	sandboxes, err := listDeploymentSandboxes(ctx, client, name)
	switch {
	case err != nil:
		logStep(out, "Could not list managed sandboxes")
		plan.sandboxLookupError = err.Error()
	case len(sandboxes) == 0:
		logStep(out, "No managed sandboxes to remove")
	default:
		logStep(out, fmt.Sprintf("Found %d managed sandbox(es)", len(sandboxes)))
		plan.sandboxes = sandboxes
	}

	snapshots, err := client.ListSnapshotsWithPrefix(ctx, bakeSnapshotListPrefix(name))
	if err != nil {
		logStep(out, "Could not list recipe snapshots")
		plan.recipeLookupError = err.Error()
	} else {
		for _, snapshot := range snapshots {
			if isDeploymentBakeSnapshot(snapshot.Name, name) {
				plan.recipeSnapshots = append(plan.recipeSnapshots, recipeSnapshot{snapshot.ID, snapshot.Name})
			}
		}
		if len(plan.recipeSnapshots) == 0 {
			logStep(out, "No recipe snapshots to remove")
		} else {
			logStep(out, fmt.Sprintf("Found %d recipe snapshot(s)", len(plan.recipeSnapshots)))
		}
	}

	registryName := sandboxRegistryName(name)
	exists, err := client.FindRegistryByName(ctx, registryName)
	switch {
	case err != nil:
		logStep(out, "Could not look up sandbox registry")
		plan.registryLookupError = err.Error()
	case exists:
		logStep(out, fmt.Sprintf("Found sandbox registry '%s'", registryName))
		plan.registry = registryName
	default:
		logStep(out, "No sandbox registry to remove")
	}
	return plan, nil
}

// listDeploymentSandboxes is the names of the sandboxes the deployment's
// runtime created, sorted and without duplicates.
func listDeploymentSandboxes(ctx context.Context, client *Client, name string) ([]string, error) {
	var owned []string
	for _, prefix := range sandboxNamePrefixes(name) {
		listed, err := client.ListSandboxesWithPrefix(ctx, prefix)
		if err != nil {
			return nil, err
		}
		for _, sandbox := range listed {
			if isDeploymentSandbox(sandbox.Name, name) {
				owned = append(owned, sandbox.Name)
			}
		}
	}
	slices.Sort(owned)
	return slices.Compact(owned), nil
}

// deploymentRepos selects the Context Hub repos owned by the deployment name,
// ordered so children are deleted before their parent.
//
// Deleting the deepest handles first means a failure on the parent repo still
// leaves no orphaned user / legacy-org memory repos behind (those are only
// discoverable through the deploy-name prefix).
func deploymentRepos(handles []string, name string) []string {
	var repos []string
	for _, handle := range handles {
		if handle == name || isMemoryChildRepo(handle, name) {
			repos = append(repos, handle)
		}
	}
	slices.SortFunc(repos, func(a, b string) int {
		return cmp.Or(cmp.Compare(len(b), len(a)), cmp.Compare(a, b))
	})
	return repos
}

// reportDeletePlan lists the resources about to be destroyed, so the
// confirmation is informed.
func reportDeletePlan(out io.Writer, plan *deletePlan, deleteTracingProject bool) {
	if plan.deploymentID != "" {
		logWarning(out, "Will delete the LangSmith Agent Server"+tracingProjectSuffix(deleteTracingProject))
	}
	for _, repo := range plan.repos {
		logWarning(out, fmt.Sprintf("Will delete Context Hub repo '%s'", repo))
	}
	switch {
	case plan.sandboxLookupError != "":
		logWarning(out, "Could not list managed sandboxes, so none will be deleted: "+plan.sandboxLookupError)
	case len(plan.sandboxes) > 0:
		logWarning(out, fmt.Sprintf("Will delete %d managed sandbox(es)", len(plan.sandboxes)))
	}
	switch {
	case plan.recipeLookupError != "":
		logWarning(out, "Could not list recipe snapshots, so none will be deleted: "+plan.recipeLookupError)
	case len(plan.recipeSnapshots) > 0:
		logWarning(out, fmt.Sprintf("Will delete %d recipe snapshot(s)", len(plan.recipeSnapshots)))
	}
	switch {
	case plan.registryLookupError != "":
		logWarning(out, "Could not look up the sandbox registry, so it will not be deleted: "+plan.registryLookupError)
	case plan.registry != "":
		logWarning(out, fmt.Sprintf("Will delete sandbox registry '%s'", plan.registry))
	}
	switch {
	case plan.channelLookupError != "":
		logWarning(out, "Could not look up channel connections, so none will be deleted: "+plan.channelLookupError)
	case plan.channelConnections != nil:
		for _, app := range plan.channelConnections.apps {
			logWarning(out, fmt.Sprintf("Will delete the Agent Auth app behind connection '%s'", app.slug))
		}
		for _, connection := range plan.channelConnections.connections {
			logWarning(out, fmt.Sprintf("Will delete Agent Auth connection '%s'", connection.slug))
		}
	}
}

// confirmDeleteAgent asks for confirmation, unless --yes was passed.
//
// Without a terminal there is nobody to ask, so the explicit flag is required
// rather than destroying resources on an unattended run.
func confirmDeleteAgent(term *Terminal, name string, yes bool) (bool, error) {
	if yes {
		return true, nil
	}
	if !term.StdinIsTerminal {
		return false, userInput("Refusing to delete '%s' without confirmation. Re-run with --yes.", name)
	}
	return term.confirm(fmt.Sprintf("Delete '%s'? Agent memory, thread history, and recipe snapshots cannot be recovered.", name))
}

// deleteCrons clears the deployment's schedules so it stops firing the moment
// delete runs, rather than an hour later when host teardown removes the
// container.
//
// Best-effort: an Agent Server that is already unreachable means the crons
// cannot fire either, and a deployment that failed to build may never have had
// any. Neither should block tearing down the resources that do exist.
func deleteCrons(ctx context.Context, out io.Writer, client *Client, deploymentURL string, sandbox bool) {
	var (
		deleted int
		err     error
	)
	if sandbox {
		deleted, err = deleteManagedPoorwillSchedules(ctx, client, deploymentURL)
	} else {
		deleted, err = deleteManagedCrons(ctx, client, deploymentURL)
	}
	switch {
	case err != nil:
		logStep(out, "Could not delete schedules; they stop when the Agent Server is torn down")
	case deleted > 0:
		logStep(out, fmt.Sprintf("Deleted %d schedule(s)", deleted))
	}
}

// deleteDeployment drops the tracing project with a name-mode deployment: it
// is a separate resource that would otherwise linger and block the next deploy
// of this name.
func deleteDeployment(ctx context.Context, out io.Writer, client *Client, deploymentID, name string, deleteTracingProject bool) error {
	existed, err := client.DeleteDeployment(ctx, deploymentID, deleteTracingProject)
	if err != nil {
		logStepFailed(out, "Could not delete the Agent Server")
		return err
	}
	if existed {
		logStep(out, fmt.Sprintf("Deleted Agent Server '%s'%s", name, tracingProjectSuffix(deleteTracingProject)))
	} else {
		logStep(out, fmt.Sprintf("Agent Server '%s' was already gone", name))
	}
	return nil
}

func tracingProjectSuffix(deleteTracingProject bool) string {
	if deleteTracingProject {
		return " and its tracing project"
	}
	return ""
}

func deleteSandboxes(ctx context.Context, out io.Writer, client *Client, sandboxes []string) error {
	if len(sandboxes) == 0 {
		return nil
	}
	outcome, err := client.BatchDeleteSandboxes(ctx, sandboxes)
	if err != nil {
		logStepFailed(out, "Could not delete managed sandboxes")
		return err
	}
	logStep(out, fmt.Sprintf("Deleted %d managed sandbox(es)", len(outcome.Deleted)))
	for _, skipped := range outcome.Skipped {
		// A sandbox that disappeared between listing and deleting is normal
		// (idle TTL races teardown); report rather than fail.
		if skipped.Reason != "" {
			logInfo(out, fmt.Sprintf("Skipped sandbox '%s': %s", skipped.Name, skipped.Reason))
		} else {
			logInfo(out, fmt.Sprintf("Skipped sandbox '%s'", skipped.Name))
		}
	}
	return nil
}

func deleteRecipeSnapshots(ctx context.Context, out io.Writer, client *Client, snapshots []recipeSnapshot) error {
	if len(snapshots) == 0 {
		return nil
	}
	deleted := 0
	var inUse []string
	for _, snapshot := range snapshots {
		result, err := client.DeleteSnapshot(ctx, snapshot.id)
		if err != nil {
			logStepFailed(out, fmt.Sprintf("Could not delete recipe snapshot '%s'", snapshot.name))
			return err
		}
		if result == SnapshotInUse {
			inUse = append(inUse, snapshot.name)
		} else {
			deleted++
		}
	}
	logStep(out, fmt.Sprintf("Deleted %d recipe snapshot(s)", deleted))
	for _, name := range inUse {
		logInfo(out, fmt.Sprintf("Skipped recipe snapshot '%s': still in use by one or more sandboxes", name))
	}
	return nil
}

func deleteContextHubRepos(ctx context.Context, out io.Writer, hub *ContextHubClient, repos []string) error {
	if len(repos) == 0 {
		return nil
	}
	deleted := 0
	for _, repo := range repos {
		existed, err := hub.DeleteRepo(ctx, repo)
		if err != nil {
			logStepFailed(out, fmt.Sprintf("Could not delete Context Hub repo '%s'", repo))
			return err
		}
		if existed {
			deleted++
		}
	}
	logStep(out, fmt.Sprintf("Deleted %d Context Hub repo(s)", deleted))
	return nil
}
