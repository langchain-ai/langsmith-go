package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// pagedListAPI serves total items under itemsField at path, paged by the
// offset and limit query parameters (limit defaults to 20), and records each
// request as its query string.
func pagedListAPI(t *testing.T, path, itemsField string, total int, requests *[]string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		*requests = append(*requests, r.URL.RawQuery)
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
		if err != nil {
			limit = 20
		}
		items := []map[string]any{}
		for i := offset; i < min(offset+limit, total); i++ {
			items = append(items, map[string]any{"id": fmt.Sprintf("item-%d", i+1)})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{itemsField: items, "total": total})
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestGeneratedListsReadOnePageByDefault(t *testing.T) {
	for _, tt := range []struct {
		name         string
		path         string
		itemsField   string
		total        int
		args         []string
		wantRequests []string
		wantCount    int
	}{
		{"full page", "/api/v1/repos", "repos", 45, []string{"repos", "list"}, []string{""}, 20},
		{"short page", "/api/v1/repos", "repos", 5, []string{"repos", "list"}, []string{""}, 5},
		{"limit", "/api/v1/repos", "repos", 45, []string{"repos", "list", "--limit", "7"}, []string{"limit=7"}, 7},
		{"offset", "/api/v1/repos", "repos", 45, []string{"repos", "list", "--offset", "40"}, []string{"offset=40"}, 5},
		{"every page", "/api/v1/repos", "repos", 45, []string{"repos", "list", "--max-items", "-1"}, []string{"", "offset=20", "offset=40", "offset=45"}, 45},
		{"max items", "/api/v1/repos", "repos", 45, []string{"repos", "list", "--max-items", "25"}, []string{"", "offset=20"}, 25},
		{"commits full page", "/api/v1/commits/-/support-bot", "commits", 45, []string{"commits", "list", "--owner", "-", "--repo", "support-bot"}, []string{""}, 20},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				isolateGeneratedAuth(t)
				var requests []string
				ts := pagedListAPI(t, tt.path, tt.itemsField, tt.total, &requests)
				args := append([]string{"--api-url", ts.URL, "--api-key", "k"}, tt.args...)
				stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, append(args, "--jq", "length")...)
				if err != nil || exitCode != 0 {
					t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
				}
				if !slices.Equal(requests, tt.wantRequests) {
					t.Errorf("requests = %q, want %q", requests, tt.wantRequests)
				}
				if got := strings.TrimSpace(stdout); got != strconv.Itoa(tt.wantCount) {
					t.Errorf("printed %s items, want %d", got, tt.wantCount)
				}
			})
		})
	}
}

func TestGeneratedListPrintsOnePageAsItems(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := pagedListAPI(t, "/api/v1/repos", "repos", 3, &requests)
		stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "repos", "list", "--format", "jsonl")
		if err != nil || exitCode != 0 {
			t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
		}
		want := `{"id":"item-1"}` + "\n" + `{"id":"item-2"}` + "\n" + `{"id":"item-3"}`
		if got := strings.TrimSpace(stdout); got != want {
			t.Errorf("stdout = %q, want one item per line %q", got, want)
		}
		if len(requests) != 1 {
			t.Errorf("requests = %q, want one", requests)
		}
	})
}

// cappedCursorListAPI serves total items at path as {items, next_cursor},
// paged by page_size and cursor. Like the real lists, it rejects a page_size
// above maxGeneratedPageSize with a 422. It records each request's query.
func cappedCursorListAPI(t *testing.T, path string, total int, requests *[]string) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}
		*requests = append(*requests, r.URL.RawQuery)
		size, err := strconv.Atoi(r.URL.Query().Get("page_size"))
		if err != nil {
			size = 20
		}
		if size > maxGeneratedPageSize {
			http.Error(w, `{"detail":"page_size must be at most 100"}`, http.StatusUnprocessableEntity)
			return
		}
		start, _ := strconv.Atoi(r.URL.Query().Get("cursor"))
		items := []map[string]any{}
		for i := start; i < min(start+size, total); i++ {
			items = append(items, map[string]any{"id": fmt.Sprintf("item-%d", i+1)})
		}
		next := ""
		if start+size < total {
			next = strconv.Itoa(start + size)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"items": items, "next_cursor": next})
	}))
	t.Cleanup(ts.Close)
	return ts
}

