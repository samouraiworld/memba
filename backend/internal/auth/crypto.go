package auth

import (
	"crypto/ed25519"
	srand "crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"

	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/metrics"

	"github.com/cosmos/cosmos-sdk/crypto/keys/secp256k1"
	"github.com/cosmos/cosmos-sdk/types/bech32"
	"github.com/pkg/errors"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const (
	// ClientMagic is the kind of a TokenRequestInfo: it tells a Memba login
	// request apart from any other payload. The login memo the user signs
	// names the site domain instead (LoginChallengeMemo).
	ClientMagic = "Login to Memba Multisig Service"

	// UniversalBech32Prefix is used to store cross-chain addresses.
	UniversalBech32Prefix = "g"

	DefaultTokenDuration     = 24 * time.Hour
	DefaultChallengeDuration = 5 * time.Minute
)

// ------------------------------------------------------------------
// Nonce helpers
// ------------------------------------------------------------------

func makeNonce() ([]byte, error) {
	nonce := make([]byte, 32)
	if _, err := srand.Read(nonce); err != nil {
		return nil, err
	}
	return nonce, nil
}

func encodeBytes(b []byte) string          { return base64.StdEncoding.EncodeToString(b) }
func decodeBytes(s string) ([]byte, error) { return base64.StdEncoding.DecodeString(s) }

func encodeTime(t time.Time) string          { return t.UTC().Format(time.RFC3339) }
func decodeTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }

// ------------------------------------------------------------------
// Single-use challenges
// ------------------------------------------------------------------

// ErrChallengeUsed is returned by MakeToken when the challenge nonce was
// already exchanged for a session: a replayed login.
var ErrChallengeUsed = errors.New("challenge already used")

// ErrLoginNoChain: the client sent no chain_id and the server has no default.
var ErrLoginNoChain = errors.New("login has no chain id")

// ConsumeNonceFunc marks a login challenge nonce used, until expiresAt (the
// challenge expiry). It reports false when the nonce was already used. The
// store decides atomically, so of two concurrent submissions of one signed
// challenge exactly one gets true. An error means nothing was decided: the
// login fails and the nonce stays usable.
type ConsumeNonceFunc func(nonce []byte, expiresAt time.Time) (bool, error)

// LoginPolicy is what MakeToken accepts beyond the challenge itself.
type LoginPolicy struct {
	// Domains the login memo may name (LoginDomainsEnv). Empty means
	// DefaultLoginDomain.
	Domains []string
	// ConsumeNonce marks the challenge nonce used once every check has
	// passed. Required: MakeToken refuses to mint without it.
	ConsumeNonce ConsumeNonceFunc
	// DefaultChainID is the server's chain (GNO_CHAIN_ID), used when the
	// client sends none.
	DefaultChainID string
	// AcceptedChainIDs is the set of chains the server serves; empty accepts
	// any (legacy, see F-29b).
	AcceptedChainIDs []string
}

func (p LoginPolicy) domains() []string {
	if len(p.Domains) == 0 {
		return []string{DefaultLoginDomain}
	}
	return p.Domains
}

// ------------------------------------------------------------------
// Challenge
// ------------------------------------------------------------------

// hashPubkey computes SHA256 of a pubkey JSON string for challenge binding.
func hashPubkey(pubkeyJSON string) string {
	h := sha256.Sum256([]byte(pubkeyJSON))
	return hex.EncodeToString(h[:])
}

