package idp

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
	"github.com/samouraiworld/memba/backend/internal/service"
)

func clientsJSON(t *testing.T, redirect string) string {
	t.Helper()
	b, err := json.Marshal([]Client{{ClientID: testClientID, SecretSHA256: secretHash(testClientSecret), RedirectURIs: []string{redirect}}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// prodEnv is a complete production IdP configuration.
func prodEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"FLY_APP_NAME":        "memba-backend",
		"CORS_ORIGINS":        "https://memba.club,https://www.memba.club",
		"MEMBA_LOGIN_DOMAINS": "memba.club",
		IssuerEnv:             testIssuer,
		SigningKeyEnv:         pemBase64(t, testSigningKey(t)),
		KIDEnv:                testKID,
		ClientsEnv:            clientsJSON(t, testRedirect),
		SubjectSecretEnv:      base64.StdEncoding.EncodeToString([]byte(strings.Repeat("s", 32))),
		KeycloakIssuerEnv:     "https://auth.example/realms/samourai-app",
		KeycloakClientIDEnv:   "memba-web",
	}
}

func with(base map[string]string, over map[string]string) func(string) string {
	m := maps.Clone(base)
	maps.Copy(m, over)
	return envOf(m)
}

func TestProductionConfigErrors(t *testing.T) {
	base := prodEnv(t)
	if errs := ProductionConfigErrors(envOf(base)); len(errs) != 0 {
		t.Fatalf("complete config: %v", errs)
	}
	if errs := ProductionConfigErrors(envOf(map[string]string{"FLY_APP_NAME": "memba-backend"})); errs != nil {
		t.Fatalf("disabled IdP: %v", errs)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		over map[string]string
		want string
	}{
		"non-https issuer":             {map[string]string{IssuerEnv: "http://wallet-idp.example"}, "must be https"},
		"issuer with a path":           {map[string]string{IssuerEnv: testIssuer + "/idp"}, IssuerEnv},
		"issuer with a slash":          {map[string]string{IssuerEnv: testIssuer + "/"}, IssuerEnv},
		"key not P-256":                {map[string]string{SigningKeyEnv: pemBase64(t, p384)}, "P-256"},
		"key not base64":               {map[string]string{SigningKeyEnv: "-----BEGIN PRIVATE KEY-----"}, SigningKeyEnv},
		"no key":                       {map[string]string{SigningKeyEnv: ""}, SigningKeyEnv},
		"empty kid":                    {map[string]string{KIDEnv: ""}, KIDEnv},
		"kid with a space":             {map[string]string{KIDEnv: "a b"}, KIDEnv},
		"no client":                    {map[string]string{ClientsEnv: "[]"}, "at least one client"},
		"clients not JSON":             {map[string]string{ClientsEnv: ""}, ClientsEnv},
		"non-https redirect URI":       {map[string]string{ClientsEnv: clientsJSON(t, "http://auth.example/cb")}, "redirect URI"},
		"redirect URI with fragment":   {map[string]string{ClientsEnv: clientsJSON(t, testRedirect+"#x")}, "redirect URI"},
		"secret hash not hex":          {map[string]string{ClientsEnv: `[{"client_id":"a","secret_sha256":"xyz","redirect_uris":["` + testRedirect + `"]}]`}, "secret_sha256"},
		"unknown client field":         {map[string]string{ClientsEnv: `[{"client_id":"a","secret":"x","redirect_uris":["` + testRedirect + `"]}]`}, ClientsEnv},
		"subject secret of 31 bytes":   {map[string]string{SubjectSecretEnv: base64.StdEncoding.EncodeToString(make([]byte, 31))}, SubjectSecretEnv},
		"no subject secret":            {map[string]string{SubjectSecretEnv: ""}, SubjectSecretEnv},
		"no Keycloak issuer":           {map[string]string{KeycloakIssuerEnv: ""}, KeycloakIssuerEnv},
		"http Keycloak issuer":         {map[string]string{KeycloakIssuerEnv: "http://auth.example/realms/x"}, KeycloakIssuerEnv},
		"no Keycloak client id":        {map[string]string{KeycloakClientIDEnv: ""}, KeycloakClientIDEnv},
		"Keycloak issuer with a slash": {map[string]string{KeycloakIssuerEnv: "https://auth.example/realms/samourai-app/"}, KeycloakIssuerEnv},
		"Keycloak issuer with a query": {map[string]string{KeycloakIssuerEnv: "https://auth.example/realms/samourai-app?x=1"}, KeycloakIssuerEnv},
		"Keycloak issuer with user":    {map[string]string{KeycloakIssuerEnv: "https://u@auth.example/realms/samourai-app"}, KeycloakIssuerEnv},
		"Keycloak issuer on IdP host":  {map[string]string{KeycloakIssuerEnv: testIssuer + "/realms/samourai-app"}, "IdP issuer host"},
		"Keycloak client id malformed": {map[string]string{KeycloakClientIDEnv: "memba web"}, KeycloakClientIDEnv},
		"issuer host is a CORS host":   {map[string]string{IssuerEnv: "https://memba.club"}, "API or CORS host"},
		"issuer host is the Fly app":   {map[string]string{IssuerEnv: "https://memba-backend.fly.dev"}, "API or CORS host"},
		"issuer host is a login domain": {map[string]string{
			IssuerEnv: "https://login.memba.club", "MEMBA_LOGIN_DOMAINS": "memba.club,login.memba.club",
		}, "API or CORS host"},
		"issuer host is a login domain in another form": {map[string]string{
			IssuerEnv: "https://login.memba.club", "MEMBA_LOGIN_DOMAINS": "LOGIN.memba.club.:443",
		}, "API or CORS host"},
		"issuer host is a CORS host on another port": {map[string]string{
			IssuerEnv: "https://login.memba.club", "CORS_ORIGINS": "https://memba.club,https://login.memba.club:8443",
		}, "API or CORS host"},
		"issuer on another port of a login domain": {map[string]string{
			IssuerEnv: "https://login.memba.club:8443", "MEMBA_LOGIN_DOMAINS": "login.memba.club",
		}, "API or CORS host"},
		"Keycloak issuer on IdP host, default port": {map[string]string{KeycloakIssuerEnv: "https://wallet-idp.example:443/realms/samourai-app"}, "IdP issuer host"},
		"Keycloak issuer on IdP host, other port":   {map[string]string{KeycloakIssuerEnv: "https://wallet-idp.example:8443/realms/samourai-app"}, "IdP issuer host"},
		"Keycloak issuer on IdP host, trailing dot": {map[string]string{KeycloakIssuerEnv: "https://wallet-idp.example./realms/samourai-app"}, "IdP issuer host"},
		"issuer host is the default login domain": {map[string]string{
			IssuerEnv: "https://memba.club", "CORS_ORIGINS": "https://app.example", "MEMBA_LOGIN_DOMAINS": "",
		}, "API or CORS host"},
		"redirect URI on the issuer host": {map[string]string{
			ClientsEnv: clientsJSON(t, testIssuer+":8443/realms/samourai-app/broker/adena/endpoint"),
		}, "redirect URI"},
		"issuer host is a CORS origin with its default port": {map[string]string{
			IssuerEnv: "https://login.memba.club", "CORS_ORIGINS": "https://memba.club,https://login.memba.club:443",
		}, "API or CORS host"},
		"previous key with a private part": {map[string]string{PreviousKeysEnv: privateJWKs(t)}, PreviousKeysEnv},
		"previous key reusing the kid":     {map[string]string{PreviousKeysEnv: publicJWKs(t, testKID)}, PreviousKeysEnv},
		"previous keys not JSON":           {map[string]string{PreviousKeysEnv: "{"}, PreviousKeysEnv},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			errs := ProductionConfigErrors(with(base, c.over))
			if len(errs) == 0 || !strings.Contains(strings.Join(errs, "\n"), c.want) {
				t.Fatalf("want an error naming %q, got %v", c.want, errs)
			}
			if _, err := ConfigFromEnv(with(base, c.over)); err == nil {
				t.Fatal("ConfigFromEnv accepted it in production")
			}
		})
	}
}

