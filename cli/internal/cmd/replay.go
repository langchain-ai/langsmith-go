package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/output"
	"github.com/spf13/cobra"
)

// replayMaxCases caps how many traces one replay runs.
const replayMaxCases = 50

// replayMaxCapture caps how much of the start and of the end of each of a
// case's stdout and stderr is kept: the start for the output preview, the end
// for the error that ended the process.
const replayMaxCapture = 64 << 10

// Flag defaults, also used to keep non-default flags in suggested commands.
const (
	replayDefaultFindings    = 3
	replayDefaultSamples     = 3
	replayDefaultTimeout     = 2 * time.Minute
	replayDefaultConcurrency = 2
)

// replayVerdictRank orders verdicts from best to worst for --fail-on.
var replayVerdictRank = map[string]int{"fixed": 0, "partially_fixed": 1, "not_fixed": 2, "not_run": 3}

// Case statuses. A case whose production trace did not fail "passes" rather
// than being "fixed".
const (
	replayFixed            = "fixed"
	replayPasses           = "passes"
	replayStillFailing     = "still_failing"
	replayFailsDifferently = "fails_differently"
	replayTimedOut         = "timed_out"
	replaySkipped          = "skipped"
	replayNotRun           = "not_run"
)

type replayOptions struct {
	project      string
	projectID    string
	since        string
	before       string
	lastNMinutes int
	filter       string
	sample       int
	finding      int
	findings     int
	samples      int
	traceIDs     []string
	timeout      time.Duration
	concurrency  int
	traceProject string
	dryRun       bool
	failOn       string
	outputFile   string
	command      []string
}

