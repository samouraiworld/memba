package idp

import (
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
)

// discovery is the OpenID Provider metadata.
func (s *Server) discovery(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	iss := s.cfg.Issuer
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                iss,
		"authorization_endpoint":                iss + "/authorize",
		"token_endpoint":                        iss + "/token",
		"jwks_uri":                              iss + "/jwks",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{string(jose.ES256)},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic"},
		"scopes_supported":                      []string{"openid"},
		"claims_supported": []string{"iss", "sub", "aud", "azp", "iat", "exp", "auth_time", "nonce", "amr",
			"preferred_username", "gno_address", "gno_chain_id", "broker_tx_id", "adena_auth_time"},
	})
}

// jwks serves the active public key and the previous ones, each with its kid.
func (s *Server) jwks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	keys := []jose.JSONWebKey{{Key: &s.cfg.SigningKey.PublicKey, KeyID: s.cfg.KID, Algorithm: string(jose.ES256), Use: "sig"}}
	keys = append(keys, s.cfg.PreviousKeys...)
	writeJSON(w, http.StatusOK, jose.JSONWebKeySet{Keys: keys})
}

// codeVerifierRE is an RFC 7636 code verifier.
var codeVerifierRE = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)

// tokenResponse is the /token answer (RFC 6749 5.1, OIDC Core 3.1.3.3).
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	IDToken     string `json:"id_token"`
}

// codeGrant is a stored authorization code.
type codeGrant struct {
	RequestID, ClientID, RedirectURI, CodeChallenge, OIDCNonce, Sub, Address, ChainID string
	AuthTime, ExpiresAt                                                               int64
}

