package mda

// Port of the staged-env half of crates/mda/src/dev/mod.rs: everything that
// writes `.mda/dev/.env`, the env file `langgraph dev` loads.
//
// Deliberate difference: the Rust CLI resolves a LangSmith API key itself (the
// shell, the project env file, its sign-in cache, then a browser login) and
// writes it into the staged file, and into the project file when that has
// none. Here the key is whatever the langsmith CLI resolved (see RunDev), it
// reaches the dev server through the process environment, and no file is given
// a key it did not already hold: the staged file carries a key only when the
// project's own env file does.

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/agentserver"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

const (
	langsmithProjectEnv          = "LANGSMITH_PROJECT"
	langchainProjectEnv          = "LANGCHAIN_PROJECT"
	mdaDevTracingProjectEnv      = "MDA_DEV_TRACING_PROJECT"
	mdaAgentAuthPrincipalIDEnv   = "MDA_AGENT_AUTH_PRINCIPAL_ID"
	mdaChannelAPIURLEnv          = "MDA_CHANNEL_API_URL"
	legacyGatewayAPIKeyEnv       = "LANGSMITH_GATEWAY_API_KEY"
	pathAgentAuthPrincipals      = "/v1/agent-auth/principals"
	langsmithDevIdentityProvider = "langsmith-dev"
)

// devLangsmithStagedEnvKeys are mirrored from the process environment into
// the staged `.env`. The API key is not: it stays in the environment.
var devLangsmithStagedEnvKeys = []string{
	EndpointEnv,
	WorkspaceIDEnv,
	langsmithProjectEnv,
	langchainProjectEnv,
	agentIDEnv,
	agentEnvironmentEnv,
}

// devLangsmithServerEnvKeys are injected into the long-lived `langgraph dev`
// server process.
var devLangsmithServerEnvKeys = []string{
	APIKeyEnv,
	EndpointEnv,
	WorkspaceIDEnv,
	mdaAgentAuthPrincipalIDEnv,
}

// envFileValue is the non-empty trimmed value of key in a parsed env file.
func envFileValue(env map[string]string, key string) (string, bool) {
	value := strings.TrimSpace(env[key])
	return value, value != ""
}

// processEnvValue is the non-empty trimmed value of key in the process
// environment.
func processEnvValue(key string) (string, bool) {
	value := strings.TrimSpace(os.Getenv(key))
	return value, value != ""
}

// processEnvLookup is os.LookupEnv, as the function tests replace.
func processEnvLookup(key string) (string, bool) { return os.LookupEnv(key) }

// stagedAPIKey is LANGSMITH_API_KEY from the staged `.env`, then the process
// environment.
func stagedAPIKey(staged map[string]string) (string, bool) {
	if key, ok := envFileValue(staged, APIKeyEnv); ok {
		return key, true
	}
	return processEnvValue(APIKeyEnv)
}

// devAuthEnvKeys are LangSmith and provider credential and endpoint keys whose
// .env values must not expand process environment variables.
var devProviderEnvKeys = append([]string{
	"OPENAI_BASE_URL", "ANTHROPIC_BASE_URL", "GOOGLE_GEMINI_BASE_URL",
	"AZURE_OPENAI_ENDPOINT", "AZURE_OPENAI_API_KEY", "OPENROUTER_API_KEY",
}, ProviderAPIKeyEnvs()...)

var devAuthEnvKeys = append([]string{
	"LANGCHAIN_API_KEY",
	"LANGCHAIN_ENDPOINT",
	legacyGatewayAPIKeyEnv,
	APIKeyEnv,
	EndpointEnv,
	WorkspaceIDEnv,
	sandboxEndpointEnv,
	sandboxAPIKeyEnv,
	sandboxWorkspaceIDEnv,
}, devProviderEnvKeys...)

// devLangsmithAPIKeyAvailable reports whether the dev server will see a
// LANGSMITH_API_KEY, staged in `.mda/dev/.env` or inherited from this
// process.
func devLangsmithAPIKeyAvailable(outDir string) bool {
	_, ok := stagedAPIKey(ParseEnvFileCredentials(filepath.Join(outDir, ".env")))
	return ok
}

