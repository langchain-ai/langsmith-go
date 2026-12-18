package projectauth

import (
	"bytes"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func TestResolveCredentialsPrecedence(t *testing.T) {
	const envPath = "/project/.env"
	oauth := CLIAuth{ProfileName: "dev", Profile: client.Options{ProfileName: "dev"}}
	keyed := CLIAuth{ProfileName: "ci", Profile: client.Options{ProfileName: "ci", APIKey: "lsv2_pt_profile"}}
	flagged := oauth
	flagged.APIKeyFlag = "lsv2_pt_flag"
	file := map[string]string{APIKeyEnv: "lsv2_pt_file"}
	shell := map[string]string{APIKeyEnv: "lsv2_pt_shell"}

	cases := []struct {
		name        string
		file, shell map[string]string
		auth        CLIAuth
		want        Credentials
	}{
		{"--api-key first", file, shell, flagged, Credentials{client.Options{APIKey: "lsv2_pt_flag"}, CredentialSource{Kind: SourceFlag}}},
		{"shell key over the env file", file, shell, oauth, Credentials{client.Options{APIKey: "lsv2_pt_shell"}, CredentialSource{Kind: SourceProcessEnv}}},
		{"env file key over the profile", file, nil, oauth, Credentials{client.Options{APIKey: "lsv2_pt_file"}, CredentialSource{Kind: SourceEnvFile, EnvPath: envPath}}},
		{"oauth profile", nil, nil, oauth, Credentials{client.Options{ProfileName: "dev"}, CredentialSource{Kind: SourceProfile, Profile: "dev"}}},
		{"api key profile", nil, nil, keyed, Credentials{client.Options{ProfileName: "ci", APIKey: "lsv2_pt_profile"}, CredentialSource{Kind: SourceProfile, Profile: "ci"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			got, err := ResolveCredentials(env, envPath, tc.auth)
			if err != nil || got != tc.want {
				t.Errorf("ResolveCredentials = %+v, %v; want %+v", got, err, tc.want)
			}
		})
	}
}

func TestResolveCredentialsFailures(t *testing.T) {
	none := Env{Process: processEnv(nil), Warn: &bytes.Buffer{}}
	_, err := ResolveCredentials(none, "/project/.env", CLIAuth{})
	if err == nil || exitcode.For(err) != exitcode.Auth {
		t.Fatalf("no credentials: err = %v, exit code %d", err, exitcode.For(err))
	}
	for _, want := range []string{"langsmith auth login", "LANGSMITH_API_KEY", "/project/.env"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("no-credentials message lacks %q: %s", want, err)
		}
	}

	removed := Env{Process: processEnv(map[string]string{"LANGCHAIN_API_KEY": "old"}), Warn: &bytes.Buffer{}}
	_, err = ResolveCredentials(removed, "/project/.env", CLIAuth{ProfileName: "dev", Profile: client.Options{ProfileName: "dev"}})
	if err == nil || err.Error() != "LANGCHAIN_API_KEY is no longer supported; set LANGSMITH_API_KEY instead (same value, renamed)" {
		t.Errorf("removed alias: err = %v", err)
	}
}

func TestResolveWorkspaceIDPrecedence(t *testing.T) {
	auth := CLIAuth{WorkspaceFlag: "ws-global", ProfileWorkspaceID: "ws-profile"}
	noGlobal := CLIAuth{ProfileWorkspaceID: "ws-profile"}
	otherInstallation := CLIAuth{ProfileName: "prod", ProfileAPIURL: "https://prod.example.com", ProfileWorkspaceID: "ws-profile"}
	cases := []struct {
		name        string
		flag        string
		file, shell map[string]string
		auth        CLIAuth
		// profileCredentials: the credentials are the profile's own.
		profileCredentials bool
		want               string
		wantErr            string
	}{
		{name: "--workspace-id first", flag: "ws-flag", auth: auth, shell: map[string]string{WorkspaceIDEnv: "ws-shell"}, want: "ws-flag"},
		{name: "--workspace next", auth: auth, shell: map[string]string{WorkspaceIDEnv: "ws-shell"}, want: "ws-global"},
		{name: "shell over the env file", auth: noGlobal, shell: map[string]string{WorkspaceIDEnv: "ws-shell"}, file: map[string]string{WorkspaceIDEnv: "ws-file"}, want: "ws-shell"},
		{name: "env file over the profile", auth: noGlobal, file: map[string]string{WorkspaceIDEnv: "ws-file"}, want: "ws-file"},
		{name: "LANGSMITH_TENANT_ID in the shell", auth: noGlobal, shell: map[string]string{"LANGSMITH_TENANT_ID": "ws-tenant"}, want: "ws-tenant"},
		{name: "profile last", auth: noGlobal, want: "ws-profile"},
		{name: "none", auth: CLIAuth{}, want: ""},
		{name: "profile workspace with the profile's credentials wherever they go", auth: otherInstallation, profileCredentials: true,
			shell: map[string]string{EndpointEnv: "https://staging.example.com"}, want: "ws-profile"},
		{name: "profile workspace with another key on the profile's installation", auth: otherInstallation,
			file: map[string]string{APIKeyEnv: "lsv2_pt_file", EndpointEnv: "https://PROD.example.com/"}, want: "ws-profile"},
		{name: "no profile workspace for the env file's key and installation", auth: otherInstallation,
			file: map[string]string{APIKeyEnv: "lsv2_pt_file", EndpointEnv: "https://staging.example.com"}, want: ""},
		{name: "no profile workspace for a shell key on the shell's installation", auth: otherInstallation,
			shell: map[string]string{APIKeyEnv: "lsv2_pt_shell", EndpointEnv: "https://staging.example.com"}, want: ""},
		{name: "no profile workspace on --api-url's installation", auth: func() CLIAuth {
			a := otherInstallation
			a.APIKeyFlag, a.APIURLFlag = "lsv2_pt_flag", "https://staging.example.com"
			return a
		}(), want: ""},
		{name: "LANGSMITH_TENANT_ID in the env file is refused", auth: noGlobal, file: map[string]string{"LANGSMITH_TENANT_ID": "ws-tenant"},
			wantErr: "LANGSMITH_TENANT_ID is no longer supported; set LANGSMITH_WORKSPACE_ID or pass --workspace-id instead"},
		{name: "a removed alias is refused", auth: noGlobal, shell: map[string]string{"LANGCHAIN_TENANT_ID": "old"},
			wantErr: "LANGCHAIN_TENANT_ID is no longer supported; set LANGSMITH_WORKSPACE_ID or pass --workspace-id instead"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			got, err := ResolveWorkspaceID(env, tc.auth, "", tc.profileCredentials, tc.flag, WorkspaceFlagHint)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("workspace = %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}
