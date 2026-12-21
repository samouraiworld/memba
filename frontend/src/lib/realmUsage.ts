/**
 * Realm usage read API of gnomonitoring (public, no auth): chain and realm
 * activity counted from the blocks gnomonitoring indexes.
 *
 * Routes (gnomonitoring backend/internal/api/api_realm_usage.go):
 *   GET /api/realms/summary  ?chain=&period=
 *   GET /api/realms/top      ?chain=&period=&sort=&limit=
 *   GET /api/realms/realm    ?chain=&period=&path=
 *   GET /api/realms/packages ?chain=&since=&limit=
 * The admin-only callers route is never called from Memba.
 *
 * Errors: 400 in plain text for a chain the server does not serve ("invalid
 * chain ID"), a period beyond its retention, or a bad parameter; 503 when the
 * query timed out or the server already runs 4 realm usage requests. The
 * server rate-limits per IP, so callers cache for a long time and never poll.
 *
 * @module lib/realmUsage
 */

import { GNO_MONITORING_CHAIN } from "./config"
import { monitoringFetchResult, type MonitoringResult } from "./gnomonitoring"

export const REALM_USAGE_PERIODS = ["24h", "7d", "30d"] as const
export type RealmUsagePeriod = (typeof REALM_USAGE_PERIODS)[number]
export const DEFAULT_REALM_USAGE_PERIOD: RealmUsagePeriod = "7d"

export const REALM_USAGE_SORTS = ["calls", "gas", "fees", "callers", "storage", "failures"] as const
export type RealmUsageSort = (typeof REALM_USAGE_SORTS)[number]

/** The next shorter period, offered when the server refuses a period for retention; null for the shortest. */
export function shorterRealmUsagePeriod(p: RealmUsagePeriod): RealmUsagePeriod | null {
    const i = REALM_USAGE_PERIODS.indexOf(p)
    return i > 0 ? REALM_USAGE_PERIODS[i - 1] : null
}

export function isRealmUsagePeriod(v: string | null | undefined): v is RealmUsagePeriod {
    return !!v && (REALM_USAGE_PERIODS as readonly string[]).includes(v)
}

export function isRealmUsageSort(v: string | null | undefined): v is RealmUsageSort {
    return !!v && (REALM_USAGE_SORTS as readonly string[]).includes(v)
}

// ── Response shapes (JSON field names as the server writes them) ────────

export interface RealmUsageCoverage {
    /** True while gnomonitoring counts this chain. */
    enabled: boolean
    /** When counting first started; nothing before it is counted. Null when
     *  the chain was never counted. */
    first_enabled_at: string | null
    disabled_at?: string | null
    /** Counting started after the window start: the window is partly covered. */
    starts_after_window: boolean
    /** Counting is off since before the window end. */
    ends_before_window: boolean
    /** UTC days (YYYY-MM-DD) of the window with blocks never counted. */
    partial_days: string[]
    /** UTC days of the window not rolled up yet: no daily figures for them so far. */
    unrolled_days: string[]
    daily_as_of: string | null
    /** Heights of the window not fetched yet. */
    pending_heights: number
}

export interface RealmUsageWindow {
    chain_id: string
    period: RealmUsagePeriod
    from: string
    to: string
    /** "raw" (24h, rolling, real time) or "daily" (whole UTC days). */
    source: "raw" | "daily"
    coverage: RealmUsageCoverage
}

export interface RealmUsageTotals {
    pkg_path?: string
    calls: number
    calls_failed: number
    /** calls_failed / calls; null without calls. */
    failure_rate: number | null
    distinct_callers: number
    gas_used: number
    /** Part of gas_used split evenly across the messages of multi-message txs. */
    gas_estimated: number
    gas_is_estimated: boolean
    fees_ugnot: number
    storage_bytes_delta: number
    deposit_delta_ugnot: number
    indirect_writes: number
}

/** A section read from raw rows only: since is later than the window start
 *  when the raw retention is shorter than the period. */
export interface RealmUsageRawSection {
    since: string
    retention_limited: boolean
}

