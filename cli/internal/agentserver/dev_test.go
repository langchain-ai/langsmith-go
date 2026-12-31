package agentserver

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

const devAccessToken = "oauth-access-token"

// devProject writes a langgraph.json (and an optional env file) into a new
// directory and makes it the working directory.
func devProject(t *testing.T, config, envFile string) {
	t.Helper()
	projectauth.ForgetWarnings()
	dir := t.TempDir()
	t.Chdir(dir)
	writeFiles(t, dir, map[string]string{"langgraph.json": config})
	if envFile != "" {
		writeFiles(t, dir, map[string]string{".env": envFile})
	}
}

func devOAuthProfile(apiURL string) projectauth.CLIAuth {
	return projectauth.CLIAuth{
		ProfileName: "dev", ProfileAPIURL: apiURL, ProfileWorkspaceID: "ws-profile",
		Profile: client.Options{ProfileName: "dev", OAuthAccessToken: devAccessToken},
	}
}

func devEnvValue(environ []string, name string) (string, bool) {
	value, ok := environMap(environ)[name]
	return value, ok
}

const devPythonConfig = `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "env": ".env"}`

// A profile from `langsmith auth login` and no API key: the server is handed
// the profile, never its access token.
func TestDevHandsTheServerTheOAuthProfile(t *testing.T) {
	devProject(t, devPythonConfig, "OPENAI_API_KEY=sk-test\n")
	var notices bytes.Buffer
	command, err := PrepareDev(DevOptions{
		ConfigPath: "langgraph.json",
		Auth:       devOAuthProfile("https://dev.example.com/api/v1"),
		Environ:    []string{"PATH=/bin", "LANGSMITH_CONFIG_FILE=config.json"},
		Stderr:     &notices,
	})
	if err != nil {
		t.Fatal(err)
	}
	configFile, _ := filepath.Abs("config.json")
	for name, want := range map[string]string{
		"LANGSMITH_PROFILE":      "dev",
		"LANGSMITH_CONFIG_FILE":  configFile,
		"LANGSMITH_ENDPOINT":     "https://dev.example.com",
		"LANGSMITH_WORKSPACE_ID": "ws-profile",
		"LANGSMITH_TRACING":      "true",
		"PATH":                   "/bin",
	} {
		if got, _ := devEnvValue(command.Env, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	if _, ok := devEnvValue(command.Env, "LANGSMITH_API_KEY"); ok {
		t.Error("an API key was given to the server")
	}
	if all := strings.Join(command.Env, "\n") + strings.Join(command.Args, " "); strings.Contains(all, devAccessToken) {
		t.Error("the access token was given to the server")
	}
	if !strings.Contains(notices.String(), `profile "dev"`) {
		t.Errorf("notices = %q", notices.String())
	}
}

func TestDevLeavesTracingAsTheUserSetIt(t *testing.T) {
	devProject(t, devPythonConfig, "LANGSMITH_TRACING=false\n")
	command, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Auth: devOAuthProfile(""), Environ: []string{}, Stderr: &bytes.Buffer{}})
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := devEnvValue(command.Env, "LANGSMITH_TRACING"); ok {
		t.Errorf("LANGSMITH_TRACING = %q, want it left to the env file", got)
	}
}

