package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"connectrpc.com/connect"
	connectcors "connectrpc.com/cors"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/rs/cors"
	membav1connect "github.com/samouraiworld/memba/backend/gen/memba/v1/membav1connect"
	"github.com/samouraiworld/memba/backend/internal/activitywatch"
	"github.com/samouraiworld/memba/backend/internal/arcade"
	"github.com/samouraiworld/memba/backend/internal/attestation"
	"github.com/samouraiworld/memba/backend/internal/auth"
	"github.com/samouraiworld/memba/backend/internal/db"
	"github.com/samouraiworld/memba/backend/internal/deployenv"
	"github.com/samouraiworld/memba/backend/internal/idp"
	"github.com/samouraiworld/memba/backend/internal/indexer"
	"github.com/samouraiworld/memba/backend/internal/launchpadwatch"
	"github.com/samouraiworld/memba/backend/internal/metrics"
	"github.com/samouraiworld/memba/backend/internal/ratelimit"
	"github.com/samouraiworld/memba/backend/internal/rpcnodes"
	"github.com/samouraiworld/memba/backend/internal/service"
	_ "modernc.org/sqlite"
)

// appVersion is set at build time via: go build -ldflags "-X main.appVersion=v2.0.0"
var appVersion = "dev"

var startTime = time.Now()

// productionConfigErrors returns the production configuration problems that stop
// startup: a missing ED25519_SEED (every restart would end every session, and an
// ephemeral key is not what the operator meant to run), unsigned logins allowed
// (AllowUnsignedAuthEnv: anyone could obtain a session for any address) and a
// local login domain in LoginDomainsEnv. No-op outside production (neither
// FLY_APP_NAME set nor MEMBA_ENV=production, see deployenv.Production) so local
// dev may still use all three.
// getenv is injected for testability.
func productionConfigErrors(getenv func(string) string) []string {
	// A typo such as MEMBA_ENV=prod (or a quoted "production") would leave
	// every check below off: refused in any mode.
	if deployenv.UnknownEnv(getenv) {
		return []string{deployenv.EnvVar + " is set to an unknown value — use production, development, or leave it unset"}
	}
	if !deployenv.Production(getenv) {
		return nil
	}
	var errs []string
	if getenv("ED25519_SEED") == "" {
		errs = append(errs, "ED25519_SEED is required in production — set it to a persistent 64-hex-character seed")
	}
	if auth.UnsignedAuthAllowedIn(getenv) {
		errs = append(errs, auth.AllowUnsignedAuthEnv+" is enabled — logins without a valid signature would be accepted; unset it")
	}
	for _, err := range idp.ProductionConfigErrors(getenv) {
		errs = append(errs, "IdP: "+err)
	}
	// A local dev domain in production would accept a login signed for any
	// page served on the user's own machine. A malformed list is reported by
	// NewMultisigService; only loopback entries are checked here.
	if domains, err := auth.ParseLoginDomains(getenv(auth.LoginDomainsEnv)); err == nil {
		for _, d := range domains {
			host, _, _ := strings.Cut(d, ":")
			if ip := net.ParseIP(host); host == "localhost" || strings.HasSuffix(host, ".localhost") || (ip != nil && ip.IsLoopback()) {
				errs = append(errs, auth.LoginDomainsEnv+" lists the local domain "+d+" — remove it in production")
			}
		}
	}
	return errs
}

// productionConfigWarnings returns non-fatal production hygiene warnings, logged loudly
// at startup but never boot-blocking: bricking prod over these values would be worse
// than the values themselves. No-op outside production (deployenv.Production) so
// local dev keeps permissive defaults (an unknown MEMBA_ENV value is refused by
// productionConfigErrors). getenv is injected for testability.
func productionConfigWarnings(getenv func(string) string) []string {
	if !deployenv.Production(getenv) {
		return nil
	}
	var warns []string
	if deployenv.OnFly(getenv) && strings.EqualFold(strings.TrimSpace(getenv(deployenv.EnvVar)), "development") {
		warns = append(warns, deployenv.EnvVar+"=development is ignored: FLY_APP_NAME is set, so the server runs in production mode.")
	}
	// Follows trustProxyFrom, so TRUSTED_PROXY=0 or a typo is warned about too.
	if !deployenv.OnFly(getenv) && !trustProxyFrom(getenv) {
		warns = append(warns, "TRUSTED_PROXY is not enabled off Fly — rate limits key on the connection address; behind a reverse proxy every client then shares the proxy's limits. Set TRUSTED_PROXY=1 once the proxy overwrites X-Forwarded-For and clears Fly-Client-IP.")
	}
	// Same emptiness rule as service.questAdminAddresses: blanks and stray commas
	// resolve to no admins.
	if strings.Trim(getenv("QUEST_ADMIN_ADDRESSES"), ", \t\r\n") == "" {
		warns = append(warns, "QUEST_ADMIN_ADDRESSES is unset — quest claim review is disabled (no admin can list or review claims) until it is set to the reviewer wallet address(es).")
	}
	if strings.TrimSpace(getenv("METRICS_BEARER")) == "" {
		warns = append(warns, "METRICS_BEARER is unset — /metrics is disabled (fail-closed in prod); set it to enable authenticated Prometheus scrapes.")
	}
	if cfg, _ := service.SafeTxProxyConfigFromEnv(getenv); cfg.Enabled() && !cfg.HasAPIKey() {
		warns = append(warns, service.SafeTxChainsEnv+" is set but "+service.SafeTxAPIKeyEnv+" is empty — the Safe Transaction Service proxy runs keyless (2 requests/s, 5,000 requests per 30 days per IP, shared by every user).")
	}
	return warns
}

// safeTxConfig reads the Safe Transaction Service proxy settings and logs what
// it serves: the chain ids and whether a key is set, never the key.
func safeTxConfig(getenv func(string) string) service.SafeTxProxyConfig {
	cfg, skipped := service.SafeTxProxyConfigFromEnv(getenv)
	if len(skipped) > 0 {
		slog.Warn(service.SafeTxChainsEnv+" lists chains the Safe proxy does not support; they are ignored", "skipped", skipped)
	}
	if cfg.Enabled() {
		slog.Info("Safe Transaction Service proxy ON", "chains", cfg.ChainIDs(), "apiKeySet", cfg.HasAPIKey())
	} else {
		slog.Info("Safe Transaction Service proxy OFF (" + service.SafeTxChainsEnv + " unset)")
	}
	return cfg
}

// attestationSigner is the slice of the service configureAttestation drives
// (an interface so the boot wiring is testable without a database).
type attestationSigner interface {
	SetAttestationSigner(*attestation.Signer)
	DisableAttestation(attestation.State)
}

// configureAttestation resolves the quest voucher signer from
// MEMBA_ATTESTATION_SEED + QUEST_SIGNER_CHAIN_ID + GNO_CHAIN_ID (O4), installs
// or disables it on svc, publishes memba_quest_attestation_signer_state, and
// returns the state for /health. A seed that is set but refused is logged at
// ERROR (never the seed itself) and disables vouchers; it never blocks boot.
func configureAttestation(svc attestationSigner, getenv func(string) string) attestation.State {
	signer, state, err := attestation.NewBoundSigner(
		getenv("MEMBA_ATTESTATION_SEED"), getenv("QUEST_SIGNER_CHAIN_ID"), getenv("GNO_CHAIN_ID"))
	for _, st := range attestation.AllStates {
		metrics.QuestAttestationSignerState.WithLabelValues(string(st)).Set(0)
	}
	metrics.QuestAttestationSignerState.WithLabelValues(string(state)).Set(1)

	switch {
	case signer != nil:
		svc.SetAttestationSigner(signer)
		slog.Info("attestation signer configured", "pubkey", signer.PublicKeyHex(), "chainID", signer.ChainID())
	case state.Misconfigured():
		svc.DisableAttestation(state)
		slog.Error("QUEST ATTESTATION SIGNER DISABLED — MEMBA_ATTESTATION_SEED is set but refused; no vouchers will be issued (see docs/QUEST_ATTESTATION_RUNBOOK.md)",
			"state", string(state), "reason", err,
			"questSignerChainID", attestation.LoggableChainID(getenv("QUEST_SIGNER_CHAIN_ID")), "gnoChainID", attestation.LoggableChainID(getenv("GNO_CHAIN_ID")))
	default:
		svc.SetAttestationSigner(nil)
		if strings.TrimSpace(getenv("QUEST_SIGNER_CHAIN_ID")) != "" {
			slog.Warn("QUEST_SIGNER_CHAIN_ID is set but MEMBA_ATTESTATION_SEED is empty — attestation stays off")
		}
	}
	return state
}

