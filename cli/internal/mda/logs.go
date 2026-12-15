package mda

// Port of crates/mda/src/logs/mod.rs: `mda logs`, which reads the Agent Server
// logs of a deployed Managed Deep Agent.
//
// The command resolves the deployment by name, fetches the most recent lines,
// and then either exits or keeps streaming:
//
//   - a terminal on stdout gets a live tail (poll, print what is new, repeat);
//   - a pipe or file gets the recent lines once, so `logs > agent.log` and
//     `logs | grep ERROR` terminate.
//
// Output goes to stdout as plain lines; status messages go to stderr so the
// stream stays greppable.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"syscall"
	"time"
)

const (
	// followInterval is the delay between polls while following.
	followInterval = 3 * time.Second
	// followLimit is how many entries each follow poll asks for. Bursts larger
	// than this are drained over consecutive polls rather than dropped, so it
	// only bounds how much a single request returns.
	followLimit = 500
	// followMaxFailures is how many consecutive poll failures are tolerated
	// before giving up on a tail. Transient network blips should not end a
	// long-running `logs -f`.
	followMaxFailures = 5
	// backlogMaxPages bounds how many continuation pages the backlog fetch
	// follows when the backend stops a scan early.
	backlogMaxPages = 20
	// followEagerContinuations is how many empty continuation pages in a row a
	// tail follows without pausing. Past that it keeps following them one per
	// interval, so a backend that always reports more does not spin the tail.
	followEagerContinuations = 5
)

// LogsOptions are the user-facing options for `mda logs`.
type LogsOptions struct {
	// Path is the Managed Deep Agent project: its .env is read, and without
	// Name its agent file names the deployment.
	Path string
	// Name is the deployment name, "" for the project's agent name.
	Name string
	// Lines is how many recent lines to fetch before streaming.
	Lines uint32
	// Level is the minimum severity to show, "" for all.
	Level LogLevel
	// Follow says whether to keep streaming.
	Follow bool
	// WorkspaceID overrides LANGSMITH_WORKSPACE_ID.
	WorkspaceID string
	// HostURL overrides the host backend URL.
	HostURL string
	// EnvFile is read instead of the project .env (--env-file).
	EnvFile string

	// Auth is what the langsmith CLI resolved.
	Auth CLIAuth
	// Stdout receives log lines and Stderr status messages.
	Stdout io.Writer
	Stderr io.Writer
	// Process reads the process environment; os.Getenv when nil.
	Process func(string) string
	// followInterval overrides the poll delay in tests.
	followInterval time.Duration
}

// resolveDeploymentName is the deployment name from -n, else the authored
// agent name. Loading the project is only needed for the second case, so
// `mda logs -n my-agent` works from any directory.
func resolveDeploymentName(opts LogsOptions) (string, error) {
	if strings.TrimSpace(opts.Name) != "" {
		return NormalizeName(opts.Name)
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return "", exitcode.WithCode(err, exitcode.Input)
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return "", err
	}
	return AgentAssistantID(project)
}