// blankKeysShadowingShell is the blank provider keys in incoming that a value
// exported in the shell would otherwise be shadowed by.
//
// `mda init` writes the model's key as an empty `OPENAI_API_KEY=` line to fill
// in. LangGraph loads the staged file over the environment it inherits, so
// staging that placeholder would hide a key the developer already exports.
func blankKeysShadowingShell(incoming map[string]string, processEnv func(string) (string, bool)) []string {
	var keys []string
	for _, key := range sortedKeys(incoming) {
		if strings.TrimSpace(incoming[key]) != "" || !slices.Contains(devProviderEnvKeys, key) {
			continue
		}
		if value, ok := processEnv(key); ok && strings.TrimSpace(value) != "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// blankLangsmithKeysShadowingShell is the blank LANGSMITH_API_KEY and legacy
// LANGSMITH_GATEWAY_API_KEY lines that would hide the key the dev server
// inherits. The Rust CLI fills those lines with the key instead; here the key
// is not written to a file, so the placeholders are left out of the staged
// copy.
func blankLangsmithKeysShadowingShell(incoming map[string]string, processEnv func(string) (string, bool)) []string {
	if value, ok := processEnv(APIKeyEnv); !ok || strings.TrimSpace(value) == "" {
		return nil
	}
	var keys []string
	for _, key := range []string{APIKeyEnv, legacyGatewayAPIKeyEnv} {
		if value, present := incoming[key]; present && strings.TrimSpace(value) == "" {
			keys = append(keys, key)
		}
	}
	return keys
}

// isShellMirroredEnvEntry reports whether a staged entry already holds the
// shell value ensureDevLangsmithEnv mirrors after every restage. Removing it
// would only see it written straight back: two mtime bumps on the file
// LangGraph watches, so a full server restart per rebuild.
func isShellMirroredEnvEntry(key, value string) bool {
	if !slices.Contains(devLangsmithStagedEnvKeys, key) {
		return false
	}
	shell, ok := processEnvValue(key)
	return ok && shell == value
}

// devEnvValues keeps normal expansion for project settings, not credentials.
func devEnvValues(path string) map[string]string {
	data, _ := os.ReadFile(path)
	return parseDevEnv(string(data))
}

func parseDevEnv(data string) map[string]string {
	values := parseEnv(data, os.LookupEnv)
	credentials := parseEnv(data, func(string) (string, bool) { return "", false })
	for _, key := range devAuthEnvKeys {
		if value, ok := credentials[key]; ok {
			values[key] = value
		} else {
			delete(values, key)
		}
	}
	return values
}

var bareDevReference = regexp.MustCompile(`^\$[A-Za-z_][A-Za-z_0-9]*`)

// Python dotenv expands only braced references. Preserve the expression,
// not its shell value, and leave single-quoted and escaped dollars alone.
func braceDevReferences(line string) string {
	_, value, ok := strings.Cut(line, "=")
	if !ok || !strings.Contains(value, "$") {
		return line
	}
	var result strings.Builder
	start := 0
	var quote byte
	for i := len(line) - len(value); i < len(line); i++ {
		c := line[i]
		switch {
		case c == '\\':
			i++
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case quote == 0 && c == '#' && (line[i-1] == ' ' || line[i-1] == '\t'):
			return result.String() + line[start:]
		case quote != '\'' && c == '$':
			// The first closing brace ends a Python dotenv default. Do
			// not introduce nested braces into the default itself.
			if strings.HasPrefix(line[i:], "${") {
				end := strings.IndexByte(line[i:], '}')
				if end < 0 {
					return result.String() + line[start:]
				}
				i += end
				continue
			}
			if ref := bareDevReference.FindStringIndex(line[i:]); ref != nil {
				result.WriteString(line[start:i] + "${" + line[i+1:i+ref[1]] + "}")
				i += ref[1] - 1
				start = i + 1
			}
		}
	}
	return result.String() + line[start:]
}

// Always start from source text. Re-serializing expanded project settings
// on reload would materialize shell values and change quoted literals.
func stageDevEnvFile(projectEnv, outDir, assistantID, localAPIURL string) error {
	dst := filepath.Join(outDir, ".env")
	hasSrc := isRegularFile(projectEnv)
	var source string
	incoming := map[string]string{}
	if hasSrc {
		data, err := os.ReadFile(projectEnv)
		if err != nil {
			return fmt.Errorf("failed to read %s: %w", projectEnv, err)
		}
		// Match Python's universal newlines only in the dev copy.
		source = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(data))
		if strings.ContainsAny(source, "\x1c\x1d\x1e\x1f") {
			return errors.New("cannot stage env file with ambiguous control-character whitespace")
		}
		incoming = parseDevEnv(source)
		for _, key := range devAuthEnvKeys {
			if strings.ContainsAny(incoming[key], "$\r\n") {
				return fmt.Errorf("cannot safely stage %s: use a single-line value without literal dollar signs", key)
			}
		}
	}
	shadowing := blankKeysShadowingShell(incoming, processEnvLookup)
	shadowing = append(shadowing, blankLangsmithKeysShadowingShell(incoming, processEnvLookup)...)
	loopback := devLoopbackAPIURL(localAPIURL, incoming, processEnvLookup)
	if strings.ContainsAny(loopback, "\r\n$") {
		return fmt.Errorf("cannot safely stage %s", mdaChannelAPIURLEnv)
	}
	previous, err := os.ReadFile(dst)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("failed to read %s: %w", dst, err)
	}
	staged := parseDevEnv(string(previous))
	_, hasProject := envFileValue(incoming, langsmithProjectEnv)
	_, hasLegacy := envFileValue(incoming, langchainProjectEnv)
	generated, selected := staged[langsmithProjectEnv]
	preserveGenerated := hasSrc && !hasProject && !hasLegacy && selected && isGeneratedTracingProject(staged, assistantID, generated)

	var result strings.Builder
	loopbackLine := mdaChannelAPIURLEnv + "=" + loopback + "\n"
	written := map[string]bool{}
	for key, line := range agentserver.DotenvLines(source) {
		if key == mdaChannelAPIURLEnv {
			result.WriteString(loopbackLine)
			loopbackLine = ""
			continue
		}
		if slices.Contains(shadowing, key) || (key == langsmithProjectEnv && preserveGenerated) {
			continue
		}
		// LangGraph interpolates independently, including duplicate assignments.
		if slices.Contains(devAuthEnvKeys, key) {
			value, parsed := incoming[key]
			if !parsed {
				return fmt.Errorf("cannot safely parse %s in %s; use a plain assignment", key, projectEnv)
			}
			line = key + "=" + value
			written[key] = true
		} else if key != "" {
			line = braceDevReferences(line)
		}
		result.WriteString(line + "\n")
	}
	// MDA also accepts adjacent quoted and unquoted fragments that
	// python-dotenv skips. Emit the already validated file-only value.
	for _, key := range devAuthEnvKeys {
		if value, ok := incoming[key]; ok && !written[key] && !slices.Contains(shadowing, key) {
			written[key] = true
			result.WriteString(key + "=" + value + "\n")
		}
	}
	// Preserve injected settings in their original order to avoid waking the
	// watcher when nothing changed. Never copy an old auth expression.
	if hasSrc {
		for key, line := range agentserver.DotenvLines(string(previous)) {
			if key == mdaChannelAPIURLEnv {
				result.WriteString(loopbackLine)
				loopbackLine = ""
				continue
			}
			value, present := staged[key]
			if !present || strings.ContainsAny(line, "\r$") {
				continue
			}
			if _, supplied := incoming[key]; supplied && !(key == langsmithProjectEnv && preserveGenerated) {
				continue
			}
			if strings.HasPrefix(key, "MDA_") || (key == langsmithProjectEnv && preserveGenerated) || isShellMirroredEnvEntry(key, value) {
				result.WriteString(line + "\n")
			}
		}
	}
	result.WriteString(loopbackLine)
	if result.String() == string(previous) {
		return nil
	}
	if err := os.WriteFile(dst, []byte(result.String()), 0o600); err != nil {
		return fmt.Errorf("failed to write %s: %w", dst, err)
	}
	return nil
}

