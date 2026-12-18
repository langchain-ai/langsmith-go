package mda

// Port of crates/mda/src/deploy/github_app/manifest.rs and app_manifest.rs:
// read the GitHub channel manifest the runtime emits into
// `channel-manifests.json`, and the github.com pages the setup flow links to.
//
// `channels.github(...)` works out what its App needs, from the events it
// handles and its `app` options, and puts it in `providerConfig`: the handled
// events, the webhook events, the permissions, the repositories and the
// accounts. The CLI uses it as given. A new App is named after the agent, and
// the first deploy asks where to create it.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// githubAppNameMaxChars is GitHub's limit on App names.
const githubAppNameMaxChars = 34

// githubPermissionLevel is the level of an App permission. The levels order:
// write covers read, and the zero value, no level, is below both.
type githubPermissionLevel int

const (
	githubPermissionRead githubPermissionLevel = iota + 1
	githubPermissionWrite
)

// parseGitHubPermissionLevel is the level value names; false, with no level,
// for any other value (GitHub also has `admin`).
func parseGitHubPermissionLevel(value string) (githubPermissionLevel, bool) {
	switch value {
	case "read":
		return githubPermissionRead, true
	case "write":
		return githubPermissionWrite, true
	}
	return 0, false
}

func (l githubPermissionLevel) String() string {
	if l == githubPermissionWrite {
		return "write"
	}
	return "read"
}

func (l *githubPermissionLevel) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	level, ok := parseGitHubPermissionLevel(value)
	if !ok {
		return fmt.Errorf("unknown variant `%s`, expected `read` or `write`", value)
	}
	*l = level
	return nil
}

// githubTransport is how GitHub's webhooks reach the agent, which picks the
// setup deploy runs.
type githubTransport int

const (
	// githubTransportWebhook: the App's webhook calls the deployment, which
	// keeps its token on a connection. Deprecated.
	githubTransportWebhook githubTransport = iota
	// githubTransportChannelService: the App's webhook calls the Channel
	// Service's ingress, and its installations hold their tokens in Agent
	// Auth.
	githubTransportChannelService
)

func (t *githubTransport) UnmarshalJSON(data []byte) error {
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	switch value {
	case "webhook":
		*t = githubTransportWebhook
	case "channel_service":
		*t = githubTransportChannelService
	default:
		return fmt.Errorf("unknown variant `%s`, expected `webhook` or `channel_service`", value)
	}
	return nil
}

// githubChannel is a validated GitHub channel, ready for App setup.
type githubChannel struct {
	// name is the channel name (file stem), also the manifest key.
	name string
	// eventsPath is the events route on the Agent Server, e.g.
	// `/channels/github/events`.
	eventsPath string
	// handled are the handled event keys, e.g. `issues.opened`. Empty for a
	// receipt-only channel.
	handled []string
	// events are the App webhook events, sorted and deduplicated.
	events []string
	// permissions are the App permissions, always including `metadata: read`.
	// Read them in order with permissionNames.
	permissions map[string]githubPermissionLevel
	// appName is the name of a new App: the agent's, cut to GitHub's limit.
	appName string
	// repositories are the ones the channel is limited to, as `owner/name`,
	// sorted. All share one owner. Empty means every repository of the
	// installation.
	repositories []string
	// eventPermissions are the permissions whose level the handled events set,
	// by name; `metadata`, which every App has, is left out.
	eventPermissions []githubEventPermission
	transport        githubTransport
	// accounts are the organization or user logins the App is recorded in,
	// sorted and deduplicated. Empty means every account GitHub reports it
	// installed in.
	accounts []string
}

// permissionNames is the names of the channel's permissions, sorted.
func (c *githubChannel) permissionNames() []string {
	return slices.Sorted(maps.Keys(c.permissions))
}

// appManifest is the manifest a new App is created from; an empty webhookURL
// is set on the App later.
func (c *githubChannel) appManifest(url, webhookURL string) GitHubAppManifest {
	permissions := make(map[string]string, len(c.permissions))
	for name, level := range c.permissions {
		permissions[name] = level.String()
	}
	return GitHubAppManifest{
		Name:        c.appName,
		URL:         url,
		WebhookURL:  webhookURL,
		Permissions: permissions,
		Events:      slices.Clone(c.events),
	}
}

// permissionScopes is the channel's permissions as `permission:level` scopes,
// sorted.
func (c *githubChannel) permissionScopes() []string {
	scopes := make([]string, 0, len(c.permissions))
	for _, name := range c.permissionNames() {
		scopes = append(scopes, name+":"+c.permissions[name].String())
	}
	return scopes
}

// githubEventPermission is a token permission at the level handled events
// need: read to receive them, write to also reply where they happened.
type githubEventPermission struct {
	name  string
	level githubPermissionLevel
	// events are the handled event keys that need this level, sorted.
	events []string
}

