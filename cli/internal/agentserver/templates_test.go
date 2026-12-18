package agentserver

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// templateServer answers every download with a ZIP of files, and records the
// URLs asked for.
func templateServer(t *testing.T, status int, files map[string]string) (*http.Client, *[]string) {
	t.Helper()
	var body bytes.Buffer
	archive := zip.NewWriter(&body)
	for name, content := range files {
		w, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	var urls []string
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		urls = append(urls, r.URL.String())
		return &http.Response{
			StatusCode: status, Status: http.StatusText(status),
			Body: io.NopCloser(bytes.NewReader(body.Bytes())), Header: http.Header{},
		}, nil
	})}, &urls
}

func TestTemplateIDsMatchThePythonCLI(t *testing.T) {
	want := []string{
		"deep-agent-python", "deep-agent-js", "agent-python",
		"new-langgraph-project-python", "new-langgraph-project-js",
	}
	if got := TemplateIDs(); !slices.Equal(got, want) {
		t.Errorf("ids = %q, want %q", got, want)
	}
}

func TestNewExtractsTheTemplate(t *testing.T) {
	client, urls := templateServer(t, http.StatusOK, map[string]string{
		"new-langgraph-project-main/langgraph.json":   "{}",
		"new-langgraph-project-main/src/agent/app.py": "graph = None\n",
	})
	path := filepath.Join(t.TempDir(), "app")
	var out bytes.Buffer
	err := RunNew(context.Background(), NewOptions{
		Path: path, Template: "new-langgraph-project-python",
		In: strings.NewReader(""), Stdout: &out, Stderr: &out, Client: client,
	})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	const url = "https://github.com/langchain-ai/new-langgraph-project/archive/refs/heads/main.zip"
	if !slices.Equal(*urls, []string{url}) {
		t.Errorf("downloaded %q", *urls)
	}
	for _, name := range []string{"langgraph.json", "src/agent/app.py"} {
		if _, err := os.Stat(filepath.Join(path, name)); err != nil {
			t.Errorf("%s was not extracted: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(path, "new-langgraph-project-main")); err == nil {
		t.Error("the archive's top directory was left behind")
	}
	if !strings.HasSuffix(out.String(), "🎉 New project created at "+path+"\n") {
		t.Errorf("output = %q", out.String())
	}
}

func TestNewAsksForThePathAndTemplate(t *testing.T) {
	client, urls := templateServer(t, http.StatusOK, map[string]string{"x-main/langgraph.json": "{}"})
	t.Chdir(t.TempDir())
	var out bytes.Buffer
	// Path, an out-of-range template, the third template, then JS.
	err := RunNew(context.Background(), NewOptions{In: strings.NewReader("app\n9\n3\n2\n"), Stdout: &out, Stderr: &out, Client: client})
	if err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	if want := "https://github.com/langchain-ai/new-langgraphjs-project/archive/refs/heads/main.zip"; !slices.Equal(*urls, []string{want}) {
		t.Errorf("downloaded %q, want %q", *urls, want)
	}
	if _, err := os.Stat(filepath.Join("app", "langgraph.json")); err != nil {
		t.Error(err)
	}
	if !strings.Contains(out.String(), "❌ Invalid choice. Please try again.") {
		t.Errorf("output = %q", out.String())
	}
}

func TestNewRefusals(t *testing.T) {
	client, urls := templateServer(t, http.StatusOK, nil)
	t.Run("a directory with files in it", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{"keep.txt": "mine"})
		var out bytes.Buffer
		err := RunNew(context.Background(), NewOptions{Path: dir, Template: "agent-python", In: strings.NewReader(""), Stdout: &out, Stderr: &out, Client: client})
		if !errors.Is(err, ErrReported) || !strings.Contains(out.String(), "already exists and is not empty") {
			t.Errorf("err = %v, output = %q", err, out.String())
		}
	})
	t.Run("an unknown template", func(t *testing.T) {
		var out bytes.Buffer
		err := RunNew(context.Background(), NewOptions{Path: filepath.Join(t.TempDir(), "app"), Template: "nope", In: strings.NewReader(""), Stdout: &out, Stderr: &out, Client: client})
		if !errors.Is(err, ErrReported) || !strings.Contains(out.String(), "Template 'nope' not found.") || !strings.Contains(out.String(), "- agent-python: ") {
			t.Errorf("err = %v, output = %q", err, out.String())
		}
	})
	if len(*urls) != 0 {
		t.Errorf("downloaded %q before refusing", *urls)
	}

	t.Run("a file that would land outside the project", func(t *testing.T) {
		escaping, _ := templateServer(t, http.StatusOK, map[string]string{"../outside.txt": "x"})
		root := t.TempDir()
		var out bytes.Buffer
		err := RunNew(context.Background(), NewOptions{Path: filepath.Join(root, "app"), Template: "agent-python", In: strings.NewReader(""), Stdout: &out, Stderr: &out, Client: escaping})
		if err == nil {
			t.Fatal("the archive was extracted")
		}
		if _, statErr := os.Stat(filepath.Join(root, "outside.txt")); statErr == nil {
			t.Error("a file was written outside the project")
		}
	})
	t.Run("a failed download", func(t *testing.T) {
		missing, _ := templateServer(t, http.StatusNotFound, nil)
		var out bytes.Buffer
		err := RunNew(context.Background(), NewOptions{Path: filepath.Join(t.TempDir(), "app"), Template: "agent-python", In: strings.NewReader(""), Stdout: &out, Stderr: &out, Client: missing})
		if !errors.Is(err, ErrReported) || !strings.Contains(out.String(), "Failed to download repository") {
			t.Errorf("err = %v, output = %q", err, out.String())
		}
	})
}
