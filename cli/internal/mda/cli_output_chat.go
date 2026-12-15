package mda

// Port of crates/mda/src/cli_output/chat.rs: chat input and transcript
// presentation. Wire formats belong to agent_server.go.
//
// The Rust CLI reads messages through a cliclack input it restyles as an
// inline "❯ " prompt, hides the cursor during a turn and shows a "Thinking…"
// spinner. Here the prompt is a plain line (see chatPromptMessage), and the
// cursor and spinner, which the Rust CLI draws only on a terminal, are left
// out. What a turn writes is the same.

import (
	"fmt"
	"io"
	"strings"
	"unicode"
)

// toolResultPreview is the longest tool result echoed to the terminal before
// it is cut.
const toolResultPreview = 200

// chatPromptMarker opens the line a message is typed on.
const chatPromptMarker = "❯ "

// showChatNotice shows a status outside the closed setup frame.
func showChatNotice(out io.Writer, message string) {
	fmt.Fprintf(out, "%s\n\n", styled(colorsEnabled(out), styleSupporting, message))
}

// showRunFailure reports a failed run without ending the session.
func showRunFailure(out io.Writer, message, hint string) {
	_, _ = io.WriteString(out, runFailureText(message, hint, colorsEnabled(out)))
}

// runFailureText is the message, then the fix when hint is not "".
func runFailureText(message, hint string, colors bool) string {
	text := fmt.Sprintf("%s %s\n", styled(colors, styleRed, "Run failed:"), message)
	if hint != "" {
		text += styled(colors, styleSupporting, hint) + "\n"
	}
	return text + "\n"
}

// chatTranscript is copyable, unindented streamed text. Callers supply
// sanitized content.
type chatTranscript struct {
	out         io.Writer
	colors      bool
	started     bool
	atLineStart bool
}

func newChatTranscript(out io.Writer, colors bool) *chatTranscript {
	return &chatTranscript{out: out, colors: colors, atLineStart: true}
}

func (t *chatTranscript) text(text string) error {
	if text == "" {
		return nil
	}
	if _, err := io.WriteString(t.out, text); err != nil {
		return err
	}
	t.started = true
	t.atLineStart = strings.HasSuffix(text, "\n")
	return nil
}

func (t *chatTranscript) line(text string) error {
	if err := t.breakLine(); err != nil {
		return err
	}
	if _, err := fmt.Fprintln(t.out, styled(t.colors, styleSupporting, text)); err != nil {
		return err
	}
	t.started = true
	return nil
}

func (t *chatTranscript) breakLine() error {
	if !t.atLineStart {
		if _, err := fmt.Fprintln(t.out); err != nil {
			return err
		}
		t.atLineStart = true
	}
	return nil
}

func (t *chatTranscript) finish() error {
	if !t.started {
		return nil
	}
	if err := t.breakLine(); err != nil {
		return err
	}
	_, err := fmt.Fprintln(t.out)
	t.started = false
	return err
}

// turnRenderer writes a streamed run to the terminal.
type turnRenderer struct {
	transcript *chatTranscript
	// printedText is whether any assistant text has been written this turn.
	printedText bool
	// announcedToolCalls are the tool calls already announced, by id or
	// stream index.
	announcedToolCalls map[string]bool
}

func newTurnRenderer(out io.Writer, colors bool) *turnRenderer {
	return &turnRenderer{transcript: newChatTranscript(out, colors), announcedToolCalls: map[string]bool{}}
}

func (r *turnRenderer) renderMessage(message chatMessage) error {
	if message.tool {
		return r.transcript.line(fmt.Sprintf("↳ %s: %s", sanitizeTerminalText(message.name), previewText(sanitizeTerminalText(message.text), toolResultPreview)))
	}
	if err := r.renderText(message.text); err != nil {
		return err
	}
	for _, call := range message.toolCalls {
		if r.announcedToolCalls[call.key] {
			continue
		}
		r.announcedToolCalls[call.key] = true
		if err := r.transcript.line("⚙ " + sanitizeTerminalText(call.name)); err != nil {
			return err
		}
	}
	return nil
}

func (r *turnRenderer) renderText(text string) error {
	text = sanitizeTerminalText(text)
	if text == "" {
		return nil
	}
	r.printedText = true
	return r.transcript.text(text)
}

func (r *turnRenderer) finish() error { return r.transcript.finish() }

// finishTurn closes the turn. Graphs without token chunks still leave new
// assistant output in state, so reply is shown when nothing was streamed.
func (r *turnRenderer) finishTurn(reply string, hasReply bool) error {
	if !r.printedText && hasReply {
		if err := r.renderText(reply); err != nil {
			return err
		}
	}
	return r.finish()
}

// sanitizeTerminalText drops control characters so server-provided text cannot
// drive the terminal.
func sanitizeTerminalText(text string) string {
	return strings.Map(func(char rune) rune {
		if unicode.IsControl(char) && char != '\n' && char != '\t' {
			return -1
		}
		return char
	}, text)
}

// previewText is the first line of text, cut to limit characters, with an
// ellipsis when anything was left out.
func previewText(text string, limit int) string {
	lines := splitLines(text)
	firstLine := ""
	if len(lines) > 0 {
		firstLine = strings.TrimSpace(lines[0])
	}
	chars := []rune(firstLine)
	if len(chars) > limit {
		return string(chars[:limit]) + "…"
	}
	if len(lines) > 1 {
		return firstLine + "…"
	}
	return firstLine
}

// chatStyleDim is the style cliclack gives a note's text.
const chatStyleDim = "\x1b[2m"

// showChatNote is cliclack's note as the Rust CLI's version of it (0.5.8)
// draws one: the title on the box's top edge, a blank line, the message, and a
// bar below the box that leads into the prompt that follows. Lines are not
// wrapped to the terminal's width.
func showChatNote(out io.Writer, title, message string) {
	_, _ = io.WriteString(out, renderChatNote(title, message, colorsEnabled(out)))
}

func renderChatNote(title, message string, colors bool) string {
	dim := func(text string) string { return styled(colors, styleSupporting, text) }
	header := "  " + title + " "
	lines := append([]string{""}, splitLines(message)...)
	width := len([]rune(header))
	for _, line := range lines {
		width = max(width, len([]rune(line))+2)
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%s%s%s\n", styled(colors, styleGreen, "◇"), header,
		dim(strings.Repeat("─", 2+width-len([]rune(header)))+"╮"))
	for _, line := range lines {
		fmt.Fprintf(&rendered, "%s  %s%s%s\n", dim("│"), styled(colors, chatStyleDim, line), strings.Repeat(" ", width-len([]rune(line))), dim("│"))
	}
	fmt.Fprintf(&rendered, "%s\n%s\n", dim("├"+strings.Repeat("─", width+2)+"╯"), dim("│"))
	return rendered.String()
}
