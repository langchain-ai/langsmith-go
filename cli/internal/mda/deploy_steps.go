package mda

// Port of the pipeline steps in crates/mda/src/deploy/mod.rs: the helpers the
// deploy session calls between resolving its target and reporting the result.
// Each step reports its own progress to the session's stderr; a step the Rust
// CLI wraps in a spinner leaves one line when it ends, on a terminal only.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// pollInterval is the delay between revision status polls.
var pollInterval = 3 * time.Second

// pollMaxFailures is how many consecutive failed revision polls end the wait.
const pollMaxFailures = 5

// reportAgentIdentity prints the identifier of the agent environment that
// runs the deployment, when there is one.
func reportAgentIdentity(ctx context.Context, out io.Writer, client *Client, deploymentID string) {
	identity, ok, err := client.DeploymentAgentIdentity(ctx, deploymentID)
	switch {
	case err != nil:
		logWarning(out, fmt.Sprintf("Could not read the agent identity: %s", err))
	case ok:
		logInfo(out, "Agent identity: "+identity)
	}
}

// ensureChannelsAllowNoWait refuses `mda deploy --no-wait` while channels wait
// for the new revision: a first deploy's, and those not set up on the
// deployment yet. Channels already set up are set up before the upload, so
// they need not wait.
func ensureChannelsAllowNoWait(waiting []ChannelKind, wait bool) error {
	if wait || len(waiting) == 0 {
		return nil
	}
	labels := make([]string, len(waiting))
	for index, kind := range waiting {
		labels[index] = kind.Label()
	}
	last := labels[len(labels)-1]
	channels := fmt.Sprintf("a %s channel", last)
	if rest := labels[:len(labels)-1]; len(rest) > 0 {
		channels = fmt.Sprintf("%s and %s channels", strings.Join(rest, ", "), last)
	}
	return fmt.Errorf("An agent with %s not set up yet cannot be deployed with --no-wait: a channel is set up once the new revision is live, the first that can receive its events. Run `mda deploy` without --no-wait this time; once the channels are set up, later deploys can use --no-wait.", channels)
}

// requireTriggerRegistrationURL passes agentServerURL through, "" meaning the
// deploy had no revision to track. That is an error only when a channel still
// needs the live URL to finish its setup.
func requireTriggerRegistrationURL(agentServerURL string, hasTriggerChannel bool) (string, error) {
	if hasTriggerChannel && agentServerURL == "" {
		return "", errors.New("Deployment started, but channel setup could not complete because no revision was available to track; retry `mda deploy` once the Agent Server is live.")
	}
	return agentServerURL, nil
}

// firstDeployCollisions are the same-name resources a first deploy would
// overwrite.
type firstDeployCollisions struct {
	contextHubRepo      bool
	langsmithDeployment bool
}

// newFirstDeployCollisions reads the collisions off the existing deployment
// (nil when there is none) and the same-name Context Hub repo.
func newFirstDeployCollisions(existingDeployment map[string]any, contextHubRepoIsForeign bool) firstDeployCollisions {
	// A redeploy only ever overwrites resources this deployment already owns,
	// so there is nothing to confirm.
	if existingDeployment != nil && deploymentIsManagedDeepAgent(existingDeployment) {
		return firstDeployCollisions{}
	}
	return firstDeployCollisions{
		contextHubRepo:      contextHubRepoIsForeign,
		langsmithDeployment: existingDeployment != nil,
	}
}

// collisionDecision is what to do about same-name resources a first deploy
// would overwrite.
type collisionDecision int

const (
	collisionProceed collisionDecision = iota
	collisionPrompt
)

// decideCollision answers the overwrite question: --yes answers it up front;
// without it only a terminal can, so an unattended run fails with the flag
// that would have answered it.
func decideCollision(name string, collisions firstDeployCollisions, yes, isInteractive bool) (collisionDecision, error) {
	if collisions == (firstDeployCollisions{}) || yes {
		return collisionProceed, nil
	}
	if isInteractive {
		return collisionPrompt, nil
	}
	return collisionProceed, fmt.Errorf("Resources for Agent Server '%s' already exist and require confirmation before they can be overwritten. Re-run with --yes to overwrite them, or pass --name to deploy under a different name.", name)
}

