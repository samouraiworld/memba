/**
 * sitemap — W6.3 PR2: build-time sitemap.xml generation.
 *
 * PURE module (no React, no import.meta.env at module scope) so
 * vite.config.ts can import it in the node build context: a tiny plugin
 * calls buildSitemapXml() on closeBundle and writes dist/sitemap.xml.
 *
 * Scope decision (deliberate): STATIC public routes only. The roadmap's
 * "hybrid" option (top-N DAOs/tokens fetched at build) would couple every
 * Netlify build to live-chain availability — a flaky-build tax we're not
 * paying for marginal crawl coverage; crawlers discover entity pages through
 * the listed section pages. Revisit alongside the W6.3 PR3 prerender
 * decision if entity-page indexing proves weak.
 */

/** Canonical public origin (matches index.html og:url). memba.samourai.app is
 *  being retired and redirected here (docs/DEPLOYMENT.md). */
export const SITE_ORIGIN = "https://memba.club"

/** Network prefix baked into public URLs. Bump on default-network change
 *  (single source for the sitemap AND blog.rss; runtime code derives its own).
 *
 *  ⚠️ Keep this equal to netlify.toml's VITE_GNO_CHAIN_ID. It is NOT derived
 *  from it, so a default-network change that misses this file silently
 *  publishes a sitemap + RSS feed pointing at the OLD network — which has
 *  happened (27 indexed URLs left pointing at retired test13). */
// Pearl cutover (§6 completion): moved with VITE_GNO_CHAIN_ID — the default
//  network became pearl on 2026-08-27 (#1117) and the ceremony made its realm
//  pages real, so the published sitemap/RSS follow.
//
// 2026-09-17 → 2026-09-23 this pin stayed `pearl` ON PURPOSE while the
//  landing network was already `mainnet` (mainnet had no Memba realms yet, so
//  indexing it would have advertised empty pages).
//
// Mainnet cutover (2026-09-23): moved to "mainnet" — pearl is shut down (a
//  sitemap naming it would advertise a dead chain, the test13 failure again),
//  Memba's wave-1 realms are live on gnoland-1, and the pin is equal to
//  netlify.toml's VITE_GNO_CHAIN_ID again.
export const SITEMAP_NETWORK = "mainnet"

/**
 * Public, indexable, STATIC routes (network-relative). Auth-gated pages
 * (dashboard, multisig, settings…) and parameterized detail pages are
 * deliberately excluded. Keep in sync with lib/routeMeta.ts sections.
 */
export const SITEMAP_PATHS: readonly string[] = [
    "/",
    "/dao",
    "/tokens",
    "/directory",
    "/validators",
    "/validators/hacker",
    "/usage",
    "/marketplace",
    "/quests",
    "/feed",
    "/leaderboard",
    "/gnolove",
    "/gnolove/repositories",
    "/changelogs",
    "/extensions",
    "/blog",
    "/feedback",
]

function escapeXml(s: string): string {
    return s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
}

/** A dynamic sitemap entry with its own lastmod (e.g. a blog article: the
 *  article date is a truthful lastmod, unlike the build date). */
export interface SitemapEntry {
    /** network-relative path, e.g. "/blog/inside-memba" */
    path: string
    /** ISO date (YYYY-MM-DD); falls back to the build-wide lastmod */
    lastmod?: string
}

/** Render the sitemap XML. `lastmod` = ISO date (YYYY-MM-DD), injected by the
 *  caller (the build plugin passes the build date). `extra` appends dynamic
 *  entries (blog articles) after the static routes, each with its own lastmod. */
export function buildSitemapXml(
    origin: string = SITE_ORIGIN,
    network: string = SITEMAP_NETWORK,
    paths: readonly string[] = SITEMAP_PATHS,
    lastmod?: string,
    extra: readonly SitemapEntry[] = [],
): string {
    const entries: SitemapEntry[] = [
        ...paths.map(p => ({ path: p, lastmod })),
        ...extra.map(e => ({ path: e.path, lastmod: e.lastmod ?? lastmod })),
    ]
    const urls = entries.map(({ path, lastmod: mod }) => {
        const loc = escapeXml(`${origin}/${network}${path === "/" ? "/" : path}`)
        return [
            "  <url>",
            `    <loc>${loc}</loc>`,
            ...(mod ? [`    <lastmod>${mod}</lastmod>`] : []),
            "  </url>",
        ].join("\n")
    })
    return [
        '<?xml version="1.0" encoding="UTF-8"?>',
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">',
        ...urls,
        "</urlset>",
        "",
    ].join("\n")
}