// litestreamManaged reports whether Litestream owns WAL checkpointing for this
// process (start.sh exports LITESTREAM_MANAGED=1 before `litestream replicate
// -exec`). When true the app must never checkpoint. Only the exact value "1"
// counts — fail toward self-checkpointing, which is the safe standalone default.
func litestreamManaged(getenv func(string) string) bool {
	return getenv("LITESTREAM_MANAGED") == "1"
}

// startLaunchpadWatcher starts the Launchpad solvency watcher (OPS-1), off unless
// LAUNCHPAD_WATCH_ENABLED=1. It reads one node (ours by default, never a pool) and
// pages the webhook in LAUNCHPAD_WATCH_WEBHOOK_URL (a secret). A configuration it
// refuses does not stop the backend: memba_launchpad_watcher_enabled reads 1 with
// no reading series, and MembaLaunchpadWatcherDown pages on that.
func startLaunchpadWatcher(ctx context.Context, database *sql.DB, getenv func(string) string) bool {
	if getenv("LAUNCHPAD_WATCH_ENABLED") != "1" {
		return false
	}
	metrics.LaunchpadWatcherEnabled.Set(1)
	or := func(key, fallback string) string {
		if v := getenv(key); v != "" {
			return v
		}
		return fallback
	}
	offset, err := strconv.ParseInt(or("LAUNCHPAD_WATCH_INJECT_BALANCE_OFFSET", "0"), 10, 64)
	if err != nil {
		slog.Error("launchpad watcher not started: LAUNCHPAD_WATCH_INJECT_BALANCE_OFFSET is not an integer", "error", err)
		return false
	}
	w, err := launchpadwatch.New(database, launchpadwatch.Config{
		RPCURL:              or("LAUNCHPAD_WATCH_RPC_URL", defaultNFTRPCURL),
		ChainID:             getenv("GNO_CHAIN_ID"),
		WebhookURL:          getenv("LAUNCHPAD_WATCH_WEBHOOK_URL"),
		InjectBalanceOffset: offset,
	})
	if err != nil {
		slog.Error("launchpad watcher not started", "error", err)
		return false
	}
	go w.Run(ctx)
	return true
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./memba.db"
	}

	// `memba integrity-check` — boot-time gate run by start.sh BEFORE Litestream
	// starts replicating (the runtime image has no sqlite3 CLI; the driver is
	// embedded here). Exit 0 = healthy, non-zero = corrupt/missing, at which
	// point start.sh quarantines the file and restores from the replica.
	if len(os.Args) > 1 && os.Args[1] == "integrity-check" {
		flags := flag.NewFlagSet("integrity-check", flag.ExitOnError)
		requireSchema := flags.Bool("require-schema", false, "require the core Memba tables")
		_ = flags.Parse(os.Args[2:]) // ExitOnError handles invalid flags.
		if flags.NArg() != 0 {
			slog.Error("integrity-check takes no positional arguments")
			os.Exit(2)
		}
		if err := db.IntegrityCheck(dbPath, *requireSchema); err != nil {
			slog.Error("integrity check failed", "path", dbPath, "error", err)
			os.Exit(1)
		}
		slog.Info("integrity check ok", "path", dbPath)
		return
	}

	// `memba db-stats` — read-only coarse data fingerprint: the row count of
	// every table and the feed cursor, as one JSON line on stdout. Compared
	// before and after a restore or a host move to catch a lost or truncated
	// table or a stale feed (the runtime image has no sqlite3 CLI); equal
	// output does not prove every row is identical. Opens the file read-only,
	// prints no row content and no secret, and ends within 60 s so it never
	// holds back the checkpoints of a live database for long.
	if len(os.Args) > 1 && os.Args[1] == "db-stats" {
		flags := flag.NewFlagSet("db-stats", flag.ExitOnError)
		_ = flags.Parse(os.Args[2:]) // ExitOnError handles invalid flags.
		if flags.NArg() != 0 {
			slog.Error("db-stats takes no positional arguments")
			os.Exit(2)
		}
		stats, err := db.Stats(dbPath)
		if err != nil {
			slog.Error("db stats failed", "path", dbPath, "error", err)
			os.Exit(1)
		}
		if err := json.NewEncoder(os.Stdout).Encode(stats); err != nil {
			slog.Error("db stats output failed", "error", err)
			os.Exit(1)
		}
		return
	}

	// `memba feed-reset` — the MANDATORY chain-cutover step (see
	// docs/OPS_RUNBOOK.md): wipes the five feed tables in one transaction so
	// the tailer starts from FEED_START_BLOCK on the new chain instead of a
	// dead-chain cursor, and so realm-scoped post ids cannot collide across
	// chains. Runs via `fly ssh console -C "/app/memba feed-reset"` because the
	// runtime image has no sqlite3 CLI. History is preserved by the Litestream
	// replica (point-in-time restore), not here. Safe to run while the serving
	// process is up: one transaction, and the tailer re-creates its cursor row
	// from the env floor on its next cycle.
	if len(os.Args) > 1 && os.Args[1] == "feed-reset" {
		counts, err := db.ResetFeedState(dbPath)
		if err != nil {
			slog.Error("feed reset failed", "path", dbPath, "error", err)
			os.Exit(1)
		}
		slog.Info("feed reset complete", "path", dbPath, "deleted", counts)
		return
	}

	// `memba nft-reset` — the REQUIRED step before re-enabling the NFT tailer on
	// a new chain (see the NFT_INDEXER_DISABLED block below): loadCursor takes
	// the MIN last_processed_block across watched realms and the DB row always
	// beats the NFT_START_BLOCK env floor, so dead-chain rows pin the tailer
	// above a young chain's head ("silently indexes nothing") and SeedRealmCursor
	// (INSERT OR IGNORE) can never rewind them. Wipes the nine NFT tables in one
	// transaction — event-keyed rows and their projections collide across chains
	// exactly like the feed's. Runs via `fly ssh console -C "/app/memba
	// nft-reset"` because the runtime image has no sqlite3 CLI. History is
	// preserved by the Litestream replica, not here. Run it BEFORE unsetting
	// NFT_INDEXER_DISABLED; while the tailer is disabled nothing rewrites these
	// tables, and the home snapshot degrades cleanly to StaleSources until the
	// new chain catches up.
	if len(os.Args) > 1 && os.Args[1] == "nft-reset" {
		counts, err := db.ResetNFTState(dbPath)
		if err != nil {
			slog.Error("nft reset failed", "path", dbPath, "error", err)
			os.Exit(1)
		}
		slog.Info("nft reset complete", "path", dbPath, "deleted", counts)
		return
	}

	corsOrigins := os.Getenv("CORS_ORIGINS")
	if corsOrigins == "" {
		corsOrigins = "http://localhost:5173"
	}

	// Production refuses to start with an unsafe login configuration (a
	// missing ED25519_SEED, unsigned logins allowed) and with an unknown
	// MEMBA_ENV value. Otherwise a no-op outside production. Checked before
	// the database is opened or migrated, so a startup refused here leaves it
	// untouched. The operator subcommands above (integrity-check, db-stats,
	// feed-reset, nft-reset) serve no request, so they stay outside the check.
	if errs := productionConfigErrors(os.Getenv); len(errs) > 0 {
		for _, e := range errs {
			slog.Error("production config error", "detail", e)
		}
		os.Exit(1)
	}

	// W0.6: surface production hygiene config (quest claim review disabled,
	// /metrics disabled) as loud startup warnings — never boot-blocking. No-op
	// outside production.
	for _, w := range productionConfigWarnings(os.Getenv) {
		slog.Warn("production config warning", "detail", w)
	}

	// Initialize database
	database, err := db.Open(dbPath)
	if err != nil {
		slog.Error("failed to open database", "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := database.Close(); err != nil {
			slog.Error("failed to close database", "error", err)
		}
	}()

	// Expose the connection-pool stats on /metrics (read-only; W6.5). On SQLite
	// with one writer, wait_count/wait_duration are the DB-contention signal.
	metrics.RegisterDBStats(prometheus.DefaultRegisterer, database)
	// Feed abuse-signal gauges (flags/hour, unique flaggers/day, auto-hides/day,
	// posting authors/hour) on the same METRICS_BEARER-gated /metrics (C.7).
	// GaugeFunc closures read on scrape, so registering before Migrate is safe.
	metrics.RegisterFeedAbuseStats(prometheus.DefaultRegisterer, database)

	if err := db.Migrate(database); err != nil {
		slog.Error("failed to run migrations", "error", err)
		os.Exit(1)
	}

	slog.Info("database initialized", "path", dbPath)

	// Create service
	svc, err := service.NewMultisigService(database)
	if err != nil {
		slog.Error("failed to create multisig service", "error", err)
		os.Exit(1)
	}

	// Create ConnectRPC handler
	mux := http.NewServeMux()

	// Graceful shutdown context — created early so the rate limiter GC can use it.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// A3 flip-gate readout: retro-verify every stored multisig signature against
	// the reconstructed canonical sign-bytes and publish the totals on
	// memba_multisig_sig_verify_sweep. Read-only + log-only, async so a large
	// table can never delay boot. See OPS_RUNBOOK "Flipping
	// MEMBA_ENFORCE_MULTISIG_SIG_VERIFY".
	go service.SweepMultisigSigVerify(ctx, database)

	// Initialize per-endpoint rate limiter with app context for clean shutdown.
	limiter = ratelimit.New(ctx, ratelimit.DefaultConfigs())

	// Per-address quest rate limiter (Q-03) — layered on the per-IP limiter above.
	// Stops a sybil farm rotating IPs from grinding XP on one wallet and throttles
	// the expensive on-chain verification fan-out. Configurable via MEMBA_QUEST_*_RPM.
	envInt := func(name string, def int) int {
		if v := os.Getenv(name); v != "" {
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				return n
			}
		}
		return def
	}
	svc.SetUserLimiter(ratelimit.New(ctx, ratelimit.PerUserQuestConfigs(envInt)))

	// Attestation signer (Q-05) — offline ed25519 key that signs quest vouchers
	// the user broadcasts to memba_quest_attestation_v1. Unset = attestation off.
	// O4: the seed only signs when QUEST_SIGNER_CHAIN_ID equals GNO_CHAIN_ID;
	// any other combination disables it (never boot-blocking).
	attState := configureAttestation(svc, os.Getenv)

	// Block Party feature flag + seed source (B6). Disabled unless
	// BLOCKPARTY_ENABLED is "1"/"true" (disabled = the entire BP surface
	// answers Unimplemented, reads included). BLOCKPARTY_SEED_RPC_URL
	// overrides the built-in default (the gnoland-1 sentry) and
	// BLOCKPARTY_SEED_CHAIN_ID the identity that node must prove (default
	// gnoland-1) — override them TOGETHER; seeding is single-node, no failover,
	// and hard-fails on a chain-id mismatch.
	bpEnabled := os.Getenv("BLOCKPARTY_ENABLED") == "1" || os.Getenv("BLOCKPARTY_ENABLED") == "true"
	svc.SetBlockParty(bpEnabled, os.Getenv("BLOCKPARTY_SEED_RPC_URL"), os.Getenv("BLOCKPARTY_SEED_CHAIN_ID"))

	// Gno login challenges are single-use through adena_used_nonces; expired
	// rows are pruned hourly.
	go pruneLoginNonces(ctx, svc)

	// Adena OIDC micro-IdP: off unless MEMBA_IDP_ISSUER is set. Once set, any
	// incomplete or invalid configuration stops startup (here and in
	// productionConfigErrors): a partial IdP never serves pages. It shares the
	// direct login's chain policy and used-nonce store; its rows are pruned
	// hourly.
	idpConfig, err := idp.ConfigFromEnv(os.Getenv)
	if err != nil {
		slog.Error("IdP configuration error", "error", err)
		os.Exit(1)
	}
	var idpServer *idp.Server
	if idpConfig.Enabled() {
		idpServer, err = idp.New(idpConfig, idp.Deps{
			DB:             database,
			WalletPolicy:   svc.WalletLoginPolicy,
			ConsumeNonceTx: service.ConsumeLoginNonceTx,
			Limiter:        limiter,
			TrustProxy:     trustProxy,
		})
		if err != nil {
			slog.Error("IdP configuration error", "error", err)
			os.Exit(1)
		}
		go pruneIDP(ctx, idpServer)
		slog.Info("Adena OIDC IdP enabled", "issuer", idpConfig.Issuer)
		// Same address as the http.Server below.
		if warning := idp.LoopbackIssuerListenWarning(idpConfig, ":"+port); warning != "" {
			slog.Warn("IdP: " + warning)
		}
		// One signature, two sessions (ADR-003): GetWalletSessionToken opens
		// the memba session a signature asked for, once the Keycloak realm's
		// ID token for that login comes back. The realm is discovered on the
		// first exchange, not here: a realm that is down never stops startup
		// (the exchange answers Unavailable until it is back).
		if idpConfig.KeycloakIssuer != "" {
			walletSessions, err := idp.NewWalletSessions(idpConfig, idp.WalletSessionDeps{DB: database})
			if err != nil {
				slog.Error("IdP configuration error", "error", err)
				os.Exit(1)
			}
			svc.SetWalletSessions(walletSessions)
			slog.Info("wallet sessions from Keycloak ID tokens enabled", "keycloak_issuer", idpConfig.KeycloakIssuer, "client_id", idpConfig.KeycloakClientID)
		} else {
			slog.Warn("Adena OIDC IdP without " + idp.KeycloakIssuerEnv + ": GetWalletSessionToken answers Unimplemented, no memba session is opened from an IdP login")
		}
	}

	// Sign-In with Ethereum (EVM accounts). Off unless MEMBA_ENABLE_SIWE with
	// MEMBA_SIWE_CHAIN_IDS and MEMBA_SIWE_DOMAINS; a partial or invalid
	// configuration stays off and is logged. Used nonces are pruned hourly
	// while it is on.
	svc.ConfigureSiwe(os.Getenv)
	if svc.SiweEnabled() {
		go pruneSiweNonces(ctx, svc)
		go svc.CheckSiweRPCs(ctx)
	}

	// Safes (EVM multisig): each account's list and names, checked on chain at
	// registration. Off unless MEMBA_EVM_SAFE_CHAINS names a chain; callers
	// sign in with Ethereum, so nothing is served while SIWE is off.
	if chains, problems := svc.ConfigureSafeRegistry(os.Getenv); len(chains) > 0 || len(problems) > 0 {
		slog.Info("Safe registry", "chains", chains, "problems", problems)
	}

	// W2.3 (NEW-INF-2): the same-volume `VACUUM INTO` backup scheduler is
	// RETIRED. It could not survive the one failure mode that actually
	// happened (volume loss — see OPS_RUNBOOK §4) and raced Litestream for
	// I/O. Litestream's off-volume S3 replica (WAL streaming + 24h snapshots,
	// 168h retention) is the single backup mechanism; boot-time
	// integrity-check + quarantine/restore (#719) covers corruption.
	// Restore procedure + RPO/RTO: docs/OPS_RUNBOOK.md §4.7.

	// Start the NFT marketplace state-polling indexer. NOTE: the NFT realms use
	// their OWN rpc env (NFT_RPC_URL) — NOT GNO_RPC_URL.
	//
	// NFT_INDEXER_DISABLED=1 skips the poller AND the event tailer entirely.
	// No NFT market is deployed on gno.land mainnet (gnoland-1, the chain
	// served since the 2026-09-23 cutover); the indexer stays disabled until
	// one ships AND pending observability wiring (memba_indexer_lag_blocks is pinned at 0 while it's
	// off, so a re-enable without scrape + alerting would fail silently).
	// Re-enabling REQUIRES clearing nft_indexer_state (and the nft
	// projections) first: NFT_SEED_REALM_CURSOR is INSERT OR IGNORE and will
	// NOT rewind the retained test13/topaz-era rows, and the projections' keys
	// collide across chains exactly like the feed's did. The NFT_START_BLOCK
	// default below is the first samcrew mainnet deploy height (a placeholder
	// floor — set NFT_START_BLOCK to the market's deploy height when one
	// ships); a floor ABOVE the chain head silently indexes nothing, so
	// re-check it against realm-versions.json on any chain switch.
	nftDisabled := os.Getenv("NFT_INDEXER_DISABLED") == "1"
	if nftDisabled {
		slog.Info("NFT indexer disabled (NFT_INDEXER_DISABLED=1)")
	}
	// Default is the Samourai-operated mainnet node, not the public canonical: the poller is a
	// sustained-polling client, and the public node rate-limits the Fly egress
	// IP under exactly that load (#466, presenting as 403). Same dedicated-node
	// rule as home_rpc.go; mirrors the fly.toml [env] value.
	nftRPCURL := envOr("NFT_RPC_URL", defaultNFTRPCURL)
	collectionRealm := envOr("NFT_COLLECTION_REALM", "gno.land/r/samcrew/memba_nft_v2")
	marketRealm := envOr("NFT_MARKET_REALM", "gno.land/r/samcrew/memba_nft_market_v2")
	if !nftDisabled {
		indexer.StartNFTPoller(ctx, database, indexer.Config{
			RPCURL:          nftRPCURL,
			CollectionRealm: collectionRealm,
			MarketRealm:     marketRealm,
			CollectionID:    envOr("NFT_COLLECTION_ID", "genesis"),
			Interval:        durationOr("NFT_POLL_INTERVAL", 60*time.Second),
			Logger:          logger,
		})
	}

	// Seed realm cursors from NFT_SEED_REALM_CURSOR (one-time operator backfill
	// lever). Format: comma-separated "realm@deployHeight" pairs. Each call is
	// INSERT OR IGNORE — will NOT rewind a realm whose cursor already exists.
	// Leave empty (the default) for normal operation.
	if seedSpec := os.Getenv("NFT_SEED_REALM_CURSOR"); seedSpec != "" {
		specs, parseErrs := parseSeedCursorSpec(seedSpec)
		for _, pe := range parseErrs {
			slog.Warn("NFT_SEED_REALM_CURSOR: skipping malformed entry", "error", pe)
		}
		for _, spec := range specs {
			if err := indexer.SeedRealmCursor(ctx, database, spec.Realm, spec.Height); err != nil {
				slog.Error("NFT_SEED_REALM_CURSOR: failed to seed realm cursor",
					"realm", spec.Realm, "deployHeight", spec.Height, "error", err)
			} else {
				slog.Info("NFT_SEED_REALM_CURSOR: seeded realm cursor (INSERT OR IGNORE)",
					"realm", spec.Realm, "deployHeight", spec.Height)
			}
		}
	}

	// Start the event-tailing indexer: polls /block_results, parses chain.Emit
	// GnoEvents from the NFT realms, and writes normalized listings/sales/offers/
	// ownership. This is the source of truth for floor, activity and portfolio.
	if !nftDisabled {
		nftWatchedRealms := splitOrigins(envOr("NFT_WATCHED_REALMS", defaultNFTWatchedRealms(marketRealm, collectionRealm)))
		// The home snapshot reports indexer progress for these realms only;
		// with the tailer off it reports none (leftover cursor rows are not
		// this chain's progress).
		svc.SetNFTIndexedRealms(nftWatchedRealms)
		indexer.StartNFTTailer(ctx, database, indexer.TailerConfig{
			RPCURL:           nftRPCURL,
			WatchedRealms:    nftWatchedRealms,
			SaleVolumeRealms: splitOrigins(envOr("NFT_SALE_VOLUME_REALMS", defaultNFTSaleVolumeRealms())),
			StartBlock:       int64Or("NFT_START_BLOCK", defaultNFTStartBlock),
			Confirmations:    int64Or("NFT_CONFIRMATIONS", 5),
			Interval:         durationOr("NFT_TAILER_INTERVAL", 3*time.Second),
			Logger:           logger,
		})
	}

	// Start the social-feed indexer (W7.2): a separate goroutine + cursor +
	// raw ledger, decoupled from the NFT money-path tailer. Projects
	// memba_feed_v1 events into feed_posts for low-latency timeline reads.
	// Falls back to the NFT RPC URL when FEED_RPC_URL is unset (same chain).
	if feedRealms := envOr("FEED_WATCHED_REALMS", ""); feedRealms != "" {
		indexer.StartFeedTailer(ctx, database, indexer.FeedTailerConfig{
			RPCURL:        envOr("FEED_RPC_URL", nftRPCURL),
			WatchedRealms: splitOrigins(feedRealms),
			// Default = the MAINNET memba_feed_v1 deploy block (add_package tx
			// at height 265728, gnoland-1, 2026-09-23 — recorded in
			// realm-versions.json `mainnet`; prod pins FEED_START_BLOCK to the
			// same value as a secret). A start block ABOVE the chain head
			// silently indexes nothing — set FEED_START_BLOCK explicitly on any
			// chain switch (the old test13-era default 260000 did exactly that
			// hazard on topaz; the sapphire-era 187503 would have done it again
			// on pearl).
			// NOTE: the env/default is only a FIRST-RUN floor — the DB cursor
			// wins, which is why a chain switch also requires the feed-state
			// reset (see OPS_RUNBOOK).
			StartBlock:    int64Or("FEED_START_BLOCK", defaultFeedStartBlock),
			Confirmations: int64Or("FEED_CONFIRMATIONS", 5),
			Interval:      durationOr("FEED_TAILER_INTERVAL", 3*time.Second),
			Logger:        logger,
		})
		// The same var gates the /api/render per-post blocklist check
		// (service.isWatchedFeedRealm). Log it: unset or typo'd, that
		// moderation control silently disappears, and a takedown lever that
		// fails open without a signal is worse than one that is absent.
		slog.Info("feed realms watched (indexer + render blocklist gate)", "realms", feedRealms)
	} else {
		slog.Warn("FEED_WATCHED_REALMS unset: feed indexer OFF and the /api/render per-post blocklist check is INACTIVE")
	}

	// Initialize OAuth state store with app context for clean shutdown.
	oauthStore := service.NewOAuthStateStore(ctx)

	path, handler := membav1connect.NewMultisigServiceHandler(svc, connect.WithInterceptors(metrics.UnaryTimingInterceptor()))
	mux.Handle(path, rateLimitMiddleware("rpc", maxBodySize(1<<20, handler))) // 1MB max body

	// Health check — enhanced with DB, uptime, memory diagnostics
	mux.HandleFunc("/health", healthHandler(database, dbPath, attState))

	// Prometheus metrics (observability keystone, P0-2) — exposes the signed-login
	// ratio (memba_auth_login_total) + Go runtime metrics for an external drain.
	// SEC-2: gated behind METRICS_BEARER when set; when unset it stays open off-Fly
	// (dev convenience) but fails closed in prod (503) — the login-result ratio,
	// per-method latency + DB internals shouldn't be served unauthenticated to the
	// open internet.
	mux.Handle("/metrics", metricsAuthMiddleware(promhttp.Handler()))

	// Render proxy — REST endpoints for ABCI queries (no auth, per-endpoint rate-limited)
	// NOTE: /api/eval was removed in v6 (SEC-01) — it allowed arbitrary qeval on any realm.
	// Use /api/render for legitimate read-only queries.
	mux.Handle("/api/render", rateLimitMiddleware("render", service.HandleRenderProxy(database)))
	// Recent-activity feed: forwards GraphQL to the FIXED gno tx-indexer server-side
	// (the browser can't reach it — no CORS). Target is not client-controlled.
	mux.Handle("/api/indexer", rateLimitMiddleware("indexer", service.HandleIndexerProxy()))
	// Safe Transaction Service for the EVM Multisig app: the API key stays here.
	// Inert (every request 404) unless MEMBA_EVM_SAFE_CHAINS names a chain.
	mux.Handle("/api/safe-tx/", rateLimitMiddleware("safe_tx", service.HandleSafeTxProxy(safeTxConfig(os.Getenv))))
	// Fixed, bounded gnoland-1 package-submission read for the Directory.
	mux.Handle("/api/directory/recent-submissions", rateLimitMiddleware("recent_submissions", service.HandleRecentSubmissions()))
	// Token launch dates: server-side cached {symbol: launchedAtISO} map. The
	// creation-time scan is too slow for the browser (exceeds the 10s indexer
	// proxy timeout), so it's computed + cached here and refreshed in background.
	mux.Handle("/api/token-launches", rateLimitMiddleware("token_launches", service.HandleTokenLaunches()))

	// Marketplace — cached realm proxies (60s server-side TTL)
	// Single source of truth shared with the analyst credit check and the home
	// snapshot's agent count (AGENT_REGISTRY_REALM_PATH canonical, v2 default;
	// the legacy AGENT_REGISTRY_REALM alias is retired since one release after
	// v7.4.0 and is ignored — logged once here if still set).
	service.WarnIgnoredAgentRegistryAlias()
	agentRegistryPath := service.AgentRegistryRealmPath()
	mux.Handle("/api/marketplace/agents", rateLimitMiddleware("marketplace", service.HandleMarketplaceAgentsProxy(agentRegistryPath)))

	// DAO Analyst consensus (multi-model LLM report). Off unless ANALYST_ENABLED
	// is set; see analystConsensusHandler.
	mux.Handle("/api/analyst/consensus", rateLimitMiddleware("analyst", analystConsensusHandler(svc, service.HandleAnalystConsensus(database))))
	service.StartAnalystPurge(ctx, database, time.Minute, time.Hour)

	// IPFS upload proxy — keeps Lighthouse API key server-side
	// v6 SEC-02: auth required to prevent API key abuse
	mux.Handle("/api/upload/avatar", rateLimitMiddleware("upload", requireAuthMiddleware(svc, service.HandleIPFSUpload())))
	// App Store media (2b): icons + screenshots, 5MB. Its own per-IP bucket (>7, since
	// one listing is up to 7 files) AND a per-authenticated-wallet cap layered inside
	// the auth middleware — a sybil rotating IPs still shares one bucket per address.
	mux.Handle("/api/upload/image", rateLimitMiddleware("upload_image", requireAuthUploadMiddleware(svc, service.HandleIPFSUploadImage())))
	// Curation evidence: a statement or reason of at most 16 KB, pinned as text; the
	// answer is the (CID, SHA-256) pair a curation call commits. Same per-wallet cap
	// as the other media, since it spends the same Lighthouse quota.
	mux.Handle("/api/upload/curation-evidence", rateLimitMiddleware("upload_evidence", requireAuthUploadMiddleware(svc, service.HandleCurationEvidenceUpload())))

	// NFT media proxy — fetches from Lighthouse/IPFS gateways, caches server-side.
	// Public read endpoints (no auth); rate-limited.
	// SSRF-hardened: only ipfs:// and https:// public hosts are permitted.
	mux.Handle("/api/nft/image", rateLimitMiddleware("nft", service.HandleNFTImage()))
	mux.Handle("/api/nft/metadata", rateLimitMiddleware("nft", service.HandleNFTMetadata()))
	// Membas Genesis mint plumbing — both endpoints are OFF (404) until their
	// envs are set at ceremony time (brief §8): the allowlist proofs file and
	// the mint-ticket collection config.
	allowlistPath := os.Getenv("MEMBA_ALLOWLIST_PROOFS_PATH")
	if allowlistPath != "" {
		if _, err := os.Stat(allowlistPath); err != nil { // #nosec G703 -- operator-set deployment env (same trust as DB_PATH), never request input
			slog.Warn("MEMBA_ALLOWLIST_PROOFS_PATH is set but unreadable — allowlist-proof endpoint stays disabled", "path", allowlistPath, "error", err)
		}
	}
	mux.Handle("/api/nft/allowlist-proof", rateLimitMiddleware("nft", service.HandleAllowlistProof(allowlistPath)))
	mux.Handle("/api/nft/mint-ticket", rateLimitMiddleware("nft", service.HandleMintTicket(database, service.TicketConfig{
		CollectionID: os.Getenv("MEMBA_TICKET_COLLECTION_ID"),
		URIBase:      os.Getenv("MEMBA_TICKET_URI_BASE"),
		Prefix:       envOr("MEMBA_TICKET_PREFIX", "Memba"),
	})))

	// Private curation inbox (a collection's founder and the curation managers).
	// OFF (503) until MEMBA_CURATION_INBOX_KEY is set; its 12-month retention
	// sweep runs either way.
	mux.Handle("/api/curation/inbox", curationInboxRoute(ctx, svc, database, os.Getenv("GNO_CHAIN_ID"), os.Getenv("MEMBA_CURATION_INBOX_KEY")))

	// Arcade on-chain certify — the run-submit endpoint (BARRICADE, Space
	// Invaders). OFF (404) until the operator sets MEMBA_ARCADE_SUBMIT_ENABLED,
	// and each game is additionally gated by MEMBA_ARCADE_GAMES (comma list;
	// unset = "barricade" only, so a new game ships dark until named there).
	// Each submission is re-simulated in a node subprocess (internal/arcade), so
	// it also needs `node` on PATH; if it's missing (or the worker can't init)
	// the endpoint stays disabled with a warning rather than 500ing at request
	// time.
	arcadeEnabled := os.Getenv("MEMBA_ARCADE_SUBMIT_ENABLED") == "1" || os.Getenv("MEMBA_ARCADE_SUBMIT_ENABLED") == "true"
	arcadeGames := arcade.ParseEnabledGames(os.Getenv("MEMBA_ARCADE_GAMES"))
	// An absent operator path preserves the dormant nil configuration without I/O.
	freePlayConfiguration, freePlayBroadcast, freePlayConfigErr := loadArcadeFreePlayConfig(os.Getenv(arcadeFreePlayConfigPathEnv), os.Getenv("GNO_CHAIN_ID"), arcadeFreePlayConfigIO{})
	if freePlayConfigErr != nil {
		slog.Error("free play configuration refused; remains dormant")
	}
	var arcadeParent *arcade.Runner
	var arcadeVerifier arcade.Verifier
	nodeConfig := arcade.Config{NodeBin: envOr("MEMBA_ARCADE_NODE_BIN", "node")}
	if freePlayConfiguration != nil {
		if !validArcadeFreePlayNode(freePlayConfiguration.Node) {
			slog.Error("free play requires explicit worker limits; remains dormant")
			freePlayConfiguration = nil
		} else {
			nodeConfig = freePlayConfiguration.Node
		}
	}
	if arcadeEnabled || freePlayConfiguration != nil {
		nodeBin := nodeConfig.NodeBin
		if _, err := exec.LookPath(nodeBin); err != nil {
			if freePlayConfiguration != nil {
				slog.Warn("configured arcade replay worker unavailable; free play remains dormant")
			} else {
				slog.Warn("MEMBA_ARCADE_SUBMIT_ENABLED set but node not on PATH — arcade submit stays disabled", "nodeBin", nodeBin, "error", err)
			}
			arcadeEnabled = false
			freePlayConfiguration = nil
		} else if runner, err := arcade.NewRunner(nodeConfig); err != nil {
			if freePlayConfiguration != nil {
				slog.Error("configured arcade replay worker initialization failed; free play remains dormant")
			} else {
				slog.Error("arcade verify worker init failed — arcade submit disabled", "error", err)
			}
			arcadeEnabled = false
			freePlayConfiguration = nil
		} else {
			arcadeParent = runner
			arcadeVerifier = runner
			if freePlayConfiguration != nil {
				slog.Info("configured arcade replay worker initialized")
			} else {
				slog.Info("arcade submit endpoint enabled", "nodeBin", nodeBin, "games", arcadeGames)
			}
		}
	}
	var freePlayRuntime *arcadeFreePlayRuntime
	legacyArcadeHandler := rateLimitMiddleware("arcade_submit", arcade.HandleSubmit(arcade.SubmitConfig{
		Enabled:      arcadeEnabled,
		Store:        arcade.NewStore(database),
		Auth:         svc,
		Verifier:     arcadeVerifier,
		EnabledGames: arcadeGames,
		Limiter:      svc,
	}))
	mux.Handle("/api/arcade/submit", legacyArcadeHandler)

	// Nil config returns 404 without constructing v2 dependencies or doing I/O.
	// svc is the existing signature/expiry/chain-aware REST authenticator.
	var freePlayRuntimeErr error
	freePlayRuntime, freePlayRuntimeErr = newArcadeFreePlayRuntime(ctx, freePlayConfiguration, arcadeFreePlayDependencies{Database: database, Auth: svc, Parent: arcadeParent, Broadcast: freePlayBroadcast})
	if freePlayRuntimeErr != nil {
		slog.Error("free play configuration refused; remains dormant")
		freePlayRuntime, _ = newArcadeFreePlayRuntime(ctx, nil, arcadeFreePlayDependencies{})
	}
	mux.Handle(arcade.FreePlayPrefix, freePlayRuntime.handler)

	// BARRICADE day-close attester — writes the competitive board on-chain via a
	// dedicated low-privilege gnokey key (attester-pays). DORMANT until BOTH
	// MEMBA_ARCADE_ATTESTER_ENABLED and MEMBA_ARCADE_ATTESTER_KEY are set; the key
	// ceremony (generate + fund the key, AddAttester it on the realm) is an OWNER
	// step. Never the deploy multisig. Needs gnokey on PATH.
	if os.Getenv("MEMBA_ARCADE_ATTESTER_ENABLED") == "1" || os.Getenv("MEMBA_ARCADE_ATTESTER_ENABLED") == "true" {
		attesterKey := os.Getenv("MEMBA_ARCADE_ATTESTER_KEY")
		gnokeyBin := envOr("MEMBA_ARCADE_GNOKEY_BIN", "gnokey")
		chainID := os.Getenv("GNO_CHAIN_ID")
		remote := envOr("MEMBA_ARCADE_RPC_URL", os.Getenv("GNO_RPC_URL"))
		_, gnokeyErr := exec.LookPath(gnokeyBin)
		switch {
		case attesterKey == "":
			slog.Warn("MEMBA_ARCADE_ATTESTER_ENABLED set but MEMBA_ARCADE_ATTESTER_KEY empty — attester stays dormant")
		case gnokeyErr != nil:
			slog.Warn("MEMBA_ARCADE_ATTESTER_ENABLED set but gnokey not on PATH — attester stays dormant", "gnokeyBin", gnokeyBin, "error", gnokeyErr)
		case chainID == "" || remote == "":
			slog.Warn("MEMBA_ARCADE_ATTESTER_ENABLED set but GNO_CHAIN_ID or the RPC URL is empty — attester stays dormant (every broadcast would fail)", "chainID", chainID, "remote", remote)
		default:
			// Size the per-tx fee from the chain's live gas price (read-only, after
			// a node_info.network check), falling back to gnoland-1's launch price
			// when the RPC is unreachable. A malformed knob, a fee or deposit out of
			// bounds, or an RPC serving another chain keeps the attester dormant: at
			// up to MaxPerCycle txs per cycle, a bad budget would drain the key.
			gpCtx, gpCancel := context.WithTimeout(ctx, 5*time.Second)
			budget, budgetErr := arcade.ResolveAttestBudget(gpCtx, nil, os.Getenv, remote, chainID)
			gpCancel()
			if budgetErr != nil {
				slog.Error("arcade attester budget refused — attester stays dormant", "error", budgetErr)
				break
			}
			if budget.GasPriceErr != nil {
				slog.Warn("arcade attester: auth/gasprice read failed — fee sized from the fallback gas price", "error", budget.GasPriceErr)
			}
			bcfg := arcade.AttesterConfig{
				Realm:   envOr("MEMBA_ARCADE_REALM", "gno.land/r/samcrew/memba_arcade_leaderboard_v1"),
				ChainID: chainID,
				Remote:  remote,
				// The backend's failover list (RPC_FALLBACK_URLS, else the
				// mainnet default); each is used only once it reports chainID.
				Fallbacks: rpcnodes.URLsInOrder(remote)[1:],
				KeyName:   attesterKey,
				// The keyring password gnokey uses to SIGN, fed on stdin. Must match
				// the password start.sh imported the key with (same env var). On the
				// ephemeral container-only keyring this is a gnokey formality.
				KeyringPassword: envOr("MEMBA_ARCADE_KEYRING_PW", "arcade"),
				GnokeyBin:       gnokeyBin,
				GasWanted:       budget.GasWanted,
				GasFeeUgnot:     budget.GasFeeUgnot,
				MaxDepositUgnot: budget.MaxDepositUgnot,
			}
			arcade.StartDayCloseBatcher(ctx, arcade.NewStore(database), arcade.NewGnokeyBroadcaster(bcfg), arcade.BatcherConfig{
				Enabled:     true,
				MaxPerCycle: envInt("MEMBA_ARCADE_ATTEST_MAX_PER_CYCLE", 100),
				Interval:    durationOr("MEMBA_ARCADE_ATTEST_INTERVAL", 15*time.Minute),
			})
			slog.Info("arcade day-close attester enabled", "realm", bcfg.Realm, "key", attesterKey, "chainID", bcfg.ChainID,
				"gasWanted", budget.GasWanted, "gasFeeUgnot", budget.GasFeeUgnot, "feeSource", budget.Source, "maxDepositUgnot", budget.MaxDepositUgnot)
		}
	}
	// Feed link-preview image proxy — serves only images vetted by GetLinkPreview
	// (signed token). SSRF-hardened via the shared safeTransport; gated by
	// MEMBA_ENABLE_LINK_PREVIEWS (returns 404 when off).
	mux.Handle("/api/link-image", rateLimitMiddleware("link_preview", svc.HandleLinkImage()))
	// Feed serving-blocklist (W8.2): operator lever to suppress a post from every
	// read path. Bearer-gated + fail-closed (404 unless FEED_MODERATION_BEARER set).
	mux.Handle("/api/feed/moderation", rateLimitMiddleware("feed_moderation", service.HandleFeedModeration(database)))

	// GitHub OAuth — CSRF-protected state generation + code exchange
	// The state is bound to the requesting wallet, so this needs the session too.
	mux.Handle("/github/oauth/state", rateLimitMiddleware("oauth", githubOAuthStateHandler(svc, oauthStore)))
	// The exchange writes the verified link onto the caller's profile, so it
	// needs the wallet session token (401 without one, before any GitHub call).
	mux.Handle("/github/oauth/exchange", rateLimitMiddleware("oauth", githubOAuthExchangeHandler(svc, oauthStore, database)))

	// CORS – use connectrpc.com/cors helpers for correct header lists.
	c := cors.New(corsOptions(corsOrigins))

	// The IdP owns its issuer host and sits outside CORS: no API route and no
	// CORS header is ever served under the issuer's origin.
	rootHandler := c.Handler(mux)
	if idpServer != nil {
		rootHandler = idpServer.Handler(rootHandler)
	}
	server := &http.Server{
		Addr:         ":" + port,
		Handler:      freePlayRuntime.wrap(rootHandler),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 90 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	startLaunchpadWatcher(ctx, database, os.Getenv)
	activitywatch.Start(ctx, database, os.Getenv)

	// Periodic WAL checkpoint — bounds WAL growth during runtime so a crash
	// doesn't leave a multi-hundred-MB WAL that slows restart recovery. The
	// shutdown checkpoint (below) only fires on graceful stop.
	//
	// SKIPPED under Litestream (LITESTREAM_MANAGED=1, set by start.sh):
	// Litestream must be the sole checkpointer — it holds a long-lived read
	// lock and checkpoints on its own schedule after shipping WAL frames. An
	// app-forced checkpoint that wins during a Litestream lock lapse (restart,
	// transient error) can restart the WAL before frames are replicated,
	// leaving a gap in the replica until the next full snapshot.
	if litestreamManaged(os.Getenv) {
		slog.Info("WAL checkpointing delegated to Litestream (LITESTREAM_MANAGED=1)")
	} else {
		go func() {
			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if _, err := database.Exec("PRAGMA wal_checkpoint(PASSIVE)"); err != nil {
						slog.Warn("periodic WAL checkpoint failed", "error", err)
					}
				}
			}
		}()
	}

	go func() {
		slog.Info("server starting", "port", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down gracefully...")
	// Stop admission, cancel and drain Arcade/HTTP work before bundle cleanup or
	// SQLite checkpointing. A drain failure leaves files/WAL intact for recovery.
	if err := shutdownArcadeHTTP(server, freePlayRuntime, arcadeParent, 10*time.Second); err != nil {
		slog.Error("shutdown did not drain; preserving bundles and WAL", "error", err)
		os.Exit(1)
	}

	// WAL checkpoint before shutdown — ensures all writes are flushed to main DB
	// file. Skipped under Litestream (same ownership rule as the periodic one:
	// Litestream does a final sync after the subprocess exits, and a TRUNCATE
	// here races its read lock).
	if !litestreamManaged(os.Getenv) {
		if _, err := database.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
			slog.Error("WAL checkpoint failed on shutdown", "error", err)
		} else {
			slog.Info("WAL checkpoint completed")
		}
	}

	slog.Info("server stopped")
}

