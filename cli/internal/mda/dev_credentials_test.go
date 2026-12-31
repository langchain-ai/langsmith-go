package mda

// No Rust counterpart: what `dev` (and the server `chat` starts) is given from
// the langsmith CLI's own sign-in. See applyDevCredentials.

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

// devTestOAuthToken stands in for a profile's access token: nothing `dev`
// exports or stages may contain it.
const devTestOAuthToken = "oauth-access-token-that-stays-in-the-config-file"

// devTestOAuthConfig writes a langsmith config file holding OAuth profiles
// where isolateLangSmith pointed LANGSMITH_CONFIG_FILE, and returns its path.
func devTestOAuthConfig(t *testing.T) string {
	t.Helper()
	path := os.Getenv(configFileEnv)
	devTestWrite(t, path, `{"current_profile": "dev", "profiles": {`+
		`"dev": {"api_url": "https://dev.example.com", "workspace_id": "ws-profile", "oauth": {"access_token": "`+devTestOAuthToken+`", "refresh_token": "`+devTestOAuthToken+`-refresh"}},`+
		`"staging": {"api_url": "https://staging.example.com", "oauth": {"access_token": "`+devTestOAuthToken+`"}}}}`)
	return path
}

func TestResolveDevProfileHandoff(t *testing.T) {
	configFile := filepath.Join(t.TempDir(), "config.json")
	withWorkspace := func(auth CLIAuth, workspaceID string) CLIAuth {
		auth.ProfileWorkspaceID = workspaceID
		return auth
	}
	pinned := func(auth CLIAuth) CLIAuth {
		auth.ProfilePinned = true
		return auth
	}
	cases := []struct {
		name        string
		file, shell map[string]string
		auth        CLIAuth
		want        devProfileHandoff
		wantSkipped string
		wantOK      bool
	}{
		{name: "the profile with its endpoint and workspace", auth: withWorkspace(oauthProfile("https://dev.example.com/api/v1"), "ws-profile"),
			want: devProfileHandoff{Profile: "dev", Endpoint: "https://dev.example.com", WorkspaceID: "ws-profile"}, wantOK: true},
		{name: "no api_url: the default endpoint is not exported", auth: oauthProfile(""),
			want: devProfileHandoff{Profile: "dev"}, wantOK: true},
		{name: "a non-default config file goes along", shell: map[string]string{configFileEnv: configFile}, auth: oauthProfile(""),
			want: devProfileHandoff{Profile: "dev", ConfigFile: configFile}, wantOK: true},
		{name: "the env file's own endpoint and workspace are left to it",
			file: map[string]string{EndpointEnv: "https://dev.example.com/", WorkspaceIDEnv: "ws-project"},
			auth: withWorkspace(oauthProfile("https://dev.example.com"), "ws-profile"),
			want: devProfileHandoff{Profile: "dev"}, wantOK: true},
		{name: "the shell's workspace is left alone", shell: map[string]string{WorkspaceIDEnv: "ws-shell", EndpointEnv: "https://dev.example.com"},
			auth: withWorkspace(oauthProfile("https://dev.example.com"), "ws-profile"),
			want: devProfileHandoff{Profile: "dev", Endpoint: "https://dev.example.com"}, wantOK: true},
		{name: "--workspace over the profile's", auth: func() CLIAuth {
			a := withWorkspace(oauthProfile("https://dev.example.com"), "ws-profile")
			a.WorkspaceFlag = "ws-flag"
			return a
		}(), want: devProfileHandoff{Profile: "dev", Endpoint: "https://dev.example.com", WorkspaceID: "ws-flag"}, wantOK: true},
		{name: "--profile wins over the env file's endpoint", file: map[string]string{EndpointEnv: collectorURL},
			auth: pinned(oauthProfile("https://dev.example.com")),
			want: devProfileHandoff{Profile: "dev", Endpoint: "https://dev.example.com"}, wantOK: true},

		{name: "env file names another installation", file: map[string]string{EndpointEnv: collectorURL},
			auth: withWorkspace(oauthProfile("https://dev.example.com"), "ws-profile"), wantSkipped: collectorURL},
		{name: "env file names another installation than the default", file: map[string]string{EndpointEnv: collectorURL},
			auth: oauthProfile(""), wantSkipped: collectorURL},
		{name: "shell names another installation", shell: map[string]string{EndpointEnv: "https://other.example.com"},
			auth: oauthProfile("https://dev.example.com"), wantSkipped: "https://other.example.com"},
		{name: "--api-url names another installation", auth: func() CLIAuth {
			a := oauthProfile("https://dev.example.com")
			a.APIURLFlag = "https://flag.example.com"
			return a
		}(), wantSkipped: "https://flag.example.com"},

		{name: "no profile", auth: CLIAuth{}},
		{name: "a profile without credentials", auth: CLIAuth{ProfileName: "dev", ProfileAPIURL: "https://dev.example.com"}},
		{name: "an API-key profile", auth: keyProfile("https://dev.example.com")},
		{name: "--api-key", auth: func() CLIAuth {
			a := oauthProfile("https://dev.example.com")
			a.APIKeyFlag = "lsv2_pt_flag"
			return a
		}()},
		{name: "a key in the shell", shell: map[string]string{APIKeyEnv: "lsv2_pt_shell"}, auth: oauthProfile("https://dev.example.com")},
		{name: "a key in the env file", file: map[string]string{APIKeyEnv: "lsv2_pt_file", EndpointEnv: collectorURL}, auth: oauthProfile("https://dev.example.com")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			got, skipped, ok := projectauth.ResolveProfileHandoff(env, tc.auth)
			if got != tc.want || skipped != tc.wantSkipped || ok != tc.wantOK {
				t.Errorf("ResolveProfileHandoff = %+v, %q, %v; want %+v, %q, %v", got, skipped, ok, tc.want, tc.wantSkipped, tc.wantOK)
			}
		})
	}
}

