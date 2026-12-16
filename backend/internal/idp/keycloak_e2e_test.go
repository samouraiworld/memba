//go:build keycloak_e2e

// End-to-end test of the Adena one-signature login against a real Keycloak
// 26.8.2 (ADR-003): memba-web -> Keycloak -> this IdP -> Keycloak -> memba-web
// -> GetWalletSessionToken. Skipped unless built with -tags keycloak_e2e.
//
// Keycloak comes from one of:
//   - KEYCLOAK_URL (e.g. http://localhost:8080): a running Keycloak that
//     imported testdata/keycloak-e2e/samourai-app-realm.json with the
//     environment variable MEMBA_E2E_IDP_URL set; this test must then get the
//     same MEMBA_E2E_IDP_URL (http://127.0.0.1:<port>) and listens there.
//   - otherwise, rootless podman: the test starts keycloakE2EImage with the
//     host network (Keycloak and the in-process IdP reach each other, and the
//     test reaches both, on loopback), 1536 MiB of memory, no capability, and
//     removes the container at the end.
//
// The browser is an HTTP client with a cookie jar; nothing stands in for
// Adena but a test secp256k1 key signing the gno sign-data document.
package idp

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/go-jose/go-jose/v4"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/db"
	"github.com/samouraiworld/memba/backend/internal/service"
)

const (
	// keycloakE2EImage is Keycloak 26.8.2, pinned by its multi-arch index digest.
	keycloakE2EImage = "quay.io/keycloak/keycloak:26.8.2@sha256:8671e6d0c04be1cbad611282a4f01180c548af08a2b028686b00245e90c24406"

	e2eRealm          = "samourai-app"
	e2eClientID       = "memba-web"
	e2eClientHost     = "memba.e2e.invalid"
	e2eClientRedirect = "https://" + e2eClientHost + "/auth/callback"
	// e2eBrokerClientID and e2eBrokerSecret are the realm's credentials at the
	// IdP (testdata realm). Fake, test-only.
	e2eBrokerClientID = "keycloak-broker-e2e"
	e2eBrokerSecret   = "e2e-only-fake-broker-secret-not-for-production"
	e2eChainA         = "gnoland-1"
	e2eChainB         = "test12"
	e2eKID            = "idp-e2e-1"
)

// e2e is one Keycloak, one in-process IdP and the memba service.
type e2e struct {
	t          *testing.T
	kcURL      string // http://localhost:<port>
	realmURL   string // kcURL/realms/samourai-app
	idpURL     string // http://127.0.0.1:<port>
	svc        *service.MultisigService
	sessionKey ed25519.PublicKey
	tokenCalls atomic.Int32
	srv        *Server
}

