# Memba Operational Runbook

> **Scope**: day-to-day operational procedures, recurring tasks, and incident playbooks for `memba.club` (frontend; `memba.samourai.app` is being retired, see `docs/DEPLOYMENT.md`) and `memba-backend.fly.dev` (backend).
> **Owner**: zxxma (currently sole code owner — see v7.1 plan §1.8 for the planned reviewer-recruitment follow-up).
> **Audit trail**: see the internal planning archive (private) (live plan) and the internal planning archive (private) (Phase 0 expert reviews + PR triage) for the rationale behind the procedures below.

---

## 1. Recurring tasks

| Cadence | Task | Reference |
|---------|------|-----------|
| Hourly (scheduler) | Launchpad fee keeper, once the Launchpad is live: `backend/cmd/launchpad-keeper` sweeps the sales fees to the treasury once a day, or as soon as they reach 10 GNOT, and does nothing otherwise. It signs through `gnokey` with a dedicated hot key referenced by name (a few GNOT for gas, no role; never a multisig or a seat). Dry run first, then `-broadcast -key <name> -password-stdin < <password file>`. `-broadcast` refuses to run without `LAUNCHPAD_WATCH_WEBHOOK_URL`. A sweep whose `LaunchpadFeesSwept` event or bank transfer differs from the fees and treasury read before it pages that webhook and exits non-zero. Every other failure (node, gas price, broadcast, timeout, a run still holding the lock) only exits non-zero, so the scheduler must alert on the exit status. A broadcast that errors but lands is not checked: look it up in the explorer; the watcher pages any overpayment as `surplus_fell`. | The command's doc comment |
| Weekly | Dependabot triage — review the grouped PRs (see `.github/dependabot.yml`), merge patch/minor groups, file v7.2 spike issues for any majors. | `docs/DEPENDENCY_POLICY.md` (Phase 0b deliverable) |
| Weekly | Read the latest `govulncheck.yml` cron output. If any new CVE landed, file an issue and PR a bump within the SLA (HIGH = 5 BD, CRITICAL = 48h). | Phase 0a |
| Monthly | Sentry release health review — verify source maps present for the last 4 releases; confirm error rate is within SLO (§3.2). | Phase 0a |
| Quarterly | Domain renewal check: `memba.club` (Gandi), `samourai.app` and `samourai.live` — autopay on, expiry ≥ 30 days out. | v7.1 plan §19 Q18 |
| Quarterly | Secret rotation drill — see `docs/SECRETS_ROTATION.md` for the per-secret playbook. Includes `FLY_API_TOKEN`, `NETLIFY_AUTH_TOKEN`, `SENTRY_AUTH_TOKEN`, `SLACK_WEBHOOK_URL`, `ED25519_SEED`, Clerk keys, GPG signing keys, admin multisig keys. | Phase 1.12 |
| Annual | Emergency multisig custody rotation (channels v3 two-tier pause guard) — see `docs/MAINNET_APP_HARDENING.md` §Custody (renamed from MAINNET_PREPARATION.md, #1129). | Phase 1.11 |
| Annual | Rollback drill — see §4 below; record results in the internal planning archive (private). | Phase 5 prereq |

---

## 2. Service overview

| Surface | URL | Tech | Deploy target |
|---------|-----|------|---------------|
| Frontend | `memba.club` (OS build); `memba.samourai.app` (retired, redirects to memba.club) | React + Vite SPA | Netlify (memba.club site; `memba-multisig` site for the classic host) |
| Backend | `memba-backend.fly.dev` | Go + ConnectRPC | Fly.io (app `memba-backend`, region `cdg`, 1 shared-cpu-1x machine, `min_machines_running=1`, volume `memba_data` mounted at `/data`) |
| Chain | `gnoland-1` — gno.land mainnet, the default since the 2026-09-23 mainnet cutover (`MEMBA_ACCEPTED_CHAIN_IDS=gnoland-1`; realms in realm-versions.json `mainnet`). pearl-1 retired 2026-09-23 (shut down; no network entry in the frontend, `/pearl/...` links redirect to mainnet); sapphire-1 retired (sentry dead since 2026-09-02, sunset 2026-09-09); topaz-1 decommissioned 2026-08-12; Betanet `gnoland1` (a different chain) halted 2026-09-14, removed from Memba 2026-10-06 | Gno | Official RPC: `rpc.gno.land`; Samouraï mainnet node: `rpc.mainnet.samourai.live`; tx-indexer: `indexer.gno.land/graphql/query`. ⚠️ nothing pearl-, sapphire-, topaz- or gnoland1-named is a valid target; never trust hostname or HTTP 200, the only identity test is `node_info.network` |

> **Chain-cutover invariants (learned test13→topaz→sapphire→pearl).** A default-network change is
> ONE coordinated window: frontend constants (config.ts + sitemap.ts + chainHealth.ts + netlify.toml),
> backend Fly SECRETS (`GNO_CHAIN_ID`, `MEMBA_ACCEPTED_CHAIN_IDS`, `GNO_RPC_URL`, `FEED_RPC_URL`,
> `FEED_START_BLOCK`, `HOME_SNAPSHOT_RPC_URL` — enumerate what the CODE reads, e.g.
> `grep -roE '"[A-Z_]*RPC[A-Z_]*"' backend/`, never trust this list alone: the pearl §5 window
> missed `HOME_SNAPSHOT_RPC_URL` at first and prod kept serving sapphire snapshots after a
> "successful" cutover), and the **mandatory feed-state reset** — `loadFeedCursor` reads the DB first
> and the env is only a first-run floor, so stale rows from the old chain silently pin or poison the
> tailer (realm-scoped post ids collide across chains). **Mainnet values of record** (cutover
> 2026-09-23): `GNO_CHAIN_ID=gnoland-1`, `MEMBA_ACCEPTED_CHAIN_IDS=gnoland-1`,
> `FEED_START_BLOCK=265728` (= `memba_feed_v1` deploy height, realm-versions.json `mainnet`), FEED
> (and `HOME_SNAPSHOT_RPC_URL`) on the Samouraï node `https://rpc.mainnet.samourai.live` / GNO on the
> canonical `https://rpc.gno.land:443` (two-node rule — the public node 403-throttles sustained
> polling), `INDEXER_GRAPHQL_URL=https://indexer.gno.land/graphql/query`, `NFT_RPC_URL` on the Samouraï node.
> **Cutover order:** set every chain secret in ONE `fly secrets set` first (the running image reads them
> all from env), then merge the code and deploy the backend (Actions > Deploy Backend > Run workflow with the new digest; Netlify deploys the frontend), then smoke-test
> sign-in, first-wallet activation, the home snapshot, `/api/indexer` and the feed. The indexer proxy does
> not check chain identity, so a frontend on the new chain before `INDEXER_GRAPHQL_URL` moves would show
> the old chain's transactions. Rollback is forward-only once the old chain is shut down. Superseded pearl values
> (2026-08-31): `FEED_START_BLOCK=99236`, FEED on `rpc.pearl.samourai.live`. ⚠️ Heights are
> chain-scoped: a height from another chain can sit ABOVE the current head — setting it would pin
> the tailer past the tip and it silently indexes nothing. **Autoheal footgun:** the sapphire VPS autoheal safely restarts a single
> lagging node but can permanently deadlock tmkms during a network-wide halt — disable the
> validator timer during any coordinated outage, and never "fix" a mid-ceremony halt by restarting
> the validator.
>
> **Fresh-chain login cliff (learned sapphire, 2026-08-16).** On a reset chain EVERY wallet is
> untransacted: no on-chain pubkey, so Adena refuses dapp-side signing and the app falls back to an
> address-only login that enforced signed auth (correctly) rejects — the FIRST sign-in of every
> user hits it. Handled in product since #1073/#1079: the refusal carries `AUTH-ACTIVATE-01` and
> opens the activation flow. Memba OS and the classic page both send 1 ugnot from the address to
> itself (`/bank.MsgSend` with a string amount, which Adena accepts; #1078's refusal was an old
> `bank/MsgSend` with an array amount): the network fee only, no storage deposit, no realm. Cutover
> checklist consequences: the faucet must be live before the flag flip (activation needs gas), and the
> first E2 sign-in after any cutover must be done with a FRESH wallet account, not a carried-over
> transacted one.

### Critical environment variables

| Var | Surface | Owner | Notes |
|-----|---------|-------|-------|
| `ED25519_SEED` | Fly | server-keypair | Required: on Fly the backend refuses to start without it (`productionConfigErrors`, `backend/cmd/memba/main.go`). Rotating it ends every session. |
| `MEMBA_LOGIN_DOMAINS` | Fly (backend) | auth — login memo | Comma-separated site domains the signed login memo may name (`Login to <domain> \| nonce: …`); default `memba.club`. Host names with an optional port only; an invalid entry stops startup, and so does a local entry (`localhost`, a loopback address) on Fly. A frontend served from a host not listed cannot sign in. Netlify deploy previews cannot sign in, by design: do not list preview hosts, since a pull request from a fork gets a preview that runs its own code on that host. |
| `MEMBA_IDP_ISSUER`, `MEMBA_IDP_SIGNING_KEY`, `MEMBA_IDP_KID`, `MEMBA_IDP_PREVIOUS_KEYS`, `MEMBA_IDP_CLIENTS`, `MEMBA_IDP_SUBJECT_SECRET`, `MEMBA_KEYCLOAK_ISSUER`, `MEMBA_KEYCLOAK_CLIENT_ID` | Fly secret | Adena OIDC micro-IdP (`backend/internal/idp`, ADR-003) | Empty `MEMBA_IDP_ISSUER` disables the IdP; once set, any missing or invalid value stops startup. `MEMBA_IDP_ISSUER`: the issuer origin, written as a browser writes it (`https://wallet-idp.samourai.coop`: lowercase, no path, no trailing slash); its host must point at this app (Fly custom-domain certificate) and differ from the API host, the `CORS_ORIGINS` hosts and the login domains. The production rules (https issuer, Keycloak issuer and redirect URIs, required Keycloak realm, an issuer host of its own) apply whenever the issuer host is not loopback (`localhost`, `127.0.0.0/8`, `::1`), on Fly or not; only a loopback issuer runs as a dev IdP. The IdP answers only on that host. `MEMBA_IDP_SIGNING_KEY`: standard base64 of a PKCS#8 PEM P-256 private key (`openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 \| base64 -w0`). `MEMBA_IDP_KID`: the key id in ID token headers and the JWKS (letters, digits, `.`, `_`, `-`). `MEMBA_IDP_PREVIOUS_KEYS`: optional JSON array of public JWKs kept in the JWKS after a rotation, each `{"kty":"EC","crv":"P-256","x":"…","y":"…","kid":"<old kid>","alg":"ES256","use":"sig"}` with no private `d` and a kid of its own; keep a retired key there at least 120 s (the ID token lifetime), then drop it. `MEMBA_IDP_CLIENTS`: JSON array of `{"client_id","secret_sha256","redirect_uris"}`; `secret_sha256` is the lowercase hex SHA-256 of the client secret, unsalted, so the secret itself must resist guessing: at least 256 bits from a CSPRNG, written with URL-unreserved characters only (`A-Z a-z 0-9 - . _ ~`), e.g. `openssl rand -hex 32` or `openssl rand -base64 32 \| tr '+/' '-_' \| tr -d '='`; redirect URIs are exact https URLs (the Keycloak broker endpoint). `MEMBA_IDP_SUBJECT_SECRET`: standard base64 of at least 32 random bytes; it keys every user's `sub` (HMAC of the address), so changing it gives every wallet a new Keycloak identity. `MEMBA_KEYCLOAK_ISSUER` (the realm issuer exactly, `https://auth.kodera.io/realms/samourai-app`, no trailing slash) and `MEMBA_KEYCLOAK_CLIENT_ID` (`memba-web`) are set together, and required in production with the IdP: they turn on `GetWalletSessionToken`, which opens the memba session one Adena signature asked for from the realm's ID token. The realm is discovered on the first exchange, not at startup: Keycloak being down never stops the backend, the exchange answers `Unavailable` (retried at most every 10 s) until it is back. The discovery document's `jwks_uri` must be on the issuer's own origin (scheme, host and port) and under the issuer's path, and neither discovery nor the JWKS may redirect: Keycloak's default hostname settings give that when memba reads discovery from the public issuer URL; a static backchannel URL on another host is not supported. The broker redirect URIs in `MEMBA_IDP_CLIENTS` must not be on the issuer's host name either. Realm keys are refreshed every 10 minutes; while the JWKS is unreachable the cached keys are still used for at most one more hour, then the exchange answers `Unavailable` until a fetch succeeds. A JWKS that answers with no usable key drops the cached keys at once (the exchange answers `Unavailable` until the realm publishes a key). The accepted chains are the login's (`GNO_CHAIN_ID` / `MEMBA_ACCEPTED_CHAIN_IDS`), which must not be empty. |
| `GNO_CHAIN_ID` | Fly | auth | Required for AUTH-CHAINID-01 enforcement; set to `gnoland-1` in prod since the 2026-09-23 mainnet cutover (`pearl-1` 08-31→09-23, `sapphire-1` 08-15→08-31, `topaz-1` before that, `test-13` before 2026-07-26). No hardcoded default — `service.go` reads it from env and logs a warning if empty. |
| `FLY_API_TOKEN` | GitHub Actions | Fly deploys (manual dispatch by digest) | |
| `NETLIFY_AUTH_TOKEN`, `NETLIFY_SITE_ID` | GitHub Actions (legacy) | Netlify deploy | Consumed only by the Actions deploy job removed 2026-07-11; `deploy-frontend.yml` has no Netlify step today. Production deploys are Netlify-native (§3.1). Candidate for removal at the next rotation drill. |
| `SENTRY_AUTH_TOKEN` | Netlify env | source-map upload | Read by `@sentry/vite-plugin` during the Netlify-native build (no-op when unset); was unwired before `v6.0.2`. `deploy-frontend.yml` carries no Sentry step since 2026-07-11. Frontend only — the backend has no Sentry (§3.3). |
| `VITE_CLERK_PUBLISHABLE_KEY` | Netlify | Clerk sign-in (validator alerts: Memba OS Settings → Notifications, classic `/alerts`) | The production Clerk instance's publishable key. Its secret key lives in gnomonitoring's server config, which checks the tokens; the Memba backend holds no Clerk secret. Both come from the same instance and environment (test/live). |
| `OPENROUTER_API_KEY` | Fly | AI analyst | Rate-limited; not on the critical path. |
| `ANALYST_ENABLED` | Fly (backend) | AI analyst kill switch | **Unset / anything but `true` or `1` = off**: `/api/analyst/consensus` answers 503 before any auth. Independent of the frontend `VITE_ENABLE_ANALYST` build flag. |
| `ANALYST_ADMIN_BEARER` | Fly secret | AI analyst operator | Random value, 32+ bytes. A request with `Authorization: Bearer <value>` may force a report refresh (`?force=1`) and is not capped. Unset = no operator access; wallets can never force a refresh. |
| `ANALYST_DAILY_CAP_PER_WALLET` | Fly (backend) | AI analyst cost bound | Reports one wallet may generate per UTC day (default `5`). **`0` = wallets cannot generate reports** (cached reports are still served). Cache hits don't count. Counters live in `analyst_usage` and are purged daily. |
| `LAUNCHPAD_WATCH_ENABLED` | Fly (backend) | Launchpad solvency watcher | **Unset / anything but `1` = off.** On, it reads the sales and market books every minute and pages on a deficit, a fallen surplus or an unknown view (`backend/internal/launchpadwatch`). It does not start without `LAUNCHPAD_WATCH_WEBHOOK_URL`; a configuration it refuses logs `launchpad watcher not started` and `MembaLaunchpadWatcherDown` pages. |
| `LAUNCHPAD_WATCH_WEBHOOK_URL` | Fly secret | Launchpad watcher pages | A Discord webhook, or `https://api.telegram.org/bot<token>/sendMessage?chat_id=<id>`; the body carries both `content` and `text`. Reaches the pauser and the lead. |
| `LAUNCHPAD_WATCH_RPC_URL` | Fly (backend) | Launchpad watcher node | One node, identity-checked before every reading; default `https://rpc.mainnet.samourai.live`. Never a load-balanced pool. The chain is `GNO_CHAIN_ID`. |
| `LAUNCHPAD_WATCH_INJECT_BALANCE_OFFSET` | Fly (backend) | Launchpad watcher rehearsal | An integer added to every stable balance, refused unless `GNO_CHAIN_ID` is `onyx-1`. After a baseline run, a negative value pages `surplus_fell` on each leg at once; a leg whose real surplus is smaller than the offset's size also pages `deficit` on the next reading. |
| `LIGHTHOUSE_API_KEY` | Fly | IPFS gateway | |
| `MEMBA_CURATION_INBOX_KEY` | Fly secret | private curation inbox | 64 hex characters (32-byte AES-256 key) sealing message bodies at rest. **Unset = off**: `/api/curation/inbox` answers 503 before any auth. Two copies: this secret and the owner's password manager, saved there **before** the secret is set; a database copy is useless without the key, and losing both copies loses the stored messages. **Never replace it** — rows sealed under another key are served as `unreadable` and nothing re-seals them (`docs/SECRETS_ROTATION.md`). Each boot logs `curation inbox enabled` with the key fingerprint (`key_id`), never the key; a fingerprint that changes between boots is an accidental key change. Refuses to start while `MEMBA_ALLOW_UNSIGNED_AUTH` accepts unsigned logins; that check is at boot only and a session obtained unsigned stays valid 24 h, so after any period of unsigned logins wait 24 h or rotate `ED25519_SEED` before setting the key. Request order: 401 (session, which must be issued for `GNO_CHAIN_ID`), 400/413 (request), 429 (per-IP 30/min, per-wallet `MEMBA_CURATION_INBOX_RPM` default 30 and `MEMBA_CURATION_SEND_RPM` default 12) all come before the chain read; then 503 when no node gives an access answer from `GNO_CHAIN_ID` less than one minute old — realm not published, chain halt, every node behind, or a collection id the realm does not know (the realm aborts the query; an abort carries no chain id or block time, so it is read like an outage: every node is asked, one WARN `curation inbox unavailable`, 503) — and 403 when the chain says the wallet is neither the founder nor an unconflicted manager. Messages are kept 12 months: the backend deletes older ones at boot and then hourly, whether or not the key is set, in batches of 500, logging one INFO `curation inbox retention: deleted messages older than 12 months` with the `count` for each run that deleted any (a failed run: one WARN `curation inbox retention sweep failed`; the next run retries). The 12 months cover the live database only: a deleted message's sealed body stays in the Litestream WAL backups for up to 7 days (`retention: 168h`) and may remain in SQLite free pages (`secure_delete` is off). A thread holds at most 2,000 at a time (then 409). |
| `MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` | Fly (backend) | multisig — A3 enforcement | Server-side member-signature verification at `SignTransaction` (`backend/internal/auth/multisig_verify.go`). **Unset / `0` / `false` = log-only** (failures accepted, recorded on `memba_multisig_sig_verify_total{result="mismatch"}`); `1` / `true` = **enforce** (reject failures). Flip ONLY per the §2.1 procedure — flipping with a live reconstruction mismatch bricks all multisig signing. |
| `MEMBA_ALLOW_UNSIGNED_AUTH` | Fly (backend) | auth — A2 enforcement | Login policy for empty or invalid signatures and address-only logins (`backend/internal/auth/crypto.go allowUnsignedAuth()`). **Unset / `0` / `false` = enforce** (the only production value); `1` / `true` = accept-but-log, **dev only**: on Fly the backend refuses to start with it on (`productionConfigErrors`). |
| `VITE_ENABLE_TREASURY_SPEND` | Netlify (frontend) | funds — A1.a kill-switch | `false` (default) hides Propose-Spend, blocks `/treasury/propose`, and shows a fund-safety banner. Keep `false` until the on-chain banker (A1.c) lands. CI (`ci.yml` safety gate) blocks `true`. Flip procedure: §2.1. |
| `VITE_ENABLE_NFT`, `VITE_ENABLE_AGENT_CREDITS` | Netlify (frontend) | funds — A9 / A5.ui kill-switches | `false` (default). NFT custody + agent-credit deposits are fund-trapping until their realms are completed/redeployed. Same CI safety gate blocks `true`. |

> The three `VITE_ENABLE_*` flags above are **fund-safety kill-switches**: the CI safety gate in `.github/workflows/ci.yml` fails the build if any is set to `true` in `.env.example`. Flipping one ON is a deliberate, reviewed decision tied to a completed on-chain feature.

### 2.1 Security-flag flip procedures

**`MEMBA_ALLOW_UNSIGNED_AUTH` (A2 empty-signature policy).** Enforcement is the only production posture: on Fly the backend refuses to start when the variable is `1` / `true`, so there is no emergency re-open in production any more. If legitimate users cannot log in, roll back the frontend or backend change that broke signing; never set this variable on Fly (the deploy would not start). Verify after any auth change: a fresh login with a real signature succeeds and `auth_login` shows `result=signed`.

**Gno login challenges are single-use.** Each accepted login records its challenge nonce in `adena_used_nonces` (pruned hourly, kept 5 minutes past the 5-minute challenge expiry). A second submission of the same signed challenge, also after a restart, gets a message-less `PermissionDenied` (not `Unauthenticated`, which would sign the browser out) and logs `auth_login result=replay`. A refused signature does not use the nonce. The table is per database: do not scale the backend to a second machine before this store is shared, or one signed challenge gives one session per machine.

**`MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` → `1` (A3 enforce flip).** The verifier reconstructs each member's sign-bytes from the stored tx columns and rejects signatures that don't verify. Enforcing while the reconstruction diverges from what Adena actually signs would reject EVERY member signature (multisig bricked), so the flip is gated on two readouts that both come from **real signatures**:

1. **Deploy first, read the sweep.** Every boot runs a read-only retro-sweep (`SweepMultisigSigVerify`) that re-verifies ALL stored signatures and publishes `memba_multisig_sig_verify_sweep{result}` (gauge) plus a `multisig_sig_verify_sweep: done` log line with `ok/mismatch/legacy_shape/error` totals. (The sweep joins `signatures → transactions → multisigs`; nothing hard-deletes those rows today, but if that ever changes, orphaned signature rows would drop out of the totals silently.) `legacy_shape` rows predate the canonical stored shape (pre-W2.4) and are expected to be non-zero on prod; they do NOT block the flip. **`mismatch` must be 0** — any mismatch row is logged individually with `tx_id`, `signer`, and `signed_at`; investigate before proceeding (a recent `signed_at` means the live reconstruction still diverges).
2. **Watch the live counter.** `memba_multisig_sig_verify_total{result}` increments on every `SignTransaction`. Leave log-only mode running until real member signatures show `ok` climbing and `mismatch` staying flat (a handful of organic signs is enough — every one is a real Adena signature verifying against the reconstruction).
3. **Flip:** `flyctl secrets set MEMBA_ENFORCE_MULTISIG_SIG_VERIFY=1 -a memba-backend` (rolling restart). Verify: a fresh member sign succeeds; `multisig_sig_verify result=ok` continues; any `result=rejected` line is now an actual rejection — treat a burst of rejections as the rollback trigger.
4. **Rollback (multisig lockout):** `flyctl secrets unset MEMBA_ENFORCE_MULTISIG_SIG_VERIFY -a memba-backend` — unset **is** log-only (fail-open by design here, the opposite polarity of `MEMBA_ALLOW_UNSIGNED_AUTH`); signing recovers immediately while mismatches keep being logged for diagnosis.

The byte-parity evidence backing this flip lives in `backend/internal/auth/testdata/signbytes/` (real gnokey signatures over the frontend's exact stored shapes, incl. the `frontend_*_parity` vectors on chain id `test-13`) and `frontend/src/lib/multisigTx.golden.test.ts` (frontend builders pinned to those same vectors). Residual risk — Adena's own serializer differing from gnokey's — is exactly what the sweep + live counter measure on real rows.

**`VITE_ENABLE_TREASURY_SPEND` → `true`.** Do **not** flip until A1.c implements the on-chain banker treasury — until then a passing spend proposal cannot execute and funds sent to the DAO are irrecoverable. When ready: remove the flag from the `ci.yml` safety-gate list in the same PR, set it in Netlify, redeploy.

---

### 2.2 Block Party (arcade) — parked/enabled contract

| Var | Surface | Notes |
|-----|---------|-------|
| `BLOCKPARTY_ENABLED` | Fly | **Total kill switch.** Unset/`0` = the entire BP surface (all four RPCs, reads included) answers `Unimplemented`; nothing touches the chain or the DB. `1`/`true` = live. First response to any BP incident — no deploy needed. |
| `BLOCKPARTY_SEED_RPC_URL` | Fly | Seed node. Default (code): the gnoland-1 sentry `https://rpc.mainnet.samourai.live:443`. **Single node, no failover** — a wrong seed is permanent (`blockparty_challenges` is INSERT-OR-IGNORE), so seeding fails loud instead of substituting a chain. Override together with the chain id below. |
| `BLOCKPARTY_SEED_CHAIN_ID` | Fly | Identity the seed node must prove (default `gnoland-1`) — checked on `/status` `node_info.network` AND every `/block` header. Mismatch = clean error, no mint. |

Seed provenance chain: configured node → chain-identity check → first block with
`header.time >= 00:00Z` (binary search) → `SHA256(blockHash + "blockparty:" + date)`
→ immutable `blockparty_challenges` row. Public re-derivation:
`node scripts/verify-blockparty-seed.mjs` (defaults to the CANONICAL node —
backend-vs-script cross-node agreement is the verification point; see
`scripts/VERIFY_BLOCKPARTY.md`).

**Enable checklist** (revival): (1) purge rows from any earlier chain —
`DELETE FROM blockparty_challenges; DELETE FROM blockparty_scores; DELETE FROM blockparty_streaks;`
(no provenance column: stale-chain rows for a recent date would be served
verbatim and publicly fail verification on day one); (2) one
`fly secrets set BLOCKPARTY_SEED_RPC_URL=… BLOCKPARTY_SEED_CHAIN_ID=gnoland-1 BLOCKPARTY_ENABLED=1 -a memba-backend`
(one command = one restart); (3) probes — both gnoland-1 RPCs (`rpc.gno.land`, `rpc.mainnet.samourai.live`) report
`node_info.network == "gnoland-1"`; `GetDailyChallenge` returns `ready:true`
with height+hash; `verify-blockparty-seed.mjs` derives the identical
seed/height/hash; `GetDailyLeaderboard` answers (not `Unimplemented`);
(4) Netlify dashboard → `VITE_ENABLE_GAME=true` → redeploy (netlify.toml
deliberately carries no game flags).


## 3. Deploy and observability

### 3.1 Deploy pipeline

* **Backend**: merge builds the image; it does not deploy. A push to `main` touching `backend/**` runs `.github/workflows/deploy-backend.yml`: the `ci-backend` gate (build + race-test + govulncheck + lint), then GitHub Actions builds `backend/Dockerfile` and pushes it to `ghcr.io/samouraiworld/memba-backend`, tagged with the 7-character commit SHA (the same scheme as the older mirrored tags) and the full commit SHA. The pushed digest is in the run summary. **Fly deploy** = Actions > Deploy Backend > Run workflow with the digest from the build summary: it runs `flyctl deploy --image ghcr.io/samouraiworld/memba-backend@<digest>` (Fly builds nothing; `[deploy] strategy = "rolling"` per `fly.toml`).
* **Frontend**: production deploys are **Netlify-native** (Git integration; `netlify.toml` → `npm run build`, publish `frontend/dist` — this is what applies the SPA fallback and the CSP/security headers). A push to `main` touching `frontend/**` additionally triggers `.github/workflows/deploy-frontend.yml` as a **CI gate only** (typecheck + lint + safety-gate + build + test + bundle-size + `npm audit --omit=dev` — **no `|| true`**); its Actions deploy job (`nwtgck/actions-netlify`) was hard-disabled 2026-06-25 and **removed 2026-07-11** — it bypassed `netlify.toml`. Sentry source-map upload rides the Netlify production build via the Vite plugin when `SENTRY_AUTH_TOKEN` is set in the Netlify env (the plugin no-ops gracefully when unset).
* **Concurrency**: the Fly deploy job uses `cancel-in-progress: false` — a second dispatch waits rather than canceling an in-flight deploy mid-traffic-flip. GitHub keeps only the newest waiting dispatch: a third one cancels the second. Image builds have no concurrency group, so every backend commit gets its own image.
* **Dispatch rules**: the deploy runs from `main` only, and uses `backend/fly.toml` from main HEAD at dispatch time, also when an older digest is redeployed. The digest in the build summary is authoritative: re-running a build pushes a new digest under the same tags. Frontend build serialization is Netlify's own deploy queue.

### 3.2 SLO (operational definition of "broken")

| Signal | Target | Source |
|--------|--------|--------|
| Sentry error rate, rolling 5 min (frontend) | < 1 % | Sentry |
| `/health` HTTP 200 | > 99.5 % over 24 h | Fly health check (30 s interval) |
| Login flow (connect wallet → main app) | > 99 % | Sentry breadcrumbs (Phase 4 instrumentation) |
| Deploy MTTR (detection → rollback complete) | < 10 min | §4 below |

A breach pages zxxma (Slack webhook), triggers a change freeze, and requires a post-mortem in the private planning repo.

### 3.3 Observability

* **Sentry (frontend only)**: release tag `memba@<version>`; source maps ride the Netlify-native build when `SENTRY_AUTH_TOKEN` is set in the Netlify env — verify in the Sentry "Releases" tab. **The backend has no Sentry**: `sentry-go` is only an indirect dependency in `backend/go.mod`, no DSN is configured, and nothing in `backend/` calls it. Backend errors and panics go to `flyctl logs -a memba-backend` and the Prometheus `code="panic"` counter (§3.4).
* **govulncheck cron**: `govulncheck.yml` runs every Monday 08:00 UTC. Pin: `golang.org/x/vuln/cmd/govulncheck@v1.3.0`. Failure → manual triage (no auto-issue today; planned for Phase 4).
* **Fly metrics**: `flyctl metrics` for memory / cpu / requests; volume usage via `flyctl volumes status memba_data`.

### 3.4 Prometheus `/metrics` — signals & alert thresholds

The backend exposes Prometheus metrics at `GET /metrics`, **bearer-gated** by
`METRICS_BEARER` (a scrape must send `Authorization: Bearer <token>`; the token is
the raw secret value with no `Bearer ` prefix). When unset the endpoint fails
closed in prod (503 on Fly) and serves unauthenticated only off-Fly (dev) — keep
`METRICS_BEARER` set in prod (U-2). Quick check:

```sh
curl -s -o /dev/null -w "%{http_code}\n" https://memba-backend.fly.dev/metrics                       # 401 (gated)
curl -s -H "Authorization: Bearer $METRICS_BEARER" https://memba-backend.fly.dev/metrics | grep memba_
```

All metrics are prefixed `memba_`. Thresholds below are starting points — tune to
observed baselines and route to Slack `#memba-alerts`. `rate()`/`increase()` use a
5-minute window unless noted.

> **These thresholds are now EXECUTABLE.** The tables below are the narrative and
> the action text; the machine-readable rules live at
> [`backend/internal/metrics/rules/memba.rules.yml`](../backend/internal/metrics/rules/memba.rules.yml)
> and are embedded into the backend binary (`metrics.AlertRulesYAML`), so the rules
> that were validated in CI and the rules that get deployed are the same bytes.
> `backend/internal/metrics/rules_test.go` binds them to reality in both
> directions: no rule may name a metric this backend does not declare, and no
> declared metric may ship without either a rule or a written waiver.
>
> **Still owner-side to arm them:** a scraper pointed at `GET /metrics` with the
> `METRICS_BEARER` token, and an Alertmanager route to `#memba-alerts`. Until that
> exists the rules are correct and inert. To deploy:
>
> ```sh
> scp backend/internal/metrics/rules/memba.rules.yml root@<vps>:/etc/prometheus/rules/
> promtool check rules /etc/prometheus/rules/memba.rules.yml   # validate before reload
> ```
>
> ⚠️ Two multisig signals read `0` both when healthy and when nothing has been
> measured (they are `*Vec` metrics — a label has no series until first observed).
> Gate the `MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` flip on the recording rule
> `memba:multisig_verify_ok:increase1h > 0` **as well as** mismatch being zero, so
> "clean" means the path actually ran.

**RPC & saturation** (W6.5 PR2)

| Signal | Alert when | Means / action |
|--------|-----------|----------------|
| `histogram_quantile(0.99, sum by (le,procedure) (rate(memba_rpc_duration_seconds_bucket[5m])))` | p99 > 1s for a procedure, 5 min | A specific RPC is slow — check its handler + DB contention below. |
| `sum by (code) (rate(memba_rpc_duration_seconds_count{code!="ok"}[5m])) / sum(rate(memba_rpc_duration_seconds_count[5m]))` | error ratio > 5%, 5 min | RPC error surge; break down by `code` (`internal`/`unauthenticated`/`panic`). Any `code="panic"` > 0 pages immediately (a handler is panicking — check `flyctl logs -a memba-backend`; the backend has no Sentry). |
| `memba_rpc_in_flight` | > 20 sustained 2 min (tune to traffic) | Requests are piling up — usually the single-writer DB lock (see below). A histogram only records *after* completion, so this is the leading indicator of a wedge. |

**DB connection pool** (W6.5 PR2) — SQLite runs `MaxOpenConns(1)`, so the pool is the single-writer bottleneck.

| Signal | Alert when | Means / action |
|--------|-----------|----------------|
| `rate(memba_db_wait_duration_seconds_total[5m])` | > 0.5 sustained 5 min | Fraction of wall-clock time RPCs spend blocked on the DB lock (1.0 = fully saturated). The **primary** DB-saturation signal. Check for a long-running write / migration / indexer contention. |
| `rate(memba_db_wait_count_total[5m])` | climbing with the above | Number of goroutines queuing for a connection — corroborates saturation. |
| `memba_db_connections_in_use` | pinned at 1 while `wait` climbs | The single writer is held; pair with `memba_rpc_in_flight`. |

> These two are **counters** (`_total`); always wrap in `rate()`/`increase()`. They reset to 0 on each Fly redeploy — `rate()` is counter-reset-aware, a raw gauge read is not.

**Indexer** (Wave 1; per-indexer labels since the sapphire cutover)

The three gauges carry an `indexer` label (`nft` | `feed`) — alert **per label**,
never on the unlabeled family: the live indexer would otherwise mask the stalled
one, which is how this class went silent twice. Post-cutover, `feed` is the live
production path; `nft` reads 0 until the NFT tailer is re-enabled (commerce
ceremony). The feed tailer also logs a `feed tailer: progress` heartbeat every
5 min — its **absence** in Fly logs is the log-side stall signal.

| Signal | Alert when | Means / action |
|--------|-----------|----------------|
| `memba_indexer_lag_blocks{indexer="feed"}` | > 30 for 2 min | Feed tailer falling behind the tip — check RPC health / tailer logs. |
| `increase(memba_indexer_last_block{indexer="feed"}[10m])` | == 0 while the matching `memba_indexer_chain_head` rises | Tailer **frozen** (the ~150k-block silent stall class). Restart / investigate. |
| same two, `{indexer="nft"}` | (arm when the NFT tailer is re-enabled) | Same semantics for the NFT money path. |
| `increase(memba_nft_event_dropped_total[1h])` | > 0 | On-chain event-schema drift — a Sale/mint was skipped as malformed; inspect the dropped `event` label + logs. |

**Auth & abuse** (Wave 0/1)

| Signal | Alert when | Means / action |
|--------|-----------|----------------|
| `rate(memba_auth_login_total{result="signed"}[1h]) / rate(memba_auth_login_total[1h])` | signed-login ratio — watch (not page) | The gate signal before the A3 enforce flip (§2.1). Exact match — `=~"signed"` would also count `signed_invalid` / `signed_invalid_rejected` and inflate the ratio. A rise of `result="replay"` means signed logins are being resubmitted. |
| `memba_multisig_sig_verify_sweep{result="mismatch"}` | > 0 on recent rows | Blocks the `MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` flip (U-3). `legacy_shape` is expected for old rows; `mismatch` on recent rows is the blocker. |
| `rate(memba_quest_rate_limit_exceeded_total[15m])` | spike vs baseline | Quest farming/sybil pressure — a wallet or cohort hitting quota in lockstep. |

---

## 4. Rollback playbooks

### 4.1 Backend rollback

Memba runs **rolling** deploys (`fly.toml` `[deploy] strategy = "rolling"`) because the single shared-cpu-1x machine has a persistent volume — bluegreen is unsupported under those constraints. Expect ≤ 30 s of restart downtime per deploy.

**Rollback** = redeploy an older image by digest. flyctl has no `releases rollback` command.

1. Find the last good image:

   ```bash
   flyctl releases --image -a memba-backend   # the 25 latest releases with their image reference
   ```

   Releases deployed by dispatch show `ghcr.io/samouraiworld/memba-backend@sha256:...`. Older releases show a Fly registry reference (`registry.fly.io/memba-backend:deployment-...`) that does not name the commit: find the commit on `main` from the release date (`git log --first-parent origin/main -- backend`). Its GHCR copy, if any, is tagged with the 7-character commit SHA:

   ```bash
   docker buildx imagetools inspect ghcr.io/samouraiworld/memba-backend:<short-sha> | grep '^Digest:'
   ```

   The old mirror was best-effort, so that tag can be missing. Then, while Fly still keeps the image, an operator with Fly access redeploys the Fly reference itself from `backend/`: `flyctl deploy --image registry.fly.io/memba-backend:deployment-... -a memba-backend`.

2. Actions > Deploy Backend > Run workflow with that digest.

**`fly.toml` skew.** The dispatch always deploys `backend/fly.toml` from main HEAD, not the `fly.toml` of the image's commit. Check `git diff <short-sha> origin/main -- backend/fly.toml` first. If `[env]` or mounts changed in a way the old binary cannot handle, an operator with Fly access deploys from a checkout of that commit instead: `cd backend && flyctl deploy --image ghcr.io/samouraiworld/memba-backend@<digest> -a memba-backend`.

**Database: migrations are forward-only.** `backend/internal/db/db.go` applies each `migrations/*.sql` once and has no down step. An older binary keeps running on the newer schema. Before rolling back past a release that added a migration, check that the old code works with the new tables and columns; otherwise restore a volume snapshot (§4.3).

**MTTR target**: < 5 min from incident detection to traffic restoration.

### 4.2 Frontend rollback

Netlify retains every deploy. Two options:

* Netlify UI → site → Deploys → previous deploy → **Publish deploy**.
* CLI: `netlify api restoreSiteDeploy --data='{"site_id":"<id>","deploy_id":"<id>"}'`.

**MTTR target**: < 2 min.

### 4.3 Volume snapshot restore

SQLite at `/data/memba.db`. Snapshots are retained per `fly volumes update memba_data --snapshot-retention 5` (one-time setup; verify with `fly volumes snapshots list memba_data`).

Restore procedure:

```bash
fly volumes snapshots list memba_data
# Pick a snapshot ID, create a new volume from it:
fly volumes create memba_data_restored --snapshot-id <id> --region cdg --size 1
# Stop machine, swap mount, start
fly machine stop <machine-id> -a memba-backend
fly machine update <machine-id> --mount memba_data_restored:/data -a memba-backend
fly machine start <machine-id> -a memba-backend
```

**MTTR target**: < 10 min.

### 4.4 Database corruption (no recent snapshot)

Memba's SQLite is not the source of truth for user-visible state — DAOs, multisigs, tokens all live on-chain. The backend DB stores: profile preferences, multisig coordination metadata, quest progress, analyst cache, oauth scratch state. Worst-case loss is degraded UX, not lost user funds.

**Automatic first line of defense (start.sh):** every boot runs `memba integrity-check` (`PRAGMA integrity_check`) against `/data/memba.db` before Litestream starts. A corrupt file is quarantined as `/data/memba.db.corrupt-<ts>` (plus its `-wal`/`-shm`) and the DB is restored from the Litestream S3 replica automatically. If that restore FAILS the machine exits loudly on purpose — a fresh empty DB would present as total data loss. Recovery order in that case: (1) manual Litestream restore per §4.7, (2) volume snapshot per §4.3, (3) clean start below. The quarantined file stays on the volume for forensics — delete it once resolved.

> **W2.3 note:** the old same-volume `VACUUM INTO` backups (`/data/backups/`, daily) are RETIRED — they couldn't survive the failure mode that actually happened (volume loss) and raced Litestream for I/O. Any `/data/backups/` files still on the volume are pre-retirement leftovers; the S3 replica is the single backup mechanism. Machines deployed before the retirement may still carry them — usable in a pinch, but never fresher than their file date.

If a snapshot restore isn't possible, drop the bad DB and the app starts clean on next deploy:

```bash
fly ssh console -a memba-backend
# Inside the machine:
rm /data/memba.db /data/memba.db-wal /data/memba.db-shm
exit
fly machine restart <machine-id> -a memba-backend
```

Users will be logged out (their auth tokens are in localStorage, but the server's nonce-tracker is also wiped — replay protection re-initialises cleanly).

### 4.5 Full v7.1 rollback (worst case)

1. `git revert` the release commit; re-tag the previous good as `v7.1.0-rollback`.
2. Fly rollback via §4.1 (dispatch an older GHCR digest).
3. Netlify rollback via §4.2 previous deploy.
4. File post-mortem at the internal planning archive (private).

### 4.6 Realm incidents (exploit / abuse on a deployed realm)

> **Realm deploys are irreversible.** A Gno realm cannot be patched in place: there is no `git revert` for on-chain code. The two levers are **pause** (stop the bleeding) and **repoint** (deploy a fixed realm at a new path and point the app at it). Plan for both *before* an incident.

**Decision tree.**
1. **Detect** — exploit report, abnormal `bank/balances` on a realm address, abuse spike, or a failing live ACL probe (§7).
2. **Decide to pause** — the operator (zxxma) decides; no quorum needed to *propose*, but the pause TX is admin-gated (below). When in doubt, pause: pausing only blocks *new* state-mutating user ops — users can still reclaim their own funds (see the per-realm exemptions).
3. **Pause** — sign + broadcast the realm's pause entrypoint from the **admin multisig** `g1x7k4628w93a7wzdhqc06atzx0v50rnshweuxu0` (samcrew-core-test1):
   * `agent_registry.Pause` / `nft_market.Pause` (admin-only);
   * `memba_dao_channels_v2.PauseRealm` (owner = the same multisig at deploy).
   * **Pause is not a full stop by design** — fund-exit/unwind ops stay open: `agent_registry.RefundCredits`; `nft_market.DelistNFT` / `CancelOffer` / `ClaimExpiredOffer` / `ClaimPurchaseTimeout`; channels_v2 owner governance. This is deliberate (users must always recover escrow); see each realm's pause-policy header.
4. **Comms** — pin in `#memba` Discord + the status surface: which realm, what's paused, what users can still do (withdraw/refund), ETA. Notify DAO founders for any `memba_dao*` realm.
5. **Fix + repoint (rollback)** — patch the realm source in **`samcrew-deployer`** (the canonical realm source), deploy the fixed realm at a **new path** (e.g. `_v3`), then **repoint the frontend config atomically in one release** (the `NETWORKS`/realm-path constants). The old realm stays paused/deprecated. *Repoint is the realm rollback* — there is nothing to roll back on-chain.

**Discord realm activity.** The same channel also receives confirmed calls, package changes and emitted events across `gno.land/r/samcrew/*` when `MEMBA_ACTIVITY_WATCH_ENABLED=1`. It has a separate durable cursor/outbox and daily heartbeat; see [DISCORD_WATCHER.md](DISCORD_WATCHER.md) for coverage, adding realms and recovery.

**Launchpad watcher page.** The page names the chain, height, realm, rule, the full reading, the previous surplus and the node. `deficit` (balance below owed on two stable readings) and `surplus_fell` (coins owed to no one were spent) mean pause now: the pauser calls `config/v1.Pause` with the lane the page names (`fairsale` for sales, `nft_market` for the market). Pausing stops inflows only; every exit keeps working. `view` means the watcher read books it was not written for: check the deploy and `LAUNCHPAD_WATCH_RPC_URL` before acting. A reading that never holds still, comes from another chain, or comes from a node that is catching up or whose height has stopped only logs, and after 15 minutes `MembaLaunchpadBooksUnread` warns. `MembaLaunchpadWatcherDown` means the watcher is on (`LAUNCHPAD_WATCH_ENABLED=1`) but never started: the boot log line `launchpad watcher not started` gives the reason; fix that setting, redeploy and look for `launchpad watcher started`. An undelivered page is sent again on the next reading.

**A5 — agent_registry redeploy runbook (the canonical repoint pattern).**
1. **Preconditions:** assert the old realm's bank balance == 0 and the credits ledger is empty (live-verified empty on 2026-06-10: `bank/balances/g18q5we4jm88qvggp4rmpnf63h2kvuytadggxuwr`). If non-zero at execution time, publish a refund window first (note: `RefundCredits`' send path is blocked on test12 by `restricted_denoms=["ugnot"]`, so a non-zero balance needs manual/admin handling).
2. **Deploy** the hardened `agent_registry` via `samcrew-deployer`.
3. **Repoint** the frontend realm path atomically in the same release.
4. **Verify** the new path with the live ACL/state probes (§7); record the deploy in `realm-versions.json` (G5 format: full txHash + deployer commit SHA).
5. **Rollback** = repoint config back to the old path.

### 4.7 Litestream restore drill (RPO/RTO) — W2.3

**What protects what.** Litestream streams WAL segments to the S3 replica continuously (default sync interval 1s) and takes a full snapshot every 24h, retaining 168h (7 days). This is the ONLY backup mechanism (§4.4 note): it survives volume loss (§reference: the 2026-06 volume-on-unreachable-host incident), machine loss, and region loss — anything short of losing the S3 bucket itself.

**Measured RPO & restore duration (first isolated drill: 2026-12-15, generation `200ea86a6b93f948`, read-only into `/tmp` without restarting prod):**

| Scenario | RPO (data loss) | RTO (time to serving) |
|---|---|---|
| Corrupt DB, machine alive (automatic, §4.4) | **<= 12 s measured** (`litestream generations` lag `-12s`; restored `feed_indexer_state` @ block `2301409` within seconds of drill start) | **216 s (3 min 36 s) measured restore** (snapshot `213583` + 965 WALs) + ~4 s observed boot = **~220 s estimated time to serving** (within `fly.toml` `wait_timeout = 5m`) |
| Volume lost, new machine | **<= 12 s** (same S3 replica) | volume create + deploy (~3 min) + `216 s` measured restore ≈ **~7 min estimated** |
| S3 replica lost | everything since… nothing else exists | n/a — this is the disaster to avoid; consider bucket versioning/replication |

**Manual restore procedure (staging drill = same steps against a scratch app):**

```bash
# 0. Secrets needed (Fly secrets on memba-backend): AWS_ACCESS_KEY_ID,
#    AWS_SECRET_ACCESS_KEY, AWS_ENDPOINT_URL_S3, AWS_REGION, BUCKET_NAME.
# 1. Inspect what the replica has (generations, snapshot + WAL ages → your RPO):
fly ssh console -a memba-backend
litestream generations -config /etc/litestream.yml /data/memba.db
litestream snapshots  -config /etc/litestream.yml /data/memba.db

# 2. Restore to a scratch path and sanity-check it (NEVER straight over prod).
#    NOTE: the runtime image has NO sqlite3 CLI (that's why the integrity gate
#    lives in the app binary) — row-level inspection must happen off-box.
litestream restore -config /etc/litestream.yml -o /tmp/restored.db /data/memba.db
DB_PATH=/tmp/restored.db /app/memba integrity-check
# Optional row-level check (off-box): restore to your laptop with the same
# litestream command + S3 creds, then: sqlite3 restored.db \
#   "SELECT COUNT(*) FROM transactions; SELECT COUNT(*) FROM multisigs;"

# 3. Swap it in (machine restart re-runs the boot integrity gate):
mv /tmp/restored.db /data/memba.db && rm -f /data/memba.db-wal /data/memba.db-shm
exit
fly machine restart <machine-id> -a memba-backend
fly logs -a memba-backend | grep "integrity check"   # expect "Database passes integrity check"
```

**Drill checklist (run once per quarter, ~20 min, staging or a scratch Fly app):**
1. Record the timestamps: drill start, restore complete, app healthy (`/health` 200).
2. `litestream snapshots` age at drill time → measured RPO headroom.
3. Restore + boot per the steps above → measured RTO.
4. Write both numbers into this table (replace the MEASURE placeholders).
5. Verify one known row survived (e.g. a recent transaction's final_hash).

> **The live drill itself is an ops exercise** — it needs Fly + S3 access and a
> human watching; it is deliberately NOT automated. First drill: owner zxxma.

---

## 5. Change freeze windows

Per the v7.1 plan §9.0 / §10.1:

* 24 h before/after a **v7.1.0 (or future major) release tag**.

During a freeze: only hotfix branches accepted to `main`. Document the freeze period at the top of `#memba` Discord and as a pinned PR comment.

---

## 6. On-call (single-operator project)

Until a secondary owner is recruited (v7.1 plan §1.8 / R-12):

* **No merges Friday 15:00 local → Monday 09:00 local** for risky phases (Phase 0, Phase 2 cutover, release windows). Dependency-only PRs may merge with explicit operator review.
* Alerts route to Slack `#memba-alerts`. zxxma is the on-call.
* Backup contact for production incidents: TBD (Phase 1 follow-up).

---

## 7. Useful commands

```bash
# Live chain probes (used in Phase 0/1 acceptance + every release).
# Always identity-check alongside liveness: .result.node_info.network must be
# the chain you think you are probing (DNS + HTTP 200 are both false positives).
# Mainnet (gnoland-1): the official node and the Samouraï fallback.
curl -s https://rpc.gno.land/status | jq '{net:.result.node_info.network,h:.result.sync_info.latest_block_height}'
curl -s https://rpc.mainnet.samourai.live/status | jq '{net:.result.node_info.network,h:.result.sync_info.latest_block_height}'

# Transfer-lock probe (`[]` = ugnot transferable on mainnet)
gnokey query params/bank:p:restricted_denoms -remote https://rpc.gno.land:443

# Block Party seed cross-check (canonical node vs the sentry the backend uses;
# identical seed/height/hash on both = the public verification claim holds)
node scripts/verify-blockparty-seed.mjs
node scripts/verify-blockparty-seed.mjs --rpc https://rpc.mainnet.samourai.live:443

# Backend
cd backend && go install golang.org/x/vuln/cmd/govulncheck@v1.3.0 && govulncheck ./...
cd backend && go test -race ./...

# Frontend
cd frontend && npm audit --audit-level=high --omit=dev
cd frontend && npm ls @clerk/shared dompurify

# Fly
flyctl releases --image -a memba-backend
flyctl logs -a memba-backend --since 30m
fly volumes snapshots list memba_data
fly machine list -a memba-backend
```
