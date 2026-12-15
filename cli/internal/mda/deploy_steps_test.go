package mda

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func stepsObject(t *testing.T, text string) map[string]any {
	t.Helper()
	object, ok := decodeTestJSON(t, text).(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object", text)
	}
	return object
}

func stepsOrdered(t *testing.T, text string) *OrderedObject {
	t.Helper()
	value, err := parseSerdeJSON(text)
	if err != nil {
		t.Fatal(err)
	}
	object, ok := value.(*OrderedObject)
	if !ok {
		t.Fatalf("%s is not an object", text)
	}
	return object
}

func TestADeployRefusesAnExistingDeploymentOfTheOtherRuntime(t *testing.T) {
	of := func(kind, controller string) map[string]any {
		sourceConfig := map[string]any{"deployment_type": kind, "sandbox_controller": nil}
		if controller != "" {
			sourceConfig["sandbox_controller"] = controller
		}
		return map[string]any{"id": "d", "source_config": sourceConfig}
	}
	threads := of("sandbox", "sandbox-deployments")
	accepted := []struct {
		existing       map[string]any
		deploymentType DeploymentType
	}{
		{nil, DeploymentTypeSandbox},
		{map[string]any{"id": "d"}, DeploymentTypeSandbox},
		{threads, DeploymentTypeSandbox},
		{of("dev_zero", ""), DeploymentTypeDedicated},
	}
	for _, tc := range accepted {
		if err := checkRuntimeMatches(tc.existing, tc.deploymentType); err != nil {
			t.Errorf("checkRuntimeMatches(%v, %v) = %v", tc.existing, tc.deploymentType, err)
		}
	}
	refused := []struct {
		existing       map[string]any
		deploymentType DeploymentType
		want           string
	}{
		{of("dev_zero", ""), DeploymentTypeSandbox, "is an Agent Server"},
		{threads, DeploymentTypeServerless, "is a sandbox deployment"},
		// core-api serves its sandbox deployments over HTTP: it can't run a thread program.
		{of("sandbox", "core-api"), DeploymentTypeSandbox, "served by core-api"},
	}
	for _, tc := range refused {
		err := checkRuntimeMatches(tc.existing, tc.deploymentType)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("checkRuntimeMatches(%v, %v) = %v, want %q", tc.existing, tc.deploymentType, err, tc.want)
		}
	}
	err := checkRuntimeMatches(of("sandbox", ""), DeploymentTypeSandbox)
	if want := "the existing deployment is a sandbox deployment, but [tool.mda] runtime asks for a sandbox deployment on the sandbox-deployments controller; a deployment's runtime can't change, so deploy under another name or delete it first"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestDeploymentStatusPollStopsAfterFiveFailures(t *testing.T) {
	failures := 4
	if !pollFailureLimitReached(&failures) {
		t.Error("the fifth failure did not stop the poll")
	}
}

func TestDeploymentStatusPollRetriesTheFirstFourFailures(t *testing.T) {
	failures := 0
	for range 4 {
		if pollFailureLimitReached(&failures) {
			t.Fatalf("stopped after %d failures", failures)
		}
	}
}

