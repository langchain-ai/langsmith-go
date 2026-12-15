package mda

// Port of crates/mda/src/init/mod.rs and of `run_init` in cli.rs: creation of
// new Managed Deep Agent projects.
//
// Expands local starter templates into the chosen authoring language, shaped
// by whatever the Blueprint carries (its types are in init_blueprint.go). See
// init_scaffold.go.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// CodingAgentPrompt is the prompt passed to a coding agent or shown for the
// user to copy.
const CodingAgentPrompt = "Build out my agent using the managed-deep-agents skill:\nnpx skills add langchain-ai/langchain-skills --skill managed-deep-agents --yes\n\nIf npx isn't installed, use the skill directly from:\nhttps://github.com/langchain-ai/langchain-skills/blob/main/config/skills/managed-deep-agents/SKILL.md"

// InitOptions is one `mda init` invocation.
type InitOptions struct {
	// Cwd is the directory the project is created in.
	Cwd string
	// Name is the new project directory; nil asks for it.
	Name *string
	// Language is `--language`; nil takes the launcher's (MDA_INSTALL_CHANNEL)
	// or asks.
	Language *Language
	// Interactive offers a coding-agent handoff after scaffolding.
	Interactive bool
	// Instructions is the system prompt to write; nil reads InstructionsFile.
	Instructions *string
	// InstructionsFile is a file holding the system prompt, "-" for Stdin, or
	// nil.
	InstructionsFile *string
	// Memory is the durable memory to declare; nil declares none.
	Memory *MemoryChoice
	// Model is the model the agent runs on; nil is the starter's.
	Model *string
	// NoSandbox leaves out the managed sandbox declaration.
	NoSandbox bool
	// Channels are the messaging channels to scaffold.
	Channels []ChannelKind
	// Fleet, when set, exports a Fleet agent into the project instead.
	Fleet *FleetExportSource

	Terminal *Terminal
	// Stdin is where `--instructions-file -` reads from.
	Stdin io.Reader
	// Stdout receives a raw coding-agent prompt.
	Stdout io.Writer
}

// RunInit runs `mda init`.
func RunInit(ctx context.Context, opts InitOptions) error {
	out := opts.Terminal.Stderr
	language, languageKnown, err := initLanguage(opts.Language)
	if err != nil {
		return err
	}
	promptsForName := opts.Name == nil
	if !promptsForName {
		if err := ValidateProjectTarget(opts.Cwd, *opts.Name); err != nil {
			return err
		}
	}
	if opts.Interactive {
		if err := RequireTerminal(opts.Terminal); err != nil {
			return err
		}
	}
	if promptsForName && !HasTerminal(opts.Terminal) {
		return userInput("project name is required without a terminal; run `mda init <name>` instead")
	}
	if !languageKnown && !HasTerminal(opts.Terminal) {
		return userInput("choose a language with --language typescript or --language python")
	}
	// The session opens once, before the first thing shown.
	begun := false
	begin := func() {
		if !begun {
			initBegin(out)
			begun = true
		}
	}
	var name string
	if promptsForName {
		begin()
		if name, err = promptProjectName(opts.Terminal, opts.Cwd); err != nil {
			return err
		}
	} else {
		name = *opts.Name
	}
	if !languageKnown {
		begin()
		if language, err = promptLanguage(opts.Terminal); err != nil {
			return err
		}
	}
	if opts.Fleet != nil {
		begin()
		return RunFleetExport(ctx, opts.Terminal, opts.Stdout, opts.Cwd, name, language, *opts.Fleet)
	}
	blueprint := NewBlueprint(name, language)
	if blueprint.Instructions, err = initInstructions(opts.Instructions, opts.InstructionsFile, opts.Stdin); err != nil {
		return err
	}
	blueprint.Memory = opts.Memory
	blueprint.Model = opts.Model
	blueprint.Sandbox = !opts.NoSandbox
	for _, kind := range opts.Channels {
		blueprint.Channels = append(blueprint.Channels, DefaultInitChannel(kind))
	}
	begin()
	summary, err := InitProject(opts.Cwd, &blueprint)
	if err != nil {
		return err
	}
	WarnExperimental(out, opts.Channels)
	if !opts.Interactive {
		return showNonInteractiveNextSteps(out, summary.Root, language)
	}
	if err := showInteractiveCreated(out, summary.Root); err != nil {
		return err
	}
	outcome, err := OfferHandoff(ctx, opts.Terminal, opts.Stdout, summary.Root, CodingAgentPrompt, false)
	if err != nil {
		return err
	}
	if outcome == HandoffPromptShown {
		if err := showHandoffContinuation(out); err != nil {
			return err
		}
	}
	if shouldShowDeploySteps(outcome) {
		return showDeploySteps(out, summary.Root, language)
	}
	return nil
}

