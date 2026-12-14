import { useState, type ReactNode } from "react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { MonitoringValidatorData } from "../../../lib/gnomonitoring"
import type { NetworkStats, ValidatorInfo } from "../../../lib/validators"
import type { ValoperWithStatus } from "../../../lib/valopers"
import type { SelectionScoreEdition, SelectionScoreEntry } from "../../../lib/validatorSelectionScores"
import { classicForSection } from "../../page/classicRoute"
import { GNO_CHAIN_ID, GNO_RPC_URL } from "../../../lib/config"
import * as rpcFallback from "../../../lib/rpcFallback"
import { urlForWindow, type WindowSpec } from "../../shell/windows"
import ValidatorsWindow from "./native"

// The chain and monitoring readers are replaced at the module boundary; the
// roster assembly, the merges and the health engine under them are the real ones.
const read = vi.hoisted(() => ({
    snapshot: vi.fn(), validators: vi.fn(), stats: vi.fn(), monikers: vi.fn(), signatures: vi.fn(), monitoring: vi.fn(), valopers: vi.fn(),
    scoresRealm: vi.fn(), scores: vi.fn(), health: vi.fn(),
}))
vi.mock("../../../lib/validators", async (actual) => ({
    ...await actual<typeof import("../../../lib/validators")>(),
    getValidatorRpcSnapshot: read.snapshot, getValidators: read.validators, getNetworkStats: read.stats,
    fetchValoperMonikers: read.monikers, fetchLastBlockSignatures: read.signatures,
}))
vi.mock("../../../lib/gnomonitoring", async (actual) => ({
    ...await actual<typeof import("../../../lib/gnomonitoring")>(),
    fetchAllMonitoringData: read.monitoring,
}))
// Chain liveness (the age of the newest block on any node) comes from the shared health check.
vi.mock("../../../lib/networkStatus", async (actual) => ({
    ...await actual<typeof import("../../../lib/networkStatus")>(),
    checkNetworkHealth: read.health,
}))
vi.mock("../../../lib/valopers", async (actual) => ({
    ...await actual<typeof import("../../../lib/valopers")>(),
    fetchValopers: read.valopers,
}))
// The realm path per network and the scores read are replaced at the module boundary too.
vi.mock("../../../lib/config", async (actual) => ({
    ...await actual<typeof import("../../../lib/config")>(),
    validatorScoresRealmFor: read.scoresRealm,
}))
// The module's own query options call its reader directly, so the stand-in rides on them: real key and
// freshness, with the read and the realm path going through the doubles.
vi.mock("../../../lib/validatorSelectionScores", async (actual) => {
    const real = await actual<typeof import("../../../lib/validatorSelectionScores")>()
    return {
        ...real,
        fetchLatestSelectionScores: read.scores,
        selectionScoresQuery: (network: string) => ({
            ...real.selectionScoresQuery(network), queryFn: () => read.scores(read.scoresRealm(network) ?? ""),
        }),
    }
})

const address = (letter: string) => `g1${letter.repeat(38)}`
// Three validators whose rank, name, uptime and health each order them differently.
const BASALT = address("a") // rank 1, monitored, signs every block: healthy
const ALDER = address("c") // rank 2, monitored at 100% uptime, signed nothing in the window: down
const NAMELESS = address("e") // rank 3, no moniker, not monitored, missed the latest block: degraded
const BASALT_CELL = "Basalt g1aaaa…aaaaaa"
const ALDER_CELL = "Alder g1cccc…cccccc"
const NAMELESS_CELL = "g1eeee…eeeeee"

function validator(gnoAddr: string, rank: number, votingPower: number): ValidatorInfo {
    return {
        address: gnoAddr, gnoAddr, moniker: "", pubkey: "", pubkeyType: "", votingPower, powerPercent: votingPower, rank, active: true,
        proposerPriority: 0, participationRate: null, uptimePercent: null, profileUrl: "", lastBlockSignatures: [], startTime: "",
        healthStatus: "unknown", healthMeta: null, missedBlocks: null, incidents: [], operationTime: null, txContrib: null, lastIncidentDate: null,
    } as ValidatorInfo
}
const monitored = (addr: string, participationRate: number | null, uptime: number): [string, MonitoringValidatorData] =>
    [addr, { addr, moniker: "", participationRate, uptime, firstSeen: null, missedBlocks: 0, incidents: [], operationTime: null, lastDownDate: null, txContrib: null }]
const operator = (moniker: string, letter: string, signingAddress: string, serverType: string): ValoperWithStatus =>
    ({ moniker, description: "", operatorAddress: address(letter), signingAddress, signingPubKey: "", serverType, status: "candidate" })

const STATS: NetworkStats = { blockHeight: 451780, avgBlockTime: 5.2, totalValidators: 3, totalVotingPower: 100, chainId: "gnoland-1", catchingUp: false, latestBlockTime: "" }
const SNAPSHOT = { url: "https://rpc.example", chainId: "gnoland-1", height: 451780, blockHash: "hash", status: {} }
const session = { status: "guest", address: "", network: { key: "mainnet", chainId: "gnoland-1" }, openConnect: vi.fn() } as never
const allSigned = new Array<boolean>(20).fill(true)

