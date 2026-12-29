package idp

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/samouraiworld/memba/backend/internal/auth"
)

// verifyIDToken checks an ID token against the keys GET /jwks serves, as
// Keycloak does: the header kid picks the key.
func (h *harness) verifyIDToken(token string) (map[string]any, jose.Header) {
	h.t.Helper()
	jws, err := jose.ParseSignedCompact(token, []jose.SignatureAlgorithm{jose.ES256})
	if err != nil {
		h.t.Fatal(err)
	}
	resp := h.req(http.MethodGet, "/jwks", "", "")
	var set jose.JSONWebKeySet
	if err := json.Unmarshal(resp.Body.Bytes(), &set); err != nil {
		h.t.Fatal(err)
	}
	header := jws.Signatures[0].Header
	keys := set.Key(header.KeyID)
	if len(keys) != 1 {
		h.t.Fatalf("kid %q: %d keys in the JWKS", header.KeyID, len(keys))
	}
	payload, err := jws.Verify(keys[0])
	if err != nil {
		h.t.Fatal(err)
	}
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil {
		h.t.Fatal(err)
	}
	return claims, header
}

// login runs authorize, start, sign, complete and returns the code.
func (h *harness) login(w wallet, membaSession bool) (started, string) {
	h.t.Helper()
	s := h.start(w, membaSession)
	params := redirectParams(h.t, h.complete(s, w.signPayload(h.t, testChain, s.payload)))
	if params.Get("state") != testState {
		h.t.Fatalf("state %q", params.Get("state"))
	}
	return s, params.Get("code")
}

func TestFullLogin(t *testing.T) {
	for _, membaSession := range []bool{false, true} {
		t.Run("memba_session="+strconv.FormatBool(membaSession), func(t *testing.T) {
			h := newHarness(t, testConfig(t), nil)
			w := newWallet(t)

			p := newPKCE(t)
			page := h.req(http.MethodGet, "/authorize?"+authorizeQuery(p, membaSession).Encode(), "", "")
			if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), "/static/authorize.js") {
				t.Fatalf("authorize page: %d", page.Code)
			}

			s := h.start(w, membaSession)
			signedAt := h.clock.t
			h.clock.t = h.clock.t.Add(30 * time.Second)
			params := redirectParams(t, h.complete(s, w.signPayload(t, testChain, s.payload)))
			if params.Get("state") != testState || len(params.Get("code")) != 43 || params.Has("error") {
				t.Fatalf("redirect params %v", params)
			}

			// The payload nonce is consumed in the direct login's store.
			nonce := strings.TrimPrefix(strings.Split(s.payload, "\n")[8], "nonce=")
			raw, err := base64.RawURLEncoding.DecodeString(nonce)
			if err != nil || len(raw) != 32 {
				t.Fatalf("payload nonce %q", nonce)
			}
			if h.count(`SELECT COUNT(*) FROM adena_used_nonces WHERE nonce = ?`, base64.StdEncoding.EncodeToString(raw)) != 1 {
				t.Fatal("payload nonce not consumed in adena_used_nonces")
			}
			authTime := signedAt.Add(30 * time.Second).Unix()

			// The pending memba session exists only when memba-session was asked.
			var pending int
			var exp int64
			_ = h.db.QueryRow(`SELECT COUNT(*), COALESCE(MAX(expires_at), 0) FROM idp_pending_sessions
				WHERE broker_tx_id = ? AND address = ? AND chain_id = ? AND status = 'pending'`, s.id, w.address, testChain).Scan(&pending, &exp)
			if membaSession && (pending != 1 || exp != authTime+300) {
				t.Fatalf("pending session: %d rows, expires %d (want %d)", pending, exp, authTime+300)
			}
			if !membaSession && h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 {
				t.Fatal("a pending memba session without memba-session")
			}

			h.clock.t = h.clock.t.Add(10 * time.Second)
			resp := h.exchange(params.Get("code"), s.pkce.verifier)
			if resp.Code != http.StatusOK {
				t.Fatalf("token: %d %s", resp.Code, resp.Body)
			}
			if resp.Header().Get("Cache-Control") != "no-store" || resp.Header().Get("Pragma") != "no-cache" {
				t.Fatal("token response is cacheable")
			}
			var tok tokenResponse
			if err := json.Unmarshal(resp.Body.Bytes(), &tok); err != nil {
				t.Fatal(err)
			}
			if tok.TokenType != "Bearer" || tok.ExpiresIn != 120 || len(tok.AccessToken) != 43 || tok.IDToken == "" {
				t.Fatalf("token response %+v", tok)
			}

			claims, header := h.verifyIDToken(tok.IDToken)
			if header.KeyID != testKID || header.Algorithm != "ES256" || header.ExtraHeaders["typ"] != "JWT" {
				t.Fatalf("header %+v", header)
			}
			iat := h.clock.t.Unix()
			want := map[string]any{
				"iss": testIssuer, "sub": h.srv.subject(w.address), "aud": testClientID, "azp": testClientID,
				"iat": float64(iat), "exp": float64(iat + 120), "auth_time": float64(authTime), "nonce": "kc-nonce-3f1c",
				"amr": []any{"adena"}, "preferred_username": w.address,
				"gno_address": w.address, "gno_chain_id": testChain, "broker_tx_id": s.id,
				"adena_auth_time": strconv.FormatInt(authTime, 10),
			}
			if len(claims) != len(want) {
				t.Fatalf("claims %v, want exactly %v", claims, want)
			}
			for k, v := range want {
				got, _ := json.Marshal(claims[k])
				exp, _ := json.Marshal(v)
				if string(got) != string(exp) {
					t.Fatalf("claim %s = %s, want %s", k, got, exp)
				}
			}
			// sub is opaque: HMAC of the address, not the address.
			if strings.Contains(claims["sub"].(string), w.address) || len(claims["sub"].(string)) != 43 {
				t.Fatalf("sub %v", claims["sub"])
			}
		})
	}
}

