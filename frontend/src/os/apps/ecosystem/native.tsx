/**
 * Memba OS · Ecosystem Architecture App (/os/ecosystem).
 *
 * Interactive Aqua Glass visualization of the gnolang/gno core monorepo,
 * verified public Gno ecosystem repositories, and Memba OS internals.
 * Backed solely by SHA-pinned Archify JSON snapshots (zero external fetches).
 *
 * @module os/apps/ecosystem/native
 */
import { useEffect, useMemo, useState } from "react"
import type { NativeViewProps } from "../../native/types"
import gnoEcosystemData from "./data/gno-ecosystem.architecture.json"
import membaPlatformData from "./data/memba-platform.architecture.json"
import { EcosystemCanvas } from "./EcosystemCanvas"
import { EcosystemInspector } from "./EcosystemInspector"
import { CommunityOnChainDapps } from "./CommunityOnChainDapps"
import { computeCanvasLayout } from "./layout"
import {
    LAYER_TITLES,
    matchesLens,
    ownerLabel,
    shortLabel,
    type ArchifyModel,
    type ArchifyNode,
    type MapId,
    type ViewMode,
} from "./types"
import "./ecosystem.css"

const MODELS: Record<MapId, ArchifyModel> = {
    "gno-ecosystem": gnoEcosystemData as ArchifyModel,
    "memba-platform": membaPlatformData as ArchifyModel,
}

