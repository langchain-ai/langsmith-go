package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const generatedOutputQueueBody = `{"id":"11111111-1111-1111-1111-111111111111","name":"my-queue"}`

// queueGetAPI answers every request with status and body, and counts them.
func queueGetAPI(t *testing.T, status int, body string, requests *int) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts
}

func runQueueGet(t *testing.T, serverURL string, extra ...string) (stdout, stderr string, exitCode int) {
	t.Helper()
	args := append([]string{"--api-url", serverURL, "--api-key", "k", "annotation-queues", "get",
		"--queue-id", "11111111-1111-1111-1111-111111111111"}, extra...)
	stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, args...)
	if err != nil {
		t.Fatalf("annotation-queues get: %v", err)
	}
	return stdout, stderr, exitCode
}

func TestGeneratedOutputWritesTheFile(t *testing.T) {
	var want any
	if err := json.Unmarshal([]byte(generatedOutputQueueBody), &want); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string // the file path is appended
		yaml bool
	}{
		{"default format", []string{"--output"}, false},
		{"shorthand", []string{"-o"}, false},
		{"format json", []string{"--format", "json", "--output"}, false},
		{"json flag", []string{"--json", "--output"}, false},
		{"jq keeps full data", []string{"--jq", ".name", "--output"}, false},
		{"last flag wins", []string{"-o", "ignored.json", "--output"}, false},
		{"format yaml", []string{"--format", "yaml", "--output"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				isolateGeneratedAuth(t)
				// Color is forced on, as it is for a terminal; the file still gets plain text.
				t.Setenv("FORCE_COLOR", "1")
				var requests int
				ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
				dir := t.TempDir()
				path := filepath.Join(dir, "queue.out")
				stdout, stderr, exitCode := runQueueGet(t, ts.URL, append(tc.args, path)...)
				if exitCode != 0 {
					t.Fatalf("exit code %d; stderr:\n%s", exitCode, stderr)
				}
				if strings.TrimSpace(stdout) != "" {
					t.Errorf("stdout = %q, want nothing: the result goes to the file", stdout)
				}
				if !strings.Contains(stderr, `"status": "written"`) {
					t.Errorf("stderr = %q, want the written status", stderr)
				}
				if _, err := os.Stat(filepath.Join(dir, "ignored.json")); err == nil {
					t.Error("wrote the file named by an earlier -o")
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read output file: %v", err)
				}
				if strings.Contains(string(data), "\x1b[") {
					t.Fatalf("file has ANSI color codes: %q", data)
				}
				if tc.yaml {
					if json.Valid(data) || !strings.Contains(string(data), "name: my-queue") {
						t.Errorf("file = %s, want YAML", data)
					}
					return
				}
				var got any
				if err := json.Unmarshal(data, &got); err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("file = %s (err %v), want %s", data, err, generatedOutputQueueBody)
				}
			})
		})
	}
}

func TestGeneratedOutputWritesListsAsOneJSONArray(t *testing.T) {
	for _, tc := range []struct {
		name  string
		total int
		args  []string
		want  string
	}{
		{"default format", 2, nil, `[{"id":"item-1"},{"id":"item-2"}]`},
		{"format json", 2, []string{"--format", "json"}, `[{"id":"item-1"},{"id":"item-2"}]`},
		{"empty", 0, nil, `[]`},
		{"jsonl stays one item per line", 2, []string{"--format", "jsonl"}, "{\"id\":\"item-1\"}\n{\"id\":\"item-2\"}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				isolateGeneratedAuth(t)
				t.Setenv("FORCE_COLOR", "1")
				var requests []string
				ts := pagedListAPI(t, "/api/v1/repos", "repos", tc.total, &requests)
				path := filepath.Join(t.TempDir(), "repos.json")
				args := append([]string{"--api-url", ts.URL, "--api-key", "k", "repos", "list", "--output", path}, tc.args...)
				stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, args...)
				if err != nil || exitCode != 0 {
					t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
				}
				if strings.TrimSpace(stdout) != "" {
					t.Errorf("stdout = %q, want nothing", stdout)
				}
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatalf("read output file: %v", err)
				}
				if strings.Contains(string(data), "\x1b[") {
					t.Fatalf("file has ANSI color codes: %q", data)
				}
				got := strings.TrimSpace(string(data))
				if json.Valid([]byte(tc.want)) {
					var compact strings.Builder
					if err := json.NewEncoder(&compact).Encode(json.RawMessage(data)); err != nil {
						t.Fatalf("file is not one JSON document: %v\n%s", err, data)
					}
					got = strings.TrimSpace(compact.String())
				}
				if got != tc.want {
					t.Errorf("file = %s, want %s", got, tc.want)
				}
			})
		})
	}
}

