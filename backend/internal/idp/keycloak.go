package idp

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"golang.org/x/sync/singleflight"
)

// Checks of a Keycloak ID token presented for a memba session.
const (
	// keycloakIDP is the alias of the realm's identity provider that this IdP
	// is, as Keycloak's identity_provider session note names it (claim idp).
	keycloakIDP = "adena"
	// keycloakIDTokenType is the typ claim Keycloak writes in ID tokens (its
	// access tokens say "Bearer").
	keycloakIDTokenType = "ID"
	// keycloakClockSkew is the clock difference allowed on exp, iat, nbf and
	// adena_auth_time (ADR-003: at most 30 s of verifier leeway).
	keycloakClockSkew = 30 * time.Second
	// adenaProofMaxAge bounds the age of the wallet signature behind the
	// token: adena_auth_time is the signature time. It is the pending
	// session's own lifetime.
	adenaProofMaxAge = PendingSessionLifetime
	// keycloakHTTPTimeout bounds each discovery and JWKS request.
	keycloakHTTPTimeout = 10 * time.Second
	// keycloakDiscoveryRetry is the pause after a failed discovery, so that a
	// realm that is down is not asked again on every request.
	keycloakDiscoveryRetry = 10 * time.Second
	// maxKeycloakIDToken bounds the token read, in bytes.
	maxKeycloakIDToken = 16 << 10
	// keycloakKeyRefetch is the shortest pause between two JWKS fetches: a
	// kid the cache does not hold (a rotation, or a forged token) asks the
	// realm at most once per pause, process-wide.
	keycloakKeyRefetch = 30 * time.Second
	// keycloakKeyMaxAge is how long a fetched key set is used before it is
	// fetched again, so that a key the realm removed stops verifying.
	keycloakKeyMaxAge = 10 * time.Minute
	// keycloakKeyStaleLimit bounds how long a key set is still used after
	// keycloakKeyMaxAge when every refresh fails: past it, the exchange is
	// unavailable rather than trusting keys the realm may have revoked.
	keycloakKeyStaleLimit = time.Hour
	// maxJWKSBody bounds the JWKS read, in bytes.
	maxJWKSBody = 1 << 20
	// maxDiscoveryBody bounds the discovery document read, in bytes.
	maxDiscoveryBody = 64 << 10
)

// keycloakAlgs are the only signature algorithms accepted: a realm signs ID
// tokens with RS256 by default, ES256 when configured. none, HS* and every
// other algorithm are refused before any key is looked at.
var keycloakAlgs = []jose.SignatureAlgorithm{jose.RS256, jose.ES256}

// adenaAuthTimeRE is unix seconds as the IdP writes them: decimal digits, no
// sign, no leading zero.
var adenaAuthTimeRE = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

// KeycloakIdentity is what a verified Keycloak ID token says about the login.
type KeycloakIdentity struct {
	// Issuer, Subject and SessionID are the Keycloak iss, sub and sid, kept
	// for a later logout. SessionID may be empty: Keycloak may omit sid.
	Issuer, Subject, SessionID string
	// BrokerTxID and GnoAddress are the session notes the realm copied from
	// this IdP's ID token: the sign-in attempt and its wallet.
	BrokerTxID, GnoAddress string
	// AdenaAuthTime is when the wallet signed.
	AdenaAuthTime time.Time
}

// keycloakVerifier checks ID tokens of the memba-web client of one Keycloak
// realm. Discovery is lazy: it runs on the first token, not at startup, so a
// realm that is down never stops memba from starting (the exchange then
// answers unavailable and retries discovery after keycloakDiscoveryRetry).
// The realm's JWKS is cached by realmKeys, which fetches it again when a
// token names a kid it does not hold (key rotation) or the set is older than
// keycloakKeyMaxAge, at most once per keycloakKeyRefetch.
type keycloakVerifier struct {
	issuer, clientID string
	client           *http.Client
	now              func() time.Time
	retryAfter       time.Duration
	config           *oidc.Config
	discovery        singleflight.Group

	mu       sync.Mutex
	keys     *realmKeys
	failedAt time.Time
}

