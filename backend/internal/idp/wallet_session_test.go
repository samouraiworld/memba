package idp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/go-jose/go-jose/v4"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
)

const (
	kcRealmPath = "/realms/samourai-app"
	kcClientID  = "memba-web"
)

// fakeKeycloak is a Keycloak realm as the wallet session exchange sees it:
// discovery, a JWKS, and ID tokens of the memba-web client signed by its keys.
type fakeKeycloak struct {
	t      *testing.T
	srv    *httptest.Server
	srvMux *http.ServeMux
	issuer string

	mu      sync.Mutex
	public  []jose.JSONWebKey
	private map[string]jose.JSONWebKey

	discoveryHits, jwksHits atomic.Int32
	down                    atomic.Bool
	// jwksDown fails the JWKS alone, discovery still answering.
	jwksDown atomic.Bool
	// discoveryGate, if set before the first request, holds discovery
	// until it is closed.
	discoveryGate chan struct{}
	// discoveryHook, if set before the first request, may change the
	// discovery document or answer the request itself (it then returns true).
	discoveryHook func(http.ResponseWriter, map[string]any) bool
}

func newFakeKeycloak(t *testing.T) *fakeKeycloak {
	t.Helper()
	f := &fakeKeycloak{t: t, private: map[string]jose.JSONWebKey{}}
	mux := http.NewServeMux()
	mux.HandleFunc(kcRealmPath+"/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		f.discoveryHits.Add(1)
		if f.discoveryGate != nil {
			<-f.discoveryGate
		}
		if f.down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		doc := map[string]any{
			"issuer":                                f.issuer,
			"authorization_endpoint":                f.issuer + "/protocol/openid-connect/auth",
			"token_endpoint":                        f.issuer + "/protocol/openid-connect/token",
			"jwks_uri":                              f.issuer + "/protocol/openid-connect/certs",
			"id_token_signing_alg_values_supported": []string{"RS256", "ES256", "HS256", "none"},
		}
		if f.discoveryHook != nil && f.discoveryHook(w, doc) {
			return
		}
		writeJSON(w, http.StatusOK, doc)
	})
	mux.HandleFunc(kcRealmPath+"/protocol/openid-connect/certs", func(w http.ResponseWriter, _ *http.Request) {
		f.jwksHits.Add(1)
		if f.down.Load() || f.jwksDown.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: f.public})
	})
	f.srvMux = mux
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	f.issuer = f.srv.URL + kcRealmPath
	f.addKey("rsa-1", jose.RS256, true)
	f.addKey("ec-1", jose.ES256, true)
	return f
}

// addKey makes a signing key; published puts it in the JWKS.
func (f *fakeKeycloak) addKey(kid string, alg jose.SignatureAlgorithm, published bool) {
	f.t.Helper()
	var priv, pub any
	switch alg {
	case jose.RS256:
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			f.t.Fatal(err)
		}
		priv, pub = k, &k.PublicKey
	case jose.ES256:
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			f.t.Fatal(err)
		}
		priv, pub = k, &k.PublicKey
	default:
		f.t.Fatalf("alg %s", alg)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.private[kid] = jose.JSONWebKey{Key: priv, KeyID: kid, Algorithm: string(alg)}
	if published {
		f.public = append(f.public, jose.JSONWebKey{Key: pub, KeyID: kid, Algorithm: string(alg), Use: "sig"})
	}
}

// unpublish removes key kid from the JWKS (it still signs).
func (f *fakeKeycloak) unpublish(kid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.public = slices.DeleteFunc(f.public, func(k jose.JSONWebKey) bool { return k.KeyID == kid })
}

// sign is an ID token of claims signed with key kid, header kid and typ JWT.
func (f *fakeKeycloak) sign(kid string, claims map[string]any) string {
	f.t.Helper()
	f.mu.Lock()
	k, ok := f.private[kid]
	f.mu.Unlock()
	if !ok {
		f.t.Fatalf("no key %q", kid)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.SignatureAlgorithm(k.Algorithm), Key: k}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		f.t.Fatal(err)
	}
	return signJWS(f.t, signer, claims)
}

