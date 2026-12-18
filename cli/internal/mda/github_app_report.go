package mda

// Port of crates/mda/src/deploy/github_app/report.rs: compare what the
// channel needs with what the GitHub App has, and word the result for the
// deploy output. Pure, so every message is unit-tested.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// githubListedRepositories is how many repositories are listed by name
	// before the summary switches to a count.
	githubListedRepositories = 5
	// githubListedAccounts is how many accounts are named before a list of
	// installations or requests switches to a count: a public App can have
	// hundreds. Past the 5,000 installations and 100 requests Agent Auth
	// reports, the list is cut off and its counts are lower bounds.
	githubListedAccounts = 3
)

// githubReport is what GitHub reports about the App, worded for the deploy
// output.
type githubReport struct {
	// ready is shown as success when the App is installed somewhere; empty
	// when it is not.
	ready string
	// warnings are things someone must fix on GitHub. Each names who acts and
	// where.
	warnings []string
	// notes are harmless observations.
	notes []string
}

// buildGitHubReport words what GitHub reports about the App for the deploy
// output. own is the installation the agent's token is minted on, nil when
// unknown: what is wrong with it is a warning of its own, while other
// accounts' installations and requests are counted, with a few named, and only
// noted, since they do not affect this agent. Without it, every installation
// might be the agent's, so they stay warnings, still counted when there are
// many.
func buildGitHubReport(channel *githubChannel, status *GitHubChannelStatus, ownID *uint64) githubReport {
	app := status.App
	permissionsURL := githubAppPermissionsURL(app.Owner.Login, app.Owner.IsOrganization(), app.Slug)
	var report githubReport

	for _, name := range channel.permissionNames() {
		if isKnownGitHubPermission(name) {
			continue
		}
		hint := ""
		if similar := similarGitHubPermissions(name); len(similar) > 0 {
			hint = fmt.Sprintf(" Did you mean %s?", joinedList(similar, "or"))
		}
		report.warnings = append(report.warnings, fmt.Sprintf("app.permissions names %s, which GitHub does not list as an App permission.%s", name, hint))
	}

	if changes, ok := githubAppChanges(channel, status, permissionsURL); ok {
		report.warnings = append(report.warnings, changes)
	}

	var own *GitHubInstallation
	var others []*GitHubInstallation
	for index := range status.Installations {
		installation := &status.Installations[index]
		if own == nil && ownID != nil && installation.ID == *ownID {
			own = installation
			continue
		}
		others = append(others, installation)
	}
	// Others' trouble is only noted once the agent has an installation that
	// works; until then it may be the agent's.
	othersNoted := own != nil && own.SuspendedAt == nil
	cut := status.InstallationsTruncated
	var aboutOthers []string

	requests := status.InstallationRequests
	if len(requests) <= githubListedAccounts {
		for _, request := range requests {
			requester := ""
			if request.Requester != nil {
				requester = " requested by " + request.Requester.Login
			}
			aboutOthers = append(aboutOthers, fmt.Sprintf("Waiting for an owner of %s to approve the installation%s.", request.Account.Login, requester))
		}
	} else {
		var accounts []string
		for _, request := range requests {
			if !slices.Contains(accounts, request.Account.Login) {
				accounts = append(accounts, request.Account.Login)
			}
		}
		requestsCut := status.InstallationRequestsTruncated
		aboutOthers = append(aboutOthers, fmt.Sprintf("Waiting for owners of %s accounts to approve installing the App: %s.",
			githubAtLeast(len(accounts), requestsCut), githubSample(accounts, requestsCut)))
	}

	if len(status.Installations) == 0 {
		report.warnings = append(report.warnings, aboutOthers...)
		report.warnings = append(report.warnings, fmt.Sprintf("GitHub App %s is not installed yet. Install it on your repositories at %s", app.Slug, githubInstallURL(app.Slug)))
		return report
	}

	other := ""
	if own != nil {
		report.warnings = append(report.warnings, githubInstallationProblems(channel, status, own)...)
		other = "other "
	}

	var suspended, active []*GitHubInstallation
	for _, installation := range others {
		if installation.SuspendedAt != nil {
			suspended = append(suspended, installation)
		} else {
			active = append(active, installation)
		}
	}
	if len(suspended) <= githubListedAccounts {
		for _, installation := range suspended {
			aboutOthers = append(aboutOthers, githubSuspendedMessage(installation))
		}
	} else {
		aboutOthers = append(aboutOthers, fmt.Sprintf("The installations on %s %saccounts are suspended, so they receive no events: %s. Their owners unsuspend them in each installation's settings on GitHub.",
			githubAtLeast(len(suspended), cut), other, githubSample(githubLogins(suspended), cut)))
	}

	// The agent's token reaches only its own installation's repositories, so
	// others are checked only when that one is unknown.
	if own == nil {
		var lacking []*GitHubInstallation
		for _, installation := range active {
			if len(githubMissingRepositories(channel, installation)) > 0 {
				lacking = append(lacking, installation)
			}
		}
		if len(lacking) <= githubListedAccounts {
			for _, installation := range lacking {
				if message, ok := githubRepositoriesMessage(channel, installation); ok {
					aboutOthers = append(aboutOthers, message)
				}
			}
		} else {
			aboutOthers = append(aboutOthers, fmt.Sprintf("The installations on %s accounts do not include every repository this channel is limited to (%s): %s. Add them in each installation's settings on GitHub.",
				githubAtLeast(len(lacking), cut), strings.Join(channel.repositories, ", "), githubSample(githubLogins(lacking), cut)))
		}
	}

	var behind []*GitHubInstallation
	for _, installation := range active {
		if len(githubUnaccepted(status, installation)) > 0 {
			behind = append(behind, installation)
		}
	}
	if len(behind) <= githubListedAccounts {
		for _, installation := range behind {
			if message, ok := githubPermissionsMessage(status, installation); ok {
				aboutOthers = append(aboutOthers, message)
			}
		}
	} else {
		var pending []string
		for _, installation := range behind {
			pending = append(pending, githubUnaccepted(status, installation)...)
		}
		slices.Sort(pending)
		aboutOthers = append(aboutOthers, fmt.Sprintf("Owners of %s %saccounts have not accepted the App's updated permissions (%s) yet: %s. Each owner accepts them in the installation's settings on GitHub.",
			githubAtLeast(len(behind), cut), other, strings.Join(slices.Compact(pending), ", "), githubSample(githubLogins(behind), cut)))
	}

	if othersNoted {
		report.notes = append(report.notes, aboutOthers...)
	} else {
		report.warnings = append(report.warnings, aboutOthers...)
	}

	prefix := fmt.Sprintf("GitHub channel ready · App %s (%s)", app.Slug, app.Owner.Login)
	// othersNoted is also whether the agent's own installation works.
	switch {
	case !othersNoted && len(active) == 0:
	case othersNoted && len(active) == 0:
		report.ready = fmt.Sprintf("%s · installed on %s", prefix, githubInstallationScope(own))
	case othersNoted:
		report.ready = fmt.Sprintf("%s · this agent uses %s · also installed on %s", prefix, githubInstallationScope(own), githubInstallationsScope(active, "other ", cut))
	default:
		report.ready = fmt.Sprintf("%s · installed on %s", prefix, githubInstallationsScope(active, "", cut))
	}
	return report
}