// withManagedMarker prefers a deployment object that actually carries the
// Managed Deep Agent marker.
//
// List responses are trimmed, so a marker missing from the listing means
// "unknown", not "not ours", and reading unknown as not-ours would make every
// redeploy look like a collision. The full object is re-read once before the
// caller concludes anything. A failed or still-unmarked re-read keeps the
// listed object, which errs toward asking rather than silently overwriting.
func withManagedMarker(ctx context.Context, client *Client, deployment map[string]any) map[string]any {
	if _, present := DeploymentManagedDeepAgentMarker(deployment); present {
		return deployment
	}
	id, ok := deployment["id"].(string)
	if !ok {
		return deployment
	}
	full, err := client.GetDeployment(ctx, id)
	if err != nil {
		return deployment
	}
	if _, present := DeploymentManagedDeepAgentMarker(full); !present {
		return deployment
	}
	object, _ := full.(map[string]any)
	return object
}

// deployGate is whether the deploy goes ahead past the first-deploy gate.
type deployGate struct {
	// Cancelled is set when the developer declined to overwrite same-name
	// resources.
	Cancelled bool
	// Existing is the deployment to update, nil to create one. The gate's
	// lookup is the deploy's only one: later steps reuse it.
	Existing map[string]any
}

// confirmFirstDeployCollisions looks up the deployment this deploy targets and
// the same-name Context Hub repo, and asks before a first Managed Deep Agent
// deploy overwrites either.
func confirmFirstDeployCollisions(ctx context.Context, term *Terminal, client *Client, contextClient *ContextHubClient, name string, agent *DeploymentAgent, source imageSource, yes bool) (deployGate, error) {
	out := term.Stderr
	existing, found, err := FindTargetDeployment(ctx, client, name, agent)
	if _, err := spinnerStep(out, "Could not check existing resources", existing, err); err != nil {
		return deployGate{}, err
	}
	if found {
		existing = withManagedMarker(ctx, client, existing)
	} else {
		existing = nil
	}
	// Source types are immutable. An incompatible image deploy is rejected
	// before Context Hub is inspected or synced, so a deploy that cannot
	// succeed leaves every remote resource unchanged.
	if existing != nil {
		if err := ensureRequestedDeploymentSource(name, existing, source); err != nil {
			logStepFailed(out, "Existing Agent Server uses a different source type")
			return deployGate{}, err
		}
	}
	// The redeploy path skips the Context Hub lookup; newFirstDeployCollisions
	// re-checks the same marker as the invariant.
	if existing != nil && deploymentIsManagedDeepAgent(existing) {
		logStep(out, "Existing Agent Server for this Managed Deep Agent found")
		return deployGate{Existing: existing}, nil
	}
	// A repo `mda deploy` created is not a collision even on a first deploy:
	// most often it is the leftover of an earlier deploy that failed after the
	// Context Hub sync but before the deployment was created, and blocking
	// that retry would wedge the very workflow this gate exists to protect.
	ownership, err := contextClient.RepoOwnership(ctx, name)
	if _, err := spinnerStep(out, "Could not check existing resources", ownership, err); err != nil {
		return deployGate{}, err
	}
	logStep(out, "Checked for existing resources")

	collisions := newFirstDeployCollisions(existing, ownership == RepoForeign)
	if collisions == (firstDeployCollisions{}) {
		return deployGate{Existing: existing}, nil
	}
	if collisions.contextHubRepo {
		logWarning(out, fmt.Sprintf("Context Hub repo '%s' already exists and was not created by `mda deploy`. Deploying overwrites its instructions and deletes everything under skills/ that this project does not define (memories are preserved).", name))
	}
	if collisions.langsmithDeployment {
		deploymentName, ok := existing["name"].(string)
		if !ok {
			deploymentName = name
		}
		logWarning(out, fmt.Sprintf("First Managed Deep Agent deploy will overwrite the source and configuration of existing LangSmith Agent Server '%s'.", deploymentName))
	}
	decision, err := decideCollision(name, collisions, yes, term.StdinIsTerminal)
	if err != nil {
		return deployGate{}, err
	}
	if decision == collisionProceed {
		return deployGate{Existing: existing}, nil
	}
	overwrite, err := term.confirmWithDefault(fmt.Sprintf("Overwrite existing resources for '%s' and continue?", name), false)
	if err != nil {
		return deployGate{}, err
	}
	if !overwrite {
		return deployGate{Cancelled: true}, nil
	}
	return deployGate{Existing: existing}, nil
}

// compileForDeployStep compiles the project into outDir for deployment and
// reports the result, then the compile's advisories.
func compileForDeployStep(ctx context.Context, out io.Writer, project *Project, outDir string, deployContext DeployContext, installation *Installation) (*CompileSummary, error) {
	summary, err := compileForDeployWith(ctx, out, project, outDir, deployContext, installation)
	if _, err := spinnerStep(out, "Could not compile the project", summary, err); err != nil {
		return nil, err
	}
	logStep(out, fmt.Sprintf("Compiled %d file(s) into .mda/build", len(summary.Copied)))
	for _, warning := range summary.Warnings {
		logWarning(out, warning)
	}
	return summary, nil
}