// normalizeHost writes one host in one form, IPv6 included: a Host header
// with the default port, upper case or a trailing dot still matches the
// issuer host, and an IPv6 host keeps its brackets.
func TestNormalizeHost(t *testing.T) {
	cases := []struct{ host, origin, want string }{
		{"wallet-idp.example", "https://wallet-idp.example", "wallet-idp.example"},
		{"Wallet-IdP.example.:443", "https://wallet-idp.example", "wallet-idp.example"},
		{"wallet-idp.example:8443", "https://wallet-idp.example", "wallet-idp.example:8443"},
		{"wallet-idp.example:80", "https://wallet-idp.example", "wallet-idp.example:80"},
		{"localhost:80", "http://localhost", "localhost"},
		{"[::1]:8090", "http://[::1]:8090", "[::1]:8090"},
		{"[::1]:80", "http://[::1]", "[::1]"},
		{"[::1]", "http://[::1]", "[::1]"},
		{"[2001:DB8::1]:443", "https://[2001:db8::1]", "[2001:db8::1]"},
	}
	for _, c := range cases {
		if got := normalizeHost(c.host, c.origin); got != c.want {
			t.Errorf("normalizeHost(%q, %q) = %q, want %q", c.host, c.origin, got, c.want)
		}
	}
	s := &Server{cfg: Config{Issuer: "http://[::1]:8090", issuerHost: normalizeHost("[::1]:8090", "http://[::1]:8090")}}
	if !s.isIssuerHost("[::1]:8090") {
		t.Fatal("an IPv6 issuer does not match its own Host header")
	}
}

