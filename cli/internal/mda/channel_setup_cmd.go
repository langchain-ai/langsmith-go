package mda

// Port of crates/mda/src/channel/setup.rs: `mda channels setup`, the channel
// setup `mda deploy` runs, on its own, so it holds no surprises for the next
// deploy. Setup needs the Agent Server URL of a deployed agent, so the agent
// has to be deployed once first. Without a terminal, or with --json, it only
// reports where each channel stands: finishing setup may need a browser that a
// sandboxed agent does not have. It fails unless every channel is set up, so
// it doubles as a precheck.
//
// Credentials come from ResolveVerifiedContext, as in deploy.go.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
)

// ChannelSetupOptions are the user-facing options of `mda channels setup`.
type ChannelSetupOptions struct {
	// Path is the Managed Deep Agent project.
	Path string
	// Kind is the one channel to set up; every channel of the project when nil.
	Kind *ChannelKind
	// Name overrides the deployment name (the authored agent `name`).
	Name string
	// AgentEnvironment is --agent-environment, "" when not given.
	AgentEnvironment AgentEnvironment
	// WorkspaceID overrides LANGSMITH_WORKSPACE_ID.
	WorkspaceID string
	// HostURL overrides the host backend URL.
	HostURL string
	// EnvFile is read instead of the project's .env, "" otherwise.
	EnvFile string
	// JSON prints the status report as JSON on Stdout and sets nothing up.
	JSON bool

	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
	// Terminal asks questions and receives the session's output.
	Terminal *Terminal
	// Stdout receives the JSON report.
	Stdout io.Writer
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
}

// errChannelsNotSetUp ends a run that reported a channel left to set up. The
// report already said which, so the command fails without another message.
var errChannelsNotSetUp error = reportedError{errors.New("not every channel is set up")}

// RunChannelSetup runs the setup command end to end. Like RunDeploy, failures
// before the intro are returned plainly and later ones close the session. With
// JSON nothing but the report is printed, and failures are returned to the
// caller, which prints them on stderr.
func RunChannelSetup(ctx context.Context, opts ChannelSetupOptions) error {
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
	if opts.JSON {
		return runChannelSetupSession(ctx, opts, project, installation)
	}

	out := opts.Terminal.Stderr
	showWordmarkIntro(out)
	logInfo(out, "Project: "+project.Root)

	err = runChannelSetupSession(ctx, opts, project, installation)
	switch {
	case err == nil, errors.Is(err, errChannelsNotSetUp):
		return err
	case IsCancellation(err):
		outroCancel(out, "Cancelled")
		return err
	}
	outroCancel(out, err.Error())
	return reportedError{err}
}

// channelSetupTarget is the deployment to set channels up on, resolved as
// deploy resolves it: --name, else the assistant ID, in the
// --agent-environment or LANGSMITH_AGENT_ENVIRONMENT agent environment.
func channelSetupTarget(opts ChannelSetupOptions, assistantID string, envVars map[string]string) (string, *DeploymentAgent, error) {
	baseName := assistantID
	if opts.Name != "" {
		normalized, err := NormalizeName(opts.Name)
		if err != nil {
			return "", nil, err
		}
		baseName = normalized
	}
	environment, agentMode, err := agentEnvironment(opts.AgentEnvironment, envVars)
	if err != nil {
		return "", nil, err
	}
	return agentTarget(baseName, environment, agentMode)
}

