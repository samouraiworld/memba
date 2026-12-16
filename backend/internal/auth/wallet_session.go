package auth

import "errors"

// Outcomes of a wallet session exchange (ADR-003, one-signature rule): the
// memba session that one Adena signature asked for, opened from the verified
// Keycloak ID token of the login that signature made. Any other error is an
// internal failure, and no session is opened either.
var (
	// ErrWalletSessionRefused: the ID token, or the pending session it names,
	// does not open a session. Final for this token.
	ErrWalletSessionRefused = errors.New("wallet session refused")
	// ErrWalletSessionUnavailable: the Keycloak realm could not be asked for
	// the keys that check the ID token. Nothing was decided or consumed.
	ErrWalletSessionUnavailable = errors.New("wallet session: keycloak realm unavailable")
)
