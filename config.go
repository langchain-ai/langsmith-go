package langsmith

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	authpkg "github.com/langchain-ai/langsmith-go/internal/auth"
	"github.com/langchain-ai/langsmith-go/internal/requestconfig"
	"github.com/langchain-ai/langsmith-go/option"
)

const (
	oauthClientID       = "langsmith-cli"
	tokenRefreshLeeway  = time.Minute
	tokenRefreshTimeout = 10 * time.Second
	apiKeyCmdTimeout    = 30 * time.Second
)

// configProfile holds per-profile configuration from ~/.langsmith/config.json.
// A profile uses api_key (X-API-Key header) or OAuth access_token
// (Authorization: Bearer header) for authentication. access_token is written
// by `langsmith login` under the profile's oauth object.
//
// Instead of storing the key, a profile can name where it lives: api_key_env
// is an environment variable, and api_key_cmd is a shell command that prints
// the key. api_key wins over api_key_env, which wins over api_key_cmd.
//
// A secret_store of "keychain" means api_key and the OAuth access and refresh
// tokens are kept in the OS keychain instead of the file (see
// config_keychain.go); they are read into the profile when it is loaded.
type configProfile struct {
	APIKey      string      `json:"api_key,omitempty"`
	APIKeyEnv   string      `json:"api_key_env,omitempty"`
	APIKeyCmd   string      `json:"api_key_cmd,omitempty"`
	APIURL      string      `json:"api_url,omitempty"`
	WorkspaceID string      `json:"workspace_id,omitempty"`
	SecretStore string      `json:"secret_store,omitempty"`
	OAuth       configOAuth `json:"oauth,omitempty"`
}

type configOAuth struct {
	AccessToken  string `json:"access_token,omitempty"`
	RefreshToken string `json:"refresh_token,omitempty"`
	ExpiresAt    string `json:"expires_at,omitempty"`
	// Issuer is the authorization server that issued the tokens, recorded by
	// `langsmith auth login`. It can differ from APIURL on BYOC deployments
	// that delegate OAuth to another host, and refreshes must go there.
	Issuer string `json:"issuer,omitempty"`
}

type configFile struct {
	CurrentProfile string                   `json:"current_profile,omitempty"`
	Profiles       map[string]configProfile `json:"profiles,omitempty"`
}

type profileState struct {
	path        string
	cfg         configFile
	profileName string
}

type profileAuth struct {
	state    *profileState
	override bool
	mu       sync.Mutex
	// rejected is the last refresh token the server refused, so SDK retries do
	// not replay it. A new login writes a different token and clears the block.
	rejected string
}