// MakeChallenge creates a server-signed challenge with an expiry.
// If pubkeyJSON is non-empty, the challenge is cryptographically bound to that
// pubkey — only the holder of that key can use this challenge to obtain a token.
// This prevents AUTH-01: attackers cannot reuse a challenge with a different pubkey.
// If chainID is non-empty, the challenge is bound to that chain (AUTH-CHAINID-01):
// a challenge issued for test12 cannot be replayed against gnoland1.
func MakeChallenge(privateKey ed25519.PrivateKey, duration time.Duration, pubkeyJSON, chainID string) (*membav1.Challenge, error) {
	nonce, err := makeNonce()
	if err != nil {
		return nil, errors.Wrap(err, "failed to make nonce")
	}
	challenge := &membav1.Challenge{
		Nonce:      nonce,
		Expiration: encodeTime(time.Now().Add(duration)),
		ChainId:    chainID,
	}
	if pubkeyJSON != "" {
		challenge.BoundPubkeyHash = hashPubkey(pubkeyJSON)
	}
	data, err := proto.Marshal(challenge)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal challenge")
	}
	challenge.ServerSignature = ed25519.Sign(privateKey, data)
	return challenge, nil
}

// ValidateChallenge checks the server signature and expiry of a challenge. It
// does not make the challenge single-use: MakeToken does that through
// LoginPolicy.ConsumeNonce, after the user signature is verified.
func ValidateChallenge(publicKey ed25519.PublicKey, challenge *membav1.Challenge) error {
	if challenge == nil {
		return errors.New("missing challenge")
	}
	exp, err := decodeTime(challenge.GetExpiration())
	if err != nil {
		return errors.Wrap(err, "failed to parse expiration")
	}
	if !exp.After(time.Now()) {
		return errors.New("challenge expired")
	}

	// Verify server signature over the challenge without the signature field.
	clean := proto.Clone(challenge).(*membav1.Challenge)
	clean.ServerSignature = nil
	data, err := proto.Marshal(clean)
	if err != nil {
		return errors.Wrap(err, "failed to marshal challenge data")
	}
	if !ed25519.Verify(publicKey, data, challenge.ServerSignature) {
		return errors.New("invalid server signature on challenge")
	}
	return nil
}

// ------------------------------------------------------------------
// Token
// ------------------------------------------------------------------

// MakeToken validates a user's ADR-036 signature against a challenge and
// returns a server-signed auth token bound to a specific chain.
//
// AUTH-CHAINID-01 (advisory MEMBA-2026-001): tokens carry the chain they were
// issued for. ADR-036 signDoc embeds chainID, so a signature produced for
// test12 cannot be verified against a signDoc claiming gnoland1.
//
// policy.DefaultChainID is the server's configured chain (env GNO_CHAIN_ID). It
// is used when the client's TokenRequestInfo.ChainID is empty. A login with no
// chain at all is refused. The effective chainID is recorded in both the
// signed login doc and the returned token.ChainId.
//
// The challenge is single-use: once every check has passed, its nonce is
// marked used through policy.ConsumeNonce, and a second submission gets
// ErrChallengeUsed. A refused login (an invalid signature included) does not
// use the nonce.
// SessionRejectCode tags the strict-unmarshal rejection of session/subaccount
// pubkey payloads. Exported: the RPC layer puts this BARE code on the wire so
// the frontend can show human guidance — it names no env var and no internals
// (the operator opt-in hint stays in server logs only).
const SessionRejectCode = "AUTH-SESSION-REJECT-01"

// ChainMismatchCode tags a login for a chain this server does not serve (F-29).
//
// Until this existed, MakeToken minted on whatever chain the CLIENT asked for
// and never checked it against the accepted set, while ValidateToken enforces
// that set on every subsequent call. The two disagreed, so the failure landed
// in the worst possible place: login SUCCEEDED, a token was issued and
// persisted, and then every authenticated call 401'd — permanently, because
// useAuth only clears on natural expiry. The user saw a signed-in app where
// nothing worked and no amount of retrying helped.
//
// Rejecting at mint turns that into one honest, immediate failure. Exported
// and put BARE on the wire (same narrow exception as SessionRejectCode) so the
// UI can say "your wallet is on the wrong network" instead of dead-ending on a
// generic permission error. It names no env var and discloses no internals —
// the accepted set stays in server logs only.
//
// This is a prerequisite for the sapphire cutover, which reproduces the bug for
// every user bookmarked on /topaz/: their app supplies topaz-1, the server
// accepts only sapphire-1, and without this they would be stranded exactly as
// described above.
const ChainMismatchCode = "AUTH-CHAINID-MISMATCH-01"

