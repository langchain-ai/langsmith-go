package mda

// Port of crates/mda/src/chat/mod.rs: `mda chat`, talking to a Managed Deep
// Agent from the terminal.
//
// This is a client of the Agent Server's runs API, not a channel. Channels are
// provider-authenticated ingress routes that live inside the deployment and
// push one reply out through a transport; a terminal has no such return path
// and wants token streaming and inline interrupt handling instead, which the
// runs API already provides.
//
// The command targets the local `mda dev` server, using the URL and assistant
// id `mda dev` staged into `.mda/dev/.env`, or whatever `--url` names. It
// sends no credentials: `mda dev` runs with `MDA_LOCAL_DEV=1`, which resolves
// headerless callers to the local principal. Deploy never sets that, so a
// deployed Agent Server rejects chat: `--url` reaches a local server or a
// tunnel to one, and nothing else.
//
// Without `--url`, chat reuses a dev server that already answers locally.
// When none does, the Rust CLI starts its own for the session; starting a dev
// server is not ported, so the cmd package hands that case to the packaged
// mda before RunChat is called, and RunChat itself fails when no server
// answers.
//
// Each turn streams one run with `messages-tuple` (tokens and tool calls) and
// `values` (final state). A run that stops on a human-in-the-loop interrupt is
// resumed from a prompt in the same loop, so `interrupt_on` tools can be
// approved or rejected without leaving the terminal.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// defaultLocalAPIURL is where `mda dev` listens when nothing staged a local
// URL.
const defaultLocalAPIURL = "http://localhost:2024"

var chatExitCommands = []string{"/exit", "/quit"}

const chatNewThreadCommand = "/new"

// ChatOptions are the user-facing options for `mda chat`.
type ChatOptions struct {
	// Path is the Managed Deep Agent project.
	Path string
	// URL is the local Agent Server URL (--url), "" for the local dev server.
	URL string
	// Assistant is the assistant (graph) id. It defaults to what `mda dev`
	// staged, then the authored agent name.
	Assistant string
	// Thread is an existing thread to continue, nil for a new one.
	Thread *string
	// EnvFile is the env file a dev server for this session stages instead
	// of the project .env (--env-file), already resolved to an existing
	// absolute path; "" otherwise.
	EnvFile string
	// DevServer is the local dev server the caller already looked for, nil to
	// look now. It is not read when URL names a server.
	DevServer *ChatDevServer
	// Auth is what the langsmith CLI resolved, for a dev server this session
	// starts (see RunDev). The Agent Server itself is sent no credentials.
	Auth CLIAuth
	// Terminal asks for messages and decisions and receives the transcript.
	Terminal *Terminal
}

// ChatDevServer is the local dev server chat talks to when no --url names
// one, and whether it answers.
type ChatDevServer struct {
	APIURL string
	Up     bool
}

// FindChatDevServer resolves the local dev server for the project at path,
// the URL `mda dev` staged or the default one, and checks whether it is up.
func FindChatDevServer(ctx context.Context, path string) (ChatDevServer, error) {
	staged := ParseEnvFile(filepath.Join(devOutDir(path), ".env"))
	raw, ok := chatFlag(staged[mdaPublicAPIURLEnv])
	if !ok {
		raw = defaultLocalAPIURL
	}
	apiURL, err := normalizeChatAPIURL(raw)
	if err != nil {
		return ChatDevServer{}, err
	}
	return ChatDevServer{APIURL: apiURL, Up: devServerIsUp(ctx, apiURL)}, nil
}

// chatTarget is how the session reached its Agent Server, which decides what
// the closing resume command should pin.
type chatTarget struct {
	// pinned is the server the user named with --url. It may not be local at
	// all. Otherwise the target is a local dev server that was already
	// answering, or started when the session started one.
	pinned bool
	apiURL string
	// started is the dev server started for this session, stopped when it
	// ends; nil otherwise.
	started *DevServer
}

// resumeURL is the URL the resume command has to pin, if any. A server this
// session started is gone by then, and one it found is found again next time,
// so only an explicit --url is worth repeating.
func (t chatTarget) resumeURL() (string, bool) {
	return t.apiURL, t.pinned
}

// chatInstallTermination is installTermination, as the function tests replace.
var chatInstallTermination = procutil.InstallTermination