// envOr returns the env var value, or fallback when unset/empty.
// defaultNFTRPCURL is the NFT poller's RPC when NFT_RPC_URL is unset — the
// Samourai-operated mainnet node (see the comment at the call site). Pinned by main_test.go so
// a retired-chain host can never come back here silently.
const defaultNFTRPCURL = "https://rpc.mainnet.samourai.live"

// First-run cursor floors when FEED_START_BLOCK / NFT_START_BLOCK are unset —
// the gnoland-1 memba_feed_v1 deploy height and the first samcrew mainnet
// deploy height (NFT placeholder), shared with the indexer package so there is
// exactly one literal per realm. Pinned by TestDefaultStartHeightsAreMainnetEra:
// a floor above the chain head indexes nothing, silently.
const (
	defaultFeedStartBlock = indexer.DefaultFeedStartBlock
	defaultNFTStartBlock  = indexer.DefaultNFTStartBlock
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// durationOr parses the env var as a Go duration, or returns fallback.
func durationOr(key string, fallback time.Duration) time.Duration {
	if v := os.Getenv(key); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
	}
	return fallback
}

// int64Or parses the env var as a base-10 int64, or returns fallback.
func int64Or(key string, fallback int64) int64 {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			return n
		}
	}
	return fallback
}

// SeedSpec holds a parsed realm@height pair from NFT_SEED_REALM_CURSOR.
type SeedSpec struct {
	Realm  string
	Height int64
}

