/**
 * RealmUsageDrawer — one realm's usage over the selected period: totals, a
 * time series, top functions and top error kinds. Slide-in panel like the
 * Directory drawer; Escape or the backdrop closes it. In a Memba OS window
 * that is not the active one, the drawer is not modal and ignores Escape, so
 * it does not block the shell shortcuts, nor takes the focus.
 *
 * Rendered in a portal: the page wrapper animates with a transform, which would
 * make the fixed panel scroll with the page and clip it. Inside a Memba OS
 * window the portal targets the window's page (.os-classic), so the drawer stays
 * in the window and keeps its theme.
 *
 * @module components/usage/RealmUsageDrawer
 */

import { useCallback, useEffect, useMemo, useRef, useState } from "react"
import { createPortal } from "react-dom"
import { Bar, BarChart, CartesianGrid, Legend, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts"
import { useFocusTrap } from "../../hooks/useFocusTrap"
import { useRealmUsageDetail } from "../../hooks/useRealmUsage"
import { useWindowActive } from "../../os/page/WindowActivity"
import { fillRealmUsageSeries, type RealmUsageDetail, type RealmUsagePeriod } from "../../lib/realmUsage"
import {
    formatBucketLabels,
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
    shorterPeriod: { label: string; select: () => void } | null
}

/**
 * Where the drawer portal goes: the Memba OS window page around the anchor,
 * else the body. Returns a callback ref for the anchor and the target once known.
 */
function usePortalTarget(): [(el: HTMLElement | null) => void, HTMLElement | null] {
    const [target, setTarget] = useState<HTMLElement | null>(null)
    const anchor = useCallback((el: HTMLElement | null) => {
        if (el) setTarget(el.closest<HTMLElement>(".os-classic") ?? document.body)
    }, [])
    return [anchor, target]
}

export function RealmUsageDrawer({ path, period, onClose, shorterPeriod }: RealmUsageDrawerProps) {
    const query = useRealmUsageDetail(path, period)
    const [anchorRef, target] = usePortalTarget()
    const windowActive = useWindowActive()
    const [opened, setOpened] = useState(false)
    const [closing, setClosing] = useState(false)
    // A new realm path during the close animation reopens the drawer.
    const [shownPath, setShownPath] = useState(path)
    if (shownPath !== path) {
        setShownPath(path)
        setClosing(false)
    }
    const visible = opened && !closing
    const panelRef = useRef<HTMLDivElement>(null)
    const closeTimer = useRef<ReturnType<typeof setTimeout> | null>(null)
    // Trap the focus only once the window is active: taking the focus in a
    // background window would raise it. Once taken, keep it: releasing it moves
    // the focus back into this window, which raises it too.
    const [trapFocus, setTrapFocus] = useState(false)
    if (!trapFocus && target !== null && windowActive) setTrapFocus(true)
    // For the same reason, the focus goes back to the opener only if this
    // window is still active when the drawer unmounts (after the close
    // animation, by which time the user may have switched windows).
    useFocusTrap(panelRef, trapFocus, { restoreFocus: windowActive })

    const handleClose = useCallback(() => {
        setClosing(true)
        if (closeTimer.current) clearTimeout(closeTimer.current)
        closeTimer.current = setTimeout(onClose, 250)
    }, [onClose])

    // The route moved to another realm during the close animation: cancel the
    // close, or it would close the drawer just opened on the new realm.
    useEffect(() => {
        if (closeTimer.current) clearTimeout(closeTimer.current)
        closeTimer.current = null
    }, [path])

    useEffect(() => {
        const frame = requestAnimationFrame(() => setOpened(true))
        return () => { cancelAnimationFrame(frame); if (closeTimer.current) clearTimeout(closeTimer.current) }
    }, [])

    useEffect(() => {
        if (!windowActive) return
        const handler = (e: KeyboardEvent) => { if (e.key === "Escape") handleClose() }
        document.addEventListener("keydown", handler)
        return () => document.removeEventListener("keydown", handler)
    }, [handleClose, windowActive])

    const drawer = (
        <div className={`usage-drawer-overlay${visible ? " visible" : ""}`} onClick={handleClose}>
            <div
                ref={panelRef}
                className={`usage-drawer${visible ? " visible" : ""}`}
                onClick={e => e.stopPropagation()}
                role="dialog"
                aria-modal={windowActive ? "true" : undefined}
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
                        <UsageError error={query.error} onRetry={() => void query.refetch()} shorterPeriod={shorterPeriod} what="Realm usage" />
                    ) : (
                        <RealmUsageDetailView detail={query.data} />
                    )}
                </div>
            </div>
        </div>
    )

    return (
        <>
            <span ref={anchorRef} hidden />
            {target && createPortal(drawer, target)}
        </>
    )
}