// RunChat runs the chat command end to end. A session the person left with
// Ctrl-C while a run or a decision was pending ends as a cancellation.
func RunChat(ctx context.Context, opts ChatOptions) error {
	// For the whole session, as RunDev does: the dev server chat starts runs
	// in its own process group, so only this handler takes it down when the
	// terminal closes or the CLI is killed while the conversation is open.
	stopTermination := chatInstallTermination()
	defer stopTermination()
	out := opts.Terminal.Stderr
	showWordmarkIntro(out)
	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	// Requests and prompts both end when Ctrl-C arrives.
	ctx = interrupt.Context()
	term := interruptibleTerminal(opts.Terminal, interrupt.Done())

	// Only for the model-key checks: a project that cannot be read here fails
	// elsewhere with its own error, or is not needed with --assistant.
	var project *Project
	if installation, err := InstallationFromEnv(); err == nil {
		if loaded, err := installation.LoadProject(opts.Path); err == nil {
			project = loaded
		}
	}
	target, err := resolveChatTarget(ctx, opts, project, out, interrupt)
	if err != nil {
		return err
	}
	if target.started != nil {
		defer target.started.Stop()
	}
	// The assistant id is read after the server is up: starting one stages the
	// `.env` this falls back to.
	staged := ParseEnvFile(filepath.Join(devOutDir(opts.Path), ".env"))
	assistantID, err := resolveChatAssistantID(opts, staged)
	if err != nil {
		return err
	}
	server := newAgentServer(target.apiURL, assistantID)
	pickup := chatEnvPickup(target)
	modelKey := chatModelAPIKey(project)
	root := opts.Path
	if resolved, ok := canonicalize(opts.Path); ok {
		root = resolved
	}
	envPath := ProjectEnvPath(root, opts.EnvFile)

	connection := []string{"Agent Server: " + server.apiURL, "Assistant: " + server.assistantID}
	if target.started != nil {
		// This server has no watcher, so an edit mid-session is invisible
		// until the next run of chat. Say so where the author is looking.
		connection = append(connection, "Server log: "+target.started.LogPath, "Edits need a restart — `mda dev` reloads")
	}
	if err := continueOpenSequence(out, []SequenceItem{Section("Connection", connection...)}); err != nil {
		return err
	}

	threadID, err := server.ensureThread(ctx, opts.Thread)
	if err != nil {
		return err
	}
	if err := ContinueSequence(out, []SequenceItem{Section("Conversation",
		"Thread: "+threadID,
		fmt.Sprintf("Type a message, %s for a fresh thread, %s to leave.", chatNewThreadCommand, chatExitCommands[0]),
	)}); err != nil {
		return err
	}

	completion := chatLoop(ctx, server, &threadID, interrupt, out,
		func() (string, bool, error) { return chatPromptMessage(term, interrupt) },
		func(pending []pendingInterrupt) (any, bool, error) { return chatPromptResume(term, pending) },
		func(message string) error {
			showRunFailure(out, message, runFailureHint(message, modelKey, envPath, pickup))
			return nil
		},
	)
	if completion != nil && !IsCancellation(completion) {
		return completion
	}
	showChatNotice(out, "Resume this conversation with "+chatResumeCommand(opts, target, server, threadID))
	return completion
}

// resolveChatTarget finds the Agent Server to talk to.
//
// A local server is checked for the model's API key first, so the author
// hears about it before the first message fails. A pinned server's
// environment is its own, so there is nothing to check.
func resolveChatTarget(ctx context.Context, opts ChatOptions, project *Project, out io.Writer, interrupt *Interrupt) (chatTarget, error) {
	if url, ok := chatFlag(opts.URL); ok {
		apiURL, err := normalizeChatAPIURL(url)
		if err != nil {
			return chatTarget{}, err
		}
		return chatTarget{pinned: true, apiURL: apiURL}, nil
	}

	local := opts.DevServer
	if local == nil {
		found, err := FindChatDevServer(ctx, opts.Path)
		if err != nil {
			return chatTarget{}, err
		}
		local = &found
	}
	if !local.Up {
		return startChatDevServer(ctx, opts, project, out, interrupt)
	}
	if opts.EnvFile != "" {
		// The running server staged its own env; say so rather than letting
		// the author believe this file is in effect.
		logWarning(out, fmt.Sprintf(
			"A dev server is already running at %s, so --env-file %s is not applied. "+
				"Restart `mda dev --env-file …` to switch env files.", local.APIURL, opts.EnvFile))
	}
	staged := ParseEnvFile(filepath.Join(devOutDir(opts.Path), ".env"))
	warnMissingModelAPIKey(out, project, staged, opts.EnvFile, chatAttachedPickup)
	return chatTarget{apiURL: local.APIURL}, nil
}

