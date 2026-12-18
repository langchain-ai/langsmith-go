package langsmith

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
	"github.com/zalando/go-keyring"
)

// writeOAuthProfileConfig writes a config with one OAuth profile whose access
// token has already expired, plus fields the SDK does not model.
func writeOAuthProfileConfig(t *testing.T, apiURL, issuer string) string {
	t.Helper()
	oauth := map[string]any{
		"access_token":  "old-access-token",
		"refresh_token": "old-refresh-token",
		"expires_at":    time.Now().Add(-time.Minute).UTC().Format(time.RFC3339),
	}
	if issuer != "" {
		oauth["issuer"] = issuer
	}
	cfg := map[string]any{
		"current_profile":  "default",
		"future_top_level": "keep-me",
		"profiles": map[string]any{
			"default": map[string]any{
				"api_url":        apiURL,
				"future_profile": "keep-me-too",
				"oauth":          oauth,
			},
			"other": map[string]any{"api_key": "other-key"},
		},
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LANGSMITH_CONFIG_FILE", path)
	t.Setenv("LANGSMITH_PROFILE", "")
	return path
}

// useMockKeychain replaces the OS keychain with an empty in-memory one, so a
// test never reads or writes the developer's real keychain.
func useMockKeychain(t *testing.T) {
	t.Helper()
	keyring.MockInit()
	t.Cleanup(keyring.MockInit)
}

// moveProfileToKeychain rewrites profileName in the config at path the way the
// CLI stores a keychain-backed profile: its api_key and OAuth tokens move to
// the keychain and secret_store is set.
func moveProfileToKeychain(t *testing.T, path, profileName string) {
	t.Helper()
	cfg := readConfigMap(t, path)
	p := cfg["profiles"].(map[string]any)[profileName].(map[string]any)
	var secrets profileSecrets
	secrets.APIKey, _ = p["api_key"].(string)
	delete(p, "api_key")
	if oauth, ok := p["oauth"].(map[string]any); ok {
		secrets.AccessToken, _ = oauth["access_token"].(string)
		secrets.RefreshToken, _ = oauth["refresh_token"].(string)
		delete(oauth, "access_token")
		delete(oauth, "refresh_token")
	}
	p["secret_store"] = secretStoreKeychain
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeProfileSecrets(path, profileName, secrets); err != nil {
		t.Fatal(err)
	}
}

func readKeychainSecrets(t *testing.T, path, profileName string) profileSecrets {
	t.Helper()
	secrets, err := readProfileSecrets(path, profileName)
	if err != nil {
		t.Fatal(err)
	}
	return secrets
}

func readConfigMap(t *testing.T, path string) map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("config is not valid JSON: %v\n%s", err, data)
	}
	return out
}

func tokenServer(t *testing.T, tokenRequests *atomic.Int32, respond func(w http.ResponseWriter, r *http.Request)) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			tokenRequests.Add(1)
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if got, want := r.FormValue("resource"), "http://"+r.Host; got != want {
				t.Errorf("expected resource %q, got %q", want, got)
			}
			respond(w, r)
		case "/info":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"auth": r.Header.Get("Authorization")})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func rotateTo(accessToken, refreshToken string) func(http.ResponseWriter, *http.Request) {
	return func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(oauthTokenResponse{
			AccessToken:  accessToken,
			ExpiresIn:    300,
			RefreshToken: refreshToken,
		})
	}
}