// ensureDevLangsmithEnv fills omitted LangSmith settings in the staged env
// from the process environment: the shell wins over the project `.env`, as
// everywhere else in the CLI.
func ensureDevLangsmithEnv(warn io.Writer, projectEnv, outDir string) error {
	staged := filepath.Join(outDir, ".env")
	// Compare against the project file, not the staged copy: the staged one
	// also holds values the CLI wrote itself (e.g. LANGSMITH_PROJECT).
	env := Env{File: ParseEnvFileCredentials(projectEnv), Warn: warn}
	for _, key := range devLangsmithStagedEnvKeys {
		// setEnvKey no-ops on an unchanged value, so restages do not wake
		// LangGraph's `.env` watcher.
		if value, ok := processEnvValue(key); ok {
			env.WarnIfShellShadowsFile(key, value)
			if err := setEnvKey(staged, key, value); err != nil {
				return err
			}
		}
	}
	return nil
}

// devNeedsAPIKeyMessage says that the project needs a LANGSMITH_API_KEY the
// dev server will not have.
func devNeedsAPIKeyMessage() string {
	return fmt.Sprintf("This project now needs %s (sandbox or user-scoped features), but none is "+
		"available, so sandbox requests will fail. Add %s to .env (the server "+
		"restarts automatically).", APIKeyEnv, APIKeyEnv)
}

