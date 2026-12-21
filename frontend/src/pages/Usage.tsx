/**
 * Usage — chain and realm activity of the active network, counted by
 * gnomonitoring (public realm usage API, lib/realmUsage).
 *
 * URL state: ?period=24h|7d|30d, ?sort=<top realms sort>, ?realm=<pkg path>
 * (opens the realm drawer), so a view can be shared.
 *
 * The summary loads first; top realms and new packages only load once it
 * succeeds, so a network without realm usage costs one request, and the page
 * never sends more than 3 at once to a server that serves 4 for everyone.
 *
 * @module pages/Usage
 */

import { useCallback } from "react"
import { useSearchParams } from "react-router-dom"
import { useNetwork } from "../hooks/useNetwork"
import { useRealmUsagePackages, useRealmUsageSummary, useRealmUsageTop } from "../hooks/useRealmUsage"
import {
    DEFAULT_REALM_USAGE_PERIOD,
    REALM_USAGE_PERIODS,
    RealmUsageError,
    coverageDataSince,
    coverageNeverEnabled,
    isRealmUsagePeriod,
    isRealmUsageSort,
    shorterRealmUsagePeriod,
    type RealmUsagePackages,
    type RealmUsagePeriod,
    type RealmUsageSort,
    type RealmUsageSummary,
    type RealmUsageTop,
} from "../lib/realmUsage"
import { formatBytesDelta, formatCount, formatFees, formatRate, formatUtc } from "../lib/realmUsageFormat"
import { RealmUsageDrawer } from "../components/usage/RealmUsageDrawer"
import { CoverageNotes, UsageError, UsageUnavailable } from "../components/usage/UsageStates"
import "./usage.css"

const PERIOD_LABELS: Record<RealmUsagePeriod, string> = { "24h": "24 hours", "7d": "7 days", "30d": "30 days" }

export function Usage() {
    const { label: networkLabel } = useNetwork()
    const [params, setParams] = useSearchParams()
    const periodParam = params.get("period")
    const sortParam = params.get("sort")
    const period: RealmUsagePeriod = isRealmUsagePeriod(periodParam) ? periodParam : DEFAULT_REALM_USAGE_PERIOD
    const sort: RealmUsageSort = isRealmUsageSort(sortParam) ? sortParam : "calls"
    const realm = params.get("realm")

    const setParam = useCallback((key: string, value: string | null) => {
        setParams(prev => {
            const next = new URLSearchParams(prev)
            if (value === null) next.delete(key)
            else next.set(key, value)
            return next
        }, { replace: true })
    }, [setParams])

    const summary = useRealmUsageSummary(period)
    const unavailable =
        (summary.error instanceof RealmUsageError && summary.error.kind === "unavailable") ||
        (summary.data !== undefined && coverageNeverEnabled(summary.data.coverage))
    const ready = summary.isSuccess && !unavailable
    const top = useRealmUsageTop(period, sort, ready)
    const packages = useRealmUsagePackages(ready)
    const shorter = shorterRealmUsagePeriod(period)
    const shorterPeriod = shorter ? { label: PERIOD_LABELS[shorter], select: () => setParam("period", shorter) } : null

    return (
        <div className="usage-page animate-fade-in" data-testid="usage-page">
            <header className="usage-header">
                <div>
                    <h1 className="usage-title">Usage</h1>
                    <p className="usage-subtitle">Chain and realm activity on {networkLabel}, counted by gnomonitoring.</p>
                </div>
                {!unavailable && (
                    <div className="usage-segmented" role="group" aria-label="Period">
                        {REALM_USAGE_PERIODS.map(p => (
                            <button key={p} type="button" aria-pressed={period === p} className={period === p ? "active" : ""} onClick={() => setParam("period", p)} title={`Last ${PERIOD_LABELS[p]}`}>
                                {p}
                            </button>
                        ))}
                    </div>
                )}
            </header>

            {unavailable ? (
                <UsageUnavailable networkLabel={networkLabel} />
            ) : summary.isPending ? (
                <p className="usage-muted" role="status">Loading usage…</p>
            ) : summary.isError ? (
                <UsageError error={summary.error} onRetry={() => void summary.refetch()} shorterPeriod={shorterPeriod} />
            ) : (
                <>
                    <CoverageNotes coverage={summary.data.coverage} period={period} />
                    <SummaryTiles summary={summary.data} />

                    <section className="usage-section" aria-labelledby="usage-top-title">
                        <h2 id="usage-top-title" className="usage-section__title">Top realms</h2>
                        {top.isPending ? (
                            <p className="usage-muted" role="status">Loading top realms…</p>
                        ) : top.isError ? (
                            <UsageError error={top.error} onRetry={() => void top.refetch()} shorterPeriod={shorterPeriod} what="Top realms" />
                        ) : (
                            <TopRealmsTable top={top.data} sort={sort} onSort={s => setParam("sort", s)} onOpen={p => setParam("realm", p)} />
                        )}
                    </section>

                    <section className="usage-section" aria-labelledby="usage-packages-title">
                        <h2 id="usage-packages-title" className="usage-section__title">New packages</h2>
                        {packages.isPending ? (
                            <p className="usage-muted" role="status">Loading new packages…</p>
                        ) : packages.isError ? (
                            <UsageError error={packages.error} onRetry={() => void packages.refetch()} what="New packages" />
                        ) : (
                            <PackagesList packages={packages.data} />
                        )}
                    </section>
                </>
            )}

            {realm && !unavailable && (
                <RealmUsageDrawer path={realm} period={period} onClose={() => setParam("realm", null)} shorterPeriod={shorterPeriod} />
            )}
        </div>
    )
}

