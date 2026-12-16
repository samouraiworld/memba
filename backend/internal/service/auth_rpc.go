package service

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"log/slog"

	"connectrpc.com/connect"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
)

// ─── Auth RPCs ────────────────────────────────────────────────────

func (s *MultisigService) GetChallenge(
	_ context.Context,
	req *connect.Request[membav1.GetChallengeRequest],
) (*connect.Response[membav1.GetChallengeResponse], error) {
	pubkeyJSON := req.Msg.GetUserPubkeyJson()
	// AUTH-CHAINID-01: prefer the client-supplied chain_id; fall back to the
	// server's configured chain. Clients pre-PR0b don't send chain_id, hence
	// the fallback during the 24h grace window.
	chainID := req.Msg.GetChainId()
	if chainID == "" {
		chainID = s.chainID
	}
	slog.Info("GetChallenge called", "has_pubkey", pubkeyJSON != "", "chain_id", chainID)
	challenge, err := auth.MakeChallenge(s.privateKey, auth.DefaultChallengeDuration, pubkeyJSON, chainID)
	if err != nil {
		return nil, internalError("internal", err)
	}
	return connect.NewResponse(&membav1.GetChallengeResponse{Challenge: challenge}), nil
}

func (s *MultisigService) GetToken(
	ctx context.Context,
	req *connect.Request[membav1.GetTokenRequest],
) (*connect.Response[membav1.GetTokenResponse], error) {
	slog.Info("GetToken called")
	// Pass server's default chainID for the AUTH-CHAINID-01 grace fallback, and
	// the accepted set so a login for a chain we do not serve is refused HERE
	// (F-29) rather than minting a token that ValidateToken then rejects on
	// every call for the rest of its lifetime.
	token, err := auth.MakeToken(s.privateKey, s.publicKey, auth.DefaultTokenDuration, req.Msg.GetInfoJson(), req.Msg.GetUserSignature(), s.WalletLoginPolicy(ctx))
	if errors.Is(err, errLoginNonceStore) {
		return nil, internalError("login nonce", err)
	}
	if err != nil {
		slog.Warn("GetToken: auth failed", "error", err)
		return nil, tokenDenied(err)
	}
	return connect.NewResponse(&membav1.GetTokenResponse{AuthToken: token}), nil
}

// WalletLoginPolicy is the policy every Gno wallet proof is checked against:
// the direct login (GetToken) and the OIDC micro-IdP use the same accepted
// chains and the same single-use nonce store (adena_used_nonces).
func (s *MultisigService) WalletLoginPolicy(ctx context.Context) auth.LoginPolicy {
	return auth.LoginPolicy{
		Domains:          s.loginDomains,
		ConsumeNonce:     s.consumeLoginNonce(ctx),
		DefaultChainID:   s.chainID,
		AcceptedChainIDs: s.acceptedChainIDs,
	}
}

// errLoginNonceStore marks a failure of the used-nonce table itself: nothing
// was decided about the login, so it is an internal error, not a denial.
var errLoginNonceStore = errors.New("login nonce store")

// consumeLoginNonce marks a Gno login challenge nonce used in
// adena_used_nonces. The primary key decides: of two submissions of the same
// signed challenge, concurrent or after a restart, exactly one inserts the row.
func (s *MultisigService) consumeLoginNonce(ctx context.Context) auth.ConsumeNonceFunc {
	return consumeLoginNonceOn(ctx, s.db)
}

// ConsumeLoginNonceTx is the same used-nonce store, written in tx: the IdP
// consumes a payload nonce in the transaction that issues its code, so that a
// failed issue leaves the nonce usable.
func ConsumeLoginNonceTx(ctx context.Context, tx *sql.Tx) auth.ConsumeNonceFunc {
	return consumeLoginNonceOn(ctx, tx)
}

// nonceExecer is a *sql.DB or a *sql.Tx.
type nonceExecer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

