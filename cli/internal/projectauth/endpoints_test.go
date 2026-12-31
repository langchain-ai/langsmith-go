package projectauth

import (
	"bytes"
	"testing"
)

func TestResolveAPIBases(t *testing.T) {
	cases := []struct {
		endpoint, host, platform string
	}{
		{"", "https://api.host.langchain.com", "https://api.smith.langchain.com"},
		// Local nginx fronts Fleet; Deployments are on the host backend.
		{"http://localhost:1980/", DefaultLocalHostBackendURL, "http://localhost:1980"},
		{"https://beta.api.smith.langchain.com", "https://beta.api.host.langchain.com", "https://beta.api.smith.langchain.com"},
		{"https://eu.api.host.langchain.com", "https://eu.api.host.langchain.com", "https://eu.api.smith.langchain.com"},
		{"https://api.host.langchain.com.", "https://api.host.langchain.com.", "https://api.smith.langchain.com"},
		{"https://eu.api.smith.langchain.com.", "https://eu.api.host.langchain.com", "https://eu.api.smith.langchain.com."},
		{"http://langsmith.localhost/", "http://langsmith.localhost/api-host", "http://langsmith.localhost"},
		{"http://localhost:21980", "http://localhost:21980/api-host", "http://localhost:21980"},
		{"https://langsmith.example.com/api/v1/", "https://langsmith.example.com/api-host", "https://langsmith.example.com/api/v1"},
		// host.langchain.com outside the hostname must not skip self-hosted /api-host derivation.
		{"http://127.0.0.1:9100/host.langchain.com/secret", "http://127.0.0.1:9100/host.langchain.com/secret/api-host", "http://127.0.0.1:9100/host.langchain.com/secret"},
		{"https://host.langchain.com.attacker.example", "https://host.langchain.com.attacker.example/api-host", "https://host.langchain.com.attacker.example"},
		{"https://evilhost.langchain.com", "https://evilhost.langchain.com/api-host", "https://evilhost.langchain.com"},
	}
	for _, tc := range cases {
		host, platform := ResolveAPIBases(tc.endpoint)
		if host != tc.host || platform != tc.platform {
			t.Errorf("ResolveAPIBases(%q) = %q, %q; want %q, %q", tc.endpoint, host, platform, tc.host, tc.platform)
		}
	}
}

func TestResolvePlatformAPIURL(t *testing.T) {
	cases := []struct{ host, endpoint, want string }{
		{DefaultHostURL, "https://from-process-env.example.com", "https://from-process-env.example.com"},
		{DefaultHostURL, "https://langsmith.example.com/api/v1/", "https://langsmith.example.com"},
		{"https://eu.api.host.langchain.com", "", "https://eu.api.smith.langchain.com"},
		{"http://localhost:8300/", "", "http://localhost:8300"},
		{"", "   ", DefaultAPIURL},
	}
	for _, tc := range cases {
		if got := ResolvePlatformAPIURL(tc.host, tc.endpoint); got != tc.want {
			t.Errorf("ResolvePlatformAPIURL(%q, %q) = %q, want %q", tc.host, tc.endpoint, got, tc.want)
		}
	}
}

