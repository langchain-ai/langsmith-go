package mda

// Port of crates/mda/src/fleet_export/mappers/sandbox.rs: a Fleet sandbox
// becomes `sandbox/`, and its access profiles become the sandbox proxy's
// network list, headers and environment.
//
// A Fleet agent with a sandbox stores its settings on the agent
// (`backend.sandbox_config`) and points at access profiles by id
// (`policy_ids`). The fetch downloads those profiles into the snapshot. Each
// profile can hold:
//
//	| Fleet profile field | Becomes in `sandbox/`                                   |
//	|---------------------|---------------------------------------------------------|
//	| `network`           | `proxy_config.access_control` allow/deny list           |
//	| `env_vars`          | values in `.env`, read by name into `run_config`        |
//	| `proxy_rules`       | `proxy_config.rules`, AWS and GCP, as written           |
//	| `rules`             | `proxy_config.rules`, one header rule each              |
//
// Nothing here blocks the export. A piece MDA can't express is left out of
// `sandbox/` with a note under "Sandbox" in FLEET_EXPORT.md that says what to
// do instead, and every connection a rule reads is listed under "Connections
// to create" with the steps that create it.

import (
	"fmt"
	"slices"
	"strings"
)

// fleetGitHubProvider is Fleet's GitHub provider, which signs requests in
// with Fleet's GitHub App, not an OAuth connection.
const fleetGitHubProvider = "github-oauth-provider"

// fleetCredentialPlaceholders are what Fleet replaces with a rule's
// credential: `{access_token}` for a connection, `{value}` for a secret,
// either for an Agent Auth connection.
var fleetCredentialPlaceholders = []string{"{access_token}", "{value}"}

// fleetEveryHost is the deny-list entry the sandbox proxy matches against
// every host. Fleet stores `block_all` the same way.
const fleetEveryHost = "*"

// mapFleetSandbox picks what to write from the agent's `backend.type`:
//
//	| `backend.type`         | `sandbox/`                                     |
//	|------------------------|------------------------------------------------|
//	| missing, `""`, `state` | none: the agent has no computer                |
//	| `sandbox`              | mapped from `sandbox_config` and its profiles  |
//	| `computer_environment` | `mda init`'s default, listed as not exported   |
//
// Computer environments (a sandbox setup saved for the whole workspace)
// aren't mapped: almost no agent uses them.
func mapFleetSandbox(agent *fleetAgent, out *fleetExport) {
	if agent.Backend == nil {
		out.blueprint.Sandbox = false
		return
	}
	switch kind := agent.Backend.Kind; kind {
	case "", "state":
		out.blueprint.Sandbox = false
	case "sandbox":
		var config fleetSandboxConfig
		if agent.Backend.SandboxConfig != nil {
			config = *agent.Backend.SandboxConfig
		}
		fleetSandboxOptions(agent, &config, out)
	case "computer_environment":
		out.report.skip("sandbox", "workspace computer environment",
			"this agent uses a workspace computer environment, which export doesn't support yet. The project has `mda init`'s standard sandbox instead.")
	default:
		out.report.skip("sandbox", kind+" backend",
			fmt.Sprintf("this agent uses a `%s` sandbox, which export doesn't support yet. The project has `mda init`'s standard sandbox instead.", kind))
	}
}