func newKeycloakVerifier(issuer, clientID string, client *http.Client, now func() time.Time) *keycloakVerifier {
	if client == nil {
		client = &http.Client{Timeout: keycloakHTTPTimeout}
	}
	// Discovery and JWKS answers are taken from the realm's URLs only: a
	// redirect is an error, never followed to another host.
	noRedirect := *client
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	client = &noRedirect
	algs := make([]string, len(keycloakAlgs))
	for i, a := range keycloakAlgs {
		algs[i] = string(a)
	}
	return &keycloakVerifier{
		issuer: issuer, clientID: clientID, client: client, now: now, retryAfter: keycloakDiscoveryRetry,
		config: &oidc.Config{
			ClientID:             clientID,
			SupportedSigningAlgs: algs,
			// exp is checked below, with the same skew as iat.
			SkipExpiryCheck: true,
			Now:             now,
		},
	}
}

// realmKeySet returns the realm's key cache, running discovery first if no
// earlier call has completed it. Concurrent callers share one discovery and
// each waits for it no longer than its own ctx.
func (k *keycloakVerifier) realmKeySet(ctx context.Context) (*realmKeys, error) {
	k.mu.Lock()
	keys := k.keys
	k.mu.Unlock()
	if keys != nil {
		return keys, nil
	}
	ch := k.discovery.DoChan("discovery", func() (any, error) { return k.discover() })
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: discovery: %w", auth.ErrWalletSessionUnavailable, ctx.Err())
	case res := <-ch:
		if res.Err != nil {
			return nil, res.Err
		}
		return res.Val.(*realmKeys), nil
	}
}

// discover runs discovery, unless it completed already or failed less than
// retryAfter ago. The discovery document must name exactly the configured
// issuer, and its jwks_uri must be on the issuer's origin (scheme, host and
// port), so https whenever the issuer is (production requires it).
func (k *keycloakVerifier) discover() (*realmKeys, error) {
	k.mu.Lock()
	keys, failedAt := k.keys, k.failedAt
	k.mu.Unlock()
	if keys != nil {
		return keys, nil
	}
	if !failedAt.IsZero() && time.Since(failedAt) < k.retryAfter {
		return nil, fmt.Errorf("%w: discovery failed recently", auth.ErrWalletSessionUnavailable)
	}
	jwksURI, err := k.fetchDiscovery()
	k.mu.Lock()
	defer k.mu.Unlock()
	if err != nil {
		k.failedAt = time.Now()
		slog.Warn("wallet session: keycloak discovery failed", "issuer", k.issuer, "error", err)
		return nil, fmt.Errorf("%w: discovery: %w", auth.ErrWalletSessionUnavailable, err)
	}
	k.keys = &realmKeys{url: jwksURI, client: k.client, now: k.now, pause: keycloakKeyRefetch, maxAge: keycloakKeyMaxAge, staleLimit: keycloakKeyStaleLimit}
	return k.keys, nil
}

// fetchDiscovery reads the realm's discovery document, at most
// maxDiscoveryBody bytes, and returns its jwks_uri once checked.
func (k *keycloakVerifier) fetchDiscovery() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keycloakHTTPTimeout)
	defer cancel()
	body, err := getBounded(ctx, k.client, k.issuer+"/.well-known/openid-configuration", maxDiscoveryBody)
	if err != nil {
		return "", err
	}
	var meta struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
	if err := json.Unmarshal(body, &meta); err != nil {
		return "", fmt.Errorf("discovery: %w", err)
	}
	if meta.Issuer != k.issuer {
		return "", fmt.Errorf("discovery issuer %q is not %q", meta.Issuer, k.issuer)
	}
	if err := sameOrigin(k.issuer, meta.JWKSURI); err != nil {
		return "", err
	}
	return meta.JWKSURI, nil
}