// ActivationRequiredCode tags an address-only login rejected because signed
// auth is enforced and the wallet has never transacted on this chain — no
// on-chain pubkey exists, and Adena (#800) will neither reveal nor sign for
// one, so address-only is all the client CAN send.
//
// Third narrow wire exception (see service.tokenDenied), same reasoning as the
// two above: the remedy is entirely in the user's hands — one on-chain tx
// registers the key (the Activate-wallet flow) — so dead-ending them on a
// message-less denial is pure harm. The bare code names no env var and
// discloses nothing an attacker doesn't already learn from the denial itself.
//
// This became a chain-wide cliff at the sapphire cutover: on a freshly reset
// network EVERY wallet is untransacted at first login (even ceremony multisig
// members — the multisig account sent those txs, not theirs), so the first
// sign-in of every single user lands exactly here.
const ActivationRequiredCode = "AUTH-ACTIVATE-01"

// EVMChainIDPrefix is the CAIP-2 namespace of EVM chains. A token whose
// chain_id carries it was issued by Sign-In with Ethereum, never by the Gno
// login, and names an EVM identity, not a Gno address.
const EVMChainIDPrefix = "eip155:"

// IsEVMChainID reports whether chainID is in the EVM namespace. A prefix test
// on purpose: anything that even claims the namespace is kept out of the Gno
// paths.
func IsEVMChainID(chainID string) bool { return strings.HasPrefix(chainID, EVMChainIDPrefix) }

// nonEmpty drops blank entries from a chain-id set.
//
// Shared by MakeToken (issue time) and ValidateToken (every call) so the two
// cannot drift apart on what counts as "configured". That drift IS F-29: the
// bug was not a wrong comparison, it was one side never comparing at all, and
// two independent copies of this filtering would invite the same divergence
// back. A set that is entirely blank collapses to len 0, i.e. legacy
// accept-any — see the F-29b note in NewMultisigService.
func nonEmpty(chainIDs []string) []string {
	out := make([]string, 0, len(chainIDs))
	for _, c := range chainIDs {
		if c != "" {
			out = append(out, c)
		}
	}
	return out
}

// SessionPubkeyOptInEnv toggles AUTH-SESSION-REJECT-01. Setting it to "1" or
// "true" relaxes TokenRequestInfo unmarshal from strict back to lenient so a
// future Adena release that adds session metadata fields can be accepted
// without a code change. Default (unset / any other value) is strict.
const SessionPubkeyOptInEnv = "MEMBA_ACCEPT_SESSION_PUBKEYS"

// sessionPubkeysAccepted reads the kill switch at call time so tests and
// operators can flip it without restarting the process. Conservative parse:
// only "1" / "true" / "TRUE" opt in; everything else stays strict.
func sessionPubkeysAccepted() bool {
	switch os.Getenv(SessionPubkeyOptInEnv) {
	case "1", "true", "TRUE":
		return true
	default:
		return false
	}
}

// AllowUnsignedAuthEnv gates the A2 empty-signature policy (two-phase, lockout-safe).
// A user signature is the ONLY proof of private-key ownership: pubkeys are public
// on-chain and the challenge binding only proves the challenge was *requested* for
// a pubkey, so an empty signature lets anyone mint a token for any address
// (impersonation). FAIL-CLOSED by default (Wave 1 hardening, 2026-06-28).
//
//   - Default / unset / "0" / "false": empty sigs REJECTED (secure posture).
//   - Explicit opt-in "1" / "true": empty sigs ACCEPTED (dev mode only).
//
// Production (FLY_APP_NAME set) refuses to start with it on (cmd/memba
// productionConfigErrors).
const AllowUnsignedAuthEnv = "MEMBA_ALLOW_UNSIGNED_AUTH"