// fleetSandboxOptions fills `blueprint.SandboxOptions` from a `sandbox`
// backend, in four steps:
//
//  1. Copy the sandbox's own settings (snapshot and TTLs), and note when
//     Fleet shared one sandbox across threads.
//  2. For each profile in `policy_ids`, in order, merge its env vars and
//     network list, copy its AWS and GCP rules, and turn each of its rules
//     into a header rule (see fleetHeaderRule), reporting the connections
//     those read.
//  3. Note which env vars went into `.env`.
//  4. Leave SandboxOptions unset when nothing differs from the starter, so
//     `sandbox/` is the file `mda init` writes.
func fleetSandboxOptions(agent *fleetAgent, config *fleetSandboxConfig, out *fleetExport) {
	file := fleetSandboxFile(out.blueprint.Language)
	// MDA has no scope option: every thread gets its own sandbox.
	if config.Scope == "agent" {
		out.report.sandbox("In Fleet, every conversation with this agent shared one sandbox. In MDA each conversation gets its own sandbox, so files won't be shared across threads natively.")
	}
	options := SandboxOptions{
		IdleTTLSeconds:         config.IdleTTLSeconds,
		DeleteAfterStopSeconds: config.DeleteAfterStopSeconds,
	}
	if config.SnapshotID != nil && *config.SnapshotID != "" {
		options.SnapshotID = config.SnapshotID
	}
	// A shared Fleet agent runs with one account for every caller, so its
	// connections are agent-owned; otherwise each caller signs in
	// (user-owned). Same rule as the tools mapper.
	shared := agent.Permissions != nil && agent.Permissions.Identity == fleetIdentityShared
	// Rule names are kept distinct so each rule in `sandbox/` can be told
	// apart, and each connection is reported once even when several rules
	// read it.
	ruleNames := map[string]bool{}
	reported := map[string]bool{}
	for _, id := range config.PolicyIDs {
		index := slices.IndexFunc(agent.AccessProfiles, func(profile fleetAccessProfile) bool { return profile.ID == id })
		if index < 0 {
			// Deleted since (Fleet allows that while agents still list it),
			// or not readable by the caller.
			out.report.sandbox(fmt.Sprintf("Couldn't read Fleet access profile `%s` (it may have been deleted), so its settings couldn't be carried over to `%s`. If you still need them, check the profile in Fleet and add them to `%s`.", id, file, file))
			continue
		}
		profile := &agent.AccessProfiles[index]
		// Fleet's runtime fails when two profiles set one env var to
		// different values, so a working agent has no conflict for this merge
		// to hide.
		//
		// A name becomes a `.env` key and an identifier in `sandbox/`, and
		// it comes from Fleet as free text: one with a line break would add
		// a line of its own choosing (a LANGSMITH_ENDPOINT, say) to `.env`.
		// Anything but a plain variable name is left out and reported.
		for _, name := range sortedKeys(profile.EnvVars) {
			if !isShellIdentifier(name) {
				out.report.sandbox(fmt.Sprintf("Left out the sandbox environment variable %q from Fleet access profile `%s`: its name isn't a valid environment variable name (letters, digits and `_`, not starting with a digit). If the sandbox needs it, add it to `.env` and `%s` under a valid name.", name, id, file))
				continue
			}
			if options.EnvVars == nil {
				options.EnvVars = map[string]string{}
			}
			options.EnvVars[name] = profile.EnvVars[name]
		}
		fleetMergeNetwork(profile, &options)
		options.ProviderRules = append(options.ProviderRules, profile.ProxyRules...)
		for ruleIndex := range profile.Rules {
			rule, need, ok := fleetHeaderRule(agent, &profile.Rules[ruleIndex], shared, ruleNames, out)
			if !ok {
				continue
			}
			if need != nil {
				fleetReportSandboxConnection(agent, &rule, *need, reported, out)
			}
			options.Rules = append(options.Rules, rule)
		}
	}
	if len(options.EnvVars) > 0 {
		keys := sortedKeys(options.EnvVars)
		for index, name := range keys {
			keys[index] = "`" + sandboxEnvKey(name) + "`"
		}
		out.report.sandbox(fmt.Sprintf("Copied Fleet's sandbox environment variables into `.env` as %s. `mda deploy` sends them to the deployment as secrets, and `%s` passes each to the sandbox under its Fleet name.", strings.Join(keys, ", "), file))
	}
	unchanged := options.SnapshotID == nil && options.IdleTTLSeconds == nil && options.DeleteAfterStopSeconds == nil &&
		len(options.EnvVars) == 0 && options.AccessControl == nil && len(options.Rules) == 0 && len(options.ProviderRules) == 0
	if !unchanged {
		out.blueprint.SandboxOptions = &options
	}
}