func TestRefreshPreservesFieldsTheSDKDoesNotModel(t *testing.T) {
	// "keychain-api-key" is a keychain profile whose OAuth tokens are still in
	// the file, as an older CLI leaves them; they must stay there.
	// "keychain-refresh-token" keeps only the refresh token in the keychain;
	// each token must go back where it came from.
	for _, store := range []string{"config", secretStoreKeychain, "keychain-api-key", "keychain-refresh-token"} {
		t.Run(store, func(t *testing.T) {
			clearAuthEnv(t)
			useMockKeychain(t)
			var tokenRequests atomic.Int32
			ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
			path := writeOAuthProfileConfig(t, ts.URL, ts.URL)
			switch store {
			case secretStoreKeychain:
				moveProfileToKeychain(t, path, "default")
			case "keychain-api-key":
				cfg := readConfigMap(t, path)
				cfg["profiles"].(map[string]any)["default"].(map[string]any)["secret_store"] = secretStoreKeychain
				data, _ := json.Marshal(cfg)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := writeProfileSecrets(path, "default", profileSecrets{APIKey: "keychain-key"}); err != nil {
					t.Fatal(err)
				}
			case "keychain-refresh-token":
				cfg := readConfigMap(t, path)
				p := cfg["profiles"].(map[string]any)["default"].(map[string]any)
				p["secret_store"] = secretStoreKeychain
				delete(p["oauth"].(map[string]any), "refresh_token")
				data, _ := json.Marshal(cfg)
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
				if err := writeProfileSecrets(path, "default", profileSecrets{APIKey: "keychain-key", RefreshToken: "old-refresh-token"}); err != nil {
					t.Fatal(err)
				}
			}

			var out map[string]string
			if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, loadProfileOptions()...); err != nil {
				t.Fatal(err)
			}
			if out["auth"] != "Bearer new-access-token" {
				t.Fatalf("expected refreshed token on request, got %q", out["auth"])
			}

			cfg := readConfigMap(t, path)
			if cfg["future_top_level"] != "keep-me" || cfg["current_profile"] != "default" {
				t.Fatalf("top-level fields not preserved: %v", cfg)
			}
			profiles := cfg["profiles"].(map[string]any)
			if other := profiles["other"].(map[string]any); other["api_key"] != "other-key" {
				t.Fatalf("other profile not preserved: %v", other)
			}
			p := profiles["default"].(map[string]any)
			if p["future_profile"] != "keep-me-too" {
				t.Fatalf("profile field not preserved: %v", p)
			}
			oauth := p["oauth"].(map[string]any)
			if oauth["issuer"] != ts.URL {
				t.Fatalf("expected issuer %q to survive refresh, got %v", ts.URL, oauth["issuer"])
			}
			if oauth["expires_at"] == nil {
				t.Fatalf("expected the new expiry saved in the config, got %v", oauth)
			}
			if store == secretStoreKeychain {
				if p["secret_store"] != secretStoreKeychain || oauth["access_token"] != nil || oauth["refresh_token"] != nil {
					t.Fatalf("expected tokens kept out of the keychain profile's config, got %v", p)
				}
				if got := readKeychainSecrets(t, path, "default"); got.AccessToken != "new-access-token" || got.RefreshToken != "new-refresh-token" {
					t.Fatalf("expected rotated tokens saved in the keychain, got %+v", got)
				}
			} else if store != "keychain-refresh-token" && (oauth["access_token"] != "new-access-token" || oauth["refresh_token"] != "new-refresh-token") {
				t.Fatalf("expected rotated tokens saved, got %v", oauth)
			}
			if store == "keychain-refresh-token" {
				if p["secret_store"] != secretStoreKeychain || oauth["access_token"] != "new-access-token" || oauth["refresh_token"] != nil {
					t.Fatalf("expected the access token in the file and the refresh token out of it, got %v", p)
				}
				if got := readKeychainSecrets(t, path, "default"); got != (profileSecrets{APIKey: "keychain-key", RefreshToken: "new-refresh-token"}) {
					t.Fatalf("expected the rotated refresh token in the keychain, got %+v", got)
				}
			}
			if store == "keychain-api-key" {
				if got := readKeychainSecrets(t, path, "default"); got != (profileSecrets{APIKey: "keychain-key"}) {
					t.Fatalf("expected the keychain entry unchanged, got %+v", got)
				}
			}
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if perm := info.Mode().Perm(); perm != 0600 {
				t.Fatalf("expected config mode 0600, got %#o", perm)
			}
		})
	}
}

func TestRefreshSavesTokensInConfigWhenKeychainWriteFails(t *testing.T) {
	clearAuthEnv(t)
	useMockKeychain(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
	path := writeOAuthProfileConfig(t, ts.URL, ts.URL)
	moveProfileToKeychain(t, path, "default")
	keyringSet = func(string, string, string) error { return errors.New("keychain is locked") }
	t.Cleanup(func() { keyringSet = keyring.Set })

	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, profileOptions()...); err != nil {
		t.Fatal(err)
	}
	if out["auth"] != "Bearer new-access-token" {
		t.Fatalf("expected refreshed token on request, got %q", out["auth"])
	}
	p := readConfigMap(t, path)["profiles"].(map[string]any)["default"].(map[string]any)
	oauth := p["oauth"].(map[string]any)
	if p["secret_store"] != nil || oauth["access_token"] != "new-access-token" || oauth["refresh_token"] != "new-refresh-token" {
		t.Fatalf("expected the rotated tokens saved in the config instead of the keychain, got %v", p)
	}
	if _, err := readProfileSecrets(path, "default"); err == nil {
		t.Fatal("expected the stale keychain entry removed")
	}
}