func newReplayCmd() *cobra.Command {
	var o replayOptions
	cmd := &cobra.Command{
		Use:   "replay -- COMMAND [ARGS...]",
		Short: "Re-run failed production traces against your app to check a fix before shipping it",
		Long: `Re-run failed production traces against your app and report which failures
are fixed, which still fail the same way, and which now fail differently.

Cases are the evidence traces of the window's failure clusters, numbered as
'langsmith investigate' numbers its findings for the same window, --filter and
--sample (--finding picks one, otherwise the largest --findings), or the traces
given with --trace-ids. For each case, COMMAND runs once (directly, not through
a shell) with the trace's root inputs as a JSON object on stdin. Exit 0 means
the case succeeded. On a non-zero exit, the last line of stderr (or stdout) is
the new error: it is still_failing when it has the production failure's
exception type or likely cause, and fails_differently otherwise.

The command gets these environment variables in addition to yours:
  LANGSMITH_REPLAY=1                 set it to stub out side effects (emails, writes)
  LANGSMITH_REPLAY_TRACE_ID          the production trace being replayed
  LANGSMITH_PROJECT, LANGSMITH_TRACING=true   with --trace-project
  LANGSMITH_TRACING=false, LANGCHAIN_TRACING_V2=false   without it, so
                                     replays never trace into the project
                                     they replay

Replaying production inputs runs your app for real. List the cases with
--dry-run first, and keep side effects behind LANGSMITH_REPLAY. Replays are
traced only to --trace-project.

A case is fixed when its production trace failed at the root and the command
now exits 0. A finding's failure in a child run that the app recovered from
leaves the root successful, so such a case passes rather than being fixed.
The verdict is fixed when every replayed case succeeds, not_fixed when none
does, partially_fixed in between, and not_run when nothing ran. The command
exits 0 whatever the verdict unless --fail-on is set: then it prints the report
and exits 1 when the verdict is that bad or worse (not_run counts as worst), so
it can gate CI.

Examples:
  langsmith replay --project my-app --dry-run
  langsmith replay --project my-app -- python replay.py
  langsmith replay --project my-app --fail-on partially_fixed -- python replay.py
  langsmith replay --project my-app --finding 1 --trace-project my-app-replay -- python replay.py
  langsmith replay --project-id <uuid> --trace-ids <trace-id>,<trace-id> -- node replay.js`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dash := cmd.ArgsLenAtDash(); dash >= 0 {
				if dash > 0 {
					return fmt.Errorf("unexpected arguments before --: %s", strings.Join(args[:dash], " "))
				}
				o.command = args[dash:]
			} else if len(args) > 0 {
				return fmt.Errorf("put the command after --, e.g. langsmith replay --project my-app -- %s", strings.Join(args, " "))
			}
			c, err := getClient()
			if err != nil {
				return err
			}
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			// Each case runs in its own process group, out of reach of the
			// terminal's Ctrl-C, so an interrupt kills it here.
			ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()
			go func() {
				<-ctx.Done()
				stop()
			}()
			report, err := runReplay(ctx, c, o, time.Now().UTC())
			if report == nil {
				return err
			}
			if GetFormat() == "pretty" && o.outputFile == "" {
				printReplayPretty(os.Stdout, report)
			} else if jerr := output.OutputJSON(report, o.outputFile); jerr != nil {
				return errors.Join(err, jerr)
			}
			if err != nil {
				output.PrintError(err.Error())
				return ReportedError{Err: err}
			}
			return nil
		},
	}

	addProjectFlags(cmd, &o.project, &o.projectID)
	cmd.Flags().StringVar(&o.since, "since", "", "Window start, RFC 3339 or YYYY-MM-DD (default: 24h before --before)")
	cmd.Flags().StringVar(&o.before, "before", "", "Window end, RFC 3339 or YYYY-MM-DD (default: now)")
	cmd.Flags().IntVar(&o.lastNMinutes, "last-n-minutes", 0, "Window = the last N minutes (overrides --since)")
	cmd.Flags().StringVar(&o.filter, "filter", "", filterFlagUsage+". Applied when reading failures")
	cmd.Flags().IntVar(&o.sample, "sample", defaultFailureSample, "Newest failed runs to read to build the clusters")
	cmd.Flags().IntVar(&o.finding, "finding", 0, "Replay only this finding, numbered as in investigate")
	cmd.Flags().IntVar(&o.findings, "findings", replayDefaultFindings, "Largest findings to replay when --finding is not set")
	cmd.Flags().IntVar(&o.samples, "samples", replayDefaultSamples, "Traces to replay per finding")
	cmd.Flags().StringSliceVar(&o.traceIDs, "trace-ids", nil, "Replay these traces instead of findings (comma-separated)")
	cmd.Flags().DurationVar(&o.timeout, "timeout", replayDefaultTimeout, "Time limit for each case")
	cmd.Flags().IntVar(&o.concurrency, "concurrency", replayDefaultConcurrency, "Cases to run at once (1-16)")
	cmd.Flags().StringVar(&o.traceProject, "trace-project", "", "Set LANGSMITH_PROJECT for the command so its runs are traced there")
	cmd.Flags().BoolVar(&o.dryRun, "dry-run", false, "List the cases and their input sizes without running anything")
	cmd.Flags().StringVar(&o.failOn, "fail-on", "", "Exit 1 when the verdict is this bad or worse: partially_fixed or not_fixed")
	cmd.Flags().StringVarP(&o.outputFile, "output", "o", "", "Write JSON output to a file")
	cmd.MarkFlagsMutuallyExclusive("since", "last-n-minutes")
	cmd.MarkFlagsMutuallyExclusive("trace-ids", "finding")
	return cmd
}

// replayReport is the JSON output of `langsmith replay`.
type replayReport struct {
	Project  projectRef      `json:"project"`
	Window   timeWindow      `json:"window"`
	Command  []string        `json:"command"`
	DryRun   bool            `json:"dry_run"`
	Verdict  string          `json:"verdict"`
	Summary  replaySummary   `json:"summary"`
	Findings []replayFinding `json:"findings"`
	Cases    []replayCase    `json:"cases"`
	// OmittedCases is how many selected traces were left out by replayMaxCases.
	OmittedCases int           `json:"omitted_cases,omitempty"`
	Next         []nextCommand `json:"next"`
}

// replayFinding is one failure cluster that was replayed.
type replayFinding struct {
	Finding     int           `json:"finding"`
	Run         string        `json:"run"`
	Error       string        `json:"error"`
	LikelyCause string        `json:"likely_cause"`
	Result      replaySummary `json:"result"`
}