// fleetMergeNetwork merges a profile's network rule into options. The sandbox
// proxy takes one allow list or one deny list, not both:
//
//	| Profile's `network` | Already merged  | Result                          |
//	|---------------------|-----------------|---------------------------------|
//	| `allow`             | none or allow   | hosts added to the allow list   |
//	| `deny`              | none or deny    | hosts added to the deny list    |
//	| `block_all`         | none or deny    | `*` added to the deny list      |
//	| allow vs. deny      | the other kind  | every host blocked              |
func fleetMergeNetwork(profile *fleetAccessProfile, options *SandboxOptions) {
	network := profile.Network
	if network == nil {
		return
	}
	var incoming AccessControl
	switch network.Kind {
	case "allow":
		incoming = AccessControl{Kind: AccessControlAllowList, Hosts: slices.Clone(network.Hosts)}
	case "deny":
		incoming = AccessControl{Kind: AccessControlDenyList, Hosts: slices.Clone(network.Hosts)}
	case "block_all":
		incoming = AccessControl{Kind: AccessControlDenyList, Hosts: []string{fleetEveryHost}}
	default:
		// Fleet's API accepts only the three types above.
		return
	}
	switch current := options.AccessControl; {
	case current == nil:
		options.AccessControl = &incoming
	case current.Kind == incoming.Kind:
		current.Hosts = append(current.Hosts, incoming.Hosts...)
	default:
		// Fleet's runtime and the sandbox proxy both reject an allow list
		// mixed with a deny list, so no working agent gets here. Blocking
		// every host is the safe reading of a config that can't run.
		options.AccessControl = &AccessControl{Kind: AccessControlDenyList, Hosts: []string{fleetEveryHost}}
	}
}

// fleetNeedKind is what a rule's connection needs before it works, for
// "Connections to create".
type fleetNeedKind int

const (
	// fleetNeedExisting is an Agent Auth connection the workspace already
	// has.
	fleetNeedExisting fleetNeedKind = iota
	// fleetNeedOAuth is an OAuth connection named after a Fleet provider.
	fleetNeedOAuth
	// fleetNeedSecret is a secret connection holding a workspace secret's
	// value.
	fleetNeedSecret
)

type fleetNeed struct {
	kind fleetNeedKind
	// connection is for fleetNeedExisting.
	connection *fleetWorkspaceConnection
	// source is for fleetNeedOAuth.
	source *fleetRuleSource
	// key is for fleetNeedSecret.
	key string
}

