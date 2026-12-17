package ratelimit

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// Config defines per-endpoint rate limiting parameters.
type Config struct {
	// MaxRequests is the maximum number of requests allowed per window.
	MaxRequests int
	// Window is the duration of the rate limit window.
	Window time.Duration
}

// DefaultConfigs returns sensible per-endpoint rate limits.
// Key convention: HTTP method + path prefix (e.g., "GET /api/render").
func DefaultConfigs() map[string]Config {
	return map[string]Config{
		"render": {MaxRequests: 30, Window: time.Minute}, // SPA makes 3-6 ABCI calls on page load
		// "eval" removed in v6 (SEC-01) — /api/eval endpoint was removed
		"rpc":                {MaxRequests: 60, Window: time.Minute},  // ConnectRPC (all service calls combined)
		"tx":                 {MaxRequests: 10, Window: time.Minute},  // Sign/Complete transaction — stricter
		"siwe":               {MaxRequests: 10, Window: time.Minute},  // Sign-In with Ethereum challenge/token — stricter, on top of "rpc"
		"oauth":              {MaxRequests: 5, Window: time.Minute},   // OAuth flows — strict
		"analyst":            {MaxRequests: 10, Window: time.Minute},  // DAO analyst — LLM calls are expensive
		"upload":             {MaxRequests: 5, Window: time.Minute},   // IPFS avatar upload — strict (single downscaled avatar)
		"upload_image":       {MaxRequests: 20, Window: time.Minute},  // App Store media — one listing is up to 7 files (icon + 6 screenshots), so > the strict avatar bucket, plus retries
		"upload_evidence":    {MaxRequests: 20, Window: time.Minute},  // curation evidence texts — a few per application, review or appeal, plus retries
		"nft":                {MaxRequests: 60, Window: time.Minute},  // NFT image/metadata proxy — cacheable reads
		"curation_inbox":     {MaxRequests: 30, Window: time.Minute},  // private curation inbox — each request re-reads access on chain
		"arcade_submit":      {MaxRequests: 20, Window: time.Minute},  // BARRICADE run certify — each triggers a CPU-heavy node re-sim, so per-IP strict
		"marketplace":        {MaxRequests: 30, Window: time.Minute},  // Marketplace agents/escrow render
		"token_launches":     {MaxRequests: 60, Window: time.Minute},  // cached token launch-date map (read)
		"recent_submissions": {MaxRequests: 30, Window: time.Minute},  // fixed mainnet Directory read
		"indexer":            {MaxRequests: 90, Window: time.Minute},  // shared subnet: Live (10/min/tab) plus home/profile reads and bursts
		"safe_tx":            {MaxRequests: 120, Window: time.Minute}, // Safe Transaction Service proxy: list, queue and history reads (cached 10 s)
		"safe_tx_write":      {MaxRequests: 20, Window: time.Minute},  // Safe proposals and confirmations, layered on safe_tx
		"idp-page":           {MaxRequests: 30, Window: time.Minute},  // Adena IdP: /authorize and /v1/authorize/* (one sign-in is 3 or 4 requests)
		"idp-token":          {MaxRequests: 300, Window: time.Minute}, // Adena IdP /token, per IP before client auth: loose, every exchange comes from Keycloak
		"idp-token-client":   {MaxRequests: 120, Window: time.Minute}, // Adena IdP /token, per authenticated client (AllowKey)
		"wallet_session":     {MaxRequests: 10, Window: time.Minute},  // GetWalletSessionToken: one per login; each may fetch the Keycloak JWKS
		"default":            {MaxRequests: 100, Window: time.Minute}, // Fallback for unknown endpoints
	}
}

