package langsmith

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	verifyTestKID         = "test-kid"
	verifyTestIssuer      = "https://app.example.com"
	verifyTestServiceHost = "0190aaaa-0000-7000-8000-000000000001--8080.svc.example.com"
	verifyTestCallbackURL = "https://integrator.example.com/sandbox-callback"
)

type verifyTestKey struct {
	kid  string
	priv ed25519.PrivateKey
}

func newVerifyTestKey(t *testing.T, kid string) verifyTestKey {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	return verifyTestKey{kid: kid, priv: priv}
}

func (k verifyTestKey) jwk() map[string]any {
	return map[string]any{
		"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig",
		"kid": k.kid, "key_ops": []string{"verify"}, "ext": true,
		"x": base64.RawURLEncoding.EncodeToString(k.priv.Public().(ed25519.PublicKey)),
	}
}

func (k verifyTestKey) sign(t *testing.T, claims map[string]any) string {
	return signVerifyTestToken(t, k.priv, map[string]any{"alg": "EdDSA", "kid": k.kid, "typ": "JWT"}, claims)
}

func signVerifyTestToken(t *testing.T, priv ed25519.PrivateKey, header, claims map[string]any) string {
	t.Helper()
	h, err := json.Marshal(header)
	require.NoError(t, err)
	c, err := json.Marshal(claims)
	require.NoError(t, err)
	input := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	return input + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(priv, []byte(input)))
}

func userTestClaims(overrides map[string]any) map[string]any {
	now := time.Now().Unix()
	claims := map[string]any{
		"iss": verifyTestIssuer, "sub": "user-123", "aud": []string{verifyTestServiceHost},
		"exp": now + 600, "iat": now, "email": "ada@example.com", "name": "Ada",
	}
	for k, v := range overrides {
		if v == nil {
			delete(claims, k)
		} else {
			claims[k] = v
		}
	}
	return claims
}

func callbackTestBody(t *testing.T, overrides map[string]any) []byte {
	t.Helper()
	payload := map[string]any{
		"host": "api.github.com",
		"port": 443,
		"identity": map[string]any{
			"tenant_id": "c82ac708-2532-4f48-91b5-2756d23af07e", "sandbox_id": "b2b86f7c-53cf-44a4-a972-76a7d1a4b8a6",
			"organization_id": "1bb652ad-e88f-48e8-87d3-60b551a777a3", "ls_user_id": "6f212209-4157-4e51-bf40-187513192ee6",
		},
	}
	maps.Copy(payload, overrides)
	body, err := json.Marshal(payload)
	require.NoError(t, err)
	return body
}

func callbackTestClaims(body []byte, overrides map[string]any) map[string]any {
	now := time.Now().Unix()
	digest := sha256.Sum256(body)
	claims := map[string]any{
		"iss": verifyTestIssuer, "sub": "langsmith-sandbox-callback", "aud": []string{verifyTestCallbackURL},
		"iat": now, "nbf": now, "exp": now + 300, "jti": "b904e2e7-347e-404d-9019-a036c2dfc0b0",
		"body_sha256": hex.EncodeToString(digest[:]),
	}
	for k, v := range overrides {
		if v == nil {
			delete(claims, k)
		} else {
			claims[k] = v
		}
	}
	return claims
}

// jwksTestServer serves the sandbox callback JWKS at its path and the platform
// JWKS at every other path.
type jwksTestServer struct {
	*httptest.Server
	mu   sync.Mutex
	body any
	// sandbox is the sandbox callback JWKS; nil answers 404, as a LangSmith
	// version that does not serve it does.
	sandbox any
	// sandboxStatus, if set, is the status the sandbox callback JWKS answers.
	sandboxStatus   int
	delay           time.Duration
	requests        atomic.Int32
	sandboxRequests atomic.Int32
}

