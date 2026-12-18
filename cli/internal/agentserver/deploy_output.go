package agentserver

// Port of the output and formatting helpers in langgraph_cli/deploy.py: the
// step log, the tables, log lines, and the name and tag rules. Only the
// human-readable mode is ported; see doc.go.

import (
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// deployEmitter prints a deploy's progress as numbered steps with indented
// detail under each.
type deployEmitter struct {
	out io.Writer
}

func (e deployEmitter) step(step int, message string) { fmt.Fprintf(e.out, "%d. %s\n", step, message) }
func (e deployEmitter) info(message string)           { fmt.Fprintf(e.out, "   %s\n", message) }
func (e deployEmitter) warn(message string)           { fmt.Fprintf(e.out, "   %s\n", message) }
func (e deployEmitter) errorLine(message string)      { fmt.Fprintf(e.out, "   %s\n", message) }
func (e deployEmitter) log(message string)            { fmt.Fprintf(e.out, "   | %s\n", message) }
func (e deployEmitter) statusURL(url string)          { fmt.Fprintf(e.out, "   View status: %s\n", url) }

// note is a top-level line, before or between steps.
func (e deployEmitter) note(message string) { fmt.Fprintln(e.out, message) }

func (e deployEmitter) statusChange(status string, elapsed time.Duration) {
	fmt.Fprintf(e.out, "   %s... (%s)\n", status, formatElapsed(elapsed))
}

func (e deployEmitter) uploadProgress(sizeMB float64, pct int) {
	fmt.Fprintf(e.out, "\r   Uploading (%.1f MB)... %d%%", sizeMB, pct)
}

// result prints how the deployment ended: "succeeded", "failed" or
// "timed_out".
func (e deployEmitter) result(status, url, statusURL, fallbackStatusMessage string) {
	switch status {
	case "succeeded":
		e.info("Deployment successful!")
		if url != "" {
			e.info("URL: " + url)
		}
		if statusURL != "" {
			e.info("View status: " + statusURL)
		}
	case "failed":
		e.info("Deployment failed")
		if statusURL != "" {
			e.info("View status: " + statusURL)
		}
	case "timed_out":
		e.info("Timed out waiting for deployment.")
		if statusURL != "" {
			e.info("Check status at: " + statusURL)
		} else if fallbackStatusMessage != "" {
			e.info(fallbackStatusMessage)
		}
	}
}

var (
	nameInvalidRuns = regexp.MustCompile(`[^a-z0-9-]+`)
	imageTagPattern = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

// normalizeName turns an Agent Server or directory name into a valid Agent
// Server name: lower case, with each run of characters outside [a-z0-9-]
// replaced by one hyphen, and "app" when nothing is left.
func normalizeName(value string) string {
	if value == "" {
		return "app"
	}
	slug := strings.Trim(nameInvalidRuns.ReplaceAllString(pyLower(value), "-"), "-")
	if slug == "" {
		return "app"
	}
	return slug
}

// pyLower is str.lower() as far as a name's ASCII letters go: U+0130 lowers
// to an "i" and a combining dot, where Go gives the "i" alone.
func pyLower(text string) string {
	return strings.ToLower(strings.ReplaceAll(text, "\u0130", "i\u0307"))
}

const defaultImageTag = "latest"

// normalizeImageTag checks a Docker image tag; an empty one is "latest".
func normalizeImageTag(value string) (string, error) {
	if value == "" {
		value = defaultImageTag
	}
	if !imageTagPattern.MatchString(value) || strings.HasSuffix(value, "\n") {
		return "", usageErrorf("Image tag may only contain characters A-Z, a-z, 0-9, '_', '-', '.'")
	}
	return value, nil
}

// textTable is a table of left-aligned columns under a ruled header.
type textTable struct {
	headers []string
}

// render lays out rows; an empty cell is shown as "-".
func (t textTable) render(rows [][]string) string {
	grid := [][]string{t.headers}
	for _, row := range rows {
		cells := make([]string, len(row))
		for i, cell := range row {
			if cell == "" {
				cell = "-"
			}
			cells[i] = cell
		}
		grid = append(grid, cells)
	}
	widths := make([]int, len(t.headers))
	for _, line := range grid {
		for i, cell := range line {
			widths[i] = max(widths[i], utf8.RuneCountInString(cell))
		}
	}
	rule := make([]string, len(widths))
	for i, width := range widths {
		rule[i] = strings.Repeat("-", width)
	}
	lines := append([][]string{grid[0], rule}, grid[1:]...)
	out := make([]string, len(lines))
	for i, line := range lines {
		cells := make([]string, len(line))
		for j, cell := range line {
			cells[j] = cell + strings.Repeat(" ", widths[j]-utf8.RuneCountInString(cell))
		}
		out[i] = strings.Join(cells, "  ")
	}
	return strings.Join(out, "\n")
}

var (
	deploymentsTable = textTable{[]string{"Agent Server ID", "Agent Server Name", "Agent Server URL"}}
	listenersTable   = textTable{[]string{"Listener ID", "Compute ID", "Namespaces"}}
	revisionsTable   = textTable{[]string{"Revision ID", "Status", "Created At"}}
)

// resourceText is a resource's field as text, "" when it is missing or
// falsy.
func resourceText(resource map[string]any, key string) string {
	value := resource[key]
	if !pyTruthyJSON(value) {
		return ""
	}
	return jsonValueText(value)
}

// jsonValueText is str(value) for a value decoded by encoding/json.
func jsonValueText(value any) string {
	switch value := value.(type) {
	case nil:
		return "None"
	case string:
		return value
	case bool:
		if value {
			return "True"
		}
		return "False"
	case float64:
		if value == float64(int64(value)) {
			return fmt.Sprintf("%d", int64(value))
		}
		return pyFloatRepr(value)
	}
	return fmt.Sprint(value)
}

// deploymentURL is the custom URL an Agent Server is served at, "" when it
// has none.
func deploymentURL(deployment map[string]any) string {
	sourceConfig, _ := deployment["source_config"].(map[string]any)
	customURL, _ := sourceConfig["custom_url"].(string)
	return customURL
}

// withReplacedStatus shows every DEPLOYED revision but the newest as
// REPLACED: only one is live.
func withReplacedStatus(revisions []map[string]any) []map[string]any {
	out := make([]map[string]any, len(revisions))
	live := false
	for i, revision := range revisions {
		out[i] = revision
		if revision["status"] != "DEPLOYED" {
			continue
		}
		if !live {
			live = true
			continue
		}
		replaced := make(map[string]any, len(revision))
		for key, value := range revision {
			replaced[key] = value
		}
		replaced["status"] = "REPLACED"
		out[i] = replaced
	}
	return out
}

// formatTimestamp renders a log timestamp: epoch milliseconds as a UTC date
// and time, anything else as it is.
func formatTimestamp(ts any) string {
	if ms, ok := ts.(float64); ok {
		whole := int64(ms)
		return time.UnixMilli(whole).UTC().Format("2006-01-02 15:04:05")
	}
	if !pyTruthyJSON(ts) {
		return ""
	}
	return jsonValueText(ts)
}

func entryText(entry map[string]any, key string) string {
	value, ok := entry[key]
	if !ok {
		return ""
	}
	if text, ok := value.(string); ok {
		return text
	}
	return jsonValueText(value)
}

// formatLogEntry is one log line: "[time] [level] message", without the
// parts the entry lacks.
func formatLogEntry(entry map[string]any) string {
	ts := formatTimestamp(entry["timestamp"])
	level := entryText(entry, "level")
	message := entryText(entry, "message")
	switch {
	case ts != "" && level != "":
		return fmt.Sprintf("[%s] [%s] %s", ts, level, message)
	case ts != "":
		return fmt.Sprintf("[%s] %s", ts, message)
	}
	return message
}