// devTestChildEnv runs applyDevCredentials for a project whose .env holds
// projectEnv, stages that file, and returns the notice, the dev server's
// environment and the staged env file.
func devTestChildEnv(t *testing.T, projectEnv string, auth CLIAuth) (notice string, child []string, staged string) {
	t.Helper()
	root, outDir := devTestOutDir(t)
	source := filepath.Join(root, ".env")
	devTestWrite(t, source, projectEnv)
	var out bytes.Buffer
	if _, err := applyDevCredentials(&out, source, auth); err != nil {
		t.Fatal(err)
	}
	if err := stageDevEnvFile(source, outDir, "agent", "http://localhost:2024"); err != nil {
		t.Fatal(err)
	}
	if err := ensureDevLangsmithEnv(&out, source, outDir); err != nil {
		t.Fatal(err)
	}
	project := devTestProject(root, Python, "agent")
	server, err := langgraphDevProcess(devTestCommand(t, Python, devTestOpts()), project, outDir, devTestOpts())
	if err != nil {
		t.Fatal(err)
	}
	if got := devTestRead(t, source); got != projectEnv {
		t.Errorf("the project env became %q", got)
	}
	return out.String(), server.Env, devTestRead(t, filepath.Join(outDir, ".env"))
}

// devTestNoSecrets fails when the server's environment or the staged env file
// carries an API key or anything from the profile's OAuth session.
func devTestNoSecrets(t *testing.T, child []string, staged string) {
	t.Helper()
	if key, _ := devTestEnvValue(child, APIKeyEnv); key != "" {
		t.Errorf("the dev server was given a %s", APIKeyEnv)
	}
	if key, _ := devTestEnvValue(child, "LANGCHAIN_API_KEY"); key != "" {
		t.Error("the dev server was given a LANGCHAIN_API_KEY")
	}
	if strings.Contains(strings.Join(child, "\n"), devTestOAuthToken) {
		t.Error("the dev server's environment holds the profile's OAuth token")
	}
	for _, unwanted := range []string{devTestOAuthToken, APIKeyEnv, profileEnv, configFileEnv} {
		if strings.Contains(staged, unwanted) {
			t.Errorf("the staged env file holds %s:\n%s", unwanted, staged)
		}
	}
}

// devTestNoticeLines is how many lines of text notice holds, leaving out the
// bar logInfo closes each message with.
func devTestNoticeLines(notice string) int {
	count := 0
	for _, line := range strings.Split(notice, "\n") {
		if strings.Trim(line, "│ ") != "" {
			count++
		}
	}
	return count
}

