package langsmith

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

func jwtWithSubject(t *testing.T, sub string) string {
	t.Helper()
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none"}`))
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"sub":%q}`, sub)))
	return header + "." + payload + "."
}

func TestLoadProfileOptions_NoFile(t *testing.T) {
	t.Setenv("LANGSMITH_CONFIG_FILE", "/nonexistent/path/config.json")
	opts := profileOptions()
	if len(opts) != 0 {
		t.Errorf("expected no options for missing file, got %d", len(opts))
	}
}

func TestLoadProfileOptions_ValidProfile(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "lsv2_pt_prodkey",
      "api_url": "https://prod.example.com",
      "workspace_id": "ws-prod"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	if len(opts) != 3 {
		t.Fatalf("expected 3 options (base_url, api_key, tenant_id), got %d", len(opts))
	}
}

func TestLoadProfileOptions_EnvProfileOverride(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-key"
    },
    "staging": {
      "api_key": "staging-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "staging")

	opts := profileOptions()
	if len(opts) != 1 {
		t.Fatalf("expected 1 option (api_key only), got %d", len(opts))
	}
}

func TestLoadProfileOptions_FallbackToDefault(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "default-key",
      "api_url": "https://default.example.com"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	if len(opts) != 2 {
		t.Fatalf("expected 2 options (base_url, api_key), got %d", len(opts))
	}
}

func TestLoadProfileOptions_NoMatchingProfile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "nonexistent",
  "profiles": {
    "prod": {
      "api_key": "key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	if len(opts) != 0 {
		t.Errorf("expected no options for missing profile, got %d", len(opts))
	}
}

func TestLoadProfileOptions_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte("not valid json"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)

	opts := profileOptions()
	if len(opts) != 0 {
		t.Errorf("expected no options for invalid JSON, got %d", len(opts))
	}
}

func TestLoadProfileOptions_PartialFields(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "only-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	if len(opts) != 1 {
		t.Fatalf("expected 1 option (api_key only), got %d", len(opts))
	}
}

func TestDefaultClientOptions_IncludesProfileOptions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "profile-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")
	// Clear env vars so profile is the only source
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
	t.Setenv("LANGSMITH_TENANT_ID", "")

	opts := DefaultClientOptions()
	// Should have at least: WithEnvironmentProduction + profile api_key
	if len(opts) < 2 {
		t.Errorf("expected at least 2 options (production env + profile key), got %d", len(opts))
	}
	// Verify it's usable (doesn't panic)
	_ = option.WithAPIKey("override")
}

func TestDefaultClientOptions_WorkspaceIDEnvAlias(t *testing.T) {
	t.Setenv("LANGSMITH_CONFIG_FILE", "/nonexistent/path/config.json")
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
	t.Setenv("LANGSMITH_TENANT_ID", "tenant-env")
	t.Setenv("LANGSMITH_WORKSPACE_ID", "workspace-env")

	cfg := applyOptions(t, DefaultClientOptions())
	if cfg.TenantID != "workspace-env" {
		t.Fatalf("expected LANGSMITH_WORKSPACE_ID to override tenant ID, got %q", cfg.TenantID)
	}
	if got := cfg.Request.Header.Get("X-Tenant-Id"); got != "workspace-env" {
		t.Fatalf("expected X-Tenant-Id header from workspace env, got %q", got)
	}
}

func TestLoadProfileOptions_OAuthAccessToken(t *testing.T) {
	clearAuthEnv(t)
	accessToken := jwtWithSubject(t, "user-123")
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_url": "https://api.smith.langchain.com",
      "oauth": {
        "access_token": "` + accessToken + `"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	cfg := applyOptions(t, opts)
	if cfg.OAuthAccessToken != accessToken {
		t.Fatalf("expected profile access token to become OAuth access token, got %q", cfg.OAuthAccessToken)
	}
	if got := cfg.Request.Header.Get("authorization"); got != "Bearer "+accessToken {
		t.Fatalf("expected Authorization bearer header, got %q", got)
	}
	if got := cfg.Request.Header.Get("X-User-Id"); got != "user-123" {
		t.Fatalf("expected X-User-Id from access token subject, got %q", got)
	}
}

func TestLoadProfileOptions_APIKeyOverrideDropsOAuthUserID(t *testing.T) {
	clearAuthEnv(t)
	accessToken := jwtWithSubject(t, "profile-user")
	var gotAuth string
	var gotAPIKey string
	var gotUserID string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotAPIKey = r.Header.Get("X-API-Key")
		gotUserID = r.Header.Get("X-User-Id")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
	}))
	defer ts.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_url": "` + ts.URL + `",
      "oauth": {
        "access_token": "` + accessToken + `"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := append(profileOptions(), option.WithAPIKey("override-api-key"))
	cfg := applyOptions(t, opts)
	if cfg.OAuthAccessToken != "" {
		t.Fatalf("expected API key override to clear OAuth access token, got %q", cfg.OAuthAccessToken)
	}
	if got := cfg.Request.Header.Get("X-User-Id"); got != "" {
		t.Fatalf("expected API key override to clear initial X-User-Id, got %q", got)
	}

	preProfileOpts := append([]option.RequestOption{option.WithAPIKey("override-api-key")}, profileOptions()...)
	cfg = applyOptions(t, preProfileOpts)
	if cfg.OAuthAccessToken != "" {
		t.Fatalf("expected pre-existing API key to suppress OAuth access token, got %q", cfg.OAuthAccessToken)
	}
	if got := cfg.Request.Header.Get("X-User-Id"); got != "" {
		t.Fatalf("expected pre-existing API key to suppress X-User-Id, got %q", got)
	}

	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
		t.Fatal(err)
	}
	if gotAPIKey != "override-api-key" {
		t.Fatalf("expected API key override, got %q", gotAPIKey)
	}
	if gotAuth != "" {
		t.Fatalf("expected OAuth Authorization to be removed, got %q", gotAuth)
	}
	if gotUserID != "" {
		t.Fatalf("expected OAuth X-User-Id to be removed, got %q", gotUserID)
	}
}

func TestLoadProfileOptions_RefreshesExpiredAccessToken(t *testing.T) {
	clearAuthEnv(t)
	tokenRequests := 0
	apiRequests := 0
	var apiAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
		case "/info":
			apiRequests++
			apiAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
			return
		default:
			http.NotFound(w, r)
			return
		}
		tokenRequests++
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if got := r.FormValue("grant_type"); got != "refresh_token" {
			t.Fatalf("expected refresh_token grant, got %q", got)
		}
		if got := r.FormValue("client_id"); got != oauthClientID {
			t.Fatalf("expected client_id %q, got %q", oauthClientID, got)
		}
		if got := r.FormValue("refresh_token"); got != "old-refresh-token" {
			t.Fatalf("expected old refresh token, got %q", got)
		}
		_ = json.NewEncoder(w).Encode(oauthTokenResponse{
			AccessToken:  "new-access-token",
			ExpiresIn:    300,
			RefreshToken: "new-refresh-token",
		})
	}))
	defer ts.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_url": "` + ts.URL + `",
      "oauth": {
        "access_token": "old-access-token",
        "refresh_token": "old-refresh-token",
        "expires_at": "` + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339) + `"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	cfg := applyOptions(t, opts)
	if cfg.OAuthAccessToken != "old-access-token" {
		t.Fatalf("expected initial access token before request, got %q", cfg.OAuthAccessToken)
	}
	if tokenRequests != 0 {
		t.Fatalf("expected no token request before API request, got %d", tokenRequests)
	}

	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
		t.Fatal(err)
	}
	if tokenRequests != 1 {
		t.Fatalf("expected one token request during API request, got %d", tokenRequests)
	}
	if apiRequests != 1 {
		t.Fatalf("expected one API request, got %d", apiRequests)
	}
	if apiAuth != "Bearer new-access-token" {
		t.Fatalf("expected refreshed bearer token on API request, got %q", apiAuth)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"access_token": "new-access-token"`) {
		t.Fatalf("expected refreshed access token to be saved, got:\n%s", data)
	}
	if !strings.Contains(string(data), `"refresh_token": "new-refresh-token"`) {
		t.Fatalf("expected refreshed refresh token to be saved, got:\n%s", data)
	}
	if strings.Contains(string(data), `token_type`) || strings.Contains(string(data), `bearer_token`) {
		t.Fatalf("expected no token_type or bearer_token fields, got:\n%s", data)
	}
}

