package cmd

import (
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

const mdaChatTestThread = "11111111-1111-4111-8111-111111111111"

// mdaChatBackend is a stand-in Agent Server that answers every message with
// "Hi!" and records the requests it was sent.
type mdaChatBackend struct {
	*httptest.Server
	mu       sync.Mutex
	requests []*http.Request
	bodies   []string
}

func newMDAChatBackend(t *testing.T) *mdaChatBackend {
	t.Helper()
	backend := &mdaChatBackend{}
	backend.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		backend.mu.Lock()
		backend.requests = append(backend.requests, r)
		backend.bodies = append(backend.bodies, string(body))
		backend.mu.Unlock()
		switch {
		case r.URL.Path == "/ok":
			_, _ = io.WriteString(w, `{"ok":true}`)
		case r.URL.Path == "/threads":
			_, _ = io.WriteString(w, `{"thread_id":"`+mdaChatTestThread+`"}`)
		case strings.HasSuffix(r.URL.Path, "/state"):
			_, _ = io.WriteString(w, `{"values":{"messages":[]},"tasks":[]}`)
		case strings.HasSuffix(r.URL.Path, "/runs/stream"):
			_, _ = io.WriteString(w, "event: messages\ndata: [{\"type\":\"AIMessageChunk\",\"content\":\"Hi!\"},{}]\n\nevent: values\ndata: {\"messages\":[]}\n\n")
		default:
			_, _ = io.WriteString(w, `{"thread_id":"`+mdaChatTestThread+`","interrupts":{}}`)
		}
	}))
	t.Cleanup(backend.Close)
	return backend
}

func (b *mdaChatBackend) routes() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	routes := make([]string, 0, len(b.requests))
	for _, r := range b.requests {
		routes = append(routes, r.Method+" "+r.URL.Path)
	}
	return routes
}

// mdaChatStdin makes input the process stdin for the test.
func mdaChatStdin(t *testing.T, input string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte(input), 0o600); err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdin
	os.Stdin = file
	t.Cleanup(func() {
		os.Stdin = old
		_ = file.Close()
	})
}

// mdaChatClosedURL is a local URL nothing listens on.
func mdaChatClosedURL(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	url := "http://" + listener.Addr().String()
	_ = listener.Close()
	return url
}

// mdaChatStagedProject is a directory whose dev server staged apiURL.
func mdaChatStagedProject(t *testing.T, apiURL string) string {
	t.Helper()
	dir := t.TempDir()
	writeMDABuildFile(t, dir, ".mda/dev/.env", "MDA_PUBLIC_API_URL="+apiURL+"\nMDA_ASSISTANT_ID=staged-agent\n")
	return dir
}

// Chat talks to the server --url names, and sends it none of this CLI's
// LangSmith credentials: not the environment's key, not the profile's.
func TestMDAChatSendsNoCredentialsToTheAgentServer(t *testing.T) {
	resetClaudeGlobals(t)
	writeClaudeTestConfig(t, `"api_key": "lsv2_pt_profile", "api_url": "https://dev.example.com", "workspace_id": "ws-profile"`)
	t.Setenv("LANGSMITH_API_KEY", "lsv2_pt_parityfake")
	t.Setenv("LANGSMITH_WORKSPACE_ID", "ws-env")
	t.Setenv("NO_COLOR", "1")
	backend := newMDAChatBackend(t)
	t.Chdir(t.TempDir())
	mdaChatStdin(t, "hello\n/exit\n")

	out, err := executeCommand(t, "mda", "chat", "--url", backend.URL, "--assistant", "my-agent", "-t", mdaChatTestThread)
	if err != nil {
		t.Fatalf("mda chat: %v\n%s", err, out)
	}
	for _, want := range []string{
		"│  Agent Server: " + backend.URL + "\n",
		"│  Assistant: my-agent\n",
		"│  Thread: " + mdaChatTestThread + "\n",
		"❯ hello\n\nHi!\n\n",
		"Resume this conversation with mda chat --url ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("session is missing %q:\n%s", want, out)
		}
	}
	wantRoutes := []string{
		"GET /threads/" + mdaChatTestThread,
		"GET /threads/" + mdaChatTestThread + "/state",
		"GET /threads/" + mdaChatTestThread + "/state",
		"POST /threads/" + mdaChatTestThread + "/runs/stream",
	}
	if got := backend.routes(); strings.Join(got, "\n") != strings.Join(wantRoutes, "\n") {
		t.Fatalf("requests = %v, want %v", got, wantRoutes)
	}
	if !strings.Contains(backend.bodies[3], `"assistant_id":"my-agent"`) {
		t.Errorf("run body = %s", backend.bodies[3])
	}
	for _, r := range backend.requests {
		for name, values := range r.Header {
			switch name {
			case "Accept", "Accept-Encoding", "Content-Type", "Content-Length", "User-Agent":
			default:
				t.Errorf("%s %s carried header %s", r.Method, r.URL.Path, name)
			}
			for _, value := range values {
				if strings.Contains(value, "lsv2_") || strings.Contains(value, "ws-") {
					t.Errorf("%s %s header %s carries a LangSmith setting", r.Method, r.URL.Path, name)
				}
			}
		}
	}
}

