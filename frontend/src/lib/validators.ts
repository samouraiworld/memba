import type { MonitoringValidatorData, MonitoringIncident } from "./gnomonitoring"
import { ValidatorHealthStatus } from "./validatorHealth"
import type { ValidatorHealthMeta } from "./validatorHealth"
import { hexToBech32 } from "./dao/realmAddress"
import { fetchValoperListPaged } from "./valopers"
import { GNO_CHAIN_ID, getExplorerBaseUrl } from "./config"
import { resilientRpcCall, directRpcCall, getRpcUrlsInOrder, excludeRpcEndpoint } from "./rpcFallback"
import { isRealMoniker } from "./gnomonitoring"

// ── Types ─────────────────────────────────────────────────────

export interface ValidatorInfo {
    /** Hex-encoded address (from consensus) */
    address: string
    /** Bech32 gno address (derived from hex address via hexToBech32) */
    gnoAddr: string
    /** Human-readable name / moniker (from gnomonitoring) */
    moniker: string
    /** Base64-encoded public key */
    pubkey: string
    /** Public key type (e.g. "tendermint/PubKeyEd25519") */
    pubkeyType: string
    /** Voting power weight */
    votingPower: number
    /** Voting power as percentage of total */
    powerPercent: number
    /** Rank by voting power (1 = highest) */
    rank: number
    /** Whether this validator is in the active set */
    active: boolean
    /** Proposer priority (affects block proposal order) */
    proposerPriority: number
    /** Participation rate % (from gnomonitoring, 0-100) */
    participationRate: number | null
    /** Uptime % (from gnomonitoring, 0-100) */
    uptimePercent: number | null
    /** Gnoweb profile URL (derived from gnoAddr) */
    profileUrl: string
    /** Last N block signatures (true = signed, false = missed). Most recent first. */
    lastBlockSignatures: boolean[]
    /** Validator start time (ISO string, from valopers registration) */
    startTime: string
    /** Computed health status (v2.17.0) */
    healthStatus: ValidatorHealthStatus
    /** Health metadata — reason, latest incident info (v2.17.0) */
    healthMeta: ValidatorHealthMeta | null
    /** Total missed blocks this period from gnomonitoring (v2.17.0) */
    missedBlocks: number | null
    /** Recent incidents from gnomonitoring (v2.17.0) */
    incidents: MonitoringIncident[]
    /** Days since last downtime from gnomonitoring (v2.17.0) */
    operationTime: number | null
    /** TX contribution rate from gnomonitoring (v2.17.1) */
    txContrib: number | null
    /** ISO timestamp of most recent non-RESOLVED incident (v2.17.3) */
    lastIncidentDate: string | null
}

export interface NetworkStats {
    /** Latest block height */
    blockHeight: number
    /** Average block time in seconds (from last 10 blocks) */
    avgBlockTime: number
    /** Total validators in the active set */
    totalValidators: number
    /** Total voting power */
    totalVotingPower: number
    /** Chain ID */
    chainId: string
    /** Whether the node is catching up (syncing) */
    catchingUp: boolean
    /** Latest block time (ISO string) */
    latestBlockTime: string
}

// ── RPC Helpers ───────────────────────────────────────────────

/** Make a Tendermint JSON-RPC call with automatic RPC failover.
 *  The rpcUrl parameter is kept for API compatibility but the resilient layer
 *  handles failover to backup endpoints automatically. */
async function rpcCall(
    _rpcUrl: string,
    method: string,
    params: Record<string, string> = {},
    signal?: AbortSignal,
): Promise<unknown> {
    return resilientRpcCall(method, params, signal)
}

/** A single verified node and tip for one coherent validator roster sample. */
export interface ValidatorRpcSnapshot {
    url: string
    chainId: string
    height: number
    blockHash: string
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    status: any
}

/** Select a reachable node by its reported chain identity, not its hostname.
 * All reads in a roster sample use the returned node and height. */
export async function getValidatorRpcSnapshot(signal?: AbortSignal): Promise<ValidatorRpcSnapshot> {
    let lastError: unknown = new Error("No validator RPC endpoints available")
    for (const url of getRpcUrlsInOrder()) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        try {
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            const status = await directRpcCall(url, "/status", {}, signal) as any
            if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
            const chainId = status?.node_info?.network
            if (chainId !== GNO_CHAIN_ID) {
                // A repointed host must not serve any of this session's chain reads.
                excludeRpcEndpoint(url)
                lastError = new Error(`Validator RPC chain mismatch: expected ${GNO_CHAIN_ID}, got ${chainId || "unknown"}`)
                continue
            }
            const height = Number(status?.sync_info?.latest_block_height)
            if (!Number.isSafeInteger(height) || height < 1) {
                lastError = new Error("Validator RPC returned an invalid block height")
                continue
            }
            return { url, chainId, height, blockHash: status?.sync_info?.latest_block_hash || "", status }
        } catch (error) {
            lastError = error
        }
    }
    throw lastError instanceof Error ? lastError : new Error(String(lastError))
}

function snapshotCall(
    snapshot: ValidatorRpcSnapshot | undefined,
    rpcUrl: string,
    method: string,
    params: Record<string, string> = {},
    signal?: AbortSignal,
): Promise<unknown> {
    return snapshot
        ? directRpcCall(snapshot.url, method, params, signal)
        : rpcCall(rpcUrl, method, params, signal)
}

// ── Validators ────────────────────────────────────────────────