// parseSeedCursorSpec parses a comma-separated list of "realm@height" pairs
// from the NFT_SEED_REALM_CURSOR env var. Valid entries are returned in the
// first slice; one error per malformed entry is returned in the second slice.
// Callers should Warn-log errors and skip the offending entry — never fatal.
func parseSeedCursorSpec(s string) ([]SeedSpec, []error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	parts := strings.Split(s, ",")
	var specs []SeedSpec
	var errs []error
	for _, raw := range parts {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		idx := strings.LastIndex(entry, "@")
		if idx < 0 {
			errs = append(errs, fmt.Errorf("NFT_SEED_REALM_CURSOR: missing '@' in %q", entry))
			continue
		}
		realm := strings.TrimSpace(entry[:idx])
		heightStr := strings.TrimSpace(entry[idx+1:])
		if realm == "" {
			errs = append(errs, fmt.Errorf("NFT_SEED_REALM_CURSOR: empty realm in %q", entry))
			continue
		}
		height, err := strconv.ParseInt(heightStr, 10, 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("NFT_SEED_REALM_CURSOR: non-integer height in %q: %w", entry, err))
			continue
		}
		specs = append(specs, SeedSpec{Realm: realm, Height: height})
	}
	return specs, errs
}

// The two live NFT trading engines (2026-07-10 ceremony): v3.1 is paused and
// winding down its open offers, v3.2 is the active engine. The old v3 engine
// (memba_nft_market_v3) was deauthorized 2026-06-27 and must never re-enter
// these defaults — it lingered here and pointed unset-env deployments at a
// dead realm, hiding every v3.1 sale from the backend until 2026-07-11.
const (
	nftMarketV31Realm = "gno.land/r/samcrew/memba_nft_market_v3_1"
	nftMarketV32Realm = "gno.land/r/samcrew/memba_nft_market_v3_2"
	// nftCollectionsRealm is the canonical collection registry + launchpad;
	// its CollectionCreated/Mint/MintPublic/MintAllowlist/RoyaltySet events
	// feed the token projection. NOT a sale-volume realm (mints ≠ sales).
	nftCollectionsRealm = "gno.land/r/samcrew/memba_collections"
)