func signJWS(t *testing.T, signer jose.Signer, claims map[string]any) string {
	t.Helper()
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	jws, err := signer.Sign(body)
	if err != nil {
		t.Fatal(err)
	}
	out, err := jws.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// claims are the memba-web ID token claims Keycloak 26 issues after a login
// through the adena IdP, with the session-note mappers of the realm settings.
func (f *fakeKeycloak) claims(now time.Time, brokerTxID, address string, signedAt time.Time) map[string]any {
	return map[string]any{
		"iss": f.issuer, "sub": "5b0f7a9e-kc-user", "aud": kcClientID, "azp": kcClientID, "typ": "ID",
		"iat": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(), "auth_time": now.Unix(),
		"nonce": "keycloak-js-nonce", "sid": "kc-session-1", "acr": "1", "preferred_username": address,
		"idp": "adena", "gno_address": address, "gno_chain_id": testChain, "broker_tx_id": brokerTxID,
		"adena_auth_time": strconv.FormatInt(signedAt.Unix(), 10),
	}
}

// wsEnv is the IdP and the direct login's service, with wallet sessions
// checked against a fake realm.
type wsEnv struct {
	t  *testing.T
	h  *harness
	kc *fakeKeycloak
	ws *WalletSessions
	w  wallet
}

func newWSEnv(t *testing.T) *wsEnv {
	t.Helper()
	kc := newFakeKeycloak(t)
	cfg := testConfig(t)
	cfg.KeycloakIssuer, cfg.KeycloakClientID = kc.issuer, kcClientID
	h := newHarness(t, cfg, nil)
	ws, err := NewWalletSessions(cfg, WalletSessionDeps{DB: h.db, HTTPClient: kc.srv.Client(), Now: h.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	h.svc.SetWalletSessions(ws)
	return &wsEnv{t: t, h: h, kc: kc, ws: ws, w: newWallet(t)}
}

// pending records a pending session for the env's wallet, as complete does.
func (e *wsEnv) pending(status string, expiresIn time.Duration) string {
	e.t.Helper()
	id, err := randomToken(32)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.h.db.Exec(`INSERT INTO idp_pending_sessions (broker_tx_id, address, chain_id, status, expires_at)
		VALUES (?, ?, ?, ?, ?)`, id, e.w.address, testChain, status, e.h.clock.t.Add(expiresIn).Unix()); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// goodClaims are valid claims for the pending session id, signed 20 s ago.
func (e *wsEnv) goodClaims(id string) map[string]any {
	now := e.h.clock.t
	return e.kc.claims(now, id, e.w.address, now.Add(-20*time.Second))
}

func (e *wsEnv) mint(idToken string) (*membav1.Token, error) {
	e.t.Helper()
	resp, err := e.h.svc.GetWalletSessionToken(context.Background(), connect.NewRequest(&membav1.GetWalletSessionTokenRequest{KeycloakIdToken: idToken}))
	if err != nil {
		return nil, err
	}
	return resp.Msg.GetAuthToken(), nil
}

func (e *wsEnv) status(id string) string {
	e.t.Helper()
	var s string
	if err := e.h.db.QueryRow(`SELECT status FROM idp_pending_sessions WHERE broker_tx_id = ?`, id).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

// usable checks token on an RPC that requires a session, for the env's wallet.
func (e *wsEnv) usable(token *membav1.Token) {
	e.t.Helper()
	if token.GetUserAddress() != e.w.address || token.GetChainId() != testChain {
		e.t.Fatalf("token for %s on %s", token.GetUserAddress(), token.GetChainId())
	}
	if _, err := e.h.svc.Multisigs(context.Background(), connect.NewRequest(&membav1.MultisigsRequest{AuthToken: token})); err != nil {
		e.t.Fatalf("authenticated RPC refused the minted token: %v", err)
	}
}

func wantDenied(t *testing.T, err error) {
	t.Helper()
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("want permission_denied, got %v", err)
	}
	var ce *connect.Error
	if errors.As(err, &ce) && ce.Message() != "" {
		t.Fatalf("a denial carries a message: %q", ce.Message())
	}
}

func TestWalletSessionMint(t *testing.T) {
	e := newWSEnv(t)
	if e.kc.discoveryHits.Load() != 0 {
		t.Fatal("NewWalletSessions asked the realm: discovery must wait for the first exchange")
	}
	id := e.pending("pending", PendingSessionLifetime)
	before := time.Now()
	token, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id)))
	if err != nil {
		t.Fatal(err)
	}
	e.usable(token)
	// The same lifetime as the direct login's tokens.
	exp, err := time.Parse(time.RFC3339, token.GetExpiration())
	if err != nil || exp.Before(before.Add(auth.DefaultTokenDuration-time.Second)) || exp.After(time.Now().Add(auth.DefaultTokenDuration)) {
		t.Fatalf("token expiration %s: %v", token.GetExpiration(), err)
	}

	var status, iss, sub, sid string
	var mintedAt, expiresAt int64
	if err := e.h.db.QueryRow(`SELECT status, minted_at, kc_iss, kc_sub, kc_sid, expires_at FROM idp_pending_sessions WHERE broker_tx_id = ?`, id).
		Scan(&status, &mintedAt, &iss, &sub, &sid, &expiresAt); err != nil {
		t.Fatal(err)
	}
	now := e.h.clock.t
	if status != "minted" || mintedAt != now.Unix() || iss != e.kc.issuer || sub != "5b0f7a9e-kc-user" || sid != "kc-session-1" ||
		expiresAt != now.Add(auth.DefaultTokenDuration).Unix() {
		t.Fatalf("row %s %d %s %s %s %d", status, mintedAt, iss, sub, sid, expiresAt)
	}

	// The second exchange of the same token, or of any token for the same
	// sign-in attempt, opens nothing.
	_, err = e.mint(e.kc.sign("rsa-1", e.goodClaims(id)))
	wantDenied(t, err)

	// The hourly prune keeps the minted row as long as the session.
	e.h.clock.t = e.h.clock.t.Add(time.Hour)
	if err := e.h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.status(id) != "minted" {
		t.Fatal("prune deleted the minted row")
	}
	e.h.clock.t = e.h.clock.t.Add(auth.DefaultTokenDuration)
	if err := e.h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 {
		t.Fatal("prune kept the row past the session")
	}
}

func TestWalletSessionAccepts(t *testing.T) {
	cases := map[string]struct {
		kid    string
		mutate func(c map[string]any, e *wsEnv)
	}{
		"ES256": {"ec-1", nil},
		"aud array holding the client": {"rsa-1", func(c map[string]any, _ *wsEnv) {
			c["aud"] = []string{"account", kcClientID}
		}},
		"exp within the clock skew": {"rsa-1", func(c map[string]any, e *wsEnv) { c["exp"] = e.h.clock.t.Add(-20 * time.Second).Unix() }},
		"no sid":                    {"rsa-1", func(c map[string]any, _ *wsEnv) { delete(c, "sid") }},
		"signed 299 s ago": {"rsa-1", func(c map[string]any, e *wsEnv) {
			c["adena_auth_time"] = strconv.FormatInt(e.h.clock.t.Add(-299*time.Second).Unix(), 10)
		}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newWSEnv(t)
			id := e.pending("pending", PendingSessionLifetime)
			claims := e.goodClaims(id)
			if c.mutate != nil {
				c.mutate(claims, e)
			}
			token, err := e.mint(e.kc.sign(c.kid, claims))
			if err != nil {
				t.Fatal(err)
			}
			e.usable(token)
		})
	}
}

