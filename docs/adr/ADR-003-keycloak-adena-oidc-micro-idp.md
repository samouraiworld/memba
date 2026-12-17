# ADR-003 — Unified Keycloak Identity Hub with Adena OIDC Micro-IdP

**Status:** PROPOSED (ready for engineering sync & staging prototype) · **Date:** 2026-12-15 · **Owners:** Samouraï Coop Security & Engineering
**Scope:** Memba (`memba.club`), `gnomonitoring`, and future paid B2B services (e.g., Managed Validators / VaaS) on `auth.kodera.io` (`samourai-app` realm)
**Related PRs:** `samouraiworld/memba#1669` (Clerk → Keycloak OIDC), `samouraiworld/gnomonitoring#222` (Keycloak `/admin` + CORS hardening), `samouraiworld/gnomonitoring#200` (closed — superseded by manual cutover re-keying)

---

## 1. Context & Decision

Memba currently mixes direct Adena wallet sessions (used by the Memba backend) with Clerk authentication (used for `gnomonitoring` validator alerts). Samouraï Coop needs one durable identity architecture that:

1. **Retires Clerk cleanly** across Memba and `gnomonitoring`.
2. **Keeps one-click wallet sign-in (Adena-first)** for Memba OS users without imposing email/password sign-up.
3. **Supports paid B2B services (Stripe billing, Managed Validators)** that legally and technically require a verified email and billable account independent of a single wallet key.
4. **Future-proofs multi-wallet and multi-factor expansion** (additional Gno wallets, EVM/SIWE after the March 2027 EVM review, passkeys/WebAuthn) without rewriting downstream backends.
5. **Protects validator alerts and ownership:** email recovery must **never** grant access to validator alerts or prove wallet control.

### Decision

Adopt **Keycloak (`auth.kodera.io`, realm `samourai-app`)** as the unified identity hub, paired with a **standard external OIDC micro-IdP** (Go, zero Java SPIs) that verifies **Adena** cryptographic signatures and brokers them into Keycloak:

