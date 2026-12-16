/**
 * Pure, deterministic spatial layout for the Memba OS Ecosystem Architecture Canvas.
 *
 * Places the architectural backbone nodes into non-overlapping zone frames with
 * smooth cubic Bezier connectors routed between geometric anchor ports.
 *
 * @module os/apps/ecosystem/layout
 */
import type { ArchifyEdge, ArchifyModel, ArchifyNode, MapId } from "./types"

export interface PositionedNode {
    node: ArchifyNode
    x: number
    y: number
    w: number
    h: number
    zone: string
}

export interface ZoneFrame {
    id: string
    title: string
    subtitle?: string
    layer: string
    x: number
    y: number
    w: number
    h: number
    isCoreHub?: boolean
}

export interface RoutedEdge {
    edge: ArchifyEdge
    path: string
    midX: number
    midY: number
}

export interface CanvasLayout {
    width: number
    height: number
    zones: ZoneFrame[]
    nodes: PositionedNode[]
    edges: RoutedEdge[]
    unplacedCount: number
    moreBar: { x: number; y: number; w: number }
    communityZone?: { x: number; y: number; w: number; h: number }
}

interface Slot {
    x: number
    y: number
    w: number
    h: number
    zone: string
}

const GNO_SLOTS: Record<string, Slot> = {
    // Top zone: Ecosystem Apps & Memba OS (y = 58)
    "samouraiworld/gnolove": { x: 46, y: 58, w: 204, h: 78, zone: "apps" },
    "samouraiworld/gnodaokit": { x: 268, y: 58, w: 204, h: 78, zone: "apps" },
    "samouraiworld/memba": { x: 496, y: 50, w: 248, h: 92, zone: "apps" },
    "onbloc/gnoscan": { x: 768, y: 58, w: 204, h: 78, zone: "apps" },
    "gnoswap-labs/gnoswap": { x: 990, y: 58, w: 204, h: 78, zone: "apps" },

    // Left column: Wallets & Developer SDKs (x = 46)
    "onbloc/adena-wallet": { x: 46, y: 224, w: 220, h: 80, zone: "wallets" },
    "gnolang/gno-js-client": { x: 46, y: 322, w: 220, h: 80, zone: "wallets" },
    "gnoverse/gnopls": { x: 46, y: 420, w: 220, h: 80, zone: "wallets" },
    "gnoverse/gno-mcp": { x: 46, y: 518, w: 220, h: 80, zone: "wallets" },

    // Centerpiece hub: gnolang/gno Core Protocol (x = 326..900, y = 236..584)
    gnoland: { x: 344, y: 254, w: 256, h: 112, zone: "core" },
    gnovm: { x: 626, y: 254, w: 256, h: 112, zone: "core" },
    tm2: { x: 344, y: 406, w: 168, h: 120, zone: "core" },
    "gno-examples": { x: 528, y: 406, w: 170, h: 120, zone: "core" },
    "gno-contribs": { x: 714, y: 406, w: 168, h: 120, zone: "core" },

    // Right column: Validators, Monitoring & Indexing (x = 954)
    "samouraiworld/gnomonitoring": { x: 954, y: 214, w: 240, h: 66, zone: "validators" },
    "samouraiworld/gno-node-supervisor": { x: 954, y: 292, w: 240, h: 66, zone: "validators" },
    "samouraiworld/gno-validator-tools": { x: 954, y: 370, w: 240, h: 66, zone: "validators" },
    "samouraiworld/validator-diagnostics": { x: 954, y: 448, w: 240, h: 66, zone: "validators" },
    "gnolang/tx-indexer": { x: 954, y: 526, w: 240, h: 66, zone: "validators" },
    "gnoverse/gnoreplay": { x: 954, y: 604, w: 240, h: 66, zone: "validators" },
}

const MEMBA_SLOTS: Record<string, Slot> = {
    "memba-frontend": { x: 370, y: 56, w: 380, h: 102, zone: "frontend" },
    "memba-backend": { x: 200, y: 238, w: 320, h: 102, zone: "backend" },
    "memba-auth": { x: 600, y: 238, w: 320, h: 102, zone: "backend" },
    "realm:memba_gov": { x: 56, y: 434, w: 230, h: 86, zone: "realms" },
    "realm:validator_scores": { x: 314, y: 434, w: 230, h: 86, zone: "realms" },
    "realm:memba_appstore_v3": { x: 572, y: 434, w: 230, h: 86, zone: "realms" },
    "realm:memba_arcade_leaderboard_v1": { x: 830, y: 434, w: 234, h: 86, zone: "realms" },
}

