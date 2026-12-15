package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

func TestMDADeployRejectsBadFlagValuesBeforeAnyRequest(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"wait timeout of zero", []string{"--wait-timeout-seconds", "0"}, "invalid value '0' for '--wait-timeout-seconds <WAIT_TIMEOUT_SECONDS>': 0 is not in 1..=3600"},
		{"wait timeout over an hour", []string{"--wait-timeout-seconds", "3601"}, "3601 is not in 1..=3600"},
		{"unknown server type", []string{"--agent-server-type", "huge"}, "huge"},
		{"unknown server type through the alias", []string{"--deployment-type", "huge"}, "huge"},
		{"unknown context strategy", []string{"--context-strategy", "merge"}, "merge"},
		{"unknown agent environment", []string{"--agent-environment", "qa"}, "qa"},
		{"empty name", []string{"--name", ""}, "name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			backend := newMDADeleteBackend(t)
			mdaDeleteSetup(t, backend)
			_, stderr, err := runMDAConnections(t, "", append([]string{"mda", "deploy", "--host-url", backend.URL}, tc.args...)...)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q\nstderr:\n%s", err, tc.want, stderr)
			}
			if code := exitcode.For(err); code != exitcode.Input {
				t.Errorf("exit code = %d, want %d", code, exitcode.Input)
			}
			if writes := backend.writes(); len(writes) != 0 {
				t.Errorf("writes: %v", writes)
			}
		})
	}
}

func TestMDADeployNeedsAProjectDirectory(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	_, stderr, err := runMDAConnections(t, "", "mda", "deploy", filepath.Join(t.TempDir(), "missing"), "--yes", "--no-wait", "--host-url", backend.URL)
	if err == nil {
		t.Fatalf("a missing project directory was accepted\nstderr:\n%s", stderr)
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}

func TestMDADeployTakesAtMostOnePath(t *testing.T) {
	backend := newMDADeleteBackend(t)
	mdaDeleteSetup(t, backend)
	if _, _, err := runMDAConnections(t, "", "mda", "deploy", "a", "b"); err == nil {
		t.Fatal("two paths were accepted")
	}
	if writes := backend.writes(); len(writes) != 0 {
		t.Errorf("writes: %v", writes)
	}
}
