import { test, expect, type Page, type Route } from '@playwright/test'
import { fulfillOnchainReads, mockAppChainStatus, GNO_MONITORING_HOST } from './helpers/onchain'

/**
 * Usage page (/:network/usage) over a stubbed gnomonitoring realm usage API.
 *
 * gnomonitoring's CORS list does not include localhost or deploy previews, so
 * this spec never reaches the live API: every /api/realms/* call is answered
 * here, and the gno RPC reads the app boot makes are fulfilled offline.
 */

const FIRST_ENABLED = '2026-12-14T13:12:00Z'

function coverage(over: Record<string, unknown> = {}) {
    return {
        enabled: true, first_enabled_at: '2026-11-01T00:00:00Z', starts_after_window: false, ends_before_window: false,
        partial_days: [], unrolled_days: [], daily_as_of: null, pending_heights: 0, ...over,
    }
}

function totals(over: Record<string, unknown> = {}) {
    return {
        calls: 1200, calls_failed: 30, failure_rate: 0.025, distinct_callers: 45, gas_used: 9_800_000, gas_estimated: 0,
        gas_is_estimated: false, fees_ugnot: 2_500_000, storage_bytes_delta: 2048, deposit_delta_ugnot: 0, indirect_writes: 0, ...over,
    }
}

function windowOf(chain: string, period: string, cov = coverage()) {
    return { chain_id: chain, period, from: '2026-12-07T00:00:00Z', to: '2026-12-14T15:00:00Z', source: period === '24h' ? 'raw' : 'daily', coverage: cov }
}

interface StubOptions {
    /** Answer for /api/realms/summary; default a full window. */
    summary?: (url: URL) => { status: number; body: unknown }
}

/** Serve /api/realms/* for `chain`, and record every requested URL. */
async function stubRealmUsage(page: Page, chain: string, opts: StubOptions = {}): Promise<URL[]> {
    const seen: URL[] = []
    await page.route(GNO_MONITORING_HOST, async (route: Route) => {
        const url = new URL(route.request().url())
        seen.push(url)
        const period = url.searchParams.get('period') ?? '7d'
        const json = (body: unknown, status = 200) => route.fulfill({
            status, contentType: typeof body === 'string' ? 'text/plain' : 'application/json',
            body: typeof body === 'string' ? body : JSON.stringify(body),
        })
        switch (url.pathname) {
            case '/api/realms/summary': {
                if (opts.summary) {
                    const r = opts.summary(url)
                    return json(r.body, r.status)
                }
                return json({
                    ...windowOf(chain, period), totals: totals(), active_realms: 12,
                    transactions: { since: '2026-12-07T00:00:00Z', retention_limited: false, txs: 980, txs_failed: 20, tx_failure_rate: 20 / 980 },
                })
            }
            case '/api/realms/top':
                return json({
                    ...windowOf(chain, period), sort: url.searchParams.get('sort') ?? 'calls', limit: 20,
                    realms: [totals({ pkg_path: 'gno.land/r/demo/boards', calls: 800 }), totals({ pkg_path: 'gno.land/r/gnoland/users', calls: 400 })],
                })
            case '/api/realms/packages':
                return json({
                    chain_id: chain, since: 0, limit: 20, coverage: coverage(),
                    packages: [{ pkg_path: 'gno.land/r/alice/poll', kind: 'realm', status: 'enabled', submitted_height: 100, enabled_height: 120, rejected_height: null, file_count: 3, source_bytes: 4096 }],
                })
            case '/api/realms/realm':
                return json({
                    ...windowOf(chain, period), totals: totals({ pkg_path: url.searchParams.get('path') }), series_bucket: 'day',
                    series: [
                        { bucket: '2026-12-12T00:00:00Z', calls: 300, calls_failed: 10, gas_used: 2_000_000, gas_estimated: 0, fees_ugnot: 500_000, storage_bytes_delta: 512 },
                        { bucket: '2026-12-13T00:00:00Z', calls: 500, calls_failed: 20, gas_used: 4_000_000, gas_estimated: 0, fees_ugnot: 900_000, storage_bytes_delta: 1024 },
                    ],
                    top_functions: [{ func: 'CreateThread', calls: 600, failures: 25 }],
                    top_error_kinds: { since: '2026-12-07T00:00:00Z', retention_limited: false, kinds: [{ error_kind: 'insufficient funds', count: 18 }] },
                })
            default:
                // Other monitoring reads of the shell (chain health, ...) get an empty answer.
                return json([])
        }
    })
    return seen
}

async function bootOffline(page: Page, chainId: string) {
    await fulfillOnchainReads(page, ({ method }) => (method === 'status' ? mockAppChainStatus(chainId) : null))
}

