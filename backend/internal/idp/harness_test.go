package idp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/db"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
	"github.com/samouraiworld/memba/backend/internal/service"
	_ "modernc.org/sqlite"
)

const (
	testIssuer   = "https://wallet-idp.example"
	testHost     = "wallet-idp.example"
	testClientID = "keycloak-broker"
	// Every character RFC 6749 2.3.1 form-urlencodes before base64.
	testClientSecret = "s3cr:t +/=%&é~?#"
	testRedirect     = "https://auth.example/realms/samourai-app/broker/adena/endpoint"
	testChain        = "gnoland-1"
	testKID          = "idp-2026-12"
	// A Keycloak 26 broker state: base64url state, tab id, client id and
	// base64url client data, dot-separated.
	testState = "Q2fHk3kR0Gx8l1u7vq0Zr1sX4o3bT9PzY6wJmNcEeAa.kq3F_sZ0r2M.memba-web.eyJydSI6Imh0dHBzOi8vbWVtYmEuY2x1Yi9hdXRoL2NhbGxiYWNrIiwicnQiOiJjb2RlIiwicm0iOiJmcmFnbWVudCIsInN0IjoiYWJjLmRlZi5naGkifQ"
)

// testClock is the IdP's clock in tests.
type testClock struct{ t time.Time }

func (c *testClock) now() time.Time { return c.t }

type harness struct {
	t        *testing.T
	srv      *Server
	h        http.Handler
	db       *sql.DB
	clock    *testClock
	cfg      Config
	fallback int
	// svc is the direct login's service, sharing db.
	svc *service.MultisigService
}

func testSigningKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func secretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func testConfig(t *testing.T) Config {
	t.Helper()
	return Config{
		Issuer:        testIssuer,
		issuerHost:    testHost,
		SigningKey:    testSigningKey(t),
		KID:           testKID,
		Clients:       []Client{{ClientID: testClientID, SecretSHA256: secretHash(testClientSecret), RedirectURIs: []string{testRedirect}}},
		SubjectSecret: []byte(strings.Repeat("k", 32)),
	}
}

// newHarness runs the IdP on a migrated file database with the direct login's
// real policy (service.MultisigService.WalletLoginPolicy): the same accepted
// chains and the same adena_used_nonces store.
func newHarness(t *testing.T, cfg Config, limiter *ratelimit.Limiter) *harness {
	t.Helper()
	t.Setenv("GNO_CHAIN_ID", testChain)
	t.Setenv("MEMBA_ACCEPTED_CHAIN_IDS", testChain)
	t.Setenv("ED25519_SEED", strings.Repeat("00", 32))
	database, err := db.Open(filepath.Join(t.TempDir(), "idp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatal(err)
	}
	svc, err := service.NewMultisigService(database)
	if err != nil {
		t.Fatal(err)
	}
	clock := &testClock{t: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	srv, err := New(cfg, Deps{DB: database, WalletPolicy: svc.WalletLoginPolicy, ConsumeNonceTx: service.ConsumeLoginNonceTx, Limiter: limiter, Now: clock.now})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, srv: srv, db: database, clock: clock, cfg: cfg, svc: svc}
	h.h = srv.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.fallback++
		w.WriteHeader(http.StatusTeapot)
	}))
	return h
}

// req serves one request on the issuer host.
func (h *harness) req(method, target, contentType string, body string, mutate ...func(*http.Request)) *httptest.ResponseRecorder {
	h.t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, rd)
	r.Host = testHost
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	for _, m := range mutate {
		m(r)
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	return w
}

// withCookie sends value as the transaction cookie of attempt id.
func withCookie(id, value string) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(&http.Cookie{Name: txCookieName(id), Value: value}) }
}

func (h *harness) postJSON(path string, v any, mutate ...func(*http.Request)) *httptest.ResponseRecorder {
	h.t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		h.t.Fatal(err)
	}
	return h.req(http.MethodPost, path, "application/json", string(b), mutate...)
}

// pkce is a code verifier and its S256 challenge.
type pkce struct{ verifier, challenge string }

func newPKCE(t *testing.T) pkce {
	t.Helper()
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	v := base64.RawURLEncoding.EncodeToString(b)
	return pkce{verifier: v, challenge: s256(v)}
}

// authorizeQuery is the query Keycloak's broker sends to /authorize.
func authorizeQuery(p pkce, membaSession bool) url.Values {
	q := url.Values{
		"client_id":             {testClientID},
		"redirect_uri":          {testRedirect},
		"response_type":         {"code"},
		"scope":                 {"openid"},
		"state":                 {testState},
		"nonce":                 {"kc-nonce-3f1c"},
		"code_challenge":        {p.challenge},
		"code_challenge_method": {"S256"},
	}
	if membaSession {
		q.Set(membaSessionParam, "1")
	}
	return q
}