// token exchanges an authorization code (client_secret_basic, PKCE S256). The
// code is deleted by the statement that reads it, so it is spent by the first
// exchange, even a failed one.
func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if !s.allowIP(r, TokenIPBucket) {
		writeError(w, http.StatusTooManyRequests, "slow_down")
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, errInvalidRequest)
		return
	}
	w.Header().Set("Pragma", "no-cache")

	clientID, ok := s.authenticateClient(r)
	if !ok {
		w.Header().Set("WWW-Authenticate", `Basic realm="token", charset="UTF-8"`)
		writeError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	if !s.allowClient(clientID) {
		writeError(w, http.StatusTooManyRequests, "slow_down")
		return
	}

	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/x-www-form-urlencoded" {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBody)
	if err := r.ParseForm(); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	form := r.PostForm
	for k, v := range form {
		if len(v) != 1 {
			writeError(w, http.StatusBadRequest, errInvalidRequest)
			return
		}
		if k == "client_secret" || k == "client_assertion" {
			// One authentication method only (RFC 6749 2.3).
			writeError(w, http.StatusBadRequest, errInvalidRequest)
			return
		}
	}
	switch {
	case form.Get("grant_type") != "authorization_code":
		writeError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	case form.Get("code") == "" || form.Get("redirect_uri") == "" || !codeVerifierRE.MatchString(form.Get("code_verifier")):
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	case form.Get("client_id") != "" && form.Get("client_id") != clientID:
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	}

	grant, err := s.takeCode(r, form.Get("code"))
	if errors.Is(err, sql.ErrNoRows) {
		writeError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	if err != nil {
		slog.Error("idp: take code", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	now := s.now()
	if now.Unix() >= grant.ExpiresAt || grant.ClientID != clientID || grant.RedirectURI != form.Get("redirect_uri") ||
		subtle.ConstantTimeCompare([]byte(s256(form.Get("code_verifier"))), []byte(grant.CodeChallenge)) != 1 {
		writeError(w, http.StatusBadRequest, "invalid_grant")
		return
	}

	idToken, err := s.idToken(grant, now)
	if err != nil {
		slog.Error("idp: sign id token", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	access, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken: access, TokenType: "Bearer", ExpiresIn: int(IDTokenLifetime / time.Second), IDToken: idToken,
	})
}

// authenticateClient checks HTTP Basic client credentials. Client id and
// secret are form-urlencoded before base64 (RFC 6749 2.3.1), as Keycloak
// sends them.
func (s *Server) authenticateClient(r *http.Request) (string, bool) {
	scheme, encoded, ok := strings.Cut(r.Header.Get("Authorization"), " ")
	if !ok || !strings.EqualFold(scheme, "Basic") {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(encoded))
	if err != nil {
		return "", false
	}
	rawID, rawSecret, ok := strings.Cut(string(raw), ":")
	if !ok {
		return "", false
	}
	id, err1 := url.QueryUnescape(rawID)
	secret, err2 := url.QueryUnescape(rawSecret)
	if err1 != nil || err2 != nil {
		return "", false
	}
	c, known := s.client(id)
	want := c.SecretSHA256
	if !known {
		want = strings.Repeat("0", 64) // compare anyway: same time for an unknown client
	}
	if subtle.ConstantTimeCompare([]byte(sha256Hex(secret)), []byte(want)) != 1 || !known {
		return "", false
	}
	// The configured id, not the header's: they are equal, and only the
	// configured value is used (and logged) from here on.
	return c.ClientID, true
}

// takeCode deletes the code and returns what it held, in one statement inside
// one transaction: of two exchanges of one code, only one gets it.
func (s *Server) takeCode(r *http.Request, code string) (codeGrant, error) {
	tx, err := s.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return codeGrant{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var g codeGrant
	err = tx.QueryRowContext(r.Context(), `DELETE FROM idp_codes WHERE code_hash = ?
		RETURNING request_id, client_id, redirect_uri, code_challenge, oidc_nonce, sub, address, chain_id, auth_time, expires_at`,
		sha256Hex(code)).Scan(&g.RequestID, &g.ClientID, &g.RedirectURI, &g.CodeChallenge, &g.OIDCNonce,
		&g.Sub, &g.Address, &g.ChainID, &g.AuthTime, &g.ExpiresAt)
	if err != nil {
		return codeGrant{}, err
	}
	return g, tx.Commit()
}

// s256 is the PKCE S256 transform of a code verifier.
func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// IDTokenClaims are the claims of an ID token. The four last are strings, for
// Keycloak session-note mappers.
type IDTokenClaims struct {
	Issuer            string   `json:"iss"`
	Subject           string   `json:"sub"`
	Audience          string   `json:"aud"`
	AuthorizedParty   string   `json:"azp"`
	IssuedAt          int64    `json:"iat"`
	Expiry            int64    `json:"exp"`
	AuthTime          int64    `json:"auth_time"`
	Nonce             string   `json:"nonce"`
	AMR               []string `json:"amr"`
	PreferredUsername string   `json:"preferred_username"`
	GnoAddress        string   `json:"gno_address"`
	GnoChainID        string   `json:"gno_chain_id"`
	BrokerTxID        string   `json:"broker_tx_id"`
	AdenaAuthTime     string   `json:"adena_auth_time"`
}

// idToken signs the ID token of grant: ES256, header kid and typ JWT.
func (s *Server) idToken(g codeGrant, now time.Time) (string, error) {
	claims := IDTokenClaims{
		Issuer:            s.cfg.Issuer,
		Subject:           g.Sub,
		Audience:          g.ClientID,
		AuthorizedParty:   g.ClientID,
		IssuedAt:          now.Unix(),
		Expiry:            now.Add(IDTokenLifetime).Unix(),
		AuthTime:          g.AuthTime,
		Nonce:             g.OIDCNonce,
		AMR:               []string{"adena"},
		PreferredUsername: g.Address,
		GnoAddress:        g.Address,
		GnoChainID:        g.ChainID,
		BrokerTxID:        g.RequestID,
		AdenaAuthTime:     strconv.FormatInt(g.AuthTime, 10),
	}
	key := jose.SigningKey{Algorithm: jose.ES256, Key: jose.JSONWebKey{Key: s.cfg.SigningKey, KeyID: s.cfg.KID}}
	opts := (&jose.SignerOptions{}).WithType("JWT")
	body, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	// The identity outside the keycloak_e2e build tag (idtoken_mutator.go).
	body = mutateIDToken(body, &key, opts)
	signer, err := jose.NewSigner(key, opts)
	if err != nil {
		return "", err
	}
	jws, err := signer.Sign(body)
	if err != nil {
		return "", err
	}
	return jws.CompactSerialize()
}
