package langsmith

import (
	"cmp"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	_ "crypto/sha512" // registers SHA-384 and SHA-512 for crypto.Hash
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// SandboxUserTokenHeader carries the signed identity of a request made
	// through a LangSmith-login service URL.
	SandboxUserTokenHeader = "X-Langsmith-User-Token"
	// SandboxCallbackSignatureHeader carries the signature of a proxy callback
	// request.
	SandboxCallbackSignatureHeader = "X-LangSmith-Signature-JWT"

	sandboxCallbackSubject    = "langsmith-sandbox-callback"
	sandboxCommandExitSubject = "langsmith-sandbox-command-exit"
	sandboxJWKSPath           = "/.well-known/jwks.json"
	// Serves only the sandbox callback keys, below the sandbox API base.
	sandboxCallbackJWKSPath = "/api/v2/sandboxes/jwks.json"
	sandboxJWKSTTL          = 5 * time.Minute
	// Bounds refetches when a token names a kid the cached set lacks.
	sandboxJWKSMinRefresh = 30 * time.Second
	sandboxTokenLeeway    = 30 * time.Second
	sandboxJWKSMaxBytes   = 1 << 20
)

// SandboxTokenVerificationError reports a sandbox user token or proxy callback
// signature that failed verification.
type SandboxTokenVerificationError struct {
	Reason string
	Err    error
}

func (e *SandboxTokenVerificationError) Error() string {
	if e.Err != nil {
		return "sandbox token verification failed: " + e.Reason + ": " + e.Err.Error()
	}
	return "sandbox token verification failed: " + e.Reason
}

func (e *SandboxTokenVerificationError) Unwrap() error { return e.Err }

func verificationError(reason string, err error) error {
	return &SandboxTokenVerificationError{Reason: reason, Err: err}
}

// sandboxKey is a JWKS signing key and the JWS algorithm it is used with.
type sandboxKey struct {
	alg string
	pub crypto.PublicKey
}

// sandboxAlgs maps each supported JWS algorithm to its hash; EdDSA hashes
// internally.
var sandboxAlgs = map[string]crypto.Hash{
	"RS256": crypto.SHA256, "RS384": crypto.SHA384, "RS512": crypto.SHA512,
	"PS256": crypto.SHA256, "PS384": crypto.SHA384, "PS512": crypto.SHA512,
	"ES256": crypto.SHA256, "ES384": crypto.SHA384, "ES512": crypto.SHA512,
	"EdDSA": 0,
}

// sandboxECCurves maps each ES* algorithm to its curve.
var sandboxECCurves = map[string]elliptic.Curve{
	"ES256": elliptic.P256(), "ES384": elliptic.P384(), "ES512": elliptic.P521(),
}

// verifySandboxSignature verifies a JWS signature with the key's algorithm.
func verifySandboxSignature(key sandboxKey, signed, sig []byte) bool {
	hash := sandboxAlgs[key.alg]
	var digest []byte
	if hash != 0 {
		h := hash.New()
		h.Write(signed)
		digest = h.Sum(nil)
	}
	switch pub := key.pub.(type) {
	case ed25519.PublicKey:
		return key.alg == "EdDSA" && ed25519.Verify(pub, signed, sig)
	case *rsa.PublicKey:
		switch {
		case strings.HasPrefix(key.alg, "RS"):
			return rsa.VerifyPKCS1v15(pub, hash, digest, sig) == nil
		case strings.HasPrefix(key.alg, "PS"):
			return rsa.VerifyPSS(pub, hash, digest, sig, &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash}) == nil
		}
	case *ecdsa.PublicKey:
		// A JWS ECDSA signature is r || s, each the curve's byte size.
		size := (pub.Curve.Params().BitSize + 7) / 8
		if sandboxECCurves[key.alg] != pub.Curve || len(sig) != 2*size {
			return false
		}
		return ecdsa.Verify(pub, digest, new(big.Int).SetBytes(sig[:size]), new(big.Int).SetBytes(sig[size:]))
	}
	return false
}