// githubInstallationProblems is what is wrong with one installation, in full:
// the agent's own.
func githubInstallationProblems(channel *githubChannel, status *GitHubChannelStatus, installation *GitHubInstallation) []string {
	if installation.SuspendedAt != nil {
		return []string{githubSuspendedMessage(installation)}
	}
	var problems []string
	if message, ok := githubRepositoriesMessage(channel, installation); ok {
		problems = append(problems, message)
	}
	if message, ok := githubPermissionsMessage(status, installation); ok {
		problems = append(problems, message)
	}
	return problems
}

func githubSuspendedMessage(installation *GitHubInstallation) string {
	return fmt.Sprintf("The installation on %s is suspended, so it receives no events. Unsuspend it at %s",
		installation.Account.Login, githubInstallationSettingsURL(installation))
}

func githubRepositoriesMessage(channel *githubChannel, installation *GitHubInstallation) (string, bool) {
	repositories := githubMissingRepositories(channel, installation)
	if len(repositories) == 0 {
		return "", false
	}
	return fmt.Sprintf("The installation on %s does not include %s, which this channel is limited to. Add them at %s",
		installation.Account.Login, strings.Join(repositories, ", "), githubInstallationSettingsURL(installation)), true
}

func githubPermissionsMessage(status *GitHubChannelStatus, installation *GitHubInstallation) (string, bool) {
	pending := githubUnaccepted(status, installation)
	if len(pending) == 0 {
		return "", false
	}
	return fmt.Sprintf("An owner of %s must accept the App's updated permissions (%s) at %s",
		installation.Account.Login, strings.Join(pending, ", "), githubInstallationSettingsURL(installation)), true
}