func runChannelSetupSession(ctx context.Context, opts ChannelSetupOptions, project *Project, installation *Installation) error {
	asJSON := opts.JSON
	term := opts.Terminal
	out := term.Stderr
	envPath := ProjectEnvPath(project.Root, opts.EnvFile)
	envVars := ParseEnvFile(envPath)
	credEnv := CredentialEnv(envPath, opts.Process, out)
	resolved, err := ResolveVerifiedContext(ctx, credEnv, envPath, opts.Auth, opts.HostURL, opts.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return err
	}
	// Channel setup reads its own settings; they were already warned about.
	env := Env{File: envVars, Process: opts.Process, Warn: io.Discard}
	// Channel ingress invokes runs by the agent's assistant ID, never a --name
	// override, as in deploy.
	assistantID, err := AgentAssistantID(project)
	if err != nil {
		return err
	}
	name, deploymentAgent, err := channelSetupTarget(opts, assistantID, envVars)
	if err != nil {
		return err
	}
	client, err := resolved.Client()
	if err != nil {
		return err
	}

	setup, err := projectChannels(ctx, out, project, installation, assistantID, asJSON)
	if err != nil {
		return err
	}
	available := setup.kinds()
	switch {
	case opts.Kind != nil:
		if !slices.Contains(available, *opts.Kind) {
			return projectFailure(fmt.Errorf("This project has no %s channel. Add one with `mda channels init %s`.",
				opts.Kind.Label(), opts.Kind.Command()))
		}
		setup = setup.take([]ChannelKind{*opts.Kind})
	case len(available) == 0:
		if asJSON {
			return printChannelStatusReport(opts.Stdout, newChannelStatusReport(name, "", nil, nil))
		}
		outro(out, "This project has no channels to set up. Add one with `mda channels init`.")
		return nil
	}
	if !asJSON {
		WarnExperimental(out, setup.kinds())
	}

	deploymentID, agentServerURL, err := findChannelDeployment(ctx, out, client, name, deploymentAgent, asJSON)
	if err != nil {
		return err
	}

	statuses := setup.statuses(ctx, client, deploymentID, env)
	if !asJSON {
		logStep(out, "Checked channel setup")
	}

	if asJSON || !isInteractive(term) {
		// What would stop the next deploy, said only when something is left.
		var blocker *string
		if !allChannelsSettled(statuses) {
			blocker = channelDeployBlocker(ctx, setup, client, deploymentID, agentServerURL, env)
		}
		if asJSON {
			if err := printChannelStatusReport(opts.Stdout, newChannelStatusReport(name, deploymentID, statuses, blocker)); err != nil {
				return err
			}
			return channelSetupCompletion(statuses)
		}
		showChannelStatuses(out, statuses)
		if blocker != nil {
			logWarning(out, "`mda deploy` without a terminal would stop before deploying: "+*blocker)
		}
		return finishChannelSetup(out, statuses, "Run `mda channels setup` in a terminal to finish setting the channels up.")
	}

	showChannelStatuses(out, statuses)
	var selected []ChannelKind
	if opts.Kind != nil {
		selected = []ChannelKind{*opts.Kind}
	} else if selected, err = chooseChannels(term, statuses); err != nil {
		return err
	}
	if len(selected) == 0 {
		return finishChannelSetup(out, statuses, "No channels selected.")
	}
	setup = setup.take(selected)
	if err := setup.preflight(ctx, client, deploymentID, agentServerURL, env, true); err != nil {
		return err
	}
	err = setup.setUp(ctx, &setupTarget{
		client:          client,
		agentServerURL:  agentServerURL,
		deploymentID:    deploymentID,
		assistantID:     assistantID,
		projectRoot:     project.Root,
		env:             env,
		newRevisionLive: false,
		term:            term,
	})
	if err != nil {
		return err
	}

	// Setup may have been skipped, so check again what it left.
	after := setup.statuses(ctx, client, deploymentID, env)
	logStep(out, "Checked channel setup")
	for _, status := range after {
		if !status.isSettled() {
			showChannelStatus(out, status)
		}
	}
	return finishChannelSetup(out, mergeChannelStatuses(statuses, after), "Run `mda channels setup` again to finish setting the channels up.")
}

// projectChannels compiles the project and reads its channels, as deploy does.
func projectChannels(ctx context.Context, out io.Writer, project *Project, installation *Installation, assistantID string, asJSON bool) (*channelSetup, error) {
	outDir := filepath.Join(project.Root, ".mda", "build")
	read := func() (ChannelRequirements, error) {
		runtime, err := ResolveRuntime(installation, project)
		if err != nil {
			return ChannelRequirements{}, err
		}
		summary, err := Compile(ctx, project, outDir, runtime, CompileOptions{Stderr: out})
		if err != nil {
			return ChannelRequirements{}, err
		}
		return EmitChannelRequirementsForEntries(ctx, project, outDir, summary.Channels)
	}
	requirements, err := read()
	if err != nil {
		if !asJSON {
			logStepFailed(out, "Could not read the project's channels")
		}
		return nil, err
	}
	if !asJSON {
		logStep(out, "Read the project's channels")
	}
	return prepareChannelSetup(requirements, project.Root, project.Files, project.Language, assistantID)
}