func TestExternalImageUpdateRejectsAnInternalSourceDeployment(t *testing.T) {
	err := ensureExternalDeploymentSource("agent", map[string]any{"source": "internal_source"})
	if err == nil || !strings.Contains(err.Error(), "source types cannot be changed") {
		t.Errorf("err = %v", err)
	}
	err = ensureExternalDeploymentSource("agent", map[string]any{})
	if want := "Agent Server 'agent' uses source 'unknown'; Agent Server source types cannot be changed, so delete it or use a different --name"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestExternalImagePreflightChecksTheDeploymentSource(t *testing.T) {
	pushTo := "registry.example/agent"
	external, err := selectImageSource(true, &pushTo)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		source  string
		image   imageSource
		refused bool
	}{
		{"external image rejects an internal source deployment", "internal_source", external, true},
		{"external image accepts an external source deployment", "external_docker", external, false},
		{"internal source does not require an external deployment", "internal_source", imageSource{}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureRequestedDeploymentSource("agent", map[string]any{"source": tc.source}, tc.image)
			if tc.refused != (err != nil) {
				t.Fatalf("err = %v", err)
			}
			if tc.refused && !strings.Contains(err.Error(), "source types cannot be changed") {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestRevisionStatusDisplay(t *testing.T) {
	tests := []struct{ status, want string }{
		// Terminal control characters never reach the terminal.
		{"BUILDING\nsecret", "UNKNOWN"},
		{"DEPLOY_PENDING", "DEPLOY_PENDING"},
		{"", "UNKNOWN"},
		{strings.Repeat("A", 65), "UNKNOWN"},
		{"deployed", "UNKNOWN"},
	}
	for _, tc := range tests {
		if got := displayRevisionStatus(tc.status); got != tc.want {
			t.Errorf("displayRevisionStatus(%q) = %q, want %q", tc.status, got, tc.want)
		}
	}
}

func TestFirstDeployCollisions(t *testing.T) {
	tests := []struct {
		name     string
		existing map[string]any
		foreign  bool
		want     firstDeployCollisions
	}{
		{"empty when resources do not exist", nil, false, firstDeployCollisions{}},
		{"include a foreign context hub repo", nil, true, firstDeployCollisions{contextHubRepo: true}},
		{"include existing langsmith deployment", map[string]any{"is_managed_deep_agent": false}, false, firstDeployCollisions{langsmithDeployment: true}},
		{"include both existing resources", map[string]any{}, true, firstDeployCollisions{contextHubRepo: true, langsmithDeployment: true}},
		{"empty for managed redeploy", map[string]any{"is_managed_deep_agent": true}, true, firstDeployCollisions{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := newFirstDeployCollisions(tc.existing, tc.foreign); got != tc.want {
				t.Errorf("collisions = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestCollisionConfirmation(t *testing.T) {
	deployment := firstDeployCollisions{langsmithDeployment: true}
	both := firstDeployCollisions{contextHubRepo: true, langsmithDeployment: true}
	repo := firstDeployCollisions{contextHubRepo: true}
	tests := []struct {
		name             string
		collisions       firstDeployCollisions
		yes, interactive bool
		want             collisionDecision
	}{
		{"not required when resources do not exist", firstDeployCollisions{}, false, false, collisionProceed},
		{"not required in a terminal when resources do not exist", firstDeployCollisions{}, false, true, collisionProceed},
		{"not required with yes when resources do not exist", firstDeployCollisions{}, true, false, collisionProceed},
		{"answered by yes without a terminal", both, true, false, collisionProceed},
		{"skips the prompt with yes in a terminal", deployment, true, true, collisionProceed},
		{"can prompt in interactive terminal", repo, false, true, collisionPrompt},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := decideCollision("my-agent", tc.collisions, tc.yes, tc.interactive)
			if err != nil || got != tc.want {
				t.Errorf("decision = %v, %v; want %v", got, err, tc.want)
			}
		})
	}

	_, err := decideCollision("my-agent", deployment, false, false)
	if want := "Resources for Agent Server 'my-agent' already exist and require confirmation before they can be overwritten. Re-run with --yes to overwrite them, or pass --name to deploy under a different name."; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestSchedulesSummary(t *testing.T) {
	tests := []struct {
		created, removed int
		want             string
		ok               bool
	}{
		{0, 0, "", false},
		{0, 2, "Removed 2 schedule(s)", true},
		{3, 0, "Reconciled 3 schedule(s)", true},
		{3, 2, "Reconciled 3 schedule(s)", true},
	}
	for _, tc := range tests {
		if got, ok := schedulesSummary(tc.created, tc.removed); got != tc.want || ok != tc.ok {
			t.Errorf("schedulesSummary(%d, %d) = %q, %v", tc.created, tc.removed, got, ok)
		}
	}
}

func TestScheduleReconcileWarningKeepsTheCauseAndTheNextStep(t *testing.T) {
	err := errors.New("failed to search existing managed crons: operation timed out")
	warning := scheduleReconcileWarning(err, 2)
	for _, want := range []string{"failed to search existing managed crons", "operation timed out", "Re-run `mda deploy`"} {
		if !strings.Contains(warning, want) {
			t.Errorf("warning %q lacks %q", warning, want)
		}
	}
}

func TestScheduleReconcileWarningFlagsStaleCronsWhenNothingIsAuthored(t *testing.T) {
	err := errors.New("operation timed out")
	if warning := scheduleReconcileWarning(err, 0); !strings.Contains(warning, "previous deploy") {
		t.Errorf("warning = %q", warning)
	}
	if warning := scheduleReconcileWarning(err, 1); !strings.Contains(warning, "missing or stale") {
		t.Errorf("warning = %q", warning)
	}
}

func TestHTTPChannelLinksIncludeReceiveOnlyChannelsAndUseDeclaredPaths(t *testing.T) {
	requirements := ChannelRequirements(stepsObject(t, `{
		"orders": {"provider": "custom", "autoReply": false, "eventsPath": "/channels/orders/events"},
		"support": {"provider": "slack", "eventsPath": "/channels/support/events"},
		"alerts": {"provider": "custom", "autoReply": true, "eventsPath": "/channels/alerts/events"},
		"slack": {"transport": "trigger_server"},
		"sender": {"provider": "custom", "autoReply": true}
	}`))
	want := []labeledLink{
		{"alerts", "https://agent.example/base/channels/alerts/events"},
		{"orders", "https://agent.example/base/channels/orders/events"},
	}
	if got := httpChannelLinks("https://agent.example/base/", requirements); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
}

func TestHTTPChannelLinksAreEmptyWithoutHTTPChannels(t *testing.T) {
	for _, requirements := range []string{
		`{}`,
		`{"slack": {"transport": "trigger_server"}}`,
		`{"github": {"provider": "github", "eventsPath": "/channels/github/events"}}`,
		`{"slack": {"provider": "slack", "eventsPath": "/channels/slack/events"}}`,
	} {
		if links := httpChannelLinks("https://agent.example", ChannelRequirements(stepsObject(t, requirements))); len(links) != 0 {
			t.Errorf("httpChannelLinks(%s) = %v", requirements, links)
		}
	}
}

func TestChannelSetupRequiresALiveURL(t *testing.T) {
	_, err := requireTriggerRegistrationURL("", true)
	if want := "Deployment started, but channel setup could not complete because no revision was available to track; retry `mda deploy` once the Agent Server is live."; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
	if url, err := requireTriggerRegistrationURL("https://agent.example", true); err != nil || url != "https://agent.example" {
		t.Errorf("url = %q, %v", url, err)
	}
	// A missing revision remains non-fatal without a trigger channel.
	if url, err := requireTriggerRegistrationURL("", false); err != nil || url != "" {
		t.Errorf("url = %q, %v", url, err)
	}
}

func TestNoWaitDeploysWhenNoChannelWaitsForTheNewRevision(t *testing.T) {
	if err := ensureChannelsAllowNoWait(nil, false); err != nil {
		t.Error(err)
	}
	if err := ensureChannelsAllowNoWait([]ChannelKind{ChannelSlack}, true); err != nil {
		t.Error(err)
	}
}

func TestNoWaitIsRefusedWhileAChannelWaitsForTheNewRevision(t *testing.T) {
	err := ensureChannelsAllowNoWait([]ChannelKind{ChannelSlack}, false)
	if want := "An agent with a Slack channel not set up yet cannot be deployed with --no-wait: a channel is set up once the new revision is live, the first that can receive its events. Run `mda deploy` without --no-wait this time; once the channels are set up, later deploys can use --no-wait."; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestNoWaitRefusalNamesEveryWaitingChannel(t *testing.T) {
	err := ensureChannelsAllowNoWait([]ChannelKind{ChannelSlack, ChannelGitHub, ChannelLinear}, false)
	if want := "An agent with Slack, GitHub and Linear channels not set up yet cannot be deployed with --no-wait"; err == nil || !strings.HasPrefix(err.Error(), want) {
		t.Errorf("err = %v", err)
	}
}

func TestDeploymentLinks(t *testing.T) {
	dashboard := "https://smith.langchain.com/o/t-1/host/deployments/dep-1"
	studio := "https://smith.langchain.com/o/t-1/studio/thread?hostProjectId=dep-1&organizationId=t-1&mode=chat"
	want := []labeledLink{
		{"Agent Server", "https://agent.us.langgraph.app"},
		{"Dashboard", dashboard},
		{"Chat in Studio", studio},
	}
	if got := deploymentLinks("https://agent.us.langgraph.app", dashboard, studio); !reflect.DeepEqual(got, want) {
		t.Errorf("links = %v, want %v", got, want)
	}
	// The dashboard and Studio are left out when the tenant is unknown.
	if got := deploymentLinks("https://agent.us.langgraph.app", "", ""); !reflect.DeepEqual(got, want[:1]) {
		t.Errorf("links = %v, want %v", got, want[:1])
	}
}

func TestDeploymentIDStatusRecord(t *testing.T) {
	record, ok := deploymentIDStatusRecord("7AD71A02-1C0E-4477-A0E4-D27E108E5AB6")
	if !ok || record != "Deployment ID: 7ad71a02-1c0e-4477-a0e4-d27e108e5ab6" {
		t.Errorf("record = %q, %v", record, ok)
	}
	if record, ok := deploymentIDStatusRecord("id\nDeployment status: DEPLOYED"); ok {
		t.Errorf("untrusted text was recorded: %q", record)
	}

	var out bytes.Buffer
	reportNonInteractiveDeploymentID(&out, "7AD71A02-1C0E-4477-A0E4-D27E108E5AB6")
	reportNonInteractiveDeploymentID(&out, "not-an-id")
	if got := out.String(); got != "Deployment ID: 7ad71a02-1c0e-4477-a0e4-d27e108e5ab6\n" {
		t.Errorf("output = %q", got)
	}
}

func TestScheduleCronRequestMapsGraphToAssistantID(t *testing.T) {
	threadID, onThread, payload, err := scheduleCronRequest("daily", stepsOrdered(t, `{
		"graph": "agent",
		"schedule": "0 9 * * *",
		"input": {"messages": [{"role": "user", "content": "Hi"}]},
		"metadata": {"mda_managed": true, "mda_schedule": "daily"},
		"on_run_completed": "delete"
	}`))
	if err != nil || onThread || threadID != "" {
		t.Fatalf("thread = %q, %v, %v", threadID, onThread, err)
	}
	if assistant, _ := payload.Get("assistant_id"); assistant != "agent" {
		t.Errorf("assistant_id = %v", assistant)
	}
	if _, has := payload.Get("graph"); has {
		t.Error("graph was left in the payload")
	}
	if completed, _ := payload.Get("on_run_completed"); completed != "delete" {
		t.Errorf("on_run_completed = %v", completed)
	}
}

func TestScheduleCronRequestExtractsThreadID(t *testing.T) {
	cron := stepsOrdered(t, `{
		"graph": "agent",
		"thread_id": "nightly-thread",
		"schedule": "30 2 * * *",
		"input": {"messages": [{"role": "user", "content": "Sweep"}]},
		"metadata": {"mda_managed": true, "mda_schedule": "nightly"}
	}`)
	threadID, onThread, payload, err := scheduleCronRequest("nightly", cron)
	if err != nil || !onThread || threadID != "nightly-thread" {
		t.Fatalf("thread = %q, %v, %v", threadID, onThread, err)
	}
	if assistant, _ := payload.Get("assistant_id"); assistant != "agent" {
		t.Errorf("assistant_id = %v", assistant)
	}
	if _, has := payload.Get("thread_id"); has {
		t.Error("thread_id was left in the payload")
	}
	// The compiled schedule is reused across reconciles, so it stays whole.
	if _, has := cron.Get("thread_id"); !has || cron.Len() != 5 {
		t.Errorf("the compiled schedule was changed: %v", cron.Keys())
	}

	if _, _, _, err := scheduleCronRequest("broken", nil); err == nil || err.Error() != "schedule 'broken' did not compile to an object" {
		t.Errorf("err = %v", err)
	}
}

func stepsCrons(t *testing.T, text string) []any {
	t.Helper()
	crons, ok := decodeTestJSON(t, text).([]any)
	if !ok {
		t.Fatalf("%s is not an array", text)
	}
	return crons
}

func TestManagedCronIDsReadsBareSearchArray(t *testing.T) {
	response := stepsCrons(t, `[
		{"cron_id": "cron-1", "metadata": {"mda_managed": true, "mda_schedule": "daily"}},
		{"cron_id": "cron-2", "metadata": {"mda_managed": true, "mda_managed_by": "runtime"}},
		{"id": "not-a-cron-id"}
	]`)
	if got, want := managedCronIDs(response, false), []string{"cron-1", "cron-2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}

func TestManagedCronIDsPreservesRuntimeAndUnmanagedRecordsOnDeploy(t *testing.T) {
	response := stepsCrons(t, `[
		{"cron_id": "legacy", "metadata": {"mda_managed": true, "mda_schedule": "daily"}},
		{"cron_id": "deploy", "metadata": {"mda_managed": true, "mda_managed_by": "deploy"}},
		{"cron_id": "runtime", "metadata": {"mda_managed": true, "mda_schedule": "daily", "mda_managed_by": "runtime"}},
		{"cron_id": "unknown", "metadata": {"mda_managed": true, "mda_managed_by": "unknown"}},
		{"cron_id": "unmarked", "metadata": {"mda_managed": true}},
		{"cron_id": "foreign", "metadata": {"mda_schedule": "daily"}}
	]`)
	if got, want := managedCronIDs(response, true), []string{"legacy", "deploy"}; !reflect.DeepEqual(got, want) {
		t.Errorf("deploy ids = %v, want %v", got, want)
	}
	if got, want := managedCronIDs(response, false), []string{"legacy", "deploy", "runtime", "unknown", "unmarked"}; !reflect.DeepEqual(got, want) {
		t.Errorf("all ids = %v, want %v", got, want)
	}
}

// recordingCrons is a cronAPI that records the calls a reconcile makes.
type recordingCrons struct {
	existing []any
	calls    []string
	failOn   string
}

func (r *recordingCrons) record(call string) error {
	r.calls = append(r.calls, call)
	if r.failOn != "" && strings.HasPrefix(call, r.failOn) {
		return errors.New("operation timed out")
	}
	return nil
}

func (r *recordingCrons) SearchManagedCrons(context.Context, string) ([]any, error) {
	return r.existing, r.record("search")
}

func (r *recordingCrons) CreateCron(_ context.Context, _ string, payload any) (any, error) {
	body, _ := json.Marshal(payload)
	return nil, r.record("create " + string(body))
}

func (r *recordingCrons) CreateThreadCron(_ context.Context, _, threadID string, payload any) (any, error) {
	body, _ := json.Marshal(payload)
	return nil, r.record("create on " + threadID + " " + string(body))
}

func (r *recordingCrons) DeleteCron(_ context.Context, _, cronID string) error {
	return r.record("delete " + cronID)
}

func TestReconcileReplacesDeployCronsInScheduleNameOrder(t *testing.T) {
	crons := &recordingCrons{existing: stepsCrons(t, `[
		{"cron_id": "old", "metadata": {"mda_managed": true, "mda_managed_by": "deploy"}},
		{"cron_id": "runtime", "metadata": {"mda_managed": true, "mda_managed_by": "runtime"}}
	]`)}
	schedules := ScheduleCrons{
		"nightly": stepsOrdered(t, `{"graph": "agent", "thread_id": "t-1", "schedule": "30 2 * * *"}`),
		"daily":   stepsOrdered(t, `{"graph": "helper", "schedule": "0 9 * * *", "end_time": null}`),
	}
	removed, err := reconcileSchedulesAtURL(context.Background(), crons, "https://agent.example", schedules)
	if err != nil || removed != 1 {
		t.Fatalf("removed = %d, %v", removed, err)
	}
	want := []string{
		"search",
		"delete old",
		// Removing `graph` moves the last field into its place, as the Rust CLI's payload has it.
		`create {"end_time":null,"schedule":"0 9 * * *","assistant_id":"helper"}`,
		`create on t-1 {"schedule":"30 2 * * *","assistant_id":"agent"}`,
	}
	if !reflect.DeepEqual(crons.calls, want) {
		t.Errorf("calls = %q, want %q", crons.calls, want)
	}
}

func TestReconcileFailuresNameTheStepThatFailed(t *testing.T) {
	schedules := ScheduleCrons{"daily": stepsOrdered(t, `{"schedule": "0 9 * * *"}`)}
	existing := stepsCrons(t, `[{"cron_id": "old", "metadata": {"mda_managed": true, "mda_managed_by": "deploy"}}]`)
	tests := []struct{ failOn, want string }{
		{"search", "failed to search existing managed crons: operation timed out"},
		{"delete", "failed to delete existing cron old: operation timed out"},
		{"create", "failed to create cron for schedule 'daily': operation timed out"},
	}
	for _, tc := range tests {
		crons := &recordingCrons{existing: existing, failOn: tc.failOn}
		if _, err := reconcileSchedulesAtURL(context.Background(), crons, "https://agent.example", schedules); err == nil || err.Error() != tc.want {
			t.Errorf("fail on %s: err = %v, want %q", tc.failOn, err, tc.want)
		}
	}
}

func TestSourceUploadCarriesNoLangSmithCredentials(t *testing.T) {
	var mu sync.Mutex
	var got *http.Request
	var body []byte
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		got = r.Clone(context.Background())
		var buffer bytes.Buffer
		_, _ = buffer.ReadFrom(r.Body)
		body = buffer.Bytes()
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, _ = w.Write([]byte("signature expired"))
		}
	}))
	t.Cleanup(server.Close)
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_secret")

	if err := uploadToGCS(context.Background(), server.URL+"/bucket/object?X-Goog-Signature=abc", []byte("archive")); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodPut || got.URL.Path != "/bucket/object" || got.URL.RawQuery != "X-Goog-Signature=abc" || string(body) != "archive" {
		t.Errorf("request = %s %s, body %q", got.Method, got.URL, body)
	}
	if got.ContentLength != 7 || got.Header.Get("Content-Type") != "application/gzip" || got.Header.Get("X-Goog-Content-Length-Range") != "0,209715200" {
		t.Errorf("headers = %v, content length %d", got.Header, got.ContentLength)
	}
	for _, name := range []string{"X-Api-Key", "Authorization", "X-Tenant-Id", "Cookie"} {
		if value := got.Header.Get(name); value != "" {
			t.Errorf("upload sent %s", name)
		}
	}

	status = http.StatusForbidden
	err := uploadToGCS(context.Background(), server.URL+"/bucket/object", []byte("archive"))
	if want := "source upload failed with status 403 Forbidden: signature expired"; err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestSourceUploadRefusesACrossOriginRedirect(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the upload followed a redirect to another origin")
	}))
	t.Cleanup(other.Close)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/elsewhere", http.StatusTemporaryRedirect)
	}))
	t.Cleanup(server.Close)

	err := uploadToGCS(context.Background(), server.URL+"/bucket/object", []byte("archive"))
	if err == nil || !strings.HasPrefix(err.Error(), "source upload failed: ") || !strings.Contains(err.Error(), "cross-origin redirect refused") {
		t.Errorf("err = %v", err)
	}
}

func shortenPolls(t *testing.T) {
	t.Helper()
	previous := pollInterval
	pollInterval = time.Millisecond
	t.Cleanup(func() { pollInterval = previous })
}

// revisionStub serves one deployment whose revision reports statuses in turn,
// repeating the last.
func revisionStub(t *testing.T, statuses ...string) *stubServer {
	t.Helper()
	var mu sync.Mutex
	polls := 0
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch r.Path {
		case "/v2/deployments/dep-1/revisions":
			return 200, `{"resources":[{"id":"rev-1"}]}`
		case "/v2/deployments/dep-1/revisions/rev-1":
			mu.Lock()
			defer mu.Unlock()
			status := statuses[min(polls, len(statuses)-1)]
			polls++
			if status == "" {
				return 502, `{"detail":"bad gateway"}`
			}
			return 200, `{"status":"` + status + `"}`
		case "/v2/deployments/dep-1":
			return 200, `{"id":"dep-1","source_config":{"custom_url":"https://agent.example/"}}`
		}
		return 404, `{"detail":"not found"}`
	})
}