// startChatDevServer starts a dev server for the session: nothing answers
// locally and no --url was given. A startup the user interrupts is a
// cancellation.
func startChatDevServer(ctx context.Context, opts ChatOptions, project *Project, out io.Writer, interrupt *Interrupt) (chatTarget, error) {
	if project != nil {
		// The file the server about to start stages, as `mda dev` picks it.
		env := ParseEnvFile(projectEnvPersistPath(project.Root, opts.EnvFile))
		warnMissingModelAPIKey(out, project, env, opts.EnvFile, chatStartedPickup)
	}
	logInfo(out, "No local dev server is running — starting one for this session")
	pending, err := PrepareBackgroundDevServer(ctx, opts.Path, opts.EnvFile, opts.Auth, opts.Terminal)
	if err != nil {
		if interrupt.Requested() {
			return chatTarget{}, errCancelled
		}
		return chatTarget{}, err
	}
	started, err := LaunchBackgroundDevServer(ctx, pending, interrupt)
	switch {
	case err != nil:
		logStepFailed(out, "Could not start the dev server")
		return chatTarget{}, err
	case started == nil:
		logStepFailed(out, "Stopped before the dev server was ready")
		return chatTarget{}, errCancelled
	}
	logStep(out, "Dev server ready at "+started.APIURL)
	return chatTarget{apiURL: started.APIURL, started: started}, nil
}

// chatLoop converses until the user leaves: nil when they are done,
// errCancelled when they stopped a run or backed out of a decision. A run that
// fails inside the agent goes to reportFailure and the session carries on, so
// a fix (a key added to `.env`, say) can be tried without starting over.
func chatLoop(
	ctx context.Context,
	server *agentServer,
	threadID *string,
	interrupt *Interrupt,
	out io.Writer,
	readMessage func() (string, bool, error),
	review func([]pendingInterrupt) (any, bool, error),
	reportFailure func(string) error,
) error {
	pending, err := server.threadInterrupts(ctx, *threadID)
	if err != nil {
		return err
	}
	for {
		if interrupt.Requested() {
			return errCancelled
		}
		var body *OrderedObject
		if len(pending) == 0 {
			text, ok, err := readMessage()
			if err != nil {
				return err
			}
			if !ok || slices.Contains(chatExitCommands, text) {
				return nil
			}
			if text == chatNewThreadCommand {
				created, err := server.ensureThread(ctx, nil)
				if err != nil {
					return err
				}
				*threadID = created
				showChatNotice(out, "New thread: "+created)
				continue
			}
			body = orderedObjectOf("input", orderedObjectOf("messages", []any{
				orderedObjectOf("role", "human", "content", text),
			}))
		} else {
			resume, ok, err := review(pending)
			if err != nil {
				return err
			}
			if !ok {
				return errCancelled
			}
			body = orderedObjectOf("command", orderedObjectOf("resume", resume))
		}
		pending, err = streamChatTurn(ctx, server, *threadID, body, interrupt, out)
		if err != nil {
			var failed *runFailedError
			if !errors.As(err, &failed) {
				return err
			}
			if err := reportFailure(failed.message); err != nil {
				return err
			}
			// A failed resume can leave the thread paused on its interrupt.
			pending, err = server.threadInterrupts(ctx, *threadID)
			if err != nil {
				return err
			}
		}
	}
}

// runFailedError is a run that failed inside the agent, as opposed to a
// failure to reach the Agent Server. It carries the readable, sanitized
// message.
type runFailedError struct{ message string }

func (e *runFailedError) Error() string { return "the run failed: " + e.message }

// runErrorMessage is the readable part of a run's `error` event. The Agent
// Server sends `{"error": "<type>", "message": "<text>"}`; anything else is
// shown as sent.
//
// The type is kept unless it is a bare `Error`: the Python server replaces
// messages with "An internal error occurred", which leaves the type
// (`OpenAIAuthenticationError`) as the only clue.
func runErrorMessage(raw string) string {
	readable := raw
	if value, err := parseSerdeJSON(raw); err == nil {
		switch value := value.(type) {
		case *OrderedObject:
			text := func(key string) string {
				field, _ := value.str(key)
				return strings.TrimSpace(field)
			}
			kind, message := text("error"), text("message")
			if kind == "Error" {
				kind = ""
			}
			switch {
			case kind != "" && message != "":
				readable = kind + ": " + message
			case message != "":
				readable = message
			case kind != "":
				readable = kind
			}
		case string:
			readable = value
		}
	}
	return output.SanitizeTerminal(strings.TrimSpace(readable))
}

