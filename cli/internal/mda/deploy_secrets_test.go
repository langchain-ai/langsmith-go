package mda

import (
	"bytes"
	"context"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// unreachableClient is a client whose requests cannot succeed, for checks
// that must be decided without one.
func unreachableClient(t *testing.T) *Client {
	t.Helper()
	return testClient(t, "http://127.0.0.1:1", "http://127.0.0.1:1", "")
}

func secretsTestTerminal() (*Terminal, *bytes.Buffer) {
	out := &bytes.Buffer{}
	return &Terminal{Stderr: out}, out
}

func loadedWorkspaceKeys(keys ...string) *workspaceSecretKeys {
	return &workspaceSecretKeys{state: workspaceSecretKeysLoaded, keys: keys}
}

func failedWorkspaceKeys(reason string) *workspaceSecretKeys {
	return &workspaceSecretKeys{state: workspaceSecretKeysLookupFailed, lookupError: reason}
}

func sandboxForbidden() error {
	return &APIError{Status: 403, Detail: `{"error":"Forbidden"}`}
}

func TestExplainSandboxAccessError(t *testing.T) {
	// A refusal for a verified key is an organization permission.
	err := explainSandboxAccessError(sandboxForbidden(), KeyAccepted)
	want := "project declares a managed sandbox, but sandbox access is unavailable for this " +
		"organization (remove the project's `sandbox/` directory to deploy without a " +
		"sandbox): {\"error\":\"Forbidden\"} (HTTP 403)"
	if err.Error() != want {
		t.Errorf("accepted key:\n got %q\nwant %q", err, want)
	}
	if !IsRefusal(err) {
		t.Error("the explained error no longer reads as a refusal")
	}

	// A refusal for an unverified key does not blame the organization.
	message := explainSandboxAccessError(sandboxForbidden(), KeyUnverified).Error()
	if strings.Contains(message, "unavailable for this organization") {
		t.Errorf("unverified key blames the organization: %s", message)
	}
	for _, part := range []string{"LANGSMITH_API_KEY is valid", "remove the project's `sandbox/` directory"} {
		if !strings.Contains(message, part) {
			t.Errorf("unverified key message lacks %q: %s", part, message)
		}
	}
}

func TestCredentialEnvReportsFileDefaultsWithoutValues(t *testing.T) {
	t.Setenv("CI_TOKEN", "ambient")
	path := envWriteTestFile(t, "SERVICE_TOKEN=${CI_TOKEN:-placeholder}\n")
	var out bytes.Buffer
	env := CredentialEnv(path, nil, &out)
	if env.File["SERVICE_TOKEN"] != "placeholder" || !strings.Contains(out.String(), "SERVICE_TOKEN") || strings.Contains(out.String(), "placeholder") || strings.Contains(out.String(), "ambient") {
		t.Error("expected a file-only default with a name-only warning")
	}
}

func TestDeployDoesNotSourceSetupSecretsFromShellReferences(t *testing.T) {
	root := compileTestPyAgentRoot(t)
	t.Setenv(hostBuildsImagesEnv, "true")
	t.Setenv("SHELL_ONLY", "ambient")
	compileTestWrite(t, root, "pyproject.toml", strings.Replace(setupSecretsTestToml, "%s", `"FROM_FILE", "FROM_SHELL"`, 1))
	compileTestWrite(t, root, ".env", "LANGSMITH_ENDPOINT=http://127.0.0.1:1\nLANGSMITH_API_KEY=test-key\n"+
		"LOCAL=supplied\nFROM_FILE=${LOCAL}\nFROM_SHELL=${SHELL_ONLY}\nPARTIAL=prefix-${SHELL_ONLY}\n")
	term, _ := secretsTestTerminal()
	opts := DeployOptions{Terminal: term, Process: func(string) string { return "" }}
	var client *Client
	err := runDeploySession(t.Context(), opts, compileTestPyProject(root, "agent.py", "pyproject.toml"), nil, &client)
	if err == nil || client != nil || !strings.Contains(err.Error(), "FROM_SHELL, PARTIAL") || strings.Contains(err.Error(), "ambient") || strings.Contains(err.Error(), "prefix-") {
		t.Error("expected a preflight error naming unresolved secrets without their values")
	}
}

func TestClaimSecretFromLocalSources(t *testing.T) {
	// A key present only in the process environment must not be claimed.
	t.Setenv("OPENAI_API_KEY", "sk-ambient-from-shell")
	for _, tc := range []struct {
		name    string
		env     map[string]string
		secrets []Secret
		want    bool
	}{
		{"project env file", map[string]string{"OPENAI_API_KEY": "sk-from-dotenv"}, nil, true},
		{"already staged for this deploy", nil, []Secret{{Name: "OPENAI_API_KEY", Value: "sk-already-staged"}}, true},
		{"absent from the env file", map[string]string{}, nil, false},
		{"empty in the env file", map[string]string{"OPENAI_API_KEY": ""}, nil, false},
	} {
		if got := claimSecretFromLocalSources("OPENAI_API_KEY", tc.env, tc.secrets); got != tc.want {
			t.Errorf("%s: claimed = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestUnresolvedGatewayProviderReportsGenericKeyConfigurationError(t *testing.T) {
	_, err := modelAPIKeyRequirementForDeploy("langsmith:unknown/model")
	want := "The agent model 'langsmith:unknown/model' uses LangSmith Gateway, but its provider " +
		"is not supported. Use a supported `langsmith:<provider>/<model>` identifier, then " +
		"configure that provider under Settings > Integrations > Provider Secrets in " +
		"LangSmith before deploying."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}
}

func TestEnsureModelAPIKey(t *testing.T) {
	const dashboard = "https://smith.langchain.com"
	envPath := filepath.Join(t.TempDir(), ".env")
	providerKey := map[string]string{"OPENAI_API_KEY": "test-provider-key"}
	client := unreachableClient(t)

	for _, tc := range []struct {
		name      string
		model     string
		env       map[string]string
		secrets   []Secret
		dashboard string
		keys      *workspaceSecretKeys
		// wantErr lists what the error must contain; empty means success.
		wantErr []string
		// notInErr must not appear in the error.
		notInErr string
		// staysUnloaded means the check must not list workspace secrets.
		staysUnloaded bool
	}{
		{name: "dynamic entry without static model skips credential preflight",
			model: "", dashboard: dashboard, keys: &workspaceSecretKeys{}, staysUnloaded: true},
		{name: "gateway model is not satisfied by a project provider key",
			model: "langsmith:openai/gpt-5.5", env: providerKey, dashboard: dashboard,
			keys: loadedWorkspaceKeys(), wantErr: []string{"Provider Secrets", "(https://smith.langchain.com)"}},
		{name: "missing gateway key guidance omits an unavailable dashboard URL",
			model: "langsmith:openai/gpt-5.5", keys: loadedWorkspaceKeys(),
			wantErr: []string{"Provider Secrets in LangSmith, then deploy again."}, notInErr: "https://"},
		{name: "gateway model is satisfied by a workspace provider secret",
			model: "langsmith:openai/gpt-5.5", dashboard: dashboard, keys: loadedWorkspaceKeys("OPENAI_API_KEY")},
		{name: "gateway model fails when workspace provider secrets cannot be checked",
			model: "langsmith:openai/gpt-5.5", dashboard: dashboard, keys: failedWorkspaceKeys("workspace lookup failed"),
			wantErr: []string{"could not be checked (workspace lookup failed)."}},
		{name: "keyless gateway model needs no preflight",
			model: "langsmith:moonshotai/kimi-k3", dashboard: dashboard, keys: &workspaceSecretKeys{}, staysUnloaded: true},
		{name: "direct model is satisfied by a project provider key",
			model: "openai:gpt-5.5", env: providerKey, dashboard: dashboard, keys: failedWorkspaceKeys("not checked")},
		{name: "direct model accepts staged provider key without workspace lookup",
			model: "openai:gpt-5.5", secrets: []Secret{{Name: "OPENAI_API_KEY", Value: "test-provider-key"}},
			dashboard: dashboard, keys: &workspaceSecretKeys{}, staysUnloaded: true},
		{name: "direct model rejects workspace-only provider key (openai)",
			model: "openai:gpt-5.5", env: map[string]string{"OPENAI_API_KEY": ""}, dashboard: dashboard,
			keys: loadedWorkspaceKeys("OPENAI_API_KEY"), wantErr: []string{"OPENAI_API_KEY", ".env", "Add `OPENAI_API_KEY=...`"}},
		{name: "direct model rejects workspace-only provider key (bare openai)",
			model: "gpt-5.5", env: map[string]string{"OPENAI_API_KEY": ""}, dashboard: dashboard,
			keys: loadedWorkspaceKeys("OPENAI_API_KEY"), wantErr: []string{"OPENAI_API_KEY", ".env", "Add `OPENAI_API_KEY=...`"}},
		{name: "direct model rejects workspace-only provider key (anthropic)",
			model: "anthropic:claude-sonnet-4-5", env: map[string]string{"ANTHROPIC_API_KEY": ""}, dashboard: dashboard,
			keys: loadedWorkspaceKeys("ANTHROPIC_API_KEY"), wantErr: []string{"ANTHROPIC_API_KEY", ".env", "Add `ANTHROPIC_API_KEY=...`"}},
		{name: "direct model rejects workspace-only provider key (cohere)",
			model: "cohere:command-r", env: map[string]string{"COHERE_API_KEY": ""}, dashboard: dashboard,
			keys: loadedWorkspaceKeys("COHERE_API_KEY"), wantErr: []string{"COHERE_API_KEY", ".env", "Add `COHERE_API_KEY=...`"}},
		{name: "direct model rejects missing key when the workspace lookup failed",
			model: "openai:gpt-5.5", dashboard: dashboard, keys: failedWorkspaceKeys("unavailable"), wantErr: []string{".env"}},
		{name: "direct model rejects missing key without workspace lookup",
			model: "openai:gpt-5.5", dashboard: dashboard, keys: &workspaceSecretKeys{}, wantErr: []string{".env"}, staysUnloaded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			term, _ := secretsTestTerminal()
			err := ensureModelAPIKey(context.Background(), term, tc.model, envPath, tc.env, tc.secrets, client, tc.dashboard, tc.keys)
			if len(tc.wantErr) == 0 && err != nil {
				t.Fatalf("err = %v", err)
			}
			if len(tc.wantErr) > 0 {
				if err == nil {
					t.Fatal("no error")
				}
				for _, part := range tc.wantErr {
					if !strings.Contains(err.Error(), part) {
						t.Errorf("error lacks %q: %v", part, err)
					}
				}
				if tc.notInErr != "" && strings.Contains(err.Error(), tc.notInErr) {
					t.Errorf("error contains %q: %v", tc.notInErr, err)
				}
			}
			if tc.staysUnloaded && tc.keys.state != workspaceSecretKeysUnloaded {
				t.Error("workspace secrets were listed")
			}
		})
	}
}

func TestMissingModelAPIKeyMessage(t *testing.T) {
	got := missingModelAPIKeyMessage("openai:gpt-5.5", "OPENAI_API_KEY", "/proj/.env", "then deploy again.")
	want := "The agent model 'openai:gpt-5.5' requires OPENAI_API_KEY in /proj/.env. " +
		"Add `OPENAI_API_KEY=...` to /proj/.env, then deploy again."
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestMissingLocalModelAPIKey(t *testing.T) {
	noShell := func(string) (string, bool) { return "", false }
	shell := func(key string) (string, bool) { return "sk-test", key == "OPENAI_API_KEY" }
	for _, tc := range []struct {
		name    string
		model   string
		env     map[string]string
		process func(string) (string, bool)
		want    string
	}{
		{"missing when the env value is blank", "openai:gpt-6-luna", map[string]string{"OPENAI_API_KEY": " "}, noShell, "OPENAI_API_KEY"},
		{"accepts a key exported in the shell", "openai:gpt-6-luna", nil, shell, ""},
		{"accepts a key in the env file", "openai:gpt-6-luna", map[string]string{"OPENAI_API_KEY": "sk-test"}, noShell, ""},
		{"leaves gateway models to deploy", "langsmith:openai/gpt-5.5", nil, noShell, ""},
	} {
		got, missing := missingLocalModelAPIKey(tc.model, tc.env, tc.process)
		if got != tc.want || missing != (tc.want != "") {
			t.Errorf("%s: got %q %v, want %q", tc.name, got, missing, tc.want)
		}
	}
}

func TestSlackCredentialsAreOptionalButOtherChannelSecretsRemainRequired(t *testing.T) {
	requirements := ChannelRequirements{
		"slack": map[string]any{"provider": "slack", "requiredEnv": []any{"SLACK_SIGNING_SECRET", "SLACK_BOT_TOKEN"}},
		"other": map[string]any{"provider": "other", "requiredEnv": []any{"OTHER_TOKEN"}},
	}
	required, optionalSlack := channelSecretPolicy(requirements)
	if !reflect.DeepEqual(required, []string{"OTHER_TOKEN"}) {
		t.Errorf("required = %v", required)
	}
	if !reflect.DeepEqual(optionalSlack, []string{"SLACK_BOT_TOKEN", "SLACK_SIGNING_SECRET"}) {
		t.Errorf("optional slack = %v", optionalSlack)
	}
}

func connectionRow(slug, ownerPolicy string) ConnectionSummary {
	return ConnectionSummary{
		ConnectionID: "77777777-7777-7777-7777-777777777777",
		Slug:         slug,
		DisplayName:  slug,
		Kind:         "secret",
		OwnerPolicy:  &ownerPolicy,
	}
}

func oauthConnectionRow(slug string) ConnectionSummary {
	providerID, appSlug := "11111111-1111-1111-1111-111111111111", "notion"
	return ConnectionSummary{
		ConnectionID:    "77777777-7777-7777-7777-777777777777",
		Slug:            slug,
		DisplayName:     slug,
		Kind:            "oauth2",
		OAuthProviderID: &providerID,
		OAuthAppSlug:    &appSlug,
	}
}

func mcpConnection(slug, serverName string) McpConnectionEntry {
	return McpConnectionEntry{
		ConnectorName: "mcp",
		ServerName:    serverName,
		URL:           "https://mcp." + serverName + ".com/mcp",
		Slug:          slug,
		OwnerPolicy:   "user",
	}
}

func userConnections(connector string, slugs ...any) ConnectorRequirements {
	return ConnectorRequirements{connector: map[string]any{"userConnections": slugs}}
}

func TestMissingUserOwnedMcpConnections(t *testing.T) {
	shared := mcpConnection("linear", "linear")
	subagent := shared
	subagent.ConnectorName = "issue_triager_subagent_mcp"

	for _, tc := range []struct {
		name         string
		requirements ConnectorRequirements
		existing     map[string]ConnectionSummary
		entries      []McpConnectionEntry
		want         []McpConnectionEntry
	}{
		{"selects a unique missing user-owned MCP connection for DCR",
			userConnections("mcp", "notion"), nil,
			[]McpConnectionEntry{mcpConnection("notion", "notion")},
			[]McpConnectionEntry{mcpConnection("notion", "notion")}},
		{"leaves an existing MCP connection unchanged",
			userConnections("mcp", "notion"), map[string]ConnectionSummary{"notion": oauthConnectionRow("notion")},
			[]McpConnectionEntry{mcpConnection("notion", "notion")}, nil},
		{"creates one connection for a server shared by several definitions",
			userConnections("mcp", "linear"), nil,
			[]McpConnectionEntry{shared, subagent}, []McpConnectionEntry{shared}},
		{"leaves a missing non-MCP connection for normal validation",
			userConnections("other", "acme"), nil, nil, nil},
	} {
		got, err := missingUserOwnedMcpConnections(tc.requirements, map[string]string{}, tc.existing, tc.entries)
		if err != nil {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if len(got) != len(tc.want) || (len(got) > 0 && !reflect.DeepEqual(got, tc.want)) {
			t.Errorf("%s: selected %+v, want %+v", tc.name, got, tc.want)
		}
	}

	// Deploy does not guess between multiple MCP servers for one slug.
	_, err := missingUserOwnedMcpConnections(userConnections("mcp", "shared"), map[string]string{}, nil,
		[]McpConnectionEntry{mcpConnection("shared", "notion"), mcpConnection("shared", "linear")})
	want := "connection 'shared' is used by multiple user-owned MCP servers in this project: " +
		"mcp::notion, mcp::linear. Keep the slug unique per MCP server."
	if err == nil || err.Error() != want {
		t.Errorf("ambiguous slug: err = %v, want %q", err, want)
	}
}

func TestValidateWorkspaceConnectionsForManifest(t *testing.T) {
	both := func(user, agent []any) ConnectorRequirements {
		return ConnectorRequirements{"mcp": map[string]any{"userConnections": user, "agentConnections": agent}}
	}
	for _, tc := range []struct {
		name         string
		requirements ConnectorRequirements
		provided     map[string]string
		existing     map[string]ConnectionSummary
		// wantErr lists what the error must contain; empty means success.
		wantErr []string
	}{
		{name: "accepts OAuth rows without owner policy",
			requirements: userConnections("mcp", "notion"),
			existing:     map[string]ConnectionSummary{"notion": oauthConnectionRow("notion")}},
		{name: "accepts existing workspace rows",
			requirements: both([]any{"notion"}, []any{"docs-token"}),
			existing: map[string]ConnectionSummary{
				"docs-token": connectionRow("docs-token", "agent"),
				"notion":     connectionRow("notion", "user"),
			}},
		{name: "rejects missing workspace rows",
			requirements: both([]any{"notion"}, []any{"tavily", "docs-token"}),
			existing: map[string]ConnectionSummary{
				"notion":     connectionRow("notion", "user"),
				"docs-token": connectionRow("docs-token", "agent"),
			},
			wantErr: []string{"'tavily'", "agent-owned", "mda connections create"}},
		{name: "lists each missing connection with its declared owner",
			requirements: both([]any{"notion-docs"}, []any{"tavily"}),
			wantErr: []string{strings.Join([]string{
				"connections declared by this project are not in the workspace",
				"",
				"  'tavily'       agent-owned",
				"  'notion-docs'  user-owned",
				"",
				"Create each with `mda connections create`.",
			}, "\n")}},
		{name: "names the channel that provides a reserved connection",
			requirements: userConnections("mcp", "mda/github-token"),
			provided:     map[string]string{"mda/github-token": "github"},
			wantErr:      []string{"the github channel's app"}},
		{name: "rejects ambiguous manifest ownership",
			requirements: both([]any{"shared"}, []any{"shared"}),
			wantErr: []string{"connection 'shared' is declared as both agent-owned and user-owned in this project. " +
				"Use one owner per slug in connectors."}},
	} {
		err := validateWorkspaceConnectionsForManifest(tc.requirements, tc.provided, tc.existing)
		if len(tc.wantErr) == 0 {
			if err != nil {
				t.Errorf("%s: %v", tc.name, err)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: no error", tc.name)
			continue
		}
		for _, part := range tc.wantErr {
			if !strings.Contains(err.Error(), part) {
				t.Errorf("%s: error lacks %q: %v", tc.name, part, err)
			}
		}
	}
}

func TestWorkspaceSecretsAreListedOnceForAllPreflights(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 200, `[{"key":"OTHER_TOKEN"}]`
	})
	client := testClient(t, stub.URL, stub.URL, "")
	term, _ := secretsTestTerminal()
	keys := &workspaceSecretKeys{}
	requirements := ChannelRequirements{
		"slack": map[string]any{"provider": "slack", "requiredEnv": []any{"SLACK_SIGNING_SECRET", "SLACK_BOT_TOKEN"}},
		"other": map[string]any{"provider": "other", "requiredEnv": []any{"OTHER_TOKEN"}},
	}

	err := ensureChannelRequirementsSecrets(context.Background(), term, "/proj/.env", nil, nil, client, "", requirements, keys)
	if err != nil {
		t.Fatal(err)
	}
	// Missing Slack credentials only disable Slack events.
	if got := term.Stderr.(*bytes.Buffer).String(); !strings.Contains(got, "Slack is not configured yet. The agent will deploy with normal Slack events disabled.") {
		t.Errorf("stderr = %q", got)
	}

	err = ensureConnectorRequirementsSecrets(context.Background(), term, "/proj/.env", nil, nil, client, "https://smith.langchain.com",
		ConnectorRequirements{"tavily": map[string]any{"requiredEnv": []any{"TAVILY_API_KEY"}}}, keys)
	want := "This project declares connectors/ with requirements, which requires provider secrets from each connector's requirements. " +
		"TAVILY_API_KEY is not set in /proj/.env and not configured as a LangSmith workspace secret.\n" +
		"Add `TAVILY_API_KEY=...` to /proj/.env, or add it under Settings > Workspaces > Secrets in LangSmith " +
		"(https://smith.langchain.com), then deploy again. Values exported in your shell are not read."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %q", err, want)
	}

	requests := stub.recorded()
	if len(requests) != 1 || requests[0].Method != "GET" || requests[0].Path != pathWorkspaceSecrets {
		t.Errorf("requests = %+v, want one GET %s", requests, pathWorkspaceSecrets)
	}
}

func TestRequiredSecretFailsWhenWorkspaceSecretsCannotBeChecked(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) {
		return 403, `{"detail":"Forbidden"}`
	})
	client := testClient(t, stub.URL, stub.URL, "")
	term, _ := secretsTestTerminal()
	keys := &workspaceSecretKeys{}

	err := ensureRequiredSecret(context.Background(), term, "MDA_INGRESS_SECRET", "/proj/.env", nil, nil, client, "", keys, "Why")
	want := "Why. MDA_INGRESS_SECRET is not set in /proj/.env, and LangSmith workspace secrets " +
		"could not be checked (Forbidden (HTTP 403)).\n" +
		"Add `MDA_INGRESS_SECRET=...` to /proj/.env, then deploy again. Values exported in your shell are not read."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v\nwant %q", err, want)
	}
	// The failed lookup is cached too, and a failed lookup is not "available".
	if secretIsAvailable(context.Background(), "MDA_INGRESS_SECRET", nil, nil, client, keys) {
		t.Error("secret reported available after a failed lookup")
	}
	if got := len(stub.recorded()); got != 1 {
		t.Errorf("requests = %d, want 1", got)
	}
}