func newJWKSTestServer(t *testing.T, keys ...verifyTestKey) *jwksTestServer {
	t.Helper()
	s := &jwksTestServer{}
	s.serveKeys(keys...)
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		body, status, delay := s.body, http.StatusOK, s.delay
		if r.URL.Path == sandboxCallbackJWKSPath {
			s.sandboxRequests.Add(1)
			body = s.sandbox
			switch {
			case s.sandboxStatus != 0:
				status = s.sandboxStatus
			case s.sandbox == nil:
				status = http.StatusNotFound
			}
		} else {
			s.requests.Add(1)
		}
		s.mu.Unlock()
		time.Sleep(delay)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func jwksTestBody(keys ...verifyTestKey) map[string]any {
	jwks := make([]map[string]any, len(keys))
	for i, k := range keys {
		jwks[i] = k.jwk()
	}
	return map[string]any{"keys": jwks}
}

func (s *jwksTestServer) serveKeys(keys ...verifyTestKey) {
	s.serve(jwksTestBody(keys...))
}

func (s *jwksTestServer) serve(body any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.body = body
}

func (s *jwksTestServer) serveSandboxKeys(keys ...verifyTestKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sandbox = jwksTestBody(keys...)
}

func (s *jwksTestServer) verifier(t *testing.T) *SandboxTokenVerifier {
	t.Helper()
	v, err := NewSandboxTokenVerifier(SandboxTokenVerifierOptions{JWKSURL: s.URL + "/.well-known/jwks.json"})
	require.NoError(t, err)
	return v
}

func requireVerificationError(t *testing.T, err error, contains string) {
	t.Helper()
	var verr *SandboxTokenVerificationError
	require.ErrorAs(t, err, &verr)
	assert.Contains(t, err.Error(), contains)
}

func TestSandboxVerifyUserToken(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t, key)
	v := srv.verifier(t)

	user, err := v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{
		Audience: verifyTestServiceHost, Issuer: verifyTestIssuer,
	})
	require.NoError(t, err)
	assert.Equal(t, "user-123", user.Subject)
	assert.Equal(t, "ada@example.com", user.Email)
	assert.Equal(t, "Ada", user.Name)
	assert.WithinDuration(t, time.Now().Add(10*time.Minute), user.ExpiresAt, time.Minute)

	user, err = v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(map[string]any{"aud": verifyTestServiceHost})),
		SandboxUserTokenOptions{Audience: "https://" + verifyTestServiceHost + "/path"})
	require.NoError(t, err)
	assert.Equal(t, "user-123", user.Subject)
}

func TestSandboxVerifyUserTokenRejects(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	other := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t, key)
	v := srv.verifier(t)
	now := time.Now().Unix()
	valid := key.sign(t, userTestClaims(nil))
	parts := strings.Split(valid, ".")
	forgedClaims, err := json.Marshal(userTestClaims(map[string]any{"sub": "admin"}))
	require.NoError(t, err)

	tests := []struct {
		name    string
		token   string
		issuer  string
		wantErr string
	}{
		{"wrong audience", key.sign(t, userTestClaims(map[string]any{"aud": []string{"other--8080.svc.example.com"}})), "", "wrong audience"},
		{"expired", key.sign(t, userTestClaims(map[string]any{"exp": now - 120})), "", "expired"},
		{"future iat", key.sign(t, userTestClaims(map[string]any{"iat": now + 600})), "", "not yet valid"},
		{"missing exp", key.sign(t, userTestClaims(map[string]any{"exp": nil})), "", "no exp"},
		{"wrong issuer", valid, "https://evil.example.com", "wrong issuer"},
		{"empty subject", key.sign(t, userTestClaims(map[string]any{"sub": ""})), "", "not a user token"},
		{"callback subject", key.sign(t, userTestClaims(map[string]any{"sub": "langsmith-sandbox-callback"})), "", "not a user token"},
		{"other key", other.sign(t, userTestClaims(nil)), "", "invalid signature"},
		{"tampered payload", parts[0] + "." + base64.RawURLEncoding.EncodeToString(forgedClaims) + "." + parts[2], "", "invalid signature"},
		{"hs256", signVerifyTestToken(t, key.priv, map[string]any{"alg": "HS256", "kid": verifyTestKID}, userTestClaims(nil)), "", "algorithm"},
		{"no kid", signVerifyTestToken(t, key.priv, map[string]any{"alg": "EdDSA"}, userTestClaims(nil)), "", "no kid"},
		{"malformed", "not-a-jwt", "", "malformed"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := v.VerifyUserToken(t.Context(), tt.token, SandboxUserTokenOptions{Audience: verifyTestServiceHost, Issuer: tt.issuer})
			requireVerificationError(t, err, tt.wantErr)
		})
	}
}

func TestSandboxVerifyUserTokenRequiresAudience(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)
	_, err := v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{})
	require.ErrorContains(t, err, "Audience is required")
}

func TestSandboxVerifyCallback(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)
	body := callbackTestBody(t, nil)
	sig := key.sign(t, callbackTestClaims(body, nil))

	cb, err := v.VerifyCallback(t.Context(), body, sig, SandboxCallbackOptions{
		Audience: ExactAudience(verifyTestCallbackURL), Issuer: verifyTestIssuer,
	})
	require.NoError(t, err)
	assert.Equal(t, "api.github.com", cb.Host)
	assert.Equal(t, 443, cb.Port)
	assert.Equal(t, "b2b86f7c-53cf-44a4-a972-76a7d1a4b8a6", cb.Identity.SandboxID)
	assert.Nil(t, cb.Request)

	cb, err = v.VerifyCallback(t.Context(), body, sig, SandboxCallbackOptions{
		Audience: func(aud string) bool { return strings.HasPrefix(aud, "https://integrator.example.com/") },
	})
	require.NoError(t, err)
	assert.Equal(t, 443, cb.Port)

	otherAud := key.sign(t, callbackTestClaims(body, map[string]any{"aud": []string{"https://other.example.com/cb"}}))
	_, err = v.VerifyCallback(t.Context(), body, otherAud, SandboxCallbackOptions{Audience: ExactAudience(verifyTestCallbackURL)})
	requireVerificationError(t, err, "wrong audience")
}