type replayCase struct {
	TraceID         string         `json:"trace_id"`
	Finding         int            `json:"finding,omitempty"`
	RootName        string         `json:"root_name,omitempty"`
	Original        replayOriginal `json:"original"`
	Status          string         `json:"status"`
	ExitCode        *int           `json:"exit_code,omitempty"`
	DurationSeconds float64        `json:"duration_seconds,omitempty"`
	Error           string         `json:"error,omitempty"`
	LikelyCause     string         `json:"likely_cause,omitempty"`
	OutputPreview   string         `json:"output_preview,omitempty"`
	InputBytes      int            `json:"input_bytes"`
	SkipReason      string         `json:"skip_reason,omitempty"`

	inputs []byte
}

// replayOriginal is how a replayed trace failed in production. Failed is
// whether its root failed; Error is the failure a non-zero replay is compared
// with: the finding's, which can be a child run's the root recovered from, or
// the root's own for --trace-ids.
type replayOriginal struct {
	Failed      bool   `json:"failed"`
	Error       string `json:"error,omitempty"`
	LikelyCause string `json:"likely_cause,omitempty"`

	errType string
}

func originalFromError(raw string) replayOriginal {
	if strings.TrimSpace(raw) == "" {
		return replayOriginal{}
	}
	sig := parseErrorSignature(raw)
	cause, _ := classifyFailure(sig, "")
	return replayOriginal{Failed: true, Error: sig.display, LikelyCause: cause, errType: sig.errType}
}

// replaySummary counts cases by status.
type replaySummary struct {
	Cases            int `json:"cases"`
	Replayed         int `json:"replayed"`
	Fixed            int `json:"fixed"`
	Passes           int `json:"passes"`
	StillFailing     int `json:"still_failing"`
	FailsDifferently int `json:"fails_differently"`
	TimedOut         int `json:"timed_out"`
	Skipped          int `json:"skipped"`
}

func (s *replaySummary) add(status string) {
	s.Cases++
	switch status {
	case replayFixed:
		s.Fixed++
	case replayPasses:
		s.Passes++
	case replayStillFailing:
		s.StillFailing++
	case replayFailsDifferently:
		s.FailsDifferently++
	case replayTimedOut:
		s.TimedOut++
	case replaySkipped:
		s.Skipped++
	}
	if status != replaySkipped && status != replayNotRun {
		s.Replayed++
	}
}

// verdict is fixed when every replayed case succeeds, not_fixed when none
// does, partially_fixed in between, and not_run when nothing was replayed.
func (s replaySummary) verdict() string {
	ok := s.Fixed + s.Passes
	switch {
	case s.Replayed == 0:
		return "not_run"
	case ok == s.Replayed:
		return "fixed"
	case ok == 0:
		return "not_fixed"
	default:
		return "partially_fixed"
	}
}