function RealmUsageDetailView({ detail }: { detail: RealmUsageDetail }) {
    const [metric, setMetric] = useState<SeriesMetric>("calls")
    const t = detail.totals
    const data = useMemo(() => {
        const points = fillRealmUsageSeries(detail)
        const labels = formatBucketLabels(points.map(p => p.bucket), detail.series_bucket)
        return points.map((p, i) => ({
            label: labels[i],
            // A day not rolled up yet has unknown figures: no bar, not a zero bar.
            succeeded: p.pending ? null : p.calls - p.calls_failed,
            failed: p.pending ? null : p.calls_failed,
            gas: p.pending ? null : p.gas_used,
            fees: p.pending ? null : p.fees_ugnot,
            storage: p.pending ? null : p.storage_bytes_delta,
        }))
    }, [detail])
    const unrolled = detail.series_bucket === "day" ? detail.coverage.unrolled_days : []
    const formatValue = useCallback((raw: unknown) => {
        const v = typeof raw === "number" ? raw : null
        if (v === null) return "not rolled up yet"
        return metric === "storage" ? formatBytesDelta(v) : metric === "fees" ? formatFees(v) : formatCount(v)
    }, [metric])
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
                {detail.series.length === 0 && unrolled.length > 0 ? (
                    <p className="usage-muted" data-testid="usage-series-pending">Daily figures for {unrolled.join(", ")} are not rolled up yet.</p>
                ) : detail.series.length === 0 ? (
                    <p className="usage-muted">No activity in this period.</p>
                ) : (
                    <div className="usage-chart" data-testid="usage-series-chart">
                        <ResponsiveContainer width="100%" height={200}>
                            <BarChart data={data} margin={{ left: 0, right: 8, top: 8, bottom: 0 }} maxBarSize={40} accessibilityLayer>
                                <CartesianGrid stroke="var(--color-border)" vertical={false} />
                                <XAxis dataKey="label" tick={AXIS_TICK} minTickGap={12} />
                                <YAxis tick={AXIS_TICK} width={metric === "fees" ? 72 : 48} tickFormatter={formatValue} />
                                <Tooltip
                                    contentStyle={{ background: "var(--color-bg-card)", border: "1px solid var(--color-border)", borderRadius: 6, fontSize: "var(--pro-caption, 11px)" }}
                                    formatter={formatValue}
                                />
                                {/* Direct children only: recharts does not look inside fragments. */}
                                {metric === "calls" && <Legend wrapperStyle={{ fontSize: "var(--pro-caption, 10px)" }} />}
                                {metric === "calls" && <Bar dataKey="succeeded" name="Succeeded" stackId="calls" fill="var(--color-info)" />}
                                {metric === "calls" && <Bar dataKey="failed" name="Failed" stackId="calls" fill="var(--color-danger)" />}
                                {metric !== "calls" && <Bar dataKey={metric} name={METRICS.find(m => m.key === metric)?.label} fill="var(--color-info)" />}
                            </BarChart>
                        </ResponsiveContainer>
                        {unrolled.length > 0 && (
                            <p className="usage-muted" data-testid="usage-series-pending">Not rolled up yet, no bar: {unrolled.join(", ")}.</p>
                        )}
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
                    <p className="usage-muted" data-testid="usage-errors-empty">
                        {errors.retention_limited
                            ? `No failed calls since ${formatUtc(errors.since)}; earlier failures in this period are no longer kept.`
                            : "No failed calls in this period."}
                    </p>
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
