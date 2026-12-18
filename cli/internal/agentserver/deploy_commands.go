package agentserver

// Port of deploy's subcommands in langgraph_cli/deploy.py: list, metrics,
// listeners list, revisions list, delete and logs.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// timeNow is the clock. Tests replace it.
var timeNow = time.Now

// DeployCommand is what every deploy subcommand takes.
type DeployCommand struct {
	Target DeployTarget
	Stdout io.Writer
	Stderr io.Writer
}

// workingDirectoryEnv is the .env of the working directory, which the
// subcommands read their settings from.
func workingDirectoryEnv() projectEnvVars {
	cwd, _ := os.Getwd()
	return parseEnvFromConfig(NewObject(), filepath.Join(cwd, DefaultConfig), func(string) {})
}

func (c DeployCommand) connect(ctx context.Context) (*hostBackendClient, projectEnvVars, error) {
	env := workingDirectoryEnv()
	client, err := c.Target.connect(ctx, env.credentials, env.path)
	return client, env, err
}

// DeployListOptions are `deploy list`'s flags.
type DeployListOptions struct {
	DeployCommand
	NameContains     string
	AgentID          *string
	AgentEnvironment *string
	// JSON prints an array of {id, name, url} in place of the table.
	JSON bool
}

type deploymentRow struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
	URL  *string `json:"url"`
}

func deploymentRowOf(resource map[string]any) (deploymentRow, error) {
	id := resourceText(resource, "id")
	if id == "" {
		return deploymentRow{}, newHostBackendError("The control plane returned an Agent Server without an id.", 0, "")
	}
	return deploymentRow{ID: id, Name: textOrNil(resourceText(resource, "name")), URL: textOrNil(deploymentURL(resource))}, nil
}

func (r deploymentRow) cells() []string {
	return []string{r.ID, stringOr(r.Name, ""), stringOr(r.URL, "")}
}

func textOrNil(text string) *string {
	if text == "" {
		return nil
	}
	return &text
}

// RunDeployList lists the workspace's Agent Servers.
func RunDeployList(ctx context.Context, opts DeployListOptions) error {
	agentID, _ := envDefault(opts.AgentID, opts.Target.getenv, agentIDEnv)
	environment, _ := envDefault(opts.AgentEnvironment, opts.Target.getenv, agentEnvironmentEnv)
	if environment != nil && !slices.Contains(agentEnvironments, *environment) {
		return choiceError("--agent-environment", *environment, agentEnvironments)
	}
	if agentID != nil || environment != nil {
		fmt.Fprintln(opts.Stderr, "Note: --agent-id and --agent-environment flags are in private beta")
	}
	if agentID != nil && pyStrip(*agentID) == "" {
		return usageErrorf("--agent-id must not be empty.")
	}
	client, _, err := opts.connect(ctx)
	if err != nil {
		return err
	}
	resources, err := client.listDeployments(ctx, deploymentFilters{NameContains: &opts.NameContains, AgentID: agentID, AgentEnvironment: environment})
	if err != nil {
		return client.explain(err)
	}
	rows := make([]deploymentRow, 0, len(resources))
	cells := make([][]string, 0, len(resources))
	for _, resource := range resources {
		row, err := deploymentRowOf(resource)
		if err != nil {
			return err
		}
		rows = append(rows, row)
		cells = append(cells, row.cells())
	}
	switch {
	case opts.JSON:
		return json.NewEncoder(opts.Stdout).Encode(rows)
	case len(rows) == 0:
		fmt.Fprintln(opts.Stdout, "No Agent Servers found.")
	default:
		fmt.Fprintln(opts.Stdout, deploymentsTable.render(cells))
	}
	return nil
}

// DeployListenersOptions are `deploy listeners list`'s flags.
type DeployListenersOptions struct {
	DeployCommand
	// JSON prints the listeners as the control plane returns them.
	JSON bool
}

// RunDeployListenersList lists the listeners the workspace can deploy
// through.
func RunDeployListenersList(ctx context.Context, opts DeployListenersOptions) error {
	client, _, err := opts.connect(ctx)
	if err != nil {
		return err
	}
	resources, err := client.listListeners(ctx)
	if err != nil {
		return client.explain(err)
	}
	if opts.JSON {
		if resources == nil {
			resources = []map[string]any{}
		}
		return json.NewEncoder(opts.Stdout).Encode(resources)
	}
	if len(resources) == 0 {
		fmt.Fprintln(opts.Stdout, "No listeners found for this workspace.")
		return nil
	}
	cells := make([][]string, 0, len(resources))
	for _, resource := range resources {
		l, err := listenerFromResource(resource)
		if err != nil {
			return err
		}
		cells = append(cells, l.cells())
	}
	fmt.Fprintln(opts.Stdout, listenersTable.render(cells))
	return nil
}

// DeployRevisionsOptions are `deploy revisions list`'s arguments.
type DeployRevisionsOptions struct {
	DeployCommand
	AgentServerID string
	Limit         int
}

