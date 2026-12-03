/**
 * The plan limits moved from the left to the right (owner, 2026-12-01,
 * translated: "agreed on every point"): no Weekly limit line at the bottom of
 * the sidebar, and the inspector's Plan limits listing each subscription
 * used in the last seven days — this session's own big, what is LEFT of its
 * tighter window with its plan button, the others as tiles (owner,
 * 2026-12-02, mockup B+C), one not used for a week left out — fitting a 280 px
 * inspector open and folded, nothing growing on hover, the fold's arrow
 * saying which, and the heading's › opening the full Plan limits. Two Claude
 * Code sign-ins and Codex's are stubbed at the page;
 * the plan windows are in the day's summary, so the old line would have shown.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const NOW_S = Math.floor(Date.now() / 1000)
const win = (window: 'five_hour' | 'seven_day', used: number) => ({
  window, used_percentage: used, resets_at: NOW_S + (window === 'five_hour' ? 3 : 3 * 24) * 3600, observed_at: Date.now() - 60_000,
})
const signIn = (agent: 'claude' | 'codex', id: string, label: string, sessions: number, five: number, week: number) => ({
  id, agent, label, default: id === 'default', preferred: id === 'default', dir: `/tmp/${id}`, signed_in: true,
  login_command: `${agent} login`, windows: [win('five_hour', five), win('seven_day', week)],
  sessions_7d: sessions, cost_7d_usd: 12, running: 0,
})
const SUBS = {
  home: '/tmp',
  agents: [
    { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [
      signIn('claude', 'default', 'Own sign-in', 38, 38, 21),
      signIn('claude', 'zen', 'Zen', 9, 66, 29),
      signIn('claude', 'idle', 'Idle Pro', 0, 5, 5),
    ] },
    { agent: 'codex', label: 'Codex', installed: true, subscriptions: [
      signIn('codex', 'default', 'Own sign-in', 45, 4, 45),
    ] },
  ],
}
const LIMITS = {
  rate_limits: { five_hour: { used_percentage: 38, resets_at: NOW_S + 3 * 3600 }, seven_day: { used_percentage: 79, resets_at: NOW_S + 3 * 86400 } },
}

async function stub(page: Page): Promise<void> {
  await page.route(/\/v1\/stats\/summary\b/, async (r) => {
    const res = await r.fetch()
    const body = await res.json().catch(() => ({}))
    await r.fulfill(json({ ...body, ...LIMITS }))
  })
  await page.route(/\/v1\/stats\/limits\b/, (r) => r.fulfill(json(LIMITS)))
  await page.route(/\/v1\/subscriptions$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json(SUBS)) : r.fallback()))
}

test('no Weekly limit on the left; on the right a row per subscription used this week, this session first', async ({ app, page }) => {
  await stub(page)
  await app.open()
  await app.openSession('alpha')

  // The left: 2nd Brain sits on the footer, no plan line between them.
  await expect(app.sidebar.locator('[data-today-line]')).toHaveCount(0)
  await expect(app.sidebar.getByText(/Weekly limit|5-hour limit/)).toHaveCount(0)
  await expect(app.sidebar.getByRole('region', { name: 'Today' })).toHaveCount(0)

  // The right: this session's own subscription big and open by default — what
  // is LEFT of its tighter window, said so — then a tile for each of the two
  // others used this week, the unused sign-in left out (owner, 2026-12-02,
  // mockup B+C).
  const plan = page.getByRole('region', { name: 'Plan limits' })
  const rows = plan.locator('[data-plan-row]')
  await expect(rows).toHaveCount(3)
  expect(await rows.evaluateAll((els) => els.map((e) => e.getAttribute('data-plan-row')))).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  const fold = plan.getByRole('button', { name: 'Plan limits' })
  await expect(fold).toHaveAttribute('aria-expanded', 'true')
  await expect(fold.locator('svg')).toHaveAttribute('data-chevron', 'down')
  const own = plan.locator('[data-plan-own] [data-plan-row]')
  await expect(own).toHaveAttribute('data-current', 'true')
  await expect(own.locator('[data-plan-big] [data-plan-left]')).toHaveText('62%')
  await expect(own.locator('[data-plan-caption]')).toHaveText('of the 5-hour limit left')
  await expect(own.locator('[data-plan-big] [data-plan-left]')).toHaveAttribute('title', /38% used/)
  await expect(own.locator('[data-plan-battery] [data-plan-tick]')).toBeVisible()
  // The tick stands in a gap, the same space to the segment on either side
  // (owner, 2026-12-03: the spacing by the stick looked asymmetric).
  const sides = await own.locator('[data-plan-battery]').evaluate((bat) => {
    const t = bat.querySelector<HTMLElement>('[data-plan-tick]')!.getBoundingClientRect()
    const mid = t.left + t.width / 2
    const segs = [...bat.querySelectorAll<HTMLElement>(':scope > span:not([data-plan-tick])')].map((s) => s.getBoundingClientRect())
    const before = segs.filter((s) => s.right <= mid).at(-1)
    const after = segs.find((s) => s.left >= mid)
    return { left: before ? mid - before.right : -1, right: after ? after.left - mid : -1 }
  })
  expect(sides.left).toBeGreaterThan(0)
  expect(Math.abs(sides.left - sides.right)).toBeLessThanOrEqual(0.5)
  await expect(own.locator('[data-plan-pace]')).toHaveText(/^On track: 38% used, \d+% of the 5 hours gone$/)
  await expect(own.locator('[data-plan-window="seven_day"]')).toContainText('79% left')
  await expect(own.locator('[data-plan-button]')).toBeVisible()
  const others = plan.locator('[data-plan-others]')
  // Zen's tighter window has 34% left: amber, in its tile, with a mini bar.
  await expect(others.locator('[data-plan-row="claude:zen"] [data-plan-left]')).toHaveText('34%')
  await expect(others.locator('[data-plan-row="claude:zen"] [data-plan-left]')).toHaveClass(/text-warn/)
  await expect(others.locator('[data-plan-row="codex:default"]')).toContainText('Codex')
  await expect(others.locator('[data-plan-row] [data-plan-bar]')).toHaveCount(2)

  /** Whether the name line is one line with its pieces whole, and nothing reaches past the section. */
  const fits = () => plan.evaluate((sec) => {
    const l = sec.querySelector<HTMLElement>('[data-plan-own] [data-plan-line]')!
    const parts = [...l.querySelectorAll<HTMLElement>('[data-plan-button], [data-plan-left], [data-plan-reset]')]
    const edge = sec.getBoundingClientRect().right + 0.5
    return l.getBoundingClientRect().height < 24
      && parts.filter((p) => p.offsetWidth > 0).every((p) => p.scrollWidth <= p.clientWidth + 0.5 && p.getClientRects().length === 1)
      && [...sec.querySelectorAll<HTMLElement>('*')].every((el) => el.offsetWidth === 0 || el.getBoundingClientRect().right <= edge)
  })
  const sideways = () => page.getByRole('complementary', { name: 'Inspector' }).evaluate((el) => el.scrollWidth - el.clientWidth)
  for (const w of ['400px', '280px']) {
    await page.evaluate((v) => document.documentElement.style.setProperty('--app-inspector-w', v), w)
    await expect.poll(fits).toBe(true)
    expect(await sideways()).toBeLessThanOrEqual(0)
  }

  // Nothing grows on hover or focus: the resets and sessions are in the tooltip.
  const height = () => plan.evaluate((el) => el.getBoundingClientRect().height)
  const before = await height()
  await own.hover()
  await others.locator('[data-plan-row="codex:default"]').hover()
  expect(await height()).toBe(before)
  await expect(others.locator('[data-plan-row="codex:default"]')).toHaveAttribute('title', /7 days: 45 sessions/)

  // Folded: the name, the plan button and "62% left" on one line, one thin
  // bar with its tick under it; the arrow points right.
  await fold.click()
  await expect(fold).toHaveAttribute('aria-expanded', 'false')
  await expect(fold.locator('svg')).toHaveAttribute('data-chevron', 'right')
  await expect(own.locator('[data-plan-big]')).toHaveCount(0)
  await expect(others).toHaveCount(0)
  await expect(own.locator('[data-plan-line]')).toContainText('62%left')
  await expect(own.locator(':scope > [data-plan-bar] [data-plan-tick]')).toBeVisible()
  await expect(own.locator('[data-plan-button]')).toBeVisible()
  await expect.poll(fits).toBe(true)
  await fold.click()
  await expect(fold).toHaveAttribute('aria-expanded', 'true')

  // The plan button opens the presets, inside the inspector; Escape closes it.
  await own.locator('[data-plan-button]').click()
  const menu = page.getByRole('menu', { name: 'Plan' })
  await expect(menu.getByRole('menuitemradio')).toHaveCount(6)
  const [m, side] = await Promise.all([menu.boundingBox(), page.getByRole('complementary', { name: 'Inspector' }).boundingBox()])
  expect(m!.x).toBeGreaterThanOrEqual(side!.x)
  expect(m!.x + m!.width).toBeLessThanOrEqual(side!.x + side!.width + 0.5)
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)

  // The › opens the full Plan limits.
  const open = plan.getByRole('link', { name: 'Open plan limits' })
  await open.click()
  await expect.poll(() => page.evaluate(() => location.hash)).toBe('#/cost?section=limits')
  await expect(page.locator('#plan-limits')).toBeVisible()
})