// UnsignedAuthAllowed reports whether logins without a signature are accepted
// (AllowUnsignedAuthEnv), for features that must stay off while anyone can
// obtain a session for any address.
func UnsignedAuthAllowed() bool { return allowUnsignedAuth() }

// UnsignedAuthAllowedIn is UnsignedAuthAllowed for the environment getenv
// reads, so startup checks can be tested without touching the process env.
func UnsignedAuthAllowedIn(getenv func(string) string) bool {
	return unsignedAuthValue(getenv(AllowUnsignedAuthEnv))
}

func allowUnsignedAuth() bool { return unsignedAuthValue(os.Getenv(AllowUnsignedAuthEnv)) }

func unsignedAuthValue(v string) bool {
	switch v {
	case "1", "true", "TRUE":
		return true // Explicit dev opt-in only
	default:
		return false // Secure default: reject unsigned auth
	}
}

// logAuthLogin emits the auth_login gate signal — a structured, countable log line
// (the backend has no metrics backend yet). result ∈ {signed, signed_invalid,
// signed_invalid_rejected, empty_allowed, empty_rejected, address_only,
// address_only_rejected, chain_mismatch, replay}; operators aggregate/alert
// on metric="auth_login" to watch the signed-login ratio before flipping
// AllowUnsignedAuthEnv to enforce. "signed_invalid" means a signature was present but
// did not verify (e.g. an Adena canonical-doc mismatch) and was accepted in phase 1.
func logAuthLogin(result, address, chainID string) {
	metrics.AuthLoginTotal.WithLabelValues(result).Inc()
	slog.Info("auth_login",
		"metric", "auth_login",
		"result", result,
		"address", address,
		"chain_id", chainID,
	)
}

