# Memba — Architecture

> System overview for the classic application and Memba OS public beta. The component inventory below documents architecture; feature availability is governed by build flags and the active network's realm checks.

The classic site is [memba.samourai.app](https://memba.samourai.app). The separate [memba.club](https://memba.club) build enables the OS desktop at `/os`; its windows reuse classic pages where no native app exists. `App.tsx` lazily imports the OS root when `VITE_MEMBA_OS` is on. `osBuildGate.ts` also requires the beta-site marker for enforced builds, and the flag-off artifact check protects the classic build. Each site's `build-info.json` reports its current deployed version and commit. See the [status table](../README.md) before treating a component below as a live mainnet feature.

## System Overview

```
┌──────────────────────────────────────────────────────────────────┐
│                          Client Layer                            │
│                                                                  │
│   ┌─────────────────────┐    ┌──────────────────────────────┐   │
│   │   Adena Extension   │◄──►│   Vite SPA (Netlify)         │   │
│   │   (wallet/signing)  │    │   classic or OS beta build   │   │
│   └─────────────────────┘    └──────────┬───────────────────┘   │
└─────────────────────────────────────────┼────────────────────────┘
                                          │ ConnectRPC (HTTPS)
┌─────────────────────────────────────────┼────────────────────────┐
│                       Service Layer     │                        │
│                                         ▼                        │
│   ┌──────────────────────────────────────────────────────────┐   │
│   │              Go Backend (Fly.io)                         │   │
│   │                                                          │   │
│   │   ┌──────────┐ ┌──────────────┐ ┌───────────────────┐   │   │
│   │   │   Auth   │ │  Multisig    │ │  Transactions     │   │   │
│   │   │ ed25519  │ │  CRUD        │ │  Propose/Sign/    │   │   │
│   │   │ ADR-036  │ │  3 RPCs      │ │  Complete (4 RPCs)│   │   │
│   │   └──────────┘ └──────────────┘ └───────────────────┘   │   │
│   │                        │                                 │   │
│   │                  ┌─────▼─────┐                           │   │
│   │                  │  SQLite   │                           │   │
│   │                  │  WAL mode │                           │   │
│   │                  └───────────┘                           │   │
│   └──────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────┘
                                                    │
┌───────────────────────────────────────────────────┼──────────────┐
│                     Blockchain Layer              │              │
│                                                   ▼              │
│   ┌──────────────────────────────────────────────────────────┐   │
│   │                Gno Chain (multi-network)                    │   │
│   │   ABCI queries • TX broadcast • Bank balances            │   │
│   └──────────────────────────────────────────────────────────┘   │
└──────────────────────────────────────────────────────────────────┘
```

## Components

| Component | Tech | Responsibility |
|-----------|------|---------------|
| **Frontend** | React + Vite + Vanilla CSS + Kodera design system | UI, wallet integration, tx assembly |
| **Backend** | Go + ConnectRPC | Auth, multisig coordination, tx management |
| **Database** | SQLite (WAL mode, FK enabled) | Multisigs, members, transactions, signatures |
| **Wallet** | Adena (window.adena) | Key management, signing |
| **Chain** | Gno — gno.land mainnet (`gnoland-1`) is the only offered network; Pearl and Sapphire are retired | Account state, tx broadcast, balance queries |

## Backend Packages

| Package | Files | Responsibility |
|---------|-------|---------------|
| `cmd/memba` | `main.go` | Server entry, CORS (`connectrpc.com/cors`), rate limiter, graceful shutdown |
| `internal/auth` | `crypto.go`, `crypto_test.go` | Challenge/token lifecycle, ADR-036, secp256k1 |
| `internal/service` | `service.go`, `auth_rpc.go`, `multisig_rpc.go`, `tx_rpc.go`, `profile_rpc.go`, `github_oauth.go`, `quest_rpc.go`, `team_rpc.go`, `render_proxy.go` | Core struct + 20 RPC handlers + GitHub OAuth (CSRF-protected) |
| `internal/db` | `db.go`, `migrations/` (001-004) | SQLite connection, migration runner |
| `gen/memba/v1` | Generated | Proto stubs (Go + ConnectRPC) |

## Frontend Structure

| Path | Responsibility |
|------|---------------|
| `lib/api.ts` | ConnectRPC transport + client |
| `lib/account.ts` | ABCI query for account number + sequence (JSON-RPC POST) |
| `lib/grc20.ts` | GRC20 factory helpers: list, info, balance, MsgCall builders, DoContract broadcast |
| `lib/dao.ts` | DAO helpers: ABCI queries (config, members, proposals), MsgCall builders (Vote, Execute, Propose) |
| `lib/daoSlug.ts` | DAO slug encoding, realm path validation, saved DAOs localStorage persistence |
| `lib/daoTemplate.ts` | DAO Factory: Gno realm code generator + MsgAddPackage builder |
| `lib/profile.ts` | User profile data: hybrid fetcher (gno.land ABCI + gnolove REST API + Memba backend GetProfile/UpdateProfile) |
| `lib/notifications.ts` | Notification CRUD, per-wallet localStorage isolation, sanitization, dedup, grouping |
| `lib/validators.ts` | Tendermint RPC validator data: `getValidators`, `getNetworkStats` (signal-threaded), `getNodeStatus`, `getConsensusState`, `getNetPeers`, `fetchBlockHeatmap`, `fetchLastBlockSignatures`, `hexToBech32`; all fetchers return `null` on failure; `AbortSignal` support throughout |
| `lib/directory.ts` | Directory data layer: DAO/token/user fetch, sessionStorage cache (5-min TTL) |
| `lib/daoMetadata.ts` | DAO Render parser: member count, proposal count, description, batch fetch |
| `lib/faucet.ts` | Faucet eligibility, 7-day cooldown, per-address localStorage |
| `hooks/useAdena.ts` | Adena wallet connect, sign, disconnect |
| `hooks/useAuth.ts` | Challenge-response token flow |
| `hooks/useBalance.ts` | GNOT balance via ABCI query (30s refresh) |
| `hooks/useMultisig.ts` | Multisig CRUD wrappers |
| `hooks/useNotifications.ts` | 30s ABCI polling, multi-DAO, Page Visibility API |
| `lib/parseMsgs.ts` | Human-readable TX content parser (MsgSend, MsgCall, MsgAddPackage) |
| `pages/` | Dashboard, CreateMultisig, ImportMultisig, MultisigView, ProposeTransaction, TransactionView, CreateToken, TokenDashboard, TokenView, DAOList, DAOHome, ProposalView, DAOMembers, ProposeDAO, CreateDAO (DAO Factory wizard), Treasury, TreasuryProposal, **ProfilePage**, **GithubCallback**, **UserRedirect**, **Validators** (standard, 30s refresh), **ValidatorsHacker** (`/validators/hacker`: 4 independent polling loops), **ValidatorDetail** (`/validators/:address`: live proposer badge, heatmap, perf metrics), **Directory**, **Usage** (`/usage`: chain and realm activity from the gnomonitoring realm usage API; realm drawer in `components/usage/`) |
| `components/layout/` | **Sidebar.tsx** (3-section nav), **TopBar.tsx** (badges + wallet + NotificationBell), **MobileTabBar.tsx** (5-tab mobile), **BottomSheet.tsx** (slide-up modal), **Layout.tsx** (composer) |
| `components/directory/` | **DAOCard.tsx** (rich card), **FeaturedDAOs.tsx** (carousel) |
| `components/multisig/ProgressBar.tsx` | K-of-N threshold visualization |
| `lib/errorLog.ts` | Structured error logging → ring buffer + **Sentry forwarding** |
| `lib/dao/config.ts` | DAO config parser (name, description, tiers, memberstorePath) |
| `lib/dao/members.ts` | DAO member parsing (pipe table → address + tier + power) |
| `lib/dao/proposals.ts` | DAO proposal parsing (regex → title, author, status, votes) |
| `lib/dao/builders.ts` | MsgCall builders (Vote, Execute, Propose) |
| `lib/dao/voteScanner.ts` | Cross-DAO unvoted proposal scanner (5×5 cap, cache, rate limit) |
| `lib/dao/shared.ts` | Shared DAO utilities (isGovDAO, encodedSlug, config constants) |
| `lib/gnomonitoring.ts` | gnomonitoring API client (uptime, participation metrics) |
| `lib/realmUsage.ts` | gnomonitoring realm usage API client (`/api/realms/summary`, `top`, `realm`, `packages`); failures throw `RealmUsageError` with a kind (unavailable, retention, bad-request, busy, network); hooks in `hooks/useRealmUsage.ts` (10-min staleTime, no polling, no retry on 400) |
| `lib/errorMessages.ts` | Human-friendly error translation layer (chain errors → user messages) |
| `lib/gasConfig.ts` | Centralized gas configuration (gasFee, gasWanted per operation type) |
| `components/ui/JitsiPiPOverlay.tsx` | PiP portal overlay (draggable, insertBefore DOM, expand/close) |
| `components/dao/DAORooms.tsx` | Default voice/video rooms (Public Room, Members Room) |
| `hooks/useChannelPolling.ts` | Real-time channel updates (10s polling + Page Visibility API) |
| `lib/gnoloveSchemas.ts` | Zod schemas for Gnolove Go API (25+ schemas with PascalCase normalization preprocessors) |
| `lib/gnoloveApi.ts` | Gnolove Go backend client-side fetch wrappers (13 endpoints, 8s timeout, AbortSignal, Zod validation) |
| `lib/gnoloveConstants.ts` | Teams, TimeFilter, milestone, CSS color map (vanilla, no Radix UI) |
| `hooks/gnolove/index.ts` | 13 React Query hooks scoped to GnoloveLayout QueryClientProvider |
| `layouts/GnoloveLayout.tsx` | Section-scoped layout with isolated React Query cache + sub-nav |
| `pages/gnolove/` | GnoloveHome (scoreboard), GnoloveReport (weekly PRs), GnoloveAnalytics (charts) |
| `lib/quests.ts` | Quest system: 10 quests, XP tracking, dual-write (localStorage + backend ConnectRPC), page visit tracking |
| `components/ui/QuestProgress.tsx` | Quest completion status widget (compact/full modes), SVG radial progress ring |
| `pages/CandidaturePage.tsx` | XP-gated Memba DAO membership application form |
| `pages/OrganizationsPage.tsx` | Team workspaces: create, invite, join, member management |
| `components/org/OrgContent.tsx` | Team content pane: member list, invite link, role management |
| `contexts/OrgContext.tsx` | Team state provider: active team, team mode toggle, team CRUD |

## Data Flow — Multisig Transaction

1. **Proposer** creates a send tx via UI → backend stores it
2. **Signers** open pending tx → sign with Adena → backend stores sigs
3. **When threshold reached** → frontend combines sigs → broadcasts to chain
4. **On confirmation** → frontend reports final hash to backend

## Security Model

- Backend **never** holds private keys
- All signing is **client-side** via Adena
- Auth via **ed25519 challenge-response** with ADR-036 signature verification
- Anti-phishing via `ClientMagic` constant
- CORS restricted to allowed origins
- Parameterized SQL queries (no injection)
- Token expiry: 24h, Challenge expiry: 5min

## Database Schema

10 tables + 1 migration tracker:
- `multisigs` — chain_id, address, pubkey_json, threshold, members_count
- `user_multisigs` — user↔multisig membership, join state, role
- `transactions` — proposed txs with msgs, fees, sequence, final_hash
- `signatures` — per-user signature on a transaction
- `profiles` — user profile data (bio, company, title, avatar_url, social links)
- `quest_completions` — per-user quest progress (quest_id, completed_at)
- `teams` — team workspaces (name, invite_code, created_by)
- `team_members` — user↔team membership (address, role: admin/member, joined_at)
- `analyst_reports` — AI consensus reports keyed by realm_path, analysis_type, proposal_id, chain_id and input_digest (6h TTL)
- `_migrations` — schema version tracking

### RPC Surface (v3.2.0)

| Category | RPCs | Auth? |
|----------|------|-------|
| **Auth** | `GetChallenge`, `Authenticate` | No |
| **Multisig** | `CreateMultisig`, `GetMultisig`, `GetMultisigsForUser` | Mixed |
| **Transactions** | `ProposeTransaction`, `AddSignature`, `CompleteTransaction`, `GetTransactionsForMultisig` | Yes |
| **Profiles** | `GetProfile`, `UpdateProfile` | Mixed |
| **GitHub OAuth** | `GetOAuthState`, `HandleCallback` | No |
| **Quests** | `CompleteQuest`, `GetUserQuests`, `SyncQuests` | Mixed |
| **Teams** | `CreateTeam`, `GetTeam`, `GetMyTeams`, `JoinTeam`, `LeaveTeam`, `UpdateTeamMemberRole` | Yes |
| **Render** | `RenderProxy` (ABCI passthrough) | No |

## Validators Telemetry Layer (v2.14+)

The `/validators` suite consists of three fully independent routes:

| Route | Page | Polling | Data Source |
|-------|------|---------|-------------|
| `/validators` | `Validators.tsx` | 30s | `/validators` + gnomonitoring |
| `/validators/hacker` | `ValidatorsHacker.tsx` | 2s/15s/30s/60s | Tendermint RPC 8 endpoints |
| `/validators/:address` | `ValidatorDetail.tsx` | 2s (proposer), one-shot | `/validators` + `/block` batch |

### Dual-RPC Strategy

```
getTelemetryRpcUrl()
  ├── VITE_SAMOURAI_SENTRY_RPC_URL (if set → preferred for Hacker View)
  └── the active network's rpcUrl/fallbackRpcUrls from config.ts NETWORKS
```

Samourai Coop operates `samourai-crew-1`, `samourai-crew-2` (validators) and `samourai-dev-sentry` on gnoland1. The sentry node exposes unrestricted `/dump_consensus_state` and `/net_info` — endpoints that public RPCs often block.

### Polling Architecture

```
ValidatorsHacker (lifecycle owner)
├── mainAbort: AbortController (initial load + cleanup)
├── latestHeightRef: number (shared height without setState)
├── consensusInterval (2s)  → getConsensusState() → updates latestHeightRef
├── peersInterval    (15s)  → getNetPeers()
├── heatmapInterval  (30s)  → fetchBlockHeatmap(latestHeightRef.current)
└── nodeStatusInterval (60s)→ getNodeStatus()

All intervals: skipped when Page Visibility API reports tab hidden.
All intervals: AbortController signal shared — cleaned on unmount.
```

### Routing Constraint

```tsx
// App.tsx — ORDER IS CRITICAL:
<Route path="/validators/hacker" ... />   // BEFORE
<Route path="/validators/:address" ... /> // AFTER
```
React Router matches top-to-bottom. If `/validators/:address` is declared first, the literal string `"hacker"` would be captured as an address param.

### CSS Namespace Map

| Prefix | Scope |
|--------|-------|
| `val-` | Standard validator table |
| `hk-` | Hacker View cards/layout |
| `hm-` | Block heatmap grid |
| `vd-` | Validator Detail page |
| `cs-` | ConnectSection rows |
| `nsg-` | NodeStatePanel rows |
| `gl-` | Gnolove section (scoreboard, reports, analytics) |

### Graceful Fallbacks

All telemetry fetchers (`getConsensusState`, `getNetPeers`, `getNodeStatus`) return `null` on any network error. Components display `"Endpoint unavailable"` placeholders — never crash or show empty layouts.

---

## Hybrid Architecture — RPC vs Backend

Memba is a **hybrid** application. DAO and token features talk **directly to the blockchain** via ABCI queries — no backend involvement. The Go backend only exists for **multisig coordination** (collecting partial signatures before broadcast).

### Direct RPC (Frontend → gno.land)

These features are **100% serverless** — they work without the backend:

| Feature | ABCI Method | Realm / Path |
|---------|-------------|-------------|
| DAO config (name, description, tiers) | `vm/qrender` | `r/gov/dao:` |
| DAO members | `vm/qrender` | `r/gov/dao/v3/memberstore:members` |
| DAO proposals | `vm/qrender` | `r/gov/dao:` |
| Proposal detail | `vm/qrender` | `r/gov/dao:N` |
| Vote breakdown | `vm/qrender` | `r/gov/dao:N/votes` |
| Username resolution | `vm/qrender` | `getUserRegistryPath()` (network-aware) |
| GRC20 token info | `vm/qrender` + `vm/qeval` | `r/tokens/*/grc20` |
| GNOT balance | `bank/balances` | address query |
| Vote / Execute | `MsgCall` via Adena | `r/gov/dao.MustVoteOnProposalSimple` |
| Archive status | `vm/qeval` | `r/dao.IsArchived()` |
| Token actions | `MsgCall` via Adena | `r/tokens/*/grc20.Transfer` |

### Backend-Dependent (Frontend → Go Backend → Chain)

| Feature | Transport | Endpoint |
|---------|-----------|----------|
| Profile read | ConnectRPC `GetProfile` | `profiles` table (public, no auth) |
| Profile write | ConnectRPC `UpdateProfile` | `profiles` table (auth required, sanitized) |

These features **require** the Go backend for off-chain coordination:

| Feature | Why backend? | Protocol |
|---------|-------------|----------|
| Auth (challenge-response) | ed25519 keypair stored server-side | ConnectRPC |
| Multisig CRUD | SQLite stores configs, members, thresholds | ConnectRPC |
| Transaction coordination | Collect N partial signatures before broadcast | ConnectRPC |
| Signature storage | Partial sigs can't live on-chain | ConnectRPC |
| Inline rename | Per-user metadata, backend-persisted | ConnectRPC |

### Implications

- **DAO Hub could run as a pure static site** (no server, no backend)
- **Multisig features require the Go backend** (signature coordination)
- **All on-chain data is fetched via JSON-RPC POST** to gno.land RPC endpoints
- **All on-chain actions go through Adena wallet** (user confirms in extension)

## Data Flow — DAO ABCI Queries

```
┌─────────────┐     JSON-RPC POST      ┌──────────────────────┐
│   Frontend   │ ──────────────────────► │  gno.land RPC        │
│   lib/dao.ts │                         │ (mainnet gnoland-1)  │
│              │ ◄────────────────────── │                      │
│  queryRender │     base64 response     │  vm/qrender          │
│  queryEval   │                         │  vm/qeval             │
│  abciQuery   │                         │  bank/balances        │
└──────┬───────┘                         └──────────────────────┘
       │
       │  Parse ABCI markdown/JSON
       ▼
┌──────────────────────────────────────────────────┐
│                    Parsers                        │
│                                                   │
│  Config:  description, memberstorePath, tiers     │
│  Members: pipe table → address + tier + power     │
│  Proposals: regex → title, author, status, votes  │
│  Votes: tier-grouped VPPM breakdown               │
│  Usernames: "# User - `name`" → @name (cached)   │
└──────────────────────────────────────────────────┘
```

## Username Resolution Pipeline

```
resolveUsernames(members[])
    │
    ├── Phase 1: Check localStorage cache (1h TTL)
    │   ├── Cache hit → populate member.username instantly
    │   └── Cache miss → mark for ABCI resolution
    │
    └── Phase 2: Resolve misses in parallel
        ├── Promise.all(resolveUsername(address))
        │   └── queryRender(getUserRegistryPath(), address)
        │       └── Parse "# User - `username`" → @username
        └── Write results to localStorage cache
```

## Frontend Data Sources

| Page | Backend | RPC | localStorage |
|------|---------|-----|-------------|
| Dashboard | ✅ multisigs, txs | ✅ balances | — |
| MultisigView | ✅ members, sigs | ✅ balance | — |
| CreateToken | — | ✅ Adena DoContract | — |
| TokenDashboard | — | ✅ token list, balances | — |
| DAOList | — | ✅ DAO configs | ✅ saved DAOs |
| DAOHome | — | ✅ config, members, proposals | ✅ usernames |
| DAOMembers | — | ✅ members + tiers | ✅ usernames |
| ProposalView | — | ✅ proposal + votes + archive check | — |
| ProposeDAO | — | ✅ archive check | — |
| Treasury | — | ✅ GNOT + GRC20 balances | — |
| CreateDAO | — | ✅ MsgAddPackage deploy | ✅ saved DAOs |
| **ProfilePage** | — | ✅ username (ABCI) | — |
| **Validators** | — | ✅ Tendermint RPC (validators, status, block) | — |
| **Directory** | — | ✅ DAO Render, token/user registries | ✅ saved DAOs, sessionStorage cache |
| **ChannelsPage** | — | ✅ boards2 Render (threads, messages) | — |
| **Landing** | — | ✅ ABCI stats (block height, validators) | — |
| **SettingsPage** | — | — | ✅ appearance, network prefs |
| **FeedbackPage** | — | ✅ memba_feedback board realm | — |
| **MultisigHub** | ✅ multisig list | ✅ balances | — |
| **Gnolove** | — | — | — |

> **Note**: Gnolove section uses a **dual-backend** pattern: data from `GNOLOVE_API_URL` (default `https://gnolove-api.samourai.live`) is fetched client-side through `gnoloveApi.ts`. React Query cache is scoped to `/gnolove` routes via a section-level `QueryClientProvider` in `GnoloveLayout.tsx` — fully isolated from Memba core data.

## Data Flow — User Profile (Hybrid)

```
┌─────────────────┐
│   ProfilePage   │
│  /profile/:addr │
└───────┬─────────┘
        │ fetchUserProfile()
        ▼
┌───────────────────────────────────────────────────┐
│               profile.ts (parallel)               │
│                                                   │
│  1. gno.land ABCI ──► @username                   │
│     vm/qrender getUserRegistryPath():address     │
│                                                   │
│  2. gnolove /users/:addr ──► GitHub profile       │
│     avatar, bio, location, followers              │
│                                                   │
│  3. gnolove /onchain/packages/:addr               │
│     ──► deployed packages/realms                  │
│                                                   │
│  4. gnolove /onchain/votes/:addr                  │
│     ──► governance vote history                   │
│                                                   │
│  All fetches: 5s timeout, graceful degradation    │
└───────────────────────────────────────────────────┘
```



## Weighted founding DAO management

The `/NETWORK/weighted-dao/REALM` route uses `pages/WeightedDAO.tsx` and `lib/dao/weighted.ts`, separate from generic DAO Render parsing and direct admin setters. The adapter validates the exact `memba-weighted-host/v1` contract, bound page cursors and uint64 strings, authentic role fields and capability limits. Each snapshot queries the selected RPC directly and checks its chain identity. Wallet/chain/realm changes remount the workspace; asynchronous reads and prepared actions cannot update a replacement workspace. Role actions refresh current chain state and use the existing confirmation/broadcast flow with retries disabled and a post-confirmation context guard. `gnoland-1` writes remain unconditionally blocked in both the action guard and UI. v12 (Memba DAO) has no write kinds at all, so no v12 call is built on any chain and its pages are read-only.

Weighted DAO v2 adds a typed `recover-member` action while v1 remains supported without recovery. Terminal historical actors are independent from the current roster; active controls remain current-member-only. The shared broadcast helper awaits caller revalidation after confirmation, then rechecks wallet safety before invoking Adena.