func TestKeycloakE2E(t *testing.T) {
	e := newE2E(t)
	w := newWallet(t)

	var first loginResult
	t.Run("login mints one memba session", func(t *testing.T) {
		b := newBrowser(t)
		first = e.login(t, b, w, e2eChainA)
		if first.idToken == "" {
			t.Fatalf("login did not complete: %s", first.failure)
		}
		claims := first.claims
		for k, want := range map[string]string{
			"gno_address": w.address, "gno_chain_id": e2eChainA, "broker_tx_id": first.brokerTxID,
			"idp": "adena", "typ": "ID", "azp": e2eClientID, "iss": e.realmURL, "nonce": first.nonce,
		} {
			if got, _ := claims[k].(string); got != want {
				t.Errorf("Keycloak ID token claim %s = %q, want %q", k, claims[k], want)
			}
		}
		if s, _ := claims["adena_auth_time"].(string); !regexp.MustCompile(`^[0-9]{10}$`).MatchString(s) {
			t.Errorf("adena_auth_time = %#v, want unix seconds as a string", claims["adena_auth_time"])
		}
		if claims["email"] != nil {
			t.Errorf("wallet-only account has an email: %v", claims["email"])
		}
		if first.username != w.address {
			t.Errorf("preferred_username = %q, want the address", first.username)
		}

		tok := e.mint(t, first.idToken)
		if tok == nil {
			t.Fatal("GetWalletSessionToken refused the Keycloak ID token")
		}
		if tok.GetUserAddress() != w.address || tok.GetChainId() != e2eChainA {
			t.Fatalf("memba token for %s on %s", tok.GetUserAddress(), tok.GetChainId())
		}
		if err := auth.ValidateToken(e.sessionKey, tok, e2eChainA, e2eChainB); err != nil {
			t.Fatalf("minted memba token does not validate: %v", err)
		}
		if e.mint(t, first.idToken) != nil {
			t.Fatal("the same Keycloak ID token minted a second memba session")
		}
	})

	t.Run("re-login in the open session overwrites the notes", func(t *testing.T) {
		if first.browser == nil || first.idToken == "" {
			t.Skip("first login failed")
		}
		second := e.login(t, first.browser, w, e2eChainB)
		if second.idToken == "" {
			t.Fatalf("re-login did not complete: %s", second.failure)
		}
		c := second.claims
		if c["gno_chain_id"] != e2eChainB || c["broker_tx_id"] != second.brokerTxID || second.brokerTxID == first.brokerTxID {
			t.Fatalf("notes not overwritten: chain %v, broker_tx_id %v (attempt %s, first %s)",
				c["gno_chain_id"], c["broker_tx_id"], second.brokerTxID, first.brokerTxID)
		}
		if c["adena_auth_time"] == nil || c["sub"] != first.claims["sub"] {
			t.Fatalf("re-login changed the account: sub %v, first %v", c["sub"], first.claims["sub"])
		}
		t.Logf("sid first %v, after re-login %v", first.claims["sid"], c["sid"])
		tok := e.mint(t, second.idToken)
		if tok == nil || tok.GetChainId() != e2eChainB {
			t.Fatalf("re-login minted %v", tok)
		}
		// The first login's token is spent; it never mints again.
		if e.mint(t, first.idToken) != nil {
			t.Fatal("the first login's ID token minted after re-login")
		}
	})

	t.Run("cancel", func(t *testing.T) {
		calls := e.tokenCalls.Load()
		res := e.loginWith(t, newBrowser(t), w, e2eChainA, true)
		if res.idToken != "" || res.code != "" || e.tokenCalls.Load() != calls {
			t.Fatal("a cancelled attempt reached a code or an ID token")
		}
		// Keycloak 26.8.2 does not pass the IdP's access_denied on to
		// memba-web: it shows the realm's login page with this message
		// (IdentityBrokerService.cancelled). memba-web gets no callback.
		if res.clientError != "" || !strings.Contains(res.failure, "Access denied when authenticating with Adena wallet") {
			t.Fatalf("cancel ended with callback error %q, page %s", res.clientError, res.failure)
		}
		if n := e.count(`SELECT COUNT(*) FROM idp_auth_requests WHERE id = ? AND status = 'aborted'`, res.brokerTxID); n != 1 {
			t.Fatal("cancelled attempt is not aborted")
		}
		if n := e.count(`SELECT COUNT(*) FROM idp_pending_sessions WHERE broker_tx_id = ?`, res.brokerTxID) +
			e.count(`SELECT COUNT(*) FROM idp_codes WHERE request_id = ?`, res.brokerTxID); n != 0 {
			t.Fatalf("cancelled attempt left %d pending session(s) or code(s)", n)
		}
	})

	otherKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	refusals := []struct {
		name   string
		mutate IDTokenMutator
	}{
		{"wrong iss", claimMutator(func(c map[string]any) { c["iss"] = e.idpURL + "/other" })},
		{"wrong aud", claimMutator(func(c map[string]any) { c["aud"] = "another-client" })},
		{"wrong nonce", claimMutator(func(c map[string]any) { c["nonce"] = "not-keycloaks-nonce" })},
		{"expired", claimMutator(func(c map[string]any) {
			past := time.Now().Add(-10 * time.Minute).Unix()
			c["iat"], c["auth_time"], c["exp"] = past, past, past+int64(IDTokenLifetime/time.Second)
		})},
		{"unknown kid", func(claims []byte, key *jose.SigningKey, _ *jose.SignerOptions) []byte {
			key.Key = jose.JSONWebKey{Key: otherKey, KeyID: "idp-e2e-unknown"}
			return claims
		}},
	}
	for _, rc := range refusals {
		t.Run("Keycloak refuses "+rc.name, func(t *testing.T) {
			m := rc.mutate
			idTokenMutator.Store(&m)
			defer idTokenMutator.Store(nil)
			calls := e.tokenCalls.Load()
			res := e.login(t, newBrowser(t), w, e2eChainA)
			if e.tokenCalls.Load() == calls {
				t.Fatal("Keycloak never called /token: the refusal is not about the ID token")
			}
			if res.idToken != "" || res.code != "" || res.clientError != "" {
				t.Fatalf("Keycloak completed the login with a broken ID token (%s)", res.failure)
			}
			// The signature was given, so a pending session exists; nothing
			// can claim it without the realm's ID token.
			if n := e.count(`SELECT COUNT(*) FROM idp_pending_sessions WHERE broker_tx_id = ? AND status = 'pending'`, res.brokerTxID); n != 1 {
				t.Fatalf("pending session of the refused login: %d rows", n)
			}
			t.Logf("Keycloak answered %s", res.failure)
		})
	}

	// Answers W78-realm-settings: does Keycloak look at the JWS typ header
	// of the IdP's ID token on the login path? Asserted both ways below.
	for _, probe := range []struct {
		name     string
		mutate   IDTokenMutator
		accepted bool
	}{
		{"typ header at+jwt", func(claims []byte, _ *jose.SigningKey, o *jose.SignerOptions) []byte {
			o.WithType("at+jwt")
			return claims
		}, true},
		{"typ claim Bearer", claimMutator(func(c map[string]any) { c["typ"] = "Bearer" }), true},
	} {
		t.Run("typ probe "+probe.name, func(t *testing.T) {
			m := probe.mutate
			idTokenMutator.Store(&m)
			defer idTokenMutator.Store(nil)
			res := e.login(t, newBrowser(t), w, e2eChainA)
			if got := res.idToken != ""; got != probe.accepted {
				t.Fatalf("Keycloak accepted=%v, want %v (%s)", got, probe.accepted, res.failure)
			}
		})
	}
}