// sandboxKeyAlg returns the algorithm a JWKS key is used with: its alg member
// if set, otherwise the default for its key type. It reports false if the
// algorithm is unsupported or does not fit the key type.
func sandboxKeyAlg(jwkAlg string, pub crypto.PublicKey) (string, bool) {
	if _, ok := sandboxAlgs[jwkAlg]; !ok && jwkAlg != "" {
		return "", false
	}
	switch pub := pub.(type) {
	case ed25519.PublicKey:
		return "EdDSA", jwkAlg == "" || jwkAlg == "EdDSA"
	case *rsa.PublicKey:
		if jwkAlg == "" {
			return "RS256", true
		}
		return jwkAlg, strings.HasPrefix(jwkAlg, "RS") || strings.HasPrefix(jwkAlg, "PS")
	case *ecdsa.PublicKey:
		for alg, curve := range sandboxECCurves {
			if curve == pub.Curve {
				return alg, jwkAlg == "" || jwkAlg == alg
			}
		}
	}
	return "", false
}

// SandboxUser is the LangSmith user a service URL request was made by.
type SandboxUser struct {
	Subject   string
	Email     string
	Name      string
	ExpiresAt time.Time
}

// SandboxCallbackIdentity is the sandbox whose outbound request triggered a
// proxy callback.
type SandboxCallbackIdentity struct {
	TenantID       string `json:"tenant_id"`
	SandboxID      string `json:"sandbox_id"`
	OrganizationID string `json:"organization_id,omitempty"`
	LSUserID       string `json:"ls_user_id,omitempty"`
}

// SandboxCallbackRequest is the snapshot of the outbound request sent to
// callbacks configured with full_request.
type SandboxCallbackRequest struct {
	Method        string              `json:"method"`
	URL           string              `json:"url"`
	Scheme        string              `json:"scheme"`
	Host          string              `json:"host"`
	Path          string              `json:"path"`
	Query         string              `json:"query,omitempty"`
	Headers       map[string][]string `json:"headers"`
	Body          []byte              `json:"body_base64"`
	BodyTruncated bool                `json:"body_truncated"`
}

// SandboxCallback is a verified proxy callback payload.
type SandboxCallback struct {
	Host     string                  `json:"host"`
	Port     int                     `json:"port"`
	Identity SandboxCallbackIdentity `json:"identity"`
	Request  *SandboxCallbackRequest `json:"request,omitempty"`
}

// SandboxCommandExitEvent is a verified command-exit webhook payload delivered
// when a detached sandbox command finishes or the sandbox stops before completion.
type SandboxCommandExitEvent struct {
	Event           string                  `json:"event"`
	Identity        SandboxCallbackIdentity `json:"identity"`
	SandboxName     string                  `json:"sandbox_name,omitempty"`
	CommandID       string                  `json:"command_id"`
	Status          string                  `json:"status"`
	ExitCode        *int                    `json:"exit_code,omitempty"`
	Reason          string                  `json:"reason,omitempty"`
	FinishedAt      time.Time               `json:"finished_at"`
	StdoutSizeBytes int64                   `json:"stdout_size_bytes"`
	StderrSizeBytes int64                   `json:"stderr_size_bytes"`
	Metadata        map[string]any          `json:"metadata,omitempty"`
}

// SandboxTokenVerifierOptions configures a [SandboxTokenVerifier].
type SandboxTokenVerifierOptions struct {
	// APIURL is the LangSmith API URL. Its origin serves the platform JWKS, and
	// its API base (the URL without a trailing /api/v1 or /api) serves the
	// sandbox callback JWKS at /api/v2/sandboxes/jwks.json.
	// Defaults to LANGSMITH_ENDPOINT.
	APIURL string
	// JWKSURL is the full URL of the platform JWKS, which user tokens verify
	// against; it overrides APIURL for that list. Without APIURL or
	// CallbackJWKSURL, a JWKSURL whose path is /.well-known/jwks.json also
	// locates the sandbox callback JWKS on the same origin. Any other path
	// leaves the verifier without a separate callback list: callbacks verify
	// against JWKSURL and user tokens are not checked against callback keys.
	JWKSURL string
	// CallbackJWKSURL is the full URL of the sandbox callback JWKS, which lists
	// only the keys sandbox hosts sign proxy callbacks with. It overrides the
	// URL derived from APIURL or JWKSURL.
	CallbackJWKSURL string
	// HTTPClient fetches the JWKS. Defaults to a client with a 10s timeout.
	HTTPClient *http.Client
	// AllowInsecureJWKS allows fetching either JWKS over plain HTTP from a
	// non-loopback host. Anyone who can tamper with that traffic can forge
	// tokens this verifier accepts.
	AllowInsecureJWKS bool
}