export default function EcosystemApp({ section, active, openApp }: NativeViewProps) {
    const initialMap: MapId = section === "memba" || section === "platform" ? "memba-platform" : "gno-ecosystem"
    const [mapId, setMapId] = useState<MapId>(initialMap)
    const [viewMode, setViewMode] = useState<ViewMode>("canvas")
    const [activeLens, setActiveLens] = useState<string>("all")
    const [search, setSearch] = useState<string>("")
    const [selectedId, setSelectedId] = useState<string | null>(null)
    const [hoveredId, setHoveredId] = useState<string | null>(null)

    const model = MODELS[mapId]
    const layout = useMemo(() => computeCanvasLayout(mapId, model), [mapId, model])

    useEffect(() => {
        if (!active) return
        const onKey = (ev: KeyboardEvent) => {
            if (ev.key === "Escape") setSelectedId(null)
        }
        window.addEventListener("keydown", onKey)
        return () => window.removeEventListener("keydown", onKey)
    }, [active])

    const switchMap = (next: MapId) => {
        setMapId(next)
        setActiveLens("all")
        setSelectedId(null)
        setHoveredId(null)
    }

    const filteredNodes = useMemo(() => {
        const needle = search.trim().toLowerCase()
        return model.nodes.filter((n) => {
            if (!matchesLens(n, activeLens)) return false
            if (!needle) return true
            const hay = `${n.id} ${n.label} ${n.summary ?? ""} ${n.path ?? ""} ${n.category ?? ""} ${(n.subcomponents ?? []).join(" ")}`.toLowerCase()
            return hay.includes(needle)
        })
    }, [model, activeLens, search])

    const groupedFiltered = useMemo(() => {
        const groups = new Map<string, ArchifyNode[]>()
        for (const n of filteredNodes) {
            const key = n.layer || "other"
            const list = groups.get(key)
            if (list) list.push(n)
            else groups.set(key, [n])
        }
        return Array.from(groups.entries())
    }, [filteredNodes])

    const selectedNode = useMemo(
        () => (selectedId ? model.nodes.find((n) => n.id === selectedId) ?? null : null),
        [model, selectedId],
    )

    const gnoSource = model.meta.sources?.gno
    const regSource = model.meta.sources?.gnoloveRegistry
    const standaloneHref = mapId === "gno-ecosystem" ? "/maps/gno-ecosystem.html" : "/maps/memba-platform.html"

    return (
        <div className="os-eco" data-testid="os-ecosystem-app">
            {/* Top Aqua Control Bar */}
            <header className="os-eco-header">
                <div className="os-eco-header-left">
                    <div className="os-eco-segm" role="group" aria-label="Architecture map">
                        <button
                            type="button"
                            aria-pressed={mapId === "gno-ecosystem"}
                            onClick={() => switchMap("gno-ecosystem")}
                        >
                            Gno Ecosystem
                        </button>
                        <button
                            type="button"
                            aria-pressed={mapId === "memba-platform"}
                            onClick={() => switchMap("memba-platform")}
                        >
                            Memba Platform
                        </button>
                    </div>

                    <div className="os-eco-segm" role="group" aria-label="Display mode">
                        <button
                            type="button"
                            aria-pressed={viewMode === "canvas"}
                            onClick={() => setViewMode("canvas")}
                        >
                            Architecture
                        </button>
                        <button
                            type="button"
                            aria-pressed={viewMode === "directory"}
                            onClick={() => setViewMode("directory")}
                        >
                            Directory ({filteredNodes.length})
                        </button>
                    </div>
                </div>

                <div className="os-eco-header-right">
                    <input
                        type="search"
                        className="os-eco-search"
                        value={search}
                        onChange={(e) => setSearch(e.target.value)}
                        placeholder="Filter repos, modules, realms…"
                        aria-label="Filter ecosystem components"
                    />
                </div>
            </header>

            {/* Architecture Lens Chips */}
            <nav className="os-eco-lenses" aria-label="Architecture lenses">
                {model.meta.lenses.map((lens) => {
                    const count = model.nodes.filter((n) => matchesLens(n, lens.id)).length
                    return (
                        <button
                            key={lens.id}
                            type="button"
                            className="os-eco-chip"
                            aria-pressed={activeLens === lens.id}
                            onClick={() => setActiveLens(lens.id)}
                        >
                            <span>{lens.label}</span>
                            <span className="os-eco-chip-count">{count}</span>
                        </button>
                    )
                })}
            </nav>

            {/* Main Split Body */}
            <div className="os-eco-body">
                {viewMode === "canvas" ? (
                    <div className="os-eco-main">
                        <EcosystemCanvas
                            layout={layout}
                            activeLens={activeLens}
                            search={search}
                            selectedId={selectedId}
                            hoveredId={hoveredId}
                            onSelect={setSelectedId}
                            onHover={setHoveredId}
                            onOpenDirectory={() => setViewMode("directory")}
                            active={active}
                        />
                        {mapId === "gno-ecosystem" && (
                            <CommunityOnChainDapps search={search} onOpenApp={openApp} />
                        )}
                    </div>
                ) : (
                    <div className="os-eco-dir" role="region" aria-label="Component directory">
                        {groupedFiltered.length === 0 ? (
                            <p className="os-sub">No components match “{search}”.</p>
                        ) : (
                            groupedFiltered.map(([layer, nodes]) => (
                                <section key={layer} className="os-eco-dir-group" data-layer={layer}>
                                    <div className="os-eco-dir-head">
                                        <span>{LAYER_TITLES[layer] || layer}</span>
                                        <span className="os-mono">{nodes.length}</span>
                                    </div>
                                    <div className="os-eco-dir-grid">
                                        {nodes.map((n) => {
                                            const owner = ownerLabel(n)
                                            return (
                                                <button
                                                    key={n.id}
                                                    type="button"
                                                    className="os-eco-dir-card"
                                                    data-layer={n.layer}
                                                    aria-pressed={selectedId === n.id}
                                                    onClick={() => setSelectedId(n.id)}
                                                >
                                                    <span className="os-eco-node-top">
                                                        <span className="os-eco-node-name">{shortLabel(n)}</span>
                                                        <span className="os-eco-node-tag">{owner ?? (n.category || n.kind)}</span>
                                                    </span>
                                                    <span className="os-eco-node-desc">{n.summary || n.path}</span>
                                                </button>
                                            )
                                        })}
                                    </div>
                                </section>
                            ))
                        )}
                    </div>
                )}

                <EcosystemInspector
                    model={model}
                    node={selectedNode}
                    onSelectNode={setSelectedId}
                    onOpenApp={openApp}
                />
            </div>

            {/* Provenance Footer */}
            <footer className="os-eco-footer">
                <span className="os-mono">
                    {gnoSource ? `gnolang/gno@${gnoSource.masterCommit} (${gnoSource.releaseCandidate})` : "gnolang/gno"}
                    {regSource ? ` · gnolove@${regSource.commit} (${regSource.count} public repos)` : ""}
                    {` · ${model.meta.generator.name} v${model.meta.generator.version} (${model.meta.generator.license})`}
                </span>
                <a href={standaloneHref} target="_blank" rel="noopener noreferrer">
                    Standalone map ↗
                </a>
            </footer>
        </div>
    )
}