func TestLoadProfileOptions_RefreshesExpiredAccessTokenOnceAcrossAuthStates(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	var apiRequests atomic.Int32
	firstTokenStarted := make(chan struct{})
	releaseTokenRefresh := make(chan struct{})

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			if tokenRequests.Add(1) == 1 {
				close(firstTokenStarted)
				<-releaseTokenRefresh
			}
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if got := r.FormValue("refresh_token"); got != "old-refresh-token" {
				t.Fatalf("expected old refresh token, got %q", got)
			}
			_ = json.NewEncoder(w).Encode(oauthTokenResponse{
				AccessToken:  "new-access-token",
				ExpiresIn:    300,
				RefreshToken: "new-refresh-token",
			})
		case "/info":
			apiRequests.Add(1)
			if got := r.Header.Get("Authorization"); got != "Bearer new-access-token" {
				t.Errorf("expected refreshed bearer token on API request, got %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_url": "` + ts.URL + `",
      "oauth": {
        "access_token": "old-access-token",
        "refresh_token": "old-refresh-token",
        "expires_at": "` + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339) + `"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	optsA := profileOptions()
	optsB := profileOptions()

	var wg sync.WaitGroup
	wg.Add(2)
	request := func(opts []option.RequestOption) {
		defer wg.Done()
		var out map[string]string
		if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
			t.Error(err)
		}
	}
	go request(optsA)

	select {
	case <-firstTokenStarted:
	case <-time.After(time.Second):
		t.Fatal("first token request did not start")
	}

	go request(optsB)
	time.Sleep(25 * time.Millisecond)
	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("expected second auth state to wait on lock, token requests = %d", got)
	}

	close(releaseTokenRefresh)
	wg.Wait()

	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("expected one token request, got %d", got)
	}
	if got := apiRequests.Load(); got != 2 {
		t.Fatalf("expected two API requests, got %d", got)
	}
}