func TestStartPayloadAndCookie(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)

	lines := strings.Split(s.payload, "\n")
	want := []string{
		"Samourai Wallet Login v1",
		"origin=" + testIssuer,
		"purpose=samourai-oidc-login",
		"scopes=memba-session,keycloak-oidc",
		"operation=login",
		"chain_id=" + testChain,
		"address=" + w.address,
		"session=" + s.id,
		"",
		"expires_at=2026-12-16T12:02:00Z",
	}
	if len(lines) != len(want) || strings.HasSuffix(s.payload, "\n") {
		t.Fatalf("payload %q", s.payload)
	}
	for i, l := range want {
		if i == 8 {
			if !strings.HasPrefix(lines[i], "nonce=") || len(lines[i]) != len("nonce=")+43 {
				t.Fatalf("nonce line %q", lines[i])
			}
			continue
		}
		if lines[i] != l {
			t.Fatalf("line %d = %q, want %q", i, lines[i], l)
		}
	}
	if h.start(w, false).payload == "" || !strings.Contains(h.start(w, false).payload, "\nscopes=keycloak-oidc\n") {
		t.Fatal("without memba_session the scopes are keycloak-oidc")
	}

	setCookie := s.resp.Header().Get("Set-Cookie")
	for _, attr := range []string{txCookieName(s.id) + "=", "Path=/", "Max-Age=420", "HttpOnly", "Secure", "SameSite=Lax"} {
		if !strings.Contains(setCookie, attr) {
			t.Fatalf("Set-Cookie %q lacks %s", setCookie, attr)
		}
	}
	if strings.Contains(strings.ToLower(setCookie), "domain=") {
		t.Fatalf("a __Host- cookie has no Domain: %q", setCookie)
	}
	// Only the cookie's hash is stored; the request lives 120 s.
	var hash string
	var created, expires int64
	if err := h.db.QueryRow(`SELECT cookie_hash, created_at, expires_at FROM idp_auth_requests WHERE id = ?`, s.id).Scan(&hash, &created, &expires); err != nil {
		t.Fatal(err)
	}
	if hash == s.cookie || hash != sha256Hex(s.cookie) || expires-created != 120 {
		t.Fatalf("stored cookie hash %q, lifetime %d", hash, expires-created)
	}
}

// M2-T1, M2-T7 and every other invalid /authorize: an error page, never a
// redirect.
func TestAuthorizeRefusalsNeverRedirect(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	p := newPKCE(t)
	cases := map[string]func(url.Values){
		"M2-T1 foreign redirect_uri":     func(q url.Values) { q.Set("redirect_uri", "https://evil.example/cb") },
		"redirect_uri with extra path":   func(q url.Values) { q.Set("redirect_uri", testRedirect+"/x") },
		"M2-T7 unknown client":           func(q url.Values) { q.Set("client_id", "other") },
		"missing client":                 func(q url.Values) { q.Del("client_id") },
		"response_type token":            func(q url.Values) { q.Set("response_type", "token") },
		"no openid scope":                func(q url.Values) { q.Set("scope", "profile") },
		"plain PKCE":                     func(q url.Values) { q.Set("code_challenge_method", "plain") },
		"no PKCE":                        func(q url.Values) { q.Del("code_challenge") },
		"short challenge":                func(q url.Values) { q.Set("code_challenge", "abc") },
		"no state":                       func(q url.Values) { q.Del("state") },
		"state over 4 KB":                func(q url.Values) { q.Set("state", strings.Repeat("s", 4097)) },
		"state with a line feed":         func(q url.Values) { q.Set("state", "a\nb") },
		"no nonce":                       func(q url.Values) { q.Del("nonce") },
		"nonce over 4 KB":                func(q url.Values) { q.Set("nonce", strings.Repeat("n", 4097)) },
		"repeated parameter":             func(q url.Values) { q.Add("state", "second") },
		"memba_session other than 1":     func(q url.Values) { q.Set(membaSessionParam, "yes") },
		"repeated redirect_uri, 1 valid": func(q url.Values) { q["redirect_uri"] = []string{"https://evil.example/cb", testRedirect} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			q := authorizeQuery(p, false)
			change(q)
			resp := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", "")
			if resp.Code != http.StatusBadRequest || resp.Header().Get("Location") != "" {
				t.Fatalf("status %d, Location %q", resp.Code, resp.Header().Get("Location"))
			}
			if strings.Contains(resp.Body.String(), "evil.example") || strings.Contains(resp.Body.String(), "authorize.js") {
				t.Fatal("the error page links out or runs the signing script")
			}
			// start refuses the same query.
			w := newWallet(t)
			if r := h.postJSON("/v1/authorize/start", startRequest{Query: q.Encode(), Address: w.address, ChainID: testChain}); r.Code != http.StatusBadRequest {
				t.Fatalf("start accepted it: %d", r.Code)
			}
		})
	}
	// At exactly 4 KB the state is accepted.
	q := authorizeQuery(p, false)
	q.Set("state", strings.Repeat("s", 4096))
	if resp := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", ""); resp.Code != http.StatusOK {
		t.Fatalf("4096-byte state refused: %d", resp.Code)
	}
}

// M2-T8: frame-ancestors on /authorize and on a path variant, and the page's
// script refuses to run in a frame.
func TestPageHeaders(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	p := newPKCE(t)
	want := map[string]string{
		"Content-Security-Policy": "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self'; img-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'",
		"X-Frame-Options":         "DENY",
		"Cache-Control":           "no-store",
		"Referrer-Policy":         "no-referrer",
		"X-Content-Type-Options":  "nosniff",
	}
	q := authorizeQuery(p, false).Encode()
	for _, target := range []string{"/authorize?" + q, "/authorize/?" + q, "/authorize/", "//authorize?" + q, "/authorize?client_id=other", "/static/authorize.js", "/jwks", "/.well-known/openid-configuration", "/nope"} {
		resp := h.req(http.MethodGet, target, "", "")
		for k, v := range want {
			if got := resp.Header().Get(k); got != v {
				t.Fatalf("%s: %s = %q, want %q", target, k, got, v)
			}
		}
		if target == "/authorize/?"+q && resp.Code != http.StatusNotFound {
			t.Fatalf("the path variant serves %d", resp.Code)
		}
	}

	page := h.req(http.MethodGet, "/authorize?"+q, "", "").Body.String()
	js := h.req(http.MethodGet, "/static/authorize.js", "", "")
	sum := sha256.Sum256(js.Body.Bytes())
	if !strings.Contains(page, `integrity="sha256-`+base64.StdEncoding.EncodeToString(sum[:])+`"`) {
		t.Fatal("the page does not pin the script it is served")
	}
	if js.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("script content type %q", js.Header().Get("Content-Type"))
	}
	body := js.Body.String()
	for _, must := range []string{"window.top !== window", `PURPOSE = "samourai-oidc-login"`, "SignArbitrary({ signer: data.address, data: started.payload, purpose: PURPOSE })", "/v1/authorize/cancel", "1.24.0"} {
		if !strings.Contains(body, must) {
			t.Fatalf("script lacks %q", must)
		}
	}
	for _, never := range []string{"import ", "http://", "https://", "notes", "eval(", "innerHTML"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(never)) {
			t.Fatalf("script holds %q", never)
		}
	}
	if strings.Contains(page, "<style") || strings.Contains(page, " style=") || strings.Contains(page, "<script>") {
		t.Fatal("inline style or script on the page")
	}
}