func TestPollReportsEachStatusUntilTheDeploymentIsLive(t *testing.T) {
	shortenPolls(t)
	stub := revisionStub(t, "BUILDING", "BUILDING", "", "BUILDING", "DEPLOYING", "DEPLOYED")
	var out bytes.Buffer
	url, err := pollAndReport(context.Background(), &out, stubClient(t, stub), "dep-1", "my-agent", "", time.Minute)
	if err != nil || url != "https://agent.example" {
		t.Fatalf("url = %q, %v", url, err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 || lines[0] != "Deployment status: BUILDING" || !strings.HasPrefix(lines[1], "warning: could not check deployment status (") ||
		!strings.HasSuffix(lines[1], "); retrying") || lines[2] != "Deployment status: BUILDING" || lines[3] != "Deployment status: DEPLOYING" || lines[4] != "Deployment status: DEPLOYED" {
		t.Errorf("output = %q", out.String())
	}
	first := stub.recorded()[0]
	if first.Method != "GET" || first.Path != "/v2/deployments/dep-1/revisions" || first.Query != "limit=1" {
		t.Errorf("first request = %s %s?%s", first.Method, first.Path, first.Query)
	}
}

func TestPollFailuresNameTheStatusThatEndedTheWait(t *testing.T) {
	shortenPolls(t)
	t.Setenv("NO_COLOR", "1")
	tests := []struct {
		name     string
		statuses []string
		timeout  time.Duration
		want     string
		note     string
	}{
		{"failed build", []string{"BUILD_FAILED"}, time.Minute, "deployment of 'my-agent' failed with status BUILD_FAILED", "Inspect the failure"},
		{"interrupted", []string{"INTERRUPTED"}, time.Minute, "deployment of 'my-agent' was interrupted (status INTERRUPTED)", "Inspect the Agent Server"},
		{"no status before the deadline", []string{"BUILDING"}, 0, "timed out waiting for 'my-agent' to deploy (no status reported)", "Inspect the Agent Server"},
		{"still deploying at the deadline", []string{"BUILDING"}, 50 * time.Millisecond, "deployment of 'my-agent' did not reach DEPLOYED (last status: BUILDING)", "Inspect the Agent Server"},
		{"lost connection", []string{""}, time.Minute, "lost connection while polling deployment status: ", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := revisionStub(t, tc.statuses...)
			var out bytes.Buffer
			_, err := pollAndReport(context.Background(), &out, stubClient(t, stub), "dep-1", "my-agent", "https://smith.example/d", tc.timeout)
			if err == nil || !strings.HasPrefix(err.Error(), tc.want) || IsCancellation(err) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
			if tc.note != "" && !strings.Contains(out.String(), "◇  "+tc.note) {
				t.Errorf("output %q lacks the %q note", out.String(), tc.note)
			}
			if tc.note != "" && !strings.Contains(out.String(), "https://smith.example/d") {
				t.Errorf("output %q lacks the dashboard link", out.String())
			}
		})
	}
}

func TestPollStopsQuietlyWhenTheDeveloperInterrupts(t *testing.T) {
	shortenPolls(t)
	stub := revisionStub(t, "BUILDING")
	ctx, cancel := context.WithCancel(context.Background())
	client := stubClient(t, stub)
	time.AfterFunc(20*time.Millisecond, cancel)
	if _, err := pollAndReport(ctx, &bytes.Buffer{}, client, "dep-1", "my-agent", "", time.Minute); !IsCancellation(err) {
		t.Errorf("err = %v", err)
	}
}

func TestPollWithoutARevisionClosesTheSession(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Path == "/v2/deployments/dep-1/revisions" {
			return 200, `{"resources":[]}`
		}
		return 404, `{"detail":"not found"}`
	})
	t.Setenv("NO_COLOR", "1")
	var out bytes.Buffer
	url, err := pollAndReport(context.Background(), &out, stubClient(t, stub), "dep-1", "my-agent", "", time.Minute)
	if err != nil || url != "" {
		t.Fatalf("url = %q, %v", url, err)
	}
	if want := "└  Build triggered for 'my-agent'. No revision to track yet.\n"; !strings.HasSuffix(out.String(), want) {
		t.Errorf("output = %q", out.String())
	}
}

