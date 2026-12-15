import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act, fireEvent, render, screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { NativeViewProps } from "../../native/types"
import { parseOsPath } from "../../shell/osPath"
import { urlForWindow } from "../../shell/windows"
import ValidatorsWindow from "./native"

const flag = vi.hoisted(() => ({ OS_ENABLED: true }))
const roster = vi.hoisted(() => vi.fn(() => new Promise(() => {})))
vi.mock("../../flag", () => flag)
vi.mock("../../../lib/validatorRoster", () => ({ fetchValidatorRoster: roster, ROSTER_REFRESH_MS: 60000 }))

const preview = "/os/validators/deploy"
const notice = "Interactive Product Preview · No payment or cloud provisioning active"
const props = () => ({
    session: { network: { key: "mainnet", chainId: "gnoland-1" } } as NativeViewProps["session"],
    open: vi.fn(), push: vi.fn(), openApp: vi.fn(), close: vi.fn(), toast: vi.fn(), active: true,
    fallback: <p>Classic fallback</p>,
})
function enterPreview() {
    const target = parseOsPath(preview)
    if (target.kind !== "app" || target.app !== "validators") throw new Error("Unrecognized Validators route")
    const actions = props()
    // A direct visit must work without the query provider used by the roster.
    render(<ValidatorsWindow {...actions} section={target.section} />)
    return actions
}
const click = (name: string) => fireEvent.click(screen.getByRole("button", { name }))
const radio = (name: RegExp) => screen.getByRole("radio", { name })
const moniker = () => screen.getByRole("textbox", { name: "Validator moniker" })
const changeMoniker = (value: string) => fireEvent.change(moniker(), { target: { value } })
const tick = () => act(() => { vi.advanceTimersByTime(650) })

beforeEach(() => {
    flag.OS_ENABLED = true
    vi.clearAllMocks()
})
afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
})