// SandboxUserTokenOptions configures [SandboxTokenVerifier.VerifyUserToken].
type SandboxUserTokenOptions struct {
	// Audience is the service URL host the request was sent to, such as the
	// request's Host header. A full service URL is also accepted. Required.
	Audience string
	// Issuer, if set, is the LangSmith app URL the token must be issued by.
	Issuer string
}

// SandboxCallbackOptions configures [SandboxTokenVerifier.VerifyCallback].
type SandboxCallbackOptions struct {
	// Audience is called with each audience in the signature, which is the
	// callback URL as configured in the proxy config, and must return true for
	// at least one. Use [ExactAudience] to match one URL exactly. Required:
	// without it, a callback signed for another endpoint would verify here too.
	Audience func(aud string) bool
	// Issuer, if set, is the LangSmith OAuth issuer the signature must be
	// issued by.
	Issuer string
}

// ExactAudience returns an audience matcher that accepts only want.
func ExactAudience(want string) func(string) bool {
	return func(aud string) bool { return aud == want }
}

// SandboxTokenVerifier verifies tokens LangSmith signs for code running in or
// behind a sandbox: the X-Langsmith-User-Token header of service URL requests
// and the X-LangSmith-Signature-JWT header of proxy callbacks. It is safe for
// concurrent use.
//
// Keys are fetched from two JWKS endpoints and cached. User tokens verify
// against the platform JWKS (<origin>/.well-known/jwks.json), which lists
// LangSmith's login keys. Callbacks verify against the sandbox callback JWKS
// (/api/v2/sandboxes/jwks.json), which lists only the keys sandbox
// hosts sign callbacks with, and a user token signed with one of those keys is
// refused. A LangSmith version that does not serve the sandbox callback JWKS
// answers it with HTTP 401 (the path falls into its authenticated sandbox
// routes), 403 or 404; callbacks then verify against the platform JWKS and user
// tokens are not checked against callback keys.
//
// Code that knows it is running in a sandbox can instead trust the unsigned
// X-Langsmith-User-Id and X-Langsmith-User-Email headers on requests that
// arrive through the service URL, which the sandbox runtime strips from inbound
// requests and sets itself. TCP tunnels and other processes in the sandbox
// calling the port over localhost bypass that stripping.
type SandboxTokenVerifier struct {
	platform *sandboxJWKS
	// callback holds the sandbox callback keys. It is platform when the
	// verifier has no separate callback list.
	callback *sandboxJWKS
}

// NewSandboxTokenVerifier returns a verifier. It fails if either JWKS URL is
// not HTTPS, unless the host is loopback or opts.AllowInsecureJWKS is set.
func NewSandboxTokenVerifier(opts SandboxTokenVerifierOptions) (*SandboxTokenVerifier, error) {
	apiURL := cmp.Or(opts.APIURL, os.Getenv("LANGSMITH_ENDPOINT"), "https://api.smith.langchain.com")
	jwksURL := opts.JWKSURL
	if jwksURL == "" {
		u, err := url.Parse(apiURL)
		if err != nil {
			return nil, fmt.Errorf("sandbox token verifier: parse API URL: %w", err)
		}
		jwksURL = u.Scheme + "://" + u.Host + sandboxJWKSPath
	}
	if err := checkSandboxJWKSURL(jwksURL, opts.AllowInsecureJWKS); err != nil {
		return nil, err
	}
	callbackURL, err := sandboxCallbackJWKSURL(opts, apiURL)
	if err != nil {
		return nil, err
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	platform := newSandboxJWKS(jwksURL, client, nil)
	v := &SandboxTokenVerifier{platform: platform, callback: platform}
	if callbackURL != "" && callbackURL != jwksURL {
		if err := checkSandboxJWKSURL(callbackURL, opts.AllowInsecureJWKS); err != nil {
			return nil, err
		}
		v.callback = newSandboxJWKS(callbackURL, client, platform)
	}
	return v, nil
}

// sandboxCallbackJWKSURL returns the URL of the sandbox callback JWKS, or ""
// when the verifier has no separate callback list. apiURL is opts.APIURL or its
// default.
func sandboxCallbackJWKSURL(opts SandboxTokenVerifierOptions, apiURL string) (string, error) {
	switch {
	case opts.CallbackJWKSURL != "":
		return opts.CallbackJWKSURL, nil
	case opts.JWKSURL == "" || opts.APIURL != "":
		// The sandbox client's /api/v2/sandboxes base: the API URL without a
		// trailing /api/v1 or /api.
		return normalizeConfigURL(apiURL) + sandboxCallbackJWKSPath, nil
	}
	u, err := url.Parse(opts.JWKSURL)
	if err != nil {
		return "", fmt.Errorf("sandbox token verifier: parse JWKS URL: %w", err)
	}
	if u.Path != sandboxJWKSPath {
		return "", nil
	}
	return u.Scheme + "://" + u.Host + sandboxCallbackJWKSPath, nil
}

func checkSandboxJWKSURL(raw string, allowInsecure bool) error {
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("sandbox token verifier: parse JWKS URL: %w", err)
	}
	if u.Scheme == "https" || allowInsecure {
		return nil
	}
	if u.Scheme == "http" && isLoopbackHost(u.Hostname()) {
		return nil
	}
	return fmt.Errorf("sandbox token verifier: JWKS URL must use https, got %q; "+
		"set AllowInsecureJWKS only if the network path to LangSmith is trusted", raw)
}

