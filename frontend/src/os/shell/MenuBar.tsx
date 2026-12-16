/**
 * The menu bar (mockup v4 menubar/panelHTML): Memba start menu, space
 * switcher, the front window's app menu, Window menu, network, notifications,
 * account and clock. One panel is open at a time, anchored under its button.
 *
 * @module os/shell/MenuBar
 */
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react"
import { appsOn, OS_APPS, type OsAppId } from "../apps"
import { EVM_ENABLED } from "../../lib/chain/flag"
import { AppTile, Icon } from "./icons"
import { useClock } from "./clock"
import { shortAddr } from "./format"
import { networkName, selectableOsNetworks, switchOsNetwork } from "./network"
import type { OsSession } from "./useOsSession"
import { itemForTarget, type DeskItemType } from "./desk"
import { specForTarget, urlForWindow, type OsWindow, type WindowSpec } from "./windows"
import { useSigner } from "../sign/signerContext"
import { TxNoticeCard } from "../sign/TxNoticeCard"
import { LiveTicker } from "../apps/live/LiveTicker"
import { newRoomId } from "../apps/meet/rooms"
import { appSpec } from "./windows"
import { CommunityNews } from "../community/CommunityNews"
import { AwaitingSignatures } from "../multisig/AwaitingSignatures"
import { notificationsLabel, useAwaiting } from "../multisig/useOsMultisig"
import { safeNetworkOf, useSafeAwaiting } from "../multisig/evm/useSafes"
import { MembaMark } from "./MembaMark"

type PanelId = "start" | "spaces" | "app" | "window" | "net" | "notif" | "acct"

export interface MenuBarProps {
    locked: boolean
    session: OsSession
    wins: readonly OsWindow[]
    front: OsWindow | null
    openApp: (app: OsAppId) => void
    openSpec: (spec: WindowSpec) => void
    focusWin: (id: string) => void
    closeWin: (id: string) => void
    closeAll: () => void
    minimiseAll: () => void
    tile: () => void
    /** The front window full screen and back: the same action as ⌥F. */
    fullScreen: () => void
    nextWin: () => void
    lock: () => void
    toast: (msg: string) => void
    /** Desktop items: is this thing on the desk, and put it there. */
    isPinned: (item: { ty: DeskItemType; ref: string }) => boolean
    pin: (item: { ty: DeskItemType; ref: string }) => void
    /** Bumped to open the start menu from elsewhere (desktop menu "Add an app…"). */
    startRequest: number
    openSearch: () => void
}

function Item({ children, onClick, disabled, hint }: { children: ReactNode; onClick?: () => void; disabled?: boolean; hint?: string }) {
    return (
        <button type="button" role="menuitem" className="os-mi" onClick={onClick} disabled={disabled}>
            <span>{children}</span>{hint && <span className="os-mi-hint">{hint}</span>}
        </button>
    )
}

async function copyText(text: string): Promise<boolean> {
    try {
        await navigator.clipboard.writeText(text)
        return true
    } catch {
        return false
    }
}

