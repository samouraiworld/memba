/**
 * Display helpers for the Usage page (lib/realmUsage figures).
 *
 * @module lib/realmUsageFormat
 */

const UGNOT_PER_GNOT = 1_000_000

const compact = new Intl.NumberFormat("en-US", { notation: "compact", maximumFractionDigits: 1 })
const whole = new Intl.NumberFormat("en-US")

/** 1234 → "1,234"; 12_345_678 → "12.3M" (compact past 100k). */
export function formatCount(n: number): string {
    return Math.abs(n) >= 100_000 ? compact.format(n) : whole.format(n)
}

/**
 * A 0..1 ratio as a percentage; null (no calls) or a non-finite value as an
 * em dash. A value outside 0..1 is clamped, so it never shows as a negative
 * percent or more than 100%.
 */
export function formatRate(rate: number | null): string {
    if (rate === null || !Number.isFinite(rate)) return "—"
    const pct = Math.min(1, Math.max(0, rate)) * 100
    if (pct > 0 && pct < 0.1) return "<0.1%"
    return `${pct.toFixed(pct >= 10 ? 0 : 1)}%`
}

/** ugnot as GNOT, compact for large amounts. */
export function formatFees(ugnot: number): string {
    const gnot = ugnot / UGNOT_PER_GNOT
    if (gnot === 0) return "0 GNOT"
    if (Math.abs(gnot) >= 100_000) return `${compact.format(gnot)} GNOT`
    if (Math.abs(gnot) < 0.01) return "<0.01 GNOT"
    return `${gnot.toLocaleString("en-US", { maximumFractionDigits: 2 })} GNOT`
}

/** Signed byte delta: "+1.2 KB", "-300 B", "0 B". */
export function formatBytesDelta(bytes: number): string {
    const sign = bytes > 0 ? "+" : bytes < 0 ? "-" : ""
    const abs = Math.abs(bytes)
    const units = ["B", "KB", "MB", "GB"]
    let v = abs
    let i = 0
    while (v >= 1024 && i < units.length - 1) {
        v /= 1024
        i++
    }
    const num = i === 0 ? String(v) : v.toFixed(v >= 10 ? 0 : 1)
    return `${sign}${num} ${units[i]}`
}

/** "2026-12-14T13:12:00Z" → "Dec 14, 2026, 13:12 UTC". */
export function formatUtc(iso: string): string {
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return iso
    return d.toLocaleString("en-US", {
        timeZone: "UTC",
        year: "numeric",
        month: "short",
        day: "numeric",
        hour: "2-digit",
        minute: "2-digit",
        hourCycle: "h23",
    }) + " UTC"
}

/** Chart axis label for a series bucket. */
export function formatBucket(iso: string, bucket: "hour" | "day"): string {
    const d = new Date(iso)
    if (Number.isNaN(d.getTime())) return iso
    return bucket === "hour"
        ? d.toLocaleTimeString("en-US", { timeZone: "UTC", hour: "2-digit", minute: "2-digit", hourCycle: "h23" })
        : d.toLocaleDateString("en-US", { timeZone: "UTC", month: "short", day: "numeric" })
}

/**
 * Chart axis labels for a series. A rolling 24h window starts and ends inside
 * the same hour of two days, so its first and last hour labels repeat: those
 * get the day too ("Dec 13, 15:00").
 */
export function formatBucketLabels(buckets: string[], bucket: "hour" | "day"): string[] {
    const labels = buckets.map(b => formatBucket(b, bucket))
    if (bucket !== "hour") return labels
    const count = new Map<string, number>()
    for (const l of labels) count.set(l, (count.get(l) ?? 0) + 1)
    return labels.map((l, i) => {
        if ((count.get(l) ?? 0) < 2) return l
        const day = new Date(buckets[i]).toLocaleDateString("en-US", { timeZone: "UTC", month: "short", day: "numeric" })
        return `${day}, ${l}`
    })
}

/** Last path segment, for compact labels: gno.land/r/demo/boards → boards. */
export function shortPkgName(path: string): string {
    return path.split("/").filter(Boolean).pop() || path
}