type oauthTokenResponse struct {
	AccessToken  string `json:"access_token"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
}

type oauthErrorResponse struct {
	Code             string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (e oauthErrorResponse) Error() string {
	if e.ErrorDescription == "" {
		return e.Code
	}
	return e.Code + ": " + e.ErrorDescription
}

// loadProfileOptions returns the client defaults that come from hand-written
// code: the active profile's options and the 204 No Content handling.
// DefaultClientOptions calls it for every client.
func loadProfileOptions() []option.RequestOption {
	return append(profileOptions(), withNoContentAsEmptyJSON())
}

// profileOptions reads ~/.langsmith/config.json and returns RequestOptions
// for the active profile. Returns nil if no config file exists or no matching
// profile is found.
//
// Profile selection priority:
//  1. LANGSMITH_PROFILE environment variable
//  2. current_profile key in config file
//  3. "default" profile
func profileOptions() []option.RequestOption {
	opts, _ := loadProfileOptionsForProfile("", false)
	return opts
}

func loadProfileOptionsForProfile(profileName string, explicit bool) ([]option.RequestOption, error) {
	state, err := loadProfileState(profileName, explicit)
	if err != nil {
		return nil, err
	}
	if state == nil {
		return nil, nil
	}
	p, ok := state.cfg.Profiles[state.profileName]
	if !ok {
		return nil, nil
	}

	envAuthSet := os.Getenv("LANGSMITH_API_KEY") != ""
	envTenantSet := os.Getenv("LANGSMITH_TENANT_ID") != "" || os.Getenv("LANGSMITH_WORKSPACE_ID") != ""
	envEndpointSet := os.Getenv("LANGSMITH_ENDPOINT") != ""
	var secretsErr error
	if !envAuthSet {
		secretsErr = fillProfileSecrets(state.path, state.profileName, &p)
		state.cfg.Profiles[state.profileName] = p
	}
	hasOAuth := p.OAuth.AccessToken != "" || p.OAuth.RefreshToken != ""

	var opts []option.RequestOption
	if !envEndpointSet {
		if p.APIURL != "" {
			opts = append(opts, option.WithBaseURL(p.APIURL))
		} else if explicit {
			opts = append(opts, resetBaseURL())
		}
	}
	if !envAuthSet {
		switch {
		case secretsErr != nil:
			opts = append(opts, withProfileSecretsError(secretsErr, explicit))
		case hasOAuth:
			opts = append(opts, withProfileAuth(&profileAuth{state: state, override: explicit}))
		case p.APIKey != "":
			opts = append(opts, option.WithAPIKey(p.APIKey))
		case p.APIKeyEnv != "" || p.APIKeyCmd != "":
			opts = append(opts, withProfileAPIKeyRef(state.profileName, p, explicit))
		case explicit:
			opts = append(opts, resetAPIKey())
		}
	}
	if !envTenantSet {
		if p.WorkspaceID != "" {
			opts = append(opts, option.WithTenantID(p.WorkspaceID))
		} else if explicit {
			opts = append(opts, resetTenantID())
		}
	}
	return opts, nil
}

func loadProfileState(profileName string, explicit bool) (*profileState, error) {
	path := configPath()
	data, err := os.ReadFile(path)
	if err != nil {
		if explicit {
			return nil, fmt.Errorf("reading LangSmith config: %w", err)
		}
		return nil, nil
	}

	var cfg configFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		if explicit {
			return nil, fmt.Errorf("parsing LangSmith config: %w", err)
		}
		return nil, nil
	}

	if profileName == "" {
		profileName = resolveProfileName(cfg)
	}
	if profileName == "" {
		return nil, nil
	}

	if _, ok := cfg.Profiles[profileName]; !ok {
		if explicit {
			return nil, fmt.Errorf("LangSmith profile not found: %s", profileName)
		}
		return nil, nil
	}
	return &profileState{path: path, cfg: cfg, profileName: profileName}, nil
}

// reset* clear a value an earlier option set, so an explicitly selected profile
// that omits a dimension replaces current_profile's rather than inheriting it.
func resetBaseURL() option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		r.BaseURL = nil
		return nil
	})
}

func resetAPIKey() option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		r.APIKey = ""
		r.Request.Header.Del("X-API-Key")
		return nil
	})
}

func resetTenantID() option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		r.TenantID = ""
		r.Request.Header.Del("X-Tenant-Id")
		return nil
	})
}

// WithProfile returns a request option that uses a named profile from the
// LangSmith config file. It is equivalent to selecting LANGSMITH_PROFILE for a
// single client without mutating process-wide environment variables.
func WithProfile(profileName string) option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		opts, err := loadProfileOptionsForProfile(profileName, true)
		if err != nil {
			return err
		}
		return r.Apply(opts...)
	})
}

func withProfileAuth(auth *profileAuth) option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		name, value, token := auth.currentAuthHeader()
		useProfileAuth := name != "" && (r.APIKey == "" || auth.override)
		if useProfileAuth && token != "" {
			r.OAuthAccessToken = token
			authpkg.SetUserIDHeaderFromAccessToken(r.Request.Header, token)
		}
		if useProfileAuth {
			if auth.override && !strings.EqualFold(name, "X-API-Key") {
				r.APIKey = ""
				r.Request.Header.Del("X-API-Key")
			}
			r.Request.Header.Set(name, value)
		}
		profileAuthorization := r.Request.Header.Get("Authorization")
		return r.Apply(option.WithMiddleware(func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
			if req.Header.Get("X-API-Key") != "" && !auth.override {
				req.Header.Del("Authorization")
				req.Header.Del("X-User-Id")
				return next(req)
			}
			// A bearer the caller set after this option beats the default
			// profile, like an explicit API key does, and must not trigger a
			// refresh of a profile the request does not use.
			if bearer := req.Header.Get("Authorization"); bearer != "" && bearer != profileAuthorization && !auth.override {
				req.Header.Del("X-User-Id")
				authpkg.SetUserIDHeaderFromAccessToken(req.Header, strings.TrimPrefix(bearer, "Bearer "))
				return next(req)
			}
			name, value, token, err := auth.authHeader(req.Context())
			if err != nil {
				return nil, err
			}
			if name != "" {
				if auth.override && !strings.EqualFold(name, "X-API-Key") {
					req.Header.Del("X-API-Key")
				}
				if strings.EqualFold(name, "X-API-Key") {
					req.Header.Del("Authorization")
					req.Header.Del("X-User-Id")
				}
				req.Header.Set(name, value)
				if token != "" {
					authpkg.SetUserIDHeaderFromAccessToken(req.Header, token)
				}
			}
			return next(req)
		}))
	})
}

// withProfileAPIKeyRef reads a profile's api_key_env or api_key_cmd when a
// request is sent rather than when options are applied, so the command runs
// only for requests that need it and an API key the caller sets after this
// option wins without running it. An explicitly selected profile clears
// earlier credentials and puts its middleware first, so a default OAuth
// profile's middleware sees the key and steps aside, as it does for api_key.
func withProfileAPIKeyRef(profileName string, p configProfile, override bool) option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		mw := func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
			if req.Header.Get("X-API-Key") != "" || req.Header.Get("Authorization") != "" {
				return next(req)
			}
			key, err := resolveProfileAPIKeyRef(req.Context(), profileName, p)
			if err != nil {
				return nil, err
			}
			req.Header.Set("X-API-Key", key)
			resp, err := next(req)
			if err == nil && resp.StatusCode == http.StatusUnauthorized && p.APIKeyEnv == "" {
				// The command's key may have been rotated; run it again next time.
				forgetAPIKeyCmd(p.APIKeyCmd, key)
			}
			return resp, err
		}
		if !override {
			return r.Apply(option.WithMiddleware(mw))
		}
		r.APIKey = ""
		r.OAuthAccessToken = ""
		for _, name := range []string{"X-API-Key", "Authorization", "X-User-Id"} {
			r.Request.Header.Del(name)
		}
		r.Middlewares = append([]option.Middleware{mw}, r.Middlewares...)
		return nil
	})
}

// withProfileSecretsError fails requests that would have used a profile's
// keychain credentials when the keychain could not be read, rather than
// sending them unauthenticated. A request the caller authenticates itself, for
// example with an API key set after this option, is sent as usual. Like
// withProfileAPIKeyRef, an explicitly selected profile clears earlier
// credentials and puts its middleware first.
func withProfileSecretsError(err error, override bool) option.RequestOption {
	return requestconfig.RequestOptionFunc(func(r *requestconfig.RequestConfig) error {
		mw := func(req *http.Request, next option.MiddlewareNext) (*http.Response, error) {
			if req.Header.Get("X-API-Key") != "" || req.Header.Get("Authorization") != "" {
				return next(req)
			}
			return nil, err
		}
		if !override {
			return r.Apply(option.WithMiddleware(mw))
		}
		r.APIKey = ""
		r.OAuthAccessToken = ""
		for _, name := range []string{"X-API-Key", "Authorization", "X-User-Id"} {
			r.Request.Header.Del(name)
		}
		r.Middlewares = append([]option.Middleware{mw}, r.Middlewares...)
		return nil
	})
}

func resolveProfileAPIKeyRef(ctx context.Context, profileName string, p configProfile) (string, error) {
	if p.APIKeyEnv != "" {
		if key := strings.TrimSpace(os.Getenv(p.APIKeyEnv)); key != "" {
			return key, nil
		}
		return "", fmt.Errorf("LangSmith profile %q reads its API key from $%s, which is not set", profileName, p.APIKeyEnv)
	}
	key, err := runAPIKeyCmd(ctx, p.APIKeyCmd)
	if err != nil {
		return "", fmt.Errorf("LangSmith profile %q: api_key_cmd: %w", profileName, err)
	}
	return key, nil
}

// apiKeyCmdKeys caches each api_key_cmd's key, so a command such as a password
// manager lookup runs once rather than per request. Failures are not cached,
// and a key the server rejects is forgotten, so the next request runs the
// command again.
var (
	apiKeyCmdMu   sync.Mutex
	apiKeyCmdKeys = map[string]string{}
)

func runAPIKeyCmd(ctx context.Context, command string) (string, error) {
	apiKeyCmdMu.Lock()
	defer apiKeyCmdMu.Unlock()
	if key, ok := apiKeyCmdKeys[command]; ok {
		return key, nil
	}

	ctx, cancel := context.WithTimeout(ctx, apiKeyCmdTimeout)
	defer cancel()
	out, err := shellCommand(ctx, command).Output()
	if err != nil {
		if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
			if stderr := lastLine(exitErr.Stderr); stderr != "" {
				return "", fmt.Errorf("%w: %s", err, stderr)
			}
		}
		return "", err
	}
	key := strings.TrimSpace(string(out))
	if key == "" {
		return "", errors.New("command printed no API key")
	}
	apiKeyCmdKeys[command] = key
	return key, nil
}

// forgetAPIKeyCmd drops command's cached key if it is still the rejected one,
// so a late 401 for an old key does not evict a newer key another request
// already fetched.
func forgetAPIKeyCmd(command, rejected string) {
	apiKeyCmdMu.Lock()
	defer apiKeyCmdMu.Unlock()
	if apiKeyCmdKeys[command] == rejected {
		delete(apiKeyCmdKeys, command)
	}
}

func shellCommand(ctx context.Context, command string) *exec.Cmd {
	if runtime.GOOS == "windows" {
		return exec.CommandContext(ctx, "cmd", "/C", command)
	}
	return exec.CommandContext(ctx, "/bin/sh", "-c", command)
}

// lastLine returns the last non-empty line of a command's stderr, which is
// usually its error message, capped so a noisy command cannot flood the error.
func lastLine(b []byte) string {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	line := strings.TrimSpace(lines[len(lines)-1])
	if len(line) > 200 {
		line = line[:200] + "..."
	}
	return line
}

// ProfileAuthError reports that a profile's OAuth access token has expired and
// could not be refreshed. When the server rejected the refresh token, the user
// has to log in again.
type ProfileAuthError struct {
	Profile string
	Err     error
}

func (e *ProfileAuthError) Error() string {
	return fmt.Sprintf(
		"refreshing OAuth token for LangSmith profile %q: %v; run 'langsmith auth login --profile %s' to reauthenticate",
		e.Profile, e.Err, e.Profile,
	)
}

func (e *ProfileAuthError) Unwrap() error { return e.Err }

// authHeaderNames are the headers AuthHeaders reports.
var authHeaderNames = []string{"Authorization", "X-API-Key", "X-Tenant-Id", "X-User-Id"}

// AuthHeaders returns the headers that authenticate this client's requests:
// Authorization or X-API-Key, plus X-Tenant-Id and X-User-Id when set. They
// are resolved exactly as for a real request, with the same option and
// environment precedence and a refresh of an expiring OAuth profile token, but
// no request is sent. Use it for transports the client does not drive or to
// hand credentials to another process.
func (r *Client) AuthHeaders(ctx context.Context, opts ...option.RequestOption) (http.Header, error) {
	headers, err := resolveRequestHeaders(ctx, "", slices.Concat(r.Options, opts)...)
	if err != nil {
		return nil, err
	}
	out := http.Header{}
	for _, name := range authHeaderNames {
		if values := headers.Values(name); len(values) > 0 {
			out[http.CanonicalHeaderKey(name)] = slices.Clone(values)
		}
	}
	return out, nil
}

// resolveRequestHeaders runs a request through the full option and middleware
// pipeline and returns the headers it would have sent, without sending it.
// Applying the options alone is not enough: profile auth refreshes OAuth
// tokens in middleware, so skipping it yields an expired token.
func resolveRequestHeaders(ctx context.Context, requestURL string, opts ...option.RequestOption) (http.Header, error) {
	var headers http.Header
	var base []option.RequestOption
	if u, err := url.Parse(requestURL); err == nil && u.IsAbs() {
		// The URL is used as-is, but a request still needs some base URL.
		base = append(base, option.WithBaseURL(u.Scheme+"://"+u.Host))
	}
	opts = append(slices.Concat(base, opts),
		option.WithMaxRetries(0),
		option.WithMiddleware(func(req *http.Request, _ option.MiddlewareNext) (*http.Response, error) {
			headers = req.Header.Clone()
			return &http.Response{StatusCode: http.StatusNoContent, Header: http.Header{}, Body: http.NoBody, Request: req}, nil
		}),
	)
	if err := requestconfig.ExecuteNewRequest(ctx, http.MethodGet, requestURL, nil, nil, opts...); err != nil {
		return nil, err
	}
	return headers, nil
}

func (a *profileAuth) currentAuthHeader() (name string, value string, token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.state.cfg.Profiles[a.state.profileName]
	if !ok {
		return "", "", ""
	}
	return currentAuthHeaderFromProfile(p)
}

func (a *profileAuth) authHeader(ctx context.Context) (name string, value string, token string, err error) {
	p, err := a.currentProfile(ctx)
	if err != nil {
		return "", "", "", err
	}
	name, value, token = authHeaderFromProfile(p)
	return name, value, token, nil
}

// currentProfile returns the profile with a usable access token, refreshing it
// first when it is missing or about to expire.
func (a *profileAuth) currentProfile(ctx context.Context) (configProfile, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.state.cfg.Profiles[a.state.profileName]
	if !ok {
		return configProfile{}, fmt.Errorf("LangSmith profile not found: %s", a.state.profileName)
	}
	if !shouldRefreshProfileToken(p) {
		return p, nil
	}

	cfg, fresh, err := refreshProfileLocked(ctx, a.state.path, a.state.profileName, a.rejected)
	if cfg.Profiles != nil {
		a.state.cfg = cfg
	}
	if err == nil {
		return fresh, nil
	}
	var oauthErr oauthErrorResponse
	if errors.As(err, &oauthErr) && oauthErr.Code == "invalid_grant" {
		a.rejected = fresh.OAuth.RefreshToken
	}
	if fresh.OAuth.RefreshToken != "" {
		p = fresh
	}
	// A token inside the refresh leeway still works, so a failed refresh only
	// matters once it has actually expired.
	if accessTokenUsable(p, time.Now()) {
		return p, nil
	}
	return p, &ProfileAuthError{Profile: a.state.profileName, Err: err}
}

var errRefreshTokenRejected = oauthErrorResponse{Code: "invalid_grant", ErrorDescription: "refresh token was already rejected"}

// refreshProfileLocked refreshes profileName's OAuth token while holding a lock
// file next to the config. Refresh tokens are single use: the server rotates
// them, and replaying a rotated one is treated as theft and revokes every token
// for the identity. Re-reading the config after taking the lock lets a caller
// that waited reuse the rotation another process just saved.
//
// The returned profile is the one read under the lock, even on error.
func refreshProfileLocked(ctx context.Context, path, profileName, rejected string) (configFile, configProfile, error) {
	ctx, cancel := context.WithTimeout(ctx, tokenRefreshTimeout)
	defer cancel()

	lock, err := acquireOAuthRefreshLock(ctx, path+".oauth.lock")
	if err != nil {
		return configFile{}, configProfile{}, fmt.Errorf(
			"acquiring OAuth refresh lock (another process may be refreshing; a lock left by a crashed process is released after %s): %w",
			oauthRefreshLockStaleAfter, err,
		)
	}
	defer lock.Unlock()

	cfg, p, err := loadProfileConfigFromPath(path, profileName)
	if err != nil {
		return configFile{}, configProfile{}, err
	}
	if !shouldRefreshProfileToken(p) {
		return cfg, p, nil
	}
	if (rejected != "" && p.OAuth.RefreshToken == rejected) || profileRefreshTokenMarkedRevoked(path, profileName, p.OAuth.RefreshToken) {
		return cfg, p, errRefreshTokenRejected
	}

	tokenURL := p.APIURL
	if p.OAuth.Issuer != "" {
		tokenURL = p.OAuth.Issuer
	}
	token, err := refreshOAuthToken(ctx, tokenURL, p.OAuth.RefreshToken)
	if err != nil {
		return cfg, p, err
	}
	applyTokenResponse(&p, token, time.Now())
	if err := saveProfileOAuth(path, profileName, p); err != nil {
		return cfg, p, fmt.Errorf("saving refreshed OAuth token: %w", err)
	}
	cfg.Profiles[profileName] = p
	return cfg, p, nil
}

func profileRefreshTokenMarkedRevoked(path, profileName, refreshToken string) bool {
	marker := fmt.Sprintf("%s.mda-revoked-%x", path, sha256.Sum256([]byte(profileName)))
	data, err := os.ReadFile(marker)
	return err == nil && string(data) == fmt.Sprintf("%x", sha256.Sum256([]byte(refreshToken)))
}

func loadProfileConfigFromPath(path, profileName string) (configFile, configProfile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return configFile{}, configProfile{}, err
	}

	var cfg configFile
	if err := json.Unmarshal(data, &cfg); err != nil {
		return configFile{}, configProfile{}, err
	}
	p, ok := cfg.Profiles[profileName]
	if !ok {
		return configFile{}, configProfile{}, fmt.Errorf("LangSmith profile not found: %s", profileName)
	}
	if err := fillProfileSecrets(path, profileName, &p); err != nil {
		return configFile{}, configProfile{}, err
	}
	cfg.Profiles[profileName] = p
	return cfg, p, nil
}

func currentAuthHeaderFromProfile(p configProfile) (name string, value string, token string) {
	if p.OAuth.AccessToken != "" {
		return "Authorization", "Bearer " + p.OAuth.AccessToken, p.OAuth.AccessToken
	}
	if p.OAuth.RefreshToken != "" {
		return "", "", ""
	}
	return authHeaderFromProfile(p)
}

func authHeaderFromProfile(p configProfile) (name string, value string, token string) {
	if p.OAuth.AccessToken != "" {
		return "Authorization", "Bearer " + p.OAuth.AccessToken, p.OAuth.AccessToken
	}
	if p.APIKey != "" {
		return "X-API-Key", p.APIKey, ""
	}
	return "", "", ""
}

// resolveProfileName determines which profile to use.
func resolveProfileName(cfg configFile) string {
	// 1. LANGSMITH_PROFILE env var
	if name, ok := os.LookupEnv("LANGSMITH_PROFILE"); ok && name != "" {
		return name
	}
	// 2. current_profile from config
	if cfg.CurrentProfile != "" {
		return cfg.CurrentProfile
	}
	// 3. "default" if it exists
	if _, ok := cfg.Profiles["default"]; ok {
		return "default"
	}
	return ""
}

// configPath returns the path to the config file.
func configPath() string {
	path := os.Getenv("LANGSMITH_CONFIG_FILE")
	if path == "" || path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		if path == "" {
			path = filepath.Join(home, ".langsmith", "config.json")
		} else {
			path = filepath.Join(home, strings.TrimLeft(path[1:], `/\`))
		}
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return ""
	}
	// Resolve symlinks so every alias of one config shares one refresh lock.
	// A config that does not exist yet (or cannot be resolved) keeps its
	// absolute path.
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return path
}

func shouldRefreshProfileToken(p configProfile) bool {
	if p.OAuth.RefreshToken == "" {
		return false
	}
	if p.OAuth.AccessToken == "" {
		return true
	}
	expiresAt, err := time.Parse(time.RFC3339, p.OAuth.ExpiresAt)
	if err != nil {
		return false
	}
	return !expiresAt.After(time.Now().Add(tokenRefreshLeeway))
}

// accessTokenUsable reports whether p has an access token that has not expired.
// A token without a parseable expiry is assumed usable.
func accessTokenUsable(p configProfile, now time.Time) bool {
	if p.OAuth.AccessToken == "" {
		return false
	}
	expiresAt, err := time.Parse(time.RFC3339, p.OAuth.ExpiresAt)
	return err != nil || expiresAt.After(now)
}

func refreshOAuthToken(ctx context.Context, apiURL, refreshToken string) (*oauthTokenResponse, error) {
	if apiURL == "" {
		apiURL = "https://api.smith.langchain.com"
	}
	endpoint, resource := resolveTokenTarget(ctx, apiURL)
	values := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {oauthClientID},
		"resource":      {resource},
		"refresh_token": {refreshToken},
	}
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewBufferString(values.Encode()),
	)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var oauthErr oauthErrorResponse
		if err := json.Unmarshal(body, &oauthErr); err == nil && oauthErr.Code != "" {
			return nil, oauthErr
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	var token oauthTokenResponse
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, err
	}
	if token.AccessToken == "" {
		return nil, fmt.Errorf("oauth refresh response missing access_token")
	}
	return &token, nil
}

func applyTokenResponse(p *configProfile, token *oauthTokenResponse, now time.Time) {
	p.OAuth.AccessToken = token.AccessToken
	if token.RefreshToken != "" {
		p.OAuth.RefreshToken = token.RefreshToken
	}
	if token.ExpiresIn > 0 {
		p.OAuth.ExpiresAt = now.Add(time.Duration(token.ExpiresIn) * time.Second).UTC().Format(time.RFC3339)
	}
}

// saveProfileOAuth writes a profile's rotated tokens back to the config file,
// or to the OS keychain for a keychain-backed profile. It patches the raw JSON
// rather than re-encoding configFile so fields the SDK does not model survive,
// and replaces the file atomically so a concurrent reader never sees it
// truncated.
//
// Tokens go back where they were read from: a keychain-backed profile whose
// file still holds its tokens keeps them there, so a client that reads only
// the file, such as an older CLI, does not lose them. When the keychain cannot
// be written, the profile's secrets go to the file and its secret_store is
// dropped: the server has already retired the old refresh token, so losing the
// new one would force the user to log in again.
func saveProfileOAuth(path, profileName string, p configProfile) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(data, &root); err != nil {
		return err
	}
	var profiles map[string]map[string]json.RawMessage
	if err := json.Unmarshal(root["profiles"], &profiles); err != nil {
		return err
	}
	profile, ok := profiles[profileName]
	if !ok {
		return fmt.Errorf("LangSmith profile not found: %s", profileName)
	}
	fields := map[string]json.RawMessage{}
	if raw, ok := profile["oauth"]; ok {
		if err := json.Unmarshal(raw, &fields); err != nil {
			return err
		}
	}
	values := map[string]string{
		"access_token":  p.OAuth.AccessToken,
		"refresh_token": p.OAuth.RefreshToken,
		"expires_at":    p.OAuth.ExpiresAt,
	}
	var store string
	if raw, ok := profile["secret_store"]; ok {
		_ = json.Unmarshal(raw, &store)
	}
	// Each token is saved where it was read from: the file if it holds it,
	// otherwise the keychain.
	_, accessInFile := fields["access_token"]
	_, refreshInFile := fields["refresh_token"]
	movedOutOfKeychain := false
	if store == secretStoreKeychain && (!accessInFile || !refreshInFile) {
		err := updateProfileSecrets(path, profileName, func(secrets *profileSecrets) {
			if !accessInFile {
				secrets.AccessToken = p.OAuth.AccessToken
			}
			if !refreshInFile {
				secrets.RefreshToken = p.OAuth.RefreshToken
			}
		})
		if err == nil {
			if !accessInFile {
				values["access_token"] = ""
			}
			if !refreshInFile {
				values["refresh_token"] = ""
			}
		} else {
			movedOutOfKeychain = true
			delete(profile, "secret_store")
			if p.APIKey != "" {
				if profile["api_key"], err = json.Marshal(p.APIKey); err != nil {
					return err
				}
			}
		}
	}
	for key, value := range values {
		if value == "" {
			delete(fields, key)
			continue
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return err
		}
		fields[key] = encoded
	}

	if profile["oauth"], err = json.Marshal(fields); err != nil {
		return err
	}
	if root["profiles"], err = json.Marshal(profiles); err != nil {
		return err
	}
	out, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(path, append(out, '\n'), 0600); err != nil {
		return err
	}
	if movedOutOfKeychain {
		deleteProfileSecrets(path, profileName)
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".langsmith-config-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Chmod(perm); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return replaceFile(tmp, path)
}

func normalizeConfigURL(apiURL string) string {
	return strings.TrimRight(normalizeBaseURL(strings.TrimRight(apiURL, "/")), "/")
}
