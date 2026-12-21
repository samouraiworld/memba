package idp

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/go-jose/go-jose/v4"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/deployenv"
)

// Environment variables of the micro-IdP. An empty IssuerEnv disables it.
const (
	IssuerEnv           = "MEMBA_IDP_ISSUER"
	SigningKeyEnv       = "MEMBA_IDP_SIGNING_KEY"
	KIDEnv              = "MEMBA_IDP_KID"
	PreviousKeysEnv     = "MEMBA_IDP_PREVIOUS_KEYS"
	ClientsEnv          = "MEMBA_IDP_CLIENTS"
	SubjectSecretEnv    = "MEMBA_IDP_SUBJECT_SECRET"
	APIHostsEnv         = "MEMBA_API_HOSTS"
	KeycloakIssuerEnv   = "MEMBA_KEYCLOAK_ISSUER"
	KeycloakClientIDEnv = "MEMBA_KEYCLOAK_CLIENT_ID"
)

// minSubjectSecret is the shortest MEMBA_IDP_SUBJECT_SECRET, in bytes.
const minSubjectSecret = 32

// Client is a confidential OIDC client of the IdP (the Keycloak broker).
type Client struct {
	ClientID string `json:"client_id"`
	// SecretSHA256 is the lowercase hex sha256 of the client secret.
	SecretSHA256 string `json:"secret_sha256"`
	// RedirectURIs are compared exactly.
	RedirectURIs []string `json:"redirect_uris"`
}

// Config is the IdP configuration. The zero value is a disabled IdP.
type Config struct {
	// Issuer is an origin (scheme://host[:port], no path), the page origin
	// Adena puts in the signed document.
	Issuer string
	// issuerHost is the Host the IdP answers on.
	issuerHost   string
	SigningKey   *ecdsa.PrivateKey
	KID          string
	PreviousKeys []jose.JSONWebKey
	Clients      []Client
	// SubjectSecret keys sub = HMAC-SHA256(secret, address).
	SubjectSecret    []byte
	KeycloakIssuer   string
	KeycloakClientID string
}

// Enabled reports whether c configures an IdP.
func (c Config) Enabled() bool { return c.Issuer != "" }

// ConfigFromEnv reads the IdP configuration. An empty MEMBA_IDP_ISSUER gives
// the disabled zero Config. Any other value must configure a complete IdP:
// a partial configuration is an error, never a partly working issuer. The
// production rules apply as well in production (FLY_APP_NAME set or
// MEMBA_ENV=production, deployenv.Production) and to any issuer whose host is
// not loopback: only an issuer on localhost, 127.0.0.0/8 or ::1 runs as a dev
// IdP (http allowed, Keycloak realm optional).
func ConfigFromEnv(getenv func(string) string) (Config, error) {
	strict := deployenv.Production(getenv) || !loopbackIssuer(strings.TrimSpace(getenv(IssuerEnv)))
	cfg, problems := parseConfig(getenv, strict)
	if len(problems) > 0 {
		return Config{}, errors.New(strings.Join(problems, "; "))
	}
	return cfg, nil
}