/** `opened`: the address was replaced. `pushed`: a history entry was added. */
const opened = vi.fn<(spec: WindowSpec) => void>()
const pushed = vi.fn<(spec: WindowSpec) => void>()
let client: QueryClient

/** Stands in for the window frame: `open` and `push` retarget the window, which hands the new section and query back. */
function Frame({ section, query, active = true }: { section: string | null; query?: string; active?: boolean }) {
    const [target, setTarget] = useState({ section, query })
    const retarget = (record: (spec: WindowSpec) => void) => (spec: WindowSpec) => {
        record(spec)
        // Another app's address opens that app's own window, not this one.
        if (spec.target?.kind === "app" && spec.target.app === "validators") setTarget({ section: spec.target.section, query: spec.target.query })
    }
    return <ValidatorsWindow section={target.section} query={target.query} session={session} active={active}
        open={retarget(opened)} push={retarget(pushed)}
        openApp={vi.fn()} close={vi.fn()} toast={vi.fn()} fallback={<p>classic page</p>} />
}

// No router around it: a native view that read one would throw here.
function show(section: string | null = null, query?: string, active = true) {
    const wrapper = ({ children }: { children: ReactNode }) => <QueryClientProvider client={client}>{children}</QueryClientProvider>
    return render(<Frame section={section} query={query} active={active} />, { wrapper })
}

const lastTarget = () => opened.mock.calls.at(-1)![0].target
const lastPushed = () => pushed.mock.calls.at(-1)![0].target
/** One column of every body row, top to bottom (the Validator or Hosting column by default). */
const column = (index = 1) => screen.getAllByRole("row").slice(1).map((row) => within(row).getAllByRole("cell")[index].textContent)
const rowOf = (openLabel: string) => screen.getByRole("button", { name: openLabel }).closest("tr")!
const cells = (openLabel: string) => within(rowOf(openLabel)).getAllByRole("cell").map((cell) => cell.textContent)
const stat = (label: string) => screen.getByText(label, { selector: ".os-stat-l" }).parentElement!
const healthChips = () => within(screen.getByRole("group", { name: "Filter by health" }))

beforeEach(() => {
    vi.clearAllMocks()
    client = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    read.snapshot.mockResolvedValue(SNAPSHOT)
    read.validators.mockResolvedValue([validator(BASALT, 1, 50), validator(ALDER, 2, 30), validator(NAMELESS, 3, 20)])
    read.stats.mockResolvedValue(STATS)
    read.monikers.mockResolvedValue(new Map([[BASALT, "Basalt"], [ALDER, "Alder"]]))
    // Alder is absent: a validator that signed nothing leaves no address in the block data.
    read.signatures.mockResolvedValue(new Map([[BASALT, allSigned], [NAMELESS, [false, ...allSigned.slice(1)]]]))
    read.monitoring.mockResolvedValue(new Map([monitored(BASALT, 99.5, 99.2), monitored(ALDER, 97, 100)]))
    read.valopers.mockResolvedValue([])
    // No realm on this network unless a test says so: the lists stay as they were.
    read.scoresRealm.mockReturnValue(null)
    read.scores.mockResolvedValue(null)
    read.health.mockResolvedValue({ health: "healthy", chainId: "gnoland-1", latestBlockTime: new Date(0), blockAge: 4 })
})
afterEach(() => { vi.useRealTimers() })

describe("Validators window · which sections it takes", () => {
    it.each(["hacker", BASALT, `valoper/${BASALT}`, "no/such/page"])("leaves %s to what the window showed before, and reads nothing", (section) => {
        show(section)
        expect(screen.getByText("classic page")).toBeInTheDocument()
        expect(screen.queryByRole("heading", { name: "Validators" })).toBeNull()
        expect(read.snapshot).not.toHaveBeenCalled()
    })

    it("leaves the Network view of the home section to the classic page, and reads nothing", () => {
        show(null, "tab=network")
        expect(screen.getByText("classic page")).toBeInTheDocument()
        expect(screen.queryByRole("heading", { name: "Validators" })).toBeNull()
        expect(read.snapshot).not.toHaveBeenCalled()
    })

    it.each([null, "validators"])("takes the home section (%s)", async (section) => {
        show(section)
        expect(screen.getByRole("heading", { level: 1, name: "Validators" })).toHaveAttribute("tabindex", "-1")
        expect(screen.getByRole("status")).toHaveTextContent("Reading the validator set…")
        expect(screen.queryByText("classic page")).toBeNull()
        expect(await screen.findByRole("table")).toBeInTheDocument()
        expect(screen.queryByRole("status")).toBeNull()
    })
})

