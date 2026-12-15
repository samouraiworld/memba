/**
 * Subordinate in-canvas zone for external community dApps with verified on-chain realms.
 * Rendered inside the Full Ecosystem blueprint stage with extra vertical breathing room
 * and 20% smaller cards (164x62 vs 204x78) so core protocol layers remain visually dominant.
 */
import { useMemo } from "react"
import { ECOSYSTEM_PROJECTS, type EcosystemProject } from "../../../lib/ecosystemDirectory"
import type { NativeViewProps } from "../../native/types"

type OnChainCommunityDapp = EcosystemProject & {
    realm: NonNullable<EcosystemProject["realm"]>
}

function isVerifiedOnChainDapp(project: EcosystemProject): project is OnChainCommunityDapp {
    return project.kind === "app" && Boolean(project.realm?.path) && Boolean(project.realm?.url)
}

function safeHttpsUrl(raw: string): string | null {
    try {
        const parsed = new URL(raw)
        return parsed.protocol === "https:" ? parsed.toString() : null
    } catch {
        return null
    }
}

const ONCHAIN_COMMUNITY_DAPPS: readonly OnChainCommunityDapp[] =
    ECOSYSTEM_PROJECTS.filter(isVerifiedOnChainDapp)

interface CommunityOnChainDappsProps {
    zone: { x: number; y: number; w: number; h: number }
    search: string
    dimmed?: boolean
    onOpenApp: NativeViewProps["openApp"]
}

export function CommunityOnChainDapps({ zone, search, dimmed = false, onOpenApp }: CommunityOnChainDappsProps) {
    const needle = search.trim().toLowerCase()
    const matchingIds = useMemo(() => {
        if (!needle) return null
        return new Set(
            ONCHAIN_COMMUNITY_DAPPS.filter((item) => {
                const hay = `${item.name} ${item.category} ${item.description} ${item.realm.path}`.toLowerCase()
                return hay.includes(needle)
            }).map((item) => item.id),
        )
    }, [needle])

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
                        {matchingIds ? matchingIds.size : ONCHAIN_COMMUNITY_DAPPS.length}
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
                {ONCHAIN_COMMUNITY_DAPPS.map((item) => {
                    const appHref = safeHttpsUrl(item.url)
                    const realmHref = safeHttpsUrl(item.realm.url)
                    const isCardDimmed = matchingIds !== null && !matchingIds.has(item.id)
                    return (
                        <article
                            key={item.id}
                            className={`os-eco-community-card${isCardDimmed ? " is-dimmed" : ""}`}
                            title={`${item.name} · verified ${item.evidence.checkedAt}`}
                        >
                            <div className="os-eco-community-card-top">
                                <span className="os-eco-community-name">{item.name}</span>
                                <span className="os-eco-community-cat">{item.category}</span>
                            </div>
                            <code className="os-eco-community-realm" title={item.realm.path}>
                                {item.realm.path}
                            </code>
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
                        </article>
                    )
                })}
            </div>
        </section>
    )
}
