package agentserver

// Port of langgraph_cli/progress.py: the one-line status shown while a
// command waits on docker.

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/term"
)

// Progress shows what a command is doing: a spinner with a message on a
// terminal, and otherwise each new message as a line on stderr.
type Progress struct {
	stdout io.Writer
	stderr io.Writer
	tty    bool

	// elapsed appends the time since the start to the message on a terminal.
	elapsed bool
	started time.Time

	mu      sync.Mutex
	message string
	stop    chan struct{}
	done    chan struct{}
}

const spinnerDelay = 100 * time.Millisecond

// StartProgress starts showing message. Stop must be called when the work is
// done.
func StartProgress(stdout, stderr io.Writer, message string) *Progress {
	return startProgress(stdout, stderr, message, false)
}

// StartProgressElapsed is StartProgress with the elapsed time after the
// message on a terminal, as in "Building... (1m 05s)".
func StartProgressElapsed(stdout, stderr io.Writer, message string) *Progress {
	return startProgress(stdout, stderr, message, true)
}

// formatElapsed is "1m 05s", or "5s" under a minute.
func formatElapsed(elapsed time.Duration) string {
	mins, secs := int(elapsed.Seconds())/60, int(elapsed.Seconds())%60
	if mins > 0 {
		return fmt.Sprintf("%dm %02ds", mins, secs)
	}
	return fmt.Sprintf("%ds", secs)
}

func startProgress(stdout, stderr io.Writer, message string, elapsed bool) *Progress {
	p := &Progress{stdout: stdout, stderr: stderr, message: message, elapsed: elapsed, started: time.Now()}
	if file, ok := stdout.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		p.tty = true
		p.stop = make(chan struct{})
		p.done = make(chan struct{})
		go p.spin()
	}
	return p
}

func (p *Progress) spin() {
	defer close(p.done)
	frames := `|/-\`
	for i := 0; ; i++ {
		p.mu.Lock()
		message := p.message
		if message != "" && p.elapsed {
			message = fmt.Sprintf("%s (%s)", message, formatElapsed(time.Since(p.started)))
		}
		if message != "" {
			fmt.Fprintf(p.stdout, "%c %s", frames[i%len(frames)], message)
		}
		p.mu.Unlock()
		select {
		case <-p.stop:
		case <-time.After(spinnerDelay):
		}
		if message != "" {
			// Wipe the spinner and message so the next write starts clean.
			width := len([]rune(message)) + 2
			p.mu.Lock()
			fmt.Fprint(p.stdout, strings.Repeat("\b", width)+strings.Repeat(" ", width)+strings.Repeat("\b", width))
			p.mu.Unlock()
		}
		select {
		case <-p.stop:
			return
		default:
		}
	}
}

// Set changes the message. An empty one hides the spinner, so the command
// can print lines of its own.
func (p *Progress) Set(message string) {
	if !p.tty {
		if message != "" {
			fmt.Fprintln(p.stderr, message)
		}
		return
	}
	p.mu.Lock()
	p.message = message
	p.mu.Unlock()
	if message == "" {
		// Let the spinner finish wiping the line it has on screen.
		time.Sleep(2 * spinnerDelay)
	}
}

// Stop ends the spinner and clears its line.
func (p *Progress) Stop() {
	if !p.tty {
		return
	}
	select {
	case <-p.stop:
	default:
		close(p.stop)
	}
	<-p.done
}