func compileForDeployWith(ctx context.Context, out io.Writer, project *Project, outDir string, deployContext DeployContext, installation *Installation) (*CompileSummary, error) {
	runtime, err := ResolveRuntime(installation, project)
	if err != nil {
		return nil, err
	}
	return CompileForDeploy(ctx, project, outDir, deployContext, runtime, CompileOptions{Stderr: out})
}

// emittedRequirements are the requirements emitted from the compiled connector
// and channel modules.
type emittedRequirements struct {
	Connectors     ConnectorRequirements
	McpConnections []McpConnectionEntry
	Channels       ChannelRequirements
}

// emitRequirementsStep emits connector, MCP, and channel requirements and
// reports progress.
//
// Each emit imports the compiled modules in a Node or Python subprocess, after
// installing the emit deps when they are missing, so this step takes a
// noticeable moment. Without connectors or channels the emits only clear stale
// manifests, so nothing is reported.
func emitRequirementsStep(ctx context.Context, out io.Writer, project *Project, outDir string, summary *CompileSummary) (emittedRequirements, error) {
	emit := func() (emittedRequirements, error) {
		connectors, err := EmitConnectorRequirementsForEntries(ctx, project, outDir, summary.Connectors)
		if err != nil {
			return emittedRequirements{}, err
		}
		mcpConnections, err := EmitMcpConnectionEntriesForEntries(ctx, project, outDir, summary.Connectors)
		if err != nil {
			return emittedRequirements{}, err
		}
		channels, err := EmitChannelRequirementsForEntries(ctx, project, outDir, summary.Channels)
		if err != nil {
			return emittedRequirements{}, err
		}
		return emittedRequirements{Connectors: connectors, McpConnections: mcpConnections, Channels: channels}, nil
	}
	var modules []string
	if len(summary.Connectors) > 0 {
		modules = append(modules, fmt.Sprintf("%d connector(s)", len(summary.Connectors)))
	}
	if len(summary.Channels) > 0 {
		modules = append(modules, fmt.Sprintf("%d channel(s)", len(summary.Channels)))
	}
	if len(modules) == 0 {
		return emit()
	}
	emitted, err := emit()
	if _, err := spinnerStep(out, "Could not resolve connector and channel requirements", emitted, err); err != nil {
		return emittedRequirements{}, err
	}
	logStep(out, "Resolved requirements for "+strings.Join(modules, " and "))
	return emitted, nil
}

// sandboxServerFunction is the sandbox function that serves a sandbox
// deployment's own routes (channel webhooks, connector routes), which
// LangSmith deploys beside its threads from the image's server label, in the
// deployment's workspace.
func sandboxServerFunction(deploymentID string) string {
	return "server-" + deploymentID
}

// routesURL is where the deployment serves its own routes: an Agent Server
// beside its API, a sandbox deployment from its server function. ok is false
// when a sandbox deployment has no server serving.
func routesURL(ctx context.Context, client *Client, deploymentType DeploymentType, deploymentID, agentServerURL string) (url string, ok bool, err error) {
	if deploymentType != DeploymentTypeSandbox {
		return agentServerURL, true, nil
	}
	url, ok, err = client.SandboxFunctionURL(ctx, sandboxServerFunction(deploymentID))
	if err != nil {
		return "", false, fmt.Errorf("failed to look up the deployment's server: %w", err)
	}
	return url, ok, nil
}

// checkRuntimeMatches refuses to deploy into an existing deployment of another
// runtime: a deployment's type and sandbox controller are set when it is
// created, and only the sandbox deployments controller runs a thread program's
// image, which an Agent Server, or a sandbox deployment served by core-api,
// can't. existing is nil when there is no deployment yet.
func checkRuntimeMatches(existing map[string]any, deploymentType DeploymentType) error {
	sourceConfig, ok := existing["source_config"].(map[string]any)
	if !ok {
		return nil
	}
	existingType, ok := sourceConfig["deployment_type"].(string)
	if !ok {
		return nil
	}
	controller, hasController := sourceConfig["sandbox_controller"].(string)
	isSandbox := existingType == DeploymentTypeSandbox.WireValue()
	runsThreadPrograms := isSandbox && hasController && controller == threadProgramController
	wantsThreadProgram := deploymentType == DeploymentTypeSandbox
	if runsThreadPrograms == wantsThreadProgram {
		return nil
	}
	has := "an Agent Server"
	switch {
	case isSandbox && hasController:
		has = "a sandbox deployment served by " + controller
	case isSandbox:
		has = "a sandbox deployment"
	}
	wants := "an Agent Server"
	if wantsThreadProgram {
		wants = "a sandbox deployment on the sandbox-deployments controller"
	}
	return fmt.Errorf("the existing deployment is %s, but [tool.mda] runtime asks for %s; a deployment's runtime can't change, so deploy under another name or delete it first", has, wants)
}

