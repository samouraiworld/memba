package idp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/samouraiworld/memba/backend/internal/auth"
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
// The realm's JWKS is cached by go-oidc's RemoteKeySet, which fetches it
// again when a token names a kid it does not hold (key rotation).
type keycloakVerifier struct {
	issuer, clientID string
	client           *http.Client
	now              func() time.Time
	retryAfter       time.Duration

	mu       sync.Mutex
	verifier *oidc.IDTokenVerifier
	failedAt time.Time
}

func newKeycloakVerifier(issuer, clientID string, client *http.Client, now func() time.Time) *keycloakVerifier {
	if client == nil {
		client = &http.Client{Timeout: keycloakHTTPTimeout}
	}
	return &keycloakVerifier{issuer: issuer, clientID: clientID, client: client, now: now, retryAfter: keycloakDiscoveryRetry}
}

// idTokenVerifier returns the realm's verifier, running discovery first if no
// earlier call has completed it. The discovery document must name exactly
// the configured issuer (go-oidc checks it).
func (k *keycloakVerifier) idTokenVerifier() (*oidc.IDTokenVerifier, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.verifier != nil {
		return k.verifier, nil
	}
	if !k.failedAt.IsZero() && time.Since(k.failedAt) < k.retryAfter {
		return nil, fmt.Errorf("%w: discovery failed recently", auth.ErrWalletSessionUnavailable)
	}
	// The context carries the HTTP client for discovery and, without its
	// deadline, for every later JWKS fetch (go-oidc ignores its cancellation).
	base := oidc.ClientContext(context.Background(), k.client)
	ctx, cancel := context.WithTimeout(base, keycloakHTTPTimeout)
	defer cancel()
	provider, err := oidc.NewProvider(ctx, k.issuer)
	if err != nil {
		k.failedAt = time.Now()
		slog.Warn("wallet session: keycloak discovery failed", "issuer", k.issuer, "error", err)
		return nil, fmt.Errorf("%w: discovery: %w", auth.ErrWalletSessionUnavailable, err)
	}
	algs := make([]string, len(keycloakAlgs))
	for i, a := range keycloakAlgs {
		algs[i] = string(a)
	}
	k.verifier = provider.VerifierContext(base, &oidc.Config{
		ClientID:             k.clientID,
		SupportedSigningAlgs: algs,
		// exp is checked below, with the same skew as iat.
		SkipExpiryCheck: true,
		Now:             k.now,
	})
	return k.verifier, nil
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
	verifier, err := k.idTokenVerifier()
	if err != nil {
		return KeycloakIdentity{}, err
	}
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
