//go:build !keycloak_e2e

package idp

import "github.com/go-jose/go-jose/v4"

// mutateIDToken returns the claims unchanged. The keycloak_e2e build replaces
// it with a hook that the Keycloak end-to-end test uses to emit broken ID
// tokens (idtoken_mutator_e2e.go); no other build contains that hook.
func mutateIDToken(claims []byte, _ *jose.SigningKey, _ *jose.SignerOptions) []byte { return claims }
