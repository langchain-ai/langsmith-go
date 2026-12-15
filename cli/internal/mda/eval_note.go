package mda

// Port of the agent note of crates/mda/src/cli_output.rs
// (SequenceItem::agent_note) as `mda evals init` uses it: guidance sections
// closed by a boxed note holding a prompt to copy. The box is cliclack's note
// (Theme::format_note_with_symbol) and its wrapping is the textwrap crate's,
// both reimplemented here for the text these notes hold.

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

// showSequenceWithAgentNote prints sections followed by a closing agent note,
// after a blank line.
func showSequenceWithAgentNote(out io.Writer, sections []SequenceItem, title, body string) error {
	rendered, err := renderSequenceWithAgentNote(sections, title, body, colorsEnabled(out), terminalWidth(out))
	if err != nil {
		return err
	}
	if _, err := io.WriteString(out, rendered); err != nil {
		return fmt.Errorf("failed to show CLI output: %w", err)
	}
	return nil
}

func renderSequenceWithAgentNote(sections []SequenceItem, title, body string, colors bool, terminalWidth int) (string, error) {
	invalid := title == "" || strings.ContainsAny(title, "\r\n") || body == ""
	for _, item := range sections {
		invalid = invalid || invalidSequenceItem(item)
	}
	if invalid {
		return "", errors.New("CLI output sequence items require a single-line title and non-empty content")
	}
	dim := func(text string) string { return styled(colors, styleSupporting, text) }

	var rendered strings.Builder
	rendered.WriteString("\n")
	for _, item := range sections {
		fmt.Fprintf(&rendered, "%s  %s\n", styled(colors, styleGreen, "◇"), styled(colors, styleWhite, item.Heading))
		for _, line := range item.SupportingLines {
			fmt.Fprintf(&rendered, "%s  %s\n", dim("│"), dim(line))
		}
		fmt.Fprintf(&rendered, "%s  \n", dim("│"))
	}

	titleLines := termwrap(title, terminalWidth-7)
	message := append([]string{""}, termwrap(body, terminalWidth-6)...)
	lastTitle := titleLines[len(titleLines)-1]
	lastHeaderWidth := utf8.RuneCountInString(lastTitle) + 3
	width := lastHeaderWidth
	for _, line := range message {
		width = max(width, utf8.RuneCountInString(line)+2)
	}
	for index, line := range titleLines[:len(titleLines)-1] {
		symbol := "│"
		if index == 0 {
			symbol = "├"
		}
		fmt.Fprintf(&rendered, "%s  %s\n", dim(symbol), dim(line))
	}
	symbol := "├"
	if len(titleLines) > 1 {
		symbol = "│"
	}
	fmt.Fprintf(&rendered, "%s  %s %s%s\n", dim(symbol), dim(lastTitle),
		dim(strings.Repeat("─", 2+width-lastHeaderWidth)), dim("╮"))
	for _, line := range message {
		fmt.Fprintf(&rendered, "%s  %s%s%s\n", dim("│"), dim(line),
			strings.Repeat(" ", width-utf8.RuneCountInString(line)), dim("│"))
	}
	rendered.WriteString(dim("└"+strings.Repeat("─", width+2)+"╯\n") + "\n")
	return rendered.String(), nil
}