// githubUnaccepted is the App's permissions an installation has not accepted
// yet.
func githubUnaccepted(status *GitHubChannelStatus, installation *GitHubInstallation) []string {
	return githubMissingPermissions(parseGitHubLevels(status.App.Permissions), installation.Permissions)
}

// githubInstallationsScope is where active installations reach: each in full
// when there are few, else a count with the first accounts named. other
// qualifies the count, and truncated makes it a lower bound.
func githubInstallationsScope(installations []*GitHubInstallation, other string, truncated bool) string {
	if len(installations) <= githubListedAccounts {
		scopes := make([]string, 0, len(installations))
		for _, installation := range installations {
			scopes = append(scopes, githubInstallationScope(installation))
		}
		return strings.Join(scopes, "; ")
	}
	return fmt.Sprintf("%s %saccounts (%s)", githubAtLeast(len(installations), truncated), other, githubSample(githubLogins(installations), truncated))
}

func githubLogins(installations []*GitHubInstallation) []string {
	logins := make([]string, 0, len(installations))
	for _, installation := range installations {
		logins = append(logins, installation.Account.Login)
	}
	return logins
}

// githubSample is `a, b and c`, or `a, b, c and 42 more` past
// githubListedAccounts; from a cut-off list, `a, b, c and at least 42 more`.
func githubSample(names []string, truncated bool) string {
	if len(names) <= githubListedAccounts && !truncated {
		return joinNames(names)
	}
	listed := strings.Join(names[:min(len(names), githubListedAccounts)], ", ")
	more := max(len(names)-githubListedAccounts, 0)
	switch {
	case !truncated:
		return fmt.Sprintf("%s and %d more", listed, more)
	case more == 0:
		return listed + " and more"
	}
	return fmt.Sprintf("%s and at least %d more", listed, more)
}

// githubAtLeast is count, or `at least count` when it comes from a cut-off
// list.
func githubAtLeast(count int, truncated bool) string {
	if truncated {
		return fmt.Sprintf("at least %d", count)
	}
	return fmt.Sprint(count)
}

// githubAppChanges is one list of what the App owner must add on GitHub and
// what they can remove; false when the App matches the channel.
func githubAppChanges(channel *githubChannel, status *GitHubChannelStatus, permissionsURL string) (string, bool) {
	app := status.App
	var add, remove []githubReportRow
	for _, name := range channel.permissionNames() {
		needed := channel.permissions[name]
		level := needed.String()
		if granted, has := app.Permissions[name]; has {
			// An unknown level (`admin`) covers what the channel needs.
			if held, known := parseGitHubPermissionLevel(granted); !known || held >= needed {
				continue
			}
			level = fmt.Sprintf("%s → %s", granted, needed)
		}
		add = append(add, githubReportRow{name, level, githubWhy(channel, name)})
	}
	for _, event := range channel.events {
		if slices.Contains(app.Events, event) {
			continue
		}
		var keys []string
		for _, key := range channel.handled {
			if name, _, _ := strings.Cut(key, "."); name == event {
				keys = append(keys, key)
			}
		}
		add = append(add, githubReportRow{event, "event", "to receive " + strings.Join(keys, ", ")})
	}
	for _, name := range slices.Sorted(maps.Keys(app.Permissions)) {
		granted := app.Permissions[name]
		needed, has := channel.permissions[name]
		if !has {
			remove = append(remove, githubReportRow{name, granted, "unused"})
			continue
		}
		if held, known := parseGitHubPermissionLevel(granted); !known || held > needed {
			remove = append(remove, githubReportRow{name, fmt.Sprintf("%s → %s", granted, needed), fmt.Sprintf("the channel needs only %s", needed)})
		}
	}
	if len(add) == 0 && len(remove) == 0 {
		return "", false
	}

	nameWidth, levelWidth := githubRowWidths(add, remove)
	lines := []string{
		fmt.Sprintf("GitHub App %s's permissions do not match this channel.", app.Slug),
		"",
		"GitHub has no API to change an App's permissions, so the App owner makes the changes below at",
		permissionsURL,
	}
	if len(add) > 0 {
		lines = append(lines, "", "Add (required):")
		lines = append(lines, githubTableLines(add, nameWidth, levelWidth)...)
	}
	if len(remove) > 0 {
		lines = append(lines, "", "Remove or lower (optional: deploy already keeps these out of the agent's token, but the App still holds them):")
		lines = append(lines, githubTableLines(remove, nameWidth, levelWidth)...)
	}
	return strings.Join(lines, "\n"), true
}

