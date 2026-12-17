package auth

// Verification of gno sign-data proofs: what Adena >= 1.24.0 returns for
// SignArbitrary({signer, data, purpose}) (Adena #1004).
//
// This file ports gnolang/gno PR #6322 (branch D4ryl00/gno:feat/gnokey-sign-data,
// head 9be77253), tm2/pkg/std/signdata.go and the helpers it uses from
// tm2/pkg/std/utils.go, function by function. The differences are only in the
// types: the public key is the cosmos-sdk secp256k1 key the rest of package auth
// uses, and the signer is a bech32 string, re-encoded from its bytes. Replace this
// file with std.VerifySignDataProof once gno ships it.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
)

// SignDataMsgType is the one message of a sign-data document (ADR-036's
// message for off-chain data). A document whose message is {"type", "value"} is
// no transaction's sign document, so a signature over it can never be
// broadcast.
const SignDataMsgType = "sign/MsgSignData"

// signDataPayload is a transaction sign document with every field fixed but
// the chain id and the message. Amino writes 64-bit integers as strings, hence
// the ",string" options.
type signDataPayload struct {
	ChainID       string        `json:"chain_id"`
	AccountNumber uint64        `json:"account_number,string"`
	Sequence      uint64        `json:"sequence,string"`
	Fee           signDataFee   `json:"fee"`
	Msgs          []signDataMsg `json:"msgs"`
	Memo          string        `json:"memo"`
}

// signDataFee is gno's signDocFee with an empty coin list.
type signDataFee struct {
	Amount []signDocCoin `json:"amount"`
	Gas    string        `json:"gas"`
}

// signDataMsg is written in amino's type/value form, not as a std.Msg (whose
// JSON carries "@type").
type signDataMsg struct {
	Type  string        `json:"type"`
	Value signDataValue `json:"value"`
}

// signDataValue is ADR-036's {signer, data}, plus the origin and the purpose
// that bind a proof to one service and one use.
type signDataValue struct {
	Signer  string `json:"signer"`
	Data    string `json:"data"`
	Origin  string `json:"origin"`
	Purpose string `json:"purpose"`
}

// SignedData is what a sign-data document says: on ChainID, Signer answers the
// service at Origin, for Purpose, with Data.
type SignedData struct {
	ChainID string
	// Origin is scheme://host[:port] (see checkSignDataOrigin). A wallet takes
	// it from the requester, never from the request.
	Origin string
	// Purpose is what the proof is for (see checkSignDataPurpose).
	Purpose string
	// Signer is the canonical bech32 address, prefix "g".
	Signer string
	// Data is the text the user reads before signing (see checkSignDataData).
	Data string
}

// SignDataPayload returns the bytes a key signs to state d: the sign document
// sorted by key, its fee an empty coin list.
func SignDataPayload(d SignedData) ([]byte, error) {
	switch {
	case d.ChainID == "":
		return nil, errors.New("a sign-data document needs a chain id")
	case !utf8.ValidString(d.ChainID):
		// gno's signaturePayload refuses any string that is not UTF-8.
		return nil, errors.New("unable to build sign payload: the chain id is not UTF-8")
	}
	signer, err := canonicalGnoAddress(d.Signer)
	if err != nil {
		return nil, fmt.Errorf("a sign-data document needs a signer, %w", err)
	}
	if err := checkSignDataData(d.Data); err != nil {
		return nil, err
	}
	if err := checkSignDataOrigin(d.Origin); err != nil {
		return nil, err
	}
	if err := checkSignDataPurpose(d.Purpose); err != nil {
		return nil, err
	}

	return sortJSONDoc(signDataPayload{
		ChainID: d.ChainID,
		Fee:     signDataFee{Amount: []signDocCoin{}, Gas: "0"},
		Msgs: []signDataMsg{{
			Type: SignDataMsgType,
			Value: signDataValue{
				Signer:  signer,
				Data:    d.Data,
				Origin:  d.Origin,
				Purpose: d.Purpose,
			},
		}},
	}, "sign-data document")
}

// canonicalGnoAddress parses a bech32 address of prefix "g" and returns it as
// gno writes a crypto.Address: lowercase, from its 20 bytes. The zero address
// is refused (gno's Address.IsZero).
func canonicalGnoAddress(s string) (string, error) {
	raw, err := parseGnoAddress(s)
	if err != nil {
		return "", err
	}
	if bytes.Equal(raw, make([]byte, len(raw))) {
		return "", errors.New("the zero address")
	}
	return encodeGnoAddress(raw)
}

