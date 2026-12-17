package main

import (
	"strings"
	"testing"
)

// An enabled but incomplete Adena IdP stops a production server; a disabled
// one changes nothing (idp.ProductionConfigErrors lists each condition).
func TestProductionConfigErrors_IdP(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	base := map[string]string{"FLY_APP_NAME": "memba-backend", "ED25519_SEED": strings.Repeat("ab", 32)}
	if errs := productionConfigErrors(env(base)); len(errs) != 0 {
		t.Fatalf("IdP disabled: want no error, got %v", errs)
	}
	base["MEMBA_IDP_ISSUER"] = "http://wallet-idp.example"
	errs := productionConfigErrors(env(base))
	joined := strings.Join(errs, "\n")
	for _, want := range []string{"IdP: ", "must be https", "MEMBA_IDP_SIGNING_KEY", "MEMBA_IDP_KID", "MEMBA_IDP_CLIENTS",
		"MEMBA_IDP_SUBJECT_SECRET", "MEMBA_KEYCLOAK_ISSUER", "MEMBA_KEYCLOAK_CLIENT_ID"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("want an error naming %q, got %v", want, errs)
		}
	}
	// Off Fly the production checks do not run.
	delete(base, "FLY_APP_NAME")
	if errs := productionConfigErrors(env(base)); len(errs) != 0 {
		t.Fatalf("off Fly: %v", errs)
	}
}