describe("Validators window · the active set", () => {
    it("lists every validator with its power, monitoring figures and health", async () => {
        show()
        await screen.findByRole("table")
        expect(column()).toEqual([BASALT_CELL, ALDER_CELL, NAMELESS_CELL])
        expect(cells("Open validator Basalt, g1aaaa…aaaaaa")).toEqual(["1", BASALT_CELL, "50", "50.0%", "99.5%", "99.2%", "Healthy"])
        // Signing nothing in the window outranks a perfect long-window uptime, and the row says why.
        expect(cells("Open validator Alder, g1cccc…cccccc")).toEqual(["2", ALDER_CELL, "30", "30.0%", "97%", "100%", "Down20 consecutive blocks missed"])
        expect(read.valopers).not.toHaveBeenCalled()
    })

    it("shows a validator nobody monitors with dashes that say so, never a zero", async () => {
        show()
        await screen.findByRole("table")
        const row = rowOf(`Open validator ${NAMELESS_CELL}`)
        expect(within(row).getAllByText("No monitoring data")).toHaveLength(2)
        expect(cells(`Open validator ${NAMELESS_CELL}`)).toEqual(["3", NAMELESS_CELL, "20", "20.0%", "—No monitoring data", "—No monitoring data", "Degraded1 recent block missed"])
        expect(screen.queryByRole("note")).toBeNull()
    })

    it("summarises the network from what was read", async () => {
        show()
        await screen.findByRole("table")
        expect(stat("Block height")).toHaveTextContent(`${(451780).toLocaleString()}The RPC node reports it is in sync`)
        expect(stat("Average block time")).toHaveTextContent("5.2sOver the last 10 blocks")
        expect(stat("Active validators")).toHaveTextContent("3100 total voting power")
        expect(stat("Healthy")).toHaveTextContent("1 of 31 degraded · 1 down · 0 unknown")
        expect(stat("Average uptime")).toHaveTextContent("99.6%Validators with monitoring data")
    })

    it("leaves a figure out when it was not read, and says when the node is catching up", async () => {
        read.stats.mockResolvedValue({ ...STATS, avgBlockTime: 0, catchingUp: true })
        show()
        await screen.findByRole("table")
        expect(screen.queryByText("Average block time")).toBeNull()
        expect(stat("Block height")).toHaveTextContent("The RPC node is still catching up")
    })

    // gnoland-1, 2026-11-18: at the v1.8.0 halt every node reported itself in sync, and
    // every validator had signed every block up to it, so the page read as healthy.
    it("says the chain looks halted when no node has a recent block, though the node reports itself in sync", async () => {
        read.health.mockResolvedValue({ health: "halted", chainId: "gnoland-1", latestBlockTime: new Date(0), blockAge: 420 })
        show()
        await screen.findByRole("table")
        expect(await screen.findByText(/the chain looks halted\. Health below/)).toHaveTextContent("The newest block on any RPC node is from 7m ago")
        expect(stat("Block height")).toHaveTextContent("Last block 7m ago: the chain looks halted")
    })

    it.each(["healthy", "slow", "unreachable"])("shows no halt while the chain reads as %s", async (health) => {
        read.health.mockResolvedValue({ health, chainId: "gnoland-1", latestBlockTime: new Date(0), blockAge: 30 })
        show()
        await screen.findByRole("table")
        await waitFor(() => expect(read.health).toHaveBeenCalled())
        expect(screen.queryByText(/looks halted/)).toBeNull()
        expect(stat("Block height")).toHaveTextContent("The RPC node reports it is in sync")
    })

    it.each(["frozen", "fast-clock", "fast-clock-one-block-ahead"])("shows no halt when one RPC is %s and another follows the chain", async (problem) => {
        const { checkNetworkHealth } = await vi.importActual<typeof import("../../../lib/networkStatus")>("../../../lib/networkStatus")
        const fallback = "https://fallback.test"
        const fastClockAhead = problem === "fast-clock-one-block-ahead"
        const order = vi.spyOn(rpcFallback, "getRpcUrlsInOrder").mockReturnValue([GNO_RPC_URL, fallback])
        vi.stubGlobal("fetch", vi.fn(async (input: RequestInfo | URL) => {
            const primary = String(input) === `${GNO_RPC_URL}/status`
            return new Response(JSON.stringify({ result: {
                node_info: { network: GNO_CHAIN_ID },
                sync_info: {
                    latest_block_height: primary && problem === "frozen" ? "451000" : primary && fastClockAhead ? "451781" : "451780",
                    latest_block_time: primary && problem === "frozen" ? "2026-11-18T13:16:54Z" : !primary && fastClockAhead ? "2026-11-18T13:39:54Z" : "2026-11-18T13:39:57Z",
                },
            } }), { headers: { Date: primary && problem !== "frozen" ? "Wed, 18 Nov 2026 13:50:00 GMT" : "Wed, 18 Nov 2026 13:40:00 GMT" } })
        }))
        read.health.mockImplementation(checkNetworkHealth)
        try {
            show()
            await screen.findByRole("table")
            await waitFor(() => expect(client.getQueryData(["home", "chain-health", GNO_RPC_URL])).toMatchObject({ health: "healthy", blockAge: fastClockAhead ? 6 : 3 }))
            expect(screen.queryByText(/looks halted/)).toBeNull()
            expect(stat("Block height")).toHaveTextContent("The RPC node reports it is in sync")
        } finally {
            order.mockRestore()
            vi.unstubAllGlobals()
        }
    })

    it("sorts by a column header, ascending then descending, and says so", async () => {
        show()
        await screen.findByRole("table")
        const power = screen.getByRole("button", { name: "Voting power" })
        fireEvent.click(power)
        expect(column()).toEqual([NAMELESS_CELL, ALDER_CELL, BASALT_CELL])
        expect(power.closest("th")).toHaveAttribute("aria-sort", "ascending")
        fireEvent.click(power)
        expect(column()).toEqual([BASALT_CELL, ALDER_CELL, NAMELESS_CELL])
        expect(power.closest("th")).toHaveAttribute("aria-sort", "descending")
        // Health sorts worst first; a missing uptime sorts below every reported one; names sort as shown.
        fireEvent.click(screen.getByRole("button", { name: "Health" }))
        expect(column()).toEqual([ALDER_CELL, NAMELESS_CELL, BASALT_CELL])
        expect(power.closest("th")).not.toHaveAttribute("aria-sort")
        fireEvent.click(screen.getByRole("button", { name: "Uptime" }))
        expect(column()).toEqual([NAMELESS_CELL, BASALT_CELL, ALDER_CELL])
        fireEvent.click(screen.getByRole("button", { name: "Validator" }))
        expect(column()).toEqual([ALDER_CELL, BASALT_CELL, NAMELESS_CELL])
    })

    it("searches by name or address and keeps the search in the window's address", async () => {
        show()
        await screen.findByRole("table")
        const search = screen.getByRole("searchbox", { name: "Search validators" })
        fireEvent.change(search, { target: { value: "ALD" } })
        expect(column()).toEqual([ALDER_CELL])
        expect(lastTarget()).toEqual({ kind: "app", app: "validators", section: null, query: "q=ALD" })
        fireEvent.change(search, { target: { value: "eeee" } })
        expect(column()).toEqual([NAMELESS_CELL])
        fireEvent.change(search, { target: { value: "nobody" } })
        expect(screen.queryByRole("table")).toBeNull()
        expect(screen.getByText("No validator matches this search and filter.")).toBeInTheDocument()
        fireEvent.click(screen.getByRole("button", { name: "Clear filters" }))
        expect(search).toHaveValue("")
        // The button left with the empty list: focus is on the search it cleared, not lost.
        expect(search).toHaveFocus()
        expect(column()).toHaveLength(3)
        expect(lastTarget()).toEqual({ kind: "app", app: "validators", section: null, query: "" })
        // A search refines the page it is on: no history entry.
        expect(pushed).not.toHaveBeenCalled()
    })

    it("filters by health, with a count on every chip", async () => {
        show()
        await screen.findByRole("table")
        expect(healthChips().getAllByRole("button").map((chip) => chip.textContent)).toEqual(["All 3", "Healthy 1", "Degraded 1", "Down 1", "Unknown 0"])
        fireEvent.click(healthChips().getByRole("button", { name: "Down 1" }))
        expect(column()).toEqual([ALDER_CELL])
        expect(healthChips().getByRole("button", { name: "Down 1" })).toHaveAttribute("aria-pressed", "true")
        expect(lastTarget()).toEqual({ kind: "app", app: "validators", section: null, query: "health=down" })
    })

    it("restores the search and the filter from the window's address", async () => {
        show(null, "q=a&health=healthy")
        await screen.findByRole("table")
        expect(screen.getByRole("searchbox")).toHaveValue("a")
        expect(healthChips().getByRole("button", { name: "Healthy 1" })).toHaveAttribute("aria-pressed", "true")
        // "a" also matches Alder, which the filter then leaves out.
        expect(column()).toEqual([BASALT_CELL])
    })

    it("treats a health value it does not know as no filter", async () => {
        show(null, "health=perfect")
        await screen.findByRole("table")
        expect(column()).toHaveLength(3)
        expect(healthChips().getByRole("button", { name: "All 3" })).toHaveAttribute("aria-pressed", "true")
    })

    it("opens a validator's page in the same window as a history entry, carrying the view for the way back", async () => {
        show(null, "q=basalt")
        fireEvent.click(await screen.findByRole("button", { name: "Open validator Basalt, g1aaaa…aaaaaa" }))
        expect(opened).not.toHaveBeenCalled()
        const spec = pushed.mock.calls.at(-1)![0]
        expect(spec.key).toBe("app:validators")
        expect(spec.target).toEqual({ kind: "app", app: "validators", section: BASALT, query: "from=q%3Dbasalt" })
        expect(urlForWindow(spec)).toBe(`/os/validators/${BASALT}?from=q%3Dbasalt`)
        expect(classicForSection("validators", BASALT)).toBe(`validators/${BASALT}`)
        // The window now shows what it showed before this view existed: the classic validator page.
        expect(screen.getByText("classic page")).toBeInTheDocument()
    })

    it("opens a validator under a clean address when there is no view to carry", async () => {
        show()
        fireEvent.click(await screen.findByRole("button", { name: `Open validator ${NAMELESS_CELL}` }))
        expect(lastPushed()).toEqual({ kind: "app", app: "validators", section: NAMELESS, query: "" })
    })

    it("Alerts opens Settings → Notifications, where validator alerts live", () => {
        show()
        fireEvent.click(screen.getByRole("button", { name: "Alerts" }))
        expect(lastTarget()).toEqual({ kind: "app", app: "settings", section: "notifications" })
        expect(pushed).not.toHaveBeenCalled()
    })

    it("an address from before alerts moved (/os/validators/alerts) puts this window back on its home, then opens alerts in Settings", async () => {
        show("alerts")
        expect(opened.mock.calls.map(([spec]) => spec.target)).toEqual([
            { kind: "app", app: "validators", section: null },
            { kind: "app", app: "settings", section: "notifications" },
        ])
        expect(await screen.findByRole("heading", { name: "Validators" })).toBeInTheDocument()
    })

    it.each([["Hacker mode", "hacker", "validators/hacker"]])("%s opens its classic page in this window, as a history entry", (label, section, page) => {
        show()
        fireEvent.click(screen.getByRole("button", { name: label }))
        expect(lastPushed()).toEqual({ kind: "app", app: "validators", section, query: "" })
        expect(opened).not.toHaveBeenCalled()
        expect(classicForSection("validators", section)).toBe(page)
        expect(screen.getByText("classic page")).toBeInTheDocument()
    })

    it("Network opens the classic page's Network view in this window, as a history entry", () => {
        show(null, "q=basalt")
        fireEvent.click(screen.getByRole("button", { name: "Network" }))
        const spec = pushed.mock.calls.at(-1)![0]
        expect(spec.target).toEqual({ kind: "app", app: "validators", section: null, query: "tab=network" })
        expect(urlForWindow(spec)).toBe("/os/validators?tab=network")
        expect(opened).not.toHaveBeenCalled()
        expect(screen.getByText("classic page")).toBeInTheDocument()
    })
})