/** Fetch all validators from the active consensus set (auto-paginated). */
export async function getValidators(rpcUrl: string, snapshot?: ValidatorRpcSnapshot, signal?: AbortSignal): Promise<ValidatorInfo[]> {
    const PER_PAGE = 100
    const MAX_VALIDATORS = 1_000
    const selected = snapshot ?? await getValidatorRpcSnapshot(signal)
    const height = { height: String(selected.height) }

    // Page 1 — also gives us the total count
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const result = await snapshotCall(selected, rpcUrl, "/validators", { per_page: String(PER_PAGE), page: "1", ...height }, signal) as any
    if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
    if (result?.block_height && Number(result.block_height) !== selected.height) {
        throw new Error("Validator RPC returned a roster from a different height")
    }
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    let validators: any[] = result?.validators || []
    const declaredTotal = result?.total == null ? null : Number(result.total)
    if (declaredTotal !== null && (!Number.isSafeInteger(declaredTotal) || declaredTotal < 0 || declaredTotal > MAX_VALIDATORS)) {
        throw new Error("Validator RPC returned an invalid or excessive roster size")
    }

    // Gno's tm2 may omit `total`. In that case continue while a full page is
    // returned, with the same fixed height and a hard ceiling.
    if (declaredTotal !== null && declaredTotal > PER_PAGE) {
        const totalPages = Math.ceil(declaredTotal / PER_PAGE)
        const pagePromises: Promise<unknown>[] = []
        for (let p = 2; p <= totalPages; p++) {
            pagePromises.push(
                snapshotCall(selected, rpcUrl, "/validators", { per_page: String(PER_PAGE), page: String(p), ...height }, signal)
            )
        }
        const pages = await Promise.all(pagePromises)
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        for (const page of pages) {
            if ((page as { block_height?: string })?.block_height && Number((page as { block_height: string }).block_height) !== selected.height) {
                throw new Error("Validator RPC returned a roster page from a different height")
            }
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            const pageVals = (page as any)?.validators || []
            validators = validators.concat(pageVals)
        }
    } else if (declaredTotal === null && validators.length === PER_PAGE) {
        for (let page = 2; page <= MAX_VALIDATORS / PER_PAGE + 1; page++) {
            if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
            if (page > MAX_VALIDATORS / PER_PAGE) throw new Error("Validator roster exceeds safe pagination limit")
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            const next = await snapshotCall(selected, rpcUrl, "/validators", { per_page: String(PER_PAGE), page: String(page), ...height }, signal) as any
            if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
            if (next?.block_height && Number(next.block_height) !== selected.height) {
                throw new Error("Validator RPC returned a roster page from a different height")
            }
            const pageVals = Array.isArray(next?.validators) ? next.validators : []
            validators = validators.concat(pageVals)
            if (pageVals.length < PER_PAGE) break
        }
    }

    // A moving unpinned set or inconsistent RPC page must never become a
    // plausible-looking roster with duplicate or missing-address rows. This
    // also matters when tm2 omits `total`: deduplicating first would hide a
    // missing validator on a short final page.
    const addresses = new Set<string>()
    for (const validator of validators) {
        const address = validator?.address
        if (typeof address !== "string" || !address.trim()) {
            throw new Error("Incomplete validator roster: invalid or missing address")
        }
        const key = address.toLowerCase()
        if (addresses.has(key)) throw new Error("Incomplete validator roster: duplicate address")
        addresses.add(key)
    }
    const expected = declaredTotal ?? validators.length
    if (validators.length !== expected) {
        throw new Error(`Incomplete validator roster: expected ${expected}, received ${validators.length} unique addresses`)
    }

    const totalPower = validators.reduce((sum: number, v: { voting_power: string }) =>
        sum + parseInt(v.voting_power || "0", 10), 0)

    return validators
        .map((v) => {
            const rawAddr = v.address || ""
            // Gno's Tendermint RPC returns bech32 addresses (g1…) directly,
            // unlike standard Tendermint which returns 40-char hex.
            // Handle both cases for portability.
            let gnoAddr = ""
            try {
                if (rawAddr.startsWith("g1")) {
                    // Already bech32 — use directly
                    gnoAddr = rawAddr
                } else if (rawAddr.length === 40) {
                    // Standard hex → convert to bech32
                    gnoAddr = hexToBech32(rawAddr)
                }
            } catch { /* fallback: leave empty */ }

            return {
                address: rawAddr,
                gnoAddr,
                moniker: "",
                pubkey: v.pub_key?.value || "",
                pubkeyType: v.pub_key?.type || "unknown",
                votingPower: parseInt(v.voting_power || "0", 10),
                powerPercent: totalPower > 0
                    ? (parseInt(v.voting_power || "0", 10) / totalPower) * 100
                    : 0,
                rank: 0, // assigned below
                active: true,
                proposerPriority: parseInt(v.proposer_priority || "0", 10),
                participationRate: null,
                uptimePercent: null,
                profileUrl: gnoAddr ? `${getExplorerBaseUrl()}/r/demo/profile:u/${gnoAddr}` : "",
                lastBlockSignatures: [],
                startTime: "",
                healthStatus: ValidatorHealthStatus.Unknown,
                healthMeta: null,
                missedBlocks: null,
                incidents: [],
                operationTime: null,
                txContrib: null,
                lastIncidentDate: null,
            }
        })
        .sort((a, b) => b.votingPower - a.votingPower)
        .map((v, i) => ({ ...v, rank: i + 1 }))
}

/**
 * Merge Tendermint validator data with gnomonitoring data.
 *
 * Address matching strategy:
 * - Tendermint RPC returns hex addresses (20 bytes, e.g. "A1B2C3...")
 * - gnomonitoring returns bech32 addresses (e.g. "g16tfqqk6w...")
 * - We derive the bech32 address from hex via hexToBech32() during getValidators()
 * - Then do a direct bech32 match: validator.gnoAddr vs monitoring.addr
 */
