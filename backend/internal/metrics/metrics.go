// Package metrics holds the process-wide Prometheus metrics for the Memba
// backend. They register on the default registry and are exposed at /metrics
// (wired in cmd/memba). This is the observability keystone (audit P0-2): the
// production-decision signals that gate the auth-enforcement flips.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// AuthLoginTotal counts auth-login attempts by result. result ∈ {signed,
// signed_invalid, signed_invalid_rejected, empty_allowed, empty_rejected,
// address_only, address_only_rejected, chain_mismatch, replay}; an accepted
// login is counted once its challenge nonce is used, a replayed one as replay.
// signed / total is the signed-login ratio — the gate signal to watch before
// flipping MEMBA_ALLOW_UNSIGNED_AUTH / MEMBA_ENFORCE_MULTISIG_SIG_VERIFY to
// enforce. Incremented in internal/auth.logAuthLogin. Sign-In with Ethereum
// adds siwe_eoa (session issued), siwe_rejected, siwe_replay,
// siwe_chain_mismatch and siwe_origin_refused (internal/service.siweLogin).
// The Adena IdP's wallet session exchange adds wallet_session_minted,
// wallet_session_refused, wallet_session_unavailable and
// wallet_session_chain_mismatch (internal/service.walletSessionLogin).
var AuthLoginTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_auth_login_total",
		Help: "Auth-login attempts by result; signed/total is the signed-login-ratio gate signal.",
	},
	[]string{"result"},
)

// MultisigSigVerifyTotal counts live A3 multisig member-signature verifications
// at SignTransaction, by result. result ∈ {ok, mismatch, rejected} — mismatch is
// a failed verification ACCEPTED in log-only mode; rejected only occurs with
// MEMBA_ENFORCE_MULTISIG_SIG_VERIFY=1. ok/(ok+mismatch) is the flip-gate signal:
// enforce only when it reads ~100%. Incremented in internal/service.SignTransaction
// alongside the multisig_sig_verify slog signal.
var MultisigSigVerifyTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_multisig_sig_verify_total",
		Help: "Live A3 multisig signature verifications by result; ok/(ok+mismatch) gates the enforce flip.",
	},
	[]string{"result"},
)

// MultisigSigVerifySweep reports the boot-time retro-verification of EVERY stored
// multisig member signature against sign-bytes reconstructed from the stored tx
// fields (internal/service.SweepMultisigSigVerify). result ∈ {ok, mismatch,
// legacy_shape, error}: legacy_shape rows predate the canonical stored shape and
// can never verify (expected for old rows); mismatch on RECENT rows is the signal
// that blocks the MEMBA_ENFORCE_MULTISIG_SIG_VERIFY flip. Gauges (not counters):
// each boot re-sweeps and SETS the current totals.
var MultisigSigVerifySweep = promauto.NewGaugeVec(
	prometheus.GaugeOpts{
		Name: "memba_multisig_sig_verify_sweep",
		Help: "Boot-time retro-verification of all stored multisig signatures, by result (ok/mismatch/legacy_shape/error).",
	},
	[]string{"result"},
)

// IndexerLastBlock / IndexerChainHead are the frozen-indexer signal: when
// last_block stops advancing while chain_head climbs, that tailer is stalled
// (this class went unnoticed TWICE: ~150k blocks on the NFT tailer, then the
// topaz feed outage — both silent because only the NFT path emitted gauges).
// Labeled by indexer ∈ {nft, feed}: each tailer owns its own cursor and RPC,
// so a shared unlabeled gauge would let the live one mask the stalled one.
// Set in internal/indexer.
var (
	IndexerLastBlock = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_indexer_last_block",
		Help: "Last block height processed, by indexer (nft/feed) — alert if it stops advancing.",
	}, []string{"indexer"})
	IndexerChainHead = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_indexer_chain_head",
		Help: "Latest chain height observed, by indexer (nft/feed); chain_head - last_block is the lag.",
	}, []string{"indexer"})
)