describe("Managed Validator Preview", () => {
    it.each([
        [true, ""],
        [true, "tab=candidates&q=Northstar"],
        [false, ""],
    ])("gates deployment with OS_ENABLED=%s and restores the monitoring view (%s)", (enabled, query) => {
        flag.OS_ENABLED = enabled
        const actions = props()
        const client = new QueryClient()
        const search = query ? `?${query}` : ""
        const view = (section: string | null) => <QueryClientProvider client={client}>
            <ValidatorsWindow {...actions} section={section} query={query} />
        </QueryClientProvider>
        const { rerender } = render(view(null))
        expect(screen.getByRole("heading", { name: "Validators" })).toBeVisible()
        expect(screen.queryByText(notice)).not.toBeInTheDocument()
        expect(screen.queryByRole("region", { name: "Plan & Network" })).not.toBeInTheDocument()
        const nav = screen.queryByRole("button", { name: "Managed Validator deployment preview" })
        if (enabled) {
            fireEvent.click(nav!)
            expect(urlForWindow(actions.push.mock.calls[0][0])).toBe(preview + search)
        } else expect(nav).toBeNull()
        rerender(view("deploy"))
        if (enabled) {
            expect(screen.getByText(notice)).toBeVisible()
            expect(screen.queryByRole("heading", { name: "Validators", exact: true })).not.toBeInTheDocument()
            click("Back to validator monitoring")
            expect(urlForWindow(actions.open.mock.calls[0][0])).toBe(`/os/validators${search}`)
        } else expect(screen.getByText("Classic fallback")).toBeVisible()
    })

    it("introduces managed validation above the Plan & Network step", () => {
        enterPreview()
        const intro = screen.getByRole("region", { name: "Run a Gno validator" })
        const plan = screen.getByRole("region", { name: "Plan & Network" })
        expect(intro).toBeVisible()
        expect(intro.compareDocumentPosition(plan) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
        const content = within(intro)
        const overview = content.getByText(/turnkey validator/)
        expect(overview).toBeVisible()
        expect(overview).toHaveTextContent(/gno-node-supervisor.*gnokms.*gnomonitoring/)
        expect(overview).toHaveTextContent(/secure consensus.*Proof-of-Contribution.*network governance/)
        expect(content.getAllByRole("listitem").map(item => item.textContent)).toEqual([
            "EU hosting · Scaleway fr-par",
            "gnokms anti-double-sign",
            "Automated upgrades & 24/7 alerts",
        ])
        click("Continue")
        expect(screen.queryByRole("region", { name: "Run a Gno validator" })).not.toBeInTheDocument()
        click("Back")
        expect(screen.getByRole("region", { name: "Run a Gno validator" })).toBeVisible()
    })

    it.each([
        ["Sandbox", 99, "DEV1-S"], ["Starter Node", 129, "PLAY2"],
        ["Managed Validator", 199, "PRO2"], ["Managed HA", 299, "dedicated Sentry"],
        ["Enterprise / Institutional", 449, "bare metal"],
    ] as const)("carries the %s topology and price into the estimate", (name, price, hardware) => {
        enterPreview()
        fireEvent.click(radio(new RegExp(`^${name}$`)))
        click("Continue")
        if (name === "Starter Node") expect(screen.queryByRole("radio", { name: /Signer/ })).toBeNull()
        changeMoniker("Paris-01")
        click("Continue")
        click("Continue")
        expect(screen.getByText(name)).toBeVisible()
        expect(screen.getByText(`${price} € HT/mois`)).toBeVisible()
        expect(screen.getByText(new RegExp(`Scaleway fr-par.*${hardware}`))).toBeVisible()
        if (name === "Starter Node") expect(screen.getByText("None · Full / Sentry node")).toBeVisible()
        expect(roster).not.toHaveBeenCalled()
    })

    it("keeps Sandbox on Onyx and validates a moniker before leaving custody", () => {
        enterPreview()
        const choices = within(screen.getByRole("group", { name: "Network" }))
        expect(choices.getAllByRole("radio")).toHaveLength(2)
        expect(choices.getByRole("radio", { name: /onyx-1/ })).toBeChecked()
        fireEvent.click(radio(/^Sandbox$/))
        fireEvent.click(choices.getByRole("radio", { name: /Mainnet.*gnoland-1/ }))
        expect(screen.getByText(/GovDAO onboarding requires a sponsor/)).toBeVisible()
        expect(radio(/^Sandbox$/)).toBeDisabled()
        expect(radio(/Managed Validator/)).toBeChecked()
        click("Continue")
        for (const invalid of ["", "  ", "<node>", "abc.", "a".repeat(65)]) {
            changeMoniker(invalid)
            click("Continue")
            expect(moniker()).toHaveFocus()
            expect(moniker()).toHaveAttribute("aria-invalid", "true")
        }
        changeMoniker("  Île de France-2  ")
        click("Continue")
        expect(screen.getByRole("heading", { name: "Monitoring & Operations" })).toHaveFocus()
        click("Back")
        expect(moniker()).toHaveValue("  Île de France-2  ")
    })

    it("walks the chosen architecture in order, cancels and resets locally without network or payment scripts", () => {
        vi.useFakeTimers()
        const fetch = vi.fn()
        const socket = vi.fn()
        vi.stubGlobal("fetch", fetch)
        vi.stubGlobal("WebSocket", socket)
        const xhr = vi.spyOn(XMLHttpRequest.prototype, "send").mockImplementation(() => {})
        const create = vi.spyOn(document, "createElement")
        const store = vi.spyOn(localStorage, "setItem")
        enterPreview()
        expect(screen.getByText(notice)).toBeVisible()
        click("Continue")
        fireEvent.click(radio(/Bring Your Own/))
        changeMoniker("Paris-7")
        fireEvent.change(screen.getByLabelText(/Operator contact/), { target: { value: "@paris" } })
        click("Continue")
        for (const name of ["gnomonitoring alerts", "Supervised upgrade switch", "Discord", "Telegram"]) {
            fireEvent.click(screen.getByRole("switch", { name }))
        }
        click("Continue")
        expect(screen.getByText(notice)).toBeVisible()
        for (const value of ["Paris-7", "@paris", "Off", "Supervised switch", "Discord, Telegram", /Samouraï Coop - Memba/, /Inactive in preview/]) {
            expect(screen.getByText(value)).toBeVisible()
        }
        const sim = within(screen.getByRole("region", { name: "Dry-run simulation" }))
        expect(sim.getByText("Simulated preview — no cloud resources created")).toBeVisible()
        click("Simulate Dry-Run Provisioning")
        expect(sim.getByRole("button")).toBeDisabled()
        for (const [i, stage] of ["Private VLAN", "Bring Your Own Remote Signer", "gnoland sync", "gnomonitoring connected"].entries()) {
            expect(sim.getByRole("status")).toHaveTextContent(`Simulating ${stage}…`)
            tick()
            expect(sim.getAllByText("Simulated")).toHaveLength(i + 1)
        }
        expect(sim.getByRole("status")).toHaveTextContent("Dry run complete.")
        click("Simulate Dry-Run Provisioning")
        tick()
        click("Reset preview")
        act(() => { vi.runAllTimers() })
        expect(screen.getByRole("heading", { name: "Plan & Network" })).toHaveFocus()
        expect(radio(/Managed Validator/)).toBeChecked()
        click("Continue")
        expect(moniker()).toHaveValue("")
        expect(screen.getByLabelText(/Operator contact/)).toHaveValue("")
        expect(radio(/Isolated gnokms/)).toBeChecked()
        expect(fetch).not.toHaveBeenCalled()
        expect(xhr).not.toHaveBeenCalled()
        expect(socket).not.toHaveBeenCalled()
        expect(roster).not.toHaveBeenCalled()
        expect(store).not.toHaveBeenCalled()
        expect(create.mock.calls.some(([tag]) => tag.toLowerCase() === "script")).toBe(false)
        expect(document.querySelector('script[src*="stripe" i]')).toBeNull()
    })
})
