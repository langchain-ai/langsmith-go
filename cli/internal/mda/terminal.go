package mda

// The person at the keyboard. The Rust CLI draws its prompts with cliclack (a
// masked password field, a yes/no toggle, a spinner); this is the plain-line
// equivalent built on what the langsmith CLI already depends on. When a prompt
// appears, what it accepts and what happens without a terminal are the same.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"

	"golang.org/x/term"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// Terminal is how a command reads from and prompts the person running it.
type Terminal struct {
	// Stdin is where piped values and prompt answers are read from.
	Stdin io.Reader
	// Stderr receives prompts and status lines.
	Stderr io.Writer
	// StdinIsTerminal and StderrIsTerminal say whether a person is there.
	StdinIsTerminal  bool
	StderrIsTerminal bool
	// ReadPassword reads a line without echoing it; the terminal's own when nil.
	ReadPassword func() (string, error)
	// OpenBrowser opens a URL in the default browser; the system's when nil.
	OpenBrowser func(url string)

	lines *bufio.Reader
}

// NewTerminal describes the terminal behind stdin and stderr.
func NewTerminal(stdin io.Reader, stderr io.Writer) *Terminal {
	return &Terminal{
		Stdin:            stdin,
		Stderr:           stderr,
		StdinIsTerminal:  isTerminal(stdin),
		StderrIsTerminal: isTerminal(stderr),
	}
}

func isTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