// Every refusal leaves the pending session pending: a bad token spends
// nothing, the user's real exchange still works.
func TestWalletSessionRefusals(t *testing.T) {
	e := newWSEnv(t)
	other := newWallet(t)
	now := func() time.Time { return e.h.clock.t }
	unknownID, err := randomToken(32)
	if err != nil {
		t.Fatal(err)
	}
	e.kc.addKey("rsa-unpublished", jose.RS256, false)

	set := func(k string, v any) func(map[string]any) { return func(c map[string]any) { c[k] = v } }
	del := func(k string) func(map[string]any) { return func(c map[string]any) { delete(c, k) } }
	cases := map[string]func(map[string]any){
		"wrong iss":                     set("iss", "https://auth.other.example/realms/samourai-app"),
		"iss with a trailing slash":     set("iss", e.kc.issuer+"/"),
		"wrong aud":                     set("aud", "gnomonitoring-panel"),
		"aud array without the client":  set("aud", []string{"account", "gnomonitoring-panel"}),
		"wrong azp":                     set("azp", "gnomonitoring-panel"),
		"no azp":                        del("azp"),
		"typ Bearer (an access token)":  set("typ", "Bearer"),
		"no typ":                        del("typ"),
		"expired":                       set("exp", now().Add(-31*time.Second).Unix()),
		"no exp":                        del("exp"),
		"iat in the future":             set("iat", now().Add(time.Minute).Unix()),
		"no iat":                        del("iat"),
		"nbf in the future":             set("nbf", now().Add(time.Minute).Unix()),
		"no sub":                        del("sub"),
		"idp not adena":                 set("idp", "google"),
		"no idp":                        del("idp"),
		"adena_auth_time too old":       set("adena_auth_time", strconv.FormatInt(now().Add(-301*time.Second).Unix(), 10)),
		"adena_auth_time in the future": set("adena_auth_time", strconv.FormatInt(now().Add(time.Minute).Unix(), 10)),
		"adena_auth_time not numeric":   set("adena_auth_time", "yesterday"),
		"adena_auth_time a number":      set("adena_auth_time", now().Unix()),
		"adena_auth_time signed":        set("adena_auth_time", "+"+strconv.FormatInt(now().Unix(), 10)),
		"adena_auth_time leading zero":  set("adena_auth_time", "0"+strconv.FormatInt(now().Unix(), 10)),
		"no adena_auth_time":            del("adena_auth_time"),
		"no broker_tx_id":               del("broker_tx_id"),
		"malformed broker_tx_id":        set("broker_tx_id", "abc"),
		"broker_tx_id of no session":    set("broker_tx_id", unknownID),
		"gno_address of another wallet": set("gno_address", other.address),
		"gno_address not canonical":     func(c map[string]any) { c["gno_address"] = strings.ToUpper(c["gno_address"].(string)) },
		"no gno_address":                del("gno_address"),
	}
	id := e.pending("pending", PendingSessionLifetime)
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			claims := e.goodClaims(id)
			mutate(claims)
			_, err := e.mint(e.kc.sign("rsa-1", claims))
			wantDenied(t, err)
			if e.status(id) != "pending" {
				t.Fatal("a refused token spent the pending session")
			}
		})
	}

	good := e.goodClaims(id)
	tokens := map[string]string{
		"unknown kid":        e.kc.sign("rsa-unpublished", good),
		"alg none":           unsignedJWT(t, map[string]any{"alg": "none", "kid": "rsa-1", "typ": "JWT"}, good),
		"HS256":              hs256JWT(t, e, good),
		"no kid":             noKidJWT(t, e, good),
		"tampered payload":   tamper(t, e.kc.sign("rsa-1", good), other.address),
		"JSON serialization": jsonSerialized(t, e.kc.sign("rsa-1", good)),
		"empty":              "",
		"oversized":          strings.Repeat("a", maxKeycloakIDToken+1),
	}
	for name, tok := range tokens {
		t.Run(name, func(t *testing.T) {
			_, err := e.mint(tok)
			wantDenied(t, err)
			if e.status(id) != "pending" {
				t.Fatal("a refused token spent the pending session")
			}
		})
	}

	token, err := e.mint(e.kc.sign("rsa-1", good))
	if err != nil {
		t.Fatalf("the real exchange after the refusals: %v", err)
	}
	e.usable(token)
}

