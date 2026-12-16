import test from "node:test"
import assert from "node:assert/strict"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"
import { fileURLToPath } from "node:url"
import { createRequire } from "node:module"
import {
    validateAndFilterSnapshot,
    buildArchitectureModels,
    renderStandaloneMapHtml,
    buildEcosystemMaps,
} from "./build-ecosystem-map.mjs"

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const frontendRequire = createRequire(path.resolve(__dirname, "..", "frontend", "package.json"))
const { JSDOM } = frontendRequire("jsdom")
const REPO_ROOT = path.resolve(__dirname, "..")
const SNAPSHOT_PATH = path.join(REPO_ROOT, "docs", "ecosystem", "sources.snapshot.json")

test("production snapshot validates 60 public repositories and puts gnolang/gno at center", () => {
    const raw = JSON.parse(fs.readFileSync(SNAPSHOT_PATH, "utf8"))
    const validated = validateAndFilterSnapshot(raw)
    assert.equal(validated.publicRepos.length, 60)
    const ids = new Set(validated.publicRepos.map((r) => r.id))
    assert.ok(ids.has("gnolang/gno"))
    assert.ok(ids.has("samouraiworld/memba"))
    assert.ok(ids.has("samouraiworld/gno-node-supervisor"))
    assert.ok(ids.has("samouraiworld/gno-validator-tools"))

    const { gnoEcosystemModel, membaOsModel } = buildArchitectureModels(validated)
    const coreModules = gnoEcosystemModel.nodes.filter((n) => n.kind === "core-module")
    assert.equal(coreModules.length, 5)
    assert.deepEqual(
        coreModules.map((m) => m.id),
        ["gnovm", "tm2", "gnoland", "gno-examples", "gno-contribs"]
    )
    assert.ok(membaOsModel.nodes.some((n) => n.id === "realm:memba_gov"))
    assert.ok(membaOsModel.nodes.some((n) => n.id === "realm:validator_scores"))

    // 7 verified on-chain community dApps (excluding GnoSwap duplicate already in top Ecosystem zone)
    assert.equal(gnoEcosystemModel.communityDapps.length, 7)
    const dappIds = new Set(gnoEcosystemModel.communityDapps.map((d) => d.id))
    for (const id of ["boards", "gno-blog", "gnops-valopers", "gnofly", "kourt", "bubble-rumble", "gnogolf"]) {
        assert.ok(dappIds.has(id), `missing verified community dApp: ${id}`)
    }
    assert.equal(dappIds.has("gnoswap"), false)
    const gnogolf = gnoEcosystemModel.communityDapps.find((d) => d.id === "gnogolf")
    assert.equal(gnogolf.isTestnet, true)
    assert.equal(gnogolf.network, "Onyx")
})

test("positive allowlist rejects private or unlisted repositories before ingestion without leaking names", () => {
    const raw = JSON.parse(fs.readFileSync(SNAPSHOT_PATH, "utf8"))
    const withPrivate = structuredClone(raw)
    withPrivate.publicRepositories.push({
        id: "org/private-security-repo",
        branch: "main",
        category: "core",
        status: "active",
        private: true,
    })
    assert.throws(
        () => validateAndFilterSnapshot(withPrivate),
        (err) => /Private repository rejected/.test(err.message) && !err.message.includes("private-security-repo")
    )

    const withUnreviewedExtra = structuredClone(raw)
    withUnreviewedExtra.publicRepositories.push({
        id: "org/unreviewed-repo",
        branch: "main",
        category: "core",
        status: "active",
    })
    assert.throws(
        () => validateAndFilterSnapshot(withUnreviewedExtra),
        (err) => /pinned public allowlist digest/.test(err.message) && !err.message.includes("unreviewed-repo")
    )

    const withUnlistedRel = structuredClone(raw)
    withUnlistedRel.relations.push({
        from: "org/unlisted-repo",
        to: "gnoland",
        label: "should fail",
        layer: "gno-core",
    })
    assert.throws(() => validateAndFilterSnapshot(withUnlistedRel), /unlisted repository/)

    const withMismatchedRealm = structuredClone(raw)
    withMismatchedRealm.communityDapps[0].realmUrl = "https://gno.land/r/gnoland/other"
    assert.throws(() => validateAndFilterSnapshot(withMismatchedRealm), /realmUrl must exactly match/)

    const withNonStringId = structuredClone(raw)
    withNonStringId.communityDapps[0].id = 123
    assert.throws(() => validateAndFilterSnapshot(withNonStringId), /Invalid community dApp id/)

    const withMissingCheckedAt = structuredClone(raw)
    withMissingCheckedAt.communityDapps[0].checkedAt = ""
    assert.throws(() => validateAndFilterSnapshot(withMissingCheckedAt), /ISO YYYY-MM-DD/)

    const withInvalidCalendarDate = structuredClone(raw)
    withInvalidCalendarDate.communityDapps[0].checkedAt = "2026-02-31"
    assert.throws(() => validateAndFilterSnapshot(withInvalidCalendarDate), /valid calendar date/)

    const withPaddedDate = structuredClone(raw)
    withPaddedDate.communityDapps[0].checkedAt = " 2026-12-15 "
    assert.throws(() => validateAndFilterSnapshot(withPaddedDate), /ISO YYYY-MM-DD/)

    const withTrailingSlashRealm = structuredClone(raw)
    withTrailingSlashRealm.communityDapps[0].realmUrl = `${raw.communityDapps[0].realmUrl}/`
    assert.throws(() => validateAndFilterSnapshot(withTrailingSlashRealm), /realmUrl must exactly match/)

    const withNumericDescription = structuredClone(raw)
    withNumericDescription.communityDapps[0].description = 123
    assert.throws(() => validateAndFilterSnapshot(withNumericDescription), /non-empty string description/)

    const withBlankDescription = structuredClone(raw)
    withBlankDescription.communityDapps[0].description = "   "
    assert.throws(() => validateAndFilterSnapshot(withBlankDescription), /non-empty string description/)
})

