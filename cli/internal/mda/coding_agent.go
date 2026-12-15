package mda

// Port of crates/mda/src/coding_agent.rs: coding-agent discovery and handoff
// for MDA authoring workflows.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type codingAgent int

const (
	codingAgentDeepAgentsCode codingAgent = iota
	codingAgentClaude
	codingAgentCodex
	codingAgentCursor
	codingAgentDroid
	codingAgentGemini
	codingAgentOpenCode
	codingAgentPi
)

// codingAgents is the allowlist, in the order the picker shows it.
var codingAgents = [...]codingAgent{
	codingAgentDeepAgentsCode,
	codingAgentClaude,
	codingAgentCodex,
	codingAgentCursor,
	codingAgentDroid,
	codingAgentGemini,
	codingAgentOpenCode,
	codingAgentPi,
}

var windowsExecutableExtensions = [...]string{".COM", ".EXE", ".BAT", ".CMD"}

const (
	deepAgentsCodeInstallCommand  = "curl -LsSf https://langch.in/dcode | bash"
	deepAgentsCodeWindowsGuidance = "Deep Agents Code requires WSL on Windows. Run the install command above inside WSL."
	handoffHeading                = "Handoff to a coding agent"
	handoffExitLabel              = "Exit"
)

func (a codingAgent) command() string {
	switch a {
	case codingAgentDeepAgentsCode:
		return "dcode"
	case codingAgentClaude:
		return "claude"
	case codingAgentCodex:
		return "codex"
	case codingAgentCursor:
		return "cursor-agent"
	case codingAgentDroid:
		return "droid"
	case codingAgentGemini:
		return "gemini"
	case codingAgentOpenCode:
		return "opencode"
	default:
		return "pi"
	}
}

func (a codingAgent) label() string {
	switch a {
	case codingAgentDeepAgentsCode:
		return "Deep Agents Code"
	case codingAgentClaude:
		return "Claude Code"
	case codingAgentCodex:
		return "Codex"
	case codingAgentCursor:
		return "Cursor"
	case codingAgentDroid:
		return "Droid"
	case codingAgentGemini:
		return "Gemini CLI"
	case codingAgentOpenCode:
		return "opencode"
	default:
		return "Pi"
	}
}

// agentOption is a coding agent the picker offers. Deep Agents Code is offered
// whether or not it is installed; picking it uninstalled offers to install it.
type agentOption struct {
	agent     codingAgent
	installed bool
}

func (o agentOption) label() string { return o.agent.label() }

type handoffChoiceKind int

const (
	handoffChoiceAgent handoffChoiceKind = iota
	handoffChoiceViewRawPrompt
	handoffChoiceExit
)

// handoffChoice is one line of the picker; option is set for an agent.
type handoffChoice struct {
	kind   handoffChoiceKind
	option agentOption
}

func (c handoffChoice) label() string {
	switch c.kind {
	case handoffChoiceAgent:
		return c.option.label()
	case handoffChoiceViewRawPrompt:
		return "View raw prompt"
	default:
		return handoffExitLabel
	}
}

func handoffChoices(options []agentOption) []handoffChoice {
	choices := make([]handoffChoice, 0, len(options)+2)
	for _, option := range options {
		choices = append(choices, handoffChoice{kind: handoffChoiceAgent, option: option})
	}
	return append(choices, handoffChoice{kind: handoffChoiceViewRawPrompt}, handoffChoice{kind: handoffChoiceExit})
}

type installChoice int

const (
	installChoiceInstall installChoice = iota
	installChoiceGoBack
)

var deepAgentsCodeInstallChoices = [...]installChoice{installChoiceInstall, installChoiceGoBack}

func (c installChoice) label() string {
	if c == installChoiceInstall {
		return "Install"
	}
	return "Go back"
}

func (c installChoice) hint() string {
	if c == installChoiceInstall {
		return "Esc to cancel"
	}
	return ""
}