const (
	chatAttachedPickup = "and `mda dev` reloads it on save."
	chatStartedPickup  = "then restart `mda chat`."
	chatPinnedPickup   = "then restart the Agent Server."
)

// chatEnvPickup is how the server this session talks to picks up a key added
// to `.env`.
func chatEnvPickup(target chatTarget) string {
	if target.pinned {
		return chatPinnedPickup
	}
	if target.started != nil {
		return chatStartedPickup
	}
	return chatAttachedPickup
}

// warnMissingModelAPIKey is deploy's model-key preflight, as a warning before
// the first message.
func warnMissingModelAPIKey(out io.Writer, project *Project, env map[string]string, envFile, pickup string) {
	if project == nil {
		return
	}
	envPath := ProjectEnvPath(project.Root, envFile)
	if warning, missing := missingModelAPIKeyWarning(project, env, envPath, pickup+" Messages fail until then."); missing {
		logWarning(out, warning)
	}
}

// chatModelAPIKey is the provider key the project's model authenticates with
// locally, "" when there is none to name.
func chatModelAPIKey(project *Project) string {
	if project == nil {
		return ""
	}
	config, err := ReadAgentStaticConfig(project)
	if err != nil || !config.HasModel {
		return ""
	}
	if requirement := DeployModelAPIKeyRequirement(config.Model); requirement.Kind == ModelKeyDeploymentSecret {
		return requirement.Secret
	}
	return ""
}

