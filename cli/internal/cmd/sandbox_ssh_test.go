package cmd

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runAuthorizeKey runs the authorize-key script with the local shell, the way
// the sandbox runs it, against dir and returns the resulting authorized_keys.
func runAuthorizeKey(t *testing.T, dir, key string) string {
	t.Helper()
	argv := authorizeKeyCommand([]byte(key), dir)
	out, err := exec.Command(argv[0], argv[1:]...).CombinedOutput()
	require.NoError(t, err, string(out))
	b, err := os.ReadFile(filepath.Join(dir, "authorized_keys"))
	require.NoError(t, err)
	return string(b)
}

func TestAuthorizeKeyScript(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not available")
	}
	const keyA = "ssh-ed25519 AAAAkeyA alice@laptop"
	const keyB = "ssh-ed25519 AAAAkeyB service-b"

	t.Run("appends once and keeps existing keys", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), ".ssh")
		require.NoError(t, os.MkdirAll(dir, 0o700))
		// An existing last line without a trailing newline must not be joined.
		require.NoError(t, os.WriteFile(filepath.Join(dir, "authorized_keys"), []byte(keyA), 0o600))
		runAuthorizeKey(t, dir, keyB)
		assert.Equal(t, keyA+"\n"+keyB+"\n", runAuthorizeKey(t, dir, keyB))
	})

	t.Run("shell metacharacters in the key are data", func(t *testing.T) {
		dir := t.TempDir()
		key := `ssh-ed25519 AAAA $(touch pwned) ';touch pwned' "q"`
		assert.Equal(t, key+"\n", runAuthorizeKey(t, dir, key))
		assert.NoFileExists(t, "pwned")
	})
}

func TestSandboxSSHSetupCmd_AddsKeyViaExec(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	pubkeyPath := filepath.Join(home, "id_ed25519.pub")
	const pubkey = "ssh-ed25519 AAAAtest tester@host"
	require.NoError(t, os.WriteFile(pubkeyPath, []byte(pubkey+"\n"), 0o600))

	type execBody struct {
		Command   []string `json:"command"`
		RunConfig struct {
			User string `json:"user"`
		} `json:"run_config"`
	}
	var execs []execBody
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/sandboxes/boxes/my-vm":
			_, err := w.Write([]byte(`{"id":"box-id","name":"my-vm","status":"ready","dataplane_url":"` + tsURL(t, r) + `"}`))
			require.NoError(t, err)
		case r.Method == http.MethodPost && r.URL.Path == "/execute":
			var body execBody
			require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
			execs = append(execs, body)
			_, err := w.Write([]byte(`{"stdout":"ssh-ed25519 AAAAhost\n","stderr":"","exit_code":0}`))
			require.NoError(t, err)
		default: // includes file uploads, which would overwrite authorized_keys
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	})

	_, err := executeCommand(t, "--api-key", "test-key", "--api-url", ts.URL,
		"sandbox", "ssh-setup", "my-vm", "--identity", pubkeyPath)
	require.NoError(t, err)
	// Every setup command runs as root and as argv, so it needs neither the
	// sandbox's default user to be root nor bash in the image.
	require.NotEmpty(t, execs)
	for _, e := range execs {
		assert.Equal(t, "0", e.RunConfig.User)
	}
	want := authorizeKeyCommand([]byte(pubkey), "/root/.ssh")
	assert.Contains(t, execs, execBody{Command: want, RunConfig: struct {
		User string `json:"user"`
	}{User: "0"}})
}
