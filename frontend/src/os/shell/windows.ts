/**
 * The window manager's state: open (or refocus an already-open key), focus,
 * move, resize, minimise, maximise, tile, next, close. Geometry is in px
 * relative to the desk (the area under the menu bar); the reducer is pure and
 * takes the desk size from the action, so it is testable without a DOM.
 *
 * @module os/shell/windows
 */
import { useCallback, useReducer } from "react"
import { parseDaoSplat } from "../../lib/daoSlug"
import { getApp, type OsAppId } from "../apps"
import { nameForRealm } from "../daos/daoNames"
import type { DaoSection, OsTarget } from "./osPath"

export interface OsWindow {
    id: string
    /** Identity: opening the same key again focuses the existing window. */
    key: string
    title: string
    app: OsAppId | null
    x: number
    y: number
    width: number
    height: number
    z: number
    min: boolean
    max: boolean
    target: OsTarget | null
}

/** What opening a window needs; geometry is placed by the reducer. */
export interface WindowSpec {
    key: string
    title: string
    app: OsAppId | null
    width: number
    height: number
    target: OsTarget | null
}

/** Only these local game windows participate in Arcade host actions. */
export function isArcadePlayWindow(w: Pick<WindowSpec, "key" | "target">): boolean {
    const t = w.target
    return t?.kind === "app" && t.app === "arcade" &&
        ["game", "space-invaders", "barricade"].includes(t.section ?? "") && w.key === `game:${t.section}`
}

/** First creation only. Utility screens and game instances keep their own policy. */
function startsMaximised(spec: WindowSpec): boolean {
    const t = spec.target
    if (t?.kind !== "app") return false
    if (t.app === "ecosystem") return true
    if (t.app === "arcade") return t.section === null || t.section === "runs" || t.section === "daily-board" || !!t.section?.startsWith("g/")
    return t.app === "store" && (t.section === null || t.section === "ecosystem" || t.section === "extensions" ||
        !!t.section?.startsWith("apps/") || !!t.section?.startsWith("project/"))
}

export interface DeskSize {
    w: number
    h: number
    /** Room kept free at the top for new windows (the guest banner), in px. */
    top?: number
}

/** Room kept free at the bottom of the desk for the dock. */
export const DOCK_ROOM = 86
const MIN_W = 320
const MIN_H = 220

/** Where a maximised window sits: the whole desk, under the guest banner while it shows. */
export function maxGeometry(desk: DeskSize): { x: number; y: number; width: number; height: number } {
    const top = 6 + (desk.top ?? 0)
    return { x: 8, y: top, width: Math.max(0, desk.w - 16), height: Math.max(0, desk.h - top - DOCK_ROOM) }
}

export function welcomeSpec(): WindowSpec {
    return { key: "welcome", title: "Welcome to Memba", app: null, width: 560, height: 360, target: null }
}

const DAO_PAGES: Record<string, string> = { settings: "Settings", channels: "Channels", plugin: "Extension", propose: "Proposal form", treasury: "Treasury" }

/** "Settings · alice.team": the classic DAO page a DAOs window shows, and its DAO. */
function daoPageTitle(splat: string): string {
    const { realmPath, subRoute } = parseDaoSplat(splat)
    const [sub, n] = subRoute.split("/")
    const page = sub === "proposal" && n ? `Proposal #${n}` : DAO_PAGES[sub] ?? "DAO page"
    return `${page} · ${(realmPath && nameForRealm(realmPath)) || "DAO"}`
}