// IndexerCyclePanics counts recovered panics inside indexer cycles
// (nft_tailer / feed_tailer / nft_poller / the startup backfills). The
// indexers run in-process with the RPC server, so before the runRecovered
// guard a single cycle panic took down API serving with it (W1.5 mitigation).
// The cycle is skipped and retried on the next tick — but any increment is a
// bug to investigate, so alert on nonzero.
//
// Labeled `cycle`, NOT `indexer`: the gauges above identify the PIPELINE
// (nft/feed) while this counter identifies the exact recovered CYCLE — a
// finer vocabulary (feed_tailer, feed_blockts_backfill, …). Reusing one label
// name for two value spaces would poison any cross-metric indexer view.
var IndexerCyclePanics = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_indexer_cycle_panics_total",
		Help: "Recovered panics inside indexer cycles, by cycle — any increment is a bug; alert on nonzero.",
	},
	[]string{"cycle"},
)

// QuestRateLimitExceeded counts per-address quest rate-limit rejections by
// endpoint (quest_write / quest_claim). A rising rate is the farming/sybil signal
// to watch before the badge mint carries value (Q-03/Q-16): a single wallet
// repeatedly hitting its quota, or many wallets doing so in lockstep, shows here.
// Incremented in internal/service.rateLimitUser alongside the slog.Warn.
var QuestRateLimitExceeded = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_quest_rate_limit_exceeded_total",
		Help: "Per-address quest rate-limit rejections by endpoint — the farming/sybil signal to watch.",
	},
	[]string{"endpoint"},
)

// NFTEventDropped counts NFT events the indexer skipped as malformed (audit
// F2/F12): e.g. a Sale with an unknown `via` or missing/garbled
// price/fee/royalty. These are otherwise silent — a nonzero rate signals
// on-chain event-schema drift, so alert on any increment. Incremented in
// internal/indexer (the same paths that slog.Warn the drop).
var NFTEventDropped = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_nft_event_dropped_total",
		Help: "NFT events the indexer skipped as malformed, by event type — alert on any (schema drift).",
	},
	[]string{"event"},
)

// IndexerLag is the computed lag in blocks (chain_head - last_block), labeled
// by indexer ∈ {nft, feed} like the gauges above. A direct alertable gauge —
// fire when > 30 for more than 2 minutes. Set in the tailers alongside
// IndexerLastBlock/IndexerChainHead (Wave 1 hardening).
var IndexerLag = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "memba_indexer_lag_blocks",
	Help: "Blocks behind the chain tip, by indexer (nft/feed); alert when > 30.",
}, []string{"indexer"})

// RPCDuration is the server-side handler latency of every Connect RPC, labeled by
// procedure (the full /pkg.Service/Method path — bounded cardinality) and result
// code ("ok", the connect.Code string such as "invalid_argument" /
// "unauthenticated" / "internal", or "panic" for a handler that panicked).
// Observed by UnaryTimingInterceptor, wired via connect.WithInterceptors in
// cmd/memba. Because the handler encloses the DB calls, this also bounds
// server-side DB time end-to-end; DB pool contention is covered separately by the
// RegisterDBStats collectors (W6.5). Buckets extend the default set down to
// sub-millisecond so the fast path (local SQLite reads land well under 5ms) keeps
// real p50/p90 resolution, not just the slow tail.
var RPCDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Name:    "memba_rpc_duration_seconds",
		Help:    "Connect RPC handler latency in seconds, by procedure and result code.",
		Buckets: append([]float64{0.0005, 0.001, 0.0025}, prometheus.DefBuckets...),
	},
	[]string{"procedure", "code"},
)

