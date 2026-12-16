/**
 * Types for the Memba OS Ecosystem Architecture Map (Archify v1 schema).
 *
 * @module os/apps/ecosystem/types
 */

export type MapId = "gno-ecosystem" | "memba-platform"
export type ViewMode = "canvas" | "directory"

export interface ArchifyLens {
    id: string
    label: string
}

export interface ArchifyGenerator {
    name: string
    repository?: string
    version: string
    commit: string
    license: string
}

export interface ArchifySources {
    gno?: {
        repository: string
        url: string
        masterCommit: string
        releaseCandidate: string
        releaseCommit: string
        chainId: string
    }
    gnoloveRegistry?: {
        repository: string
        commit: string
        file: string
        publicOnly: boolean
        count: number
    }
    membaRealms?: {
        repository: string
        commit: string
        file: string
        lastVerified: string
    }
}

export interface ArchifyNode {
    id: string
    label: string
    kind: string
    layer: string
    category?: string
    branch?: string
    path?: string
    summary?: string
    subcomponents?: string[]
    source?: string
    featured?: boolean
    ring?: number
    order?: number
}

export interface ArchifyEdge {
    from: string
    to: string
    label: string
    layer: string
}

export interface ArchifyCommunityDapp {
    id: string
    name: string
    category: string
    network: string
    isTestnet?: boolean
    realmPath: string
    appUrl: string
    realmUrl: string
    checkedAt: string
    description: string
}

export interface ArchifyModel {
    schema: string
    meta: {
        title: string
        subtitle: string
        generator: ArchifyGenerator
        generatedAt: string
        sources?: ArchifySources
        lenses: ArchifyLens[]
    }
    nodes: ArchifyNode[]
    edges: ArchifyEdge[]
    communityDapps?: ArchifyCommunityDapp[]
}

export function safeHttpsUrl(raw?: string): string | null {
    if (!raw) return null
    try {
        const parsed = new URL(raw)
        return parsed.protocol === "https:" ? parsed.toString() : null
    } catch {
        return null
    }
}

export function shortLabel(node: ArchifyNode): string {
    if (node.kind === "core-module" || node.kind === "service" || node.kind === "realm") {
        return node.label
    }
    const parts = node.label.split("/")
    return parts.length === 2 ? parts[1] : node.label
}

export function ownerLabel(node: ArchifyNode): string | null {
    if (node.kind !== "repository") return null
    const parts = node.label.split("/")
    return parts.length === 2 ? parts[0] : null
}

export const LAYER_TITLES: Record<string, string> = {
    "gno-core": "gnolang/gno Core",
    validators: "Validators & Ops",
    "wallets-sdk": "Wallets & SDK",
    "apps-memba": "Apps & Memba OS",
    frontend: "Memba OS Shell",
    backend: "Backend & Identity",
    realms: "Deployed Realms",
}

export function matchesLens(node: ArchifyNode, lens: string): boolean {
    if (lens === "all") return true
    if (lens === "samourai") {
        return node.category === "samourai" || node.id.startsWith("samouraiworld/")
    }
    return node.layer === lens
}

export function edgeMatchesLens(edge: ArchifyEdge, lens: string): boolean {
    if (lens === "all") return true
    if (lens === "samourai") {
        return edge.from.startsWith("samouraiworld/") || edge.to.startsWith("samouraiworld/")
    }
    return edge.layer === lens
}
