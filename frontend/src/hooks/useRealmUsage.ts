/**
 * React Query hooks over the gnomonitoring realm usage API (lib/realmUsage).
 *
 * The server rate-limits per IP and runs at most 4 realm usage queries at
 * once for everyone, and its daily figures move once an hour: cache for
 * minutes, never poll, never refetch on focus, retry a failure once at most
 * and a 400 never.
 *
 * @module hooks/useRealmUsage
 */

import { useQuery } from "@tanstack/react-query"
import { GNO_MONITORING_CHAIN } from "../lib/config"
import {
    fetchRealmUsageDetail,
    fetchRealmUsagePackages,
    fetchRealmUsageSummary,
    fetchRealmUsageTop,
    shouldRetryRealmUsage,
    type RealmUsagePeriod,
    type RealmUsageSort,
} from "../lib/realmUsage"

export const REALM_USAGE_STALE_MS = 10 * 60_000

const common = {
    staleTime: REALM_USAGE_STALE_MS,
    gcTime: 30 * 60_000,
    refetchOnWindowFocus: false,
    refetchInterval: false as const,
    retry: shouldRetryRealmUsage,
}

export function useRealmUsageSummary(period: RealmUsagePeriod) {
    return useQuery({
        ...common,
        queryKey: ["realm-usage", GNO_MONITORING_CHAIN, "summary", period],
        queryFn: ({ signal }) => fetchRealmUsageSummary(period, signal),
    })
}

export function useRealmUsageTop(period: RealmUsagePeriod, sort: RealmUsageSort, enabled = true) {
    return useQuery({
        ...common,
        enabled,
        queryKey: ["realm-usage", GNO_MONITORING_CHAIN, "top", period, sort],
        queryFn: ({ signal }) => fetchRealmUsageTop(period, sort, 20, signal),
    })
}

export function useRealmUsageDetail(path: string | null, period: RealmUsagePeriod) {
    return useQuery({
        ...common,
        enabled: !!path,
        queryKey: ["realm-usage", GNO_MONITORING_CHAIN, "realm", path, period],
        queryFn: ({ signal }) => fetchRealmUsageDetail(path as string, period, signal),
    })
}

export function useRealmUsagePackages(enabled = true) {
    return useQuery({
        ...common,
        enabled,
        queryKey: ["realm-usage", GNO_MONITORING_CHAIN, "packages"],
        queryFn: ({ signal }) => fetchRealmUsagePackages(20, signal),
    })
}
