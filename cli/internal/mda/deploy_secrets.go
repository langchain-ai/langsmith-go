package mda

// Port of crates/mda/src/deploy/mod.rs (secret, connection and model-key
// preflights): the checks `mda deploy` runs before any build work, so a
// deployment that could not authenticate, reach its model or read its
// connections fails locally with the fix named.
//
// Secrets are looked for in the secrets already staged for the deploy, then in
// the project env file, then among the LangSmith workspace secret names. A
// value exported only in the shell is never read: it would not reach the
// deployment.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// workspaceSecretKeysState is which of its three states a workspaceSecretKeys
// is in.
type workspaceSecretKeysState int

const (
	workspaceSecretKeysUnloaded workspaceSecretKeysState = iota
	workspaceSecretKeysLoaded
	workspaceSecretKeysLookupFailed
)

// workspaceSecretKeys is the cached result of listing LangSmith workspace
// secret keys for one deploy. The zero value is unloaded.
type workspaceSecretKeys struct {
	state workspaceSecretKeysState
	// keys is the secret names once loaded.
	keys []string
	// lookupError is why the listing failed.
	lookupError string
}

// workspaceSecretStatus is the outcome of checking whether a named secret
// exists in the LangSmith workspace.
type workspaceSecretStatus int

const (
	workspaceSecretPresent workspaceSecretStatus = iota
	workspaceSecretAbsent
	// workspaceSecretLookupFailed comes with the error that says why.
	workspaceSecretLookupFailed
)

// secretIsAvailable reports whether key is staged, set in the project env
// file, or positively confirmed as a workspace secret.
func secretIsAvailable(ctx context.Context, key string, envVars map[string]string, secrets []Secret, client *Client, workspaceKeys *workspaceSecretKeys) bool {
	if claimSecretFromLocalSources(key, envVars, secrets) {
		return true
	}
	status, _ := verifyWorkspaceSecret(ctx, key, client, workspaceKeys)
	return status == workspaceSecretPresent
}

// explainSandboxAccessError names a failed sandbox preflight. A refusal only
// means the organization lacks sandbox access once the key itself is known
// good; otherwise the key is just as likely the cause, and saying "unavailable
// for this organization" would send the developer chasing a plan they may
// already have.
func explainSandboxAccessError(err error, keyCheck KeyCheck) error {
	const withoutSandbox = "remove the project's `sandbox/` directory to deploy without a sandbox"
	if IsRefusal(err) && keyCheck != KeyAccepted {
		return fmt.Errorf("LangSmith refused the managed sandbox preflight, and the API key could not be "+
			"checked first. Confirm %s is valid for this LangSmith endpoint "+
			"(LANGSMITH_ENDPOINT); if it is, this organization lacks sandbox access, so "+
			"%s: %w", APIKeyEnv, withoutSandbox, err)
	}
	return fmt.Errorf("project declares a managed sandbox, but sandbox access is unavailable for this "+
		"organization (%s): %w", withoutSandbox, err)
}

// ensureIngressSecret verifies the ingress secret is available to the
// deployment when the project declares `identity` with HTTP ingress.
//
// A deployment without this secret accepts no authenticated traffic (auth
// fails closed with 401), so shipping one is never useful. Unlike the
// model-key check, a failed workspace lookup does not soft-pass: the secret
// must be positively confirmed.
func ensureIngressSecret(ctx context.Context, term *Terminal, project *Project, envPath string, envVars map[string]string, secrets []Secret, client *Client, dashboardURL string, workspaceKeys *workspaceSecretKeys) error {
	required, err := IdentityRequiresIngressSecret(project)
	if err != nil {
		return err
	}
	if !required {
		return nil
	}
	return ensureRequiredSecret(ctx, term, IngressSecretEnv, envPath, envVars, secrets, client, dashboardURL, workspaceKeys,
		"This project declares identity with trusted_backend ingress, which requires an ingress "+
			"secret (generate with `openssl rand -hex 32`; clients send it as `x-mda-ingress-secret`)")
}