// defaultNFTWatchedRealms is the NFT_WATCHED_REALMS fallback: the v2 pair,
// both post-ceremony engines, and the launchpad registry. Prod pins the same
// set in backend/fly.toml [env].
func defaultNFTWatchedRealms(marketRealm, collectionRealm string) string {
	return strings.Join([]string{marketRealm, collectionRealm, nftMarketV31Realm, nftMarketV32Realm, nftCollectionsRealm}, ",")
}

// defaultNFTSaleVolumeRealms is the NFT_SALE_VOLUME_REALMS fallback: engines
// whose volume comes from Sale events only. v3.2's seeded history emits
// "SaleSeeded", which the event dispatcher ignores — seeding cannot double-count.
func defaultNFTSaleVolumeRealms() string {
	return nftMarketV31Realm + "," + nftMarketV32Realm
}

// corsOptions builds the HTTP server's CORS config. AllowedHeaders extends the
// Connect protocol header set with "Authorization": REST endpoints that
// authenticate via a raw `Authorization: Bearer` header (e.g. /api/arcade/submit)
// otherwise fail their cross-origin preflight, because connectcors.AllowedHeaders()
// is tuned for the Connect protocol and omits Authorization.
func corsOptions(corsOrigins string) cors.Options {
	return cors.Options{
		AllowedOrigins:   splitOrigins(corsOrigins),
		AllowedMethods:   connectcors.AllowedMethods(),
		AllowedHeaders:   append(connectcors.AllowedHeaders(), "Authorization"),
		ExposedHeaders:   connectcors.ExposedHeaders(),
		AllowCredentials: false,
		MaxAge:           7200,
	}
}

