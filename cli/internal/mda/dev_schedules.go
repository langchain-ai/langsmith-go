package mda

// Port of crates/mda/src/dev/schedules.rs: provision the project's
// `schedules/` on the local dev server.
//
// `mda deploy` turns compiled schedules into Agent Server crons once the
// deployment is live. The local server runs the same cron scheduler, so
// `mda dev` runs the same reconcile against it once it answers. Startup clears
// the build, server state included, so every `mda dev` provisions from
// scratch; a rebuild that changes `schedules/`, or a server restart, queues
// another reconcile, which deletes and recreates the managed crons.
//
// Deploy reconciles through *Client as the LangSmith Studio user. Local builds
// turn that scheme off (the dev server would grant it on the header alone), so
// `mda dev` reconciles with its own localCronClient as the local-dev operator
// instead: it presents the handoff secret it staged into `.mda/build/.env` and
// names `mda:local-dev`. Under `MDA_LOCAL_DEV` the managed schedule handler
// lets that principal do what it lets Studio do in a deploy: create crons
// stamped `mda_managed_by: deploy` (what the compiler writes), and list or
// delete them.
//
// Not every dev server has crons: the JavaScript server that hosts TypeScript
// projects stubs the cron routes and says so in `/info`. Then `mda dev` says
// once that schedules are not active locally instead of listing them as if
// they were.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/hostbackend"
)

// localDevUser is the principal the managed runtime lets provision schedules
// under `mda dev`.
const localDevUser = "mda:local-dev"

// scheduleReloadGrace is how long a rebuild waits before reconciling, so a
// server that reloads on the same change is not caught mid-restart.
const scheduleReloadGrace = 2 * time.Second

// schedulesUnsupportedWarning is shown once when the dev server has no crons
// to provision into.
const schedulesUnsupportedWarning = "Schedules are not active locally: this dev server has no " +
	"cron support (its /info reports crons: false). The JavaScript LangGraph dev " +
	"server that runs TypeScript projects does not implement crons yet. " +
	"Schedules run once deployed with `mda deploy`."

// scheduleSync keeps the local server's crons in step with the compiled
// schedules.
type scheduleSync struct {
	out    io.Writer
	apiURL string
	// outDir is `.mda/build`, whose staged `.env` holds the handoff secret.
	outDir string
	crons  ScheduleCrons
	// pending says a reconcile is queued; it may run from notBefore, once the
	// server answers.
	pending   bool
	notBefore time.Time
	// unsupported is set once the server reported it has no crons; nothing is
	// queued after.
	unsupported bool
}

// newScheduleSync starts tracking crons for the server at apiURL. A new server
// has no crons, so nothing is queued when the project declares none.
func newScheduleSync(out io.Writer, apiURL, outDir string, crons ScheduleCrons) *scheduleSync {
	return &scheduleSync{
		out:       out,
		apiURL:    apiURL,
		outDir:    outDir,
		crons:     maps.Clone(crons),
		pending:   len(crons) > 0,
		notBefore: time.Now(),
	}
}

// rebuilt records what a rebuild compiled. A change queues a reconcile,
// including one that removes every schedule.
func (s *scheduleSync) rebuilt(crons ScheduleCrons) {
	if scheduleCronsEqual(crons, s.crons) {
		return
	}
	s.crons = maps.Clone(crons)
	if !s.unsupported {
		s.pending = true
		s.notBefore = time.Now().Add(scheduleReloadGrace)
	}
}

// restarted records that the server process was replaced. Reconcile again
// rather than rely on what the new process restored.
func (s *scheduleSync) restarted() {
	if len(s.crons) > 0 && !s.unsupported {
		s.pending = true
		s.notBefore = time.Now()
	}
}

// isPending reports whether a reconcile is still due.
func (s *scheduleSync) isPending() bool {
	return s.pending
}

// tick reconciles if one is due and the server answers. A failure never stops
// `mda dev`: it warns and waits for the next change or restart.
func (s *scheduleSync) tick(ctx context.Context) error {
	if !s.pending {
		return nil
	}
	if time.Now().Before(s.notBefore) || !devServerIsUp(ctx, s.apiURL) {
		return nil
	}
	s.pending = false
	if advertised, known := advertisedCrons(ctx, s.apiURL); known && !advertised {
		s.unsupported = true
		if len(s.crons) > 0 {
			logWarning(s.out, schedulesUnsupportedWarning)
		}
		return nil
	}
	removed, err := s.reconcile(ctx)
	if err != nil {
		logWarning(s.out, fmt.Sprintf(
			"Could not provision schedules on the local dev server: %v\n"+
				"Schedules will not run locally until the next change to schedules/ "+
				"or a restart of `mda dev`.", err))
		return nil
	}
	if summary, ok := schedulesSummary(len(s.crons), removed); ok {
		logSuccess(s.out, summary+" on the local dev server")
	}
	return nil
}