// Without --url, chat attaches to the dev server the project staged.
func TestMDAChatAttachesToTheStagedDevServer(t *testing.T) {
	resetClaudeGlobals(t)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("NO_COLOR", "1")
	backend := newMDAChatBackend(t)
	dir := mdaChatStagedProject(t, backend.URL)
	// A packaged mda is there, and is not used while a server answers.
	binDir := t.TempDir()
	fake := fakeMDA(t, binDir, "mda")
	t.Setenv(envMDABin, filepath.Join(binDir, "mda"))
	mdaChatStdin(t, "/exit\n")

	out, err := executeCommand(t, "mda", "chat", dir)
	if err != nil {
		t.Fatalf("mda chat: %v\n%s", err, out)
	}
	if !strings.Contains(out, "│  Assistant: staged-agent\n") || strings.Contains(out, "--url") {
		t.Errorf("session:\n%s", out)
	}
	wantRoutes := []string{"GET /ok", "POST /threads", "GET /threads/" + mdaChatTestThread + "/state"}
	if got := backend.routes(); strings.Join(got, "\n") != strings.Join(wantRoutes, "\n") {
		t.Fatalf("requests = %v, want %v", got, wantRoutes)
	}
	if _, err := os.Stat(fake); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the packaged mda ran: %v", err)
	}
}

// Without --url and with no dev server up, chat starts one itself: the
// packaged mda is not run, and a directory the server cannot be built for
// fails with that reason.
func TestMDAChatStartsTheDevServerItself(t *testing.T) {
	resetClaudeGlobals(t)
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
	t.Setenv("LANGSMITH_WORKSPACE_ID", "")
	t.Setenv("LANGSMITH_TENANT_ID", "")
	dir := mdaChatStagedProject(t, mdaChatClosedURL(t))
	t.Chdir(dir)
	binDir := t.TempDir()
	seen := fakeMDA(t, binDir, "mda")
	t.Setenv(envMDABin, filepath.Join(binDir, "mda"))

	out, err := executeCommand(t, "mda", "chat")
	if err == nil || !strings.Contains(err.Error(), "is not a Managed Deep Agent project") {
		t.Fatalf("got %v\n%s", err, out)
	}
	if code := exitcode.For(err); code != exitcode.Input {
		t.Errorf("exit code = %d, want %d", code, exitcode.Input)
	}
	if !strings.Contains(out, "No local dev server is running — starting one for this session") {
		t.Errorf("output lacks the starting line:\n%s", out)
	}
	if _, err := os.Stat(seen); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the packaged mda ran: %v", err)
	}
}

func TestMDAChatFlags(t *testing.T) {
	resetClaudeGlobals(t)
	t.Chdir(t.TempDir())
	writeMDABuildFile(t, ".", "custom.env", "X=1\n")

	_, err := executeCommand(t, "mda", "chat", "--env-file", "custom.env", "--url", "http://127.0.0.1:1")
	if err == nil || !strings.Contains(err.Error(), "[env-file url]") {
		t.Errorf("--env-file with --url: %v", err)
	}
	_, err = executeCommand(t, "mda", "chat", "--env-file", "missing.env")
	if err == nil || exitcode.For(err) != exitcode.Input {
		t.Errorf("missing --env-file: %v", err)
	}
	_, err = executeCommand(t, "mda", "chat", "--url", "")
	if err == nil {
		t.Error("an empty --url was accepted")
	}
	_, err = executeCommand(t, "mda", "chat", "one", "two")
	if err == nil {
		t.Error("two paths were accepted")
	}
	_, err = executeCommand(t, "mda", "chat", "--url", "http://127.0.0.1:1", "--thread", "not-a-uuid")
	if err == nil || exitcode.For(err) != exitcode.Input {
		t.Errorf("a thread that is not a UUID: %v", err)
	}
}
