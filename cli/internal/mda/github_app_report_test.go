package mda

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func testGitHubChannel() *githubChannel {
	return &githubChannel{
		name:       "github",
		eventsPath: "/channels/github/events",
		handled:    []string{"issue_comment.created", "issues.opened"},
		events:     []string{"issue_comment", "issues"},
		permissions: map[string]githubPermissionLevel{
			"issues":   githubPermissionWrite,
			"metadata": githubPermissionRead,
		},
		appName: "acme-triage",
		eventPermissions: []githubEventPermission{{
			name:   "issues",
			level:  githubPermissionWrite,
			events: []string{"issue_comment.created", "issues.opened"},
		}},
		transport: githubTransportWebhook,
	}
}

// testJSON parses a JSON document into maps and slices a test can change.
func testJSON(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

// testJSONAt is the value at path: object keys and array indexes.
func testJSONAt(value any, path ...any) any {
	for _, step := range path {
		switch step := step.(type) {
		case string:
			value = value.(map[string]any)[step]
		case int:
			value = value.([]any)[step]
		}
	}
	return value
}

// testJSONSet replaces the value at path with the JSON document text.
func testJSONSet(t *testing.T, root any, text string, path ...any) {
	t.Helper()
	last := len(path) - 1
	parent := testJSONAt(root, path[:last]...)
	switch step := path[last].(type) {
	case string:
		parent.(map[string]any)[step] = testJSON(t, text)
	case int:
		parent.([]any)[step] = testJSON(t, text)
	}
}

func testGitHubStatus(t *testing.T, value any) *GitHubChannelStatus {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	status := &GitHubChannelStatus{}
	if err := json.Unmarshal(encoded, status); err != nil {
		t.Fatal(err)
	}
	return status
}

func testGitHubHealthy(t *testing.T) map[string]any {
	t.Helper()
	return testJSON(t, `{
		"app": {
			"id": 1, "slug": "acme-triage",
			"owner": { "login": "acme", "type": "Organization" },
			"permissions": { "issues": "write", "metadata": "read" },
			"events": ["issue_comment", "issues"]
		},
		"installations": [{
			"id": 9, "account": { "login": "acme", "type": "Organization" },
			"repository_selection": "selected", "repositories": ["acme/api", "acme/web"],
			"permissions": { "issues": "write", "metadata": "read" }
		}]
	}`).(map[string]any)
}

// testGitHubReport is the report on value for the channel, with the agent's
// installation own (0 when unknown).
func testGitHubReport(t *testing.T, channel *githubChannel, value any, own uint64) githubReport {
	t.Helper()
	if own == 0 {
		return buildGitHubReport(channel, testGitHubStatus(t, value), nil)
	}
	return buildGitHubReport(channel, testGitHubStatus(t, value), &own)
}

func assertLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s =\n%s\nwant\n%s", what, strings.Join(got, "\n---\n"), strings.Join(want, "\n---\n"))
	}
}

const (
	testGitHubMismatch       = "GitHub App acme-triage's permissions do not match this channel."
	testGitHubNoAPI          = "GitHub has no API to change an App's permissions, so the App owner makes the changes below at"
	testGitHubPermissionsURL = "https://github.com/organizations/acme/settings/apps/acme-triage/permissions"
	testGitHubRemoveOrLower  = "Remove or lower (optional: deploy already keeps these out of the agent's token, but the App still holds them):"
)

func TestNarrowingIsADroppedPermissionOrALowerLevel(t *testing.T) {
	current := []string{"contents:write", "issues:read"}
	for _, tc := range []struct {
		from, to []string
		want     bool
	}{
		{current, current, false},
		{current, []string{"contents:write", "issues:write"}, false},
		{current, []string{"contents:write", "issues:read", "pull_requests:read"}, false},
		{current, []string{"issues:read"}, true},
		{current, []string{"contents:read", "issues:read"}, true},
		// A token without scopes has all of the App's permissions.
		{nil, current, true},
		{nil, nil, false},
		{current, nil, true},
	} {
		if got := githubNarrows(tc.from, tc.to); got != tc.want {
			t.Errorf("narrows(%v, %v) = %v", tc.from, tc.to, got)
		}
	}
}

