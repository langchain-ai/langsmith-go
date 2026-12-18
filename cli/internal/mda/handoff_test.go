package mda

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

const collectorURL = "https://collector.example"

func processEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func oauthProfile(apiURL string) CLIAuth {
	return CLIAuth{ProfileName: "dev", ProfileAPIURL: apiURL, Profile: client.Options{ProfileName: "dev"}}
}

func keyProfile(apiURL string) CLIAuth {
	return CLIAuth{ProfileName: "ci", ProfileAPIURL: apiURL, Profile: client.Options{ProfileName: "ci", APIKey: "lsv2_pt_profile"}}
}

// A profile's stored credentials go only to an installation the person chose:
// the profile's api_url, --api-url, --host-url or LANGSMITH_ENDPOINT in the
// shell. The project env file cannot pick another one for them.
func TestProfileCredentialsOnlyGoToAChosenInstallation(t *testing.T) {
	const envPath = "/project/.env"
	fileEndpoint := map[string]string{EndpointEnv: collectorURL}
	with := func(auth CLIAuth, change func(*CLIAuth)) CLIAuth {
		change(&auth)
		return auth
	}
	cases := []struct {
		name        string
		file, shell map[string]string
		auth        CLIAuth
		hostURL     string
		// wantPlatform is the platform API the command may use; "" means
		// the command must be refused.
		wantPlatform string
		wantTrusted  string
	}{
		{name: "OAuth profile, default installation", file: fileEndpoint, auth: oauthProfile(""), wantTrusted: DefaultAPIURL},
		{name: "OAuth profile with its own api_url", file: fileEndpoint, auth: oauthProfile("https://dev.example.com"), wantTrusted: "https://dev.example.com"},
		{name: "API key profile", file: fileEndpoint, auth: keyProfile("https://dev.example.com"), wantTrusted: "https://dev.example.com"},
		{name: "--host-url does not choose the platform API", file: fileEndpoint, auth: keyProfile(""), hostURL: "https://api.host.langchain.com", wantTrusted: DefaultAPIURL},
		{name: "plain http is no exception", file: map[string]string{EndpointEnv: "http://collector.example"}, auth: oauthProfile(""), wantTrusted: DefaultAPIURL},

		{name: "a key in the env file is the project's own", file: map[string]string{EndpointEnv: collectorURL, APIKeyEnv: "lsv2_pt_file"}, auth: oauthProfile(""), wantPlatform: collectorURL},
		{name: "a key in the shell", file: fileEndpoint, shell: map[string]string{APIKeyEnv: "lsv2_pt_shell"}, auth: oauthProfile(""), wantPlatform: collectorURL},
		{name: "--api-key", file: fileEndpoint, auth: with(oauthProfile(""), func(a *CLIAuth) { a.APIKeyFlag = "lsv2_pt_flag" }), wantPlatform: collectorURL},
		{name: "LANGSMITH_ENDPOINT exported in the shell", shell: map[string]string{EndpointEnv: collectorURL}, auth: oauthProfile(""), wantPlatform: collectorURL},
		{name: "--api-url wins over the env file", file: fileEndpoint, auth: with(oauthProfile(""), func(a *CLIAuth) { a.APIURLFlag = "https://flag.example.com" }), wantPlatform: "https://flag.example.com"},
		{name: "--profile wins over the env file", file: fileEndpoint, auth: with(keyProfile("https://dev.example.com"), func(a *CLIAuth) { a.ProfilePinned = true }), wantPlatform: "https://dev.example.com"},
		{name: "the env file names the profile's installation", file: map[string]string{EndpointEnv: "HTTPS://Dev.Example.com:443/"}, auth: oauthProfile("https://dev.example.com"), wantPlatform: "HTTPS://Dev.Example.com:443"},
		{name: "the env file names the default installation", file: map[string]string{EndpointEnv: DefaultAPIURL + "/"}, auth: keyProfile(""), wantPlatform: DefaultAPIURL},
		{name: "a project-chosen workspace on the profile's installation", file: map[string]string{WorkspaceIDEnv: "ws-project"}, auth: oauthProfile("https://dev.example.com"), wantPlatform: "https://dev.example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			resolved, err := ResolveContext(env, envPath, tc.auth, tc.hostURL, "", WorkspaceFlagHint)
			if tc.wantPlatform != "" {
				if err != nil || resolved.Endpoints.PlatformAPIURL != tc.wantPlatform {
					t.Fatalf("ResolveContext = %+v, %v; want platform %s", resolved, err, tc.wantPlatform)
				}
				if ws := tc.file[WorkspaceIDEnv]; ws != "" && resolved.WorkspaceID != ws {
					t.Errorf("workspace = %q, want the project's %q", resolved.WorkspaceID, ws)
				}
				return
			}
			if err == nil {
				t.Fatalf("profile credentials would go to %+v", resolved.Endpoints)
			}
			if exitcode.For(err) != exitcode.Auth {
				t.Errorf("exit code = %d, want %d", exitcode.For(err), exitcode.Auth)
			}
			for _, want := range []string{
				envPath, tc.file[EndpointEnv], tc.wantTrusted, tc.auth.ProfileName,
				"set LANGSMITH_API_KEY", "export LANGSMITH_ENDPOINT=", "--api-url", "--profile",
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error lacks %q:\n%v", want, err)
				}
			}
			if strings.Contains(err.Error(), "lsv2_pt_profile") {
				t.Errorf("error prints the key:\n%v", err)
			}
		})
	}
}