// RPCInFlight is the number of Connect RPCs currently being handled. A histogram
// only records latency AFTER a call returns, so a handler wedged on the
// single-writer SQLite lock produces no RPCDuration sample while it is stuck — the
// saturation is invisible until requests finally drain. This gauge shows the
// pileup in real time and pairs with memba_db_connections_in_use. Inc/Dec'd in
// UnaryTimingInterceptor (the Dec is deferred, so it also fires on panic).
var RPCInFlight = promauto.NewGauge(prometheus.GaugeOpts{
	Name: "memba_rpc_in_flight",
	Help: "Connect RPCs currently being handled (real-time saturation signal).",
})

// RenderBlocklistSuppressedTotal counts /api/render per-post responses replaced
// by the "post unavailable" body, by reason. reason ∈ {blocked, db_error}:
// `blocked` is a real operator takedown (feed_blocklist); `db_error` is the
// FAIL-CLOSED path — the blocklist could not be read, so the post was
// suppressed rather than served. The two are deliberately indistinguishable on
// the wire, which is exactly why they must be distinguishable here: without
// this, a persistent DB fault silently converts every per-post feed render into
// "hidden or removed" with no alert path. Alert on db_error > 0.
var RenderBlocklistSuppressedTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "memba_render_blocklist_suppressed_total",
		Help: "Per-post /api/render responses suppressed, by reason; db_error>0 means the fail-closed path is firing.",
	},
	[]string{"reason"},
)

// QuestAttestationSignerState is the boot-resolved state of the quest voucher
// signer (O4 chain binding): exactly one state label reads 1, the rest 0. state
// ∈ {off, enabled, disabled_unbound, disabled_no_runtime_chain,
// disabled_chain_mismatch, disabled_invalid_seed}. Any disabled_* = 1 means a
// seed is configured but the signer was refused and GetAttestationVouchers
// answers Unavailable. Set once at boot in cmd/memba.
var QuestAttestationSignerState = promauto.NewGaugeVec(prometheus.GaugeOpts{
	Name: "memba_quest_attestation_signer_state",
	Help: "Quest voucher signer state resolved at boot (1 = current); disabled_* means a seed is set but refused (chain binding).",
}, []string{"state"})

// Launchpad solvency watcher (internal/launchpadwatch), labelled by realm path.
// The watcher pages on its own webhook; memba_launchpad_alert is what an
// Alertmanager rule would page on once one is wired.
var (
	LaunchpadBalance = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_balance_ugnot",
		Help: "The realm's ugnot bank balance at its last stable reading.",
	}, []string{"realm"})
	LaunchpadOwed = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_owed_ugnot",
		Help: "What the realm owes in ugnot at its last stable reading, by liability.",
	}, []string{"realm", "liability"})
	LaunchpadSurplus = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_surplus_ugnot",
		Help: "Balance minus owed at the last stable reading; it only ever rises.",
	}, []string{"realm"})
	LaunchpadReadingStable = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_reading_stable",
		Help: "1 when the realm's last reading attempt was stable, 0 when its books were unreadable or the node served another chain.",
	}, []string{"realm"})
	LaunchpadLastStableReading = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_last_stable_reading_timestamp_seconds",
		Help: "Unix time of the realm's last stable reading; set to the watcher's start until the first one.",
	}, []string{"realm"})
	// LaunchpadWatcherEnabled is set to 1 at boot when LAUNCHPAD_WATCH_ENABLED=1, whether
	// or not the watcher accepted its configuration; a running watcher also exports a
	// reading series per realm, so the rules can tell "on but not running" apart.
	LaunchpadWatcherEnabled = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "memba_launchpad_watcher_enabled",
		Help: "1 when LAUNCHPAD_WATCH_ENABLED=1 at boot; with no memba_launchpad_last_stable_reading_timestamp_seconds series it means the watcher refused its configuration.",
	})
	LaunchpadAlert = promauto.NewGaugeVec(prometheus.GaugeOpts{
		Name: "memba_launchpad_alert",
		Help: "1 while a paging rule holds for the realm (rule = view, deficit or surplus_fell; surplus_fell holds from the fall until its page is delivered).",
	}, []string{"realm", "rule"})
)