// githubTokenSummary is the agent's token as deploy leaves it: what it has,
// from its `permission:level` scopes, each with why the channel needs it, then
// what the channel needs that it does not have yet and who grants it where.
// `metadata`, which every App has, is left out.
func githubTokenSummary(channel *githubChannel, status *GitHubChannelStatus, installation *GitHubInstallation, has []string, renewed bool) string {
	held := map[string]githubPermissionLevel{}
	for _, scope := range has {
		name, value, ok := strings.Cut(scope, ":")
		if !ok {
			continue
		}
		if level, known := parseGitHubPermissionLevel(value); known {
			held[name] = level
		}
	}
	var current, waiting []githubReportRow
	for _, name := range slices.Sorted(maps.Keys(held)) {
		if name != "metadata" {
			current = append(current, githubReportRow{name, held[name].String(), githubWhy(channel, name)})
		}
	}
	for _, name := range channel.permissionNames() {
		// A permission the token lacks has no level, which is below any.
		if needed := channel.permissions[name]; name != "metadata" && held[name] < needed {
			waiting = append(waiting, githubReportRow{name, needed.String(), githubWhy(channel, name)})
		}
	}

	nameWidth, levelWidth := githubRowWidths(current, waiting)
	verb := "has"
	if renewed {
		verb = "now has"
	}
	var lines []string
	if len(current) == 0 {
		lines = []string{fmt.Sprintf("The agent's GitHub token %s no permissions beyond reading repository metadata.", verb)}
	} else {
		lines = []string{fmt.Sprintf("The agent's GitHub token %s:", verb)}
		lines = append(lines, githubTableLines(current, nameWidth, levelWidth)...)
	}
	if len(waiting) == 0 {
		return strings.Join(lines, "\n")
	}
	lines = append(lines, "", "Waiting for GitHub:")
	lines = append(lines, githubTableLines(waiting, nameWidth, levelWidth)...)

	// The App must have a permission before an installation can grant it.
	app := status.App
	var appLacks []string
	for _, row := range waiting {
		granted, has := app.Permissions[row.name]
		// An unknown level (`admin`) covers what the channel needs.
		if held, known := parseGitHubPermissionLevel(granted); has && (!known || held >= channel.permissions[row.name]) {
			continue
		}
		appLacks = append(appLacks, fmt.Sprintf("%s (%s)", row.name, row.level))
	}
	var steps []string
	if len(appLacks) > 0 {
		var unsubscribed []string
		for _, event := range channel.events {
			if !slices.Contains(app.Events, event) {
				unsubscribed = append(unsubscribed, event)
			}
		}
		subscribe := ""
		switch len(unsubscribed) {
		case 0:
		case 1:
			subscribe = fmt.Sprintf(" and subscribes to the %s event", unsubscribed[0])
		default:
			subscribe = fmt.Sprintf(" and subscribes to the %s events", joinNames(unsubscribed))
		}
		steps = append(steps, fmt.Sprintf("The App owner grants %s%s at %s", joinNames(appLacks), subscribe,
			githubAppPermissionsURL(app.Owner.Login, app.Owner.IsOrganization(), app.Slug)))
	}
	// An installation past Agent Auth's report comes without its account's
	// type, so its settings URL is unknown: name the installation instead.
	if installation.Account.Kind == "" && installation.SettingsURL == nil {
		steps = append(steps, fmt.Sprintf("An owner of %s accepts them in that installation's settings on GitHub", installation.Account.Login))
	} else {
		steps = append(steps, fmt.Sprintf("An owner of %s accepts them at %s", installation.Account.Login, githubInstallationSettingsURL(installation)))
	}
	steps = append(steps, "Run `mda deploy` again.")
	lines = append(lines, "")
	for index, step := range steps {
		lines = append(lines, fmt.Sprintf("%d. %s", index+1, step))
	}
	return strings.Join(lines, "\n")
}

