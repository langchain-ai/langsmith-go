package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// mdaMemoryBackend is a LangSmith with my-agent deployed and one file already
// in its agent memory.
type mdaMemoryBackend struct {
	*httptest.Server
	mu      sync.Mutex
	commits []string
}

func newMDAMemoryBackend(t *testing.T) *mdaMemoryBackend {
	t.Helper()
	backend := &mdaMemoryBackend{}
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/auth/public":
			_, _ = io.WriteString(w, `{}`)
		case r.URL.Path == "/v2/deployments":
			_, _ = io.WriteString(w, `{"resources":[{"id":"dep-1","name":"my-agent"}]}`)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/my-agent/directories/commits"):
			body, _ := io.ReadAll(r.Body)
			backend.mu.Lock()
			backend.commits = append(backend.commits, string(body))
			backend.mu.Unlock()
			_, _ = io.WriteString(w, `{"commit":{"commit_hash":"c2"}}`)
		case strings.HasSuffix(r.URL.Path, "/my-agent/directories"):
			_, _ = io.WriteString(w, `{"commit_hash":"c1","files":{"memories/agent/kept.md":{"type":"file","content":"old"}}}`)
		case strings.HasSuffix(r.URL.Path, "/repos/-/my-agent"):
			_, _ = io.WriteString(w, `{"repo":{"repo_handle":"my-agent","tags":["managed-deepagents"]}}`)
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"detail":"Not Found"}`)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

// mdaMemorySetup moves into a project named my-agent whose memory file is
// memory, and returns a folder with one new and one already-uploaded file.
func mdaMemorySetup(t *testing.T, backend *mdaMemoryBackend, memory string) string {
	t.Helper()
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "`+backend.URL+`", "workspace_id": "ws-profile"`)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	noPackagedMDA(t)
	dir := mdaProject(t, "")
	files := map[string]string{
		"agent.ts":        "import { defineDeepAgent } from \"managed-deepagents\";\n\nexport const agent = defineDeepAgent({\n  name: \"my-agent\",\n  model: \"openai:gpt-5\",\n});\n",
		"notes/new.md":    "new",
		"notes/kept.md":   "changed locally",
		"notes/.DS_Store": "junk",
	}
	if memory != "" {
		files["memory.ts"] = memory
	}
	for rel, content := range files {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return filepath.Join(dir, "notes")
}

const mdaAgentMemory = "import { defineMemory, memoryLayer } from \"managed-deepagents\";\n\nexport const memory = defineMemory({ agent: memoryLayer() });\n"

func TestMDAMemoryUploadCommitsOnlyNewFiles(t *testing.T) {
	backend := newMDAMemoryBackend(t)
	folder := mdaMemorySetup(t, backend, mdaAgentMemory)

	stdout, stderr, err := runMDAConnections(t, "", "mda", "memory", "upload", folder, "--dry-run", "--host-url", backend.URL)
	if err != nil {
		t.Fatalf("dry run: %v\n%s", err, stderr)
	}
	for _, want := range []string{"Upload memories/agent/new.md", "Skip memories/agent/kept.md (memory already has it)"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("dry run stderr lacks %q:\n%s", want, stderr)
		}
	}
	if stdout != "" || len(backend.commits) != 0 || strings.Contains(stderr, ".DS_Store") {
		t.Errorf("dry run wrote: stdout %q, commits %v, stderr:\n%s", stdout, backend.commits, stderr)
	}

	_, stderr, err = runMDAConnections(t, "", "mda", "memory", "upload", folder, "--host-url", backend.URL)
	if err != nil {
		t.Fatalf("upload: %v\n%s", err, stderr)
	}
	if !strings.Contains(stderr, "Uploaded 1 memory file(s) to 'my-agent'.") {
		t.Errorf("stderr:\n%s", stderr)
	}
	if len(backend.commits) != 1 {
		t.Fatalf("commits = %v", backend.commits)
	}
	var commit struct {
		ParentCommit string                    `json:"parent_commit"`
		Files        map[string]map[string]any `json:"files"`
	}
	if err := json.Unmarshal([]byte(backend.commits[0]), &commit); err != nil {
		t.Fatal(err)
	}
	if commit.ParentCommit != "c1" || len(commit.Files) != 1 || commit.Files["memories/agent/new.md"]["content"] != "new" {
		t.Errorf("commit = %s", backend.commits[0])
	}
}

func TestMDAMemoryUploadNeedsAgentMemoryTurnedOn(t *testing.T) {
	backend := newMDAMemoryBackend(t)
	folder := mdaMemorySetup(t, backend, "")
	_, _, err := runMDAConnections(t, "", "mda", "memory", "upload", folder, "--host-url", backend.URL)
	if err == nil || !strings.Contains(err.Error(), "memory") {
		t.Fatalf("err = %v", err)
	}
	if len(backend.commits) != 0 {
		t.Errorf("commits = %v", backend.commits)
	}
}
