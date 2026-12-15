import { expect, test, type Page } from '@playwright/test'
import { OS_ON } from '../../playwright.os.config'
import { abortOnchainReads, GNO_MONITORING_HOST } from '../helpers/onchain'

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