// A callback signed for one endpoint must not verify at another, so the
// audience cannot be left out.
func TestSandboxVerifyCallbackRequiresAudience(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)
	body := callbackTestBody(t, nil)
	_, err := v.VerifyCallback(t.Context(), body, key.sign(t, callbackTestClaims(body, nil)), SandboxCallbackOptions{})
	require.ErrorContains(t, err, "Audience is required")
}

func TestSandboxVerifyCallbackFullRequest(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)
	body := callbackTestBody(t, map[string]any{"request": map[string]any{
		"method": "POST", "url": "https://api.github.com/repos?x=1", "scheme": "https",
		"host": "api.github.com", "path": "/repos", "query": "x=1",
		"headers":     map[string][]string{"Accept": {"application/json"}},
		"body_base64": base64.StdEncoding.EncodeToString([]byte("hello")), "body_truncated": false,
	}})

	cb, err := v.VerifyCallback(t.Context(), body, key.sign(t, callbackTestClaims(body, nil)), SandboxCallbackOptions{
		Audience: ExactAudience(verifyTestCallbackURL),
	})
	require.NoError(t, err)
	require.NotNil(t, cb.Request)
	assert.Equal(t, []byte("hello"), cb.Request.Body)
	assert.Equal(t, map[string][]string{"Accept": {"application/json"}}, cb.Request.Headers)
}

func TestSandboxVerifyCallbackRejects(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)
	body := callbackTestBody(t, nil)
	now := time.Now().Unix()

	tests := []struct {
		name     string
		body     []byte
		sig      string
		audience func(string) bool
		wantErr  string
	}{
		{"tampered body", callbackTestBody(t, map[string]any{"host": "evil.example.com"}), key.sign(t, callbackTestClaims(body, nil)), nil, "body does not match"},
		{"wrong aud", body, key.sign(t, callbackTestClaims(body, nil)), ExactAudience("https://other.example.com/cb"), "wrong audience"},
		{"predicate rejects", body, key.sign(t, callbackTestClaims(body, nil)), func(string) bool { return false }, "wrong audience"},
		{"wrong subject", body, key.sign(t, callbackTestClaims(body, map[string]any{"sub": "user-123"})), nil, "not a callback signature"},
		{"expired", body, key.sign(t, callbackTestClaims(body, map[string]any{"exp": now - 120})), nil, "expired"},
		{"future nbf", body, key.sign(t, callbackTestClaims(body, map[string]any{"nbf": now + 600})), nil, "not yet valid"},
		{"missing body hash", body, key.sign(t, callbackTestClaims(body, map[string]any{"body_sha256": nil})), nil, "no body hash"},
		// Accept any audience so the subject check, not the audience, rejects it.
		{"user token", body, key.sign(t, userTestClaims(nil)), func(string) bool { return true }, "not a callback signature"},
		{"command-exit token", body, key.sign(t, callbackTestClaims(body, map[string]any{"sub": sandboxCommandExitSubject})), nil, "not a callback signature"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			audience := tt.audience
			if audience == nil {
				audience = ExactAudience(verifyTestCallbackURL)
			}
			_, err := v.VerifyCallback(t.Context(), tt.body, tt.sig, SandboxCallbackOptions{Audience: audience})
			requireVerificationError(t, err, tt.wantErr)
		})
	}
}

func TestSandboxVerifyCommandExit(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	v := newJWKSTestServer(t, key).verifier(t)

	body, err := json.Marshal(map[string]any{
		"event":             "command.exited",
		"identity":          map[string]any{"tenant_id": "t-1", "sandbox_id": "sb-1"},
		"sandbox_name":      "my-box",
		"command_id":        "cmd-9",
		"status":            "SUCCEEDED",
		"exit_code":         0,
		"finished_at":       "2026-12-27T16:00:00Z",
		"stdout_size_bytes": 42,
		"stderr_size_bytes": 3,
		"metadata":          map[string]any{"task_id": "task-9"},
	})
	require.NoError(t, err)

	sig := key.sign(t, callbackTestClaims(body, map[string]any{"sub": sandboxCommandExitSubject}))
	ev, err := v.VerifyCommandExit(t.Context(), body, sig, SandboxCallbackOptions{
		Audience: ExactAudience(verifyTestCallbackURL),
		Issuer:   verifyTestIssuer,
	})
	require.NoError(t, err)
	assert.Equal(t, "command.exited", ev.Event)
	assert.Equal(t, "sb-1", ev.Identity.SandboxID)
	assert.Equal(t, "my-box", ev.SandboxName)
	assert.Equal(t, "cmd-9", ev.CommandID)
	assert.Equal(t, "SUCCEEDED", ev.Status)
	require.NotNil(t, ev.ExitCode)
	assert.Equal(t, 0, *ev.ExitCode)
	assert.Equal(t, int64(42), ev.StdoutSizeBytes)
	assert.Equal(t, "task-9", ev.Metadata["task_id"])

	// Proxy callback subject must be rejected by VerifyCommandExit.
	proxySig := key.sign(t, callbackTestClaims(body, nil))
	_, err = v.VerifyCommandExit(t.Context(), body, proxySig, SandboxCallbackOptions{
		Audience: ExactAudience(verifyTestCallbackURL),
	})
	requireVerificationError(t, err, "not a command-exit signature")

	// Tampered body must be rejected.
	_, err = v.VerifyCommandExit(t.Context(), []byte(`{"event":"command.exited"}`), sig, SandboxCallbackOptions{
		Audience: ExactAudience(verifyTestCallbackURL),
	})
	requireVerificationError(t, err, "body does not match")
}