// warnIfDevLangsmithAPIKeyMissing says so when a project needs a key (a
// just-added sandbox, say) and the server has none: its sandbox calls would
// otherwise hang without credentials.
func warnIfDevLangsmithAPIKeyMissing(out io.Writer, outDir string, needsAPIKey bool) {
	if !needsAPIKey || devLangsmithAPIKeyAvailable(outDir) {
		return
	}
	logWarning(out, devNeedsAPIKeyMessage())
}

// devClient is a LangSmith client for the installation env names, signed with
// the API key the dev server itself uses.
func devClient(env map[string]string, endpoints *Endpoints, apiKey, workspaceID string) (*Client, error) {
	resolved := ResolveEndpoints(Env{File: env, Warn: io.Discard}, CLIAuth{}, "")
	if endpoints != nil {
		resolved = *endpoints
	}
	credentials := Credentials{
		Options: client.Options{APIKey: apiKey},
		Source:  CredentialSource{Kind: SourceProcessEnv},
	}
	return NewClient(resolved.HostURL, resolved.PlatformAPIURL, credentials, workspaceID)
}

// verifyStagedLangsmithAPIKey checks the key the dev server will use, failing
// as VerifyAPIKey does when LangSmith refuses it. No key is not an error
// here: the caller decides whether one is required.
func verifyStagedLangsmithAPIKey(ctx context.Context, projectEnv, outDir string) error {
	staged := ParseEnvFileCredentials(filepath.Join(outDir, ".env"))
	key, ok := stagedAPIKey(staged)
	if !ok {
		return nil
	}
	envVars := ParseEnvFileCredentials(projectEnv)
	source := CredentialSource{Kind: SourceProcessEnv}
	if fileKey, inFile := envFileValue(envVars, APIKeyEnv); inFile && fileKey == key {
		source = CredentialSource{Kind: SourceEnvFile, EnvPath: projectEnv}
	}
	workspaceID, err := projectauth.ResolveWorkspaceID(Env{File: envVars, Warn: io.Discard}, CLIAuth{}, "", false, "", "")
	if err != nil {
		return err
	}
	c, err := devClient(envVars, nil, key, workspaceID)
	if err != nil {
		return err
	}
	_, err = VerifyAPIKey(ctx, c, source, workspaceID)
	return err
}

// ensureDevWorkspaceConnections verifies declared connector connections exist
// in the workspace before dev starts.
func ensureDevWorkspaceConnections(ctx context.Context, term *Terminal, outDir string, requirements ConnectorRequirements) error {
	if len(ReferencedConnectionSlugs(requirements)) == 0 {
		return nil
	}
	env := ParseEnvFileCredentials(filepath.Join(outDir, ".env"))
	workspaceID, err := projectauth.ResolveWorkspaceID(Env{File: env, Warn: io.Discard}, CLIAuth{}, "", false, "",
		". Set LANGSMITH_WORKSPACE_ID in .env (or export it)")
	if err != nil {
		return err
	}
	apiKey, ok := stagedAPIKey(env)
	if !ok {
		return exitcode.WithCode(fmt.Errorf(
			"This project declares connector connections, so `mda dev` needs "+
				"%s to verify they exist in the workspace. Add the key to "+
				".env (or export it), then run `mda dev` again.", APIKeyEnv), exitcode.Auth)
	}
	c, err := devClient(env, nil, apiKey, workspaceID)
	if err != nil {
		return err
	}
	// `mda dev` does not load channels, so names under mda/ get the generic
	// wording.
	return ensureWorkspaceConnections(ctx, term, c, workspaceID, requirements, ChannelRequirements{}, nil)
}

func connectorsNeedDeveloperPrincipal(requirements ConnectorRequirements) bool {
	if len(UserConnectionsFromConnectorRequirements(requirements)) > 0 {
		return true
	}
	for _, manifest := range requirements {
		var value any
		switch fields := manifest.(type) {
		case map[string]any:
			value = fields["needsDeveloperPrincipal"]
		case *OrderedObject:
			value, _ = fields.Get("needsDeveloperPrincipal")
		}
		if needed, ok := value.(bool); ok && needed {
			return true
		}
	}
	return false
}

