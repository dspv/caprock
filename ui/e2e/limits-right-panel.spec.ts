/**
 * The plan limits moved from the left to the right (owner, 2026-12-01,
 * translated: "agreed on every point"): no Weekly limit line at the bottom of
 * the sidebar, and the inspector's Plan limits a thin row per subscription
 * used in the last seven days — this session's first and marked, one not
 * used for a week left out — fitting a 280 px inspector, a row's resets and
 * sessions shown on keyboard focus, and the heading's › opening the full
 * Plan limits. Two Claude Code sign-ins and Codex's are stubbed at the page;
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

  // The right: three rows, the unused sign-in left out, this session's first.
  const plan = page.getByRole('region', { name: 'Plan limits' })
  const rows = plan.locator('[data-plan-row]')
  await expect(rows).toHaveCount(3)
  expect(await rows.evaluateAll((els) => els.map((e) => e.getAttribute('data-plan-row')))).toEqual(['claude:default', 'claude:zen', 'codex:default'])
  await expect(rows.first()).toHaveAttribute('data-current', 'true')
  await expect(rows.first().locator('[data-plan-now]')).toHaveText('now')
  await expect(rows.first().locator('[data-plan-left]')).toHaveText('62%')
  // Zen's tighter window has 34% left: amber.
  await expect(rows.nth(1).locator('[data-plan-left]')).toHaveText('34%')
  await expect(rows.nth(1).locator('[data-plan-left]')).toHaveClass(/text-warn/)
  await expect(rows.nth(2)).toContainText('Codex')

  // One line a row (owner, 2026-12-01, translated: "shorten this a little in
  // height without losing information"): name, bars, percent and the reset
  // muted after it share one line at 400 px.
  /** Each row's line: whether it is one line, and its pieces' right edges whole. */
  const lines = () => rows.evaluateAll((els) => els.map((li) => {
    const line = li.querySelector<HTMLElement>('[data-plan-line]')!
    const parts = [...line.querySelectorAll<HTMLElement>('[data-plan-now], [data-plan-left], [data-plan-reset]')]
    const tops = [line.querySelector('[data-plan-bars]'), line.querySelector('[data-plan-left]')].map((el) => el!.getBoundingClientRect())
    return {
      oneLine: line.getBoundingClientRect().height < 22 && Math.abs(tops[0]!.top + tops[0]!.height / 2 - (tops[1]!.top + tops[1]!.height / 2)) < 6,
      cut: parts.filter((p) => p.scrollWidth > p.clientWidth + 0.5 || p.getClientRects().length > 1).map((p) => p.outerHTML.slice(0, 60)),
      reset: line.querySelector('[data-plan-reset]')?.textContent ?? null,
    }
  }))
  await page.evaluate(() => document.documentElement.style.setProperty('--app-inspector-w', '400px'))
  await expect.poll(async () => (await lines()).map((l) => l.oneLine && l.cut.length === 0 && !!l.reset)).toEqual([true, true, true])

  // 280 px: the reset gives way, the percent stays whole on the same line;
  // nothing in the section reaches past it, and the inspector does not scroll sideways.
  await page.evaluate(() => document.documentElement.style.setProperty('--app-inspector-w', '280px'))
  await expect.poll(async () => (await lines()).map((l) => l.oneLine && l.cut.length === 0 && l.reset === null)).toEqual([true, true, true])
  await expect(rows.first().locator('[data-plan-left]')).toHaveText('62%')
  await expect(rows.first()).toHaveAttribute('title', /5-hour 62% left, resets \S/)
  const over = await plan.evaluate((sec) => {
    const edge = sec.getBoundingClientRect().right + 0.5
    return [...sec.querySelectorAll<HTMLElement>('*')].filter((el) => el.offsetWidth > 0 && el.getBoundingClientRect().right > edge).map((el) => el.outerHTML.slice(0, 80))
  })
  expect(over).toEqual([])
  const sideways = await page.getByRole('complementary', { name: 'Inspector' }).evaluate((el) => el.scrollWidth - el.clientWidth)
  expect(sideways).toBeLessThanOrEqual(0)
  // The name of this session's row is whole beside its bars and percent.
  expect(await rows.first().locator('[data-plan-now]').evaluate((el) => el.previousElementSibling!.scrollWidth <= (el.previousElementSibling as HTMLElement).clientWidth)).toBe(true)

  // Keyboard: from the › to the first row, whose resets and sessions show, with a visible ring.
  const open = plan.getByRole('link', { name: 'Open plan limits' })
  await open.focus()
  await page.keyboard.press('Tab')
  await expect(rows.first()).toBeFocused()
  await expect(rows.first().locator('[data-plan-hint]')).toBeVisible()
  await expect(rows.first().locator('[data-plan-hint]')).toContainText('7 days: 38 sessions')
  const ring = await rows.first().evaluate((el) => getComputedStyle(el).boxShadow)
  expect(ring).not.toBe('none')

  // The › opens the full Plan limits.
  await open.click()
  await expect.poll(() => page.evaluate(() => location.hash)).toBe('#/cost?section=limits')
  await expect(page.locator('#plan-limits')).toBeVisible()
})