// claimMutator edits the JSON claims of the ID token.
func claimMutator(edit func(map[string]any)) IDTokenMutator {
	return func(claims []byte, _ *jose.SigningKey, _ *jose.SignerOptions) []byte {
		var c map[string]any
		if err := json.Unmarshal(claims, &c); err != nil {
			panic(err)
		}
		edit(c)
		out, err := json.Marshal(c)
		if err != nil {
			panic(err)
		}
		return out
	}
}

func newE2E(t *testing.T) *e2e {
	t.Helper()
	idpURL := os.Getenv("MEMBA_E2E_IDP_URL")
	kcURL := strings.TrimSuffix(os.Getenv("KEYCLOAK_URL"), "/")
	if kcURL != "" && idpURL == "" {
		t.Fatal("KEYCLOAK_URL needs MEMBA_E2E_IDP_URL, the IdP URL its realm import used")
	}
	addr := "127.0.0.1:0"
	if idpURL != "" {
		u, err := url.Parse(idpURL)
		if err != nil || u.Scheme != "http" || u.Port() == "" || u.Path != "" {
			t.Fatalf("MEMBA_E2E_IDP_URL %q: want http://127.0.0.1:<port>", idpURL)
		}
		addr = u.Host
	}
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	idpURL = "http://" + ln.Addr().String()
	if kcURL == "" {
		kcURL = startKeycloak(t, idpURL)
	}
	e := &e2e{t: t, kcURL: kcURL, realmURL: kcURL + "/realms/" + e2eRealm, idpURL: idpURL}
	waitForRealm(t, e.realmURL)

	t.Setenv("GNO_CHAIN_ID", e2eChainA)
	t.Setenv("MEMBA_ACCEPTED_CHAIN_IDS", e2eChainA+","+e2eChainB)
	seed := make([]byte, ed25519.SeedSize)
	t.Setenv("ED25519_SEED", hex.EncodeToString(seed))
	e.sessionKey = ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)

	database, err := db.Open(filepath.Join(t.TempDir(), "idp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = database.Close() })
	if err := db.Migrate(database); err != nil {
		t.Fatal(err)
	}
	e.svc, err = service.NewMultisigService(database)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Issuer:     idpURL,
		issuerHost: ln.Addr().String(),
		SigningKey: testSigningKey(t),
		KID:        e2eKID,
		Clients: []Client{{
			ClientID: e2eBrokerClientID, SecretSHA256: secretHash(e2eBrokerSecret),
			RedirectURIs: []string{e.realmURL + "/broker/adena/endpoint"},
		}},
		SubjectSecret:    []byte(strings.Repeat("e", 32)),
		KeycloakIssuer:   e.realmURL,
		KeycloakClientID: e2eClientID,
	}
	e.srv, err = New(cfg, Deps{DB: database, WalletPolicy: e.svc.WalletLoginPolicy, ConsumeNonceTx: service.ConsumeLoginNonceTx})
	if err != nil {
		t.Fatal(err)
	}
	ws, err := NewWalletSessions(cfg, WalletSessionDeps{DB: database})
	if err != nil {
		t.Fatal(err)
	}
	e.svc.SetWalletSessions(ws)

	idp := e.srv.Handler(http.NotFoundHandler())
	hs := &http.Server{
		ReadHeaderTimeout: 10 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/token" {
				e.tokenCalls.Add(1)
			}
			idp.ServeHTTP(w, r)
		}),
	}
	go func() { _ = hs.Serve(ln) }()
	t.Cleanup(func() { _ = hs.Close() })
	t.Cleanup(func() { idTokenMutator.Store(nil) })
	return e
}

