package service

import (
	"context"
	"crypto/ed25519"
	srand "crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect"
	"golang.org/x/sync/singleflight"
	"google.golang.org/protobuf/encoding/protojson"

	membav1 "github.com/samouraiworld/memba/backend/gen/memba/v1"
	"github.com/samouraiworld/memba/backend/internal/attestation"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/metrics"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
)

// MultisigService implements the ConnectRPC MultisigService.
type MultisigService struct {
	db         *sql.DB
	publicKey  ed25519.PublicKey
	privateKey ed25519.PrivateKey
	// chainID is the Gno chain this server is configured for (env GNO_CHAIN_ID).
	// Used to bind newly-minted auth tokens to a specific chain (AUTH-CHAINID-01).
	chainID string
	// acceptedChainIDs is the set of chain IDs whose tokens this server will
	// VALIDATE. Defaults to {chainID}; set MEMBA_ACCEPTED_CHAIN_IDS (comma-
	// separated) to serve multiple chains during a transition (e.g. test12->test13)
	// so flipping the frontend default doesn't 401 the other chain's sessions.
	acceptedChainIDs []string
	// loginDomains are the site domains a Gno login memo may name (env
	// MEMBA_LOGIN_DOMAINS). Empty means auth.DefaultLoginDomain.
	loginDomains []string
	// verifyOnChainQuest is a test seam for server-side quest verification.
	// nil in production (the real defaultVerifyOnChainQuest is used); tests
	// inject a deterministic stub so they never hit the network. See quest_verify.go.
	verifyOnChainQuest func(ctx context.Context, addr, questID, proof string) (bool, error)

	// userLimiter is the per-address quest rate limiter (Q-03). nil disables it
	// (the default in tests); production wires it via SetUserLimiter with the app
	// context so the GC goroutine stops on shutdown.
	userLimiter *ratelimit.Limiter

	// attSigner issues on-chain attestation vouchers (Q-05). nil disables
	// attestation (the default; production sets it from MEMBA_ATTESTATION_SEED
	// bound to QUEST_SIGNER_CHAIN_ID). attState tells a plain "off" apart from a
	// refused, misconfigured signer (O4), which GetAttestationVouchers reports as
	// Unavailable instead of an empty answer.
	attSigner *attestation.Signer
	attState  attestation.State

	// Home snapshot cache (Phase 2) — single entry per chain_id, in-memory,
	// serve-stale-on-error. See home_rpc.go.
	homeCacheMu  sync.RWMutex
	homeCached   map[string]*membav1.HomeSnapshot
	homeCachedAt map[string]time.Time
	// homeRefusedAt remembers wrong-chain refusals per cache key (guarded by
	// homeCacheMu, created lazily).
	homeRefusedAt map[string]time.Time
	homeQuery     queryFunc
	// homeGroup collapses concurrent cache misses per chain_id so only one
	// assembly (8 network/DB reads) runs at a time — the rest share its result.
	homeGroup singleflight.Group

	// nftIndexedRealms are the realms the NFT event tailer watches on this
	// server's chain; empty when the tailer is off (NFT_INDEXER_DISABLED=1).
	// The home snapshot reads indexer progress for these realms only, so a
	// cursor row left in nft_indexer_state by another chain is never served.
	nftIndexedRealms []string

	// Feed stats cache (B.5) — a single global entry (the stats have no chain_id
	// dimension), in-memory, serve-stale-on-error. feedStatsGroup collapses
	// concurrent cache misses so only one 4-query DB fan-out (3× COUNT + the
	// most-replied query) runs per TTL — protects the DB from the concurrent-
	// reader thundering herd of a traffic spike. See GetFeedStats in feed_rpc.go.
	feedStatsMu       sync.RWMutex
	feedStatsCached   *membav1.GetFeedStatsResponse
	feedStatsCachedAt time.Time
	feedStatsGroup    singleflight.Group

	// Block Party (B6): feature flag + seed RPC source for the daily-challenge
	// block fetcher. Disabled (false, empty seed) by default; wired in
	// production via SetBlockParty from BLOCKPARTY_ENABLED /
	// BLOCKPARTY_SEED_RPC_URL / BLOCKPARTY_SEED_CHAIN_ID.
	blockPartyEnabled     bool
	blockPartySeedRPC     string
	blockPartySeedChainID string

	// siwe is the Sign-In with Ethereum configuration (ConfigureSiwe). The
	// zero value is off: the SIWE RPCs answer Unimplemented and no EVM token
	// validates.
	siwe siweConfig
	// walletSessions opens the memba session of a login through the Adena
	// IdP (SetWalletSessions). nil: GetWalletSessionToken answers
	// Unimplemented.
	walletSessions WalletSessionClaimer
	// Safes (EVM multisig) lists and names: off unless Safe chains are configured.
	safes safeRegistry

	// lbRebuilding guards the background user_ranks rebuild (perf W1.3): a
	// stale-cache leaderboard read serves the current cache and triggers at
	// most one detached recompute instead of paying the full aggregation on
	// the request path. See GetLeaderboard / rebuildLeaderboardAsync.
	lbRebuilding atomic.Bool
}