func MakeToken(
	privateKey ed25519.PrivateKey,
	publicKey ed25519.PublicKey,
	tokenDuration time.Duration,
	infoJSON string,
	signatureBase64 string,
	policy LoginPolicy,
) (*membav1.Token, error) {
	if policy.ConsumeNonce == nil {
		return nil, errors.New("login nonce store not configured")
	}
	defaultChainID, acceptedChainIDs := policy.DefaultChainID, policy.AcceptedChainIDs
	infoBytes := []byte(infoJSON)

	// AUTH-SESSION-REJECT-01 (Phase 1.9b defensive measure):
	// Adena 1.20+ is expected to ship multichain session-pubkey signatures
	// using derived subaccount keys. The session pubkey would parse and
	// derive an address, but that address ≠ the user's main on-chain account
	// — silently misattributing identity.
	//
	// We cannot tell a session secp256k1 pubkey from a main one by inspection
	// alone, so the defensive contract is to refuse TokenRequestInfo payloads
	// that carry fields we don't recognise. Adena 1.20+ is expected to add a
	// session_* / parent_* signal; strict unmarshal trips on it and we log
	// the reject so operators know when the rollout hits production.
	//
	// Kill switch: SessionPubkeyOptInEnv ("MEMBA_ACCEPT_SESSION_PUBKEYS=1")
	// flips back to DiscardUnknown:true once we explicitly opt in.
	var info membav1.TokenRequestInfo
	unmarshaler := protojson.UnmarshalOptions{DiscardUnknown: sessionPubkeysAccepted()}
	if err := unmarshaler.Unmarshal(infoBytes, &info); err != nil {
		slog.Warn(SessionRejectCode+": TokenRequestInfo unmarshal failed",
			"err", err.Error(),
			"opt_in_env", SessionPubkeyOptInEnv,
			"hint", "if this is an Adena 1.20+ session signature, set MEMBA_ACCEPT_SESSION_PUBKEYS=1 to opt in")
		return nil, errors.Wrap(err, "failed to unmarshal token request info ("+SessionRejectCode+": strict — set "+SessionPubkeyOptInEnv+"=1 to opt in)")
	}

	if info.Kind != ClientMagic {
		return nil, errors.New("invalid client magic — possible phishing attempt")
	}

	prefix := info.UserBech32Prefix
	if prefix == "" {
		return nil, errors.New("missing user bech32 prefix")
	}

	// Validate the challenge embedded in the request.
	if err := ValidateChallenge(publicKey, info.Challenge); err != nil {
		return nil, errors.Wrap(err, "invalid challenge")
	}

	// AUTH-CHAINID-01: derive the chain this auth is for. Prefer the
	// client-provided value; fall back to the server's default. A token with
	// no chain is never minted: ValidateToken refuses it.
	effectiveChainID := info.ChainId
	if effectiveChainID == "" {
		effectiveChainID = defaultChainID
		if effectiveChainID == "" {
			slog.Warn("auth: login refused — no chain_id from the client and no server default (set GNO_CHAIN_ID)")
			return nil, ErrLoginNoChain
		}
		slog.Info("auth: using server default chain_id", "chain_id", effectiveChainID)
	}

	// The Gno login proves a Gno key and yields a Gno address: it never mints
	// into the EVM chain namespace, whatever the accepted set says (an empty
	// set accepts any chain). EVM identities come only from Sign-In with
	// Ethereum, which binds the EVM address it proves.
	if IsEVMChainID(effectiveChainID) {
		slog.Warn(ChainMismatchCode+": refusing a Gno login for an EVM chain",
			"requested_chain_id", effectiveChainID)
		logAuthLogin("chain_mismatch", "", effectiveChainID)
		return nil, errors.New("login is for a chain this server does not serve (" +
			ChainMismatchCode + ")")
	}

	// F-29: refuse to mint for a chain we will not later validate.
	//
	// The mirror of the ValidateToken check, applied at issue time so the two
	// cannot disagree. Deliberately identical in shape — same empty-value
	// semantics, so behaviour is unchanged for every configuration that works
	// today:
	//   - empty accepted set  -> accept any chain (legacy/unconfigured mode)
	//   - empty effective id  -> refused above
	// A legacy client that sends no chain_id still succeeds: effectiveChainID
	// has already fallen back to defaultChainID above, and the accepted set
	// defaults to exactly that value (parseAcceptedChainIDs).
	if accepted := nonEmpty(acceptedChainIDs); len(accepted) > 0 &&
		!slices.Contains(accepted, effectiveChainID) {
		slog.Warn(ChainMismatchCode+": refusing to mint a token for an unserved chain",
			"requested_chain_id", effectiveChainID,
			"accepted_chain_ids", accepted,
			"client_supplied", info.ChainId != "")
		logAuthLogin("chain_mismatch", "", effectiveChainID)
		return nil, errors.New("login is for a chain this server does not serve (" +
			ChainMismatchCode + ")")
	}

	// If the challenge was bound to a chain (newer GetChallenge clients), it
	// must match the effective chain we're about to issue a token for.
	if info.Challenge != nil && info.Challenge.ChainId != "" && info.Challenge.ChainId != effectiveChainID {
		slog.Warn("auth: challenge chain_id mismatch",
			"challenge_chain_id", info.Challenge.ChainId,
			"effective_chain_id", effectiveChainID)
		return nil, errors.New("challenge was issued for a different chain — request a new challenge")
	}

	// Derive the user's address — pubkey is REQUIRED (v5: address-only rejected, v6: pubkey binding enforced).
	// loginResult is the auth_login result of an accepted login, recorded once
	// the nonce is consumed (a replay is recorded as "replay" instead).
	var chainUserAddress, universalAddress, loginResult string

	if info.UserPubkeyJson != "" {
		// Standard path: parse pubkey → derive address.
		userPubKey, err := ParsePubKeyJSON(info.UserPubkeyJson)
		if err != nil {
			return nil, errors.Wrap(err, "failed to parse user pubkey")
		}
		addressBytes := userPubKey.Address()

		chainUserAddress, err = bech32.ConvertAndEncode(prefix, addressBytes)
		if err != nil {
			return nil, errors.Wrap(err, "failed to encode bech32 address")
		}

		// v6 AUTH-01: challenge↔pubkey binding. This existed only to stop empty-sig
		// impersonation (attacker replays a challenge with a victim's *public* pubkey).
		// A real signature makes that impossible, so the binding is required only on the
		// EMPTY-sig path; the SIGNED path may use an unbound challenge (needed so
		// untransacted wallets — whose pubkey is not on-chain — can authenticate by
		// proving key ownership; the pubkey comes from Adena's sign response). See §9.
		if info.Challenge != nil && info.Challenge.BoundPubkeyHash != "" {
			// When bound, always verify it matches (defense in depth, both paths).
			expectedHash := hashPubkey(info.UserPubkeyJson)
			if info.Challenge.BoundPubkeyHash != expectedHash {
				slog.Warn("pubkey-bound challenge mismatch",
					"expected_hash", info.Challenge.BoundPubkeyHash,
					"provided_hash", expectedHash)
				return nil, errors.New("challenge was issued for a different pubkey — request a new challenge")
			}
		} else if signatureBase64 == "" {
			// Unbound AND unsigned = no proof of ownership at all. Reject.
			slog.Warn("unbound challenge with no signature rejected",
				"address", chainUserAddress)
			return nil, errors.New("challenge must be bound to a pubkey or accompanied by a signature")
		}
		// else: unbound but signed — the signature verification below is the proof.

		// A2: a user signature is the only proof of private-key ownership. Verify
		// it when present; gate the empty case behind the two-phase enforcement
		// switch (AllowUnsignedAuthEnv) and record the auth_login gate signal.
		if signatureBase64 != "" {
			// Adena has no ADR-036 — it signs only tx-shaped docs. The login proof
			// is therefore a non-broadcast tx-shaped challenge embedding the server
			// nonce + chain_id, verified over gno-canonical sign-bytes
			// (LoginChallengeSignBytes). The challenge nonce (validated above for
			// server-signature/expiry/replay and bound to this pubkey) is the
			// anti-replay binding; chain binding comes from the signDoc chain_id.
			if _, verr := VerifyLoginChallengeSignature(
				userPubKey, policy.domains(), effectiveChainID, chainUserAddress, info.Challenge.Nonce, signatureBase64,
			); verr != nil {
				// Present-but-invalid signature — most often Adena's canonical sign-doc
				// bytes diverging from LoginChallengeSignBytes. Gate it exactly like the
				// empty-sig case: enforce only in phase 2. Phase 1 must NOT hard-fail
				// (that caused a 403 login outage when the frontend began sending real
				// Adena signatures that did not yet match the reconstructed doc).
				if !allowUnsignedAuth() {
					logAuthLogin("signed_invalid_rejected", chainUserAddress, effectiveChainID)
					slog.Warn("auth: AUTH-UNSIGNED-01 — user signature did not verify (enforcement on)",
						"address", chainUserAddress, "err", verr.Error())
					return nil, errors.New("invalid user signature")
				}
				loginResult = "signed_invalid"
				// Present-but-invalid signature is accepted in phase 1 (log-only) and
				// tracked via the auth_login gate signal above — NOT by logging the
				// sensitive reconstructed sign-bytes / signature / pubkey (the
				// signed-login reconciliation that block served is complete).
			} else {
				loginResult = "signed"
			}
		} else {
			// A2.phase1: empty signature = NO cryptographic proof of key ownership.
			// Pubkeys are public and the challenge binding only proves the challenge
			// was requested for this pubkey, so an empty sig is impersonation-capable.
			if !allowUnsignedAuth() {
				logAuthLogin("empty_rejected", chainUserAddress, effectiveChainID)
				slog.Warn("auth: AUTH-UNSIGNED-01 — empty user signature rejected (enforcement on)",
					"address", chainUserAddress)
				return nil, errors.New("user signature is required")
			}
			loginResult = "empty_allowed"
			slog.Warn("auth: AUTH-UNSIGNED-01 — token minted WITHOUT a user signature "+
				"(impersonation-capable; set "+AllowUnsignedAuthEnv+"=0 to enforce)",
				"address", chainUserAddress,
				"chain_id", effectiveChainID)
		}

		universalAddress, err = bech32.ConvertAndEncode(UniversalBech32Prefix, addressBytes)
		if err != nil {
			return nil, errors.Wrap(err, "failed to encode universal address")
		}
	} else if info.UserAddress != "" {
		// Address-only path: an UNTRANSACTED wallet whose public key Adena will
		// neither reveal nor sign for (Adena #800). There is no cryptographic proof
		// of ownership — anyone with a valid challenge could claim any address — so
		// this is impersonation-capable and is allowed ONLY under the unsigned-auth
		// gate (the testnet posture). When signed auth is ENFORCED
		// (MEMBA_ALLOW_UNSIGNED_AUTH=0, the mainnet posture) it is rejected, and the
		// user must register a pubkey first (one on-chain tx — the "Activate wallet"
		// flow). This deliberately re-opens the v5-rejected path behind the gate so
		// any wallet can sign in on testnet.
		if !allowUnsignedAuth() {
			logAuthLogin("address_only_rejected", info.UserAddress, effectiveChainID)
			slog.Warn("auth: AUTH-UNSIGNED-01 — address-only auth rejected (enforcement on)",
				"address", info.UserAddress)
			return nil, errors.New("pubkey required — activate your wallet (one on-chain tx) to register its key (" +
				ActivationRequiredCode + ")")
		}
		_, addrData, derr := bech32.DecodeAndConvert(info.UserAddress)
		if derr != nil {
			return nil, errors.Wrap(derr, "invalid user_address")
		}
		chainUserAddress = info.UserAddress
		uaddr, uerr := bech32.ConvertAndEncode(UniversalBech32Prefix, addrData)
		if uerr != nil {
			return nil, errors.Wrap(uerr, "failed to encode universal address")
		}
		universalAddress = uaddr
		loginResult = "address_only"
		slog.Warn("auth: AUTH-UNSIGNED-01 — token minted from ADDRESS ONLY "+
			"(untransacted wallet; impersonation-capable; set "+AllowUnsignedAuthEnv+"=0 to enforce)",
			"address", chainUserAddress, "chain_id", effectiveChainID)
	} else {
		return nil, errors.New("either user_pubkey_json or user_address must be provided")
	}

	// Every check has passed: use the challenge up. Done here, after the
	// signature check, so a forged or broken signature cannot burn the nonce
	// of the user's real login; and before the token, so a replay gets none.
	challengeExp, err := decodeTime(info.Challenge.GetExpiration())
	if err != nil {
		return nil, errors.Wrap(err, "failed to parse challenge expiration")
	}
	fresh, err := policy.ConsumeNonce(info.Challenge.GetNonce(), challengeExp)
	if err != nil {
		return nil, errors.Wrap(err, "failed to record login nonce")
	}
	if !fresh {
		logAuthLogin("replay", chainUserAddress, effectiveChainID)
		return nil, ErrChallengeUsed
	}
	logAuthLogin(loginResult, chainUserAddress, effectiveChainID)

	nonce, err := makeNonce()
	if err != nil {
		return nil, errors.Wrap(err, "failed to make nonce")
	}

	token := &membav1.Token{
		Nonce:       encodeBytes(nonce),
		UserAddress: universalAddress,
		Expiration:  encodeTime(time.Now().Add(tokenDuration)),
		ChainId:     effectiveChainID,
	}
	tokenBytes, err := proto.Marshal(token)
	if err != nil {
		return nil, errors.Wrap(err, "failed to marshal token")
	}
	token.ServerSignature = encodeBytes(ed25519.Sign(privateKey, tokenBytes))
	return token, nil
}

