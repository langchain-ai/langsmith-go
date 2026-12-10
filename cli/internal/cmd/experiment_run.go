package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"sort"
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

// experimentRunner is the __ls_runner metadata value of experiments this
// command creates. Dataset evaluator rules skip only UI-run experiments, so
// they score these like SDK experiments.
const experimentRunner = "langsmith_cli"

// maxStderrTail bounds how much of a failed command's stderr is kept as the
// run's error.
const maxStderrTail = 2000

// exampleWaitDelay bounds how long a timed-out command's output pipes are
// drained after its process group is killed, in case a descendant left the
// group and still holds them.
const exampleWaitDelay = 2 * time.Second

// finishRequestTimeout bounds each request that records a run or closes the
// experiment. Those requests outlive an interrupt, so without a deadline a
// stalled upload would keep the command from exiting.
var finishRequestTimeout = 30 * time.Second

func newExperimentRunCmd() *cobra.Command {
	var (
		datasetRef  string
		name        string
		description string
		evaluators  []string
		splits      []string
		metadata    []string
		concurrency int
		timeout     time.Duration
		outputFile  string
	)

	cmd := &cobra.Command{
		Use:   "run --dataset DATASET -- COMMAND [ARGS...]",
		Short: "Run a command over every example in a dataset and record the results as an experiment",
		Long: `Run a command over every example in a dataset and record the results as an experiment.

For each example, COMMAND runs once (directly, not through a shell) with:
  stdin   the example's inputs as a JSON object
  env     LANGSMITH_EXAMPLE_ID and LANGSMITH_RUN_ID, plus the caller's environment
and must write the outputs to stdout as one JSON value. A JSON object becomes
the run's outputs; any other JSON value is recorded as {"output": <value>}.
A non-zero exit, a timeout, or stdout that is not JSON records the run with an
error (the end of stderr) instead of outputs; the other examples still run.

Each example gets one root run in a new experiment tied to the dataset, so the
dataset's evaluators score it the same way they score SDK experiments. Scoring
happens asynchronously after the command returns: check it later with
'langsmith experiments get <id>'. --evaluator limits scoring to the named
evaluator rules attached to the dataset.

The command prints the experiment's ID, name, URL and run counts. It exits
non-zero only when the experiment can't be created or closed, a run can't be
recorded, or it is interrupted; check error_count for examples whose command
failed. Once the experiment exists it is closed and printed even when the
command exits non-zero. An interrupt stops starting new examples and kills
running ones, which are not recorded and count as skipped; a second interrupt
exits immediately.

Examples:
  langsmith experiments run --dataset qa-set -- python app.py
  langsmith experiments run --dataset qa-set --name baseline --metadata model=gpt-5 -- ./run.sh
  langsmith experiments run --dataset qa-set --evaluator correctness --concurrency 8 -- node app.js`,
		RunE: func(cmd *cobra.Command, args []string) error {
			dash := cmd.ArgsLenAtDash()
			if dash < 0 || dash >= len(args) {
				return errors.New("pass the command to run after --, e.g. langsmith experiments run --dataset my-dataset -- python app.py")
			}
			if dash > 0 {
				return fmt.Errorf("unexpected arguments before --: %s", strings.Join(args[:dash], " "))
			}
			if concurrency < 1 {
				return errors.New("--concurrency must be at least 1")
			}
			meta, err := parseKeyValues("metadata", metadata)
			if err != nil {
				return err
			}

			c := MustGetClient()
			ctx := cmd.Context()
			if ctx == nil {
				ctx = context.Background()
			}
			// Each example's command runs in its own process group, out of
			// reach of the terminal's Ctrl-C, so an interrupt kills it here.
			ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
			defer stop()
			// After the first interrupt, restore the default handling so a
			// second one exits even while the experiment is being closed.
			go func() {
				<-ctx.Done()
				stop()
			}()
			result, err := runExperiment(ctx, c, experimentRunOptions{
				dataset:     datasetRef,
				name:        name,
				description: description,
				evaluators:  evaluators,
				splits:      splits,
				metadata:    meta,
				concurrency: concurrency,
				timeout:     timeout,
				command:     args[dash:],
			})
			if result == nil {
				return err
			}
			// A partial experiment is still printed so it can be found. The
			// error goes to stderr so stdout stays parseable.
			err = errors.Join(err, output.PrintOutput(result, GetFormat(), outputFile))
			if err != nil {
				output.PrintError(err.Error())
				return ReportedError{Err: err}
			}
			return nil
		},
	}

	cmd.Flags().StringVar(&datasetRef, "dataset", "", "Dataset name or ID to run over (required)")
	cmd.Flags().StringVar(&name, "name", "", "Experiment name (default: <dataset>-<random suffix>); must be unused")
	cmd.Flags().StringVar(&description, "description", "", "Experiment description")
	cmd.Flags().StringArrayVar(&evaluators, "evaluator", nil, "Evaluator rule (name or ID) attached to the dataset to score with; repeatable (default: every enabled dataset evaluator)")
	cmd.Flags().StringArrayVar(&splits, "split", nil, "Only run examples in this dataset split; repeatable")
	cmd.Flags().StringArrayVar(&metadata, "metadata", nil, "Experiment metadata as key=value; repeatable")
	cmd.Flags().IntVar(&concurrency, "concurrency", 4, "Number of examples to run at once")
	cmd.Flags().DurationVar(&timeout, "timeout", 5*time.Minute, "Time limit for each example's command (0 for none)")
	cmd.Flags().StringVarP(&outputFile, "output", "o", "", "Write JSON output to a file")
	_ = cmd.MarkFlagRequired("dataset")
	return cmd
}

