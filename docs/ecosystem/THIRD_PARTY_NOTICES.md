# Third-Party Notices — Ecosystem Architecture Maps

## Archify

- **Project:** Archify (`https://github.com/tt-a1i/archify`)
- **Pinned Version:** `v3.3.5` (commit `3383334ae2d443457af080e4f611e94c26cf12a6`)
- **License:** Apache License 2.0 (`https://www.apache.org/licenses/LICENSE-2.0`)
- **Usage:** Typed architecture diagram schema (`*.architecture.json`), Semantic Lens, and Reach/Focus interaction conventions used by `scripts/build-ecosystem-map.mjs` to generate self-contained interactive ecosystem maps for Memba OS.

## Public Source Snapshots

All repository metadata, upgrade history, and deployed realm references in `docs/ecosystem/sources.snapshot.json` are sourced exclusively from public repositories:

- `gnolang/gno` (`master` commit `9f71d6e745`, release candidate `v1.9.0-rc.2` commit `fc88fda087`) — Gno Language & gno.land Monorepo
- `samouraiworld/gnolove` (`main` commit `566da75`, `server/config/repositories.yaml`) — Public Gno Ecosystem Dev Report Allowlist (60 public repositories)
- `samouraiworld/memba` (`realm-versions.json` and `docs/design/professional-mainnet-2026-09/ECOSYSTEM-SOURCES.md`) — Verified Mainnet Realms and Editorial Directory

Private repositories are excluded by positive allowlist filtering prior to ingestion.