export function appSpec(app: OsAppId, section: string | null = null, query?: string): WindowSpec {
    // Notes is one window: opening a note shows it in that window (the key ignores the section).
    // Games open beside the lobby. BARRICADE's stage and side panel need the
    // desk's available space rather than the standard 960 px page window.
    const connect4 = app === "arcade" && (section === "connect4" || /^connect4\/\d{1,9}$/.test(section ?? ""))
    const game = connect4 || (app === "arcade" && ["game", "space-invaders", "barricade"].includes(section ?? ""))
    // A DAO page the DAO windows don't have (a classic form, settings, channels) opens beside them at page size.
    const daoPage = app === "daos" && section?.startsWith("dao/") ? daoPageTitle(section.slice(4)) : null
    // The storefront windows are designed at 1120 px; a game page shows in the lobby's own window.
    const storefront = (app === "arcade" && (section === null || section === "runs" || section === "daily-board" || section.startsWith("g/"))) || (app === "store" && !section?.startsWith("apps/") && !section?.startsWith("project/"))
    const [width, height] = app === "radio" ? [420, 560] : app === "daos" && !daoPage ? [480, 400] : app === "wallet" && section === null ? [420, 420] : app === "multisig" && section === null ? [520, 460] : app === "live" && section === null ? [620, 560] : app === "meet" ? [1040, 720] : app === "ecosystem" ? [1160, 760] : app === "arcade" && section === "barricade" ? [1600, 1000] : storefront ? [1120, 760] : [960, 660]
    const storeDetail = app === "store" && !!section && (section.startsWith("apps/") || section.startsWith("project/"))
    return { key: connect4 ? "game:connect4" : game ? `game:${section}` : storeDetail ? `store:${section}` : daoPage ? `daos:${section}` : `app:${app}`, title: game ? `${connect4 ? "Connect 4" : section === "game" ? "Block Party" : section === "barricade" ? "BARRICADE" : "Space Invaders"} · Arcade` : storeDetail ? "App details · App Store" : daoPage ?? getApp(app).name, app, width: storeDetail ? 1040 : width, height: storeDetail ? 760 : height, target: { kind: "app", app, section, ...(query === undefined ? {} : { query }) } }
}

/** Distinguish an Apply window from the ordinary Feed window in URL/session state. */
export const JOIN_FEED_QUERY = "compose=join&osJoin=1"

export function isJoinFeedTarget(t: OsTarget): boolean {
    if (t.kind !== "app" || t.app !== "feed" || t.section !== null || !t.query) return false
    const query = new URLSearchParams(t.query)
    return query.get("compose") === "join" && query.get("osJoin") === "1"
}

export function joinFeedSpec(query = JOIN_FEED_QUERY): WindowSpec {
    return { ...appSpec("feed", null, query), key: "flow:feed-join", title: "Join community · Feed" }
}

/** The Create DAO wizard (/os/daos/new): its own window, so the DAOs app stays open beside it. */
export function newDaoSpec(): WindowSpec {
    return { key: "flow:dao", title: "Create a DAO", app: "daos", width: 820, height: 560, target: { kind: "app", app: "daos", section: "new" } }
}

/** The Send window (/os/wallet/send), beside the Wallet. */
export function sendSpec(): WindowSpec {
    return { key: "flow:send", title: "Send", app: "wallet", width: 700, height: 540, target: { kind: "app", app: "wallet", section: "send" } }
}

export function daoSpec(name: string, section: DaoSection = "overview"): WindowSpec {
    const currentMemba = name === "samcrew.memba_gov"
    return { key: `dao:${name}`, title: currentMemba ? "Memba DAO" : name, app: "daos", width: currentMemba ? 680 : 560, height: currentMemba ? 560 : 420, target: { kind: "dao", name, section } }
}

/** The window a link opens (null for the bare desktop). */
export function specForTarget(t: OsTarget): WindowSpec | null {
    switch (t.kind) {
        case "desktop": return null
        case "app":
            if (t.app === "daos" && t.section === "new") return newDaoSpec()
            if (t.app === "wallet" && t.section === "send") return sendSpec()
            if (isJoinFeedTarget(t)) return joinFeedSpec(t.query)
            return appSpec(t.app, t.section, t.query)
        case "dao": return daoSpec(t.name, t.section)
        case "proposal": return { key: `prop:${t.dao}:${t.n}`, title: `${t.dao} · Proposal #${t.n}`, app: "daos", width: 460, height: 380, target: t }
        case "new-proposal": return { key: `flow:prop:${t.dao}`, title: `New proposal · ${t.dao}`, app: "daos", width: 760, height: 540, target: t }
        case "multisig": return { key: `msig:${t.address}`, title: `Multisig ${t.address.slice(0, 8)}…${t.address.slice(-4)}`, app: "multisig", width: 620, height: 540, target: t }
        case "feedback": return { key: "feedback", title: "Send feedback", app: null, width: 640, height: 620, target: t }
        case "about": return { key: "about", title: "About Memba OS", app: null, width: 560, height: 620, target: t }
        case "unknown": return { key: "notfound", title: "Not found", app: null, width: 420, height: 280, target: t }
    }
}