// splitOrigins splits a comma-separated CORS_ORIGINS string, trimming whitespace.
func splitOrigins(s string) []string {
	parts := strings.Split(s, ",")
	origins := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			origins = append(origins, p)
		}
	}
	return origins
}

// ── Body size limiter ────────────────────────────────────────────

// maxBodySize wraps a handler with a request body size limit.
func maxBodySize(maxBytes int64, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
		next.ServeHTTP(w, r)
	})
}

// ── REST auth middleware ─────────────────────────────────────────

// requireAuthMiddleware wraps a REST handler with token validation.
// The client must send: Authorization: Bearer <base64-encoded-protobuf-token>
// This reuses the same server-signed token that ConnectRPC endpoints validate.
func requireAuthMiddleware(svc *service.MultisigService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, `{"error":"authorization required"}`, http.StatusUnauthorized)
			return
		}
		tokenJSON := strings.TrimPrefix(authHeader, "Bearer ")
		if err := svc.ValidateRESTToken(tokenJSON); err != nil {
			slog.Warn("REST auth failed", "error", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// restTokenAddressValidator is the part of *service.MultisigService that
// requireAuthAddressMiddleware needs.
type restTokenAddressValidator interface {
	ValidateRESTTokenAddress(tokenJSON string) (string, error)
}

// requireAuthAddressMiddleware is requireAuthMiddleware that also passes the
// token's wallet address to the handler (service.AuthAddressFrom), so handlers
// act for the authenticated wallet instead of an address named in the body.
func requireAuthAddressMiddleware(v restTokenAddressValidator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, `{"error":"authorization required"}`, http.StatusUnauthorized)
			return
		}
		tokenJSON := strings.TrimPrefix(authHeader, "Bearer ")
		addr, err := v.ValidateRESTTokenAddress(tokenJSON)
		if err != nil || addr == "" {
			slog.Warn("REST auth failed", "error", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(service.WithAuthAddress(r.Context(), addr)))
	})
}