export interface RealmUsageSummary extends RealmUsageWindow {
    totals: RealmUsageTotals
    active_realms: number
    transactions: RealmUsageRawSection & {
        txs: number
        txs_failed: number
        tx_failure_rate: number | null
    }
}

export interface RealmUsageTop extends RealmUsageWindow {
    sort: RealmUsageSort
    limit: number
    realms: RealmUsageTotals[]
}

export interface RealmUsagePoint {
    bucket: string
    calls: number
    calls_failed: number
    gas_used: number
    gas_estimated: number
    fees_ugnot: number
    storage_bytes_delta: number
    /** Set by fillRealmUsageSeries on a day not rolled up yet: its figures are unknown, not zero. */
    pending?: true
}

export interface RealmUsageDetail extends RealmUsageWindow {
    totals: RealmUsageTotals
    series_bucket: "hour" | "day"
    /** Buckets with no activity are left out. */
    series: RealmUsagePoint[]
    top_functions: { func: string; calls: number; failures: number }[]
    top_error_kinds: RealmUsageRawSection & {
        kinds: { error_kind: string; count: number }[]
    }
}

export interface RealmUsagePackage {
    pkg_path: string
    kind: string
    status: "submitted" | "enabled" | "rejected" | string
    submitted_height: number | null
    enabled_height: number | null
    rejected_height: number | null
    file_count: number
    source_bytes: number
}

export interface RealmUsagePackages {
    chain_id: string
    since: number
    limit: number
    coverage: RealmUsageCoverage
    packages: RealmUsagePackage[]
}

// ── Errors ──────────────────────────────────────────────────────────────

/**
 * unavailable: the server does not serve this chain (400 on the chain).
 * retention:   the period is longer than the server keeps (400).
 * bad-request: any other 400 (a client bug, not retried).
 * busy:        503, the server is saturated or the query timed out.
 * network:     no answer (offline, CORS, timeout) or another status.
 * invalid:     a 200 whose body does not have the expected shape.
 */
export type RealmUsageErrorKind = "unavailable" | "retention" | "bad-request" | "busy" | "network" | "invalid"

export class RealmUsageError extends Error {
    readonly kind: RealmUsageErrorKind
    readonly status: number | null

    constructor(kind: RealmUsageErrorKind, status: number | null, message: string) {
        super(message || kind)
        this.name = "RealmUsageError"
        this.kind = kind
        this.status = status
    }
}

/** Sorts a failed read into the state the page shows for it. */
export function classifyRealmUsageFailure(status: number | null, message: string): RealmUsageErrorKind {
    if (status === 400) {
        if (/retention/i.test(message)) return "retention"
        // ValidateChainID: "invalid chain ID", "chain ... disabled", "no chains enabled".
        if (/chain/i.test(message)) return "unavailable"
        return "bad-request"
    }
    if (status === 503) return "busy"
    return "network"
}

/** Whether react-query should try again: never on a 400, which will not change. */
export function shouldRetryRealmUsage(failureCount: number, error: unknown): boolean {
    if (error instanceof RealmUsageError && error.status === 400) return false
    return failureCount < 1
}

function unwrap<T>(result: MonitoringResult<T>): T {
    if (result.ok) return result.data
    throw new RealmUsageError(classifyRealmUsageFailure(result.status, result.message), result.status, result.message)
}

// ── Response checks ─────────────────────────────────────────────────────
// A 200 is checked before the page reads it: a proxy error page, an empty
// object or a server change must show an error state, not crash a render.

type Json = Record<string, unknown>

const isObject = (v: unknown): v is Json => typeof v === "object" && v !== null && !Array.isArray(v)
const isArray = (v: unknown): v is unknown[] => Array.isArray(v)
const isNumber = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v)
const isStringArray = (v: unknown): v is string[] => isArray(v) && v.every(x => typeof x === "string")
const isBool = (v: unknown): v is boolean => typeof v === "boolean"
const isString = (v: unknown): v is string => typeof v === "string"
/** A nullable field: null or a value of the given kind. */
const orNull = (check: (v: unknown) => boolean) => (v: unknown) => v === null || check(v)
const isStringOrNull = orNull(isString)
const isNumberOrNull = orNull(isNumber)
/** Every check passes on the object's own fields. */
const hasFields = (v: unknown, checks: Record<string, (x: unknown) => boolean>): v is Json =>
    isObject(v) && Object.entries(checks).every(([k, check]) => check(v[k]))