func TestRefreshUsesProfileIssuer(t *testing.T) {
	clearAuthEnv(t)
	var issuerRequests, apiHostTokenRequests atomic.Int32
	issuer := tokenServer(t, &issuerRequests, rotateTo("issuer-access-token", "issuer-refresh-token"))
	api := tokenServer(t, &apiHostTokenRequests, rotateTo("wrong", "wrong"))
	writeOAuthProfileConfig(t, api.URL, issuer.URL)

	headers, err := NewClient().AuthHeaders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := headers.Get("Authorization"); got != "Bearer issuer-access-token" {
		t.Fatalf("expected token from issuer, got %q", got)
	}
	if issuerRequests.Load() != 1 || apiHostTokenRequests.Load() != 0 {
		t.Fatalf("expected refresh against issuer only; issuer=%d api=%d", issuerRequests.Load(), apiHostTokenRequests.Load())
	}
}

func TestAuthHeadersReturnsCurrentTokenWithoutRefreshing(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
	path := writeOAuthProfileConfig(t, ts.URL, "")
	cfg := readConfigMap(t, path)
	oauth := cfg["profiles"].(map[string]any)["default"].(map[string]any)["oauth"].(map[string]any)
	oauth["expires_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	headers, err := NewClient(WithProfile("default")).AuthHeaders(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := headers.Get("Authorization"); got != "Bearer old-access-token" || tokenRequests.Load() != 0 {
		t.Fatalf("expected current token without refresh, got %q after %d refreshes", got, tokenRequests.Load())
	}
}

func TestAuthHeadersFollowClientPrecedence(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
	writeOAuthProfileConfig(t, ts.URL, "")
	ctx := context.Background()

	if _, err := NewClient(WithProfile("missing")).AuthHeaders(ctx); err == nil {
		t.Fatal("expected error for missing profile")
	}

	headers, err := NewClient(WithProfile("other")).AuthHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if headers.Get("X-API-Key") != "other-key" || headers.Get("Authorization") != "" {
		t.Fatalf("expected the selected API key profile's key, got %v", headers)
	}

	headers, err = NewClient(option.WithAPIKey("explicit-key")).AuthHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if headers.Get("X-API-Key") != "explicit-key" || headers.Get("Authorization") != "" {
		t.Fatalf("expected explicit API key over the default OAuth profile, got %v", headers)
	}

	t.Setenv("LANGSMITH_API_KEY", "env-key")
	headers, err = NewClient().AuthHeaders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if headers.Get("X-API-Key") != "env-key" || headers.Get("Authorization") != "" {
		t.Fatalf("expected LANGSMITH_API_KEY over the default OAuth profile, got %v", headers)
	}
	if got := tokenRequests.Load(); got != 0 {
		t.Fatalf("expected no refresh when API key auth wins, got %d", got)
	}
}

// Many processes that start after the access token expires must share one
// rotation. Replaying the rotated refresh token makes the server revoke every
// token for the identity, which forces the user to log in again.
func TestAuthHeadersConcurrentClientsRotateOnce(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	var mu sync.Mutex
	valid := "old-refresh-token"
	ts := tokenServer(t, &tokenRequests, func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.FormValue("refresh_token") != valid {
			w.WriteHeader(http.StatusBadRequest)
			_ = json.NewEncoder(w).Encode(oauthErrorResponse{Code: "invalid_grant", ErrorDescription: "refresh token has been revoked"})
			return
		}
		valid = "new-refresh-token"
		time.Sleep(20 * time.Millisecond)
		rotateTo("new-access-token", valid)(w, r)
	})
	writeOAuthProfileConfig(t, ts.URL, "")

	const callers = 8
	var wg sync.WaitGroup
	errs := make(chan error, callers)
	for range callers {
		wg.Go(func() {
			headers, err := NewClient().AuthHeaders(context.Background())
			if got := headers.Get("Authorization"); err == nil && got != "Bearer new-access-token" {
				err = errors.New("unexpected authorization " + got)
			}
			errs <- err
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("expected exactly one refresh, got %d", got)
	}
}

func TestExpiredTokenWithRejectedRefreshReturnsReauthError(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(oauthErrorResponse{Code: "invalid_grant", ErrorDescription: "refresh token has been revoked"})
	})
	writeOAuthProfileConfig(t, ts.URL, "")

	var out map[string]string
	err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out,
		append(profileOptions(), option.WithMaxRetries(2))...)
	var authErr *ProfileAuthError
	if !errors.As(err, &authErr) {
		t.Fatalf("expected ProfileAuthError, got %v", err)
	}
	if authErr.Profile != "default" || !strings.Contains(err.Error(), "langsmith auth login --profile default") {
		t.Fatalf("expected reauth hint for profile, got %q", err.Error())
	}
	// Retries must not replay a refresh token the server already rejected.
	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("expected one refresh attempt across retries, got %d", got)
	}
	if _, err := NewClient().AuthHeaders(context.Background()); !errors.As(err, &authErr) {
		t.Fatalf("expected ProfileAuthError from AuthHeaders, got %v", err)
	}
}

