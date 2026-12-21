/**
 * Memba OS app registry — every Memba route belongs to exactly one app, or to
 * the system list. apps.test.ts reads the route table (App.tsx, routes/networkRoutes.tsx) and fails if a route is added
 * without a home here, so the desktop can never silently lose a page.
 *
 * Route strings are relative to /:network, exactly as the route table writes them;
 * nested routes carry their parent (gnolove/report).
 *
 * @module os/apps
 */
import type { ChainFamily } from "../lib/chain/types"
import { NOTES_ENABLED } from "../lib/notes/config"

/** When an app gets its native window layout. Until then its routes open as pages in a window. */
export type AppTier = "mvp" | "v1.1" | "v1.2" | "v1.3"

export type OsAppId =
    | "radio" | "daos" | "wallet" | "multisig" | "feed" | "live" | "store" | "arcade" | "validators" | "settings"
    | "tokens" | "nft" | "market" | "quests" | "explorer" | "usage" | "profile" | "news" | "devreport" | "ecosystem" | "terminal" | "learn" | "meet" | "notes"

export interface OsApp {
    id: OsAppId
    name: string
    /** URL segment: /os/<slug> */
    slug: string
    summary: string
    tier: AppTier
    /** Tile gradient, from → to. */
    tint: readonly [string, string]
    /** Shown in the dock by default. */
    dock: boolean
    routes: readonly string[]
    /** The network families the app works on. Omitted: gno.land only (most apps read Gno realms). */
    chains?: readonly ChainFamily[]
}

export const REGISTERED_OS_APPS: readonly OsApp[] = [
    { id: "radio", name: "Radio", slug: "radio", summary: "Listen to Gno Radio live on Onyx", tier: "mvp", tint: ["#627EF8", "#4249B8"], dock: false, routes: [] },
    { id: "daos", name: "DAOs", slug: "daos", summary: "Browse, create and govern DAOs", tier: "mvp", tint: ["#5B7CFA", "#3D5BE0"], dock: true,
      routes: ["dao", "dao/create", "dao/*", "organizations", "candidature"] },
    { id: "wallet", name: "Wallet", slug: "wallet", summary: "Balances, send, receive, history", tier: "mvp", tint: ["#2FC08E", "#12A07A"], dock: true,
      routes: ["tx/:id"] },
    { id: "multisig", name: "Multisig", slug: "multisig", summary: "Shared accounts that need several signatures", tier: "mvp", tint: ["#9C7CF5", "#7654E8"], dock: true,
      routes: ["multisig", "create", "import", "multisig/:address", "multisig/:address/propose"], chains: ["gno", "evm"] },
    { id: "feed", name: "Feed", slug: "feed", summary: "Posts, threads and moderation", tier: "mvp", tint: ["#FF9A62", "#F0703F"], dock: true,
      routes: ["feed", "feed/post/:id", "feed/user/:address", "feed/mod", "feed/transparency"] },
    { id: "live", name: "Live", slug: "live", summary: "Recent on-chain activity", tier: "mvp", tint: ["#34BBAA", "#227C9D"], dock: false,
      routes: [] },
    { id: "store", name: "App Store", slug: "store", summary: "On-chain app listings, submissions, extensions", tier: "mvp", tint: ["#46B8F0", "#1E90D8"], dock: true,
      routes: ["apps/*", "apps/submit", "apps/review", "apps/my-submissions", "extensions"] },
    { id: "arcade", name: "Arcade", slug: "arcade", summary: "Four playable games and daily challenges", tier: "mvp", tint: ["#F46BA0", "#D9467E"], dock: true,
      routes: ["game", "game/space-invaders", "game/barricade", "game/connect4", "game/connect4/:id"] },
    { id: "validators", name: "Validators", slug: "validators", summary: "Validator set and monitoring", tier: "mvp", tint: ["#4A5368", "#232836"], dock: true,
      routes: ["validators", "validators/hacker", "validators/valoper/:operatorAddress", "validators/:address"] },
    { id: "settings", name: "Settings", slug: "settings", summary: "Desktop, notifications and alerts, safety, network, account", tier: "mvp", tint: ["#A9B1C2", "#7E879A"], dock: false,
      routes: ["settings", "alerts"], chains: ["gno", "evm"] },
    { id: "tokens", name: "Tokens", slug: "tokens", summary: "Create and hold GRC20 tokens", tier: "v1.1", tint: ["#F2B544", "#E08A1E"], dock: false,
      routes: ["tokens", "tokens/:symbol", "create-token"] },
    { id: "nft", name: "NFT", slug: "nft", summary: "Browse Launchpad NFT collections", tier: "v1.1", tint: ["#EC6FCF", "#A34FE0"], dock: false,
      routes: ["nft", "nft/create", "nft/create/advanced", "nft/collection/:creator/:slug", "nft/token/:creator/:slug/:tokenId", "nft/creator",
          "nft/creator/:address", "nft/studio", "nft/studio/:creator/:slug", "nft/:realmPath"] },
    { id: "market", name: "Market", slug: "market", summary: "Hire with milestone escrow", tier: "v1.1", tint: ["#5AA9FF", "#6B5BFA"], dock: false,
      routes: ["marketplace/*", "services"] },
    { id: "quests", name: "Quests", slug: "quests", summary: "Quests, XP, ranks and the XP leaderboard", tier: "v1.1", tint: ["#7AD36B", "#2FA35A"], dock: false,
      routes: ["quests", "quests/:questId", "quest-admin", "points", "leaderboard"] },
    { id: "explorer", name: "Explorer", slug: "explorer", summary: "Realm directory and on-chain explorer", tier: "v1.1", tint: ["#5AC8C8", "#2E8C9C"], dock: false,
      routes: ["directory", "explorer/*"] },
    { id: "usage", name: "Usage", slug: "usage", summary: "Chain and realm activity: calls, gas, fees, storage", tier: "v1.1", tint: ["#F5B657", "#D9822B"], dock: false,
      routes: ["usage"] },
    { id: "profile", name: "Profile", slug: "profile", summary: "Your profile and other people’s", tier: "v1.1", tint: ["#8E9BB5", "#56627C"], dock: false,
      routes: ["profile", "profile/:address", "u/:username"] },
    { id: "news", name: "News", slug: "news", summary: "Blog and changelog", tier: "v1.1", tint: ["#FF7A7A", "#E0463B"], dock: false,
      routes: ["blog", "blog/:slug", "changelogs"], chains: ["gno", "evm"] },
    { id: "devreport", name: "Dev Report", slug: "dev-report", summary: "Gno development activity: contributors, teams, reports", tier: "v1.2", tint: ["#6D8BFF", "#2B4FD8"], dock: false,
      routes: ["gnolove", "gnolove/repositories", "gnolove/report", "gnolove/notable-prs", "gnolove/analytics", "gnolove/contributor/:login", "gnolove/teams",
          "gnolove/teams/:teamName", "gnolove/reports", "gnolove/milestone"] },
    { id: "ecosystem", name: "Ecosystem", slug: "ecosystem", summary: "Interactive architecture map of gnolang/gno and Memba", tier: "v1.2", tint: ["#4C6EF5", "#1E9B78"], dock: false,
      routes: [] },
    { id: "terminal", name: "Terminal", slug: "terminal", summary: "Explore the chain and edit Gno drafts", tier: "v1.3", tint: ["#2B3040", "#0F1117"], dock: false,
      routes: [] },
    { id: "learn", name: "Learn", slug: "learn", summary: "PeerDev lessons for building on Gno", tier: "v1.3", tint: ["#446A9F", "#263F69"], dock: false,
      routes: [] },
    { id: "meet", name: "Meet", slug: "meet", summary: "Start or join a video meeting", tier: "v1.3", tint: ["#3684C7", "#17496C"], dock: false,
      routes: [], chains: ["gno", "evm"] },
    { id: "notes", name: "Notes", slug: "notes", summary: "Read public notes and discuss them", tier: "v1.3", tint: ["#D7B85F", "#A17D2E"], dock: false, routes: [] },
] as const