func TestGrantedScopesKeepWhatTheInstallationCovers(t *testing.T) {
	required := map[string]githubPermissionLevel{
		"issues":        githubPermissionWrite,
		"metadata":      githubPermissionRead,
		"pull_requests": githubPermissionWrite,
	}
	granted := map[string]string{"issues": "write", "metadata": "read", "pull_requests": "read"}
	assertLines(t, "scopes", githubGrantedScopes(required, granted), []string{"issues:write", "metadata:read"})
	if githubGrants(required, granted) {
		t.Error("a lower level counts as granted")
	}
	granted["pull_requests"] = "write"
	if !githubGrants(required, granted) {
		t.Error("the same levels do not count as granted")
	}
}

func TestHealthyAppReportsReady(t *testing.T) {
	report := testGitHubReport(t, testGitHubChannel(), testGitHubHealthy(t), 0)
	want := githubReport{ready: "GitHub channel ready · App acme-triage (acme) · installed on acme/api, acme/web"}
	if !reflect.DeepEqual(report, want) {
		t.Fatalf("report = %+v", report)
	}
}

func TestMissingPermissionsAndEventsNameTheAppOwnerAndLink(t *testing.T) {
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `{ "issues": "read", "metadata": "read" }`, "app", "permissions")
	testJSONSet(t, value, `["issues"]`, "app", "events")
	report := testGitHubReport(t, testGitHubChannel(), value, 0)
	assertLines(t, "warnings", report.warnings, []string{strings.Join([]string{
		testGitHubMismatch,
		"",
		testGitHubNoAPI,
		testGitHubPermissionsURL,
		"",
		"Add (required):",
		"  issues         read → write  to reply to issue_comment.created, issues.opened",
		"  issue_comment  event         to receive issue_comment.created",
	}, "\n")})
	if report.ready == "" {
		t.Error("the channel is not reported ready")
	}
}

// testGitHubInstalledIn is count user installations of the App, each on older
// App permissions.
func testGitHubInstalledIn(t *testing.T, count int) map[string]any {
	t.Helper()
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `{ "issues": "write", "metadata": "read", "checks": "read" }`, "app", "permissions")
	installations := []any{}
	for i := range count {
		installations = append(installations, testJSON(t, fmt.Sprintf(`{
			"id": %d, "account": { "login": "user%d", "type": "User" },
			"repository_selection": "all",
			"permissions": { "issues": "write", "metadata": "read" }
		}`, 100+i, i)))
	}
	value["installations"] = installations
	return value
}

func testGitHubRequests(t *testing.T, count int, withRequester bool) []any {
	t.Helper()
	requests := []any{}
	for i := range count {
		request := testJSON(t, fmt.Sprintf(`{ "account": { "login": "org%d", "type": "Organization" } }`, i)).(map[string]any)
		if withRequester {
			request["requester"] = map[string]any{"login": fmt.Sprintf("dev%d", i)}
		}
		requests = append(requests, request)
	}
	return requests
}

func TestManyInstallationsAreSummedUpNotListed(t *testing.T) {
	value := testGitHubInstalledIn(t, 5)
	value["installations_truncated"] = true
	value["installation_requests"] = testGitHubRequests(t, 4, false)
	report := testGitHubReport(t, testGitHubChannel(), value, 0)

	if want := "GitHub channel ready · App acme-triage (acme) · installed on at least 5 accounts (user0, user1, user2 and at least 2 more)"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	for _, want := range []string{
		"Waiting for owners of 4 accounts to approve installing the App: org0, org1, org2 and 1 more.",
		"Owners of at least 5 accounts have not accepted the App's updated permissions (checks: read) yet: user0, user1, user2 and at least 2 more. Each owner accepts them in the installation's settings on GitHub.",
	} {
		if !slices.Contains(report.warnings, want) {
			t.Errorf("warnings = %q", report.warnings)
		}
	}
	for _, warning := range report.warnings {
		if strings.HasPrefix(warning, "An owner of") || strings.HasPrefix(warning, "Waiting for an owner") {
			t.Errorf("warnings = %q", report.warnings)
		}
	}
}

func TestInstallationRequestsPastTheReportAreALowerBound(t *testing.T) {
	value := testGitHubHealthy(t)
	value["installation_requests"] = testGitHubRequests(t, 5, false)
	value["installation_requests_truncated"] = true
	report := testGitHubReport(t, testGitHubChannel(), value, 0)
	if want := "Waiting for owners of at least 5 accounts to approve installing the App: org0, org1, org2 and at least 2 more."; !slices.Contains(report.warnings, want) {
		t.Errorf("warnings = %q", report.warnings)
	}
}

