package auth

import (
	"encoding/base64"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"
)

// One verification path for every Gno wallet proof memba accepts: the direct
// login (MakeToken, a memo sign-doc) and the OIDC micro-IdP (a gno sign-data
// document). The two differ only in the document the wallet signs; the key
// parsing, the address derivation, the chain policy and the single-use nonce
// are the ones below, for both.

// ErrInvalidWalletSignature: the signature does not verify over the document
// the server rebuilt. Nothing was consumed.
var ErrInvalidWalletSignature = errors.New("invalid user signature")

// ErrChainRefused: the proof is for a chain this server does not serve.
var ErrChainRefused = errors.New("login is for a chain this server does not serve (" + ChainMismatchCode + ")")

// ParseSecp256k1PubKey reads a compressed secp256k1 public key (33 bytes), the
// only key a wallet proof is accepted from.
func ParseSecp256k1PubKey(compressed []byte) (*secp256k1.PubKey, error) {
	if len(compressed) != secp256k1.PubKeySize {
		return nil, fmt.Errorf("secp256k1 public key is %d bytes, want %d", len(compressed), secp256k1.PubKeySize)
	}
	pub := &secp256k1.PubKey{}
	if err := pub.UnmarshalAmino(compressed); err != nil {
		return nil, fmt.Errorf("failed to unmarshal amino pubkey: %w", err)
	}
	return pub, nil
}

// WalletAddress is the bech32 address of pub under prefix.
func WalletAddress(pub *secp256k1.PubKey, prefix string) (string, error) {
	addr, err := bech32.ConvertAndEncode(prefix, pub.Address())
	if err != nil {
		return "", fmt.Errorf("failed to encode bech32 address: %w", err)
	}
	return addr, nil
}

// parseGnoAddress decodes a bech32 address of prefix "g" to its 20 bytes.
func parseGnoAddress(s string) ([]byte, error) {
	prefix, raw, err := bech32.DecodeAndConvert(s)
	if err != nil {
		return nil, fmt.Errorf("invalid address: %w", err)
	}
	if prefix != UniversalBech32Prefix || len(raw) != 20 {
		return nil, errors.New("not a g1 address")
	}
	return raw, nil
}

func encodeGnoAddress(raw []byte) (string, error) {
	return bech32.ConvertAndEncode(UniversalBech32Prefix, raw)
}

// IsCanonicalGnoAddress reports whether s is a g1 bech32 address written as gno
// writes one (lowercase, 20 bytes).
func IsCanonicalGnoAddress(s string) bool {
	c, err := canonicalGnoAddress(s)
	return err == nil && c == s
}

// CheckChain reports whether a Gno wallet proof for chainID may be accepted:
// never an EVM chain, and one of AcceptedChainIDs when the set is not empty
// (an empty set accepts any chain, see F-29b). MakeToken and ValidateToken
// apply the same rule.
func (p LoginPolicy) CheckChain(chainID string) error {
	if chainID == "" {
		return ErrLoginNoChain
	}
	if IsEVMChainID(chainID) {
		return ErrChainRefused
	}
	if accepted := nonEmpty(p.AcceptedChainIDs); len(accepted) > 0 && !slices.Contains(accepted, chainID) {
		return ErrChainRefused
	}
	return nil
}

// HasAcceptedChains reports whether the policy names the chains it serves (an
// empty set accepts any chain).
func (p LoginPolicy) HasAcceptedChains() bool { return len(nonEmpty(p.AcceptedChainIDs)) > 0 }

// consumeChallenge marks the challenge nonce used, once every other check has
// passed. A replay gets ErrChallengeUsed; a store failure decides nothing.
func (p LoginPolicy) consumeChallenge(nonce []byte, expiresAt time.Time) error {
	if p.ConsumeNonce == nil {
		return errors.New("login nonce store not configured")
	}
	fresh, err := p.ConsumeNonce(nonce, expiresAt)
	if err != nil {
		return fmt.Errorf("failed to record login nonce: %w", err)
	}
	if !fresh {
		return ErrChallengeUsed
	}
	return nil
}

// WalletDocument rebuilds, from the server's own state, the document a wallet
// signs, and checks a signature over it.
type WalletDocument interface {
	// verify reports whether sig by pub signs the document for signer (the
	// address derived from pub) on chainID. It returns ErrInvalidWalletSignature
	// when it does not.
	verify(pub *secp256k1.PubKey, signer, chainID string, sig []byte) error
	// nonce is the single-use challenge nonce the document binds: the one
	// consumed when the proof is accepted. It comes from the document, so the
	// nonce consumed is always the nonce signed.
	nonce() []byte
}

// LoginMemoDocument is the direct login's document: the sentinel sign-doc
// whose memo names one of Domains and carries Nonce (LoginChallengeSignBytes).
type LoginMemoDocument struct {
	Domains []string
	Nonce   []byte
}

func (d LoginMemoDocument) verify(pub *secp256k1.PubKey, signer, chainID string, sig []byte) error {
	_, err := verifyLoginMemo(pub, d.Domains, chainID, signer, d.Nonce, sig)
	return err
}