func TestGeneratedOutputLeavesAnExistingFileWhenTheRequestFails(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusNotFound, `{"detail":"Queue not found"}`, &requests)
		path := filepath.Join(t.TempDir(), "queue.json")
		if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, exitCode := runQueueGet(t, ts.URL, "--output", path); exitCode == 0 {
			t.Fatal("a failed request did not exit with an error")
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "previous" {
			t.Errorf("file = %q (err %v), want it left as it was", data, err)
		}
	})
}

func TestGeneratedOutputKeepsAnExistingFilesMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows files have no Unix permission bits")
	}
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
		path := filepath.Join(t.TempDir(), "queue.json")
		if err := os.WriteFile(path, []byte("previous"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, stderr, exitCode := runQueueGet(t, ts.URL, "--output", path); exitCode != 0 {
			t.Fatalf("exit code %d; stderr:\n%s", exitCode, stderr)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if mode := info.Mode().Perm(); mode != 0o600 {
			t.Errorf("mode = %o, want the file's own 600", mode)
		}
	})
}

func TestGeneratedOutputReplacesASymlinksTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
		dir := t.TempDir()
		target := filepath.Join(dir, "target.json")
		link := filepath.Join(dir, "queue.json")
		if err := os.WriteFile(target, []byte("previous"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		if _, stderr, exitCode := runQueueGet(t, ts.URL, "--output", link); exitCode != 0 {
			t.Fatalf("exit code %d; stderr:\n%s", exitCode, stderr)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("queue.json is no longer a symlink (err %v)", err)
		}
		if data, err := os.ReadFile(target); err != nil || !json.Valid(data) {
			t.Errorf("target = %q (err %v), want the new export", data, err)
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Errorf("directory has %d entries, want the link and its target only", len(entries))
		}
	})
}

func TestGeneratedOutputRefusesAReadOnlyFileBeforeTheRequest(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can write to read-only files")
	}
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
		path := filepath.Join(t.TempDir(), "queue.json")
		if err := os.WriteFile(path, []byte("previous"), 0o444); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
		_, _, _, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k",
			"annotation-queues", "get", "--queue-id", "11111111-1111-1111-1111-111111111111", "--output", path)
		if err == nil || !strings.Contains(err.Error(), "--output") {
			t.Errorf("err = %v, want an --output error", err)
		}
		if requests != 0 {
			t.Errorf("sent %d requests, want none", requests)
		}
		if data, err := os.ReadFile(path); err != nil || string(data) != "previous" {
			t.Errorf("file = %q (err %v), want it left as it was", data, err)
		}
	})
}

func TestGeneratedOutputCreatesADanglingSymlinksTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("creating symlinks needs extra privileges on Windows")
	}
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, "exports"), 0o755); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "latest.json")
		if err := os.Symlink(filepath.Join("exports", "queue.json"), link); err != nil {
			t.Fatal(err)
		}
		if _, stderr, exitCode := runQueueGet(t, ts.URL, "--output", link); exitCode != 0 {
			t.Fatalf("exit code %d; stderr:\n%s", exitCode, stderr)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("latest.json is no longer a symlink (err %v)", err)
		}
		if data, err := os.ReadFile(filepath.Join(dir, "exports", "queue.json")); err != nil || !json.Valid(data) {
			t.Errorf("target = %q (err %v), want the export", data, err)
		}
	})
}

func TestGeneratedOutputWritesToADevice(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /dev/null on Windows")
	}
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests int
		ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
		if _, stderr, exitCode := runQueueGet(t, ts.URL, "--output", os.DevNull); exitCode != 0 {
			t.Fatalf("exit code %d; stderr:\n%s", exitCode, stderr)
		}
		if info, err := os.Stat(os.DevNull); err != nil || info.Mode()&os.ModeDevice == 0 {
			t.Fatalf("%s is no longer a device (err %v)", os.DevNull, err)
		}
	})
}

func TestGeneratedOutputRejectsAnUnwritablePathBeforeTheRequest(t *testing.T) {
	for name, path := range map[string]func(dir string) string{
		"directory":         func(dir string) string { return dir },
		"missing directory": func(dir string) string { return filepath.Join(dir, "missing", "queue.json") },
	} {
		t.Run(name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				isolateGeneratedAuth(t)
				var requests int
				ts := queueGetAPI(t, http.StatusOK, generatedOutputQueueBody, &requests)
				args := []string{"--api-url", ts.URL, "--api-key", "k", "annotation-queues", "get",
					"--queue-id", "11111111-1111-1111-1111-111111111111", "--output", path(t.TempDir())}
				if _, _, _, err := runGeneratedCommandOutput(t, args...); err == nil || !strings.Contains(err.Error(), "--output") {
					t.Errorf("err = %v, want an --output error", err)
				}
				if requests != 0 {
					t.Errorf("sent %d requests, want none", requests)
				}
			})
		})
	}
}