func unsignedJWT(t *testing.T, header, claims map[string]any) string {
	t.Helper()
	h, err1 := json.Marshal(header)
	c, err2 := json.Marshal(claims)
	if err := errors.Join(err1, err2); err != nil {
		t.Fatal(err)
	}
	return base64.RawURLEncoding.EncodeToString(h) + "." + base64.RawURLEncoding.EncodeToString(c) + "."
}

// hs256JWT is the key-confusion forgery: HMAC keyed with the realm's public
// RSA key, under the kid of that key.
func hs256JWT(t *testing.T, e *wsEnv, claims map[string]any) string {
	t.Helper()
	e.kc.mu.Lock()
	pub, err := json.Marshal(e.kc.public[0])
	e.kc.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	unsigned := strings.TrimSuffix(unsignedJWT(t, map[string]any{"alg": "HS256", "kid": "rsa-1", "typ": "JWT"}, claims), ".")
	m := hmac.New(sha256.New, pub)
	_, _ = m.Write([]byte(unsigned))
	return unsigned + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// noKidJWT is a good signature by a published key, without kid in the header.
func noKidJWT(t *testing.T, e *wsEnv, claims map[string]any) string {
	t.Helper()
	e.kc.mu.Lock()
	k := e.kc.private["rsa-1"]
	e.kc.mu.Unlock()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: k.Key}, (&jose.SignerOptions{}).WithType("JWT"))
	if err != nil {
		t.Fatal(err)
	}
	return signJWS(t, signer, claims)
}

// tamper swaps the payload of a signed token for one naming another wallet.
func tamper(t *testing.T, token, address string) string {
	t.Helper()
	parts := strings.Split(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	c["gno_address"] = address
	b, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	return parts[0] + "." + base64.RawURLEncoding.EncodeToString(b) + "." + parts[2]
}

// jsonSerialized is a valid token in JWS JSON serialization.
func jsonSerialized(t *testing.T, token string) string {
	t.Helper()
	jws, err := jose.ParseSignedCompact(token, []jose.SignatureAlgorithm{jose.RS256})
	if err != nil {
		t.Fatal(err)
	}
	return jws.FullSerialize()
}

// The pending session itself must be pending and live: expired and aborted
// rows never open a session, whatever the token.
func TestWalletSessionRowStates(t *testing.T) {
	e := newWSEnv(t)
	for name, id := range map[string]string{
		"expired":     e.pending("pending", -time.Second),
		"aborted":     e.pending("aborted", PendingSessionLifetime),
		"minted":      e.pending("minted", PendingSessionLifetime),
		"expires now": e.pending("pending", 0),
	} {
		t.Run(name, func(t *testing.T) {
			before := e.status(id)
			_, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id)))
			wantDenied(t, err)
			if e.status(id) != before {
				t.Fatal("a refused exchange changed the row")
			}
		})
	}
}

// Of many concurrent exchanges of one token, exactly one opens a session.
func TestWalletSessionConcurrentMint(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	token := e.kc.sign("rsa-1", e.goodClaims(id))
	const n = 16
	var wg sync.WaitGroup
	var minted, denied atomic.Int32
	errs := make(chan error, n)
	start := make(chan struct{})
	for range n {
		wg.Go(func() {
			<-start
			_, err := e.mint(token)
			switch connect.CodeOf(err) {
			case connect.CodeUnknown:
				if err == nil {
					minted.Add(1)
					return
				}
				errs <- err
			case connect.CodePermissionDenied:
				denied.Add(1)
			default:
				errs <- err
			}
		})
	}
	close(start)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("unexpected error: %v", err)
	}
	if minted.Load() != 1 || denied.Load() != n-1 {
		t.Fatalf("%d minted, %d denied, want 1 and %d", minted.Load(), denied.Load(), n-1)
	}
}

// The realm's JWKS is fetched once and cached; a token naming a kid the cache
// does not hold makes the verifier fetch it again (rotation), at most once per
// keycloakKeyRefetch: a kid seen meanwhile is refused without a fetch. A kid
// the realm does not publish is refused after a fresh fetch too.
func TestWalletSessionKeyRotation(t *testing.T) {
	e := newWSEnv(t)
	first := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(first))); err != nil {
		t.Fatal(err)
	}
	if e.kc.jwksHits.Load() != 1 || e.kc.discoveryHits.Load() != 1 {
		t.Fatalf("discovery %d, jwks %d", e.kc.discoveryHits.Load(), e.kc.jwksHits.Load())
	}
	second := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("ec-1", e.goodClaims(second))); err != nil {
		t.Fatal(err)
	}
	if e.kc.jwksHits.Load() != 1 {
		t.Fatal("a cached kid fetched the JWKS again")
	}

	e.kc.addKey("rsa-2", jose.RS256, true) // the realm rotates
	rotated := e.pending("pending", PendingSessionLifetime)
	_, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated)))
	wantDenied(t, err)
	if e.kc.jwksHits.Load() != 1 || e.status(rotated) != "pending" {
		t.Fatalf("new kid within the refetch pause: jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(rotated))
	}
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated))); err != nil {
		t.Fatalf("new kid after rotation: %v", err)
	}
	if e.kc.jwksHits.Load() != 2 {
		t.Fatalf("jwks fetched %d times, want 2", e.kc.jwksHits.Load())
	}

	e.kc.addKey("rsa-forged", jose.RS256, false)
	forged := e.pending("pending", PendingSessionLifetime)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	_, err = e.mint(e.kc.sign("rsa-forged", e.goodClaims(forged)))
	wantDenied(t, err)
	if e.kc.jwksHits.Load() != 3 || e.status(forged) != "pending" {
		t.Fatalf("unknown kid: jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(forged))
	}
	if e.kc.discoveryHits.Load() != 1 {
		t.Fatal("discovery ran more than once")
	}
}

