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