- **Phase 1 deployment (single active machine, zero extra service):** host the OIDC micro-IdP endpoints inside the Memba Go backend (currently a single Fly.io machine with a local SQLite volume, [`backend/fly.toml#L13`](../../backend/fly.toml#L13)), reusing the hardened Adena signature verifier and DB-backed single-use nonce store (`fix/adena-login-hardening`). Scaling beyond one replica — or extracting the micro-IdP in Phase 2 — requires migrating nonces, transactions, and codes to a shared transactional store (PostgreSQL/Redis), because Fly volumes are per-machine and not replicated.
- **Stable issuer URLs pinned by environment:** pin one canonical HTTPS issuer URL per environment before the first production `sub` is minted:
  - **Staging:** Keycloak `https://auth.staging.kodera.io/realms/samourai-app` ↔ Micro-IdP `https://wallet-idp.staging.samourai.coop` *(local tunnels are strictly rehearsal-only and never allowed in staging/prod configs)*.
  - **Production:** Keycloak `https://auth.kodera.io/realms/samourai-app` ↔ Micro-IdP `https://wallet-idp.samourai.coop` *(proposed canonical hostname proxying to the Memba backend from day 1; any alternative path must be ratified before emitting the first `sub`)*. Fronting with a dedicated hostname allows later standalone extraction or Fly → Scaleway migration via DNS/proxy routing alone, preserving `iss`, opaque `sub` stability, JWKS key rollover, and zero in-flight session breakage.
- **Scoped outage fallback:** Keycloak issues all identity-hub tokens for Memba, `gnomonitoring`, and B2B services. If `auth.kodera.io` is demonstrably unreachable (explicit degraded mode with health probe/timeout, cleared automatically on recovery), Memba OS may issue a **separately scoped, short-lived legacy wallet session** limited strictly to core on-chain/local Memba workflows. Validator alerts (`gnomonitoring`), Stripe billing, `/admin`, and wallet linking **fail closed** during a Keycloak outage.

### Why Keycloak + OIDC Micro-IdP over Alternatives

| Option | Multi-wallet extensible | B2B billing / verified email | Key loss / recovery safety | Backend verification surface | Verdict |
|---|---|---|---|---|---|
| **A. Keycloak + external OIDC micro-IdP** *(chosen)* | ✅ Add new profiles inside micro-IdP; backends untouched | ✅ Account + verified email decoupled from wallet key | ✅ Billing/profile recoverable via email; alerts strictly gated on session-bound wallet proof | ✅ Single OIDC/JWKS verifier across Memba, `gnomonitoring`, VaaS | ✅ **Chosen** |
| **B. Adena-only direct JWT (no Keycloak for users)** | ⚠️ Requires custom verifiers per wallet family in every backend | ❌ No verified email/account anchor for B2B Stripe billing | ❌ Lost wallet key = lost account & alert history | ⚠️ Two auth stacks (Keycloak `/admin` + custom wallet JWT) | ❌ Rejected |
| **C. Custom Keycloak Java SPI** | ⚠️ Tightly coupled to Keycloak major upgrades | ✅ | ✅ | ✅ | ❌ Rejected (high maintenance & upgrade risk) |

---

## 2. Verified Codebase Facts & Invariants

Every baseline fact below was verified against the live `samouraiworld/memba` tree (`gnoland-1` on `v1.9.0`, [`STATUS.md#L23`](../../STATUS.md#L23)):

| Source | Verified behavior & design consequence |
|---|---|
| [`frontend/src/hooks/useAdena.ts#L614`](../../frontend/src/hooks/useAdena.ts#L614) | `signLoginChallenge` constructs a signable challenge (chain, address, nonce) via `SignMultisigTransaction` and returns signature + pubkey. A connected wallet address alone never proves key control. |
| [`frontend/src/lib/notes/crypto/signer.ts#L8`](../../frontend/src/lib/notes/crypto/signer.ts#L8) | Private Notes signs the fixed string `Memba Notes unlock v1\nOrigin: https://memba.club\n...` via `SignArbitrary` (without a `purpose` field) to derive encryption key material (`ikm`). The micro-IdP must **never** request, accept, or verify this payload, and Adena `v1.24.1+` upgrades must be tested to prove existing Notes still decrypt. |
| [`backend/internal/auth/login_challenge.go#L24`](../../backend/internal/auth/login_challenge.go#L24), [`#L96`](../../backend/internal/auth/login_challenge.go#L96) | Historical login uses sentinel `/vm.m_call` (`ProveKeyOwnership`) reconstructed by `VerifyLoginChallengeSignature`. The micro-IdP must use a dedicated, versioned memo contract bound to origin, chain ID, purpose, session, and expiration. |
| [`backend/internal/auth/crypto.go#L45`](../../backend/internal/auth/crypto.go#L45), [`#L62`](../../backend/internal/auth/crypto.go#L62) | Current 32-byte nonces are tracked in an in-process `nonceTracker`. Production OIDC brokering requires **DB-backed atomic single-use nonces** (`fix/adena-login-hardening`), with a shared database required before any multi-replica scale-out. |
| [`backend/fly.toml#L13`](../../backend/fly.toml#L13) | Production backend runs on a single machine with a local Fly volume (`memba_data`). Phase 1 single-machine SQLite preserves global single-use guarantees; multi-machine scaling requires external shared storage. |
| [`STATUS.md#L42`](../../STATUS.md#L42), [`#L72`](../../STATUS.md#L72) | `VITE_ENABLE_EVM` is frozen until the March 2027 review. Phase 1 accepts **Adena + Gno secp256k1 + canonical `g1...` Bech32** only. |
| [`netlify.toml#L106`](../../netlify.toml#L106) | Production CSP currently lists Clerk origins and omits `auth.kodera.io` and the micro-IdP (see [`#L91`](../../netlify.toml#L91) for the local CSP pointer). Because Netlify custom headers do **not** apply to proxied backend responses, the Go backend itself must emit enforced `Content-Security-Policy: frame-ancestors 'none'` on every `/idp/*` signing HTML response in addition to site-wide headers. |

---

## 3. Architecture & Trust Boundaries

```text
memba.club / gnomonitoring-panel / future VaaS console
    └── OIDC Authorization Code + PKCE S256 (state + nonce) ──► auth.kodera.io/realms/samourai-app
                                                                     └── OIDC Code + PKCE S256 (ES256, 60s single-use, state + nonce)
                                                                             └──► Micro-IdP (Phase 1: Memba Go backend via pinned issuer URL)
                                                                                     └── Same-origin signing page (backend frame-ancestors 'none') → Adena
```

1. **Standard OIDC contract (RFC 9700 / OIDC Core):**
   - Exposes `/.well-known/openid-configuration`, `/authorize`, `/token`, and `/jwks.json` at the exact pinned issuer URL.
   - Enforces **ES256** ID tokens with `kid`-based JWKS key rotation, **PKCE S256** on both hops, strict client/redirect-URI/PKCE binding on every **single-use 60-second authorization code**, and independent OIDC `state` and `nonce` verification on both legs.
   - Keycloak broker validates the micro-IdP ID token (`iss`, `aud`, `azp`, `exp`, `iat`, `nonce`) and issues all application tokens (using the realm's pinned asymmetric signing algorithm). Downstream APIs verify Keycloak tokens only — never micro-IdP tokens.
2. **Hardening prerequisites (from `fix/adena-login-hardening`):**
   - Single-use 32-byte CSPRNG nonces persisted in SQLite with atomic compare-and-consume and strict TTL ≤ 120 s.
   - Signing domain (`origin`), allowed `chain_id`, explicit `purpose`, opaque `session`, and `expires_at` mandatory in the signed memo.
   - Backend-served `Content-Security-Policy: frame-ancestors 'none'` (plus `X-Frame-Options: DENY`) on every signing HTML response, zero third-party scripts, and zero Notes module imports.
3. **Deployment & secrets (Phase 1):**
   - Fly secrets: `MEMBA_IDP_SIGNING_KEY` (ES256 private key), `MEMBA_IDP_KID` (active key ID for dual-key JWKS rotation), `MEMBA_IDP_CLIENTS` (confidential Keycloak broker client credentials & exact redirect URIs).
   - Trusted proxy routing (Netlify `/idp/.well-known/*` & `/idp/*` or dedicated hostname CNAME) preserving exact issuer path and forwarding backend security headers intact.
   - Staging rehearsal: local/staging Memba backend paired with `auth.staging.kodera.io`.

---

## 4. Cryptographic Proof, Single-Signature UX & Notes Isolation

### Signed Challenge Contract

The server constructs a versioned, bounded UTF-8 payload (LF-delimited, no trailing LF, strict grammar disallowing embedded newlines):

```text
Samourai Wallet Login v1
origin=<exact pinned issuer origin>
purpose=samourai-oidc-login
scopes=<keycloak-oidc|memba-session,keycloak-oidc>
operation=<login|link|rotate>
chain_id=<allowed chain id, e.g. gnoland-1>
address=<canonical g1... Bech32 address>
session=<opaque server transaction id>
nonce=<base64url CSPRNG nonce>
expires_at=<UTC RFC3339 timestamp, TTL <= 120s>
```

### Single-Signature UX Contract (Phase 1, RFC 9700 Guardrails)

To avoid asking Memba users to sign twice while Memba still uses its own backend session format, one wallet signature may authorize both the Keycloak OIDC login and the Memba session **only under all four strict invariants**:

1. **Browser, client & broker binding:** the signing transaction is bound server-side to an `HttpOnly`, `Secure`, `SameSite=Lax` browser transaction cookie, the intended Memba client, and the exact Keycloak broker `/authorize` request (`state`, OIDC `nonce`, PKCE `code_challenge`), recorded in a pending server transaction keyed by `(broker_tx_id, gno_address)`.
2. **Explicit dual-scope consent & verified callback correlation:** the outer `SignArbitrary.purpose` uses the valid identifier `samourai-oidc-login` (avoiding characters rejected by Adena `#1004`), while the signed memo declares `scopes=memba-session,keycloak-oidc` and is consumed atomically once. The micro-IdP returns `broker_tx_id` as a claim propagated into the Keycloak session note; **the Memba legacy session is established only after the validated Keycloak OIDC callback matches both the exact `gno_address` and pending `broker_tx_id` server-side** — never pre-minted before the Keycloak callback completes.
3. **Fail-closed cancellation, retry & cleanup:** user cancellation, wallet/network switch, timeout (> 120 s), or a partial failure on either leg immediately marks the pending `broker_tx_id` aborted (preventing reuse), refuses the Memba session, triggers Keycloak end-session cleanup if a broker session was already created, and requires a brand-new challenge transaction.
4. **Coherent logout & Phase 2 retirement:** the paired Memba session stores the Keycloak `(iss, sub, sid)` so OIDC back-channel logout or user logout terminates both sessions together. Phase 2 retires the legacy Memba session format once the Memba backend validates Keycloak JWTs directly.

### Adena Signature Profiles (v1.24.1+ & Notes Compatibility)

1. **Primary candidate — `gno sign-data` (Adena v1.24.0+ / v1.24.1, `#1004`):** upstream `#1004` requires a valid `purpose` field (alphanumeric/hyphen, e.g. `samourai-oidc-login` — rejecting `+`) and changes the signed document shape, whereas current Private Notes ([`signer.ts#L8`](../../frontend/src/lib/notes/crypto/signer.ts#L8)) omits `purpose` and derives `ikm` from the legacy `SignArbitrary` signature. **Open pre-implementation gate (not yet executed):** before enabling `gno sign-data` in production, we must run a manual verification on a pinned real Adena `v1.24.1+` extension build to confirm **both**:
   - The login approval popup clearly displays the calling origin and human-readable memo (zero blind-signing).
   - Existing Private Notes ciphertext still decrypts identically (if `#1004` breaks legacy Notes calls, login uses the `SignMultisigTransaction` fallback below until a dedicated Notes key-migration ADR ships), and cross-rejection tests prove Notes signatures cannot log in and login signatures cannot unlock Notes.
2. **Compatibility fallback — versioned `SignMultisigTransaction` sentinel:** must construct a versioned M3-b sentinel memo (never the legacy `"Login to Memba Multisig Service"` string), remain non-broadcastable / rejected on-chain (zero value transfer), and display readable origin and intent in Adena.

---

## 5. Token Claims, Account Model, Linking & Revocation

### Session-Bound Claims & Authorization Rules

| Claim | Source & Mutability | Enforcement |
|---|---|---|
| `gno_address` | Derived server-side from the verified secp256k1 public key; stored **both** in the authentication **session note** (binding the active session to the exact authenticated key) and as an IdP-mapper-only user attribute (non-editable by users or normal admins) | Validated as canonical `g1...` Bech32; atomic unique constraint (**1 active address = 1 account**). Refresh after wallet rotation/relinking must not preserve a stale address |
| `idp` & `adena_auth_time` | Keycloak session note (`identity_provider`) + wallet-proof timestamp written exclusively by the Adena IdP mapper | `gnomonitoring` user alert/webhook routes **must require `idp == "adena"`, a valid session-bound `gno_address`, and explicit proof max age (`adena_auth_time` ≤ 24 h for alert reads/updates, ≤ 15 min for destructive webhook mutations)**; token refresh or unrelated email re-authentication must never advance `adena_auth_time`. Ownership is derived solely from the validated access token on every operation |
| `sub` / `sid` / `aud` / `azp` | Standard Keycloak realm claims | Each API pins its dedicated audience; ID tokens never grant API access; **alerts & webhooks are keyed by `gno_address`**, never by `sub` or email |

### Account Lifecycle, Linking & Recovery

- **First Adena login:** creates a Keycloak account identified by the canonical `gno_address` with **no email required** (privacy notice updated to disclose storing the public address in Keycloak). Verified email is collected later only when needed (e.g., Stripe B2B billing).
- **Zero auto-linking by email:** an email/Google account never auto-merges with a wallet account.
- **Explicit wallet linking (`operation=link`):** an existing email/Google user may link an Adena wallet from Memba settings only with **dual fresh proof**:
  1. Fresh re-authentication of the target Keycloak account: the client sends `max_age=0`, and the **callback explicitly validates the returned `auth_time` (`now - auth_time < 5 minutes`) and matches the returned `(iss, sub)` to the account that initiated the link** (stale SSO cookies rejected).
  2. Fresh Adena signature (`operation=link`) bound to that exact linking transaction, enforced with an atomic DB uniqueness check against concurrent link attempts.
- **Email recovery invariant:** resetting a password by email restores profile and billing access **only** (`idp != "adena"`). It **never** satisfies `idp == "adena"` and **never** grants access to validator alerts or ownership.
- **Lost wallet, admin unlink & crash-safe revocation:**
  - Unlinking a wallet is **admin-only** (effective permissions verified on the pinned Keycloak version with `manage-account` removed from defaults).
  - Because DB state, Keycloak Admin API calls, and back-channel logout cross process boundaries, admin unlink uses a **fail-closed state machine (`ACTIVE → REVOCATION_PENDING → UNLINKED`)**:
    1. First, persist `REVOCATION_PENDING` in local storage (immediately refusing new micro-IdP logins, legacy Memba session extensions, and any server-checked high-sensitivity mutations).
    2. Next, remove the Keycloak wallet binding and **terminate active broker sessions & refresh rights** via the Keycloak Admin API, then deliver **OIDC Back-Channel Logout** (validated logout token carrying `iss`, `aud`, `iat`, `sid`/`sub`, and single-use `jti`) so relying parties terminate both Keycloak-backed sessions and any paired legacy Memba session keyed by `(iss, sub, sid)`.
    3. Any transient Admin API or back-channel failure leaves the binding in `REVOCATION_PENDING`, raises an operator alert, and retries idempotently until Keycloak confirms session termination (note: Keycloak itself enforces refresh tokens until the Admin API call succeeds, so sensitive endpoints requiring instant cutoff during a Keycloak Admin API outage must consult the authoritative `REVOCATION_PENDING` state), then transitions to `UNLINKED`.
  - **Residual offline-JWT window:** offline JWT validators can accept already-issued bearer tokens until `exp` (plus ≤ 30 s verifier clock leeway). Access tokens for `memba-web` and `gnomonitoring` must therefore enforce **short TTLs (≤ 5 minutes)** and disable `offline_access`; high-sensitivity mutations (e.g., billing/key-export actions in future VaaS) consult an authoritative server revocation check.
  - Account merges are **admin-only** and require a fresh wallet signature from the target address.

---

## 6. Keycloak Realm Hardening (`samourai-app`)

Mandatory hardening applied on staging (`auth.staging.kodera.io`) and production (`auth.kodera.io`) before cutover:

- **`memba-web` client:** set `fullScopeAllowed = false` so Memba user tokens never carry `gnomonitoring` admin roles (the `AdminPanelLink` shortcut in `#1669` will accordingly no longer appear for Memba-scoped tokens).
- **Redirect URIs:** remove `localhost:5173` from production redirect URIs.
- **Session scope:** disable `offline_access` and enforce ≤ 5-minute access token TTL on `memba-web` and `gnomonitoring-panel`.
- **Default roles:** remove `manage-account` from default realm roles so users cannot unlink their wallet via Keycloak's Account REST API (verify effective REST denial on the pinned Keycloak version).
- **Data continuity (`gnomonitoring#200`):** close `#200` (Clerk ID → Keycloak `sub` migration tool). Because alerts are keyed by `gno_address` and only a handful of internal rows exist, re-key those rows manually during the coordinated cutover window and verify exact ownership parity.

---

## 7. Phased Rollout & Mandatory Security Gate

### Implementation Sequence

1. **Foundation PRs (each passing full independent security review before merge):**
   - Merge & deploy `samouraiworld/gnomonitoring#222` (`/admin` locked to Keycloak + CORS hardening).
   - Rebase & merge `samouraiworld/memba#1669` (Clerk → Keycloak OIDC PKCE + CSP update).
   - Push, review & merge `fix/adena-login-hardening` (DB-backed single-use nonces, domain in memo, required `chain_id`).
2. **Micro-IdP & Staging Rehearsal:**
   - Open the micro-IdP PR in `samouraiworld/memba` stacked on `fix/adena-login-hardening`.
   - Configure `auth.staging.kodera.io` and rehearse end-to-end with a local Memba backend + real Adena `v1.24.1+` extension.
   - Ship `gnomonitoring` wallet-keyed alert routes behind a feature flag.
3. **Coordinated Cutover & Cleanup:**
   - Enable the Adena IdP in prod Keycloak, re-key the few existing alert rows by hand, flip the `gnomonitoring` flag, and ship Memba Alerts step-up.
   - Remove Clerk dependencies and production CSP origins once cutover soak completes.

### Pre-Merge Verification Matrix

Before merging any production auth/crypto PR in this track:

1. **Consent & Private Notes compatibility:** real pinned Adena `v1.24.1+` extension test confirming readable origin + memo (zero blind-signing), confirming existing Private Notes still decrypt, and cross-rejection tests proving Notes signatures cannot log in and login signatures cannot unlock Notes.
2. **Concurrency, single-signature & OIDC protocol:** ephemeral CI suite (real Keycloak container + micro-IdP + DB) verifying atomic single-use nonces, 60 s single-use codes bound to `(client_id, redirect_uri, PKCE)`, `state`/`nonce` validation, ES256 JWKS `kid` rotation, and that cancelled/failed Keycloak callbacks never leave an active legacy Memba session.
3. **Linking, alert authorization & cutover:** verify concurrent linking of the same address yields at most one owner; verify `operation=link` rejects stale `auth_time` or mismatched `(iss, sub)`; verify `gnomonitoring` rejects email-only tokens (`idp != "adena"`), cross-address access, expired `adena_auth_time` (confirming refresh tokens and unrelated email re-auth cannot renew it), and stale refreshed addresses after rotation; verify cutover row ownership.
4. **Revocation, partial failure & delayed logout:** verify admin unlink transitions through `REVOCATION_PENDING`, refuses new logins and server-checked mutations while `REVOCATION_PENDING` even if the Keycloak Admin API fails transiently, recovers idempotently on retry to terminate Keycloak sessions and deny refresh tokens, clears paired Memba legacy sessions on back-channel logout, and rejects pre-unlink access tokens beyond `5 min + verifier clock leeway (≤ 30 s)`.
5. **Fallback resilience & framing protection:** verify degraded direct wallet login works when Keycloak is unreachable while alerts, billing, `/admin`, and linking fail closed; verify in a real browser that backend-emitted `frame-ancestors 'none'` blocks framing of `/idp/*` and fallback signing routes with zero third-party scripts loaded.
6. **Independent multi-reviewer sign-off:** independent security reviews on the exact final commit SHA before merging any auth/crypto PR.

---

## 8. Future Roadmap (Phase 2+)

Because Keycloak brokers standard OIDC claims from the micro-IdP:

- **Additional wallets:** new signature profiles (other Gno wallets, EVM/SIWE after the March 2027 freeze review, Passkeys/WebAuthn) plug into the micro-IdP without altering `gnomonitoring` or Memba API token verification.
- **Standalone extraction & Scaleway migration:** once the dedicated issuer hostname is live and nonce/code storage moves to a shared transactional DB, moving the micro-IdP out of the Memba backend onto Scaleway `fr-par` preserves `iss`, opaque `sub`, and JWKS continuity with zero user disruption.
- **VaaS & B2B billing:** Managed Validator customers authenticate via the same Keycloak hub with a verified billing email for Stripe while retaining cryptographic wallet ownership for validator operations.