// A page size above the server's cap reads pages of at most the cap rather
// than failing, and stops at --limit (one-page lists) or --max-items.
func TestGeneratedListsPageWhenLimitExceedsCap(t *testing.T) {
	for _, tt := range []struct {
		name         string
		cursor       bool
		path         string
		total        int
		args         []string
		wantRequests []string
		wantCount    int
	}{
		{
			name: "one-page list reaches --limit", path: "/api/v1/repos", total: 300,
			args:         []string{"repos", "list", "--limit", "230"},
			wantRequests: []string{"limit=100", "limit=100&offset=100", "limit=100&offset=200"},
			wantCount:    230,
		},
		{
			name: "one-page list stops at the last item", path: "/api/v1/repos", total: 150,
			args:         []string{"repos", "list", "--limit", "500"},
			wantRequests: []string{"limit=100", "limit=100&offset=100", "limit=100&offset=150"},
			wantCount:    150,
		},
		{
			name: "one-page list with --max-items", path: "/api/v1/repos", total: 300,
			args:         []string{"repos", "list", "--limit", "500", "--max-items", "120"},
			wantRequests: []string{"limit=100", "limit=100&offset=100"},
			wantCount:    120,
		},
		{
			name: "cursor list with --max-items", cursor: true, path: "/api/v1/agents", total: 300,
			args:         []string{"agents", "list", "--page-size", "500", "--max-items", "250"},
			wantRequests: []string{"page_size=100", "cursor=100&page_size=100", "cursor=200&page_size=100"},
			wantCount:    250,
		},
		{
			name: "cursor list reads every page", cursor: true, path: "/api/v1/agents", total: 210,
			args:         []string{"agents", "list", "--page-size", "1000"},
			wantRequests: []string{"page_size=100", "cursor=100&page_size=100", "cursor=200&page_size=100"},
			wantCount:    210,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				isolateGeneratedAuth(t)
				var requests []string
				var ts *httptest.Server
				if tt.cursor {
					ts = cappedCursorListAPI(t, tt.path, tt.total, &requests)
				} else {
					ts = pagedListAPI(t, tt.path, "repos", tt.total, &requests)
				}
				args := append([]string{"--api-url", ts.URL, "--api-key", "k"}, tt.args...)
				stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, append(args, "--jq", "length")...)
				if err != nil || exitCode != 0 {
					t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
				}
				if !slices.Equal(requests, tt.wantRequests) {
					t.Errorf("requests = %q, want %q", requests, tt.wantRequests)
				}
				if got := strings.TrimSpace(stdout); got != strconv.Itoa(tt.wantCount) {
					t.Errorf("printed %s items, want %d", got, tt.wantCount)
				}
			})
		})
	}
}

// --format raw prints one response, so it asks for at most the cap and says
// on stderr that the rest were not read.
func TestGeneratedRawListClampsPageSize(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := cappedCursorListAPI(t, "/api/v1/agents", 300, &requests)
		stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "agents", "list", "--page-size", "500", "--format", "raw")
		if err != nil || exitCode != 0 {
			t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
		}
		if !slices.Equal(requests, []string{"page_size=100"}) {
			t.Errorf("requests = %q, want one page of 100", requests)
		}
		if n := strings.Count(stdout, `"id"`); n != 100 {
			t.Errorf("printed %d items, want 100", n)
		}
		if !strings.Contains(stderr, "--page-size 500 is above the server maximum of 100") {
			t.Errorf("stderr = %q, want the clamp notice", stderr)
		}
	})
}

// Only an exact "raw" takes the generated single-request path; "RAW" pages
// like json, so it reads every item without a clamp notice.
func TestGeneratedUppercaseRawListPages(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := cappedCursorListAPI(t, "/api/v1/agents", 300, &requests)
		stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "agents", "list", "--page-size", "500", "--format", "RAW")
		if err != nil || exitCode != 0 {
			t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
		}
		if n := strings.Count(stdout, `"id"`); n != 300 || len(requests) != 3 {
			t.Errorf("printed %d items in requests %q, want 300 in pages of 100", n, requests)
		}
		if strings.Contains(stderr, "above the server maximum") {
			t.Errorf("stderr = %q, want no clamp notice", stderr)
		}
	})
}

// The runs streaming query is capped below the API's own maximum, so its
// help states the CLI's range.
func TestGeneratedSingleResponseHelpStatesCap(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		stdout, stderr, _, err := runGeneratedCommandOutput(t, "runs", "streaming", "query-v2", "--help")
		if err != nil {
			t.Fatalf("err = %v\nstderr: %s", err, stderr)
		}
		if !strings.Contains(stdout+stderr, "must be between 1 and 100 inclusive") || strings.Contains(stdout+stderr, "1000") {
			t.Errorf("help = %q, want page_size between 1 and 100", stdout+stderr)
		}
	})
}

// The explorer keeps loading pages past --max-items, so a one-page list under
// --format explore shows one page of at most the cap and says so.
func TestGeneratedExploreListClampsLimit(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := pagedListAPI(t, "/api/v1/repos", "repos", 300, &requests)
		_, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "repos", "list", "--limit", "150", "--format", "explore")
		if err != nil || exitCode != 0 {
			t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
		}
		if !slices.Equal(requests, []string{"limit=100"}) {
			t.Errorf("requests = %q, want one page of 100", requests)
		}
		if !strings.Contains(stderr, "--limit 150 is above the server maximum of 100; --format explore shows one page") {
			t.Errorf("stderr = %q, want the clamp notice", stderr)
		}
	})
}