export function MenuBar(p: MenuBarProps) {
    const { session } = p
    const [panel, setPanel] = useState<PanelId | null>(null)
    const [anchor, setAnchor] = useState(10)
    const barRef = useRef<HTMLElement>(null)
    const panelRef = useRef<HTMLDivElement>(null)
    const panelOpener = useRef<HTMLButtonElement | null>(null)
    const [time] = useClock()
    const guest = session.status !== "member"
    const net = session.network
    const signer = useSigner()
    const onEvm = EVM_ENABLED && net.family === "evm"
    const gnoAwaiting = useAwaiting(session.layout.auth, !onEvm && session.status === "member" ? session.address : "")
    // On an EVM network: queued Safe transactions waiting for this wallet (Safe Transaction Service).
    const safeAwaiting = useSafeAwaiting(onEvm ? safeNetworkOf(session) : null, onEvm ? session.walletAddress?.toLowerCase() ?? "" : "")
    const awaiting = onEvm ? safeAwaiting : gnoAwaiting
    // How the address is shown and copied: EIP-55 on an EVM network, as stored on gno.land.
    const shown = session.evm?.displayAddress || session.address
    const waiting = awaiting.mine + awaiting.shared

    // "Add an app…" on the desktop menu opens the start menu (state adjusted
    // while rendering when the request changes, React's pattern for this).
    const [seenStart, setSeenStart] = useState(p.startRequest)
    if (seenStart !== p.startRequest) {
        setSeenStart(p.startRequest)
        setAnchor(10)
        setPanel("start")
    }

    const focusOpener = useCallback(() => requestAnimationFrame(() => {
        const opener = panelOpener.current
        if (opener?.isConnected && !opener.closest('[inert]')) opener.focus({ preventScroll: true })
    }), [])

    // Close on Escape or on any click outside the bar and its panel.
    useEffect(() => {
        if (!panel) return
        const onKey = (e: KeyboardEvent) => {
            if (e.key === "Escape") { e.preventDefault(); setPanel(null); focusOpener(); return }
            if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return
            const items = [...(panelRef.current?.querySelectorAll<HTMLButtonElement>('[role^="menuitem"]:not(:disabled)') ?? [])]
            if (!items.length) return
            const current = items.indexOf(document.activeElement as HTMLButtonElement)
            const next = e.key === "Home" ? 0 : e.key === "End" ? items.length - 1
                : e.key === "ArrowDown" ? (current + 1) % items.length
                    : (current - 1 + items.length) % items.length
            e.preventDefault()
            items[next].focus()
        }
        const onDown = (e: PointerEvent) => { if (!barRef.current?.contains(e.target as Node)) setPanel(null) }
        window.addEventListener("keydown", onKey)
        window.addEventListener("pointerdown", onDown)
        const raf = requestAnimationFrame(() => panelRef.current?.querySelector<HTMLButtonElement>('[role^="menuitem"]:not(:disabled)')?.focus())
        return () => { cancelAnimationFrame(raf); window.removeEventListener("keydown", onKey); window.removeEventListener("pointerdown", onDown) }
    }, [panel, focusOpener])

    const toggle = (id: PanelId) => (e: React.MouseEvent<HTMLButtonElement>) => {
        setAnchor(e.currentTarget.getBoundingClientRect().left - (barRef.current?.getBoundingClientRect().left ?? 0))
        panelOpener.current = e.currentTarget
        setPanel((cur) => (cur === id ? null : id))
    }
    const run = (fn: () => void) => () => {
        setPanel(null)
        fn()
        requestAnimationFrame(() => {
            if (document.activeElement === document.body || !document.activeElement?.isConnected) focusOpener()
        })
    }
    const mb = (id: PanelId) => ({ "aria-expanded": panel === id, "aria-haspopup": "menu" as const, onClick: toggle(id) })
    const copy = (text: string, label: string) => run(() => { void copyText(text).then((ok) => p.toast(ok ? `Copied ${label}` : "Couldn't copy: your browser blocked the clipboard")) })

    let content: ReactNode = null
    let right = false
    switch (panel) {
        case "start":
            content = (
                <div className="os-panel-start">
                    <div className="os-who">
                        <span className="os-av os-av-lg" data-guest={guest || undefined} aria-hidden="true">{guest ? "G" : session.address.slice(2, 3).toUpperCase()}</span>
                        <div className="os-grow">
                            <b>{guest ? "Guest" : shortAddr(shown)}</b>
                            <div className="os-sub os-mono">{guest ? "Read-only · this browser" : net.chainId}</div>
                        </div>
                        {guest && <button type="button" className="os-btn" onClick={run(session.openConnect)}>Connect</button>}
                    </div>
                    <div className="os-mhd">All apps · ＋ adds to Desktop</div>
                    <div className="os-pins" role="menu" aria-label="All apps">
                        {appsOn(OS_APPS, net.family).map((a) => {
                            const on = p.isPinned({ ty: "app", ref: a.id })
                            return (
                                <div key={a.id} className="os-pinbox" role="none">
                                    <button type="button" role="menuitem" className="os-pin" onClick={run(() => p.openApp(a.id))}>
                                        <AppTile app={a.id} size={38} /><span>{a.name}</span>
                                    </button>
                                    <button type="button" role="menuitem" className={`os-pn${on ? " os-done" : ""}`} aria-label={on ? `${a.name} is on the Desktop` : `Add ${a.name} to Desktop`}
                                        disabled={on} onClick={() => p.pin({ ty: "app", ref: a.id })}>{on ? "✓" : "+"}</button>
                                </div>
                            )
                        })}
                    </div>
                    <div className="os-menu os-menu-top" role="menu" aria-label="Memba">
                        <Item onClick={run(p.openSearch)} hint="⌘K">Search and commands…</Item>
                        <Item onClick={run(() => p.openSpec(appSpec("meet", newRoomId())))}>New meeting</Item>
                        <Item onClick={run(() => p.openApp("settings"))}>Open Settings…</Item>
                        <Item onClick={run(() => p.openSpec(specForTarget({ kind: "feedback" })!))}>Send feedback…</Item>
                        <Item onClick={run(() => p.openSpec(specForTarget({ kind: "about" })!))}>About Memba OS</Item>
                        <div className="os-msep" role="separator" />
                        <Item onClick={run(p.lock)}>{guest ? "Lock screen" : "Disconnect & lock"}</Item>
                    </div>
                </div>
            )
            break
        case "spaces":
            content = (
                <div className="os-panel-list">
                    <div className="os-nh"><b>Spaces</b><span className="os-sub">windows stay per space</span></div>
                    <div className="os-nl">
                        <button type="button" className="os-nc os-cur" onClick={run(() => {})}>
                            <span className="os-av" data-guest={guest || undefined} aria-hidden="true">{guest ? "G" : session.address.slice(2, 3).toUpperCase()}</span>
                            <span><b>My space</b><span className="os-sub os-block">{guest ? "Guest · this browser" : "Personal · only you"}</span></span>
                        </button>
                        <p className="os-sub os-pad">Shared DAO spaces arrive with on-chain spaces.</p>
                    </div>
                </div>
            )
            break
        case "app":
            if (p.front) {
                const f = p.front
                const pinnable = itemForTarget(f.target)
                content = (
                    <div className="os-menu" role="menu" aria-label={f.title}>
                        <div className="os-mhd">{f.app ? OS_APPS.find((a) => a.id === f.app)?.name : f.title}</div>
                        {f.target?.kind === "dao" && (
                            <Item onClick={run(() => p.openSpec(specForTarget({ kind: "new-proposal", dao: (f.target as { name: string }).name })!))}>New proposal</Item>
                        )}
                        {pinnable && (
                            <Item onClick={run(() => { p.pin(pinnable); p.toast("Added to your Desktop") })} disabled={p.isPinned(pinnable)}>
                                {f.target?.kind === "proposal" ? "Bookmark to Desktop" : "Add to Desktop"}
                            </Item>
                        )}
                        <Item onClick={copy(`${window.location.origin}${urlForWindow(f)}`, "the link")}>Copy link to this window</Item>
                        <Item onClick={run(() => p.closeWin(f.id))} hint="⌥W">Close window</Item>
                    </div>
                )
            }
            break
        case "window":
            content = (
                <div className="os-menu" role="menu" aria-label="Window">
                    <Item onClick={run(p.minimiseAll)} disabled={!p.front}>Minimise all</Item>
                    <Item onClick={run(p.tile)} disabled={!p.front}>Tile two front windows</Item>
                    <Item hint="⌥F" disabled={!p.front} onClick={run(p.fullScreen)}>Full screen</Item>
                    <Item onClick={run(p.closeAll)} disabled={!p.wins.length}>Close all</Item>
                    <div className="os-msep" role="separator" />
                    {p.wins.length
                        ? [...p.wins].sort((a, b) => a.z - b.z).map((w) => (
                            <Item key={w.id} onClick={run(() => p.focusWin(w.id))}>{w.id === p.front?.id ? "• " : ""}{w.title}{w.min ? " (minimised)" : ""}</Item>
                        ))
                        : <div className="os-sub os-pad">No windows open</div>}
                    <Item onClick={run(p.nextWin)} disabled={p.wins.filter((w) => !w.min).length < 2} hint="⌥`">Next window</Item>
                </div>
            )
            break
        case "net":
            content = (
                <div className="os-menu" role="menu" aria-label="Network">
                    <div className="os-mhd">Network</div>
                    {selectableOsNetworks().map((n) => (
                        <button key={n.key} type="button" role="menuitemradio" aria-checked={n.key === net.key} className="os-mi"
                            onClick={run(() => switchOsNetwork(n.key))}>
                            <span>{n.key === net.key ? "✓ " : ""}{networkName(n)} · {n.isTestnet ? "Testnet (sandbox funds)" : "Mainnet"}</span>
                        </button>
                    ))}
                    <div className="os-msep" role="separator" />
                    <div className="os-sub os-pad">RPC {net.rpcHost}</div>
                </div>
            )
            break
        case "notif":
            right = true
            content = (
                <div className="os-panel-list">
                    <div className="os-nh"><b>Notifications</b></div>
                    <div className="os-nl">
                        <CommunityNews />
                        <AwaitingSignatures awaiting={awaiting} onOpen={run(() => p.openApp("multisig"))} />
                        {signer.notices.map((n) => <TxNoticeCard key={n.id} notice={n} />)}
                        {guest
                            ? <div className="os-gate"><span>Connect to sign. Signing and transaction status appears here during this session.</span><button type="button" className="os-btn" onClick={run(session.openConnect)}>Connect</button></div>
                            : signer.notices.length === 0 && waiting === 0 && <p className="os-sub os-pad">No signing activity in this session.</p>}
                    </div>
                </div>
            )
            break
        case "acct":
            right = true
            content = (
                <div className="os-menu" role="menu" aria-label="Account">
                    <div className="os-mhd os-mono">{shortAddr(shown)}</div>
                    <Item onClick={run(() => p.openApp("profile"))}>Profile</Item>
                    <Item onClick={copy(shown, "your address")}>Copy address</Item>
                    <div className="os-msep" role="separator" />
                    <Item onClick={run(p.lock)}>Disconnect & lock</Item>
                </div>
            )
            break
    }

    return (
        <header className="os-menubar" aria-label="Menu bar" ref={barRef} inert={p.locked} aria-hidden={p.locked}>
            <button type="button" className="os-mb" aria-label="Memba menu" {...mb("start")}><MembaMark /></button>
            <button type="button" className="os-mb os-strong" {...mb("spaces")}>
                <span className="os-av os-av-sm" data-guest={guest || undefined} aria-hidden="true">{guest ? "G" : session.address.slice(2, 3).toUpperCase()}</span>
                My space <span className="os-caret" aria-hidden="true">▾</span>
            </button>
            {p.front && <button type="button" className="os-mb" {...mb("app")}>{p.front.app ? OS_APPS.find((a) => a.id === p.front?.app)?.name : p.front.title}</button>}
            <button type="button" className="os-mb" {...mb("window")}>Window</button>
            <span className="os-sp" />
            {!onEvm && (
                <button type="button" className="os-mb os-eco-launch" aria-label="Gno Ecosystem map" onClick={run(() => p.openApp("ecosystem"))}>
                    <Icon name="eco" /><span>Ecosystem</span>
                </button>
            )}
            <button type="button" className="os-mb os-radio-launch" aria-label="Show Radio" onClick={run(() => p.openApp("radio"))}><Icon name="radio" /><span>Radio</span></button>
            <div className="os-net-wrap">
                <button type="button" className={`os-mb os-net${net.isTestnet ? " os-test" : ""}`} aria-label={`Network: ${networkName(net)}`} {...mb("net")}>
                    <i aria-hidden="true" /><span className="os-mono">{networkName(net)}</span>{net.isTestnet && <span className="os-testpill">TESTNET</span>}
                </button>
                {!panel && !(EVM_ENABLED && net.family === "evm") && <div className="os-live-popover os-glass" role="group" aria-label="Live activity preview">
                    <LiveTicker onOpen={() => p.openApp("live")} />
                </div>}
            </div>
            {signer.pending.length > 0 && (
                <span className="os-mb" role="status" title="Waiting for the chain"><span className="os-spin" aria-hidden="true" />{signer.pending.length} pending</span>
            )}
            <button type="button" className="os-mb" aria-label="Search (⌘K)" onClick={() => { setPanel(null); p.openSearch() }}>⌕</button>
            <button type="button" className="os-mb" aria-label={notificationsLabel(signer.unread, awaiting)} {...mb("notif")}
                onClick={(e) => { toggle("notif")(e); signer.markRead() }}>
                🔔{signer.unread + waiting > 0 && <span className="os-badge" aria-hidden="true">{signer.unread + waiting}</span>}
            </button>
            {session.status === "member"
                ? <button type="button" className="os-mb os-acct" aria-label={`Account ${shown}`} {...mb("acct")}>
                    <span className="os-av os-av-xs" aria-hidden="true">{session.address.slice(2, 3).toUpperCase()}</span>
                    <span className="os-mono">{shortAddr(shown)}</span>
                </button>
                : <>
                    {session.status === "resuming" && <span className="os-mb" role="status"><span className="os-spin" aria-hidden="true" />Resuming…</span>}
                    <button type="button" className="os-mb os-connect" onClick={session.openConnect} onMouseEnter={session.wake} onFocus={session.wake}>Connect wallet</button>
                </>}
            <span className="os-mono os-clock">{time}</span>
            {content && (
                <div ref={panelRef} className="os-panel os-glass" data-panel={panel} style={right ? { right: panel === "acct" ? 60 : 10 } : { left: anchor }}>
                    {content}
                </div>
            )}
        </header>
    )
}
