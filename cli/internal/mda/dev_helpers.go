package mda

// Port of the helpers `mda chat` uses from crates/mda/src/dev/mod.rs:
// dev_out_dir, dev_server_is_up and missing_model_api_key_warning. The dev
// command itself runs in the packaged mda.

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// devOutDir is the directory `mda dev` compiles into and serves from.
//
// Separate from `.mda/build` so a full compile by `mda build`, `mda deploy`,
// or `mda connections create` cannot wipe a running dev server's install.
func devOutDir(root string) string {
	return filepath.Join(root, ".mda", "dev")
}

// devServerIsUp reports whether a LangGraph dev server already answers at
// apiURL.
//
// `/ok` is the server's liveness probe. `/info` would also identify one, but
// `http.disable_meta` turns that route off, and a server configured that way
// still serves runs. The probe carries no credentials.
func devServerIsUp(ctx context.Context, apiURL string) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(apiURL, "/")+"/ok", nil)
	if err != nil {
		return false
	}
	setUnauthenticatedHeaders(request, false)
	response, err := newUnauthenticatedHTTPClient(2 * time.Second).Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 1<<20))
	return response.StatusCode >= 200 && response.StatusCode <= 299
}

// missingModelAPIKeyWarning is deploy's model-key preflight as a warning: the
// server still runs, and runs fail until the key is added. pickup says how
// the key takes effect. An agent file whose model cannot be read statically
// has nothing to check. envPath is the file the warning asks the author to
// add the key to.
func missingModelAPIKeyWarning(project *Project, env map[string]string, envPath, pickup string) (string, bool) {
	config, err := ReadAgentStaticConfig(project)
	if err != nil || !config.HasModel {
		return "", false
	}
	return modelAPIKeyWarning(config.Model, env, os.LookupEnv, envPath, pickup)
}

func modelAPIKeyWarning(model string, staged map[string]string, processEnv func(string) (string, bool), envPath, pickup string) (string, bool) {
	key, missing := missingLocalModelAPIKey(model, staged, processEnv)
	if !missing {
		return "", false
	}
	return missingModelAPIKeyMessage(model, key, envPath, pickup), true
}