// RunDeployRevisionsList lists an Agent Server's newest revisions.
func RunDeployRevisionsList(ctx context.Context, opts DeployRevisionsOptions) error {
	client, _, err := opts.connect(ctx)
	if err != nil {
		return err
	}
	revisions, err := client.listRevisions(ctx, opts.AgentServerID, opts.Limit)
	if err != nil {
		return client.explain(err)
	}
	if len(revisions) == 0 {
		fmt.Fprintf(opts.Stdout, "No revisions found for Agent Server %s.\n", opts.AgentServerID)
		return nil
	}
	cells := make([][]string, 0, len(revisions))
	for _, revision := range withReplacedStatus(revisions) {
		cells = append(cells, []string{resourceText(revision, "id"), resourceText(revision, "status"), resourceText(revision, "created_at")})
	}
	fmt.Fprintln(opts.Stdout, revisionsTable.render(cells))
	return nil
}

// RunDeployDelete deletes an Agent Server. The caller has confirmed it.
func RunDeployDelete(ctx context.Context, command DeployCommand, agentServerID string) error {
	client, _, err := command.connect(ctx)
	if err != nil {
		return err
	}
	if err := client.deleteDeployment(ctx, agentServerID); err != nil {
		return client.explain(err)
	}
	fmt.Fprintf(command.Stdout, "Deleted Agent Server %s.\n", agentServerID)
	return nil
}

// canonicalUUID is str(uuid.UUID(text)): the forms Python's UUID accepts, as
// lower-case hex in five groups.
func canonicalUUID(text string) (string, bool) {
	compact := strings.NewReplacer("urn:", "", "uuid:", "").Replace(text)
	compact = strings.ReplaceAll(strings.Trim(compact, "{}"), "-", "")
	if len(compact) != 32 {
		return "", false
	}
	compact = strings.ToLower(compact)
	for _, c := range compact {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return "", false
		}
	}
	return compact[:8] + "-" + compact[8:12] + "-" + compact[12:16] + "-" + compact[16:20] + "-" + compact[20:], true
}

// pyISOFormat is datetime.isoformat() for a UTC time: microseconds appear
// only when there are any, and the offset is "+00:00".
func pyISOFormat(t time.Time) string {
	t = t.UTC().Truncate(time.Microsecond)
	if t.Nanosecond() == 0 {
		return t.Format("2006-01-02T15:04:05") + "+00:00"
	}
	return t.Format("2006-01-02T15:04:05.000000") + "+00:00"
}

// DeployMetricsOptions are `deploy metrics`'s arguments. A nil pointer is a
// flag that was not given.
type DeployMetricsOptions struct {
	DeployCommand
	AgentServerID string
	StartTime     *string
	EndTime       *string
	Metrics       *string
	// Summary leaves out the points; Raw prints the host backend's own chart
	// schema.
	Summary bool
	Raw     bool
}

// RunDeployMetrics prints an Agent Server's monitoring time series as
// compact JSON.
func RunDeployMetrics(ctx context.Context, opts DeployMetricsOptions) error {
	deploymentID, ok := canonicalUUID(opts.AgentServerID)
	if !ok {
		return usageErrorf("Invalid value for 'AGENT_SERVER_ID': %s is not a valid UUID.", pyRepr(opts.AgentServerID))
	}
	if opts.Summary && opts.Raw {
		return usageErrorf("--summary and --raw are mutually exclusive.")
	}
	endTime := stringOr(opts.EndTime, "")
	if endTime == "" {
		endTime = pyISOFormat(timeNow())
	}
	var startTime string
	if opts.StartTime != nil {
		startTime = *opts.StartTime
	} else {
		end, err := metricsTimestamp(endTime)
		if err != nil {
			return usageErrorf("Invalid value for --end-time: Expected an ISO8601 timestamp.")
		}
		startTime = pyISOFormat(end.Add(-15 * time.Minute))
	}
	params := []hostbackend.Param{{Key: "start_time", Value: startTime}, {Key: "end_time", Value: endTime}}
	if opts.Metrics != nil {
		params = append(params, hostbackend.Param{Key: "metrics", Value: *opts.Metrics})
	}
	client, _, err := opts.connect(ctx)
	if err != nil {
		return err
	}
	body, err := client.getDeploymentMetrics(ctx, deploymentID, params)
	if err != nil {
		return client.explain(err)
	}
	result, err := ParseJSON(string(body))
	if err != nil {
		return newHostBackendError(fmt.Sprintf("Failed to decode response from /v2/deployments/%s/metrics: %v", deploymentID, err), 0, "")
	}
	if !opts.Raw {
		response, _ := result.(*Object)
		if response == nil {
			response = NewObject()
		}
		if result, err = compactDeploymentMetrics(response, deploymentID, startTime, endTime, opts.Summary); err != nil {
			return err
		}
	}
	fmt.Fprintln(opts.Stdout, DumpJSONCompact(result))
	return nil
}

