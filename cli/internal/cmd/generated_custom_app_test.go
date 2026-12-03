package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

const (
	testGetAppID       = "88888888-8888-8888-8888-888888888888"
	testOtherGetAppID  = "99999999-9999-9999-9999-999999999999"
	testDraftAppID     = "aaaaaaaa-8888-8888-8888-888888888888"
	testOrgReportsID   = "bbbbbbbb-8888-8888-8888-888888888888"
	testDraftReportsID = "cccccccc-8888-8888-8888-888888888888"
	// The name lookups `apps get` sends: deployed apps, then every app.
	customAppsDeployedLookup = "GET /v1/platform/custom-apps"
	customAppsDraftLookup    = "GET /v1/platform/custom-apps?include_undeployed=true"
)

// customAppsGetAPI serves the v1 custom apps list and, unless v2Missing, the
// v2 get for every app in it. The list has the undeployed draft-app, and a
// workspace draft named like the organization's deployed reports, only with
// include_undeployed=true. It records each request as "METHOD path?query".
func customAppsGetAPI(t *testing.T, v2Missing bool, requests *[]string) *httptest.Server {
	t.Helper()
	deployed := []customApp{
		{ID: testOtherGetAppID, Name: "other-app", TenantID: testTenantID},
		{ID: testGetAppID, Name: "my-app", TenantID: testTenantID},
		{ID: testOrgReportsID, Name: "reports", OrganizationID: testOrgID},
	}
	drafts := []customApp{
		{ID: testDraftAppID, Name: "draft-app", TenantID: testTenantID},
		{ID: testDraftReportsID, Name: "reports", TenantID: testTenantID},
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.Method+" "+r.URL.RequestURI())
		switch {
		case r.Method == "GET" && r.URL.Path == "/v1/platform/custom-apps":
			apps := deployed
			if r.URL.Query().Get("include_undeployed") == "true" {
				apps = append(slices.Clone(deployed), drafts...)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(apps)
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/v2/custom-apps/") && !v2Missing:
			id := strings.TrimPrefix(r.URL.Path, "/api/v2/custom-apps/")
			if !slices.ContainsFunc(append(slices.Clone(deployed), drafts...), func(a customApp) bool { return a.ID == id }) {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{"id": id})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func TestAppsGetResolvesAName(t *testing.T) {
	isolateGeneratedAuth(t)
	deployedOnly := []string{customAppsDeployedLookup}
	for _, tt := range []struct {
		name        string
		args        []string
		wantLookups []string
		wantID      string
		wantQuery   string
	}{
		{"positional", []string{"my-app"}, deployedOnly, testGetAppID, ""},
		{"flag", []string{"--custom-app-id", "my-app"}, deployedOnly, testGetAppID, ""},
		{"inline flag", []string{"--custom-app-id=my-app"}, deployedOnly, testGetAppID, ""},
		{"case-insensitive", []string{"MY-APP"}, deployedOnly, testGetAppID, ""},
		{"with --include-files", []string{"my-app", "--include-files"}, deployedOnly, testGetAppID, "?include_files=true"},
		// The same app `apps list`, `pull` and `delete` mean by the name.
		{"deployed app over a draft with its name", []string{"reports"}, deployedOnly, testOrgReportsID, ""},
		{"undeployed app no deployed app is named like", []string{"draft-app"}, []string{customAppsDeployedLookup, customAppsDraftLookup}, testDraftAppID, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				var requests []string
				ts := customAppsGetAPI(t, false, &requests)
				args := append([]string{"--api-url", ts.URL, "--api-key", "k", "apps", "get"}, tt.args...)
				stdout, stderr, exitCode, err := runGeneratedCommandOutput(t, args...)
				if err != nil || exitCode != 0 {
					t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
				}
				want := append(slices.Clone(tt.wantLookups), "GET /api/v2/custom-apps/"+tt.wantID+tt.wantQuery)
				if !slices.Equal(requests, want) {
					t.Errorf("requests = %q, want %q", requests, want)
				}
				if !strings.Contains(stdout, tt.wantID) {
					t.Errorf("stdout = %q, want the app", stdout)
				}
			})
		})
	}
}