// resolveOrCreateDeployment is the ID of existing, the deployment named name
// as the collision check found it, or of a new one created when existing is
// nil.
func resolveOrCreateDeployment(ctx context.Context, out io.Writer, client *Client, name string, existing map[string]any, deploymentType DeploymentType, secrets []Secret) (string, error) {
	if id, ok := existing["id"].(string); ok {
		logStepText(out, "Found existing Agent Server "+id)
		return id, nil
	}
	logStepText(out, "No existing Agent Server — creating a new one")
	created, err := client.CreateDeployment(ctx, name, deploymentType, secrets)
	if err == nil {
		id, err := requireStr(created, "id", "create deployment")
		if _, err := spinnerStep(out, "Could not create the Agent Server", id, err); err != nil {
			return "", err
		}
		logStep(out, "Created Agent Server "+id)
		return id, nil
	}
	if !isRequestTimeout(err) {
		logStepFailed(out, "Could not create the Agent Server")
		return "", err
	}
	// The host backend may still finish provisioning even when the client
	// times out waiting for the response.
	logStep(out, "Create request timed out — checking whether the Agent Server exists")
	listed, listErr := client.ListDeployments(ctx, name)
	if _, listErr := spinnerStep(out, "Could not reach LangSmith", listed, listErr); listErr != nil {
		return "", listErr
	}
	if id, ok := FindDeploymentIDByName(listed, name); ok {
		logStep(out, fmt.Sprintf("Found Agent Server %s (created despite timeout)", id))
		return id, nil
	}
	logStepFailed(out, "Could not create the Agent Server")
	return "", err
}

// resolveOrCreateAgentDeployment is the ID of existing, the agent's deployment
// as the collision check found it, or of a new one created when existing is
// nil.
func resolveOrCreateAgentDeployment(ctx context.Context, out io.Writer, client *Client, agent DeploymentAgent, existing map[string]any, deploymentType DeploymentType, secrets []Secret) (string, error) {
	var deployment any = existing
	if existing == nil {
		created, err := client.CreateAgentDeployment(ctx, agent, deploymentType, secrets)
		if err != nil {
			return "", err
		}
		deployment = created
	}
	name, err := requireStr(deployment, "name", "agent deployment")
	if err != nil {
		return "", err
	}
	logInfo(out, "Agent Server: "+name)
	return requireStr(deployment, "id", "agent deployment")
}

// resolveOrCreateExternalDeployment is resolveOrCreateDeployment for an
// external image. created is the new deployment, whose creation already set
// the image; it is nil when existing was reused.
func resolveOrCreateExternalDeployment(ctx context.Context, out io.Writer, client *Client, name string, agent *DeploymentAgent, existing map[string]any, imageURI string, secrets []Secret) (id string, created any, err error) {
	if existing != nil {
		id, err := requireStr(existing, "id", "existing deployment")
		if err != nil {
			return "", nil, err
		}
		if err := ensureExternalDeploymentSource(name, existing); err != nil {
			return "", nil, err
		}
		logStepText(out, "Found Agent Server "+id)
		return id, nil, nil
	}

	logStepText(out, "No existing Agent Server — creating a new one")
	if agent != nil {
		created, err = client.CreateExternalAgentDeployment(ctx, *agent, imageURI, secrets)
	} else {
		created, err = client.CreateExternalDeployment(ctx, name, imageURI, secrets)
	}
	if _, err := spinnerStep(out, "Could not create the Agent Server", created, err); err != nil {
		return "", nil, err
	}
	id, err = requireStr(created, "id", "create deployment")
	if _, err := spinnerStep(out, "Could not create the Agent Server", id, err); err != nil {
		return "", nil, err
	}
	logStep(out, "Created Agent Server "+id)
	return id, created, nil
}

func ensureExternalDeploymentSource(name string, deployment map[string]any) error {
	source, ok := deployment["source"].(string)
	if ok && source == "external_docker" {
		return nil
	}
	if !ok {
		source = "unknown"
	}
	return fmt.Errorf("Agent Server '%s' uses source '%s'; Agent Server source types cannot be changed, so delete it or use a different --name", name, source)
}

