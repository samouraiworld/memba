/**
 * Aqua Glass Inspector panel for the Memba OS Ecosystem Architecture Map.
 *
 * @module os/apps/ecosystem/EcosystemInspector
 */
import type { OsAppId } from "../../apps"
import { LAYER_TITLES, safeHttpsUrl, shortLabel, type ArchifyEdge, type ArchifyModel, type ArchifyNode } from "./types"

interface Props {
    model: ArchifyModel
    node: ArchifyNode | null
    onSelectNode: (id: string | null) => void
    onOpenApp: (app: OsAppId) => void
}

const NODE_TO_OS_APP: Record<string, { app: OsAppId; label: string }> = {
    "samouraiworld/gnolove": { app: "devreport", label: "Open Dev Report" },
    "samouraiworld/gnomonitoring": { app: "validators", label: "Open Validators" },
    "samouraiworld/gnodaokit": { app: "daos", label: "Open DAOs" },
    "realm:memba_gov": { app: "daos", label: "Open DAOs" },
    "realm:validator_scores": { app: "validators", label: "Open Validators" },
    "realm:memba_appstore_v3": { app: "store", label: "Open App Store" },
    "realm:memba_arcade_leaderboard_v1": { app: "arcade", label: "Open Arcade" },
}

export function EcosystemInspector({ model, node, onSelectNode, onOpenApp }: Props) {
    if (!node) {
        const coreCount = model.nodes.filter((n) => n.kind === "core-module").length
        const gno = model.meta.sources?.gno
        const reg = model.meta.sources?.gnoloveRegistry
        return (
            <aside className="os-eco-inspector" aria-label="Ecosystem overview">
                <div className="os-eco-ins-head">
                    <span className="os-eco-ins-kicker">Architecture Overview</span>
                </div>
                <h3 className="os-eco-ins-title">{model.meta.title}</h3>
                <p className="os-eco-ins-summary">{model.meta.subtitle}</p>

                <div className="os-eco-ins-stats">
                    <div className="os-eco-ins-stat">
                        <span className="os-eco-ins-stat-v os-mono">{model.nodes.length}</span>
                        <span className="os-eco-ins-stat-l">Components</span>
                    </div>
                    <div className="os-eco-ins-stat">
                        <span className="os-eco-ins-stat-v os-mono">{model.edges.length}</span>
                        <span className="os-eco-ins-stat-l">Relations</span>
                    </div>
                    {coreCount > 0 && (
                        <div className="os-eco-ins-stat">
                            <span className="os-eco-ins-stat-v os-mono">{coreCount}</span>
                            <span className="os-eco-ins-stat-l">Core modules</span>
                        </div>
                    )}
                </div>

                <div className="os-eco-ins-section">
                    <span className="os-eco-ins-label">Legend</span>
                    <ul className="os-eco-legend">
                        <li data-layer="gno-core"><i />gnolang/gno Core & Realms</li>
                        <li data-layer="apps-memba"><i />Ecosystem Apps & Memba OS</li>
                        <li data-layer="wallets-sdk"><i />Wallets & Developer SDKs</li>
                        <li data-layer="validators"><i />Validators, Monitoring & Indexing</li>
                    </ul>
                </div>

                <div className="os-eco-ins-section">
                    <span className="os-eco-ins-label">Verified Sources</span>
                    <dl className="os-eco-facts os-mono">
                        {gno && (
                            <>
                                <dt>gnolang/gno</dt>
                                <dd>{gno.masterCommit} ({gno.releaseCandidate})</dd>
                            </>
                        )}
                        {reg && (
                            <>
                                <dt>gnolove allowlist</dt>
                                <dd>{reg.commit} · {reg.count} public repos</dd>
                            </>
                        )}
                        <dt>Schema</dt>
                        <dd>{model.meta.generator.name} v{model.meta.generator.version}</dd>
                    </dl>
                </div>

                <p className="os-eco-ins-tip">
                    Click any component on the canvas to illuminate its upstream and downstream dependencies. Drag to pan; hold Cmd/Ctrl + scroll to zoom.
                </p>
            </aside>
        )
    }

    const outgoing: ArchifyEdge[] = model.edges.filter((e) => e.from === node.id)
    const incoming: ArchifyEdge[] = model.edges.filter((e) => e.to === node.id)
    const nodeById = new Map(model.nodes.map((n) => [n.id, n]))
    const href = safeHttpsUrl(node.source)
    const osAction = NODE_TO_OS_APP[node.id]

    return (
        <aside className="os-eco-inspector" aria-label={`Details for ${node.label}`}>
            <div className="os-eco-ins-head">
                <span className="os-eco-ins-pill" data-layer={node.layer}>
                    {LAYER_TITLES[node.layer] || node.layer}
                </span>
                <button type="button" className="os-eco-ins-close" onClick={() => onSelectNode(null)} aria-label="Clear selection">
                    Clear
                </button>
            </div>

            <h3 className="os-eco-ins-title">{node.label}</h3>
            {node.path && <code className="os-eco-ins-path os-mono">{node.path}</code>}
            {node.summary && <p className="os-eco-ins-summary">{node.summary}</p>}

            <div className="os-eco-ins-actions">
                {href && (
                    <a className="os-eco-btn os-eco-btn-primary" href={href} target="_blank" rel="noopener noreferrer">
                        View source ↗
                    </a>
                )}
                {osAction && (
                    <button type="button" className="os-eco-btn" onClick={() => onOpenApp(osAction.app)}>
                        {osAction.label}
                    </button>
                )}
            </div>

            {Array.isArray(node.subcomponents) && node.subcomponents.length > 0 && (
                <div className="os-eco-ins-section">
                    <span className="os-eco-ins-label">Key packages</span>
                    <div className="os-eco-ins-chips">
                        {node.subcomponents.map((sub) => (
                            <code key={sub} className="os-mono">{sub}</code>
                        ))}
                    </div>
                </div>
            )}

            {outgoing.length > 0 && (
                <div className="os-eco-ins-section">
                    <span className="os-eco-ins-label">Depends on / interacts with ({outgoing.length})</span>
                    <ul className="os-eco-rel-list">
                        {outgoing.map((e) => {
                            const target = nodeById.get(e.to)
                            return (
                                <li key={`${e.from}->${e.to}`}>
                                    <button type="button" className="os-eco-rel-btn" onClick={() => onSelectNode(e.to)}>
                                        <span className="os-eco-rel-target">→ {target ? shortLabel(target) : e.to}</span>
                                        <span className="os-eco-rel-note">{e.label}</span>
                                    </button>
                                </li>
                            )
                        })}
                    </ul>
                </div>
            )}

            {incoming.length > 0 && (
                <div className="os-eco-ins-section">
                    <span className="os-eco-ins-label">Used by ({incoming.length})</span>
                    <ul className="os-eco-rel-list">
                        {incoming.map((e) => {
                            const src = nodeById.get(e.from)
                            return (
                                <li key={`${e.from}->${e.to}`}>
                                    <button type="button" className="os-eco-rel-btn" onClick={() => onSelectNode(e.from)}>
                                        <span className="os-eco-rel-target">← {src ? shortLabel(src) : e.from}</span>
                                        <span className="os-eco-rel-note">{e.label}</span>
                                    </button>
                                </li>
                            )
                        })}
                    </ul>
                </div>
            )}

            {outgoing.length === 0 && incoming.length === 0 && (
                <p className="os-eco-ins-tip">
                    Verified public repository from the pinned gnolove Dev Report allowlist ({node.category || node.kind}).
                </p>
            )}
        </aside>
    )
}