export function mergeWithMonitoringData(
    validators: ValidatorInfo[],
    monitoringMap: Map<string, MonitoringValidatorData>,
): ValidatorInfo[] {
    if (monitoringMap.size === 0) return validators

    return validators.map(v => {
        // Direct match using the bech32 address we derived from hex
        const match = v.gnoAddr ? monitoringMap.get(v.gnoAddr.toLowerCase()) : undefined
        if (match) {
            return {
                ...v,
                // Never adopt an address-shaped/placeholder "name" from the
                // monitoring layer — an empty moniker renders as a truncated
                // address, which is honest; a fake moniker is not.
                moniker: v.moniker || (isRealMoniker(match.moniker, match.addr) ? match.moniker : ""),
                participationRate: match.participationRate,
                uptimePercent: match.uptime,
                startTime: match.firstSeen ?? v.startTime,
                missedBlocks: match.missedBlocks,
                incidents: match.incidents ?? [],
                operationTime: match.operationTime,
                txContrib: match.txContrib,
                lastIncidentDate: match.lastDownDate ?? (() => {
                    const nonResolved = (match.incidents ?? [])
                        .filter(i => i.severity !== "RESOLVED" && i.timestamp)
                        .sort((a, b) => new Date(b.timestamp).getTime() - new Date(a.timestamp).getTime())
                    return nonResolved.length > 0 ? nonResolved[0].timestamp : null
                })(),
            }
        }
        return v
    })
}

// ── Valopers On-Chain Monikers (v2.13) ────────────────────────

/**
 * Fetch validator monikers from the on-chain valopers realm.
 *
 * Queries `gno.land/r/gnops/valopers` Render("") via ABCI — no CORS issues.
 * Output format (markdown):
 *   ` * [Moniker](/r/gnops/valopers:g1addr) - [profile](/r/demo/profile:u/g1addr)`
 *
 * Returns Map<bech32_address, moniker>.
 * Results are cached in-memory for 5 minutes to reduce ABCI load (v2.17.2).
 */

// v2.17.2: In-memory cache — valopers monikers change very rarely
const _valoperCache = new Map<string, { data: Map<string, string>; ts: number }>()
const VALOPER_CACHE_TTL_MS = 5 * 60_000 // 5 minutes

export async function fetchValoperMonikers(rpcUrl: string, snapshot?: ValidatorRpcSnapshot, signal?: AbortSignal): Promise<Map<string, string>> {
    const monikerMap = new Map<string, string>()
    try {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        const selected = snapshot ?? await getValidatorRpcSnapshot(signal)
        const cacheKey = `${selected.chainId}\u0000${selected.url}`
        const cached = _valoperCache.get(cacheKey)
        if (cached && Date.now() - cached.ts < VALOPER_CACHE_TTL_MS) return cached.data
        // Read ALL pages (the roster paginates at 50/page) so every registered valoper
        // is tagged, not just the first 50.
        const entries = await fetchValoperListPaged(rpcUrl, selected, signal)
        for (const { moniker, operatorAddress } of entries) {
            if (moniker && operatorAddress) {
                monikerMap.set(operatorAddress.toLowerCase(), moniker)
            }
        }
        // Cache successful result (only when non-empty, to avoid pinning a transient miss)
        if (monikerMap.size > 0) {
            _valoperCache.set(cacheKey, { data: monikerMap, ts: Date.now() })
        }
    } catch (error) {
        if (signal?.aborted) throw error
        // Best-effort: valopers query may fail on some chains
    }
    return monikerMap
}

/**
 * Merge on-chain valopers monikers into validator list.
 * This is the PRIMARY moniker source — gnomonitoring is secondary.
 * Only sets moniker if the validator doesn't already have one.
 */
export function mergeValoperMonikers(
    validators: ValidatorInfo[],
    monikerMap: Map<string, string>,
): ValidatorInfo[] {
    if (monikerMap.size === 0) return validators

    return validators.map(v => {
        // NOTE (keying): the valoper map is keyed by OPERATOR address (that is
        // what the roster Render exposes), while v.gnoAddr is the consensus
        // SIGNING address — the lookup only hits when a valoper signs with its
        // operator account. Full signing-address keying needs the per-valoper
        // detail page (N+1 realm reads) and lives in gnomonitoring instead,
        // which already keys both; this path is defense-in-depth only.
        const moniker = v.gnoAddr ? monikerMap.get(v.gnoAddr.toLowerCase()) : undefined
        if (moniker && !v.moniker && isRealMoniker(moniker, v.gnoAddr)) {
            return { ...v, moniker }
        }
        return v
    })
}

// ── Network Stats ─────────────────────────────────────────────

/**
 * Count validators + total voting power from a tm2 `/validators` RPC result.
 * tm2 does NOT return a `total` field (unlike CometBFT), so we count the
 * `validators` array; an explicit `total` is still preferred if a node sends one.
 * Mirrors the backend's `len(Result.Validators)` (home_rpc.go) — fixes the
 * Directory "VALIDATORS 0" banner, which read a `total` that never arrives.
 */
export function countValidatorTotals(
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    valResult: any,
): { count: number; votingPower: number } {
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const vals: any[] = Array.isArray(valResult?.validators) ? valResult.validators : []
    const reportedTotal = parseInt(valResult?.total || "0", 10)
    return {
        count: reportedTotal > 0 ? reportedTotal : vals.length,
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        votingPower: vals.reduce((sum: number, v: any) => sum + parseInt(v?.voting_power || "0", 10), 0),
    }
}

