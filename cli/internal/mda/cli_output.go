package mda

// Port of the guidance sequences in crates/mda/src/cli_output.rs
// (SequenceItem::section, show_sequence, continue_sequence): the "◇ heading"
// blocks commands print to stderr. The Rust CLI renders its interactive
// prompts with cliclack; the prompts here are plain line prompts (see
// Terminal), so only the static sequences are ported.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

// SequenceItem is one titled block of a guidance sequence.
type SequenceItem struct {
	Heading         string
	SupportingLines []string
}

// Section builds an item from its heading and supporting text. Multi-line text
// is split into lines; an empty string stays as one blank line.
func Section(heading string, supporting ...string) SequenceItem {
	var lines []string
	for _, text := range supporting {
		if text == "" {
			lines = append(lines, "")
			continue
		}
		lines = append(lines, splitLines(text)...)
	}
	return SequenceItem{Heading: heading, SupportingLines: lines}
}

// splitLines splits like Rust's str::lines: on \n, dropping one trailing \r
// per line and a trailing empty line.
func splitLines(text string) []string {
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// ShowSequence prints a complete sequence, after a blank line.
func ShowSequence(out io.Writer, items []SequenceItem) error {
	return writeSequence(out, items, true)
}

// ContinueSequence prints a sequence that follows earlier output.
func ContinueSequence(out io.Writer, items []SequenceItem) error {
	return writeSequence(out, items, false)
}

func writeSequence(out io.Writer, items []SequenceItem, leadingBlankLine bool) error {
	rendered, err := renderSequence(items, leadingBlankLine, colorsEnabled(out))
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, rendered); err != nil {
		return fmt.Errorf("failed to show CLI output: %w", err)
	}
	return nil
}

// continueOpenSequence continues static guidance into an interactive prompt
// without closing its bar.
func continueOpenSequence(out io.Writer, items []SequenceItem) error {
	rendered, err := renderSequenceWithEnd(items, false, colorsEnabled(out), false)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, rendered); err != nil {
		return fmt.Errorf("failed to show CLI output: %w", err)
	}
	return nil
}

func renderSequence(items []SequenceItem, leadingBlankLine, colors bool) (string, error) {
	return renderSequenceWithEnd(items, leadingBlankLine, colors, true)
}

// renderSequenceWithEnd renders items; without end the last item keeps its bar
// open for what follows.
func renderSequenceWithEnd(items []SequenceItem, leadingBlankLine, colors, end bool) (string, error) {
	if len(items) == 0 {
		return "", errors.New("CLI output sequences require at least one item")
	}
	for _, item := range items {
		if invalidSequenceItem(item) {
			return "", errors.New("CLI output sequence items require a single-line title and non-empty content")
		}
	}

	var rendered strings.Builder
	if leadingBlankLine {
		rendered.WriteString("\n")
	}
	for index, item := range items {
		finalItem := end && index+1 == len(items)
		fmt.Fprintf(&rendered, "%s  %s\n", styled(colors, styleGreen, "◇"), styled(colors, styleWhite, item.Heading))
		for lineIndex, line := range item.SupportingLines {
			connector := "│"
			if finalItem && lineIndex+1 == len(item.SupportingLines) {
				connector = "└"
			}
			fmt.Fprintf(&rendered, "%s  %s\n", styled(colors, styleSupporting, connector), styled(colors, styleSupporting, line))
		}
		if !finalItem {
			fmt.Fprintf(&rendered, "%s  \n", styled(colors, styleSupporting, "│"))
		}
	}
	if end {
		rendered.WriteString("\n")
	}
	return rendered.String(), nil
}

func invalidSequenceItem(item SequenceItem) bool {
	if item.Heading == "" || strings.ContainsAny(item.Heading, "\r\n") || len(item.SupportingLines) == 0 {
		return true
	}
	for _, line := range item.SupportingLines {
		if strings.Contains(line, "\r") {
			return true
		}
	}
	return false
}

// ANSI styles the Rust CLI's `console` styles produce.
const (
	styleGreen      = "\x1b[32m"
	styleWhite      = "\x1b[37m"
	styleSupporting = "\x1b[38;5;8m"
	styleReset      = "\x1b[0m"
)

func styled(colors bool, style, text string) string {
	if !colors {
		return text
	}
	return style + text + styleReset
}

