/**
 * A ready server's recommendation (ADR-114, amended 2026-11-29): Settings →
 * Computers → Get a ready server shows the period switch and the two sizes
 * side by side, the one this computer's week points to marked *Recommended for you* with its
 * measured reason; the overload banner names the benefit, the reason and the
 * price, and its Get a ready server opens a dialog whose Continue makes the
 * same order. It fits a phone's width without a sideways scroll.
 *
 * The advice, the sizes and the order are answered at the page: nothing
 * reaches caprock.dev or Stripe.
 */
import { expect, test } from './fixtures'

const ID = 'c'.repeat(32)
const WHY = 'Memory ran short on 4 of the last 7 days.'
const REASON = 'You usually run 6–8 agents at once, they held up to 14 GB together, and this Mac ran short of memory 5 times this week: more than a 24 GB server leaves them.'
const json = (b: unknown, status = 200) => ({ status, contentType: 'application/json', body: JSON.stringify(b) })

for (const width of [1440, 390]) {
  test(`Get a ready server at ${width} px: two sizes, the recommended one marked; the banner opens the order`, async ({ app, page }) => {
    test.setTimeout(60_000)
    const ordered: unknown[] = []
    await page.route(/\/v1\/machines\/server-advice$/, (r) => r.fulfill(json({
      stats: { days: 7, minutes: 9000, peak_agents: 8, typical_agents: 6, peak_agent_bytes: 14 * 2 ** 30, short_times: 5, short_minutes: 40 },
      recommend: '48', reason: REASON, suggest: true, suggest_reason: WHY,
    })))
    await page.route(/\/v1\/machines\/server-orders$/, (r) => r.fulfill(json({ sizes: [{ id: '24', memory: '24 GB', price_usd: 39, year_usd: 390 }, { id: '48', memory: '48 GB', price_usd: 59, year_usd: 590 }], orders: [] })))
    await page.route(/\/v1\/machines\/server-order$/, (r) => {
      ordered.push(r.request().postDataJSON())
      return r.fulfill(json({ id: ID, size: '48', pay_url: `https://buy.stripe.com/test?client_reference_id=server-48-${ID}`, expires_at: Date.now() + 86_400_000 }))
    })
    await page.setViewportSize({ width, height: 900 })
    await app.open()
    await page.evaluate(() => { window.open = () => null })
    await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/computers`)
    await page.getByRole('radio', { name: /This is where I work/ }).click()

    await page.locator('[data-ready-server-open]').click()
    const pick = page.locator('[data-ready-server="pick"]')
    await expect(pick.locator('[data-ready-server-reason]')).toHaveText(REASON)
    const big = pick.locator('[data-ready-server-size="48"]')
    await expect(big).toContainText('Recommended for you')
    await expect(big).toHaveAttribute('aria-checked', 'true')
    await expect(pick.locator('[data-ready-server-size="24"]')).toContainText('$39 / month')
    // No switch for the banner (owner, 2026-12-07): its own answers quiet it.
    await expect(page.getByText('Suggest a ready server when this', { exact: false })).toHaveCount(0)
    const over = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(over).toBeLessThanOrEqual(0)

    // The banner: the benefit, the measured reason and the price, How it works, the same order.
    const banner = page.getByRole('region', { name: 'A ready server' })
    await expect(banner).toContainText(WHY)
    await expect(banner).toContainText('Give your agents 48 GB')
    await expect(banner).toContainText('From $39 a month, cancel any time.')
    await expect(banner.getByRole('button', { name: 'Remind me later' })).toBeVisible()
    await expect(banner.getByRole('button')).toHaveCount(3)
    await banner.getByRole('button', { name: 'Details and price…' }).click()
    const dialog = page.getByRole('dialog', { name: 'A ready server' })
    await expect(dialog.locator('[data-ready-offer-points] li')).toHaveCount(3)
    await expect(dialog.getByRole('button', { name: /How it works and prices compared/ })).toBeVisible()
    await expect(dialog.locator('[data-ready-server-size="48"]')).toContainText('Recommended for you')
    const wide = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth)
    expect(wide).toBeLessThanOrEqual(0)
    // Yearly keeps the recommended size; the button names the year's charge.
    await dialog.locator('[data-ready-server-period-option="year"]').click()
    await expect(dialog.locator('[data-ready-server-size="48"]')).toHaveAttribute('aria-checked', 'true')
    await dialog.getByRole('button', { name: 'Continue to payment · $590 a year' }).click()
    await expect(dialog.getByText('Finish paying on Stripe')).toBeVisible()
    expect(ordered).toEqual([{ size: '48', period: 'year' }])
  })
}