// fleetHeaderRule is one Fleet rule as a proxy rule, plus what its connection
// needs. It reports false when the whole rule is left out or no header is
// left.
//
// The rule's credential source decides where each header's value comes from:
//
//	| `source.type` | Fleet resolves it as                   | `sandbox/` reads it from                 |
//	|---------------|----------------------------------------|------------------------------------------|
//	| `secret`      | a workspace secret                     | the same secret (see fleetSecretValue)   |
//	| `agent_auth`  | an Agent Auth connection, by id        | that connection's slug                   |
//	| `agent_auth`, shared agent, OAuth | the same connection | a new `<slug>-agent` connection   |
//	| `connection`  | the caller's OAuth token from provider | a connection named after the provider    |
//	| `connection` with Fleet's GitHub provider | Fleet's GitHub App | nothing: left out, with a note   |
//
// Each header is then written in a format MDA supports (see
// fleetConnectionFormat) or left out with a note. A rule whose connection is
// agent-owned is written commented out until that connection exists.
func fleetHeaderRule(agent *fleetAgent, rule *fleetAccessRule, shared bool, names map[string]bool, out *fleetExport) (ProxyRule, *fleetNeed, bool) {
	file := fleetSandboxFile(out.blueprint.Language)
	hosts := strings.Join(rule.MatchHosts, ", ")
	source := &rule.Source
	owner := ConnectionOwnerUser
	if shared {
		owner = ConnectionOwnerAgent
	}
	// The connection a header reads, when it reads one.
	var connection *Connection
	var connectionNeed *fleetNeed
	switch kind := source.Kind; {
	case kind == "secret":
	case kind == "agent_auth":
		// MDA connections are Agent Auth connections too
		// (`/v1/agent-auth/connections`), so the id leads straight to a slug.
		index := slices.IndexFunc(agent.WorkspaceConnections, func(connection fleetWorkspaceConnection) bool {
			return connection.ID == source.ConnectionID
		})
		if index < 0 {
			out.report.sandbox(fmt.Sprintf("Requests to %s won't be signed in. The connection Fleet used for them (`%s`) isn't in this workspace anymore. Create a connection and add a rule for %s to `%s`.", hosts, source.ConnectionID, hosts, file))
			return ProxyRule{}, nil, false
		}
		found := &agent.WorkspaceConnections[index]
		// `--authorize` signs a connection in for a deployment only while
		// creating it, and the workspace's slug is taken, so a shared agent's
		// OAuth rule reads a new connection.
		name := found.Slug
		if shared && found.Kind == "oauth2" {
			name = fleetRuleSlug(found.Slug + "-agent")
		}
		connection = &Connection{Slug: name, Owner: owner}
		connectionNeed = &fleetNeed{kind: fleetNeedExisting, connection: found}
	case kind == "connection" && source.ProviderID == fleetGitHubProvider:
		token := out.blueprint.Language.ident("bearer(github.installationTokenRef())", "bearer(github.installation_token_ref())")
		out.report.sandbox(fmt.Sprintf("Requests to %s won't be signed in to GitHub. Fleet used its own GitHub App for this. To set it up in MDA, run `mda channels init github` and then `mda channels setup`, which creates a GitHub App for this agent. Then add a rule for %s to `%s` that uses `%s`.", hosts, hosts, file, token))
		return ProxyRule{}, nil, false
	case kind == "connection":
		// Provider ids look like `google-oauth-provider`; the slug drops the
		// suffix. Only GitHub's id is confirmed to have this shape.
		connection = &Connection{Slug: fleetRuleSlug(strings.TrimSuffix(source.ProviderID, "-oauth-provider")), Owner: owner}
		connectionNeed = &fleetNeed{kind: fleetNeedOAuth, source: source}
	default:
		// Fleet's API accepts only `secret`, `connection` and `agent_auth`,
		// all handled above. This covers a type Fleet adds later.
		out.report.sandbox(fmt.Sprintf("Requests to %s won't be signed in. Export doesn't support Fleet's `%s` credential type yet.", hosts, kind))
		return ProxyRule{}, nil, false
	}
	var headers []ProxyHeader
	var need *fleetNeed
	for index := range rule.Inject {
		inject := &rule.Inject[index]
		var value *HeaderValue
		if connection == nil {
			switch kind, text := fleetSecretValue(inject, source.Key); kind {
			case fleetSecretTemplate:
				value = &HeaderValue{Kind: HeaderValueWorkspaceSecret, WorkspaceSecret: text}
			case fleetSecretBasic:
				// The proxy can't Basic-encode a workspace secret, but MDA can
				// encode a connection: hold the secret's value in an
				// agent-owned secret connection and wrap it in `basic()`.
				need = &fleetNeed{kind: fleetNeedSecret, key: source.Key}
				value = &HeaderValue{
					Kind:       HeaderValueConnection,
					Connection: Connection{Slug: fleetRuleSlug(source.Key), Owner: ConnectionOwnerAgent},
					Format:     ConnectionFormat{Kind: ConnectionFormatBasic, Username: text},
				}
			}
		} else if format, ok := fleetConnectionFormat(inject); ok {
			value = &HeaderValue{Kind: HeaderValueConnection, Connection: *connection, Format: format}
		}
		if value != nil {
			headers = append(headers, ProxyHeader{Name: inject.Header, Value: *value})
			continue
		}
		reason := "it doesn't include the credential, so MDA has nothing to fill in"
		if inject.Value.Kind == "http_basic" {
			reason = "MDA sends Basic auth only with a username that is set, has no colon, and isn't the credential itself, and Fleet's username doesn't fit"
		}
		out.report.sandbox(fmt.Sprintf("The `%s` header Fleet added to requests for %s wasn't carried over: %s. If %s needs it, add the header to the rule in `%s` yourself.", inject.Header, hosts, reason, hosts, file))
	}
	if len(headers) == 0 {
		return ProxyRule{}, nil, false
	}
	if connectionNeed != nil {
		need = connectionNeed
	}
	// Named after the first host, with `-2`, `-3`… when another rule took it.
	base := fleetRuleSlug("rule")
	if len(rule.MatchHosts) > 0 {
		base = fleetRuleSlug(rule.MatchHosts[0])
	}
	name := base
	for n := 2; names[name]; n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	names[name] = true
	// An agent-owned connection can't exist before the deployment does, and
	// a rule reading a missing connection fails every command, so the rule
	// waits commented out (same as agent-owned MCP servers).
	var commentedOut *string
	for _, header := range headers {
		if header.Value.Kind == HeaderValueConnection && header.Value.Connection.Owner == ConnectionOwnerAgent {
			note := fmt.Sprintf("After your first `mda deploy`, create the `%s` connection (see \"Connections to create\" in FLEET_EXPORT.md).\nThen uncomment this rule and deploy again.", header.Value.Connection.Slug)
			commentedOut = &note
			break
		}
	}
	return ProxyRule{
		Name:         name,
		MatchHosts:   slices.Clone(rule.MatchHosts),
		Headers:      headers,
		CommentedOut: commentedOut,
	}, need, true
}