/**
 * Fetch network overview stats (block height, avg time, validator count).
 * Pass pre-fetched validators to avoid redundant RPC call (I7 fix).
 *
 * @param rpcUrl      - Tendermint RPC base URL
 * @param prefetchedValidators - Optional pre-fetched validators to avoid extra /validators call
 * @param signal      - Optional AbortSignal for request cancellation
 */
export async function getNetworkStats(
    rpcUrl: string,
    prefetchedValidators?: ValidatorInfo[],
    signal?: AbortSignal,
    snapshot?: ValidatorRpcSnapshot,
): Promise<NetworkStats> {
    const selected = snapshot ?? await getValidatorRpcSnapshot(signal)
    const status = selected.status
    const latestHeight = parseInt(status?.sync_info?.latest_block_height || "0", 10)
    const latestBlockTime = status?.sync_info?.latest_block_time || ""
    const catchingUp = status?.sync_info?.catching_up || false
    const chainId = status?.node_info?.network || "unknown"

    // Validator count: use prefetched data when available, skip redundant RPC
    let totalValidators = 0
    let totalVotingPower = 0
    if (prefetchedValidators) {
        totalValidators = prefetchedValidators.length
        totalVotingPower = prefetchedValidators.reduce((sum, v) => sum + v.votingPower, 0)
    } else {
        // Use the same pinned, complete roster rather than page 1's count.
        const vals = await getValidators(rpcUrl, selected, signal)
        totalValidators = vals.length
        totalVotingPower = vals.reduce((sum, v) => sum + v.votingPower, 0)
    }

    // Calculate avg block time from last 10 blocks
    let avgBlockTime = 0
    if (latestHeight > 10) {
        try {
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            const recentBlock = await snapshotCall(selected, rpcUrl, "/block", { height: String(latestHeight - 10) }, signal) as any
            if (recentBlock?.block?.header?.chain_id !== selected.chainId || Number(recentBlock?.block?.header?.height) !== latestHeight - 10) {
                throw new Error("Validator RPC returned a block from another chain or height")
            }
            const oldTime = new Date(recentBlock?.block?.header?.time || 0).getTime()
            const newTime = new Date(latestBlockTime).getTime()
            if (oldTime > 0 && newTime > oldTime) {
                avgBlockTime = (newTime - oldTime) / 10_000 // 10 blocks → seconds
            }
        } catch {
            avgBlockTime = 0
        }
    }

    return {
        blockHeight: latestHeight,
        avgBlockTime: Math.round(avgBlockTime * 100) / 100,
        totalValidators,
        totalVotingPower,
        chainId,
        catchingUp,
        latestBlockTime,
    }
}

// ── Last Block Signatures (batch) ─────────────────────────────

/**
 * Batch-fetch last N block commit signatures for all validators.
 *
 * Gno's Tendermint RPC uses `last_commit.precommits` (not `signatures`)
 * and `validator_address` is in bech32 format (g1…), not hex.
 *
 * Returns Map<bech32Addr (lowercase), boolean[]> where true = signed.
 * Array order: most recent block first.
 * Graceful degradation: returns empty map on failure.
 */
/** Signer set per block height. Blocks are IMMUTABLE once committed, so a height
 *  read once never needs reading again — this is what turns a 100-block poll
 *  into a 2-4 block poll in steady state. */
interface CachedSigners { hash: string; signers: Set<string> }
/** A `/block` answer is `{ block_meta: { block_id }, block }`: the block's own hash is under block_meta. */
interface BlockIdentity { block_meta?: { block_id?: { hash?: string } } }
const blockHashOf = (answer: BlockIdentity | null): string => answer?.block_meta?.block_id?.hash || ""
interface SignerCache {
    blocks: Map<number, CachedSigners>
    tip: { height: number; hash: string } | null
    generation: number
}
// A height has meaning only within one chain and one node's fork. Never reuse
// signers obtained from a different endpoint after failover.
const blockSignerCache = new Map<string, SignerCache>()

/** Cache ceiling. Comfortably above the largest window any caller asks for (the
 *  profile's 100) so a normal poll is always a pure cache hit, while a chain that
 *  advances for hours cannot grow this without bound. */
const MAX_CACHED_HEIGHTS = 256

/** Test seam: the cache is module state and would otherwise leak between cases. */
export function __resetBlockSigCacheForTests(): void {
    blockSignerCache.clear()
}

/**
 * Per-validator signing history over the last `blockCount` blocks.
 *
 * Returns Map<bech32Addr (lowercase), boolean[]>, most recent block at index 0.
 * Graceful degradation: an empty map on failure.
 *
 * ⚠️ A validator that signed NOTHING in the window is absent from the result, not
 * present-and-all-false. gno nil-pads `last_commit.precommits` to valset size
 * (`Precommits []*CommitSig` with `amino:"nil_elements"`), so a missed block is a
 * null slot carrying no address — a validator down for the entire window supplies
 * no `validator_address` anywhere and cannot be discovered here. Callers that
 * know the roster must seed those entries themselves, or the totally-down
 * validator silently reads as "no data" rather than "missed everything".
 *
 * Only heights missing from the cache are fetched. If any block fails to load,
 * the entire window is unavailable rather than recording an apparent healthy
 * sample from fewer blocks. The missing height stays uncached for the next poll.
 */