func TestAcquireOAuthRefreshDirLockBreaksExpiredTimestampLock(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	lockDir := filepath.Join(t.TempDir(), "config.json.oauth.lock.lock")
	if err := os.Mkdir(lockDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeOAuthRefreshLockMetadata(lockDir, now.Add(-oauthRefreshLockStaleAfter-time.Second), "crashed-owner"); err != nil {
		t.Fatal(err)
	}

	lock, err := acquireOAuthRefreshDirLock(context.Background(), lockDir, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()

	if owner, _ := oauthRefreshLockOwner(lockDir); owner != lock.owner {
		t.Fatalf("expected lock to be taken over, owner is %q", owner)
	}
	if createdAt, ok := oauthRefreshLockCreatedAt(lockDir); !ok || !createdAt.Equal(now) {
		t.Fatalf("expected refreshed lock timestamp %s, got %s", now, createdAt)
	}
}

func TestAcquireOAuthRefreshDirLockBreaksExpiredLockWithoutTimestamp(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	for _, metadata := range []string{"", "malformed"} {
		t.Run(metadata, func(t *testing.T) {
			lockDir := filepath.Join(t.TempDir(), "config.json.oauth.lock.lock")
			if err := os.Mkdir(lockDir, 0700); err != nil {
				t.Fatal(err)
			}
			if metadata != "" {
				if err := os.WriteFile(filepath.Join(lockDir, oauthRefreshLockTimestampFile), []byte(metadata), 0600); err != nil {
					t.Fatal(err)
				}
			}
			staleAt := now.Add(-oauthRefreshLockStaleAfter - time.Second)
			if err := os.Chtimes(lockDir, staleAt, staleAt); err != nil {
				t.Fatal(err)
			}

			lock, err := acquireOAuthRefreshDirLock(context.Background(), lockDir, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}
			defer lock.Unlock()

			if owner, _ := oauthRefreshLockOwner(lockDir); owner != lock.owner {
				t.Fatalf("expected lock to be taken over, owner is %q", owner)
			}
		})
	}
}

func TestAcquireOAuthRefreshDirLockWaitsForFreshLock(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	lockDir := filepath.Join(t.TempDir(), "config.json.oauth.lock.lock")
	if err := os.Mkdir(lockDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeOAuthRefreshLockMetadata(lockDir, now.Add(-oauthRefreshLockStaleAfter+time.Second), "live-owner"); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := acquireOAuthRefreshDirLock(ctx, lockDir, func() time.Time { return now })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline while fresh lock exists, got %v", err)
	}
	if owner, _ := oauthRefreshLockOwner(lockDir); owner != "live-owner" {
		t.Fatalf("expected live owner to keep the lock, got %q", owner)
	}
}

// A holder bounds its refresh to tokenRefreshTimeout; the takeover threshold
// must leave margin above that so a slow but live holder is never evicted.
func TestOAuthRefreshLockStaleAfterExceedsRefreshTimeout(t *testing.T) {
	if oauthRefreshLockStaleAfter < tokenRefreshTimeout+5*time.Second {
		t.Fatalf("stale threshold %s leaves too little margin over refresh timeout %s", oauthRefreshLockStaleAfter, tokenRefreshTimeout)
	}
}

func TestOAuthRefreshLockUnlockRetriesTransientRemoveFailure(t *testing.T) {
	lockDir := filepath.Join(t.TempDir(), "config.json.oauth.lock.lock")
	lock, err := acquireOAuthRefreshDirLock(context.Background(), lockDir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	failures := 2
	oauthRefreshLockRemoveAll = func(path string) error {
		if failures > 0 {
			failures--
			return errors.New("sharing violation")
		}
		return os.RemoveAll(path)
	}
	t.Cleanup(func() { oauthRefreshLockRemoveAll = os.RemoveAll })

	if err := lock.Unlock(); err != nil {
		t.Fatalf("expected unlock to retry, got %v", err)
	}
	if _, err := os.Stat(lockDir); !os.IsNotExist(err) {
		t.Fatalf("expected lock directory removed, got %v", err)
	}
}

func TestOAuthRefreshDirLockUnlockDoesNotRemoveNewOwner(t *testing.T) {
	lockDir := filepath.Join(t.TempDir(), "config.json.oauth.lock.lock")
	lock, err := acquireOAuthRefreshDirLock(context.Background(), lockDir, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Unlock()
	staleLock := &oauthRefreshLock{path: lockDir, owner: "stale-owner"}
	if err := staleLock.Unlock(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(lockDir); err != nil {
		t.Fatalf("expected foreign owner unlock to leave lock in place: %v", err)
	}
}

// While another process holds the refresh lock, a token inside the refresh
// leeway still authenticates; only an expired one fails. The cached refresh
// token is never used without the lock.
func TestProfileAuthUsesUnexpiredTokenWhenRefreshLockIsBusy(t *testing.T) {
	for _, tc := range []struct {
		name      string
		expiresIn time.Duration
		wantErr   bool
	}{
		{"within leeway", 30 * time.Second, false},
		{"expired", -time.Minute, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var refreshes atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				refreshes.Add(1)
				w.WriteHeader(http.StatusInternalServerError)
			}))
			defer srv.Close()

			path := filepath.Join(t.TempDir(), "config.json")
			profile := configProfile{
				APIURL: srv.URL,
				OAuth:  configOAuth{AccessToken: "cached-access", RefreshToken: "cached-refresh", ExpiresAt: time.Now().Add(tc.expiresIn).UTC().Format(time.RFC3339)},
			}
			cfg := configFile{Profiles: map[string]configProfile{"default": profile}}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0600); err != nil {
				t.Fatal(err)
			}
			held, err := acquireOAuthRefreshLock(context.Background(), path+".oauth.lock")
			if err != nil {
				t.Fatal(err)
			}
			defer held.Unlock()

			auth := &profileAuth{state: &profileState{path: path, profileName: "default", cfg: cfg}}
			ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
			defer cancel()
			got, err := auth.currentProfile(ctx)
			if tc.wantErr {
				if _, ok := errors.AsType[*ProfileAuthError](err); !ok {
					t.Fatalf("expected profile auth error, got %v", err)
				}
			} else {
				if err != nil {
					t.Fatalf("expected cached token while lock is busy, got %v", err)
				}
				if got.OAuth.AccessToken != "cached-access" {
					t.Fatalf("got access token %q", got.OAuth.AccessToken)
				}
			}
			if n := refreshes.Load(); n != 0 {
				t.Fatalf("refreshed %d times without the lock", n)
			}
		})
	}
}