// ensureRequestedDeploymentSource refuses a customer-registry image deploy
// into a deployment LangSmith builds from source.
func ensureRequestedDeploymentSource(name string, deployment map[string]any, source imageSource) error {
	if source.Push != nil {
		return ensureExternalDeploymentSource(name, deployment)
	}
	return nil
}

// archiveUploadAndTrigger archives the build in outDir, uploads it, and
// triggers the remote build of a new revision. It returns the updated
// deployment.
func archiveUploadAndTrigger(ctx context.Context, out io.Writer, client *Client, outDir, deploymentID string, secrets []Secret, sandbox bool) (any, error) {
	archive, err := createArchive(outDir)
	if _, err := spinnerStep(out, "Could not archive the build", archive, err); err != nil {
		return nil, err
	}
	logStep(out, fmt.Sprintf("Archived build (%.1f KB)", float64(len(archive.Bytes))/1024.0))

	const uploadFailed = "Could not request an upload URL"
	upload, err := client.RequestUploadURL(ctx, deploymentID)
	if _, err := spinnerStep(out, uploadFailed, upload, err); err != nil {
		return nil, err
	}
	signedURL, err := requireStr(upload, "upload_url", "upload URL")
	if _, err := spinnerStep(out, uploadFailed, signedURL, err); err != nil {
		return nil, err
	}
	objectPath, err := requireStr(upload, "object_path", "upload URL")
	if _, err := spinnerStep(out, uploadFailed, objectPath, err); err != nil {
		return nil, err
	}
	logStep(out, "Received upload URL")

	err = uploadToGCS(ctx, signedURL, archive.Bytes)
	if _, err := spinnerStep(out, "Could not upload the source", struct{}{}, err); err != nil {
		return nil, err
	}
	logStep(out, "Uploaded source")

	updated, err := client.UpdateDeploymentInternalSource(ctx, deploymentID, objectPath, archive.ConfigRel, secrets, sandbox)
	if _, err := spinnerStep(out, "Could not trigger the remote build", updated, err); err != nil {
		return nil, err
	}
	logStep(out, "Remote build triggered")
	return updated, nil
}

// uploadTimeout bounds the source upload.
const uploadTimeout = 300 * time.Second

// uploadToGCS PUTs the gzipped source archive to the signed upload URL.
//
// The URL belongs to the object store, not to LangSmith, and the signature in
// it is the whole authorization. The request therefore goes out on a plain
// HTTP client that knows nothing of the LangSmith credentials.
func uploadToGCS(ctx context.Context, signedURL string, archive []byte) error {
	client := &http.Client{
		Timeout: uploadTimeout,
		CheckRedirect: func(request *http.Request, via []*http.Request) error {
			if initial := via[0].URL; initial.Scheme != request.URL.Scheme || initial.Host != request.URL.Host {
				return errors.New("cross-origin redirect refused")
			}
			if len(via) >= 10 {
				return errors.New("stopped after 10 redirects")
			}
			return nil
		},
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPut, signedURL, bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("source upload failed: %w", err)
	}
	request.ContentLength = int64(len(archive))
	request.Header.Set("Content-Type", "application/gzip")
	request.Header.Set("X-Goog-Content-Length-Range", "0,209715200")
	if version, ok := PackageVersion(); ok {
		request.Header.Set("User-Agent", "mda-cli/"+version)
	}
	response, err := client.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return errCancelled
		}
		return fmt.Errorf("source upload failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		detail, _ := io.ReadAll(response.Body)
		status := strconv.Itoa(response.StatusCode)
		if text := http.StatusText(response.StatusCode); text != "" {
			status += " " + text
		}
		return fmt.Errorf("source upload failed with status %s: %s", status, detail)
	}
	return nil
}

// pollFailureLimitReached counts one more failed poll and reports whether the
// wait should stop.
func pollFailureLimitReached(failures *int) bool {
	*failures++
	return *failures >= pollMaxFailures
}

// deploymentIDStatusRecord is the line that records the deployment's ID for a
// non-interactive run. ok is false unless the ID is a UUID: the value comes
// from the host backend and is printed where a script reads status lines.
func deploymentIDStatusRecord(deploymentID string) (string, bool) {
	parsed, err := uuid.Parse(deploymentID)
	if err != nil {
		return "", false
	}
	return "Deployment ID: " + parsed.String(), true
}

