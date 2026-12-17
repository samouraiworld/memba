package idp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/samouraiworld/memba/backend/internal/auth"
)

// Payload scopes (ADR-003 v1): what one signature authorizes.
const (
	scopeKeycloak      = "keycloak-oidc"
	scopeMembaSession  = "memba-session,keycloak-oidc"
	membaSessionParam  = "memba_session" // forwarded by Keycloak; "1" asks for the memba session
	maxStateBytes      = 4096
	maxScopeBytes      = 1024
	maxJSONBody        = 32 << 10
	payloadHeader      = "Samourai Wallet Login v1"
	payloadOperation   = "login"
	payloadTimeFormat  = "2006-01-02T15:04:05Z"
	errInvalidRequest  = "invalid_request"
	errServer          = "server_error"
	errInvalidProof    = "invalid_proof"
	errChainRefused    = "unsupported_chain"
	errRequestExpired  = "expired_request"
	errRequestFinished = "request_finished"
	errUnavailable     = "temporarily_unavailable"
	// maxAuthRequests caps the live (not yet expired) sign-in attempts,
	// whatever their status: start is unauthenticated and an attempt holds
	// up to ~9 KB (state and nonce of 4 KB each). Past the cap start answers
	// 503. Attempts in their cancel grace do not count, so that the cap
	// cannot be held for 420 s by attempts that lived 120 s.
	maxAuthRequests = 10000
	// maxStartedPerNetwork caps the live started attempts of one client
	// network (IPv4 /32, IPv6 /64), so that a few networks cannot fill
	// maxAuthRequests. Past it start answers 429.
	maxStartedPerNetwork = 10
	// startPruneBatch is how many expired attempts, and expired codes, each
	// start deletes.
	startPruneBatch = 100
)

// codeChallengeRE is an S256 code challenge: base64url of 32 bytes.
var codeChallengeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// authzRequest is a validated /authorize request.
type authzRequest struct {
	ClientID      string
	RedirectURI   string
	State         string
	Nonce         string
	CodeChallenge string
	// Scopes is the payload's scopes value (scopeKeycloak or scopeMembaSession).
	Scopes string
}

// parseAuthorize validates an /authorize query. Every failure, a bad client or
// redirect URI included, is answered with an error page and never a redirect.
func (s *Server) parseAuthorize(q url.Values) (authzRequest, error) {
	for k, v := range q {
		if len(v) != 1 {
			return authzRequest{}, fmt.Errorf("parameter %q is repeated", k)
		}
	}
	c, ok := s.client(q.Get("client_id"))
	if !ok {
		return authzRequest{}, errors.New("unknown client_id")
	}
	i := slices.Index(c.RedirectURIs, q.Get("redirect_uri"))
	if i < 0 {
		return authzRequest{}, errors.New("redirect_uri is not registered for the client")
	}
	scope := q.Get("scope")
	switch {
	case q.Get("response_type") != "code":
		return authzRequest{}, errors.New("response_type must be code")
	case len(scope) > maxScopeBytes || !slices.Contains(strings.Fields(scope), "openid"):
		return authzRequest{}, errors.New("scope must include openid")
	case q.Get("code_challenge_method") != "S256" || !codeChallengeRE.MatchString(q.Get("code_challenge")):
		return authzRequest{}, errors.New("PKCE S256 is required")
	case !boundedText(q.Get("state")):
		return authzRequest{}, errors.New("state is required, at most 4 KB of text")
	case !boundedText(q.Get("nonce")):
		return authzRequest{}, errors.New("nonce is required, at most 4 KB of text")
	}
	scopes := scopeKeycloak
	switch q.Get(membaSessionParam) {
	case "":
	case "1":
		scopes = scopeMembaSession
	default:
		return authzRequest{}, fmt.Errorf("%s must be 1 or absent", membaSessionParam)
	}
	// RedirectURI is the registered string, equal to the query's: every
	// redirect goes to a configured URI, never to request input.
	return authzRequest{
		ClientID:      c.ClientID,
		RedirectURI:   c.RedirectURIs[i],
		State:         q.Get("state"),
		Nonce:         q.Get("nonce"),
		CodeChallenge: q.Get("code_challenge"),
		Scopes:        scopes,
	}, nil
}

