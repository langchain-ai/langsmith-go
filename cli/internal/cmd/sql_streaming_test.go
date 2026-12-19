package cmd

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSQLStreamingQueryPrintsPatchesBeforeEnd(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		const project = "11111111-1111-1111-1111-111111111111"
		const otherProject = "22222222-2222-2222-2222-222222222222"
		t.Setenv("LANGSMITH_PROJECT", "unused")
		const patch = `[{"op":"add","path":"/rows/-","value":[9007199254740993]}]`
		var out syncBuffer
		server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			assert.Equal(t, http.MethodPost, r.Method)
			assert.Equal(t, "/v2/sql/query", r.URL.Path)
			assert.Equal(t, "text/event-stream", r.Header.Get("Accept"))
			assert.Equal(t, "test-key", r.Header.Get("X-Api-Key"))
			assert.Equal(t, "workspace", r.Header.Get("X-Tenant-Id"))
			body, err := io.ReadAll(r.Body)
			assert.NoError(t, err)
			assert.JSONEq(t, `{"project_ids":["`+project+`","`+otherProject+`"],"query":"SELECT 1"}`, string(body))
			w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
			fmt.Fprintf(w, ": heartbeat\n\nevent: data\ndata: %s\n\n", patch)
			w.(http.Flusher).Flush()
			assert.Eventually(t, func() bool { return out.String() == patch+"\n" }, 5*time.Second, 10*time.Millisecond)
			fmt.Fprint(w, "event: end\ndata: \n\n")
		})
		root := NewRootCmd("dev", "dev")
		root.SetArgs([]string{"sql", "query", "--stream", "--format=JSONL", "--api-url", server.URL, "--api-key", "test-key", "--workspace", "workspace", "--query", "SELECT 1", "--project-id", project, "--project-id", otherProject})
		root.SetOut(&out)
		require.NoError(t, root.ExecuteContext(t.Context()))
		require.Equal(t, patch+"\n", out.String())
	})
}

func TestSQLStreamingQueryFailures(t *testing.T) {
	for _, tc := range []struct {
		name, contentType, response, want string
		code                              int
	}{
		{"error after data", "text/event-stream", "event: data\ndata: []\n\nevent: error\ndata: {\"detail\":\"query timed out\",\"status\":504}\n\n", "query timed out", exitcode.Unavailable},
		{"disconnect", "text/event-stream", "event: data\ndata: []\n\n", "before the end event", exitcode.Unavailable},
		{"older server", "application/json", `{"rows":[]}`, "omit --stream", exitcode.Input},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("Content-Type", tc.contentType)
					fmt.Fprint(w, tc.response)
				})
				t.Setenv(exitcode.EnvVar, "detailed")
				out, stderr, code, err := runGeneratedCommandOutput(t, "sql", "query", "--stream", "--api-url", server.URL, "--api-key", "test-key", "--project-id", "11111111-1111-1111-1111-111111111111", "--query", "SELECT 1")
				require.NoError(t, err)
				require.Contains(t, stderr, tc.want)
				require.Equal(t, tc.code, code)
				if strings.HasPrefix(tc.response, "event: data") {
					require.Equal(t, "[]\n", out)
				}
			})
		})
	}
}

func TestSQLStreamingProjectSelection(t *testing.T) {
	for _, tc := range []struct {
		name, wantLookup, wantErr string
		args                      []string
	}{
		{"project name", "my-app", "", []string{"--project", "my-app"}},
		{"environment", "default-app", "", nil},
		{"conflicting selectors", "", "mutually exclusive", []string{"--project=my-app", "--project-id=" + generatedProjectID}},
		{"jq filter", "", "omit --jq", []string{"--jq", "."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				t.Setenv("LANGSMITH_PROJECT", "default-app")
				server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					if tc.wantErr != "" {
						t.Errorf("unexpected request: %s", r.URL)
						w.WriteHeader(http.StatusBadRequest)
						return
					}
					if r.URL.Path == "/api/v2/sessions" {
						assert.Equal(t, tc.wantLookup, r.URL.Query().Get("name"))
						w.Header().Set("Content-Type", "application/json")
						fmt.Fprintf(w, `{"items":[{"id":%q}],"next_cursor":null}`, generatedProjectID)
						return
					}
					assert.Equal(t, "/v2/sql/query", r.URL.Path)
					body, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					assert.JSONEq(t, `{"project_ids":["`+generatedProjectID+`"],"query":"--project"}`, string(body))
					w.Header().Set("Content-Type", "text/event-stream")
					fmt.Fprint(w, "event: data\ndata: []\n\nevent: end\ndata: \n\n")
				})
				args := []string{"sql", "query", "--stream", "--api-url", server.URL, "--api-key", "test-key", "--query", "--project"}
				out, stderr, code, err := runGeneratedCommandOutput(t, append(args, tc.args...)...)
				require.NoError(t, err)
				if tc.wantErr != "" {
					require.NotZero(t, code)
					require.Contains(t, stderr, tc.wantErr)
					require.Empty(t, out)
					return
				}
				require.Zerof(t, code, "%s", stderr)
				require.Equal(t, "[]\n", out)
			})
		})
	}
}

func TestSQLQueryStreamIsOptIn(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
	}{
		{"default", nil}, {"explicit false", []string{"--stream=false"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				server := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
					assert.NotContains(t, r.Header.Get("Accept"), "text/event-stream")
					body, err := io.ReadAll(r.Body)
					assert.NoError(t, err)
					assert.JSONEq(t, `{"project_ids":["p"],"query":"--stream"}`, string(body))
					w.Header().Set("Content-Type", "application/json")
					fmt.Fprint(w, `{"rows":[[1]]}`)
				})
				args := []string{"sql", "--raw-output", "query", "--api-url", server.URL, "--api-key", "test-key", "--query", "--stream", "--project-id", "p", "--format=json"}
				out, stderr, code, err := runGeneratedCommandOutput(t, append(args, tc.args...)...)
				require.NoError(t, err)
				require.Zerof(t, code, "%s", stderr)
				require.JSONEq(t, `{"rows":[[1]]}`, out)
			})
		})
	}
}
