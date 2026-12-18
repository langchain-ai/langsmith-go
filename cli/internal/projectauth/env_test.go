package projectauth

import (
	"bytes"
	"strings"
	"testing"
)

func processEnv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestResolvePreferred(t *testing.T) {
	removed := []string{"LANGCHAIN_WORKSPACE_ID"}
	cases := []struct {
		name     string
		override string
		file     map[string]string
		process  map[string]string
		want     string
		wantOK   bool
		wantErr  string
	}{
		{
			name:     "cli override wins",
			override: " ws-flag ",
			file:     map[string]string{WorkspaceIDEnv: "ws-file"},
			process:  map[string]string{WorkspaceIDEnv: "ws-shell"},
			want:     "ws-flag", wantOK: true,
		},
		{
			name:    "process beats the env file",
			file:    map[string]string{WorkspaceIDEnv: "ws-file"},
			process: map[string]string{WorkspaceIDEnv: "ws-shell"},
			want:    "ws-shell", wantOK: true,
		},
		{
			name:    "falls back to the env file when the process value is blank",
			file:    map[string]string{WorkspaceIDEnv: " ws-file "},
			process: map[string]string{WorkspaceIDEnv: "   "},
			want:    "ws-file", wantOK: true,
		},
		{
			name: "a removed alias is allowed when the preferred name is set",
			file: map[string]string{WorkspaceIDEnv: "ws-file", "LANGCHAIN_WORKSPACE_ID": "old"},
			want: "ws-file", wantOK: true,
		},
		{
			name:    "a removed alias alone is an error",
			process: map[string]string{"LANGCHAIN_WORKSPACE_ID": "old"},
			wantErr: "LANGCHAIN_WORKSPACE_ID is no longer supported; set LANGSMITH_WORKSPACE_ID or pass --workspace-id instead",
		},
		{name: "unset"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env := Env{File: tc.file, Process: processEnv(tc.process), Warn: &bytes.Buffer{}}
			got, ok, err := env.ResolvePreferred(WorkspaceIDEnv, removed, tc.override, WorkspaceFlagHint)
			if tc.wantErr != "" {
				if err == nil || err.Error() != tc.wantErr {
					t.Fatalf("error = %v, want %q", err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want || ok != tc.wantOK {
				t.Errorf("got %q, %v, %v; want %q, %v", got, ok, err, tc.want, tc.wantOK)
			}
		})
	}
}

func TestLookupWarnsOnceWhenTheShellShadowsTheEnvFile(t *testing.T) {
	var warnings bytes.Buffer
	env := Env{
		File:    map[string]string{"MDA_TEST_SHADOWED": "https://file.example.com", "MDA_TEST_SAME": "https://same.example.com/"},
		Process: processEnv(map[string]string{"MDA_TEST_SHADOWED": "https://shell.example.com", "MDA_TEST_SAME": "https://same.example.com"}),
		Warn:    &warnings,
	}
	for range 2 {
		value, origin, ok := env.LookupWithOrigin("MDA_TEST_SHADOWED")
		if value != "https://shell.example.com" || origin != EnvOriginShell || !ok {
			t.Fatalf("lookup = %q, %v, %v", value, origin, ok)
		}
	}
	// A trailing slash alone is not a difference.
	env.Lookup("MDA_TEST_SAME")
	got := warnings.String()
	if strings.Count(got, "MDA_TEST_SHADOWED is set in both your shell and .env") != 1 || strings.Contains(got, "MDA_TEST_SAME") {
		t.Errorf("warnings = %q", got)
	}
	// Values are often credentials: only the key is named.
	if strings.Contains(got, "example.com") {
		t.Errorf("warning leaks a value: %q", got)
	}
}