func consumeLoginNonceOn(ctx context.Context, db nonceExecer) auth.ConsumeNonceFunc {
	return func(nonce []byte, expiresAt time.Time) (bool, error) {
		res, err := db.ExecContext(ctx,
			`INSERT INTO adena_used_nonces (nonce, expires_at) VALUES (?, ?) ON CONFLICT(nonce) DO NOTHING`,
			base64.StdEncoding.EncodeToString(nonce), expiresAt.Unix())
		if err != nil {
			return false, fmt.Errorf("%w: %w", errLoginNonceStore, err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return false, fmt.Errorf("%w: %w", errLoginNonceStore, err)
		}
		return n == 1, nil
	}
}

// PruneLoginNonces deletes used-nonce rows whose challenge has expired, so
// can no longer be presented. Safe to call at any time.
func (s *MultisigService) PruneLoginNonces(ctx context.Context) error {
	// Keep each row one challenge lifetime past its expiry, so a request that
	// validated the challenge just before it expired cannot race the prune
	// and find its nonce gone.
	cutoff := time.Now().Add(-auth.DefaultChallengeDuration).Unix()
	_, err := s.db.ExecContext(ctx, `DELETE FROM adena_used_nonces WHERE expires_at < ?`, cutoff)
	return err
}

// tokenDenied maps a MakeToken failure to its wire error. Deliberately
// message-less (2026-02 audit hygiene: auth internals never reach clients),
// with ONE narrow exception: the session-account rejection surfaces
// auth.SessionRejectCode — the bare code and nothing else — so the UI can tell
// the user to switch off a session account instead of dead-ending on a
// generic. The code names no env var and discloses nothing actionable (the
// strict/lenient opt-in hint stays in server logs only).
func tokenDenied(err error) *connect.Error {
	// A replayed challenge: the signed login was already exchanged for a
	// session. PermissionDenied and message-less, like any other denial:
	// the frontend logs the user out on Unauthenticated, so a double submit
	// must not end the session the first submit just opened.
	if errors.Is(err, auth.ErrChallengeUsed) {
		return connect.NewError(connect.CodePermissionDenied, nil)
	}
	if err != nil && strings.Contains(err.Error(), auth.SessionRejectCode) {
		return connect.NewError(connect.CodePermissionDenied, errors.New(auth.SessionRejectCode))
	}
	// F-29: same narrow exception, same reasoning. The UI needs to distinguish
	// "your wallet is on the wrong network" — which the user can fix in one
	// click — from a generic denial they can only stare at. The bare code
	// names no env var and does not reveal which chains we accept.
	if err != nil && strings.Contains(err.Error(), auth.ChainMismatchCode) {
		return connect.NewError(connect.CodePermissionDenied, errors.New(auth.ChainMismatchCode))
	}
	// Third narrow exception: an untransacted wallet on an enforced-auth chain.
	// Equally self-serviceable — one on-chain tx registers the key — and, post
	// chain-reset, the FIRST login of every user lands here, so a generic
	// denial would dead-end the entire userbase. Bare code only; the UI turns
	// it into the Activate-wallet flow.
	if err != nil && strings.Contains(err.Error(), auth.ActivationRequiredCode) {
		return connect.NewError(connect.CodePermissionDenied, errors.New(auth.ActivationRequiredCode))
	}
	return connect.NewError(connect.CodePermissionDenied, nil)
}

// sigVerifyDenied maps an enforce-mode multisig signature-verification failure
// (tx_rpc.go A3 path) to its wire error. The verifier's reason — sign-bytes
// reconstruction internals — stays in the adjacent log line; the wire carries
// only static, actionable copy: useless to a forger probing the reconstruction,
// sufficient for a legitimate signer whose wallet produced a stale signature.
func sigVerifyDenied() *connect.Error {
	return connect.NewError(connect.CodeInvalidArgument,
		errors.New("signature verification failed — re-sign the transaction and try again"))
}
