import { describe, it, expect, vi } from "vitest"
import { render, screen, fireEvent } from "@testing-library/react"
import EcosystemApp from "./native"
import { computeCanvasLayout } from "./layout"
import gnoData from "./data/gno-ecosystem.architecture.json"
import membaData from "./data/memba-platform.architecture.json"
import type { ArchifyModel } from "./types"
import { selectableOsNetworks } from "../../shell/network"
import type { OsSession } from "../../shell/useOsSession"

const mockSession = {
    network: selectableOsNetworks()[0],
} as unknown as OsSession

function renderEco(section: string | null = null) {
    const openApp = vi.fn()
    const res = render(
        <div className="memba-os">
            <EcosystemApp
                section={section}
                session={mockSession}
                active={true}
                open={vi.fn()}
                push={vi.fn()}
                openApp={openApp}
                close={vi.fn()}
                toast={vi.fn()}
                fallback={null}
            />
        </div>,
    )
    return { ...res, openApp }
}

describe("Memba OS Ecosystem App", () => {
    it("renders gnolang/gno centered architecture canvas by default with 65 components", () => {
        renderEco()
        expect(screen.getByTestId("os-ecosystem-app")).toBeTruthy()
        expect(screen.getByText("gnolang/gno Monorepo Core")).toBeTruthy()
        expect(screen.getByText("GnoVM")).toBeTruthy()
        expect(screen.getByText("Directory (65)")).toBeTruthy()
    })

    it("switches between Gno Ecosystem and Memba Platform maps", () => {
        renderEco()
        fireEvent.click(screen.getByRole("button", { name: "Memba Platform" }))
        expect(screen.getByText("Memba OS Frontend")).toBeTruthy()
        expect(screen.getByText("Directory (33)")).toBeTruthy()
    })

    it("selects a node, shows verified relations in inspector, and clears on Escape", () => {
        const { openApp } = renderEco()
        const membaNode = document.querySelector('[data-node-id="samouraiworld/memba"]') as HTMLButtonElement
        expect(membaNode).toBeTruthy()
        fireEvent.click(membaNode)
        expect(screen.getByRole("heading", { name: "samouraiworld/memba" })).toBeTruthy()
        expect(screen.getByText(/Depends on \/ interacts with/)).toBeTruthy()

        // Jump to gnolove via relation button and open Dev Report OS app
        fireEvent.click(screen.getByRole("button", { name: /→ gnolove/ }))
        expect(screen.getByRole("heading", { name: "samouraiworld/gnolove" })).toBeTruthy()
        fireEvent.click(screen.getByRole("button", { name: "Open Dev Report" }))
        expect(openApp).toHaveBeenCalledWith("devreport")

        fireEvent.keyDown(window, { key: "Escape" })
        expect(screen.getByText("Architecture Overview")).toBeTruthy()
    })

    it("filters all 65 components in Directory view via search and lens chips", () => {
        renderEco()
        fireEvent.click(screen.getByRole("button", { name: /Directory \(65\)/ }))
        const search = screen.getByLabelText("Filter ecosystem components")
        fireEvent.change(search, { target: { value: "gno-node-supervisor" } })
        expect(screen.getByText("gno-node-supervisor")).toBeTruthy()
        expect(screen.getByText("Directory (1)")).toBeTruthy()
    })

    it("produces collision-free canvas layouts for both maps", () => {
        for (const [id, data] of [
            ["gno-ecosystem", gnoData],
            ["memba-platform", membaData],
        ] as const) {
            const layout = computeCanvasLayout(id, data as ArchifyModel)
            expect(layout.nodes.length).toBeGreaterThan(0)
            expect(layout.edges.length).toBeGreaterThan(0)
            for (let i = 0; i < layout.nodes.length; i++) {
                for (let j = i + 1; j < layout.nodes.length; j++) {
                    const a = layout.nodes[i]
                    const b = layout.nodes[j]
                    const overlaps = a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y
                    expect(overlaps, `${id}: ${a.node.id} overlaps ${b.node.id}`).toBe(false)
                }
            }
        }
    })

    it("places verified on-chain community dApps inside the Gno Ecosystem canvas beneath core zones", () => {
        const { openApp } = renderEco()
        const strip = screen.getByTestId("os-ecosystem-community-dapps")
        expect(strip).toBeTruthy()
        // Placed directly inside the blueprint stage (same viewport as Full Ecosystem)
        expect(strip.closest(".os-eco-stage")).toBeTruthy()
        expect(screen.getByText("Community dApps (On-Chain)")).toBeTruthy()
        expect(screen.getByText("External · On-Chain · Unaudited")).toBeTruthy()

        // Extra vertical breathing room below the lowest core zone (validators ends at y=690)
        const gnoLayout = computeCanvasLayout("gno-ecosystem", gnoData as ArchifyModel)
        expect(gnoLayout.communityZone).toBeDefined()
        const lowestCoreBottom = Math.max(...gnoLayout.zones.map((z) => z.y + z.h))
        expect(gnoLayout.communityZone!.y - lowestCoreBottom).toBeGreaterThanOrEqual(48)

        // All 7 verified on-chain community dApps appear with their realm path (GnoSwap excluded to avoid top-zone duplicate)
        expect(strip.querySelectorAll(".os-eco-community-card").length).toBe(7)
        const fixtureDapps = (gnoData as ArchifyModel).communityDapps ?? []
        expect(fixtureDapps.length).toBe(7)
        const gnogolfFixture = fixtureDapps.find((d) => d.id === "gnogolf")
        expect(gnogolfFixture?.isTestnet).toBe(true)
        expect(strip.textContent).toContain("Boards")
        expect(strip.textContent).toContain("gno.land/r/gnoland/boards2/v0")
        expect(strip.textContent).toContain("Gno.land Blog")
        expect(strip.textContent).toContain("Gnops Valopers")
        expect(strip.textContent).toContain("gnofly")
        expect(strip.textContent).toContain("Kourt")
        expect(strip.textContent).toContain("Bubble Rumble")
        expect(strip.textContent).toContain("bubblerumble5")
        expect(strip.textContent).toContain("Gnogolf")
        expect(strip.textContent).toContain("nym-alexiscolin000/gnogolf/golf/v2")
        const gnogolfCard = Array.from(strip.querySelectorAll(".os-eco-community-card")).find((card) =>
            card.textContent?.includes("Gnogolf"),
        )
        expect(gnogolfCard).toBeTruthy()
        expect(gnogolfCard?.querySelector(".os-eco-community-net")?.textContent).toBe(gnogolfFixture!.network)

        // GnoSwap (already in Ecosystem zone above) and unverified off-chain previews are excluded
        expect(strip.textContent).not.toContain("GnoSwap")
        expect(strip.textContent).not.toContain("Akkadia")
        expect(strip.textContent).not.toContain("Adena")

        // App Store shortcut opens Memba OS Store
        fireEvent.click(screen.getByRole("button", { name: /Open App Store/ }))
        expect(openApp).toHaveBeenCalledWith("store")

        // Switching to Memba Platform hides the Gno community dApps zone
        fireEvent.click(screen.getByRole("button", { name: "Memba Platform" }))
        expect(screen.queryByTestId("os-ecosystem-community-dapps")).toBeNull()
    })
})