// ensureConnectorRequirementsSecrets ensures connector provider secrets from
// compiled requirements' `requiredEnv`.
func ensureConnectorRequirementsSecrets(ctx context.Context, term *Terminal, envPath string, envVars map[string]string, secrets []Secret, client *Client, dashboardURL string, connectorRequirements ConnectorRequirements, workspaceKeys *workspaceSecretKeys) error {
	if len(connectorRequirements) == 0 {
		return nil
	}
	for _, keyEnv := range RequiredEnvFromConnectorRequirements(connectorRequirements) {
		err := ensureRequiredSecret(ctx, term, keyEnv, envPath, envVars, secrets, client, dashboardURL, workspaceKeys,
			"This project declares connectors/ with requirements, which requires provider secrets from each connector's requirements")
		if err != nil {
			return err
		}
	}
	return nil
}

// ensureWorkspaceConnections creates missing user-owned MCP connections
// through discovery + DCR, then verifies every remaining connector connection
// exists in the workspace. workspaceID is "" when none is configured.
func ensureWorkspaceConnections(ctx context.Context, term *Terminal, client *Client, workspaceID string, connectorRequirements ConnectorRequirements, channelRequirements ChannelRequirements, mcpConnections []McpConnectionEntry) error {
	if len(ReferencedConnectionSlugs(connectorRequirements)) == 0 {
		return nil
	}
	// Workspace scope is carried on the client (tenant header). Require the ID
	// up front so deploy fails with a clear local error instead of a 401/403.
	if workspaceID == "" {
		return fmt.Errorf("connector connections are declared, but no workspace ID is configured. "+
			"Set %s or pass --workspace-id so deploy can verify connections.", WorkspaceIDEnv)
	}
	listed, err := client.ListWorkspaceConnections(ctx)
	if err != nil {
		return err
	}
	existing := make(map[string]ConnectionSummary, len(listed))
	for _, connection := range listed {
		existing[connection.Slug] = connection
	}
	provided := ChannelProvidedConnections(channelRequirements)
	missing, err := missingUserOwnedMcpConnections(connectorRequirements, provided, existing, mcpConnections)
	if err != nil {
		return err
	}
	for _, mcp := range missing {
		created, err := CreateDiscoveredMCPConnection(ctx, client, mcp.Slug, mcp.URL)
		if err != nil {
			return err
		}
		logSuccess(term.Stderr, fmt.Sprintf("Created MCP connection '%s' through OAuth discovery", mcp.Slug))
		existing[mcp.Slug] = created
	}
	return validateWorkspaceConnectionsForManifest(connectorRequirements, provided, existing)
}

// warnUnprovidedReservedConnections warns about `mda/` agent connections the
// project reads that none of its channels provides: deploy goes on, but
// reading one fails at runtime.
func warnUnprovidedReservedConnections(term *Terminal, connectorRequirements ConnectorRequirements, channelRequirements ChannelRequirements) {
	for _, slug := range UnprovidedReservedConnections(connectorRequirements, channelRequirements) {
		logWarning(term.Stderr, fmt.Sprintf(
			"'%s' is reserved for a channel's app, but no channel in this project provides "+
				"it, so reading it will fail. Add the channel that provides it, or use another "+
				"connection.", slug))
	}
}

// missingUserOwnedMcpConnections selects only missing, uniquely declared
// user-owned MCP connections.
//
// Other missing connection kinds remain for normal validation, while an
// ambiguous MCP slug fails before deploy creates any remote resources.
func missingUserOwnedMcpConnections(requirements ConnectorRequirements, provided map[string]string, existing map[string]ConnectionSummary, mcpConnections []McpConnectionEntry) ([]McpConnectionEntry, error) {
	if err := validateConnectionOwnership(requirements, provided); err != nil {
		return nil, err
	}
	var missing []McpConnectionEntry
	for _, slug := range UserConnectionsFromConnectorRequirements(requirements) {
		if _, ok := existing[slug]; ok {
			continue
		}
		// One server in several definitions (an agent's and a subagent's) is one connection.
		urls := map[string]bool{}
		var matches []McpConnectionEntry
		for _, entry := range mcpConnections {
			if entry.Slug != slug || entry.OwnerPolicy != string(OwnerUser) || urls[entry.URL] {
				continue
			}
			urls[entry.URL] = true
			matches = append(matches, entry)
		}
		switch len(matches) {
		case 0:
		case 1:
			missing = append(missing, matches[0])
		default:
			servers := make([]string, len(matches))
			for index, entry := range matches {
				servers[index] = entry.ConnectorName + "::" + entry.ServerName
			}
			return nil, fmt.Errorf("connection '%s' is used by multiple user-owned MCP servers in this "+
				"project: %s. Keep the slug unique per MCP server.", slug, strings.Join(servers, ", "))
		}
	}
	return missing, nil
}