// fleetSecretKind is how a workspace secret's header value is written.
type fleetSecretKind int

const (
	fleetSecretUnsupported fleetSecretKind = iota
	// fleetSecretTemplate is a template the proxy fills itself, with
	// `{SECRET_NAME}`.
	fleetSecretTemplate
	// fleetSecretBasic is Basic auth with a literal username and the secret
	// as the password.
	fleetSecretBasic
)

// fleetSecretValue is a workspace secret's header value: the template for
// fleetSecretTemplate, the username for fleetSecretBasic. Fleet's template
// names the credential `{value}`; the sandbox proxy names it `{SECRET_NAME}`,
// so `Bearer {value}` becomes `Bearer {ACME_KEY}`. `http_basic` needs base64
// encoding, which the proxy doesn't do for secrets, so it goes through a
// connection instead (see fleetHeaderRule).
func fleetSecretValue(inject *fleetInject, key string) (fleetSecretKind, string) {
	value := &inject.Value
	switch {
	case value.Kind == "template":
		return fleetSecretTemplate, strings.ReplaceAll(value.Template, "{value}", "{"+key+"}")
	case value.Kind == "http_basic" && fleetLiteralUsername(value.Username) && value.Password == "{value}":
		return fleetSecretBasic, value.Username
	}
	return fleetSecretUnsupported, ""
}

// fleetConnectionFormat is how a connection's credential fits Fleet's header
// value, or false when MDA can't write it:
//
//	| Fleet value                                    | Format     |
//	|------------------------------------------------|------------|
//	| `{access_token}` or `{value}`                  | Raw        |
//	| `Bearer {access_token}` or `Bearer {value}`    | Bearer     |
//	| any other text around the placeholder          | Template   |
//	| `http_basic`, literal username, `{…}` password | Basic      |
//	| `http_basic` with the placeholder elsewhere    | none       |
//
// Template is `credential_template` / `credentialTemplate`, which fills in
// `{token}`. Fleet's templates hold only its placeholders and literal text
// (fleet/sandboxpolicies/validation.go), so every one fits.
func fleetConnectionFormat(inject *fleetInject) (ConnectionFormat, bool) {
	value := &inject.Value
	switch {
	case value.Kind == "template":
		template := strings.TrimSpace(value.Template)
		if slices.Contains(fleetCredentialPlaceholders, template) {
			return ConnectionFormat{Kind: ConnectionFormatRaw}, true
		}
		if rest, ok := strings.CutPrefix(template, "Bearer "); ok && slices.Contains(fleetCredentialPlaceholders, rest) {
			return ConnectionFormat{Kind: ConnectionFormatBearer}, true
		}
		text := value.Template
		for _, placeholder := range fleetCredentialPlaceholders {
			text = strings.ReplaceAll(text, placeholder, "{token}")
		}
		// A header without the credential has nothing to fill in.
		if !strings.Contains(text, "{token}") {
			return ConnectionFormat{}, false
		}
		return ConnectionFormat{Kind: ConnectionFormatTemplate, Template: text}, true
	case value.Kind == "http_basic" && fleetLiteralUsername(value.Username) && slices.Contains(fleetCredentialPlaceholders, value.Password):
		return ConnectionFormat{Kind: ConnectionFormatBasic, Username: value.Username}, true
	}
	return ConnectionFormat{}, false
}