// boundedText is a non-empty UTF-8 text of at most maxStateBytes with no
// control character.
func boundedText(v string) bool {
	if v == "" || len(v) > maxStateBytes || !utf8.ValidString(v) {
		return false
	}
	return strings.IndexFunc(v, unicode.IsControl) < 0
}

// authorize serves the signing page for a valid request, and an error page
// (never a redirect) for an invalid one. A valid request with prompt=none is
// sent back to its registered redirect URI with an error.
func (s *Server) authorize(w http.ResponseWriter, r *http.Request) {
	if !s.allowIP(r, PageBucket) {
		http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, err := s.parseAuthorize(r.URL.Query())
	if err != nil {
		slog.Info("idp: authorize refused", "reason", err.Error())
		s.page.errorPage(w, http.StatusBadRequest)
		return
	}
	if prompts := strings.Fields(r.URL.Query().Get("prompt")); slices.Contains(prompts, "none") {
		// Every login needs a wallet signature: a silent login cannot
		// succeed, so the client gets login_required (OIDC Core 3.1.2.6),
		// or invalid_request when none comes with another value (3.1.2.1),
		// on its registered redirect URI, which parseAuthorize checked.
		code := "login_required"
		if len(prompts) > 1 {
			code = "invalid_request"
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, redirectWith(req.RedirectURI, url.Values{"error": {code}, "state": {req.State}}), http.StatusFound)
		return
	}
	s.page.signingPage(w, pageData{Query: r.URL.RawQuery, Origin: s.cfg.Issuer, MembaSession: req.Scopes == scopeMembaSession})
}

// script serves the signing page's script.
func (s *Server) script(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write(s.page.script)
}

// readJSON reads a POST of application/json into v, refusing unknown fields
// and anything after the value.
func readJSON(w http.ResponseWriter, r *http.Request, v any) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, errInvalidRequest)
		return false
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, errInvalidRequest)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSONBody))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return false
	}
	if _, err := dec.Token(); err != io.EOF {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return false
	}
	return true
}

type startRequest struct {
	Query   string `json:"query"`
	Address string `json:"address"`
	ChainID string `json:"chain_id"`
}

type startResponse struct {
	RequestID string `json:"request_id"`
	Payload   string `json:"payload"`
	ExpiresIn int    `json:"expires_in"`
}