func TestAppsGetDoesNotRetryAFailedLookup(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			requests = append(requests, r.Method+" "+r.URL.RequestURI())
			http.Error(w, "boom", http.StatusInternalServerError)
		}))
		t.Cleanup(ts.Close)
		_, _, _, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "apps", "get", "my-app")
		if err == nil || !strings.Contains(err.Error(), "500") {
			t.Fatalf("err = %v, want the list's 500", err)
		}
		if want := []string{customAppsDeployedLookup}; !slices.Equal(requests, want) {
			t.Errorf("requests = %q, want only %q", requests, want)
		}
	})
}

func TestAppsGetByIDSendsOneRequest(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := customAppsGetAPI(t, false, &requests)
		_, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "apps", "get", testGetAppID)
		if err != nil || exitCode != 0 {
			t.Fatalf("err = %v, exit code = %d\nstderr: %s", err, exitCode, stderr)
		}
		if want := []string{"GET /api/v2/custom-apps/" + testGetAppID}; !slices.Equal(requests, want) {
			t.Errorf("requests = %q, want only %q", requests, want)
		}
	})
}

func TestAppsGetRejectsAnUnknownName(t *testing.T) {
	inFreshProcess(t, func(t *testing.T) {
		isolateGeneratedAuth(t)
		var requests []string
		ts := customAppsGetAPI(t, false, &requests)
		_, _, _, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "apps", "get", "missing-app")
		if err == nil || !strings.Contains(err.Error(), `no custom app named "missing-app"`) {
			t.Fatalf("err = %v, want the unknown-name error", err)
		}
		if want := []string{customAppsDeployedLookup, customAppsDraftLookup}; !slices.Equal(requests, want) {
			t.Errorf("requests = %q, want only the name lookup %q", requests, want)
		}
	})
}

func TestAppsGetExplainsAServerWithoutTheV2Routes(t *testing.T) {
	isolateGeneratedAuth(t)
	// `apps list` hides undeployed apps, so the hint must not point there.
	for _, name := range []string{"my-app", "draft-app"} {
		t.Run(name, func(t *testing.T) {
			inFreshProcess(t, func(t *testing.T) {
				var requests []string
				ts := customAppsGetAPI(t, true, &requests)
				_, stderr, exitCode, err := runGeneratedCommandOutput(t, "--api-url", ts.URL, "--api-key", "k", "apps", "get", name)
				if err != nil || exitCode != 1 {
					t.Fatalf("err = %v, exit code = %d, want exit code 1\nstderr: %s", err, exitCode, stderr)
				}
				if !strings.Contains(stderr, `hint: custom app "`+name+`" exists, but this server doesn't serve the v2 custom apps routes`) {
					t.Errorf("stderr = %q, want the missing-routes hint", stderr)
				}
				if strings.Contains(stderr, "apps list") {
					t.Errorf("stderr = %q, want no pointer to apps list", stderr)
				}
			})
		})
	}
}

func TestCustomAppIDArg(t *testing.T) {
	valueFlags := map[string]bool{"--custom-app-id": true, "--format": true}
	for _, tt := range []struct {
		name       string
		args       []string
		wantIndex  int
		wantInline bool
	}{
		{"positional", []string{"get", "my-app"}, 1, false},
		{"positional after a value flag", []string{"get", "--format", "json", "my-app"}, 3, false},
		{"flag", []string{"get", "--custom-app-id", "my-app"}, 2, false},
		{"inline flag", []string{"get", "--custom-app-id=my-app"}, 1, true},
		{"flag wins over positional", []string{"get", "other", "--custom-app-id", "my-app"}, 3, false},
		{"none", []string{"get", "--include-files"}, -1, false},
		{"after --", []string{"get", "--", "my-app"}, -1, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			index, inline := customAppIDArg(tt.args, valueFlags)
			if index != tt.wantIndex || inline != tt.wantInline {
				t.Errorf("customAppIDArg(%q) = %d, %v, want %d, %v", tt.args, index, inline, tt.wantIndex, tt.wantInline)
			}
		})
	}
}