// The chain policy is checked before the pending session is spent: a chain
// no longer served refuses the exchange and leaves the session pending, so it
// can still be exchanged if the chain is served again before it expires.
func TestWalletSessionChainCheckedBeforeClaim(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	if _, err := e.h.db.Exec(`UPDATE idp_pending_sessions SET chain_id = 'test13' WHERE broker_tx_id = ?`, id); err != nil {
		t.Fatal(err)
	}
	_, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id)))
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		t.Fatalf("want permission_denied, got %v", err)
	}
	if e.status(id) != "pending" {
		t.Fatalf("a refused chain spent the pending session: %s", e.status(id))
	}
}

// Within the refetch pause, a kid the cache does not hold on a token issued
// after the last fetch may be a key the realm rotated in since: unavailable
// (retry), not refused. A token issued before that fetch is refused: the
// fetch would have seen its key.
func TestWalletSessionRotationDuringPause(t *testing.T) {
	e := newWSEnv(t)
	first := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(first))); err != nil {
		t.Fatal(err)
	}
	fetchedAt := e.h.clock.t
	e.h.clock.t = e.h.clock.t.Add(10 * time.Second)
	e.kc.addKey("rsa-2", jose.RS256, true) // the realm rotates after the fetch
	rotated := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated))); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("new kid issued after the fetch, within the pause: want unavailable, got %v", err)
	}
	e.kc.addKey("rsa-forged", jose.RS256, false)
	old := e.goodClaims(rotated)
	old["iat"] = fetchedAt.Unix()
	_, err := e.mint(e.kc.sign("rsa-forged", old))
	wantDenied(t, err)
	if e.kc.jwksHits.Load() != 1 || e.status(rotated) != "pending" {
		t.Fatalf("jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(rotated))
	}
	e.h.clock.t = fetchedAt.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated))); err != nil {
		t.Fatalf("after the pause: %v", err)
	}
}

// Cached keys are revalidated after keycloakKeyMaxAge: a key the realm no
// longer publishes is refused. If that refresh fails, the old set is kept,
// for availability.
func TestWalletSessionStaleKeys(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("ec-1", e.goodClaims(id))); err != nil {
		t.Fatal(err)
	}
	e.kc.unpublish("ec-1")
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyMaxAge)
	removed := e.pending("pending", PendingSessionLifetime)
	_, err := e.mint(e.kc.sign("ec-1", e.goodClaims(removed)))
	wantDenied(t, err)
	if e.kc.jwksHits.Load() != 2 || e.status(removed) != "pending" {
		t.Fatalf("removed key: jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(removed))
	}

	e.kc.jwksDown.Store(true)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyMaxAge)
	kept := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(kept))); err != nil {
		t.Fatalf("stale key while the JWKS is down: %v", err)
	}
	if e.kc.jwksHits.Load() != 3 {
		t.Fatalf("jwks fetched %d times, want 3", e.kc.jwksHits.Load())
	}
}

// A stale key set is used while the JWKS is down for keycloakKeyStaleLimit
// past keycloakKeyMaxAge, not longer: then the exchange is unavailable and
// the pending session is not spent.
func TestWalletSessionStaleKeyLimit(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); err != nil {
		t.Fatal(err)
	}
	e.kc.jwksDown.Store(true)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyMaxAge + keycloakKeyStaleLimit - time.Minute)
	within := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(within))); err != nil {
		t.Fatalf("stale key within the limit: %v", err)
	}
	e.h.clock.t = e.h.clock.t.Add(time.Minute)
	past := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(past))); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("stale key past the limit: want unavailable, got %v", err)
	}
	if e.status(past) != "pending" {
		t.Fatalf("row %s", e.status(past))
	}
	e.kc.jwksDown.Store(false)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(past))); err != nil {
		t.Fatalf("after the JWKS is back: %v", err)
	}
}

// A JWKS with no usable key is the realm removing every key: the cached keys
// are dropped at once (fail closed), the exchange is unavailable and the
// pending session is not spent, until a fetch finds a key again.
func TestWalletSessionEmptyJWKS(t *testing.T) {
	t.Run("cached set dropped", func(t *testing.T) {
		e := newWSEnv(t)
		id := e.pending("pending", PendingSessionLifetime)
		if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); err != nil {
			t.Fatal(err)
		}
		e.kc.unpublish("rsa-1")
		e.kc.unpublish("ec-1")
		e.h.clock.t = e.h.clock.t.Add(keycloakKeyMaxAge)
		next := e.pending("pending", PendingSessionLifetime)
		if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(next))); connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("a key the realm removed with all others: want unavailable, got %v", err)
		}
		e.h.clock.t = e.h.clock.t.Add(time.Second)
		if _, err := e.mint(e.kc.sign("ec-1", e.goodClaims(next))); connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("within the refetch pause: want unavailable, got %v", err)
		}
		if e.kc.jwksHits.Load() != 2 || e.status(next) != "pending" {
			t.Fatalf("jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(next))
		}
		e.kc.addKey("rsa-3", jose.RS256, true)
		e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
		if _, err := e.mint(e.kc.sign("rsa-3", e.goodClaims(next))); err != nil {
			t.Fatalf("after the realm publishes a key: %v", err)
		}
	})
	t.Run("no cached set", func(t *testing.T) {
		e := newWSEnv(t)
		e.kc.unpublish("rsa-1")
		e.kc.unpublish("ec-1")
		id := e.pending("pending", PendingSessionLifetime)
		if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("want unavailable, got %v", err)
		}
		if e.status(id) != "pending" {
			t.Fatalf("row %s", e.status(id))
		}
	})
}

