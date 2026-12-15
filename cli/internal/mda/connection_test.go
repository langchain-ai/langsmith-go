package mda

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func strPtr(value string) *string { return &value }

func TestSequencesRenderLikeTheMDACommandLine(t *testing.T) {
	plain, err := renderSequence([]SequenceItem{
		Section("OAuth connection created", "github", "Scopes: none"),
		Section("No scopes registered", "Most providers reject that."),
	}, true, false)
	if err != nil {
		t.Fatal(err)
	}
	want := "\n◇  OAuth connection created\n│  github\n│  Scopes: none\n│  \n◇  No scopes registered\n└  Most providers reject that.\n\n"
	if plain != want {
		t.Errorf("sequence = %q, want %q", plain, want)
	}
	colored, err := renderSequence(connectionKeptItems("x"), false, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := "\x1b[32m◇\x1b[0m  \x1b[37mConnection kept\x1b[0m\n\x1b[38;5;8m└\x1b[0m  \x1b[38;5;8mx\x1b[0m\n\n"; colored != want {
		t.Errorf("colored sequence = %q, want %q", colored, want)
	}
	if _, err := renderSequence(nil, true, false); err == nil {
		t.Error("an empty sequence rendered")
	}
}

func TestCatalogLookupAndJSONShape(t *testing.T) {
	github, ok := FindOAuthService(" GitHub ")
	if !ok || github.Service != "github" {
		t.Fatalf("FindOAuthService = %+v, %v", github, ok)
	}
	if _, ok := FindOAuthService("nope"); ok {
		t.Error("found an unknown service")
	}
	raw, err := marshalJSON(github)
	if err != nil {
		t.Fatal(err)
	}
	// Field order is the mda command line's.
	if !strings.HasPrefix(string(raw), `{"service":"github","display_name":"GitHub","authorization_url":`) {
		t.Errorf("catalog JSON = %s", raw)
	}
	seen := map[string]bool{}
	for _, service := range oauthServices {
		if seen[service.Service] {
			t.Errorf("duplicate catalog service %q", service.Service)
		}
		seen[service.Service] = true
		if service.AuthorizationURL == "" || service.TokenURL == "" || service.TokenEndpointAuthMethod == "" {
			t.Errorf("catalog service %q is incomplete", service.Service)
		}
	}
}

func TestResolveIntent(t *testing.T) {
	cases := []struct {
		oauth OAuthCreateOptions
		value ValueSource
		piped bool
		want  createIntent
	}{
		{OAuthCreateOptions{}, ValueSource{}, false, intentInferMCP},
		{OAuthCreateOptions{}, ValueSource{}, true, intentSecret},
		{OAuthCreateOptions{}, ValueSource{FromEnv: "A"}, false, intentSecret},
		{OAuthCreateOptions{Service: strPtr("github")}, ValueSource{FromEnv: "A"}, true, intentOAuth},
		{OAuthCreateOptions{Scopes: []string{"read"}}, ValueSource{}, false, intentOAuth},
		{OAuthCreateOptions{TokenRequestHeaders: []string{"a=b"}}, ValueSource{}, false, intentOAuth},
	}
	for _, tc := range cases {
		if got := resolveIntent(tc.oauth, tc.value, tc.piped); got != tc.want {
			t.Errorf("resolveIntent(%+v, %+v, %v) = %v, want %v", tc.oauth, tc.value, tc.piped, got, tc.want)
		}
	}
}

func TestOwnerPolicyFromManifestAndKind(t *testing.T) {
	agent, user := OwnerAgent, OwnerUser
	cases := []struct {
		name      string
		manifest  *ConnectionOwnerPolicy
		oauth     bool
		authorize bool
		grant     oauthGrantType
		want      ConnectionOwnerPolicy
		wantErr   string
	}{
		{"secret", nil, false, false, grantAuthorizationCode, OwnerAgent, ""},
		{"oauth", nil, true, false, grantAuthorizationCode, OwnerUser, ""},
		{"oauth authorize defaults to user", nil, true, true, grantAuthorizationCode, OwnerUser, ""},
		{"oauth authorize keeps the declared owner", &agent, true, true, grantAuthorizationCode, OwnerAgent, ""},
		{"client credentials", nil, true, false, grantClientCredentials, OwnerAgent, ""},
		{"client credentials declared user", &user, true, false, grantClientCredentials, "", "OAuth client credentials connections are agent-owned."},
		{"oauth declared agent", &agent, true, false, grantAuthorizationCode, "", "OAuth connections are user-owned."},
		{"secret declared user", &user, false, false, grantAuthorizationCode, "", "Fixed secrets are agent-owned."},
	}
	for _, tc := range cases {
		got, err := resolveOwnerFromManifestAndKind(tc.manifest, tc.oauth, tc.authorize, tc.grant)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%s: error = %v, want %q", tc.name, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("%s: owner = %q, %v, want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestResolveOAuthEndpoints(t *testing.T) {
	// A catalog service supplies endpoints, scopes and its auth method.
	resolved, err := resolveOAuthEndpoints(OAuthCreateOptions{Service: strPtr("patreon")})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.service != "patreon" || resolved.tokenEndpointAuthMethod != authMethodPost ||
		!reflect.DeepEqual(resolved.scopes, []string{"identity", "identity[email]"}) ||
		!reflect.DeepEqual(resolved.allowedScopes, resolved.scopes) || *resolved.authorizeURL != "https://www.patreon.com/oauth2/authorize" {
		t.Errorf("patreon = %+v", resolved)
	}

	// Flags replace the catalog's scopes, and extra params land after its own.
	resolved, err = resolveOAuthEndpoints(OAuthCreateOptions{
		Service:             strPtr("reddit"),
		Scopes:              []string{"read"},
		AllowedScopes:       []string{"read", "submit"},
		AuthorizationParams: []string{"duration=temporary", " extra = v=1"},
		AuthMethod:          strPtr("none"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(resolved.scopes, []string{"read"}) || !reflect.DeepEqual(resolved.allowedScopes, []string{"read", "submit"}) || !resolved.isPublicClient() {
		t.Errorf("reddit = %+v", resolved)
	}
	if raw, _ := json.Marshal(resolved.authorizationParams); string(raw) != `{"duration":"temporary","extra":" v=1"}` {
		t.Errorf("authorization params = %s", raw)
	}

	// Client credentials has no authorization step.
	resolved, err = resolveOAuthEndpoints(OAuthCreateOptions{Service: strPtr("reddit"), GrantType: strPtr("client_credentials")})
	if err != nil {
		t.Fatal(err)
	}
	if resolved.authorizeURL != nil || resolved.authorizationParams.len() != 0 || len(resolved.scopes) != 0 || resolved.tokenURL == nil {
		t.Errorf("client credentials = %+v", resolved)
	}

	// Manual endpoints win over nothing; there is no service to name.
	resolved, err = resolveOAuthEndpoints(OAuthCreateOptions{AuthorizeURL: strPtr("https://a/authorize"), TokenURL: strPtr("https://a/token")})
	if err != nil || resolved.service != "" || resolved.tokenEndpointAuthMethod != DefaultAuthMethod || *resolved.tokenURL != "https://a/token" {
		t.Errorf("manual = %+v, %v", resolved, err)
	}

	for want, options := range map[string]OAuthCreateOptions{
		"'nope' is not a known OAuth service. Supported: ":       {Service: strPtr("nope")},
		"--scope write, admin is not in --allowed-scope":         {Scopes: []string{"read", "write", "admin"}, AllowedScopes: []string{"read"}},
		"unsupported OAuth grant type 'implicit'":                {GrantType: strPtr("implicit")},
		"--authorization-param takes KEY=VALUE, but got 'bare'":  {AuthorizationParams: []string{"bare"}},
		"--authorization-param needs a key before the '=', but ": {AuthorizationParams: []string{" =v"}},
	} {
		if _, err := resolveOAuthEndpoints(options); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want %q", err, want)
		}
	}
}

func TestTokenParamsAndHeaders(t *testing.T) {
	params, err := parseTokenParams([]string{"audience=https://api", "resource=x"})
	if err != nil {
		t.Fatal(err)
	}
	if raw, _ := json.Marshal(params); string(raw) != `{"audience":"https://api","resource":"x"}` {
		t.Errorf("token params = %s", raw)
	}
	for _, reserved := range []string{"grant_type=x", "Client_ID=x", "client_secret=x", "SCOPE=x"} {
		if _, err := parseTokenParams([]string{reserved}); err == nil || !strings.Contains(err.Error(), "cannot set reserved OAuth parameter") {
			t.Errorf("%s: error = %v", reserved, err)
		}
	}

	headers, err := parseTokenRequestHeaders([]string{"X-Api-Version=2", " Authorization =Bearer a=b"})
	if err != nil {
		t.Fatal(err)
	}
	if value, _ := headers.get("Authorization"); value != "Bearer a=b" || headers.len() != 2 {
		t.Errorf("headers = %+v", headers)
	}
	// A malformed header may itself be a secret: the error never repeats it.
	for _, bad := range []string{"sk-live-secret", "=sk-live-secret", "Host=sk-live-secret", "content-TYPE=sk-live-secret"} {
		_, err := parseTokenRequestHeaders([]string{bad})
		if err == nil || strings.Contains(err.Error(), "sk-live-secret") {
			t.Errorf("%s: error = %v", bad, err)
		}
	}
}

func TestNormalizeMCPServerURL(t *testing.T) {
	for raw, want := range map[string]string{
		"mcp.acme.com/mcp":              "https://mcp.acme.com/mcp",
		" https://MCP.Acme.com ":        "https://mcp.acme.com/",
		"http://localhost:8080/mcp?x=1": "http://localhost:8080/mcp?x=1",
	} {
		if got, err := normalizeMCPServerURL(raw); err != nil || got != want {
			t.Errorf("normalizeMCPServerURL(%q) = %q, %v, want %q", raw, got, err, want)
		}
	}
	for raw, want := range map[string]string{
		"  ":                           "--mcp needs an MCP server URL",
		"ftp://mcp.acme.com":           "--mcp only accepts http or https URLs, not ftp.",
		"https://user:pw@mcp.acme.com": "--mcp URLs cannot include a username or password.",
		"http://[::1/mcp":              "is not a valid MCP server URL.",
	} {
		_, err := normalizeMCPServerURL(raw)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("normalizeMCPServerURL(%q) error = %v, want %q", raw, err, want)
		}
		if err != nil && strings.Contains(err.Error(), "pw@") {
			t.Errorf("error repeats the password: %v", err)
		}
	}
}

func TestPrivateMCPAddressesAreRefusedUnlessLangSmithIsLocalToo(t *testing.T) {
	private := []string{
		"http://localhost:3000/mcp", "http://api.localhost/mcp", "http://127.0.0.1/mcp", "http://10.1.2.3/mcp",
		"http://172.16.0.1/mcp", "http://192.168.1.1/mcp", "http://169.254.1.1/mcp", "http://0.0.0.0/mcp",
		"http://[::1]/mcp", "http://[fd00::1]/mcp", "http://[fe80::1]/mcp", "http://[::ffff:10.0.0.1]/mcp",
	}
	for _, address := range private {
		if !isPrivateAddress(address) {
			t.Errorf("%s should be private", address)
		}
		err := rejectMCPAddressLangSmithCannotReach(address, "https://api.host.langchain.com")
		if err == nil || !strings.Contains(err.Error(), "Make sure the MCP server is available on the public internet.") {
			t.Errorf("%s: error = %v", address, err)
		}
		if err := rejectMCPAddressLangSmithCannotReach(address, "http://localhost:8300"); err != nil {
			t.Errorf("%s with a local LangSmith: %v", address, err)
		}
	}
	for _, address := range []string{"https://mcp.notion.com/mcp", "http://8.8.8.8/mcp", "http://172.32.0.1/mcp", "http://[2001:db8::1]/mcp", "https://internal.corp/mcp"} {
		if isPrivateAddress(address) {
			t.Errorf("%s should be public", address)
		}
	}
}

func TestMCPDiscoveryErrors(t *testing.T) {
	if classifyMCPProbe(0) != mcpUnreachable || classifyMCPProbe(404) != mcpNotFound || classifyMCPProbe(401) != mcpResponded || classifyMCPProbe(200) != mcpResponded {
		t.Error("probe classification")
	}
	for probe, want := range map[mcpProbe]string{
		mcpUnreachable: "did not answer when mda checked it from this machine",
		mcpNotFound:    "answered 404, so that host serves no MCP endpoint at that path.",
		mcpResponded:   "does not support CIMD or OAuth Dynamic Client Registration",
	} {
		if err := mcpDiscoveryError(probe, "slug", "https://mcp.example.com/mcp"); !strings.Contains(err.Error(), want) {
			t.Errorf("probe %d: %v", probe, err)
		}
	}
	for detail, want := range map[string]bool{
		"missing registration_endpoint":      true,
		"Dynamic Client Registration failed": true,
		"server does not support DCR":        true,
		"DCR failed":                         false,
		"CIMD rejected":                      true,
		"oauth discovery failed":             true,
		"internal error":                     false,
	} {
		if got := dcrUnsupportedDetail(detail); got != want {
			t.Errorf("dcrUnsupportedDetail(%q) = %v", detail, got)
		}
	}
	if !mcpDCRUnsupported(&APIError{Status: 422}) || mcpDCRUnsupported(&APIError{Status: 500, Detail: "boom"}) || !mcpDCRUnsupported(&APIError{Status: 502, Detail: "no registration_endpoint"}) {
		t.Error("mcpDCRUnsupported")
	}

	// A discovery failure is explained from what the server itself answers.
	old := probeMCPServer
	t.Cleanup(func() { probeMCPServer = old })
	probeMCPServer = func(context.Context, string) mcpProbe { return mcpNotFound }
	err := explainMCPDCR(&APIError{Status: 400, Detail: "bad"}, "slug", "https://mcp.example.com/mcp")
	if !strings.Contains(err.Error(), "answered 404") {
		t.Errorf("explainMCPDCR = %v", err)
	}
	// A conflict is about the slug, not discovery.
	err = explainMCPDCR(&APIError{Status: 409}, "slug", "https://mcp.example.com/mcp")
	if !strings.Contains(err.Error(), "A connection named 'slug' already exists") {
		t.Errorf("explainMCPDCR conflict = %v", err)
	}
}

func TestExplainConnectionError(t *testing.T) {
	conflict := explainConnectionError(&APIError{Status: 409, Detail: "exists"}, "github")
	if conflict.Error() != "A connection named 'github' already exists in this workspace. Delete it with `mda connections delete github` and create again, or pick a different slug." || exitcode.For(conflict) != exitcode.Conflict {
		t.Errorf("conflict = %v (%d)", conflict, exitcode.For(conflict))
	}
	if err := explainConnectionError(&APIError{Status: 409, Detail: "exists"}, ""); !errors.As(err, new(*APIError)) {
		t.Errorf("a conflict with no slug was rewritten: %v", err)
	}
	scoped := explainConnectionError(&APIError{Status: 403, Detail: "ORG_SCOPED_KEY_REQUIRES_WORKSPACE"}, "x")
	if !strings.Contains(scoped.Error(), "Pass --workspace-id, or set LANGSMITH_WORKSPACE_ID.") {
		t.Errorf("org-scoped = %v", scoped)
	}
	other := errors.New("boom")
	if explainConnectionError(other, "x") != other {
		t.Error("an unrelated error was rewritten")
	}
}

func TestPollOAuthSession(t *testing.T) {
	statuses := []string{"pending", "completed"}
	next := func() (string, error) {
		status := statuses[0]
		statuses = statuses[1:]
		return status, nil
	}
	if err := pollOAuthSession("pending", next, signInMessages); err != nil || len(statuses) != 0 {
		t.Errorf("poll = %v, left %v", err, statuses)
	}
	never := func() (string, error) { t.Fatal("polled a finished session"); return "", nil }
	for status, want := range map[string]string{
		"failed":  "Agent account sign-in failed; try again.",
		"expired": "Agent account sign-in expired; run the command again.",
		"odd":     "Agent account sign-in returned an unexpected status: odd.",
	} {
		if err := pollOAuthSession(status, never, signInMessages); err == nil || err.Error() != want {
			t.Errorf("%s: %v", status, err)
		}
	}
	if err := pollOAuthSession("pending", func() (string, error) { return "", errCancelled }, signInMessages); !IsCancellation(err) {
		t.Errorf("cancelled poll = %v", err)
	}
}

func TestAuthorizationFailureRollsTheConnectionBack(t *testing.T) {
	deleted := 0
	remove := func() (bool, error) { deleted++; return true, nil }
	if err := rollbackOnAuthorizationFailure(nil, remove, "x"); err != nil || deleted != 0 {
		t.Errorf("success rolled back: %v, %d", err, deleted)
	}
	failure := errors.New("sign-in failed")
	if err := rollbackOnAuthorizationFailure(failure, remove, "x"); err != failure || deleted != 1 {
		t.Errorf("rollback = %v, %d", err, deleted)
	}
	// Ctrl-C still exits quietly once the connection is gone.
	if err := rollbackOnAuthorizationFailure(errCancelled, remove, "x"); !IsCancellation(err) {
		t.Errorf("cancelled rollback = %v", err)
	}
	stuck := func() (bool, error) { return false, errors.New("503") }
	err := rollbackOnAuthorizationFailure(failure, stuck, "x")
	if err == nil || !strings.Contains(err.Error(), "could not remove the new connection 'x'. Delete it with `mda connections delete x`. Cleanup error: 503: sign-in failed") {
		t.Errorf("failed rollback = %v", err)
	}
	// A cancelled sign-in whose cleanup failed must be reported, not swallowed.
	if err := rollbackOnAuthorizationFailure(errCancelled, stuck, "x"); err == nil || IsCancellation(err) {
		t.Errorf("cancelled, failed rollback = %v", err)
	}

	session, err := startAgentOAuthAuthorization(nil, nil, nil, "x")
	if session != nil || err != nil {
		t.Errorf("no deployment = %v, %v", session, err)
	}
	deleted = 0
	_, err = startAgentOAuthAuthorization(strPtr("dep"), func(string) (OAuthAuthorizationSession, error) {
		return OAuthAuthorizationSession{}, failure
	}, remove, "x")
	if err != failure || deleted != 1 {
		t.Errorf("failed start = %v, %d", err, deleted)
	}
	if err := requireCompletedClientCredentialsSession(OAuthAuthorizationSession{Status: "pending"}); err == nil || err.Error() != "OAuth client credentials token acquisition returned status 'pending'." {
		t.Errorf("client credentials session = %v", err)
	}
}

func TestManagedDeploymentID(t *testing.T) {
	list := func(raw string) any {
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	full := func(raw string) func(string) (any, error) {
		return func(string) (any, error) { return list(raw), nil }
	}
	unread := func(string) (any, error) { t.Fatal("read a deployment the list already described"); return nil, nil }

	if id, err := managedDeploymentID(list(`{"resources":[{"id":"d1","name":"a","is_managed_deep_agent":true}]}`), "a", unread); err != nil || id != "d1" {
		t.Errorf("marked in the list = %q, %v", id, err)
	}
	// List rows are trimmed: no marker means read the deployment.
	if id, err := managedDeploymentID(list(`{"resources":[{"id":"d1","name":"a"}]}`), "a", full(`{"id":"d1","managed_deep_agent":true}`)); err != nil || id != "d1" {
		t.Errorf("marked on the deployment = %q, %v", id, err)
	}
	if id, err := managedDeploymentID(list(`{"resources":[{"id":"d1","name":"a"}]}`), "a", full(`{"id":"d1"}`)); err != nil || id != "d1" {
		t.Errorf("marked nowhere = %q, %v", id, err)
	}
	for want, deployments := range map[string]string{
		"No Agent Server named 'a' exists in this workspace. Deploy it with `mda deploy` first.":           `{"resources":[]}`,
		"An Agent Server named 'a' exists but is not a Managed Deep Agent. Recreate it with `mda deploy`.": `{"resources":[{"id":"d1","name":"a","is_managed_deep_agent":false}]}`,
		"Agent Server 'a' is missing an id": `{"resources":[{"name":"a"}]}`,
	} {
		if _, err := managedDeploymentID(list(deployments), "a", unread); err == nil || err.Error() != want {
			t.Errorf("error = %v, want %q", err, want)
		}
	}

	if id, err := explicitManagedDeploymentID("d1", full(`{"id":"d1"}`)); err != nil || id != "d1" {
		t.Errorf("explicit, unmarked = %q, %v", id, err)
	}
	if _, err := explicitManagedDeploymentID("d1", full(`{"id":"d1","is_managed_deep_agent":false}`)); err == nil || !strings.Contains(err.Error(), "'d1' exists but is not a Managed Deep Agent") {
		t.Errorf("explicit, unmanaged = %v", err)
	}
	if _, err := explicitManagedDeploymentID("d1", func(string) (any, error) { return nil, errors.New("404") }); err == nil || err.Error() != "failed to read the target Agent Server: 404" {
		t.Errorf("explicit, unreadable = %v", err)
	}
}

func TestDeleteConfirmation(t *testing.T) {
	oauthID := "p"
	for want, connection := range map[string]ConnectionSummary{
		"Delete 'k'? The secret value cannot be recovered.":               {Slug: "k", Kind: "secret"},
		"Delete OAuth connection 'k'? Linked grants will stop resolving.": {Slug: "k", Kind: "OAuth2", OAuthProviderID: &oauthID},
		"Delete connection 'k'?":                                          {Slug: "k", Kind: "other"},
	} {
		if got := deleteConfirmPrompt(connection); got != want {
			t.Errorf("prompt = %q, want %q", got, want)
		}
	}

	connection := ConnectionSummary{Slug: "k", Kind: "secret"}
	if ok, err := confirmDelete(connection, true, &Terminal{}); !ok || err != nil {
		t.Errorf("--yes = %v, %v", ok, err)
	}
	if _, err := confirmDelete(connection, false, &Terminal{Stdin: strings.NewReader("y\n")}); err == nil || err.Error() != "Refusing to delete 'k' without confirmation. Re-run with --yes." {
		t.Errorf("no terminal = %v", err)
	}
	for answer, want := range map[string]bool{"y\n": true, "YES\n": true, "n\n": false, "\n": false, "maybe\n": false} {
		var prompt bytes.Buffer
		ok, err := confirmDelete(connection, false, &Terminal{Stdin: strings.NewReader(answer), Stderr: &prompt, StdinIsTerminal: true})
		if err != nil || ok != want {
			t.Errorf("answer %q = %v, %v", answer, ok, err)
		}
		if prompt.String() != "Delete 'k'? The secret value cannot be recovered. [y/N] " {
			t.Errorf("prompt = %q", prompt.String())
		}
	}
	// End of input at the prompt is a cancellation, which exits quietly.
	if _, err := confirmDelete(connection, false, &Terminal{Stdin: strings.NewReader(""), Stderr: &bytes.Buffer{}, StdinIsTerminal: true}); !IsCancellation(err) {
		t.Errorf("EOF at the prompt = %v", err)
	}
}

func TestSecretValues(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	env := Env{File: map[string]string{"FROM_FILE": "file-value", "BOTH": "file"}, Process: func(name string) string {
		return map[string]string{"FROM_SHELL": "shell-value", "BOTH": "shell"}[name]
	}}
	piped := func(stdin string) *Terminal {
		return &Terminal{Stdin: strings.NewReader(stdin), Stderr: &bytes.Buffer{}}
	}

	cases := []struct {
		source      ValueSource
		stdin       string
		value, from string
	}{
		{ValueSource{FromEnv: "FROM_SHELL"}, "", "shell-value", "FROM_SHELL in the shell"},
		{ValueSource{FromEnv: "FROM_FILE"}, "", "file-value", "FROM_FILE in .env"},
		{ValueSource{FromEnv: "BOTH"}, "", "shell", "BOTH in the shell"},
		{ValueSource{FromFile: write("key.txt", "abc\n")}, "", "abc", filepath.Join(dir, "key.txt")},
		{ValueSource{FromFile: write("crlf.txt", "abc\r\n")}, "", "abc", filepath.Join(dir, "crlf.txt")},
		{ValueSource{}, "piped value\n\n", "piped value\n", "stdin"},
	}
	for _, tc := range cases {
		got, err := resolveValue(tc.source, env, piped(tc.stdin), "Secret value", "hint")
		if err != nil || got.value != tc.value || got.source != tc.from {
			t.Errorf("%+v = %q from %q, %v; want %q from %q", tc.source, got.value, got.source, err, tc.value, tc.from)
		}
	}

	failures := []struct {
		source ValueSource
		stdin  string
		want   string
	}{
		{ValueSource{FromEnv: "UNSET"}, "", "UNSET is not set in the environment or the project .env"},
		{ValueSource{FromFile: "-"}, "", "--secret-from-file takes a path. To read the value from stdin, redirect or pipe it instead: `hint`."},
		{ValueSource{FromFile: filepath.Join(dir, "missing")}, "", "missing"},
		{ValueSource{FromFile: write("empty.txt", "\n")}, "", "empty"},
		{ValueSource{FromFile: write("dotenv.txt", "API_KEY=sk-live-secret\nOTHER=x\n")}, "", "looks like a .env file: 2 lines assign a variable"},
		{ValueSource{}, "", "no secret value on stdin"},
	}
	for _, tc := range failures {
		_, err := resolveValue(tc.source, env, piped(tc.stdin), "Secret value", "hint")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v error = %v, want %q", tc.source, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "sk-live-secret") {
			t.Errorf("error repeats the value: %v", err)
		}
	}

	// A terminal is asked, without echo, and an empty answer is refused.
	var prompt bytes.Buffer
	term := &Terminal{Stderr: &prompt, StdinIsTerminal: true, ReadPassword: func() (string, error) { return "typed", nil }}
	got, err := resolveValue(ValueSource{}, env, term, "Secret value", "hint")
	if err != nil || got.value != "typed" || got.source != "" || !strings.HasPrefix(prompt.String(), "Secret value: ") {
		t.Errorf("prompted = %+v, %v, %q", got, err, prompt.String())
	}
	term.ReadPassword = func() (string, error) { return "", nil }
	if _, err := resolveValue(ValueSource{}, env, term, "Secret value", "hint"); err == nil {
		t.Error("an empty typed value was accepted")
	}

	// Create only treats stdin as a secret when something was piped.
	if _, ok, err := readPipedStdinSecret(piped("")); ok || err != nil {
		t.Errorf("empty pipe = %v, %v", ok, err)
	}
	if value, ok, err := readPipedStdinSecret(piped("v\n")); !ok || err != nil || value != "v" {
		t.Errorf("pipe = %q, %v, %v", value, ok, err)
	}
	if _, ok, _ := readPipedStdinSecret(&Terminal{Stdin: strings.NewReader("v"), StdinIsTerminal: true}); ok {
		t.Error("read a secret from a terminal without prompting")
	}
}

func TestDecodeConnectionAndRedaction(t *testing.T) {
	decode := func(raw string) (ConnectionSummary, error) {
		var value any
		if err := json.Unmarshal([]byte(raw), &value); err != nil {
			t.Fatal(err)
		}
		return decodeConnection(value)
	}
	connection, err := decode(`{"credential_id":"c1","slug":"s","credential":{"kind":"oauth2","oauth_provider_id":"p1"},"created_at":"a","updated_at":"b"}`)
	if err != nil || connection.ConnectionID != "c1" || connection.Kind != "oauth2" || *connection.OAuthProviderID != "p1" {
		t.Errorf("connection = %+v, %v", connection, err)
	}
	enrichConnection(&connection, map[string]oauthProviderRecord{"p1": {ID: "p1", Slug: "app"}})
	if connection.DisplayName != "s" || *connection.OAuthAppSlug != "app" {
		t.Errorf("enriched = %+v", connection)
	}
	for raw, want := range map[string]string{
		`{"id":"c1","slug":"s"}`:                      "connection response missing credential.kind",
		`{"slug":"s","credential":{"kind":"secret"}}`: "missing field `connection_id`",
		`{"id":"c1","credential":{"kind":"secret"}}`:  "missing field `slug`",
	} {
		if _, err := decode(raw); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", raw, err)
		}
	}

	echoed := redactSecret(&APIError{Status: 400, Detail: "invalid value: hunter2-secret"}, "hunter2-secret")
	if strings.Contains(echoed.Error(), "hunter2-secret") {
		t.Errorf("redacted error still carries the secret: %v", echoed)
	}
	bearer := redactSecret(&APIError{Status: 400, Detail: "invalid token: tok-123456"}, "Bearer tok-123456")
	if strings.Contains(bearer.Error(), "tok-123456") {
		t.Errorf("redacted error still carries the token: %v", bearer)
	}
	plain := &APIError{Status: 400, Detail: "slug is taken"}
	if redactSecret(plain, "hunter2-secret") != error(plain) {
		t.Error("an error that echoed nothing was rewritten")
	}
}

func TestProjectDetection(t *testing.T) {
	dir := t.TempDir()
	if HasAgentEntry(dir) {
		t.Error("an empty directory is not a project")
	}
	err := EnsureProjectDir(dir)
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project (no agent.ts, agent.tsx, or agent.py found).") {
		t.Errorf("EnsureProjectDir = %v", err)
	}
	for _, entry := range []string{"agent.ts", "agent.tsx", "agent.py"} {
		project := t.TempDir()
		if err := os.WriteFile(filepath.Join(project, entry), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if !HasAgentEntry(project) || EnsureProjectDir(project) != nil {
			t.Errorf("%s was not detected", entry)
		}
	}
	// A directory named like an entry file is not one.
	if err := os.Mkdir(filepath.Join(dir, "agent.py"), 0o700); err != nil {
		t.Fatal(err)
	}
	if HasAgentEntry(dir) {
		t.Error("a directory named agent.py counted as an entry file")
	}
}

// Ctrl-C at "Press Enter to open your browser" cancels at once: the browser
// stays closed and the connection created a moment earlier is removed. A
// prompt that only watched stdin would sit there until Enter, and a second
// Ctrl-C would end the process with the connection left behind.
func TestCtrlCAtTheBrowserPromptRollsTheConnectionBack(t *testing.T) {
	stub := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })
	c := testClient(t, stub.URL, stub.URL, "ws-1")
	stdin, typing := io.Pipe()
	defer typing.Close()
	var prompts syncBuffer
	opened := make(chan string, 1)
	term := &Terminal{
		Stdin: stdin, Stderr: &prompts, StdinIsTerminal: true, StderrIsTerminal: true,
		OpenBrowser: func(url string) { opened <- url },
	}
	session := &OAuthAuthorizationSession{ID: "session-1", Status: "pending", VerificationURL: "https://auth.example/verify"}

	ctx, ctrlC := context.WithCancel(context.Background())
	defer ctrlC()
	done := make(chan error, 1)
	go func() {
		done <- showOAuthCreateResult(ctx, c, term, "33333333-3333-4333-8333-333333333333", "notion", authorizationCompletedItems("notion"), session)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for !strings.Contains(prompts.String(), openBrowserPrompt) {
		if time.Now().After(deadline) {
			t.Fatalf("the browser prompt never appeared: %q", prompts.String())
		}
		time.Sleep(time.Millisecond)
	}
	ctrlC()

	select {
	case err := <-done:
		if !IsCancellation(err) {
			t.Fatalf("err = %v, want the cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the prompt ignored Ctrl-C")
	}
	select {
	case url := <-opened:
		t.Errorf("the browser was opened at %s", url)
	default:
	}
	var deletes []string
	for _, request := range stub.recorded() {
		if request.Method == http.MethodDelete {
			deletes = append(deletes, request.Path)
		}
	}
	if len(deletes) != 1 || !strings.HasSuffix(deletes[0], "/33333333-3333-4333-8333-333333333333") {
		t.Errorf("deletes = %q, want the new connection removed", deletes)
	}
}

// Ctrl-C at the secret prompt puts the terminal back (echo on) and comes back
// as a cancellation instead of ending the process mid-read.
func TestCtrlCAtTheSecretPromptRestoresTheTerminal(t *testing.T) {
	interrupts := make(chan os.Signal, 1)
	reading := make(chan struct{})
	restored := 0
	interrupts <- os.Interrupt
	value, err := readSecret(func() (string, error) {
		<-reading
		return "typed", nil
	}, func() { restored++ }, interrupts)
	close(reading)
	if !IsCancellation(err) || value != "" || restored != 1 {
		t.Errorf("interrupted = %q, %v, restored %d times", value, err, restored)
	}

	value, err = readSecret(func() (string, error) { return "typed", nil }, func() { restored++ }, make(chan os.Signal))
	if err != nil || value != "typed" || restored != 1 {
		t.Errorf("answered = %q, %v, restored %d times", value, err, restored)
	}
}