// startKeycloak runs Keycloak in rootless podman on the host network and
// returns its URL. The container is removed when the test ends.
func startKeycloak(t *testing.T, idpURL string) string {
	t.Helper()
	if _, err := exec.LookPath("podman"); err != nil {
		t.Fatal("podman not found: install it, or set KEYCLOAK_URL and MEMBA_E2E_IDP_URL")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	// Keycloak imports <realm>-realm.json; a copy keeps the :Z relabel off the repository.
	importDir := t.TempDir()
	realm, err := os.ReadFile(filepath.Join("testdata", "keycloak-e2e", e2eRealm+"-realm.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(importDir, e2eRealm+"-realm.json"), realm, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(importDir, 0o755); err != nil {
		t.Fatal(err)
	}

	suffix := make([]byte, 4)
	_, _ = rand.Read(suffix)
	name := "memba-kc-e2e-" + hex.EncodeToString(suffix)
	image := keycloakE2EImage
	if v := os.Getenv("KEYCLOAK_E2E_IMAGE"); v != "" {
		image = v
	}
	args := []string{
		"run", "--detach", "--name", name,
		"--network", "host", "--memory", "1536m",
		"--cap-drop", "all", "--security-opt", "no-new-privileges",
		"--env", "MEMBA_E2E_IDP_URL=" + idpURL,
		"--env", "JAVA_OPTS_KC_HEAP=-Xms64m -Xmx768m",
		"--volume", importDir + ":/opt/keycloak/data/import:ro,Z",
		image, "start-dev", "--import-realm", fmt.Sprintf("--http-port=%d", port),
	}
	if out, err := exec.Command("podman", args...).CombinedOutput(); err != nil {
		t.Fatalf("podman run: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		if t.Failed() {
			out, _ := exec.Command("podman", "logs", "--tail", "80", name).CombinedOutput()
			t.Logf("keycloak logs:\n%s", out)
		}
		if out, err := exec.Command("podman", "rm", "--force", "--volumes", name).CombinedOutput(); err != nil {
			t.Errorf("podman rm %s: %v\n%s", name, err, out)
		}
	})
	return fmt.Sprintf("http://localhost:%d", port)
}

func waitForRealm(t *testing.T, realmURL string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for {
		resp, err := http.Get(realmURL + "/.well-known/openid-configuration")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("realm %s not up after 3 minutes (last error %v)", realmURL, err)
		}
		time.Sleep(time.Second)
	}
}

// secureLoopbackJar is a cookie jar that treats http://localhost and
// http://127.0.0.1 as secure, as browsers do: it stores and sends Secure
// cookies there (the IdP's __Host- cookie, Keycloak's session cookies). Only
// the test's browser changes; the cookies' attributes stay as the servers set
// them.
type secureLoopbackJar struct{ inner *cookiejar.Jar }

func (j secureLoopbackJar) asSecure(u *url.URL) *url.URL {
	if u.Scheme != "http" || (u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") {
		return u
	}
	c := *u
	c.Scheme = "https"
	return &c
}

func (j secureLoopbackJar) SetCookies(u *url.URL, cookies []*http.Cookie) {
	j.inner.SetCookies(j.asSecure(u), cookies)
}

func (j secureLoopbackJar) Cookies(u *url.URL) []*http.Cookie { return j.inner.Cookies(j.asSecure(u)) }

// browser follows redirects itself, so that it can stop at the IdP page and
// at memba-web's callback (a host that does not exist).
type browser struct {
	t *testing.T
	c *http.Client
}

