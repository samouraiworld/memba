#!/usr/bin/env node
/**
 * Deterministic generator for the Gno Ecosystem & Memba OS architecture maps.
 *
 * Security invariants:
 *  - Reads ONLY the versioned public snapshot at docs/ecosystem/sources.snapshot.json
 *    (zero local worktree reads, zero network fetches, zero private repositories).
 *  - Applies strict positive allowlist filtering BEFORE ingestion.
 *  - Escapes all external metadata and runs DOMPurify (via jsdom) on rendered HTML
 *    content prior to writing standalone artifacts under frontend/public/maps/.
 *  - Emits opaque-origin safe HTML (compatible with iframe sandbox="allow-scripts"
 *    without allow-same-origin, allow-forms, or allow-popups; zero third-party requests).
 */

import crypto from "node:crypto"
import fs from "node:fs"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { createRequire } from "node:module"

const __filename = fileURLToPath(import.meta.url)
const __dirname = path.dirname(__filename)
const REPO_ROOT = path.resolve(__dirname, "..")
const DEFAULT_SNAPSHOT = path.join(REPO_ROOT, "docs", "ecosystem", "sources.snapshot.json")
const OUT_DOCS_DIR = path.join(REPO_ROOT, "docs", "ecosystem")
const OUT_MAPS_DIR = path.join(REPO_ROOT, "frontend", "public", "maps")
const OUT_OS_DATA_DIR = path.join(REPO_ROOT, "frontend", "src", "os", "apps", "ecosystem", "data")

const frontendRequire = createRequire(path.join(REPO_ROOT, "frontend", "package.json"))
const { JSDOM } = frontendRequire("jsdom")
const createDOMPurify = frontendRequire("dompurify")

const REPO_ID_RE = /^[A-Za-z0-9][A-Za-z0-9-]{0,99}\/[A-Za-z0-9._-]{1,100}$/
const DAPP_ID_RE = /^[a-z0-9][a-z0-9-]{0,63}$/
const REALM_PATH_RE = /^[a-z0-9.-]+\/r\/[a-z0-9_/-]+$/
const ISO_DATE_RE = /^\d{4}-\d{2}-\d{2}$/
const ALLOWED_CATEGORIES = new Set(["core", "samourai", "gnoverse", "onbloc", "partner", "community"])
const ALLOWED_STATUSES = new Set(["active", "inactive", "unavailable"])
const ALLOWED_DAPP_NETWORKS = new Set(["Mainnet", "Onyx"])
const ALLOWED_DAPP_CATEGORIES = new Set(["Community", "Validators", "Games", "DeFi", "Governance", "Tools"])
const DAPP_NETWORK_HOST = {
    Mainnet: "gno.land",
    Onyx: "onyx.testnets.gno.land",
}
// SHA-256 of sorted lowercase public repository IDs from samouraiworld/gnolove@566da75 (60 entries).
export const PINNED_PUBLIC_ALLOWLIST_SHA256 = "cdb661cf8db6cf6c4312ae778de55ec4cad14f02a6eb09f3884d8384ca7530dc"

function makePurifier() {
    const window = new JSDOM("").window
    return createDOMPurify(window)
}

