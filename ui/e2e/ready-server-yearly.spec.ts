/**
 * Get a ready server, paid monthly or yearly (ADR-114, amended 2026-11-29):
 * a Monthly | Yearly switch above the two sizes, each card with that
 * period's price, the button naming the charge, and the order sent with the
 * period chosen. It fits a phone's width without a sideways scroll.
 *
 * The order routes are answered at the page: nothing reaches caprock.dev or
 * Stripe, and the shared stand's daemon makes no key.
 */
import { expect, test } from './fixtures'

const ID = 'a'.repeat(32)
const SIZES = [
  { id: '24', memory: '24 GB', price_usd: 39, year_usd: 390 },
  { id: '48', memory: '48 GB', price_usd: 59, year_usd: 590 },
]
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

for (const width of [1440, 390]) {
  test(`Get a ready server at ${width} px: monthly by default, yearly one click away, the charge on the button`, async ({ app, page }) => {
    test.setTimeout(60_000)
    const asked: unknown[] = []
    await page.route(/\/v1\/machines\/server-orders$/, (r) => r.fulfill(json({ sizes: SIZES, orders: [] })))
    await page.route(/\/v1\/machines\/server-order$/, (r) => {
      asked.push(r.request().postDataJSON())
      return r.fulfill(json({ id: ID, size: '48', period: 'year', pay_url: `https://buy.stripe.com/test?client_reference_id=server-48-${ID}`, expires_at: Date.now() + 86_400_000 }))
    })
    await page.route(/\/v1\/machines(\?.*)?$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json({ machines: [] })) : r.fallback()))
    await page.route(/\/v1\/machines\/sessions$/, (r) => r.fulfill(json({ machines: [] })))
    // Stripe's page is never opened for real.
    await page.addInitScript(() => { window.open = () => null })
    await page.setViewportSize({ width, height: 900 })
    await app.open()
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
    await page.getByRole('radio', { name: /This is where I work/ }).click()

    await page.getByRole('button', { name: 'Get a ready server' }).click()
    const panel = page.locator('[data-ready-server="pick"]')
    await expect(panel).toBeVisible()
    await expect(panel.getByRole('radio', { name: 'Monthly' })).toHaveAttribute('aria-checked', 'true')
    await expect(panel.locator('[data-ready-server-price]')).toHaveText(['$39 / month', '$59 / month'])
    await expect(panel.locator('[data-ready-server-order]')).toHaveText('Continue to payment · $39 a month')

    await panel.getByRole('radio', { name: /Yearly/ }).click()
    await expect(panel.locator('[data-ready-server-price]')).toHaveText([
      '$390 / year$32.50 a month · 2 months free',
      '$590 / year$49.17 a month · 2 months free',
    ])
    await panel.locator('[data-ready-server-size="48"]').click()
    await expect(panel.locator('[data-ready-server-order]')).toHaveText('Continue to payment · $590 a year')
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(over).toBeLessThanOrEqual(0)
    if (process.env.READY_SERVER_SHOT) await page.screenshot({ path: `${process.env.READY_SERVER_SHOT}-${width}.png`, fullPage: true })

    await panel.locator('[data-ready-server-order]').click()
    await expect(page.locator('[data-ready-server="paying"]')).toBeVisible()
    expect(asked).toEqual([{ size: '48', period: 'year' }])
  })
}
