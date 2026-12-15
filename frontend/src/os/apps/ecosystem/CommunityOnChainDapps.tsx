/**
 * Subordinate in-canvas zone for external community dApps with verified on-chain realms.
 * Rendered inside the Full Ecosystem blueprint stage with extra vertical breathing room
 * and ~22% smaller cards (158x62 vs 204x78) so core protocol layers remain visually dominant.
 */
import { useMemo } from "react"
import type { NativeViewProps } from "../../native/types"
import { safeHttpsUrl, type ArchifyCommunityDapp } from "./types"

interface CommunityOnChainDappsProps {
    zone: { x: number; y: number; w: number; h: number }
    dapps: readonly ArchifyCommunityDapp[]
    search: string
    dimmed?: boolean
    onOpenApp: NativeViewProps["openApp"]
}

export function CommunityOnChainDapps({ zone, dapps, search, dimmed = false, onOpenApp }: CommunityOnChainDappsProps) {
    const needle = search.trim().toLowerCase()
    const matchingIds = useMemo(() => {
        if (!needle) return null
        return new Set(
            dapps.filter((item) => {
                const hay = `${item.name} ${item.category} ${item.network} ${item.description} ${item.realmPath}`.toLowerCase()
                return hay.includes(needle)
            }).map((item) => item.id),
        )
    }, [dapps, needle])

    if (dapps.length === 0) return null

    return (
        <section
            className={`os-eco-community-zone${dimmed ? " is-dimmed" : ""}`}
            style={{ left: zone.x, top: zone.y, width: zone.w, minHeight: zone.h }}
            aria-label="Community dApps published on-chain"
            data-testid="os-ecosystem-community-dapps"
        >
            <div className="os-eco-community-head">
                <div className="os-eco-community-title-row">
                    <h3>Community dApps (On-Chain)</h3>
                    <span className="os-eco-community-badge">External · On-Chain · Unaudited</span>
                    <span className="os-eco-community-count os-mono">
                        {matchingIds ? matchingIds.size : dapps.length}
                    </span>
                </div>
                <button
                    type="button"
                    className="os-eco-community-store"
                    onClick={() => onOpenApp("store")}
                >
                    Open App Store →
                </button>
            </div>

            <div className="os-eco-community-row">
                {dapps.map((item) => {
                    const appHref = safeHttpsUrl(item.appUrl)
                    const realmHref = safeHttpsUrl(item.realmUrl)
                    const isCardDimmed = matchingIds !== null && !matchingIds.has(item.id)
                    return (
                        <article
                            key={item.id}
                            className={`os-eco-community-card${isCardDimmed ? " is-dimmed" : ""}`}
                            title={`${item.name} (${item.network}) · ${item.description} · verified ${item.checkedAt}`}
                        >
                            <div className="os-eco-community-card-top">
                                <span className="os-eco-community-name">{item.name}</span>
                                <span className="os-eco-community-cat">{item.category}</span>
                            </div>
                            <code className="os-eco-community-realm" title={item.realmPath}>
                                {item.realmPath}
                            </code>
                            <div className="os-eco-community-foot">
                                <div className="os-eco-community-links">
                                    {appHref && (
                                        <a href={appHref} target="_blank" rel="noopener noreferrer">
                                            App ↗
                                        </a>
                                    )}
                                    {realmHref && realmHref !== appHref && (
                                        <a href={realmHref} target="_blank" rel="noopener noreferrer">
                                            Realm ↗
                                        </a>
                                    )}
                                </div>
                                {item.isTestnet && (
                                    <span className="os-eco-community-net os-mono">{item.network}</span>
                                )}
                            </div>
                        </article>
                    )
                })}
            </div>
        </section>
    )
}