export default Usage

// ── Summary tiles ───────────────────────────────────────────────────────

function Tile({ label, value, note, testId }: { label: string; value: string; note?: string; testId: string }) {
    return (
        <div className="usage-tile" data-testid={testId}>
            <span className="usage-tile__label">{label}</span>
            <span className="usage-tile__value">{value}</span>
            {note && <span className="usage-tile__note">{note}</span>}
        </div>
    )
}

function SummaryTiles({ summary }: { summary: RealmUsageSummary }) {
    const t = summary.totals
    const tx = summary.transactions
    const since = coverageDataSince(summary.coverage)
    const sinceNote = since ? `since ${formatUtc(since)}` : undefined
    const txNote = tx.retention_limited ? `since ${formatUtc(tx.since)} (shorter retention)` : sinceNote
    return (
        <div className="usage-tiles" data-testid="usage-tiles">
            <Tile testId="usage-tile-txs" label="Transactions" value={formatCount(tx.txs)} note={txNote} />
            <Tile
                testId="usage-tile-failure"
                label="Failure rate"
                value={formatRate(tx.tx_failure_rate)}
                note={tx.tx_failure_rate === null ? "no transactions" : `${formatCount(tx.txs_failed)} failed`}
            />
            <Tile
                testId="usage-tile-gas"
                label="Gas used"
                value={`${t.gas_is_estimated ? "≈" : ""}${formatCount(t.gas_used)}`}
                note={t.gas_is_estimated ? "estimated: multi-message transactions split evenly" : sinceNote}
            />
            <Tile testId="usage-tile-fees" label="Fees" value={formatFees(t.fees_ugnot)} note={sinceNote} />
            <Tile testId="usage-tile-storage" label="Storage growth" value={formatBytesDelta(t.storage_bytes_delta)} note={sinceNote} />
            <Tile testId="usage-tile-realms" label="Active realms" value={formatCount(summary.active_realms)} note={sinceNote} />
        </div>
    )
}

// ── Top realms ──────────────────────────────────────────────────────────

const TOP_COLUMNS: { sort: RealmUsageSort; label: string }[] = [
    { sort: "calls", label: "Calls" },
    { sort: "failures", label: "Failures" },
    { sort: "callers", label: "Callers" },
    { sort: "gas", label: "Gas" },
    { sort: "fees", label: "Fees" },
    { sort: "storage", label: "Storage" },
]

function TopRealmsTable({ top, sort, onSort, onOpen }: {
    top: RealmUsageTop
    sort: RealmUsageSort
    onSort: (s: RealmUsageSort) => void
    onOpen: (path: string) => void
}) {
    if (top.realms.length === 0) {
        return <p className="usage-muted" data-testid="usage-top-empty">No realm calls in this period.</p>
    }
    return (
        <div className="usage-table-wrap">
            <table className="usage-table" data-testid="usage-top-table">
                <thead>
                    <tr>
                        <th scope="col">Realm</th>
                        {TOP_COLUMNS.map(c => (
                            <th key={c.sort} scope="col" className="num" aria-sort={sort === c.sort ? "descending" : "none"}>
                                <button type="button" className={`usage-sort${sort === c.sort ? " active" : ""}`} onClick={() => onSort(c.sort)}>
                                    {c.label}{sort === c.sort ? " ↓" : ""}
                                </button>
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {top.realms.map(r => (
                        <tr key={r.pkg_path}>
                            <td>
                                <button type="button" className="usage-realm-link" onClick={() => onOpen(r.pkg_path ?? "")}>{r.pkg_path}</button>
                            </td>
                            <td className="num">{formatCount(r.calls)}</td>
                            <td className="num" title={r.failure_rate === null ? "No calls" : `${formatRate(r.failure_rate)} of calls`}>
                                {formatCount(r.calls_failed)}
                            </td>
                            <td className="num">{formatCount(r.distinct_callers)}</td>
                            <td className="num" title={r.gas_is_estimated ? "Estimated: multi-message transactions split evenly" : undefined}>
                                {r.gas_is_estimated ? "≈" : ""}{formatCount(r.gas_used)}
                            </td>
                            <td className="num">{formatFees(r.fees_ugnot)}</td>
                            <td className="num">{formatBytesDelta(r.storage_bytes_delta)}</td>
                        </tr>
                    ))}
                </tbody>
            </table>
        </div>
    )
}

// ── New packages ────────────────────────────────────────────────────────

function PackagesList({ packages }: { packages: RealmUsagePackages }) {
    const first = packages.coverage.first_enabled_at
    return (
        <>
            {first && <p className="usage-muted" data-testid="usage-packages-since">Packages seen since {formatUtc(first)}.</p>}
            {packages.packages.length === 0 ? (
                <p className="usage-muted" data-testid="usage-packages-empty">No new packages yet.</p>
            ) : (
                <ul className="usage-packages" data-testid="usage-packages">
                    {packages.packages.map(p => {
                        const height = p.status === "rejected" ? p.rejected_height : p.status === "enabled" ? p.enabled_height : p.submitted_height
                        return (
                            <li key={p.pkg_path} className="usage-package">
                                <span className="usage-package__path mono">{p.pkg_path}</span>
                                <span className={`usage-badge usage-badge--${p.status}`}>{p.status}</span>
                                <span className="usage-package__meta">
                                    {p.kind}{height !== null ? ` · block ${formatCount(height)}` : ""} · {p.file_count} {p.file_count === 1 ? "file" : "files"}
                                </span>
                            </li>
                        )
                    })}
                </ul>
            )}
        </>
    )
}
