# Changelog

All notable changes to Memba are documented here.

<!--
PARSE CONTRACT (W6.1): the /changelogs page is generated from this file at
build time (frontend/src/lib/changelog.ts — parser unit tests run against
THIS file, so breaking the format fails CI). New entries use:

  ## [vX.Y.Z] — YYYY-MM-DD
  <!- categories: memba, network, gno-core ->   (optional HTML comment, default memba)
  ### Workstream title (#PRs, date)             (section titles become the page digest)
  - detail bullets

Keep `## ` for release blocks only; historical heading variants below are
grandfathered (the parser tolerates them — don't add new ones).
-->

Full changelogs are split by version range for easier navigation:

## [Unreleased]

### Validator signing history and private Notes bundle checks (2026-12-29)

- Validator polls discard late responses from a previous fork, refresh the window across missing tip hashes and retry a tip that disagrees with `/status`. Profiles show 0% when a validator missed every sampled block and omit the sign rate when the sample is unavailable.
- Vite checks Rollup module IDs to keep private Notes and `@noble/post-quantum` out of public builds and confined to the lazy private chunk in encrypted builds. The check no longer depends on library error text.
### Gno v1.10.0 (2026-12-29)

- The backend SDK, Docker image’s `gnokey` and both template CI lanes now use Gno `v1.10.0` (`0b32dcfaf7`), the same commit as Onyx’s `v1.10.0-rc.1`.
### Review follow-ups: startup order, focus restore, API URL, IdP test (2026-12-23)

- The backend runs its production configuration checks before it opens or migrates the database: a startup they refuse (for example `MEMBA_ENV=production` without `ED25519_SEED`) no longer creates or migrates the database file.
- The realm usage drawer no longer gives the focus back to its opener when its Memba OS window went to the background during the close animation, so closing it no longer raises that window again.
- A trailing `/` in `VITE_API_URL` is dropped, as the feed-og edge function already does, so API paths never get a double slash.
- Fixed a flaky micro-IdP test (`TestStartRefusesChains`): its invalid-checksum address was valid one time in 32.

### Self-hosted deployment follow-ups (2026-12-23)

- `deploy/selfhost/env/side-effects-off.env` pins `NFT_INDEXER_DISABLED=1` for staging and the rehearsal boot, so no secret file can turn the NFT indexer on, and its comment no longer calls staging loopback-only (it is public on `api.staging.memba.club`).
- `restore.sh` removes the temporary DB and its sidecars when a restore fails or is stopped by Ctrl-C, SIGTERM or SIGHUP (after stopping its named restore container), and links the restored DB with `ln -T`, so it fails instead of linking into a directory that appeared at the output path.
- `restore.sh --list`, and the generation list before a restore or in the smoke test, now exit 1 when Litestream cannot read the bucket (AccessDenied, a wrong endpoint or another S3 error). Litestream 0.3.13 only logs that error and exits 0, so a denied key used to look like an empty bucket. The list is still printed line by line as it comes. `restore.sh` refuses an image whose Litestream is not v0.3.13, the version this check was tested against.
- `setup-volume.sh` writes the `/etc/fstab.pre-memba` backup before its last "fstab unchanged" check, so only the rename is left after that check, and drops a backup it made if that copy or that check finds fstab changed during the run.

### Multisig members can sign contract calls again (2026-12-24)

- The transaction page reads the canonical `/vm.m_call` message that Memba itself stores for a multisig contract call. It was treated as an unknown type, so Sign, Broadcast and the pasted-signature form stayed disabled for every contract call; transfers were not affected. The page and the review card now show the package, function, each argument, coins sent and the storage deposit cap. The signed payload is unchanged.
- The tests now use the payload `buildCanonicalProposePayload` produces instead of a shape no proposal is stored in. Any other type, `/vm.m_run` included, stays unsignable.

### Litestream signs for the bucket's region (2026-12-22)

- `backend/litestream.yml` sets `region: $AWS_REGION` on the S3 replica. With a custom endpoint and no region, Litestream 0.3.13 signs every request for `us-east-1` and ignores `AWS_REGION`; a store that checks the region (Scaleway `fr-par`) refuses that signature. Fly Tigris keeps working with its `AWS_REGION=auto`. When `AWS_REGION` is unset, Litestream still falls back to `us-east-1`, as before.

### Validator block signatures load again (2026-12-24)

- The Validators app reads a block's hash from `block_meta.block_id.hash`, where the node returns it. It looked for a top-level `block_id` that `/block` does not send, so every block was discarded: the app always said signatures could not be read, and fetched the whole window again on each poll. The signer cache now works as designed.

### Frontend security floor (parse5) and dependency updates (2026-12-22)

- Added `"parse5": ">=8.1.1 <9"` to `frontend/package.json` `overrides` (resolving `jsdom` -> `parse5@8.1.1`) to clear high advisory `GHSA-wp8c-jm64-5g84` in the dev/test tree and unblock CI `audit:ci:dev`, and switched the 24,001-node fixture in `commentAnchor.test.ts` from `innerHTML` to DOM `appendChild` to avoid a quadratic jsdom/`parse5@8.1.1` parse slowdown.
- Batched frontend dependency updates: `@tanstack/react-query` (`5.108.9`), `@tanstack/react-query-persist-client` (`5.108.9`), `@tanstack/query-sync-storage-persister` (`5.108.9`), `@sentry/react` (`10.78.2`), `typescript-eslint` (`8.77.0`), `@playwright/test` (`1.66.1`), `@types/react` (`19.3.4`), and `fast-check` (`4.11.1`).

### Private Notes bundle gate survives library updates (2026-12-24)

- The gate looked for `sampleCBD`, an internal function name of `@noble/post-quantum` that 0.8.0 removed, so the dependency update failed CI while the bundle was correct. It now looks for Memba's own key derivation label and the `ML-KEM.` prefix of the library's errors. Checked on real flag-off and flag-on builds with 0.7.1 and 0.8.0.

### Frontend accepts the new API host api.memba.club (2026-12-21)

- Both CSP `connect-src` lists (`netlify.toml` and `frontend/index.html`) allow `https://api.memba.club` next to `https://memba-backend.fly.dev`. The Fly host stays until it is retired, so the CSP never blocks the switch to the new host or a rollback to Fly. Production still calls the Fly host: the Netlify site sets `VITE_API_URL` for every deploy context, and a build without it keeps the Fly fallback.
- The feed-og edge function reads the backend from the site's `VITE_API_URL` and keeps the Fly host when it is unset or not a plain https URL.

### Backend production mode off Fly (2026-12-21)

- `MEMBA_ENV=production` turns on the production startup checks (ED25519_SEED required, unsigned logins refused, no local login domain, strict IdP config) and the fail-closed `/metrics` rule on any host, as `FLY_APP_NAME` already does on Fly. `FLY_APP_NAME` alone keeps its behavior; any `MEMBA_ENV` value other than `production` or `development` stops startup.
- The `.fly.dev` API host and the implicit proxy-header trust stay tied to `FLY_APP_NAME`: off Fly, proxy trust needs `TRUSTED_PROXY` (warned about when unset).
- `MEMBA_API_HOSTS` (comma list) names the API hosts the IdP issuer must not share, next to the Fly host, CORS origins and login domains. Required in production off Fly once the IdP is on.
- New read-only `memba db-stats` subcommand: row count per table and the feed cursor as one JSON line, a coarse data fingerprint for restores and host moves (bounded to 60 s).

### Self-hosted backend deployment files (2026-12-21)

- Add `deploy/selfhost/`: a Docker Compose file for the backend (`memba`, plus `memba-staging` and a `memba-rehearsal` boot behind profiles), pinned by image digest, non-root, read-only root filesystem, no capabilities, CPU, memory and PID limits, loopback-only ports, 60 s stop grace for the Litestream final sync.
- Container values come only from raw env files: committed non-secret values from `fly.toml`, a secret file per environment kept on the host (names in `secrets/*.env.example`), and a file loaded last that turns every chain write and webhook off for staging and rehearsal.
- Add nginx vhosts for `api.memba.club`, the IdP hosts and the staging API (both client IP headers overwritten, `/metrics` closed), `setup-volume.sh` (size-capped ext4 loop volume that Docker waits for) and `restore.sh` (read-only Litestream restore with integrity check and `db-stats`, generation list, backup smoke test).

### Backend image built by GitHub Actions; Fly deploy by digest (2026-12-21)

- A merge to `main` touching `backend/` now builds the backend image in GitHub Actions and pushes it to `ghcr.io/samouraiworld/memba-backend` (tags: 7-character and full commit SHA), with the digest in the run summary. It no longer deploys Fly.
- Fly deploys only on demand: Actions > Deploy Backend > Run workflow with a `sha256:` digest, which runs `flyctl deploy --image` on that exact GHCR image. The Fly-to-GHCR mirror step is removed.

### Frontend bundle chunking for TanStack Query (2026-12-18)

- Split `@tanstack/*` into a dedicated `vendor-query` Rollup chunk in `frontend/vite.config.ts` so TanStack Query caches independently from the main entry chunk and restores headroom below the 600 KB CI budget.

### Usage page follow-ups (2026-12-21)

- The realm drawer in a background Memba OS window is no longer modal, ignores Escape and does not take the focus, so it no longer blocks the shell shortcuts (⌘K, ⌥W) nor raises its window. Outside Memba OS nothing changes.
- A route change to another realm during the drawer's close animation no longer closes the newly opened drawer.
- The series covers the window `[from, to)`: no bar for the bucket that starts at the window end. In the rolling 24-hour window, the first and last hours share an hour label, so those two labels also show the day. A series point whose bucket does not parse is dropped.
- A failure rate outside 0..1 is shown clamped to 0% or 100%, never as a negative percent.
- When error kinds have a shorter retention than the period, an empty list says no failed calls since the retention start, instead of none in the whole period.

### Usage page: chain and realm activity (2026-12-14)

- New page `/:network/usage`, in the sidebar under Explore (and under Network in the professional sidebar) and as its own Usage app in Memba OS (`/os/usage`), showing chain and realm activity counted by gnomonitoring: transactions, failure rate, gas, fees, storage growth and active realms over 24 hours, 7 days or 30 days.
- Top realms table sortable by calls, failures, callers, gas, fees and storage; a realm drawer with a per-hour or per-day chart, top functions and top error kinds; the list of new packages with their status.
- Reads the public gnomonitoring realm usage API from the browser (`/api/realms/summary`, `top`, `realm`, `packages`) with a long cache and no polling. Partial coverage shows the date the data starts instead of zeros; estimated gas and missing failure rates are labelled; a network the server does not count shows a "not available" state; a busy server or an unexpected answer offers a retry; a period beyond the server's retention offers the next shorter one.

### Workspace security floor for Vite (2026-12-17)

- Raised the pnpm workspace `vite` security override floor to `>=8.3.7` and re-resolved `pnpm-lock.yaml` to clear `GHSA-p4f5-76q4-ffq7` (`packages/gno-rpc` dev dependency via `vitest`).

### Backend SQLite recovery and security updates (2026-12-14)

- Startup quarantines corrupt SQLite files and atomically promotes a replica only after checking its integrity and core tables. An empty first boot requires explicit opt-in and a successful replica lookup. After quarantine, every retry requires a valid replica.
- The backend and both build stages now use Go 1.26.12 for GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7039 and GO-2026-7037. Upgraded to `golang.org/x/net@v0.64.0` and `github.com/klauspost/compress@v1.20.2` (GHSA-fpmh-frq8-7rj8).
### gno v1.9.0 semantics readiness (2026-12-14)
- Added user-friendly error translations for governance account and session key freezes (`auth:p:frozen_addrs`, gnolang/gno#6520).
- Added regression tests separating Memba's 7-key native multisig product cap from gno v1.9.0's upstream key-bound headroom (#6602) and guarding Memba Gno templates against builtin/`cur` declaration rebinding (#6208).

### Gno v1.9.0 (2026-12-15)

- Both template CI lanes pin Gno `v1.9.0` (`fc88fda087bf7cc548bf725bde006feff7643ce9`), the release that `onyx-1` resumed on at block 1861503 and `gnoland-1` resumed on at block 2300803. The backend SDK and the Docker image’s `gnokey` use the same release.
- Generated agent realms use `capability` as a loop variable to avoid shadowing the `cap` built-in (gnolang/gno#6208).
### Ecosystem architecture maps pipeline (2026-12-14)
- Added a deterministic, offline-reproducible ecosystem architecture map generator (`scripts/build-ecosystem-map.mjs`) backed by a SHA-pinned public snapshot (`docs/ecosystem/sources.snapshot.json`) centered on `gnolang/gno` (`gnovm`, `tm2`, `gno.land`, `examples`, `contribs`) and the 60 public repositories from GnoLove's Dev Report catalogue, alongside a secondary Memba OS internals map.
- Enforced positive public-allowlist filtering prior to ingestion, strict HTML escaping plus DOMPurify sanitization on all generated standalone maps (`frontend/public/maps/*.html`), zero third-party network requests (opaque-origin iframe safe), and preserved Apache-2.0 notices for the pinned Archify v3.3.5 schema (`docs/ecosystem/THIRD_PARTY_NOTICES.md`).
### Ecosystem architecture maps & Memba OS Ecosystem app (2026-12-14)
- Added a deterministic, offline-reproducible ecosystem architecture map generator (`scripts/build-ecosystem-map.mjs`) backed by a SHA-pinned public snapshot (`docs/ecosystem/sources.snapshot.json`) centered on `gnolang/gno` (`gnovm`, `tm2`, `gno.land`, `examples`, `contribs`) and the 60 public repositories from GnoLove's Dev Report catalogue, alongside a secondary Memba Platform internals map.
- Enforced positive public-allowlist filtering prior to ingestion, strict HTML escaping plus DOMPurify sanitization, CSP-safe externalized standalone assets (`frontend/public/maps/ecosystem-map.{css,js}`), Workbox `navigateFallbackDenylist` exclusion for `/maps/`, zero third-party network requests, and Apache-2.0 notices for the pinned Archify v3.3.5 schema (`docs/ecosystem/THIRD_PARTY_NOTICES.md`).
- Added the native Memba OS `Ecosystem` app (`/os/ecosystem`) styled in Aqua Glass (Light & Dark themes) with an interactive pan/zoom blueprint canvas, directed dependency highlighting, Memba Platform view, searchable directory, and component inspector.
### Security: Adena login hardening (2026-12-14)
- A signed login challenge now gives exactly one session. The used nonce is stored in the database (`adena_used_nonces`, migration 044) instead of process memory, so a replay is refused also after a restart, and two concurrent submissions yield one session. The nonce is recorded only after the signature verifies: a forged signature cannot use up a user's real login. Expired rows are pruned hourly.
- The memo the user signs in Adena now names the site: `Login to memba.club | nonce: …` instead of `Login to Memba Multisig Service | nonce: …`. The sign-in window shows the same text, so a user on another site can spot the mismatch with the address bar. The domain is a hint for the user: the server does not check the page origin, so it does not stop a relay page that copies the memba.club memo. The backend accepts only the domains in `MEMBA_LOGIN_DOMAINS` (default `memba.club`; local dev sets `localhost:5173`). A login signed with the old memo is refused: a tab opened before this release must be reloaded.
- In production (Fly) the backend refuses to start when `MEMBA_ALLOW_UNSIGNED_AUTH` is on, `ED25519_SEED` is missing or `MEMBA_LOGIN_DOMAINS` lists a local domain (`localhost`, a loopback address); the unsigned flag was only a warning before.
- Session tokens without a `chain_id` are refused, and a login with no chain is no longer minted.
### Adena OIDC identity provider for Keycloak (2026-12-16)
- The backend can serve an OpenID Connect identity provider for Adena wallets on its own host (`MEMBA_IDP_ISSUER`), so Keycloak can offer "Sign in with Adena" (ADR-003). It is off unless `MEMBA_IDP_ISSUER` is set. The user signs one versioned text (`Samourai Wallet Login v1`, gno sign-data, Adena 1.24.0 or later) that names the issuer origin, the purpose, the scopes, the chain, the address, the sign-in attempt, a single-use nonce and an expiry of at most 120 s. The nonce is consumed in the same store as the direct Adena login.
- Authorization codes are single-use, live 60 s and are bound to the client, the redirect URI and a PKCE S256 challenge. ID tokens are ES256 with a `kid`, live 120 s, carry an opaque `sub` and the wallet in string claims for Keycloak session notes. Each sign-in attempt has its own browser cookie, so two tabs do not cancel each other, and `prompt=none` is answered with `login_required`. The signing page is served by the backend with its own CSP, `frame-ancestors 'none'` and no third-party script.
- One signature per login: when the user asks for a memba session through Keycloak, the new `GetWalletSessionToken` RPC mints it only once, from a verified Keycloak ID token whose sign-in attempt and address match the signed login. The realm's keys are read only from its own issuer URL (no redirect followed, bounded documents); cached keys are trusted for at most one hour past their refresh while the realm's JWKS is unreachable, and dropped at once when the realm publishes none. Every non-loopback issuer gets the production startup checks.

### Security and CI fixes (2026-12-09)
- Both dependency trees now use cross-spawn 7.1.2 (GHSA-ghv9-86vm-4v8m, GHSA-m6qr-m48x-3xhh, GHSA-w3gc-668g-rf8f). The frontend updates DOMPurify to 3.5.1 (CVE-2026-144292, CVE-2026-140391), viem to 2.58.10 with ws 8.23.1 (GHSA-37g9-w4hg-h9qr), and terser to 5.51.4 (GHSA-6jpm-p5cq-9q44).
- Removed the audit exceptions for the withdrawn picomatch advisory. The NFT studio window test and the Space Invaders Daily publication test now use fixed clocks.

### A node frozen at an old height, and the halt on Validators (2026-11-18)
- After gnoland-1's v1.8.0 halt, the chain restarted at 13:20 UTC, but `rpc.gno.land` stayed at the halt height (1651500) and kept answering. RPC failover acts only on errors, so Memba kept reading a stopped chain from it. The network health check now reads every RPC node and judges the chain by the most advanced one on it. When the node tried first is more than a minute stale and another node on the same chain is further ahead and fresh, that node becomes the first one tried for every later RPC call. A node on another chain is never used.
- The Validators app said "The RPC node reports it is in sync" during the halt, because a halted node is not catching up. When no node has a block from the last five minutes, the page now says the chain looks halted, with the age of the newest block.
- A node whose block time cannot be read, or is more than 30 s past its own clock, neither judges the chain nor becomes the first node tried. A request that was already in flight to the old node when the switch happened no longer undoes the switch when it returns.
- At the same height, the freshest reading decides chain health, so one node with a fast HTTP clock cannot announce a halt while another sees the block as fresh.
- Not changed: native multisig broadcasts still go to the configured primary node.

### Backend: gno SDK v1.8.0 (2026-11-18)
- The backend now builds against the gno `v1.8.0` release (`fc79041f4c`), the version gnoland-1 runs since it resumed from the 2026-11-18 upgrade halt (height 1651500). It replaces the gnolang/gno master commit `855151c394`, an ancestor of v1.8.0 that already wrote the canonical transaction encoding.
- The `gnokey` binary in the backend image, used for Arcade attestations, moves to the same `v1.8.0` tag.
- No backend code changes. Multisig transactions are still assembled with exactly their threshold of signatures, which v1.8.0 nodes require, and the golden test still pins the same bytes.
### Dependency updates (2026-11-18)
- Backend: `golang.org/x/crypto` 0.59.0 (with `x/net` 0.62.0, `x/sys` 0.50.0, `x/text` 0.44.0), `modernc.org/sqlite` 1.62.0 (with `modernc.org/libc` 1.80.1).
- Frontend: TanStack Query 5.107.1, three 0.187.0, `@bufbuild/protobuf` 2.17.0, typescript-eslint 8.72.2, vite 7.3.8, globals 17.14.0, fake-indexeddb 6.2.8. Playwright stays at 1.63.
### Security gate: picomatch ReDoS acknowledged in build tooling (2026-11-18)
- GHSA-fc5q-39xc-vjpf (high) affects every `picomatch` release, including 4.0.7, the latest, and has no fix yet, so both audit gates turned red on every PR. picomatch reaches Memba only through build and test tooling (vite, vitest, workbox), which compiles globs from our own config and never sees user input. The advisory is now acknowledged in the dev/build allowlist and in the pnpm workspace allowlist, each with its written justification. The production audit lane is unchanged. Remove both entries once a patched picomatch ships.

### Arcade attester: RPC failover (2026-11-17)
- The day-close attester, which writes Arcade scores on-chain, used one RPC node only. It now falls back to the backend's failover list when that node cannot be reached or refuses to run code (`rpc.allow_code_execution`, gnolang/gno#6413). A broadcast fails over only on failures seen before the transaction could have been submitted; a timeout stays on the same node. That refusal also blocks gnokey's transaction simulation, so before this change it would have stopped every attestation. A fallback is used only once its own `/status` reports the backend's chain and that it is not catching up. A refusal from the realm itself never fails over.

### Security: OpenTelemetry 1.47.0 in the backend (2026-11-13)
- The OpenTelemetry Go modules the gno SDK pulls into the backend move from 1.45.0 to 1.47.0, which fixes an attribute length limit that a value made of U+FFFD characters could bypass (GHSA-q7gw-24fr-5p69). `govulncheck` finds no backend code path that reaches it; the update closes the advisory anyway.

### Security: hono and qs advisories cleared (2026-11-13)
- MCP server and RPC package (pnpm workspace): `hono` 4.13.16 (CSRF check skipped requests sent by hyperlink auditing), `@hono/node-server` 2.1.6 (unhandled socket reset, backslash read as a path separator), `qs` 6.16.1 (uncaught error in comma-format stringify). The override floors are raised to these versions so a later re-resolve cannot fall back below them.
- Frontend build tooling, not changed: `minimatch` 10.x (denial of service through pattern amplification) has no patched 10.x release, and 11.x breaks `workbox-build`, which then precaches no script or stylesheet. It only reads glob patterns from our own build configuration.
- `deepmerge` 4.3.1 (prototype poisoning of merged objects) has no patched release. It is used only by the Rollup node-resolve plugin at build time to merge our own configuration, so no untrusted input reaches it.

### Chain reads fail over when a node refuses code-running queries (2026-11-13)
- gno.land nodes can now be run with `rpc.allow_code_execution = false` (gnolang/gno#6413), which refuses `vm/qeval` and `vm/qrender` with a JSON-RPC error (or HTTP 403). Memba now treats such a refusal as "this node won't answer" and asks the next RPC endpoint (rpc.gno.land first, then rpc.mainnet.samourai.live on mainnet), instead of failing the read on the first node.
- When every endpoint refuses, the read fails with an error that says so; it is no longer shown as empty data (a blank realm, zero balance or empty token list). An error raised by the realm itself, such as a panic in the evaluated expression, is still the chain's answer and is not retried elsewhere.
- Token factory reads (token list, token details, balances) now use the same failover path as the rest of the app.

### Multisig: transactions ready for the next gno.land upgrade (2026-11-13)
- Native multisig transactions are now assembled with the gno SDK at gnolang/gno master (`855151c394`), which writes the canonical transaction encoding. At the next coordinated upgrade, gno.land nodes accept only that encoding (gnolang/gno#6406); the previous SDK wrote the master signature's zero session address, which those nodes refuse.
- A multisig transaction now carries exactly its threshold of signatures, as upcoming nodes require.
- The `gnokey` binary the backend image uses for Arcade attestations is pinned to the same gno commit.
- A golden test pins the exact multisig bytes and proves the previous encoding is refused by the canonical decoder; the same bytes were replayed on a v1.7.1 chain application (what gnoland-1 runs today) and accepted.

### Security: Go 1.26.11 (2026-11-13)
- The backend builds with Go 1.26.11, which fixes the `net/http` vulnerability GO-2026-6859 reported against Go 1.26.10.

### Dependency updates (2026-11-13)
- Backend: `golang.org/x/sync` 0.25.0, `modernc.org/sqlite` 1.61.1 (with `modernc.org/libc` 1.79.0 and the `golang.org/x` tooling it pulls in).
- Frontend: TanStack Query 5.106.1, viem 2.57.16, wagmi core 3.6.9, Safe protocol kit 8.0.11, Sentry 10.78.0, Connect 2.3.0, react-router 7.18.5, marked 18.1.3, typescript-eslint 8.72.1.
- CI: `foundry-toolchain` 1.9.2 and `setup-python` 7.1.0 in the EVM contracts workflow.
- A Connect 4 lobby test now waits for the lobby data before it checks the Quick play consent; TanStack Query 5.106 delivers query results one tick later. Nothing changes in the app.

### Validators: mainnet selection scores activated (2026-11-02)
- The Validators Candidates list now shows the published selection scores and global ranks for the 36 candidates of edition 1 on gno.land mainnet. Each scored operator's page shows the arena breakdown, GitHub bonus and on-chain record.
- The first edition was sealed at block 1,267,685 after verification of all six publication transactions. The active validator set keeps its live metrics; operators without a published selection score show a dash in the Candidates list.

### Validators: selection scores from the testnets (2026-10-20)
- The Candidates list of the Validators window gets **Score** and **Rank** columns once the validator selection ranking is published on chain (`gno.land/r/samcrew/validator_scores`): each operator's total (`87.4`) and rank (`3`), and a dash for an operator with no published score. The list then opens sorted by score, highest first, then by name.
- A validator's page shows a **Selection score (testnets)** card when its operator has a published score: edition date, total, rank, the score of each arena, the GitHub bonus, and a link to the on-chain record.
- Mainnet activation followed the verified deployment and sealing of edition 1 on 2026-11-02; the active-set list gets no score column.
- Developers: `VITE_ENABLE_LOCAL_NETWORK=true` on the dev server adds a `local` network (gnodev at `http://localhost:26657`, chain `dev`) for testing against a local realm. Production builds never include it.
### Dependency security fixes (2026-10-27)
- Updated DOMPurify to 3.4.17 and the affected frontend build dependencies (undici, fast-uri and serialize-javascript) to patched releases.
- Updated the MCP server's declared Zod dependency to 4.6.7, which its SDK supports, and raised the workspace body-parser and fast-uri security floors. A protocol test verifies the server's advertised schemas, default arguments and rejection of invalid tool input before an RPC call.
- Both committed dependency trees are regenerated; Playwright remains at 1.63.0. Validation evidence is recorded in `docs/qa/dependency-security-2026-10-27.md`.

### Accessible names match the visible text (2026-10-22)
- Buttons and links whose screen-reader name left out the words on screen now include them (WCAG 2.5.3, Label in Name): Directory "View source" (now "View source of …"), the Create DAO and DAO page back buttons ("Back to DAOs"), the validator cards (named by their content, health included), the Memba OS Validators rows (name and short address), the Explorer realm rows and the Live ticker ("Open Live. …").
- Test tooling: axe-core 4.14 (which now reports these mismatches), typescript-eslint 8.71.2 and four smaller dev-dependency updates. Playwright stays on 1.63.0: 1.64's Linux WebKit stops running animation frames on the test13 Directory, so a click there never completes in CI (Dependabot skips 1.64.x).

### Dependency updates and the last known advisories cleared (2026-10-22)
- Backend: `golang.org/x/crypto` 0.58.0, `golang.org/x/sync` 0.24.0, `connectrpc.com/connect` 1.21.1, `prometheus/client_golang` 1.25.0.
- Frontend: React 19.3.1, viem 2.57.7, zod 4.6.7, the Safe kits, marked, CodeMirror, TanStack Query 5.104.4, Sentry 10.76.2, react-three-fiber 9.8.2, vitest 4.1.12.
- Security floors raised to the patched releases (`fast-uri`, `hono`, `ip-address`, `vitest`): `npm audit` and `pnpm audit` now report no known vulnerability (11 moderate advisories before, all in development or build tooling, none reachable from the shipped app).

### Security floors: Go 1.26.10 and patched vite (2026-10-21)
- Backend builds with Go 1.26.10 (`backend/go.mod` and both `backend/Dockerfile` stages), which fixes GO-2026-6809 (`crypto/x509` no longer trusts the compromised intermediate certificates).
- The frontend uses vite 7.3.7, and the workspace packages vite 8.3.4 (root override raised to `>=8.3.3`, which admits no vulnerable 8.x release), which fixes GHSA-587h-7wmj-h5pm (the `launch-editor` file check bypass on Windows, dev server only). Nothing changes in the shipped app.

### memba.samourai.app redirect made permanent (2026-10-17)
- The redirect from memba.samourai.app (and memba-multisig.netlify.app) to the same address on memba.club is now permanent (`301`): browsers and search engines remember it and go straight to memba.club. The old site's service-worker kill switch stays in place.
- Removed the "Memba has moved to memba.club" banner: no page of the old address is served any more, so nobody could see it.

### memba.samourai.app redirects to memba.club (2026-10-16)
- Every address on memba.samourai.app now opens the same address on memba.club, query string and fragment kept, and memba.club opens it in its Memba OS window: `/gnolove/report` opens the Dev Report, `/dao/gno.land~r~samcrew~memba_dao` the Memba DAO, `/validators` the Validators. No click needed.
- A returning visitor whose browser kept the old site offline gets the same redirect: the old site's service worker is replaced by one that removes itself and reloads the tab.
- Saved settings, drafts and the sign-in of the old address stay there; on memba.club, sign in again.

### Notes: encrypted comments on private notes (#1642, 2026-10-16)
- A private note's side panel now has **Comments**. Guests and locked members see each comment as "Encrypted comment", with its author and time only. Once the key is unlocked, each comment opens under the key of its own version; one from a version this account was never given shows "Comment from an earlier version you can't open".
- The people a note is shared with comment on it: owner, readers and writers, as the network allows. A comment and its quote (selected in the decrypted note) are encrypted in the browser with the note's current key; the text stays in memory and goes with a lock. The author deletes their comment at any time, without the key; the owner or a writer resolves, the owner hides. **Who can comment** is back in the Share menu.
- Quotes from keeper measurements, simulation first: a short comment ≈ 1.03 GNOT (at most 1.3; measured 0.79-1.0), down from ≈ 2.37 GNOT; deleting returns part of the deposit.
- Before offering to replace an unreadable text, Memba reads the note again (from a second node when there is one) and requires the same encrypted bytes; otherwise it says the network's answers disagree.

### Notes: private co-writers, a reader can be made a writer and back (#1641, 2026-10-15)
- In a private note's **Share** menu, every reader has a **Can edit** switch (owner only, key unlocked); everyone else sees who can edit. A co-writer changes the title and the text and publishes encrypted changes, signed and paid by them; only the owner shares, removes readers, changes who can edit or deletes the note.
- Making a reader a writer (ApplyAccess) sets the writer flag of their envelope in the current epoch, every envelope bound to its holder's current key; the review says their address becomes public as a writer. Making a writer a reader again needs a new key on the network (Rotate): they still read, they can no longer publish changes, and the realm refuses their later edits.
- A writer's published text that nobody can decrypt (the network checks only its envelope) is never a dead end: readers are told who published it, and the owner's removal or end of editing replaces it, with the owner's draft of the note on this device or a short notice, named in the review and the signing sheet.
- Quotes from keeper rows on the mainnet realm source, simulation first: a new writer ≈ 0.06 GNOT (at most 0.1; measured 0.043-0.050), ending editing ≈ 0.66 GNOT for 2 holders (at most 0.8; measured 0.58-0.59).
- Phone: the Share menu keeps a `vh` bound before its `dvh` one, so browsers without `dvh` no longer show it unbounded.

### Notes: share a private note with readers, and remove them (#1640, 2026-10-15)
- A private note's **Share** menu now has **Who can read**: everyone sees the readers (public on the network); the owner, once the key is unlocked, adds a reader by @username or g1 address, or removes one. Someone without a private-notes key is refused before anything is encrypted: "They need to set up private notes first".
- Adding a reader (ApplyAccess) wraps the note's current key for their registered key; the review says their address becomes public on the network as a reader, and that they can read the note as it is now and its earlier versions since its key last changed, never older ones. Removing a reader (Rotate) gives the note a new key and encrypts its current text again for the others: "They keep what they already read; new versions are hidden from them". Removing the last reader makes the note "only me" again.
- Quotes from the M0 keeper rows, simulation first (a node that says the deposit exceeds the cap refuses before the wallet; gas at least 60 M): adding a reader ≈ 0.38 GNOT (at most 0.5; measured 0.36-0.37), removing one ≈ 0.53 GNOT for 2 → 1 (at most 0.7; measured 0.27) and 0.66 for 3 → 2 (at most 0.8; measured 0.40); gas 60 M + 2,200 per byte + 12 M per envelope. The balance is checked against the maximum plus the network fee.
- Ported the reviewed 10-09 `private/messages` access and rotate cases (readers only in this version: no new writer, no role change, a rotation only removes), with every envelope re-checked against the registry (active key, generation, public-key hash) before the wallet; receipts hold ciphertext and envelope hashes only and recover from the chain alone.
- A reader whose private-notes key is turned off can no longer block the list: removing any reader also removes every such reader in the same Rotate (named apart in the review and the signing sheet), and adding someone, which never removes anyone, is refused with **Remove them…**.
- Phone: the Share menu of every note, public ones included, was cut to about 36 px (its height followed the sticky note header); it is now sized from the screen.
- "Shared with me" pages beyond the first 20 ("Show more"), skipping pages that hold only the account's own notes.
- Review follow-up for #1639: a deletion confirmed later through "Check outcome" removes exactly the draft revision the Delete sheet read (kept in the receipt), instead of comparing device clock times.

### Notes: delete a private note (#1639, 2026-10-15)
- The owner of a private note can delete it from the note's menu. The sheet and the signing review say what happens and what it costs, from the M0 measurement: "Delete returns about half of what this note locked; the rest stays locked." No deposit is taken (the transaction allows at most 0.1 GNOT), only the network fee (gas 100 M, at least 1.37× the measured maximum). Purge is not offered yet.
- Ported the reviewed 10-09 `chain/access{Messages,Quote,Request}` for Delete only, on the per-network realm and behind the private-notes gate (start, after every await, before the wallet and in its final guard); the receipt holds the exact expected metadata and is confirmed or recovered from the chain alone ("Operation receipts" can check it).
- Once the deletion is confirmed, this device's encrypted draft of the note is removed (compare-and-swap on the revision read before the review); a deletion confirmed later through "Check outcome" removes it too, unless the draft changed after the deletion was prepared. The balance check covers the written maximum plus the network fee.
- Review follow-ups for #1638: a leftover unencrypted copy is encrypted with its own text on the first Edit (never replaced by the published text); a save at lock that cannot land is now reported; the Commit review says earlier encrypted versions stay in chain history; the decrypted current field is zeroed even if encoding the edit fails.

### Notes: edit a private note, with its draft encrypted on this device (#1638, 2026-10-15)
- The owner (or a writer) of a private note gets **Edit** once the key is unlocked. The draft on this device is encrypted for the account's registered key (a fresh data key per save, bound to the network, its realm, the account, the note and the local revision, which is compare-and-swapped): no plaintext, plaintext hash or plaintext base64 reaches IndexedDB, and a draft another window saved is never overwritten.
- Locking (the editor's Lock, the note's Lock, Shell lock, account or network switch) first stores the last edits encrypted, then clears the text from the screen; Unlock reopens them. A closed private-notes switch saves nothing.
- **Publish** commits the changed title and/or text, sealed in the browser at their next revision. Commit pays only for growth: the M0-based bound is (ciphertext growth + 500 B) × 100 with a cap of 1.2 × rounded up to 0.1 GNOT, gas 60 M + 2,200 per byte; the exact transaction is simulated first, and a node that says the deposit exceeds the cap refuses it before the wallet.
- After a confirmed private publication or edit, this device's draft becomes the encrypted copy of the new revision (the D1 "unencrypted copy" banner then disappears; a leftover copy keeps "Remove this copy"). "Remove my draft on this device" deletes an encrypted draft without decrypting it, only at the revision read before asking.
- Ported `lib/notes/private/localDraft.ts` and the reviewed Commit path (`messages`, `request`, `recovery`) to the per-network realm; all of it stays in the lazy `privateNotes` chunk.

### Notes: publish a private note, only for you (#1637, 2026-10-15)
- The publish sheet's "Private · encrypted, only you" choice opens for a new note where private notes are open (onyx-1 with every switch on) and this account has a private key Memba can unlock; otherwise it stays unavailable, or says "Set up private notes first" with a link to the Private notes panel.
- Publishing privately needs an explicit Unlock. The title and text are then encrypted in the browser for the account's registered key, and the review says what stays public (owner address, encrypted sizes, times), the cost ("locked; deleting returns about half, the rest stays locked"), the cap and the network fee (the balance is checked against the maximum), before the OS signature sheet. Once confirmed, the note opens in the private reader.
- Quotes simulate the exact unsigned transaction first (`.app/simulate`: exact deposit, gas = 1.2 × used, at least 60 M; a node that says the deposit exceeds the cap refuses the note before the wallet) and fall back to a bound calibrated on the M0 keeper rows (≈ 1.79 GNOT for a 1 KB note instead of the old 3.5 GNOT; gas 78 M instead of 450 M). Storage price must be 100 ugnot per byte, and the deposit, cap and gas are checked before the wallet.
- No plaintext reaches the message, the quote, the durable receipt or the device's IndexedDB: receipts hold ciphertext hashes only, and private receipts can be checked from "Operation receipts". The unencrypted pre-publish draft stays on this device, marked as such with a "Remove this copy" action (encrypted drafts come next).
- Ported the reviewed 10-09 sealer and create path (`lib/notes/private/{engine,messages,quote,request,recovery}`) to the per-network realm; every builder checks the private-notes gate at the start, after every await and before the wallet. All of it stays in the lazy `privateNotes` chunk.

### Notes: read private notes (#1636, 2026-10-15)
- A private note opens in a private reader, only for a connected account where private notes are open (onyx-1 with every switch on). It checks first, without any key or wallet, that this account has an envelope in the note's current epoch; otherwise it says "You don't have access to this private note". Locked, it offers an explicit Unlock (or the recovery phrase) with the window's key; unlocked, it decrypts the title and body into the read-only Markdown preview. Guests, gnoland-1 and builds without the switch keep the plain "Private note" placeholder.
- A "Shared with me" group in the Notes sidebar lists the private notes shared with the account ("Private note" while locked); unlocked, their titles are decrypted in one key use. Decrypted titles and text live only in the reader and the list, never on the desk, in the address or in telemetry, and are cleared on Lock, Shell lock, account or network switch, page hide and window close.
- Ported the reviewed private reader (`lib/notes/private/{schema,engine,reader}`) to the per-network realm, reading only, with real-crypto tests and a sealed golden fixture. All of it stays in the lazy `privateNotes` chunk.
- Key setup panel: a setup hidden while Adena still holds it now counts as in flight until its request settles, and setup receipts the chain has moved past are no longer read again on every panel open.

### Notes: private key setup, unlock and lock (#1635, 2026-10-15)
- A "Private notes" entry in the Notes sidebar, only for a connected account where private notes are open (onyx-1 with every switch on; never guests, never gnoland-1). Its UI and CSS load only with the lazy `privateNotes` chunk.
- One guided sheet sets up the key: what it does and its cost shown once (≈1.45 GNOT locked, at most 1.8 GNOT, network fee at most ≈0.07 GNOT), a balance check before any signature, Standard mode with two matching Adena unlock signatures (with Stop waiting), the 24-word recovery phrase shown then re-entered (paste allowed), a recovery file named per attempt, and one RegisterKey + SetSeedBackup transaction through the OS signing sheet.
- Saved setup receipts are checked against the chain without the wallet and never signed again. A receipt holds the panel only while it can still take effect (registry generation and backup revision unchanged); one that provably never applied is settled as failed, and one the chain has moved past no longer blocks, so a key set up on another device can be unlocked. After a refusal Adena may have sent, the panel says the result is not known instead of offering a retry. While a receipt can still apply, an explicit, acknowledged "Set up again" marks it superseded (it no longer blocks but is still checked); the realm's compare-and-swap lets at most one setup apply, and if the first one wins the panel says its recovery phrase and file are the ones that work.
- Unlock only on an explicit click (never an automatic wallet prompt), recovery with the phrase and file, and Lock. The key is zeroed on Lock, when the page is hidden or left, and on account or network switch, Memba lock and window close (one controller per network, realm and account). A key changed, turned off or registered outside Memba is shown read only. Notes sheets now keep text fields in their Tab ring.
- Key setup quote recalibrated from the M0 keeper measurement (1,412,400 ugnot for every identity after the first): estimate 1.45 GNOT (was 1.2), per-call caps RegisterKey 0.6 GNOT and SetSeedBackup 1.2 GNOT (were 1 + 1; the backup cap had 7 % headroom), gas 60M unchanged.

### Notes: private notes runtime gate (#1633, 2026-10-15)
- Private (encrypted) notes now have one runtime gate in `lib/notes/config.ts`: `PRIVATE_NOTES_BUILD` (compile-time `VITE_ENABLE_NOTES_ENCRYPTED`), the frozen network allowlist `PRIVATE_CHAINS = ["onyx-1"]`, `privateNotesDeployment(chainId)` (Notes deployment, build switch and allowlist) and `vaultRevealEnabled(chainId)` (adds `VITE_ENABLE_NOTES_VAULT_REVEAL`). gnoland-1 stays closed even with every switch on; both private switches stay safety-gated.
- The Notes identity controller refuses every entry point (refresh, wallet unlock, recovery, key setup, key use) unless private notes are open for its exact network and realm, checked again after every await and before every wallet prompt. The key setup request (RegisterKey + SetSeedBackup) checks the same gate at the start, after every await and right before the wallet opens.
- Private code is reachable only through a lazy `privateNotes` chunk, absent from a build without the switch and excluded from the offline precache. New bundle gate `check:bundle:notes-private` (CI): a flag-off build must carry no private chunk and none of the unlock text, `RegisterKey`, `SetSeedBackup` or ML-KEM markers; a flag-on build must contain all of them, only in the `privateNotes` chunk (`--expect-present`); a directory without `index.html` or JS fails instead of passing. Nothing changes for users with the switches off or on.

### Notes: reading and preview finish (#1632, 2026-10-15)
- A note opens on a skeleton until its Markdown is rendered, instead of flashing the raw source; while a draft's preview re-renders, the previous render stays.
- Lists keep their bullets and numbers in the read view and the draft Preview (the global reset had removed their indent, so markers were clipped or showed through the History sheet).
- In a narrow note column, the History | Comments bar sits flush with the bottom edge and an open sheet covers the whole column: no line of the note shows around them; footnote and heading links scroll their target above the bar.
- A guest's "Connect your wallet to comment" sits in a padded footer of the Comments sheet instead of being cut off at its edge.
- A window saved at the minimum size (320×220) reopens at its app's default size when the desk has room for more.
- A guest's untouched blank draft is no longer listed in My notes; it appears once it holds text.

### Notes: public Notes transactions released (#1631, 2026-10-14)
- VITE_ENABLE_NOTES_CHAIN is no longer safety-gated, so a production build may turn on public Notes transactions (publishing, comments, collaboration). With VITE_ENABLE_NOTES and VITE_ENABLE_NOTES_CHAIN on, gnoland-1 writes to `gno.land/r/samcrew/memba_notes_v1` and onyx-1 to `memba_notes_rc1`; other networks have no Notes realm. Released after the realm cost cuts (samcrew-deployer#363), the `memba_notes_rc1` two-wallet canary on Onyx, and the mainnet publish by the samcrew 2-of-3 (samcrew-deployer#365, read back byte-identical). A Netlify deploy-preview or branch-deploy build with VITE_ENABLE_NOTES_CHAIN on now fails, since previews run unreviewed code against gnoland-1. Private (encrypted) notes and the vault reveal stay gated; the Netlify values are unchanged by this PR.

### Notes: the Sushi recipe is the featured note on gnoland-1 (#1630, 2026-10-14)
- Register the owner's "Avocado & cucumber maki" note (`4251ea96d68d64737ce7a829f4af22c5` in `gno.land/r/samcrew/memba_notes_v1`, created at h806987, owner `g1747t5m2f08plqjlrjk2q0qld7465hxz8gkx59c`) as the `sushi-v1` featured release for gnoland-1, so the desktop shows it as a shortcut until it is removed. Like the deployment entry, it takes effect only in builds with both Notes release switches; with them off nothing changes. No Onyx entry.
- Desktop note shortcuts end their chain read once every title is read, so a finished read no longer counts as a live Notes reader.

### Notes: mainnet deployment entry (#1629, 2026-10-14)
- Name the Notes realm published on gnoland-1, `gno.land/r/samcrew/memba_notes_v1` (h806211, key registry `gno.land/r/samcrew/enckeys_v1` at h806205), as the mainnet deployment. Same code as the Onyx rehearsal realm; same deposit caps. It takes effect only in builds with both Notes release switches, and VITE_ENABLE_NOTES_CHAIN stays safety-gated out of production builds, so Notes remains disabled in production.

### Notes: canary follow-ups: comment menus, posted message, conflicting lines (#1628, 2026-10-14)
- A comment card's ⋯ menu opens upward when it would leave the bottom of the comment list (the last comment), so its items show without scrolling.
- "Comment posted." and "Comment action confirmed." go away after a few seconds; messages that ask for a step (an unknown outcome, a kept comment) stay.
- When someone published over the same lines, the banner names your overlapping lines ("your line 3 “- nori (B)”"), up to three, before "See changes".
- "No answer from Adena after 30 seconds" counts from the moment Adena is asked, after the checks before signing (and an Adena password), not from the click.
- My notes never moves a row back to an older revision when a lagging node answers, and reads the notes behind its rows again when Notes comes to the front. The unused `AccountLibrary` component is removed. Notes remains disabled in production.

### Notes: visual polish from the two-wallet canary (#1627, 2026-10-14)
- The note header is a clean toolbar (a light translucent fill over the window's glass), so it no longer reads as a dark box narrower than the note; the status sits on the left as a subtitle and Share, Edit and ⋯ on the right, in one row on a phone with 44px targets.
- Comment cards keep Reply visible and group Resolve thread, Hide comment and Delete comment under a ⋯ menu (arrow keys, Home/End, Escape returns the focus); while an action is prepared the menu stays, its items disabled, so the focus never drops to the page. A quoted passage reads as a quotation with a small "Show in note" link; on a phone the sheet steps aside to show it. No empty rule above Refresh, and "Comment posted." stays just above the composer.
- Explore → Public notes lists notes like the sidebar rows: title, author, revision and date, with hover and focus states and a centred empty state.
- My notes names unsent text on someone else's note after that note ("Not sent yet"; a private note stays "Private note") and opens it.
- Publish and delete sheets: the cost cap is its own line under the estimate, each changed field is on its own line, "Who can comment" is a select in the OS colours, and "Delete with Adena" is red again (the shell's button style was overriding it).
- On a phone, History and Comments open as a full screen sheet at their first entry, with nothing of the note around them, and Back returns to where the note was scrolled; in a narrow window the History | Comments tabs stay at the bottom of the window instead of leaving an empty area under a short note.

### Notes: canary fixes before mainnet: prices, expired quotes, revision wording, local drafts (#1626, 2026-10-14)
- Prices follow the storage-cut realm (samcrew-deployer#363) measured per operation: a note of about 1.3 KB now shows ≈ 2.05 GNOT (was 2.41), a body edit ≈ 0.81 (1.53), a rename ≈ 0.68 (1.40), opening or closing editing ≈ 0.67 / 0.46 (1.2), a comment ≈ 1.93 (2.05), a deletion ≈ 0.29 (0.85). Each figure is at or just above the keeper receipt, or the projected cost for the two cases not sampled (a new author's reply, opening comments); the signed cap stays at least 1.2x above it and above the earlier layout's large-note receipts, and gas limits are unchanged.
- The publish sheet, the comment composer and the editing switch say the storage deposit is not returned; the cap sits in its own element.
- An expired price quote (90 s or 20 blocks) says "The price quote expired. Nothing was sent." in the signing sheet, which offers "Get a fresh quote" in place for note changes instead of Cancel and starting again; without one, only Cancel remains, and the publication progress says the quote expired. Signing sheets name the note by its title ("Allow everyone to edit “Sushi”").
- Comments say "on the current text (revision N)" with the note's revision, never the body counter. A draft based on an older revision than the published one is no longer called "Unpublished changes": the page offers to open or discard it, and follows the published text silently when it holds nothing of its own.
- "Use this version" saves your text as "… (my version)", whose page says it is an unpublished copy. My notes hides "draft on this device" when the draft matches the published text, follows announced changes, shows "Deleted" for a deleted note (its page offers to remove the draft) and lists an untouched blank note only while it is open. A confirmed publication returns to the read page. Found in the Onyx canary. Notes remains disabled in production.

### OS: transaction notifications open on Gnoscan (#1625, 2026-10-14)
- A signing notice about a transaction (Confirmed, Submitted, Refused by the network, or Outcome unknown with a known hash) now opens that transaction on gnoscan in a new tab, from the desktop bell panel and the phone Notifications sheet. The link is built from the notice's own hash (hex, or base64 converted to hex) and the chain it was signed on, and only when gnoscan indexes that chain (gnoland-1, staging); on Onyx, or with no or a malformed hash, the notice stays plain text. The truncated hash shown is unchanged. The link's accessible name starts with its visible text and names the notice; a warning notice says the transaction may not be listed there yet.

### Notes: "Use as draft" restores over a draft with nothing unpublished (#1624, 2026-10-14)
- History's "Use as draft" refused whenever this device held a draft of the note, even one identical to the published text, so restoring an earlier version was impossible after any edit. It now replaces a draft that has no unpublished changes; a draft with unpublished changes is still kept and the message says how to publish or discard it first. Found in the Onyx canary. Notes remains disabled in production.

### Notes: the version chooser shows each side in its own column (#1623, 2026-10-14)
- When a newer published version overlaps your edit, "See changes" showed your lines under the other author's revision and theirs under "Your version". The choices themselves were right; the columns now show the right text. Found in the Onyx canary. Notes remains disabled in production.

### Notes: archived bodies by history seq, realm path per network (#1621, 2026-10-14)
- Notes history reads follow the storage-cut Notes realm (samcrew-deployer#363): an archived body is read by the history event that recorded its version (`public-history-body/v2`) and stays bound to that version's body revision and digest; draft rebasing reads the base version first, then its body.
- The Notes realm path now comes from each network's deployment entry. Reads, messages, quotes, signing sheets, receipts, featured-note releases and digests all use it, and a receipt or release naming another path is refused; there is no default path. The Onyx canary now reads the release candidate `gno.land/r/samcrew/memba_notes_rc1`; mainnet will use `gno.land/r/samcrew/memba_notes_v1`. Notes remains disabled pending deployment and reviewed activation.

### Desktop: a note shortcut follows its published title (#1622, 2026-10-14)
- A note shortcut pinned before its note was published, or while the note was private, now takes the note's public title as soon as this tab confirms the publication or a rename, instead of showing "Note" until the next visit. The read waits for the announced revision when the network node is behind. A note that is still private keeps its lock and never shows or stores a title.
- A shortcut label never goes back to an older revision: a lagging node's older answer (for example after posting a comment) is ignored instead of replacing a newer title, and a publication the node has not caught up with stays pending, so the next announcement or visit reads it again.
- A test now covers the featured Desktop: removing a note shortcut while its title is still being read leaves no cached title once the Desktop confirms the removal.

### Notes: a posted comment is never offered again (#1619, 2026-10-14)
- Once the wallet has sent a comment, its text leaves every comment box for that note in the tab, including one opened before the comment is confirmed, so it cannot be posted and paid for twice. If the comment is not confirmed, the text comes back, above anything written meanwhile and without replacing a quote chosen meanwhile, and its receipt still blocks a resend until it is checked. Checking a receipt that confirms a comment clears it from every box that holds it.
- A comment's gas limit now covers 1.5× the gas measured with about 410 comments on a note (87M for a one-line comment, 142M for the largest, up from 81M and 126M). The comment cost tests include that growth run: the signed cap stays at least 1.2× every measured deposit.

### Notes: read page, edit mode and publish sheet (#1620, 2026-10-14)
- A published note opens as a page: one status line ("Published · revision 6 · by you"), Share, Edit and a ⋯ menu with Copy link, Export, Add to Desktop and, for the owner, Delete note. A skeleton shows while it loads, never "not found" before the network answers.
- Edit turns the same page into its editor: the status says whether there are unpublished changes and which revision they are based on, Preview is a switch remembered on this device, title problems show under the title as you type, and Cancel asks before discarding changes.
- Publish opens a sheet that says what changes, who sees it and what it costs (storage deposit and fee, with the signed cap), then follows the publication step by step (Review, Approve in Adena, Sending, Published) with a confirmation; the wrong Adena network and an insufficient balance are explained before any signature.
- Every problem is a message at the top of the note that says what happened, that the text is kept and what to do next: a newer version is merged automatically when lines do not overlap, otherwise both versions are shown side by side to choose from. A draft stays reachable while the published note cannot be read, and a deleted note keeps its tombstone whatever its mode. Notes remains disabled pending deployment and reviewed activation.

### Notes: the Whitepaper leaves the release (#1618, 2026-10-14)
- The Notes release now prepares a single featured Desktop shortcut, the Sushi recipe. The Whitepaper shortcut, its release key and its unused seed module are removed; the Whitepaper is not planned.
- A Desktop saved by a development or canary build that still records the Whitepaper is read as before: the obsolete entry is dropped on the next save, every shortcut stays where it was (a Whitepaper note shortcut remains as an ordinary note shortcut) and the Sushi recipe keeps its state. Notes remains disabled pending deployment and reviewed activation.

### Notes Onyx deployment selection (#1604, 2026-10-14)
- Select the Notes realm published on the Onyx testnet for the two-wallet canary. It only takes effect in builds where both Notes release switches are on; production keeps Notes disabled and has no mainnet deployment entry.

### Notes: Share menu, and History and Comments beside the note (#1610, 2026-10-12)
- A Share button in the note header opens one menu: the note's link with Copy, who can read it, who can edit it and who can comment. The owner switches editing between "Only me" and "Everyone with a wallet" there, sees the expected storage deposit (large) and the signed cap (small) before signing, both from the Notes quote module, applies it with Adena and follows the change to its confirmation in the menu. Everyone else sees the same facts, read-only.
- History and Comments are tabs in a panel on the right of the note; in a narrow window or on a phone they open as a sheet with Back (Escape closes it and the focus returns to its tab). History lists revisions newest first in plain words, named from each edit's recorded field ("Revision 5 · body edited", "renamed" with the new title, "editing opened to everyone", comments added, removals by moderation), who made them and when, with View and Use as draft (copied into a draft, nothing signed). It refreshes after every confirmed change.
- Comments show who wrote them, on which revision, and the passage they quote. Select text in the note to quote it (an existing quote is only replaced when you choose to), write in the box at the bottom and press Comment. The wallet sheet asks for one confirmation and names the note, the comment (and the one it replies to) and the cost; the network, realm, function and deposit cap stay in view, and only identifiers and raw arguments fold under Technical details. Refreshing the list keeps the page you are reading.
- Comment costs are calibrated on measured receipts: a one-line comment ≈ 2.05 GNOT (signed cap 2.5 GNOT), the largest ≈ 2.51 GNOT (cap 3.1), hide, resolve or delete 0.5 GNOT (cap 0.6), down from 3 GNOT and more. A comment's gas limit now grows with its size (81M to 126M) instead of a fixed 100M that a large comment on a busy note could approach.
- An unsent comment survives an account or network switch and a reload in this tab: it is kept in this tab's session storage, per note and account (never in local storage), cleared once posted (also when the window closed while it was being signed) and on an explicit disconnect. The browser asks before a reload or leaving the page while Notes holds unsaved text, and a note holding an unsent comment that is not in your list appears as "Unsaved text".
- Reopening a note right after leaving it no longer reports a conflict with your own last save; if that save never finishes, the stored draft opens after a few seconds with a notice. Removing a note shortcut while its title is being read no longer brings the title back. "Show Desktop" and the other Desktop labels are capitalised. Notes remains disabled pending deployment and reviewed activation.

### Notes in one window, ready to write (#1609, 2026-10-11)
- Open Notes as a single window: the launcher, Dock, links and Desktop shortcuts bring it forward and show the chosen note there. Note links stay validated as before.
- Show your notes on the left (search, New note, and one list of local drafts, published and private notes with their state) and the open note on the right. Notes published by others are under Explore.
- Reopen the last note you had open on this network and account; the first time, start a blank local draft with the cursor in its title. Drafts still save only on this device until you publish.
- Let the draft editor fill the window. On a phone, show the list first and open a note full screen with Back. Notes remains disabled pending deployment and reviewed activation.
- Switching notes, opening Explore or going Back stores what you just typed; a note whose edits could not be stored, or with an unsent comment, stays open in the background and Notes asks before its window closes.

### Note shortcuts on the Desktop (#1608, 2026-10-11)
- An open note offers Add to Desktop, or Remove from Desktop when it is already there. Shortcuts use the existing desk, kept in this browser for each wallet and network. Desktop actions now read "Add to Desktop" and "Remove from Desktop" everywhere.
- A note shortcut is a document with a Notes badge, or a lock badge for a private note. It is labelled with the note's public title, read from the chain and cached, or "Note" when the title is not known. A private note is never looked up again once known, and a note taken down by moderation shows "Note". Removing a shortcut or resetting local app data also clears its cached title. Clicking the shortcut opens the note. Right-clicking offers Open and Remove from Desktop, and removing a shortcut never deletes the note. Notes remains disabled pending deployment and reviewed activation.

### Memba OS favicon on the dev server (#1606, 2026-10-11)
- The local dev server now shows the approved Memba OS mark as the tab and touch icon whenever Memba OS is on, served from the same committed artwork and URLs as memba.club. Builds are unchanged: the classic build keeps its icon and the beta build its identity.

### Notes stay current and keep your text across newer versions (#1607, 2026-10-11)
- Published notes, their public history, community-editing status and comments refresh as soon as a change is confirmed, and again when a Notes window comes back to the front. A note being reloaded shows "Loading note…" instead of a brief "Note not found".
- Edit note starts from the latest published revision. A local draft with unpublished changes is moved onto a newer revision automatically when the changes do not overlap ("Updated to revision 5 — your changes were kept"); when they overlap, your text is kept and the page names who published the newer version, shows their changes, and lets you put your version on top or start from the latest one (your text is saved as a separate draft). A creation draft never shows the creation settings for a note that already exists.
- After a confirmed update the draft follows the new revision. Comments are anchored to the current body revision; a quote still present in the latest text follows it automatically.
- Publication review never waits silently: each network or storage step is time-limited, and every failure (newer version, title, network, signature window) ends with a plain message and the next step. Notes remains disabled pending deployment and reviewed activation.

### Notes publishes only what changed (#1605, 2026-10-11)
- Note updates send and pay for only the edited field: a rename no longer re-stores the body and a body edit no longer re-stores the title. When nothing differs from the published note, the editor says there is nothing to publish.
- Explain titles the network would refuse (slash, line breaks, invisible characters, more than 80 characters) in the editor and before review, and remove spaces at the start or end of a title when publishing instead of stalling.
- Exported Markdown files are named after the note title, made safe for every operating system.
- Recalibrate public note storage estimates per operation to measured costs: changing community editing is now estimated at 1.2 GNOT (measured 1.1531) instead of 4 GNOT, with a separate, larger maximum deposit. Notes remains disabled in production.
### Notes moderation takedowns and single-copy costs (#1603, 2026-10-11)
- Read moderator redactions from the Notes realm: removed versions and comments show as removed by moderation with their hash, are never offered for restoration, and the history reports redactable retention.
- Recalibrate note and comment storage estimates to the merged realm, which stores each public version once. Notes remains disabled pending deployment and reviewed activation.

### Explicit Arcade deployment configuration (2026-10-09)
- Add a validated operator configuration path and a reviewed public OS manifest for Free play score services. Both remain disabled by default; production publication requires a separate release decision.

### Arcade integration acceptance fixes (#1598, 2026-10-09)
- Keep the desktop return-to-Arcade button clear of the window title so pointer clicks reach it.
- Preserve classic route state across mobile/desktop rotation and prevent the Space Invaders playfield from shrinking against its own content height on narrow screens.
- Match saved Block Party results to the existing button style and retain CI evidence for failed mobile guardrails.

### Memba DAO overview and readiness (#1587, 2026-10-09)
- Add live fee transparency: current Market, escrow and App Store terms and receiving wallets, plus Connect 4 fees awaiting withdrawal. Receiving balances are shown separately; unavailable historical revenue is never inferred from wallet balances or presented as zero.
- Explain first-time wallet preparation, show that activation has no storage deposit, and keep technical transaction details expandable. Distinguish DAO invitation acceptance from wallet setup and label storage allowances as limits.
- Explain the current Memba DAO in plain language, show its members and application handovers, and keep detailed rules expandable on desktop and mobile.
- Link the retired DAO page to current governance, let invitees join from Members, and check community admission against the current governance bridge.
- Document the nine remaining mainnet application handovers and first-vote verification; this change does not transfer application ownership.

### Escrow panel test isolation (2026-10-09)
- Keep contract lookup and archive read-back tests independent of live DAO RPC timing by mocking the dispute-routing read in the panel fixture.

### Store logo contrast (2026-10-09)
- Give transparent GnoSwap, Kourt, Boards and Playground logos contrasting backgrounds in Store cards/details and the ecosystem directory, retaining their original artwork and showing the full mark without cropping.

### External games in Arcade (2026-10-09)
- Arcade lists Gnogolf and Akkadia alongside gnofly as external sites, with Onyx testnet and builder-preview availability stated explicitly. Gnogolf uses a capture of its official homepage as its cover and gallery image. Existing project identities and reviews are preserved.
### Owner consent for collaborative Notes (#1602, 2026-10-09)
- Prepare explicit owner controls to allow or revoke community content editing, with verified permissions and a separate signature review for each change.
- Keep unresolved operation receipts, refuse a new change while one is pending, and stop pending requests when the reader or account changes. Production Notes activation remains separate.
### Public Notes drafts and history preparation (#1601, 2026-10-09)
- Prepare durable public drafts, explicit revision comparison and permanent public-history browsing, with restoration into a new draft without replacing existing edits.
- Unknown operations retain their receipts and are never resent automatically. The workspace remains disabled pending reviewed activation.
### Public Notes collaboration protocol preparation (#1600, 2026-10-09)
- Prepare verified per-note editing permissions, permanent public-history reads and owner consent for community editing; keep comment drafts while collaborators update a note.
- Account for public history in storage estimates. Notes remains disabled pending contract deployment and reviewed activation.
### Escrow page test isolation (2026-10-09)
- Keep contract-page unit tests independent of live DAO RPC timing by mocking the dispute-routing read alongside the other contract reads.
### Free play runtime preparation (#1597, 2026-10-09)
- Prepare studio-paid Free play publication with bounded request quotas and shutdown that waits for active handlers. Free play remains disabled.
- Document database migration and recovery prerequisites; deployment, migration and publication require separate approval.

### Free play budget preparation (#1595, 2026-10-09)
- Prepare dormant studio-paid quotes and durable daily budgets without activating Free play. Migration043 depends on042 and applies automatically at backend startup even while the feature is disabled; its rollout requires a separate database migration approval.
### Free play chain transport preparation (#1594, 2026-10-09)
- Prepare bounded reads of saved scores and per-game leaderboards, plus score submission guarded by an explicit studio quote and spending limits. The transport remains dormant; this change does not enable publication or deploy a realm.
### Arcade window launch host (2026-10-09)
- Open rich Arcade and Store views maximised on first creation, retaining user geometry when restoring existing windows.
- Deliver transient Free play commands to Space Invaders and a separate return-to-Arcade action that keeps local game windows mounted; preserve Connect 4 and external game links.
### Arcade per-game boards and local result history (2026-10-09)
- Prepare separate Free play scoreboards with anchoring details for Block Party, Space Invaders and BARRICADE, using the shared public reader.
- Add injected local result history with bounded pagination and recovery by saved run ID. Saved scores and receipts remain explicitly unverified until explicitly rechecked. An opt-in workspace runtime shares game clients and opens saved results locally without launching another game; activation remains off by default. Confirm local recovery before connecting, and offer a canonical result export when storage fails, including when connection is unavailable.
### Independent featured Notes on the desktop (2026-10-09)
- Prepare separate Sushi and Whitepaper shortcuts with remembered dismissal, fixed labels on desktop and phone, and scoped browser storage that preserves existing pins across account changes and concurrent tabs.
- Production note IDs and release activation remain pending. This change does not publish a document or enable collaborative editing.
- Desktop adoption keeps the pins the previous desktop displayed: shortcuts to apps or targets that no longer exist are skipped instead of blocking the upgrade, misplaced icons move to free cells, and the original browser data stays untouched.

### Public Notes reader preparation (#1577, 2026-10-09)
- Prepare a read-only Notes window with public comments, document links and draft preservation when minimising or switching between desktop and phone layouts. Locking closes the document session.
- Notes remains disabled pending deployment and activation. The sushi recipe demonstration and desktop persistence foundations are validated locally; no recipe or Whitepaper is published by this change.
### Space Invaders direct play and fitted arena (#1580, 2026-10-09)
- Start Free play or Daily with one action, fit the arena and HUD to the available area, offer game fullscreen, pause safely when the terrain is too small, and retain locally checked replays when returning through the result menu.

### Live Radio playback recovery (#1575, 2026-10-09)
- Play live Audius and Jamendo tracks even when Onyx omits them from the station schedule, using the station's current track instead of incorrectly reporting that nothing is on air.
- Join tracks at the correct playback position without counting the current offset twice, and respect the next scheduled track's start time.

### A discreet Radio widget (2026-10-09)
- Radio opens as a compact floating player with artwork, track information and Play/Pause. Volume, stations, attribution and project links are available in its controls popover.
- Live playback honours the schedule’s starting offset when joining a track already in progress.
- Hide keeps the stream playing; the top-bar Radio button brings the widget back. Stop radio or locking Memba ends playback. The widget adapts to phones and follows the desktop theme.
### Official Memba OS community channels (2026-10-09)
- A quiet community News card appears once after 20 seconds on the desktop, waiting while booting, connecting, reviewing or signing a transaction, using a Meet room or Radio widget, or recently interacting. Presentation and dismissal are remembered on this browser; the card does not open automatically on phones.
- The official X account (@membaclub) and Telegram invitation stay available in News, Notifications and About → Community without connecting a wallet.

### Memba realm activity in the watcher channel (2026-10-08)
- The existing Discord watcher can report confirmed calls, package changes and realm events across the samcrew namespace: governance, games, feed, App Store, escrow and Launchpad. Financial alarms keep the same channel.
- Activity delivery resumes after restarts, retries outages, and sends a daily heartbeat. It starts with new activity; arguments and post contents are omitted.
- The backend build uses Go 1.26.9 and the patched HTTP/2 dependency to include the October security fixes.
### Official Memba X account (2026-10-09)
- Point Memba social links and share metadata to its official X account, @membaclub.

### Security (2026-10-09)
- Update the backend Go toolchain and both container build stages to Go 1.26.9, and golang.org/x/net to v0.60.0, to address the reported standard-library and networking vulnerabilities.

### Notes private-link privacy (2026-10-09)
- Capture eligible Notes link secrets before telemetry, remove their URL fragments, and redact Notes links from analytics and diagnostics. Production CSP permits the exact privacy scripts. This does not enable the Notes app.

### Connect 4 clock risk and Quick Play consent (#1559, 2026-10-08)
- The lobby, offer form and live game now explain that block-time deadlines can forfeit a stake after a network halt or stall, even when the player could not act.
- When the displayed balance leaves too little gas for Quick Play after a stake, Offer and Accept send the stake without adding a Quick Play session, matching the notice shown to the player.
- Market navigation keeps keyboard focus on its destination when an earlier focus effect finishes late.
### Dev Report repository catalogue
- Browse public tracked repositories by organisation, search, and open the contributor overview for one repository. Activity metrics remain unavailable until confirmed by the backend.
- Label the default leaderboard as Gno core; All repositories explicitly includes the available catalogue and persists in shareable URLs. Repository filters also apply to freshly merged PRs.
- Keep section navigation on one line in narrow OS windows. Hide legacy Gnolove on-chain data until its network provenance is verified, including in profiles and analytics.

### Connect 4 on gno.land mainnet (2026-10-08)
- Staked two-player Connect 4 in the Arcade on gnoland-1: both players stake the same GNOT and the winner takes the pot minus a 0.1 GNOT house fee; a draw or a void game refunds both stakes. There is no maximum stake. Connect 4 now has community reviews.
### A new folded M, Radio and a notification experiment (2026-10-08)
- Memba OS: the intro uses the new white and lavender folded M over a blue glow; the menu uses the same silhouette in each theme.
- Radio: guests can listen to the live Gno Radio schedule on Onyx, change station, control volume, and open track attribution, governance and source links. Playback continues while minimised and stops when the window closes.
- Notifications: an optional Gnotif Echo lab tests browser push on Onyx through a separate page and worker. It is disabled by default; real delivery must be checked before enabling it on the beta site.

### Akkadia's logo and gnoscope's new name in the storefront (2026-10-08)
- App Store: Akkadia shows its own logo instead of its studio's mark.
- mygnoscan is now listed as gnoscope, with its new address (gnoscope.com) and logo. Its reviews stay under the same pinned subject.
### Real logos on the classic App Store page (2026-10-08)
- The classic /apps page and its ecosystem directory show each curated app's and game's official logo, as Memba OS does; other listings keep their own artwork or monogram.

### Token Launchpad on gno.land mainnet (2026-10-08)
- The Tokens app now creates tokens and opens fair sales on gnoland-1, in the Launchpad realms published on 2026-10-08: the sales realm holds what sales owe and pays each exit to its recorded receiver, and a paused lane takes no new launch or order. The home cards, the Wallet and the classic token page point to it.
- NFT collections and the NFT market are published on mainnet but not open yet.

### Memba DAO on gno.land mainnet (2026-10-08)
- The Memba DAO window now opens the new governance (memba_gov), where seated members propose, vote and execute. It acts on an app only once that app is handed over to the DAO's bridge (Reviews first), and says which apps it governs.

### The App Store as a storefront (2026-10-08)
- Memba OS App Store: Discover is now a dark storefront with a featured-apps carousel, shelves for Essentials, Play on gno.land and Top rated by the community, and category chips that filter the results. The Availability filter and search stay.
- Memba OS App Store: every app has its own page with a banner, a large logo, rating, category and network badges, a screenshot gallery, About, and a side column with Open, Read realm source, facts and the "Before you open" notes. "More in <category>" lists related apps. The page opens in a larger window.
- Memba OS App Store: every app now has ratings and reviews, including independent projects with no registry listing. Reviews are on-chain and shared with the game pages for our own games. Reading is open to guests. Listings that are not approved still cannot be reviewed.
- Logos and screenshots appear once the store media is added; until then apps show a monogram and any images from their listing.

### Connect 4 Quick play by default (2026-10-08)
- Connect 4: Offer and Accept start Quick play in the same wallet approval as the stake. A line under each button shows it ("+ Quick play 4h, up to X GNOT/day") with a checkbox to decline it for that stake. The banner still offers "Start Quick play" for players who haven't staked yet.
- Until it ends, the session key signs moves in all the player's live games, including staked ones. Staking and resigning still ask the wallet.
- Budget: 5 GNOT a day of gas and storage, or what the balance holds after the stake when that's lower. If the balance can't be read, the budget stays 5 GNOT. If the account's sessions can't be counted, the stake goes out alone, so the 16-session limit can't make it fail.
- A closed Advanced popover holds the session length and "Sign every transaction in my wallet". Both choices are remembered on this device. Ticking the box pauses Quick play: a running session keeps its status, End and Forget controls until it ends.
- When the budget runs low, Renew replaces the session with a fresh one in one approval, since the chain can't top up an existing session. The confirmation names the revoke "End current Quick play session".

### Real logos and screenshots in the storefront (2026-10-08)
- Memba OS: official logos, covers and screenshots for our four games (Block Party, Space Invaders, BARRICADE, Connect 4) and the ten curated apps, with where each third-party asset came from and when it was taken. The files and the list that points to them ship now; they are not shown anywhere until the Arcade and App Store storefront windows adopt them in the next changes.
- Memba OS: a script to re-capture storefront screenshots from public pages, and a test that every listed file exists, stays within its size budget and carries no metadata.
### The Arcade as a storefront (2026-10-08)
- Block Party: merged numbers no longer show through translucent tiles after a fusion, including with reduced motion (#1579, 2026-10-09).
- Prepare optional onchain publication for completed Block Party Practice scores, with local recovery that preserves the current board.
- Prepare optional Free play score verification, immutable receipts and durable publication recovery. The service stays disabled pending migration and activation review (#1583, 2026-10-09).
- Barricade: add an opt-in, unranked fixed-position FPS prototype with deterministic local replays; Classic remains the default.
- Barricade FPS preview: prepare an original street and articulated silhouettes with instanced rendering, clearer impact/reload feedback, and an injected terminal result consumer with resumable run identities for future voluntary anchoring.
- Completed FPS results use the shared recovery check before optional wallet connection; failed local storage offers an export without claiming the result is saved.
- Memba OS Arcade: the lobby is now a dark storefront with a featured-games carousel, a capsule for every game, a Today's daily strip and a "From the community" shelf; Play is its own button on each capsule, and it is absent when a build cannot run the game.
- Memba OS Arcade: every game has its own page (/os/arcade/g/<game>) with screenshots once media lands, about, how to play, facts, and Play; a game this build cannot run says so instead of offering Play.
- Memba OS Arcade: ratings and reviews on game pages are on-chain and shared with each game's App Store listing, so a review written in one place shows in the other; reading is open to guests.
- Memba OS Arcade: a "Top rated by the community" shelf appears once a game has enough reviews.
- Memba OS Arcade: the Arcade window opens bigger (1120x760), and so does the App Store window. Game covers fall back to a colour and the game's wordmark until real artwork is added.
- Tests: end-to-end specs cover the storefront lobby, game pages, a narrow window and accessibility.

### A storefront look for the Arcade and App Store (2026-10-08)
- Reviews: the review signing path now accepts games and curated apps under pinned, permanent subjects (the review UI for them follows).
- Memba OS: new storefront building blocks (dark shell, featured carousel, cover capsules, screenshot gallery, detail layout, rating badge) for the Arcade and App Store windows to adopt (not shown anywhere yet).
- Memba OS: the Chakra Petch display font is bundled with Memba OS only (two small font files, OFL-1.1).

### Ops: the Launchpad watcher cannot fail silently (2026-10-08)
- An enabled Launchpad watcher that refuses its configuration now raises the MembaLaunchpadWatcherDown alert (memba_launchpad_watcher_enabled with no reading) instead of running silently unwatched.
### One Adena connection per page (2026-10-08)
- Wallet: Memba keeps one Adena connection per page instead of one per window, so opening apps no longer queues extra Adena reads, and a network switch shows the new network at once instead of waiting for Adena's event (or looking stuck).
### The Memba logo in Memba OS (2026-10-08)
- Memba OS: the menu button and lock screen show the Memba folded-M logo, in the brand colour of each theme.
### Wallet errors say what failed (2026-10-08)
- Feed posts, flags, reactions, listing cancels and app curation now show what actually failed (an untrusted wallet node, the wrong network, a locked Adena, the realm's own reason) instead of "Could not post. Please try again."; a cancel in the wallet stays silent.
- When Adena does not report its network, the message now says why: no answer in time, Adena's failure type, or no network named.
### Token names checked against the chain's characters (2026-10-08)
- Token creation now checks names and descriptions against the chain's own character tables, so text the ledger would refuse is caught before you sign.

### Faster Adena signatures and activation (2026-10-08)
- Memba asks Adena once per signature, while it rechecks the chain, instead of twice in a row. Adena answers as soon as the transaction is broadcast, so its result screen no longer needs Close.
- An address that has never sent a transaction goes straight to activation, without the login popup that could only fail. After activation, Memba waits for the network to record the key before it opens the login step, and a required activation finishes without reloading the page.
- A locked Adena is unlocked before Memba says it is open, and an address the network already shows as active is not activated again.
### Adena connects faster and says when it's stuck (2026-10-08)
- Connecting asks Adena for the account and the network at the same time, and wakes Adena while you open the connect window, so an approved, unlocked wallet skips the approval request entirely
- The sign-in challenge is fetched while the wallet is checked, not after it
- After 3 seconds the connect window says Adena's window may be behind this one or on another screen; when Adena never answers (a tab opened before an Adena update), it says so and offers to reload the tab instead of waiting forever
- When Adena closes its window or hits an error (another tab may have asked it something), Memba says that instead of a generic failure
- Cancel stops a connect still waiting for Adena: it no longer opens Adena's window or keeps the wallet connected afterwards
- Memba OS: Connect stays usable while a previous session resumes; a connect waits for the resume instead of opening a second request
- Classic top bar: the Connect button no longer passes the click event to the wallet as options

## [v7.8.0] — 2026-10-08

### Memba OS at memba.club, hiring with escrow, native multisig and signing you can check (2026-10-08)
<!-- categories: memba, network -->
- **memba.club is Memba's canonical address, and it opens Memba OS**: a desktop where DAOs, the wallet, multisigs and every Memba app open as windows, with a review sheet before every signature. memba.samourai.app now tells visitors that Memba moved to memba.club.
- **Hire with milestone escrow on gno.land mainnet.** The Market hires through `escrow_v4`, by address or from the curated Samourai Coop listing, and every contract has a shareable page showing only the calls your wallet can make.
- **Native Gno multisig.** Create a multisig from its members' public keys, sign its proposals without joining it, and broadcast with a chain check before any re-send.
- **Signing you can check.** One wallet request per action, a cancellation checked three blocks later, new addresses activated by a 1 ugnot self-send, and measured gas with capped deposits for profiles, usernames, the App Store and DAO calls.
- **Retired networks.** Pearl, Betanet, Topaz and Sapphire are gone from Memba; their old links open the same page on gno.land mainnet.
- This release covers everything merged since v7.7.0, listed below. Some sections describe features that stay off on gno.land mainnet until their contracts are published there; "Not on gno.land mainnet yet" lists them.

### Blog: seven articles on mainnet, Memba OS, escrow, multisig and signing (2026-10-08)
<!-- categories: memba -->
- Seven News articles: validator health on mainnet, creating a DAO on gno.land mainnet, Memba's move to mainnet, Memba OS, hiring with milestone escrow, native multisig, and what Memba checks when you sign.

### Signing works again with Adena's default mainnet node (2026-10-08)
- Adena 1.22 sends gno.land mainnet transactions through its own node, rpc.onbloc.xyz, by default. Memba stopped trusting that host on 10-06, so every wallet action (posting, profiles, DAOs, activation) was refused before Adena opened, and the Feed only said "Could not post". Memba trusts that exact host again.

### gnofly listed, and community games in the Arcade (2026-10-07)
- App Store: gnofly, a multiplayer plane game on gno.land, joins the ecosystem directory with its checked mainnet realm and plane NFT pricing (777 planes, 77 GNOT each at launch)
- Memba OS: the Arcade shows independent mainnet games under From the community as external links, with a note that Memba has not reviewed them and that some charge GNOT

### Onyx in the network menu, so Connect 4 can be played in Memba OS (2026-10-07)
- Onyx is offered in the network menu (Memba OS labels it as a testnet). Memba OS only runs on a network the menu offers, so Connect 4 (live on Onyx) could not be reached from the OS before.
- An old classic link such as /onyx/game/connect4 now opens the Connect 4 window in Memba OS instead of the classic page, and keeps Onyx as your network, so a reload stays there.
- The wallet-mismatch banner no longer offers to move Memba onto a testnet the wallet was left on; it asks to switch the wallet instead.
- The Connect 4 card on other networks says to choose Onyx in the network menu.

### Signing no longer waits forever on Adena (2026-10-08)
- Fixed: signing (including address activation) no longer waits forever when Adena never answers. After 45 seconds of silence Memba checks your account and, if it sent a transaction, says so and tells you to check its result; after 3 minutes it says what to check

### Arcade: Connect 4, staked two-player on testnet, with Quick play (2026-10-07)
- A fourth Arcade game: staked Connect 4 against another wallet. Both players stake the same GNOT and the winner takes the pot minus a 0.1 GNOT fee; every move has 90 seconds of chain time. The lobby lists open offers and live games as cards (anyone can open one to watch), and offers are posted with stake and duration presets. The board drops discs with a bounce, shows whose turn it is with a move-clock ring, and highlights the winning line.
- Testnet only: the game appears only where its realm is configured (Onyx today) and behind its own flag. Every move is signed in the wallet. Who moves first is drawn from a secret each player commits to and reveals right after the game starts; both reveals are sent automatically from the player's browser, so both should keep the game open for about three minutes after an offer is accepted.
- Quick play: one wallet approval starts a session (1h, 4h or 24h) limited to Connect 4 and 1 GNOT a day of gas and storage. Moves then sign without a wallet popup, while stakes and resigning still ask the wallet. If the session can't sign a move, the move goes to the wallet at once — straight away when less than 15 seconds are left — and ending Quick play revokes the session on chain.
- The transaction confirmation window stays readable in light themes and in Memba OS.

### Guest banner wording (2026-10-07)
- Memba OS: the guest banner says Connect to sign instead of Connect to vote, which only made sense over a DAO

### Dependencies (2026-10-07)
- Security: the HTML sanitiser (`dompurify`) is raised past its latest advisory (GHSA-p98j-92pf-mc4p, GHSA-6688-9rhm-gjv2)
- React 19.3, react-router 7.18.4, TanStack Query 5.104, Sentry 10.76, protobuf 2.16, zod 4.6 and the backend's SQLite driver 1.60.1 are current

### Alerts in Settings, Notifications (2026-10-07)
- Memba OS: validator and GovDAO alerts now live in Settings, Notifications. The Validators app's Alerts button and old Alerts links open them there, with your webhooks, contacts and daily report unchanged

### Sign-in loads only when you sign in (2026-10-07)
- Sign-in (Alerts, admin link) loads Clerk only when you sign in or are already signed in on this device, not for every visitor; if Clerk cannot load, Alerts says sign-in is unavailable and the rest of Memba keeps working

### NFT collections: network fee sized to the terms (2026-10-07)
- Creating an NFT collection asks a network fee sized to its terms, so collections with long links, symbols or many royalty receivers no longer fail for lack of gas

### Escrow: who decides disputes (2026-10-07)
- Once Memba DAO is escrow's admin, a contract's page states how members decide a dispute: within about 14 days, either a full refund to the client or payment to the freelancer minus the platform fee, otherwise the 31-day default applies
- A member voting on a dispute they are party to sees a warning

### Propose on Memba DAO's new governance (2026-10-07)
- Members file roster changes and app actions from the OS, reviewed decoded before signing; Memba refuses at review what the contract would refuse

### Vote, execute, join and pause on Memba DAO's new governance (2026-10-07)
- Once memba_gov and its bridge are published, members vote, execute an approved action, accept their seat invitation and pause an app for up to seven days from the OS
- An action Memba cannot read is shown raw, with no one-click YES; an app action runs only while the app still matches what was voted

### Memba DAO's new governance, read-only (2026-10-07)
- The Memba DAO window shows memba_gov, the contract that replaces the current DAO: its members, pending invitations, the voting rules read from the contract, and each proposal, decoded where Memba knows the action and shown raw otherwise, with its target contract flagged
- It turns on in a network once memba_gov is published there; until then the window says the contract is not published on that network

### Multisig: shared names (2026-10-07)
- A member who has not named a multisig sees the name given by the member who named it first, marked with who that is; their own name still wins, and an account they have not joined keeps a neutral label outside its own page

### Multisig: sign without joining (2026-10-07)
- Memba OS and Home: a member another member registered sees that account's proposals and can sign them at once; joining only keeps the account in their list (renaming also joins)
- The Multisig app, the Memba OS bell and Home count the proposals waiting for your signature; for an account you have not joined, they show only the count, and its proposals are read on the account's page

### Moderation and curation actions use current values (2026-10-07)
- Feed moderation and App Store curation: an action clicked right after the page changed now sends the values on screen, never the previous ones

### Signing: "nothing was sent" (2026-10-07)
- Memba OS: when a signature stops before the wallet (a failed read, a risen fee, a refusal), the sheet now says nothing was sent
- Memba OS: a signature whose wallet session ended or switched account while it was pending now settles, so nothing waits on it forever

### DAO analyst MCP server removed (2026-10-06)
- Removed the DAO analyst MCP server, whose analysis tools called a backend endpoint that does not exist

### Narrower content security policy (2026-10-06)
- Security: the content-security policy and the trusted RPC list no longer allow the third-party hosts only the retired test13 network used

### Memba OS: link GitHub from your Profile (2026-10-06)
- Memba OS: link or unlink your GitHub account from your own Profile window

### Launchpad fee keeper (2026-10-06)
- A fee keeper command sweeps the Launchpad sales fees to the treasury daily (or at 10 GNOT) through a gnokey key referenced by name, and pages when the sweep differs from what was owed

### Launchpad solvency watcher (2026-10-06)
- A solvency watcher in the backend reads the Launchpad sales and market books every minute and pages the pauser on a deficit, a fallen surplus or an unexpected view (off unless LAUNCHPAD_WATCH_ENABLED=1)

### Retired chains cleanup (2026-10-06)
- The analyst accepts only mainnet, Onyx and the test fixture network; the template compile gate runs on mainnet and onyx-1 (Pearl lane removed); the docs describe mainnet and Onyx as the chains in use

### Retired network: Pearl (2026-10-06)
- Pearl's network entry is gone from Memba; old Pearl links still open the same page on mainnet

### Retired network: Betanet (2026-10-06)
- Old Betanet links now open the same page on mainnet; the retired Betanet is gone from Memba's network list

### Retired testnets: Topaz and Sapphire (2026-10-06)
- Old Topaz and Sapphire testnet links now open the same page on mainnet; the two retired testnets are gone from Memba's network list

### Memba OS: execute GovDAO proposals (2026-10-06)
- Memba OS: a GovDAO proposal that reaches GovDAO's supermajority can now be executed (or, when No reaches it, closed as rejected) from its proposal window by any connected account, with a review of what it does and a check of the outcome on chain; GovDAO proposal windows show GovDAO's own voting-power shares. GovDAO votes and executions from Memba now carry a measured gas limit and a 1 GNOT storage-deposit cap, so votes no longer run out of gas and an execution can't charge its caller more than the review states

### Memba OS Tokens: open a fair sale (2026-10-06)
- Memba OS Tokens: open a fair sale for a new token (lots, a fixed or falling price, soft cap and window), checked against the Launchpad's rules and live terms before signing, with what a fair sale does and does not do stated before you sign (hidden until the Launchpad is published)

### Memba OS: short and zoomed screens (2026-10-06)
- Memba OS: menus, dialogs, review sheets and window buttons stay usable on short or zoomed screens

### Memba OS: Market and Tokens described truthfully (2026-10-06)
- Memba OS no longer describes Market and Tokens as places to trade NFTs and tokens, which mainnet does not offer; Market is described as hiring with milestone escrow
### memba.club is the canonical address (2026-10-06)
- memba.club is now Memba's canonical address. On memba.club, an old classic link (for example /mainnet/dao/…, /mainnet/feed/post/12) opens the matching Memba OS window; pages without a window, and links to testnets or retired networks, stay as they were. Prepares the retirement of memba.samourai.app: the content security policy allows Clerk on memba.club, and a service-worker kill switch is in place for the coming redirect
### Backend: unused Launchpad index removed (2026-10-06)
- Backend: remove the unused Token Launchpad index package; an indexer will return with the first feature that reads it

### Alerts: a true sentence without sign-in (2026-10-06)
- Alerts: when sign-in for alerts isn't set up on a site, the page now says so plainly and still lists the Telegram bots, instead of showing a configuration instruction; the Profile page no longer shows that instruction. The Telegram bot buttons are easier to read

### memba.samourai.app: Memba moved (2026-10-06)
- memba.samourai.app now shows that Memba has moved to memba.club, with a link to the same page there and a note on what this browser saved that does not move (saved DAOs, drafts, settings)

### Memba DAO: read-only while governance moves (2026-10-06)
- Memba DAO (v12) is read-only in Memba while it moves to a new governance contract: Memba OS and the classic DAO page show its seats, rules, proposals, votes and fees, but offer no proposal, vote or execution, say why, and no longer count its proposals as votes waiting for you

### Dependency security fixes (2026-10-06)
- Updated the backend's OpenTelemetry libraries to 1.45.0, which fixes vulnerability GO-2026-6505 reported by govulncheck
- Raised the floors of `source-map-js` (1.2.2, GHSA-68fv-2mgg-jv7q) in the frontend and the workspace packages, and `proxy-addr` (2.0.8, GHSA-jqcg-44mw-7w3h) in the workspace packages

### Memba OS: execute DAO proposals (2026-10-02)
- Members can execute an accepted proposal of a DAO made from Memba's template from its Memba OS window, through the review sheet: Memba checks membership, the execution window, the action and the fee before Adena opens, and confirms the member's own transaction on chain. The link to the classic page is gone.

### Memba OS: who voted, and what a multisig received (2026-10-02)
- A proposal window in Memba OS now lists who voted and how, read from the chain, for Memba DAO (every seat, with its points) and for DAOs made from Memba's template (every voter, with their voting power). Guests see it too.
- A multisig's window lists what it received and sent on chain, for guests too, names the proposal a send executed, and links each transaction on gnoscan; a validator's activity now says when a transfer was received.
- Transaction links open on gnoscan only for the networks it shows today (mainnet and staging).
- Fixed: in the Market, the ← Market lanes control stays visible and keeps focus while a lane's page loads.

### Memba OS: multisig receipts (2026-10-02)
- Fixed: Memba no longer sends a multisig transaction when its server cannot check the chain; it checks receipts on Memba's own node, with the public RPC as a fallback that can only confirm, retries over two blocks, says why a broadcast could not be recorded, and shows a recorded transaction as executed or failed instead of ready to broadcast.

### Memba OS: wallet activation and signing (2026-10-01)
- Fixed: activating a new address in Memba OS sends 0.000001 GNOT to itself: it costs only the network fee (about 0.002 GNOT) instead of locking a storage deposit, is reviewed in its own step with what Adena shows, and no longer opens the old confirmation window.
- Activating a new wallet from the classic page also sends 1 ugnot to itself, the network fee only, instead of writing to a profile and locking a storage deposit; its confirmation shows the transfer, and a cancel says nothing was sent.
- Fixed: "Reload to update" now finishes the update even when the page was opened with a hard reload, instead of failing with "The update could not start".
- The DAO vote and proposal reviews no longer show a gas limit: Adena sets the gas when it signs.
- Signing in Memba OS opens Adena sooner: Memba reads the chain and the network price together in one round instead of several, and the review sheet checks your wallet while you read it.

### Memba OS: signing in (2026-10-01)
- Fixed: signing in with Adena on another network now says so and offers to switch; after a switch Memba reads the account's key on the new network. Sign-in now says whether Adena declined, can't sign with a session account, needs an update, or the account must be activated, and tells a server outage apart from a refused login. Arcade and Block Party sign in the same way.

### Memba OS: multisig (2026-10-01)
- After you create a multisig, its wallet opens and the form cannot be sent twice; the Multisig app explains what a multisig is, and Fetch Key says how a member's key reaches the chain.
- Fixed: a multisig's page shows the name you gave it, instead of "Unnamed multisig".

### Memba OS: token claims (2026-10-01)
- Claim vested tokens and airdrop leaves from the Tokens window, with the airdrop manifest checked against the chain before any claim is offered.

### Memba OS: fair-sale actions (2026-10-01)
- Order in a fair sale, settle it, claim an order and release the creator's proceeds from the Tokens window.

### Memba OS: create a Launchpad token (2026-10-01)
- Create a Launchpad token in the Tokens window, with vesting allocations and an optional airdrop, paying the creation fee read from the network's live launch terms.

### Memba OS: Token Launchpad in the Tokens window (2026-10-01)
- The Tokens window shows Token Launchpad tokens, their fair sales, airdrops and vesting, and a member's balance and order, on networks where the Launchpad is published; elsewhere it says the Launchpad is not deployed there.

### Memba OS: Memba DAO treasury (2026-10-01)
- A Memba DAO seat holder can propose, from the Treasury tab, moving the Market's or the App Store's fees to the treasury the DAO's policy names; it is offered only while the DAO controls that application, and the tab says why otherwise.

### Memba OS: Adena (2026-10-01)
- When Adena has locked itself, signing in Memba OS asks you to unlock it in Adena's own window and then continues, instead of stopping with an error.
- The connect dialog shows Adena's official logo.
- The review sheet says that your wallet sets the fee it signs, usually lower than Memba's figure.

### Memba OS: review sheet (2026-10-01)
- Fixed: the Memba OS review sheet is wider on desktop and wraps long values, so every row shows what Adena should show without scrolling sideways.

### BARRICADE (2026-10-01)
- Fixed: the shop's To the wall button stays readable under the pointer, a Practice run is labelled Practice, and the 2.5D wave counter matches the status line.

### Memba OS: Memba DAO accepts applications natively (2026-10-01)
- A Memba DAO seat holder can propose accepting an application the DAO has been nominated to control, from that application's row in the DAO window's Overview, through the Memba review. Memba offers one acceptance at a time and confirms it from the member's own proposal on chain.
- Changed: the Memba DAO window no longer embeds the classic DAO page. Earlier versions of the DAO's contract are read-only in Memba OS, and the classic page still acts on them. Application details show their recorded state in plain words.

### Gnolove milestones (2026-10-01)
- Fixed: a Gnolove milestone description is sanitised like every other rendered markdown, so in-app links stay in the tab.

### Memba OS: DAO creation for guests (2026-10-01)
- Guests can fill in the whole DAO creation wizard in Memba OS and connect only at Deploy; the DAOs window lists the DAO deploys this browser parked, re-checked on the chain; the execution delay is worded truly, and a wallet's saved draft is never replaced unasked.

### Memba OS: App Store report, curator queue and listings (2026-10-01)
- Report an App Store listing from Memba OS, with its deposit and the five-report hide rule stated on both pages; a read-only curator queue shows pending listings, who decides, and how many reports hide.
- App Store submissions, edits and delists send measured gas limits and capped deposits, state the deposit, are checked on chain before the wallet, and count field limits in bytes like the registry.
- Submit an app, and edit or delist your listings, natively in Memba OS through the signing sheet, with the listing fee, deposit and network fee stated; guests can fill in a listing and connect to send it.

### Memba OS: multisig window (2026-10-01)
- Fixed: the multisig window no longer tells you that you are not a member when the address is a single-key account.

### Memba OS: DAO creation tells the truth (2026-10-01)
- Fixed: a DAO deploy the network ran and refused now shows as refused in the signing tray, instead of staying unconfirmed.
- Fixed: creating a DAO in Memba OS checks your balance for the network fee and the most the storage deposit can take, says when the deposit leaves your balance, always gives the DAO a valid address, and reports a deploy waiting for network approval the same way in the wizard and the signing tray.

### Memba OS: DAO sheets show and send the exact fee (2026-10-01)
- Fixed: Memba OS's DAO vote and proposal reviews now show the exact network fee, check it again just before the wallet opens, and send exactly that fee; a fee set in Settings is checked against what the network charges.

### Block Party: readable amber tiles (2026-10-01)
- Fixed: in Memba OS's light theme, Block Party's amber tiles keep their numbers readable.

### Curation inbox (backend, off until its key is set) (2026-10-01)
- Curation inbox (backend, off until its key is set): a collection's founder and the curation managers share a private, encrypted message thread per collection; who may read or write is read from the curation realm on the chain at every request, from a caught-up node, and the answer must name the expected chain and be at most a minute old.
- The curation inbox keeps messages 12 months: older ones are deleted at boot and then hourly.

### Memba OS: Profile templates visitors can see (2026-10-01)
- Changed: a Profile template now sets the tab order a visitor meets after Overview, and one column (simple) or two on wide windows; picking one keeps your sections, their order, hidden sections and links. Sections move only within their own tab, the order visitors see.

### Memba OS: native Quests window (2026-10-01)
- Added: the Quests window opens on a native hub: rank and XP recorded for a connected address, every quest browsable without a wallet, filters by category, difficulty and state, and the quests mainnet cannot complete named. A quest's page and the leaderboard open in the same window, and Back returns to the hub. On-chain quest attestation stays in the window for a connected wallet.

### Memba DAO: a proposal stays locked after an unknown outcome (2026-10-01)
- In Memba OS, a Memba DAO proposal stays locked after a vote or execution whose outcome is unknown, even across browser tabs, until you check it; a vote's lock lifts by itself once the chain shows the ballot or voting has closed.

### Memba DAO: proposals in plain words (2026-10-01)
- Memba DAO proposals are titled in plain words (for example "DAO channels · Accept the handover"), the classic page and Memba OS word the same facts the same way, and an old Memba DAO workspace address opens its window in Memba OS.

### Memba OS: a live meeting always stays in sight (2026-10-01)
- Fixed: a meeting in Memba OS stays connected when its window is covered, minimised, dragged off the desk or replaced by another sheet, and Memba always shows it then: a small player with the room code, Restore and Leave, so a live camera and microphone are never out of sight. Under a dialog, even with its window in front, the player shrinks to a label and Leave at the top of the screen, and Leave gives focus back to the dialog. Another window can no longer go full screen over a live meeting; Memba says why when it takes the screen back. Closing the Meet window, or locking Memba, leaves the meeting, and the window says so.

### Memba OS: the NFT window's own home (2026-10-01)
- The Memba OS NFT window has its own home. Where the Launchpad NFT ledger is deployed it lists the newest collections, newest first, reads each row strictly, and tells a failed read (with Retry) from data that breaks the ledger's rules; where the ledger is not on the network it says so instead of showing an empty list.

### Memba OS: a refused transaction is reported as refused (2026-10-01)
- Fixed: Memba OS says when the network ran a transaction and refused it (it did not take effect, and its network fee was still charged) instead of "not visible on chain yet", reads that outcome only from a node of the current network, and a refused send no longer holds the Send window.

### Rendered text: links and images read as written (2026-10-01)
- Fixed: an address inside a link or in code is no longer turned into a second link; a gno.land link written without https opens on the current network's gno.land site instead of a broken Memba address; a linked badge renders as one link; and an image that is not loaded shows as a link to it instead of a stray "!".

### Memba OS: Memba DAO in its own window (2026-09-30)
- Memba DAO opens natively in its Memba OS window: Overview (how decisions pass, open proposals, each governed application with its rules and who controls it), Proposals with a window per proposal, Members, and a Treasury that says the DAO holds and spends nothing and where application fees go today. Guests read all of it; the window re-reads the chain each minute and says when it shows a previous read.
- Members of Memba DAO vote on and execute its proposals from the proposal's window in Memba OS, through the Memba review: only choices the DAO would record, the exact network fee re-checked before the wallet, a warning naming the proposals an execution invalidates, and the result checked on chain.
### Native Gno multisig on memba.club (2026-10-01)
- Added: native Gno multisig on memba.club. Create a multisig from members' public keys, propose, collect signatures to the threshold and broadcast, with a chain check before any re-send.
- Native multisig: a transaction's bytes and hash stay fixed once it has its quorum; a proposal the chain refused while running is shown as failed with the chain's reason and closed; a refusal before execution keeps the signed transaction valid to broadcast again; and a node that could not answer is never read as the transaction being absent.
- Fixed: if the network's reply to a multisig broadcast is lost or times out, Memba keeps the warning, the transaction's hash and what to do next on the page, and the next press checks the chain before sending anything.
- Changed: Memba OS Multisig opens to guests. The app and any account's address and balance are visible, the chain says whether an address is a multisig, and a connect prompt appears only where your own multisigs, members and transactions would show.
- Changed: a multisig proposal's fee defaults to twice the network gas price for its gas limit instead of a fixed 1 GNOT, so it still pays if the price rises while signatures are collected; it can be changed until the proposal is made, and Memba sends nothing when a fresh price has outgrown the signed fee.
### Memba OS: the cooperation engine in About (2026-10-01)
- Added: About explains all 20 tools, their onchain and offchain layers, Memba DAO stewardship, and the proposed community fee and reward model through four inspectable views. Published sources and existing shared accounts open in new tabs; future wallet roles stay marked as planned.
- The short tour pauses while you read or interact and respects reduced motion. EVM and Bitcoin appear as parallel planned directions without release dates or order. A short manifesto and contribution/contact options explain the community vision.

### Memba OS: native Explorer window (2026-09-30)
- Added: the Explorer window opens on a native realm directory with the chain's current figures, search and paging, and a direct field for any realm or package path. A realm or a directory tab opens in the same window, and Back returns to the directory. The figures poll only while the window is in front.

### Memba OS: native Validators window (2026-09-30)
- Added: the Validators window opens on a native view of the consensus set (health, participation, uptime, search, a health filter and sortable columns) and of the registered candidates. A validator's page, Network, Hacker mode and Alerts open in the same window, and Back returns to the list. A figure the monitoring service did not give shows as missing, never as zero, and the window says which sources could not be read. It polls only while in front.

### Memba OS: review likes, flags, replies, edits and deletes at measured costs (2026-09-30)
- Fixed: likes, dislikes, flags, replies, and the edits and deletes of reviews and replies were sent with a flat 1 GNOT fee and no deposit cap. They now go out at a measured gas limit, with a fee read at the click and shown exactly before signing, a storage-deposit cap, and a fresh check, as the confirmation closes, that the review or reply still exists and is yours to change.
- Memba OS sends them through the signing sheet, which states the deposit each action locks and what a later undo or delete returns. Visitors can press every action; it asks for the wallet at that point.

### Memba OS: App Store reviews in the network's reviews realm (2026-09-30)
- Changed: App Store reviews live in the network's reviews realm (memba_reviews_v2 on mainnet), beside validator and profile reviews, with one shared author reputation.
- Fixed: reviews are read only from a node checked to serve this network, and a list that cannot be read shows an error, never "No reviews yet". One unusual character in a review no longer hides its whole page. A page of hidden reviews is stepped over, and "No reviews yet" appears only when the realm's count is zero.
- Fixed: posting a review states the network fee exactly before the wallet opens, and stops if the fee rose meanwhile. It also states the storage deposit (up to about 1.2 to 1.4 GNOT for the first review on a subject, less for a later one; a replacement locks only what its text adds; deleting returns a small part). It refuses text over 2,000 bytes before anything is sent, and sends at a measured gas limit with a deposit cap.

### Memba OS: an open News article survives a reload (2026-09-30)
- A News article open in Memba OS stays open after a reload or Back when another window is in front.

### Memba OS: News is a native window (2026-09-30)
- News opens in a native Memba OS window: the Blog, each article and the Changelogs, with the browser's Back stepping through them.

### Memba OS: warning labels readable in the light theme (2026-09-30)
- Warning labels in the light theme (testnet badge, "Target" tags, warning pills) now meet the WCAG AA contrast minimum.

### Profile: the earlier bio survives wallet activation, and unusable stored data can be replaced (2026-09-30)
- Profile no longer loses the earlier Memba or GitHub bio after wallet activation: an empty on-chain Bio counts as unset.
- An owner whose stored profile data Memba cannot show (too long, or a layout this version does not read) can replace it by entering a new value; the review sheet marks each replacement, and what is left empty is not touched. Clearing a Bio is not published while an earlier bio would show in its place.
- A draft is kept with the read it was made on, so fields its owner did not touch follow the chain in the draft, in Undo and in the saved copy. A layout saved by a newer version, or too large to read, is locked instead of overwritten.

### Links: a word such as `constructor` is not a network (2026-09-30)
- A link whose first part is a word like `constructor` no longer opens a broken page, and a feed post linking `/constructor/…` no longer shows as a Memba card.

### Signing: one wallet request per action, the reviewed fee, and what was observed (2026-09-30)
- Memba asks the wallet once per action and no longer reopens Adena by itself after a failure. When the network refuses a transaction, the Memba OS signing sheet says so with the network's reason, and that nothing changed and no fee was charged.
- Creating a DAO, in the classic page and in Memba OS, hands the wallet the fee shown in the review, keeps Deploy disabled until that fee has been read from the network, says when the figure is only an estimate because the network price could not be read, and stops before the wallet if the price rose or cannot be confirmed. The signing sheet now says that Adena shows the fee it signs, which can differ from Memba's figure.
- If Adena reports a cancellation after its window opened, Memba waits three blocks and compares your account: if nothing changed it says so ("Cancelled in Adena. Your account shows no change three blocks later."); if it cannot check, it says the outcome is unknown, explains why in the notifications, and keeps the action locked. A signature review on screen is never replaced by another request.

### Native multisig: a lost broadcast reply is recovered instead of sent twice (2026-09-30)
- If the network's reply to a broadcast is lost, pressing Broadcast again first checks whether the transaction is already on chain and records it, instead of broadcasting a second time and leaving the transaction marked as ready. The button says when it is checking the chain and when it is broadcasting.
- Known limit: a member on another browser does not have the earlier transaction hash; after such a lost reply their broadcast is refused by the network and the proposal stays ready until the member who broadcast first presses Broadcast again.

### Validators: a slow read is tried again, and a timeout is said in plain words (2026-09-30)
- A validator's page no longer fails with "The user aborted a request." when the network answers slowly: Memba tries once more and says so, and if that also times out it says "The network took too long to answer." with a Retry button.

### Reviews: moderation policy shown with every review list (2026-09-30)
- Review lists state how reviews are moderated when the reviews realm names its moderator: flags are recorded and never hide anything by themselves, every hide is a public chain event, and who the moderator is. When the moderator is the Samourai team multisig, the list also gives its grounds for a hide and how to appeal.
- The in-app Hide button is removed: the moderator acts by its own transaction.
- An App Store listing says its lister also moderates reviews only when the chain says so, and dates a link check only for the link that was checked.

### Memba OS: weighted DAOs open inside their window (2026-09-30)
- A weighted DAO such as the Memba DAO opens inside its Memba OS window, with its proposals, members and actions, instead of a notice linking out to the classic site. The DAOs list keeps its Create button inside a narrow window.
- A signature that finishes while another window is in front keeps its result. The DAO's contract is identified before any window reads it: a failed check says so and can be retried without disturbing other DAO windows, and the proposal pages of a weighted DAO point to its own window.

### Memba OS: Market home (2026-09-30)
- The Market window in Memba OS opens on its own home listing the Market lanes available on the current network. On gno.land that is Services, one click further than before, with a "Market lanes" control to return from a lane.

### Profile publishing and username registration: measured gas, deposit and fee (2026-09-30)
- Username registration from Memba ran out of gas on gno.land mainnet. It now sends a gas limit sized from measurements and is never retried.
- Profile publishing and username registration show the expected storage deposit, its cap and the exact network fee before the wallet opens, say that the deposit is not returned, cap the deposit per call, and pay the network gas price instead of a flat 1 GNOT. A review opens only on a gas price the chain reported at that click.

### Truthful reviews and community membership statements (2026-09-30)
- Validator pages no longer promise reviews "once the reviews realm goes live". Where reviews cannot be shown the page states why: the reviews realm is not available on the network, or it is deployed and the site has reviews switched off.
- About, the Memba DAO folder and the Candidature page read on chain who owns the DAO's community channels and say whether the DAO can admit community members: only when it owns the channels and no ownership return is staged.
- The join button reads "Write a #join post" everywhere, and "applications" are called #join posts.

### Onyx registered as Memba's testnet network (2026-09-30)
- Register Onyx (`onyx-1`), gno core's testnet on mainnet's code line, as Memba's testnet network. It stays hidden from the network selector and gates every Memba realm until realms are published there; it is reachable at `/onyx/…` and as a preview default.
- The sign-in refusal on a network the server does not accept no longer tells people to switch to Sapphire, a retired network.

### Raise build-tool security floors to patched versions (2026-09-30)
<!-- categories: memba -->
- Raise the frontend `undici` floor to 7.29.1, closing the WebSocket subprotocol denial of service (GHSA-rfgv-xxqx-mfg5) and the BalancedPool TLS certificate validation bypass (GHSA-w293-vg96-wgc3). It reaches the tree only through jsdom in the test environment.
- Give every `brace-expansion` release line its own floor at that line's patched version (1.1.21, 2.1.7, 3.0.9, 5.0.12), closing two stack-exhaustion denial-of-service advisories (GHSA-qhr7-859c-m2p7, GHSA-6j4f-fj2g-mc7p) and the related quadratic-time one (GHSA-q2hr-2g5m-vwhr). It is used only by lint and build tooling, and no consumer changes major. The lockfile is re-resolved so CI installs the patched versions.

### Dependency refresh (2026-09-30)
- Remove the unused Remotion video packages and the MSW mock server from the frontend; nothing imported them, and a clean install now pulls in about 200 fewer packages, webpack included.
- Update Clerk themes, three.js, React Three Fiber and typescript-eslint to newer patch and minor releases (bundles Dependabot #1409–#1411).

### Memba OS: native public Profile and visual editor (2026-09-29)

- Show public profiles from Gno with source-labelled legacy context, default assets and credentials, responsive layouts, and address-based share links. Feed author names open the same Profile window.
- Preview identity fields, images, links, templates and section order in a local draft with undo. Mainnet uses the live caller-owned profile realm for a versioned layout document; publishing stays off by default until wallet and gas rehearsal is complete.
- Lead with an Overview that discovers an address-owned Home realm and links to its original page. Separate checked DAO roles, published packages and linked GitHub activity, and indexed Feed posts and replies into source-labelled tabs with explicit coverage limits.
### Quests: retire unverified feedback claims (2026-09-29)

- Reject new `submit-feedback` quest claims on the server while preserving XP from historically accepted completions.
### App Store: shared classic discovery (2026-09-28)

- Search and filter onchain listings and independent projects with the same catalogue controls on the classic Store. Read bounded registry pages beyond the old 30-item ceiling and disclose partial results.
### Memba OS: native App Store review signing (2026-09-30)

- When app reviews are enabled, compose an onchain app rating inside the OS and review the exact PostReview call, its account, its expected storage deposit and cap, and its network fee in the signing sheet. Recheck the live listing before Adena opens, and keep the draft in the browser session, across a wallet connection, until the review is submitted. Report an unknown outcome as unknown: refreshing the reviews shows whether it was posted, and posting again replaces the rating and text. Existing review reads stay paginated; classic review management remains available.
- Keep the Store trust panel content-sized on desktop, keep the review form closed until it is opened or holds a draft, and give rating stars and review controls larger touch targets.
- Reject listing paths with dot or empty segments. Show a listing that is not live under its own name and status, never as curator approved.

### Memba OS: quieter Live and repeat welcome (2026-09-28)

- Show Live activity from the network selector on hover or focus, with an optional desktop widget in Settings. Replay the introduction and Connect or Guest choice on plain visits unless the local skip setting is enabled. Let the update notice collapse to a compact reminder.
### Memba OS: native App Store discovery (2026-09-28)

- Browse onchain listings and independent Gno projects in one native OS catalogue, with searchable categories, network status, provenance and app detail windows. The Store remains useful to guests when the registry is unavailable.
- Read registry pages beyond the first window and show an explicit error or incomplete-results notice when discovery cannot cover the full catalogue. Match editorial projects by verified realm path so a copied website URL cannot hide an independent project.

### Memba OS: classic bundle guard (2026-09-28)

- Keep the flag-off bundle check strict while allowing the exact classic page CSS selectors used when Arcade and Explorer are embedded in OS. Continue rejecting additional OS styles, chunks, fonts and brand assets.
### Memba OS: Learn production QA (2026-09-28)

- Point PeerDev cards to the explanatory lesson slides, correct the setup directory guidance, and label local and staging examples before users run commands.
- Keep keyboard focus on a persistent playlist control, let users unload the video, and make Learn actions easier to tap on a phone.

### Memba OS: About and Feedback production QA (2026-09-28)

- Show actual open feedback issues instead of pull requests, route submission through the existing GitHub templates, and disclose when GitHub sign-in is required.
- Distinguish an empty on-chain feedback board from failed reads, offer retry, and improve Feedback keyboard, mobile, contrast and error states while deferring inactive window reads.
- Retire unverified feedback quest claims without removing server-recorded historical XP; hide the retired quest from prospective catalogs and reconcile rejected local-only rewards across open quest views after sync.

### Memba OS: Dev Report production QA (2026-09-28)

- Align PR Report counts, narrative and exports with the selected period, team, repositories and status; make unavailable and empty data states distinct across AI Reports, milestones, boards and contributor profiles.
- Keep Notable board items visible when live statuses outgrow board metadata, repair AI report deep links and Markdown exports, and use local calendar dates in contributor heatmaps.
- Disclose built-in team rosters and completed milestone context, pause inactive window polling, restore page metadata when switching OS windows, and keep large report payloads out of browser storage.

### Memba OS: News production QA (2026-09-28)

- Give each published Blog article a crawler-visible title, description, canonical URL and structured data on classic and OS routes; keep the OS sitemap and robots file on the OS host.
- Make Blog and Changelogs reachable from each other, restore keyboard focus and page metadata through OS window changes, improve narrow-screen filters and contrast, and link to the full changelog.
- Update dated testnet launch guidance in six articles and show revision dates while preserving original publication dates. Bound and verify optional on-chain Blog reads, and ship a compact changelog digest instead of the full source file.

### Memba OS: Explorer and Directory production QA (2026-09-28)

- Verify the chain served by every Explorer RPC fallback and Directory token-factory read, keep verified token results separate from best-effort caches, bound source reads, and disclose partial listings and file caps.
- Keep search, detail URLs, network switching and contributor links consistent; make mobile Directory cards, DAO search and source drawers readable.
- Distinguish empty results from RPC outages, stale metrics and unverified editorial paths, with retry and accessible controls.

### Memba OS: Quests production QA (2026-09-28)

- Keep Quest Hub filters through detail visits, contain verification state to the current wallet and quest, refresh claim status, and make the leaderboard and reviewer queue usable in narrow windows.
- Restrict verified rewards to claims the server can substantiate, including deployment proof type and historical XP provenance; block approval of pending retired claims and keep specialized deployments and faucet claims visible as coming soon.
- Make candidature prompts use verified XP with clear loading, unavailable, and retry states; label local XP after a failed server refresh, guard attestation reads against RPC failure, and keep inactive OS windows from polling.

### Memba OS: Validators production QA (2026-09-28)

- Keep consensus, signing and operator reads on one verified chain and RPC snapshot; bound pagination and detail requests, scope caches, and cancel work when the window closes.
- Pause Hacker polling in parked windows, distinguish stale telemetry from a live healthy sample, and correct peer and incident claims.
- Preserve roster filters through profile visits, explain empty results, improve candidate navigation, copy controls and narrow-window layouts, and avoid unsafe or private RPC links.

### Memba OS: Arcade production QA (2026-09-28)

- Keep Block Party input inside its active game window, preserve paused runs through OS minimising, and make all three games usable in narrow windows.
- Require finished server-replayed runs before awarding Daily scores or streaks; make Arcade attestation retries durable and distinguish an exact on-chain result from a superseded run.
- Clarify which game scores are local, server verified, or on-chain, and improve game focus, sharing feedback, and wallet sign-in recovery.
- Keep Barricade's playfield and start controls visible on short portrait phones with a concise game introduction.

### Token Launchpad: creation event identity validation (2026-09-28)

- Validate raw Launchpad token creation events before future indexing, including the emitting realm, canonical token and registry identities, creator checksum and duplicate attributes. Parse successful `/block_results` deliveries with exact event positions, while withholding any public record or inferred launch time.
- Check `/status` chain identity and synchronization state, and cross-check `/block` metadata against the full header before using its reported block, parent hashes and timestamp in future Launchpad indexing.
### Memba OS: gated onchain App Store reviews (2026-09-28)

- Read App Store reviews inside the native detail window when app reviews are enabled and the network's reviews realm is live. Keep wallet authorship distinct from proof of app use.
- Page through visible reviews after moderation, show the full onchain review count, and calculate decimal ratings from the exact sum. Offer retry when a review read fails.

### Memba OS: native Settings (2026-09-27)

- Give Settings a native OS window with desktop appearance, wallpaper and icon size controls, honest notification availability, read-only network details, local gas defaults, account status and About access. Reset only disposable local UI data after confirmation, preserving unsent drafts, saved recipients and send locks.
### Memba OS: shell production QA follow-up (2026-09-27)

- Keep lock and wallet dialogs keyboard-contained; restore focus after menus and search, support keyboard window positioning, and fit short-landscape phones.
- Partition saved windows and signing state by member and network, preserve layouts through wallet identity changes and lock/unlock, retain background page state and navigation, and prevent stale layouts and high windows from covering dialogs.
- Clear account-scoped window layouts when Settings resets local UI data, while retaining drafts and send locks.
- Record the cross-perspective production QA findings and feature-by-feature audit queue.

### Memba OS: Settings production QA (2026-09-27)

- Keep stored gas defaults within supported call and deploy limits, with clear validation in OS and Classic Settings.
- Make reset clear the live layout and chain-scoped name caches, contain keyboard focus, and keep its actions reachable on small screens.
- Correct Settings section navigation, cross-tab gas updates, network switching and feature availability copy.

### Memba OS: Wallet and Send production QA (2026-09-27)

- Keep balances tied to the active wallet and mark unavailable RPC results as unknown, so Send cannot use stale funds.
- Hold each transfer's recovery record across tabs until its transaction is confirmed, and show a direct status check for submitted or uncertain outcomes.
- Recheck the network fee before signing, reject ambiguous amounts, clarify recipient storage and copy actions, and improve form accessibility and mobile wallet guidance.

### Memba OS: DAOs production QA (2026-09-28)

- Read version-2 votes across pages and release verified vote locks; keep confirmed proposal receipts until the member starts another proposal, and keep proposal availability current as deadlines pass.
- Retain proposal recovery when a wallet returns only a hash, instead of identifying a different same-title proposal as this transaction's result.
- Clarify DAO capabilities and proposal errors, avoid unreliable list tallies, and constrain chain-supplied profile links.
- Make DAO tabs, wizard choices and member editing usable by keyboard and in narrow windows; offer draft discard and accurate storage feedback.

### Memba OS: Multisig production QA (2026-09-28)

- Distinguish verified native transactions from unconfirmed or legacy hashes, and show submitted signatures separately from verified ones. Keep legacy and unreleased native actions read only, including direct proposal URLs and home signing actions.
- Reject ambiguous GNOT and nonpositive token amounts, contain signing review focus, and block cross-network or unknown-message signing.
- Keep completed transaction details reachable, show partial reads with retry, refresh account data after changes, and fit narrow account and creation windows.
- Omit large signature and sign-body payloads from transaction lists while retaining them in the full detail read.

### Memba OS: bounded guest access (2026-09-27)

- Keep public App Store browsing open while requiring a signed-in OS member session for publisher and curator windows. Check that session again immediately before any OS wallet broadcast, including actions in public classic pages, and stop queued signing reviews if it ends. Describe guest access without promising private account reads.
### Memba OS: native Feed home (2026-09-27)

- Read and post from a native Feed window, with OS-session-gated writes, honest loading, empty, error and unavailable states, and the existing detail and moderation pages still available in their windows.
### Memba OS: recent on-chain activity (2026-09-27)

- Open a read-only Live window for a recent, diversified sample of indexed transactions and see the newest item in a quiet desktop ticker. Loading, empty, relay error and unsupported-network states are distinct; transaction links use a supported hash and chain.
### Memba OS: Terminal and Learn beta (2026-09-27)

- Explore deployed Gno realms, source, functions, package paths and balances from a read-only Terminal. Draft a realm in a locally saved, syntax-highlighted editor and learn with PeerDev lessons in the Learn app. The beta does not execute or deploy drafts.

### Memba OS: Terminal production QA follow-up (2026-09-27)

- Keep drafts in sync across tabs and stop stale saves from erasing source; make Reset restore a matching realm path and package. Improve editor contrast and phone scrolling, keep the command prompt above the dock, and keep resized windows in view.
- Reconcile a draft when the editor mounts so a change from another tab cannot be missed before its storage listener starts.
- Verify the chain identity of each RPC endpoint before Terminal reads it, including fallbacks. Give missing paths and connection failures concise messages, offer a working example, command recall, and a direct deployment lesson from Build.
### Memba OS Meet (2026-09-27)

- Add a guest-accessible Meet window for starting and joining Visio calls, keep an active call mounted while navigating, and keep invitation codes out of Memba URLs and telemetry.

### App updates: reload when ready (2026-09-26)

- Tell open beta and classic tabs when a new version is ready. Reload only when the user chooses, and keep the action disabled during wallet requests.
### Feed: community join flow (2026-09-26)

- Show posting limits and helpful cooldown feedback, invite first posts, and let people apply for Memba DAO community membership with a public #join post. Keep an existing Feed draft when a join link opens its window and show recent applications with the scan limit disclosed.

### Memba OS colour-scan fixture (2026-09-26)

- Keep the test's infinite spinner moving without fading its text below accessible contrast during the colour scan.

### Mainnet indexer relay guard (2026-09-26)

- Verify the relayed indexer's indexed tip belongs to `gnoland-1` before forwarding GraphQL reads, fail closed when identity is unavailable, and give the relay a dedicated rate limit ahead of Memba OS Live.

### App Store: one catalogue (2026-09-26)

- Show live on-chain listings first and hide matching static cards by verified realm path or web address. Keep off-chain tools and unmatched projects discoverable, add Bubble Rumble as an external game, and link Kourt only to its verified mainnet realm.

### Memba OS: Arcade lobby (2026-09-26)

- Add Games, Your runs and Daily board to Arcade, linking its three playable games and stating when scores are unavailable. Give BARRICADE a large game window and clarify Block Party's unreachable target message.

### Memba OS: honest token and NFT availability (2026-09-26)

- Explain when token and NFT screens are implemented but their required realms are unavailable, or an NFT build flag is off. Keep unavailable actions gated. Update the shared classic home and token and collection copy on both public sites.

### Memba OS: About window (2026-09-26)

- **About Memba OS opens as a system window:** it identifies the current build and selected chain, explains the experimental Public Beta, and links to Samouraï, the blog, feedback and source. Founder manifesto text awaits owner review.

### Repository documentation reflects the deployed classic and OS beta (2026-09-26)

- Clarify which features are implemented, deployed on mainnet, enabled by build flags or still planned across the README, roadmap and frontend and deployment guides. Record the two public sites and the narrow founding DAO release without changing application behavior.

### Memba OS: beta identity (2026-09-26)

- **memba.club has its own indigo identity:** approved icons, an Aqua share card and installable-app details, with canonical links that follow each desktop path in the HTTP response. Classic identity and assets remain unchanged.

### Memba OS: compact route loader correction (2026-09-26)

- **Route loaders keep their logo hidden inside OS windows:** override the logo wrapper's inline layout and cover that layout in the regression probe. Classic loaders retain their existing appearance.

### Memba OS: Aqua foundations inside every window (2026-09-26)
<!-- categories: memba -->
- **Memba OS windows show Memba pages in Aqua:** one theme, self-hosted typography, compact route loaders and visible keyboard focus. Charts follow the window theme; maximized windows stay below the guest banner. Accessibility scans cover the classic pages, including Arcade and Feedback, and wait for every visible loader without hanging on persistent animations. Classic production styling stays unchanged.

### Memba OS: the NFT window gets its own home (2026-09-26)
<!-- categories: memba -->
- **The NFT window no longer opens empty.** Its old page only redirected to the marketplace, which now lives in the Market app. On gno.land it says the NFT launchpad isn't available yet and points to Market; on test networks it offers Browse NFTs (in Market), Create a collection and Your studio. The first app window built natively on the new Memba OS kit. Warning notices use readable body text on their tinted surface in both themes.

### Memba OS: a kit for native app windows, and apps go native by folder (2026-09-26)
<!-- categories: memba -->
- **An app becomes a native Memba OS window by adding one folder** (`src/os/apps/<app>/native.tsx`), found at build time and loaded lazily, so several apps can go native in parallel without touching a shared file. A native window receives the same gated fallback a page window shows today, so a guest still gets "Connect a wallet" on wallet-only pages.
- **A shared kit for those windows**, built to the mockup: the sidebar window, a table with sortable headers, a pager and a labelled open button, stat cards, segmented controls, filter chips, pills, the connect bar, card grids, a switch, and one loading, empty, error and "not on this network" state. Aqua tokens only, light and dark, sized by the window rather than the screen.
- Memba OS only (memba.club): nothing changes on memba.samourai.app, and the bundle gate still finds no Memba OS code in a production build.
### Memba OS keeps you in the OS, and the marketplace gets its own Market app (2026-09-26)
<!-- categories: memba -->
- **Switching network from a page inside Memba OS reloads Memba OS on the new network** instead of dropping you on the classic site. Outside Memba OS nothing changes.
- **Links to the old dashboard or home page land on the Memba OS desktop** (NotFound, the DAO list, candidature and multisig creation used them) instead of leaving the OS.
- **A Market app owns the marketplace** (escrow Services, NFT and token trading, agents), owner decision 09-25. It used to live inside the NFT app, where the live Services lane was hard to find. Links to `/marketplace/...` and `/services` open the Market window.

### Dev Report and validator data stop depending on the lapsed gnolove.world domain (2026-09-25)
<!-- categories: memba, security -->
- **Validator monikers, uptime, incidents and scores load again.** The monitoring default moves to Samourai's own gnomonitoring host, `https://gnomonitoring.samourai.live`, which serves every endpoint Memba reads for `gnoland-1` with the same response shapes.
- **gnolove.world is no longer trusted anywhere.** The domain lapsed, so whoever re-registers it would receive Memba's requests. It is gone from the monitoring allowlist, the default gnolove API URL and the `connect-src` of both CSPs (`netlify.toml`, `index.html`). A unit test fails if it comes back.
- **A stale deploy override cannot bring it back.** `VITE_GNOLOVE_API_URL` and `VITE_GNO_MONITORING_API_URL` now only accept exact allowlisted hosts (plus `localhost`); any other value falls back to the default with a console warning.
- **Dev Report points at `https://gnolove-api.samourai.live`.** That host has no DNS record yet, so the Dev Report keeps showing its existing "unavailable" state until it does; the queries do not retry network errors.

### The Marketplace entry follows the live Services lane, and the realms notice says what is not available (2026-09-25)
<!-- categories: memba -->
- **Marketplace is no longer badged "soon" once escrow Services is live.** The entry keyed off `VITE_ENABLE_MARKETPLACE` alone, so a network with `VITE_ENABLE_SERVICES` on and escrow allowlisted (gno.land mainnet today) could show "Marketplace · soon" over a working lane. The desktop sidebar, the mobile More sheet and the home tile now treat a live Services lane as a live Marketplace, and `/marketplace` already lands on the Services lane when it is the only live one. Without a live Services lane nothing changes.
- **The realms notice names features, not realms.** On gno.land it now reads "Memba's channels and candidature are not available on gno.land yet": the channels realm is on chain but open only to its publisher, and candidature is not deployed. Feed and quests work on mainnet and are not named.

### The mainnet governing DAO can vote (2026-09-25)
<!-- categories: memba, network, security -->
- **Members of the mainnet governing DAO (`gno.land/r/samcrew/memba_dao`, v12) can propose adapter acceptances, vote and execute from Memba on gno.land.** Every call keeps its measured gas limit and storage-deposit cap, the pre-sign re-reads, the one-open-acceptance rule and the live wallet check.
- **Only that DAO is released.** The mainnet write hold stays for every other weighted DAO: the release matches chain, contract version and realm path exactly, so another v12 realm, an older version or a look-alike path on gno.land stays read-only.
- **A wallet on another chain than the page's is refused** by the weighted DAO's own check as well as the shared signing guard.

### Memba OS boots like an old computer (2026-09-25)
<!-- categories: memba -->
- A first visit to Memba OS opens with a short boot: a power-on self-test types out what this browser knows (the network, whether a wallet is installed, the desktop items, the apps), collapses into a bright line, and that line opens into the lock screen like a warming CRT. It lasts about two seconds, a click or any key skips it (without pressing anything underneath), and it never plays again, on a shared link, or when the device asks for reduced motion.

### A build with an http backend URL now fails (2026-09-25)
<!-- categories: security, build -->
- **The production build refuses a plain-http backend.** memba.club was built with `VITE_API_URL=http://memba-backend.fly.dev`: the browser blocks http calls from an https page, so signing in failed with "Failed to fetch". `npm run build` (CI and Netlify production builds) now fails when `VITE_API_URL`, `VITE_GNOLOVE_API_URL` or `VITE_GNO_MONITORING_API_URL` is set to anything but https; loopback http stays allowed for local e2e builds. The beta site's value was corrected to https.
### Weighted DAO v12: adapter acceptance, ballots and execution on test networks (2026-09-24)
<!-- categories: memba, network -->
- **Hand an application over to the DAO.** Each adapter card reads its target's current and pending authority and says whether it is awaiting the publisher's nomination, ready for the DAO to accept, nominated but refused by a host precondition, or already controlled by the DAO. When ready, a member can propose the acceptance (`Propose<Adapter>Accept`); it is re-checked before signing, and only one acceptance can be open at a time because executing any application action invalidates every other open proposal. After an acceptance executes, the page reads the target again and reports the handoff.
- **Hand the targets over in the recommended order.** The adapter cards are numbered in the handoff order (market config first, escrow last), the next target the DAO does not control yet is marked, each card says what changes once the DAO accepts it, and the page shows the path of an acceptance: propose, 6 points from at least 4 people and 24 hours (or 5 developers and 72 hours), then execute.
- **Vote and execute with your ballot in view.** Vote buttons follow your own ballot: nothing until it is read or if you are not eligible, never the choice you already cast, and a change allowed until voting closes. Execute first lists the open proposals it will invalidate.
- **Measured costs.** Every call carries a gas limit and a storage-deposit cap sized from measurements of the generated realm (1.5 × the highest measured value): about 2.1–2.3 GNOT per acceptance (4.34 GNOT for escrow), 0.04 GNOT per ballot. The confirmation shows the exact cap, and caps above 10 GNOT are refused.
- **Mainnet stays on hold.** On gnoland-1 no transaction is built for this contract and every control stays disabled, even for a connected member. On top of the shared wallet-network check before signing, a wallet on gnoland-1 is refused for these calls. Role and key-recovery proposals for this contract version come later.

### Read the mainnet weighted DAO (2026-09-24)
<!-- categories: memba, network -->
- **The weighted DAO workspace reads the mainnet governing DAO contract (`memba-weighted-host/v12`).** It shows the ten fixed application adapters (market config, reviews, quests, arcade, App Store, escrow on `escrow_v4` with its fee-recipient rotation, badges, feed, channels, feedback) with their targets, successors and categories, and each proposal's category, operation and the target state frozen when it was proposed. Routine and financial proposals are shown as ready as soon as they qualify; critical ones keep their 24 hour and 72 hour routes. Open proposals warn that executing them invalidates every other outstanding proposal.
- **Strict by version.** Versions 1 and 2 keep their exact contracts; unknown versions, unknown adapters or operations, and any category the contract would not assign are refused, never shown as prose. Tests use verbatim reads of the generated realm run on the gnoland-1 Gno version, with a proposal for every operation the contract can encode.
- **One entry point.** Opening a weighted DAO from the DAO pages goes to its workspace.
- **Your own ballot, read-only.** With a wallet connected, each proposal says whether you voted (and how), have not voted, or are not eligible, using the electorate frozen when it was proposed. Weighted DAOs now appear in Quick Vote and the home action inbox as read-only items that link to the workspace, with no vote buttons. Invalidated proposals say which proposal or pause invalidated them, and at which block.
- **Hard to spoof, hard to break.** Text copied from target realms (app paths, reasons, room names, person IDs) shows hidden and direction-changing characters as `[U+XXXX]`. A single proposal Memba cannot validate is listed as "Unreadable proposal #N" while the rest of the list stays readable.
### Multisig import and lists stick to the right members and network (2026-09-24)
<!-- categories: memba, network -->
- **Invited members can import a multisig by address.** Import by address said "You are not a member" to anyone who had not joined yet. Any address in the multisig's key set can now load it; other addresses are still refused.
- **The multisig hub and the Home sign actions only show the active network.** They listed wallets and pending transactions from every chain, so testnet transactions could appear as things to sign on mainnet.

### Activity bot refuses mainnet (2026-09-24)
<!-- categories: memba, network -->
- **Operator tool fix: the testnet activity bot no longer defaults to gno.land mainnet.** The mainnet cutover had switched its default chain and RPC to `gnoland-1`, so a run without flags targeted mainnet.
- `-chain-id` and `-remote` are now required, and the mainnet chain ids `gnoland-1` and `gnoland1` are refused with a clear error.

### Feed reactions load in one request per page (2026-09-24)
<!-- categories: memba -->
- **A feed page no longer spends one API request per post on reaction counts.** Each post asked for its own counts, so a long page used up the shared per-minute request limit and other calls started failing.
- Reaction counts for the posts on screen now load together in one request (split into groups of 100). Reacting still refreshes that post's counts, and a failed load shows a retry button on each affected post.

### Leaderboard names can't be faked (2026-09-24)
<!-- categories: memba -->
- **The leaderboard shows each player's registered gno.land username, or a short address.** It used to show the free-text profile title, so anyone could set a title like "@alice" and appear as someone else.
- Names are looked up only for the page you are viewing and cached. If a lookup fails, the address is shown.

### GitHub links on profiles are verified (2026-09-24)
<!-- categories: memba -->
- **New GitHub links on profiles are verified.** Before, "Link GitHub" checked the account but the page then saved the link itself, and any wallet could set any GitHub URL through a profile update. Links saved before this change are kept as they are.
- The server now saves the link for the signed-in wallet once GitHub confirms the login. The link flow is tied to the wallet that started it, so a shared callback link can't attach someone else's GitHub account to your profile. Profile edits can only remove the link (Unlink GitHub), and the GitHub field is gone from the profile and validator edit forms.
- If your wallet disconnects during the GitHub redirect, the callback page waits for you to sign in again, then finishes linking.

### Linking GitHub no longer erases the rest of your profile (2026-09-24)
<!-- categories: memba -->
- **Linking or unlinking GitHub kept only the GitHub link.** Your bio, company, title, avatar, X handle and website were blanked on every link, unlink or deferred link.
- A save now keeps every field it doesn't change. If your current profile can't be loaded, nothing is saved rather than blanking the other fields.

### Quests that need undeployed realms say so on mainnet (2026-09-24)
<!-- categories: memba, network -->
- **DAO Member, Applicant and Token Minter could never complete on gno.land mainnet.** Their checks read `memba_dao`, `memba_dao_candidature_v3` and `tokenfactory_v2`, none of which is deployed on `gnoland-1`, and the failure read as "requirements not met", so people kept retrying.
- These quests now show "Not available on this network yet" and offer no verify button on networks without their realm.
- The backend now tells a missing realm apart from an unmet quest: it answers "not available on this network yet: <realm> is not deployed" instead of "requirements not met".

### Signing needs the wallet to name this page's network (2026-09-25)
<!-- categories: memba -->
- **Memba now asks Adena for its network right before sending it any transaction to sign, and refuses unless it matches the page.** The old check compared a chain id saved at connect time and skipped the comparison when that id was empty. A wallet that reported no network, or had switched network without telling the page, could then sign a realm call for another chain, where the same realm paths exist.
- **You now see why the request stopped.** A wallet that reports no network, is on another network, or reports two different networks for its account and its connection gets a message naming the network to switch to (for example "switch Adena to gno.land (gnoland-1) and try again"). A locked Adena is asked to unlock, a disconnected one to reconnect, and an Adena account other than the connected one to switch back. Nothing reaches the wallet, and the action is reported as not sent rather than as an unknown outcome.
- **A retry never hides an earlier attempt.** If the wallet check refuses while Memba retries a request whose first reply was lost, the error says the outcome is unknown, so you check the transaction before sending it again.

### Escrow on gno.land mainnet: contract screens, hire by address, canary runbook (2026-09-24)
<!-- categories: memba, network -->
- **`gno.land/r/samcrew/escrow_v4` is allowlisted on mainnet.** It was published at height 299934 and enabled at 299936; its `realm-versions.json` record carries the publish tx and the state read the same day (not paused, no contracts, no liabilities). This changes nothing users see until the owner turns on `VITE_ENABLE_SERVICES`, which stays off in production. Every other network keeps escrow gated, and `escrow_v3` stays unlisted on mainnet.
- **Every escrow contract has its own page**, `/:network/marketplace/services/contract/<id>`, reachable from the Services lane and shareable. It shows what the realm reports (both parties in full, milestones with status, amounts and deadlines, totals, the fee terms) and only the calls the connected wallet can make in that state, as the realm's guards allow them: the client funds (sending exactly the milestone amount), releases, disputes, cancels and archives; the freelancer marks a milestone delivered or disputes it; anyone refunds a stale milestone, settles an expired dispute or expires a never-funded contract once the realm's pause-adjusted deadline has passed. While escrow is paused, funding is refused and every other call waits until exits reopen. Each call goes through the confirmation dialog and is never re-sent; when its outcome is unknown the page offers nothing until the contract is read again.
- **Hire by address.** A client can hire someone they already know: freelancer address (checksum-checked), title, description and milestones in GNOT, checked exactly as the realm checks them, with what the contract commits spelled out (per-milestone escrow, the storage deposit refunded on archive, the fee at release, at most 5 open contracts). Once created, Memba opens the new contract's page with a link to share with the freelancer.
- **One curated listing: Samourai Coop — dev services.** The Services lane shows it, marked "Curated by Memba", with the freelancer address in full and "Quote per project" instead of a price. Its Hire button opens the Hire by address form with that address locked and the title prefilled; the client writes the milestones and amounts agreed with the team. Curated listings live in `lib/marketplace/curatedServices.ts` and change only through reviewed pull requests.
- **Freelancers can find their contracts.** escrow_v4 lists contracts by client only, so the shared link is the dependable path. On mainnet the Services lane also lists "Contracts where you are the freelancer", found through the tx-indexer's `ContractCreated` events and each read back from the realm before it is shown.
- **The v2 marketplace lanes never run on mainnet.** Their Services lane is the design seed catalogue with placeholder sellers, so `VITE_ENABLE_MARKETPLACE_V2` now takes effect only on test networks; on gno.land mainnet the v1 lanes stay whatever the flag says.
- **The Services lane shows when escrow is paused.** With the lane on, it reads the realm's pause state and says when new contracts and funding are refused (or when the state can't be read), and keeps hiring disabled until the realm takes new contracts.
- **Canary runbook.** `docs/ESCROW_MAINNET_CANARY.md` walks one minimum-amount contract between the owner's two wallets through create, fund, complete, release and archive in the Memba UI, with the reads expected after each step, `gnokey` commands as fallback, stop conditions, rollback (flag off, admin pause) and what to monitor.

### The "not on this network yet" notice names only what is missing (2026-09-24)
<!-- categories: memba, network -->
- On gno.land the notice said the feed and quests were missing although both are live. It now lists only the community features whose realm is not usable on the network you are on (on mainnet today: channels and candidature), and disappears when none are missing.

### Only verified quests are attested on-chain (2026-09-24)
<!-- categories: memba, network -->
- **The server only signs attestation vouchers for quests it verified.** It used to sign them for self-claimed quests too (visit or click quests, "First 100 users", "Season 1 complete"), so any wallet could record that XP on-chain. Those quests still count toward your total XP, but are no longer attested, and vouchers already signed for them are no longer handed out.
- **Quests approved by an admin reviewer are now attested.** Approving a proof-based claim used to grant the XP without ever producing a voucher.

### Quest claim review has no built-in admin (2026-09-24)
<!-- categories: memba -->
- **Quest claim review no longer falls back to a hardcoded testnet admin.** Without `QUEST_ADMIN_ADDRESSES`, the backend trusted a testnet multisig, which could not sign in anyway.
- **An unset or empty `QUEST_ADMIN_ADDRESSES` now means no reviewers.** Listing and reviewing claims is denied to everyone, and production logs a startup warning until the reviewer wallets are set.

### Avatar and image uploads sign in again (2026-09-24)
<!-- categories: memba -->
- **Uploading an avatar or App Store image, and submitting an arcade run, work again.** These requests sent the saved wallet session in the format the app stores it, which the server could not read, so it refused them as signed out. The server now reads both formats. Tampered or unsigned sessions are still refused.

### OTC listings approve exactly what you list (2026-09-24)
<!-- categories: memba -->
- **Listing tokens on the OTC desk now asks you to approve exactly the amount you list, and only when needed.** The desk used to ask for approval before you entered an amount and always granted 1,000,000,000 base units. That meant 1,000 tokens at 6 decimals, but only 10 tokens at 8 decimals. Any existing approval, however small, then skipped the step, so a larger listing failed on-chain. You now enter the quantity and price first; if your current approval doesn't cover them, you approve exactly that quantity and then list.

### DAO and realm JSON reads decode the node's full string quoting (2026-09-24)
<!-- categories: memba -->
- **Text with newer emoji, private-use characters or DEL no longer breaks a read.** The node quotes a realm's JSON answer with Go's `strconv.Quote`, which prints such characters as `\U0001fae9`, `\U000f0000` or `\x7f`. The shared qeval JSON decoder used by DAO proposal and member reads, the App Store, arcade, points and the on-chain blog passed that to `JSON.parse`, which rejects those escapes, so a proposal titled with U+1FAE9 made the whole list unreadable. It now uses the same strconv.Quote decoder as escrow. Every answer the old decoder accepted decodes to the same value; version-2 DAO reads already used a full decoder and are unchanged.

### @username registration works on gno.land mainnet (2026-09-24)
<!-- categories: memba, network -->
- **The profile's Register button now uses mainnet's public registrar, `r/sys/namereg/v0`.** It used to call `r/sys/users.Register`, which doesn't exist on `gnoland-1`; only whitelisted controller realms can write names there, and namereg is the one controller. The form now follows the registrar's rules: names like `nym-builder042` (`nym-`, 5–13 letters, 3 digits) and the exact current price read from the realm (free today). It no longer attaches a fixed 0.2 GNOT, which the registrar would reject.
- The form no longer links to a faucet on mainnet, which has none, and it stays hidden on networks where no registrar has been verified.

### @username links open the right profile (2026-09-24)
<!-- categories: memba, network -->
- **`/u/<username>` now resolves through the registry's `ResolveName`.** It used to scrape the first address out of the `r/sys/users` page, but that realm renders its home page for every path. On gno.land mainnet that page lists no address, so every link showed "User not found"; on a registry page that did list one, the link would have opened the wrong profile. If the registry can't be reached, the page says so instead of claiming the user doesn't exist.
- **Look-alike names are refused, not folded.** A name containing an accented, full-width or invisible character, or a Unicode look-alike such as the Kelvin sign that lowercases to `k`, is no longer rewritten into a registered name: `/u/` shows "User not found" for it. Only plain ASCII spaces are trimmed from the edges.

### OTC desk lists the token you choose (2026-09-24)
<!-- categories: memba -->
- **The Tokens lane's "List Tokens" button no longer always lists the testnet token MEMBATEST.** A symbol field next to it picks the token. It starts on the network's Memba token (MEMBATEST on test chains, MEMBA elsewhere), and the listing dialog loads that token's decimals and approval.

### Escrow targets escrow_v4: archive refunds, per-client cap, bounded pause (2026-09-24)
<!-- categories: memba, network -->
- **Escrow calls now target `gno.land/r/samcrew/escrow_v4`.** It is not listed on any network yet, so the Services lane stays gated (`VITE_ENABLE_SERVICES && isEscrowValid()`) until a separate go-live change. The e2e fixtures pin `escrow_v3` with the new `VITE_ESCROW_REALM_PATH` override, which can only select a realm that is already allowlisted.
- **Storage deposits come back.** Clients can archive a completed or cancelled contract ("Archive and reclaim deposit (~X GNOT)"); the chain refunds the freed deposit to the signer. Anyone can expire a never-funded contract from the realm's pause-adjusted expiry height. The hire dialog now says the deposit is refunded on archive, instead of "not refunded".
- **My contracts.** The Services lane lists the connected client's contracts, newest first and paged, and opens any of them. After a hire lands, it reads the new contract back and names its id.
- **Limits shown before signing.** Hire is disabled, with the reason, when the client already has 5 open contracts or when escrow is paused. Archive and expire are disabled during a pause's blocking window, with the block (and rough time) at which they reopen.
- **Structured reads.** Contracts, the client's contract list and the pause state come from the realm's JSON views (`GetContractJSON`, `GetClientContractsJSON`, `GetPauseStateJSON`), parsed strictly: any unexpected shape is refused instead of shown. The node's string quoting is decoded in full, so text with newer emoji or private-use characters (printed as `\U` escapes) still reads.
- **Only the escrow realm.** Escrow transactions are refused for any realm other than the configured one, and while the Services lane is gated. `VITE_ESCROW_REALM_PATH` accepts only `escrow_v3` or `escrow_v4`.
- **Text checks match the realm.** Titles, descriptions and milestone titles refuse unpaired surrogates, control characters and every Unicode 15.0 format character on the realm's explicit list (as well as the characters it strips), and a title made only of spaces.
- **Budgets re-sized from escrow_v4 measurements.** CreateContract: 10,000 B + text + 1,000 B per milestone, 30M + 28k gas per text byte (2.21 GNOT cap for the smallest contract, 7.91 GNOT and the 350M gas clamp for the largest). Text with characters the realm checks against the Unicode format table (U+0600–U+206F, U+FEFF and above) adds 48k gas each, with a 450M clamp. Other calls: 0.2 GNOT cap, 32M to 40M gas, covering 5,000 open contracts.

### Token pages say when the token factory is missing (2026-09-24)
<!-- categories: memba, network -->
- **Token pages now say when Memba's token factory isn't deployed on the current network, which is the case on gno.land mainnet.** A token page used to retry for several seconds and then show "Token not found". The Directory's Tokens tab showed "No tokens registered", as if the network had no tokens at all. Both now say the factory isn't deployed here, the same way the token dashboard already did, and Home stops asking for a token list that can't exist.

### Candidature says when it is not available (2026-09-24)
<!-- categories: memba, network -->
- **The Memba DAO candidature page tells you when it can't be used on the current network.** The candidature realm is not deployed on gno.land mainnet, so the page used to show an XP gate and an empty applications list for a form that could never be submitted. It now says candidatures aren't available here yet, links to the Quest Hub, and makes no requests to the missing realm.

### A multisig transaction page starts fresh for each transaction (2026-09-24)
<!-- categories: multisig -->
- Moving from one transaction to another (`/tx/7` → `/tx/12`) no longer keeps what you did on the first one. A gnokey signature pasted for tx 7, an open review or an error now clear on tx 12, so "Submit Signature" can't file tx 7's signature under tx 12. This mattered most for legacy multisigs, where the backend stores an unverified signature until signature enforcement is on.

### Links keep the network you are on (2026-09-24)
<!-- categories: memba -->
- **Links no longer drop the network from the URL.** These were the Hacker view's "← Validators", "+ Launch a collection", the profile's "View analytics →", the DAO members' @username and "Profile" links, the profile's vote links, and addresses auto-linked in rendered text. Each pointed at a bare path, which took an extra redirect and could switch you to the stored or default network. A new test scans every component and library file and fails if a link to an app page leaves the network out of the path.

### Feed edits respect the 1,000-character limit (2026-09-24)
<!-- categories: memba -->
- **Editing a post now has the same limit and counter as writing one.** The edit box had no cap, so a long edit was signed and then refused by the feed realm. Both boxes now count length the way the realm does, in UTF-8 bytes, so accented letters and emoji can no longer pass the counter and then fail on-chain.

### The feed shows load errors instead of an empty timeline (2026-09-24)
<!-- categories: memba -->
- **When the feed service can't be reached, the timeline says so and offers Retry.** A failed request used to be passed off as an empty feed, so users saw "No posts yet" during an outage. The backend returns an empty list, not an error, when nothing is indexed, so "No posts yet" now appears only for a feed that really is empty. Posts that already loaded stay on screen if a later refresh fails.

### Profile avatars uploaded to IPFS are kept (2026-09-24)
<!-- categories: memba -->
- **An avatar pinned to IPFS now survives the save.** The uploader stored an `ipfs://` link, which the backend drops because it keeps only http(s) links, so the profile showed success and then lost the avatar. The uploader now stores the https gateway link, and the URL field rewrites `ipfs://` links and bare CIDs the same way. It rejects links the save would drop (anything that isn't https, or longer than 256 characters) instead of losing them silently.

### Profile assets name the right network (2026-09-24)
<!-- categories: memba, network -->
- **The native balance card on a profile's Assets tab names the active network.** It always said "Gno.land Testnet", including on gno.land mainnet. It now shows "gno.land" on mainnet and marks test chains as testnets.

### Mainnet screens drop stale testnet copy (2026-09-24)
<!-- categories: memba, network -->
- **Quest, onboarding and Home copy now fits gno.land mainnet.**
- The quests' "Coming soon" notes no longer say they are pending on test13.
- Onboarding no longer promises "85 quests" or the 10-model AI Analyst, which is switched off in production; the Social Feed takes its place.
- Home's Your Assets panel labels the balance with the active network and links a faucet only where one exists. Mainnet has none.

### Quest attestation is live on gno.land mainnet (#1283, 2026-09-24)
<!-- categories: memba, network -->
- **Quest XP can be recorded on mainnet.** `memba_quest_attestation_v1` is now allowlisted on `gnoland-1`: its owner installed the backend's voucher key with `SetSigner` at height 292610, and the backend signs with that key for `gnoland-1` only. The arcade leaderboard stays off.
- **The attestation panel only offers vouchers the chain will accept.** It now needs the backend's realm to be allowlisted on the active network and the realm's on-chain signer to equal the backend's key. When either fails (key not installed yet, a rotation in progress, another chain), the panel stays hidden instead of letting you pay gas for a call that reverts.
- **Attesting is sized for mainnet.** Each `RecordCompletion` now sends a 1.6 GNOT storage-deposit cap and a 50M gas limit, measured against the deployed realm (up to 6.7 KB and 25M gas at 16,000 entries per tree). Before, it sent no cap (mainnet allows up to 100 GNOT) and the 10M default gas, which ran out after a few dozen records (9.3M gas at five). The panel warns that up to 1.6 GNOT per quest stays locked with the record (about 0.3–0.7 GNOT in practice). A lost wallet response is no longer retried, since the retry could only fail on the used nonce.
- **Runbook order changed:** `SetSigner` first, then `fly secrets import` without `--stage`. A staged key goes live with whatever backend PR merges next.

### Escrow calls are sized for gno.land mainnet (#1279, 2026-09-24)
<!-- categories: memba, network -->
- **Every escrow call now carries a storage-deposit cap and a gas limit.** Mainnet charges a deposit for the bytes each call stores, and a call without a cap lets the chain lock up to 100 GNOT. The caps come from measurements of the deployed `escrow_v3` at the mainnet runtime, filled to its 500-contract limit: creating a contract stores 3.5 KB to 29 KB, and its cap is twice the estimate (at most 6.91 GNOT, under the 10 GNOT ceiling); every other call stores under 50 bytes and caps at 0.2 GNOT. Most escrow calls need more than the wallet's default 10M gas, so each one sends a measured limit.
- **The escrow builders match the deployed realm and refuse what it would reject.** Function names and argument order are pinned to the published source in tests. Addresses, title and description sizes (in bytes), milestone count, titles and amounts are checked before signing, and amounts must be whole ugnot. Text containing a character the contract strips before storing it (square brackets, parentheses, `#`, `*`, backtick, `!`, `<`, `>`, `|`, backslash, `_`, `~`, tabs, line breaks) is refused with the character named, so the stored text is always the signed text. The old uncapped escrow call builders in `escrowTemplate.ts` are removed. Only funding a milestone sends coins, and it sends exactly that milestone's amount.
- **Hiring shows what it signs.** The hire dialog previews the milestones, the total to fund later and the deposit cap from the same plan the wallet signs, and says that nothing is sent when the contract is created. It also states that the storage deposit, up to this contract's exact cap, is not refunded, because contracts stay on-chain permanently. If signing fails in a way that may still have created the contract (a timeout, a network error, anything unrecognised), the dialog does not offer a plain retry: it links to the escrow contracts to check first and only offers "Create anyway" after the user confirms that no contract was created. Escrow stays gated: nothing is broadcast unless the services lane is enabled and `escrow_v3` is listed for the network, which it is not on mainnet yet.
### The arcade attester pays mainnet gas prices, not a flat 1 GNOT (2026-09-24)
<!-- categories: memba, network -->
- **The attestation fee follows the chain's gas price.** At boot, the day-close attester reads `auth/gasprice` from a node it has confirmed serves `GNO_CHAIN_ID`. It then pays twice the minimum fee for its gas budget: 0.1 GNOT per attestation on gno.land mainnet today, down from 1 GNOT. If the read fails, it uses the mainnet launch price.
- **The gas budget fits the mainnet realm.** It is now 50M, up from 5M. The old budget ran out of gas on the realm's very first entry. Operators can set `MEMBA_ARCADE_GAS_WANTED` and `MEMBA_ARCADE_GAS_FEE_UGNOT`. A fee above `MEMBA_ARCADE_MAX_GAS_FEE_UGNOT` (default 0.2 GNOT) keeps the attester off, with an error in the log. So does a malformed value (for example `50_000` or `100000ugnot`), or an RPC that serves a different chain.
- **Each attestation's storage deposit has a cap.** gnokey always gets `-max-deposit`: `MEMBA_ARCADE_MAX_DEPOSIT_UGNOT`, default 2 GNOT, at most 5 GNOT. Without it, the chain would allow up to 100 GNOT. If the setting is 0 or above the maximum, the attester stays off.
- **Funding guide.** The arcade runbook now shows the cost per attestation, about 1.1 GNOT: the fee plus about 1 GNOT of realm storage deposit. It also lists the GNOT per day for 10 to 100 attestations. The attester is still off in production.

### Quest vouchers are signed for one chain only (#1264, 2026-09-24)
<!-- categories: memba, network -->
- **The quest voucher key only signs for the chain it was made for.** The attestation realm's signed message has no chain id, so each chain now gets its own key, and the backend signs only when `QUEST_SIGNER_CHAIN_ID` matches the chain it runs on. Otherwise the signer is turned off: it is logged, shown on `/health` and in a metric, and voucher requests get a clear "unavailable" error. Boot never fails because of it. The Pearl-era key in production is now off, not signing for gno.land mainnet.
- **Vouchers stay with the key and chain that signed them.** The backend no longer serves a voucher from an older key or another chain, and such a voucher no longer blocks a new one: the next quest sync re-issues it under the current key.
- **Mainnet runbooks.** `docs/QUEST_ATTESTATION_RUNBOOK.md` covers the steps from the offline key tool (`backend/cmd/quest-signer-keygen`) to `SetSigner` and a smoke test. `backend/docs/ARCADE_CERTIFY_RUNBOOK.md` gains the mainnet attester steps: key, `AddAttester`, Fly and Netlify flags, and checks.
### Memba OS foundations (2026-09-24)
<!-- categories: memba -->
- Memba OS, the desktop redesign, starts at `/os`, built with `VITE_MEMBA_OS` only for memba.club: an empty Aqua desktop in light and dark, the app registry that gives every Memba page a home, and its own end-to-end suite.
- A flag-on build fails everywhere except the Memba OS beta site, and a flag-off build ships none of its code.
### Memba OS DAOs and signing (2026-09-24)
<!-- categories: memba -->
- Memba OS reviews every signature before Adena opens. The review sheet shows in plain language what happens, where, and the deposit cap, then the "Adena should show" checklist, decoded from the exact messages that will be signed. Adena opens only when those messages are identical to the reviewed ones; the sheet replaces the classic confirmation instead of adding a second one. A wallet on another network is blocked until you switch it.
- A transaction tray shows pending signatures in the menu bar and their results in notifications. When the outcome is unknown, the action locks until you confirm you've checked it. The lock uses the same saved attempt as the classic pages, so it holds in both.
- DAOs open natively in Memba OS: the DAOs app, a DAO folder with Overview, Proposals, Members and Treasury (a target design for now), and proposal windows where members vote Yes, No or Abstain. The checks the classic proposal page runs just before signing apply here too. DAO links use the realm path with dots, like `/os/dao/alice.team`, plus the short names `govdao` and `memba_dao`.
- On the beta site, `memba.club/` opens Memba OS.
### Memba OS wizards (2026-09-24)
<!-- categories: memba -->
- Memba OS creates proposals and DAOs in wizard windows. Each has steps, a live preview and a draft saved in this browser, and ends in the Memba review before Adena opens.
- New proposal (`/os/dao/<name>/proposals/new`, version-2 DAOs): text, add member, remove member, change roles and archive, with the classic form's rules and its checks just before signing. The draft is the classic one, so either interface can continue it.
- Create a DAO (`/os/daos/new`): name, preset, members, rules, extras, review. The review checks on-chain that you may publish under the address and that it is free, and shows the deposit estimate and cap and the network fee. The deploy follows the classic pipeline: a record saved before the wallet opens, "live" read from the chain only, "waiting for network approval" on gnoland-1, and an unknown outcome locks that address until it is checked. Treasury shows as a target design.
### Memba OS pages and search (2026-09-24)
<!-- categories: memba -->
- Every Memba page now opens inside a Memba OS window: apps without a native window yet (Feed, App Store, Arcade, Validators, Settings, Tokens, NFT, Quests, Explorer, Profile, News, Dev Report) show their current page in the window instead of an "Open in Memba" link. Links inside a page stay in Memba OS: the same app's pages open in its window as history entries, other apps open their own window, and DAO pages open the native DAO windows.
- ⌘K (or the ⌕ button in the menu bar) searches apps, DAOs and their sections, Memba's pages and commands; a pasted `g1…` address opens its profile or validator page, and a realm path opens its DAO.
- Send feedback opens in its own window (`/os/feedback`). Multisig and your own profile ask a guest to connect first.
- The network route table moves from `App.tsx` to `routes/networkRoutes.tsx`, unchanged, so both interfaces render the same pages.
### Memba OS pages that redirect, and narrow windows (2026-09-24)
<!-- categories: memba -->
- A Memba page that redirects as it opens now follows the redirect inside its Memba OS window. The NFT app (which opens the marketplace), Services and the other redirecting pages showed an empty window, because the window's address was written back over the redirect.
- Feed, App Store, Arcade, Validators and Quests keep their phone layout in a narrow Memba OS window on a desktop screen, instead of spilling sideways out of it. The window body is a named `os-window` container, so a page can mirror its phone rules with `@container os-window (…)`; those rules never apply outside Memba OS.
### Memba OS wallet and GNOT send (2026-09-24)
<!-- categories: memba, wallet -->
- Memba OS has a native Wallet window: your GNOT balance, Send, Receive (copies your address), and tokens, shown as "Not on gnoland-1 yet" where the token factory isn't live.
- Send GNOT from Memba OS (`/os/wallet/send`, or "Send GNOT" in ⌘K). The amount is exact to the ugnot; commas are refused rather than guessed, so "12,5" can never become 125. On mainnet, a first send to an address or a send of 100 GNOT or more needs an explicit "I checked the address" in the review. Recent and saved recipients stay in this browser.
- The send goes through the Memba review, then Adena shows it as a Transfer: one `/bank.MsgSend` with a single coin amount, the shape Adena accepts (the earlier attempt in #1078 used another spelling). It is never retried automatically, Memba asks Adena which account is active right before signing, and an unknown outcome locks Send until you confirm you checked it.
- `toAdenaMessages` accepts `/bank.MsgSend` only in that shape: two `g1` addresses and one positive `ugnot` amount. The old `bank/MsgSend` form still throws.
### Memba OS sends to @names (2026-09-25)
<!-- categories: memba, wallet -->
- Send in Memba OS takes a gno.land username (`@alice`) as well as a g1… address (D16, D23). The name goes through the shared recipient resolver (`resolveRecipient`, #1305: `r/sys/users.ResolveName` on an RPC checked to serve the right chain), and the form shows the address it belongs to.
- The Memba review shows the name together with the full address, and that address is the one signed. Just before Adena opens, the name is looked up again: if it now points to another address, or can't be read, nothing is sent. The new-address and 100 GNOT checks apply to the resolved address.
- A bare word (`alice`) asks for the @; an unregistered name says so. A name with any character outside plain ASCII (an accent, a full-width or invisible character, a look-alike such as the Kelvin sign that lower-cases to `k`) is refused, never folded into a registered name.
### Memba OS accessibility and speed (2026-09-24)
<!-- categories: memba, accessibility -->
- Memba OS meets WCAG 2.1 AA contrast in both themes: the accent for buttons and links is darker, muted text is darker in the light theme, and the dark theme gets its own accent for text on tinted backgrounds and white text on accent-filled controls. The start menu's app list is a proper menu for screen readers.
- Keyboard focus follows the front window: opening a window (from search, the dock or a link) moves focus into it, and closing it with ⌥W moves focus to the next one. A phone sheet puts focus on its title. Reduced motion turns every Memba OS animation off.
- Each app's windows load the first time you open them, so Memba OS itself loads about 40% less code. A window that can't load, or whose page breaks, now shows that inside itself (Reload Memba, Try again, Close window) and the other windows keep working, instead of the whole screen being replaced by an error.

### Memba OS on phones (2026-09-24)
<!-- categories: memba, mobile -->
- On a phone (768 px and narrower), Memba OS becomes a home screen: a status bar with the clock, network and notifications; a space chip; a widget with your balance and Send (or Connect for guests); your desktop items; All apps; and a dock with DAOs, Wallet, Feed and Search.
- Every window opens as one full-screen sheet with ‹ Home. Links, shared URLs and Back work as on the desktop: a shared proposal link opens straight as a sheet, and Back after Home reopens the sheet you left. DAO sections show as tabs, and Memba's pages use their own mobile layout inside a sheet.

### Memba OS multisig windows (2026-09-24)
<!-- categories: memba -->
- Memba OS has native Multisig windows: the Multisig app lists your multisigs and the ones you're a member of (with Join), and a multisig window shows its threshold, balance, members and transactions, with a dot per signer.
- Sign, broadcast, new transaction, create and import open Memba's own multisig pages inside the window, unchanged; native wizards come after the multisig signing-path review.
- ⌥F (or Window → Full screen) shows the front window full screen, for games and anything else (D32).

### Memba OS Dev Report fits narrow windows (2026-09-25)
<!-- categories: memba -->
- Dev Report keeps its phone layout in a narrow Memba OS window: the section tabs wrap and the time filters scroll instead of being clipped. Its main phone rules are mirrored as `@container os-window` rules, which never apply outside Memba OS.
### Memba OS page windows keep their query string (2026-09-25)
<!-- categories: memba -->
- A Memba page inside a Memba OS window now gets its own query string. Tabs and filters that live in the address (Validators sections, the App Store directory, the Explorer directory tabs) switch inside the window, and shared import links (`/import?pubkey=…`) carry their data again. Before, the window dropped the query, so those tabs never changed.
- The front window's query sits in the address beside the other windows: `/os/validators?tab=network&w=app.feed`. `w` stays reserved for the other windows. Back, Forward, reload and Copy link keep the query. A window behind the front one keeps its query in this browser's saved session, and reopening it from the dock or `w` keeps it too.
### Memba OS windows (2026-09-24)
<!-- categories: memba -->
- Memba OS windows now behave like a desktop. You can drag them by the title bar, resize them from the corner, minimise them to the dock, maximise them, and tile the two front ones. ⌥W closes the front window and ⌥` switches to the next one.
- The address bar follows the windows. Its path is the front window's link, and `?w=` lists the others. Opening a link opens its windows. A plain visit, or a reload, brings back this browser's last windows where they were.
- Desktop icons: pin apps, DAOs, proposals and multisigs from the start menu or a window's menu, then drag them on a grid or remove them with a right-click. Each wallet keeps its own desk in this browser. Guests start from a few featured items.

### Memba OS guest banner stays clear of windows (2026-09-24)
<!-- categories: memba -->
- When a shared link opens Memba OS as a guest, the windows it opens (and any opened while "Browsing as guest" shows) start below that banner. A large window centred on a short screen used to start under it, with its title bar and close button covered.
### Memba OS shell (2026-09-24)
<!-- categories: memba -->
- Memba OS gets its shell. A lock screen greets first visits only. A wallet session resumes without it, and a shared link opens its content right away as a guest.
- The menu bar has the start menu with every app, the space switcher, the app and Window menus, the network (with a TESTNET warning off mainnet), notifications, the account menu and a clock. There's also a dock and a Welcome window.
- Connect runs on Memba's existing Adena sign-in: install help, approval, the free login signature, and one-time activation for a new address.
- Every `/os/...` link now opens in Memba OS. Before, links such as `/os/dao/...` or `/os/feed` fell into the regular pages.
### Directory lists the samcrew namespace again (2026-09-24)
<!-- categories: memba, network -->
- The Directory reads which samcrew realms and packages are deployed from the chain's RPC (`vm/qpaths`) instead of gnoweb pages, which browsers could never load. On gno.land mainnet it now lists the eleven samcrew realms and four packages; the node's own chain id is checked first.

### Not on gno.land mainnet yet (2026-10-08)
<!-- categories: memba, network -->
- The Launchpad, NFT and token factory realms are not deployed on gno.land mainnet, so those features stay unavailable there.
- Space Invaders certification (day-close attestation and the on-chain leaderboard) stays off.
- Memba's channels and candidature are not available on gno.land.
- Memba DAO (v12) is read-only in Memba while its governance moves to a new contract.

## [v7.7.0] — 2026-09-23

### Memba moves to gno.land mainnet (#1225, #1227, #1251, #1253, #1254, #1259, #1260, 2026-09-23)
<!-- categories: memba, network -->
- **Memba runs on gno.land mainnet (`gnoland-1`).** Mainnet launched on 2026-09-12 and became Memba's default network on 2026-09-17; on 2026-09-23 the wave-1 realms, the backend and the indexers followed. Each change is described in full in the sections below.
- **Wave-1 realms are live.** Eleven samcrew packages and realms are published on `gnoland-1`, recorded in `realm-versions.json` and each verified by `vm/qfile`. The App Store, reviews, feedback, badges and the social feed run on mainnet.
- **The backend and indexers moved with them.** Reads use `rpc.gno.land` and fail over to Samouraï's own mainnet node; the feed, home snapshot, recent activity and address history come from mainnet; a brand-new wallet completes its first sign-in through gno.land's own `r/demo/profile` realm.
- **DAOs can be created on mainnet.** New DAOs use template version 2: voting power decides, every change is a proposal with an execution delay and window, and the review step shows the permanent realm path and the storage deposit cap before signing. Proposals, votes, members and settings have pages built for it.
- **Signing surfaces show what is signed.** Confirmations show every address in full, reveal invisible and text-direction characters, and keep on-chain links from replacing the app; a DAO call's storage deposit is capped at 10 GNOT by default; channel mentions, post quests and "You voted" match only your full address (or, for votes, your exact username).
- **The games are Pearl-free.** Block Party's ranked daily board is seeded from a gno.land mainnet block that anyone can check with the public verifier, and gains sliding tiles, saved runs and Undo in Practice; Space Invaders gets a results card and sharing; BARRICADE gets a desktop battlefield and French civic art.
- **Validators on mainnet.** Validator pages show reliability scores, governance readiness and live consensus, fit a phone, and poll the chain far less.
- **Pearl is retired.** It left the network picker; old `/pearl/...` links open the same page on gno.land with a one-time notice, and a saved Pearl choice opens gno.land. Betanet (`gnoland1`) was retired from the picker on 2026-09-17.
- **About 7.6.0:** the app version moved from 7.5.0 to 7.6.0 and then 7.7.0 on 2026-09-15 without a tag or release in between. This release covers everything since v7.5.0, including the sections below labelled "v7.6.0 candidate" and "v7.7.0 candidate".

### Pearl retirement follow-ups (2026-09-23)
<!-- categories: memba, network -->
- The Pearl retirement notice appears once per redirected link; reloading the page no longer brings it back.
- Navigation outside a network page and the directory cache follow the network you are on or last chose, never a retired one you merely visited.
- The MCP servers default to the gno.land mainnet node, and their `pearl` network alias is removed.

### Security — signing surfaces show what is signed (2026-09-23)
- **Transaction confirmation and the multisig co-sign page show every address in full.** Addresses and realm paths in a transaction's arguments, the sending account and a multisig transfer's recipient now appear in full, wrapped and in a fixed-width font with a Copy button, instead of being shortened to their first and last characters, which hid the middle characters that set a lookalike address apart. Each argument is shown on its own, so a comma inside one cannot pass for two; other long arguments are shortened only behind a visible "more characters hidden" marker and a Show full toggle. Invisible characters in arguments and the memo are shown as `[U+XXXX]` markers, and each value is laid out left to right in the order it is signed, so neither invisible characters nor right-to-left letters can reorder it.
- **Invisible characters are revealed on every DAO page.** Zero-width and text-direction characters, variation selectors and Hangul fillers in DAO names, descriptions, member usernames, roles and categories are shown as `[U+XXXX]` markers on the DAO list, overview, members and settings pages and in the directory, profile and vote widgets, as proposals already did.
- **Links in on-chain descriptions open in a new tab.** Markdown from the chain (proposal descriptions, realm renders, reviews, validator bios) is sanitised by a dedicated instance that opens http(s) links in a new tab with `rel="noopener noreferrer"`, so a link no longer replaces the app in its own tab; `javascript:`, `data:` and `vbscript:` links stay removed, and markdown links written as `//host` or with backslashes, which browsers send to another host, are refused.
- **A DAO call's storage deposit is capped at 10 GNOT by default.** Version-2 DAO proposals, votes and executions are refused before signing when their storage-deposit cap is above 10 GNOT, unless the member ticks an unchecked-by-default approval that shows the exact amount in GNOT; the approval covers only that exact transaction. Every call Memba builds today stays below the ceiling.

### Pearl links move to gno.land mainnet (2026-09-23)
<!-- categories: memba, network -->
- **Old `/pearl/...` links now open the same page on gno.land mainnet**, with a one-time notice that the Pearl testnet has been retired. Once dismissed, the notice does not come back.
- **Memba opens the network you last chose, or gno.land.** It no longer returns you to the last network you happened to visit, and a saved choice of a retired network such as Pearl opens gno.land.
- **gno.land reads fail over to a second node.** When rpc.gno.land does not answer, Memba retries on Samouraï's own gno.land node.
- **The directory's Refresh button stays readable while it loads.**
- Local and Docker builds default to gno.land, and the README, llms.txt and operator docs describe gno.land as the live network.

### Dependency refresh (2026-09-23)
- Update Remotion, TanStack Query, Sentry, three.js, the dev tooling group and the backend SQLite driver to their latest patch and minor releases (bundles Dependabot #1228–#1233).

### Home snapshot follows the current chain (2026-09-23)
- Report NFT indexer progress only for the realms the indexer watches on the current chain, and none while it is switched off, so a cursor left over from the previous chain no longer shows as the indexed height.
- Drop any indexer height above the current chain head instead of serving it, and flag that source as stale.
- Leave the featured DAO out of the home snapshot until its realm is deployed on the current chain, instead of returning an empty entry that points at a missing realm.

### Space Invaders controls and feel (2026-09-23)
- Play with A/D and W (or ZQSD on AZERTY) as well as the arrows and Space; Esc pauses, and Enter starts a run or plays again.
- Keep Score and Best readable up to 999,999 on every screen size, with a faint steer/fire guide and a larger pause button on touch screens.
- Open each wave with a "Wave N" banner, and show first-time players a short how-to that clears on their first move.
- Add sounds for the UFO, a lost life and game over, plus a stronger cue when your chain multiplier climbs or breaks.

### Space Invaders results and sharing (2026-09-23)
- Turn the Space Invaders game-over sheet into a results card: the final score counts up, and the card shows wave, accuracy, best chain, remaining relays and where your points came from.
- Mark a new personal best when a run beats your previous best score.
- Share a daily or free-play result in one tap, through your device's share sheet or copied to the clipboard.

### Block Party daily loop (2026-09-23)
- Your Daily run is saved as you play, so a refresh or a detour to Practice brings back the same board instead of dealing a fresh try; a finished run waits there until you post it.
- Practice now has Undo (button, U or Ctrl+Z); ranked Daily never does.
- The result screen counts down to the next board at 00:00 UTC, puts Share result up front, and the leaderboard highlights your row and rank.
- First-time players get a short three-step intro, the rules are rewritten in plain language, and supported phones give a light buzz on merges and at game over.

### Block Party sliding tiles (2026-09-23)
- Tiles now slide to their new cells, fuse with a short pulse, and new signals pop in once the slide lands; fast play never waits on an animation.
- Every tile value from 2 to 2048 has its own colour, readable in both light and dark themes.
- The score counts up after each fusion with a brief "+N" gain; all motion switches off when the device asks for reduced motion.

### Games ready for mainnet (2026-09-23)
- Drop the retired Pearl testnet from Space Invaders and Block Party copy and test fixtures; both games now speak of the Gno network.
- Open Block Party in Practice when ranked Daily play is switched off, instead of a locked board with an error panel, and stop retrying that answer.
- Stop implying a leaderboard for Space Invaders daily runs while certification is off, and list BARRICADE on the Home explore grid.

### BARRICADE on mainnet phones (2026-09-23)
- Keep the short-landscape phone battlefield on screen on mainnet by hiding the network notice there too, as the portrait cabinet already did.
- Point the BARRICADE browser tests and visual audit at mainnet now that the Pearl testnet is retired.

### Block Party daily seed on gno.land mainnet (2026-09-23)
- Seed the Block Party daily board from gno.land mainnet (`gnoland-1`) by default, through the Samouraï sentry, while keeping the single-node, identity-checked, no-failover rules.
- Point the public seed verifier and its guide at mainnet, and re-capture the wire-format test fixtures from a live `gnoland-1` block.
### Mainnet backend and indexer cutover (2026-09-23)
- Point the backend at gno.land mainnet (`gnoland-1`) by default: generic reads use `rpc.gno.land`, while the home snapshot, feed and NFT pollers use the Samourai mainnet node, and RPC failover lists only mainnet nodes.
- Serve recent activity, block times and address history from the mainnet tx-indexer, and scope the home snapshot and the published sitemap to mainnet.
- Retire Pearl: it is no longer offered in the network switcher or suggested as an escape when a chain is unreachable, but old `/pearl/` links still open.
- Activate brand-new mainnet wallets through gno.land's own `r/demo/profile` realm, which is live there, so a wallet's first sign-in can complete on mainnet.

### Mainnet wave-1 realms (2026-09-23)
- Record the eleven samcrew packages and realms published on gno.land mainnet (`gnoland-1`) in `realm-versions.json`, each verified by `vm/qfile`.
- Point mainnet at the realms that are actually live there — the App Store at `memba_appstore_v3` and reviews at `memba_reviews_v2` — while Pearl keeps v2 and v1.
- Allow the App Store, reviews, feedback, badges and feed realms on mainnet. Escrow, market config, DAO channels, quest attestation and the arcade leaderboard stay gated there until their own setup is complete.
- Show review surfaces only where the reviews realm is live, so a network without it no longer offers a review that would fail on chain.
- Open the on-chain App Store registry on mainnet behind the existing flag, and show App Store reviews only where their realm is live.
- Move the social feed to mainnet: the backend now indexes `memba_feed_v1` on `gnoland-1`, so mainnet posts are written and shown there; the Pearl feed is no longer indexed.

### BARRICADE French civic art (2026-09-22)
- Give the 2.5D battlefield an original Paris street, defender, boss and four distinct machine families inspired by the French Revolution's civic language.
- Build the parapet from street cobbles and cart timber, and explain the game's liberty and equal-rights theme in the ready state.
- Carry the approved defender and machine plates into the compact 2D phone fallback, replacing its placeholder block wall with cobble and recovered cart timber.

### BARRICADE desktop battlefield (2026-09-22)
- Open the desktop game as a wide battlefield with its actions alongside play, and add a real fullscreen control with an Exit game route back to Memba.
- Use the 2.5D front-line view by default on desktop while retaining the portrait phone layout and explicit renderer overrides.

### BARRICADE play controls and run states (2026-09-22)
- Use the 2.5D front line as the desktop release renderer with taps aligned to its projected lanes and ranges, while retaining the 2D compact-screen fallback and keeping phone actions with the playfield.
- Refuse unavailable molotov, shove, repair, patch and refill actions visibly, with cooldown and target feedback instead of silently dropping input or wasting resources.
- Pause a run when the page loses focus; keep the result date tied to the actual run and label a submitted score as pending attestation until it is written on-chain.
- Keep all between-wave choices on the battlefield and show the finished-run poster without requiring a phone scroll.

### Mainnet submission source for Directory
- Add a bounded, cached read of recent successful package submissions from the official gno.land indexer. Each response identifies its checked block window; a transaction does not establish package activation.
- Show those submissions in a separate mainnet-only section on the Packages and Realms tabs, with checked-window status, source and transaction links, and explicit activation uncertainty.

### Explorer function read states
- Distinguish a failed function read from a realm with no exported functions, offer Retry, and label names recovered from source when signatures cannot be verified.

### Discovery request and keyboard behavior
- Prevent late or cleared preview requests from replacing the current result; add explicit read retries and package source actions.
- Keep keyboard focus inside detail drawers, restore it on close, and support arrow-key view selection.

### Directory network provenance
- Keep mainnet discovery separate from historical references, show source coverage, and open the exact selected realm or package without losing the search.
- Give package source actions a themed background so their labels remain readable in dark mode.
### Ecosystem discovery (2026-09-22)
- Add searchable editorial projects, availability filters, checked realm/source links and mygnoscan's mainnet view.
- Keep ecosystem browsing public while requiring existing network eligibility before mounting the App Store registry.

### Mainnet release evidence
- Correct the documented default network and separate frontend candidates, published artifacts, fixture checks and real wallet verification.
### Fixed — first DAO governance journey (2026-09-21)
- Offer eligible members a first text proposal that records a decision without moving funds.
- Freeze the reviewed vote message and recheck account, membership, archive state, deadlines and prior votes immediately before signing.
- Preserve scoped proposal drafts and submission receipts across reloads, and require an explicit recovery decision before another attempt.
### Fixed — DAO drafts and submission recovery (2026-09-21)
- Scope creation drafts to their chain and wallet, require explicit adoption of older/disconnected drafts, and preserve originals if saving fails.
- Preserve unsaved edits across wallet switches, display storage failures, and confirm draft resets.
- Record submission intent before signing, retain uncertain outcomes and known receipts, and prevent account switches from reopening an in-flight submission.
- Distinguish unreadable, absent, parked and live packages; keep pending records until bookmarking succeeds in their original workspace.
### Fixed — release recovery (2026-09-21)
- Bound stale-chunk recovery across later route failures, handle denied storage, and defer recovery during contract confirmation and signing requests.
- Explain loading failures without claiming an update was detected.
### Mainnet Home reflects available capabilities (2026-09-21)
- Home labels the token launchpad unavailable where its factory is not deployed, omits the undeployed MembaDAO promotion and describes DAO discovery without implying voting membership.
- Loading token and validator counts use an unknown placeholder instead of a misleading zero.

### gno.land is the default network, and Betanet is retired (2026-09-17)
<!-- categories: memba, network -->
- **Opening Memba now lands you on gno.land (`gnoland-1`), the production chain, instead of the Pearl testnet.** Anyone who picked a network before keeps the one they picked; only people who never chose are moved. Pearl stays in the network picker and is unchanged, and every `/pearl/...` link keeps working.
- **What gno.land offers today:** GovDAO and DAOs deployed by their members, validators, chain health, tokens and the directory. Memba's own realms (channels, candidature, feed, quests, marketplace) are not deployed there yet, so those surfaces show the existing "not on gno.land yet" notice. DAO creation on gno.land shipped the same day (see "DAOs can be created on gno.land"). The activity feed, the home snapshot and the social feed stay scoped to Pearl, where the indexer runs.
- **Betanet (`gnoland1`) left the network picker.** Every public Betanet endpoint stopped answering: its main RPC, both public fallbacks and its explorer. Existing `/gnoland1/...` links still open, and a saved Betanet selection now moves you to gno.land instead of parking you on a chain with no working endpoint. Betanet joins Sapphire, Topaz and Testnet 13 in the retired set.
- **Two stale chain names were removed from the code.** The chain id used when no network could be resolved still read `topaz-1`, a chain decommissioned on 2026-08-12, and the Docker Compose dev stack still defaulted to `sapphire`, sunset on 2026-09-09. Both now follow the configured network instead of naming a dead one.
### DAOs can be created on gno.land (2026-09-17)
<!-- categories: memba, network -->
- **Create DAO is available on the gno.land network.** Memba deploys a version-2 DAO under your own address or registered name, waits for gno.land to enable the package, and then opens it. The review step shows the network, the package path and the storage deposit cap before you sign. The channels companion is not offered on gno.land.

### Proposals, votes and settings for DAOs created with template version 2 (2026-09-17)
<!-- categories: memba, network -->
- **DAO pages have Overview, Proposals, Members and Settings sections.** Settings show a version-2 DAO's rules read-only: threshold, quorum, voting period, execution delay and window, categories, roles and the archived state. Rules are permanent; changing them means creating a new DAO. DAOs created with the older contract show a short notice.
- **Version-2 DAOs are read only through their paginated data exports**, never by parsing their rendered pages, and their proposal list keeps the DAO's own tallies of voting power.
- **One proposal form covers every proposal type the DAO supports**: text, add member, remove member, change roles and archive. Categories and roles come from the DAO itself, fields are checked with the DAO's own rules before signing, the preview is exactly the transaction the wallet signs, and after submitting the new proposal opens. Descriptions containing invisible formatting characters are flagged.
- **Each proposal, vote and execution is sent with a gas limit and storage deposit cap sized for it**, so long proposals no longer run out of gas and no call can lock more deposit than it needs (for example 0.4 GNOT for a vote). The wallet confirmation shows the full contract path and the deposit cap.
- **The proposal page shows when voting ends, when an accepted proposal can be executed and until when**, the voting power reached against the threshold and quorum, and that votes are final. Execute stays disabled until the execution delay has passed, and votes and executions are confirmed with the exact action first. The transaction hash is shown after each action, with an explorer link where one indexes the network. Errors from the DAO contract are shown as plain sentences.
- **Members pages link to prefilled "Propose role change", "Propose removal" and "Propose a new member" forms** and show each member's voting power.
- **My DAOs lists DAOs still waiting for gno.land to enable them**, re-checks them when opened or on request, and turns them into normal entries once they are live.
- **Accessibility and wording:** the Create DAO steps are labelled buttons, member fields and toggles are labelled, DAO cards open through a single link, and emoji were removed from DAO, member and proposal actions.

### DAO pages show only what each DAO supports (2026-09-17)
<!-- categories: memba, network -->
- **DAO pages recognise the kind of DAO contract before offering actions.** GovDAO is identified by its exact realm path; DAOs created with Memba are identified by the version they report. Vote, execute and proposal buttons, the New Proposal page and Quick Vote appear only where Memba can build a transaction the contract accepts, and only for members. GovDAO is vote and execute only; other DAO frameworks and unrecognised contracts are read-only.
- **Treasury, Payroll, GnoSwap, Leaderboard, DAO plugins, voice rooms, the AI insight panels and the DAO health score were removed from DAO pages.** The treasury and plugin addresses now show a "Not available for this DAO or network" page. The proposal list keeps a CSV export button.
- **Role changes on the Members page were removed.** The page is read-only; membership changes go through proposals.
- **Creating a DAO is available only on networks that support it**, gno.land mainnet included (see "DAOs can be created on gno.land"); elsewhere the Create DAO page shows that it is not available. The notice for networks without Memba's own realms now explains that GovDAO and member-deployed DAOs can still be read, and Quests and Candidature are hidden there.
- **DAO pages show the realm path first, with a Verified or Unverified label.** Verified means the realm path matches a known DAO on this network. A DAO using the name of a verified DAO at another address shows a warning.
- **Channels open the DAO's own channels realm.** Each DAO's Channels page reads only a channels realm derived from its own path.
- **Usernames, votes, tallies and members are read from the DAO's own data.** Usernames resolve through the users registry, "You voted" works for DAOs created with Memba and for GovDAO voters listed by username, GovDAO percentages keep their decimals, member voting power is shown, and members and tallies are read only from the sections the realm itself writes. A members list that cannot be read shows an error instead of an empty DAO.
- **DAO data stays on the network and wallet it belongs to.** Saved DAOs are listed only on the network they were saved on, vote reminders and Quick Vote are kept per wallet, a failed Quick Vote shows its error, and switching networks in another tab reloads the page. DAO reads first check that the RPC endpoint serves the selected network and skip endpoints that serve another one.

### Backend readiness for DAOs on gno.land mainnet (2026-09-17)
<!-- categories: memba, network -->
- **Usernames are read from the users registry's address lookup.** The Username quest now accepts only a registered, non-deleted name recorded for exactly your address, and namespace ownership for deploy quests is read from the registry record's owner field.
- **The home snapshot is only served for the chain its node is on.** The backend builds it for its own chain, after checking the node reports that chain, and caches it per chain and node. Requests for other chains, or unknown chain ids, are refused instead of being answered with another chain's data.
- **The DAO Member quest reads membership from the member table itself.** Every page of the members list is checked, an address counts only from the table's own address and member-link cells, and a page whose rows don't match the DAO's member count is not trusted. Members listed after the first page now verify.
- **Quests no longer point to an unsupported DAO framework.** The "Kit Extender" quest is retired (completions already earned keep their XP), and the DAO and package deploy quests are described without it.
- **The DAO analyst API is off unless an operator enables it.** When enabled, each wallet can generate a limited number of reports per day, only operators can force a report to be regenerated, submitted proposal and DAO text is passed to the models as marked data, provider error messages are no longer stored in shared reports, and expired reports are purged. The unused analyze route, the public report read route, the balance proxy and the escrow listing proxy were removed.
- **The MCP servers are no longer advertised as `npx` installs.** Their packages are not published on npm; the agent catalogue and docs now describe a local build. The shared RPC client used by both servers now encodes queries the way gno.land nodes require.

### Create DAO: vote-only governance and network-aware deploys (2026-09-17)
<!-- categories: memba, network -->
- **New DAOs use DAO template version 2.** Roles grant no special powers and voting power decides: adding or removing members, changing role labels and archiving are all proposals, executed at least one hour after they pass. The wizard warns when one member can pass proposals alone. Voting power per member is bounded, thresholds must be above 50 %, member addresses are checked (including their checksum), and every proposal has a voting period, an execution delay and an execution window after which an accepted proposal lapses. Reads are paginated and the realm page escapes user text. DAOs created earlier keep their original rules.
- **Deploys send a storage deposit cap sized to the DAO** (measured on the gnoland-1 runtime) and a gas limit sized to the DAO, check that you can deploy under the chosen namespace and that the path is free, and wait for the network to enable the package before reporting the DAO as created. If the network has not enabled the package yet, the page says so and shows the realm path and transaction hash; the DAO becomes usable once gno.land enables it.
- **The review step shows the network, the permanent realm path, the deposit estimate and cap, the network fee and the voting windows**, and deploying needs an explicit confirmation. DAO creation is offered only on networks that support it, and the channels companion only where it is available.
- The unused candidature realm generator was removed.

### Channel mentions and post quests match your exact address (2026-09-16)
<!-- categories: memba -->
- **@mention notifications in DAO channels now fire only when a reply mentions your full wallet address.** A mention of another account whose address starts with the same characters no longer notifies you, and a reply from such an account is no longer mistaken for your own and silenced. An address run into surrounding letters or digits is not treated as a mention.
- **The Forum Poster and Chat Champion quest checks now require a thread author equal to your full address.** An address prefix, including the shortened author shown in the channel list, no longer counts, so these quests are not verified automatically until the channel list shows full author addresses.

### DAO analyst instructions stay server-owned (2026-09-16)
<!-- categories: memba -->
- **The DAO analyst API now chooses the model instructions itself.** A request selects one of the supported perspectives (legal, technical, financial, strategic, risk, reasoning, community, regulatory, security, contrarian); proposal text, DAO context and treasury context are passed to the model only as clearly marked data, with the same size limits as consensus reports. Requests naming any other perspective are rejected.
- **PRO analysis is tied to the signed-in wallet.** Credits are checked for the wallet behind the auth token, and a request naming a different wallet is refused. If the credit check cannot be completed, the analysis runs on the free tier.
- **The DAO analyst MCP server sends only the perspective and its data.** It no longer sends prompt text or a wallet address, and `DAO_ANALYST_USER_ADDRESS` is no longer used.
### DAO member data comes only from the DAO's own memberstore (2026-09-16)
<!-- categories: memba -->
- **Tier counts, member lists and the archive check now use a memberstore only when the DAO links it from its own Members section and it lives under the DAO's realm path.** A memberstore link appearing elsewhere in a DAO page, such as in a proposal title, or pointing outside the realm is ignored, and the member list falls back to the DAO's own roster.
### Your vote is recognised only by your exact address or username (2026-09-16)
<!-- categories: memba -->
- **"You voted" on proposal pages, the DAO dashboard's needs-your-vote list and vote notifications now match a voter only by your full wallet address or your exact registered username.** Another account whose address or name merely starts with the same characters no longer hides your voting buttons or marks a proposal as voted.
### Proposal CSV exports open safely in spreadsheets (2026-09-16)
<!-- categories: memba -->
- **The Proposal Explorer CSV export now writes every text column as quoted plain text.** Titles, statuses and authors that begin with `=`, `+`, `-` or `@` are prefixed with a single quote so spreadsheet applications show them as text instead of evaluating them; vote counts and percentages stay numeric, and the JSON export is unchanged.

### Quest vouchers and badge mints follow stored completions (2026-09-16)
<!-- categories: memba -->
- **Issue quest vouchers and badge mints only for stored completions.** A quest completion request that the database does not record (for example, a deploy proof already counted for another deploy quest) now fails instead of reporting success, and the attestation voucher and badge-mint steps each confirm the completion is stored before acting. Retrying an already-completed quest still succeeds and keeps its original voucher.
### Realm source stays on the network you are viewing (2026-09-16)
<!-- categories: memba -->
- **Realm source code shown in the Directory, Explorer and app curator review now always comes from the active network.** The short-lived source cache is kept per network and checked against the active chain, so switching networks no longer shows source loaded on the previous one.
### Legacy multisig proposals are read-only history (2026-09-16)
<!-- categories: memba -->
- **Legacy multisig proposals can no longer be marked as executed.** Wallets registered with the older, non-native key format cannot execute transactions on Gno, so the backend now refuses to record a completion for them and the transaction page no longer offers a broadcast button. Members can still view, sign and export these proposals.
- **Stored hashes on older legacy records are labelled for what they are.** A legacy record completed earlier now shows "Hash recorded (not verified against this transaction)" instead of an on-chain verification badge. Native multisig completion, which checks the chain receipt against the proposal, is unchanged.
### Shared analyst reports are bound to their inputs (2026-09-16)
<!-- categories: memba -->
- **A cached AI analyst report is only reused for the exact inputs it was generated from.** Reports are now keyed by analysis type, chain and a digest of the analysed data, so DAO-level and proposal reports, and reports for different networks, no longer overwrite each other. The public read requires the report's digest, unsupported `chainId` values are rejected, and mainnet is described correctly to the models. Existing cached reports are discarded and regenerate on demand.
- **`VITE_ENABLE_ANALYST=false` now stops analyst requests entirely**, not just the UI.

### The gno.land sale popup is gone (2026-09-16)
<!-- categories: memba -->
- **Memba no longer shows the gno.land public-sale announcement.** The sale window it advertised opened on 20 July 2026; the popup, its countdown copy and its `VITE_ENABLE_ICO_ANNOUNCEMENT` flag are removed. The Netlify variable can be deleted; it no longer does anything.

### Weighted member-key recovery (v7.7.0 candidate, 2026-09-15)

- Support the v2 founding DAO recovery contract alongside v1 role governance, with exact human/old/new-address review and checksum validation.
- Preserve former-member addresses in terminal history and revalidate roster, roles and proposal state after confirmation before requesting a wallet signature. Mainnet writes remain blocked.


### Weighted founding DAO management (v7.6.0 candidate, 2026-09-15)

- Add a separate `/NETWORK/weighted-dao/REALM` workspace for the founding host's versioned configuration, seven-person roster, typed role proposals, voting and execution. Display points, people and the independent developer route separately; preserve full uint64 IDs, exact role targets, seven-day deadlines and unavailable historical tallies.
- Read from the selected RPC and verify its chain. Reject unsupported schemas/capabilities and malformed responses without legacy metadata fallback; discard stale wallet/page reads. Refresh authorization before actions and recheck the wallet/page after confirmation.
- Disable automatic retries for these governance submissions and keep mainnet writes unconditionally blocked. Member replacement, migration, treasury and application actions remain unavailable. This candidate does not deploy a realm or activate mainnet governance.
### Alerts — contacts can be Discord roles and are pinged on WARNING too (2026-09-15)
<!-- categories: memba -->
- **The mention tag help now matches what the alerting service does.** A contact is mentioned on WARNING and CRITICAL validator alerts (never RESOLVED), and the tag can be a Discord role as well as a person: enter `&` followed by the role ID, or paste the mention Discord shows when you type `\@name` or `\@RoleName` in a channel. Role mentions are Discord only and are ignored on Slack. The form still sends the tag as typed; the service remains the one that accepts or refuses it.

### Generated DAO proposal details preserve authentic fields (2026-09-15)

- Read the generated realm's final metadata footer before selecting a proposal parser, then prefer validated structured records when available. Proposal text cannot replace the real author, status or weighted tallies, or masquerade as executable action metadata.
- Preserve full membership descriptions, including target addresses, voting power and administrative roles. Retain historical decisions from immutable templates after membership changes without inventing voter counts or approval percentages.

### Governance votes retain their electorate and network (2026-09-15)

- Bind generated DAO votes to the membership version that opened voting. Additions/removals close old open proposals as “Membership changed”, preventing removed voting power from authorizing new actions. Preserve legitimately accepted decisions and their original denominator; add native governance and frontend history regressions. Existing immutable realms require migration.
- Scope Quick Vote, pending-vote counts and vote history caches to the active chain. Ignore legacy cache entries without chain provenance; preserve same-chain reuse and post-vote invalidation.

### Archived DAOs reject management changes (2026-09-15)

- Enforce archival in generated realm execution and role-change entrypoints, matching the frontend's read-only state. Hide role-management controls for archived DAOs and when the configuration cannot be read.
- Add real Gno crossing-call checks and member-page regressions. These realm guards apply to newly generated DAOs; already deployed immutable realms require a separate migration.

### DAO creation recovery and expired proposal reads (2026-09-15)

- Validate saved drafts before resuming, restore the generated code preview, and preserve a pending draft until Resume or Discard is chosen.
- Validate optional Channels before the first wallet request. Preserve the confirmed DAO and its transaction if Channels or browser storage fails, show the incomplete setup, and avoid offering a duplicate DAO deployment.
- Derive expired voting status consistently in generated realm list/detail/JSON reads and show an EXPIRED badge without voting or execution controls. Accepted proposals retain their existing post-deadline execution behavior. Existing immutable realms require separate migration or compatible read support.

### DAO creation preserves the reviewed founding configuration (2026-09-15)
<!-- categories: memba -->
- Reject duplicate founding addresses, empty or invalid rosters, zero aggregate voting power, missing admins and inconsistent role/category lists before generating an immutable DAO. Invalid input is no longer silently filtered from the reviewed configuration.
- Validate Gno package identifiers during the first wizard step and reject duplicate members during the member step. Empty spare input rows remain optional; valid zero-power and role-less members remain supported.
- Add generator regressions and browser checks for duplicate-founder correction and invalid package names. Existing deployed DAO behavior and governance policy remain unchanged.

### Professional discovery and upcoming features (#1200, 2026-09-15)
<!-- categories: memba -->
- Rename navigation to Dev Report while preserving existing Gnolove URLs.
- Use a minimalist sun/moon header shortcut while keeping System preference in Settings and mobile More.
- Fix Dev Report cache restoration after navigating away from unfinished reads: persist only successful queries and invalidate the old serialized-promise format.
- Replace unavailable feature placeholders with responsive, clearly labelled design previews, including Marketplace, Reputation, publishing, community and game surfaces. Previews cannot mount or activate the gated features.
- Keep an App Store ecosystem directory available independently of the on-chain registry: Adena, GnoSwap, Boards, Akkadia, GnoScan and Gno Playground. Beta and preview status remain explicit; publishing, moderation and reviews retain their existing guards.

### Professional DAO and proposal preview (2026-09-14)
<!-- categories: memba -->
- An independent opt-in governance preview gives DAO overviews a wider layout, direct counts, searchable proposal status filters and keyboard-accessible proposal/member links.
- Proposal readers gain readable action details and a separate voting summary. Missing counts and thresholds remain explicitly unavailable; network failures offer contextual retries.
- Existing vote confirmation, membership/archive restrictions and transaction payloads are preserved. The preview excludes creation, treasury, membership management, channels and extension routes, and remains off by default.

### Professional navigation and Folded M preview (2026-09-14)
<!-- categories: memba -->
- A separately opt-in shell groups desktop navigation and offers Home, DAOs, Tokens, Directory and More on mobile. Existing routes, wallet-only links and unavailable-feature gates remain intact.
- The mobile preview menu adds a visible close action, readable controls, keyboard focus containment and reliable focus return on iPhone.
- The selected Folded M is available as editable vector masters, wordmarks, app icons and a sharing-card proposal. Existing production identity and shared-link metadata remain unchanged.

### Professional Validators preview (2026-09-14)
<!-- categories: memba -->
- An opt-in presentation preview gives Validators a wider workspace, readable table, Light / true Black surfaces and expandable mobile network overview. Additional metrics remain available through All columns; existing queries, sorting and detail routes are preserved.
- Health filtering includes Unknown explicitly; degraded/down explanations are visible beside the status, and failed initial reads offer a contextual retry. Dedicated preview CI covers the stacked branch.
- The presentation flag is off by default and only applies to network-prefixed Validators overview routes. No contract or network capabilities are enabled.

### Follow device appearance or choose Light / Black (2026-09-14)
<!-- categories: memba -->
- Theme controls now offer System, Light and Black in the desktop top bar, mobile More menu and Settings. System follows device appearance changes; explicit choices stay fixed and synchronize across tabs. Existing saved Light/Black choices remain compatible.

### Refresh dependency security floors (2026-09-15)
<!-- categories: memba -->
- Raise the workspace Hono and Vitest security floors and refresh their locked versions, including Vitest's mocker dependency.
- Update the indirect gRPC-Go dependency and its required networking libraries. Gno dependency pins, wallet policy, and realm deployment settings are unchanged.

### Short touch taps reliably start and fire in Space Invaders (2026-09-15)
<!-- categories: memba -->
- Completed fire taps are held until a fixed simulation step consumes them, including slow frames and high-refresh frames with no simulation step. Held firing and deterministic daily replay remain unchanged.
- Cancelled touches, lost focus and run/menu/pause boundaries clear stale input. The mobile regression now delivers a complete tap between frames instead of relying on a timed hold.

### Arcade attestation limits include failed attempts (2026-09-15)
<!-- categories: memba -->
- The day-close worker now applies its per-cycle limit to every broadcast attempt, including failed transactions and failures to save a receipt. Failed boards can no longer leave the full attempt allowance available for later boards in the same cycle.
- Successful-attestation counts and retry parking are preserved. The cycle limit remains distinct from a daily or monthly gas budget.

### Proposal details read the realm's status field (2026-09-15)
<!-- categories: memba -->
- GovDAO proposal details now agree with the overview when a description contains words such as “restricted”: the status comes from the generated Stats section rather than the first status-like word in the page. Legacy metadata, generated Memba template footers and basedao/daokit status formats are preserved.
- GovDAO ACCEPTED now means executed in both the list and detail reader, matching its deployed lifecycle and preventing repeat-execution prompts. Other DAO types retain their existing passed/awaiting-execution behavior.
- Regression coverage uses a captured mainnet render and verifies the resulting vote/execution controls, membership and archive restrictions, and unchanged message payloads with mocked broadcasts.

### Error-report breadcrumbs redact wallet addresses and token-like text (2026-09-14)
<!-- categories: memba -->
- Sentry breadcrumbs now mask Gno wallet addresses and JWT-like text, including nested query keys and console arguments, before storage and before error or transaction events are sent. Existing error-message masking is preserved.
- Breadcrumb snapshots no longer retain mutable application objects or custom serializers. Uninspectable or oversized breadcrumbs are omitted while the surrounding event remains available.

### Validator page-size control is named for screen readers (2026-09-14)
<!-- categories: memba -->
- The desktop validator roster's page-size selector is now announced as "Validators per page". Its options and pagination behavior are unchanged.

### Mobile validator selectors keep their touch target on iPhone (2026-09-14)
<!-- categories: memba -->
- The validator roster selector now has an explicit 44px mobile height so WebKit's native control cannot collapse below the existing touch-target minimum. Desktop sizing and the native picker are preserved.

### Native multisig identity checks and transaction receipt recovery (2026-09-14)
<!-- categories: memba -->
- New multisig registration is held pending native-Gno release approval. Existing wallet records and signature history are preserved; legacy identities are not converted into different addresses.
- Prepared native creation and import validate member public keys and the expected wallet address. New creation uses canonical key order; imports preserve the original order. Native signing remains disabled by default.
- Native transactions require verified signatures over the same payload before an export is available. Completion verifies the executed transaction against the configured chain rather than trusting a submitted hash.
- After a confirmed native broadcast, receipt-save failures can be retried without broadcasting again. Browser storage must be available before sending; failures before a confirmed broadcast result still require chain reconciliation.
- Transaction review now displays native transfer amounts and fees correctly, and blocks signing when monetary fields cannot be interpreted safely.

### Links to another network open directly, and your network choice outranks the links you open (2026-09-13)
<!-- categories: memba -->
- **Opening a link to a different network no longer loads the page twice.** Memba used to start on the network you had visited last, notice that the link pointed somewhere else, and reload the whole page. It now reads the network from the link itself.
- **A network you pick in the switcher now takes priority over the network of the last link you happened to open.** Visiting a link to another network used to count as choosing it.
- **Clearing Memba's cached data in Settings also clears that saved choice.**

### The validators table works from a keyboard and with a screen reader (2026-09-13)
<!-- categories: memba -->
- **Columns can now be sorted from the keyboard,** and screen readers announce which column the table is sorted by and in which direction. Sorting used to respond only to a mouse click on the column header.
- **Each validator's name in the table is now a link to its page.** A whole row used to act as one big button, which hid the copy button and the Gnoweb link inside it from screen readers. Clicking anywhere else on a row still opens the validator.
- **Opening a row's Gnoweb link no longer also takes the table page away** behind the new tab.
- **The recent-signatures strip on each row, and the block heatmap on validator pages, are read out as one short summary** — how many recent blocks were fully signed, and which was the weakest — instead of a hundred separate labels.

### Each validator's page shows its reliability score, and what it is made of (2026-09-13)
<!-- categories: memba, network -->
- **A validator's page now shows the monitoring service's 0–100 reliability score for the last 24 hours, this week, this month and this year,** each with its tier: Excellent, Good, Watch or Critical.
- **The score always sits next to what produced it:** sign rate, missed blocks, downtime, incidents and how often they happen, alerts and proposals. The same incidents count for more in a shorter window, so a validator can be Critical over 24 hours and Good over the year on identical numbers — seeing both together shows why.
- **A window the monitoring service has no data for says "No data", never a score of zero,** so a gap in monitoring can't make a working validator look like it failed.
- The validators list does not rank or label validators by score.

### Mobile validator cards now say why a validator is flagged (2026-09-13)
<!-- categories: memba, network -->
- **On a phone, a validator marked Down or Degraded now shows the reason right on its card** — for example that its uptime has fallen below 90%, or which incident the monitoring service raised. That explanation used to live in a tooltip, which a phone cannot show at all, so the red badge appeared with no way to find out why.
- **Screen readers now hear each validator's health when they reach its card,** and the reason when something is wrong. Before, they heard only the validator's name.
- **Uptime inside those reasons is rounded like everywhere else,** instead of showing figures such as 53.459119496855344%.

### The telemetry view can finally warn you when consensus stalls (2026-09-13)
<!-- categories: memba, network -->
- **The "Doctor" panel on the live telemetry view can now flag a chain that has stopped producing blocks, or consensus that keeps failing to agree on the first try.** It was designed to do this from the start, but the source it read consensus details from never worked, so those warnings could never appear. It now uses the same monitoring data as the consensus panel.
- **The network state panel shows the voting power needed to agree on a block and how many validators the network can lose,** replacing a validator-count figure that stops matching reality as soon as validators hold different amounts of voting power. Rows that could only ever show a dash — genesis time, and a "can add validator" answer that was always hard-coded to yes — are gone.
- **The telemetry view and every validator's page no longer ask the network for consensus details every two seconds and discard the answer.** Those two background polls never produced anything usable, so removing them changes nothing you see except a lighter load on the chain's nodes. A "proposing now" badge that could never appear on validator pages went with them.

### See who can change the validator set, and how much failure the network can take (2026-09-13)
<!-- categories: memba, network, gno-core -->
- **The Network tab on the validators page now has a "Governance readiness" panel.** It shows how many members GovDAO has — the only people able to propose adding or removing a validator — and notes plainly when a single member could create and pass such a proposal alone, which is the case on gno.land today.
- **It also shows how much failure the network can currently absorb:** the number of active validators, the voting power needed to agree on a block, and how many validators could go offline before the chain stops. Alongside it, it spells out what would happen if the largest validator went offline or were removed — on today's network that would leave a chain any single remaining validator could halt.
- **It is information only.** It offers no button to act against any validator, and if membership can't be read it says so rather than showing zero.
### The validators pages fit a phone properly (2026-09-13)
<!-- categories: memba, network -->
- **On a phone you no longer scroll past a screen and a half of summary cards before reaching the first validator.** The five network stat cards now sit two to a row instead of stacking one per row, and the page stops spending a sixth of the screen width on empty margins.
- **Everything you tap is now finger-sized, and tapping search or sort no longer zooms the page on iPhone.** The section tabs, search box, sort control and page buttons were between 25 and 40 pixels tall; they now meet the 44-pixel minimum. The tabs also always fit on screen instead of cutting off the last one.
- **The live telemetry view stops cutting off its "last updated" time on narrow screens.** The status strip at the top now wraps onto a second line when it needs to, so the timestamp showing that live data is still arriving stays visible. The copy buttons beside the seed and app-hash values also show up on touch screens, where they had been invisible.

### Live consensus is visible again on the telemetry view (2026-09-12)
<!-- categories: memba, network -->
- **The "Consensus State" panel has been showing nothing at all, on every network, since it shipped.** It read a debug feed from the node directly, misread its format, and then — rather than saying so — removed itself from the page, leaving an unexplained gap. It now reads the same information from our monitoring service, which interprets it correctly, and it never silently disappears again: if the data is missing it says the data is missing.
- **It also answers a question the page could not answer before: how much failure the network can currently absorb.** It shows the validator count, the total voting power, the power needed to agree on a block, and how many validators could go offline before the chain stops. When that number reaches zero — meaning any single validator could halt the network — it says so in plain words.
- A network that has stopped producing blocks is now called out explicitly, rather than looking healthy because the server still answers.

### A validator's health now describes the present (2026-09-12)
<!-- categories: memba, network -->
- **A validator could be shown as "Down" while, on the very same screen, its last hundred blocks were all signed.** Health was decided partly by an uptime average covering the whole reporting window, and that average stays low long after an operator is back — so a validator that recovered hours ago still looked offline. Where the average and the live evidence disagree, the live evidence now wins, and the label says "Recovering" and explains the discrepancy instead of leaving a flat contradiction on screen.
- **A single serious incident used to mark a validator down indefinitely.** There was no time limit at all: the marker stayed until a newer incident happened to replace it, and the monitoring service only keeps the ten most recent incidents across the whole network — so a busy period elsewhere could permanently strand one validator's stale marker. Incidents now stop counting as a statement about the present after a day.
- **A short run of good blocks is no longer mistaken for a recovery.** Three signed blocks is three blocks; the view waits for a meaningful sample before changing its mind.
### The validators page stops hammering the chain (2026-09-12)
<!-- categories: memba, network -->
- **Every open validators tab was making about two hundred requests a minute to a single gno.land node**, and the telemetry view more. That load grew with each person watching, against one machine — exactly the sort of traffic that gets an application rate-limited or blocked, and it was heaviest precisely when the chain was already struggling.
- **Blocks never change once written, so we now only ask for the ones we have not already seen.** After the first load a refresh typically fetches a handful of new blocks instead of a hundred old ones. The roster also shows a shorter, quite sufficient signing history; the full history stays on each validator's own page.
- **A validator that is completely offline now shows as missing every block, instead of showing nothing at all.** The chain records a missed block as an empty slot with no name attached, so a validator that missed *all* of them was invisible in this view — the one case most worth seeing.

### The validator telemetry view stops hiding half of itself on a phone (2026-09-12)
<!-- categories: memba, network -->
- **On a phone, the live telemetry view was cutting off roughly half of every panel.** Not scrolling it out of view — removing it, with no scrollbar or any other hint that something was missing. Measured on a 390px screen, each card was drawn 556px wide inside a 313px column. Consensus state, peer lists and node details were all partly unreadable.
- **The voting-power bar on a validator's profile never showed its percentage.** The number was being drawn, then clipped away by the 4px-tall bar it sat inside — on every screen size, for every validator, since the panel shipped.
- Both are now pinned by tests that were confirmed to fail against the old layout, so neither can quietly come back.
### Validator health can now report a problem (2026-09-12)
<!-- categories: memba, network -->
- **The validator-health panel on the home page always said "healthy".** Not "was usually right" — it was structurally incapable of saying anything else. The chain tells us who is validating and with what weight, but never whether they are actually well; that answer comes from our monitoring service, and the panel was never asking for it. It now does.
- **"No data" no longer reads as "all good".** If monitoring is unreachable, the panel says so rather than showing a green light it cannot justify. An outage on our side is not a clean bill of health for the validators.
- **Percentages are readable again.** Uptime was printed straight from the monitoring service, so a validator at ninety-nine and a half percent showed as `99.58071278825996%` — in the table and on mobile. Every percentage is now rounded, and a metric we simply do not have shows a dash instead of `0%`, which previously looked like a validator scoring zero.

### Login keeps working when wallets change how they sign (2026-09-12)
<!-- categories: memba, gno-core -->
- **A change landing in gno.land alters the exact bytes a wallet signs.** It is needed so Ledger hardware wallets can sign gno transactions at all — the Ledger app refuses the current format outright and signs nothing. Wallets will adopt it on their own schedules, not all on one day.
- **Memba now accepts either format when checking a signature.** Without this, the day Adena (or any other wallet) updated, signing in to Memba would simply stop working — and the error would point nowhere near the cause. The same applies to approving a multisig transaction.
- **This does not loosen anything.** A signature still authorises exactly one action: the two formats can never produce the same bytes, so accepting both is not the same as accepting more. Signatures over a different account, a different amount, or a different login attempt are rejected exactly as before.
- Memba itself keeps producing the existing format, which gno.land continues to accept.

### gno.land mainnet is selectable for validator monitoring (2026-09-12)
<!-- categories: memba, network -->
- **Mainnet (`gnoland-1`) launched on 2026-09-12 and is now offered in the network selector.** What that unlocks is narrow and deliberate: the validators dashboard, chain health and network pulse. Those read from Memba's monitoring service rather than from on-chain contracts, so they work on a chain where Memba has published nothing.
- **Being selectable is not a claim that anything of Memba's runs there.** Every Memba contract is still gated off on mainnet — creating tokens, the NFT marketplace, escrow, OTC, DAOs, quests and the feed all stay unavailable, exactly as before. Visibility and deployment are separate things, and this change moves only the first.
- **The two conditions from the previous entry are unchanged**: the `samcrew` name is now registered on mainnet, but GNOT transfers are still locked chain-wide, so the commerce lanes could not move funds even once contracts exist. Nothing here depends on either.
- **Mainnet was switched on only after asking a node which chain it actually is** — the published addresses served betanet right up to launch, and answered errors for the first minutes after it. A responding address was never treated as proof.

### gno.land mainnet is pre-registered (#1162, 2026-09-10)
<!-- categories: memba, network, gno-core -->
- **gno.land's mainnet launches on Friday 2026-09-11 with the chain ID `gnoland-1`.** Memba now carries an entry for it, deliberately **hidden and empty**: the network resolves so that switching it on later is a flag flip, but it is not offered in the selector and no Memba feature claims to run there.
- **`gnoland-1` (mainnet) and `gnoland1` (betanet) are two different chains**, one hyphen apart. Earlier notes in this repo described betanet as "the road to mainnet" — that is no longer accurate, and those notes are corrected. Mainnet is a **brand-new chain** whose balances come from the audited independence-day allocation, not an upgrade of betanet.
- **Memba deploys nothing to mainnet yet, and says so** rather than showing features that would fail. Two things have to happen first, neither of them ours alone: the `samcrew` name has to be granted on mainnet by gno.land governance, and mainnet's launch settings **lock all GNOT transfers** — so escrow, OTC and the marketplace could not move funds even if they were deployed. That lock lifts on **Monday 2026-09-14**, the announced moment tokens become transferable; the `samcrew` name grant has no such date and is the constraint that actually holds.
- **There is no mainnet faucet**, by design. Test-network faucet links are not shown for mainnet.
- The addresses gno.land has published for mainnet were checked on 2026-09-10 and are **still serving betanet today** — they get pointed at the new chain when it launches. Memba will only switch mainnet on after asking the node which chain it actually is, rather than trusting that an address responds.

## [v7.5.0] — 2026-09-07

### Memba lives on Pearl (#1091, #1117, #1119, 2026-08-31)
<!-- categories: memba, network -->
- **Memba's home network is now Pearl (`pearl-1`)**, gno.land's newly launched testnet. Pearl was first pre-registered as a hidden, fail-closed network so that the cutover was a flag flip; it became the default network on 2026-08-27. **Betanet (gnoland1) is selectable again** — the long-lived chain on the road to mainnet; Memba deploys nothing there yet, and its pages say so instead of pretending otherwise.
- **Every Memba feature now runs on Pearl**: DAO governance, the social feed, reviews, quests, the App Store, tokens, collectibles and the marketplace — deployed to the chain in one combined ceremony on 2026-08-31 and verified artifact-by-artifact. The "not deployed yet" notices are gone; the network selector's default carries the full app.
- **The backend follows in the same window**: the feed indexer, home snapshot and activity data read Pearl, with fresh history starting at the deployment.
- **Deployment record**: 32 artifacts published to `pearl-1` on 2026-08-31 from the samcrew 2-of-2 multisig (account #225), sequences 0–34 across blocks 98865–100538, in the ceremony order deps (6) → gnodaokit (7) → core (9) → commerce-v2 (8) → p0-guards (2). Every artifact is recorded per-path in `realm-versions.json`'s `pearl` section with its sequence, height, tx hash, source commit and an on-chain `vm/qfile` file count, and each was re-verified independently after the fact against a second node with a negative control. Sequences 13–15 are absent on purpose: they were spent on three rejected broadcasts of a standalone `tokenfactory` mirror whose package name did not match its path element — nothing was published there, and that path stays free.
- **Fee paths verified before anything was switched on**: the marketplace realm reports the same address the app expects (`g1y4y37d…`), and the shared fee spine already pays the DAO treasury (`g10kw7e55…`) at 2.0% for collectibles and services and 0.5% for tokens — so no correcting transaction was needed. Marketplace registration is deliberately still pending: it waits on the collectibles indexer, which waits on monitoring being wired, and the collectibles, services and token features stay switched off until the two-wallet live-money check passes.

### Sapphire sunset (#1126, #1138, #1139, 2026-09-02)
<!-- categories: memba, network -->
- **Sapphire (`sapphire-1`) is retired.** Our sentry node for it stopped answering on September 2, a week ahead of the chain's formal September 9 sunset, and Memba no longer targets the chain; the official host still answers, but nothing Memba relied on still pointed there. Sapphire no longer appears in the network selector; a remembered sapphire selection or an old `/sapphire/...` link lands on Pearl instead of a dead chain. The hidden entry stays in the network registry on purpose — it is what turns those into Pearl instead of an error, matching how topaz and test13 retired before it.
- **Sapphire sessions end here.** Tokens issued while signed in on Sapphire are no longer accepted; the app notices the rejection and asks for one clean re-login on Pearl.
- **Failover now has somewhere to go.** When the primary RPC node fails, the backend retries a built-in list of backup nodes; that list still named only Sapphire hosts. It now carries the two Pearl nodes the app itself uses (the public canonical and our sentry). This was the one default live in production, because the backup list is not overridden by any secret.
- **Every other default follows.** The render, marketplace, quest-verification, home-snapshot, activity-indexer and NFT-poller endpoints defaulted to Sapphire when their environment variable was unset; they now default to Pearl, as do the badge-mint and activity-bot command-line tools and the AI analyst's chain description (Pearl added, Sapphire marked retired). The backend deploy manifest, the environment examples and the frontend's built-in RPC fallback describe Pearl too. Production already set these explicitly, so behaviour there is unchanged.
- **Guarded against recurrence**: five new tests fail the build if any built-in RPC or indexer default ever names a retired chain again, and the "not deployed on this network" notice points at Pearl rather than Sapphire.

### DAO pages read the daokit realm (#1113, #1114, #1115, #1116, 2026-08-27)
<!-- categories: memba -->
- **The DAO home page showed zero members and zero proposals for MembaDAO — while the chain's own page for the same DAO listed its members just fine.** The DAO realm Memba deploys (gnodaokit's basedao) organizes its pages differently from what the app expected: the member and proposal lists live on their own sub-pages, as tables, instead of on the front page. The app now recognizes that layout and reads the lists where they actually are, including their pagination — and each realm's render dialect is discovered once and remembered rather than re-detected on every read.
- **Opening a proposal page could show an empty shell titled "Proposal #1" for a proposal that does not exist.** The realm answers requests for unknown pages with a tiny "404" note, which the app mistook for a real proposal page and dressed up as an empty proposal. It now recognizes that answer, tries the address the realm actually serves proposal details on, and shows a proper "not found" when there is genuinely nothing there. Proposal detail pages from this realm now parse fully: title, description, status, the vote tally, the proposer, and the proposed action.
- **Saving MembaDAO to your watched DAOs never produced a "New Proposal" notification.** The alert counted proposals off the DAO's front page — and this DAO's front page doesn't carry a counter; its counts live on the proposals and history pages. The watcher now reads them from where they actually are, so a new proposal in a watched DAO of this kind rings the bell like any other.
- **DAOs whose members are organized in tiers (like GovDAO) silently showed at most ~28 members.** The member list walked the on-chain pages by following "next page" links — but from page two onward, the first link on each page points *back* to page one, so the walk stopped there. The list now reads how many pages exist up front and fetches them all — room for ten times the largest current roster. Finding a specific member's role got the same fix.

### Block Party, dark and kill-switched (#1128, #1130, #1131, #1143, 2026-09-04)
<!-- categories: memba -->
- **Production Daily is still deliberately paused by the backend kill switch** (`BLOCKPARTY_ENABLED`), which now disables the whole feature rather than one endpoint. The daily seed defaults to Pearl and is read from a single node whose chain identity is verified before any seed is trusted. Nothing in this release enables, deploys, reseeds, or alters any live chain or stored score.
- **The board you play is the board the server issued.** A cold load used to start you on a placeholder board before the day's challenge arrived (and never re-seeded), so ranked replays were scored against a board you never saw; the daily now re-seeds the moment it loads, and a background refresh can no longer wipe a run in progress. The result sheet appears only after a real seeded run ends — no more phantom "Round complete" over a dead board — and a failed fetch shows a plain error notice with Retry (plus the Practice escape hatch).
- **An outage can no longer look like an empty competition.** Daily challenge, leaderboard, streak, and submission failures have their own messages and retries. A saved challenge is visibly unranked and can become a Practice board, but it cannot enter the leaderboard until the service confirms it live.
- **Uncertain submissions are safe to retry.** The server returns the same authoritative result for an exact replay retry, keeps a different later replay as a clear first-result conflict, and updates streaks transactionally without counting the same day twice.
- **The impossible target is gone without changing the game.** TypeScript and Go now agree on a deterministic score ceiling, backed by million-seed calibration evidence; legacy targets above that ceiling are hidden while scoring, RNG, move budgets, hashes, and old replays remain unchanged.
- **The headline claim is finally visible**: each daily shows *which* Pearl block seeded it — height, hash and a Verify link to the public re-derivation script — instead of fetching that proof and never rendering it. The game also has a new Pearl-native signal-board presentation: Daily and Practice are clearer, guest bests and streaks persist, share links retain their UTC date without private data, and the board supports accessible keyboard and captured touch input, reduced motion, light/dark themes, screen-reader context, and 320 px through short-landscape layouts.
- Under the hood: the end-to-end test that "passed" against no backend at all (it was asserting the flash bug) now plays a real seeded board through a stubbed backend and pins the error path.

### Space Invaders v1 (#1132, #1134, #1135, #1145, 2026-09-05)
<!-- categories: memba -->
- **The route is on, certification is off.** The game ships behind `VITE_ENABLE_SPACE_INVADERS`; the daily certify lane (day-close attestation and the on-chain leaderboard) stays behind `VITE_ENABLE_SPACE_INVADERS_CERTIFY`, which remains off until its owner ceremony.
- **The debug-style rectangles are now an original arcade world.** Procedural row-specific signal creatures, a relay skiff, damaged bunkers, a circuit-starfield, deterministic cosmetic effects, wave and impact feedback, and a responsive cabinet give the game a distinctive Pearl-native identity without changing certified simulation state.
- **Daily play is deliberate and honest.** Players explicitly choose Daily or Free Play, locally verified runs are described as queued until day-close attestation, and the HUD, pause, result, and operator guidance states remain stable across desktop, 320 px portrait, and short landscape layouts.
- **Controls now belong to the game, not the page.** Keyboard input is focus-scoped, touch uses safe pointer ownership and cancellation, hidden or blurred play auto-pauses, WebAudio cleans up correctly under React StrictMode, and reduced-motion, mute, live announcements, 44 px targets, and mobile WebKit/Chromium checks are covered.
- Under the hood: the input contracts were pinned in tests before certification wiring landed; the certify path gained pause/quantization determinism, an O(T+D) replay cursor, daily mode and submit wiring; and the certify runbook targets Pearl and names the multi-game flags. The deterministic engine, scoring, replay version, wire format, verification worker, backend, realm, and production flags are unchanged.

### Security (#1098, #1137, #1140, #1141, #1142, #1146, 2026-09-04)
<!-- categories: memba -->
- **Dependency security floors can no longer settle below patched versions (#1140).** Frontend and workspace override floors now compel `fast-uri` 3.1.7 and 4.1.4 or newer instead of permitting vulnerable versions below their lockfile resolutions, closing eight high-severity URL parsing and host-confusion alerts plus the September 2 unclosed-authority advisory. The installed MCP SDK dependency tree resolves `qs` at 6.16.0 or newer (the request-parsing advisory carried through its Express/body-parser dependencies — not a phantom frontend-only alert; Memba's two MCP entrypoints use the SDK's stdio transport rather than an HTTP listener), and `fflate` and `@humanfs/node` resolve at their published patched floors. Both lockfiles were regenerated so CI installs the remediated versions rather than relying on manifest intent alone.
- **browserslist raised past two high advisories (#1137)**: unbounded query-cache growth and a prototype write via untrusted custom stats, which had turned the dev-tree audit gate red on every pull request. Lock-only floor raise to 4.28.8.
- **The codegen path-injection class is closed (#1098).** The candidature realm generator interpolated its realm path's last segment into the emitted `package` declaration without validating the path first, so a path carrying a newline could append arbitrary code to a realm that is immutable once deployed; it now validates like its four sibling generators, and the choke point that emits generated source refuses the same shapes. Latent rather than live — the generator had no callers yet.
- **grpc bumped to v1.83.1 (#1141, GHSA-vp52-pcj8-j9qc)**: closes an out-of-memory condition reachable through HTTP/2 DATA-frame fragmentation.
- **NFT media fetches keep destination checks authoritative (#1142).** The public NFT image and metadata proxies now enforce a public-unicast destination policy at the connection boundary, rejecting the IPv4 current-network range, unspecified and non-globally-reachable special-purpose addresses, IPv4-mapped IPv6, private or metadata addresses embedded through known NAT64 forms, and transition ranges without guaranteed global reachability such as 6to4. Outbound NFT media and link-preview requests no longer inherit operating-system proxy settings or process-global TLS dial hooks, which could otherwise resolve or dial the requested host after Memba had validated a different destination and defeat the DNS-rebinding protection that pins each connection to the checked destination. Primary and fallback IPFS gateway settings pass the same HTTPS and public-destination validation before use; link-preview redirects keep the feature's 80/443 port allowlist, and arbitrary public HTTPS NFT media remains supported.
- **A resolver outage is an upstream failure, not a misconfiguration (#1142).** A DNS outage on a correctly configured gateway is reported as HTTP 502 with a warning log rather than HTTP 500 with an error log; an unknown gateway hostname still fails as configuration.
- **CodeQL stays out of test fixtures (#1146)**, and two escape-order nits it had flagged were fixed.

### Wallet activation's one-click button works now (#1079, 2026-08-16)
<!-- categories: memba -->
- **The "Activate My Wallet" button shipped in v7.4.0 turned out to be refused by the wallet itself** — Adena does not let apps submit the kind of transaction it used (a coin transfer to yourself), a limitation that only surfaced on the button's first real use. Activation now makes a different, equally tiny transaction — a small note written to your own on-chain profile, nothing sent anywhere — of the kind Adena accepts from apps every day.
- The wallet's confirmation window also now names the action it is signing instead of showing "unknown".
- **The "Get GNOT from Faucet" button led to an error page.** It pointed at the faucet's machine-to-machine address, which answers a browser with "405 Method Not Allowed". It now opens the faucet hub — the page with the working faucet for the current network — like every other network's faucet link already did.
- If you already activated by sending yourself a token from the wallet directly: that worked fine and nothing changes for you.

### Pearl-true defaults and docs (#1147, #1148, #1149, #1150, #1151, #1153, 2026-09-07)
<!-- categories: memba -->
- **The MCP servers and the gno-rpc package default to Pearl (#1147).** The `gno-rpc` client, both MCP servers and the agent-registration script used to bake in a test13 node that no longer exists; when no endpoint is configured they now talk to the Pearl canonical node and register against `agent_registry_v2`.
- **Fresh backends start at Pearl heights (#1149).** A backend started without `FEED_START_BLOCK` used to begin tailing at the Sapphire feed height; it now starts at the Pearl `memba_feed_v1` deployment (production already sets the value explicitly). The NFT indexer's built-in start height was a test13-era block above the Pearl head, so re-enabling it would have indexed nothing; the default is now the earliest Pearl deployment height among the watched NFT realms (`memba_collections`, eight blocks before `memba_nft_market_v3_2`) and the watched-realm list names only the Pearl artifacts. The indexer stays disabled pending observability wiring.
- **The legacy `AGENT_REGISTRY_REALM` environment alias is retired (#1149)** one release after v7.4.0 as planned; the canonical `AGENT_REGISTRY_REALM_PATH` (default `agent_registry_v2`) is the only setting read, and a set-but-ignored alias is logged once at startup.
- **The public docs say what is true (#1148, #1150, #1151).** The README and public docs describe Pearl as home and Sapphire as retired, historical runbooks and ADRs are stamped so retired-chain steps read as history, and the end-to-end suite and code comments say Pearl where they still claimed a retired default chain.

- The deployment pipeline's "TX" link used to point at gnoweb's non-existent `/tx/<hash>` route, so it 404'd for every DAO, multisig and token ever created; it now opens the transaction on gnoscan for the active chain (gnoscan indexes `pearl-1` and `gnoland1`), and on a chain gnoscan does not index the hash is shown as plain text instead of a dead link. Hashes display in one stable lowercase-hex form whether the wallet returned hex (Adena 1.20.5+) or base64 (older Adena, raw `broadcast_tx_commit`).
### Under the hood and accessibility (#1080, #1096, #1097, #1100, #1101, #1102, #1103, #1104, #1105, #1106, #1108, #1109, #1110, #1111, #1112, 2026-08-24)
<!-- categories: memba -->
- **The money-path modal is a real dialog (#1100)** — proper dialog semantics for assistive technology, and a layout that works on a phone.
- **Every tablist shares one keyboard contract (#1101, #1102, #1103).** Arrow-key navigation and focus handling were hand-rolled fifteen times; they are now one shared implementation, adopted across eight more tablists and the gnolove surfaces.
- **react-query waves 1–6 (#1104, #1105, #1106, #1108, #1110, #1111).** Three money-path pages, DAOMembers, MultisigHub, CandidaturePage, ChannelsPage, ProfilePage, eight more pages, DAOList, DAOHome and the fetch-shaped component tier moved off fetch-in-effect onto react-query, so their data is cached, deduplicated and refreshed consistently.
- **The set-state-in-effect ratchet is locked at zero (#1097, #1112)**: every remaining warning resolved, and the lint ratchet can only go down.
- **Stale-network sweep (#1109)**: the last live references to dead chains retired.
- **Hermetic grc20 guard tests (#1080)** pass under any `VITE_GNO_CHAIN_ID` pin, and **the runbook's alert thresholds are executable (#1096)** — expressed as rule files rather than prose.
- **Dependencies**: fourteen Dependabot bumps (#1044, #1083–#1087, #1089, #1092, #1093, #1107, #1121–#1123, #1136) across @sentry/react, the tanstack, remotion, bufbuild and eslint groups, protobuf, modernc sqlite and cosmos-sdk, plus the dev-deps groups.

### Temporarily dark, on purpose (2026-09-07)
<!-- categories: memba -->
- **Block Party** is paused by the backend kill switch (`BLOCKPARTY_ENABLED`); its Daily switches on after the owner ceremony.
- **Space Invaders certification** (day-close attestation and the on-chain leaderboard) stays behind its flag; the game itself is playable behind its route flag.
- **The arcade multi-game certify realm** is not deployed on Pearl. The certify pipeline fans out to multiple games but ships dark by default (#1133): with `MEMBA_ARCADE_GAMES` unset only BARRICADE is accepted, exactly as before.
- **Commerce and the marketplace** — tokens, collectibles, services (escrow) and OTC — are deployed on Pearl but switched off until the two-wallet live-money check passes; the **NFT indexer** stays disabled until observability is wired, and marketplace registration waits on it.
- **Marketplace v2** stays behind its flag, and **reactions** stay off.
- Mainnet is not authorized; nothing in this release targets it.

## [v7.4.0] — 2026-08-16

### The feed no longer depends on a single blockchain node (2026-08-16)
<!-- categories: memba, network -->
- **The background process that reads feed posts off the chain was the last part of Memba still tied to exactly one blockchain node.** When that node went away in August's network shutdown, the feed silently stopped for hours — everything else had backup nodes to switch to, but this one path didn't. It now walks the same ordered list of backup nodes the rest of the app uses, switching automatically when a node is unreachable or refuses to answer.
- A node that answers with something malformed is still treated as an error to investigate rather than silently papered over by asking a different node — switching only happens when a node can't or won't answer at all.
### The feed's indexing engine now reports its own health (2026-08-16)
<!-- categories: memba -->
- **The background process that brings feed posts from the chain into the app used to report nothing about itself.** When it worked, it was silent; when it silently stopped, it was silent in exactly the same way — which is how two past outages ran on unnoticed. It now continuously publishes how far it has read, how far the chain has advanced, and the gap between the two, plus a heartbeat line in the server logs every five minutes saying it is alive and at what height.
- Purely internal plumbing — nothing changes in the app — but it is what lets the operators notice a stalled feed in minutes instead of finding out from a user.
### Signing in on a fresh network now walks you through activation (2026-08-16)
<!-- categories: memba, network -->
- **First sign-in after the move to Sapphire used to dead-end on "Authentication failed."** On a brand-new network your wallet has never sent a transaction, so the chain doesn't know its public key yet — and the wallet won't produce the signed proof Memba's sign-in asks for until it does. Memba refused the sign-in (correctly: accepting it without proof would let anyone claim anyone's address) but told you nothing useful about why, and the screen that fixes it — a one-click activation that sends 1 ugnot to yourself to register your key — could only ever appear *after* a successful sign-in. On a fresh network that ordering is exactly backwards, and every single user's first sign-in hit it.
- **Now the refusal opens the activation screen directly.** It explains what's happening, sends you to the faucet first if your balance is zero, performs the one-tiny-transaction activation through the same safety-guarded path as every other Memba transaction, and signs you in right after. If you'd rather not, "Not now" returns you to browsing — a failed sign-in never locks you out of reading.
- The security posture is unchanged: sign-ins still require cryptographic proof of key ownership. What changed is that the one situation where that proof cannot exist yet now leads somewhere instead of nowhere.
### Memba now runs on the Sapphire test network (2026-08-15)
<!-- categories: memba, network -->
- **The app's home network is now Sapphire (`sapphire-1`).** Topaz — the network Memba ran on — was decommissioned on 12 August: its servers stopped answering, and the Adena wallet's 10 August update had already removed it and moved everyone's wallet to Sapphire. For three days the app could load but nothing on-chain worked. Memba's contracts were redeployed to Sapphire on 15 August — every deployment was verified on the chain itself, artifact by artifact, before the switch was flipped.
- **What you need to do: sign in once, on Sapphire.** Your wallet is already there (Adena moved it for you). Any old signed-in session tied to Topaz is refused cleanly and cleared — you land on a working "connect" button, not a broken app. Usernames and addresses carry over unchanged; they are the same on every gno.land network.
- **The social feed starts fresh.** Feed posts live on the chain that hosted them, and that chain is gone — showing the old posts as if they were current would have been a lie (and, technically, would have silently swallowed new posts, because post numbering restarts on the new chain). The Topaz feed history is preserved in our backups; the live feed begins again on Sapphire.
- **Temporarily unavailable, on purpose: creating tokens, and everything that moves funds.** The token factory, NFT marketplace, escrow and OTC trading were deliberately NOT redeployed in this first wave. Redeploying a contract bakes its settings in permanently, and one of them (the token factory's fee) deserves a decision rather than a copy-paste. Those lanes stay switched off — with their build-time safety gate re-armed — until their own deployment ceremony.
- **Old Topaz links stay honest.** A bookmark to a `/topaz/…` page still resolves; you get the degraded "chain unreachable" view and a working network switcher instead of a blank or fake-live app — the same treatment retired networks have had since test13.
- **For agents and integrators:** the published endpoints (`llms.txt`, the SKILL guide, README) now point at Sapphire — the login example's chain id included, since the old one is now actively refused.
<!-- categories: memba -->
- **A sign-in aimed at a network Memba isn't serving used to appear to succeed, and then nothing worked.** You would connect your wallet, get signed in, and every single action after that would be refused. Refreshing did not help and neither did signing in again, because the sign-in itself kept "succeeding" — the only way out was clearing the site's stored data. Memba now refuses that sign-in up front and tells you your wallet is on a different network than the page you are on, which is something you can fix in one click.
- **A sign-in that has gone stale for any other reason now signs you out instead of leaving you stuck.** Previously the app only ever forgot a session when it reached its natural expiry time, so a session the server had already rejected sat there for hours with the app still showing you as signed in. It now notices the rejection and returns you to a signed-out state with a working "connect" button.
- This matters right now because the Adena wallet has stopped offering the network Memba runs on and is moving people to a different one, so the mismatch this fixes is exactly what they would otherwise hit. It is also a prerequisite for moving Memba to Sapphire — without it, anyone with a bookmark of the current network would be locked out by the switch.
### Alerts — mention tags and linked webhooks are finally saved, and old contacts can be repaired (2026-08-12)
<!-- categories: memba -->
- **Every alert contact ever created from this form was saved without its mention tag and without its linked webhook.** The form said it had worked, the contact appeared in the list, and nothing was wrong on screen — but the two fields that make a contact useful were dropped in transit and stored empty. Because a mention is only sent to the webhook a contact is attached to, none of these contacts could ever ping anyone on a CRITICAL alert. The whole feature quietly did nothing. Both fields are now sent under the names the alerting service expects, and they save.
- **Contacts saved by the old version can be repaired by editing them** — you do not need to delete and recreate them. Pick the webhook you want, re-enter the tag, and save.
- **A contact the alerting service refuses now tells you why, instead of appearing to save.** The service checks that a mention tag is numeric, that the webhook you picked is yours, and that the contact still exists; each of those refusals is now shown in the form with the service's own wording.
- **The "Linked Webhook" list no longer offers GovDAO webhooks.** Mentions are only ever sent on validator alerts, and the two kinds of webhook are numbered independently, so a GovDAO entry in that list could attach a contact to an unrelated validator webhook. Only validator webhooks are offered now.
- **A contact with no webhook to attach to is refused up front**, rather than being saved as one that can never fire.
- **The mention tag field now explains what it wants and keeps explaining it** — the raw numeric user ID, where to find it in Discord, and the fact that mentions only fire on CRITICAL alerts and are never sent to Telegram. Previously the only hint was a placeholder that vanished as soon as you started typing.
- **Deleting a validator webhook now clears the contacts attached to it from the list straight away**, instead of leaving rows on screen that no longer exist.
### Groundwork for the move to the Sapphire test network (2026-08-11)
<!-- categories: memba, network -->
- **Adena, the wallet Memba runs on, has stopped shipping Topaz.** Its 10 August release removes Topaz from the list of networks it offers and replaces it with a newer test network called Sapphire. When the wallet updates itself, anything it was holding for Topaz — the permission it remembered for Memba, your token list, and your signed-in session — is cleared, and the wallet moves you to Sapphire. Memba currently runs on Topaz, so as that update reaches people they will find their wallet and the app pointing at two different networks.
- **You can add Topaz back to the wallet by hand, but treat it as a stopgap.** The wallet still supports adding a network manually, and doing so works. It is not something to rely on: the same clean-up runs when the wallet migrates its stored data, so a hand-added Topaz can be removed again.
- **This release contains the preparation for moving Memba to Sapphire, and nothing you can see yet.** Sapphire is now a network the app knows how to reach — its blockchain nodes, its transaction index, its faucet and its explorer are all configured and verified working. It is deliberately left switched off: it does not appear in the network menu, none of Memba's features are switched on for it, and every part of the app that decides which network to read from still says Topaz.
- **Nothing is live on Sapphire yet, and the app says so plainly rather than pretending otherwise.** Memba's contracts have not been deployed there. Anyone who reaches the Sapphire address directly gets a clear notice that Memba is not on that network yet and a way back to Topaz, instead of a normal-looking app with nothing in it. Creating tokens, trading collectibles and every other feature that moves funds stay switched off there until the contracts are actually deployed and checked.
- Doing the groundwork separately means the switch itself, when it comes, is a small and reviewable change rather than one large one made under time pressure.
### Alerts — the webhook chain field is fixed, and its dropdown now reflects reality (2026-08-11)
<!-- categories: memba -->
- **Saving a validator or GovDAO alert webhook always failed.** The chain you selected — or left as "All chains" — was sent to the alerting service under a field name it didn't recognise, so every create or edit was rejected outright with a "chain is required" error, regardless of what you picked. The field is now sent under the name the service expects, and saving works.
- **The chain dropdown now asks the alerting service what it actually supports, instead of reusing Memba's own network list.** The two lists don't match — the alerting service refers to Betanet by a different name, and separately supports a chain, Sapphire, that Memba doesn't otherwise offer — so the old dropdown could offer a chain the service would reject, or omit one it accepts. Selecting "All chains" is no longer offered on a new webhook, because the service does not support an unscoped one.
- **A webhook saved on a chain other than the one you're currently browsing no longer vanishes from the list.** It used to be silently created, then hidden — reachable by neither editing nor deleting it, with no error to explain why. All of your webhooks are shown regardless of chain, each carrying a badge naming which one it's scoped to.
- **A rejected webhook now tells you why.** Something like an unsupported channel URL used to fail with no explanation; the alerting service's own reason is now shown in the form.
- **An account with no webhooks configured yet now shows a message saying so**, instead of a blank panel.
### Newly created DAOs, channels, agent registries and escrows will deploy again (2026-08-11)
<!-- categories: memba, gno-core -->
- **The contract code Memba writes for you when you create a DAO could no longer be published to the chain.** gno.land changed how contracts read their stored data — a lookup that used to answer with both "the value" and "was it there?" now answers with just the value, and there is a separate way to ask whether something exists. Memba was still writing the old form, so every contract it generated — DAOs, channels, agent registries and escrows — was rejected by the chain before it could go live. All four generators now use the new form.
- **A second, independent rejection is fixed too.** The chain now insists a contract's internal name match the last part of its address. The candidature contract had its name written in by hand, which no longer matched, so it could not deploy either. It now derives the name from the address like every other generator.
- **The check that was supposed to catch this had been passing against a version of gno.land no live chain runs.** It is now pinned to the same release the chain we deploy to actually runs, so it tests against reality. Both problems above had been invisible for exactly that reason.
- Existing deployed contracts are unaffected — this only concerns newly generated ones.

### Security — a router flaw is now fixed rather than accepted (#1049, #1043, 2026-08-10)
<!-- categories: memba -->
- **Updated React Router, which handles every page navigation in the app, to the release that fixes a cross-site request forgery flaw.** The flaw only affects a server-rendering mode Memba does not use, so it was never reachable here — which is why it had been formally accepted with a written justification rather than patched.
- **That justification had expired.** It said the only available fix was a disruptive major upgrade. On 7 August the advisory was updated with a second affected range and a fix backported to the version line Memba already runs, so a plain patch update became possible.
- **The acknowledgement has been removed from both security gates rather than left in place.** An accepted-advisory entry is recorded by identifier with no version attached, so leaving it would have gone on suppressing the same warning after the fix shipped — including if a future change quietly reintroduced an unfixed version. Both gates now hold no exceptions at all: every high-severity advisory has to be fixed.

### Security — three dependency floors had stopped enforcing their minimums (#1053, 2026-08-10)
<!-- categories: memba -->
- **Updated the HTML sanitiser Memba runs over user-supplied content.** `dompurify` — which cleans realm READMEs, source-code views, reviews, validator profiles and blog posts before any of it is rendered — sat one patch release behind a fix, and is now current.
- **Cleared two high-severity advisories out of the build toolchain.** A denial-of-service in `brace-expansion` and a host-confusion flaw in `fast-uri` were both present in the tree the security audit inspects. Neither one ships to the browser — both arrive through the Sentry build plugin and run only while the app is being compiled — but they still failed the audit, and with it the CI of every open pull request, until they were cleared.
- The cause was the stale-floor trap the manifest already warns about: `fast-uri` and `dompurify` each carried a version floor pinned *below* the version that fixed their advisory, which enforces nothing because a floor permits an upgrade without compelling one, and `brace-expansion` had no floor at all. All three now sit at or above their patched versions.
- The `brace-expansion` floor is deliberately scoped rather than global. Its version 5 exports its function under a name, where versions 1 and 2 export the function itself, so raising every copy at once would hand ESLint's copy an object where it expects something to call and break linting outright. Only the line that already expects version 5 is raised; the older consumers are left alone.

### Feed posts appear again after our Topaz node was retired (2026-08-10)
<!-- categories: memba, network -->
- **New feed posts stopped appearing for about six and a half hours on 10 August, and now work again.** The blockchain node we ran for Topaz was moved over to the new Sapphire test network that morning, which left the part of the backend that watches for new posts talking to an address that no longer existed. It kept retrying instead of switching to a working node, so the feed stayed frozen at the last post it had seen. Reading the app, browsing, and everything else carried on working normally throughout — only newly published posts were missing.
- **The rest of the app was quietly running on the same retired address**, including the home page, the marketplace pages and quest verification. Those all had a working backup node to fall back on, so you would not have noticed, but every request was paying for a failed connection first. They now go straight to a node that works.
- **Topaz has a second node again.** With our own node retired, Topaz was down to a single point of failure. It now falls back to Onbloc's public Topaz node, so a hiccup on one no longer means a failed read.

### Token Factory and Feedback are now available on Topaz (2026-07-31)
<!-- categories: memba -->
- **The Token Factory and the Feedback board work on Topaz.** Both contracts went live on Topaz in the 31 July deployment, and the app now recognises them there instead of treating them as missing. The GnoBuilders badges contract is recognised too.
- **Worth knowing before you create a token:** the factory charges a 2.5% platform fee, and it is charged in the token you are creating, not in GNOT. Creating a supply of 1,000,000 mints you the full 1,000,000 and additionally mints 25,000 to the Samouraï Coop address, so the total supply ends up at 1,025,000 and your share of it is about 97.6%. The same 2.5% applies to **every later mint**, not only the initial supply. Faucet claims are free of it.
- Deliberately **not** switched on yet: the NFT marketplace and launchpad, the services escrow, and the token OTC desk. Those contracts are deployed on Topaz, but each one holds user funds, so they are being enabled separately rather than as part of this change.

### Betanet — removed from the network switcher, and its realm gating no longer fails open (2026-07-31)
<!-- categories: memba -->
- **Fixed the app presenting a working marketplace on a chain where none of our contracts exist.** Betanet was selectable from the network switcher, but Memba deploys nothing there. The check that decides whether a contract is available on the current network treated "this network has no list of available contracts" as "everything is available" — so on Betanet every commerce feature reported itself as ready, and the NFT marketplace rendered in full, down to an invitation to launch a collection. Signing in there had the opposite problem: the login itself succeeded, then every subsequent request was rejected, with no way back other than switching networks by hand. Betanet is now hidden from the switcher and declares that our realms are not deployed on it, so anyone arriving from an old link sees a plain notice instead of a marketplace that cannot work. Existing Betanet links still resolve.
- **A stale Betanet selection now heals itself — including your bookmarks.** If your browser remembered Betanet, it is restored as Topaz instead of leaving you on a network you can no longer pick from the switcher. This applies to saved links too: an older bookmark without a network in its address used to reopen on Betanet even though the home page had already moved you off it. Betanet links you follow directly still open, and the switcher always lists the network you are actually on, so you can always move off it.
- **The webhook chain field no longer goes blank on an alert saved for a hidden chain.** Editing a webhook scoped to Betanet showed an empty chain selector while quietly keeping the old chain on save, so you could neither see what it was set to nor change it. The saved chain is now always listed, marked as no longer offered.
- **The "chain unavailable" notice no longer suggests switching to a network without our contracts.** It offered Betanet whenever the main chain was struggling; it now stays silent rather than sending you somewhere nothing works.
- The underlying check now **fails closed**: a network with no declared contract list gates everything rather than allowing everything. Betanet carries an explicit empty list, and the live networks are unaffected.

### Explorer links — every "view on gnoweb" link has been broken since the Topaz cutover (2026-07-31)
<!-- categories: memba -->
- **Fixed every external explorer link in the app pointing at a server that does not exist.** Links out to gnoweb — realm pages, user profiles, validator profiles, activity-feed entries, the Directory's realm previews — were built by pasting the chain's id into a hostname. That works only where a network's short name and its chain id are the same word. On Topaz they are not (`topaz` versus `topaz-1`), so since the cutover every one of those links pointed at a hostname that has never existed, and clicking any of them failed to load. The address is now recorded per network alongside its other endpoints rather than assembled from the chain id.
- **Fixed the Directory's realm and token drawers linking to the wrong chain.** Those drawers built their "view on gnoweb" address from a second, separately maintained list that was never given a Topaz entry, so they fell back to mainnet `gno.land` — where our realms do not exist and the link 404s. Betanet was pointed at mainnet too, and now uses its own explorer. Both the drawers and the app's other explorer links now read one address per network, so adding a network cannot leave one of them behind again.
- Also removed the last places the app still treated the retired `test13` testnet as the live one: the Tokens and NFT marketplace lanes fell back to it when no network was in the URL, and the Team Hub's "Data: mainnet" note — which tells you the roster comes from gnolove's mainnet source rather than the chain you are on — was only ever shown on `test13`, so the cutover silently removed it — it now appears on any test chain, and stays hidden on Betanet. Old `test13` links still resolve.

### Feed — closed part of the moderation blocklist bypass on the public render API (#1031, 2026-07-30)
<!-- categories: memba -->
- **A blocklisted feed post could still be read in full through `/api/render`'s direct per-post path, bypassing the operator takedown.** `MODERATION_POLICY.md` already documented that this endpoint relays the chain directly and isn't filtered by our serving-side blocklist — honest, but incomplete: a single post is addressable by id (`?path=post/<id>`), so that one path is now checked against the blocklist before the chain is ever queried. A blocklisted post reads there exactly as a chain-hidden one does. The check also covers **replies**: the realm prints a post's replies in full underneath it, so a blocklisted reply was readable through its parent even when its own permalink was suppressed — requesting that parent is now suppressed too. Page and per-user listings through the same endpoint, and `/api/indexer`, are unchanged — still a direct chain relay, as documented, and blocklisting still needs to be paired with an on-chain removal for content that must not be served anywhere.

### Home — your saved worlds no longer vanish when the network hiccups (#1024, #1029, 2026-07-30)
<!-- categories: memba -->
- **Fixed saved DAO cards silently disappearing from the home page's "Your Worlds" board during a temporary network outage.** The board could not tell the difference between "this DAO does not exist on the current network" and "no RPC server answered just now", and treated both like stale entries from a retired testnet — so a brief outage made your saved worlds vanish until the connection recovered. The two cases are now distinguished: when the chain itself answers that a world is not deployed on the active network, a stale entry is still cleaned up as before; when nothing answers at all, your cards stay on the board in a degraded state and recover on their own once the network is reachable again — the board quietly re-checks unanswered worlds every half minute until the chain responds, so recovery no longer needs a page reload.

### Wallet — disconnecting now sticks, even mid-reconnect (#1025, 2026-07-30)
<!-- categories: memba -->
- **Fixed a timing gap where disconnecting your wallet could be silently undone.** Connecting to Adena involves a short exchange with the extension, and Memba also re-connects silently in the background when you return to the app. If you hit Disconnect — in that tab or another — during one of those in-flight exchanges, the finishing connection could overwrite your decision: the app showed you as connected again without asking. A connection that finds your disconnect mid-flight now stands down instead of completing, and the background reconnect can no longer re-create the session your disconnect just cleared.

### Directory — a network outage no longer empties the DAOs tab (#1027, 2026-07-30)
<!-- categories: memba -->
- **Fixed the Directory's DAO list silently hiding every DAO — including your saved ones — during a temporary network outage.** Like the home board before it, the DAOs tab could not tell "this DAO is not deployed on the current network" apart from "no RPC server answered just now", and treated both the same way: the entry vanished, leaving a misleading "No DAOs found". The two cases are now distinguished. When the chain itself answers that a realm is not deployed here, the stale entry is still filtered out as before; when nothing answers at all, your DAOs stay on the board as cards marked "couldn't reach chain" and recover on their own once the network is reachable again.

### Security — patched a networking library flaw that was also blocking every release (#1021, 2026-07-29)
<!-- categories: memba -->
- **Updated a bundled networking library (`grpc`) carrying a published vulnerability, and in doing so unblocked releases.** The flaw is in a transitive dependency reached through Memba's generated API code, so our automated vulnerability scan correctly flagged it as reachable. Because that same scan guards both the merge gate and the backend deployment pipeline, the advisory had frozen *all* work: every open pull request failed the check — including ones touching only the front end — and the backend could not be deployed at all, so an urgent fix could not have shipped. The library is now on the patched version; the scan is clean and releases flow again. No user-facing behaviour changed.

### SEO — search results and the blog feed now point at Topaz, not the retired testnet (#1013, 2026-07-27)
<!-- categories: memba -->
- **Fixed every public link we publish still pointing at the retired Testnet 13.** The sitemap we give search engines listed 27 pages under `/test13/`, and the blog's RSS feed linked there too — so anyone arriving from a search result or a feed reader landed on a network that no longer runs, and saw an unreachable-network notice instead of the page. Both now point at Topaz. The `llms.txt` file that describes Memba to AI agents was also still naming Testnet 13 and its dead endpoints; it now names Topaz.

### Home — the home page gets its fast summary back on Topaz (#1011, 2026-07-27)
<!-- categories: memba -->
- **Re-enabled the home page's pre-assembled summary on Topaz.** Memba's home page can load its headline numbers — block height, validator count, featured DAO, collections — from a single fast server-side summary instead of many separate chain reads. That summary was deliberately switched off during the move to Topaz, because it must always point at the same network the server reads, and moving the two halves separately would have shown you figures from the wrong chain. The server side moved with the Topaz cutover; this reconnects the front end, so the home page is quick and fully populated again instead of falling back to the slower per-panel reads.

### Network — Memba now lives on Topaz; retired Testnet 13 is hidden (#1008, #1009, 2026-07-26)
<!-- categories: memba, network -->
- **Memba's default network is now Topaz.** gno core wound down Testnet 13 — its servers refuse connections — so landing there meant a broken app. New visits and fresh devices now land on Topaz, where Memba's core features (DAO, channels, reviews, quests, feed, app store) are live. Testnet 13 is hidden from the network selector; old deep links still resolve instead of crashing, and if a network is unreachable Memba now only ever suggests switching to networks that are actually up.
- **The social feed now reads and writes on Topaz.** The activity feed also works on Topaz now that its official transaction indexer is live. Posts made on Topaz during the transition window are permanent on-chain and appear once the backend finishes re-indexing.
- **Behind the scenes**, every server-side default that still pointed at Testnet 13 (RPC endpoints, chain ids, indexer URLs, the feed indexer's starting block) was retargeted to Topaz, and the NFT indexer is paused until the NFT contracts are ceremonially deployed there — so no feature silently reads a dead chain.

### Network — you're now warned when Testnet 13 is unreachable, and pointed somewhere that works (2026-07-24)
<!-- categories: memba -->
- **Fixed Memba staying silent when Testnet 13's servers are unreachable.** Every other network already showed a banner when it couldn't be reached, but Testnet 13 was hardcoded as "always up" and skipped that check — so when its public nodes went down, the app just failed to load data with nothing to explain why. Memba now checks Testnet 13 the same as any other network: it only warns when *every* endpoint it knows is unreachable (so a single node being down, which Memba already routes around, still shows nothing), and when it does warn it now suggests switching to **Topaz** — where Memba's features are actually available — instead of Betanet, where they aren't.
### Security — patched a denial-of-service dependency and tightened the audit gate (2026-07-25)
<!-- categories: memba -->
- **Patched a bundled dependency (`brace-expansion`) with a denial-of-service flaw and made the security audit that guards every release smarter.** The flaw could let a maliciously crafted pattern exhaust memory; it's a transitive library used by our tooling, now updated to a fixed version. Separately, our automated dependency audit was flagging a React Router advisory that only affects apps using its server-components mode — which Memba does not (it's a single-page app) — and whose only "fix" is a downgrade. The audit now runs through a small gate that acknowledges that specific, non-applicable advisory with a written justification while still failing on any new high-severity issue, so a real vulnerability can't slip through and an inapplicable one can't block unrelated work. No user-facing behaviour changed.
<!-- categories: memba -->
- **Corrected the published moderation policy, which promised things Memba cannot currently do and understated one thing it can.** It stated that an erasure request "scrubs the projection so a rebuild cannot resurface it" and that operators can sweep old tombstones on-chain — neither is built today. It also said flaggers aren't identified, when flagging is an on-chain action whose address our public moderation API relays; the page not showing it is a display choice, not anonymity, and the policy now says so. The erasure section now describes what actually happens: we blocklist the post, which stops every read path that serves our index and survives a full rebuild, **and** we remove the body from the feed contract's current state — which the old text wrongly said was impossible. It also names the two endpoints that relay the chain directly (`/api/render`, `/api/indexer`) and therefore cannot be filtered by a blocklist, rather than claiming a completeness we don't have; states that the body remains in both our index and our raw-event ledger until scrubbing is built; and gives a real contact address instead of pointing vaguely at "the Samourai team." The public transparency log is now reachable from a link in the feed header, where before it could only be found by typing the URL. No moderation behaviour changed — this corrects what we claimed about it.
### Feed — posting from a network the feed isn't indexed on no longer silently loses the post (2026-07-24)
<!-- categories: memba -->
- **Fixed the feed letting you post from a network where the post could never appear.** The feed contract exists on more than one network, but Memba's timeline is built by watching exactly one of them — so if you switched to another network, you'd be shown Testnet 13's timeline while your own posts went to a different chain entirely. The post genuinely succeeded, cost you gas, and is permanently recorded on-chain — it just never showed up anywhere in Memba, with nothing to tell you why. Flagging and deleting were worse: those actions carry a post's number, and the same number refers to a completely different post on another network, so a flag could land on something you never saw. The composer now explains that the feed is only indexed on Testnet 13 and offers a one-click switch instead of inviting a post, the flag and manage controls are hidden off that network, and the underlying write path refuses outright — so no future screen can reintroduce the problem. Reading the feed from any network is unchanged.

### Feed — the flag button now remembers you already flagged a post (2026-07-23)
<!-- categories: memba -->
- **Fixed the flag button forgetting you'd already flagged a post the moment you reloaded the page or switched wallets.** It used to track "did I flag this" only in the browser tab you were looking at, so a refresh or a revisit later showed every post as un-flagged again — you'd only find out you'd already flagged it if you tapped the button again and the network rejected it. Memba now remembers your flag durably on the server and shows the correct state from the moment a post loads, including if you switch to a different wallet mid-session.

### Trading — fixed the OTC desk misreading how many tokens most tokens actually have (2026-07-23)
<!-- categories: memba -->
- **Fixed the OTC desk treating every token's quantity field as if it had no fractional units, regardless of how the token was actually set up.** Most tokens on Memba are created with decimal precision (so "1" really means one whole token, not one ten-millionth of one) — but the OTC listing and buying screens weren't reading that setting, so a listing for "10 tokens" could actually escrow a fraction of a single token instead, and the numbers shown for existing listings (both on the OTC desk and in "My Listings") were off by the same factor. Memba now looks up each token's real precision before you list or buy, converts your input correctly, and shows you the exact price that will be charged (which can round up very slightly for tokens with a lot of decimal places, and we now say so on screen) rather than a number that doesn't match what actually gets sent on-chain.

### Trading — fixed the OTC token approval so listing and buying actually work (2026-07-23)
<!-- categories: memba -->
- **Fixed a bug where approving your tokens for the OTC desk never actually let a listing or purchase go through.** Behind the scenes, the one-time approval step was targeting the OTC desk by its name in the registry rather than its real on-chain account — two different things that happen to look similar but aren't interchangeable here. The desk's own check is against the real account, so the approval it recorded never matched, and both listing tokens and buying them would fail after the approval step appeared to succeed. Memba now resolves and uses the desk's real account throughout, and if that resolution ever fails, you'll see a clear message asking you to retry rather than a broken approval going through.

### Network — a silently-rejected monitoring key is now visible, not just a blank name (2026-07-23)
<!-- categories: network -->
- **Added a signal for when gnomonitoring rejects the chain key Memba asks it for.** #989 fixed Topaz's validator names by correcting the key Memba sends, but the underlying gap was that a rejection from the monitoring service — a deterministic misconfiguration that won't fix itself — looked identical to any other unreachable-service hiccup: both just fell back to blank names, silently. This had already happened twice within 24 hours before anyone noticed in the product. Memba now reports a rejection as soon as it happens (once per affected check, not repeatedly), while still showing the same graceful fallback in the UI — nothing changes for end users, but the team finds out immediately instead of waiting for someone to spot missing names. Ordinary network hiccups (a timeout, a brief outage) are unaffected and stay silent as before, since those resolve on their own.

### Network — validator names are back on Topaz, again (#989, 2026-07-23)
<!-- categories: network -->
- **Fixed blank validator names on Topaz — the monitoring registry flipped back.** #988 (2026-07-22) taught Memba to ask the monitoring service for Topaz validators by `topaz` instead of the chain id `topaz-1`, because the service had registered the network under that shorter label. Within a day, the service's registration flipped back to `topaz-1` — so that same override started causing the exact blank-names symptom it was written to fix, just in the opposite direction. Topaz no longer needs an override at all: its monitoring key now matches its chain id directly, same as every other network. The underlying mechanism (a per-network monitoring key, defaulting to the chain id) is unchanged — this only removes a value that stopped being correct.

### Network — validator names are back on Topaz (#988, 2026-07-22)
<!-- categories: network -->
- **Fixed blank validator names on Topaz.** Validators showed as truncated addresses (`g1a0h6w0…`) instead of names like `samourai-crew-1`, because Memba asked the monitoring service for the chain by its on-chain id, `topaz-1`, and the service knows that network as `topaz` — so it rejected every request and the name lookup quietly returned nothing. Those are two different names for the same network: the on-chain id is what transactions are signed with, while the monitoring key is a label chosen when the network was registered. They happen to match on Testnet 13 and Betanet, so Topaz is the first network where it mattered. Networks can now carry a separate monitoring key, defaulting to the chain id, and only the monitoring lookups use it — everything that talks to the chain or your wallet still uses the real chain id.

### Network — Topaz (topaz-1) testnet registered (#983, 2026-07-21)
<!-- categories: network -->
- **Added the Topaz network to the frontend configuration.** Memba now shows Topaz (topaz-1) in the network selector alongside Testnet 13 and Betanet. The 9 core ceremony realms (DAO, candidature_v3, channels_v2, agent_registry_v2, reviews, quest_attestation, feed, appstore v1/v2) are allowlisted; commerce realms are deferred to the commerce-v2 ceremony. No CSP, auth, or backend changes needed — existing trusted-domain and multi-chain auth patterns already cover Topaz RPCs.

### Marketplace — the "connect your wallet" prompt is an in-app toast, not a native pop-up (2026-07-17)
- **Replaced the jarring native `alert()` on the Services and Token lanes' wallet gates with the app's own toast.** Trying to hire a service or trade a token without a connected wallet previously fired a browser `alert("Please connect your wallet first.")` — a blocking, unstyled system dialog inconsistent with the rest of the app. It now shows the in-app toast with a clear "Connect your wallet" heading and a pointer to the wallet button, via a new error-map entry so a not-connected gate no longer reads as a generic "wallet error." (The post-action success alerts and a fuller connect-then-continue flow remain follow-ups.)

### Trust — honest copy on the verified badge and the "Treasury" DAO preset (2026-07-17)
- **Removed two overstated capability claims.** The collection "Verified" badge's tooltip said the team curates "against published criteria" — but no such criteria document exists, so it now simply reads "curated by the Memba team." And the Create-DAO wizard's **Treasury** preset called itself a "Treasury DAO," implying on-chain fund custody the generated DAO doesn't have; its description now states plainly that it's governance-only (roles + higher thresholds + longer voting) and that the DAO doesn't custody funds on-chain. Copy only — no behaviour change.
### Barricade — an experimental true-3D "front line" renderer, for the bake-off (Phase 0 arm B, off by default, 2026-07-17)
- **Added a real 3D renderer spike for the Barricade game — the same front line in genuine perspective (a receding 3D ground the lanes run down, the Order machines advancing toward a defender's parapet, the rebel at the wall) — behind the `VITE_ENABLE_BARRICADE_3D` flag (off) / `?r3d=1` override, with no user-visible change.** It renders the **same** frozen game through react-three-fiber so a phone side-by-side can finish the "is it *dimensionality* or *composition*?" question next to the 2D and 2.5D arms. The `three` stack is lazy-loaded into an isolated async chunk (a CI gate + the service-worker exclusion keep it out of the main bundle — **0 bytes** for the shipped 2D path), and it is WebGL2-gated (older devices simply get 2D). The shipped 2D renderer stays the default and is unchanged; the deterministic sim, its replay log, and the on-chain verifier are untouched.

### Barricade — an experimental 2.5D "front line" view, for the renderer bake-off (Phase 0 arm A, off by default, 2026-07-16)
- **Added a throwaway 2.5D comparator renderer for the Barricade game — a fake-perspective "front line" (three lanes receding to the horizon and fanning out toward a defender's parapet in the foreground, with a rebel bust, a looming horizon boss, and distance fog) — behind a new `VITE_ENABLE_BARRICADE_25D` flag (off) / `?r25d=1` override, with no user-visible change.** It re-composes the **same** frozen game through an aggressive perspective while reusing the exact 2D unit art, so a phone side-by-side can answer whether the game reads "cheap" because of *dimensionality* (needs real 3D) or *composition + hero art* (a far cheaper pass fixes it) — before committing to a full 3D build. The shipped 2D renderer stays the default and is unchanged; the deterministic sim, its replay log, and the on-chain verifier are untouched.
### Reliability — the NFT media cache can no longer exhaust backend memory (2026-07-16)
- **Hardened the image/metadata proxy cache against a memory-exhaustion flood.** The two in-memory caches were bounded only by entry count (256 each) while each entry can hold up to 15 MB — so a flood of distinct large images (or a busy traffic spike) could balloon them to several gigabytes and OOM-kill the backend, which also runs the on-chain indexers. Each cache is now additionally bounded by total bytes (64 MB each, 128 MB combined), evicting least-recently-used entries by size, and an item larger than the whole budget is never cached. Internal resilience change, no user-facing behaviour difference.

### NFT — removed a fabricated, non-functional collection-offers surface (2026-07-16)
- **Deleted the "collection offers" UI that showed invented bidders and pointed at a realm that was never deployed.** Behind the (currently-off) NFT flag, a collection page rendered a hardcoded "Executable Depth" list of fake offers, with Make/Accept buttons that broadcast to an offers realm which doesn't exist on-chain (and no longer compiles under the current VM). Presenting invented data as on-chain truth — and wiring a fund-bearing action to a non-existent contract — is exactly what a chain-connected app must never do, so the whole surface (the offers list, the make/accept modals, and their message builders) has been removed. Collection offers will return only against a deployed, fund-safe engine. No user-facing change: the NFT trading surface is off in production.
### Barricade — groundwork for an experimental 3D "front line" renderer (Phase 0 infra, off by default, 2026-07-16)
- **Landed the isolated scaffolding for an opt-in 3D renderer for the Barricade game — dark behind a new `VITE_ENABLE_BARRICADE_3D` flag (off), with the current 2D renderer unchanged and no user-visible change.** Installs the `three` render core and wires the 3D renderer's cost firewall **ahead of** it: a bundle CI gate fails the build if the three stack ever reaches the eager bundle or the service-worker precache, and the precache-exclusion is pre-configured so it will cost **0 bytes** for the main app and for anyone playing in 2D once the renderer lands. Also adds the sim→renderer coordinate bridge and a ground-tap→**integer**-throw mapping (with a property test that guarantees a 3D aim can never silently misfire). The react-three-fiber / drei / postprocessing packages land with the renderer itself (their point of use). The deterministic sim, its replay log, and the on-chain verifier are untouched.

### Onboarding — the first-time activation screen renders correctly again (2026-07-16)
- **Fixed the wallet-activation modal showing as a near-invisible, borderless card for brand-new users.** The modal every faucet-funded newcomer must see before they can do anything referenced a set of colour variables (`--surface-*`, `--text-primary`, `--accent-rgb`, `--danger-rgb`, `--danger`) that don't exist in the design system, so the browser dropped its background, border and shadow — leaving text floating over the dimmed page and reading like a broken overlay. It now uses the real `--color-k-*` design tokens (correct in both light and dark themes), and a regression test asserts every colour variable it references is actually defined, so this can't recur. A dead, undefined `k-modal-glass` class was removed too.

### Mobile — money-path modals now scroll so the action button stays reachable (2026-07-16)
- **Fixed the trade / offer / hire / deploy modals cutting off their action button on small screens.** The shared modal shell is centered by its overlay but never capped its height or scrolled its body, so on a phone (or with the on-screen keyboard up) the Confirm / List / Buy button could sit below the fold with no way to reach it — the modal itself wouldn't scroll and neither would the page behind it. It now caps at the viewport height and scrolls its own body, the same fix already used by the transaction-confirmation modal. **One change covers all six money-path modals** (NFT trade, make/accept collection offer, token trade, hire service, deploy agent), and a regression test locks the behavior in.

### Deploy — a clearer error when your wallet isn't registered to deploy (2026-07-16)
- **A failed realm deploy (Create DAO, Deploy Plugin) now explains what to do instead of dumping a raw VM error.** Deploying a realm to gno.land requires a registered `@username` namespace; without one the chain rejects the transaction with `/vm.UnauthorizedUserError`, which the app surfaced verbatim (and, had it matched the generic "unauthorized" case, would have wrongly told you to check your wallet). The error-translation layer now maps the namespace-authorization and CLA cases to actionable guidance — *"register a gno.land username / sign the CLA, then try again"* — and the Create DAO + Deploy Plugin flows route their failures through the friendly translator so the raw error no longer reaches users.

### Reputation — deferred (hidden) for now (2026-07-16)
- **The Reputation (Memba Points) surface is hidden until it's relevant again.** A one-line hard-off (`POINTS_FEATURE_DEFERRED`) turns the whole surface dark regardless of the Netlify flag — the `/points` nav entry, home tile, and page all revert to the standard "coming soon" state. The on-chain realm (test13) and the full UI (route, `PointsPanel`, leaderboard, tiers) stay in place; re-enabling is flipping one boolean.

### Feed — long threads now load all their replies (2026-07-15)
- **Threads no longer stop at 50 replies.** The post page fetched a single window of replies and threw away the pagination cursor, so a busy thread silently hid every reply past the first 50. It now pages like the main timeline: a **"Show more replies"** button loads the next batch until the whole conversation is shown, and disappears once you've reached the end. No behaviour change for threads under 50 replies. Behind `VITE_ENABLE_FEED`.

### Reputation — live-surface polish: disclaimer, a11y, and board-error alerting (2026-07-15)
- **Made the just-launched Reputation page clearer and safer.** A four-lens review of the live surface drove: a persistent **disclaimer** ("Memba Points are soulbound reputation — not a token, no cash value, non-transferable, and not a claim on any airdrop or token distribution") so nobody mistakes MP for a token or an airdrop claim; a real page **`<h1>`** + subtitle (the enabled state had regressed to a bare 15px `<h2>` with no copy — an a11y level-A defect that also read unfinished); the **tier pill restored on the mobile board** (it was hidden under 480px despite fitting); `aria-current` + a screen-reader "(you)" on the connected member's own row; a **Retry** button on the board's error state; and a scoped `Sentry.captureException` so the leaderboard failing to load for all users raises an alert instead of a silent breadcrumb. No realm or behavior change — a reads-only surface.
### Auth — REST sign-in (certify, uploads) fixed: the stored token kept its chain id (2026-07-15)
- **Fixed a 401 "invalid or expired token" on wallet-authenticated REST calls.** The saved session token dropped its `chainId` field before writing to storage. The server signs the token over every field including `chainId`, so when a REST endpoint replayed the stored token as a bearer, the reconstructed token no longer matched its signature and was rejected — even for a freshly minted, unexpired token, which is why re-logging-in didn't help. (The app's main ConnectRPC calls were unaffected: they send the in-memory token object, which kept `chainId`.) The stored token now persists `chainId`, so BARRICADE "Certify on-chain", App Store media uploads, and the DAO analyst report all authenticate again. Regression-tested; users must sign in once more to mint a token that carries the field.
### Feed — the post menu closes on Escape / click-away, and inputs are labelled (2026-07-15)
- **Small feed a11y + UX polish.** The per-post manage menu (Edit / Delete) now closes when you press Escape or click anywhere outside it, instead of only when you click the toggle again — via a new reusable `useDismissable` hook. The composer and the inline edit box also carry proper `aria-label`s (a placeholder isn't a label for screen readers). No behaviour change to posting itself. Behind `VITE_ENABLE_FEED`.

### MEMBA: BARRICADE — "certify on-chain" now works from the app (2026-07-15)
- **Fixed the certify submit being blocked by the browser.** With the certify beta enabled, tapping **Certify on-chain** after a verified run failed with "Failed to fetch": the submit endpoint authenticates with an `Authorization: Bearer` header, but the backend's CORS allowed-headers list (tuned for the Connect protocol) omitted `Authorization`, so the browser's cross-origin preflight to `/api/arcade/submit` was rejected before the request was ever sent. The backend now allows the `Authorization` header, so a verified run can be certified from `memba.samourai.app`. Config-only, no funds path; covered by a preflight regression test.

### Reputation — the Memba Points surface is wired to a route, dark until launch (2026-07-13)
- **The reputation UI is one flag-flip from live.** A new `/points` route (nav label "Reputation", in the Account group) mounts the `<PointsPanel>` — the connected member's rank plus the paginated on-chain leaderboard, read from `memba_points_v1` over qeval. It's gated by `VITE_ENABLE_POINTS` (off): the nav shows a "soon" pill and the page a coming-soon card until the flag flips — the same treatment Feed / Marketplace / App Store had before their launches. This lands the route + nav + page ahead of the points_v1 ceremony, so going live is just the Netlify flag flip, with no last-minute wiring.
### Feed — share a post as a branded card image (2026-07-15)
- **Every post gains a "Share card" action** that renders the post as a clean, on-brand PNG (the "Riso Protest" light identity — warm paper, an ink headline, a red spot rule) and hands it to your device's share sheet for X / Telegram, or on desktop downloads the image and copies the link. It's the active companion to the automatic link-preview card: when you *want* to post about something, you get a proper image, not a bare URL. A hidden or deleted post renders a generic "no longer available" card and never paints its body onto the image. No wallet needed. Behind `VITE_ENABLE_FEED`.
### Feed — shared post links now render a rich preview card (2026-07-15)
- **Off-platform link previews.** When a feed permalink (`…/feed/post/<id>`) is shared to X, Telegram, Discord, Slack, WhatsApp, LinkedIn, or scraped by Google/Bing, a Netlify Edge Function now serves those crawlers a proper Open Graph card (title, description, image) built from the post — so a shared link reads as Memba instead of the generic app chrome. Humans are passed straight through to the app, untouched. Moderated content is safe **by construction**: a hidden or deleted post renders a generic "no longer available" card and never leaks its body, a blocklisted post 404s and falls through to the app, and any backend hiccup fails open to the normal page. Bot-only, and the card is not shared-cached, so a takedown is reflected on the next crawl. Takes effect on the next Netlify deploy.

### MEMBA: BARRICADE — the attester is now deployable (still dormant) (2026-07-13)
- **The last piece before the certify beta can go live.** The day-close attester's signing path is now production-ready: the container image ships `gnokey`, imports the dedicated attester key from a Fly-secret mnemonic into an ephemeral keyring at boot (idempotent, then drops the secret from the process env), and the broadcaster signs non-interactively (there's no TTY in the container). It stays completely dormant until the operator sets the enable flags + the key — enabling is now just `flyctl secrets set … && flyctl deploy`, no image edits. The realm gained deploy + admin tooling in the deployer (`samcrew-arcade-admin.sh`). No behavior change ships enabled.
### Feed — posting a duplicate no longer makes your new post vanish (2026-07-13)
- **Fixed optimistic reconciliation.** A just-posted row was matched to the indexed feed purely by author + body, so posting something identical to one of your own already-loaded posts (or two identical posts in a row) made the fresh row instantly match the OLD one and disappear — it looked like the post failed. Reconciliation now also requires the indexed row to be *newer* than the feed's newest post at the moment you posted, so a duplicate of an older post can't swallow the new one, and two identical posts both stand. A 30-second TTL also clears a stuck optimistic row whose indexed version never appears (e.g. if the realm normalized the text), instead of leaving it forever. Applies to both the home timeline and thread replies. Behind `VITE_ENABLE_FEED`.
### Feed — a reply badge on the nav, so you know to come back (2026-07-13)
- **The Feed nav item now shows how many replies-to-you are unread**, from anywhere in the app — a count pill (capped "9+") on the desktop sidebar and a dot on the mobile Feed tab. Previously the "someone replied to you" surface only appeared once you were already on /feed, so the come-back loop never fired for people who'd navigated away. The badge reuses the same reply-notifications poll as the on-page banner (one request app-wide, not two) and clears the instant you mark those replies seen (a cross-tab event keeps the badge and the banner in sync). Shows nothing when you're disconnected or the feed is off. Behind `VITE_ENABLE_FEED`.

### Feed — copy a link to any post (2026-07-13)
- **Every post now has a "Copy link" action** that puts its shareable permalink (`…/<network>/feed/post/<id>`) on the clipboard, with a brief "Copied" confirmation. It's available on all posts (not just your own) and needs no wallet — the smallest, most reliable way to share a post off-platform ahead of richer OG/share cards. The link carries the current network prefix so it opens the right chain, and there's a textarea fallback for browsers without the async clipboard API. Behind `VITE_ENABLE_FEED`.

### Feed — an "Ecosystem" tab so the feed feels alive (2026-07-13)
- **The feed now has two views: Posts and Ecosystem.** A quiet post timeline made the feed look empty; the new **Ecosystem** tab reuses the same "live across gno.land" activity stream that the Home page already shows — proposals, token mints, validator changes, NFT sales, and feed posts themselves, with per-kind filter chips — so there's always something happening even when few people have posted. Pure reuse of the existing tx-indexer-backed `ActivityFeed`: no new data path, no realm change, and it degrades gracefully (a "couldn't reach the indexer · retry" state) when the indexer is unreachable. The default view stays **Posts** (a proper tab switch, keyboard-accessible, themed light + dark, no 375px overflow). Behind `VITE_ENABLE_FEED`.

### MEMBA: BARRICADE — the "certify on-chain" action (dark) (2026-07-13)
- **Turning a verified run into an on-chain score, opt-in.** Behind a new `VITE_ENABLE_BARRICADE_CERTIFY` (off, and NOT safety-gated — no funds move), the daily results poster gains a **Certify on-chain** action, shown only after a run self-verifies. Play stays entirely no-wallet; the wallet code loads lazily only when a player taps Certify. It runs the standard Memba login ceremony to prove the wallet, then submits the re-simulated run (seed, sim version, input log, and the run's own score + state-hash) to the certify endpoint, which re-simulates it server-side and stores only what it can reproduce. A new read-only `arcade.ts` client also reads the leaderboard realm's daily board over qeval (shape-validated, injection-guarded) for the board views that follow. Nothing is visible yet — the flag is off, the endpoint is dark, and the realm isn't deployed.
- **What puts a verified BARRICADE score on-chain.** Building on the verify worker and the submit endpoint: a day-close attester that, once a day is fully closed (past the submit grace window), writes each wallet's best verified run for that day to the leaderboard realm's competitive board — attester-pays, via a dedicated low-privilege gnokey key (never the deploy multisig). It attests one on-chain entry per address (matching the realm's board granularity, and avoiding its non-improving guard), retires a wallet's lesser runs, retries transient broadcast failures on the next cycle, and bounds each cycle's work. It stays completely **dormant** until the operator sets `MEMBA_ARCADE_ATTESTER_ENABLED` and the key — and the key ceremony (generate + fund the key, add it to the realm's attester allowlist) is an owner step. No behavior change ships enabled.
- **The Feed is now a primary tab on mobile.** The social feed is live in the app, but on phones it was buried in the "More" overflow sheet while every other flagship surface sat in the bottom bar. It now sits right after Home in the mobile bottom-tab bar for both visitors and members (Home · Feed · DAOs · Tokens · Directory · More), matching its top-of-nav placement on desktop — five tabs plus "More" share the bar evenly with no clipping at 375px. It's removed from the "More" sheet so it never appears twice.
- **The feed's teaser and share copy no longer promise features that aren't there.** The Coming-Soon gate advertised "flag, hide, and appeal" and "Follows and reposts (coming next)" — but there is no appeal flow, and follows/reposts are gated on a future realm — so the bullets now describe what actually ships (post/reply on-chain, a single global community timeline, flag-for-operator-review, and the rich on-chain unfurls that are the real differentiator). The page's share/SEO description drops "follow the conversation" (which implies a follow graph that doesn't exist) for "post, reply, and discuss."

### Feed — old posts show a real time instead of "block 671221" (2026-07-13)
- **Posts created before the deterministic-timestamp migration now get a human time.** Migration 019 added a per-post `block_ts` (the block header time, denormalized at ingest so it survives a rebuild-from-raw), but rows written before it kept `block_ts=0` — and the UI rendered those as the raw height ("block 671221") instead of a relative time. The feed indexer now runs a one-time, bounded backfill at startup: for each distinct pre-migration height it reads the block header time from the same `/block` source ingest uses and fills `block_ts`. It's idempotent (already-stamped rows are never touched, unknown heights stay 0 and are retried on restart) and panic-isolated so it can never stall the tailer. Takes visible effect on the next backend deploy. Backend-only.

### Governance — candidature quest verifier repointed to the guarded realm (2026-07-13)
### MEMBA: BARRICADE — the certify submit endpoint (dark) (2026-07-13)
- **Where a BARRICADE run gets checked before it can be certified.** Building on the verify worker: a new `POST /api/arcade/submit` (off by default — 404 until the operator sets `MEMBA_ARCADE_SUBMIT_ENABLED`) authenticates the wallet, re-simulates the submitted input log, and requires the client's claimed score and state-hash to match the re-simulation before storing anything — a client-claimed number is never stored blind. It derives the mode and day from the seed (a daily seed must be for the live window — today or yesterday UTC — so a future seed can't pre-fill a board that isn't open, and a stale one can't farm a closed one), binds each input log to its first submitter (the same replay-theft guard the realm enforces), and caps submissions per IP and per wallet. Verified runs are stored for day-close attestation. No user-facing surface yet — the attester and the certify UI follow.
- **The candidature quest now verifies against the realm applicants actually use.** Server-side quest verification read `memba_dao_candidature_v2` for a member's application, while the app has applicants apply through `memba_dao_candidature_v3` (the `IsUserCall`-guarded successor) — so anyone who applied via v3 would fail the candidature quest. The verifier now reads v3, mirroring the frontend `candidaturePath`. Read-only realm parity confirmed (identical `application/<addr>` render).

### Marketplace — Token OTC lane repointed to the guarded realm (2026-07-13)
### MEMBA: BARRICADE — the verify worker behind on-chain certify (2026-07-13)
- **The re-simulation that makes a certified score honest.** Groundwork for certifying BARRICADE runs on-chain: a Node "verify worker" that re-runs a submitted input log through the exact same deterministic sim the client played, so the attester only ever writes a re-simulated result — never a client-claimed number. The worker is the frontend sim itself, esbuild-bundled and embedded in the backend (one implementation, one truth — never a second port that could diverge), run in an isolated `node` subprocess with a wall-clock timeout, an output cap, and a concurrency limit. Input is hardened before the process even starts (event-count and payload-size caps, seed charset, sim-version pinning). A committed-bundle freshness gate and a cross-boundary determinism test (the real worker and the frontend sim must reproduce the same pinned results byte-for-byte) keep the two from ever drifting apart. Nothing is wired to a user surface yet — the submit endpoint, attester, and certify UI follow — so there is no visible change.
- **The OTC desk now trades against the fund-safe realm.** The Tokens (OTC) lane pointed at `memba_token_otc_v1`, which was never deployed to test13 and whose `Fill` reads the attached coins without the direct-user-call guard. It now targets the deployed, `IsUserCall`-guarded `memba_token_otc_v2` — identical trading API, so listing, filling, and cancelling are unchanged; the lane simply resolves to a realm that exists and can't be phantom-deposit drained.

### Marketplace — escrow & agent-registry fund paths repointed to the guarded realms (2026-07-13)
- **The escrow and agent-credit fund flows now hit the `IsUserCall`-guarded realms.** The escrow builders (`CreateContract`/`FundMilestone`) were bound to `escrow_v2` and the agent registry to `agent_registry` (v1) — both read the attached coins without the direct-user-call guard (the phantom-deposit fund-drain class). They now target `escrow_v3` and `agent_registry_v2` (identical APIs; both successors already live on test13, and both old realms are empty so nothing is lost). The **backend** proxies and the pro-credit check (`analyst.go` `checkProCredits`) are repointed in lockstep, so credit deposits and balance reads stay on the same realm. The old paths stay allowlisted defensively.

### Reputation — on-chain MP reader + tier & leaderboard UI, dark (2026-07-12)
- **The client for the on-chain reputation ledger, ahead of its launch.** Behind a new `VITE_ENABLE_POINTS` (off), a read-only `points.ts` reads the `memba_points_v1` realm over qeval — a member's exact standing ("#47 of 1,203"), their status tier, and the paginated leaderboard — taking tier and rank as canonical from the chain rather than re-deriving them client-side. New `TierBadge`, `PersonalRank`, `PointsLeaderboard`, and a drop-in `PointsPanel` render it; every payload is shape-validated and the address is injection-guarded before any query. Nothing is visible yet — the realm isn't deployed and the flag is off — so this is groundwork, unit-tested only.

### MEMBA: BARRICADE — v2 groundwork: the molotov, sim only, behind the flag (2026-07-12)
- **The night gets a life of its own.** Behind `VITE_ENABLE_BARRICADE` (still off), the environment pass: each daily seed picks one of five **ambience plates** (curfew-violet, teargas-dawn, blackout, sodium-haze, cold-front) that retint the sky, lanes, and city windows — the mood shifts with the date while every color that *means* something (threat coding, rally teal, scrap gold) stays fixed; **smoke columns drift off the rooftops** (something is always burning in this city); and the barricade finally **shows what you bought** — arming the neighborhood now puts an actual crowd at the wall, paper heads and raised teal fists that fade as the arming winds down, instead of a status strip. Under the hood the renderer also gains the **hand-inked atlas seam**: when the collection-pipeline art lands, each machine's finished riso plate registers into the same draw contract and the shape-grammar silhouette steps aside — no downstream changes. All render-only; replays untouched.
- **The Panopticon walks.** Behind `VITE_ENABLE_BARRICADE` (still off), the siege gets its apex: every fifth overtime round, a walking watchtower ringed with eyes enters the center street and **cycles every denial The Order owns** — a raised pavise that blunts your fire, a douse that kills your lane flames, a jam that freezes your rally and turret, a lock that seals its street — rotating on a telegraphed clock shown as four pips above its crown. Nothing about it is random: reading the rotation and timing your answer *is* the fight. Deterministic (born-tick clock + presence rules, zero new replay-hash fields), and the fairness sweep is untouched — the apex lives past the arc, where death is the design.
- **The deep siege gets its own machines, and the tower learns to fight back.** Behind `VITE_ENABLE_BARRICADE` (still off): three stretch machines join the overtime pools only — the **Carrier**, a riot van that marches while deploying drones into its lane *and* the neighbors; the **Jammer**, a jam-ring mast that freezes your rally meter and holds the turret in its lane silent (the timer pauses rather than burns) until it's destroyed; and the **Mender**, a welding nurse-drone that trails the column and keeps healing the machine ahead of it — ignore it and the front never dies. The daily arc's roster is untouched; these are the deep rounds' problems. And the **Broadcast Tower now fights in three phases**: jamming your rally as always, then deploying menders to keep itself screened as it takes damage, then — at low health — turning its own array on the barricade and shelling you while you race to finish it. All cadence/presence-derived and integer-deterministic, zero new replay-hash fields; the fairness sweep still clears every real daily seed through the harder boss fight.
- **The Overtime Siege — the run no longer ends when you win.** Behind `VITE_ENABLE_BARRICADE` (still off): felling the Broadcast Tower now pays the win bonus and *opens the siege* — endless, seeded rounds that keep coming with the hp/speed caps lifted, so the machines eventually out-scale any defense and every stand ends the same way: the line falls. How DEEP you stood is the new headline — the results poster and the Wordle-style share card lead with your siege round ("THE LINE HELD · SIEGE r7"), and "the line held" now means you got past the boss before falling. Run length becomes skill-determined on the same shared seed, so scores stay comparable; the fairness proof still guarantees an honest-paced player clears the arc on every real daily seed (the margin is measured through the arc, where fairness is owed — the siege is designed death). Deterministic throughout: siege rounds derive from the seed on demand, zero new replay-hash fields, and the verifier's hard tick ceiling (~15 min) bounds every submission.
- **The Order sends its lieutenants.** Behind `VITE_ENABLE_BARRICADE` (still off), two hand-placed mini-bosses join the arc and a governor joins the pools: the **Marshal** (wave 5) marches behind a full-height pavise that only *drops in timed windows* — you learn to hold fire and strike the gap (or lob over it); the **Kettle** (wave 9) corrals its whole street — you can't even move into its lane while it stands — and deploys fresh swarm units on a cadence, so you have to break the kettle from the outside; and the **Dampener**, a water-cannon tanker that *douses your molotov fire* — ground flames in its lane flash once and die, so torching its street stops working until it's dealt with. All deterministic (born-tick clocks and presence rules — zero new replay-hash fields), spawner output hard-capped so verifier cost stays bounded. **The fairness gate now genuinely binds:** with the lieutenants in the arc, the honest-paced reference player's worst-day margin drops from "never touched" to about a quarter of the barricade — every real daily seed still clears, and the winnability CI now also refuses a future retune that would make the game trivially easy again.
- **The Order's core six is complete.** Behind `VITE_ENABLE_BARRICADE` (still off), four new machines join the daily waves, each forcing a different answer: the **Rampart**, an armored slab crawler that soaks single-target fire while everything behind it leaks through; the **Charger**, a ram wedge that doubles its speed past mid-field — intercept it early or eat the hit; the **Flanker**, a vaulting crab-drone that hops once to your least-defended lane just when you've committed; and the **Mortar**, standoff artillery that parks up-field and shells the barricade on a cadence — auto-fire can't reach the back of a defended lane, so the molotov lob is its natural answer. All integer-deterministic (pos-threshold and born-tick cadence triggers, no randomness in the loop), every new field replay-hashed, and the winnability proof still clears every real daily seed with the new machines in the mix. Each gets its own ink-and-riso silhouette.
- **The between-wave choice becomes a real shop.** Behind `VITE_ENABLE_BARRICADE` (still off): buying no longer ends the break — the window stays open (4s, leavable via a new **To the wall** button) and purchases stack until the scrap runs dry. **Repairs now cost scrap** (◆25 — the free safe-pick that made every other choice pointless is gone), with **one free emergency patch per run** as the anti-death-spiral valve, and the shop also sells **molotov refills** (◆20) next to turrets and crowd arms — so one purse genuinely competes across defense, offense, and healing. The shop now also opens **before the boss wave** (that window used to be silently skipped, making the two hardest waves the only unhealable stretch). The run cap grows to 240s to fit the longer windows; the winnability proof (an honest-paced reference player must clear every real daily seed with margin) still passes, so the harder economy stays fair on a shared seed.
- **Deep-review hardening across the whole v2 sim.** A three-lens adversarial review of the deepening (determinism, anti-cheat, fairness) found and fixed: the seed script could leave a lane **empty** on ~2.4% of daily seeds (the lane-coverage pass robbed a lane's only spawn — that day's shared run was decided by a dead lane); the act boss could be **skipped** by simply tanking its contact damage — now the Broadcast Tower reaching the line ends the run; a forged submission with an alien event type could **crash the future verifier** instead of no-opping (the replay also caps how many events a log may carry and drops null/NaN-stamped entries); shoving is **own-lane only** (a crafted log could defend two lanes from one, something no honest tap can do); and rallying during the between-wave freeze no longer burns the full meter on an empty field. The winnability CI gate now models an honest human — 4 actions/sec, ~250ms perception lag, one action at a time — with a margin floor that actually binds, so future difficulty retunes are held to a real fairness bar. Still flag-off; nothing player-visible changes today.
- **The foundation of the game's first active weapon.** Behind `VITE_ENABLE_BARRICADE` (still off), the deterministic sim gains a molotov cocktail — an aimed, area, integer-only throw with a charge meter that fills over time and from kills — as the first step of the BARRICADE "deepening" (longer, progressively harder, more machines). It isn't wired to a control yet, so there's no visible change; the sim version steps to 2 and every new field is covered by the replay hash, so verified runs stay verifiable.
- **The molotov now leaves fire.** A hit spawns a lingering fire zone on the lane that both burns machines caught in it each tick and slows them to 60% speed until it burns out — so throwing ahead of a rush cooks and stalls it, not just the units it lands on. Still sim only (no control wired yet); integer-deterministic and covered by the replay hash.
- **A shove, and the first two new machines.** The defender can shove the front machine of a lane back to buy a beat (no damage, on a cooldown), and The Order gains two members: a shield-wall that shrugs off your frontal fire (you have to burn or rally it — which is exactly the molotov's job) and a fragile swarm unit built to arrive in numbers. Sim only for now (no controls or artwork wired yet); integer-deterministic and hashed.
- **A tougher, longer stand.** The daily curve is rebuilt on a threat-budget spawn model that scales density, machine HP, and speed up wave over wave across a longer arc to the boss — a real difficulty ramp instead of a flat count. It's gated by a new winnability proof: a greedy reference player must clear every sampled seed, so a shared daily seed can never be unsurvivable (harder, but always fair). Sim only; integer-deterministic.
- **The molotov is playable.** Behind the flag, the deepening's new machines get their silhouettes (a tower-shield wall and a quad-copter swarm), the molotov's fire zones and the bottle-in-flight are drawn (riso flat-cel flame, no gradients), and a charge meter joins the HUD. The controls land too: a **Molotov** button arms the throw — then tap a lane to lob it up-field — and a **Shove** button knocks the front machine back. The dark-riso daily run now plays the full v2 loop end to end. Still flag-off in prod.

### MEMBA: BARRICADE — a Memba-native visual pass, behind the flag (2026-07-12)
- **The daily-run game now looks like it belongs in Memba.** Behind `VITE_ENABLE_BARRICADE` (still off), the playable canvas moves to a dark "ink-ground" riso look mounted in the app's arcade-cabinet frame (teal bezel), with real per-archetype enemy silhouettes and bold ink outlines instead of flat squares, a devicePixelRatio-crisp canvas, an attract/idle scene so the ready screen is alive instead of a blank box, and a JetBrains-Mono HUD with teal/gold accents. The controls now use the app's real button and card components, and the results screen is a poster. The light "Riso Protest" stays the collection + share-card look. Render/DOM only — verified replays are unchanged.
- **The Order now reads as riot apparatus.** The enemies are recognizable mechanized riot units — a surveillance quad-drone, riot-shield troopers, a shield-wall, a net-cannon rig, an armoured water-cannon van on wheels, and a surveillance tower on treads — so the authoritarian force is legible while staying machines (the deliberate "no depicting violence against real people" shield).
- **Kills have weight.** A destroyed unit no longer blinks out of existence — it squashes on the impact frame, then arcs off the field spinning and fading. Render-only; verified replays are unchanged.
- **Motion is smooth on high-refresh screens.** Enemy movement is now interpolated between the fixed 60 Hz sim ticks, so units glide instead of stepping on 120/144 Hz displays. It smooths only how the exact same positions are *drawn* — the sim still advances in whole 60 Hz steps — so verified replays are unchanged.
- **You can see the hit coming.** The front unit in each lane winds up as it nears the barricade — a pulsing vermilion aim-line and chevron mark the incoming lane, escalating as it closes, so the threat is readable in time to move. Render-only; the pulse stills under reduced motion while the warning stays; verified replays are unchanged.
- **The playfield reads as screen-print.** A faint halftone dot-screen now lies over the field — the collection's riso signature — so the dark ground looks like printed ink instead of a flat fill. Cached and render-only; no gameplay or replay impact.
- **The horizon comes alive.** The field now sits under a procedural night skyline — a silhouetted city with a few lit windows and two cold searchlights sweeping down the street — instead of an empty dark band. Render-only; the beams still under reduced motion; no gameplay or replay impact.
- **Brag rights.** The results screen gains a Share button that copies a compact, spoiler-free, Wordle-style card — verdict, score, and a wave grid of how far you got — to the clipboard. Explicit tap only, never auto-shared; a rendered image poster follows once the collection art lands.

### App Store — a standalone publisher console (2026-07-12)
- **Manage all your listings in one place.** A new `/apps/my-submissions` page lists every app you've published (any status) with its review state, the curator's reject reason, how many free edits remain, community report counts, and a link to the live store page — paginated, so a prolific publisher isn't capped at one screen. Fix a rejected listing, edit a pending one, or delist any of them from here; editing happens **in place** — the form opens right on the console, pre-filled from the listing's full on-chain detail, so a resubmit never blanks a field. Reachable from the store header and the submit page, behind the same self-service flag as submissions.
- **Manage all your listings in one place.** A new `/apps/my-submissions` page lists every app you've published (any status) with its review state, the curator's reject reason, how many free edits remain, community report counts, and a link to the live store page — paginated, so a prolific publisher isn't capped at one screen. Fix a rejected listing, edit a pending one, or delist any of them from here; editing opens the submit form already filled in with the listing's full on-chain detail, so a resubmit never blanks a field. Reachable from the store header and the submit page, behind the same self-service flag as submissions.
### MEMBA: BARRICADE — G2 "First Feel" juice, behind the flag (2026-07-12)
- **The daily-run game gets its first real game feel.** Behind `VITE_ENABLE_BARRICADE` (still off), MEMBA: BARRICADE gains a render-only juice layer — screenshake, impact pops, particle bursts, a rally flash, and floating comic-book onomatopoeia — plus a Web-Audio soundtrack (a combo pitch-ladder, muted by default) and the Riso screen-print palette with warm-rebel / cold-machine colour-coding. Every effect is derived from the deterministic sim purely for display and never feeds back into it, so verified replays are unchanged; `prefers-reduced-motion` is honoured.

### App Store — resubmitting a listing preserves its description + screenshots (2026-07-12)
- **Fixing a rejected listing (or editing a pending one) no longer silently wipes its description and screenshots on-chain.** The "My submissions" list window omits those two fields, but `EditListing` overwrites every field — so the resubmit form was seeding them from the empty list row and blanking them the moment a publisher changed anything else. The form now loads the listing's full on-chain detail before opening (with a brief loading state), and if that read fails it declines to open the editor rather than risk wiping the fields.

### App Store — self-service media pipeline (2026-07-11)
- **Listings can carry real artwork now.** The submit form gains an icon uploader and a multi-screenshot uploader; each image is pinned to IPFS through a new auth-gated backend proxy (`/api/upload/image`, 5 MB) that keeps the Lighthouse key server-side and refuses non-raster uploads by BOTH the declared type AND a magic-byte sniff — a PNG-labeled SVG is rejected, closing the client-`Content-Type`-trust gap. The bare CIDs flow unchanged into `RegisterApp`/`EditListing`. Uploads get their own per-IP bucket plus a per-wallet cap, so one full listing (icon + up to 6 screenshots) never trips the limiter while a rotating-IP sybil stays bounded.
- **Store artwork renders hardened.** App icons and detail-page screenshots load through the SSRF/raster-hardened `/api/nft/image` proxy as `<img>` only — so even an SVG served by the fallback gateway can't execute script — with a direct-gateway fallback when the proxy errors or neutralizes a body to octet-stream. Dropped the stale client-side `VITE_LIGHTHOUSE_API_KEY` from `.env.example`; the pinning key is server-side only.

### Marketplace — mobile polish + merchandising (2026-07-11)
- **The marketplace no longer scrolls sideways on a phone.** At 375px the lane tabs scroll in place instead of stretching the page off-screen, collection cards stack to a single column, and the NFT "Recent Activity" rows wrap instead of clipping the address/price.
- **The NFT lane reads more like a storefront.** A result-count badge sits beside "Trending Collections", and loading now shows skeleton cards instead of a bare "Loading…" line. The Services lane gets the same shared empty-state treatment the NFT lane already uses.
- **Curated collections can be pinned to the front** of the NFT lane — matched strictly by full on-chain collection id (creator address + slug), so a look-alike collection reusing a name or slug from another address can't jump the queue.
### Backend — Membas Genesis launch plumbing (2026-07-11)
- **Launchpad mints now index.** The event dispatcher projects `MintPublic`/`MintAllowlist` from `memba_collections` exactly like the admin `Mint` (the paid events carry no `to` attr — the minter receives, which the projection already handles), and the launchpad realm joins the default `NFT_WATCHED_REALMS` set (code default + `fly.toml`). Without this, every paid Genesis mint would be invisible to collection pages and portfolios.
- **Two mint-flow endpoints, off by default.** `/api/nft/allowlist-proof` serves per-wallet Merkle proofs for the allowlist phase (from the generator's proofs file, `MEMBA_ALLOWLIST_PROOFS_PATH`); `/api/nft/mint-ticket` suggests the next free `tokenURI` from our own indexer projection with short in-process reservations (`MEMBA_TICKET_COLLECTION_ID`/`_URI_BASE`/`_PREFIX`), narrowing the concurrent-mint URI race. Both return 404 until their envs are set at ceremony time.

### Game — MEMBA: BARRICADE G1 lands, dark (2026-07-11)
- **A new arcade title enters the roster.** BARRICADE is a 90-second daily lane-defense: hold the barricade against The Order through 8 waves to the Broadcast Tower, spend scrap between waves (repair / turret / arm the crowd), and pop the rally when the meter fills. One shared daily seed for everyone, practice mode on random seeds. The sim core is fully deterministic (integer-only, seeded, versioned) and every run records its input log — the results screen re-verifies the recorded log through the same replay code a server-side verifier will use, which is the foundation for the attested season leaderboards of the full launch. Behind `VITE_ENABLE_BARRICADE` (default off, funds-free, no wallet).

### NFT — curated Genesis mint flow in the studio (2026-07-11)
- **The mint form learns the Membas drop.** When the backend mint-ticket endpoint is live, the public and allowlist mint forms stop asking for a manual token URI: the next edition's metadata URI is fetched and shown ("Next mint: Memba #0004"), and the Genesis allowlist proof auto-loads from the server — no more pasting the published list (the paste flow stays as fallback for other collections). After each mint the ticket refreshes; if the queue jumped past ours, a **Misprint** notice explains it honestly. Everything degrades to the existing manual flow when the endpoints are off.

### Backend — authenticated RPCs stop echoing token internals (2026-07-11)
- **The last auth surface still copying raw validation errors onto the wire is sealed.** `authenticate()` — the guard in front of every token-authenticated RPC — returned `ValidateToken`'s reason verbatim: an expired / bad-signature / wrong-chain oracle plus wrapped decode detail. It now matches the sign-in hygiene: message-less `Unauthenticated` on the wire, full reason in server logs. No client parsed these messages (the REST endpoints were already sanitized), and a wire-contract test pins it.
- **The multisig signature-verify rejection is pre-sanitized for the enforce flip.** In enforce mode (off today, log-only) a failed member signature echoed the verifier's reconstruction detail onto the wire; it now returns static "re-sign the transaction" copy with the detail in logs — clearing the flip's last code prerequisite.

### App Store — publishers can delist their own apps (2026-07-11)
- **"My submissions" gains Delist** (any non-delisted listing, free): an armed two-step confirm spells out the honest contract before signing — delisting is one-way for the publisher, only a curator can restore it, and the package path stays taken. A failed delist shows its error right in the confirm box and stays armed for retry. Live rows also explain why they can't be edited (verified content is locked; a curator can unlock it for re-review).

### Sign-in — Adena session accounts get a real answer (2026-07-11)
- **Signing in with an Adena session account now explains itself.** The backend keeps rejecting session/subaccount pubkey payloads fail-closed, but the rejection now rides the wire as a bare code (`AUTH-SESSION-REJECT-01` — no internals, no env-var hint; the operator guidance stays in server logs), and the app maps it to: "Session accounts aren't supported yet — switch Adena to your main account and try again." Previously users hit a dead-end "Authentication failed".
- **Block Party's silent sign-in failure is fixed** — a rejected token exchange on that surface used to be a no-op; it now surfaces an error like every other sign-in path.

### NFT trading — the listing floor is enforced before signing (2026-07-11)
- **List/offer amounts below the realm floor can no longer be signed.** The trade modal gated on "more than zero" while the v3.2 engine rejects anything under 1000 ugnot (0.001 GNOT) — a sub-floor amount passed the wallet, then reverted on-chain (money-path audit F-2). The floor is now enforced before signing, and the offer hint states the real minimum instead of "&gt;0 GNOT".

## [v7.3.0] — 2026-07-11

### ⚠️ Behavior changes to know (migration notes)
- **NFT: existing listings did NOT migrate to the v3.2 engine — sellers re-list on v3.2.** v3.1's two open offers exit escrow via CLI cancel / expired-claim only.
- **Tokens: amounts are now entered in whole tokens** (no longer smallest units) — double-check the amount before signing.
- **Treasury: GNOT balances display in whole GNOT** (previously raw ugnot).

### Backend — NFT indexer defaults stop pointing at the retired v3 engine (2026-07-11)
- **Booting without `NFT_WATCHED_REALMS`/`NFT_SALE_VOLUME_REALMS` no longer indexes a dead realm.** The code defaults still named `memba_nft_market_v3` — deauthorized 2026-06-27 — so an unset env silently watched a realm that could never trade again; this is how v3.1 sales went un-indexed in prod until 2026-07-11. Defaults now cover the v2 pair plus the v3.1/v3.2 engines, with v3.x volume counted from `Sale` events only (v3.2's seeded history emits `SaleSeeded`, which the dispatcher ignores — no double-count). A test pins the default sets so the next engine retirement must update them deliberately.
- **The prod realm sets are now versioned in `backend/fly.toml` `[env]`** instead of living only as unversioned Fly secrets. Note for the operator: secrets override `[env]` — drop the two secrets once this deploys so the file is the single source of truth.

### NFT marketplace — trading moves to the v3.2 engine (2026-07-10 ceremony)
- **The active trading engine is now `memba_nft_market_v3_2`** — deployed, registered on the collections registry, and carrying v3.1's full sales history (seeded from the tx-indexer and permanently sealed). v3.2 adds machine-readable solvency (`TotalLiabilities()` reconciled against the realm balance), two-step ownership handoff, and a fee-recipient guard. Approval flows now authorize the v3.2 engine address.
- **v3.1 is paused, not gone**: it stays callable through the wind-down so its two open offers can exit escrow (cancel/expired-claim); new trades route to v3.2. **Existing listings do not migrate — sellers re-list on the new engine.**
- Backend indexer docs: watch both engines; v3.2's seeded history emits `SaleSeeded` (not `Sale`), so volume cannot double-count.
### App Store — self-service submissions open (2026-07-10)
- **/apps/submit leaves the safety gate.** `VITE_ENABLE_APPSTORE_SUBMIT` is removed from `SAFETY_GATED_FLAGS` after the full owner ceremony landed on test13: `memba_appstore_v3` deployed, the v2 catalog seeded and **sealed** (`FinalizeSeed` — the fee-free seeding door is permanently shut), and the fee-path checklist verified live from a plain wallet (wrong-fee refund, exact-fee accept, reject → free-resubmit credit, curator approve, flag dedupe, sealed-seed panic). Anyone can now submit an app for 1 GNOT; listings stay `pending` until a curator review.

### App Store — cards catch up with the reviews and realm data that already exist (2026-07-10)
- **Review stars reach the grid.** Community ratings only showed after clicking into an app's detail page; reviewed apps now carry their star summary (same ≥3-review integrity rule — small samples show a "New" chip and the count, never a fake-confident average) on the featured banner and every grid card. All visible cards are fetched as one concurrency-capped batch, not a per-card query burst.
- **The masthead counts the realm, not the fetched window.** "N apps" came from whatever one page-load happened to fetch; it now reads the realm's own `GetStatsJSON` (works on v2 today and v3 after the ceremony repoint) and additionally discloses total submissions once they exceed the live count.
- **Publisher-pinned icons render.** A listing with an `iconCID` finally shows its artwork (IPFS gateway, CID shape-validated, lazy-loaded); the deterministic monogram stays as the fallback for missing, malformed, or unloadable icons — a broken gateway can never leave a blank tile.

### Multisig — "Unverified" no longer reads as an alarm on legacy signatures (2026-07-09)
- Signatures collected before server-side verification existed can never be re-checked, but their badge read simply "Unverified" — indistinguishable from a real mismatch. The badge now explains itself on hover: legacy rows are expected and advisory, and the "Verified" badge states what was actually checked.

### Marketplace — light-theme parity for cards and warnings (2026-07-09)
- Marketplace card borders, hover shadows/surfaces, the agent-credits warning tint, and three v2 CSS fallbacks used hardcoded dark-theme colors — invisible hovers and washed-out frames on the light theme. All now use the shared theme tokens (`--color-border`, `--shadow-lg`, `--color-k-hover-surface`, `--color-k-amber-*`, `--color-success`). The service-card image scrim stays a constant overlay by design (it sits on imagery, not on a themed surface).
### Blog — articles become first-class for search engines and social shares (2026-07-09)
- **Every article now has its own URL in the sitemap** with its publication date as `lastmod` — previously only `/blog` itself was listed, so the 12 articles were invisible to crawlers except via the JS-rendered list and RSS.
- **Sharing an article now shows that article** — each `/blog/:slug` sets its own og:title/description/twitter meta and a `BlogPosting` JSON-LD record (headline, date, keywords, author), instead of every article sharing one generic "Blog — Memba" preview. Feed readers can also auto-discover the RSS feed from any page.
- **Articles can now include images** (`![alt](url)` on its own line): rendered lazily, protocol-whitelisted, and clamped to the article column. Deliberately opt-in for the blog only — untrusted realm output and feed posts keep the image-free renderer (the feed's media wave is gated on its moderation lever).

### Home — the front page catches up with what actually shipped (2026-07-09)
- **"Coming soon" no longer contradicts reality.** The below-the-fold "explore" and "coming soon" sections were static June lists — the Marketplace shipped weeks ago but Home still teased it as "not live yet", while the App Store, Blog, and Space Invaders never appeared at all. Both sections now derive from one flag-aware surface manifest: whatever a deployment enables shows as a live link, whatever it gates shows as "soon", and the two can never disagree again.
- **"Live across gno.land" understands Memba's own realms.** Feed posts, App Store submissions/reports, and OTC token trades used to render as anonymous "Calls"; they now classify and read as human sentences ("Posted on the feed", "Submitted an app", "Traded tokens OTC") with a new **Apps** filter chip.
- **Ecosystem at a glance now shows NFT collections** — the backend snapshot counted them all along; the band just never rendered the number.
- Visitor hero copy and the value strip mention apps & games (the value strip's fourth card only appears where the App Store is actually enabled).
### Backend resilience — an indexer crash can no longer take down the API (2026-07-09)
- **A panic inside any indexer cycle (NFT tailer, feed tailer, NFT poller) no longer kills the whole backend process.** The three indexers run in-process with the RPC server, so a single bad block or parse bug used to take API serving down with them. Each cycle is now panic-isolated: the cycle is skipped, logged with a stack trace, counted in a new `memba_indexer_cycle_panics_total` metric (alert on nonzero), and the loop retries on its next tick.
- **The public leaderboard no longer recomputes itself on the request path.** When the rank cache lagged behind quest completions, every read paid a full re-aggregation before responding. A stale (non-empty) cache is now served immediately while a single background repair rebuilds it; only a completely empty cache (first boot) still computes synchronously.

### Marketplace v2 — unified lane pipeline (dark, behind `VITE_ENABLE_MARKETPLACE_V2`) (2026-07-09)
- **One shared pipeline for every marketplace lane** (`LaneView` → cached `useLaneQuery` → validated codec → per-source `toCard` adapters → `LaneToolbar` + `ListingGrid`/`MarketCard`): NFT and Token lanes read real test13 data, the Services lane ships the labeled Founding-Supply seed catalogue. Buyer-first "You pay" pricing, honest URL-driven search/filters/sort, no fabricated trust signals. Off in prod until the owner's cutover flip.
- **Tab a11y (WAI-ARIA tabs):** roving tabindex with Arrow/Home/End keyboard navigation, `aria-controls`/`tabpanel` wiring on the lane outlet.
- **Lane tabs fixed under react-router 7:** relative tab links inside the splat-mounted shell resolved against the full URL (`/marketplace/nfts` + `services` → `/nfts/services`) and the catch-all bounced them back — switching lanes via the tabs never navigated. Tab links are now absolute.
### App Store — curator review queue (B4) (2026-07-09)
- **Curators can now work the pending-submission queue at `/apps/review`**: read the source and preview the listing, then Approve (the listing goes Verified/live) or Reject with a written reason — the confirm stays disabled until a reason is typed, because it's shown verbatim to the submitter and gates their free resubmit. The `IsCurator` check is UX-only and fails closed; the realm enforces curator authority on-chain regardless. Community-report counts surface on queue items. v3-realm only; no funds move, so the page rides the existing App Store flag.

### App Store — submit your app (B3 money path, dark) (2026-07-09)
- **Anyone will be able to list an app in the store by paying the registration fee** (`/apps/submit`, behind the NEW safety-gated `VITE_ENABLE_APPSTORE_SUBMIT` — a production build fails if it's enabled before the v3 fee path is verified). The form mirrors the realm's validation (field limits, `https://`/`http://`/in-app-path URL allowlist) so a transaction the realm would reject is never signed; the fee is read live from the realm and attached as an exact-coin send; the non-refundable fee → treasury disclosure is shown before signing and the pending-review state after. A "My submissions" panel shows each listing's status and the curator's reason on rejection, with a free fix-and-resubmit path. v3-realm only; on v2 the page explains submissions aren't available.

### Blog — on-chain source, dark (behind `VITE_ENABLE_ONCHAIN_BLOG`) (2026-07-09)
- **/blog can now read articles from the `memba_blog_v1` realm** (backlog item 8): flag-gated reads with the static build-time pipeline as a permanent fallback — on-chain wins its slug, static-only articles stay visible mid-migration, and a realm outage renders the static set (never a blank page). `/blog/<slug>` URLs are unchanged. Off in prod until the realm is deployed and the articles are migrated.
### App Store — community "Report app" (B1b) (2026-07-09)
- **Any user can now report a live or pending listing from its detail page** (one on-chain flag per address; the realm hides a listing from public lists at its flag threshold, pending curator review). The confirm step discloses the on-chain permanence before any wallet prompt; disconnected visitors get connect-on-action; the realm's "already flagged" dedupe reads as success. Targets whichever App Store realm is active (`VITE_APPSTORE_REALM_PATH`), so it works on v2 today and v3 after the migration.

### Fix — token amounts no longer overflow, and are entered in whole tokens (2026-07-09)
<!-- categories: memba -->
- Launching a token with a large supply used to fail with an opaque error (`strconv.ParseInt: value out of range`). Token amounts are stored on-chain as 64-bit integers, but the **Create Token** form and the token **Transfer / Mint / Burn** actions accepted amounts in the smallest unit with no upper limit, so a large-but-reasonable-looking number silently exceeded the ceiling and the transaction was rejected. Amounts are now **entered in whole tokens** (e.g. `1000000` = one million tokens, not one token) with a live readout of the exact on-chain value and, for mints, the 2.5% platform fee and resulting total supply. Anything above the ~9.2-quintillion-unit ceiling is caught **before** you sign, with a clear message and a disabled submit button instead of a failed transaction. The multisig **Propose Transaction** builder (where amounts stay in the smallest unit for raw-proposal review) gains the same ceiling guard so an over-limit proposal is rejected up front rather than failing when co-signers execute it.
- The Create Token page also gains a **"New to tokens?" primer** explaining, in plain language, what decimals, initial supply, the platform fee, the faucet, the admin, and the maximum supply mean — so first-time creators understand the tokenomics they're setting.
### Validators — names survive monitoring outages (2026-07-09)
- **Validator names no longer collapse to bare addresses when the monitoring service degrades** (the 2026-07-08 incident). Names now seed from any moniker-bearing monitoring endpoint (not just participation), an address-shaped or `unknown` "moniker" is never displayed as a name, and a 7-day last-good cache backfills names during outages — metrics still only come live from their own endpoint. Root-cause SQL fix shipped separately in gnomonitoring (#116).

### Marketplace — lane tabs actually switch lanes again (2026-07-09)
- **Clicking a marketplace lane tab navigated to a bounced URL and landed back on the lane you were already on.** Under react-router 7 the shell's relative tab links resolve against the full current URL (`/marketplace/nfts` + `services` → `/marketplace/nfts/services`), which the catch-all redirect sends straight back to the default lane. Tab links are now absolute. Invisible in prod today only because a single lane is live there; on any network with two or more live lanes the tab bar was unusable.
### Multisig — per-signature verification badge (2026-07-09)
- **Quorum displays now distinguish cryptographically verified signatures from merely-submitted ones.** The backend's server-side signature check (A3) already ran on every submission; its verdict is now recorded per signature (`signatures.verified`, proto `Signature.verified`) and surfaced as a badge in the transaction view. Signatures stored before this change (or failing verification during the log-only `MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` window) show as unverified.

### App Store — read-side groundwork for the v3 realm (B1, 2026-07-09)
<!-- categories: memba -->
- Prepares the App Store front end for the next-generation listing realm (`memba_appstore_v3`, which adds a proper submission lifecycle) **without touching the live experience**. The realm the App Store reads is now env-selectable (`VITE_APPSTORE_REALM_PATH`) and still defaults to the current `v2` realm, so nothing changes until an operator points it at `v3` after that realm is deployed and migrated. When pointed at `v3`, the store gains an **opt-in "Apps pending review" disclosure** — apps that have paid the listing fee but haven't been vetted by a curator are hidden by default behind an amber-cautioned toggle (never shown as a peer of the verified apps), and the listing client can now read per-status windows and the richer v3 fields (screenshots, reject reasons). No user-visible change on the current realm.
<!-- categories: memba -->
- App Store listings can now carry **community reviews and ratings**. The App Store detail page mounts the shared reviews experience — a compact rating summary in the hero plus the full reviews section (post a rating, reply, like/dislike, flag, moderate) — pointed at the reputation-isolated App Store reviews realm, so an app's reputation is scored independently of the validator/profile web-of-trust. A **product-integrity** rule keeps early ratings honest: a listing with fewer than three reviews shows a neutral "New" chip with the review count instead of a headline star average, so one or two reviews can't present as a confident 5.0. Gated behind the new `VITE_ENABLE_APP_REVIEWS` flag (off by default; the app-reviews realm is deployed to test13 but the front end stays dark until it's switched on).

### App Store reviews — realm-path threading in the reviews client (B2a, 2026-07-08)
<!-- categories: memba -->
- Groundwork for community reviews on App Store listings: the subject-agnostic reviews data client (`lib/reviews.ts`) now threads an optional `realmPath` argument through every read and write builder, defaulting to the existing validator/profile web-of-trust realm. This lets a caller target the reputation-isolated App Store reviews realm by path alone, with no behavior change for existing callers (verified: the full validator/profile reviews suite still passes). No user-visible change yet — the App Store detail page wiring follows.

### Fix — Treasury shows GNOT in whole units, not raw ugnot (2026-07-08)
<!-- categories: memba -->
- The DAO **Treasury** page rendered the GNOT balance from raw micro-units (ugnot), so a treasury holding **1 GNOT** displayed as **"1,000,000"** — off by a factor of a million and misleading. It now shows the human-readable, decimal-scaled amount (**"1"**, or **"123.456789"** for sub-unit balances), with thousands still comma-grouped. GRC-20 token rows are unaffected.

### Performance — feed reply counts (2026-07-08)
<!-- categories: memba -->
- The social feed now serves each post's reply count from a maintained column instead of recomputing it per row on every read, and ranks "most replied" posts from that column instead of an on-the-fly sort. This trims the work behind the timeline, thread, and feed-stats endpoints — most visible under load — with no change to the counts shown (they stay correct across reply delete / hide / unhide / operator-blocklist / chain-reorg).
### Performance — on-chain read resilience (2026-07-08)
<!-- categories: memba -->
- On-chain reads now **coalesce**: when the same realm query is requested from several places at once (common while a page renders), they share a single round-trip instead of each hitting the network. And a read that hits a brief network blip or a 5xx now **retries the same endpoint once** before falling back to a backup node, so one hiccup no longer demotes a healthy primary. Timeouts still fail over immediately. Fewer redundant requests and steadier reads under flaky connectivity, with no change to results.

### Security — Go toolchain 1.25.11 → 1.25.12 (2026-07-08)
<!-- categories: memba -->
- Bumped the backend Go toolchain (`backend/go.mod`, `backend/Dockerfile`) to **go1.25.12** to clear **GO-2026-5856**, a `crypto/tls` advisory published today that `govulncheck` flags in go1.25.11 (fixed in 1.25.12). No product change — this unblocks the Backend (Go) CI gate, which now reds on every build until the toolchain is patched.
### Performance — Directory DAO reads (2026-07-08)
<!-- categories: memba -->
- The Directory's **DAOs** tab now resolves each listed DAO and reads its card metadata from a **single, cached on-chain render per DAO**, instead of a heavier config read (used only to check the DAO exists) followed by a second per-DAO metadata fetch. This roughly halves-to-quarters the on-chain reads behind the "Loading DAOs…" state and caches them, so re-opening the tab is instant. No change to which DAOs appear.

### Space Invaders — arcade game in the Store (#823, 2026-07-08)
- A classic **Space Invaders** added to the Store, playable instantly in the browser with no wallet. Built on a pure, deterministic game engine (a fixed-timestep loop that carries sub-frame time, so it runs correctly on 60 / 120 / 144 Hz displays) with keyboard (←/→ · Space · P) and full touch controls (steer on the left, tap-and-hold to fire on the right). Lean-classic rules: a formation that marches, drops and reverses at the edges and accelerates as ranks thin, one player shot in flight, three lives, escalating waves, and a local high score.
- Gated by `VITE_ENABLE_SPACE_INVADERS` — an ordinary flag (client-side only, no funds), off by default; reachable at `/game/space-invaders`. Listing it in the on-chain App Store (`memba_appstore_v2`) is a separate operator action.

### Space Invaders — deterministic engine spine for certified scores (2026-07-08)
<!-- categories: memba -->
- Internal groundwork for the upcoming on-chain leaderboard and game juice: the pure `step` reducer now emits a deterministic event stream (kills, fires, hits, wave clears) and carries a monotonic `tick`, retains its `seed`, and the loop advances by an exact integer step count — removing a float round-trip (`steps * FIXED_MS` re-divided) that could run one step short and desync a replay. Added a tick-indexed input-log recorder (the backbone for server-side replay verification). Seed is now injectable. **No product change** — identical gameplay; substrate only.

### Space Invaders — game feel: juice, a bigger CRT screen, and fresh runs (2026-07-08)
<!-- categories: memba -->
- The game now **feels alive**: killing an alien throws a burst of particles and a floating `+points`, hits and wave-clears kick a short screen-shake, and the whole thing plays on a **noticeably bigger arcade screen** (near-full-width on phones, up to ~480px on desktop) framed with a subtle **CRT scanline** and bezel glow. Mobile gets **haptic feedback** on hits and wave clears.
- **Every run is now different** — each game seeds from a fresh random value instead of a fixed one, so the swarm's patterns change from run to run (a deliberate daily-challenge seed comes later).
- Rendering is decoupled from React (drawn straight from the game loop) for smoother 60fps play, and all motion — particles, shake, scanline, the invulnerability blink — is disabled under **`prefers-reduced-motion`** for accessibility. Every cosmetic effect runs on its own separate randomness, so it can never affect a score that will be certified on-chain.
- Still gated by `VITE_ENABLE_SPACE_INVADERS` (client-side only, no funds), off by default.

### Space Invaders — sound (2026-07-08)
<!-- categories: memba -->
- The game now has **sound**: synthesized shoot / explosion / hit / wave / UFO effects and the iconic accelerating **4-note march**, all driven off the same deterministic event stream as the visual juice (so audio can never affect a certified score). A **mute toggle** in the HUD remembers your choice, and audio unlocks on your first tap/key to respect mobile autoplay rules. Cosmetic-only and safely absent where WebAudio isn't available.

### Space Invaders — better touch controls (2026-07-08)
<!-- categories: memba -->
- Mobile steering is now **proportional** — how far you drag decides how fast the ship moves, so fine dodges are possible instead of the old all-or-nothing ±1. And the **control zones are now visible** on the start screen (a labelled "drag to steer | tap · fire" split), so the touch scheme is discoverable instead of a guess. Keyboard play is unchanged, and the change is deterministic-safe (the on-chain scoring corpus is unaffected).

### Space Invaders — App Store listing prep (2026-07-09)
<!-- categories: memba -->
- Refreshed the Space Invaders store card to reflect the finished game (combos, rapid fire, mystery UFO, bunkers, sound) and added a proper on-brand **app icon** (`space-invaders-icon.svg`) in place of the emoji placeholder. The live App Store listing is registered on-chain by the operator — the exact copy, icon, and steps are in `SPACE_INVADERS_LISTING_2026-07-09.md` (archived in the internal planning repo).

<!-- categories: memba -->
- Scoring now rewards **skill, not grinding** — the foundation for a competitive leaderboard. A **no-miss combo** builds a live score multiplier (×1 → ×1.5 → ×2 → ×3 → ×4) that **resets the moment you miss a shot**, so accuracy under pressure separates a good run from a great one. The active multiplier shows in the HUD.
- Two end-of-game bonuses — an **accuracy bonus** (high hit-rate) and a **surviving-lives bonus** — and top-row aliens are now worth more (40/30/20/20/10), so going for the hard targets pays off.
- All scoring lives inside the pure, deterministic engine using integer-only math, so a score can be **re-computed and verified byte-for-byte** — the basis for the upcoming on-chain certification. Controls unchanged; still gated by `VITE_ENABLE_SPACE_INVADERS`.

### Space Invaders — rapid fire (2026-07-08)
<!-- categories: memba -->
- Firing feels **faster and more energetic**: hold to stream shots (one every ~140ms) with **up to three bullets on screen at once**, and bullets travel noticeably quicker. More offense — but with combo scoring a missed shot still breaks your multiplier, so it rewards aggression *and* aim. Deterministic and integer-only like the rest of the engine; still gated by `VITE_ENABLE_SPACE_INVADERS`.

### Space Invaders — deeper waves that actually get harder (2026-07-08)
<!-- categories: memba -->
- Later waves now ramp up **real difficulty**: the aliens **fire faster each wave** (cooldown tightens toward a floor), and shots come from the **bottom-most alien of a column** — so cover disappears the way the arcade original intended, instead of raining from mid-formation. The formation also **stops descending past a safe cap**, so deep waves are hard because they're *fast*, not because they spawn on top of you. Still deterministic/integer-only; gated by `VITE_ENABLE_SPACE_INVADERS`.

### Space Invaders — mystery UFO (2026-07-08)
<!-- categories: memba -->
- The **mystery UFO** is back: it drifts across the top of the screen every so often for bonus points. Base value varies, but land the hit on the right shot and it pays the classic **300** — a risk/reward hook that rewards players who track their shot count and break rhythm to snipe it. Deterministic and integer-only like the rest of the engine; gated by `VITE_ENABLE_SPACE_INVADERS`.

### Space Invaders — destructible bunkers (2026-07-08)
<!-- categories: memba -->
- The classic **bunkers** are here: rows of destructible cover between you and the swarm. They soak up alien fire (three hits per block) — but you erode your *own* cover when you shoot through it, so positioning matters. Cover **refreshes each wave**. The tactical layer that makes "do I burn my shield to snipe the UFO?" a real decision. Deterministic/integer-only; gated by `VITE_ENABLE_SPACE_INVADERS`.

### Space Invaders — replay verifier (onchain-leaderboard groundwork) (2026-07-08)
<!-- categories: memba -->
- Internal groundwork for **certified scores**: a deterministic replay verifier that re-runs the game engine from a recorded input log and re-derives the *authoritative* score plus an integer, cross-language-portable state hash. This is the anti-cheat backbone — the server (and, later, a Gno realm) recompute the score rather than trusting any number the client sends. Proven by a round-trip test (a recorded run replays to the identical score and hash). **No product change** — substrate for the upcoming on-chain leaderboard.

### Space Invaders — determinism corpus (scoring model frozen) (2026-07-08)
<!-- categories: memba -->
- Committed a set of **golden test vectors** (`engine/testdata/game_vectors.json`) — canonical input scripts pinned to their exact final score and state hash. This **freezes the scoring model**: any accidental change to scoring or determinism now fails CI, and a future Go/Gno engine port loads the *same* file and must reproduce it byte-for-byte (the cross-language equivalence the on-chain verifier relies on). Mirrors the Block Party corpus pattern. **No product change.**

- Added a `.gitattributes` rule (`CHANGELOG.md merge=union`) so that when several independent PRs each append an entry to `[Unreleased]`, git keeps **both** sides instead of raising a conflict on every merge. Removes the recurring manual changelog-conflict resolution when a batch of PRs lands together. No product change.

### gno.land public-sale announcement popup (#809, 2026-07-08)
- A dismissible promo popup announcing the gno.land public **GNOT sale** (opens 2026-07-20, links to sale.gno.land), with a countdown that switches to "Now open" at the sale date. Shown once per campaign (localStorage), rendered via `AccessibleDialog` (focus trap, body-scroll lock, Esc), and suppressed while the onboarding wizard or activation gate is up so it never stacks on another modal.
- Gated by `VITE_ENABLE_ICO_ANNOUNCEMENT` — an ordinary flag (read-only external link, no funds), off by default; the owner enables it for the sale window.

### Explorer merged into the Directory (#811, 2026-07-08)
- The read-only realm Explorer is now a gated **🔎 Explorer** tab inside the Directory instead of a separate `/explorer` feature — realm discovery is one place: browse (Packages / Realms / …) → deep-dive into a realm's live render, source, and functions. Canonical route is `/directory`; the active realm rides the URL as `?tab=explorer&realm=r/x/y`.
- Legacy `/explorer/*` links redirect into the tab, preserving the realm path, so bookmarks and shares don't 404. The standalone Explorer nav entry is removed — the sidebar shows a single **Directory** entry.
- Still gated by `VITE_ENABLE_EXPLORER`: the tab is hidden and a deep-link to `?tab=explorer` falls back to the default tab when the flag is off, so there's no dead button or blank panel.
### Performance — feed render (2026-07-08)
<!-- categories: memba -->
- **Reading the feed no longer churns the main thread.** Each post card ran its own 15-second clock and re-ran the body's markdown + on-chain-unfurl parsing on every render, and cards weren't memoized — so a 200-post timeline meant 200 timers all re-parsing on each poll/scroll. Now the ticking relative-time is isolated to a tiny leaf (only the timestamp text updates every 15s), the body markdown and unfurl parsing are memoized per body, `PostCard`/`PostUnfurls` are `React.memo`'d, and the feed's row callbacks are stabilized so an unchanged card doesn't re-render on a timeline poll. Pure render-perf; no behavior change (all 30 feed unit tests unchanged and green). Behind `VITE_ENABLE_FEED`.
### Performance — backend read pool (2026-07-08)
<!-- categories: memba -->
- **Reads no longer queue behind the indexer's writes.** The SQLite connection pool was capped at a single connection (`SetMaxOpenConns(1)`), so every RPC read had to wait for the one connection the in-process indexer tailers use for writes — the dominant source of the intermittent backend lag. The pool now opens several connections over WAL (one writer runs concurrently with multiple readers; `busy_timeout` still serializes the rare write-vs-write overlap). Plain in-memory databases (tests) stay single-connection since they're private per connection; production is always file-backed and gets the full pool. Verified by a concurrency test proving a read completes while a write transaction is held open (which times out under the old single-connection cap).
### Performance — home snapshot: dedup + parallel sources (2026-07-08)
<!-- categories: memba -->
- **The landing page's server snapshot got much cheaper to build.** `GetHomeSnapshot` is cached for 30s, but on a cache miss it assembled the payload from **8 network/DB sources run one after another**, and every request that arrived during that assembly (a burst on cold start, or on each 30s expiry) re-ran all of them — a thundering herd against the pinned RPC node. Now concurrent misses per chain collapse to a **single assembly** via `singleflight` (the rest share its result), and the 8 sources are fetched **concurrently** instead of sequentially, so a miss costs the slowest single source instead of their sum. Behavior is unchanged — each source is still independently fault-tolerant and its failures still surface in `stale_sources` (verified under `-race`).
### Performance — right-size oversized icons & social image (2026-07-08)
<!-- categories: memba -->
- **~1.1 MB off first load.** Three images were shipped at ~10× the bytes they needed: the favicon (`memba-icon.png`, 414 KB at 777px but displayed 32px), `apple-touch-icon.png` (414 KB, displayed 180px), and the Open Graph card (`og-image.png`, 408 KB). Resized to sane dimensions and re-encoded the OG card as JPEG: **58 KB / 31 KB / 53 KB** respectively (the favicon downloads on every first paint). OG/Twitter meta now points at `og-image.jpg` with an explicit `og:image:type`.
### Performance — Clerk no longer ships to anonymous visitors (2026-07-08)
<!-- categories: memba -->
- **The Clerk auth SDK (~72 KB gz) stopped loading for everyone.** It's only used by the admin-panel link, which renders solely on your own authenticated profile — but `ProfilePage` imported it statically (through the profile barrel) and `ProfilePage` is prefetched on every load, so every anonymous visitor downloaded Clerk. `AdminPanelLink` is now lazy-imported (and dropped from the profile barrel), so Clerk loads only when the admin link actually renders (or on the Alerts route that also uses it). Verified against the prod build: `ProfilePage`'s chunk has no static Clerk import, and the main entry doesn't either.
### Performance — token dashboard caching (2026-07-08)
<!-- categories: memba -->
- **`/tokens` stops re-reading the whole token set on every visit.** The dashboard fetched the factory token list (plus one on-chain `getTokenInfo` per token, and a balance per token when connected) with bare `useState`/`useEffect`, so every navigation to the page — and every wallet connect — re-ran the entire fan-out with no cache. It now reads through React Query: the list and balances are cached (60s / 30s) and deduped, Refresh is an explicit refetch, and balances re-read only when the wallet or token set changes. Behavior unchanged (characterization tests added first, kept green across the refactor).
### Performance — app shell (2026-07-08)
<!-- categories: memba -->
- **The whole app stops re-rendering on every background poll, and scrolling is smoother.** The Layout handed routed pages a fresh Outlet-context object on every render, so a balance/notification poll (every 30s) re-rendered every page underneath it; the context (and its auth slice) is now memoized so only real input changes propagate. Separately, the sticky top bar used a `backdrop-filter: blur(16px)` over an already-85%-opaque background — a full-viewport GPU re-blur on every scroll frame for a barely-visible frost; it now uses an opaque elevated surface token (theme-aware), removing the scroll cost with a near-identical look. Non-scrolling frosted surfaces (menus, modals) keep their glass.
### Performance — feed stays smooth on long timelines (2026-07-08)
<!-- categories: memba -->
- **Scrolling a long feed no longer pays layout + paint for off-screen posts.** Feed cards now use CSS `content-visibility: auto` with `contain-intrinsic-size: auto`, so the browser skips rendering work for cards outside the viewport while remembering each card's real height — no scrollbar jump even though posts vary in height and unfurl cards resize after they load. No windowing library, no dependency, no scroll-jump risk. Because `content-visibility` also clips overflow, the own-post manage menu temporarily opts out of containment while it's open so its dropdown isn't cut off. (True row virtualization was evaluated and deliberately deferred until the feed is live and profiling shows it's needed — this gets most of the benefit at a fraction of the risk.) Behind `VITE_ENABLE_FEED`.

### Feature articles — product + engineering scope (#814, 2026-07-08)
- Nine `/blog` articles, one per major feature (Directory + Explorer, unified Marketplace, App Store, social Feed, Block Party, DAO governance, Multisig, Validators, Quests/XP), each pairing a product framing with an engineering-scope section so it doubles as documentation. Ships via the existing static blog pipeline.

### Marketplace menu consolidated to a single entry (#813, 2026-07-08)
- NFTs, Services, and Tokens are tabs (lanes) inside the unified `/marketplace` page, so the sidebar's separate **NFT** and **Services** entries — redirect-only duplicates — are removed. One **Marketplace** menu entry now matches the one page; deep links to `/nft` and `/services` still redirect in.
- Added a mobile "More"-sheet entry point for the Marketplace and App Store, which previously had no mobile navigation at all.

### App Store — flagship redesign (2026-07-07)
- **`/apps` reshaped into a world-class on-chain app store.** A real masthead ("Apps you can read before you run them") leads on the store's actual differentiator — every app is a public gno.land realm you can inspect before running — instead of a bare title. Adds a **featured hero** for the lead app, a responsive card grid that scales as listings grow, and designed loading (skeleton), empty, and error states.
- **Per-app identity when no artwork exists.** Apps with an empty `iconCID` get a deterministic monogram over a gradient seeded (FNV-1a) from the realm path — stable, unique per app, and CSP-safe (computed inline, never fetched). The realm path itself is promoted to a first-class mono chip.
- **App detail gains a trust panel** ("Read before you run") that names the publisher and points to the Explorer source — the reassurance a store of opaque binaries can't offer. Primary **Open app** CTA + secondary source link; first-party apps still open inline, third-party still open in a new tab (never an iframe).
- Theme-aware (light + dark) and mobile-responsive via Kodera `--color-k-*` tokens only — no literal colors in `appstore.css` (passes the DESIGN_SYSTEM §13 guardrail); keyboard focus + reduced-motion respected. No backend/realm changes.

### App Store — de-gate + memba_appstore_v2 (2026-07-07)
- **`VITE_ENABLE_APPSTORE` is no longer a safety-gated flag.** It was removed from `SAFETY_GATED_FLAGS` (frontend/src/lib/safeFlags.ts) now that `memba_appstore_v2` is deployed on test13 with a self-managed 2-of-2 admin and a **live-verified fee path** — a prod build with the flag enabled no longer fails. The `/apps` page can now ship to prod (Netlify flag flip is a separate operator action).
- **Frontend repointed to `gno.land/r/samcrew/memba_appstore_v2`** (was `_v1`): `APPSTORE_REALM_PATH` and the `lib/appStore` reads now target the live v2 realm.
- **Defense-in-depth pkgPath validation in `coerce`.** `fetchLiveApps` maps `coerce` over the realm's `ListLiveJSON` rows and the App Store detail view cross-links to `/explorer/{pkgPath}`, so `coerce` now drops any listing whose `pkgPath` fails `isSafeRealmPath` — a malformed/hostile on-chain path can never reach a qeval expression or an Explorer link. The existing `fetchApp` guard is unchanged.

### Block Party — light-theme legibility fix (2026-07-07)
- The `/game` board was styled dark-assumed and became unreadable in light theme: the board's "swipe to merge" hint used a hardcoded dark scrim, and scores / streak / modifier / error text used *fill* tokens (accent, gold, red) as text color — all low-contrast on a light surface. Now a new theme-aware `--color-k-scrim` token backs the hint and the text uses the design-system `-text` color variants, so the board, tiles, scores, badges, and game-over sheet all pass WCAG AA in **both** themes (the colorblind tile brightness ramp is unchanged). CSS-only; still dark behind `VITE_ENABLE_GAME`.

### Social feed — Wave 3: rich-text post bodies (2026-07-07)
- Feed posts now render **inline markdown** — **bold**, *italic*, `inline code`, and protocol-whitelisted `[links]` — instead of flat plain text. Scoped deliberately to inline formatting only: no headings / tables / lists / code fences (they don't fit a short post and invite visual spam), and no address auto-linking yet (the `/profile` route is network-scoped). **XSS-safe by construction** — a new `renderPostBody` escapes all content first, then injects only its own known tags with `javascript:`/`data:` URLs neutralized to `#` (the same escape-first approach the repo's `renderMarkdown` uses; verified with `<img onerror>` / `<script>` / `javascript:` tests). Only live post bodies are affected — the tombstone branch still suppresses hidden/deleted bodies. No realm change, no backend, no new flag. Behind `VITE_ENABLE_FEED`.

### Explorer — P1: cross-links, Playground hand-off & cleaner signatures (W9, 2026-07-06)
- **The Explorer stops being an island.** Realm surfaces in the **Directory** — the realm detail drawer and the realm cards — now link straight into `/explorer/<path>` through a new self-gating `<ExplorerLink>`: it renders nothing when `VITE_ENABLE_EXPLORER` is off, so it can never drop a user onto the coming-soon gate. Internal SPA links (`🔎 Explorer`), deliberately distinct from the existing external block-explorer / gnoweb links.
- **Source tab → Playground hand-off.** An "Open Playground ↗" link sits beside the existing copy-source control, so realm devs can take a contract's code to `play.gno.land` and experiment — read-only by construction (no in-app editor, no `qeval`, no execution surface).
- **Cleaner function signatures.** The Functions tab now strips the VM's internal `.uverse.` qualifier (`address`, not `.uverse.address`), including nested/composite types, and the source-parser fallback is centralised in a unit-tested `resolveFnList`. The deferred `qeval` read-console is formally closed as **read-only-by-construction** (see `docs/planning/spikes/SPIKE_GNOWEB_EXPLORER.md`). Still behind `VITE_ENABLE_EXPLORER`.

### App Store — `/apps` page (W9, 2026-07-06)
- **New `/apps` App Store surface** behind the **SAFETY-gated** `VITE_ENABLE_APPSTORE` (off; the `memba_appstore_v1` RegisterApp fee path isn't verified on-chain yet — the flag is in `SAFETY_GATED_FLAGS`, so a prod build fails if it's enabled). `/apps` lists live apps and `/apps/<pkgPath>` shows one app's detail, read from the realm's `ListLiveJSON` / `GetListingJSON` getters via ABCI `vm/qeval` (react-query, graceful empty/loading/error). Each app **cross-links to the Explorer** (`/explorer/<pkgPath>`) — "read the contract you're about to use". First-party apps open inline; third-party apps open in a new tab (never an iframe). **Security:** the URL-supplied pkgPath is validated against a strict realm-path shape before it reaches the qeval expression (prevents expression injection). Ships dormant; verified live on test13 (graceful-empty against the not-yet-deployed realm, 0 console errors) + gating e2e.

### Social feed — W8.2: serving-blocklist (operator takedown lever) (2026-07-06)
- The first half of the feed's **growth-safety gate**. The feed is open-write and post bodies are **permanent on-chain** (`PostCreated` event + `feed_raw_events`) — `DeletePost` only tombstones the projection — so illegal / must-not-serve content needs an **out-of-band operator suppression**. A new `feed_blocklist` table is **authoritative and independent of the indexer** (survives rebuild-from-raw; on-chain `UnhidePost`/`ModAction` can't reverse it, unlike `hidden`), and **every read path** — timeline, user feed, thread (root + replies), reply counts, and the stats/most-replied aggregates — excludes any blocklisted post. Managed via a bearer-gated, **fail-closed** `POST /api/feed/moderation` (disabled with 404 unless `FEED_MODERATION_BEARER` is set; block/unblock a post id, audited). Backend-only, no realm/deploy needed. The realm **moderator role** (fast on-chain moderation without owner-multisig-per-post) is the deploy-gated second half.

### Block Party — daily chain-seeded 2048 game (2026-07-06)
- New daily puzzle behind `VITE_ENABLE_GAME` / `BLOCKPARTY_ENABLED` (both off by default): one shared board a day seeded from an unpredictable Gno block (public verify script under `scripts/`), instant no-wallet play, and a wallet-optional **server-verified** leaderboard + streaks. The client submits only its move log; the server replays it for the authoritative score. Ships dark.

### Social feed — Wave 2: reaction bar (frontend) (2026-07-06)
- Posts gain a **reaction bar** — the live per-emoji counts (from `GetPostReactions`), with the wallet's own reactions highlighted, and a **one-per-emoji toggle** via a single on-chain `AddReaction`/`RemoveReaction` tx (a disconnected tap connects first). An **add-picker** exposes the realm's fixed 9-emoji set. Adds the `buildAddReactionMsg`/`buildRemoveReactionMsg` builders (ordinary Adena `vm/MsgCall`, no multisig path). **Off by default** behind `VITE_ENABLE_REACTIONS` — the flag is checked before any data hook, so a disabled build runs no query — and dark until the reaction-enabled `memba_feed_v1` realm is deployed to test13. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: reactions backend (indexer + counts RPC) (2026-07-06)
- Backend plumbing for on-chain reactions: the feed indexer now projects the realm's `ReactionAdded` / `ReactionRemoved` events into a rebuildable `feed_reactions` table (one row per post/emoji/wallet, idempotent), and a new public `GetPostReactions` RPC returns per-emoji **counts** (count-descending) plus, for a given viewer, **which emojis that wallet reacted with** — batched over a page of posts. Counts are always derived (never stored), so the projection can't drift from the event stream. TDD (dispatch idempotency/toggle/malformed-skip + RPC counts/viewer-flag). **Dark until the reaction-enabled `memba_feed_v1` realm is deployed to test13 (samcrew-deployer #61) and the frontend reaction bar lands; behind `VITE_ENABLE_FEED`.**

### Social feed — Wave 2: rich link previews (2026-07-06)
- External links in posts now upgrade to **rich preview cards** — title, description, site name, and a **thumbnail** — via a new server-side `GetLinkPreview` RPC that fetches OpenGraph/Twitter-card metadata. **SSRF-hardened**: the fetch reuses the existing dial-time IP guard (rejects loopback / private / link-local / **cloud-metadata** / ULA / CGNAT, DNS-rebind-safe), with an http/https + port allowlist, a redirect cap with per-hop re-validation, and time/size budgets. **Privacy**: the `og:image` is **proxied through the backend** behind a signed (HMAC) token — the reader's browser never touches the third-party host (`/api/link-image`), with a content-type allowlist (SVG rejected), a 2 MB cap, and `nosniff` + `CSP: default-src 'none'`. The frontend renders a fixed-aspect-ratio thumbnail (no layout shift) and **degrades gracefully** to the plain link card when disabled, still loading, on error, or if the image fails. Positive/negative server cache. **Off by default**, gated by `MEMBA_ENABLE_LINK_PREVIEWS` (backend) + `VITE_ENABLE_LINK_PREVIEWS` (frontend). Design + security-review checklist: `docs/planning/FEED_LINK_PREVIEWS_DESIGN_2026-07-06.md`.

### Social feed — Wave 2: live proposal unfurl cards (2026-07-06)
- On-chain unfurls extend to **DAO proposals**: paste a Memba proposal link (`/<network>/dao/<realm-path>/proposal/<id>`) into a post and it renders a **live card** with the proposal's **title, status, and yes-share**, read via `getProposalDetail` — the same multi-framework (GovDAO / basedao) render parse the proposal page uses. Skeleton while loading; **degrades to a `Proposal #<id>` card** (never a crash) when the read fails. Only the canonical `…/proposal/<number>` shape matches — a DAO home or `…/treasury/…` path stays a plain link. Completes the typed-card trio (token / validator / proposal) on one `lib/feedUnfurl` parse → `PostUnfurls` card path. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: live validator unfurl cards (2026-07-06)
- On-chain unfurls extend to **validators**: paste a Memba validator link (`/<network>/validators/<operator-address>`) into a post and it renders a **live card** with the operator's **moniker and server type**, read from the `gno.land/r/gnops/valopers` registry `Render` (the same source the validators page uses). Resolves by the canonical **operator** address, shows a skeleton while loading, and **degrades to a truncated-address card** (never a crash) when the address isn't a registered valoper (e.g. a genesis validator). Detection is precise — `/validators/hacker` and the 4-segment `/validators/valoper/…` subpath stay plain links. Reuses the typed-ref + card path from the token cards (`lib/feedUnfurl` `validator` ref); proposal cards are next. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: live token unfurl cards (2026-07-06)
- On-chain object unfurls go **live** for tokens: paste a Memba token link (`/<network>/tokens/<SYMBOL>`) into a post and it renders a **live card** reading the token's **name, supply, and holder count** straight from the GRC20 factory `Render` (the same on-chain read the token page uses) — a differentiator no web2 feed can match. Shows a skeleton while the read is in flight and **degrades gracefully** to a plain `$SYMBOL` card if the token is unknown or the read fails (never a crash, never fabricated numbers). Detection is precise — the path's leading segment must be a real network key and the symbol GRC20-shaped — so arbitrary `/x/tokens/y` links on other sites stay plain link cards. Extends `lib/feedUnfurl` with a typed `token` ref on the existing parse → card path (validator / proposal cards slot in next the same way). Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: two-pane desktop rail (2026-07-06)
- On wide screens (≥1024px) the feed is now a **two-pane layout** — the timeline on the left, a **sticky ~300px right rail** on the right that holds the live **stats** (posts / replies / authors) and the **"Most replied"** discovery list, both promoted out of the header and inline timeline. Below 1024px it **collapses to a single column** (header → composer → activity strip → timeline), so nothing is lost on mobile. Pure layout — reuses the existing `GetFeedStats` data (no new RPC, no realm change); the rail is where typed live-data cards and who-to-follow will grow. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: "most replied" trending list (2026-07-06)
- The home feed now surfaces a compact **"Most replied"** list — the top-replied visible posts (reply-count-descending, hidden/deleted excluded), each opening its thread. Extends `GetFeedStats` with a `most_replied` field (same indexed reply-count the timeline uses); renders nothing until at least one post has replies, so a fresh feed stays clean. A discovery/trending surface on the live-stats data path. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: live feed stats (2026-07-06)
- The feed header now shows **live counters** — total posts, replies, and distinct authors — from a new public `GetFeedStats` RPC (three indexed `feed_posts` counts, hidden/deleted excluded; no auth). A first, self-contained step toward the panel's "fill the desktop with live data" right rail (most-replied / who-to-follow land next on the same data path). Behind `VITE_ENABLE_FEED`.

### Explorer — read any realm in-app (W9 P0, 2026-07-06)
- **New `/explorer/*` realm viewer** behind `VITE_ENABLE_EXPLORER` (ordinary flag, off by default): deep-linkable `/explorer/r/<path>` shows any realm's live **Render** (`vm/qrender`), authoritative on-chain **Source** (`vm/qfile`, reusing the Directory's viewer), and exported **Functions** (`vm/qfuncs` signatures). Read-only by construction — three query paths only, no `vm/qeval`/execution surface (SEC-01) — needs no wallet and moves no funds. Verified live on test13 across multiple realms. Deferred to a later increment: the qeval read-console (reopens the SEC-01 surface) and an in-app code editor.

### Social feed — Wave 2: on-chain object unfurls (2026-07-06)
- **The differentiator.** Paste a **gno.land realm/package reference** (`r/ns/name`, `p/ns/name`, or a full `gno.land/r/...` URL) into a post and it renders as an **on-chain card** below the body — an accent-spined "on-chain" chip with the realm name + namespace, linking to gno.land — something no web2 feed can do. Other URLs render as compact link cards (host + open-in-new-tab). Deterministic parse (`lib/feedUnfurl`, capped per post as light anti-spam, no external fetch); the cards sit above the card's open-thread overlay so they're independently clickable. Typed live-data cards (token supply, validator uptime, proposal votes) slot into the same parse → card path as a follow-up. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: own-post edit & delete (2026-07-06)
- The author of a post can now **manage it**: a `•••` menu on your own posts opens **inline edit** (Save broadcasts `EditPost`, optimistic body + an "· edited" marker) and **delete** behind a confirm that **discloses on-chain permanence** ("removed from Memba, but the original text is public and permanent on-chain") — Delete broadcasts `DeletePost` and the card becomes a tombstone immediately, reconciled by the indexer. Wires the two ready-but-unwired builders (`buildEditPostMsg` / `buildDeletePostMsg`); no realm change. Behind `VITE_ENABLE_FEED`.

### Social feed — Wave 2: infinite scroll (2026-07-06)
- The feed no longer stops at the newest 20 posts. The home timeline and profile timelines are **cursor-paginated with infinite scroll** (`useInfiniteQuery` over the already-live `nextCursor`), with a **"Load older posts"** control that stops when history is exhausted. A **separate lightweight page-0 poll** drives a **"N new posts" pill** (click to pull the freshest posts to the top) — so background refresh never re-fetches the deep loaded pages (the classic infinite-query thundering-herd). Optimistic-post reconciliation now flattens across pages. Still behind `VITE_ENABLE_FEED`.

### Social feed — Wave 1: timestamps, identity, a11y, notifications, moderation & read-freely (#767, #768, #769, #772, #773, 2026-07-06)
- **Human timestamps.** Posts showed "block 12345"; they now show relative time ("2m", "3h", "Jun 6"), sourced from a new deterministic `block_ts` — the block *header* time denormalized at ingest, which is rebuild-stable (unlike the indexer's ingest wall-clock, which re-stamps on a rebuild-from-raw). Block height moves to a hover tooltip.
- **Identity.** A deterministic mono-glyph tile (hashed hue + the first two glyphs — on-brand, no identicon dependency) plus a resolved `@handle` where available (falls back to the short address).
- **Accessibility.** The whole card opens its thread via a single labelled overlay control — the body is plain text again, not a paragraph announced as one button; `:focus-visible` rings on every control; the light-theme author name uses the AA-safe accent token; the post body switches to the humanist sans for readable long-form prose.
- **A flag that responds.** Optimistic count bump that reverts on failure and surfaces the realm's actionable panic (already-flagged / daily budget / account-age) via an `aria-live` alert, instead of the old silent `catch {}`.
- **Reply notifications.** A connected wallet now sees when others reply to its posts — a new public `GetReplyNotifications` RPC (replies to your posts, by others, live, newest-first, with an unread count relative to a last-seen id) plus a badge + expandable list on the home feed; last-seen persisted per address.
- **Moderation-leak fix.** A hidden or deleted post (a `GetFeedThread` root can be a tombstone) no longer renders its body client-side — it shows a tombstone, mirroring the realm's own `renderPost` suppression.
- **On-chain permanence disclosed** in the composer (posting is public and permanent; "delete" only hides the projection, the text stays on-chain).
- **Read freely, connect on action.** The feed is fully readable without a wallet; the composer input is always shown and clicking **Post connects the wallet and sends in one action**; the flag is visible to everyone and connects on click. Still behind `VITE_ENABLE_FEED` — no funds, no multisig paths.

### Observability — backend RPC & DB-pool metrics on /metrics (#764, 2026-07-06)
- **RPC duration histogram** `memba_rpc_duration_seconds{procedure,code}` via a transparent Connect interceptor (panics are metered as `code="panic"` and re-propagate unchanged), plus **`memba_rpc_in_flight`** — a real-time saturation gauge that surfaces a handler wedged on the single-writer DB lock *before* it ever records a duration.
- **DB connection-pool metrics** from `db.Stats()`: `memba_db_connections_{open,in_use,idle}` gauges + `memba_db_wait_count_total` / `memba_db_wait_duration_seconds_total` counters (the single-writer SQLite contention signal). All served behind the bearer-gated `/metrics` (U-2). Alert thresholds in `OPS_RUNBOOK.md` §3.4.

### Security — /metrics fails closed in prod when METRICS_BEARER is unset (#766, 2026-07-06)
- Previously an unset `METRICS_BEARER` served `/metrics` unauthenticated (fail-open). Now, in prod (on Fly), a missing bearer returns **503** rather than exposing per-method latency + DB-contention internals; off-Fly it stays open for local scrapes; the bearer-set path is unchanged. No effect on current prod (the bearer is set — U-2); this closes the accidental-unset exposure window.

### Social feed — thread view + profile timeline + replies (2026-07-05)
- The feed is now **threaded**: clicking a post opens **`/feed/post/:id`** (the post + its replies, oldest-first) with an inline **reply composer**; clicking an author opens **`/feed/user/:address`** (their posts, newest-first). Both read the already-live `GetFeedThread` / `GetUserFeed` RPCs — no realm redeploy or backend change. Replies broadcast to `memba_feed_v1` via the ordinary Adena flow with the same optimistic-insert + reconcile as the home timeline. `PostCard` + `FeedComposer` were extracted to shared components (`components/feed/`) so all three views render identically; malformed post-id / address links show a graceful "Invalid" state; the sub-routes sit behind the same `VITE_ENABLE_FEED` gate (e2e-verified). Still behind the flag — no new flag, no funds.

### UX — nav placement, marketplace & blog redesign, validator reviews fix (2026-07-04)
- **Sidebar nav**: Feed now sits directly under Home at the top of the nav; Leaderboard and Extensions moved to the utility tail next to Feedback (manifest-driven — `navManifest.ts` / `Sidebar.tsx`).
- **Marketplace / Services / NFT hero**: replaced the generic glossy gradient banner with an on-brand terminal header — a mono "live on gno.land" eyebrow with a pulse, a sharp per-lane title, and a row of true on-chain trust chips (per-lane accent glow; theme-aware; no fabricated metrics).
- **Blog**: editorial redesign — masthead with an RSS link, a featured "latest" post with an accent spine and reading time, and a compact index list; richer article typography (headings, lists, blockquotes, code).
- **Validator reviews (fix)**: the validators table showed reviews for only one validator. Root cause — the table queried each row's *signing* address, but reviews are posted to the *operator* address once a valoper is registered (the profile's canonical subject). The table now resolves each row to that same canonical subject (operator address, with the signing address merged as an alias), so ratings appear for every reviewed validator and match the profile.

### Hardening — Wave 7 deep-review guards (2026-07-04)
- **My Listings cancel** now routes the NFT delist through `routeNftV3()` instead of calling the delist builder directly — so it passes the same `isRealmValid(NFT_MARKETPLACE_V3_PATH)` allowlist guard every other v3 write-call-site uses (the broadcast layer doesn't check engine paths, so that guard is the invariant). No behavior change on the happy path; defense-in-depth consistency.
- A four-angle deep review of the merged Wave 7 work (feed 5-layer realm→indexer→sqlite→RPC→UI contract, codebase-wide broadcast-builder/flag audit, adversarial security, docs/consistency) came back clean on correctness. Follow-ups: **added `feed.test.ts`** pinning the Amino wire contract (`vm/MsgCall` + no coins) for all five feed builders — the newest builders had zero coverage, the exact gap that let the token OTC lane's wrong message type ship; added the same round-trip assertions to the badge mint builders. Made the activity bot's success-path state-save failure loud (matching the error path). Documented the two ready-but-unwired feed builders (`buildEditPostMsg`/`buildDeletePostMsg`) as intentional next-increment landing pads. (The one real code finding — a feed-realm orphan-index leak reachable via `UnhidePost` — is fixed in the deployer realm before it deploys.)

### Tooling — W7.3: testnet activity bot (2026-07-04)
- **New `cmd/activitybot`** — a TESTNET-ONLY tool that generates bounded on-chain activity (feed posts, small transfers) so the feed/marketplace don't look like a ghost town during launch. Follows the `badge-mint` safety pattern: it never holds a private key in Go — it plans a bounded batch and either prints `gnokey` commands (default dry-run) or shells out to `gnokey` (`--broadcast`) using a key referenced by name from the keyring. Hard rails: a kill switch (`ACTIVITYBOT_ENABLED` must be `"true"`, else clean no-op), per-run + rolling-daily transfer caps (state file), per-transfer and per-tx-gas ceilings, and clean-exit-on-error (never panics mid-batch; the day counter only advances for actions actually sent). Ships with a scenario schema + a runbook (`docs/ACTIVITYBOT_RUNBOOK.md`) covering the throwaway-key setup, GitHub-Actions scheduling (Fly has no declarative cron), and rotation. Not wired into any running service.

### Marketplace — W7.1 PR1: My Listings management (2026-07-04)
- **New "My Listings" surface** in the unified marketplace: the connected wallet's own active listings across the live lanes (NFT v3.1 + Token OTC), each with a one-click **cancel/delist**. A connected-only tab plus a `/marketplace/my-listings` route (which prompts to connect on a shared/bookmarked URL). Aggregates the existing per-lane readers filtered by seller (paginated, resilient to one lane's RPC failing via `allSettled`); cancel reuses the existing `DelistNFT` / `CancelListing` builders over the ordinary Adena broadcast (no multisig, no new realm, no new flag). Optimistic removal that self-corrects if the tx reverts (the reconcile refetch trusts the chain), per-wallet state reset on account switch; graceful connect/empty/loading/error states. Closes the "no way to manage your own listings" gap.
- **Fix: the token OTC lane's write path was silently broken** — its message builders (`ListTokens` / `CancelListing` / `Fill`) emitted the Amino type `"vm/msg/call"`, which the shared broadcast path rejects (it only accepts `"vm/MsgCall"`), so every token list/cancel/fill would have thrown before reaching the wallet. Corrected all three to `"vm/MsgCall"` (matching every other builder) and added a round-trip test through `toAdenaMessages` so it can't regress. Surfaced by the My Listings token-cancel path; the lane had been gated off, so it was never exercised.

### Social feed — W7.2 P1: /feed UI (2026-07-04)
- **New `/feed` page** behind the ordinary `VITE_ENABLE_FEED` flag (no funds): a global on-chain timeline reading the indexed backend projection, with a wallet-gated composer (optimistic insert + reconcile against the indexer) and a per-post flag action — all broadcasting to the `memba_feed_v1` realm via the ordinary Adena flow (no multisig paths touched). Graceful empty/loading/error states; post bodies render as escaped plain text (zero XSS).
- Wired through the 4-mode nav (Explore), route meta + sitemap (paired), and both `.env.example` files; reachable in the mobile "More" sheet. Fixed a latent flag-badge gap — the sidebar's literal-reader `FLAG_ON` map was missing the feed flag, which would have badged an enabled feed as "soon" (the documented prod-bundle-env trap). Off by default until the realm is deployed (owner-executed).

### Social feed — W7.2 P0: indexer + timeline API (2026-07-04)
- **Feed indexer** — a new, fully decoupled event-tailing indexer for the `memba_feed_v1` realm (its own goroutine, cursor `feed_indexer_state`, and raw ledger `feed_raw_events`, separate from the NFT money-path tailer so neither can stall or corrupt the other). Projects `PostCreated`/`Edited`/`Deleted`/`Flagged`/`AutoHidden`/`ModAction` events into `feed_posts`; idempotent writes, single-block reorg-safe rollback. Off by default — starts only when `FEED_WATCHED_REALMS` is set (safe while the realm is pre-deploy).
- **Timeline RPCs (public, no auth):** `GetFeedTimeline` (home timeline — newest top-level posts, cursor-paginated, visibility-filtered; replies are read per-thread), `GetUserFeed` (one author), `GetFeedThread` (a post + its live replies, oldest-first, with a deleted-parent tombstone root). These serve the low-latency indexed projection for optimistic UI; the realm stays the source of truth. Reposts are deferred to P1 (the proto field is reserved, not shipped as an always-empty field).

### Stability — stale-deploy chunk crash on mobile fixed (2026-07-04)
- **"'text/html' is not a valid JavaScript MIME type" no longer crashes navigation** (owner-reported, frequent on mobile): after every deploy the autoUpdate service worker purges the previous build's chunks from live tabs, and the next lazy route load imports the SPA-fallback `index.html` as JS. The root ErrorBoundary already auto-reloaded for Chrome's phrasing of that failure but missed iOS Safari's — mobile users got the generic error card once per deploy. The matcher now covers WebKit's phrasings, and a new `vite:preloadError` handler recovers preload-stage failures before they throw. Both paths share a one-reload-per-session budget, so a genuinely broken deploy still shows the error card instead of loop-reloading.

### Blog — articles 2–3 + Wave 6 closure (2026-07-04)
- Published *Gno core pulse* (builder's digest of the verified upstream window: interrealm-v2 in production, NewBanker hardening, realm.Sub status, AddPackage strictness, event-attr caps) and *Why Memba* (the thesis: readable governance, fees to the DAO treasury, safety as code, honest progressive decentralization).
- W6.2 URL-mode restructuring formally **skipped** (decision recorded in the roadmap); Wave 6 gate passed except the U-2/U-9 owner carry-overs.

### Observability — W6.5 PR1: Sentry gaps closed (2026-07-04)
- **Root ErrorBoundary now reports to Sentry** — app-wide render crashes were invisible (only the alerts/gnolove boundaries captured). Stale-chunk crashes are tagged (`memba_stale_chunk`) so benign auto-reloads stay filterable while persistent chunk loops finally surface.
- **Money-path visibility:** a transaction broadcast that exhausts every retry on an infrastructure failure is captured (`memba_path: tx-broadcast`); user rejections and domain errors stay unreported by design. Addresses/JWTs scrubbed by the existing global beforeSend.

### Blog — W6.4: /blog + RSS + first article (2026-07-04)
- **New `/blog` section:** markdown articles in `content/blog/` (front-matter contract in `lib/blogParser.ts`, drift-tripwire test on the real files), list + article pages rendered through the XSS-safe markdownLite + DOMPurify house pattern, Explore-mode nav entry, route meta + sitemap pairing, and a build-time RSS feed (`/blog.rss`).
- First article: "Inside Memba — what's live on gno.land test13 today" (merged under the owner's delegated trust).

### SEO — W6.3 PR3: structured data + prerender decision (2026-07-04)
- **JSON-LD structured data:** site-level Organization + WebApplication graph static in `index.html` (crawler-readable pre-JS); per-route BreadcrumbList injected by `RouteMetaSync`. JSON-LD script blocks are inert — CSP unaffected.
- **Prerender decision recorded (`docs/features/SEO.md`): not adopted** — Googlebot's JS rendering plus the now-complete meta/sitemap/JSON-LD surface covers the testnet-stage audience; re-evaluation triggers documented. W6.3 complete.

### SEO — W6.3 PR2: sitemap.xml + robots.txt (2026-07-03)
- **`sitemap.xml` generated at build** (vite plugin over a pure builder in `lib/sitemap.ts`): every public static route, network-prefixed and lastmod-stamped. Static-only by design — build-time chain fetches for entity pages would couple Netlify builds to live-chain availability (decision documented in-module; revisit with the PR3 prerender decision). Plus a static `public/robots.txt` pointing at the sitemap.

### SEO — W6.3 PR1: per-route meta (2026-07-03)
- **Per-route SEO meta on every navigation:** a central `RouteMetaSync` (mounted in Layout) now writes meta description, `og:title`/`og:description`, `og:url`, `twitter:title`, and the canonical link from an ordered route-meta map (`lib/routeMeta.ts`) covering all key sections. Deliberately never touches `document.title` — pages own their titles, and React effect ordering would otherwise clobber dynamic ones (proposal names, validator monikers).

### DAO — GovDAO page fixes, owner-reported on mobile (2026-07-04)
- **GovDAO proposals load again (no more "Blockchain query failed"):** the proposals reader probed the W1.4 `GetProposalsJSON()` export in strict mode, and GovDAO v3 (which never exported it) answers that with a VM panic — the strict probe threw before the GovDAO Render-markdown fallback could run, on every visit. The probe is now always non-strict (missing JSON API is a designed-for condition); real transport/realm failures still surface via the strict fallback read.
- **Quest-complete toast no longer squeezes the whole app:** the toast renders from the global layout but its styles lived in the lazy quest-pages stylesheet — completing a quest anywhere else (e.g. "Governance Viewer" fires on the GovDAO page for fresh profiles) rendered it UNSTYLED as a flex item inside the app shell, crushing the page into a ~106px strip for the toast's 4-second lifetime. The styles now ship with the component in the main bundle.
- **Mobile: DAO stat chips readable again:** the compact stat grid was starved to a ~70px sliver beside the power donut, wrapping every label mid-word ("Membe rs"). It now takes the full card row below the donut on phones, using the app-wide mobile stat layout.

### Navigation — W6.2 4-mode IA, PR1 (2026-07-03)
- **Sidebar reorganized into four labeled modes — Wallet / Govern / Launch / Explore** — and is now fully manifest-driven (adding a `navManifest.ts` entry places it; no more hand-curated link list). Marketplace/Services/NFT surface in Launch with live/soon pills, replacing the buried "Upcoming" collapsible. Zero URL changes; account links unchanged.

### Changelogs — W6.1 automation (2026-07-03)
- **/changelogs is now generated from this file:** build-time parser (`frontend/src/lib/changelog.ts`) with a documented parse contract at the top of `CHANGELOG.md`; parser unit tests run against the real file, so format drift fails CI instead of emptying the page. The page was frozen at v3.2.0 (April) — it now shows everything through the current release plus the Unreleased digest. Curated pre-v6 entries preserved in `changelogLegacy.ts`.

### Docs — W5.6 upstream breaking-changes sweep (2026-07-03)
- `GNO_CORE_BREAKING_CHANGES.md`: added the Jun 16 → Jul 3 upstream sweep (master `dfe49509f`) — zero breaking changes for deployed test13 realms; three forward-looking rules pinned for new realm code (NewBanker `IsCurrent()` caller-drain rule, `realm.Sub()` not-on-test13 status, AddPackage production-file strictness), all commit SHAs fact-checked against the gno repo.

### Wallet — W5.1 Adena session stability (2026-07-03)
- **"Memba keeps disconnecting" root cause fixed:** the connection flag lived in per-tab `sessionStorage`, so every new tab and every browser restart skipped silent reconnect entirely. The flag now persists in `localStorage` (no weaker than the status quo — the auth token already lives there; silent reconnect is still gated by Adena's own whitelist), with one-time migration of the legacy flag.
- **Locked-wallet recovery:** the mount-time silent reconnect was one-shot — if it ran while Adena was locked, the tab stayed disconnected even after unlock. A visibility-driven retry (throttled to one attempt per 15 s) now recovers when the user returns to the tab.
- **Field diagnosis:** opt-in wallet session-event ring buffer (`localStorage.memba_wallet_debug = "1"`, dump via `window.__membaWalletLog()`) for pinpointing any residual disconnect reports — event names only, no addresses or signatures.

### Validators — W5.3 review stars (2026-07-03)
- **Review stars in the validator table** (behind `VITE_ENABLE_REVIEWS`): per-row ★ average + count from the on-chain reviews realm, fetched lazily with a 4-wide concurrency limiter and page-lifetime cache (no N-parallel qeval bursts against the public RPC); row hover card now shows the 3 most recent review comments (tombstones filtered).

### Directory — W5.2 fixes (2026-07-03)
- **Source view fixed at the root:** realm/package source now loads via ABCI `vm/qfile` on the chain RPC (CORS-safe, authoritative, RPC-failover-aware) instead of scraping gnoweb HTML — gnoweb serves no CORS headers, which was the actual cause of "Source code not available" / "Source metadata not available". Gnoweb scrape kept as fallback; retry button added to the drawer's unavailable states.
- **Packages tab first:** `/directory` now lands on Packages (most-filled tab on test13); explicit `?tab=daos` deep links unchanged.

### Planning — Program "Compound" (2026-07-03)
- **Long-term roadmap:** added `docs/planning/MEMBA_ROADMAP_COMPOUND_2026-07.md` — the successor program to the v7.2.x AAA remediation plan (Waves 5–9: stabilization, discoverability/SEO/blog, marketplace & social feed, fund-safety de-gating, platform-bet spikes). `ROADMAP.md` now points to it; `docs/planning/SESSION_SYNC.md` added for parallel-session coordination.

## [v7.2.0] — 2026-06-29

> Large multi-workstream wave merged to `main` after v6.3.1. Grouped by workstream (most recent first); PR numbers are the source of truth.
>
> ⚠️ **Backlog note:** the wave from #510 → #585 (Home AAA, validators unification, mobile, §13 light theme, reviews realm, quests) is only partially captured here. A backfill pass is in progress.

### Page Decomposition & Hygiene — Wave 3 (#650, #651, #652, 2026-06-29)
- **Marketplace Page Decomposition:** `Marketplace.tsx` reduced from 816 LOC to 319 LOC by extracting `AgentDetailView`, `RegisterAgentForm`, and `CreditSection`.
- **CSS Tokenization:** Replaced 270+ inline hex colors with CSS custom properties (`var(--color-...)`) across 61 files to support upcoming themes.
- **NavManifest Completion:** Added 4 missing routes (`organizations`, `quest-admin`, `leaderboard`, `changelogs`) and 4 new icons to ensure 100% route coverage.
- **Backend Deprecation Fix:** Migrated from deprecated `h2c.NewHandler` to standard library `http.Server` protocols (Go 1.25) to fix `SA1019` linter errors, while preserving HTTP/1.1 fallback for Fly.io health checks.
- **Dependency Hygiene:** Merged 10 `dependabot` PRs across the stack (React, Cosmos SDK, ConnectRPC, SQLite).

### Security Hardening — Wave 1 (#644, 2026-06-28)
- **Auth fail-closed by default.** `MEMBA_ALLOW_UNSIGNED_AUTH` default inverted from permissive→reject. Unset/missing env var now **rejects** unsigned auth (impersonation closed). Explicit `=1` required for dev mode only. fly.toml env var removed (default is now secure).
- **Ed25519 seed log redacted.** Ephemeral keypair generation no longer logs the raw seed to stdout — logs an 8-byte public key prefix instead (SEC-13).
- **Quest claim error observability.** 5 silently-swallowed `_, _ =` DB write errors across `queueBadgeMint`, `updateUserRankCache`, `checkAndQueueRankBadge`, and leaderboard cache now emit `slog.Warn` with address + error context.
- **ReviewQuestClaim data fix.** Approved quest completion INSERT now returns error to caller instead of silently failing — was a data-loss bug where claim status showed "approved" but XP was never granted.
- **Health handler resilience.** DB Ping bounded to 2s context timeout — prevents health check blocking under SQLite `MaxOpenConns(1)` when the single writer conn is held by the tailer or a long RPC.
- **Periodic WAL checkpoint.** `PRAGMA wal_checkpoint(PASSIVE)` every 5 minutes bounds WAL growth during runtime. The existing shutdown TRUNCATE only fires on graceful stop — a crash leaves a large WAL that slows recovery.
- **WAL size alerting.** Health handler logs `slog.Warn` when WAL exceeds 50MB threshold.
- **Indexer lag metric.** New `memba_indexer_lag_blocks` Prometheus gauge (chain_head − last_block) for direct alerting. Structured warning emitted when lag exceeds 30 blocks.
- **Team LeaveTeam fix.** Last-member team cleanup DELETEs now return errors instead of silently failing.

### Workspace Hygiene — Wave 0 (#631, 2026-06-28)
- **`.env.example` sync.** `VITE_ENABLE_NFT=true` (production reality since #617), `NFT_RPC_URL` → `rpc.testnet13.samourai.live` (our node, avoids public rate limits), `NFT_WATCHED_REALMS` → `v3_1` (drop retired v3). Updated `realm-versions.json` with `memba_quest_attestation_v1`.
- **CI safety gate fix.** `.github/workflows/ci.yml` safety-check step fixed for clean env (was hard-failing on CI where no `.env` exists).
- **Dependabot re-enabled.** Weekly checks for npm, gomod, and GitHub Actions dependencies.
- **`.gitignore` hardened.** Excludes dev artifacts (`*.db`, `*.db-wal`, `*.db-shm`, `coverage/`, `.DS_Store`).
- **Workspace cleanup.** Pruned 4 stale worktrees, 49 merged local branches, 6 obsolete stashes. Reset Gno repo to `origin/master`.

### Quests — on-chain XP attestation (live on test13) + hardening + polish (#582/#583/#586/#596/#601/#605/#610/#613/#619, deployer #38/#39/#40, 2026-06-27)
- **Quest XP is now cryptographically settled on-chain (Q-05), not just a backend DB row — live-verified end-to-end on test13.** The audit's central finding was a fully centralized XP ledger; this adds a verifiable on-chain record without giving the backend a hot key. Model = **offline-signed voucher**: the backend holds an *offline* ed25519 key and signs a voucher `(address, questId, xp, nonce)` on a verified completion; the **user broadcasts** it (`RecordCompletion`) to the new immutable realm `gno.land/r/samcrew/memba_quest_attestation_v1`, which verifies the signature (`crypto/ed25519.Verify`) + rejects reused nonces & separator-injection + bounds XP, then records it. The signature — not the caller — is the authority, so there's no custody blast radius beyond a per-voucher XP cap; the signer is owner-multisig-rotatable. Realm deployed + `SetSigner`'d (2-of-2 multisig); backend signer wired via `MEMBA_ATTESTATION_SEED` (dormant when unset); a QuestHub **"On-chain attestation"** panel surfaces claimable vouchers and broadcasts via Adena. Proven live: a real completion recorded **15 XP on-chain** (signer-verified). Chosen over a hot-key relayer by a cross-perspective panel; the realm and signer paths were each independently security-reviewed before merge. (#582 audit+plan+ADR · deployer#38 realm · deployer#40 `SetSigner` helper · #605 signer · #610 backend issuance + `GetAttestationVouchers` · #613 frontend · #619 also-issue-on-sync so every completion attests.)
- **Per-address quest rate limiting (Q-03, #596).** Layered a per-wallet token bucket (`ratelimit.AllowKey`) on top of the per-IP limiter — 10 writes/min + 5 self-report claims/min per address (env-tunable), checked *before* the expensive on-chain verify. Stops a sybil farm rotating IPs from grinding XP on one wallet (multi-wallet sybil heuristics remain a mainnet prerequisite). Security-reviewed.
- **Attestation/farming observability (Q-16, #601).** New `memba_quest_rate_limit_exceeded_total{endpoint}` counter + a WARN breadcrumb on rejection — the farming signal to watch before badges carry value.
- **Catalog correctness + UX/a11y polish (#583, #586).** Single-sourced the candidature XP threshold from the Gold rank tier (killed a duplicated `350`); accurate set-difference "syncing" indicator + XP-confirming state; tokenized the last hardcoded colors; clear-filters affordance on the empty grid; semantic claims list; localized self-report dates; deploy-quest namespace hint. (The audit's other "gaps" — focus rings, form labels, leaderboard, self-report UI — were verified already shipped.)

### Marketplace — unified NFT marketplace, live on test13 (deployer #36/#40–#44, memba #612, 2026-06-27)
- **The marketplace shipped.** A unified front door over the NFT lane on a DAO-owned fee spine: every trade routes a per-lane protocol fee (NFT 2%) to the Memba DAO treasury, enforced atomically on-chain alongside creator royalties. One `MarketplaceHub` shell (lane registry, URL-state), a multi-engine trade router, and the v3.1 engine wired for buy / list / make-offer / **accept-offer** — plus a buyer best-offer badge and a fee row that reads the live DAO rate from `memba_market_config` (not a hardcoded constant).
- **On-chain (test13, 2-of-2 multisig).** Deployed `memba_market_core_v2` (shared split math — `SplitProceedsBPS` + a `MaxFeeBPS=500` ceiling the DAO can never exceed) → `memba_market_config` (per-lane fee + treasury; admin/treasury = the samourai-crew multisig; **no Pause** by design so a config read can't brick settlement) → `memba_nft_market_v3_1` (config-reading engine, addr `g1hu6u2q…`). Registered as the **sole** market on `memba_collections`; the old fee-less v3 was retired (`UnregisterMarket`). Settlement proven by a gnodev integration harness (55/55) and confirmed live (`SplitProceedsBPS`=20000@2%, treasury routing verified).
- **Safe-by-construction.** The trade surface gates on **both** the engine's allowlist validity **and** `VITE_ENABLE_NFT` — it stayed dark through the entire build + deploy and only lights up in prod once the flag is set (a live realm ≠ an exposed UI). Deploy tooling (`deploy.sh`, gnodev harness, runbook) brought current for next-network deploys; a stale Phase-0 `memba_market_core` already on-chain forced the `_v2` rename (gno paths are immutable). Realm versions recorded in `realm-versions.json` (chain-verified).

### Home — connected/member AAA pass + ecosystem-band fixes (#602, #608, #604, 2026-06-27)
- **Member home hero (#604).** The logged-in home opened on impersonal chrome and a bare two-span wallet band — thinner than the shipped visitor hero, with the member's own data surfaced nowhere. New **`MemberHero`** brings it to the same editorial bar: left = identity (initials avatar + on-chain `@username`/truncated-address + honest wallet balance), right = a standing "proof object" — **XP + rank + a progress bar toward the 350-XP Memba DAO candidature**, flipping to an "Apply to Memba DAO" CTA once eligible (else "Earn XP" with the exact XP-to-go). New hooks `useMemberStanding` (backend-authoritative XP via `fetchUserQuests` with an instant local `placeholderData` baseline + real `gnobuilders` rank tiers; XP gated on auth so a disconnected render never leaks another session's local XP) and `useMemberIdentity` (`resolveOnChainUsername`, address fallback, never blanks).
- **Wallet-balance honesty (#602).** The member balance chip was gated on `balance !== "0"`, but `useBalance` only ever emits a `"… GNOT"` string (`"— GNOT"` loading / `"? GNOT"` error / `"0 GNOT"` empty), so the guard was dead and the forbidden `—`/`0` rendered. Now gated on the numeric `rawUgnot > 0n` (threaded through `LayoutContext`).
- **Ecosystem band — count↔rows consistency (MH-14, #602).** The band header count comes from the fresh backend snapshot while the rows come from `fetchTokens` (5-min `sessionStorage` cache); right after a token launch the count jumped (e.g. "3 tokens") while the cached list lagged (1 row), and the "view all" gate keyed off the stale list length so no "view all 3" appeared. Count is now `max(snapshot, listLength)` and "view all N" shows whenever the count exceeds the rows actually rendered (tokens + validators). Plus "1 token" singular.
- **Ecosystem band — equal-height cards + genesis-validator names (#608).** The "tokens" and "Top validators" cards rendered at different heights → the sections grid now stretches them equal. The top-by-power validators showed truncated addresses because they're genesis validators unregistered in `r/gnops/valopers`; added gnomonitoring participation as a cheap, best-effort secondary moniker source (valopers stays primary; degrades to the address) so the band shows `gno-core-val-01` / `gfanton-1` / `Samourai-crew-1`.

### Home — AAA editorial redesign (#584, #589, #590, #593, 2026-06-26)
- **The redesign (#584).** Root cause across three expert audits: the page didn't manage emptiness — flagship cards sat 60–80% empty. Fixes (all honesty-contract-clean — absent data is omitted, never faked): the **GovDAO card** now fills its dead right half with a live "latest governance" rail (top 3–4 proposals, from data `useGovDao` already fetched — no extra RPC); **"ecosystem at a glance"** compacted to **"Top validators" (top 3 + real monikers via `fetchValoperMonikers`)** and **token rows with on-chain supply**; the **Launchpad** is a live mini token-card (name · $ticker · supply · **holders** · creator · count); the **"live across gno.land" feed** gets a per-realm **diversity cap** (kills the "wall of Approve"), **verb-first humanized titles**, new kinds (NFT / posts / multisig), and **type filter chips**. The **"Monitor governance" hover bug** (global `a:hover` teal leaking onto the GovDAO `<Link>`) fixed via a gold-outline ghost button. Plus a **Proposal-C editorial hero** (display headline + a live network proof card) and a plain-language **on-ramp ValueStrip** for first-time visitors. Holder counts come from the GRC20 `Known accounts` render field (no indexer aggregation needed).
- **Page-level halt consistency (#589).** New `useChainHealth` shares one `/status` liveness poll; `NetworkHealthDoor` shows "network stalled" (not a misleading "X/Y healthy") and the activity feed says "paused" when the chain is halted/unreachable. (The clock-skew halt-detection root cause itself shipped via #580.)
- **Hover polish (#590).** Soft elevation shadow on door / explore-tile / value-strip hovers so the existing lift reads as depth; `prefers-reduced-motion`-guarded.
- **Token launch dates (#593).** The realm stores no creation time, and the indexer scan to find a token's `New` tx takes 16–26s — longer than the 10s `/api/indexer` proxy timeout, so the browser can't do it. New backend `GET /api/token-launches` serves a cached `{symbol: launchedAtISO}` map: a background refresh (6h TTL) scans the indexer once for `New`/`NewWithAdmin` calls on the tokenfactory realm (the `func` filter is selective → bounded by token count, not block range) and resolves each creation block's time via RPC `/block`. The Launchpad shows "launched Xd ago" (best-effort — omitted when absent). No proto change.

### Validators — profile bugfixes + roster pagination + reviews continuity (2026-06-26 → 27)
- **Reviews subject continuity (#600, 2026-06-27).** When a validator registers a valoper its canonical address flips from the signing address to the operator address, stranding reviews posted before registration under the old key (hit live on `samourai-crew-1`: operator `g1n9y62…`, signing `g1k7asng8…`). The profile now reads reviews from the **union of {operator, signing}** addresses and merges them (`mergeReviewsByAuthor` — dedupe by author, prefer the canonical-subject review); new reviews still post to the operator address. Summary is computed client-side from the merged set. Posting is now **optimistic** (instant insert via `makeOptimisticReview`/`upsertReviewByAuthor`, marked "Posting…" with actions hidden until confirmed, reconciled by a bounded poll, show-stale-while-revalidating). The post button shows a "Select a rating to post" hint and the `connecting` state always clears so it can't stick disabled. The durable realm-level fix is specced in `docs/planning/archive/shipped-2026-07/REVIEWS_V2_SUBJECT_CANONICALIZATION_SPEC_2026-06-27.md` (`memba_reviews_v2` with a moderator-set canonical-alias map; v1 is immutable; team-deployed, then this bridge is retired).
- **Validator profile bugfixes (#581).** Review/comment dates now resolve the realm's block-height `createdAt` to real wall-clock time via RPC `/block?height=N` (was rendering "Jan 1970", because `memba_reviews_v1` stores `CreatedAt` as a `runtime.ChainHeight()` block height, not a Unix timestamp). The reviews write-form is now always visible with connect-on-submit — the wallet is only triggered on "Post review" (was replaced by a connect prompt when logged out), with a synchronous double-submit guard. Genesis validators (in the active set, no valoper record) get a name via a valopers+gnomonitoring moniker merge plus a curated gnolove identity-label fallback; the Samourai-crew genesis validator is mapped by address so its name and team contributions resolve. Loading state centered via the canonical `ConnectingLoader`; light-theme white fills in `reviews.css` tokenized; `StarRating` rebuilt as an accessible radiogroup (arrow keys + hover-fill); review action buttons get aria-labels; inverted comment-tombstone filter removed.
- **Full valoper roster pagination (#585).** `r/gnops/valopers` `Render("")` paginates at 50 entries/page; `fetchValopers` and `fetchValoperMonikers` only read page 1, so the Candidates count and roster moniker tags silently capped at the first 50 (test13 has 77 registered — 50 on page 1, 27 on page 2). New `fetchValoperListPaged` walks every page (stops at the last page / empty / no-new-entries, with a `MAX_PAGES` backstop), so the count and tags now update automatically as operators register.

### test12 → test13 cutover + auth enforcement + indexer (2026-06-23)
- **Production cutover to test13.** Chain flip `GNO_CHAIN_ID test12 → test-13` + RPC + accepted-chain-ids (#450); retire test12 from the network selector (#453); backfill `realm-versions.json` with the live test13 realms (#451); fix the gnoweb test13 URL (#454).
- **test13 feature completeness:** candidature admin approve/reject UI (#448); channel thread author edit/delete (#449); owner-only Create Channel (#452); truthful home network-status states (#447).
- **Auth — login signatures now ENFORCED in prod.** Root-caused the long-standing `result=signed_invalid`: the backend reconstructed the login sign-doc with `"args":null`, but Adena's proto-roundtrip omits an empty `args`; `args,omitempty` makes real Adena signatures verify (#456). Confirmed `result=signed` live, then flipped `MEMBA_ALLOW_UNSIGNED_AUTH=0` — empty/invalid/address-only logins are now rejected, closing the impersonation window (#460). `MEMBA_ENFORCE_MULTISIG_SIG_VERIFY` held pending live A3 validation.
- **NFT indexer unfrozen.** Read the block hash from `result.block_meta.block_id.hash` — test13 nests it there, and the wrong path had frozen the tailer at block 259,999 (#457); retry past the public node's intermittent empty responses (#462); pin the tailer to samourai's own RPC node after the resulting fast catch-up tripped the public node's per-IP rate limit (#466).
- **Fixes/docs:** Candidature "Go to Quest Hub" button → `/quests` (was `/profile`) (#463); consolidated test13 live cross-perspective audit (#464).
- **Home — Atlas redesign (concurrent session):** visitor "board of doors" home, member home, polish, vendored fonts (#455/#458/#459/#461).

### gnolove (#371–#380, 06-04 → 06-05)
- Default Home + Report to "This Month" (#371); order Teams index by this-month contributor score (#372).
- Notable PRs board page (#373), redesign as Linear list + Kanban (#376), and **multi-board** selector mirroring multiple project boards via a code-owned registry (#378, gnolove #230).
- CI: clear react-router + Go stdlib advisories (#374); restore Node 20 frontend matrix (#375). Docs archived (#380).

### test13 migration + go-live (#377–#382, #408–#421, 06-05 → 06-16)
- Migration plan + off-chain Phase-2 prep (network entry, CSP, RPC trust) with **no cutover** (#377/#379); unify channels write-API (#381); session-outcome docs (#382).
- G5 ledger: chain-verify `realm-versions.json`; mark `contracts/` as CI-only stubs (#408/#409).
- Official onbloc RPC + trust/CSP congruence (#392/#410/#411), drop test11; go-live hardening — chain-mismatch + broadcast + a11y + explorer (#412); chain-id allowlist so test13 works alongside test12 with no forced re-login (#413).
- **Realms live on test13:** flip `realmsDeployed` on (#416); repoint frontend to deployed `_v2` commerce realms — token creation works (#420); feedback → `memba_feedback_v2` (#421); repair `vm/MsgCall` builders + per-network realm-validity gating (#419). Go-live note → DONE (#417).

### Auth / AAA hardening (#383–#407, #418, 06-10 → 06-16)
- Fund-safety: AAA CI safety gate for fund-trapping flags (#383); treasury-spend kill-switch (#387); gate agent-credit deposits (#388); tx-confirmation modal before all broadcasts (#389); remove client-side fee Transfer that double-charged token mints (#386).
- Backend: fix SQLite self-deadlock in `computeLeaderboard` (#385); immutable cache headers for hashed assets (#384).
- **Signature auth:** gno-canonical **tm2 sign-bytes helper (A2/A3 keystone)** (#397); server-side multisig member-signature verification at submission (#398); verify tx-shaped login proof via canonical sign-bytes (#399); frontend signs tx-shaped login proof (#400); stop minting tokens from empty signatures — gate + enforce switch (#393); lockout-safety fixes (#401/#402/#404); untransacted-wallet login via signature (#403); A2 signed-login disabled then **re-enabled via SignMultisigTransaction** (lockout-safe) (#405→#407). Address-only login + secure-login upgrade hint (#418).

### Validators monitoring (#423–#428, 06-17)
- Aggregate `/net_info` so test13 peers/nodes match the network (#423); query each node directly (#425); non-blocking peer aggregation (#426); **full Network Nodes roster (Phase 2b)** (#428).

### NFT launchpad + marketplace (#422, #424, #427, #429–#436, #441, 06-17 → 06-19)
- Design spec + Phase 3+ plan (5-lens CTO-validated) + Phase 0 foundation plan (#422/#427).
- Launchpad: verified-collection badge (gated, team-curated) (#429); allowlist mint flow + go-live (#424); allowlist `memba_collections` on test13 (#430).
- **Phase-0 data foundation:** raw immutable event ledger + Sale handler + reorg-safety + points recompute (#431).
- **v3 trading UI:** token grid + approve→list→buy on `memba_nft_market_v3` (#432); admin-panel UX (#435); 404 + CSS fixes (#433/#434).
- **Creator Studio** — manage workspace + GNOT mint-price fix (#441). CI: bump frontend timeout to 30m for the E2E suite (#436).
- **Marketplace Phase 2 (UI rework):** discovery hub (`/nft`), redesigned public collection page, ONE engine-routed `TradeModal` (replaces 5 modals), `NFTMedia`/`PriceBreakdown`/`nftHub` data layer, read-only legacy v1 viewer; retired the code-gen advanced wizard (→ `/nft/create`). Offers gated to a buy/list MVP (`OFFERS_ENABLED=false`); full offer loop in Phase 3 (#443).
- **Indexer v3-correctness:** reject malformed Sale events (#497); fix the v3 launchpad event-contract — `collectionID`/`minter`/`RoyaltySet` (#507); resolve v3 offers on `Sale(via=offer)` (#509). On-chain settlement now has a gnodev integration harness (samcrew-deployer #33) + a go-live/rollback runbook (#504).

### GnoBuilders (#437, #438, #440, #442, 06-18 → 06-19)
- Honest + un-gameable baseline, backend hardening, self-report flow, badge-mint tooling (#437); namespace-verified deploy quests (#438); programmatic badge SVG art + IPFS metadata pipeline (#440); server-side verifiers for join-dao + create-token, Phase 3 (#442).

### Home rework — Control Room (#439, 06-19)
- Action-first home (Phase 0+1): mode-aware Home, ActionInbox/VisitorHero spine, 7 lazy error-isolated StateBoard panels, Landing + Remotion retired (#439). *(Phase 2 server-side `GetHomeSnapshot` in-flight on PR #445.)*

### Known carry-forward (not yet shipped)
- Release tag/version still to cut.
- **test12 cutover DONE** (prod now `test-13`) and **login auth enforcement LIVE** (#460); multisig A3 enforcement (`MEMBA_ENFORCE_MULTISIG_SIG_VERIFY`) still held pending live A3 validation.
- NFT marketplace/launchpad + Services still gated OFF in repo (`VITE_ENABLE_NFT`/`VITE_ENABLE_SERVICES=false`); GnoBuilders badges deployed but never minted. NFT #443 (marketplace Phase 2) open, pending on-chain E2E.
- 28 Dependabot alerts (1 critical) pending a dependency refresh; rotate the OpenRouter key in `.env`; observability (metrics/log-drain) still to stand up.

---

## v6.3.1 — Post-v6.3.0 cleanup (2026-05-26 / 2026-05-27)

> Trailing wave that closed Phase 7, knocked out the remaining dependency-vuln backlog, hardened the team-logo merge seed, fixed mobile overflow, and reorganized `docs/planning/`. Merged via #361–#368 across two days.

### Phase 7 — drop legacy team profile + flag (#362)
- `GnoloveTeamProfileLegacy` removed end-to-end (component, imports, route guards).
- `VITE_GNOLOVE_TEAM_HUB` feature flag deleted from `.env.development`, `.env.example`, `frontend/src/config.ts`, and the `e2e/gnolove-team-hub.spec.ts` flag-gated branches.

### Security — vuln backlog cleared
- **#363** — fixed all high + moderate frontend vulnerabilities (42 alerts) via direct dep bumps + targeted overrides.
- **#365** — fixed 20 pnpm workspace vulnerabilities via root `overrides` and `workspace:*` mcp-server-dao-analyst dep wiring (`fast-uri >=3.1.2`, `hono >=4.12.18`, `@hono/node-server >=1.19.13`, `qs >=6.15.2`, `ip-address >=10.1.1`, `vite >=7.3.2`, `postcss >=8.5.10`).
- **#368** — removed orphan `mcp-server/package-lock.json` (npm v3 lockfile inside a pnpm workspace) that Dependabot kept rescanning despite the root overrides; closes the remaining 16 alerts in one move.

### Reliability + UX
- **#364** — team logo / website / Twitter handle no longer lost when the backend `teams.yaml` payload races the seed merge.
- **#366** — gnolove mobile: prevent horizontal overflow on hero text, fix text sizing on iPhone SE 375px breakpoint.

### Docs / repo hygiene
- **#361** — finalize v6.3.0 changelog + handoff doc.
- **#367** — archive 16 shipped planning docs into versioned `docs/planning/archive/` subdirs (history preserved via `git mv`); track 2 untracked gnolove session docs into `archive/v6.3-gnolove/`; drop stale next-session prompt; remove stray root `package-lock.json`; gitignore a local tool-config directory; fix 7 broken doc links exposed by the archive move.
- Stale remote branch `docs/handoff-2026-05-19` (from closed PR #341) deleted from origin.

### Pending (carry-forward to v7.1 Phase 1)
- **VPS env update** — add `onbloc/gno-ibc/main` to `GITHUB_REPOSITORIES` on the gnolove VPS (Lours has SSH access).
- **GitHub release** — publish a `v6.3.1` release tag from these notes (Tag Protection bypass-actor required).

---

## v6.3.0 — Gnolove UX overhaul (2026-05-25 / 2026-05-26)

> Major Gnolove UX session: 10 PRs merged (#351–#360), covering architecture refactoring, accessibility, design tokens, test coverage, product trust, topic classifier precision, mobile PWA, team awards, and team profile enrichment.

### Added — PRs #351–#360

- **Architecture refactor (#351).** God-components split: `gnoloveAnalytics.ts`, `gnoloveReportFilters.ts`, `NarrativeReportView` extracted. Error boundaries unified.
- **Accessibility AAA (#352).** `useFocusTrap` + `AccessibleDialog`, SortHeader aria, touch targets (44px min), chart aria-labels, aria-live regions.
- **UX polish + design tokens (#353).** Dead CSS cleanup, light-theme chart tokens, methodology text in collapsible `<details>`.
- **Product trust + shareability (#354).** `og:url`/`og:image` PageMeta, relative-time sync pills with stale warnings, AI report deep-link support, improved "Team not found" empty state.
- **Test coverage (#355).** `gnoloveTime.test.ts`, `gnoloveAnalytics.test.ts`, `gnoloveReportFilters.test.ts`, `TeamHub.test.tsx`.
- **Reliability foundation (#356).** Fixed `/health` endpoint handling, null-array Zod parse, backend-down banner.
- **Focus areas rework + repo badges + team report card + custom dates (#357).** Kill "Other" bucket (4 new topics: consensus, realms, frontend, testing), conventional-commit prefix matching, `gnolang/gno` "core" badge, team report card on hub pages, "Custom" date range with from/to pickers, new 480px mobile breakpoint.
- **Roster popover + team ordering (#358).** Clickable roster metric, case-insensitive login matching, Samouraiworld description update.
- **Topic classifier precision (#359).** 30+ new regex patterns reduce "Other" from 35% to 7.5%. Synced with gnolove backend `topics.yaml` (gnolove#225).
- **Mobile UX + team awards + team profiles (#360).** Dead burger menu hidden, `overflow-x: hidden` on `.gl-page`, 375px iPhone SE breakpoint. Data-driven award badges (Top Contributors, Top Reviewers, Most Efficient). Team logos (GitHub org avatars), websites, and verified Twitter handles on Teams page + team hub headers.

### gnolove backend (gnolove#224, #225)
- Samouraiworld description synced, `onbloc/gno-ibc` added to tracked repos.
- `topics.yaml` expanded with 30+ patterns matching the frontend classifier.

> Phase 7 (drop legacy + flag) shipped 36 hours later in #362 (see v6.3.1 above).

---

## v6.2.3 (Gnolove analytics rework — final 2 panels + Phase 6 canary)

> Last beats of the team-hub rework. Plan §2's analytics promise is now fully delivered: 5 of 5 panels rendering against real data, with end-to-end canary coverage. Only Phase 7 (drop the legacy stub + the `VITE_GNOLOVE_TEAM_HUB` flag) remains, and that's intentionally gated on a few days of clean prod uptime.

### Added
- **Cohort retention panel.** Per-month cohort × month-offset retention grid, sourced from a new gnolove endpoint `GET /contributors/cohorts` (samouraiworld/gnolove#223). Newest cohort at the top; intensity from the shared `--gl-color-heatmap-l0..l4` ramp; empty cells where offset > cohort age render transparent so "hasn't aged yet" looks different from "dropped to zero." Backend math: per-author `MIN(created_at)` over the PR table picks the cohort; 24-month lookback cap.
- **Cross-team collaboration matrix.** 8×8 (auto-grows with `teams.yaml`) review-count matrix from new gnolove endpoint `GET /team-collab?time=...`. Joins `reviews` → `pull_requests` → `users` twice to attribute each review to (authorTeam, reviewerTeam). Self-reviews and dependabot excluded; "outsider" buckets (reviews involving non-team contributors) surface as a footnote. Diagonal cells get a dashed outline so intra-team activity reads distinctly. Driven by the page period selector.
- **Phase 6 — Playwright canary.** New `e2e/gnolove-team-hub.spec.ts` exercises: team hub mounts on `gnoland1`, "Roster updated" chip in header, period tablist URL state, network chip honesty (hidden on `gnoland1`, present on `test12`), all 5 analytics panel titles in trailing-year mode, and the On-Chain Metrics tile is **not** present (catches accidental revert of the v6.2.2 cleanup).
- **Dev/CI flag parity.** New `.env.development` (repo root — `vite.config.ts` sets `envDir: '..'`) sets `VITE_GNOLOVE_TEAM_HUB=true` so `npm run dev` and CI Playwright runs mirror production (where the flag has been on since 2026-05-19). Devs who want the legacy stub override with `.env.local` (also at the repo root). `.env.example` updated with doc-only entries.

### Fixed
- **Phase 6 canary actually green in CI.** Three follow-up corrections shipped after #346 landed red on main:
  1. `.env.development` was at `frontend/` but Vite's `envDir: '..'` reads from the repo root, so the flag was never loaded in dev/CI — moved to repo root.
  2. The period-tablist canary clicked a tab named `/Weekly/i` that never existed; labels are `Last week` per `TEAM_HUB_PERIOD_LABELS` — regex fixed.
  3. The 5-panels canary asserted panel titles, but each panel `<h2>` is gated behind `{data && (...)}` — without backend reachability from the runner (CORS blocks `localhost:5173`), no panels mount. Test now soft-skips with a clear reason rather than failing; data-mode runs on memba.samourai.app remain authoritative.

### Internal
- New Zod schemas: `CohortRowSchema` / `CohortsResponseSchema` and `TeamCollabCellSchema` / `TeamCollabResponseSchema`.
- New API client functions: `getContributorCohorts()`, `getTeamCollab(period)`.
- New hooks: `useGnoloveCohorts()`, `useGnoloveTeamCollab(period)` — 5-min staleTime matching the backend ristretto cache.
- New CSS namespaces: `.gl-cohort-grid-*`, `.gl-collab-matrix-*` (both reuse the topic-heatmap intensity ramp). `.gl-panel-footnote` utility class for the outsider-reviews line.

### gnolove backend (samouraiworld/gnolove#223)
- Two new aggregation endpoints — no new tables, no migrations, no new ingestion. `Review.AuthorID` + `Review.PullRequestID` was already populated by `syncPRs()` (see `server/sync/sync.go:263`); the new endpoints just aggregate from there + the PR `created_at` index.

### Tests
- 1843/1843 vitest unchanged.
- New Playwright canary spec covers the team hub + all 5 analytics panels.
- gnolove backend: full Go suite still green; new `handler/contributor/cohorts_test.go` + `handler/teams/collab_test.go` cover the cohort math, the dependabot/self-review exclusions, the outsider buckets, and the cache-hit behavior.

### Pending
- **Phase 7** — drop `GnoloveTeamProfileLegacy` + the `VITE_GNOLOVE_TEAM_HUB` flag. Gated on 3+ days of clean hub uptime (so don't open before 2026-05-23). Small cleanup, not a feature.

Handoff: [`docs/reports/handoff-team-hub-2026-05-20.md`](docs/reports/handoff-team-hub-2026-05-20.md).

---

## Unreleased — v6.2.2 (Gnolove audit fixes + Analytics period URL + 3 of 5 plan §2 panels)

Shipped 2026-05-19 via memba#344. See plan §4.1 for the full breakdown. Highlights:
- **3 of 5 plan §2 analytics panels** — PR cycle-time histogram, topic activity heatmap (16 topics × 12 months via the live `/topics` taxonomy), repo health matrix (traffic-light cells for PRs/wk, median cycle, open backlog, last activity).
- **`/gnolove` audit fixes (P0+P1)** — On-Chain Metrics tile removed (plan §2), `GnoloveTeams` slimmed to the index link grid plan §2 asked for, Score Factors badge folded into a `<details>` to hit the 5-section cap, "Last sync" → "Roster updated" pill (honesty), `TeamHubMetricsGrid` + `TeamHubActiveReposCard` distinguish "data unavailable" from "legitimately quiet period" instead of silently rendering 0s, auto-degrade banner above the legacy stub (plan §3 R-4), dual-threshold % surfaced inline on Primary/Secondary repo rows, AI report `?aiReport=<id>#<project>` deep-link with auto-expand + scroll + reduced-motion-safe highlight flash.
- **Period selector consistency** — Home time-filter migrated to `role="tablist"`; Analytics gains a tablist + URL state (`?time=`).

---

## Unreleased — v6.2.1 (Team-hub UX polish + Phase-7 a11y)

Shipped 2026-05-19 via memba#343. Highlights:
- Period selector → `role="tablist"` matching the `GnoloveReport` pattern. `aria-current`/`aria-selected` on the active period.
- Skeleton fidelity — each of the four loading cards renders a card-shaped placeholder instead of the generic 3-line stack. `aria-busy="true"` on the card, `aria-hidden="true"` on the skeleton DOM.
- `aria-live="polite"` regions on metrics, active repos, focus pills, recent activity so period changes announce.
- New `--gl-font-mono` token; 84 hardcoded `JetBrains Mono` declarations consolidated to `var()` references.
- `@media (max-width: 768px)` block for `.gl-thub-*` — header stacks, metrics grid drops to 2 cols, paddings tighten.
- Reduced-motion respect extended to team-hub interactives (cards, pills, repo rows, AI toggle).

---

## Unreleased — v6.2.0 (Gnolove Team Hub Rework)

> Makes `/:network/gnolove/teams/:teamName` the section's primary noun — team composition + active repos + scoped metrics + Focus Areas pills + embedded AI reports. Plan: [`docs/planning/archive/v6.3-gnolove/GNOLOVE_REWORK_TEAM_HUB_IMPLEMENTATION_PLAN.md`](docs/planning/archive/v6.3-gnolove/GNOLOVE_REWORK_TEAM_HUB_IMPLEMENTATION_PLAN.md). Live in production behind `VITE_GNOLOVE_TEAM_HUB`, flipped on Netlify 2026-05-19.

### Added
- **Phase 0 (#337)** — `jsPDF` lazy import (~135 KB gz off first paint); `useGnoloveYearReport()` exported as the shared base query so derived hooks reuse the same cache; `SectionErrorBoundary` extracted; TEAMS uniqueness invariants locked in vitest; design-system token additions for PR-state + Recharts palette + heatmap ramp; MSW + fast-check + `@axe-core/playwright` added as dev deps.
- **Phase 3 (#338)** — `useGnoloveTeams()` seed + fetched-union hook: build-time `TEAMS` constant becomes the seed; backend `GET /teams` replaces it once the network resolves. `KNOWN_TEAMS` becomes async-aware; localStorage cache key bumped `v1 → v2`.
- **Phase 4 (#339)** — Team Hub MVP behind `VITE_GNOLOVE_TEAM_HUB`. Six cards under `components/gnolove/teams/`: `TeamHubHeader` (name + colour stripe + period selector + "Last sync" pill + "Data: mainnet" chip on `test12`), `TeamHubMetricsGrid`, `TeamHubActiveReposCard` (dual-threshold "Primary" / "Also contributes to" rows), `TeamHubFocusAreasCard` (5 pills), `TeamHubRecentActivityCard`, `TeamHubAIReportsCard`. `useTeamProfileUrlState` URL-state codec; `lib/gnolovePeriod.ts` extraction; per-card `CardErrorBoundary`; `useGnoloveBackendHealth()` auto-degrades to `GnoloveTeamProfileLegacy` after 2× HEAD failure in 30s.
- **Phase 5 (#340)** — AI report v2 polish. Shared `<AIReportCard>` backs both the standalone page and the team-hub embed. Short summary visible by default; "Read Detailed Report" toggle expands the long form inline on desktop, opens as a bottom-sheet on mobile (<768px). `?id=` → `?aiReport=` URL namespace migration with back-compat. Empty-string-safe coalescing (`||`, not `??`) for the additive Zod migration on `summary_short` / `summary_long`.
- **Phase 2c (#342, paired with gnolove#222)** — Focus Areas taxonomy moves server-side. `gnolove/server/config/topics.yaml` (16 topics, ported verbatim from the legacy TS regex bag) is now the source of truth, exposed via `GET /topics`. Memba consumes via `useGnoloveTopics()` seed-union (same shape as `useGnoloveTeams`); `computeFocusAreas(signals, rules?)` accepts caller rules with the build-time copy as default. `FocusTopic` widened from a literal union to `string` since the backend now owns the taxonomy. `compileBackendTopic` drops invalid regexes with a warning rather than crashing the card.

### Changed
- The Team Hub auto-degrades to the legacy stub if the gnolove backend reports unhealthy — no Netlify redeploy required to mitigate a backend hiccup.

### Operator decisions logged
- **Q-1** Curated ~50 tracked repos (not naive ~120). **Q-2** Dual-threshold "active repo" rule (>2% of team's PRs AND >5% of repo's PRs → Primary; below → "Also contributes to"). **Q-3** Both AI summaries visible inline; toggle labelled **"Read Detailed Report"**. **Q-4** Client-side AI report team filter. **Q-5** Focus Areas pills v1 (matrix is v1.5 behind a sub-flag). **Q-6** 24h EU-business Lours SLA for roster changes; emergency client-side seed-edit fallback. **Q-7** No staging; rollout = Netlify Deploy Previews + 24h production canary. Full text in plan §6.

### Tests
- Memba: 1838/1838 vitest passing (started this version at 1759). New: 23 around `useGnoloveTopics` + Focus Areas refactor; 19 around `useGnoloveTeams`; full coverage of seed-union loading / success / null / empty-roster branches; per-card error boundary tests.
- gnolove backend: full Go suite green; `TestLoadRealConfigFile` smoke tests both `teams.yaml` and `topics.yaml` against the real checked-in YAML so a bad commit fails CI.

### Not in this version (intentionally)
- **Phase 2b** — curated `~50-repo` expansion in `infra_gnolove` (deferred; revisit when Mistral context-budget pressure justifies).
- **Phase 5.5** — CORS glob for `*.netlify.app` previews (dropped 2026-05-19: operator opted for prod-only testing).
- **Plan-original Phase 6** — Analytics rework (cycle-time histogram, cohort retention, repo health matrix, topic-time heatmap, cross-team collab matrix). Deferred; operator redefined Phase 6 as a 1-day Playwright canary instead.
- **Plan-original Phase 7** — UX polish + a11y (empty states, skeleton fidelity, tabs pattern consistency, focus management on dropdowns, motion gating, `var(--font-mono)` consolidation). Being audited 2026-05-19 as candidate work for a v6.2.x patch release.

### Internal
- New components: `components/gnolove/teams/` (TeamHub + 6 cards + `CardErrorBoundary`).
- New hooks: `useGnoloveTeams`, `useGnoloveTeam`, `useGnoloveTeamActiveRepos`, `useGnoloveTeamStats`, `useGnoloveTopics`, `useGnoloveBackendHealth`, `useTeamProfileUrlState`.
- New API client: `getTeams`, `getTeam`, `getTeamActiveRepos`, `getTeamStats`, `getTopics`.
- New Zod schemas: `BackendTeamSchema`, `TeamsResponseSchema`, `TeamResponseSchema`, `ActiveReposResponseSchema`, `TeamStatsResponseSchema`, `BackendTopicSchema`, `TopicsResponseSchema`.
- gnolove backend: new packages `server/teams`, `server/topics`, `server/handler/teams`, `server/handler/topics`. New endpoints: `GET /teams`, `GET /teams/:slug`, `GET /teams/:slug/active-repos`, `GET /teams/:slug/team-stats`, `GET /topics`. Two new env vars: `TEAMS_CONFIG_PATH` (default `config/teams.yaml`), `TOPICS_CONFIG_PATH` (default `config/topics.yaml`).

Handoffs: [`docs/reports/handoff-team-hub-2026-05-18.md`](docs/reports/handoff-team-hub-2026-05-18.md), [`docs/reports/handoff-team-hub-2026-05-19.md`](docs/reports/handoff-team-hub-2026-05-19.md).

---

## Unreleased — v6.1.0 (Gnolove shareable URLs + section UX hardening)

### Added
- **Gnolove — shareable report URLs.** Every filter on `/:network/gnolove/report`
  (period, period offset, status tab, team, repository set, view mode) now
  serializes to URL query params. Absolute period keys (ISO-8601
  `at=2026-W18` / `2026-05` / `2026`) so links stay valid forever — a Friday
  link still shows the same week on Monday. Same treatment for
  `/gnolove` (Home scoreboard: timeFilter / sort / excludedTeams /
  selectedRepos / page) and `/gnolove/reports` (AI archive: `?id=` deep-link
  with auto-scroll + highlight flash). `Copy link` button on the Report
  reconstructs the URL from validated state (Web Share API fallback on mobile).
- **Per-page contextual `document.title`** + `og:title` / `twitter:title` via
  a new `<PageMeta>` component (race-safe cleanup, no react-helmet).
- **Stale-repo / stale-team warning banners** on the Report when a shared
  URL pins a repo or team that no longer exists.
- **Smarter empty states**: branches per reason (no_data / team / repo /
  team_and_repo / filter) with scoped "Clear that one filter" buttons.

### Fixed
- **BUG-1**: all internal gnolove `<Link to="…">` use `useNetworkPath()`;
  SubNav + 12 link sites no longer detour through `LegacyRedirect` (extra
  render + URL flicker).
- **BUG-2**: Report no longer silently empties when the default repo
  (`gnolang/gno`) is missing from the backend response — a dismissible
  warning banner appears.
- **BUG-3**: Report "Highlights" (top 5 merged PRs) now sorts by `mergedAt`
  descending. Previously sorted by `title.length` (a meaningless proxy).
- **BUG-4**: PR status badge derives from PR data (`statusFor()`), not from
  the active tab. Blocked PRs now correctly show "Blocked" on the "All" tab.
- **BUG-5**: Switching period preserves time-window context. April week 18
  (which ends 2026-05-03) → Monthly now lands on **May**, not the current
  month. `all_time → weekly` no longer teleports to 1980.
- **BUG-6**: Report MD-export footer ID matches the report's period
  (was always week-ID regardless). Footer also embeds a "Filter URL" share
  link with `view=table` stripped.
- **UX-1**: `aria-current` on active period/status tabs; `aria-pressed` on
  view toggle; `aria-haspopup="listbox"` + `aria-expanded` on the repo
  multi-select; `role="tablist"` on tab groups.

### Internal
- New `lib/gnoloveReportUrl.ts` + `lib/gnoloveHomeUrl.ts` URL-state codecs
  with Zod validation, year-range cap, repos size cap, charset-restricted
  team allowlist, rate-limited Sentry breadcrumb on parse fallback.
- New `hooks/gnolove/useReportUrlState` + `useHomeUrlState` hooks with
  push/replace history strategy (push on coarse axes; replace only on
  `view` toggle).
- New `components/gnolove/PageMeta` (~50 LOC, race-safe `document.title`).
- `frontend/package.json` bumped `4.0.0 → 4.1.0` so Sentry release name is
  `memba@4.1.0`.
- Tests: 1,759 vitest (1,659 baseline + 100 new) + 13 Playwright chromium
  specs (3 new for URL-state behavior).

Plan: [`docs/planning/archive/v6.1-shareable-urls/GNOLOVE_SHAREABLE_REPORT_URLS_PLAN.md`](docs/planning/archive/v6.1-shareable-urls/GNOLOVE_SHAREABLE_REPORT_URLS_PLAN.md) (Rev1, ~1,750 lines).
Expert review (6 panels, immutable audit trail):
[`docs/planning/archive/v6.1-shareable-urls/GNOLOVE_SHAREABLE_REPORT_URLS_EXPERT_REVIEW.md`](docs/planning/archive/v6.1-shareable-urls/GNOLOVE_SHAREABLE_REPORT_URLS_EXPERT_REVIEW.md).

---

## Unreleased — post-v6.0.3 patches (Phase 0 wind-down)

- **#333** `fix(deploy)`: Sentry source-map assertion was a false negative (the
  Vite plugin deletes maps after upload by design) — replaced with a token-presence
  log. Fly → GHCR mirror jq query corrected (schema is
  `Registry/Repository/Tag`, not `.Ref`). After this, the GHCR mirror image
  `ghcr.io/samouraiworld/memba-backend:<sha>` is produced on every backend deploy.
- **#314** `fix(ux)`: improve error messages + execute button theme token.
- **#329** `chore`: rename `MikaelVallenet` → `mvallenet` in the gnolove
  contributors constant (matches the actual GitHub login casing).
- **#330** `docs(planning)`: v7.1 implementation plan + two expert review trails +
  PR triage runbook (5 markdown files under `docs/planning/`).
- **#334** `docs(reports)`: Phase 0 signoff record at
  `docs/reports/archive/v7.1-phase0-signoff.md`.

Plan reference: `docs/planning/MEMBA_V7_1_IMPLEMENTATION_PLAN.md` §4.

## v6.0.3 (Phase 0b of v7.1) — Frontend deps, dependency policy, dependabot pause, OWASP regression suite

### Security
- **`@clerk/clerk-react`** bumped `^5.61.4` → **`^5.61.6`** (closes
  `GHSA-vqx2-fgx2-5wq9` + `GHSA-w24r-5266-9c3c`). Memba does not call any
  of the affected APIs (`has()`, `auth.protect()`, `createRouteMatcher`,
  billing, reverification, orgs) — see `docs/DEPENDENCY_POLICY.md` §7 for
  the evidence.
- **`@clerk/themes`** bumped `^2.4.57` → **`^2.4.60`** (peer of clerk-react).
- **`package.json` `overrides`**: `@clerk/shared` pinned to **`^3.47.5`** so
  the transitive cannot drag in a vulnerable copy.
- **`dompurify`** added as a **direct dep** at **`^3.4.2`** + `overrides`
  entry to coerce the `jspdf` transitive. Closes
  `GHSA-39q2-94rc-95cp`, `GHSA-h7mw-gpvr-xq4m`, `GHSA-crv5-9vww-q3g8`,
  `GHSA-v9jr-rg53-9pgp`. Memba's 3 sanitize call sites all use default
  config — not directly exploitable by the 4 CVEs.

### Folded patch bumps (10 dependabot PRs closed at merge)
- `@sentry/react` ^10.47.0 → ^10.49.0 (PR #315)
- `@tanstack/query-sync-storage-persister` ^5.99.0 → ^5.99.2 (PR #317)
- `@tanstack/react-query-persist-client` ^5.99.0 → ^5.99.2 (PR #319)
- `@tanstack/react-query` ^5.99.0 → ^5.99.2 (PR #327)
- `typescript-eslint` ^8.58.0 → ^8.59.0 (PR #322)
- `typescript` ~6.0.2 → ~6.0.3 (PR #326)
- `connectrpc.com/connect` v1.19.1 → v1.19.2 (PR #316)
- `github.com/cosmos/cosmos-sdk` v0.54.0 → v0.54.2 (PR #318; `internal/auth`
  test suite ran clean)
- `modernc.org/sqlite` v1.48.2 → v1.50.0 (PR #328)

### Tests
- New `frontend/src/lib/__tests__/sanitize-regression.test.ts` — 30 OWASP-style
  XSS vectors run against the production `DOMPurify.sanitize(html)` call
  shape (the same shape used at `NFTGallery.tsx:489`,
  `RealmDetailDrawer.tsx:164`, `SourceCodeView.tsx:116`). Locks the
  dompurify ≥ 3.4.2 baseline. Includes a meta-assertion that the helper
  passes no options (any future addition of `ADD_TAGS`, `RETURN_DOM`,
  `CUSTOM_ELEMENT_HANDLING`, or `SAFE_FOR_TEMPLATES` re-opens the closed
  CVE class and fails the test).

### Policy / process
- **New `docs/DEPENDENCY_POLICY.md`** — cadence, SLA (CRITICAL 24h /
  HIGH 5 BD / MODERATE 30d / LOW quarterly), responsibility matrix, group
  + auto-merge rules, Memba-specific exploitability evidence, allowlist
  procedure with 14-day expiry, escalation path, reviewer checklist.
- **New `.github/workflows/dependency-review.yml`** —
  `actions/dependency-review-action@v4` gates every PR; fails on severity
  ≥ HIGH; license allowlist (MIT / Apache-2.0 / BSD-2/3-Clause / ISC /
  MPL-2.0 / 0BSD / Unlicense / CC0-1.0).
- **`.github/dependabot.yml`** rewritten — grouping (tanstack, sentry,
  clerk, eslint, dev-deps, cosmos, connectrpc), `ignore: semver-major`,
  added `github-actions` ecosystem, `open-pull-requests-limit: 0`
  (**paused** for the v7.1 program; restored in Phase 6).

### Deferred (tracker)
- `eslint-plugin-react-hooks` stays at `~7.0.1`. The 7.1.x line adds
  `react-hooks/set-state-in-effect` which flags 60 patterns Phase 3
  React Query migration will eliminate. PR #320 closed; re-bump after
  Phase 3.
- `eslint` 10 (PR #324 closed; v7.2 spike).
- `vite` 8 (PR #325 closed; v7.2 spike).
- Clerk patch PR #323 closed (superseded — we jumped to 5.61.6 in this PR).

## v6.0.2 (Phase 0a of v7.1) — CI unblock, AUTH-CHAINID-01, rollback hardening

### Security
- **MEMBA-2026-001 / AUTH-CHAINID-01**: ADR-036 sign document now embeds the
  real `chain_id` instead of `""`. Auth tokens carry the chain they were issued
  for; cross-chain token replay is rejected. Includes a 24h legacy grace window
  for pre-fix clients. See `docs/advisories/MEMBA-2026-001.md` for the full
  write-up.

### CI / infrastructure
- Bumped Go toolchain to **1.25.10** across `go.mod`, `ci.yml`,
  `deploy-backend.yml`, and `backend/Dockerfile` (pinned `golang:1.25.10-alpine`).
  Closes `GO-2026-4918`, `GO-2026-4971`, `GO-2026-4980`, `GO-2026-4982`.
- Pinned `govulncheck` to `v1.3.0` in every workflow site (no more `@latest`).
- `security.yml` now uses `go-version-file: backend/go.mod` (was stale at
  `1.23`); dropped the duplicate `backend-audit` job that conflicted with
  `ci.yml` + `govulncheck.yml`.
- `deploy-frontend.yml`: removed `|| true` from `npm audit` (silent failure
  forbidden) and switched the production audit to `--omit=dev`.
- `deploy-frontend.yml`: wired `SENTRY_AUTH_TOKEN` into the build env so
  source maps actually upload, plus an explicit guard that fails the job if
  no `*.js.map` files were produced.
- `npm ci --ignore-scripts` on the Netlify build path (supply-chain defense).
- Frontend `Dockerfile`: default `VITE_GNO_CHAIN_ID` bumped from the stale
  `test11` to `test12`.

### Rollback / deploy hardening
- `fly.toml` now declares `[deploy] strategy = "rolling"` with
  `wait_timeout = "5m"` — bluegreen is incompatible with this app (volume +
  single-machine). See `docs/OPS_RUNBOOK.md` §4.
- Both deploy workflows now use `cancel-in-progress: false` so concurrent
  deploys **queue** instead of cancelling mid-traffic-flip.
- `deploy-backend.yml` now mirrors every successful Fly deploy to GHCR
  (`ghcr.io/samouraiworld/memba-backend:<git-describe>`) as a long-lived
  rollback artifact (Fly registry retention is undocumented).

### Headers
- Added `Strict-Transport-Security: max-age=63072000; includeSubDomains; preload`
  to `netlify.toml`.

### Docs
- New `docs/advisories/MEMBA-2026-001.md`.
- New `docs/comms/v7.1-token-rotation.md` (user-facing banner + Discord copy).
- New `docs/comms/v7.1-adena-disclosure.md` (coordinated disclosure draft).
- New `docs/OPS_RUNBOOK.md` (rollback playbooks, recurring tasks, SLO).

## v6.0.0 (2026-04-16) — Security Hardening, AVL Migration & Accessibility

### Security (10 fixes)
- **AUTH-01**: Pubkey-bound challenges prevent zero-click account takeover
- **SEC-01**: Removed unauthenticated `/api/eval` endpoint
- **SEC-02/03**: Auth required on IPFS upload and AI analyst endpoints
- **SEC-04**: Removed CORS wildcard for Netlify deploy previews
- **SEC-06**: Rate limiting now uses `Fly-Client-IP` (spoofing-proof)
- **SEC-NEW-01**: Fixed JSON injection in ABCI query construction
- **SEC-NEW-03**: Added 1MB body size limit to ConnectRPC handler
- **SEC-NEW-04**: Removed user-controllable LLM prompts (prompt injection)
- **SEC-05**: NFTGallery XSS fix (DOMPurify after markdown conversion)

### Gno Templates
- **GNO-NEW-01**: Unified AVL import paths (`p/demo/avl` → `p/nt/avl/v0`) across all templates
- **GNO-01**: Migrated daoTemplate from slices to AVL trees (O(n) → O(log n) lookups)
- **GNO-02**: Added `Render("page:N")` pagination to agent_registry, escrow, and daoTemplate
- **DEFI-01**: Fixed escrow dispute timeout — now refunds CLIENT (was releasing to freelancer)

### UX & Accessibility
- **UX-01**: Global `:focus-visible` styles for keyboard navigation (WCAG 2.1 AA)
- **UX-02**: Added 320px breakpoint with overflow guards
- **UX-04**: Vote confirmation dialog before irreversible on-chain votes
- **ARCH-07**: Replaced hardcoded hex colors with theme tokens in 3 files

### Infrastructure
- `min_machines_running = 1` (prevents cold start DoS)
- Memory: 256MB → 512MB
- ED25519_SEED startup guard (fails if unset in production)
- `npm test` added to deploy-frontend CI gate
- Coverage reporting (backend + frontend) with artifact upload
- Bundle size budget enforcement (main chunk < 600KB)
- Gno lint now fails CI (removed `|| true`)

### Docs
- `docs/planning/archive/v6/MEMBA_V6_IMPLEMENTATION_PLAN.md` — 32-expert audit, 108 issues catalogued
- `docs/SECRETS_ROTATION.md` — rotation procedures for all credentials
- `docs/PROGRESSIVE_DECENTRALIZATION.md` — roadmap for reducing centralization

## Version History

| Version Range | File | Period |
|---------------|------|--------|
| **v4.0** | [changelogs/v4.0.md](changelogs/v4.0.md) | 2026-04-08 |
| **v3.x** (v3.1–v3.2) | [changelogs/v3.x.md](changelogs/v3.x.md) | 2026-04-04 — 2026-04-06 |
| **v2.14–v2.29** | [changelogs/v2.14-v2.29.md](changelogs/v2.14-v2.29.md) | 2026-03-17 — 2026-04-02 |
| **v1.0–v2.13** | [changelogs/v1.0-v2.13.md](changelogs/v1.0-v2.13.md) | Pre-2026-03-17 |