// commandPlan is a program and its arguments, run without a shell unless the
// program is one.
type commandPlan struct {
	program string
	args    []string
}

// installerAction is what installing Deep Agents Code takes on this platform:
// a command to run, or guidance when it cannot be installed here (run is nil).
type installerAction struct {
	run      *commandPlan
	guidance string
}

type installFlowKind int

const (
	installFlowReturnToSelector installFlowKind = iota
	installFlowRequiresWSL
	installFlowStarted
	installFlowInstalledNeedsRestart
)

// installFlowOutcome is how an install offer ended; guidance is set for
// installFlowRequiresWSL.
type installFlowOutcome struct {
	kind     installFlowKind
	guidance string
}

func deepAgentsCodeInstallerAction(nativeWindows bool) installerAction {
	if nativeWindows {
		return installerAction{guidance: deepAgentsCodeWindowsGuidance}
	}
	return installerAction{run: &commandPlan{
		program: "/bin/sh",
		args:    []string{"-c", deepAgentsCodeInstallCommand},
	}}
}

// normalizeInstallChoice turns a closed or interrupted prompt into no choice,
// which returns to the agent picker.
func normalizeInstallChoice(choice installChoice, err error) (*installChoice, error) {
	if err == nil {
		return &choice, nil
	}
	if errors.Is(err, errCancelled) {
		return nil, nil
	}
	return nil, err
}

// executableNames is the file names a command can have on PATH: itself, or on
// native Windows one per PATHEXT extension.
func executableNames(command string, nativeWindows bool, pathExt *string) []string {
	if !nativeWindows {
		return []string{command}
	}
	var extensions []string
	if pathExt != nil {
		for _, extension := range strings.Split(*pathExt, ";") {
			if extension != "" {
				extensions = append(extensions, extension)
			}
		}
	}
	if len(extensions) == 0 {
		extensions = windowsExecutableExtensions[:]
	}
	names := make([]string, 0, len(extensions))
	for _, extension := range extensions {
		names = append(names, command+extension)
	}
	return names
}