type wallet struct {
	priv    *secp256k1.PrivKey
	pub     *secp256k1.PubKey
	address string
}

func newWallet(t *testing.T) wallet {
	t.Helper()
	priv := secp256k1.GenPrivKey()
	pub := priv.PubKey().(*secp256k1.PubKey)
	addr, err := auth.WalletAddress(pub, "g")
	if err != nil {
		t.Fatal(err)
	}
	return wallet{priv: priv, pub: pub, address: addr}
}

// signDoc signs doc bytes and returns Adena's SignArbitrary response data.
func (w wallet) proof(t *testing.T, doc []byte) json.RawMessage {
	t.Helper()
	sig, err := w.priv.Sign(doc)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(auth.NewSignDataProof(doc, w.pub, sig))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// signPayload is what Adena >= 1.24.0 returns for SignArbitrary({signer,
// data: payload, purpose}) on chain, from the issuer origin.
func (w wallet) signPayload(t *testing.T, chain, payload string) json.RawMessage {
	t.Helper()
	doc, err := auth.SignDataPayload(auth.SignedData{ChainID: chain, Origin: testIssuer, Purpose: Purpose, Signer: w.address, Data: payload})
	if err != nil {
		t.Fatal(err)
	}
	return w.proof(t, doc)
}

// started is a started sign-in attempt.
type started struct {
	pkce    pkce
	id      string
	payload string
	cookie  string
	resp    *httptest.ResponseRecorder
}

func (h *harness) start(w wallet, membaSession bool) started {
	h.t.Helper()
	p := newPKCE(h.t)
	resp := h.postJSON("/v1/authorize/start", startRequest{Query: authorizeQuery(p, membaSession).Encode(), Address: w.address, ChainID: testChain})
	if resp.Code != http.StatusOK {
		h.t.Fatalf("start: %d %s", resp.Code, resp.Body)
	}
	var out startResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
		h.t.Fatal(err)
	}
	var cookie string
	for _, c := range resp.Result().Cookies() {
		if c.Name == txCookieName(out.RequestID) {
			cookie = c.Value
		}
	}
	if cookie == "" {
		h.t.Fatal("start set no transaction cookie")
	}
	return started{pkce: p, id: out.RequestID, payload: out.Payload, cookie: cookie, resp: resp}
}

func (h *harness) complete(s started, proof json.RawMessage) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.postJSON("/v1/authorize/complete", completeRequest{RequestID: s.id, Proof: proof}, withCookie(s.id, s.cookie))
}

// redirectParams reads a {redirect_uri} answer.
func redirectParams(t *testing.T, resp *httptest.ResponseRecorder) url.Values {
	t.Helper()
	if resp.Code != http.StatusOK {
		t.Fatalf("want 200, got %d %s", resp.Code, resp.Body)
	}
	var out redirectResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(out.RedirectURI)
	if err != nil {
		t.Fatal(err)
	}
	if got := u.Scheme + "://" + u.Host + u.Path; got != testRedirect {
		t.Fatalf("redirect to %s", got)
	}
	return u.Query()
}

// basicAuth is client_secret_basic as RFC 6749 2.3.1 and Keycloak write it.
func basicAuth(id, secret string) func(*http.Request) {
	return func(r *http.Request) {
		raw := url.QueryEscape(id) + ":" + url.QueryEscape(secret)
		r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(raw)))
	}
}

func (h *harness) exchange(code, verifier string, mutate ...func(*http.Request)) *httptest.ResponseRecorder {
	h.t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {testRedirect}, "code_verifier": {verifier}}
	if len(mutate) == 0 {
		mutate = []func(*http.Request){basicAuth(testClientID, testClientSecret)}
	}
	return h.req(http.MethodPost, "/token", "application/x-www-form-urlencoded", form.Encode(), mutate...)
}

func oauthErrorOf(t *testing.T, resp *httptest.ResponseRecorder) string {
	t.Helper()
	var e oauthError
	_ = json.Unmarshal(resp.Body.Bytes(), &e)
	return e.Error
}

func (h *harness) count(query string, args ...any) int {
	h.t.Helper()
	var n int
	if err := h.db.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// envOf is a getenv over m.
func envOf(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

// pemBase64 is a key as MEMBA_IDP_SIGNING_KEY holds it.
func pemBase64(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}
