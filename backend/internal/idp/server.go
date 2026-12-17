// Package idp is memba's Adena OIDC micro-IdP: a minimal OpenID provider that
// the Keycloak realm brokers to (IdP alias "adena"). A user proves a Gno wallet
// with one Adena sign-data signature on a page served from the issuer host;
// the IdP answers Keycloak with an ES256 ID token naming that wallet.
//
// It answers only on the issuer host, owns that host entirely, and shares
// with the direct wallet login (internal/auth, internal/service) the proof
// verification, the chain policy and the single-use nonce store.
// Design: ADR-003 (docs/adr/ADR-003-keycloak-adena-oidc-micro-idp.md).
package idp

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
)

// Lifetimes (ADR-003: every proof and code lives at most 120 s).
const (
	// RequestLifetime bounds a sign-in attempt and its signed payload.
	RequestLifetime = 120 * time.Second
	// CodeLifetime bounds an authorization code.
	CodeLifetime = 60 * time.Second
	// IDTokenLifetime is exp - iat of an ID token.
	IDTokenLifetime = 120 * time.Second
	// PendingSessionLifetime is how long, after the signature, the memba
	// session one signature may open stays claimable.
	PendingSessionLifetime = 5 * time.Minute
	// CancelGrace is how long past its expiry a sign-in attempt can still be
	// cancelled: the page's timeout cancel, and its cancel after an
	// expired_request, arrive after expires_at. The transaction cookie and
	// the attempt's row outlive the attempt by that much.
	CancelGrace = 5 * time.Minute
)

// Rate-limit buckets (internal/ratelimit.DefaultConfigs).
const (
	// PageBucket is per IP, on /authorize and /v1/authorize/*.
	PageBucket = "idp-page"
	// TokenIPBucket is per IP on /token, loose: every call comes from Keycloak.
	TokenIPBucket = "idp-token"
	// TokenClientBucket is per authenticated client on /token.
	TokenClientBucket = "idp-token-client"
)

// TxCookie is the name prefix of the cookies that bind sign-in attempts to
// the browser that started them: one cookie per attempt (txCookieName), so
// that two attempts in two tabs of one browser do not overwrite each other.
const TxCookie = "__Host-memba_idp_tx"

// txCookieName is the name of the cookie that binds attempt id.
func txCookieName(id string) string { return TxCookie + "_" + sha256Hex(id)[:16] }

// Purpose is the sign-data purpose of the login proof.
const Purpose = "samourai-oidc-login"

// Deps are what the IdP shares with the rest of the backend.
type Deps struct {
	DB *sql.DB
	// WalletPolicy is the direct login's policy for the request context: the
	// accepted chains and the adena_used_nonces store
	// (service.MultisigService.WalletLoginPolicy).
	WalletPolicy func(ctx context.Context) auth.LoginPolicy
	// ConsumeNonceTx is the same used-nonce store, written in tx: complete
	// consumes the payload nonce in the transaction that issues the code
	// (service.ConsumeLoginNonceTx).
	ConsumeNonceTx func(ctx context.Context, tx *sql.Tx) auth.ConsumeNonceFunc
	// Limiter may be nil (no limits, tests).
	Limiter    *ratelimit.Limiter
	TrustProxy bool
	// Now defaults to time.Now.
	Now func() time.Time
}

// Server is the micro-IdP.
type Server struct {
	cfg  Config
	deps Deps
	now  func() time.Time
	page pageAssets
	// netKey keys the client network hashes (clientNet).
	netKey []byte
	// loopbackOnly: a dev IdP (loopback issuer) answers loopback clients only.
	loopbackOnly bool
}

// chainIDRE is what a chain id may be to go into the signed payload.
var chainIDRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// New returns the IdP for cfg, which must be enabled. The wallet policy must
// name its accepted chains (MEMBA_ACCEPTED_CHAIN_IDS or GNO_CHAIN_ID): the
// payload's chain comes from that set, never from an accept-any default.
func New(cfg Config, deps Deps) (*Server, error) {
	if !cfg.Enabled() || cfg.SigningKey == nil || len(cfg.Clients) == 0 || len(cfg.SubjectSecret) < minSubjectSecret {
		return nil, errors.New("idp: incomplete configuration")
	}
	if deps.DB == nil || deps.WalletPolicy == nil || deps.ConsumeNonceTx == nil {
		return nil, errors.New("idp: database, wallet policy and nonce store are required")
	}
	policy := deps.WalletPolicy(context.Background())
	if !policy.HasAcceptedChains() {
		return nil, errors.New("idp: no accepted chain ids (set GNO_CHAIN_ID or MEMBA_ACCEPTED_CHAIN_IDS)")
	}
	for _, c := range policy.AcceptedChainIDs {
		if c != "" && (!chainIDRE.MatchString(c) || policy.CheckChain(c) != nil) {
			return nil, fmt.Errorf("idp: accepted chain id %q cannot be signed in to", c)
		}
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	// The subject secret keys sub; a key derived for another purpose keys
	// the client network hashes.
	m := hmac.New(sha256.New, cfg.SubjectSecret)
	_, _ = m.Write([]byte("memba-idp client network v1"))
	return &Server{cfg: cfg, deps: deps, now: now, page: newPageAssets(), netKey: m.Sum(nil), loopbackOnly: loopbackIssuer(cfg.Issuer)}, nil
}

// Handler serves the IdP on the issuer host and passes every other request
// to next. On the issuer host only IdP routes exist: the API is never
// reachable under the issuer's origin, and the IdP never under the API's.
func (s *Server) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.isIssuerHost(r.Host) {
			next.ServeHTTP(w, r)
			return
		}
		// The server listens on every interface: a remote client may send
		// Host: localhost. A dev IdP never answers it.
		if s.loopbackOnly && !loopbackRemote(r.RemoteAddr) {
			http.NotFound(w, r)
			return
		}
		securityHeaders(w.Header())
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			s.discovery(w, r)
		case "/jwks":
			s.jwks(w, r)
		case "/authorize":
			s.authorize(w, r)
		case "/static/authorize.js":
			s.script(w, r)
		case "/v1/authorize/start":
			s.start(w, r)
		case "/v1/authorize/complete":
			s.complete(w, r)
		case "/v1/authorize/cancel":
			s.cancel(w, r)
		case "/token":
			s.token(w, r)
		default:
			http.NotFound(w, r)
		}
	})
}