describe("Validators window · when a source is missing", () => {
    it("says the RPC could not be read, shows no figure at all, and recovers on Retry", async () => {
        read.snapshot.mockRejectedValueOnce(new Error("Failed to fetch"))
        show()
        expect(await screen.findByRole("alert")).toHaveTextContent("The validator set could not be read from the gnoland-1 RPC.")
        expect(screen.queryByRole("table")).toBeNull()
        expect(screen.queryByText("Block height")).toBeNull()
        expect(screen.queryByText(/healthy/i)).toBeNull()
        expect(screen.queryByRole("group")).toBeNull()
        fireEvent.click(screen.getByRole("button", { name: "Retry" }))
        expect(await screen.findByRole("button", { name: "Open validator Basalt, g1aaaa…aaaaaa" })).toBeInTheDocument()
        expect(screen.queryByRole("alert")).toBeNull()
    })

    it("still lists the set without monitoring: dashes instead of figures, and health from signatures alone", async () => {
        read.monitoring.mockResolvedValue(new Map())
        show()
        await screen.findByRole("table")
        expect(screen.getByRole("note")).toHaveTextContent("No monitoring data could be read.")
        expect(screen.getAllByText("No monitoring data")).toHaveLength(6)
        expect(cells("Open validator Alder, g1cccc…cccccc")).toEqual(["2", ALDER_CELL, "30", "30.0%", "—No monitoring data", "—No monitoring data", "Down20 consecutive blocks missed"])
        expect(cells("Open validator Basalt, g1aaaa…aaaaaa").at(-1)).toBe("Healthy")
        expect(screen.queryByText("Average uptime")).toBeNull()
    })

    it("shows a participation figure the monitoring service did not give as missing, and says so", async () => {
        read.monitoring.mockResolvedValue(new Map([monitored(BASALT, null, 99.2), monitored(ALDER, null, 100)]))
        show()
        await screen.findByRole("table")
        expect(cells("Open validator Basalt, g1aaaa…aaaaaa")[4]).toBe("—No monitoring data")
        expect(cells("Open validator Basalt, g1aaaa…aaaaaa")[5]).toBe("99.2%")
        expect(screen.getByRole("note")).toHaveTextContent("Participation could not be read from the monitoring service.")
    })

    it("says when recent block signatures could not be read and health rests on monitoring alone", async () => {
        read.signatures.mockResolvedValue(new Map())
        show()
        await screen.findByRole("table")
        expect(screen.getByRole("note")).toHaveTextContent("Recent block signatures could not be read: health relies on monitoring data alone.")
    })

    it("reports unknown health, never healthy, when neither monitoring nor signatures could be read", async () => {
        read.monitoring.mockResolvedValue(new Map())
        read.signatures.mockResolvedValue(new Map())
        show()
        await screen.findByRole("table")
        expect(stat("Healthy")).toHaveTextContent("0 of 30 degraded · 0 down · 3 unknown")
        expect(cells("Open validator Basalt, g1aaaa…aaaaaa").at(-1)).toBe("UnknownNo monitoring data available")
    })

    it("keeps the last set on screen and says it is not live when a refresh fails", async () => {
        show()
        await screen.findByRole("table")
        read.snapshot.mockRejectedValue(new Error("Failed to fetch"))
        await act(() => client.refetchQueries())
        expect(await screen.findByRole("alert")).toHaveTextContent(/^The last refresh failed\. This is the validator set as read at .+: heights and health are not live\.Retry$/)
        expect(column()).toHaveLength(3)
    })

    it("says so when the RPC returns an empty set, with no table and no filters", async () => {
        read.validators.mockResolvedValue([])
        read.stats.mockResolvedValue({ ...STATS, totalValidators: 0, totalVotingPower: 0 })
        show()
        expect(await screen.findByText("The gnoland-1 RPC returned an empty validator set.")).toBeInTheDocument()
        expect(screen.queryByRole("table")).toBeNull()
        expect(screen.queryByRole("searchbox")).toBeNull()
    })

    it("reads the set again every 30 seconds", async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true })
        show()
        await screen.findByRole("table")
        expect(read.snapshot).toHaveBeenCalledTimes(1)
        await act(() => vi.advanceTimersByTimeAsync(20_000))
        expect(read.snapshot).toHaveBeenCalledTimes(1)
        await act(() => vi.advanceTimersByTimeAsync(11_000))
        expect(read.snapshot).toHaveBeenCalledTimes(2)
    })

    it("does not retry a failed read behind another window", async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true })
        read.snapshot.mockRejectedValue(new Error("Failed to fetch"))
        show(null, undefined, false)
        expect(await screen.findByRole("alert")).toHaveTextContent("The validator set could not be read")
        await act(() => vi.advanceTimersByTimeAsync(95_000))
        expect(read.snapshot).toHaveBeenCalledTimes(1)
    })

    it("reads again when brought forward after a read that failed behind another window", async () => {
        read.snapshot.mockRejectedValueOnce(new Error("Failed to fetch"))
        const view = show(null, undefined, false)
        expect(await screen.findByRole("alert")).toHaveTextContent("could not be read")
        expect(read.snapshot).toHaveBeenCalledTimes(1)
        view.rerender(<Frame section={null} active />)
        expect(await screen.findByRole("table")).toBeInTheDocument()
        expect(read.snapshot).toHaveBeenCalledTimes(2)
    })

    it("reads once behind another window without polling, and again when brought forward", async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true })
        const view = show(null, undefined, false)
        await screen.findByRole("table")
        expect(read.snapshot).toHaveBeenCalledTimes(1)
        await act(() => vi.advanceTimersByTimeAsync(95_000))
        expect(read.snapshot).toHaveBeenCalledTimes(1)
        view.rerender(<Frame section={null} active />)
        await act(() => vi.advanceTimersByTimeAsync(0))
        expect(read.snapshot).toHaveBeenCalledTimes(2)
        await act(() => vi.advanceTimersByTimeAsync(31_000))
        expect(read.snapshot).toHaveBeenCalledTimes(3)
    })
})

