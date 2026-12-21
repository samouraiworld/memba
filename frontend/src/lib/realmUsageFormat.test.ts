import { describe, expect, it } from "vitest"
import { formatBucket, formatBucketLabels, formatBytesDelta, formatCount, formatFees, formatRate, formatUtc, shortPkgName } from "./realmUsageFormat"

describe("realm usage formatting", () => {
    it("formats counts, compact past 100k", () => {
        expect(formatCount(1234)).toBe("1,234")
        expect(formatCount(12_345_678)).toBe("12.3M")
    })

    it("formats a null failure rate as an em dash, not 0%", () => {
        expect(formatRate(null)).toBe("—")
        expect(formatRate(0)).toBe("0.0%")
        expect(formatRate(0.025)).toBe("2.5%")
        expect(formatRate(0.0004)).toBe("<0.1%")
        expect(formatRate(0.5)).toBe("50%")
    })

    it("keeps an abnormal failure rate between 0% and 100%", () => {
        expect(formatRate(1.7)).toBe("100%")
        expect(formatRate(-0.2)).toBe("0.0%")
        expect(formatRate(Number.POSITIVE_INFINITY)).toBe("—")
        expect(formatRate(Number.NaN)).toBe("—")
    })

    it("formats fees in GNOT", () => {
        expect(formatFees(0)).toBe("0 GNOT")
        expect(formatFees(2_500_000)).toBe("2.5 GNOT")
        expect(formatFees(5_000)).toBe("<0.01 GNOT")
    })

    it("formats signed storage deltas", () => {
        expect(formatBytesDelta(0)).toBe("0 B")
        expect(formatBytesDelta(300)).toBe("+300 B")
        expect(formatBytesDelta(-2048)).toBe("-2.0 KB")
        expect(formatBytesDelta(5 * 1024 * 1024)).toBe("+5.0 MB")
    })

    it("formats UTC dates and buckets", () => {
        expect(formatUtc("2026-12-14T13:12:00Z")).toBe("Dec 14, 2026, 13:12 UTC")
        expect(formatBucket("2026-12-14T13:00:00Z", "hour")).toBe("13:00")
        expect(formatBucket("2026-12-14T00:00:00Z", "day")).toBe("Dec 14")
    })

    it("adds the day to hour labels that would repeat in a rolling 24h window", () => {
        const buckets = ["2026-12-13T15:00:00Z", "2026-12-13T16:00:00Z", "2026-12-14T14:00:00Z", "2026-12-14T15:00:00Z"]
        expect(formatBucketLabels(buckets, "hour")).toEqual(["Dec 13, 15:00", "16:00", "14:00", "Dec 14, 15:00"])
        expect(formatBucketLabels(buckets.slice(1), "hour")).toEqual(["16:00", "14:00", "15:00"])
        expect(formatBucketLabels(["2026-12-13T00:00:00Z", "2026-12-14T00:00:00Z"], "day")).toEqual(["Dec 13", "Dec 14"])
    })

    it("shortens a package path to its last segment", () => {
        expect(shortPkgName("gno.land/r/demo/boards")).toBe("boards")
        expect(shortPkgName("run")).toBe("run")
    })
})