// ValidateToken checks the server signature and expiry of a token.
//
// AUTH-CHAINID-01: a token must carry a chain; one without (issued before
// chain binding) is refused. If any acceptedChainIDs are given, the token's
// chain must be one of them — this rejects tokens issued for a chain the server
// does not serve. Passing multiple chain IDs supports a transition window (e.g.
// test12 -> test13) where the backend serves both chains at once. An empty
// acceptedChainIDs accepts any chain (legacy/unconfigured mode).
func ValidateToken(publicKey ed25519.PublicKey, token *membav1.Token, acceptedChainIDs ...string) error {
	if token == nil {
		return errors.New("missing token")
	}
	exp, err := decodeTime(token.Expiration)
	if err != nil {
		return errors.Wrap(err, "failed to parse expiration")
	}
	if !exp.After(time.Now()) {
		return errors.New("token expired")
	}

	clean := proto.Clone(token).(*membav1.Token)
	clean.ServerSignature = ""
	tokenBytes, err := proto.Marshal(clean)
	if err != nil {
		return errors.Wrap(err, "failed to marshal token data")
	}
	sigBytes, err := decodeBytes(token.ServerSignature)
	if err != nil {
		return errors.Wrap(err, "failed to decode server signature")
	}
	if !ed25519.Verify(publicKey, tokenBytes, sigBytes) {
		return errors.New("invalid server signature on token")
	}

	// AUTH-CHAINID-01: enforce chain binding against the accepted set.
	// Shares nonEmpty with MakeToken's F-29 issue-time check on purpose.
	if token.ChainId == "" {
		return errors.New("token has no chain id")
	}
	accepted := nonEmpty(acceptedChainIDs)
	if len(accepted) > 0 && !slices.Contains(accepted, token.ChainId) {
		slog.Warn("auth: token chain mismatch",
			"token_chain_id", token.ChainId,
			"accepted_chain_ids", accepted)
		return errors.New("token issued for a different chain")
	}

	return nil
}