func TestConfigPathCanonicalizesAliases(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".langsmith")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(dir, "config.json")
	if err := os.WriteFile(target, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(home)
	for _, path := range []string{"", target, "~/.langsmith/config.json", ".langsmith/config.json"} {
		t.Setenv("LANGSMITH_CONFIG_FILE", path)
		if got := configPath(); got != want {
			t.Errorf("%q: got %q, want %q", path, got, want)
		}
	}
	t.Run("symlink", func(t *testing.T) {
		alias := filepath.Join(home, "alias.json")
		if err := os.Symlink(target, alias); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		t.Setenv("LANGSMITH_CONFIG_FILE", alias)
		if got := configPath(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	})
}

// Each waiter must get the lock as soon as the one before it releases it, while
// the others keep polling. Waiting out the staleness window instead uses up the
// whole refresh timeout.
func TestOAuthRefreshLockHandsOffBetweenWaiters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json.oauth.lock")
	held, err := acquireOAuthRefreshLock(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}

	const waiters = 8
	var holders atomic.Int32
	done := make(chan error, waiters)
	for range waiters {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			lock, err := acquireOAuthRefreshLock(ctx, path)
			if err != nil {
				done <- err
				return
			}
			if n := holders.Add(1); n != 1 {
				err = fmt.Errorf("%d holders at once", n)
			}
			time.Sleep(5 * time.Millisecond)
			holders.Add(-1)
			if unlockErr := lock.Unlock(); err == nil {
				err = unlockErr
			}
			done <- err
		}()
	}

	select {
	case err := <-done:
		t.Fatalf("waiter returned while the lock was held: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}
	for range waiters {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

// Another command can be reading the config when a refresh saves the rotated
// tokens. The save must still land: the server has already rotated the refresh
// token, so losing the new one forces the user to log in again.
func TestSaveProfileOAuthWhileConfigIsOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(`{"profiles":{"dev":{"oauth":{"refresh_token":"old-refresh-token"}}}}`), 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	closed := make(chan struct{})
	time.AfterFunc(50*time.Millisecond, func() {
		_ = reader.Close()
		close(closed)
	})
	t.Cleanup(func() { <-closed })

	if err := saveProfileOAuth(path, "dev", configProfile{OAuth: configOAuth{AccessToken: "new-access-token", RefreshToken: "new-refresh-token"}}); err != nil {
		t.Fatal(err)
	}
	_, p, err := loadProfileConfigFromPath(path, "dev")
	if err != nil {
		t.Fatal(err)
	}
	if p.OAuth.RefreshToken != "new-refresh-token" {
		t.Fatalf("expected the rotated refresh token to be saved, got %q", p.OAuth.RefreshToken)
	}
}

func TestLoadProfileOptions_RefreshTokenOnlyBeforeProfileAPIKey(t *testing.T) {
	clearAuthEnv(t)
	tokenRequests := 0
	var apiAuth string
	var apiKey string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			tokenRequests++
			if err := r.ParseForm(); err != nil {
				t.Fatal(err)
			}
			if got := r.FormValue("refresh_token"); got != "profile-refresh-token" {
				t.Fatalf("expected profile refresh token, got %q", got)
			}
			_ = json.NewEncoder(w).Encode(oauthTokenResponse{
				AccessToken:  "new-access-token",
				ExpiresIn:    300,
				RefreshToken: "new-refresh-token",
			})
		case "/info":
			apiAuth = r.Header.Get("Authorization")
			apiKey = r.Header.Get("X-API-Key")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "profile-api-key",
      "api_url": "` + ts.URL + `",
      "oauth": {
        "refresh_token": "profile-refresh-token"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	cfg := applyOptions(t, opts)
	if got := cfg.Request.Header.Get("X-API-Key"); got != "" {
		t.Fatalf("expected no initial X-API-Key before refresh, got %q", got)
	}
	if tokenRequests != 0 {
		t.Fatalf("expected no token request before API request, got %d", tokenRequests)
	}

	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
		t.Fatal(err)
	}
	if tokenRequests != 1 {
		t.Fatalf("expected one token request during API request, got %d", tokenRequests)
	}
	if apiKey != "" {
		t.Fatalf("expected refreshed OAuth to suppress profile API key, got %q", apiKey)
	}
	if apiAuth != "Bearer new-access-token" {
		t.Fatalf("expected refreshed bearer token on API request, got %q", apiAuth)
	}
}

func TestLoadProfileOptions_RefreshUsesProfileAPIURL(t *testing.T) {
	clearAuthEnv(t)
	tokenRequests := 0
	profileTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" {
			http.NotFound(w, r)
			return
		}
		tokenRequests++
		_ = json.NewEncoder(w).Encode(oauthTokenResponse{
			AccessToken:  "new-access-token",
			ExpiresIn:    300,
			RefreshToken: "new-refresh-token",
		})
	}))
	defer profileTS.Close()

	apiRequests := 0
	overrideTokenRequests := 0
	var apiAuth string
	apiTS := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/info":
			apiRequests++
			apiAuth = r.Header.Get("Authorization")
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"ok": "true"})
		case "/oauth/token":
			overrideTokenRequests++
			http.Error(w, "refresh should use profile api_url", http.StatusTeapot)
		default:
			http.NotFound(w, r)
		}
	}))
	defer apiTS.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_url": "` + profileTS.URL + `",
      "oauth": {
        "access_token": "old-access-token",
        "refresh_token": "old-refresh-token",
        "expires_at": "` + time.Now().Add(-time.Minute).UTC().Format(time.RFC3339) + `"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := append(profileOptions(), option.WithBaseURL(apiTS.URL))
	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
		t.Fatal(err)
	}
	if tokenRequests != 1 {
		t.Fatalf("expected refresh against profile api_url, got %d token requests", tokenRequests)
	}
	if overrideTokenRequests != 0 {
		t.Fatalf("expected no refresh against request base URL, got %d", overrideTokenRequests)
	}
	if apiRequests != 1 {
		t.Fatalf("expected one API request, got %d", apiRequests)
	}
	if apiAuth != "Bearer new-access-token" {
		t.Fatalf("expected refreshed bearer token on API request, got %q", apiAuth)
	}
}