const isRows = (v: unknown, checks: Record<string, (x: unknown) => boolean>) => isArray(v) && v.every(r => hasFields(r, checks))

// Every field the page reads is checked: a wrong type would show a misleading
// figure (a truthy "false", NaN) rather than the retry state.
const COVERAGE = {
    enabled: isBool, first_enabled_at: isStringOrNull, disabled_at: (v: unknown) => v === undefined || isStringOrNull(v),
    starts_after_window: isBool, ends_before_window: isBool, partial_days: isStringArray, unrolled_days: isStringArray,
    daily_as_of: isStringOrNull, pending_heights: isNumber,
}
const TOTALS = {
    calls: isNumber, calls_failed: isNumber, failure_rate: isNumberOrNull, distinct_callers: isNumber,
    gas_used: isNumber, gas_estimated: isNumber, gas_is_estimated: isBool, fees_ugnot: isNumber, storage_bytes_delta: isNumber,
}
const WINDOW = {
    period: (v: unknown) => isRealmUsagePeriod(v as string), from: isString, to: isString,
    coverage: (v: unknown) => hasFields(v, COVERAGE),
}
const RAW_SECTION = { since: isString, retention_limited: isBool }

export function isRealmUsageSummary(v: unknown): v is RealmUsageSummary {
    return hasFields(v, {
        ...WINDOW, totals: t => hasFields(t, TOTALS), active_realms: isNumber,
        transactions: t => hasFields(t, { ...RAW_SECTION, txs: isNumber, txs_failed: isNumber, tx_failure_rate: isNumberOrNull }),
    })
}

export function isRealmUsageTop(v: unknown): v is RealmUsageTop {
    return hasFields(v, { ...WINDOW, realms: r => isRows(r, { ...TOTALS, pkg_path: isString }) })
}

export function isRealmUsageDetail(v: unknown): v is RealmUsageDetail {
    return hasFields(v, {
        ...WINDOW,
        totals: t => hasFields(t, TOTALS),
        series_bucket: b => b === "hour" || b === "day",
        series: s => isRows(s, {
            bucket: isString, calls: isNumber, calls_failed: isNumber, gas_used: isNumber, gas_estimated: isNumber,
            fees_ugnot: isNumber, storage_bytes_delta: isNumber,
        }),
        top_functions: f => isRows(f, { func: isString, calls: isNumber, failures: isNumber }),
        top_error_kinds: e => hasFields(e, { ...RAW_SECTION, kinds: k => isRows(k, { error_kind: isString, count: isNumber }) }),
    })
}

export function isRealmUsagePackages(v: unknown): v is RealmUsagePackages {
    return hasFields(v, {
        coverage: c => hasFields(c, COVERAGE),
        packages: p => isRows(p, {
            pkg_path: isString, kind: isString, status: isString, file_count: isNumber,
            submitted_height: isNumberOrNull, enabled_height: isNumberOrNull, rejected_height: isNumberOrNull,
        }),
    })
}

async function realmUsageGet<T>(
    path: string,
    params: Record<string, string>,
    isValid: (v: unknown) => v is T,
    signal?: AbortSignal,
): Promise<T> {
    // A 400 here is an expected state (a chain without realm usage, a period
    // beyond retention), not a misconfiguration: no Sentry warning.
    const result = await monitoringFetchResult<unknown>(path, { chain: GNO_MONITORING_CHAIN, ...params }, signal, { warnOnRejection: false })
    const data = unwrap(result)
    if (!isValid(data)) throw new RealmUsageError("invalid", 200, `unexpected response from ${path}`)
    return data
}

// ── Fetchers (throw RealmUsageError on failure) ─────────────────────────