// loopbackIssuer reports whether issuer is a URL on localhost, 127.0.0.0/8 or
// ::1. Anything else, a malformed value included, is not.
func loopbackIssuer(issuer string) bool {
	u, err := url.Parse(issuer)
	if err != nil {
		return false
	}
	host := u.Hostname()
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// LoopbackIssuerListenWarning is a startup warning when cfg is a dev IdP
// (loopback issuer) served on a listen address that is not loopback: the
// dev rules (http, no Keycloak realm) then face the network. The IdP answers
// loopback clients only, but the configuration is likely a mistake.
func LoopbackIssuerListenWarning(cfg Config, listenAddr string) string {
	if !cfg.Enabled() || !loopbackIssuer(cfg.Issuer) {
		return ""
	}
	host, _, err := net.SplitHostPort(listenAddr)
	if err != nil {
		host = listenAddr
	}
	if ip := net.ParseIP(host); host == "localhost" || (ip != nil && ip.IsLoopback()) {
		return ""
	}
	return fmt.Sprintf("%s %s is loopback (dev rules: http allowed, no Keycloak realm required) but the server listens on %q; the IdP answers loopback clients only. Use a public https issuer outside local development", IssuerEnv, cfg.Issuer, listenAddr)
}

// ProductionConfigErrors lists why an enabled IdP may not run in production:
// a non-https issuer, a key that is not P-256, an empty kid, no client, a
// non-https redirect URI, a subject secret under 32 bytes, no Keycloak issuer
// or client id, an issuer host equal to an API or CORS host, and any malformed
// value. Nothing when the IdP is disabled.
func ProductionConfigErrors(getenv func(string) string) []string {
	_, problems := parseConfig(getenv, true)
	return problems
}

var (
	// kidRE and clientIDRE keep identifiers printable and unambiguous.
	kidRE       = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)
	clientIDRE  = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,128}$`)
	sha256HexRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func parseConfig(getenv func(string) string, production bool) (Config, []string) {
	raw := strings.TrimSpace(getenv(IssuerEnv))
	if raw == "" {
		return Config{}, nil
	}
	var problems []string
	bad := func(format string, args ...any) { problems = append(problems, fmt.Sprintf(format, args...)) }

	cfg := Config{Issuer: raw}
	if u, err := url.Parse(raw); err != nil || auth.CheckSignDataOrigin(raw) != nil || (u.Scheme != "https" && u.Scheme != "http") {
		bad("%s must be an http(s) origin as a browser writes it (scheme://host[:port], lowercase, no path, no trailing slash)", IssuerEnv)
	} else {
		cfg.issuerHost = normalizeHost(u.Host, raw)
		if production && u.Scheme != "https" {
			bad("%s must be https in production", IssuerEnv)
		}
	}

	key, err := parseSigningKey(getenv(SigningKeyEnv))
	if err != nil {
		bad("%s: %v", SigningKeyEnv, err)
	}
	cfg.SigningKey = key

	cfg.KID = strings.TrimSpace(getenv(KIDEnv))
	if !kidRE.MatchString(cfg.KID) {
		bad("%s must be 1 to 64 characters of letters, digits, '.', '_' or '-'", KIDEnv)
	}

	previous, err := parsePreviousKeys(getenv(PreviousKeysEnv), cfg.KID)
	if err != nil {
		bad("%s: %v", PreviousKeysEnv, err)
	}
	cfg.PreviousKeys = previous

	clients, err := parseClients(getenv(ClientsEnv), production)
	if err != nil {
		bad("%s: %v", ClientsEnv, err)
	}
	cfg.Clients = clients

	secret, err := base64.StdEncoding.DecodeString(strings.TrimSpace(getenv(SubjectSecretEnv)))
	if err != nil || len(secret) < minSubjectSecret {
		bad("%s must be standard base64 of at least %d bytes", SubjectSecretEnv, minSubjectSecret)
	}
	cfg.SubjectSecret = secret

	cfg.KeycloakIssuer = strings.TrimSpace(getenv(KeycloakIssuerEnv))
	cfg.KeycloakClientID = strings.TrimSpace(getenv(KeycloakClientIDEnv))
	if cfg.KeycloakIssuer != "" {
		// Compared byte for byte with the iss of every ID token and of the
		// discovery document: a trailing slash, a query or a fragment would
		// never match a realm issuer.
		u, err := url.Parse(cfg.KeycloakIssuer)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || (production && u.Scheme != "https") ||
			u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(cfg.KeycloakIssuer, "?#") ||
			strings.HasSuffix(cfg.KeycloakIssuer, "/") {
			bad("%s must be the realm's https issuer URL exactly (https://host/realms/<realm>, no trailing slash, query or fragment)", KeycloakIssuerEnv)
		} else if kcHost := normalizeHost(u.Host, cfg.KeycloakIssuer); cfg.issuerHost != "" &&
			(kcHost == cfg.issuerHost || (production && hostName(kcHost) == hostName(cfg.issuerHost))) {
			// In production also on another port: browsers share cookies
			// across the ports of one host name.
			bad("%s host %s is the IdP issuer host: the IdP owns that host entirely", KeycloakIssuerEnv, u.Host)
		}
	}
	if cfg.KeycloakClientID != "" && !clientIDRE.MatchString(cfg.KeycloakClientID) {
		bad("%s must be 1 to 128 unreserved URL characters", KeycloakClientIDEnv)
	}
	// Wallet sessions need both; one without the other is a typo, not a choice.
	if (cfg.KeycloakIssuer == "") != (cfg.KeycloakClientID == "") {
		bad("%s and %s must be set together", KeycloakIssuerEnv, KeycloakClientIDEnv)
	}
	if production {
		if cfg.KeycloakIssuer == "" {
			bad("%s is required when %s is set", KeycloakIssuerEnv, IssuerEnv)
		}
		if cfg.KeycloakClientID == "" {
			bad("%s is required when %s is set", KeycloakClientIDEnv, IssuerEnv)
		}
		if cfg.issuerHost != "" {
			hosts, badHosts := apiHosts(getenv)
			for _, entry := range badHosts {
				bad("%s: %q is not a host name (host or host:port, or an https URL with no path)", APIHostsEnv, entry)
			}
			// On Fly the API host comes from FLY_APP_NAME. Elsewhere only the
			// operator knows it: without it the check below would compare the
			// issuer with the app's own hosts only.
			if deployenv.Production(getenv) && !deployenv.OnFly(getenv) && len(apiHostEntries(getenv)) == 0 {
				bad("%s is required in production off Fly when %s is set: list the hosts the API is served on", APIHostsEnv, IssuerEnv)
			}
			for _, host := range hosts {
				// Without the port: browsers share cookies, __Host- ones
				// included, across the ports of one host name.
				if hostName(host) == hostName(cfg.issuerHost) {
					bad("%s host %s is also an API or CORS host: the issuer needs a host of its own", IssuerEnv, cfg.issuerHost)
					break
				}
			}
			// Keycloak's broker endpoint is Keycloak content: on the issuer
			// host name it would share the IdP's origin and cookies.
			for _, c := range cfg.Clients {
				for _, r := range c.RedirectURIs {
					if u, err := url.Parse(r); err == nil && hostName(normalizeHost(u.Host, r)) == hostName(cfg.issuerHost) {
						bad("%s: redirect URI %s is on the issuer host: the issuer needs a host of its own", ClientsEnv, r)
					}
				}
			}
		}
	}
	return cfg, problems
}

// apiHosts are the hosts the API and the app are served on: the Fly app host
// (on Fly only), the MEMBA_API_HOSTS entries, the CORS origins and the login
// domains, in normalizeHost's form (login domains, the Fly host and bare
// MEMBA_API_HOSTS entries as https hosts). bad lists the MEMBA_API_HOSTS
// entries that are not a host.
func apiHosts(getenv func(string) string) (hosts, bad []string) {
	if app := strings.TrimSpace(getenv(deployenv.FlyAppEnv)); app != "" {
		hosts = append(hosts, normalizeHost(app+".fly.dev", "https://"))
	}
	for _, entry := range apiHostEntries(getenv) {
		if host, ok := parseAPIHost(entry); ok {
			hosts = append(hosts, host)
		} else {
			bad = append(bad, entry)
		}
	}
	for _, origin := range strings.Split(getenv("CORS_ORIGINS"), ",") {
		origin = strings.TrimSpace(origin)
		if u, err := url.Parse(origin); err == nil && u.Host != "" {
			hosts = append(hosts, normalizeHost(u.Host, origin))
		}
	}
	// The login domains as the login uses them: memba.club when unset.
	domains, err := auth.ParseLoginDomains(getenv(auth.LoginDomainsEnv))
	if err != nil {
		domains = strings.Split(getenv(auth.LoginDomainsEnv), ",")
	}
	for _, d := range domains {
		if d = strings.TrimSpace(d); d != "" {
			hosts = append(hosts, normalizeHost(d, "https://"))
		}
	}
	return hosts, bad
}

// apiHostEntries are the non-blank MEMBA_API_HOSTS entries, trimmed.
func apiHostEntries(getenv func(string) string) []string {
	var entries []string
	for _, entry := range strings.Split(getenv(APIHostsEnv), ",") {
		if entry = strings.TrimSpace(entry); entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries
}

// parseAPIHost reads one MEMBA_API_HOSTS entry: a host or host:port
// (api.memba.club), or an https URL with no path (https://api.memba.club). It
// returns the host in normalizeHost's form.
func parseAPIHost(entry string) (string, bool) {
	raw := entry
	if !strings.Contains(entry, "://") {
		raw = "https://" + entry
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(entry, " \t") {
		return "", false
	}
	host := normalizeHost(u.Host, raw)
	// The host must be one a browser writes in an origin (ASCII, canonical
	// IP, valid port), the form the issuer host is compared in: a Unicode
	// name or a wildcard would never match it.
	if auth.CheckSignDataOrigin("https://"+host) != nil {
		return "", false
	}
	return host, true
}

// parseSigningKey reads the base64 of a PKCS#8 PEM P-256 private key.
func parseSigningKey(raw string) (*ecdsa.PrivateKey, error) {
	pemBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(pemBytes) == 0 {
		return nil, errors.New("must be the standard base64 of a PKCS#8 PEM")
	}
	block, rest := pem.Decode(pemBytes)
	if block == nil || block.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return nil, errors.New("must hold exactly one PKCS#8 \"PRIVATE KEY\" PEM block")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("not a PKCS#8 key: %w", err)
	}
	ec, ok := key.(*ecdsa.PrivateKey)
	if !ok || ec.Curve != elliptic.P256() {
		return nil, errors.New("must be a P-256 (ES256) key")
	}
	return ec, nil
}

// parsePreviousKeys reads MEMBA_IDP_PREVIOUS_KEYS: a JSON array of public
// P-256 JWKs, each with its own kid, served in the JWKS beside the active key
// while ID tokens they signed may still be checked.
func parsePreviousKeys(raw, activeKID string) ([]jose.JSONWebKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	var keys []jose.JSONWebKey
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		return nil, errors.New("must be a JSON array of public JWKs")
	}
	seen := map[string]bool{activeKID: true}
	out := make([]jose.JSONWebKey, 0, len(keys))
	for _, k := range keys {
		pub, ok := k.Key.(*ecdsa.PublicKey)
		switch {
		case !kidRE.MatchString(k.KeyID):
			return nil, errors.New("every key needs a kid of letters, digits, '.', '_' or '-'")
		case seen[k.KeyID]:
			return nil, fmt.Errorf("kid %q is used twice (or is the active kid)", k.KeyID)
		case !ok || !k.IsPublic() || pub.Curve != elliptic.P256():
			return nil, fmt.Errorf("key %q must be a public P-256 key (no private part)", k.KeyID)
		case k.Algorithm != "" && k.Algorithm != string(jose.ES256), k.Use != "" && k.Use != "sig":
			return nil, fmt.Errorf("key %q must be alg ES256, use sig", k.KeyID)
		}
		seen[k.KeyID] = true
		out = append(out, jose.JSONWebKey{Key: pub, KeyID: k.KeyID, Algorithm: string(jose.ES256), Use: "sig"})
	}
	return out, nil
}

// parseClients reads MEMBA_IDP_CLIENTS: a JSON array of Client.
func parseClients(raw string, production bool) ([]Client, error) {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	var clients []Client
	if err := dec.Decode(&clients); err != nil {
		return nil, errors.New("must be a JSON array of {client_id, secret_sha256, redirect_uris}")
	}
	if len(clients) == 0 {
		return nil, errors.New("needs at least one client")
	}
	var ids []string
	for _, c := range clients {
		switch {
		case !clientIDRE.MatchString(c.ClientID):
			return nil, errors.New("every client_id must be 1 to 128 unreserved URL characters")
		case slices.Contains(ids, c.ClientID):
			return nil, fmt.Errorf("client %q is listed twice", c.ClientID)
		case !sha256HexRE.MatchString(c.SecretSHA256):
			return nil, fmt.Errorf("client %q: secret_sha256 must be 64 lowercase hex characters", c.ClientID)
		case len(c.RedirectURIs) == 0:
			return nil, fmt.Errorf("client %q needs at least one redirect URI", c.ClientID)
		}
		for _, r := range c.RedirectURIs {
			u, err := url.Parse(r)
			if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" || strings.Contains(r, "#") ||
				(u.Scheme != "https" && u.Scheme != "http") || (production && u.Scheme != "https") {
				return nil, fmt.Errorf("client %q: redirect URI %q must be an absolute https URL without fragment or user info", c.ClientID, r)
			}
		}
		ids = append(ids, c.ClientID)
	}
	return clients, nil
}