func isLoopbackHost(host string) bool {
	if host == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(host)
	return err == nil && addr.IsLoopback()
}

// VerifyUserToken verifies the X-Langsmith-User-Token header of a request made
// through a LangSmith-login service URL. The token may use any JOSE asymmetric
// algorithm (RS*, PS*, ES*, EdDSA), chosen by the platform JWKS key its kid
// names. A token whose kid the sandbox callback JWKS lists is refused, and so
// is every token while that list cannot be fetched.
func (v *SandboxTokenVerifier) VerifyUserToken(ctx context.Context, token string, opts SandboxUserTokenOptions) (*SandboxUser, error) {
	if opts.Audience == "" {
		return nil, errors.New("sandbox token verifier: SandboxUserTokenOptions.Audience is required")
	}
	host, err := sandboxServiceHost(opts.Audience)
	if err != nil {
		return nil, err
	}
	claims, err := v.verify(ctx, token, v.userKey, nil, ExactAudience(host), opts.Issuer)
	if err != nil {
		return nil, err
	}
	if claims.Subject == "" || claims.Subject == sandboxCallbackSubject || claims.Subject == sandboxCommandExitSubject {
		return nil, verificationError("token is not a user token", nil)
	}
	return &SandboxUser{
		Subject:   claims.Subject,
		Email:     claims.Email,
		Name:      claims.Name,
		ExpiresAt: time.Unix(int64(*claims.ExpiresAt), 0).UTC(),
	}, nil
}

func (v *SandboxTokenVerifier) verifySignedBody(ctx context.Context, body []byte, signature, subject, wrongSubjectMsg string, opts SandboxCallbackOptions) error {
	if opts.Audience == nil {
		return errors.New("sandbox token verifier: SandboxCallbackOptions.Audience is required")
	}
	claims, err := v.verify(ctx, signature, v.callbackKey, []string{"EdDSA"}, opts.Audience, opts.Issuer)
	if err != nil {
		return err
	}
	if claims.Subject != subject {
		return verificationError(wrongSubjectMsg, nil)
	}
	if claims.BodySHA256 == nil {
		return verificationError("signature has no body hash", nil)
	}
	digest := sha256.Sum256(body)
	if subtle.ConstantTimeCompare([]byte(*claims.BodySHA256), []byte(hex.EncodeToString(digest[:]))) != 1 {
		return verificationError("body does not match signature", nil)
	}
	return nil
}