export async function fetchLastBlockSignatures(
    rpcUrl: string,
    blockCount: number = 20,
    chunkSize: number = 10,
    snapshot?: ValidatorRpcSnapshot,
    signal?: AbortSignal,
): Promise<Map<string, boolean[]>> {
    const result = new Map<string, boolean[]>()
    try {
        const selected = snapshot ?? await getValidatorRpcSnapshot(signal)
        const latestHeight = selected.height
        if (latestHeight < 2) return result

        const cacheKey = `${selected.chainId}\u0000${selected.url}`
        let cache = blockSignerCache.get(cacheKey)
        if (!cache) {
            cache = { blocks: new Map(), tip: null, generation: 0 }
            blockSignerCache.set(cacheKey, cache)
        }
        // A missing hash on either side breaks continuity, even if the height is unchanged.
        const tip = cache.tip
        let invalidate = !selected.blockHash || (tip !== null && !tip.hash)
        if (tip && !invalidate) {
            if (tip.height >= latestHeight) {
                invalidate = tip.height !== latestHeight || tip.hash !== selected.blockHash
            } else {
                const checkingGeneration = cache.generation
                let previousHash = ""
                try {
                    const previous = await snapshotCall(selected, rpcUrl, "/block", { height: String(tip.height) }, signal) as BlockIdentity | null
                    previousHash = blockHashOf(previous)
                } catch { /* pruned or unavailable: invalidate and re-read the window */ }
                if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
                // A concurrent poll may have switched forks or already verified this advance.
                if (cache.generation !== checkingGeneration) return result
                if (cache.tip === tip) invalidate = previousHash !== tip.hash
                else if (cache.tip?.height !== latestHeight || cache.tip.hash !== selected.blockHash) return result
            }
        }
        if (invalidate) {
            cache.blocks.clear()
            cache.generation++
        }
        if (invalidate || tip?.height !== latestHeight) {
            cache.tip = { height: latestHeight, hash: selected.blockHash }
        }
        const gen = cache.generation

        const startHeight = Math.max(2, latestHeight - blockCount + 1)
        const heights: number[] = []
        for (let h = latestHeight; h >= startHeight; h--) heights.push(h)

        const missing = heights.filter(h => !cache.blocks.has(h))
        for (let i = 0; i < missing.length; i += chunkSize) {
            if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
            const chunk = missing.slice(i, i + chunkSize)
            await Promise.all(chunk.map(async h => {
                // eslint-disable-next-line @typescript-eslint/no-explicit-any
                const b = await snapshotCall(selected, rpcUrl, "/block", { height: String(h) }, signal).catch(() => null) as any
                if (signal?.aborted || cache.generation !== gen) return
                if (!b) return // leave uncached so the next tick retries
                const blockHeight = Number(b?.block?.header?.height)
                if (Number.isFinite(blockHeight) && blockHeight !== h) return
                if (b?.block?.header?.chain_id !== selected.chainId) return
                const hash = blockHashOf(b)
                if (!hash) return // no immutable identity: do not cache this result
                if (h === latestHeight && selected.blockHash && hash !== selected.blockHash) return
                const signers = new Set<string>()
                for (const pc of b?.block?.last_commit?.precommits || []) {
                    // null slot = this validator missed the block.
                    if (pc?.validator_address) signers.add(pc.validator_address.toLowerCase())
                }
                cache.blocks.set(h, { hash, signers })
            }))
            if (cache.generation !== gen) return result
        }

        // Drop heights that have fallen out of any window we will serve.
        const floor = latestHeight - MAX_CACHED_HEIGHTS
        for (const h of cache.blocks.keys()) {
            if (h < floor) cache.blocks.delete(h)
        }

        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        if (heights.some(h => !cache.blocks.has(h))) return result
        const allAddrs = new Set<string>()
        for (const h of heights) {
            for (const addr of cache.blocks.get(h)!.signers) allAddrs.add(addr)
        }
        for (const addr of allAddrs) {
            result.set(addr, heights.map(h => cache.blocks.get(h)!.signers.has(addr)))
        }
    } catch (error) {
        if (signal?.aborted) throw error
        // Graceful degradation — return empty map
    }
    return result
}

// ── Hacker Mode Types ─────────────────────────────────────────

/** Hard cap for block heatmap fetches. Prevents accidental heavy RPC load. */
export const MAX_HACKER_BLOCKS = 100

/**
 * Node identity and status from Tendermint `/status`.
 * Used by ConnectSection and NodeStatePanel in Hacker View.
 */
export interface NodeStatus {
    /** Node moniker */
    moniker: string
    /** Software version */
    version: string
    /** Node ID (hex) */
    nodeId: string
    /** P2P listen address */
    listenAddr: string
    /** RPC address */
    rpcAddr: string
    /** Validator bech32 address (if this is a validator node) */
    validatorAddr: string
    /** Validator pubkey (base64) */
    pubkey: string
    /** Whether the node is catching up */
    catchingUp: boolean
    /** Genesis file SHA256 hash (from sync_info where available) */
    genesisHash: string
    /** Chain ID / network */
    chainId: string
    /** Latest block time ISO string */
    nodeTime: string
    /** Number of peers from node_info */
    peerCount: number
}

/**
 * Fetch node identity from `/status`.
 * Resilient: returns null on any error.
 */
export async function getNodeStatus(
    rpcUrl: string,
    signal?: AbortSignal,
    snapshot?: ValidatorRpcSnapshot,
): Promise<NodeStatus | null> {
    try {
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const st = snapshot?.status ?? await rpcCall(rpcUrl, "/status", {}, signal) as any
        if (!st) return null
        if (snapshot && st?.node_info?.network !== snapshot.chainId) return null
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const ni: any = st.node_info || {}
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const vi: any = st.validator_info || {}
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const si: any = st.sync_info || {}

        // Convert validator hex address to bech32 if present
        let validatorAddr = ""
        try {
            if (vi.address) validatorAddr = hexToBech32(vi.address)
        } catch { /* ignore */ }

        return {
            moniker: ni.moniker || "",
            version: ni.version || "",
            nodeId: ni.id || "",
            listenAddr: ni.listen_addr || "",
            rpcAddr: ni.other?.rpc_address || "",
            validatorAddr,
            pubkey: vi.pub_key?.value || "",
            catchingUp: si.catching_up === true,
            genesisHash: si.latest_app_hash || "", // sha256 not in /status, use app_hash as proxy
            chainId: ni.network || "",
            nodeTime: si.latest_block_time || "",
            peerCount: 0, // will be overridden by /net_info peerCount
        }
    } catch {
        return null
    }
}