func TestEnsureWorkspaceConnections(t *testing.T) {
	term, out := secretsTestTerminal()
	client := unreachableClient(t)

	// A project that references no connection needs no workspace.
	if err := ensureWorkspaceConnections(context.Background(), term, client, "", ConnectorRequirements{}, nil, nil); err != nil {
		t.Errorf("no connections: %v", err)
	}

	err := ensureWorkspaceConnections(context.Background(), term, client, "", userConnections("mcp", "notion"), nil, nil)
	want := "connector connections are declared, but no workspace ID is configured. " +
		"Set LANGSMITH_WORKSPACE_ID or pass --workspace-id so deploy can verify connections."
	if err == nil || err.Error() != want {
		t.Errorf("err = %v, want %q", err, want)
	}

	warnUnprovidedReservedConnections(term,
		ConnectorRequirements{"mcp": map[string]any{"agentConnections": []any{"mda/github-token"}}}, ChannelRequirements{})
	warning := "'mda/github-token' is reserved for a channel's app, but no channel in this project provides " +
		"it, so reading it will fail. Add the channel that provides it, or use another connection."
	if !strings.Contains(out.String(), warning) {
		t.Errorf("stderr = %q", out.String())
	}
}

func TestIngressSecretIsNotRequiredWithoutAnIdentityModule(t *testing.T) {
	term, _ := secretsTestTerminal()
	project := &Project{Root: t.TempDir(), Language: Python, AgentFile: "agent.py", Files: []string{"agent.py"}}
	keys := &workspaceSecretKeys{}

	err := ensureIngressSecret(context.Background(), term, project, filepath.Join(project.Root, ".env"), nil, nil, unreachableClient(t), "", keys)
	if err != nil {
		t.Fatal(err)
	}
	if keys.state != workspaceSecretKeysUnloaded {
		t.Error("workspace secrets were listed")
	}
}