/** The /os URL a window stands for (Copy link, address bar). */
export function urlForWindow(w: Pick<OsWindow, "target">): string {
    const t = w.target
    if (!t) return "/os"
    switch (t.kind) {
        case "app": return `/os/${getApp(t.app).slug}${t.app !== "meet" && t.section ? `/${t.section}` : ""}${t.query ? `?${t.query}` : ""}`
        case "dao": return `/os/dao/${encodeURIComponent(t.name)}${t.section === "overview" ? "" : `/${t.section}`}`
        case "proposal": return `/os/dao/${encodeURIComponent(t.dao)}/proposals/${t.n}`
        case "new-proposal": return `/os/dao/${encodeURIComponent(t.dao)}/proposals/new`
        case "multisig": return `/os/multisig/${t.address}`
        case "feedback": return "/os/feedback"
        case "about": return "/os/about"
        case "unknown": return t.path.startsWith("/os/") ? t.path : "/os"
        default: return "/os"
    }
}

export interface WindowsState { top: number; seq: number; wins: OsWindow[] }

export type WindowsAction =
    | { type: "open"; spec: WindowSpec; desk: DeskSize; center?: boolean; play?: boolean }
    | { type: "focus"; id: string }
    | { type: "move"; id: string; x: number; y: number; desk: DeskSize }
    | { type: "resize"; id: string; width: number; height: number; desk: DeskSize }
    | { type: "minimise"; id: string }
    | { type: "toggleMax"; id: string }
    | { type: "close"; id: string }
    | { type: "closeKey"; key: string }
    | { type: "closeAll" }
    | { type: "retarget"; id: string; spec: WindowSpec }
    | { type: "minimiseAll" }
    | { type: "tile"; desk: DeskSize }
    | { type: "fit"; desk: DeskSize }
    | { type: "next" }
    /** Replace everything (restoring a saved session). */
    | { type: "restore"; wins: OsWindow[] }
    /** Arrive at a URL: see windowsForNavigation. */
    | { type: "navigate"; specs: readonly WindowSpec[]; desk: DeskSize; exact: boolean }

export const EMPTY_WINDOWS: WindowsState = { top: 0, seq: 0, wins: [] }

const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v))

/** Keep a title bar reachable: at least 80 px of it on the desk, never above it. */
function keepReachable(x: number, y: number, width: number, desk: DeskSize) {
    return { x: clamp(x, 80 - width, Math.max(0, desk.w - 80)), y: clamp(y, 0, Math.max(0, desk.h - 40)) }
}

function place(spec: WindowSpec, n: number, desk: DeskSize, center: boolean) {
    const top = desk.top ?? 0
    const width = Math.min(spec.width, Math.max(MIN_W, desk.w - 16))
    const height = Math.min(spec.height, Math.max(MIN_H, desk.h - top - DOCK_ROOM - 16))
    if (center) return { width, height, x: Math.max(8, Math.round((desk.w - width) / 2)), y: top + Math.max(8, Math.round((desk.h - top - DOCK_ROOM - height) / 2)) }
    // Cascade from the top left, as in the mockup, staying clear of the desk items column.
    return {
        width, height,
        x: clamp(60 + (n % 8) * 34, 8, Math.max(8, desk.w - width - 230)),
        y: clamp(top + 22 + (n % 8) * 28, top + 8, Math.max(top + 8, desk.h - height - DOCK_ROOM)),
    }
}

/** A saved window at the minimum size (a stale record) reopens at its app's default size when the desk has room for more. */
export function restoredGeometry<G extends Pick<OsWindow, "x" | "y" | "width" | "height">>(spec: WindowSpec, geom: G, desk: DeskSize): G {
    if (geom.width > MIN_W || geom.height > MIN_H) return geom
    const fresh = place(spec, 0, desk, true)
    return fresh.width > MIN_W || fresh.height > MIN_H ? { ...geom, ...fresh } : geom
}

/** A link with no query of its own (a ?w= token, the dock) keeps the page's current query; another page starts clean. */
function keepQuery(next: OsTarget | null, prev: OsTarget | null): OsTarget | null {
    // The active Meet room lives only in window memory. A URL/dock navigation
    // back to /os/meet must not silently end an ongoing call.
    if (next?.kind === "app" && next.app === "meet" && !next.section && prev?.kind === "app" && prev.app === "meet" && prev.section) return prev
    if (next?.kind !== "app" || next.query !== undefined || prev?.kind !== "app") return next
    return prev.app === next.app && prev.section === next.section && prev.query !== undefined ? { ...next, query: prev.query } : next
}