/**
 * A single peer as returned by `/net_info`.
 * IP address is exposed as-is — public RPC nodes expose this publicly.
 */
export interface PeerInfo {
    /** Peer node ID (hex) */
    nodeId: string
    /** Peer IP address */
    ip: string
    /** P2P address string (full `nodeId@ip:port`) */
    p2pAddr: string
    /** Peer's reported moniker */
    moniker: string
    /** Peer's reported network/chain ID */
    network: string
    /** Whether this is a persistent peer */
    isOutbound: boolean
    /** Peer's current block height (if reported by its RPC) */
    remoteHeight: number | null
    /** RPC address (may be empty if not exposed) */
    rpcAddr: string
    /** How many of the polled RPC nodes reported this peer (≥1). >1 means the
     *  peer is well-connected; 1 means only one of our nodes can see it. Set by
     *  {@link mergePeerLists}; a single-node fetch always yields 1. */
    seenByCount: number
}

/** Network peer topology from `/net_info`. */
export interface NetInfo {
    /** Whether the node is currently listening for connections */
    listening: boolean
    /** Full list of connected peers */
    peers: PeerInfo[]
    /** Total peer count */
    peerCount: number
}

/**
 * A single block's health data for the heatmap.
 * Values are derived from `last_commit.precommits`.
 */
export interface BlockSample {
    /** Block height */
    height: number
    /** Number of validators that signed this block */
    signerCount: number
    /** Total validators in the active set at time of commit */
    valsetSize: number
    /** True if all validators signed (perfect block) */
    perfect: boolean
    /** Health ratio: signerCount / valsetSize (0.0–1.0) */
    healthRatio: number
    /** Block timestamp (ISO string) */
    time: string
}

// ── Hacker Mode Telemetry Fetchers ────────────────────────────

/**
 * Parse a single raw `/net_info` peer object into a {@link PeerInfo}.
 *
 * IMPORTANT (gno tm2): the peer object has NO `node_info.id` field — the node
 * ID is embedded in `node_info.net_address` as "<id>@<ip>:<port>". The previous
 * parser read `node_info.id` and produced empty IDs for every peer, which broke
 * deduplication. The observed remote IP comes from the top-level `remote_ip`.
 *
 * Pure and resilient: never throws on malformed input (returns empty fields).
 */
// eslint-disable-next-line @typescript-eslint/no-explicit-any
export function parseNetPeer(raw: any): PeerInfo {
    const ni = raw?.node_info || {}
    const netAddress: string = ni.net_address || ""
    // net_address := "<nodeId>@<ip>:<port>" — split once on '@'.
    const atIdx = netAddress.indexOf("@")
    const nodeId: string = atIdx > 0 ? netAddress.slice(0, atIdx) : ""
    const ip: string = raw?.remote_ip || (atIdx > 0 ? netAddress.slice(atIdx + 1).split(":")[0] : "")

    const rawRpc: string = ni.other?.rpc_address || ""
    // Drop loopback/wildcard defaults — they aren't reachable RPC endpoints.
    const rpcAddr = /(?:127\.0\.0\.1|0\.0\.0\.0):/.test(rawRpc) ? "" : rawRpc

    return {
        nodeId,
        ip,
        p2pAddr: netAddress,
        moniker: ni.moniker || "",
        network: ni.network || "",
        isOutbound: raw?.is_outbound === true,
        remoteHeight: null, // not provided by /net_info directly
        rpcAddr,
        seenByCount: 1,
    }
}

/** Stable dedup key for a peer: node ID when present, else moniker+ip. */
function peerKey(p: PeerInfo): string {
    return p.nodeId || `${p.moniker}|${p.ip}`
}

/**
 * Union peer lists from multiple RPC nodes, deduping by {@link peerKey}.
 *
 * `/net_info` is node-local: each RPC only reports its own directly-connected
 * peers. Poorly-connected public nodes (e.g. behind sentries) miss most of the
 * network — including the validator nodes. Aggregating across several trusted
 * nodes recovers the full topology. `seenByCount` records how many source nodes
 * reported each peer (a coarse connectivity signal). Pure & order-stable: peers
 * keep first-seen order; later sightings only bump the count and backfill blanks.
 */
export function mergePeerLists(lists: PeerInfo[][]): PeerInfo[] {
    const byKey = new Map<string, PeerInfo>()
    for (const list of lists) {
        for (const peer of list || []) {
            const key = peerKey(peer)
            const existing = byKey.get(key)
            if (!existing) {
                byKey.set(key, { ...peer, seenByCount: 1 })
                continue
            }
            existing.seenByCount += 1
            // Backfill fields a later, better-informed node may have that an
            // earlier one left blank (e.g. moniker, rpcAddr).
            if (!existing.moniker && isRealMoniker(peer.moniker)) existing.moniker = peer.moniker
            if (!existing.rpcAddr && peer.rpcAddr) existing.rpcAddr = peer.rpcAddr
            if (!existing.ip && peer.ip) existing.ip = peer.ip
        }
    }
    return Array.from(byKey.values())
}

