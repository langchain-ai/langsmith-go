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