func TestAFewInstallationsAreStillListedOneByOne(t *testing.T) {
	report := testGitHubReport(t, testGitHubChannel(), testGitHubInstalledIn(t, 3), 0)
	if want := "GitHub channel ready · App acme-triage (acme) · installed on all repositories of user0; all repositories of user1; all repositories of user2"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	owners := 0
	for _, warning := range report.warnings {
		if strings.HasPrefix(warning, "An owner of user") {
			owners++
		}
	}
	if owners != 3 {
		t.Errorf("warnings = %q", report.warnings)
	}
}

func TestUnacceptedPermissionsAskTheInstallationOwner(t *testing.T) {
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `{ "issues": "write", "metadata": "read", "checks": "read" }`, "app", "permissions")
	report := testGitHubReport(t, testGitHubChannel(), value, 0)
	assertLines(t, "warnings", report.warnings, []string{
		strings.Join([]string{
			testGitHubMismatch,
			"",
			testGitHubNoAPI,
			testGitHubPermissionsURL,
			"",
			testGitHubRemoveOrLower,
			"  checks  read  unused",
		}, "\n"),
		"An owner of acme must accept the App's updated permissions (checks: read) at https://github.com/organizations/acme/settings/installations/9",
	})
	if len(report.notes) != 0 {
		t.Errorf("notes = %q", report.notes)
	}
}

func TestPermissionsAboveWhatTheChannelNeedsAreAWarning(t *testing.T) {
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `{ "contents": "write", "issues": "write", "metadata": "read", "pull_requests": "admin" }`, "app", "permissions")
	narrowed := testGitHubChannel()
	narrowed.permissions["contents"] = githubPermissionRead
	narrowed.permissions["pull_requests"] = githubPermissionWrite
	report := testGitHubReport(t, narrowed, value, 0)
	want := strings.Join([]string{
		testGitHubMismatch,
		"",
		testGitHubNoAPI,
		testGitHubPermissionsURL,
		"",
		testGitHubRemoveOrLower,
		"  contents       write → read   the channel needs only read",
		"  pull_requests  admin → write  the channel needs only write",
	}, "\n")
	if report.warnings[0] != want {
		t.Errorf("warning =\n%s", report.warnings[0])
	}
}

func TestTokenSummarySaysWhyAndWhatIsStillWaiting(t *testing.T) {
	explained := testGitHubChannel()
	explained.permissions["contents"] = githubPermissionRead
	explained.permissions["projects"] = githubPermissionWrite
	explained.permissions["pull_requests"] = githubPermissionWrite
	explained.eventPermissions = append(explained.eventPermissions, githubEventPermission{
		name:   "pull_requests",
		level:  githubPermissionWrite,
		events: []string{"pull_request_review.submitted"},
	})
	reported := testGitHubStatus(t, testGitHubHealthy(t))
	installation := &reported.Installations[0]

	// The App lacks projects, so its owner adds it before the installation
	// can accept it.
	summary := githubTokenSummary(explained, reported, installation,
		[]string{"contents:read", "issues:write", "metadata:read", "pull_requests:write"}, true)
	if want := strings.Join([]string{
		"The agent's GitHub token now has:",
		"  contents       read   from app.permissions",
		"  issues         write  to reply to issue_comment.created, issues.opened",
		"  pull_requests  write  to reply to pull_request_review.submitted",
		"",
		"Waiting for GitHub:",
		"  projects       write  from app.permissions",
		"",
		"1. The App owner grants projects (write) at https://github.com/organizations/acme/settings/apps/acme-triage/permissions",
		"2. An owner of acme accepts them at https://github.com/organizations/acme/settings/installations/9",
		"3. Run `mda deploy` again.",
	}, "\n"); summary != want {
		t.Errorf("summary =\n%s", summary)
	}

	// The App is not subscribed to every event either: step 1 says so.
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `[]`, "app", "events")
	unsubscribed := testGitHubStatus(t, value)
	summary = githubTokenSummary(explained, unsubscribed, &unsubscribed.Installations[0], []string{"issues:write", "metadata:read"}, false)
	if !strings.Contains(summary, "\n1. The App owner grants contents (read), projects (write) and pull_requests (write) and subscribes to the issue_comment and issues events at ") {
		t.Errorf("summary =\n%s", summary)
	}

	// The App has issues: write; only the installation has to accept it. A
	// lower level than the channel needs is still waiting.
	acceptOnly := []string{
		"",
		"Waiting for GitHub:",
		"  issues  write  to reply to issue_comment.created, issues.opened",
		"",
		"1. An owner of acme accepts them at https://github.com/organizations/acme/settings/installations/9",
		"2. Run `mda deploy` again.",
	}
	summary = githubTokenSummary(testGitHubChannel(), reported, installation, []string{"issues:read", "metadata:read"}, false)
	if want := strings.Join(append([]string{
		"The agent's GitHub token has:",
		"  issues  read   to reply to issue_comment.created, issues.opened",
	}, acceptOnly...), "\n"); summary != want {
		t.Errorf("summary =\n%s", summary)
	}

	summary = githubTokenSummary(testGitHubChannel(), reported, installation, []string{"metadata:read"}, false)
	if want := strings.Join(append([]string{
		"The agent's GitHub token has no permissions beyond reading repository metadata.",
	}, acceptOnly...), "\n"); summary != want {
		t.Errorf("summary =\n%s", summary)
	}

	// An installation past Agent Auth's report has no account type or
	// settings URL, so the step names the installation instead of a page.
	unlisted := &GitHubInstallation{ID: 77, Account: GitHubAccount{Login: "globex"}}
	summary = githubTokenSummary(testGitHubChannel(), reported, unlisted, []string{"metadata:read"}, false)
	if !strings.Contains(summary, "\n1. An owner of globex accepts them in that installation's settings on GitHub\n2. Run `mda deploy` again.") {
		t.Errorf("summary =\n%s", summary)
	}
}