func runReplay(ctx context.Context, c *client.Client, o replayOptions, now time.Time) (*replayReport, error) {
	if len(o.command) == 0 && !o.dryRun {
		return nil, errors.New("pass the command to replay against after --, e.g. langsmith replay --project my-app -- python replay.py (or use --dry-run)")
	}
	if o.concurrency < 1 || o.concurrency > 16 {
		return nil, errors.New("--concurrency must be between 1 and 16")
	}
	if o.timeout <= 0 {
		return nil, errors.New("--timeout must be positive")
	}
	if o.failOn != "" && o.failOn != "partially_fixed" && o.failOn != "not_fixed" {
		return nil, fmt.Errorf("--fail-on must be partially_fixed or not_fixed, not %q", o.failOn)
	}
	if o.sample <= 0 || o.findings <= 0 || o.samples <= 0 || o.finding < 0 {
		return nil, errors.New("--sample, --findings and --samples must be positive, and --finding not negative")
	}
	for _, id := range o.traceIDs {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("invalid trace ID %q: must be a UUID", id)
		}
	}
	if err := validateRawFilter(o.filter); err != nil {
		return nil, err
	}
	window, _, err := investigateWindows(investigateOptions{since: o.since, before: o.before, lastNMinutes: o.lastNMinutes, baseline: "1h"}, now)
	if err != nil {
		return nil, err
	}
	sessionID, err := resolveSessionID(ctx, c, o.project, o.projectID, "replay")
	if err != nil {
		return nil, err
	}

	r := &replayReport{
		Project: projectRef{ID: sessionID, Name: ResolveProject(o.project)},
		Window:  window, Command: o.command, DryRun: o.dryRun,
		Findings: []replayFinding{}, Cases: []replayCase{}, Next: []nextCommand{},
	}
	if o.projectID != "" {
		r.Project.Name = ""
	}
	if r.Command == nil {
		r.Command = []string{}
	}

	cases, findings, err := selectReplayCases(ctx, c, sessionID, window, o)
	if err != nil {
		return nil, err
	}
	if len(cases) > replayMaxCases {
		r.OmittedCases = len(cases) - replayMaxCases
		cases = cases[:replayMaxCases]
	}
	if err := loadReplayInputs(ctx, c, sessionID, window, cases, len(o.traceIDs) > 0); err != nil {
		return nil, err
	}

	var runErr error
	if !o.dryRun {
		runErr = executeReplay(ctx, cases, o)
	}

	for _, cs := range cases {
		r.Summary.add(cs.Status)
		for i := range findings {
			if findings[i].Finding == cs.Finding {
				findings[i].Result.add(cs.Status)
			}
		}
	}
	r.Cases, r.Findings = cases, findings
	r.Verdict = r.Summary.verdict()
	r.Next = replayNext(r, o)
	if runErr == nil && o.failOn != "" && !o.dryRun && replayVerdictRank[r.Verdict] >= replayVerdictRank[o.failOn] {
		runErr = fmt.Errorf("replay verdict is %s (--fail-on %s)", r.Verdict, o.failOn)
	}
	return r, runErr
}

// selectReplayCases picks the traces given with --trace-ids, or the evidence
// traces of the window's failure clusters, numbered as investigate numbers
// its findings.
func selectReplayCases(ctx context.Context, c *client.Client, sessionID string, w timeWindow, o replayOptions) ([]replayCase, []replayFinding, error) {
	findings := []replayFinding{}
	if len(o.traceIDs) > 0 {
		cases := make([]replayCase, len(o.traceIDs))
		for i, id := range o.traceIDs {
			cases[i] = replayCase{TraceID: id}
		}
		return cases, findings, nil
	}
	fails, err := fetchFailedRuns(ctx, c, sessionID, w, o.filter, o.sample)
	if err != nil {
		return nil, nil, err
	}
	clusters := clusterFailures(fails, o.samples).Clusters
	if o.finding > len(clusters) {
		return nil, nil, fmt.Errorf("--finding %d: the window has %s", o.finding, plural(len(clusters), "finding"))
	}
	var cases []replayCase
	for i, cl := range clusters {
		n := i + 1
		if (o.finding > 0 && n != o.finding) || (o.finding == 0 && n > o.findings) {
			continue
		}
		orig := replayOriginal{Failed: true, Error: cl.Error, LikelyCause: cl.LikelyCause, errType: cl.ErrorType}
		findings = append(findings, replayFinding{Finding: n, Run: cl.Run, Error: cl.Error, LikelyCause: cl.LikelyCause})
		for _, tid := range cl.SampleTraces {
			cases = append(cases, replayCase{TraceID: tid, Finding: n, Original: orig})
		}
	}
	return cases, findings, nil
}

// replayReadStart is where the root-run read starts. A root may start before
// the window that its failing child run is in, so it starts a day earlier.
// Trace IDs given explicitly can be from any time: LangSmith's are UUIDv7,
// which carry their start time, so the read starts at the earliest of them.
func replayReadStart(w timeWindow, cases []replayCase, explicit bool) (start time.Time, bounded bool) {
	start = w.Start.Add(-24 * time.Hour)
	if !explicit {
		return start, true
	}
	bounded = true
	for _, cs := range cases {
		u, err := uuid.Parse(cs.TraceID)
		if err != nil || u.Version() != 7 {
			bounded = false
			continue
		}
		sec, nsec := u.Time().UnixTime()
		if t := time.Unix(sec, nsec).Add(-time.Minute); t.Before(start) {
			start = t
		}
	}
	return start, bounded
}