func TestLoadProfileOptions_OAuthAccessTokenOverridesProfileAPIKey(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "some-key",
      "oauth": {
        "access_token": "oauth-access-token"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	opts := profileOptions()
	cfg := applyOptions(t, opts)
	if cfg.APIKey != "" {
		t.Fatalf("expected profile OAuth token to take precedence over profile API key")
	}
	if cfg.OAuthAccessToken != "oauth-access-token" {
		t.Fatalf("expected profile OAuth token, got %q", cfg.OAuthAccessToken)
	}
	if got := cfg.Request.Header.Get("X-API-Key"); got != "" {
		t.Fatalf("expected no X-API-Key header, got %q", got)
	}
}

func TestLoadProfileOptions_EnvAuthSuppressesProfileAuth(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "profile-key",
      "api_url": "https://profile.example.com",
      "workspace_id": "ws-profile",
      "oauth": {
        "access_token": "profile-access-token"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")
	t.Setenv("LANGSMITH_API_KEY", "env-api-key")

	opts := profileOptions()
	cfg := applyOptions(t, opts)
	if cfg.APIKey != "" || cfg.OAuthAccessToken != "" {
		t.Fatalf("expected profile auth to be suppressed when env auth is set")
	}
	if got := cfg.Request.Header.Get("authorization"); got != "" {
		t.Fatalf("expected no profile Authorization header, got %q", got)
	}
	if cfg.TenantID != "ws-profile" {
		t.Fatalf("expected profile workspace to remain available, got %q", cfg.TenantID)
	}
}

func TestWithProfileOverridesDefaultProfile(t *testing.T) {
	clearAuthEnv(t)
	var gotAPIKey string
	var gotAuth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/info" {
			t.Fatalf("unexpected path: %s", r.URL.Path)
		}
		gotAPIKey = r.Header.Get("X-API-Key")
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"version": "test"})
	}))
	defer ts.Close()

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "default",
  "profiles": {
    "default": {
      "api_key": "default-api-key"
    },
    "prod": {
      "oauth": {
        "access_token": "prod-access-token"
      }
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	client := NewClient(WithProfile("prod"), option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	if _, err := client.Info.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if gotAuth != "Bearer prod-access-token" {
		t.Fatalf("expected explicit profile bearer auth, got %q", gotAuth)
	}
	if gotAPIKey != "" {
		t.Fatalf("expected explicit OAuth profile to override default API key, got %q", gotAPIKey)
	}
}

// unsetTenantEnv removes the tenant/workspace env vars (absent, not empty:
// DefaultClientOptions treats a present-but-empty value as an explicit clear).
func unsetTenantEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"LANGSMITH_TENANT_ID", "LANGSMITH_WORKSPACE_ID"} {
		if orig, ok := os.LookupEnv(k); ok {
			k, orig := k, orig
			t.Cleanup(func() { _ = os.Setenv(k, orig) })
		}
		_ = os.Unsetenv(k)
	}
}

func TestWithProfileClearsInheritedTenantWhenWorkspaceless(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "workspace_id": "prod-workspace-id"
    },
    "aws": {
      "api_key": "aws-api-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("aws")))
	if cfg.TenantID != "" {
		t.Fatalf("expected tenant cleared for workspace-less profile, got %q", cfg.TenantID)
	}
	if got := cfg.Request.Header.Get("X-Tenant-Id"); got != "" {
		t.Fatalf("expected no X-Tenant-Id header, got %q: current_profile tenant leaked", got)
	}
}