// checkSignDataData checks that data is non-empty UTF-8 text with no control
// character but the line feed, and no U+2028 or U+2029.
func checkSignDataData(data string) error {
	switch {
	case data == "":
		return errors.New("a sign-data document needs data")
	case !utf8.ValidString(data):
		return errors.New("sign-data data must be UTF-8 text")
	}

	for _, r := range data {
		if (unicode.IsControl(r) && r != '\n') || r == '\u2028' || r == '\u2029' {
			return fmt.Errorf("sign-data data holds %U: no control character but the line feed, and no U+2028 or U+2029", r)
		}
	}

	return nil
}

// maxSignDataOrigin and maxSignDataPurpose bound what a wallet shows the user.
const (
	maxSignDataOrigin  = 256
	maxSignDataPurpose = 64
)

// CheckSignDataOrigin reports whether origin is written as a browser
// serializes a page's origin, the only form a sign-data document holds.
func CheckSignDataOrigin(origin string) error { return checkSignDataOrigin(origin) }

// checkSignDataOrigin checks that origin is written as a browser serializes a
// page's origin: scheme://host[:port], lowercase, the host a DNS name in ASCII
// or an IP address, the port only when it is not the scheme's default, and
// nothing after.
func checkSignDataOrigin(origin string) error {
	switch {
	case origin == "":
		return errors.New("a sign-data document needs an origin")
	case len(origin) > maxSignDataOrigin:
		return fmt.Errorf("sign-data origin is over %d bytes", maxSignDataOrigin)
	}

	invalid := func(why string) error {
		return fmt.Errorf("sign-data origin %q is not scheme://host[:port]: %s", origin, why)
	}

	scheme, hostport, ok := strings.Cut(origin, "://")
	if !ok || !isOriginScheme(scheme) {
		return invalid("it must start with a lowercase scheme and ://")
	}

	// The port follows the last colon, unless that colon is inside an IPv6 host.
	host, port, hasPort := hostport, "", false
	if i := strings.LastIndexByte(hostport, ':'); i > strings.LastIndexByte(hostport, ']') {
		host, port, hasPort = hostport[:i], hostport[i+1:], true
	}

	if !isOriginHost(host) {
		return invalid("the host must be a lowercase ASCII name or an IP address, with no path, query or fragment after it")
	}

	if hasPort {
		n, err := strconv.ParseUint(port, 10, 16)
		switch {
		case err != nil || port[0] == '0':
			return invalid("the port must be a number from 1 to 65535, without leading zeros")
		case n == originDefaultPorts[scheme]: // 0 for a scheme with none
			return invalid("the scheme's default port is left out")
		}
	}

	return nil
}

// originDefaultPorts are the ports a browser leaves out of an origin.
var originDefaultPorts = map[string]uint64{"http": 80, "https": 443, "ws": 80, "wss": 443}

// isOriginScheme reports whether s is a URI scheme (RFC 3986) in lowercase.
func isOriginScheme(s string) bool {
	if s == "" || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '-' || c == '.') { //nolint:staticcheck // QF1001: kept as in gno #6322
			return false
		}
	}

	return true
}

// isOriginHost reports whether host is a lowercase DNS name, an IPv4 address,
// or a bracketed IPv6 address, each as a browser writes it.
func isOriginHost(host string) bool {
	if strings.HasPrefix(host, "[") {
		if !strings.HasSuffix(host, "]") {
			return false
		}
		ip, err := netip.ParseAddr(host[1 : len(host)-1])
		return err == nil && ip.Is6() && !ip.Is4In6() && ip.Zone() == "" && ip.String() == host[1:len(host)-1]
	}

	labels := strings.Split(host, ".")
	for _, label := range labels {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') { //nolint:staticcheck // QF1001: kept as in gno #6322
				return false
			}
		}
	}

	// A browser reads a name whose last label is a number, in decimal or 0x hex,
	// as an IPv4 address, and ParseAddr takes only its dotted-decimal form.
	last := labels[len(labels)-1]
	if strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x") && strings.Trim(last[2:], "0123456789abcdef") == "" {
		_, err := netip.ParseAddr(host)
		return err == nil
	}

	return true
}

