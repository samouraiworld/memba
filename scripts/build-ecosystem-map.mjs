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

const frontendRequire = createRequire(path.join(REPO_ROOT, "frontend", "package.json"))
const { JSDOM } = frontendRequire("jsdom")
const createDOMPurify = frontendRequire("dompurify")

const REPO_ID_RE = /^[A-Za-z0-9][A-Za-z0-9-]{0,99}\/[A-Za-z0-9._-]{1,100}$/
const ALLOWED_CATEGORIES = new Set(["core", "samourai", "gnoverse", "onbloc", "partner", "community"])
const ALLOWED_STATUSES = new Set(["active", "inactive", "unavailable"])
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

    return {
        snapshot,
        publicRepos: Array.from(allowlist.values()),
        relations,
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
    const { snapshot, publicRepos, relations } = validated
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

export function renderStandaloneMapHtml(model, purifier = makePurifier()) {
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
            const cards = nodes
                .map((n) => {
                    const safeHref = sanitizeHttpsUrl(n.source || "")
                    const badge = escapeHtml(n.kind === "core-module" ? n.path : n.category || n.kind)
                    const subs = Array.isArray(n.subcomponents)
                        ? `<div class="subs">${n.subcomponents.map((s) => `<code>${escapeHtml(s)}</code>`).join(" ")}</div>`
                        : ""
                    const link = safeHref
                        ? `<a class="src-link" href="${escapeHtml(safeHref)}" target="_blank" rel="noopener noreferrer">source</a>`
                        : ""
                    return `<article class="node-card${n.featured ? " featured" : ""}" data-id="${escapeHtml(n.id)}" data-layer="${escapeHtml(n.layer)}" data-category="${escapeHtml(n.category || "")}" tabindex="0">
  <div class="node-head"><span class="node-title">${escapeHtml(n.label)}</span><span class="badge">${badge}</span></div>
  <p class="node-desc">${escapeHtml(n.summary || n.path || "")}</p>
  ${subs}
  <div class="node-foot">${link}</div>
</article>`
                })
                .join("\n")
            return `<section class="layer-band" data-layer-band="${escapeHtml(layer)}">
  <h2>${escapeHtml(layer)} <span class="count">(${nodes.length})</span></h2>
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

    const rawBody = `<header class="top">
  <div><h1>${title}</h1><p class="sub">${subtitle}</p></div>
  <div class="meta-pill">${genInfo}</div>
</header>
<nav class="lens-bar" aria-label="Architecture lenses">${lensesHtml}</nav>
<main id="canvas">${sectionsHtml}
<section class="edges-band"><h2>Verified Architectural Relations (${(model.edges ?? []).length})</h2><ul class="edge-list">${edgesHtml}</ul></section>
</main>`

    // Mandatory DOMPurify pass on all rendered HTML markup derived from external metadata.
    const sanitizedBody = purifier.sanitize(rawBody, {
        USE_PROFILES: { html: true },
        ADD_ATTR: ["data-lens", "data-id", "data-layer", "data-category", "data-layer-band", "data-from", "data-to", "tabindex", "target", "rel"],
        FORBID_TAGS: ["script", "iframe", "object", "embed", "form"],
        FORBID_ATTR: ["onerror", "onload", "onclick", "onmouseover", "style"],
    })

    // Minimal opaque-origin safe interaction script (zero network calls, zero eval, zero innerHTML).
    const interactionScript = `(function(){
  var q = new URLSearchParams(window.location.search);
  var t = q.get("theme");
  if (t === "light" || t === "dark") document.documentElement.setAttribute("data-theme", t);
  function applyLens(lens) {
    document.querySelectorAll(".lens-btn").forEach(function(b){ b.classList.toggle("active", b.dataset.lens === lens); });
    document.querySelectorAll(".node-card").forEach(function(c){
      var show = lens === "all" || c.dataset.layer === lens || (lens === "samourai" && c.dataset.category === "samourai");
      c.hidden = !show;
    });
    document.querySelectorAll(".layer-band").forEach(function(b){
      var visible = b.querySelectorAll(".node-card:not([hidden])").length;
      b.hidden = visible === 0;
    });
    document.querySelectorAll(".edge-row").forEach(function(e){
      var show = lens === "all" || e.dataset.layer === lens || (lens === "samourai" && (e.dataset.from.indexOf("samouraiworld/") === 0 || e.dataset.to.indexOf("samouraiworld/") === 0));
      e.hidden = !show;
    });
  }
  function applyFocus(nodeId) {
    var linked = new Set([nodeId]);
    document.querySelectorAll(".edge-row").forEach(function(e){
      var hit = e.dataset.from === nodeId || e.dataset.to === nodeId;
      e.classList.toggle("focused", hit);
      if (hit) { linked.add(e.dataset.from); linked.add(e.dataset.to); }
    });
    document.querySelectorAll(".node-card").forEach(function(c){
      c.classList.toggle("focused", linked.has(c.dataset.id));
    });
  }
  document.querySelectorAll(".lens-btn").forEach(function(btn){
    btn.addEventListener("click", function(){ applyLens(btn.dataset.lens); });
  });
  document.querySelectorAll(".node-card").forEach(function(card){
    card.addEventListener("click", function(){ applyFocus(card.dataset.id); });
  });
  var hash = new URLSearchParams(window.location.hash.replace(/^#/, ""));
  if (hash.get("lens")) applyLens(hash.get("lens"));
  if (hash.get("focus")) applyFocus(hash.get("focus"));
})();`

    return `<!doctype html>
<html lang="en" data-theme="dark">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<meta name="referrer" content="no-referrer" />
<title>${title}</title>
<style>
:root{--bg:#0b0f14;--panel:#121923;--card:#16202e;--border:#263447;--text:#e6edf5;--muted:#93a4b8;--accent:#38bdf8;--focus:#22c55e}
:root[data-theme="light"]{--bg:#f8fafc;--panel:#ffffff;--card:#f1f5f9;--border:#cbd5e1;--text:#0f172a;--muted:#475569;--accent:#0284c7;--focus:#16a34a}
*{box-sizing:border-box}body{margin:0;padding:16px;font:14px/1.45 ui-sans-serif,system-ui,-apple-system,sans-serif;background:var(--bg);color:var(--text)}
.top{display:flex;justify-content:space-between;align-items:flex-start;gap:12px;flex-wrap:wrap;padding-bottom:12px;border-bottom:1px solid var(--border)}
h1{margin:0;font-size:18px}.sub{margin:4px 0 0;color:var(--muted);font-size:12px}.meta-pill{font-size:11px;padding:4px 8px;border:1px solid var(--border);border-radius:999px;color:var(--muted)}
.lens-bar{display:flex;gap:8px;flex-wrap:wrap;margin:12px 0}.lens-btn{background:var(--panel);color:var(--text);border:1px solid var(--border);border-radius:6px;padding:6px 10px;cursor:pointer;font-size:12px}
.lens-btn.active{border-color:var(--accent);color:var(--accent);font-weight:600}
.layer-band{margin:16px 0;padding:12px;background:var(--panel);border:1px solid var(--border);border-radius:10px}
.layer-band h2,.edges-band h2{margin:0 0 10px;font-size:13px;text-transform:uppercase;letter-spacing:.05em;color:var(--muted)}.count{font-weight:400}
.node-grid{display:grid;grid-template-columns:repeat(auto-fill,minmax(240px,1fr));gap:10px}
.node-card{background:var(--card);border:1px solid var(--border);border-radius:8px;padding:10px;cursor:pointer}
.node-card.featured{border-color:var(--accent)}.node-card.focused{outline:2px solid var(--focus)}
.node-head{display:flex;justify-content:space-between;gap:8px;align-items:center}.node-title{font-weight:600;font-size:13px;word-break:break-word}
.badge{font-size:10px;padding:2px 6px;border-radius:4px;border:1px solid var(--border);color:var(--muted);white-space:nowrap}
.node-desc{margin:6px 0;font-size:12px;color:var(--muted)}.subs{display:flex;flex-wrap:wrap;gap:4px;margin:6px 0}
.subs code,.edge-list code{font-size:11px;background:var(--panel);padding:1px 5px;border-radius:4px;border:1px solid var(--border)}
.src-link{font-size:11px;color:var(--accent);text-decoration:none}
.edges-band{margin:16px 0;padding:12px;background:var(--panel);border:1px solid var(--border);border-radius:10px}
.edge-list{list-style:none;margin:0;padding:0;display:grid;gap:6px}.edge-row{font-size:12px;padding:4px 6px;border-radius:4px}.edge-row.focused{background:var(--card);border-left:3px solid var(--focus)}
.edge-label{color:var(--muted)}[hidden]{display:none !important}
</style>
</head>
<body>
${sanitizedBody}
<script>${interactionScript}</script>
</body>
</html>
`
}

export function buildEcosystemMaps(snapshotPath = DEFAULT_SNAPSHOT, outDocsDir = OUT_DOCS_DIR, outMapsDir = OUT_MAPS_DIR) {
    const raw = JSON.parse(fs.readFileSync(snapshotPath, "utf8"))
    const validated = validateAndFilterSnapshot(raw)
    const { gnoEcosystemModel, membaOsModel } = buildArchitectureModels(validated)
    const purifier = makePurifier()

    fs.mkdirSync(outDocsDir, { recursive: true })
    fs.mkdirSync(outMapsDir, { recursive: true })

    fs.writeFileSync(path.join(outDocsDir, "gno-ecosystem.architecture.json"), JSON.stringify(gnoEcosystemModel, null, 2) + "\n")
    fs.writeFileSync(path.join(outDocsDir, "memba-platform.architecture.json"), JSON.stringify(membaOsModel, null, 2) + "\n")
    fs.writeFileSync(path.join(outMapsDir, "gno-ecosystem.html"), renderStandaloneMapHtml(gnoEcosystemModel, purifier))
    fs.writeFileSync(path.join(outMapsDir, "memba-platform.html"), renderStandaloneMapHtml(membaOsModel, purifier))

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
