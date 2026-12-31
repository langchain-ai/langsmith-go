package mda

// Port of crates/mda/src/deploy/mod.rs (`run`, `run_session`): `mda deploy`
// end to end. The steps it calls are in deploy_steps.go, deploy_secrets.go,
// deploy_bake.go, deploy_context_hub.go and channel_setup.go.
//
// Credentials differ from the Rust CLI, which resolves a LangSmith API key,
// minting one by device login or asking for one when there is none. Here they
// come from ResolveContext: an explicit key, else the langsmith profile, whose
// OAuth token the SDK refreshes. Neither CLI hands that credential to the
// deployment: LANGSMITH_API_KEY is a reserved name that never becomes a
// deployment secret, and the build and bake children get no copy of it.
//
// Where the Rust CLI closes a failed session by printing the error in its
// footer and exiting non-zero, this command does the same and returns a
// reported error, so langsmith sets the exit code without printing it twice.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"
)

// agentIDEnv is set by LangSmith on an agent deployment; a value in the env
// file is never uploaded.
const agentIDEnv = "LANGSMITH_AGENT_ID"

// DeployOptions are the user-facing options of `mda deploy`.
type DeployOptions struct {
	// Path is the Managed Deep Agent project.
	Path string
	// Name overrides the deployment name (the authored agent `name`).
	Name string
	// AgentEnvironment is --agent-environment, "" when not given.
	AgentEnvironment AgentEnvironment
	// DeploymentType is the Agent Server type when creating.
	DeploymentType DeploymentType
	// WorkspaceID overrides LANGSMITH_WORKSPACE_ID.
	WorkspaceID string
	// HostURL overrides the host backend URL.
	HostURL string
	// PushTo is the customer-managed registry repository to build and push
	// to; nil when the flag was not given.
	PushTo *string
	// Wait polls the revision until it settles.
	Wait bool
	// ContextStrategy resolves Hub-edited deploy-owned context without
	// prompting; "" when not given.
	ContextStrategy ContextStrategy
	// Yes overwrites same-name resources on a first deploy without prompting.
	Yes bool
	// WaitTimeout bounds the wait for the revision.
	WaitTimeout time.Duration
	// EnvFile is read instead of the project .env (--env-file), "" otherwise.
	EnvFile string

	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
	// Terminal asks questions and receives the report.
	Terminal *Terminal
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
}

// randomHandoffSecret is a high-entropy, per-revision credential for internal
// loopback calls.
func randomHandoffSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return hex.EncodeToString(raw), nil
}

// RunDeploy runs the deploy command end to end.
//
// Pre-flight validation runs before the session starts so those failures are
// printed plainly by the caller. Once the intro is on screen, any error is
// rendered as a cancelled-session footer instead.
func RunDeploy(ctx context.Context, opts DeployOptions) error {
	// Installed before anything else so Ctrl-C means the same thing in every
	// stage: it cancels ctx, which prompts, children, the stage checks and the
	// readiness wait each turn into a cancellation.
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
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
	project = project.WithoutEnvFile(opts.EnvFile)

	out := opts.Terminal.Stderr
	showWordmarkIntro(out)
	logInfo(out, "Project: "+project.Root)
	if opts.EnvFile != "" {
		logInfo(out, "Env file: "+opts.EnvFile)
	}

	var client *Client
	err = runDeploySession(ctx, opts, project, installation, &client)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errDeployGateCancelled):
		// The gate closed the session itself.
		return errCancelled
	case IsCancellation(err):
		outroCancel(out, "Cancelled")
		return err
	}
	reportDeploySessionFailure(ctx, out, err, client)
	return reportedError{err}
}

// errDeployGateCancelled is a session the person ended at the overwrite
// prompt, after its own closing line was printed.
var errDeployGateCancelled = errors.New("cancelled")

// reportDeploySessionFailure closes a failed session, upgrading a
// plan-entitlement 403 into an upsell.
//
// client is whatever the session managed to build before failing: the upsell's
// billing link is workspace-scoped, so without a client there is nothing to
// link to and the message falls back to directions.
func reportDeploySessionFailure(ctx context.Context, out io.Writer, err error, client *Client) {
	if gate, ok := classifyPlanGate(err); ok {
		upgradeURL := ""
		if client != nil {
			upgradeURL, _ = planGateUpgradeURL(context.WithoutCancel(ctx), client)
		}
		reportPlanGate(out, gate, upgradeURL)
		return
	}
	outroCancel(out, err.Error())
}

