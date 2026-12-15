/**
 * Shared states of the Usage page: a failed read and the coverage notes that
 * keep partial figures from reading as zeros.
 *
 * @module components/usage/UsageStates
 */

import { RealmUsageError, coverageDataSince, type RealmUsageCoverage, type RealmUsagePeriod } from "../../lib/realmUsage"
import { formatUtc } from "../../lib/realmUsageFormat"

interface UsageErrorProps {
    error: unknown
    onRetry: () => void
    /** Offered on a retention refusal: the next shorter period, if any, and how to switch to it. */
    shorterPeriod?: { label: string; select: () => void } | null
    /** What failed, e.g. "Top realms"; the page-level error leaves it out. */
    what?: string
}

/** One failed read: busy and network errors offer a retry, a 400 never does. */
export function UsageError({ error, onRetry, shorterPeriod, what }: UsageErrorProps) {
    const kind = error instanceof RealmUsageError ? error.kind : "network"
    const subject = what ?? "Usage data"
    if (kind === "retention") {
        return (
            <div className="usage-state usage-state--warning" role="status" data-testid="usage-state-retention">
                <p className="usage-state__title">This period is longer than the monitoring server keeps.</p>
                {shorterPeriod ? (
                    <>
                        <p className="usage-state__body">Choose a shorter period.</p>
                        <button type="button" className="usage-state__action" onClick={shorterPeriod.select}>Show the last {shorterPeriod.label}</button>
                    </>
                ) : (
                    <p className="usage-state__body">No shorter period is available.</p>
                )}
            </div>
        )
    }
    if (kind === "bad-request") {
        return (
            <div className="usage-state usage-state--error" role="alert" data-testid="usage-state-bad-request">
                <p className="usage-state__title">{subject} could not be loaded: the request was refused.</p>
            </div>
        )
    }
    const title = kind === "busy"
        ? `${subject} is temporarily unavailable: the monitoring server is busy.`
        : kind === "invalid"
            ? `${subject} could not be loaded: the monitoring server sent an unexpected answer.`
            : `${subject} could not be loaded: the monitoring server did not answer.`
    return (
        <div className="usage-state usage-state--error" role="alert" data-testid={`usage-state-${kind === "busy" || kind === "invalid" ? kind : "network"}`}>
            <p className="usage-state__title">{title}</p>
            <button type="button" className="usage-state__action" onClick={onRetry}>Retry</button>
        </div>
    )
}

/** The whole page when the network has no realm usage data at all. */
export function UsageUnavailable({ networkLabel }: { networkLabel: string }) {
    return (
        <div className="usage-state usage-state--muted" role="status" data-testid="usage-state-unavailable">
            <p className="usage-state__title">Usage data is not available on {networkLabel}.</p>
            <p className="usage-state__body">
                The monitoring server does not count realm usage for this network. Switch to another network to see
                its chain and realm activity.
            </p>
        </div>
    )
}

/** Notes on what the window's figures cover. Renders nothing for a fully covered window. */
export function CoverageNotes({ coverage, period }: { coverage: RealmUsageCoverage; period: RealmUsagePeriod }) {
    const since = coverageDataSince(coverage)
    const notes: { key: string; text: string }[] = []
    if (since) {
        notes.push({ key: "since", text: `Data since ${formatUtc(since)}: counting started after the start of this ${period} window, so the figures cover less than ${period}.` })
    }
    if (!coverage.enabled && coverage.disabled_at) {
        notes.push({ key: "disabled", text: `Counting stopped on ${formatUtc(coverage.disabled_at)}: later activity is not included.` })
    }
    if (coverage.partial_days.length > 0) {
        notes.push({ key: "partial", text: `Incomplete days (some blocks not counted): ${coverage.partial_days.join(", ")}.` })
    }
    if (coverage.unrolled_days.length > 0 || coverage.pending_heights > 0) {
        notes.push({ key: "pending", text: "The most recent blocks are still being processed: the latest figures may rise." })
    }
    if (coverage.daily_as_of) {
        notes.push({ key: "daily-as-of", text: `Daily figures as of ${formatUtc(coverage.daily_as_of)}: blocks stored since then are not included yet.` })
    }
    if (notes.length === 0) return null
    return (
        <div className="usage-coverage" role="note" data-testid="usage-coverage">
            {notes.map(n => <p key={n.key} className="usage-coverage__item" data-testid={`usage-coverage-${n.key}`}>{n.text}</p>)}
        </div>
    )
}
