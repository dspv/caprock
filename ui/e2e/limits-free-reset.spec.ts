/**
 * Check for a free reset (owner, 2026-12-12): a Claude sign-in with under 5%
 * left of its 5-hour or weekly window has one quiet line under its bar in the
 * inspector's Plan limits, opening claude.ai's usage page, where Anthropic's
 * occasional free reset is redeemed, under the own entry and under another
 * Claude sign-in's tile; Codex's tile never has it. Each fits whole on one
 * line at a 280 px inspector. The subscriptions are stubbed at the page.
 */
import type { Page } from '@playwright/test'
import { expect, test } from './fixtures'

const json = (b: unknown) => ({ status: 200, contentType: 'application/json', body: JSON.stringify(b) })
const NOW_S = Math.floor(Date.now() / 1000)
const win = (window: 'five_hour' | 'seven_day', used: number) => ({
  window, used_percentage: used, resets_at: NOW_S + (window === 'five_hour' ? 3 : 3 * 24) * 3600, observed_at: Date.now() - 60_000,
})
const signIn = (agent: 'claude' | 'codex', id: string, label: string, five: number, week: number) => ({
  id, agent, label, default: id === 'default', preferred: id === 'default', dir: `/tmp/${id}`, signed_in: true,
  login_command: `${agent} login`, windows: [win('five_hour', five), win('seven_day', week)],
  sessions_7d: 5, cost_7d_usd: 12, running: 0,
})
// The own: 4% of the 5 hours left. Zen: 3% of the 5 hours left, a line under its tile. Codex: 1% left, never a line.
const SUBS = {
  home: '/tmp',
  agents: [
    { agent: 'claude', label: 'Claude Code', installed: true, subscriptions: [
      signIn('claude', 'default', 'Own sign-in', 96, 40),
      signIn('claude', 'zen', 'Zen', 97, 50),
    ] },
    { agent: 'codex', label: 'Codex', installed: true, subscriptions: [
      signIn('codex', 'default', 'Own sign-in', 99, 45),
    ] },
  ],
}
const LIMITS = {
  rate_limits: { five_hour: { used_percentage: 96, resets_at: NOW_S + 3 * 3600 }, seven_day: { used_percentage: 40, resets_at: NOW_S + 3 * 86400 } },
}

async function stub(page: Page): Promise<void> {
  await page.route(/\/v1\/stats\/summary\b/, async (r) => {
    const res = await r.fetch()
    const body = await res.json().catch(() => ({}))
    await r.fulfill(json({ ...body, ...LIMITS }))
  })
  await page.route(/\/v1\/stats\/limits\b/, (r) => r.fulfill(json(LIMITS)))
  await page.route(/\/v1\/subscriptions$/, (r) => (r.request().method() === 'GET' ? r.fulfill(json(SUBS)) : r.fallback()))
  await page.addInitScript(() => {
    const w = window as unknown as { __opened: string[] }
    w.__opened = []
    window.open = ((url?: string | URL) => { w.__opened.push(String(url)); return null }) as typeof window.open
  })
}

test('a Claude limit under 5% offers one line to check for a free reset on claude.ai', async ({ app, page }) => {
  await stub(page)
  await app.open()
  await app.openSession('alpha')

  const plan = page.getByRole('region', { name: 'Plan limits' })
  const own = plan.locator('[data-plan-own] [data-plan-row]')
  await expect(own.locator('[data-plan-big] [data-plan-left]')).toHaveText('4%')
  const link = own.locator('[data-plan-free-reset]')
  await expect(link).toHaveText('Check for a free reset')
  const tile = plan.locator('[data-plan-row="claude:zen"] [data-plan-free-reset]')
  await expect(tile).toHaveText('Check for a free reset')
  await expect(plan.locator('[data-plan-free-reset]')).toHaveCount(2)
  await expect(plan.locator('[data-plan-row="codex:default"] [data-plan-free-reset]')).toHaveCount(0)

  // One line, whole, at the default and the narrowest inspector.
  for (const w of ['400px', '280px']) {
    await page.evaluate((v) => document.documentElement.style.setProperty('--app-inspector-w', v), w)
    for (const l of [link, tile]) {
      await expect.poll(() => l.evaluate((el) => el.getClientRects().length === 1 && el.scrollWidth <= el.clientWidth)).toBe(true)
    }
  }
  const shots = process.env.E2E_SHOT_DIR
  if (shots) await page.getByRole('complementary', { name: 'Inspector' }).screenshot({ path: `${shots}/free-reset-280.png` })

  await link.click()
  await expect.poll(() => page.evaluate(() => (window as unknown as { __opened: string[] }).__opened)).toEqual(['https://claude.ai/settings/usage'])

  // Folded, it stays under the one thin bar.
  await plan.getByRole('button', { name: 'Plan limits' }).click()
  await expect(own.locator('[data-plan-free-reset]')).toBeVisible()
})