func TestSandboxDeploymentsServeRoutesFromTheirServerFunction(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Path == "/v2/sandboxes/functions/server-dep-1" {
			return 200, `{"url":"https://server.example"}`
		}
		return 404, `{"detail":"not found"}`
	})
	client := stubClient(t, stub)
	if url, ok, err := routesURL(context.Background(), client, DeploymentTypeServerless, "dep-1", "https://agent.example"); err != nil || !ok || url != "https://agent.example" {
		t.Errorf("agent server routes = %q, %v, %v", url, ok, err)
	}
	if len(stub.recorded()) != 0 {
		t.Error("an Agent Server's routes needed a lookup")
	}
	if url, ok, err := routesURL(context.Background(), client, DeploymentTypeSandbox, "dep-1", "https://agent.example"); err != nil || !ok || url != "https://server.example" {
		t.Errorf("sandbox routes = %q, %v, %v", url, ok, err)
	}
	if _, ok, err := routesURL(context.Background(), client, DeploymentTypeSandbox, "dep-2", "https://agent.example"); err != nil || ok {
		t.Errorf("a sandbox deployment without a server: %v, %v", ok, err)
	}
}

func TestExistingDeploymentsAreReusedWithoutCreatingOne(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 500, `{"detail":"unexpected request"}` })
	client := stubClient(t, stub)
	t.Setenv("NO_COLOR", "1")
	var out bytes.Buffer
	existing := map[string]any{"id": "dep-1", "name": "my-agent-ab12", "source": "external_docker"}

	if id, err := resolveOrCreateDeployment(context.Background(), &out, client, "my-agent", existing, DeploymentTypeServerless, nil); err != nil || id != "dep-1" {
		t.Errorf("id = %q, %v", id, err)
	}
	if id, err := resolveOrCreateAgentDeployment(context.Background(), &out, client, DeploymentAgent{AgentID: "my-agent", Environment: AgentEnvironmentProduction}, existing, DeploymentTypeServerless, nil); err != nil || id != "dep-1" {
		t.Errorf("agent id = %q, %v", id, err)
	}
	if id, created, err := resolveOrCreateExternalDeployment(context.Background(), &out, client, "my-agent", nil, existing, "registry.example/agent@sha256:abc", nil); err != nil || id != "dep-1" || created != nil {
		t.Errorf("external id = %q, %v, %v", id, created, err)
	}
	want := "◇  Found existing Agent Server dep-1\n│  \n●  Agent Server: my-agent-ab12\n│  \n◇  Found Agent Server dep-1\n│  \n"
	if out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if len(stub.recorded()) != 0 {
		t.Errorf("requests = %v", stub.recorded())
	}
}

