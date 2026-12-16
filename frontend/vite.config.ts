import { execFileSync } from 'node:child_process'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { defineConfig } from 'vitest/config'
import { loadEnv, type PluginOption } from 'vite'
import react from '@vitejs/plugin-react'
import { VitePWA } from 'vite-plugin-pwa'
import { sentryVitePlugin } from '@sentry/vite-plugin'
import { readFileSync, writeFileSync, mkdirSync, copyFileSync } from 'node:fs'
import { assertNotesChainContext, assertSafeFlags, assertSecureApiUrls, shouldEnforceFlagGate } from './src/lib/safeFlags'
import { assertOsFlagAllowed } from './src/os/osBuildGate'
import { localNetworkEnabled, withLocalRpcInCsp } from './src/lib/localNetwork'
import { htmlWithKeycloakOrigin, keycloakOriginFromEnv } from './scripts/keycloakCsp.mjs'
import { osIdentityAllowed, osSiteHtml, osManifest, OS_BRAND_FILES, OS_BRAND_PATH, OS_ORIGIN, osDevIconsEnabled, osIconHtml, osDevBrandFile } from './src/os/osSiteIdentity'
import { buildSitemapXml, SITE_ORIGIN, SITEMAP_NETWORK } from './src/lib/sitemap'
import { readdirSync } from 'node:fs'
import { parseBlogArticles, buildRssXml } from './src/lib/blogParser'
import { staticBlogArticleHtml } from './src/lib/staticBlogHtml'
import { parseChangelogMarkdown } from './src/lib/changelog'

import { professionalBrandHtml } from './src/lib/proBrand'

const pkg = JSON.parse(readFileSync('./package.json', 'utf-8'))
const CHANGELOG_MODULE = 'virtual:memba-changelog'
const CHANGELOG_RESOLVED = '\0' + CHANGELOG_MODULE
const CHANGELOG_PATH = fileURLToPath(new URL('../CHANGELOG.md', import.meta.url))

/** Ship only the rendered digest; the full Markdown stays in the repository. */
function changelogDigestPlugin(): PluginOption {
  return {
    name: 'memba-changelog-digest',
    resolveId(id) { return id === CHANGELOG_MODULE ? CHANGELOG_RESOLVED : undefined },
    load(id) {
      if (id !== CHANGELOG_RESOLVED) return undefined
      this.addWatchFile(CHANGELOG_PATH)
      const entries = parseChangelogMarkdown(readFileSync(CHANGELOG_PATH, 'utf-8'))
      return `export default ${JSON.stringify(entries)};`
    },
  }
}

function buildIdentityPlugin(): PluginOption {
  let commit = process.env.COMMIT_REF || ''
  if (!commit) {
    try { commit = execFileSync('git', ['rev-parse', 'HEAD'], { encoding: 'utf8' }).trim() }
    catch { commit = 'unknown' }
  }
  return {
    name: 'memba-build-identity',
    apply: 'build',
    generateBundle(_options, bundle) {
      const entry = Object.values(bundle).find(file => file.type === 'chunk' && file.isEntry && file.name === 'index')?.fileName
      this.emitFile({ type: 'asset', fileName: 'build-info.json', source: JSON.stringify({ version: pkg.version, commit, entry }) })
    },
  }
}

// Build-time fund-flag safety gate — fails `vite build` (CI AND the Netlify
// build) if a safety-gated VITE_ENABLE_* flag resolves to "true" from any source
// (.env files or process.env / Netlify dashboard vars). Replaces the old CI
// `.env.example` grep, which never saw the prod build's env. See src/lib/safeFlags.ts.
function safeFlagsPlugin(): PluginOption {
  return {
    name: 'memba-safe-flags',
    config(_config, { command, mode }) {
      // Public Notes writes only from the production context, previews included (see safeFlags.ts).
      assertNotesChainContext({ ...process.env, ...loadEnv(mode, '..', 'VITE_') }, process.env.CONTEXT)
      // Netlify sets CONTEXT (production / deploy-preview / branch-deploy); CI/local
      // leave it unset. Enforce on CI + the production build, skip ephemeral previews.
      if (shouldEnforceFlagGate(command, process.env.CONTEXT)) {
        assertSafeFlags({ ...process.env, ...loadEnv(mode, '..', 'VITE_') })
        // Backends over https only: an http one is blocked as mixed content on the live site.
        assertSecureApiUrls({ ...process.env, ...loadEnv(mode, '..', 'VITE_') })
        // Memba OS may only ship on the beta site (see src/os/osBuildGate.ts).
        assertOsFlagAllowed({ ...process.env, ...loadEnv(mode, '..', 'VITE_') })
      }
    },
  }
}