/**
 * Fetch live peer information from `/net_info` on a single RPC node.
 *
 * Resilient: returns `null` if the endpoint is unavailable or restricted.
 * Note: peer IPs are intentionally exposed — they are public P2P addresses.
 *
 * For a complete network view prefer {@link getAggregatedNetPeers}, which polls
 * several nodes; a single node only sees its own direct peers.
 *
 * @param rpcUrl  The RPC endpoint to query.
 * @param signal  AbortSignal for cancellation.
 */
export async function getNetPeers(
    rpcUrl: string,
    signal?: AbortSignal,
): Promise<NetInfo | null> {
    try {
        // Topology is node-local, so every source must be checked individually.
        // A trusted hostname can be repointed to another chain without changing
        // its URL; mixing that node's peers into this network is misleading.
        const status = await directRpcCall(rpcUrl, "/status", {}, signal) as { node_info?: { network?: string } }
        if (status?.node_info?.network !== GNO_CHAIN_ID || signal?.aborted) return null
        // Direct (no-failover) call: aggregation needs THIS node's peers. The
        // resilient layer ignores the URL and always hits the primary, which
        // would make getAggregatedNetPeers query one node N times.
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const result = await directRpcCall(rpcUrl, "/net_info", {}, signal) as any
        if (!result) return null

        const listening: boolean = result.listening === true
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const rawPeers: any[] = result.peers || []
        const peers: PeerInfo[] = rawPeers.map(parseNetPeer)
            .filter(peer => peer.network === GNO_CHAIN_ID)

        return { listening, peers, peerCount: peers.length }
    } catch {
        return null
    }
}

/**
 * Fetch and union `/net_info` across several trusted RPC nodes for a complete
 * network topology view.
 *
 * Why: `/net_info` is node-local — Memba's primary RPC (behind sentries) sees
 * only ~5 peers and not the validators, while a well-connected core node sees
 * the full set. Polling all configured nodes in parallel and merging recovers
 * every reachable peer (the 2026-06-17 "missing peers" bug). Best-effort: nodes
 * that fail/time out are skipped; returns `null` only if every node fails.
 *
 * @param rpcUrls  Trusted RPC endpoints to poll (e.g. `getTelemetryRpcUrls()`).
 * @param signal   AbortSignal for cancellation.
 */
export async function getAggregatedNetPeers(
    rpcUrls: string[],
    signal?: AbortSignal,
): Promise<NetInfo | null> {
    const unique = Array.from(new Set(rpcUrls)).filter(Boolean)
    if (unique.length === 0) return null

    const results = await Promise.all(unique.map((url) => getNetPeers(url, signal)))
    const reachable = results.filter((r): r is NetInfo => r !== null)
    if (reachable.length === 0) return null

    const peers = mergePeerLists(reachable.map((r) => r.peers))
    return {
        listening: reachable.some((r) => r.listening),
        peers,
        peerCount: peers.length,
    }
}

// ── Network Nodes roster (Phase 2b) ───────────────────────────
//
// Consensus validators (/validators), valopers (r/gnops/valopers) and peers
// (/net_info) live in THREE different address spaces — consensus address ≠
// valoper address ≠ P2P node-id — so they cannot be joined by address. The
// roster is therefore peer-based (like gnockpit's table): every reachable node,
// tagged with a best-effort role from its moniker + the valoper moniker set.

/** Coarse role of a network node, inferred from its moniker. */
export type NodeRole = "validator" | "sentry" | "rpc" | "snapshot" | "node"

/** A peer plus its inferred role, for the Network Nodes roster table. */
export interface NodeRosterRow extends PeerInfo {
    role: NodeRole
}

/** Display order for roles (validators first, generic nodes last). */
const ROLE_ORDER: Record<NodeRole, number> = {
    validator: 0, sentry: 1, rpc: 2, snapshot: 3, node: 4,
}

// "val", "val-01", "validator" as a token — avoids matching "naval"/"interval".
const VALIDATOR_MONIKER_RE = /(?:^|[-_ ])val(?:idator)?(?:[-_ ]|\d|$)/i

/**
 * Infer a node's role from its moniker. A node counts as a validator if its
 * moniker is in the valoper registry (case-insensitive) or matches the
 * validator token pattern; otherwise sentry/rpc/snapshot by keyword, else a
 * generic node. Pure.
 */
export function deriveNodeRole(moniker: string, validatorMonikers: Set<string>): NodeRole {
    const m = (moniker || "").toLowerCase()
    const valopers = validatorMonikers instanceof Set ? validatorMonikers : new Set<string>()
    if ((m && valopers.has(m)) || VALIDATOR_MONIKER_RE.test(m)) return "validator"
    if (m.includes("sentry")) return "sentry"
    if (m.includes("rpc")) return "rpc"
    if (m.includes("snapshot")) return "snapshot"
    return "node"
}

/**
 * Build the Network Nodes roster from aggregated peers: tag each with a role and
 * sort validators → sentry → rpc → snapshot → node, then by moniker. Pure;
 * returns [] for null netInfo. `validatorMonikers` should be the lowercased
 * valoper moniker set (from {@link fetchValoperMonikers} values).
 */
export function buildNodeRoster(
    netInfo: NetInfo | null,
    validatorMonikers: Set<string>,
): NodeRosterRow[] {
    if (!netInfo) return []
    return netInfo.peers
        .map((p) => ({ ...p, role: deriveNodeRole(p.moniker, validatorMonikers) }))
        .sort((a, b) =>
            ROLE_ORDER[a.role] - ROLE_ORDER[b.role] ||
            (a.moniker || "~").localeCompare(b.moniker || "~"),
        )
}