func TestWithProfileAppliesProfileWorkspace(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "workspace_id": "prod-workspace-id"
    },
    "staging": {
      "api_key": "staging-api-key",
      "workspace_id": "staging-workspace-id"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("staging")))
	if cfg.TenantID != "staging-workspace-id" {
		t.Fatalf("expected selected profile workspace tenant, got %q", cfg.TenantID)
	}
	if got := cfg.Request.Header.Get("X-Tenant-Id"); got != "staging-workspace-id" {
		t.Fatalf("expected X-Tenant-Id=staging-workspace-id, got %q", got)
	}
}

func TestWithProfileKeepsEnvTenantForWorkspacelessProfile(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	t.Setenv("LANGSMITH_TENANT_ID", "env-tenant")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "workspace_id": "prod-workspace-id"
    },
    "aws": {
      "api_key": "aws-api-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// A tenant env var must win over the workspace-less profile's clear.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("aws")))
	if cfg.TenantID != "env-tenant" {
		t.Fatalf("expected env tenant to survive WithProfile, got %q", cfg.TenantID)
	}
	if got := cfg.Request.Header.Get("X-Tenant-Id"); got != "env-tenant" {
		t.Fatalf("expected X-Tenant-Id=env-tenant, got %q", got)
	}
}

func TestWithProfileClearsInheritedBaseURLWhenURLless(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	// Endpoint must be absent for the reset to apply (a present-but-empty value
	// makes DefaultClientOptions apply WithBaseURL("")). clearAuthEnv's cleanup
	// restores the original value after the test.
	_ = os.Unsetenv("LANGSMITH_ENDPOINT")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "api_url": "https://prod-host.example.com",
      "workspace_id": "prod-workspace-id"
    },
    "aws": {
      "api_key": "aws-api-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// A url-less explicit profile must not inherit current_profile's api_url;
	// BaseURL resets to nil so the SDK falls back to the default endpoint.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("aws")))
	if cfg.BaseURL != nil {
		t.Fatalf("expected base URL cleared (nil => default) for url-less profile, got %q: current_profile URL leaked", cfg.BaseURL)
	}
}

func TestWithProfileKeepsEnvEndpointForURLlessProfile(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	t.Setenv("LANGSMITH_ENDPOINT", "https://env-host.example.com")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "api_url": "https://prod-host.example.com",
      "workspace_id": "prod-workspace-id"
    },
    "aws": {
      "api_key": "aws-api-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// LANGSMITH_ENDPOINT must win over the url-less profile's base-URL reset.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("aws")))
	if cfg.BaseURL == nil || cfg.BaseURL.String() != "https://env-host.example.com" {
		t.Fatalf("expected env endpoint to survive WithProfile, got %v", cfg.BaseURL)
	}
}

func TestWithProfileEnvTenantBeatsProfileWorkspace(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	t.Setenv("LANGSMITH_WORKSPACE_ID", "env-workspace-id")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "workspace_id": "prod-workspace-id"
    },
    "staging": {
      "api_key": "staging-api-key",
      "workspace_id": "staging-workspace-id"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// A tenant env var must win over the selected profile's own workspace_id,
	// matching env-overrides-profile precedence.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("staging")))
	if cfg.TenantID != "env-workspace-id" {
		t.Fatalf("expected env workspace to win over profile workspace, got %q", cfg.TenantID)
	}
	if got := cfg.Request.Header.Get("X-Tenant-Id"); got != "env-workspace-id" {
		t.Fatalf("expected X-Tenant-Id=env-workspace-id, got %q", got)
	}
}

func TestWithProfileEnvEndpointBeatsProfileURL(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	t.Setenv("LANGSMITH_ENDPOINT", "https://env-host.example.com")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key",
      "api_url": "https://prod-host.example.com"
    },
    "staging": {
      "api_key": "staging-api-key",
      "api_url": "https://staging-host.example.com"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// LANGSMITH_ENDPOINT must win over the selected profile's own api_url.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("staging")))
	if cfg.BaseURL == nil || cfg.BaseURL.String() != "https://env-host.example.com" {
		t.Fatalf("expected env endpoint to win over profile api_url, got %v", cfg.BaseURL)
	}
}

func TestWithProfileClearsInheritedAPIKeyForCredentiallessProfile(t *testing.T) {
	clearAuthEnv(t)
	unsetTenantEnv(t)
	// API key env must be absent (not empty): a present-but-empty value makes
	// DefaultClientOptions apply WithAPIKey(""), which would clear the ambient key
	// before WithProfile runs and mask the leak. clearAuthEnv's cleanup restores it.
	_ = os.Unsetenv("LANGSMITH_API_KEY")

	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "current_profile": "prod",
  "profiles": {
    "prod": {
      "api_key": "prod-api-key"
    },
    "bare": {
      "workspace_id": "bare-workspace-id"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")

	// An explicitly selected profile with no credentials must not inherit
	// current_profile's API key.
	cfg := applyOptions(t, append(DefaultClientOptions(), WithProfile("bare")))
	if cfg.APIKey != "" {
		t.Fatalf("expected inherited API key cleared for credential-less profile, got %q", cfg.APIKey)
	}
	if got := cfg.Request.Header.Get("X-API-Key"); got != "" {
		t.Fatalf("expected no X-API-Key header, got %q: current_profile key leaked", got)
	}
}

// apiKeyRefServer records the X-API-Key and Authorization headers of each
// request it receives.
func apiKeyRefServer(t *testing.T) (*httptest.Server, func() (apiKey, auth string)) {
	t.Helper()
	var mu sync.Mutex
	var apiKey, auth string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		apiKey, auth = r.Header.Get("X-API-Key"), r.Header.Get("Authorization")
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"version": "test"})
	}))
	t.Cleanup(ts.Close)
	return ts, func() (string, string) {
		mu.Lock()
		defer mu.Unlock()
		return apiKey, auth
	}
}