func (s *scheduleSync) reconcile(ctx context.Context) (int, error) {
	// Read on every reconcile: a restage may have replaced the secret.
	handoffSecret := ParseEnvFile(filepath.Join(s.outDir, ".env"))[mdaHandoffSecretEnv]
	if strings.TrimSpace(handoffSecret) == "" {
		return 0, fmt.Errorf("%s is not staged in .mda/build/.env", mdaHandoffSecretEnv)
	}
	return reconcileSchedulesAtURL(ctx, newLocalCronClient(handoffSecret), s.apiURL, s.crons)
}

// scheduleCronsEqual reports whether two builds compiled the same schedules.
func scheduleCronsEqual(a, b ScheduleCrons) bool {
	return maps.EqualFunc(a, b, func(left, right *OrderedObject) bool {
		if left == nil || right == nil {
			return left == right
		}
		return serdeJSONEqual(left, right)
	})
}

// localCronClient makes the Agent Server cron calls against the local server,
// as the local-dev operator (see the file comment). It carries no LangSmith
// credentials.
type localCronClient struct {
	http          *http.Client
	handoffSecret string
}

func newLocalCronClient(handoffSecret string) *localCronClient {
	return &localCronClient{
		http:          newUnauthenticatedHTTPClient(requestTimeout),
		handoffSecret: handoffSecret,
	}
}

func (c *localCronClient) send(ctx context.Context, method, serverURL, path string, payload any) (any, error) {
	label := method + " " + path
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("%s request failed: %w", label, err)
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, strings.TrimRight(serverURL, "/")+path, body)
	if err != nil {
		return nil, fmt.Errorf("%s request failed: %w", label, err)
	}
	setUnauthenticatedHeaders(request, payload != nil)
	request.Header.Set("x-mda-handoff-secret", c.handoffSecret)
	request.Header.Set("x-mda-user-id", localDevUser)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%s request failed: %w", label, err)
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read the %s response: %w", label, err)
	}
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, hostbackend.NewAPIError(response.StatusCode, text)
	}
	return hostbackend.DecodeJSONBody(text, path)
}

// SearchManagedCrons returns every cron on the local server, all pages
// flattened into one list. A shorter page means the last page was reached.
func (c *localCronClient) SearchManagedCrons(ctx context.Context, serverURL string) ([]any, error) {
	all := []any{}
	for {
		payload := map[string]any{
			"limit":      cronSearchPageSize,
			"offset":     len(all),
			"sort_by":    "created_at",
			"sort_order": "asc",
		}
		response, err := c.send(ctx, http.MethodPost, serverURL, "/runs/crons/search", payload)
		if err != nil {
			return nil, err
		}
		page, ok := response.([]any)
		if !ok {
			return nil, errors.New("unexpected cron search response shape")
		}
		all = append(all, page...)
		if len(page) < cronSearchPageSize {
			return all, nil
		}
	}
}

// CreateCron creates a stateless cron, which runs on a new thread each time.
func (c *localCronClient) CreateCron(ctx context.Context, serverURL string, payload any) (any, error) {
	return c.send(ctx, http.MethodPost, serverURL, "/runs/crons", payload)
}

// CreateThreadCron creates a cron bound to an existing, persistent thread.
func (c *localCronClient) CreateThreadCron(ctx context.Context, serverURL, threadID string, payload any) (any, error) {
	return c.send(ctx, http.MethodPost, serverURL, "/threads/"+threadID+"/runs/crons", payload)
}

// DeleteCron deletes a cron by ID.
func (c *localCronClient) DeleteCron(ctx context.Context, serverURL, cronID string) error {
	_, err := c.send(ctx, http.MethodDelete, serverURL, "/runs/crons/"+cronID, nil)
	return err
}

// advertisedCrons is whether the server's `/info` says it runs crons. known is
// false when it does not say: `http.disable_meta` turns `/info` off, and such
// a server is tried as is.
func advertisedCrons(ctx context.Context, apiURL string) (advertised, known bool) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/info", nil)
	if err != nil {
		return false, false
	}
	setUnauthenticatedHeaders(request, false)
	response, err := newUnauthenticatedHTTPClient(2 * time.Second).Do(request)
	if err != nil {
		return false, false
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return false, false
	}
	var info any
	if err := json.NewDecoder(response.Body).Decode(&info); err != nil {
		return false, false
	}
	object, _ := info.(map[string]any)
	flags, _ := object["flags"].(map[string]any)
	advertised, known = flags["crons"].(bool)
	return advertised, known
}