type experimentRunOptions struct {
	dataset     string
	name        string
	description string
	evaluators  []string
	splits      []string
	metadata    map[string]string
	concurrency int
	timeout     time.Duration
	command     []string
}

// exampleResult is what one example's command produced.
type exampleResult struct {
	started bool
	// canceled is set when an interrupt killed the command before it
	// finished; such examples are not recorded and count as skipped.
	canceled  bool
	runID     string
	start     time.Time
	end       time.Time
	outputs   map[string]any
	errorText string
}

func runExperiment(ctx context.Context, c *client.Client, opts experimentRunOptions) (map[string]any, error) {
	ds, err := resolveDataset(ctx, c, opts.dataset)
	if err != nil {
		return nil, err
	}
	ruleIDs, err := resolveDatasetEvaluatorRules(ctx, c, ds.ID, opts.evaluators)
	if err != nil {
		return nil, err
	}
	examples, err := listDatasetExamples(ctx, c, ds.ID, opts.splits)
	if err != nil {
		return nil, err
	}
	if len(examples) == 0 {
		return nil, fmt.Errorf("dataset %s has no examples to run", ds.Name)
	}

	name := opts.name
	if name == "" {
		name = ds.Name + "-" + uuid.NewString()[:8]
	}
	sessionMeta := map[string]any{}
	for k, v := range opts.metadata {
		sessionMeta[k] = v
	}
	sessionMeta["__ls_runner"] = experimentRunner
	if version := datasetVersion(examples); version != "" {
		sessionMeta["dataset_version"] = version
	}
	extra := map[string]any{"metadata": sessionMeta}
	if len(ruleIDs) > 0 {
		extra["evaluator_info"] = map[string]any{"selected_rules": ruleIDs}
	}
	params := langsmith.SessionNewV2Params{
		Type:               langsmith.F(langsmith.SessionNewV2ParamsTypeExperiment),
		Name:               langsmith.F(name),
		ReferenceDatasetID: langsmith.F(ds.ID),
		StartTime:          langsmith.F(time.Now().UTC()),
		Extra:              langsmith.F(extra),
		NumExamples:        langsmith.F(int64(len(examples))),
		NumRepetitions:     langsmith.F(int64(1)),
	}
	if opts.description != "" {
		params.Description = langsmith.F(opts.description)
	}
	session, err := c.SDK.Sessions.NewV2(ctx, params)
	if err != nil {
		if isHTTPStatus(err, http.StatusConflict) {
			return nil, fmt.Errorf("an experiment or project named %q already exists; pass a different --name", name)
		}
		return nil, fmt.Errorf("creating experiment: %w", err)
	}

	// Runs that finished before an interrupt are still recorded and the
	// experiment is still closed, so neither uses the cancellable ctx.
	finishCtx := context.WithoutCancel(ctx)
	results := make([]exampleResult, len(examples))
	recordErrs := make([]error, len(examples))
	sem := make(chan struct{}, opts.concurrency)
	var wg sync.WaitGroup
schedule:
	for i := range examples {
		if ctx.Err() != nil {
			break
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			break schedule
		}
		if ctx.Err() != nil {
			<-sem
			break
		}
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			ex := examples[i]
			res := runExampleCommand(ctx, opts.command, ex, opts.timeout)
			results[i] = res
			if res.canceled {
				return
			}
			recordCtx, cancel := context.WithTimeout(finishCtx, finishRequestTimeout)
			defer cancel()
			recordErrs[i] = recordExampleRun(recordCtx, c, session.ID, opts.command, ex, res, opts.metadata)
		}(i)
	}
	wg.Wait()

	var errs []error
	if err := errors.Join(recordErrs...); err != nil {
		errs = append(errs, fmt.Errorf("recording runs in experiment %s: %w", session.ID, err))
	}
	closeCtx, cancelClose := context.WithTimeout(finishCtx, finishRequestTimeout)
	defer cancelClose()
	if _, err := c.SDK.Sessions.UpdateV2(closeCtx, session.ID, langsmith.SessionUpdateV2Params{
		EndTime: langsmith.F(time.Now().UTC()),
	}); err != nil {
		errs = append(errs, fmt.Errorf("setting the end time of experiment %s: %w", session.ID, err))
	}

	errorCount := 0
	completedCount := 0
	var failures []map[string]any
	latencies := make([]float64, 0, len(results))
	for i, r := range results {
		if !r.started || r.canceled {
			continue
		}
		completedCount++
		latencies = append(latencies, r.end.Sub(r.start).Seconds())
		if r.errorText != "" {
			errorCount++
			if len(failures) < 10 {
				failures = append(failures, map[string]any{"example_id": examples[i].ID, "error": r.errorText})
			}
		}
	}
	out := map[string]any{
		"id":            session.ID,
		"name":          session.Name,
		"dataset_id":    ds.ID,
		"url":           experimentWebURL(c.APIURL(), session.TenantID, ds.ID, session.ID),
		"example_count": len(examples),
		"error_count":   errorCount,
		"latency_p50":   percentile(latencies, 0.5),
		"latency_p99":   percentile(latencies, 0.99),
	}
	if len(failures) > 0 {
		out["errors"] = failures
	}
	if completedCount < len(examples) {
		out["skipped_count"] = len(examples) - completedCount
	}
	if ctx.Err() != nil {
		errs = append(errs, fmt.Errorf("experiment %s interrupted after completing %d of %d examples: %w", session.ID, completedCount, len(examples), ctx.Err()))
	}
	return out, errors.Join(errs...)
}