func writeProfileConfig(t *testing.T, content string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")
}

// countingKeyCmd returns an api_key_cmd that prints key and appends a line to
// a file each time it runs, and a function that reports how many times it ran.
func countingKeyCmd(t *testing.T, key string) (string, func() int) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("api_key_cmd test uses a POSIX shell")
	}
	runs := filepath.Join(t.TempDir(), "runs")
	cmd := fmt.Sprintf("echo run >> %q; printf '%%s\\n' %q", runs, key)
	return cmd, func() int {
		data, err := os.ReadFile(runs)
		if errors.Is(err, os.ErrNotExist) {
			return 0
		}
		if err != nil {
			t.Fatal(err)
		}
		return strings.Count(string(data), "run")
	}
}

func TestProfileAPIKeyEnvIsReadAtRequestTime(t *testing.T) {
	clearAuthEnv(t)
	ts, got := apiKeyRefServer(t)
	writeProfileConfig(t, `{"current_profile": "prod", "profiles": {"prod": {"api_key_env": "PROD_LANGSMITH_KEY"}}}`)

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	t.Setenv("PROD_LANGSMITH_KEY", "env-ref-key")
	if _, err := client.Info.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if apiKey, _ := got(); apiKey != "env-ref-key" {
		t.Fatalf("expected key from api_key_env, got %q", apiKey)
	}
}

func TestProfileAPIKeyFromKeychain(t *testing.T) {
	clearAuthEnv(t)
	useMockKeychain(t)
	ts, got := apiKeyRefServer(t)
	writeProfileConfig(t, `{"current_profile": "prod", "profiles": {"prod": {"api_key": "keychain-key", "workspace_id": "ws-prod"}}}`)
	path := os.Getenv("LANGSMITH_CONFIG_FILE")
	moveProfileToKeychain(t, path, "prod")
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "keychain-key") {
		t.Fatalf("expected no API key in the config, got %s", data)
	}

	// LANGSMITH_API_KEY is set (to empty) here, which NewClient would apply
	// over the profile's key, so apply the profile options directly.
	opts := append(loadProfileOptions(), option.WithBaseURL(ts.URL))
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, nil, opts...); err != nil {
		t.Fatal(err)
	}
	if apiKey, _ := got(); apiKey != "keychain-key" {
		t.Fatalf("expected key from the keychain, got %q", apiKey)
	}
}

func TestProfileMissingKeychainEntryFailsRequest(t *testing.T) {
	clearAuthEnv(t)
	useMockKeychain(t)
	ts, _ := apiKeyRefServer(t)
	writeProfileConfig(t, `{"current_profile": "prod", "profiles": {"prod": {"secret_store": "keychain", "api_url": "`+ts.URL+`"}}}`)

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	_, err := client.Info.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "no entry was found; run 'langsmith auth login --profile prod'") {
		t.Fatalf("expected missing keychain entry error, got %v", err)
	}
	if _, err := client.Info.List(context.Background(), option.WithAPIKey("caller-key")); err != nil {
		t.Fatalf("expected a caller's API key to still work, got %v", err)
	}

	// An explicitly selected profile defers the error too, so a caller's key
	// set after it still works.
	explicit := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0), WithProfile("prod"))
	if _, err := explicit.Info.List(context.Background()); err == nil || !strings.Contains(err.Error(), "OS keychain") {
		t.Fatalf("expected WithProfile requests to report the keychain error, got %v", err)
	}
	withKey := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0), WithProfile("prod"), option.WithAPIKey("caller-key"))
	if _, err := withKey.Info.List(context.Background()); err != nil {
		t.Fatalf("expected a caller's API key after WithProfile to work, got %v", err)
	}
}

func TestProfileAPIKeyEnvUnsetFailsRequest(t *testing.T) {
	clearAuthEnv(t)
	ts, _ := apiKeyRefServer(t)
	writeProfileConfig(t, `{"current_profile": "prod", "profiles": {"prod": {"api_key_env": "PROD_LANGSMITH_KEY"}}}`)
	t.Setenv("PROD_LANGSMITH_KEY", "")

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	_, err := client.Info.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), "$PROD_LANGSMITH_KEY, which is not set") {
		t.Fatalf("expected unset api_key_env error, got %v", err)
	}
}