/**
 * Fetch mempool status (pending unconfirmed transaction count).
 * Resilient: returns null if endpoint unavailable.
 */
export async function getMempoolStatus(
    rpcUrl: string,
    signal?: AbortSignal,
    snapshot?: ValidatorRpcSnapshot,
): Promise<{ count: number; totalBytes: number } | null> {
    try {
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const result = await snapshotCall(snapshot, rpcUrl, "/num_unconfirmed_txs", {}, signal) as any
        return {
            count: parseInt(result?.n_txs || result?.total || "0", 10),
            totalBytes: parseInt(result?.total_bytes || "0", 10),
        }
    } catch {
        return null
    }
}

/**
 * Batch-fetch up to `blockCount` recent blocks and compute per-block health data
 * for the 100-block heatmap visualization.
 *
 * **Chunked concurrency (default: 10 per round-trip)**
 * Instead of firing all N requests simultaneously (which public RPCs may rate-limit),
 * blocks are fetched in sequential chunks of `chunkSize` concurrent requests.
 * With 100 blocks and chunkSize=10 → 10 round-trips of 10 parallel requests each.
 *
 * Failed blocks are silently skipped — heatmap shows gaps rather than crashing.
 *
 * @param rpcUrl        RPC endpoint to query.
 * @param latestHeight  Tip height to start from.
 * @param blockCount    Number of blocks to fetch (capped at MAX_HACKER_BLOCKS=100).
 * @param signal        AbortSignal for cancellation.
 * @param chunkSize     Concurrent requests per batch (default 10). Tune per RPC limits.
 */
export async function fetchBlockHeatmap(
    rpcUrl: string,
    latestHeight: number,
    blockCount: number = 100,
    signal?: AbortSignal,
    chunkSize: number = 10,
    snapshot?: ValidatorRpcSnapshot,
): Promise<BlockSample[]> {
    const n = Math.min(blockCount, MAX_HACKER_BLOCKS)
    const tip = snapshot ? Math.min(latestHeight, snapshot.height) : latestHeight
    if (tip < 2 || n < 1) return []

    const startHeight = Math.max(2, tip - n + 1)
    const heights: number[] = []
    for (let h = tip; h >= startHeight; h--) heights.push(h)

    // ── Chunked fetch ──
    // Split heights into groups of chunkSize, process each group sequentially
    // but requests within each group fire concurrently.
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const allBlocks: (any | null)[] = []
    for (let i = 0; i < heights.length; i += chunkSize) {
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        const chunk = heights.slice(i, i + chunkSize)
        const chunkResults = await Promise.all(
            chunk.map(h =>
                // eslint-disable-next-line @typescript-eslint/no-explicit-any
                snapshotCall(snapshot, rpcUrl, "/block", { height: String(h) }, signal).catch(() => null) as Promise<any>
            )
        )
        if (signal?.aborted) throw new DOMException("Aborted", "AbortError")
        allBlocks.push(...chunkResults)
    }

    const samples: BlockSample[] = []
    for (let i = 0; i < allBlocks.length; i++) {
        const block = allBlocks[i]
        if (!block) continue
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const header: any = block?.block?.header || {}
        if (snapshot && (header.chain_id !== snapshot.chainId || Number(header.height) !== heights[i])) continue
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        const precommits: any[] = block?.block?.last_commit?.precommits || []
        const signerCount = precommits.filter(
            // eslint-disable-next-line @typescript-eslint/no-explicit-any
            (pc: any) => pc?.validator_address && pc?.type !== 0
        ).length
        const height = parseInt(header.height || "0", 10)
        const time: string = header.time || ""

        // Total precommit slots = valset size at this block (proxy — exact valset
        // size would require a separate /validators?height= call per block)
        const valsetSize = precommits.length || 0
        const healthRatio = valsetSize > 0 ? signerCount / valsetSize : 0

        samples.push({
            height,
            signerCount,
            valsetSize,
            perfect: signerCount === valsetSize && valsetSize > 0,
            healthRatio,
            time,
        })
    }

    // Return chronologically ascending (oldest → newest) for heatmap left→right rendering
    return samples.sort((a, b) => a.height - b.height)
}

// ── Formatting ────────────────────────────────────────────────

/** Format voting power with K/M suffix for compact display. */
export function formatVotingPower(power: number): string {
    if (power >= 1_000_000) return `${(power / 1_000_000).toFixed(1)}M`
    if (power >= 1_000) return `${(power / 1_000).toFixed(1)}K`
    return power.toString()
}

/** Format block time as human-readable (e.g. "2.5s"). */
// formatPercent moved to ./formatPercent. The health engine needs it for its
// reason strings, and validatorHealth.ts already sits on the far side of a value
// import from this module (ValidatorHealthStatus); importing back from here
// would make that a runtime cycle. Re-exported so every existing import holds.
export { formatPercent } from "./formatPercent"

export function formatBlockTime(seconds: number): string {
    if (seconds <= 0) return "—"
    return `${seconds.toFixed(1)}s`
}

/** Truncate validator hex address for display. */
export function truncateValidatorAddr(address: string): string {
    if (address.length <= 12) return address
    return `${address.slice(0, 6)}…${address.slice(-6)}`
}

/** Format an ISO date string as relative time ("27 days ago", "Today"). */
export function formatRelativeTime(isoStr: string): string {
    if (!isoStr) return "—"
    const diffMs = Date.now() - new Date(isoStr).getTime()
    if (diffMs < 0 || isNaN(diffMs)) return "—"
    const days = Math.floor(diffMs / 86_400_000)
    if (days < 1) return "Today"
    if (days === 1) return "1 day ago"
    return `${days} days ago`
}
