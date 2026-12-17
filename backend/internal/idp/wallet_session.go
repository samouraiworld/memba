package idp

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// WalletSessions opens the memba session one Adena signature asked for
// (ADR-003 one-signature rule, invariants 1 to 3): never from the signature
// alone, only once the realm's ID token for the login that signature made
// comes back and names the same sign-in attempt (broker_tx_id) and wallet
// (gno_address) as a pending session that complete recorded. Each pending
// session opens at most one memba session; an aborted or expired one, none.
type WalletSessions struct {
	kc  *keycloakVerifier
	db  *sql.DB
	now func() time.Time
}

// WalletSessionDeps are what WalletSessions needs beyond the configuration.
type WalletSessionDeps struct {
	DB *sql.DB
	// HTTPClient asks the Keycloak realm for discovery and keys. nil uses a
	// client with a 10 s timeout.
	HTTPClient *http.Client
	// Now defaults to time.Now.
	Now func() time.Time
}

// NewWalletSessions returns the exchange for cfg's Keycloak realm and client
// (MEMBA_KEYCLOAK_ISSUER, MEMBA_KEYCLOAK_CLIENT_ID). It makes no request: the
// realm is discovered on the first exchange.
func NewWalletSessions(cfg Config, deps WalletSessionDeps) (*WalletSessions, error) {
	if !cfg.Enabled() || cfg.KeycloakIssuer == "" || cfg.KeycloakClientID == "" {
		return nil, errKeycloakNotConfigured
	}
	if deps.DB == nil {
		return nil, errors.New("idp: wallet sessions need the database")
	}
	now := deps.Now
	if now == nil {
		now = time.Now
	}
	return &WalletSessions{
		kc:  newKeycloakVerifier(cfg.KeycloakIssuer, cfg.KeycloakClientID, deps.HTTPClient, now),
		db:  deps.DB,
		now: now,
	}, nil
}

// ClaimWalletSession verifies a Keycloak ID token and, in one transaction,
// turns the pending session it names into a minted one: the row for its
// broker_tx_id must hold its gno_address, be pending and not expired. The
// row then records the Keycloak (iss, sub, sid) and lives as long as the
// session (lifetime), so that the hourly prune keeps it. It returns the
// wallet and chain to mint the memba session for. checkChain, if not nil,
// vets the row's chain before the transaction commits: its error is
// returned and the session stays pending.
//
// Errors: auth.ErrWalletSessionRefused (bad token, no such pending session,
// already minted, aborted, expired, other wallet), auth.ErrWalletSessionUnavailable
// (realm not reachable for discovery or its keys), anything else is a store
// failure.
func (w *WalletSessions) ClaimWalletSession(ctx context.Context, keycloakIDToken string, lifetime time.Duration, checkChain func(chainID string) error) (address, chainID string, err error) {
	if lifetime <= 0 {
		return "", "", errors.New("idp: wallet session lifetime must be positive")
	}
	// The ID token is a bearer credential here: whoever presents it while its
	// pending session is claimable gets the memba session. The frontend must
	// exchange it at once and never store it; the exchange is one-time (the
	// row turns minted) and bounded by adena_auth_time, at most
	// adenaProofMaxAge (5 min) after the wallet signed.
	id, err := w.kc.Verify(ctx, keycloakIDToken)
	if err != nil {
		return "", "", err
	}
	now := w.now()
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return "", "", fmt.Errorf("idp: wallet session: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// One statement decides: of two exchanges of the same pending session,
	// concurrent or not, only one finds it pending.
	err = tx.QueryRowContext(ctx, `UPDATE idp_pending_sessions
		SET status = 'minted', minted_at = ?, kc_iss = ?, kc_sub = ?, kc_sid = ?, expires_at = ?
		WHERE broker_tx_id = ? AND address = ? AND status = 'pending' AND expires_at > ?
		RETURNING chain_id`,
		now.Unix(), id.Issuer, id.Subject, sql.NullString{String: id.SessionID, Valid: id.SessionID != ""},
		now.Add(lifetime).Unix(), id.BrokerTxID, id.GnoAddress, now.Unix()).Scan(&chainID)
	if errors.Is(err, sql.ErrNoRows) {
		reason := w.refusalReason(ctx, tx, id, now)
		return "", "", refused("pending session: %s", reason)
	}
	if err != nil {
		return "", "", fmt.Errorf("idp: wallet session: %w", err)
	}
	if checkChain != nil {
		if err := checkChain(chainID); err != nil {
			return "", "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", "", fmt.Errorf("idp: wallet session: %w", err)
	}
	return id.GnoAddress, chainID, nil
}

// refusalReason says, for the log only, why no pending session matched.
func (w *WalletSessions) refusalReason(ctx context.Context, tx *sql.Tx, id KeycloakIdentity, now time.Time) string {
	var address, status string
	var expiresAt int64
	err := tx.QueryRowContext(ctx, `SELECT address, status, expires_at FROM idp_pending_sessions WHERE broker_tx_id = ?`,
		id.BrokerTxID).Scan(&address, &status, &expiresAt)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "none for this broker_tx_id"
	case err != nil:
		slog.Error("idp: wallet session lookup", "error", err)
		return "lookup failed"
	case address != id.GnoAddress:
		return "gno_address differs"
	case status != "pending":
		return "status " + status
	case now.Unix() >= expiresAt:
		return "expired"
	}
	return "changed concurrently"
}