func TestProfileAPIKeyCmdRunsOncePerProcess(t *testing.T) {
	clearAuthEnv(t)
	ts, got := apiKeyRefServer(t)
	cmd, runs := countingKeyCmd(t, "cmd-ref-key")
	content, _ := json.Marshal(map[string]any{
		"current_profile": "prod",
		"profiles":        map[string]any{"prod": map[string]string{"api_key_cmd": cmd}},
	})
	writeProfileConfig(t, string(content))

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	for range 2 {
		if _, err := client.Info.List(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if apiKey, _ := got(); apiKey != "cmd-ref-key" {
		t.Fatalf("expected key from api_key_cmd, got %q", apiKey)
	}
	if n := runs(); n != 1 {
		t.Fatalf("expected api_key_cmd to run once, ran %d times", n)
	}
}

func TestProfileAPIKeyCmdFailureReportsStderr(t *testing.T) {
	clearAuthEnv(t)
	if runtime.GOOS == "windows" {
		t.Skip("api_key_cmd test uses a POSIX shell")
	}
	ts, _ := apiKeyRefServer(t)
	writeProfileConfig(t, `{"current_profile": "prod", "profiles": {"prod": {"api_key_cmd": "echo 'not signed in' >&2; exit 3"}}}`)

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	_, err := client.Info.List(context.Background())
	if err == nil || !strings.Contains(err.Error(), `profile "prod": api_key_cmd`) || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("expected api_key_cmd failure with stderr, got %v", err)
	}
}

func TestProfileAPIKeyCmdSkippedWhenCallerSetsAPIKey(t *testing.T) {
	clearAuthEnv(t)
	ts, got := apiKeyRefServer(t)
	cmd, runs := countingKeyCmd(t, "cmd-ref-key")
	content, _ := json.Marshal(map[string]any{
		"current_profile": "prod",
		"profiles":        map[string]any{"prod": map[string]string{"api_key_cmd": cmd}},
	})
	writeProfileConfig(t, string(content))

	client := NewClient(WithProfile("prod"), option.WithAPIKey("caller-key"), option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	if _, err := client.Info.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	if apiKey, _ := got(); apiKey != "caller-key" {
		t.Fatalf("expected caller key to win, got %q", apiKey)
	}
	if n := runs(); n != 0 {
		t.Fatalf("expected api_key_cmd not to run, ran %d times", n)
	}
}

func TestWithProfileAPIKeyRefOverridesDefaultOAuthProfile(t *testing.T) {
	clearAuthEnv(t)
	ts, got := apiKeyRefServer(t)
	writeProfileConfig(t, `{
  "current_profile": "default",
  "profiles": {
    "default": {"oauth": {"access_token": "default-access-token"}},
    "prod": {"api_key_env": "PROD_LANGSMITH_KEY"}
  }
}`)
	t.Setenv("PROD_LANGSMITH_KEY", "env-ref-key")

	client := NewClient(WithProfile("prod"), option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	if _, err := client.Info.List(context.Background()); err != nil {
		t.Fatal(err)
	}
	apiKey, auth := got()
	if apiKey != "env-ref-key" {
		t.Fatalf("expected explicit profile's api_key_env, got %q", apiKey)
	}
	if auth != "" {
		t.Fatalf("expected default profile bearer dropped, got %q", auth)
	}
}

func TestWithProfileMissingProfileReturnsError(t *testing.T) {
	clearAuthEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
  "profiles": {
    "default": {
      "api_key": "default-api-key"
    }
  }
}
`
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)

	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := requestconfig.RequestConfig{Request: req, HTTPClient: http.DefaultClient}
	err = cfg.Apply(WithProfile("missing"))
	if err == nil {
		t.Fatal("expected missing profile error")
	}
	if !strings.Contains(err.Error(), "profile not found: missing") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func applyOptions(t *testing.T, opts []option.RequestOption) requestconfig.RequestConfig {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "https://example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := requestconfig.RequestConfig{Request: req, HTTPClient: http.DefaultClient}
	if err := cfg.Apply(opts...); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func clearAuthEnv(t *testing.T) {
	t.Helper()
	t.Setenv("LANGSMITH_API_KEY", "")
	t.Setenv("LANGSMITH_ENDPOINT", "")
}

func TestProfileAPIKeyCmdRerunsAfterUnauthorized(t *testing.T) {
	clearAuthEnv(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer ts.Close()
	cmd, runs := countingKeyCmd(t, "rotated-away-key")
	content, _ := json.Marshal(map[string]any{
		"current_profile": "prod",
		"profiles":        map[string]any{"prod": map[string]string{"api_key_cmd": cmd}},
	})
	writeProfileConfig(t, string(content))

	client := NewClient(option.WithBaseURL(ts.URL), option.WithMaxRetries(0))
	for range 2 {
		_, _ = client.Info.List(context.Background())
	}
	if n := runs(); n != 2 {
		t.Fatalf("expected a rejected key to be forgotten and the command rerun, ran %d times", n)
	}
}

func TestForgetAPIKeyCmdKeepsNewerKey(t *testing.T) {
	const command = "test-forget-api-key-cmd"
	apiKeyCmdMu.Lock()
	apiKeyCmdKeys[command] = "new-key"
	apiKeyCmdMu.Unlock()
	t.Cleanup(func() { forgetAPIKeyCmd(command, "new-key") })

	forgetAPIKeyCmd(command, "old-key")
	apiKeyCmdMu.Lock()
	got := apiKeyCmdKeys[command]
	apiKeyCmdMu.Unlock()
	if got != "new-key" {
		t.Fatalf("a late 401 for an old key evicted the newer key, cache has %q", got)
	}
}