func privateJWKs(t *testing.T) string {
	t.Helper()
	b, err := json.Marshal([]jose.JSONWebKey{{Key: testSigningKey(t), KeyID: "old"}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func publicJWKs(t *testing.T, kid string) string {
	t.Helper()
	b, err := json.Marshal([]jose.JSONWebKey{{Key: &testSigningKey(t).PublicKey, KeyID: kid, Algorithm: "ES256", Use: "sig"}})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestConfigFromEnv(t *testing.T) {
	if cfg, err := ConfigFromEnv(envOf(nil)); err != nil || cfg.Enabled() {
		t.Fatalf("empty issuer: %v %v", cfg.Enabled(), err)
	}

	base := prodEnv(t)
	base[PreviousKeysEnv] = publicJWKs(t, "idp-2026-11")
	cfg, err := ConfigFromEnv(envOf(base))
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled() || cfg.Issuer != testIssuer || cfg.issuerHost != testHost || cfg.KID != testKID ||
		len(cfg.PreviousKeys) != 1 || cfg.PreviousKeys[0].KeyID != "idp-2026-11" || len(cfg.SubjectSecret) != 32 {
		t.Fatalf("config %+v", cfg)
	}

	// Off Fly, a local issuer and redirect may be http (a local Keycloak), and
	// the Keycloak settings are optional; everything else is still required.
	dev := map[string]string{
		IssuerEnv: "http://localhost:8090", SigningKeyEnv: base[SigningKeyEnv], KIDEnv: testKID,
		ClientsEnv: clientsJSON(t, "http://localhost:8080/realms/x/broker/adena/endpoint"), SubjectSecretEnv: base[SubjectSecretEnv],
	}
	if cfg, err := ConfigFromEnv(envOf(dev)); err != nil || cfg.issuerHost != "localhost:8090" {
		t.Fatalf("dev config: %v", err)
	}
	// Off Fly too, the Keycloak issuer and client id come together, and an
	// http local realm is accepted.
	dev[KeycloakIssuerEnv] = "http://localhost:8080/realms/x"
	if _, err := ConfigFromEnv(envOf(dev)); err == nil || !strings.Contains(err.Error(), "set together") {
		t.Fatalf("a Keycloak issuer without client id: %v", err)
	}
	dev[KeycloakClientIDEnv] = "memba-web"
	if cfg, err := ConfigFromEnv(envOf(dev)); err != nil || cfg.KeycloakClientID != "memba-web" {
		t.Fatalf("dev config with a local realm: %v", err)
	}
	delete(dev, KeycloakIssuerEnv)
	if _, err := ConfigFromEnv(envOf(dev)); err == nil || !strings.Contains(err.Error(), "set together") {
		t.Fatalf("a Keycloak client id without issuer: %v", err)
	}
	delete(dev, KeycloakClientIDEnv)
	dev[SubjectSecretEnv] = ""
	if _, err := ConfigFromEnv(envOf(dev)); err == nil {
		t.Fatal("a partial dev config was accepted")
	}
}

// Off Fly, the production rules still apply to any issuer that is not on a
// loopback host: only a local issuer may run as a dev IdP.
func TestConfigFromEnvStrictOffLoopback(t *testing.T) {
	base := prodEnv(t)
	delete(base, "FLY_APP_NAME")
	if _, err := ConfigFromEnv(envOf(base)); err != nil {
		t.Fatalf("complete config off Fly: %v", err)
	}
	cases := map[string]map[string]string{
		"http issuer":              {IssuerEnv: "http://wallet-idp.example"},
		"http Keycloak issuer":     {KeycloakIssuerEnv: "http://auth.example/realms/x"},
		"http redirect URI":        {ClientsEnv: clientsJSON(t, "http://auth.example/cb")},
		"no Keycloak realm":        {KeycloakIssuerEnv: "", KeycloakClientIDEnv: ""},
		"issuer host is CORS host": {IssuerEnv: "https://memba.club"},
		"issuer host is login domain": {
			IssuerEnv: "https://login.memba.club", "MEMBA_LOGIN_DOMAINS": "memba.club,login.memba.club",
		},
		"localhost suffix is not loopback": {IssuerEnv: "http://localhost.example"},
	}
	for name, over := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ConfigFromEnv(with(base, over)); err == nil {
				t.Fatal("accepted off Fly with a non-loopback issuer")
			}
		})
	}
	// Loopback issuers stay dev: http everywhere, no Keycloak realm needed.
	for _, issuer := range []string{"http://localhost:8090", "http://127.0.0.1:8090", "http://127.8.9.10", "http://[::1]:8090"} {
		dev := with(base, map[string]string{
			IssuerEnv: issuer, ClientsEnv: clientsJSON(t, "http://localhost:8080/realms/x/broker/adena/endpoint"),
			KeycloakIssuerEnv: "http://localhost:8080/realms/x",
		})
		if _, err := ConfigFromEnv(dev); err != nil {
			t.Fatalf("loopback issuer %s: %v", issuer, err)
		}
	}
}

// The IdP refuses to run without a set of accepted chains: the payload's chain
// comes from that set, never from an accept-any default.
func TestNewRequiresAcceptedChains(t *testing.T) {
	cfg := testConfig(t)
	database := newHarness(t, cfg, nil).db
	deps := func(chains ...string) Deps {
		return Deps{DB: database, WalletPolicy: func(context.Context) auth.LoginPolicy {
			return auth.LoginPolicy{AcceptedChainIDs: chains, ConsumeNonce: func([]byte, time.Time) (bool, error) { return true, nil }}
		}, ConsumeNonceTx: service.ConsumeLoginNonceTx}
	}
	for _, chains := range [][]string{nil, {""}, {"eip155:1"}, {"bad\nchain"}} {
		if _, err := New(cfg, deps(chains...)); err == nil {
			t.Fatalf("chains %q accepted", chains)
		}
	}
	if _, err := New(cfg, deps(testChain)); err != nil {
		t.Fatal(err)
	}
	if _, err := New(Config{}, deps(testChain)); err == nil {
		t.Fatal("a disabled config was accepted")
	}
}

func TestBuildPayloadRefusesBadValues(t *testing.T) {
	w := newWallet(t)
	ok := payloadFields{Origin: testIssuer, Scopes: scopeKeycloak, ChainID: testChain, Address: w.address,
		Session: strings.Repeat("a", 43), Nonce: strings.Repeat("b", 43), ExpiresAt: time.Unix(0, 0)}
	if _, err := buildPayload(ok); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*payloadFields){
		"origin with a path": func(f *payloadFields) { f.Origin = testIssuer + "/x" },
		"scopes":             func(f *payloadFields) { f.Scopes = "openid" },
		"chain with LF":      func(f *payloadFields) { f.ChainID = "a\nb" },
		"uppercase address":  func(f *payloadFields) { f.Address = strings.ToUpper(w.address) },
		"address with LF":    func(f *payloadFields) { f.Address = w.address + "\n" },
		"session with LF":    func(f *payloadFields) { f.Session = strings.Repeat("a", 42) + "\n" },
		"short nonce":        func(f *payloadFields) { f.Nonce = "abc" },
	} {
		f := ok
		change(&f)
		if _, err := buildPayload(f); err == nil {
			t.Fatalf("%s accepted", name)
		}
	}
}