// loadReplayInputs reads each case's root run (whose ID is the trace ID) for
// its inputs, and for --trace-ids cases its error.
func loadReplayInputs(ctx context.Context, c *client.Client, sessionID string, w timeWindow, cases []replayCase, explicit bool) error {
	readStart, bounded := replayReadStart(w, cases, explicit)
	roots := map[string]langsmith.RunSchema{}
	for start := 0; start < len(cases); start += maxV2PageSize {
		batch := cases[start:min(start+maxV2PageSize, len(cases))]
		ids := make([]string, len(batch))
		for i, cs := range batch {
			ids[i] = cs.TraceID
		}
		params := langsmith.RunQueryParams{
			IsRoot:    langsmith.F(true),
			ID:        langsmith.F(ids),
			StartTime: langsmith.F(readStart),
			Select: langsmith.F([]langsmith.RunQueryParamsSelect{
				langsmith.RunQueryParamsSelectID, langsmith.RunQueryParamsSelectTraceID,
				langsmith.RunQueryParamsSelectName, langsmith.RunQueryParamsSelectInputs,
				langsmith.RunQueryParamsSelectError,
			}),
		}
		v2Selects := []langsmith.RunSelectField{
			langsmith.RunSelectFieldID, langsmith.RunSelectFieldTraceID,
			langsmith.RunSelectFieldName, langsmith.RunSelectFieldInputs,
			langsmith.RunSelectFieldError,
		}
		runs, err := queryRunsAuto(ctx, c, params, v2Selects, sessionID, len(ids), 0)
		if err != nil {
			return fmt.Errorf("reading the traces' inputs: %w", err)
		}
		for _, run := range runs {
			tid := run.TraceID
			if tid == "" {
				tid = run.ID
			}
			roots[tid] = run
		}
	}
	for i := range cases {
		cs := &cases[i]
		root, ok := roots[cs.TraceID]
		if !ok {
			cs.Status, cs.SkipReason = replaySkipped, "root run not found in the project"
			if !bounded {
				cs.SkipReason += fmt.Sprintf(" since %s; pass --since if the trace is older", readStart.Format(time.RFC3339))
			}
			continue
		}
		cs.RootName = root.Name
		if cs.Finding == 0 {
			cs.Original = originalFromError(root.Error)
		} else {
			// A finding can be a child run's failure that the app recovered
			// from; only a trace whose root failed can be fixed by the replay.
			cs.Original.Failed = strings.TrimSpace(root.Error) != ""
		}
		if root.Inputs == nil {
			cs.Status, cs.SkipReason = replaySkipped, "root run has no inputs"
			continue
		}
		b, err := json.Marshal(root.Inputs)
		if err != nil {
			cs.Status, cs.SkipReason = replaySkipped, "inputs are not JSON"
			continue
		}
		cs.inputs, cs.InputBytes, cs.Status = b, len(b), replayNotRun
	}
	return nil
}

// executeReplay runs the command for every case that has inputs, at most
// o.concurrency at a time. It returns an error only when the command could
// not be started or the replay was interrupted.
func executeReplay(ctx context.Context, cases []replayCase, o replayOptions) error {
	// Later entries override inherited ones, so an exported LANGSMITH_PROJECT
	// pointing at production can't receive the replays.
	base := append(os.Environ(), "LANGSMITH_REPLAY=1")
	if o.traceProject != "" {
		base = append(base, "LANGSMITH_PROJECT="+o.traceProject, "LANGSMITH_TRACING=true", "LANGCHAIN_TRACING_V2=true")
	} else {
		base = append(base, "LANGSMITH_TRACING=false", "LANGCHAIN_TRACING_V2=false")
	}
	var (
		wg       sync.WaitGroup
		startErr atomic.Value
		sem      = make(chan struct{}, o.concurrency)
	)
schedule:
	for i := range cases {
		cs := &cases[i]
		if cs.Status != replayNotRun {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break schedule
		}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			env := append(append([]string{}, base...), "LANGSMITH_REPLAY_TRACE_ID="+cs.TraceID)
			res := runReplayCommand(ctx, o.command, cs.inputs, env, o.timeout)
			switch {
			case res.startErr != nil:
				startErr.CompareAndSwap(nil, res.startErr)
				cs.Status, cs.SkipReason = replaySkipped, "command did not start"
				return
			case res.canceled:
				cs.Status, cs.SkipReason = replaySkipped, "interrupted"
				return
			}
			judgeReplay(cs, res)
		}()
	}
	wg.Wait()
	for i := range cases {
		if cases[i].Status == replayNotRun && ctx.Err() != nil {
			cases[i].Status, cases[i].SkipReason = replaySkipped, "interrupted"
		}
	}
	if err, _ := startErr.Load().(error); err != nil {
		return fmt.Errorf("running %s: %w", o.command[0], err)
	}
	if ctx.Err() != nil {
		return fmt.Errorf("replay interrupted: %w", ctx.Err())
	}
	return nil
}