func TestSandboxVerifierCachesJWKS(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t, key)
	v := srv.verifier(t)
	for range 3 {
		_, err := v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
		require.NoError(t, err)
	}
	assert.EqualValues(t, 1, srv.requests.Load())
	assert.EqualValues(t, 1, srv.sandboxRequests.Load(), "a 404 from the sandbox callback JWKS is cached too")
}

func TestSandboxVerifierRefetchesForRotatedKey(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t, key)
	v := srv.verifier(t)
	_, err := v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	require.NoError(t, err)

	rotated := newVerifyTestKey(t, "new")
	srv.serveKeys(key, rotated)
	unknown := rotated.sign(t, userTestClaims(nil))
	_, err = v.VerifyUserToken(t.Context(), unknown, SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	requireVerificationError(t, err, "unknown signing key")
	assert.EqualValues(t, 1, srv.requests.Load(), "unknown kid inside the throttle window must not refetch")

	v.platform.mu.Lock()
	v.platform.fetchedAt = v.platform.fetchedAt.Add(-time.Minute)
	v.platform.mu.Unlock()
	user, err := v.VerifyUserToken(t.Context(), unknown, SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	require.NoError(t, err)
	assert.Equal(t, "user-123", user.Subject)
	assert.EqualValues(t, 2, srv.requests.Load())
}

func TestSandboxVerifierConcurrentMissesShareOneFetch(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t, key)
	srv.mu.Lock()
	srv.delay = 200 * time.Millisecond
	srv.mu.Unlock()
	v := srv.verifier(t)
	token := key.sign(t, userTestClaims(nil))

	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Go(func() {
			_, errs[i] = v.VerifyUserToken(t.Context(), token, SandboxUserTokenOptions{Audience: verifyTestServiceHost})
		})
	}
	wg.Wait()
	require.NoError(t, errors.Join(errs...))
	assert.EqualValues(t, 1, srv.requests.Load())
	assert.EqualValues(t, 1, srv.sandboxRequests.Load())
}

func TestSandboxVerifierRejectsMalformedJWKS(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	for _, body := range []any{nil, map[string]any{"keys": map[string]any{}}, []any{}, "keys"} {
		srv := newJWKSTestServer(t)
		srv.serve(body)
		_, err := srv.verifier(t).VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
		requireVerificationError(t, err, "invalid JWKS")
	}
}

func TestSandboxVerifierSkipsUnusableJWKSEntries(t *testing.T) {
	key := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t)
	srv.serve(map[string]any{"keys": []any{nil, 1, map[string]any{"kty": "RSA", "kid": "rsa"}, key.jwk()}})
	user, err := srv.verifier(t).VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	require.NoError(t, err)
	assert.Equal(t, "user-123", user.Subject)
}