// Keep review assets and production defaults separate until release activation.
function professionalBrandPlugin(): PluginOption {
  let enabled = false
  let outDir = 'dist'
  return {
    name: 'memba-professional-brand',
    configResolved(config) { outDir = resolve(config.root, config.build.outDir) },
    config(_config, { mode }) {
      enabled = ({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }).VITE_ENABLE_PRO_APP === 'true'
    },
    transformIndexHtml(html, ctx) { return enabled && !ctx.filename.includes('/labs/') ? professionalBrandHtml(html) : html },
    writeBundle() {
      if (!enabled) return
      // Existing manifest URLs remain stable; only this preview build adopts the approved artwork.
      for (const [source, destination] of [
        ['icon-512.png', 'icons/icon-512.png'], ['maskable-512.png', 'icons/maskable-512.png'],
        ['apple-touch-icon.png', 'apple-touch-icon.png'], ['favicon-32.png', 'memba-icon.png'],
      ]) copyFileSync(`public/brand/folded-m/${source}`, `${outDir}/${destination}`)
    },
  }
}

// Emit stable URLs from committed source art only for an explicitly allowed beta build.
// The dev server builds no artifact: with Memba OS on, it serves the same favicon URLs
// straight from the source art, so /os never shows the classic icon locally.
function osIdentityPlugin(mode: string): PluginOption {
  const env = { ...loadEnv(mode, '..', 'VITE_'), ...process.env }
  const enabled = osIdentityAllowed(env)
  const devIcons = osDevIconsEnabled(env)
  return {
    name: 'beta-site-identity',
    configureServer(server) {
      if (!devIcons) return
      server.middlewares.use(OS_BRAND_PATH, (req, res, next) => {
        const name = osDevBrandFile(req.url)
        if (!name) return next()
        res.setHeader('Content-Type', name.endsWith('.svg') ? 'image/svg+xml' : 'image/png')
        res.end(readFileSync(new URL(`./src/os/brand/${name}`, import.meta.url)))
      })
    },
    transformIndexHtml(html, ctx) {
      if (ctx.filename.includes('/labs/')) return html
      if (ctx.server) return devIcons ? osIconHtml(html) : html
      return enabled ? osSiteHtml(html) : html
    },
    generateBundle() {
      if (!enabled) return
      for (const name of OS_BRAND_FILES) {
        this.emitFile({ type: 'asset', fileName: `brand/os/${name}`, source: readFileSync(new URL(`./src/os/brand/${name}`, import.meta.url)) })
      }
    },
  }
}