func TestAuthHeadersSkipsProfileRefreshTokenMarkedRevokedByMDA(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
	path := writeOAuthProfileConfig(t, ts.URL, "")
	marker := path + ".mda-revoked-37a8eec1ce19687d132fe29051dca629d164e2c4958ba141d5f4133a33f0688f"
	if err := os.WriteFile(marker, []byte("66e4f4e9739a9ef9a9d6e414cfd05780c4ab0eb03e21fbf90ebf87e76d4db8f6"), 0600); err != nil {
		t.Fatal(err)
	}

	var authErr *ProfileAuthError
	if _, err := NewClient().AuthHeaders(t.Context()); !errors.As(err, &authErr) {
		t.Fatalf("expected ProfileAuthError, got %v", err)
	}
	if got := tokenRequests.Load(); got != 0 {
		t.Fatalf("expected no refresh attempts for the marked token, got %d", got)
	}

	cfg := readConfigMap(t, path)
	oauth := cfg["profiles"].(map[string]any)["default"].(map[string]any)["oauth"].(map[string]any)
	oauth["refresh_token"] = "replacement-refresh-token"
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	headers, err := NewClient().AuthHeaders(t.Context())
	if err != nil || headers.Get("Authorization") != "Bearer new-access-token" || tokenRequests.Load() != 1 {
		t.Fatalf("expected one successful refresh for the replacement token, got headers %v, error %v, attempts %d", headers, err, tokenRequests.Load())
	}
}

func TestUnexpiredTokenIsUsedWhenRefreshFails(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	path := writeOAuthProfileConfig(t, ts.URL, "")
	cfg := readConfigMap(t, path)
	oauth := cfg["profiles"].(map[string]any)["default"].(map[string]any)["oauth"].(map[string]any)
	// Inside the refresh leeway, but not yet expired.
	oauth["expires_at"] = time.Now().Add(30 * time.Second).UTC().Format(time.RFC3339)
	data, _ := json.Marshal(cfg)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}

	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, profileOptions()...); err != nil {
		t.Fatal(err)
	}
	if out["auth"] != "Bearer old-access-token" {
		t.Fatalf("expected still-valid token to be used, got %q", out["auth"])
	}
}

func TestExplicitBearerBeatsDefaultProfile(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("profile-access-token", "profile-refresh-token"))
	writeOAuthProfileConfig(t, ts.URL, "")

	explicit := jwtWithSubject(t, "explicit-user")
	var gotUserID string
	opts := append(profileOptions(),
		option.WithHeader("Authorization", "Bearer "+explicit),
		option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
			gotUserID = req.Header.Get("X-User-Id")
			return next(req)
		}),
	)
	var out map[string]string
	if err := requestconfig.ExecuteNewRequest(context.Background(), http.MethodGet, "/info", nil, &out, opts...); err != nil {
		t.Fatal(err)
	}
	if out["auth"] != "Bearer "+explicit {
		t.Fatalf("expected explicit bearer, got %q", out["auth"])
	}
	if gotUserID != "explicit-user" {
		t.Fatalf("expected X-User-Id from explicit bearer, got %q", gotUserID)
	}
	if got := tokenRequests.Load(); got != 0 {
		t.Fatalf("expected no refresh of the unused default profile, got %d", got)
	}
}

func TestSandboxWebSocketHeadersRefreshExpiredToken(t *testing.T) {
	clearAuthEnv(t)
	var tokenRequests atomic.Int32
	ts := tokenServer(t, &tokenRequests, rotateTo("new-access-token", "new-refresh-token"))
	writeOAuthProfileConfig(t, ts.URL, "")

	headers, err := sandboxHeaders(context.Background(), "wss://sandbox.example.com/connect", NewClient().Options...)
	if err != nil {
		t.Fatal(err)
	}
	if got := headers.Get("Authorization"); got != "Bearer new-access-token" {
		t.Fatalf("expected refreshed token on WebSocket headers, got %q", got)
	}
	if got := tokenRequests.Load(); got != 1 {
		t.Fatalf("expected one refresh, got %d", got)
	}
}