// isIssuerHost reports whether a request Host is the issuer's: compared
// without case, a trailing dot or the scheme's default port.
func (s *Server) isIssuerHost(host string) bool {
	return normalizeHost(host, s.cfg.Issuer) == s.cfg.issuerHost
}

// normalizeHost writes a Host header or URL host for origin (a URL whose
// scheme decides the default port) in one form: lowercase, no trailing dot,
// no default port, an IPv6 address in brackets.
func normalizeHost(host, origin string) string {
	host = strings.ToLower(host)
	h, port, err := net.SplitHostPort(host)
	if err != nil {
		return strings.TrimSuffix(host, ".")
	}
	h = strings.TrimSuffix(h, ".")
	if (port == "443" && strings.HasPrefix(origin, "https://")) || (port == "80" && strings.HasPrefix(origin, "http://")) {
		if strings.Contains(h, ":") {
			return "[" + h + "]"
		}
		return h
	}
	return net.JoinHostPort(h, port)
}

// hostName is a normalizeHost result without its port.
func hostName(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return strings.Trim(host, "[]")
}

// loopbackRemote reports whether a connection's RemoteAddr is a loopback IP.
func loopbackRemote(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// securityHeaders go on every response of the issuer host, the signing page
// and any other path (a path variant such as /authorize/ included).
func securityHeaders(h http.Header) {
	h.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Cache-Control", "no-store")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Content-Type-Options", "nosniff")
}

// allowIP takes one request from r's IP in bucket.
func (s *Server) allowIP(r *http.Request, bucket string) bool {
	if s.deps.Limiter == nil {
		return true
	}
	ip := ratelimit.ExtractIP(s.deps.TrustProxy, r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("Fly-Client-IP"))
	if s.deps.Limiter.Allow(ip, bucket) {
		return true
	}
	slog.Warn("rate limited", "ip", ip, "endpoint", bucket)
	return false
}

// clientNet is the keyed hash of r's client network: the IP the rate limiter
// sees (same proxy rules), as an IPv4 /32 or an IPv6 /64. An address that
// does not parse is hashed as is.
func (s *Server) clientNet(r *http.Request) string {
	ip := ratelimit.ExtractIP(s.deps.TrustProxy, r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("Fly-Client-IP"))
	network := "raw:" + ip
	if a, err := netip.ParseAddr(ip); err == nil {
		a = a.Unmap().WithZone("")
		bits := 128
		if a.Is4() {
			bits = 32
		} else if a.Is6() {
			bits = 64
		}
		if p, err := a.Prefix(bits); err == nil {
			network = p.String()
		}
	}
	m := hmac.New(sha256.New, s.netKey)
	_, _ = m.Write([]byte(network))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

func (s *Server) allowClient(clientID string) bool {
	if s.deps.Limiter == nil || s.deps.Limiter.AllowKey("client:"+clientID, TokenClientBucket) {
		return true
	}
	slog.Warn("rate limited", "client_id", clientID, "endpoint", TokenClientBucket)
	return false
}

func (s *Server) client(id string) (Client, bool) {
	for _, c := range s.cfg.Clients {
		if c.ClientID == id {
			return c, true
		}
	}
	return Client{}, false
}

// Prune deletes the rows of all three IdP tables whose expires_at has passed,
// sign-in attempts only once CancelGrace has passed too.
func (s *Server) Prune(ctx context.Context) error {
	now := s.now()
	for table, cutoff := range map[string]time.Time{
		"idp_auth_requests":    now.Add(-CancelGrace),
		"idp_codes":            now,
		"idp_pending_sessions": now,
	} {
		if _, err := s.deps.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE expires_at < ?`, cutoff.Unix()); err != nil {
			return fmt.Errorf("prune %s: %w", table, err)
		}
	}
	return nil
}

// pruneBatch deletes at most startPruneBatch sign-in attempts past
// CancelGrace and as many expired codes, through the expires_at indexes.
// start calls it, so that what start stores between two hourly prunes stays
// bounded; a failure is only logged.
func (s *Server) pruneBatch(ctx context.Context, now time.Time) {
	for table, cutoff := range map[string]time.Time{
		"idp_auth_requests": now.Add(-CancelGrace),
		"idp_codes":         now,
	} {
		if _, err := s.deps.DB.ExecContext(ctx, `DELETE FROM `+table+` WHERE rowid IN
			(SELECT rowid FROM `+table+` WHERE expires_at < ? ORDER BY expires_at LIMIT ?)`,
			cutoff.Unix(), startPruneBatch); err != nil {
			slog.Warn("idp: prune on start", "table", table, "error", err)
		}
	}
}

// oauthError is an error response body (RFC 6749 5.2).
type oauthError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, oauthError{Error: code})
}

// randomToken is n random bytes, base64url without padding.
func randomToken(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// tokenRE is a randomToken(32).
var tokenRE = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
