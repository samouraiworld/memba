import { expect, test, type Page } from '@playwright/test'
import { OS_ON } from '../../playwright.os.config'
import { abortOnchainReads, GNO_MONITORING_HOST } from '../helpers/onchain'
import { detail, packages, summary, top } from '../../src/test/realmUsageFixtures'

// Usage is its own Memba OS app (/os/usage): the window opens the classic Usage page.
// gnomonitoring is stubbed to refuse the chain, so the page settles on its
// "not available" state without reaching the live API.
async function guest(page: Page) {
    await page.route(/memba\.v1\.|https?:\/\/[^/]*gnolove|plausible\.io|sentry\.|clerk[.-]/, (route) => route.abort())
    await abortOnchainReads(page)
    await page.route(GNO_MONITORING_HOST, (route) => route.fulfill({ status: 400, contentType: 'text/plain', body: 'invalid chain ID' }))
}

test('Usage opens as its own app window', async ({ page }) => {
    await guest(page)
    await page.addInitScript(() => {
        localStorage.setItem('memba_os_skip_intro', '1')
        localStorage.setItem('memba_os_booted', '1')
    })
    await page.goto(`${OS_ON}/os/usage`)
    const usage = page.getByRole('region', { name: 'Usage', exact: true })
    await expect(usage.getByTestId('usage-page')).toBeVisible({ timeout: 20_000 })
    await expect(usage.getByTestId('usage-state-unavailable')).toBeVisible()
    await expect(page.getByRole('region', { name: 'Explorer', exact: true })).toHaveCount(0)
})

// The drawer portals into the window's page; the window body (.os-wbody, a size
// container) is the containing block of its fixed panel, so the drawer covers
// the Usage window only, never the whole desktop.
test('keeps the realm drawer inside the Usage window', async ({ page }) => {
    await page.route(/memba\.v1\.|https?:\/\/[^/]*gnolove|plausible\.io|sentry\.|clerk[.-]/, (route) => route.abort())
    await abortOnchainReads(page)
    await page.route(GNO_MONITORING_HOST, (route) => {
        const path = new URL(route.request().url()).pathname
        const body = path.endsWith('/summary') ? summary() : path.endsWith('/top') ? top()
            : path.endsWith('/packages') ? packages() : path.endsWith('/realm') ? detail() : []
        return route.fulfill({ status: 200, contentType: 'application/json', body: JSON.stringify(body) })
    })
    await page.addInitScript(() => {
        localStorage.setItem('memba_os_skip_intro', '1')
        localStorage.setItem('memba_os_booted', '1')
    })
    await page.setViewportSize({ width: 1440, height: 900 })
    await page.goto(`${OS_ON}/os/usage?realm=gno.land/r/demo/boards`)
    const usage = page.getByRole('region', { name: 'Usage', exact: true })
    const drawer = usage.getByTestId('usage-drawer')
    await expect(drawer).toContainText('CreateThread', { timeout: 20_000 })
    await usage.evaluate((el) => Promise.all(el.getAnimations({ subtree: true }).map((a) => a.finished)))
    const win = (await usage.boundingBox())!
    for (const box of [await drawer.boundingBox(), await usage.locator('.usage-drawer-overlay').boundingBox()]) {
        expect(box).not.toBeNull()
        expect(box!.x).toBeGreaterThanOrEqual(win.x - 1)
        expect(box!.y).toBeGreaterThanOrEqual(win.y - 1)
        expect(box!.x + box!.width).toBeLessThanOrEqual(win.x + win.width + 1)
        expect(box!.y + box!.height).toBeLessThanOrEqual(win.y + win.height + 1)
    }
})
