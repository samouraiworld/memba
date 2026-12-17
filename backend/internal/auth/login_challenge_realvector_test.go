package auth

import (
	"encoding/base64"
	"testing"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"
)

// Legacy real Adena login signature captured from production memba-backend logs
// (2026-06-23) that returned result=signed_invalid. Signed over the legacy memo,
// which named no site domain; kept as a negative test. Non-sensitive: a single-use,
// non-broadcast login-challenge signature over a public pubkey/address — it leaks
// no private key and cannot be replayed (the nonce is one-shot + server-bound).
//
// Guards that LoginChallengeSignBytes reconstructs the EXACT doc Adena signs.
// Adena's signing pipeline (adena-module sign-gno-document.ts) proto-roundtrips
// each msg (MsgCall.decode -> MsgCall.toJSON, messages.ts:50-60): ts-proto OMITS
// an empty repeated `args` but EMITS empty scalar `send`/`max_deposit`. The login
// doc therefore has no `args` key — not "args":null.
const (
	realLoginAddr     = "g187sfsghc9tqayr5rgdmpy2tetnq9ttluxuk79h"
	realLoginNonceB64 = "MP5b2kinL5shAbw8hK7YZwXd41j9Vho5vl8BLP0uTDM="
	realLoginChainID  = "test-13"
	realLoginPubKey   = `{"type":"tendermint/PubKeySecp256k1","value":"A11OyvOPLagDVsrHEKIBIExVRF5lt7wVCj+fUZRBL1/t"}`
	realLoginSigB64   = "0e75YMVunc5Ummsmy9gw2DeJbhunVFwseiFi6f6+TidWNFxOgXticXoIGtUkCoeSSHhs9SD7yyuh10h8bP7U3A=="
)

// legacyLoginMemoDomain reproduces the memo every login signed before the memo
// named the site domain: "Login to Memba Multisig Service | nonce: …". It is
// not a host name, so ParseLoginDomains can never list it.
const legacyLoginMemoDomain = "Memba Multisig Service"

// The old vector still matches the doc shape: signed over the legacy memo, it
// verifies. This is what keeps the negative test below meaningful.
func TestLoginChallengeSignBytes_LegacyRealAdenaVectorShape(t *testing.T) {
	pub, nonce := realLegacyVector(t)
	if _, err := VerifyLoginChallengeSignature(pub, []string{legacyLoginMemoDomain}, realLoginChainID, realLoginAddr, nonce, realLoginSigB64); err != nil {
		sb, _ := LoginChallengeSignBytes(legacyLoginMemoDomain, realLoginChainID, realLoginAddr, nonce)
		t.Fatalf("legacy Adena login signature did NOT verify over the legacy memo: %v\nreconstructed sign-bytes: %s", err, string(sb))
	}
}

// A signature over the legacy memo (no site domain) is refused: the memo must
// name a listed domain.
func TestLoginChallengeSignBytes_LegacyRealAdenaVectorRefused(t *testing.T) {
	pub, nonce := realLegacyVector(t)
	if _, err := VerifyLoginChallengeSignature(pub, []string{DefaultLoginDomain, "localhost:5173"}, realLoginChainID, realLoginAddr, nonce, realLoginSigB64); err == nil {
		t.Fatal("a login signed over the legacy memo must be refused")
	}
	if _, err := ParseLoginDomains(legacyLoginMemoDomain); err == nil {
		t.Fatal("the legacy memo text must not be accepted as a login domain")
	}
}

// Real Adena login signature over the current memo ("Login to memba.club |
// nonce: …"), captured 2026-12-15 on gnoland-1 from a maintainer's wallet with
// a locally generated nonce that no server ever issued. Non-sensitive for the
// same reasons as the legacy vector: it cannot open a session anywhere.
const (
	currentLoginAddr     = "g1nvxz94ukmggfx4mlldwae3cpde99qmldtcgm9u"
	currentLoginNonceB64 = "DR3LpVwyahAwmfpLiWL1n5T2xWKcLA9pNzuR4pGdyeA="
	currentLoginChainID  = "gnoland-1"
	currentLoginPubKey   = `{"type":"tendermint/PubKeySecp256k1","value":"A3AZndvA761hHy1k+a2qbF4hmGB0+xGUbhr/279KdrAu"}`
	currentLoginSigB64   = "ffM0K6zCMOHqACmVwpR8ikdh2/12BeeoNZUwInMO2QkwEnbTiUjyY/YcPDMp0s1Cybyu0/4XUMzy8IcjOc9ILQ=="
)

// A real Adena signature over the current memo verifies against the default
// domain, and only against a memo that names that domain.
func TestLoginChallengeSignBytes_RealAdenaVector(t *testing.T) {
	pub, err := ParsePubKeyJSON(currentLoginPubKey)
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}
	addr, err := bech32.ConvertAndEncode("g", pub.Address().Bytes())
	if err != nil || addr != currentLoginAddr {
		t.Fatalf("pubkey derives %q (err %v), want %q", addr, err, currentLoginAddr)
	}
	nonce, err := base64.StdEncoding.DecodeString(currentLoginNonceB64)
	if err != nil {
		t.Fatalf("decode nonce: %v", err)
	}
	domain, err := VerifyLoginChallengeSignature(pub, []string{DefaultLoginDomain}, currentLoginChainID, currentLoginAddr, nonce, currentLoginSigB64)
	if err != nil {
		sb, _ := LoginChallengeSignBytes(DefaultLoginDomain, currentLoginChainID, currentLoginAddr, nonce)
		t.Fatalf("real Adena login signature did NOT verify: %v\nreconstructed sign-bytes: %s", err, string(sb))
	}
	if domain != DefaultLoginDomain {
		t.Fatalf("matched domain %q, want %q", domain, DefaultLoginDomain)
	}
	if _, err := VerifyLoginChallengeSignature(pub, []string{"localhost:5173", legacyLoginMemoDomain}, currentLoginChainID, currentLoginAddr, nonce, currentLoginSigB64); err == nil {
		t.Fatal("a signature over memba.club must not verify for another domain")
	}
	if _, err := VerifyLoginChallengeSignature(pub, []string{DefaultLoginDomain}, "test-13", currentLoginAddr, nonce, currentLoginSigB64); err == nil {
		t.Fatal("a signature over gnoland-1 must not verify for another chain")
	}
}

func realLegacyVector(t *testing.T) (*secp256k1.PubKey, []byte) {
	t.Helper()
	pub, err := ParsePubKeyJSON(realLoginPubKey)
	if err != nil {
		t.Fatalf("parse pubkey: %v", err)
	}
	nonce, err := base64.StdEncoding.DecodeString(realLoginNonceB64)
	if err != nil {
		t.Fatalf("decode nonce: %v", err)
	}
	return pub, nonce
}