// Callbacks verify against the sandbox callback JWKS, and a user token signed
// with one of its keys is refused even while the platform JWKS lists that key
// too.
func TestSandboxVerifierCallbackJWKS(t *testing.T) {
	login := newVerifyTestKey(t, "login")
	callback := newVerifyTestKey(t, "callback")
	body := callbackTestBody(t, nil)
	callbackOpts := SandboxCallbackOptions{Audience: ExactAudience(verifyTestCallbackURL)}
	userOpts := SandboxUserTokenOptions{Audience: verifyTestServiceHost}

	t.Run("callback verifies against the sandbox JWKS", func(t *testing.T) {
		srv := newJWKSTestServer(t, login)
		srv.serveSandboxKeys(callback)
		cb, err := srv.verifier(t).VerifyCallback(t.Context(), body, callback.sign(t, callbackTestClaims(body, nil)), callbackOpts)
		require.NoError(t, err)
		assert.Equal(t, "api.github.com", cb.Host)
		assert.EqualValues(t, 1, srv.sandboxRequests.Load())
		assert.EqualValues(t, 0, srv.requests.Load())
	})

	t.Run("callback signed with a platform-only key is refused", func(t *testing.T) {
		srv := newJWKSTestServer(t, login, callback)
		srv.serveSandboxKeys(callback)
		_, err := srv.verifier(t).VerifyCallback(t.Context(), body, login.sign(t, callbackTestClaims(body, nil)), callbackOpts)
		requireVerificationError(t, err, "unknown signing key login")
	})

	t.Run("user token signed with a callback key is refused", func(t *testing.T) {
		srv := newJWKSTestServer(t, login, callback)
		srv.serveSandboxKeys(callback)
		v := srv.verifier(t)
		_, err := v.VerifyUserToken(t.Context(), callback.sign(t, userTestClaims(nil)), userOpts)
		requireVerificationError(t, err, "token is signed with a sandbox callback key")
		user, err := v.VerifyUserToken(t.Context(), login.sign(t, userTestClaims(nil)), userOpts)
		require.NoError(t, err)
		assert.Equal(t, "user-123", user.Subject)
	})

	// Older LangSmith versions answer 401: the path falls into their
	// authenticated sandbox routes.
	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		t.Run(fmt.Sprintf("sandbox JWKS %d falls back to the platform JWKS", status), func(t *testing.T) {
			srv := newJWKSTestServer(t, login, callback)
			srv.mu.Lock()
			srv.sandboxStatus = status
			srv.mu.Unlock()
			v := srv.verifier(t)
			_, err := v.VerifyCallback(t.Context(), body, callback.sign(t, callbackTestClaims(body, nil)), callbackOpts)
			require.NoError(t, err)
			// The platform JWKS does not tell callback keys apart, so no user
			// token is refused for its key.
			for _, key := range []verifyTestKey{login, callback} {
				user, err := v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), userOpts)
				require.NoError(t, err)
				assert.Equal(t, "user-123", user.Subject)
			}
			assert.EqualValues(t, 1, srv.sandboxRequests.Load())
			assert.EqualValues(t, 1, srv.requests.Load())
		})
	}

	t.Run("sandbox JWKS failure fails closed", func(t *testing.T) {
		srv := newJWKSTestServer(t, login, callback)
		srv.mu.Lock()
		srv.sandboxStatus = http.StatusInternalServerError
		srv.mu.Unlock()
		v := srv.verifier(t)
		_, err := v.VerifyUserToken(t.Context(), login.sign(t, userTestClaims(nil)), userOpts)
		requireVerificationError(t, err, "HTTP 500")
		_, err = v.VerifyCallback(t.Context(), body, callback.sign(t, callbackTestClaims(body, nil)), callbackOpts)
		requireVerificationError(t, err, "HTTP 500")
		assert.EqualValues(t, 0, srv.requests.Load())
	})
}

// TestNewSandboxTokenVerifierCallbackJWKSURL checks which URLs a callback
// verification fetches: the sandbox callback JWKS, then the platform JWKS when
// that answers 404.
func TestNewSandboxTokenVerifierCallbackJWKSURL(t *testing.T) {
	const (
		callbackJWKS = "https://ls.example.com/api/v2/sandboxes/jwks.json"
		platformJWKS = "https://ls.example.com/.well-known/jwks.json"
	)
	fetchedURLs := func(t *testing.T, opts SandboxTokenVerifierOptions) []string {
		t.Helper()
		var urls []string
		opts.HTTPClient = &http.Client{Transport: tracingTransportFunc(func(r *http.Request) (*http.Response, error) {
			urls = append(urls, r.URL.String())
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Request: r}, nil
		})}
		v, err := NewSandboxTokenVerifier(opts)
		require.NoError(t, err)
		key := newVerifyTestKey(t, verifyTestKID)
		body := callbackTestBody(t, nil)
		_, err = v.VerifyCallback(t.Context(), body, key.sign(t, callbackTestClaims(body, nil)), SandboxCallbackOptions{
			Audience: ExactAudience(verifyTestCallbackURL),
		})
		requireVerificationError(t, err, "HTTP 404")
		return urls
	}

	for name, tc := range map[string]struct {
		opts SandboxTokenVerifierOptions
		want []string
	}{
		"APIURL with /api/v1": {
			SandboxTokenVerifierOptions{APIURL: "https://ls.example.com/api/v1"},
			[]string{callbackJWKS, platformJWKS},
		},
		"APIURL with /api and a path prefix": {
			SandboxTokenVerifierOptions{APIURL: "https://ls.example.com/langsmith/api/"},
			[]string{"https://ls.example.com/langsmith/api/v2/sandboxes/jwks.json", platformJWKS},
		},
		"JWKSURL at the well-known path": {
			SandboxTokenVerifierOptions{JWKSURL: platformJWKS},
			[]string{callbackJWKS, platformJWKS},
		},
		"JWKSURL at another path": {
			SandboxTokenVerifierOptions{JWKSURL: "https://ls.example.com/keys.json"},
			[]string{"https://ls.example.com/keys.json"},
		},
		"JWKSURL and APIURL": {
			SandboxTokenVerifierOptions{APIURL: "https://ls.example.com/api/v1", JWKSURL: "https://keys.example.com/keys.json"},
			[]string{callbackJWKS, "https://keys.example.com/keys.json"},
		},
		"CallbackJWKSURL": {
			SandboxTokenVerifierOptions{APIURL: "https://ls.example.com/api/v1", CallbackJWKSURL: "https://keys.example.com/callback.json"},
			[]string{"https://keys.example.com/callback.json", platformJWKS},
		},
		"CallbackJWKSURL equal to JWKSURL": {
			SandboxTokenVerifierOptions{JWKSURL: platformJWKS, CallbackJWKSURL: platformJWKS},
			[]string{platformJWKS},
		},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, fetchedURLs(t, tc.opts))
		})
	}

	t.Run("LANGSMITH_ENDPOINT", func(t *testing.T) {
		t.Setenv("LANGSMITH_ENDPOINT", "https://ls.example.com/api/v1/")
		assert.Equal(t, []string{callbackJWKS, platformJWKS}, fetchedURLs(t, SandboxTokenVerifierOptions{}))
	})
}