// VerifyCallback verifies a proxy callback request and returns its parsed
// payload. body must be the raw request body, exactly as received, and
// signature the X-LangSmith-Signature-JWT header value. The signing key is
// looked up in the sandbox callback JWKS, or in the platform JWKS when
// LangSmith does not serve that list.
func (v *SandboxTokenVerifier) VerifyCallback(ctx context.Context, body []byte, signature string, opts SandboxCallbackOptions) (*SandboxCallback, error) {
	if err := v.verifySignedBody(ctx, body, signature, sandboxCallbackSubject, "signature is not a callback signature", opts); err != nil {
		return nil, err
	}
	var cb SandboxCallback
	if err := json.Unmarshal(body, &cb); err != nil {
		return nil, verificationError("malformed callback body", err)
	}
	if cb.Host == "" || cb.Identity.TenantID == "" || cb.Identity.SandboxID == "" {
		return nil, verificationError("malformed callback body", nil)
	}
	return &cb, nil
}

// VerifyCommandExit verifies a signed command-exit webhook request and returns
// its parsed payload. body must be the raw request body, exactly as received,
// and signature the X-LangSmith-Signature-JWT header value.
func (v *SandboxTokenVerifier) VerifyCommandExit(ctx context.Context, body []byte, signature string, opts SandboxCallbackOptions) (*SandboxCommandExitEvent, error) {
	if err := v.verifySignedBody(ctx, body, signature, sandboxCommandExitSubject, "signature is not a command-exit signature", opts); err != nil {
		return nil, err
	}
	var ev SandboxCommandExitEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return nil, verificationError("malformed command-exit body", err)
	}
	if ev.Event != "command.exited" || ev.CommandID == "" || ev.Status == "" || ev.Identity.TenantID == "" || ev.Identity.SandboxID == "" {
		return nil, verificationError("malformed command-exit body", nil)
	}
	return &ev, nil
}

func sandboxServiceHost(audience string) (string, error) {
	if !strings.Contains(audience, "://") {
		return audience, nil
	}
	u, err := url.Parse(audience)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("sandbox token verifier: audience has no host: %q", audience)
	}
	return u.Host, nil
}