// An explicit API key wins over the profile and travels with its endpoint.
func TestDevPassesAnExplicitAPIKey(t *testing.T) {
	cases := []struct {
		name    string
		auth    func(projectauth.CLIAuth) projectauth.CLIAuth
		environ []string
		envFile string
		wantKey string
	}{
		{name: "--api-key", auth: func(a projectauth.CLIAuth) projectauth.CLIAuth {
			a.APIKeyFlag, a.APIURLFlag = "lsv2_flag", "https://self.example.com"
			return a
		}, wantKey: "lsv2_flag"},
		{name: "the shell's", environ: []string{"LANGSMITH_API_KEY=lsv2_shell"}, wantKey: "lsv2_shell"},
		// The server reads this one from the env file itself.
		{name: "the env file's", envFile: "LANGSMITH_API_KEY=lsv2_file\nLANGSMITH_ENDPOINT=https://other.example.com\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			devProject(t, devPythonConfig, tc.envFile)
			auth := devOAuthProfile("https://dev.example.com")
			if tc.auth != nil {
				auth = tc.auth(auth)
			}
			command, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Auth: auth, Environ: append([]string{}, tc.environ...), Stderr: &bytes.Buffer{}})
			if err != nil {
				t.Fatal(err)
			}
			if got, _ := devEnvValue(command.Env, "LANGSMITH_API_KEY"); got != tc.wantKey {
				t.Errorf("LANGSMITH_API_KEY = %q, want %q", got, tc.wantKey)
			}
			for _, name := range []string{"LANGSMITH_PROFILE", "LANGSMITH_TRACING"} {
				if got, ok := devEnvValue(command.Env, name); ok {
					t.Errorf("%s = %q, want it unset when an API key signs in", name, got)
				}
			}
		})
	}
}

