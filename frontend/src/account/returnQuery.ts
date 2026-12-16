/**
 * Sign-in and sign-out come back to the current page without its query
 * string, so the query (Memba OS window tokens, filters) never travels to the
 * sign-in host. It waits in this tab's sessionStorage instead and is put back
 * when the page loads again.
 *
 * @module account/returnQuery
 */

export const RETURN_QUERY_KEY = "memba_account_return_query"
/** A round trip that takes longer than this was abandoned: its query is not put back. */
export const RETURN_QUERY_MAX_AGE_MS = 15 * 60_000

/** Keeps this page's query for the return of a sign-in or sign-out redirect. */
export function saveReturnQuery(now = Date.now()): void {
    try {
        if (!window.location.search) { sessionStorage.removeItem(RETURN_QUERY_KEY); return }
        sessionStorage.setItem(RETURN_QUERY_KEY, JSON.stringify({ path: window.location.pathname, search: window.location.search, at: now }))
    } catch { /* storage unavailable: the page comes back without its query */ }
}

/**
 * Puts a saved query back, once: only on the page it was saved on, only when
 * the URL has no query of its own, and only soon after it was saved. The
 * fragment (a sign-in return) is kept.
 */
export function restoreReturnQuery(now = Date.now()): void {
    try {
        const raw = sessionStorage.getItem(RETURN_QUERY_KEY)
        if (raw === null) return
        sessionStorage.removeItem(RETURN_QUERY_KEY)
        const saved: unknown = JSON.parse(raw)
        if (!saved || typeof saved !== "object") return
        const { path, search, at } = saved as { path?: unknown; search?: unknown; at?: unknown }
        if (typeof search !== "string" || !search.startsWith("?") || search.includes("#")) return
        if (path !== window.location.pathname || window.location.search) return
        if (typeof at !== "number" || now < at || now - at > RETURN_QUERY_MAX_AGE_MS) return
        history.replaceState(history.state, "", window.location.pathname + search + window.location.hash)
    } catch { /* storage unavailable or a malformed entry: keep the URL as it is */ }
}