// runFailureHint is the fix for a failed run that is about the model's
// credentials: one that names a provider key (a missing key, from inside the
// run), or an authentication failure (a rejected one) when the model's key is
// known. It is "" for any other failure.
func runFailureHint(message, modelKey, envPath, pickup string) string {
	providerKeys := ProviderAPIKeyEnvs()
	words := strings.FieldsFunc(message, func(char rune) bool {
		return !(char == '_' || (char >= '0' && char <= '9') || (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z'))
	})
	for _, word := range words {
		if slices.Contains(providerKeys, word) {
			return fmt.Sprintf("Add `%s=...` to %s, %s", word, envPath, pickup)
		}
	}
	if modelKey == "" || !strings.Contains(asciiLower(message), "authentication") {
		return ""
	}
	return fmt.Sprintf("Set a valid `%s` in %s, %s", modelKey, envPath, pickup)
}

func chatResumeCommand(opts ChatOptions, target chatTarget, server *agentServer, threadID string) string {
	pinned := ""
	if url, ok := target.resumeURL(); ok {
		pinned = " --url " + chatShellQuote(url)
	}
	// A resumed session reads the same env file. It cannot be combined with
	// --url.
	envFile := ""
	if opts.EnvFile != "" {
		envFile = " --env-file " + chatShellQuote(opts.EnvFile)
	}
	return fmt.Sprintf("mda chat%s%s --assistant %s --thread %s -- %s",
		pinned, envFile, chatShellQuote(server.assistantID), chatShellQuote(threadID), chatShellQuote(opts.Path))
}

// chatShellQuote quotes an argument for the displayed command, using
// PowerShell on Windows.
func chatShellQuote(value string) string {
	if runtime.GOOS == "windows" {
		return "'" + strings.ReplaceAll(value, "'", "''") + "'"
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

// chatFlag is a trimmed, non-empty CLI or env value.
func chatFlag(value string) (string, bool) {
	value = strings.TrimSpace(value)
	return value, value != ""
}

func normalizeChatAPIURL(url string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(url), "/")
	if !strings.HasPrefix(trimmed, "http://") && !strings.HasPrefix(trimmed, "https://") {
		return "", exitcode.WithCode(fmt.Errorf("Agent Server URL must start with http:// or https:// (got %s)", rustDebugString(url)), exitcode.Input)
	}
	return trimmed, nil
}

// resolveChatAssistantID is --assistant, then what `mda dev` staged, then the
// authored agent name.
func resolveChatAssistantID(opts ChatOptions, staged map[string]string) (string, error) {
	if id, ok := chatFlag(opts.Assistant); ok {
		return id, nil
	}
	if id, ok := chatFlag(staged[mdaAssistantIDEnv]); ok {
		return id, nil
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return "", err
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return "", err
	}
	return AgentAssistantID(project)
}

// interruptibleTerminal is term reading its answers through a reader that
// gives up when done closes, so Ctrl-C leaves a prompt that is waiting for a
// line.
func interruptibleTerminal(term *Terminal, done <-chan struct{}) *Terminal {
	return &Terminal{
		Stdin:            &interruptibleReader{source: term.Stdin, done: done},
		Stderr:           term.Stderr,
		StdinIsTerminal:  term.StdinIsTerminal,
		StderrIsTerminal: term.StderrIsTerminal,
		ReadPassword:     term.ReadPassword,
		OpenBrowser:      term.OpenBrowser,
	}
}

// interruptibleReader reads from source until done closes; a read that is
// waiting then returns errCancelled and leaves the source behind.
type interruptibleReader struct {
	source  io.Reader
	done    <-chan struct{}
	waiting chan readResult
	rest    []byte
	err     error
}

type readResult struct {
	data []byte
	err  error
}

func (r *interruptibleReader) Read(buffer []byte) (int, error) {
	if len(r.rest) == 0 {
		if r.err != nil {
			err := r.err
			r.err = nil
			return 0, err
		}
		if r.waiting == nil {
			waiting := make(chan readResult, 1)
			size := len(buffer)
			go func() {
				data := make([]byte, size)
				read, err := r.source.Read(data)
				waiting <- readResult{data[:read], err}
			}()
			r.waiting = waiting
		}
		select {
		case result := <-r.waiting:
			r.waiting = nil
			r.rest, r.err = result.data, result.err
		case <-r.done:
			return 0, errCancelled
		}
	}
	copied := copy(buffer, r.rest)
	r.rest = r.rest[copied:]
	if len(r.rest) == 0 && r.err != nil {
		err := r.err
		r.err = nil
		return copied, err
	}
	return copied, nil
}

// chatReadLine reads one answer. A terminal shows what is typed; an answer that
// came from a pipe or a file is echoed, so the transcript reads the same
// either way.
func chatReadLine(term *Terminal) (string, error) {
	line, err := term.readLine()
	if err == nil && !term.StdinIsTerminal {
		fmt.Fprintln(term.Stderr, line)
	}
	return line, err
}

// chatPromptMessage reads one message; ok is false when the user is done
// (Ctrl-C, Ctrl-D).
//
// The Rust CLI draws this as an inline "❯ " input with a placeholder. Here it
// is a plain line after the same marker.
func chatPromptMessage(term *Terminal, interrupt *Interrupt) (string, bool, error) {
	if interrupt.Requested() {
		return "", false, nil
	}
	for {
		fmt.Fprint(term.Stderr, chatPromptMarker)
		line, err := chatReadLine(term)
		if IsCancellation(err) {
			fmt.Fprint(term.Stderr, "\nOperation cancelled.\n\n")
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("failed to read the message: %w", err)
		}
		text := strings.TrimSpace(line)
		if text == "" {
			fmt.Fprint(term.Stderr, "Type a message first\n\n")
			continue
		}
		fmt.Fprintln(term.Stderr)
		return text, true, nil
	}
}

// streamChatTurn streams one run, rendering it as it arrives. It returns the
// interrupts the run paused on, if any.
func streamChatTurn(ctx context.Context, server *agentServer, threadID string, body *OrderedObject, interrupt *Interrupt, out io.Writer) ([]pendingInterrupt, error) {
	stream, err := server.streamRun(ctx, threadID, body)
	if err != nil {
		return nil, err
	}
	defer stream.close()

	renderer := newTurnRenderer(out, colorsEnabled(out))
	var state runState
	paused := false
	for {
		event, ok, err := stream.next()
		if interrupt.Requested() {
			break
		}
		if err != nil {
			return nil, err
		}
		if !ok {
			break
		}
		switch event.kind {
		case runEventMessage:
			if err := renderer.renderMessage(event.message); err != nil {
				return nil, err
			}
		case runEventValues:
			paused = paused || len(event.values.interrupts) > 0
			state = event.values
		case runEventError:
			if err := renderer.finish(); err != nil {
				return nil, err
			}
			return nil, &runFailedError{message: runErrorMessage(event.err)}
		}
	}

	if err := renderer.finishTurn(state.reply, state.hasReply); err != nil {
		return nil, err
	}
	// Calls that pause in parallel report their interrupts in separate `values`
	// events, so read the full set from thread state.
	if paused {
		return server.threadInterrupts(ctx, threadID)
	}
	return nil, nil
}

// --- interrupts ------------------------------------------------------------

// resumeAnswer is the answer to one interrupt, under its id when it has one.
type resumeAnswer struct {
	id    string
	hasID bool
	value any
}

// chatPromptResume asks the user how to resume; ok is false when they backed
// out.
func chatPromptResume(term *Terminal, interrupts []pendingInterrupt) (any, bool, error) {
	answers := make([]resumeAnswer, 0, len(interrupts))
	for _, pending := range interrupts {
		var answer any
		var ok bool
		var err error
		if isToolApproval(pending.value) {
			answer, ok, err = promptToolApproval(term, pending)
		} else {
			actions, present, actionsErr := toolActions(pending.value)
			switch {
			case actionsErr != nil:
				err = actionsErr
			case present:
				answer, ok, err = promptToolDecisions(term, actions, pending.value)
			default:
				answer, ok, err = promptFreeForm(term, pending.value)
			}
		}
		if err != nil || !ok {
			return nil, false, err
		}
		answers = append(answers, resumeAnswer{id: pending.id, hasID: pending.hasID, value: answer})
	}
	payload, err := resumePayload(answers)
	if err != nil {
		return nil, false, err
	}
	// The answers end here; the resumed run's output starts below them.
	fmt.Fprintln(term.Stderr)
	return payload, true, nil
}

// resumePayload is the value a run resumes with: one interrupt resumes with
// its answer; several resume keyed by interrupt id.
func resumePayload(answers []resumeAnswer) (any, error) {
	if len(answers) == 1 {
		return answers[0].value, nil
	}
	keyed := NewOrderedObject()
	for _, answer := range answers {
		if !answer.hasID || answer.id == "" {
			return nil, errors.New("Cannot resume multiple interrupts without their IDs. Resume this thread in Studio.")
		}
		if _, exists := keyed.Get(answer.id); exists {
			return nil, errors.New("Cannot resume interrupts with duplicate IDs. Resume this thread in Studio.")
		}
		keyed.Set(answer.id, answer.value)
	}
	return keyed, nil
}

// chatSelect asks one question and returns the chosen value; ok is false when
// the user closed the prompt.
func chatSelect(term *Terminal, prompt string, values []string, options []selectOption) (string, bool, error) {
	index, err := term.selectOne(prompt, options)
	if IsCancellation(err) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("failed to read the decision: %w", err)
	}
	if !term.StdinIsTerminal {
		fmt.Fprintln(term.Stderr, index+1)
	}
	return values[index], true, nil
}

// promptToolDecisions approves or rejects each tool call a human-in-the-loop
// interrupt proposes, in the `{"decisions": [...]}` shape LangChain's
// middleware resumes with.
func promptToolDecisions(term *Terminal, actions []any, request any) (any, bool, error) {
	// Validate every policy before asking for approval of any action.
	choices := make([][]string, 0, len(actions))
	for _, action := range actions {
		name, ok := jsonStringField(action, "name")
		if !ok {
			return nil, false, errors.New("the tool review is missing an action name")
		}
		allowed, err := reviewChoices(request, name)
		if err != nil {
			return nil, false, err
		}
		choices = append(choices, allowed)
	}
	decisions := make([]any, 0, len(actions))
	for index, action := range actions {
		showChatNote(term.Stderr, "The agent wants to run a tool", toolReviewNote(action))
		options := make([]selectOption, 0, len(choices[index]))
		for _, choice := range choices[index] {
			if choice == "approve" {
				options = append(options, selectOption{"Approve", "run the tool as proposed"})
			} else {
				options = append(options, selectOption{"Reject", "skip it and let the agent continue"})
			}
		}
		decision, ok, err := chatSelect(term, "Allow it?", choices[index], options)
		if err != nil || !ok {
			return nil, false, err
		}
		decisions = append(decisions, orderedObjectOf("type", decision))
	}
	return orderedObjectOf("decisions", decisions), true, nil
}

// toolDecisions are the decisions per-call HITL can offer, in the order the
// menu lists them.
var toolDecisions = []string{"approve", "edit", "reject", "respond"}

// isToolApproval reports a per-call human-in-the-loop interrupt: one tool
// call, answered with one decision object.
func isToolApproval(value any) bool {
	kind, _ := jsonStringField(value, "type")
	return kind == "tool_approval"
}

// promptToolApproval asks how to answer one tool call paused by per-call
// human-in-the-loop. The choices come from the interrupt's `response_schema`.
func promptToolApproval(term *Terminal, pending pendingInterrupt) (any, bool, error) {
	request := pending.value
	var choices []string
	if pending.responseSchema != nil {
		choices = decisionChoices(pending.responseSchema)
	}
	if len(choices) == 0 {
		return nil, false, errors.New("mda chat can't answer this tool approval. Answer it in Studio.")
	}
	showChatNote(term.Stderr, "The agent wants to run a tool", toolReviewNote(request))
	options := make([]selectOption, 0, len(choices))
	for _, choice := range choices {
		switch choice {
		case "approve":
			options = append(options, selectOption{"Approve", "run the tool as proposed"})
		case "edit":
			options = append(options, selectOption{"Edit", "change the arguments, then run it"})
		case "reject":
			options = append(options, selectOption{"Reject", "skip it and tell the agent why"})
		default:
			options = append(options, selectOption{"Respond", "answer for the tool instead of running it"})
		}
	}
	decision, ok, err := chatSelect(term, "Allow it?", choices, options)
	if err != nil || !ok {
		return nil, false, err
	}
	// Each answer is one decision object that the interrupt's
	// `response_schema` accepts.
	switch decision {
	case "approve":
		return orderedObjectOf("type", "approve"), true, nil
	case "edit":
		args, ok, err := promptEditedArgs(term, request)
		if err != nil || !ok {
			return nil, false, err
		}
		name, _ := jsonField(request, "name")
		return orderedObjectOf("type", "edit", "edited_action", orderedObjectOf("name", name, "args", args)), true, nil
	case "reject":
		reason, ok, err := chatReadText(term, "Reason for the agent (optional)", false)
		if err != nil || !ok {
			return nil, false, err
		}
		if reason == "" {
			return orderedObjectOf("type", "reject"), true, nil
		}
		return orderedObjectOf("type", "reject", "message", reason), true, nil
	default:
		message, ok, err := chatReadText(term, "Your answer, given to the agent as the tool's result", true)
		if err != nil || !ok {
			return nil, false, err
		}
		return orderedObjectOf("type", "respond", "message", message), true, nil
	}
}

// promptEditedArgs reads replacement arguments as a JSON object. Enter alone
// keeps the current ones, which the prompt shows.
func promptEditedArgs(term *Terminal, request any) (any, bool, error) {
	args, ok := jsonField(request, "args")
	if !ok {
		args = NewOrderedObject()
	}
	current, _ := serdeJSONCompact(args)
	for {
		fmt.Fprintf(term.Stderr, "New arguments as JSON [%s]: ", output.SanitizeTerminal(current))
		line, err := chatReadLine(term)
		if IsCancellation(err) {
			return nil, false, nil
		}
		if err != nil {
			return nil, false, fmt.Errorf("failed to read the arguments: %w", err)
		}
		if line == "" {
			line = current
		}
		if value, err := parseSerdeJSON(line); err == nil {
			if object, ok := value.(*OrderedObject); ok {
				return object, true, nil
			}
		}
		fmt.Fprintln(term.Stderr, `Enter a JSON object, like {"to": "bob"}`)
	}
}

// chatReadText reads one line of text; ok is false when the user backed out.
func chatReadText(term *Terminal, prompt string, required bool) (string, bool, error) {
	for {
		fmt.Fprintf(term.Stderr, "%s: ", prompt)
		line, err := chatReadLine(term)
		if IsCancellation(err) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("failed to read the reply: %w", err)
		}
		if required && line == "" {
			fmt.Fprintln(term.Stderr, "Input required")
			continue
		}
		return strings.TrimSpace(line), true, nil
	}
}

// decisionBranches are the decision branches of a per-call `response_schema`:
// the union's members (`oneOf` or `anyOf`), or the schema itself for a
// one-decision tool, with `$ref`s into `$defs` followed.
func decisionBranches(schema any) []any {
	union, ok := jsonField(schema, "oneOf")
	if !ok {
		union, _ = jsonField(schema, "anyOf")
	}
	members, ok := union.([]any)
	if !ok {
		return []any{schema}
	}
	branches := make([]any, 0, len(members))
	for _, member := range members {
		branches = append(branches, resolveSchemaRef(schema, member))
	}
	return branches
}

func resolveSchemaRef(root, node any) any {
	reference, ok := jsonStringField(node, "$ref")
	if !ok {
		return node
	}
	name, ok := strings.CutPrefix(reference, "#/$defs/")
	if !ok {
		return node
	}
	defs, _ := jsonField(root, "$defs")
	if resolved, ok := jsonField(defs, name); ok {
		return resolved
	}
	return node
}

// branchType is the decision a branch stands for: its `type` property's
// `const`.
func branchType(branch any) (string, bool) {
	properties, _ := jsonField(branch, "properties")
	kind, _ := jsonField(properties, "type")
	return jsonStringField(kind, "const")
}

// decisionChoices are the decisions a per-call `response_schema` allows, in
// menu order.
func decisionChoices(schema any) []string {
	var allowed []string
	for _, branch := range decisionBranches(schema) {
		if kind, ok := branchType(branch); ok {
			allowed = append(allowed, kind)
		}
	}
	var choices []string
	for _, decision := range toolDecisions {
		if slices.Contains(allowed, decision) {
			choices = append(choices, decision)
		}
	}
	return choices
}

// firstJSONField is the first of keys that value has.
func firstJSONField(value any, keys ...string) (any, bool) {
	for _, key := range keys {
		if field, ok := jsonField(value, key); ok {
			return field, true
		}
	}
	return nil, false
}

// toolActions is the tool calls a batched review proposes; present is false
// for an interrupt that is not one.
func toolActions(request any) (actions []any, present bool, err error) {
	raw, ok := firstJSONField(request, "action_requests", "actionRequests")
	if !ok {
		return nil, false, nil
	}
	actions, ok = raw.([]any)
	if !ok {
		return nil, false, errors.New("the tool review action requests must be an array")
	}
	return actions, true, nil
}

func reviewChoices(request any, name string) ([]string, error) {
	raw, _ := firstJSONField(request, "review_configs", "reviewConfigs")
	configs, ok := raw.([]any)
	if !ok {
		return nil, errors.New("the tool review is missing review configs; resume this thread in Studio")
	}
	var config any
	found := false
	for _, candidate := range configs {
		raw, _ := firstJSONField(candidate, "action_name", "actionName")
		if action, ok := raw.(string); ok && action == name {
			config, found = candidate, true
			break
		}
	}
	if !found {
		return nil, errors.New("the tool review is missing an action's policy; resume this thread in Studio")
	}
	raw, _ = firstJSONField(config, "allowed_decisions", "allowedDecisions")
	allowed, ok := raw.([]any)
	if !ok {
		return nil, errors.New("the tool review policy is missing allowed decisions")
	}
	for _, decision := range allowed {
		if _, ok := decision.(string); !ok {
			return nil, errors.New("the tool review allowed decisions must be strings")
		}
	}
	var supported []string
	for _, choice := range []string{"approve", "reject"} {
		if slices.Contains(allowed, any(choice)) {
			supported = append(supported, choice)
		}
	}
	if len(supported) == 0 {
		return nil, errors.New("this tool review does not allow approve or reject; resume this thread in Studio")
	}
	return supported, nil
}

// toolReviewNote is a tool call as the review note shows it: its name, then
// its arguments.
func toolReviewNote(action any) string {
	name, ok := jsonStringField(action, "name")
	if !ok {
		name = "tool"
	}
	args, _ := jsonField(action, "args")
	rendered, _ := serdeJSONPretty(args)
	return output.SanitizeTerminal(name) + "\n" + output.SanitizeTerminal(rendered)
}

// promptFreeForm handles an interrupt that is not a tool review: show it and
// resume with free text.
func promptFreeForm(term *Terminal, value any) (any, bool, error) {
	shown, ok := value.(string)
	if !ok {
		shown, _ = serdeJSONPretty(value)
	}
	showChatNote(term.Stderr, "The agent paused and is waiting on you", output.SanitizeTerminal(shown))
	reply, ok, err := chatReadText(term, "Your reply", false)
	if err != nil || !ok {
		return nil, false, err
	}
	return reply, true, nil
}