// githubOAuthExchangeHandler composes the GitHub OAuth exchange route: the
// wallet session token is required, and the handler links the GitHub account
// to that token's wallet.
func githubOAuthStateHandler(v restTokenAddressValidator, store *service.OAuthStateStore) http.Handler {
	return requireAuthAddressMiddleware(v, service.HandleGitHubOAuthState(store))
}

func githubOAuthExchangeHandler(v restTokenAddressValidator, store *service.OAuthStateStore, database *sql.DB) http.Handler {
	return requireAuthAddressMiddleware(v, service.HandleGitHubOAuthExchange(store, database))
}

// analystConsensusHandler composes the analyst consensus route: AnalystGate
// first (503 while ANALYST_ENABLED is off, before any auth work), then either
// the analyst admin bearer or a wallet token. The handler receives the caller
// identity through the request context.
func analystConsensusHandler(v restTokenAddressValidator, consensus http.Handler) http.Handler {
	walletAuthed := requireAuthAddressMiddleware(v, consensus)
	return service.AnalystGate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if service.IsAnalystAdminRequest(r) {
			consensus.ServeHTTP(w, r.WithContext(service.WithAnalystAdmin(r.Context())))
			return
		}
		walletAuthed.ServeHTTP(w, r)
	}))
}

// restTokenIdentityValidator is the part of *service.MultisigService that says
// which chain a session token was issued for.
type restTokenIdentityValidator interface {
	ValidateRESTTokenIdentity(tokenJSON string) (addr, chainID string, err error)
}

// tokensOfChain accepts only session tokens issued for chainID; the general
// validator also accepts every accepted chain and legacy tokens naming none.
type tokensOfChain struct {
	v       restTokenIdentityValidator
	chainID string
}

func (t tokensOfChain) ValidateRESTTokenAddress(tokenJSON string) (string, error) {
	addr, chainID, err := t.v.ValidateRESTTokenIdentity(tokenJSON)
	if err == nil && chainID != t.chainID {
		err = fmt.Errorf("token issued for chain %q, not %q", chainID, t.chainID)
	}
	return addr, err
}

// curationInboxHandler composes the private curation inbox route. While no
// inbox is configured (a nil inbox) every request is answered 503 before any
// token is looked at; otherwise a wallet session token issued for the inbox's
// chain is required and the inbox acts for that token's wallet.
func curationInboxHandler(v restTokenIdentityValidator, chainID string, inbox *service.CurationInbox) http.Handler {
	if inbox == nil {
		return inbox
	}
	return requireAuthAddressMiddleware(tokensOfChain{v, chainID}, inbox)
}

// curationInboxService is the part of *service.MultisigService the curation
// inbox route needs: the session validator and the per-wallet limiter.
type curationInboxService interface {
	restTokenIdentityValidator
	AllowUser(addr, endpoint string) bool
}

// curationInboxRoute builds the route main() mounts: the inbox of keyHex for
// chainID, which counts each wallet on svc's limiter, behind
// curationInboxHandler and the per-IP curation_inbox bucket. An unusable
// configuration leaves the inbox off (503), with an error here rather than a
// failed boot.
//
// It also starts the hourly sweep that deletes messages older than 12 months,
// until ctx is done, whether or not the inbox is on: retention is a promise
// about stored rows, and unsetting the key (the answer to a compromise) leaves
// them on disk.
func curationInboxRoute(ctx context.Context, svc curationInboxService, database *sql.DB, chainID, keyHex string) http.Handler {
	service.StartCurationInboxSweep(ctx, database, time.Hour)
	inbox, err := service.NewCurationInbox(database, chainID, keyHex, svc.AllowUser)
	if err != nil {
		slog.Error("curation inbox disabled: invalid configuration", "error", err)
	}
	return rateLimitMiddleware("curation_inbox", curationInboxHandler(svc, chainID, inbox))
}

