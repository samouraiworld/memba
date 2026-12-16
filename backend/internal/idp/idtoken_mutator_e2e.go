//go:build keycloak_e2e

package idp

import (
	"sync/atomic"

	"github.com/go-jose/go-jose/v4"
)

// IDTokenMutator rewrites an ID token before it is signed: its JSON claims,
// the signing key and kid, and the header options.
type IDTokenMutator func(claims []byte, key *jose.SigningKey, opts *jose.SignerOptions) []byte

// idTokenMutator, when set, applies to every ID token the IdP signs.
// Test-only: this file is compiled only with the keycloak_e2e build tag, so
// that the end-to-end test can show Keycloak refusing a token with a wrong
// iss, aud or nonce, an expired one, or one signed under an unknown kid.
var idTokenMutator atomic.Pointer[IDTokenMutator]

func mutateIDToken(claims []byte, key *jose.SigningKey, opts *jose.SignerOptions) []byte {
	if f := idTokenMutator.Load(); f != nil {
		return (*f)(claims, key, opts)
	}
	return claims
}