func TestHostRouting(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	for _, host := range []string{"memba-backend.fly.dev", "memba.club", "wallet-idp.example.evil", "evil.example", ""} {
		r := h.req(http.MethodGet, "/.well-known/openid-configuration", "", "", func(r *http.Request) { r.Host = host })
		if r.Code != http.StatusTeapot || r.Header().Get("Content-Security-Policy") != "" {
			t.Fatalf("host %q: the IdP answered (%d)", host, r.Code)
		}
	}
	for _, host := range []string{testHost, "WALLET-IDP.EXAMPLE", testHost + ".", testHost + ":443"} {
		r := h.req(http.MethodGet, "/.well-known/openid-configuration", "", "", func(r *http.Request) { r.Host = host })
		if r.Code != http.StatusOK {
			t.Fatalf("host %q: %d", host, r.Code)
		}
	}
	// On the issuer host, API paths do not exist.
	before := h.fallback
	if r := h.req(http.MethodPost, "/memba.v1.MultisigService/GetToken", "application/json", "{}"); r.Code != http.StatusNotFound || h.fallback != before {
		t.Fatalf("an API route answered on the issuer host: %d", r.Code)
	}
}

// A dev IdP (loopback issuer) answers loopback clients only: the server
// listens on every interface, and a remote client may send Host: localhost.
func TestLoopbackIssuerAnswersLoopbackClientsOnly(t *testing.T) {
	cfg := testConfig(t)
	cfg.Issuer, cfg.issuerHost = "http://localhost:8090", "localhost:8090"
	h := newHarness(t, cfg, nil)
	at := func(remote string) *httptest.ResponseRecorder {
		return h.req(http.MethodGet, "/.well-known/openid-configuration", "", "", func(r *http.Request) {
			r.Host, r.RemoteAddr = "localhost:8090", remote
		})
	}
	for _, remote := range []string{"203.0.113.5:4000", "[2001:db8::1]:4000", "10.0.0.2:4000"} {
		if r := at(remote); r.Code != http.StatusNotFound || h.fallback != 0 {
			t.Fatalf("remote client %s: %d", remote, r.Code)
		}
	}
	for _, remote := range []string{"127.0.0.1:4000", "127.3.2.1:4000", "[::1]:4000"} {
		if r := at(remote); r.Code != http.StatusOK {
			t.Fatalf("loopback client %s: %d", remote, r.Code)
		}
	}
	// A public issuer answers every client.
	pub := newHarness(t, testConfig(t), nil)
	if r := pub.req(http.MethodGet, "/.well-known/openid-configuration", "", "", func(r *http.Request) { r.RemoteAddr = "203.0.113.5:4000" }); r.Code != http.StatusOK {
		t.Fatalf("public issuer, remote client: %d", r.Code)
	}
}

func TestLoopbackIssuerListenWarning(t *testing.T) {
	dev := Config{Issuer: "http://localhost:8090"}
	for addr, warn := range map[string]bool{":8080": true, "0.0.0.0:8080": true, "[::]:8080": true, "10.0.0.2:8080": true,
		"127.0.0.1:8080": false, "localhost:8080": false, "[::1]:8080": false} {
		if got := LoopbackIssuerListenWarning(dev, addr) != ""; got != warn {
			t.Fatalf("listen %q: warning %v, want %v", addr, got, warn)
		}
	}
	if LoopbackIssuerListenWarning(Config{Issuer: testIssuer}, ":8080") != "" || LoopbackIssuerListenWarning(Config{}, ":8080") != "" {
		t.Fatal("a warning for a public or disabled issuer")
	}
}

func TestDiscovery(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	var d map[string]any
	if err := json.Unmarshal(h.req(http.MethodGet, "/.well-known/openid-configuration", "", "").Body.Bytes(), &d); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{
		"issuer": testIssuer, "authorization_endpoint": testIssuer + "/authorize", "token_endpoint": testIssuer + "/token", "jwks_uri": testIssuer + "/jwks",
	} {
		if d[k] != v {
			t.Fatalf("%s = %v", k, d[k])
		}
	}
	for k, v := range map[string]string{
		"id_token_signing_alg_values_supported": "ES256", "code_challenge_methods_supported": "S256",
		"token_endpoint_auth_methods_supported": "client_secret_basic", "response_types_supported": "code", "subject_types_supported": "public",
	} {
		if list, _ := d[k].([]any); len(list) != 1 || list[0] != v {
			t.Fatalf("%s = %v", k, d[k])
		}
	}
}

// M2-T2: a wrong PKCE verifier is refused, and the code is spent.
func TestTokenWrongVerifier(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	s, code := h.login(newWallet(t), false)
	if r := h.exchange(code, newPKCE(t).verifier); r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatalf("wrong verifier: %d %s", r.Code, r.Body)
	}
	if r := h.exchange(code, s.pkce.verifier); oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatal("a code survived a failed exchange")
	}
}

// M2-T3: a second complete on one request fails.
func TestSecondCompleteFails(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	proof := w.signPayload(t, testChain, s.payload)
	redirectParams(t, h.complete(s, proof))
	if r := h.complete(s, proof); r.Code != http.StatusBadRequest {
		t.Fatalf("second complete: %d", r.Code)
	}
	if h.count(`SELECT COUNT(*) FROM idp_codes`) != 1 || h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 1 {
		t.Fatal("a second complete issued more")
	}
}

// M2-T4: code reuse gives invalid_grant, also when two exchanges race.
func TestCodeSingleUse(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	s, code := h.login(newWallet(t), false)
	if r := h.exchange(code, s.pkce.verifier); r.Code != http.StatusOK {
		t.Fatalf("first exchange: %d %s", r.Code, r.Body)
	}
	if r := h.exchange(code, s.pkce.verifier); r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatalf("reuse: %d %s", r.Code, r.Body)
	}

	s, code = h.login(newWallet(t), false)
	var wg sync.WaitGroup
	var mu sync.Mutex
	ok := 0
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if r := h.exchange(code, s.pkce.verifier); r.Code == http.StatusOK {
				mu.Lock()
				ok++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("%d concurrent exchanges of one code succeeded", ok)
	}
}

