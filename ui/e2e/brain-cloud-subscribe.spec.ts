/**
 * 2nd Brain Cloud, Subscribe to active (ADR-119, amended 2026-11-30):
 * Settings → 2nd Brain shows the offer where the backup's upload would be,
 * *Subscribe…* opens the dialog, *Subscribe · $36 a year* opens Stripe's
 * payment link carrying only brain-<hash> and waits; when the payment
 * arrives the dialog says *2nd Brain Cloud is on.* and Settings names the
 * plan and its renewal.
 *
 * The daemon is the stand's own; caprock.dev is e2e/fake-site.ts, and the
 * test plays Stripe by telling it the hash was paid. The browser never
 * opens the link (window.open is caught).
 */
import { expect, test } from './fixtures'

test('Subscribe opens the payment link, waits, and turns 2nd Brain Cloud on', async ({ app, page, stand }) => {
  test.setTimeout(90_000)
  await page.addInitScript(() => {
    const w = window as unknown as { __opened: string[] }
    w.__opened = []
    window.open = (u?: string | URL) => { w.__opened.push(String(u ?? '')); return null }
  })
  await app.open()
  await page.goto(`${new URL(page.url()).origin}/?app=1#/settings/second-brain`)
  // The card's page opens on its tiles: 2nd Brain's unfolds its section.
  await page.locator('[data-settings-tile="settings-2nd-brain"]').click()

  const block = page.locator('[data-brain-backup]')
  const offer = block.locator('[data-brain-cloud-offer]')
  await expect(offer).toBeVisible({ timeout: 20_000 })
  await expect(offer).toContainText('$4 a month or $36 a year')
  await offer.getByRole('button', { name: 'Subscribe…' }).click()

  const dialog = page.getByRole('dialog', { name: '2nd Brain Cloud' })
  await expect(dialog).toBeVisible()
  await expect(dialog).toContainText('never links it to your payment')
  await expect(dialog).toContainText('Cancel any time; your copies stay at least 30 days.')
  await dialog.getByRole('button', { name: 'Subscribe · $36 a year' }).click()
  await expect(dialog.locator('[data-brain-cloud-waiting]')).toBeVisible()

  const opened = await page.evaluate(() => (window as unknown as { __opened: string[] }).__opened)
  expect(opened).toHaveLength(1)
  const link = new URL(opened[0]!)
  expect(`${link.origin}${link.pathname}`).toBe('https://buy.stripe.com/e2e-year')
  const ref = link.searchParams.get('client_reference_id') ?? ''
  expect(ref).toMatch(/^brain-[0-9a-f]{32}$/)
  expect([...link.searchParams.keys()]).toEqual(['client_reference_id'])

  // Stripe takes the payment; the site's webhook files it under the hash.
  const r = await fetch(`${stand.siteURL}/__e2e/pay`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ hash: ref.slice('brain-'.length), period: 'year' }),
  })
  expect(r.ok).toBe(true)

  await expect(dialog.getByText('2nd Brain Cloud is on.')).toBeVisible({ timeout: 20_000 })
  await expect(dialog.locator('[data-brain-cloud-settings]')).toBeVisible()
  await dialog.getByRole('button', { name: 'Close' }).last().click()

  await expect(block.locator('[data-brain-cloud-line]')).toHaveText('2nd Brain Cloud · yearly · renews 30 Nov 2027')
  await expect(block.locator('[data-brain-cloud-receipt]')).toBeVisible()
  await expect(offer).toHaveCount(0)
})

// The stand is shared and the test above may have paid on it, so this one
// answers for the subscription itself.
test('a Subscribe link from caprock.dev opens the dialog on its period and starts nothing', async ({ app, page }) => {
  let active = false
  const asked: string[] = []
  page.on('request', (r) => { if (r.url().includes('/brain/backup/subscribe')) asked.push(r.url()) })
  await page.route('**/v1/brain/backup', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback()
    const r = await route.fetch()
    const cloud = active
      ? { active: true, status: 'active', period: 'year', renews_at: 1827532800, on_sale: true, has_token: true }
      : { active: false, on_sale: true, has_token: false }
    await route.fulfill({ response: r, json: { ...(await r.json()), cloud } })
  })
  await app.open()
  const origin = new URL(page.url()).origin
  const dialog = page.getByRole('dialog', { name: '2nd Brain Cloud' })
  // A fresh load each time, as a link opened in a new tab is.
  const follow = async (query: string, tail: string) => {
    // The tab forgets it was the app's window; about:blank has no storage.
    await page.evaluate(() => sessionStorage.clear())
    await page.goto('about:blank')
    await page.goto(`${origin}/${query}#/settings/brain/${tail}`)
  }
  // No query is the plain dashboard a browser shows, ?app=1 the app's window.
  for (const [query, tail, label] of [['', 'subscribe-month', 'Subscribe · $4 a month'], ['?app=1', 'subscribe-year', 'Subscribe · $36 a year']] as const) {
    await follow(query, tail)
    await expect(dialog.getByRole('button', { name: label })).toBeVisible({ timeout: 20_000 })
    await expect(page.getByRole('tablist', { name: 'Terminals' })).toHaveCount(query ? 1 : 0)
    await expect.poll(() => new URL(page.url()).hash).toBe('#/settings/brain')
    await dialog.getByRole('button', { name: 'Close' }).last().click()
    await expect(dialog).toHaveCount(0)
    await expect(page.locator('[data-brain-cloud-offer]')).toBeInViewport()
  }
  active = true
  await follow('?app=1', 'subscribe-year')
  await expect(page.locator('[data-brain-cloud-line]')).toBeInViewport({ timeout: 20_000 })
  await expect(dialog).toHaveCount(0)
  expect(asked).toEqual([])
})