func TestNewSandboxTokenVerifierJWKSURL(t *testing.T) {
	t.Run("derives from LANGSMITH_ENDPOINT origin", func(t *testing.T) {
		key := newVerifyTestKey(t, verifyTestKID)
		srv := newJWKSTestServer(t, key)
		t.Setenv("LANGSMITH_ENDPOINT", srv.URL+"/api/v1")
		v, err := NewSandboxTokenVerifier(SandboxTokenVerifierOptions{})
		require.NoError(t, err)
		_, err = v.VerifyUserToken(t.Context(), key.sign(t, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
		require.NoError(t, err)
	})

	for _, url := range []string{
		"http://localhost:1984/.well-known/jwks.json",
		"http://127.0.0.1:1984/.well-known/jwks.json",
		"http://[::1]:1984/.well-known/jwks.json",
	} {
		t.Run("allows "+url, func(t *testing.T) {
			_, err := NewSandboxTokenVerifier(SandboxTokenVerifierOptions{JWKSURL: url})
			require.NoError(t, err)
		})
	}

	for name, opts := range map[string]SandboxTokenVerifierOptions{
		"http jwks url":          {JWKSURL: "http://langsmith.internal/.well-known/jwks.json"},
		"http api url":           {APIURL: "http://langsmith.internal/api/v1"},
		"loopback-looking name":  {JWKSURL: "http://127.example.com/.well-known/jwks.json"},
		"ftp":                    {JWKSURL: "ftp://langsmith.internal/jwks.json"},
		"http callback jwks url": {APIURL: "https://langsmith.example.com", CallbackJWKSURL: "http://langsmith.internal/callback.json"},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			_, err := NewSandboxTokenVerifier(opts)
			require.ErrorContains(t, err, "must use https")
		})
	}

	t.Run("rejects insecure LANGSMITH_ENDPOINT", func(t *testing.T) {
		t.Setenv("LANGSMITH_ENDPOINT", "http://langsmith.internal/api/v1")
		_, err := NewSandboxTokenVerifier(SandboxTokenVerifierOptions{})
		require.ErrorContains(t, err, "must use https")
	})

	t.Run("AllowInsecureJWKS opts out", func(t *testing.T) {
		_, err := NewSandboxTokenVerifier(SandboxTokenVerifierOptions{
			JWKSURL: "http://langsmith.internal/.well-known/jwks.json", AllowInsecureJWKS: true,
		})
		require.NoError(t, err)
		_, err = NewSandboxTokenVerifier(SandboxTokenVerifierOptions{
			APIURL: "https://langsmith.example.com", CallbackJWKSURL: "http://langsmith.internal/callback.json", AllowInsecureJWKS: true,
		})
		require.NoError(t, err)
	})
}