// DeveloperPrincipal is the Agent Auth principal `mda dev` acts as for
// user-owned connections and user memory.
type DeveloperPrincipal struct {
	PrincipalID string
	WorkspaceID string
}

func devJSONField(value any, key string) (any, bool) {
	switch fields := value.(type) {
	case map[string]any:
		field, ok := fields[key]
		return field, ok
	case *OrderedObject:
		return fields.Get(key)
	}
	return nil, false
}

func devJSONString(value any, key string) (string, bool) {
	field, _ := devJSONField(value, key)
	text, _ := field.(string)
	text = strings.TrimSpace(text)
	return text, text != ""
}

// ResolveDeveloperPrincipal resolves the personal LangSmith API-key owner to
// a separate `mda dev` principal.
func (c *Client) ResolveDeveloperPrincipal(ctx context.Context) (DeveloperPrincipal, error) {
	base, err := c.PublicPlatformBase()
	if err != nil {
		return DeveloperPrincipal{}, err
	}
	auth, err := c.Request(ctx, base, http.MethodGet, c.PlatformAuthPath(), nil, nil)
	if err != nil {
		return DeveloperPrincipal{}, fmt.Errorf("LangSmith could not identify the API key owner: %w", err)
	}
	subject, ok := devJSONString(auth, "ls_user_id")
	if !ok {
		return DeveloperPrincipal{}, errors.New(
			"user memory, user-owned connections, and managed tools in `mda dev` require " +
				"a LangSmith Personal Access Token (PAT). Replace the configured " +
				"LANGSMITH_API_KEY with a PAT from LangSmith Settings > API Keys > Personal.")
	}
	workspaceID, ok := devJSONString(auth, "tenant_id")
	if !ok {
		return DeveloperPrincipal{}, errors.New("LangSmith auth response missing tenant_id")
	}
	payload := orderedObjectOf(
		"provider", langsmithDevIdentityProvider,
		"issuer", workspaceID,
		"subject", subject,
	)
	principal, err := c.Request(ctx, base, http.MethodPost, pathAgentAuthPrincipals, nil, payload)
	if err != nil {
		return DeveloperPrincipal{}, fmt.Errorf("Agent Auth could not resolve the signed-in LangSmith developer: %w", err)
	}
	row, _ := devJSONField(principal, "principal")
	principalID, ok := devJSONString(row, "id")
	if !ok {
		return DeveloperPrincipal{}, errors.New("Agent Auth principal response missing principal.id")
	}
	return DeveloperPrincipal{PrincipalID: principalID, WorkspaceID: workspaceID}, nil
}

func ensureDevDeveloperPrincipal(ctx context.Context, outDir string, needed bool) error {
	if !needed {
		return nil
	}
	staged := filepath.Join(outDir, ".env")
	env := ParseEnvFileCredentials(staged)
	apiKey, ok := stagedAPIKey(env)
	if !ok {
		return exitcode.WithCode(errors.New(
			"user-owned connections, managed tools, and user memory require LANGSMITH_API_KEY under `mda dev`"),
			exitcode.Auth)
	}
	workspaceID, _ := envFileValue(env, WorkspaceIDEnv)
	c, err := devClient(env, nil, apiKey, workspaceID)
	if err != nil {
		return err
	}
	developer, err := c.ResolveDeveloperPrincipal(ctx)
	if err != nil {
		return err
	}
	if err := setEnvKey(staged, WorkspaceIDEnv, developer.WorkspaceID); err != nil {
		return err
	}
	return setEnvKey(staged, mdaAgentAuthPrincipalIDEnv, developer.PrincipalID)
}

// ensureDevTracingProject traces local runs to the agent's LOCAL environment
// project in Agent platform workspaces, else to `<agent>-local`. Only startup
// (recheck) revisits a generated project.
func ensureDevTracingProject(ctx context.Context, outDir, assistantID string, recheck bool) error {
	return ensureDevTracingDestination(outDir, assistantID, recheck, func(env map[string]string, assistantID string) (string, bool) {
		return devLocalEnvironmentProject(ctx, env, assistantID)
	})
}