function buildCurve(a: PositionedNode, b: PositionedNode): { path: string; midX: number; midY: number } {
    const ax = a.x + a.w / 2
    const ay = a.y + a.h / 2
    const bx = b.x + b.w / 2
    const by = b.y + b.h / 2
    const dx = bx - ax
    const dy = by - ay

    let x1: number
    let y1: number
    let x2: number
    let y2: number
    let c1x: number
    let c1y: number
    let c2x: number
    let c2y: number

    if (Math.abs(dx) > Math.abs(dy) * 1.15) {
        // Horizontal routing
        const dir = dx >= 0 ? 1 : -1
        x1 = dir > 0 ? a.x + a.w : a.x
        y1 = ay
        x2 = dir > 0 ? b.x : b.x + b.w
        y2 = by
        const bend = Math.max(36, Math.abs(x2 - x1) * 0.44)
        c1x = x1 + dir * bend
        c1y = y1
        c2x = x2 - dir * bend
        c2y = y2
    } else {
        // Vertical routing
        const dir = dy >= 0 ? 1 : -1
        x1 = ax
        y1 = dir > 0 ? a.y + a.h : a.y
        x2 = bx
        y2 = dir > 0 ? b.y : b.y + b.h
        const bend = Math.max(32, Math.abs(y2 - y1) * 0.46)
        c1x = x1
        c1y = y1 + dir * bend
        c2x = x2
        c2y = y2 - dir * bend
    }

    // Cubic Bezier midpoint at t = 0.5
    const midX = 0.125 * x1 + 0.375 * c1x + 0.375 * c2x + 0.125 * x2
    const midY = 0.125 * y1 + 0.375 * c1y + 0.375 * c2y + 0.125 * y2

    return {
        path: `M ${x1.toFixed(1)} ${y1.toFixed(1)} C ${c1x.toFixed(1)} ${c1y.toFixed(1)}, ${c2x.toFixed(1)} ${c2y.toFixed(1)}, ${x2.toFixed(1)} ${y2.toFixed(1)}`,
        midX,
        midY,
    }
}

export function computeCanvasLayout(mapId: MapId, model: ArchifyModel): CanvasLayout {
    const slots = mapId === "gno-ecosystem" ? GNO_SLOTS : MEMBA_SLOTS
    const nodeById = new Map<string, ArchifyNode>(model.nodes.map((n) => [n.id, n]))
    const positioned: PositionedNode[] = []
    const posById = new Map<string, PositionedNode>()

    for (const [id, slot] of Object.entries(slots)) {
        const node = nodeById.get(id)
        if (!node) continue
        const item: PositionedNode = { node, ...slot }
        positioned.push(item)
        posById.set(id, item)
    }

    const edges: RoutedEdge[] = []
    for (const edge of model.edges) {
        const from = posById.get(edge.from)
        const to = posById.get(edge.to)
        if (!from || !to) continue
        const curve = buildCurve(from, to)
        edges.push({ edge, ...curve })
    }

    const gnoMeta = model.meta.sources?.gno
    const zones: ZoneFrame[] = mapId === "gno-ecosystem"
        ? [
            { id: "apps", title: "Ecosystem Applications & Memba OS", layer: "apps-memba", x: 24, y: 16, w: 1192, h: 146 },
            { id: "wallets", title: "Wallets & Developer SDKs", layer: "wallets-sdk", x: 24, y: 184, w: 264, h: 436 },
            {
                id: "core",
                title: "gnolang/gno Monorepo Core",
                subtitle: [
                    gnoMeta?.masterCommit ?? "9f71d6e745",
                    gnoMeta?.releaseCandidate ?? "v1.9.0",
                    gnoMeta?.chainId,
                ].filter(Boolean).join(" · "),
                layer: "gno-core",
                x: 318,
                y: 196,
                w: 588,
                h: 362,
                isCoreHub: true,
            },
            { id: "validators", title: "Validators, Monitoring & Indexing", layer: "validators", x: 932, y: 178, w: 284, h: 512 },
        ]
        : [
            { id: "frontend", title: "Layer 1 · Memba OS Desktop Frontend", layer: "frontend", x: 32, y: 20, w: 1056, h: 160 },
            { id: "backend", title: "Layer 2 · Go ConnectRPC Backend & Auth Bridge", layer: "backend", x: 32, y: 202, w: 1056, h: 160 },
            { id: "realms", title: `Layer 3 · Deployed Gno Realms (${model.nodes.filter((n) => n.kind === "realm").length} total)`, layer: "realms", x: 32, y: 386, w: 1056, h: 164, isCoreHub: true },
        ]

    return {
        width: mapId === "gno-ecosystem" ? 1240 : 1120,
        height: mapId === "gno-ecosystem" ? 884 : 644,
        zones,
        nodes: positioned,
        edges,
        unplacedCount: Math.max(0, model.nodes.length - positioned.length),
        moreBar: mapId === "gno-ecosystem"
            ? { x: 318, y: 586, w: 588 }
            : { x: 266, y: 572, w: 588 },
        communityZone: mapId === "gno-ecosystem"
            ? { x: 24, y: 742, w: 1192, h: 122 }
            : undefined,
    }
}
