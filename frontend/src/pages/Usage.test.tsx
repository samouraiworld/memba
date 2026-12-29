/**
 * Usage.test.tsx — every state of the Usage page against a stubbed
 * gnomonitoring: full data, a chain the server does not serve, a chain never
 * counted, partial coverage, estimated gas and a null failure rate, a busy
 * server and a network error with retry, a 30d period beyond retention, and
 * the realm drawer.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { useEffect } from "react"
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import { MemoryRouter, useLocation, useNavigate, type NavigateFunction } from "react-router-dom"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"

vi.mock("../lib/config", () => ({
    GNO_CHAIN_ID: "gnoland-1",
    GNO_MONITORING_CHAIN: "gnoland-1",
    GNO_MONITORING_API_URL: "https://gnomonitoring.example.com",
}))
// jsdom has no layout, so the real trap never finds a focusable element: record
// whether the drawer asks for it instead.
const focusTrap = vi.hoisted(() => vi.fn())
vi.mock("../hooks/useFocusTrap", () => ({ useFocusTrap: focusTrap }))
vi.mock("../hooks/useNetwork", () => ({ useNetwork: () => ({ networkKey: "mainnet", chainId: "gnoland-1", label: "Gno.land Mainnet" }) }))

import { Usage } from "./Usage"
import { WindowActivityContext } from "../os/page/WindowActivity"
import { coverage, detail, FIRST_ENABLED, jsonResponse, packages, summary, textResponse, top, totals } from "../test/realmUsageFixtures"

type Handler = (url: URL) => Response | Promise<Response>
const fetchMock = vi.fn()

function serve(routes: Record<string, Handler>) {
    fetchMock.mockImplementation(async (raw: string) => {
        const url = new URL(raw)
        const h = routes[url.pathname]
        if (!h) throw new Error(`unexpected request ${url.pathname}`)
        return h(url)
    })
}

const OK: Record<string, Handler> = {
    "/api/realms/summary": () => jsonResponse(summary()),
    "/api/realms/top": () => jsonResponse(top()),
    "/api/realms/packages": () => jsonResponse(packages()),
    "/api/realms/realm": () => jsonResponse(detail()),
}

let lastSearch = ""
function SearchProbe() {
    const { search } = useLocation()
    useEffect(() => { lastSearch = search }, [search])
    return null
}

let navigateTo: NavigateFunction = () => {}
function NavigateProbe() {
    const navigate = useNavigate()
    useEffect(() => { navigateTo = navigate }, [navigate])
    return null
}

let client: QueryClient
function tree(path: string, windowActive: boolean) {
    return (
        <MemoryRouter initialEntries={[path]}>
            <QueryClientProvider client={client}>
                <WindowActivityContext.Provider value={windowActive}>
                    <Usage />
                </WindowActivityContext.Provider>
                <SearchProbe />
                <NavigateProbe />
            </QueryClientProvider>
        </MemoryRouter>
    )
}

function mount(path = "/usage", windowActive = true) {
    client = new QueryClient({ defaultOptions: { queries: { retryDelay: 0 } } })
    return render(tree(path, windowActive))
}

const afterCloseAnimation = () => new Promise(resolve => setTimeout(resolve, 300))

function requests(pathname: string): URL[] {
    return fetchMock.mock.calls.map(([u]) => new URL(u as string)).filter(u => u.pathname === pathname)
}

beforeEach(() => {
    fetchMock.mockReset()
    vi.stubGlobal("fetch", fetchMock)
    // jsdom has no ResizeObserver; recharts' ResponsiveContainer needs one.
    vi.stubGlobal("ResizeObserver", class { observe() {} unobserve() {} disconnect() {} })
})
afterEach(() => {
    cleanup()
    vi.unstubAllGlobals()
})

describe("Usage page: data", () => {
    it("renders tiles, top realms and new packages", async () => {
        serve(OK)
        mount()
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
        expect(within(screen.getByTestId("usage-tile-txs")).getByText("980")).toBeInTheDocument()
        expect(within(screen.getByTestId("usage-tile-failure")).getByText("2.0%")).toBeInTheDocument()
        expect(within(screen.getByTestId("usage-tile-fees")).getByText("2.5 GNOT")).toBeInTheDocument()
        expect(within(screen.getByTestId("usage-tile-storage")).getByText("+2.0 KB")).toBeInTheDocument()
        expect(within(screen.getByTestId("usage-tile-realms")).getByText("12")).toBeInTheDocument()
        expect(screen.getByText("gno.land/r/demo/boards")).toBeInTheDocument()
        expect(await screen.findByTestId("usage-packages")).toHaveTextContent("gno.land/r/alice/poll")
        expect(screen.getByTestId("usage-packages")).toHaveTextContent("rejected")
        expect(screen.queryByTestId("usage-coverage")).not.toBeInTheDocument()
        for (const u of requests("/api/realms/summary")) expect(u.searchParams.get("chain")).toBe("gnoland-1")
    })

    it("changes the period and the sort through the URL", async () => {
        serve(OK)
        mount()
        await screen.findByTestId("usage-top-table")
        fireEvent.click(screen.getByRole("button", { name: "24h" }))
        await waitFor(() => expect(requests("/api/realms/summary").some(u => u.searchParams.get("period") === "24h")).toBe(true))
        expect(lastSearch).toContain("period=24h")
        await screen.findByTestId("usage-top-table")
        fireEvent.click(screen.getByRole("button", { name: "Gas" }))
        await waitFor(() => expect(requests("/api/realms/top").some(u => u.searchParams.get("sort") === "gas")).toBe(true))
        expect(lastSearch).toContain("sort=gas")
    })

    it("opens the realm drawer with totals, top functions and error kinds", async () => {
        serve(OK)
        mount()
        fireEvent.click(await screen.findByRole("button", { name: "gno.land/r/demo/boards" }))
        const drawer = await screen.findByTestId("usage-drawer")
        expect(await within(drawer).findByText("CreateThread")).toBeInTheDocument()
        expect(within(drawer).getByText("insufficient funds")).toBeInTheDocument()
        expect(lastSearch).toContain("realm=gno.land%2Fr%2Fdemo%2Fboards")
        expect(requests("/api/realms/realm")[0].searchParams.get("path")).toBe("gno.land/r/demo/boards")
    })

    it("says so when the drawer's error kinds have a shorter retention", async () => {
        serve({ ...OK, "/api/realms/realm": () => jsonResponse(detail({ top_error_kinds: { since: "2026-12-10T00:00:00Z", retention_limited: true, kinds: [] } })) })
        mount("/usage?realm=gno.land/r/demo/boards")
        expect(await screen.findByTestId("usage-errors-since")).toHaveTextContent("Dec 10, 2026")
        expect(screen.getByTestId("usage-errors-empty")).toHaveTextContent("No failed calls since Dec 10, 2026")
        expect(screen.queryByText("No failed calls in this period.")).not.toBeInTheDocument()
    })
})

describe("Usage page: no data on this network", () => {
    it("shows not available when the server rejects the chain (400), with one request only", async () => {
        serve({ ...OK, "/api/realms/summary": () => textResponse("invalid chain ID", 400) })
        mount()
        expect(await screen.findByTestId("usage-state-unavailable")).toHaveTextContent("not available on Gno.land Mainnet")
        expect(fetchMock).toHaveBeenCalledTimes(1)
        expect(screen.queryByRole("group", { name: "Period" })).not.toBeInTheDocument()
    })

    it("shows not available when coverage was never enabled", async () => {
        serve({ ...OK, "/api/realms/summary": () => jsonResponse(summary({ coverage: coverage({ enabled: false, first_enabled_at: null }) })) })
        mount()
        expect(await screen.findByTestId("usage-state-unavailable")).toBeInTheDocument()
        expect(requests("/api/realms/top")).toHaveLength(0)
    })
})

describe("Usage page: partial data", () => {
    it("shows 'data since' instead of bare zeros when counting began inside the window", async () => {
        const cov = coverage({ first_enabled_at: FIRST_ENABLED, starts_after_window: true, partial_days: ["2026-12-14"], pending_heights: 12 })
        serve({ ...OK, "/api/realms/summary": () => jsonResponse(summary({ coverage: cov, totals: totals({ fees_ugnot: 0 }) })) })
        mount()
        expect(await screen.findByTestId("usage-coverage-since")).toHaveTextContent("Data since Dec 14, 2026, 13:12 UTC")
        expect(screen.getByTestId("usage-coverage-partial")).toHaveTextContent("2026-12-14")
        expect(screen.getByTestId("usage-coverage-pending")).toBeInTheDocument()
        expect(screen.getByTestId("usage-tile-fees")).toHaveTextContent("since Dec 14, 2026, 13:12 UTC")
    })

    it("notes daily figures that miss the blocks stored since the last rollup", async () => {
        serve({ ...OK, "/api/realms/summary": () => jsonResponse(summary({ coverage: coverage({ daily_as_of: "2026-12-14T14:00:00Z" }) })) })
        mount()
        expect(await screen.findByTestId("usage-coverage-daily-as-of")).toHaveTextContent("Daily figures as of Dec 14, 2026, 14:00 UTC")
    })

    it("notes when counting stopped", async () => {
        const cov = coverage({ enabled: false, disabled_at: "2026-12-13T00:00:00Z", ends_before_window: true })
        serve({ ...OK, "/api/realms/summary": () => jsonResponse(summary({ coverage: cov })) })
        mount()
        expect(await screen.findByTestId("usage-coverage-disabled")).toHaveTextContent("Counting stopped on Dec 13, 2026")
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
    })

    it("labels estimated gas and a null failure rate", async () => {
        serve({
            ...OK,
            "/api/realms/summary": () => jsonResponse(summary({
                totals: totals({ gas_is_estimated: true, gas_estimated: 5000 }),
                transactions: { since: "2026-12-07T00:00:00Z", retention_limited: false, txs: 0, txs_failed: 0, tx_failure_rate: null },
            })),
        })
        mount()
        const gas = await screen.findByTestId("usage-tile-gas")
        expect(gas).toHaveTextContent("≈")
        expect(gas).toHaveTextContent("estimated")
        const failure = screen.getByTestId("usage-tile-failure")
        expect(failure).toHaveTextContent("—")
        expect(failure).toHaveTextContent("no transactions")
        expect(failure).not.toHaveTextContent("0%")
    })

    it("notes a transaction count limited by retention", async () => {
        serve({
            ...OK,
            "/api/realms/summary": () => jsonResponse(summary({
                transactions: { since: "2026-12-10T00:00:00Z", retention_limited: true, txs: 10, txs_failed: 0, tx_failure_rate: 0 },
            })),
        })
        mount()
        expect(await screen.findByTestId("usage-tile-txs")).toHaveTextContent("shorter retention")
    })
})

describe("Usage page: failures", () => {
    it("shows a retry state on 503 and recovers on retry", async () => {
        let fail = true
        serve({ ...OK, "/api/realms/summary": () => fail ? textResponse("Realm usage data temporarily unavailable", 503) : jsonResponse(summary()) })
        mount()
        const state = await screen.findByTestId("usage-state-busy")
        expect(state).toHaveTextContent("busy")
        fail = false
        fireEvent.click(within(state).getByRole("button", { name: "Retry" }))
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
    })

    it("shows a retry state on a network error", async () => {
        fetchMock.mockRejectedValue(new TypeError("Failed to fetch"))
        mount()
        const state = await screen.findByTestId("usage-state-network")
        expect(within(state).getByRole("button", { name: "Retry" })).toBeInTheDocument()
    })

    it("keeps the page when only the top realms fail", async () => {
        serve({ ...OK, "/api/realms/top": () => textResponse("busy", 503) })
        mount()
        const state = await screen.findByTestId("usage-state-busy")
        expect(state).toHaveTextContent("Top realms")
        expect(screen.getByTestId("usage-tiles")).toBeInTheDocument()
        expect(await screen.findByTestId("usage-packages")).toBeInTheDocument()
    })

    it("handles a 30d period refused for retention and offers 7 days", async () => {
        serve({
            ...OK,
            "/api/realms/summary": u => u.searchParams.get("period") === "30d"
                ? textResponse("period 30d is longer than the realm usage data retention (14 days)", 400)
                : jsonResponse(summary()),
        })
        mount("/usage?period=30d")
        const state = await screen.findByTestId("usage-state-retention")
        expect(within(state).queryByRole("button", { name: "Retry" })).not.toBeInTheDocument()
        fireEvent.click(within(state).getByRole("button", { name: "Show the last 7 days" }))
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
        expect(lastSearch).toContain("period=7d")
        expect(requests("/api/realms/summary").filter(u => u.searchParams.get("period") === "30d")).toHaveLength(1)
    })

    it("offers 24 hours when 7 days is refused for retention", async () => {
        serve({
            ...OK,
            "/api/realms/summary": u => u.searchParams.get("period") === "24h"
                ? jsonResponse(summary())
                : textResponse("period 7d is longer than the realm usage data retention (3 days)", 400),
        })
        mount("/usage?period=7d")
        const state = await screen.findByTestId("usage-state-retention")
        fireEvent.click(within(state).getByRole("button", { name: "Show the last 24 hours" }))
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
        expect(lastSearch).toContain("period=24h")
    })

    it("offers no shorter period when 24 hours is refused for retention", async () => {
        serve({ ...OK, "/api/realms/summary": () => textResponse("period 24h is longer than the realm usage data retention (0 days)", 400) })
        mount("/usage?period=24h")
        const state = await screen.findByTestId("usage-state-retention")
        expect(within(state).queryByRole("button")).not.toBeInTheDocument()
        expect(state).toHaveTextContent("No shorter period is available.")
    })

    it("shows a retry state for a malformed 200 instead of crashing", async () => {
        let body: unknown = {}
        serve({ ...OK, "/api/realms/summary": () => jsonResponse(body) })
        mount()
        const state = await screen.findByTestId("usage-state-invalid")
        expect(state).toHaveTextContent("unexpected answer")
        body = summary()
        fireEvent.click(within(state).getByRole("button", { name: "Retry" }))
        expect(await screen.findByTestId("usage-top-table")).toBeInTheDocument()
    })
})

describe("Usage page: realm drawer", () => {
    it("renders in a portal on the body, outside the animated page wrapper", async () => {
        serve(OK)
        const { container } = mount("/usage?realm=gno.land/r/demo/boards")
        const drawer = await screen.findByTestId("usage-drawer")
        expect(container.contains(drawer)).toBe(false)
        expect(drawer.closest(".animate-fade-in")).toBeNull()
        expect(document.body.contains(drawer)).toBe(true)
    })

    it("stays inside the Memba OS window page when there is one", async () => {
        serve(OK)
        const host = document.createElement("div")
        host.className = "os-classic"
        document.body.appendChild(host)
        const client = new QueryClient({ defaultOptions: { queries: { retryDelay: 0 } } })
        render(
            <MemoryRouter initialEntries={["/usage?realm=gno.land/r/demo/boards"]}>
                <QueryClientProvider client={client}><Usage /></QueryClientProvider>
            </MemoryRouter>,
            { container: host.appendChild(document.createElement("div")) },
        )
        const drawer = await screen.findByTestId("usage-drawer")
        expect(drawer.closest(".os-classic")).toBe(host)
        expect(drawer.closest(".animate-fade-in")).toBeNull()
        cleanup()
        host.remove()
    })

    it("closes on Escape in an active window and blocks the page as a modal", async () => {
        serve(OK)
        mount("/usage?realm=gno.land/r/demo/boards")
        const drawer = await screen.findByTestId("usage-drawer")
        expect(drawer).toHaveAttribute("aria-modal", "true")
        fireEvent.keyDown(document, { key: "Escape" })
        await waitFor(() => expect(screen.queryByTestId("usage-drawer")).not.toBeInTheDocument())
        expect(lastSearch).not.toContain("realm=")
    })

    it("ignores Escape and is not modal in a background Memba OS window", async () => {
        serve(OK)
        mount("/usage?realm=gno.land/r/demo/boards", false)
        const drawer = await screen.findByTestId("usage-drawer")
        expect(drawer).not.toHaveAttribute("aria-modal")
        fireEvent.keyDown(document, { key: "Escape" })
        await afterCloseAnimation()
        expect(screen.getByTestId("usage-drawer")).toBeInTheDocument()
        expect(lastSearch).toContain("realm=")
    })

    it("does not trap the focus in a background Memba OS window, and does once it is active", async () => {
        serve(OK)
        focusTrap.mockClear()
        const { rerender } = mount("/usage?realm=gno.land/r/demo/boards", false)
        await screen.findByTestId("usage-drawer")
        expect(focusTrap).toHaveBeenCalled()
        expect(focusTrap.mock.calls.every(([, active]) => active === false)).toBe(true)
        rerender(tree("/usage?realm=gno.land/r/demo/boards", true))
        expect(focusTrap.mock.lastCall?.[1]).toBe(true)
        // Once taken, the trap stays when the window goes to the background:
        // releasing it would move the focus back into this window and raise it.
        rerender(tree("/usage?realm=gno.land/r/demo/boards", false))
        expect(focusTrap.mock.lastCall?.[1]).toBe(true)
        // ...but does not give the focus back on unmount while in the background.
        expect(focusTrap.mock.lastCall?.[2]).toEqual({ restoreFocus: false })
        rerender(tree("/usage?realm=gno.land/r/demo/boards", true))
        expect(focusTrap.mock.lastCall?.[2]).toEqual({ restoreFocus: true })
    })

    it("stays open on the new realm when the route changes during the close animation", async () => {
        serve(OK)
        mount("/usage?realm=gno.land/r/demo/boards")
        await screen.findByTestId("usage-drawer")
        fireEvent.keyDown(document, { key: "Escape" })
        act(() => { void navigateTo("/usage?realm=gno.land/r/demo/users") })
        await afterCloseAnimation()
        const drawer = screen.getByTestId("usage-drawer")
        expect(drawer).toHaveClass("visible")
        expect(lastSearch).toContain("demo/users")
    })

    it("stays open when the route leaves and comes back to the closing realm", async () => {
        serve(OK)
        mount("/usage?realm=gno.land/r/demo/boards")
        await screen.findByTestId("usage-drawer")
        fireEvent.keyDown(document, { key: "Escape" })
        act(() => { void navigateTo("/usage?realm=gno.land/r/demo/users") })
        act(() => { void navigateTo("/usage?realm=gno.land/r/demo/boards") })
        await afterCloseAnimation()
        expect(screen.getByTestId("usage-drawer")).toHaveClass("visible")
        expect(lastSearch).toContain("demo/boards")
    })

    it("says a day is not rolled up yet instead of no activity", async () => {
        serve({ ...OK, "/api/realms/realm": () => jsonResponse(detail({ series: [], coverage: coverage({ unrolled_days: ["2026-12-14"] }) })) })
        mount("/usage?realm=gno.land/r/demo/boards")
        const pending = await screen.findByTestId("usage-series-pending")
        expect(pending).toHaveTextContent("2026-12-14")
        expect(screen.queryByText("No activity in this period.")).not.toBeInTheDocument()
    })
})