// parseAcceptedChainIDs splits a comma-separated env value into a trimmed,
// non-empty set. When the env is unset, it falls back to the single configured
// chain (or nil/legacy-any when that is also empty).
func parseAcceptedChainIDs(env, defaultChainID string) []string {
	if strings.TrimSpace(env) == "" {
		if defaultChainID == "" {
			return nil
		}
		return []string{defaultChainID}
	}
	var out []string
	for p := range strings.SplitSeq(env, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// NewMultisigService creates a MultisigService.
// If ED25519_SEED is set (64 hex chars = 32 bytes), the keypair is deterministic
// and survives restarts. Otherwise a new keypair is generated and the seed is
// logged so the operator can persist it.
func NewMultisigService(db *sql.DB) (*MultisigService, error) {
	var privateKey ed25519.PrivateKey
	var publicKey ed25519.PublicKey

	if seedHex := os.Getenv("ED25519_SEED"); seedHex != "" {
		seed, err := hex.DecodeString(seedHex)
		if err != nil || len(seed) != ed25519.SeedSize {
			return nil, fmt.Errorf("ED25519_SEED must be %d hex chars", ed25519.SeedSize*2)
		}
		privateKey = ed25519.NewKeyFromSeed(seed)
		publicKey = privateKey.Public().(ed25519.PublicKey)
		slog.Info("loaded server keypair from ED25519_SEED")
	} else {
		var err error
		publicKey, privateKey, err = ed25519.GenerateKey(srand.Reader)
		if err != nil {
			return nil, err
		}
		slog.Warn("generated ephemeral keypair — set ED25519_SEED to persist",
			"pubkey_prefix", hex.EncodeToString(publicKey[:8])+"…")
	}

	chainID := os.Getenv("GNO_CHAIN_ID")
	if chainID == "" {
		slog.Warn("GNO_CHAIN_ID not set — a login whose client sends no chain_id will be refused")
	}

	loginDomains, err := auth.ParseLoginDomains(os.Getenv(auth.LoginDomainsEnv))
	if err != nil {
		return nil, err
	}
	slog.Info("auth: login memo domains", "domains", loginDomains)

	acceptedChainIDs := parseAcceptedChainIDs(os.Getenv("MEMBA_ACCEPTED_CHAIN_IDS"), chainID)
	if len(acceptedChainIDs) == 0 {
		// F-29b: this is not "chain checking is off", it is "EVERY chain is
		// accepted". Reaching it needs MEMBA_ACCEPTED_CHAIN_IDS *and*
		// GNO_CHAIN_ID both blank, which is exactly what someone does when they
		// mean to disable the restriction — so it fails open at the moment an
		// operator believes they are tightening it. Logged at WARN because the
		// Info line it replaces made an accept-any server look routine.
		slog.Warn("auth: NO accepted chain IDs configured — tokens from ANY chain will be accepted",
			"hint", "set GNO_CHAIN_ID (and optionally MEMBA_ACCEPTED_CHAIN_IDS); never blank both to 'disable' the check")
	} else {
		slog.Info("auth: accepted token chain IDs", "chain_id", chainID, "accepted_chain_ids", acceptedChainIDs)
	}

	return &MultisigService{
		db:               db,
		publicKey:        publicKey,
		privateKey:       privateKey,
		chainID:          chainID,
		acceptedChainIDs: acceptedChainIDs,
		loginDomains:     loginDomains,
		homeCached:       make(map[string]*membav1.HomeSnapshot),
		homeCachedAt:     make(map[string]time.Time),
		homeQuery:        abciQuery,
	}, nil
}

// SetUserLimiter installs the per-address quest rate limiter (Q-03). Wired in
// production (cmd/memba) with the app context; left nil in tests, which disables
// per-user limiting so existing quest tests are unaffected.
func (s *MultisigService) SetUserLimiter(l *ratelimit.Limiter) {
	s.userLimiter = l
}

// SetAttestationSigner installs the offline attestation signer (Q-05). Wired in
// production from attestation.NewBoundSigner; nil (the default, incl. tests)
// disables attestation so no vouchers are issued and GetAttestationVouchers is
// empty. Fails closed on a signer with no chain binding (O4): it is refused and
// attestation reports StateDisabledUnbound.
func (s *MultisigService) SetAttestationSigner(signer *attestation.Signer) {
	switch {
	case signer == nil:
		s.attSigner, s.attState = nil, attestation.StateOff
	case signer.ChainID() == "":
		slog.Error("attestation signer refused: not bound to a chain")
		s.attSigner, s.attState = nil, attestation.StateDisabledUnbound
	default:
		s.attSigner, s.attState = signer, attestation.StateEnabled
	}
}

// DisableAttestation records that a signer seed is configured but was refused
// (O4 chain binding or an invalid seed). No voucher is issued, and
// GetAttestationVouchers answers Unavailable so the misconfiguration is visible.
func (s *MultisigService) DisableAttestation(state attestation.State) {
	s.attSigner, s.attState = nil, state
}

// SetBlockParty enables/disables the Block Party feature and configures the
// seed RPC node (and the chain id it must prove) used to derive daily
// challenge blocks. An empty seedRPC or seedChainID leaves the previously
// configured value (including the built-in defaults) untouched, so callers
// can toggle `enabled` without needing to know either. If you override the
// URL to a node on a different chain, override the chain id with it — the
// fetcher hard-fails on a mismatch rather than seed from the wrong chain.
func (s *MultisigService) SetBlockParty(enabled bool, seedRPC, seedChainID string) {
	s.blockPartyEnabled = enabled
	if seedRPC != "" {
		s.blockPartySeedRPC = seedRPC
	}
	if seedChainID != "" {
		s.blockPartySeedChainID = seedChainID
	}
}

// SetNFTIndexedRealms records the realms the NFT event tailer watches. Wired
// in production (cmd/memba) only when the tailer runs; left empty otherwise,
// which makes the home snapshot report no NFT indexer progress.
func (s *MultisigService) SetNFTIndexedRealms(realms []string) {
	s.nftIndexedRealms = slices.Clone(realms)
}

// blockPartyFetcher returns the httpBlockFetcher configured for this service,
// defaulting to the gnoland-1 sentry with a gnoland-1 identity requirement.
func (s *MultisigService) blockPartyFetcher() httpBlockFetcher {
	url := s.blockPartySeedRPC
	if url == "" {
		// Mainnet (2026-09-23): the default must name the LIVE chain so a
		// re-enable without the secret cannot seed from a dead or wrong one
		// (a retired-testnet secret + default did exactly that before). The
		// sentry rather than the canonical node: same split as FEED_RPC_URL —
		// the public node 403-throttles sustained polling from Fly egress.
		url = "https://rpc.mainnet.samourai.live:443"
	}
	chainID := s.blockPartySeedChainID
	if chainID == "" {
		chainID = "gnoland-1"
	}
	return httpBlockFetcher{rpcURL: url, expectChainID: chainID}
}

// rateLimitUser enforces the per-address quest quota for endpoint. Returns a
// ResourceExhausted error when the wallet has exceeded its quota, nil otherwise
// (including when no limiter is configured). The error is deliberately terse —
// it carries no per-user detail an attacker could use to probe the window.
func (s *MultisigService) rateLimitUser(addr, endpoint string) error {
	if s.userLimiter == nil {
		return nil
	}
	if !s.userLimiter.AllowKey(addr, endpoint) {
		// Observability (Q-16): the farming/sybil signal. The counter is the durable
		// signal (alert on its rate); the Warn is a supplementary breadcrumb. Both
		// fire only on rejection, off the hot success path. Log volume is bounded by
		// the per-IP limiter per source, but scales with attacker count under
		// coordinated abuse — sample/downgrade to Debug if a real wave makes it noisy.
		metrics.QuestRateLimitExceeded.WithLabelValues(endpoint).Inc()
		slog.Warn("quest rate limit exceeded", "address", addr, "endpoint", endpoint)
		return connect.NewError(connect.CodeResourceExhausted, fmt.Errorf("quest rate limit exceeded — slow down and retry shortly"))
	}
	return nil
}

// authenticate validates a token and returns the user address. The rejection
// reason goes to logs ONLY — the wire carries a message-less Unauthenticated,
// same hygiene as GetToken's tokenDenied (2026-02 b64fd7f): token state
// (expired vs bad signature vs wrong chain, plus wrapped decode detail) is an
// oracle clients don't need, and no frontend parses these messages. If a
// client ever needs to distinguish a case, use the bare-code pattern
// (see auth.SessionRejectCode) — never the raw error.
//
// It accepts Gno sessions only. A token in the EVM chain namespace (issued by
// Sign-In with Ethereum) names an EVM identity, which no handler behind
// authenticate is written for, so it is refused here before any other check,
// even when no accepted chain set is configured. A handler that serves EVM
// identities opts in explicitly through its own entry point.
func (s *MultisigService) authenticate(token *membav1.Token) (string, error) {
	if token != nil && auth.IsEVMChainID(token.ChainId) {
		slog.Warn("authenticate: EVM-chain token refused by a Gno-only handler", "chain_id", token.ChainId)
		return "", connect.NewError(connect.CodeUnauthenticated, nil)
	}
	if err := auth.ValidateToken(s.publicKey, token, s.acceptedChainIDs...); err != nil {
		slog.Warn("authenticate: token rejected", "error", err)
		return "", connect.NewError(connect.CodeUnauthenticated, nil)
	}
	return token.UserAddress, nil
}

// ValidateRESTToken validates a JSON-encoded auth token from an Authorization header.
// Used by REST endpoints (IPFS upload, analyst) that can't use ConnectRPC's token field.
func (s *MultisigService) ValidateRESTToken(tokenJSON string) error {
	_, err := s.ValidateRESTTokenAddress(tokenJSON)
	return err
}

// ValidateRESTTokenAddress is ValidateRESTToken that also returns the token's user
// address on success — for REST callers that need the authenticated identity (e.g.
// the per-wallet image-upload cap). Same validation contract as ValidateRESTToken.
func (s *MultisigService) ValidateRESTTokenAddress(tokenJSON string) (string, error) {
	addr, _, err := s.ValidateRESTTokenIdentity(tokenJSON)
	return addr, err
}

// ValidateRESTTokenIdentity is ValidateRESTTokenAddress that also returns the
// chain the token was issued for (ValidateToken refuses a token that names none) — for
// an endpoint that serves one chain only. Validation accepts every chain in
// acceptedChainIDs; narrowing to one is the caller's.
func (s *MultisigService) ValidateRESTTokenIdentity(tokenJSON string) (addr, chainID string, err error) {
	// protojson, not encoding/json: it accepts both the proto field names
	// (user_address) and their JSON names (userAddress). The frontend stores
	// the session token camelCase (useAuth.saveToken) and sends that string as
	// the Bearer, which encoding/json decoded to an empty address and
	// signature — every upload / arcade-submit request failed with 401.
	var token membav1.Token
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal([]byte(tokenJSON), &token); err != nil {
		return "", "", fmt.Errorf("invalid token format: %w", err)
	}
	// REST endpoints are Gno-only, like authenticate: an EVM-chain token is
	// refused before validation.
	if auth.IsEVMChainID(token.ChainId) {
		return "", "", errors.New("token is for an EVM chain")
	}
	if err := auth.ValidateToken(s.publicKey, &token, s.acceptedChainIDs...); err != nil {
		return "", "", err
	}
	return token.UserAddress, token.ChainId, nil
}

// AllowUser applies the per-authenticated-wallet cap of endpoint (a
// ratelimit.*Endpoint key) on the shared per-user limiter. Returns true when
// the wallet is under quota — or when no limiter is configured (the default in
// tests), so it's a no-op there.
func (s *MultisigService) AllowUser(addr, endpoint string) bool {
	if s.userLimiter == nil {
		return true
	}
	return s.userLimiter.AllowKey(addr, endpoint)
}

// AllowUpload applies the per-authenticated-wallet App Store media-upload cap
// (AllowUser, same AllowKey machinery as the quest per-wallet caps).
func (s *MultisigService) AllowUpload(addr string) bool {
	return s.AllowUser(addr, ratelimit.ImageUploadEndpoint)
}

// AllowArcadeSubmit applies the per-authenticated-wallet BARRICADE submit cap
// (AllowUser).
func (s *MultisigService) AllowArcadeSubmit(addr string) bool {
	return s.AllowUser(addr, ratelimit.ArcadeSubmitEndpoint)
}

// internalError logs the real error and returns a sanitized connect error.
func internalError(ctx string, err error) error {
	slog.Error(ctx, "error", err)
	return connect.NewError(connect.CodeInternal, nil)
}