// runExampleCommand runs the user's command for one example.
func runExampleCommand(ctx context.Context, command []string, ex langsmith.Example, timeout time.Duration) exampleResult {
	res := exampleResult{started: true, runID: uuid.Must(uuid.NewV7()).String(), start: time.Now().UTC()}

	input, err := json.Marshal(ex.Inputs)
	if err != nil {
		res.errorText = fmt.Sprintf("encoding inputs: %v", err)
		res.end = time.Now().UTC()
		return res
	}
	runCtx := ctx
	if timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}
	proc := exec.CommandContext(runCtx, command[0], command[1:]...)
	proc.Stdin = bytes.NewReader(input)
	proc.Env = append(os.Environ(), "LANGSMITH_EXAMPLE_ID="+ex.ID, "LANGSMITH_RUN_ID="+res.runID)
	setExampleCommandTreeKill(proc)
	// os/exec calls Cancel only while the command is still running, so a
	// command that exited on its own before an interrupt keeps its result even
	// if Run is still draining output pipes held open by its children.
	var killed atomic.Bool
	treeKill := proc.Cancel
	proc.Cancel = func() error {
		killed.Store(true)
		return treeKill()
	}
	proc.WaitDelay = exampleWaitDelay
	var stdout, stderr bytes.Buffer
	proc.Stdout = &stdout
	proc.Stderr = &stderr
	runErr := proc.Run()
	res.end = time.Now().UTC()

	switch {
	case runCtx.Err() == context.DeadlineExceeded:
		res.errorText = fmt.Sprintf("command timed out after %s", timeout)
	// An interrupt that lands before the command starts makes Run return the
	// context error without launching anything or calling Cancel.
	case runErr != nil && ctx.Err() != nil && (killed.Load() || proc.Process == nil):
		res.canceled = true
	case runErr != nil:
		res.errorText = fmt.Sprintf("command failed: %v", runErr)
		if tail := stderrTail(stderr.Bytes()); tail != "" {
			res.errorText += "\n" + tail
		}
	default:
		value, err := decodeCommandOutput(stdout.Bytes())
		if err != nil {
			res.errorText = fmt.Sprintf("command stdout is not JSON: %v", err)
			break
		}
		if obj, ok := value.(map[string]any); ok {
			res.outputs = obj
		} else {
			res.outputs = map[string]any{"output": value}
		}
	}
	return res
}

// decodeCommandOutput parses stdout as one JSON value, keeping numbers as
// json.Number so they are recorded with the exact digits the command printed.
func decodeCommandOutput(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	var value any
	if err := dec.Decode(&value); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("stdout is empty")
		}
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("stdout has more than one JSON value")
	}
	return value, nil
}

func stderrTail(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > maxStderrTail {
		s = "..." + s[len(s)-maxStderrTail:]
	}
	return s
}