// isWindowsCommandShim reports whether executable is a .cmd or .bat file on
// native Windows, which only cmd.exe can run.
func isWindowsCommandShim(executable string, nativeWindows bool) bool {
	if !nativeWindows {
		return false
	}
	// A name is taken from the last separator of either kind, so a Windows
	// path is read the same on every host.
	name := executable[strings.LastIndexAny(executable, `/\`)+1:]
	dot := strings.LastIndex(name, ".")
	if dot <= 0 {
		return false
	}
	extension := name[dot+1:]
	return strings.EqualFold(extension, "cmd") || strings.EqualFold(extension, "bat")
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	// Windows has no execute permission bits.
	return runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0
}

// resolveAgentInForPlatform finds agent in the absolute directories of path
// and returns its resolved location. A Deep Agents Code command shim does not
// count: Deep Agents Code runs only inside WSL on Windows.
func resolveAgentInForPlatform(agent codingAgent, path *string, nativeWindows bool, pathExt *string) (string, bool) {
	if path == nil || *path == "" {
		return "", false
	}
	for _, directory := range filepath.SplitList(*path) {
		if directory == "" || !filepath.IsAbs(directory) {
			continue
		}
		for _, executable := range executableNames(agent.command(), nativeWindows, pathExt) {
			candidate := filepath.Join(directory, executable)
			if agent == codingAgentDeepAgentsCode && isWindowsCommandShim(candidate, nativeWindows) {
				continue
			}
			if isExecutableFile(candidate) {
				resolved, err := filepath.EvalSymlinks(candidate)
				if err != nil {
					return "", false
				}
				return resolved, true
			}
		}
	}
	return "", false
}

func resolveAgentIn(agent codingAgent, path *string) (string, bool) {
	return resolveAgentInForPlatform(agent, path, runtime.GOOS == "windows", lookupEnv("PATHEXT"))
}

func agentOptionsInForPlatform(path *string, nativeWindows bool, pathExt *string) []agentOption {
	var options []agentOption
	for _, agent := range codingAgents {
		_, installed := resolveAgentInForPlatform(agent, path, nativeWindows, pathExt)
		if agent == codingAgentDeepAgentsCode || installed {
			options = append(options, agentOption{agent: agent, installed: installed})
		}
	}
	return options
}

func agentOptionsIn(path *string) []agentOption {
	return agentOptionsInForPlatform(path, runtime.GOOS == "windows", lookupEnv("PATHEXT"))
}

// lookupEnv is the variable's value, nil when it is not set.
func lookupEnv(name string) *string {
	value, ok := os.LookupEnv(name)
	if !ok {
		return nil
	}
	return &value
}

// promptArgs is how each agent takes an opening prompt and stays interactive.
func promptArgs(agent codingAgent, prompt string) []string {
	switch agent {
	case codingAgentDeepAgentsCode:
		return []string{"-m", prompt}
	case codingAgentGemini:
		return []string{"-i", prompt}
	case codingAgentOpenCode:
		return []string{"--prompt", prompt}
	default:
		return []string{prompt}
	}
}

// HandoffOutcome is why an interactive coding-agent handoff did or did not
// start.
type HandoffOutcome int

const (
	// HandoffStarted: the selected coding agent ran and exited successfully.
	HandoffStarted HandoffOutcome = iota
	// HandoffInstalledNeedsRestart: Deep Agents Code was installed, but the
	// current PATH needs a shell restart.
	HandoffInstalledNeedsRestart
	// HandoffPromptShown: the exact onboarding prompt was printed to standard
	// output.
	HandoffPromptShown
	// HandoffCancelled: the user selected Exit or cancelled the selection
	// prompt.
	HandoffCancelled
)

// spawnPlan is the command that opens an agent, and whether it carries the
// prompt.
type spawnPlan struct {
	command      commandPlan
	promptSeeded bool
}

// planSpawn is the command that opens agent. A Windows command shim is run by
// cmd.exe and never receives the prompt, which cmd.exe would interpret.
func planSpawn(agent codingAgent, executable, prompt string, windows bool) (spawnPlan, error) {
	if isWindowsCommandShim(executable, windows) {
		if agent == codingAgentDeepAgentsCode {
			return spawnPlan{}, errors.New("Deep Agents Code requires WSL on Windows")
		}
		return spawnPlan{
			command: commandPlan{
				program: "cmd.exe",
				args:    []string{"/D", "/S", "/C", `"` + executable + `"`},
			},
			promptSeeded: false,
		}, nil
	}
	return spawnPlan{
		command:      commandPlan{program: executable, args: promptArgs(agent, prompt)},
		promptSeeded: true,
	}, nil
}

// inheritingCommand is plan as a child that shares this process's terminal,
// environment and process group.
func inheritingCommand(plan commandPlan) *exec.Cmd {
	// No context: cancelling one kills the child, and an agent killed while it
	// owns the terminal leaves it in raw mode.
	child := exec.Command(plan.program, plan.args...)
	child.Stdin, child.Stdout, child.Stderr = os.Stdin, os.Stdout, os.Stderr
	return child
}

// spawnCodingAgentAt opens agent in cwd and waits for it to exit. The child
// owns the terminal, so the fallback text when the prompt cannot be passed is
// plain.
func spawnCodingAgentAt(ctx context.Context, stderr io.Writer, agent codingAgent, executable, cwd, prompt string) error {
	plan, err := planSpawn(agent, executable, prompt, runtime.GOOS == "windows")
	if err != nil {
		return err
	}
	if !plan.promptSeeded {
		fmt.Fprintf(stderr, "Could not seed %s automatically. Paste this prompt after it opens:\n\n%s\n", agent.label(), prompt)
	}

	// Listening so a Ctrl-C the agent lets through returns here instead of
	// ending this process mid-wait, which would skip the caller's reporting.
	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	child := inheritingCommand(plan.command)
	child.Dir = cwd
	if err := child.Start(); err != nil {
		return fmt.Errorf("failed to open %s: %w", agent.label(), err)
	}
	return waitForCodingAgent(child, agent, cwd, interrupt)
}

// waitForCodingAgent waits for an agent that owns the terminal.
//
// The agent stays in the foreground process group, which it needs to read the
// terminal, and is never killed, which would leave the terminal in raw mode. A
// nonzero status after the user quit is the agent shutting down, not a failure
// of its own.
func waitForCodingAgent(child *exec.Cmd, agent codingAgent, cwd string, interrupt *Interrupt) error {
	err := child.Wait()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return fmt.Errorf("failed while waiting for %s: %w", agent.label(), err)
	}
	if err == nil || interrupt.Requested() {
		return nil
	}
	return fmt.Errorf("%s exited unsuccessfully in %s", agent.label(), cwd)
}

func chooseDeepAgentsCodeInstall(term *Terminal) (*installChoice, error) {
	showNote(term.Stderr, "Install Deep Agents Code", deepAgentsCodeInstallCommand)
	options := make([]selectOption, 0, len(deepAgentsCodeInstallChoices))
	for _, item := range deepAgentsCodeInstallChoices {
		options = append(options, selectOption{label: item.label(), hint: item.hint()})
	}
	index, err := term.selectOne("Continue with installation?", options)
	var picked installChoice
	if err == nil {
		picked = deepAgentsCodeInstallChoices[index]
	}
	choice, err := normalizeInstallChoice(picked, err)
	if err != nil {
		return nil, fmt.Errorf("failed to choose whether to install Deep Agents Code: %w", err)
	}
	return choice, nil
}

// runInstaller runs the installer on this process's terminal, with the
// environment it was started with.
func runInstaller(plan commandPlan) error {
	err := inheritingCommand(plan).Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return fmt.Errorf("Deep Agents Code installer exited unsuccessfully (%s)", exitStatusText(exit.ProcessState))
	}
	if err != nil {
		return fmt.Errorf("failed to start the Deep Agents Code installer: %w", err)
	}
	return nil
}

// runInstallFlow installs Deep Agents Code when the user chose to, then opens
// it if this process's PATH now finds it.
func runInstallFlow(
	choice *installChoice,
	action installerAction,
	runner func(commandPlan) error,
	resolver func() (string, bool),
	launcher func(executable string) error,
) (installFlowOutcome, error) {
	if choice == nil || *choice != installChoiceInstall {
		return installFlowOutcome{kind: installFlowReturnToSelector}, nil
	}
	if action.run == nil {
		return installFlowOutcome{kind: installFlowRequiresWSL, guidance: action.guidance}, nil
	}
	if err := runner(*action.run); err != nil {
		return installFlowOutcome{}, err
	}
	executable, ok := resolver()
	if !ok {
		return installFlowOutcome{kind: installFlowInstalledNeedsRestart}, nil
	}
	if err := launcher(executable); err != nil {
		return installFlowOutcome{}, err
	}
	return installFlowOutcome{kind: installFlowStarted}, nil
}

func installedNeedsRestartNote(cwd, prompt string) (title, body string) {
	return "Deep Agents Code installed",
		fmt.Sprintf("Restart your shell, then continue in the project directory:\n\n%s\n\n"+
			"Run `dcode`. When it opens, paste these instructions:\n\n%s", cwd, prompt)
}

func writeRawPrompt(writer io.Writer, prompt string) error {
	if _, err := io.WriteString(writer, prompt); err != nil {
		return err
	}
	if !strings.HasSuffix(prompt, "\n") {
		if _, err := io.WriteString(writer, "\n"); err != nil {
			return err
		}
	}
	return nil
}

// HasTerminal reports whether standard input and error are both terminals, as
// the handoff picker needs.
func HasTerminal(term *Terminal) bool {
	return isInteractive(term)
}

// RequireTerminal rejects `-i` without a terminal, before any work starts.
func RequireTerminal(term *Terminal) error {
	if HasTerminal(term) {
		return nil
	}
	return errors.New("coding-agent handoff requires a terminal; omit `-i` to disable it")
}

// handoffPlatform is what a handoff takes from the machine it runs on.
type handoffPlatform struct {
	// path is the current PATH, nil when it is not set.
	path func() *string
	// installer is what installing Deep Agents Code takes here.
	installer installerAction
	// runInstaller runs the installer's command.
	runInstaller func(commandPlan) error
}

func hostHandoffPlatform() handoffPlatform {
	return handoffPlatform{
		path:         func() *string { return lookupEnv("PATH") },
		installer:    deepAgentsCodeInstallerAction(runtime.GOOS == "windows"),
		runInstaller: runInstaller,
	}
}

// OfferHandoff offers the installed coding agents, or prints the raw
// onboarding prompt to stdout instead. The agent opens in cwd with prompt.
//
// Callers check RequireTerminal first, before doing any work. complete says
// the handoff is the last thing the command shows; the picker reads the same
// either way.
func OfferHandoff(ctx context.Context, term *Terminal, stdout io.Writer, cwd, prompt string, complete bool) (HandoffOutcome, error) {
	_ = complete
	return offerHandoff(ctx, term, stdout, cwd, prompt, hostHandoffPlatform())
}

func offerHandoff(ctx context.Context, term *Terminal, stdout io.Writer, cwd, prompt string, platform handoffPlatform) (HandoffOutcome, error) {
	for {
		choices := handoffChoices(agentOptionsIn(platform.path()))
		options := make([]selectOption, 0, len(choices))
		for _, item := range choices {
			options = append(options, selectOption{label: item.label()})
		}
		index, err := term.selectOne(handoffHeading, options)
		if errors.Is(err, errCancelled) {
			return HandoffCancelled, nil
		}
		if err != nil {
			return 0, fmt.Errorf("failed to select a coding agent: %w", err)
		}
		var selected agentOption
		switch choice := choices[index]; choice.kind {
		case handoffChoiceAgent:
			selected = choice.option
		case handoffChoiceViewRawPrompt:
			if err := writeRawPrompt(stdout, prompt); err != nil {
				return 0, fmt.Errorf("failed to display the raw onboarding prompt: %w", err)
			}
			return HandoffPromptShown, nil
		default:
			return HandoffCancelled, nil
		}

		if selected.installed {
			executable, ok := resolveAgentIn(selected.agent, platform.path())
			if !ok {
				return 0, fmt.Errorf("%s is no longer available on PATH", selected.agent.label())
			}
			if err := spawnCodingAgentAt(ctx, term.Stderr, selected.agent, executable, cwd, prompt); err != nil {
				return 0, err
			}
			return HandoffStarted, nil
		}

		// Only Deep Agents Code is offered without being installed.
		choice, err := chooseDeepAgentsCodeInstall(term)
		if err != nil {
			return 0, err
		}
		flow, err := runInstallFlow(
			choice,
			platform.installer,
			platform.runInstaller,
			func() (string, bool) { return resolveAgentIn(codingAgentDeepAgentsCode, platform.path()) },
			func(executable string) error {
				return spawnCodingAgentAt(ctx, term.Stderr, codingAgentDeepAgentsCode, executable, cwd, prompt)
			},
		)
		if err != nil {
			return 0, err
		}
		switch flow.kind {
		case installFlowReturnToSelector:
			continue
		case installFlowRequiresWSL:
			showNote(term.Stderr, "WSL required", flow.guidance)
			continue
		case installFlowStarted:
			return HandoffStarted, nil
		default:
			title, body := installedNeedsRestartNote(cwd, prompt)
			showNote(term.Stderr, title, body)
			return HandoffInstalledNeedsRestart, nil
		}
	}
}