// checkSignDataPurpose checks that purpose is a name of ASCII letters, digits
// and . _ / -, at most maxSignDataPurpose bytes.
func checkSignDataPurpose(purpose string) error {
	switch {
	case purpose == "":
		return errors.New("a sign-data document needs a purpose")
	case len(purpose) > maxSignDataPurpose:
		return fmt.Errorf("sign-data purpose is over %d bytes", maxSignDataPurpose)
	}

	for i := 0; i < len(purpose); i++ {
		c := purpose[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.IndexByte("._/-", c) >= 0) { //nolint:staticcheck // QF1001: kept as in gno #6322
			return fmt.Errorf("sign-data purpose %q may only hold ASCII letters, digits and . _ / -", purpose)
		}
	}

	return nil
}

// signDataDoc reads the values of a sign-data document; VerifySignData checks
// the rest of it against the canonical bytes.
type signDataDoc struct {
	ChainID string        `json:"chain_id"`
	Msgs    []signDataMsg `json:"msgs"`
}

// VerifySignData checks that sig, by pubKey, signs the sign-data document doc,
// and that pubKey is the key of the document's signer. It returns what the
// document says; the caller still checks the chain id, origin, purpose and data
// it expects.
//
// doc may come in any JSON rendering (key order, spacing, string escapes), but
// must otherwise be the canonical document: re-encoded sorted by key and
// compacted, it must equal the bytes rebuilt from its values, and no object may
// repeat a key.
func VerifySignData(doc []byte, pubKey *secp256k1.PubKey, sig []byte) (SignedData, error) {
	var d signDataDoc
	if err := unmarshalStrict(doc, &d); err != nil {
		return SignedData{}, fmt.Errorf("unable to read sign-data document, %w", err)
	}
	if len(d.Msgs) != 1 {
		return SignedData{}, errors.New("not a sign-data document")
	}

	signer, err := canonicalGnoAddress(d.Msgs[0].Value.Signer)
	if err != nil {
		return SignedData{}, fmt.Errorf("invalid sign-data signer, %w", err)
	}

	signed := SignedData{
		ChainID: d.ChainID,
		Origin:  d.Msgs[0].Value.Origin,
		Purpose: d.Msgs[0].Value.Purpose,
		Signer:  signer,
		Data:    d.Msgs[0].Value.Data,
	}
	payload, err := SignDataPayload(signed)
	if err != nil {
		return SignedData{}, err
	}

	// doc already parsed, so sortJSON cannot fail.
	if canonical, _ := sortJSON(doc); !bytes.Equal(canonical, payload) {
		return SignedData{}, errors.New("not a sign-data document")
	}

	keyAddress, err := WalletAddress(pubKey, UniversalBech32Prefix)
	if err != nil {
		return SignedData{}, err
	}
	if keyAddress != signer {
		return SignedData{}, fmt.Errorf("the key belongs to %s, not to the signer %s", keyAddress, signer)
	}
	if !pubKey.VerifySignature(payload, sig) {
		return SignedData{}, errors.New("invalid sign-data signature")
	}

	return signed, nil
}

// SignDataPubKeyType is the type URL of a sign-data proof's public key.
const SignDataPubKeyType = "/tm.PubKeySecp256k1"

// SignDataProof is a sign-data proof: the signed document, the public key and
// the signature (the data of Adena's SignArbitrary response).
type SignDataProof struct {
	Signed    json.RawMessage   `json:"signed"`
	Signature SignDataSignature `json:"signature"`
}

type SignDataSignature struct {
	PubKey    SignDataPubKey `json:"pubKey"`
	Signature string         `json:"signature"` // base64, 64 bytes R||S
}

type SignDataPubKey struct {
	TypeURL string `json:"typeUrl"`
	Value   string `json:"value"` // base64 of the compressed key itself
}

// NewSignDataProof returns the proof that sig, by pubKey, signs payload.
func NewSignDataProof(payload []byte, pubKey *secp256k1.PubKey, sig []byte) SignDataProof {
	return SignDataProof{
		Signed: payload,
		Signature: SignDataSignature{
			PubKey: SignDataPubKey{
				TypeURL: SignDataPubKeyType,
				Value:   base64.StdEncoding.EncodeToString(pubKey.Key),
			},
			Signature: base64.StdEncoding.EncodeToString(sig),
		},
	}
}