// W6.3 PR2: emit dist/sitemap.xml at build (static public routes; see
// src/lib/sitemap.ts for the deliberate static-only scope decision).
// robots.txt is a static file in public/ and needs no plugin.
function sitemapPlugin(mode: string): PluginOption {
  let outDir = 'dist'
  let blogDir = 'content/blog'
  const osBuild = osIdentityAllowed({ ...loadEnv(mode, '..', 'VITE_'), ...process.env })
  return {
    name: 'memba-sitemap',
    configResolved(config) {
      outDir = resolve(config.root, config.build.outDir)
      blogDir = resolve(config.root, 'content/blog')
    },
    apply: 'build',
    closeBundle() {
      const lastmod = new Date().toISOString().slice(0, 10)
      mkdirSync(outDir, { recursive: true })
      // W6.4: blog articles from content/blog feed BOTH the RSS feed and the
      // sitemap's per-article entries (article date = truthful lastmod).
      const files: Record<string, string> = {}
      // A missing/unreadable article is a broken publish, not an empty feed.
      // The committed blog directory is required by both the app and RSS.
      for (const f of readdirSync(blogDir)) {
        if (f.endsWith('.md')) files[f] = readFileSync(resolve(blogDir, f), 'utf-8')
      }
      const articles = parseBlogArticles(files)
      if (articles.length !== Object.keys(files).length) throw new Error('Invalid blog article front matter')
      const slugs = new Set<string>()
      for (const article of articles) {
        if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(article.slug) || slugs.has(article.slug)) {
          throw new Error(`Invalid or duplicate blog slug: ${article.slug}`)
        }
        slugs.add(article.slug)
      }
      const sitemap = osBuild
        ? buildSitemapXml(OS_ORIGIN, 'os', ['/', '/news', '/news/changelogs'], lastmod,
            articles.map(a => ({ path: `/news/${a.slug}`, lastmod: a.updated ?? a.date })))
        : buildSitemapXml(undefined, undefined, undefined, lastmod,
            articles.map(a => ({ path: `/blog/${a.slug}`, lastmod: a.updated ?? a.date })))
      writeFileSync(`${outDir}/sitemap.xml`, sitemap)
      if (osBuild) writeFileSync(`${outDir}/robots.txt`, `# Memba OS — ${OS_ORIGIN}\nUser-agent: *\nAllow: /\n\nSitemap: ${OS_ORIGIN}/sitemap.xml\n`)
      writeFileSync(`${outDir}/blog.rss`, buildRssXml(osBuild ? `${OS_ORIGIN}/os/news` : `${SITE_ORIGIN}/${SITEMAP_NETWORK}/blog`, articles))
      // Netlify serves committed article shells before its SPA catch-all. The
      // React app still renders their bodies, while no-JS crawlers receive the
      // article identity directly in the HTTP response.
      const index = readFileSync(resolve(outDir, 'index.html'), 'utf-8')
      for (const article of articles) {
        const classicDir = resolve(outDir, SITEMAP_NETWORK, 'blog', article.slug)
        mkdirSync(classicDir, { recursive: true })
        // On Memba OS builds the classic address opens the News window: that page is the canonical one.
        writeFileSync(resolve(classicDir, 'index.html'), staticBlogArticleHtml(index, article,
          osBuild ? `${OS_ORIGIN}/os/news/${article.slug}` : `${SITE_ORIGIN}/${SITEMAP_NETWORK}/blog/${article.slug}`))
        if (osBuild) {
          const osDir = resolve(outDir, 'os/news', article.slug)
          mkdirSync(osDir, { recursive: true })
          writeFileSync(resolve(osDir, 'index.html'), staticBlogArticleHtml(index, article,
            `${OS_ORIGIN}/os/news/${article.slug}`))
        }
      }
    },
  }
}

// Memba OS's self-hosted Manrope and Chakra Petch (src/os/fonts/*.woff2) is only reached via a
// dynamic import() gated on OS_ENABLED, but Vite's CSS plugin emits url()
// assets at transform time — before tree-shaking drops the (now orphaned)
// dead OS chunk — so the fonts leak into a flag-off build as unreferenced
// files. See the assetsInlineLimit override below.
const osEnabledFor = (mode: string) => ({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }).VITE_MEMBA_OS === 'true'
const gnotifEnabledFor = (mode: string) => osEnabledFor(mode) && ({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }).VITE_ENABLE_GNOTIF_LAB === 'true'
const evmEnabledFor = (mode: string) => ({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }).VITE_ENABLE_EVM === 'true'

// https://vite.dev/config/
// Dev server only: the local gnodev network (VITE_ENABLE_LOCAL_NETWORK,
// src/lib/localNetwork.ts) reads http://localhost:26657, which index.html's CSP
// (the policy `vite dev` enforces) does not list. Builds and netlify.toml never
// carry it.
function localNetworkCspPlugin(mode: string): PluginOption {
  const env = { ...loadEnv(mode, '..', 'VITE_'), ...process.env }
  const enabled = localNetworkEnabled(mode, env.VITE_ENABLE_LOCAL_NETWORK)
  return {
    name: 'memba-local-network-csp',
    apply: 'serve',
    transformIndexHtml(html) { return enabled ? withLocalRpcInCsp(html) : html },
  }
}