// shouldShowDeploySteps reports whether the person is left without a coding
// agent running, and so needs the commands spelled out.
func shouldShowDeploySteps(outcome HandoffOutcome) bool {
	return outcome == HandoffPromptShown || outcome == HandoffCancelled
}

// initLanguage is the authoring language when the command line or a launcher
// fixes it: `--language`, else the launcher's install channel
// (MDA_INSTALL_CHANNEL: npm creates TypeScript, PyPI creates Python). It
// reports false when neither names one.
func initLanguage(flag *Language) (Language, bool, error) {
	if flag != nil {
		return *flag, true, nil
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return 0, false, err
	}
	if installation.Channel() == ChannelNone {
		return 0, false, nil
	}
	return installation.Channel().language(), true, nil
}

// ParseInitLanguage reads a `--language` value.
func ParseInitLanguage(value string) (Language, error) {
	switch value {
	case "typescript", "ts":
		return TypeScript, nil
	case "python", "py":
		return Python, nil
	}
	return 0, fmt.Errorf("invalid value '%s' for '--language <LANGUAGE>' [possible values: typescript, python]", value)
}

// promptLanguage asks which language to create the project in.
func promptLanguage(term *Terminal) (Language, error) {
	index, err := term.selectOne("Which language?", []selectOption{{label: "TypeScript"}, {label: "Python"}})
	if err != nil {
		if errors.Is(err, errCancelled) {
			return 0, err
		}
		return 0, fmt.Errorf("failed to read the language: %w", err)
	}
	if index == 1 {
		return Python, nil
	}
	return TypeScript, nil
}

// initInstructions is the system prompt for a new project, whether it was
// typed at the shell, read out of a file, or piped in.
//
// A prompt long enough to be worth writing is long enough to be awkward to
// quote, so the file form exists for anything past a sentence, and `-` reads
// stdin so it can come from a heredoc or another command.
func initInstructions(text, file *string, stdin io.Reader) (*string, error) {
	if text != nil || file == nil {
		return text, nil
	}
	if *file == "-" {
		piped, err := io.ReadAll(stdin)
		if err == nil && !utf8.Valid(piped) {
			err = errors.New("stream did not contain valid UTF-8")
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read instructions from stdin: %w", err)
		}
		contents := string(piped)
		return &contents, nil
	}
	read, err := os.ReadFile(*file)
	if err == nil && !utf8.Valid(read) {
		err = errors.New("stream did not contain valid UTF-8")
	}
	if err != nil {
		return nil, userInput("failed to read instructions from %s: %w", *file, pathErrorCause(err))
	}
	contents := string(read)
	return &contents, nil
}

// initBegin starts the init presentation before collecting or validating
// input.
func initBegin(out io.Writer) {
	showWordmarkIntro(out)
}

// promptProjectName asks for the project name before scaffolding when
// `mda init` omits it, until it gets one that can be created. Closing the
// prompt returns errCancelled.
func promptProjectName(term *Terminal, cwd string) (string, error) {
	for {
		fmt.Fprint(term.Stderr, "Name your agent: ")
		answer, err := term.readLine()
		if err != nil {
			if errors.Is(err, errCancelled) {
				return "", err
			}
			return "", fmt.Errorf("failed to read the agent name: %w", err)
		}
		name, err := normalizePromptedProjectName(cwd, answer)
		if err == nil {
			return name, nil
		}
		fmt.Fprintln(term.Stderr, err)
	}
}

func normalizePromptedProjectName(cwd, name string) (string, error) {
	name = strings.TrimSpace(name)
	if err := validateProjectName(name); err != nil {
		return "", err
	}
	dir := rustPathJoin(cwd, name)
	if pathExists(dir) {
		return "", fmt.Errorf("destination %s already exists; choose another name", dir)
	}
	return name, nil
}

// ValidateProjectTarget validates the project target without creating files
// or rendering the init UI.
func ValidateProjectTarget(cwd, name string) error {
	_, _, err := validatedProjectTarget(cwd, name)
	return err
}