func TestANewDeploymentIsCreatedWhenNoneExists(t *testing.T) {
	stub := newStubServer(t, func(r recordedRequest) (int, string) {
		if r.Method == "POST" && r.Path == "/v2/deployments" {
			return 200, `{"id":"dep-9","name":"my-agent"}`
		}
		return 500, `{"detail":"unexpected request"}`
	})
	t.Setenv("NO_COLOR", "1")
	var out bytes.Buffer
	id, err := resolveOrCreateDeployment(context.Background(), &out, stubClient(t, stub), "my-agent", nil, DeploymentTypeServerless, nil)
	if err != nil || id != "dep-9" {
		t.Fatalf("id = %q, %v", id, err)
	}
	if want := "◇  No existing Agent Server — creating a new one\n│  \n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func collisionStub(t *testing.T, deployments, deployment, repo cannedResponse) *stubServer {
	t.Helper()
	return newStubServer(t, func(r recordedRequest) (int, string) {
		switch {
		case r.Path == "/v2/deployments":
			return deployments.status, deployments.body
		case strings.HasPrefix(r.Path, "/v2/deployments/"):
			return deployment.status, deployment.body
		}
		return repo.status, repo.body
	})
}

func collisionClients(t *testing.T, stub *stubServer) (*Client, *ContextHubClient) {
	t.Helper()
	client := stubClient(t, stub)
	hub, err := newContextHubClient(client, stub.URL, stub.URL)
	if err != nil {
		t.Fatal(err)
	}
	return client, hub
}