// isKnownGitHubPermission reports whether GitHub lists name as an App
// permission.
func isKnownGitHubPermission(name string) bool {
	return slices.Contains(githubKnownPermissions, name)
}

// githubKnownPermissions are GitHub App permission names, from the
// `app-permissions` schema of GitHub's REST API. GitHub adds permissions over
// time, so a name missing here is only a warning.
var githubKnownPermissions = []string{
	"actions",
	"administration",
	"attestations",
	"checks",
	"codespaces",
	"contents",
	"dependabot_secrets",
	"deployments",
	"discussions",
	"email_addresses",
	"environments",
	"followers",
	"git_ssh_keys",
	"gpg_keys",
	"interaction_limits",
	"issues",
	"members",
	"merge_queues",
	"metadata",
	"organization_administration",
	"organization_announcement_banners",
	"organization_copilot_seat_management",
	"organization_custom_org_roles",
	"organization_custom_properties",
	"organization_custom_roles",
	"organization_events",
	"organization_hooks",
	"organization_packages",
	"organization_personal_access_token_requests",
	"organization_personal_access_tokens",
	"organization_plan",
	"organization_projects",
	"organization_secrets",
	"organization_self_hosted_runners",
	"organization_user_blocking",
	"packages",
	"pages",
	"profile",
	"pull_requests",
	"repository_custom_properties",
	"repository_hooks",
	"repository_projects",
	"secret_scanning_alerts",
	"secrets",
	"security_events",
	"single_file",
	"starring",
	"statuses",
	"team_discussions",
	"vulnerability_alerts",
	"workflows",
}

// similarGitHubPermissions is the known permissions a mistyped or shortened
// name likely means: those that end in `_{name}` (`projects` is
// `repository_projects`), or are at most two edits away (`pull_request`).
func similarGitHubPermissions(name string) []string {
	var similar []string
	for _, known := range githubKnownPermissions {
		if strings.HasSuffix(known, "_"+name) || editDistance(known, name) <= 2 {
			similar = append(similar, known)
		}
	}
	return similar
}

// editDistance is the Levenshtein distance between two ASCII names.
func editDistance(a, b string) int {
	previous := make([]int, len(b)+1)
	for index := range previous {
		previous[index] = index
	}
	for i := 0; i < len(a); i++ {
		current := []int{i + 1}
		for j := 0; j < len(b); j++ {
			substitute := previous[j]
			if a[i] != b[j] {
				substitute++
			}
			current = append(current, min(substitute, previous[j+1]+1, current[j]+1))
		}
		previous = current
	}
	return previous[len(b)]
}

// joinedList is `a`, `a or b`, `a, b or c`, with last before the final item.
func joinedList(items []string, last string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	final := len(items) - 1
	return fmt.Sprintf("%s %s %s", strings.Join(items[:final], ", "), last, items[final])
}

// githubWhy is why the channel needs a permission: the handled events that
// need its level, or `app.permissions`.
func githubWhy(channel *githubChannel, name string) string {
	for _, permission := range channel.eventPermissions {
		if permission.name != name {
			continue
		}
		if permission.level == githubPermissionWrite {
			return "to reply to " + strings.Join(permission.events, ", ")
		}
		return "to receive " + strings.Join(permission.events, ", ")
	}
	return "from app.permissions"
}

// githubReportRow is a permission line in the deploy output: name, level, and
// why.
type githubReportRow struct{ name, level, reason string }

// githubRowWidths is the column widths that align every row, in characters.
func githubRowWidths(tables ...[]githubReportRow) (name, level int) {
	for _, rows := range tables {
		for _, row := range rows {
			name = max(name, utf8.RuneCountInString(row.name))
			level = max(level, utf8.RuneCountInString(row.level))
		}
	}
	return name, level
}

// githubTableLines is rows as indented, aligned columns.
func githubTableLines(rows []githubReportRow, nameWidth, levelWidth int) []string {
	lines := make([]string, 0, len(rows))
	for _, row := range rows {
		line := fmt.Sprintf("  %-*s  %-*s  %s", nameWidth, row.name, levelWidth, row.level, row.reason)
		lines = append(lines, strings.TrimRightFunc(line, unicode.IsSpace))
	}
	return lines
}