func ensureDevTracingDestination(outDir, assistantID string, recheck bool, localEnvironmentProject func(map[string]string, string) (string, bool)) error {
	staged := filepath.Join(outDir, ".env")
	env := ParseEnvFile(staged)
	if _, ok := envFileValue(env, agentIDEnv); ok {
		if err := setEnvKey(staged, agentEnvironmentEnv, "local"); err != nil {
			return err
		}
		for _, key := range []string{langsmithProjectEnv, langchainProjectEnv, mdaDevTracingProjectEnv} {
			if err := removeEnvKey(staged, key); err != nil {
				return err
			}
		}
		return nil
	}
	if err := removeEnvKey(staged, agentEnvironmentEnv); err != nil {
		return err
	}
	current, hasCurrent := envFileValue(env, langsmithProjectEnv)
	if _, ok := envFileValue(env, langchainProjectEnv); ok {
		return nil
	}
	if hasCurrent && (!recheck || !isGeneratedTracingProject(env, assistantID, current)) {
		return nil
	}
	project, ok := localEnvironmentProject(ParseEnvFileCredentials(staged), assistantID)
	if !ok {
		project = current
		if !hasCurrent {
			project = assistantID + "-local"
		}
	}
	if hasCurrent && current == project {
		return nil
	}
	if err := setEnvKey(staged, mdaDevTracingProjectEnv, project); err != nil {
		return err
	}
	return setEnvKey(staged, langsmithProjectEnv, project)
}

// isGeneratedTracingProject reports whether project is one `mda dev` picked
// rather than the developer.
func isGeneratedTracingProject(env map[string]string, assistantID, project string) bool {
	project = strings.TrimSpace(project)
	if project == assistantID+"-local" {
		return true
	}
	picked, ok := env[mdaDevTracingProjectEnv]
	return ok && strings.TrimSpace(picked) == project
}

func devLocalEnvironmentProject(ctx context.Context, env map[string]string, assistantID string) (string, bool) {
	if ValidateAgentID(assistantID) != nil {
		return "", false
	}
	apiKey, ok := stagedAPIKey(env)
	if !ok {
		return "", false
	}
	workspaceID, _ := envFileValue(env, WorkspaceIDEnv)
	c, err := devClient(env, nil, apiKey, workspaceID)
	if err != nil || !c.AgentPlatformReady(ctx) {
		return "", false
	}
	project, err := c.LocalEnvironmentProject(ctx, assistantID)
	return project, err == nil
}