func newBrowser(t *testing.T) *browser {
	inner, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &browser{t: t, c: &http.Client{
		Jar:           secureLoopbackJar{inner},
		Timeout:       30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// page is where a navigation ended: a URL the browser was sent to and did not
// fetch (stop matched), or the last response.
type page struct {
	stoppedAt *url.URL
	status    int
	body      string
}

func (b *browser) navigate(target string, stop func(*url.URL) bool) page {
	b.t.Helper()
	u, err := url.Parse(target)
	if err != nil {
		b.t.Fatal(err)
	}
	for range 15 {
		if stop(u) {
			return page{stoppedAt: u}
		}
		resp, err := b.c.Get(u.String())
		if err != nil {
			b.t.Fatalf("GET %s: %v", u.Redacted(), err)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if resp.StatusCode < 300 || resp.StatusCode > 399 {
			return page{status: resp.StatusCode, body: string(body)}
		}
		next, err := u.Parse(resp.Header.Get("Location"))
		if err != nil {
			b.t.Fatalf("redirect from %s: %v", u.Redacted(), err)
		}
		u = next
	}
	b.t.Fatalf("too many redirects, last %s", u.Redacted())
	return page{}
}

func (b *browser) postJSON(target string, in, out any) int {
	b.t.Helper()
	body, err := json.Marshal(in)
	if err != nil {
		b.t.Fatal(err)
	}
	resp, err := b.c.Post(target, "application/json", bytes.NewReader(body))
	if err != nil {
		b.t.Fatalf("POST %s: %v", target, err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == http.StatusOK && out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			b.t.Fatalf("POST %s: %v: %s", target, err, raw)
		}
	} else if resp.StatusCode != http.StatusOK {
		b.t.Logf("POST %s: %d %s", target, resp.StatusCode, raw)
	}
	return resp.StatusCode
}

// loginResult is what memba-web ends up with.
type loginResult struct {
	browser    *browser
	brokerTxID string // the IdP's request id (start)
	nonce      string // memba-web's nonce
	code       string
	// clientError is the error memba-web's callback got, if any.
	clientError string
	idToken     string
	claims      map[string]any
	username    string
	// failure says where the login stopped when it did not complete.
	failure string
}

func (e *e2e) login(t *testing.T, b *browser, w wallet, chain string) loginResult {
	t.Helper()
	return e.loginWith(t, b, w, chain, false)
}

// loginWith runs memba.club's login: keycloak.login({idpHint: "adena",
// prompt: "login"}) plus memba_session=1, the IdP page (start, Adena's
// signature, complete or cancel), Keycloak's broker, then memba-web's PKCE
// code exchange.
func (e *e2e) loginWith(t *testing.T, b *browser, w wallet, chain string, cancel bool) loginResult {
	t.Helper()
	res := loginResult{browser: b}
	p := newPKCE(t)
	state, _ := randomToken(16)
	res.nonce, _ = randomToken(16)
	q := url.Values{
		"client_id": {e2eClientID}, "redirect_uri": {e2eClientRedirect}, "response_type": {"code"},
		"scope": {"openid"}, "state": {state}, "nonce": {res.nonce},
		"code_challenge": {p.challenge}, "code_challenge_method": {"S256"},
		"kc_idp_hint": {"adena"}, "prompt": {"login"}, membaSessionParam: {"1"},
	}
	idpHost := strings.TrimPrefix(e.idpURL, "http://")
	toIdP := b.navigate(e.realmURL+"/protocol/openid-connect/auth?"+q.Encode(), func(u *url.URL) bool { return u.Host == idpHost })
	if toIdP.stoppedAt == nil || toIdP.stoppedAt.Path != "/authorize" {
		t.Fatalf("Keycloak did not send the browser to the IdP: %d %s", toIdP.status, pageText(toIdP.body))
	}
	authz := toIdP.stoppedAt
	if got := authz.Query().Get(membaSessionParam); got != "1" {
		t.Fatalf("Keycloak forwarded %s=%q to the IdP", membaSessionParam, got)
	}
	if pg := b.navigate(authz.String(), func(*url.URL) bool { return false }); pg.status != http.StatusOK {
		t.Fatalf("IdP signing page: %d", pg.status)
	}

	var st startResponse
	if code := b.postJSON(e.idpURL+"/v1/authorize/start", startRequest{Query: authz.RawQuery, Address: w.address, ChainID: chain}, &st); code != http.StatusOK {
		t.Fatalf("start: %d", code)
	}
	res.brokerTxID = st.RequestID
	if !strings.Contains(st.Payload, "\nscopes="+scopeMembaSession+"\n") || !strings.Contains(st.Payload, "\nchain_id="+chain+"\n") {
		t.Fatalf("payload does not ask for the memba session on %s:\n%s", chain, st.Payload)
	}

	var back redirectResponse
	if cancel {
		if code := b.postJSON(e.idpURL+"/v1/authorize/cancel", cancelRequest{RequestID: st.RequestID}, &back); code != http.StatusOK {
			t.Fatalf("cancel: %d", code)
		}
	} else {
		doc, err := auth.SignDataPayload(auth.SignedData{ChainID: chain, Origin: e.idpURL, Purpose: Purpose, Signer: w.address, Data: st.Payload})
		if err != nil {
			t.Fatal(err)
		}
		if code := b.postJSON(e.idpURL+"/v1/authorize/complete", completeRequest{RequestID: st.RequestID, Proof: w.proof(t, doc)}, &back); code != http.StatusOK {
			t.Fatalf("complete: %d", code)
		}
	}

	end := b.navigate(back.RedirectURI, func(u *url.URL) bool { return u.Host == e2eClientHost })
	if end.stoppedAt == nil {
		res.failure = fmt.Sprintf("Keycloak page %d: %s", end.status, pageText(end.body))
		return res
	}
	cb := end.stoppedAt.Query()
	if got := end.stoppedAt.Scheme + "://" + end.stoppedAt.Host + end.stoppedAt.Path; got != e2eClientRedirect {
		t.Fatalf("Keycloak redirected to %s", got)
	}
	if cb.Get("state") != state {
		t.Fatalf("callback state %q, want %q", cb.Get("state"), state)
	}
	if res.clientError = cb.Get("error"); res.clientError != "" {
		res.failure = "memba-web callback error " + res.clientError + ": " + cb.Get("error_description")
		return res
	}
	res.code = cb.Get("code")

	// memba-web (keycloak-js) exchanges the code with its PKCE verifier.
	resp, err := b.c.PostForm(e.realmURL+"/protocol/openid-connect/token", url.Values{
		"grant_type": {"authorization_code"}, "client_id": {e2eClientID}, "code": {res.code},
		"redirect_uri": {e2eClientRedirect}, "code_verifier": {p.verifier},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var tr struct {
		IDToken string `json:"id_token"`
	}
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK || json.Unmarshal(raw, &tr) != nil || tr.IDToken == "" {
		t.Fatalf("memba-web code exchange: %d %s", resp.StatusCode, raw)
	}
	res.idToken = tr.IDToken
	res.claims = jwtClaims(t, tr.IDToken)
	res.username, _ = res.claims["preferred_username"].(string)
	return res
}

// mint calls GetWalletSessionToken; nil when it refuses.
func (e *e2e) mint(t *testing.T, idToken string) *membav1.Token {
	t.Helper()
	resp, err := e.svc.GetWalletSessionToken(context.Background(), connect.NewRequest(&membav1.GetWalletSessionTokenRequest{KeycloakIdToken: idToken}))
	if err != nil {
		var ce *connect.Error
		if errors.As(err, &ce) && ce.Code() == connect.CodePermissionDenied {
			return nil
		}
		t.Fatalf("GetWalletSessionToken: %v", err)
	}
	return resp.Msg.GetAuthToken()
}

func (e *e2e) count(query string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.srv.deps.DB.QueryRowContext(context.Background(), query, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// jwtClaims decodes a JWT's claims without checking it (GetWalletSessionToken
// checks it).
func jwtClaims(t *testing.T, jwt string) map[string]any {
	t.Helper()
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("not a compact JWS: %d parts", len(parts))
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

var (
	titleRE   = regexp.MustCompile(`(?is)<title>(.*?)</title>`)
	messageRE = regexp.MustCompile(`(?is)class="[^"]*(?:kc-feedback-text|pf-v5-c-alert__title|instruction)[^"]*"[^>]*>(.*?)<`)
)

// pageText is a Keycloak page's title and feedback message, for failures.
func pageText(body string) string {
	var parts []string
	if m := titleRE.FindStringSubmatch(body); m != nil {
		parts = append(parts, strings.TrimSpace(html.UnescapeString(m[1])))
	}
	for _, m := range messageRE.FindAllStringSubmatch(body, 3) {
		if s := strings.TrimSpace(html.UnescapeString(m[1])); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) == 0 && len(body) > 300 {
		body = body[:300]
	}
	if len(parts) == 0 {
		return body
	}
	return strings.Join(parts, " | ")
}
