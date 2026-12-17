package auth

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
)

// proofNonces is an in-memory ConsumeNonceFunc store.
type proofNonces map[string]bool

func (m proofNonces) consume(nonce []byte, _ time.Time) (bool, error) {
	k := string(nonce)
	if m[k] {
		return false, nil
	}
	m[k] = true
	return true, nil
}

const proofOrigin = "https://wallet-idp.example"
const proofPurpose = "samourai-oidc-login"

// testNonce is a challenge nonce, and testData sign-data data that binds it.
var (
	testNonce = bytes.Repeat([]byte{5}, 32)
	testData  = bound("payload", testNonce)
)

// bound is data followed by the line that binds nonce.
func bound(data string, nonce []byte) string { return data + "\n" + SignDataNonceLine(nonce) }

type proofWallet struct {
	priv    *secp256k1.PrivKey
	pub     *secp256k1.PubKey
	address string
}

func newProofWallet(t *testing.T) proofWallet {
	t.Helper()
	priv := secp256k1.GenPrivKey()
	pub := priv.PubKey().(*secp256k1.PubKey)
	addr, err := WalletAddress(pub, "g")
	if err != nil {
		t.Fatal(err)
	}
	return proofWallet{priv: priv, pub: pub, address: addr}
}

// signData returns a sign-data proof by w for d (signer forced to w).
func (w proofWallet) signData(t *testing.T, d SignedData) ParsedSignDataProof {
	t.Helper()
	d.Signer = w.address
	payload, err := SignDataPayload(d)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := w.priv.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	return ParsedSignDataProof{Signed: payload, PubKey: w.pub, Signature: sig}
}

func signDataProof(p ParsedSignDataProof, chainID, data string, nonce []byte, expected string) WalletProof {
	return WalletProof{
		PubKey: p.PubKey, Signature: p.Signature, ChainID: chainID, ExpectedAddress: expected,
		NonceExpiresAt: time.Now().Add(time.Minute),
		Document:       SignDataDocument{Origin: proofOrigin, Purpose: proofPurpose, Data: data, Nonce: nonce, Signed: p.Signed},
	}
}

func TestVerifyWalletProof_SignDataOnceThenReplay(t *testing.T) {
	store := proofNonces{}
	policy := LoginPolicy{ConsumeNonce: store.consume, AcceptedChainIDs: []string{"gnoland-1"}}
	w := newProofWallet(t)
	nonce := testNonce
	p := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData})

	id, err := VerifyWalletProof(signDataProof(p, "gnoland-1", testData, nonce, w.address), policy)
	if err != nil {
		t.Fatal(err)
	}
	if id.Address != w.address || id.UniversalAddress != w.address || id.ChainID != "gnoland-1" {
		t.Fatalf("identity %+v", id)
	}
	if _, err := VerifyWalletProof(signDataProof(p, "gnoland-1", testData, nonce, w.address), policy); !errors.Is(err, ErrChallengeUsed) {
		t.Fatalf("replay: %v", err)
	}
}

func TestVerifyWalletProof_RefusalsKeepTheNonce(t *testing.T) {
	w := newProofWallet(t)
	other := newProofWallet(t)
	good := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData})

	cases := map[string]WalletProof{
		"chain outside the accepted set": signDataProof(w.signData(t, SignedData{ChainID: "test12", Origin: proofOrigin, Purpose: proofPurpose, Data: testData}), "test12", testData, testNonce, w.address),
		"EVM chain":                      signDataProof(good, "eip155:1", testData, testNonce, w.address),
		"key of another address":         signDataProof(good, "gnoland-1", testData, testNonce, other.address),
		"other data":                     signDataProof(good, "gnoland-1", bound("payload2", testNonce), testNonce, w.address),
		"other origin": signDataProof(w.signData(t, SignedData{ChainID: "gnoland-1", Origin: "https://evil.example", Purpose: proofPurpose, Data: testData}),
			"gnoland-1", testData, testNonce, w.address),
		"other purpose": signDataProof(w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: "auth/SignIn", Data: testData}),
			"gnoland-1", testData, testNonce, w.address),
		"signature by another key": func() WalletProof {
			p := good
			p.Signature = other.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData}).Signature
			return signDataProof(p, "gnoland-1", testData, testNonce, w.address)
		}(),
	}
	for name, proof := range cases {
		t.Run(name, func(t *testing.T) {
			store := proofNonces{}
			policy := LoginPolicy{ConsumeNonce: store.consume, AcceptedChainIDs: []string{"gnoland-1"}}
			if _, err := VerifyWalletProof(proof, policy); err == nil {
				t.Fatal("want a refusal")
			}
			if len(store) != 0 {
				t.Fatal("a refused proof consumed the nonce")
			}
		})
	}
}

// The nonce consumed is the nonce the signed data binds: a proof whose data
// binds no nonce, another nonce, or two nonces is refused and consumes none.
func TestVerifyWalletProof_NonceBoundToData(t *testing.T) {
	w := newProofWallet(t)
	other := bytes.Repeat([]byte{6}, 32)
	cases := map[string]string{
		"no nonce line":     "payload",
		"other nonce":       bound("payload", other),
		"two nonce lines":   bound(bound("payload", testNonce), other),
		"same nonce twice":  bound(testData, testNonce),
		"nonce line suffix": testData + "x",
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			store := proofNonces{}
			policy := LoginPolicy{ConsumeNonce: store.consume, AcceptedChainIDs: []string{"gnoland-1"}}
			p := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: data})
			if _, err := VerifyWalletProof(signDataProof(p, "gnoland-1", data, testNonce, w.address), policy); !errors.Is(err, ErrInvalidWalletSignature) {
				t.Fatalf("want ErrInvalidWalletSignature, got %v", err)
			}
			if len(store) != 0 {
				t.Fatal("a refused proof consumed a nonce")
			}
		})
	}
}