// devLoopbackAPIURL keeps trusted ingress on this server even when the public
// URL is a tunnel.
func devLoopbackAPIURL(localAPIURL string, staged map[string]string, processEnv func(string) (string, bool)) string {
	for _, key := range []string{mdaChannelAPIURLEnv, "LANGGRAPH_API_URL"} {
		if value, ok := processEnv(key); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
		if value := staged[key]; strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return localAPIURL
}

// ensureDevLoopbackAPIURL stages the loopback URL. Python loads staged values
// over the child environment, so the caller sets both copies.
func ensureDevLoopbackAPIURL(outDir, localAPIURL string) (string, error) {
	stagedPath := filepath.Join(outDir, ".env")
	url := devLoopbackAPIURL(localAPIURL, ParseEnvFile(stagedPath), processEnvLookup)
	return url, setEnvKey(stagedPath, mdaChannelAPIURLEnv, url)
}

// ensureDevPublicAPIURL makes sure the staged build `.env` has
// MDA_PUBLIC_API_URL for local HTTP routes.
//
// Deploy injects the real Agent Server URL; locally the LangGraph dev server
// is the mount point for `/channels/*` and `/connectors/*`. When unset it is
// `http://localhost:<port>` from --port / --hostname (default port 2024). It
// is written only to the staged `.env`, so deploy does not pick up a loopback
// URL. It reports whether a value was injected.
func ensureDevPublicAPIURL(outDir string, opts DevOptions) (bool, error) {
	staged := filepath.Join(outDir, ".env")
	env := ParseEnvFile(staged)
	fromProcess, inProcess := processEnvValue(mdaPublicAPIURLEnv)
	if _, inStaged := envFileValue(env, mdaPublicAPIURLEnv); inStaged || inProcess {
		if inProcess && env[mdaPublicAPIURLEnv] != fromProcess {
			if err := setEnvKey(staged, mdaPublicAPIURLEnv, fromProcess); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	return true, setEnvKey(staged, mdaPublicAPIURLEnv, localDevPublicAPIURL(opts))
}

// ensureDevHandoffSecret makes sure the build has a local credential for
// managed loopback handoffs.
//
// It is generated once per staged `.env` and an existing value is left alone:
// rotating on every watch rebuild would rewrite `.env` and force extra
// LangGraph restarts.
func ensureDevHandoffSecret(outDir string) error {
	staged := filepath.Join(outDir, ".env")
	if _, ok := envFileValue(ParseEnvFile(staged), mdaHandoffSecretEnv); ok {
		return nil
	}
	secret, err := randomHandoffSecret()
	if err != nil {
		return err
	}
	return setEnvKey(staged, mdaHandoffSecretEnv, secret)
}

// ensureDevIngressSecret makes sure the staged build has a trusted credential
// for managed loopback calls.
//
// The server-only LangSmith API key is preferred when the server has one.
// When it is absent, the legacy ingress secret is injected so backend auth and
// credential-free local projects remain compatible. The secret is random per
// staged env, never a repository constant: `mda dev` can expose the server
// through MDA_PUBLIC_API_URL, so a forgeable default would let anyone
// impersonate trusted-backend callers. It reports whether a fresh local secret
// was injected.
func ensureDevIngressSecret(outDir string) (bool, error) {
	ingress, hasIngress := os.LookupEnv(IngressSecretEnv)
	apiKey, hasAPIKey := os.LookupEnv(APIKeyEnv)
	return ensureDevIngressSecretWithProcessEnv(outDir, ingress, hasIngress, apiKey, hasAPIKey)
}

func ensureDevIngressSecretWithProcessEnv(outDir, processIngressSecret string, hasIngressSecret bool, processAPIKey string, hasAPIKey bool) (bool, error) {
	staged := filepath.Join(outDir, ".env")
	env := ParseEnvFile(staged)
	processIngressSecret = strings.TrimSpace(processIngressSecret)
	if strings.TrimSpace(env[IngressSecretEnv]) != "" || (hasIngressSecret && processIngressSecret != "") {
		// Process env wins for this shell; mirror it into the staged file so
		// the LangGraph worker (which loads `.mda/dev/.env`) sees the same
		// value.
		if hasIngressSecret && processIngressSecret != "" && env[IngressSecretEnv] != processIngressSecret {
			if err := setEnvKey(staged, IngressSecretEnv, processIngressSecret); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	if strings.TrimSpace(env[APIKeyEnv]) != "" || (hasAPIKey && strings.TrimSpace(processAPIKey) != "") {
		return false, nil
	}
	secret, err := randomHandoffSecret()
	if err != nil {
		return false, err
	}
	return true, setEnvKey(staged, IngressSecretEnv, secret)
}

// ensureDevAssistantID writes MDA_ASSISTANT_ID into the staged `.env` so
// Slack/GitHub channel ingress invokes the compiled graph id (not the "agent"
// fallback).
func ensureDevAssistantID(project *Project, outDir string) error {
	assistantID, err := AgentAssistantID(project)
	if err != nil {
		return err
	}
	return setEnvKey(filepath.Join(outDir, ".env"), mdaAssistantIDEnv, assistantID)
}

// sandboxLangSmith is the LangSmith `mda dev` bakes sandbox recipes in,
// resolved as the runtime's resolve_sandbox_* helpers resolve it.
type sandboxLangSmith struct {
	// platformAPIURL is the platform API root, without `/v2/sandboxes`.
	platformAPIURL string
	apiKey         string
	workspaceID    string
}

func resolveSandboxLangSmith(env map[string]string) sandboxLangSmith {
	get := func(key string) string {
		if value, ok := processEnvValue(key); ok {
			return value
		}
		value, _ := envFileValue(env, key)
		return value
	}
	resolved := sandboxLangSmith{apiKey: get(sandboxAPIKeyEnv), workspaceID: get(sandboxWorkspaceIDEnv)}
	if url := get(sandboxEndpointEnv); url != "" {
		resolved.platformAPIURL = projectauth.SandboxPlatformAPIURL(url)
	}
	return resolved
}

// workspace is LANGSMITH_SANDBOX_WORKSPACE_ID when set. Once another
// LangSmith or key is named, LANGSMITH_WORKSPACE_ID names no workspace there,
// so the key's own is used; otherwise the deployment's.
func (s sandboxLangSmith) workspace(env map[string]string) string {
	if s.workspaceID != "" {
		return s.workspaceID
	}
	if s.platformAPIURL != "" || s.apiKey != "" {
		return ""
	}
	workspaceID, _ := envFileValue(env, WorkspaceIDEnv)
	return workspaceID
}

// ensureDevSandboxRecipe bakes (or reuses) the sandbox recipe for local
// LangSmith sandboxes.
//
// Only projects with `setup.sh` or an explicit bake base need a recipe.
// Without a key it fails closed: there is no Docker fallback on this path.
//
// profile is non-nil when this process and the dev server run on a langsmith
// profile's credentials (applyDevCredentials). Those are not sent to a
// LANGSMITH_SANDBOX_ENDPOINT only the env file chose, here or by the server,
// so that fails before the endpoint is staged or asked anything.
func ensureDevSandboxRecipe(ctx context.Context, out io.Writer, project *Project, projectEnv, outDir, assistantID string, profile *projectauth.ProfileCredentialsScope) error {
	staged := filepath.Join(outDir, ".env")
	spec, err := recipeSpecFromProject(project, outDir)
	if err != nil {
		return err
	}
	if spec == nil {
		uses, err := ProjectUsesSandbox(project)
		if err != nil {
			return err
		}
		if !uses {
			if err := removeEnvKey(staged, mdaSandboxAPIEndpointEnv); err != nil {
				return err
			}
			return removeEnvKey(staged, mdaSandboxRecipeSnapshotEnv)
		}
	}

	env := ParseEnvFileCredentials(staged)
	sandbox := resolveSandboxLangSmith(env)
	if fileEndpoint, inFile := envFileValue(env, sandboxEndpointEnv); inFile {
		_, inShell := processEnvValue(sandboxEndpointEnv)
		if err := profile.CheckSandboxEndpoint(fileEndpoint, !inShell, sandbox.apiKey != ""); err != nil {
			return err
		}
	}
	endpoints := ResolveEndpoints(Env{File: env, Warn: io.Discard}, CLIAuth{}, "")
	if sandbox.platformAPIURL != "" {
		endpoints = Endpoints{HostURL: sandbox.platformAPIURL, PlatformAPIURL: sandbox.platformAPIURL}
	}
	sandboxEndpoint, ok := sandboxAPIEndpoint(endpoints.PlatformAPIURL)
	if !ok {
		return errors.New("resolved LangSmith platform API URL is empty")
	}
	if err := setEnvKey(staged, mdaSandboxAPIEndpointEnv, sandboxEndpoint); err != nil {
		return err
	}
	if spec == nil {
		return removeEnvKey(staged, mdaSandboxRecipeSnapshotEnv)
	}

	apiKey := sandbox.apiKey
	if apiKey == "" {
		apiKey, _ = stagedAPIKey(env)
	}
	if apiKey == "" {
		return exitcode.WithCode(fmt.Errorf(
			"This project declares a sandbox recipe, so `mda dev` needs %s to bake "+
				"it. Add the key to .env (or export it), then run `mda dev` again.", APIKeyEnv), exitcode.Auth)
	}

	deployment := devDeploymentName(apiKey, project, assistantID)
	c, err := devClient(env, &endpoints, apiKey, sandbox.workspace(env))
	if err != nil {
		return err
	}
	// The staged file can contain values expanded or injected for local use.
	// Only forward secrets supplied by the original project env file.
	bakeEnv := CredentialEnv(projectEnv, nil, out)
	if bakeEnv.Unresolved[WorkspaceIDEnv] && strings.TrimSpace(os.Getenv(WorkspaceIDEnv)) != "" {
		delete(bakeEnv.File, WorkspaceIDEnv)
		delete(bakeEnv.Unresolved, WorkspaceIDEnv)
	}
	if err := validateUploadSecrets(bakeEnv); err != nil {
		return err
	}
	outcome, registryPasswordEnv, err := bakeSandboxRecipeStep(ctx, out, c, deployment, bakeEnv.File, spec)
	if err != nil {
		return err
	}
	if err := setEnvKey(staged, mdaDeploymentNameEnv, deployment); err != nil {
		return err
	}
	if err := setEnvKey(staged, mdaSandboxRecipeSnapshotEnv, outcome.RecipeReference); err != nil {
		return err
	}
	cleanup, err := deleteStaleRecipeSnapshots(ctx, c, deployment, outcome.RecipeName)
	if err != nil {
		logWarning(out, fmt.Sprintf(
			"Sandbox recipe is ready, but stale mda dev snapshots could not be cleaned up: %v", err))
	} else if note, ok := cleanup.InUseNote(); ok {
		logInfo(out, note)
	}
	// Registry credentials are bake-only; the local Agent Server does not need
	// the pull token after Host has stored it.
	if registryPasswordEnv != "" {
		return removeEnvKey(staged, registryPasswordEnv)
	}
	return nil
}