type replayExec struct {
	exitCode int
	stdout   string // start of stdout, for the preview
	// stdoutTail and stderrTail are the ends of the streams, where the error
	// that ended the process is.
	stdoutTail string
	stderrTail string
	duration   time.Duration
	timedOut   bool
	canceled   bool
	startErr   error
}

// headTailBuffer keeps the first and the last max bytes written to it.
type headTailBuffer struct {
	head, tail []byte
	max        int
}

func (b *headTailBuffer) Write(p []byte) (int, error) {
	if room := b.max - len(b.head); room > 0 {
		b.head = append(b.head, p[:min(len(p), room)]...)
	}
	b.tail = append(b.tail, p...)
	if over := len(b.tail) - b.max; over > 0 {
		b.tail = append(b.tail[:0:0], b.tail[over:]...)
	}
	return len(p), nil
}

// runReplayCommand runs command directly (never through a shell) with stdin
// and env, in its own process group so a timeout kills its children too.
func runReplayCommand(ctx context.Context, command []string, stdin []byte, env []string, timeout time.Duration) replayExec {
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	proc := exec.CommandContext(runCtx, command[0], command[1:]...)
	proc.Stdin = bytes.NewReader(stdin)
	proc.Env = env
	setExampleCommandTreeKill(proc)
	var killed atomic.Bool
	treeKill := proc.Cancel
	proc.Cancel = func() error {
		killed.Store(true)
		return treeKill()
	}
	proc.WaitDelay = exampleWaitDelay
	stdout, stderr := &headTailBuffer{max: replayMaxCapture}, &headTailBuffer{max: replayMaxCapture}
	proc.Stdout, proc.Stderr = stdout, stderr

	start := time.Now()
	err := proc.Run()
	res := replayExec{duration: time.Since(start), stdout: string(stdout.head), stdoutTail: string(stdout.tail), stderrTail: string(stderr.tail)}
	var exitErr *exec.ExitError
	switch {
	case runCtx.Err() == context.DeadlineExceeded && ctx.Err() == nil:
		res.timedOut, res.exitCode = true, -1
	case err != nil && ctx.Err() != nil && (killed.Load() || proc.Process == nil):
		res.canceled = true
	case errors.As(err, &exitErr):
		res.exitCode = exitErr.ExitCode()
	case err != nil:
		res.startErr = err
	}
	return res
}

// judgeReplay sets a case's status from its run. A non-zero exit is the same
// failure as in production when its last output line has the same exception
// type or the same likely cause.
func judgeReplay(cs *replayCase, res replayExec) {
	code := res.exitCode
	cs.ExitCode, cs.DurationSeconds = &code, jsonSeconds(res.duration)
	switch {
	case res.timedOut:
		cs.ExitCode = nil
		cs.Status, cs.Error, cs.LikelyCause = replayTimedOut, "timed out", "Timeout"
		return
	case res.exitCode == 0:
		cs.Status = replayPasses
		if cs.Original.Failed {
			cs.Status = replayFixed
		}
		cs.OutputPreview = truncate(strings.TrimSpace(res.stdout), 200)
		return
	}
	line := lastErrorLine(res.stderrTail)
	if line == "" {
		line = lastErrorLine(res.stdoutTail)
	}
	if line == "" {
		line = fmt.Sprintf("exit status %d", res.exitCode)
	}
	sig := parseErrorSignature(line)
	cause, _ := classifyFailure(sig, "")
	cs.Status, cs.Error, cs.LikelyCause = replayFailsDifferently, sig.display, cause
	if cs.Original.Error == "" {
		return
	}
	sameType := sig.errType != "" && sig.errType == cs.Original.errType
	sameCause := cause != "Unclassified" && cause == cs.Original.LikelyCause
	if sameType || sameCause {
		cs.Status = replayStillFailing
	}
}

