package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"connectrpc.com/connect"
	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/metrics"
)

// WalletSessionClaimer verifies the Keycloak ID token of a login through the
// Adena IdP and spends the pending memba session it names (idp.WalletSessions).
// It returns the wallet address and chain the session is for. Errors:
// auth.ErrWalletSessionRefused, auth.ErrWalletSessionUnavailable, or any
// other for a store failure. lifetime is the session's: the claimer keeps its
// record that long. checkChain vets the session's chain before it is spent;
// its error is returned as is and the session stays claimable.
type WalletSessionClaimer interface {
	ClaimWalletSession(ctx context.Context, keycloakIDToken string, lifetime time.Duration, checkChain func(chainID string) error) (address, chainID string, err error)
}

// SetWalletSessions turns GetWalletSessionToken on. Wired in cmd/memba when the
// Adena IdP and its Keycloak realm are configured; nil turns it off.
func (s *MultisigService) SetWalletSessions(c WalletSessionClaimer) {
	s.walletSessions = c
}

// GetWalletSessionToken opens the memba session one Adena signature asked for
// (ADR-003 one-signature rule): the Keycloak ID token proves the login that
// signature made; the claimer spends the matching pending session, once. The
// token is minted as GetToken mints one, for the same wallet and chain, with
// the same lifetime; no second wallet signature is asked for.
func (s *MultisigService) GetWalletSessionToken(
	ctx context.Context,
	req *connect.Request[membav1.GetWalletSessionTokenRequest],
) (*connect.Response[membav1.GetWalletSessionTokenResponse], error) {
	if s.walletSessions == nil {
		return nil, connect.NewError(connect.CodeUnimplemented, nil)
	}
	// The chain policy of every Gno login (F-29): never mint a token that
	// ValidateToken would refuse. The chain was accepted when the sign-in
	// started; this only matters if the accepted set changed since. It is
	// checked before the pending session is spent, so such a change does not
	// burn it.
	policy := s.WalletLoginPolicy(ctx)
	var chainErr error
	var refusedChain string
	address, chainID, err := s.walletSessions.ClaimWalletSession(ctx, req.Msg.GetKeycloakIdToken(), auth.DefaultTokenDuration,
		func(chainID string) error {
			chainErr, refusedChain = policy.CheckChain(chainID), chainID
			return chainErr
		})
	switch {
	case chainErr != nil:
		walletSessionLogin("chain_mismatch", "", refusedChain)
		return nil, tokenDenied(chainErr)
	case errors.Is(err, auth.ErrWalletSessionUnavailable):
		slog.Warn("wallet session: keycloak unavailable", "error", err)
		walletSessionLogin("unavailable", "", "")
		return nil, connect.NewError(connect.CodeUnavailable, nil)
	case errors.Is(err, auth.ErrWalletSessionRefused):
		// Message-less, like every other login denial. PermissionDenied, not
		// Unauthenticated: the frontend signs out on the latter.
		slog.Warn("wallet session: refused", "reason", err.Error())
		walletSessionLogin("refused", "", "")
		return nil, connect.NewError(connect.CodePermissionDenied, nil)
	case err != nil:
		return nil, internalError("wallet session", err)
	}
	// And after the claim, whatever the claimer did.
	if err := policy.CheckChain(chainID); err != nil {
		walletSessionLogin("chain_mismatch", address, chainID)
		return nil, tokenDenied(err)
	}
	token, err := auth.MintToken(s.privateKey, address, chainID, auth.DefaultTokenDuration)
	if err != nil {
		return nil, internalError("wallet session token", err)
	}
	walletSessionLogin("minted", address, chainID)
	return connect.NewResponse(&membav1.GetWalletSessionTokenResponse{AuthToken: token}), nil
}

// walletSessionLogin records the auth_login gate signal of a wallet session
// exchange, as GetToken and GetSiweToken record theirs.
func walletSessionLogin(result, addr, chainID string) {
	metrics.AuthLoginTotal.WithLabelValues("wallet_session_" + result).Inc()
	slog.Info("auth_login", "metric", "auth_login", "result", "wallet_session_"+result, "address", addr, "chain_id", chainID)
}