export function fetchRealmUsageSummary(period: RealmUsagePeriod, signal?: AbortSignal): Promise<RealmUsageSummary> {
    return realmUsageGet("/api/realms/summary", { period }, isRealmUsageSummary, signal)
}

export function fetchRealmUsageTop(
    period: RealmUsagePeriod,
    sort: RealmUsageSort,
    limit = 20,
    signal?: AbortSignal,
): Promise<RealmUsageTop> {
    return realmUsageGet("/api/realms/top", { period, sort, limit: String(limit) }, isRealmUsageTop, signal)
}

export function fetchRealmUsageDetail(path: string, period: RealmUsagePeriod, signal?: AbortSignal): Promise<RealmUsageDetail> {
    return realmUsageGet("/api/realms/realm", { period, path }, isRealmUsageDetail, signal)
}

export function fetchRealmUsagePackages(limit = 20, signal?: AbortSignal): Promise<RealmUsagePackages> {
    return realmUsageGet("/api/realms/packages", { limit: String(limit) }, isRealmUsagePackages, signal)
}

// ── Coverage ────────────────────────────────────────────────────────────

const BUCKET_MS = { hour: 3_600_000, day: 86_400_000 } as const
const MAX_FILLED_BUCKETS = 1000

/**
 * The detail series with the buckets the server leaves out (no activity)
 * put back as zeros, so quiet hours or days show as gaps in the chart instead
 * of the active buckets drawn side by side. Only buckets inside the counted
 * part of the window get a zero: before counting started or after it stopped,
 * nothing was counted, which is not the same as no activity. A day listed in
 * coverage.unrolled_days is not rolled up yet: it gets a point marked pending
 * (unknown figures), never a zero. A point whose bucket does not parse is
 * dropped: it has no place on the time axis.
 */
export function fillRealmUsageSeries(d: RealmUsageDetail): RealmUsagePoint[] {
    const step = BUCKET_MS[d.series_bucket]
    const time = (iso: string | null | undefined) => (iso ? new Date(iso).getTime() : NaN)
    let start = time(d.from)
    let end = time(d.to)
    const first = time(d.coverage.first_enabled_at)
    const stop = time(d.coverage.disabled_at)
    if (Number.isFinite(first)) start = Math.max(start, first)
    if (Number.isFinite(stop)) end = Math.min(end, stop)
    if (!step || !Number.isFinite(start) || !Number.isFinite(end) || end < start) return d.series
    // UTC hours and days both start on a multiple of their length since the epoch.
    const from = Math.floor(start / step) * step
    if ((end - from) / step > MAX_FILLED_BUCKETS) return d.series

    const unrolled = new Set(d.series_bucket === "day" ? d.coverage.unrolled_days : [])
    const byTime = new Map<number, RealmUsagePoint>()
    for (const p of d.series) {
        const t = time(p.bucket)
        if (Number.isFinite(t)) byTime.set(t, p)
    }
    // The window is [from, to): the bucket that starts at `to` is outside it.
    for (let t = from; t < end; t += step) {
        if (!byTime.has(t)) {
            const bucket = new Date(t).toISOString()
            byTime.set(t, {
                bucket,
                calls: 0, calls_failed: 0, gas_used: 0, gas_estimated: 0, fees_ugnot: 0, storage_bytes_delta: 0,
                ...(unrolled.has(bucket.slice(0, 10)) ? { pending: true as const } : {}),
            })
        }
    }
    return [...byTime.entries()].sort((a, b) => a[0] - b[0]).map(([, p]) => p)
}

/** The chain has never been counted: the server answers, but with nothing. */
export function coverageNeverEnabled(c: RealmUsageCoverage): boolean {
    return !c.enabled && !c.first_enabled_at
}

/**
 * Where the window's figures start, when that is later than the window start:
 * the first counted moment for a window that starts before counting did.
 * Null when the whole window is covered.
 */
export function coverageDataSince(c: RealmUsageCoverage): string | null {
    return c.starts_after_window && c.first_enabled_at ? c.first_enabled_at : null
}