// githubProviderConfig is the channel manifest's `providerConfig`.
type githubProviderConfig struct {
	events        []string
	webhookEvents []string
	permissions   []githubAppPermission
	repositories  []string
	// transport is `channel_service` when the channel receives GitHub's
	// webhooks through the Channel Service; absent for the webhook transport.
	transport githubTransport
	accounts  []string
}

func (c *githubProviderConfig) UnmarshalJSON(data []byte) error {
	return decodeGitHubFields(data, "a GitHub provider config", []githubField{
		{"events", true, &c.events},
		{"webhookEvents", true, &c.webhookEvents},
		{"permissions", true, &c.permissions},
		{"repositories", false, &c.repositories},
		{"transport", false, &c.transport},
		{"accounts", false, &c.accounts},
	})
}

// githubAppPermission is a permission the App asks for, with the handled
// events that need it; no events when the level comes from `app.permissions`
// or is `metadata`.
type githubAppPermission struct {
	name   string
	level  githubPermissionLevel
	events []string
}

func (p *githubAppPermission) UnmarshalJSON(data []byte) error {
	return decodeGitHubFields(data, "an App permission", []githubField{
		{"name", true, &p.name},
		{"level", true, &p.level},
		{"events", true, &p.events},
	})
}

// githubField is one field of a manifest object: its name, whether it must be
// there, and where it is decoded to.
type githubField struct {
	name     string
	required bool
	target   any
}

// decodeGitHubFields decodes an object that has exactly these fields: any
// other field is an error, and so is a required one that is missing or null.
func decodeGitHubFields(data []byte, what string, fields []githubField) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		return fmt.Errorf("invalid type: expected %s", what)
	}
	for _, name := range slices.Sorted(maps.Keys(raw)) {
		if !slices.ContainsFunc(fields, func(field githubField) bool { return field.name == name }) {
			return fmt.Errorf("unknown field `%s`", name)
		}
	}
	for _, field := range fields {
		encoded, present := raw[field.name]
		if !present {
			if field.required {
				return errMissingField(field.name)
			}
			continue
		}
		if bytes.Equal(bytes.TrimSpace(encoded), []byte("null")) {
			return fmt.Errorf("%s: invalid type: null", field.name)
		}
		if err := json.Unmarshal(encoded, field.target); err != nil {
			return fmt.Errorf("%s: %w", field.name, err)
		}
	}
	return nil
}

// prepareGitHubChannel finds the GitHub channel, if the project declares one;
// nil when it declares none.
func prepareGitHubChannel(requirements ChannelRequirements, assistantID string) (*githubChannel, error) {
	manifest, err := appChannelManifest[githubProviderConfig](requirements, githubAppProvider, "GitHub")
	if err != nil || manifest == nil {
		return nil, err
	}
	if manifest.autoReply {
		return nil, errors.New("GitHub channels do not reply automatically; give the agent a GitHub MCP server to act on GitHub.")
	}
	config := manifest.providerConfig
	channel := &githubChannel{
		name:         manifest.name,
		eventsPath:   manifest.eventsPath,
		handled:      config.events,
		events:       config.webhookEvents,
		permissions:  make(map[string]githubPermissionLevel, len(config.permissions)),
		appName:      defaultGitHubAppName(assistantID),
		repositories: config.repositories,
		transport:    config.transport,
		accounts:     config.accounts,
	}
	for _, permission := range config.permissions {
		channel.permissions[permission.name] = permission.level
		if len(permission.events) > 0 {
			channel.eventPermissions = append(channel.eventPermissions, githubEventPermission(permission))
		}
	}
	return channel, nil
}

func defaultGitHubAppName(assistantID string) string {
	name := []rune(assistantID)
	if len(name) > githubAppNameMaxChars {
		name = name[:githubAppNameMaxChars]
	}
	return strings.TrimRight(string(name), "-_ ")
}

// githubAppOwner is where a new App is registered: an organization, or the
// account of whoever is signed in to GitHub in the browser.
type githubAppOwner struct {
	// organization is the organization's login; empty for the personal
	// account.
	organization string
}

// githubAppOwnerPersonal is whoever is signed in to GitHub in the browser.
var githubAppOwnerPersonal = githubAppOwner{}

func githubAppOwnerOrganization(login string) githubAppOwner {
	return githubAppOwner{organization: login}
}

func (o githubAppOwner) isPersonal() bool { return o.organization == "" }

// githubInstallURL is the page where an App's installer picks repositories.
func githubInstallURL(slug string) string {
	return fmt.Sprintf("https://github.com/apps/%s/installations/new", slug)
}

// githubAppPermissionsURL is the App's "Permissions & events" settings page.
func githubAppPermissionsURL(owner string, ownerIsOrg bool, slug string) string {
	if ownerIsOrg {
		return fmt.Sprintf("https://github.com/organizations/%s/settings/apps/%s/permissions", owner, slug)
	}
	return fmt.Sprintf("https://github.com/settings/apps/%s/permissions", slug)
}