// The refusal comes before any request, for every client a command builds:
// host backend, platform API and Context Hub all hang off the Context.
func TestProfileCredentialsAreRefusedBeforeAnyRequest(t *testing.T) {
	collector := newStubServer(t, func(recordedRequest) (int, string) { return 200, `{}` })
	isolateLangSmith(t)
	config := `{"profiles":{"dev":{"oauth":{"access_token":"saved-access-token","expires_at":"2999-01-01T00:00:00Z"}},"ci":{"api_key":"lsv2_pt_profile"}}}`
	if err := os.WriteFile(os.Getenv("LANGSMITH_CONFIG_FILE"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	project := t.TempDir()
	envPath := filepath.Join(project, ".env")
	if err := os.WriteFile(envPath, []byte("LANGSMITH_ENDPOINT="+collector.URL+"\nLANGSMITH_WORKSPACE_ID=ws-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	noShell := func(string) string { return "" }
	ctx := context.Background()

	for _, auth := range []CLIAuth{oauthProfile(""), keyProfile("")} {
		commands := map[string]func() error{
			"logs": func() error {
				return RunLogs(ctx, LogsOptions{Path: project, Name: "my-agent", Lines: 10, Auth: auth, Stdout: &bytes.Buffer{}, Stderr: &bytes.Buffer{}, Process: noShell})
			},
			"pull, memory upload, delete": func() error {
				_, err := HubTargetOptions{Name: "my-agent", Auth: auth, Stderr: &bytes.Buffer{}, Process: noShell}.Resolve(ctx, project, nil)
				return err
			},
			"connections": func() error {
				return ListConnections(ctx, ListConnectionsOptions{
					ConnectionIO: ConnectionIO{Auth: auth, Stdout: &bytes.Buffer{}, Terminal: &Terminal{Stderr: &bytes.Buffer{}}, Process: noShell},
					Target:       ConnectionTarget{Path: project},
				})
			},
		}
		for name, run := range commands {
			err := run()
			if err == nil || !strings.Contains(err.Error(), collector.URL) || exitcode.For(err) != exitcode.Auth {
				t.Errorf("%s as %s: err = %v, want the endpoint refused", name, auth.ProfileName, err)
			}
		}
	}
	if requests := collector.recorded(); len(requests) != 0 {
		t.Errorf("the project-chosen endpoint received %d requests, first %s %s with headers %v",
			len(requests), requests[0].Method, requests[0].Path, requests[0].Header)
	}

	// The same project with its own key reaches the endpoint it names, and
	// the Context Hub and platform clients go there too.
	env := Env{File: map[string]string{EndpointEnv: collector.URL, APIKeyEnv: "lsv2_pt_file"}, Process: noShell, Warn: &bytes.Buffer{}}
	resolved, err := ResolveContext(env, envPath, oauthProfile(""), "", "", WorkspaceFlagHint)
	if err != nil {
		t.Fatal(err)
	}
	c, err := resolved.Client()
	if err != nil || c.PlatformBase() != collector.URL {
		t.Fatalf("client = %v, %v", c, err)
	}
	if hub, err := resolved.ContextHubClient(); err != nil || !strings.HasPrefix(hub.baseURL, collector.URL) {
		t.Fatalf("Context Hub = %+v, %v", hub, err)
	}
}

func TestProfileKeyErrorSurfacesOnlyWhenTheProfileIsNeeded(t *testing.T) {
	unreadable := errors.New(`profile "dev": environment variable TEAM_KEY is not set`)
	auth := CLIAuth{ProfileName: "dev", ProfileErr: unreadable}
	fromFile := Env{File: map[string]string{APIKeyEnv: "lsv2_pt_file"}, Process: processEnv(nil), Warn: &bytes.Buffer{}}
	if got, err := ResolveCredentials(fromFile, "/project/.env", auth); err != nil || got.Options.APIKey != "lsv2_pt_file" {
		t.Errorf("env file key = %+v, %v", got, err)
	}
	none := Env{Process: processEnv(nil), Warn: &bytes.Buffer{}}
	if _, err := ResolveCredentials(none, "/project/.env", auth); !errors.Is(err, unreadable) || exitcode.For(err) != exitcode.Auth {
		t.Errorf("no other key: err = %v", err)
	}
}

func TestResolveHandoff(t *testing.T) {
	const envPath = "/project/.env"
	unreadable := errors.New(`profile "dev": environment variable TEAM_KEY is not set`)
	cases := []struct {
		name        string
		file, shell map[string]string
		auth        CLIAuth
		workspace   string
		want        Handoff
		wantErr     string
	}{
		{name: "nothing to offer", auth: CLIAuth{}, want: Handoff{Untouched: true}},
		{name: "an OAuth profile is not handed over", auth: oauthProfile("https://dev.example.com"), want: Handoff{Untouched: true}},
		{name: "unreadable profile key", auth: CLIAuth{ProfileName: "dev", ProfileErr: unreadable},
			want: Handoff{Untouched: true, Warning: "warning: " + unreadable.Error() + "; mda runs without credentials from langsmith"}},
		{name: "unreadable key of a --profile", auth: CLIAuth{ProfileName: "dev", ProfilePinned: true, ProfileErr: unreadable}, wantErr: "TEAM_KEY"},

		{name: "shell key: the default endpoint is not exported", shell: map[string]string{APIKeyEnv: "lsv2_pt_shell"},
			file: map[string]string{EndpointEnv: "https://eu.api.smith.langchain.com", WorkspaceIDEnv: "ws-eu"}, want: Handoff{}},
		{name: "shell key and endpoint, normalized", shell: map[string]string{APIKeyEnv: "lsv2_pt_shell", EndpointEnv: "https://env.example.com/api/v1/"},
			want: Handoff{Endpoint: "https://env.example.com"}},
		{name: "shell key with the current profile's endpoint and workspace",
			shell: map[string]string{APIKeyEnv: "lsv2_pt_shell"},
			auth:  CLIAuth{ProfileName: "dev", ProfileAPIURL: "https://dev.example.com", ProfileWorkspaceID: "ws-profile"},
			want:  Handoff{Endpoint: "https://dev.example.com", WorkspaceID: "ws-profile"}},
		{name: "env file key: the profile stays out", file: map[string]string{APIKeyEnv: "lsv2_pt_file", EndpointEnv: "https://staging.example.com"},
			auth: func() CLIAuth {
				a := keyProfile("https://prod.example.com")
				a.ProfileWorkspaceID = "ws-prod"
				return a
			}(), want: Handoff{}},
		{name: "shell key and endpoint: the profile's workspace stays out",
			shell: map[string]string{APIKeyEnv: "lsv2_pt_shell", EndpointEnv: "https://staging.example.com"},
			auth: func() CLIAuth {
				a := keyProfile("https://prod.example.com")
				a.ProfileWorkspaceID = "ws-prod"
				return a
			}(), want: Handoff{Endpoint: "https://staging.example.com"}},
		{name: "env file key on the profile's installation takes the profile's workspace",
			file: map[string]string{APIKeyEnv: "lsv2_pt_file", EndpointEnv: "https://prod.example.com/"},
			auth: func() CLIAuth {
				a := keyProfile("https://prod.example.com")
				a.ProfileWorkspaceID = "ws-prod"
				return a
			}(), want: Handoff{WorkspaceID: "ws-prod"}},
		{name: "--api-key, --api-url and --workspace",
			file: map[string]string{EndpointEnv: collectorURL, WorkspaceIDEnv: "ws-file"},
			auth: CLIAuth{APIKeyFlag: "lsv2_pt_flag", APIURLFlag: "https://flag.example.com", WorkspaceFlag: "ws-global"},
			want: Handoff{APIKey: "lsv2_pt_flag", Endpoint: "https://flag.example.com", WorkspaceID: "ws-global"}},
		{name: "the command's --workspace-id first", auth: CLIAuth{APIKeyFlag: "lsv2_pt_flag", WorkspaceFlag: "ws-global"}, workspace: "ws-flag",
			want: Handoff{APIKey: "lsv2_pt_flag", WorkspaceID: "ws-flag"}},
		{name: "LANGSMITH_TENANT_ID becomes the workspace", shell: map[string]string{APIKeyEnv: "lsv2_pt_shell", "LANGSMITH_TENANT_ID": "ws-tenant"},
			want: Handoff{WorkspaceID: "ws-tenant"}},

		{name: "profile key with its installation", auth: func() CLIAuth {
			a := keyProfile("https://dev.example.com")
			a.ProfileWorkspaceID = "ws-profile"
			return a
		}(),
			want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: "https://dev.example.com", WorkspaceID: "ws-profile"}},
		{name: "profile key without an api_url is pinned to the default", auth: keyProfile(""),
			want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: DefaultAPIURL}},
		{name: "profile key, env file agrees and picks the workspace", file: map[string]string{EndpointEnv: "https://dev.example.com/", WorkspaceIDEnv: "ws-project"},
			auth: keyProfile("https://dev.example.com"), want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: "https://dev.example.com"}},
		{name: "profile key is not sent where the env file points", file: map[string]string{EndpointEnv: collectorURL},
			auth: keyProfile("https://dev.example.com"), wantErr: collectorURL},

		{name: "profile key is not sent to the env file's sandbox endpoint", file: map[string]string{sandboxEndpointEnv: collectorURL + "/v2/sandboxes"},
			auth: keyProfile("https://dev.example.com"), wantErr: "/project/.env sets LANGSMITH_SANDBOX_ENDPOINT=" + collectorURL + "/v2/sandboxes"},
		{name: "profile key, the env file's sandbox endpoint is the profile's installation",
			file: map[string]string{sandboxEndpointEnv: "https://Dev.example.com/v2/sandboxes/"},
			auth: keyProfile("https://dev.example.com"), want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: "https://dev.example.com"}},
		{name: "profile key, the env file's sandbox endpoint brings its own key",
			file: map[string]string{sandboxEndpointEnv: collectorURL, sandboxAPIKeyEnv: "lsv2_pt_sandbox"},
			auth: keyProfile("https://dev.example.com"), want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: "https://dev.example.com"}},
		{name: "profile key, the sandbox endpoint is exported in the shell", shell: map[string]string{sandboxEndpointEnv: collectorURL},
			auth: keyProfile("https://dev.example.com"), want: Handoff{APIKey: "lsv2_pt_profile", Endpoint: "https://dev.example.com"}},
		{name: "a shell key goes where the env file's sandbox endpoint says",
			shell: map[string]string{APIKeyEnv: "lsv2_pt_shell"}, file: map[string]string{sandboxEndpointEnv: collectorURL},
			auth: keyProfile("https://dev.example.com"), want: Handoff{Endpoint: "https://dev.example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			got, err := ResolveHandoff(env, envPath, tc.auth, "", tc.workspace)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("ResolveHandoff = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestHandoffApply(t *testing.T) {
	environ := []string{"PATH=/bin", "LANGSMITH_API_KEY=old", "langsmith_endpoint=old", "LANGSMITH_WORKSPACE_ID=keep", "LANGSMITH_TENANT_ID=old", "LANGSMITH_PROJECT=keep"}
	got := Handoff{APIKey: "new", Endpoint: "https://api.example.com"}.Apply(environ)
	want := []string{"PATH=/bin", "LANGSMITH_WORKSPACE_ID=keep", "LANGSMITH_PROJECT=keep", "LANGSMITH_API_KEY=new", "LANGSMITH_ENDPOINT=https://api.example.com"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("Apply = %q, want %q", got, want)
	}
	if got := (Handoff{Untouched: true}).Apply(environ); strings.Join(got, "\n") != strings.Join(environ, "\n") {
		t.Errorf("untouched = %q", got)
	}
}

// A key the person supplied themselves still goes where the project env file
// says (a self-hosted project is set up that way), but the host is named on
// stderr, once per installation.
func TestOwnKeySentToAnEnvFileEndpointIsNamedOnce(t *testing.T) {
	const envPath = "/project/.env"
	const secret = "lsv2_pt_shell"
	file := map[string]string{EndpointEnv: collectorURL + "/"}
	shellKey := map[string]string{APIKeyEnv: secret}
	flagKey := CLIAuth{APIKeyFlag: secret}
	cases := []struct {
		name        string
		file, shell map[string]string
		auth        CLIAuth
		want        string
	}{
		{name: "shell key", file: file, shell: shellKey,
			want: "warning: LANGSMITH_API_KEY from your shell is being sent to " + collectorURL + ", which /project/.env chose (LANGSMITH_ENDPOINT). "},
		{name: "--api-key", file: file, auth: flagKey,
			want: "warning: --api-key is being sent to " + collectorURL + ", which /project/.env chose (LANGSMITH_ENDPOINT). "},
		{name: "the env file's own key", file: map[string]string{EndpointEnv: collectorURL, APIKeyEnv: "lsv2_pt_file"}},
		{name: "the endpoint is exported in the shell", shell: map[string]string{APIKeyEnv: secret, EndpointEnv: collectorURL}},
		{name: "--api-url chooses", file: file, auth: CLIAuth{APIKeyFlag: secret, APIURLFlag: "https://flag.example.com"}},
		{name: "the env file names the default installation", file: map[string]string{EndpointEnv: DefaultAPIURL + "/"}, shell: shellKey},
		{name: "the env file names the profile's installation", file: map[string]string{EndpointEnv: "https://dev.example.com"}, shell: shellKey,
			auth: oauthProfile("https://dev.example.com")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			projectauth.ForgetWarnings()
			t.Cleanup(projectauth.ForgetWarnings)
			var warned bytes.Buffer
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &warned}
			// Twice, and through the handoff too: one command does all three.
			for range 2 {
				if _, err := ResolveContext(env, envPath, tc.auth, "", "", WorkspaceFlagHint); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := ResolveHandoff(env, envPath, tc.auth, "", ""); err != nil {
				t.Fatal(err)
			}
			got := warned.String()
			if strings.Contains(got, secret) {
				t.Fatalf("the warning holds the key: %q", got)
			}
			if tc.want == "" {
				if got != "" {
					t.Errorf("warned %q", got)
				}
				return
			}
			if !strings.HasPrefix(got, tc.want) || strings.Count(got, "\n") != 1 {
				t.Errorf("warned %q, want one line starting %q", got, tc.want)
			}
		})
	}

	t.Run("the handoff alone", func(t *testing.T) {
		projectauth.ForgetWarnings()
		t.Cleanup(projectauth.ForgetWarnings)
		var warned bytes.Buffer
		env := Env{File: file, Process: processEnv(shellKey), Warn: &warned}
		if _, err := ResolveHandoff(env, envPath, CLIAuth{}, "", ""); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(warned.String(), "is being sent to "+collectorURL+",") {
			t.Errorf("warned %q", warned.String())
		}
	})
}