// sameOrigin checks that jwksURI is an absolute URL on issuer's origin and
// under the issuer's path (the realm's own keys, not another realm's on the
// same Keycloak), with no user info, query, fragment, dot segment or percent
// escape (an escaped dot segment would pass the prefix check).
func sameOrigin(issuer, jwksURI string) error {
	iss, err := url.Parse(issuer)
	if err != nil {
		return err
	}
	u, err := url.Parse(jwksURI)
	if err != nil || jwksURI == "" {
		return fmt.Errorf("jwks_uri %q is not a URL", jwksURI)
	}
	if u.Scheme != iss.Scheme || normalizeHost(u.Host, issuer) != normalizeHost(iss.Host, issuer) ||
		u.User != nil || u.Opaque != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" ||
		strings.Contains(u.EscapedPath(), "%") || !strings.HasPrefix(u.EscapedPath(), iss.EscapedPath()+"/") ||
		slices.Contains(strings.Split(u.EscapedPath(), "/"), "..") || slices.Contains(strings.Split(u.EscapedPath(), "/"), ".") {
		return fmt.Errorf("jwks_uri %q is not under the issuer %s", jwksURI, issuer)
	}
	return nil
}

// getBounded GETs url with client and returns its body, which must be a 200
// of at most limit bytes.
func getBounded(ctx context.Context, client *http.Client, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: status %d", url, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, fmt.Errorf("%s: body over %d bytes", url, limit)
	}
	return body, nil
}

// realmKeys caches the realm's signing keys by kid. A kid it does not hold,
// or a set older than maxAge, makes it fetch the JWKS again, unless a fetch
// started less than pause ago: the realm is then not asked. Concurrent
// fetches are one. When the fetch fails, a set less than maxAge+staleLimit
// old is still used; an older one is not.
type realmKeys struct {
	url        string
	client     *http.Client
	now        func() time.Time
	pause      time.Duration
	maxAge     time.Duration
	staleLimit time.Duration
	group      singleflight.Group

	mu        sync.Mutex
	keys      map[string]jose.JSONWebKey
	keysAt    time.Time // start of the fetch that gave keys, zero before
	fetchedAt time.Time // start of the last fetch, zero before the first
	fetchErr  error     // why the last fetch failed, nil if it did not
}

// key returns the realm key named kid, for a token whose unverified iat is
// issuedAt (used only to choose the error, never to accept). Errors:
// auth.ErrWalletSessionRefused when the realm does not publish kid,
// auth.ErrWalletSessionUnavailable when its JWKS could not be fetched, or
// when kid may be a key published after the last fetch, which the pause
// keeps from being fetched yet (a retry can succeed).
func (r *realmKeys) key(ctx context.Context, kid string, issuedAt time.Time) (jose.JSONWebKey, error) {
	r.mu.Lock()
	key, ok := r.keys[kid]
	age := r.now().Sub(r.keysAt)
	fresh := !r.keysAt.IsZero() && age < r.maxAge
	r.mu.Unlock()
	if ok && fresh {
		return key, nil
	}
	ch := r.group.DoChan("jwks", func() (any, error) { return nil, r.refetch() })
	select {
	case <-ctx.Done():
		return jose.JSONWebKey{}, fmt.Errorf("%w: jwks: %w", auth.ErrWalletSessionUnavailable, ctx.Err())
	case res := <-ch:
		if res.Err != nil {
			if ok && age < r.maxAge+r.staleLimit && !errors.Is(res.Err, errEmptyJWKS) {
				// A stale key is still used when the refresh fails: a realm
				// whose JWKS is unreachable for a while must not stop every
				// login. The price: a key the realm removed meanwhile stays
				// accepted until a refresh succeeds, for staleLimit at most.
				return key, nil
			}
			return jose.JSONWebKey{}, fmt.Errorf("%w: jwks: %w", auth.ErrWalletSessionUnavailable, res.Err)
		}
	}
	now := r.now()
	r.mu.Lock()
	key, ok = r.keys[kid]
	keysAt := r.keysAt
	r.mu.Unlock()
	if ok {
		return key, nil
	}
	if issuedAt.After(keysAt) && !issuedAt.After(now.Add(keycloakClockSkew)) {
		return jose.JSONWebKey{}, fmt.Errorf("%w: kid %q unknown, token issued after the last jwks fetch", auth.ErrWalletSessionUnavailable, kid)
	}
	return jose.JSONWebKey{}, refused("kid %q is not in the realm's JWKS", kid)
}