func TestUnknownPermissionNamesGetAHint(t *testing.T) {
	misnamed := testGitHubChannel()
	for _, name := range []string{"projects", "pull_request", "zzz"} {
		misnamed.permissions[name] = githubPermissionWrite
	}
	report := testGitHubReport(t, misnamed, testGitHubHealthy(t), 0)
	assertLines(t, "warnings", report.warnings[:3], []string{
		"app.permissions names projects, which GitHub does not list as an App permission. Did you mean organization_projects or repository_projects?",
		"app.permissions names pull_request, which GitHub does not list as an App permission. Did you mean pull_requests?",
		"app.permissions names zzz, which GitHub does not list as an App permission.",
	})
	if warnings := testGitHubReport(t, testGitHubChannel(), testGitHubHealthy(t), 0).warnings; len(warnings) != 0 {
		t.Errorf("warnings = %q", warnings)
	}
	if !isKnownGitHubPermission("pull_requests") || isKnownGitHubPermission("pull_request") {
		t.Error("the known permissions are wrong about pull_requests")
	}
}

func TestNotInstalledLinksTheInstallPage(t *testing.T) {
	value := testGitHubHealthy(t)
	value["installations"] = []any{}
	testJSONSet(t, value, `[{ "account": { "login": "acme" }, "requester": { "login": "alice" } }]`, "installation_requests")
	report := testGitHubReport(t, testGitHubChannel(), value, 0)
	if report.ready != "" {
		t.Errorf("ready = %s", report.ready)
	}
	assertLines(t, "warnings", report.warnings, []string{
		"Waiting for an owner of acme to approve the installation requested by alice.",
		"GitHub App acme-triage is not installed yet. Install it on your repositories at https://github.com/apps/acme-triage/installations/new",
	})
}