// colorsEnabled follows the `console` crate's rule for stderr: color on a
// terminal that is not `dumb`, off under NO_COLOR or CLICOLOR=0, and forced on
// by CLICOLOR_FORCE.
func colorsEnabled(out io.Writer) bool {
	if force := os.Getenv("CLICOLOR_FORCE"); force != "" && force != "0" {
		return true
	}
	if os.Getenv("CLICOLOR") == "0" || os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := out.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

const (
	styleBlue = "\x1b[34m"
	styleCyan = "\x1b[36m"
)

// logLine renders one cliclack log entry as the Rust CLI prints it: the
// symbol, the text, continuation lines behind a bar, and a trailing bar line.
func logLine(out io.Writer, symbol, text string) {
	colors := colorsEnabled(out)
	bar := styled(colors, styleSupporting, "│")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%s  %s\n", symbol, lines[0])
	for _, line := range lines[1:] {
		fmt.Fprintf(&rendered, "%s  %s\n", bar, line)
	}
	fmt.Fprintf(&rendered, "%s  \n", bar)
	_, _ = io.WriteString(out, rendered.String())
}

// logInfo is cliclack's log::info.
func logInfo(out io.Writer, text string) {
	logLine(out, styled(colorsEnabled(out), styleBlue, "●"), text)
}

// logSuccess is cliclack's log::success.
func logSuccess(out io.Writer, text string) {
	logLine(out, styled(colorsEnabled(out), styleCyan, "◆"), text)
}

// wordmark is the braille wordmark the Rust CLI prints above its session
// intro.
const wordmark = " ⡷⢾ ⣎⣱ ⡷⣸ ⣎⣱ ⡎⠑ ⣏⡉ ⡏⢱           \n" +
	" ⠇⠸ ⠇⠸ ⠇⠹ ⠇⠸ ⠣⠝ ⠧⠤ ⠧⠜           \n" +
	" ⡏⢱ ⣏⡉ ⣏⡉ ⣏⡱   ⣎⣱ ⡎⠑ ⣏⡉ ⡷⣸ ⢹⠁ ⢎⡑\n" +
	" ⠧⠜ ⠧⠤ ⠧⠤ ⠇    ⠇⠸ ⠣⠝ ⠧⠤ ⠇⠹ ⠸  ⠢⠜"

const (
	styleYellow = "\x1b[33m"
	styleRed    = "\x1b[31m"
)

// showWordmarkIntro opens a session the way the Rust CLI's wordmark intro
// does. The label is the bundled runtime's version when a launcher advertises
// one; this CLI has none of its own to show.
func showWordmarkIntro(out io.Writer) {
	colors := colorsEnabled(out)
	label := "Managed Deep Agents"
	if version, ok := PackageVersion(); ok {
		label = "v" + version
	}
	fmt.Fprintf(out, "\n%s\n%s  %s\n%s\n", wordmark,
		styled(colors, styleSupporting, "┌"), styled(colors, styleSupporting, label), styled(colors, styleSupporting, "│"))
}

// logWarning is cliclack's log::warning.
func logWarning(out io.Writer, text string) {
	logLine(out, styled(colorsEnabled(out), styleYellow, "▲"), text)
}

// logError is cliclack's log::error.
func logError(out io.Writer, text string) {
	logLine(out, styled(colorsEnabled(out), styleRed, "■"), text)
}

// logStep is the line a finished cliclack spinner leaves behind. The Rust CLI
// draws spinners only on a terminal, so this prints nothing elsewhere.
func logStep(out io.Writer, text string) {
	if isTerminal(out) {
		logLine(out, styled(colorsEnabled(out), styleGreen, "◇"), text)
	}
}

// logStepText is cliclack's log::step: a step's text, shown whether or not
// stderr is a terminal.
func logStepText(out io.Writer, text string) {
	logLine(out, styled(colorsEnabled(out), styleGreen, "◇"), text)
}

// logStepFailed is the line a failed cliclack spinner leaves behind, on a
// terminal.
func logStepFailed(out io.Writer, text string) {
	if isTerminal(out) {
		logLine(out, styled(colorsEnabled(out), styleRed, "▲"), text)
	}
}

// showNote is cliclack's note: a titled box around message.
func showNote(out io.Writer, title, message string) {
	colors := colorsEnabled(out)
	lines := strings.Split(message, "\n")
	width := len([]rune(title))
	for _, line := range lines {
		width = max(width, len([]rune(line)))
	}
	dim := func(text string) string { return styled(colors, styleSupporting, text) }
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%s  %s %s\n", styled(colors, styleGreen, "◇"), title,
		dim(strings.Repeat("─", width-len([]rune(title))+1)+"╮"))
	blank := dim("│") + strings.Repeat(" ", width+4) + dim("│") + "\n"
	rendered.WriteString(blank)
	for _, line := range lines {
		fmt.Fprintf(&rendered, "%s  %s%s  %s\n", dim("│"), line, strings.Repeat(" ", width-len([]rune(line))), dim("│"))
	}
	rendered.WriteString(blank)
	fmt.Fprintf(&rendered, "%s\n", dim("├"+strings.Repeat("─", width+4)+"╯"))
	_, _ = io.WriteString(out, rendered.String())
}

