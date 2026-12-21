/**
 * useRealmUsage.test.tsx — the realm usage hooks: chain-scoped cache keys,
 * a long staleTime, no refetch on remount, no retry on a 400 and one retry
 * on a 503.
 */

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"
import type { ReactNode } from "react"
import { renderHook, waitFor } from "@testing-library/react"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"

vi.mock("../lib/config", () => ({
    GNO_CHAIN_ID: "chain-id-1",
    GNO_MONITORING_CHAIN: "monitoring-key-1",
    GNO_MONITORING_API_URL: "https://mock-monitoring.example.com",
}))

import { REALM_USAGE_STALE_MS, useRealmUsageDetail, useRealmUsagePackages, useRealmUsageSummary, useRealmUsageTop } from "./useRealmUsage"
import { RealmUsageError } from "../lib/realmUsage"
import { jsonResponse, packages, summary, textResponse, top } from "../test/realmUsageFixtures"

const fetchMock = vi.fn()
let client: QueryClient

function wrapper({ children }: { children: ReactNode }) {
    return <QueryClientProvider client={client}>{children}</QueryClientProvider>
}

beforeEach(() => {
    fetchMock.mockReset()
    vi.stubGlobal("fetch", fetchMock)
    // retryDelay 0 keeps the one allowed retry fast; the hooks own `retry`.
    client = new QueryClient({ defaultOptions: { queries: { retryDelay: 0 } } })
})
afterEach(() => {
    client.clear()
    vi.unstubAllGlobals()
})

describe("useRealmUsageSummary", () => {
    it("returns the summary under a chain-scoped key with a long staleTime", async () => {
        fetchMock.mockImplementation(async () => jsonResponse(summary()))
        const { result } = renderHook(() => useRealmUsageSummary("7d"), { wrapper })
        await waitFor(() => expect(result.current.isSuccess).toBe(true))
        expect(result.current.data?.active_realms).toBe(12)
        const cached = client.getQueryCache().find({ queryKey: ["realm-usage", "monitoring-key-1", "summary", "7d"] })
        expect(cached).toBeDefined()
        expect(REALM_USAGE_STALE_MS).toBeGreaterThanOrEqual(5 * 60_000)
    })

    it("serves a remount from cache without a second request", async () => {
        fetchMock.mockImplementation(async () => jsonResponse(summary()))
        const first = renderHook(() => useRealmUsageSummary("24h"), { wrapper })
        await waitFor(() => expect(first.result.current.isSuccess).toBe(true))
        first.unmount()
        const second = renderHook(() => useRealmUsageSummary("24h"), { wrapper })
        expect(second.result.current.data?.active_realms).toBe(12)
        expect(fetchMock).toHaveBeenCalledTimes(1)
    })

    it("does not retry a 400 (chain not served)", async () => {
        fetchMock.mockImplementation(async () => textResponse("invalid chain ID", 400))
        const { result } = renderHook(() => useRealmUsageSummary("7d"), { wrapper })
        await waitFor(() => expect(result.current.isError).toBe(true))
        expect((result.current.error as RealmUsageError).kind).toBe("unavailable")
        expect(fetchMock).toHaveBeenCalledTimes(1)
    })

    it("retries a 503 once, then reports busy", async () => {
        fetchMock.mockImplementation(async () => textResponse("Realm usage data temporarily unavailable", 503))
        const { result } = renderHook(() => useRealmUsageSummary("7d"), { wrapper })
        await waitFor(() => expect(result.current.isError).toBe(true))
        expect((result.current.error as RealmUsageError).kind).toBe("busy")
        expect(fetchMock).toHaveBeenCalledTimes(2)
    })

    it("recovers when the retry succeeds", async () => {
        fetchMock
            .mockImplementationOnce(async () => textResponse("busy", 503))
            .mockImplementation(async () => jsonResponse(summary()))
        const { result } = renderHook(() => useRealmUsageSummary("7d"), { wrapper })
        await waitFor(() => expect(result.current.isSuccess).toBe(true))
        expect(fetchMock).toHaveBeenCalledTimes(2)
    })
})

describe("dependent hooks", () => {
    it("top and packages wait until enabled", async () => {
        fetchMock.mockImplementation(async (url: string) =>
            jsonResponse(url.includes("/top") ? top() : packages()))
        const { result, rerender } = renderHook(({ on }) => ({
            top: useRealmUsageTop("7d", "gas", on),
            packages: useRealmUsagePackages(on),
        }), { wrapper, initialProps: { on: false } })
        expect(result.current.top.fetchStatus).toBe("idle")
        expect(fetchMock).not.toHaveBeenCalled()
        rerender({ on: true })
        await waitFor(() => expect(result.current.top.isSuccess && result.current.packages.isSuccess).toBe(true))
        expect(result.current.top.data?.realms).toHaveLength(2)
        expect(result.current.packages.data?.packages).toHaveLength(2)
    })

    it("the realm detail does not run without a path", () => {
        renderHook(() => useRealmUsageDetail(null, "7d"), { wrapper })
        expect(fetchMock).not.toHaveBeenCalled()
    })
})