func TestTokenRefusals(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	form := func(change func(url.Values)) string {
		f := url.Values{"grant_type": {"authorization_code"}, "code": {"x"}, "redirect_uri": {testRedirect}, "code_verifier": {strings.Repeat("v", 43)}}
		change(f)
		return f.Encode()
	}
	post := func(body string, mutate ...func(*http.Request)) *tokenResult {
		r := h.req(http.MethodPost, "/token", "application/x-www-form-urlencoded", body, mutate...)
		return &tokenResult{code: r.Code, err: oauthErrorOf(t, r), www: r.Header().Get("WWW-Authenticate")}
	}
	// Client authentication.
	for name, m := range map[string]func(*http.Request){
		"no credentials":          func(*http.Request) {},
		"wrong secret":            basicAuth(testClientID, "wrong"),
		"unknown client":          basicAuth("other", testClientSecret),
		"secret not urlencoded":   func(r *http.Request) { r.SetBasicAuth(testClientID, testClientSecret) },
		"bearer":                  func(r *http.Request) { r.Header.Set("Authorization", "Bearer x") },
		"basic, not base64":       func(r *http.Request) { r.Header.Set("Authorization", "Basic !!!") },
		"secret in the body only": func(*http.Request) {},
	} {
		body := form(func(url.Values) {})
		if name == "secret in the body only" {
			body = form(func(f url.Values) { f.Set("client_id", testClientID); f.Set("client_secret", testClientSecret) })
		}
		if r := post(body, m); r.code != http.StatusUnauthorized || r.err != "invalid_client" || !strings.HasPrefix(r.www, "Basic") {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	// Request shape, with valid credentials.
	auth := basicAuth(testClientID, testClientSecret)
	for name, body := range map[string]string{
		"two methods":         form(func(f url.Values) { f.Set("client_secret", testClientSecret) }),
		"another client_id":   form(func(f url.Values) { f.Set("client_id", "other") }),
		"short verifier":      form(func(f url.Values) { f.Set("code_verifier", "short") }),
		"no redirect_uri":     form(func(f url.Values) { f.Del("redirect_uri") }),
		"repeated code":       form(func(f url.Values) { f.Add("code", "y") }),
		"refresh_token grant": form(func(f url.Values) { f.Set("grant_type", "refresh_token") }),
		"unknown code":        form(func(url.Values) {}),
	} {
		r := post(body, auth)
		want := "invalid_request"
		switch name {
		case "refresh_token grant":
			want = "unsupported_grant_type"
		case "unknown code":
			want = "invalid_grant"
		}
		if r.code != http.StatusBadRequest || r.err != want {
			t.Fatalf("%s: %+v, want %s", name, r, want)
		}
	}
	if r := h.req(http.MethodPost, "/token", "application/json", "{}", auth); r.Code != http.StatusBadRequest {
		t.Fatalf("JSON body: %d", r.Code)
	}
	if r := h.req(http.MethodGet, "/token", "", "", auth); r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET /token: %d", r.Code)
	}
}

type tokenResult struct {
	code int
	err  string
	www  string
}

// A code is bound to its client, redirect URI and 60 s.
func TestCodeBindings(t *testing.T) {
	cfg := testConfig(t)
	cfg.Clients = append(cfg.Clients, Client{ClientID: "second", SecretSHA256: secretHash("other secret"), RedirectURIs: []string{testRedirect, testRedirect + "2"}})
	h := newHarness(t, cfg, nil)

	s, code := h.login(newWallet(t), false)
	if r := h.exchange(code, s.pkce.verifier, basicAuth("second", "other secret")); oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatalf("another client redeemed the code: %d", r.Code)
	}

	s, code = h.login(newWallet(t), false)
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {testRedirect + "2"}, "code_verifier": {s.pkce.verifier}}
	if r := h.req(http.MethodPost, "/token", "application/x-www-form-urlencoded", form.Encode(), basicAuth(testClientID, testClientSecret)); oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatalf("another redirect_uri redeemed the code: %d", r.Code)
	}

	s, code = h.login(newWallet(t), false)
	var exp, authTime int64
	if err := h.db.QueryRow(`SELECT expires_at, auth_time FROM idp_codes`).Scan(&exp, &authTime); err != nil || exp-authTime != 60 {
		t.Fatalf("code lifetime %d (%v)", exp-authTime, err)
	}
	h.clock.t = h.clock.t.Add(60 * time.Second)
	if r := h.exchange(code, s.pkce.verifier); oauthErrorOf(t, r) != "invalid_grant" {
		t.Fatalf("an expired code was redeemed: %d", r.Code)
	}
}

// M2-T5: the direct login's memo signature is no IdP proof.
func TestCompleteRefusesOldMemoProof(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, false)
	nonce := []byte(strings.Repeat("n", 32))
	memo, err := auth.LoginChallengeSignBytes(auth.DefaultLoginDomain, testChain, w.address, nonce)
	if err != nil {
		t.Fatal(err)
	}
	if r := h.complete(s, w.proof(t, memo)); r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != "invalid_proof" {
		t.Fatalf("memo proof: %d %s", r.Code, r.Body)
	}
}

// A Notes unlock proof ({signer, data}, no origin, no purpose) never logs in;
// nothing is consumed and the real signature still works afterwards.
func TestCompleteRefusesNotesProof(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	notes := auth.MakeADR36SignDoc([]byte("Memba Notes unlock v1\nOrigin: https://memba.club\nSigning this lets the holder decrypt your private Memba notes. Never sign it on another site."), w.address, testChain)
	asPayload := auth.MakeADR36SignDoc([]byte(s.payload), w.address, testChain)
	for _, doc := range [][]byte{notes, asPayload} {
		if r := h.complete(s, w.proof(t, doc)); r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != "invalid_proof" {
			t.Fatalf("Notes-style proof: %d %s", r.Code, r.Body)
		}
	}
	if h.count(`SELECT COUNT(*) FROM adena_used_nonces`) != 0 || h.count(`SELECT COUNT(*) FROM idp_codes`) != 0 {
		t.Fatal("a refused proof consumed the nonce or issued a code")
	}
	redirectParams(t, h.complete(s, w.signPayload(t, testChain, s.payload)))
}

