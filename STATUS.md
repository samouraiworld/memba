# Memba — current status

This file is the single place that says what is live, what is pending and what is decided.
README, ROADMAP and the dated plans are background; when they disagree with this file, this file wins.
Update it in the same PR as any change to what runs in production, a feature flag, a deployed realm or a decision below.

**Last verified: 2026-12-29** (source, Gno repository pins and live RPC network heights). The Netlify and Fly production deployments below were last verified on 2026-12-15 and have not been rechecked since then.

## Source and last verified deployments

| Surface | Version | How to check |
|---|---|---|
| Source (`main`) | `c83b0790b` | `git log -1 origin/main` |
| Frontend (Netlify, [memba.club](https://memba.club)) | `9c007ec66` (2026-12-15) | `https://memba.club/build-info.json` → `commit` |
| Backend (Fly `cdg`, `v353`) | `3d94f58`, Go 1.26.12 (2026-12-15) | `GET https://memba-backend.fly.dev/health` → `version`, `go_version` |
| gno SDK, `gnokey` and CI | Repository pin `v1.10.0` (`0b32dcfaf72d7bd000599e5d4461e1c4c082ccde`) for the backend, Docker image and both template CI lanes (#1744). Deployment unverified. | `backend/go.mod`, `backend/Dockerfile`, `.github/workflows/gno-test.yml` |
| Latest release tag | `v7.8.0` (2026-10-08; next tag pending founder sign-off) | `git tag --sort=-creatordate` |

Frontend merges deploy through Netlify. Backend merges build the image (GHCR) through `.github/workflows/deploy-backend.yml`, and Fly deploys only when that workflow is run by hand with the image digest (#1723).

## Shipped on main

- **Usage** (#1705, #1722) shows chain and realm activity from gnomonitoring at `/:network/usage` and `/os/usage`, with a realm detail drawer and time series.
- **Self-hosted backend** (#1721, #1724, #1733, #1734) adds production checks before DB init, Compose and nginx files, and volume and restore scripts in `deploy/selfhost/`. The frontend allows `api.memba.club` alongside Fly (#1725). A production cutover has not been verified.
- **Multisig** (#1735) restores review and signing of canonical `/vm.m_call` contract calls.
- **The Validators app** (#1736) reads block hashes from `block_meta.block_id.hash`, restoring recent signatures and incremental polling.
- **Private Notes** (#1737) updates the bundle checks for the lazy private chunk and tests both flag settings in CI.
- **Gno `v1.10.0` alignment** (#1744) updates `backend/go.mod`, `backend/Dockerfile` (`gnokey@v1.10.0`) and both template CI lanes (`0b32dcfaf7`).

## Networks

- **gno.land mainnet (`gnoland-1`)** — the default network resumed on `v1.10.0` after the halt at block `2546700` on 2026-12-26. `crypto/bls12381` remains active. Reads go to `rpc.gno.land` first and fail over to the Samourai node (`rpc.mainnet.samourai.live`) when a node is down, behind, or refuses a query (#1690).
- **Onyx (`onyx-1`)** — the testnet runs `v1.10.0-rc.1`, built from the same commit as `v1.10.0`. It hosts rehearsals and features such as private notes before mainnet rollout.
- **Live RPC checks on 2026-12-29** — `rpc.gno.land/status` returned height `2626805` for mainnet and `rpc.onyx.testnets.gno.land/status` returned `2207582` for Onyx.
- Older testnets (test12, test13, topaz, sapphire, pearl) are retired.

## Backup & recovery posture

- **SQLite + Litestream S3 replica** (`backend/start.sh` atomic restore guard, #1711): corrupt DB files are quarantined, restored replicas must pass `PRAGMA integrity_check` and the 4-table core schema check before atomic promotion, and `LITESTREAM_MANAGED=1` keeps WAL checkpoint ownership on Litestream.
- **First isolated restore drill (2026-12-15)**: passed against the live S3 replica (`generation 200ea86a6b93f948`, read-only into `/tmp`, no prod restart) with measured **RPO <= 12 s**, measured **restore duration = 216 s** (3 min 36 s), and estimated time to serving **~220 s** (within `fly.toml` `wait_timeout = 5m`). See `docs/OPS_RUNBOOK.md` §4.7.
- **Security posture (2026-12-15)**: 0 High/Critical Dependabot alerts on `main` (3 Moderate remaining after #1704, #1711, #1709); `govulncheck ./...` = 0 vulnerabilities on Go `1.26.12`.

## Feature flags held off in production

The production build fails if any of these resolves to `"true"` (`frontend/src/lib/safeFlags.ts`):

| Flag | Why it is held |
|---|---|
| `VITE_ENABLE_NOTES_ENCRYPTED`, `VITE_ENABLE_NOTES_VAULT_REVEAL` | Private notes run only on Onyx until reviewed for mainnet (#1643). |
| `VITE_ENABLE_TREASURY_SPEND` | Treasury spending waits for the governance work below. |
| `VITE_ENABLE_AGENT_CREDITS` | Not released. |
| `VITE_ENABLE_EVM` | EVM work is frozen (see Decisions). |

## Deployed realms

`realm-versions.json` lists the mainnet realms and their versions. It was last verified on 2026-09-23; realms deployed since then (`memba_gov`, `validator_scores`) still need their entries re-checked against the chain.

## Upstream changes tracked (v1.10.0)

| Change | Mainnet status | Memba status |
|---|---|---|
| Canonical tx encoding & exact-K multisig signatures (gnolang/gno#6406, #6399) | Live on `gnoland-1` | Backend multisig and deployment scripts aligned in #1713. The SDK and `gnokey` now target `v1.10.0` (#1744). |
| `auth:p:frozen_addrs` errors (#6520), multisig cap #6602 vs 7-key product cap, `#6208` builtin/cur guard | Live on `gnoland-1` | Shipped in #1713 (`agentTemplate.ts`) and #1712 (`errorMessages.ts`, `identity_test.go`, `v190Compat.test.ts`). |
| Nodes refusing code-running queries (`rpc.allow_code_execution`, gnolang/gno#6413) & stale RPCs | Per node operator | Reads fail over to the live node (#1674, #1690). |

## Work in progress

- **Ecosystem Architecture app (`/os/ecosystem`)**: draft PR #1710 (Archify SHA-pinned snapshot + Aqua Glass canvas + in-canvas verified on-chain community dApps), awaiting CSP alignment with #1669.
- **Managed Validator (VaaS) UI preview (`/os/validators/deploy`)**: draft PR #1714 (mock-only 4-step preview, separate from active validator monitoring at `/os/validators`); architecture in RFC M4-a (Scaleway `fr-par` + `gnokms`).
- **Auth migration (Clerk → Keycloak) & Adena OIDC**: #1669 + RFC M3-b (held for full multi-family security review).
- **Private notes (#1643)**: up to date, held for Onyx Adena `v1.24.1` verification and full crypto review.
- **Optional accounts (#1562)**: draft.

## Decisions

| Date | Decision |
|---|---|
| 2026-12-29 | **Align the SDK, Docker `gnokey` and both template CI lanes on Gno `v1.10.0`** (`0b32dcfaf7`, #1744). Mainnet and Onyx share the same commit. This supersedes the SDK-only bump in #1738. |
| 2026-12-15 | **Gno `v1.9.0` cutover**. Both `onyx-1` (halt `1861500`, verified `1861503`) and `gnoland-1` (halt `2300800`, verified `2300803`) resumed on `fc88fda087`. Memba aligned the backend, `gnokey` and CI template gates with that release (#1713, #1712). |
| 2026-12-15 | **Managed Validator route separation**: `/os/validators` stays dedicated to active validator monitoring; VaaS deployment lives at `/os/validators/deploy` (#1714). |
| 2026-12-14 | **Fly.io → Scaleway `fr-par` migration planned** (RFC M5-a): single-writer SQLite + Litestream on Scaleway Object Storage when scheduled post-Wave 1. |
| 2026-11-13 | **EVM frozen.** Code stays behind `VITE_ENABLE_EVM`; PRs #1517, #1518 and #1529 are parked as drafts until a review in March 2027. The daily EVM contracts check is removed (#1672). |
| 2026-11-13 | **RPC:** `rpc.gno.land` stays the primary node, with failover to the Samourai node. |
| 2026-11-13 | **Next product stream: governance** — treasury split, DAO proposals, app transfers and publisher rotation. |
