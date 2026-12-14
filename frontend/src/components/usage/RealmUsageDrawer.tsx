/**
 * RealmUsageDrawer — one realm's usage over the selected period: totals, a
 * time series, top functions and top error kinds. Slide-in panel like the
 * Directory drawer; Escape or the backdrop closes it.
 *
 * @module components/usage/RealmUsageDrawer
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts"
import { useFocusTrap } from "../../hooks/useFocusTrap"
import { useRealmUsageDetail } from "../../hooks/useRealmUsage"
import { fillRealmUsageSeries, type RealmUsageDetail, type RealmUsagePeriod } from "../../lib/realmUsage"
import {
    formatBucket,
    formatBytesDelta,
    formatCount,
    formatFees,
    formatRate,
    formatUtc,
    shortPkgName,
} from "../../lib/realmUsageFormat"
import { CoverageNotes, UsageError } from "./UsageStates"

type SeriesMetric = "calls" | "gas" | "fees" | "storage"

const METRICS: { key: SeriesMetric; label: string }[] = [
    { key: "calls", label: "Calls" },
    { key: "gas", label: "Gas" },
    { key: "fees", label: "Fees" },
    { key: "storage", label: "Storage" },
]

const AXIS_TICK = { fill: "var(--color-text-secondary)", fontSize: "var(--pro-caption, 10px)" }

interface RealmUsageDrawerProps {
    path: string
    period: RealmUsagePeriod
    onClose: () => void
    onShorterPeriod: () => void
}

export function RealmUsageDrawer({ path, period, onClose, onShorterPeriod }: RealmUsageDrawerProps) {
    const query = useRealmUsageDetail(path, period)
    const [visible, setVisible] = useState(false)
    const panelRef = useRef<HTMLDivElement>(null)
    const closeTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
    useFocusTrap(panelRef, true)

    const handleClose = useCallback(() => {
        setVisible(false)
        if (closeTimer.current) clearTimeout(closeTimer.current)
        closeTimer.current = setTimeout(onClose, 250)
    }, [onClose])

    useEffect(() => {
        const frame = requestAnimationFrame(() => setVisible(true))
        return () => { cancelAnimationFrame(frame); if (closeTimer.current) clearTimeout(closeTimer.current) }
    }, [])

    useEffect(() => {
        const handler = (e: KeyboardEvent) => { if (e.key === "Escape") handleClose() }
        document.addEventListener("keydown", handler)
        return () => document.removeEventListener("keydown", handler)
    }, [handleClose])

    return (
        <div className={`usage-drawer-overlay${visible ? " visible" : ""}`} onClick={handleClose}>
            <div
                ref={panelRef}
                className={`usage-drawer${visible ? " visible" : ""}`}
                onClick={e => e.stopPropagation()}
                role="dialog"
                aria-modal="true"
                aria-label={`${shortPkgName(path)} usage`}
                data-testid="usage-drawer"
            >
                <div className="usage-drawer__header">
                    <div className="usage-drawer__heading">
                        <h2 className="usage-drawer__title">{shortPkgName(path)}</h2>
                        <span className="usage-drawer__path">{path}</span>
                    </div>
                    <button type="button" className="usage-drawer__close" onClick={handleClose} aria-label="Close">✕</button>
                </div>
                <div className="usage-drawer__body">
                    {query.isPending ? (
                        <p className="usage-muted" role="status">Loading realm usage…</p>
                    ) : query.isError ? (
                        <UsageError error={query.error} onRetry={() => void query.refetch()} onShorterPeriod={onShorterPeriod} what="Realm usage" />
                    ) : (
                        <RealmUsageDetailView detail={query.data} />
                    )}
                </div>
            </div>
        </div>
    )
}

function RealmUsageDetailView({ detail }: { detail: RealmUsageDetail }) {
    const [metric, setMetric] = useState<SeriesMetric>("calls")
    const t = detail.totals
    const data = useMemo(() => fillRealmUsageSeries(detail).map(p => ({
        label: formatBucket(p.bucket, detail.series_bucket),
        succeeded: p.calls - p.calls_failed,
        failed: p.calls_failed,
        gas: p.gas_used,
        fees: p.fees_ugnot / 1_000_000,
        storage: p.storage_bytes_delta,
    })), [detail])
    const errors = detail.top_error_kinds

    return (
        <>
            <CoverageNotes coverage={detail.coverage} period={detail.period} />
            <dl className="usage-drawer__totals">
                <div><dt>Calls</dt><dd>{formatCount(t.calls)}</dd></div>
                <div><dt>Failure rate</dt><dd title={t.failure_rate === null ? "No calls in this period" : undefined}>{formatRate(t.failure_rate)}</dd></div>
                <div><dt>Callers</dt><dd>{formatCount(t.distinct_callers)}</dd></div>
                <div>
                    <dt>Gas{t.gas_is_estimated && <span className="usage-estimated"> (estimated)</span>}</dt>
                    <dd>{t.gas_is_estimated ? "≈" : ""}{formatCount(t.gas_used)}</dd>
                </div>
                <div><dt>Fees</dt><dd>{formatFees(t.fees_ugnot)}</dd></div>
                <div><dt>Storage</dt><dd>{formatBytesDelta(t.storage_bytes_delta)}</dd></div>
            </dl>

            <section className="usage-drawer__section" aria-labelledby="usage-series-title">
                <div className="usage-drawer__section-head">
                    <h3 id="usage-series-title">Per {detail.series_bucket}</h3>
                    <div className="usage-segmented usage-segmented--small" role="group" aria-label="Series metric">
                        {METRICS.map(m => (
                            <button key={m.key} type="button" aria-pressed={metric === m.key} className={metric === m.key ? "active" : ""} onClick={() => setMetric(m.key)}>{m.label}</button>
                        ))}
                    </div>
                </div>
                {detail.series.length === 0 ? (
                    <p className="usage-muted">No activity in this period.</p>
                ) : (
                    <div className="usage-chart" data-testid="usage-series-chart">
                        <ResponsiveContainer width="100%" height={200}>
                            <BarChart data={data} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} maxBarSize={40}>
                                <CartesianGrid stroke="var(--color-border)" vertical={false} />
                                <XAxis dataKey="label" tick={AXIS_TICK} minTickGap={12} />
                                <YAxis tick={AXIS_TICK} width={48} tickFormatter={(v: number) => metric === "storage" ? formatBytesDelta(v) : formatCount(v)} />
                                <Tooltip
                                    contentStyle={{ background: "var(--color-bg-card)", border: "1px solid var(--color-border)", borderRadius: 6, fontSize: "var(--pro-caption, 11px)" }}
                                    formatter={(v: number) => metric === "storage" ? formatBytesDelta(v) : metric === "fees" ? `${v} GNOT` : formatCount(v)}
                                />
                                {/* Direct children only: recharts does not look inside fragments. */}
                                {metric === "calls" && <Legend wrapperStyle={{ fontSize: "var(--pro-caption, 10px)" }} />}
                                {metric === "calls" && <Bar dataKey="succeeded" name="Succeeded" stackId="calls" fill="var(--color-info)" />}
                                {metric === "calls" && <Bar dataKey="failed" name="Failed" stackId="calls" fill="var(--color-danger)" />}
                                {metric !== "calls" && <Bar dataKey={metric} name={METRICS.find(m => m.key === metric)?.label} fill="var(--color-info)" />}
                            </BarChart>
                        </ResponsiveContainer>
                    </div>
                )}
            </section>

            <section className="usage-drawer__section" aria-labelledby="usage-functions-title">
                <h3 id="usage-functions-title">Top functions</h3>
                {detail.top_functions.length === 0 ? (
                    <p className="usage-muted">No function calls in this period.</p>
                ) : (
                    <table className="usage-table usage-table--compact">
                        <thead><tr><th scope="col">Function</th><th scope="col" className="num">Calls</th><th scope="col" className="num">Failures</th></tr></thead>
                        <tbody>
                            {detail.top_functions.map(f => (
                                <tr key={f.func}><td className="mono">{f.func}</td><td className="num">{formatCount(f.calls)}</td><td className="num">{formatCount(f.failures)}</td></tr>
                            ))}
                        </tbody>
                    </table>
                )}
            </section>

            <section className="usage-drawer__section" aria-labelledby="usage-errors-title">
                <h3 id="usage-errors-title">Top error kinds</h3>
                {errors.retention_limited && (
                    <p className="usage-muted" data-testid="usage-errors-since">Errors are kept for a shorter time: counted since {formatUtc(errors.since)}.</p>
                )}
                {errors.kinds.length === 0 ? (
                    <p className="usage-muted">No failed calls in this period.</p>
                ) : (
                    <table className="usage-table usage-table--compact">
                        <thead><tr><th scope="col">Error</th><th scope="col" className="num">Count</th></tr></thead>
                        <tbody>
                            {errors.kinds.map(k => (
                                <tr key={k.error_kind}><td className="mono">{k.error_kind}</td><td className="num">{formatCount(k.count)}</td></tr>
                            ))}
                        </tbody>
                    </table>
                )}
            </section>
        </>
    )
}