// notesUnlockDocument is the document memba Private Notes asks Adena to sign
// (frontend/src/lib/notes/crypto/signer.ts unlockDocument): ADR-036's
// {signer, data} with base64 data, no origin and no purpose.
func notesUnlockDocument(chainID, signer string) []byte {
	const unlockText = "Memba Notes unlock v1\nOrigin: https://memba.club\nSigning this lets the holder decrypt your private Memba notes. Never sign it on another site."
	return MakeADR36SignDoc([]byte(unlockText), signer, chainID)
}

// A Notes unlock signature never passes as a login proof, and a login proof
// never verifies as a Notes unlock signature: the two documents differ.
func TestWalletProof_NotesCrossRejection(t *testing.T) {
	w := newProofWallet(t)
	notesDoc := notesUnlockDocument("gnoland-1", w.address)
	notesSig, err := w.priv.Sign(notesDoc)
	if err != nil {
		t.Fatal(err)
	}
	store := proofNonces{}
	policy := LoginPolicy{ConsumeNonce: store.consume, AcceptedChainIDs: []string{"gnoland-1"}}
	notes := ParsedSignDataProof{Signed: notesDoc, PubKey: w.pub, Signature: notesSig}
	if _, err := VerifyWalletProof(signDataProof(notes, "gnoland-1", testData, testNonce, w.address), policy); !errors.Is(err, ErrInvalidWalletSignature) {
		t.Fatalf("a Notes unlock proof logged in: %v", err)
	}

	login := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData})
	if bytes.Equal(login.Signed, notesDoc) || w.pub.VerifySignature(notesDoc, login.Signature) {
		t.Fatal("a login proof verifies as a Notes unlock signature")
	}
}

// M2-T5: a direct-login memo signature (the M1 document) is no sign-data proof,
// and a sign-data proof is no direct-login signature.
func TestWalletProof_DocumentsDoNotCross(t *testing.T) {
	w := newProofWallet(t)
	nonce := bytes.Repeat([]byte{9}, 32)
	memo, err := LoginChallengeSignBytes(DefaultLoginDomain, "gnoland-1", w.address, nonce)
	if err != nil {
		t.Fatal(err)
	}
	memoSig, err := w.priv.Sign(memo)
	if err != nil {
		t.Fatal(err)
	}
	policy := func() LoginPolicy {
		store := proofNonces{}
		return LoginPolicy{ConsumeNonce: store.consume, AcceptedChainIDs: []string{"gnoland-1"}}
	}

	memoProof := WalletProof{PubKey: w.pub, Signature: memoSig, ChainID: "gnoland-1",
		Document: LoginMemoDocument{Domains: []string{DefaultLoginDomain}, Nonce: nonce}}
	if _, err := VerifyWalletProof(memoProof, policy()); err != nil {
		t.Fatalf("the memo document through the shared path: %v", err)
	}

	asSignData := signDataProof(ParsedSignDataProof{Signed: memo, PubKey: w.pub, Signature: memoSig}, "gnoland-1", testData, nonce, w.address)
	if _, err := VerifyWalletProof(asSignData, policy()); !errors.Is(err, ErrInvalidWalletSignature) {
		t.Fatalf("an old memo signature passed as sign-data: %v", err)
	}

	sd := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData})
	memoProof.Signature = sd.Signature
	if _, err := VerifyWalletProof(memoProof, policy()); !errors.Is(err, ErrInvalidWalletSignature) {
		t.Fatalf("a sign-data signature passed as a memo login: %v", err)
	}
}

func TestParseSignDataProof_AdenaResponseData(t *testing.T) {
	w := newProofWallet(t)
	p := w.signData(t, SignedData{ChainID: "gnoland-1", Origin: proofOrigin, Purpose: proofPurpose, Data: testData})
	raw, err := json.Marshal(NewSignDataProof(p.Signed, w.pub, p.Signature))
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseSignDataProof(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.PubKey.Key, w.pub.Key) || !bytes.Equal(got.Signature, p.Signature) {
		t.Fatal("proof fields differ")
	}
	if base64.StdEncoding.EncodeToString(got.PubKey.Key) == "" {
		t.Fatal("empty key")
	}
}

func TestCheckChain(t *testing.T) {
	p := LoginPolicy{AcceptedChainIDs: []string{"gnoland-1", ""}}
	if err := p.CheckChain("gnoland-1"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []string{"", "test12", "eip155:1"} {
		if err := p.CheckChain(c); err == nil {
			t.Fatalf("%q accepted", c)
		}
	}
	if !p.HasAcceptedChains() || (LoginPolicy{AcceptedChainIDs: []string{""}}).HasAcceptedChains() {
		t.Fatal("HasAcceptedChains")
	}
}

func TestIsCanonicalGnoAddress(t *testing.T) {
	if !IsCanonicalGnoAddress(signDataTestSigner) {
		t.Fatal("test1 refused")
	}
	for _, s := range []string{"", "G1JG8MTUTU9KHHFWC4NXMUHCPFTF0PAJDHFVSQF5", "g1jg8mtutu9khhfwc4nxmuhcpftf0pajdhfvsqf6", "g1qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqnrjhkh", " " + signDataTestSigner} {
		if IsCanonicalGnoAddress(s) {
			t.Fatalf("%q accepted", s)
		}
	}
}
