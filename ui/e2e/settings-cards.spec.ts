/**
 * Settings as six cards (owner, 2026-12-16; lib/settingsRegistry.ts), as a
 * person reaches a setting in a browser:
 *
 * - the home's search finds "sleep" on another card, and a click lands on
 *   Keep awake on Devices, lit;
 * - a link from elsewhere — the limit strip's *Add an API key* — opens
 *   Agents on Subscriptions;
 * - All settings A–Z draws every section the computer Caprock runs on has.
 *
 * Nothing is written: the limit and the sign-ins are answered at the page.
 */
import { expect, test } from './fixtures'

test('the home search finds Keep awake by "sleep" and lands on it on Devices', async ({ app, page }) => {
  await app.open()
  await app.sidebar.getByRole('button', { name: /^Settings/ }).click()
  await expect(page.locator('[data-settings-view="home"]')).toBeVisible()
  await expect(page.locator('[data-settings-card]')).toHaveCount(6)
  await page.getByRole('searchbox', { name: 'Search settings' }).fill('sleep')
  const results = page.getByRole('list', { name: 'Settings found' })
  const first = results.getByRole('button').first()
  await expect(first).toContainText('Devices ›')
  await expect(first).toContainText('Keep awake')
  await first.click()
  await expect(page).toHaveURL(/#\/settings\/devices$/)
  const section = page.locator('#settings-keep-awake')
  await expect(section).toHaveAttribute('data-settings-lit', '')
  await expect(section).toBeInViewport()
  // A card's page starts with an empty field: the card whole, not filtered.
  await expect(page.locator('[data-settings-section]').first()).toBeVisible()
  expect(await page.locator('[data-settings-section]:not([hidden])').count()).toBeGreaterThan(1)
})

test('Add an API key on the limit strip opens Agents on Subscriptions', async ({ app, page }) => {
  const s = app.session('alpha')
  // The stand's alpha, stopped at its plan's limit, and no other sign-in to continue on.
  await page.route(/\/v1\/sessions(\?|$)/, async (route) => {
    if (route.request().method() !== 'GET') return route.continue()
    const r = await route.fetch()
    const body = await r.json() as { sessions?: { session_id: string; limit_hit?: unknown }[] } | { session_id: string; limit_hit?: unknown }[]
    const list = Array.isArray(body) ? body : body.sessions ?? []
    for (const x of list) if (x.session_id === s.id) x.limit_hit = { at: Date.now(), window: 'five_hour' }
    await route.fulfill({ response: r, json: body })
  })
  await page.route(/\/v1\/subscriptions$/, (route) => route.request().method() === 'GET'
    ? route.fulfill({ json: { agents: [] } })
    : route.continue())
  await app.open()
  await app.openSession('alpha')
  const strip = page.locator('[data-limit-strip]')
  await expect(strip).toBeVisible()
  await strip.getByRole('button', { name: 'Add an API key' }).click()
  await expect(page).toHaveURL(/#\/settings\/agents$/)
  await expect(page.getByRole('heading', { name: 'Agents', level: 1 })).toBeVisible()
  const section = page.locator('#subscriptions')
  await expect(section).toHaveAttribute('data-settings-lit', '')
  await expect(section).toBeInViewport()
})

test('All settings A–Z draws every section, A to Z', async ({ app, page }) => {
  await app.open()
  await app.sidebar.getByRole('button', { name: /^Settings/ }).click()
  await page.locator('[data-settings-all]').click()
  await expect(page).toHaveURL(/#\/settings\/all$/)
  await expect(page.getByRole('heading', { name: 'All settings', level: 1 })).toBeVisible()
  // The owner's sections in the app; the shell-only ones (Tauri) are not in a browser.
  for (const title of ['After an API error', 'Appearance', 'Computers', 'Keep awake', 'Plan', 'Servers', 'Storage', 'Subscriptions', 'Telegram', 'Use on your phone', 'Updates', 'When a limit is reached']) {
    await expect(page.locator(`[data-settings-section="${title}"]`)).toBeAttached()
  }
  const titles = await page.locator('[data-settings-section]').evaluateAll((els) => els.map((e) => e.getAttribute('data-settings-section') ?? ''))
  expect(titles.length).toBeGreaterThanOrEqual(30)
  expect(titles).toEqual([...titles].sort((a, b) => a.localeCompare(b, 'en', { sensitivity: 'base' })))
  // Back to the home on Escape, and closed from there.
  await page.locator('body').press('Escape')
  await expect(page).toHaveURL(/#\/settings$/)
})