// Ultra has no five-hour limit (owner, 2026-12-02, translated: "yes" to
// hiding its *5-hour · no reading yet* line): on an Ultra sign-in that
// reports only the week, the block draws the week alone, open and folded.
test('an Ultra sign-in that reports no 5-hour window has no 5-hour line', async ({ app, page }) => {
  const weekOnly = { rate_limits: { seven_day: { used_percentage: 30, resets_at: NOW_S + 3 * 86400 } } }
  const ultra = { ...SUBS, agents: [{ ...SUBS.agents[0]!, subscriptions: [{ ...signIn('claude', 'default', 'Own sign-in', 12, 0, 30), windows: [win('seven_day', 30)] }] }] }
  await page.route(/\/v1\/stats\/summary\b/, async (r) => {
    const res = await r.fetch()
    const body = await res.json().catch(() => ({}))
    await r.fulfill(json({ ...body, ...weekOnly }))
  })
  await page.route(/\/v1\/stats\/limits\b/, (r) => r.fulfill(json(weekOnly)))
  await page.route(/\/v1\/subscriptions$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json(ultra)) : r.fallback()))
  await page.route(/\/v1\/settings$/, async (r) => {
    if (r.request().method() !== 'GET') return r.fallback()
    const res = await r.fetch()
    const body = await res.json().catch(() => ({}))
    await r.fulfill(json({ ...body, plan_kind: 'flat', plan_label: 'Ultra', plan_usd_per_month: 200 }))
  })
  await app.open()
  await app.openSession('alpha')

  const plan = page.getByRole('region', { name: 'Plan limits' })
  const own = plan.locator('[data-plan-own] [data-plan-row]')
  await expect(own.locator('[data-plan-button]')).toHaveText('Ultra')
  await expect(own.locator('[data-plan-caption]')).toHaveText('of the weekly limit left')
  await expect(own.locator('[data-plan-big] [data-plan-left]')).toHaveText('70%')
  await expect(own.locator('[data-plan-window="five_hour"]')).toHaveCount(0)
  await expect(plan.locator('[data-plan-no-reading]')).toHaveCount(0)
  await expect(own).not.toHaveAttribute('title', /5-hour/)
  const fold = plan.getByRole('button', { name: 'Plan limits' })
  await fold.click()
  await expect(fold).toHaveAttribute('aria-expanded', 'false')
  await expect(own.locator('[data-plan-line]')).toContainText('70%left')
  await expect(plan.locator('[data-plan-no-reading]')).toHaveCount(0)
  await fold.click()
  await expect(fold).toHaveAttribute('aria-expanded', 'true')
})