type sandboxTokenHeader struct {
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

type sandboxTokenClaims struct {
	Issuer     string          `json:"iss"`
	Subject    string          `json:"sub"`
	Audience   sandboxAudience `json:"aud"`
	ExpiresAt  *float64        `json:"exp"`
	IssuedAt   *float64        `json:"iat"`
	NotBefore  *float64        `json:"nbf"`
	Email      string          `json:"email"`
	Name       string          `json:"name"`
	BodySHA256 *string         `json:"body_sha256"`
}

// sandboxAudience accepts the JWT aud claim as either a string or an array.
type sandboxAudience []string

func (a *sandboxAudience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = sandboxAudience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

// verify checks a token's signature and claims. lookup returns the key a kid
// names, or a zero key if there is none. algs restricts the accepted
// algorithms; nil accepts any supported one.
func (v *SandboxTokenVerifier) verify(ctx context.Context, token string, lookup func(context.Context, string) (sandboxKey, error), algs []string, audience func(string) bool, issuer string) (*sandboxTokenClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, verificationError("malformed token", nil)
	}
	var header sandboxTokenHeader
	if err := decodeSandboxTokenSegment(parts[0], &header); err != nil {
		return nil, verificationError("malformed token header", err)
	}
	var claims sandboxTokenClaims
	if err := decodeSandboxTokenSegment(parts[1], &claims); err != nil {
		return nil, verificationError("malformed token claims", err)
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, verificationError("malformed token signature", err)
	}
	if _, ok := sandboxAlgs[header.Alg]; !ok || (algs != nil && !slices.Contains(algs, header.Alg)) {
		return nil, verificationError(fmt.Sprintf("unexpected signing algorithm %q", header.Alg), nil)
	}
	if header.Kid == "" {
		return nil, verificationError("token has no kid", nil)
	}

	key, err := lookup(ctx, header.Kid)
	if err != nil {
		return nil, err
	}
	if key.pub == nil {
		return nil, verificationError("unknown signing key "+header.Kid, nil)
	}
	if key.alg != header.Alg {
		return nil, verificationError(fmt.Sprintf("unexpected signing algorithm %q for key %s", header.Alg, header.Kid), nil)
	}
	signed := []byte(parts[0] + "." + parts[1])
	if !verifySandboxSignature(key, signed, sig) {
		return nil, verificationError("invalid signature", nil)
	}

	now := float64(time.Now().Unix())
	leeway := sandboxTokenLeeway.Seconds()
	switch {
	case claims.ExpiresAt == nil:
		return nil, verificationError("token has no exp", nil)
	case now > *claims.ExpiresAt+leeway:
		return nil, verificationError("token is expired", nil)
	case claims.IssuedAt == nil:
		return nil, verificationError("token has no iat", nil)
	case *claims.IssuedAt > now+leeway:
		return nil, verificationError("token is not yet valid", nil)
	case claims.NotBefore != nil && *claims.NotBefore > now+leeway:
		return nil, verificationError("token is not yet valid", nil)
	case claims.Issuer == "":
		return nil, verificationError("token has no iss", nil)
	case issuer != "" && claims.Issuer != strings.TrimRight(issuer, "/"):
		return nil, verificationError("token has the wrong issuer", nil)
	case len(claims.Audience) == 0:
		return nil, verificationError("token has no aud", nil)
	}
	if audience != nil && !anyAudience(claims.Audience, audience) {
		return nil, verificationError("token has the wrong audience", nil)
	}
	return &claims, nil
}

func anyAudience(auds []string, match func(string) bool) bool {
	return slices.ContainsFunc(auds, match)
}

func decodeSandboxTokenSegment(segment string, into any) error {
	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// userKey returns the platform key kid names, refusing a kid the sandbox
// callback JWKS lists.
func (v *SandboxTokenVerifier) userKey(ctx context.Context, kid string) (sandboxKey, error) {
	if v.callback != v.platform {
		key, fromFallback, err := v.callback.lookup(ctx, kid)
		if err != nil {
			return sandboxKey{}, err
		}
		// Keys read from the fallback are the platform's own list, which
		// cannot tell callback keys apart.
		if key.pub != nil && !fromFallback {
			return sandboxKey{}, verificationError("token is signed with a sandbox callback key", nil)
		}
	}
	key, _, err := v.platform.lookup(ctx, kid)
	return key, err
}

// callbackKey returns the sandbox callback key kid names.
func (v *SandboxTokenVerifier) callbackKey(ctx context.Context, kid string) (sandboxKey, error) {
	key, _, err := v.callback.lookup(ctx, kid)
	return key, err
}

// sandboxJWKS caches the keys published at one JWKS URL. It is safe for
// concurrent use.
type sandboxJWKS struct {
	url    string
	client *http.Client
	// fallback, if set, serves lookups while url is not served (see
	// sandboxJWKSNotServed).
	fallback *sandboxJWKS
	// Serializes fetches so concurrent cache misses share one request.
	fetchSem chan struct{}

	mu   sync.Mutex
	keys map[string]sandboxKey
	// notFound records that url was not served at fetchedAt, so lookups go
	// to fallback.
	notFound  bool
	fetchedAt time.Time
}

func newSandboxJWKS(jwksURL string, client *http.Client, fallback *sandboxJWKS) *sandboxJWKS {
	return &sandboxJWKS{url: jwksURL, client: client, fallback: fallback, fetchSem: make(chan struct{}, 1)}
}

// cached returns the cached key for kid, whether url was last not served, and
// whether the set must be refetched first.
func (c *sandboxJWKS) cached(kid string, now time.Time) (key sandboxKey, notFound, refresh bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	age := now.Sub(c.fetchedAt)
	if (c.keys == nil && !c.notFound) || age >= sandboxJWKSTTL {
		return sandboxKey{}, false, true
	}
	if c.notFound {
		return sandboxKey{}, true, false
	}
	key, ok := c.keys[kid]
	return key, false, !ok && age >= sandboxJWKSMinRefresh
}

// lookup returns the key kid names, or a zero key if the set lacks it, and
// whether it was looked up in the fallback because url was not served.
func (c *sandboxJWKS) lookup(ctx context.Context, kid string) (key sandboxKey, fromFallback bool, err error) {
	key, notFound, refresh := c.cached(kid, time.Now())
	if refresh {
		if key, notFound, err = c.refresh(ctx, kid); err != nil {
			return sandboxKey{}, false, err
		}
	}
	if notFound {
		key, _, err = c.fallback.lookup(ctx, kid)
		return key, true, err
	}
	return key, false, nil
}

// refresh refetches the set, unless a concurrent lookup already did, and
// returns what [sandboxJWKS.cached] then reports for kid.
func (c *sandboxJWKS) refresh(ctx context.Context, kid string) (sandboxKey, bool, error) {
	select {
	case c.fetchSem <- struct{}{}:
	case <-ctx.Done():
		return sandboxKey{}, false, verificationError("waiting for JWKS", ctx.Err())
	}
	defer func() { <-c.fetchSem }()
	now := time.Now()
	key, notFound, refresh := c.cached(kid, now)
	if !refresh {
		return key, notFound, nil
	}
	keys, notFound, err := c.fetch(ctx)
	if err != nil {
		return sandboxKey{}, false, err
	}
	c.mu.Lock()
	c.keys, c.notFound, c.fetchedAt = keys, notFound, now
	c.mu.Unlock()
	return keys[kid], notFound, nil
}

// sandboxJWKSNotServed reports whether status means the server does not serve
// the requested JWKS. LangSmith versions without the sandbox callback JWKS
// answer 401 for it, because the path falls into their authenticated sandbox
// routes; 403 and 404 mean the same from proxies and other setups.
func sandboxJWKSNotServed(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusNotFound
}

// fetch reads the key set from c.url. It reports notFound, with no keys or
// error, when c.url is not served and c has a fallback.
func (c *sandboxJWKS) fetch(ctx context.Context) (keys map[string]sandboxKey, notFound bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, false, verificationError("build JWKS request", err)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, false, verificationError("fetch JWKS from "+c.url, err)
	}
	defer resp.Body.Close()
	if sandboxJWKSNotServed(resp.StatusCode) && c.fallback != nil {
		return nil, true, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, verificationError(fmt.Sprintf("fetch JWKS from %s: HTTP %d", c.url, resp.StatusCode), nil)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, sandboxJWKSMaxBytes))
	if err != nil {
		return nil, false, verificationError("read JWKS", err)
	}
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(raw, &set); err != nil || set.Keys == nil {
		return nil, false, verificationError("invalid JWKS: expected an object with a keys array", err)
	}
	keys = make(map[string]sandboxKey, len(set.Keys))
	for _, entry := range set.Keys {
		var jwk struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
			X   string `json:"x"`
			Y   string `json:"y"`
			N   string `json:"n"`
			E   string `json:"e"`
		}
		if json.Unmarshal(entry, &jwk) != nil || jwk.Kid == "" {
			continue
		}
		var pub crypto.PublicKey
		switch {
		case jwk.Kty == "OKP" && jwk.Crv == "Ed25519":
			x, err := base64.RawURLEncoding.DecodeString(jwk.X)
			if err != nil || len(x) != ed25519.PublicKeySize {
				continue
			}
			pub = ed25519.PublicKey(x)
		case jwk.Kty == "RSA":
			n, errN := base64.RawURLEncoding.DecodeString(jwk.N)
			e, errE := base64.RawURLEncoding.DecodeString(jwk.E)
			if errN != nil || errE != nil || len(n) == 0 || len(e) == 0 || len(e) > 4 {
				continue
			}
			pub = &rsa.PublicKey{
				N: new(big.Int).SetBytes(n),
				E: int(new(big.Int).SetBytes(e).Int64()),
			}
		case jwk.Kty == "EC":
			x, errX := base64.RawURLEncoding.DecodeString(jwk.X)
			y, errY := base64.RawURLEncoding.DecodeString(jwk.Y)
			curve := map[string]elliptic.Curve{"P-256": elliptic.P256(), "P-384": elliptic.P384(), "P-521": elliptic.P521()}[jwk.Crv]
			if errX != nil || errY != nil || curve == nil {
				continue
			}
			// Coordinates are fixed-length; parsing rejects points off the curve.
			size := (curve.Params().BitSize + 7) / 8
			if len(x) != size || len(y) != size {
				continue
			}
			ec, err := ecdsa.ParseUncompressedPublicKey(curve, append(append([]byte{4}, x...), y...))
			if err != nil {
				continue
			}
			pub = ec
		default:
			continue
		}
		if alg, ok := sandboxKeyAlg(jwk.Alg, pub); ok {
			keys[jwk.Kid] = sandboxKey{alg: alg, pub: pub}
		}
	}
	return keys, false, nil
}