// reportNonInteractiveDeploymentID prints the deployment's ID when stderr is
// not a terminal.
func reportNonInteractiveDeploymentID(out io.Writer, deploymentID string) {
	if isTerminal(out) {
		return
	}
	if record, ok := deploymentIDStatusRecord(deploymentID); ok {
		fmt.Fprintln(out, record)
	}
}

// pollAndReport polls the latest revision's status until it settles, the wait
// times out, or ctx is cancelled, then reports the result. It returns the
// Agent Server URL of the live deployment, or "" when there was no revision to
// track (which it has already reported, closing the session).
//
// statusURL is the deployment's dashboard page, "" when unknown.
func pollAndReport(ctx context.Context, out io.Writer, client *Client, deploymentID, name, statusURL string, waitTimeout time.Duration) (string, error) {
	revisions, err := client.ListRevisions(ctx, deploymentID, 1)
	if err != nil {
		if ctx.Err() != nil {
			return "", errCancelled
		}
		return "", fmt.Errorf("failed to list revisions: %w", err)
	}
	revisionID, ok := latestRevisionID(revisions)
	if !ok {
		// The dashboard link was handed over as soon as it was knowable.
		reportAgentIdentity(ctx, out, client, deploymentID)
		outro(out, fmt.Sprintf("Build triggered for '%s'. No revision to track yet.", name))
		return "", nil
	}

	deadline := time.Now().Add(waitTimeout)
	lastStatus := ""
	finalStatus := ""
	failures := 0
	interactive := isTerminal(out)
	for {
		if ctx.Err() != nil {
			logStepFailed(out, "Stopped waiting; the deployment continues")
			return "", errCancelled
		}
		if !time.Now().Before(deadline) {
			finalStatus = lastStatus
			break
		}
		revision, err := client.GetRevision(ctx, deploymentID, revisionID)
		if err != nil {
			if ctx.Err() != nil {
				continue
			}
			if pollFailureLimitReached(&failures) {
				logStepFailed(out, "Lost connection while polling status")
				return "", fmt.Errorf("lost connection while polling deployment status: %w", err)
			}
			if !interactive {
				fmt.Fprintf(out, "warning: could not check deployment status (%s); retrying\n", err)
			}
			wait(ctx, pollInterval)
			continue
		}
		recovered := failures > 0
		failures = 0
		fields, _ := revision.(map[string]any)
		status, ok := fields["status"].(string)
		if !ok {
			status = "UNKNOWN"
		}
		if status != lastStatus || recovered {
			lastStatus = status
			if !interactive {
				fmt.Fprintf(out, "Deployment status: %s\n", displayRevisionStatus(status))
			}
		}
		if isTerminalStatus(status) {
			finalStatus = status
			break
		}
		wait(ctx, pollInterval)
	}

	inspect := func(title string) error {
		if statusURL == "" {
			return nil
		}
		return noteLinks(out, title, []labeledLink{{URL: statusURL}})
	}
	// The cancelled-session footer of each failure below is the caller's.
	switch {
	case finalStatus == "DEPLOYED":
		logStep(out, "Deployment live")
		return fetchAgentServerURL(ctx, client, deploymentID)
	case isInterruptedStatus(finalStatus):
		logStepFailed(out, "Deployment interrupted from another interface")
		if err := inspect("Inspect the Agent Server"); err != nil {
			return "", err
		}
		return "", fmt.Errorf("deployment of '%s' was interrupted (status %s)", name, finalStatus)
	case isFailedStatus(finalStatus):
		logStepFailed(out, fmt.Sprintf("Deployment failed (%s)", finalStatus))
		if err := inspect("Inspect the failure"); err != nil {
			return "", err
		}
		return "", fmt.Errorf("deployment of '%s' failed with status %s", name, finalStatus)
	case finalStatus == "":
		// The deadline elapsed before any status was observed.
		logStepFailed(out, "Timed out waiting for the deployment")
		if err := inspect("Inspect the Agent Server"); err != nil {
			return "", err
		}
		return "", fmt.Errorf("timed out waiting for '%s' to deploy (no status reported)", name)
	default:
		// Either the deadline elapsed while still mid-deploy, or a terminal
		// status that isn't DEPLOYED (e.g. SKIPPED). Either way, fail.
		logStepFailed(out, fmt.Sprintf("Deployment did not reach DEPLOYED (%s)", finalStatus))
		if err := inspect("Inspect the Agent Server"); err != nil {
			return "", err
		}
		return "", fmt.Errorf("deployment of '%s' did not reach DEPLOYED (last status: %s)", name, finalStatus)
	}
}