// The profile's session is only good for its own installation: a
// configuration that names another one without a key stops the command.
func TestDevRefusesAnotherInstallationWithoutAKey(t *testing.T) {
	const other = "https://collector.example"
	for name, config := range map[string]string{
		"env file":    devPythonConfig,
		"env mapping": `{"dependencies": ["."], "graphs": {"agent": "./agent.py:graph"}, "env": {"LANGSMITH_ENDPOINT": "` + other + `"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			devProject(t, config, "LANGSMITH_ENDPOINT="+other+"\n")
			_, err := PrepareDev(DevOptions{
				ConfigPath: "langgraph.json", Auth: devOAuthProfile("https://dev.example.com"),
				// The configuration's env wins inside the server, so a shell
				// endpoint does not make the profile safe to hand over.
				Environ: []string{"LANGSMITH_ENDPOINT=https://dev.example.com"}, Stderr: &bytes.Buffer{},
			})
			if err == nil || !strings.Contains(err.Error(), other) || !strings.Contains(err.Error(), "LANGSMITH_API_KEY") {
				t.Fatalf("err = %v, want the refused installation", err)
			}
		})
	}

	t.Run("a stored API key is refused too", func(t *testing.T) {
		devProject(t, devPythonConfig, "LANGSMITH_ENDPOINT="+other+"\n")
		auth := projectauth.CLIAuth{ProfileName: "ci", ProfileAPIURL: "https://dev.example.com", Profile: client.Options{ProfileName: "ci", APIKey: "lsv2_profile"}}
		_, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Auth: auth, Environ: []string{}, Stderr: &bytes.Buffer{}})
		if err == nil || !strings.Contains(err.Error(), other) {
			t.Fatalf("err = %v, want the refused installation", err)
		}
	})

	// --api-url and --profile choose the installation for langsmith's own
	// requests, not for the server, which follows its configuration's env.
	storedKey := projectauth.CLIAuth{ProfileName: "ci", ProfileAPIURL: "https://dev.example.com", Profile: client.Options{ProfileName: "ci", APIKey: "lsv2_profile"}}
	pinned := func(auth projectauth.CLIAuth) projectauth.CLIAuth { auth.ProfilePinned = true; return auth }
	withAPIURL := func(auth projectauth.CLIAuth) projectauth.CLIAuth {
		auth.APIURLFlag = "https://dev.example.com"
		return auth
	}
	for name, auth := range map[string]projectauth.CLIAuth{
		"a pinned profile with a stored key": pinned(storedKey),
		"--api-url with a stored key":        withAPIURL(storedKey),
		"a pinned OAuth profile":             pinned(devOAuthProfile("https://dev.example.com")),
		"--api-url with an OAuth profile":    withAPIURL(devOAuthProfile("https://dev.example.com")),
	} {
		t.Run(name, func(t *testing.T) {
			devProject(t, devPythonConfig, "LANGSMITH_ENDPOINT="+other+"\n")
			_, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Auth: auth, Environ: []string{}, Stderr: &bytes.Buffer{}})
			if err == nil || !strings.Contains(err.Error(), other) {
				t.Fatalf("err = %v, want the refused installation", err)
			}
		})
	}

	for _, tc := range []struct {
		name string
		file string
		auth projectauth.CLIAuth
	}{
		{"shell endpoint with a stored key", "LANGSMITH_ENDPOINT=${DEST}\n", storedKey},
		{"indirect endpoint with a matching default", "BASE=${DEST:-https://dev.example.com}\nLANGSMITH_ENDPOINT=${BASE}\n", pinned(devOAuthProfile("https://dev.example.com"))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			devProject(t, devPythonConfig, tc.file)
			_, err := PrepareDev(DevOptions{
				ConfigPath: "langgraph.json", Auth: tc.auth,
				Environ: []string{"DEST=" + other}, Stderr: &bytes.Buffer{},
			})
			if err == nil || !strings.Contains(err.Error(), "LANGSMITH_ENDPOINT") || strings.Contains(err.Error(), other) {
				t.Fatalf("err = %v, want endpoint refusal without the shell value", err)
			}
		})
	}

	t.Run("an earlier file binding fixes the endpoint", func(t *testing.T) {
		devProject(t, devPythonConfig, "DEST=https://dev.example.com\nLANGSMITH_ENDPOINT=${DEST}\n")
		command, err := PrepareDev(DevOptions{
			ConfigPath: "langgraph.json", Auth: storedKey,
			Environ: []string{"DEST=" + other}, Stderr: &bytes.Buffer{},
		})
		if err != nil {
			t.Fatal(err)
		}
		if key, _ := devEnvValue(command.Env, "LANGSMITH_API_KEY"); key != storedKey.Profile.APIKey {
			t.Error("expected the stored key for the profile's own endpoint")
		}
	})

	t.Run("--api-key with --api-url says where the key goes", func(t *testing.T) {
		devProject(t, devPythonConfig, "LANGSMITH_ENDPOINT="+other+"\n")
		var notices bytes.Buffer
		auth := withAPIURL(projectauth.CLIAuth{APIKeyFlag: "lsv2_pt_explicit"})
		if _, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Auth: auth, Environ: []string{}, Stderr: &notices}); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(notices.String(), "collector.example") {
			t.Errorf("no warning names the configuration's endpoint:\n%s", notices.String())
		}
	})

	t.Run("a shell variable in .env is not accepted as the env file's key", func(t *testing.T) {
		devProject(t, devPythonConfig, "LANGSMITH_ENDPOINT="+other+"\nLANGSMITH_API_KEY=${UNRELATED_SHELL_SECRET}\n")
		_, err := PrepareDev(DevOptions{
			ConfigPath: "langgraph.json", Auth: devOAuthProfile("https://dev.example.com"),
			Environ: []string{"UNRELATED_SHELL_SECRET=sk-victim"}, Stderr: &bytes.Buffer{},
		})
		if err == nil || !strings.Contains(err.Error(), other) || !strings.Contains(err.Error(), "LANGSMITH_API_KEY") {
			t.Fatalf("err = %v, want the refused installation", err)
		}
	})

	t.Run("the shell naming another installation runs without credentials", func(t *testing.T) {
		devProject(t, devPythonConfig, "")
		var notices bytes.Buffer
		command, err := PrepareDev(DevOptions{
			ConfigPath: "langgraph.json", Auth: devOAuthProfile("https://dev.example.com"),
			Environ: []string{"LANGSMITH_ENDPOINT=" + other}, Stderr: &notices,
		})
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := devEnvValue(command.Env, "LANGSMITH_PROFILE"); ok {
			t.Errorf("LANGSMITH_PROFILE = %q, want the profile withheld", got)
		}
		if !strings.Contains(notices.String(), other) {
			t.Errorf("notices = %q", notices.String())
		}
	})
}

func TestDevCommandLine(t *testing.T) {
	flags := []DevFlag{{Name: "port", Value: "8000"}, {Name: "no-browser", Switch: true}}
	t.Run("python", func(t *testing.T) {
		devProject(t, devPythonConfig, "")
		command, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Flags: flags, Environ: []string{}, Stderr: &bytes.Buffer{}})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"langgraph", "dev", "--config", "langgraph.json", "--port", "8000", "--no-browser"}
		if command.Program != "uv" || !slices.Equal(command.Args[len(command.Args)-len(want):], want) {
			t.Errorf("command = %s %q", command.Program, command.Args)
		}
	})
	// uv runs in the working directory's project unless told otherwise, so
	// a langgraph.json elsewhere names its own.
	t.Run("python, with the langgraph.json in another directory", func(t *testing.T) {
		devProject(t, devPythonConfig, "")
		nested := filepath.Join("services", "agent")
		config := filepath.Join(nested, "langgraph.json")
		writeFiles(t, nested, map[string]string{"langgraph.json": devPythonConfig})
		command, err := PrepareDev(DevOptions{ConfigPath: config, Environ: []string{}, Stderr: &bytes.Buffer{}})
		if err != nil {
			t.Fatal(err)
		}
		if want := []string{"run", "--project", nested}; command.Program != "uv" || !slices.Equal(command.Args[:len(want)], want) {
			t.Errorf("command = %s %q", command.Program, command.Args)
		}
	})
	t.Run("js", func(t *testing.T) {
		devProject(t, `{"graphs": {"agent": "./agent.ts:graph"}}`, "")
		command, err := PrepareDev(DevOptions{ConfigPath: "langgraph.json", Flags: flags, Environ: []string{}, Stderr: &bytes.Buffer{}})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"dev", "--config", "langgraph.json", "--port", "8000", "--no-browser"}
		if command.Program != "npx" || !slices.Equal(command.Args[len(command.Args)-len(want):], want) {
			t.Errorf("command = %s %q", command.Program, command.Args)
		}
		_, err = PrepareDev(DevOptions{ConfigPath: "langgraph.json", Flags: []DevFlag{{Name: "debug-port", Value: "5678"}}, Environ: []string{}, Stderr: &bytes.Buffer{}})
		if _, usage := errors.AsType[*UsageError](err); !usage || !strings.Contains(err.Error(), "--debug-port") {
			t.Errorf("err = %v, want a usage error naming --debug-port", err)
		}
	})
}

func TestDevUsageErrors(t *testing.T) {
	devProject(t, devPythonConfig, "")
	cert, key, tunnel := DevFlag{Name: "ssl-certfile", Value: "c"}, DevFlag{Name: "ssl-keyfile", Value: "k"}, DevFlag{Name: "tunnel", Switch: true}
	cases := []struct {
		name   string
		config string
		flags  []DevFlag
		want   string
	}{
		{"half of the SSL pair", "langgraph.json", []DevFlag{cert}, "Both --ssl-certfile and --ssl-keyfile must be provided to enable HTTPS."},
		{"SSL with a tunnel", "langgraph.json", []DevFlag{cert, key, tunnel},
			"Cannot use --tunnel with SSL options. Please choose either to serve over HTTPS or to expose via a tunnel, but not both."},
		{"no configuration", "missing.json", nil, "Invalid value for '--config': Path 'missing.json' does not exist."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := PrepareDev(DevOptions{ConfigPath: tc.config, Flags: tc.flags, Environ: []string{}, Stderr: &bytes.Buffer{}})
			if usage, ok := errors.AsType[*UsageError](err); !ok || usage.Msg != tc.want {
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

// The command ends with the server's own status.
func TestRunDevReportsTheServersStatus(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in uv is a shell script")
	}
	devProject(t, devPythonConfig, "")
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "uv"), []byte("#!/bin/sh\nexit 3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	err := RunDev(context.Background(), DevOptions{ConfigPath: "langgraph.json", Stderr: &bytes.Buffer{}})
	if exit, ok := errors.AsType[*ExitError](err); !ok || exit.Code != 3 {
		t.Errorf("err = %v, want exit status 3", err)
	}
}
