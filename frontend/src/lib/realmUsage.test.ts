/**
 * realmUsage.test.ts — the realm usage API client: request shape, the error
 * kind each failure maps to, the retry policy and the coverage helpers.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

vi.mock("./config", () => ({
    GNO_CHAIN_ID: "chain-id-1",
    GNO_MONITORING_CHAIN: "monitoring-key-1",
    GNO_MONITORING_API_URL: "https://mock-monitoring.example.com",
}))

const sentryMocks = vi.hoisted(() => ({ captureMessage: vi.fn() }))
vi.mock("@sentry/react", async importOriginal => ({
    ...(await importOriginal<typeof import("@sentry/react")>()),
    captureMessage: sentryMocks.captureMessage,
}))

import {
    RealmUsageError,
    classifyRealmUsageFailure,
    coverageDataSince,
    coverageNeverEnabled,
    fetchRealmUsageDetail,
    fetchRealmUsagePackages,
    fetchRealmUsageSummary,
    fetchRealmUsageTop,
    fillRealmUsageSeries,
    isRealmUsagePeriod,
    isRealmUsageSort,
    shorterRealmUsagePeriod,
    shouldRetryRealmUsage,
} from "./realmUsage"
import { coverage, detail, jsonResponse, packages, summary, textResponse, top, FIRST_ENABLED } from "../test/realmUsageFixtures"

const fetchMock = vi.fn()

beforeEach(() => {
    fetchMock.mockReset()
    sentryMocks.captureMessage.mockReset()
    vi.stubGlobal("fetch", fetchMock)
})
afterEach(() => vi.unstubAllGlobals())

function requestedUrl(): URL {
    return new URL(fetchMock.mock.calls[0][0] as string)
}

async function failureOf(p: Promise<unknown>): Promise<RealmUsageError> {
    try {
        await p
    } catch (e) {
        expect(e).toBeInstanceOf(RealmUsageError)
        return e as RealmUsageError
    }
    throw new Error("expected a RealmUsageError")
}

describe("realm usage requests", () => {
    it("sends the monitoring chain key and the period to /api/realms/summary", async () => {
        fetchMock.mockResolvedValue(jsonResponse(summary()))
        const out = await fetchRealmUsageSummary("24h")
        const url = requestedUrl()
        expect(url.origin + url.pathname).toBe("https://mock-monitoring.example.com/api/realms/summary")
        expect(url.searchParams.get("chain")).toBe("monitoring-key-1")
        expect(url.searchParams.get("period")).toBe("24h")
        expect(out.active_realms).toBe(12)
    })

    it("passes sort and limit to /api/realms/top", async () => {
        fetchMock.mockResolvedValue(jsonResponse(top()))
        await fetchRealmUsageTop("7d", "storage")
        const url = requestedUrl()
        expect(url.pathname).toBe("/api/realms/top")
        expect(url.searchParams.get("sort")).toBe("storage")
        expect(url.searchParams.get("limit")).toBe("20")
    })

    it("passes the realm path to /api/realms/realm", async () => {
        fetchMock.mockResolvedValue(jsonResponse(detail()))
        await fetchRealmUsageDetail("gno.land/r/demo/boards", "30d")
        const url = requestedUrl()
        expect(url.pathname).toBe("/api/realms/realm")
        expect(url.searchParams.get("path")).toBe("gno.land/r/demo/boards")
        expect(url.searchParams.get("period")).toBe("30d")
    })

    it("asks /api/realms/packages for a limit and no period", async () => {
        fetchMock.mockResolvedValue(jsonResponse(packages()))
        await fetchRealmUsagePackages()
        const url = requestedUrl()
        expect(url.pathname).toBe("/api/realms/packages")
        expect(url.searchParams.get("limit")).toBe("20")
        expect(url.searchParams.has("period")).toBe(false)
    })

    it("never calls the admin callers route", async () => {
        const bodies: Record<string, unknown> = { summary: summary(), top: top(), realm: detail(), packages: packages() }
        fetchMock.mockImplementation(async (u: string) => jsonResponse(bodies[new URL(u).pathname.split("/").pop() ?? ""]))
        await Promise.all([
            fetchRealmUsageSummary("7d"), fetchRealmUsageTop("7d", "calls"),
            fetchRealmUsageDetail("gno.land/r/x", "7d"), fetchRealmUsagePackages(),
        ])
        for (const [u] of fetchMock.mock.calls) expect(String(u)).not.toContain("/admin/")
    })
})

describe("realm usage failures", () => {
    it("maps a 400 on the chain to unavailable, without a Sentry warning", async () => {
        fetchMock.mockResolvedValue(textResponse("invalid chain ID", 400))
        const e = await failureOf(fetchRealmUsageSummary("7d"))
        expect(e.kind).toBe("unavailable")
        expect(e.status).toBe(400)
        expect(sentryMocks.captureMessage).not.toHaveBeenCalled()
    })

    it("maps a 400 on retention to retention", async () => {
        fetchMock.mockResolvedValue(textResponse("period 30d is longer than the realm usage data retention (14 days)", 400))
        expect((await failureOf(fetchRealmUsageSummary("30d"))).kind).toBe("retention")
    })

    it("maps another 400 to bad-request", async () => {
        fetchMock.mockResolvedValue(textResponse("limit must be an integer from 1 to 100", 400))
        expect((await failureOf(fetchRealmUsageTop("7d", "calls"))).kind).toBe("bad-request")
    })

    it("maps a 503 to busy", async () => {
        fetchMock.mockResolvedValue(textResponse("Realm usage data temporarily unavailable", 503))
        const e = await failureOf(fetchRealmUsageSummary("7d"))
        expect(e.kind).toBe("busy")
        expect(e.status).toBe(503)
    })

    it("maps a network error to network", async () => {
        fetchMock.mockRejectedValue(new TypeError("Failed to fetch"))
        const e = await failureOf(fetchRealmUsageSummary("7d"))
        expect(e.kind).toBe("network")
        expect(e.status).toBeNull()
    })

    it("classifies a 429 and a 500 as network (retryable)", () => {
        expect(classifyRealmUsageFailure(429, "")).toBe("network")
        expect(classifyRealmUsageFailure(500, "")).toBe("network")
    })

    it("never retries a 400 and retries anything else once", () => {
        expect(shouldRetryRealmUsage(0, new RealmUsageError("unavailable", 400, ""))).toBe(false)
        expect(shouldRetryRealmUsage(0, new RealmUsageError("busy", 503, ""))).toBe(true)
        expect(shouldRetryRealmUsage(1, new RealmUsageError("busy", 503, ""))).toBe(false)
        expect(shouldRetryRealmUsage(0, new RealmUsageError("network", null, ""))).toBe(true)
    })
})

describe("coverage helpers", () => {
    it("treats a chain never counted as never enabled", () => {
        expect(coverageNeverEnabled(coverage({ enabled: false, first_enabled_at: null }))).toBe(true)
        expect(coverageNeverEnabled(coverage({ enabled: false, first_enabled_at: FIRST_ENABLED, disabled_at: "2026-12-15T00:00:00Z" }))).toBe(false)
        expect(coverageNeverEnabled(coverage())).toBe(false)
    })

    it("gives the data start only when counting began inside the window", () => {
        expect(coverageDataSince(coverage({ starts_after_window: true, first_enabled_at: FIRST_ENABLED }))).toBe(FIRST_ENABLED)
        expect(coverageDataSince(coverage())).toBeNull()
    })

    it("validates periods and sorts", () => {
        expect(isRealmUsagePeriod("30d")).toBe(true)
        expect(isRealmUsagePeriod("1y")).toBe(false)
        expect(isRealmUsagePeriod(null)).toBe(false)
        expect(isRealmUsageSort("failures")).toBe(true)
        expect(isRealmUsageSort("deposit")).toBe(false)
    })
})

describe("fillRealmUsageSeries", () => {
    const point = (bucket: string, calls: number) => ({ bucket, calls, calls_failed: 0, gas_used: 0, gas_estimated: 0, fees_ugnot: 0, storage_bytes_delta: 0 })

    it("puts back quiet days as zeros between active days", () => {
        const d = detail({
            from: "2026-12-07T00:00:00Z", to: "2026-12-10T15:00:00Z",
            coverage: coverage({ first_enabled_at: "2026-11-01T00:00:00Z" }),
            series: [point("2026-12-07T00:00:00Z", 5), point("2026-12-10T00:00:00Z", 7)],
        })
        const out = fillRealmUsageSeries(d)
        expect(out.map(p => p.bucket.slice(0, 10))).toEqual(["2026-12-07", "2026-12-08", "2026-12-09", "2026-12-10"])
        expect(out.map(p => p.calls)).toEqual([5, 0, 0, 7])
    })

    it("does not invent zero buckets before counting started", () => {
        const d = detail({
            from: "2026-12-07T00:00:00Z", to: "2026-12-14T15:00:00Z",
            coverage: coverage({ first_enabled_at: "2026-12-13T13:12:00Z", starts_after_window: true }),
            series: [point("2026-12-14T00:00:00Z", 3)],
        })
        expect(fillRealmUsageSeries(d).map(p => p.bucket.slice(0, 10))).toEqual(["2026-12-13", "2026-12-14"])
    })

    it("fills hours for a 24h window and stops where counting stopped", () => {
        const d = detail({
            period: "24h", series_bucket: "hour", from: "2026-12-14T10:30:00Z", to: "2026-12-14T15:30:00Z",
            coverage: coverage({ enabled: false, disabled_at: "2026-12-14T13:00:00Z" }),
            series: [point("2026-12-14T12:00:00Z", 2)],
        })
        // Counting stopped at 13:00: the 13:00 bucket holds nothing counted.
        expect(fillRealmUsageSeries(d).map(p => p.bucket.slice(11, 13))).toEqual(["10", "11", "12"])
    })

    it("gives a 24h window 24 hourly buckets: the window end is excluded", () => {
        const d = detail({
            period: "24h", series_bucket: "hour", from: "2026-12-13T15:00:00Z", to: "2026-12-14T15:00:00Z",
            coverage: coverage({ first_enabled_at: "2026-11-01T00:00:00Z" }),
            series: [point("2026-12-14T12:00:00Z", 2)],
        })
        const hours = fillRealmUsageSeries(d).map(p => p.bucket.slice(11, 16))
        expect(hours).toHaveLength(24)
        expect(new Set(hours).size).toBe(24)
        expect(hours[0]).toBe("15:00")
        expect(hours[23]).toBe("14:00")
    })

    it("keeps both partial hours of a rolling 24h window", () => {
        const d = detail({
            period: "24h", series_bucket: "hour", from: "2026-12-13T15:30:00Z", to: "2026-12-14T15:30:00Z",
            coverage: coverage({ first_enabled_at: "2026-11-01T00:00:00Z" }),
            series: [point("2026-12-13T15:00:00Z", 1), point("2026-12-14T15:00:00Z", 2)],
        })
        const out = fillRealmUsageSeries(d)
        expect(out).toHaveLength(25)
        expect(out[0].calls).toBe(1)
        expect(out[24].calls).toBe(2)
    })

    it("drops a point whose bucket does not parse", () => {
        const d = detail({
            from: "2026-12-07T00:00:00Z", to: "2026-12-09T00:00:00Z",
            coverage: coverage({ first_enabled_at: "2026-11-01T00:00:00Z" }),
            series: [point("not-a-date", 9), point("2026-12-08T00:00:00Z", 4)],
        })
        const out = fillRealmUsageSeries(d)
        expect(out.map(p => p.bucket.slice(0, 10))).toEqual(["2026-12-07", "2026-12-08"])
        expect(out.map(p => p.calls)).toEqual([0, 4])
    })
})

describe("fillRealmUsageSeries: days not rolled up yet", () => {
    const point = (bucket: string, calls: number) => ({ bucket, calls, calls_failed: 0, gas_used: 0, gas_estimated: 0, fees_ugnot: 0, storage_bytes_delta: 0 })

    it("marks an unrolled day pending instead of filling it with zeros", () => {
        const d = detail({
            from: "2026-12-07T00:00:00Z", to: "2026-12-10T15:00:00Z",
            coverage: coverage({ first_enabled_at: "2026-11-01T00:00:00Z", unrolled_days: ["2026-12-10"] }),
            series: [point("2026-12-07T00:00:00Z", 5)],
        })
        const out = fillRealmUsageSeries(d)
        expect(out.map(p => [p.bucket.slice(0, 10), p.pending ?? false])).toEqual([
            ["2026-12-07", false], ["2026-12-08", false], ["2026-12-09", false], ["2026-12-10", true],
        ])
    })

    it("ignores unrolled days for an hourly series", () => {
        const d = detail({
            period: "24h", series_bucket: "hour", from: "2026-12-14T10:30:00Z", to: "2026-12-14T12:30:00Z",
            coverage: coverage({ unrolled_days: ["2026-12-14"] }),
            series: [],
        })
        expect(fillRealmUsageSeries(d).some(p => p.pending)).toBe(false)
    })
})

describe("shorterRealmUsagePeriod", () => {
    it("steps down one period and stops at 24h", () => {
        expect(shorterRealmUsagePeriod("30d")).toBe("7d")
        expect(shorterRealmUsagePeriod("7d")).toBe("24h")
        expect(shorterRealmUsagePeriod("24h")).toBeNull()
    })
})

describe("malformed 200 responses", () => {
    const cases: [string, () => Promise<unknown>, unknown][] = [
        ["summary {}", () => fetchRealmUsageSummary("7d"), {}],
        ["summary null", () => fetchRealmUsageSummary("7d"), null],
        ["summary without coverage", () => fetchRealmUsageSummary("7d"), { ...summary(), coverage: undefined }],
        ["summary with a string count", () => fetchRealmUsageSummary("7d"), { ...summary(), active_realms: "12" }],
        ["top without realms", () => fetchRealmUsageTop("7d", "calls"), { ...top(), realms: null }],
        ["realm with a bad bucket kind", () => fetchRealmUsageDetail("gno.land/r/demo/boards", "7d"), { ...detail(), series_bucket: "week" }],
        ["realm without error kinds", () => fetchRealmUsageDetail("gno.land/r/demo/boards", "7d"), { ...detail(), top_error_kinds: null }],
        ["packages as an array", () => fetchRealmUsagePackages(), []],
        ["packages without coverage", () => fetchRealmUsagePackages(), { ...packages(), coverage: null }],
        ["realm with a null function", () => fetchRealmUsageDetail("gno.land/r/demo/boards", "7d"), { ...detail(), top_functions: [null] }],
        ["realm with a null error kind", () => fetchRealmUsageDetail("gno.land/r/demo/boards", "7d"), { ...detail(), top_error_kinds: { ...detail().top_error_kinds, kinds: [null] } }],
        ["realm with a point missing fees", () => fetchRealmUsageDetail("gno.land/r/demo/boards", "7d"), { ...detail(), series: [{ bucket: "2026-12-12T00:00:00Z", calls: 1 }] }],
        ["summary with a string coverage flag", () => fetchRealmUsageSummary("7d"), { ...summary(), coverage: { ...coverage(), starts_after_window: "false" } }],
        ["summary with a string gas estimate flag", () => fetchRealmUsageSummary("7d"), { ...summary(), totals: { ...summary().totals, gas_is_estimated: "false" } }],
        ["summary without a transaction failure rate", () => fetchRealmUsageSummary("7d"), { ...summary(), transactions: { ...summary().transactions, tx_failure_rate: undefined } }],
        ["summary with an unknown period", () => fetchRealmUsageSummary("7d"), { ...summary(), period: "1y" }],
        ["a package missing file_count and its height", () => fetchRealmUsagePackages(), { ...packages(), packages: [{ pkg_path: "gno.land/r/a", kind: "realm", status: "submitted" }] }],
    ]
    for (const [name, call, body] of cases) {
        it(`rejects ${name} as invalid`, async () => {
            fetchMock.mockResolvedValue(jsonResponse(body))
            const err = await failureOf(call())
            expect(err.kind).toBe("invalid")
            expect(shouldRetryRealmUsage(0, err)).toBe(true)
        })
    }

    it("accepts the well-formed fixtures", async () => {
        fetchMock.mockResolvedValueOnce(jsonResponse(summary()))
        await expect(fetchRealmUsageSummary("7d")).resolves.toMatchObject({ active_realms: 12 })
        fetchMock.mockResolvedValueOnce(jsonResponse(top()))
        await expect(fetchRealmUsageTop("7d", "calls")).resolves.toHaveProperty("realms")
        fetchMock.mockResolvedValueOnce(jsonResponse(detail()))
        await expect(fetchRealmUsageDetail("gno.land/r/demo/boards", "7d")).resolves.toHaveProperty("series")
        fetchMock.mockResolvedValueOnce(jsonResponse(packages()))
        await expect(fetchRealmUsagePackages()).resolves.toHaveProperty("packages")
    })
})