// githubMissingRepositories is the channel's repositories an installation does
// not cover; empty when it covers all of them. An installation on another
// account covers none. When the listing was truncated or not asked for, an
// unlisted repository counts as covered; GitHub refuses a token for it if it
// is not.
func githubMissingRepositories(channel *githubChannel, installation *GitHubInstallation) []string {
	var missing []string
	for _, repository := range channel.repositories {
		owner, _, hasOwner := strings.Cut(repository, "/")
		onAccount := hasOwner && strings.EqualFold(owner, installation.Account.Login)
		listed := slices.ContainsFunc(installation.Repositories, func(listed string) bool {
			return strings.EqualFold(listed, repository)
		})
		if !onAccount || (installation.RepositorySelection != "all" && installation.Repositories != nil && !installation.RepositoriesTruncated && !listed) {
			missing = append(missing, repository)
		}
	}
	return missing
}

// githubGrants reports whether granted covers every required permission at its
// level.
func githubGrants(required map[string]githubPermissionLevel, granted map[string]string) bool {
	return len(githubMissingPermissions(required, granted)) == 0
}

// githubGrantedScopes is the required permissions the granted set covers, as
// `permission:level` scopes, sorted.
func githubGrantedScopes(required map[string]githubPermissionLevel, granted map[string]string) []string {
	scopes := []string{}
	for _, name := range slices.Sorted(maps.Keys(required)) {
		// A missing or unknown level is no level, which covers nothing.
		if held, _ := parseGitHubPermissionLevel(granted[name]); held >= required[name] {
			scopes = append(scopes, name+":"+required[name].String())
		}
	}
	return scopes
}

// githubNarrows reports whether going from the `permission:level` scopes from
// to to drops a permission or lowers its level. An empty from means no limit:
// the token then has every permission of the App's installation. An empty to
// still counts as narrowing, so a change never widens a token to no limit.
func githubNarrows(from, to []string) bool {
	if len(from) == 0 {
		return len(to) > 0
	}
	// A scope without a level it knows has no level, which is below any.
	level := func(scope string) (string, githubPermissionLevel) {
		name, value, _ := strings.Cut(scope, ":")
		parsed, _ := parseGitHubPermissionLevel(value)
		return name, parsed
	}
	target := map[string]githubPermissionLevel{}
	for _, scope := range to {
		name, parsed := level(scope)
		target[name] = parsed
	}
	for _, scope := range from {
		name, held := level(scope)
		if kept, has := target[name]; !has || kept < held {
			return true
		}
	}
	return false
}

// githubMissingPermissions is the required permissions the granted set lacks
// or grants at a lower level, as `permission: level`, sorted.
func githubMissingPermissions(required map[string]githubPermissionLevel, granted map[string]string) []string {
	var missing []string
	for _, name := range slices.Sorted(maps.Keys(required)) {
		if held, _ := parseGitHubPermissionLevel(granted[name]); held < required[name] {
			missing = append(missing, name+": "+required[name].String())
		}
	}
	return missing
}

// parseGitHubLevels is the App's own permissions as levels; unknown values
// (`admin`) are skipped.
func parseGitHubLevels(permissions map[string]string) map[string]githubPermissionLevel {
	levels := map[string]githubPermissionLevel{}
	for name, value := range permissions {
		if level, known := parseGitHubPermissionLevel(value); known {
			levels[name] = level
		}
	}
	return levels
}

func githubInstallationScope(installation *GitHubInstallation) string {
	if installation.RepositorySelection == "all" {
		return "all repositories of " + installation.Account.Login
	}
	repositories := installation.Repositories
	if repositories == nil {
		// The report was not asked for the list.
		return "selected repositories of " + installation.Account.Login
	}
	if len(repositories) == 0 {
		return "no repositories of " + installation.Account.Login
	}
	listed := strings.Join(repositories[:min(len(repositories), githubListedRepositories)], ", ")
	if len(repositories) > githubListedRepositories || installation.RepositoriesTruncated {
		return listed + " and more"
	}
	return listed
}

func githubInstallationSettingsURL(installation *GitHubInstallation) string {
	switch {
	case installation.SettingsURL != nil:
		return *installation.SettingsURL
	case installation.Account.IsOrganization():
		return fmt.Sprintf("https://github.com/organizations/%s/settings/installations/%d", installation.Account.Login, installation.ID)
	}
	return fmt.Sprintf("https://github.com/settings/installations/%d", installation.ID)
}