// Per-user (per-address) quest rate-limit endpoint keys, used with AllowKey.
const (
	// QuestWriteEndpoint gates per-address CompleteQuest / SyncQuests.
	QuestWriteEndpoint = "quest_write"
	// QuestClaimEndpoint gates per-address SubmitQuestClaim (self-report proof).
	QuestClaimEndpoint = "quest_claim"
	// BlockPartySubmitEndpoint gates per-address SubmitScore.
	BlockPartySubmitEndpoint = "blockparty_submit"
	// ImageUploadEndpoint gates per-authenticated-address App Store media uploads
	// (icon + screenshots). Layered under the per-IP `upload_image` bucket: per-IP
	// stops one host flooding; this per-wallet cap stops one authenticated wallet
	// rotating IPs to burn the Lighthouse quota.
	ImageUploadEndpoint = "image_upload"
	// SafeRegisterEndpoint gates per-account RegisterSafe calls, each of which
	// reads the chain to check the Safe and its owners.
	SafeRegisterEndpoint = "safe_register"
	// ArcadeSubmitEndpoint gates per-authenticated-address BARRICADE run submits.
	// Layered under the per-IP `arcade_submit` bucket: per-IP stops one host
	// flooding; this per-wallet cap stops one authenticated wallet rotating IPs to
	// fan out the CPU-heavy re-simulation.
	ArcadeSubmitEndpoint = "arcade_submit"
	// CurationInboxEndpoint gates every per-authenticated-address request to the
	// private curation inbox, reads included, under the per-IP `curation_inbox`
	// bucket; CurationSendEndpoint gates its sends as well.
	CurationInboxEndpoint = "curation_inbox"
	CurationSendEndpoint  = "curation_send"
)

// PerUserQuestConfigs returns the per-address quest rate limits (Q-03). Defaults:
// 10 quest writes/min and 5 self-report claims/min per wallet, overridable via
// MEMBA_QUEST_WRITE_RPM / MEMBA_QUEST_CLAIM_RPM. These layer on top of the per-IP
// limits: per-IP stops one host flooding; per-address stops one wallet farming XP
// across rotated IPs and throttles the expensive on-chain verification fan-out.
//
// envInt is injected so the caller owns os.Getenv (keeps this package
// dependency-free and trivially testable); pass nil for defaults only.
func PerUserQuestConfigs(envInt func(name string, def int) int) map[string]Config {
	if envInt == nil {
		envInt = func(_ string, def int) int { return def }
	}
	return map[string]Config{
		QuestWriteEndpoint:       {MaxRequests: envInt("MEMBA_QUEST_WRITE_RPM", 10), Window: time.Minute},
		QuestClaimEndpoint:       {MaxRequests: envInt("MEMBA_QUEST_CLAIM_RPM", 5), Window: time.Minute},
		BlockPartySubmitEndpoint: {MaxRequests: envInt("MEMBA_BLOCKPARTY_SUBMIT_RPM", 10), Window: time.Minute},
		// Per-wallet App Store media cap: comfortably covers one full listing (7 files)
		// plus retries, but bounds a single authenticated wallet's Lighthouse fan-out.
		ImageUploadEndpoint: {MaxRequests: envInt("MEMBA_IMAGE_UPLOAD_RPM", 30), Window: time.Minute},
		// Per-wallet BARRICADE submit cap: a player certifies a handful of runs a
		// day, so this bounds one wallet's re-simulation fan-out across rotated IPs.
		ArcadeSubmitEndpoint: {MaxRequests: envInt("MEMBA_ARCADE_SUBMIT_RPM", 20), Window: time.Minute},
		// Per-wallet curation inbox caps. Every request reads access from a node...
		CurationInboxEndpoint: {MaxRequests: envInt("MEMBA_CURATION_INBOX_RPM", 30), Window: time.Minute},
		// ...and a send adds to a conversation, not a feed.
		CurationSendEndpoint: {MaxRequests: envInt("MEMBA_CURATION_SEND_RPM", 12), Window: time.Minute},
		// Per-account Safe registrations: each one reads the chain (code, owners).
		SafeRegisterEndpoint: {MaxRequests: envInt("MEMBA_SAFE_REGISTER_RPM", 10), Window: time.Minute},
		"default":            {MaxRequests: 10, Window: time.Minute},
	}
}

// entry holds the counter and expiry for a single IP+endpoint pair.
type entry struct {
	count  int
	expiry time.Time
}

// Limiter provides per-endpoint, per-IP rate limiting with /24 subnet bucketing.
type Limiter struct {
	mu      sync.Mutex
	entries map[string]*entry // key: "subnet:endpoint"
	configs map[string]Config
}

// New creates a new Limiter. The GC goroutine runs until ctx is cancelled.
func New(ctx context.Context, configs map[string]Config) *Limiter {
	if configs == nil {
		configs = DefaultConfigs()
	}
	l := &Limiter{
		entries: make(map[string]*entry),
		configs: configs,
	}
	go l.gc(ctx)
	return l
}