// missingConnection is a declared connection the workspace lacks, with the
// owner the project declares for it.
type missingConnection struct{ slug, owner string }

// validateWorkspaceConnectionsForManifest verifies every connector connection
// slug declared in the manifest exists in the workspace.
//
// Presence only. Ownership is not checked here: the connections API does not
// report it on a listed row, and runtime ownership lives on credentials.
func validateWorkspaceConnectionsForManifest(requirements ConnectorRequirements, provided map[string]string, existing map[string]ConnectionSummary) error {
	if err := validateConnectionOwnership(requirements, provided); err != nil {
		return err
	}
	var missing []missingConnection
	for _, slug := range AgentConnectionsFromConnectorRequirements(requirements) {
		if _, ok := existing[slug]; !ok {
			missing = append(missing, missingConnection{slug, "agent-owned"})
		}
	}
	for _, slug := range UserConnectionsFromConnectorRequirements(requirements) {
		if _, ok := existing[slug]; !ok {
			missing = append(missing, missingConnection{slug, "user-owned"})
		}
	}
	if len(missing) == 0 {
		return nil
	}
	return fmt.Errorf("connections declared by this project are not in the workspace\n\n%s\n\nCreate each "+
		"with `mda connections create`.", formatMissingConnections(missing))
}

// validateConnectionOwnership rejects a reserved `mda/` slug declared as a
// user connection and a slug declared with both owners. provided is what
// ChannelProvidedConnections returns.
func validateConnectionOwnership(requirements ConnectorRequirements, provided map[string]string) error {
	agentSlugs := AgentConnectionsFromConnectorRequirements(requirements)
	userSlugs := UserConnectionsFromConnectorRequirements(requirements)
	for _, slug := range userSlugs {
		if message := ReservedUserConnectionError(slug, provided); message != "" {
			return errors.New(message)
		}
	}
	for _, slug := range agentSlugs {
		if slices.Contains(userSlugs, slug) {
			return fmt.Errorf("connection '%s' is declared as both agent-owned and user-owned in this project. "+
				"Use one owner per slug in connectors.", slug)
		}
	}
	return nil
}

// formatMissingConnections renders one indented `'slug'  owner` line per
// connection, the slug column padded so the owners line up.
func formatMissingConnections(missing []missingConnection) string {
	quoted := make([]string, len(missing))
	width := 0
	for index, connection := range missing {
		quoted[index] = "'" + connection.slug + "'"
		width = max(width, len(quoted[index]))
	}
	lines := make([]string, len(missing))
	for index, connection := range missing {
		lines[index] = fmt.Sprintf("  %-*s  %s", width, quoted[index], connection.owner)
	}
	return strings.Join(lines, "\n")
}

// ensureChannelRequirementsSecrets ensures channel provider secrets from
// compiled requirements' `requiredEnv`. Slack's own credentials are optional:
// without them the agent deploys with normal Slack events disabled.
func ensureChannelRequirementsSecrets(ctx context.Context, term *Terminal, envPath string, envVars map[string]string, secrets []Secret, client *Client, dashboardURL string, channelRequirements ChannelRequirements, workspaceKeys *workspaceSecretKeys) error {
	required, optionalSlack := channelSecretPolicy(channelRequirements)
	slackInactive := false
	for _, keyEnv := range optionalSlack {
		if !secretIsAvailable(ctx, keyEnv, envVars, secrets, client, workspaceKeys) {
			slackInactive = true
		}
	}
	for _, keyEnv := range required {
		err := ensureRequiredSecret(ctx, term, keyEnv, envPath, envVars, secrets, client, dashboardURL, workspaceKeys,
			"This project declares channels/ with requirements, which requires provider secrets from each channel's requirements")
		if err != nil {
			return err
		}
	}
	if slackInactive {
		logWarning(term.Stderr, "Slack is not configured yet. The agent will deploy with normal Slack events disabled.")
	}
	return nil
}