// interrupted turns a Ctrl-C between stages into a cancellation.
func interrupted(ctx context.Context) error {
	if ctx.Err() != nil {
		return errCancelled
	}
	return nil
}

// runDeploySession is the interactive portion of the deploy, framed by the
// intro and outro.
//
// clientSlot hands the LangSmith client back to RunDeploy the moment it
// exists, before any host-backend call can fail. That is what lets a
// plan-entitlement 403 from anywhere in the session still be reported with a
// link to the right organization's billing page.
func runDeploySession(ctx context.Context, opts DeployOptions, project *Project, installation *Installation, clientSlot **Client) error {
	term := opts.Terminal
	out := term.Stderr
	root := project.Root

	// -- 1. Target name, env + credentials ---------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// One agent-file parse for deploy preflight (name / model / memory). The
	// name is resolved before credentials so a sign-in failure is still
	// reported against the deployment.
	agent, err := ReadAgentStaticConfig(project)
	if err != nil {
		return err
	}
	assistantID := agent.AssistantID
	baseName := assistantID
	if opts.Name != "" {
		if baseName, err = NormalizeName(opts.Name); err != nil {
			return err
		}
	}
	envPath := ProjectEnvPath(root, opts.EnvFile)
	environment, agentMode, err := agentEnvironment(opts.AgentEnvironment, ParseEnvFile(envPath))
	if err != nil {
		return err
	}
	name, deploymentAgent, err := agentTarget(baseName, environment, agentMode)
	if err != nil {
		return err
	}

	// The project can choose the destination. Keep shell values out of both
	// deployment secrets and the builder sandbox, not just the credentials.
	credEnv := CredentialEnv(envPath, opts.Process, out)
	envVars := credEnv.File
	endpoints := ResolveEndpoints(credEnv, opts.Auth, opts.HostURL)
	source, err := selectImageSource(requiresExternalImage(endpoints.HostURL), opts.PushTo)
	if err != nil {
		return err
	}
	resolved, err := ResolveContext(credEnv, envPath, opts.Auth, opts.HostURL, opts.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return err
	}
	platformAPIURL := resolved.Endpoints.PlatformAPIURL
	workspaceID := resolved.WorkspaceID
	if credEnv.Unresolved[WorkspaceIDEnv] {
		// Resolution succeeded only because an explicit override won.
		envVars[WorkspaceIDEnv] = workspaceID
		delete(credEnv.Unresolved, WorkspaceIDEnv)
	}
	if err := validateUploadSecrets(credEnv); err != nil {
		return err
	}
	// Channel setup reads its own settings; they were already warned about.
	env := Env{File: envVars, Process: opts.Process, Warn: io.Discard}

	if envVars[agentIDEnv] != "" {
		logWarning(out, fmt.Sprintf("Not uploading %s. The Agent Server name is the agent ID.", agentIDEnv))
	}
	if dropped := droppedReservedEnvVars(envVars); len(dropped) > 0 {
		logWarning(out, fmt.Sprintf("Not uploading %s from %s. LangSmith sets these on the Agent Server itself.",
			strings.Join(dropped, ", "), envPath))
	}
	secrets := secretsFromEnv(envVars)
	handoff, err := randomHandoffSecret()
	if err != nil {
		return err
	}
	secrets = setMdaHandoffSecret(secrets, handoff)
	// Scope the runtime to the same workspace the deploy clients use,
	// overriding any LANGSMITH_WORKSPACE_ID copied from the env file.
	if workspaceID != "" {
		secrets = setWorkspaceIDSecret(secrets, workspaceID)
	}
	// Let the runtime name its sandboxes after this deployment so `mda delete`
	// can find and remove them later.
	secrets = ensureDeploymentNameSecret(secrets, name)
	// Channel ingress (Slack/GitHub) invokes runs by assistant / graph id:
	// always the langgraph.json graphs key, never a --name override. A sandbox
	// deployment has one assistant, whatever the agent is named.
	agentRuntime, err := ProjectAgentRuntime(project)
	if err != nil {
		return err
	}
	runtimeAssistantID := assistantID
	if agentRuntime == AgentRuntimeSandbox {
		runtimeAssistantID = ThreadProgramGraph
	}
	secrets = ensureAssistantIDSecret(secrets, runtimeAssistantID)
	setupSecrets, err := ProjectSetupSecrets(project)
	if err != nil {
		return err
	}
	if secrets, err = markSetupSecrets(secrets, setupSecrets, agentRuntime, envPath); err != nil {
		return err
	}
	// Redeploys pause and resume in-flight runs instead of cancelling them.
	// The Agent Server only supports this for Python graphs. Users cannot set
	// it: the flag is reserved, so the env file never uploads it.
	if project.Language == Python {
		secrets = ensureResumeDrainedRunsSecret(secrets)
	}
	// Browser CORS is owned by LangGraph. Derive CORS_ALLOW_ORIGINS from the
	// configured public app URL / extra origins so the browser UI can call the
	// Agent Server without a second ACAO from the managed HTTP app.
	secrets = ensureCORSAllowOrigins(secrets, envVars)

	client, err := resolved.Client()
	if err != nil {
		return err
	}
	*clientSlot = client
	// Before anything else uses the credentials: LangSmith refuses bad ones
	// with a 403 that would otherwise read as whichever entitlement was
	// checked first.
	keyCheck, err := VerifyAPIKey(ctx, client, resolved.Credentials.Source, workspaceID)
	if err != nil {
		return err
	}
	// Channel notices link to the agent's thread in this environment's
	// LangSmith Studio, the same UI deploy prints as the dashboard.
	dashboardURL, err := client.DashboardURL(ctx)
	if err != nil {
		dashboardURL = ""
	}
	if dashboardURL != "" {
		secrets = ensureLangsmithURLSecret(secrets, dashboardURL)
	}

	// -- 1b. Name where this deploy is going -------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Everything below writes remote state (Context Hub repos, secrets, the
	// deployment itself) into whichever organization and workspace the
	// credentials resolve to. Say which before the first prompt that can
	// overwrite something.
	target := client.DescribeDeployTarget(ctx)
	reportDeployTarget(out, target)

	// -- 2. Verify the model provider API key is available -----------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Direct models require a deployment key; Gateway models require a
	// workspace provider key. Check the source the model will actually use
	// before building. Workspace secret keys are fetched once for the model,
	// ingress and connector checks.
	workspaceKeys := &workspaceSecretKeys{}
	if err := ensureModelAPIKey(ctx, term, agent.Model, envPath, envVars, secrets, client, dashboardURL, workspaceKeys); err != nil {
		return err
	}

	// -- 2b. Verify trusted_backend ingress secret -------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Identity with trusted_backend HTTP ingress (every shipped preset's
	// default) rejects every request unless MDA_INGRESS_SECRET is set on the
	// deployment. Fail before compiling when it is absent; otherwise the agent
	// deploys but is unusable.
	if err := ensureIngressSecret(ctx, term, project, envPath, envVars, secrets, client, dashboardURL, workspaceKeys); err != nil {
		return err
	}

	// A sandbox declaration with no recipe never hits the sandbox API during
	// bake, so this has to run as a preflight. After Context Hub sync it would
	// leave remote state changed on an org that cannot run the agent.
	usesSandbox, err := DeployUsesSandbox(project)
	if err != nil {
		return err
	}
	if usesSandbox {
		secrets = ensureSandboxAPIEndpointSecret(secrets, platformAPIURL)
		if err := client.EnsureSandboxAccess(ctx); err != nil {
			return explainSandboxAccessError(err, keyCheck)
		}
	}

	// One decision for the whole deploy: the same value the generated entry
	// hands the runtime also decides whether the Hub gets a hot-memory seed.
	// Resolved here, above the gate, because it is the last preflight that can
	// still fail on purely local input.
	memory, err := ResolveMemory(project)
	if err != nil {
		return err
	}

	contextClient, err := resolved.ContextHubClient()
	if err != nil {
		return err
	}

	// -- 2c. Confirm before overwriting same-name resources ----------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Last gate before remote state changes: a first Managed Deep Agent deploy
	// overwrites a same-name Context Hub repo or LangSmith deployment, so make
	// that explicit. Deliberately after the preflights above: a deploy that
	// cannot succeed should never ask the question.
	gate, err := confirmFirstDeployCollisions(ctx, term, client, contextClient, name, deploymentAgent, source, opts.Yes)
	if err != nil {
		return err
	}
	if gate.Cancelled {
		outroCancel(out, "Cancelled — existing resources left unchanged.")
		return errDeployGateCancelled
	}
	existingDeployment := gate.Existing

	// A thread program deploys as a sandbox deployment, whatever the flag
	// says. LangSmith builds its image from source: a sandbox deployment takes
	// no customer registry image. Decided, and checked against the existing
	// deployment, before anything remote changes.
	deploymentType := opts.DeploymentType
	if agentRuntime == AgentRuntimeSandbox {
		// Before the Context Hub plan, which creates a missing repo: a refused
		// deploy leaves nothing behind.
		if err := CheckSandboxDeployment(project, agent); err != nil {
			return err
		}
		if source.Push != nil {
			return errors.New("[tool.mda] runtime = \"sandbox\" deploys from source; remove the customer registry image setting")
		}
		deploymentType = DeploymentTypeSandbox
	}
	if err := checkRuntimeMatches(existingDeployment, deploymentType); err != nil {
		return err
	}

	// -- 3. Plan the Context Hub sync --------------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	contextPlan, contextResolution, err := planContextHubSync(ctx, term, contextClient, project, name, memory.AgentEnabled(), opts.ContextStrategy)
	if err != nil {
		return err
	}

	// -- 4. Compile --------------------------------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	outDir := filepath.Join(root, ".mda", "build")
	summary, err := compileForDeployStep(ctx, out, project, outDir, contextPlan.deployContext(contextResolution), installation)
	if err != nil {
		return err
	}
	if summary.ThreadBoxSetup && len(setupSecrets) == 0 {
		logWarning(out, setupWithoutSecrets)
	}

	// -- 4a. Bake sandbox recipe snapshot -----------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Fail closed before create/upload when setup exits non-zero or the
	// snapshot never becomes ready. A plain sandbox declaration uses Host's
	// default image and does not need a recipe snapshot.
	recipeSpec, err := recipeSpecFromProject(project, outDir)
	if err != nil {
		return err
	}
	activeRecipeName := ""
	if recipeSpec != nil {
		outcome, registryPasswordEnv, err := bakeSandboxRecipeStep(ctx, out, client, name, envVars, recipeSpec)
		if err != nil {
			return err
		}
		secrets = ensureRecipeSnapshotSecret(secrets, outcome.RecipeReference)
		// Registry credentials are bake-only. Never forward the pull token to
		// the deployed Agent Server after Host has stored it.
		if registryPasswordEnv != "" {
			secrets = withoutSecret(secrets, registryPasswordEnv)
		}
		activeRecipeName = outcome.RecipeName
	} else {
		secrets = clearRecipeSnapshotSecret(secrets)
	}

	// -- 4b. Verify connector provider secrets ------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Manifests come from branded connector plugins via live-module emit, not
	// from a CLI helper-name allowlist. Connector paths are reused from
	// compile so `connectors/` is not walked and parsed again for names.
	requirements, err := emitRequirementsStep(ctx, out, project, outDir, summary)
	if err != nil {
		return err
	}
	if err := ensureWorkspaceConnections(ctx, term, client, workspaceID, requirements.Connectors, requirements.Channels, requirements.McpConnections); err != nil {
		return err
	}
	warnUnprovidedReservedConnections(term, requirements.Connectors, requirements.Channels)
	channels, err := prepareChannelSetup(requirements.Channels, project.Root, project.Files, project.Language, assistantID)
	if err != nil {
		return err
	}
	// The deployment being updated, as the collision check found it, and its
	// ID and Agent Server URL once it has one, read only when a channel needs
	// them.
	var channelDeployment map[string]any
	if channels.needsLiveURL() {
		channelDeployment = existingDeployment
	}
	channelDeploymentID, _ := channelDeployment["id"].(string)
	// Its channels' webhooks go to where it serves its own routes: a sandbox
	// deployment serves them from its server function, not from the
	// controller's URL. A sandbox deployment whose server isn't serving counts
	// as not live, so its channels wait for the new revision.
	liveDeploymentID, liveRoutesURL := "", ""
	if channelDeployment != nil {
		id, agentServerURL, ok, err := liveDeployment(ctx, client, channelDeployment)
		if err != nil {
			return err
		}
		if ok {
			routes, ok, err := routesURL(ctx, client, deploymentType, id, agentServerURL)
			if err != nil {
				return err
			}
			if ok {
				liveDeploymentID, liveRoutesURL = id, routes
			}
		}
	}
	interactive := isInteractive(term)
	err = syncContextAfterPreflight(ctx, term, contextClient, project, name, contextPlan, contextResolution, func() error {
		if err := channels.preflight(ctx, client, channelDeploymentID, liveRoutesURL, env, interactive); err != nil {
			return err
		}
		return interrupted(ctx)
	})
	if err != nil {
		return err
	}
	// A Ctrl-C during the Context Hub request lands after the preflight check
	// above; stop before channel setup touches the live deployment.
	if err := interrupted(ctx); err != nil {
		return err
	}
	// Channels already set up on the deployment being updated are set up
	// again before the upload (step 4c); the revision it serves has their
	// ingress. Any other channel waits for the new revision (step 7): the
	// running one may have none, and its events would be lost until the build
	// finished. A first deploy has no URL, so all of them wait.
	var settled []ChannelKind
	if liveDeploymentID != "" {
		for _, status := range channels.statuses(ctx, client, liveDeploymentID, env) {
			if status.isSettled() {
				settled = append(settled, status.kind)
			}
		}
	}
	earlyChannels := channels.take(settled)
	if err := ensureChannelsAllowNoWait(channels.kinds(), opts.Wait); err != nil {
		return err
	}

	if err := ensureConnectorRequirementsSecrets(ctx, term, envPath, envVars, secrets, client, dashboardURL, requirements.Connectors, workspaceKeys); err != nil {
		return err
	}
	if err := ensureChannelRequirementsSecrets(ctx, term, envPath, envVars, secrets, client, dashboardURL, requirements.Channels, workspaceKeys); err != nil {
		return err
	}

	// -- 4c. Set up the channels the running revision already serves ------
	// Its Agent Server URL stays the same across revisions, so a channel that
	// can no longer be set up stops the deploy before anything is uploaded.
	if liveDeploymentID != "" && earlyChannels.needsLiveURL() {
		err := earlyChannels.setUp(ctx, &setupTarget{
			client:          client,
			agentServerURL:  liveRoutesURL,
			deploymentID:    liveDeploymentID,
			assistantID:     assistantID,
			projectRoot:     project.Root,
			env:             env,
			newRevisionLive: false,
			term:            term,
		})
		if err != nil {
			return err
		}
	}

	externalImage := ""
	if source.Push != nil {
		image, err := buildAndPush(ctx, project.Language, outDir, *source.Push)
		image, err = spinnerStep(out, "Could not build and push the Agent Server image", image, err)
		if err != nil {
			return err
		}
		logStep(out, "Built and pushed Agent Server image")
		externalImage = image
	}

	// -- 5. Resolve / create deployment ------------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	var deploymentID string
	var createdExternal any
	switch {
	case externalImage != "":
		deploymentID, createdExternal, err = resolveOrCreateExternalDeployment(ctx, out, client, name, deploymentAgent, existingDeployment, externalImage, secrets)
	case deploymentAgent != nil:
		deploymentID, err = resolveOrCreateAgentDeployment(ctx, out, client, *deploymentAgent, existingDeployment, deploymentType, secrets)
	default:
		deploymentID, err = resolveOrCreateDeployment(ctx, out, client, name, existingDeployment, deploymentType, secrets)
	}
	if err != nil {
		return err
	}
	linkContextRepoToAgent(ctx, out, client, contextClient, deploymentID, name)
	// Slack OAuth redirect_uri needs the public Agent Server URL. Inject it
	// when the deployment already has a runtime URL (revises / existing
	// deploys).
	var deployment map[string]any
	if fetched, err := client.GetDeployment(ctx, deploymentID); err == nil {
		deployment, _ = fetched.(map[string]any)
	}
	reportNonInteractiveDeploymentID(out, deploymentID)
	if deployment != nil {
		if runtimeURL, ok := deploymentRuntimeURL(deployment); ok {
			secrets = ensurePublicAPIURL(secrets, runtimeURL)
		}
	}

	// The deployment exists now, so the dashboard can already show the build:
	// hand over the link here rather than making the developer wait out the
	// build for it. Unscoped credentials resolved their workspace server-side,
	// and this object is the first thing to name it.
	tenantID := ""
	if deployment != nil {
		tenantID, _ = deploymentTenantID(deployment)
	}
	if target.Workspace == nil && tenantID != "" {
		logInfo(out, "Workspace: "+target.LabelFor(tenantID))
	}
	dashboardLink := func(tenantID string) string {
		if dashboardURL == "" || tenantID == "" {
			return ""
		}
		return deploymentDashboardURL(dashboardURL, tenantID, deploymentID)
	}
	statusURL := dashboardLink(tenantID)
	if statusURL != "" {
		if err := noteLinks(out, "Agent Server dashboard", []labeledLink{{URL: statusURL}}); err != nil {
			return err
		}
	}

	// -- 6. Supply source or image and trigger the revision ----------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	var updated any
	switch {
	case externalImage != "" && createdExternal != nil:
		updated = createdExternal
	case externalImage != "":
		updated, err = client.UpdateDeploymentExternalImage(ctx, deploymentID, externalImage, secrets)
		updated, err = spinnerStep(out, "Could not update the Agent Server", updated, err)
		if err != nil {
			return err
		}
		logStep(out, "Agent Server image updated")
	default:
		updated, err = archiveUploadAndTrigger(ctx, out, client, outDir, deploymentID, secrets, deploymentType == DeploymentTypeSandbox)
		if err != nil {
			return err
		}
	}
	// The build response names the tenant too. When the read above failed,
	// this is where the link first becomes available, so print it here: the
	// reports below assume a knowable link has already been handed over.
	if tenantID == "" {
		tenantID, _ = deploymentTenantID(updated)
	}
	if statusURL == "" {
		statusURL = dashboardLink(tenantID)
		if statusURL != "" {
			if err := noteLinks(out, "Agent Server dashboard", []labeledLink{{URL: statusURL}}); err != nil {
				return err
			}
		}
	}

	// -- 7. Wait + report --------------------------------------------------
	if err := interrupted(ctx); err != nil {
		return err
	}
	if !opts.Wait {
		if len(summary.ScheduleCrons) > 0 {
			logWarning(out, "Schedules were discovered, but --no-wait skips cron reconciliation until deploy completes.")
		}
		reportAgentIdentity(ctx, out, client, deploymentID)
		outro(out, fmt.Sprintf("Build triggered for '%s'. Not waiting (--no-wait).", name))
		return nil
	}

	agentServerURL, err := pollAndReport(ctx, out, client, deploymentID, name, statusURL, opts.WaitTimeout)
	if err != nil {
		return err
	}
	if agentServerURL != "" {
		reconcileSchedules(ctx, out, client, agentServerURL, summary.ScheduleCrons, deploymentType == DeploymentTypeSandbox)
	}
	agentServerURL, err = requireTriggerRegistrationURL(agentServerURL, channels.needsLiveURL())
	if err != nil {
		return err
	}
	if agentServerURL == "" {
		return nil
	}
	routes, hasRoutes, err := routesURL(ctx, client, deploymentType, deploymentID, agentServerURL)
	if err != nil {
		return err
	}
	channelsURL := agentServerURL
	switch {
	case hasRoutes:
		channelsURL = routes
	case channels.needsLiveURL():
		return errors.New("the deployment is live, but its server, which serves its channels' webhooks, " +
			"isn't: the image names none, or LangSmith couldn't deploy it")
	}
	err = channels.setUp(ctx, &setupTarget{
		client:          client,
		agentServerURL:  channelsURL,
		deploymentID:    deploymentID,
		assistantID:     assistantID,
		projectRoot:     project.Root,
		env:             env,
		newRevisionLive: true,
		term:            term,
	})
	if err != nil {
		return err
	}
	cleanup, err := deleteStaleRecipeSnapshots(ctx, client, name, activeRecipeName)
	if err != nil {
		logWarning(out, fmt.Sprintf("The Agent Server is live, but stale sandbox recipe snapshots could not be cleaned up: %v", err))
	} else if note, ok := cleanup.InUseNote(); ok {
		logInfo(out, note)
	}
	reportAgentIdentity(ctx, out, client, deploymentID)
	studioURL := ""
	if dashboardURL != "" && tenantID != "" {
		studioURL, _ = deploymentStudioChatURL(dashboardURL, tenantID, deploymentID)
	}
	var httpLinks []labeledLink
	if hasRoutes {
		httpLinks = httpChannelLinks(routes, requirements.Channels)
	}
	if err := noteLinksWithSection(out, "Agent Server", deploymentLinks(agentServerURL, statusURL, studioURL), "HTTP channels", httpLinks); err != nil {
		return err
	}
	outro(out, fmt.Sprintf("Deployed '%s' to LangSmith.", name))
	return nil
}

// setupWithoutSecrets is what `mda deploy` says when the image build runs a
// thread box's `setup.sh` and the project lists no setup secrets: the build
// gets none of the secrets `mda deploy` sets.
const setupWithoutSecrets = "sandbox/setup.sh runs in the image build with no secrets. " +
	"List the ones it reads in [tool.mda.sandbox] setup_secrets: `mda deploy` sends them " +
	"for the build alone, and they never reach the snapshot or a thread's box."