// trailerLineRe matches lines a runtime prints after the error that ended the
// process: Node.js's version footer and stack frames ("at fn (file:1:2)").
var (
	trailerLineRe     = regexp.MustCompile(`^(Node\.js v\d|at \S)`)
	nodeVersionLineRe = regexp.MustCompile(`^Node\.js v\d`)
)

// countBraces counts the { and } in a line of Node.js's inspect output,
// ignoring those inside quoted strings.
func countBraces(l string) (opens, closes int) {
	var quote rune
	escaped := false
	for _, r := range l {
		switch {
		case escaped:
			escaped = false
		case r == '\\':
			escaped = true
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case r == '\'' || r == '"' || r == '`':
			quote = r
		case r == '{':
			opens++
		case r == '}':
			closes++
		}
	}
	return opens, closes
}

// lastErrorLine is the last line of output, skipping blank lines, stack frames
// and runtime footers printed after the error. That is the exception for
// Python, whose traceback ends with it, and for Node.js, which prints the
// stack, then the exception's own properties in braces, then its version
// after it. The property block is skipped only after a Node.js footer, so
// other output ending in a brace (pretty-printed JSON) is read as it is.
func lastErrorLine(s string) string {
	lines := strings.Split(s, "\n")
	nodeFooter, depth := false, 0
	for i := len(lines) - 1; i >= 0; i-- {
		l := strings.TrimSpace(lines[i])
		switch {
		case l == "":
			continue
		case depth > 0:
			// Inside the property block, which can nest objects: the line
			// that brings the depth back to zero opens the outer block.
			opens, closes := countBraces(l)
			depth += closes - opens
			if depth <= 0 {
				depth = 0
				if head := strings.TrimSpace(strings.TrimSuffix(l, "{")); head != "" && !trailerLineRe.MatchString(head) {
					return head
				}
			}
			continue
		case nodeVersionLineRe.MatchString(l):
			nodeFooter = true
			continue
		case nodeFooter && l == "}":
			depth = 1
			continue
		case trailerLineRe.MatchString(l):
			continue
		}
		return l
	}
	return ""
}

func jsonSeconds(d time.Duration) float64 {
	f, _ := jsonFloat(d.Seconds(), 2).(float64)
	return f
}

func replayNext(r *replayReport, o replayOptions) []nextCommand {
	next := []nextCommand{}
	if r.DryRun {
		cmd := fmt.Sprintf("langsmith replay %s --since %s --before %s%s",
			projectArg(r.Project.ID), r.Window.Start.Format(time.RFC3339), r.Window.End.Format(time.RFC3339), optArg("filter", o.filter))
		switch {
		case len(o.traceIDs) > 0:
			cmd += " --trace-ids " + strings.Join(o.traceIDs, ",")
		case o.finding > 0:
			cmd += fmt.Sprintf(" --finding %d", o.finding)
		}
		cmd += replayFlagArgs(o)
		next = append(next, nextCommand{Description: "Run the replay against your fix (replace COMMAND)", Command: cmd + " -- COMMAND"})
		return next
	}
	seen := map[int]bool{}
	for _, cs := range r.Cases {
		if cs.Status != replayStillFailing && cs.Status != replayFailsDifferently && cs.Status != replayTimedOut {
			continue
		}
		if seen[cs.Finding] {
			continue
		}
		seen[cs.Finding] = true
		next = append(next, nextCommand{
			Description: "Inspect a production trace that still fails",
			Command:     fmt.Sprintf("langsmith traces get %s %s --include-io", cs.TraceID, projectArg(r.Project.ID)),
		})
	}
	if o.traceProject != "" && r.Summary.StillFailing+r.Summary.FailsDifferently+r.Summary.TimedOut > 0 {
		next = append(next, nextCommand{
			Description: "List the failing replay runs",
			Command:     fmt.Sprintf("langsmith runs list --project %s --error --last-n-minutes 60", shellArg(o.traceProject)),
		})
	}
	if r.Verdict == "fixed" {
		next = append(next, nextCommand{
			Description: "After deploying the fix, check that the failures stopped in production (replace FIX_TIME)",
			Command:     fmt.Sprintf("langsmith verify %s --since FIX_TIME", projectArg(r.Project.ID)),
		})
	}
	return next
}