func validatedProjectTarget(cwd, name string) (dir, projectName string, err error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", errors.New("project name must not be empty")
	}
	dir = rustPathJoin(cwd, name)
	if pathExists(dir) {
		return "", "", fmt.Errorf("destination %s already exists; remove it or run `mda init` with another name", dir)
	}
	projectName, err = projectNameFromPath(dir, name)
	if err != nil {
		return "", "", err
	}
	if err := validateProjectName(projectName); err != nil {
		return "", "", err
	}
	return dir, projectName, nil
}

// InitProject initialises a new Managed Deep Agent project under cwd.
func InitProject(cwd string, blueprint *Blueprint) (InitSummary, error) {
	dir, projectName, err := validatedProjectTarget(cwd, blueprint.Name)
	if err != nil {
		return InitSummary{}, err
	}
	// CREDENTIAL-FLOW: the Rust CLI looks for LANGSMITH_API_KEY (or a retired
	// alias) in the shell here, says so, and seeds the new `.env` with it.
	// This CLI writes no credential into a file: the `.env` line stays empty.
	summary, err := scaffold(dir, projectName, blueprint)
	if err != nil {
		return InitSummary{}, err
	}
	if err := addRequestedChannels(&summary, blueprint); err != nil {
		return InitSummary{}, err
	}
	return summary, nil
}

func addRequestedChannels(summary *InitSummary, blueprint *Blueprint) error {
	// One file per channel type; the first entry of a type wins.
	var added []ChannelKind
	for _, channel := range blueprint.Channels {
		seen := false
		for _, kind := range added {
			seen = seen || kind == channel.Kind
		}
		if seen {
			continue
		}
		relative, err := InitChannelFile(summary.Root, channel)
		if err != nil {
			return err
		}
		summary.Files = append(summary.Files, rustPathJoin(summary.Root, relative))
		added = append(added, channel.Kind)
	}
	return nil
}

// showInteractiveCreated shows the Clack-style creation message used by
// interactive init.
func showInteractiveCreated(out io.Writer, projectRoot string) error {
	projectName, err := projectDirectoryName(projectRoot)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintln(out, createdLine(projectName, colorsEnabled(out))); err != nil {
		return fmt.Errorf("failed to report the created agent: %w", err)
	}
	return nil
}

func createdLine(projectName string, colors bool) string {
	return styled(colors, styleSupporting, "│  Created "+projectName+"/\n│")
}

func handoffContinuationLine(colors bool) string {
	return styled(colors, styleSupporting, "│") + "\n"
}

// showHandoffContinuation continues the Clack flow after displaying a raw
// coding-agent prompt.
func showHandoffContinuation(out io.Writer) error {
	if _, err := io.WriteString(out, handoffContinuationLine(colorsEnabled(out))); err != nil {
		return fmt.Errorf("failed to continue the coding-agent handoff: %w", err)
	}
	return nil
}

// showNonInteractiveNextSteps shows deterministic next steps after
// non-interactive project creation.
func showNonInteractiveNextSteps(out io.Writer, projectRoot string, language Language) error {
	projectName, err := projectDirectoryName(projectRoot)
	if err != nil {
		return err
	}
	if err := showInteractiveCreated(out, projectRoot); err != nil {
		return err
	}
	colors := colorsEnabled(out)
	before, err := renderSequence([]SequenceItem{
		Section("Get started", "Docs: "+quickstartDocsURL(language)),
		Section("Run locally", "cd "+projectName, installCommand(language), "mda dev"),
	}, false, colors)
	if err != nil {
		return err
	}
	after, err := renderSequence([]SequenceItem{
		Section("Deploy when ready", "cd "+projectName, installCommand(language), "mda deploy"),
	}, false, colors)
	if err != nil {
		return err
	}
	// renderSequence closes what it renders: the sections before the note end
	// on a corner and a blank line, where an open sequence has a bar.
	bar := styled(colors, styleSupporting, "│")
	corner := styled(colors, styleSupporting, "└")
	before = strings.TrimSuffix(before, "\n")
	if cut := strings.LastIndex(before, corner); cut >= 0 {
		before = before[:cut] + bar + before[cut+len(corner):]
	}
	note := renderAgentNote("Use a coding agent to build your agent. Give it this prompt:", CodingAgentPrompt, colors, terminalWidth(out))
	if _, err := io.WriteString(out, before+bar+"  \n"+note+after); err != nil {
		return fmt.Errorf("failed to show CLI output: %w", err)
	}
	return nil
}