// Rate limits: idp-page per IP on the page and its API, idp-token per IP
// before client authentication, idp-token-client per authenticated client.
func TestRateLimits(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	limiter := ratelimit.New(ctx, map[string]ratelimit.Config{
		PageBucket:        {MaxRequests: 4, Window: time.Minute},
		TokenIPBucket:     {MaxRequests: 3, Window: time.Minute},
		TokenClientBucket: {MaxRequests: 1, Window: time.Minute},
		"default":         {MaxRequests: 1000, Window: time.Minute},
	})
	h := newHarness(t, testConfig(t), limiter)
	q := authorizeQuery(newPKCE(t), false).Encode()
	paths := []func() int{
		func() int { return h.req(http.MethodGet, "/authorize?"+q, "", "").Code },
		func() int { return h.postJSON("/v1/authorize/start", startRequest{}).Code },
		func() int { return h.postJSON("/v1/authorize/complete", completeRequest{}).Code },
		func() int { return h.postJSON("/v1/authorize/cancel", cancelRequest{}).Code },
	}
	for i, p := range paths {
		if p() == http.StatusTooManyRequests {
			t.Fatalf("request %d limited early", i)
		}
	}
	for i, p := range paths {
		if p() != http.StatusTooManyRequests {
			t.Fatalf("path %d not limited by %s", i, PageBucket)
		}
	}
	// Static and metadata routes are not in the page bucket.
	if h.req(http.MethodGet, "/jwks", "", "").Code != http.StatusOK {
		t.Fatal("jwks limited")
	}

	// /token: one exchange per client, then the per-client limit; the per-IP
	// bucket also counts unauthenticated calls.
	if r := h.exchange("x", strings.Repeat("v", 43)); r.Code != http.StatusBadRequest {
		t.Fatalf("first token call: %d", r.Code)
	}
	if r := h.exchange("x", strings.Repeat("v", 43)); r.Code != http.StatusTooManyRequests {
		t.Fatalf("second token call for the client: %d", r.Code)
	}
	if r := h.exchange("x", strings.Repeat("v", 43), basicAuth(testClientID, "wrong")); r.Code != http.StatusUnauthorized {
		t.Fatalf("third token call: %d", r.Code)
	}
	if r := h.exchange("x", strings.Repeat("v", 43), basicAuth(testClientID, "wrong")); r.Code != http.StatusTooManyRequests {
		t.Fatalf("fourth token call from the IP: %d", r.Code)
	}
}