test("DOMPurify and strict escaping neutralize XSS payloads in external repository metadata", () => {
    const raw = JSON.parse(fs.readFileSync(SNAPSHOT_PATH, "utf8"))
    const poisoned = structuredClone(raw)
    poisoned.publicRepositories[0].description = `<img src=x onerror=alert(1)><script>evil()</script>Safe text`
    const validated = validateAndFilterSnapshot(poisoned)
    const { gnoEcosystemModel } = buildArchitectureModels(validated)
    const html = renderStandaloneMapHtml(gnoEcosystemModel)

    assert.equal(html.includes("<img"), false)
    assert.ok(html.includes("&lt;img src=x onerror=alert(1)&gt;"))
    assert.ok(html.includes("Safe text"))
    // Parse with JSDOM to assert exact script/img DOM nodes (avoids regex HTML tag filtering).
    const dom = new JSDOM(html)
    const { document } = dom.window
    assert.equal(document.querySelectorAll("img").length, 0)
    const scripts = Array.from(document.querySelectorAll("script"))
    assert.equal(scripts.length, 1)
    assert.equal(scripts[0].getAttribute("src"), "./ecosystem-map.js")
    assert.equal(scripts[0].hasAttribute("defer"), true)
    assert.equal((scripts[0].textContent || "").trim(), "")
})

test("generated standalone maps have zero third-party network requests and are deterministic", () => {
    const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "memba-ecosystem-map-"))
    try {
        const docsA = path.join(tmp, "docs-a")
        const mapsA = path.join(tmp, "maps-a")
        const osA = path.join(tmp, "os-a")
        const docsB = path.join(tmp, "docs-b")
        const mapsB = path.join(tmp, "maps-b")
        const osB = path.join(tmp, "os-b")

        buildEcosystemMaps(SNAPSHOT_PATH, docsA, mapsA, osA)
        buildEcosystemMaps(SNAPSHOT_PATH, docsB, mapsB, osB)

        for (const file of ["gno-ecosystem.html", "memba-platform.html", "ecosystem-map.css", "ecosystem-map.js"]) {
            const textA = fs.readFileSync(path.join(mapsA, file), "utf8")
            const textB = fs.readFileSync(path.join(mapsB, file), "utf8")
            assert.equal(textA, textB, `${file} must be byte-deterministic`)
            assert.equal(textA.includes("memba-os"), false, `${file} must not leak memba-os`)
        }
        for (const file of ["gno-ecosystem.html", "memba-platform.html"]) {
            const htmlA = fs.readFileSync(path.join(mapsA, file), "utf8")
            assert.ok(htmlA.includes('<meta name="referrer" content="no-referrer" />'))
            assert.equal(/<(script|link|img|iframe)\b[^>]+(src|href)\s*=\s*["']https?:/i.test(htmlA), false)
            assert.equal(/\bfetch\s*\(/i.test(htmlA), false)
        }
    } finally {
        fs.rmSync(tmp, { recursive: true, force: true })
    }
})