// Allow checks whether a request from the given IP to the given endpoint is
// allowed. The IP is bucketed by /24 (IPv4) or /48 (IPv6) subnet. endpoint should
// match a key in the configs map (e.g., "render", "rpc").
func (l *Limiter) Allow(ip, endpoint string) bool {
	return l.AllowKey(subnetKey(ip), endpoint)
}

// AllowKey rate-limits an arbitrary identity key (e.g. an authenticated wallet
// address) per endpoint, using the same window/quota machinery as Allow but
// WITHOUT subnet bucketing — the key is used verbatim. This is the per-user layer
// that complements the per-IP Allow: a sybil farm rotating IPs still shares one
// bucket per address, and one wallet behind many IPs can't fan out past its quota.
func (l *Limiter) AllowKey(idKey, endpoint string) bool {
	key := idKey + ":" + endpoint

	cfg, ok := l.configs[endpoint]
	if !ok {
		cfg = l.configs["default"]
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	e, ok := l.entries[key]
	if !ok || now.After(e.expiry) {
		l.entries[key] = &entry{count: 1, expiry: now.Add(cfg.Window)}
		return true
	}
	e.count++
	return e.count <= cfg.MaxRequests
}

// gc cleans up expired entries every minute.
func (l *Limiter) gc(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.mu.Lock()
			now := time.Now()
			for k, e := range l.entries {
				if now.After(e.expiry) {
					delete(l.entries, k)
				}
			}
			l.mu.Unlock()
		}
	}
}

// subnetKey extracts the /24 subnet from an IP address.
// For IPv4: "1.2.3.4" → "1.2.3.0/24"
// For IPv6 or unparseable: returns the raw string (no bucketing).
func subnetKey(ip string) string {
	// Strip port if present (e.g., "1.2.3.4:12345")
	if host, _, err := net.SplitHostPort(ip); err == nil {
		ip = host
	}
	parsed := net.ParseIP(ip)
	if parsed == nil {
		return ip
	}
	// IPv4 /24 bucketing
	if v4 := parsed.To4(); v4 != nil {
		return net.IPv4(v4[0], v4[1], v4[2], 0).String() + "/24"
	}
	// IPv6: use /48 bucketing (common ISP allocation)
	if len(parsed) == net.IPv6len {
		mask := net.CIDRMask(48, 128)
		return parsed.Mask(mask).String() + "/48"
	}
	return ip
}

// ExtractIP extracts the client IP from an HTTP request.
//
// Trust model (finding S-F2): proxy-supplied client-IP headers (Fly-Client-IP,
// X-Forwarded-For) are only honored when trustProxy is true — i.e. the request
// is known to have arrived through our trusted reverse proxy (the Fly.io edge,
// which sets Fly-Client-IP and appends its own X-Forwarded-For entry). The
// caller decides trust from the deployment context (see the TRUSTED_PROXY /
// FLY_APP_NAME signal in cmd/memba), NOT from anything the client can set.
//
// When trustProxy is false (e.g. the backend is reached directly, off the Fly
// edge), these headers are attacker-controlled and MUST be ignored — otherwise
// a client could spoof Fly-Client-IP or X-Forwarded-For to rotate its per-IP
// rate-limit bucket and evade limits on unauthenticated endpoints. In that case
// the only trustworthy source is the connection's RemoteAddr.
//
// Even when trusted, the FIRST X-Forwarded-For entry is the original client
// value and is never used; behind Fly.io the LAST entry is the proxy-added one.
func ExtractIP(trustProxy bool, remoteAddr, xForwardedFor string, headers ...string) string {
	if trustProxy {
		// 1. Fly-Client-IP — set by the Fly.io proxy, not client-spoofable here.
		for _, h := range headers {
			if h != "" {
				return strings.TrimSpace(h)
			}
		}

		// 2. Last X-Forwarded-For entry — appended by the trusted reverse proxy.
		if xForwardedFor != "" {
			parts := strings.Split(xForwardedFor, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}

	// 3. Direct connection (and the only trusted source when trustProxy=false).
	// Strip the port so the rate-limit key is the host, not host:ephemeral-port.
	remoteAddr = strings.TrimSpace(remoteAddr)
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}