// RunLogs runs the logs command end to end.
func RunLogs(ctx context.Context, opts LogsOptions) error {
	envPath := ProjectEnvPath(opts.Path, opts.EnvFile)
	env := Env{File: ParseEnvFile(envPath), Process: opts.Process, Warn: opts.Stderr}
	name, err := resolveDeploymentName(opts)
	if err != nil {
		return err
	}
	resolved, err := ResolveVerifiedContext(ctx, env, envPath, opts.Auth, opts.HostURL, opts.WorkspaceID, WorkspaceFlagHint)
	if err != nil {
		return err
	}
	client, err := resolved.Client()
	if err != nil {
		return err
	}
	deploymentID, err := ResolveDeploymentID(ctx, client, name)
	if err != nil {
		return err
	}

	// The backlog is fetched newest-first so the limit keeps the latest lines.
	// The backend bounds how much it scans per request and returns an offset
	// when it stopped early (a sparse --level filter does this), so follow it
	// until the lines are found or the scan ends.
	var entries []LogEntry
	query := LogQuery{Limit: opts.Lines, Order: LogNewest, Level: opts.Level}
	for pages := 0; pages < backlogMaxPages; pages++ {
		recent, err := client.DeploymentLogs(ctx, deploymentID, query)
		if err != nil {
			return fmt.Errorf("failed to read logs for '%s': %w", name, err)
		}
		entries = append(entries, recent.Logs...)
		if recent.NextOffset == "" || len(entries) >= int(opts.Lines) {
			break
		}
		query.Limit = opts.Lines - uint32(len(entries))
		query.Offset = recent.NextOffset
	}
	if len(entries) > int(opts.Lines) {
		entries = entries[:opts.Lines]
	}

	// Print the backlog chronologically.
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	printed, open, err := emitLogs(opts.Stdout, entries)
	if err != nil || !open {
		return err
	}

	if !opts.Follow {
		if len(entries) == 0 {
			fmt.Fprintf(opts.Stderr, "No logs found for '%s'.\n", name)
		}
		return nil
	}

	if len(entries) == 0 {
		fmt.Fprintf(opts.Stderr, "No logs yet for '%s'. Waiting for new output — press Ctrl-C to stop.\n", name)
	} else {
		fmt.Fprintf(opts.Stderr, "Tailing logs for '%s' — press Ctrl-C to stop.\n", name)
	}

	interval := opts.followInterval
	if interval == 0 {
		interval = followInterval
	}
	interrupt := InstallInterrupt(ctx)
	defer interrupt.Stop()
	since := ""
	if len(entries) > 0 {
		since = queryTimestamp(entries[len(entries)-1])
	}
	failures := 0
	// A poll that fills its page means more may already be waiting behind it,
	// so the next one runs immediately instead of after the interval.
	draining := false
	// offset continues a scan the backend stopped early. It belongs to the
	// query that produced it, so scanSince keeps that query's lower bound
	// while since moves on with what is printed.
	offset, scanSince, emptyContinuations := "", since, 0
	for {
		if !draining {
			interrupt.Sleep(interval)
		}
		if interrupt.Requested() {
			return nil
		}

		if offset == "" {
			scanSince = since
		}
		query := followQuery(scanSince, opts.Level)
		query.Offset = offset
		page, err := client.DeploymentLogs(ctx, deploymentID, query)
		if err != nil {
			if interrupt.Requested() {
				return nil
			}
			failures++
			if failures >= followMaxFailures {
				return fmt.Errorf("lost connection while tailing logs for '%s': %w", name, err)
			}
			fmt.Fprintf(opts.Stderr, "warning: could not read logs (%v); retrying\n", err)
			// An offset the backend no longer accepts must not be retried
			// forever: start the scan again from what was printed last.
			draining, offset, emptyContinuations = false, "", 0
			continue
		}
		failures = 0

		poll := nextPoll(page.Logs, printed)
		draining = poll.draining
		offset = page.NextOffset
		if offset != "" {
			// The scan is unfinished, even when this page matched nothing:
			// asking again from since would read the same empty stretch.
			if len(poll.fresh) > 0 {
				emptyContinuations = 0
			} else {
				emptyContinuations++
			}
			draining = emptyContinuations <= followEagerContinuations
		} else {
			emptyContinuations = 0
		}
		if len(poll.fresh) == 0 {
			continue
		}

		keys, open, err := emitLogs(opts.Stdout, poll.fresh)
		if err != nil || !open {
			return err
		}
		printed, since = advanceCursor(printed, since, poll.fresh, keys)
	}
}

// advanceCursor moves the follow cursor past a printed batch.
//
// When the batch ends on a newer timestamp, only its own keys can reappear in
// the next inclusive poll. When it ends on the same timestamp as since, the
// entries printed earlier at that timestamp come back too, so keep their keys.
func advanceCursor(printed map[string]struct{}, since string, fresh []LogEntry, keys map[string]struct{}) (map[string]struct{}, string) {
	nextSince := ""
	if len(fresh) > 0 {
		nextSince = queryTimestamp(fresh[len(fresh)-1])
	}
	if nextSince != "" && nextSince != since {
		return keys, nextSince
	}
	for key := range keys {
		printed[key] = struct{}{}
	}
	return printed, since
}