// renderAgentNote is a boxed note inside a guidance sequence, with more of
// the sequence after it: cliclack's note under the sequence's own symbol and
// colors, its text wrapped to the terminal.
func renderAgentNote(title, body string, colors bool, width int) string {
	dim := func(text string) string { return styled(colors, styleSupporting, text) }
	titleLines := termwrap(title, width-7)
	message := append([]string{""}, termwrap(body, width-6)...)
	lastTitle := titleLines[len(titleLines)-1]
	headerWidth := utf8.RuneCountInString(lastTitle) + 3
	boxWidth := headerWidth
	for _, line := range message {
		boxWidth = max(boxWidth, utf8.RuneCountInString(line)+2)
	}
	// The title is styled once and then wrapped, so a wrapped title carries
	// one style across its lines.
	styledTitle := strings.Split(dim(strings.Join(titleLines, "\n")), "\n")
	var rendered strings.Builder
	for index, line := range styledTitle[:len(styledTitle)-1] {
		symbol := "│"
		if index == 0 {
			symbol = "├"
		}
		fmt.Fprintf(&rendered, "%s  %s\n", dim(symbol), line)
	}
	symbol := "├"
	if len(titleLines) > 1 {
		symbol = "│"
	}
	fmt.Fprintf(&rendered, "%s  %s %s%s\n", dim(symbol), styledTitle[len(styledTitle)-1],
		dim(strings.Repeat("─", 2+boxWidth-headerWidth)), dim("╮"))
	for _, line := range message {
		fmt.Fprintf(&rendered, "%s  %s%s%s\n", dim("│"), dim(line),
			strings.Repeat(" ", boxWidth-utf8.RuneCountInString(line)), dim("│"))
	}
	rendered.WriteString(dim("├" + strings.Repeat("─", boxWidth+2) + "╯\n" + dim("│") + "\n"))
	return rendered.String()
}

// showDeploySteps shows the commands for deploying a scaffold after a
// non-agent handoff.
func showDeploySteps(out io.Writer, projectRoot string, language Language) error {
	projectName, err := projectDirectoryName(projectRoot)
	if err != nil {
		return err
	}
	return ContinueSequence(out, []SequenceItem{
		Section("Deploy when ready", "cd "+projectName, installCommand(language), "mda deploy"),
	})
}

func projectDirectoryName(projectRoot string) (string, error) {
	name, ok := rustFileName(projectRoot)
	if !ok {
		return "", errors.New("created project path has no directory name")
	}
	return name, nil
}

// projectNameFromPath derives the package/project name written into manifests
// from the target directory rather than the raw CLI argument. This keeps
// `mda init ./my-agent` from writing invalid package names such as
// `"./my-agent"`.
func projectNameFromPath(dir, original string) (string, error) {
	if name, ok := rustFileName(dir); ok {
		if name = strings.TrimSpace(name); name != "" {
			return name, nil
		}
	}
	return "", fmt.Errorf("project name %s must include a directory name", rustDebug(original))
}

// quickstartDocsURL is the quickstart docs for the project's language.
func quickstartDocsURL(language Language) string {
	if language == Python {
		return "https://docs.langchain.com/langsmith/python/managed-deep-agents-quickstart"
	}
	return "https://docs.langchain.com/langsmith/javascript/managed-deep-agents-quickstart"
}

// installCommand is the command to install the project's dependencies.
func installCommand(language Language) string {
	if language == Python {
		return "uv sync"
	}
	return "npm install"
}

// rustPathJoin joins path onto base the way Rust's Path::join does: an
// absolute path replaces base, and nothing is cleaned, so the result reads as
// the person typed it (`<cwd>/./my-agent`).
func rustPathJoin(base, path string) string {
	if filepath.IsAbs(path) || base == "" {
		return path
	}
	if os.IsPathSeparator(base[len(base)-1]) {
		return base + path
	}
	return base + string(filepath.Separator) + path
}

// rustFileName is the final component of path the way Rust's Path::file_name
// reads it: trailing separators and `.` components are skipped, and a path
// that ends in `..` or has no component has none.
func rustFileName(path string) (string, bool) {
	rest := path[len(filepath.VolumeName(path)):]
	for {
		rest = strings.TrimRightFunc(rest, func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) })
		cut := strings.LastIndexFunc(rest, func(r rune) bool { return r < utf8.RuneSelf && os.IsPathSeparator(uint8(r)) })
		last := rest[cut+1:]
		switch {
		case last == "" || last == "..":
			return "", false
		case last == "." && cut >= 0:
			rest = rest[:cut]
		case last == ".":
			return "", false
		default:
			return last, true
		}
	}
}

func pathExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