// findChannelDeployment is the deployment's ID and Agent Server URL. It fails
// when the agent was never deployed: setup points each provider at that URL.
func findChannelDeployment(ctx context.Context, out io.Writer, client *Client, name string, agent *DeploymentAgent, asJSON bool) (string, string, error) {
	find := func() (deployment map[string]any, id, url string, live bool, err error) {
		deployment, found, err := FindTargetDeployment(ctx, client, name, agent)
		if err != nil || !found {
			return nil, "", "", false, err
		}
		id, url, live, err = liveDeployment(ctx, client, deployment)
		return deployment, id, url, live, err
	}
	deployment, id, url, live, err := find()
	if err != nil {
		if !asJSON {
			logStepFailed(out, "Could not reach LangSmith")
		}
		return "", "", err
	}
	switch {
	case deployment == nil:
		if !asJSON {
			logStep(out, fmt.Sprintf("No Agent Server named '%s'", name))
		}
		return "", "", fmt.Errorf("Channel setup needs an initial deployment of the agent, and there is no Agent Server named '%s' yet. Run `mda deploy` first; it sets the channels up once the Agent Server is live.", name)
	case !asJSON:
		found, ok := deployment["id"].(string)
		if !ok {
			found = name
		}
		logStep(out, "Found Agent Server "+found)
	}
	if !live {
		return "", "", fmt.Errorf("Channel setup needs an initial deployment of the agent, and Agent Server '%s' has not finished its first build. Run `mda channels setup` again once it is live.", name)
	}
	return id, url, nil
}

func showChannelStatuses(out io.Writer, statuses []channelStatusResult) {
	for _, status := range statuses {
		showChannelStatus(out, status)
	}
}

func showChannelStatus(out io.Writer, result channelStatusResult) {
	label := result.kind.Label()
	switch {
	case result.err != nil:
		logError(out, fmt.Sprintf("%s · could not check: %v", label, result.err))
	case result.status.state == channelStateReady:
		logSuccess(out, label+" · set up")
	case result.status.state == channelStateNoApp:
		logInfo(out, label+" · handles no events, so it needs no app")
	default:
		logWarning(out, fmt.Sprintf("%s · not set up\n%s", label, result.status.needs))
	}
}

func allChannelsSettled(statuses []channelStatusResult) bool {
	for _, status := range statuses {
		if !status.isSettled() {
			return false
		}
	}
	return true
}

// channelSetupCompletion is nil only when every channel is set up, so the
// command works as a precheck.
func channelSetupCompletion(statuses []channelStatusResult) error {
	if allChannelsSettled(statuses) {
		return nil
	}
	return errChannelsNotSetUp
}

// finishChannelSetup closes the session, saying next when a channel is left to
// set up.
func finishChannelSetup(out io.Writer, statuses []channelStatusResult, next string) error {
	completion := channelSetupCompletion(statuses)
	if completion == nil {
		outro(out, "Every channel is set up.")
	} else {
		outroCancel(out, next)
	}
	return completion
}

// mergeChannelStatuses is statuses, with the channels checked again after
// setup taken from after.
func mergeChannelStatuses(statuses, after []channelStatusResult) []channelStatusResult {
	for _, status := range after {
		for index := range statuses {
			if statuses[index].kind == status.kind {
				statuses[index] = status
				break
			}
		}
	}
	return statuses
}

// channelDeployBlocker is what would stop `mda deploy` without a terminal, as
// in CI, before it uploads anything: deploy checks the same, but only once it
// has started. Checked as without a terminal even in one, so a check on a
// laptop says what a deploy in CI would hit.
func channelDeployBlocker(ctx context.Context, setup *channelSetup, client *Client, deploymentID, agentServerURL string, env Env) *string {
	err := setup.preflight(ctx, client, deploymentID, agentServerURL, env, false)
	if err == nil {
		return nil
	}
	message := err.Error()
	return &message
}