func TestAManagedRedeployPassesTheGateWithoutAsking(t *testing.T) {
	// The listing is trimmed: the marker only shows on the full object.
	stub := collisionStub(t,
		cannedResponse{200, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`},
		cannedResponse{200, `{"id":"dep-1","name":"my-agent","is_managed_deep_agent":true}`},
		cannedResponse{500, `{"detail":"the Context Hub was consulted"}`},
	)
	client, hub := collisionClients(t, stub)
	term := &Terminal{Stdin: strings.NewReader(""), Stderr: &bytes.Buffer{}}
	gate, err := confirmFirstDeployCollisions(context.Background(), term, client, hub, "my-agent", nil, imageSource{}, false)
	if err != nil || gate.Cancelled || gate.Existing["id"] != "dep-1" || gate.Existing["is_managed_deep_agent"] != true {
		t.Fatalf("gate = %+v, %v", gate, err)
	}
	var calls []string
	for _, request := range stub.recorded() {
		calls = append(calls, request.Method+" "+request.Path)
	}
	if want := []string{"GET /v2/deployments", "GET /v2/deployments/dep-1"}; !reflect.DeepEqual(calls, want) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestAnImageDeployIntoASourceDeploymentStopsAtTheGate(t *testing.T) {
	stub := collisionStub(t,
		cannedResponse{200, `{"resources":[{"id":"dep-1","name":"my-agent","source":"internal_source","is_managed_deep_agent":true}]}`},
		cannedResponse{500, `{}`},
		cannedResponse{500, `{}`},
	)
	pushTo := "registry.example/agent"
	source, err := selectImageSource(true, &pushTo)
	if err != nil {
		t.Fatal(err)
	}
	term := &Terminal{Stdin: strings.NewReader(""), Stderr: &bytes.Buffer{}}
	client, hub := collisionClients(t, stub)
	_, err = confirmFirstDeployCollisions(context.Background(), term, client, hub, "my-agent", nil, source, true)
	if err == nil || !strings.Contains(err.Error(), "source types cannot be changed") {
		t.Errorf("err = %v", err)
	}
	if len(stub.recorded()) != 1 {
		t.Errorf("requests = %v", stub.recorded())
	}
}

func TestAForeignContextHubRepoIsOverwrittenOnlyWithConsent(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	tests := []struct {
		name        string
		answer      string
		interactive bool
		yes         bool
		cancelled   bool
		wantErr     string
		wantPrompt  bool
	}{
		{name: "unattended without --yes fails", wantErr: "Resources for Agent Server 'my-agent' already exist and require confirmation"},
		{name: "--yes proceeds without asking", yes: true},
		{name: "declining cancels", answer: "n\n", interactive: true, cancelled: true, wantPrompt: true},
		{name: "enter declines", answer: "\n", interactive: true, cancelled: true, wantPrompt: true},
		{name: "accepting proceeds", answer: "y\n", interactive: true, wantPrompt: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := collisionStub(t,
				cannedResponse{200, `{"resources":[]}`},
				cannedResponse{500, `{}`},
				cannedResponse{200, `{"repo":{"tags":["someone-elses"]}}`},
			)
			client, hub := collisionClients(t, stub)
			var out bytes.Buffer
			term := &Terminal{Stdin: strings.NewReader(tc.answer), Stderr: &out, StdinIsTerminal: tc.interactive}
			gate, err := confirmFirstDeployCollisions(context.Background(), term, client, hub, "my-agent", nil, imageSource{}, tc.yes)
			if tc.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v", err)
				}
			} else if err != nil || gate.Cancelled != tc.cancelled || gate.Existing != nil {
				t.Fatalf("gate = %+v, %v", gate, err)
			}
			if want := "▲  Context Hub repo 'my-agent' already exists and was not created by `mda deploy`. Deploying overwrites its instructions and deletes everything under skills/ that this project does not define (memories are preserved).\n"; !strings.Contains(out.String(), want) {
				t.Errorf("output %q lacks the overwrite warning", out.String())
			}
			if prompted := strings.Contains(out.String(), "Overwrite existing resources for 'my-agent' and continue?"); prompted != tc.wantPrompt {
				t.Errorf("prompted = %v, output %q", prompted, out.String())
			}
		})
	}
}