// fleetLiteralUsername reports whether `basic()` accepts username: it rejects
// an empty one or one with a colon, and a username holding a placeholder
// would need the credential in it.
func fleetLiteralUsername(username string) bool {
	return strings.TrimSpace(username) != "" && !strings.ContainsAny(username, ":{")
}

// fleetReportSandboxConnection lists the connection a rule reads under
// "Connections to create", or notes that an existing one is reused:
//
//	| Owner | Connection                      | Reported                          |
//	|-------|---------------------------------|-----------------------------------|
//	| user  | already in the workspace        | console note: reused              |
//	| user  | OAuth, not in the workspace     | register an app, create it before deploying |
//	| agent | any                             | create it after the first deploy, then uncomment the rule |
func fleetReportSandboxConnection(agent *fleetAgent, rule *ProxyRule, need fleetNeed, reported map[string]bool, out *fleetExport) {
	index := slices.IndexFunc(rule.Headers, func(header ProxyHeader) bool { return header.Value.Kind == HeaderValueConnection })
	if index < 0 {
		return
	}
	connection := rule.Headers[index].Value.Connection
	slug := connection.Slug
	if reported[slug] {
		return
	}
	reported[slug] = true
	hosts := fleetHostList(rule.MatchHosts)
	file := fleetSandboxFile(out.blueprint.Language)
	exists := slices.ContainsFunc(agent.WorkspaceConnections, func(existing fleetWorkspaceConnection) bool { return existing.Slug == slug })
	secretEnv := fleetEnvName(slug) + "_CLIENT_SECRET"
	// Signs the deployment in while creating an agent-owned connection.
	authorize := connection.Owner == ConnectionOwnerAgent
	var create string
	switch {
	case need.kind == fleetNeedExisting && need.connection.Kind == "secret":
		env := fleetEnvName(slug)
		create = fmt.Sprintf("Put the secret's value in `.env` as `%s`, then create the connection: `mda connections create %s --secret-from-env %s`", env, slug, env)
	case need.kind == fleetNeedExisting:
		// The connection list doesn't say which service a connection signs
		// in to, so its command takes the endpoints.
		create = fleetOAuthCreate(slug, nil, nil, secretEnv, authorize)
	case need.kind == fleetNeedOAuth:
		create = fleetOAuthCreate(slug, fleetOAuthService(need.source), need.source.Scopes, secretEnv, authorize)
	default:
		create = fmt.Sprintf("Put the value of the Fleet workspace secret `%s` in `.env` as `%s`, then create the connection: `mda connections create %s --secret-from-env %s`", need.key, need.key, slug, need.key)
	}
	if connection.Owner == ConnectionOwnerUser {
		if exists {
			out.report.note(fmt.Sprintf("Connections: the sandbox uses your existing `%s` connection to sign in to %s.", slug, hosts))
			return
		}
		out.report.connection(fleetConnectionToCreate{
			Slug:    slug,
			Summary: fmt.Sprintf("The sandbox signs in to %s with each user's own account. Fleet signed in through its own OAuth app; in MDA you register your own. Each user signs in the first time the agent needs it.", hosts),
			Steps:   fleetOAuthSteps(need, create),
		})
		return
	}
	// Agent-owned connections are created per deployment, so an existing slug
	// doesn't help and creating one needs the deployment.
	account := fmt.Sprintf("signs in to %s with an account the agent owns", hosts)
	if need.kind == fleetNeedSecret {
		account = fmt.Sprintf("sends the Fleet workspace secret `%s` to %s as Basic auth, through a connection the agent owns", need.key, hosts)
	}
	steps := []string{"Deploy: `mda deploy`"}
	steps = append(steps, fleetOAuthSteps(need, create)...)
	steps = append(steps, fmt.Sprintf("In `%s`, uncomment the rules that use `%s`.", file, slug), "Deploy again: `mda deploy`")
	out.report.connection(fleetConnectionToCreate{
		Slug:             slug,
		AfterFirstDeploy: true,
		Summary:          fmt.Sprintf("The sandbox %s. An agent-owned connection can only be created after the deployment exists, so the rules that use it are commented out in `%s`.", account, file),
		Steps:            steps,
	})
}