// index.html's CSP lists the Keycloak origin of this build's VITE_KEYCLOAK_URL
// (a staging realm, for example), or none when accounts are off (any of the
// three VITE_KEYCLOAK_* unset). The deployed
// netlify.toml CSP gets the same origin from netlify/plugins/keycloak-csp.
function keycloakCspPlugin(mode: string): PluginOption {
  let origin: string | null = null
  return {
    name: 'memba-keycloak-csp',
    config(_config, { command }) {
      const env = { ...loadEnv(mode, '..', 'VITE_'), ...process.env }
      origin = keycloakOriginFromEnv(env, { requireHttps: command === 'build' })
      // The Netlify build plugin reads only process.env (the Netlify UI), not
      // .env files: both CSPs must name the same origin.
      if (process.env.NETLIFY === 'true' && keycloakOriginFromEnv(process.env, { requireHttps: true }) !== origin) {
        throw new Error('VITE_KEYCLOAK_* must be set in the Netlify UI, not in .env files: the netlify.toml CSP would not list the Keycloak origin')
      }
    },
    transformIndexHtml(html, ctx) { return ctx.filename.includes('/labs/') ? html : htmlWithKeycloakOrigin(html, origin) },
  }
}

export default defineConfig(({ mode }) => { const evmBuild = evmEnabledFor(mode); return {
  envDir: '..', // Load .env from repo root (where all VITE_* vars live)
  // EVM builds only: api-kit's Node-only `import("node-fetch")` resolves to the browser's fetch,
  // so node-fetch and its Node HTTP stack never ship (lib/chain/evm/safe/nodeFetch.browser.ts).
  resolve: evmBuild ? { alias: [{ find: /^node-fetch$/, replacement: fileURLToPath(new URL('./src/lib/chain/evm/safe/nodeFetch.browser.ts', import.meta.url)) }] } : undefined,
  define: {
    __APP_VERSION__: JSON.stringify(pkg.version),
  },
  // EVM dev servers pre-bundle the adapter's libraries at start: discovered on first use
  // instead, they make Vite reload the page mid-test (the cold-start flake of e2e/os/os-evm).
  // They keep that pre-bundle in a cache of their own: the e2e servers run side by side, and
  // a different pre-bundle written to the shared node_modules/.vite replaced the dependency
  // files the flag-off servers were serving, so their pages broke mid-test.
  optimizeDeps: evmBuild ? { include: ['viem', 'viem/chains', '@wagmi/core'] } : undefined,
  cacheDir: evmBuild ? 'node_modules/.vite-evm' : undefined,
  build: {
    sourcemap: true, // Required for Sentry source map uploads
    assetsInlineLimit: osEnabledFor(mode) ? undefined : (filePath: string) => /(manrope|chakra-petch)-latin-\d+-normal\.woff2$/.test(filePath) || undefined,
    rollupOptions: {
      // Preserve the index entry used by bundle budgets; omit the lab from ordinary builds.
      input: { index: resolve('index.html'), ...(gnotifEnabledFor(mode) ? { gnotif: resolve('labs/gnotif/index.html') } : {}) },
      output: {
        // Function form (BARRICADE 3D, PR-0c): unlike the object form, a module is
        // grouped ONLY when it is actually in the graph — so three / react-three-fiber
        // land in `vendor-three` EXCLUSIVELY via the lazy Barricade3D import (async),
        // never force-bundled into the eager graph the way object-form roots would be.
        // The Workbox precache-exclusion + bundle CI gate below keep it isolated
        // end-to-end. The other groups replicate the previous long-lived vendor chunks.
        manualChunks(id) {
          // EVM builds only (VITE_ENABLE_EVM). Vite's preload helper is imported by every module
          // with a lazy import(), viem's included, and a manual chunk takes its modules'
          // dependencies with it: without a home of its own the helper followed viem into
          // vendor-evm, which every eager chunk then imported. It lives with React, loaded first.
          // A flag-off build names no EVM chunk at all (Rollup would emit it empty), so its
          // output stays as it was.
          if (evmBuild && id.includes('vite/preload-helper')) return 'vendor-react'
          if (!id.includes('node_modules')) return
          if (/[\\/]node_modules[\\/](three|@react-three)[\\/]/.test(id)) return 'vendor-three'
          // EVM network adapter (VITE_ENABLE_EVM): lazy-only, same firewall as three (check:bundle:evm).
          if (evmBuild && /[\\/]node_modules[\\/](viem|wagmi|@wagmi|ox|abitype|mipd|isows)[\\/]/.test(id)) return 'vendor-evm'
          // Safe{Core} SDK (lib/chain/evm/safe/sdk.ts), loaded when a Safe screen first needs it:
          // its own lazy chunk so connecting a wallet never downloads it (check:bundle:safe). The
          // asn1 / @peculiar modules are protocol-kit's passkey support, used by nothing else.
          if (evmBuild && /[\\/]node_modules[\\/](@safe-global|@peculiar|asn1js|pvtsutils|pvutils)[\\/]/.test(id)) return 'vendor-safe'
          if (/[\\/]node_modules[\\/](react|react-dom|react-router|react-router-dom|@remix-run[\\/]router|scheduler)[\\/]/.test(id)) return 'vendor-react'
          if (/[\\/]node_modules[\\/]@phosphor-icons[\\/]/.test(id)) return 'vendor-ui'
          if (/[\\/]node_modules[\\/]@sentry[\\/]/.test(id)) return 'vendor-sentry'
          if (/[\\/]node_modules[\\/](@connectrpc|@bufbuild)[\\/]/.test(id)) return 'vendor-rpc'
        },
        // `index-*.js` is the entry: the CI bundle budget measures it by that name. A lazy
        // chunk Rollup names after an `index.ts` barrel (hooks/gnolove) must not share it.
        chunkFileNames: (chunk) => `assets/${chunk.name === 'index' ? 'chunk' : '[name]'}-[hash].js`,
      },
    },
  },
  plugins: [
    react(),
    changelogDigestPlugin(),
    safeFlagsPlugin(),
    buildIdentityPlugin(),
    sitemapPlugin(mode),
    professionalBrandPlugin(),
    osIdentityPlugin(mode),
    localNetworkCspPlugin(mode),
    keycloakCspPlugin(mode),
    // PWA: installable manifest + Workbox service worker. SW is OFF in dev
    // (devOptions.enabled:false) so it never affects dev / Playwright / tests.
    // Colors track the real app canvas (--color-k-bg dark = #000000), not a
    // separate brand value, to stay aligned with the §13 design system.
    VitePWA({
      // Keep the old tab on its current build until the user chooses to reload.
      registerType: 'prompt',
      devOptions: { enabled: false },
      includeAssets: osIdentityAllowed({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }) ? [] : ['apple-touch-icon.png'],
      manifest: osIdentityAllowed({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }) ? osManifest : {
        name: 'Memba',
        short_name: 'Memba',
        id: '/',
        start_url: '/',
        scope: '/',
        display: 'standalone',
        background_color: '#000000',
        theme_color: '#000000',
        description: 'Gno-native multisig wallet and DAO governance.',
        icons: [
          ...(({ ...loadEnv(mode, '..', 'VITE_'), ...process.env }).VITE_ENABLE_PRO_APP === 'true' ? [] : [{ src: '/icons/icon-192.png', sizes: '192x192', type: 'image/png' }]),
          { src: '/icons/icon-512.png', sizes: '512x512', type: 'image/png' },
          { src: '/icons/maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
      },
      workbox: {
        navigateFallback: '/index.html',
        // keycloak-js frames /silent-check-sso.html for the silent sign-in check: it needs the real file, not the app shell,
        // and it is never precached (globIgnores), so its framing headers always come fresh from the edge function.
        navigateFallbackDenylist: [/^\/labs\/gnotif(?:\/|$)/, /^\/maps(?:\/|$)/, /^\/silent-check-sso(?:\.html)?$/],
        globPatterns: ['**/*.{js,css,html,woff2}'],
        // The BARRICADE 3D renderer chunk is precache-EXCLUDED: globPatterns above
        // precaches **/*.js ≤4MB, so without this every user — including 2D-mode
        // users who never load three — would download the ~300-360KB three stack on
        // SW install. It is fetched on demand and cached at runtime (below) instead.
        // Wired ahead of the renderer: the vendor-three chunk itself is created when
        // the 3D renderer lands and lazily imports three.
        // Review-only brand specimens should not enter the production offline precache.
        // sw-retire.js is the retired classic host's service-worker kill switch, never part of this app.
        globIgnores: ['**/vendor-three-*.js', '**/FpsPreview-*.js', '**/FpsScene-*.js', '**/FpsPreview-*.css', '**/vendor-evm-*.js', '**/vendor-safe-*.js', '**/privateNotes-*.js', '**/privateNotes-*.css', '**/brand/folded-m/**', `${SITEMAP_NETWORK}/blog/**`, 'os/news/**', 'sw-retire.js', 'labs/gnotif/**', 'silent-check-sso.html'],
        // recharts/jspdf chunks are large; allow them into the precache.
        maximumFileSizeToCacheInBytes: 4 * 1024 * 1024,
        runtimeCaching: [
          { urlPattern: /\/fonts\//, handler: 'CacheFirst', options: { cacheName: 'fonts' } },
          // The precache-excluded 3D chunk: cache-on-first-use so repeat 3D sessions
          // stay offline-capable without burdening the install-time precache.
          { urlPattern: /vendor-three-.*\.js$/, handler: 'StaleWhileRevalidate', options: { cacheName: 'barricade-3d' } },
          // NEVER cache auth/tx / RPC writes — always hit the network.
          { urlPattern: ({ url }) => url.pathname.startsWith('/memba.v1.'), handler: 'NetworkOnly' },
        ],
      },
    }),
    // Sentry source map upload — only in production builds with auth token
    ...(process.env.SENTRY_AUTH_TOKEN
      ? [
        sentryVitePlugin({
          org: "samourai-coop",
          project: "memba",
          url: "https://sentry.samourai.pro",
          authToken: process.env.SENTRY_AUTH_TOKEN,
          release: {
            name: `memba@${pkg.version}`,
          },
          sourcemaps: {
            filesToDeleteAfterUpload: ["./dist/**/*.map"],
          },
          telemetry: false,
        }),
      ]
      : []),
  ],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/test/setup.ts'],
    exclude: ['e2e/**', 'node_modules/**', '.netlify/**'],
    // MUST stay strictly greater than the `asyncUtilTimeout` set in
    // `src/test/setup.ts` (5s), with room to spare for the work a test does
    // BEFORE its first `waitFor`. Vitest's own default is 5000ms — exactly
    // equal to that async budget — which made the headroom setup.ts grants
    // unusable: the enclosing test timeout fires at the same instant, so a
    // `waitFor` could never actually spend the 5s it was promised, and any
    // pre-`waitFor` cost came straight out of it.
    //
    // That is a full-suite-only failure mode. `vitest run` loads 480+ files at
    // once and a test that dynamically imports a heavy component graph inside
    // its body pays the transform+eval cost against this budget: measured at
    // 3149ms for DAOsTab.test.tsx's `await import("./DAOsTab")` under load,
    // leaving <1.9s for a render that needs 97ms. The same file imports in
    // milliseconds when run alone, so the test passed in isolation and failed
    // in the suite — as did SpaceInvadersPauseReplay.test.tsx, on load alone.
    //
    // 15s keeps a genuine hang failing fast AND makes it fail through
    // testing-library's error (which dumps the DOM) instead of a bare,
    // undiagnosable "Test timed out in 5000ms".
    testTimeout: 15_000,
  },
  server: {
    port: 5173,
    proxy: {
      '/api/radio-meta': { target: 'https://gnoradio.xyz', changeOrigin: true, rewrite: path => path.replace('/api/radio-meta', '/api/meta') },
      '/memba.v1.MultisigService': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
      '/github/oauth': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
}
})
