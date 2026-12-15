/**
 * Compact strip of external community dApps with verified on-chain realms,
 * displayed beneath the core architecture map with lower visual weight and
 * explicit unaudited/external provenance.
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
    search: string
    onOpenApp: NativeViewProps["openApp"]
}

export function CommunityOnChainDapps({ search, onOpenApp }: CommunityOnChainDappsProps) {
    const items = useMemo(() => {
        const needle = search.trim().toLowerCase()
        if (!needle) return ONCHAIN_COMMUNITY_DAPPS
        return ONCHAIN_COMMUNITY_DAPPS.filter((item) => {
            const hay = `${item.name} ${item.category} ${item.description} ${item.realm.path}`.toLowerCase()
            return hay.includes(needle)
        })
    }, [search])

    return (
        <section
            className="os-eco-community"
            aria-label="Community dApps published on-chain"
            data-testid="os-ecosystem-community-dapps"
        >
            <div className="os-eco-community-head">
                <div className="os-eco-community-title-row">
                    <h3>Community dApps (On-Chain)</h3>
                    <span className="os-eco-community-badge">External · On-Chain · Unaudited</span>
                    <span className="os-eco-community-count os-mono">{items.length}</span>
                </div>
                <button
                    type="button"
                    className="os-eco-community-store"
                    onClick={() => onOpenApp("store")}
                >
                    Open App Store →
                </button>
            </div>
            <p className="os-eco-community-note">
                Independent community applications whose realm source has been verified on-chain. Listed separately from core protocol infrastructure; never an audit or endorsement.
            </p>

            {items.length === 0 ? (
                <p className="os-eco-community-empty">No on-chain community dApps match “{search}”.</p>
            ) : (
                <div className="os-eco-community-grid">
                    {items.map((item) => {
                        const appHref = safeHttpsUrl(item.url)
                        const realmHref = safeHttpsUrl(item.realm.url)
                        return (
                            <article key={item.id} className="os-eco-community-card">
                                <div className="os-eco-community-card-top">
                                    <span className="os-eco-community-name">{item.name}</span>
                                    <span className="os-eco-community-cat">{item.category}</span>
                                </div>
                                <code className="os-eco-community-realm" title={item.realm.path}>
                                    {item.realm.path}
                                </code>
                                <p className="os-eco-community-desc">{item.description}</p>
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
                                    <span className="os-eco-community-checked os-mono">
                                        {item.evidence.checkedAt}
                                    </span>
                                </div>
                            </article>
                        )
                    })}
                </div>
            )}
        </section>
    )
}