func signVerifyTestRS256(t *testing.T, priv *rsa.PrivateKey, kid string, claims map[string]any) string {
	t.Helper()
	h, err := json.Marshal(map[string]any{"alg": "RS256", "kid": kid, "typ": "JWT"})
	require.NoError(t, err)
	c, err := json.Marshal(claims)
	require.NoError(t, err)
	input := base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c)
	digest := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest[:])
	require.NoError(t, err)
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestSandboxVerifyRS256(t *testing.T) {
	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	const rsaKID = "rsa-kid"
	rsaJWK := map[string]any{
		"kty": "RSA", "kid": rsaKID,
		"n": base64.RawURLEncoding.EncodeToString(rsaPriv.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaPriv.E)).Bytes()),
	}
	edKey := newVerifyTestKey(t, verifyTestKID)
	srv := newJWKSTestServer(t)
	srv.serve(map[string]any{"keys": []map[string]any{edKey.jwk(), rsaJWK}})
	v := srv.verifier(t)
	verifyUser := func(token string) (*SandboxUser, error) {
		return v.VerifyUserToken(t.Context(), token, SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	}

	t.Run("RS256 under an RSA kid verifies", func(t *testing.T) {
		user, err := verifyUser(signVerifyTestRS256(t, rsaPriv, rsaKID, userTestClaims(nil)))
		require.NoError(t, err)
		assert.Equal(t, "user-123", user.Subject)
	})

	t.Run("algorithm must match the key", func(t *testing.T) {
		// An EdDSA header under the RSA kid and an RS256 header under the Ed25519 kid.
		_, edPriv, err := ed25519.GenerateKey(rand.Reader)
		require.NoError(t, err)
		edUnderRSA := signVerifyTestToken(t, edPriv, map[string]any{"alg": "EdDSA", "kid": rsaKID}, userTestClaims(nil))
		_, err = verifyUser(edUnderRSA)
		requireVerificationError(t, err, "algorithm")
		_, err = verifyUser(signVerifyTestRS256(t, rsaPriv, verifyTestKID, userTestClaims(nil)))
		requireVerificationError(t, err, "algorithm")
	})

	t.Run("callbacks stay EdDSA-only", func(t *testing.T) {
		body := callbackTestBody(t, nil)
		sig := signVerifyTestRS256(t, rsaPriv, rsaKID, callbackTestClaims(body, nil))
		_, err := v.VerifyCallback(t.Context(), body, sig, SandboxCallbackOptions{Audience: ExactAudience(verifyTestCallbackURL)})
		requireVerificationError(t, err, "algorithm")
	})
}