// ------------------------------------------------------------------
// ADR-036 + Pubkey helpers
// ------------------------------------------------------------------

// MakeADR36SignDoc builds a Cosmos ADR-036 sign document.
//
// AUTH-CHAINID-01 (advisory MEMBA-2026-001): chainID is now embedded in the
// signDoc. Previously hardcoded to "", which made signatures bit-identical
// across chains and exposed Memba to cross-chain replay once it ran on
// multiple Gno networks (test12, gnoland1). chainID must be safely
// JSON-encoded since it lands inside the JSON template.
func MakeADR36SignDoc(data []byte, signerAddress, chainID string) []byte {
	const template = `{"account_number":"0","chain_id":%s,"fee":{"amount":[],"gas":"0"},"memo":"","msgs":[{"type":"sign/MsgSignData","value":{"data":%s,"signer":%s}}],"sequence":"0"}`
	chainJSON, _ := json.Marshal(chainID)
	dataJSON, _ := json.Marshal(base64.StdEncoding.EncodeToString(data))
	signerJSON, _ := json.Marshal(signerAddress)
	return fmt.Appendf(nil, template, string(chainJSON), string(dataJSON), string(signerJSON))
}

// ParsePubKeyJSON parses an Amino-JSON encoded secp256k1 public key.
func ParsePubKeyJSON(pubkeyJSON string) (*secp256k1.PubKey, error) {
	pk := struct {
		Type  string `json:"type"`
		Value []byte `json:"value"`
	}{}
	if err := json.Unmarshal([]byte(pubkeyJSON), &pk); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal pubkey json")
	}
	if pk.Type != "tendermint/PubKeySecp256k1" {
		return nil, fmt.Errorf("unsupported pubkey type: %s", pk.Type)
	}
	pubkey := secp256k1.PubKey{}
	if err := pubkey.UnmarshalAmino(pk.Value); err != nil {
		return nil, errors.Wrap(err, "failed to unmarshal amino pubkey")
	}
	return &pubkey, nil
}