/** Keep windows below menus and modal scrims, even after many focus changes. */
function compactZ(s: WindowsState): WindowsState {
    const order = [...s.wins].sort((a, b) => a.z - b.z)
    const rank = new Map(order.map((w, i) => [w.id, i + 1]))
    return { ...s, top: order.length, wins: s.wins.map((w) => ({ ...w, z: rank.get(w.id)! })) }
}

function safeZ(s: WindowsState): WindowsState {
    return s.top >= 500 ? compactZ(s) : s
}

function raise(s: WindowsState, id: string, patch: Partial<OsWindow> = {}): WindowsState {
    const base = safeZ(s)
    const top = base.top + 1
    return { ...base, top, wins: base.wins.map((w) => (w.id === id ? { ...w, ...patch, z: top } : w)) }
}

export function windowsReducer(s: WindowsState, a: WindowsAction): WindowsState {
    switch (a.type) {
        case "open": {
            const base = safeZ(s)
            const existing = base.wins.find((w) => w.key === a.spec.key)
            // Reopening keeps the window where it is, but follows the link's section.
            const play = a.play === true && isArcadePlayWindow(a.spec)
            if (existing) return raise(base, existing.id, { min: false, ...(play ? { max: true } : {}), target: keepQuery(a.spec.target, existing.target) ?? existing.target })
            const seq = base.seq + 1
            const top = base.top + 1
            const g = place(a.spec, base.wins.length, a.desk, !!a.center)
            return { top, seq, wins: [...base.wins, { ...a.spec, ...g, id: `w${seq}`, z: top, min: false, max: play || startsMaximised(a.spec) }] }
        }
        case "focus": {
            const w = s.wins.find((x) => x.id === a.id)
            return w ? raise(s, a.id, { min: false }) : s
        }
        case "move": {
            const w = s.wins.find((x) => x.id === a.id)
            if (!w) return s
            const p = keepReachable(a.x, a.y, w.width, a.desk)
            return { ...s, wins: s.wins.map((x) => (x.id === a.id ? { ...x, ...p, max: false } : x)) }
        }
        case "resize": {
            const w = s.wins.find((x) => x.id === a.id)
            if (!w) return s
            const width = clamp(a.width, MIN_W, Math.max(MIN_W, a.desk.w - w.x - 8))
            const height = clamp(a.height, MIN_H, Math.max(MIN_H, a.desk.h - w.y - 8))
            return { ...s, wins: s.wins.map((x) => (x.id === a.id ? { ...x, width, height, max: false } : x)) }
        }
        case "minimise": return { ...s, wins: s.wins.map((w) => (w.id === a.id ? { ...w, min: true } : w)) }
        case "toggleMax": {
            const w = s.wins.find((x) => x.id === a.id)
            return w ? raise(s, a.id, { max: !w.max, min: false }) : s
        }
        case "close": return { ...s, wins: s.wins.filter((w) => w.id !== a.id) }
        case "closeKey": return { ...s, wins: s.wins.filter((w) => w.key !== a.key) }
        case "closeAll": return { ...s, wins: [] }
        case "retarget": {
            // Onto a view another window already shows: that window takes it, and this one goes,
            // leaving the other in its place in the stack (in front when it was the front one).
            const self = s.wins.find((w) => w.id === a.id)
            const other = s.wins.find((w) => w.key === a.spec.key && w.id !== a.id)
            const to = (w: OsWindow) => ({ ...w, key: a.spec.key, title: a.spec.title, app: a.spec.app, target: a.spec.target })
            if (self && other) return { ...s, wins: s.wins.filter((w) => w.id !== a.id).map((w) => (w.id === other.id ? { ...to(w), z: self.z, min: self.min } : w)) }
            return { ...s, wins: s.wins.map((w) => (w.id === a.id ? to(w) : w)) }
        }
        case "minimiseAll": return { ...s, wins: s.wins.map((w) => w.app === "radio" ? w : ({ ...w, min: true })) }
        case "tile": {
            const two = visibleWindows(s.wins).sort((a, b) => b.z - a.z).slice(0, 2)
            if (!two.length) return s
            const half = Math.floor(a.desk.w / two.length)
            const top = a.desk.top ?? 0
            const height = Math.max(MIN_H, a.desk.h - top - DOCK_ROOM - 16)
            const byId = new Map(two.map((w, i) => [w.id, { x: 8 + i * half, y: top + 8, width: Math.max(MIN_W, half - 16), height, max: false }]))
            return { ...s, wins: s.wins.map((w) => (byId.has(w.id) ? { ...w, ...byId.get(w.id) } : w)) }
        }
        case "fit": {
            const top = a.desk.top ?? 0
            let changed = false
            const wins = s.wins.map((w) => {
                if (w.max) return w
                const width = Math.min(w.width, Math.max(MIN_W, a.desk.w - 16))
                const height = Math.min(w.height, Math.max(MIN_H, a.desk.h - top - DOCK_ROOM - 16))
                const x = clamp(w.x, 8, Math.max(8, a.desk.w - width - 8))
                const y = clamp(w.y, top + 8, Math.max(top + 8, a.desk.h - height - DOCK_ROOM))
                if (width === w.width && height === w.height && x === w.x && y === w.y) return w
                changed = true
                return { ...w, width, height, x, y }
            })
            return changed ? { ...s, wins } : s
        }
        case "next": {
            // Bring the back-most visible window to the front: repeated ⌥` cycles through them all.
            const vis = visibleWindows(s.wins)
            if (vis.length < 2) return s
            const back = vis.reduce((a, b) => (a.z < b.z ? a : b))
            return raise(s, back.id)
        }
        case "navigate": return windowsForNavigation(s, a.specs, a.desk, a.exact)
        case "restore": {
            const seq = a.wins.reduce((m, w) => Math.max(m, Number(w.id.replace(/^w/, "")) || 0), 0)
            // A key is one window. Sessions saved before a view became single-window may hold several:
            // keep a visible copy over a minimised one, then the front-most.
            const front = new Map<string, OsWindow>()
            const rank = (w: OsWindow) => [w.min ? 0 : 1, w.z]
            for (const w of a.wins) {
                const kept = front.get(w.key), [visible, z] = rank(w)
                if (!kept || visible > rank(kept)[0] || (visible === rank(kept)[0] && z >= rank(kept)[1])) front.set(w.key, w)
            }
            return compactZ({ top: 0, seq, wins: a.wins.filter((w) => front.get(w.key) === w) })
        }
    }
}