// outro is cliclack's outro: the line that closes a session.
func outro(out io.Writer, text string) {
	fmt.Fprintf(out, "%s  %s\n", styled(colorsEnabled(out), styleSupporting, "└"), text)
}

// outroCancel is cliclack's outro_cancel: the line that closes a session that
// did not finish.
func outroCancel(out io.Writer, text string) {
	colors := colorsEnabled(out)
	fmt.Fprintf(out, "%s  %s\n", styled(colors, styleSupporting, "└"), styled(colors, styleRed, text))
}

// reportedError is a failure the command has already shown, as the closing
// line of its intro/outro frame. The caller exits non-zero without printing it
// again.
type reportedError struct{ err error }

func (e reportedError) Error() string { return e.err.Error() }

func (e reportedError) Unwrap() error { return e.err }

// IsReported reports whether err was already shown to the user.
func IsReported(err error) bool {
	var reported reportedError
	return errors.As(err, &reported)
}

// labeledLink is one URL of a link note. A link with an empty Label prints as
// the bare URL.
type labeledLink struct{ Label, URL string }

// noteBodyPadding is the horizontal room showNote spends on its box: the
// border columns plus the message indent. A body line wider than the terminal
// minus this padding would be hard-wrapped inside the box.
const noteBodyPadding = 6

// defaultTerminalWidth is the width assumed when out is not a terminal, as the
// Rust CLI's `console` crate assumes.
const defaultTerminalWidth = 80

// noteLinks prints a titled block of labeled URLs, keeping every URL on one
// line.
//
// A note box indents each line, and a URL wider than the box would be split
// across lines with border characters in between: it stops being clickable and
// copies back broken. So the box is used only while every link fits; otherwise
// the links are printed unindented, where the terminal soft-wraps them and
// each URL stays a single selectable, clickable run.
func noteLinks(out io.Writer, title string, links []labeledLink) error {
	return noteLinksWithSection(out, title, links, "", nil)
}

// noteLinksWithSection is noteLinks with an optional second group inside the
// same note, under sectionTitle.
func noteLinksWithSection(out io.Writer, title string, links []labeledLink, sectionTitle string, sectionLinks []labeledLink) error {
	lines := sectionedLinkLines(links, sectionTitle, sectionLinks)
	if len(lines) == 0 {
		return errors.New("link notes require at least one link")
	}
	if linksFit(lines, terminalWidth(out)) {
		showNote(out, title, strings.Join(lines, "\n"))
		return nil
	}
	if _, err := io.WriteString(out, renderLinkLines(title, lines, colorsEnabled(out))); err != nil {
		return fmt.Errorf("failed to show CLI output: %w", err)
	}
	return nil
}

func terminalWidth(out io.Writer) int {
	if file, ok := out.(*os.File); ok {
		if width, _, err := term.GetSize(int(file.Fd())); err == nil && width > 0 {
			return width
		}
	}
	return defaultTerminalWidth
}

func sectionedLinkLines(links []labeledLink, sectionTitle string, sectionLinks []labeledLink) []string {
	lines := linkLines(links)
	if len(sectionLinks) > 0 {
		lines = append(lines, "", sectionTitle)
		for _, line := range linkLines(sectionLinks) {
			lines = append(lines, "  "+line)
		}
	}
	return lines
}

// linkLines is one line per link, labels padded into a column so the URLs line
// up.
func linkLines(links []labeledLink) []string {
	labelWidth := 0
	for _, link := range links {
		labelWidth = max(labelWidth, len([]rune(link.Label)))
	}
	lines := make([]string, 0, len(links))
	for _, link := range links {
		if labelWidth == 0 {
			lines = append(lines, link.URL)
			continue
		}
		lines = append(lines, link.Label+strings.Repeat(" ", labelWidth-len([]rune(link.Label)))+"  "+link.URL)
	}
	return lines
}

// linksFit reports whether every link line survives a note box unwrapped.
func linksFit(lines []string, terminalWidth int) bool {
	for _, line := range lines {
		if len([]rune(line))+noteBodyPadding > terminalWidth {
			return false
		}
	}
	return true
}

// renderLinkLines renders the unboxed form: the step heading, then the links
// at column zero so nothing but the terminal's own soft wrap touches them.
func renderLinkLines(title string, lines []string, colors bool) string {
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "%s  %s\n", styled(colors, styleGreen, "◇"), styled(colors, styleWhite, title))
	for _, line := range lines {
		rendered.WriteString(line)
		rendered.WriteString("\n")
	}
	rendered.WriteString(styled(colors, styleSupporting, "│") + "\n")
	return rendered.String()
}