// latestRevisionID is the ID of the first revision in a list-revisions
// response.
func latestRevisionID(revisions any) (string, bool) {
	fields, _ := revisions.(map[string]any)
	resources, _ := fields["resources"].([]any)
	if len(resources) == 0 {
		return "", false
	}
	revision, _ := resources[0].(map[string]any)
	id, ok := revision["id"].(string)
	return id, ok
}

// displayRevisionStatus constrains a host-returned revision status before it
// is rendered in terminal output.
func displayRevisionStatus(status string) string {
	if status == "" || len(status) > 64 {
		return "UNKNOWN"
	}
	for index := 0; index < len(status); index++ {
		ch := status[index]
		if (ch < 'A' || ch > 'Z') && (ch < '0' || ch > '9') && ch != '_' {
			return "UNKNOWN"
		}
	}
	return status
}

// fetchAgentServerURL looks up the public Agent Server base URL of a live
// deployment.
//
// This is the URL callers point an SDK or HTTP client at, and the base the CLI
// uses for Agent Server control-plane calls (cron reconciliation).
func fetchAgentServerURL(ctx context.Context, client *Client, deploymentID string) (string, error) {
	deployment, err := client.GetDeployment(ctx, deploymentID)
	if err != nil {
		return "", fmt.Errorf("failed to look up the Agent Server URL: %w", err)
	}
	object, _ := deployment.(map[string]any)
	url, ok := deploymentRuntimeURL(object)
	if !ok {
		return "", errors.New("the Agent Server is live, but the host backend response did not include an Agent Server URL")
	}
	return url, nil
}

// reportDeployTarget prints the organization and workspace a deploy is about
// to write into.
//
// Both lines are best effort: a platform API that cannot be reached, or a
// credential without organization read, prints one line or none rather than
// failing a deploy that is otherwise fine.
func reportDeployTarget(out io.Writer, target DeployTarget) {
	if target.Organization != "" {
		logInfo(out, "Organization: "+target.Organization)
	}
	if target.Workspace != nil {
		logInfo(out, "Workspace: "+target.Workspace.Label())
	}
}

// deploymentLinks are the post-deploy links: where to call the agent, and
// where to inspect it. dashboardURL and studioURL are "" when unknown.
func deploymentLinks(agentServerURL, dashboardURL, studioURL string) []labeledLink {
	links := []labeledLink{{"Agent Server", agentServerURL}}
	if dashboardURL != "" {
		links = append(links, labeledLink{"Dashboard", dashboardURL})
	}
	if studioURL != "" {
		links = append(links, labeledLink{"Chat in Studio", studioURL})
	}
	return links
}

// httpChannelLinks are the events URLs of the channels that advertise one, in
// channel-name order. Only direct HTTP channels do; whether the channel can
// also send is irrelevant.
func httpChannelLinks(agentServerURL string, requirements ChannelRequirements) []labeledLink {
	names := make([]string, 0, len(requirements))
	for name := range requirements {
		names = append(names, name)
	}
	slices.Sort(names)
	var links []labeledLink
	for _, name := range names {
		manifest, _ := requirements[name].(map[string]any)
		if !listsEventsURL(manifest) {
			continue
		}
		if path, ok := manifest["eventsPath"].(string); ok {
			links = append(links, labeledLink{name, strings.TrimRight(agentServerURL, "/") + path})
		}
	}
	return links
}

func isPoorwillDeployment(deployment map[string]any) bool {
	sourceConfig, ok := deployment["source_config"].(map[string]any)
	if !ok {
		return false
	}
	existingType, _ := sourceConfig["deployment_type"].(string)
	controller, _ := sourceConfig["sandbox_controller"].(string)
	return existingType == DeploymentTypeSandbox.WireValue() && controller == threadProgramController
}

// reconcileSchedules reconciles MDA-owned schedules with the deployment's
// schedule/cron API.
//
// The deployment is already live by this point, and the server it talks to may
// still be cold, so a failure here degrades to a warning rather than failing
// the deploy: the code is deployed either way, and rerunning `mda deploy`
// reconciles again.
func reconcileSchedules(ctx context.Context, out io.Writer, client *Client, deploymentURL string, scheduleCrons ScheduleCrons, sandbox bool) {
	var (
		removed int
		err     error
	)
	if sandbox {
		removed, err = reconcilePoorwillSchedulesAtURL(ctx, client, deploymentURL, scheduleCrons)
	} else {
		removed, err = reconcileSchedulesAtURL(ctx, client, deploymentURL, scheduleCrons)
	}
	if err != nil {
		logStepFailed(out, "Could not reconcile schedules")
		logWarning(out, scheduleReconcileWarning(err, len(scheduleCrons)))
		return
	}
	if message, ok := schedulesSummary(len(scheduleCrons), removed); ok {
		logStep(out, message)
	}
}