test.describe('Usage page', () => {
    for (const { key, chain } of [{ key: 'mainnet', chain: 'gnoland-1' }, { key: 'onyx', chain: 'onyx-1' }]) {
        test(`renders realm usage on ${chain}`, async ({ page }) => {
            await bootOffline(page, chain)
            const seen = await stubRealmUsage(page, chain)
            await page.goto(`/${key}/usage`)

            await expect(page.getByTestId('usage-page')).toBeVisible({ timeout: 20_000 })
            await expect(page.getByTestId('usage-tile-txs')).toContainText('980')
            await expect(page.getByTestId('usage-top-table')).toContainText('gno.land/r/demo/boards')
            await expect(page.getByTestId('usage-packages')).toContainText('gno.land/r/alice/poll')

            await page.getByRole('button', { name: 'gno.land/r/demo/boards' }).click()
            const drawer = page.getByTestId('usage-drawer')
            await expect(drawer).toContainText('CreateThread')
            await expect(drawer.getByTestId('usage-series-chart')).toBeVisible()
            // Bars are drawn, not just an empty frame. Quiet days are zero-height
            // bars, which recharts renders without a path.
            await expect(drawer.locator('.recharts-bar-rectangle path').first()).toBeVisible()
            expect(await drawer.locator('.recharts-bar-rectangle path').count()).toBeGreaterThanOrEqual(2)
            await page.keyboard.press('Escape')
            await expect(drawer).toBeHidden()

            const realmCalls = seen.filter(u => u.pathname.startsWith('/api/realms/'))
            expect(realmCalls.length).toBeGreaterThanOrEqual(4)
            for (const u of realmCalls) expect(u.searchParams.get('chain')).toBe(chain)
            expect(seen.some(u => u.pathname.startsWith('/admin/'))).toBe(false)
        })
    }

    test('shows not available when gnomonitoring rejects the chain', async ({ page }) => {
        await bootOffline(page, 'test-13')
        await stubRealmUsage(page, 'test-13', { summary: () => ({ status: 400, body: 'invalid chain ID' }) })
        await page.goto('/test13/usage')
        await expect(page.getByTestId('usage-state-unavailable')).toBeVisible({ timeout: 20_000 })
    })

    test('shows data since the first counted block for a partly covered window', async ({ page }) => {
        await bootOffline(page, 'gnoland-1')
        await stubRealmUsage(page, 'gnoland-1', {
            summary: url => ({
                status: 200,
                body: {
                    ...windowOf('gnoland-1', url.searchParams.get('period') ?? '7d', coverage({ first_enabled_at: FIRST_ENABLED, starts_after_window: true })),
                    totals: totals({ gas_is_estimated: true, gas_estimated: 1000 }), active_realms: 3,
                    transactions: { since: FIRST_ENABLED, retention_limited: false, txs: 0, txs_failed: 0, tx_failure_rate: null },
                },
            }),
        })
        await page.goto('/mainnet/usage')
        await expect(page.getByTestId('usage-coverage-since')).toContainText('Data since Dec 14, 2026, 13:12 UTC', { timeout: 20_000 })
        await expect(page.getByTestId('usage-tile-failure')).toContainText('no transactions')
        await expect(page.getByTestId('usage-tile-gas')).toContainText('estimated')
    })

    test('offers a retry when gnomonitoring is busy', async ({ page }) => {
        let busy = true
        await bootOffline(page, 'gnoland-1')
        await stubRealmUsage(page, 'gnoland-1', {
            summary: url => busy
                ? { status: 503, body: 'Realm usage data temporarily unavailable' }
                : { status: 200, body: { ...windowOf('gnoland-1', url.searchParams.get('period') ?? '7d'), totals: totals(), active_realms: 12, transactions: { since: '2026-12-07T00:00:00Z', retention_limited: false, txs: 980, txs_failed: 20, tx_failure_rate: 0.02 } } },
        })
        await page.goto('/mainnet/usage')
        const state = page.getByTestId('usage-state-busy')
        await expect(state).toBeVisible({ timeout: 20_000 })
        busy = false
        await state.getByRole('button', { name: 'Retry' }).click()
        await expect(page.getByTestId('usage-top-table')).toBeVisible()
    })

    test('falls back to 7 days when 30 days exceeds retention', async ({ page }) => {
        await bootOffline(page, 'gnoland-1')
        await stubRealmUsage(page, 'gnoland-1', {
            summary: url => url.searchParams.get('period') === '30d'
                ? { status: 400, body: 'period 30d is longer than the realm usage data retention (14 days)' }
                : { status: 200, body: { ...windowOf('gnoland-1', '7d'), totals: totals(), active_realms: 12, transactions: { since: '2026-12-07T00:00:00Z', retention_limited: false, txs: 980, txs_failed: 20, tx_failure_rate: 0.02 } } },
        })
        await page.goto('/mainnet/usage?period=30d')
        const state = page.getByTestId('usage-state-retention')
        await expect(state).toBeVisible({ timeout: 20_000 })
        await state.getByRole('button', { name: 'Show the last 7 days' }).click()
        await expect(page.getByTestId('usage-top-table')).toBeVisible()
        await expect(page).toHaveURL(/period=7d/)
    })

    test('keeps the realm drawer pinned to the viewport when the page is scrolled', async ({ page }) => {
        await page.setViewportSize({ width: 1280, height: 480 })
        await bootOffline(page, 'gnoland-1')
        await stubRealmUsage(page, 'gnoland-1')
        await page.goto('/mainnet/usage')
        const link = page.getByRole('button', { name: 'gno.land/r/gnoland/users' })
        await expect(link).toBeVisible({ timeout: 20_000 })
        await page.getByTestId('usage-packages').scrollIntoViewIfNeeded()
        // The page wrapper's fade-in leaves a transform on it while it runs (and for
        // good with fill-mode "both" where the browser keeps it): a transformed
        // ancestor would make the fixed drawer scroll with the page. Pin one on.
        await page.getByTestId('usage-page').evaluate(el => { el.style.transform = 'translateY(0)' })
        await link.click()
        const drawer = page.getByTestId('usage-drawer')
        await expect(drawer).toContainText('CreateThread')
        // Wait for the slide-in to end, then check the panel covers the viewport height.
        await drawer.evaluate(el => Promise.all(el.getAnimations().map(a => a.finished)))
        const box = await drawer.boundingBox()
        expect(box).not.toBeNull()
        expect(Math.round(box!.y)).toBe(0)
        expect(Math.round(box!.y + box!.height)).toBe(480)
    })
})
