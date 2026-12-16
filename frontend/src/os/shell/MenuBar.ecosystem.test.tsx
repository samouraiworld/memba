import { describe, expect, it, vi } from "vitest"
import { fireEvent, render, screen } from "@testing-library/react"
import { MenuBar } from "./MenuBar"
import { selectableOsNetworks } from "./network"
import type { OsSession } from "./useOsSession"

vi.mock("../sign/signerContext", () => ({
    useSigner: () => ({ pending: [], notices: [], unread: 0, markRead: vi.fn() }),
}))

vi.mock("../multisig/useOsMultisig", () => ({
    useAwaiting: () => ({ mine: 0, shared: 0, items: [] }),
    notificationsLabel: () => "Notifications",
}))

vi.mock("../multisig/evm/useSafes", () => ({
    safeNetworkOf: () => null,
    useSafeAwaiting: () => ({ mine: 0, shared: 0, items: [] }),
}))

vi.mock("../apps/live/LiveTicker", () => ({
    LiveTicker: () => null,
}))

function makeSession(): OsSession {
    const net = selectableOsNetworks()[0]
    return {
        status: "guest",
        address: "",
        network: net,
        layout: { auth: null },
        openConnect: vi.fn(),
        wake: vi.fn(),
    } as unknown as OsSession
}

describe("MenuBar Ecosystem launcher button", () => {
    it("renders a discoverable Ecosystem button in the Memba OS menu bar and opens the ecosystem app", () => {
        const openApp = vi.fn()
        render(
            <div className="memba-os">
                <MenuBar
                    locked={false}
                    session={makeSession()}
                    wins={[]}
                    front={null}
                    openApp={openApp}
                    openSpec={vi.fn()}
                    focusWin={vi.fn()}
                    closeWin={vi.fn()}
                    closeAll={vi.fn()}
                    minimiseAll={vi.fn()}
                    tile={vi.fn()}
                    fullScreen={vi.fn()}
                    nextWin={vi.fn()}
                    lock={vi.fn()}
                    toast={vi.fn()}
                    isPinned={() => false}
                    pin={vi.fn()}
                    startRequest={0}
                    openSearch={vi.fn()}
                />
            </div>,
        )

        const btn = screen.getByRole("button", { name: "Gno Ecosystem map" })
        expect(btn.textContent).toContain("Ecosystem")
        fireEvent.click(btn)
        expect(openApp).toHaveBeenCalledWith("ecosystem")
    })
})