// replayFlagArgs renders the flags that select cases or shape the run when they
// are not the defaults, so a suggested command replays what the preview listed.
func replayFlagArgs(o replayOptions) string {
	var b strings.Builder
	if len(o.traceIDs) == 0 {
		if o.sample != defaultFailureSample {
			fmt.Fprintf(&b, " --sample %d", o.sample)
		}
		if o.finding == 0 && o.findings != replayDefaultFindings {
			fmt.Fprintf(&b, " --findings %d", o.findings)
		}
		if o.samples != replayDefaultSamples {
			fmt.Fprintf(&b, " --samples %d", o.samples)
		}
	}
	if o.timeout != replayDefaultTimeout {
		fmt.Fprintf(&b, " --timeout %s", o.timeout)
	}
	if o.concurrency != replayDefaultConcurrency {
		fmt.Fprintf(&b, " --concurrency %d", o.concurrency)
	}
	b.WriteString(optArg("trace-project", o.traceProject))
	b.WriteString(optArg("fail-on", o.failOn))
	return b.String()
}

func printReplayPretty(w io.Writer, r *replayReport) {
	name := r.Project.Name
	if name == "" {
		name = r.Project.ID
	}
	mode := strings.Join(r.Command, " ")
	if r.DryRun {
		mode = "dry run"
	}
	fmt.Fprintf(w, "%s · %s → %s UTC · %s\n", name, r.Window.Start.Format("Jan 2 15:04"), r.Window.End.Format("Jan 2 15:04"), mode)
	s := r.Summary
	fmt.Fprintf(w, "Verdict: %s · %d fixed, %d passes, %d still failing, %d fail differently, %d timed out, %d skipped\n\n",
		strings.ToUpper(r.Verdict), s.Fixed, s.Passes, s.StillFailing, s.FailsDifferently, s.TimedOut, s.Skipped)

	if len(r.Findings) > 0 {
		ft := output.NewTable(w, []string{"#", "RUN", "LIKELY CAUSE", "CASES", "FIXED", "STILL FAILING", "ERROR"})
		for _, f := range r.Findings {
			_ = ft.Append([]string{fmt.Sprint(f.Finding), truncate(f.Run, 30), f.LikelyCause, fmt.Sprint(f.Result.Cases),
				fmt.Sprint(f.Result.Fixed), fmt.Sprint(f.Result.StillFailing), truncate(f.Error, 70)})
		}
		_ = ft.Render()
		fmt.Fprintln(w)
	}
	if len(r.Cases) == 0 {
		fmt.Fprintln(w, "No cases to replay.")
	} else {
		ct := output.NewTable(w, []string{"TRACE", "FINDING", "STATUS", "INPUT", "DETAIL"})
		for _, cs := range r.Cases {
			finding := "-"
			if cs.Finding > 0 {
				finding = fmt.Sprint(cs.Finding)
			}
			detail := cs.Error
			if cs.SkipReason != "" {
				detail = cs.SkipReason
			}
			_ = ct.Append([]string{cs.TraceID, finding, cs.Status, fmt.Sprintf("%d B", cs.InputBytes), truncate(detail, 70)})
		}
		_ = ct.Render()
	}
	if r.OmittedCases > 0 {
		fmt.Fprintf(w, "%d more cases left out (at most %d per replay); narrow with --finding or --samples.\n", r.OmittedCases, replayMaxCases)
	}
	if len(r.Next) > 0 {
		fmt.Fprintln(w, "\nNext")
		for i, n := range r.Next {
			fmt.Fprintf(w, "  %d. %s\n     $ %s\n", i+1, n.Description, n.Command)
		}
	}
}