func TestCompleteRefusesOtherProofs(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	other := newWallet(t)
	s := h.start(w, false)
	sign := func(signer wallet, d auth.SignedData) json.RawMessage {
		doc, err := auth.SignDataPayload(d)
		if err != nil {
			t.Fatal(err)
		}
		return signer.proof(t, doc)
	}
	base := auth.SignedData{ChainID: testChain, Origin: testIssuer, Purpose: Purpose, Signer: w.address, Data: s.payload}
	with := func(change func(*auth.SignedData)) auth.SignedData { d := base; change(&d); return d }
	cases := map[string]json.RawMessage{
		"another wallet signs the payload":  sign(other, with(func(d *auth.SignedData) { d.Signer = other.address })),
		"another origin":                    sign(w, with(func(d *auth.SignedData) { d.Origin = "https://memba.club" })),
		"another purpose":                   sign(w, with(func(d *auth.SignedData) { d.Purpose = "auth/SignIn" })),
		"another chain":                     sign(w, with(func(d *auth.SignedData) { d.ChainID = "test12" })),
		"other data":                        sign(w, with(func(d *auth.SignedData) { d.Data = strings.Replace(s.payload, "operation=login", "operation=link", 1) })),
		"payload with a trailing line feed": sign(w, with(func(d *auth.SignedData) { d.Data = s.payload + "\n" })),
		"not a proof":                       json.RawMessage(`{"signed":{}}`),
		"null":                              json.RawMessage(`null`),
	}
	for name, proof := range cases {
		if r := h.complete(s, proof); r.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	if h.count(`SELECT COUNT(*) FROM adena_used_nonces`) != 0 {
		t.Fatal("a refused proof consumed the nonce")
	}
}

// M2-T6: a chain outside MEMBA_ACCEPTED_CHAIN_IDS (or an EVM chain) is refused
// at start.
func TestStartRefusesChains(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	p := newPKCE(t)
	for _, chain := range []string{"test12", "eip155:1", "", "gnoland-1\norigin=https://evil.example", "GNOLAND-1"} {
		r := h.postJSON("/v1/authorize/start", startRequest{Query: authorizeQuery(p, false).Encode(), Address: w.address, ChainID: chain})
		if r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != errChainRefused {
			t.Fatalf("chain %q: %d %s", chain, r.Code, r.Body)
		}
	}
	// Change the last checksum character to a different one: the random
	// address ends with "q" one time in 32, so a fixed replacement would leave
	// it valid.
	last := "q"
	if strings.HasSuffix(w.address, last) {
		last = "p"
	}
	badChecksum := w.address[:len(w.address)-1] + last
	for _, addr := range []string{"", strings.ToUpper(w.address), w.address + "\nx", "cosmos1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf5", badChecksum} {
		r := h.postJSON("/v1/authorize/start", startRequest{Query: authorizeQuery(p, false).Encode(), Address: addr, ChainID: testChain})
		if r.Code != http.StatusBadRequest {
			t.Fatalf("address %q: %d", addr, r.Code)
		}
	}
	if h.count(`SELECT COUNT(*) FROM idp_auth_requests`) != 0 {
		t.Fatal("a refused start stored a request")
	}
}

func TestStartRequestShape(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	q := authorizeQuery(newPKCE(t), false).Encode()
	body, _ := json.Marshal(startRequest{Query: q, Address: w.address, ChainID: testChain})
	for name, r := range map[string]statusOnly{
		"form content type": {h.req(http.MethodPost, "/v1/authorize/start", "application/x-www-form-urlencoded", string(body)).Code},
		"text/plain":        {h.req(http.MethodPost, "/v1/authorize/start", "text/plain", string(body)).Code},
		"unknown field":     {h.req(http.MethodPost, "/v1/authorize/start", "application/json", `{"query":"","address":"","chain_id":"","x":1}`).Code},
		"trailing data":     {h.req(http.MethodPost, "/v1/authorize/start", "application/json", string(body)+"{}").Code},
		"GET":               {h.req(http.MethodGet, "/v1/authorize/start", "", "").Code},
		"too large":         {h.req(http.MethodPost, "/v1/authorize/start", "application/json", `{"query":"`+strings.Repeat("a", 20<<10)+`"}`).Code},
	} {
		if r.code < 400 {
			t.Fatalf("%s accepted: %d", name, r.code)
		}
	}
}

type statusOnly struct{ code int }

func TestCookieBinding(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	other := h.start(w, true)
	proof := w.signPayload(t, testChain, s.payload)

	for name, m := range map[string][]func(*http.Request){
		"no cookie":                          {},
		"another attempt's cookie":           {withCookie(s.id, other.cookie)},
		"another attempt's cookie, own name": {withCookie(other.id, other.cookie)},
		"own cookie under another name":      {withCookie(other.id, s.cookie)},
		"a forged cookie":                    {withCookie(s.id, strings.Repeat("A", 43))},
		"a malformed cookie":                 {withCookie(s.id, "x")},
	} {
		if r := h.postJSON("/v1/authorize/complete", completeRequest{RequestID: s.id, Proof: proof}, m...); r.Code != http.StatusBadRequest {
			t.Fatalf("complete with %s: %d", name, r.Code)
		}
		if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, m...); r.Code != http.StatusBadRequest {
			t.Fatalf("cancel with %s: %d", name, r.Code)
		}
	}
	if h.count(`SELECT COUNT(*) FROM adena_used_nonces`) != 0 {
		t.Fatal("a cookie mismatch consumed the nonce")
	}
	redirectParams(t, h.complete(s, proof))
}

// Two attempts started in two tabs of one browser each keep their own
// cookie: the browser sends both, and each attempt completes.
func TestTwoTabs(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	first := h.start(w, true)
	second := h.start(w, true)
	both := []func(*http.Request){withCookie(first.id, first.cookie), withCookie(second.id, second.cookie)}
	for _, s := range []started{second, first} {
		proof := w.signPayload(t, testChain, s.payload)
		r := h.postJSON("/v1/authorize/complete", completeRequest{RequestID: s.id, Proof: proof}, both...)
		if r.Code != http.StatusOK {
			t.Fatalf("complete %s: %d %s", s.id, r.Code, r.Body)
		}
		redirectParams(t, r)
	}
}

