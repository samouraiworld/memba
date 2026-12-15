/**
 * Interactive SVG + HTML Aqua Blueprint Canvas for the Memba OS Ecosystem App.
 *
 * @module os/apps/ecosystem/EcosystemCanvas
 */
import { useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from "react"
import type { NativeViewProps } from "../../native/types"
import { CommunityOnChainDapps } from "./CommunityOnChainDapps"
import type { CanvasLayout, PositionedNode } from "./layout"
import { edgeMatchesLens, LAYER_TITLES, matchesLens, ownerLabel, shortLabel, type ArchifyCommunityDapp, type ArchifyEdge } from "./types"

interface Props {
    layout: CanvasLayout
    communityDapps?: readonly ArchifyCommunityDapp[]
    activeLens: string
    search: string
    selectedId: string | null
    hoveredId: string | null
    onSelect: (id: string | null) => void
    onHover: (id: string | null) => void
    onOpenDirectory: () => void
    onOpenApp: NativeViewProps["openApp"]
    active: boolean
}

const MIN_ZOOM = 0.35
const MAX_ZOOM = 1.5

export function EcosystemCanvas({
    layout,
    communityDapps,
    activeLens,
    search,
    selectedId,
    hoveredId,
    onSelect,
    onHover,
    onOpenDirectory,
    onOpenApp,
    active,
}: Props) {
    const viewportRef = useRef<HTMLDivElement>(null)
    const [zoom, setZoom] = useState(0.8)
    const [pan, setPan] = useState({ x: 18, y: 12 })
    const dragRef = useRef<{ x: number; y: number; px: number; py: number } | null>(null)

    const fitToViewport = useCallback(() => {
        const el = viewportRef.current
        if (!el) return
        const rect = el.getBoundingClientRect()
        if (rect.width < 100 || rect.height < 100) return
        const pad = 28
        const fit = Math.min(
            (rect.width - pad) / layout.width,
            (rect.height - pad) / layout.height,
            1.0,
        )
        const nextZoom = Math.round(Math.max(0.2, fit) * 100) / 100
        const nextX = Math.max(12, Math.round((rect.width - layout.width * nextZoom) / 2))
        const nextY = Math.max(10, Math.round((rect.height - layout.height * nextZoom) / 2))
        setZoom(nextZoom)
        setPan({ x: nextX, y: nextY })
    }, [layout.width, layout.height])

    useEffect(() => {
        fitToViewport()
    }, [fitToViewport])

    // Attach non-passive wheel listener so Ctrl/Cmd+scroll zooms canvas without browser page zoom.
    useEffect(() => {
        const el = viewportRef.current
        if (!el) return
        const onWheel = (e: WheelEvent) => {
            if (!e.ctrlKey && !e.metaKey) return
            e.preventDefault()
            setZoom((z) => Math.round(Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, z + (e.deltaY < 0 ? 0.1 : -0.1))) * 100) / 100)
        }
        el.addEventListener("wheel", onWheel, { passive: false })
        return () => el.removeEventListener("wheel", onWheel)
    }, [])

    const focusId = hoveredId ?? selectedId
    const needle = search.trim().toLowerCase()

    const linkedIds = new Set<string>()
    if (focusId) {
        linkedIds.add(focusId)
        for (const { edge } of layout.edges) {
            if (edge.from === focusId || edge.to === focusId) {
                linkedIds.add(edge.from)
                linkedIds.add(edge.to)
            }
        }
    }

    const isNodeVisible = (p: PositionedNode) => {
        if (!matchesLens(p.node, activeLens)) return false
        if (!needle) return true
        const hay = `${p.node.id} ${p.node.label} ${p.node.summary ?? ""} ${p.node.path ?? ""} ${(p.node.subcomponents ?? []).join(" ")}`.toLowerCase()
        return hay.includes(needle)
    }

    const isEdgeFocused = (edge: ArchifyEdge) => focusId !== null && (edge.from === focusId || edge.to === focusId)

    const clampZoom = (z: number) => Math.round(Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, z)) * 100) / 100

    const handlePointerDown = (e: ReactPointerEvent<HTMLDivElement>) => {
        if ((e.target as HTMLElement).closest("button, a")) return
        dragRef.current = { x: e.clientX, y: e.clientY, px: pan.x, py: pan.y }
        e.currentTarget.setPointerCapture?.(e.pointerId)
    }

    const handlePointerMove = (e: ReactPointerEvent<HTMLDivElement>) => {
        if (!dragRef.current) return
        setPan({
            x: dragRef.current.px + (e.clientX - dragRef.current.x),
            y: dragRef.current.py + (e.clientY - dragRef.current.y),
        })
    }

    const handlePointerUp = (e: ReactPointerEvent<HTMLDivElement>) => {
        if (!dragRef.current) return
        dragRef.current = null
        e.currentTarget.releasePointerCapture?.(e.pointerId)
    }

    const resetView = () => {
        fitToViewport()
    }

    return (
        <div
            ref={viewportRef}
            className="os-eco-viewport"
            data-active={active}
            onPointerDown={handlePointerDown}
            onPointerMove={handlePointerMove}
            onPointerUp={handlePointerUp}
            onPointerCancel={handlePointerUp}
        >
            <div
                className="os-eco-stage"
                style={{
                    width: layout.width,
                    height: layout.height,
                    transform: `translate3d(${pan.x}px, ${pan.y}px, 0) scale(${zoom})`,
                }}
            >
                {/* Architectural Zone Frames */}
                {layout.zones.map((zone) => (
                    <div
                        key={zone.id}
                        className={`os-eco-zone${zone.isCoreHub ? " is-core-hub" : ""}`}
                        data-layer={zone.layer}
                        style={{ left: zone.x, top: zone.y, width: zone.w, height: zone.h }}
                    >
                        <div className="os-eco-zone-head">
                            <span className="os-eco-zone-title">{zone.title}</span>
                            {zone.subtitle && <span className="os-eco-zone-sub os-mono">{zone.subtitle}</span>}
                        </div>
                    </div>
                ))}

                {/* Directed Bezier Dependency Curves */}
                <svg
                    className="os-eco-svg"
                    width={layout.width}
                    height={layout.height}
                    viewBox={`0 0 ${layout.width} ${layout.height}`}
                    aria-hidden="true"
                >
                    <defs>
                        <marker id="eco-arrow" viewBox="0 0 10 10" refX="8" refY="5" markerWidth="6" markerHeight="6" orient="auto-start-reverse">
                            <path d="M 1 1.5 L 8.5 5 L 1 8.5 z" fill="currentColor" />
                        </marker>
                    </defs>
                    {layout.edges.map(({ edge, path }) => {
                        const visible = edgeMatchesLens(edge, activeLens)
                        const focused = isEdgeFocused(edge)
                        const dimmed = !visible || (focusId !== null && !focused)
                        return (
                            <g
                                key={`${edge.from}->${edge.to}`}
                                className={`os-eco-edge${focused ? " is-focused" : ""}${dimmed ? " is-dimmed" : ""}`}
                                data-layer={edge.layer}
                            >
                                <path d={path} markerEnd="url(#eco-arrow)" />
                            </g>
                        )
                    })}
                </svg>

                {/* Interactive Component Cards */}
                {layout.nodes.map((item) => {
                    const { node, x, y, w, h } = item
                    const visible = isNodeVisible(item)
                    const selected = selectedId === node.id
                    const linked = focusId !== null && linkedIds.has(node.id)
                    const dimmed = !visible || (focusId !== null && !linked)
                    const owner = ownerLabel(node)
                    const isMemba = node.id === "samouraiworld/memba" || node.id === "memba-frontend"
                    const badgeText = node.kind === "realm" ? "realm" : (owner ?? (node.path || LAYER_TITLES[node.layer] || node.kind))
                    return (
                        <button
                            key={node.id}
                            type="button"
                            className={`os-eco-node${node.featured || isMemba ? " is-featured" : ""}${node.kind === "core-module" ? " is-core" : ""}${selected ? " is-selected" : ""}${linked && !selected ? " is-linked" : ""}${dimmed ? " is-dimmed" : ""}`}
                            data-layer={node.layer}
                            data-node-id={node.id}
                            aria-pressed={selected}
                            style={{ left: x, top: y, width: w, height: h }}
                            onClick={() => onSelect(selected ? null : node.id)}
                            onMouseEnter={() => onHover(node.id)}
                            onMouseLeave={() => onHover(null)}
                        >
                            <span className="os-eco-node-top">
                                <span className="os-eco-node-name">{shortLabel(node)}</span>
                                <span className="os-eco-node-tag">{badgeText}</span>
                            </span>
                            <span className="os-eco-node-desc">{node.summary || node.path}</span>
                            {Array.isArray(node.subcomponents) && node.subcomponents.length > 0 && (
                                <span className="os-eco-node-subs">
                                    {node.subcomponents.slice(0, 3).map((sub) => (
                                        <code key={sub}>{sub.split("/").pop()}</code>
                                    ))}
                                </span>
                            )}
                        </button>
                    )
                })}

                {/* Top-layer focused edge labels (never clipped under cards) */}
                {focusId !== null && (
                    <svg
                        className="os-eco-svg os-eco-svg-labels"
                        width={layout.width}
                        height={layout.height}
                        viewBox={`0 0 ${layout.width} ${layout.height}`}
                        aria-hidden="true"
                    >
                        {layout.edges.map(({ edge, midX, midY }) => {
                            if (!isEdgeFocused(edge) || !edgeMatchesLens(edge, activeLens)) return null
                            return (
                                <g
                                    key={`lbl:${edge.from}->${edge.to}`}
                                    className="os-eco-edge is-focused"
                                    data-layer={edge.layer}
                                    transform={`translate(${midX.toFixed(1)}, ${midY.toFixed(1)})`}
                                >
                                    <rect x="-86" y="-11" width="172" height="22" rx="11" className="os-eco-edge-pill" />
                                    <text textAnchor="middle" dy="3.5" className="os-eco-edge-text">
                                        {edge.label.length > 28 ? `${edge.label.slice(0, 27)}…` : edge.label}
                                    </text>
                                </g>
                            )
                        })}
                    </svg>
                )}

                {/* Unplaced Registry Callout Strip */}
                {layout.unplacedCount > 0 && (
                    <div
                        className="os-eco-more-bar"
                        style={{ left: layout.moreBar.x, top: layout.moreBar.y, width: layout.moreBar.w }}
                    >
                        <span>
                            <strong>+{layout.unplacedCount}</strong> additional verified public items in the SHA-pinned catalog
                        </span>
                        <button type="button" className="os-eco-more-btn" onClick={onOpenDirectory}>
                            Browse full directory →
                        </button>
                    </div>
                )}

                {/* Subordinate In-Canvas Community On-Chain dApps Zone (~22% smaller cards) */}
                {layout.communityZone && communityDapps && communityDapps.length > 0 && (
                    <CommunityOnChainDapps
                        zone={layout.communityZone}
                        dapps={communityDapps}
                        search={search}
                        dimmed={activeLens !== "all" && activeLens !== "apps-memba"}
                        onOpenApp={onOpenApp}
                    />
                )}
            </div>

            {/* Floating Aqua Zoom Toolbar */}
            <div className="os-eco-zoom" role="toolbar" aria-label="Canvas zoom controls">
                <button type="button" onClick={() => setZoom((z) => clampZoom(z - 0.12))} aria-label="Zoom out">−</button>
                <button type="button" className="os-eco-zoom-pct os-mono" onClick={resetView} title="Reset view">
                    {Math.round(zoom * 100)}%
                </button>
                <button type="button" onClick={() => setZoom((z) => clampZoom(z + 0.12))} aria-label="Zoom in">+</button>
            </div>
        </div>
    )
}