// channelSecretPolicy splits the channels' `requiredEnv` names into those a
// deploy requires and Slack's own credentials, which it does not. Both are
// sorted and unique.
func channelSecretPolicy(channelRequirements ChannelRequirements) (required, optionalSlack []string) {
	required, optionalSlack = []string{}, []string{}
	for _, manifest := range channelRequirements {
		object, _ := manifest.(map[string]any)
		provider, _ := object["provider"].(string)
		entries, ok := object["requiredEnv"].([]any)
		if !ok {
			continue
		}
		for _, entry := range entries {
			keyEnv, ok := entry.(string)
			if !ok {
				continue
			}
			if provider == "slack" && (keyEnv == "SLACK_SIGNING_SECRET" || keyEnv == "SLACK_BOT_TOKEN") {
				optionalSlack = append(optionalSlack, keyEnv)
			} else {
				required = append(required, keyEnv)
			}
		}
	}
	return uniqueSorted(required), uniqueSorted(optionalSlack)
}

// ensureRequiredSecret requires a named secret from the project env file or
// LangSmith workspace secrets. why opens the error and says what needs
// the secret; dashboardURL is "" when the dashboard is unknown.
func ensureRequiredSecret(ctx context.Context, term *Terminal, keyEnv, envPath string, envVars map[string]string, secrets []Secret, client *Client, dashboardURL string, workspaceKeys *workspaceSecretKeys, why string) error {
	if claimSecretFromLocalSources(keyEnv, envVars, secrets) {
		return nil
	}
	switch status, err := verifyWorkspaceSecret(ctx, keyEnv, client, workspaceKeys); status {
	case workspaceSecretPresent:
		logStep(term.Stderr, keyEnv+" found in LangSmith workspace secrets")
		return nil
	case workspaceSecretAbsent:
		logStepFailed(term.Stderr, keyEnv+" is not configured")
		return fmt.Errorf("%s. %s is not set in %s and not configured as a LangSmith "+
			"workspace secret.\n"+
			"Add `%s=...` to %s, or add it under Settings > Workspaces > Secrets "+
			"in LangSmith%s, then deploy again. Values exported in your shell "+
			"are not read.", why, keyEnv, envPath, keyEnv, envPath, dashboardSuffix(dashboardURL))
	default:
		logStepFailed(term.Stderr, fmt.Sprintf("Could not verify %s (%v)", keyEnv, err))
		return fmt.Errorf("%s. %s is not set in %s, and LangSmith workspace secrets "+
			"could not be checked (%v).\n"+
			"Add `%s=...` to %s, then deploy again. Values exported in your "+
			"shell are not read.", why, keyEnv, envPath, err, keyEnv, envPath)
	}
}

// dashboardSuffix is the parenthesized dashboard URL that follows "LangSmith"
// in guidance, or "" when the dashboard is unknown.
func dashboardSuffix(dashboardURL string) string {
	if dashboardURL == "" {
		return ""
	}
	return " (" + dashboardURL + ")"
}

// modelAPIKeyRequirementForDeploy resolves the provider secret required by
// deploy preflight.
//
// Gateway models must either use an explicitly supported keyless identifier
// or resolve to a known workspace Provider Secret.
func modelAPIKeyRequirementForDeploy(model string) (ModelAPIKeyRequirement, error) {
	requirement := DeployModelAPIKeyRequirement(model)
	if requirement.Kind == ModelKeyUnresolvedLangsmithProvider {
		return ModelAPIKeyRequirement{}, fmt.Errorf("The agent model '%s' uses LangSmith Gateway, but its provider is not "+
			"supported. Use a supported `langsmith:<provider>/<model>` identifier, then "+
			"configure that provider under Settings > Integrations > Provider Secrets in "+
			"LangSmith before deploying.", model)
	}
	return requirement, nil
}