export function escapeHtml(value) {
    return String(value ?? "")
        .replace(/&/g, "&amp;")
        .replace(/</g, "&lt;")
        .replace(/>/g, "&gt;")
        .replace(/"/g, "&quot;")
        .replace(/'/g, "&#39;")
}

export function sanitizeHttpsUrl(raw) {
    if (typeof raw !== "string" || !raw.trim()) return ""
    try {
        const parsed = new URL(raw.trim())
        if (parsed.protocol !== "https:") return ""
        return parsed.toString()
    } catch {
        return ""
    }
}

export function validateAndFilterSnapshot(snapshot) {
    if (!snapshot || snapshot.schemaVersion !== 1) {
        throw new Error("Unsupported snapshot schemaVersion")
    }
    if (!snapshot.sources?.gnoloveRegistry?.publicOnly) {
        throw new Error("Snapshot must attest publicOnly=true on the repository allowlist")
    }
    if (!snapshot.generator?.commit || snapshot.generator?.license !== "Apache-2.0") {
        throw new Error("Generator pin (commit + Apache-2.0 license) is required")
    }

    const allowlist = new Map()
    for (const repo of snapshot.publicRepositories ?? []) {
        if (repo.private === true) {
            throw new Error("Private repository rejected before ingestion")
        }
        if (!REPO_ID_RE.test(repo.id || "")) {
            throw new Error("Invalid repository id in snapshot")
        }
        if (!ALLOWED_CATEGORIES.has(repo.category) || !ALLOWED_STATUSES.has(repo.status)) {
            throw new Error("Invalid category/status in snapshot")
        }
        const key = repo.id.toLowerCase()
        if (allowlist.has(key)) {
            throw new Error("Duplicate repository in snapshot allowlist")
        }
        allowlist.set(key, {
            id: repo.id,
            branch: String(repo.branch || "main").trim(),
            category: repo.category,
            status: repo.status,
            description: String(repo.description || "").trim().slice(0, 280),
            url: sanitizeHttpsUrl(`https://github.com/${repo.id}`),
        })
    }

    const digest = crypto
        .createHash("sha256")
        .update(Array.from(allowlist.keys()).sort().join("\n") + "\n")
        .digest("hex")
    if (digest !== PINNED_PUBLIC_ALLOWLIST_SHA256) {
        throw new Error("Snapshot repository list does not match pinned public allowlist digest")
    }

    const coreIds = new Set((snapshot.gnoCore?.modules ?? []).map((m) => m.id))
    const relations = []
    for (const rel of snapshot.relations ?? []) {
        const fromOk = coreIds.has(rel.from) || allowlist.has(String(rel.from).toLowerCase())
        const toOk = coreIds.has(rel.to) || allowlist.has(String(rel.to).toLowerCase())
        if (!fromOk || !toOk) {
            throw new Error(`Relation references unlisted repository: ${rel.from} -> ${rel.to}`)
        }
        relations.push({
            from: rel.from,
            to: rel.to,
            label: String(rel.label || "").trim().slice(0, 120),
            layer: String(rel.layer || "gno-core").trim(),
        })
    }

    const seenDapps = new Set()
    const communityDapps = []
    for (const dapp of snapshot.communityDapps ?? []) {
        if (typeof dapp?.id !== "string" || !DAPP_ID_RE.test(dapp.id)) {
            throw new Error("Invalid community dApp id in snapshot")
        }
        if (seenDapps.has(dapp.id)) {
            throw new Error("Duplicate community dApp id in snapshot")
        }
        seenDapps.add(dapp.id)
        if (typeof dapp.name !== "string" || !dapp.name.trim()) {
            throw new Error("Community dApp must declare a non-empty name")
        }
        if (typeof dapp.category !== "string" || !ALLOWED_DAPP_CATEGORIES.has(dapp.category)) {
            throw new Error("Invalid community dApp category in snapshot")
        }
        if (typeof dapp.network !== "string" || !ALLOWED_DAPP_NETWORKS.has(dapp.network)) {
            throw new Error("Invalid community dApp network in snapshot")
        }
        if (typeof dapp.realmPath !== "string" || !REALM_PATH_RE.test(dapp.realmPath)) {
            throw new Error("Invalid community dApp realmPath in snapshot")
        }
        const expectedHost = DAPP_NETWORK_HOST[dapp.network]
        if (!dapp.realmPath.startsWith(`${expectedHost}/r/`)) {
            throw new Error("Community dApp realmPath host does not match declared network")
        }
        if (typeof dapp.checkedAt !== "string" || !ISO_DATE_RE.test(dapp.checkedAt)) {
            throw new Error("Community dApp must declare ISO YYYY-MM-DD checkedAt date")
        }
        const [year, month, day] = dapp.checkedAt.split("-").map(Number)
        const parsedDate = new Date(0)
        parsedDate.setUTCFullYear(year, month - 1, day)
        if (
            parsedDate.getUTCFullYear() !== year ||
            parsedDate.getUTCMonth() !== month - 1 ||
            parsedDate.getUTCDate() !== day
        ) {
            throw new Error("Community dApp checkedAt must be a valid calendar date")
        }
        if (typeof dapp.description !== "string" || !dapp.description.trim()) {
            throw new Error("Community dApp must declare a non-empty string description")
        }
        const appUrl = sanitizeHttpsUrl(dapp.appUrl)
        const realmUrl = sanitizeHttpsUrl(dapp.realmUrl)
        if (!appUrl || !realmUrl) {
            throw new Error("Community dApp must declare valid https appUrl and realmUrl")
        }
        if (dapp.realmUrl !== `https://${dapp.realmPath}` || realmUrl !== `https://${dapp.realmPath}`) {
            throw new Error("Community dApp realmUrl must exactly match https://<realmPath>")
        }
        communityDapps.push({
            id: dapp.id,
            name: dapp.name.trim().slice(0, 64),
            category: dapp.category,
            network: dapp.network,
            isTestnet: dapp.network !== "Mainnet",
            realmPath: dapp.realmPath,
            appUrl,
            realmUrl,
            checkedAt: dapp.checkedAt,
            description: dapp.description.trim().slice(0, 240),
        })
    }

    return {
        snapshot,
        publicRepos: Array.from(allowlist.values()),
        relations,
        communityDapps,
    }
}

function assignLayer(repo) {
    const id = repo.id.toLowerCase()
    if (
        id.includes("validator") ||
        id.includes("supervisor") ||
        id.includes("monitoring") ||
        id.includes("indexer") ||
        id.includes("replay") ||
        id.includes("gnockpit") ||
        id.includes("gnops")
    ) {
        return "validators"
    }
    if (
        id.includes("adena") ||
        id.includes("client") ||
        id.includes("amino") ||
        id.includes("gnonative") ||
        id.includes("gnopls") ||
        id.includes("tlin") ||
        id.includes("vscode") ||
        id.includes("mcp") ||
        id.includes("types") ||
        id.includes("tm2-rpc") ||
        id.includes("gnokey")
    ) {
        return "wallets-sdk"
    }
    if (repo.category === "core") return "gno-core"
    return "apps-memba"
}

export function buildArchitectureModels(validated) {
    const { snapshot, publicRepos, relations, communityDapps } = validated
    const gnoModules = snapshot.gnoCore.modules.map((m, idx) => ({
        id: m.id,
        label: m.label,
        kind: "core-module",
        layer: "gno-core",
        path: m.path,
        summary: m.summary,
        subcomponents: m.subcomponents,
        source: `https://github.com/gnolang/gno/tree/${snapshot.sources.gno.masterCommit}/${m.path}`,
        ring: 0,
        order: idx,
    }))

    const repoNodes = publicRepos.map((repo) => ({
        id: repo.id,
        label: repo.id,
        kind: "repository",
        layer: assignLayer(repo),
        category: repo.category,
        status: repo.status,
        branch: repo.branch,
        summary: repo.description || `${repo.category} public repository (${repo.status})`,
        source: repo.url,
        featured:
            repo.id === "gnolang/gno" ||
            repo.id === "samouraiworld/memba" ||
            repo.id === "samouraiworld/gno-node-supervisor" ||
            repo.id === "samouraiworld/gno-validator-tools" ||
            repo.id === "samouraiworld/gnomonitoring" ||
            repo.id === "onbloc/adena-wallet" ||
            repo.id === "gnoswap-labs/gnoswap",
    }))

    const gnoEcosystemModel = {
        schema: "archify/architecture@3.3.5",
        meta: {
            title: "gnolang/gno & Ecosystem Architecture",
            subtitle: `Core monorepo (${snapshot.sources.gno.masterCommit} / ${snapshot.sources.gno.releaseCandidate}) and ${publicRepos.length} verified public ecosystem repositories`,
            generator: snapshot.generator,
            generatedAt: snapshot.generatedAt,
            sources: snapshot.sources,
            lenses: [
                { id: "all", label: "Full Ecosystem" },
                { id: "gno-core", label: "gnolang/gno Core" },
                { id: "validators", label: "Validators & Infra" },
                { id: "wallets-sdk", label: "Wallets & SDK" },
                { id: "apps-memba", label: "Apps & Memba OS" },
                { id: "samourai", label: "Samourai Stack" },
            ],
        },
        nodes: [...gnoModules, ...repoNodes],
        edges: relations,
        communityDapps,
    }

    const membaRealms = (snapshot.membaMainnetRealms ?? []).map((r) => ({
        id: `realm:${r.name}`,
        label: r.name,
        kind: "realm",
        layer: "realms",
        path: r.path || `gno.land/r/samcrew/${r.name}`,
        height: r.height,
        status: r.status,
    }))

    const membaOsModel = {
        schema: "archify/architecture@3.3.5",
        meta: {
            title: "Memba OS — Architecture Internals",
            subtitle: `Frontend Desktop OS, Go/ConnectRPC Backend, and ${membaRealms.length} Mainnet Realms`,
            generator: snapshot.generator,
            generatedAt: snapshot.generatedAt,
            sources: snapshot.sources,
            lenses: [
                { id: "all", label: "All Surfaces" },
                { id: "frontend", label: "Memba OS UI" },
                { id: "backend", label: "Backend & Auth" },
                { id: "realms", label: "Mainnet Realms" },
            ],
        },
        nodes: [
            {
                id: "memba-frontend",
                label: "Memba OS Frontend",
                kind: "service",
                layer: "frontend",
                summary: "React 19 + Vite Desktop Shell (Validators, DAOs, Multisig, App Store, Feed, Arcade, Ecosystem Map).",
                source: "https://github.com/samouraiworld/memba/tree/main/frontend",
            },
            {
                id: "memba-backend",
                label: "Memba Backend (Go)",
                kind: "service",
                layer: "backend",
                summary: "ConnectRPC Go service, SQLite + Litestream, Arcade verifier & attester, native multisig codec.",
                source: "https://github.com/samouraiworld/memba/tree/main/backend",
            },
            {
                id: "memba-auth",
                label: "Keycloak / Adena Auth",
                kind: "service",
                layer: "backend",
                summary: "Adena SignMultisigTransaction OS sessions + Samourai Keycloak (auth.kodera.io) for alerts.",
                source: "https://github.com/samouraiworld/memba/tree/main/backend/internal/auth",
            },
            ...membaRealms,
        ],
        edges: [
            { from: "memba-frontend", to: "memba-backend", label: "ConnectRPC + signed tokens", layer: "backend" },
            { from: "memba-frontend", to: "memba-auth", label: "Adena wallet & OIDC PKCE", layer: "backend" },
            { from: "memba-frontend", to: "realm:memba_gov", label: "DAO governance reads/tx", layer: "realms" },
            { from: "memba-frontend", to: "realm:validator_scores", label: "Validator selection scores", layer: "realms" },
            { from: "memba-frontend", to: "realm:memba_appstore_v3", label: "Unified App Store catalogue", layer: "realms" },
            { from: "memba-backend", to: "realm:memba_arcade_leaderboard_v1", label: "BARRICADE day-close attestations", layer: "realms" },
        ],
    }

    return { gnoEcosystemModel, membaOsModel }
}

const LAYER_LABELS = {
    "gno-core": "gnolang/gno Core Protocol",
    validators: "Validators & Operations",
    "wallets-sdk": "Wallets & Developer SDKs",
    "apps-memba": "Ecosystem Apps & Memba",
    frontend: "Memba Desktop Shell",
    backend: "Backend & Identity Services",
    realms: "Deployed Mainnet Realms",
}

export function renderStandaloneCss() {
    return `/* Aqua Glass standalone ecosystem map (zero third-party requests) */
:root {
  --bg: #eef2fa;
  --bg-grad: radial-gradient(circle at 18% 12%, rgba(59, 91, 219, 0.14), transparent 46%),
             radial-gradient(circle at 84% 18%, rgba(11, 104, 78, 0.12), transparent 44%),
             linear-gradient(180deg, #f5f7fc 0%, #e9eef8 100%);
  --ink: #1b1f2a;
  --mut: #5b6274;
  --glass: rgba(255, 255, 255, 0.8);
  --opaque: #ffffff;
  --card: rgba(255, 255, 255, 0.68);
  --line: rgba(20, 30, 60, 0.1);
  --acc: #3b5bdb;
  --acc-ink: #3b5bdb;
  --chip: rgba(59, 91, 219, 0.11);
  --ok: #0b684e;
  --ok-bg: #e1f5ec;
  --warn: #a34a07;
  --warn-bg: #fef0dc;
  --sdk: #0e7490;
  --sdk-bg: #e0f2fe;
  --shadow: 0 12px 32px rgba(15, 25, 70, 0.1);
  --font: 'Inter', ui-sans-serif, system-ui, -apple-system, sans-serif;
  --mono: 'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, monospace;
}
:root[data-theme="dark"] {
  --bg: #10141e;
  --bg-grad: radial-gradient(circle at 18% 12%, rgba(91, 124, 250, 0.2), transparent 46%),
             radial-gradient(circle at 84% 18%, rgba(94, 211, 164, 0.14), transparent 44%),
             linear-gradient(180deg, #131826 0%, #0d111a 100%);
  --ink: #e9ecf3;
  --mut: #9aa2b5;
  --glass: rgba(24, 29, 42, 0.8);
  --opaque: #171c28;
  --card: rgba(255, 255, 255, 0.045);
  --line: rgba(255, 255, 255, 0.09);
  --acc: #5b7cfa;
  --acc-ink: #91a7ff;
  --chip: rgba(129, 153, 248, 0.17);
  --ok: #5ed3a4;
  --ok-bg: rgba(94, 211, 164, 0.14);
  --warn: #f6b25e;
  --warn-bg: rgba(246, 178, 94, 0.15);
  --sdk: #38bdf8;
  --sdk-bg: rgba(56, 189, 248, 0.14);
  --shadow: 0 14px 36px rgba(0, 0, 0, 0.45);
}
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; font: 13.5px/1.5 var(--font); color: var(--ink); background: var(--bg-grad); background-attachment: fixed; }
.shell { max-width: 1360px; margin: 0 auto; padding: 20px 22px 40px; display: grid; gap: 16px; }
.topbar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px; padding: 16px 20px; border-radius: 16px; background: var(--glass); border: 1px solid var(--line); box-shadow: var(--shadow); backdrop-filter: blur(24px) saturate(1.4); -webkit-backdrop-filter: blur(24px) saturate(1.4); }
.title-group h1 { margin: 0; font-size: 19px; letter-spacing: -0.02em; font-weight: 800; }
.title-group .sub { margin: 3px 0 0; color: var(--mut); font-size: 12.5px; }
.top-actions { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.nav-pill, .theme-btn { display: inline-flex; align-items: center; gap: 6px; padding: 7px 12px; border-radius: 10px; border: 1px solid var(--line); background: var(--opaque); color: var(--ink); text-decoration: none; font: 600 12px/1 var(--font); cursor: pointer; }
.nav-pill:hover, .theme-btn:hover { border-color: var(--acc); color: var(--acc-ink); }
.nav-pill.current { background: var(--acc); color: #fff; border-color: var(--acc); }
.meta-pill { font: 600 11px/1 var(--mono); padding: 6px 10px; border-radius: 999px; background: var(--chip); color: var(--acc-ink); }
.controls { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; padding: 10px 14px; border-radius: 14px; background: var(--glass); border: 1px solid var(--line); }
.lens-bar { display: flex; gap: 6px; flex-wrap: wrap; }
.lens-btn { border: 1px solid var(--line); background: var(--opaque); color: var(--mut); border-radius: 999px; padding: 6px 12px; font: 600 12px/1 var(--font); cursor: pointer; }
.lens-btn:hover { border-color: var(--acc); color: var(--ink); }
.lens-btn.active { background: var(--acc); color: #fff; border-color: var(--acc); }
.search-input { min-width: 240px; padding: 7px 12px; border-radius: 10px; border: 1px solid var(--line); background: var(--opaque); color: var(--ink); font: 500 12.5px/1.2 var(--font); }
.search-input:focus { outline: 2px solid var(--acc); outline-offset: 1px; }
.workspace { display: grid; grid-template-columns: minmax(0, 1fr) 310px; gap: 16px; align-items: start; }
@media (max-width: 980px) { .workspace { grid-template-columns: 1fr; } }
.canvas { display: grid; gap: 14px; }
.layer-band { padding: 16px; border-radius: 16px; background: var(--glass); border: 1px solid var(--line); box-shadow: var(--shadow); }
.layer-band[data-layer-band="gno-core"] { border-top: 3px solid var(--ok); }
.layer-band[data-layer-band="validators"] { border-top: 3px solid var(--warn); }
.layer-band[data-layer-band="wallets-sdk"] { border-top: 3px solid var(--sdk); }
.layer-band[data-layer-band="apps-memba"], .layer-band[data-layer-band="frontend"] { border-top: 3px solid var(--acc); }
.layer-band[data-layer-band="realms"] { border-top: 3px solid var(--ok); }
.layer-band h2, .edges-band h2, .inspector h2 { margin: 0 0 12px; font-size: 11.5px; font-weight: 800; text-transform: uppercase; letter-spacing: 0.07em; color: var(--mut); display: flex; align-items: center; justify-content: space-between; }
.count { font-family: var(--mono); font-weight: 700; color: var(--acc-ink); }
.node-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(225px, 1fr)); gap: 10px; }
.node-card { display: grid; gap: 6px; padding: 12px; border-radius: 12px; background: var(--opaque); border: 1px solid var(--line); cursor: pointer; transition: transform 0.14s ease, border-color 0.14s ease, opacity 0.14s ease, box-shadow 0.14s ease; }
.node-card:hover { transform: translateY(-1px); border-color: var(--acc); box-shadow: 0 6px 18px rgba(59, 91, 219, 0.12); }
.node-card.featured { border-color: var(--acc); background: linear-gradient(180deg, var(--opaque), var(--chip)); }
.node-card.core-hub { border-left: 3px solid var(--ok); }
.node-card.focused { outline: 2px solid var(--acc); outline-offset: 1px; box-shadow: 0 8px 22px rgba(59, 91, 219, 0.22); }
.node-card.dimmed { opacity: 0.34; }
.node-head { display: flex; justify-content: space-between; align-items: flex-start; gap: 8px; }
.node-title { font-weight: 750; font-size: 13px; word-break: break-word; color: var(--ink); }
.badge { font: 700 10px/1 var(--mono); padding: 3px 7px; border-radius: 999px; background: var(--chip); color: var(--acc-ink); white-space: nowrap; }
.node-card[data-layer="gno-core"] .badge, .node-card[data-layer="realms"] .badge { background: var(--ok-bg); color: var(--ok); }
.node-card[data-layer="validators"] .badge { background: var(--warn-bg); color: var(--warn); }
.node-card[data-layer="wallets-sdk"] .badge { background: var(--sdk-bg); color: var(--sdk); }
.node-desc { margin: 0; font-size: 12px; color: var(--mut); display: -webkit-box; -webkit-line-clamp: 3; -webkit-box-orient: vertical; overflow: hidden; }
.subs { display: flex; flex-wrap: wrap; gap: 4px; }
.subs code, .edge-list code { font: 500 10.5px/1.3 var(--mono); padding: 2px 6px; border-radius: 6px; background: var(--card); border: 1px solid var(--line); color: var(--ink); }
.node-foot { display: flex; justify-content: space-between; align-items: center; margin-top: 2px; }
.src-link { font: 700 11.5px/1 var(--font); color: var(--acc-ink); text-decoration: none; }
.src-link:hover { text-decoration: underline; }
.inspector { position: sticky; top: 18px; padding: 16px; border-radius: 16px; background: var(--glass); border: 1px solid var(--line); box-shadow: var(--shadow); display: grid; gap: 12px; }
.inspector-title { margin: 0; font-size: 15px; font-weight: 800; word-break: break-word; }
.inspector-desc { margin: 0; font-size: 12.5px; color: var(--mut); }
.edges-band { padding: 14px 16px; border-radius: 16px; background: var(--glass); border: 1px solid var(--line); }
.edge-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 6px; }
.edge-row { font-size: 12px; padding: 7px 10px; border-radius: 9px; background: var(--opaque); border: 1px solid var(--line); display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
.edge-row.focused { border-color: var(--acc); background: var(--chip); }
.edge-label { color: var(--mut); font-size: 11.5px; }
[hidden] { display: none !important; }
@media (prefers-reduced-motion: reduce) { .node-card { transition: none; } }
`
}

export function renderStandaloneJs() {
    return `(function () {
  var root = document.documentElement;
  var q = new URLSearchParams(window.location.search);
  var requested = q.get("theme");
  var prefersDark = window.matchMedia && window.matchMedia("(prefers-color-scheme: dark)").matches;
  root.setAttribute("data-theme", requested === "light" || requested === "dark" ? requested : (prefersDark ? "dark" : "light"));

  var activeLens = "all";
  var searchQuery = "";
  var focusedId = null;

  var themeBtn = document.getElementById("theme-toggle");
  if (themeBtn) {
    themeBtn.addEventListener("click", function () {
      var next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
      root.setAttribute("data-theme", next);
      themeBtn.textContent = next === "dark" ? "Light mode" : "Dark mode";
    });
  }

  function updateVisibility() {
    var needle = searchQuery.trim().toLowerCase();
    document.querySelectorAll(".lens-btn").forEach(function (b) {
      b.classList.toggle("active", b.dataset.lens === activeLens);
    });
    document.querySelectorAll(".node-card").forEach(function (c) {
      var lensMatch = activeLens === "all" || c.dataset.layer === activeLens || (activeLens === "samourai" && c.dataset.category === "samourai");
      var textMatch = !needle || (c.textContent || "").toLowerCase().indexOf(needle) !== -1;
      c.hidden = !(lensMatch && textMatch);
    });
    document.querySelectorAll(".layer-band").forEach(function (b) {
      var visible = b.querySelectorAll(".node-card:not([hidden])").length;
      b.hidden = visible === 0;
    });
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      var from = e.dataset.from || "";
      var to = e.dataset.to || "";
      var show = activeLens === "all" || e.dataset.layer === activeLens ||
        (activeLens === "samourai" && (from.indexOf("samouraiworld/") === 0 || to.indexOf("samouraiworld/") === 0));
      e.hidden = !show;
    });
  }

  function updateInspector(card) {
    var titleEl = document.getElementById("inspector-title");
    var descEl = document.getElementById("inspector-desc");
    var layerEl = document.getElementById("inspector-layer");
    var relEl = document.getElementById("inspector-relations");
    var linkEl = document.getElementById("inspector-link");
    if (!titleEl || !descEl || !layerEl || !relEl || !linkEl) return;

    if (!card) {
      titleEl.textContent = "Select any component";
      descEl.textContent = "Click any node to inspect its verified connections, layer, and upstream source repository.";
      layerEl.textContent = "Overview";
      relEl.textContent = "";
      linkEl.hidden = true;
      return;
    }

    var id = card.dataset.id || "";
    var titleNode = card.querySelector(".node-title");
    var descNode = card.querySelector(".node-desc");
    var linkNode = card.querySelector(".src-link");

    titleEl.textContent = titleNode ? titleNode.textContent : id;
    descEl.textContent = descNode ? descNode.textContent : "";
    layerEl.textContent = card.dataset.layer || "ecosystem";
    if (linkNode && linkNode.getAttribute("href")) {
      linkEl.setAttribute("href", linkNode.getAttribute("href"));
      linkEl.hidden = false;
    } else {
      linkEl.hidden = true;
    }

    while (relEl.firstChild) relEl.removeChild(relEl.firstChild);
    var count = 0;
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      if (e.dataset.from === id || e.dataset.to === id) {
        var li = document.createElement("li");
        li.className = "edge-row focused";
        var dir = e.dataset.from === id ? "→ " + e.dataset.to : "← " + e.dataset.from;
        var label = e.querySelector(".edge-label");
        li.textContent = dir + (label ? " · " + label.textContent : "");
        relEl.appendChild(li);
        count++;
      }
    });
    if (count === 0) {
      var empty = document.createElement("li");
      empty.className = "edge-row";
      empty.textContent = "Public ecosystem repository tracked in gnolove.";
      relEl.appendChild(empty);
    }
  }

  function applyFocus(nodeId) {
    if (!nodeId || focusedId === nodeId) {
      focusedId = null;
      document.querySelectorAll(".node-card").forEach(function (c) {
        c.classList.remove("focused");
        c.classList.remove("dimmed");
      });
      document.querySelectorAll("#canvas .edge-row").forEach(function (e) { e.classList.remove("focused"); });
      updateInspector(null);
      return;
    }
    focusedId = nodeId;
    var linked = new Set([nodeId]);
    document.querySelectorAll("#canvas .edge-row").forEach(function (e) {
      var hit = e.dataset.from === nodeId || e.dataset.to === nodeId;
      e.classList.toggle("focused", hit);
      if (hit) { linked.add(e.dataset.from); linked.add(e.dataset.to); }
    });
    var activeCard = null;
    document.querySelectorAll(".node-card").forEach(function (c) {
      var isLinked = linked.has(c.dataset.id);
      c.classList.toggle("focused", c.dataset.id === nodeId);
      c.classList.toggle("dimmed", !isLinked);
      if (c.dataset.id === nodeId) activeCard = c;
    });
    updateInspector(activeCard);
  }

  document.querySelectorAll(".lens-btn").forEach(function (btn) {
    btn.addEventListener("click", function () {
      activeLens = btn.dataset.lens || "all";
      updateVisibility();
    });
  });

  var searchInput = document.getElementById("eco-search");
  if (searchInput) {
    searchInput.addEventListener("input", function () {
      searchQuery = searchInput.value || "";
      updateVisibility();
    });
  }

  document.querySelectorAll(".node-card").forEach(function (card) {
    card.addEventListener("click", function () { applyFocus(card.dataset.id); });
    card.addEventListener("keydown", function (ev) {
      if (ev.target !== card) return;
      if (ev.key === "Enter" || ev.key === " ") {
        ev.preventDefault();
        applyFocus(card.dataset.id);
      }
    });
  });

  document.addEventListener("keydown", function (ev) {
    if (ev.key === "Escape") applyFocus(null);
  });

  var hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  if (hash.get("lens")) activeLens = hash.get("lens");
  updateVisibility();
  if (hash.get("focus")) applyFocus(hash.get("focus"));
})();
`
}

export function renderStandaloneMapHtml(model, purifier = makePurifier(), mapSlug = "gno-ecosystem") {
    const title = escapeHtml(model.meta.title)
    const subtitle = escapeHtml(model.meta.subtitle)
    const genInfo = escapeHtml(
        `${model.meta.generator.name} v${model.meta.generator.version} (${model.meta.generator.license})`
    )

    const lensesHtml = (model.meta.lenses ?? [])
        .map(
            (l, i) =>
                `<button type="button" class="lens-btn${i === 0 ? " active" : ""}" data-lens="${escapeHtml(l.id)}">${escapeHtml(l.label)}</button>`
        )
        .join("")

    const grouped = new Map()
    for (const node of model.nodes) {
        const key = node.layer || "other"
        if (!grouped.has(key)) grouped.set(key, [])
        grouped.get(key).push(node)
    }

    const sectionsHtml = Array.from(grouped.entries())
        .map(([layer, nodes]) => {
            const layerTitle = LAYER_LABELS[layer] || layer
            const cards = nodes
                .map((n) => {
                    const safeHref = sanitizeHttpsUrl(n.source || "")
                    const badge = escapeHtml(n.kind === "core-module" ? n.path : n.category || n.kind)
                    const subs = Array.isArray(n.subcomponents)
                        ? `<div class="subs">${n.subcomponents.map((s) => `<code>${escapeHtml(s)}</code>`).join(" ")}</div>`
                        : ""
                    const link = safeHref
                        ? `<a class="src-link" href="${escapeHtml(safeHref)}" target="_blank" rel="noopener noreferrer">Source ↗</a>`
                        : ""
                    const classes = ["node-card"]
                    if (n.featured) classes.push("featured")
                    if (n.kind === "core-module") classes.push("core-hub")
                    return `<article class="${classes.join(" ")}" data-id="${escapeHtml(n.id)}" data-layer="${escapeHtml(n.layer)}" data-category="${escapeHtml(n.category || "")}" tabindex="0">
  <div class="node-head"><span class="node-title">${escapeHtml(n.label)}</span><span class="badge">${badge}</span></div>
  <p class="node-desc">${escapeHtml(n.summary || n.path || "")}</p>
  ${subs}
  <div class="node-foot">${link}</div>
</article>`
                })
                .join("\n")
            return `<section class="layer-band" data-layer-band="${escapeHtml(layer)}">
  <h2><span>${escapeHtml(layerTitle)}</span><span class="count">${nodes.length}</span></h2>
  <div class="node-grid">${cards}</div>
</section>`
        })
        .join("\n")

    const edgesHtml = (model.edges ?? [])
        .map(
            (e) =>
                `<li class="edge-row" data-from="${escapeHtml(e.from)}" data-to="${escapeHtml(e.to)}" data-layer="${escapeHtml(e.layer)}"><code>${escapeHtml(e.from)}</code> → <code>${escapeHtml(e.to)}</code> <span class="edge-label">${escapeHtml(e.label)}</span></li>`
        )
        .join("\n")

    const communityDappsHtml = (model.communityDapps ?? []).length > 0
        ? `<section class="edges-band" aria-label="Community dApps published on-chain">
  <h2><span>Community dApps (On-Chain · External · Unaudited)</span><span class="count">${model.communityDapps.length}</span></h2>
  <ul class="edge-list">${model.communityDapps
      .map((d) => {
          const appHref = sanitizeHttpsUrl(d.appUrl)
          const realmHref = sanitizeHttpsUrl(d.realmUrl)
          const appLink = appHref
              ? `<a class="src-link" href="${escapeHtml(appHref)}" target="_blank" rel="noopener noreferrer">App ↗</a>`
              : ""
          const realmLink = realmHref && realmHref !== appHref
              ? ` <a class="src-link" href="${escapeHtml(realmHref)}" target="_blank" rel="noopener noreferrer">Realm ↗</a>`
              : ""
          return `<li class="edge-row"><strong>${escapeHtml(d.name)}</strong> <span class="badge">${escapeHtml(d.category)} · ${escapeHtml(d.network)}</span> <code>${escapeHtml(d.realmPath)}</code> ${appLink}${realmLink}</li>`
      })
      .join("\n")}</ul>
</section>`
        : ""

    const rawBody = `<div class="shell">
<header class="topbar">
  <div class="title-group"><h1>${title}</h1><p class="sub">${subtitle}</p></div>
  <div class="top-actions">
    <a class="nav-pill${mapSlug === "gno-ecosystem" ? " current" : ""}" href="./gno-ecosystem.html">Gno Ecosystem</a>
    <a class="nav-pill${mapSlug === "memba-platform" ? " current" : ""}" href="./memba-platform.html">Memba Platform</a>
    <a class="nav-pill" href="/os/ecosystem">Open in Memba</a>
    <button type="button" id="theme-toggle" class="theme-btn">Toggle theme</button>
    <span class="meta-pill">${genInfo}</span>
  </div>
</header>
<div class="controls">
  <nav class="lens-bar" aria-label="Architecture lenses">${lensesHtml}</nav>
  <input id="eco-search" class="search-input" type="search" placeholder="Filter repositories, modules, realms..." aria-label="Filter components" />
</div>
<div class="workspace">
  <main id="canvas" class="canvas">${sectionsHtml}
  <section class="edges-band"><h2><span>Verified Architectural Relations</span><span class="count">${(model.edges ?? []).length}</span></h2><ul class="edge-list">${edgesHtml}</ul></section>${communityDappsHtml ? `\n  ${communityDappsHtml}` : ""}
  </main>
  <aside class="inspector" aria-label="Component inspector">
    <h2><span>Inspector</span><span id="inspector-layer" class="count">Overview</span></h2>
    <h3 id="inspector-title" class="inspector-title">Select any component</h3>
    <p id="inspector-desc" class="inspector-desc">Click any node to inspect its verified connections, layer, and upstream source repository.</p>
    <a id="inspector-link" class="src-link" href="https://github.com/gnolang/gno" target="_blank" rel="noopener noreferrer" hidden>Open repository source ↗</a>
    <ul id="inspector-relations" class="edge-list"></ul>
  </aside>
</div>
</div>`

    // Mandatory DOMPurify pass on all rendered HTML markup derived from external metadata.
    const sanitizedBody = purifier.sanitize(rawBody, {
        USE_PROFILES: { html: true },
        ADD_ATTR: ["data-lens", "data-id", "data-layer", "data-category", "data-layer-band", "data-from", "data-to", "tabindex", "target", "rel", "hidden", "placeholder", "aria-label"],
        FORBID_TAGS: ["script", "iframe", "object", "embed", "form"],
        FORBID_ATTR: ["onerror", "onload", "onclick", "onmouseover", "style"],
    })

    return `<!doctype html>
<html lang="en" data-theme="light">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<meta name="referrer" content="no-referrer" />
<title>${title}</title>
<link rel="stylesheet" href="./ecosystem-map.css" />
</head>
<body>
${sanitizedBody}
<script src="./ecosystem-map.js" defer></script>
</body>
</html>
`
}

export function buildEcosystemMaps(
    snapshotPath = DEFAULT_SNAPSHOT,
    outDocsDir = OUT_DOCS_DIR,
    outMapsDir = OUT_MAPS_DIR,
    outOsDataDir = OUT_OS_DATA_DIR
) {
    const raw = JSON.parse(fs.readFileSync(snapshotPath, "utf8"))
    const validated = validateAndFilterSnapshot(raw)
    const { gnoEcosystemModel, membaOsModel } = buildArchitectureModels(validated)
    const purifier = makePurifier()

    fs.mkdirSync(outDocsDir, { recursive: true })
    fs.mkdirSync(outMapsDir, { recursive: true })
    if (outOsDataDir) fs.mkdirSync(outOsDataDir, { recursive: true })

    const gnoJson = JSON.stringify(gnoEcosystemModel, null, 2) + "\n"
    const membaJson = JSON.stringify(membaOsModel, null, 2) + "\n"

    fs.writeFileSync(path.join(outDocsDir, "gno-ecosystem.architecture.json"), gnoJson)
    fs.writeFileSync(path.join(outDocsDir, "memba-platform.architecture.json"), membaJson)
    if (outOsDataDir) {
        fs.writeFileSync(path.join(outOsDataDir, "gno-ecosystem.architecture.json"), gnoJson)
        fs.writeFileSync(path.join(outOsDataDir, "memba-platform.architecture.json"), membaJson)
    }
    fs.writeFileSync(path.join(outMapsDir, "ecosystem-map.css"), renderStandaloneCss())
    fs.writeFileSync(path.join(outMapsDir, "ecosystem-map.js"), renderStandaloneJs())
    fs.writeFileSync(path.join(outMapsDir, "gno-ecosystem.html"), renderStandaloneMapHtml(gnoEcosystemModel, purifier, "gno-ecosystem"))
    fs.writeFileSync(path.join(outMapsDir, "memba-platform.html"), renderStandaloneMapHtml(membaOsModel, purifier, "memba-platform"))

    return {
        gnoEcosystemNodes: gnoEcosystemModel.nodes.length,
        gnoEcosystemEdges: gnoEcosystemModel.edges.length,
        membaOsNodes: membaOsModel.nodes.length,
        membaOsEdges: membaOsModel.edges.length,
    }
}

if (process.argv[1] && path.resolve(process.argv[1]) === __filename) {
    const res = buildEcosystemMaps()
    console.log("Generated ecosystem maps:", JSON.stringify(res))
}