// refetch fetches the JWKS unless a fetch started less than pause ago; it
// then reports that fetch's failure, if any.
func (r *realmKeys) refetch() error {
	r.mu.Lock()
	if !r.fetchedAt.IsZero() && r.now().Sub(r.fetchedAt) < r.pause {
		err := r.fetchErr
		r.mu.Unlock()
		return err
	}
	started := r.now()
	r.fetchedAt = started
	r.mu.Unlock()

	keys, err := r.fetch()
	r.mu.Lock()
	defer r.mu.Unlock()
	r.fetchErr = err
	if errors.Is(err, errEmptyJWKS) {
		r.keys, r.keysAt = keys, started
	}
	if err != nil {
		slog.Warn("wallet session: keycloak jwks fetch failed", "url", r.url, "error", err)
		return err
	}
	r.keys, r.keysAt = keys, started
	return nil
}

// fetch reads the JWKS: the public RSA and EC signing keys with a kid and
// an accepted alg (or none). Keys of other types or uses are skipped, as
// go-oidc skips them.
func (r *realmKeys) fetch() (map[string]jose.JSONWebKey, error) {
	ctx, cancel := context.WithTimeout(context.Background(), keycloakHTTPTimeout)
	defer cancel()
	body, err := getBounded(ctx, r.client, r.url, maxJWKSBody)
	if err != nil {
		return nil, err
	}
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil {
		return nil, fmt.Errorf("jwks: %w", err)
	}
	keys := make(map[string]jose.JSONWebKey, len(set.Keys))
	for _, raw := range set.Keys {
		var k jose.JSONWebKey
		if json.Unmarshal(raw, &k) != nil || k.KeyID == "" || !k.IsPublic() || (k.Use != "" && k.Use != "sig") ||
			(k.Algorithm != "" && !slices.Contains(keycloakAlgs, jose.SignatureAlgorithm(k.Algorithm))) {
			continue
		}
		switch k.Key.(type) {
		case *rsa.PublicKey, *ecdsa.PublicKey:
		default:
			continue
		}
		if _, dup := keys[k.KeyID]; !dup {
			keys[k.KeyID] = k
		}
	}
	if len(keys) == 0 {
		// The realm answered and publishes no key memba can use (all keys
		// removed, say after a compromise): the cached keys are dropped, and
		// the exchange is unavailable until a fetch finds a key.
		return keys, errEmptyJWKS
	}
	return keys, nil
}

// errEmptyJWKS: the realm's JWKS holds no usable signing key. Unlike other
// fetch failures, it replaces the cached keys (fail closed).
var errEmptyJWKS = errors.New("jwks has no usable signing key")

// unverifiedIssuedAt is the iat of a token whose signature is not checked
// yet, zero if it has none. Only for choosing an error class.
func unverifiedIssuedAt(jws *jose.JSONWebSignature) time.Time {
	var c struct {
		IssuedAt *float64 `json:"iat"`
	}
	if json.Unmarshal(jws.UnsafePayloadWithoutVerification(), &c) != nil || c.IssuedAt == nil {
		return time.Time{}
	}
	return time.Unix(int64(*c.IssuedAt), 0)
}

// keycloakClaims are the claims read beyond those go-oidc checks. A claim of
// the wrong JSON type (adena_auth_time as a number, say) fails the decoding,
// and so the token.
type keycloakClaims struct {
	Type          string `json:"typ"`
	AZP           string `json:"azp"`
	SessionID     string `json:"sid"`
	NotBefore     *int64 `json:"nbf"`
	IDP           string `json:"idp"`
	AdenaAuthTime string `json:"adena_auth_time"`
	BrokerTxID    string `json:"broker_tx_id"`
	GnoAddress    string `json:"gno_address"`
}

// refused wraps why a token is refused (for the log) in ErrWalletSessionRefused.
func refused(format string, args ...any) error {
	return fmt.Errorf("%w: %s", auth.ErrWalletSessionRefused, fmt.Sprintf(format, args...))
}