// ensureModelAPIKey ensures the agent's model provider API key will be
// available to the deployment at runtime, failing the deploy before any build
// work otherwise. model is "" when the entry declares no static model, which
// skips the check.
//
// Direct model keys may come from the project env file. Gateway provider
// credentials must be positively confirmed in workspace Provider Secrets
// because local deployment secrets never reach the Gateway.
func ensureModelAPIKey(ctx context.Context, term *Terminal, model, envPath string, envVars map[string]string, secrets []Secret, client *Client, dashboardURL string, workspaceKeys *workspaceSecretKeys) error {
	if model == "" {
		return nil
	}
	requirement, err := modelAPIKeyRequirementForDeploy(model)
	if err != nil {
		return err
	}
	keyEnv := requirement.Secret
	switch requirement.Kind {
	case ModelKeyDeploymentSecret:
		if claimSecretFromLocalSources(keyEnv, envVars, secrets) {
			return nil
		}
		return errors.New(missingModelAPIKeyMessage(model, keyEnv, envPath, "then deploy again."))
	case ModelKeyWorkspaceProviderSecret:
	default:
		return nil
	}

	switch status, err := verifyWorkspaceSecret(ctx, keyEnv, client, workspaceKeys); status {
	case workspaceSecretPresent:
		logStep(term.Stderr, keyEnv+" found in LangSmith workspace Provider Secrets")
		return nil
	case workspaceSecretAbsent:
		logStepFailed(term.Stderr, keyEnv+" is not configured")
		return fmt.Errorf("The agent model '%s' uses LangSmith Gateway and requires %s in "+
			"LangSmith workspace Provider Secrets. Add `%s` under Settings > "+
			"Integrations > Provider Secrets in LangSmith%s, then deploy again.",
			model, keyEnv, keyEnv, dashboardSuffix(dashboardURL))
	default:
		logStepFailed(term.Stderr, "Could not check LangSmith workspace Provider Secrets")
		return fmt.Errorf("The agent model '%s' uses LangSmith Gateway and requires %s in "+
			"LangSmith workspace Provider Secrets, but Provider Secrets could not be checked "+
			"(%v).", model, keyEnv, err)
	}
}

// missingLocalModelAPIKey is the provider key a local run of model needs that
// neither envVars nor the process environment supplies; ok is false when
// nothing is missing.
//
// This is deploy's direct-model preflight for `mda dev` and `mda chat`. A
// local server inherits the shell, so unlike deploy an exported key counts.
// Gateway models take their credentials from LangSmith and are left to
// deploy.
func missingLocalModelAPIKey(model string, envVars map[string]string, processEnv func(string) (string, bool)) (keyEnv string, ok bool) {
	requirement := DeployModelAPIKeyRequirement(model)
	if requirement.Kind != ModelKeyDeploymentSecret {
		return "", false
	}
	isSet := func(value string) bool { return strings.TrimSpace(value) != "" }
	if isSet(envVars[requirement.Secret]) {
		return "", false
	}
	if value, found := processEnv(requirement.Secret); found && isSet(value) {
		return "", false
	}
	return requirement.Secret, true
}

// missingModelAPIKeyMessage tells the author model needs keyEnv in the env
// file at env; next ends the sentence with what happens once they add it.
func missingModelAPIKeyMessage(model, keyEnv, env, next string) string {
	return fmt.Sprintf("The agent model '%s' requires %s in %s. "+
		"Add `%s=...` to %s, %s", model, keyEnv, env, keyEnv, env, next)
}

// claimSecretFromLocalSources reports whether keyEnv is already staged for
// this deploy or set in the project env file.
func claimSecretFromLocalSources(keyEnv string, envVars map[string]string, secrets []Secret) bool {
	return hasSecret(secrets, keyEnv) || envVars[keyEnv] != ""
}

// verifyWorkspaceSecret looks up keyEnv in LangSmith workspace secrets,
// without messaging. The error is set only for workspaceSecretLookupFailed.
//
// It loads and caches the workspace key list on first use so the model,
// ingress and requirements preflights share a single platform API call.
func verifyWorkspaceSecret(ctx context.Context, keyEnv string, client *Client, workspaceKeys *workspaceSecretKeys) (workspaceSecretStatus, error) {
	if workspaceKeys.state == workspaceSecretKeysUnloaded {
		keys, err := client.WorkspaceSecretKeys(ctx)
		if err != nil {
			*workspaceKeys = workspaceSecretKeys{state: workspaceSecretKeysLookupFailed, lookupError: err.Error()}
		} else {
			*workspaceKeys = workspaceSecretKeys{state: workspaceSecretKeysLoaded, keys: keys}
		}
	}
	switch {
	case workspaceKeys.state == workspaceSecretKeysLookupFailed:
		return workspaceSecretLookupFailed, errors.New(workspaceKeys.lookupError)
	case slices.Contains(workspaceKeys.keys, keyEnv):
		return workspaceSecretPresent, nil
	default:
		return workspaceSecretAbsent, nil
	}
}