// requireAuthUploadMiddleware is requireAuthMiddleware PLUS a per-authenticated-wallet
// upload cap. Auth itself is UNCHANGED — the same ValidateRESTToken contract — it just
// also recovers the address (ValidateRESTTokenAddress) to key the per-wallet
// AllowKey limiter (svc.AllowUpload). The per-IP `upload_image` bucket wraps this on
// the outside; this inner cap stops one authenticated wallet rotating IPs to burn the
// shared Lighthouse quota.
func requireAuthUploadMiddleware(svc *service.MultisigService, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, `{"error":"authorization required"}`, http.StatusUnauthorized)
			return
		}
		tokenJSON := strings.TrimPrefix(authHeader, "Bearer ")
		addr, err := svc.ValidateRESTTokenAddress(tokenJSON)
		if err != nil {
			slog.Warn("REST auth failed", "error", err)
			http.Error(w, `{"error":"invalid or expired token"}`, http.StatusUnauthorized)
			return
		}
		if !svc.AllowUpload(addr) {
			slog.Warn("upload rate limited (per-wallet)", "address", addr)
			http.Error(w, `{"error":"upload rate limit exceeded — slow down and retry shortly"}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// metricsAuthMiddleware gates the wrapped handler behind a scrape bearer token
// when METRICS_BEARER is set. When it's unset the handler stays open, so an
// existing Prometheus scrape keeps working — setting the env opts into auth.
// The token comparison is constant-time.
func metricsAuthMiddleware(next http.Handler) http.Handler {
	token := strings.TrimSpace(os.Getenv("METRICS_BEARER"))
	// Fail-closed in prod: in production (deployenv.Production — the same signal
	// the ED25519 seed check and productionConfigWarnings use), an unset bearer
	// must NOT serve metrics unauthenticated. The "open when unset" behavior is a
	// local/dev convenience only; in prod a missing bearer disables the endpoint
	// rather than silently exposing per-method latency + DB-contention internals
	// publicly.
	production := deployenv.Production(os.Getenv)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			if production {
				http.Error(w, `{"error":"metrics disabled: METRICS_BEARER unset"}`, http.StatusServiceUnavailable)
				return
			}
			next.ServeHTTP(w, r) // dev: open for local scrapes
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// ── Rate limiter ─────────────────────────────────────────────────

// limiter is initialized in main() with a cancellable context.
var limiter *ratelimit.Limiter

// trustProxy reports whether the backend sits behind our trusted reverse proxy
// (the Fly.io edge), and may therefore honor proxy-set client-IP headers
// (Fly-Client-IP / X-Forwarded-For) for rate limiting. We trust an explicit
// TRUSTED_PROXY opt-in, or the platform-injected FLY_APP_NAME which is only
// present when running on Fly behind its edge (deployenv.OnFly). MEMBA_ENV
// does NOT imply a proxy: a production host other than Fly must opt in with
// TRUSTED_PROXY, after its proxy overwrites X-Forwarded-For and clears
// Fly-Client-IP (read first when trusted, ratelimit.ExtractIP). Off the
// edge (e.g. local/direct), these headers are client-spoofable, so we fall
// back to RemoteAddr — see ratelimit.ExtractIP (finding S-F2).
var trustProxy = trustProxyFrom(os.Getenv)

// trustProxyFrom is trustProxy for the environment getenv reads.
func trustProxyFrom(getenv func(string) string) bool {
	switch strings.ToLower(strings.TrimSpace(getenv("TRUSTED_PROXY"))) {
	case "1", "true", "yes", "fly":
		return true
	case "0", "false", "no":
		return false
	}
	return deployenv.OnFly(getenv)
}

func rateLimitMiddleware(endpoint string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ip := ratelimit.ExtractIP(trustProxy, r.RemoteAddr, r.Header.Get("X-Forwarded-For"), r.Header.Get("Fly-Client-IP"))

		if !limiter.Allow(ip, endpoint) {
			slog.Warn("rate limited", "ip", ip, "endpoint", endpoint)
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		// Proposals and confirmations forwarded to the Safe Transaction Service spend its quota: stricter per IP.
		if endpoint == "safe_tx" && r.Method == http.MethodPost && !limiter.Allow(ip, "safe_tx_write") {
			slog.Warn("rate limited", "ip", ip, "endpoint", "safe_tx_write")
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}

		// Stricter per-IP limit for the Sign-In with Ethereum RPCs (each token
		// request runs a signature recovery and a database write).
		if endpoint == "rpc" && (strings.HasSuffix(r.URL.Path, "/GetSiweChallenge") || strings.HasSuffix(r.URL.Path, "/GetSiweToken")) {
			if !limiter.Allow(ip, "siwe") {
				slog.Warn("rate limited", "ip", ip, "endpoint", "siwe")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}

		// Stricter per-IP limit for the wallet session exchange: one call per
		// login, and a token naming an unknown kid makes the server fetch the
		// Keycloak realm's JWKS again.
		if endpoint == "rpc" && strings.HasSuffix(r.URL.Path, "/GetWalletSessionToken") {
			if !limiter.Allow(ip, "wallet_session") {
				slog.Warn("rate limited", "ip", ip, "endpoint", "wallet_session")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}

		// Stricter per-IP limit for Sign/Complete transaction RPCs.
		if endpoint == "rpc" && (strings.HasSuffix(r.URL.Path, "/SignTransaction") || strings.HasSuffix(r.URL.Path, "/CompleteTransaction")) {
			if !limiter.Allow(ip, "tx") {
				slog.Warn("rate limited", "ip", ip, "endpoint", "tx")
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
		}

		next.ServeHTTP(w, r)
	})
}

// pruneLoginNonces deletes expired Gno login nonce rows every hour until ctx
// ends.
func pruneLoginNonces(ctx context.Context, svc *service.MultisigService) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := svc.PruneLoginNonces(ctx); err != nil {
				slog.Warn("auth: login nonce pruning failed", "error", err)
			}
		}
	}
}

// pruneIDP deletes expired IdP auth requests, codes and pending sessions every
// hour until ctx ends.
func pruneIDP(ctx context.Context, server *idp.Server) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := server.Prune(ctx); err != nil {
				slog.Warn("idp: expired row pruning failed", "error", err)
			}
		}
	}
}

// pruneSiweNonces deletes expired used-nonce rows every hour until ctx ends.
func pruneSiweNonces(ctx context.Context, svc *service.MultisigService) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := svc.PruneSiweNonces(ctx); err != nil {
				slog.Warn("siwe: nonce pruning failed", "error", err)
			}
		}
	}
}

// ── Health handler ───────────────────────────────────────────────

// healthPingTimeout bounds the DB Ping in the health handler so it doesn't
// block indefinitely when the single SQLite writer connection is held by the
// tailer or a long RPC. Fly's health check timeout is 10s; 2s gives us
// headroom for file-stat + memory-stat + JSON encode.
const healthPingTimeout = 2 * time.Second

// walSizeWarnBytes logs a warning when the WAL exceeds this threshold,
// indicating that periodic checkpointing may not be keeping up.
const walSizeWarnBytes = 50 * 1024 * 1024 // 50 MB

// healthHandler reports liveness. questAttestation is the boot-resolved voucher
// signer state: informational only, it never degrades status (a refused signer
// must not fail Fly's health check and restart-loop the app).
func healthHandler(database *sql.DB, dbPath string, questAttestation attestation.State) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		httpCode := http.StatusOK

		// DB liveness — bounded Ping so health doesn't block on the single writer conn.
		dbStatus := "ok"
		pingCtx, cancel := context.WithTimeout(r.Context(), healthPingTimeout)
		defer cancel()
		if err := database.PingContext(pingCtx); err != nil {
			dbStatus = "unreachable"
			status = "degraded"
			httpCode = http.StatusServiceUnavailable
		}

		// DB file sizes (filepath.Clean satisfies gosec G703 — dbPath is operator-set, not user input)
		var dbSize, walSize int64
		cleanPath := filepath.Clean(dbPath)
		if info, err := os.Stat(cleanPath); err == nil {
			dbSize = info.Size()
		}
		if info, err := os.Stat(cleanPath + "-wal"); err == nil {
			walSize = info.Size()
		}

		// WAL size alert — log when WAL grows beyond threshold
		if walSize > walSizeWarnBytes {
			slog.Warn("WAL file exceeds threshold — checkpoint may be stalled",
				"wal_size_mb", walSize/(1024*1024), "threshold_mb", walSizeWarnBytes/(1024*1024))
		}

		// Memory
		var mem runtime.MemStats
		runtime.ReadMemStats(&mem)

		resp := map[string]interface{}{
			"status":         status,
			"version":        appVersion,
			"go_version":     runtime.Version(),
			"uptime_seconds": int(time.Since(startTime).Seconds()),
			"db": map[string]interface{}{
				"status":         dbStatus,
				"size_bytes":     dbSize,
				"wal_size_bytes": walSize,
			},
			"memory_mb":         mem.Alloc / 1024 / 1024,
			"quest_attestation": string(questAttestation),
			"timestamp":         time.Now().UTC().Format(time.RFC3339),
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(httpCode)
		if err := json.NewEncoder(w).Encode(resp); err != nil {
			slog.Error("failed to write health response", "error", err)
		}
	}
}