// Discovery is refused, so the exchange is unavailable, when its jwks_uri
// leaves the issuer's origin, when it names another issuer, when it is
// larger than maxDiscoveryBody, or when the realm answers with a redirect,
// which is never followed.
func TestWalletSessionDiscoveryChecks(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("a request left the realm's origin")
		w.WriteHeader(http.StatusTeapot)
	}))
	defer other.Close()
	cases := map[string]func(*fakeKeycloak) func(http.ResponseWriter, map[string]any) bool{
		"jwks_uri on another host": func(*fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = other.URL + kcRealmPath + "/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri on another scheme": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = strings.Replace(f.issuer, "http://", "https://", 1) + "/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri with user info": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = strings.Replace(f.issuer, "http://", "http://u:p@", 1) + "/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri of another realm": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = f.srv.URL + "/realms/other/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri with a dot segment": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = f.issuer + "/../other/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri with an escaped dot segment": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = f.issuer + "/%2e%2e/other/protocol/openid-connect/certs"
				return false
			}
		},
		"jwks_uri with a query": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = f.issuer + "/protocol/openid-connect/certs?realm=other"
				return false
			}
		},
		"jwks_uri is the issuer path's sibling": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["jwks_uri"] = f.issuer + "-evil/protocol/openid-connect/certs"
				return false
			}
		},
		"no jwks_uri": func(*fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				delete(doc, "jwks_uri")
				return false
			}
		},
		"other issuer": func(f *fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["issuer"] = f.issuer + "/"
				return false
			}
		},
		"oversized": func(*fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(_ http.ResponseWriter, doc map[string]any) bool {
				doc["padding"] = strings.Repeat("x", maxDiscoveryBody)
				return false
			}
		},
		"redirect": func(*fakeKeycloak) func(http.ResponseWriter, map[string]any) bool {
			return func(w http.ResponseWriter, _ map[string]any) bool {
				w.Header().Set("Location", other.URL+kcRealmPath+"/.well-known/openid-configuration")
				w.WriteHeader(http.StatusFound)
				return true
			}
		},
	}
	for name, hook := range cases {
		t.Run(name, func(t *testing.T) {
			e := newWSEnv(t)
			e.kc.discoveryHook = hook(e.kc)
			id := e.pending("pending", PendingSessionLifetime)
			if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); connect.CodeOf(err) != connect.CodeUnavailable {
				t.Fatalf("want unavailable, got %v", err)
			}
			if e.kc.jwksHits.Load() != 0 || e.status(id) != "pending" {
				t.Fatalf("jwks fetched %d times, row %s", e.kc.jwksHits.Load(), e.status(id))
			}
		})
	}
}

// A JWKS answered with a redirect is a failed fetch: the redirect is not
// followed.
func TestWalletSessionJWKSRedirectNotFollowed(t *testing.T) {
	e := newWSEnv(t)
	e.kc.discoveryHook = func(_ http.ResponseWriter, doc map[string]any) bool {
		doc["jwks_uri"] = e.kc.issuer + "/moved-certs"
		return false
	}
	e.kc.srvMux.HandleFunc(kcRealmPath+"/moved-certs", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, e.kc.issuer+"/protocol/openid-connect/certs", http.StatusFound)
	})
	id := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("want unavailable, got %v", err)
	}
	if e.kc.jwksHits.Load() != 0 {
		t.Fatal("the JWKS redirect was followed")
	}
}