func TestURLDerivation(t *testing.T) {
	apiBase := map[string]string{
		"https://api.host.langchain.com":              "https://api.smith.langchain.com",
		"https://eu.api.host.langchain.com/":          "https://eu.api.smith.langchain.com",
		"https://beta.api.host.langchain.com":         "https://beta.api.smith.langchain.com",
		"https://dev.api.host.langchain.com":          "https://dev.api.smith.langchain.com",
		"http://localhost:8080":                       "",
		"https://example.com":                         "",
		"https://evilhost.langchain.com":              "",
		"https://evilhost.langchain.com.":             "",
		"https://api.host.langchain.com..":            "",
		"https://host.langchain.com.attacker.example": "",
	}
	for input, want := range apiBase {
		if got, _ := LangsmithAPIBaseURL(input); got != want {
			t.Errorf("LangsmithAPIBaseURL(%q) = %q, want %q", input, got, want)
		}
	}
	hostBackend := map[string]string{
		"https://api.smith.langchain.com":      "https://api.host.langchain.com",
		"https://eu.api.smith.langchain.com/":  "https://eu.api.host.langchain.com",
		"https://beta.api.smith.langchain.com": "https://beta.api.host.langchain.com",
		// Dashboard hosts are not platform API origins.
		"https://smith.langchain.com": "",
	}
	for input, want := range hostBackend {
		if got, _ := LangsmithHostBackendURL(input); got != want {
			t.Errorf("LangsmithHostBackendURL(%q) = %q, want %q", input, got, want)
		}
	}
	selfHosted := map[string]bool{
		"https://langsmith.example.com/api-host":       true,
		"https://langsmith.example.com/base/api-host/": true,
		"https://api.host.langchain.com":               false,
		"https://langsmith.example.com/api-hosted":     false,
	}
	for input, want := range selfHosted {
		if got := IsSelfHostedHostBackendURL(input); got != want {
			t.Errorf("IsSelfHostedHostBackendURL(%q) = %v, want %v", input, got, want)
		}
	}
	const installation = "https://langsmith.example.com/base/api/v1?x=1#y"
	if got, _ := SelfHostedHostBackendURL(installation); got != "https://langsmith.example.com/base/api-host" {
		t.Errorf("SelfHostedHostBackendURL = %q", got)
	}
	if got, _ := SelfHostedPublicAPIBaseURL(installation); got != "https://langsmith.example.com/base/api" {
		t.Errorf("SelfHostedPublicAPIBaseURL = %q", got)
	}
}

func TestResolveEndpointsPrecedence(t *testing.T) {
	file := map[string]string{EndpointEnv: "https://eu.api.smith.langchain.com"}
	shell := map[string]string{EndpointEnv: "https://beta.api.smith.langchain.com"}
	profile := CLIAuth{ProfileName: "dev", ProfileAPIURL: "https://dev.api.smith.langchain.com"}
	pinned := profile
	pinned.ProfilePinned = true
	flagged := pinned
	flagged.APIURLFlag = "https://aws.api.smith.langchain.com"

	cases := []struct {
		name         string
		file, shell  map[string]string
		auth         CLIAuth
		hostOverride string
		want         Endpoints
	}{
		{"default", nil, nil, CLIAuth{}, "", Endpoints{"https://api.host.langchain.com", "https://api.smith.langchain.com"}},
		{"current profile", nil, nil, profile, "", Endpoints{"https://dev.api.host.langchain.com", "https://dev.api.smith.langchain.com"}},
		{"env file over the current profile", file, nil, profile, "", Endpoints{"https://eu.api.host.langchain.com", "https://eu.api.smith.langchain.com"}},
		{"shell over the env file", file, shell, profile, "", Endpoints{"https://beta.api.host.langchain.com", "https://beta.api.smith.langchain.com"}},
		{"--profile over the shell", file, shell, pinned, "", Endpoints{"https://dev.api.host.langchain.com", "https://dev.api.smith.langchain.com"}},
		{"--api-url over --profile", file, shell, flagged, "", Endpoints{"https://aws.api.host.langchain.com", "https://aws.api.smith.langchain.com"}},
		{"--host-url names the host, the endpoint the platform", file, nil, CLIAuth{}, " http://localhost:8300 ", Endpoints{"http://localhost:8300", "https://eu.api.smith.langchain.com"}},
		{"--host-url alone derives the platform", nil, nil, CLIAuth{}, "https://eu.api.host.langchain.com", Endpoints{"https://eu.api.host.langchain.com", "https://eu.api.smith.langchain.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.shell), Warn: &bytes.Buffer{}}
			if got := ResolveEndpoints(env, tc.auth, tc.hostOverride); got != tc.want {
				t.Errorf("ResolveEndpoints = %+v, want %+v", got, tc.want)
			}
		})
	}
}