// A finished attempt expires its own cookie, on complete and on cancel, so a
// browser does not carry one cookie per past attempt.
func TestTxCookieClearedWhenDone(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	cleared := func(r *httptest.ResponseRecorder, id string) bool {
		for _, c := range r.Result().Cookies() {
			if c.Name == txCookieName(id) && c.MaxAge < 0 && c.Value == "" && c.Path == "/" && c.Secure && c.HttpOnly {
				return true
			}
		}
		return false
	}
	done := h.start(w, true)
	if r := h.complete(done, w.signPayload(t, testChain, done.payload)); r.Code != http.StatusOK || !cleared(r, done.id) {
		t.Fatalf("complete: %d, cookie cleared %v", r.Code, cleared(r, done.id))
	}
	canceled := h.start(w, true)
	if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: canceled.id}, withCookie(canceled.id, canceled.cookie)); r.Code != http.StatusOK || !cleared(r, canceled.id) {
		t.Fatalf("cancel: %d, cookie cleared %v", r.Code, cleared(r, canceled.id))
	}
	refused := h.start(w, true)
	if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: refused.id}); r.Code != http.StatusBadRequest || len(r.Result().Cookies()) != 0 {
		t.Fatalf("a refused cancel touched cookies: %d", r.Code)
	}
}

// prompt=none cannot be met (every login needs a signature): a valid request
// is sent back to its redirect URI with login_required and its state; an
// invalid one still gets the error page, never a redirect.
func TestPromptNone(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	q := authorizeQuery(newPKCE(t), true)
	q.Set("prompt", "none")
	r := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", "")
	if r.Code != http.StatusFound {
		t.Fatalf("prompt=none: %d", r.Code)
	}
	loc, err := url.Parse(r.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(r.Header().Get("Location"), testRedirect+"?") {
		t.Fatalf("Location %q", r.Header().Get("Location"))
	}
	if loc.Query().Get("error") != "login_required" || loc.Query().Get("state") != q.Get("state") || loc.Query().Get("code") != "" {
		t.Fatalf("Location query %v", loc.Query())
	}
	q.Set("prompt", "none login")
	if r := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", ""); r.Code != http.StatusFound || !strings.Contains(r.Header().Get("Location"), "error=invalid_request") {
		t.Fatalf("prompt=none login: %d %q", r.Code, r.Header().Get("Location"))
	}
	q.Set("prompt", "login")
	if r := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", ""); r.Code != http.StatusOK {
		t.Fatalf("prompt=login: %d", r.Code)
	}
	q.Set("prompt", "none")
	q.Set("redirect_uri", "https://evil.example/cb")
	if r := h.req(http.MethodGet, "/authorize?"+q.Encode(), "", ""); r.Code != http.StatusBadRequest || r.Header().Get("Location") != "" {
		t.Fatalf("prompt=none with a bad redirect URI: %d %q", r.Code, r.Header().Get("Location"))
	}
}

// A request expires 120 s after start: complete is refused from expires_at on
// (nothing consumed); cancel still sends access_denied.
func TestExpiredRequest(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	proof := w.signPayload(t, testChain, s.payload)

	h.clock.t = h.clock.t.Add(120 * time.Second)
	if r := h.complete(s, proof); r.Code != http.StatusBadRequest || oauthErrorOf(t, r) != errRequestExpired {
		t.Fatalf("complete at expires_at: %d %s", r.Code, r.Body)
	}
	if h.count(`SELECT COUNT(*) FROM adena_used_nonces`)+h.count(`SELECT COUNT(*) FROM idp_codes`)+h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 {
		t.Fatal("an expired request consumed a nonce or issued something")
	}
	params := redirectParams(t, h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)))
	if params.Get("error") != "access_denied" || params.Get("state") != testState {
		t.Fatalf("cancel after expiry: %v", params)
	}

	// One second before expires_at the same flow passes.
	s = h.start(w, false)
	h.clock.t = h.clock.t.Add(119 * time.Second)
	redirectParams(t, h.complete(s, w.signPayload(t, testChain, s.payload)))
}

// Each client network (IPv4 /32, IPv6 /64, as the rate limiter sees the
// client) holds at most maxStartedPerNetwork live started attempts; the
// global cap counts live attempts only, not those in their cancel grace. The
// network is stored as a keyed hash, never as an address.
func TestStartPerNetworkQuota(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	from := func(addr string) func(*http.Request) { return func(r *http.Request) { r.RemoteAddr = addr } }
	start := func(addr string) *httptest.ResponseRecorder {
		t.Helper()
		body := startRequest{Query: authorizeQuery(newPKCE(t), false).Encode(), Address: w.address, ChainID: testChain}
		return h.postJSON("/v1/authorize/start", body, from(addr))
	}
	for i := range maxStartedPerNetwork {
		if r := start(fmt.Sprintf("[2001:db8:1:2::%x]:443", i+1)); r.Code != http.StatusOK {
			t.Fatalf("start %d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := start("[2001:db8:1:2:ffff::1]:443"); r.Code != http.StatusTooManyRequests || oauthErrorOf(t, r) != "rate_limited" {
		t.Fatalf("start past the quota of a /64: %d %s", r.Code, r.Body)
	}
	if r := start("[2001:db8:1:3::1]:443"); r.Code != http.StatusOK {
		t.Fatalf("another /64: %d %s", r.Code, r.Body)
	}
	for i := range maxStartedPerNetwork {
		if r := start("198.51.100.7:1000"); r.Code != http.StatusOK {
			t.Fatalf("IPv4 start %d: %d %s", i, r.Code, r.Body)
		}
	}
	if r := start("198.51.100.7:1001"); r.Code != http.StatusTooManyRequests {
		t.Fatalf("IPv4 past the quota: %d %s", r.Code, r.Body)
	}
	if r := start("198.51.100.8:1000"); r.Code != http.StatusOK {
		t.Fatalf("another IPv4 address: %d %s", r.Code, r.Body)
	}
	var nets []string
	rows, err := h.db.Query(`SELECT DISTINCT client_net FROM idp_auth_requests`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == "" || strings.Contains(n, "2001") || strings.Contains(n, "198.51") {
			t.Fatalf("client network stored as %q", n)
		}
		nets = append(nets, n)
	}
	if err := rows.Err(); err != nil || len(nets) != 4 {
		t.Fatalf("%d distinct networks, want 4 (%v)", len(nets), err)
	}

	// A cancelled attempt frees its slot; so does expiry.
	var id string
	if err := h.db.QueryRow(`SELECT id FROM idp_auth_requests WHERE status = 'started' AND client_net =
		(SELECT client_net FROM idp_auth_requests GROUP BY client_net HAVING COUNT(*) = ? LIMIT 1) LIMIT 1`, maxStartedPerNetwork).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE idp_auth_requests SET status = 'aborted' WHERE id = ?`, id); err != nil {
		t.Fatal(err)
	}
	h.clock.t = h.clock.t.Add(RequestLifetime)
	if r := start("198.51.100.7:1002"); r.Code != http.StatusOK {
		t.Fatalf("after expiry: %d %s", r.Code, r.Body)
	}

	// Attempts in their cancel grace do not count against the global cap.
	now := h.clock.t.Unix()
	if _, err := h.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO idp_auth_requests (id, client_id, redirect_uri, state, oidc_nonce, code_challenge, scopes,
			cookie_hash, address, chain_id, payload, payload_nonce, status, created_at, expires_at, client_net)
		SELECT 'g' || i, 'c', 'r', 's', 'n', 'cc', 'sc', 'h', 'a', 'ch', 'p', 'gn' || i, 'aborted', ?, ?, 'x' FROM n`,
		maxAuthRequests, now-200, now-80); err != nil {
		t.Fatal(err)
	}
	if r := start("198.51.100.9:1000"); r.Code != http.StatusOK {
		t.Fatalf("expired attempts in their grace filled the cap: %d %s", r.Code, r.Body)
	}
}

// A store failure in complete is a server_error, never invalid_proof (which
// tells the user to update Adena), and spends nothing: the payload nonce is
// consumed in the transaction that issues the code, so the same signature
// completes once the store is back.
func TestCompleteStoreFailures(t *testing.T) {
	for name, table := range map[string]string{"nonce store": "adena_used_nonces", "code store": "idp_codes"} {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, testConfig(t), nil)
			w := newWallet(t)
			s := h.start(w, true)
			proof := w.signPayload(t, testChain, s.payload)
			if _, err := h.db.Exec(`CREATE TRIGGER fail_store BEFORE INSERT ON ` + table + ` BEGIN SELECT RAISE(FAIL, 'disk I/O error'); END`); err != nil {
				t.Fatal(err)
			}
			if r := h.complete(s, proof); r.Code != http.StatusInternalServerError || oauthErrorOf(t, r) != errServer {
				t.Fatalf("complete with a failing %s: %d %s", table, r.Code, r.Body)
			}
			if h.count(`SELECT COUNT(*) FROM adena_used_nonces`)+h.count(`SELECT COUNT(*) FROM idp_codes`)+h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 0 ||
				h.count(`SELECT COUNT(*) FROM idp_auth_requests WHERE id = ? AND status = 'started'`, s.id) != 1 {
				t.Fatal("a failed complete spent the nonce or changed the attempt")
			}
			if _, err := h.db.Exec(`DROP TRIGGER fail_store`); err != nil {
				t.Fatal(err)
			}
			params := redirectParams(t, h.complete(s, proof))
			if params.Get("code") == "" || h.count(`SELECT COUNT(*) FROM adena_used_nonces`) != 1 {
				t.Fatalf("retry after the store is back: %v", params)
			}
			if r := h.complete(s, proof); oauthErrorOf(t, r) != errRequestFinished {
				t.Fatalf("replay: %d %s", r.Code, r.Body)
			}
		})
	}
}