export const OS_APPS: readonly OsApp[] = REGISTERED_OS_APPS.filter(app => app.id !== "notes" || NOTES_ENABLED)

/** Routes that aren't an app: the desktop itself, redirects, callbacks and retired previews. */
export const OS_SYSTEM_ROUTES: readonly { route: string; handling: string }[] = [
    { route: "/", handling: "The desktop" },
    { route: "/:network", handling: "The desktop, on that network" },
    { route: "dashboard", handling: "The desktop (dashboard cards become widgets)" },
    { route: "github/callback", handling: "GitHub link callback: a page with no window, which returns to the Profile window" },
    { route: "feedback", handling: "The Send feedback window (/os/feedback), from the start menu" },
    { route: "weighted-dao/*", handling: "The weighted DAO's folder window (/os/dao/<name>), never a page in the DAOs app" },
    { route: "marketplace-v2-preview", handling: "Dropped: preview route, not carried over" },
    { route: "*", handling: "A not-found window that offers search" },
]

const BY_ID = new Map(REGISTERED_OS_APPS.map((app) => [app.id, app]))

export function getApp(id: OsAppId): OsApp {
    const app = BY_ID.get(id)
    if (!app) throw new Error(`Unknown Memba OS app: ${id}`)
    return app
}

/** The app that owns a route string (as written in the route table), if any. */
export function appForRoute(route: string): OsApp | undefined {
    return OS_APPS.find((app) => app.routes.includes(route))
}

export const DOCK_APPS: readonly OsApp[] = OS_APPS.filter((app) => app.dock)

/** Whether `app` works on networks of this family. Every app runs on gno.land; on EVM, only those that say so. */
export function runsOn(app: OsApp, family: ChainFamily): boolean {
    return family !== "evm" || (app.chains?.includes("evm") ?? false)
}

/** The apps of `apps` offered on a network of this family: all of them on gno.land. */
export function appsOn(apps: readonly OsApp[], family: ChainFamily): readonly OsApp[] {
    return family === "evm" ? apps.filter((app) => runsOn(app, family)) : apps
}