// A slow discovery holds no request past its own context: callers wait on
// one shared discovery and give up (unavailable) when their context ends.
func TestWalletSessionSlowDiscoveryHonoursContext(t *testing.T) {
	e := newWSEnv(t)
	e.kc.discoveryGate = make(chan struct{})
	release := time.AfterFunc(3*time.Second, func() { close(e.kc.discoveryGate) })
	defer release.Stop()
	id := e.pending("pending", PendingSessionLifetime)
	token := e.kc.sign("rsa-1", e.goodClaims(id))
	var wg sync.WaitGroup
	errs := make([]error, 4)
	elapsed := make([]time.Duration, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
			defer cancel()
			begin := time.Now()
			_, errs[i] = e.ws.kc.Verify(ctx, token)
			elapsed[i] = time.Since(begin)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if !errors.Is(err, auth.ErrWalletSessionUnavailable) || elapsed[i] > time.Second {
			t.Fatalf("caller %d: %v after %s", i, err, elapsed[i])
		}
	}
	if release.Stop() {
		close(e.kc.discoveryGate)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := e.ws.kc.Verify(context.Background(), token); err == nil {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("after discovery completes: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if n := e.kc.discoveryHits.Load(); n != 1 {
		t.Fatalf("discovery ran %d times, want 1", n)
	}
}

// Unknown kids, however many and however concurrent, cost the realm one JWKS
// fetch per keycloakKeyRefetch, process-wide.
func TestWalletSessionUnknownKidFlood(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); err != nil {
		t.Fatal(err)
	}
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	var tokens []string
	for i := range 20 {
		kid := fmt.Sprintf("forged-%d", i)
		e.kc.addKey(kid, jose.RS256, false)
		tokens = append(tokens, e.kc.sign(kid, e.goodClaims(id)))
	}
	var wg sync.WaitGroup
	errs := make([]error, len(tokens))
	for i, tok := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = e.ws.kc.Verify(context.Background(), tok)
		}()
	}
	wg.Wait()
	for _, tok := range tokens[:5] { // and one after the other
		_, err := e.ws.kc.Verify(context.Background(), tok)
		errs = append(errs, err)
	}
	for _, err := range errs {
		if !errors.Is(err, auth.ErrWalletSessionRefused) {
			t.Fatalf("unknown kid: %v", err)
		}
	}
	if n := e.kc.jwksHits.Load(); n != 2 {
		t.Fatalf("jwks fetched %d times, want 2 (first token, then one refetch)", n)
	}
}

// A JWKS the realm cannot serve is Unavailable, not a refusal: the exchange
// spends nothing and works once the keys are back. A failed fetch is not
// retried before keycloakKeyRefetch either.
func TestWalletSessionJWKSDown(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	token := e.kc.sign("rsa-1", e.goodClaims(id))
	e.kc.jwksDown.Store(true)
	for range 2 {
		if _, err := e.mint(token); connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("first fetch failing: want unavailable, got %v", err)
		}
	}
	if e.kc.jwksHits.Load() != 1 || e.status(id) != "pending" {
		t.Fatalf("jwks hits %d, row %s", e.kc.jwksHits.Load(), e.status(id))
	}
	e.kc.jwksDown.Store(false)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(id))); err != nil {
		t.Fatal(err)
	}

	// A rotated kid while the JWKS is down: unavailable, the row kept.
	e.kc.addKey("rsa-2", jose.RS256, true)
	rotated := e.pending("pending", PendingSessionLifetime)
	e.kc.jwksDown.Store(true)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated))); connect.CodeOf(err) != connect.CodeUnavailable {
		t.Fatalf("refetch failing: want unavailable, got %v", err)
	}
	if e.status(rotated) != "pending" {
		t.Fatal("an unavailable realm spent the pending session")
	}
	e.kc.jwksDown.Store(false)
	e.h.clock.t = e.h.clock.t.Add(keycloakKeyRefetch)
	if _, err := e.mint(e.kc.sign("rsa-2", e.goodClaims(rotated))); err != nil {
		t.Fatalf("after the JWKS is back: %v", err)
	}
}

// A realm that is down answers Unavailable and spends nothing; discovery is
// not retried before retryAfter; once the realm is back the same token works.
func TestWalletSessionKeycloakDown(t *testing.T) {
	e := newWSEnv(t)
	id := e.pending("pending", PendingSessionLifetime)
	token := e.kc.sign("rsa-1", e.goodClaims(id))
	e.kc.down.Store(true)
	e.ws.kc.retryAfter = time.Hour
	for range 2 {
		_, err := e.mint(token)
		if connect.CodeOf(err) != connect.CodeUnavailable {
			t.Fatalf("want unavailable, got %v", err)
		}
	}
	if e.kc.discoveryHits.Load() != 1 || e.status(id) != "pending" {
		t.Fatalf("discovery hits %d, row %s", e.kc.discoveryHits.Load(), e.status(id))
	}
	e.kc.down.Store(false)
	e.ws.kc.retryAfter = 0
	minted, err := e.mint(token)
	if err != nil {
		t.Fatal(err)
	}
	e.usable(minted)
}