/**
 * The windows after navigating to a URL. A link (push) opens its windows on
 * top of the others; back/forward (pop) makes the visible windows exactly the
 * ones the URL lists, so going back really returns to that set. Minimised
 * windows aren't in URLs and are left alone. Windows that stay keep their
 * geometry.
 */
export function windowsForNavigation(s: WindowsState, specs: readonly WindowSpec[], desk: DeskSize, exact: boolean): WindowsState {
    const keys = new Set(specs.map((x) => x.key))
    const kept = exact ? { ...s, wins: s.wins.filter((w) => w.min || w.app === "radio" || keys.has(w.key)) } : s
    return specs.reduce((acc, spec) => windowsReducer(acc, { type: "open", spec, desk }), kept)
}

export function visibleWindows(wins: readonly OsWindow[]): OsWindow[] {
    // Radio retains a saved lifecycle record, but is a floating utility, not a window.
    return wins.filter((w) => !w.min && w.app !== "radio")
}

/** The focused window: the highest visible one. */
export function frontWindow(wins: readonly OsWindow[]): OsWindow | null {
    const vis = visibleWindows(wins)
    return vis.length ? vis.reduce((a, b) => (a.z > b.z ? a : b)) : null
}

export function useWindows(init: () => WindowsState) {
    const [state, dispatch] = useReducer(windowsReducer, undefined, init)
    const focus = useCallback((id: string) => dispatch({ type: "focus", id }), [])
    const close = useCallback((id: string) => dispatch({ type: "close", id }), [])
    const closeKey = useCallback((key: string) => dispatch({ type: "closeKey", key }), [])
    const minimise = useCallback((id: string) => dispatch({ type: "minimise", id }), [])
    const toggleMax = useCallback((id: string) => dispatch({ type: "toggleMax", id }), [])
    const closeAll = useCallback(() => dispatch({ type: "closeAll" }), [])
    const minimiseAll = useCallback(() => dispatch({ type: "minimiseAll" }), [])
    const next = useCallback(() => dispatch({ type: "next" }), [])
    return { state, wins: state.wins, front: frontWindow(state.wins), dispatch, focus, close, closeKey, minimise, toggleMax, closeAll, minimiseAll, next }
}
