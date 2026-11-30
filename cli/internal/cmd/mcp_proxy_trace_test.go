package cmd

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	langsmith "github.com/langchain-ai/langsmith-go"
	"github.com/langchain-ai/langsmith-go/cli/internal/client"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type ingestRequest struct {
	path    string
	headers http.Header
}

// fakeIngest accepts uploads only under prefix, like a self-hosted deployment
// that serves the API at /api/v1, and rejects requests without want's headers.
func fakeIngest(t *testing.T, prefix string, want http.Header) (*httptest.Server, func() []ingestRequest) {
	t.Helper()
	var mu sync.Mutex
	var got []ingestRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, ingestRequest{path: r.URL.Path, headers: r.Header.Clone()})
		mu.Unlock()
		if !strings.HasPrefix(r.URL.Path, prefix+"/runs/") {
			http.NotFound(w, r)
			return
		}
		for name := range want {
			if r.Header.Get(name) != want.Get(name) {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)
	return srv, func() []ingestRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]ingestRequest(nil), got...)
	}
}

func testToolRun(t *testing.T) *langsmith.RunCreate {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	start := time.Now().UTC()
	return &langsmith.RunCreate{
		ID: id, TraceID: id, Name: "echo", RunType: "tool", StartTime: start, EndTime: start,
		DottedOrder: start.Format("20060102T150405") + "000000Z" + id.String(),
		Inputs:      map[string]any{"name": "echo"}, Outputs: map[string]any{"content": []any{}},
	}
}

func TestMCPTraceClientUploadsToTheConfiguredPrefixWithTheWorkspace(t *testing.T) {
	// An env key the exporter would send by default must be replaced, not doubled.
	t.Setenv("LANGSMITH_API_KEY", "stale-env-key")
	want := http.Header{"X-Api-Key": {"profile-key"}, "X-Tenant-Id": {"workspace-1"}}
	srv, requests := fakeIngest(t, "/api/v1", want)

	var stderr bytes.Buffer
	tc, err := newMCPTraceClient(client.Options{APIURL: srv.URL + "/api/v1/"}, func(context.Context) (http.Header, error) {
		return want.Clone(), nil
	}, &stderr)
	require.NoError(t, err)
	require.NoError(t, tc.CreateRun(testToolRun(t)))
	tc.Close()

	got := requests()
	require.NotEmpty(t, got)
	assert.Equal(t, "/api/v1/runs/multipart", got[0].path)
	assert.Equal(t, []string{"profile-key"}, got[0].headers.Values("X-Api-Key"))
	assert.Equal(t, "workspace-1", got[0].headers.Get("X-Tenant-Id"))
	assert.Empty(t, stderr.String())
}

func TestMCPTraceClientCloseAbortsAnUploadStuckPastTheDeadline(t *testing.T) {
	arrived := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case arrived <- struct{}{}:
		default:
		}
		// Hold the upload, as a slow or rate-limited ingest would.
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	tc, err := newMCPTraceClient(client.Options{APIURL: srv.URL}, func(context.Context) (http.Header, error) {
		return http.Header{"X-Api-Key": {"k"}}, nil
	}, &bytes.Buffer{})
	require.NoError(t, err)
	tc.flushTimeout = 200 * time.Millisecond
	require.NoError(t, tc.CreateRun(testToolRun(t)))
	select {
	case <-arrived:
	case <-time.After(10 * time.Second):
		t.Fatal("upload never started")
	}

	start := time.Now()
	tc.Close()
	assert.Less(t, time.Since(start), 2*time.Second, "Close must not wait on the stuck upload")
}

func TestMCPAuthTransportResolvesHeadersForEachUpload(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.Header.Get("Authorization")+"|"+r.Header.Get("X-Tenant-Id"))
		w.WriteHeader(http.StatusAccepted)
	}))
	t.Cleanup(srv.Close)

	// A refreshed OAuth token replaces the expired one between uploads.
	tokens := []string{"Bearer fresh-1", "Bearer fresh-2"}
	calls := 0
	transport := &mcpAuthTransport{base: http.DefaultTransport, stderr: &bytes.Buffer{}, headers: func(context.Context) (http.Header, error) {
		h := http.Header{"Authorization": {tokens[calls]}, "X-Tenant-Id": {"ws"}}
		calls++
		return h, nil
	}}
	httpClient := &http.Client{Transport: transport}
	for range 2 {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/runs/multipart", nil)
		require.NoError(t, err)
		req.Header.Set("Authorization", "Bearer expired")
		resp, err := httpClient.Do(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
	}
	assert.Equal(t, []string{"Bearer fresh-1|ws", "Bearer fresh-2|ws"}, seen)
}

func TestMCPAuthTransportWarnsOnceWhenUploadsAreRejected(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)
	var stderr bytes.Buffer
	transport := &mcpAuthTransport{base: http.DefaultTransport, stderr: &stderr, headers: func(context.Context) (http.Header, error) {
		return http.Header{"X-Api-Key": {"secret-key"}}, nil
	}}
	for range 3 {
		req, err := http.NewRequest(http.MethodPost, srv.URL+"/runs/multipart", nil)
		require.NoError(t, err)
		resp, err := transport.RoundTrip(req)
		require.NoError(t, err)
		_ = resp.Body.Close()
	}
	assert.Equal(t, 1, strings.Count(stderr.String(), "rejected trace uploads (HTTP 401)"))
	assert.NotContains(t, stderr.String(), "secret-key")
}

func TestMCPAuthTransportSendsNothingWithoutCredentials(t *testing.T) {
	sent := false
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { sent = true }))
	t.Cleanup(srv.Close)
	transport := &mcpAuthTransport{base: http.DefaultTransport, stderr: &bytes.Buffer{}, headers: func(context.Context) (http.Header, error) {
		return nil, errors.New("refresh failed")
	}}
	req, err := http.NewRequest(http.MethodPost, srv.URL+"/runs/multipart", nil)
	require.NoError(t, err)
	_, err = transport.RoundTrip(req)
	require.Error(t, err)
	assert.False(t, sent)
}