// MEMBA_ENV=production makes every issuer strict, a loopback one included,
// as FLY_APP_NAME does.
func TestConfigFromEnvStrictMembaEnv(t *testing.T) {
	base := prodEnv(t)
	delete(base, "FLY_APP_NAME")
	dev := map[string]string{
		IssuerEnv: "http://localhost:8090", SigningKeyEnv: base[SigningKeyEnv], KIDEnv: testKID,
		ClientsEnv: clientsJSON(t, "http://localhost:8080/realms/x/broker/adena/endpoint"), SubjectSecretEnv: base[SubjectSecretEnv],
	}
	if _, err := ConfigFromEnv(envOf(dev)); err != nil {
		t.Fatalf("loopback dev config: %v", err)
	}
	dev["MEMBA_ENV"] = "production"
	if _, err := ConfigFromEnv(envOf(dev)); err == nil {
		t.Fatal("MEMBA_ENV=production accepted a dev (http, loopback) issuer")
	}
}

// MEMBA_API_HOSTS names API hosts the issuer must not share; on Fly the
// .fly.dev host is added as well, off Fly it is not.
func TestAPIHostsEnv(t *testing.T) {
	base := prodEnv(t)
	delete(base, "FLY_APP_NAME")
	base["MEMBA_ENV"] = "production"
	// Off Fly, production needs the API hosts named; on Fly the .fly.dev host
	// stands in (prodEnv has no MEMBA_API_HOSTS).
	if errs := ProductionConfigErrors(envOf(base)); !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, APIHostsEnv+" is required") }) {
		t.Fatalf("MEMBA_ENV=production off Fly without %s: %v", APIHostsEnv, errs)
	}
	if errs := ProductionConfigErrors(envOf(prodEnv(t))); len(errs) != 0 {
		t.Fatalf("on Fly without %s: %v", APIHostsEnv, errs)
	}
	for _, blank := range []string{" , ", "\r", "\n", ","} {
		if errs := ProductionConfigErrors(with(base, map[string]string{APIHostsEnv: blank})); !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, APIHostsEnv+" is required") }) {
			t.Fatalf("blank %s=%q off Fly: %v", APIHostsEnv, blank, errs)
		}
	}
	base[APIHostsEnv] = "api.memba.club"
	if errs := ProductionConfigErrors(envOf(base)); len(errs) != 0 {
		t.Fatalf("complete config under MEMBA_ENV: %v", errs)
	}
	rejected := map[string]map[string]string{
		"bare host":           {APIHostsEnv: "api.memba.club", IssuerEnv: "https://api.memba.club"},
		"second of a list":    {APIHostsEnv: " other.example , api.memba.club ", IssuerEnv: "https://api.memba.club"},
		"case and https port": {APIHostsEnv: "API.Memba.Club:443", IssuerEnv: "https://api.memba.club"},
		"URL form":            {APIHostsEnv: "https://api.memba.club", IssuerEnv: "https://api.memba.club"},
		"other port":          {APIHostsEnv: "api.memba.club:8443", IssuerEnv: "https://api.memba.club"},
		"trailing dot":        {APIHostsEnv: "api.memba.club.", IssuerEnv: "https://api.memba.club"},
		"IPv6":                {APIHostsEnv: "[2001:db8::1]", IssuerEnv: "https://[2001:db8::1]"},
	}
	for name, over := range rejected {
		t.Run(name, func(t *testing.T) {
			errs := ProductionConfigErrors(with(base, over))
			if !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, "API or CORS host") }) {
				t.Fatalf("issuer on an API host accepted: %v", errs)
			}
		})
	}
	if errs := ProductionConfigErrors(with(base, map[string]string{APIHostsEnv: "api.memba.club"})); len(errs) != 0 {
		t.Fatalf("issuer on its own host: %v", errs)
	}
	for _, bad := range []string{"api.memba.club/v1", "api memba", "https://", "ftp://api.memba.club", "http://api.memba.club",
		"bücher.example", "*.memba.club", "api.memba.club:", "api.memba.club:99999", "user@api.memba.club"} {
		if errs := ProductionConfigErrors(with(base, map[string]string{APIHostsEnv: bad})); !slices.ContainsFunc(errs, func(e string) bool { return strings.Contains(e, APIHostsEnv) }) {
			t.Fatalf("malformed %s=%q accepted: %v", APIHostsEnv, bad, errs)
		}
	}
	// The Fly host is derived from FLY_APP_NAME only.
	fly := with(base, map[string]string{IssuerEnv: "https://memba-backend.fly.dev"})
	if errs := ProductionConfigErrors(fly); len(errs) != 0 {
		t.Fatalf("off Fly the .fly.dev host is not an API host: %v", errs)
	}
	onFly := with(base, map[string]string{IssuerEnv: "https://memba-backend.fly.dev", "FLY_APP_NAME": "memba-backend"})
	if errs := ProductionConfigErrors(onFly); len(errs) == 0 {
		t.Fatal("on Fly the .fly.dev host must stay an API host")
	}
}