// A realm whose discovery names another issuer is never trusted.
func TestWalletSessionDiscoveryIssuerMismatch(t *testing.T) {
	e := newWSEnv(t)
	cfg := e.h.cfg
	cfg.KeycloakIssuer, cfg.KeycloakClientID = e.kc.srv.URL+"/realms/other", kcClientID
	ws, err := NewWalletSessions(cfg, WalletSessionDeps{DB: e.h.db, HTTPClient: e.kc.srv.Client(), Now: e.h.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	id := e.pending("pending", PendingSessionLifetime)
	claims := e.goodClaims(id)
	claims["iss"] = cfg.KeycloakIssuer
	if _, _, err := ws.ClaimWalletSession(context.Background(), e.kc.sign("rsa-1", claims), auth.DefaultTokenDuration, nil); !errors.Is(err, auth.ErrWalletSessionUnavailable) {
		t.Fatalf("want unavailable (no realm at that issuer), got %v", err)
	}

	// The real realm's discovery, served under another issuer URL.
	mismatched := newFakeKeycloak(t)
	mismatched.issuer = "https://auth.example/realms/samourai-app"
	cfg.KeycloakIssuer = mismatched.srv.URL + kcRealmPath
	ws, err = NewWalletSessions(cfg, WalletSessionDeps{DB: e.h.db, HTTPClient: mismatched.srv.Client(), Now: e.h.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	claims["iss"] = cfg.KeycloakIssuer
	if _, _, err := ws.ClaimWalletSession(context.Background(), mismatched.sign("rsa-1", claims), auth.DefaultTokenDuration, nil); !errors.Is(err, auth.ErrWalletSessionUnavailable) {
		t.Fatalf("want unavailable (discovery issuer mismatch), got %v", err)
	}
	if e.status(id) != "pending" {
		t.Fatal("row spent")
	}
}

func TestNewWalletSessionsConfig(t *testing.T) {
	cfg := testConfig(t)
	db := newHarness(t, cfg, nil).db
	for name, c := range map[string]Config{
		"no Keycloak issuer":    func() Config { c := cfg; c.KeycloakClientID = kcClientID; return c }(),
		"no Keycloak client id": func() Config { c := cfg; c.KeycloakIssuer = "https://auth.example/realms/x"; return c }(),
		"IdP disabled":          {KeycloakIssuer: "https://auth.example/realms/x", KeycloakClientID: kcClientID},
	} {
		if _, err := NewWalletSessions(c, WalletSessionDeps{DB: db}); err == nil {
			t.Fatalf("%s: accepted", name)
		}
	}
	ok := cfg
	ok.KeycloakIssuer, ok.KeycloakClientID = "https://auth.example/realms/x", kcClientID
	if _, err := NewWalletSessions(ok, WalletSessionDeps{}); err == nil {
		t.Fatal("no database: accepted")
	}
}

// The one-signature rule end to end, in process: the wallet signs once on
// the IdP page; Keycloak exchanges the code, maps the IdP ID token's claims
// into session notes and issues memba-web its ID token; memba.club trades that
// token for the memba session. Without memba-session in the signed payload,
// no session can be opened from the same login.
func TestOneSignatureFlow(t *testing.T) {
	for _, membaSession := range []bool{true, false} {
		t.Run("memba_session="+strconv.FormatBool(membaSession), func(t *testing.T) {
			e := newWSEnv(t)
			h := e.h
			p := newPKCE(t)
			if page := h.req(http.MethodGet, "/authorize?"+authorizeQuery(p, membaSession).Encode(), "", ""); page.Code != http.StatusOK {
				t.Fatalf("authorize page: %d", page.Code)
			}
			s := h.start(e.w, membaSession)
			if strings.Contains(s.payload, "scopes=memba-session,keycloak-oidc") != membaSession {
				t.Fatalf("payload scopes:\n%s", s.payload)
			}
			h.clock.t = h.clock.t.Add(15 * time.Second) // the user reads and signs
			params := redirectParams(t, h.complete(s, e.w.signPayload(t, testChain, s.payload)))

			h.clock.t = h.clock.t.Add(2 * time.Second) // Keycloak's back-channel exchange
			resp := h.exchange(params.Get("code"), s.pkce.verifier)
			if resp.Code != http.StatusOK {
				t.Fatalf("token: %d %s", resp.Code, resp.Body)
			}
			var tr tokenResponse
			if err := json.Unmarshal(resp.Body.Bytes(), &tr); err != nil {
				t.Fatal(err)
			}
			idp, _ := h.verifyIDToken(tr.IDToken)

			// The realm's session notes are the IdP token's claims, unchanged.
			h.clock.t = h.clock.t.Add(3 * time.Second) // first broker login, redirect, keycloak-js
			now := h.clock.t
			kcClaims := e.kc.claims(now, "", "", now)
			maps.Copy(kcClaims, map[string]any{
				"gno_address": idp["gno_address"], "gno_chain_id": idp["gno_chain_id"],
				"broker_tx_id": idp["broker_tx_id"], "adena_auth_time": idp["adena_auth_time"],
			})
			if kcClaims["broker_tx_id"] != s.id || kcClaims["gno_address"] != e.w.address {
				t.Fatalf("IdP token claims %v", idp)
			}
			idToken := e.kc.sign("rsa-1", kcClaims)

			token, err := e.mint(idToken)
			if !membaSession {
				wantDenied(t, err)
				if h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 {
					t.Fatal("a pending session without memba-session")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			e.usable(token)
			_, err = e.mint(idToken)
			wantDenied(t, err)
		})
	}
}

// Cancel aborts the attempt before any pending session exists: a token
// naming that attempt opens nothing, nor does one signed after the pending
// session's 5 minutes.
func TestWalletSessionAfterCancelOrTimeout(t *testing.T) {
	e := newWSEnv(t)
	h := e.h
	s := h.start(e.w, true)
	redirectParams(t, h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)))
	_, err := e.mint(e.kc.sign("rsa-1", e.goodClaims(s.id)))
	wantDenied(t, err)
	if h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 {
		t.Fatal("cancel left a pending session")
	}

	s, _ = h.login(e.w, true)
	signedAt := h.clock.t
	h.clock.t = h.clock.t.Add(PendingSessionLifetime)
	claims := e.kc.claims(h.clock.t, s.id, e.w.address, signedAt)
	_, err = e.mint(e.kc.sign("rsa-1", claims))
	wantDenied(t, err)
	if e.status(s.id) != "pending" {
		t.Fatal("a timed-out exchange changed the row")
	}
}
