package mda

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestMissingModelKeyWarningNamesTheEnvFileAndReload(t *testing.T) {
	warning, missing := modelAPIKeyWarning("openai:gpt-6-luna", nil, noProcessEnv,
		"/work/my-agent/.env", "and `mda dev` reloads it on save. Runs fail until then.")
	want := "The agent model 'openai:gpt-6-luna' requires OPENAI_API_KEY in " +
		"/work/my-agent/.env. Add `OPENAI_API_KEY=...` to /work/my-agent/.env, and " +
		"`mda dev` reloads it on save. Runs fail until then."
	if !missing || warning != want {
		t.Fatalf("got %q, %v", warning, missing)
	}
}

func TestModelKeyInStagedEnvNeedsNoWarning(t *testing.T) {
	staged := map[string]string{"OPENAI_API_KEY": "sk-test"}
	if warning, missing := modelAPIKeyWarning("openai:gpt-6-luna", staged, noProcessEnv, ".env", "and `mda dev` reloads it on save. Runs fail until then."); missing {
		t.Fatalf("got %q", warning)
	}
}

func TestAClosedPortIsNotARunningDevServer(t *testing.T) {
	if devServerIsUp(context.Background(), closedLocalURL(t)) {
		t.Fatal("a closed port answered")
	}
}

// `mda chat` reuses a server that answers /ok, so this is what tells it not to
// look for one to start.
func TestAServerAnsweringOKIsARunningDevServer(t *testing.T) {
	var request string
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request = r.Method + " " + r.URL.Path
		_, _ = w.Write([]byte("{}"))
	}))
	defer backend.Close()
	if !devServerIsUp(context.Background(), backend.URL+"/") {
		t.Fatal("the server was not seen")
	}
	if request != "GET /ok" {
		t.Fatalf("got %q", request)
	}
	failing := httptest.NewServer(http.NotFoundHandler())
	defer failing.Close()
	if devServerIsUp(context.Background(), failing.URL) {
		t.Fatal("a server without /ok was taken for a dev server")
	}
}

func TestDevOutDirIsApartFromTheBuild(t *testing.T) {
	if got, want := devOutDir("proj"), filepath.Join("proj", ".mda", "dev"); got != want {
		t.Fatalf("got %q", got)
	}
}
