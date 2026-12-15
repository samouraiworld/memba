import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { act, fireEvent, render, screen, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import { VISIBLE_NETWORKS } from "../../../lib/config"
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
const consoleNotice = "Simulated Customer Console · Sample Telemetry — No live node, cloud API, or billing active"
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
        const nav = screen.queryByRole("button", { name: "Deploy Validator", exact: true })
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
        click("Supervised switch")
        for (const name of ["gnomonitoring alerts", "Discord", "Telegram"]) {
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

    it("opens step five with the selected plan, network, custody, upgrade policy and alert routes", () => {
        enterPreview()
        const network = Object.values(VISIBLE_NETWORKS).find(value => !value.isTestnet)!
        fireEvent.click(radio(new RegExp(network.chainId)))
        fireEvent.click(radio(/^Managed HA$/))
        click("Continue")
        fireEvent.click(radio(/Bring Your Own/))
        changeMoniker(" Paris North ")
        click("Continue")
        click("Supervised switch")
        for (const name of ["Discord", "Telegram", "Email"]) fireEvent.click(screen.getByRole("switch", { name }))
        click("Continue")
        click("Open Customer Console")

        expect(screen.getByRole("heading", { name: "Customer Operator Console" })).toHaveFocus()
        expect(screen.getByText(consoleNotice)).toBeVisible()
        expect(within(screen.getByRole("list", { name: "Wizard progress" })).getByText("Console"))
            .toHaveAttribute("aria-current", "step")
        expect(screen.getByRole("button", { name: "Customer Console Preview" })).toHaveAttribute("aria-pressed", "true")
        for (const value of ["Managed HA", "299 € HT/mois", "Paris North", network.chainId]) {
            expect(screen.getByText(value)).toBeVisible()
        }
        const telemetry = within(screen.getByRole("region", { name: "Telemetry & Signer Health" }))
        for (const value of ["BYO Signer", "99.98%", "0 / 10,000", "v1.9.0", "Scaleway fr-par VLAN + Sentry pool"]) {
            expect(telemetry.getByText(value)).toBeVisible()
        }
        const upgrades = within(screen.getByRole("region", { name: "Automated Upgrade Supervisor" }))
        expect(upgrades.getByText("Supervised switch")).toBeVisible()
        expect(upgrades.getByText("Rollback snapshot ready")).toBeVisible()
        const alerting = within(screen.getByRole("region", { name: "Alerting & SLA" }))
        expect(alerting.getByText("Discord, Telegram, Email")).toBeVisible()
        expect(alerting.getByText("Missed-block rule")).toBeVisible()
        expect(alerting.getByText("Halt-countdown rule")).toBeVisible()

        click("Setup Wizard")
        expect(screen.getByRole("heading", { name: "Dry-Run Summary & Architecture Preview" })).toHaveFocus()
        expect(screen.getByText("Paris North")).toBeVisible()
    })

    it("jumps straight to a readable console and reflects edits while resuming the wizard in place", () => {
        enterPreview()
        click("Customer Console Preview")
        expect(screen.getByText("Unnamed validator")).toBeVisible()
        expect(screen.getByText("gnokms · Anti-Double-Sign Armed")).toBeVisible()
        expect(screen.getByText("Prepare-only")).toBeVisible()
        expect(screen.getByText("No channels selected")).toBeVisible()

        click("Setup Wizard")
        expect(screen.getByRole("heading", { name: "Plan & Network" })).toHaveFocus()
        fireEvent.click(radio(/^Starter Node$/))
        click("Continue")
        changeMoniker("Sentry")
        click("Continue")
        click("Automatic switch")
        fireEvent.click(screen.getByRole("switch", { name: "Telegram" }))
        fireEvent.click(screen.getByRole("switch", { name: "gnomonitoring alerts" }))
        click("Customer Console Preview")
        for (const value of ["Sentry", "129 € HT/mois", "Unsigned Full / Sentry Node", "Automatic switch", "Selected channels", "Telegram"]) {
            expect(screen.getByText(value)).toBeVisible()
        }
        expect(screen.getAllByText("Paused")).toHaveLength(2)
        click("Setup Wizard")
        expect(screen.getByRole("heading", { name: "Monitoring & Operations" })).toHaveFocus()
        expect(screen.getByRole("button", { name: "Automatic switch" })).toHaveAttribute("aria-pressed", "true")
    })

    it("appends timestamped test alerts and dry-run actions locally without transport or wallet calls", () => {
        const timestamp = "2026-01-21T12:34:56.000Z"
        vi.useFakeTimers()
        vi.setSystemTime(new Date(timestamp))
        const fetch = vi.fn()
        const socket = vi.fn()
        const sign = vi.fn()
        vi.stubGlobal("fetch", fetch)
        vi.stubGlobal("WebSocket", socket)
        vi.stubGlobal("adena", { Sign: sign, SignTx: sign })
        const xhr = vi.spyOn(XMLHttpRequest.prototype, "send").mockImplementation(() => {})
        const store = vi.spyOn(localStorage, "setItem")
        enterPreview()
        click("Continue")
        changeMoniker("Paris-2")
        click("Continue")
        fireEvent.click(screen.getByRole("switch", { name: "Email" }))
        click("Customer Console Preview")
        const recorded = () => within(screen.getByRole("log", { name: "Simulated activity log" })).getAllByRole("listitem")
        click("Send simulated test alert")
        const actions = ["Trigger Snapshot", "Rotate Sentry Peer", "Request Key Export (J+14)"]
        for (const action of actions) click(action)
        expect(recorded()).toHaveLength(4)
        expect(recorded()[0]).toHaveTextContent("Simulated test alert logged (Email).")
        for (const [index, action] of actions.entries()) {
            expect(recorded()[index + 1]).toHaveTextContent(`Dry run · ${action}`)
        }
        for (const entry of recorded()) expect(entry.querySelector("time")).toHaveAttribute("datetime", timestamp)
        click("Setup Wizard")
        click("Customer Console Preview")
        expect(recorded()).toHaveLength(4)
        expect(fetch).not.toHaveBeenCalled()
        expect(xhr).not.toHaveBeenCalled()
        expect(socket).not.toHaveBeenCalled()
        expect(roster).not.toHaveBeenCalled()
        expect(sign).not.toHaveBeenCalled()
        expect(store).not.toHaveBeenCalled()
    })
})