var logLevels = []string{"DEBUG", "INFO", "WARNING", "ERROR", "CRITICAL"}

// DeployLogsOptions are `deploy logs`'s flags. An empty string is a flag
// that was not given.
type DeployLogsOptions struct {
	DeployCommand
	// Name falls back to LANGSMITH_DEPLOYMENT_NAME, in the environment and
	// then in the working directory's .env.
	Name          string
	AgentServerID string
	// Type is "deploy" (runtime logs) or "build".
	Type       string
	RevisionID string
	Level      string
	Limit      int
	Query      string
	StartTime  string
	EndTime    string
	Follow     bool
}

// RunDeployLogs prints an Agent Server's runtime or build logs, oldest
// first, and with Follow keeps printing new ones until interrupted.
func RunDeployLogs(ctx context.Context, opts DeployLogsOptions) error {
	if opts.Type != "deploy" && opts.Type != "build" {
		return choiceError("--type", opts.Type, []string{"deploy", "build"})
	}
	level := strings.ToUpper(opts.Level)
	if level != "" && !slices.Contains(logLevels, level) {
		return choiceError("--level", opts.Level, logLevels)
	}
	client, env, err := opts.connect(ctx)
	if err != nil {
		return err
	}
	name := opts.Name
	if name == "" {
		name = opts.Target.getenv(deploymentNameEnv)
	}
	if opts.AgentServerID == "" && name == "" {
		name = env.values[deploymentNameEnv]
	}
	selector, err := selectDeployment(opts.AgentServerID, name)
	if err != nil {
		return err
	}
	deploymentID := selector.deploymentID
	if !selector.byID() {
		found, err := findDeploymentByName(ctx, client, selector.name)
		if err != nil {
			return client.explain(err)
		}
		if found == nil {
			return fmt.Errorf("Agent Server '%s' not found.", selector.name)
		}
		deploymentID = found.id
	}

	revisionID := opts.RevisionID
	if opts.Type == "build" && revisionID == "" {
		revisions, err := client.listRevisions(ctx, deploymentID, 1)
		if err != nil {
			return client.explain(err)
		}
		if len(revisions) == 0 {
			return errors.New("No revisions found for this Agent Server. Cannot fetch build logs.")
		}
		revisionID = jsonValueText(revisions[0]["id"])
		fmt.Fprintln(opts.Stdout, "Using latest revision: "+revisionID)
	}

	payload := map[string]any{"limit": opts.Limit, "order": "desc"}
	for key, value := range map[string]string{"level": level, "query": opts.Query, "start_time": opts.StartTime, "end_time": opts.EndTime} {
		if value != "" {
			payload[key] = value
		}
	}
	fetch := func() ([]map[string]any, error) {
		var (
			response any
			err      error
		)
		if opts.Type == "build" {
			response, err = client.getBuildLogs(ctx, deploymentID, revisionID, payload)
		} else {
			response, err = client.getDeployLogs(ctx, deploymentID, payload, revisionID)
		}
		return logEntries(response), err
	}
	print := func(entries []map[string]any) {
		for _, entry := range entries {
			fmt.Fprintln(opts.Stdout, formatLogEntry(entry))
		}
	}
	entryID := func(entry map[string]any) string {
		if id, ok := entry["id"]; ok {
			return jsonValueText(id)
		}
		return ""
	}

	// The first page comes newest first.
	entries, err := fetch()
	if err != nil {
		return client.explain(err)
	}
	oldestFirst := slices.Clone(entries)
	slices.Reverse(oldestFirst)
	print(oldestFirst)
	if !opts.Follow {
		if len(entries) == 0 {
			fmt.Fprintln(opts.Stdout, "No log entries found.")
		}
		return nil
	}

	payload["order"] = "asc"
	seen := map[string]bool{}
	for _, entry := range entries {
		if id := entryID(entry); id != "" {
			seen[id] = true
		}
	}
	updateStartTime := func(timestamp any) {
		switch timestamp := timestamp.(type) {
		case nil:
		case float64:
			payload["start_time"] = pyISOFormat(time.UnixMicro(int64(timestamp * 1000)))
		default:
			payload["start_time"] = jsonValueText(timestamp)
		}
	}
	if len(entries) > 0 {
		updateStartTime(entries[0]["timestamp"])
	}
	for {
		if err := sleepContext(ctx, 2*time.Second); err != nil {
			fmt.Fprintln(opts.Stdout, "\nStopped.")
			return nil
		}
		entries, err := fetch()
		if err != nil {
			if ctx.Err() != nil {
				fmt.Fprintln(opts.Stdout, "\nStopped.")
				return nil
			}
			return err
		}
		var fresh []map[string]any
		for _, entry := range entries {
			if !seen[entryID(entry)] {
				fresh = append(fresh, entry)
			}
		}
		for _, entry := range fresh {
			seen[entryID(entry)] = true
		}
		if len(fresh) > 0 {
			print(fresh)
			updateStartTime(fresh[len(fresh)-1]["timestamp"])
		}
	}
}