// signVerifyTestAlg signs a token with header alg using priv, an *rsa.PrivateKey,
// *ecdsa.PrivateKey or ed25519.PrivateKey.
func signVerifyTestAlg(t *testing.T, priv crypto.Signer, alg, kid string, claims map[string]any) string {
	t.Helper()
	h, err := json.Marshal(map[string]any{"alg": alg, "kid": kid, "typ": "JWT"})
	require.NoError(t, err)
	c, err := json.Marshal(claims)
	require.NoError(t, err)
	input := []byte(base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c))
	var sig []byte
	switch key := priv.(type) {
	case ed25519.PrivateKey:
		sig = ed25519.Sign(key, input)
	case *rsa.PrivateKey:
		hash := sandboxAlgs[alg]
		digest := hash.New()
		digest.Write(input)
		if strings.HasPrefix(alg, "PS") {
			sig, err = rsa.SignPSS(rand.Reader, key, hash, digest.Sum(nil), &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash})
		} else {
			sig, err = rsa.SignPKCS1v15(rand.Reader, key, hash, digest.Sum(nil))
		}
		require.NoError(t, err)
	case *ecdsa.PrivateKey:
		var digest []byte
		switch key.Curve.Params().BitSize {
		case 256:
			d := sha256.Sum256(input)
			digest = d[:]
		case 384:
			d := sha512.Sum384(input)
			digest = d[:]
		default:
			d := sha512.Sum512(input)
			digest = d[:]
		}
		r, s, err := ecdsa.Sign(rand.Reader, key, digest)
		require.NoError(t, err)
		size := (key.Curve.Params().BitSize + 7) / 8
		sig = append(r.FillBytes(make([]byte, size)), s.FillBytes(make([]byte, size))...)
	}
	return string(input) + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestSandboxVerifyAsymmetricAlgorithms(t *testing.T) {
	rsaPriv, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	rsaJWK := func(kid, alg string) map[string]any {
		jwk := map[string]any{
			"kty": "RSA", "kid": kid,
			"n": base64.RawURLEncoding.EncodeToString(rsaPriv.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(rsaPriv.E)).Bytes()),
		}
		if alg != "" {
			jwk["alg"] = alg
		}
		return jwk
	}
	ecPriv := func(curve elliptic.Curve) *ecdsa.PrivateKey {
		priv, err := ecdsa.GenerateKey(curve, rand.Reader)
		require.NoError(t, err)
		return priv
	}
	ecJWK := func(kid, crv string, priv *ecdsa.PrivateKey) map[string]any {
		size := (priv.Curve.Params().BitSize + 7) / 8
		return map[string]any{
			"kty": "EC", "crv": crv, "kid": kid,
			"x": base64.RawURLEncoding.EncodeToString(priv.X.FillBytes(make([]byte, size))),
			"y": base64.RawURLEncoding.EncodeToString(priv.Y.FillBytes(make([]byte, size))),
		}
	}
	p256, p384 := ecPriv(elliptic.P256()), ecPriv(elliptic.P384())
	edKey := newVerifyTestKey(t, "ed-kid")

	// A key published with an alg member, and without one (RS256, ES256 by default).
	srv := newJWKSTestServer(t)
	srv.serve(map[string]any{"keys": []map[string]any{
		rsaJWK("rs256", ""), rsaJWK("rs512", "RS512"), rsaJWK("ps256", "PS256"),
		ecJWK("es256", "P-256", p256), ecJWK("es384", "P-384", p384), edKey.jwk(),
	}})
	v := srv.verifier(t)
	verifyUser := func(token string) (*SandboxUser, error) {
		return v.VerifyUserToken(t.Context(), token, SandboxUserTokenOptions{Audience: verifyTestServiceHost})
	}

	for _, tc := range []struct {
		alg, kid string
		priv     crypto.Signer
	}{
		{"RS256", "rs256", rsaPriv},
		{"RS512", "rs512", rsaPriv},
		{"PS256", "ps256", rsaPriv},
		{"ES256", "es256", p256},
		{"ES384", "es384", p384},
		{"EdDSA", "ed-kid", edKey.priv},
	} {
		t.Run(tc.alg+" verifies", func(t *testing.T) {
			user, err := verifyUser(signVerifyTestAlg(t, tc.priv, tc.alg, tc.kid, userTestClaims(nil)))
			require.NoError(t, err)
			assert.Equal(t, "user-123", user.Subject)
		})
	}

	t.Run("rejects", func(t *testing.T) {
		claims := userTestClaims(nil)
		es256 := strings.Split(signVerifyTestAlg(t, p256, "ES256", "es256", claims), ".")
		shortSig := strings.Join(es256[:2], ".") + "." + base64.RawURLEncoding.EncodeToString(make([]byte, 63))
		for name, tc := range map[string]struct {
			token, want string
		}{
			"ES256 header under an RSA kid":       {signVerifyTestAlg(t, p256, "ES256", "rs256", claims), "algorithm"},
			"RS256 header under an RS512 key":     {signVerifyTestAlg(t, rsaPriv, "RS256", "rs512", claims), "algorithm"},
			"RS256 header under a PS256 key":      {signVerifyTestAlg(t, rsaPriv, "RS256", "ps256", claims), "algorithm"},
			"ES384 header under a P-256 kid":      {signVerifyTestAlg(t, p384, "ES384", "es256", claims), "algorithm"},
			"ES256 signature by another EC key":   {signVerifyTestAlg(t, ecPriv(elliptic.P256()), "ES256", "es256", claims), "invalid signature"},
			"HS256":                               {signVerifyTestAlg(t, edKey.priv, "HS256", "ed-kid", claims), "algorithm"},
			"none":                                {signVerifyTestAlg(t, edKey.priv, "none", "ed-kid", claims), "algorithm"},
			"ES256 signature of the wrong length": {shortSig, "invalid signature"},
		} {
			t.Run(name, func(t *testing.T) {
				_, err := verifyUser(tc.token)
				requireVerificationError(t, err, tc.want)
			})
		}
	})

	t.Run("callbacks stay EdDSA-only", func(t *testing.T) {
		body := callbackTestBody(t, nil)
		sig := signVerifyTestAlg(t, p256, "ES256", "es256", callbackTestClaims(body, nil))
		_, err := v.VerifyCallback(t.Context(), body, sig, SandboxCallbackOptions{Audience: ExactAudience(verifyTestCallbackURL)})
		requireVerificationError(t, err, "algorithm")
	})

	t.Run("unusable EC and alg entries are skipped", func(t *testing.T) {
		offCurve := ecJWK("off-curve", "P-256", p256)
		offCurve["y"] = base64.RawURLEncoding.EncodeToString(make([]byte, 32))
		wrongAlg := ecJWK("ec-rs256", "P-256", p256)
		wrongAlg["alg"] = "RS256"
		unsupported := rsaJWK("hs256", "HS256")
		shortCoord := ecJWK("short", "P-256", p256)
		shortCoord["x"] = base64.RawURLEncoding.EncodeToString(p256.X.Bytes()[1:])
		unknownCurve := ecJWK("secp256k1", "secp256k1", p256)
		srv.serve(map[string]any{"keys": []map[string]any{offCurve, wrongAlg, unsupported, shortCoord, unknownCurve, ecJWK("ok", "P-256", p256)}})
		v := srv.verifier(t)
		for _, kid := range []string{"off-curve", "ec-rs256", "hs256", "short", "secp256k1"} {
			_, err := v.VerifyUserToken(t.Context(), signVerifyTestAlg(t, p256, "ES256", kid, userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
			requireVerificationError(t, err, "unknown signing key")
		}
		_, err := v.VerifyUserToken(t.Context(), signVerifyTestAlg(t, p256, "ES256", "ok", userTestClaims(nil)), SandboxUserTokenOptions{Audience: verifyTestServiceHost})
		require.NoError(t, err)
	})
}