describe("Validators window · candidates", () => {
    const ZED = operator("Zed Ops", "z", address("y"), "data-center")
    beforeEach(() => {
        read.valopers.mockResolvedValue([
            ZED,
            operator("Basalt Ops", "n", BASALT, "cloud"),
            operator("Acme", "m", "", ""),
            // A hosting word named like an Object.prototype key is shown as written.
            operator("Bravo", "p", address("q"), "constructor"),
        ])
    })

    it("switches list through the window's address", async () => {
        show()
        await screen.findByRole("table")
        const lists = within(screen.getByRole("group", { name: "Validator lists" }))
        expect(lists.getByRole("button", { name: "Active set" })).toHaveAttribute("aria-pressed", "true")
        fireEvent.click(lists.getByRole("button", { name: "Candidates" }))
        expect(lastTarget()).toEqual({ kind: "app", app: "validators", section: null, query: "tab=candidates" })
        expect(pushed).not.toHaveBeenCalled()
        expect(await screen.findByRole("button", { name: "Open operator Zed Ops" })).toBeInTheDocument()
        expect(lists.getByRole("button", { name: "Candidates" })).toHaveAttribute("aria-pressed", "true")
        expect(screen.queryByRole("searchbox")).toBeNull()
    })

    it("lists the registered operators outside the consensus set, read at the roster's node and height", async () => {
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        // Basalt Ops signs with a key in the set: it is a validator, not a candidate.
        expect(column(0)).toEqual(["Acme", "Bravo", "Zed Ops"])
        expect(column(1)).toEqual(["—Not stated", "constructor", "Data center"])
        expect(cells("Open operator Zed Ops")).toEqual(["Zed Ops", "Data center", ZED.operatorAddress])
        const [, activeSigning, snapshot] = read.valopers.mock.calls[0]
        expect([...activeSigning]).toEqual([BASALT, ALDER, NAMELESS])
        expect(snapshot).toBe(SNAPSHOT)
    })

    it("opens an operator's page with the way back to this list", async () => {
        show(null, "tab=candidates")
        fireEvent.click(await screen.findByRole("button", { name: "Open operator Zed Ops" }))
        expect(lastPushed()).toEqual({ kind: "app", app: "validators", section: ZED.operatorAddress, query: "from=tab%3Dcandidates" })
    })

    it("reads the registry again every five minutes in front, and not at all behind another window", async () => {
        vi.useFakeTimers({ shouldAdvanceTime: true })
        const view = show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        expect(read.valopers).toHaveBeenCalledTimes(1)
        await act(() => vi.advanceTimersByTimeAsync(301_000))
        expect(read.valopers).toHaveBeenCalledTimes(2)
        view.rerender(<Frame section={null} query="tab=candidates" active={false} />)
        await act(() => vi.advanceTimersByTimeAsync(601_000))
        expect(read.valopers).toHaveBeenCalledTimes(2)
    })

    it("says the registry could not be read, keeping the network summary", async () => {
        read.valopers.mockRejectedValue(new Error("Valoper RPC HTTP 502"))
        show(null, "tab=candidates")
        expect(await screen.findByRole("alert")).toHaveTextContent("The operator registry could not be read.")
        expect(stat("Block height")).toBeInTheDocument()
        expect(screen.queryByRole("table")).toBeNull()
    })

    it("keeps the last list and says it may be out of date when a later read of the registry fails", async () => {
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        read.valopers.mockRejectedValue(new Error("Valoper RPC HTTP 502"))
        await act(() => client.refetchQueries())
        expect(await screen.findByRole("alert")).toHaveTextContent("The last read of the operator registry failed: this list may be out of date.")
        expect(column(0)).toEqual(["Acme", "Bravo", "Zed Ops"])
    })

    it("says so when no operator is outside the set", async () => {
        read.valopers.mockResolvedValue([operator("Basalt Ops", "n", BASALT, "cloud")])
        show(null, "tab=candidates")
        expect(await screen.findByText("No registered operator is outside the consensus set.")).toBeInTheDocument()
        expect(screen.queryByRole("table")).toBeNull()
    })
})