// start is unauthenticated and stores up to ~9 KB per attempt: it deletes
// expired attempts (past CancelGrace) and codes itself, a bounded batch at a
// time, and refuses new attempts once maxAuthRequests are stored.
func TestStartBoundsStoredAttempts(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	now := h.clock.t.Unix()
	if _, err := h.db.Exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO idp_auth_requests (id, client_id, redirect_uri, state, oidc_nonce, code_challenge, scopes,
			cookie_hash, address, chain_id, payload, payload_nonce, status, created_at, expires_at, client_net)
		SELECT 'r' || i, 'c', 'r', 's', 'n', 'cc', 'sc', 'h', 'a', 'ch', 'p', 'pn' || i, 'started', ?, ?, 'n' || i FROM n`,
		maxAuthRequests, now, now+120); err != nil {
		t.Fatal(err)
	}
	p := newPKCE(t)
	startBody := startRequest{Query: authorizeQuery(p, false).Encode(), Address: w.address, ChainID: testChain}
	r := h.postJSON("/v1/authorize/start", startBody)
	if r.Code != http.StatusServiceUnavailable || oauthErrorOf(t, r) != "temporarily_unavailable" {
		t.Fatalf("start at the cap: %d %s", r.Code, r.Body)
	}
	if n := h.count(`SELECT COUNT(*) FROM idp_auth_requests`); n != maxAuthRequests {
		t.Fatalf("%d attempts stored, want %d", n, maxAuthRequests)
	}

	// Attempts past the grace and expired codes go on the next start; an
	// attempt expired within the grace and a live code stay.
	graceCutoff := now - int64(CancelGrace/time.Second)
	if _, err := h.db.Exec(`UPDATE idp_auth_requests SET expires_at = ? WHERE CAST(substr(id, 2) AS INTEGER) <= ?`,
		graceCutoff-1, 2*startPruneBatch); err != nil {
		t.Fatal(err)
	}
	if _, err := h.db.Exec(`UPDATE idp_auth_requests SET expires_at = ? WHERE id = 'r9999'`, now-1); err != nil {
		t.Fatal(err)
	}
	for i, exp := range []int64{now - 1, now - 1000, now + 60} {
		if _, err := h.db.Exec(`INSERT INTO idp_codes (code_hash, request_id, client_id, redirect_uri, code_challenge,
			oidc_nonce, sub, address, chain_id, auth_time, expires_at) VALUES (?, 'r', 'c', 'r', 'cc', 'n', 's', 'a', 'ch', ?, ?)`,
			fmt.Sprint("code", i), now, exp); err != nil {
			t.Fatal(err)
		}
	}
	h.start(w, false)
	if n := h.count(`SELECT COUNT(*) FROM idp_auth_requests WHERE expires_at < ?`, graceCutoff); n != startPruneBatch {
		t.Fatalf("%d attempts past the grace left, want %d (one batch deleted)", n, startPruneBatch)
	}
	if h.count(`SELECT COUNT(*) FROM idp_auth_requests WHERE id = 'r9999'`) != 1 {
		t.Fatal("start deleted an attempt still within the grace")
	}
	if n := h.count(`SELECT COUNT(*) FROM idp_codes`); n != 1 || h.count(`SELECT COUNT(*) FROM idp_codes WHERE code_hash = 'code2'`) != 1 {
		t.Fatalf("%d codes left, want the live one", n)
	}
}

// The page cancels on its own timer, started when start answers, and after an
// expired_request from complete: both reach the IdP after expires_at. The
// transaction cookie and the row outlive the attempt by CancelGrace, so that
// cancel still finds them (even across a prune) and Keycloak gets
// access_denied.
func TestCancelAfterExpiry(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	var maxAge int
	for _, c := range s.resp.Result().Cookies() {
		if c.Name == txCookieName(s.id) {
			maxAge = c.MaxAge
		}
	}
	if want := int((RequestLifetime + CancelGrace) / time.Second); maxAge != want {
		t.Fatalf("cookie Max-Age %d, want %d", maxAge, want)
	}

	// The page's timer fires late; a prune ran meanwhile.
	h.clock.t = h.clock.t.Add(RequestLifetime + 30*time.Second)
	if err := h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	params := redirectParams(t, h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)))
	if params.Get("error") != "access_denied" || params.Get("state") != testState {
		t.Fatalf("timeout cancel: %v", params)
	}

	// complete answers expired_request, then the page cancels.
	s = h.start(w, false)
	proof := w.signPayload(t, testChain, s.payload)
	h.clock.t = h.clock.t.Add(RequestLifetime + time.Second)
	if r := h.complete(s, proof); oauthErrorOf(t, r) != errRequestExpired {
		t.Fatalf("complete after expiry: %d %s", r.Code, r.Body)
	}
	if err := h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)); r.Code != http.StatusOK {
		t.Fatalf("cancel after expired_request: %d %s", r.Code, r.Body)
	}

	// Past the grace the prune deletes the attempt.
	h.clock.t = h.clock.t.Add(CancelGrace)
	if err := h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := h.count(`SELECT COUNT(*) FROM idp_auth_requests`); n != 0 {
		t.Fatalf("%d attempts left past the grace", n)
	}
}

// Cancel marks the attempt aborted, returns access_denied with the state, and
// leaves no code and no pending memba session; complete is refused after it.
func TestCancel(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	s := h.start(w, true)
	params := redirectParams(t, h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)))
	if params.Get("error") != "access_denied" || params.Get("state") != testState || params.Has("code") {
		t.Fatalf("cancel params %v", params)
	}
	if h.count(`SELECT COUNT(*) FROM idp_auth_requests WHERE id = ? AND status = 'aborted'`, s.id) != 1 {
		t.Fatal("request not aborted")
	}
	if r := h.complete(s, w.signPayload(t, testChain, s.payload)); r.Code != http.StatusBadRequest {
		t.Fatalf("complete after cancel: %d", r.Code)
	}
	if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)); r.Code != http.StatusBadRequest {
		t.Fatalf("second cancel: %d", r.Code)
	}
	if h.count(`SELECT COUNT(*) FROM idp_pending_sessions`)+h.count(`SELECT COUNT(*) FROM idp_codes`)+h.count(`SELECT COUNT(*) FROM adena_used_nonces`) != 0 {
		t.Fatal("cancel left a code, a pending session or a used nonce")
	}

	// A signed attempt cannot be cancelled into access_denied.
	s, _ = h.login(w, true)
	if r := h.postJSON("/v1/authorize/cancel", cancelRequest{RequestID: s.id}, withCookie(s.id, s.cookie)); r.Code != http.StatusBadRequest {
		t.Fatalf("cancel after complete: %d", r.Code)
	}
}

func TestPrune(t *testing.T) {
	h := newHarness(t, testConfig(t), nil)
	w := newWallet(t)
	h.login(w, true) // request, code, pending session at t0
	h.clock.t = h.clock.t.Add(time.Hour)
	fresh, _ := h.login(w, true) // the same at t0 + 1 h
	h.start(w, false)            // a started request at t0 + 1 h
	if err := h.srv.Prune(context.Background()); err != nil {
		t.Fatal(err)
	}
	if n := h.count(`SELECT COUNT(*) FROM idp_auth_requests`); n != 2 {
		t.Fatalf("%d auth requests left, want 2", n)
	}
	if h.count(`SELECT COUNT(*) FROM idp_codes`) != 1 || h.count(`SELECT COUNT(*) FROM idp_pending_sessions WHERE broker_tx_id = ?`, fresh.id) != 1 ||
		h.count(`SELECT COUNT(*) FROM idp_pending_sessions`) != 1 {
		t.Fatal("prune deleted a live row or kept an expired one")
	}
}

// Previous keys are served beside the active one, so a token signed before a
// rotation still verifies; a kid the JWKS does not hold verifies nothing.
func TestKeyRotation(t *testing.T) {
	cfg := testConfig(t)
	old := cfg.SigningKey
	h := newHarness(t, cfg, nil)
	s, code := h.login(newWallet(t), false)
	var before tokenResponse
	if err := json.Unmarshal(h.exchange(code, s.pkce.verifier).Body.Bytes(), &before); err != nil {
		t.Fatal(err)
	}

	rotated := cfg
	rotated.SigningKey = testSigningKey(t)
	rotated.KID = "idp-2027-01"
	rotated.PreviousKeys = []jose.JSONWebKey{{Key: &old.PublicKey, KeyID: testKID, Algorithm: "ES256", Use: "sig"}}
	h2 := newHarness(t, rotated, nil)

	var set jose.JSONWebKeySet
	if err := json.Unmarshal(h2.req(http.MethodGet, "/jwks", "", "").Body.Bytes(), &set); err != nil {
		t.Fatal(err)
	}
	if len(set.Keys) != 2 || set.Keys[0].KeyID != "idp-2027-01" || set.Keys[1].KeyID != testKID {
		t.Fatalf("JWKS %+v", set.Keys)
	}
	for _, k := range set.Keys {
		if !k.IsPublic() || k.Algorithm != "ES256" || k.Use != "sig" {
			t.Fatalf("JWKS key %+v", k)
		}
	}
	h2.verifyIDToken(before.IDToken) // signed with the previous key

	s, code = h2.login(newWallet(t), false)
	var after tokenResponse
	if err := json.Unmarshal(h2.exchange(code, s.pkce.verifier).Body.Bytes(), &after); err != nil {
		t.Fatal(err)
	}
	_, header := h2.verifyIDToken(after.IDToken)
	if header.KeyID != "idp-2027-01" {
		t.Fatalf("new token kid %q", header.KeyID)
	}
	if len(set.Key("unknown-kid")) != 0 {
		t.Fatal("an unknown kid has a key")
	}
	// The first server's JWKS does not hold the new kid.
	var first jose.JSONWebKeySet
	_ = json.Unmarshal(h.req(http.MethodGet, "/jwks", "", "").Body.Bytes(), &first)
	if len(first.Key("idp-2027-01")) != 0 || len(first.Keys) != 1 {
		t.Fatal("JWKS serves a key it was not given")
	}
}