// chooseChannels asks which channels to set up, offering the unsettled ones
// first. With one channel there is nothing to choose.
func chooseChannels(term *Terminal, statuses []channelStatusResult) ([]ChannelKind, error) {
	if len(statuses) == 1 {
		return []ChannelKind{statuses[0].kind}, nil
	}
	options := make([]selectOption, 0, len(statuses))
	for _, status := range statuses {
		hint := "not set up"
		if status.isSettled() {
			hint = "set up"
		}
		options = append(options, selectOption{label: status.kind.Label(), hint: hint})
	}
	initial := initialChannelSelection(statuses)
	var initialIndexes []int
	for index, status := range statuses {
		if slices.Contains(initial, status.kind) {
			initialIndexes = append(initialIndexes, index)
		}
	}
	chosen, err := term.selectMany("Which channels do you want to set up?", options, initialIndexes)
	if err != nil {
		if IsCancellation(err) {
			return nil, err
		}
		return nil, fmt.Errorf("failed to choose the channels to set up: %w", err)
	}
	kinds := make([]ChannelKind, 0, len(chosen))
	for _, index := range chosen {
		kinds = append(kinds, statuses[index].kind)
	}
	return kinds, nil
}

// initialChannelSelection is the channels the prompt starts with: the
// unsettled ones, or all of them when every channel is set up.
func initialChannelSelection(statuses []channelStatusResult) []ChannelKind {
	var unsettled, all []ChannelKind
	for _, status := range statuses {
		all = append(all, status.kind)
		if !status.isSettled() {
			unsettled = append(unsettled, status.kind)
		}
	}
	if len(unsettled) == 0 {
		return all
	}
	return unsettled
}

// channelStatusReport is what `mda channels setup --json` prints.
type channelStatusReport struct {
	Deployment channelDeploymentReport `json:"deployment"`
	// Ready is whether every channel is set up; the command fails otherwise.
	Ready    bool            `json:"ready"`
	Channels []channelReport `json:"channels"`
	// DeployBlocker is what would stop `mda deploy` without a terminal before
	// it uploads anything, when a channel is not set up.
	DeployBlocker *string `json:"deploy_blocker"`
}

type channelDeploymentReport struct {
	Name string `json:"name"`
	// ID is absent when the project has no channels, so no deployment was
	// looked up.
	ID string `json:"id,omitempty"`
}

type channelReport struct {
	// Channel is slack, github or linear, as `mda channels setup <channel>`
	// takes it.
	Channel string `json:"channel"`
	// Status is ready, no_app (it handles no events), needs_setup, or error
	// when its setup could not be checked.
	Status string `json:"status"`
	// Experimental is whether the channel may still change in a minor release.
	Experimental bool `json:"experimental"`
	// Message is what is left to do, or why the check failed.
	Message *string `json:"message,omitempty"`
}

func newChannelStatusReport(name, deploymentID string, statuses []channelStatusResult, deployBlocker *string) channelStatusReport {
	channels := make([]channelReport, 0, len(statuses))
	for _, result := range statuses {
		report := channelReport{Channel: result.kind.Command(), Experimental: result.kind.IsExperimental()}
		switch {
		case result.err != nil:
			message := result.err.Error()
			report.Status, report.Message = "error", &message
		case result.status.state == channelStateReady:
			report.Status = "ready"
		case result.status.state == channelStateNoApp:
			report.Status = "no_app"
		default:
			message := result.status.needs
			report.Status, report.Message = "needs_setup", &message
		}
		channels = append(channels, report)
	}
	return channelStatusReport{
		Deployment:    channelDeploymentReport{Name: name, ID: deploymentID},
		Ready:         allChannelsSettled(statuses),
		Channels:      channels,
		DeployBlocker: deployBlocker,
	}
}

func printChannelStatusReport(out io.Writer, report channelStatusReport) error {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return fmt.Errorf("failed to write the channel status to stdout: %w", err)
	}
	if _, err := out.Write(buffer.Bytes()); err != nil && !isBrokenPipe(err) {
		return fmt.Errorf("failed to write the channel status to stdout: %w", err)
	}
	return nil
}