// ParsedSignDataProof is a sign-data proof read from its JSON: the signed
// document as sent, the key and the signature, none of them verified yet.
type ParsedSignDataProof struct {
	Signed    []byte
	PubKey    *secp256k1.PubKey
	Signature []byte
}

// ParseSignDataProof reads a proof in SignDataProof's JSON, as
// VerifySignDataProof does before it verifies it.
func ParseSignDataProof(proof []byte) (ParsedSignDataProof, error) {
	var p SignDataProof
	if err := unmarshalStrict(proof, &p); err != nil {
		return ParsedSignDataProof{}, fmt.Errorf("unable to read sign-data proof, %w", err)
	}

	if p.Signature.PubKey.TypeURL != SignDataPubKeyType {
		return ParsedSignDataProof{}, fmt.Errorf("the proof's key is a %q, not a %s", p.Signature.PubKey.TypeURL, SignDataPubKeyType)
	}

	key, err := base64.StdEncoding.DecodeString(p.Signature.PubKey.Value)
	if err != nil {
		return ParsedSignDataProof{}, errors.New("the proof's public key is not a base64 compressed secp256k1 key")
	}
	pubKey, err := ParseSecp256k1PubKey(key)
	if err != nil {
		return ParsedSignDataProof{}, errors.New("the proof's public key is not a base64 compressed secp256k1 key")
	}

	sig, err := base64.StdEncoding.DecodeString(p.Signature.Signature)
	if err != nil {
		return ParsedSignDataProof{}, fmt.Errorf("the proof's signature is not base64, %w", err)
	}

	return ParsedSignDataProof{Signed: p.Signed, PubKey: pubKey, Signature: sig}, nil
}

// VerifySignDataProof checks a proof in SignDataProof's JSON with
// VerifySignData; the caller still checks the chain id, origin, purpose and data
// it expects. A service refuses a replay by its challenge, never by the proof's
// bytes: one proof can be written in many byte forms.
func VerifySignDataProof(proof []byte) (SignedData, error) {
	p, err := ParseSignDataProof(proof)
	if err != nil {
		return SignedData{}, err
	}
	return VerifySignData(p.Signed, p.PubKey, p.Signature)
}

// sortJSON takes any JSON and returns it sorted by keys, with no white space
// (gno tm2/pkg/std/utils.go). A repeated key collapses to its last value;
// unmarshalStrict refuses one.
func sortJSON(toSortJSON []byte) ([]byte, error) {
	var c any

	if err := json.Unmarshal(toSortJSON, &c); err != nil {
		return nil, err
	}

	return json.Marshal(c)
}

// unmarshalStrict is json.Unmarshal that also refuses a repeated key in any
// object, in any case: Go matches keys to fields case-insensitively and keeps
// the last, other parsers match exactly or keep the first.
func unmarshalStrict(data []byte, v any) error {
	// Unmarshal first: it bounds the nesting depth rejectDuplicateKeys recurses
	// into, and refuses data after the value.
	if err := json.Unmarshal(data, v); err != nil {
		return err
	}
	return rejectDuplicateKeys(json.NewDecoder(bytes.NewReader(data)))
}

// rejectDuplicateKeys reads one JSON value from dec and fails if an object in it
// repeats a key, compared as encoding/json folds it.
func rejectDuplicateKeys(dec *json.Decoder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}

	delim, ok := tok.(json.Delim)
	if !ok {
		return nil
	}

	var seen map[string]bool
	if delim == '{' {
		seen = map[string]bool{}
	}
	for dec.More() {
		if seen != nil {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			key := tok.(string) // an object's tokens alternate key, value
			folded := foldKey(key)
			if seen[folded] {
				return fmt.Errorf("duplicate key %q", key)
			}
			seen[folded] = true
		}
		if err := rejectDuplicateKeys(dec); err != nil {
			return err
		}
	}

	_, err = dec.Token() // the closing delimiter
	return err
}

// foldKey maps key to the smallest rune of each rune's case-folding orbit, as
// encoding/json does to match a key to a field.
func foldKey(key string) string {
	return strings.Map(func(r rune) rune {
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, key)
}