func (d LoginMemoDocument) nonce() []byte { return d.Nonce }

// SignDataDocument is a gno sign-data document (SignDataPayload) whose origin,
// purpose and data the server fixed. Signed is the document as the wallet
// returned it: it must be a rendering of exactly that document. Data binds
// Nonce by exactly one line SignDataNonceLine(Nonce); a document whose data
// does not is refused, so the nonce consumed is the nonce signed.
type SignDataDocument struct {
	Origin  string
	Purpose string
	Data    string
	Nonce   []byte
	Signed  []byte
}

// SignDataNonceLine is the line of a sign-data document's data that binds
// nonce: "nonce=" and the nonce in unpadded base64url.
func SignDataNonceLine(nonce []byte) string {
	return "nonce=" + base64.RawURLEncoding.EncodeToString(nonce)
}

func (d SignDataDocument) nonce() []byte { return d.Nonce }

func (d SignDataDocument) verify(pub *secp256k1.PubKey, signer, chainID string, sig []byte) error {
	if !bindsNonce(d.Data, d.Nonce) {
		return ErrInvalidWalletSignature
	}
	want := SignedData{ChainID: chainID, Origin: d.Origin, Purpose: d.Purpose, Signer: signer, Data: d.Data}
	got, err := VerifySignData(d.Signed, pub, sig)
	if err != nil || got != want {
		return ErrInvalidWalletSignature
	}
	return nil
}

// bindsNonce reports whether data has exactly one "nonce=" line, and that
// line is SignDataNonceLine(nonce).
func bindsNonce(data string, nonce []byte) bool {
	found := false
	for line := range strings.SplitSeq(data, "\n") {
		if !strings.HasPrefix(line, "nonce=") {
			continue
		}
		if found || line != SignDataNonceLine(nonce) {
			return false
		}
		found = true
	}
	return found
}

// WalletProof is a signature by a Gno wallet key over a document the server
// rebuilds, for one single-use challenge nonce.
type WalletProof struct {
	PubKey    *secp256k1.PubKey
	Signature []byte
	// Bech32Prefix of the address the document names; empty means "g".
	Bech32Prefix string
	// ExpectedAddress, when set, is the address the key must derive to (under
	// Bech32Prefix), checked before the signature.
	ExpectedAddress string
	// ChainID the proof is for; checked against the policy.
	ChainID string
	// NonceExpiresAt is how long the document's nonce stays consumed.
	NonceExpiresAt time.Time
	Document       WalletDocument
}

// WalletIdentity is what an accepted proof establishes.
type WalletIdentity struct {
	// Address under the proof's prefix (the address the document names).
	Address string
	// UniversalAddress is the same key under prefix "g".
	UniversalAddress string
	ChainID          string
}

// VerifyWalletProof checks p against policy and, when every check passes,
// consumes its nonce: chain policy, key to address, signature over the
// rebuilt document, then the nonce, last, so a forged or broken signature
// never burns the nonce of the user's real login. A replay gets
// ErrChallengeUsed; a bad signature ErrInvalidWalletSignature.
func VerifyWalletProof(p WalletProof, policy LoginPolicy) (WalletIdentity, error) {
	id, err := checkWalletSignature(p, policy)
	if err != nil {
		return WalletIdentity{}, err
	}
	if err := policy.consumeChallenge(p.Document.nonce(), p.NonceExpiresAt); err != nil {
		return WalletIdentity{}, err
	}
	return id, nil
}

// CheckWalletProof is VerifyWalletProof without consuming the nonce: for a
// caller that consumes the document's nonce itself, in the transaction that acts on the
// login, so that a failure of that transaction leaves the nonce usable.
func CheckWalletProof(p WalletProof, policy LoginPolicy) (WalletIdentity, error) {
	return checkWalletSignature(p, policy)
}

// checkWalletSignature is VerifyWalletProof without the nonce.
func checkWalletSignature(p WalletProof, policy LoginPolicy) (WalletIdentity, error) {
	if policy.ConsumeNonce == nil {
		return WalletIdentity{}, errors.New("login nonce store not configured")
	}
	if p.PubKey == nil || p.Document == nil || len(p.Document.nonce()) == 0 {
		return WalletIdentity{}, errors.New("incomplete wallet proof")
	}
	if err := policy.CheckChain(p.ChainID); err != nil {
		return WalletIdentity{}, err
	}
	prefix := p.Bech32Prefix
	if prefix == "" {
		prefix = UniversalBech32Prefix
	}
	address, err := WalletAddress(p.PubKey, prefix)
	if err != nil {
		return WalletIdentity{}, err
	}
	if p.ExpectedAddress != "" && address != p.ExpectedAddress {
		return WalletIdentity{}, errors.New("the key does not belong to the expected address")
	}
	universal, err := WalletAddress(p.PubKey, UniversalBech32Prefix)
	if err != nil {
		return WalletIdentity{}, err
	}
	if err := p.Document.verify(p.PubKey, address, p.ChainID, p.Signature); err != nil {
		return WalletIdentity{}, err
	}
	return WalletIdentity{Address: address, UniversalAddress: universal, ChainID: p.ChainID}, nil
}
