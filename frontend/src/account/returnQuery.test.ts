import { beforeEach, describe, expect, it } from "vitest"
import { RETURN_QUERY_KEY, RETURN_QUERY_MAX_AGE_MS, restoreReturnQuery, saveReturnQuery } from "./returnQuery"

const url = () => window.location.pathname + window.location.search + window.location.hash

beforeEach(() => { sessionStorage.clear(); history.replaceState(null, "", "/") })

describe("the query of a sign-in round trip", () => {
    it("comes back on the sign-in return, before the fragment, once", () => {
        history.replaceState(null, "", "/os/settings?w=a1,b2&tab=notifications")
        saveReturnQuery(1_000)
        history.replaceState(null, "", "/os/settings#state=s1&code=c1")
        restoreReturnQuery(2_000)
        expect(url()).toBe("/os/settings?w=a1,b2&tab=notifications#state=s1&code=c1")
        expect(sessionStorage.getItem(RETURN_QUERY_KEY)).toBeNull()
        history.replaceState(null, "", "/os/settings")
        restoreReturnQuery(3_000)
        expect(url()).toBe("/os/settings")
    })

    it("is saved only when the page has one", () => {
        sessionStorage.setItem(RETURN_QUERY_KEY, "stale")
        history.replaceState(null, "", "/mainnet/alerts")
        saveReturnQuery()
        expect(sessionStorage.getItem(RETURN_QUERY_KEY)).toBeNull()
    })

    it("never lands on another page, over a query, or after the round trip was abandoned", () => {
        const roundTrip = (to: string, after: number) => {
            history.replaceState(null, "", "/os/settings?tab=1")
            saveReturnQuery(1_000)
            history.replaceState(null, "", to)
            restoreReturnQuery(1_000 + after)
            return url()
        }
        expect(roundTrip("/os/notes", 10)).toBe("/os/notes")
        expect(roundTrip("/os/settings?tab=2", 10)).toBe("/os/settings?tab=2")
        expect(roundTrip("/os/settings", RETURN_QUERY_MAX_AGE_MS + 1)).toBe("/os/settings")
        expect(roundTrip("/os/settings", -1)).toBe("/os/settings")
    })

    it("ignores a malformed entry and drops it", () => {
        for (const raw of ["{", "null", JSON.stringify({ path: "/", search: "w=1", at: 1 }), JSON.stringify({ path: "/", search: "?a#b", at: 1 })]) {
            sessionStorage.setItem(RETURN_QUERY_KEY, raw)
            restoreReturnQuery(2)
            expect(url()).toBe("/")
            expect(sessionStorage.getItem(RETURN_QUERY_KEY)).toBeNull()
        }
    })
})