// Verify checks raw as an ID token the realm issued to the memba-web client
// after a login through this IdP, signed by the wallet less than
// adenaProofMaxAge ago: signature (RS256 or ES256, by a key of the realm's
// JWKS named by kid), iss exact, aud holding the client id, azp equal to it,
// typ ID, exp and iat, idp adena, adena_auth_time, broker_tx_id and
// gno_address. It does not look at any database.
func (k *keycloakVerifier) Verify(ctx context.Context, raw string) (KeycloakIdentity, error) {
	if raw == "" || len(raw) > maxKeycloakIDToken {
		return KeycloakIdentity{}, refused("empty or oversized token")
	}
	// Compact serialization, one signature, an accepted alg and a kid, before
	// any key is fetched: a token without kid would be tried against every
	// key of the realm, and the kid is what drives a JWKS refresh.
	jws, err := jose.ParseSignedCompact(raw, keycloakAlgs)
	if err != nil {
		return KeycloakIdentity{}, refused("malformed token: %v", err)
	}
	if len(jws.Signatures) != 1 || jws.Signatures[0].Header.KeyID == "" {
		return KeycloakIdentity{}, refused("token has no kid")
	}
	header := jws.Signatures[0].Header
	keys, err := k.realmKeySet(ctx)
	if err != nil {
		return KeycloakIdentity{}, err
	}
	// The key is resolved here, not by go-oidc: a JWKS that cannot be
	// fetched is unavailable, a kid the realm does not publish is refused.
	key, err := keys.key(ctx, header.KeyID, unverifiedIssuedAt(jws))
	if err != nil {
		return KeycloakIdentity{}, err
	}
	if key.Algorithm != "" && key.Algorithm != header.Algorithm {
		return KeycloakIdentity{}, refused("alg %s is not the alg of key %q", header.Algorithm, header.KeyID)
	}
	verifier := oidc.NewVerifier(k.issuer, &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{key.Key}}, k.config)
	tok, err := verifier.Verify(ctx, raw)
	if err != nil {
		return KeycloakIdentity{}, refused("%v", err)
	}
	var c keycloakClaims
	if err := tok.Claims(&c); err != nil {
		return KeycloakIdentity{}, refused("claims: %v", err)
	}
	now := k.now()
	switch {
	case c.Type != keycloakIDTokenType:
		return KeycloakIdentity{}, refused("typ %q is not an ID token", c.Type)
	case c.AZP != k.clientID:
		return KeycloakIdentity{}, refused("azp %q is not the client", c.AZP)
	case tok.Subject == "":
		return KeycloakIdentity{}, refused("no sub")
	case tok.Expiry.IsZero() || !now.Before(tok.Expiry.Add(keycloakClockSkew)):
		return KeycloakIdentity{}, refused("expired")
	case tok.IssuedAt.IsZero() || tok.IssuedAt.After(now.Add(keycloakClockSkew)):
		return KeycloakIdentity{}, refused("no iat, or iat in the future")
	case c.NotBefore != nil && time.Unix(*c.NotBefore, 0).After(now.Add(keycloakClockSkew)):
		return KeycloakIdentity{}, refused("not valid yet")
	case c.IDP != keycloakIDP:
		return KeycloakIdentity{}, refused("idp %q is not %s", c.IDP, keycloakIDP)
	case !tokenRE.MatchString(c.BrokerTxID):
		return KeycloakIdentity{}, refused("missing or malformed broker_tx_id")
	case !auth.IsCanonicalGnoAddress(c.GnoAddress):
		return KeycloakIdentity{}, refused("missing or non-canonical gno_address")
	case !adenaAuthTimeRE.MatchString(c.AdenaAuthTime):
		return KeycloakIdentity{}, refused("missing or malformed adena_auth_time")
	}
	secs, err := strconv.ParseInt(c.AdenaAuthTime, 10, 64)
	if err != nil {
		return KeycloakIdentity{}, refused("adena_auth_time: %v", err)
	}
	signedAt := time.Unix(secs, 0)
	if signedAt.After(now.Add(keycloakClockSkew)) || now.Sub(signedAt) > adenaProofMaxAge {
		return KeycloakIdentity{}, refused("adena_auth_time outside the last %s", adenaProofMaxAge)
	}
	return KeycloakIdentity{
		Issuer: tok.Issuer, Subject: tok.Subject, SessionID: c.SessionID,
		BrokerTxID: c.BrokerTxID, GnoAddress: c.GnoAddress, AdenaAuthTime: signedAt,
	}, nil
}

// errKeycloakNotConfigured: wallet sessions need MEMBA_KEYCLOAK_ISSUER and
// MEMBA_KEYCLOAK_CLIENT_ID.
var errKeycloakNotConfigured = errors.New("idp: wallet sessions need " + KeycloakIssuerEnv + " and " + KeycloakClientIDEnv)