// fleetOAuthSteps are the steps that create the connection: registering an
// OAuth app first when the connection needs one, then create.
func fleetOAuthSteps(need fleetNeed, create string) []string {
	var register string
	switch {
	case need.kind == fleetNeedOAuth:
		if service := fleetOAuthService(need.source); service != nil {
			register = fmt.Sprintf("Register an OAuth app at %s.", service.ClientRegistrationURL)
		} else {
			register = fmt.Sprintf("Register an OAuth app with the service behind Fleet's `%s` provider.", need.source.ProviderID)
		}
	case need.kind == fleetNeedExisting && need.connection.Kind == "oauth2":
		register = fmt.Sprintf("Register an OAuth app with the service the workspace's `%s` connection signs in to.", need.connection.Slug)
	default:
		return []string{create}
	}
	return []string{register, create}
}

// fleetOAuthCreate is the `mda connections create` command for an OAuth
// connection: the catalog form when MDA knows the service, the
// custom-endpoint form otherwise, with the scopes Fleet requested. authorize
// signs the deployment in, for an agent-owned connection.
func fleetOAuthCreate(slug string, service *OAuthService, scopes []string, secretEnv string, authorize bool) string {
	endpoints := "--authorize-url <authorization URL> --token-url <token URL>"
	catalogHint := " If `mda connections catalog` lists the service, pass `--oauth <service>` instead of `--authorize-url` and `--token-url`."
	if service != nil {
		endpoints, catalogHint = "--oauth "+service.Service, ""
	}
	var scopeFlags strings.Builder
	for _, scope := range scopes {
		scopeFlags.WriteString(" --scope " + scope)
	}
	authorizeFlag := ""
	if authorize {
		authorizeFlag = " --authorize"
	}
	return fmt.Sprintf("Create the connection. It prints the redirect URI to add to your app: `mda connections create %s %s --client-id <client id> --secret-from-env %s%s%s`.%s",
		slug, endpoints, secretEnv, scopeFlags.String(), authorizeFlag, catalogHint)
}

// fleetHostList is `a`, `a and b`, or `a, b and c`.
func fleetHostList(hosts []string) string {
	switch len(hosts) {
	case 0:
		return ""
	case 1:
		return hosts[0]
	}
	last := len(hosts) - 1
	return strings.Join(hosts[:last], ", ") + " and " + hosts[last]
}

// fleetOAuthService is the `mda connections catalog` entry for a Fleet
// provider, matched by the provider id without its `-oauth-provider` suffix.
func fleetOAuthService(source *fleetRuleSource) *OAuthService {
	service, ok := FindOAuthService(strings.TrimSuffix(source.ProviderID, "-oauth-provider"))
	if !ok {
		return nil
	}
	return &service
}

// fleetEnvName is an environment variable name for slug: letters, digits and
// underscores.
func fleetEnvName(slug string) string {
	var name strings.Builder
	for _, c := range slug {
		switch {
		case c >= 'a' && c <= 'z':
			name.WriteRune(c - 'a' + 'A')
		case c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
			name.WriteRune(c)
		default:
			name.WriteByte('_')
		}
	}
	return name.String()
}

// fleetSandboxFile is the file `sandbox/` is written to for the project's
// language.
func fleetSandboxFile(language Language) string {
	if language == Python {
		return "sandbox/__init__.py"
	}
	return "sandbox/index.ts"
}

// fleetRuleSlug is text made valid as a rule name and as a connection slug.
func fleetRuleSlug(text string) string {
	if slug := CanonicalName(text); slug != "" {
		return slug
	}
	return "rule"
}