// followQuery builds the request for one follow poll.
//
// Unlike the backlog fetch, follow polls read oldest-first. A burst larger than
// followLimit then returns its earliest slice, and advancing since walks
// forward through the rest. Asking for the newest slice instead would skip
// every record behind it.
func followQuery(since string, level LogLevel) LogQuery {
	return LogQuery{Limit: followLimit, Order: LogOldest, StartTime: since, Level: level}
}

// logPoll is what one follow poll yields.
type logPoll struct {
	// fresh are the entries not printed by an earlier poll, oldest first.
	fresh []LogEntry
	// draining says to poll again immediately instead of waiting an interval.
	draining bool
}

// nextPoll drops the entries a previous poll already printed, and reports
// whether the page came back full, meaning more of the same burst may already
// be waiting.
func nextPoll(page []LogEntry, printed map[string]struct{}) logPoll {
	wasFull := len(page) >= followLimit
	// start_time is inclusive, so every poll re-reads the entries sharing the
	// oldest timestamp. Those are exactly what the previous poll printed last.
	var fresh []LogEntry
	for _, entry := range page {
		if _, seen := printed[dedupeKey(entry)]; !seen {
			fresh = append(fresh, entry)
		}
	}
	// A full page of nothing but duplicates cannot advance since, so back off
	// rather than spinning on an identical request.
	return logPoll{fresh: fresh, draining: wasFull && len(fresh) > 0}
}

// emitLogs writes log lines and returns the dedupe keys of everything written.
// open is false when the reader closed the pipe (for example `logs | head`).
func emitLogs(out io.Writer, entries []LogEntry) (keys map[string]struct{}, open bool, err error) {
	keys = make(map[string]struct{}, len(entries))
	// Flushing once per batch keeps a tail responsive (a batch is one poll)
	// without paying a syscall per line when dumping a large backlog.
	buffered := bufio.NewWriter(out)
	for _, entry := range entries {
		if _, err = fmt.Fprintln(buffered, formatLogEntry(entry)); err != nil {
			break
		}
		keys[dedupeKey(entry)] = struct{}{}
	}
	if err == nil {
		err = buffered.Flush()
	}
	switch {
	case err == nil:
		return keys, true, nil
	case errors.Is(err, syscall.EPIPE) || errors.Is(err, io.ErrClosedPipe):
		return nil, false, nil
	default:
		return nil, false, fmt.Errorf("failed to write logs to stdout: %w", err)
	}
}

func formatLogEntry(entry LogEntry) string {
	level := entry.Level
	if level == "" {
		level = "INFO"
	}
	if pad := 8 - len([]rune(level)); pad > 0 {
		level += strings.Repeat(" ", pad)
	}
	return fmt.Sprintf("%s  %s  %s", displayTimestamp(entry), level, entry.Message)
}

// dedupeKey identifies an entry across overlapping polls. IDs are empty on
// backends that cannot supply one, so fall back to the content of the line.
func dedupeKey(entry LogEntry) string {
	if entry.ID == "" {
		return rawTimestamp(entry) + "|" + entry.Message
	}
	return entry.ID
}

// queryTimestamp is the RFC 3339 timestamp to send as the next poll's
// inclusive lower bound, "" when the entry has none.
func queryTimestamp(entry LogEntry) string {
	if entry.Timestamp.IsEpochMillis {
		return rfc3339FromEpochMillis(entry.Timestamp.EpochMillis)
	}
	return entry.Timestamp.Text
}

func displayTimestamp(entry LogEntry) string {
	if timestamp := queryTimestamp(entry); timestamp != "" {
		return timestamp
	}
	return "-"
}

func rawTimestamp(entry LogEntry) string {
	if entry.Timestamp.IsEpochMillis {
		return strconv.FormatInt(entry.Timestamp.EpochMillis, 10)
	}
	return entry.Timestamp.Text
}

// rfc3339FromEpochMillis formats epoch milliseconds as a UTC RFC 3339
// timestamp.
func rfc3339FromEpochMillis(millis int64) string {
	return time.UnixMilli(millis).UTC().Format("2006-01-02T15:04:05.000Z")
}