describe("Validators window · candidates · selection scores", () => {
    const REALM = "gno.land/r/samcrew/validator_scores"
    const ZED = address("z")
    const ACME = address("m")
    const BRAVO = address("p")
    const BASALT_OPS = address("n")
    /** An edition from [operator, total in hundredths, rank] rows. */
    const edition = (rows: Array<[string, number, number]>): SelectionScoreEdition => ({
        number: 1, computedAt: "2026-10-13T09:00:00Z", scorecardSHA256: "ab".repeat(32), arenas: ["challenge", "firedrill"],
        candidates: new Map(rows.map(([operator, total, rank]): [string, SelectionScoreEntry] =>
            [operator, { operator, moniker: "", total, rank, github: 0, arenaScores: [total, total] }])),
    })
    const headers = () => screen.getAllByRole("columnheader").map((th) => th.textContent)

    beforeEach(() => {
        read.valopers.mockResolvedValue([
            operator("Zed Ops", "z", address("y"), "data-center"),
            operator("Basalt Ops", "n", BASALT, "cloud"),
            operator("Acme", "m", "", ""),
            operator("Bravo", "p", address("q"), "constructor"),
        ])
        read.scoresRealm.mockReturnValue(REALM)
    })

    it("adds Score and Rank columns, the total with one decimal and the rank as a plain integer, and opens sorted by score, then by name", async () => {
        read.scores.mockResolvedValue(edition([[ZED, 8743, 3], [BRAVO, 9120, 1], [ACME, 8743, 2], [BASALT_OPS, 9900, 1]]))
        show(null, "tab=candidates")
        expect(await screen.findByRole("button", { name: "Score" })).toBeInTheDocument()
        expect(headers()).toEqual(["Operator", "Score", "Rank", "Hosting", "Operator address"])
        // Equal totals fall back to the name; Basalt Ops validates, so it is not a candidate here.
        expect(column(0)).toEqual(["Bravo", "Acme", "Zed Ops"])
        expect(column(1)).toEqual(["91.2", "87.4", "87.4"])
        expect(column(2)).toEqual(["1", "2", "3"])
        expect(read.scoresRealm).toHaveBeenCalledWith("mainnet")
        expect(read.scores).toHaveBeenCalledWith(REALM)
        expect(screen.getByText(/edition 1, 13 Oct 2026/)).toBeInTheDocument()
        expect(screen.getByText("Selection score").tagName).toBe("STRONG")
        expect(screen.getByRole("table").closest(".os-validators-candidates")?.previousElementSibling?.textContent).toBe(
            "Selection score: global score over the testnet challenges (edition 1, 13 Oct 2026). Rank among all scored candidates. A dash: no published score.")
        expect(screen.getByRole("table").closest(".os-validators-candidates")).toHaveAttribute("data-scored")
    })

    it("shows a dash that says so for an operator with no published score, never a zero, and lists it last", async () => {
        read.scores.mockResolvedValue(edition([[ZED, 8743, 3], [BRAVO, 0, 9]]))
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Score" })
        expect(column(0)).toEqual(["Zed Ops", "Bravo", "Acme"])
        expect(cells("Open operator Acme")).toEqual(["Acme", "—No selection score", "—No selection rank", "—Not stated", ACME])
        // A published total of zero is a score, and is shown as one.
        expect(cells("Open operator Bravo").slice(1, 3)).toEqual(["0.0", "9"])
    })

    it("sorts by the Score header, a missing score below every real one", async () => {
        read.scores.mockResolvedValue(edition([[ZED, 8743, 3], [BRAVO, 9120, 1]]))
        show(null, "tab=candidates")
        const header = await screen.findByRole("button", { name: "Score" })
        fireEvent.click(header)
        expect(column(0)).toEqual(["Acme", "Zed Ops", "Bravo"])
        expect(header.closest("th")).toHaveAttribute("aria-sort", "ascending")
        fireEvent.click(header)
        expect(column(0)).toEqual(["Bravo", "Zed Ops", "Acme"])
        expect(header.closest("th")).toHaveAttribute("aria-sort", "descending")
    })

    it("sorts by the Rank header, best rank first, an operator with no rank after every ranked one", async () => {
        read.scores.mockResolvedValue(edition([[ZED, 8743, 3], [BRAVO, 9120, 1]]))
        show(null, "tab=candidates")
        const header = await screen.findByRole("button", { name: "Rank" })
        fireEvent.click(header)
        expect(column(0)).toEqual(["Bravo", "Zed Ops", "Acme"])
        expect(header.closest("th")).toHaveAttribute("aria-sort", "ascending")
        fireEvent.click(header)
        expect(column(0)).toEqual(["Acme", "Zed Ops", "Bravo"])
        expect(header.closest("th")).toHaveAttribute("aria-sort", "descending")
    })

    it("lists the candidates while the scores are still being read, and adds the column when they arrive", async () => {
        let arrive: (value: SelectionScoreEdition | null) => void = () => undefined
        read.scores.mockReturnValue(new Promise<SelectionScoreEdition | null>((resolve) => { arrive = resolve }))
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        expect(screen.queryByRole("button", { name: "Score" })).toBeNull()
        expect(screen.queryByRole("alert")).toBeNull()
        expect(column(0)).toEqual(["Acme", "Bravo", "Zed Ops"])
        await act(async () => arrive(edition([[ZED, 8743, 3]])))
        expect(await screen.findByRole("button", { name: "Score" })).toBeInTheDocument()
        expect(column(0)).toEqual(["Zed Ops", "Acme", "Bravo"])
    })

    it("orders every candidate before paging: the best scores on page 1, operators without a score after them", async () => {
        const many: ValoperWithStatus[] = Array.from({ length: 30 }, (_, i) => ({
            moniker: `Op ${String(i).padStart(2, "0")}`, description: "", operatorAddress: `g1${String(i).padStart(38, "0")}`,
            signingAddress: "", signingPubKey: "", serverType: "", status: "candidate",
        }))
        read.valopers.mockResolvedValue(many)
        // Op 10 to Op 29 have a score that grows with the number; Op 00 to Op 09 have none.
        read.scores.mockResolvedValue(edition(many.slice(10).map((o, i): [string, number, number] => [o.operatorAddress, 1000 + i * 10, 20 - i])))
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Score" })
        const name = (i: number) => `Op ${String(i).padStart(2, "0")}`
        expect(column(0)).toEqual([...Array.from({ length: 20 }, (_, k) => name(29 - k)), ...[0, 1, 2, 3, 4].map(name)])
        fireEvent.click(screen.getByRole("button", { name: "Next" }))
        expect(column(0)).toEqual([5, 6, 7, 8, 9].map(name))
    })

    it("keeps the list without a Score column when no edition can be read", async () => {
        read.scores.mockResolvedValue(null)
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        // Wait until the read has settled and rendered, so the absence below is not checked too early.
        await waitFor(() => expect(read.scores).toHaveReturned())
        await act(async () => {})
        expect(screen.queryByRole("button", { name: "Score" })).toBeNull()
        expect(headers()).toEqual(["Operator", "Hosting", "Operator address"])
        expect(column(0)).toEqual(["Acme", "Bravo", "Zed Ops"])
        expect(screen.queryByText(/edition/)).toBeNull()
    })

    it("reads nothing and shows no Score column on a network without the realm", async () => {
        read.scoresRealm.mockReturnValue(null)
        show(null, "tab=candidates")
        await screen.findByRole("button", { name: "Open operator Zed Ops" })
        expect(read.scores).not.toHaveBeenCalled()
        expect(screen.queryByRole("button", { name: "Score" })).toBeNull()
    })

    it("never adds a score column to the active set", async () => {
        read.scores.mockResolvedValue(edition([[ZED, 8743, 3]]))
        show()
        await screen.findByRole("table")
        expect(headers()).toEqual(["Rank", "Validator", "Voting power", "Share", "Participation", "Uptime", "Health"])
        expect(read.scores).not.toHaveBeenCalled()
    })
})