func (t *Terminal) readLine() (string, error) {
	if t.lines == nil {
		t.lines = bufio.NewReader(t.Stdin)
	}
	line, err := t.lines.ReadString('\n')
	if err != nil && (line == "" || !errors.Is(err, io.EOF)) {
		if errors.Is(err, io.EOF) {
			return "", errCancelled
		}
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// password asks for a secret without echoing it. Ctrl-C at the prompt returns
// errCancelled with the terminal's echo restored.
func (t *Terminal) password(prompt string) (string, error) {
	fmt.Fprintf(t.Stderr, "%s: ", prompt)
	defer fmt.Fprintln(t.Stderr)
	if t.ReadPassword != nil {
		return t.ReadPassword()
	}
	file, ok := t.Stdin.(*os.File)
	if !ok {
		return "", errors.New("stdin is not a terminal")
	}
	fd := int(file.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	// The terminal keeps delivering Ctrl-C as SIGINT while echo is off. Left
	// to the default action it would end the process before ReadPassword
	// restores the terminal, and the shell would stay without echo.
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	return readSecret(
		func() (string, error) {
			value, err := term.ReadPassword(fd)
			return string(value), err
		},
		func() { _ = term.Restore(fd, state) },
		interrupts,
	)
}

// readSecret returns what read returns, unless an interrupt arrives first:
// then it calls restore and returns errCancelled, leaving read behind.
func readSecret(read func() (string, error), restore func(), interrupts <-chan os.Signal) (string, error) {
	type result struct {
		value string
		err   error
	}
	results := make(chan result, 1)
	go func() {
		value, err := read()
		results <- result{value, err}
	}()
	select {
	case got := <-results:
		return got.value, got.err
	case <-interrupts:
		restore()
		return "", errCancelled
	}
}

// confirm asks a yes/no question that defaults to no.
func (t *Terminal) confirm(prompt string) (bool, error) {
	fmt.Fprintf(t.Stderr, "%s [y/N] ", prompt)
	answer, err := t.readLine()
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

// confirmWithDefault asks a yes/no question whose answer is initial when the
// person only presses Enter, as cliclack's confirm with an initial value.
func (t *Terminal) confirmWithDefault(prompt string, initial bool) (bool, error) {
	hint := "[y/N]"
	if initial {
		hint = "[Y/n]"
	}
	fmt.Fprintf(t.Stderr, "%s %s ", prompt, hint)
	answer, err := t.readLine()
	if err != nil {
		return false, err
	}
	switch strings.ToLower(strings.TrimSpace(answer)) {
	case "":
		return initial, nil
	case "y", "yes":
		return true, nil
	}
	return false, nil
}

// selectOption is one answer selectOne offers: its label and an optional hint.
type selectOption struct{ label, hint string }

// selectOne asks the person to pick one of options by its number and returns
// its index. Enter alone picks the first, the one cliclack's select starts
// on. Closing the prompt returns errCancelled.
func (t *Terminal) selectOne(prompt string, options []selectOption) (int, error) {
	fmt.Fprintln(t.Stderr, prompt)
	for index, option := range options {
		if option.hint == "" {
			fmt.Fprintf(t.Stderr, "  %d. %s\n", index+1, option.label)
		} else {
			fmt.Fprintf(t.Stderr, "  %d. %s (%s)\n", index+1, option.label, option.hint)
		}
	}
	for {
		fmt.Fprintf(t.Stderr, "Choose 1-%d [1]: ", len(options))
		answer, err := t.readLine()
		if err != nil {
			return 0, err
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return 0, nil
		}
		if choice, err := strconv.Atoi(answer); err == nil && choice >= 1 && choice <= len(options) {
			return choice - 1, nil
		}
	}
}

// selectMany asks the person to pick any of options by their numbers,
// separated by commas or spaces, and returns their indexes in option order.
// Enter alone picks initial, the ones cliclack's multiselect starts with, and
// "none" picks nothing. Closing the prompt returns errCancelled.
func (t *Terminal) selectMany(prompt string, options []selectOption, initial []int) ([]int, error) {
	fmt.Fprintln(t.Stderr, prompt)
	for index, option := range options {
		if option.hint == "" {
			fmt.Fprintf(t.Stderr, "  %d. %s\n", index+1, option.label)
		} else {
			fmt.Fprintf(t.Stderr, "  %d. %s (%s)\n", index+1, option.label, option.hint)
		}
	}
	defaults := make([]string, 0, len(initial))
	for _, index := range initial {
		defaults = append(defaults, strconv.Itoa(index+1))
	}
	for {
		fmt.Fprintf(t.Stderr, "Choose any of 1-%d, comma-separated, or none [%s]: ", len(options), strings.Join(defaults, ","))
		answer, err := t.readLine()
		if err != nil {
			return nil, err
		}
		answer = strings.TrimSpace(answer)
		if answer == "" {
			return initial, nil
		}
		if strings.EqualFold(answer, "none") {
			return nil, nil
		}
		picked := make([]bool, len(options))
		valid := true
		for _, field := range strings.FieldsFunc(answer, func(r rune) bool { return r == ',' || r == ' ' }) {
			choice, err := strconv.Atoi(field)
			if err != nil || choice < 1 || choice > len(options) {
				valid = false
				break
			}
			picked[choice-1] = true
		}
		if !valid {
			continue
		}
		var chosen []int
		for index, yes := range picked {
			if yes {
				chosen = append(chosen, index)
			}
		}
		return chosen, nil
	}
}

// waitForEnter shows prompt and waits for Enter, or for done to close (the
// person pressed Ctrl-C), which returns errCancelled. A plain read would keep
// the prompt open until Enter, whatever was pressed.
func (t *Terminal) waitForEnter(prompt string, done <-chan struct{}) error {
	fmt.Fprintf(t.Stderr, "%s ", prompt)
	read := make(chan error, 1)
	go func() {
		_, err := t.readLine()
		read <- err
	}()
	select {
	case err := <-read:
		return err
	case <-done:
		fmt.Fprintln(t.Stderr)
		return errCancelled
	}
}

func (t *Terminal) openBrowser(url string) {
	if t.OpenBrowser != nil {
		t.OpenBrowser(url)
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	// Best effort: the URL is already printed for the person to open.
	_ = cmd.Run()
}

// errCancelled is the person asking to stop: Ctrl-C, or closing a prompt. The
// Rust CLI ends a cancelled command quietly with a success status, and so does
// the cmd package (see IsCancellation).
var errCancelled = procutil.ErrCancelled

// IsCancellation reports whether err is the person cancelling the command
// rather than the command failing.
func IsCancellation(err error) bool {
	return errors.Is(err, errCancelled)
}
