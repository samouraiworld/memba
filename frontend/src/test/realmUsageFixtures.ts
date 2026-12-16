/**
 * Realm usage API responses for unit tests (shapes of gnomonitoring
 * backend/internal/api/api_realm_usage.go).
 */

import type {
    RealmUsageCoverage,
    RealmUsageDetail,
    RealmUsagePackages,
    RealmUsageSummary,
    RealmUsageTop,
    RealmUsageTotals,
} from "../lib/realmUsage"

export const FIRST_ENABLED = "2026-12-14T13:12:00Z"

export function coverage(over: Partial<RealmUsageCoverage> = {}): RealmUsageCoverage {
    return {
        enabled: true,
        first_enabled_at: "2026-11-01T00:00:00Z",
        starts_after_window: false,
        ends_before_window: false,
        partial_days: [],
        unrolled_days: [],
        daily_as_of: null,
        pending_heights: 0,
        ...over,
    }
}

export function totals(over: Partial<RealmUsageTotals> = {}): RealmUsageTotals {
    return {
        calls: 1200,
        calls_failed: 30,
        failure_rate: 0.025,
        distinct_callers: 45,
        gas_used: 9_800_000,
        gas_estimated: 0,
        gas_is_estimated: false,
        fees_ugnot: 2_500_000,
        storage_bytes_delta: 2048,
        deposit_delta_ugnot: 0,
        indirect_writes: 0,
        ...over,
    }
}

const window7d = (cov: RealmUsageCoverage) => ({
    chain_id: "gnoland-1",
    period: "7d" as const,
    from: "2026-12-07T00:00:00Z",
    to: "2026-12-14T15:00:00Z",
    source: "daily" as const,
    coverage: cov,
})

export function summary(over: Partial<RealmUsageSummary> = {}): RealmUsageSummary {
    return {
        ...window7d(coverage()),
        totals: totals(),
        active_realms: 12,
        transactions: { since: "2026-12-07T00:00:00Z", retention_limited: false, txs: 980, txs_failed: 20, tx_failure_rate: 20 / 980 },
        ...over,
    }
}

export function top(over: Partial<RealmUsageTop> = {}): RealmUsageTop {
    return {
        ...window7d(coverage()),
        sort: "calls",
        limit: 20,
        realms: [
            totals({ pkg_path: "gno.land/r/demo/boards", calls: 800 }),
            totals({ pkg_path: "gno.land/r/gnoland/users", calls: 400, calls_failed: 0, failure_rate: 0, gas_is_estimated: true, gas_estimated: 1000 }),
        ],
        ...over,
    }
}

export function detail(over: Partial<RealmUsageDetail> = {}): RealmUsageDetail {
    return {
        ...window7d(coverage()),
        totals: totals({ pkg_path: "gno.land/r/demo/boards" }),
        series_bucket: "day",
        series: [
            { bucket: "2026-12-12T00:00:00Z", calls: 300, calls_failed: 10, gas_used: 2_000_000, gas_estimated: 0, fees_ugnot: 500_000, storage_bytes_delta: 512 },
            { bucket: "2026-12-13T00:00:00Z", calls: 500, calls_failed: 20, gas_used: 4_000_000, gas_estimated: 0, fees_ugnot: 900_000, storage_bytes_delta: 1024 },
        ],
        top_functions: [{ func: "CreateThread", calls: 600, failures: 25 }, { func: "CreateReply", calls: 200, failures: 5 }],
        top_error_kinds: { since: "2026-12-07T00:00:00Z", retention_limited: false, kinds: [{ error_kind: "insufficient funds", count: 18 }] },
        ...over,
    }
}

export function packages(over: Partial<RealmUsagePackages> = {}): RealmUsagePackages {
    return {
        chain_id: "gnoland-1",
        since: 0,
        limit: 20,
        coverage: coverage(),
        packages: [
            { pkg_path: "gno.land/r/alice/poll", kind: "realm", status: "enabled", submitted_height: 100, enabled_height: 120, rejected_height: null, file_count: 3, source_bytes: 4096 },
            { pkg_path: "gno.land/p/bob/math", kind: "package", status: "rejected", submitted_height: 130, enabled_height: null, rejected_height: 140, file_count: 1, source_bytes: 512 },
        ],
        ...over,
    }
}

/** A fetch Response-like object for vi.stubGlobal("fetch", ...). */
export function jsonResponse(body: unknown, status = 200) {
    return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } })
}

export function textResponse(text: string, status: number) {
    return new Response(text, { status, headers: { "Content-Type": "text/plain" } })
}