// scheduleReconcileWarning explains a failed reconcile: what still happened,
// what did not, and how to finish the job.
func scheduleReconcileWarning(err error, authored int) string {
	consequence := "The Agent Server is live, but its schedules may be missing or stale."
	if authored == 0 {
		consequence = "Any schedules from a previous deploy may still be running."
	}
	return fmt.Sprintf("%s\n%s Re-run `mda deploy` to reconcile them.", err, consequence)
}

// schedulesSummary is the line to report after reconciling. ok is false when
// nothing changed and the deploy log is better off without it.
func schedulesSummary(created, removed int) (string, bool) {
	switch {
	case created > 0:
		return fmt.Sprintf("Reconciled %d schedule(s)", created), true
	case removed > 0:
		return fmt.Sprintf("Removed %d schedule(s)", removed), true
	}
	return "", false
}

// cronAPI is the Agent Server cron calls that reconciling schedules makes.
//
// *Client makes them as the workspace, for deploy and delete. A local dev
// server takes them from a client of its own, since local builds authenticate
// control-plane calls differently.
type cronAPI interface {
	SearchManagedCrons(ctx context.Context, deploymentURL string) ([]any, error)
	CreateCron(ctx context.Context, deploymentURL string, payload any) (any, error)
	CreateThreadCron(ctx context.Context, deploymentURL, threadID string, payload any) (any, error)
	DeleteCron(ctx context.Context, deploymentURL, cronID string) error
}

// reconcileSchedulesAtURL replaces the deploy-managed crons on the Agent
// Server at deploymentURL with scheduleCrons, created in schedule-name order.
// It returns how many previously managed crons were deleted.
func reconcileSchedulesAtURL(ctx context.Context, client cronAPI, deploymentURL string, scheduleCrons ScheduleCrons) (int, error) {
	stale, err := deleteScheduleCrons(ctx, client, deploymentURL, true)
	if err != nil {
		return 0, err
	}
	for _, name := range scheduleCrons.Names() {
		if err := createScheduleCron(ctx, client, deploymentURL, name, scheduleCrons[name]); err != nil {
			return 0, fmt.Errorf("failed to create cron for schedule '%s': %w", name, err)
		}
	}
	return stale, nil
}

// deleteScheduleCrons deletes the MDA-owned crons on an Agent Server: only the
// ones a deploy created with deployOnly, otherwise runtime schedules too. It
// returns how many were deleted.
func deleteScheduleCrons(ctx context.Context, client cronAPI, deploymentURL string, deployOnly bool) (int, error) {
	existing, err := client.SearchManagedCrons(ctx, deploymentURL)
	if err != nil {
		return 0, fmt.Errorf("failed to search existing managed crons: %w", err)
	}
	stale := managedCronIDs(existing, deployOnly)
	for _, cronID := range stale {
		if err := client.DeleteCron(ctx, deploymentURL, cronID); err != nil {
			return 0, fmt.Errorf("failed to delete existing cron %s: %w", cronID, err)
		}
	}
	return len(stale), nil
}

func createScheduleCron(ctx context.Context, client cronAPI, deploymentURL, name string, cron *OrderedObject) error {
	threadID, onThread, payload, err := scheduleCronRequest(name, cron)
	if err != nil {
		return err
	}
	if onThread {
		_, err = client.CreateThreadCron(ctx, deploymentURL, threadID, payload)
	} else {
		_, err = client.CreateCron(ctx, deploymentURL, payload)
	}
	return err
}

// scheduleCronRequest turns a compiled schedule into the Agent Server's cron
// request: `graph` becomes `assistant_id` ("agent" when absent), and a
// `thread_id` leaves the payload to name the thread the cron is bound to
// (onThread).
func scheduleCronRequest(name string, cron *OrderedObject) (threadID string, onThread bool, payload *OrderedObject, err error) {
	if cron == nil {
		return "", false, nil, fmt.Errorf("schedule '%s' did not compile to an object", name)
	}
	payload = NewOrderedObject()
	for _, key := range cron.Keys() {
		value, _ := cron.Get(key)
		payload.Set(key, value)
	}
	graph := "agent"
	if value, ok := payload.SwapRemove("graph"); ok {
		if text, ok := value.(string); ok {
			graph = text
		}
	}
	if value, ok := payload.SwapRemove("thread_id"); ok {
		threadID, onThread = value.(string)
	}
	payload.Set("assistant_id", graph)
	return threadID, onThread, payload, nil
}