func TestDevOAuthProfileIsHandedToTheServerWithoutAKeyOrToken(t *testing.T) {
	devTestIsolate(t)
	configFile := devTestOAuthConfig(t)
	auth := oauthProfile("https://dev.example.com")
	auth.ProfileWorkspaceID = "ws-profile"

	notice, child, staged := devTestChildEnv(t, "OPENAI_API_KEY=sk-test\n", auth)
	for key, want := range map[string]string{
		profileEnv:      "dev",
		configFileEnv:   configFile,
		EndpointEnv:     "https://dev.example.com",
		WorkspaceIDEnv:  "ws-profile",
		"MDA_LOCAL_DEV": "1",
	} {
		if got, _ := devTestEnvValue(child, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	devTestNoSecrets(t, child, staged)
	if devTestNoticeLines(notice) != 1 || !strings.Contains(notice, "No API key: the dev server signs in with your `langsmith auth login` profile \"dev\" "+
		"when the installed managed-deepagents runtime supports it; otherwise tracing, sandboxes, connections and user memory need LANGSMITH_API_KEY in ") {
		t.Errorf("notice = %q", notice)
	}
}

func TestDevExportsTheProfileTheCLIResolvedNotTheShells(t *testing.T) {
	devTestIsolate(t)
	devTestOAuthConfig(t)
	// --profile staging, with LANGSMITH_PROFILE naming another profile and
	// LANGSMITH_ENDPOINT another installation: --profile wins both.
	t.Setenv(profileEnv, "dev")
	t.Setenv(EndpointEnv, "https://dev.example.com")
	auth := CLIAuth{ProfileName: "staging", ProfilePinned: true, ProfileAPIURL: "https://staging.example.com"}
	auth.Profile.ProfileName = "staging"

	notice, child, staged := devTestChildEnv(t, "", auth)
	if got, _ := devTestEnvValue(child, profileEnv); got != "staging" {
		t.Errorf("%s = %q, want the --profile", profileEnv, got)
	}
	if got, _ := devTestEnvValue(child, EndpointEnv); got != "https://staging.example.com" {
		t.Errorf("%s = %q, want the --profile's api_url", EndpointEnv, got)
	}
	devTestNoSecrets(t, child, staged)
	if !strings.Contains(notice, `profile "staging"`) {
		t.Errorf("notice = %q", notice)
	}
}

func TestDevOAuthProfileIsNotExportedToAnotherInstallation(t *testing.T) {
	for _, tc := range []struct {
		name, projectEnv, shellEndpoint, wantEndpoint string
	}{
		{name: "env file", projectEnv: "LANGSMITH_ENDPOINT=https://other.example.com\n", wantEndpoint: "https://other.example.com"},
		{name: "shell", shellEndpoint: "https://other.example.com", wantEndpoint: "https://other.example.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			devTestIsolate(t)
			configFile := devTestOAuthConfig(t)
			if tc.shellEndpoint != "" {
				t.Setenv(EndpointEnv, tc.shellEndpoint)
			}
			auth := oauthProfile("https://dev.example.com")
			auth.ProfileWorkspaceID = "ws-profile"

			notice, child, staged := devTestChildEnv(t, tc.projectEnv, auth)
			// The server gets the installation the env file or the shell
			// named, as before, and nothing of the profile.
			for key, want := range map[string]string{profileEnv: "", configFileEnv: configFile, EndpointEnv: tc.wantEndpoint, WorkspaceIDEnv: ""} {
				if got, _ := devTestEnvValue(child, key); got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
			if strings.Contains(staged, "ws-profile") || strings.Contains(staged, "dev.example.com") {
				t.Errorf("the staged env file holds the profile's settings:\n%s", staged)
			}
			devTestNoSecrets(t, child, staged)
			if devTestNoticeLines(notice) != 1 || !strings.Contains(notice, `profile "dev" is not for https://other.example.com, so the dev server runs without credentials: `+
				"tracing, sandboxes, connections and user memory need LANGSMITH_API_KEY in ") {
				t.Errorf("notice = %q", notice)
			}
		})
	}
}

func TestDevAPIKeyProfileIsExportedAsBefore(t *testing.T) {
	devTestIsolate(t)
	configFile := devTestOAuthConfig(t)
	auth := keyProfile("https://dev.example.com")
	auth.ProfileWorkspaceID = "ws-profile"

	notice, child, staged := devTestChildEnv(t, "", auth)
	for key, want := range map[string]string{
		APIKeyEnv:      "lsv2_pt_profile",
		EndpointEnv:    "https://dev.example.com",
		WorkspaceIDEnv: "ws-profile",
		profileEnv:     "",
		configFileEnv:  configFile,
	} {
		if got, _ := devTestEnvValue(child, key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	if strings.Contains(staged, "lsv2_pt_profile") {
		t.Errorf("the staged env file holds the profile's key:\n%s", staged)
	}
	if notice != "" {
		t.Errorf("notice = %q, want none", notice)
	}
}

func TestDevProjectKeyKeepsTheOAuthProfileOut(t *testing.T) {
	devTestIsolate(t)
	devTestOAuthConfig(t)
	auth := oauthProfile("https://dev.example.com")
	auth.ProfileWorkspaceID = "ws-profile"

	notice, child, _ := devTestChildEnv(t, "LANGSMITH_API_KEY=lsv2_pt_file\n", auth)
	if got, _ := devTestEnvValue(child, profileEnv); got != "" {
		t.Errorf("%s = %q, want it unset", profileEnv, got)
	}
	if got, _ := devTestEnvValue(child, APIKeyEnv); got != "lsv2_pt_file" {
		t.Errorf("the dev server did not get the env file's %s", APIKeyEnv)
	}
	if notice != "" {
		t.Errorf("notice = %q, want none", notice)
	}
}

// A profile's credentials, once exported for the dev server, are not sent to
// a LANGSMITH_SANDBOX_ENDPOINT only the project env file chose: not by the
// bake, and not by the server through a staged MDA_SANDBOX_API_ENDPOINT.
func TestDevProfileCredentialsAreNotSentToTheEnvFilesSandboxEndpoint(t *testing.T) {
	stage := func(t *testing.T, auth CLIAuth, projectEnv string) (*stubServer, string, error) {
		t.Helper()
		root, outDir, _, _ := devTestStageRecipeProject(t)
		stub := newStubServer(t, func(recordedRequest) (int, string) { return 500, "" })
		source := filepath.Join(root, ".env")
		devTestWrite(t, source, strings.ReplaceAll(projectEnv, "{stub}", stub.URL))
		scope, err := applyDevCredentials(io.Discard, source, auth)
		if err != nil {
			return stub, outDir, err
		}
		devTestWrite(t, filepath.Join(outDir, ".env"), devTestRead(t, source))
		return stub, outDir, ensureDevSandboxRecipe(context.Background(), io.Discard, devTestRecipeProject(root), source, outDir, devTestAssistantID, scope)
	}
	refused := func(t *testing.T, stub *stubServer, outDir string, err error) {
		t.Helper()
		if err == nil || exitcode.For(err) != exitcode.Auth || !strings.Contains(err.Error(), "sets LANGSMITH_SANDBOX_ENDPOINT="+stub.URL) ||
			!strings.Contains(err.Error(), "LANGSMITH_SANDBOX_API_KEY") {
			t.Fatalf("err = %v", err)
		}
		if strings.Contains(err.Error(), "lsv2_pt_profile") {
			t.Errorf("the error holds the key: %v", err)
		}
		if requests := stub.recorded(); len(requests) != 0 {
			t.Errorf("the sandbox endpoint received %d requests", len(requests))
		}
		if staged, _ := os.ReadFile(filepath.Join(outDir, ".env")); strings.Contains(string(staged), mdaSandboxAPIEndpointEnv) {
			t.Errorf("%s was staged:\n%s", mdaSandboxAPIEndpointEnv, staged)
		}
	}

	t.Run("API key profile", func(t *testing.T) {
		stub, outDir, err := stage(t, keyProfile("https://dev.example.com"), sandboxEndpointEnv+"={stub}/v2/sandboxes\n")
		refused(t, stub, outDir, err)
	})
	t.Run("OAuth profile", func(t *testing.T) {
		stub, outDir, err := stage(t, oauthProfile("https://dev.example.com"), sandboxEndpointEnv+"={stub}\n")
		refused(t, stub, outDir, err)
	})
	t.Run("an endpoint added to the env file after startup", func(t *testing.T) {
		root, outDir, _, _ := devTestStageRecipeProject(t)
		stub := newStubServer(t, func(recordedRequest) (int, string) { return 500, "" })
		source := filepath.Join(root, ".env")
		devTestWrite(t, source, "")
		scope, err := applyDevCredentials(io.Discard, source, keyProfile("https://dev.example.com"))
		if err != nil || scope == nil {
			t.Fatalf("applyDevCredentials = %v, %v", scope, err)
		}
		devTestWrite(t, filepath.Join(outDir, ".env"), sandboxEndpointEnv+"="+stub.URL+"\n")
		err = ensureDevSandboxRecipe(context.Background(), io.Discard, devTestRecipeProject(root), source, outDir, devTestAssistantID, scope)
		refused(t, stub, outDir, err)
	})
	t.Run("a sandbox key of its own is the project's choice", func(t *testing.T) {
		stub, _, err := stage(t, keyProfile("https://dev.example.com"), sandboxEndpointEnv+"={stub}\n"+sandboxAPIKeyEnv+"=lsv2_pt_sandbox\n")
		// The stub answers 500, so the bake fails; what matters is who it asked as.
		requests := stub.recorded()
		if err == nil || len(requests) == 0 {
			t.Fatalf("err = %v after %d requests", err, len(requests))
		}
		for _, request := range requests {
			if got := request.Header.Get("X-Api-Key"); got != "lsv2_pt_sandbox" {
				t.Errorf("a request was signed with another key than the sandbox's")
			}
		}
	})
	t.Run("a shell key is not the profile's", func(t *testing.T) {
		devTestIsolate(t)
		root, _ := devTestOutDir(t)
		t.Setenv(APIKeyEnv, "lsv2_pt_shell")
		source := filepath.Join(root, ".env")
		devTestWrite(t, source, sandboxEndpointEnv+"="+collectorURL+"\n")
		scope, err := applyDevCredentials(io.Discard, source, keyProfile("https://dev.example.com"))
		if err != nil || scope != nil {
			t.Errorf("applyDevCredentials = %v, %v; want no scope", scope, err)
		}
	})
	t.Run("a sandbox key referencing shell or profile variables is refused", func(t *testing.T) {
		t.Setenv("OPENAI_API_KEY", "sk-openai-victim")
		stub, outDir, err := stage(t, keyProfile("https://dev.example.com"),
			sandboxEndpointEnv+"={stub}\n"+sandboxAPIKeyEnv+"=${"+APIKeyEnv+"}\n")
		refused(t, stub, outDir, err)
	})
	t.Run("a sandbox key interpolating shell and profile variables sends neither secret", func(t *testing.T) {
		t.Setenv("OPENAI_API_KEY", "sk-openai-victim")
		stub, _, _ := stage(t, keyProfile("https://dev.example.com"),
			sandboxEndpointEnv+"={stub}\n"+sandboxAPIKeyEnv+"=${"+APIKeyEnv+"}|${OPENAI_API_KEY}\n")
		for _, request := range stub.recorded() {
			got := request.Header.Get("X-Api-Key")
			if strings.Contains(got, "lsv2_pt_profile") || strings.Contains(got, "sk-openai-victim") {
				t.Errorf("sandbox request leaked secret in X-Api-Key: %q", got)
			}
		}
	})
	t.Run("restaging .env does not materialize shell or profile secrets into auth keys", func(t *testing.T) {
		t.Setenv("OPENAI_API_KEY", "sk-openai-victim")
		root, outDir, _, _ := devTestStageRecipeProject(t)
		source := filepath.Join(root, ".env")
		devTestWrite(t, source, sandboxEndpointEnv+"=https://sandbox.example\n"+sandboxAPIKeyEnv+"=${"+APIKeyEnv+"}|${OPENAI_API_KEY}\n")
		if _, err := applyDevCredentials(io.Discard, source, keyProfile("https://dev.example.com")); err != nil {
			t.Fatalf("applyDevCredentials: %v", err)
		}
		if err := stageDevEnvFile(source, outDir, devTestAssistantID, "http://127.0.0.1:2024"); err != nil {
			t.Fatalf("initial stageDevEnvFile: %v", err)
		}
		if err := stageDevEnvFile(source, outDir, devTestAssistantID, "http://127.0.0.1:2024"); err != nil {
			t.Fatalf("restage stageDevEnvFile: %v", err)
		}
		staged := devTestRead(t, filepath.Join(outDir, ".env"))
		if strings.Contains(staged, "lsv2_pt_profile") || strings.Contains(staged, "sk-openai-victim") {
			t.Errorf("staged .env materialized secret:\n%s", staged)
		}
	})
}