// recordExampleRun posts the example's finished root run to the experiment.
func recordExampleRun(ctx context.Context, c *client.Client, sessionID string, command []string, ex langsmith.Example, res exampleResult, metadata map[string]string) error {
	runMeta := map[string]any{}
	for k, v := range metadata {
		runMeta[k] = v
	}
	if version := exampleVersion(ex); version != "" {
		runMeta["example_version"] = version
	}
	run := langsmith.RunIngestParam{
		ID:                 langsmith.F(res.runID),
		TraceID:            langsmith.F(res.runID),
		DottedOrder:        langsmith.F(dottedOrder(res.start, res.runID)),
		Name:               langsmith.F(filepath.Base(command[0])),
		RunType:            langsmith.F(langsmith.RunIngestRunTypeChain),
		SessionID:          langsmith.F(sessionID),
		ReferenceExampleID: langsmith.F(ex.ID),
		Inputs:             langsmith.F(ex.Inputs),
		StartTime:          langsmith.F(res.start.Format(time.RFC3339Nano)),
		EndTime:            langsmith.F(res.end.Format(time.RFC3339Nano)),
		Extra:              langsmith.F(map[string]any{"metadata": runMeta}),
	}
	if res.errorText != "" {
		run.Error = langsmith.F(res.errorText)
	} else {
		run.Outputs = langsmith.F(res.outputs)
	}
	if _, err := c.SDK.Runs.New(ctx, langsmith.RunNewParams{RunIngest: run}); err != nil {
		return fmt.Errorf("example %s: %w", ex.ID, err)
	}
	return nil
}

// dottedOrder is a root run's dotted_order: its start time then its ID.
func dottedOrder(start time.Time, runID string) string {
	return strings.Replace(start.UTC().Format("20060102T150405.000000"), ".", "", 1) + "Z" + runID
}

func listDatasetExamples(ctx context.Context, c *client.Client, datasetID string, splits []string) ([]langsmith.Example, error) {
	params := langsmith.ExampleListParams{Dataset: langsmith.F(datasetID), Limit: langsmith.F(int64(100))}
	if len(splits) > 0 {
		params.Splits = langsmith.F(splits)
	}
	var examples []langsmith.Example
	pager := c.SDK.Examples.ListAutoPaging(ctx, params)
	for pager.Next() {
		examples = append(examples, pager.Current())
	}
	if err := pager.Err(); err != nil {
		return nil, fmt.Errorf("listing dataset examples: %w", err)
	}
	return examples, nil
}

// resolveDatasetEvaluatorRules maps --evaluator values (rule IDs or names) to
// the IDs of evaluator rules attached to the dataset.
func resolveDatasetEvaluatorRules(ctx context.Context, c *client.Client, datasetID string, refs []string) ([]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	rules, err := listRules(ctx, c, evaluatorTarget{datasetID: datasetID}.ruleListParams())
	if err != nil {
		return nil, fmt.Errorf("listing the dataset's evaluator rules: %w", err)
	}
	var ids []string
	for _, ref := range refs {
		var matches []langsmith.Rule
		for _, r := range rules {
			if !isEvaluatorRule(r) || r.DatasetID != datasetID {
				continue
			}
			if r.ID == ref || r.DisplayName == ref {
				matches = append(matches, r)
			}
		}
		switch len(matches) {
		case 1:
			ids = append(ids, matches[0].ID)
		case 0:
			return nil, fmt.Errorf("no evaluator rule named %q is attached to this dataset; see 'langsmith evaluators rule list --dataset <dataset>'", ref)
		default:
			dup := make([]string, 0, len(matches))
			for _, r := range matches {
				dup = append(dup, r.ID)
			}
			return nil, fmt.Errorf("%d evaluator rules on this dataset are named %q; pass a rule ID instead: %s", len(matches), ref, strings.Join(dup, ", "))
		}
	}
	return ids, nil
}

// datasetVersion is the latest modification time among the examples, which
// the SDKs record as the experiment's dataset_version.
func datasetVersion(examples []langsmith.Example) string {
	var latest time.Time
	for _, ex := range examples {
		if ex.ModifiedAt.After(latest) {
			latest = ex.ModifiedAt
		}
	}
	if latest.IsZero() {
		return ""
	}
	return latest.UTC().Format(time.RFC3339Nano)
}

func exampleVersion(ex langsmith.Example) string {
	t := ex.ModifiedAt
	if t.IsZero() {
		t = ex.CreatedAt
	}
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

// experimentWebURL links to the experiment in the dataset's compare view.
func experimentWebURL(apiURL, tenantID, datasetID, sessionID string) string {
	origin := langsmithWebOrigin(apiURL)
	if origin == "" || tenantID == "" {
		return ""
	}
	return origin + "/o/" + tenantID + "/datasets/" + datasetID + "/compare?selectedSessions=" + sessionID
}

// percentile returns the q-th quantile of values in seconds: the value at the
// nearest rank, ceil(q*n), counting from 1.
func percentile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	idx := int(math.Ceil(q*float64(len(sorted)))) - 1
	idx = max(0, min(idx, len(sorted)-1))
	return sorted[idx]
}