// start opens a sign-in attempt: it binds the authorize request, the wallet
// address and chain to a fresh broker_tx_id and to this browser (cookie), and
// returns the payload the wallet must sign.
func (s *Server) start(w http.ResponseWriter, r *http.Request) {
	if !s.allowIP(r, PageBucket) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var in startRequest
	if !readJSON(w, r, &in) {
		return
	}
	q, err := url.ParseQuery(in.Query)
	if err != nil {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	req, err := s.parseAuthorize(q)
	if err != nil || !auth.IsCanonicalGnoAddress(in.Address) {
		writeError(w, http.StatusBadRequest, errInvalidRequest)
		return
	}
	policy := s.deps.WalletPolicy(r.Context())
	if !policy.HasAcceptedChains() || !chainIDRE.MatchString(in.ChainID) || policy.CheckChain(in.ChainID) != nil {
		writeError(w, http.StatusBadRequest, errChainRefused)
		return
	}

	id, err1 := randomToken(32)
	cookie, err2 := randomToken(32)
	nonce, err3 := randomToken(32)
	if err := errors.Join(err1, err2, err3); err != nil {
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	now := s.now().UTC().Truncate(time.Second)
	expires := now.Add(RequestLifetime)
	payload, err := buildPayload(payloadFields{
		Origin: s.cfg.Issuer, Scopes: req.Scopes, ChainID: in.ChainID, Address: in.Address,
		Session: id, Nonce: nonce, ExpiresAt: expires,
	})
	if err != nil {
		slog.Error("idp: payload", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	s.pruneBatch(r.Context(), now)
	clientNet := s.clientNet(r)
	// One statement counts and inserts, so concurrent starts cannot pass the
	// caps together.
	res, err := s.deps.DB.ExecContext(r.Context(), `INSERT INTO idp_auth_requests
		(id, client_id, redirect_uri, state, oidc_nonce, code_challenge, scopes, cookie_hash,
		 address, chain_id, payload, payload_nonce, status, created_at, expires_at, client_net)
		SELECT ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'started', ?, ?, ?
		WHERE (SELECT COUNT(*) FROM idp_auth_requests WHERE expires_at > ?) < ?
		  AND (SELECT COUNT(*) FROM idp_auth_requests
		       WHERE client_net = ? AND status = 'started' AND expires_at > ?) < ?`,
		id, req.ClientID, req.RedirectURI, req.State, req.Nonce, req.CodeChallenge, req.Scopes, sha256Hex(cookie),
		in.Address, in.ChainID, payload, nonce, now.Unix(), expires.Unix(), clientNet,
		now.Unix(), maxAuthRequests, clientNet, now.Unix(), maxStartedPerNetwork)
	var stored int64
	if err == nil {
		stored, err = res.RowsAffected()
	}
	if err != nil {
		slog.Error("idp: store auth request", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	if stored != 1 {
		var started int
		err := s.deps.DB.QueryRowContext(r.Context(), `SELECT COUNT(*) FROM idp_auth_requests
			WHERE client_net = ? AND status = 'started' AND expires_at > ?`, clientNet, now.Unix()).Scan(&started)
		if err == nil && started >= maxStartedPerNetwork {
			writeError(w, http.StatusTooManyRequests, "rate_limited")
			return
		}
		slog.Warn("idp: sign-in attempts at the cap, start refused", "max", maxAuthRequests)
		writeError(w, http.StatusServiceUnavailable, errUnavailable)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: txCookieName(id), Value: cookie, Path: "/", MaxAge: int((RequestLifetime + CancelGrace) / time.Second),
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, startResponse{RequestID: id, Payload: payload, ExpiresIn: int(RequestLifetime / time.Second)})
}

// clearTxCookie expires the cookie of attempt id once the attempt is over,
// so that a browser does not carry one cookie per past attempt.
func clearTxCookie(w http.ResponseWriter, id string) {
	http.SetCookie(w, &http.Cookie{
		Name: txCookieName(id), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

// authRequest is a stored sign-in attempt.
type authRequest struct {
	ID, ClientID, RedirectURI, State, OIDCNonce, CodeChallenge, Scopes string
	CookieHash, Address, ChainID, Payload, PayloadNonce, Status        string
	ExpiresAt                                                          int64
}

// requestFor loads the attempt id and checks it belongs to this browser.
func (s *Server) requestFor(r *http.Request, id string) (authRequest, int, string) {
	if !tokenRE.MatchString(id) {
		return authRequest{}, http.StatusBadRequest, errInvalidRequest
	}
	c, err := r.Cookie(txCookieName(id))
	if err != nil || !tokenRE.MatchString(c.Value) {
		return authRequest{}, http.StatusBadRequest, errInvalidRequest
	}
	var a authRequest
	err = s.deps.DB.QueryRowContext(r.Context(), `SELECT id, client_id, redirect_uri, state, oidc_nonce,
		code_challenge, scopes, cookie_hash, address, chain_id, payload, payload_nonce, status, expires_at
		FROM idp_auth_requests WHERE id = ?`, id).Scan(&a.ID, &a.ClientID, &a.RedirectURI, &a.State,
		&a.OIDCNonce, &a.CodeChallenge, &a.Scopes, &a.CookieHash, &a.Address, &a.ChainID, &a.Payload,
		&a.PayloadNonce, &a.Status, &a.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return authRequest{}, http.StatusBadRequest, errInvalidRequest
	}
	if err != nil {
		slog.Error("idp: load auth request", "error", err)
		return authRequest{}, http.StatusInternalServerError, errServer
	}
	if subtle.ConstantTimeCompare([]byte(sha256Hex(c.Value)), []byte(a.CookieHash)) != 1 {
		return authRequest{}, http.StatusBadRequest, errInvalidRequest
	}
	if a.Status != "started" {
		return authRequest{}, http.StatusBadRequest, errRequestFinished
	}
	return a, 0, ""
}

type completeRequest struct {
	RequestID string          `json:"request_id"`
	Proof     json.RawMessage `json:"proof"`
}

type redirectResponse struct {
	RedirectURI string `json:"redirect_uri"`
}

// complete checks the wallet's sign-data proof of the attempt's payload and,
// in one transaction, consumes its nonce and issues the authorization code
// (plus the pending memba session when the payload's scopes hold
// memba-session).
func (s *Server) complete(w http.ResponseWriter, r *http.Request) {
	if !s.allowIP(r, PageBucket) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var in completeRequest
	if !readJSON(w, r, &in) {
		return
	}
	a, status, code := s.requestFor(r, in.RequestID)
	if status != 0 {
		writeError(w, status, code)
		return
	}
	now := s.now()
	if now.Unix() >= a.ExpiresAt {
		writeError(w, http.StatusBadRequest, errRequestExpired)
		return
	}
	proof, err := auth.ParseSignDataProof(in.Proof)
	if err != nil {
		writeError(w, http.StatusBadRequest, errInvalidProof)
		return
	}
	nonce, err := base64.RawURLEncoding.DecodeString(a.PayloadNonce)
	if err != nil {
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	expiresAt := time.Unix(a.ExpiresAt, 0)
	_, err = auth.CheckWalletProof(auth.WalletProof{
		PubKey:          proof.PubKey,
		Signature:       proof.Signature,
		ExpectedAddress: a.Address,
		ChainID:         a.ChainID,
		NonceExpiresAt:  expiresAt,
		Document:        auth.SignDataDocument{Origin: s.cfg.Issuer, Purpose: Purpose, Data: a.Payload, Nonce: nonce, Signed: proof.Signed},
	}, s.deps.WalletPolicy(r.Context()))
	if err != nil {
		slog.Info("idp: proof refused", "request", a.ID, "error", err.Error())
		writeError(w, http.StatusBadRequest, errInvalidProof)
		return
	}

	codeValue, err := randomToken(32)
	if err != nil {
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	if err := s.issueCode(r, a, codeValue, nonce, expiresAt, now); err != nil {
		if errors.Is(err, errNotStarted) || errors.Is(err, auth.ErrChallengeUsed) {
			writeError(w, http.StatusBadRequest, errRequestFinished)
			return
		}
		slog.Error("idp: issue code", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	clearTxCookie(w, a.ID)
	writeJSON(w, http.StatusOK, redirectResponse{RedirectURI: redirectWith(a.RedirectURI, url.Values{"code": {codeValue}, "state": {a.State}})})
}

var errNotStarted = errors.New("auth request is no longer started")

// issueCode marks the attempt signed, consumes its payload nonce and stores
// its code (and the pending memba session) in one transaction: a failure
// spends nothing, a used nonce gives auth.ErrChallengeUsed.
func (s *Server) issueCode(r *http.Request, a authRequest, code string, nonce []byte, nonceExpiresAt, now time.Time) error {
	tx, err := s.deps.DB.BeginTx(r.Context(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(r.Context(), `UPDATE idp_auth_requests SET status = 'signed'
		WHERE id = ? AND status = 'started' AND expires_at > ?`, a.ID, now.Unix())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil {
		return err
	} else if n != 1 {
		return errNotStarted
	}
	if fresh, err := s.deps.ConsumeNonceTx(r.Context(), tx)(nonce, nonceExpiresAt); err != nil {
		return err
	} else if !fresh {
		return auth.ErrChallengeUsed
	}
	if _, err := tx.ExecContext(r.Context(), `INSERT INTO idp_codes
		(code_hash, request_id, client_id, redirect_uri, code_challenge, oidc_nonce, sub, address, chain_id, auth_time, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sha256Hex(code), a.ID, a.ClientID, a.RedirectURI, a.CodeChallenge, a.OIDCNonce, s.subject(a.Address),
		a.Address, a.ChainID, now.Unix(), now.Add(CodeLifetime).Unix()); err != nil {
		return err
	}
	if a.Scopes == scopeMembaSession {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO idp_pending_sessions
			(broker_tx_id, address, chain_id, status, expires_at) VALUES (?, ?, ?, 'pending', ?)`,
			a.ID, a.Address, a.ChainID, now.Add(PendingSessionLifetime).Unix()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// subject is the ID token sub of address: HMAC-SHA256(subject secret,
// address), base64url. Opaque and stable while the secret is kept.
func (s *Server) subject(address string) string {
	m := hmac.New(sha256.New, s.cfg.SubjectSecret)
	_, _ = m.Write([]byte(address))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

type cancelRequest struct {
	RequestID string `json:"request_id"`
}

// cancel aborts a started attempt (user refusal, wallet or network switch,
// timeout) and sends the broker access_denied. An expired attempt may still be
// cancelled, so that a timeout reaches Keycloak. No code and no pending memba
// session is ever created for it.
func (s *Server) cancel(w http.ResponseWriter, r *http.Request) {
	if !s.allowIP(r, PageBucket) {
		writeError(w, http.StatusTooManyRequests, "rate_limited")
		return
	}
	var in cancelRequest
	if !readJSON(w, r, &in) {
		return
	}
	a, status, code := s.requestFor(r, in.RequestID)
	if status != 0 {
		writeError(w, status, code)
		return
	}
	res, err := s.deps.DB.ExecContext(r.Context(), `UPDATE idp_auth_requests SET status = 'aborted'
		WHERE id = ? AND status = 'started'`, a.ID)
	if err != nil {
		slog.Error("idp: cancel", "error", err)
		writeError(w, http.StatusInternalServerError, errServer)
		return
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		writeError(w, http.StatusBadRequest, errRequestFinished)
		return
	}
	clearTxCookie(w, a.ID)
	writeJSON(w, http.StatusOK, redirectResponse{RedirectURI: redirectWith(a.RedirectURI, url.Values{"error": {"access_denied"}, "state": {a.State}})})
}

// redirectWith adds params to a registered redirect URI.
func redirectWith(redirectURI string, params url.Values) string {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return redirectURI // registered URIs are validated at startup
	}
	q := u.Query()
	for k, v := range params {
		q[k] = v
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// payloadFields are the values of the signed payload.
type payloadFields struct {
	Origin, Scopes, ChainID, Address, Session, Nonce string
	ExpiresAt                                        time.Time
}

// buildPayload writes the ADR-003 v1 payload: LF-separated, no trailing LF,
// every value checked against its grammar so that none can add a line.
func buildPayload(f payloadFields) (string, error) {
	switch {
	case auth.CheckSignDataOrigin(f.Origin) != nil:
		return "", errors.New("payload origin")
	case f.Scopes != scopeKeycloak && f.Scopes != scopeMembaSession:
		return "", errors.New("payload scopes")
	case !chainIDRE.MatchString(f.ChainID):
		return "", errors.New("payload chain id")
	case !auth.IsCanonicalGnoAddress(f.Address):
		return "", errors.New("payload address")
	case !tokenRE.MatchString(f.Session) || !tokenRE.MatchString(f.Nonce):
		return "", errors.New("payload session or nonce")
	}
	return strings.Join([]string{
		payloadHeader,
		"origin=" + f.Origin,
		"purpose=" + Purpose,
		"scopes=" + f.Scopes,
		"operation=" + payloadOperation,
		"chain_id=" + f.ChainID,
		"address=" + f.Address,
		"session=" + f.Session,
		"nonce=" + f.Nonce,
		"expires_at=" + f.ExpiresAt.UTC().Format(payloadTimeFormat),
	}, "\n"), nil
}