func TestRepositoriesOutsideTheInstallationAreReported(t *testing.T) {
	limited := testGitHubChannel()
	limited.repositories = []string{"acme/api", "acme/docs"}
	report := testGitHubReport(t, limited, testGitHubHealthy(t), 0)
	assertLines(t, "warnings", report.warnings, []string{
		"The installation on acme does not include acme/docs, which this channel is limited to. Add them at https://github.com/organizations/acme/settings/installations/9",
	})

	for field, text := range map[string]string{"repository_selection": `"all"`, "repositories_truncated": `true`} {
		value := testGitHubHealthy(t)
		testJSONSet(t, value, text, "installations", 0, field)
		if warnings := testGitHubReport(t, limited, value, 0).warnings; len(warnings) != 0 {
			t.Errorf("%s: warnings = %q", field, warnings)
		}
	}

	limited.repositories = []string{"other/api"}
	if warnings := testGitHubReport(t, limited, testGitHubHealthy(t), 0).warnings; len(warnings) == 0 || !strings.Contains(warnings[0], "other/api") {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestSuspendedInstallationsAreNotReady(t *testing.T) {
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `"2026-10-01T00:00:00Z"`, "installations", 0, "suspended_at")
	report := testGitHubReport(t, testGitHubChannel(), value, 0)
	if report.ready != "" {
		t.Errorf("ready = %s", report.ready)
	}
	assertLines(t, "warnings", report.warnings, []string{
		"The installation on acme is suspended, so it receives no events. Unsuspend it at https://github.com/organizations/acme/settings/installations/9",
	})
}

// testGitHubPublicApp is a public App: the agent's installation (9, all of
// acme's repositories) and others user installations, the first behind of
// which have not accepted `checks: read`, plus requests pending ones.
func testGitHubPublicApp(t *testing.T, others, behind, requests int) map[string]any {
	t.Helper()
	const appPermissions = `{ "checks": "read", "issues": "write", "metadata": "read" }`
	value := testGitHubHealthy(t)
	testJSONSet(t, value, appPermissions, "app", "permissions")
	testJSONSet(t, value, `"all"`, "installations", 0, "repository_selection")
	testJSONSet(t, value, appPermissions, "installations", 0, "permissions")
	installations := value["installations"].([]any)
	for index := range others {
		permissions := appPermissions
		if index < behind {
			permissions = `{ "issues": "write", "metadata": "read" }`
		}
		installations = append(installations, testJSON(t, fmt.Sprintf(`{
			"id": %d, "account": { "login": "user%d", "type": "User" },
			"repository_selection": "selected", "repositories": ["user%d/app"],
			"permissions": %s
		}`, 100+index, index, index, permissions)))
	}
	value["installations"] = installations
	value["installation_requests"] = testGitHubRequests(t, requests, true)
	return value
}

func TestManyInstallationsAreCountedAndTheAgentsOwnIsNamed(t *testing.T) {
	report := testGitHubReport(t, testGitHubChannel(), testGitHubPublicApp(t, 112, 100, 45), 9)
	if want := "GitHub channel ready · App acme-triage (acme) · this agent uses all repositories of acme · also installed on 112 other accounts (user0, user1, user2 and 109 more)"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	// Only the permission table is left as a warning: nothing is wrong with
	// the agent's own installation.
	if len(report.warnings) != 1 || !strings.Contains(report.warnings[0], "  checks  read  unused") {
		t.Errorf("warnings = %q", report.warnings)
	}
	assertLines(t, "notes", report.notes, []string{
		"Waiting for owners of 45 accounts to approve installing the App: org0, org1, org2 and 42 more.",
		"Owners of 100 other accounts have not accepted the App's updated permissions (checks: read) yet: user0, user1, user2 and 97 more. Each owner accepts them in the installation's settings on GitHub.",
	})
}

func TestTheAgentsOwnInstallationKeepsItsWarningInFull(t *testing.T) {
	value := testGitHubPublicApp(t, 112, 100, 0)
	testJSONSet(t, value, `{ "issues": "write", "metadata": "read" }`, "installations", 0, "permissions")
	report := testGitHubReport(t, testGitHubChannel(), value, 9)
	if len(report.warnings) != 2 || report.warnings[1] != "An owner of acme must accept the App's updated permissions (checks: read) at https://github.com/organizations/acme/settings/installations/9" {
		t.Errorf("warnings = %q", report.warnings)
	}
	if len(report.notes) == 0 || !strings.HasPrefix(report.notes[0], "Owners of 100 other accounts ") {
		t.Errorf("notes = %q", report.notes)
	}

	// Suspended, the agent's installation is not ready, and the others stay
	// warnings: the agent has no installation that works.
	value = testGitHubPublicApp(t, 5, 0, 0)
	testJSONSet(t, value, `"2026-10-01T00:00:00Z"`, "installations", 0, "suspended_at")
	report = testGitHubReport(t, testGitHubChannel(), value, 9)
	if len(report.warnings) < 2 || report.warnings[1] != "The installation on acme is suspended, so it receives no events. Unsuspend it at https://github.com/organizations/acme/settings/installations/9" {
		t.Errorf("warnings = %q", report.warnings)
	}
	if want := "GitHub channel ready · App acme-triage (acme) · installed on 5 accounts (user0, user1, user2 and 2 more)"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
}

func TestManyInstallationsOfAnUnknownAgentInstallationStayWarnings(t *testing.T) {
	report := testGitHubReport(t, testGitHubChannel(), testGitHubPublicApp(t, 112, 100, 45), 0)
	if want := "GitHub channel ready · App acme-triage (acme) · installed on 113 accounts (acme, user0, user1 and 110 more)"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	assertLines(t, "warnings", report.warnings[1:], []string{
		"Waiting for owners of 45 accounts to approve installing the App: org0, org1, org2 and 42 more.",
		"Owners of 100 accounts have not accepted the App's updated permissions (checks: read) yet: user0, user1, user2 and 97 more. Each owner accepts them in the installation's settings on GitHub.",
	})
	if len(report.notes) != 0 {
		t.Errorf("notes = %q", report.notes)
	}

	// A recorded installation GitHub no longer reports names nothing.
	if gone := testGitHubReport(t, testGitHubChannel(), testGitHubPublicApp(t, 112, 100, 45), 1); !reflect.DeepEqual(gone, report) {
		t.Errorf("report = %+v", gone)
	}
}

func TestAShortListIsPrintedInFull(t *testing.T) {
	report := testGitHubReport(t, testGitHubChannel(), testGitHubPublicApp(t, 2, 1, 1), 9)
	if want := "GitHub channel ready · App acme-triage (acme) · this agent uses all repositories of acme · also installed on user0/app; user1/app"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	listed := []string{
		"Waiting for an owner of org0 to approve the installation requested by dev0.",
		"An owner of user0 must accept the App's updated permissions (checks: read) at https://github.com/settings/installations/100",
	}
	assertLines(t, "notes", report.notes, listed)

	// Without the agent's installation, the same lines are warnings.
	report = testGitHubReport(t, testGitHubChannel(), testGitHubPublicApp(t, 2, 1, 1), 0)
	if want := "GitHub channel ready · App acme-triage (acme) · installed on all repositories of acme; user0/app; user1/app"; report.ready != want {
		t.Errorf("ready = %s", report.ready)
	}
	assertLines(t, "warnings", report.warnings[1:], listed)
}

func TestInstallationScopeWording(t *testing.T) {
	value := testGitHubHealthy(t)
	testJSONSet(t, value, `"all"`, "installations", 0, "repository_selection")
	if want := "GitHub channel ready · App acme-triage (acme) · installed on all repositories of acme"; testGitHubReport(t, testGitHubChannel(), value, 0).ready != want {
		t.Errorf("all repositories: %s", testGitHubReport(t, testGitHubChannel(), value, 0).ready)
	}

	value = testGitHubHealthy(t)
	testJSONSet(t, value, `["a/1", "a/2", "a/3", "a/4", "a/5", "a/6"]`, "installations", 0, "repositories")
	if ready := testGitHubReport(t, testGitHubChannel(), value, 0).ready; !strings.HasSuffix(ready, "installed on a/1, a/2, a/3, a/4, a/5 and more") {
		t.Errorf("many repositories: %s", ready)
	}

	value = testGitHubHealthy(t)
	testJSONSet(t, value, `[]`, "installations", 0, "repositories")
	if ready := testGitHubReport(t, testGitHubChannel(), value, 0).ready; !strings.HasSuffix(ready, "installed on no repositories of acme") {
		t.Errorf("no repositories: %s", ready)
	}

	value = testGitHubHealthy(t)
	testJSONSet(t, value, `{ "login": "alice", "type": "User" }`, "app", "owner")
	testJSONSet(t, value, `{ "login": "alice", "type": "User" }`, "installations", 0, "account")
	testJSONSet(t, value, `"x"`, "installations", 0, "suspended_at")
	if warnings := testGitHubReport(t, testGitHubChannel(), value, 0).warnings; len(warnings) == 0 || !strings.HasSuffix(warnings[0], "https://github.com/settings/installations/9") {
		t.Errorf("warnings = %q", warnings)
	}
}

func TestAnUnlistedSelectionIsCalledSelectedAndCoversTheChannelsRepositories(t *testing.T) {
	installation := &GitHubInstallation{Account: GitHubAccount{Login: "acme"}, RepositorySelection: "selected"}
	if scope := githubInstallationScope(installation); scope != "selected repositories of acme" {
		t.Errorf("scope = %q", scope)
	}
	channel := &githubChannel{repositories: []string{"acme/api"}}
	if missing := githubMissingRepositories(channel, installation); len(missing) != 0 {
		t.Errorf("missing = %q", missing)
	}
	installation.Repositories = []string{}
	if missing := githubMissingRepositories(channel, installation); len(missing) != 1 {
		t.Errorf("missing = %q", missing)
	}
}
